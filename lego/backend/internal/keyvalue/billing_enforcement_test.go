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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	delinquentWorkspace = "tea-delinquent"
	healthyWorkspace    = "tea-healthy"
)

// enforcedBilling is dunning enforcement holding the workspaces it names.
type enforcedBilling map[string]bool

func (g enforcedBilling) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	if g[workspaceID] {
		return core.ErrBillingEnforced
	}
	return nil
}

// billedKeyValue is a running paid store red-cache in workspace: private,
// journal-snapshot, allkeys-lru, internal auth off.
func billedKeyValue(workspace string, mutate ...func(*appv1alpha1.KeyValue)) *appv1alpha1.KeyValue {
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-cache", Namespace: "default", Labels: map[string]string{core.LabelTenant: workspace}},
		Spec: appv1alpha1.KeyValueSpec{
			Name: "cache", Plan: "starter", MaxmemoryPolicy: "allkeys-lru", PersistenceMode: "journal-snapshot",
		},
		Status: appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, TLSListener: true, AllocatedStorageGB: 1},
	}
	for _, m := range mutate {
		m(kv)
	}
	return kv
}

// publicWithRules makes the store reachable from outside through one rule.
func publicWithRules(kv *appv1alpha1.KeyValue) {
	kv.Spec.Public = true
	kv.Spec.IPAllowList = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}
}

func billingService(kv *appv1alpha1.KeyValue) (*Service, client.Client) {
	svc, cl := newService(kv)
	svc.Billing = enforcedBilling{delinquentWorkspace: true}
	return svc, cl
}

func storedKeyValue(t *testing.T, cl client.Client) appv1alpha1.KeyValue {
	t.Helper()
	var kv appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "red-cache"}, &kv); err != nil {
		t.Fatal(err)
	}
	return kv
}

// surfaceWrite sends one write through a transport and answers its refusal
// ("" when it succeeded): REST's code on a 409 or its status and body
// otherwise, MCP's error text, GraphQL's extensions code.
type surfaceWrite struct {
	name string
	call func(t *testing.T, svc *Service) string
}

func restWrite(method, path, body string) surfaceWrite {
	return surfaceWrite{"REST " + method + " " + path, func(t *testing.T, svc *Service) string {
		t.Helper()
		w := serveREST(svc, method, path, body)
		if w.Code < http.StatusMultipleChoices {
			return ""
		}
		var out struct{ Code string }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err == nil && w.Code == http.StatusConflict {
			return out.Code
		}
		return fmt.Sprintf("%d %s", w.Code, w.Body.String())
	}}
}

func mcpWrite(tool string, args map[string]any) surfaceWrite {
	return surfaceWrite{"MCP " + tool, func(t *testing.T, svc *Service) string {
		t.Helper()
		cs := kvMCPSession(t, svc)
		defer cs.Close()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		if !res.IsError {
			return ""
		}
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return text.String()
	}}
}

const dryRunSuffix = " (dry run)"

// dryRun marks a write that previews: it answers what the write would, and
// changes nothing even when it succeeds.
func dryRun(w surfaceWrite) surfaceWrite {
	w.name += dryRunSuffix
	return w
}

