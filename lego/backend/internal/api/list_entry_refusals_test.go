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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// listEntryHarness is the contract harness with a Postgres that has a read
// replica, an image service and a static site, and with a service, a Postgres
// that has a replica, a Key Value and an environment group of a workspace the
// caller is not in.
type listEntryHarness struct {
	*contractHarness
	web, site, postgres, replica                                      string
	foreignService, foreignPostgres, foreignKeyValue, foreignEnvGroup string
}

func newListEntryHarness(t *testing.T) *listEntryHarness {
	t.Helper()
	c := newContractHarness(t)
	c.anyStatus = true
	ctx := context.Background()
	// An environment's membership is a person's to change: the API key is
	// attributed to one.
	c.base.KeyCreators = attributedKeys{}
	c.base.Workspace.(fakeWorkspace)["alice"] = "tea-cli"
	h := &listEntryHarness{
		contractHarness: c, web: ids.New(ids.Service), site: ids.New(ids.Service), postgres: ids.New(ids.Postgres),
		foreignService: ids.New(ids.Service), foreignPostgres: ids.New(ids.Postgres), foreignKeyValue: ids.New(ids.KeyValue),
	}
	h.replica = core.ReadReplicaID(h.postgres, "r1")
	database := func(id, tenant string) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant, core.LabelWorkspace: tenant}},
			Spec: appv1alpha1.DatabaseSpec{Name: "db-" + tenant, Plan: "basic-1gb", StorageGB: 15, Version: "17",
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "r1"}}},
		}
	}
	service := func(id, tenant string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		a := sampleApp(id)
		a.Labels = map[string]string{core.LabelAppID: id, core.LabelServiceName: id, core.LabelTenant: tenant}
		a.Spec = spec
		return a
	}
	for _, obj := range []client.Object{
		service(h.web, "tea-cli", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "free"}),
		service(h.site, "tea-cli", appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site", PublishPath: "dist"}),
		service(h.foreignService, "tea-other", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1"}),
		database(h.postgres, "tea-cli"),
		database(h.foreignPostgres, "tea-other"),
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: h.foreignKeyValue, Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-other"}},
			Spec: appv1alpha1.KeyValueSpec{Name: "theirs", Plan: "starter"}},
	} {
		if err := c.base.Client.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
	}
	members := c.base.Workspace.(fakeWorkspace)
	members["client-1"] = "tea-other"
	rec := do(t, c.h, "POST", "/v1/env-groups", testToken, `{"name":"theirs","ownerId":"tea-other","envVars":[]}`)
	members["client-1"] = "tea-cli"
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.ID == "" {
		t.Fatalf("create the other workspace's env group = %d %s", rec.Code, rec.Body)
	}
	h.foreignEnvGroup = made.ID
	return h
}

// surfaces sends one call as REST, GraphQL and MCP take it, each naming the
// workspace it acts in where it can.
type surfaces map[string]func() contractOutcome

func quotedList(list []string) string {
	out, _ := json.Marshal(list)
	return string(out)
}

func (h *listEntryHarness) generate(list string, entries ...string) surfaces {
	return surfaces{
		"REST": func() contractOutcome {
			return h.rest("POST", "/v1/blueprints/generate", map[string]any{"ownerId": "tea-cli", list: entries})
		},
		"GraphQL": func() contractOutcome {
			return h.gql(fmt.Sprintf(`{ generateBlueprint(ownerId:"tea-cli", %s:%s) { manifest } }`, list, quotedList(entries)), nil)
		},
		"MCP": func() contractOutcome {
			return h.tool("generate_blueprint", map[string]any{"workspaceId": "tea-cli", list: entries})
		},
	}
}

