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
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Array-only round trips missed the original defect: explicit clears must also
// withdraw the external route through every writer, including dashboard setters.
func TestAllowListAccessAcrossWriters(t *testing.T) {
	for _, adapter := range []string{"PATCH", "PUT", "GraphQL", "MCP"} {
		t.Run(adapter, func(t *testing.T) {
			resource := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-access", Namespace: "default"},
				Spec:       appv1alpha1.KeyValueSpec{Name: "networking", Plan: "free", Public: true},
			}
			svc, cl := newService(resource)
			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			call, cleanup := kvMCPClient(t, svc)
			defer cleanup()
			for _, entries := range [][]core.IPAllowListEntry{{}, {{CIDRBlock: "203.0.113.7/32", Description: "v4"}, {CIDRBlock: "2001:db8::7/128", Description: "v6"}}, {}} {
				switch adapter {
				case "PATCH", "PUT":
					body := map[string]any{"ipAllowList": entries}
					if adapter == "PUT" {
						cidrs := core.AllowListCIDRs(entries)
						body = map[string]any{"cidrs": cidrs}
					}
					payload, err := json.Marshal(body)
					if err != nil {
						t.Fatal(err)
					}
					path := "/v1/key-value/red-access"
					if adapter == "PUT" {
						path += "/ip-allow-list"
					}
					w := serveREST(svc, adapter, path, string(payload))
					if w.Code != 200 {
						t.Fatalf("%s: %d %s", adapter, w.Code, w.Body.String())
					}
				case "GraphQL":
					cidrs := make([]string, len(entries))
					for i, e := range entries {
						cidrs[i] = e.CIDRBlock
					}
					result := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
						RequestString:  `mutation($rules:[String]) { setKeyValueIpAllowList(id:"red-access", cidrs:$rules) { public } }`,
						VariableValues: map[string]any{"rules": cidrs}})
					if len(result.Errors) > 0 {
						t.Fatal(result.Errors)
					}
					got := result.Data.(map[string]any)["setKeyValueIpAllowList"].(map[string]any)
					if got["public"] != (len(entries) > 0) {
						t.Fatalf("GraphQL public readback=%v", got)
					}
				case "MCP":
					got := call("update_key_value", map[string]any{"keyValueId": "red-access", "ipAllowList": entries})
					if got["public"] != (len(entries) > 0) {
						t.Fatalf("MCP public readback=%v", got)
					}
				}
				var stored appv1alpha1.KeyValue
				if err := cl.Get(context.Background(), client.ObjectKeyFromObject(resource), &stored); err != nil {
					t.Fatal(err)
				}
				if stored.Spec.Public != (len(entries) > 0) || len(stored.Spec.IPAllowList) != len(entries) {
					t.Fatalf("%s left external access=%v rules=%v after %v", adapter, stored.Spec.Public, stored.Spec.IPAllowList, entries)
				}
			}
		})
	}
}