func gqlWrite(mutation string) surfaceWrite {
	return surfaceWrite{"GraphQL " + mutation, func(t *testing.T, svc *Service) string {
		t.Helper()
		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"), RequestString: mutation})
		if len(res.Errors) == 0 {
			return ""
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return code + " " + res.Errors[0].Message
	}}
}

// Every setting change dunning enforcement holds, on every surface that
// makes it: the eviction policy, a durable persistence mode, turning external
// access on (by rules or by public) and enabling internal auth (w36/m982).
var heldKeyValueChanges = []struct {
	name   string
	store  []func(*appv1alpha1.KeyValue)
	writes []surfaceWrite
}{
	{"eviction policy", nil, []surfaceWrite{
		restWrite(http.MethodPatch, "/v1/key-value/red-cache", `{"maxmemoryPolicy":"noeviction"}`),
		mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "maxmemoryPolicy": "noeviction"}),
		dryRun(mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "maxmemoryPolicy": "noeviction", "dryRun": true})),
		gqlWrite(`mutation { setKeyValueMaxmemoryPolicy(id: "red-cache", maxmemoryPolicy: "noeviction") { id } }`),
	}},
	{"durable persistence mode", nil, []surfaceWrite{
		restWrite(http.MethodPatch, "/v1/key-value/red-cache", `{"persistenceMode":"snapshot"}`),
		mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "persistenceMode": "snapshot"}),
		gqlWrite(`mutation { setKeyValuePersistenceMode(id: "red-cache", persistenceMode: "snapshot") { id } }`),
	}},
	{"external access by its rules", nil, []surfaceWrite{
		restWrite(http.MethodPatch, "/v1/key-value/red-cache", `{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}`),
		restWrite(http.MethodPut, "/v1/key-value/red-cache/ip-allow-list", `{"cidrs":["198.51.100.0/24"]}`),
		mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "ipAllowList": []any{map[string]any{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}}),
		gqlWrite(`mutation { setKeyValueIpAllowList(id: "red-cache", cidrs: ["198.51.100.0/24"]) { id } }`),
	}},
	{"external access by public", nil, []surfaceWrite{
		restWrite(http.MethodPatch, "/v1/key-value/red-cache", `{"public":true}`),
		mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "public": true}),
		gqlWrite(`mutation { setKeyValuePublic(id: "red-cache", public: true) { id } }`),
	}},
	{"other rules on a reachable store", []func(*appv1alpha1.KeyValue){publicWithRules}, []surfaceWrite{
		restWrite(http.MethodPatch, "/v1/key-value/red-cache", `{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}`),
		mcpWrite("update_key_value", map[string]any{"keyValueId": "red-cache", "ipAllowList": []any{map[string]any{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}}),
		gqlWrite(`mutation { setKeyValueIpAllowList(id: "red-cache", cidrs: ["198.51.100.0/24"]) { id } }`),
	}},
	{"internal auth", nil, []surfaceWrite{
		restWrite(http.MethodPost, "/v1/key-value/red-cache/internal-auth", ""),
		mcpWrite("enable_keyvalue_internal_auth", map[string]any{"keyValueId": "red-cache"}),
		gqlWrite(`mutation { enableKeyValueInternalAuth(id: "red-cache") { id } }`),
	}},
}

// TestKeyValueSettingChangesUnderBillingEnforcement pins w36/m982 t001: a
// workspace under dunning enforcement changes none of the settings it holds,
// on REST, MCP and GraphQL alike, each answering 409 BILLING_ENFORCED, and
// the store is left as it was. Before, only a plan change met the gate.
func TestKeyValueSettingChangesUnderBillingEnforcement(t *testing.T) {
	for _, change := range heldKeyValueChanges {
		for _, write := range change.writes {
			t.Run(change.name+"/"+write.name, func(t *testing.T) {
				svc, cl := billingService(billedKeyValue(delinquentWorkspace, change.store...))
				before := storedKeyValue(t, cl)
				if got := write.call(t, svc); !strings.Contains(got, "BILLING_ENFORCED") {
					t.Fatalf("answer = %q, want BILLING_ENFORCED", got)
				}
				after := storedKeyValue(t, cl)
				if after.ResourceVersion != before.ResourceVersion || !apiequality.Semantic.DeepEqual(after.Spec, before.Spec) {
					t.Fatalf("a refused change wrote the store:\nbefore %+v\nafter  %+v", before.Spec, after.Spec)
				}
			})
		}
	}
}

// The same changes in a workspace in good standing land, so the gate is the
// workspace's billing state and not the change.
func TestKeyValueSettingChangesInAHealthyWorkspace(t *testing.T) {
	for _, change := range heldKeyValueChanges {
		for _, write := range change.writes {
			t.Run(change.name+"/"+write.name, func(t *testing.T) {
				svc, cl := billingService(billedKeyValue(healthyWorkspace, change.store...))
				before := storedKeyValue(t, cl)
				if got := write.call(t, svc); got != "" {
					t.Fatalf("refused: %s", got)
				}
				if strings.HasSuffix(write.name, dryRunSuffix) {
					return
				}
				if after := storedKeyValue(t, cl); apiequality.Semantic.DeepEqual(after.Spec, before.Spec) {
					t.Fatalf("the change did not land: %+v", after.Spec)
				}
			})
		}
	}
}

