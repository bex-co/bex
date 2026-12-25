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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestBlueprintNamesEnforceTrimmedLabel pins w34-routine/171 across Service,
// REST, GraphQL, and MCP: CreatePlannedBlueprint, CreateBlueprint, and
// UpdateBlueprint enforce core.TrimmedLabel (rejecting control characters,
// line separators, and >100-rune names with DISPLAY_NAME_CONTROL_CHARACTER /
// DISPLAY_NAME_TOO_LONG without persisting changes) while preserving empty /
// whitespace-only refusals and valid trimmed boundary names.
func TestBlueprintNamesEnforceTrimmedLabel(t *testing.T) {
	const (
		codeCtrl    = "DISPLAY_NAME_CONTROL_CHARACTER"
		codeTooLong = "DISPLAY_NAME_TOO_LONG"
	)
	badCases := []struct {
		label string
		value string
		code  string
	}{
		{"newline", "bad\nname", codeCtrl},
		{"carriage return", "bad\rname", codeCtrl},
		{"tab", "bad\tname", codeCtrl},
		{"escape", "bad\x1bname", codeCtrl},
		{"standalone escape", "\x1b", codeCtrl},
		{"line separator", "bad\u2028name", codeCtrl},
		{"paragraph separator", "bad\u2029name", codeCtrl},
		{"101 ascii runes", strings.Repeat("a", core.MaxLabelLength+1), codeTooLong},
		{"101 multibyte runes", strings.Repeat("界", core.MaxLabelLength+1), codeTooLong},
		{"500 ascii runes", strings.Repeat("a", 500), codeTooLong},
	}

	t.Run("service", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, m125SiteManifest)
		existing, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "baseline", OwnerID: "tea-a",
			Source: RenderBlueprintSource{Repo: "https://github.com/acme/baseline"},
		})
		if err != nil || existing.Blueprint == nil {
			t.Fatalf("seed blueprint: %+v %v", existing, err)
		}
		bpID := existing.Blueprint.ID
		storageID := ids.BlueprintStorageID(bpID)
		beforeCount := len(st.blueprints)
		beforeUpdates := st.updateBlueprintCalls

		for _, tc := range badCases {
			t.Run(tc.label, func(t *testing.T) {
				if _, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
					Name: tc.value, OwnerID: "tea-a",
					Source: RenderBlueprintSource{Repo: "https://github.com/acme/planned"},
				}); !errors.Is(err, core.ErrBadRequest) || coded(t, err) != tc.code {
					t.Errorf("CreatePlannedBlueprint(%q) err = %v, want 400 %s", tc.value, err, tc.code)
				}
				if _, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
					Repo: "https://github.com/acme/one-step", Branch: "main", Name: tc.value,
				}); !errors.Is(err, core.ErrBadRequest) || coded(t, err) != tc.code {
					t.Errorf("CreateBlueprint(%q) err = %v, want 400 %s", tc.value, err, tc.code)
				}
				name := tc.value
				if _, err := svc.UpdateBlueprint(ctx, bpID, "tea-a", UpdateBlueprintRequest{Name: &name}); !errors.Is(err, core.ErrBadRequest) || coded(t, err) != tc.code {
					t.Errorf("UpdateBlueprint(%q) err = %v, want 400 %s", tc.value, err, tc.code)
				}
			})
		}
		if len(st.blueprints) != beforeCount || st.updateBlueprintCalls != beforeUpdates || st.blueprints[storageID].Name != "baseline" {
			t.Fatalf("refused mutations modified store: count=%d (want %d), updates=%d (want %d), name=%q",
				len(st.blueprints), beforeCount, st.updateBlueprintCalls, beforeUpdates, st.blueprints[storageID].Name)
		}

		// Empty / whitespace-only names retain their required / cannot-be-empty refusals.
		for _, blank := range []string{"", "   ", "\t\n "} {
			if _, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
				Name: blank, OwnerID: "tea-a",
				Source: RenderBlueprintSource{Repo: "https://github.com/acme/planned"},
			}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "name is required") {
				t.Errorf("CreatePlannedBlueprint(%q) err = %v, want name is required", blank, err)
			}
			b := blank
			if _, err := svc.UpdateBlueprint(ctx, bpID, "tea-a", UpdateBlueprintRequest{Name: &b}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "name cannot be empty") {
				t.Errorf("UpdateBlueprint(%q) err = %v, want name cannot be empty", blank, err)
			}
		}

		// Exactly 100 runes (ASCII and multibyte, padded with whitespace) are accepted and trimmed.
		maxASCII := strings.Repeat("x", core.MaxLabelLength)
		maxMulti := strings.Repeat("界", core.MaxLabelLength)
		res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "  " + maxASCII + "  ", OwnerID: "tea-a",
			Source: RenderBlueprintSource{Repo: "https://github.com/acme/max-ascii"},
		})
		if err != nil || res.Blueprint == nil || res.Blueprint.Name != maxASCII {
			t.Fatalf("CreatePlannedBlueprint(100 ASCII runes) = %+v, %v", res.Blueprint, err)
		}
		updated, err := svc.UpdateBlueprint(ctx, bpID, "tea-a", UpdateBlueprintRequest{Name: strPtr("  " + maxMulti + "  ")})
		if err != nil || updated.Name != maxMulti {
			t.Fatalf("UpdateBlueprint(100 multibyte runes) = %+v, %v", updated, err)
		}
		oneStep, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
			Repo: "https://github.com/acme/one-step-max", Branch: "main",
			Name: "  " + strings.Repeat("z", core.MaxLabelLength) + "  ",
		})
		if err != nil || oneStep.Name != strings.Repeat("z", core.MaxLabelLength) {
			t.Fatalf("CreateBlueprint(100 runes) = %+v, %v", oneStep, err)
		}
	})

	t.Run("REST", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, m125SiteManifest)
		existing, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "rest-bp", OwnerID: "tea-a",
			Source: RenderBlueprintSource{Repo: "https://github.com/acme/rest-bp"},
		})
		if err != nil || existing.Blueprint == nil {
			t.Fatalf("seed blueprint: %+v %v", existing, err)
		}
		bpID := existing.Blueprint.ID
		storageID := ids.BlueprintStorageID(bpID)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)

		post := func(method, path string, payload map[string]any) (int, string) {
			t.Helper()
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(method, path, strings.NewReader(string(raw))).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			var out struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &out)
			return rec.Code, out.Code
		}

		for _, tc := range []struct {
			name string
			code string
		}{
			{"rest\nname", codeCtrl},
			{"rest\u2028name", codeCtrl},
			{strings.Repeat("a", core.MaxLabelLength+1), codeTooLong},
		} {
			status, code := post(http.MethodPost, "/v1/blueprints", map[string]any{
				"name":    tc.name,
				"ownerId": "tea-a",
				"source":  map[string]any{"repo": "https://github.com/acme/rest-planned"},
			})
			if status != http.StatusBadRequest || code != tc.code {
				t.Errorf("REST planned POST (%q) = %d %q, want 400 %s", tc.name, status, code, tc.code)
			}
			status, code = post(http.MethodPost, "/v1/blueprints", map[string]any{
				"name":    tc.name,
				"ownerId": "tea-a",
				"repo":    "https://github.com/acme/rest-legacy",
				"branch":  "main",
			})
			if status != http.StatusBadRequest || code != tc.code {
				t.Errorf("REST legacy POST (%q) = %d %q, want 400 %s", tc.name, status, code, tc.code)
			}
			status, code = post(http.MethodPatch, "/v1/blueprints/"+bpID, map[string]any{
				"name":    tc.name,
				"ownerId": "tea-a",
			})
			if status != http.StatusBadRequest || code != tc.code {
				t.Errorf("REST PATCH (%q) = %d %q, want 400 %s", tc.name, status, code, tc.code)
			}
		}
		if len(st.blueprints) != 1 || st.blueprints[storageID].Name != "rest-bp" {
			t.Fatalf("REST refusals mutated blueprints: %+v", st.blueprints)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, m125SiteManifest)
		existing, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "gql-bp", OwnerID: "tea-a",
			Source: RenderBlueprintSource{Repo: "https://github.com/acme/gql-bp"},
		})
		if err != nil || existing.Blueprint == nil {
			t.Fatalf("seed blueprint: %+v %v", existing, err)
		}
		bpID := existing.Blueprint.ID
		storageID := ids.BlueprintStorageID(bpID)
		schema := blueprintSchema(t, svc)

		exec := func(query string, vars map[string]any) string {
			t.Helper()
			res := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        ctx,
				RequestString:  query,
				VariableValues: vars,
			})
			if len(res.Errors) == 0 {
				t.Fatalf("expected GraphQL error for vars=%v, got data=%+v", vars, res.Data)
			}
			code, _ := res.Errors[0].Extensions["code"].(string)
			return code
		}

		for _, tc := range []struct {
			name string
			code string
		}{
			{"gql\nname", codeCtrl},
			{"gql\x1bname", codeCtrl},
			{strings.Repeat("a", core.MaxLabelLength+1), codeTooLong},
		} {
			if got := exec(
				`mutation($name: String!, $repo: String!) { createPlannedBlueprint(name: $name, repo: $repo, ownerId: "tea-a") { blueprint { id name } } }`,
				map[string]any{"name": tc.name, "repo": "https://github.com/acme/gql-planned"},
			); got != tc.code {
				t.Errorf("GraphQL createPlannedBlueprint(%q) code = %q, want %s", tc.name, got, tc.code)
			}
			if got := exec(
				`mutation($name: String!, $repo: String!) { createBlueprint(name: $name, repo: $repo, branch: "main", ownerId: "tea-a") { id name } }`,
				map[string]any{"name": tc.name, "repo": "https://github.com/acme/gql-legacy"},
			); got != tc.code {
				t.Errorf("GraphQL createBlueprint(%q) code = %q, want %s", tc.name, got, tc.code)
			}
			if got := exec(
				`mutation($id: String!, $name: String!) { updateBlueprint(id: $id, name: $name, ownerId: "tea-a") { id name } }`,
				map[string]any{"id": bpID, "name": tc.name},
			); got != tc.code {
				t.Errorf("GraphQL updateBlueprint(%q) code = %q, want %s", tc.name, got, tc.code)
			}
		}
		if len(st.blueprints) != 1 || st.blueprints[storageID].Name != "gql-bp" {
			t.Fatalf("GraphQL refusals mutated blueprints: %+v", st.blueprints)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, m125SiteManifest)
		existing, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "mcp-bp", OwnerID: "tea-a",
			Source: RenderBlueprintSource{Repo: "https://github.com/acme/mcp-bp"},
		})
		if err != nil || existing.Blueprint == nil {
			t.Fatalf("seed blueprint: %+v %v", existing, err)
		}
		bpID := existing.Blueprint.ID
		storageID := ids.BlueprintStorageID(bpID)

		server := mcp.NewServer(&mcp.Implementation{Name: "171", Version: "0"}, nil)
		svc.RegisterMCP(server)
		a, b := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "171", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })

		callErrText := func(tool string, args map[string]any) string {
			t.Helper()
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError {
				t.Fatalf("MCP %s(%v) succeeded unexpectedly: %+v", tool, args, res.StructuredContent)
			}
			if len(res.Content) == 0 {
				return ""
			}
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				return tc.Text
			}
			return ""
		}

		for _, tc := range []struct {
			name string
			code string
		}{
			{"bad\nname", codeCtrl},
			{"bad\u2028name", codeCtrl},
			{strings.Repeat("a", 500), codeTooLong},
		} {
			if msg := callErrText("create_blueprint", map[string]any{
				"repoUrl": "https://github.com/acme/mcp-new",
				"name":    tc.name,
			}); !strings.Contains(msg, tc.code) {
				t.Errorf("MCP create_blueprint(%q) = %q, want code %s", tc.name, msg, tc.code)
			}
			if msg := callErrText("update_blueprint", map[string]any{
				"blueprintId": bpID,
				"name":        tc.name,
			}); !strings.Contains(msg, tc.code) {
				t.Errorf("MCP update_blueprint(%q) = %q, want code %s", tc.name, msg, tc.code)
			}
		}
		if len(st.blueprints) != 1 || st.blueprints[storageID].Name != "mcp-bp" {
			t.Fatalf("MCP refusals mutated blueprints: %+v", st.blueprints)
		}

		// Even when a legacy row already holds an invalid name, MCP update_blueprint
		// must reject repeating that invalid name instead of returning a no-op 200.
		legacy := st.blueprints[storageID]
		legacy.Name = "legacy\nname"
		st.blueprints[storageID] = legacy
		if msg := callErrText("update_blueprint", map[string]any{
			"blueprintId": bpID,
			"name":        "legacy\nname",
		}); !strings.Contains(msg, codeCtrl) {
			t.Errorf("MCP update_blueprint repeating legacy bad name = %q, want %s", msg, codeCtrl)
		}
	})
}

