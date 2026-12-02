package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/tomoram/code-central/ops"
)

// FactoryLogStreamPath follows a Project's Factory Log as Server-Sent
// Events, modelled on the Transcript stream. On connect it sends the held
// lines, then each new one, as line events whose id is the line's number;
// a reconnect's Last-Event-ID gets only the lines after it. When another
// running service holds the Project's Factory Lease its Log is there: the
// stream sends one host event (data {"host": ...}) naming that service's
// host, and ends. It is outside core's operations, MCP and the CLI: only
// the UI reads it.
const FactoryLogStreamPath = "GET /api/p/{key}/factory-log/stream"

func factoryLogStream(s ops.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			WriteError(w, fmt.Errorf("the response can't stream"))
			return
		}
		if err := onlyParams(r.URL.Query()); err != nil {
			WriteError(w, err)
			return
		}
		// A Last-Event-ID that isn't a line number is no resume: send it all.
		after, _ := strconv.Atoi(r.Header.Get("Last-Event-ID"))
		feed, err := s.FollowFactoryLog(r.Context(), r.PathValue("key"), after)
		if err != nil {
			WriteError(w, err)
			return
		}
		defer feed.Stop()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ": connected\n\n")
		if host := feed.Host(); host != "" {
			data, _ := json.Marshal(map[string]string{"host": host})
			fmt.Fprintf(w, "event: host\ndata: %s\n\n", data)
			flusher.Flush()
			return
		}
		flusher.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-feed.Wake():
				for _, l := range feed.Next() {
					data, _ := json.Marshal(l)
					fmt.Fprintf(w, "id: %d\nevent: line\ndata: %s\n\n", l.Seq, data)
				}
				flusher.Flush()
			}
		}
	}
}
