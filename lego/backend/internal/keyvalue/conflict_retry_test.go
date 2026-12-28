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

package keyvalue

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// racingClient stands in for whatever writes a KeyValue between a verb's read
// and its write — the operator's status, another caller's setting change. The
// first write the verb sends runs race first (against the inner client), then
// either goes through or, while conflicts lasts, answers the 409 an
// optimistic-lock patch gets for a stale resourceVersion.
type racingClient struct {
	client.Client
	race      func(ctx context.Context, cl client.Client)
	conflicts int
	writes    int
}

func (c *racingClient) write(ctx context.Context, obj client.Object) error {
	c.writes++
	if c.race != nil {
		race := c.race
		c.race = nil
		race(ctx, c.Client)
	}
	if c.conflicts > 0 {
		c.conflicts--
		return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "keyvalues"}, obj.GetName(), errors.New("the object has been modified"))
	}
	return nil
}

func (c *racingClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	if err := c.write(ctx, obj); err != nil {
		return err
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func (c *racingClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	if err := c.write(ctx, obj); err != nil {
		return err
	}
	return c.Client.Update(ctx, obj, opts...)
}

// raceStore writes the stored KeyValue through change, bumping its
// resourceVersion as a concurrent writer does.
func raceStore(t *testing.T, name string, change func(kv *appv1alpha1.KeyValue)) func(ctx context.Context, cl client.Client) {
	return func(ctx context.Context, cl client.Client) {
		kv := getKeyValueCR(t, cl, name)
		change(kv)
		if err := cl.Update(ctx, kv); err != nil {
			t.Errorf("concurrent write: %v", err)
		}
	}
}

func conflictKeyValue(name string) *appv1alpha1.KeyValue {
	kv := availableKeyValue(name, "starter", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	kv.UID = types.UID("uid-" + name)
	kv.Labels[core.LabelProject] = "prj-1"
	kv.Labels[core.LabelEnvironment] = "env-1"
	return kv
}

// TestKeyValueLifecycleWritesLandBesideAConcurrentWrite pins w36/m981 t002 for
// the verbs that set one field: enabling internal auth, suspending and
// resuming send a merge patch of that field, so a write that lands between
// their read and their write (the operator's status, w34-routine/329's live
// repro; another caller's setting) neither fails them with a 409 that
// answered 500 "internal error" nor is overwritten by them.
func TestKeyValueLifecycleWritesLandBesideAConcurrentWrite(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		suspended bool
		verb      func(svc *Service, name string) (KeyValueView, error)
		landed    func(kv *appv1alpha1.KeyValue) bool
	}{
		{"EnableInternalAuth", false, func(svc *Service, name string) (KeyValueView, error) { return svc.EnableInternalAuth(ctx, name) },
			func(kv *appv1alpha1.KeyValue) bool { return kv.Spec.InternalAuth }},
		{"Suspend", false, func(svc *Service, name string) (KeyValueView, error) { return svc.Suspend(ctx, name) },
			func(kv *appv1alpha1.KeyValue) bool { return kv.Spec.Suspended }},
		{"Resume", true, func(svc *Service, name string) (KeyValueView, error) { return svc.Resume(ctx, name) },
			func(kv *appv1alpha1.KeyValue) bool { return !kv.Spec.Suspended }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kv := conflictKeyValue("red-lifecycle")
			kv.Spec.Suspended = tc.suspended
			svc, cl := newService(kv)
			svc.Client = &racingClient{Client: cl, race: raceStore(t, kv.Name, func(kv *appv1alpha1.KeyValue) {
				kv.Spec.MaxmemoryPolicy = "noeviction"
				kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
			})}
			view, err := tc.verb(svc, kv.Name)
			if err != nil {
				t.Fatalf("%s beside a concurrent write: %v", tc.name, err)
			}
			stored := getKeyValueCR(t, cl, kv.Name)
			if !tc.landed(stored) || stored.Spec.MaxmemoryPolicy != "noeviction" {
				t.Fatalf("stored spec = %+v, want %s landed and the concurrent noeviction kept", stored.Spec, tc.name)
			}
			if view.MaxmemoryPolicy != "noeviction" {
				t.Errorf("answer maxmemoryPolicy = %q, want the stored noeviction", view.MaxmemoryPolicy)
			}
		})
	}

	t.Run("REST internal-auth answers 202, not 500", func(t *testing.T) {
		kv := conflictKeyValue("red-rest-auth")
		svc, cl := newService(kv)
		svc.Client = &racingClient{Client: cl, race: raceStore(t, kv.Name, func(kv *appv1alpha1.KeyValue) {
			kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
		})}
		if rec := serveREST(svc, http.MethodPost, "/v1/key-value/"+kv.Name+"/internal-auth", ""); rec.Code != http.StatusAccepted {
			t.Fatalf("POST internal-auth beside an operator status write = %d %s, want 202", rec.Code, rec.Body)
		}
		if !getKeyValueCR(t, cl, kv.Name).Spec.InternalAuth {
			t.Fatal("internal auth did not land")
		}
	})
}

// TestKeyValueOptimisticWritesRetryAConflict pins w36/m981 t002 for the
// writes that patch under the resourceVersion they read (a setting change, the
// project and environment placement writes): one lost race is retried on a
// fresh read and lands; races that keep coming answer a named 409 conflict,
// never the raw Kubernetes error core.IsPublicError redacts to 500.
func TestKeyValueOptimisticWritesRetryAConflict(t *testing.T) {
	ctx := context.Background()
	policy, plan := "noeviction", "standard"
	cases := []struct {
		name   string
		write  func(svc *Service, name string) error
		landed func(kv *appv1alpha1.KeyValue) bool
	}{
		{"UpdateKeyValue policy", func(svc *Service, name string) error {
			_, err := svc.UpdateKeyValue(ctx, name, KeyValuePatch{MaxmemoryPolicy: &policy})
			return err
		}, func(kv *appv1alpha1.KeyValue) bool { return kv.Spec.MaxmemoryPolicy == policy }},
		{"UpdateKeyValue plan", func(svc *Service, name string) error {
			_, err := svc.UpdateKeyValue(ctx, name, KeyValuePatch{Plan: &plan})
			return err
		}, func(kv *appv1alpha1.KeyValue) bool { return kv.Spec.Plan == plan }},
		{"SetProjectID", func(svc *Service, name string) error { return svc.SetProjectID(ctx, name, "env-1", "prj-2") },
			func(kv *appv1alpha1.KeyValue) bool {
				return kv.Labels[core.LabelProject] == "prj-2" && kv.Labels[core.LabelEnvironment] == ""
			}},
		{"RepairProjectID", func(svc *Service, name string) error { return svc.RepairProjectID(ctx, name, "env-1", "prj-2") },
			func(kv *appv1alpha1.KeyValue) bool {
				return kv.Labels[core.LabelProject] == "prj-2" && kv.Labels[core.LabelEnvironment] == "env-1"
			}},
		{"SetEnvironmentID", func(svc *Service, name string) error { return svc.SetEnvironmentID(ctx, name, "env-1", "env-2") },
			func(kv *appv1alpha1.KeyValue) bool { return kv.Labels[core.LabelEnvironment] == "env-2" }},
		{"SetEnvironmentIPAllowList", func(svc *Service, name string) error {
			return svc.SetEnvironmentIPAllowList(ctx, name, "env-1", []string{"198.51.100.0/24"})
		}, func(kv *appv1alpha1.KeyValue) bool { return len(kv.Spec.EnvironmentIPAllowList) == 1 }},
		{"SetEnvironmentIsolation", func(svc *Service, name string) error { return svc.SetEnvironmentIsolation(ctx, name, "env-1", true) },
			func(kv *appv1alpha1.KeyValue) bool { return core.HasNetworkIsolation(kv.Labels) }},
	}
	for _, tc := range cases {
		t.Run(tc.name+" retries one lost race", func(t *testing.T) {
			kv := conflictKeyValue("red-retry")
			svc, cl := newService(kv)
			racing := &racingClient{Client: cl, conflicts: 1, race: raceStore(t, kv.Name, func(kv *appv1alpha1.KeyValue) {
				kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
			})}
			svc.Client = racing
			if err := tc.write(svc, kv.Name); err != nil {
				t.Fatalf("after one conflict: %v", err)
			}
			if racing.writes != 2 {
				t.Fatalf("writes = %d, want 2 (the lost one and its retry)", racing.writes)
			}
			if stored := getKeyValueCR(t, cl, kv.Name); !tc.landed(stored) || stored.Status.Phase != appv1alpha1.KVPhaseProvisioning {
				t.Fatalf("stored labels=%v spec=%+v phase=%s, want the write landed beside the concurrent one", stored.Labels, stored.Spec, stored.Status.Phase)
			}
		})
		t.Run(tc.name+" answers a named conflict when races keep coming", func(t *testing.T) {
			kv := conflictKeyValue("red-exhaust")
			svc, cl := newService(kv)
			racing := &racingClient{Client: cl, conflicts: 100}
			svc.Client = racing
			err := tc.write(svc, kv.Name)
			if !errors.Is(err, core.ErrConflict) || !core.IsPublicError(err) || apierrors.IsConflict(err) {
				t.Fatalf("err = %v, want a public core.ErrConflict, not the raw Kubernetes 409", err)
			}
			if racing.writes != core.LockedPatchAttempts {
				t.Fatalf("writes = %d, want %d", racing.writes, core.LockedPatchAttempts)
			}
		})
	}

	t.Run("a move during the retry is refused, not undone", func(t *testing.T) {
		kv := conflictKeyValue("red-moved")
		svc, cl := newService(kv)
		svc.Client = &racingClient{Client: cl, conflicts: 1, race: raceStore(t, kv.Name, func(kv *appv1alpha1.KeyValue) {
			kv.Labels[core.LabelEnvironment] = "env-other"
		})}
		var coded *core.CodedError
		if err := svc.SetEnvironmentID(ctx, kv.Name, "env-1", "env-2"); !errors.As(err, &coded) || coded.Code != "RESOURCE_PLACEMENT_CHANGED" {
			t.Fatalf("SetEnvironmentID after a concurrent move = %v, want RESOURCE_PLACEMENT_CHANGED", err)
		}
		if got := getKeyValueCR(t, cl, kv.Name).Labels[core.LabelEnvironment]; got != "env-other" {
			t.Fatalf("environment = %q, want the concurrent env-other kept", got)
		}
	})

	t.Run("a store replaced under the same id is not written", func(t *testing.T) {
		kv := conflictKeyValue("red-replaced")
		svc, cl := newService(kv)
		svc.Client = &racingClient{Client: cl, conflicts: 1, race: func(ctx context.Context, cl client.Client) {
			old := getKeyValueCR(t, cl, kv.Name)
			if err := cl.Delete(ctx, old); err != nil {
				t.Fatal(err)
			}
			replacement := conflictKeyValue(kv.Name)
			replacement.UID = "uid-replacement"
			if err := cl.Create(ctx, replacement); err != nil {
				t.Fatal(err)
			}
		}}
		if _, err := svc.UpdateKeyValue(ctx, kv.Name, KeyValuePatch{MaxmemoryPolicy: &policy}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("err = %v, want a conflict naming the replacement", err)
		}
		if got := getKeyValueCR(t, cl, kv.Name).Spec.MaxmemoryPolicy; got == policy {
			t.Fatal("the replacement store took the write meant for the one it replaced")
		}
	})
}

// TestKeyValueSettingConflictAnswersConflictOnEverySurface pins w36/m981's
// definition of done 2 on the three surfaces: a setting change that keeps
// losing its race answers 409 on REST, a conflict on MCP and a public conflict
// on GraphQL — never 500 "internal error".
func TestKeyValueSettingConflictAnswersConflictOnEverySurface(t *testing.T) {
	kv := conflictKeyValue("red-surfaces")
	kv.Labels[core.LabelTenant] = "tea-a"
	svc, cl := newService(kv)
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Client = &racingClient{Client: cl, conflicts: 1000}

	if rec := serveREST(svc, http.MethodPatch, "/v1/key-value/"+kv.Name, `{"maxmemoryPolicy":"noeviction"}`); rec.Code != http.StatusConflict {
		t.Fatalf("REST PATCH = %d %s, want 409", rec.Code, rec.Body)
	}

	res, err := kvTestServer(t, svc)("update_key_value", map[string]any{"keyValueId": kv.Name, "maxmemoryPolicy": "noeviction"})
	if err != nil || !res.IsError {
		t.Fatalf("MCP update_key_value: err=%v res=%+v, want a tool error", err, res)
	}
	if text := rendertest.MCPText(t, res); strings.Contains(text, "internal error") || !strings.Contains(text, "concurrent updates") {
		t.Fatalf("MCP answer = %q, want the named conflict", text)
	}

	gql, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	out := graphql.Do(graphql.Params{Schema: gql, Context: ctxAs("user-a"),
		RequestString: `mutation { setKeyValueMaxmemoryPolicy(id: "red-surfaces", maxmemoryPolicy: "noeviction") { id } }`})
	if len(out.Errors) != 1 {
		t.Fatalf("GraphQL errors = %+v, want one", out.Errors)
	}
	orig := out.Errors[0].OriginalError()
	if ge, ok := orig.(*gqlerrors.Error); ok {
		orig = ge.OriginalError
	}
	if !errors.Is(orig, core.ErrConflict) || !core.IsPublicError(orig) {
		t.Fatalf("GraphQL error = %v (%q), want a public conflict", orig, out.Errors[0].Message)
	}
}
