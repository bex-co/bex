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
	"context"
	"fmt"
	"maps"
	"math/bits"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// tokenReachFile records what reaches each operation today: the OAuth scopes
// (w36/019), the relations its verb asks a role for and the actions an API key
// needs (w36/031). A class change shows in apiActions and a gate change in
// classGateCensus; a verb that asks for a weaker relation, a scope checked
// another way or a key permission that covers more shows only here.
const tokenReachFile = "testdata/token_reach.txt"

// askBeforeWidening ends the failure of each test that records what a grant
// reaches, when the grant reaches more.
const askBeforeWidening = "Tokens, API keys, roles and connected apps already granted gain it too, and nobody was asked. " +
	"Ship the narrower fix and park the widening for the user (.claude/skills/loopx/worker.md, Triage). " +
	"Change the record only with a dated user decision or a documented Render behavior cited beside it."

// needs is what reaches something: each set is enough, for a caller who holds
// all of it. No set is out of every caller's reach, and an empty one is open
// to any caller.
type needs [][]string

func (n needs) admits(held map[string]bool) bool {
	return slices.ContainsFunc(n, func(all []string) bool { return grantsAll(held, all) })
}

func (n needs) String() string {
	if len(n) == 0 {
		return "none"
	}
	sets := make([]string, len(n))
	for i, all := range n {
		if sets[i] = strings.Join(all, "+"); len(all) == 0 {
			sets[i] = "any"
		}
	}
	return strings.Join(sets, " | ")
}

func parseNeeds(text string) needs {
	if text == "none" {
		return nil
	}
	var out needs
	for _, all := range strings.Split(text, " | ") {
		if all == "any" {
			out = append(out, nil)
			continue
		}
		out = append(out, strings.Split(all, "+"))
	}
	return out
}

// The fields of an operation's row, in the order it prints them. An "every
// call" field differs from the one before it where an argument asks for more.
const (
	reachApp         = "app" // the scopes of a token of an app a person connected
	reachAppEvery    = "app, every call"
	reachClient      = "bex client" // the same for a client bex provisioned, where an app reads none
	reachClientEvery = "bex client, every call"
	reachRole        = "role" // the relations asked of a person's role
	reachRoleEvery   = "role, every call"
	reachKey         = "key" // the permission actions a scoped API key needs
	reachKeyBuild    = "key for a build source"
)

var reachFields = []string{reachApp, reachAppEvery, reachClient, reachClientEvery, reachRole, reachRoleEvery, reachKey, reachKeyBuild}

// reachSameAs is, for a field a row may leave out, the fields it then equals:
// the first of them the row has.
var reachSameAs = map[string][]string{
	reachAppEvery:    {reachApp},
	reachClient:      {reachApp},
	reachClientEvery: {reachClient, reachAppEvery, reachApp},
	reachRoleEvery:   {reachRole},
	reachKeyBuild:    {reachKey},
}

// opReach is one operation's row: the fields that say something of their own.
type opReach map[string]needs

func (r opReach) at(field string) needs {
	if n, ok := r[field]; ok {
		return n
	}
	for _, same := range reachSameAs[field] {
		if n, ok := r[same]; ok {
			return n
		}
	}
	return nil
}

// set records field, unless the row says it already.
func (r opReach) set(field string, n needs) {
	if _, optional := reachSameAs[field]; !optional || r.at(field).String() != n.String() {
		r[field] = n
	}
}

func (r opReach) String() string {
	var out []string
	for _, field := range reachFields {
		if n, ok := r[field]; ok {
			out = append(out, field+": "+n.String())
		}
	}
	return strings.Join(out, "; ")
}

// reachTable is what tokenReachFile holds: each operation's row, and the
// actions each API-key permission level grants, by "KEY permission:level".
type reachTable struct {
	ops    map[string]opReach
	levels map[string][]string
}

const keyLevelPrefix = "KEY "

