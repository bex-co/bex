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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const detachReplacementManifest = `services:
  - name: remaining
    type: web
    runtime: image
    image: {url: nginx:1}
`

func detachSurfaceMCP(t *testing.T, svc interface{ RegisterMCP(*mcp.Server) }) func(string, map[string]any) (map[string]any, bool) {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "detach-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	ctx := ownershipCtx()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "detach-test", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return func(tool string, args map[string]any) (map[string]any, bool) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		encoded, _ := json.Marshal(result.StructuredContent)
		if err := json.Unmarshal(encoded, &out); err != nil {
			t.Fatal(err)
		}
		return out, result.IsError
	}
}

func detachSurfaceFixture(t *testing.T) (*Service, *fakeBlueprintStore, BlueprintView) {
	t.Helper()
	svc, fs := connectionService(t)
	bp := connectA(t, svc)
	svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: detachReplacementManifest}}
	return svc, fs, bp
}

func TestBlueprintDetachPlanAcrossSurfaces(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, fs, bp := detachSurfaceFixture(t)
			foreignID := id.New(id.Blueprint)
			fs.blueprints[foreignID] = store.Blueprint{ID: foreignID, TenantID: "tea-foreign", Repo: repoBex, Branch: "main", Manifest: m125SiteManifest}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			schema := blueprintSchema(t, svc)
			call := detachSurfaceMCP(t, svc)
			for _, preview := range []bool{false, true} {
				for _, providedID := range []string{"", bp.ID, foreignID} {
					t.Run(fmt.Sprintf("preview=%t/id=%s", preview, providedID), func(t *testing.T) {
						args := map[string]any{"blueprintId": providedID}
						field, tool, path := "validateBlueprint", "validate_bex_yml", "validate"
						if preview {
							field, tool, path = "blueprintPreview", "preview_blueprint", "preview"
							args["repo"], args["branch"], args["path"] = repoBex, "main", pathSite
						} else {
							args["bexYaml"] = detachReplacementManifest
						}
						var result map[string]any
						refused := false
						switch surface {
						case "REST":
							args["ownerId"] = connOwner
							body, _ := json.Marshal(args)
							rec := httptest.NewRecorder()
							validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+path, strings.NewReader(string(body))).WithContext(ownershipCtx()))
							refused = rec.Code != http.StatusOK
							if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
								t.Fatal(err)
							}
						case "GraphQL":
							fields := `valid plan { actions { operation kind name resourceId message } }`
							argument := fmt.Sprintf(`bexYaml:%q`, detachReplacementManifest)
							if preview {
								argument = fmt.Sprintf(`repo:%q,branch:"main",path:%q`, repoBex, pathSite)
								fields = "validation {" + fields + "}"
							}
							q := fmt.Sprintf(`{%s(%s,ownerId:%q,blueprintId:%q){%s}}`, field, argument, connOwner, providedID, fields)
							response := graphql.Do(graphql.Params{Schema: schema, Context: ownershipCtx(), RequestString: q})
							refused = len(response.Errors) > 0
							if !refused {
								result = response.Data.(map[string]any)[field].(map[string]any)
							}
						case "MCP":
							result, refused = call(tool, args)
						}
						if providedID == foreignID {
							if !refused {
								t.Fatal("foreign blueprint accepted")
							}
							return
						}
						if refused {
							t.Fatalf("surface refused own/no blueprint: %v", result)
						}
						if preview {
							result = result["validation"].(map[string]any)
						}
						encoded, _ := json.Marshal(result)
						var validation BlueprintValidation
						if err := json.Unmarshal(encoded, &validation); err != nil {
							t.Fatal(err)
						}
						if validation.Plan == nil {
							t.Fatal("missing validation plan")
						}
						detaches := 0
						for _, action := range validation.Plan.Actions {
							if action.Operation == "detach" {
								detaches++
								if action.Name != "static-site" || action.Kind != BlueprintResourceService || action.ResourceID == "" || action.Message == "" {
									t.Fatalf("incomplete detach explanation: %+v", action)
								}
							}
						}
						want := 0
						if providedID == bp.ID {
							want = 1
						}
						if detaches != want {
							t.Fatalf("detaches=%d want%d plan=%+v", detaches, want, validation.Plan)
						}
					})
				}
			}
			if owner := appOwner(t, svc, "static-site"); owner != bp.ID {
				t.Fatal("preview changed ownership")
			}
		})
	}
}

