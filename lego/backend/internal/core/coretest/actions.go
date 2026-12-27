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

package coretest

import (
	"cmp"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// ActionTable compares the rows a package's ActionCapabilities projects with
// what the verbs they preview answer (w27/m1143). F is the package's fixture:
// a service over one resource in one state.
type ActionTable[F any] struct {
	// Rows is the projection of f's resource.
	Rows func(f F) ([]core.ActionDecision, error)
	// Verbs is the real verb behind each action, never a stub of it. It
	// answers NotCompared for a state it cannot be called in here.
	Verbs map[string]func(f F) error
	// Covers are the actions the table answers for, and it passes over the
	// rows of any other. Empty is every action the package under test projects.
	Covers []string
	// Elsewhere are the actions another package's table compares, so that no
	// state here needs to.
	Elsewhere []string
	// Intended is every difference that stays, with its reason.
	Intended []IntendedDifference
	// States are the states worth telling apart. New is called for the rows
	// and once more for each verb, since a verb changes what it runs on.
	States []ActionState[F]
}

// ActionState is a named state of the package's fixture.
type ActionState[F any] struct {
	Name string
	New  func(t *testing.T) F
}

// IntendedDifference is a row that does not say what its verb answers, on
// purpose: Why is the reason. It covers Action wherever the row carries
// Precondition ("" for a row that reads ready) and the verb's error has the
// words Refusal ("" for a success), only in the states named when it names any.
type IntendedDifference struct {
	Action       string
	Precondition string
	Refusal      string
	States       []string
	Why          string
}

func (d IntendedDifference) covers(state string, row core.ActionDecision, verbErr error) bool {
	if verbErr == nil && d.Refusal != "" || verbErr != nil && (d.Refusal == "" || !strings.Contains(verbErr.Error(), d.Refusal)) {
		return false
	}
	return row.Action == d.Action && row.Outcome == core.DecisionAllowed && row.Precondition == d.Precondition &&
		(len(d.States) == 0 || slices.Contains(d.States, state))
}

// NotCompared is a Verbs entry's answer in a state where there is no verb to
// call: why says so. Every action still needs states that compare it.
func NotCompared(why string) error { return notCompared(why) }

type notCompared string

func (why notCompared) Error() string { return "not compared: " + string(why) }

// ActionsWithVerbsElsewhere are the actions whose verb ends in another
// package: a restart and the deploy a resume opens in deploys, and the
// temporary instance of a cron job's shell in jobs. apps' table leaves them to
// internal/api's, which fails until it compares each.
var ActionsWithVerbsElsewhere = []string{core.ActionRestart, core.ActionResume, core.ActionShell}

// Run compares every row in every state, then checks that every action the
// table covers was compared.
func (tab ActionTable[F]) Run(t *testing.T) {
	t.Helper()
	compared, ready, refused := map[string]bool{}, map[string]bool{}, map[string]bool{}
	used, ran := map[int]bool{}, 0
	for _, state := range tab.States {
		t.Run(state.Name, func(t *testing.T) {
			ran++
			rows, err := tab.Rows(state.New(t))
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			for action, verb := range tab.Verbs {
				if !slices.ContainsFunc(rows, func(row core.ActionDecision) bool { return row.Action == action }) && verb(state.New(t)) == nil {
					t.Errorf("%s in state %q: there is no row and the verb succeeds", action, state.Name)
				}
			}
			for _, row := range rows {
				if len(tab.Covers) > 0 && !slices.Contains(tab.Covers, row.Action) {
					continue
				}
				if row.Outcome != core.DecisionAllowed && row.Precondition != "" {
					t.Errorf("%s in state %q: %s, and it still tells the caller %s", row.Action, state.Name, row.Outcome, row.Precondition)
				}
				verb := tab.Verbs[row.Action]
				if verb == nil {
					t.Errorf("%s has no case: add its real verb to this package's table", row.Action)
					continue
				}
				verbErr := verb(state.New(t))
				if errors.As(verbErr, new(notCompared)) {
					t.Logf("%s: %v", row.Action, verbErr)
					continue
				}
				compared[row.Action] = true
				if rowRefusal(row) == "" {
					ready[row.Action] = true
				} else {
					refused[row.Action] = true
				}
				problem := actionProblem(row, verbErr)
				i := slices.IndexFunc(tab.Intended, func(d IntendedDifference) bool { return d.covers(state.Name, row, verbErr) })
				switch {
				case i < 0 && problem != "":
					t.Errorf("%s in state %q: %s", row.Action, state.Name, problem)
				case i >= 0 && problem == "":
					t.Errorf("%s in state %q: the row and the verb agree, so take out the intended difference (%s)",
						row.Action, state.Name, tab.Intended[i].Why)
				case i >= 0:
					used[i] = true
				}
			}
		})
	}
	if ran < len(tab.States) {
		return // -run picked some states: nothing to say about the rest
	}
	for i, d := range tab.Intended {
		if !used[i] || strings.TrimSpace(d.Why) == "" {
			t.Errorf("the intended difference of %s (%q, %v) needs a reason and a state that shows it", d.Action, d.Precondition, d.States)
		}
	}
	for action := range compared {
		if !ready[action] || !refused[action] {
			t.Errorf("%s: the states show it ready %t and refused %t, want both", action, ready[action], refused[action])
		}
	}
	if len(tab.Covers) > 0 {
		reportUncompared(t, tab.Covers, compared)
		return
	}
	for _, action := range tab.Elsewhere {
		compared[action] = true
	}
	EveryActionCompared(t, slices.Collect(maps.Keys(compared))...)
}

// actionProblem is how row misreports verbErr, its verb's answer: "" when
// they agree on whether the action works and, where it does not, on why.
func actionProblem(row core.ActionDecision, verbErr error) string {
	says := rowRefusal(row)
	switch {
	case says == "" && verbErr == nil:
		return ""
	case says == "":
		return "the row reads ready and the verb refuses: " + verbErr.Error()
	case verbErr == nil:
		return "the row says " + says + " and the verb succeeds"
	}
	if answers := refusalReason(verbErr); answers != says {
		return "the row says " + says + " and the verb refuses for " + answers + ": " + verbErr.Error()
	}
	return ""
}

// rowRefusal is the reason row gives for not being ready, "" when it is. A
// protected environment's confirmation is a hint: no verb asks for it.
func rowRefusal(row core.ActionDecision) string {
	switch {
	case row.Outcome == core.DecisionDenied:
		return cmp.Or(row.Reason, row.Outcome)
	case row.Outcome != core.DecisionAllowed:
		return core.PrecondUnavailable
	case row.Precondition == core.PrecondProtectedConfirmation:
		return ""
	}
	return row.Precondition
}

// refusalReason is the reason a row must give for err, a verb's refusal. It is
// told by its code where it has one, and by the words the caller reads where it
// has none. One listed in neither agrees with no row, so that a broken fixture's
// error does not pass for a refusal.
func refusalReason(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		if reason := refusalCodes[coded.Code]; reason != "" {
			return reason
		}
	}
	switch {
	case errors.Is(err, core.ErrForbidden):
		return core.ReasonInsufficientPermission
	case errors.Is(err, core.ErrBillingEnforced), errors.Is(err, core.ErrPaymentRequired):
		return core.PrecondBillingBlocked
	case errors.Is(err, core.ErrUnavailable):
		return core.PrecondUnavailable
	}
	for _, r := range refusalWords {
		if strings.Contains(err.Error(), r.words) {
			return r.reason
		}
	}
	return "a reason refusalWords does not list"
}

