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

package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The Postgres, Key Value and service whose own inbound IP rules these tests
// change.
const (
	ruledPostgres = "dpg-aaaaaaaaaaaaaaaaaaaa"
	ruledKeyValue = "red-aaaaaaaaaaaaaaaaaaaa"
	ruledService  = "web"
)

// ruledResources is a server holding them.
type ruledResources struct {
	t      *testing.T
	srv    *Server
	client client.Client
	sink   *fakeAuditSink
	// beforeWrite runs once, ahead of the next write: another caller's change
	// that lands first.
	beforeWrite func()
}

func newRuledResources(t *testing.T) *ruledResources {
	t.Helper()
	meta := func(name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-a"}, Annotations: map[string]string{resourcemeta.AnnotRegion: "oregon"}}
	}
	web := &appv1alpha1.App{ObjectMeta: meta(ruledService), Spec: appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeWebService, Image: "docker.io/library/nginx:1", Tier: "starter", Replicas: 1}}
	db := &appv1alpha1.Database{ObjectMeta: meta(ruledPostgres),
		Spec:   appv1alpha1.DatabaseSpec{Name: "orders", Plan: "basic-256mb", Version: "17", StorageGB: 15},
		Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "17"}}
	kv := &appv1alpha1.KeyValue{ObjectMeta: meta(ruledKeyValue), Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"}}

	r := &ruledResources{t: t, sink: &fakeAuditSink{}}
	r.client = fakeClient(web, db, kv)
	base := &core.Base{
		Client: interceptor.NewClient(r.client.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if first := r.beforeWrite; first != nil {
					r.beforeWrite = nil
					first()
				}
				return cl.Patch(ctx, obj, patch, opts...)
			},
		}),
		Namespace: "default", Audit: r.sink, Authz: allowAllChecker{}, Workspace: twoWorkspaceResolver{},
		PlatformClients: coretest.PlatformClients{"bex-cli": true},
		KeyCreators:     coretest.KeyCreators{"key-a": "usr-agent-owner", "key-old": ""},
	}
	r.srv = withSchema(t, NewServer(base, Deps{Secrets: newMemSecretStore()}))
	return r
}

// ruledKind is one kind of resource with inbound IP rules of its own.
type ruledKind struct {
	name string
	// save stores rules as the resource's own, and public on a datastore.
	save func(r *ruledResources, public bool, rules []string)
	// read is the rules in effect, as reads report them.
	read func(r *ruledResources) []string
	// calls write rules, one for each operation that can; each returns its
	// refusal as "code: message", or "".
	calls map[string]func(r *ruledResources, id core.Identity, rules []string) string
}

func (r *ruledResources) get(obj client.Object, name string) {
	r.t.Helper()
	if err := r.client.Get(r.t.Context(), client.ObjectKey{Namespace: "default", Name: name}, obj); err != nil {
		r.t.Fatal(err)
	}
}

func (r *ruledResources) update(obj client.Object) {
	r.t.Helper()
	if err := r.client.Update(r.t.Context(), obj); err != nil {
		r.t.Fatal(err)
	}
}

// ruleObjects spells rules as the {cidrBlock, description} objects an
// ipAllowList argument takes.
func ruleObjects(rules []string) []map[string]any {
	out := make([]map[string]any, len(rules))
	for i, cidr := range rules {
		out[i] = map[string]any{"cidrBlock": cidr, "description": ""}
	}
	return out
}

type ruleCall = func(r *ruledResources, id core.Identity, rules []string) string

func restRules(method, path string, body func(rules []string) any) ruleCall {
	return func(r *ruledResources, id core.Identity, rules []string) string {
		r.t.Helper()
		status, out := restAs(r.t, r.srv, id, method, path, string(mustJSON(r.t, body(rules))))
		if status >= 200 && status < 300 {
			return ""
		}
		return fmt.Sprintf("%v: %v", out["code"], out["message"])
	}
}

func (r *ruledResources) graphql(id core.Identity, doc string) string {
	r.t.Helper()
	out := graphqlDo(r.t, r.srv, id, doc)
	if out["errors"] == nil {
		return ""
	}
	return graphqlCode(out) + ": " + graphqlMessage(out)
}

func graphqlRules(mutation, target string) ruleCall {
	return func(r *ruledResources, id core.Identity, rules []string) string {
		r.t.Helper()
		return r.graphql(id, fmt.Sprintf(`mutation { %s(id: %q, cidrs: %s) { id } }`, mutation, target, mustJSON(r.t, rules)))
	}
}

