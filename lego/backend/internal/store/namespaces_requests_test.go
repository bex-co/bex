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
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// w22/m1129: a namespace pass reads each managed kind once and writes only
// what is missing or differs. It used to create every object and read it back
// on AlreadyExists, which made both bex-api replicas' passes about 170 of the
// production API servers' 236 requests a second.

// passLists are the reads a pass makes, whatever the number of workspaces.
var passLists = []string{
	"list NamespaceList", "list ResourceQuotaList", "list LimitRangeList",
	"list NetworkPolicyList", "list RoleBindingList",
}

// requestHarness records every request the reconciler sends, in order:
// "<verb> <Kind> <namespace>/<name>", or "list <Kind>List" (with " in
// <namespace>" when narrowed), plus ": <reason>" when the request failed.
type requestHarness struct {
	r        *NamespaceReconciler
	st       *environmentsStore
	cl       client.Client
	requests []string
}

func newRequestHarness(t *testing.T) *requestHarness {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	h := &requestHarness{st: &environmentsStore{memStore: newMemStore()}}
	record := func(verb string, obj runtime.Object, where string, err error) {
		entry := verb + " " + reflect.TypeOf(obj).Elem().Name() + where
		if err != nil {
			entry += ": " + string(apierrors.ReasonForError(err))
		}
		h.requests = append(h.requests, entry)
	}
	at := func(obj client.Object) string { return " " + obj.GetNamespace() + "/" + obj.GetName() }
	h.cl = fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			err := c.Get(ctx, key, obj, opts...)
			record("get", obj, " "+key.Namespace+"/"+key.Name, err)
			return err
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			err := c.List(ctx, list, opts...)
			where := ""
			if ns := (&client.ListOptions{}).ApplyOptions(opts).Namespace; ns != "" {
				where = " in " + ns
			}
			record("list", list, where, err)
			return err
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			err := c.Create(ctx, obj, opts...)
			record("create", obj, at(obj), err)
			return err
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			err := c.Update(ctx, obj, opts...)
			record("update", obj, at(obj), err)
			return err
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			err := c.Patch(ctx, obj, patch, opts...)
			record("patch", obj, at(obj), err)
			return err
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			err := c.Delete(ctx, obj, opts...)
			record("delete", obj, at(obj), err)
			return err
		},
	}).Build()
	h.r = NewNamespaceReconciler(h.cl, h.st)
	return h
}

// tenant adds a workspace to the reconciler's database.
func (h *requestHarness) tenant(t *testing.T, name, plan string) Tenant {
	t.Helper()
	tn, err := h.st.CreateTenant(context.Background(), name, plan)
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

// converged provisions three workspaces, one with an isolated environment so
// its boundary policy is part of the converged state, and forgets the
// requests that took.
func (h *requestHarness) converged(t *testing.T) []Tenant {
	t.Helper()
	tenants := []Tenant{h.tenant(t, "acme", "pro"), h.tenant(t, "globex", "free"), h.tenant(t, "initech", "pro")}
	h.st.environments = append(h.st.environments, Environment{ID: "evm-a", TenantID: tenants[0].ID, NetworkIsolationEnabled: true})
	h.pass(t)
	h.requests = nil
	return tenants
}

func (h *requestHarness) pass(t *testing.T) {
	t.Helper()
	if err := h.r.ReconcileOnce(context.Background()); err != nil {
		t.Fatalf("pass: %v", err)
	}
}

func (h *requestHarness) wantRequests(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(h.requests, want) {
		t.Errorf("requests:\n  got  %s\n  want %s", strings.Join(h.requests, "\n       "), strings.Join(want, "\n       "))
	}
}

// managed labels an object the way the reconciler's own objects are.
func managed(obj client.Object) client.Object {
	obj.SetLabels(map[string]string{LabelManagedBy: ManagedByValue})
	return obj
}

func TestAConvergedPassListsEachKindOnceAndWritesNothing(t *testing.T) {
	h := newRequestHarness(t)
	h.converged(t)
	h.pass(t)
	h.wantRequests(t, passLists...)
}

func TestAPassCreatesOnlyTheMissingObject(t *testing.T) {
	h := newRequestHarness(t)
	tenants := h.converged(t)
	ns := SandboxNamespace(tenants[1].ID)
	if err := h.cl.Delete(context.Background(), defaultDenyNetworkPolicy(ns)); err != nil {
		t.Fatal(err)
	}
	h.requests = nil
	h.pass(t)
	h.wantRequests(t, append(slices.Clone(passLists), "create NetworkPolicy "+ns+"/default-deny")...)
}

func TestAPassUpdatesOnlyTheDriftedObject(t *testing.T) {
	ctx := context.Background()
	h := newRequestHarness(t)
	tenants := h.converged(t)
	ns := WorkspaceNamespace(tenants[2].ID)
	var quota corev1.ResourceQuota
	if err := h.cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "tenant-quota"}, &quota); err != nil {
		t.Fatal(err)
	}
	quota.Spec.Hard[AppsQuotaCountKey] = resource.MustParse("1")
	if err := h.cl.Update(ctx, &quota); err != nil {
		t.Fatal(err)
	}
	h.requests = nil
	h.pass(t)
	h.wantRequests(t, append(slices.Clone(passLists), "update ResourceQuota "+ns+"/tenant-quota")...)
	if err := h.cl.Get(ctx, client.ObjectKeyFromObject(&quota), &quota); err != nil {
		t.Fatal(err)
	}
	if got := quota.Spec.Hard[AppsQuotaCountKey]; got.Cmp(resource.MustParse("1")) == 0 {
		t.Error("the drifted quota was not converged")
	}
}