// parseReachTable reads tokenReachFile's rows, each with an optional
// "# citation".
func parseReachTable(text string) (reachTable, error) {
	out := reachTable{map[string]opReach{}, map[string][]string{}}
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		row, _, _ := strings.Cut(line, "#")
		if row = strings.TrimSpace(row); row == "" {
			continue
		}
		name, value, ok := strings.Cut(row, " = ")
		if !ok {
			return reachTable{}, fmt.Errorf("line %d: %q is not NAME = VALUE", i+1, row)
		}
		if seen[name] {
			return reachTable{}, fmt.Errorf("line %d: a second row for %s", i+1, name)
		}
		seen[name] = true
		if strings.HasPrefix(name, keyLevelPrefix) {
			out.levels[name] = strings.Split(value, "+")
			continue
		}
		reach := opReach{}
		for _, part := range strings.Split(value, "; ") {
			field, text, _ := strings.Cut(part, ": ")
			if !slices.Contains(reachFields, field) {
				return reachTable{}, fmt.Errorf("line %d: %q is no field of a row", i+1, part)
			}
			reach[field] = parseNeeds(text)
		}
		out.ops[name] = reach
	}
	return out, nil
}

// readReachTable is tokenReachFile as recorded.
func readReachTable(t *testing.T) reachTable {
	t.Helper()
	text, err := os.ReadFile(tokenReachFile)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := parseReachTable(string(text))
	if err != nil {
		t.Fatalf("%s: %v", tokenReachFile, err)
	}
	return recorded
}

// measureReach is the table as the API is now.
func measureReach(t *testing.T) reachTable {
	t.Helper()
	out := reachTable{make(map[string]opReach, len(actionsByOp)), keyLevels()}
	for op := range actionsByOp {
		out.ops[op] = opReach{}
	}
	f := newAuthzFirstFixture(t, sweepIdentity)
	f.measureScopes(t, out.ops, connectedAgent(), reachApp, reachAppEvery)
	refusedApps := maps.Clone(out.ops)
	maps.DeleteFunc(refusedApps, func(_ string, r opReach) bool { return len(r.at(reachAppEvery)) > 0 })
	f.measureScopes(t, refusedApps, bexClient(), reachClient, reachClientEvery)
	f.measureRelations(t, out.ops)
	for op, reach := range out.ops {
		reach.set(reachKey, keyNeeds(op, ""))
		reach.set(reachKeyBuild, keyNeeds(op, sweptBuildSource))
	}
	return out
}

// reachCalls is every call that can show what reaches the operations of want:
// the sweep's, and those with a value its placeholders do not reach.
func (f *authzFirstFixture) reachCalls(want func(op string) bool) []sweptAuthzCall {
	// The call with each optional text blank holds the refusal's order, not
	// what reaches the operation: a read may judge a blank against another
	// relation, as list_logs' asks can_view_logs.
	calls := f.sweep(want, false)
	for _, row := range authorizeFirstRows {
		if want(row.op) {
			calls = append(calls, row.call(f, row.op))
		}
	}
	return calls
}

const bexClientID = "bex-cli"

// bexClient is connectedAgent through a client bex provisioned, as its CLI and
// its mobile app are.
func bexClient() core.Identity {
	id := connectedAgent()
	id.ClientID, id.PlatformClient = bexClientID, true
	return id
}

// measureScopes calls every operation of ops as caller, whose role may do
// everything, under each set of scopes that passes the dispatch gate, smallest
// first, and keeps the sets no gate behind it refuses: for at least one call
// (some), and for every one. A set that holds one already found is not tried:
// more scopes never refuse more. A call the verb answers before its gate, or
// one the fixture cannot make, is recorded by the dispatch gate alone.
func (f *authzFirstFixture) measureScopes(t *testing.T, ops map[string]opReach, caller core.Identity, someField, everyField string) {
	t.Helper()
	scopes := core.AdvertisedScopes()
	masks := make([]int, 0, 1<<len(scopes))
	for mask := 1; mask < 1<<len(scopes); mask++ {
		masks = append(masks, mask)
	}
	slices.SortStableFunc(masks, func(a, b int) int { return bits.OnesCount(uint(a)) - bits.OnesCount(uint(b)) })

	some, every := map[string]needs{}, map[string]needs{}
	f.authz.set(&fakeChecker{allow: true})
	for _, mask := range masks {
		var held []string
		for i, scope := range scopes {
			if mask&(1<<i) != 0 {
				held = append(held, scope)
			}
		}
		caller.CanonicalScopes = strings.Join(held, " ")
		ctx := core.WithIdentity(t.Context(), caller)
		dispatched := map[string]bool{}
		for op := range ops {
			if !every[op].admits(set(held...)) && (&Server{}).requireScopeClass(ctx, op) == nil {
				dispatched[op] = true
			}
		}
		if len(dispatched) == 0 {
			continue
		}
		f.as(t, caller)
		calls := map[string][]sweptAuthzCall{}
		for _, c := range f.reachCalls(func(op string) bool { return dispatched[op] }) {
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
			if (refused < made || made == 0) && !some[op].admits(set(held...)) {
				some[op] = append(some[op], held)
			}
			if refused == 0 {
				every[op] = append(every[op], held)
			}
		}
	}
	for op, reach := range ops {
		reach.set(someField, some[op])
		reach.set(everyField, every[op])
	}
}