var refusalCodes = map[string]string{
	core.ProtectedPlacementCode:     core.ReasonProtectedEnvironmentAdmin,
	core.InsufficientScopeCode:      core.ReasonMissingOAuthScope,
	"POSTGRES_REPLICA_PRIMARY_ONLY": core.ReasonPrimaryOnly,
	"POSTGRES_RECOVERY_FAILED":      core.PrecondRecoveryFailed,
	"POSTGRES_FREE_EXPIRED":         core.PrecondExpired,
	"FREE_INSTANCE_HOURS_EXHAUSTED": core.PrecondFreeHoursExhausted,
	"OUTBOUND_BANDWIDTH_EXHAUSTED":  core.PrecondBandwidthExhausted,
	"FREE_TIER_HIGH_EGRESS":         core.PrecondHighEgress,
	"CRON_NO_SUCCESSFUL_BUILD":      core.PrecondNoSuccessfulBuild,
	"DISK_LIMIT":                    core.PrecondDiskAttached,
	"DISK_RESTORE_IN_PROGRESS":      core.PrecondDiskRestoreInProgress,
}

var refusalWords = []struct{ words, reason string }{
	{"suspended", core.PrecondSuspended},
	{"no live deploy", core.PrecondNoRunningInstance},
	{"no successful deploy", core.PrecondNoRunningInstance},
	{"paid compute plan", core.PrecondPaidPlanRequired},
	{"paid web service plan", core.PrecondPaidPlanRequired},
	{"require the Scale plan", core.PrecondScalePlanRequired},
	{"more than one instance", core.PrecondMultipleInstances},
	{"cannot use autoscaling", core.PrecondAutoscalingEnabled},
	{"has not built yet", core.PrecondBuildSourceNotBuilt},
	{"no active run", core.PrecondNoActiveRun},
	{"nothing to roll back to", core.PrecondNoEligibleRollbackTarget},
	{"is already", core.PrecondNoActiveDeploy},
	{"not store-managed", core.PrecondUnavailable},
	{"not managed by the control plane", core.PrecondUnavailable},
	{"not supported for cron jobs", core.PrecondUnavailable},
	{"deploy not found", core.PrecondUnavailable},
	{"build source of service web no longer exists", core.PrecondUnavailable},
	{"store down", core.PrecondUnavailable}, // a store that a state breaks
	{"store unreachable", core.PrecondUnavailable},
}

