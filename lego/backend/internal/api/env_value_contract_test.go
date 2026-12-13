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
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m803: every env-var and secret-file write takes exactly Render's input
// shapes on REST, GraphQL and MCP. A variable is one of a string value ("" a
// value) or generateValue: true; a JSON null value is no value, so it can
// neither wipe a stored variable to "" nor stop a generate, delete or rename
// that carries it. A sparse secret-file write carries content ("" a file); a
// delete or a rename carries none. Each refusal leaves the whole secret store
// byte-identical.

const (
	// contractKeyValueID is the Key Value store the harness holds.
	contractKeyValueID = "red-census"
	contractPostgresID = "dpg-census"
	contractKey        = "QA_KEEP"
	contractValue      = "important-value"
	contractFile       = "qa.txt"
	contractContent    = "important-file"
	contractCode       = "ENVIRONMENT_VALUE_INPUT_INVALID"
)

// contractEntry is one variable or file entry; a nil field is a JSON null.
// GraphQL sends entries as variables, as graphql-go parses no null literal.
type contractEntry map[string]any

// json is a copy of the entry for one request.
func (e contractEntry) json() map[string]any { return maps.Clone(e) }

// without is the entry less one field, as a single-key write names the key in
// its path or its own argument.
func (e contractEntry) without(field string) map[string]any {
	out := e.json()
	delete(out, field)
	return out
}

// contractOutcome is what a write answered: whether it was refused, and the
// refusal's machine code where the surface carries one.
type contractOutcome struct {
	refused bool
	code    string
	detail  string
}

// contractHarness is one composed server holding a service, a build source and
// an environment group in one workspace.
type contractHarness struct {
	t      *testing.T
	h      http.Handler
	mcp    *mcp.ClientSession
	store  *memSecretStore
	bdsID  string
	groups int
	// groupID is the env group the write census creates on first use.
	groupID string
	// fixtureIDs are the ids of the project, environment, webhook endpoint and
	// disk the harness seeds in tea-cli, by resource kind.
	fixtureIDs map[resourceKind]string
	// sandboxes is the sandbox store behind the harness's sandbox groups.
	sandboxes *conformSandboxStore
	base      *core.Base
}

// fixtureID is the id of the harness's fixture resource of a kind, created on
// first use for the kinds the other tests do not need.
func (c *contractHarness) fixtureID(k resourceKind) string {
	c.t.Helper()
	if id, ok := c.fixtureIDs[k]; ok {
		return id
	}
	switch k {
	case kindRegistryCredential:
		rec := do(c.t, c.h, "POST", "/v1/registrycredentials", testToken,
			`{"name":"ghcr","registry":"GITHUB","username":"octo","authToken":"tok","ownerId":"tea-cli"}`)
		var made struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != http.StatusOK {
			c.t.Fatalf("create registry credential = %d %s", rec.Code, rec.Body)
		}
		c.fixtureIDs[k] = made.ID
	case kindSandboxGroup:
		for id := range c.sandboxes.groups {
			c.fixtureIDs[k] = id
		}
	case kindSandboxCredential:
		rec := do(c.t, c.h, "POST", "/v1/sandbox-groups/"+c.fixtureID(kindSandboxGroup)+"/credentials", testToken,
			`{"id":"`+sandboxCredentialID+`","domain":"api.example.com","value":"s3cr3t","injection":{"type":"header","name":"Authorization","template":"Bearer ${SECRET}"}}`)
		if rec.Code != http.StatusCreated {
			c.t.Fatalf("create sandbox group credential = %d %s", rec.Code, rec.Body)
		}
		c.fixtureIDs[k] = sandboxCredentialID
	case kindUserNotifications:
		// Personal preferences belong to a person: the harness's API key is
		// attributed to one.
		c.base.KeyCreators = attributedKeys{}
		c.base.Workspace.(fakeWorkspace)["alice"] = "tea-cli"
		c.fixtureIDs[k] = "user"
	case kindWorkspaceBilling:
		c.base.KeyCreators = attributedKeys{}
		c.fixtureIDs[k] = "tea-cli"
	default:
		c.t.Fatalf("no fixture of kind %d", k)
	}
	return c.fixtureIDs[k]
}