// refusesToken reports whether an answer refuses the token itself: for its
// scopes, for being an app's (the credential-class gates), or for not being a
// browser's session.
func refusesToken(answer string) bool {
	return strings.Contains(answer, core.InsufficientScopeMessage) ||
		strings.Contains(answer, "apps connected with OAuth cannot do this") ||
		strings.Contains(answer, "signed-in browser session")
}

// refusesRelation is an OpenFGA that refuses one relation and allows the rest.
type refusesRelation string

func (r refusesRelation) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != string(r), nil
}

// measureRelations calls every operation as a signed-in person, whom no scope
// and no credential class refuses, and keeps the relations each call needs:
// those it is refused without. A relation asked only to shape the answer
// (core.Base.Can) refuses nothing and is left out. A call that asked for none
// was answered before the verb's gate and says nothing; an operation with no
// other call reads any.
func (f *authzFirstFixture) measureRelations(t *testing.T, ops map[string]opReach) {
	t.Helper()
	f.as(t, sweepIdentity)
	f.authz.set(&fakeChecker{allow: true})
	calls := f.reachCalls(func(string) bool { return true })
	asked := map[string][]int{}
	for i, c := range calls {
		for _, relation := range c.asked {
			asked[relation] = append(asked[relation], i)
		}
	}
	needed := make([][]string, len(calls))
	for _, relation := range slices.Sorted(maps.Keys(asked)) {
		f.authz.set(refusesRelation(relation))
		for _, i := range asked[relation] {
			if c := calls[i].again(); c.denied || c.answer == answerRefused && c.text != calls[i].text {
				needed[i] = append(needed[i], relation)
			}
		}
	}
	some, every := map[string]needs{}, map[string][]string{}
	for i, c := range calls {
		if len(c.asked) == 0 {
			continue
		}
		some[c.op] = append(some[c.op], needed[i])
		every[c.op] = append(every[c.op], needed[i]...)
	}
	for op, reach := range ops {
		if len(some[op]) == 0 {
			reach.set(reachRole, needs{nil})
			continue
		}
		reach.set(reachRole, leastSets(some[op]))
		slices.Sort(every[op])
		reach.set(reachRoleEvery, needs{slices.Compact(every[op])})
	}
}

// leastSets is n without repeats and without a set that holds another.
func leastSets(n needs) needs {
	slices.SortFunc(n, func(a, b []string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return slices.Compare(a, b)
	})
	var out needs
	for _, all := range n {
		if !out.admits(set(all...)) {
			out = append(out, all)
		}
	}
	return out
}

// keyWithAll is what only an API key with All permissions holds.
const keyWithAll = "All permissions"

// keyNeeds is the permission actions a scoped API key needs for op on serviceID,
// which "" leaves out.
func keyNeeds(op, serviceID string) needs {
	check := newKeyGrantCheck(op, serviceID)
	if check.action.refusesEveryKey() {
		return nil
	}
	var out needs
	for _, actions := range append([][]core.KeyAction{check.action.key}, check.action.orKey...) {
		switch {
		case slices.Contains(actions, core.KeyAnyGrant):
			out = append(out, nil)
		case slices.Contains(actions, core.KeyNoGrant):
			out = append(out, []string{keyWithAll})
		default:
			out = append(out, slices.Sorted(slices.Values(core.KeyActionStrings(actions))))
		}
	}
	return out
}

