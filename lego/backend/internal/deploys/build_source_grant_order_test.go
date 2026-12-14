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

package deploys

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// A scoped key's deploys.run grant is judged before the build source is
// looked up (OpenFGA) and before the deploy scope is validated, exactly as
// trigger and Rebuild judge KeyDeploysRun before authorizing the service:
// a narrowed key gets api_key_permission_denied without probing whether
// the source exists, and never a 400 naming the scope. A scope of none
// deploys nothing, so it needs no deploys.run grant and the usual
// authorization answers instead.
func TestTriggerBuildScopedKeyGrantBeforeAuthzAndValidation(t *testing.T) {
	svc, _, bdsID, _, _, _, _ := buildSourceScopeFixture(t)
	svc.KeyGrants = scopedKey(core.KeyGrantEntry{Permission: "build_sources", Level: core.KeyLevelReadWrite})
	ctx := core.WithIdentity(context.Background(), apiKey)
	denied := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode
	}

	_, err := svc.TriggerBuild(ctx, ids.New(ids.BuildSource), BuildRequest{})
	if !denied(err) {
		t.Errorf("missing source, default scope: err = %v, want api_key_permission_denied before the lookup", err)
	}
	_, err = svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: "bogus"}})
	if !denied(err) {
		t.Errorf("invalid scope: err = %v, want api_key_permission_denied before validating the scope", err)
	}
	_, err = svc.TriggerBuild(ctx, ids.New(ids.BuildSource), BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}})
	if denied(err) {
		t.Errorf("missing source, scope none: err = %v, want the authorization answer, no grant needed to deploy nothing", err)
	}
	res, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}})
	if err != nil {
		t.Fatalf("scope none without deploys.run: %v", err)
	}
	if len(res.Deploys) != 0 {
		t.Errorf("scope none deploys = %+v, want none", res.Deploys)
	}
}

// LinkServices judges the conditional deploys.run grant with its other key
// grants, before the source lookup and before the body's serviceIds and
// deploy scope are validated. Scope none needs no deploys.run grant and
// links without deploying.
func TestLinkServicesScopedKeyGrantBeforeAuthzAndValidation(t *testing.T) {
	ds := newFakeStore()
	f := newLinkFixture(t, ds, gitSource)
	f.svc.KeyGrants = scopedKey(
		core.KeyGrantEntry{Permission: "build_sources", Level: core.KeyLevelReadWrite},
		core.KeyGrantEntry{Permission: "services", Level: core.KeyLevelReadWrite},
	)
	ctx := core.WithIdentity(context.Background(), apiKey)
	denied := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode
	}

	_, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{})
	if !denied(err) {
		t.Errorf("no serviceIds: err = %v, want api_key_permission_denied before validating the body", err)
	}
	_, err = f.svc.LinkServices(ctx, ids.New(ids.BuildSource), LinkServicesRequest{ServiceIDs: []string{f.auto}})
	if !denied(err) {
		t.Errorf("missing source: err = %v, want api_key_permission_denied before the lookup", err)
	}
	if got := f.linked(); len(got) != 0 {
		t.Fatalf("linked = %v, want nothing linked", got)
	}

	res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{
		ServiceIDs: []string{f.auto},
		Deploy:     &BuildDeployScope{ServiceScope: BuildDeployScopeNone},
	})
	if err != nil {
		t.Fatalf("scope none without deploys.run: %v", err)
	}
	if e := entry(t, res, f.auto); e.Status != LinkStatusLinked || e.DeployID != "" {
		t.Errorf("entry = %+v, want linked with no deploy", e)
	}
}