func newContractHarness(t *testing.T) *contractHarness {
	t.Helper()
	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelAppID: ids.New(ids.Service), core.LabelServiceName: "web", core.LabelTenant: "tea-cli"}
	bdsID := ids.New(ids.BuildSource)
	bds := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: bdsID, Namespace: "default",
			Labels: map[string]string{store.LabelAppID: bdsID, core.LabelTenant: "tea-cli"}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/mono"},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: contractKeyValueID, Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-cli", core.LabelWorkspace: "tea-cli"}},
		Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"},
	}
	pg := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: contractPostgresID, Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-cli", core.LabelWorkspace: "tea-cli"}},
		Spec:   appv1alpha1.DatabaseSpec{Name: "orders", Plan: "basic-256mb", Version: "17"},
		Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "17"},
	}
	at := time.Unix(1_000_000, 0).UTC()
	fixtureIDs := map[resourceKind]string{kindProject: ids.New(ids.Project), kindEnvironment: ids.New(ids.Environment), kindWebhook: ids.New(ids.Webhook)}
	envStorageID := ids.EnvironmentStorageID(fixtureIDs[kindEnvironment])
	pes := newConformProjectEnvStore()
	pes.projects[fixtureIDs[kindProject]] = store.Project{ID: fixtureIDs[kindProject], TenantID: "tea-cli", Name: "alpha", CreatedAt: at, UpdatedAt: at}
	pes.envs[envStorageID] = store.Environment{ID: envStorageID, ProjectID: fixtureIDs[kindProject], TenantID: "tea-cli",
		Name: "prod", CreatedAt: at, UpdatedAt: at, ProtectedStatus: "unprotected"}
	whs := newConformWebhookStore()
	whs.endpoints[fixtureIDs[kindWebhook]] = store.WebhookEndpoint{ID: fixtureIDs[kindWebhook], TenantID: "tea-cli", Name: "hook",
		URL: "https://example.com/hook", Secret: "whsec_a", Enabled: true, CreatedAt: at, UpdatedAt: at}
	dks := newConformDiskStore()
	disk, _ := dks.CreateDisk(context.Background(), "tea-cli", "web", "data", "/data", 1)
	fixtureIDs[kindDisk] = disk.ID
	base := &core.Base{Client: fakeClient(web, bds, kv, pg), Namespace: "default", Authz: &fakeChecker{allow: true}, Workspace: fakeWorkspace{"client-1": "tea-cli"},
		Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }}
	st := newMemSecretStore()
	sbs := newConformSandboxStore("tea-cli")
	var defaultGroup string
	for id := range sbs.groups {
		defaultGroup = id
	}
	h, srv := serverWith(t, base, Deps{Secrets: st, EnvGroupsStore: envgroupstest.New(), ProjectsStore: pes, EnvironmentsStore: pes, WebhookStore: whs, Store: dks,
		RegistryCredsStore: newFakeRCStore(), NotificationsStore: &ownerPolicyStore{rows: map[string]store.NotificationOwnerPolicy{}},
		WorkspaceStore: &writeCensusWorkspaceStore{}, BillingInfo: &writeCensusBillingInfo{}, Billing: writeCensusBillingProvider{},
		SandboxClient: sandbox.NewClient("http://127.0.0.1:1"), SandboxGroups: sbs, SandboxImages: &sandbox.Images{Store: sbs},
		SandboxSnapshots: &sandbox.Snapshots{Store: sbs}, SandboxExecutions: sbs, SandboxRecords: sbs, SandboxCredentials: newConformSandboxCredStore("tea-cli", defaultGroup)})
	// The harness caller reads a webhook's signing secret omitted, where the
	// pinned schema requires it (webhooks/service.go toView): only /v1/webhooks
	// goes to a handler that records its violations, and the test fails on any
	// other than that one.
	muxes, err := srv.composedMuxes()
	if err != nil {
		t.Fatal(err)
	}
	excusedTB := &recordingTB{TB: t}
	excused := validatingRenderResponses(excusedTB, muxes.rest, srv.wrapMuxes(muxes), unconfiguredSources(srv)...)
	t.Cleanup(func() {
		for _, violation := range excusedTB.errors {
			if !strings.Contains(violation, `/secret: property "secret" is missing`) {
				t.Errorf("a /v1/webhooks response broke the pinned schema beyond the redacted secret: %s", violation)
			}
		}
	})
	validated := h
	h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/webhooks") {
			excused.ServeHTTP(w, r)
			return
		}
		validated.ServeHTTP(w, r)
	})
	return &contractHarness{t: t, h: h, mcp: mcpSessionAs(t, srv, "client-1"), store: st, bdsID: bdsID, fixtureIDs: fixtureIDs, sandboxes: sbs, base: base}
}