func mcpRules(tool, argument, target string) ruleCall {
	return func(r *ruledResources, id core.Identity, rules []string) string {
		r.t.Helper()
		res := mcpCall(r.t, r.srv, id, tool, map[string]any{argument: target, "ipAllowList": ruleObjects(rules)})
		if !res.IsError {
			return ""
		}
		return mcpText(res)
	}
}

func flatBody(rules []string) any  { return map[string]any{"cidrs": rules} }
func patchBody(rules []string) any { return map[string]any{"ipAllowList": ruleObjects(rules)} }
func serviceBody(rules []string) any {
	return map[string]any{"serviceDetails": patchBody(rules)}
}

var ruledKinds = []ruledKind{
	{
		name: "Postgres",
		save: func(r *ruledResources, public bool, rules []string) {
			var d appv1alpha1.Database
			r.get(&d, ruledPostgres)
			d.Spec.Public, d.Spec.IPAllowList = public, core.AllowListToSpec(core.AllowListFromCIDRs(rules))
			r.update(&d)
		},
		read: func(r *ruledResources) []string {
			var d appv1alpha1.Database
			r.get(&d, ruledPostgres)
			return core.AllowListCIDRs(core.EffectiveAllowList(d.Spec.Public, d.Spec.IPAllowList))
		},
		calls: map[string]ruleCall{
			"REST PUT":   restRules(http.MethodPut, "/v1/postgres/"+ruledPostgres+"/ip-allow-list", flatBody),
			"REST PATCH": restRules(http.MethodPatch, "/v1/postgres/"+ruledPostgres, patchBody),
			"GraphQL":    graphqlRules("setDatabaseIpAllowList", ruledPostgres),
			"MCP":        mcpRules("update_postgres", "postgresId", ruledPostgres),
		},
	},
	{
		name: "Key Value",
		save: func(r *ruledResources, public bool, rules []string) {
			var kv appv1alpha1.KeyValue
			r.get(&kv, ruledKeyValue)
			kv.Spec.Public, kv.Spec.IPAllowList = public, core.AllowListToSpec(core.AllowListFromCIDRs(rules))
			r.update(&kv)
		},
		read: func(r *ruledResources) []string {
			var kv appv1alpha1.KeyValue
			r.get(&kv, ruledKeyValue)
			return core.AllowListCIDRs(core.EffectiveAllowList(kv.Spec.Public, kv.Spec.IPAllowList))
		},
		calls: map[string]ruleCall{
			"REST PUT":         restRules(http.MethodPut, "/v1/key-value/"+ruledKeyValue+"/ip-allow-list", flatBody),
			"REST PATCH":       restRules(http.MethodPatch, "/v1/key-value/"+ruledKeyValue, patchBody),
			"REST PATCH redis": restRules(http.MethodPatch, "/v1/redis/"+ruledKeyValue, patchBody),
			"GraphQL":          graphqlRules("setKeyValueIpAllowList", ruledKeyValue),
			"MCP":              mcpRules("update_key_value", "keyValueId", ruledKeyValue),
		},
	},
	{
		name: "service",
		save: func(r *ruledResources, _ bool, rules []string) {
			var a appv1alpha1.App
			r.get(&a, ruledService)
			a.Spec.SetIPAllowListEntries(core.ServiceAllowListToSpec(core.AllowListFromCIDRs(rules)))
			r.update(&a)
		},
		read: func(r *ruledResources) []string {
			var a appv1alpha1.App
			r.get(&a, ruledService)
			return core.AllowListCIDRs(core.ServiceAllowList(true, a.Spec.EffectiveIPAllowListEntries()))
		},
		calls: map[string]ruleCall{
			"REST PATCH": restRules(http.MethodPatch, "/v1/services/"+ruledService, serviceBody),
			"GraphQL":    graphqlRules("setServiceIpAllowList", ruledService),
			"MCP":        mcpRules("update_service", "serviceId", ruledService),
		},
	},
}

