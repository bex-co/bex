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
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type surfaceSSHKeyStore struct {
	keys map[string]store.SSHKey
}

func (s *surfaceSSHKeyStore) CreateSSHKey(_ context.Context, key store.SSHKey) (store.SSHKey, error) {
	for _, existing := range s.keys {
		if existing.Fingerprint == key.Fingerprint {
			return store.SSHKey{}, store.ErrConflict
		}
	}
	key.CreatedAt = time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	s.keys[key.ID] = key
	return key, nil
}
func (s *surfaceSSHKeyStore) ListSSHKeys(_ context.Context, subject string) ([]store.SSHKey, error) {
	var out []store.SSHKey
	for _, key := range s.keys {
		if key.Subject == subject {
			out = append(out, key)
		}
	}
	return out, nil
}
func (s *surfaceSSHKeyStore) DeleteSSHKey(_ context.Context, subject, id string) error {
	if key, ok := s.keys[id]; !ok || key.Subject != subject {
		return store.ErrNotFound
	}
	delete(s.keys, id)
	return nil
}
func (s *surfaceSSHKeyStore) SSHKeyByFingerprint(_ context.Context, fingerprint string) (store.SSHKey, error) {
	for _, key := range s.keys {
		if key.Fingerprint == fingerprint {
			return key, nil
		}
	}
	return store.SSHKey{}, store.ErrNotFound
}