func (c *contractHarness) rest(method, path string, body any) contractOutcome {
	c.t.Helper()
	raw := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		raw = string(b)
	}
	rec := do(c.t, c.h, method, path, testToken, raw)
	if rec.Code < 300 {
		return contractOutcome{}
	}
	if rec.Code != http.StatusBadRequest {
		c.t.Fatalf("%s %s %s = %d %s, want 2xx or 400", method, path, raw, rec.Code, rec.Body)
	}
	var answer struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return contractOutcome{refused: true, code: answer.Code, detail: rec.Body.String()}
}

func (c *contractHarness) gql(query string, variables map[string]any) contractOutcome {
	c.t.Helper()
	body, _ := json.Marshal(map[string]any{"query": query, "variables": variables})
	rec := do(c.t, c.h, "POST", "/graphql", testToken, string(body))
	if rec.Code != http.StatusOK {
		c.t.Fatalf("graphql http %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Errors []struct {
			Message    string         `json:"message"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		c.t.Fatal(err)
	}
	if len(out.Errors) == 0 {
		return contractOutcome{}
	}
	code, _ := out.Errors[0].Extensions["code"].(string)
	return contractOutcome{refused: true, code: code, detail: out.Errors[0].Message}
}

func (c *contractHarness) tool(name string, args map[string]any) contractOutcome {
	c.t.Helper()
	res, err := c.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return contractOutcome{refused: true, detail: err.Error()}
	}
	if !res.IsError {
		return contractOutcome{}
	}
	var text strings.Builder
	for _, content := range res.Content {
		if tc, ok := content.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	code := ""
	if strings.Contains(text.String(), contractCode) {
		code = contractCode
	}
	return contractOutcome{refused: true, code: code, detail: text.String()}
}

// snapshot is a deep copy of every map the secret store holds.
func (c *contractHarness) snapshot() map[string]map[string]string {
	out := make(map[string]map[string]string, len(c.store.m))
	for path, data := range c.store.m {
		out[path] = maps.Clone(data)
	}
	return out
}

// read reveals one stored variable or file through REST; ok is false when it
// is not stored.
func (c *contractHarness) read(path string) (string, bool) {
	c.t.Helper()
	rec := do(c.t, c.h, "GET", path, testToken, "")
	if rec.Code == http.StatusNotFound {
		return "", false
	}
	var got struct {
		Value   *string `json:"value"`
		Content *string `json:"content"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		c.t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
	}
	if got.Content != nil {
		return *got.Content, true
	}
	if got.Value == nil {
		c.t.Fatalf("GET %s carried no value: %s", path, rec.Body)
	}
	return *got.Value, true
}

func (c *contractHarness) mustWrite(what string, outcome contractOutcome) {
	c.t.Helper()
	if outcome.refused {
		c.t.Fatalf("%s refused: %s", what, outcome.detail)
	}
}

// contractTarget is one owner of an environment: a service, a build source or
// an environment group, with its reset and its writers.
type contractTarget struct {
	name string
	// reset stores contractKey and contractFile with their values, and nothing
	// else, and returns the owner's REST base path (a fresh group each time).
	reset func(c *contractHarness) string
	// varWriters and fileWriters write one entry; id is the owner's id.
	varWriters  []contractWriter
	fileWriters []contractWriter
}

type contractWriter struct {
	name string
	// sparse marks a patch writer, the only one that takes delete and fromKey.
	sparse bool
	// coded marks a surface whose refusal carries the machine code: GraphQL,
	// MCP and bex's own REST routes (Render's REST error body carries only
	// its own errorCode vocabulary, w8/411).
	coded bool
	write func(c *contractHarness, base, id string, e contractEntry) contractOutcome
}

func serviceLikeTarget(name string, base func(*contractHarness) string) contractTarget {
	return contractTarget{
		name: name,
		reset: func(c *contractHarness) string {
			path := base(c)
			c.mustWrite("reset env", c.rest("PUT", path+"/env-vars", []map[string]any{{"key": contractKey, "value": contractValue}}))
			c.mustWrite("reset files", c.rest("PUT", path+"/secret-files", []map[string]any{{"name": contractFile, "content": contractContent}}))
			return path
		},
		varWriters: []contractWriter{
			{name: "REST PATCH environment", sparse: true, coded: true, write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PATCH", base+"/environment", map[string]any{"saveMode": "save_only", "envVars": []any{e.json()}})
			}},
			{name: "REST PUT env-vars", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PUT", base+"/env-vars", []any{e.json()})
			}},
			{name: "REST PUT env-vars/{key}", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PUT", base+"/env-vars/"+e["key"].(string), e.without("key"))
			}},
			{name: "GraphQL patchServiceEnvironment", sparse: true, coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.gql(`mutation($e: [EnvironmentEnvVarPatchInput!]) { patchServiceEnvironment(serviceId:"`+id+`", saveMode:"save_only", envVars:$e) { rolledOut } }`, map[string]any{"e": []any{e.json()}})
			}},
			{name: "GraphQL setEnvVars", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.gql(`mutation($e: [EnvVarInput!]!) { setEnvVars(serviceId:"`+id+`", envVars:$e) }`, map[string]any{"e": []any{e.json()}})
			}},
			{name: "GraphQL setEnvVar", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.gql(`mutation($value: String, $generateValue: Boolean) { setEnvVar(serviceId:"`+id+`", key:"`+e["key"].(string)+`", value:$value, generateValue:$generateValue) }`, e.without("key"))
			}},
			{name: "MCP patch_service_environment", sparse: true, coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.tool("patch_service_environment", map[string]any{"serviceId": id, "saveMode": "save_only", "envVars": []any{e.json()}})
			}},
			{name: "MCP update_env_vars", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.tool("update_env_vars", map[string]any{"serviceId": id, "envVars": []any{e.json()}})
			}},
			{name: "MCP set_env_var", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				args := e.json()
				args["serviceId"] = id
				return c.tool("set_env_var", args)
			}},
		},
		fileWriters: []contractWriter{
			{name: "REST PATCH environment", sparse: true, write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PATCH", base+"/environment", map[string]any{"saveMode": "save_only", "secretFiles": []any{e.json()}})
			}},
			{name: "REST PUT secret-files", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PUT", base+"/secret-files", []any{e.json()})
			}},
			{name: "GraphQL patchServiceEnvironment", sparse: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.gql(`mutation($f: [EnvironmentSecretFilePatchInput!]) { patchServiceEnvironment(serviceId:"`+id+`", saveMode:"save_only", secretFiles:$f) { rolledOut } }`, map[string]any{"f": []any{e.json()}})
			}},
			{name: "MCP patch_service_environment", sparse: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.tool("patch_service_environment", map[string]any{"serviceId": id, "saveMode": "save_only", "secretFiles": []any{e.json()}})
			}},
			{name: "REST PUT secret-files/{name}", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
				return c.rest("PUT", base+"/secret-files/"+e["name"].(string), e.without("name"))
			}},
			{name: "GraphQL setSecretFile", write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				return c.gql(`mutation($content: String) { setSecretFile(serviceId:"`+id+`", name:"`+e["name"].(string)+`", content:$content) }`, e.without("name"))
			}},
			{name: "MCP set_secret_file", write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
				args := e.json()
				args["serviceId"] = id
				return c.tool("set_secret_file", args)
			}},
		},
	}
}

