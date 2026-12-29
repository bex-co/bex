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
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Where a row of the create refusal tables comes from: the board item whose
// reads of Render found the answer and its place, with the date of the read.
// inferred marks an answer no read has seen alone, and bexRule one Render does
// not give: a value only bex refuses, an argument only bex takes, or words bex
// keeps because Render's are unread.
const (
	readW6M1169 = "read w6/m1169 2026-12-25"
	readW6M1173 = "read w6/m1173 2026-12-27"
	readW6423   = "read w6/423 2026-12-26"
	readW6424   = "read w6/424 2026-12-26"
	readW6425   = "read w6/425 2026-12-26"
	readW6436   = "read w6/436 2026-12-27" // through Render's MCP server, on REST rows too
	readW6437   = "read w6/437 2026-12-27"
	readW6439   = "read w6/439 2026-12-27"
	readW7M1100 = "read w7/m1100 2026-12-28" // Render's MCP server's source, no call
	readW7116   = "read w7/116 2026-12-29"
	readW7126   = "read w7/126 2026-12-29"

	inferredW6M1169 = "inferred w6/m1169 2026-12-25"
	inferredW6M1173 = "inferred w6/m1173 2026-12-27"
	inferredW6436   = "inferred w6/436 2026-12-27"
	inferredW6437   = "inferred w6/437 2026-12-27"
	inferredW7116   = "inferred w7/116 2026-12-29"
	inferredW7129   = "inferred w7/129 2026-12-29"

	bexRuleW6M1169 = "bex's rule w6/m1169 2026-12-25"
	bexRuleW6436   = "bex's rule w6/436 2026-12-27"
	bexRuleW6437   = "bex's rule w6/437 2026-12-27"
	bexRuleW6439   = "bex's rule w6/439 2026-12-27"
	bexRuleW7M1100 = "bex's rule w7/m1100 2026-12-28"
	bexRuleW7116   = "bex's rule w7/116 2026-12-29"
	bexRuleW7123   = "bex's rule w7/123 2026-12-29"
	bexRuleW7125   = "bex's rule w7/125 2026-12-29"
	bexRuleW7126   = "bex's rule w7/126 2026-12-29"
	bexRuleW7129   = "bex's rule w7/129 2026-12-29"
)

var refusalSource = regexp.MustCompile(`^(read|inferred|bex's rule) w\d+/m?\d+ \d{4}-\d{2}-\d{2}$`)

// checkRefusalSource fails a row that does not say where its answer was read,
// and when.
func checkRefusalSource(t *testing.T, row, source string) {
	t.Helper()
	if !refusalSource.MatchString(source) {
		t.Errorf("%s: source %q names no board item and date: say where the answer was read", row, source)
	}
}

// renderCreateRefusal is one body Render's create refuses, what it answers,
// its status and its message, and where that was read (checkRefusalSource).
type renderCreateRefusal struct {
	body, want, source string
	status             int
}

// checkRenderCreateRefusals posts each body to path through the composed
// server and checks the answer.
func checkRenderCreateRefusals(t *testing.T, h http.Handler, path string, refusals []renderCreateRefusal) {
	t.Helper()
	checkRenderRefusals(t, h, http.MethodPost, path, refusals)
}

