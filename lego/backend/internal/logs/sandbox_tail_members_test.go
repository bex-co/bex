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
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A sandbox group's live tail follows sandboxes that write independently and
// come and go (w36/m1046). These tests hold it to sending each line of each of
// them once, whatever the others have already sent.

const sbxJoiner = "sbx-d4b2c0j5lhkc73a1b9j0"

// sandboxTailRun drives a sandbox group's tail one poll at a time, with the membership
// each refresh answers.
type sandboxTailRun struct {
	svc   *Service
	store *sandboxMemoryStore
	tail  *sandboxTail
	ns    string
	// reads are the queries of the last poll or catchUp.
	reads []LogQuery
	fail  bool // the store is down
	got   []LogEntry
}

func newSandboxTailRun(since, end, checkedAt time.Time, sandboxes ...string) *sandboxTailRun {
	r := &sandboxTailRun{store: &sandboxMemoryStore{}, ns: "tea-m1046" + sbxSandboxs}
	r.svc = sandboxTailService(func(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
		r.reads = append(r.reads, q)
		if r.fail {
			return nil, errors.New("store down")
		}
		return r.store.history(ctx, ns, q)
	}, nil)
	r.tail = newSandboxTail(LogQuery{Since: since, End: end, sandboxes: sandboxes}, checkedAt)
	return r
}

func (r *sandboxTailRun) add(sandbox string, at time.Time, msg string) {
	r.store.add(r.ns, sandbox, "info", at, msg)
}

func (r *sandboxTailRun) poll(t *testing.T) (behind bool) {
	t.Helper()
	r.reads = nil
	most := storeTailMaxPages
	if time.Now().Before(r.tail.lateUntil) {
		most *= 2 // lateSandboxes' read, then the others'
	}
	behind, err := r.svc.drainSandboxTail(context.Background(), tailTarget{resource: sbxGroup, namespace: r.ns}, r.tail, func(e LogEntry) error {
		r.got = append(r.got, e)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.reads) > most {
		t.Fatalf("one poll read %d pages, want at most %d", len(r.reads), most)
	}
	return behind
}

// catchUp polls until the tail is not behind, as runStoreTail does at once.
func (r *sandboxTailRun) catchUp(t *testing.T) {
	t.Helper()
	var reads []LogQuery
	for range 200 {
		behind := r.poll(t)
		reads = append(reads, r.reads...)
		if !behind {
			r.reads = reads
			return
		}
	}
	t.Fatal("the tail never caught up")
}

func (r *sandboxTailRun) take() []string {
	msgs := make([]string, len(r.got))
	for i, e := range r.got {
		msgs[i] = e.Message
	}
	r.got = nil
	return msgs
}

func (r *sandboxTailRun) wantLines(t *testing.T, when string, want ...string) {
	t.Helper()
	if got := r.take(); !slices.Equal(got, want) {
		t.Errorf("%s: sent %v, want %v", when, got, want)
	}
}

// busy writes n lines of sandbox, evenly spread over [from, to).
func (r *sandboxTailRun) busy(sandbox string, from, to time.Time, n int) {
	step := to.Sub(from) / time.Duration(n)
	for i := range n {
		r.add(sandbox, from.Add(time.Duration(i)*step), fmt.Sprintf("%s-%04d", sandbox[len(sandbox)-2:], i))
	}
}

// The milestone's case on every transport: A's line was sent before B joined,
// and B's first line is older. The client gets A and both of B's lines once
// each, B ended or not, over many refreshes, and they are the lines each
// sandbox's own history holds on REST, GraphQL and MCP.
func TestSandboxGroupTailSendsAJoinersFirstLines(t *testing.T) {
	for _, transport := range []string{"ws", "sse", "ndjson"} {
		for _, ended := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/ended=%v", transport, ended), func(t *testing.T) {
				now := time.Now().UTC().Truncate(time.Millisecond)
				ws := "tea-m1046"
				a := scriptedSandbox{id: sbxMine, createdAt: now.Add(-time.Minute)}
				b := scriptedSandbox{id: sbxJoiner, createdAt: now.Add(-5 * time.Second)}
				if ended {
					b.terminatedAt = now.Add(-500 * time.Millisecond)
				}
				sb := &scriptedSandboxes{workspace: ws, timed: []scriptedSandbox{a}}
				mem := &sandboxMemoryStore{}
				mem.add(ws+sbxSandboxs, sbxMine, "info", now.Add(-3*time.Second), "a")
				svc := sandboxTailService(mem.history, memoPoisoningSandboxes{sb})
				svc.RevalidateInterval = 20 * time.Millisecond
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				srv := httptest.NewServer(mux)
				t.Cleanup(srv.Close)

				start := now.Add(-10 * time.Second)
				tail := openLiveTail(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+url.QueryEscape(start.Format(time.RFC3339Nano)))
				got := []renderLog{tail.nextLog(t)}
				if got[0].Message != "a" {
					t.Fatalf("first frame = %+v, want a", got[0])
				}
				mem.add(ws+sbxSandboxs, sbxJoiner, "info", now.Add(-4*time.Second), "b-first")
				mem.add(ws+sbxSandboxs, sbxJoiner, "info", now.Add(-time.Second), "b-later")
				sb.mu.Lock()
				sb.timed = append(sb.timed, b)
				sb.mu.Unlock()
				got = append(got, tail.nextLog(t), tail.nextLog(t))

				_, before := sb.callCount()
				waitFor(t, func() bool { _, fresh := sb.callCount(); return fresh >= before+4 })
				select {
				case l := <-tail.logs:
					t.Fatalf("a later refresh sent %+v again", l)
				default:
				}

				sent := map[string][]string{} // sandbox -> its line ids, in order
				for _, l := range got {
					id := renderLogLabel(l, LabelSandbox)
					sent[id] = append(sent[id], l.ID)
				}
				end := now.Add(-time.Millisecond)
				for id, want := range map[string]int{sbxMine: 1, sbxJoiner: 2} {
					for surface, ids := range sandboxHistoryIDs(t, svc, id, start, end) {
						if len(ids) != want || !slices.Equal(ids, sent[id]) {
							t.Errorf("%s history of %s holds %v, the tail sent %v", surface, id, ids, sent[id])
						}
					}
				}
			})
		}
	}
}

