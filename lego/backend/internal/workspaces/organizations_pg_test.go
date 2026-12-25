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
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// recordedTuples records the org tuples a verb writes and deletes.
type recordedTuples struct{ writes, deletes []core.Tuple }

func (r *recordedTuples) WriteOrganizationTuples(_ context.Context, writes, deletes []core.Tuple) error {
	r.writes = append(r.writes, writes...)
	r.deletes = append(r.deletes, deletes...)
	return nil
}

// TestOrganizationTransferPG is Render support's transfer (w7/m464 t006,
// ADR115 D3: "Existing workspaces can be transferred into an org by contacting
// Render support"): without --apply it changes nothing; applied, the workspace
// takes the org's plan, its people become Members with their tuples, and
// AddOrgMemberEvent lands in the org's log; a workspace already in an org is
// refused, and so is a primary.
func TestOrganizationTransferPG(t *testing.T) {
	pg := settlePG(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	owner, other := "move-owner-"+stamp, "move-other-"+stamp
	primary, err := pg.CreateWorkspace(ctx, "move-primary-"+stamp, store.PlanPro, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), primary.ID) })
	_, org, _, err := pg.UpgradeToOrganization(ctx, primary.ID, store.PlanScale, []string{owner}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	solo, err := pg.CreateWorkspace(ctx, "move-solo-"+stamp, store.PlanPro, other)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), solo.ID) })

	tuples := &recordedTuples{}
	sink := &orgAuditSink{}
	svc := &Service{Base: &core.Base{Audit: sink}, Store: pg, OrgTuples: tuples}
	move := OrganizationTransfer{Service: svc}

	plan, err := move.Move(ctx, solo.ID, org.ID, false)
	if err != nil || plan.Applied || plan.PlanTo != store.PlanScale || !slices.Equal(plan.NewMembers, []string{other}) {
		t.Fatalf("dry run = %+v %v", plan, err)
	}
	if got, _ := pg.GetTenant(ctx, solo.ID); got.OrganizationID != "" || got.Plan != store.PlanPro {
		t.Fatalf("a dry run changed the workspace: %+v", got)
	}
	plan, err = move.Move(ctx, solo.ID, org.ID, true)
	if err != nil || !plan.Applied || !slices.Equal(plan.NewMembers, []string{other}) {
		t.Fatalf("applied move = %+v %v", plan, err)
	}
	if got, _ := pg.GetTenant(ctx, solo.ID); got.OrganizationID != org.ID || got.Plan != store.PlanScale || got.Privacy != store.PrivacyInviteOnly {
		t.Fatalf("moved workspace = %+v", got)
	}
	if !slices.Contains(tuples.writes, core.OrgWorkspaceTuple(org.ID, solo.ID)) || !slices.Contains(tuples.writes, core.OrgRoleTuple(org.ID, other, store.OrgRoleMember)) {
		t.Fatalf("tuples written = %+v", tuples.writes)
	}
	if len(sink.events) != 1 || sink.events[0].Verb != core.AuditVerbOrgMemberAdded || sink.events[0].Resource != core.OrganizationObject(org.ID) {
		t.Fatalf("audit = %+v, want one AddOrgMemberEvent in the org's log", sink.events)
	}
	for _, ws := range []string{solo.ID, primary.ID} {
		var coded *core.CodedError
		if _, err := move.Move(ctx, ws, org.ID, true); !errors.As(err, &coded) || coded.Code != "WORKSPACE_IN_ORGANIZATION" {
			t.Fatalf("moving %s, already in an org = %v", ws, err)
		}
	}
}

type orgAuditSink struct{ events []core.AuditEvent }

