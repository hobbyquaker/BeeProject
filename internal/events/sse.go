package events

import (
	"fmt"
	"net/http"
	"time"
)

// HeartbeatInterval is the pause between the comment lines that keep proxies from closing an
// idle stream. A variable so tests can shorten it.
var HeartbeatInterval = 25 * time.Second

// MaxStreamsPerUser bounds the open streams of one user (a stream per browser tab): each holds a
// connection and a goroutine.
const MaxStreamsPerUser = 32

// ServeSSE streams the user's events as text/event-stream until the client goes away, the hub
// closes or alive (asked at every heartbeat; nil: never) says that the session is gone. The
// caller has authenticated the user.
func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request, userID int64, alive func() bool) {
	if h.Streams(userID) >= MaxStreamsPerUser {
		http.Error(w, "too many open event streams", http.StatusTooManyRequests)
		return
	}
	rc := http.NewResponseController(w)
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-cache, no-transform")
	hd.Set("X-Accel-Buffering", "no") // nginx: do not buffer the stream
	w.WriteHeader(http.StatusOK)

	sub := h.Subscribe(userID)
	defer sub.Close()

	// retry: how long the browser waits before it reconnects.
	if _, err := fmt.Fprint(w, "retry: 3000\n: connected\n\n"); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	heartbeat := time.NewTicker(HeartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-sub.C():
			if !ok {
				return
			}
			// json.Marshal never emits raw newlines, so the data fits one line.
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Type, msg.Data); err != nil {
				return
			}
		case <-heartbeat.C:
			if alive != nil && !alive() {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
