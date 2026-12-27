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
	"errors"
	"testing"
)

// tallyReceiver adds each receipt's batch once, as the store does, and can lose
// the answer of a batch it added.
type tallyReceiver struct {
	receipts   map[string]bool
	total      map[string]int64
	fail       bool
	loseAnswer bool
}

func (r *tallyReceiver) receive(_ context.Context, receipt string, sums map[string]int64) error {
	if r.fail {
		return errors.New("away")
	}
	if !r.receipts[receipt] {
		r.receipts[receipt] = true
		for k, n := range sums {
			r.total[k] += n
		}
	}
	if r.loseAnswer {
		return errors.New("the answer was lost")
	}
	return nil
}

func newTallyReceiver() *tallyReceiver {
	return &tallyReceiver{receipts: map[string]bool{}, total: map[string]int64{}}
}

// TestATallyAddsWhatItCountedOnce: across a receiver that is away, one that adds
// a batch and loses the answer, and counts that arrive between the tries.
func TestATallyAddsWhatItCountedOnce(t *testing.T) {
	r := newTallyReceiver()
	tally := NewTally(10, r.receive)
	ctx := t.Context()
	tally.Add("a", 100)
	r.fail = true
	if tally.Flush(ctx) == nil {
		t.Fatal("a failed batch was taken as added")
	}
	tally.Add("a", 20)
	r.fail, r.loseAnswer = false, true
	if tally.Flush(ctx) == nil {
		t.Fatal("a lost answer was taken as an answer")
	}
	tally.Add("b", 3)
	r.loseAnswer = false
	for range 2 {
		if err := tally.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if r.total["a"] != 120 || r.total["b"] != 3 {
		t.Errorf("added %v, want a 120 and b 3", r.total)
	}
}

func TestATallyIsBoundedWhileItsReceiverIsAway(t *testing.T) {
	r := newTallyReceiver()
	tally := NewTally(2, r.receive)
	for _, k := range []string{"a", "b", "c"} {
		tally.Add(k, 1)
	}
	tally.Add("a", 7) // a key already held still counts
	if err := tally.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(r.total) != 2 || r.total["a"] != 8 || r.total["b"] != 1 {
		t.Errorf("added %v, want a 8 and b 1: only a new key past the bound is dropped", r.total)
	}
}
