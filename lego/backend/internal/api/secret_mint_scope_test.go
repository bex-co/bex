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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/cliauth"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakekeys"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// secretMintFixture is an API that holds one of each credential the verbs of
// TestSecretMintsAskForTheSensitiveScope replace or widen.
type secretMintFixture struct {
	srv   *Server
	apps  client.Client
	keys  *fakeKeyStore
	binds *memKeyBinder
	ssh   *surfaceSSHKeyStore
	s3    *fakekeys.Repo
	boxes *conformSandboxCredStore
	keyID string
}

// movedCredential is the sandbox credential the fixture stores, in
// mintSandboxGroup.
const movedCredential = "openai"

var mintSandboxGroup = ids.New(ids.SandboxGroup)

// movingKey is an API key an Admin made to manage sandbox credentials alone.
const movingKey = "key-moves-credentials"

func newSecretMintFixture(t *testing.T) *secretMintFixture {
	t.Helper()
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-a"}
	f := &secretMintFixture{
		apps: fakeClient(app), keys: newFakeKeyStore(), binds: newMemKeyBinder(), s3: fakekeys.NewRepo(),
		ssh: &surfaceSSHKeyStore{keys: map[string]store.SSHKey{}}, boxes: newConformSandboxCredStore("tea-a", mintSandboxGroup),
	}
	f.srv = withSchema(t, NewServer(&core.Base{
		Client: f.apps, Namespace: "default", Workspace: coretest.Workspaces{"tea-a"},
		PlatformClients: coretest.PlatformClients{bexClientID: true},
		KeyCreators:     coretest.KeyCreators{movingKey: bexClient().Subject},
		KeyGrants:       coretest.KeyGrants{movingKey: grantOf("sandbox_credentials:write")},
	}, Deps{
		APIKeys: f.keys, KeyBinder: f.binds, SSHKeysStore: f.ssh,
		ObjectAccessKeys: objectstorage.NewAccessKeys(f.s3, fakekeys.NewKV()),
		Secrets:          newMemSecretStore(), SandboxClient: sandbox.NewClient("http://127.0.0.1:1"),
		SandboxGroups: f.boxes, SandboxCredentials: f.boxes,
	}))
	key, err := f.keys.Create(t.Context(), "narrow", bexClient().Subject, core.SignInOther)
	if err != nil {
		t.Fatal(err)
	}
	f.keyID = key.ID
	if err := f.binds.BindKey(t.Context(), key.ID, "tea-a", ""); err != nil {
		t.Fatal(err)
	}
	session := core.Identity{Subject: bexClient().Subject, Method: core.MethodSession}
	if status, out := restAs(t, f.srv, session, http.MethodPost, "/v1/sandbox-groups/"+mintSandboxGroup+"/credentials",
		fmt.Sprintf(`{"id":%q,"domain":"api.example.com","value":"stored","injection":{"type":"header","name":"Authorization"}}`, movedCredential)); status != http.StatusCreated {
		t.Fatalf("storing a sandbox credential = %d %v", status, out)
	}
	return f
}

// credentials describes every credential the fixture holds, so a call that
// made, replaced or widened one changes it.
func (f *secretMintFixture) credentials(t *testing.T) string {
	t.Helper()
	var app appv1alpha1.App
	if err := f.apps.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%d API keys, one with %+v; %d SSH keys; %d S3 keys; deploy hook %q; a sandbox credential for %s",
		len(f.keys.keys), f.binds.grants[f.keyID], len(f.ssh.keys), len(f.s3.Keys), app.Annotations[deploys.DeployHookTokenAnnotation],
		f.boxes.byCred[movedCredential].cred.Config.Domain)
}

