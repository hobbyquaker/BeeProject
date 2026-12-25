// Package events is the in-process pub/sub hub behind the SSE stream (docs/api.md, Live updates).
//
// Subscriptions are per user (one per open browser tab). A message goes to named users,
// to the members of a project, looked up at the moment of publishing, or to everybody. Publishing never
// blocks: a subscriber that does not keep up is closed and reconnects.
package events

import (
	"encoding/json"
	"log/slog"
	"sync"
)

// The event types of the contract.
const (
	TaskCreated         = "task.created"
	TaskUpdated         = "task.updated"
	TaskDeleted         = "task.deleted"
	TaskDetailChanged   = "task.detail_changed"
	ProjectUpdated      = "project.updated"
	ProjectDeleted      = "project.deleted"
	NotificationCreated = "notification.created"
	NotificationRead    = "notification.read"
	WikiUpdated         = "wiki.updated"
	WikiTreeChanged     = "wiki.tree_changed"
	UserUpdated         = "user.updated"
	TrashChanged        = "trash.changed"
)

// Message is one event as it goes over the wire: `event: Type` and `data: Data`.
type Message struct {
	Type string
	Data json.RawMessage
}

// MembersFunc returns the ids of the users who may see a project's events.
type MembersFunc func(projectID int64) ([]int64, error)

const subscriberBuffer = 256

// Hub distributes messages to the subscriptions. The zero value is not usable; see NewHub.
type Hub struct {
	mu      sync.Mutex
	subs    map[int64]map[*Subscription]struct{}
	members MembersFunc
	closed  bool
}

// NewHub returns an empty hub. Until SetMembers is called, PublishToProject reaches nobody.
func NewHub() *Hub {
	return &Hub{subs: map[int64]map[*Subscription]struct{}{}}
}

// SetMembers sets the lookup used by PublishToProject (store.New does this).
func (h *Hub) SetMembers(fn MembersFunc) {
	h.mu.Lock()
	h.members = fn
	h.mu.Unlock()
}

// Subscription is one open stream of a user.
type Subscription struct {
	hub    *Hub
	userID int64
	ch     chan Message
	once   sync.Once
}

// C delivers the messages. It is closed when the subscription ends: by Close, when the hub
// shuts down, or when the subscriber fell too far behind.
func (s *Subscription) C() <-chan Message { return s.ch }

// Close ends the subscription. Safe to call more than once.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.dropLocked(s)
}

// Subscribe opens a subscription for a user.
func (h *Hub) Subscribe(userID int64) *Subscription {
	s := &Subscription{hub: h, userID: userID, ch: make(chan Message, subscriberBuffer)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		s.once.Do(func() { close(s.ch) })
		return s
	}
	if h.subs[userID] == nil {
		h.subs[userID] = map[*Subscription]struct{}{}
	}
	h.subs[userID][s] = struct{}{}
	return s
}

// Streams is the number of open subscriptions of a user.
func (h *Hub) Streams(userID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[userID])
}

// dropLocked removes and closes a subscription; the caller holds h.mu.
func (h *Hub) dropLocked(s *Subscription) {
	s.once.Do(func() {
		if set := h.subs[s.userID]; set != nil {
			delete(set, s)
			if len(set) == 0 {
				delete(h.subs, s.userID)
			}
		}
		close(s.ch)
	})
}

// PublishToUsers sends an event to every open stream of the given users. data is marshalled
// to JSON once; it should be an object that carries project_id and actor_id (see the contract).
func (h *Hub) PublishToUsers(userIDs []int64, eventType string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		slog.Error("events: cannot encode event", "type", eventType, "err", err)
		return
	}
	msg := Message{Type: eventType, Data: raw}
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := make(map[int64]struct{}, len(userIDs))
	for _, id := range userIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		for s := range h.subs[id] {
			select {
			case s.ch <- msg:
			default:
				// The stream is stuck or far behind. Ending it makes the client reconnect and
				// refetch, which is better than a silent gap.
				slog.Warn("events: dropping a slow subscriber", "user_id", id)
				h.dropLocked(s)
			}
		}
	}
}

// PublishToUser sends an event to one user.
func (h *Hub) PublishToUser(userID int64, eventType string, data any) {
	h.PublishToUsers([]int64{userID}, eventType, data)
}

// PublishToProject sends an event to the current members of a project. For a project that
// has just been deleted there are no members left: collect them before and use PublishToUsers.
func (h *Hub) PublishToProject(projectID int64, eventType string, data any) {
	h.mu.Lock()
	members := h.members
	idle := len(h.subs) == 0
	h.mu.Unlock()
	if members == nil || idle {
		return
	}
	ids, err := members(projectID)
	if err != nil {
		slog.Error("events: cannot look up project members", "project_id", projectID, "err", err)
		return
	}
	h.PublishToUsers(ids, eventType, data)
}

// PublishToAll sends an event to every signed-in user with an open stream.
func (h *Hub) PublishToAll(eventType string, data any) {
	h.mu.Lock()
	ids := make([]int64, 0, len(h.subs))
	for id := range h.subs {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	h.PublishToUsers(ids, eventType, data)
}

// Subscribers returns the number of open subscriptions (for tests and diagnostics).
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.subs {
		n += len(set)
	}
	return n
}

// Close ends all subscriptions, so open streams return and the server can shut down.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, set := range h.subs {
		for s := range set {
			h.dropLocked(s)
		}
	}
}