// sandboxHistoryIDs is the line ids one sandbox's history holds between start
// and end, oldest first, on each read surface.
func sandboxHistoryIDs(t *testing.T, svc *Service, sandbox string, start, end time.Time) map[string][]string {
	t.Helper()
	from, to := start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano)
	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&sandbox="+sandbox+"&direction=forward&startTime="+url.QueryEscape(from)+"&endTime="+url.QueryEscape(to))
	var rest renderLogList
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
		t.Fatalf("REST /v1/logs = %d %s", rec.Code, rec.Body)
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
		`{ logs(resource: %q, sandbox: [%q], direction: "forward", startTime: %q, endTime: %q) { logs { id message } } }`, sbxGroup, sandbox, from, to)})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL logs: %v", res.Errors)
	}
	raw, _ := json.Marshal(res.Data.(map[string]any)["logs"])
	var gql renderLogList
	if err := json.Unmarshal(raw, &gql); err != nil {
		t.Fatal(err)
	}
	out, err := mcpClient(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{sbxGroup}, "sandbox": []string{sandbox}, "direction": "forward", "startTime": from, "endTime": to,
	}})
	if err != nil || out.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, out)
	}
	var viaMCP renderLogList
	if err := json.Unmarshal([]byte(out.Content[0].(*mcp.TextContent).Text), &viaMCP); err != nil {
		t.Fatal(err)
	}
	ids := map[string][]string{}
	for surface, page := range map[string]renderLogList{"REST": rest, "GraphQL": gql, "MCP": viaMCP} {
		ids[surface], _ = renderLogIDsAndMessages(page.Logs)
	}
	return ids
}