// What sheds exposure or durability, a rename and a change to nothing stay
// open under enforcement, as postgres' pooler turned off does, so a workspace
// that is not paying can still close its endpoint (w36/m982).
func TestKeyValueChangesThatShedStayOpenUnderBillingEnforcement(t *testing.T) {
	off, on := false, true
	none := []core.IPAllowListEntry{}
	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	cases := []struct {
		name  string
		store []func(*appv1alpha1.KeyValue)
		patch KeyValuePatch
		// unchanged: the patch matches the store, so nothing is written.
		unchanged bool
		check     func(appv1alpha1.KeyValueSpec) bool
	}{
		{"withdraw external access by its rules", []func(*appv1alpha1.KeyValue){publicWithRules}, KeyValuePatch{IPAllowList: &none}, false,
			func(s appv1alpha1.KeyValueSpec) bool { return !s.Public }},
		{"withdraw external access by public", []func(*appv1alpha1.KeyValue){publicWithRules}, KeyValuePatch{Public: &off}, false,
			func(s appv1alpha1.KeyValueSpec) bool { return !s.Public && len(s.IPAllowList) == 1 }},
		{"persistence off", nil, KeyValuePatch{PersistenceMode: strPtr("off")}, false,
			func(s appv1alpha1.KeyValueSpec) bool { return s.PersistenceMode == appv1alpha1.KeyValuePersistenceOff }},
		{"rename", nil, KeyValuePatch{Name: strPtr("cache-2")}, false,
			func(s appv1alpha1.KeyValueSpec) bool { return s.Name == "cache-2" }},
		{"re-sent settings", []func(*appv1alpha1.KeyValue){publicWithRules},
			KeyValuePatch{MaxmemoryPolicy: strPtr("allkeys_lru"), PersistenceMode: strPtr("journal_snapshot"), IPAllowList: &office, Public: &on}, true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := billingService(billedKeyValue(delinquentWorkspace, tc.store...))
			before := storedKeyValue(t, cl)
			if _, err := svc.UpdateKeyValue(ctxAs("user-a"), "red-cache", tc.patch); err != nil {
				t.Fatalf("refused under enforcement: %v", err)
			}
			after := storedKeyValue(t, cl)
			if tc.unchanged {
				if after.ResourceVersion != before.ResourceVersion {
					t.Fatalf("an unchanged patch wrote the store: %+v", after.Spec)
				}
				return
			}
			if !tc.check(after.Spec) {
				t.Fatalf("the change did not land: %+v", after.Spec)
			}
		})
	}

	t.Run("internal auth already on", func(t *testing.T) {
		svc, cl := billingService(billedKeyValue(delinquentWorkspace, func(kv *appv1alpha1.KeyValue) { kv.Spec.InternalAuth = true }))
		version := storedKeyValue(t, cl).ResourceVersion
		if v, err := svc.EnableInternalAuth(ctxAs("user-a"), "red-cache"); err != nil || !v.InternalAuth {
			t.Fatalf("enabling it again under enforcement = %+v, %v; want the store unchanged", v, err)
		}
		if storedKeyValue(t, cl).ResourceVersion != version {
			t.Fatal("enabling it again wrote the store")
		}
	})

	// Resuming a running store changes nothing: it answers the current
	// view without the billing gate, the state-before-dunning order
	// core.LifecyclePreconditions projects and the App and Postgres
	// resume verbs enforce. Resuming a suspended one is a real
	// transition and stays held.
	t.Run("resume of a running store is a no-op under enforcement", func(t *testing.T) {
		svc, _ := billingService(billedKeyValue(delinquentWorkspace))
		v, err := svc.Resume(ctxAs("user-a"), "red-cache")
		if err != nil {
			t.Fatalf("Resume(running, billing enforced) = %v, want the current view", err)
		}
		if v.Suspended != core.RenderNotSuspended {
			t.Fatalf("Resume(running) view suspended = %q, want %q", v.Suspended, core.RenderNotSuspended)
		}
	})
	t.Run("resume of a suspended store is still held", func(t *testing.T) {
		svc, cl := billingService(billedKeyValue(delinquentWorkspace, func(kv *appv1alpha1.KeyValue) {
			kv.Spec.Suspended = true
		}))
		if _, err := svc.Resume(ctxAs("user-a"), "red-cache"); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Resume(suspended, billing enforced) = %v, want ErrBillingEnforced", err)
		}
		if !storedKeyValue(t, cl).Spec.Suspended {
			t.Fatal("a refused resume unsuspended the store")
		}
	})

	// A PATCH naming the plan already in effect changes nothing: it
	// answers the current view without the plan gate, like the
	// candidate-diff settings check below it and Postgres' update.
	t.Run("a same-plan patch is a no-op under enforcement", func(t *testing.T) {
		svc, cl := billingService(billedKeyValue(delinquentWorkspace))
		for name, plan := range map[string]string{"same plan": "starter", "same plan by alias": "256mb"} {
			v, err := svc.UpdateKeyValue(ctxAs("user-a"), "red-cache", KeyValuePatch{Plan: &plan})
			if err != nil {
				t.Errorf("%s: UpdateKeyValue under enforcement = %v, want the current view", name, err)
			} else if v.Plan != "starter" {
				t.Errorf("%s: view plan = %q, want starter", name, v.Plan)
			}
		}
		if got := storedKeyValue(t, cl).Spec.Plan; got != "starter" {
			t.Fatalf("plan = %q after same-plan patches", got)
		}
	})

	// A plan change keeps the plan gate it had, which dunning holds too.
	t.Run("a plan change is still held", func(t *testing.T) {
		svc, cl := billingService(billedKeyValue(delinquentWorkspace))
		plan := "standard"
		if _, err := svc.UpdateKeyValue(ctxAs("user-a"), "red-cache", KeyValuePatch{Plan: &plan}); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("plan change under enforcement = %v, want ErrBillingEnforced", err)
		}
		if got := storedKeyValue(t, cl).Spec.Plan; got != "starter" {
			t.Fatalf("plan = %q after a refused change", got)
		}
	})
}

