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
	"fmt"
	"maps"
	"math/bits"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// tokenReachFile records, for each operation, the OAuth scopes that reach it
// today (w36/019). A class change shows in classifiedOps and a gate change in
// classGateCensus; a change to how a scope is checked shows only here.
const tokenReachFile = "testdata/token_reach.txt"

// askBeforeWidening ends the failure of each test that records what a grant
// reaches, when the grant reaches more.
const askBeforeWidening = "Tokens, roles and connected apps already granted gain it too, and nobody was asked. " +
	"Ship the narrower fix and park the widening for the user (.claude/skills/loopx/worker.md, Triage). " +
	"Change the record only with a dated user decision or a documented Render behavior cited beside it."

// scopeSet is a set of core.AdvertisedScopes, one bit each.
type scopeSet uint

func (s scopeSet) names() []string {
	var out []string
	for i, scope := range core.AdvertisedScopes() {
		if s&(1<<i) != 0 {
			out = append(out, scope)
		}
	}
	return out
}

// grants is the least scope sets that reach something: a token reaches it when
// it holds every scope of one of them. An empty grants is out of every token's
// reach.
type grants []scopeSet

func (g grants) admit(s scopeSet) bool {
	return slices.ContainsFunc(g, func(least scopeSet) bool { return s&least == least })
}

// exceed reports whether some token g admits is one other refuses.
func (g grants) exceed(other grants) bool {
	return slices.ContainsFunc(g, func(least scopeSet) bool { return !other.admit(least) })
}

func (g grants) String() string {
	if len(g) == 0 {
		return "none"
	}
	alternatives := make([]string, len(g))
	for i, s := range g {
		alternatives[i] = strings.Join(s.names(), "+")
	}
	return strings.Join(alternatives, " | ")
}

// tokenReach is what reaches an operation: at least one of the calls the sweep
// makes to it, and every one. They differ where an argument asks for more.
type tokenReach struct{ some, every grants }

func (r tokenReach) exceeds(other tokenReach) bool {
	return r.some.exceed(other.some) || r.every.exceed(other.every)
}

const everyCall = "; every call "

func (r tokenReach) String() string {
	if some, every := r.some.String(), r.every.String(); some != every {
		return some + everyCall + every
	}
	return r.some.String()
}

func parseGrants(text string) (grants, error) {
	if text == "none" {
		return nil, nil
	}
	var out grants
	for _, alternative := range strings.Split(text, " | ") {
		var s scopeSet
		for _, scope := range strings.Split(alternative, "+") {
			i := slices.Index(core.AdvertisedScopes(), scope)
			if i < 0 {
				return nil, fmt.Errorf("%q is not a scope", scope)
			}
			s |= 1 << i
		}
		out = append(out, s)
	}
	return out, nil
}

// parseTokenReach reads tokenReachFile's rows, "OPERATION = GRANTS", each with
// an optional "# citation".
func parseTokenReach(text string) (map[string]tokenReach, error) {
	out := map[string]tokenReach{}
	for i, line := range strings.Split(text, "\n") {
		row, _, _ := strings.Cut(line, "#")
		if row = strings.TrimSpace(row); row == "" {
			continue
		}
		op, reach, ok := strings.Cut(row, " = ")
		if !ok {
			return nil, fmt.Errorf("line %d: %q is not OPERATION = GRANTS", i+1, row)
		}
		if _, twice := out[op]; twice {
			return nil, fmt.Errorf("line %d: a second row for %s", i+1, op)
		}
		someText, everyText, differ := strings.Cut(reach, everyCall)
		if !differ {
			everyText = someText
		}
		some, err := parseGrants(someText)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		every, err := parseGrants(everyText)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out[op] = tokenReach{some, every}
	}
	return out, nil
}

// measureTokenReach calls every operation as a person's connected app whose
// role may do everything, under each set of scopes that passes the dispatch
// gate, smallest first, and keeps the sets no gate behind it refuses. A set
// that holds one already found is not tried: more scopes never refuse more.
// A call the verb answers before its gate, or one the fixture cannot make, is
// recorded by the dispatch gate alone.
func measureTokenReach(t *testing.T) map[string]tokenReach {
	t.Helper()
	sets := make([]scopeSet, 0, 1<<len(core.AdvertisedScopes()))
	for s := scopeSet(1); s < 1<<len(core.AdvertisedScopes()); s++ {
		sets = append(sets, s)
	}
	slices.SortStableFunc(sets, func(a, b scopeSet) int { return bits.OnesCount(uint(a)) - bits.OnesCount(uint(b)) })

	out := make(map[string]tokenReach, len(classifiedOps))
	for op := range classifiedOps {
		out[op] = tokenReach{}
	}
	for _, s := range sets {
		app := connectedAgent()
		app.CanonicalScopes = strings.Join(s.names(), " ")
		ctx := core.WithIdentity(t.Context(), app)
		dispatched := map[string]bool{}
		for op, reach := range out {
			if !reach.every.admit(s) && (&Server{}).requireScopeClass(ctx, op) == nil {
				dispatched[op] = true
			}
		}
		if len(dispatched) == 0 {
			continue
		}
		f := newAuthzFirstFixture(t, app)
		f.authz.set(&fakeChecker{allow: true})
		calls := map[string][]sweptAuthzCall{}
		for _, c := range f.sweep(func(op string) bool { return dispatched[op] }) {
			calls[c.op] = append(calls[c.op], c)
		}
		for op := range dispatched {
			refused, made := 0, 0
			for _, c := range calls[op] {
				// A placeholder workspace is refused before the tool runs
				// (schemaArgVariants), whatever the token holds.
				if slices.Contains(c.args, "workspaceId") && !slices.Contains(calls[op][0].args, "workspaceId") {
					continue
				}
				made++
				if refusesToken(c.text) {
					refused++
				}
			}
			reach := out[op]
			if (refused < made || made == 0) && !reach.some.admit(s) {
				reach.some = append(reach.some, s)
			}
			if refused == 0 {
				reach.every = append(reach.every, s)
			}
			out[op] = reach
		}
	}
	return out
}

