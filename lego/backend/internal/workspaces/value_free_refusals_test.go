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

package workspaces

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// assertValueFreeCoded fails unless err is the coded refusal want and the
// marker reaches none of its text, its REST params or its GraphQL extensions
// (w22/m1214).
func assertValueFreeCoded(t *testing.T, err error, sentinel error, want string) {
	t.Helper()
	if !isCoded(err, sentinel, want) {
		t.Fatalf("err = %v, want %s", err, want)
	}
	var coded *core.CodedError
	errors.As(err, &coded)
	raw, _ := json.Marshal(coded.Extensions())
	if strings.Contains(err.Error(), valueFreeMarker) || strings.Contains(string(raw), valueFreeMarker) {
		t.Errorf("refusal repeats the value: %q, extensions %s", err.Error(), raw)
	}
}

// Workspace privacy, the overlapping deploy policy and an org id that names
// no org the caller is in are refused by name, never by the value sent
// (w34-routine/468).
func TestWorkspaceRefusalsDoNotRepeatTheValue(t *testing.T) {
	owner := core.WithIdentity(context.Background(), core.Identity{Subject: "user-owner", Method: core.MethodSession, Human: true})

	t.Run("setWorkspacePrivacy", func(t *testing.T) {
		svc, _, _, _, _, wsID := newPrivacyTestService(t)
		_, err := svc.SetWorkspacePrivacy(owner, wsID, valueFreeMarker)
		assertValueFreeCoded(t, err, core.ErrBadRequest, core.CodeInvalidPrivacy)
	})
	t.Run("createOrganizationWorkspace privacy", func(t *testing.T) {
		svc, _, _, _, orgID, _ := newPrivacyTestService(t)
		_, err := svc.CreateOrganizationWorkspace(owner, orgID, "value-free", new(valueFreeMarker))
		assertValueFreeCoded(t, err, core.ErrBadRequest, core.CodeInvalidPrivacy)
	})
	t.Run("setWorkspaceOverlappingDeployPolicy", func(t *testing.T) {
		st := &policyStore{fakeStore: newFakeStore(), policies: map[string]string{}}
		base := &core.Base{Authz: &fakeChecker{allow: true}, Audit: &recordingAudit{}}
		svc := &Service{Base: base, Store: st, Granter: &fakeGranter{}}
		base.Workspace = &fakeResolver{store: st}
		w, err := svc.Create(ctxAs("admin"), "acme", "pro")
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.SetOverlappingDeployPolicy(ctxAs("admin"), w.ID, valueFreeMarker)
		assertValueFreeCoded(t, err, core.ErrBadRequest, "INVALID_OVERLAPPING_DEPLOY_POLICY")
	})
	t.Run("organization", func(t *testing.T) {
		svc := &Service{Base: &core.Base{Namespace: "default", Authz: &fakeChecker{allow: false}}}
		stranger := core.WithIdentity(context.Background(), core.Identity{
			Subject: "stranger", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeRead,
		})
		_, err := svc.GetOrganization(stranger, valueFreeMarker)
		assertValueFreeCoded(t, err, core.ErrForbidden, core.CodeOrganizationNotFound)
	})
}
