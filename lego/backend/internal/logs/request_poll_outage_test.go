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
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// outageStore is a store of request lines that can go down, and records where
// each read it answered started.
type outageStore struct {
	lateRequestStore
	down  bool
	reads []time.Time
}

func (s *outageStore) setDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

func (s *outageStore) history(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
	s.mu.Lock()
	down := s.down
	if !down {
		s.reads = append(s.reads, q.Since)
	}
	s.mu.Unlock()
	if down {
		return nil, errLogHistoryDown
	}
	return s.lateRequestStore.history(ctx, ns, q)
}

// takeReads is the starts of the reads answered since the last call.
func (s *outageStore) takeReads() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	reads := s.reads
	s.reads = nil
	return reads
}

// outageTail opens a tail of store's request lines, in a synctest bubble, and
// answers what it sent since the last call.
func outageTail(t *testing.T, store *outageStore, q LogQuery) (sent func() []LogEntry) {
	t.Helper()
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	svc.History = store.history
	q.App, q.Types = "web", []string{LogTypeRequest}
	var got []LogEntry
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = svc.FollowLogs(ctx, q, func(e LogEntry) error {
			got = append(got, e)
			return nil
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	return func() []LogEntry {
		synctest.Wait()
		out := got
		got = nil
		return out
	}
}

func messagesOf(entries []LogEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Message
	}
	return out
}

func wantMessages(t *testing.T, when string, got []LogEntry, want ...string) {
	t.Helper()
	if !slices.Equal(messagesOf(got), want) {
		t.Fatalf("%s the tail sent %q, want %q", when, messagesOf(got), want)
	}
}

// A tail whose store was down for longer than a minute sends every request
// line written meanwhile once it is back: each once, oldest first (w4/867).
func TestRequestTailSendsWhatWasWrittenDuringAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{})
		time.Sleep(5 * time.Minute)
		store.add("web-1", time.Now(), "before")
		time.Sleep(3 * time.Second)
		wantMessages(t, "before the outage", sent(), "before")

		store.setDown(true)
		var want []string
		for i := range 10 {
			time.Sleep(30 * time.Second)
			instance := fmt.Sprintf("web-%d", 1+i%2)
			want = append(want, fmt.Sprintf("during %d", i))
			store.add(instance, time.Now(), want[i])
		}
		wantMessages(t, "during the outage", sent())

		store.setDown(false)
		time.Sleep(3 * time.Second)
		wantMessages(t, "after the outage", sent(), want...)

		store.add("web-1", time.Now(), "after")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent(), "after")
	})
}

// Several Traefik pods write one instance's request lines and each ships its
// own, so a line reaches the store after newer ones of the same instance. A
// tail sends it then, once (production, 2026-12-26: 7 to 29 of 130 were lost).
func TestRequestTailSendsLinesStoredAfterNewerOnesOfTheirInstance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{})
		time.Sleep(time.Minute)
		at := time.Now()
		store.add("web-1", at.Add(2*time.Second), "newer")
		time.Sleep(5 * time.Second)
		wantMessages(t, "at first", sent(), "newer")

		store.add("web-1", at.Add(time.Second), "late")
		store.add("web-1", at.Add(time.Second), "late too")
		time.Sleep(3 * time.Second)
		wantMessages(t, "once the late lines are stored", sent(), "late", "late too")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent())
	})
}

// The shipper holds the lines of an outage and retries with a backoff of up to
// five minutes, so they reach the store well after it answers reads again.
func TestRequestTailSendsOutageLinesShippedAfterTheStoreIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{})
		time.Sleep(time.Minute)
		store.setDown(true)
		time.Sleep(10 * time.Second)
		first := time.Now()
		time.Sleep(4 * time.Minute)
		second := time.Now()
		time.Sleep(10 * time.Second)
		store.setDown(false)
		time.Sleep(5 * time.Minute)
		wantMessages(t, "before the shipper's retry", sent())

		store.add("web-1", first, "first")
		store.add("web-2", second, "second")
		time.Sleep(3 * time.Second)
		wantMessages(t, "after the shipper's retry", sent(), "first", "second")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent())
	})
}

// A quiet tail's polls start about a minute back however long it is open, and
// again once an outage's late lines can no longer arrive.
func TestQuietRequestTailReadsStayShort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{Since: time.Now().Add(-30 * time.Minute)})
		short := func(when string) {
			t.Helper()
			sent()
			store.takeReads()
			time.Sleep(3 * time.Second)
			sent()
			reads := store.takeReads()
			if len(reads) == 0 {
				t.Fatalf("%s: the tail did not poll", when)
			}
			for _, since := range reads {
				if back := time.Since(since); back > time.Minute+10*time.Second {
					t.Errorf("%s: a read started %v back, want about a minute", when, back)
				}
			}
		}
		sent()
		short("just opened")
		store.add("web-1", time.Now(), "one")
		time.Sleep(time.Hour)
		short("an hour later")
		store.setDown(true)
		time.Sleep(10 * time.Minute)
		store.setDown(false)
		time.Sleep(storeTailLateWindow + time.Minute)
		short("after an outage")
	})
}

