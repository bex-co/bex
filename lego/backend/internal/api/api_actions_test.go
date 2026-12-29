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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// keySets is each set of actions a scoped key may be let through by.
func (a apiAction) keySets() [][]core.KeyAction {
	sets := append([][]core.KeyAction{a.key}, a.orKey...)
	if a.buildSourceKey != nil {
		sets = append(sets, a.buildSourceKey)
	}
	return sets
}

// setKey makes op need key in a copy of actionsByOp, and setClass makes it
// class: a guard's test shows it a table it must refuse.
func setKey(actions map[string]apiAction, op string, key ...core.KeyAction) {
	action := actions[op]
	action.key = key
	actions[op] = action
}

func setClass(actions map[string]apiAction, op, class string) {
	action := actions[op]
	action.class = class
	actions[op] = action
}

// actionCoverageProblems is every live operation no row lists and every listed
// one that is not live.
func actionCoverageProblems(live []string, actions map[string]apiAction) []string {
	var out []string
	for _, op := range live {
		if _, listed := actions[op]; !listed {
			out = append(out, fmt.Sprintf("no row of apiActions (api_actions.go) lists %s: %s. "+
				"Until one does, it is a write for a token and refused to every scoped key", op, rowToExtend(op, actions)))
		}
	}
	for op := range actions {
		if !slices.Contains(live, op) {
			out = append(out, fmt.Sprintf("apiActions lists %s, which is no live operation: rename or remove it", op))
		}
	}
	slices.Sort(out)
	return out
}

// rowToExtend says where op belongs: the row of its GraphQL or MCP namesake, or
// one its author chooses.
func rowToExtend(op string, actions map[string]apiAction) string {
	for other := range actions {
		if namesakes(op, other) {
			return "add it to the row of " + other + ", or give it one of its own with the reason they differ"
		}
	}
	return "add it to the row of the same action on another surface, or write a row with its class and key"
}

// Every live REST, GraphQL and MCP operation has a row, so its author chose
// what a token and a key need for it (w27/m1139), and every row's are live.
func TestEveryOperationHasAnAction(t *testing.T) {
	for _, p := range actionCoverageProblems(liveScopeOperations(t), actionsByOp) {
		t.Error(p)
	}
}

func TestActionCoverageNamesTheOperation(t *testing.T) {
	live := []string{"GQL Query.keyValue", "MCP get_key_value", "REST GET /v1/key-value/{id}"}
	actions := map[string]apiAction{"GQL Query.keyValue": {}, "REST GET /v1/gone": {}}
	got := strings.Join(actionCoverageProblems(live, actions), "\n")
	for _, want := range []string{
		"lists MCP get_key_value: add it to the row of GQL Query.keyValue",
		"lists REST GET /v1/key-value/{id}: add it to the row of the same action",
		"apiActions lists REST GET /v1/gone, which is no live operation",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems = %s\nwant one saying %q", got, want)
		}
	}
	if n := strings.Count(got, "\n") + 1; n != 3 {
		t.Errorf("%d problems, want 3:\n%s", n, got)
	}
}

// An operation no row lists fails closed: a token needs bex.write, whatever its
// name says, and a scoped key is refused (TestScopedKeyGrantFailsClosed).
func TestAnUnlistedOperationFailsClosed(t *testing.T) {
	as := func(scope string) error {
		ctx := core.WithIdentity(context.Background(), oauthID(scope))
		return (&Server{}).requireScopeClass(ctx, "REST GET /v1/an-operation-nobody-listed")
	}
	if err := as(core.ScopeRead); err == nil {
		t.Error("a bex.read token passed")
	}
	if err := as(core.ScopeWrite); err != nil {
		t.Errorf("a bex.write token was refused: %v", err)
	}
}

// Which of two rows held would depend on their order.
func TestAnOperationListedTwiceIsRefused(t *testing.T) {
	defer func() {
		if got := fmt.Sprint(recover()); !strings.Contains(got, "MCP list_services twice") {
			t.Errorf("expandActions = %s, want it to name the operation", got)
		}
	}()
	expandActions(append(slices.Clone(apiActions), apiAction{class: core.OpClassRead, ops: []string{"MCP list_services"}}))
}

