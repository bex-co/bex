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

package deploys

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/api/openapi"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// enum_refusals_test.go is w37/m978: a deploy list or trigger that REST
// refuses against Render's contract (limitParam's 1-100, the deployStatus,
// DeployMode and clearCache enums) is refused the same way on GraphQL and
// MCP, instead of being clamped, emptied, or run as a live deploy.

// listVia lists web's deploys on one surface, sending limit (nil leaves it
// out) and statuses as the caller wrote them. It returns the listed ids, or
// the refusal's message.
func listVia(t *testing.T, svc *Service, adapter string, limit any, statuses []string) ([]string, string) {
	t.Helper()
	switch adapter {
	case "REST":
		q := url.Values{"status": statuses}
		if limit != nil {
			q.Set("limit", fmt.Sprint(limit))
		}
		rec := newRESTHarness(t, svc)(http.MethodGet, "/v1/services/web/deploys?"+q.Encode())
		if rec.Code == http.StatusBadRequest {
			var refusal struct{ Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil {
				t.Fatalf("REST refusal %s: %v", rec.Body, err)
			}
			return nil, refusal.Message
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("REST status = %d, body = %s", rec.Code, rec.Body)
		}
		var ids []string
		for _, item := range decodeList(t, rec) {
			ids = append(ids, item.Deploy.ID)
		}
		return ids, ""
	case "GraphQL":
		vars := map[string]any{"status": statuses}
		if limit != nil {
			vars["limit"] = limit
		}
		res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(), VariableValues: vars,
			RequestString: `query($status: [String], $limit: Int) { deploys(serviceId: "web", status: $status, limit: $limit) { id } }`})
		if len(res.Errors) > 0 {
			return nil, res.Errors[0].Message
		}
		var ids []string
		for _, d := range res.Data.(map[string]any)["deploys"].([]any) {
			ids = append(ids, d.(map[string]any)["id"].(string))
		}
		return ids, ""
	case "MCP":
		args := map[string]any{"serviceId": "web"}
		if statuses != nil {
			args["status"] = statuses
		}
		if limit != nil {
			args["limit"] = limit
		}
		res, err := newMCPSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_deploys", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			return nil, mcpResultText(res)
		}
		var page []renderDeploy
		rendertest.DecodeMCPListWithCursor(t, res, &page)
		var ids []string
		for _, d := range page {
			ids = append(ids, d.ID)
		}
		return ids, ""
	}
	t.Fatalf("unknown adapter %q", adapter)
	return nil, ""
}

// A limit outside Render's limitParam (1-100) is refused on every surface
// with REST's sentence: never MCP's default page or the store's clamp to 100.
// An omitted one keeps each surface's own default, and a zero reads the first
// 1000 deploys (TestADeployListReadsAZeroLimitAsItsFirstThousand).
func TestDeployListRefusesALimitOutsideRendersRange(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
		for _, limit := range []int{-1, 101, 200} {
			t.Run(fmt.Sprintf("%s/%d", adapter, limit), func(t *testing.T) {
				ids, refusal := listVia(t, svc, adapter, limit, nil)
				if want := coretest.LimitRefusal(limit); !strings.Contains(refusal, want) {
					t.Fatalf("limit %d = %v %q, want %q", limit, ids, refusal, want)
				}
			})
		}
		t.Run(adapter+"/in range", func(t *testing.T) {
			for limit, want := range map[any]int{nil: 5, 1: 1, 100: 5, 0: 5} {
				if ids, refusal := listVia(t, svc, adapter, limit, nil); refusal != "" || len(ids) != want {
					t.Errorf("limit %v = %v %q, want %d deploys", limit, ids, refusal, want)
				}
			}
		})
	}
}

