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

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// renderRenameGroup is Render's dashboard operation, sent unchanged
// (docs/render-artifacts/sandbox-groups.md, w1/m760).
const renderRenameGroup = `mutation updateSandboxGroupName($id: String!, $name: String!) { updateSandboxGroup(id: $id, patch: { name: $name }) { id name } }`

// gqlRefusal is the first error of a GraphQL answer, as a client reads it.
type gqlRefusal struct {
	Message    string
	Extensions map[string]any
}

func (f *groupPagesFixture) refusal(t *testing.T, ctx context.Context, doc string, vars map[string]any) gqlRefusal {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: f.schema, RequestString: doc, VariableValues: vars, Context: ctx})
	if len(res.Errors) == 0 {
		t.Fatalf("%s %v answered %v, want a refusal", doc, vars, res.Data)
	}
	return gqlRefusal{Message: res.Errors[0].Message, Extensions: res.Errors[0].Extensions}
}

func (f *groupPagesFixture) storedLimit(t *testing.T, id string) int {
	t.Helper()
	g, err := f.st.SandboxGroup(context.Background(), f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return g.ConcurrencyLimit
}

func (f *groupPagesFixture) storedName(t *testing.T, id string) string {
	t.Helper()
	g, err := f.st.SandboxGroup(context.Background(), f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return g.Name
}

// w1/m760 t001/t002: Render's own operation renames a group and answers its
// new name; a taken name is create's refusal word for word; the name follows
// create's rule; the limit update is unchanged and an update of neither is
// refused; nothing is written by a refused update.
func TestGroupRenameIsRendersPatchWithCreatesRefusal(t *testing.T) {
	f := newGroupPagesFixture(t)
	ctx := dashboardCtx("id-a", "")
	alpha, beta := f.createGroup(t, "alpha"), f.createGroup(t, "beta")

	data, code := f.query(t, ctx, renderRenameGroup, map[string]any{"id": alpha.ID, "name": "gamma"})
	if code != "" {
		t.Fatalf("Render's rename = %s", code)
	}
	if got := data["updateSandboxGroup"]; !reflect.DeepEqual(got, map[string]any{"id": alpha.ID, "name": "gamma"}) {
		t.Fatalf("Render's rename answered %v, want {id, name: gamma}", got)
	}
	if name := f.storedName(t, alpha.ID); name != "gamma" {
		t.Fatalf("stored name = %q, want gamma", name)
	}

	// A taken name is the refusal create gives for the same name: code,
	// message and field.
	created := f.refusal(t, ctx, `mutation($n: String!) { createSandboxGroup(name: $n) { id } }`, map[string]any{"n": "beta"})
	renamed := f.refusal(t, ctx, renderRenameGroup, map[string]any{"id": alpha.ID, "name": "beta"})
	if created.Extensions["code"] != CodeSandboxGroupNameTaken || !reflect.DeepEqual(created, renamed) {
		t.Fatalf("rename to a taken name = %+v, want create's %+v", renamed, created)
	}
	if name := f.storedName(t, alpha.ID); name != "gamma" {
		t.Fatalf("the refused rename stored %q", name)
	}

	// The name follows create's rule, with create's refusal.
	for label, name := range map[string]string{"empty": "", "padded": " gamma2", "long": strings.Repeat("a", 101), "control": "a\tb"} {
		create := f.refusal(t, ctx, `mutation($n: String!) { createSandboxGroup(name: $n) { id } }`, map[string]any{"n": name})
		rename := f.refusal(t, ctx, renderRenameGroup, map[string]any{"id": alpha.ID, "name": name})
		if rename.Extensions["code"] != CodeSandboxGroupNameInvalid || !reflect.DeepEqual(create, rename) {
			t.Errorf("%s name: rename = %+v, want create's %+v", label, rename, create)
		}
	}

	// The limit update is unchanged and leaves the name alone.
	data, code = f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 3) { name concurrencyLimit } }`, map[string]any{"id": beta.ID})
	if code != "" || !reflect.DeepEqual(data["updateSandboxGroup"], map[string]any{"name": "beta", "concurrencyLimit": 3}) {
		t.Fatalf("limit update = %v %s, want beta at 3", data, code)
	}
	// Both in one call; a refused part writes neither.
	data, code = f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 4, patch: { name: "delta" }) { name concurrencyLimit } }`, map[string]any{"id": beta.ID})
	if code != "" || !reflect.DeepEqual(data["updateSandboxGroup"], map[string]any{"name": "delta", "concurrencyLimit": 4}) {
		t.Fatalf("rename with a limit = %v %s, want delta at 4", data, code)
	}
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 0, patch: { name: "epsilon" }) { id } }`, map[string]any{"id": beta.ID}); code != CodeSandboxGroupLimitInvalid {
		t.Fatalf("rename with a limit of 0 = %s, want %s", code, CodeSandboxGroupLimitInvalid)
	}
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 9, patch: { name: "gamma" }) { id } }`, map[string]any{"id": beta.ID}); code != CodeSandboxGroupNameTaken {
		t.Fatalf("rename to a taken name with a limit = %s, want %s", code, CodeSandboxGroupNameTaken)
	}
	if g, _ := f.st.SandboxGroup(context.Background(), f.ws, beta.ID); g.Name != "delta" || g.ConcurrencyLimit != 4 {
		t.Fatalf("refused updates left %q at %d, want delta at 4", g.Name, g.ConcurrencyLimit)
	}

	// An update that names neither is refused, whatever the patch spells.
	for _, doc := range []string{
		`mutation($id: String!) { updateSandboxGroup(id: $id) { id } }`,
		`mutation($id: String!) { updateSandboxGroup(id: $id, patch: {}) { id } }`,
	} {
		if _, code := f.query(t, ctx, doc, map[string]any{"id": beta.ID}); code != CodeSandboxGroupUpdateEmpty {
			t.Errorf("%s = %s, want %s", doc, code, CodeSandboxGroupUpdateEmpty)
		}
	}
}

