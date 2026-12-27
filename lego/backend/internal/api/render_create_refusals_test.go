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
	"cmp"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// renderCreateRefusal is one body Render's create refuses and what it
// answers: its status and its message.
type renderCreateRefusal struct {
	body, want string
	status     int
}

// checkRenderCreateRefusals posts each body to path through the composed
// server and checks the answer.
func checkRenderCreateRefusals(t *testing.T, h http.Handler, path string, refusals []renderCreateRefusal) {
	t.Helper()
	for _, tc := range refusals {
		w := do(t, h, http.MethodPost, path, testToken, tc.body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		status := cmp.Or(tc.status, http.StatusBadRequest)
		if w.Code != status || refused.Message != tc.want {
			t.Errorf("POST %s %s = %d %s, want %d %q", path, tc.body, w.Code, strings.TrimSpace(w.Body.String()), status, tc.want)
		}
	}
}

// checkGraphQLRefusals runs each mutation field through the composed server's
// GraphQL and checks its refusal contains want.
func checkGraphQLRefusals(t *testing.T, h http.Handler, refusals map[string]string) {
	t.Helper()
	for mutation, want := range refusals {
		query, _ := json.Marshal(map[string]string{"query": "mutation { " + mutation + " { id } }"})
		w := do(t, h, http.MethodPost, "/graphql", testToken, string(query))
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("GraphQL %s = %s, want a refusal containing %q", mutation, strings.TrimSpace(w.Body.String()), want)
		}
	}
}

