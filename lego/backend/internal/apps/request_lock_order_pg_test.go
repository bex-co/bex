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

package apps

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// lockTrail records which request-path locks a call held as it took each.
type lockTrail struct {
	held, taken []string
}

func (l *lockTrail) take(name string, fn func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		l.held = append(l.held, name)
		l.taken = append(l.taken, strings.Join(l.held, " > "))
		defer func() { l.held = l.held[:len(l.held)-1] }()
		return fn(ctx)
	}
}

type trailWorkspace struct {
	fakeWorkspace
	st    *store.PGStore
	trail *lockTrail
}

func (w trailWorkspace) WithTenantAdvisoryLock(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	return w.st.WithTenantAdvisoryLock(ctx, tenantID, w.trail.take("workspace", fn))
}

type trailStore struct {
	*store.PGStore
	trail *lockTrail
}

func (s trailStore) WithServingDomainLock(ctx context.Context, appID string, fn func(context.Context) error) error {
	return s.PGStore.WithServingDomainLock(ctx, appID, s.trail.take("serving domain", fn))
}

func (s trailStore) WithEnvGroupContentReadLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return s.PGStore.WithEnvGroupContentReadLock(ctx, id, s.trail.take("environment group", fn))
}

// w36/058: the two requests that hold one lock while they take another do it in
// the order the store checks, with the context each lock gives.
func TestPGRequestsTakeNestedLocksInOrder(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "lock-order-owner", Method: "session"})
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ws, err := st.CreateWorkspace(ctx, "lock-order-"+id.New(id.Owner), store.PlanPro, "lock-order-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	trail := &lockTrail{}
	traced := trailStore{st, trail}
	cl := fake.NewClientBuilder().WithScheme(fakeClient().Scheme()).WithStatusSubresource(&appv1alpha1.App{}).Build()
	base := &core.Base{Client: cl, Namespace: "default", Workspace: trailWorkspace{fakeWorkspace{"lock-order-owner": ws.ID}, st, trail}}
	svc := &Service{Base: base, Store: traced, EnvGroups: &envgroups.Service{Base: base, Store: initialGroupKV{newMemKV()}, Groups: traced}}

	service := "envVarGroups:\n  - name: shared\n    envVars: [{key: MESSAGE, value: group-value}]\n" +
		"services:\n  - name: web\n    type: web\n    runtime: image\n    image: {url: docker.io/library/nginx:1}\n    plan: starter\n"
	deployed, err := svc.DeployStack(ctx, DeployRequest{Manifest: service})
	if err != nil {
		t.Fatal(err)
	}
	expect := func(call string, want ...string) {
		t.Helper()
		for _, nesting := range want {
			if !slices.Contains(trail.taken, nesting) {
				t.Errorf("%s took %q, want %q among them", call, trail.taken, nesting)
			}
		}
		trail.taken = nil
	}
	trail.taken = nil

	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: service +
		"    domains: [lock-order.example.com]\n    scaling: {minInstances: 1, maxInstances: 3, targetCPUPercent: 60}\n    envVars: [{fromGroup: shared}]\n"}); err != nil {
		t.Fatal(err)
	}
	expect("a Blueprint sync", "workspace > serving domain > environment group")

	// SetAutoscaling, one of the patch's rows, finds the workspace's lock taken.
	policy, cpu := "disabled", int32(70)
	if _, err := svc.ApplyServicePatch(ctx, deployed.Services[0].ID, ServicePatch{
		RenderSubdomainPolicy: &policy,
		Autoscaling:           &SetAutoscalingRequest{MinInstances: 1, MaxInstances: 4, TargetCPUPercent: &cpu},
	}); err != nil {
		t.Fatal(err)
	}
	expect("a service's update", "workspace > serving domain")

	a := &appv1alpha1.App{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ws.ID, Name: core.CRName(ws.ID, "web")}, a); err != nil {
		t.Fatal(err)
	}
	if a.Spec.Autoscaling == nil || a.Spec.Autoscaling.MaxReplicas != 4 || len(a.Spec.EnvFromSecrets) == 0 {
		t.Errorf("autoscaling %+v and group references %v, want what the two calls saved", a.Spec.Autoscaling, a.Spec.EnvFromSecrets)
	}
}