// In a busy group the tail's own reads start only a couple of seconds back, so
// a joiner's earlier lines come from a read of that sandbox alone, up to there.
func TestSandboxTailCatchesUpOnlyTheJoinersInABusyGroup(t *testing.T) {
	now := time.Now().UTC()
	r := newSandboxTailRun(now.Add(-2*time.Minute), time.Time{}, now.Add(-90*time.Second), sbxMine)
	const lines = 3 * storeTailOverlapLines
	r.busy(sbxMine, now.Add(-85*time.Second), now.Add(-time.Second), lines)
	r.catchUp(t)
	if got := r.take(); len(got) != lines {
		t.Fatalf("the first sandbox sent %d lines, want %d", len(got), lines)
	}
	position := r.tail.next()

	// The joiner started and ended between the two refreshes.
	r.add(sbxJoiner, now.Add(-88*time.Second), "j-1")
	r.add(sbxJoiner, now.Add(-70*time.Second), "j-2")
	r.add(sbxJoiner, now.Add(-500*time.Millisecond), "j-3")
	refreshed := now.Add(-400 * time.Millisecond)
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: refreshed})
	r.catchUp(t)
	r.wantLines(t, "after the joiner's refresh", "j-1", "j-2", "j-3")

	first := r.reads[0]
	if !slices.Equal(first.sandboxes, []string{sbxJoiner}) || !first.Since.Equal(now.Add(-90*time.Second)) || first.End.IsZero() || first.End.After(position) {
		t.Errorf("the catch-up read %v over [%s, %s], want the joiner alone from the refresh before to the tail's position %s", first.sandboxes, first.Since, first.End, position)
	}
	for _, q := range r.reads[1:] {
		if q.Since.Before(first.End) {
			t.Errorf("a read of %v starts at %s, before the tail's position: only the joiner is caught up", q.sandboxes, q.Since)
		}
	}

	// Later refreshes and polls send nothing again, and the catch-up is over.
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: refreshed.Add(time.Millisecond)})
	r.catchUp(t)
	r.wantLines(t, "after another refresh")
	if want := storeTailOverlapLines/maxLogLimit + 2; len(r.reads) > want {
		t.Errorf("a caught-up poll of a busy group read %d pages, want at most %d", len(r.reads), want)
	}
	// Once the refresh after that no longer answers the ended joiner, no read
	// names it.
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine}, asked: refreshed.Add(2 * time.Millisecond)})
	r.catchUp(t)
	for _, q := range r.reads {
		if slices.Contains(q.sandboxes, sbxJoiner) {
			t.Errorf("a read still names the sandbox the refresh dropped: %v", q.sandboxes)
		}
	}
}

// The refresh reaches back to the one before it, however late it comes, so a
// sandbox that lived only between the two is among its answers.
func TestSandboxTailRefreshReachesBackToTheOneBefore(t *testing.T) {
	now := time.Now().UTC()
	opened := now.Add(-3 * time.Minute)
	r := newSandboxTailRun(now.Add(-10*time.Minute), time.Time{}, opened, sbxMine)
	r.add(sbxMine, now.Add(-time.Second), "a")
	r.catchUp(t)
	if since := r.tail.recheckSince(); since.After(opened) {
		t.Fatalf("the refresh looks back to %s, want the refresh before it, %s", since, opened)
	}
	r.take()
	r.add(sbxJoiner, opened.Add(2*time.Second), "j-1")
	refreshed := now.Add(-100 * time.Millisecond)
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: refreshed})
	r.catchUp(t)
	r.wantLines(t, "after a late refresh", "j-1")
	if since := r.tail.recheckSince(); since.After(refreshed) || since.Before(now.Add(-storeTailOverlap-time.Second)) {
		t.Errorf("the next refresh looks back to %s, want about a minute", since)
	}
}

// A line that reaches the store after another sandbox's later one was sent is
// still sent, once, in quiet and busy groups and on a tail naming two sandboxes.
func TestSandboxTailSendsALateLineOfASandboxItFollows(t *testing.T) {
	now := time.Now().UTC()
	r := newSandboxTailRun(now.Add(-time.Minute), time.Time{}, now.Add(-time.Second), sbxMine, sbxJoiner)
	same := now.Add(-3 * time.Second)
	r.add(sbxMine, same, "a")
	r.catchUp(t)
	r.add(sbxJoiner, now.Add(-4*time.Second), "late")
	r.add(sbxJoiner, same, "same instant")
	r.catchUp(t)
	r.catchUp(t)
	r.wantLines(t, "a quiet group", "a", "late", "same instant")

	r.busy(sbxMine, now.Add(-2*time.Second), now.Add(-time.Second), 5*storeTailOverlapLines)
	r.catchUp(t)
	r.take()
	r.add(sbxJoiner, now.Add(-1010*time.Millisecond), "late again")
	r.catchUp(t)
	r.catchUp(t)
	r.wantLines(t, "a busy group", "late again")

	// One source has one order: its tail never reads back past its last line.
	single := newSandboxTailRun(now.Add(-time.Minute), time.Time{}, now, sbxMine)
	single.add(sbxMine, same, "a")
	single.catchUp(t)
	single.catchUp(t)
	if got := single.reads[0].Since; !got.Equal(same) {
		t.Errorf("a tail of one sandbox polls from %s, want its last line, %s", got, same)
	}
}