// A tail catches up on at most requestTailMaxAge of an outage, and tells its
// reader, whatever they filter by, what it skipped.
func TestRequestTailNamesWhatALongOutageCost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{StatusCode: []string{"500"}, Search: []string{"kept"}})
		time.Sleep(time.Minute + time.Second) // between two polls, so the last good one is known
		store.setDown(true)
		opened := time.Now()
		store.add("web-1", opened.Add(time.Minute), "kept, too old")
		time.Sleep(3 * time.Hour)
		store.add("web-1", time.Now().Add(-requestTailMaxAge/2), "kept, recent")
		wantMessages(t, "during the outage", sent())

		store.setDown(false)
		time.Sleep(3 * time.Second)
		got := sent()
		if len(got) != 2 || !isMissedRequests(got[0]) || got[1].Message != "kept, recent" {
			t.Fatalf("after the outage the tail sent %q, want the notice and the recent line", messagesOf(got))
		}
		until, err := time.Parse(time.RFC3339Nano, got[0].Timestamp)
		if back := time.Since(until); err != nil || back < requestTailMaxAge || back > requestTailMaxAge+5*time.Second {
			t.Errorf("the notice is stamped %v back (%v), want where the tail went on", back, err)
		}
		from := opened.Add(-storeTailOverlap - time.Second).UTC()
		if !strings.Contains(got[0].Message, until.Format(time.RFC3339)) || !strings.Contains(got[0].Message, from.Format(time.RFC3339)) {
			t.Errorf("the notice %q does not name the span from %v to %v", got[0].Message, from, until)
		}
		time.Sleep(20 * time.Minute)
		wantMessages(t, "later", sent())
	})
}

// A backlog of more than requestTailMaxLines is cut off there, and the reader
// is told before the tail goes on with new lines.
func TestRequestTailBoundsABusyServicesBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{})
		time.Sleep(time.Minute)
		sent()
		store.setDown(true)
		down := time.Now()
		time.Sleep(10 * time.Minute)
		const backlog = 3 * requestTailMaxLines
		for i := range backlog {
			store.add("web-1", down.Add(time.Duration(i)*time.Second/30), fmt.Sprintf("line %d", i))
		}
		sent()
		store.takeReads()
		store.setDown(false)
		time.Sleep(20 * time.Second)
		got := sent()
		if reads, most := len(store.takeReads()), requestTailMaxLines/maxLogLimit+40; reads > most {
			t.Errorf("catching up took %d reads, want at most %d", reads, most)
		}
		last := len(got) - 1
		if last < requestTailMaxLines/2 || last > requestTailMaxLines || !isMissedRequests(got[last]) {
			t.Fatalf("the tail sent %d lines ending in %q, want about %d and the notice", len(got), got[max(last, 0)].Message, requestTailMaxLines)
		}
		for i, e := range got[:last] {
			if want := fmt.Sprintf("line %d", i); e.Message != want {
				t.Fatalf("line %d sent is %q, want %q", i, e.Message, want)
			}
		}
		store.add("web-1", time.Now(), "live")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "after the notice", sent(), "live")
	})
}

// A service that writes more than a page a minute is followed line by line.
func TestRequestTailKeepsUpWithABusyService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{})
		var want []string
		for i := range 60 * 40 {
			time.Sleep(25 * time.Millisecond)
			want = append(want, fmt.Sprintf("line %d", i))
			store.add("web-1", time.Now(), want[i])
		}
		time.Sleep(3 * time.Second)
		wantMessages(t, "in a minute", sent(), want...)
	})
}

// A tail past its endTime reads nothing more, so it has nothing to miss.
func TestRequestTailPastItsEndStaysSilent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		sent := outageTail(t, store, LogQuery{End: time.Now().Add(time.Minute)})
		time.Sleep(10 * time.Second)
		store.add("web-1", time.Now(), "inside")
		time.Sleep(3 * time.Hour)
		wantMessages(t, "three hours later", sent(), "inside")
	})
}