// refusesToken reports whether an answer refuses the token itself: for its
// scopes, or for being an app's (the credential-class gates).
func refusesToken(answer string) bool {
	return strings.Contains(answer, core.InsufficientScopeMessage) ||
		strings.Contains(answer, "apps connected with OAuth cannot do this")
}

// tokenReachDrift is what a person has to do about each difference between the
// recorded rows and what was measured, one message a kind.
func tokenReachDrift(recorded, measured map[string]tokenReach) []string {
	var wider, narrower, unrecorded, gone []string
	for _, op := range slices.Sorted(maps.Keys(measured)) {
		now := measured[op]
		was, ok := recorded[op]
		switch {
		case !ok:
			unrecorded = append(unrecorded, fmt.Sprintf("%s = %s", op, now))
		case now.exceeds(was):
			wider = append(wider, fmt.Sprintf("%s: was %s, now %s", op, was, now))
		case was.exceeds(now):
			narrower = append(narrower, fmt.Sprintf("%s = %s", op, now))
		}
	}
	for _, op := range slices.Sorted(maps.Keys(recorded)) {
		if _, ok := measured[op]; !ok {
			gone = append(gone, op)
		}
	}
	var out []string
	add := func(ops []string, what, todo string) {
		if len(ops) > 0 {
			out = append(out, fmt.Sprintf("%s (%d):\n  %s\n%s", what, len(ops), strings.Join(ops, "\n  "), todo))
		}
	}
	add(wider, "open to OAuth tokens that were refused", askBeforeWidening)
	add(narrower, "refuses OAuth tokens that were admitted",
		"An app that calls it stops working. If that is meant, replace the row in "+tokenReachFile+" with this one.")
	add(unrecorded, "no row in "+tokenReachFile,
		"Add it as printed. A renamed operation must be open to no more than its old row says.")
	add(gone, "a row for no operation", "Delete it from "+tokenReachFile+".")
	return out
}

// TestTokenReach holds what an OAuth token of a connected app reaches to
// tokenReachFile, on REST, GraphQL and MCP. w34-routine/229 is why: one change
// to core's checkCapability opened 99 operations to every bex.read token
// already issued, and no test said to ask first.
func TestTokenReach(t *testing.T) {
	text, err := os.ReadFile(tokenReachFile)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := parseTokenReach(string(text))
	if err != nil {
		t.Fatalf("%s: %v", tokenReachFile, err)
	}
	for _, problem := range tokenReachDrift(recorded, measureTokenReach(t)) {
		t.Error(problem)
	}
}

// TestTokenReachDriftSaysToAskFirst is the test above's own check: each kind of
// difference is named with what to do about it, and only a wider reach asks for
// a decision.
func TestTokenReachDriftSaysToAskFirst(t *testing.T) {
	rows := func(text string) map[string]tokenReach {
		t.Helper()
		parsed, err := parseTokenReach(text)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	recorded := rows("MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write; every call none # 2026-12-23\nMCP set_env_var = bex.write\n")
	for name, tc := range map[string]struct {
		measured string
		want     []string // a part of each message, in order
		asks     bool
	}{
		"nothing changed": {measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write; every call none\nMCP set_env_var = bex.write"},
		"one scope is enough": {
			measured: "MCP list_repos = bex.read\nMCP create_postgres = bex.write; every call none\nMCP set_env_var = bex.write",
			want:     []string{"MCP list_repos: was bex.read+bex.write, now bex.read"}, asks: true},
		"another scope also does": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write; every call none\nMCP set_env_var = bex.write | bex.cloud_agents",
			want:     []string{"MCP set_env_var: was bex.write, now bex.write | bex.cloud_agents"}, asks: true},
		"an argument an app was refused": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write\nMCP set_env_var = bex.write",
			want:     []string{"MCP create_postgres: was bex.write; every call none, now bex.write"}, asks: true},
		"a scope traded for another": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write; every call none\nMCP set_env_var = bex.sensitive",
			want:     []string{"MCP set_env_var: was bex.write, now bex.sensitive"}, asks: true},
		"a narrower reach": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = none\nMCP set_env_var = bex.write",
			want:     []string{"MCP create_postgres = none\nAn app that calls it stops working."}},
		"a new operation": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP create_postgres = bex.write; every call none\nMCP set_env_var = bex.write\nMCP new_tool = bex.read",
			want:     []string{"no row in testdata/token_reach.txt (1):\n  MCP new_tool = bex.read\nAdd it"}},
		"a removed operation": {
			measured: "MCP list_repos = bex.read+bex.write\nMCP set_env_var = bex.write",
			want:     []string{"a row for no operation (1):\n  MCP create_postgres\nDelete it"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := tokenReachDrift(recorded, rows(tc.measured))
			if len(got) != len(tc.want) {
				t.Fatalf("got %d messages %q, want %d", len(got), got, len(tc.want))
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("message %q does not say %q", got[i], want)
				}
				if asks := strings.Contains(got[i], askBeforeWidening); asks != tc.asks {
					t.Errorf("message %q asks before widening: %t, want %t", got[i], asks, tc.asks)
				}
			}
		})
	}
	for _, bad := range []string{"MCP x bex.read", "MCP x = bex.reed", "MCP x = bex.read\nMCP x = none"} {
		if _, err := parseTokenReach(bad); err == nil {
			t.Errorf("parseTokenReach accepted %q", bad)
		}
	}
}
