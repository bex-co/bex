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
	"maps"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// lateRequestStore is a store of request lines, labelled by instance, that
// answers a history read the way Loki does: the lines at or after the
// query's since, oldest first, capped at its limit.
type lateRequestStore struct {
	mu    sync.Mutex
	lines []LogEntry
}

func (s *lateRequestStore) add(instance string, at time.Time, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, LogEntry{
		Timestamp: at.UTC().Format(time.RFC3339Nano), // as the store's reader stamps them
		Message:   message,
		Labels:    map[string]string{LabelInstance: instance, LabelType: LogTypeRequest},
	})
}

func (s *lateRequestStore) history(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []LogEntry
	for _, e := range s.lines {
		ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil || ts.Before(q.Since) {
			continue
		}
		if !q.End.IsZero() && ts.After(q.End) {
			continue
		}
		e.Labels = maps.Clone(e.Labels) // the tail rewrites a line's labels in place
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	if q.Limit > 0 && int64(len(out)) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

// The request-lines poll is a multi-instance tail in one poller: each
// instance's lines reach the store in the order it wrote them, but two
// instances' do not (w36/m1046's rule, which the sandbox group's tail
// already keeps with a cursor per sandbox). A line of one instance must
// therefore not move another's cursor: a request line that reaches the
// store after a newer line of another instance was already sent is still
// sent, once — never dropped as older than the newest line sent.
func TestRequestPollSendsALateLineOfAnotherInstance(t *testing.T) {
	base := time.Now().Add(-30 * time.Second).Truncate(time.Second)
	store := &lateRequestStore{}
	store.add("pod-a", base.Add(10*time.Second), "GET /a-late 200")

	svc := &Service{RequestPollInterval: 5 * time.Millisecond}
	svc.History = store.history

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := make(chan LogEntry, 100)
	go svc.pollRequestLogs(ctx, LogQuery{Since: base}, "ns", ch)

	recv := func(want string) {
		t.Helper()
		select {
		case e := <-ch:
			if e.Message != want {
				t.Fatalf("polled line = %q, want %q", e.Message, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no polled line within 5s, want %q", want)
		}
	}

	recv("GET /a-late 200")

	// Instance B's line is older than the line just sent, but reaches the
	// store only now — the ordinary skew of two pods' shippers.
	store.add("pod-b", base.Add(9*time.Second), "GET /b-older 200")
	recv("GET /b-older 200")

	// And the tail keeps following: fresh lines of either instance arrive,
	// each once.
	store.add("pod-a", base.Add(11*time.Second), "GET /a-next 200")
	store.add("pod-b", base.Add(12*time.Second), "GET /b-next 200")
	recv("GET /a-next 200")
	recv("GET /b-next 200")

	// Nothing is resent while the poll keeps scanning from behind.
	select {
	case e := <-ch:
		t.Fatalf("duplicate polled line %q (%s)", e.Message, e.Timestamp)
	case <-time.After(150 * time.Millisecond):
	}
}