// A sandbox that is hidden or gone at a refresh contributes nothing after it,
// even in the middle of its catch-up, and one that comes back repeats nothing.
func TestSandboxTailStopsCatchingUpASandboxThatIsGone(t *testing.T) {
	now := time.Now().UTC()
	opened := now.Add(-50 * time.Second)
	r := newSandboxTailRun(now.Add(-55*time.Second), time.Time{}, opened, sbxMine)
	r.busy(sbxMine, now.Add(-10*time.Second), now.Add(-5*time.Second), 2*storeTailOverlapLines)
	r.catchUp(t)
	r.take()
	const lines = 2 * storeTailMaxPages * maxLogLimit
	r.busy(sbxJoiner, now.Add(-45*time.Second), now.Add(-15*time.Second), lines)
	r.add(sbxMine, now.Add(-4*time.Second), "a waits")

	refreshed := now.Add(-3 * time.Second)
	both := []string{sbxMine, sbxJoiner}
	r.tail.follow(sandboxMembers{sandboxes: both, asked: refreshed})
	if !r.poll(t) {
		t.Fatal("one poll caught up on a backlog longer than its page budget")
	}
	partial := r.take()
	if len(partial) == 0 || len(partial) >= lines || slices.Contains(partial, "a waits") {
		t.Fatalf("one poll of the catch-up sent %d of %d lines (a's sent: %v)", len(partial), lines, slices.Contains(partial, "a waits"))
	}
	if since := r.tail.recheckSince(); since.After(now.Add(-15 * time.Second)) {
		t.Errorf("the refresh looks back to %s, past what the catch-up has still to read", since)
	}

	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine}, asked: refreshed.Add(time.Second)})
	r.catchUp(t)
	r.wantLines(t, "after the joiner was hidden", "a waits")
	for _, q := range r.reads {
		if slices.Contains(q.sandboxes, sbxJoiner) {
			t.Errorf("a read names the hidden sandbox: %v", q.sandboxes)
		}
	}

	// A sandbox that has sent its last line, dropped and answered again.
	r.add(sbxMine, now.Add(-time.Second), "a last")
	r.catchUp(t)
	r.wantLines(t, "before the flap", "a last")
	r.tail.follow(sandboxMembers{asked: refreshed.Add(1500 * time.Millisecond)})
	r.catchUp(t)
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine}, asked: refreshed.Add(1600 * time.Millisecond)})
	r.catchUp(t)
	r.wantLines(t, "after the flap")
}

// A refresh, or a store failure, in the middle of a catch-up loses none of it,
// and the tail's own lines wait until it is whole.
func TestSandboxTailFinishesACatchUpAcrossARefreshAndAnOutage(t *testing.T) {
	now := time.Now().UTC()
	r := newSandboxTailRun(now.Add(-2*time.Minute), time.Time{}, now.Add(-110*time.Second), sbxMine)
	r.busy(sbxMine, now.Add(-10*time.Second), now.Add(-5*time.Second), 2*storeTailOverlapLines)
	r.catchUp(t)
	r.take()
	const lines = storeTailMaxPages*maxLogLimit + 500
	r.busy(sbxJoiner, now.Add(-105*time.Second), now.Add(-65*time.Second), lines)
	r.add(sbxMine, now.Add(-4*time.Second), "a waits")
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: now.Add(-60 * time.Second)})
	r.poll(t)

	r.fail = true
	if r.poll(t) {
		t.Error("a failed read asks for another at once, want the poll interval")
	}
	r.fail = false

	r.add(sbxHidden, now.Add(-50*time.Second), "third")
	r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner, sbxHidden}, asked: now.Add(-3 * time.Second)})
	r.catchUp(t)
	got := r.take()
	if len(got) != lines+2 || !slices.Contains(got, "third") || got[len(got)-1] != "a waits" {
		t.Fatalf("sent %d lines ending with %q, want the joiner's %d, the third sandbox's and then a's", len(got), got[len(got)-1], lines)
	}
	slices.Sort(got)
	if len(slices.Compact(got)) != lines+2 {
		t.Error("a line was sent twice")
	}
}

