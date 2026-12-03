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
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The coherent environment save is one verb per resource kind reached through
// several projections: secrets.PatchEnvironment for services and build
// sources (REST PATCH on each kind's route, GraphQL patchServiceEnvironment,
// MCP patch_service_environment) and envgroups.PatchEnvironment for groups
// (REST PATCH .../contents, GraphQL patchEnvGroupEnvironment, MCP
// patch_env_group_environment). It writes env-var and secret-file values and
// nothing else — the rollout it may open follows the same rules as the
// single-item saves — so the dispatch gate must hold a scoped key to the
// env-set grant of the target's kind on every projection, never the
// unrelated projects.move grant ("Move resources into or out of an
// environment"). REST PATCH /v1/env-groups/{id}/environment is the exception
// that proves the shape: it moves the group (MoveEnvGroup), so it keeps the
// move grant.
func TestCoherentSaveGrantsAreEnvSetOnEverySurface(t *testing.T) {
	for _, tc := range []struct {
		op   string
		want []core.KeyAction
	}{
		{"REST PATCH /v1/services/{id}/environment", []core.KeyAction{core.KeyServicesEnvSet}},
		{"GQL Mutation.patchServiceEnvironment", []core.KeyAction{core.KeyServicesEnvSet}},
		{"MCP patch_service_environment", []core.KeyAction{core.KeyServicesEnvSet}},
		{"REST PATCH /v1/build-sources/{buildSourceId}/environment", []core.KeyAction{core.KeyBuildSourcesEnvSet}},
		{"REST PATCH /v1/env-groups/{id}/contents", []core.KeyAction{core.KeyEnvGroupsValuesSet}},
		{"GQL Mutation.patchEnvGroupEnvironment", []core.KeyAction{core.KeyEnvGroupsValuesSet}},
		{"MCP patch_env_group_environment", []core.KeyAction{core.KeyEnvGroupsValuesSet}},
		// The move op keeps its move grant.
		{"REST PATCH /v1/env-groups/{id}/environment", []core.KeyAction{core.KeyProjectsMove}},
	} {
		if got := keyPermissionOps[tc.op]; !equalKeyActions(got, tc.want) {
			t.Errorf("%s: gate grant = %v, want %v", tc.op, got, tc.want)
		}
	}
}

func equalKeyActions(a, b []core.KeyAction) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Both directions of the same invariant, through the live gate (authorization
// is off in this harness, so the grant is the only thing that can refuse): a
// key scoped to exactly the env-set grant is served on every projection of
// the coherent save, while a key scoped to only the projects area is refused
// on all of them even though it holds the grant the gate used to ask for.
func TestCoherentSaveGateAgreesAcrossSurfaces(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	envKey := keyOf("key-coherent-env")
	grants.set(envKey.Subject, grantOf("services_env:write"))
	moveKey := keyOf("key-coherent-move")
	grants.set(moveKey.Subject, grantOf("projects:read_write"))
	groupKey := keyOf("key-coherent-group")
	grants.set(groupKey.Subject, grantOf("env_group_values:write"))

	saveBody := `{"saveMode":"save_only"}`
	t.Run("env-scoped key is served", func(t *testing.T) {
		if status, body := restAs(t, srv, envKey, http.MethodPatch, "/v1/services/web/environment", saveBody); grantRefused(status, body) {
			t.Errorf("services_env:write key refused PATCH /v1/services/web/environment: %v", body)
		}
		if out := graphqlDo(t, srv, envKey, `mutation { patchServiceEnvironment(serviceId: "web", saveMode: "save_only") { rolledOut } }`); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("services_env:write key refused patchServiceEnvironment: %v", out)
		}
		if res := mcpCall(t, srv, envKey, "patch_service_environment", map[string]any{"serviceId": "web", "saveMode": "save_only"}); res.IsError && strings.Contains(mcpText(res), "not granted") {
			t.Errorf("services_env:write key refused patch_service_environment: %s", mcpText(res))
		}
	})
	t.Run("projects-only key is refused", func(t *testing.T) {
		if status, body := restAs(t, srv, moveKey, http.MethodPatch, "/v1/services/web/environment", saveBody); !grantRefused(status, body) {
			t.Errorf("projects-only key PATCH /v1/services/web/environment = %d %v, want 403 %s", status, body, core.KeyPermissionDeniedCode)
		}
		if out := graphqlDo(t, srv, moveKey, `mutation { patchServiceEnvironment(serviceId: "web", saveMode: "save_only") { rolledOut } }`); graphqlCode(out) != core.KeyPermissionDeniedCode {
			t.Errorf("projects-only key ran patchServiceEnvironment: %v", out)
		}
		if res := mcpCall(t, srv, moveKey, "patch_service_environment", map[string]any{"serviceId": "web", "saveMode": "save_only"}); !res.IsError || !strings.Contains(mcpText(res), "not granted") {
			t.Errorf("projects-only key ran patch_service_environment: %s", mcpText(res))
		}
	})
	t.Run("group projections agree", func(t *testing.T) {
		if out := graphqlDo(t, srv, groupKey, `mutation { patchEnvGroupEnvironment(id: "evg-1", saveMode: "save_only") { rolledOut } }`); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("env_group_values:write key refused patchEnvGroupEnvironment: %v", out)
		}
		if res := mcpCall(t, srv, groupKey, "patch_env_group_environment", map[string]any{"id": "evg-1", "saveMode": "save_only"}); res.IsError && strings.Contains(mcpText(res), "not granted") {
			t.Errorf("env_group_values:write key refused patch_env_group_environment: %s", mcpText(res))
		}
		if out := graphqlDo(t, srv, moveKey, `mutation { patchEnvGroupEnvironment(id: "evg-1", saveMode: "save_only") { rolledOut } }`); graphqlCode(out) != core.KeyPermissionDeniedCode {
			t.Errorf("projects-only key ran patchEnvGroupEnvironment: %v", out)
		}
		if res := mcpCall(t, srv, moveKey, "patch_env_group_environment", map[string]any{"id": "evg-1", "saveMode": "save_only"}); !res.IsError || !strings.Contains(mcpText(res), "not granted") {
			t.Errorf("projects-only key ran patch_env_group_environment: %s", mcpText(res))
		}
	})
	// The build-source REST route already holds its kind's grant; pin the hold.
	t.Run("build-source REST route holds", func(t *testing.T) {
		buildKey := keyOf("key-coherent-build")
		grants.set(buildKey.Subject, grantOf("build_source_env:write"))
		if status, body := restAs(t, srv, buildKey, http.MethodPatch, "/v1/build-sources/bds-1/environment", saveBody); grantRefused(status, body) {
			t.Errorf("build_source_env:write key refused PATCH /v1/build-sources/bds-1/environment: %v", body)
		}
	})
}
