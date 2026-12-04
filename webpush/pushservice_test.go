package webpush_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tomoram/code-central/api"
)

var b64 = base64.RawURLEncoding

// pushService is a push service that records each request and answers
// it with the next of its answers, 201 once they run out. An answer of 0
// never comes.
type pushService struct {
	*httptest.Server
	got     chan request
	answers chan int
}

type request struct {
	header http.Header
	body   []byte
}

func newPushService(t *testing.T, answers ...int) *pushService {
	t.Helper()
	p := &pushService{got: make(chan request, 32), answers: make(chan int, len(answers))}
	for _, a := range answers {
		p.answers <- a
	}
	p.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.got <- request{header: r.Header.Clone(), body: body}
		status := http.StatusCreated
		select {
		case status = <-p.answers:
		default:
		}
		if status == 0 {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(p.Close)
	return p
}

// browser is the phone's browser: the keys of its Push Subscription,
// with which it decrypts what the push service passes on.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return browser{key: k, auth: auth}
}

func (b browser) subscription(endpoint string) api.BrowserPushSubscription {
	return api.BrowserPushSubscription{Endpoint: endpoint, Keys: api.BrowserPushSubscriptionKeys{
		P256dh: b64.EncodeToString(b.key.PublicKey().Bytes()), Auth: b64.EncodeToString(b.auth)}}
}

// decrypt opens an aes128gcm body of one record (RFC 8291 and 8188).
func (b browser) decrypt(t *testing.T, body []byte) map[string]any {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	senderKey, ciphertext := body[21:21+idlen], body[21+idlen:]
	sender, err := ecdh.P256().NewPublicKey(senderKey)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), b.key.PublicKey().Bytes()...), senderKey...)
	ikm := must(hkdf.Key(sha256.New, shared, b.auth, string(info), 32))
	cek := must(hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16))
	nonce := must(hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12))
	gcm := must(cipher.NewGCM(must(aes.NewCipher(cek))))
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypting: %v", err)
	}
	plain = bytes.TrimRight(plain, "\x00")
	if !bytes.HasSuffix(plain, []byte{2}) {
		t.Fatalf("the last record doesn't end with its delimiter: %q", plain)
	}
	var msg map[string]any
	if err := json.Unmarshal(plain[:len(plain)-1], &msg); err != nil {
		t.Fatal(err)
	}
	return msg
}

// vapid checks the request's VAPID authorization (RFC 8292) is signed by
// public and returns its JWT's claims.
func vapid(t *testing.T, header http.Header, public string) map[string]any {
	t.Helper()
	token, key, ok := strings.Cut(strings.TrimPrefix(header.Get("Authorization"), "vapid t="), ", k=")
	if !ok || key != public {
		t.Fatalf("Authorization = %q, want vapid t=<JWT>, k=%s", header.Get("Authorization"), public)
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), must(b64.DecodeString(key)))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig := must(b64.DecodeString(parts[2]))
	if !ecdsa.Verify(pub, hash[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the VAPID JWT's signature doesn't verify")
	}
	var claims map[string]any
	if err := json.Unmarshal(must(b64.DecodeString(parts[1])), &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

// lockedLog is a log the Sender writes while the test reads it.
type lockedLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