// An explicit end bounds a joiner's lines as it does every other's.
func TestSandboxTailCatchUpKeepsTheEnd(t *testing.T) {
	now := time.Now().UTC()
	for name, tc := range map[string]struct {
		ago   time.Duration
		lines int
	}{
		"quiet":            {30 * time.Second, 1},
		"busy":             {30 * time.Second, 2 * storeTailOverlapLines},
		"over for a while": {2 * storeTailOverlap, 1},
	} {
		t.Run(name, func(t *testing.T) {
			end := now.Add(-tc.ago)
			r := newSandboxTailRun(end.Add(-2*time.Minute), end, end.Add(-70*time.Second), sbxMine)
			r.busy(sbxMine, end.Add(-10*time.Second), end, tc.lines)
			r.catchUp(t)
			r.take()
			r.add(sbxJoiner, end.Add(-60*time.Second), "j-1")
			r.add(sbxJoiner, end, "j-at-end")
			r.add(sbxJoiner, end.Add(time.Nanosecond), "j-after")
			r.tail.follow(sandboxMembers{sandboxes: []string{sbxMine, sbxJoiner}, asked: now.Add(-time.Second)})
			r.catchUp(t)
			r.catchUp(t)
			r.wantLines(t, "after the refresh", "j-1", "j-at-end")
			for _, q := range r.reads {
				if q.End.IsZero() || q.End.After(end) {
					t.Errorf("a read ends at %s, past the tail's end %s", q.End, end)
				}
			}
		})
	}
}

// A tail naming its sandboxes reads those alone, however the group grows.
func TestNamedSandboxTailNeverExpands(t *testing.T) {
	now := time.Now().UTC()
	ws := "tea-m1046"
	sb := &scriptedSandboxes{workspace: ws, groups: map[string][]string{sbxGroup: {sbxMine}}}
	mem := &sandboxMemoryStore{}
	mem.add(ws+sbxSandboxs, sbxMine, "info", now.Add(-3*time.Second), "a")
	svc := sandboxTailService(mem.history, sb)
	svc.RevalidateInterval = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var got []string
	grown := make(chan struct{})
	go func() {
		<-grown
		_, before := sb.callCount()
		waitFor(t, func() bool { _, fresh := sb.callCount(); return fresh >= before+4 })
		mem.add(ws+sbxSandboxs, sbxMine, "info", time.Now(), "a-2")
	}()
	_ = svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: now.Add(-time.Minute)}, func(e LogEntry) error {
		if got = append(got, e.Message); len(got) == 1 {
			mem.add(ws+sbxSandboxs, sbxJoiner, "info", now.Add(-4*time.Second), "j")
			sb.mu.Lock()
			sb.groups[sbxGroup] = []string{sbxMine, sbxJoiner}
			sb.mu.Unlock()
			close(grown)
		}
		if e.Message == "a-2" {
			cancel()
		}
		return nil
	})
	if !slices.Equal(got, []string{"a", "a-2"}) {
		t.Errorf("the named tail sent %v, want its own sandbox's lines", got)
	}
	reads, _ := mem.recordedReads()
	for _, ids := range reads {
		if !slices.Equal(ids, []string{sbxMine}) {
			t.Fatalf("the named tail read %v", ids)
		}
	}
}

