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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/378: through the composed server, the sandbox routes refuse a malformed
// sandbox group id and an unknown status in the words and the order of
// Render's live API (read 2026-12-24 with the reference account's Render CLI
// login). A path's group id is judged first, before the workspace, a limit, a
// cursor, a status and an undeclared parameter: `invalid sandbox group ID`.
// list-sandboxes judges its sandboxGroupId once the workspace is read,
// `invalid sandboxGroupId`, or `sandboxGroupId accepts at most one value`,
// and a status after it, `invalid status "<v>"`, both before a limit and a
// cursor. A blank value is dropped and the one left is read trimmed. A group
// id is malformed without an `sbg-` id's shape or when its xid does not
// decode, as Render decodes it (w6/395).
func TestRenderSandboxRoutesRefuseAGroupIDAndStatusInRendersWords(t *testing.T) {
	handler, _ := portsServerWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: ownerTestWorkspaces{}, Authz: &fakeChecker{allow: true},
	})
	const (
		group       = "sbg-cph1rs3idesc73a2b2mg"
		pathGroup   = "invalid sandbox group ID"
		queryGroup  = "invalid sandboxGroupId"
		onceGroup   = "sandboxGroupId accepts at most one value"
		bogusStatus = `invalid status "bogus"`
	)
	type answer struct {
		status        int
		message, code string
	}
	get := func(t *testing.T, path string) answer {
		t.Helper()
		rec := do(t, handler, http.MethodGet, path, testToken, "")
		var body struct{ Message, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return answer{rec.Code, body.Message, body.Code}
	}
	refused := func(message, code string) answer { return answer{http.StatusBadRequest, message, code} }

	for path, want := range map[string]answer{
		// A malformed group id in the path, on every route that names one.
		"/v1/sandbox-groups/bogus":                                    refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus?ownerId=tea-a":                      refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/SBG-CPH1RS3IDESC73A2B2MG":                 refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-cph1rs3idesc73a2b2m":                  refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/credentials":                        refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/credentials/x":                      refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/credentials/x/versions":             refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/builds":                             refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/builds?limit=abc":                   refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/builds?cursor=bogus":                refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/builds?status=bogus":                refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/builds/sbb-cph1rs3idesc73a2b2mg":    refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots/snp-cph1rs3idesc73a2b2mg": refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		// Render decodes the id as an xid, so one of the right shape whose
		// last character an xid cannot end in is malformed too (w6/395).
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa":                                    refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-cph1rs3idesc73a2b2mh":                                    refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-1234567890abcdefghij":                                    refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/credentials":                        refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/builds?limit=abc":                   refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/snapshots":                          refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/snapshots?ownerId=tea-a":            refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/snapshots/snp-cph1rs3idesc73a2b2mg": refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		// The snapshot list judges its group before its workspace.
		"/v1/sandbox-groups/bogus/snapshots":                                 refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?limit=abc":                       refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?bogus=1":                         refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?ownerId=tea-a":                   refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?ownerId=tea-a&ownerId=tea-cli":   refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?ownerId=tea-a&status=bogus":      refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/bogus/snapshots?ownerId=tea-a&cursor=bogus":      refused(pathGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandbox-groups/" + group + "/snapshots":                         refused("ownerId is required", sandbox.CodeInvalidOwnerID),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&limit=abc": refused(`invalid limit "abc": must be between 1 and 100`, "invalid_limit"),

		// list-sandboxes' sandboxGroupId, once the workspace is read.
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus":                                 refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=SBG-CPH1RS3IDESC73A2B2MG":              refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=sbg-aaaaaaaaaaaaaaaaaaaa":              refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=sbg-1234567890abcdefghij&status=bogus": refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&status=bogus":                    refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&status=bogus&sandboxGroupId=bogus":                    refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&limit=abc":                       refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&limit=abc&sandboxGroupId=bogus":                       refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&cursor=bogus":                    refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&bogus=1":                         refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&sandboxGroupId=%20":              refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=" + group + "&sandboxGroupId=bogus":    refused(onceGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus&sandboxGroupId=" + group:         refused(onceGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=" + group + "&sandboxGroupId=" + group: refused(onceGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=bogus,bogus":                           refused(onceGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=" + group + "," + group:                refused(onceGroup, sandbox.CodeInvalidSandboxGroupID),
		// Both come before the workspace's authorization, as on Render,
		// whose answer for a workspace it does not know is a 404.
		"/v1/sandboxes?ownerId=tea-b&sandboxGroupId=bogus": refused(queryGroup, sandbox.CodeInvalidSandboxGroupID),
		"/v1/sandboxes?ownerId=tea-b&status=bogus":         refused(bogusStatus, ""),
		"/v1/sandboxes?sandboxGroupId=bogus":               refused("ownerId is required", sandbox.CodeInvalidOwnerID),

		// list-sandboxes' status: Render's sentence carries no code.
		"/v1/sandboxes?ownerId=tea-a&status=bogus":                refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=running,bogus":        refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=running&status=bogus": refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=bogus&limit=abc":      refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&limit=abc&status=bogus":      refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=bogus&cursor=bogus":   refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=bogus&bogus=1":        refused(bogusStatus, ""),
		"/v1/sandboxes?ownerId=tea-a&status=bogus&name=x":         refused(bogusStatus, ""),
		// A value not made of an id's characters is not repeated (ADR006).
		"/v1/sandboxes?ownerId=tea-a&status=RUNNING":     refused("invalid status", ""),
		"/v1/sandboxes?ownerId=tea-a&status=a%20b":       refused("invalid status", ""),
		"/v1/sandboxes?ownerId=tea-a&status=%22x%22":     refused("invalid status", ""),
		"/v1/sandboxes?ownerId=tea-a&status=sk-live-M1Z": refused("invalid status", ""),

		// The snapshot and build lists' status carries invalid_status.
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=bogus":                  refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=available&status=bogus": refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=available,bogus":        refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=AVAILABLE":              refused("invalid status", "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=bogus&limit=abc":        refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&limit=abc&status=bogus":        refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=bogus&cursor=bogus":     refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&cursor=bogus&status=bogus":     refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=bogus&bogus=1":          refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-b&status=bogus":                  refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/snapshots?status=bogus":                                refused("ownerId is required", sandbox.CodeInvalidOwnerID),
		"/v1/sandbox-groups/" + group + "/builds?status=bogus":                                   refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/builds?status=pending,bogus":                           refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/builds?status=bogus&limit=abc":                         refused(bogusStatus, "invalid_status"),
		"/v1/sandbox-groups/" + group + "/builds?status=bogus&cursor=bogus":                      refused(bogusStatus, "invalid_status"),
	} {
		if got := get(t, path); got != want {
			t.Errorf("GET %s = %d %q %q, want %d %q %q", path, got.status, got.message, got.code, want.status, want.message, want.code)
		}
	}

	// A blank value is dropped and the one left is read trimmed, and an xid
	// of the right shape is a well-formed id, so none of these is refused.
	for _, path := range []string{
		"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaag",
		"/v1/sandbox-groups/sbg-1234567890abcdefghi0/snapshots?ownerId=tea-a",
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=sbg-aaaaaaaaaaaaaaaaaaag",
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=",
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=%20",
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=%20" + group,
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=&sandboxGroupId=" + group,
		"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=" + group + "&sandboxGroupId=",
		"/v1/sandboxes?ownerId=tea-a&status=",
		"/v1/sandboxes?ownerId=tea-a&status=,",
		"/v1/sandboxes?ownerId=tea-a&status=running,",
		"/v1/sandboxes?ownerId=tea-a&status=%20running",
		"/v1/sandboxes?ownerId=tea-a&status=running&status=suspended",
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=",
		"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&status=%20available",
		"/v1/sandbox-groups/" + group + "/builds?status=",
		"/v1/sandbox-groups/" + group + "/builds?status=pending,%20failed",
	} {
		if got := get(t, path); got.status == http.StatusBadRequest {
			t.Errorf("GET %s = %d %q %q, want it read", path, got.status, got.message, got.code)
		}
	}
}

// w6/410: through the composed server, a snapshot's and a build's id in a
// path are refused in Render's words and place (read live 2026-12-25 with the
// reference account's Render CLI login, under a well-formed group naming
// nothing). Render decodes each as an xid, so `snp-aaaaaaaaaaaaaaaaaaaa` and
// `sbb-aaaaaaaaaaaaaaaaaaaa`, whose twentieth character carries bits past the
// id's 96, are malformed like `bogus`: `invalid snapshot ID`
// (invalid_snapshot_id) and `invalid build ID` with no code. Each is judged
// right after the group id and before the workspace, a limit, an undeclared
// parameter and the group's own lookup, and the same ids ending in `g` are
// well-formed.
func TestRenderSandboxRoutesRefuseASnapshotOrBuildIDInRendersWords(t *testing.T) {
	handler, _ := portsServerWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: ownerTestWorkspaces{}, Authz: &fakeChecker{allow: true},
	})
	const (
		group     = "/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaag"
		snapshot  = "invalid snapshot ID"
		build     = "invalid build ID"
		pathGroup = "invalid sandbox group ID"
	)
	type answer struct {
		status        int
		message, code string
	}
	call := func(t *testing.T, method, path string) answer {
		t.Helper()
		rec := do(t, handler, method, path, testToken, "")
		var body struct{ Message, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return answer{rec.Code, body.Message, body.Code}
	}
	refused := func(message, code string) answer { return answer{http.StatusBadRequest, message, code} }

	for _, tc := range []struct {
		method, path string
		want         answer
	}{
		{http.MethodGet, group + "/snapshots/snp-aaaaaaaaaaaaaaaaaaaa", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/SNP-AAAAAAAAAAAAAAAAAAAG", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus?ownerId=bogus", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus?ownerId=tea-a", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus?ownerId=tea-b", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus?limit=abc", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/snapshots/bogus?foo=1", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodDelete, group + "/snapshots/snp-aaaaaaaaaaaaaaaaaaaa", refused(snapshot, sandbox.CodeInvalidSnapshotID)},
		{http.MethodGet, group + "/builds/sbb-aaaaaaaaaaaaaaaaaaaa", refused(build, "")},
		{http.MethodGet, group + "/builds/bogus", refused(build, "")},
		{http.MethodGet, group + "/builds/SBB-AAAAAAAAAAAAAAAAAAAG", refused(build, "")},
		{http.MethodGet, group + "/builds/bogus?ownerId=bogus", refused(build, "")},
		{http.MethodGet, group + "/builds/bogus?limit=abc", refused(build, "")},
		{http.MethodGet, group + "/builds/bogus?foo=1", refused(build, "")},
		{http.MethodDelete, group + "/builds/sbb-aaaaaaaaaaaaaaaaaaaa", refused(build, "")},
		// The group's id is judged first.
		{http.MethodGet, "/v1/sandbox-groups/sbg-bogus/snapshots/bogus", refused(pathGroup, sandbox.CodeInvalidSandboxGroupID)},
		{http.MethodGet, "/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaaa/builds/bogus", refused(pathGroup, sandbox.CodeInvalidSandboxGroupID)},
	} {
		if got := call(t, tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s = %d %q %q, want %d %q %q", tc.method, tc.path, got.status, got.message, got.code, tc.want.status, tc.want.message, tc.want.code)
		}
	}

	for _, path := range []string{
		group + "/snapshots/snp-aaaaaaaaaaaaaaaaaaag",
		group + "/snapshots/snp-aaaaaaaaaaaaaaaaaaag?ownerId=tea-a",
		group + "/builds/sbb-aaaaaaaaaaaaaaaaaaag",
	} {
		if got := call(t, http.MethodGet, path); got.status == http.StatusBadRequest {
			t.Errorf("GET %s = %d %q %q, want the id read as well-formed", path, got.status, got.message, got.code)
		}
	}
}

// w6/411: through the composed server, a sandbox's reads answer a sandbox
// they cannot find, whatever its id's shape, in the words of Render's live API
// (read 2026-12-24 and 2026-12-25 with the reference account's Render CLI
// login): 404 `not found` on the sandbox and its executions, and 404 `not
// found: sandbox` with sandbox_ingress_not_found on its ports, with no params.
// Render looks a sandbox id up without judging its shape, so `bogus`, an
// upper-case id, one that is no xid and Render's own 25-character shape read
// as a well-formed id naming nothing does, with an `ownerId` of the caller's
// workspace or an undeclared parameter beside it. The writes, which were not
// read, keep the document's pattern and bex's `sandbox not found`. GraphQL and
// MCP answer any id they cannot find in the Service's sentence.
func TestRenderSandboxReadsAnswerASandboxTheyCannotFindInRendersWords(t *testing.T) {
	executions := newConformSandboxStore("tea-cli")
	handler, srv := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: ownerTestWorkspaces{}, Authz: &fakeChecker{allow: true},
	}, Deps{
		SandboxClient:          sandbox.NewClient(fakeOpenSandboxServer(t).URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter,
		SandboxExposedPorts:    &memExposedPorts{},
		SandboxPortsDomain:     portsDomain,
		SandboxExecutions:      executions,
		SandboxRecords:         executions,
	})
	type answer struct {
		status        int
		message, code string
		params        bool
	}
	call := func(t *testing.T, method, path string) answer {
		t.Helper()
		rec := do(t, handler, method, path, testToken, "")
		var body struct {
			Message, Code string
			Params        map[string]any
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return answer{rec.Code, body.Message, body.Code, body.Params != nil}
	}
	sandboxNotFound := answer{status: http.StatusNotFound, message: "not found"}
	portsNotFound := answer{status: http.StatusNotFound, message: "not found: sandbox", code: sandbox.CodeSandboxIngressNotFound}

	for _, id := range []string{
		"bogus",
		"sbx-aaaaaaaaaaaaaaaaaaaa", // no xid
		"sbx-aaaaaaaaaaaaaaaaaaag",
		"SBX-AAAAAAAAAAAAAAAAAAAG",
		"sbx-1cd4gcph1rs3idesc73a2b2mg", // Render's shape
		"a%20b",
	} {
		for path, want := range map[string]answer{
			"/v1/sandboxes/" + id:                                     sandboxNotFound,
			"/v1/sandboxes/" + id + "?ownerId=tea-a":                  sandboxNotFound,
			"/v1/sandboxes/" + id + "?foo=1":                          sandboxNotFound,
			"/v1/sandboxes/" + id + "/execs":                          sandboxNotFound,
			"/v1/sandboxes/" + id + "/execs?foo=1":                    sandboxNotFound,
			"/v1/sandboxes/" + id + "/execs/exe-aaaaaaaaaaaaaaaaaaag": sandboxNotFound,
			"/v1/sandboxes/" + id + "/ports":                          portsNotFound,
			"/v1/sandboxes/" + id + "/ports?ownerId=tea-a":            portsNotFound,
			"/v1/sandboxes/" + id + "/ports/8080":                     portsNotFound,
		} {
			if got := call(t, http.MethodGet, path); got != want {
				t.Errorf("GET %s = %+v, want %+v", path, got, want)
			}
		}
	}

	// The writes keep the document's pattern and bex's sentence.
	for _, tc := range []struct {
		method, path string
		want         answer
	}{
		{http.MethodPost, "/v1/sandboxes/bogus/suspend", answer{status: http.StatusBadRequest, message: `invalid path parameter "sandboxId"`}},
		{http.MethodPut, "/v1/sandboxes/bogus/ports/8080", answer{status: http.StatusBadRequest, message: `invalid path parameter "sandboxId"`}},
		{http.MethodPost, "/v1/sandboxes/sbx-aaaaaaaaaaaaaaaaaaag/suspend", answer{status: http.StatusNotFound, message: "sandbox not found", params: true}},
		{http.MethodDelete, "/v1/sandboxes/sbx-aaaaaaaaaaaaaaaaaaag/ports/8080", answer{status: http.StatusNotFound, message: "sandbox not found", code: sandbox.CodeSandboxIngressNotFound, params: true}},
	} {
		if got := call(t, tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s = %+v, want %+v", tc.method, tc.path, got, tc.want)
		}
	}

	// A sandbox that is there is read.
	rec := do(t, handler, http.MethodPost, "/v1/sandboxes", testToken, `{"ownerId":"tea-cli"}`)
	var created struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &created); rec.Code != http.StatusCreated || err != nil || created.ID == "" {
		t.Fatalf("POST /v1/sandboxes = %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"", "/execs", "/ports"} {
		if got := call(t, http.MethodGet, "/v1/sandboxes/"+created.ID+path); got.status != http.StatusOK {
			t.Errorf("GET /v1/sandboxes/%s%s = %+v, want 200", created.ID, path, got)
		}
	}

	// GraphQL and MCP answer a malformed id as one naming nothing, in the
	// Service's sentence.
	if out := graphqlDo(t, srv, keyOf("client-1"), `{ sandbox(id: "bogus") { id } }`); graphqlCode(out) != "SANDBOX_NOT_FOUND" {
		t.Errorf("GraphQL sandbox(id: bogus) = %v, want SANDBOX_NOT_FOUND", out)
	}
	if res := mcpCall(t, srv, keyOf("client-1"), "list_sandbox_ports", map[string]any{"id": "bogus"}); !res.IsError || !strings.Contains(mcpText(res), "sandbox not found") {
		t.Errorf("MCP list_sandbox_ports(bogus) = %s, want sandbox not found", mcpText(res))
	}
}

// w6/420: through the composed server, a sandbox's reads look the sandbox up
// before they judge a port, an execution id or an ownerId, as Render's live
// API does (read 2026-12-25 with the reference account's Render CLI login).
// A sandbox they cannot find reads the route's 404 whatever port or
// execution id comes with it, and so does an ownerId that names a workspace
// the caller holds no role in, or none at all. A limit and a cursor are
// still judged first. On a sandbox that is there, a port outside 1-65535 is
// Render's documented invalid_port and an execution id it does not hold is
// not found; the caller's own workspace reads it, another one does not. The
// writes, which were not read, keep the gate's port refusal and the 403.
// GraphQL reads an ownerId as REST does.
func TestRenderSandboxReadsLookTheSandboxUpBeforeItsPortExecutionAndOwner(t *testing.T) {
	executions := newConformSandboxStore("tea-cli")
	handler, srv := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: ownerTestWorkspaces{}, Authz: &fakeChecker{allow: true},
	}, Deps{
		SandboxClient:          sandbox.NewClient(fakeOpenSandboxServer(t).URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter,
		SandboxExposedPorts:    &memExposedPorts{},
		SandboxPortsDomain:     portsDomain,
		SandboxExecutions:      executions,
		SandboxRecords:         executions,
	})
	type answer struct {
		status        int
		message, code string
	}
	call := func(t *testing.T, method, path string) answer {
		t.Helper()
		rec := do(t, handler, method, path, testToken, "")
		var body struct{ Message, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return answer{rec.Code, body.Message, body.Code}
	}
	const (
		stranger = "tea-aaaaaaaaaaaaaaaaaaag" // a well-formed workspace id the caller is not in
		execID   = "exe-aaaaaaaaaaaaaaaaaaag"
	)
	sandboxNotFound := answer{status: http.StatusNotFound, message: "not found"}
	portsNotFound := answer{status: http.StatusNotFound, message: "not found: sandbox", code: sandbox.CodeSandboxIngressNotFound}

	for _, id := range []string{"bogus", "sbx-aaaaaaaaaaaaaaaaaaag"} {
		for path, want := range map[string]answer{
			"/ports/0":                            portsNotFound,
			"/ports/abc":                          portsNotFound,
			"/ports/70000":                        portsNotFound,
			"/ports/abc?foo=1":                    portsNotFound,
			"/ports/0?ownerId=bogus":              portsNotFound,
			"/ports/abc?ownerId=" + stranger:      portsNotFound,
			"/ports/8080?ownerId=" + stranger:     portsNotFound,
			"/ports?ownerId=bogus":                portsNotFound,
			"/execs/bogus":                        sandboxNotFound,
			"/execs/bogus?foo=1":                  sandboxNotFound,
			"/execs/bogus?ownerId=bogus":          sandboxNotFound,
			"/execs/bogus?ownerId=" + stranger:    sandboxNotFound,
			"/execs/" + execID + "?ownerId=bogus": sandboxNotFound,
			"/execs?ownerId=bogus":                sandboxNotFound,
			"/execs?ownerId=" + stranger:          sandboxNotFound,
			"?ownerId=bogus":                      sandboxNotFound,
			"?ownerId=" + stranger:                sandboxNotFound,
			"?ownerId=":                           sandboxNotFound,
			// A limit and a cursor are judged before the sandbox is looked up.
			"/execs?limit=abc":                {status: http.StatusBadRequest, message: `invalid limit: "abc"`},
			"/execs?limit=abc&ownerId=bogus":  {status: http.StatusBadRequest, message: `invalid limit: "abc"`},
			"/execs?limit=0":                  {status: http.StatusBadRequest, message: "invalid limit: must be at least 1"},
			"/execs?cursor=zzz":               {status: http.StatusBadRequest, message: `invalid cursor: "zzz"`},
			"/execs?ownerId=bogus&cursor=zzz": {status: http.StatusBadRequest, message: `invalid cursor: "zzz"`},
		} {
			if got := call(t, http.MethodGet, "/v1/sandboxes/"+id+path); got != want {
				t.Errorf("GET /v1/sandboxes/%s%s = %+v, want %+v", id, path, got, want)
			}
		}
	}

	// A sandbox that is there, with one execution.
	rec := do(t, handler, http.MethodPost, "/v1/sandboxes", testToken, `{"ownerId":"tea-cli"}`)
	var created struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &created); rec.Code != http.StatusCreated || err != nil || created.ID == "" {
		t.Fatalf("POST /v1/sandboxes = %d %s", rec.Code, rec.Body)
	}
	executions.waitSandboxSettled(t, created.ID)
	stopped := conformEpoch.Add(time.Minute)
	executions.mu.Lock()
	executions.execs[execID] = store.SandboxExecution{
		ID: execID, WorkspaceID: "tea-cli", SandboxID: created.ID, Type: "runs", Operation: "sync",
		Command: "true", Subject: "client-1", StartedAt: conformEpoch, StoppedAt: &stopped,
	}
	executions.mu.Unlock()
	box := "/v1/sandboxes/" + created.ID
	for path, want := range map[string]answer{
		"/ports/0":                          {status: http.StatusBadRequest, message: "port 0 is outside the supported range: use a port from 1 to 65535", code: sandbox.CodeSandboxPortInvalid},
		"/ports/70000":                      {status: http.StatusBadRequest, message: "port 70000 is outside the supported range: use a port from 1 to 65535", code: sandbox.CodeSandboxPortInvalid},
		"/ports/abc":                        {status: http.StatusBadRequest, message: "port must be an integer from 1 to 65535", code: sandbox.CodeSandboxPortInvalid},
		"/execs/bogus":                      {status: http.StatusNotFound, message: "sandbox execution not found"},
		"/execs/a%00b":                      {status: http.StatusNotFound, message: "sandbox execution not found"},
		"/execs/" + strings.ToUpper(execID): {status: http.StatusNotFound, message: "sandbox execution not found"},
		"?ownerId=" + stranger:              sandboxNotFound,
		"/execs?ownerId=" + stranger:        sandboxNotFound,
		"/execs/" + execID + "?ownerId=" + stranger: sandboxNotFound,
		"/ports?ownerId=" + stranger:                portsNotFound,
		"/ports/8080?ownerId=" + stranger:           portsNotFound,
		"/ports/abc?ownerId=" + stranger:            portsNotFound,
	} {
		if got := call(t, http.MethodGet, box+path); got != want {
			t.Errorf("GET %s%s = %+v, want %+v", box, path, got, want)
		}
	}
	for _, path := range []string{"", "?ownerId=tea-cli", "/execs", "/execs?ownerId=tea-cli", "/execs/" + execID, "/execs/" + execID + "?ownerId=tea-cli", "/ports", "/ports?ownerId=tea-cli"} {
		if got := call(t, http.MethodGet, box+path); got.status != http.StatusOK {
			t.Errorf("GET %s%s = %+v, want 200", box, path, got)
		}
	}

	// The writes keep the gate's port refusal and the 403 of a workspace the
	// caller is not in.
	for _, tc := range []struct {
		method, path string
		want         answer
	}{
		{http.MethodPut, "/v1/sandboxes/sbx-aaaaaaaaaaaaaaaaaaag/ports/abc", answer{status: http.StatusBadRequest, message: "port must be an integer from 1 to 65535", code: sandbox.CodeSandboxPortInvalid}},
		{http.MethodDelete, "/v1/sandboxes/sbx-aaaaaaaaaaaaaaaaaaag/ports/0", answer{status: http.StatusBadRequest, message: "port 0 is outside the supported range: use a port from 1 to 65535", code: sandbox.CodeSandboxPortInvalid}},
		{http.MethodPost, box + "/suspend?ownerId=" + stranger, answer{status: http.StatusForbidden, message: "forbidden"}},
	} {
		if got := call(t, tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s = %+v, want %+v", tc.method, tc.path, got, tc.want)
		}
	}

	// GraphQL reads a workspace the caller is not in as REST does. MCP judges
	// the workspaceId a call names before any tool runs, in Render's MCP
	// words, as for every tool.
	if out := graphqlDo(t, srv, keyOf("client-1"), `{ sandbox(id: "`+created.ID+`", ownerId: "`+stranger+`") { id } }`); graphqlCode(out) != "SANDBOX_NOT_FOUND" {
		t.Errorf("GraphQL sandbox(ownerId: %s) = %v, want SANDBOX_NOT_FOUND", stranger, out)
	}
	if out := graphqlDo(t, srv, keyOf("client-1"), `{ sandboxExecution(id: "`+created.ID+`", executionId: "`+execID+`", ownerId: "`+stranger+`") { id } }`); graphqlCode(out) != "SANDBOX_NOT_FOUND" {
		t.Errorf("GraphQL sandboxExecution(ownerId: %s) = %v, want SANDBOX_NOT_FOUND", stranger, out)
	}
	if res := mcpCall(t, srv, keyOf("client-1"), "list_sandbox_ports", map[string]any{"id": created.ID, "workspaceId": stranger}); !res.IsError || !strings.Contains(mcpText(res), "cannot access workspace "+stranger) {
		t.Errorf("MCP list_sandbox_ports(workspaceId: %s) = %s, want cannot access workspace", stranger, mcpText(res))
	}
}
