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
	"errors"
	"slices"
	"strconv"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// workspacesStore is a rulesStore whose workspaces have IP rules.
type workspacesStore struct {
	*rulesStore
	saved  map[string][]core.IPAllowListEntry
	broken bool
	read   func() // runs once all of them are read
}

func (s *workspacesStore) AllWorkspaceIPAllowLists(context.Context) (map[string][]core.IPAllowListEntry, error) {
	if s.broken {
		return nil, errors.New("db down")
	}
	if s.read != nil {
		defer s.read()
	}
	out := map[string][]core.IPAllowListEntry{}
	for id, entries := range s.saved {
		out[id] = entries
	}
	return out, nil
}

func (s *workspacesStore) WorkspaceIPAllowList(_ context.Context, id string) ([]core.IPAllowListEntry, bool, error) {
	entries, ok := s.saved[id]
	return entries, ok, nil
}

func workspacesReconciler(t *testing.T) (*Reconciler, *workspacesStore, client.Client) {
	t.Helper()
	r, rules, cl := rulesReconciler(t)
	st := &workspacesStore{rulesStore: rules, saved: map[string][]core.IPAllowListEntry{}}
	r.Store = st
	return r, st, cl
}

// workspaceLayer is what resource carries of its workspace's rules.
func workspaceLayer(resource client.Object) *[]string {
	switch r := resource.(type) {
	case *appv1alpha1.App:
		return &r.Spec.WorkspaceIPAllowList
	case *appv1alpha1.Database:
		return &r.Spec.WorkspaceIPAllowList
	case *appv1alpha1.KeyValue:
		return &r.Spec.WorkspaceIPAllowList
	}
	panic("unexpected test resource")
}

// resource creates one of workspace tea-a in no environment, which carries
// layer of its workspace's rules.
func (s *workspacesStore) resource(t *testing.T, r *Reconciler, cl client.Client, kind string, layer []string) client.Object {
	t.Helper()
	obj := s.member(t, r, cl, kind, "", nil, "")
	*workspaceLayer(obj) = layer
	delete(obj.GetLabels(), core.LabelProject)
	if err := cl.Update(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

// afterPass is resource after one pass of r, which answers whether the pass
// failed.
func afterPass(t *testing.T, r *Reconciler, cl client.Client, resource client.Object) (client.Object, error) {
	t.Helper()
	failed := r.ReconcileOnce(t.Context())
	after := resource.DeepCopyObject().(client.Object)
	*workspaceLayer(after) = nil // the read leaves out what is not set
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(resource), after); err != nil {
		t.Fatal(err)
	}
	return after, failed
}

// w34-routine/637: a pass gives a resource that enforces other IP rules than
// its workspace's those, once, and writes no other. The write restarts nothing,
// and a datastore says so.
func TestAPassRepairsOnlyResourcesThatEnforceOtherWorkspaceRules(t *testing.T) {
	office, open := []string{"203.0.113.1/32"}, []string{"0.0.0.0/0", "::/0"}
	for _, kind := range []string{"service", "postgres", "keyvalue"} {
		for name, tc := range map[string]struct {
			saved    []core.IPAllowListEntry // nil for a workspace that never saved rules
			layer    []string
			repaired bool
		}{
			"open where its workspace is restricted":            {officeOnly, nil, true},
			"open where its workspace admits nobody":            {[]core.IPAllowListEntry{}, open, true},
			"with older rules":                                  {officeOnly, []string{"198.51.100.0/24"}, true},
			"restricted where its workspace is open":            {allowAll, office, true},
			"restricted where its workspace never saved rules":  {nil, office, true},
			"with its workspace's rules":                        {officeOnly, office, false},
			"with no rules where its workspace is open":         {allowAll, nil, false},
			"with no rules where its workspace never saved any": {nil, nil, false},
		} {
			t.Run(kind+" "+name, func(t *testing.T) {
				r, st, cl := workspacesReconciler(t)
				layer := tc.layer
				if tc.saved != nil {
					st.saved["tea-a"] = tc.saved
				}
				if tc.repaired {
					layer = nil
					if tc.saved != nil {
						layer = core.EnvironmentLayerCIDRs(tc.saved)
					}
				}
				before := st.resource(t, r, cl, kind, tc.layer)
				after, err := afterPass(t, r, cl, before)
				if err != nil {
					t.Fatal(err)
				}
				if got := *workspaceLayer(after); !slices.Equal(got, layer) {
					t.Errorf("enforces %v, want %v", got, layer)
				}
				if written := after.GetResourceVersion() != before.GetResourceVersion(); written != tc.repaired {
					t.Errorf("written = %v, want %v", written, tc.repaired)
				}
				mark := ""
				if tc.repaired && kind != "service" {
					mark = strconv.FormatInt(before.GetGeneration()+1, 10)
				}
				if got := after.GetAnnotations()[core.AnnotationRestartFreeGeneration]; got != mark {
					t.Errorf("marks generation %q as restarting nothing, want %q", got, mark)
				}
				if again, err := afterPass(t, r, cl, after); err != nil || again.GetResourceVersion() != after.GetResourceVersion() {
					t.Errorf("the next pass wrote it again (%v)", err)
				}
			})
		}
	}
}

// Render's rules do not cover a private service, which carries none.
func TestAPassGivesAPrivateServiceNoWorkspaceRules(t *testing.T) {
	r, st, cl := workspacesReconciler(t)
	st.saved["tea-a"] = officeOnly
	row, err := st.CreateApp(t.Context(), App{TenantID: "tea-a", Name: "private", Type: appv1alpha1.TypePrivateService, Image: "nginx", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // one creates it, the next compares it
		if err := r.ReconcileOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var apps appv1alpha1.AppList
	if err := cl.List(t.Context(), &apps, client.MatchingLabels{LabelAppID: row.ID}); err != nil || len(apps.Items) != 1 {
		t.Fatalf("%d Apps, %v", len(apps.Items), err)
	}
	if layer := apps.Items[0].Spec.WorkspaceIPAllowList; layer != nil {
		t.Errorf("a private service carries %v", layer)
	}
}

// Rules a pass could not read are no reason to open or close anything.
func TestAPassThatCannotReadTheRulesChangesNone(t *testing.T) {
	r, st, cl := workspacesReconciler(t)
	st.broken = true
	for _, kind := range []string{"service", "postgres", "keyvalue"} {
		before := st.resource(t, r, cl, kind, []string{"203.0.113.1/32"})
		after, err := afterPass(t, r, cl, before)
		if err == nil {
			t.Error("the failed read was not reported")
		}
		if after.GetResourceVersion() != before.GetResourceVersion() {
			t.Errorf("the pass wrote the %s: it enforces %v", kind, *workspaceLayer(after))
		}
	}
}

// One resource that cannot be written is reported, and holds up no other.
func TestAPassRepairsTheResourcesItCan(t *testing.T) {
	r, st, cl := workspacesReconciler(t)
	st.saved["tea-a"] = officeOnly
	service, database := st.resource(t, r, cl, "service", nil), st.resource(t, r, cl, "postgres", nil)
	r.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		if obj.GetName() == service.GetName() {
			return errors.New("apiserver down")
		}
		return cl.Patch(ctx, obj, patch, opts...)
	}})
	after, err := afterPass(t, r, cl, database)
	if err == nil {
		t.Error("the failed write was not reported")
	}
	if layer := *workspaceLayer(after); !slices.Equal(layer, []string{"203.0.113.1/32"}) {
		t.Errorf("the Postgres enforces %v, want its workspace's rules", layer)
	}
}