// workspaceRoles is costRoleChecker over several workspaces: each
// workspace's members and their roles.
type workspaceRoles map[string]map[string]string

func (w workspaceRoles) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	for workspace, roles := range w {
		if object == core.WorkspaceObject(workspace) {
			return costRoleChecker{workspace: workspace, roles: roles}.Check(ctx, subject, relation, object)
		}
	}
	return false, nil
}

// w1/m760 DoD 3: a rename needs what the limit update needs. A Viewer is
// refused as the limit update refuses them; a member of another workspace, and
// any caller naming a group that is not there, get the very answer an unknown
// id gets, so a refusal says nothing about another workspace's groups.
func TestGroupRenameNeedsTheGroupUpdatesAccess(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "viewer-1": f.ws, "dev-1": f.ws, "id-b": f.other}
	f.svc.Base.Authz = workspaceRoles{
		f.ws:    {"id-a": "admin", "viewer-1": "viewer", "dev-1": "developer"},
		f.other: {"id-b": "admin"},
	}
	g := f.createGroup(t, "alpha")
	limitUpdate := `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 2) { id } }`
	rename := func(subject, id string) gqlRefusal {
		return f.refusal(t, dashboardCtx(subject, ""), renderRenameGroup, map[string]any{"id": id, "name": "taken-over"})
	}

	viewer := rename("viewer-1", g.ID)
	if limit := f.refusal(t, dashboardCtx("viewer-1", ""), limitUpdate, map[string]any{"id": g.ID}); !reflect.DeepEqual(viewer, limit) || viewer.Extensions["code"] != "FORBIDDEN" {
		t.Errorf("a Viewer's rename = %+v, want the limit update's %+v", viewer, limit)
	}

	// To every caller, a group it cannot see (another workspace's) answers
	// exactly what an id naming no group answers: an admin and a Viewer of
	// this workspace about the other's group, its member about this one's.
	theirs, err := f.st.CreateSandboxGroup(context.Background(), f.other, "theirs", store.SandboxGroupRegion, "", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	unknown := ids.New(ids.SandboxGroup)
	for subject, hidden := range map[string]string{"id-a": theirs.ID, "viewer-1": theirs.ID, "id-b": g.ID} {
		missing, foreign := rename(subject, unknown), rename(subject, hidden)
		// The same answer once each names its own id.
		if foreign.Extensions["id"] == hidden {
			foreign.Extensions["id"] = unknown
		}
		if !reflect.DeepEqual(foreign, missing) {
			t.Errorf("%s renaming a group it cannot see = %+v, want an unknown id's %+v", subject, foreign, missing)
		}
		if limit := f.refusal(t, dashboardCtx(subject, ""), limitUpdate, map[string]any{"id": hidden}); limit.Extensions["code"] != foreign.Extensions["code"] {
			t.Errorf("%s: the limit update of a group it cannot see = %+v, the rename %+v", subject, limit, foreign)
		}
	}
	if missing := rename("id-b", unknown); missing.Extensions["code"] != CodeSandboxGroupNotFound {
		t.Errorf("a member renaming an unknown id = %+v, want %s", missing, CodeSandboxGroupNotFound)
	}
	if got, _ := f.st.SandboxGroup(context.Background(), f.other, theirs.ID); got.Name != "theirs" {
		t.Fatalf("a refused rename stored %q in the other workspace", got.Name)
	}
	if name := f.storedName(t, g.ID); name != "alpha" {
		t.Fatalf("a refused rename stored %q", name)
	}

	// Render's dashboard gates the rename with the group's one
	// updateSandboxGroup permission, which its SDK references give an Admin
	// alone (w2/143): a Developer is refused as the limit update refuses it,
	// and an Admin renames.
	dev := rename("dev-1", g.ID)
	if limit := f.refusal(t, dashboardCtx("dev-1", ""), limitUpdate, map[string]any{"id": g.ID}); !reflect.DeepEqual(dev, limit) || dev.Extensions["code"] != "FORBIDDEN" {
		t.Errorf("a Developer's rename = %+v, want the limit update's %+v", dev, limit)
	}
	if name := f.storedName(t, g.ID); name != "alpha" {
		t.Fatalf("a Developer's refused rename stored %q", name)
	}
	if _, code := f.query(t, dashboardCtx("id-a", ""), renderRenameGroup, map[string]any{"id": g.ID, "name": "renamed"}); code != "" {
		t.Fatalf("an Admin's rename = %s", code)
	}
	if name := f.storedName(t, g.ID); name != "renamed" {
		t.Fatalf("stored name = %q, want renamed", name)
	}
}