// An app a person connected narrows, re-sends and removes the inbound IP rules
// of a Postgres, a Key Value and a service, and lets in no address they did
// not: each operation that takes rules answers it the class gates' 403,
// changes nothing and records no workspace decision. A session, the bex CLI
// and a key with a recorded creator still widen them.
func TestAConnectedAppDoesNotWidenInboundRules(t *testing.T) {
	r := newRuledResources(t)
	const refusal = "FORBIDDEN: " + connectedAppRefusal
	const noCreator = "FORBIDDEN: this API key has no recorded creator, which this action needs; create a new API key"
	callers := map[string]struct {
		id    core.Identity
		widen string // the refusal; "" does it
	}{
		"session":                     {sessionOf("usr-agent-owner"), ""},
		"bex CLI":                     {bexCLIAgent(core.ScopeRead, core.ScopeWrite), ""},
		"key with a recorded creator": {keyOf("key-a"), ""},
		"key with no creator":         {keyOf("key-old"), noCreator},
		"connected app":               {connectedAgent(), refusal},
	}
	start := []string{"203.0.113.0/24"}
	for _, kind := range ruledKinds {
		for op, call := range kind.calls {
			for name, caller := range callers {
				for change, next := range map[string]struct {
					rules  []string
					widens bool
				}{
					"every address":               {[]string{"0.0.0.0/0"}, true},
					"a second range":              {[]string{"203.0.113.0/24", "198.51.100.7/32"}, true},
					"a wider range":               {[]string{"203.0.112.0/23"}, true},
					"an IPv6 range":               {[]string{"203.0.113.0/24", "2001:db8::/32"}, true},
					"the same rules":              {start, false},
					"one address of the range":    {[]string{"203.0.113.7/32"}, false},
					"the range split into halves": {[]string{"203.0.113.0/25", "203.0.113.128/25"}, false},
					"every rule removed":          {[]string{}, false},
				} {
					kind.save(r, true, start)
					r.sink.events = nil
					want, left := "", next.rules
					if next.widens && caller.widen != "" {
						want, left = caller.widen, start
					}
					if got := call(r, caller.id, next.rules); got != want {
						t.Errorf("%s, %s, %s: %s = %q, want %q", kind.name, op, name, change, got, want)
					}
					if got := kind.read(r); !slices.Equal(got, left) {
						t.Errorf("%s, %s, %s: %s left %v, want %v", kind.name, op, name, change, got, left)
					}
					if want != "" && len(r.sink.events) != 0 {
						t.Errorf("%s, %s, %s: %s was refused and recorded %+v, want no row", kind.name, op, name, change, r.sink.events)
					}
				}
			}
		}
	}
}

// A dry run answers a connected app the refusal the write would, and a service
// PATCH that widens the rules beside another field changes neither.
func TestAConnectedAppsWideningIsRefusedBeforeAnyWrite(t *testing.T) {
	r := newRuledResources(t)
	for _, call := range []struct{ tool, argument, target string }{
		{"update_postgres", "postgresId", ruledPostgres},
		{"update_key_value", "keyValueId", ruledKeyValue},
		{"update_service", "serviceId", ruledService},
	} {
		for _, kind := range ruledKinds {
			kind.save(r, true, []string{"203.0.113.7/32"})
		}
		res := mcpCall(t, r.srv, connectedAgent(), call.tool,
			map[string]any{call.argument: call.target, "ipAllowListCidrs": []string{"0.0.0.0/0"}, "dryRun": true})
		if got := mcpText(res); !res.IsError || got != "FORBIDDEN: "+connectedAppRefusal {
			t.Errorf("%s as a dry run = %q, want the class's 403", call.tool, got)
		}
	}
	status, body := restAs(t, r.srv, connectedAgent(), http.MethodPatch, "/v1/services/"+ruledService,
		`{"name": "renamed", "serviceDetails": {"ipAllowList": [{"cidrBlock": "0.0.0.0/0", "description": ""}]}}`)
	var web appv1alpha1.App
	r.get(&web, ruledService)
	if status != http.StatusForbidden || web.Spec.DisplayName != "" {
		t.Errorf("a rename beside wider rules = %d %v and the name is %q, want 403 and no rename", status, body, web.Spec.DisplayName)
	}
}

// Turning on a private datastore's external access lets in what its kept rules
// do, or every address when it keeps none: a session's, not a connected app's,
// which may still turn it off.
func TestAConnectedAppDoesNotOpenAPrivateDatastore(t *testing.T) {
	r := newRuledResources(t)
	for _, tc := range []struct {
		kind             ruledKind
		mutation, target string
	}{
		{ruledKinds[0], "setDatabasePublic", ruledPostgres},
		{ruledKinds[1], "setKeyValuePublic", ruledKeyValue},
	} {
		set := func(id core.Identity, public bool) string {
			return r.graphql(id, fmt.Sprintf(`mutation { %s(id: %q, public: %t) { id } }`, tc.mutation, tc.target, public))
		}
		for _, kept := range [][]string{nil, {"203.0.113.0/24"}} {
			tc.kind.save(r, false, kept)
			if got := set(connectedAgent(), true); got != "FORBIDDEN: "+connectedAppRefusal {
				t.Errorf("%s keeping %v, as a connected app = %q, want the class's 403", tc.mutation, kept, got)
			}
			if got := tc.kind.read(r); len(got) != 0 {
				t.Errorf("%s keeping %v, refused, now lets in %v", tc.mutation, kept, got)
			}
			if got := set(sessionOf("usr-agent-owner"), true); got != "" || len(tc.kind.read(r)) == 0 {
				t.Errorf("%s keeping %v, as a session = %q and lets in %v, want it on", tc.mutation, kept, got, tc.kind.read(r))
			}
			if got := set(connectedAgent(), false); got != "" || len(tc.kind.read(r)) != 0 {
				t.Errorf("turning %s off, as a connected app = %q and lets in %v, want it off", tc.mutation, got, tc.kind.read(r))
			}
		}
	}
}

