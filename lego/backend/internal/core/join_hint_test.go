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

package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestJoinHintOnRefusedRead pins the core contract behind Render's Access
// denied joinHint (w3/158): a refused read against an org workspace the caller
// can see attaches extensions.joinHint.workspaceId for GraphQL while keeping
// REST WriteErr, MCP MCPError, errors.Is, and IsRoleRefusal identical to plain
// ErrForbidden. Writes, non-plain 403s, and workspaces outside the caller's
// orgs carry no hint.
func TestJoinHintOnRefusedRead(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tea-org-pub-api",
			Namespace: "tea-org-pub",
			Labels: map[string]string{
				LabelTenant:      "tea-org-pub",
				LabelAppID:       "srv-orgpub1",
				LabelServiceName: "api",
			},
		},
	}
	otherApp := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tea-outside-api",
			Namespace: "tea-outside",
			Labels: map[string]string{
				LabelTenant:      "tea-outside",
				LabelAppID:       "srv-outside1",
				LabelServiceName: "api",
			},
		},
	}
	cl := fakeAppClient(app, otherApp)
	visible := map[string]bool{"bob/tea-org-pub": true}
	var lookupErr error
	b := &Base{
		Client:    cl,
		Namespace: "default",
		Authz:     &fakeDenyChecker{},
		Workspace: multiWorkspace{"bob": {"tea-bob"}},
		CanSeeOrgWorkspace: func(_ context.Context, subject, workspaceID string) (bool, error) {
			if lookupErr != nil {
				return false, lookupErr
			}
			return visible[subject+"/"+workspaceID], nil
		},
	}
	bob := WithIdentity(context.Background(), Identity{Subject: "bob", Method: "session", Human: true})

	// 1. Refused by-id read of a resource in an org workspace bob can see:
	// carries the joinHint for GraphQL, stays plain FORBIDDEN on REST and MCP.
	_, err := b.AuthorizeApp(bob, RelCanView, "srv-orgpub1")
	if !errors.Is(err, ErrForbidden) || !IsRoleRefusal(err) {
		t.Fatalf("AuthorizeApp(org workspace) = %v, want ErrForbidden role refusal", err)
	}
	if got := JoinHintWorkspaceID(err); got != "tea-org-pub" {
		t.Fatalf("JoinHintWorkspaceID = %q, want tea-org-pub", got)
	}
	extErr, ok := err.(interface{ Extensions() map[string]any })
	if !ok {
		t.Fatalf("join-hinted error %T does not implement Extensions()", err)
	}
	ext := extErr.Extensions()
	hint, _ := ext["joinHint"].(map[string]any)
	if ext["code"] != "FORBIDDEN" || hint["workspaceId"] != "tea-org-pub" {
		t.Fatalf("GraphQL Extensions() = %#v, want code=FORBIDDEN + joinHint.workspaceId=tea-org-pub", ext)
	}

	// REST WriteErr keeps Render's 403 body with no params and no joinHint.
	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("REST status = %d, want 403", rec.Code)
	}
	var restBody map[string]any
	if decErr := json.Unmarshal(rec.Body.Bytes(), &restBody); decErr != nil {
		t.Fatalf("decode REST body: %v", decErr)
	}
	if _, hasParams := restBody["params"]; hasParams {
		t.Errorf("REST body leaked params: %#v", restBody)
	}
	if _, hasHint := restBody["joinHint"]; hasHint {
		t.Errorf("REST body leaked joinHint: %#v", restBody)
	}

	// MCP MCPError stays plain FORBIDDEN.
	if mcpErr := MCPError(err); mcpErr == nil || mcpErr.Error() != "FORBIDDEN: forbidden" {
		t.Errorf("MCPError = %v, want FORBIDDEN: forbidden", mcpErr)
	}

	// 2. Resource outside bob's orgs: plain ErrForbidden, no joinHint.
	_, err = b.AuthorizeApp(bob, RelCanView, "srv-outside1")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("AuthorizeApp(outside) = %v, want ErrForbidden", err)
	}
	if got := JoinHintWorkspaceID(err); got != "" {
		t.Errorf("outside workspace leaked joinHint = %q", got)
	}

	// 3. Write relation refused on the same org workspace: no joinHint.
	_, err = b.AuthorizeApp(bob, RelCanOperate, "srv-orgpub1")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("AuthorizeApp(write) = %v, want ErrForbidden", err)
	}
	if got := JoinHintWorkspaceID(err); got != "" {
		t.Errorf("write refusal leaked joinHint = %q", got)
	}

	// 4. Narrowed OAuth scope refusal (not plain FORBIDDEN): no joinHint.
	narrowed := WithIdentity(context.Background(), Identity{
		Subject: "bob", Method: MethodOAuth2, Human: true, CanonicalScopes: ScopeWrite,
	})
	_, err = b.AuthorizeApp(narrowed, RelCanView, "srv-orgpub1")
	if !IsInsufficientScope(err) {
		t.Fatalf("narrowed token = %v, want insufficient_token_scope", err)
	}
	if got := JoinHintWorkspaceID(err); got != "" {
		t.Errorf("insufficient_token_scope leaked joinHint = %q", got)
	}

	// 5. Lookup error degrades gracefully to plain ErrForbidden (never 500).
	lookupErr = errors.New("db down")
	_, err = b.AuthorizeApp(bob, RelCanView, "srv-orgpub1")
	if !errors.Is(err, ErrForbidden) || JoinHintWorkspaceID(err) != "" {
		t.Errorf("lookup error = %v (hint %q), want plain ErrForbidden without hint", err, JoinHintWorkspaceID(err))
	}
}
