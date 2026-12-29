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

package environments

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// update_environment_mcp_test.go covers w1/m71's environment fold: the ACL
// setter and the four membership setters became optional arguments on the patch
// tool that already existed. set_environment_acl was full-replace ("pass the
// current value of anything you don't mean to change"); the point of the fold is
// that this trap is gone, so that is what these tests assert.

func updateEnvironmentFixture(t *testing.T) (*Service, string, func(map[string]any) EnvironmentView) {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"), sampleApp("worker"))
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatalf("Create environment: %v", err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatalf("seed membership: %v", err)
	}
	// The in-memory MCP transport does not propagate caller context values, so
	// disable the checker to exercise the adapter rather than session auth —
	// the same shape TestEnvGroupMembershipSurfaces/MCP uses.
	svc.Authz = nil

	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	call := func(args map[string]any) EnvironmentView {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_environment", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("update_environment %v: err=%v isError=%v", args, err, res != nil && res.IsError)
		}
		b, _ := json.Marshal(res.StructuredContent)
		var out EnvironmentView
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("decode update_environment: %v", err)
		}
		return out
	}
	return svc, e.ID, call
}

func TestUpdateEnvironmentFoldsMembershipSetters(t *testing.T) {
	_, id, call := updateEnvironmentFixture(t)

	got := call(map[string]any{"id": id, "serviceIds": []string{"worker"}})
	if !slices.Equal(got.ServiceIDs, []string{"worker"}) {
		t.Fatalf("serviceIds = %v, want [worker] (a present list REPLACES)", got.ServiceIDs)
	}
	if got.Name != "production" {
		t.Fatalf("membership change renamed the environment: %q", got.Name)
	}

	// An explicit empty list clears the membership, as the setter did.
	got = call(map[string]any{"id": id, "serviceIds": []string{}})
	if len(got.ServiceIDs) != 0 {
		t.Fatalf("serviceIds = %v, want empty", got.ServiceIDs)
	}
}

// TestUpdateEnvironmentACLNoLongerNeedsARoundTrip is the fold's user-visible
// win: set_environment_acl required all three ACL values on every call, so
// changing one meant reading and re-sending the other two. The patch tool
// changes one and leaves the rest.
func TestUpdateEnvironmentACLNoLongerNeedsARoundTrip(t *testing.T) {
	_, id, call := updateEnvironmentFixture(t)

	call(map[string]any{
		"id":                      id,
		"protectedStatus":         string(ProtectedStatusProtected),
		"networkIsolationEnabled": true,
		"ipAllowListCidrs":        []string{"203.0.113.0/24"},
	})

	// Flip ONE field; the other two must survive.
	got := call(map[string]any{"id": id, "networkIsolationEnabled": false})
	if got.NetworkIsolationEnabled {
		t.Fatalf("networkIsolationEnabled = true, want false")
	}
	if got.ProtectedStatus != ProtectedStatusProtected {
		t.Fatalf("protectedStatus = %q, want protected (an omitted ACL field is not a write)", got.ProtectedStatus)
	}
	if len(got.IPAllowList) != 1 || got.IPAllowList[0].CIDRBlock != "203.0.113.0/24" {
		t.Fatalf("ipAllowList = %+v, want the untouched 203.0.113.0/24 entry", got.IPAllowList)
	}
}

func TestUpdateEnvironmentRejectsConflictingAllowListForms(t *testing.T) {
	svc, envID, _ := updateEnvironmentFixture(t)
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	// The two spellings disagree, so the call is refused rather than one form
	// being silently dropped.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_environment", Arguments: map[string]any{
		"id":               envID,
		"ipAllowList":      []map[string]any{{"cidrBlock": "10.0.0.0/8", "description": "office"}},
		"ipAllowListCidrs": []string{"192.0.2.0/24"},
	}})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("conflicting allowlist forms should be a tool error: %#v", res)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if got := text.String(); !strings.Contains(got, "ipAllowList and ipAllowListCidrs are set to conflicting values") ||
		strings.Contains(got, "ipAllowListEntries") {
		t.Fatalf("conflict refusal = %q, want ipAllowList and ipAllowListCidrs (not ipAllowListEntries)", got)
	}
}

// TestUpdateEnvironmentRenameReplacesTheRetiredVerb: rename_environment was
// retired in w1/m74 as a duplicate of this tool's name field.
func TestUpdateEnvironmentRenameReplacesTheRetiredVerb(t *testing.T) {
	_, id, call := updateEnvironmentFixture(t)

	got := call(map[string]any{"id": id, "name": "staging"})
	if got.Name != "staging" {
		t.Fatalf("name = %q", got.Name)
	}
	if !slices.Equal(got.ServiceIDs, []string{"web"}) {
		t.Fatalf("rename disturbed membership: %v", got.ServiceIDs)
	}
}