// A status outside Render's deployStatus enum, a typo, the wrong case or an
// empty string, is refused on every surface in Render's sentence, naming the
// first such status when it is made of an id's characters, instead of an
// empty list that reads as no deploy having it (w6/422).
func TestDeployListRefusesAStatusOutsideRendersEnum(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	const valid = ". valid statuses are [created build_in_progress update_in_progress live deactivated build_failed update_failed canceled pre_deploy_in_progress pre_deploy_failed queued]"
	for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
		for statuses, want := range map[string]string{
			"running":           "invalid deploy status: running" + valid,
			"not_a_real_status": "invalid deploy status" + valid,
			"LIVE":              "invalid deploy status" + valid,
			"":                  "invalid deploy status: " + valid,
			"live,failed,bogus": "invalid deploy status: failed" + valid,
		} {
			t.Run(adapter+"/"+statuses, func(t *testing.T) {
				ids, refusal := listVia(t, svc, adapter, nil, strings.Split(statuses, ","))
				if refusal != want {
					t.Fatalf("status %q = %v %q, want %q", statuses, ids, refusal, want)
				}
			})
		}
		t.Run(adapter+"/live", func(t *testing.T) {
			if ids, refusal := listVia(t, svc, adapter, nil, []string{"live"}); refusal != "" || !reflect.DeepEqual(ids, []string{"dep-3", "dep-1"}) {
				t.Fatalf("status live = %v %q, want [dep-3 dep-1]", ids, refusal)
			}
		})
	}
}

// A deployMode outside Render's DeployMode enum is refused on every surface
// before anything is written, where GraphQL and MCP used to run it as a full
// build and deploy. build_and_deploy, the default, still deploys.
func TestTriggerRefusesAnUnknownDeployModeAcrossAdapters(t *testing.T) {
	want := strings.TrimPrefix(errUnknownDeployMode.Error(), "bad request: ")
	for _, mode := range []string{"deploy-only", "bogus_mode", "DEPLOY_ONLY", "build-and-deploy"} {
		for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
			t.Run(mode+"/"+adapter, func(t *testing.T) {
				ds := newFakeStore()
				svc, cl := newService(ds, sampleApp("web", "srv-1"))
				before := getApp(t, cl, "web")
				ok, message := triggerVia(t, svc, adapter, map[string]string{"deployMode": mode})
				if ok || !strings.Contains(message, want) {
					t.Fatalf("deployMode %q = ok %v %q, want %q", mode, ok, message, want)
				}
				if strings.Contains(message, mode) {
					t.Fatalf("refusal %q echoes the caller's value", message)
				}
				if after := getApp(t, cl, "web"); !reflect.DeepEqual(before, after) {
					t.Fatal("refused deployMode changed the App")
				}
				if ds.nextID != 0 || len(ds.byApp) != 0 {
					t.Fatal("refused deployMode opened a deploy")
				}
			})
		}
	}
	for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
		t.Run("build_and_deploy/"+adapter, func(t *testing.T) {
			ds := newFakeStore()
			svc, _ := newService(ds, sampleApp("web", "srv-1"))
			if ok, message := triggerVia(t, svc, adapter, map[string]string{"deployMode": "build_and_deploy"}); !ok {
				t.Fatalf("build_and_deploy refused: %s", message)
			}
			if ds.nextID != 1 {
				t.Fatalf("deploys opened = %d, want 1", ds.nextID)
			}
		})
	}
}

// An explicit "" for deployMode or clearCache is refused on GraphQL and MCP,
// as REST's request gate refuses it, where both used to read it as omitted
// and deploy. Omitting them still deploys, without clearing the cache.
func TestTriggerRefusesAnExplicitEmptyEnumOnGraphQLAndMCP(t *testing.T) {
	trigger := func(t *testing.T, svc *Service, adapter string, args map[string]any) (bool, string) {
		t.Helper()
		if adapter == "MCP" {
			in := map[string]any{"serviceId": "web"}
			for k, v := range args {
				in[k] = v
			}
			res, err := newMCPSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "trigger_deploy", Arguments: in})
			if err != nil {
				t.Fatal(err)
			}
			return !res.IsError, mcpResultText(res)
		}
		query := `mutation { triggerDeploy(serviceId: "web") { id } }`
		for k := range args {
			query = `mutation($` + k + `: String) { triggerDeploy(serviceId: "web", ` + k + `: $` + k + `) { id } }`
		}
		res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(), VariableValues: args, RequestString: query})
		if len(res.Errors) > 0 {
			return false, res.Errors[0].Message
		}
		return true, ""
	}
	for _, adapter := range []string{"GraphQL", "MCP"} {
		for arg, want := range map[string]string{
			"deployMode": errUnknownDeployMode.Error(),
			"clearCache": errUnknownClearCache.Error(),
		} {
			t.Run(arg+"/"+adapter, func(t *testing.T) {
				ds := newFakeStore()
				svc, _ := newService(ds, sampleApp("web", "srv-1"))
				if ok, message := trigger(t, svc, adapter, map[string]any{arg: ""}); ok || message != want {
					t.Fatalf("%s: \"\" = ok %v %q, want %q", arg, ok, message, want)
				}
				if ds.nextID != 0 || len(ds.byApp) != 0 {
					t.Fatalf("an explicit empty %s opened a deploy", arg)
				}
			})
		}
		t.Run("omitted/"+adapter, func(t *testing.T) {
			ds := newFakeStore()
			svc, _ := newService(ds, sampleApp("web", "srv-1"))
			if ok, message := trigger(t, svc, adapter, nil); !ok {
				t.Fatalf("omitted deployMode and clearCache refused: %s", message)
			}
			if rows := ds.byApp["srv-1"]; len(rows) != 1 || rows[0].ClearCache {
				t.Fatalf("deploys = %+v, want one keeping the cache (do_not_clear)", rows)
			}
		})
	}
}

