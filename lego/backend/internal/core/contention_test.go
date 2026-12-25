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
	"testing"
	"testing/synctest"
	"time"
)

var errOutlasted = errors.New("outlasted")

// lose loses every try of one write, each taking try, until it is ended.
func lose(ctx context.Context, c Contention, try time.Duration) (tries int, took time.Duration, err error) {
	began := time.Now()
	for err == nil {
		tries++
		time.Sleep(try)
		err = c.Wait(ctx, errOutlasted)
	}
	return tries, time.Since(began), err
}

func TestContentionEndsAWriteThatNeverWins(t *testing.T) {
	for name, tc := range map[string]struct {
		bound time.Duration
		try   time.Duration
		least time.Duration
		most  time.Duration
	}{
		// The bound starts after the first try and may end just before the last.
		"quick tries end within the bound": {try: 10 * time.Millisecond, most: 2*10*time.Millisecond + ContentionBound},
		"a bound of the write's own":       {bound: 20 * time.Second, try: 10 * time.Millisecond, least: 19 * time.Second, most: 2*10*time.Millisecond + 20*time.Second},
		// Each of the four waits between five tries is under its limit.
		"slow tries still get five": {try: 3 * time.Second, most: 5*3*time.Second + 750*time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tries, took, err := lose(t.Context(), Contention{Bound: tc.bound}, tc.try)
				if !errors.Is(err, errOutlasted) {
					t.Fatalf("err = %v, want the caller's refusal", err)
				}
				if tries < contentionMinTries || took < tc.least || took > tc.most {
					t.Fatalf("%d tries in %s, want at least %d in %s to %s", tries, took, contentionMinTries, tc.least, tc.most)
				}
			})
		})
	}
}

func TestContentionEndsWithItsRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, took, err := lose(ctx, Contention{}, 0)
		if !errors.Is(err, context.DeadlineExceeded) || took != time.Second {
			t.Fatalf("err = %v after %s, want the request's deadline at 1s", err, took)
		}
	})
}
