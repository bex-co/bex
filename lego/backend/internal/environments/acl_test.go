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

package environments

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// acl_test.go exercises w6/m19's ACL side effects: core.LabelNetworkIsolation
// projection onto member App CRs (enforcement the operator's NetworkPolicy
// depends on, not just the storage round-trip environments_test.go covers)
// and ipAllowList propagation to Database/KeyValue.

func sampleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
}

func newServiceWithClient(st EnvironmentStore, apps ...*appv1alpha1.App) (*Service, client.Client) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	return &Service{Base: &core.Base{Authz: allowChecker{}, Client: cl, Namespace: "default"}, Store: st}, cl
}

func getApp(t *testing.T, cl client.Client, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &a); err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return &a
}

func TestSetServices_ProjectsLabelWhenIsolationEnabled(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"), sampleApp("worker"))

	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, nil); err != nil {
		t.Fatalf("SetACL: %v", err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != id.EnvironmentStorageID(e.ID) {
		t.Errorf("web's core.LabelNetworkIsolation = %q, want %q", got, id.EnvironmentStorageID(e.ID))
	}
	if got := getApp(t, cl, "worker").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("worker (never assigned) should carry no core.LabelNetworkIsolation, got %q", got)
	}
}

func TestSetServices_ClearsLabelWhenServiceLeaves(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"))

	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, nil)
	svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"})
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != id.EnvironmentStorageID(e.ID) {
		t.Fatalf("precondition: web should carry the label, got %q", got)
	}

	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, nil); err != nil {
		t.Fatalf("SetServices (empty): %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("web should have core.LabelNetworkIsolation cleared after leaving, got %q", got)
	}
}

func TestSetServices_NoLabelWhenIsolationDisabled(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"))

	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("networkIsolationEnabled=false (default) should never label the App, got %q", got)
	}
}

func TestSetACL_TogglingIsolationSyncsExistingMembers(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"))

	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"})
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Fatalf("precondition: no label before isolation is enabled, got %q", got)
	}

	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, nil); err != nil {
		t.Fatalf("SetACL (enable isolation): %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != id.EnvironmentStorageID(e.ID) {
		t.Errorf("after enabling isolation, want label %q, got %q", id.EnvironmentStorageID(e.ID), got)
	}

	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, false, nil); err != nil {
		t.Fatalf("SetACL (disable isolation): %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("after disabling isolation, want no label, got %q", got)
	}
}

func TestDelete_ClearsLabelsFromMembers(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc, cl := newServiceWithClient(st, sampleApp("web"))

	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, nil)
	svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"})

	if err := svc.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("web should have core.LabelNetworkIsolation cleared after its environment is deleted, got %q", got)
	}
}

// w4/m342: the isolation boundary selects pods by their environment id, so a
// membership write stamps core.LabelEnvironment on the App at once, and every
// isolation change converges the workspace's policies before it returns.
func TestIsolationIsEnforcedThroughPoliciesAndEnvironmentLabel(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc, cl := newServiceWithClient(st, sampleApp("web"))
	var ensured []string
	svc.EnforceIsolation = func(_ context.Context, workspaceID string) error {
		ensured = append(ensured, workspaceID)
		return nil
	}
	// w4/648: a toggle converges the isolation policies alone, never the
	// whole namespace.
	svc.EnsureNamespaces = func(context.Context, string) error {
		t.Error("an isolation change must not converge the whole workspace namespace")
		return nil
	}

	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if got := getApp(t, cl, "web").Labels[core.LabelEnvironment]; got != id.EnvironmentStorageID(e.ID) {
		t.Errorf("a member's core.LabelEnvironment = %q, want %q", got, id.EnvironmentStorageID(e.ID))
	}
	if len(ensured) != 0 {
		t.Errorf("a membership change in an open environment converges no policy, got %v", ensured)
	}

	for _, on := range []bool{true, false} {
		ensured = nil
		if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, on, nil); err != nil {
			t.Fatalf("SetACL(%v): %v", on, err)
		}
		if !slices.Equal(ensured, []string{"tea-a"}) {
			t.Errorf("turning isolation %v must converge the workspace's policies once, got %v", on, ensured)
		}
		if got := getApp(t, cl, "web").Labels[core.LabelEnvironment]; got != id.EnvironmentStorageID(e.ID) {
			t.Errorf("a toggle must keep the environment label, got %q", got)
		}
		// The same request again may be the retry of one that only saved.
		ensured = nil
		if _, err := svc.Update(ctxAs("user-a"), e.ID, EnvironmentPatch{NetworkIsolationEnabled: &on}); err != nil {
			t.Fatalf("Update(%v): %v", on, err)
		}
		if !slices.Equal(ensured, []string{"tea-a"}) {
			t.Errorf("asking again for isolation %v must converge the workspace's policies once, got %v", on, ensured)
		}
		ensured = nil
		protected := ProtectedStatusProtected
		if _, err := svc.Update(ctxAs("user-a"), e.ID, EnvironmentPatch{ProtectedStatus: &protected}); err != nil {
			t.Fatalf("Update(protected): %v", err)
		}
		if len(ensured) != 0 {
			t.Errorf("a call that does not name isolation converges no policy, got %v", ensured)
		}
	}

	svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, nil)
	ensured = nil
	if err := svc.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !slices.Equal(ensured, []string{"tea-a"}) {
		t.Errorf("deleting an isolated environment must converge the workspace's policies, got %v", ensured)
	}
	if _, ok := getApp(t, cl, "web").Labels[core.LabelEnvironment]; ok {
		t.Error("a service whose environment is deleted must lose core.LabelEnvironment")
	}
}

