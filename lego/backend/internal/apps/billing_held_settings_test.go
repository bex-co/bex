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
	"errors"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m1211 (w34-routine/357): a dashboard Settings save that would deploy
// (GraphQL, save-and-deploy) has no field to say the change waits, so in a
// workspace under billing enforcement it is refused with BILLING_ENFORCED and
// saves nothing. Render's Update Service (REST and MCP), which saves only,
// still saves; so does a write that deploys nothing, and one on a suspended
// service, which deploys nothing either.
func TestARollingSettingsSaveUnderBillingEnforcementIsRefused(t *testing.T) {
	ctx := context.Background()
	enforced := func(t *testing.T, edit func(*appv1alpha1.App)) (*Service, *recordingStore, client.Client, *enforcingBillingGate) {
		t.Helper()
		app := managedRepoApp("web")
		app.Labels[core.LabelTenant] = "tea-late"
		if edit != nil {
			edit(app)
		}
		st := &recordingStore{}
		svc, cl := newService(st, app)
		gate := &enforcingBillingGate{enforced: "tea-late"}
		svc.Billing = gate
		return svc, st, cl, gate
	}
	live := func(t *testing.T, cl client.Client) *appv1alpha1.App {
		t.Helper()
		var a appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
			t.Fatal(err)
		}
		return &a
	}

	svc, st, cl, _ := enforced(t, nil)
	if _, err := svc.SetHealthCheckPath(ctx, "web", "/healthz"); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("a rolling Settings save under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if a := live(t, cl); a.Spec.HealthCheckPath != "" || len(st.deployCalls) != 0 {
		t.Fatalf("a refused save left healthCheckPath %q and %d deploy rows", a.Spec.HealthCheckPath, len(st.deployCalls))
	}
	if _, err := svc.SetHealthCheckPath(ctx, "web", "relative"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("an invalid path under enforcement = %v, want 400 before the gate", err)
	}

	path := "/ready"
	if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{HealthCheckPath: &path}); err != nil {
		t.Fatalf("Update Service under enforcement = %v, want it saved for the next deploy", err)
	}
	if a := live(t, cl); a.Spec.HealthCheckPath != path || a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" || len(st.deployCalls) != 0 {
		t.Fatalf("Update Service saved %q (annotations %v, %d rows), want it pending and no row", a.Spec.HealthCheckPath, a.Annotations, len(st.deployCalls))
	}

	svc, st, cl, gate := enforced(t, func(a *appv1alpha1.App) { a.Spec.Suspended = true })
	if _, err := svc.SetHealthCheckPath(ctx, "web", "/healthz"); err != nil || len(gate.calls) != 0 {
		t.Fatalf("a suspended service's save under enforcement = %v (gate asked %v), want it held without the gate", err, gate.calls)
	}
	if a := live(t, cl); a.Spec.HealthCheckPath != "/healthz" || len(st.deployCalls) != 0 {
		t.Fatalf("the suspended save = %q with %d rows", a.Spec.HealthCheckPath, len(st.deployCalls))
	}
}