// checkRenderRefusals is checkRenderCreateRefusals for any method.
func checkRenderRefusals(t *testing.T, h http.Handler, method, path string, refusals []renderCreateRefusal) {
	t.Helper()
	for _, tc := range refusals {
		checkRefusalSource(t, tc.body, tc.source)
		w := do(t, h, method, path, testToken, tc.body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		status := cmp.Or(tc.status, http.StatusBadRequest)
		if w.Code != status || refused.Message != tc.want {
			t.Errorf("%s %s %s = %d %s, want %d %q", method, path, tc.body, w.Code, strings.TrimSpace(w.Body.String()), status, tc.want)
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
// live read of its service create, on bodies it refuses before it writes,
// through the composed server; each row names its read. It decodes the body
// first (`invalid JSON`), then judges the owner, the plan, autoDeploy, the
// type, the region, the runtime, a missing repo or image or a repo it does not
// take, an env var's key, the environment
// (TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords),
// numInstances, the name beside numInstances' limit, a disk and then the
// secret files, each in its own sentence, and each body below carries the
// refusal it reads beside one Render judges after it. A value is repeated only
// when it is made of an id's characters (ADR006), and a list names only what
// bex takes.
func TestRenderServiceCreateAnswersItsRefusalsInRendersWordsAndOrder(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	srv.Apps.GitHub = nil // no test repository is read over the network
	const (
		plans    = ". valid PaidPlans are [starter, standard, pro, pro_plus, pro_max, 0.5c-512mb, 1c-2g, 2c-4g, 4c-8g, 4c-16g]"
		types    = ". valid service types are: [static_site, web_service, private_service, background_worker, cron_job]"
		runtimes = ". valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
		owners   = ". valid owner IDs can be found using the /v1/owners API."
		repo     = `"repo":"https://github.com/acme/app"`
		native   = `"envSpecificDetails":{"startCommand":"npm start"}`

		noNative  = "serviceDetails must include envSpecificDetails when creating non-static, non-docker services"
		emptyKey  = "empty environment variable key"
		badKey    = "environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', must not start with a digit, and must not be a single '.'"
		overLimit = "Limit exceeded: Please contact Support to unlock the full scaling capabilities for your workspace."
		badRepo   = "passed in repository URL is invalid or unfetchable"
		formats   = ". Accepted formats are: https://github.com/{namespace}/{repository}, https://gitlab.com/{namespace}/{repository}, https://bitbucket.org/{namespace}/{repository}, or https://cursor.com/codebase/{namespace}/{repository}. You may pass in a branch in the branch field."

		notScalable = "Scalable disk-backed services early access feature must be enabled to enable scaling for services with a disk."
		freeDisk    = "bad request: disks require a paid compute plan"
		badFile     = `"secretFiles":[{"name":"","content":"x"}]`
	)
	disk := func(mountPath string, sizeGB int) string {
		return fmt.Sprintf(`"disk":{"name":"data","mountPath":%q,"sizeGB":%d}`, mountPath, sizeGB)
	}
	badDisk := disk("nope", 0)
	badPathAnd := func(size string) string {
		return "2 errors occurred:\n\t* MountPath must have leading slash: nope\n\t* " + size + "\n\n"
	}
	checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
		// A field of the wrong JSON type, before every other field.
		{body: `{"name":7}`, want: "invalid JSON", source: readW6M1169},
		{body: `{"type":"web_service","name":7,"ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid JSON", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":7}`, want: "invalid JSON", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","envVars":{}}`, want: "invalid JSON", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"region":7}}`, want: "invalid JSON", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":"x"}`, want: "invalid JSON", source: readW6M1169},
		// The owner, left out or blank, or one the caller cannot reach,
		// which reads as one that does not exist, before the plan.
		{body: `{"type":"bogus","name":"web","serviceDetails":{"plan":"bogus"}}`, want: "ownerID is a required field", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"","serviceDetails":{"plan":"bogus"}}`, want: "ownerID is a required field", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-other","serviceDetails":{"plan":"bogus"}}`, want: "invalid ownerID: tea-other" + owners, source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"Tea Other","serviceDetails":{"plan":"bogus"}}`, want: "invalid ownerID" + owners, source: readW6M1169},
		// The plan, top-level or under serviceDetails, before autoDeploy and
		// the type.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","autoDeploy":"bogus","serviceDetails":{"plan":"bogus"}}`, want: "invalid plan: bogus" + plans, source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","plan":"12c-96g"}`, want: "invalid plan: 12c-96g" + plans, source: bexRuleW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"plan":"Pro_Plus"}}`, want: "invalid plan" + plans, source: readW6M1169},
		// autoDeploy, before the type.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","autoDeploy":"bogus"}`, want: "invalid autoDeploy: bogus. Valid values are: [yes, no]", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","autoDeploy":"true"}`, want: "invalid autoDeploy: true. Valid values are: [yes, no]", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","autoDeploy":"Yes"}`, want: "invalid autoDeploy. Valid values are: [yes, no]", source: readW6M1169},
		// The type, left out or blank included, before the region.
		{body: `{"type":"bogus","name":"web","ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid service type: bogus" + types, source: readW6M1169},
		{body: `{"name":"web","ownerId":"tea-cli","serviceDetails":{"region":"mars"}}`, want: "invalid service type: " + types, source: readW6M1169},
		{body: `{"type":"","name":"web","ownerId":"tea-cli"}`, want: "invalid service type: " + types, source: readW6M1169},
		{body: `{"type":"workflow","name":"web","ownerId":"tea-cli"}`, want: "invalid service type: workflow" + types, source: bexRuleW6M1169},
		{body: `{"type":"Web Service","name":"web","ownerId":"tea-cli"}`, want: "invalid service type" + types, source: readW6M1169},
		// The runtime, left out included, after the region and before a
		// missing repo.
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"bogus"}}`, want: "invalid runtime: bogus" + runtimes, source: readW6M1169},
		{body: `{"type":"cron_job","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"cobol","schedule":"0 * * * *"}}`, want: "invalid runtime: cobol" + runtimes, source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{}}`, want: "invalid runtime: " + runtimes, source: readW6M1169},
		{body: `{"type":"private_service","ownerId":"tea-cli",` + repo + `}`, want: "invalid runtime: " + runtimes, source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","serviceDetails":{"runtime":"C++"}}`, want: "invalid runtime" + runtimes, source: readW6M1169},
		// A missing repo or image, after the runtime and before the name.
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"node"}}`, want: "repo is required when using runtime: node", source: readW6M1169},
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"docker"}}`, want: "repo is required when using runtime: docker", source: readW6M1169},
		{body: `{"type":"web_service","ownerId":"tea-cli","serviceDetails":{"runtime":"image"}}`, want: "image is required when using the image runtime", source: readW6M1169},
		{body: `{"type":"cron_job","ownerId":"tea-cli","serviceDetails":{"runtime":"node","schedule":"0 * * * *"}}`, want: "repo is required when using runtime: node", source: readW6M1169},
		{body: `{"type":"static_site","ownerId":"tea-cli","serviceDetails":{}}`, want: "repo is required when using service type: static_site", source: readW6M1169},
		// A repo sent empty, which is not one left out, or one that is no URL,
		// in the same place. The value is repeated only when it is made of an
		// id's characters. Another host's URL, an SSH URL, and a Git host's
		// page that is no repository answer the same, beside a builder with no
		// runtime too.
		{body: `{"type":"web_service","ownerId":"tea-cli","repo":"","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + ": " + formats, source: readW6436},
		{body: `{"type":"web_service","name":"","ownerId":"tea-cli","repo":"not-a-url","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + ": https://not-a-url" + formats, source: readW6436},
		{body: `{"type":"static_site","ownerId":"tea-cli","repo":"","envVars":[{"key":"","value":"x"}]}`, want: badRepo + ": " + formats, source: readW6436},
		{body: `{"type":"cron_job","ownerId":"tea-cli","repo":"not-a-url","environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"node","schedule":"0 * * * *","numInstances":1}}`, want: badRepo + ": https://not-a-url" + formats, source: inferredW6436},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"ghp_Secret","serviceDetails":{"runtime":"node"}}`, want: badRepo + formats, source: inferredW6436},
		{body: `{"type":"web_service","ownerId":"tea-cli","repo":"not-a-url","serviceDetails":{"runtime":"cobol"}}`, want: "invalid runtime: cobol" + runtimes, source: readW6436},
		{body: `{"type":"web_service","ownerId":"tea-cli","autoDeploy":"bogus","repo":"","serviceDetails":{"runtime":"docker"}}`, want: "invalid autoDeploy: bogus. Valid values are: [yes, no]", source: readW6436},
		{body: `{"type":"web_service","ownerId":"tea-cli","repo":"https://user:ghp_Secret@github.com/acme/app","serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"git@gitlab.com:acme/app.git","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://github.com/acme","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: readW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://github.com/acme/app/tree/main","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: readW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"github.com/acme/app/tree/main","serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"git@github.com:acme","serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"static_site","name":"web","ownerId":"tea-cli","repo":"https://gitlab.com/acme/app/-/tree/main"}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"static_site","name":"web","ownerId":"tea-cli","repo":"https://bitbucket.org/acme/app/src/main"}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://example.com/acme/app","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: readW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"git@github.com:acme/app.git","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: readW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"ssh://git@github.com/acme/app.git","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://codeberg.org/acme/app","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://github.com.example.com/acme/app","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://cursor.com/acme/app","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badRepo + formats, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://codeberg.org/acme/app","builder":"dockerfile"}`, want: badRepo + formats, source: bexRuleW7125},
		// A native runtime with no envSpecificDetails, after the repo and before
		// the env vars.
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"node"}}`, want: noNative, source: readW7116},
		{body: `{"type":"cron_job","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"Python","schedule":"0 * * * *","envSpecificDetails":null}}`, want: noNative, source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli","repo":"https://github.com/acme","serviceDetails":{"runtime":"node"}}`, want: badRepo + formats, source: inferredW7116},
		// An env var with an empty key, wherever it is in the list, after a
		// missing repo and before numInstances and the name. One left out
		// reads the same.
		{body: `{"type":"web_service","ownerId":"tea-cli","envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"node"}}`, want: "repo is required when using runtime: node", source: readW6437},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"node",` + native + `,"numInstances":0}}`, want: emptyKey, source: readW6425},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A","value":"x"},{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey, source: readW6437},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","generateValue":true}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey, source: readW6437},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}]}`, want: emptyKey, source: readW6437},
		{body: `{"type":"cron_job","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"}],"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":1}}`, want: emptyKey, source: readW6437},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"value":"x"}],"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: emptyKey, source: readW6437},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A","value":"x"},{"generateValue":true}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey, source: inferredW6437},
		{body: `{"type":"cobol","ownerId":"tea-cli","envVars":[{"value":"x"}]}`, want: "invalid service type: cobol" + types, source: inferredW6437},
		// A key that breaks Render's rule, in the same place. One only bex
		// refuses keeps bex's words there.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"1 BAD=KEY","value":"x"}],"environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"node",` + native + `}}`, want: badKey, source: readW6437},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A=B","value":"x"}],"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: badKey, source: inferredW6437},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"A","value":"x"},{"key":"1A","value":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: badKey, source: inferredW6437},
		{body: `{"type":"static_site","name":"web","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":".","value":"x"}]}`, want: badKey, source: inferredW6437},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"..A","value":"x"}],"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: "envVars[0].key: invalid environment variable name: must not start with '..'", source: bexRuleW7M1100},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"` + strings.Repeat("A", 254) + `","value":"x"}],"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: "envVars[0].key: environment variable name is longer than 253 characters", source: bexRuleW7M1100},
		// The first bad entry answers, whichever way it is bad.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"1 BAD=KEY","value":"x"},{"key":"","value":"x"}],"environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"docker"}}`, want: badKey, source: readW7116},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"","value":"x"},{"key":"1 BAD=KEY","value":"x"}],"environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"docker"}}`, want: emptyKey, source: readW7116},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"1A","value":"x"}],"environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"docker"}}`, want: badKey, source: readW7116},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"_","value":"x"}],"environmentId":"evm-c0000000000000000000","serviceDetails":{"runtime":"docker"}}`, want: badKey, source: readW7116},
		// numInstances below 1, and any on a cron job or a static site, which
		// judges one below 1 first, before the name.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":0}}`, want: "numInstances is not positive: 0", source: readW6M1169},
		{body: `{"type":"private_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":-1}}`, want: "numInstances is not positive: -1", source: readW6M1173},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":0}}`, want: "numInstances is not positive: 0", source: readW6437},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":1}}`, want: "numInstances is not a valid parameter for static_sites", source: readW6437},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"numInstances":101}}`, want: "numInstances is not a valid parameter for static_sites", source: readW6437},
		{body: `{"type":"cron_job","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":0}}`, want: "numInstances is not a valid parameter for cron_jobs", source: readW6437},
		{body: `{"type":"cron_job","name":"job","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","schedule":"0 * * * *","numInstances":1}}`, want: "numInstances is not a valid parameter for cron_jobs", source: readW6437},
		// numInstances above the limit, in one step with the name.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101}}`, want: "2 errors occurred:\n\t* Name must not be empty\n\t* " + overLimit + "\n\n", source: readW6M1173},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101}}`, want: overLimit, source: inferredW6M1173},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":100}}`, want: "Name must not be empty", source: readW6M1173},
		// A disk beside a numInstances above 1, alone, named or not.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101,` + badDisk + `}}`, want: notScalable, source: readW6M1173},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":101,` + badDisk + `}}`, want: notScalable, source: readW6M1173},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":2,` + badDisk + `}}`, want: notScalable, source: inferredW7116},
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":2,` + badDisk + `}}`, want: notScalable, source: readW7116},
		// A bad disk, after numInstances and the name and before the secret
		// files, its path and its size together. The largest size is bex's, and
		// a size between bex's largest and Render's and bex's reserved paths
		// keep bex's words.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker",` + badDisk + `}}`, want: "Name must not be empty", source: readW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","numInstances":0,` + badDisk + `}}`, want: "numInstances is not positive: 0", source: inferredW6M1169},
		{body: `{"type":"web_service","name":" ","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + badDisk + `}}`, want: badPathAnd("Size (0) must but between 1 and 1000"), source: readW7116},
		{body: `{"type":"web_service","name":" ","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker",` + disk("nope", 6001) + `}}`, want: badPathAnd("Size (6001) must but between 1 and 1000"), source: readW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("/var/data", 6001) + `}}`, want: "Size (6001) must but between 1 and 1000", source: inferredW7116},
		{body: `{"type":"private_service","name":"web","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("Var/data", 1) + `}}`, want: "MountPath must have leading slash", source: inferredW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("/var/data", 0) + `}}`, want: "Size (0) must but between 1 and 1000", source: inferredW6M1169},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("/var/data", 1001) + `}}`, want: "bad request: disk size cannot exceed 1TB (1000GB)", source: bexRuleW7M1100},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("/etc", 1) + `}}`, want: `bad request: mountPath "/etc" is reserved by the platform; mount a subdirectory of it instead`, source: bexRuleW7M1100},
		{body: `{"type":"web_service","name":"left-disk","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker",` + disk("/var/data", 1) + `}}`, want: emptyKey, source: readW7116},
		{body: `{"type":"web_service","name":"left","ownerId":"tea-cli",` + repo + `,"secretFiles":[{"content":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: emptyKey, source: readW7116},
		// A secret file with no name, after a missing name, and once the
		// service is written
		// (TestPGAnUnnamedSecretFileLeavesAServiceWithNoDeploy). One only bex
		// refuses keeps bex's words.
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,` + badFile + `,"serviceDetails":{"runtime":"docker"}}`, want: "Name must not be empty", source: inferredW7116},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"secretFiles":[{"name":"a/b","content":"x"}],"serviceDetails":{"runtime":"docker"}}`, want: "secretFiles[0].name: invalid secret file name: use " + core.SecretFileNameRule, source: bexRuleW7116},
		{body: `{"type":"static_site","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{` + badDisk + `}}`, want: "bad request: a static_site cannot have a disk; disks are supported on web services, private services and background workers", source: bexRuleW7M1100},
		{body: `{"type":"web_service","name":"web","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker","plan":"free",` + badDisk + `}}`, want: freeDisk, source: bexRuleW7M1100},
		// The name, left out or empty; any other passes
		// (TestRenderCreatesPassAnyNameButAnEmptyOne).
		{body: `{"type":"web_service","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"node",` + native + `}}`, want: "Name must not be empty", source: readW6M1169},
		{body: `{"type":"web_service","name":"","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker"}}`, want: "Name must not be empty", source: readW6M1169},
		{body: `{"type":"static_site","ownerId":"tea-cli",` + repo + `}`, want: "Name must not be empty", source: readW6M1169},
	})

	// GraphQL keeps bex's words for the repo, the env var's key, its replicas
	// and the disk.
	checkGraphQLRefusals(t, h, map[string]string{
		`createService(name: "g-web", repo: "not-a-url", runtime: "docker")`:                                                  store.RepoRule,
		`createService(name: "g-web", image: "nginx:1", envVars: [{key: "A=B", value: "x"}])`:                                 "envVars[0].key: invalid environment variable name",
		`createService(name: "g-web", image: "nginx:1", plan: "starter", disk: {name: "data", mountPath: "nope", sizeGB: 1})`: "mountPath must be an absolute path",
		`createService(name: "g-web", image: "nginx:1", envVars: [{key: "", value: "x"}])`:                                    "envVars[0].key: invalid environment variable name",
		`createService(name: "g-web", image: "nginx:1", replicas: 0)`:                                                         "replicas must be 1-100",
		`createService(name: "g-web", image: "nginx:1", replicas: 101)`:                                                       "replicas must be 1-100",
	})

	// A repo of a Git host sent without a scheme is its https URL, as Render
	// stores it (read live 2026-12-29, w7/116).
	const noScheme = `{"type":"web_service","name":"nos","ownerId":"tea-cli","repo":"github.com/acme/app","serviceDetails":{"runtime":"docker"},"dryRun":true}`
	if w := do(t, h, http.MethodPost, "/v1/services", testToken, noScheme); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"repo":"https://github.com/acme/app"`) {
		t.Errorf("POST /v1/services %s = %d %s, want the https URL", noScheme, w.Code, strings.TrimSpace(w.Body.String()))
	}

	// bex's stand-ins for a runtime keep standing in for one, an empty repo
	// beside one reading as left out, and a key Render takes creates.
	for _, body := range []string{
		`{"type":"web_service","name":"img","ownerId":"tea-cli","repo":"","image":{"imagePath":"nginx:alpine","ownerId":""},"dryRun":true}`,
		`{"type":"static_site","name":"cur","ownerId":"tea-cli","repo":"https://cursor.com/codebase/acme/app","dryRun":true}`,
		`{"type":"static_site","name":"lab","ownerId":"tea-cli","repo":"https://gitlab.com/acme/team/app.git","dryRun":true}`,
		`{"type":"web_service","name":"key","ownerId":"tea-cli",` + repo + `,"envVars":[{"key":"_a.B-1","value":"x"},{"key":"-","value":""},{"key":"__","value":""}],"serviceDetails":{"runtime":"docker"},"dryRun":true}`,
		`{"type":"web_service","name":"dsk","ownerId":"tea-cli",` + repo + `,"serviceDetails":{"runtime":"docker",` + disk("/var/data", 1) + `},"dryRun":true}`,
		`{"type":"web_service","name":"img","ownerId":"tea-cli","image":{"imagePath":"nginx:alpine","ownerId":""},"dryRun":true}`,
		`{"type":"web_service","name":"img","ownerId":"tea-cli","image":{"imagePath":"nginx:alpine","ownerId":""},"serviceDetails":{"runtime":"image"},"dryRun":true}`,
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

// TestRenderServiceCreatesAnswerANameInUseInRendersWords is Render's live read
// of a create under a name another service of the workspace has (2026-12-29,
// w7/116) through the composed server: 400 `name: (<name>) already in use`,
// before a secret file with no name. The MCP create tools relay it, and
// GraphQL keeps bex's CONFLICT. A name no service is shown as, which only
// maps onto another's resource name, is one Render takes, and so does bex
// (w6/465).
func TestRenderServiceCreatesAnswerANameInUseInRendersWords(t *testing.T) {
	inWorkspace := func(name, shown string) *appv1alpha1.App {
		a := sampleApp(core.CRName("tea-cli", name))
		a.Namespace = "tea-cli"
		a.Labels = map[string]string{core.LabelTenant: "tea-cli", core.LabelServiceName: name}
		a.Spec.DisplayName = shown
		return a
	}
	base := &core.Base{Client: fakeClient(inWorkspace("web", ""), inWorkspace("my-api", "My API")), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	const (
		web     = "name: (web) already in use"
		badFile = `"secretFiles":[{"name":"","content":"x"}],`
	)
	body := func(name, more string) string {
		return `{"type":"web_service","name":"` + name + `","ownerId":"tea-cli","repo":"https://github.com/acme/app",` + more + `"serviceDetails":{"runtime":"docker"}}`
	}
	checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
		{body: body("web", badFile), want: web, source: readW7116},
		{body: body("web", ""), want: web, source: inferredW7116},
		{body: body("web", `"dryRun":true,`), want: web, source: bexRuleW7123},
		{body: body("My API", ""), want: "name: (My API) already in use", source: inferredW7116},
		{body: body("My API", badFile), want: "name: (My API) already in use", source: inferredW7116},
		{body: body("free", badFile), want: "empty environment variable key", source: readW7116},
	})
	if w := do(t, h, http.MethodPost, "/v1/services", testToken, body("Web", `"dryRun":true,`)); w.Code != http.StatusOK {
		t.Errorf("a create of Web beside web = %d %s, want it taken", w.Code, w.Body.String())
	}

	cs := mcpSessionAs(t, srv, "client-1")
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"runtime": "docker"},
		"create_cron_job":    {"runtime": "docker", "schedule": "0 * * * *"},
		"create_static_site": {"buildCommand": ""},
	} {
		maps.Copy(args, map[string]any{"name": "web", "workspaceId": "tea-cli", "repo": "https://github.com/acme/app"})
		if isError, got := callResult(t, cs, tool, args); !isError || got != "received response code 400: "+web {
			t.Errorf("%s %v = %q (isError %v), want the relayed refusal", tool, args, got, isError)
		}
	}
	checkGraphQLRefusals(t, h, map[string]string{
		`createService(name: "web", image: "nginx:1")`:    `name \"web\" is already in use`,
		`createService(name: "My API", image: "nginx:1")`: `name \"My API\" is already in use`,
	})

	var services appv1alpha1.AppList
	if err := base.Client.List(context.Background(), &services); err != nil || len(services.Items) != 3 {
		t.Fatalf("the refused calls left %d services (%v), want the two there were and the one the secret file's refusal leaves", len(services.Items), err)
	}
}