func TestSetACL_RejectsBadProtectedStatus(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")

	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, "quarantined", false, nil); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("SetACL with a bad protectedStatus: got %v, want ErrBadRequest", err)
	}
}

func TestSetACL_RejectsBadCIDR(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")

	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, false, []core.IPAllowListEntry{{CIDRBlock: "not-a-cidr"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("SetACL with a bad CIDR: got %v, want ErrBadRequest", err)
	}
}

// developerChecker allows every relation EXCEPT can_manage — a workspace
// developer below admin. round-5 finding 12: protectedStatus and
// networkIsolationEnabled are admin-classified, as is everything a protected
// environment sets, so a developer must be refused there while still creating
// and renaming ordinary environments, and setting their ipAllowList (w6/m1175).
type developerChecker struct{}

func (developerChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanManage, nil
}

func TestACLMutationsRequireCanManage(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := &Service{Base: &core.Base{Authz: developerChecker{}}, Store: st}

	// A plain create (no ACL) is allowed for a developer (can_create).
	e, err := svc.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{ProjectID: "prj-1", Name: "staging"})
	if err != nil {
		t.Fatalf("plain create must be allowed for a developer: %v", err)
	}
	// Protecting it is admin-only.
	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusProtected, true, nil); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("SetACL as developer = %v, want ErrForbidden", err)
	}
	// A create that also protects it is admin-only (and leaves no environment).
	if _, err := svc.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{ProjectID: "prj-1", Name: "prod", ProtectedStatus: ProtectedStatusProtected}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("CreateWithACL(protected) as developer = %v, want ErrForbidden", err)
	}
	// Protecting it by Update is admin-only too; a rename-only patch stays allowed.
	protected := ProtectedStatusProtected
	if _, err := svc.Update(ctxAs("user-a"), e.ID, EnvironmentPatch{ProtectedStatus: &protected}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Update(ACL) as developer = %v, want ErrForbidden", err)
	}
	newName := "staging2"
	if _, err := svc.Update(ctxAs("user-a"), e.ID, EnvironmentPatch{Name: &newName}); err != nil {
		t.Errorf("rename-only Update as developer must be allowed, got %v", err)
	}
}

// codex round-9 #5, narrowed by w6/m1175 to Render's boundary: deleting a
// protected environment takes its members out of protection, so a developer's
// can_create is not enough and the refusal leaves the environment and its
// member controls untouched. An unprotected one is a developer's to delete,
// isolated or IP-restricted.
func TestDeletingAProtectedEnvironmentRequiresCanManage(t *testing.T) {
	cases := []struct {
		name    string
		acl     CreateEnvironmentRequest
		refused bool
	}{
		{
			name:    "protected status",
			acl:     CreateEnvironmentRequest{ProtectedStatus: ProtectedStatusProtected},
			refused: true,
		},
		{
			name:    "protected and isolated",
			acl:     CreateEnvironmentRequest{ProtectedStatus: ProtectedStatusProtected, NetworkIsolationEnabled: true},
			refused: true,
		},
		{
			name: "network isolation",
			acl:  CreateEnvironmentRequest{NetworkIsolationEnabled: true},
		},
		{
			name: "inbound ip allowlist",
			acl:  CreateEnvironmentRequest{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
			st.addSibling("prj-1")
			admin, cl := newServiceWithClient(st, sampleApp("web"))
			dev := &Service{Base: &core.Base{Authz: developerChecker{}}, Store: st}
			ctx := ctxAs("user-a")

			req := CreateEnvironmentRequest{ProjectID: "prj-1", Name: "prod"}
			req.ProtectedStatus = tc.acl.ProtectedStatus
			req.NetworkIsolationEnabled = tc.acl.NetworkIsolationEnabled
			req.IPAllowList = tc.acl.IPAllowList
			e, err := admin.CreateWithACL(ctx, req)
			if err != nil {
				t.Fatalf("admin CreateWithACL: %v", err)
			}
			if _, err := admin.SetServices(ctx, e.ID, []string{"web"}); err != nil {
				t.Fatalf("admin SetServices: %v", err)
			}

			if !tc.refused {
				if err := dev.Delete(ctx, e.ID); err != nil {
					t.Fatalf("developer Delete of an unprotected environment: %v", err)
				}
				if _, err := st.GetEnvironment(ctx, e.ID); !errors.Is(err, store.ErrNotFound) {
					t.Fatalf("GetEnvironment after the delete = %v, want ErrNotFound", err)
				}
				return
			}

			// A developer (can_create, not can_manage) is refused the delete…
			if err := dev.Delete(ctx, e.ID); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("developer Delete of a protected environment = %v, want ErrForbidden", err)
			}
			// …and the refusal changed nothing: the row survives…
			if _, err := st.GetEnvironment(ctx, e.ID); err != nil {
				t.Fatalf("refused delete must leave the environment row: %v", err)
			}
			// …and, when isolation is armed, the member's isolation label
			// (the environment id) survives with it.
			if tc.acl.NetworkIsolationEnabled {
				if got := getApp(t, cl, "web").Labels[core.LabelNetworkIsolation]; got != id.EnvironmentStorageID(e.ID) {
					t.Fatalf("refused delete must leave member labels intact: got %q, want %q", got, id.EnvironmentStorageID(e.ID))
				}
			}

			// An admin (can_manage) deletes the same environment cleanly.
			if err := admin.Delete(ctx, e.ID); err != nil {
				t.Fatalf("admin Delete of a protected environment: %v", err)
			}
		})
	}
}