// Each verb that hands out a credential which reads what bex.sensitive guards,
// and a sandbox credential's move to another domain without its value, asks an
// OAuth token for that scope, with one refusal on every surface, and a
// refused call leaves every credential as it was (ADR012 §7). The CLI's token
// holds the scope, and a dashboard session carries none to check. Nor does an
// API key, which may only make the move: Render's keys manage sandbox
// credentials, and no key creates a key.
func TestSecretMintsAskForTheSensitiveScope(t *testing.T) {
	cliGrant, err := core.NormalizeOAuthGrant(cliauth.DeviceGrantScope, nil, bexClientID, "")
	if err != nil {
		t.Fatal(err)
	}
	withScopes := func(scopes string) core.Identity {
		id := bexClient()
		id.CanonicalScopes = scopes
		return id
	}
	for _, caller := range []struct {
		name      string
		id        core.Identity
		refused   bool
		movesOnly bool
	}{
		{"a platform token without bex.sensitive", withScopes(core.ScopeRead + " " + core.ScopeWrite), true, false},
		{"the CLI's token", withScopes(cliGrant.Scopes), false, false},
		{"a dashboard session", core.Identity{Subject: bexClient().Subject, Method: core.MethodSession}, false, false},
		{"an API key that manages sandbox credentials", keyOf(movingKey), false, true},
	} {
		t.Run(caller.name, func(t *testing.T) {
			f := newSecretMintFixture(t)
			type call struct{ op, path, body string }
			mints := []call{
				{"REST POST /v1/api-keys", "/v1/api-keys", `{"name":"ci"}`},
				{"GQL Mutation.createApiKey", "", `mutation { createApiKey(name: "ci") { id } }`},
				{"MCP create_api_key", "", `{"name":"ci"}`},
				{"REST PATCH /v1/api-keys/{id}", "/v1/api-keys/" + f.keyID, `{"permissions":{"all":true}}`},
				{"GQL Mutation.updateApiKeyPermissions", "", fmt.Sprintf(`mutation { updateApiKeyPermissions(id: %q, permissions: {all: true}) { id } }`, f.keyID)},
				{"MCP update_api_key_permissions", "", fmt.Sprintf(`{"keyId":%q,"permissions":{"all":true}}`, f.keyID)},
				{"REST POST /v1/ssh-keys", "/v1/ssh-keys", fmt.Sprintf(`{"name":"laptop","publicKey":%q}`, surfacePublicKey(t))},
				{"GQL Mutation.createSSHKey", "", fmt.Sprintf(`mutation { createSSHKey(name: "laptop", publicKey: %q) { id } }`, surfacePublicKey(t))},
				{"MCP add_ssh_key", "", fmt.Sprintf(`{"name":"laptop","publicKey":%q}`, surfacePublicKey(t))},
				{"REST POST /v1/object-storage/{ownerId}/access-keys", "/v1/object-storage/tea-a/access-keys", `{"name":"ci","permission":"read"}`},
				{"GQL Mutation.createObjectAccessKey", "", `mutation { createObjectAccessKey(ownerId: "tea-a", name: "ci", permission: "read") { id } }`},
				{"REST POST /v1/services/{id}/deploy-hook/regenerate", "/v1/services/web/deploy-hook/regenerate", ""},
				{"GQL Mutation.regenerateDeployHook", "", `mutation { regenerateDeployHook(serviceId: "web") { url } }`},
				{"MCP regenerate_deploy_hook", "", `{"serviceId":"web"}`},
			}
			moves := []call{
				{"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "/v1/sandbox-groups/" + mintSandboxGroup + "/credentials/" + movedCredential, `{"domain":"rest.example.com"}`},
				{"GQL Mutation.updateSandboxGroupCredential", "", fmt.Sprintf(`mutation { updateSandboxGroupCredential(sandboxGroupId: %q, id: %q, input: {domain: "gql.example.com"}) { id } }`, mintSandboxGroup, movedCredential)},
				{"MCP update_sandbox_group_credential", "", fmt.Sprintf(`{"sandboxGroupId":%q,"credentialId":%q,"domain":"mcp.example.com"}`, mintSandboxGroup, movedCredential)},
			}
			if caller.movesOnly {
				mints = nil
			}
			for _, call := range slices.Concat(mints, moves) {
				if err := f.binds.SetKeyGrant(t.Context(), f.keyID, core.KeyGrant{}); err != nil {
					t.Fatal(err)
				}
				before := f.credentials(t)
				answer, refused := f.call(t, caller.id, call.op, call.path, call.body)
				if refused != caller.refused {
					t.Errorf("%s: refused for %s = %t, want %t: %s", call.op, core.ScopeSensitive, refused, caller.refused, answer)
				}
				if after := f.credentials(t); (after == before) != caller.refused {
					t.Errorf("%s: credentials were %s, now %s; want a change only when it is not refused: %s", call.op, before, after, answer)
				}
			}
		})
	}
}

// call sends one operation as id and reports whether its answer is the
// surface's insufficient-scope refusal naming bex.sensitive.
func (f *secretMintFixture) call(t *testing.T, id core.Identity, op, path, body string) (answer string, refused bool) {
	t.Helper()
	namesScope := func(code any, params map[string]any) bool {
		return code == core.InsufficientScopeCode && params["required"] == core.ScopeSensitive
	}
	surface, name, _ := strings.Cut(op, " ")
	switch surface {
	case "REST":
		method, _, _ := strings.Cut(name, " ")
		status, out := restAs(t, f.srv, id, method, path, body)
		params, _ := out["params"].(map[string]any)
		return fmt.Sprint(status, out), status == http.StatusForbidden && namesScope(out["code"], params)
	case "GQL":
		out := graphqlDo(t, f.srv, id, body)
		errs, _ := out["errors"].([]any)
		if len(errs) == 0 {
			return fmt.Sprint(out), false
		}
		ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
		return fmt.Sprint(out), namesScope(ext["code"], ext)
	default:
		var args map[string]any
		if err := json.Unmarshal([]byte(body), &args); err != nil {
			t.Fatal(err)
		}
		res := mcpCall(t, f.srv, id, name, args)
		text := mcpText(res)
		return text, res.IsError && strings.Contains(text, core.InsufficientScopeCode) && strings.Contains(text, core.ScopeSensitive)
	}
}