func (h *listEntryHarness) createBuildSource(runtime string, services ...string) surfaces {
	git := map[string]any{"repoUrl": "https://github.com/acme/mono", "branch": "main", "runtime": runtime}
	body := map[string]any{"name": "Shared", "ownerId": "tea-cli", "git": git, "serviceIds": services}
	return surfaces{
		"REST": func() contractOutcome { return h.rest("POST", "/v1/build-sources", body) },
		"GraphQL": func() contractOutcome {
			return h.gql(fmt.Sprintf(`mutation { createBuildSource(ownerId:"tea-cli", name:"Shared", git:{repoUrl:"https://github.com/acme/mono", branch:"main", runtime:%q}, serviceIds:%s) { id } }`, runtime, quotedList(services)), nil)
		},
		"MCP": func() contractOutcome {
			return h.tool("create_build_source", map[string]any{"name": "Shared", "git": git, "serviceIds": services})
		},
	}
}

func (h *listEntryHarness) setEnvironmentDatabases(databases ...string) surfaces {
	id := h.fixtureID(kindEnvironment)
	return surfaces{
		"REST": func() contractOutcome {
			return h.rest("PUT", "/v1/environments/"+id+"/database-links", map[string]any{"databaseIds": databases})
		},
		"GraphQL": func() contractOutcome {
			return h.gql(fmt.Sprintf(`mutation { setEnvironmentDatabases(id:%q, databaseIds:%s) { id } }`, id, quotedList(databases)), nil)
		},
		"MCP": func() contractOutcome {
			return h.tool("update_environment", map[string]any{"id": id, "databaseIds": databases})
		},
	}
}

func (h *listEntryHarness) setProjectDatabases(databases ...string) surfaces {
	id := h.fixtureID(kindProject)
	return surfaces{
		"REST": func() contractOutcome {
			return h.rest("PUT", "/v1/projects/"+id+"/database-links", map[string]any{"databaseIds": databases})
		},
		"GraphQL": func() contractOutcome {
			return h.gql(fmt.Sprintf(`mutation { setProjectDatabases(id:%q, databaseIds:%s) { id } }`, id, quotedList(databases)), nil)
		},
		"MCP": func() contractOutcome {
			return h.tool("update_project", map[string]any{"id": id, "databaseIds": databases})
		},
	}
}

// environmentResources is Render's own write, which takes every kind in one
// list: an add on REST and GraphQL, and a removal on REST.
func (h *listEntryHarness) environmentResources(resources ...string) surfaces {
	id := h.fixtureID(kindEnvironment)
	return surfaces{
		"REST add": func() contractOutcome {
			return h.rest("POST", "/v1/environments/"+id+"/resources", map[string]any{"resourceIds": resources})
		},
		"REST remove": func() contractOutcome {
			return h.rest("DELETE", "/v1/environments/"+id+"/resources?resourceIds="+strings.Join(resources, "&resourceIds="), nil)
		},
		"GraphQL add": func() contractOutcome {
			return h.gql(fmt.Sprintf(`mutation { moveEnvironmentResources(environmentId:%q, resourceIds:%s) { id } }`, id, quotedList(resources)), nil)
		},
	}
}

