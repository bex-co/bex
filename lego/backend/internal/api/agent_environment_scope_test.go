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
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type apiFakeAgentEnvStore struct {
	mu   sync.Mutex
	rows map[string]store.AgentEnvironment
}

func newAPIFakeAgentEnvStore() *apiFakeAgentEnvStore {
	return &apiFakeAgentEnvStore{rows: map[string]store.AgentEnvironment{}}
}

func (f *apiFakeAgentEnvStore) GetAgentEnvironment(_ context.Context, ws string) (store.AgentEnvironment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[ws]
	if !ok {
		return store.AgentEnvironment{}, store.ErrNotFound
	}
	return row, nil
}

func (f *apiFakeAgentEnvStore) UpsertAgentEnvironment(_ context.Context, ws string, patch store.AgentEnvironmentPatch) (store.AgentEnvironment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.applyLocked(ws, patch), nil
}

func (f *apiFakeAgentEnvStore) UpsertAgentEnvironmentLocked(ctx context.Context, ws string, patch store.AgentEnvironmentPatch, write func(ctx context.Context, current store.AgentEnvironment) error) (store.AgentEnvironment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	current := f.rows[ws]
	if err := write(ctx, current); err != nil {
		return store.AgentEnvironment{}, err
	}
	return f.applyLocked(ws, patch), nil
}

func (f *apiFakeAgentEnvStore) applyLocked(ws string, patch store.AgentEnvironmentPatch) store.AgentEnvironment {
	row, ok := f.rows[ws]
	if !ok {
		row = store.AgentEnvironment{WorkspaceID: ws, NetworkTier: agentsessions.NetworkTierRegistries, CustomHosts: []string{}}
	}
	if patch.NetworkTier != nil {
		row.NetworkTier = *patch.NetworkTier
	}
	if patch.GitHubCLIDisabled != nil {
		row.GitHubCLIDisabled = *patch.GitHubCLIDisabled
	}
	if patch.SpendCapOverrideMicroUSD != nil {
		v := *patch.SpendCapOverrideMicroUSD
		row.SpendCapOverrideMicroUSD = &v
	}
	if patch.ClearSpendCapOverride {
		row.SpendCapOverrideMicroUSD = nil
	}
	if patch.ModelKeySet != nil {
		row.ModelKeySetAt = nil
		if *patch.ModelKeySet {
			at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
			row.ModelKeySetAt = &at
		}
	}
	row.UpdatedAt = time.Date(2026, 12, 7, 0, 0, 1, 0, time.UTC)
	f.rows[ws] = row
	return row
}

type apiFakeAgentSpendStore struct {
	envs *apiFakeAgentEnvStore
	plan string
}

func (f *apiFakeAgentSpendStore) AgentSpendInputs(_ context.Context, ws string, _ time.Time) (store.AgentSpendInputs, error) {
	f.envs.mu.Lock()
	defer f.envs.mu.Unlock()
	row := f.envs.rows[ws]
	return store.AgentSpendInputs{
		Plan:             f.plan,
		Trust:            store.BillingTrust{PaidCycleInvoices: 3, LifetimePaidCents: 1_000_000},
		OverrideMicroUSD: row.SpendCapOverrideMicroUSD,
		ModelKeySet:      row.ModelKeySet(),
	}, nil
}