// w1/305: GraphQL names who suspended a store, so the dashboard draws no Resume
// while billing holds it and keeps it for its owner's own suspension.
func TestKeyValueSuspenders(t *testing.T) {
	suspended := func(kv *appv1alpha1.KeyValue) { kv.Spec.Suspended = true }
	marked := func(kv *appv1alpha1.KeyValue) {
		kv.Annotations = map[string]string{core.AnnotBillingEnforcement: "tea-delinquent:1"}
	}
	for _, tc := range []struct {
		name string
		kv   *appv1alpha1.KeyValue
		want string
	}{
		{"running", billedKeyValue(healthyWorkspace), "[]"},
		{"running with a stale marker", billedKeyValue(healthyWorkspace, marked), "[]"},
		{"suspended by its owner", billedKeyValue(healthyWorkspace, suspended), `["user"]`},
		{"suspended by billing", billedKeyValue(delinquentWorkspace, suspended, marked), `["billing"]`},
	} {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
			Name: "Query",
			Fields: graphql.Fields{"keyValue": &graphql.Field{
				Type:    keyValueGQLType,
				Resolve: func(graphql.ResolveParams) (any, error) { return kvView(tc.kv), nil },
			}},
		})})
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(graphql.Do(graphql.Params{Schema: schema, RequestString: `{ keyValue { suspenders } }`}))
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf(`{"data":{"keyValue":{"suspenders":%s}}}`, tc.want); string(got) != want {
			t.Errorf("%s: %s, want %s", tc.name, got, want)
		}
	}
}