// w2/143: a sandbox group's update needs a workspace Admin, as Render's SDK
// references say of updateGroup: "Sandbox lifecycle and snapshots: Read &
// write. Additionally, the API key must belong to an admin of the associated
// workspace." On REST, GraphQL and MCP alike, a Developer's session, a
// Developer's key, and a key whose own tuple still says Admin while its
// creator is a Developer now (the creator ceiling) are refused a limit change,
// which leaves the limit as it was; an Admin's session and an Admin's key
// change it.
func TestOnlyAnAdminUpdatesASandboxGroup(t *testing.T) {
	f := newGroupPagesFixture(t)
	roles := map[string]string{
		"id-a": "admin", "dev-1": "developer",
		"key-admin": "admin", "key-dev": "developer", "key-demoted": "admin",
	}
	members := fakeWorkspace{}
	for subject := range roles {
		members[subject] = f.ws
	}
	f.svc.Base.Workspace = members
	f.svc.Base.Authz = workspaceRoles{f.ws: roles}
	f.svc.Base.KeyCreators = coretest.KeyCreators{"key-admin": "id-a", "key-dev": "dev-1", "key-demoted": "dev-1"}
	g := f.createGroup(t, "alpha")

	callers := []struct {
		name    string
		ctx     context.Context
		allowed bool
	}{
		{"a Developer's session", sessionCtx("dev-1"), false},
		{"a Developer's key", apiKeyCtx("key-dev"), false},
		{"a key whose creator is now a Developer", apiKeyCtx("key-demoted"), false},
		{"an Admin's session", sessionCtx("id-a"), true},
		{"an Admin's key", apiKeyCtx("key-admin"), true},
	}
	// Each surface sets the limit as ctx's caller and returns the refusal
	// code, "" when it applied.
	surfaces := []struct {
		name string
		set  func(ctx context.Context, limit int) string
	}{
		{"REST", func(ctx context.Context, limit int) string {
			req := httptest.NewRequest(http.MethodPatch, "/v1/sandbox-groups/"+g.ID, strings.NewReader(fmt.Sprintf(`{"concurrencyLimit":%d}`, limit))).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				return ""
			}
			var refusal struct{ Code string }
			_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
			return fmt.Sprintf("%d %s", rec.Code, refusal.Code)
		}},
		{"GraphQL", func(ctx context.Context, limit int) string {
			_, code := f.query(t, ctx, `mutation($id: String!, $l: Int!) { updateSandboxGroup(id: $id, concurrencyLimit: $l) { id } }`, map[string]any{"id": g.ID, "l": limit})
			return code
		}},
		{"MCP", func(ctx context.Context, limit int) string {
			d := mcpDriver{t: t, client: mcpClientAs(t, f.svc, ctx)}
			return d.call("update_sandbox_group", map[string]any{"id": g.ID, "concurrencyLimit": limit}).Code
		}},
	}
	want := map[string]string{
		"REST":    "403 FORBIDDEN",
		"GraphQL": "FORBIDDEN",
		"MCP":     "FORBIDDEN",
	}

	limit := 10
	for _, surface := range surfaces {
		for _, c := range callers {
			before := f.storedLimit(t, g.ID)
			limit++
			got := surface.set(c.ctx, limit)
			after := f.storedLimit(t, g.ID)
			switch {
			case c.allowed && (got != "" || after != limit):
				t.Errorf("%s: %s's limit change = %q, stored %d, want it applied as %d", surface.name, c.name, got, after, limit)
			case !c.allowed && (got != want[surface.name] || after != before):
				t.Errorf("%s: %s's limit change = %q, stored %d, want %q and %d kept", surface.name, c.name, got, after, want[surface.name], before)
			}
		}
	}
}

