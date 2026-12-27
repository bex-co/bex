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
	"fmt"
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type fixedWorkspaceResolver struct{ tenant string }

func (r fixedWorkspaceResolver) Tenant(context.Context, core.Identity) (string, bool) {
	return r.tenant, true
}

func (r fixedWorkspaceResolver) IsMember(_ context.Context, _ core.Identity, tenantID string) (bool, error) {
	return tenantID == r.tenant, nil
}

type allowAllChecker struct{}

func (allowAllChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// TestScopedAPIKeyViewerCapabilitiesAcrossSurfaces (w34-routine/038):
// MCP get_viewer_capabilities, REST GET /v1/viewer/capabilities, and GraphQL
// viewerCapabilities must all intersect the creator's role with a scoped API
// key's grant — denying all 10 capabilities for a Clear-All key and denying
// write/sensitive/logs/billing/activity/keys capabilities for a services:read
// key — while preserving full admin capabilities for All keys and human
// sessions. A key that may only read the audit log is told it can do none of
// the 10, and still reads the log (w34-routine/588).
func TestScopedAPIKeyViewerCapabilitiesAcrossSurfaces(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:    fakeClient(),
		Namespace: "default",
		Workspace: fixedWorkspaceResolver{tenant: "tea-a"},
		Authz:     allowAllChecker{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{Audit: &audit.Service{Base: base, Store: &fakeAuditStore{}}})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	clearKey := keyOf("key-clear-all")
	grants.set(clearKey.Subject, grantOf())
	svcReadKey := keyOf("key-services-read")
	grants.set(svcReadKey.Subject, grantOf("services:read"))
	agentsReadKey := keyOf("key-agents-read")
	grants.set(agentsReadKey.Subject, grantOf("agents:read"))
	gitReadKey := keyOf("key-git-read")
	grants.set(gitReadKey.Subject, grantOf("git:read"))
	auditReadKey := keyOf("key-audit-read")
	grants.set(auditReadKey.Subject, grantOf("audit_logs:read"))
	allKey := keyOf("key-all")
	grants.set(allKey.Subject, core.AllKeyGrant())
	human := core.Identity{Subject: "admin-human", Method: core.MethodSession}

	allTrue := map[string]bool{
		core.RelCanView: true, core.RelCanViewLogs: true, core.RelCanOperate: true,
		core.RelCanCreate: true, core.RelCanViewSensitive: true, core.RelCanManageKeys: true,
		core.RelCanManage: true, core.RelCanManageBilling: true, core.RelCanViewBilling: true,
		core.RelCanViewActivity: true,
	}

	assertCaps := func(t *testing.T, surface string, caps members.Capabilities, want map[string]bool) {
		t.Helper()
		bools := map[string]bool{
			core.RelCanView:          caps.CanView,
			core.RelCanViewLogs:      caps.CanViewLogs,
			core.RelCanOperate:       caps.CanOperate,
			core.RelCanCreate:        caps.CanCreate,
			core.RelCanViewSensitive: caps.CanViewSensitive,
			core.RelCanManageKeys:    caps.CanManageKeys,
			core.RelCanManage:        caps.CanManage,
			core.RelCanManageBilling: caps.CanManageBilling,
			core.RelCanViewBilling:   caps.CanViewBilling,
			core.RelCanViewActivity:  caps.CanViewActivity,
		}
		if len(caps.Grants) != 10 {
			t.Fatalf("%s: got %d grants, want 10: %+v", surface, len(caps.Grants), caps.Grants)
		}
		grantByAction := make(map[string]members.CapabilityGrant, len(caps.Grants))
		for _, g := range caps.Grants {
			grantByAction[g.Action] = g
		}
		for rel, got := range bools {
			if got != want[rel] {
				t.Errorf("%s %s = %v, want %v", surface, rel, got, want[rel])
			}
			g, ok := grantByAction[rel]
			if !ok {
				t.Errorf("%s missing grant for %s", surface, rel)
				continue
			}
			if want[rel] {
				if g.Outcome != core.DecisionAllowed || g.Reason != "" {
					t.Errorf("%s %s grant = %+v, want allowed", surface, rel, g)
				}
			} else if g.Outcome != core.DecisionDenied || g.Reason != core.ReasonInsufficientPermission {
				t.Errorf("%s %s grant = %+v, want denied/insufficient_permission", surface, rel, g)
			}
		}
	}

	const gqlQuery = `query { viewerCapabilities(ownerId: "tea-a") { canView canViewLogs canOperate canCreate canViewSensitive canManageKeys canManage canManageBilling canViewBilling canViewActivity grants { action outcome reason } } }`

	for _, tc := range []struct {
		name string
		id   core.Identity
		want map[string]bool
	}{
		{"Clear-All key", clearKey, map[string]bool{}},
		{"services:read key", svcReadKey, map[string]bool{core.RelCanView: true}},
		{"agents:read key", agentsReadKey, map[string]bool{core.RelCanView: true}},
		{"git:read key", gitReadKey, map[string]bool{core.RelCanView: true}},
		{"audit_logs:read key", auditReadKey, map[string]bool{}},
		{"All key", allKey, allTrue},
		{"human session", human, allTrue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// REST
			status, rawREST := restAs(t, srv, tc.id, http.MethodGet, "/v1/viewer/capabilities?ownerId=tea-a", "")
			if status != http.StatusOK {
				t.Fatalf("REST status = %d: %v", status, rawREST)
			}
			restBytes, _ := json.Marshal(rawREST)
			var restCaps members.Capabilities
			if err := json.Unmarshal(restBytes, &restCaps); err != nil {
				t.Fatalf("unmarshal REST caps: %v", err)
			}
			assertCaps(t, "REST", restCaps, tc.want)

			// GraphQL
			gqlOut := graphqlDo(t, srv, tc.id, gqlQuery)
			if gqlOut["errors"] != nil {
				t.Fatalf("GraphQL errors: %v", gqlOut["errors"])
			}
			data, _ := gqlOut["data"].(map[string]any)
			gqlBytes, _ := json.Marshal(data["viewerCapabilities"])
			var gqlCaps members.Capabilities
			if err := json.Unmarshal(gqlBytes, &gqlCaps); err != nil {
				t.Fatalf("unmarshal GraphQL caps: %v", err)
			}
			assertCaps(t, "GraphQL", gqlCaps, tc.want)

			// MCP
			mcpRes := mcpCall(t, srv, tc.id, "get_viewer_capabilities", map[string]any{})
			if mcpRes.IsError {
				t.Fatalf("MCP get_viewer_capabilities error: %s", mcpText(mcpRes))
			}
			var mcpCaps members.Capabilities
			if err := json.Unmarshal([]byte(mcpText(mcpRes)), &mcpCaps); err != nil {
				t.Fatalf("unmarshal MCP caps (%s): %v", mcpText(mcpRes), err)
			}
			assertCaps(t, "MCP", mcpCaps, tc.want)
		})
	}

	// What the audit key was granted still works on both surfaces that serve
	// the log.
	if status, body := restAs(t, srv, auditReadKey, http.MethodGet, "/v1/owners/tea-a/audit-logs", ""); status != http.StatusOK {
		t.Errorf("REST audit log with the audit_logs:read key = %d %v, want 200", status, body)
	}
	if out := graphqlDo(t, srv, auditReadKey, `{ auditLogs(ownerId: "tea-a") { id } }`); out["errors"] != nil {
		t.Errorf("GraphQL audit log with the audit_logs:read key: %v", out["errors"])
	}
}