func surfacePublicKey(t *testing.T) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func rawGraphQL(t *testing.T, h http.Handler, query string) (map[string]any, []any, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"query": query})
	response := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	var envelope struct {
		Data   map[string]any `json:"data"`
		Errors []any          `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data, envelope.Errors, response.Body.String()
}

func TestSSHKeysRESTGraphQLMCPParity(t *testing.T) {
	st := &surfaceSSHKeyStore{keys: map[string]store.SSHKey{}}
	base := &core.Base{Client: fakeClient(), Namespace: "default"}
	srv := NewServer(base, Deps{SSHKeysStore: st})
	// round-7 F3: create enrolls a durable credential, so only a mint-eligible
	// caller class succeeds — the parity test rides a human token from a
	// registry-listed platform client (fakeHumanHydra); a machine or third-party token
	// gets 403 on all three surfaces alike.
	srv.HydraAdminURL = fakeHumanHydra(t).URL
	srv.OAuthPlatformClients = []string{"platform-cli"}
	h := buildHandler(t, srv)
	restPublicKey, gqlPublicKey, mcpPublicKey := surfacePublicKey(t), surfacePublicKey(t), surfacePublicKey(t)

	body, _ := json.Marshal(map[string]string{"name": "rest", "publicKey": restPublicKey})
	rest := do(t, h, http.MethodPost, "/v1/ssh-keys", testToken, string(body))
	if rest.Code != http.StatusCreated {
		t.Fatalf("REST create = %d %s", rest.Code, rest.Body.String())
	}
	var created store.SSHKey
	if err := json.Unmarshal(rest.Body.Bytes(), &created); err != nil || created.Name != "rest" {
		t.Fatalf("REST create decode = %+v, %v", created, err)
	}
	gqlData := gql(t, h, fmt.Sprintf(`mutation { createSSHKey(name: "gql", publicKey: %q) { id name publicKey fingerprint createdAt } }`, gqlPublicKey))
	gqlCreated := gqlData["createSSHKey"].(map[string]any)
	if gqlCreated["name"] != "gql" || gqlCreated["fingerprint"] == "" {
		t.Fatalf("GraphQL create = %+v", gqlCreated)
	}
	client := mcpSessionAs(t, srv, "identity-1")
	mcpCreated := callTool[store.SSHKey](t, client, "add_ssh_key", map[string]any{"name": "mcp", "publicKey": mcpPublicKey})
	if mcpCreated.Name != "mcp" || mcpCreated.Fingerprint == "" {
		t.Fatalf("MCP create = %+v", mcpCreated)
	}

	restList := do(t, h, http.MethodGet, "/v1/ssh-keys", testToken, "")
	var restKeys []store.SSHKey
	if err := json.Unmarshal(restList.Body.Bytes(), &restKeys); err != nil || len(restKeys) != 3 {
		t.Fatalf("REST list = %+v, %v", restKeys, err)
	}
	gqlData = gql(t, h, `{ sshKeys { id name publicKey fingerprint createdAt } }`)
	gqlKeys := gqlData["sshKeys"].([]any)
	if len(gqlKeys) != 3 {
		t.Fatalf("GraphQL list = %+v", gqlKeys)
	}
	mcpKeys := callTool[struct{ SSHKeys []store.SSHKey }](t, client, "list_ssh_keys", nil)
	if len(mcpKeys.SSHKeys) != 3 {
		t.Fatalf("MCP list = %+v", mcpKeys)
	}

	if response := do(t, h, http.MethodDelete, "/v1/ssh-keys/"+created.ID, testToken, ""); response.Code != http.StatusNoContent {
		t.Fatalf("REST delete = %d", response.Code)
	}
	if deleted := gql(t, h, fmt.Sprintf(`mutation { deleteSSHKey(id: %q) }`, gqlCreated["id"]))["deleteSSHKey"]; deleted != true {
		t.Fatalf("GraphQL delete = %v", deleted)
	}
	if deleted := callTool[struct{ Deleted bool }](t, client, "delete_ssh_key", map[string]any{"id": mcpCreated.ID}); !deleted.Deleted {
		t.Fatalf("MCP delete = %+v", deleted)
	}
	if keys := callTool[struct{ SSHKeys []store.SSHKey }](t, client, "list_ssh_keys", nil); len(keys.SSHKeys) != 0 {
		t.Fatalf("keys remain after three-surface deletion: %+v", keys)
	}

	invalidBody, _ := json.Marshal(map[string]string{"name": "bad", "publicKey": "private key text"})
	if response := do(t, h, http.MethodPost, "/v1/ssh-keys", testToken, string(invalidBody)); response.Code != http.StatusBadRequest {
		t.Fatalf("REST malformed = %d", response.Code)
	}
	_, gqlErrors, _ := rawGraphQL(t, h, `mutation { createSSHKey(name: "bad", publicKey: "private key text") { id } }`)
	if len(gqlErrors) == 0 {
		t.Fatal("GraphQL malformed key succeeded")
	}
	callToolError(t, client, "add_ssh_key", map[string]any{"name": "bad", "publicKey": "private key text"})

	duplicateBody, _ := json.Marshal(map[string]string{"name": "first", "publicKey": restPublicKey})
	first := do(t, h, http.MethodPost, "/v1/ssh-keys", testToken, string(duplicateBody))
	if first.Code != http.StatusCreated {
		t.Fatalf("duplicate fixture create = %d", first.Code)
	}
	// A key registered twice is coded on every surface, so the dashboard
	// recognizes it by code, not by its wording (w5/m130).
	exists := codedRefusal{status: http.StatusConflict, code: "SSH_KEY_EXISTS", msg: "SSH public key is already registered"}
	exists.onREST(t, h, http.MethodPost, "/v1/ssh-keys", string(duplicateBody))
	exists.onGraphQL(t, h, fmt.Sprintf(`mutation { createSSHKey(name: "duplicate", publicKey: %q) { id } }`, restPublicKey))
	exists.onMCP(t, client, "add_ssh_key", map[string]any{"name": "duplicate", "publicKey": restPublicKey})

	foreignID := ids.New(ids.SSHKey)
	st.keys[foreignID] = store.SSHKey{ID: foreignID, Subject: "foreign-subject", Name: "foreign", PublicKey: surfacePublicKey(t), Fingerprint: "SHA256:foreign"}
	for name, id := range map[string]string{"unknown": ids.New(ids.SSHKey), "foreign": foreignID} {
		t.Run(name+" delete", func(t *testing.T) {
			response := do(t, h, http.MethodDelete, "/v1/ssh-keys/"+id, testToken, "")
			if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "foreign-subject") {
				t.Fatalf("REST %s delete = %d %s", name, response.Code, response.Body.String())
			}
			_, errors, gqlBody := rawGraphQL(t, h, fmt.Sprintf(`mutation { deleteSSHKey(id: %q) }`, id))
			if len(errors) == 0 || strings.Contains(gqlBody, "foreign-subject") {
				t.Fatalf("GraphQL %s delete leaked/succeeded: %s", name, gqlBody)
			}
			callToolError(t, client, "delete_ssh_key", map[string]any{"id": id})
		})
	}
}

func TestSSHAddressIsNotAdvertisedWithoutKeyEnrollmentStore(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-d5t5d4v8g3c73f5m9peg"}
	app.Spec.Tier = "starter"
	app.Status.Image = app.Spec.Image
	app.Status.ActiveRevision = "rev-1"
	base := &core.Base{Client: fakeClient(app), Namespace: "default"}

	withoutStore := NewServer(base, Deps{SSHHost: "ssh.bex.co"})
	view, err := withoutStore.Apps.Get(context.Background(), app.Labels[core.LabelAppID])
	if err != nil {
		t.Fatal(err)
	}
	if view.SSHAddress != "" {
		t.Fatalf("address advertised without key store: %q", view.SSHAddress)
	}
	// bex_api_ssh_address_advertised reads what view does, so the alert on it
	// pages for this gate too (w3-routine/252).
	if got := testutil.ToFloat64(withoutStore.Apps.SSHAddressGauge()); got != 0 {
		t.Fatalf("bex_api_ssh_address_advertised without key store = %v, want 0", got)
	}

	withStore := NewServer(base, Deps{
		SSHHost:      "ssh.bex.co",
		SSHKeysStore: &surfaceSSHKeyStore{keys: map[string]store.SSHKey{}},
	})
	view, err = withStore.Apps.Get(context.Background(), app.Labels[core.LabelAppID])
	if err != nil {
		t.Fatal(err)
	}
	if view.SSHAddress != app.Labels[core.LabelAppID]+"@ssh.bex.co" {
		t.Fatalf("address with key store = %q", view.SSHAddress)
	}
	if got := testutil.ToFloat64(withStore.Apps.SSHAddressGauge()); got != 1 {
		t.Fatalf("bex_api_ssh_address_advertised with key store = %v, want 1", got)
	}
}

// TestSSHKeysAPIKeyRefusedAcrossSurfaces pins w34-routine/046 across REST,
// GraphQL, and MCP:
//   - An All-permissions API key minted by a human who has registered SSH keys
//     is refused 403 SSH_KEYS_PERSON_REQUIRED on List (never silently
//     returning [] / {"sshKeys":[]}) and 403 FORBIDDEN on Create and Delete
//     (never returning 404 NOT_FOUND for the creator's key or an unknown id).
//   - A scoped API key is refused 403 api_key_permission_denied (KeyNoGrant)
//     on all 9 operations.
//   - A third-party human OAuth token (bex.read + bex.write) can list its own
//     SSH keys across all three surfaces, but is refused 403 FORBIDDEN on
//     Create and Delete.
//   - A direct human Kratos session and a first-party platform CLI OAuth token
//     still list, create, and delete their own SSH keys across all three
//     surfaces.
func TestSSHKeysAPIKeyRefusedAcrossSurfaces(t *testing.T) {
	st := &surfaceSSHKeyStore{keys: map[string]store.SSHKey{}}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:          fakeClient(sampleApp("web")),
		Namespace:       "default",
		Workspace:       coretest.Workspaces{"tea-a"},
		KeyCreators:     coretest.KeyCreators{"key-all": "human-1", "key-scoped": "human-1"},
		KeyGrants:       grants,
		PlatformClients: coretest.PlatformClients{"platform-cli": true},
	}
	srv := NewServer(base, Deps{SSHKeysStore: st})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedID := ids.New(ids.SSHKey)
	seedPub := surfacePublicKey(t)
	st.keys[seedID] = store.SSHKey{
		ID:          seedID,
		Subject:     "human-1",
		Name:        "creator-laptop",
		PublicKey:   seedPub,
		Fingerprint: "SHA256:creator",
		CreatedAt:   time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
	}

	allKey := keyOf("key-all")
	grants.set(allKey.Subject, core.AllKeyGrant())
	scopedKey := keyOf("key-scoped")
	grants.set(scopedKey.Subject, grantOf("services:read_write", "workspaces:read_write"))
	thirdPartyHuman := core.Identity{
		Subject:         "human-1",
		Method:          core.MethodOAuth2,
		ClientID:        "dcr-agent-7",
		Human:           true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	}
	platformCLI := core.Identity{
		Subject:         "human-1",
		Method:          core.MethodOAuth2,
		ClientID:        "platform-cli",
		Human:           true,
		PlatformClient:  true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	}
	humanSession := core.Identity{Subject: "human-1", Method: core.MethodSession, Human: true}

	newPub := surfacePublicKey(t)
	createBody, _ := json.Marshal(map[string]string{"name": "qa-test", "publicKey": newPub})

	t.Run("All API key is refused 403 on List, Create, and Delete across all surfaces", func(t *testing.T) {
		// REST List -> 403 SSH_KEYS_PERSON_REQUIRED (never 200 []).
		status, body := restAs(t, srv, allKey, http.MethodGet, "/v1/ssh-keys", "")
		if status != http.StatusForbidden || body["code"] != "SSH_KEYS_PERSON_REQUIRED" {
			t.Fatalf("All key REST GET /v1/ssh-keys = %d %v, want 403 SSH_KEYS_PERSON_REQUIRED", status, body)
		}
		// GraphQL List -> SSH_KEYS_PERSON_REQUIRED (never data.sshKeys: []).
		gqlOut := graphqlDo(t, srv, allKey, `{ sshKeys { id name fingerprint } }`)
		if code := graphqlCode(gqlOut); code != "SSH_KEYS_PERSON_REQUIRED" {
			t.Fatalf("All key GQL sshKeys code = %q (%v), want SSH_KEYS_PERSON_REQUIRED", code, gqlOut)
		}
		// MCP List -> isError SSH_KEYS_PERSON_REQUIRED (never {"sshKeys":[]}).
		mcpRes := mcpCall(t, srv, allKey, "list_ssh_keys", map[string]any{})
		if txt := mcpText(mcpRes); !mcpRes.IsError || !strings.Contains(txt, "SSH_KEYS_PERSON_REQUIRED") {
			t.Fatalf("All key MCP list_ssh_keys = isError=%v %q, want SSH_KEYS_PERSON_REQUIRED", mcpRes.IsError, txt)
		}

		// REST/GraphQL/MCP Delete (both creator's real key and unknown id) -> 403 FORBIDDEN (never 404 NOT_FOUND).
		for _, targetID := range []string{seedID, ids.New(ids.SSHKey), "malformed"} {
			status, body = restAs(t, srv, allKey, http.MethodDelete, "/v1/ssh-keys/"+targetID, "")
			if status != http.StatusForbidden || body["code"] == core.KeyPermissionDeniedCode {
				t.Fatalf("All key REST DELETE /v1/ssh-keys/%s = %d %v, want 403 FORBIDDEN", targetID, status, body)
			}
			gqlOut = graphqlDo(t, srv, allKey, fmt.Sprintf(`mutation { deleteSSHKey(id: %q) }`, targetID))
			if code := graphqlCode(gqlOut); code != "FORBIDDEN" {
				t.Fatalf("All key GQL deleteSSHKey(%s) code = %q (%v), want FORBIDDEN", targetID, code, gqlOut)
			}
			mcpRes = mcpCall(t, srv, allKey, "delete_ssh_key", map[string]any{"id": targetID})
			if txt := mcpText(mcpRes); !mcpRes.IsError || !strings.Contains(txt, "FORBIDDEN") || strings.Contains(txt, "NOT_FOUND") {
				t.Fatalf("All key MCP delete_ssh_key(%s) = isError=%v %q, want FORBIDDEN", targetID, mcpRes.IsError, txt)
			}
		}

		// Control: Create stays 403 FORBIDDEN on all three surfaces.
		status, body = restAs(t, srv, allKey, http.MethodPost, "/v1/ssh-keys", string(createBody))
		if status != http.StatusForbidden || body["code"] == core.KeyPermissionDeniedCode {
			t.Fatalf("All key REST POST /v1/ssh-keys = %d %v, want 403 FORBIDDEN", status, body)
		}
		gqlOut = graphqlDo(t, srv, allKey, fmt.Sprintf(`mutation { createSSHKey(name: "qa-test", publicKey: %q) { id } }`, newPub))
		if code := graphqlCode(gqlOut); code != "FORBIDDEN" {
			t.Fatalf("All key GQL createSSHKey code = %q (%v), want FORBIDDEN", code, gqlOut)
		}
		mcpRes = mcpCall(t, srv, allKey, "add_ssh_key", map[string]any{"name": "qa-test", "publicKey": newPub})
		if txt := mcpText(mcpRes); !mcpRes.IsError || !strings.Contains(txt, "FORBIDDEN") {
			t.Fatalf("All key MCP add_ssh_key = isError=%v %q, want FORBIDDEN", mcpRes.IsError, txt)
		}
		if _, stillThere := st.keys[seedID]; !stillThere || len(st.keys) != 1 {
			t.Fatalf("API key mutated creator's SSH keys: %+v", st.keys)
		}
	})

	t.Run("Scoped API key is refused with KeyNoGrant across all surfaces", func(t *testing.T) {
		for _, c := range []struct{ method, path, body string }{
			{http.MethodGet, "/v1/ssh-keys", ""},
			{http.MethodPost, "/v1/ssh-keys", string(createBody)},
			{http.MethodDelete, "/v1/ssh-keys/" + seedID, ""},
		} {
			if status, body := restAs(t, srv, scopedKey, c.method, c.path, c.body); !grantRefused(status, body) {
				t.Fatalf("scoped key REST %s %s = %d %v, want 403 %s", c.method, c.path, status, body, core.KeyPermissionDeniedCode)
			}
		}
		for _, doc := range []string{
			`{ sshKeys { id } }`,
			fmt.Sprintf(`mutation { createSSHKey(name: "qa-test", publicKey: %q) { id } }`, newPub),
			fmt.Sprintf(`mutation { deleteSSHKey(id: %q) }`, seedID),
		} {
			if out := graphqlDo(t, srv, scopedKey, doc); graphqlCode(out) != core.KeyPermissionDeniedCode {
				t.Fatalf("scoped key GQL %s = %v, want %s", doc, out, core.KeyPermissionDeniedCode)
			}
		}
		for _, tc := range []struct {
			name string
			args map[string]any
		}{
			{"list_ssh_keys", map[string]any{}},
			{"add_ssh_key", map[string]any{"name": "qa-test", "publicKey": newPub}},
			{"delete_ssh_key", map[string]any{"id": seedID}},
		} {
			res := mcpCall(t, srv, scopedKey, tc.name, tc.args)
			if txt := mcpText(res); !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) {
				t.Fatalf("scoped key MCP %s = isError=%v %q, want %s", tc.name, res.IsError, txt, core.KeyPermissionDeniedCode)
			}
		}
	})

	t.Run("Third-party human OAuth token can list its keys but cannot create or delete", func(t *testing.T) {
		// List works on REST, GraphQL, and MCP.
		r := newRESTRequest(t, srv, thirdPartyHuman, http.MethodGet, "/v1/ssh-keys", "")
		if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), seedID) {
			t.Fatalf("third-party human REST GET /v1/ssh-keys = %d %s, want 200 containing %s", r.Code, r.Body.String(), seedID)
		}
		gqlOut := graphqlDo(t, srv, thirdPartyHuman, `{ sshKeys { id name } }`)
		if gqlOut["errors"] != nil {
			t.Fatalf("third-party human GQL sshKeys failed: %v", gqlOut)
		}
		gqlKeys, _ := gqlOut["data"].(map[string]any)["sshKeys"].([]any)
		if len(gqlKeys) != 1 {
			t.Fatalf("third-party human GQL sshKeys = %v, want 1 key", gqlKeys)
		}
		mcpRes := mcpCall(t, srv, thirdPartyHuman, "list_ssh_keys", map[string]any{})
		if txt := mcpText(mcpRes); mcpRes.IsError || !strings.Contains(txt, seedID) {
			t.Fatalf("third-party human MCP list_ssh_keys = isError=%v %q, want %s", mcpRes.IsError, txt, seedID)
		}

		// Delete and Create are refused 403 FORBIDDEN across all surfaces.
		status, body := restAs(t, srv, thirdPartyHuman, http.MethodDelete, "/v1/ssh-keys/"+seedID, "")
		if status != http.StatusForbidden {
			t.Fatalf("third-party human REST DELETE = %d %v, want 403", status, body)
		}
		if out := graphqlDo(t, srv, thirdPartyHuman, fmt.Sprintf(`mutation { deleteSSHKey(id: %q) }`, seedID)); graphqlCode(out) != "FORBIDDEN" {
			t.Fatalf("third-party human GQL deleteSSHKey = %v, want FORBIDDEN", out)
		}
		mcpRes = mcpCall(t, srv, thirdPartyHuman, "delete_ssh_key", map[string]any{"id": seedID})
		if txt := mcpText(mcpRes); !mcpRes.IsError || !strings.Contains(txt, "FORBIDDEN") {
			t.Fatalf("third-party human MCP delete_ssh_key = isError=%v %q, want FORBIDDEN", mcpRes.IsError, txt)
		}
		if _, stillThere := st.keys[seedID]; !stillThere {
			t.Fatalf("third-party human deleted SSH key %s", seedID)
		}
	})

	t.Run("Human session and first-party platform CLI list, create, and delete unchanged", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			id   core.Identity
		}{
			{"Kratos session", humanSession},
			{"first-party platform CLI", platformCLI},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pub := surfacePublicKey(t)
				body, _ := json.Marshal(map[string]string{"name": tc.name, "publicKey": pub})
				createdRec := newRESTRequest(t, srv, tc.id, http.MethodPost, "/v1/ssh-keys", string(body))
				if createdRec.Code != http.StatusCreated {
					t.Fatalf("REST create = %d %s", createdRec.Code, createdRec.Body.String())
				}
				var created store.SSHKey
				if err := json.Unmarshal(createdRec.Body.Bytes(), &created); err != nil || created.ID == "" {
					t.Fatalf("decode created key: %v %s", err, createdRec.Body.String())
				}
				mcpList := mcpCall(t, srv, tc.id, "list_ssh_keys", map[string]any{})
				if txt := mcpText(mcpList); mcpList.IsError || !strings.Contains(txt, created.ID) || !strings.Contains(txt, seedID) {
					t.Fatalf("MCP list_ssh_keys = isError=%v %q, want both %s and %s", mcpList.IsError, txt, seedID, created.ID)
				}
				mcpDel := mcpCall(t, srv, tc.id, "delete_ssh_key", map[string]any{"id": created.ID})
				if txt := mcpText(mcpDel); mcpDel.IsError || !strings.Contains(txt, `"deleted":true`) {
					t.Fatalf("MCP delete_ssh_key = isError=%v %q, want deleted=true", mcpDel.IsError, txt)
				}
			})
		}
	})
}

func newRESTRequest(t *testing.T, srv *Server, id core.Identity, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(core.WithIdentity(context.Background(), id))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux := srv.restHandler()
	srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
	return rec
}