// Every list of ids names the entry it refuses, on REST, GraphQL and MCP. An
// id that names nothing and one of a workspace the caller is not in read the
// same, and a read replica of the caller's own Postgres, which the list tools
// return beside its primary, is answered with the primary's id
// (w34-routine/629).
func TestIDListRefusalsNameTheEntry(t *testing.T) {
	h := newListEntryHarness(t)
	unknownService, unknownPostgres := ids.New(ids.Service), ids.New(ids.Postgres)
	missingReplica := core.ReadReplicaID(h.postgres, "gone")
	foreignReplica := core.ReadReplicaID(h.foreignPostgres, "r1")
	const notFound, badRequest, forbidden = "NOT_FOUND", "", "FORBIDDEN"
	primaryOnly := func(entry string) string {
		return fmt.Sprintf("%s: this operation applies to the primary Postgres instance %q, not read replica %q; address primaryPostgresID %q instead",
			entry, h.postgres, h.replica, h.postgres)
	}
	outside := func(entry string) string { return "forbidden: " + entry + ` does not belong to workspace "tea-cli"` }
	const (
		notAResource = "bad request: resourceIds[1] is not a service, Postgres, Key Value, environment group or sandbox group id"
	)

	for _, tc := range []struct {
		name string
		send surfaces
		code string
		want string
	}{
		{"export unknown service", h.generate("serviceIds", h.web, unknownService), notFound, "serviceIds[1]: service not found"},
		{"export foreign service", h.generate("serviceIds", h.web, h.foreignService), notFound, "serviceIds[1]: service not found"},
		{"export unknown Postgres", h.generate("postgresIds", h.postgres, unknownPostgres), notFound, "postgresIds[1]: Postgres not found"},
		{"export foreign Postgres", h.generate("postgresIds", h.postgres, h.foreignPostgres), notFound, "postgresIds[1]: Postgres not found"},
		{"export undeclared replica", h.generate("postgresIds", h.postgres, missingReplica), notFound, "postgresIds[1]: Postgres not found"},
		{"export foreign replica", h.generate("postgresIds", h.postgres, foreignReplica), notFound, "postgresIds[1]: Postgres not found"},
		{"export replica alone", h.generate("postgresIds", h.replica), postgres.PostgresReplicaPrimaryOnlyCode, primaryOnly("postgresIds[0]")},
		{"export unknown Key Value", h.generate("keyValueIds", contractKeyValueID, ids.New(ids.KeyValue)), notFound, "keyValueIds[1]: Key Value not found"},
		{"export foreign Key Value", h.generate("keyValueIds", contractKeyValueID, h.foreignKeyValue), notFound, "keyValueIds[1]: Key Value not found"},
		{"export unknown env group", h.generate("envGroupIds", h.envGroup(), ids.New(ids.EnvGroup)), notFound, "envGroupIds[1]: env group not found"},

		{"export foreign env group", h.generate("envGroupIds", h.envGroup(), h.foreignEnvGroup), notFound, "envGroupIds[1]: env group not found"},

		{"build source unknown service", h.createBuildSource("docker", h.web, unknownService), notFound, "serviceIds[1]: service not found"},
		{"build source foreign service", h.createBuildSource("docker", h.web, h.foreignService), notFound, "serviceIds[1]: service not found"},
		{"build source static site", h.createBuildSource("docker", h.web, h.site), badRequest, "bad request: serviceIds[1]: a static_site cannot build from a build source"},
		{"build source start command", h.createBuildSource("node", h.web), "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
			"serviceIds[0]: build source being created builds with a native runtime, so the service needs a startCommand"},

		{"environment replica", h.setEnvironmentDatabases(h.postgres, h.replica), postgres.PostgresReplicaPrimaryOnlyCode, primaryOnly("databaseIds[1]")},
		{"environment unknown Postgres", h.setEnvironmentDatabases(h.postgres, unknownPostgres), forbidden, outside("databaseIds[1]")},
		{"environment foreign Postgres", h.setEnvironmentDatabases(h.postgres, h.foreignPostgres), forbidden, outside("databaseIds[1]")},
		{"environment undeclared replica", h.setEnvironmentDatabases(h.postgres, missingReplica), forbidden, outside("databaseIds[1]")},
		{"environment foreign replica", h.setEnvironmentDatabases(h.postgres, foreignReplica), forbidden, outside("databaseIds[1]")},

		{"project replica", h.setProjectDatabases(h.replica), postgres.PostgresReplicaPrimaryOnlyCode, primaryOnly("databaseIds[0]")},
		{"project unknown Postgres", h.setProjectDatabases(unknownPostgres), forbidden, outside("databaseIds[0]")},
		{"project foreign Postgres", h.setProjectDatabases(h.foreignPostgres), forbidden, outside("databaseIds[0]")},
		{"project undeclared replica", h.setProjectDatabases(missingReplica), forbidden, outside("databaseIds[0]")},
		{"project foreign replica", h.setProjectDatabases(foreignReplica), forbidden, outside("databaseIds[0]")},

		{"environment resources replica", h.environmentResources(h.postgres, h.replica), postgres.PostgresReplicaPrimaryOnlyCode, primaryOnly("resourceIds[1]")},
		{"environment resources undeclared replica", h.environmentResources(h.postgres, missingReplica), badRequest, notAResource},
		{"environment resources foreign replica", h.environmentResources(h.postgres, foreignReplica), badRequest, notAResource},
	} {
		for surface, send := range tc.send {
			t.Run(tc.name+"/"+surface, func(t *testing.T) {
				h.t = t
				got := send()
				text := got.detail
				var body struct {
					Message string `json:"message"`
				}
				if json.Unmarshal([]byte(got.raw), &body) == nil && body.Message != "" {
					text = body.Message
				}
				if surface == "MCP" && tc.code != "" {
					var ok bool
					if text, ok = strings.CutPrefix(text, tc.code+": "); !ok {
						t.Errorf("answered %q, want it to lead with %s", text, tc.code)
					}
				}
				if !got.refused || text != tc.want {
					t.Errorf("refused %t %q, want %q", got.refused, text, tc.want)
				}
				if surface == "GraphQL" && tc.code != "" && got.code != tc.code {
					t.Errorf("extensions.code = %q, want %q: %s", got.code, tc.code, got.raw)
				}
				if tc.code == postgres.PostgresReplicaPrimaryOnlyCode && surface != "MCP" && !strings.Contains(got.raw, `"primaryPostgresID":"`+h.postgres+`"`) {
					t.Errorf("the refusal carries no primaryPostgresID param: %s", got.raw)
				}
			})
		}
	}
}

