package host

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Event represents a typed domain or lifecycle event published on the Compiler Host EventBus (SPEC-405).
type Event struct {
	ID        string         `json:"id"`
	Topic     string         `json:"topic"`
	Timestamp time.Time      `json:"timestamp"`
	Source    string         `json:"source,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// EventHandler processes an event delivered by the EventBus.
type EventHandler func(ctx context.Context, evt Event) error

type subscription struct {
	id      uint64
	topic   string
	handler EventHandler
}

// EventBus implements a thread-safe pub/sub event bus with topic routing,
// wildcard ("*") listeners, and an in-memory event journal (SPEC-405).
type EventBus struct {
	mu      sync.RWMutex
	subs    map[string][]subscription
	history []Event
	seq     atomic.Uint64
}

// NewEventBus creates a new EventBus.
func NewEventBus() *EventBus {
	return &EventBus{
		subs: make(map[string][]subscription),
	}
}

// Subscribe registers a handler for a specific topic (or "*" for all topics).
// It returns an unsubscribe function.
func (b *EventBus) Subscribe(topic string, handler EventHandler) func() {
	id := b.seq.Add(1)
	b.mu.Lock()
	b.subs[topic] = append(b.subs[topic], subscription{
		id:      id,
		topic:   topic,
		handler: handler,
	})
	b.mu.Unlock()

	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		list := b.subs[topic]
		for i, s := range list {
			if s.id == id {
				b.subs[topic] = append(list[:i], list[i+1:]...)
				break
			}
		}
	}
}

// Publish records the event in the journal and dispatches it to all matching topic and "*" subscribers.
func (b *EventBus) Publish(ctx context.Context, evt Event) []error {
	if evt.ID == "" {
		evt.ID = fmt.Sprintf("evt_%d", b.seq.Add(1))
	}
	if evt.Timestamp.IsZero() {
		evt.Timestamp = time.Now().UTC()
	}

	b.mu.Lock()
	b.history = append(b.history, evt)
	var handlers []EventHandler
	for _, s := range b.subs[evt.Topic] {
		handlers = append(handlers, s.handler)
	}
	if evt.Topic != "*" {
		for _, s := range b.subs["*"] {
			handlers = append(handlers, s.handler)
		}
	}
	b.mu.Unlock()

	var errs []error
	for _, h := range handlers {
		if err := h(ctx, evt); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// History returns a snapshot of all events published on the bus.
func (b *EventBus) History() []Event {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Event, len(b.history))
	copy(out, b.history)
	return out
}
