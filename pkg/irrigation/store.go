package irrigation

import "sync"

type StatusStore struct {
	mu sync.RWMutex
	st Status
}

func NewStatusStore(initial Status) *StatusStore {
	return &StatusStore{st: initial}
}

func (s *StatusStore) Set(st Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st = st
}

func (s *StatusStore) Get() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.st
}
