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

package logs

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A shipper holds the lines of a log store outage and retries for minutes after
// the store is back. These tests hold the tails of a sandbox group and of a
// one-off job to sending them, each once (w4/868).

// pollFor polls the group's tail every interval for d, a poll that is behind at
// once, as runStoreTail does.
func (r *sandboxTailRun) pollFor(t *testing.T, d time.Duration) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(DefaultRequestPollInterval) {
		r.catchUp(t)
	}
}

// outage takes the store down for d.
func (r *sandboxTailRun) outage(t *testing.T, d time.Duration) {
	t.Helper()
	r.fail = true
	r.pollFor(t, d)
	r.fail = false
}

func TestSandboxGroupTailSendsLinesShippedAfterAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opened := time.Now()
		r := newSandboxTailRun(opened, time.Time{}, opened, sbxMine, sbxJoiner)
		r.add(sbxMine, opened, "mine before")
		r.pollFor(t, 5*time.Minute)
		r.wantLines(t, "before the outage", "mine before")

		down := time.Now()
		r.outage(t, 4*time.Minute)
		// One sandbox's shipper is back at once, the other's in five minutes. The
		// line sent first must not hide the older ones that come after it.
		r.add(sbxMine, down.Add(time.Minute), "mine during")
		r.pollFor(t, time.Minute)
		r.add(sbxMine, time.Now(), "mine after")
		r.pollFor(t, 4*time.Minute)
		r.wantLines(t, "before the other shipper's retry", "mine during", "mine after")

		r.add(sbxJoiner, down.Add(30*time.Second), "joiner first")
		r.add(sbxJoiner, down.Add(2*time.Minute), "joiner second")
		r.add(sbxJoiner, time.Now(), "joiner now")
		r.pollFor(t, 10*time.Second)
		r.wantLines(t, "after it", "joiner first", "joiner second", "joiner now")
		r.pollFor(t, 10*time.Minute)
		r.wantLines(t, "later")

		r.poll(t)
		if back := time.Since(r.reads[0].Since); len(r.reads) != 1 || back > storeTailOverlap+DefaultRequestPollInterval {
			t.Errorf("once late lines can no longer arrive a poll takes %d reads from %v back, want one from a minute", len(r.reads), back)
		}
	})
}

// A sandbox that ended during the outage stays in the tail's membership until
// its lines can no longer arrive.
func TestSandboxGroupTailKeepsASandboxThatEndedInAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opened := time.Now()
		r := newSandboxTailRun(opened, time.Time{}, opened, sbxMine, sbxJoiner)
		r.pollFor(t, 5*time.Minute)
		down := time.Now()
		r.outage(t, 4*time.Minute)
		r.pollFor(t, 5*time.Minute)
		r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: time.Now()})
		r.pollFor(t, 10*time.Second)
		if since := r.tail.recheckSince(); since.After(down) {
			t.Errorf("a refresh lists the sandboxes since %v after the outage began, want no later than it", since.Sub(down))
		}
		r.pollFor(t, storeTailLateWindow)
		r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: time.Now()})
		r.poll(t)
		if back := time.Since(r.tail.recheckSince()); back > storeTailOverlap+DefaultRequestPollInterval {
			t.Errorf("long after the outage a refresh lists the sandboxes since %v back, want about a minute", back)
		}
	})
}

// A busy sandbox beside quiet ones makes a poll no longer while late lines may
// still arrive: only the sandboxes the tail has passed are read again.
func TestSandboxGroupTailLateReadsStayShortInABusyGroup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opened := time.Now()
		r := newSandboxTailRun(opened, time.Time{}, opened, sbxMine, sbxJoiner)
		r.pollFor(t, time.Minute)
		down := time.Now()
		r.outage(t, 5*time.Minute)
		const backlog = 30 * maxLogLimit
		r.busy(sbxMine, down, time.Now(), backlog)
		r.catchUp(t)
		if got := len(r.take()); got != backlog {
			t.Fatalf("catching up sent %d lines, want %d", got, backlog)
		}
		for i := range 30 {
			r.add(sbxMine, time.Now(), fmt.Sprintf("busy %d", i))
			r.catchUp(t)
			if len(r.reads) > 6 {
				t.Fatalf("a poll took %d reads while waiting for late lines", len(r.reads))
			}
			time.Sleep(DefaultRequestPollInterval)
		}
		if got := len(r.take()); got != 30 {
			t.Errorf("the busy sandbox's tail sent %d new lines, want 30", got)
		}
		// The quiet one's whole backlog lands at last, and is sent in order.
		var want []string
		for i := range 25 * maxLogLimit {
			want = append(want, fmt.Sprintf("late %04d", i))
			r.add(sbxJoiner, down.Add(time.Duration(i)*10*time.Millisecond), want[i])
		}
		r.catchUp(t)
		r.wantLines(t, "after the quiet sandbox's shipper came back", want...)
	})
}

func TestJobTailSendsLinesShippedAfterAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		var reads []LogQuery
		svc := jobLogsService(&reads)
		svc.History = store.history
		ctx, cancel := context.WithCancel(core.WithIdentity(t.Context(), core.Identity{Subject: "alice", Method: "session"}))
		done := make(chan struct{})
		var got []LogEntry
		go func() {
			defer close(done)
			_ = svc.FollowLogs(ctx, LogQuery{App: jobLogID}, func(e LogEntry) error {
				got = append(got, e)
				return nil
			})
		}()
		defer func() { cancel(); <-done }()
		sent := func() []LogEntry {
			synctest.Wait()
			out := got
			got = nil
			return out
		}

		store.add("job-1", time.Now(), "before")
		time.Sleep(5 * time.Minute)
		wantMessages(t, "before the outage", sent(), "before")
		store.setDown(true)
		time.Sleep(time.Minute)
		during := time.Now()
		time.Sleep(time.Minute)
		store.setDown(false)
		time.Sleep(3 * time.Minute)
		store.add("job-1", during, "during")
		time.Sleep(3 * time.Second)
		wantMessages(t, "after the shipper's retry", sent(), "during")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent())

		store.takeReads()
		time.Sleep(3 * time.Second)
		sent()
		for _, since := range store.takeReads() {
			if back := time.Since(since); back > storeTailOverlap+10*time.Second {
				t.Errorf("once late lines can no longer arrive a read started %v back, want about a minute", back)
			}
		}
	})
}