// keyLevels is the actions each level of core.KeyPermissionCatalog grants.
func keyLevels() map[string][]string {
	out := map[string][]string{}
	for _, area := range core.KeyPermissionCatalog {
		for _, p := range area.Permissions {
			for _, l := range p.Levels {
				out[keyLevelPrefix+p.ID+":"+string(l.Level)] = core.KeyActionStrings(l.Actions)
			}
		}
	}
	return out
}

// tokenGains names a token now admits and was refused, or is empty.
func tokenGains(now, was needs) string {
	for _, scopes := range now {
		if !was.admits(set(scopes...)) {
			return "a token with " + needs{scopes}.String()
		}
	}
	return ""
}

// roleGains names the roles now admits and was refused, or is empty. A
// relation no role holds is an organization member's.
func roleGains(now, was needs) string {
	var out []string
	gains := func(name string, held map[string]bool) {
		if now.admits(held) && !was.admits(held) {
			out = append(out, name)
		}
	}
	for _, role := range workspaceRoles {
		gains(role, roleGrants[role])
	}
	for _, relation := range orgDerivedRelations {
		gains("an organization member with "+relation, set(relation))
	}
	return strings.Join(out, ", ")
}

// keyGains names an issued API key now admits and was refused, or is empty: a
// key with All, or one holding levels that grant every action of a set of now
// and still lack an action of each set of was. An issued key holds levels
// wasLevels lists, and each grants what nowLevels says.
func keyGains(now, was needs, nowLevels, wasLevels map[string][]string) string {
	lacking := [][]string{nil} // one action of each set of was, every way to pick
	for _, all := range was {
		var next [][]string
		for _, picked := range lacking {
			for _, action := range all {
				next = append(next, append(slices.Clone(picked), action))
			}
		}
		lacking = next
	}
	levels := slices.Sorted(maps.Keys(wasLevels))
	for _, all := range now {
		for _, lack := range lacking {
			var holds []string
			for _, action := range all {
				i := slices.IndexFunc(levels, func(level string) bool {
					return slices.Contains(nowLevels[level], action) &&
						!slices.ContainsFunc(lack, func(a string) bool { return slices.Contains(wasLevels[level], a) })
				})
				if i < 0 {
					holds = nil
					break
				}
				holds = append(holds, strings.TrimPrefix(levels[i], keyLevelPrefix))
			}
			switch {
			case len(all) == 0:
				return "any API key"
			case holds != nil:
				return "an API key with " + strings.Join(distinct(holds), " and ")
			}
		}
	}
	if len(now) > 0 && len(was) == 0 {
		return "an API key with " + keyWithAll
	}
	return ""
}

// reachGains says who reaches op in now and did not in was, a part for each
// field that says so.
func reachGains(op string, now, was reachTable) []string {
	var out []string
	for _, field := range reachFields {
		_, inNow := now.ops[op][field]
		if _, inWas := was.ops[op][field]; !inNow && !inWas {
			continue // it equals a field that is compared itself
		}
		a, b := now.ops[op].at(field), was.ops[op].at(field)
		var who string
		switch field {
		case reachRole, reachRoleEvery:
			who = roleGains(a, b)
		case reachKey, reachKeyBuild:
			who = keyGains(a, b, now.levels, was.levels)
		default:
			who = tokenGains(a, b)
		}
		change := fmt.Sprintf("was %s, now %s", b, a)
		if a.String() == b.String() {
			change = a.String() // a permission level grants more
		}
		if who != "" {
			out = append(out, fmt.Sprintf("%s gains it (%s: %s)", who, field, change))
		}
	}
	return out
}

