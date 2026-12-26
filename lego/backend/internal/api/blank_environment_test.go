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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	blankCreate = "environmentId must name an environment; leave it out to create it in none"
	blankMove   = "environmentId must name an environment; leave it out to take the group out of its environment"
	blankClone  = "environmentId must name an environment; leave it out to clone into none"
)

// blankEnvironmentCalls are the GraphQL and MCP writes with an optional
// environmentId, and bex's own REST one. {evg} is an environment group that is
// in an environment, {env} is `, environmentId: $v` when the argument is sent. A
// service is previewed: this harness keeps no service rows. Not here: a recovery,
// which needs a window (postgres' TestRecoverRefusesABlankEnvironment), and a
// sandbox group's move (sandbox' TestSetGroupEnvironmentRefusesABlankOne).
var blankEnvironmentCalls = []struct {
	refusal string
	gql     string // a mutation's fields
	tool    string // or an MCP tool
	path    string // or a REST POST
	args    string // the tool's arguments, or the body
}{
	{refusal: blankCreate, gql: `createService(name: "g-web", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", dryRun: true{env}) { id }`},
	{refusal: blankCreate, gql: `createDatabase(name: "g-db", plan: "free"{env}) { id }`},
	{refusal: blankCreate, gql: `createKeyValue(name: "g-kv", plan: "free"{env}) { id }`},
	{refusal: blankCreate, gql: `createEnvGroup(name: "g-evg"{env}) { id }`},
	{refusal: blankClone, gql: `cloneEnvGroup(id: "{evg}", name: "g-clone"{env}) { id }`},
	{refusal: blankCreate, gql: `createSandboxGroup(name: "g-sbg"{env}) { id }`},
	{refusal: blankCreate, tool: "create_web_service", args: `{"name":"m-web","image":"traefik/whoami:v1.10","runtime":"image","plan":"free","dryRun":true}`},
	{refusal: blankCreate, tool: "create_static_site", args: `{"name":"m-site","repo":"https://github.com/acme/site","buildCommand":"","publishPath":"dist","dryRun":true}`},
	{refusal: blankCreate, tool: "create_cron_job", args: `{"name":"m-cron","image":"traefik/whoami:v1.10","runtime":"image","plan":"starter","schedule":"0 * * * *","command":"echo hi","dryRun":true}`},
	{refusal: blankCreate, tool: "create_postgres", args: `{"name":"m-db","plan":"basic-256mb","version":16}`},
	{refusal: blankCreate, tool: "create_key_value", args: `{"name":"m-kv","plan":"starter"}`},
	{refusal: blankCreate, tool: "create_env_group", args: `{"name":"m-evg"}`},
	{refusal: blankClone, tool: "clone_env_group", args: `{"id":"{evg}","name":"m-clone"}`},
	{refusal: blankMove, tool: "move_env_group", args: `{"id":"{evg}"}`},
	{refusal: blankCreate, tool: "create_sandbox_group", args: `{"name":"m-sbg"}`},
	{refusal: blankClone, path: "/v1/env-groups/{evg}/clone", args: `{"name":"r-clone"}`},
}

// resources is every resource of the harness's workspace that has an
// environment, with the one it is in.
func (c *contractHarness) resources() map[string]string {
	c.t.Helper()
	out := map[string]string{}
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var stores appv1alpha1.KeyValueList
	for _, err := range []error{
		c.base.Client.List(context.Background(), &apps),
		c.base.Client.List(context.Background(), &databases),
		c.base.Client.List(context.Background(), &stores),
	} {
		if err != nil {
			c.t.Fatal(err)
		}
	}
	for _, a := range apps.Items {
		out[a.Name] = ""
	}
	for _, d := range databases.Items {
		out[d.Name] = ""
	}
	for _, kv := range stores.Items {
		out[kv.Name] = ""
	}
	var groups []struct {
		EnvGroup struct{ ID, EnvironmentID string } `json:"envGroup"`
	}
	if rec := do(c.t, c.h, http.MethodGet, "/v1/env-groups?limit=100", testToken, ""); json.Unmarshal(rec.Body.Bytes(), &groups) != nil {
		c.t.Fatalf("list groups = %d %s", rec.Code, rec.Body)
	}
	for _, g := range groups {
		out[g.EnvGroup.ID] = g.EnvGroup.EnvironmentID
	}
	for id, g := range c.sandboxes.groups {
		out[id] = g.EnvironmentID
	}
	return out
}