// Every row has a class, and catalog actions or exactly one marker.
func TestActionRowsAreWellFormed(t *testing.T) {
	classes := []string{core.OpClassRead, core.OpClassWrite, core.OpClassSensitive, core.OpClassMint}
	for _, row := range apiActions {
		if !slices.Contains(classes, row.class) {
			t.Errorf("%v: unknown class %q", row.ops, row.class)
		}
		if row.writeScope && row.class != core.OpClassRead {
			t.Errorf("%v: writeScope says nothing about a %s row", row.ops, row.class)
		}
		if len(row.ops) == 0 {
			t.Errorf("a row lists no operation: %+v", row)
		}
		for i, set := range row.keySets() {
			marker := i == 0 && len(set) == 1 && (set[0] == core.KeyAnyGrant || set[0] == core.KeyNoGrant)
			if len(set) == 0 {
				t.Errorf("%v: an empty set of actions lets every key through", row.ops)
			}
			if unknown := slices.IndexFunc(set, func(a core.KeyAction) bool { return !core.KnownKeyAction(a) }); unknown >= 0 && !marker {
				t.Errorf("%v: unknown action %q, or a marker beside another", row.ops, set[unknown])
			}
		}
		if row.keyWithAll && !slices.Contains(row.key, core.KeyNoGrant) {
			t.Errorf("%v: keyWithAll says nothing about a row a scoped key can be granted", row.ops)
		}
	}
}

// namesakes reports whether a and b are one GraphQL field and the MCP tool of
// the same name, a read's with its get_ or list_.
func namesakes(a, b string) bool {
	if strings.HasPrefix(a, "MCP ") {
		a, b = b, a
	}
	_, field, isField := strings.Cut(a, ".")
	tool, isTool := strings.CutPrefix(b, "MCP ")
	if !isField || !isTool || !strings.HasPrefix(a, "GQL ") {
		return false
	}
	name := strings.ToLower(field)
	tool = strings.ReplaceAll(tool, "_", "")
	return tool == name || strings.HasPrefix(a, "GQL Query.") && (tool == "get"+name || tool == "list"+name)
}

// operationVerbs is the service methods each operation calls, sorted: what the
// code of its handler names, or, where the walk cannot follow the handler, what
// a refused call of it is audited as. A verb's dry run is the verb.
func operationVerbs(t *testing.T) map[string][]string {
	t.Helper()
	_, named := capturedVerbRelationsForCatalog(t)
	verbs := map[string][]string{}
	for op, vs := range named {
		verbs[op] = slices.DeleteFunc(slices.Clone(vs), func(v string) bool { return strings.HasSuffix(v, "DryRun") })
	}
	f := newAuthzFirstFixture(t, sweepIdentity)
	for _, call := range f.reachCalls(func(op string) bool { return len(named[op]) == 0 }) {
		for _, v := range call.verbs {
			pkg, method, _ := strings.Cut(v, ".")
			verbs[call.op] = append(verbs[call.op], "*"+pkg+".Service."+method) // as the walk writes one
		}
	}
	for op, vs := range verbs {
		verbs[op] = slices.Compact(slices.Sorted(slices.Values(vs)))
	}
	return verbs
}

// sameRequirement reports whether a and b ask the same of a token and of a key,
// in whatever order they name the actions.
func sameRequirement(opA string, a apiAction, opB string, b apiAction) bool {
	same := func(x, y []core.KeyAction) bool {
		return slices.Equal(slices.Sorted(slices.Values(x)), slices.Sorted(slices.Values(y)))
	}
	// A REST route names one kind of target; its GraphQL and MCP forms take
	// either, and are compared by what they ask for that kind.
	restA, restB := strings.HasPrefix(opA, "REST "), strings.HasPrefix(opB, "REST ")
	return a.class == b.class && a.writeScope == b.writeScope && same(a.keyFor(isBuildSourceRoute(opB)), b.keyFor(isBuildSourceRoute(opA))) && slices.EqualFunc(a.orKey, b.orKey, same) &&
		a.keyWithAll == b.keyWithAll && a.organizationKey == b.organizationKey &&
		(restA || restB || same(a.buildSourceKey, b.buildSourceKey))
}

