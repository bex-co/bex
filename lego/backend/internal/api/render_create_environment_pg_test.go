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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords is
// Render's live read of its creates (2026-12-25, w6/m1169; 2026-12-26,
// w6/425, on bodies it refuses before it writes) through the composed server:
// the service, Postgres, Key Value and env group creates answer an
// environmentId that names no environment with 404 `not found: environment:
// <id>`, and one another workspace holds reads the same. The id is repeated
// only when it is made of an id's characters (ADR006). The Postgres create
// judges it after the region and before databaseName, the Key Value create
// after the region, the env group create before its variables and secret
// files, and the service create after an env var with an empty key and before
// numInstances (w6/437) and a name left out. A name only bex refuses, one of
// spaces, answers after it on all three (w6/439). GraphQL and MCP keep bex's
// `environment not found`.
func TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords(t *testing.T) {
	srv, own, elsewhere := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)
	const repo = `"repo":"https://github.com/acme/app","serviceDetails":{"runtime":"docker"}`
	count := func(numInstances string) string {
		return `"repo":"https://github.com/acme/app","serviceDetails":{"runtime":"docker","numInstances":` + numInstances + `}`
	}
	bodies := map[string][]string{
		"/v1/services": {
			`{"type":"web_service","name":"web-env","ownerId":"%s",` + repo + `,"environmentId":%q}`,
			// Before a name left out, and one of spaces.
			`{"type":"web_service","ownerId":"%s",` + repo + `,"environmentId":%q}`,
			`{"type":"web_service","name":" ","ownerId":"%s",` + repo + `,"environmentId":%q}`,
			// Before numInstances, on a create that names itself too.
			`{"type":"web_service","ownerId":"%s",` + count("0") + `,"environmentId":%q}`,
			`{"type":"web_service","name":"web-env","ownerId":"%s",` + count("0") + `,"environmentId":%q}`,
			`{"type":"web_service","name":"web-env","ownerId":"%s",` + count("101") + `,"environmentId":%q}`,
			`{"type":"cron_job","ownerId":"%s",` + count(`1,"schedule":"0 * * * *"`) + `,"environmentId":%q}`,
			// Before a secret file with no name.
			`{"type":"web_service","name":"web-env","ownerId":"%s",` + repo + `,"environmentId":%q,"secretFiles":[{"name":"","content":"x"}]}`,
		},
		"/v1/postgres": {
			`{"name":"db-env","ownerId":"%s","plan":"free","version":"16","region":"oregon","environmentId":%q}`,
			// Before databaseName.
			`{"name":"db-env","ownerId":"%s","plan":"free","version":"16","environmentId":%q,"databaseName":"bad name!"}`,
			// Before a name only bex refuses.
			`{"name":" ","ownerId":"%s","plan":"free","version":"16","environmentId":%q}`,
			`{"name":" db-env ","ownerId":"%s","plan":"free","version":"16","environmentId":%q}`,
		},
		"/v1/key-value": {
			`{"name":"kv-env","ownerId":"%s","plan":"free","region":"oregon","environmentId":%q}`,
			// Before a name only bex refuses.
			`{"name":" ","ownerId":"%s","plan":"free","environmentId":%q}`,
			`{"name":" kv-env ","ownerId":"%s","plan":"free","environmentId":%q}`,
		},
		"/v1/redis": {
			`{"name":"kv-env","ownerId":"%s","plan":"free","region":"oregon","environmentId":%q}`,
			`{"name":" ","ownerId":"%s","plan":"free","environmentId":%q}`,
		},
		"/v1/env-groups": {
			`{"name":"group-env","ownerId":"%s","environmentId":%q}`,
			// Before an env var with an empty key and a secret file with no
			// name.
			`{"name":"group-env","ownerId":"%s","environmentId":%q,"envVars":[{"key":"","value":"x"}],"secretFiles":[{"name":"","content":"x"}]}`,
		},
	}
	absent := ids.New(ids.Environment)
	for path, shapes := range bodies {
		for _, shape := range shapes {
			for environmentID, want := range map[string]string{
				absent:                     "not found: environment: " + absent,
				elsewhere[ids.Environment]: "not found: environment: " + elsewhere[ids.Environment],
				"evm-c0000000000000000000": "not found: environment: evm-c0000000000000000000",
				"evm bogus!":               "not found: environment",
			} {
				body := fmt.Sprintf(shape, own.ID, environmentID)
				w := do(t, h, http.MethodPost, path, testToken, body)
				var refused struct{ Message string }
				_ = json.Unmarshal(w.Body.Bytes(), &refused)
				if w.Code != http.StatusNotFound || refused.Message != want {
					t.Errorf("POST %s %s = %d %s, want 404 %q", path, body, w.Code, strings.TrimSpace(w.Body.String()), want)
				}
			}
		}
	}

	// An env var with an empty key answers before the environment on the
	// service create, and numInstances once the environment is found.
	w := do(t, h, http.MethodPost, "/v1/projects", testToken, `{"name":"shop","ownerId":"`+own.ID+`","environments":[{"name":"prod"}]}`)
	var project struct{ EnvironmentIDs []string }
	if err := json.Unmarshal(w.Body.Bytes(), &project); err != nil || len(project.EnvironmentIDs) != 1 {
		t.Fatalf("POST /v1/projects = %d %s, want one environment", w.Code, strings.TrimSpace(w.Body.String()))
	}
	found := project.EnvironmentIDs[0]
	for _, name := range []string{"", `"name":"web-env",`} {
		head := `{"type":"web_service",` + name + `"ownerId":"` + own.ID + `",`
		checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
			{body: head + repo + `,"envVars":[{"key":"","value":"x"}],"environmentId":"` + absent + `"}`, want: "empty environment variable key", source: readW6425},
			{body: head + count("0") + `,"environmentId":"` + found + `"}`, want: "numInstances is not positive: 0", source: readW6425},
			// A key that breaks Render's rule answers before the environment
			// too, and a bad disk once it is found.
			{body: head + repo + `,"envVars":[{"key":"1 BAD=KEY","value":"x"}],"environmentId":"` + absent + `"}`, want: "environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', must not start with a digit, and must not be a single '.'", source: readW6437},
		})
	}
	const badDisk = `"serviceDetails":{"runtime":"node","envSpecificDetails":{"startCommand":"npm start"},"disk":{"name":"data","mountPath":"nope","sizeGB":0}}`
	for environmentID, refused := range map[string]renderCreateRefusal{
		absent: {want: "not found: environment: " + absent, source: inferredW6437, status: http.StatusNotFound},
		found:  {want: "2 errors occurred:\n\t* MountPath must have leading slash: nope\n\t* Size (0) must but between 1 and 1000\n\n", source: readW7116},
	} {
		refused.body = `{"type":"web_service","name":"web-env","ownerId":"` + own.ID + `","repo":"https://github.com/acme/app","environmentId":"` + environmentID + `",` + badDisk + `}`
		checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{refused})
	}

	// The MCP service create tools keep bex's words for an environment that
	// names nothing, before an empty name (w6/438) and one of spaces (w6/439),
	// which answer once the environment is found.
	cs := mcpSessionAs(t, srv, "client-1")
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"runtime": "docker"},
		"create_cron_job":    {"runtime": "docker", "schedule": "0 * * * *"},
		"create_static_site": {"buildCommand": ""},
	} {
		maps.Copy(args, map[string]any{"workspaceId": own.ID, "repo": "https://github.com/acme/app"})
		for name, refusal := range map[string]string{
			"":  "received response code 400: Name must not be empty",
			" ": "RESOURCE_NAME_INVALID: name must be a non-empty label without leading or trailing spaces",
		} {
			args["name"] = name
			for environmentID, want := range map[string]string{
				absent:                     "NOT_FOUND: environment not found",
				elsewhere[ids.Environment]: "NOT_FOUND: environment not found",
				found:                      refusal,
			} {
				args["environmentId"] = environmentID
				if isError, got := callResult(t, cs, tool, args); !isError || got != want {
					t.Errorf("%s %v = %q (isError %v), want %q", tool, args, got, isError, want)
				}
			}
		}
	}

	// The region answers before the environment on the datastore creates.
	for path, version := range map[string]string{"/v1/postgres": `"version":"16",`, "/v1/key-value": "", "/v1/redis": ""} {
		body := fmt.Sprintf(`{"name":"ds-env","ownerId":"%s","plan":"free",%s"region":"mars","environmentId":%q}`, own.ID, version, absent)
		w := do(t, h, http.MethodPost, path, testToken, body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"message":"mars must be one of [`) {
			t.Errorf("POST %s %s = %d %s, want the region's refusal", path, body, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}

	// GraphQL keeps bex's words.
	for _, mutation := range []string{
		`createDatabase(name: "g-db", version: "16", environmentId: %q) { id }`,
		`createKeyValue(name: "g-kv", environmentId: %q) { id }`,
		`createEnvGroup(name: "g-group", environmentId: %q) { id }`,
	} {
		query, _ := json.Marshal(map[string]string{"query": "mutation { " + fmt.Sprintf(mutation, absent) + " }"})
		w := do(t, h, http.MethodPost, "/graphql", testToken, string(query))
		if !strings.Contains(w.Body.String(), `"message":"environment not found"`) {
			t.Errorf("GraphQL %s = %s, want environment not found", mutation, strings.TrimSpace(w.Body.String()))
		}
	}
}