// reachDrift is what a person has to do about each difference between the
// recorded rows and what was measured, one message a kind.
func reachDrift(recorded, measured reachTable) []string {
	var wider, narrower, restated, unrecorded, gone []string
	for _, op := range slices.Sorted(maps.Keys(measured.ops)) {
		row := op + " = " + measured.ops[op].String()
		was, ok := recorded.ops[op]
		if !ok {
			unrecorded = append(unrecorded, row)
			continue
		}
		if gains := reachGains(op, measured, recorded); len(gains) > 0 {
			wider = append(wider, op+": "+strings.Join(gains, "; "))
		} else if len(reachGains(op, recorded, measured)) > 0 {
			narrower = append(narrower, row)
		} else if was.String() != measured.ops[op].String() {
			restated = append(restated, row)
		}
	}
	granted := slices.Concat(slices.Collect(maps.Values(recorded.levels))...)
	for _, level := range slices.Sorted(maps.Keys(measured.levels)) {
		row := level + " = " + strings.Join(measured.levels[level], "+")
		was, ok := recorded.levels[level]
		if !ok {
			unrecorded = append(unrecorded, row)
			continue
		}
		added := slices.DeleteFunc(slices.Clone(measured.levels[level]), func(a string) bool { return slices.Contains(was, a) })
		if slices.ContainsFunc(added, func(a string) bool { return slices.Contains(granted, a) }) {
			wider = append(wider, level+": gains "+strings.Join(added, ", "))
		} else if !grantsAll(set(measured.levels[level]...), was) {
			narrower = append(narrower, row)
		} else if !slices.Equal(was, measured.levels[level]) {
			restated = append(restated, row)
		}
	}
	for op := range recorded.ops {
		if _, ok := measured.ops[op]; !ok {
			gone = append(gone, op)
		}
	}
	for level := range recorded.levels {
		if _, ok := measured.levels[level]; !ok {
			gone = append(gone, level)
		}
	}
	slices.Sort(gone)

	var out []string
	add := func(rows []string, what, todo string) {
		if len(rows) > 0 {
			out = append(out, fmt.Sprintf("%s (%d):\n  %s\n%s", what, len(rows), strings.Join(rows, "\n  "), todo))
		}
	}
	add(wider, "open to callers that were refused", askBeforeWidening)
	add(narrower, "refuses callers that were admitted",
		"An app, a member or an API key that uses it stops working. If that is meant, replace the row in "+tokenReachFile+" with this one.")
	add(restated, "asks the same callers for something else", "Replace the row in "+tokenReachFile+" with this one.")
	add(unrecorded, "no row in "+tokenReachFile,
		"Add it as printed. A renamed operation must be open to no more than its old row says.")
	add(gone, "a row for nothing", "Delete it from "+tokenReachFile+".")
	return out
}

// TestTokenReach holds what an OAuth token, a member's role and an API key
// reach to tokenReachFile, on REST, GraphQL and MCP. w34-routine/229 is why:
// one change to core's checkCapability opened 99 operations to every bex.read
// token already issued, and no test said to ask first.
func TestTokenReach(t *testing.T) {
	for _, problem := range reachDrift(readReachTable(t), measureReach(t)) {
		t.Error(problem)
	}
}

