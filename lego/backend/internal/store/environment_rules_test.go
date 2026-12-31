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

package store

import (
	"context"
	"slices"
	"strconv"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rulesStore is a placementStore whose services know their environment's
// rules. Another call has the turn of the environments in busy.
type rulesStore struct {
	*placementStore
	busy   map[string]bool
	listed func() // runs once the desired services are read
}

func (s *rulesStore) ListDesiredApps(ctx context.Context) ([]DesiredApp, error) {
	desired, err := s.memStore.ListDesiredApps(ctx)
	for i, d := range desired {
		if e, ok := s.environments[d.EnvironmentID]; ok {
			desired[i].EnvironmentRules = e.MemberRules()
		}
	}
	if s.listed != nil {
		s.listed()
	}
	return desired, err
}

func (s *rulesStore) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	if s.busy[id] {
		return ErrEnvironmentLocked
	}
	return fn(ctx)
}

var (
	allowAll   = []core.IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}, {CIDRBlock: "::/0"}}
	officeOnly = []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
)

func rulesReconciler(t *testing.T) (*Reconciler, *rulesStore, client.Client) {
	t.Helper()
	r, placements, cl := placementReconciler(t)
	st := &rulesStore{placementStore: placements, busy: map[string]bool{}}
	r.Store = st
	return r, st, cl
}