func syncBlueprintOnSurface(t *testing.T, svc *Service, surface, bpID, manifest string) map[string]any {
	t.Helper()
	var result map[string]any
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		body, _ := json.Marshal(map[string]any{"ownerId": connOwner, "bexYaml": manifest})
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/sync?ownerId="+connOwner, strings.NewReader(string(body))).WithContext(ownershipCtx()))
		if rec.Code != http.StatusOK {
			t.Fatalf("sync:%d %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	case "GraphQL":
		query := fmt.Sprintf(`mutation {syncBlueprint(id:%q,ownerId:%q,bexYaml:%q){services{id linkedEnvGroupIds} detachedResources{id name type}}}`, bpID, connOwner, manifest)
		response := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ownershipCtx(), RequestString: query})
		if len(response.Errors) > 0 {
			t.Fatal(response.Errors)
		}
		result = response.Data.(map[string]any)["syncBlueprint"].(map[string]any)
	case "MCP":
		call := detachSurfaceMCP(t, svc)
		var refused bool
		result, refused = call("sync_blueprint", map[string]any{"id": bpID, "bexYaml": manifest})
		if refused {
			t.Fatal("MCP sync refused")
		}
	default:
		t.Fatalf("unknown surface %q", surface)
	}
	return result
}

func deployBlueprintOnSurface(t *testing.T, svc *Service, surface, manifest string) map[string]any {
	t.Helper()
	var result map[string]any
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		body, _ := json.Marshal(map[string]any{"ownerId": connOwner, "bexYaml": manifest})
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/deploy", strings.NewReader(string(body))).WithContext(ownershipCtx()))
		if rec.Code != http.StatusOK {
			t.Fatalf("deploy: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	case "MCP":
		var refused bool
		result, refused = detachSurfaceMCP(t, svc)("deploy", map[string]any{"bexYaml": manifest})
		if refused {
			t.Fatalf("MCP deploy refused: %v", result)
		}
	default:
		t.Fatalf("unknown surface %q", surface)
	}
	return result
}

func TestBlueprintDetachSyncResultAcrossSurfaces(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, fs, bp := detachSurfaceFixture(t)
			result := syncBlueprintOnSurface(t, svc, surface, bp.ID, detachReplacementManifest)
			rows, ok := result["detachedResources"].([]any)
			if !ok || len(rows) != 1 {
				t.Fatalf("sync detach result:%+v", result)
			}
			resource := rows[0].(map[string]any)
			if resource["name"] != "static-site" || resource["id"] == "" || resource["type"] == "" {
				t.Fatalf("incomplete detach result:%v", resource)
			}
			if owner := appOwner(t, svc, "static-site"); owner != "" {
				t.Fatalf("detached workload still claimed:%q", owner)
			}
			if !strings.Contains(fs.syncs[fs.lastSyncUpdate.ID].Note, "static-site") {
				t.Fatalf("sync history omitted detach:%q", fs.syncs[fs.lastSyncUpdate.ID].Note)
			}
		})
	}
}

// serviceObjectManifest declares services only: a static site, whose plan and
// publish path live in serviceDetails, and an image service.
const serviceObjectManifest = `services:
  - name: site
    type: web
    runtime: static
    repo: https://github.com/acme/site
    staticPublishPath: dist
  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    healthCheckPath: /healthz
`

// readServiceOnSurface reads one service as the surface's own read answers it.
func readServiceOnSurface(t *testing.T, svc *Service, surface, id string) map[string]any {
	t.Helper()
	var got map[string]any
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+id, nil).WithContext(ownershipCtx()))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET service %s: %d %s", id, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
	case "GraphQL":
		query := fmt.Sprintf(`{service(id:%q){id linkedEnvGroupIds}}`, id)
		response := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ownershipCtx(), RequestString: query})
		if len(response.Errors) > 0 {
			t.Fatal(response.Errors)
		}
		got = response.Data.(map[string]any)["service"].(map[string]any)
	case "MCP":
		var refused bool
		got, refused = detachSurfaceMCP(t, svc)("get_service", map[string]any{"serviceId": id})
		if refused {
			t.Fatalf("get_service %s refused: %v", id, got)
		}
	default:
		t.Fatalf("unknown surface %q", surface)
	}
	return got
}