// TestReachDriftSaysToAskFirst is the test above's own check: each kind of
// difference is named with what to do about it, and only a wider reach asks for
// a decision.
func TestReachDriftSaysToAskFirst(t *testing.T) {
	table := func(rows string) reachTable {
		t.Helper()
		parsed, err := parseReachTable(rows)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	recorded := `
MCP list_repos = app: bex.read+bex.write; role: can_create; key: git.view
MCP create_postgres = app: bex.write; app, every call: none; bex client, every call: bex.write; role: can_create; key: postgres.manage # 2026-12-23
MCP create_api_key = app: none; bex client: bex.write; role: can_manage_ssh_keys; key: none
MCP set_env_var = app: bex.write; role: can_create; key: services.env.set; key for a build source: buildsources.env.set
MCP join_workspace = app: none; role: can_join; key: none
MCP streams = app: bex.read; role: can_manage; key: workspace.streams.view | monitoring.streams
KEY services_env:read_write = services.env.view+services.env.set
KEY build_source_env:write = buildsources.env.set
KEY git:read = git.view
KEY monitoring:read = monitoring.logs+monitoring.streams
KEY postgres:read_write = postgres.view+postgres.manage
KEY postgres:read = postgres.view
KEY workspaces:read = workspace.streams.view
`
	for name, tc := range map[string]struct {
		edit []string // old, new pairs
		want []string // a part of each message, in order
		asks bool
	}{
		"nothing changed": {},
		"one scope is enough": {
			edit: []string{"MCP list_repos = app: bex.read+bex.write", "MCP list_repos = app: bex.read"},
			want: []string{"MCP list_repos: a token with bex.read gains it (app: was bex.read+bex.write, now bex.read)\n"}, asks: true},
		"another scope also does": {
			edit: []string{"MCP set_env_var = app: bex.write", "MCP set_env_var = app: bex.write | bex.cloud_agents"},
			want: []string{"a token with bex.cloud_agents gains it (app: was bex.write, now bex.write | bex.cloud_agents)"}, asks: true},
		"a scope traded for another": {
			edit: []string{"MCP set_env_var = app: bex.write", "MCP set_env_var = app: bex.sensitive"},
			want: []string{"a token with bex.sensitive gains it"}, asks: true},
		"an argument an app was refused": {
			edit: []string{"app, every call: none; bex client, every call: bex.write; ", ""},
			want: []string{"MCP create_postgres: a token with bex.write gains it (app, every call: was none, now bex.write)"}, asks: true},
		"a scope of a client bex provisioned": {
			edit: []string{"bex client: bex.write; role: can_manage_ssh", "bex client: bex.read; role: can_manage_ssh"},
			want: []string{"MCP create_api_key: a token with bex.read gains it (bex client: was bex.write, now bex.read)"}, asks: true},
		"a narrower scope": {
			edit: []string{"MCP list_repos = app: bex.read+bex.write", "MCP list_repos = app: none"},
			want: []string{"MCP list_repos = app: none; role: can_create; key: git.view\nAn app,"}},

		"a weaker relation": {
			edit: []string{"bex.write; role: can_create; key: postgres.manage", "bex.write; role: can_operate; key: postgres.manage"},
			want: []string{"MCP create_postgres: contributor gains it (role: was can_create, now can_operate)"}, asks: true},
		"a relation dropped": {
			edit: []string{"role: can_manage;", "role: any;"},
			want: []string{"MCP streams: viewer, contributor, developer, billing, an organization member with can_join, " +
				"an organization member with can_join_as_admin gains it (role: was can_manage, now any)"}, asks: true},
		"an argument a role was refused": {
			edit: []string{"bex.read; role: can_manage;", "bex.read; role: can_create; role, every call: can_create+can_manage;"},
			want: []string{"MCP streams: developer gains it (role: was can_manage, now can_create)\n"}, asks: true},
		"an organization member": {
			edit: []string{"role: can_manage;", "role: can_join;"},
			want: []string{"an organization member with can_join gains it"}, asks: true},
		"a stronger relation": {
			edit: []string{"role: can_create; key: git.view", "role: can_manage; key: git.view"},
			want: []string{"refuses callers that were admitted (1):\n  MCP list_repos = app: bex.read+bex.write; role: can_manage; key: git.view\n"}},
		"a relation the same roles hold": {
			edit: []string{"role: can_create; key: git.view", "role: can_manage_keys; key: git.view"},
			want: []string{"asks the same callers for something else (1):\n  MCP list_repos = "}},

		"an action more keys hold": {
			edit: []string{"key: postgres.manage #", "key: postgres.view #"},
			want: []string{"MCP create_postgres: an API key with postgres:read gains it (key: was postgres.manage, now postgres.view)"}, asks: true},
		"an action other keys hold": {
			edit: []string{"key: git.view\nMCP", "key: postgres.manage+workspace.streams.view\nMCP"},
			want: []string{"MCP list_repos: an API key with postgres:read_write and workspaces:read gains it"}, asks: true},
		"an action of a build source": {
			edit: []string{"source: buildsources.env.set", "source: git.view"},
			want: []string{"MCP set_env_var: an API key with git:read gains it (key for a build source: was buildsources.env.set, now git.view)"}, asks: true},
		"an operation opened to scoped keys": {
			edit: []string{"role: can_join; key: none", "role: can_join; key: any"},
			want: []string{"MCP join_workspace: any API key gains it (key: was none, now any)"}, asks: true},
		"an operation opened to a key with All": {
			edit: []string{"role: can_join; key: none", "role: can_join; key: All permissions"},
			want: []string{"MCP join_workspace: an API key with All permissions gains it"}, asks: true},
		"one more way in": {
			edit: []string{"key: git.view\nMCP", "key: git.view | monitoring.logs\nMCP"},
			want: []string{"MCP list_repos: an API key with monitoring:read gains it"}, asks: true},
		"one way in fewer": {
			edit: []string{"workspace.streams.view | monitoring.streams", "workspace.streams.view"},
			want: []string{"refuses callers that were admitted (1):\n  MCP streams = "}},
		"one action more": {
			edit: []string{"key: git.view\nMCP", "key: git.view+postgres.view\nMCP"},
			want: []string{"refuses callers that were admitted (1):\n  MCP list_repos = "}},
		"an action every such key holds too": {
			edit: []string{"bex.read; role: can_manage; key: workspace.streams.view | monitoring.streams", "bex.read; role: can_manage; key: workspace.streams.view | monitoring.logs"},
			want: []string{"asks the same callers for something else (1):\n  MCP streams = "}},

		"a level that grants more": {
			edit: []string{"KEY postgres:read = postgres.view", "KEY postgres:read = postgres.view+postgres.manage"},
			want: []string{"open to callers that were refused (2):\n" +
				"  MCP create_postgres: an API key with postgres:read gains it (key: postgres.manage)\n" +
				"  KEY postgres:read: gains postgres.manage\n"}, asks: true},
		"a level that grants an action new to the catalog": {
			edit: []string{"KEY git:read = git.view", "KEY git:read = git.view+git.list"},
			want: []string{"asks the same callers for something else (1):\n  KEY git:read = git.view+git.list\n"}},
		"an operation moved to a new action more levels grant": {
			edit: []string{"postgres.manage #", "postgres.peek #", "KEY postgres:read = postgres.view", "KEY postgres:read = postgres.view+postgres.peek"},
			want: []string{"MCP create_postgres: an API key with postgres:read gains it (key: was postgres.manage, now postgres.peek)\n",
				"asks the same callers for something else (1):\n  KEY postgres:read = "}, asks: true},
		"a level that grants less": {
			edit: []string{"KEY postgres:read_write = postgres.view+postgres.manage", "KEY postgres:read_write = postgres.view"},
			want: []string{"refuses callers that were admitted (2):\n  MCP create_postgres = "}},

		"a new operation": {
			edit: []string{"KEY git:read = git.view", "KEY git:read = git.view\nMCP new_tool = app: bex.read; role: can_view; key: any"},
			want: []string{"no row in testdata/token_reach.txt (1):\n  MCP new_tool = app: bex.read; role: can_view; key: any\nAdd it"}},
		"a removed operation": {
			edit: []string{"MCP join_workspace = app: none; role: can_join; key: none\n", ""},
			want: []string{"a row for nothing (1):\n  MCP join_workspace\nDelete it"}},
	} {
		t.Run(name, func(t *testing.T) {
			for i := 0; i < len(tc.edit); i += 2 {
				if n := strings.Count(recorded, tc.edit[i]); n != 1 {
					t.Fatalf("the rows hold %q %d times, want once", tc.edit[i], n)
				}
			}
			got := reachDrift(table(recorded), table(strings.NewReplacer(tc.edit...).Replace(recorded)))
			if len(got) != len(tc.want) {
				t.Fatalf("got %d messages %q, want %d", len(got), got, len(tc.want))
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("message %q does not say %q", got[i], want)
				}
				if asks := strings.Contains(got[i], askBeforeWidening); asks != (tc.asks && i == 0) {
					t.Errorf("message %q asks before widening: %t", got[i], asks)
				}
			}
		})
	}
	for _, bad := range []string{"MCP x app: bex.read", "MCP x = bex.read", "MCP x = apps: bex.read", "MCP x = app: bex.read\nMCP x = app: none"} {
		if _, err := parseReachTable(bad); err == nil {
			t.Errorf("parseReachTable accepted %q", bad)
		}
	}
}
