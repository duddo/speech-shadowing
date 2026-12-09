package server

import (
	"context"
	"errors"
	"sync"
	"time"
)

// errBusy: no transcription slot came free in time (D73).
var errBusy = errors.New("no transcription slot free in time")

// slots limits how many transcriptions run at once; the others wait in
// turn, up to a time limit (D73, 05 Key flows). The number of slots is
// given on each call, so a change in the settings applies at once.
type slots struct {
	mu    sync.Mutex
	used  int
	freed chan struct{} // closed when a slot is freed; nil if nobody waits
}

// acquire takes a slot of max, waiting up to wait for one to come free. It
// returns errBusy if none does, or ctx's error. release must be called once
// the slot is no longer used.
func (s *slots) acquire(ctx context.Context, max int, wait time.Duration) (release func(), err error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		s.mu.Lock()
		if s.used < max {
			s.used++
			s.mu.Unlock()
			var once sync.Once
			return func() { once.Do(s.release) }, nil
		}
		if s.freed == nil {
			s.freed = make(chan struct{})
		}
		freed := s.freed
		s.mu.Unlock()
		select {
		case <-freed: // try again: another waiter may take it first
		case <-timer.C:
			return nil, errBusy
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (s *slots) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used--
	if s.freed != nil {
		close(s.freed)
		s.freed = nil
	}
}
