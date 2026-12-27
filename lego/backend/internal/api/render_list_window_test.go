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

package api

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// listWindow is how Render's list answers a window that ends before it starts
// (read live 2026-12-27, w6/m1173).
type listWindow struct {
	// refusal is its 400 for a pair, by the pair's two parameters, and nil on a
	// list that lists nothing for it.
	refusal func(lower, upper string) string
	// unread says why the reference account cannot show Render's own answer,
	// and what bex answers in its place.
	unread string
}

const windowLate, windowEarly = "2026-07-10T00:00:00Z", "2026-07-01T00:00:00Z"

func upperMustFollow(lower, upper string) string { return upper + " must be after " + lower }

func endBeforeStart(string, string) string {
	return "end time (" + windowEarly + ") cannot be before start time (" + windowLate + ")"
}

// renderListWindows is that answer for every pinned list that takes a pair of
// bounds, the log and metric reads aside, whose windows have rules of their
// own (checkRenderWindow, metrics.CheckRESTWindow).
var renderListWindows = map[string]listWindow{
	"list-services":             {},
	"list-env-groups":           {},
	"list-registry-credentials": {},
	"list-build-sources":        {},
	"list-deploys":              {},
	"list-job":                  {},
	"list-events":               {},
	"list-custom-domains": {unread: "Render refuses every createdBefore and createdAfter that parses with 400 `invalid query string`; " +
		"bex keeps the window the document declares and lists none, as Render's lists with this decoder do"},

	"list-projects":     {refusal: upperMustFollow},
	"list-environments": {refusal: upperMustFollow},
	"list-disks":        {refusal: upperMustFollow},
	"list-postgres":     {refusal: upperMustFollow},
	"list-key-value":    {refusal: upperMustFollow},
	"list-redis":        {refusal: upperMustFollow},
	"list-webhook-events": {refusal: upperMustFollow, unread: "the reference account holds no webhook, whose 404 answers first; " +
		"bex answers as Render's lists with this decoder do"},

	"list-owner-audit-logs":        {refusal: endBeforeStart},
	"list-organization-audit-logs": {refusal: endBeforeStart},
}

// windowPairs is the pairs of bounds the pinned document gives op, lower bound
// first, in the order Render judges them.
func windowPairs(t *testing.T, op string) [][2]string {
	t.Helper()
	declared := restFilterParams(t, op)
	var pairs [][2]string
	for _, pair := range [][2]string{
		{"createdAfter", "createdBefore"}, {"updatedAfter", "updatedBefore"}, {"startedAfter", "startedBefore"},
		{"finishedAfter", "finishedBefore"}, {"sentAfter", "sentBefore"}, {"startTime", "endTime"},
	} {
		_, lower := declared[pair[0]]
		_, upper := declared[pair[1]]
		if lower && upper {
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

// TestRenderListsAnswerAnInvertedWindowAsRendersDo sends every pinned list a
// window that ends before it starts, and one that is an instant, on REST, its
// GraphQL field and its MCP tools through the composed server. Each lists
// nothing for the first or refuses it in Render's words, the created pair
// before the updated one, once a limit or a cursor that does not parse has
// answered and before the owner; an instant is a window everywhere.
func TestRenderListsAnswerAnInvertedWindowAsRendersDo(t *testing.T) {
	env := newCensusEnv(t)
	for op := range listTwins {
		if len(windowPairs(t, op)) > 0 && !renderLogReads[op] {
			if _, ok := renderListWindows[op]; !ok {
				t.Errorf("%s takes a window and has no answer to an inverted one in renderListWindows", op)
			}
		}
	}
	for _, op := range slices.Sorted(maps.Keys(renderListWindows)) {
		rule, tw, pairs := renderListWindows[op], env.twin(op), windowPairs(t, op)
		if len(pairs) == 0 {
			t.Errorf("%s: the document gives it no window", op)
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			if rule.unread != "" {
				t.Logf("not read on Render: %s", rule.unread)
			}
			// This server has no organization, so that list is judged by its
			// owner twin, whose handler reads the same filter.
			unwired := op == "list-organization-audit-logs"
			for _, pair := range pairs {
				inverted := filterCase{params: [][2]string{{pair[0], windowLate}, {pair[1], windowEarly}}}
				instant := filterCase{params: [][2]string{{pair[0], windowEarly}, {pair[1], windowEarly}}}
				for surface, got := range env.surfacesOf(tw, inverted) {
					switch {
					case unwired && !reaches(got):
					case rule.refusal == nil && got.refused:
						t.Errorf("%s refuses an inverted %s: %s, want no row", surface, pair[0], got)
					case rule.refusal != nil && (!got.refused || stripToolCode(got.message) != rule.refusal(pair[0], pair[1])):
						t.Errorf("%s answers an inverted %s %s, want %q", surface, pair[0], got, rule.refusal(pair[0], pair[1]))
					}
				}
				for surface, got := range env.surfacesOf(tw, instant) {
					if got.refused && reaches(got) {
						t.Errorf("%s refuses the instant %s: %s", surface, pair[0], got)
					}
				}
				if rule.refusal == nil {
					window := validCase{params: map[string][]string{pair[0]: {windowLate}, pair[1]: {windowEarly}}}
					if rows, refused := env.rowsOf(tw, window, "REST"); refused != "" || len(rows) != 0 {
						t.Errorf("GET %s with an inverted %s = %v %s, want no row", tw.rest, pair[0], rows, refused)
					}
					continue
				}
				if unwired {
					continue
				}
				q := restQuery(tw, pair[0], windowLate, pair[1], windowEarly)
				for param, refusal := range map[string]string{"limit": `invalid limit: "x"`, "cursor": `invalid cursor: "x"`} {
					beside := maps.Clone(q)
					beside.Set(param, "x")
					if got := env.restRaw(tw.rest, beside.Encode()); got.status != http.StatusBadRequest || got.message != refusal {
						t.Errorf("GET %s?%s = %d %s, want 400 %q", tw.rest, beside.Encode(), got.status, got.body, refusal)
					}
				}
				if strings.HasPrefix(tw.rest, "owners/") || op == "list-webhook-events" {
					continue
				}
				q.Set("ownerId", "tea-nowhere")
				if got := env.restRaw(tw.rest, q.Encode()); got.status != http.StatusBadRequest || got.message != rule.refusal(pair[0], pair[1]) {
					t.Errorf("GET %s?%s = %d %s, want the window's refusal before the owner's", tw.rest, q.Encode(), got.status, got.body)
				}
			}
			if rule.refusal != nil && len(pairs) > 1 {
				q := restQuery(tw, "updatedAfter", windowLate, "updatedBefore", windowEarly, "createdAfter", windowLate, "createdBefore", windowEarly)
				if got := env.restRaw(tw.rest, q.Encode()); got.message != rule.refusal("createdAfter", "createdBefore") {
					t.Errorf("GET %s?%s = %d %s, want the created window's refusal first", tw.rest, q.Encode(), got.status, got.body)
				}
			}
		})
	}
	// An audit log prints each bound to the second, in the offset it was sent in.
	env.t = t
	offsets := url.Values{"startTime": {"2026-01-02T00:00:00.25-05:00"}, "endTime": {"2026-01-01T00:00:00Z"}}
	if got := env.restRaw("owners/tea-a/audit-logs", offsets.Encode()); got.message !=
		"end time (2026-01-01T00:00:00Z) cannot be before start time (2026-01-02T00:00:00-05:00)" {
		t.Errorf("audit logs over an inverted window = %d %s", got.status, got.body)
	}
}