// TestDefaultBlueprintNameStaysWithinCheckLabelBounds pins w34-routine/171's
// derived-name invariant: defaultBlueprintName, PreviewBlueprint, CreateBlueprint
// (unnamed), and upsertBlueprint keep derived names within core.CheckLabel's
// 100-rune and no-control-character bounds even for long repo slugs + suffixes.
func TestDefaultBlueprintNameStaysWithinCheckLabelBounds(t *testing.T) {
	assertValidLabel := func(t *testing.T, label, got string) {
		t.Helper()
		if got == "" {
			t.Fatalf("%s = empty, want non-empty valid label", label)
		}
		checked, err := core.CheckLabel("name", got)
		if err != nil {
			t.Fatalf("%s = %q failed core.CheckLabel: %v", label, got, err)
		}
		if checked != got {
			t.Fatalf("%s = %q is not already trimmed (CheckLabel returned %q)", label, got, checked)
		}
		if n := utf8.RuneCountInString(got); n > core.MaxLabelLength {
			t.Fatalf("%s rune count = %d, want <= %d", label, n, core.MaxLabelLength)
		}
	}

	t.Run("100-char repo slug with suffix and numbering", func(t *testing.T) {
		svc, _ := connectionService(t)
		ctx := ownershipCtx()
		repo100 := "https://github.com/bex-co/" + strings.Repeat("r", core.MaxLabelLength)

		first, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{
			Repo: repo100, Branch: "main", Path: pathSite,
		})
		if err != nil {
			t.Fatalf("first unnamed create: %v", err)
		}
		assertValidLabel(t, "first unnamed create", first.Name)

		review, err := svc.previewBlueprintWith(ctx, connOwner, repo100, "main", pathSite,
			blueprintPreviewOptions{ExistingResources: store.BlueprintExistingCreateNew})
		if err != nil {
			t.Fatalf("preview copy: %v", err)
		}
		assertValidLabel(t, "preview copy SuggestedName", review.SuggestedName)
		if !strings.HasSuffix(review.SuggestedName, "-"+review.ResourceSuffix) {
			t.Errorf("SuggestedName = %q, want suffix -%s", review.SuggestedName, review.ResourceSuffix)
		}

		copied, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{
			Repo: repo100, Branch: "main", Path: pathSite,
			ExistingResources: store.BlueprintExistingCreateNew,
			ResourceSuffix:    review.ResourceSuffix,
		})
		if err != nil {
			t.Fatalf("second unnamed create_new: %v", err)
		}
		assertValidLabel(t, "second unnamed create_new", copied.Name)
		if copied.Name != review.SuggestedName {
			t.Errorf("copied.Name = %q, want reviewed %q", copied.Name, review.SuggestedName)
		}

		numbered, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{
			Repo: repo100, Branch: "main", Path: pathCron,
		})
		if err != nil {
			t.Fatalf("unnamed adopt create: %v", err)
		}
		assertValidLabel(t, "unnamed adopt create", numbered.Name)
		if !strings.HasSuffix(numbered.Name, "-2") {
			t.Errorf("numbered.Name = %q, want suffix -2", numbered.Name)
		}
	})

	t.Run("over-100-rune ASCII and multibyte repo slugs", func(t *testing.T) {
		for _, tc := range []struct {
			label string
			slug  string
		}{
			{"120 ascii", strings.Repeat("a", 120)},
			{"105 multibyte", strings.Repeat("界", 105)},
		} {
			t.Run(tc.label, func(t *testing.T) {
				svc, st := connectionService(t)
				ctx := ownershipCtx()
				longRepo := "https://github.com/bex-co/" + tc.slug

				preview, err := svc.previewBlueprintWith(ctx, connOwner, longRepo, "main", pathSite, blueprintPreviewOptions{})
				if err != nil {
					t.Fatalf("preview: %v", err)
				}
				assertValidLabel(t, "preview SuggestedName", preview.SuggestedName)

				created, err := svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{
					Repo: longRepo, Branch: "main", Path: pathSite,
				})
				if err != nil {
					t.Fatalf("unnamed create: %v", err)
				}
				assertValidLabel(t, "unnamed create", created.Name)

				// upsertBlueprint also bounds its inserted name.
				upsertedID := svc.upsertBlueprint(core.WithWorkspace(context.Background(), connOwner), DeployRequest{
					Repo:     longRepo + "-extra",
					Branch:   "main",
					Manifest: m125SiteManifest,
				})
				if upsertedID == "" {
					t.Fatal("upsertBlueprint returned empty id")
				}
				assertValidLabel(t, "upsertBlueprint", st.blueprints[upsertedID].Name)
			})
		}
	})

	t.Run("defaultBlueprintName strips control characters from base", func(t *testing.T) {
		svc, _ := connectionService(t)
		got, err := svc.defaultBlueprintName(context.Background(), connOwner, "bad\nname\u2028ok", "")
		if err != nil {
			t.Fatalf("defaultBlueprintName: %v", err)
		}
		assertValidLabel(t, "sanitized defaultBlueprintName", got)
	})
}