// Another control plane's resources are its own to repair.
func TestAPassLeavesAnotherControlPlanesResources(t *testing.T) {
	r, st, cl := workspacesReconciler(t)
	st.saved["tea-a"] = officeOnly
	for _, kind := range []string{"service", "postgres", "keyvalue"} {
		resource := st.resource(t, r, cl, kind, nil)
		metav1.SetMetaDataLabel(resource.(metav1.ObjectMetaAccessor).GetObjectMeta().(*metav1.ObjectMeta), ControlPlaneLabel, "dev-8")
		if err := cl.Update(t.Context(), resource); err != nil {
			t.Fatal(err)
		}
		after, err := afterPass(t, r, cl, resource)
		if err == nil {
			t.Error("another control plane's resource was not reported")
		}
		if after.GetResourceVersion() != resource.GetResourceVersion() {
			t.Errorf("the pass wrote another control plane's %s", kind)
		}
		if err := cl.Delete(t.Context(), after); err != nil {
			t.Fatal(err)
		}
	}
}

// An App created again from its row enforces what its workspace has saved by
// then, though the pass read it before.
func TestAnAppCreatedAgainEnforcesWhatItsWorkspaceReads(t *testing.T) {
	r, st, cl := workspacesReconciler(t)
	st.saved["tea-a"] = []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}
	app := st.resource(t, r, cl, "service", nil)
	if err := cl.Delete(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	st.read = func() { st.saved["tea-a"] = officeOnly }
	after, err := afterPass(t, r, cl, app)
	if err != nil {
		t.Fatal(err)
	}
	if layer := *workspaceLayer(after); !slices.Equal(layer, []string{"203.0.113.1/32"}) {
		t.Errorf("enforces %v, want the rules saved before it was created", layer)
	}
}