// Scoped API keys updating the workspace's agent environment must hold
// workspace.settings.manage (workspaces:read_write) across REST, GraphQL, and
// MCP, and must additionally hold agents.secrets.set (agent_secrets:write)
// whenever setting or clearing the BYOK modelApiKey (w34-routine/063).
func TestUpdateAgentEnvironmentScopedKeyPermissionsAcrossSurfaces(t *testing.T) {
	wantStatic := []core.KeyAction{core.KeyWorkspaceSettingsManage}
	for _, op := range []string{
		"GQL Mutation.updateAgentEnvironment",
		"MCP update_agent_environment",
		"REST PATCH /v1/agent-environment",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, wantStatic) {
			t.Errorf("keyPermissionOps[%q] = %v, want %v", op, got, wantStatic)
		}
	}

	const (
		ws               = "tea-a"
		adminUser        = "admin-user"
		keyAgentsOnly    = "key-agents-rw"
		keyWorkspaceOnly = "key-workspace-rw"
		keyWorkspaceAg   = "key-workspace-agents-rw"
		keyWorkspaceSec  = "key-workspace-secrets"
		keyAll           = "key-all"
	)

	roles := subjectRoles{
		adminUser:        "admin",
		keyAgentsOnly:    "admin",
		keyWorkspaceOnly: "admin",
		keyWorkspaceAg:   "admin",
		keyWorkspaceSec:  "admin",
		keyAll:           "admin",
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{
		keyAgentsOnly:    grantOf("agents:read_write"),
		keyWorkspaceOnly: grantOf("workspaces:read_write"),
		keyWorkspaceAg:   grantOf("workspaces:read_write", "agents:read_write"),
		keyWorkspaceSec:  grantOf("workspaces:read_write", "agent_secrets:write"),
		keyAll:           core.AllKeyGrant(),
	}}
	envs := newAPIFakeAgentEnvStore()
	spend := &apiFakeAgentSpendStore{envs: envs, plan: "scale"}
	kv := newMemSecretStore()

	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Authz:     roles,
		Workspace: coretest.Workspaces{ws},
		KeyCreators: coretest.KeyCreators{
			keyAgentsOnly:    adminUser,
			keyWorkspaceOnly: adminUser,
			keyWorkspaceAg:   adminUser,
			keyWorkspaceSec:  adminUser,
			keyAll:           adminUser,
		},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:               kv,
		AgentEnvironmentStore: envs,
		AgentSpendStore:       spend,
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	assertDeniedAllSurfaces := func(t *testing.T, id core.Identity, restBody, gqlInput string, mcpArgs map[string]any, wantAction core.KeyAction, wantLabel string, forbidLeak bool) {
		t.Helper()
		wantRequired := []string{string(wantAction)}

		status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, restBody)
		if !grantRefused(status, body) {
			t.Fatalf("REST %s = %d %v, want 403 %s", restBody, status, body, core.KeyPermissionDeniedCode)
		}
		if got := restRequiredGrants(body); !slices.Equal(got, wantRequired) {
			t.Errorf("REST required = %v, want %v", got, wantRequired)
		}
		if msg, _ := body["message"].(string); !strings.Contains(msg, wantLabel) {
			t.Errorf("REST message = %q, want %q", msg, wantLabel)
		}
		if forbidLeak {
			raw, _ := json.Marshal(body)
			for _, needle := range []string{"planCapUsd", "maxUsd", "2000", "20000"} {
				if strings.Contains(string(raw), needle) {
					t.Errorf("REST refusal leaked %q: %s", needle, raw)
				}
			}
		}

		doc := `mutation { updateAgentEnvironment(ownerId: "` + ws + `", input: ` + gqlInput + `) { networkTier modelKeySet } }`
		out := graphqlDo(t, srv, id, doc)
		if code := graphqlCode(out); code != core.KeyPermissionDeniedCode {
			t.Fatalf("GraphQL %s code = %q, want %q (%v)", gqlInput, code, core.KeyPermissionDeniedCode, out)
		}
		if got := graphqlRequiredGrants(out); !slices.Equal(got, wantRequired) {
			t.Errorf("GraphQL required = %v, want %v", got, wantRequired)
		}
		errs, _ := out["errors"].([]any)
		msg, _ := errs[0].(map[string]any)["message"].(string)
		if !strings.Contains(msg, wantLabel) {
			t.Errorf("GraphQL message = %q, want %q", msg, wantLabel)
		}
		if forbidLeak {
			raw, _ := json.Marshal(out)
			for _, needle := range []string{"planCapUsd", "maxUsd", "2000", "20000"} {
				if strings.Contains(string(raw), needle) {
					t.Errorf("GraphQL refusal leaked %q: %s", needle, raw)
				}
			}
		}

		res := mcpCall(t, srv, id, "update_agent_environment", mcpArgs)
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, core.KeyPermissionDeniedCode) {
			t.Fatalf("MCP %v = isError=%v text=%q, want %s", mcpArgs, res.IsError, text, core.KeyPermissionDeniedCode)
		}
		if !strings.Contains(text, wantLabel) {
			t.Errorf("MCP text = %q, want %q", text, wantLabel)
		}
		if forbidLeak {
			for _, needle := range []string{"planCapUsd", "maxUsd", "2000", "20000"} {
				if strings.Contains(text, needle) {
					t.Errorf("MCP refusal leaked %q: %s", needle, text)
				}
			}
		}
	}

	const (
		wsManageLabel  = "Update workspace settings, plan, and billing"
		secManageLabel = "Set and delete agent secret values"
	)

	t.Run("agents read_write key refused on settings, spend cap, and modelApiKey across all surfaces", func(t *testing.T) {
		id := keyOf(keyAgentsOnly)
		// Bypass C: non-secret workspace setting.
		assertDeniedAllSurfaces(t, id,
			`{"networkTier":"full"}`,
			`{networkTier: FULL}`,
			map[string]any{"networkTier": "full"},
			core.KeyWorkspaceSettingsManage, wsManageLabel, false)
		// Bypass A: out-of-range spend cap must not reach validateSpendCap or leak planCapUsd/maxUsd.
		assertDeniedAllSurfaces(t, id,
			`{"agentModelMonthlySpendCapUsd":999999}`,
			`{agentModelMonthlySpendCapUsd: 999999}`,
			map[string]any{"agentModelMonthlySpendCapUsd": 999999},
			core.KeyWorkspaceSettingsManage, wsManageLabel, true)
		// Bypass A (in-range spend cap).
		assertDeniedAllSurfaces(t, id,
			`{"agentModelMonthlySpendCapUsd":5000}`,
			`{agentModelMonthlySpendCapUsd: 5000}`,
			map[string]any{"agentModelMonthlySpendCapUsd": 5000},
			core.KeyWorkspaceSettingsManage, wsManageLabel, false)
		// Bypass B: modelApiKey + clearModelApiKey conflict, set, and clear.
		assertDeniedAllSurfaces(t, id,
			`{"modelApiKey":"sk-qa-not-saved","clearModelApiKey":true}`,
			`{modelApiKey: "sk-qa-not-saved", clearModelApiKey: true}`,
			map[string]any{"modelApiKey": "sk-qa-not-saved", "clearModelApiKey": true},
			core.KeyWorkspaceSettingsManage, wsManageLabel, false)
		assertDeniedAllSurfaces(t, id,
			`{"modelApiKey":"sk-qa-not-saved"}`,
			`{modelApiKey: "sk-qa-not-saved"}`,
			map[string]any{"modelApiKey": "sk-qa-not-saved"},
			core.KeyWorkspaceSettingsManage, wsManageLabel, false)
		assertDeniedAllSurfaces(t, id,
			`{"clearModelApiKey":true}`,
			`{clearModelApiKey: true}`,
			map[string]any{"clearModelApiKey": true},
			core.KeyWorkspaceSettingsManage, wsManageLabel, false)

		if len(envs.rows) != 0 {
			t.Fatalf("agents-only key mutated environment rows: %+v", envs.rows)
		}
		if len(kv.m) != 0 {
			t.Fatalf("agents-only key mutated OpenBao secrets: %+v", kv.m)
		}
	})

	t.Run("workspaces read_write without agent_secrets write allows settings and spend caps, refuses modelApiKey", func(t *testing.T) {
		for _, keyID := range []string{keyWorkspaceAg, keyWorkspaceOnly} {
			id := keyOf(keyID)

			// Non-secret settings and spend cap succeed across REST, GraphQL, and MCP.
			status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws,
				`{"networkTier":"full","agentModelMonthlySpendCapUsd":5000}`)
			if status != http.StatusOK || body["networkTier"] != "full" {
				t.Fatalf("%s REST non-secret update = %d %v, want 200 full", keyID, status, body)
			}
			out := graphqlDo(t, srv, id, `mutation { updateAgentEnvironment(ownerId: "`+ws+`", input: {githubCliEnabled: false, agentModelMonthlySpendCapUsd: 6000}) { githubCliEnabled agentModelMonthlySpendCapUsd } }`)
			if out["errors"] != nil {
				t.Fatalf("%s GraphQL non-secret update failed: %v", keyID, out)
			}
			res := mcpCall(t, srv, id, "update_agent_environment", map[string]any{
				"networkTier":                    "registries",
				"resetAgentModelMonthlySpendCap": true,
			})
			if res.IsError {
				t.Fatalf("%s MCP non-secret update failed: %s", keyID, mcpText(res))
			}

			// Model key set, clear, empty, and set+clear conflict are all refused with agents.secrets.set.
			assertDeniedAllSurfaces(t, id,
				`{"modelApiKey":"sk-denied","clearModelApiKey":true}`,
				`{modelApiKey: "sk-denied", clearModelApiKey: true}`,
				map[string]any{"modelApiKey": "sk-denied", "clearModelApiKey": true},
				core.KeyAgentsSecretsSet, secManageLabel, false)
			assertDeniedAllSurfaces(t, id,
				`{"modelApiKey":"sk-denied"}`,
				`{modelApiKey: "sk-denied"}`,
				map[string]any{"modelApiKey": "sk-denied"},
				core.KeyAgentsSecretsSet, secManageLabel, false)
			assertDeniedAllSurfaces(t, id,
				`{"clearModelApiKey":true}`,
				`{clearModelApiKey: true}`,
				map[string]any{"clearModelApiKey": true},
				core.KeyAgentsSecretsSet, secManageLabel, false)
			assertDeniedAllSurfaces(t, id,
				`{"networkTier":"full","modelApiKey":"sk-denied"}`,
				`{networkTier: FULL, modelApiKey: "sk-denied"}`,
				map[string]any{"networkTier": "full", "modelApiKey": "sk-denied"},
				core.KeyAgentsSecretsSet, secManageLabel, false)

			if len(kv.m) != 0 {
				t.Fatalf("%s mutated OpenBao despite missing agent_secrets:write: %+v", keyID, kv.m)
			}
			if envs.rows[ws].NetworkTier != agentsessions.NetworkTierRegistries {
				t.Fatalf("%s combined refused update mutated networkTier to %q", keyID, envs.rows[ws].NetworkTier)
			}
		}
	})

	t.Run("workspaces read_write plus agent_secrets write sets and clears modelApiKey across all surfaces", func(t *testing.T) {
		id := keyOf(keyWorkspaceSec)

		status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, `{"modelApiKey":"sk-rest-ok"}`)
		if status != http.StatusOK || body["modelKeySet"] != true {
			t.Fatalf("REST set modelApiKey = %d %v, want 200 modelKeySet=true", status, body)
		}
		out := graphqlDo(t, srv, id, `mutation { updateAgentEnvironment(ownerId: "`+ws+`", input: {clearModelApiKey: true}) { modelKeySet } }`)
		if out["errors"] != nil {
			t.Fatalf("GraphQL clearModelApiKey failed: %v", out)
		}
		res := mcpCall(t, srv, id, "update_agent_environment", map[string]any{"modelApiKey": "sk-mcp-ok"})
		if res.IsError {
			t.Fatalf("MCP set modelApiKey failed: %s", mcpText(res))
		}
		res = mcpCall(t, srv, id, "update_agent_environment", map[string]any{"clearModelApiKey": true})
		if res.IsError {
			t.Fatalf("MCP clearModelApiKey failed: %s", mcpText(res))
		}
	})

	t.Run("All-permission API key and human admin remain unaffected", func(t *testing.T) {
		for _, id := range []core.Identity{
			keyOf(keyAll),
			{Subject: adminUser, Method: core.MethodSession},
		} {
			status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, `{"modelApiKey":"sk-all-ok"}`)
			if status != http.StatusOK || body["modelKeySet"] != true {
				t.Fatalf("%s REST set modelApiKey = %d %v, want 200 modelKeySet=true", id.Subject, status, body)
			}
			status, body = restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, `{"clearModelApiKey":true}`)
			if status != http.StatusOK || body["modelKeySet"] != false {
				t.Fatalf("%s REST clearModelApiKey = %d %v, want 200 modelKeySet=false", id.Subject, status, body)
			}
		}
	})

	t.Run("creator role ceiling still refuses demoted admin key even with both grants", func(t *testing.T) {
		roles[adminUser] = "developer"
		defer func() { roles[adminUser] = "admin" }()
		id := keyOf(keyWorkspaceSec)

		status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, `{"modelApiKey":"sk-demoted"}`)
		if status != http.StatusForbidden || body["code"] == core.KeyPermissionDeniedCode {
			t.Fatalf("demoted creator REST = %d %v, want 403 FORBIDDEN (not key_permission_denied)", status, body)
		}
		out := graphqlDo(t, srv, id, `mutation { updateAgentEnvironment(ownerId: "`+ws+`", input: {networkTier: FULL}) { networkTier } }`)
		if code := graphqlCode(out); code != "FORBIDDEN" {
			t.Fatalf("demoted creator GraphQL code = %q, want FORBIDDEN (%v)", code, out)
		}
		res := mcpCall(t, srv, id, "update_agent_environment", map[string]any{"modelApiKey": "sk-demoted"})
		if !res.IsError || strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Fatalf("demoted creator MCP = isError=%v text=%q, want FORBIDDEN", res.IsError, mcpText(res))
		}
	})

	t.Run("grant-store outage fails closed across all surfaces", func(t *testing.T) {
		grants.err = errors.New("grant store down")
		defer func() { grants.err = nil }()
		id := keyOf(keyWorkspaceSec)

		status, _ := restAs(t, srv, id, http.MethodPatch, "/v1/agent-environment?ownerId="+ws, `{"networkTier":"full"}`)
		if status != http.StatusServiceUnavailable {
			t.Fatalf("outage REST status = %d, want 503", status)
		}
		out := graphqlDo(t, srv, id, `mutation { updateAgentEnvironment(ownerId: "`+ws+`", input: {networkTier: FULL}) { networkTier } }`)
		if out["errors"] == nil {
			t.Fatalf("outage GraphQL unexpectedly succeeded: %v", out)
		}
		res := mcpCall(t, srv, id, "update_agent_environment", map[string]any{"networkTier": "full"})
		if !res.IsError {
			t.Fatalf("outage MCP unexpectedly succeeded: %s", mcpText(res))
		}
	})
}
