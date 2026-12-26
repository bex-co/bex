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

package envgroups

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w4/m742: a Blueprint envVarKey copy of a value a linked service gets from a
// group reads it through GroupEnvValue, which is the group's reveal: a viewer,
// a scoped key without envgroups.values.view and a member revoked behind a
// warm positive are refused; a key the group does not set is not an error.
func TestGroupEnvValueIsTheGroupsReveal(t *testing.T) {
	svc := newService(newFakeStore(), sampleApp("web"))
	ctx := testCtx()
	if _, err := svc.ApplyEnvGroup(ctx, "shared", map[string]string{"API_KEY": "s3cret"}, nil, nil); err != nil {
		t.Fatal(err)
	}

	if value, ok, err := svc.GroupEnvValue(ctx, "shared", "API_KEY"); err != nil || !ok || value != "s3cret" {
		t.Fatalf("GroupEnvValue = %q, %v, %v; want the group's value", value, ok, err)
	}
	if value, ok, err := svc.GroupEnvValue(ctx, "shared", "MISSING"); err != nil || ok || value != "" {
		t.Fatalf("a key the group does not set = %q, %v, %v; want not ok, no error", value, ok, err)
	}
	if _, _, err := svc.GroupEnvValue(ctx, "nowhere", "API_KEY"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("an unknown group = %v, want ErrNotFound", err)
	}

	svc.Authz = refuseRelation{relation: core.RelCanViewSensitive}
	if _, _, err := svc.GroupEnvValue(ctx, "shared", "API_KEY"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a viewer's read = %v, want ErrForbidden", err)
	}
	svc.Authz = staleAllowChecker{}
	if _, _, err := svc.GroupEnvValue(ctx, "shared", "API_KEY"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a read on a warm positive the uncached check revokes = %v, want ErrForbidden", err)
	}
	svc.Authz = nil

	grants := coretest.KeyGrants{"key-1": core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:write"})}
	svc.KeyGrants = grants
	key := core.WithIdentity(ctx, core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	var coded *core.CodedError
	if _, _, err := svc.GroupEnvValue(key, "shared", "API_KEY"); !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("a key not granted the values = %v, want api_key_permission_denied", err)
	}
	grants["key-1"] = core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read"})
	if value, ok, err := svc.GroupEnvValue(key, "shared", "API_KEY"); err != nil || !ok || value != "s3cret" {
		t.Fatalf("a key granted the values = %q, %v, %v; want the value", value, ok, err)
	}
}