// w2/122: an update that names nothing is a 400 here as it is on REST PATCH
// and GraphQL updateEnvironment, and it changes nothing.
func TestUpdateEnvironmentWithNoFieldsIsRefusedAsOnRESTAndGraphQL(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	svc.Databases = newDatabaseIndex()
	svc.KeyValues = newKeyValueIndex()
	svc.EnvGroups = &fakeEnvGroupIndex{}
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.applyEnvironmentPatch(ctxAs("user-a"), updateEnvironmentArgs{ID: e.ID})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "nothing to update") {
		t.Fatalf("empty update_environment = %v, want a 400 nothing to update", err)
	}
	if got, err := svc.Get(ctxAs("user-a"), e.ID); err != nil || got.Name != "production" {
		t.Fatalf("refused update changed state: %+v %v", got, err)
	}
}

// w31/086 + w31/303: multi-field update_environment preflights name, ACL, and
// every membership list before running PatchOps, so a failing later membership
// field leaves name, protectedStatus, networkIsolationEnabled, ipAllowList, and
// earlier memberships untouched and emits zero AuditAllowed rows. An empty
// update_environment still requires RelCanCreate (refusing Viewers).
func TestUpdateEnvironmentPreflightPreventsPartialWrites(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"), sampleApp("worker"))
	svc.Databases = newDatabaseIndex()
	svc.KeyValues = newKeyValueIndex()
	svc.EnvGroups = &fakeEnvGroupIndex{}
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	sink := &recordingSink{}
	svc.Audit = sink

	newName := "should-not-stick"
	protected := ProtectedStatusProtected
	isolated := true
	cidrs := []string{"10.0.0.0/8"}
	newServices := []string{"worker"}
	badDBs := []string{"dpg-00000000000000000000"}
	if _, err := svc.applyEnvironmentPatch(ctxAs("user-a"), updateEnvironmentArgs{
		ID:                      e.ID,
		Name:                    &newName,
		ProtectedStatus:         &protected,
		NetworkIsolationEnabled: &isolated,
		IPAllowListCidrs:        &cidrs,
		ServiceIDs:              &newServices,
		DatabaseIDs:             &badDBs,
	}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("multi-field update_environment with unknown databaseId = %v, want ErrForbidden", err)
	}
	got, err := svc.Get(ctxAs("user-a"), e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "production" || got.ProtectedStatus != ProtectedStatusUnprotected || got.NetworkIsolationEnabled || !slices.Equal(got.ServiceIDs, []string{"web"}) {
		t.Fatalf("failed multi-field update_environment persisted partial writes: %+v", got)
	}
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Fatalf("failed multi-field update_environment emitted AuditAllowed row: %+v", ev)
		}
	}

	// Empty update_environment enforces RelCanCreate (refusing a Viewer).
	svc.Authz = roleChecker{allow: map[string]bool{core.RelCanView: true}}
	if _, err := svc.applyEnvironmentPatch(ctxAs("user-a"), updateEnvironmentArgs{ID: e.ID}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("empty update_environment as Viewer = %v, want ErrForbidden", err)
	}
}

// TestUpdateEnvironmentMCPProtectedRenameAuthorizesBeforeNameValidation:
// the REST/GraphQL verb (Update) checks the protected-environment admin
// requirement before judging the new name, so a Developer renaming a
// protected environment to an invalid name gets
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED, never a 400 naming the name. The MCP
// preflight must answer identically — it replays Update's checks read-only
// so a later refusal commits no earlier write, and the two copies must not
// drift on which refusal comes first.
func TestUpdateEnvironmentMCPProtectedRenameAuthorizesBeforeNameValidation(t *testing.T) {
	isAdminOnly := func(err error, envID string) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode &&
			errors.Is(err, core.ErrForbidden) && coded.Params["environmentId"] == envID
	}

	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	svc.Databases = newDatabaseIndex()
	svc.KeyValues = newKeyValueIndex()
	svc.EnvGroups = &fakeEnvGroupIndex{}
	ctx := ctxAs("user-a")
	prod, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{
		ProjectID:       "prj-1",
		Name:            "production",
		ProtectedStatus: ProtectedStatusProtected,
	})
	if err != nil {
		t.Fatal(err)
	}

	// A Developer (can_create, never can_manage) now acts on it.
	svc.Authz = developerChecker{}
	svc.Audit = &recordingSink{}

	// A blank name is invalid input, but the admin requirement must be
	// judged first on every surface.
	blank := "   "
	if _, err := svc.Update(ctx, prod.ID, EnvironmentPatch{Name: &blank}); !isAdminOnly(err, prod.ID) {
		t.Fatalf("Update(protected, invalid name) as developer = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED for %s", err, prod.ID)
	}
	if _, err := svc.applyEnvironmentPatch(ctx, updateEnvironmentArgs{ID: prod.ID, Name: &blank}); !isAdminOnly(err, prod.ID) {
		t.Fatalf("MCP update_environment(protected, invalid name) as developer = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED for %s", err, prod.ID)
	}
	if got, err := svc.Get(ctx, prod.ID); err != nil || got.Name != "production" {
		t.Fatalf("refused rename changed state: %+v %v", got, err)
	}
}

