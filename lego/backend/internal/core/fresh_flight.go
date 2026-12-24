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
	"sync"
)

// FreshFlight runs one load for the concurrent callers of a key, as
// SingleFlight does, but never hands a caller the result of a load that began
// before the caller arrived. A caller that finds its key's load in flight
// waits for it to end and then shares the next load with every caller that
// arrived meanwhile. So at most one load of a key runs at a time, and every
// result a caller gets was read after it arrived: an answer is never older
// than the question.
//
// A load runs detached from its callers' contexts (bounded by LoadTimeout),
// so one caller's cancellation cannot fail the others; a caller whose own ctx
// ends first returns ctx.Err() and leaves the load to the rest. Nothing is
// kept once a load returns, its error included.
//
// The zero value is ready to use. Its owner keeps one for its lifetime and
// never copies it.
type FreshFlight[V any] struct {
	mu sync.Mutex
	// keys holds each key whose load is in flight, with the load the callers
	// that arrived since then wait for.
	keys map[string]*freshLoad[V]
}

// freshLoad is one load of a key and the callers waiting for it.
type freshLoad[V any] struct {
	// ctx is the context of the caller that asked first, whose load runs.
	ctx  context.Context
	load func(context.Context) (V, error)
	done chan struct{}
	val  V
	err  error
	// next is the load the callers arriving while this one is in flight
	// share; nil until one arrives.
	next *freshLoad[V]
}

// Do answers key from a load that began after this call did: the next load
// of key, which this call starts when no load of key is in flight.
func (f *FreshFlight[V]) Do(ctx context.Context, key string, load func(context.Context) (V, error)) (V, error) {
	f.mu.Lock()
	if f.keys == nil {
		f.keys = map[string]*freshLoad[V]{}
	}
	l, inFlight := f.keys[key]
	switch {
	case !inFlight:
		l = &freshLoad[V]{ctx: ctx, load: load, done: make(chan struct{})}
		f.keys[key] = l
		go f.run(key, l)
	case l.next == nil:
		l.next = &freshLoad[V]{ctx: ctx, load: load, done: make(chan struct{})}
		l = l.next
	default:
		l = l.next
	}
	f.mu.Unlock()
	select {
	case <-l.done:
		return l.val, l.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

// run runs l, and then each next load of key its callers wait for, one at a
// time, until no caller waits.
func (f *FreshFlight[V]) run(key string, l *freshLoad[V]) {
	for l != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), LoadTimeout)
		l.val, l.err = l.load(ctx)
		cancel()
		close(l.done)
		f.mu.Lock()
		if l = l.next; l != nil {
			f.keys[key] = l
		} else {
			delete(f.keys, key)
		}
		f.mu.Unlock()
	}
}