// TestScopedAPIKeyActionCapabilitiesProjections (w34-routine/038): all five
// GraphQL *Actions projections (serverActions, deployActions, databaseActions,
// keyValueActions, envGroupActions) must intersect every projected action with
// the exact KeyAction its verb enforces — before preconditions or protection
// reads — while leaving All keys and human sessions unchanged.
func TestScopedAPIKeyActionCapabilitiesProjections(t *testing.T) {
	web := ownedApp("web", "tea-a")
	web.Labels[core.LabelAppID] = ids.New(ids.Service)
	web.Labels[store.LabelManagedBy] = store.ManagedByValue
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Spec.Tier = "starter"
	web.Spec.Suspended = true // proves denied actions omit preconditions

	cron := ownedApp("nightly", "tea-a")
	cron.Labels[core.LabelAppID] = ids.New(ids.Service)
	cron.Spec.Type = appv1alpha1.TypeCronJob
	cron.Spec.Schedule = "0 * * * *"
	cron.Spec.Suspended = true

	db := ownedDB(ids.New(ids.Postgres), "tea-a")
	db.Labels[core.LabelEnvironment] = "env-1"
	db.Spec.Suspended = true

	kv := ownedKV(ids.New(ids.KeyValue), "tea-a")
	kv.Labels[core.LabelEnvironment] = "env-1"
	kv.Spec.Suspended = true

	evgStore := envgroupstest.New()
	evgID := ids.New(ids.EnvGroup)
	if _, err := evgStore.InsertEnvGroup(context.Background(), store.EnvGroup{
		ID:            evgID,
		TenantID:      "tea-a",
		Name:          "shared-env",
		EnvironmentID: "env-1",
	}); err != nil {
		t.Fatal(err)
	}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:    fakeClient(web, cron, db, kv),
		Namespace: "default",
		Workspace: fixedWorkspaceResolver{tenant: "tea-a"},
		Authz:     allowAllChecker{},
		KeyGrants: grants,
		// manage_credentials is an attributed key's (core.AuthorizeExportClass).
		KeyCreators: attributedKeys{},
	}
	srv := NewServer(base, Deps{
		DeployStore:    &conformDeployStore{},
		EnvGroupsStore: evgStore,
		Secrets:        newMemSecretStore(),
		Store:          protectedLifecycleStore{status: core.ProtectedStatusProtected},
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	queryActions := func(t *testing.T, id core.Identity, field, argKey, target string) map[string]core.ActionDecision {
		t.Helper()
		q := fmt.Sprintf(`{%s(%s:%q,ownerId:"tea-a"){action outcome reason precondition}}`, field, argKey, target)
		out := graphqlDo(t, srv, id, q)
		if out["errors"] != nil {
			t.Fatalf("%s errors: %v", field, out["errors"])
		}
		data, _ := out["data"].(map[string]any)
		raw, _ := json.Marshal(data[field])
		var rows []core.ActionDecision
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("unmarshal %s: %v", field, err)
		}
		byAction := make(map[string]core.ActionDecision, len(rows))
		for _, row := range rows {
			byAction[row.Action] = row
		}
		return byAction
	}

	assertOutcomes := func(t *testing.T, label string, got map[string]core.ActionDecision, wantAllowed map[string]bool) {
		t.Helper()
		if len(got) != len(wantAllowed) {
			t.Fatalf("%s: got %d actions %+v, want %d", label, len(got), got, len(wantAllowed))
		}
		for action, allowed := range wantAllowed {
			row, ok := got[action]
			if !ok {
				t.Errorf("%s: missing action %q", label, action)
				continue
			}
			if allowed {
				if row.Outcome != core.DecisionAllowed || row.Reason != "" {
					t.Errorf("%s %s = %+v, want allowed", label, action, row)
				}
			} else if row.Outcome != core.DecisionDenied || row.Reason != core.ReasonInsufficientPermission || row.Precondition != "" {
				t.Errorf("%s %s = %+v, want denied/insufficient_permission with no precondition", label, action, row)
			}
		}
	}

	newScopedKey := func(name string, entries ...string) core.Identity {
		id := keyOf(name)
		grants.set(id.Subject, grantOf(entries...))
		return id
	}

	allKey := keyOf("key-actions-all")
	grants.set(allKey.Subject, core.AllKeyGrant())
	human := core.Identity{Subject: "admin-human", Method: core.MethodSession}

	webID := web.Labels[core.LabelAppID]
	cronID := cron.Labels[core.LabelAppID]

	t.Run("serverActions web service", func(t *testing.T) {
		allWeb := map[string]bool{
			core.ActionRestart: true, core.ActionSuspend: true, core.ActionResume: true,
			core.ActionDelete: true, core.ActionShell: true, core.ActionAddDisk: true,
			core.ActionUpdateDisk: true, core.ActionDeleteDisk: true, core.ActionRestoreDiskSnapshot: true,
			core.ActionToggleMaintenanceMode: true, core.ActionUpdateIPAllowList: true,
		}
		manageOnlyWeb := map[string]bool{
			core.ActionRestart: true, core.ActionSuspend: true, core.ActionResume: true,
			core.ActionDelete: true, core.ActionShell: false, core.ActionAddDisk: true,
			core.ActionUpdateDisk: true, core.ActionDeleteDisk: true, core.ActionRestoreDiskSnapshot: true,
			core.ActionToggleMaintenanceMode: true, core.ActionUpdateIPAllowList: true,
		}
		noneWeb := map[string]bool{
			core.ActionRestart: false, core.ActionSuspend: false, core.ActionResume: false,
			core.ActionDelete: false, core.ActionShell: false, core.ActionAddDisk: false,
			core.ActionUpdateDisk: false, core.ActionDeleteDisk: false, core.ActionRestoreDiskSnapshot: false,
			core.ActionToggleMaintenanceMode: false, core.ActionUpdateIPAllowList: false,
		}
		assertOutcomes(t, "services:read", queryActions(t, newScopedKey("k-svc-ro", "services:read"), "serverActions", "id", webID), noneWeb)
		assertOutcomes(t, "services:read_write", queryActions(t, newScopedKey("k-svc-rw", "services:read_write"), "serverActions", "id", webID), manageOnlyWeb)
		assertOutcomes(t, "services:read_write+env:read", queryActions(t, newScopedKey("k-svc-rw-env", "services:read_write", "services_env:read"), "serverActions", "id", webID), allWeb)
		assertOutcomes(t, "All key", queryActions(t, allKey, "serverActions", "id", webID), allWeb)
		assertOutcomes(t, "human", queryActions(t, human, "serverActions", "id", webID), allWeb)
	})

	t.Run("serverActions cron job", func(t *testing.T) {
		allCron := map[string]bool{
			core.ActionSuspend: true, core.ActionResume: true, core.ActionDelete: true,
			core.ActionCronRunNow: true, core.ActionCronCancelRun: true, core.ActionShell: true,
		}
		manageOnlyCron := map[string]bool{
			core.ActionSuspend: true, core.ActionResume: true, core.ActionDelete: true,
			core.ActionCronRunNow: true, core.ActionCronCancelRun: true, core.ActionShell: false,
		}
		noneCron := map[string]bool{
			core.ActionSuspend: false, core.ActionResume: false, core.ActionDelete: false,
			core.ActionCronRunNow: false, core.ActionCronCancelRun: false, core.ActionShell: false,
		}
		assertOutcomes(t, "services:read", queryActions(t, newScopedKey("k-cron-ro", "services:read"), "serverActions", "id", cronID), noneCron)
		assertOutcomes(t, "services:read_write", queryActions(t, newScopedKey("k-cron-rw", "services:read_write"), "serverActions", "id", cronID), manageOnlyCron)
		assertOutcomes(t, "services:read_write+env:read", queryActions(t, newScopedKey("k-cron-rw-env", "services:read_write", "services_env:read"), "serverActions", "id", cronID), allCron)
	})

	t.Run("deployActions", func(t *testing.T) {
		allDeploys := map[string]bool{
			core.ActionDeploy: true, core.ActionCancelDeploy: true, core.ActionRollback: true,
		}
		noneDeploys := map[string]bool{
			core.ActionDeploy: false, core.ActionCancelDeploy: false, core.ActionRollback: false,
		}
		roKey := newScopedKey("k-ro2-dep", "deploys:read", "postgres:read", "key_value:read", "env_groups:read")
		assertOutcomes(t, "deploys:read", queryActions(t, roKey, "deployActions", "serviceId", webID), noneDeploys)
		assertOutcomes(t, "deploys:read+deploys_run:run", queryActions(t, newScopedKey("k-dep-run", "deploys:read", "deploys_run:run"), "deployActions", "serviceId", webID), allDeploys)
		assertOutcomes(t, "All key", queryActions(t, allKey, "deployActions", "serviceId", webID), allDeploys)
		assertOutcomes(t, "human", queryActions(t, human, "deployActions", "serviceId", webID), allDeploys)
	})

	t.Run("databaseActions", func(t *testing.T) {
		allDB := map[string]bool{
			core.ActionRestart: true, core.ActionSuspend: true, core.ActionResume: true,
			core.ActionViewConnectionInfo: true, core.ActionManageCredentials: true, core.ActionUpdateIPAllowList: true, core.ActionDelete: true,
		}
		manageAndReadCredsDB := map[string]bool{
			core.ActionRestart: true, core.ActionSuspend: true, core.ActionResume: true,
			core.ActionViewConnectionInfo: true, core.ActionManageCredentials: false, core.ActionUpdateIPAllowList: true, core.ActionDelete: true,
		}
		noneDB := map[string]bool{
			core.ActionRestart: false, core.ActionSuspend: false, core.ActionResume: false,
			core.ActionViewConnectionInfo: false, core.ActionManageCredentials: false, core.ActionUpdateIPAllowList: false, core.ActionDelete: false,
		}
		manageOnlyDB := map[string]bool{
			core.ActionRestart: true, core.ActionSuspend: true, core.ActionResume: true,
			core.ActionViewConnectionInfo: false, core.ActionManageCredentials: false, core.ActionUpdateIPAllowList: true, core.ActionDelete: true,
		}
		credsOnlyDB := map[string]bool{
			core.ActionRestart: false, core.ActionSuspend: false, core.ActionResume: false,
			core.ActionViewConnectionInfo: true, core.ActionManageCredentials: false, core.ActionUpdateIPAllowList: false, core.ActionDelete: false,
		}
		credsManageOnlyDB := map[string]bool{
			core.ActionRestart: false, core.ActionSuspend: false, core.ActionResume: false,
			core.ActionViewConnectionInfo: false, core.ActionManageCredentials: true, core.ActionUpdateIPAllowList: false, core.ActionDelete: false,
		}
		roKey := newScopedKey("k-ro2-pg", "deploys:read", "postgres:read", "key_value:read", "env_groups:read")
		assertOutcomes(t, "postgres:read", queryActions(t, roKey, "databaseActions", "id", db.Name), noneDB)
		assertOutcomes(t, "postgres:read_write", queryActions(t, newScopedKey("k-pg-rw", "postgres:read_write"), "databaseActions", "id", db.Name), manageOnlyDB)
		assertOutcomes(t, "postgres:read+creds:read", queryActions(t, newScopedKey("k-pg-creds", "postgres:read", "postgres_credentials:read"), "databaseActions", "id", db.Name), credsOnlyDB)
		assertOutcomes(t, "postgres:read+creds:write", queryActions(t, newScopedKey("k-pg-creds-w", "postgres:read", "postgres_credentials:write"), "databaseActions", "id", db.Name), credsManageOnlyDB)
		assertOutcomes(t, "postgres:read_write+creds:read", queryActions(t, newScopedKey("k-pg-all-ro-creds", "postgres:read_write", "postgres_credentials:read"), "databaseActions", "id", db.Name), manageAndReadCredsDB)
		assertOutcomes(t, "postgres:read_write+creds:read_write", queryActions(t, newScopedKey("k-pg-all", "postgres:read_write", "postgres_credentials:read_write"), "databaseActions", "id", db.Name), allDB)
		assertOutcomes(t, "All key", queryActions(t, allKey, "databaseActions", "id", db.Name), allDB)
		assertOutcomes(t, "human", queryActions(t, human, "databaseActions", "id", db.Name), allDB)
	})

	t.Run("keyValueActions", func(t *testing.T) {
		allKV := map[string]bool{
			core.ActionSuspend: true, core.ActionResume: true,
			core.ActionViewConnectionInfo: true, core.ActionUpdateIPAllowList: true, core.ActionEnableInternalAuth: true, core.ActionDelete: true,
		}
		noneKV := map[string]bool{
			core.ActionSuspend: false, core.ActionResume: false,
			core.ActionViewConnectionInfo: false, core.ActionUpdateIPAllowList: false, core.ActionEnableInternalAuth: false, core.ActionDelete: false,
		}
		manageOnlyKV := map[string]bool{
			core.ActionSuspend: true, core.ActionResume: true,
			core.ActionViewConnectionInfo: false, core.ActionUpdateIPAllowList: true, core.ActionEnableInternalAuth: true, core.ActionDelete: true,
		}
		connOnlyKV := map[string]bool{
			core.ActionSuspend: false, core.ActionResume: false,
			core.ActionViewConnectionInfo: true, core.ActionUpdateIPAllowList: false, core.ActionEnableInternalAuth: false, core.ActionDelete: false,
		}
		roKey := newScopedKey("k-ro2-kv", "deploys:read", "postgres:read", "key_value:read", "env_groups:read")
		assertOutcomes(t, "key_value:read", queryActions(t, roKey, "keyValueActions", "id", kv.Name), noneKV)
		assertOutcomes(t, "key_value:read_write", queryActions(t, newScopedKey("k-kv-rw", "key_value:read_write"), "keyValueActions", "id", kv.Name), manageOnlyKV)
		assertOutcomes(t, "key_value:read+conn:read", queryActions(t, newScopedKey("k-kv-conn", "key_value:read", "key_value_connection:read"), "keyValueActions", "id", kv.Name), connOnlyKV)
		assertOutcomes(t, "key_value:read_write+conn:read", queryActions(t, newScopedKey("k-kv-all", "key_value:read_write", "key_value_connection:read"), "keyValueActions", "id", kv.Name), allKV)
		assertOutcomes(t, "All key", queryActions(t, allKey, "keyValueActions", "id", kv.Name), allKV)
		assertOutcomes(t, "human", queryActions(t, human, "keyValueActions", "id", kv.Name), allKV)
	})

	t.Run("envGroupActions", func(t *testing.T) {
		allEVG := map[string]bool{
			core.ActionViewEnvVars: true, core.ActionUpdateEnvVars: true, core.ActionUpdateEnvVarsDeploy: true, core.ActionDelete: true,
		}
		noneEVG := map[string]bool{
			core.ActionViewEnvVars: false, core.ActionUpdateEnvVars: false, core.ActionUpdateEnvVarsDeploy: false, core.ActionDelete: false,
		}
		roKey := newScopedKey("k-ro2-evg", "deploys:read", "postgres:read", "key_value:read", "env_groups:read")
		assertOutcomes(t, "env_groups:read", queryActions(t, roKey, "envGroupActions", "id", evgID), noneEVG)
		assertOutcomes(t, "env_groups:read_write", queryActions(t, newScopedKey("k-evg-rw", "env_groups:read_write"), "envGroupActions", "id", evgID), map[string]bool{
			core.ActionViewEnvVars: false, core.ActionUpdateEnvVars: false, core.ActionUpdateEnvVarsDeploy: false, core.ActionDelete: true,
		})
		assertOutcomes(t, "env_groups:read+values:read", queryActions(t, newScopedKey("k-evg-vr", "env_groups:read", "env_group_values:read"), "envGroupActions", "id", evgID), map[string]bool{
			core.ActionViewEnvVars: true, core.ActionUpdateEnvVars: false, core.ActionUpdateEnvVarsDeploy: false, core.ActionDelete: false,
		})
		assertOutcomes(t, "env_groups:read+values:write", queryActions(t, newScopedKey("k-evg-vw", "env_groups:read", "env_group_values:write"), "envGroupActions", "id", evgID), map[string]bool{
			core.ActionViewEnvVars: false, core.ActionUpdateEnvVars: true, core.ActionUpdateEnvVarsDeploy: true, core.ActionDelete: false,
		})
		assertOutcomes(t, "env_groups:read_write+values:read_write", queryActions(t, newScopedKey("k-evg-all", "env_groups:read_write", "env_group_values:read_write"), "envGroupActions", "id", evgID), allEVG)
		assertOutcomes(t, "All key", queryActions(t, allKey, "envGroupActions", "id", evgID), allEVG)
		assertOutcomes(t, "human", queryActions(t, human, "envGroupActions", "id", evgID), allEVG)
	})
}