// w1/m760 DoD 4: REST and MCP keep Render's public update, the limit alone.
// A REST body with a name and no limit answers what it answered before the
// rename existed, and changes nothing.
func TestGroupRenameStaysOffRESTAndMCP(t *testing.T) {
	f := newGroupFixture(t)
	g := f.createGroup(t, "alpha")
	// Render's request body has no name: the strict decoding refuses the
	// unknown field before the update runs, as it did before the rename.
	code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+g.ID, `{"name":"renamed"}`)
	var refusal struct{ ID, Message string }
	_ = json.Unmarshal([]byte(body), &refusal)
	if code != http.StatusBadRequest || refusal.ID != "bad_request" || refusal.Message != `request body contains unknown field "name"` {
		t.Fatalf("REST PATCH with a name = %d %s, want 400 naming the unknown field", code, body)
	}
	if name, _ := f.st.SandboxGroup(context.Background(), f.ws, g.ID); name.Name != "alpha" {
		t.Fatalf("REST PATCH with a name stored %q", name.Name)
	}
	// MCP's update_sandbox_group sets the limit and nothing else: a name
	// beside it is not applied.
	d := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	if out := d.call("update_sandbox_group", map[string]any{"id": g.ID, "concurrencyLimit": 2, "name": "renamed"}); out.Code == "" {
		if got := out.Fields["result"].(map[string]any)["name"]; got != "alpha" {
			t.Fatalf("MCP update with a name answered name %v, want alpha", got)
		}
	}
	if name, _ := f.st.SandboxGroup(context.Background(), f.ws, g.ID); name.Name != "alpha" {
		t.Fatalf("MCP update with a name stored %q", name.Name)
	}
}

