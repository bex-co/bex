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

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3/m748: PostgreSQL 19 as Render offers it since 2026-12-02. A new database
// may name it on every surface ("Major versions 13 through 19 are available
// for all new instances"), a create that names no version still gets 18
// ("defaults to 18"), and no existing database is upgraded to it in place
// ("Until Render supports in-place upgrades to PostgreSQL 19, you can move an
// existing database to version 19 by migrating to a new instance").

// TestPostgres19IsCreatedOnEverySurface: REST, GraphQL and MCP each create a
// database on 19 and answer that version, real and dry-run.
func TestPostgres19IsCreatedOnEverySurface(t *testing.T) {
	svc, cl := newService()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	stored := func(t *testing.T, id any) {
		t.Helper()
		name, _ := id.(string)
		if name == "" {
			t.Fatalf("the create answered no id: %v", id)
		}
		if got := getDatabase(t, cl, name).Spec.Version; got != "19" {
			t.Errorf("spec.version = %q, want 19", got)
		}
	}
	t.Run("REST", func(t *testing.T) {
		rec := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"rest-19","plan":"basic-256mb","version":"19"}`)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusCreated || body["version"] != "19" {
			t.Fatalf("POST /v1/postgres version 19 = %d %s", rec.Code, rec.Body.String())
		}
		stored(t, body["id"])
		dry := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"rest-19-dry","plan":"basic-256mb","version":"19","dryRun":true}`)
		if dry.Code >= 300 || !strings.Contains(dry.Body.String(), `"version":"19"`) {
			t.Fatalf("dry-run create on 19 = %d %s", dry.Code, dry.Body.String())
		}
	})
	t.Run("GraphQL", func(t *testing.T) {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			RequestString: `mutation { createDatabase(name:"gql-19", plan:"basic-256mb", version:"19") { id version } }`})
		if len(res.Errors) != 0 {
			t.Fatalf("createDatabase version 19: %+v", res.Errors)
		}
		got := res.Data.(map[string]any)["createDatabase"].(map[string]any)
		if got["version"] != "19" {
			t.Fatalf("createDatabase answered version %v, want 19", got["version"])
		}
		stored(t, got["id"])
	})
	t.Run("MCP", func(t *testing.T) {
		// Render's MCP server sends the version as a number; a string works too.
		for name, version := range map[string]any{"mcp-19-number": 19, "mcp-19-string": "19"} {
			got := call("create_postgres", map[string]any{"name": name, "plan": "basic-256mb", "version": version})
			if got["version"] != "19" {
				t.Fatalf("create_postgres version %v answered %v, want 19", version, got["version"])
			}
			stored(t, got["id"])
		}
	})
}