// A bare environment (no ACL state) keeps the historical developer-level
// delete.
func TestDeletePlainEnvironmentStaysDeveloperLevel(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	dev := &Service{Base: &core.Base{Authz: developerChecker{}}, Store: st}

	e, err := dev.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("developer Create: %v", err)
	}
	if err := dev.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("developer Delete of a plain environment: %v", err)
	}
}

// codex security round 22 #3: every path that can dismantle a protected
// environment must inherit the same fresh can_manage boundary as Delete.
// Keeping these cases together pins the shared helper across service links,
// label-backed resource links, and the project-delete cascade seam, and that
// the same paths are a developer's on one that is isolated and unprotected
// (w6/m1175).
func TestProtectedMembershipTeardownRequiresCanManage(t *testing.T) {
	ctx := ctxAs("user-a")
	newFixture := func(t *testing.T, protectedStatus string) (*fakeStore, *Service, store.Environment) {
		t.Helper()
		st := newFakeStore()
		st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
		admin, _ := newServiceWithClient(st, sampleApp("web"))
		view, err := admin.CreateWithACL(ctx, CreateEnvironmentRequest{
			ProjectID:               "prj-1",
			Name:                    "prod",
			ProtectedStatus:         protectedStatus,
			NetworkIsolationEnabled: true,
		})
		if err != nil {
			t.Fatalf("admin CreateWithACL: %v", err)
		}
		e, err := st.GetEnvironment(ctx, view.ID)
		if err != nil {
			t.Fatalf("GetEnvironment: %v", err)
		}
		return st, admin, e
	}

	for _, status := range []string{ProtectedStatusProtected, ProtectedStatusUnprotected} {
		refused := status == ProtectedStatusProtected
		check := func(t *testing.T, what string, err error) {
			t.Helper()
			if errors.Is(err, core.ErrForbidden) != refused || (err != nil && !refused) {
				t.Fatalf("developer %s on an isolated, %s environment = %v, want refused %v", what, status, err, refused)
			}
		}

		t.Run("service links, "+status, func(t *testing.T) {
			st, admin, e := newFixture(t, status)
			if _, err := admin.SetServices(ctx, e.ID, []string{"web"}); err != nil {
				t.Fatalf("admin SetServices: %v", err)
			}
			dev, _ := newServiceWithClient(st, sampleApp("web"))
			dev.Authz = developerChecker{}
			_, err := dev.SetServices(ctx, e.ID, nil)
			check(t, "SetServices", err)
			members, err := st.ListEnvironmentServices(ctx, e.ID, e.ProjectID)
			if err != nil || (len(members) == 1) != refused {
				t.Fatalf("members after the service-link mutation = %v (%v), want web kept %v", members, err, refused)
			}
		})

		t.Run("database links, "+status, func(t *testing.T) {
			st, admin, e := newFixture(t, status)
			dbs := newDatabaseIndex()
			dbs.add(postgres.PostgresView{ID: "dpg-one", OwnerID: "tea-a", EnvironmentID: e.ID})
			admin.Databases = dbs
			dev := &Service{Base: &core.Base{Authz: developerChecker{}}, Store: st, Databases: dbs}
			_, err := dev.SetDatabases(ctx, e.ID, nil)
			check(t, "SetDatabases", err)
			if got := dbs.dbs["dpg-one"].EnvironmentID; (got == id.EnvironmentStorageID(e.ID)) != refused {
				t.Fatalf("environmentID after the database-link mutation = %q, want kept %v", got, refused)
			}
		})

		t.Run("project cascade, "+status, func(t *testing.T) {
			st, _, e := newFixture(t, status)
			dev, _ := newServiceWithClient(st, sampleApp("web"))
			dev.Authz = developerChecker{}
			check(t, "project cascade", (&ProjectMemberClearer{dev}).ClearMembersForProject(ctx, e.ProjectID))
			if _, err := st.GetEnvironment(ctx, e.ID); refused && err != nil {
				t.Fatalf("refused project cascade removed environment: %v", err)
			}
		})
	}
}

// --- ipAllowList propagation (t006) ---
//
// Reuses fakeDatabaseIndex/fakeKeyValueIndex (databases_test.go, w6/m20) —
// the same fakes SetDatabases/SetKeyValues are tested against — rather than a
// second, narrower pair of fakes: since w6/m20 gave Database/KeyValue real
// EnvironmentID membership, propagateEnvironmentLayer targets by EnvironmentID
// (not ProjectID, an earlier draft's assumption before m20 landed).

func TestSetACL_PropagatesIPAllowListToEnvironmentMembers(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")

	dbs := newDatabaseIndex()
	dbs.add(postgres.PostgresView{ID: "indb", OwnerID: "tea-a", EnvironmentID: e.ID})
	dbs.add(postgres.PostgresView{ID: "outdb", OwnerID: "tea-a", EnvironmentID: "env-other"})
	kvs := newKeyValueIndex()
	kvs.add(keyvalue.KeyValueView{ID: "inkv", OwnerID: "tea-a", EnvironmentID: e.ID})
	kvs.add(keyvalue.KeyValueView{ID: "outkv", OwnerID: "tea-a", EnvironmentID: "env-other"})
	svc.Databases, svc.KeyValues = dbs, kvs

	entries := []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/24", Description: "office"}}
	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, false, entries); err != nil {
		t.Fatalf("SetACL: %v", err)
	}
	// w4/m28: the fan-out projects the ENVIRONMENT layer (CIDRs only) —
	// the member's own IPAllowList is never touched (pre-m28 it was
	// full-replaced, clobbering service-level rules).
	if got := dbs.envLayers["indb"]; len(got) != 1 || got[0] != "10.0.0.0/24" {
		t.Errorf("indb (member of this environment) should get the projected environment layer, got %v", got)
	}
	if got := dbs.dbs["indb"].IPAllowList; got != nil {
		t.Errorf("indb's own IPAllowList must stay untouched (the pre-m28 clobber is retired), got %v", got)
	}
	if _, touched := dbs.envLayers["outdb"]; touched {
		t.Errorf("outdb (member of a different environment) must not be touched")
	}
	if got := kvs.envLayers["inkv"]; len(got) != 1 || got[0] != "10.0.0.0/24" {
		t.Errorf("inkv (member of this environment) should get the projected environment layer, got %v", got)
	}
	if _, touched := kvs.envLayers["outkv"]; touched {
		t.Errorf("outkv (member of a different environment) must not be touched")
	}
}