// assertAnswersRead checks that every field of applied, a service an apply
// answered, is in the surface's own read of that service with the same value.
func assertAnswersRead(t *testing.T, svc *Service, surface string, applied map[string]any) {
	t.Helper()
	read := readServiceOnSurface(t, svc, surface, applied["id"].(string))
	for field, value := range applied {
		if want, ok := read[field]; !ok || !reflect.DeepEqual(value, want) {
			t.Errorf("%s: the apply answers %s = %v, the read %v (present %t)", applied["id"], field, value, want, ok)
		}
	}
}

// assertStackAnswersReads checks a stack that applied serviceObjectManifest:
// its services are the service object the surface's own read answers, field for
// field, not bex-api's internal view, and a kind the file does not declare is
// left out, never null.
func assertStackAnswersReads(t *testing.T, svc *Service, surface string, stack map[string]any) {
	t.Helper()
	services, _ := stack["services"].([]any)
	if len(services) != 2 {
		t.Fatalf("services = %v, want site and api", stack["services"])
	}
	for _, row := range services {
		applied := row.(map[string]any)
		assertAnswersRead(t, svc, surface, applied)
		if applied["suspended"] != "not_suspended" || applied["serviceDetails"] == nil {
			t.Errorf("%s = %v, want Render's service object", applied["name"], applied)
		}
	}
	for _, kind := range []string{"databases", "keyValues", "envGroups", "buildSources"} {
		if value, ok := stack[kind]; ok {
			t.Errorf("stack.%s = %v, want it left out", kind, value)
		}
	}
}

// w34-routine/563.
func TestBlueprintSyncAnswersTheServiceObjectReadsAnswer(t *testing.T) {
	for _, surface := range []string{"REST", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, _, bp := detachSurfaceFixture(t)
			stack := syncBlueprintOnSurface(t, svc, surface, bp.ID, serviceObjectManifest)["stack"].(map[string]any)
			assertStackAnswersReads(t, svc, surface, stack)
		})
	}
}

// w34-routine/565.
func TestBlueprintDeployAnswersTheServiceObjectReadsAnswer(t *testing.T) {
	for _, surface := range []string{"REST", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, _ := connectionService(t)
			assertStackAnswersReads(t, svc, surface, deployBlueprintOnSurface(t, svc, surface, serviceObjectManifest))
		})
	}
}

// datastoreStatusManifest declares one database and one Key Value per name.
func datastoreStatusManifest(names ...string) string {
	databases, stores := "databases:\n", "services:\n"
	for _, name := range names {
		databases += "  - {name: db-" + name + ", plan: 0.5c-1g, ipAllowList: []}\n"
		stores += "  - {name: kv-" + name + ", type: keyvalue, plan: starter, ipAllowList: []}\n"
	}
	return databases + stores
}

// readDatastoreStatus is the status the surface's own read answers for a
// database (dpg-) or a Key Value (red-).
func readDatastoreStatus(t *testing.T, svc *Service, surface, id string) any {
	t.Helper()
	var reads interface {
		RegisterREST(*http.ServeMux)
		RegisterMCP(*mcp.Server)
	} = &postgres.Service{Base: svc.Base}
	path, tool, arg := "/v1/postgres/", "get_postgres", "postgresId"
	if strings.HasPrefix(id, "red-") {
		reads, path, tool, arg = &keyvalue.Service{Base: svc.Base}, "/v1/key-value/", "get_key_value", "keyValueId"
	}
	if surface == "MCP" {
		got, refused := detachSurfaceMCP(t, reads)(tool, map[string]any{arg: id})
		if refused {
			t.Fatalf("%s %s refused: %v", tool, id, got)
		}
		return got["status"]
	}
	mux := http.NewServeMux()
	reads.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+id, nil).WithContext(ownershipCtx()))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET %s%s: %d %s", path, id, rec.Code, rec.Body)
	}
	return got["status"]
}