// A connected app's change is judged on the rules it replaces, not on the ones
// it read: when another caller narrows them in between, the app's list, still
// narrower than what it read, is refused and the other caller's stays. A
// session's lands.
func TestAConnectedAppDoesNotUndoAConcurrentNarrowing(t *testing.T) {
	r := newRuledResources(t)
	read, narrowed, sent := []string{"203.0.113.0/24"}, []string{"203.0.113.7/32"}, []string{"203.0.113.0/25"}
	for _, kind := range ruledKinds {
		for op, call := range kind.calls {
			for _, tc := range []struct {
				name    string
				id      core.Identity
				refusal string
				left    []string
			}{
				{"connected app", connectedAgent(), "FORBIDDEN: " + connectedAppRefusal, narrowed},
				{"session", sessionOf("usr-agent-owner"), "", sent},
			} {
				kind.save(r, true, read)
				r.beforeWrite = func() { kind.save(r, true, narrowed) }
				if got := call(r, tc.id, sent); got != tc.refusal {
					t.Errorf("%s, %s, %s = %q, want %q", kind.name, op, tc.name, got, tc.refusal)
				}
				if r.beforeWrite != nil {
					t.Fatalf("%s, %s, %s: no write was sent, so nothing raced", kind.name, op, tc.name)
				}
				if got := kind.read(r); !slices.Equal(got, tc.left) {
					t.Errorf("%s, %s, %s left %v, want %v", kind.name, op, tc.name, got, tc.left)
				}
			}
		}
	}
}

// A Blueprint sets the rules its file declares, wider ones too: one a connected
// app deploys, as on Render, whose MCP server approves a Blueprint (user
// decision 2027-01-02), and its own sync, which carries no credential.
func TestABlueprintMayWidenInboundRules(t *testing.T) {
	const manifest = `services:
  - type: web
    name: web
    runtime: image
    image: {url: docker.io/library/nginx:1}
    plan: starter
    ipAllowList: [{source: 0.0.0.0/0, description: everywhere}]
  - type: keyvalue
    name: cache
    plan: starter
    ipAllowList: [{source: 0.0.0.0/0, description: everywhere}]
databases:
  - name: orders
    plan: basic-256mb
    postgresMajorVersion: "17"
    ipAllowList: [{source: 0.0.0.0/0, description: everywhere}]
`
	r := newRuledResources(t)
	for name, deploy := range map[string]func() string{
		"REST, as a connected app": func() string {
			status, body := restAs(t, r.srv, connectedAgent(), http.MethodPost, "/v1/blueprints/deploy", string(mustJSON(t, map[string]any{"ownerId": "tea-a", "bexYaml": manifest})))
			if status >= 200 && status < 300 {
				return ""
			}
			return fmt.Sprintf("%d %v", status, body)
		},
		"MCP, as a connected app": func() string {
			if res := mcpCall(t, r.srv, connectedAgent(), "deploy", map[string]any{"bexYaml": manifest}); res.IsError {
				return mcpText(res)
			}
			return ""
		},
		"its own sync": func() string {
			ctx := core.WithBlueprintSync(core.WithActingTenant(core.WithWorkspace(t.Context(), "tea-a"), "tea-a"))
			if _, err := r.srv.Apps.DeployStack(ctx, apps.DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
				return err.Error()
			}
			return ""
		},
	} {
		for _, kind := range ruledKinds {
			kind.save(r, true, []string{"203.0.113.7/32"})
		}
		if got := deploy(); got != "" {
			t.Errorf("%s: %s", name, got)
		}
		for _, kind := range ruledKinds {
			if got := kind.read(r); !slices.Equal(got, []string{"0.0.0.0/0"}) {
				t.Errorf("%s: the %s lets in %v, want the file's 0.0.0.0/0", name, kind.name, got)
			}
		}
	}
}