// w8/m136: SetACL mirrors networkIsolationEnabled onto the environment's own
// Database and KeyValue members only, in both directions.
func TestSetACL_MirrorsNetworkIsolationOntoDatastoreMembers(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "production")

	dbs := newDatabaseIndex()
	dbs.add(postgres.PostgresView{ID: "indb", OwnerID: "tea-a", EnvironmentID: e.ID})
	dbs.add(postgres.PostgresView{ID: "outdb", OwnerID: "tea-a", EnvironmentID: "env-other"})
	kvs := newKeyValueIndex()
	kvs.add(keyvalue.KeyValueView{ID: "inkv", OwnerID: "tea-a", EnvironmentID: e.ID})
	svc.Databases, svc.KeyValues = dbs, kvs

	for _, isolated := range []bool{true, false} {
		if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, isolated, nil); err != nil {
			t.Fatalf("SetACL(isolated=%v): %v", isolated, err)
		}
		if got, ok := dbs.isolation["indb"]; !ok || got != isolated {
			t.Errorf("isolated=%v: indb isolation = %v (set %v)", isolated, got, ok)
		}
		if got, ok := kvs.isolation["inkv"]; !ok || got != isolated {
			t.Errorf("isolated=%v: inkv isolation = %v (set %v)", isolated, got, ok)
		}
		if _, touched := dbs.isolation["outdb"]; touched {
			t.Errorf("isolated=%v: a member of another environment was touched", isolated)
		}
	}
}

// TestSetACL_EmptyListProjectsDenyAll pins w4/m28's empty-means-deny-all: an
// explicitly empty rule set reaches members as the unmatchable placeholder,
// never as a cleared (open) layer.
func TestSetACL_EmptyListProjectsDenyAll(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")

	dbs := newDatabaseIndex()
	dbs.add(postgres.PostgresView{ID: "indb", OwnerID: "tea-a", EnvironmentID: e.ID})
	svc.Databases = dbs

	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, false, []core.IPAllowListEntry{}); err != nil {
		t.Fatalf("SetACL: %v", err)
	}
	if got := dbs.envLayers["indb"]; len(got) != 1 || got[0] != core.DenyAllCIDR {
		t.Errorf("empty rule set should project the deny-all placeholder, got %v", got)
	}
}