func TestAllowListIntentMatrixAndPreview(t *testing.T) {
	empty := []core.IPAllowListEntry{}
	rules := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}
	on, off := true, false
	cases := []struct {
		name  string
		patch KeyValuePatch
		want  *bool
		count int
	}{
		{"omitted", KeyValuePatch{}, nil, -1},
		{"clear", KeyValuePatch{IPAllowList: &empty}, &off, 0},
		{"rules", KeyValuePatch{IPAllowList: &rules}, &on, 1},
		{"explicit open", KeyValuePatch{IPAllowList: &empty, Public: &on}, &on, 0},
		{"explicit private", KeyValuePatch{IPAllowList: &rules, Public: &off}, &off, 1},
		{"publish only", KeyValuePatch{Public: &on}, &on, -1},
		{"withdraw only", KeyValuePatch{Public: &off}, &off, -1},
	}
	for _, initialPublic := range []bool{false, true} {
		for _, initialRules := range [][]appv1alpha1.IPAllowEntry{nil, {{CIDR: "192.0.2.1/32", Description: "old"}}} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("public=%v/rules=%d/%s", initialPublic, len(initialRules), tc.name), func(t *testing.T) {
					original := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-access", Namespace: "default"}, Spec: appv1alpha1.KeyValueSpec{Name: "networking", Plan: "free", Public: initialPublic, IPAllowList: initialRules, EnvironmentIPAllowList: []string{"203.0.113.0/24"}}}
					svc, cl := newService(original)
					expected := initialPublic
					if tc.want != nil {
						expected = *tc.want
					}
					preview, err := svc.UpdateKeyValueDryRun(context.Background(), original.Name, tc.patch)
					if err != nil || preview.Public != expected {
						t.Fatalf("preview=%+v err=%v", preview, err)
					}
					var stored appv1alpha1.KeyValue
					if err := cl.Get(context.Background(), client.ObjectKeyFromObject(original), &stored); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(stored.Spec, original.Spec) {
						t.Fatal("preview mutated resource")
					}
					view, err := svc.UpdateKeyValue(context.Background(), original.Name, tc.patch)
					if err != nil || view.Public != expected {
						t.Fatalf("update=%+v err=%v", view, err)
					}
					if err := cl.Get(context.Background(), client.ObjectKeyFromObject(original), &stored); err != nil {
						t.Fatal(err)
					}
					if stored.Spec.Public != expected || !reflect.DeepEqual(stored.Spec.EnvironmentIPAllowList, original.Spec.EnvironmentIPAllowList) {
						t.Fatalf("wrong intent: %+v", stored.Spec)
					}
					if tc.count >= 0 && len(stored.Spec.IPAllowList) != tc.count {
						t.Fatalf("rules=%v", stored.Spec.IPAllowList)
					}
					if tc.count < 0 && !reflect.DeepEqual(stored.Spec.IPAllowList, initialRules) {
						t.Fatal("omitted rules changed")
					}
				})
			}
		}
	}
}

func TestRejectedAllowListPreservesAccess(t *testing.T) {
	for _, setter := range []string{"update", "dedicated"} {
		for _, failure := range []string{"invalid", "unauthorized"} {
			t.Run(setter+"/"+failure, func(t *testing.T) {
				original := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-access", Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-owner"}}, Spec: appv1alpha1.KeyValueSpec{Name: "networking", Plan: "free", Public: true, IPAllowList: []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.7/32"}}}}
				svc, cl := newService(original)
				rules := []core.IPAllowListEntry{{CIDRBlock: "invalid"}}
				want := core.ErrBadRequest
				if failure == "unauthorized" {
					svc.Authz = &fakeChecker{allow: false}
					rules = []core.IPAllowListEntry{}
					want = core.ErrForbidden
				}
				var err error
				if setter == "dedicated" {
					_, err = svc.SetIPAllowList(ctxAs("user-a"), original.Name, rules)
				} else {
					_, err = svc.UpdateKeyValue(ctxAs("user-a"), original.Name, KeyValuePatch{IPAllowList: &rules})
				}
				if !errors.Is(err, want) {
					t.Fatalf("error=%v want=%v", err, want)
				}
				var stored appv1alpha1.KeyValue
				if err := cl.Get(context.Background(), client.ObjectKeyFromObject(original), &stored); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(stored.Spec, original.Spec) {
					t.Fatal("rejected mutation changed access intent")
				}
			})
		}
	}
}

