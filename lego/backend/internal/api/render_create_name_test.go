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
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderCreatesJudgeANameOnlyBexRefusesLast is Render's live read of its
// creates' names (2026-12-25 to 2026-12-27, w6/m1169, w6/426, w6/439, on
// bodies it refuses before it writes) through the composed server. Render
// refuses an empty name alone: one of spaces, a padded one, one of 300
// characters and one with a tab each pass, and the refusal beside them
// answers, a datastore's region or environment and a service's disk. bex
// refuses such a name in its own words, after every other argument, on REST,
// GraphQL and MCP. A padded service name is no refusal: bex trims it.
// TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords has the
// environment.
func TestRenderCreatesJudgeANameOnlyBexRefusesLast(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	cs := mcpSessionAs(t, srv, "client-1")
	checkMCP := func(tool, name string, args, beside map[string]any, want string) {
		t.Helper()
		args = maps.Clone(args)
		maps.Copy(args, beside)
		args["name"] = name
		if isError, got := callResult(t, cs, tool, args); !isError || got != want {
			t.Errorf("%s %v = %q (isError %v), want %q", tool, args, got, isError, want)
		}
	}
	const (
		spaces   = "name must be a non-empty label without leading or trailing spaces"
		mars     = "mars must be one of [frankfurt, ohio, oregon, singapore, virginia]"
		relayed  = "received response code 400: "
		database = "databaseName must start with a lowercase letter or underscore, contain only lowercase letters, digits, and underscores, and be at most 63 bytes"
		badFile  = "secretFiles[0].name: invalid secret file name: use letters, digits, '-', '_' and '.', at most 253 characters"
	)
	for _, refused := range []struct {
		name, want, code string
		datastoresOnly   bool
	}{
		{name: " ", want: spaces, code: "RESOURCE_NAME_INVALID"},
		{name: " padded ", want: spaces, code: "RESOURCE_NAME_INVALID", datastoresOnly: true},
		{name: strings.Repeat("a", 101), want: "name must be at most 100 Unicode code points", code: "DISPLAY_NAME_TOO_LONG"},
		{name: "a\tb", want: "name must not contain control characters or line separators", code: "DISPLAY_NAME_CONTROL_CHARACTER"},
	} {
		mcpWant := refused.code + ": " + refused.want
		create := func(fields string) string {
			return fmt.Sprintf(`{"name":%q,"ownerId":"tea-cli",%s}`, refused.name, fields)
		}
		checkRenderCreateRefusals(t, h, "/v1/postgres", []renderCreateRefusal{
			{body: create(`"plan":"free","version":"16"`), want: refused.want, source: bexRuleW6439},
			{body: create(`"plan":"free","version":"16","dryRun":true`), want: refused.want, source: bexRuleW6439},
			{body: create(`"plan":"free","version":"16","region":"mars"`), want: mars, source: readW6439},
			{body: create(`"plan":"free","version":"16","databaseName":"bad name!"`), want: database, source: bexRuleW6439},
		})
		for _, path := range []string{"/v1/key-value", "/v1/redis"} {
			checkRenderCreateRefusals(t, h, path, []renderCreateRefusal{
				{body: create(`"plan":"free"`), want: refused.want, source: bexRuleW6439},
				{body: create(`"plan":"free","dryRun":true`), want: refused.want, source: bexRuleW6439},
				{body: create(`"plan":"free","region":"mars"`), want: mars, source: readW6439},
			})
		}
		// The region, which the tools relay.
		postgres := map[string]any{"version": 16}
		checkMCP("create_postgres", refused.name, postgres, nil, mcpWant)
		checkMCP("create_postgres", refused.name, postgres, map[string]any{"region": "mars"}, relayed+mars)
		checkMCP("create_postgres", refused.name, postgres, map[string]any{"databaseName": "bad name!"}, "POSTGRES_IDENTIFIER_INVALID: "+database)
		checkMCP("create_key_value", refused.name, map[string]any{}, nil, mcpWant)
		checkMCP("create_key_value", refused.name, map[string]any{}, map[string]any{"region": "mars"}, relayed+mars)
		if refused.datastoresOnly {
			continue
		}

		const service = `"type":"web_service","repo":"https://github.com/acme/app","serviceDetails":{"runtime":"docker","plan":"starter"`
		checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
			{body: create(service + `}`), want: refused.want, source: bexRuleW6439},
			{body: create(service + `},"dryRun":true`), want: refused.want, source: bexRuleW6439},
			{body: create(service + `,"disk":{"name":"data","mountPath":"nope","sizeGB":10}}`), want: "MountPath must have leading slash: nope", source: readW6439},
			// A secret file with no name answers once the service is written
			// (w7/125), which bex does not do under this name.
			{body: create(service + `},"secretFiles":[{"name":"","content":"x"}]`), want: refused.want, source: bexRuleW7125},
		})
		// Render's service tools take no argument judged after the name; bex's
		// take secret files.
		file := func(name string) map[string]any {
			return map[string]any{"secretFiles": []any{map[string]any{"name": name, "content": "x"}}}
		}
		for tool, creates := range map[string]map[string]any{
			"create_web_service": {"runtime": "docker"},
			"create_cron_job":    {"runtime": "docker", "schedule": "0 * * * *"},
			"create_static_site": {"buildCommand": ""},
		} {
			creates["repo"] = "https://github.com/acme/app"
			checkMCP(tool, refused.name, creates, nil, mcpWant)
			checkMCP(tool, refused.name, creates, file("a/b"), "SECRET_FILE_INVALID: "+badFile)
			checkMCP(tool, refused.name, creates, file(""), mcpWant)
		}
	}

	// GraphQL judges in the same order, an empty name still first, all in
	// bex's words.
	const region = "region must be one of: frankfurt, ohio, oregon, singapore, virginia"
	checkGraphQLRefusals(t, h, map[string]string{
		`createDatabase(name: " ", version: "16", region: "mars")`:  region,
		`createDatabase(name: " ", version: "16")`:                  spaces,
		`createDatabase(name: "", version: "16", region: "mars")`:   spaces,
		`createKeyValue(name: " kv ", region: "mars")`:              region,
		`createKeyValue(name: " kv ")`:                              spaces,
		`createService(name: " ", image: "nginx:1", replicas: 101)`: "replicas must be 1-100",
		`createService(name: " ", image: "nginx:1")`:                spaces,
	})

	// The refused calls created nothing.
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