func (s *orgAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

// failingOnce is a dependency of the org clean-up that is down for its first
// call.
type failingOnce struct{ down bool }

func (f *failingOnce) fail() error {
	if f.down {
		f.down = false
		return errors.New("unavailable")
	}
	return nil
}

type flakyTuples struct {
	recordedTuples
	failingOnce
}

func (f *flakyTuples) WriteOrganizationTuples(ctx context.Context, writes, deletes []core.Tuple) error {
	if err := f.fail(); err != nil {
		return err
	}
	return f.recordedTuples.WriteOrganizationTuples(ctx, writes, deletes)
}

type flakyOrgKeys struct {
	OrganizationKeys
	failingOnce
	purged []string
}

func (f *flakyOrgKeys) PurgeOrganization(_ context.Context, orgID string) error {
	if err := f.fail(); err != nil {
		return err
	}
	f.purged = append(f.purged, orgID)
	return nil
}

// An accepted account deletion takes its workspaces out of their org as a
// workspace delete does: the org's log names a deleted secondary, and an org
// that ends leaves no tuple and no API key behind. It refuses nothing: a
// dependency that is down leaves the workspace's row for the retry, and a plan
// that deletes the primary first finishes too, with the org's other workspaces
// told that its login settings no longer apply.
func TestAccountTeardownCleansUpTheOrganizationPG(t *testing.T) {
	pg := settlePG(t)
	ctx := context.Background()
	type fixture struct {
		svc                        *Service
		tuples                     *flakyTuples
		keys                       *flakyOrgKeys
		sink                       *orgAuditSink
		changed                    []string
		owner, orgID               string
		primary, secondary         string
		roleTuple                  core.Tuple
		primaryLink, secondaryLink core.Tuple
	}
	setup := func(t *testing.T) *fixture {
		t.Helper()
		stamp := fmt.Sprintf("%d", time.Now().UnixNano())
		f := &fixture{tuples: &flakyTuples{}, keys: &flakyOrgKeys{}, sink: &orgAuditSink{}, owner: "teardown-owner-" + stamp}
		primary, err := pg.CreateWorkspace(ctx, "teardown-primary-"+stamp, store.PlanPro, f.owner)
		if err != nil {
			t.Fatal(err)
		}
		_, org, _, err := pg.UpgradeToOrganization(ctx, primary.ID, store.PlanScale, []string{f.owner}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		secondary, err := pg.CreateOrganizationWorkspace(ctx, org.ID, "teardown-secondary-"+stamp, store.PrivacyPublic, f.owner)
		if err != nil {
			t.Fatal(err)
		}
		f.orgID, f.primary, f.secondary = org.ID, primary.ID, secondary.ID
		t.Cleanup(func() {
			for _, id := range []string{f.primary, f.secondary} {
				_ = pg.DeleteTenant(context.Background(), id)
			}
		})
		f.roleTuple = core.OrgRoleTuple(org.ID, f.owner, store.OrgRoleOwner)
		f.primaryLink, f.secondaryLink = core.OrgWorkspaceTuple(org.ID, primary.ID), core.OrgWorkspaceTuple(org.ID, secondary.ID)
		f.svc = &Service{Base: &core.Base{Audit: f.sink}, Store: pg, OrgTuples: f.tuples, OrganizationKeys: f.keys,
			TwoFactorChanged: func(key string) { f.changed = append(f.changed, key) }}
		return f
	}
	// gone deletes the workspace as the accounts worker does, twice: a retry
	// after a finished delete is a success.
	gone := func(t *testing.T, f *fixture, id string) {
		t.Helper()
		for range 2 {
			if err := (AccountTeardown{Service: f.svc}).Delete(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := pg.GetTenant(ctx, id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("workspace %s after its delete: %v", id, err)
		}
	}
	has := func(t *testing.T, f *fixture, want ...core.Tuple) {
		t.Helper()
		for _, tuple := range want {
			if !slices.Contains(f.tuples.deletes, tuple) {
				t.Errorf("tuple %+v is still there; deleted %+v", tuple, f.tuples.deletes)
			}
		}
	}

	t.Run("the secondary, then the primary", func(t *testing.T) {
		f := setup(t)
		gone(t, f, f.secondary)
		has(t, f, f.secondaryLink, core.OrgPublicTuple(f.orgID, f.secondary))
		if slices.Contains(f.tuples.deletes, f.roleTuple) || len(f.keys.purged) != 0 || len(f.changed) != 0 {
			t.Errorf("deleting a secondary touched the org: tuples %+v, keys %v, settings %v", f.tuples.deletes, f.keys.purged, f.changed)
		}
		if len(f.sink.events) != 1 || f.sink.events[0].Verb != core.AuditVerbOrgWorkspaceDeleted ||
			f.sink.events[0].Resource != core.OrganizationObject(f.orgID) || f.sink.events[0].Target != core.WorkspaceObject(f.secondary) {
			t.Errorf("the org's log = %+v, want one DeleteWorkspaceEvent naming the secondary", f.sink.events)
		}
		gone(t, f, f.primary)
		has(t, f, f.roleTuple, f.primaryLink)
		if _, err := pg.GetOrganization(ctx, f.orgID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("the org after its primary's delete: %v", err)
		}
		if !slices.Equal(f.keys.purged, []string{f.orgID}) || !slices.Equal(f.changed, []string{core.OrganizationObject(f.orgID)}) {
			t.Errorf("keys purged %v and settings dropped %v, want the org's once", f.keys.purged, f.changed)
		}
	})
	t.Run("the primary first", func(t *testing.T) {
		f := setup(t)
		gone(t, f, f.primary)
		has(t, f, f.roleTuple, f.primaryLink, f.secondaryLink, core.OrgPublicTuple(f.orgID, f.secondary))
		if !slices.Equal(f.keys.purged, []string{f.orgID}) || !slices.Equal(f.changed, []string{core.OrganizationObject(f.orgID), f.secondary}) {
			t.Errorf("keys purged %v and settings dropped %v, want the org's and the secondary's", f.keys.purged, f.changed)
		}
		gone(t, f, f.secondary)
	})
	for name, down := range map[string]func(*fixture) *failingOnce{
		"OpenFGA is down":              func(f *fixture) *failingOnce { return &f.tuples.failingOnce },
		"the key store is unavailable": func(f *fixture) *failingOnce { return &f.keys.failingOnce },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			down(f).down = true
			if err := (AccountTeardown{Service: f.svc}).Delete(ctx, f.primary); err == nil {
				t.Fatal("the delete finished without the org's clean-up")
			}
			if _, err := pg.GetOrganization(ctx, f.orgID); err != nil {
				t.Fatalf("a failed clean-up lost the org it has to retry: %v", err)
			}
			gone(t, f, f.primary)
			has(t, f, f.roleTuple, f.primaryLink)
			if !slices.Equal(f.keys.purged, []string{f.orgID}) {
				t.Errorf("keys purged = %v, want the org's", f.keys.purged)
			}
		})
	}
}