// w4/m315: every read reports the store's effective external access. Render
// has no public toggle and its clients read [] as "external connections
// blocked", so a public store with no saved rules reads the unrestricted pair,
// a private store reads [] whatever it keeps, and writing back what was read
// keeps access.
func TestAllowListReadsReportEffectiveAccess(t *testing.T) {
	all := []string{"0.0.0.0/0", "::/0"}
	kept := []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.7/32", Description: "office"}}
	for _, tc := range []struct {
		name   string
		public bool
		saved  []appv1alpha1.IPAllowEntry
		want   []string
	}{
		{"public, no rules", true, nil, all},
		{"public, rules", true, kept, []string{"203.0.113.7/32"}},
		{"private, no rules", false, nil, []string{}},
		{"private, inactive rules", false, kept, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-access", Namespace: "default"},
				Spec:       appv1alpha1.KeyValueSpec{Name: "networking", Plan: "free", Public: tc.public, IPAllowList: tc.saved},
			}
			svc, cl := newService(resource)
			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			call, cleanup := kvMCPClient(t, svc)
			defer cleanup()

			reads := map[string][]string{}
			for _, path := range []string{"/v1/key-value/red-access", "/v1/redis/red-access"} {
				var got renderKeyValue
				decodeREST(t, serveREST(svc, "GET", path, ""), &got)
				reads["GET "+path] = core.AllowListCIDRs(got.IPAllowList)
			}
			var list []keyValueWithCursor
			decodeREST(t, serveREST(svc, "GET", "/v1/key-value", ""), &list)
			if len(list) != 1 {
				t.Fatalf("list = %+v", list)
			}
			reads["GET /v1/key-value"] = core.AllowListCIDRs(list[0].KeyValue.IPAllowList)
			var cidrs map[string][]string
			decodeREST(t, serveREST(svc, "GET", "/v1/key-value/red-access/ip-allow-list", ""), &cidrs)
			reads["GET …/ip-allow-list"] = cidrs["cidrs"]
			result := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{
				keyValue(id:"red-access") { public ipAllowListEntries { cidrBlock } }
				keyValueIpAllowList(id:"red-access")
			}`})
			if len(result.Errors) > 0 {
				t.Fatal(result.Errors)
			}
			data := result.Data.(map[string]any)
			gqlKV := data["keyValue"].(map[string]any)
			if gqlKV["public"] != tc.public {
				t.Errorf("GraphQL public = %v, want %v", gqlKV["public"], tc.public)
			}
			reads["GraphQL keyValue"] = cidrsOf(t, gqlKV["ipAllowListEntries"], "cidrBlock")
			reads["GraphQL keyValueIpAllowList"] = cidrsOf(t, data["keyValueIpAllowList"], "")
			mcpKV := call("get_key_value", map[string]any{"keyValueId": "red-access"})
			reads["MCP get_key_value"] = cidrsOf(t, mcpKV["ipAllowList"], "cidrBlock")
			for surface, got := range reads {
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s ipAllowList = %#v, want %#v", surface, got, tc.want)
				}
			}

			// Writing back what was read keeps external access as it was.
			payload, err := json.Marshal(map[string][]string{"cidrs": tc.want})
			if err != nil {
				t.Fatal(err)
			}
			if w := serveREST(svc, "PUT", "/v1/key-value/red-access/ip-allow-list", string(payload)); w.Code != 200 {
				t.Fatalf("PUT read-back list: %d %s", w.Code, w.Body.String())
			}
			var stored appv1alpha1.KeyValue
			if err := cl.Get(context.Background(), client.ObjectKeyFromObject(resource), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Spec.Public != tc.public || !reflect.DeepEqual(core.AllowListCIDRs(core.AllowListFromSpec(stored.Spec.IPAllowList)), tc.want) {
				t.Errorf("after writing back %v: public=%v rules=%v, want public=%v", tc.want, stored.Spec.Public, stored.Spec.IPAllowList, tc.public)
			}
		})
	}
}

func decodeREST(t *testing.T, w *httptest.ResponseRecorder, into any) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
		t.Fatal(err)
	}
}

// cidrsOf reads a decoded JSON list of CIDR strings, or of objects carrying
// one under field.
func cidrsOf(t *testing.T, list any, field string) []string {
	t.Helper()
	items, ok := list.([]any)
	if !ok {
		t.Fatalf("allowlist %#v is not an array", list)
	}
	out := []string{}
	for _, item := range items {
		if field != "" {
			item = item.(map[string]any)[field]
		}
		out = append(out, item.(string))
	}
	return out
}

// TestCreateExposureMatrixAcrossSurfaces pins w9/m798 (w31/013): REST
// POST /v1/key-value, GraphQL createKeyValue, and MCP create_key_value all
// resolve omitted public through CreateExposure so a non-empty allowlist
// enables external access with its rules preserved, omitted/empty stays
// private, explicit public:false forces private, and explicit public:true with
// [] creates an unrestricted public store.
func TestCreateExposureMatrixAcrossSurfaces(t *testing.T) {
	on, off := true, false
	rule := core.IPAllowListEntry{CIDRBlock: "203.0.113.7/32", Description: "office"}
	unrestricted := []string{"0.0.0.0/0", "::/0"}

	type matrixCase struct {
		name       string
		public     *bool
		setAllow   bool
		entries    []core.IPAllowListEntry
		wantPublic bool
		wantCIDRs  []string
		wantDesc   string // expected description on entry 0 when entries-carrying surface is used
	}
	cases := []matrixCase{
		{"omitted public + omitted allowlist", nil, false, nil, false, []string{}, ""},
		{"omitted public + empty allowlist", nil, true, []core.IPAllowListEntry{}, false, []string{}, ""},
		{"omitted public + nonempty allowlist", nil, true, []core.IPAllowListEntry{rule}, true, []string{rule.CIDRBlock}, rule.Description},
		{"explicit false + nonempty allowlist", &off, true, []core.IPAllowListEntry{rule}, false, []string{}, ""},
		{"explicit true + empty allowlist", &on, true, []core.IPAllowListEntry{}, true, unrestricted, ""},
	}

	adapters := []struct {
		name      string
		keepsDesc bool
		run       func(t *testing.T, svc *Service, schema graphql.Schema, call func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (id string, gotPublic bool, gotCIDRs []string, gotDesc string)
	}{
		{
			name:      "REST",
			keepsDesc: true,
			run: func(t *testing.T, svc *Service, _ graphql.Schema, _ func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (string, bool, []string, string) {
				body := map[string]any{"ownerId": "tea-test", "name": "kv-rest", "plan": "free", "dryRun": dryRun}
				if tc.public != nil {
					body["public"] = *tc.public
				}
				if tc.setAllow {
					body["ipAllowList"] = tc.entries
				}
				payload, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				w := serveREST(svc, http.MethodPost, "/v1/key-value", string(payload))
				wantStatus := http.StatusCreated
				if dryRun {
					wantStatus = http.StatusOK
				}
				if w.Code != wantStatus {
					t.Fatalf("POST /v1/key-value = %d: %s", w.Code, w.Body.String())
				}
				var got renderKeyValue
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				var desc string
				if len(got.IPAllowList) > 0 {
					desc = got.IPAllowList[0].Description
				}
				return got.ID, len(got.IPAllowList) > 0, core.AllowListCIDRs(got.IPAllowList), desc
			},
		},
		{
			name:      "GraphQL ipAllowList",
			keepsDesc: false,
			run: func(t *testing.T, _ *Service, schema graphql.Schema, _ func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (string, bool, []string, string) {
				vars := map[string]any{"dryRun": dryRun}
				var decls, args []string
				decls = append(decls, "$dryRun: Boolean")
				args = append(args, `name: "kv-gql"`, `plan: "free"`, `dryRun: $dryRun`)
				if tc.public != nil {
					decls = append(decls, "$public: Boolean")
					args = append(args, "public: $public")
					vars["public"] = *tc.public
				}
				if tc.setAllow {
					decls = append(decls, "$allow: [String]")
					args = append(args, "ipAllowList: $allow")
					vars["allow"] = core.AllowListCIDRs(tc.entries)
				}
				q := fmt.Sprintf("mutation(%s) { createKeyValue(%s) { id public ipAllowListEntries { cidrBlock description } } }",
					strings.Join(decls, ", "), strings.Join(args, ", "))
				res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q, VariableValues: vars})
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL createKeyValue errors: %v", res.Errors)
				}
				got := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
				return got["id"].(string), got["public"].(bool), cidrsOf(t, got["ipAllowListEntries"], "cidrBlock"), ""
			},
		},
		{
			name:      "GraphQL ipAllowListEntries",
			keepsDesc: true,
			run: func(t *testing.T, _ *Service, schema graphql.Schema, _ func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (string, bool, []string, string) {
				vars := map[string]any{"dryRun": dryRun}
				var decls, args []string
				decls = append(decls, "$dryRun: Boolean")
				args = append(args, `name: "kv-gqle"`, `plan: "free"`, `dryRun: $dryRun`)
				if tc.public != nil {
					decls = append(decls, "$public: Boolean")
					args = append(args, "public: $public")
					vars["public"] = *tc.public
				}
				if tc.setAllow {
					decls = append(decls, "$entries: [IPAllowListEntryInput!]")
					args = append(args, "ipAllowListEntries: $entries")
					rawEntries := make([]map[string]any, len(tc.entries))
					for i, e := range tc.entries {
						rawEntries[i] = map[string]any{"cidrBlock": e.CIDRBlock, "description": e.Description}
					}
					vars["entries"] = rawEntries
				}
				q := fmt.Sprintf("mutation(%s) { createKeyValue(%s) { id public ipAllowListEntries { cidrBlock description } } }",
					strings.Join(decls, ", "), strings.Join(args, ", "))
				res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q, VariableValues: vars})
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL createKeyValue errors: %v", res.Errors)
				}
				got := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
				var desc string
				if entries, _ := got["ipAllowListEntries"].([]any); len(entries) > 0 {
					desc, _ = entries[0].(map[string]any)["description"].(string)
				}
				return got["id"].(string), got["public"].(bool), cidrsOf(t, got["ipAllowListEntries"], "cidrBlock"), desc
			},
		},
		{
			name:      "MCP ipAllowList",
			keepsDesc: false,
			run: func(t *testing.T, _ *Service, _ graphql.Schema, call func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (string, bool, []string, string) {
				args := map[string]any{"name": "kv-mcp", "plan": "free", "dryRun": dryRun}
				if tc.public != nil {
					args["public"] = *tc.public
				}
				if tc.setAllow {
					args["ipAllowList"] = core.AllowListCIDRs(tc.entries)
				}
				got := call("create_key_value", args)
				cidrs := cidrsOf(t, got["ipAllowList"], "cidrBlock")
				return got["id"].(string), len(cidrs) > 0, cidrs, ""
			},
		},
		{
			name:      "MCP ipAllowListEntries",
			keepsDesc: true,
			run: func(t *testing.T, _ *Service, _ graphql.Schema, call func(string, map[string]any) map[string]any, tc matrixCase, dryRun bool) (string, bool, []string, string) {
				args := map[string]any{"name": "kv-mcpe", "plan": "free", "dryRun": dryRun}
				if tc.public != nil {
					args["public"] = *tc.public
				}
				if tc.setAllow {
					args["ipAllowListEntries"] = tc.entries
				}
				got := call("create_key_value", args)
				cidrs := cidrsOf(t, got["ipAllowList"], "cidrBlock")
				var desc string
				if entries, _ := got["ipAllowList"].([]any); len(entries) > 0 {
					desc, _ = entries[0].(map[string]any)["description"].(string)
				}
				return got["id"].(string), len(cidrs) > 0, cidrs, desc
			},
		},
	}

	for _, ad := range adapters {
		for _, tc := range cases {
			for _, dryRun := range []bool{true, false} {
				mode := "real"
				if dryRun {
					mode = "dryRun"
				}
				t.Run(ad.name+"/"+tc.name+"/"+mode, func(t *testing.T) {
					svc, cl := newService()
					schema, err := kvGQLSchema(svc)
					if err != nil {
						t.Fatal(err)
					}
					call, cleanup := kvMCPClient(t, svc)
					defer cleanup()

					createdID, gotPublic, gotCIDRs, gotDesc := ad.run(t, svc, schema, call, tc, dryRun)
					if gotPublic != tc.wantPublic {
						t.Errorf("public = %v, want %v", gotPublic, tc.wantPublic)
					}
					if !reflect.DeepEqual(gotCIDRs, tc.wantCIDRs) {
						t.Errorf("ipAllowList = %#v, want %#v", gotCIDRs, tc.wantCIDRs)
					}
					if ad.keepsDesc && tc.wantDesc != "" && gotDesc != tc.wantDesc {
						t.Errorf("description = %q, want %q", gotDesc, tc.wantDesc)
					}
					if !dryRun {
						var stored appv1alpha1.KeyValue
						if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: createdID}, &stored); err != nil {
							t.Fatalf("get stored CR %s: %v", createdID, err)
						}
						if stored.Spec.Public != tc.wantPublic {
							t.Errorf("stored Spec.Public = %v, want %v", stored.Spec.Public, tc.wantPublic)
						}
						if len(stored.Spec.IPAllowList) != len(tc.entries) {
							t.Errorf("stored Spec.IPAllowList = %+v, want %d entries", stored.Spec.IPAllowList, len(tc.entries))
						}
					}
				})
			}
		}
	}
}
