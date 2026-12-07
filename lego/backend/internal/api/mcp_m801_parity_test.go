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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type staticKeyGrants map[string]core.KeyGrant

func (m staticKeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	if g, ok := m[clientID]; ok {
		return g, nil
	}
	return core.KeyGrant{}, nil
}

// TestMCPUpdateEnvironmentVariablesQueuedDeployWiring pins w9/m801 (w31/032):
// through NewServer's real deploysSvc.Rebuild -> secretsSvc.RebuildService
// wiring, a rebuild that queues behind an in-flight deploy returns Render's
// queued-deploy sentence on MCP update_environment_variables while REST/GraphQL
// PatchEnvironment still receives DeployID (d.ID); an unqueued rebuild returns
// Render's triggered-deploy sentence with deploy JSON.
func TestMCPUpdateEnvironmentVariablesQueuedDeployWiring(t *testing.T) {
	web := sampleApp("web")
	web.Spec.Repo, web.Spec.Image = "https://github.com/acme/web", ""
	web.Labels = map[string]string{
		core.LabelTenant:      "tea-a",
		core.LabelAppID:       "srv-web",
		core.LabelServiceName: "web",
	}
	deployStore := &conformMCPDeployStore{
		conformMutableDeployStore: newConformMutableDeployStore(),
	}
	kv := newMemSecretStore()
	base := &core.Base{
		Client:    fakeClient(web),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
	}
	srv := NewServer(base, Deps{
		DeployStore: deployStore,
		Secrets:     kv,
	})
	caller := core.Identity{Subject: "user-1", Method: "session"}

	const wantQueued = "Environment variables updated. A deploy was requested to pick up the changes; " +
		"the request was accepted but the deploy has not been created yet. " +
		"Use list_deploys to check on the service's deploys."

	// 1. Queued rebuild on MCP update_environment_variables returns Render's queued sentence.
	deployStore.queueNext = true
	res := mcpCall(t, srv, caller, "update_environment_variables", map[string]any{
		"serviceId": "srv-web",
		"envVars":   []map[string]any{{"key": "Q1", "value": "1"}},
	})
	if res.IsError {
		t.Fatalf("queued update_environment_variables error: %s", mcpText(res))
	}
	if got := mcpText(res); got != wantQueued {
		t.Fatalf("queued update_environment_variables = %q, want %q", got, wantQueued)
	}

	// 2. Queued rebuild on PatchEnvironment (REST/GraphQL/dashboard) still receives DeployID (d.ID).
	deployStore.queueNext = true
	ctx := core.WithWorkspace(core.WithIdentity(context.Background(), caller), "tea-a")
	patchRes, err := srv.Secrets.PatchEnvironment(ctx, "srv-web", secrets.EnvironmentPatch{
		EnvVars:  []core.EnvVarPatch{{Key: "Q2", Value: "2", ValueSet: true}},
		SaveMode: secrets.SaveModeRebuild,
	})
	if err != nil {
		t.Fatalf("queued PatchEnvironment: %v", err)
	}
	if !patchRes.RolledOut || patchRes.DeployID == "" || patchRes.Deploy != nil {
		t.Fatalf("queued PatchEnvironment = %+v, want RolledOut=true non-empty DeployID and nil Deploy JSON", patchRes)
	}

	// 3. Unqueued rebuild on MCP update_environment_variables returns triggered-deploy text + JSON.
	res = mcpCall(t, srv, caller, "update_environment_variables", map[string]any{
		"serviceId": "srv-web",
		"envVars":   []map[string]any{{"key": "Q3", "value": "3"}},
	})
	if res.IsError {
		t.Fatalf("unqueued update_environment_variables error: %s", mcpText(res))
	}
	const wantPrefix = "Environment variables updated. A new deploy has been triggered to pick up the changes.\n\nResponse from deploying service: "
	got := mcpText(res)
	if !strings.HasPrefix(got, wantPrefix) {
		t.Fatalf("unqueued update_environment_variables = %q, want prefix %q", got, wantPrefix)
	}
	var deployPayload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(got, wantPrefix)), &deployPayload); err != nil || deployPayload["id"] == "" {
		t.Fatalf("unqueued deploy JSON = %q (%v), want valid deploy JSON with id", strings.TrimPrefix(got, wantPrefix), err)
	}
}

