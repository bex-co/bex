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
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderCreatesPassAnyNameButAnEmptyOne is Render's live read of its
// creates' names (2026-12-25 to 2026-12-28, w6/m1169, w6/426, w6/439, w6/465)
// through the composed server. Render refuses an empty name alone: one of
// spaces, a padded one, one of 300 characters and one with a tab each pass, and
// the refusal beside them answers, a datastore's region or environment and a
// service's disk. TestPGRenderNamesAreKeptAsTyped creates under such names, and
// TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords has the
// environment.
func TestRenderCreatesPassAnyNameButAnEmptyOne(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	cs := mcpSessionAs(t, srv, "client-1")
	const (
		mars     = "mars must be one of [frankfurt, ohio, oregon, singapore, virginia]"
		relayed  = "received response code 400: "
		database = "databaseName must start with a lowercase letter or underscore, contain only lowercase letters, digits, and underscores, and be at most 63 bytes"
		badFile  = "secretFiles[0].name: invalid secret file name: use letters, digits, '-', '_' and '.', at most 253 characters"
	)
	for _, name := range []string{" ", " padded ", strings.Repeat("a", 300), "a\tb\nc", "\x1b[31mred", "<b>bold</b>"} {
		create := func(fields string) string {
			quoted, _ := json.Marshal(name)
			return fmt.Sprintf(`{"name":%s,"ownerId":"tea-cli",%s}`, quoted, fields)
		}
		checkMCP := func(tool string, args, beside map[string]any, want string) {
			t.Helper()
			args = maps.Clone(args)
			maps.Copy(args, beside)
			args["name"] = name
			if isError, got := callResult(t, cs, tool, args); isError != (want != "") || (want != "" && got != want) {
				t.Errorf("%s %v = %q (isError %v), want %q", tool, args, got, isError, want)
			}
		}
		dryRun := map[string]any{"dryRun": true}

		checkRenderCreateRefusals(t, h, "/v1/postgres", []renderCreateRefusal{
			{body: create(`"plan":"free","version":"16","region":"mars"`), want: mars, source: readW6439},
			{body: create(`"plan":"free","version":"16","databaseName":"bad name!"`), want: database, source: bexRuleW6439},
		})
		for _, path := range []string{"/v1/key-value", "/v1/redis"} {
			checkRenderCreateRefusals(t, h, path, []renderCreateRefusal{
				{body: create(`"plan":"free","region":"mars"`), want: mars, source: readW6439},
			})
		}
		// The region, which the tools relay.
		checkMCP("create_postgres", map[string]any{"version": 16}, dryRun, "")
		checkMCP("create_postgres", map[string]any{"version": 16}, map[string]any{"region": "mars"}, relayed+mars)
		checkMCP("create_postgres", map[string]any{"version": 16}, map[string]any{"databaseName": "bad name!"}, "POSTGRES_IDENTIFIER_INVALID: "+database)
		checkMCP("create_key_value", map[string]any{}, dryRun, "")
		checkMCP("create_key_value", map[string]any{}, map[string]any{"region": "mars"}, relayed+mars)

		const service = `"type":"web_service","repo":"https://github.com/acme/app","serviceDetails":{"runtime":"docker","plan":"starter"`
		if w := do(t, h, http.MethodPost, "/v1/services", testToken, create(service+`},"dryRun":true`)); w.Code != http.StatusOK {
			t.Errorf("a dry run of a service named %q = %d %s, want 200", name, w.Code, strings.TrimSpace(w.Body.String()))
		}
		checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
			{body: create(service + `,"disk":{"name":"data","mountPath":"nope","sizeGB":10}}`), want: "MountPath must have leading slash: nope", source: readW6439},
		})
		for tool, creates := range map[string]map[string]any{
			"create_web_service": {"runtime": "docker"},
			"create_cron_job":    {"runtime": "docker", "schedule": "0 * * * *"},
			"create_static_site": {"buildCommand": ""},
		} {
			creates["repo"] = "https://github.com/acme/app"
			checkMCP(tool, creates, dryRun, "")
			checkMCP(tool, creates, map[string]any{"secretFiles": []any{map[string]any{"name": "a/b", "content": "x"}}}, "SECRET_FILE_INVALID: "+badFile)
		}
	}

	// GraphQL judges an empty name first, in bex's words, and passes the same
	// ones.
	const (
		region = "region must be one of: frankfurt, ohio, oregon, singapore, virginia"
		empty  = "name must not be empty"
	)
	checkGraphQLRefusals(t, h, map[string]string{
		`createDatabase(name: " ", version: "16", region: "mars")`:  region,
		`createDatabase(name: "", version: "16", region: "mars")`:   empty,
		`createKeyValue(name: " kv ", region: "mars")`:              region,
		`createKeyValue(name: "", region: "mars")`:                  empty,
		`createService(name: " ", image: "nginx:1", replicas: 101)`: "replicas must be 1-100",
		`createService(name: "", image: "nginx:1")`:                 empty,
	})

	// The refused calls and the dry runs created nothing.
	var databases appv1alpha1.DatabaseList
	var stores appv1alpha1.KeyValueList
	var services appv1alpha1.AppList
	if err := errors.Join(base.Client.List(context.Background(), &databases), base.Client.List(context.Background(), &stores),
		base.Client.List(context.Background(), &services)); err != nil {
		t.Fatal(err)
	}
	if n := len(databases.Items) + len(stores.Items) + len(services.Items); n != 0 {
		t.Fatalf("the refused calls left %d resources", n)
	}
}