// TestClearServiceEnvironmentLayer_ClearsLabelAndAllowList is w4/m32/t001's
// CR-level proof: projects.Service calls this when a departing service
// carried a stale environment_id, and the App CR — not just a DB row — must
// actually lose the projected fields.
func TestClearServiceEnvironmentLayer_ClearsLabelAndAllowList(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"), sampleApp("worker"))

	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, true, []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}); err != nil {
		t.Fatalf("SetACL: %v", err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if got := getApp(t, cl, "web"); got.Labels[core.LabelNetworkIsolation] != id.EnvironmentStorageID(e.ID) || len(got.Spec.EnvironmentIPAllowList) != 1 {
		t.Fatalf("precondition: web should carry the environment layer, got labels=%v spec=%v", got.Labels, got.Spec.EnvironmentIPAllowList)
	}

	delete(st.assign[id.EnvironmentStorageID(e.ID)], "web")
	if err := (&ProjectMemberClearer{svc}).ClearServiceEnvironmentLayer(ctxAs("user-a"), []string{"web"}); err != nil {
		t.Fatalf("ClearServiceEnvironmentLayer: %v", err)
	}
	got := getApp(t, cl, "web")
	if _, ok := got.Labels[core.LabelNetworkIsolation]; ok {
		t.Errorf("web's core.LabelNetworkIsolation should be cleared, got %v", got.Labels)
	}
	if got.Spec.EnvironmentIPAllowList != nil {
		t.Errorf("web's spec.EnvironmentIPAllowList should be cleared, got %v", got.Spec.EnvironmentIPAllowList)
	}
	if got := getApp(t, cl, "worker").Labels[core.LabelNetworkIsolation]; got != "" {
		t.Errorf("worker (never named) must not be touched")
	}
	// The environment row itself is untouched — this clears a departed
	// service's CR, not the environment.
	if _, err := svc.Get(ctxAs("user-a"), e.ID); err != nil {
		t.Errorf("environment row should still exist: %v", err)
	}
}

// TestClearMembersForProject_ClearsEveryChildEnvironmentsMembers is
// w4/m32/t002's CR-level proof: projects.Service.Delete calls this before
// the project row (and its cascaded environment rows) disappear, and every
// member CR kind — App and Database — must lose the projected layer.
func TestClearMembersForProject_ClearsEveryChildEnvironmentsMembers(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp("web"))
	dbs := newDatabaseIndex()
	dbs.add(postgres.PostgresView{ID: "indb", OwnerID: "tea-a", EnvironmentID: ""})
	svc.Databases = dbs
	kvs := newKeyValueIndex()
	kvs.add(keyvalue.KeyValueView{ID: "inkv", OwnerID: "tea-a", EnvironmentID: ""})
	svc.KeyValues = kvs

	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.SetACL(ctxAs("user-a"), e.ID, ProtectedStatusUnprotected, false, []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}); err != nil {
		t.Fatalf("SetACL: %v", err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	dbs.add(postgres.PostgresView{ID: "indb", OwnerID: "tea-a", EnvironmentID: e.ID})
	if err := dbs.SetEnvironmentIPAllowList(context.Background(), "indb", id.EnvironmentStorageID(e.ID), []string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("seed db layer: %v", err)
	}
	kvs.add(keyvalue.KeyValueView{ID: "inkv", OwnerID: "tea-a", EnvironmentID: e.ID})
	if err := kvs.SetEnvironmentIPAllowList(context.Background(), "inkv", id.EnvironmentStorageID(e.ID), []string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("seed kv layer: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.EnvironmentIPAllowList; len(got) != 1 {
		t.Fatalf("precondition: web should carry the environment layer, got %v", got)
	}

	if err := (&ProjectMemberClearer{svc}).ClearMembersForProject(ctxAs("user-a"), "prj-1"); err != nil {
		t.Fatalf("ClearMembersForProject: %v", err)
	}
	if got := getApp(t, cl, "web"); got.Spec.EnvironmentIPAllowList != nil {
		t.Errorf("web's spec.EnvironmentIPAllowList should be cleared, got %v", got.Spec.EnvironmentIPAllowList)
	} else if _, ok := got.Labels[core.LabelNetworkIsolation]; ok {
		t.Errorf("web's core.LabelNetworkIsolation should be cleared, got %v", got.Labels)
	}
	if got := dbs.envLayers["indb"]; got != nil {
		t.Errorf("indb's projected environment layer should be cleared, got %v", got)
	}
	if got := kvs.envLayers["inkv"]; got != nil {
		t.Errorf("inkv's projected environment layer should be cleared, got %v", got)
	}
	// The environment row itself is untouched — projects.Service.Delete calls
	// this BEFORE deleting the project row, which is what actually removes it.
	if _, err := svc.Get(ctxAs("user-a"), e.ID); err != nil {
		t.Errorf("environment row should still exist: %v", err)
	}
}

// TestClearMembersForProjectClearsEnvGroupMembership is a regression test for
// a real bug the w4/m32 /simplify pass found and fixed: the first-cut
// clearMembersForProject was written independently of Delete and, unlike
// Delete (TestDeleteEnvironmentClearsEnvGroupMembership, envgroups_test.go),
// never cleared env group membership — silently leaving a group pointing at
// an environment about to be cascade-deleted. Both now share
// clearEnvironmentMembers, so this must hold for the project-cascade path
// exactly as it already does for direct environment deletion.
func TestClearMembersForProjectClearsEnvGroupMembership(t *testing.T) {
	svc, idx, e := envGroupFixture(t)
	if err := (&ProjectMemberClearer{svc}).ClearMembersForProject(ctxAs("user-a"), e.ProjectID); err != nil {
		t.Fatalf("ClearMembersForProject: %v", err)
	}
	if idx.groups[1].EnvironmentID != "" {
		t.Fatalf("clearMembersForProject left dangling membership %q", idx.groups[1].EnvironmentID)
	}
}

// w8/m137: an environment's restricting inbound IP rules need the Scale plan on
// every write path; the seeded allow-all pair, the stored list re-sent and a
// plan upgrade never trip the gate.
func TestEnvironmentInboundIPRulesNeedScalePlan(t *testing.T) {
	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	for plan, ok := range map[string]bool{"hobby": false, "pro": false, "scale": true, "enterprise": true} {
		t.Run(plan, func(t *testing.T) {
			st := newFakeStore()
			st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
			svc, _ := newServiceWithClient(st)
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
			ctx := ctxAs("user-a")

			_, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "locked", IPAllowList: office})
			if ok != (err == nil) {
				t.Fatalf("create with rules: err = %v, want ok=%v", err, ok)
			}
			if !ok {
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), core.InboundIPRulesMessage) {
					t.Fatalf("create: %v", err)
				}
				if n := len(st.envs); n != 0 {
					t.Fatalf("a refused create left %d environments", n)
				}
			}

			e, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "open", ProtectedStatus: ProtectedStatusUnprotected})
			if err != nil {
				t.Fatalf("a plain environment must be creatable on any plan: %v", err)
			}
			_, setErr := svc.SetACL(ctx, e.ID, ProtectedStatusUnprotected, false, office)
			_, patchErr := svc.Update(ctx, e.ID, EnvironmentPatch{IPAllowList: &office})
			if ok != (setErr == nil) || ok != (patchErr == nil) {
				t.Fatalf("SetACL err = %v, Update err = %v, want ok=%v", setErr, patchErr, ok)
			}
			// Re-sending the default allow-all pair is not a restriction.
			defaults := core.DefaultEnvironmentAllowList()
			if _, err := svc.SetACL(ctx, e.ID, ProtectedStatusUnprotected, false, defaults); err != nil {
				t.Fatalf("allow-all must stay settable: %v", err)
			}
		})
	}
}

