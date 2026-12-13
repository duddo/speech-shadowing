package server

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestSlots checks the transcription queue (D73): at most max at once, a
// waiter gets a freed slot, and one that waits too long gets errBusy.
func TestSlots(t *testing.T) {
	var s slots
	ctx := context.Background()
	first, err := s.acquire(ctx, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.acquire(ctx, 1, 20*time.Millisecond); !errors.Is(err, errBusy) {
		t.Fatalf("a second transcription with one slot: %v, want errBusy", err)
	}

	got := make(chan error)
	go func() {
		release, err := s.acquire(ctx, 1, time.Second)
		if err == nil {
			release()
		}
		got <- err
	}()
	time.Sleep(20 * time.Millisecond) // let it wait
	first()
	first() // a second call changes nothing
	if err := <-got; err != nil {
		t.Errorf("a waiter after the slot is freed: %v", err)
	}

	// A larger limit, e.g. changed in the settings, applies at once.
	a, _ := s.acquire(ctx, 2, time.Second)
	b, err := s.acquire(ctx, 2, 20*time.Millisecond)
	if err != nil {
		t.Errorf("two slots: the second: %v", err)
	}
	a()
	b()
	if s.used != 0 {
		t.Errorf("%d slots used at the end, want 0", s.used)
	}
}