// member creates a member of environment environmentID ("" for none), one of
// prj-a's, which carries layer and is labeled isolated in isolation.
func (s *rulesStore) member(t *testing.T, r *Reconciler, cl client.Client, kind, environmentID string, layer []string, isolation string) client.Object {
	t.Helper()
	var obj client.Object
	if kind == "service" {
		row, err := s.CreateApp(t.Context(), App{TenantID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		if environmentID != "" {
			row.ProjectID, row.EnvironmentID = "prj-a", environmentID
			s.apps[row.ID] = row
		}
		desired, err := s.ListDesiredApps(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		obj = r.projectApp(t.Context(), desired[0])
		delete(obj.GetLabels(), core.LabelNetworkIsolation)
	} else {
		obj = placementFixture(kind, "tea-a", "prj-a", environmentID)
	}
	*environmentLayer(obj) = layer
	if isolation != "" {
		obj.GetLabels()[core.LabelNetworkIsolation] = isolation
	}
	if err := cl.Create(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

// passed is member after one pass of r.
func passed(t *testing.T, r *Reconciler, cl client.Client, member client.Object) client.Object {
	t.Helper()
	if err := r.ReconcileOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	after := member.DeepCopyObject().(client.Object)
	*environmentLayer(after) = nil // the read leaves out what is not set
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(member), after); err != nil {
		t.Fatal(err)
	}
	return after
}

// w34-routine/636: a pass gives a member that enforces other rules than its
// environment's those, once, and writes no other member.
func TestAPassRepairsOnlyMembersThatEnforceOtherRules(t *testing.T) {
	for _, kind := range []string{"service", "postgres", "keyvalue"} {
		for name, tc := range map[string]struct {
			rules     []core.IPAllowListEntry
			isolated  bool
			layer     []string
			isolation string
			repaired  bool
		}{
			"open where its environment is restricted":    {officeOnly, false, nil, "", true},
			"open where its environment admits nobody":    {nil, false, nil, "", true},
			"restricted where its environment is open":    {allowAll, false, []string{"203.0.113.1/32"}, "", true},
			"reachable where its environment is isolated": {allowAll, true, []string{"0.0.0.0/0", "::/0"}, "", true},
			"isolated where its environment is not":       {allowAll, false, nil, "env-a", true},
			"isolated with another environment":           {officeOnly, true, []string{"203.0.113.1/32"}, "env-b", true},
			"with its environment's rules":                {officeOnly, true, []string{"203.0.113.1/32"}, "env-a", false},
			"with no layer where its environment is open": {allowAll, false, nil, "", false},
		} {
			t.Run(kind+" "+name, func(t *testing.T) {
				r, st, cl := rulesReconciler(t)
				st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: tc.rules, NetworkIsolationEnabled: tc.isolated}
				before := st.member(t, r, cl, kind, "env-a", tc.layer, tc.isolation)
				layer, isolation := tc.layer, tc.isolation
				if tc.repaired {
					layer, isolation = core.EnvironmentLayerCIDRs(tc.rules), core.WithNetworkIsolation("env-a", tc.isolated)
				}
				after := passed(t, r, cl, before)
				if got := *environmentLayer(after); !slices.Equal(got, layer) || after.GetLabels()[core.LabelNetworkIsolation] != isolation {
					t.Errorf("enforces %v, isolated in %q; want %v, %q", got, after.GetLabels()[core.LabelNetworkIsolation], layer, isolation)
				}
				if written := after.GetResourceVersion() != before.GetResourceVersion(); written != tc.repaired {
					t.Errorf("written = %v, want %v", written, tc.repaired)
				}
				// New rules restart nothing, and a datastore says so
				// (w34-routine/638). A change of labels alone adds no
				// generation, and a mark on it would hide the next restart.
				mark := ""
				if kind != "service" && !slices.Equal(layer, tc.layer) {
					mark = strconv.FormatInt(before.GetGeneration()+1, 10)
				}
				if got := after.GetAnnotations()[core.AnnotationRestartFreeGeneration]; got != mark {
					t.Errorf("marks generation %q as restarting nothing, want %q", got, mark)
				}
				if again := passed(t, r, cl, after); again.GetResourceVersion() != after.GetResourceVersion() {
					t.Error("the next pass wrote it again")
				}
			})
		}
	}
}

// While a Blueprint sync has written only one of a service's App and its row, a
// pass leaves the App in the environment the sync wrote it in, with what that
// one has saved. Once the two agree it takes the mark of the move off.
func TestAPassLeavesAServiceASyncIsMovingWhereItsAppIs(t *testing.T) {
	for _, tc := range []struct{ app, row, want, mark string }{
		{app: "env-a", row: "env-b", want: "env-a", mark: "env-a/env-b"}, // its row went first
		{app: "env-b", row: "env-a", want: "env-b", mark: "env-a/env-b"}, // its App went first
		{app: "env-a", row: "env-a", want: "env-a", mark: "env-a/env-b"}, // about to begin
		{app: "env-b", row: "env-b", want: "env-b"},                      // over
		{app: "env-a", row: "", want: ""},                                // moved on by hand
	} {
		r, st, cl := rulesReconciler(t)
		st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: officeOnly, NetworkIsolationEnabled: true}
		st.environments["env-b"] = Environment{ID: "env-b", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: allowAll}
		app := st.member(t, r, cl, "service", tc.app, nil, "").(*appv1alpha1.App)
		core.MarkServiceMove(app, "env-a", "env-b")
		if err := cl.Update(t.Context(), app); err != nil {
			t.Fatal(err)
		}
		row := st.apps[app.Labels[LabelAppID]]
		if row.EnvironmentID = tc.row; tc.row == "" {
			row.ProjectID = ""
		}
		st.apps[row.ID] = row

		after := passed(t, r, cl, passed(t, r, cl, app)).(*appv1alpha1.App)
		var rules MemberRules
		if tc.want != "" {
			rules = st.environments[tc.want].MemberRules()
		}
		if got := after.Labels[core.LabelEnvironment]; got != tc.want || !rules.enforcedBy(after, tc.want) {
			t.Errorf("App in %q and row in %q: a pass leaves the App in %q with labels %v and %v", tc.app, tc.row, got, after.Labels, *environmentLayer(after))
		}
		if got := after.Annotations[core.AnnotServiceMove]; got != tc.mark {
			t.Errorf("App in %q and row in %q: marked %q, want %q", tc.app, tc.row, got, tc.mark)
		}
	}
}

// A service in no environment enforces no environment's rules.
func TestAPassTakesRulesFromAServiceInNoEnvironment(t *testing.T) {
	r, st, cl := rulesReconciler(t)
	after := passed(t, r, cl, st.member(t, r, cl, "service", "", []string{"203.0.113.1/32"}, "env-a"))
	if layer := *environmentLayer(after); layer != nil || core.HasNetworkIsolation(after.GetLabels()) {
		t.Errorf("enforces %v with labels %v, want nothing", layer, after.GetLabels())
	}
}

// A pass does not wait for another call that has the environment's turn, which
// is no error. The next one repairs what that call left.
func TestAPassLeavesAnEnvironmentWhoseTurnIsTaken(t *testing.T) {
	r, st, cl := rulesReconciler(t)
	st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: officeOnly}
	service, database := st.member(t, r, cl, "service", "env-a", nil, ""), st.member(t, r, cl, "postgres", "env-a", nil, "")
	for _, busy := range []bool{true, false} {
		st.busy["env-a"] = busy
		for _, member := range []client.Object{service, database} {
			if layer := *environmentLayer(passed(t, r, cl, member)); (layer == nil) != busy {
				t.Errorf("with the turn taken: %v, %T enforces %v", busy, member, layer)
			}
		}
	}
}

// A move writes a service's row, then its App. A pass that gives the App its
// environment's rules between the two asks for another, which gives it those of
// where it is (w3-routine/364).
func TestAPassBetweenTheTwoWritesOfAMoveAsksForAnother(t *testing.T) {
	r, st, cl := rulesReconciler(t)
	st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: officeOnly, NetworkIsolationEnabled: true}
	app := st.member(t, r, cl, "service", "env-a", nil, "")
	r.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			row := st.apps[app.GetLabels()[LabelAppID]]
			row.ProjectID, row.EnvironmentID = "", ""
			st.apps[row.ID] = row
			return cl.Patch(ctx, obj, patch, opts...)
		},
	})
	if passed(t, r, cl, app); len(r.kick) != 1 {
		t.Errorf("%d passes asked for, want 1", len(r.kick))
	}
	after := passed(t, r, cl, app)
	if layer := *environmentLayer(after); layer != nil || core.HasNetworkIsolation(after.GetLabels()) {
		t.Errorf("taken out of its environment, it enforces %v with labels %v, want nothing", layer, after.GetLabels())
	}
}