// An object without the managed label is not in the pass's read, so it is
// still created first, and the read that follows refuses it: the pass never
// clobbers an object bex does not manage.
func TestAnUnlabeledObjectIsCreatedReadAndRefused(t *testing.T) {
	ctx := context.Background()
	h := newRequestHarness(t)
	tenants := h.converged(t)
	ns := SandboxNamespace(tenants[0].ID)
	if err := h.cl.Delete(ctx, limitRangeFor(ns, RegimeSandbox)); err != nil {
		t.Fatal(err)
	}
	hand := &corev1.LimitRange{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "tenant-limits"}}
	if err := h.cl.Create(ctx, hand); err != nil {
		t.Fatal(err)
	}
	h.requests = nil
	err := h.r.ReconcileOnce(ctx)
	if err == nil || !strings.Contains(err.Error(), "is not bex-managed") {
		t.Fatalf("want the unmanaged LimitRange refused, got %v", err)
	}
	h.wantRequests(t, append(slices.Clone(passLists),
		"create LimitRange "+ns+"/tenant-limits: AlreadyExists",
		"get LimitRange "+ns+"/tenant-limits")...)
	if err := h.cl.Get(ctx, client.ObjectKeyFromObject(hand), hand); err != nil {
		t.Fatal(err)
	}
	if isManaged(hand) || len(hand.Spec.Limits) != 0 {
		t.Errorf("the hand-made LimitRange was overwritten: %+v", hand)
	}
}

// A namespace another control plane provisioned is not written, even when
// this control plane's database names its workspace (w6/m39).
func TestAPassDoesNotWriteAnotherControlPlanesNamespace(t *testing.T) {
	ctx := context.Background()
	h := newRequestHarness(t)
	five, fiveStore := reconcilerOn(h.cl, "dev-5")
	shared, _ := fiveStore.CreateTenant(ctx, "shared", "free")
	if err := five.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	h.r.Identity = "dev-6"
	h.st.mu.Lock()
	h.st.tenants[shared.ID] = shared
	h.st.mu.Unlock()
	h.requests = nil
	err := h.r.ReconcileOnce(ctx)
	if err == nil || !strings.Contains(err.Error(), `belongs to control plane "dev-5"`) {
		t.Fatalf("want dev-5's namespaces refused, got %v", err)
	}
	h.wantRequests(t, passLists...)
}

// The prunes read the pass's cluster-wide snapshot, but delete only in the
// namespaces the pass converged as this control plane's. A bex-managed object
// in another control plane's namespace survives, whether or not this control
// plane's database names its workspace.
func TestAPassPrunesOnlyInItsOwnNamespaces(t *testing.T) {
	ctx := context.Background()
	h := newRequestHarness(t)
	ours := h.tenant(t, "ours", "free")
	five, fiveStore := reconcilerOn(h.cl, "dev-5")
	theirs, _ := fiveStore.CreateTenant(ctx, "theirs", "free")
	shared, _ := fiveStore.CreateTenant(ctx, "shared", "free")
	if err := five.ReconcileOnce(ctx); err != nil {
		t.Fatal(err)
	}
	h.pass(t)
	h.st.mu.Lock()
	h.st.tenants[shared.ID] = shared
	h.st.mu.Unlock()

	obsolete := func(ns string) []client.Object {
		return []client.Object{
			managed(&networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "allow-legacy"}}),
			managed(&rbacv1.RoleBinding{
				ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "bex-legacy"},
				RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "bex-legacy"},
			}),
		}
	}
	for _, tn := range []Tenant{ours, theirs, shared} {
		for _, obj := range obsolete(WorkspaceNamespace(tn.ID)) {
			if err := h.cl.Create(ctx, obj); err != nil {
				t.Fatal(err)
			}
		}
	}
	h.requests = nil
	if err := h.r.ReconcileOnce(ctx); err == nil {
		t.Fatal("want the shared workspace's dev-5 namespaces refused")
	}
	ns := WorkspaceNamespace(ours.ID)
	h.wantRequests(t, append(slices.Clone(passLists),
		"delete NetworkPolicy "+ns+"/allow-legacy",
		"delete RoleBinding "+ns+"/bex-legacy")...)
	for _, tn := range []Tenant{theirs, shared} {
		for _, obj := range obsolete(WorkspaceNamespace(tn.ID)) {
			if err := h.cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
				t.Errorf("%T %s in dev-5's namespace: %v", obj, client.ObjectKeyFromObject(obj), err)
			}
		}
	}
}