// w33/m1060 t001/t003/t006: UpdateGroup checks target existence before payload
// validation, preserves updatedAt and emits zero audit rows on no-op (and
// ceiling-clamped no-op) updates across REST, GraphQL, and MCP, executes
// combined rename + limit atomically, and suppresses no-op audit rows on
// SetDefaultGroup and SetGroupEnvironment.
func TestUpdateGroupExistenceFirstNoOpAuditAndAtomicityPG(t *testing.T) {
	f := newGroupPagesFixture(t)
	audit := &credAuditSpy{}
	f.svc.Base.Audit = audit
	ctx := dashboardCtx("id-a", "")

	allowedVerbs := func() []string {
		var out []string
		for _, ev := range audit.events {
			if ev.Outcome == core.AuditAllowed {
				out = append(out, ev.Verb)
			}
		}
		return out
	}
	resetAudit := func() { audit.events = nil }

	alpha := f.createGroup(t, "alpha")
	beta := f.createGroup(t, "beta")
	resetAudit()

	// 1. Existence-before-validation: nonexistent sbg- with invalid body returns 404 SANDBOX_GROUP_NOT_FOUND.
	missing := ids.New(ids.SandboxGroup)
	for label, doc := range map[string]string{
		"zero limit":   `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 0) { id } }`,
		"empty update": `mutation($id: String!) { updateSandboxGroup(id: $id) { id } }`,
		"invalid name": `mutation($id: String!) { updateSandboxGroup(id: $id, patch: { name: "" }) { id } }`,
	} {
		if _, code := f.query(t, ctx, doc, map[string]any{"id": missing}); code != CodeSandboxGroupNotFound {
			t.Errorf("GraphQL missing group (%s) = %s, want %s", label, code, CodeSandboxGroupNotFound)
		}
	}
	mcpDrv := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	if out := mcpDrv.call("update_sandbox_group", map[string]any{"id": missing, "concurrencyLimit": 0}); out.Code != CodeSandboxGroupNotFound {
		t.Errorf("MCP missing group (limit 0) = %s, want %s", out.Code, CodeSandboxGroupNotFound)
	}
	if code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+missing, `{"concurrencyLimit":0}`); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Errorf("REST bare-mux missing group (limit 0) = %d %s, want 404 %s", code, body, CodeSandboxGroupNotFound)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("refused missing-group updates emitted allowed audit rows: %v", got)
	}

	// 2. No-op rename, no-op limit (10000 -> 10000), and ceiling-clamped no-op limit (99999 -> 10000)
	//    preserve updatedAt and emit zero sandbox.UpdateGroup audit rows across GraphQL, MCP, and REST.
	beforeRow, err := f.st.SandboxGroup(context.Background(), f.ws, alpha.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, code := f.query(t, ctx, renderRenameGroup, map[string]any{"id": alpha.ID, "name": "alpha"}); code != "" {
		t.Fatalf("GraphQL no-op rename = %s", code)
	}
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 10000) { id } }`, map[string]any{"id": alpha.ID}); code != "" {
		t.Fatalf("GraphQL no-op limit = %s", code)
	}
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 99999) { id } }`, map[string]any{"id": alpha.ID}); code != "" {
		t.Fatalf("GraphQL clamped no-op limit = %s", code)
	}
	if out := mcpDrv.call("update_sandbox_group", map[string]any{"id": alpha.ID, "concurrencyLimit": RenderMaxGroupConcurrency}); out.Code != "" {
		t.Fatalf("MCP no-op limit = %s", out.Code)
	}
	if out := mcpDrv.call("update_sandbox_group", map[string]any{"id": alpha.ID, "concurrencyLimit": 99999}); out.Code != "" {
		t.Fatalf("MCP clamped no-op limit = %s", out.Code)
	}
	if code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+alpha.ID, `{"concurrencyLimit":10000}`); code != http.StatusOK {
		t.Fatalf("REST no-op limit = %d %s", code, body)
	}
	if code, body := f.do(t, http.MethodPatch, "/v1/sandbox-groups/"+alpha.ID, `{"concurrencyLimit":99999}`); code != http.StatusOK {
		t.Fatalf("REST clamped no-op limit = %d %s", code, body)
	}
	afterNoOpRow, err := f.st.SandboxGroup(context.Background(), f.ws, alpha.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !afterNoOpRow.UpdatedAt.Equal(beforeRow.UpdatedAt) {
		t.Fatalf("no-op updates moved updatedAt from %v to %v", beforeRow.UpdatedAt, afterNoOpRow.UpdatedAt)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("no-op UpdateGroup calls emitted allowed audit rows: %v", got)
	}

	// 3. Combined GraphQL rename + limit collision rolls back atomically with zero audit rows.
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 7, patch: { name: "beta" }) { id } }`, map[string]any{"id": alpha.ID}); code != CodeSandboxGroupNameTaken {
		t.Fatalf("colliding combined update = %s, want %s", code, CodeSandboxGroupNameTaken)
	}
	afterCollisionRow, err := f.st.SandboxGroup(context.Background(), f.ws, alpha.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterCollisionRow.Name != "alpha" || afterCollisionRow.ConcurrencyLimit != beforeRow.ConcurrencyLimit || !afterCollisionRow.UpdatedAt.Equal(beforeRow.UpdatedAt) {
		t.Fatalf("colliding combined update mutated group to %+v, want unchanged alpha/%d at %v", afterCollisionRow, beforeRow.ConcurrencyLimit, beforeRow.UpdatedAt)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("colliding combined update emitted allowed audit rows: %v", got)
	}

	// 4. Genuine UpdateGroup emits exactly one sandbox.UpdateGroup audit row.
	if _, code := f.query(t, ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 7, patch: { name: "gamma" }) { id } }`, map[string]any{"id": alpha.ID}); code != "" {
		t.Fatalf("real combined update = %s", code)
	}
	if got := allowedVerbs(); !reflect.DeepEqual(got, []string{"sandbox.UpdateGroup"}) {
		t.Fatalf("real combined update audit verbs = %v, want [sandbox.UpdateGroup]", got)
	}
	resetAudit()

	// 5. No-op SetDefaultGroup emits zero allowed audit rows; real swap emits one.
	if _, err := f.svc.SetDefaultGroup(ctx, alpha.ID); err != nil {
		t.Fatalf("no-op SetDefaultGroup: %v", err)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("no-op SetDefaultGroup emitted allowed audit rows: %v", got)
	}
	if _, err := f.svc.SetDefaultGroup(ctx, beta.ID); err != nil {
		t.Fatalf("real SetDefaultGroup: %v", err)
	}
	if got := allowedVerbs(); !reflect.DeepEqual(got, []string{"sandbox.SetDefaultGroup"}) {
		t.Fatalf("real SetDefaultGroup audit verbs = %v, want [sandbox.SetDefaultGroup]", got)
	}
	resetAudit()

	// 6. No-op SetGroupEnvironment (already ungrouped AND assigning to current environment) emits zero audit rows.
	if _, err := f.svc.SetGroupEnvironment(ctx, alpha.ID, nil); err != nil {
		t.Fatalf("no-op ungrouped SetGroupEnvironment: %v", err)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("no-op ungrouped SetGroupEnvironment emitted allowed audit rows: %v", got)
	}
	proj, err := f.st.CreateProject(context.Background(), f.ws, "p-noop-env")
	if err != nil {
		t.Fatal(err)
	}
	env, err := f.st.CreateEnvironment(context.Background(), proj.ID, f.ws, "staging")
	if err != nil {
		t.Fatal(err)
	}
	pubEnvID := ids.EnvironmentPublicID(env.ID)
	if _, err := f.svc.SetGroupEnvironment(ctx, alpha.ID, ptr(pubEnvID)); err != nil {
		t.Fatalf("real SetGroupEnvironment: %v", err)
	}
	if got := allowedVerbs(); len(got) == 0 {
		t.Fatalf("real SetGroupEnvironment recorded zero allowed audit rows")
	}
	resetAudit()
	if _, err := f.svc.SetGroupEnvironment(ctx, alpha.ID, ptr(pubEnvID)); err != nil {
		t.Fatalf("same-env no-op SetGroupEnvironment: %v", err)
	}
	if got := allowedVerbs(); len(got) != 0 {
		t.Fatalf("same-env no-op SetGroupEnvironment emitted allowed audit rows: %v", got)
	}
}