// w8/m138: Hobby is limited to two environments per project and cannot turn
// network isolation on; Pro has neither limit. An isolated environment that
// already exists keeps its flag when an ACL is re-sent.
func TestHobbyEnvironmentLimitsAndIsolation(t *testing.T) {
	for plan, hobby := range map[string]bool{"hobby": true, "pro": false} {
		t.Run(plan, func(t *testing.T) {
			st := newFakeStore()
			st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
			svc, _ := newServiceWithClient(st)
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
			ctx := ctxAs("user-a")

			var third error
			var first EnvironmentView
			for i, name := range []string{"production", "staging", "dev"} {
				v, err := svc.Create(ctx, "prj-1", name)
				if i == 0 {
					first = v
				}
				if i < 2 && err != nil {
					t.Fatalf("environment #%d: %v", i+1, err)
				}
				third = err
			}
			if hobby != (third != nil) || (hobby && third.Error() != "bad request: environments: a Hobby workspace is limited to 2 environments per project; upgrade the plan to add more") {
				t.Fatalf("third environment err = %v, hobby=%v", third, hobby)
			}
			if hobby {
				requirePlanCode(t, third, core.PlanLimitCode, "")
			}

			_, onErr := svc.SetACL(ctx, first.ID, ProtectedStatusUnprotected, true, core.DefaultEnvironmentAllowList())
			if hobby != (onErr != nil) || (hobby && (!errors.Is(onErr, core.ErrForbidden) || onErr.Error() != "networkIsolationEnabled: network-isolated environments require the Pro plan or higher; this workspace is on Hobby")) {
				t.Fatalf("isolation on err = %v, hobby=%v", onErr, hobby)
			}
			on := true
			_, patchErr := svc.Update(ctx, first.ID, EnvironmentPatch{NetworkIsolationEnabled: &on})
			if hobby != (patchErr != nil) {
				t.Fatalf("Update isolation err = %v, hobby=%v", patchErr, hobby)
			}
			_, createErr := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "iso", NetworkIsolationEnabled: true})
			if hobby && createErr == nil {
				t.Fatal("a Hobby create with isolation must be refused")
			}
			if hobby {
				for _, err := range []error{onErr, patchErr, createErr} {
					requirePlanCode(t, err, core.PlanFeatureRequiredCode, "networkIsolation")
				}
			}
			if !hobby {
				return
			}
			// A legacy isolated environment round-trips and can be turned off.
			for key, e := range st.envs {
				if e.Name == "production" {
					e.NetworkIsolationEnabled = true
					st.envs[key] = e
				}
			}
			if _, err := svc.SetACL(ctx, first.ID, ProtectedStatusUnprotected, true, core.DefaultEnvironmentAllowList()); err != nil {
				t.Fatalf("re-sending the existing isolation must pass: %v", err)
			}
			if _, err := svc.SetACL(ctx, first.ID, ProtectedStatusUnprotected, false, core.DefaultEnvironmentAllowList()); err != nil {
				t.Fatalf("turning isolation off must pass: %v", err)
			}
		})
	}
}

// w41/m3: below Pro, protecting an environment is refused on every service
// write path (create, PATCH, the full ACL) with the forbidden
// PLAN_FEATURE_REQUIRED refusal and nothing written; Pro protects. An
// environment protected before the gate re-sends its protection, renames and
// unprotects on Hobby.
func TestEnvironmentProtectionNeedsProPlan(t *testing.T) {
	for _, plan := range []string{"hobby", "pro", "scale"} {
		t.Run(plan, func(t *testing.T) {
			hobby := plan == "hobby"
			st := newFakeStore()
			st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
			svc, _ := newServiceWithClient(st)
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
			ctx := ctxAs("user-a")
			defaults := core.DefaultEnvironmentAllowList()
			refused := func(what string, err error) {
				t.Helper()
				if hobby != (err != nil) {
					t.Fatalf("%s: err = %v, want refused=%v", what, err, hobby)
				}
				if !hobby {
					return
				}
				if !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) ||
					err.Error() != "protectedStatus: protected environments require the Pro plan or higher; this workspace is on Hobby" {
					t.Fatalf("%s: want the forbidden Pro-plan refusal, got %v", what, err)
				}
				requirePlanCode(t, err, core.PlanFeatureRequiredCode, "environmentProtection")
			}

			_, createErr := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "production", ProtectedStatus: ProtectedStatusProtected})
			refused("create", createErr)
			if hobby && len(st.envs) != 0 {
				t.Fatalf("a refused create left %d environments", len(st.envs))
			}
			open, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "staging", ProtectedStatus: ProtectedStatusUnprotected})
			if err != nil {
				t.Fatalf("an unprotected create must pass on every plan: %v", err)
			}
			protect := ProtectedStatusProtected
			_, patchErr := svc.Update(ctx, open.ID, EnvironmentPatch{ProtectedStatus: &protect})
			refused("Update", patchErr)
			if hobby {
				_, setErr := svc.SetACL(ctx, open.ID, ProtectedStatusProtected, false, defaults)
				refused("SetACL", setErr)
				if got, _ := st.GetEnvironment(ctx, open.ID); got.ProtectedStatus == ProtectedStatusProtected {
					t.Fatal("a refused protection was written")
				}
			}
			// Leaving it unprotected, re-sent as a whole ACL, passes everywhere.
			if _, err := svc.SetACL(ctx, open.ID, ProtectedStatusUnprotected, false, defaults); err != nil {
				t.Fatalf("re-sending unprotected must pass: %v", err)
			}
			if !hobby {
				return
			}

			// An environment protected before the gate keeps working.
			key := id.EnvironmentStorageID(open.ID)
			legacy := st.envs[key]
			legacy.ProtectedStatus = ProtectedStatusProtected
			st.envs[key] = legacy
			if _, err := svc.Update(ctx, open.ID, EnvironmentPatch{ProtectedStatus: &protect}); err != nil {
				t.Fatalf("re-sending the existing protection must pass: %v", err)
			}
			if _, err := svc.SetACL(ctx, open.ID, ProtectedStatusProtected, false, defaults); err != nil {
				t.Fatalf("re-sending the whole ACL must pass: %v", err)
			}
			renamed := "stage"
			if _, err := svc.Update(ctx, open.ID, EnvironmentPatch{Name: &renamed}); err != nil {
				t.Fatalf("renaming a protected environment must pass: %v", err)
			}
			unprotect := ProtectedStatusUnprotected
			if _, err := svc.Update(ctx, open.ID, EnvironmentPatch{ProtectedStatus: &unprotect}); err != nil {
				t.Fatalf("unprotecting must pass: %v", err)
			}
			if got, _ := st.GetEnvironment(ctx, open.ID); got.ProtectedStatus != ProtectedStatusUnprotected {
				t.Fatalf("unprotect left %q", got.ProtectedStatus)
			}
		})
	}
}

