package watch

import (
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
)

type Hub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID]map[*Subscription]struct{}
	buffer      int
	closed      bool
}
type Subscription struct {
	hub    *Hub
	tripID uuid.UUID
	points chan trip.Position
	done   chan struct{}
	err    error
	closed bool
}

func New(buffer int) *Hub {
	return &Hub{subscribers: make(map[uuid.UUID]map[*Subscription]struct{}), buffer: buffer}
}

func (h *Hub) Subscribe(id uuid.UUID) (*Subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errors.New("service stopped")
	}
	s := &Subscription{hub: h, tripID: id, points: make(chan trip.Position, h.buffer), done: make(chan struct{})}
	if h.subscribers[id] == nil {
		h.subscribers[id] = make(map[*Subscription]struct{})
	}
	h.subscribers[id][s] = struct{}{}
	return s, nil
}
func (s *Subscription) Points() <-chan trip.Position { return s.points }
func (s *Subscription) Done() <-chan struct{}        { return s.done }
func (s *Subscription) Err() error                   { s.hub.mu.Lock(); defer s.hub.mu.Unlock(); return s.err }

func (s *Subscription) Close() { s.hub.mu.Lock(); defer s.hub.mu.Unlock(); s.hub.remove(s, nil) }

func (h *Hub) remove(s *Subscription, err error) {
	if s.closed {
		return
	}
	s.closed = true
	s.err = err
	delete(h.subscribers[s.tripID], s)
	if len(h.subscribers[s.tripID]) == 0 {
		delete(h.subscribers, s.tripID)
	}
	close(s.done)
}

func (h *Hub) Publish(p *trip.Position) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subscribers[p.TripID] {
		select {
		case s.points <- *p:
		default:
			h.remove(s, errors.New("subscriber buffer full"))
		}
	}
}

func (h *Hub) Finish(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subscribers[id] {
		h.remove(s, nil)
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, subscriptions := range h.subscribers {
		for s := range subscriptions {
			h.remove(s, nil)
		}
	}
}