// A tail given a start sends the request lines stored since then, as it does
// app lines: the Render CLI and the mobile app reconnect with their last line's
// timestamp there, and the browser with its Last-Event-ID (w4/868).
func TestRequestTailStartsWhereItWasAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		opened := time.Now()
		store.add("web-1", opened.Add(-40*time.Minute), "before the start")
		store.add("web-1", opened.Add(-10*time.Minute), "ten minutes back")
		store.add("web-2", opened.Add(-9*time.Minute), "nine minutes back")
		store.add("web-1", opened.Add(-10*time.Second), "ten seconds back")
		sent := outageTail(t, store, LogQuery{Since: opened.Add(-30 * time.Minute)})
		wantMessages(t, "when it opened", sent(), "ten minutes back", "nine minutes back", "ten seconds back")
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent())
	})
}

// A start further back than a tail catches up is named, not passed over.
func TestRequestTailNamesWhatItsStartAskedForAndDidNotGet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &outageStore{}
		opened := time.Now()
		store.add("web-1", opened.Add(-2*time.Hour), "two hours back")
		store.add("web-1", opened.Add(-30*time.Minute), "half an hour back")
		start := opened.Add(-3 * time.Hour)
		sent := outageTail(t, store, LogQuery{Since: start})
		got := sent()
		if len(got) != 2 || !isMissedRequests(got[0]) || got[1].Message != "half an hour back" {
			t.Fatalf("the tail sent %q, want the notice and the line inside its bound", messagesOf(got))
		}
		for _, at := range []time.Time{start, opened.Add(-requestTailMaxAge)} {
			if !strings.Contains(got[0].Message, at.UTC().Format(time.RFC3339)) {
				t.Errorf("the notice %q does not name %v", got[0].Message, at.UTC())
			}
		}
		time.Sleep(10 * time.Minute)
		wantMessages(t, "later", sent())
	})
}

// A tail given no start, or opened beside a history read, begins about a minute
// back, and says nothing about what came before.
func TestRequestTailWithoutAReplayBeginsAMinuteBack(t *testing.T) {
	for name, q := range map[string]func(now time.Time) LogQuery{
		"no start":       func(time.Time) LogQuery { return LogQuery{} },
		"beside history": func(now time.Time) LogQuery { return LogQuery{Since: now.Add(-3 * time.Hour), noReplay: true} },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := &outageStore{}
				opened := time.Now()
				store.add("web-1", opened.Add(-10*time.Minute), "ten minutes back")
				store.add("web-1", opened.Add(-10*time.Second), "ten seconds back")
				sent := outageTail(t, store, q(opened))
				wantMessages(t, "when it opened", sent(), "ten seconds back")
				if first := store.takeReads()[0]; time.Since(first) > storeTailOverlap {
					t.Errorf("the first read started %v back, want a minute", time.Since(first))
				}
			})
		})
	}
}

// The dashboard's URL, which asks for no replay, still resumes from the
// Last-Event-ID the browser adds when its stream drops, and from the time it
// names itself when it opens a new one.
func TestRequestTailResumesFromTheLastEventID(t *testing.T) {
	now := time.Now().UTC()
	store := &outageStore{}
	store.add("web-1", now.Add(-20*time.Minute), "sent before the drop")
	store.add("web-1", now.Add(-10*time.Minute), "ten minutes back")
	store.add("web-1", now.Add(-10*time.Second), "ten seconds back")
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	svc.RequestPollInterval = 5 * time.Millisecond
	svc.History = store.history
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	path := func(replay string) string {
		return "/v1/logs/subscribe?ownerId=tea-a&resource=web&type=request&replayRequests=" + url.QueryEscape(replay) +
			"&startTime=" + url.QueryEscape(now.Add(-30*time.Minute).Format(time.RFC3339Nano))
	}
	back := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339Nano) }

	for _, tc := range []struct {
		name, replay, lastEventID string
		want                      []string
	}{
		{"first connect", "false", "", []string{"ten seconds back"}},
		{"reconnect", "false", back(15 * time.Minute), []string{"ten minutes back", "ten seconds back"}},
		// A stream the dashboard opens anew for the same view (w4/872).
		{"reopened", back(15 * time.Minute), "", []string{"ten minutes back", "ten seconds back"}},
		{"reopened from before its window", back(3 * time.Hour), "", []string{"sent before the drop", "ten minutes back", "ten seconds back"}},
		{"reopened by a clock running fast", back(-time.Hour), "", []string{"ten seconds back"}},
		{"reopened, then reconnected", back(25 * time.Minute), back(5 * time.Minute), []string{"ten seconds back"}},
	} {
		got, _ := subscribeCollect(t, srv.URL, "sse", path(tc.replay), tc.lastEventID, len(tc.want), 80*time.Millisecond)
		if _, msgs := renderLogIDsAndMessages(got); !slices.Equal(msgs, tc.want) {
			t.Errorf("%s sent %v, want %v", tc.name, msgs, tc.want)
		}
	}
}