var envGroupTarget = contractTarget{
	name: "environment group",
	reset: func(c *contractHarness) string {
		c.groups++
		rec := do(c.t, c.h, "POST", "/v1/env-groups", testToken, fmt.Sprintf(
			`{"name":"contract-%d","ownerId":"tea-cli","envVars":[{"key":%q,"value":%q}],"secretFiles":[{"name":%q,"content":%q}]}`,
			c.groups, contractKey, contractValue, contractFile, contractContent))
		var group struct {
			ID string `json:"id"`
		}
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &group) != nil {
			c.t.Fatalf("create group = %d %s", rec.Code, rec.Body)
		}
		return "/v1/env-groups/" + group.ID
	},
	varWriters: []contractWriter{
		{name: "REST PATCH contents", sparse: true, coded: true, write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
			return c.rest("PATCH", base+"/contents", map[string]any{"saveMode": "save_only", "envVars": []any{e.json()}})
		}},
		{name: "REST PUT env-vars", coded: true, write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
			return c.rest("PUT", base+"/env-vars", []any{e.json()})
		}},
		{name: "REST PUT env-vars/{key}", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
			return c.rest("PUT", base+"/env-vars/"+e["key"].(string), e.without("key"))
		}},
		{name: "GraphQL patchEnvGroupEnvironment", sparse: true, coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.gql(`mutation($e: [EnvGroupVarPatchInput!]) { patchEnvGroupEnvironment(id:"`+id+`", saveMode:"save_only", envVars:$e) { revision } }`, map[string]any{"e": []any{e.json()}})
		}},
		{name: "GraphQL setEnvGroupVars", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.gql(`mutation($e: [EnvGroupVarInput!]!) { setEnvGroupVars(id:"`+id+`", envVars:$e) }`, map[string]any{"e": []any{e.json()}})
		}},
		{name: "GraphQL setEnvGroupVar", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.gql(`mutation($value: String, $generateValue: Boolean) { setEnvGroupVar(id:"`+id+`", key:"`+e["key"].(string)+`", value:$value, generateValue:$generateValue) }`, e.without("key"))
		}},
		{name: "MCP patch_env_group_environment", sparse: true, coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.tool("patch_env_group_environment", map[string]any{"id": id, "saveMode": "save_only", "envVars": []any{e.json()}})
		}},
		{name: "MCP update_env_group_vars", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.tool("update_env_group_vars", map[string]any{"id": id, "envVars": []any{e.json()}})
		}},
		{name: "MCP set_env_group_var", coded: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			args := e.json()
			args["id"] = id
			return c.tool("set_env_group_var", args)
		}},
	},
	fileWriters: []contractWriter{
		{name: "REST PATCH contents", sparse: true, write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
			return c.rest("PATCH", base+"/contents", map[string]any{"saveMode": "save_only", "secretFiles": []any{e.json()}})
		}},
		{name: "GraphQL patchEnvGroupEnvironment", sparse: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.gql(`mutation($f: [EnvGroupSecretFilePatchInput!]) { patchEnvGroupEnvironment(id:"`+id+`", saveMode:"save_only", secretFiles:$f) { revision } }`, map[string]any{"f": []any{e.json()}})
		}},
		{name: "MCP patch_env_group_environment", sparse: true, write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.tool("patch_env_group_environment", map[string]any{"id": id, "saveMode": "save_only", "secretFiles": []any{e.json()}})
		}},
		{name: "REST PUT secret-files/{name}", write: func(c *contractHarness, base, _ string, e contractEntry) contractOutcome {
			return c.rest("PUT", base+"/secret-files/"+e["name"].(string), e.without("name"))
		}},
		{name: "GraphQL setEnvGroupSecretFile", write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			return c.gql(`mutation($content: String) { setEnvGroupSecretFile(id:"`+id+`", name:"`+e["name"].(string)+`", content:$content) }`, e.without("name"))
		}},
		{name: "MCP set_env_group_secret_file", write: func(c *contractHarness, _, id string, e contractEntry) contractOutcome {
			args := e.json()
			args["id"] = id
			return c.tool("set_env_group_secret_file", args)
		}},
	},
}

