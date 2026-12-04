// The File Store's Push record: push.yaml, read strictly and written
// only by the service.

package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tomoram/code-central/domain"
)

// pushName is the Push record's file: written only by the service, and
// absent until it first runs.
const pushName = "push.yaml"

// pushFile is push.yaml, the VAPID keys and the one Push Subscription.
type pushFile struct {
	VAPID        *vapidFile            `yaml:"vapid,omitempty"`
	Subscription *pushSubscriptionFile `yaml:"subscription,omitempty"`
}

type vapidFile struct {
	Public  string `yaml:"public"`
	Private string `yaml:"private"`
}

type pushSubscriptionFile struct {
	Endpoint string `yaml:"endpoint"`
	P256dh   string `yaml:"p256dh"`
	Auth     string `yaml:"auth"`
	Device   string `yaml:"device,omitempty"`
	Made     string `yaml:"made"`
}

func pushFileOf(p domain.Push) pushFile {
	var f pushFile
	if p.VAPID != (domain.VAPIDKeys{}) {
		f.VAPID = &vapidFile{Public: p.VAPID.Public, Private: p.VAPID.Private}
	}
	if s := p.Subscription; s.Subscribed() {
		f.Subscription = &pushSubscriptionFile{Endpoint: s.Endpoint, P256dh: s.P256dh, Auth: s.Auth, Device: s.Device, Made: formatTime(s.Made)}
	}
	return f
}

// pushOf is the Push record its file f holds, checked as a load checks
// it. The returned LoadError names the field, not the file.
func pushOf(f pushFile) (domain.Push, *LoadError) {
	var p domain.Push
	if v := f.VAPID; v != nil {
		p.VAPID = domain.VAPIDKeys{Public: v.Public, Private: v.Private}
	}
	if s := f.Subscription; s != nil {
		made, err := parseTime(s.Made)
		if err != nil {
			return p, &LoadError{Field: "subscription.made", Msg: err.Error()}
		}
		p.Subscription = domain.PushSubscription{Endpoint: s.Endpoint, P256dh: s.P256dh, Auth: s.Auth, Device: s.Device, Made: made}
	}
	if err := p.Check(); err != nil {
		return p, &LoadError{Field: "push", Msg: err.Error()}
	}
	return p, nil
}

// loadPush reads push.yaml, if there is one.
func (s *FileStore) loadPush() error {
	data, err := os.ReadFile(filepath.Join(s.dir, pushName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &LoadError{File: pushName, Field: "file", Msg: err.Error()}
	}
	var f pushFile
	if field, err := decodeStrict(data, &f); err != nil {
		return &LoadError{File: pushName, Field: field, Msg: err.Error()}
	}
	p, lerr := pushOf(f)
	if lerr != nil {
		lerr.File = pushName
		return lerr
	}
	s.push = p
	return nil
}
