/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// heldLoads numbers each load it runs, holds it until the test releases it,
// and remembers how many ran at once.
type heldLoads struct {
	release    chan struct{}
	started    atomic.Int32
	running    atomic.Int32
	mostAtOnce atomic.Int32
	err        error
}

func newHeldLoads() *heldLoads { return &heldLoads{release: make(chan struct{})} }

func (h *heldLoads) load(context.Context) (int32, error) {
	n := h.started.Add(1)
	now := h.running.Add(1)
	defer h.running.Add(-1)
	for {
		most := h.mostAtOnce.Load()
		if now <= most || h.mostAtOnce.CompareAndSwap(most, now) {
			break
		}
	}
	<-h.release
	return n, h.err
}

func (h *heldLoads) waitStarted(t *testing.T, n int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.started.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d loads started, want %d", h.started.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// w22/m1223/t002: the callers that arrive while a load of their key is in
// flight share the next load, never the one in flight, so every answer was
// read after its caller arrived, and one load of a key runs at a time.
func TestFreshFlightAnswersEachCallerFromALoadThatBeganAfterIt(t *testing.T) {
	var f FreshFlight[int32]
	h := newHeldLoads()
	first := make(chan int32, 1)
	go func() {
		n, _ := f.Do(context.Background(), "session", h.load)
		first <- n
	}()
	h.waitStarted(t, 1)

	const late = 7
	answers := make([]int32, late)
	var wg sync.WaitGroup
	for i := range late {
		wg.Go(func() { answers[i], _ = f.Do(context.Background(), "session", h.load) })
	}
	// Give the late callers time to find the first load in flight.
	time.Sleep(100 * time.Millisecond)
	h.release <- struct{}{}
	if n := <-first; n != 1 {
		t.Errorf("the first caller got load %d, want 1", n)
	}
	h.waitStarted(t, 2)
	h.release <- struct{}{}
	wg.Wait()
	for i, n := range answers {
		if n != 2 {
			t.Errorf("late caller %d got load %d, want 2: the one that began after it arrived", i, n)
		}
	}
	if got := h.started.Load(); got != 2 {
		t.Errorf("%d callers ran %d loads, want 2", late+1, got)
	}
	if got := h.mostAtOnce.Load(); got != 1 {
		t.Errorf("%d loads of one key ran at once, want 1", got)
	}
}

// Callers of different keys do not wait for one another.
func TestFreshFlightKeysDoNotWaitForEachOther(t *testing.T) {
	var f FreshFlight[int32]
	h := newHeldLoads()
	defer close(h.release)
	go func() { _, _ = f.Do(context.Background(), "one session", h.load) }()
	go func() { _, _ = f.Do(context.Background(), "another session", h.load) }()
	h.waitStarted(t, 2)
}

// A caller that leaves gets its own context's error, and the load it started
// still answers the callers that wait for it.
func TestFreshFlightLoadOutlivesACallerThatLeaves(t *testing.T) {
	var f FreshFlight[int32]
	h := newHeldLoads()
	leaving, leave := context.WithCancel(context.Background())
	left := make(chan error, 1)
	go func() {
		_, err := f.Do(leaving, "session", h.load)
		left <- err
	}()
	h.waitStarted(t, 1)
	staying := make(chan int32, 1)
	go func() {
		n, _ := f.Do(context.Background(), "session", h.load)
		staying <- n
	}()
	leave()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Errorf("the caller that left got %v, want context.Canceled", err)
	}
	close(h.release)
	if n := <-staying; n != 2 {
		t.Errorf("the staying caller got load %d, want 2", n)
	}
}

// A failed load fails the callers that waited for it, and nothing of it is
// kept: the next caller loads again.
func TestFreshFlightDoesNotKeepAnError(t *testing.T) {
	var f FreshFlight[int32]
	h := newHeldLoads()
	h.err = errors.New("kratos unavailable")
	close(h.release)
	if _, err := f.Do(context.Background(), "session", h.load); !errors.Is(err, h.err) {
		t.Errorf("first call = %v, want %v", err, h.err)
	}
	h.err = nil
	if n, err := f.Do(context.Background(), "session", h.load); err != nil || n != 2 {
		t.Errorf("second call = load %d, %v; want load 2", n, err)
	}
}