// Each makes changes in order: one change of a fixture, for a state that
// combines several.
func Each[T any](changes ...func(T)) func(T) {
	return func(v T) {
		for _, change := range changes {
			change(v)
		}
	}
}

// ConnectedApp is a person's token from the OAuth client clientID, with every
// scope: a connected app's, unless the platform registry lists the client.
func ConnectedApp(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "user-a", Method: core.MethodOAuth2, Human: true, ClientID: clientID,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeSensitive + " " + core.ScopeWrite,
	})
}

// EveryActionCompared fails for each action the package under test projects
// (a core.DecideAction call outside its tests) that is not in compared.
func EveryActionCompared(t *testing.T, compared ...string) {
	t.Helper()
	projected, err := ProjectedActions(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(projected) == 0 {
		t.Fatal("found no core.DecideAction call in this package; the walk looks broken")
	}
	set := map[string]bool{}
	for _, action := range compared {
		set[action] = true
	}
	reportUncompared(t, projected, set)
}

func reportUncompared(t *testing.T, actions []string, compared map[string]bool) {
	t.Helper()
	for _, action := range actions {
		if !compared[action] {
			t.Errorf("%s has no case: no state compares its row with its real verb", action)
		}
	}
}

// ProjectedActions is the ids of the actions the Go package in dir, a
// directory beside core's, decides a row for.
func ProjectedActions(dir string) ([]string, error) {
	ids := map[string]string{}
	if err := inspectPackage(filepath.Join(dir, "..", "core"), func(n ast.Node) error {
		spec, ok := n.(*ast.ValueSpec)
		if ok && len(spec.Names) == 1 && len(spec.Values) == 1 && strings.HasPrefix(spec.Names[0].Name, "Action") {
			if lit, ok := spec.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				id, err := strconv.Unquote(lit.Value)
				ids[spec.Names[0].Name] = id
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	var out []string
	err := inspectPackage(dir, func(n ast.Node) error {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return nil
		}
		if fn, ok := call.Fun.(*ast.SelectorExpr); !ok || fn.Sel.Name != "DecideAction" {
			return nil
		}
		action, ok := call.Args[0].(*ast.SelectorExpr)
		if !ok || ids[action.Sel.Name] == "" {
			return errors.New("a DecideAction call does not name its action as one of core's Action constants, so no test can tell which it is")
		}
		out = append(out, ids[action.Sel.Name])
		return nil
	})
	slices.Sort(out)
	return slices.Compact(out), err
}

// inspectPackage calls f on every node of the non-test Go files in dir.
func inspectPackage(dir string, f func(ast.Node) error) error {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if n != nil && err == nil {
				err = f(n)
			}
			return err == nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