func contractTargets() []contractTarget {
	return []contractTarget{
		serviceLikeTarget("service", func(*contractHarness) string { return "/v1/services/web" }),
		serviceLikeTarget("build source", func(c *contractHarness) string { return "/v1/build-sources/" + c.bdsID }),
		envGroupTarget,
	}
}

// contractShape is one entry and what every writer that takes it must do.
type contractShape struct {
	name  string
	entry contractEntry
	// sparse marks a shape only a patch writer takes (delete, fromKey).
	sparse bool
	// check is nil for a refusal, which must change nothing; otherwise it
	// checks what an accepted write stored.
	check func(c *contractHarness, base string) error
}

func storedAs(want string) func(*contractHarness, string) error {
	return func(c *contractHarness, base string) error {
		if got, ok := c.read(base + "/env-vars/" + contractKey); !ok || got != want {
			return fmt.Errorf("%s = %q (stored %v), want %q", contractKey, got, ok, want)
		}
		return nil
	}
}

func generated(c *contractHarness, base string) error {
	if got, ok := c.read(base + "/env-vars/" + contractKey); !ok || len(got) != 44 || got == contractValue {
		return fmt.Errorf("%s = %q (stored %v), want a fresh 44-character value", contractKey, got, ok)
	}
	return nil
}

