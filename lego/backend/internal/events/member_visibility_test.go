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

package events

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A scoped API key reads no person's email from the activity feed without
// View workspace members (core.KeyWorkspaceMembers), the permission that
// lists the workspace's people and their emails — the same rule a deploy's
// triggerDetails.user and a registry credential's createdByEmail follow
// (w1/m756). The feed still reads: people resolve to their usr- ids with
// empty emails, the identity-outage shape, never a refusal. REST, GraphQL
// and MCP all render the events List and Get resolve, so one verb covers
// every surface.

// directory is the identity directory: the subjects that are people (own-
// ids) and their emails.
type directory struct {
	emails     map[string]string
	ownIDs     map[string]string
	emailReads int
	idReads    int
}

func (d *directory) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	d.emailReads++
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := d.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

func (d *directory) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	d.idReads++
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := d.ownIDs[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

func testDirectory() *directory {
	return &directory{
		emails: map[string]string{
			"kratos-alice": "alice@example.com",
		},
		ownIDs: map[string]string{
			"kratos-alice": "own-00000000000000000001",
		},
	}
}

// keyGrant answers one fixed grant for every API key.
type keyGrant core.KeyGrant

func (g keyGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

func scopedKey(entries ...core.KeyGrantEntry) keyGrant {
	return keyGrant{Grants: entries}
}

// failingGrants is a grant lookup that errors: attribution must fail closed
// (no emails) without failing the feed.
type failingGrants struct{}

func (failingGrants) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant{}, errors.New("openfga down")
}

var feedAPIKey = core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}

func feedFixture() (*Service, *directory) {
	st := &fakeStore{rows: []store.ServiceEventRow{
		{Key: "dep-1:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-1", Trigger: store.TriggerManual, Caller: "kratos-alice"},
		{Key: "aud-1:", Source: store.EventSourceAudit, Verb: "apps.Suspend", Caller: "kratos-alice"},
	}}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	dir := testDirectory()
	svc.Identities, svc.UserIDs = dir, dir
	return svc, dir
}

func feedPeople(t *testing.T, svc *Service, grantCtx context.Context) []Event {
	t.Helper()
	got, err := svc.List(grantCtx, "web", Filter{})
	if err != nil || len(got) != 2 {
		t.Fatalf("List = %d events (err %v), want 2", len(got), err)
	}
	return got
}

func TestFeedWithholdsEmailsFromScopedKeysWithoutMembersView(t *testing.T) {
	monitoring := core.KeyGrantEntry{Permission: "monitoring", Level: core.KeyLevelRead}
	workspaces := core.KeyGrantEntry{Permission: "workspaces", Level: core.KeyLevelRead}
	for name, tc := range map[string]struct {
		grant     core.KeyGrantResolver
		wantEmail string
		wantReads [2]int
	}{
		"monitoring only":           {scopedKey(monitoring), "", [2]int{0, 1}},
		"monitoring and workspaces": {scopedKey(monitoring, workspaces), "alice@example.com", [2]int{1, 1}},
		"all":                       {keyGrant(core.AllKeyGrant()), "alice@example.com", [2]int{1, 1}},
		"unreadable grant":          {failingGrants{}, "", [2]int{0, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, dir := feedFixture()
			svc.KeyGrants = tc.grant
			ctx := core.WithIdentity(context.Background(), feedAPIKey)
			got := feedPeople(t, svc, ctx)
			var deploy, suspender Event
			for _, ev := range got {
				switch ev.Type {
				case TypeDeployStarted:
					deploy = ev
				case TypeSuspenderAdded:
					suspender = ev
				}
			}
			if deploy.Details.TriggeredByUser != "usr-00000000000000000001" {
				t.Errorf("triggeredByUser = %q, want the resolved usr- id", deploy.Details.TriggeredByUser)
			}
			if deploy.Details.Trigger == nil || deploy.Details.Trigger.User == nil {
				t.Fatalf("deploy trigger carries no user: %+v", deploy.Details.Trigger)
			}
			if deploy.Details.Trigger.User.Email != tc.wantEmail {
				t.Errorf("trigger user email = %q, want %q", deploy.Details.Trigger.User.Email, tc.wantEmail)
			}
			if suspender.Details.SuspendedByUser == nil {
				t.Fatalf("suspender carries no user: %+v", suspender.Details)
			}
			if suspender.Details.SuspendedByUser.Email != tc.wantEmail {
				t.Errorf("suspender email = %q, want %q", suspender.Details.SuspendedByUser.Email, tc.wantEmail)
			}
			if [2]int{dir.emailReads, dir.idReads} != tc.wantReads {
				t.Errorf("reads = %d emails, %d ids, want %v", dir.emailReads, dir.idReads, tc.wantReads)
			}
		})
	}
}

func TestServiceLifecycleEventsNameTheRecordedKeyCreator(t *testing.T) {
	const creator = "kratos-alice"
	const publicID = "usr-00000000000000000001"
	var rows []store.ServiceEventRow
	for _, verb := range []string{core.AuditVerbSuspend, core.AuditVerbResume, core.AuditVerbDeploysRestart, core.AuditVerbRestoreDiskSnapshot} {
		rows = append(rows, store.ServiceEventRow{
			Key: verb + ":", Source: store.EventSourceAudit, Verb: verb, Caller: "key-client",
			AuditChanges: store.AuditChanges{ServiceEventActor: new(creator)},
		})
	}
	for _, tc := range []struct {
		name  string
		grant keyGrant
		email string
	}{
		{"members visible", keyGrant(core.AllKeyGrant()), "alice@example.com"},
		{"monitoring only", scopedKey(core.KeyGrantEntry{Permission: "monitoring", Level: core.KeyLevelRead}), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newService(&fakeStore{rows: rows}, sampleApp("web", "srv-1", "tea-a"))
			dir := testDirectory()
			svc.Identities, svc.UserIDs, svc.KeyGrants = dir, dir, tc.grant
			ctx := core.WithIdentity(context.Background(), feedAPIKey)
			got, err := svc.List(ctx, "web", Filter{})
			if err != nil || len(got) != len(rows) {
				t.Fatalf("List = %d events, err = %v, want %d", len(got), err, len(rows))
			}
			for _, ev := range got {
				wire := toRenderEvent(ev).Details
				var user *core.UserRef
				switch ev.Type {
				case TypeSuspenderAdded:
					user = ev.Details.SuspendedByUser
					if wire.SuspendedByUser == nil || wire.SuspendedByUser.ID != publicID {
						t.Errorf("suspend REST actor = %+v, want %s", wire.SuspendedByUser, publicID)
					}
				case TypeSuspenderRemoved:
					user = ev.Details.ResumedByUser
					if wire.ResumedByUser == nil || wire.ResumedByUser.ID != publicID {
						t.Errorf("resume REST actor = %+v, want %s", wire.ResumedByUser, publicID)
					}
				case TypeServerRestarted, TypeDiskSnapshotRestored:
					user = ev.Details.User
					if wire.TriggeredByUser != publicID || wire.User != nil {
						t.Errorf("%s REST attribution = %q and %+v, want only %s", ev.Type, wire.TriggeredByUser, wire.User, publicID)
					}
				}
				if user == nil || user.ID != publicID || user.Email != tc.email {
					t.Errorf("%s user = %+v, want id %s and email %q", ev.Type, user, publicID, tc.email)
				}
			}
		})
	}
}