// TestMCPListEnvironmentVariablesServicesEnvKeyRefusesBuildSource pins w9/m801
// (w31/499): a services_env: read-only API key cannot read a build source's
// env var names through list_environment_variables.
func TestMCPListEnvironmentVariablesServicesEnvKeyRefusesBuildSource(t *testing.T) {
	bdsID := ids.New(ids.BuildSource)
	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      bdsID,
			Namespace: "default",
			UID:       types.UID("uid-" + bdsID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       bdsID,
				core.LabelServiceName: bdsID,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeBuildSource,
			Repo: "https://github.com/acme/mono",
		},
	}
	kv := newMemSecretStore()
	if err := kv.Put(core.WithWorkspace(context.Background(), "tea-a"), "services/"+bdsID+"/env", map[string]string{"BDS_SECRET_NAME": "secret-val"}); err != nil {
		t.Fatal(err)
	}
	base := &core.Base{
		Client:    fakeClient(carrier),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: staticKeyGrants{
			"key-svc-env-read": core.KeyGrantFromEntries([]string{"services_env:read"}),
		},
	}
	srv := NewServer(base, Deps{Secrets: kv})
	id := core.Identity{Subject: "key-svc-env-read", Method: core.MethodOAuth2, ClientID: "key-svc-env-read"}

	res := mcpCall(t, srv, id, "list_environment_variables", map[string]any{"serviceId": bdsID})
	text := mcpText(res)
	if !res.IsError || strings.Contains(text, "BDS_SECRET_NAME") || !strings.Contains(text, "list_env_vars") {
		t.Fatalf("list_environment_variables(%s) with services_env:read key = isError=%v %q, want refusal without leaking keys", bdsID, res.IsError, text)
	}
}

// TestMCPUpdateEnvironmentVariablesServicesEnvKeyNoBuildSourceOracle pins
// w36/m835 t001 (w34-routine/540): a services_env:write-only key receives the
// exact same 400 refusal for existing, nonexistent, and whitespace-padded bds-
// IDs (zero existence oracle, no BuildSourceScope lookup).
func TestMCPUpdateEnvironmentVariablesServicesEnvKeyNoBuildSourceOracle(t *testing.T) {
	existingBDS := ids.New(ids.BuildSource)
	nonexistentBDS := ids.New(ids.BuildSource)
	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      existingBDS,
			Namespace: "default",
			UID:       types.UID("uid-" + existingBDS),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       existingBDS,
				core.LabelServiceName: existingBDS,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeBuildSource,
			Repo: "https://github.com/acme/mono",
		},
	}
	kv := newMemSecretStore()
	base := &core.Base{
		Client:    fakeClient(carrier),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: staticKeyGrants{
			"key-svc-env-write": core.KeyGrantFromEntries([]string{"services_env:write"}),
		},
	}
	srv := NewServer(base, Deps{Secrets: kv})
	id := core.Identity{Subject: "key-svc-env-write", Method: core.MethodOAuth2, ClientID: "key-svc-env-write"}

	var want string
	for _, target := range []string{existingBDS, nonexistentBDS, " " + existingBDS + " ", "bds-short"} {
		res := mcpCall(t, srv, id, "update_environment_variables", map[string]any{
			"serviceId": target,
			"envVars":   []map[string]any{{"key": "QA_PROBE", "value": "1"}},
			"deploy":    false,
		})
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, "patch_service_environment") {
			t.Fatalf("update_environment_variables(%q) = isError=%v %q, want 400 pointing to patch_service_environment", target, res.IsError, text)
		}
		if want == "" {
			want = text
		} else if text != want {
			t.Fatalf("existence oracle on %q: got %q, want identical %q", target, text, want)
		}
	}
}

// TestMCPBlueprintByIDReadOnlyKeyDeniedBeforeBadPrefix pins w9/m801 (w31/516):
// a blueprints: read-only API key calling plan_blueprint, approve_blueprint, or
// update_blueprint with a bad exe- ID still fails api_key_permission_denied in
// mcpBindCallWorkspace ahead of the exs- prefix refusal.
func TestMCPBlueprintByIDReadOnlyKeyDeniedBeforeBadPrefix(t *testing.T) {
	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: staticKeyGrants{
			"key-bp-read": core.KeyGrantFromEntries([]string{"blueprints:read"}),
		},
	}
	srv := NewServer(base, Deps{})
	id := core.Identity{Subject: "key-bp-read", Method: core.MethodOAuth2, ClientID: "key-bp-read"}

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"plan_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000"}},
		{"approve_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000"}},
		{"update_blueprint", map[string]any{"blueprintId": "exe-00000000000000000000", "name": "x"}},
	} {
		res := mcpCall(t, srv, id, tc.tool, tc.args)
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, "api_key_permission_denied") {
			t.Errorf("%s(exe-) with blueprints:read key = isError=%v %q, want api_key_permission_denied", tc.tool, res.IsError, text)
		}
	}
}

// TestRedactArgumentValueAdditionalProperties pins w9/m801 (w31/510): unknown
// property names in SDK argument-validation errors are stripped so caller keys
// are never echoed verbatim on non-Render tools, while non-validation text is
// returned unchanged.
func TestRedactArgumentValueAdditionalProperties(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "root single property",
			in:   `validating "arguments": validating root: unexpected additional properties ["MY_SECRET_KEY"]`,
			want: `validating "arguments": validating root: unexpected additional properties`,
		},
		{
			name: "nested multiple properties",
			in:   `validating "arguments": validating root: validating /properties/envVars/items: unexpected additional properties ["secret_a", "secret_b"]`,
			want: `validating "arguments": validating root: validating /properties/envVars/items: unexpected additional properties`,
		},
		{
			name: "non-arguments text untouched",
			in:   `handler error: unexpected additional properties ["kept"]`,
			want: `handler error: unexpected additional properties ["kept"]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactArgumentValue(tc.in); got != tc.want {
				t.Errorf("redactArgumentValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
