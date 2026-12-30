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

package apps

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestBlueprintMCPAndUpdateAuthzOrder pins w34-routine/187 across MCP, REST,
// GraphQL, and Service:
//   - MCP create_blueprint authorizes RelCanCreate (and required scoped-key
//     grants) before refusing invalid repoUrl or blank name/branch/path.
//   - MCP update_blueprint scopes, authorizes RelCanCreate, and loads the
//     target Blueprint before refusing empty patches, blank settings, or
//     unapproved paths, and authorizes once on real updates.
//   - apps.Service.UpdateBlueprint (backing REST PATCH /v1/blueprints/{id} and
//     GraphQL Mutation.updateBlueprint) loads the target Blueprint before patch
//     validation so nonexistent IDs consistently return 404/NOT_FOUND.
func TestBlueprintMCPAndUpdateAuthzOrder(t *testing.T) {
	const (
		missingExs = "exs-00000000000000000000"
		repo       = "https://github.com/a/app"
	)

	assertDeniedAudit := func(t *testing.T, sink *captureAuditSink, label, wantVerb string) {
		t.Helper()
		var gotDenied bool
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditAllowed {
				t.Errorf("%s: recorded unexpected allowed audit row %+v", label, ev)
			}
			if ev.Outcome == core.AuditDenied && (wantVerb == "" || ev.Verb == wantVerb) {
				gotDenied = true
			}
		}
		if !gotDenied {
			t.Errorf("%s: expected denied audit row (verb %q), got %+v", label, wantVerb, sink.events)
		}
	}
	assertNoAllowedAudit := func(t *testing.T, sink *captureAuditSink, label string) {
		t.Helper()
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditAllowed {
				t.Errorf("%s: recorded unexpected allowed audit row %+v", label, ev)
			}
		}
	}

	connectMCP := func(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
		t.Helper()
		srv := mcp.NewServer(&mcp.Implementation{Name: "bp-187", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		a, b := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "bp-187", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return cs
	}

	t.Run("MCP create_blueprint authorizes before source validation", func(t *testing.T) {
		invalidCases := []struct {
			label string
			args  map[string]any
			want  string
		}{
			{"invalid scheme", map[string]any{"repoUrl": "http://github.com/a/app"}, "repoUrl must be an HTTPS or SSH repository URL starting with https:// or ssh://"},
			{"scp syntax", map[string]any{"repoUrl": "git@github.com:a/app.git"}, "repoUrl must be an HTTPS or SSH repository URL starting with https:// or ssh://"},
			{"query string", map[string]any{"repoUrl": "https://github.com/a/app?ref=dev"}, "repoUrl must be a repository URL without a query or fragment; specify the branch with branch"},
			{"missing repo name", map[string]any{"repoUrl": "https://github.com/"}, "repoUrl must include a repository name"},
			{"blank name", map[string]any{"repoUrl": repo, "name": "   "}, "name cannot be empty; omit it to use the repository name"},
			{"blank branch", map[string]any{"repoUrl": repo, "branch": "  "}, "branch cannot be empty; omit it to use the repository's default branch"},
			{"blank path", map[string]any{"repoUrl": repo, "path": " "}, "path cannot be empty; omit it to use render.yaml"},
		}

		// Viewer (can_view only, no can_create) must receive FORBIDDEN + denied audit row.
		viewerSvc, _, ctx := newOnboardingService(t, onboardingManifest)
		viewerSink := &captureAuditSink{}
		viewerSvc.Audit = viewerSink
		viewerSvc.Authz = &relationChecker{allow: map[string]bool{core.RelCanView: true}}
		viewerCS := connectMCP(t, ctx, viewerSvc)
		for _, tc := range invalidCases {
			viewerSink.events = nil
			res, err := viewerCS.CallTool(ctx, &mcp.CallToolParams{Name: "create_blueprint", Arguments: tc.args})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, "FORBIDDEN") || strings.Contains(msg, tc.want) {
				t.Errorf("viewer create_blueprint(%s) => %q, want FORBIDDEN (not %q)", tc.label, msg, tc.want)
			}
			assertDeniedAudit(t, viewerSink, "viewer create_blueprint("+tc.label+")", "apps.CreatePlannedBlueprint")
		}

		// Scoped API key missing git:read must receive the key-grant refusal before source 400.
		keySvc, _, _ := newOnboardingService(t, onboardingManifest)
		keySink := &captureAuditSink{}
		keySvc.Audit = keySink
		keySvc.Authz = &relationChecker{allow: map[string]bool{core.RelCanCreate: true}}
		keySvc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"blueprints:read_write"})}
		keyCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{
			Subject: "user-a", ClientID: "key-bp", Method: core.MethodOAuth2,
		}), "tea-a")
		keyCS := connectMCP(t, keyCtx, keySvc)
		for _, tc := range invalidCases[:2] {
			keySink.events = nil
			res, err := keyCS.CallTool(keyCtx, &mcp.CallToolParams{Name: "create_blueprint", Arguments: tc.args})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, "not granted the permission") || strings.Contains(msg, tc.want) {
				t.Errorf("under-scoped create_blueprint(%s) => %q, want key-grant refusal (not %q)", tc.label, msg, tc.want)
			}
			assertNoAllowedAudit(t, keySink, "under-scoped create_blueprint("+tc.label+")")
		}

		// Authorized caller keeps Render's exact refusal sentences with zero allowed audit rows,
		// and a valid create_blueprint checks RelCanCreate once.
		okSvc, _, okCtx := newOnboardingService(t, onboardingManifest)
		okSink := &captureAuditSink{}
		okChecker := &relationChecker{allow: map[string]bool{core.RelCanCreate: true, core.RelCanView: true}}
		okSvc.Audit = okSink
		okSvc.Authz = okChecker
		okCS := connectMCP(t, okCtx, okSvc)
		for _, tc := range invalidCases {
			okSink.events = nil
			res, err := okCS.CallTool(okCtx, &mcp.CallToolParams{Name: "create_blueprint", Arguments: tc.args})
			if err != nil || !res.IsError || len(res.Content) == 0 {
				t.Fatalf("authorized create_blueprint(%s) = %+v, %v; want error result", tc.label, res, err)
			}
			got, _ := res.Content[0].(*mcp.TextContent)
			if got == nil || got.Text != tc.want {
				t.Errorf("authorized create_blueprint(%s) => %v, want %q", tc.label, got, tc.want)
			}
			assertNoAllowedAudit(t, okSink, "authorized invalid create_blueprint("+tc.label+")")
		}
		okChecker.asked = nil
		okSink.events = nil
		res, err := okCS.CallTool(okCtx, &mcp.CallToolParams{Name: "create_blueprint", Arguments: map[string]any{"repoUrl": repo}})
		if err != nil || res.IsError {
			t.Fatalf("authorized valid create_blueprint failed: err=%v msg=%q", err, mcpAppsCallText(res, err))
		}
		if len(okChecker.asked) != 1 || okChecker.asked[0] != core.RelCanCreate {
			t.Errorf("valid create_blueprint authz checks = %v, want single [%s]", okChecker.asked, core.RelCanCreate)
		}
	})

	t.Run("MCP update_blueprint scopes, authorizes, and loads before validation", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, onboardingManifest)
		ownBP := store.Blueprint{
			ID: "blp-00000000000000000001", TenantID: "tea-a", Name: "own",
			Repo: repo, Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync,
		}
		foreignBP := store.Blueprint{
			ID: "blp-00000000000000000002", TenantID: "tea-b", Name: "foreign",
			Repo: repo, Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync,
		}
		st.blueprints[ownBP.ID] = ownBP
		st.blueprints[foreignBP.ID] = foreignBP
		ownExs := ids.BlueprintPublicID(ownBP.ID)
		foreignExs := ids.BlueprintPublicID(foreignBP.ID)

		badPatches := []struct {
			label string
			args  func(bpID string) map[string]any
			want  string
		}{
			{"empty patch", func(id string) map[string]any { return map[string]any{"blueprintId": id} }, "Provide at least one of name, branch, path, or autoSync."},
			{"blank name", func(id string) map[string]any { return map[string]any{"blueprintId": id, "name": "   "} }, "The name setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
			{"blank branch", func(id string) map[string]any { return map[string]any{"blueprintId": id, "branch": ""} }, "The branch setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
			{"blank path", func(id string) map[string]any { return map[string]any{"blueprintId": id, "path": " "} }, "The path setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
			{"unapproved path", func(id string) map[string]any { return map[string]any{"blueprintId": id, "path": "../escape.yaml"} }, "Blueprint path must be a clean repository-relative path"},
		}

		// 1. Viewer (no RelCanCreate) on own and missing Blueprint IDs gets FORBIDDEN + denied audit.
		sink := &captureAuditSink{}
		svc.Audit = sink
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanView: true}}
		cs := connectMCP(t, ctx, svc)
		for _, target := range []string{ownExs, missingExs} {
			for _, tc := range badPatches {
				sink.events = nil
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_blueprint", Arguments: tc.args(target)})
				msg := mcpAppsCallText(res, err)
				if !strings.Contains(msg, "FORBIDDEN") || strings.Contains(msg, tc.want) {
					t.Errorf("viewer update_blueprint(%s, %s) => %q, want FORBIDDEN (not %q)", target, tc.label, msg, tc.want)
				}
				assertDeniedAudit(t, sink, "viewer update_blueprint("+target+", "+tc.label+")", AuditVerbUpdateBlueprint)
			}
		}

		// 2. Foreign workspace Blueprint ID (unscoped ctx -> ScopeByID routes to tea-b) gets FORBIDDEN.
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanCreate: true, core.RelCanView: true}}
		for _, tc := range badPatches {
			sink.events = nil
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_blueprint", Arguments: tc.args(foreignExs)})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, "FORBIDDEN") || strings.Contains(msg, tc.want) {
				t.Errorf("foreign update_blueprint(%s) => %q, want FORBIDDEN (not %q)", tc.label, msg, tc.want)
			}
			assertDeniedAudit(t, sink, "foreign update_blueprint("+tc.label+")", AuditVerbUpdateBlueprint)
		}

		// 3. Authorized caller on nonexistent exs-... ID gets the 404 (not 400),
		// and under HeldWrites records zero allowed audit rows.
		for _, tc := range badPatches {
			sink.events = nil
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_blueprint", Arguments: tc.args(missingExs)})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, "received response code 404: not found: "+missingExs) || strings.Contains(msg, tc.want) {
				t.Errorf("nonexistent update_blueprint(%s) => %q, want the 404 (not %q)", tc.label, msg, tc.want)
			}
		}
		sink.events = nil
		heldCtx, held := core.WithHeldWrites(ctx)
		_, _, callErr := svc.updateBlueprintTool(heldCtx, updateBlueprintArgs{BlueprintID: missingExs})
		held.Settle(callErr == nil)
		if !errors.Is(callErr, core.ErrNotFound) {
			t.Fatalf("updateBlueprintTool(missing, empty patch) err = %v, want ErrNotFound", callErr)
		}
		assertNoAllowedAudit(t, sink, "held updateBlueprintTool(missing)")

		// 4. Authorized caller on existing Blueprint keeps Render's exact refusal sentences,
		// and under HeldWrites records zero allowed audit rows.
		for _, tc := range badPatches {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_blueprint", Arguments: tc.args(ownExs)})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, tc.want) {
				t.Errorf("existing update_blueprint(%s) => %q, want %q", tc.label, msg, tc.want)
			}
		}
		sink.events = nil
		heldCtx, held = core.WithHeldWrites(ctx)
		blankName := "   "
		_, _, callErr = svc.updateBlueprintTool(heldCtx, updateBlueprintArgs{BlueprintID: ownExs, Name: &blankName})
		held.Settle(callErr == nil)
		if !errors.Is(callErr, core.ErrBadRequest) {
			t.Fatalf("updateBlueprintTool(existing, blank name) err = %v, want ErrBadRequest", callErr)
		}
		assertNoAllowedAudit(t, sink, "held updateBlueprintTool(existing, blank name)")

		// 5. Real MCP update authorizes RelCanCreate once and records one allowed audit row.
		checker := &relationChecker{allow: map[string]bool{core.RelCanCreate: true, core.RelCanView: true}}
		svc.Authz = checker
		sink.events = nil
		beforeWrites := st.updateBlueprintCalls
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "update_blueprint",
			Arguments: map[string]any{"blueprintId": ownExs, "name": "renamed-once"},
		})
		if err != nil || res.IsError {
			t.Fatalf("real update_blueprint failed: err=%v msg=%q", err, mcpAppsCallText(res, err))
		}
		if st.updateBlueprintCalls != beforeWrites+1 {
			t.Errorf("real update_blueprint store writes = %d, want 1", st.updateBlueprintCalls-beforeWrites)
		}
		if len(checker.asked) != 1 || checker.asked[0] != core.RelCanCreate {
			t.Errorf("real update_blueprint authz checks = %v, want single [%s]", checker.asked, core.RelCanCreate)
		}
		if got := sink.countVerb(AuditVerbUpdateBlueprint); got != 1 {
			t.Errorf("real update_blueprint audit rows = %d, want 1", got)
		}
	})

	t.Run("UpdateBlueprint loads target before validation on Service, REST, and GraphQL", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, onboardingManifest)
		existing := store.Blueprint{
			ID: "blp-00000000000000000010", TenantID: "tea-a", Name: "live",
			Repo: repo, Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync,
		}
		other := store.Blueprint{
			ID: "blp-00000000000000000011", TenantID: "tea-a", Name: "taken",
			Repo: repo, Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync,
		}
		st.blueprints[existing.ID] = existing
		st.blueprints[other.ID] = other
		existingExs := ids.BlueprintPublicID(existing.ID)

		sink := &captureAuditSink{}
		svc.Audit = sink
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanCreate: true, core.RelCanView: true}}

		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema := blueprintSchema(t, svc)

		// Service direct: nonexistent ID with empty patch, blank name, blank branch, empty path,
		// unapproved path, or control-char name must all return ErrNotFound (never ErrBadRequest).
		badReqs := []struct {
			label string
			req   UpdateBlueprintRequest
		}{
			{"empty patch", UpdateBlueprintRequest{}},
			{"blank name", UpdateBlueprintRequest{Name: new("   ")}},
			{"control-char name", UpdateBlueprintRequest{Name: new("bad\nname")}},
			{"blank branch", UpdateBlueprintRequest{Branch: new("  ")}},
			{"empty path", UpdateBlueprintRequest{Path: new("")}},
			{"unapproved path", UpdateBlueprintRequest{Path: new("../escape.yaml")}},
		}
		for _, tc := range badReqs {
			sink.events = nil
			heldCtx, held := core.WithHeldWrites(ctx)
			_, err := svc.UpdateBlueprint(heldCtx, missingExs, "tea-a", tc.req)
			held.Settle(err == nil)
			if !errors.Is(err, core.ErrNotFound) {
				t.Errorf("Service UpdateBlueprint(missing, %s) err = %v, want ErrNotFound", tc.label, err)
			}
			assertNoAllowedAudit(t, sink, "Service UpdateBlueprint(missing, "+tc.label+")")
		}

		// Service direct: existing ID still refuses bad patches and 409 name collision with zero held allowed rows.
		for _, tc := range badReqs {
			sink.events = nil
			heldCtx, held := core.WithHeldWrites(ctx)
			_, err := svc.UpdateBlueprint(heldCtx, existingExs, "tea-a", tc.req)
			held.Settle(err == nil)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("Service UpdateBlueprint(existing, %s) err = %v, want ErrBadRequest", tc.label, err)
			}
			assertNoAllowedAudit(t, sink, "Service UpdateBlueprint(existing, "+tc.label+")")
		}
		sink.events = nil
		heldCtx, held := core.WithHeldWrites(ctx)
		_, err := svc.UpdateBlueprint(heldCtx, existingExs, "tea-a", UpdateBlueprintRequest{Name: new("taken")})
		held.Settle(err == nil)
		if !errors.Is(err, core.ErrConflict) {
			t.Fatalf("Service UpdateBlueprint(existing, taken name) err = %v, want ErrConflict", err)
		}
		assertNoAllowedAudit(t, sink, "Service UpdateBlueprint(existing, taken name)")

		// REST PATCH /v1/blueprints/{id}: nonexistent ID returns 404; foreign ownerId returns 403;
		// existing ID keeps 400.
		restBodies := []string{`{}`, `{"name":"   "}`, `{"branch":"  "}`, `{"path":"../escape.yaml"}`}
		for _, body := range restBodies {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPatch, "/v1/blueprints/"+missingExs, strings.NewReader(body)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("REST PATCH missing %s => %d %s, want 404", body, rec.Code, rec.Body.String())
			}

			recExisting := httptest.NewRecorder()
			reqExisting := httptest.NewRequest(http.MethodPatch, "/v1/blueprints/"+existingExs, strings.NewReader(body)).WithContext(ctx)
			reqExisting.Header.Set("Content-Type", "application/json")
			mux.ServeHTTP(recExisting, reqExisting)
			if recExisting.Code != http.StatusBadRequest {
				t.Errorf("REST PATCH existing %s => %d %s, want 400", body, recExisting.Code, recExisting.Body.String())
			}
		}
		sink.events = nil
		recForeign := httptest.NewRecorder()
		reqForeign := httptest.NewRequest(http.MethodPatch, "/v1/blueprints/"+missingExs,
			strings.NewReader(`{"ownerId":"tea-other","name":"   "}`)).WithContext(ctx)
		reqForeign.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recForeign, reqForeign)
		if recForeign.Code != http.StatusForbidden {
			t.Errorf("REST PATCH foreign ownerId + blank name => %d %s, want 403", recForeign.Code, recForeign.Body.String())
		}
		assertDeniedAudit(t, sink, "REST PATCH foreign ownerId", AuditVerbUpdateBlueprint)

		// GraphQL Mutation.updateBlueprint: nonexistent ID returns NOT_FOUND; foreign ownerId returns FORBIDDEN;
		// existing ID keeps bad request.
		gqlExec := func(query string) (string, string) {
			t.Helper()
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
			if len(res.Errors) == 0 {
				t.Fatalf("GraphQL %s succeeded unexpectedly: %+v", query, res.Data)
			}
			code, _ := res.Errors[0].Extensions["code"].(string)
			return code, res.Errors[0].Message
		}
		for _, suffix := range []string{``, `, name: "   "`, `, branch: "  "`, `, path: "../escape.yaml"`} {
			code, msg := gqlExec(`mutation { updateBlueprint(id: "` + missingExs + `"` + suffix + `) { id } }`)
			if code != "NOT_FOUND" {
				t.Errorf("GraphQL updateBlueprint(missing%s) => code=%q msg=%q, want NOT_FOUND", suffix, code, msg)
			}
			codeExisting, msgExisting := gqlExec(`mutation { updateBlueprint(id: "` + existingExs + `"` + suffix + `) { id } }`)
			if codeExisting == "NOT_FOUND" || !strings.Contains(strings.ToLower(msgExisting), "bad request") && !strings.Contains(msgExisting, "Blueprint path") {
				t.Errorf("GraphQL updateBlueprint(existing%s) => code=%q msg=%q, want bad request", suffix, codeExisting, msgExisting)
			}
		}
		sink.events = nil
		codeForeign, msgForeign := gqlExec(`mutation { updateBlueprint(id: "` + missingExs + `", ownerId: "tea-other", name: "   ") { id } }`)
		if codeForeign != "FORBIDDEN" {
			t.Errorf("GraphQL updateBlueprint(foreign, blank name) => code=%q msg=%q, want FORBIDDEN", codeForeign, msgForeign)
		}
		assertDeniedAudit(t, sink, "GraphQL updateBlueprint(foreign)", AuditVerbUpdateBlueprint)
	})
}