var envVarShapes = []contractShape{
	{name: "null value alone", entry: contractEntry{"key": contractKey, "value": nil}},
	{name: "no value and no generateValue", entry: contractEntry{"key": contractKey}},
	{name: "generateValue false and no value", entry: contractEntry{"key": contractKey, "generateValue": false}},
	{name: "empty value with generateValue", entry: contractEntry{"key": contractKey, "value": "", "generateValue": true}},
	{name: "a value with generateValue", entry: contractEntry{"key": contractKey, "value": "abc", "generateValue": true}},
	{name: "null value with generateValue", entry: contractEntry{"key": contractKey, "value": nil, "generateValue": true}, check: generated},
	{name: "generateValue alone", entry: contractEntry{"key": contractKey, "generateValue": true}, check: generated},
	{name: "an empty value", entry: contractEntry{"key": contractKey, "value": ""}, check: storedAs("")},
	{name: "delete with a null value", sparse: true, entry: contractEntry{"key": contractKey, "delete": true, "value": nil},
		check: func(c *contractHarness, base string) error {
			if got, ok := c.read(base + "/env-vars/" + contractKey); ok {
				return fmt.Errorf("%s = %q, want it deleted", contractKey, got)
			}
			return nil
		}},
	{name: "rename with a null value", sparse: true, entry: contractEntry{"key": "QA_RENAMED", "fromKey": contractKey, "value": nil},
		check: func(c *contractHarness, base string) error {
			got, ok := c.read(base + "/env-vars/QA_RENAMED")
			if _, left := c.read(base + "/env-vars/" + contractKey); !ok || got != contractValue || left {
				return fmt.Errorf("QA_RENAMED = %q (stored %v), %s left %v; want the value moved", got, ok, contractKey, left)
			}
			return nil
		}},
}

var secretFileShapes = []contractShape{
	{name: "no content", entry: contractEntry{"name": contractFile}},
	{name: "null content", entry: contractEntry{"name": contractFile, "content": nil}},
	{name: "delete with empty content", sparse: true, entry: contractEntry{"name": contractFile, "delete": true, "content": ""}},
	{name: "delete with null content", sparse: true, entry: contractEntry{"name": contractFile, "delete": true, "content": nil},
		check: func(c *contractHarness, base string) error {
			if got, ok := c.read(base + "/secret-files/" + contractFile); ok {
				return fmt.Errorf("%s = %q, want it deleted", contractFile, got)
			}
			return nil
		}},
	{name: "rename with null content", sparse: true, entry: contractEntry{"name": "renamed.txt", "fromName": contractFile, "content": nil},
		check: func(c *contractHarness, base string) error {
			got, ok := c.read(base + "/secret-files/renamed.txt")
			if _, left := c.read(base + "/secret-files/" + contractFile); !ok || got != contractContent || left {
				return fmt.Errorf("renamed.txt = %q (stored %v), %s left %v; want the content moved", got, ok, contractFile, left)
			}
			return nil
		}},
	{name: "rename with empty content", sparse: true, entry: contractEntry{"name": "renamed.txt", "fromName": contractFile, "content": ""}},
	{name: "empty content", entry: contractEntry{"name": contractFile, "content": ""},
		check: func(c *contractHarness, base string) error {
			if got, ok := c.read(base + "/secret-files/" + contractFile); !ok || got != "" {
				return fmt.Errorf("%s = %q (stored %v), want an empty file", contractFile, got, ok)
			}
			return nil
		}},
}