// w4/394: a create that arms only protected status or isolation (no list)
// keeps the seeded allow-all rules; only an explicit empty list is deny-all.
func TestCreateWithACLWithoutListKeepsSeed(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	ctx := ctxAs("user-a")
	for _, req := range []CreateEnvironmentRequest{
		{ProjectID: "prj-1", Name: "prot", ProtectedStatus: ProtectedStatusProtected},
		{ProjectID: "prj-1", Name: "iso", NetworkIsolationEnabled: true},
	} {
		view, err := svc.CreateWithACL(ctx, req)
		if err != nil {
			t.Fatalf("create %+v: %v", req, err)
		}
		e, err := st.GetEnvironment(ctx, view.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(e.IPAllowList) != 2 {
			t.Errorf("%s ipAllowList = %+v, want the seeded allow-all pair", req.Name, e.IPAllowList)
		}
	}
	view, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{ProjectID: "prj-1", Name: "locked", IPAllowList: []core.IPAllowListEntry{}})
	if err != nil {
		t.Fatalf("explicit empty create: %v", err)
	}
	e, err := st.GetEnvironment(ctx, view.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.IPAllowList) != 0 {
		t.Errorf("explicit empty list stored %+v, want deny-all []", e.IPAllowList)
	}
}

// An environment name follows the label rule (w4/419).
func TestEnvironmentNamesFollowTheLabelRule(t *testing.T) {
	for name, code := range map[string]string{
		"env\ntwo":                "DISPLAY_NAME_CONTROL_CHARACTER",
		"bell\aenv":               "DISPLAY_NAME_CONTROL_CHARACTER",
		strings.Repeat("e", 5000): "DISPLAY_NAME_TOO_LONG",
	} {
		var coded *core.CodedError
		if _, err := validateEnvironmentName(name); !errors.As(err, &coded) || coded.Code != code {
			t.Errorf("validateEnvironmentName(%q) = %v, want %s", name, err, code)
		}
	}
	if got, err := validateEnvironmentName(" staging "); err != nil || got != "staging" {
		t.Fatalf("padded name = %q, %v; want trimmed", got, err)
	}
	if _, err := validateEnvironmentName(" \t "); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "must not be blank") {
		t.Fatalf("blank name = %v, want the blank refusal", err)
	}
}

// requirePlanCode asserts err is the coded workspace-plan refusal (w8/m138
// t013): code, params.plan and, for a feature gate, params.feature.
func requirePlanCode(t *testing.T, err error, code, feature string) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != code || coded.Params["plan"] != "hobby" {
		t.Fatalf("want %s with params.plan hobby, got %#v (%v)", code, coded, err)
	}
	if feature != "" && (coded.Params["feature"] != feature || coded.Params["requiredPlan"] != "pro") {
		t.Fatalf("want params.feature %s requiredPlan pro, got %v", feature, coded.Params)
	}
}

