package notebook

import "sync"

type change struct {
	ProjectID *int `json:"project_id"`
}

type subscription struct {
	lock    sync.Mutex
	pending []change
	arrived chan struct{}
}

func (s *subscription) deliver(published change) {
	s.lock.Lock()
	s.pending = append(s.pending, published)
	s.lock.Unlock()
	select {
	case s.arrived <- struct{}{}:
	default:
	}
}

func (s *subscription) take() []change {
	s.lock.Lock()
	defer s.lock.Unlock()
	taken := s.pending
	s.pending = nil
	return taken
}

type changes struct {
	lock        sync.Mutex
	subscribers map[*subscription]struct{}
}

func newChanges() *changes {
	return &changes{subscribers: map[*subscription]struct{}{}}
}

func (c *changes) subscribe() *subscription {
	subscribed := &subscription{arrived: make(chan struct{}, 1)}
	c.lock.Lock()
	c.subscribers[subscribed] = struct{}{}
	c.lock.Unlock()
	return subscribed
}

func (c *changes) unsubscribe(subscribed *subscription) {
	c.lock.Lock()
	delete(c.subscribers, subscribed)
	c.lock.Unlock()
}

func (c *changes) publish(projectID *int) {
	c.lock.Lock()
	defer c.lock.Unlock()
	for subscribed := range c.subscribers {
		subscribed.deliver(change{ProjectID: projectID})
	}
}