// serveDatastores reports every datastore as the operator does once it serves,
// and suspends the ones named *-suspended, which stay Ready.
func serveDatastores(t *testing.T, svc *Service) {
	t.Helper()
	ctx := ownershipCtx()
	conditions := func(suspended bool) []metav1.Condition {
		reason := "Ready"
		if suspended {
			reason = appv1alpha1.ReasonSuspended
		}
		return []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: reason}}
	}
	var databases appv1alpha1.DatabaseList
	var stores appv1alpha1.KeyValueList
	if err := errors.Join(svc.Client.List(ctx, &databases), svc.Client.List(ctx, &stores)); err != nil {
		t.Fatal(err)
	}
	for _, d := range databases.Items {
		d.Spec.Suspended = strings.HasSuffix(d.Spec.Name, "-suspended")
		d.Status.Phase, d.Status.Provisioned, d.Status.Conditions = appv1alpha1.DBPhaseReady, true, conditions(d.Spec.Suspended)
		if err := svc.Client.Update(ctx, &d); err != nil {
			t.Fatal(err)
		}
	}
	for _, kv := range stores.Items {
		kv.Spec.Suspended = strings.HasSuffix(kv.Spec.Name, "-suspended")
		kv.Status.Phase, kv.Status.Conditions = appv1alpha1.KVPhaseReady, conditions(kv.Spec.Suspended)
		if err := svc.Client.Update(ctx, &kv); err != nil {
			t.Fatal(err)
		}
	}
}

// w34-routine/608: an apply answers a datastore's status in the words its reads
// use, never the resource's own phase ("" or Ready).
func TestBlueprintApplyAnswersTheDatastoreStatusReadsAnswer(t *testing.T) {
	want := map[string]string{"new": "creating", "serving": "available", "suspended": "suspended"}
	for _, verb := range []string{"deploy", "sync"} {
		for _, surface := range []string{"REST", "MCP"} {
			t.Run(verb+"/"+surface, func(t *testing.T) {
				svc, _, bp := detachSurfaceFixture(t)
				apply := func(manifest string) map[string]any {
					if verb == "deploy" {
						return deployBlueprintOnSurface(t, svc, surface, manifest)
					}
					return syncBlueprintOnSurface(t, svc, surface, bp.ID, manifest)["stack"].(map[string]any)
				}
				apply(datastoreStatusManifest("serving", "suspended"))
				serveDatastores(t, svc)
				stack := apply(datastoreStatusManifest("serving", "suspended", "new"))
				for _, kind := range []string{"databases", "keyValues"} {
					rows, _ := stack[kind].([]any)
					if len(rows) != len(want) {
						t.Fatalf("%s = %v, want %d", kind, stack[kind], len(want))
					}
					for _, row := range rows {
						applied := row.(map[string]any)
						name := applied["name"].(string)
						state := want[name[len("db-"):]]
						read := readDatastoreStatus(t, svc, surface, applied["id"].(string))
						if applied["status"] != read || read != state {
							t.Errorf("%s: the apply answers status %q, the read %q, want %q", name, applied["status"], read, state)
						}
					}
				}
			})
		}
	}
}

// unlinkedEnvGroupResources is groupedEnvGroupResources before web links shared.
var unlinkedEnvGroupResources = strings.Replace(groupedEnvGroupResources, "    envVars:\n      - fromGroup: shared\n", "", 1)

// assertAnswersLink checks that the stack's one service is linked to the group
// gid and reads as the surface's own read answers it.
func assertAnswersLink(t *testing.T, svc *Service, surface string, stack map[string]any, gid string) {
	t.Helper()
	services, _ := stack["services"].([]any)
	if len(services) != 1 {
		t.Fatalf("services = %v, want web", stack["services"])
	}
	applied := services[0].(map[string]any)
	if got := applied["linkedEnvGroupIds"]; !reflect.DeepEqual(got, []any{gid}) {
		t.Errorf("the apply answers linkedEnvGroupIds = %v, want [%s]", got, gid)
	}
	assertAnswersRead(t, svc, surface, applied)
}

// w34-routine/566: an apply links an existing service to its groups, and any
// service to a group the sync moves, after it wrote the service.
func TestBlueprintSyncAnswersTheEnvGroupsItLinks(t *testing.T) {
	for _, tc := range []struct{ name, before, environment string }{
		{"a service that existed", unlinkedEnvGroupResources, "staging"},
		{"a service that existed, to a group the sync moves", unlinkedEnvGroupResources, "production"},
		{"a service the sync creates, to a group it moves", sharedGroupOnly, "production"},
	} {
		for _, surface := range []string{"REST", "GraphQL", "MCP"} {
			t.Run(tc.name+"/"+surface, func(t *testing.T) {
				svc, groups, _, ctx, bpID := groupedBlueprint(t, groupedResources(tc.before, "shop", "staging"))
				svc.Workspace = fakeWorkspace{"user-a": "tea-a", "id-a": "tea-a"}
				manifest := groupedResources(groupedEnvGroupResources, "shop", tc.environment)
				result := syncBlueprintOnSurface(t, svc, surface, bpID, manifest)
				stack, nested := result["stack"].(map[string]any)
				if !nested {
					stack = result // GraphQL answers the stack's kinds beside blueprint
				}
				assertAnswersLink(t, svc, surface, stack, onlyGroup(t, groups, ctx).ID)
			})
		}
	}
}