// w4/355: the seeded allow-all default restricts nothing, an explicitly emptied
// list is deny-all and does, and a narrowing list does.
func TestACLBearingIgnoresTheAllowAllDefaultAndCountsDenyAll(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  store.Environment
		want bool
	}{
		{"seeded default", store.Environment{IPAllowList: core.DefaultEnvironmentAllowList()}, false},
		{"render-style allow all", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}}}, false},
		{"explicit deny-all", store.Environment{IPAllowList: []core.IPAllowListEntry{}}, true},
		{"narrowing list", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}}, true},
		{"narrowing plus allow all", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}, {CIDRBlock: "0.0.0.0/0"}}}, false},
		{"v4 allow all with host bits", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.1/0"}}}, false},
		{"v4 host-bit allow all beside narrowing", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.1/0"}, {CIDRBlock: "10.0.0.0/8"}}}, false},
		{"host-bit narrow v4", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.1/8"}}}, true},
		{"v6 allow all alone", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "::/0"}}}, true},
		{"v6 allow all beside narrowing v4", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "::/0"}, {CIDRBlock: "10.0.0.0/8"}}}, true},
		{"narrowing v4 beside v6 allow all", store.Environment{IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}, {CIDRBlock: "::/0"}}}, true},
		{"protected", store.Environment{ProtectedStatus: ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()}, true},
		{"isolated", store.Environment{NetworkIsolationEnabled: true, IPAllowList: core.DefaultEnvironmentAllowList()}, true},
	} {
		if got := tc.env.ACLBearing(); got != tc.want {
			t.Errorf("%s: aclBearing = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// recordingServiceDeleter stands in for the apps service's delete verb.
type recordingServiceDeleter struct {
	deleted []string
	err     error
}

func (r *recordingServiceDeleter) Delete(_ context.Context, name string) error {
	if r.err != nil {
		return r.err
	}
	r.deleted = append(r.deleted, name)
	return nil
}

// w4/m264: Render's "Deleting an environment deletes all of its associated
// services". REST's DeleteIfEmpty stays the 409-on-occupied contract.
func TestDeleteEnvironmentDeletesItsServices(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	del := &recordingServiceDeleter{}
	svc.Services = del
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}

	if err := svc.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(del.deleted) != 1 || del.deleted[0] != "web" {
		t.Fatalf("deleted services = %v, want [web]", del.deleted)
	}
	if _, err := svc.Get(ctxAs("user-a"), e.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("environment still readable: %v", err)
	}
}

func TestDeleteEnvironmentKeepsTheRowWhenAServiceDeleteFails(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	boom := errors.New("injected service delete failure")
	svc.Services = &recordingServiceDeleter{err: boom}
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"})

	if err := svc.Delete(ctxAs("user-a"), e.ID); !errors.Is(err, boom) {
		t.Fatalf("Delete = %v, want the service delete failure", err)
	}
	if _, err := svc.Get(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("a failed teardown must leave the environment for retry: %v", err)
	}
}

func TestDeleteIfEmptyNeverDeletesServices(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	del := &recordingServiceDeleter{}
	svc.Services = del
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"})

	if err := svc.DeleteIfEmpty(ctxAs("user-a"), e.ID); err == nil {
		t.Fatal("DeleteIfEmpty of an occupied environment succeeded")
	}
	if len(del.deleted) != 0 {
		t.Fatalf("REST delete removed services: %v", del.deleted)
	}
}

// TestRenameProtectedEnvironmentNeedsAnAdmin (w6/m815): Render's team-members
// table grants Developers "Modify/delete environments" in non-protected
// environments only. Renaming a protected environment via Rename or Update
// requires a workspace Admin and answers PROTECTED_ENVIRONMENT_ADMIN_REQUIRED,
// leaving the name unchanged and recording a can_manage denial. Re-sending the
// current name stays can_create (w9/106), and unprotected environments stay
// renameable by Developers.
func TestRenameProtectedEnvironmentNeedsAnAdmin(t *testing.T) {
	isAdminOnly := func(err error, envID string) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode &&
			errors.Is(err, core.ErrForbidden) && coded.Params["environmentId"] == envID
	}

	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	admin := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
	ctx := ctxAs("user-a")

	prod, err := admin.CreateWithACL(ctx, CreateEnvironmentRequest{
		ProjectID:       "prj-1",
		Name:            "production",
		ProtectedStatus: ProtectedStatusProtected,
	})
	if err != nil {
		t.Fatal(err)
	}
	staging, err := admin.CreateWithACL(ctx, CreateEnvironmentRequest{
		ProjectID:               "prj-1",
		Name:                    "staging",
		ProtectedStatus:         ProtectedStatusUnprotected,
		NetworkIsolationEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	audit := &recordingSink{}
	dev := &Service{Base: &core.Base{Authz: developerChecker{}, Audit: audit}, Store: st}

	// Developer changing a protected environment's name is refused on both verbs.
	if _, err := dev.Rename(ctx, prod.ID, "prod-renamed"); !isAdminOnly(err, prod.ID) {
		t.Fatalf("Rename(protected) as developer = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED for %s", err, prod.ID)
	}
	newName := "prod-renamed"
	if _, err := dev.Update(ctx, prod.ID, EnvironmentPatch{Name: &newName}); !isAdminOnly(err, prod.ID) {
		t.Fatalf("Update(protected rename) as developer = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED for %s", err, prod.ID)
	}
	if got, _ := st.GetEnvironment(ctx, prod.ID); got.Name != "production" {
		t.Fatalf("refused rename changed name to %q", got.Name)
	}
	if len(audit.events) != 2 || audit.events[0].Outcome != core.AuditDenied || audit.events[0].Relation != core.RelCanManage ||
		audit.events[1].Outcome != core.AuditDenied || audit.events[1].Relation != core.RelCanManage {
		t.Fatalf("audit = %+v, want two can_manage denials", audit.events)
	}

	// Re-sending the current name of a protected environment stays open (w9/106).
	sameName := "production"
	if _, err := dev.Rename(ctx, prod.ID, sameName); err != nil {
		t.Fatalf("Rename(protected same name) as developer: %v", err)
	}
	if _, err := dev.Update(ctx, prod.ID, EnvironmentPatch{Name: &sameName}); err != nil {
		t.Fatalf("Update(protected same name) as developer: %v", err)
	}

	// Unprotected environment (even isolated) stays renameable by a Developer.
	stagingNew := "staging-2"
	if got, err := dev.Update(ctx, staging.ID, EnvironmentPatch{Name: &stagingNew}); err != nil || got.Name != stagingNew {
		t.Fatalf("Update(unprotected rename) as developer = (%+v, %v), want %q", got, err, stagingNew)
	}

	// Admin can rename the protected environment on both verbs.
	if got, err := admin.Rename(ctx, prod.ID, "prod-v2"); err != nil || got.Name != "prod-v2" {
		t.Fatalf("Rename(protected) as admin = (%+v, %v), want prod-v2", got, err)
	}
	prodV3 := "prod-v3"
	if got, err := admin.Update(ctx, prod.ID, EnvironmentPatch{Name: &prodV3}); err != nil || got.Name != prodV3 {
		t.Fatalf("Update(protected rename) as admin = (%+v, %v), want prod-v3", got, err)
	}
}
