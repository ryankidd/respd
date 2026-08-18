package server

import "sync"

// store is the in-memory keyspace shared by every connection. Access is
// guarded by a single RWMutex; reads take the read lock so concurrent GETs do
// not serialize against one another.
type store struct {
	mu sync.RWMutex
	m  map[string]string
}

// newStore returns an empty keyspace.
func newStore() *store {
	return &store{m: make(map[string]string)}
}

// get returns the value stored at key and whether the key was present.
func (s *store) get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[key]
	return v, ok
}

// set stores value at key, overwriting any existing value.
func (s *store) set(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = value
}

// del removes the given keys and returns the number that existed.
func (s *store) del(keys ...string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, k := range keys {
		if _, ok := s.m[k]; ok {
			delete(s.m, k)
			n++
		}
	}
	return n
}

// exists returns how many of the given keys are present, counting duplicates
// separately as Redis does (EXISTS k k returns 2 when k is set).
func (s *store) exists(keys ...string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, k := range keys {
		if _, ok := s.m[k]; ok {
			n++
		}
	}
	return n
}

// keys returns every key whose name matches the glob pattern, in unspecified
// order.
func (s *store) keys(pattern string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.m))
	for k := range s.m {
		if globMatch(pattern, k) {
			out = append(out, k)
		}
	}
	return out
}
