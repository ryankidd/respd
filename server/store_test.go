package server

import (
	"sort"
	"sync"
	"testing"
)

func TestStoreGetSet(t *testing.T) {
	s := newStore()

	if _, ok := s.get("missing"); ok {
		t.Errorf("get on empty store reported present")
	}

	s.set("k", "v")
	if got, ok := s.get("k"); !ok || got != "v" {
		t.Errorf("get after set: got %q, %v; want \"v\", true", got, ok)
	}

	s.set("k", "w")
	if got, _ := s.get("k"); got != "w" {
		t.Errorf("set did not overwrite: got %q, want \"w\"", got)
	}
}

func TestStoreDel(t *testing.T) {
	s := newStore()
	s.set("a", "1")
	s.set("b", "2")

	if n := s.del("a", "b", "c"); n != 2 {
		t.Errorf("del counted %d, want 2", n)
	}
	if _, ok := s.get("a"); ok {
		t.Errorf("a survived del")
	}
	if n := s.del("a"); n != 0 {
		t.Errorf("del of absent key counted %d, want 0", n)
	}
}

func TestStoreExists(t *testing.T) {
	s := newStore()
	s.set("a", "1")

	if n := s.exists("a", "b"); n != 1 {
		t.Errorf("exists counted %d, want 1", n)
	}
	// Duplicates are counted separately, as in Redis.
	if n := s.exists("a", "a"); n != 2 {
		t.Errorf("exists with duplicates counted %d, want 2", n)
	}
}

func TestStoreKeys(t *testing.T) {
	s := newStore()
	s.set("user:1", "a")
	s.set("user:2", "b")
	s.set("session:1", "c")

	got := s.keys("user:*")
	sort.Strings(got)
	want := []string{"user:1", "user:2"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("keys(user:*): got %v, want %v", got, want)
	}

	if all := s.keys("*"); len(all) != 3 {
		t.Errorf("keys(*): got %d keys, want 3", len(all))
	}
}

// TestStoreConcurrent exercises the lock under the race detector.
func TestStoreConcurrent(t *testing.T) {
	s := newStore()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.set("k", "v")
			s.get("k")
			s.exists("k")
			s.keys("*")
			s.del("nope")
		}()
	}
	wg.Wait()
}
