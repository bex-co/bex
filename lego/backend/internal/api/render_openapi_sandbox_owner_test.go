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
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// ownerTestWorkspaces makes the caller a member of tea-cli, its default, and
// tea-a, so a list that read the default in place of the workspace it names
// would show.
type ownerTestWorkspaces struct{}

func (ownerTestWorkspaces) Tenant(context.Context, core.Identity) (string, bool) {
	return "tea-cli", true
}

func (ownerTestWorkspaces) IsMember(_ context.Context, _ core.Identity, workspace string) (bool, error) {
	return workspace == "tea-cli" || workspace == "tea-a", nil
}

// w6/366: through the composed server, Render's sandbox lists read their
// ownerId as Render's live API does (read 2026-12-24 with the reference
// account's Render CLI login). A list that names no workspace, or only blank
// ones, answers 400 `ownerId is required`, and one that names two answers
// `ownerId accepts at most one value`, both invalid_owner_id, before an
// undeclared parameter, a limit, a status, a cursor, a sandbox group and a
// name. A blank value beside the workspace is dropped, and the one left is
// read trimmed: the list is that workspace's, never the caller's default.
func TestRenderSandboxListsReadTheirOwnerAsRenderDoes(t *testing.T) {
	handler, _ := portsServerWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: ownerTestWorkspaces{}, Authz: &fakeChecker{allow: true},
	})
	const (
		required = "ownerId is required"
		once     = "ownerId accepts at most one value"
		group    = "sbg-cph1rs3idesc73a2b2mg"
	)
	answer := func(t *testing.T, path string) (int, string, string) {
		t.Helper()
		rec := do(t, handler, http.MethodGet, path, testToken, "")
		var body struct{ Message, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, body.Code
	}

	created := do(t, handler, http.MethodPost, "/v1/sandboxes", testToken, `{"ownerId":"tea-a"}`)
	var sb struct{ ID string }
	if err := json.Unmarshal(created.Body.Bytes(), &sb); err != nil || created.Code != http.StatusCreated || sb.ID == "" {
		t.Fatalf("create in tea-a = %d %s", created.Code, created.Body)
	}

	for _, list := range []string{"/v1/sandboxes", "/v1/sandbox-groups", "/v1/sandbox-groups/" + group + "/snapshots"} {
		for query, want := range map[string]string{
			"":                                  required,
			"?ownerId=":                         required,
			"?ownerId=%20":                      required,
			"?ownerId=%20&ownerId=":             required,
			"?bogus=1":                          required,
			"?limit=abc":                        required,
			"?limit=0":                          required,
			"?limit=101":                        required,
			"?limit=-1":                         required,
			"?limit=":                           required,
			"?status=bogus":                     required,
			"?cursor=bogus":                     required,
			"?sandboxGroupId=bogus":             required,
			"?sandboxGroupId=" + group:          required,
			"?name=x":                           required,
			"?ownerId=tea-a&ownerId=tea-cli":    once,
			"?ownerId=tea-a&ownerId=tea-a":      once,
			"?ownerId=tea-a&ownerId=b&limit=-1": once,
			"?status=bogus&ownerId=a&ownerId=b": once,
		} {
			if code, got, errCode := answer(t, list+query); code != http.StatusBadRequest || got != want || errCode != sandbox.CodeInvalidOwnerID {
				t.Errorf("GET %s%s = %d %q %q, want 400 %q %s", list, query, code, got, errCode, want, sandbox.CodeInvalidOwnerID)
			}
		}
		// A workspace named once, beside blank values or padded, passes to
		// the list.
		for _, query := range []string{"?ownerId=&ownerId=tea-a", "?ownerId=tea-a&ownerId=%20", "?ownerId=%20tea-a"} {
			if code, got, _ := answer(t, list+query); code == http.StatusBadRequest && (got == required || got == once) {
				t.Errorf("GET %s%s = %d %q, want the workspace read", list, query, code, got)
			}
		}
	}

	// The list is the named workspace's.
	for _, query := range []string{"?ownerId=tea-a", "?ownerId=&ownerId=tea-a", "?ownerId=tea-a&ownerId=", "?ownerId=%20tea-a%20"} {
		rec := do(t, handler, http.MethodGet, "/v1/sandboxes"+query, testToken, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"`+sb.ID+`"`) {
			t.Errorf("GET /v1/sandboxes%s = %d %s, want tea-a's %s", query, rec.Code, rec.Body, sb.ID)
		}
	}
	if rec := do(t, handler, http.MethodGet, "/v1/sandboxes?ownerId=tea-cli", testToken, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), sb.ID) {
		t.Errorf("GET /v1/sandboxes?ownerId=tea-cli = %d %s, want the default workspace's, without %s", rec.Code, rec.Body, sb.ID)
	}

	// Once the workspace is named, the rest is judged as before.
	for query, want := range map[string]string{
		"limit=abc":            `invalid limit: "abc"`,
		"limit=0":              "invalid limit: must be at least 1",
		"limit=101":            "invalid limit: too large",
		"sandboxGroupId=bogus": "",
		"status=bogus":         "",
	} {
		code, got, _ := answer(t, "/v1/sandboxes?ownerId=tea-a&"+query)
		if code != http.StatusBadRequest || got == required || got == once || (want != "" && got != want) {
			t.Errorf("GET /v1/sandboxes?ownerId=tea-a&%s = %d %q, want 400 %q", query, code, got, want)
		}
	}
}