// A read replica selected beside its primary, before or after it, exports with
// it: the primary's one entry declares the replica (w34-routine/629).
func TestGenerateBlueprintExportsAReplicaWithItsPrimary(t *testing.T) {
	h := newListEntryHarness(t)
	export := func(list ...string) string {
		t.Helper()
		rec := do(t, h.h, "POST", "/v1/blueprints/generate", testToken, `{"ownerId":"tea-cli","postgresIds":`+quotedList(list)+`}`)
		var out apps.GenerateBlueprintResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("export of %v = %d %s", list, rec.Code, rec.Body)
		}
		return out.Manifest
	}
	want := export(h.postgres)
	if !strings.Contains(want, "readReplicas:") || strings.Count(want, "name: r1") != 1 {
		t.Fatalf("the primary's export does not declare its replica once:\n%s", want)
	}
	for _, list := range [][]string{{h.postgres, h.replica}, {h.replica, h.postgres, h.replica}} {
		if got := export(list...); got != want {
			t.Errorf("export of %v:\n%s\nwant the primary's own export:\n%s", list, got, want)
		}
		for surface, send := range h.generate("postgresIds", list...) {
			if got := send(); got.refused {
				t.Errorf("%s export of %v refused: %s", surface, list, got.raw)
			}
		}
	}
}

// An export that names no workspace answers an id of one the caller is not in
// 403, as every by-id read does (ADR072 § By-id resolution matrix). It names
// the entry too, and says nothing of whether that Postgres has the replica.
func TestGenerateBlueprintNamesAForeignEntryWithNoWorkspaceNamed(t *testing.T) {
	h := newListEntryHarness(t)
	for _, id := range []string{h.foreignPostgres, core.ReadReplicaID(h.foreignPostgres, "r1"), core.ReadReplicaID(h.foreignPostgres, "gone")} {
		got := h.tool("generate_blueprint", map[string]any{"postgresIds": []string{h.postgres, id}})
		if want := "FORBIDDEN: postgresIds[1]: forbidden"; got.detail != want {
			t.Errorf("export of %s = %q, want %q", id, got.detail, want)
		}
	}
}