// The tail against a model: sandboxes come, write and go at random, each one's
// lines reach the store in order but up to three steps late, and the busiest
// writes enough to keep the overlap short. Every line of every sandbox is sent
// once, in its sandbox's order, and no line is sent while an older stored one of
// a sandbox the tail follows is not, which is what a client that reconnects from
// it relies on.
func TestSandboxTailSendsEveryLineOnceUnderRandomMembership(t *testing.T) {
	type line struct {
		at      time.Time
		arrives int
		msg     string
	}
	const steps, refreshEvery = 90, 10
	for seed := range uint64(25) {
		rng := rand.New(rand.NewPCG(seed, 1046))
		// Every step is inside storeTailOverlap, so only the lines sent shorten it.
		base := time.Now().UTC().Add(-50 * time.Second)
		at := func(step int) time.Time { return base.Add(time.Duration(step) * 500 * time.Millisecond) }
		r := newSandboxTailRun(at(0), time.Time{}, at(0), sbxMine)
		lives := map[string][2]int{sbxMine: {0, steps}}
		lines := map[string][]line{}
		write := func(id string, from, to, most, lag int) {
			last := from
			for step := from; step < to; step++ {
				for n := range rng.IntN(most + 1) {
					// In order within the sandbox, however late.
					last = max(last, step+rng.IntN(lag+1))
					lines[id] = append(lines[id], line{at(step).Add(time.Duration(n) * time.Millisecond), last, fmt.Sprintf("%s/%d/%d", id, step, n)})
				}
			}
		}
		write(sbxMine, 0, steps, 80, 1)
		for i := range 6 {
			id := fmt.Sprintf("sbx-d4b2c0j5lhkc73a1c%03d", i)
			born := rng.IntN(steps - 5)
			dies := min(steps, born+1+rng.IntN(25))
			lives[id] = [2]int{born, dies}
			write(id, born, dies, 4, 3)
		}

		sent := map[string]int{}
		stored := map[string]int{}
		for step := range steps + 2*refreshEvery {
			for id, ls := range lines {
				for stored[id] < len(ls) && ls[stored[id]].arrives <= step {
					r.add(id, ls[stored[id]].at, ls[stored[id]].msg)
					stored[id]++
				}
			}
			if step > 0 && step%refreshEvery == 0 {
				var members []string
				for id, life := range lives {
					// The resolver keeps what existed since recheckSince.
					if life[0] <= step && !at(life[1]).Before(r.tail.recheckSince()) {
						members = append(members, id)
					}
				}
				r.tail.follow(sandboxMembers{sandboxes: members, asked: at(step)})
			}
			r.catchUp(t)
			for _, e := range r.got {
				id := e.Labels[LabelSandbox]
				if n := sent[id]; n >= len(lines[id]) || lines[id][n].msg != e.Message {
					t.Fatalf("seed %d step %d: %s sent out of turn (%d of its lines sent)", seed, step, e.Message, n)
				}
				sent[id]++
				ts, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
				for other := range r.tail.cursors {
					if n := sent[other]; n < stored[other] && lines[other][n].at.Before(ts) {
						t.Fatalf("seed %d step %d: %s sent before the older %s", seed, step, e.Message, lines[other][n].msg)
					}
				}
			}
			r.got = nil
		}
		for id, ls := range lines {
			if sent[id] != len(ls) {
				t.Fatalf("seed %d: sent %d of %s's %d lines (alive %v), next %+v", seed, sent[id], id, len(ls), lives[id], ls[sent[id]])
			}
		}
	}
}

// The same case against a real Loki (when BEX_TEST_LOKI_URL is set), whose
// ingester takes one stream's older line after another's newer one.
func TestSandboxGroupTailSendsAJoinersFirstLinesWithRealLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	now := time.Now().UTC()
	ws := fmt.Sprintf("tea-m1046-loki-%d", now.UnixNano())
	sb := &scriptedSandboxes{workspace: ws, groups: map[string][]string{sbxGroup: {sbxMine}}}
	svc := sandboxTailService(NewLokiSource(base, &http.Client{Timeout: 30 * time.Second}), sb)
	svc.RevalidateInterval = 30 * time.Millisecond
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	lokiPush(t, base, sandboxLine(ws, sbxMine, "info", now.Add(-3*time.Second), "a"))
	tail := openLiveTail(t, srv.URL, "ws", "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+url.QueryEscape(now.Add(-time.Minute).Format(time.RFC3339Nano)))
	got := []string{tail.nextLog(t).Message}
	lokiPush(t, base,
		sandboxLine(ws, sbxJoiner, "info", now.Add(-4*time.Second), "b-first"),
		sandboxLine(ws, sbxJoiner, "info", now.Add(-time.Second), "b-later"))
	sb.mu.Lock()
	sb.groups[sbxGroup] = []string{sbxMine, sbxJoiner}
	sb.mu.Unlock()
	got = append(got, tail.nextLog(t).Message, tail.nextLog(t).Message)
	// A followed sandbox's line that reaches Loki late.
	lokiPush(t, base, sandboxLine(ws, sbxMine, "info", now.Add(-2*time.Second), "a-late"))
	got = append(got, tail.nextLog(t).Message)
	_, before := sb.callCount()
	waitFor(t, func() bool { _, fresh := sb.callCount(); return fresh >= before+4 })
	select {
	case l := <-tail.logs:
		t.Fatalf("sent %+v again", l)
	default:
	}
	if want := []string{"a", "b-first", "b-later", "a-late"}; !slices.Equal(got, want) {
		t.Errorf("the tail over a real Loki sent %v, want %v", got, want)
	}
}