// w34-routine/566: a sync that changes a group's values rolls the services
// linked to it after every other write. The roll's release puts a service's
// groups in creation order (w4/m355), and the answer names that order.
func TestBlueprintSyncAnswersTheServiceItsGroupRolls(t *testing.T) {
	resources := strings.Replace(groupedEnvGroupResources, "envVarGroups:\n", "envVarGroups:\n  - name: first\n    envVars:\n      - {key: MODE, value: live}\n", 1) + "      - fromGroup: first\n"
	svc, groups, _, ctx, bpID := groupedBlueprint(t, groupedResources(resources, "shop", "staging"))
	ids, err := groups.GroupIDsByName(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created := []string{ids["first"], ids["shared"]}
	web := getTenantApp(t, svc.Client, "tea-a", "web")
	web.Spec.EnvFromSecrets = []string{ids["shared"] + "-env", ids["first"] + "-env"} // linked before w4/m355
	// Only a managed service's roll mints a release.
	web.Labels[store.LabelAppID], web.Labels[store.LabelManagedBy] = core.AppPublicID(web), store.ManagedByValue
	if err := svc.Client.Update(ctx, web); err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(resources, "value: info", "value: debug", 1)
	result, err := svc.SyncBlueprint(ctx, bpID, "tea-a", groupedResources(changed, "shop", "staging"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	read, err := svc.Get(ctx, result.Stack.Services[0].ID)
	if err != nil || !slices.Equal(read.LinkedEnvGroupIDs, created) {
		t.Fatalf("after the roll web reads groups %v, %v; want creation order %v", read.LinkedEnvGroupIDs, err, created)
	}
	if got := result.Stack.Services[0].LinkedEnvGroupIDs; !slices.Equal(got, created) {
		t.Errorf("the sync answers groups %v, want %v as the read does", got, created)
	}
}

// w34-routine/566: a deploy no Blueprint owns stamps nothing, and answers the
// links it made all the same.
func TestBlueprintDeployAnswersTheEnvGroupsItLinks(t *testing.T) {
	for _, surface := range []string{"REST", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, _ := connectionService(t)
			groups := &envgroups.Service{Base: svc.Base, Store: newMemKV(), Groups: envgroupstest.New()}
			svc.EnvGroups, svc.EnvGroupWritesOwed = groups, envgroups.GroupWritesOwed(groups)
			deployBlueprintOnSurface(t, svc, surface, unlinkedEnvGroupResources)
			stack := deployBlueprintOnSurface(t, svc, surface, groupedEnvGroupResources)
			assertAnswersLink(t, svc, surface, stack, onlyGroup(t, groups, ownershipCtx()).ID)
		})
	}
}

// The operator has not run when a create answers, so the answer names the port
// a literal PORT selects and the deploy the create opened. Neither is on the
// App an apply reads back. A free-form name's label is written with the service,
// so it costs neither (w34-routine/602), nor a write after it.
func TestBlueprintDeployAnswersWhatOnlyTheCreateKnows(t *testing.T) {
	for _, name := range []string{"web", "My Web"} {
		t.Run(name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, _, _, ctx := managedStackService(t, rec)
			res, err := svc.DeployStack(ctx, DeployRequest{Manifest: `services:
  - name: ` + name + `
    type: web
    runtime: docker
    repo: https://github.com/acme/web
    envVars:
      - {key: PORT, value: "8085"}
`})
			if err != nil {
				t.Fatal(err)
			}
			web := res.Services[0]
			if web.Port != 8085 || web.LatestDeployID == "" {
				t.Errorf("the deploy answers port %d and latestDeployId %q, want 8085 and the first deploy", web.Port, web.LatestDeployID)
			}
			if renderServiceName(web) != name || len(rec.displayNameCalls) != 0 {
				t.Errorf("the deploy answers name %q after %d label writes, want %q and none", renderServiceName(web), len(rec.displayNameCalls), name)
			}
		})
	}
}