// unreadableRepos is a Git source that finds no repository: err for each one.
type unreadableRepos struct {
	apps.CloneTokenSource
	err error
}

func (u unreadableRepos) ValidateRepo(context.Context, string, string) (string, int64, error) {
	return "", 0, u.err
}

// TestRenderServiceUpdateAnswersItsRefusalsInRendersWords is Render's live
// read of `PATCH /v1/services/{id}` with a plan it does not know and with a
// repo it does not take or cannot find (2026-12-29, w7/126) through the
// composed server: the create's sentences, the plan, the repo and autoDeploy
// in that order, before the name and the branch, with nothing saved. A service
// already built from another host still takes its own repo, and GraphQL keeps
// bex's words. A rename to a name in use is TestPGRenderNamesAreKeptAsTyped's.
func TestRenderServiceUpdateAnswersItsRefusalsInRendersWords(t *testing.T) {
	const (
		stored  = "https://github.com/acme/app"
		other   = "https://codeberg.org/acme/app"
		formats = ". Accepted formats are: https://github.com/{namespace}/{repository}, https://gitlab.com/{namespace}/{repository}, https://bitbucket.org/{namespace}/{repository}, or https://cursor.com/codebase/{namespace}/{repository}. You may pass in a branch in the branch field."
		badRepo = "passed in repository URL is invalid or unfetchable"
		page    = `"repo":"https://github.com/acme"`

		badPlan       = "invalid plan: nope. valid PaidPlans are [starter, standard, pro, pro_plus, pro_max, 0.5c-512mb, 1c-2g, 2c-4g, 4c-8g, 4c-16g]"
		badAutoDeploy = "invalid autoDeploy: maybe. Valid values are: [yes, no]"
		grantAccess   = " If the repository is private, the workspace's GitHub connection may not have access to it. Connect the repository's owner under the workspace's GitHub connection and grant the bex GitHub app access to it."
	)
	service := func(name, repo string) *appv1alpha1.App {
		a := sampleApp(core.CRName("tea-cli", name))
		a.Namespace = "tea-cli"
		a.Labels = map[string]string{core.LabelTenant: "tea-cli", core.LabelServiceName: name}
		a.Spec.Repo, a.Spec.Branch, a.Spec.Image = repo, "main", ""
		return a
	}
	web, old := service("web", stored), service("old", other)
	base := &core.Base{Client: fakeClient(web, old), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	srv.Apps.GitHub = nil // no test repository is read over the network

	checkRenderRefusals(t, h, http.MethodPatch, "/v1/services/"+web.Name, []renderCreateRefusal{
		{body: `{` + page + `}`, want: badRepo + formats, source: readW7126},
		{body: `{"repo":"https://github.com/acme/app/tree/main"}`, want: badRepo + formats, source: readW7126},
		{body: `{"repo":""}`, want: badRepo + ": " + formats, source: readW7126},
		{body: `{"repo":"not-a-url"}`, want: badRepo + ": https://not-a-url" + formats, source: readW7126},
		{body: `{"repo":"` + other + `"}`, want: badRepo + formats, source: readW7126},
		{body: `{"repo":"git@github.com:acme/app.git"}`, want: badRepo + formats, source: readW7126},
		{body: `{` + page + `,"name":"old"}`, want: badRepo + formats, source: readW7126},
		{body: `{` + page + `,"name":""}`, want: badRepo + formats, source: readW7126},
		{body: `{` + page + `,"branch":"no-such-branch"}`, want: badRepo + formats, source: readW7126},
		{body: `{` + page + `,"dryRun":true}`, want: badRepo + formats, source: bexRuleW7126},
		{body: `{` + page + `,"autoDeploy":"maybe"}`, want: badRepo + formats, source: readW7126},
		// The update's own words for autoDeploy alone are unread: the create's.
		{body: `{"autoDeploy":"maybe"}`, want: badAutoDeploy, source: inferredW7129},
		{body: `{"autoDeploy":"maybe","name":""}`, want: badAutoDeploy, source: inferredW7129},
		{body: `{"autoDeploy":"maybe","repo":"` + stored + `"}`, want: badAutoDeploy, source: inferredW7129},
		{body: `{"autoDeploy":""}`, want: "invalid autoDeploy: . Valid values are: [yes, no]", source: inferredW7129},
		// Render's PaidPlans, less the ones bex does not sell.
		{body: `{"serviceDetails":{"plan":"nope"}}`, want: badPlan, source: readW7126},
		{body: `{` + page + `,"serviceDetails":{"plan":"nope"}}`, want: badPlan, source: readW7126},
		{body: `{"name":"","autoDeploy":"maybe","serviceDetails":{"plan":"nope"}}`, want: badPlan, source: inferredW7129},
	})
	// A repository that is not there, or that the workspace cannot read, which
	// GitHub answers alike: Render's sentence, then how to grant a private one.
	for _, tc := range []struct {
		err                error
		repo, want, source string
	}{
		{github.ErrRepoNotGranted, "https://github.com/acme/missing", badRepo + formats + grantAccess, readW7126},
		{github.ErrNotPublicGit, "https://gitlab.com/acme/missing", badRepo + formats, inferredW7129},
	} {
		srv.Apps.GitHub = unreadableRepos{err: tc.err}
		checkRenderRefusals(t, h, http.MethodPatch, "/v1/services/"+web.Name, []renderCreateRefusal{
			{body: `{"repo":"` + tc.repo + `"}`, want: tc.want, source: tc.source},
			{body: `{"repo":"` + tc.repo + `","dryRun":true}`, want: tc.want, source: bexRuleW7129},
		})
		checkGraphQLRefusals(t, h, map[string]string{
			`setRepo(id: "` + web.Name + `", repo: "` + tc.repo + `")`: strings.TrimPrefix(tc.err.Error(), "bad request: "),
		})
	}
	srv.Apps.GitHub = nil
	if w := do(t, h, http.MethodPatch, "/v1/services/srv-absent", testToken, `{`+page+`}`); w.Code != http.StatusNotFound {
		t.Errorf("PATCH of a page on a service that is not there = %d %s, want 404", w.Code, strings.TrimSpace(w.Body.String()))
	}
	checkGraphQLRefusals(t, h, map[string]string{
		`setRepo(id: "` + web.Name + `", repo: "not-a-url")`: store.RepoRule,
	})

	for _, tc := range []struct{ service, body, repo string }{
		{web.Name, `{"repo":"github.com/acme/app"}`, stored},
		{old.Name, `{"repo":"` + other + `","branch":"release"}`, other},
	} {
		w := do(t, h, http.MethodPatch, "/v1/services/"+tc.service, testToken, tc.body)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"repo":"`+tc.repo+`"`) {
			t.Errorf("PATCH %s = %d %s, want it saved with %s", tc.body, w.Code, strings.TrimSpace(w.Body.String()), tc.repo)
		}
	}
	var after appv1alpha1.App
	if err := base.Client.Get(context.Background(), client.ObjectKeyFromObject(web), &after); err != nil || after.Spec.Repo != stored || after.Spec.Branch != "main" || after.Spec.DisplayName != web.Spec.DisplayName {
		t.Errorf("the refused updates left repo %q, branch %q, name %q (%v)", after.Spec.Repo, after.Spec.Branch, after.Spec.DisplayName, err)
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
		{body: `{"plan":"bogus","version":"1",` + badIP + `}`, want: "not found", status: http.StatusNotFound, source: readW6M1169},
		{body: `{"name":"db","plan":"free","region":"mars"}`, want: "not found", status: http.StatusNotFound, source: readW6M1169},
		{body: `{"name":"db","ownerId":"","plan":"bogus"}`, want: "not found", status: http.StatusNotFound, source: readW6M1169},
		{body: `{"name":"db","ownerId":"tea-other","plan":"bogus","version":"1"}`, want: "not found", status: http.StatusNotFound, source: readW6M1169},
		// The name, left out or blank, before the version.
		{body: `{"ownerId":"tea-cli","plan":"bogus","version":"1",` + badIP + `}`, want: "name is required", source: readW6M1169},
		{body: `{"ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "name is required", source: readW6M1169},
		{body: `{"name":"","ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "name is required", source: readW6M1169},
		// The version, left out, null or blank, before the plan, the allow
		// list and the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","region":"mars"}`, want: "version is required", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","region":"mars"}`, want: "version is required", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","region":"mars",` + badIP + `}`, want: "version is required", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"","region":"mars"}`, want: "version is required", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":null,"region":"mars"}`, want: "version is required", source: readW6424},
		// One it does not take, before the plan and the allow list.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"1","region":"mars",` + badIP + `}`, want: "invalid Postgres major version: 1", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"1","region":"mars",` + badIP + `}`, want: "invalid Postgres major version: 1", source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","version":"16.2"}`, want: "invalid Postgres major version", source: readW6424},
		// The plan, sent blank included, before the allow list and the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"mars",` + badIP + `}`, want: `unknown plan "bogus"` + plans, source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"mars","databaseName":"bad name!"}`, want: `unknown plan "bogus"` + plans, source: readW6424},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"","version":"16"}`, want: `unknown plan ""` + plans, source: readW6M1169},
		{body: `{"name":"db","ownerId":"tea-cli","plan":"Pro 4GB","version":"16"}`, want: "unknown plan" + plans, source: readW6M1169},
		// The allow list, before the region.
		{body: `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"mars",` + badIP + `}`, want: `invalid ip allow list ("bogus" is an invalid CIDR)`, source: readW6M1169},
		{body: `{"name":"db","ownerId":"tea-cli","version":"16","ipAllowList":[{"cidrBlock":"10.0.0.0/8","description":""},{"cidrBlock":"10.0.0.0/33","description":""}]}`, want: "invalid ip allow list (ipAllowList[1].cidrBlock is an invalid CIDR)", source: readW6M1169},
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
			{body: `{"plan":"bogus",` + badIP + `}`, want: "name is required", source: readW6M1169},
			{body: `{"name":"","ownerId":"tea-cli","plan":"bogus"}`, want: "name is required", source: readW6M1169},
			// An owner left out or blank, before the plan.
			{body: `{"name":"kv","plan":"bogus",` + badIP + `}`, want: "ownerId is required", source: readW6M1169},
			{body: `{"name":"kv","ownerId":"","plan":"bogus"}`, want: "ownerId is required", source: readW6M1169},
			// The plan, sent blank included, before the allow list.
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"bogus","maxmemoryPolicy":"bogus",` + badIP + `}`, want: `unknown plan "bogus"` + plans, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-cli","plan":""}`, want: `unknown plan ""` + plans, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"Pro Plus!"}`, want: "unknown plan" + plans, source: readW6M1169},
			// The allow list, before maxmemoryPolicy.
			{body: `{"name":"kv","ownerId":"tea-cli","plan":"free","maxmemoryPolicy":"bogus",` + badIP + `}`, want: `invalid ip allow list ("bogus" is an invalid CIDR)`, source: readW6M1169},
			// maxmemoryPolicy, before persistenceMode.
			{body: `{"name":"kv","ownerId":"tea-cli","maxmemoryPolicy":"bogus","persistenceMode":"bogus"}`, want: `invalid max memory policy "bogus"`, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-cli","maxmemoryPolicy":"All Keys"}`, want: "invalid max memory policy", source: readW6M1169},
			// persistenceMode, before the region.
			{body: `{"name":"kv","ownerId":"tea-cli","persistenceMode":"bogus","region":"mars","environmentId":"evm-c0000000000000000000"}`, want: `invalid persistence mode "bogus"`, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-cli","persistenceMode":""}`, want: `invalid persistence mode ""`, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-other","plan":"bogus","persistenceMode":"bogus"}`, want: `unknown plan "bogus"` + plans, source: readW6M1169},
			{body: `{"name":"kv","ownerId":"tea-other","persistenceMode":"bogus"}`, want: `invalid persistence mode "bogus"`, source: readW6M1169},
			// An owner the caller cannot reach, before the region.
			{body: `{"name":"kv","ownerId":"tea-other","region":"mars"}`, want: "not found", status: http.StatusNotFound, source: readW6M1169},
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
