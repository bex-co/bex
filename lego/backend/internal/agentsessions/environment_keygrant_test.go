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

package agentsessions

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type stubKeyGrants struct {
	grants map[string]core.KeyGrant
	err    error
}

func (g *stubKeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	if g.err != nil {
		return core.KeyGrant{}, g.err
	}
	if grant, ok := g.grants[clientID]; ok {
		return grant, nil
	}
	return core.AllKeyGrant(), nil
}

func requireDeniedActions(t *testing.T, err error, want ...core.KeyAction) {
	t.Helper()
	var ce *core.CodedError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v (%T), want CodedError %s", err, err, core.KeyPermissionDeniedCode)
	}
	if ce.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("code = %q, want %q (err=%v)", ce.Code, core.KeyPermissionDeniedCode, err)
	}
	got, _ := ce.Params["required"].([]string)
	wantStr := make([]string, len(want))
	for i, a := range want {
		wantStr[i] = string(a)
	}
	if !slices.Equal(got, wantStr) {
		t.Fatalf("required = %v, want %v (err=%v)", got, wantStr, err)
	}
}

// Defense-in-depth inside Service.UpdateEnvironment (w34-routine/063): even on
// direct service calls bypassing the API dispatch gate, scoped API keys must
// hold workspace.settings.manage for any environment update and additionally
// agents.secrets.set whenever setting or clearing modelApiKey, ahead of
// authorization audits, field validation, spend reads, and secret writes.
func TestUpdateEnvironmentEnforcesKeyGrantsDirectly(t *testing.T) {
	const (
		ws               = "tea-a"
		keyAgentsOnly    = "key-agents-rw"
		keyWorkspaceOnly = "key-workspace-rw"
		keyWorkspaceSec  = "key-workspace-and-secret"
	)

	envs := newFakeEnvironments()
	keys := &fakeModelKeys{}
	audit := &auditCapture{}
	grants := &stubKeyGrants{
		grants: map[string]core.KeyGrant{
			keyAgentsOnly:    core.KeyGrantFromEntries([]string{"agents:read_write"}),
			keyWorkspaceOnly: core.KeyGrantFromEntries([]string{"workspaces:read_write", "agents:read_write"}),
			keyWorkspaceSec:  core.KeyGrantFromEntries([]string{"workspaces:read_write", "agent_secrets:write"}),
		},
	}

	svc := environmentService(ws, envs)
	svc.ModelKeys = keys
	svc.Audit = audit
	svc.Spend = &fakeSpend{fakeEnvironments: envs, plan: "scale", trust: store.BillingTrust{PaidCycleInvoices: 3, LifetimePaidCents: 1_000_000}}
	svc.KeyGrants = grants
	svc.KeyCreators = coretest.KeyCreators{
		keyAgentsOnly:    "admin",
		keyWorkspaceOnly: "admin",
		keyWorkspaceSec:  "admin",
	}
	// Make all three API keys carry admin tuples (matching an admin creator).
	origAuthz := svc.Authz
	svc.Authz = authzFunc(func(ctx context.Context, subject, relation, object string) (bool, error) {
		switch strings.TrimPrefix(subject, "user:") {
		case keyAgentsOnly, keyWorkspaceOnly, keyWorkspaceSec:
			return origAuthz.Check(ctx, "user:admin", relation, object)
		}
		return origAuthz.Check(ctx, subject, relation, object)
	})

	t.Run("agents-only key refused for non-secret, spend-cap, and model-key updates", func(t *testing.T) {
		ctx := apiKeyCaller(keyAgentsOnly)

		_, err := svc.UpdateEnvironment(ctx, ws, EnvironmentInput{NetworkTier: ptr(NetworkTierFull)})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)

		badCap := 999999.0
		_, err = svc.UpdateEnvironment(ctx, ws, EnvironmentInput{AgentModelMonthlySpendCapUSD: &badCap})
		requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage)
		if strings.Contains(err.Error(), "2000") || strings.Contains(err.Error(), "20000") {
			t.Fatalf("refusal leaked plan cap figures: %v", err)
		}

		// Both set+clear conflict and valid set/clear must refuse with both
		// missing actions ahead of modelKeyChange validation and OpenBao.
		for _, in := range []EnvironmentInput{
			{ModelAPIKey: ptr("sk-denied"), ClearModelAPIKey: true},
			{ModelAPIKey: ptr("sk-denied")},
			{ClearModelAPIKey: true},
		} {
			_, err = svc.UpdateEnvironment(ctx, ws, in)
			requireDeniedActions(t, err, core.KeyWorkspaceSettingsManage, core.KeyAgentsSecretsSet)
		}

		if len(envs.rows) != 0 {
			t.Fatalf("refused agents-only calls mutated environments: %+v", envs.rows)
		}
		if len(keys.data) != 0 {
			t.Fatalf("refused agents-only calls mutated model keys: %+v", keys.data)
		}
		if len(audit.events) != 0 {
			t.Fatalf("grant-refused calls must not record allowed audit rows: %+v", audit.events)
		}
	})

	t.Run("workspaces read_write without agent_secrets write allows settings and spend cap, refuses modelApiKey", func(t *testing.T) {
		ctx := apiKeyCaller(keyWorkspaceOnly)
		capUSD := 5000.0
		got, err := svc.UpdateEnvironment(ctx, ws, EnvironmentInput{
			NetworkTier:                  ptr(NetworkTierFull),
			AgentModelMonthlySpendCapUSD: &capUSD,
		})
		if err != nil {
			t.Fatalf("non-secret + spend-cap update failed: %v", err)
		}
		if got.NetworkTier != NetworkTierFull || got.AgentModelMonthlySpendCapUSD == nil || *got.AgentModelMonthlySpendCapUSD != 5000 {
			t.Fatalf("updated env = %+v, want full tier and $5000 cap", got)
		}
		auditCountBefore := len(audit.events)

		for _, in := range []EnvironmentInput{
			{ModelAPIKey: ptr("sk-denied"), ClearModelAPIKey: true},
			{ModelAPIKey: ptr("")},
			{ModelAPIKey: ptr("sk-denied")},
			{ClearModelAPIKey: true},
			{NetworkTier: ptr(NetworkTierRegistries), ModelAPIKey: ptr("sk-denied")},
		} {
			_, err = svc.UpdateEnvironment(ctx, ws, in)
			requireDeniedActions(t, err, core.KeyAgentsSecretsSet)
		}
		if len(keys.data) != 0 {
			t.Fatalf("refused model key writes touched OpenBao: %+v", keys.data)
		}
		if envs.rows[ws].NetworkTier != NetworkTierFull {
			t.Fatalf("refused combined update mutated networkTier to %q", envs.rows[ws].NetworkTier)
		}
		if len(audit.events) != auditCountBefore {
			t.Fatalf("grant-refused model key writes recorded extra audit rows: %+v", audit.events[auditCountBefore:])
		}
	})

	t.Run("workspaces read_write plus agent_secrets write sets and clears modelApiKey", func(t *testing.T) {
		ctx := apiKeyCaller(keyWorkspaceSec)
		got, err := svc.UpdateEnvironment(ctx, ws, EnvironmentInput{ModelAPIKey: ptr("sk-allowed-key")})
		if err != nil || !got.ModelKeySet {
			t.Fatalf("set modelApiKey = (%+v, %v), want ModelKeySet=true", got, err)
		}
		if len(keys.data) != 1 {
			t.Fatalf("expected 1 stored model key, got %+v", keys.data)
		}
		got, err = svc.UpdateEnvironment(ctx, ws, EnvironmentInput{ClearModelAPIKey: true})
		if err != nil || got.ModelKeySet {
			t.Fatalf("clear modelApiKey = (%+v, %v), want ModelKeySet=false", got, err)
		}
		if len(keys.data) != 0 {
			t.Fatalf("expected cleared model keys, got %+v", keys.data)
		}
	})

	t.Run("grant-store outage fails closed before authorization or validation", func(t *testing.T) {
		grants.err = errors.New("db down")
		defer func() { grants.err = nil }()
		auditCountBefore := len(audit.events)
		_, err := svc.UpdateEnvironment(apiKeyCaller(keyWorkspaceSec), ws, EnvironmentInput{ModelAPIKey: ptr("sk-outage")})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("outage err = %v, want ErrAuthzUnavailable", err)
		}
		if len(audit.events) != auditCountBefore {
			t.Fatalf("outage call wrote audit rows: %+v", audit.events[auditCountBefore:])
		}
	})
}

type authzFunc func(ctx context.Context, subject, relation, object string) (bool, error)

func (f authzFunc) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	return f(ctx, subject, relation, object)
}
