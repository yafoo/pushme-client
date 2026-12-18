package core

import (
	"sync"

	db "PushMe/internal/models"
)

type EventKind string

const (
	EventMessage  EventKind = "message"
	EventSettings EventKind = "settings"
	EventStatus   EventKind = "status"
	EventToast    EventKind = "toast"
	EventPlugins  EventKind = "plugins"
)

type Event struct {
	Kind    EventKind
	Message db.Msg
	Text    string
}

type EventBus struct {
	mu   sync.Mutex
	next int
	subs map[int]chan Event
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[int]chan Event)}
}

func (b *EventBus) Subscribe(buffer int) (<-chan Event, func()) {
	if buffer <= 0 {
		buffer = 32
	}
	ch := make(chan Event, buffer)
	b.mu.Lock()
	b.next++
	id := b.next
	b.subs[id] = ch
	b.mu.Unlock()
	cancel := func() {
		b.mu.Lock()
		if c, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(c)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish wakes every UI listener without ever blocking ingestion. The UI
// treats events as invalidation signals and reloads authoritative state from
// core, so a coalesced event is harmless.
func (b *EventBus) Publish(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}