// actionDifferenceProblems is every pair of operations that are the same action
// and require different things with no reason in either's row (difference), and
// every reason that explains no such pair. Two operations are the same action
// when they call the same verbs, when both change something and share a verb no
// read calls, or when they are namesakes.
func actionDifferenceProblems(rows []apiAction, verbs map[string][]string) []string {
	actions := expandActions(rows)
	rowOf := map[string]int{}
	for i, row := range rows {
		for _, op := range row.ops {
			rowOf[op] = i
		}
	}
	readVerbs := map[string]bool{}
	for op, action := range actions {
		for _, v := range verbs[op] {
			readVerbs[v] = readVerbs[v] || action.class == core.OpClassRead
		}
	}
	sameAction := func(a, b string) bool {
		if isBuildSourceRoute(a) != isBuildSourceRoute(b) && strings.HasPrefix(a, "REST ") && strings.HasPrefix(b, "REST ") {
			return false // a service's route and a build source's
		}
		return len(verbs[a]) > 0 && slices.Equal(verbs[a], verbs[b]) || namesakes(a, b) ||
			actions[a].class != core.OpClassRead && actions[b].class != core.OpClassRead &&
				slices.ContainsFunc(verbs[a], func(v string) bool { return !readVerbs[v] && slices.Contains(verbs[b], v) })
	}
	explains := func(a, b string) bool {
		from := rows[rowOf[a]].differs.from
		return from != "" && slices.Contains(rows[rowOf[b]].ops, from)
	}

	var out []string
	explained := map[int]bool{}
	ops := slices.Sorted(maps.Keys(actions))
	for i, a := range ops {
		for _, b := range ops[i+1:] {
			if rowOf[a] == rowOf[b] || !sameAction(a, b) || sameRequirement(a, actions[a], b, actions[b]) {
				continue
			}
			switch {
			case explains(a, b):
				explained[rowOf[a]] = true
			case explains(b, a):
				explained[rowOf[b]] = true
			default:
				out = append(out, fmt.Sprintf("%s (%s %v) and %s (%s %v) are the same action: require the same, or say why not in one row's differs",
					a, actions[a].class, actions[a].key, b, actions[b].class, actions[b].key))
			}
		}
	}
	for i, row := range rows {
		if (row.differs.from != "" || row.differs.why != "") && (!explained[i] || row.differs.why == "") {
			out = append(out, fmt.Sprintf("the row of %s differs from %q for %q, but no pair of theirs differs, or it gives no reason",
				row.ops[0], row.differs.from, row.differs.why))
		}
	}
	return out
}

// An action asks for the same on REST, GraphQL and MCP, or its row says why it
// does not.
func TestActionFormsThatDifferSayWhy(t *testing.T) {
	verbs := operationVerbs(t)
	for _, p := range actionDifferenceProblems(apiActions, verbs) {
		t.Error(p)
	}

	// The check has teeth. With no reason written, each pair that needs one is
	// reported.
	unexplained := slices.Clone(apiActions)
	for i := range unexplained {
		unexplained[i].differs = difference{}
	}
	got := actionDifferenceProblems(unexplained, verbs)
	for _, row := range apiActions {
		if row.differs.from == "" {
			continue
		}
		at := slices.IndexFunc(apiActions, func(r apiAction) bool { return slices.Contains(r.ops, row.differs.from) })
		if at < 0 || !slices.ContainsFunc(got, func(p string) bool { return namesOneOf(p, row.ops) && namesOneOf(p, apiActions[at].ops) }) {
			t.Errorf("with its reason deleted, the row of %s is not reported against %s's", row.ops[0], row.differs.from)
		}
	}

	// So are one surface's form of an action weakened on its own, and a reason
	// for no difference.
	drifted := slices.Clone(apiActions)
	drifted[0].differs = difference{from: "MCP list_services", why: "no reason"}
	weakened := []string{"REST PUT /v1/key-value/{id}/ip-allow-list", "GQL Mutation.deleteService", "MCP get_deploy"}
	for _, op := range weakened {
		at := slices.IndexFunc(drifted, func(r apiAction) bool { return slices.Contains(r.ops, op) })
		drifted[at].ops = slices.DeleteFunc(slices.Clone(drifted[at].ops), func(o string) bool { return o == op })
		drifted = append(drifted, apiAction{class: core.OpClassRead, key: []core.KeyAction{core.KeyAnyGrant}, ops: []string{op}})
	}
	got = actionDifferenceProblems(drifted, verbs)
	for _, op := range weakened {
		if !slices.ContainsFunc(got, func(p string) bool { return namesOneOf(p, []string{op}) }) {
			t.Errorf("%s given a row of its own is not reported: %q", op, got)
		}
	}
	if !slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, "the row of "+apiActions[0].ops[0]+" differs") }) {
		t.Errorf("a reason for no difference is not reported: %q", got)
	}
}

// namesOneOf reports whether problem, one of actionDifferenceProblems' pairs, is
// about one of ops.
func namesOneOf(problem string, ops []string) bool {
	return slices.ContainsFunc(ops, func(op string) bool { return strings.Contains(problem, op+" (") })
}