// TestRenderServiceCreateAnswersItsRefusalsInRendersWordsAndOrder is Render's
// live read of its service create (2026-12-25, w6/400 and w6/m1169, and
// 2026-12-27, w6/437, on bodies it refuses before it writes) through the
// composed server. It decodes the body first (`invalid JSON`), then judges the
// owner, the plan, autoDeploy, the type, the region, the runtime, a missing
// repo or image, an env var with an empty key, the environment
// (TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords),
// numInstances, and then the name beside numInstances' limit, each in its own
// sentence, and each body below carries the refusal it reads beside one Render
// judges after it. A value is repeated only when it is made of an id's
// characters (ADR006), and a list names only what bex takes.
func TestRenderServiceCreateAnswersItsRefusalsInRendersWordsAndOrder(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	const (
		plans    = ". valid PaidPlans are [starter, standard, pro, pro_plus, pro_max, 0.5c-512mb, 1c-2g, 2c-4g, 4c-8g, 4c-16g]"
		types    = ". valid service types are: [static_site, web_service, private_service, background_worker, cron_job]"
		runtimes = ". valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
		owners   = ". valid owner IDs can be found using the /v1/owners API."
		repo     = `"repo":"https://github.com/acme/app"`

		emptyKey  = "empty environment variable key"
		overLimit = "Limit exceeded: Please contact Support to unlock the full scaling capabilities for your workspace."
	)
	checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
		// A field of the wrong JSON type, before every other field.
		{body: `{"name":7}`, want: "invalid JSON"},
		{body: `{"type":"web_service","name":7,"ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid JSON"},
		{body: `{"type":"web_service","name":"web","ownerId":7}`, want: "invalid JSON"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","envVars":{}}`, want: "invalid JSON"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"region":7}}`, want: "invalid JSON"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":"x"}`, want: "invalid JSON"},
		// The owner, left out or blank, or one the caller cannot reach,
		// which reads as one that does not exist, before the plan.
		{body: `{"type":"bogus","name":"web","serviceDetails":{"plan":"bogus"}}`, want: "ownerID is a required field"},
		{body: `{"type":"web_service","name":"web","ownerId":"","serviceDetails":{"plan":"bogus"}}`, want: "ownerID is a required field"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-other","serviceDetails":{"plan":"bogus"}}`, want: "invalid ownerID: tea-other" + owners},
		{body: `{"type":"web_service","name":"web","ownerId":"Tea Other","serviceDetails":{"plan":"bogus"}}`, want: "invalid ownerID" + owners},
		// The plan, top-level or under serviceDetails, before autoDeploy and
		// the type.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","autoDeploy":"bogus","serviceDetails":{"plan":"bogus"}}`, want: "invalid plan: bogus" + plans},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","plan":"12c-96g"}`, want: "invalid plan: 12c-96g" + plans},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"plan":"Pro_Plus"}}`, want: "invalid plan" + plans},
		// autoDeploy, before the type.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","autoDeploy":"bogus"}`, want: "invalid autoDeploy: bogus. Valid values are: [yes, no]"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","autoDeploy":"true"}`, want: "invalid autoDeploy: true. Valid values are: [yes, no]"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","autoDeploy":"Yes"}`, want: "invalid autoDeploy. Valid values are: [yes, no]"},
		// The type, left out or blank included, before the region.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid service type: bogus" + types},
		{body: `{"name":"web","ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid service type: " + types},
		{body: `{"type":"","name":"web","ownerId":"tea-cli"}`, want: "invalid service type: " + types},
		{body: `{"type":"workflow","name":"web","ownerId":"tea-cli"}`, want: "invalid service type: workflow" + types},
		{body: `{"type":"Web Service","name":"web","ownerId":"tea-cli"}`, want: "invalid service type" + types},
		// The runtime, left out included, after the region and before a
		// missing repo.
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"bogus"}}`, want: "invalid runtime: bogus" + runtimes},
		{body: `{"type":"cron_job","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"cobol","schedule":"0 * * * *"}}`, want: "invalid runtime: cobol" + runtimes},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{}}`, want: "invalid runtime: " + runtimes},
		{body: `{"type":"private_service","ownerId":"tea-cli",` + repo + `}`, want: "invalid runtime: " + runtimes},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"C++"}}`, want: "invalid runtime" + runtimes},
		// A missing repo or image, after the runtime and before the name.
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"node"}}`, want: "repo is required when using runtime: node"},
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"docker"}}`, want: "repo is required when using runtime: docker"},
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"image"}}`, want: "image is required when using the image runtime"},
		{body: `{"type":"cron_job","ownerId":"tea-cli","serviceDetails":{"runtime":"node","schedule":"0 * * * *"}}`, want: "repo is required when using runtime: node"},
		{body: `{"type":"static_site","ownerId":"tea-cli","serviceDetails":{}}`, want: "repo is required when using service type: static_site"},
		// An env var with an empty key, wherever it is in the list, after a
		// missing repo and before numInstances and the name. A key bex does
		// not take keeps bex's words in the same place.
		{body: `{"type":"web_service","ownerId":"tea-cli","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"node"}}`, want: "repo is required when using runtime: node"},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"node","numInstances":0}}`, want: emptyKey},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A","value":"x"},{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","generateValue":true}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}]}`, want: emptyKey},
		{body: `{"type":"cron_job","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":1}}`, want: emptyKey},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A=B","value":"x"}],"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: "envVars[0].key: invalid environment variable name: use " + core.EnvKeyRule},
		// numInstances below 1, and any on a cron job or a static site, which
		// judges one below 1 first, before the name.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: "numInstances is not positive: 0"},
		{body: `{"type":"private_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":-1}}`, want: "numInstances is not positive: -1"},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":0}}`, want: "numInstances is not positive: 0"},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":1}}`, want: "numInstances is not a valid parameter for static_sites"},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":101}}`, want: "numInstances is not a valid parameter for static_sites"},
		{body: `{"type":"cron_job","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":0}}`, want: "numInstances is not a valid parameter for cron_jobs"},
		{body: `{"type":"cron_job","name":"job","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":1}}`, want: "numInstances is not a valid parameter for cron_jobs"},
		// numInstances above the limit, in one step with the name.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101}}`, want: "2 errors occurred:\n\t* Name must not be empty\n\t* " + overLimit + "\n\n"},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101}}`, want: overLimit},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":100}}`, want: "Name must not be empty"},
		// The name, left out or empty; a name of spaces passes it, and bex
		// refuses it as no label.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"node"}}`, want: "Name must not be empty"},
		{body: `{"type":"web_service","name":"","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker"}}`, want: "Name must not be empty"},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `}`, want: "Name must not be empty"},
		{body: `{"type":"web_service","name":" ","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker"}}`, want: "name must be a non-empty label without leading or trailing spaces"},
	})

	// GraphQL keeps bex's words for the env var's key and its replicas.
	checkGraphQLRefusals(t, h, map[string]string{
		`createService(name: "g-web", image: "nginx:1", envVars: [{key: "", value: "x"}])`: "envVars[0].key: invalid environment variable name",
		`createService(name: "g-web", image: "nginx:1", replicas: 0)`:                      "replicas must be 1-100",
		`createService(name: "g-web", image: "nginx:1", replicas: 101)`:                    "replicas must be 1-100",
	})

	// bex's stand-ins for a runtime keep standing in for one.
	for _, body := range []string{
		`{"type":"web_service","name":"img","ownerId":"tea-cli","image":{"imagePath":"nginx:alpine","ownerId":""},"dryRun":true}`,
		`{"type":"web_service","name":"bld","ownerId":"tea-cli",` + repo + `,"builder":"dockerfile","dryRun":true}`,
		`{"type":"web_service","name":"nde","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"Node","envSpecificDetails":{"startCommand":"npm start"}},"dryRun":true}`,
		`{"type":"web_service","name":"env","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"env":"docker"},"dryRun":true}`,
		`{"type":"web_service","name":"pln","ownerId":"tea-cli",` + repo + `,"autoDeploy":"no","serviceDetails":{"runtime":"docker","plan":"pro plus"},"dryRun":true}`,
	} {
		if w := do(t, h, http.MethodPost, "/v1/services", testToken, body); w.Code != http.StatusOK {
			t.Errorf("POST /v1/services %s = %d %s, want a dry run", body, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}
}

// TestRenderPostgresCreateAnswersItsRefusalsInRendersWordsAndOrder is
// Render's live read of its Postgres create (2026-12-25, w6/400 and
// w6/m1169; 2026-12-26, w6/424) through the composed server: the owner, left
// out or one the caller cannot reach (404 `not found`), the name, the
// version, left out, null or blank (`version is required`) or one it does not
// take, the plan, the allow list, then the region, each body carrying the
// refusal it reads beside one Render judges after it.
func TestRenderPostgresCreateAnswersItsRefusalsInRendersWordsAndOrder(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	const (
		plans = ". valid PostgresPlans are [free, basic_256mb, basic_1gb, basic_4gb, pro_4gb, 0.1c-256mb, 0.5c-1g, 1c-2g, 1c-4g, 2c-4g]"
		badIP = `"ipAllowList":[{"cidrBlock":"bogus","description":"x"}]`
	)
	checkRenderCreateRefusals(t, h, "/v1/postgres", []renderCreateRefusal{
		// The owner, before every field.
		{body: `{"plan":"bogus","version":"1",` + badIP + `}`, want: "not found", status: http.StatusNotFound},
		{body: `{"name":"db","plan":"free","region":"mars"}`, want: "not found", status: http.StatusNotFound},
		{body: `{"name":"db","ownerId":"","plan":"bogus"}`, want: "not found", status: http.StatusNotFound},
		{body: `{"name":"db","ownerId":"tea-other","plan":"bogus","version":"1"}`, want: "not found", status: http.StatusNotFound},
		// The name, left out or blank, before the version.
		{body: `{"ownerId":"tea-cli","plan":"bogus","version":"1",` + badIP + `}`, want: "name is required"},
		{body: `{"ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "name is required"},
		{body: `{"name":"","ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "name is required"},
		// The version, left out, null or blank, before the plan, the allow
		// list and the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "version is required"},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","region":"mars"}`, want: "version is required"},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","region":"mars",` + badIP + `}`, want: "version is required"},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"","region":"mars"}`, want: "version is required"},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":null,"region":"mars"}`, want: "version is required"},
		// One it does not take, before the plan and the allow list.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"1","region":"mars",` + badIP + `}`, want: "invalid Postgres major version: 1"},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"1","region":"mars",` + badIP + `}`, want: "invalid Postgres major version: 1"},
		{body: `{"name":"db","ownerId":"tea-cli","version":"16.2"}`, want: "invalid Postgres major version"},
		// The plan, sent blank included, before the allow list and the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"mars",` + badIP + `}`, want: `unknown plan "bogus"` + plans},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"mars","databaseName":"bad name!"}`, want: `unknown plan "bogus"` + plans},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"","version":"16"}`, want: `unknown plan ""` + plans},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"Pro 4GB","version":"16"}`, want: "unknown plan" + plans},
		// The allow list, before the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"mars",` + badIP + `}`, want: `invalid ip allow list ("bogus" is an invalid CIDR)`},
		{body: `{"name":"db","ownerId":"tea-cli","version":"16","ipAllowList":[{"cidrBlock":"10.0.0.0/8","description":""},{"cidrBlock":"10.0.0.0/33","description":""}]}`, want: "invalid ip allow list (ipAllowList[1].cidrBlock is an invalid CIDR)"},
	})

	// GraphQL keeps bex's words in Render's order: the version, the plan,
	// the allow list, then the region. A create that names no version gets
	// the default major (w6/424).
	checkGraphQLRefusals(t, h, map[string]string{
		`createDatabase(name: "g-db", plan: "bogus", region: "mars")`:                       "plan must be one of",
		`createDatabase(name: "g-db", version: "1", plan: "bogus", ipAllowList: ["bogus"])`: "PostgreSQL version is not supported",
		`createDatabase(name: "g-db", plan: "bogus", ipAllowList: ["bogus"])`:               "plan must be one of",
		`createDatabase(name: "g-db", ipAllowList: ["bogus"], region: "mars")`:              "is not a valid CIDR block",
	})
	query, _ := json.Marshal(map[string]string{"query": `mutation { createDatabase(name: "g-default", plan: "basic-256mb") { version } }`})
	if w := do(t, h, http.MethodPost, "/graphql", testToken, string(query)); !strings.Contains(w.Body.String(), `"version":"18"`) {
		t.Errorf("GraphQL createDatabase with no version = %s, want the default major", strings.TrimSpace(w.Body.String()))
	}

	// Every spelling of a plan bex takes still creates.
	for _, plan := range []string{"free", "basic_256mb", "basic-256mb", "0.5c-1g", "pro-4gb"} {
		body := `{"name":"db-` + plan + `","ownerId":"tea-cli","plan":"` + plan + `","version":"16"}`
		if w := do(t, h, http.MethodPost, "/v1/postgres", testToken, body); w.Code != http.StatusCreated {
			t.Errorf("POST /v1/postgres %s = %d %s, want 201", body, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}
}

// TestRenderKeyValueCreateAnswersItsRefusalsInRendersWordsAndOrder is Render's
// live read of its Key Value create (2026-12-25, w6/400 and w6/m1169) through
// the composed server, on /key-value and /redis alike: the name, an ownerId
// left out or blank, the plan, the allow list, maxmemoryPolicy,
// persistenceMode, an ownerId it cannot find (404 `not found`), which one the
// caller cannot reach reads as, then the region, each body carrying the
// refusal it reads beside one Render judges after it.
func TestRenderKeyValueCreateAnswersItsRefusalsInRendersWordsAndOrder(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	const (
		plans = ". valid RedisPlans are [free, starter, standard, pro, pro_plus, 256mb, 1g, 5g, 10g, 20g]"
		badIP = `"ipAllowList":[{"cidrBlock":"bogus","description":"x"}]`
	)
	for _, path := range []string{"/v1/key-value", "/v1/redis"} {
		checkRenderCreateRefusals(t, h, path, []renderCreateRefusal{
			// The name, left out or empty, before the owner.
			{body: `{"plan":"bogus",` + badIP + `}`, want: "name is required"},
			{body: `{"name":"","ownerId":"tea-cli","plan":"bogus"}`, want: "name is required"},
			// An owner left out or blank, before the plan.
			{body: `{"name":"kv","plan":"bogus",` + badIP + `}`, want: "ownerId is required"},
			{body: `{"name":"kv","ownerId":"","plan":"bogus"}`, want: "ownerId is required"},
			// The plan, sent blank included, before the allow list.
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"bogus","maxmemoryPolicy":"bogus",` + badIP + `}`, want: `unknown plan "bogus"` + plans},
			{body: `{"name":"kv","ownerId":"tea-cli","plan":""}`, want: `unknown plan ""` + plans},
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"Pro Plus!"}`, want: "unknown plan" + plans},
			// The allow list, before maxmemoryPolicy.
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"free","maxmemoryPolicy":"bogus",` + badIP + `}`, want: `invalid ip allow list ("bogus" is an invalid CIDR)`},
			// maxmemoryPolicy, before persistenceMode.
			{body: `{"name":"kv","ownerId":"tea-cli","maxmemoryPolicy":"bogus","persistenceMode":"bogus"}`, want: `invalid max memory policy "bogus"`},
			{body: `{"name":"kv","ownerId":"tea-cli","maxmemoryPolicy":"All Keys"}`, want: "invalid max memory policy"},
			// persistenceMode, before the region.
			{body: `{"name":"kv","ownerId":"tea-cli","persistenceMode":"bogus","region":"mars","environmentId":"evm-c0000000000000000000"}`, want: `invalid persistence mode "bogus"`},
			{body: `{"name":"kv","ownerId":"tea-cli","persistenceMode":""}`, want: `invalid persistence mode ""`},
			{body: `{"name":"kv","ownerId":"tea-other","plan":"bogus","persistenceMode":"bogus"}`, want: `unknown plan "bogus"` + plans},
			{body: `{"name":"kv","ownerId":"tea-other","persistenceMode":"bogus"}`, want: `invalid persistence mode "bogus"`},
			// An owner the caller cannot reach, before the region.
			{body: `{"name":"kv","ownerId":"tea-other","region":"mars"}`, want: "not found", status: http.StatusNotFound},
		})
	}

	// GraphQL keeps bex's words in Render's order: the plan before the allow
	// list, maxmemoryPolicy before persistenceMode and the region.
	checkGraphQLRefusals(t, h, map[string]string{
		`createKeyValue(name: "g-kv", plan: "bogus", ipAllowList: ["bogus"])`:              "plan must be one of",
		`createKeyValue(name: "g-kv", maxmemoryPolicy: "bogus", persistenceMode: "bogus")`: "maxmemoryPolicy must be one of",
		`createKeyValue(name: "g-kv", persistenceMode: "bogus", region: "mars")`:           "persistenceMode must be one of",
		`createKeyValue(name: "g-kv", ipAllowList: ["bogus"], maxmemoryPolicy: "bogus")`:   "ipAllowList[0] is not a valid CIDR block",
	})

	// The spellings bex takes still create: a tier id, a Blueprint spelling,
	// Render's sizes and the hyphenated policies.
	for _, fields := range []string{
		`"plan":"starter","maxmemoryPolicy":"allkeys-lru","persistenceMode":"journal-snapshot"`,
		`"plan":"pro plus","maxmemoryPolicy":"volatile_lru"`,
		`"plan":"256mb"`,
		`"plan":"3g"`,
	} {
		body := `{"name":"kv","ownerId":"tea-cli",` + fields + `,"dryRun":true}`
		if w := do(t, h, http.MethodPost, "/v1/key-value", testToken, body); w.Code != http.StatusOK {
			t.Errorf("POST /v1/key-value %s = %d %s, want a dry run", body, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}
}
