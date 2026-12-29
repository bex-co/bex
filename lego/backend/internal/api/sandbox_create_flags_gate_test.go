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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// TestSandboxCLIv235FlagsReachNamedAnswersThroughTheComposedServer drives the
// exact bodies and paths the pinned Render CLI v2.35 sends for its sandbox
// flags through the real composed handler — auth gate, Render request
// validator, strict decoding — so a refusal that a bare-mux test proves can
// not be pre-empted by a generic validator or `unknown field` 400 (w2/m263).
// The group routes reach the Service through the same path (w22/m311); with
// no control-plane store they answer a named 503. Each row's code is the one
// GraphQL and MCP answer; REST carries it only when it is in Render's errorCode
// vocabulary (w8/411).
func TestSandboxCLIv235FlagsReachNamedAnswersThroughTheComposedServer(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a refused sandbox request reached OpenSandbox: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)
	srv := NewServer(&core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-a"}, Authz: &fakeChecker{allow: true},
		// An image import takes the export class: a key with a recorded creator.
		KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
	}, Deps{
		SandboxClient:          sandbox.NewClient(upstream.URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter,
	})
	srv.HydraAdminURL = fakeHydraURL(t)
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}

	// Render's OpenAPI of 2026-12-09 lists invalid_idle_timeout_seconds, so REST
	// answers a 59 s idle timeout with the code GraphQL and MCP answer, which
	// both SDKs read (w22/055). It has its own subtest because the table below
	// also accepts a REST answer without a code the pin lacks.
	t.Run("--idle-timeout 59", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(`{"ownerId":"tea-a","idleTimeoutSeconds":59}`))
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var got struct {
			Code   string         `json:"code"`
			Params map[string]any `json:"params"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != http.StatusBadRequest || got.Code != sandbox.CodeInvalidIdleTimeoutSeconds || got.Params["minimumNonZero"] != float64(60) {
			t.Fatalf("= %d %s, want 400 %s with minimumNonZero 60", rec.Code, rec.Body.String(), sandbox.CodeInvalidIdleTimeoutSeconds)
		}
	})

	group := "sbg-aaaaaaaaaaaaaaaaaaag"
	sbx := "sbx-" + strings.Repeat("b", 20)
	// A snapshot's and a build's id must decode as xids (w6/410).
	build, snapshot := "sbb-cccccccccccccccccccg", "snp-dddddddddddddddddddg"
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		// Groups are served since w22/m311; this server has no control-plane
		// store, so a request that names one is a named 503, never a create
		// outside any group and never an unfiltered list.
		{"--group", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","sandboxGroupId":"` + group + `"}`, 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		// A malformed id is refused by the Render gate before the Service, and
		// still carries Render's own code, as GraphQL and MCP do.
		{"--group malformed", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","sandboxGroupId":"nope"}`, 400, "invalid_sandbox_group_id"},
		{"list --group malformed", http.MethodGet, "/v1/sandboxes?ownerId=tea-a&sandboxGroupId=nope", "", 400, "invalid_sandbox_group_id"},
		{"sandbox-groups retrieve malformed", http.MethodGet, "/v1/sandbox-groups/nope", "", 400, "invalid_sandbox_group_id"},
		{"sandbox-groups update malformed", http.MethodPatch, "/v1/sandbox-groups/nope", `{"concurrencyLimit":5}`, 400, "invalid_sandbox_group_id"},
		// The pinned schema requires a concurrencyLimit of at least 1, so the gate
		// refuses these before the Service does; the code is the one GraphQL and
		// MCP answer with (the cross-surface table test drives REST on a bare mux,
		// where only the Service's own check is reachable).
		{"sandbox-groups update limit zero", http.MethodPatch, "/v1/sandbox-groups/" + group, `{"concurrencyLimit":0}`, 400, "SANDBOX_GROUP_LIMIT_INVALID"},
		{"sandbox-groups update limit negative", http.MethodPatch, "/v1/sandbox-groups/" + group, `{"concurrencyLimit":-3}`, 400, "SANDBOX_GROUP_LIMIT_INVALID"},
		{"sandbox-groups update limit absent", http.MethodPatch, "/v1/sandbox-groups/" + group, `{}`, 400, "SANDBOX_GROUP_LIMIT_INVALID"},
		{"--image by id", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","buildId":"` + build + `"}`, 503, "SANDBOX_IMAGES_UNAVAILABLE"},
		{"--image by name", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","buildName":"python"}`, 503, "SANDBOX_IMAGES_UNAVAILABLE"},
		{"unknown plan", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","plan":"2c-2g"}`, 400, "invalid_sandbox_plan"},
		// Render's plans no bex sandbox node can run reach the Service, which
		// refuses them by name with the size each needs (w41/001).
		{"--plan 16c-32g", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","plan":"16c-32g"}`, 400, "invalid_sandbox_plan"},
		{"--plan 32c-64g", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","plan":"32c-64g"}`, 400, "invalid_sandbox_plan"},
		{"--plan 32c-128g", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","plan":"32c-128g"}`, 400, "invalid_sandbox_plan"},
		// w8/312: the gate refuses these before the Service, with the Service's
		// own Render code; another operation's name bound keeps its codeless 400.
		{"--name over 64 characters", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","name":"` + strings.Repeat("q", 65) + `"}`, 400, "invalid_sandbox_name"},
		// Only the length bound is the Service's name rule; a name of the wrong
		// type is a malformed body, as on every other operation.
		{"name of the wrong type", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","name":123}`, 400, ""},
		{"null name", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","name":null}`, 400, ""},
		{"--name sbx- prefix", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","name":"sbx-qa"}`, 400, "invalid_sandbox_name"},
		{"--timeout 30", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","timeoutSeconds":30}`, 400, "invalid_timeout_seconds"},
		{"sandbox-groups images list bad status", http.MethodGet, "/v1/sandbox-groups/" + group + "/builds?status=bogus", "", 400, "invalid_status"},
		{"sandbox-groups images import name over 255", http.MethodPost, "/v1/sandbox-groups/" + group + "/builds", `{"name":"` + strings.Repeat("q", 256) + `","sourceImage":"python:3.13"}`, 400, ""},
		{"list --group", http.MethodGet, "/v1/sandboxes?ownerId=tea-a&sandboxGroupId=" + group, "", 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		{"sandbox-groups list", http.MethodGet, "/v1/sandbox-groups?ownerId=tea-a", "", 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		{"sandbox-groups create", http.MethodPost, "/v1/sandbox-groups", `{"ownerId":"tea-a","name":"agents"}`, 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		{"sandbox-groups retrieve", http.MethodGet, "/v1/sandbox-groups/" + group, "", 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		{"sandbox-groups update", http.MethodPatch, "/v1/sandbox-groups/" + group, `{"concurrencyLimit":5}`, 503, "SANDBOX_GROUPS_UNAVAILABLE"},
		{"sandbox-groups images import", http.MethodPost, "/v1/sandbox-groups/" + group + "/builds", `{"name":"python","sourceImage":"python:3.13"}`, 503, "SANDBOX_IMAGES_UNAVAILABLE"},
		{"sandbox-groups images get", http.MethodGet, "/v1/sandbox-groups/" + group + "/builds/" + build, "", 503, "SANDBOX_IMAGES_UNAVAILABLE"},
		{"sandbox-groups images list", http.MethodGet, "/v1/sandbox-groups/" + group + "/builds", "", 503, "SANDBOX_IMAGES_UNAVAILABLE"},
		// Snapshots are served since w32/m285; this server has no store or
		// sandbox registry to keep them in, so each verb is a named 503, and
		// the gate refuses a malformed field first with the Service's code.
		{"sandboxes snapshots create", http.MethodPost, "/v1/sandboxes/" + sbx + "/snapshots?ownerId=tea-a", `{"kind":"filesystem","name":"gold"}`, 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"sandboxes snapshots list", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a", "", 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"sandboxes snapshots list without ownerId", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots", "", 400, "invalid_owner_id"},
		{"sandboxes snapshots get", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots/" + snapshot, "", 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"sandboxes snapshots delete", http.MethodDelete, "/v1/sandbox-groups/" + group + "/snapshots/" + snapshot, "", 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"--snapshot-id", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","snapshotId":"` + snapshot + `"}`, 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"--from", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","snapshotName":"gold"}`, 503, "SANDBOX_SNAPSHOTS_UNAVAILABLE"},
		{"snapshots create name over 64", http.MethodPost, "/v1/sandboxes/" + sbx + "/snapshots", `{"kind":"filesystem","name":"` + strings.Repeat("q", 65) + `"}`, 400, "invalid_snapshot_name"},
		{"snapshots create unknown kind", http.MethodPost, "/v1/sandboxes/" + sbx + "/snapshots", `{"kind":"memory"}`, 400, "SANDBOX_SNAPSHOT_INVALID"},
		{"snapshots create negative ttl", http.MethodPost, "/v1/sandboxes/" + sbx + "/snapshots", `{"kind":"filesystem","ttlSeconds":-1}`, 400, "SANDBOX_SNAPSHOT_INVALID"},
		{"snapshots list bad status", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=ready", "", 400, "invalid_status"},
		{"snapshots list limit 0", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&limit=0", "", 400, "invalid_limit"},
		{"snapshots list bad cursor", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&cursor=nope", "", 400, "invalid_cursor"},
		{"snapshots get malformed id", http.MethodGet, "/v1/sandbox-groups/" + group + "/snapshots/snp-1", "", 400, "invalid_snapshot_id"},
		{"--snapshot-id malformed", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","snapshotId":"snp-1"}`, 400, "invalid_snapshot_id"},
		{"--from over 64", http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","snapshotName":"` + strings.Repeat("q", 65) + `"}`, 400, "invalid_snapshot_name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+testToken)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var got struct {
				Code    string         `json:"code"`
				Message string         `json:"message"`
				Params  map[string]any `json:"params"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			restCode := tc.code
			if !contract.errorCodes[restCode] {
				restCode = ""
			}
			if rec.Code != tc.status || got.Code != restCode {
				t.Fatalf("= %d %s, want %d %q", rec.Code, rec.Body.String(), tc.status, restCode)
			}
			statuses := []string{"pending", "running", "succeeded", "failed"}
			if strings.Contains(tc.path, "/snapshots") {
				statuses = []string{"creating", "available", "failed"}
			}
			if supported, _ := got.Params["supported"].([]any); tc.code == sandbox.CodeInvalidBuildStatus && fmt.Sprint(supported) != fmt.Sprint(statuses) {
				t.Fatalf("params = %v, want the supported statuses the Service names", got.Params)
			}
			if strings.Contains(got.Message, "unknown field") {
				t.Fatalf("message leaks the wire key: %q", got.Message)
			}
		})
	}
}