// A member being deleted is let go, and asks for no other pass.
func TestAPassLeavesAMemberBeingDeleted(t *testing.T) {
	r, st, cl := rulesReconciler(t)
	st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: officeOnly}
	member := st.member(t, r, cl, "service", "env-a", nil, "")
	member.SetFinalizers([]string{"bex.co/held"})
	if err := cl.Update(t.Context(), member); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(t.Context(), member); err != nil {
		t.Fatal(err)
	}
	if after := passed(t, r, cl, member); *environmentLayer(after) != nil || len(r.kick) != 0 {
		t.Errorf("enforces %v, %d passes asked for; want neither", *environmentLayer(after), len(r.kick))
	}
}

// Another control plane's members are its own to repair.
func TestAPassLeavesAnotherControlPlanesMembers(t *testing.T) {
	r, st, cl := rulesReconciler(t)
	st.environments["env-a"] = Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: officeOnly}
	for _, kind := range []string{"service", "postgres", "keyvalue"} {
		member := st.member(t, r, cl, kind, "env-a", nil, "")
		metav1.SetMetaDataLabel(member.(metav1.ObjectMetaAccessor).GetObjectMeta().(*metav1.ObjectMeta), ControlPlaneLabel, "dev-8")
		if err := cl.Update(t.Context(), member); err != nil {
			t.Fatal(err)
		}
		written := member.GetResourceVersion()
		if err := r.ReconcileOnce(t.Context()); err == nil {
			t.Error("another control plane's member was not reported")
		}
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(member), member); err != nil {
			t.Fatal(err)
		}
		if member.GetResourceVersion() != written {
			t.Errorf("the pass wrote another control plane's %s", kind)
		}
		if err := cl.Delete(t.Context(), member); err != nil {
			t.Fatal(err)
		}
	}
}

// An App created again from its row enforces what its environment has saved by
// then, though the pass read it before. One whose service moved since asks for
// the pass that sees where to.
func TestAnAppCreatedAgainEnforcesWhatItsEnvironmentReads(t *testing.T) {
	for _, moves := range []bool{false, true} {
		r, st, cl := rulesReconciler(t)
		e := Environment{ID: "env-a", ProjectID: "prj-a", TenantID: "tea-a", IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}}
		st.environments["env-a"] = e
		app := st.member(t, r, cl, "service", "env-a", nil, "").(*appv1alpha1.App)
		if err := cl.Delete(t.Context(), app); err != nil {
			t.Fatal(err)
		}
		st.listed = func() {
			if moves {
				row := st.apps[app.Labels[LabelAppID]]
				row.ProjectID, row.EnvironmentID = "", ""
				st.apps[row.ID] = row
				return
			}
			e.IPAllowList, e.NetworkIsolationEnabled = officeOnly, true
			st.environments["env-a"] = e
		}
		after := passed(t, r, cl, app)
		if asked := len(r.kick) == 1; asked != moves {
			t.Errorf("moved = %v: asked for another pass = %v", moves, asked)
		}
		if moves {
			if after = passed(t, r, cl, app); after.GetLabels()[core.LabelEnvironment] != "" || *environmentLayer(after) != nil {
				t.Errorf("taken out of its environment, it still enforces %v, labeled %v", *environmentLayer(after), after.GetLabels())
			}
			continue
		}
		if layer := *environmentLayer(after); !slices.Equal(layer, []string{"203.0.113.1/32"}) || after.GetLabels()[core.LabelNetworkIsolation] != "env-a" {
			t.Errorf("enforces %v with labels %v, want the rules saved before it was created", layer, after.GetLabels())
		}
	}
}