// The synchronous converges read the workspace's own namespaces first and
// then write only what differs; a missing namespace costs no list.
func TestEnsureWorkspaceReadsItsNamespacesBeforeWriting(t *testing.T) {
	h := newRequestHarness(t)
	tn := h.tenant(t, "fresh", "free")
	hosting, sandbox := WorkspaceNamespace(tn.ID), SandboxNamespace(tn.ID)
	if err := h.r.EnsureWorkspace(context.Background(), tn.ID); err != nil {
		t.Fatal(err)
	}
	if want := "get Namespace /" + hosting + ": NotFound"; h.requests[0] != want {
		t.Errorf("a new workspace's converge must start with %q, got %q", want, h.requests[0])
	}
	for _, req := range h.requests[1:] {
		if req != "get Namespace /"+sandbox+": NotFound" && (!strings.HasPrefix(req, "create ") || strings.Contains(req, ": ")) {
			t.Errorf("a new workspace's converge sent %q; want one read per namespace, then only creates that succeed", req)
		}
	}

	h.requests = nil
	if err := h.r.EnsureWorkspace(context.Background(), tn.ID); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, ns := range []string{hosting, sandbox} {
		want = append(want, "get Namespace /"+ns)
		for _, list := range passLists[1:] {
			want = append(want, list+" in "+ns)
		}
	}
	h.wantRequests(t, want...)
}

func TestAnIsolationToggleReadsItsPoliciesBeforeWriting(t *testing.T) {
	h := newRequestHarness(t)
	tn := h.tenant(t, "acme", "pro")
	if err := h.r.EnsureWorkspace(context.Background(), tn.ID); err != nil {
		t.Fatal(err)
	}
	ns := WorkspaceNamespace(tn.ID)
	h.st.environments = append(h.st.environments, Environment{ID: "evm-a", TenantID: tn.ID, NetworkIsolationEnabled: true})
	h.requests = nil
	if err := h.r.EnsureEnvironmentIsolation(context.Background(), tn.ID); err != nil {
		t.Fatal(err)
	}
	h.wantRequests(t,
		"get Namespace /"+ns,
		"list NetworkPolicyList in "+ns,
		"create NetworkPolicy "+ns+"/allow-postgres-replication-evm-a",
		"update NetworkPolicy "+ns+"/allow-postgres-replication",
		"create NetworkPolicy "+ns+"/isolate-evm-a",
		"update NetworkPolicy "+ns+"/allow-same-namespace")
}

// An update carries the resource version the pass read, so a pass never
// overwrites what another writer (the other replica, an isolation toggle)
// wrote after that read: the update conflicts and the next pass reads again.
func TestAPassNeverOverwritesAWriteMadeAfterItsRead(t *testing.T) {
	ctx := context.Background()
	h := newRequestHarness(t)
	tenants := h.converged(t)
	ns := WorkspaceNamespace(tenants[0].ID)
	key := client.ObjectKey{Namespace: ns, Name: "allow-same-namespace"}
	var np networkingv1.NetworkPolicy
	if err := h.cl.Get(ctx, key, &np); err != nil {
		t.Fatal(err)
	}
	np.Spec.PodSelector = metav1.LabelSelector{}
	if err := h.cl.Update(ctx, &np); err != nil {
		t.Fatal(err)
	}
	// The other writer's version, written between this pass's read and its
	// update.
	theirs := np.DeepCopy()
	theirs.Spec.PolicyTypes = []networkingv1.PolicyType{networkingv1.PolicyTypeIngress}
	h.r.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, list, opts...); err != nil {
				return err
			}
			if _, ok := list.(*networkingv1.NetworkPolicyList); ok && theirs.ResourceVersion == np.ResourceVersion {
				return c.Update(ctx, theirs)
			}
			return nil
		},
	})
	err := h.r.ReconcileOnce(ctx)
	if !apierrors.IsConflict(err) {
		t.Fatalf("want the stale update to conflict, got %v", err)
	}
	if err := h.cl.Get(ctx, key, &np); err != nil {
		t.Fatal(err)
	}
	if !equality.Semantic.DeepEqual(np.Spec, theirs.Spec) {
		t.Errorf("the pass overwrote a newer write: spec %+v", np.Spec)
	}
	h.r.Client = h.cl
	h.pass(t)
	if err := h.cl.Get(ctx, key, &np); err != nil {
		t.Fatal(err)
	}
	if want := sameNamespaceNetworkPolicy(ns, []string{"evm-a"}); !equality.Semantic.DeepEqual(np.Spec, want.Spec) {
		t.Errorf("the next pass did not converge the policy: %+v", np.Spec)
	}
}