// TestUpdateEnvironmentMCPAuthorizesBeforeAllowListConflict pins
// w34-routine/182: MCP update_environment resolves ipAllowList/ipAllowListCidrs
// conflicts inside preflightEnvironmentPatch after workspace scoping,
// authorization, and environment lookup so unauthorized callers get FORBIDDEN
// (with a denied environments.Update audit row) and nonexistent targets get
// NOT_FOUND before allowlist conflict validation runs.
func TestUpdateEnvironmentMCPAuthorizesBeforeAllowListConflict(t *testing.T) {
	ctx := ctxAs("user-a")

	newEnv := func(t *testing.T, authz core.Checker) (*Service, string, *mcp.ClientSession, *recordingSink) {
		t.Helper()
		st := newFakeStore()
		st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
		svc, _ := newServiceWithClient(st, sampleApp("web"))
		svc.Databases = newDatabaseIndex()
		svc.KeyValues = newKeyValueIndex()
		svc.EnvGroups = &fakeEnvGroupIndex{}
		e, err := svc.Create(ctx, "prj-1", "production")
		if err != nil {
			t.Fatalf("Create environment: %v", err)
		}
		sink := &recordingSink{}
		svc.Audit = sink
		svc.Authz = authz

		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, serverT, nil); err != nil {
			t.Fatalf("server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return svc, e.ID, cs, sink
	}

	callTool := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_environment", Arguments: args})
		if err != nil {
			t.Fatalf("update_environment transport error: %v", err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}

	conflictArgs := func(id string) map[string]any {
		return map[string]any{
			"id":               id,
			"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
			"ipAllowListCidrs": []string{"1.2.3.4/32"},
		}
	}

	assertDeniedAudit := func(t *testing.T, sink *recordingSink, label string) {
		t.Helper()
		foundDenied := false
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditDenied && ev.Verb == "environments.Update" {
				foundDenied = true
			}
			if ev.Outcome == core.AuditAllowed {
				t.Errorf("%s emitted AuditAllowed: %+v", label, ev)
			}
		}
		if !foundDenied {
			t.Errorf("%s: expected denied environments.Update audit row, got %+v", label, sink.events)
		}
	}

	t.Run("denied and viewer callers get FORBIDDEN and denied audit row", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			authz core.Checker
		}{
			{"denied", roleChecker{allow: map[string]bool{}}},
			{"viewer", roleChecker{allow: map[string]bool{core.RelCanView: true}}},
		} {
			_, id, cs, sink := newEnv(t, tc.authz)
			isErr, text := callTool(t, cs, conflictArgs(id))
			if !isErr || !strings.Contains(text, "FORBIDDEN") {
				t.Errorf("%s => isErr=%v text=%q, want FORBIDDEN", tc.name, isErr, text)
			}
			assertDeniedAudit(t, sink, tc.name)
		}
	})

	t.Run("a developer on a protected environment is refused before the conflict", func(t *testing.T) {
		svc, id, cs, sink := newEnv(t, roleChecker{allow: map[string]bool{core.RelCanView: true, core.RelCanCreate: true}})
		protected := ProtectedStatusProtected
		if _, _, err := svc.Store.UpdateEnvironmentACL(ctx, ids.EnvironmentStorageID(id), store.EnvironmentACLPatch{ProtectedStatus: &protected}); err != nil {
			t.Fatal(err)
		}
		isErr, text := callTool(t, cs, conflictArgs(id))
		if !isErr || !strings.Contains(text, core.ProtectedPlacementCode) {
			t.Errorf("developer => isErr=%v text=%q, want %s", isErr, text, core.ProtectedPlacementCode)
		}
		assertDeniedAudit(t, sink, "developer")
	})

	t.Run("authorized admin on nonexistent environment gets NOT_FOUND", func(t *testing.T) {
		_, _, cs, _ := newEnv(t, roleChecker{allow: map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanManage: true}})
		isErr, text := callTool(t, cs, conflictArgs("evm-00000000000000000000"))
		if !isErr || !strings.Contains(text, "NOT_FOUND") {
			t.Errorf("nonexistent => isErr=%v text=%q, want NOT_FOUND", isErr, text)
		}
	})

	t.Run("authorized admin on existing environment gets conflict 400 with zero allowed audit rows", func(t *testing.T) {
		svc, id, cs, sink := newEnv(t, roleChecker{allow: map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanManage: true}})
		before, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get before conflict: %v", err)
		}
		isErr, text := callTool(t, cs, conflictArgs(id))
		if !isErr || !strings.Contains(text, "ipAllowList and ipAllowListCidrs are set to conflicting values") {
			t.Errorf("authorized conflict => isErr=%v text=%q, want conflict bad request", isErr, text)
		}
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditAllowed {
				t.Errorf("authorized conflict emitted AuditAllowed: %+v", ev)
			}
		}
		got, err := svc.Get(ctx, id)
		if err != nil || !slices.Equal(got.IPAllowList, before.IPAllowList) {
			t.Errorf("refused conflict mutated environment: got=%+v want=%+v err=%v", got.IPAllowList, before.IPAllowList, err)
		}
	})
}