// Test18StaysTheDefaultNow19IsOffered: the default is 18, by value, on every
// surface. The newest supported major is no longer the default, so a test
// that compares against the constant alone would not notice the default
// moving to 19.
func Test18StaysTheDefaultNow19IsOffered(t *testing.T) {
	if got := supportedPostgresVersions[len(supportedPostgresVersions)-1]; got != "19" {
		t.Fatalf("the newest supported major is %s, want 19", got)
	}
	svc, cl := newService()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	rec := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"rest-default","plan":"basic-256mb"}`)
	var rest map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &rest)
	if rec.Code != http.StatusCreated || rest["version"] != "18" {
		t.Fatalf("REST create with no version = %d %s, want version 18", rec.Code, rec.Body.String())
	}
	if got := getDatabase(t, cl, rest["id"].(string)).Spec.Version; got != "18" {
		t.Errorf("REST create with no version stored %q, want 18", got)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString: `mutation { createDatabase(name:"gql-default", plan:"basic-256mb") { id version versionUpgradeAvailable } }`})
	if len(res.Errors) != 0 {
		t.Fatalf("createDatabase with no version: %+v", res.Errors)
	}
	gql := res.Data.(map[string]any)["createDatabase"].(map[string]any)
	if gql["version"] != "18" {
		t.Errorf("GraphQL create with no version answered %v, want 18", gql["version"])
	}

	if got := call("create_postgres", map[string]any{"name": "mcp-default", "plan": "basic-256mb"}); got["version"] != "18" {
		t.Errorf("MCP create with no version answered %v, want 18", got["version"])
	}
}

// TestInPlaceUpgradeTo19IsRefusedOnEverySurface: REST PATCH, GraphQL
// updateDatabaseVersion and upgradeDatabase, and MCP update_postgres answer
// one code and one sentence, which names 19, the running version and
// "migrating to a new instance", real and dry-run, and write nothing.
func TestInPlaceUpgradeTo19IsRefusedOnEverySurface(t *testing.T) {
	ctx := context.Background()
	const name = "stay-on-18"
	for _, current := range []string{"16", "18"} {
		want := UpgradeBeyondInPlaceMessage(current, "19")
		for _, part := range []string{"PostgreSQL " + current, "19", "PostgreSQL 18", "migrating to a new instance"} {
			if !strings.Contains(want, part) {
				t.Fatalf("the sentence %q does not name %q", want, part)
			}
		}
		fixture := func() (*Service, client.Client, int64) {
			svc, cl := newService(versionDatabase(name, "free", current, false))
			return svc, cl, getDatabase(t, cl, name).Generation
		}
		unchanged := func(t *testing.T, cl client.Client, generation int64) {
			t.Helper()
			got := getDatabase(t, cl, name)
			if got.Spec.Version != current || got.Generation != generation || got.Annotations[annotationUpgradeRun] != "" {
				t.Errorf("the refusal wrote: spec.version=%q generation=%d (was %d) run=%q",
					got.Spec.Version, got.Generation, generation, got.Annotations[annotationUpgradeRun])
			}
		}

		for _, body := range []string{`{"version":"19"}`, `{"version":"19","dryRun":true}`} {
			t.Run(fmt.Sprintf("from %s REST %s", current, body), func(t *testing.T) {
				svc, cl, generation := fixture()
				rec := serveREST(svc, http.MethodPatch, "/v1/postgres/"+name, body)
				var resp map[string]any
				_ = json.Unmarshal(rec.Body.Bytes(), &resp)
				if rec.Code != http.StatusBadRequest || resp["code"] != PostgresUpgradeTargetUnsupportedCode || resp["message"] != want {
					t.Fatalf("PATCH %s = %d %s, want 400 %s %q", body, rec.Code, rec.Body.String(), PostgresUpgradeTargetUnsupportedCode, want)
				}
				unchanged(t, cl, generation)
			})
		}

		for _, mutation := range []string{
			`mutation { updateDatabaseVersion(id:"stay-on-18", version:"19") { id version } }`,
			`mutation { upgradeDatabase(id:"stay-on-18", newVersion:"19") { id version } }`,
		} {
			t.Run(fmt.Sprintf("from %s GraphQL %s", current, strings.Fields(mutation)[2]), func(t *testing.T) {
				svc, cl, generation := fixture()
				schema, err := pgGQLSchema(svc)
				if err != nil {
					t.Fatal(err)
				}
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: mutation})
				if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != PostgresUpgradeTargetUnsupportedCode || res.Errors[0].Message != want {
					t.Fatalf("errors = %+v, want %s %q", res.Errors, PostgresUpgradeTargetUnsupportedCode, want)
				}
				details := res.Errors[0].Extensions
				if details["currentVersion"] != current || details["targetVersion"] != "19" || details["maximumTargetVersion"] != "18" {
					t.Errorf("details = %v, want the running version, the target 19 and the ceiling 18", details)
				}
				unchanged(t, cl, generation)
			})
		}

		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("from %s MCP dryRun=%v", current, dryRun), func(t *testing.T) {
				svc, cl, generation := fixture()
				session, cleanup := pgMCPSession(t, svc)
				defer cleanup()
				result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_postgres",
					Arguments: map[string]any{"postgresId": name, "version": "19", "dryRun": dryRun}})
				if err != nil || !result.IsError {
					t.Fatalf("update_postgres version 19: err=%v result=%+v, want a tool error", err, result)
				}
				text, _ := result.Content[0].(*mcp.TextContent)
				if text == nil || !strings.Contains(text.Text, PostgresUpgradeTargetUnsupportedCode) || !strings.Contains(text.Text, want) {
					t.Fatalf("tool error = %+v, want %s %q", result.Content, PostgresUpgradeTargetUnsupportedCode, want)
				}
				unchanged(t, cl, generation)
			})
		}
	}
}

// TestInPlaceUpgradeStillReaches18: the ceiling is the default major, so the
// upgrades Render offers keep working, and the dashboard's one target stays
// 18 for every database, a 19 one included.
func TestInPlaceUpgradeStillReaches18(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(versionDatabase("to-18", "free", "17", false))
	if _, err := svc.SetVersion(ctx, "to-18", "18"); err != nil {
		t.Fatalf("17 to 18: %v", err)
	}
	if got := getDatabase(t, cl, "to-18").Spec.Version; got != "18" {
		t.Errorf("spec.version = %q, want 18", got)
	}
	if InPlaceUpgradeTarget() != "18" {
		t.Errorf("the in-place target is %s, want 18", InPlaceUpgradeTarget())
	}
	for _, version := range []string{"16", "18", "19"} {
		if got := svc.view(versionDatabase("db", "basic-1gb", version, true)).VersionUpgradeAvailable; got != "18" {
			t.Errorf("a PostgreSQL %s database's versionUpgradeAvailable = %q, want 18", version, got)
		}
	}
	// A version bex does not offer is still refused by name, with the list a
	// tenant can choose from now ending at 19.
	if !strings.Contains(UnsupportedVersionMessage("20"), "13|14|15|16|17|18|19") {
		t.Errorf("the unknown-version sentence %q does not list 13 through 19", UnsupportedVersionMessage("20"))
	}
}

// A copy of a 19 database is a 19 database: recover-to-new follows the
// source's major when the request names none, as it does for every other.
func TestRecoverToNewOfA19DatabaseStaysOn19(t *testing.T) {
	svc, cl := newServicePostgresResources()
	seedDatabaseSpec(t, cl, "src-19", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "19"}, true)
	seedBarmanRecoveryWindow(t, cl, "src-19", "2026-12-01T00:00:00Z", "2026-12-03T00:00:00Z")
	ctx := context.Background()
	v, err := svc.Recover(ctx, "src-19", RecoverRequest{Name: "copy-19", TargetTime: new("2026-12-02T10:00:00Z")})
	if err != nil {
		t.Fatalf("Recover => %v", err)
	}
	if v.Version != "19" || getDatabase(t, cl, v.ID).Spec.Version != "19" {
		t.Fatalf("the copy of a 19 database is on %q (spec %q), want 19", v.Version, getDatabase(t, cl, v.ID).Spec.Version)
	}
}
