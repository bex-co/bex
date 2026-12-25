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
	"cmp"
	"context"
	"math/rand/v2"
	"time"
)

// Contention paces the tries of one optimistic write: a compare-and-set or a
// resourceVersion-locked patch that reads again when a concurrent write landed
// first. Of the writers that try at once one wins, so without a wait writers
// that started together collide again on every try, and with more of them than
// tries some lose them all (w34-routine/593: 6 calls at once, 4 tries). After a
// loss the next try waits a random time, up to a limit that doubles with each
// loss. The zero value is ready to use, for one write.
type Contention struct {
	// Bound is how long the write keeps trying after its first loss, when a try
	// takes long enough that ContentionBound, the default, lets too few win.
	Bound  time.Duration
	losses int
	until  time.Time // the bound after the first loss
}

const (
	contentionFirstWait = 50 * time.Millisecond
	contentionMaxWait   = 500 * time.Millisecond

	// ContentionBound is how long a write keeps trying after its first loss,
	// unless it sets its own bound, so one that never wins still ends. 20
	// writers at once are done in about two seconds when a try takes 100 ms.
	ContentionBound = 5 * time.Second
	// contentionMinTries is how many tries a write gets when each takes so long
	// that the bound allows fewer.
	contentionMinTries = 5
)

// Wait is called after a try that lost, and returns when the next may start. It
// answers outlasted when the write has had its tries, and ctx's error when ctx
// ends first.
func (c *Contention) Wait(ctx context.Context, outlasted error) error {
	if c.losses == 0 {
		c.until = time.Now().Add(cmp.Or(c.Bound, ContentionBound))
	}
	wait := rand.N(min(contentionFirstWait<<min(c.losses, 10), contentionMaxWait))
	c.losses++
	if c.losses >= contentionMinTries && time.Now().Add(wait).After(c.until) {
		return outlasted
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