func TestEnvValueContractAcrossSurfaces(t *testing.T) {
	c := newContractHarness(t)
	run := func(t *testing.T, target contractTarget, w contractWriter, shape contractShape, refusalCode string) {
		c.t = t
		base := target.reset(c)
		before := c.snapshot()
		outcome := w.write(c, base, base[strings.LastIndex(base, "/")+1:], shape.entry)
		if shape.check != nil {
			if outcome.refused {
				t.Fatalf("refused: %s", outcome.detail)
			}
			if err := shape.check(c, base); err != nil {
				t.Fatal(err)
			}
			return
		}
		if !outcome.refused {
			t.Fatal("accepted, want a 400")
		}
		if w.coded && refusalCode != "" && outcome.code != refusalCode {
			t.Errorf("code = %q (%s), want %s", outcome.code, outcome.detail, refusalCode)
		}
		if after := c.snapshot(); !maps.EqualFunc(before, after, maps.Equal) {
			t.Errorf("the refusal changed the store:\nbefore %v\nafter  %v", before, after)
		}
	}
	for _, target := range contractTargets() {
		for _, w := range target.varWriters {
			for _, shape := range envVarShapes {
				if shape.sparse && !w.sparse {
					continue
				}
				t.Run(target.name+"/"+w.name+"/"+shape.name, func(t *testing.T) { run(t, target, w, shape, contractCode) })
			}
		}
		for _, w := range target.fileWriters {
			for _, shape := range secretFileShapes {
				if shape.sparse && !w.sparse {
					continue
				}
				t.Run(target.name+"/"+w.name+"/file "+shape.name, func(t *testing.T) { run(t, target, w, shape, "") })
			}
		}
	}
}

