package events

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func recv(t *testing.T, s *Subscription) Message {
	t.Helper()
	select {
	case m, ok := <-s.C():
		if !ok {
			t.Fatal("subscription closed")
		}
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("no message")
	}
	return Message{}
}

func empty(t *testing.T, s *Subscription) {
	t.Helper()
	select {
	case m, ok := <-s.C():
		if ok {
			t.Fatalf("unexpected message %s %s", m.Type, m.Data)
		}
	default:
	}
}

func TestHubRouting(t *testing.T) {
	h := NewHub()
	h.SetMembers(func(projectID int64) ([]int64, error) {
		switch projectID {
		case 1:
			return []int64{10, 11}, nil
		case 2:
			return nil, errors.New("boom")
		}
		return nil, nil
	})
	a1, a2, b, c := h.Subscribe(10), h.Subscribe(10), h.Subscribe(11), h.Subscribe(12)
	if h.Subscribers() != 4 {
		t.Fatalf("subscribers = %d", h.Subscribers())
	}

	h.PublishToProject(1, TaskUpdated, map[string]any{"project_id": 1, "actor_id": 10})
	for _, s := range []*Subscription{a1, a2, b} {
		if m := recv(t, s); m.Type != TaskUpdated || string(m.Data) != `{"actor_id":10,"project_id":1}` {
			t.Errorf("got %s %s", m.Type, m.Data)
		}
	}
	empty(t, c)

	h.PublishToUsers([]int64{12, 12, 99}, NotificationCreated, map[string]any{"x": 1})
	recv(t, c)
	empty(t, c) // the duplicate id did not deliver twice
	empty(t, a1)

	h.PublishToProject(2, TaskUpdated, map[string]any{}) // lookup error: nobody, no panic
	h.PublishToProject(3, TaskUpdated, map[string]any{}) // no members
	h.PublishToUser(10, "x", make(chan int))             // cannot be encoded: dropped
	empty(t, a1)

	a2.Close()
	a2.Close()
	h.PublishToUser(10, "y", 1)
	recv(t, a1)
	if _, ok := <-a2.C(); ok {
		t.Error("closed subscription still delivers")
	}
	if h.Subscribers() != 3 {
		t.Errorf("subscribers = %d", h.Subscribers())
	}

	h.Close()
	for _, s := range []*Subscription{a1, b, c} {
		if _, ok := <-s.C(); ok {
			t.Error("subscription open after hub close")
		}
	}
	late := h.Subscribe(10)
	if _, ok := <-late.C(); ok {
		t.Error("subscribe after close delivers")
	}
	late.Close()
	h.PublishToUser(10, "z", 1) // no panic after close
}

func TestSlowSubscriberIsDropped(t *testing.T) {
	h := NewHub()
	slow, ok := h.Subscribe(1), h.Subscribe(2)
	for i := 0; i < subscriberBuffer+1; i++ {
		h.PublishToUser(1, "x", i)
	}
	h.PublishToUser(2, "x", 0)
	recv(t, ok)
	n := 0
	for range slow.C() { // drains the buffer, then sees the close
		n++
	}
	if n != subscriberBuffer {
		t.Errorf("drained %d messages, want %d", n, subscriberBuffer)
	}
	if h.Subscribers() != 1 {
		t.Errorf("subscribers = %d, want 1", h.Subscribers())
	}
}

func TestServeSSE(t *testing.T) {
	old := HeartbeatInterval
	HeartbeatInterval = 20 * time.Millisecond
	defer func() { HeartbeatInterval = old }()

	h := NewHub()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeSSE(w, r, 7, nil) }))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content type = %q", ct)
	}
	lines := make(chan string, 100)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	want := func(line string) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case got, ok := <-lines:
				if !ok {
					t.Fatalf("stream ended while waiting for %q", line)
				}
				if got == line {
					return
				}
			case <-deadline:
				t.Fatalf("timeout waiting for %q", line)
			}
		}
	}
	want(": connected")
	h.PublishToUser(7, TaskDetailChanged, map[string]any{"project_id": 1, "actor_id": 2, "task_id": 3})
	want("event: task.detail_changed")
	want(`data: {"actor_id":2,"project_id":1,"task_id":3}`)
	want(": ping")

	// Closing the hub ends the stream; the handler unsubscribes.
	h.Close()
	deadline := time.After(2 * time.Second)
	for open := true; open; {
		select {
		case _, open = <-lines:
		case <-deadline:
			t.Fatal("stream still open after hub close")
		}
	}
	if h.Subscribers() != 0 {
		t.Errorf("subscribers = %d", h.Subscribers())
	}
}

func TestServeSSEEndsWithTheSession(t *testing.T) {
	old := HeartbeatInterval
	HeartbeatInterval = 10 * time.Millisecond
	defer func() { HeartbeatInterval = old }()

	h := NewHub()
	var alive atomic.Bool
	alive.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeSSE(w, r, 7, alive.Load) }))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	done := make(chan struct{})
	go func() {
		io.Copy(io.Discard, resp.Body) //nolint:errcheck
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("the stream ended while the session was alive")
	case <-time.After(60 * time.Millisecond):
	}
	alive.Store(false) // signed out
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the stream went on after the session ended")
	}
	if h.Subscribers() != 0 {
		t.Errorf("subscribers = %d", h.Subscribers())
	}
}

func TestServeSSELimitPerUser(t *testing.T) {
	h := NewHub()
	for i := 0; i < MaxStreamsPerUser; i++ {
		defer h.Subscribe(7).Close()
	}
	rec := httptest.NewRecorder()
	h.ServeSSE(rec, httptest.NewRequest("GET", "/", nil), 7, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("stream %d of a user: %d, want 429", MaxStreamsPerUser+1, rec.Code)
	}
	// Another user is not affected.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec = httptest.NewRecorder()
	h.ServeSSE(rec, httptest.NewRequest("GET", "/", nil).WithContext(ctx), 8, nil)
	if rec.Code != http.StatusOK {
		t.Errorf("another user: %d", rec.Code)
	}
}