// groupInEnvironment makes an environment group in the harness's environment.
func groupInEnvironment(c *contractHarness) string {
	c.t.Helper()
	rec := do(c.t, c.h, http.MethodPost, "/v1/env-groups", testToken,
		fmt.Sprintf(`{"name":%q,"ownerId":"tea-cli","environmentId":%q}`, ids.New(ids.EnvGroup), c.fixtureID(kindEnvironment)))
	var group struct{ ID, EnvironmentID string }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &group) != nil || group.EnvironmentID == "" {
		c.t.Fatalf("create group = %d %s", rec.Code, rec.Body)
	}
	return group.ID
}

// w34-routine/618: a caller whose variable is empty sends environmentId "".
// Read as left out, it made the resource outside the environment it was meant
// for, or took a group out of its own, and was answered as done.
func TestABlankEnvironmentIsRefused(t *testing.T) {
	c := newContractHarness(t)
	for _, call := range blankEnvironmentCalls {
		t.Run(call.gql+call.tool+call.path, func(t *testing.T) {
			fill := strings.NewReplacer("{evg}", groupInEnvironment(c))
			send := func(sent map[string]any) contractOutcome {
				if call.gql != "" {
					argument := ""
					if sent != nil {
						argument = ", environmentId: $v"
					}
					fields := strings.ReplaceAll(fill.Replace(call.gql), "{env}", argument)
					if sent == nil {
						return c.gql("mutation { "+fields+" }", nil)
					}
					return c.gql("mutation($v: String) { "+fields+" }", map[string]any{"v": sent["environmentId"]})
				}
				args := map[string]any{}
				if err := json.Unmarshal([]byte(fill.Replace(call.args)), &args); err != nil {
					t.Fatal(err)
				}
				maps.Copy(args, sent)
				if call.path != "" {
					return c.rest(http.MethodPost, fill.Replace(call.path), args)
				}
				return c.tool(call.tool, args)
			}
			before := c.resources()
			for _, blank := range []string{"", "   "} {
				if got := send(map[string]any{"environmentId": blank}); !got.refused || !strings.Contains(got.detail, call.refusal) {
					t.Errorf("environmentId %q = %+v, want %q", blank, got, call.refusal)
				}
			}
			if after := c.resources(); !maps.Equal(before, after) {
				t.Errorf("a refused call wrote: %v, was %v", after, before)
			}
			if got := send(nil); got.refused {
				t.Errorf("without environmentId: %s", got.detail)
			}
			if preview := strings.Contains(call.gql+call.args, "dryRun"); maps.Equal(before, c.resources()) != preview {
				t.Errorf("without environmentId the workspace holds %v, was %v", c.resources(), before)
			}
		})
	}
}

// moveEnvGroup requires environmentId, so there "" is how a caller, the
// dashboard included, takes a group out of its environment. REST's twin reads
// it the same way.
func TestAnEmptyEnvironmentStillTakesAGroupOutOnGraphQLAndREST(t *testing.T) {
	c := newContractHarness(t)
	for name, move := range map[string]func(id string) contractOutcome{
		"GraphQL": func(id string) contractOutcome {
			return c.gql(`mutation { moveEnvGroup(id: "`+id+`", environmentId: "") { id } }`, nil)
		},
		"REST": func(id string) contractOutcome {
			return c.rest(http.MethodPatch, "/v1/env-groups/"+id+"/environment", map[string]any{"environmentId": ""})
		},
	} {
		t.Run(name, func(t *testing.T) {
			id := groupInEnvironment(c)
			if got := move(id); got.refused {
				t.Fatalf("refused: %s", got.detail)
			}
			if in := c.resources()[id]; in != "" {
				t.Errorf("the group is still in %s", in)
			}
		})
	}
}