// The creates take the same variable shapes. A service create is a dry run:
// toEnvVars, which every create shares, resolves before it, and its stored
// values are TestEnvVarInput*'s; a group create is real and read back.
func TestEnvValueContractOnCreates(t *testing.T) {
	c := newContractHarness(t)
	creates := []struct {
		name  string
		coded bool
		// create sends one entry; base finds the created group's REST path,
		// nil for a service dry run.
		create func(c *contractHarness, n int, e contractEntry) (outcome contractOutcome, base func() string)
	}{
		{name: "REST POST /v1/services", create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			return c.rest("POST", "/v1/services?dryRun=true", map[string]any{
				"type": "web_service", "name": fmt.Sprintf("contract-%d", n), "ownerId": "tea-cli",
				"image":          map[string]any{"ownerId": "tea-cli", "imagePath": "nginx:alpine"},
				"serviceDetails": map[string]any{"runtime": "image", "plan": "free"},
				"envVars":        []any{e.json()},
			}), nil
		}},
		{name: "GraphQL createService", coded: true, create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			return c.gql(fmt.Sprintf(`mutation($e: [EnvVarInput]) { createService(ownerId:"tea-cli", name:"contract-%d", type:"web_service", image:"nginx:alpine", plan:"free", dryRun:true, envVars:$e) { id } }`, n),
				map[string]any{"e": []any{e.json()}}), nil
		}},
		{name: "MCP create_web_service", coded: true, create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			return c.tool("create_web_service", map[string]any{
				"name": fmt.Sprintf("contract-%d", n), "runtime": "image", "image": "nginx:alpine", "dryRun": true, "envVars": []any{e.json()},
			}), nil
		}},
		{name: "REST POST /v1/env-groups", create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			name := fmt.Sprintf("contract-%d", n)
			return c.rest("POST", "/v1/env-groups", map[string]any{"name": name, "ownerId": "tea-cli", "envVars": []any{e.json()}}), c.groupPath(name)
		}},
		{name: "GraphQL createEnvGroup", coded: true, create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			name := fmt.Sprintf("contract-%d", n)
			return c.gql(fmt.Sprintf(`mutation($e: [EnvGroupVarInput!]) { createEnvGroup(name:%q, ownerId:"tea-cli", envVars:$e) { id } }`, name),
				map[string]any{"e": []any{e.json()}}), c.groupPath(name)
		}},
		{name: "MCP create_env_group", coded: true, create: func(c *contractHarness, n int, e contractEntry) (contractOutcome, func() string) {
			name := fmt.Sprintf("contract-%d", n)
			return c.tool("create_env_group", map[string]any{"name": name, "envVars": []any{e.json()}}), c.groupPath(name)
		}},
	}
	n := 0
	for _, create := range creates {
		for _, shape := range envVarShapes {
			if shape.sparse {
				continue
			}
			t.Run(create.name+"/"+shape.name, func(t *testing.T) {
				c.t = t
				n++
				before := c.snapshot()
				outcome, base := create.create(c, n, shape.entry)
				if shape.check == nil {
					if !outcome.refused {
						t.Fatal("accepted, want a 400")
					}
					if create.coded && outcome.code != contractCode {
						t.Errorf("code = %q (%s), want %s", outcome.code, outcome.detail, contractCode)
					}
					if after := c.snapshot(); !maps.EqualFunc(before, after, maps.Equal) {
						t.Errorf("the refusal changed the store:\nbefore %v\nafter  %v", before, after)
					}
					return
				}
				if outcome.refused {
					t.Fatalf("refused: %s", outcome.detail)
				}
				if base != nil {
					if err := shape.check(c, base()); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

// Secret-file create items carry content on every group-create surface, as
// Render's schemas require [name, content] on each item: a missing or null
// content is refused and changes nothing, while an explicit "" stores a real
// empty file. The service creates pin this at their schema gate (REST), their
// NonNull input (GraphQL) and their required tool property (MCP); this test
// pins the same agreement for groups, whose MCP create decoded plain strings
// and stored an empty file for a content-less item.
func TestEnvGroupSecretFileCreateContract(t *testing.T) {
	c := newContractHarness(t)
	c.t = t
	n := 0
	creates := []struct {
		name   string
		create func(name string, files []any) contractOutcome
	}{
		{name: "REST POST /v1/env-groups", create: func(name string, files []any) contractOutcome {
			return c.rest("POST", "/v1/env-groups", map[string]any{"name": name, "ownerId": "tea-cli", "secretFiles": files})
		}},
		{name: "GraphQL createEnvGroup", create: func(name string, files []any) contractOutcome {
			return c.gql(fmt.Sprintf(`mutation($f: [EnvGroupSecretFileInput!]) { createEnvGroup(name:%q, ownerId:"tea-cli", secretFiles:$f) { id } }`, name),
				map[string]any{"f": files})
		}},
		{name: "MCP create_env_group", create: func(name string, files []any) contractOutcome {
			return c.tool("create_env_group", map[string]any{"name": name, "secretFiles": files})
		}},
	}
	shapes := []struct {
		name  string
		files []any
		// check is nil for a refusal, which must change nothing; otherwise it
		// reads back what an accepted create stored.
		check func(base string) error
	}{
		{name: "no content", files: []any{map[string]any{"name": "qa.txt"}}},
		{name: "null content", files: []any{map[string]any{"name": "qa.txt", "content": nil}}},
		{name: "empty content", files: []any{map[string]any{"name": "qa.txt", "content": ""}},
			check: func(base string) error {
				if got, ok := c.read(base + "/secret-files/qa.txt"); !ok || got != "" {
					return fmt.Errorf("qa.txt = %q (stored %v), want a stored empty file", got, ok)
				}
				return nil
			}},
	}
	for _, create := range creates {
		for _, shape := range shapes {
			t.Run(create.name+"/"+shape.name, func(t *testing.T) {
				c.t = t
				n++
				name := fmt.Sprintf("file-contract-%d", n)
				before := c.snapshot()
				outcome := create.create(name, shape.files)
				if shape.check == nil {
					if !outcome.refused {
						t.Fatal("accepted, want a 400")
					}
					if after := c.snapshot(); !maps.EqualFunc(before, after, maps.Equal) {
						t.Errorf("the refusal changed the store:\nbefore %v\nafter %v", before, after)
					}
					return
				}
				if outcome.refused {
					t.Fatalf("refused: %s", outcome.detail)
				}
				if err := shape.check(c.groupPath(name)()); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// groupPath finds a created group by name, once the create has run.
func (c *contractHarness) groupPath(name string) func() string {
	return func() string {
		c.t.Helper()
		for _, g := range gql(c.t, c.h, `{ envGroups(ownerId:"tea-cli") { id name } }`)["envGroups"].([]any) {
			if g := g.(map[string]any); g["name"] == name {
				return "/v1/env-groups/" + g["id"].(string)
			}
		}
		c.t.Fatalf("no group named %s", name)
		return ""
	}
}

// attributedKeys says every API key was minted by one person (w2/124).
type attributedKeys struct{}

func (attributedKeys) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	return "alice", clientID != "alice", nil
}
