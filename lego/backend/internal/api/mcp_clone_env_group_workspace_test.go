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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestMCPCloneEnvGroupAcrossWorkspaces pins w34-routine/552 through the
// workspace middleware: workspaceId names the source group's workspace and
// targetWorkspaceId the destination, each authorized on its own.
func TestMCPCloneEnvGroupAcrossWorkspaces(t *testing.T) {
	ctx := context.Background()
	st := newFakeWSStore()
	source := mustCreate(t, st, "source", "hobby", "person")
	target := mustCreate(t, st, "target", "hobby", "person")
	foreign := mustCreate(t, st, "foreign", "hobby", "stranger")
	// Reads the destination without creating there, and the reverse.
	st.addMember(source.ID, "target-viewer", "admin")
	st.addMember(target.ID, "target-viewer", "viewer")
	st.addMember(source.ID, "source-viewer", "viewer")
	st.addMember(target.ID, "source-viewer", "admin")

	groups := envgroupstest.New()
	srv := NewServer(&core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: &apiFakeResolver{store: st},
		Authz:     multiWorkspaceSessionChecker{ws: st},
	}, Deps{WorkspaceStore: st, Secrets: newMemSecretStore(), EnvGroupsStore: groups})
	personCtx := core.WithIdentity(ctx, person)
	src, err := srv.EnvGroups.CreateEnvGroup(personCtx, envgroups.CreateEnvGroupRequest{
		Name: "shared", OwnerID: source.ID,
		EnvVars:     []envgroups.CreateEnvVarInput{{Key: "TOKEN", Value: "clone-secret", ValueSet: true}},
		SecretFiles: []envgroups.SecretFileView{{Name: "cert.pem", Content: "clone-pem", ContentSet: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	groups.Commit(src.ID, func(g *store.EnvGroup) { g.ServiceLinks = []string{"linked-web"} })

	total := func() int {
		t.Helper()
		n := 0
		for _, ws := range []string{source.ID, target.ID, foreign.ID} {
			rows, err := groups.ListEnvGroups(ctx, ws)
			if err != nil {
				t.Fatal(err)
			}
			n += len(rows)
		}
		return n
	}
	requireCopied := func(name string) {
		t.Helper()
		g, err := groups.GetEnvGroupByName(ctx, target.ID, name)
		if err != nil {
			t.Fatalf("%s is not in the destination workspace: %v", name, err)
		}
		if len(g.ServiceLinks) != 0 {
			t.Fatalf("clone copied service links: %v", g.ServiceLinks)
		}
		v, err := srv.EnvGroups.GetEnvGroupVar(personCtx, g.ID, "TOKEN")
		if err != nil || v.Value != "clone-secret" {
			t.Fatalf("cloned TOKEN = %+v, %v", v, err)
		}
		f, err := srv.EnvGroups.GetEnvGroupFile(personCtx, g.ID, "cert.pem")
		if err != nil || f.Content != "clone-pem" {
			t.Fatalf("cloned cert.pem = %+v, %v", f, err)
		}
	}

	t.Run("schema", func(t *testing.T) {
		listed, err := mcpSessionIdentity(t, srv, person).ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range listed.Tools {
			if tool.Name != "clone_env_group" {
				continue
			}
			props := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
			if props["targetWorkspaceId"] == nil || props["workspaceId"] == nil || props["ownerId"] != nil {
				t.Fatalf("clone_env_group properties = %v", props)
			}
			return
		}
		t.Fatal("clone_env_group is not listed")
	})

	t.Run("workspaceId alone clones within it", func(t *testing.T) {
		res := mcpCall(t, srv, person, "clone_env_group", map[string]any{"workspaceId": source.ID, "id": src.ID, "name": "same"})
		if res.IsError {
			t.Fatal(mcpText(res))
		}
		if _, err := groups.GetEnvGroupByName(ctx, source.ID, "same"); err != nil {
			t.Fatalf("clone is not in the source workspace: %v", err)
		}
	})

	t.Run("targetWorkspaceId clones into it", func(t *testing.T) {
		res := mcpCall(t, srv, person, "clone_env_group", map[string]any{
			"workspaceId": source.ID, "targetWorkspaceId": target.ID, "id": src.ID, "name": "named",
		})
		if res.IsError {
			t.Fatal(mcpText(res))
		}
		if text := mcpText(res); strings.Contains(text, "clone-secret") || strings.Contains(text, "clone-pem") {
			t.Fatalf("the answer reveals a value: %s", text)
		}
		requireCopied("named")
	})

	t.Run("the session's selected workspace is the source", func(t *testing.T) {
		cs := mcpSelectingSession(t, srv, person)
		selectWorkspace(t, cs, source.ID)
		if failed, text := callResult(t, cs, "clone_env_group", map[string]any{
			"targetWorkspaceId": target.ID, "id": src.ID, "name": "selected",
		}); failed {
			t.Fatal(text)
		}
		requireCopied("selected")
	})

	t.Run("a target does not stand in for the source workspace", func(t *testing.T) {
		before := total()
		requireNoWorkspaceSelected(t, mcpSessionIdentity(t, srv, person), "clone_env_group", map[string]any{
			"targetWorkspaceId": target.ID, "id": src.ID, "name": "unnamed",
		})
		if got := total(); got != before {
			t.Fatalf("groups grew %d -> %d", before, got)
		}
	})

	refused := func(t *testing.T, id core.Identity, targetID string) string {
		t.Helper()
		before := total()
		res := mcpCall(t, srv, id, "clone_env_group", map[string]any{
			"workspaceId": source.ID, "targetWorkspaceId": targetID, "id": src.ID, "name": "refused",
		})
		if !res.IsError {
			t.Fatalf("clone into %s as %s succeeded: %s", targetID, id.Subject, mcpText(res))
		}
		if got := total(); got != before {
			t.Fatalf("a refused clone grew the groups %d -> %d", before, got)
		}
		return mcpText(res)
	}
	t.Run("a destination the caller is not in reads like one that does not exist", func(t *testing.T) {
		theirs := refused(t, person, foreign.ID)
		missing := refused(t, person, "tea-00000000000000000000")
		if theirs != missing {
			t.Fatalf("foreign workspace = %q, missing workspace = %q", theirs, missing)
		}
	})
	t.Run("a role that cannot create in the destination is refused", func(t *testing.T) {
		refused(t, core.Identity{Subject: "target-viewer", Method: "session", Human: true}, target.ID)
	})
	t.Run("a role that cannot read the source's values is refused", func(t *testing.T) {
		refused(t, core.Identity{Subject: "source-viewer", Method: "session", Human: true}, target.ID)
	})
}
