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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type countingWriteClient struct {
	client.Client
	patches int
	updates int
}

func (c *countingWriteClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	c.patches++
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func (c *countingWriteClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	c.updates++
	return c.Client.Update(ctx, obj, opts...)
}

func availableKeyValue(name, plan string, updatedAt time.Time) *appv1alpha1.KeyValue {
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:       name,
			Namespace:  "default",
			Generation: 3,
			Labels:     map[string]string{core.LabelTenant: "tea-noop"},
		},
		Spec: appv1alpha1.KeyValueSpec{
			Name:            "cache",
			Plan:            plan,
			MaxmemoryPolicy: "allkeys-lru",
			PersistenceMode: "journal-snapshot",
			Public:          true,
			IPAllowList: []appv1alpha1.IPAllowEntry{
				{CIDR: "203.0.113.7/32", Description: "office"},
			},
		},
		Status: appv1alpha1.KeyValueStatus{
			Phase:       appv1alpha1.KVPhaseReady,
			TLSListener: true,
			Conditions: []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionTrue,
				Reason:             appv1alpha1.ReasonProvisioned,
				ObservedGeneration: 3,
			}},
		},
	}
	resourcemeta.Touch(kv, updatedAt)
	return kv
}

// TestUpdateKeyValueNoOpShortCircuitAcrossSurfaces verifies w34-routine/102:
// empty {} and identical-value updates preserve updatedAt, perform zero k8s
// Patch/Update calls, and emit zero audit events across REST (/v1/key-value,
// /v1/redis, PUT ip-allow-list), MCP (update_key_value), and GraphQL, while
// authz/protection/validation errors and genuine changes continue to work.
func TestUpdateKeyValueNoOpShortCircuitAcrossSurfaces(t *testing.T) {
	initialTime := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	laterTime := initialTime.Add(5 * time.Minute)
	wantUpdatedAt := initialTime.Format(time.RFC3339Nano)

	t.Run("empty and identical patches across REST, MCP, and GraphQL", func(t *testing.T) {
		kv := availableKeyValue("red-noop", "starter", initialTime)
		svc, baseCl := newService(kv)
		counted := &countingWriteClient{Client: baseCl}
		svc.Client = counted
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		mux := http.NewServeMux()
		svc.RegisterREST(mux)

		// 1. REST empty {} and identical-value PATCH on both /v1/key-value and /v1/redis.
		restBodies := []string{
			`{}`,
			`{"dryRun":true}`,
			`{"name":"cache"}`,
			`{"plan":"starter"}`,
			`{"plan":"256mb"}`,
			`{"maxmemoryPolicy":"allkeys_lru"}`,
			`{"maxmemoryPolicy":"allkeys-lru"}`,
			`{"persistenceMode":"journal_snapshot"}`,
			`{"persistenceMode":"journal-snapshot"}`,
			`{"public":true}`,
			`{"ipAllowList":[{"cidrBlock":"203.0.113.7/32","description":"office"}]}`,
			`{"name":"cache","plan":"starter","maxmemoryPolicy":"allkeys_lru","persistenceMode":"journal_snapshot","public":true,"ipAllowList":[{"cidrBlock":"203.0.113.7/32","description":"office"}]}`,
		}
		for _, base := range []string{"/v1/key-value/red-noop", "/v1/redis/red-noop"} {
			for _, body := range restBodies {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, base, strings.NewReader(body)))
				if rec.Code != http.StatusOK {
					t.Fatalf("PATCH %s %s: %d %s", base, body, rec.Code, rec.Body)
				}
				var got renderKeyValue
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("decode %s %s: %v", base, body, err)
				}
				if got.UpdatedAt != wantUpdatedAt || got.Status != core.DatastoreAvailable {
					t.Fatalf("PATCH %s %s: updatedAt=%q status=%q, want %q %q", base, body, got.UpdatedAt, got.Status, wantUpdatedAt, core.DatastoreAvailable)
				}
			}
		}

		// 2. MCP update_key_value empty {} and identical-value patches (live and dryRun).
		ctx := context.Background()
		session := kvMCPSession(t, svc)
		defer session.Close()

		mcpArgs := []map[string]any{
			{"keyValueId": "red-noop"},
			{"keyValueId": "red-noop", "dryRun": true},
			{"keyValueId": "red-noop", "name": "cache"},
			{"keyValueId": "red-noop", "plan": "256mb"},
			{"keyValueId": "red-noop", "maxmemoryPolicy": "allkeys_lru"},
			{"keyValueId": "red-noop", "persistenceMode": "journal_snapshot"},
			{"keyValueId": "red-noop", "public": true},
			{"keyValueId": "red-noop", "ipAllowList": []map[string]any{{"cidrBlock": "203.0.113.7/32", "description": "office"}}},
		}
		for _, args := range mcpArgs {
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_key_value", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP update_key_value %v: err=%v res=%+v", args, err, res)
			}
			var got KeyValueView
			if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &got); err != nil {
				t.Fatalf("decode MCP view %v: %v", args, err)
			}
			if got.UpdatedAt != wantUpdatedAt || got.Status != core.DatastoreAvailable {
				t.Fatalf("MCP %v: updatedAt=%q status=%q, want %q %q", args, got.UpdatedAt, got.Status, wantUpdatedAt, core.DatastoreAvailable)
			}
		}

		// 3. GraphQL single-field setters delegating to UpdateKeyValue.
		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		gqlMutations := []struct {
			field string
			query string
		}{
			{"renameKeyValue", `mutation { renameKeyValue(id: "red-noop", name: "cache") { id updatedAt status } }`},
			{"setKeyValueMaxmemoryPolicy", `mutation { setKeyValueMaxmemoryPolicy(id: "red-noop", maxmemoryPolicy: "allkeys_lru") { id updatedAt status } }`},
			{"setKeyValuePersistenceMode", `mutation { setKeyValuePersistenceMode(id: "red-noop", persistenceMode: "journal_snapshot") { id updatedAt status } }`},
			{"setKeyValuePublic", `mutation { setKeyValuePublic(id: "red-noop", public: true) { id updatedAt status } }`},
			{"setKeyValueIpAllowList", `mutation { setKeyValueIpAllowList(id: "red-noop", entries: [{cidrBlock: "203.0.113.7/32", description: "office"}]) { id updatedAt status } }`},
		}
		for _, m := range gqlMutations {
			res := graphql.Do(graphql.Params{Schema: schema, RequestString: m.query, Context: ctx})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL %s errors: %v", m.field, res.Errors)
			}
			data := res.Data.(map[string]any)[m.field].(map[string]any)
			if data["updatedAt"] != wantUpdatedAt || data["status"] != core.DatastoreAvailable {
				t.Fatalf("GraphQL %s = %+v, want updatedAt=%q status=%q", m.field, data, wantUpdatedAt, core.DatastoreAvailable)
			}
		}

		if counted.patches != 0 || counted.updates != 0 {
			t.Fatalf("no-op updates wrote to k8s: patches=%d updates=%d, want 0", counted.patches, counted.updates)
		}
		if len(sink.events) != 0 {
			t.Fatalf("no-op updates emitted audit events: %+v, want none", sink.events)
		}
	})

	t.Run("private free store with nil allowlist treats empty [] and off persistenceMode as no-ops", func(t *testing.T) {
		kv := availableKeyValue("red-free-noop", "free", initialTime)
		kv.Spec.PersistenceMode = appv1alpha1.KeyValuePersistenceOff
		kv.Spec.Public = false
		kv.Spec.IPAllowList = nil
		svc, baseCl := newService(kv)
		counted := &countingWriteClient{Client: baseCl}
		svc.Client = counted
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		empty := []core.IPAllowListEntry{}
		off := "off"
		free := "free"
		priv := false
		for _, tc := range []struct {
			name  string
			patch KeyValuePatch
		}{
			{"empty", KeyValuePatch{}},
			{"same plan free", KeyValuePatch{Plan: &free}},
			{"same persistence off", KeyValuePatch{PersistenceMode: &off}},
			{"empty allowlist on private store", KeyValuePatch{IPAllowList: &empty}},
			{"public false on private store", KeyValuePatch{Public: &priv}},
		} {
			view, err := svc.UpdateKeyValue(context.Background(), kv.Name, tc.patch)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if view.UpdatedAt != wantUpdatedAt {
				t.Fatalf("%s: updatedAt=%q, want %q", tc.name, view.UpdatedAt, wantUpdatedAt)
			}
		}
		// PUT /v1/key-value/{id}/ip-allow-list with empty cidrs on private store is also a no-op.
		rec := serveREST(svc, http.MethodPut, "/v1/key-value/red-free-noop/ip-allow-list", `{"cidrs":[]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT empty cidrs: %d %s", rec.Code, rec.Body)
		}
		var putView renderKeyValue
		if err := json.Unmarshal(rec.Body.Bytes(), &putView); err != nil {
			t.Fatal(err)
		}
		if putView.UpdatedAt != wantUpdatedAt {
			t.Fatalf("PUT empty cidrs updatedAt=%q, want %q", putView.UpdatedAt, wantUpdatedAt)
		}
		if counted.patches != 0 || counted.updates != 0 || len(sink.events) != 0 {
			t.Fatalf("free no-ops wrote patches=%d updates=%d events=%+v, want 0", counted.patches, counted.updates, sink.events)
		}
	})

	t.Run("authz, validation, and protection errors still fire before no-op short-circuit", func(t *testing.T) {
		kv := availableKeyValue("red-guard", "free", initialTime)
		kv.Spec.PersistenceMode = appv1alpha1.KeyValuePersistenceOff
		kv.Spec.Public = false
		kv.Spec.IPAllowList = nil
		kv.Labels[core.LabelEnvironment] = "env-production"

		// Unauthorized caller on empty {} patch gets ErrForbidden.
		svcDenied, _ := newService(kv.DeepCopy())
		svcDenied.Authz = &fakeChecker{allow: false}
		if _, err := svcDenied.UpdateKeyValue(ctxAsCaller(), kv.Name, KeyValuePatch{}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("unauthorized empty patch = %v, want ErrForbidden", err)
		}

		// Invalid fields still fail validation.
		svcVal, baseCl := newService(kv.DeepCopy())
		counted := &countingWriteClient{Client: baseCl}
		svcVal.Client = counted
		badPolicy := "not-a-policy"
		if _, err := svcVal.UpdateKeyValue(context.Background(), kv.Name, KeyValuePatch{MaxmemoryPolicy: &badPolicy}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("invalid maxmemoryPolicy = %v, want ErrBadRequest", err)
		}
		durable := "journal_snapshot"
		if _, err := svcVal.UpdateKeyValue(context.Background(), kv.Name, KeyValuePatch{PersistenceMode: &durable}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("durable persistence on free store = %v, want ErrBadRequest", err)
		}

		// Protected environment blocks non-admin access-control changes.
		svcProt, _, _ := protectedKeyValueService(kv.DeepCopy())
		svcProt.Authz = denyWorkspaceManage{}
		rules := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}
		if _, err := svcProt.UpdateKeyValue(ctxAsCaller(), kv.Name, KeyValuePatch{IPAllowList: &rules}); !adminOnlyRefusal(err) {
			t.Fatalf("protected access-control change by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		if counted.patches != 0 || counted.updates != 0 {
			t.Fatalf("rejected patches wrote to k8s: patches=%d updates=%d", counted.patches, counted.updates)
		}
	})

	t.Run("genuine change patches CR, advances updatedAt, and emits audit event; dryRun keeps updatedAt", func(t *testing.T) {
		kv := availableKeyValue("red-change", "starter", initialTime)
		svc, baseCl := newService(kv)
		counted := &countingWriteClient{Client: baseCl}
		svc.Client = counted
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		newName := "cache-renamed"
		preview, err := svc.UpdateKeyValueDryRun(context.Background(), kv.Name, KeyValuePatch{Name: &newName})
		if err != nil {
			t.Fatalf("UpdateKeyValueDryRun: %v", err)
		}
		if preview.Name != newName || preview.UpdatedAt != wantUpdatedAt {
			t.Fatalf("dry-run preview = %+v, want name=%q updatedAt=%q", preview, newName, wantUpdatedAt)
		}
		if len(sink.events) != 0 {
			t.Fatalf("dry-run emitted audit events: %+v", sink.events)
		}
		if stored := getKeyValueCR(t, baseCl, kv.Name); stored.Spec.Name != "cache" {
			t.Fatalf("dry-run mutated stored CR name=%q", stored.Spec.Name)
		}

		counted.patches = 0
		view, err := svc.UpdateKeyValue(context.Background(), kv.Name, KeyValuePatch{Name: &newName})
		if err != nil {
			t.Fatalf("UpdateKeyValue rename: %v", err)
		}
		wantLater := laterTime.Format(time.RFC3339Nano)
		if view.Name != newName || view.UpdatedAt != wantLater {
			t.Fatalf("rename view = %+v, want name=%q updatedAt=%q", view, newName, wantLater)
		}
		if counted.patches != 1 {
			t.Fatalf("rename patches = %d, want 1", counted.patches)
		}
		if len(sink.events) != 1 || sink.events[0].Verb != core.AuditVerbKeyValueUpdated {
			t.Fatalf("rename events = %+v, want one %s", sink.events, core.AuditVerbKeyValueUpdated)
		}
		stored := getKeyValueCR(t, baseCl, kv.Name)
		if stored.Spec.Name != newName || resourcemeta.UpdatedAt(stored) != wantLater {
			t.Fatalf("stored CR name=%q updatedAt=%q, want %q %q", stored.Spec.Name, resourcemeta.UpdatedAt(stored), newName, wantLater)
		}
	})

	t.Run("racing writer converging to same spec short-circuits retry without extra patch or audit", func(t *testing.T) {
		kv := availableKeyValue("red-race", "starter", initialTime)
		svc, baseCl := newService(kv)
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		patchCalls := 0
		raceTime := initialTime.Add(1 * time.Minute)
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				patchCalls++
				if patchCalls == 1 {
					current := getKeyValueCR(t, c, obj.GetName())
					current.Spec.Name = "cache-raced"
					resourcemeta.Touch(current, raceTime)
					if err := c.Update(ctx, current); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		})

		newName := "cache-raced"
		view, err := svc.UpdateKeyValue(context.Background(), kv.Name, KeyValuePatch{Name: &newName})
		if err != nil {
			t.Fatalf("UpdateKeyValue after race: %v", err)
		}
		if patchCalls != 1 {
			t.Fatalf("patchCalls = %d, want 1 (retry should short-circuit when spec already matches)", patchCalls)
		}
		if view.Name != newName || view.UpdatedAt != raceTime.Format(time.RFC3339Nano) {
			t.Fatalf("view = %+v, want name=%q updatedAt=%q", view, newName, raceTime.Format(time.RFC3339Nano))
		}
		if len(sink.events) != 0 {
			t.Fatalf("converged retry emitted audit events: %+v, want none", sink.events)
		}
	})
}
