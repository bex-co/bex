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

package objectstorage

import (
	"context"
	"crypto/rand"
	"sync"
)

// Tally sums bytes by key in memory and hands them on in batches. Adding costs
// one map write and never fails. Each batch has a receipt, and a batch whose
// answer was an error is sent again unchanged under the same receipt before any
// newer one: the receiver may have added it and lost only the answer, and tells
// by the receipt. So what is added is added once.
type Tally[K comparable] struct {
	// max bounds the keys held while the receiver is away; past it a new key is
	// dropped, which undercounts.
	max  int
	send func(ctx context.Context, receipt string, sums map[K]int64) error

	mu      sync.Mutex
	pending map[K]int64

	// flushing makes one flush run at a time; unsent and receipt are the batch
	// cut from pending that is not known to have been added.
	flushing sync.Mutex
	unsent   map[K]int64
	receipt  string
}

// NewTally returns a tally that holds up to max keys and hands batches to send.
func NewTally[K comparable](max int, send func(ctx context.Context, receipt string, sums map[K]int64) error) *Tally[K] {
	return &Tally[K]{max: max, send: send, pending: map[K]int64{}}
}

// Add counts n under k.
func (t *Tally[K]) Add(k K, n int64) {
	if n <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, held := t.pending[k]; !held && len(t.pending) >= t.max {
		return
	}
	t.pending[k] += n
}

// Flush hands on what has been counted. After an error the batch is kept.
func (t *Tally[K]) Flush(ctx context.Context) error {
	t.flushing.Lock()
	defer t.flushing.Unlock()
	if t.unsent != nil {
		if err := t.sendUnsent(ctx); err != nil {
			return err
		}
	}
	t.mu.Lock()
	batch := t.pending
	t.pending = map[K]int64{}
	t.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	t.unsent, t.receipt = batch, rand.Text()
	return t.sendUnsent(ctx)
}

func (t *Tally[K]) sendUnsent(ctx context.Context) error {
	if err := t.send(ctx, t.receipt, t.unsent); err != nil {
		return err
	}
	t.unsent = nil
	return nil
}