// triggerBuild and trigger_build_source_build refuse an explicit empty
// clearCache too, and build nothing; omitted still builds keeping the cache.
func TestTriggerBuildRefusesAnExplicitEmptyClearCache(t *testing.T) {
	build := func(t *testing.T, svc *Service, adapter string, args map[string]any) (bool, string) {
		t.Helper()
		if adapter == "MCP" {
			in := map[string]any{"buildSourceId": "bds-git"}
			for k, v := range args {
				in[k] = v
			}
			res, err := newMCPSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "trigger_build_source_build", Arguments: in})
			if err != nil {
				t.Fatal(err)
			}
			return !res.IsError, mcpResultText(res)
		}
		query := `mutation { triggerBuild(buildSourceId: "bds-git") { id } }`
		if _, ok := args["clearCache"]; ok {
			query = `mutation($clearCache: String) { triggerBuild(buildSourceId: "bds-git", clearCache: $clearCache) { id } }`
		}
		res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(), VariableValues: args, RequestString: query})
		if len(res.Errors) > 0 {
			return false, res.Errors[0].Message
		}
		return true, ""
	}
	want := errUnknownClearCache.Error()
	for _, adapter := range []string{"GraphQL", "MCP"} {
		t.Run(adapter, func(t *testing.T) {
			ds := newFakeStore()
			ds.mintIDs = true
			svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
			if ok, message := build(t, svc, adapter, map[string]any{"clearCache": ""}); ok || message != want {
				t.Fatalf(`clearCache "" = ok %v %q, want %q`, ok, message, want)
			}
			if len(ds.byApp["bds-git"]) != 0 {
				t.Fatal(`clearCache "" built`)
			}
			if ok, message := build(t, svc, adapter, nil); !ok {
				t.Fatalf("omitted clearCache refused: %s", message)
			}
			if rows := ds.byApp["bds-git"]; len(rows) != 1 || rows[0].ClearCache {
				t.Fatalf("builds = %+v, want one keeping the cache", rows)
			}
		})
	}
}

// The deployMode refusal reads as REST's request gate words an enum
// parameter, with the pinned OpenAPI's values in its order, and the status
// refusal and the store name exactly Render's statuses.
func TestDeployEnumRefusalsNameRendersEnums(t *testing.T) {
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `json:"enum"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(openapi.RenderPublicAPI, &spec); err != nil {
		t.Fatal(err)
	}
	statuses := spec.Components.Schemas["deployStatus"].Enum
	modes := spec.Components.Schemas["DeployMode"].Enum
	if got, want := slices.Sorted(slices.Values(renderListedDeployStatuses)), slices.Sorted(slices.Values(statuses)); !slices.Equal(got, want) {
		t.Errorf("the status refusal names %v, Render's enum is %v", got, want)
	}
	if got, want := errUnknownDeployMode.Error(), "bad request: deployMode must be one of "+strings.Join(modes, "|"); got != want {
		t.Errorf("deployMode refusal = %q, want %q", got, want)
	}
	if got, want := slices.Sorted(slices.Values(store.DeployStatuses())), slices.Sorted(slices.Values(statuses)); !slices.Equal(got, want) {
		t.Errorf("store statuses %v, Render's %v", got, want)
	}
}
