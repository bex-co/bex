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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- harness ------------------------------------------------------------------

func fakeClient(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

// sampleApp is store-managed (carries the app-id label the reconciler stamps)
// unless storeID is empty — the hand-applied case, which has no feed at all.
func sampleApp(name, storeID, tenant string) *appv1alpha1.App {
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{}}}
	if storeID != "" {
		a.Labels[store.LabelAppID] = storeID
	}
	if tenant != "" {
		a.Labels[core.LabelTenant] = tenant
	}
	return a
}

var now = time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)

type fakeStore struct {
	rows              []store.ServiceEventRow
	lookup            store.ServiceEventLookup
	lookupErr         error
	got               store.ServiceEventFilter
	gotOwner          string
	gotEventWorkspace string
	gotEventID        string
	// A database's events (w37/m969), and what ListDatabaseEvents was asked.
	databaseRows      []store.ServiceEventLookup
	gotDatabase       store.DatabaseEventFilter
	gotDatabaseID     string
	gotDatabaseOwner  string
	databaseListCalls int
}

func (f *fakeStore) ListDatabaseEvents(_ context.Context, workspaceID, databaseID string, fil store.DatabaseEventFilter) ([]store.ServiceEventLookup, error) {
	f.gotDatabaseOwner, f.gotDatabaseID, f.gotDatabase = workspaceID, databaseID, fil
	f.databaseListCalls++
	return f.databaseRows, nil
}

func (f *fakeStore) ListServiceEvents(_ context.Context, _, ownerWorkspace string, fil store.ServiceEventFilter) ([]store.ServiceEventRow, error) {
	f.gotOwner = ownerWorkspace
	f.got = fil
	return f.rows, nil
}

func (f *fakeStore) GetServiceEvent(_ context.Context, workspaceID, eventID string) (store.ServiceEventLookup, error) {
	f.gotEventWorkspace, f.gotEventID = workspaceID, eventID
	return f.lookup, f.lookupErr
}

// ServiceEventWorkspaces records no routing: these tests scope by the
// caller's own workspace.
func (f *fakeStore) ServiceEventWorkspaces(context.Context, string) ([]string, error) {
	return nil, nil
}

func newService(st EventStore, objs ...client.Object) *Service {
	return &Service{Base: &core.Base{Client: fakeClient(objs...), Namespace: "default", Clock: func() time.Time { return now }}, Store: st}
}

// --- the vocabulary: every source row maps to the right event -----------------

func TestViewMapsEverySource(t *testing.T) {
	cases := []struct {
		name        string
		row         store.ServiceEventRow
		wantType    string
		wantDetails Details
	}{{
		name:        "deploy opened",
		row:         store.ServiceEventRow{Key: "dep-1:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-1", Trigger: store.TriggerCreate},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-1", Trigger: &Trigger{FirstBuild: true}},
	}, {
		// w4/413: an API-key POST .../deploys is "api", manual false — the
		// same caller on Render reads manual:false, so only a dashboard
		// Manual Deploy click (TriggerManual) reports Manual.
		name:        "deploy triggered through the API is not manual",
		row:         store.ServiceEventRow{Key: "dep-2:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-2", Trigger: store.TriggerAPI, Caller: "user-x"},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-2", Trigger: &Trigger{User: &core.UserRef{ID: "user-x"}}, TriggeredByUser: "user-x"},
	}, {
		name:        "manual deploy with cache cleared",
		row:         store.ServiceEventRow{Key: "dep-4:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-4", Trigger: store.TriggerManual, ClearCache: true, Caller: "user-x"},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-4", Trigger: &Trigger{Manual: true, ClearCache: true, User: &core.UserRef{ID: "user-x"}}, TriggeredByUser: "user-x"},
	}, {
		// w4/690: a rollback names the deploy it restores, Render's
		// trigger.rollbackTargetDeployId.
		name:        "rollback names its target deploy",
		row:         store.ServiceEventRow{Key: "dep-rb:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-rb", Trigger: store.TriggerRollback, RollbackOf: "dep-1", Caller: "user-x"},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-rb", Trigger: &Trigger{Rollback: true, RollbackTargetDeployID: "dep-1", User: &core.UserRef{ID: "user-x"}}, TriggeredByUser: "user-x"},
	}, {
		// w4/690: a git-push redeploy names its commit, Render's
		// trigger.newCommit; a manual deploy of a commit does not.
		name:        "git-push redeploy names its commit",
		row:         store.ServiceEventRow{Key: "dep-push:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-push", Trigger: store.TriggerNewCommit, CommitID: "abc123"},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-push", CommitID: "abc123", Trigger: &Trigger{NewCommit: "abc123"}},
	}, {
		name:        "manual deploy of a commit carries no newCommit",
		row:         store.ServiceEventRow{Key: "dep-man:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-man", Trigger: store.TriggerManual, CommitID: "abc123", RollbackOf: "dep-stale"},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-man", CommitID: "abc123", Trigger: &Trigger{Manual: true}},
	}, {
		name:        "deploy went live",
		row:         store.ServiceEventRow{Key: "dep-1:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-1", Status: store.DeployLive, Caller: "user-x"},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-1", DeployStatus: "succeeded", TriggeredByUser: "user-x"},
	}, {
		// A deploy-hook POST is nobody's click: typically a CI system hitting a
		// secret URL. It used to report Manual, which said a person pressed
		// something (w4/104); it now carries bex's own deployHook flag, and
		// Manual stays exclusively the dashboard trigger (w4/413).
		name:        "deploy-hook deploy is a hook, not a manual deploy, and leaves triggeredByUser empty",
		row:         store.ServiceEventRow{Key: "dep-hook:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-hook", Trigger: store.TriggerDeployHook},
		wantType:    TypeDeployStarted,
		wantDetails: Details{DeployID: "dep-hook", Trigger: &Trigger{DeployHook: true}},
	}, {
		name:        "deploy failed",
		row:         store.ServiceEventRow{Key: "dep-3:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-3", Status: store.DeployUpdateFailed},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-3", DeployStatus: "failed", FullDeployStatus: store.DeployUpdateFailed},
	}, {
		name:        "deploy failed in build carries its own status and the reason (w1/m138)",
		row:         store.ServiceEventRow{Key: "dep-5:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-5", Status: store.DeployBuildFailed, FailureReason: "image pull failed: not found"},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-5", DeployStatus: "failed", FullDeployStatus: store.DeployBuildFailed, FailureReason: "image pull failed: not found"},
	}, {
		name:        "deploy failed in pre-deploy carries its own status and the reason (w1/m138)",
		row:         store.ServiceEventRow{Key: "dep-6:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-6", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, FailureReason: "migration exited 1"},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-6", DeployStatus: "failed", FullDeployStatus: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, FailureReason: "migration exited 1"},
	}, {
		name:        "canceled deploy carries no extras (w1/m138 / w6/m52 user cancel)",
		row:         store.ServiceEventRow{Key: "dep-7:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-7", Status: store.DeployCanceled},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-7", DeployStatus: "canceled"},
	}, {
		name: "superseded cancel carries cancelReason + reasonCode (w4/089)",
		row: store.ServiceEventRow{
			Key: "dep-8:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-8", Status: store.DeployCanceled,
			CancelReason: "Superseded by dep-9", ReasonCode: store.EventReasonSuperseded,
		},
		wantType: TypeDeployEnded,
		wantDetails: Details{
			DeployID: "dep-8", DeployStatus: "canceled",
			CancelReason: "Superseded by dep-9", ReasonCode: store.EventReasonSuperseded,
		},
	}, {
		name:        "deploy failed on its pre-deploy step carries preDeployStatus (w1/m33)",
		row:         store.ServiceEventRow{Key: "dep-4:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-4", Status: store.DeployUpdateFailed, PreDeployStatus: store.PreDeployFailed},
		wantType:    TypeDeployEnded,
		wantDetails: Details{DeployID: "dep-4", DeployStatus: "failed", FullDeployStatus: store.DeployUpdateFailed, PreDeployStatus: store.PreDeployFailed},
	}, {
		name:        "suspend names its actor kind and user (w4/391)",
		row:         store.ServiceEventRow{Key: "aud-1:", Source: store.EventSourceAudit, Verb: "apps.Suspend", Caller: "user-x"},
		wantType:    TypeSuspenderAdded,
		wantDetails: Details{Actor: "user", SuspendedByUser: &core.UserRef{ID: "user-x"}},
	}, {
		name:        "resume names its actor kind and user (w4/391)",
		row:         store.ServiceEventRow{Key: "aud-2:", Source: store.EventSourceAudit, Verb: "apps.Resume", Caller: "user-x"},
		wantType:    TypeSuspenderRemoved,
		wantDetails: Details{Actor: "user", ResumedByUser: &core.UserRef{ID: "user-x"}},
	}, {
		name: "a resume of a crash loop's hold alone is that hold's lift, by its user (w37/028)",
		row: store.ServiceEventRow{Key: "aud-2c:", Source: store.EventSourceAudit, Verb: "apps.Resume", Caller: "user-x",
			AuditChanges: store.AuditChanges{SuspenderActor: new(core.SuspenderCrashLoop)}},
		wantType:    TypeSuspenderRemoved,
		wantDetails: Details{Actor: core.SuspenderCrashLoop, ResumedByUser: &core.UserRef{ID: "user-x"}},
	}, {
		name: "a recorded suspender outside the closed set is the user's own (w37/028)",
		row: store.ServiceEventRow{Key: "aud-2d:", Source: store.EventSourceAudit, Verb: "apps.Resume", Caller: "user-x",
			AuditChanges: store.AuditChanges{SuspenderActor: new("<script>")}},
		wantType:    TypeSuspenderRemoved,
		wantDetails: Details{Actor: "user", ResumedByUser: &core.UserRef{ID: "user-x"}},
	}, {
		name:        "restart names its actor in Render's field",
		row:         store.ServiceEventRow{Key: "aud-3:", Source: store.EventSourceAudit, Verb: "apps.Restart", Caller: "user-x"},
		wantType:    TypeServerRestarted,
		wantDetails: Details{TriggeredByUser: "user-x"},
	}, {
		name:        "store-backed restart names its actor too (w4/379)",
		row:         store.ServiceEventRow{Key: "aud-3b:", Source: store.EventSourceAudit, Verb: "deploys.Restart", Caller: "user-x"},
		wantType:    TypeServerRestarted,
		wantDetails: Details{TriggeredByUser: "user-x"},
	}, {
		name:     "scale carries no counts (structural redaction, not an oversight)",
		row:      store.ServiceEventRow{Key: "aud-4:", Source: store.EventSourceAudit, Verb: "apps.Scale", Caller: "user-x"},
		wantType: TypeInstanceCountChanged,
	}, {
		name:     "plan change carries no from/to",
		row:      store.ServiceEventRow{Key: "aud-5:", Source: store.EventSourceAudit, Verb: "apps.SetPlan", Caller: "user-x"},
		wantType: TypePlanChanged,
	}, {
		name:     "display-name change is recorded without leaking the label",
		row:      store.ServiceEventRow{Key: "aud-6:", Source: store.EventSourceAudit, Verb: "apps.SetDisplayName", Caller: "user-x"},
		wantType: TypeDisplayNameChanged,
	}, {
		name:     "command change is recorded without leaking the commands",
		row:      store.ServiceEventRow{Key: "aud-commands:", Source: store.EventSourceAudit, Verb: "apps.SetCommands", Caller: "user-x"},
		wantType: TypeCommandsChanged,
	}, {
		name:     "Dockerfile-path change is recorded without leaking the path",
		row:      store.ServiceEventRow{Key: "aud-dockerfile:", Source: store.EventSourceAudit, Verb: "apps.SetDockerfilePath", Caller: "user-x"},
		wantType: TypeDockerfilePathChanged,
	}, {
		name:     "source change is recorded without leaking the source",
		row:      store.ServiceEventRow{Key: "aud-source:", Source: store.EventSourceAudit, Verb: "apps.SetSource", Caller: "user-x"},
		wantType: TypeSourceChanged,
	}, {
		name:     "maintenance toggle uses Render vocabulary without leaking its value",
		row:      store.ServiceEventRow{Key: "aud-maintenance:", Source: store.EventSourceAudit, Verb: "apps.SetMaintenanceMode", Caller: "user-x"},
		wantType: TypeMaintenanceModeEnabled,
	}, {
		name:     "maintenance URI edit is a distinct event",
		row:      store.ServiceEventRow{Key: "aud-maintenance-uri:", Source: store.EventSourceAudit, Verb: "apps.SetMaintenanceModeURI", Caller: "user-x"},
		wantType: TypeMaintenanceModeURIUpdated,
	}, {
		name:     "env-var write carries neither key nor value",
		row:      store.ServiceEventRow{Key: "aud-7:", Source: store.EventSourceAudit, Verb: "secrets.SetEnvVar", Caller: "user-x"},
		wantType: TypeEnvVarsChanged,
	}, {
		name: "image pull fact carries only bounded failure details",
		row: store.ServiceEventRow{
			Key: "fact:image", Source: store.EventSourceFact, FactType: TypeImagePullFailed,
			DeployID: "dep-9", Image: "registry.example/web:bad", ReasonCode: store.EventReasonImagePullBackoff,
		},
		wantType: TypeImagePullFailed,
		wantDetails: Details{
			DeployID: "dep-9", Image: "registry.example/web:bad", ReasonCode: store.EventReasonImagePullBackoff,
		},
	}, {
		name: "autoscaling fact carries typed counts",
		row: func() store.ServiceEventRow {
			from, to := int32(1), int32(3)
			return store.ServiceEventRow{Key: "fact:scale", Source: store.EventSourceFact, FactType: TypeAutoscalingStarted, FromCount: &from, ToCount: &to}
		}(),
		wantType: TypeAutoscalingStarted,
		wantDetails: func() Details {
			from, to := int32(1), int32(3)
			return Details{FromCount: &from, ToCount: &to}
		}(),
	}, {
		name: "ignored commit fact carries no commit message",
		row: store.ServiceEventRow{
			Key: "fact:commit", Source: store.EventSourceFact, FactType: TypeCommitIgnored,
			CommitID: "abc123", CommitURL: "https://github.com/acme/web/commit/abc123", ReasonCode: store.EventReasonBuildFilter,
		},
		wantType: TypeCommitIgnored,
		wantDetails: Details{
			CommitID: "abc123", CommitURL: "https://github.com/acme/web/commit/abc123", ReasonCode: store.EventReasonBuildFilter,
		},
	}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := view(tc.row, "web")
			if got.Type != tc.wantType {
				t.Errorf("type = %q, want %q", got.Type, tc.wantType)
			}
			if got.ServiceID != "web" {
				t.Errorf("serviceId = %q, want web", got.ServiceID)
			}
			if !ids.WellFormed(got.ID) {
				t.Errorf("id = %q, not a well-formed bex id", got.ID)
			}
			if kind, ok := ids.KindOf(got.ID); !ok || kind != ids.Event {
				t.Errorf("id = %q, want an evt- (Render-compatible) id", got.ID)
			}
			if got.Details.DeployID != tc.wantDetails.DeployID ||
				got.Details.DeployStatus != tc.wantDetails.DeployStatus ||
				got.Details.PreDeployStatus != tc.wantDetails.PreDeployStatus ||
				got.Details.FullDeployStatus != tc.wantDetails.FullDeployStatus ||
				got.Details.FailureReason != tc.wantDetails.FailureReason ||
				got.Details.CancelReason != tc.wantDetails.CancelReason ||
				got.Details.Actor != tc.wantDetails.Actor ||
				got.Details.TriggeredByUser != tc.wantDetails.TriggeredByUser ||
				got.Details.Image != tc.wantDetails.Image ||
				got.Details.CommitID != tc.wantDetails.CommitID ||
				got.Details.CommitURL != tc.wantDetails.CommitURL ||
				got.Details.ReasonCode != tc.wantDetails.ReasonCode ||
				!equalInt32(got.Details.FromCount, tc.wantDetails.FromCount) ||
				!equalInt32(got.Details.ToCount, tc.wantDetails.ToCount) {
				t.Errorf("details = %+v, want %+v", got.Details, tc.wantDetails)
			}
			switch {
			case tc.wantDetails.Trigger == nil && got.Details.Trigger != nil:
				t.Errorf("trigger = %+v, want none (only deploy_started has one)", got.Details.Trigger)
			case tc.wantDetails.Trigger != nil && got.Details.Trigger == nil:
				t.Error("deploy_started must carry Render's trigger object")
			case tc.wantDetails.Trigger != nil && !equalTrigger(*got.Details.Trigger, *tc.wantDetails.Trigger):
				t.Errorf("trigger = %+v, want %+v", *got.Details.Trigger, *tc.wantDetails.Trigger)
			}
		})
	}
}

func equalTrigger(a, b Trigger) bool {
	if (a.User == nil) != (b.User == nil) {
		return false
	}
	if a.User != nil && *a.User != *b.User {
		return false
	}
	a.User, b.User = nil, nil
	return a == b
}

func equalInt32(a, b *int32) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// TestEventIDsAreDerivedNotMinted is the property the cursor and every client's
// dedupe depend on: the same source row is the same event, forever — and two
// different rows never collide.
func TestEventIDsAreDerivedNotMinted(t *testing.T) {
	a := view(store.ServiceEventRow{Key: "dep-1:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted}, "web")
	again := view(store.ServiceEventRow{Key: "dep-1:started", Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted}, "web")
	ended := view(store.ServiceEventRow{Key: "dep-1:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded}, "web")
	if a.ID != again.ID {
		t.Errorf("same row read twice = %s then %s; an event id must be stable", a.ID, again.ID)
	}
	if a.ID == ended.ID {
		t.Errorf("a deploy's start and end share the id %s; they are two events", a.ID)
	}
}

// --- cursor -------------------------------------------------------------------

func TestCursorRoundTrips(t *testing.T) {
	at := now.Add(123 * time.Nanosecond) // nanosecond precision must survive
	c := core.EncodeKeysetCursor(at, "aud-1:")
	got, err := core.DecodeKeysetCursor(c)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.At.Equal(at) || got.Key != "aud-1:" {
		t.Errorf("round-trip = %+v, want at=%s key=aud-1:", got, at)
	}
	if empty, err := core.DecodeKeysetCursor(""); err != nil || !empty.At.IsZero() {
		t.Errorf("empty cursor = %+v (err %v), want the head of the feed", empty, err)
	}
	for _, bad := range []string{"not-base64!!", "YWJj", "MjAyNi0wNy0xMHxrZXk"} { // junk, no separator, unparseable time
		if _, err := core.DecodeKeysetCursor(bad); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("core.DecodeKeysetCursor(%q) = %v, want core.ErrBadRequest (400)", bad, err)
		}
	}
}

// --- List ---------------------------------------------------------------------

func TestGetReturnsIndexedServiceEvent(t *testing.T) {
	eventID := ids.Derive(ids.Event, "dep-1:"+store.EventPhaseStarted)
	st := &fakeStore{lookup: store.ServiceEventLookup{
		Event:     store.ServiceEventRow{Key: "dep-1:" + store.EventPhaseStarted, At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-1", Trigger: store.TriggerAPI},
		ServiceID: "web",
	}}

	got, err := newService(st).Get(context.Background(), eventID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != eventID || got.Type != TypeDeployStarted || got.ServiceID != "web" {
		t.Errorf("Get = %+v, want the indexed deploy_started event", got)
	}
	if st.gotEventWorkspace != core.DefaultTenant || st.gotEventID != eventID {
		t.Errorf("store lookup = workspace %q id %q, want %q / %q", st.gotEventWorkspace, st.gotEventID, core.DefaultTenant, eventID)
	}
}

func TestGetReturnsIndexedPostgresEvent(t *testing.T) {
	eventID := ids.Derive(ids.Event, "aud-pg:")
	st := &fakeStore{lookup: store.ServiceEventLookup{
		Event:     store.ServiceEventRow{Key: "aud-pg:", At: now, Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresCreated, Caller: "user-x"},
		ServiceID: "dpg-1",
	}}

	got, err := newService(st).Get(context.Background(), eventID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != eventID || got.Type != TypePostgresCreated || got.ServiceID != "dpg-1" {
		t.Errorf("Get = %+v, want the indexed postgres_created event", got)
	}
}

// TestGetReturnsIndexedDatastoreConfigEvents is w3/m82 t003's retrieval half:
// the value a datastore configuration effect recorded must come back in details
// under the same evt-… id a delivered webhook carried.
func TestGetReturnsIndexedDatastoreConfigEvents(t *testing.T) {
	enabled := true
	sizeGB := int32(40)
	policy, mode := "noeviction", "journal_snapshot"
	cases := []struct {
		name     string
		row      store.ServiceEventRow
		wantType string
		want     Details
	}{
		{
			name:     "ha status",
			row:      store.ServiceEventRow{Verb: core.AuditVerbPostgresHAChanged, HighAvailabilityEnabled: &enabled},
			wantType: TypePostgresHAStatusChanged,
			want:     Details{HighAvailabilityEnabled: &enabled, User: &core.UserRef{ID: "user-x"}},
		},
		{
			name:     "connection pool",
			row:      store.ServiceEventRow{Verb: core.AuditVerbPostgresPoolerChanged, ConnectionPoolEnabled: &enabled},
			wantType: TypePostgresConnectionPoolEnabledChanged,
			want:     Details{ConnectionPoolEnabled: &enabled, User: &core.UserRef{ID: "user-x"}},
		},
		{
			name:     "disk size",
			row:      store.ServiceEventRow{Verb: core.AuditVerbPostgresDiskSizeChanged, DiskSizeGB: &sizeGB},
			wantType: TypePostgresDiskSizeChanged,
			want:     Details{DiskSizeGB: &sizeGB, User: &core.UserRef{ID: "user-x"}},
		},
		{
			name:     "key value config restart",
			row:      store.ServiceEventRow{Verb: core.AuditVerbKeyValueConfigChanged, MaxmemoryPolicy: &policy, PersistenceMode: &mode},
			wantType: TypeKeyValueConfigRestart,
			want:     Details{MaxmemoryPolicy: &policy, PersistenceMode: &mode},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := tc.row
			row.Key, row.At, row.Source, row.Caller = "aud-cfg:", now, store.EventSourceAudit, "user-x"
			eventID := ids.Derive(ids.Event, row.Key)
			st := &fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: "dpg-1"}}

			got, err := newService(st).Get(context.Background(), eventID)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != eventID || got.Type != tc.wantType || got.ServiceID != "dpg-1" {
				t.Fatalf("Get = %+v, want the indexed %s event", got, tc.wantType)
			}
			if !reflect.DeepEqual(got.Details, tc.want) {
				t.Errorf("details = %+v, want %+v", got.Details, tc.want)
			}
		})
	}
}

// TestGetReturnsObservedDatastoreFactEvents is w3/m82 t004's retrieval half for
// the reconciler-produced side of the vocabulary: an availability edge and a
// backup outcome both arrive as datastore_event_facts rows under
// EventSourceFact, and each must come back under the same evt-… id its webhook
// delivered — including the closed reason code an outage carries.
func TestGetReturnsObservedDatastoreFactEvents(t *testing.T) {
	cases := []struct {
		name     string
		row      store.ServiceEventRow
		service  string
		wantType string
		want     Details
	}{
		{
			name:     "postgres outage",
			row:      store.ServiceEventRow{FactType: TypePostgresUnavailable, ReasonCode: store.EventReasonReadinessFailed},
			service:  "dpg-1",
			wantType: TypePostgresUnavailable,
			want:     Details{ReasonCode: store.EventReasonReadinessFailed},
		},
		{
			name:     "key value recovery",
			row:      store.ServiceEventRow{FactType: TypeKeyValueAvailable},
			service:  "red-1",
			wantType: TypeKeyValueAvailable,
		},
		{
			name:     "backup outcome",
			row:      store.ServiceEventRow{FactType: TypePostgresBackupCompleted},
			service:  "dpg-1",
			wantType: TypePostgresBackupCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := tc.row
			row.Key, row.At, row.Source = "fact:observed:"+tc.service, now, store.EventSourceFact
			eventID := ids.Derive(ids.Event, row.Key)
			st := &fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: tc.service}}

			got, err := newService(st).Get(context.Background(), eventID)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != eventID || got.Type != tc.wantType || got.ServiceID != tc.service {
				t.Fatalf("Get = %+v, want the indexed %s event", got, tc.wantType)
			}
			if !reflect.DeepEqual(got.Details, tc.want) {
				t.Errorf("details = %+v, want %+v", got.Details, tc.want)
			}
		})
	}
}

func TestGetErrorMatrix(t *testing.T) {
	validID := ids.Derive(ids.Event, "missing:")

	t.Run("malformed id", func(t *testing.T) {
		st := &fakeStore{}
		_, err := newService(st).Get(context.Background(), "not-an-event")
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Get malformed id = %v, want core.ErrBadRequest", err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != EventIDInvalidCode {
			t.Errorf("Get malformed code = %v, want %s", err, EventIDInvalidCode)
		}
		if st.gotEventID != "" {
			t.Errorf("malformed id reached store as %q", st.gotEventID)
		}
	})

	t.Run("storeless", func(t *testing.T) {
		_, err := newService(nil).Get(context.Background(), validID)
		if !errors.Is(err, core.ErrEventsUnavailable) {
			t.Errorf("store-less Get = %v, want core.ErrEventsUnavailable", err)
		}
	})

	t.Run("missing is event-scoped not found", func(t *testing.T) {
		st := &fakeStore{lookupErr: store.ErrNotFound}
		_, err := newService(st).Get(context.Background(), validID)
		if !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("missing Get = %v, want core.ErrNotFound", err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != EventNotFoundCode {
			t.Errorf("missing Get code = %v, want %s", err, EventNotFoundCode)
		}
	})

	t.Run("unmapped indexed row stays hidden", func(t *testing.T) {
		st := &fakeStore{lookup: store.ServiceEventLookup{
			Event:     store.ServiceEventRow{Key: "missing:", Source: store.EventSourceAudit, Verb: "unmapped.Verb"},
			ServiceID: "web",
		}}
		_, err := newService(st).Get(context.Background(), validID)
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("unmapped indexed event = %v, want core.ErrNotFound", err)
		}
	})
}

func TestListStoreLess503(t *testing.T) {
	svc := newService(nil, sampleApp("web", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "web", Filter{}); !errors.Is(err, core.ErrEventsUnavailable) {
		t.Errorf("store-less List = %v, want core.ErrEventsUnavailable (503, omitted not faked)", err)
	}
}

func TestListUnknownService404(t *testing.T) {
	svc := newService(&fakeStore{}, sampleApp("web", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "nope", Filter{}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown service = %v, want core.ErrNotFound", err)
	}
}

func TestListHandAppliedAppHasEmptyFeed(t *testing.T) {
	st := &fakeStore{rows: []store.ServiceEventRow{{Key: "aud-1:", Source: store.EventSourceAudit, Verb: "apps.Suspend"}}}
	svc := newService(st, sampleApp("manual", "", ""))
	got, err := svc.List(context.Background(), "manual", Filter{})
	if err != nil || len(got) != 0 {
		t.Errorf("hand-applied app = %+v (err %v), want an empty feed, never another service's rows", got, err)
	}
}

func TestLegacyEnvironmentMovesExposeCanonicalReferencesWithoutRewritingAudit(t *testing.T) {
	from := "env-c185th5c2rvvnhbfiltg"
	to := "env-c185th5c2rvvnhbfilt0"
	st := &fakeStore{rows: []store.ServiceEventRow{
		{Key: "aud-move:", Source: store.EventSourceAudit, Verb: core.AuditVerbEnvironmentServiceMoved, At: now, EnvironmentFrom: &from, EnvironmentTo: &to},
		{Key: "aud-unassign:", Source: store.EventSourceAudit, Verb: core.AuditVerbEnvironmentServiceMoved, At: now, EnvironmentFrom: &to},
	}}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	got, err := svc.List(t.Context(), "web", Filter{})
	if err != nil || len(got) != 2 {
		t.Fatalf("service events: %+v, err=%v", got, err)
	}
	move := got[0].Details
	if move.EnvironmentFrom == nil || *move.EnvironmentFrom != "evm-c185th5c2rvvnhbfiltg" ||
		move.EnvironmentTo == nil || *move.EnvironmentTo != "evm-c185th5c2rvvnhbfilt0" {
		t.Fatalf("move references were not canonical: %+v", move)
	}
	if got[1].Details.EnvironmentTo != nil || got[1].Details.EnvironmentFrom == nil ||
		*got[1].Details.EnvironmentFrom != "evm-c185th5c2rvvnhbfilt0" {
		t.Fatalf("unassignment lost its absent target: %+v", got[1].Details)
	}
	if from != "env-c185th5c2rvvnhbfiltg" || to != "env-c185th5c2rvvnhbfilt0" {
		t.Fatalf("public projection mutated audit identity: from=%q to=%q", from, to)
	}
}

// w8/380: bex accepts a service's name where Render takes only its srv- id.
// The feed listed that name as each event's serviceId, an id no other read
// returns; it now lists the service's own id, as GET /v1/events/{id} does.
func TestListByNameAnswersTheServiceID(t *testing.T) {
	st := &fakeStore{rows: []store.ServiceEventRow{{Key: "aud-1:", Source: store.EventSourceAudit, Verb: "apps.Suspend", At: now}}}
	svc := newService(st, sampleApp("web", "srv-w8380events0000000", "tea-a"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, form := range []string{"srv-w8380events0000000", "web"} {
		got, err := svc.List(t.Context(), form, Filter{})
		if err != nil || len(got) != 1 {
			t.Fatalf("List(%q) = %d events (err %v), want 1", form, len(got), err)
		}
		if got[0].ServiceID != "srv-w8380events0000000" {
			t.Errorf("List(%q) serviceId = %q, want srv-w8380events0000000", form, got[0].ServiceID)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+form+"/events", nil))
		var listed []eventWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &listed); rec.Code != http.StatusOK || err != nil || len(listed) != 1 || listed[0].Event.ServiceID != "srv-w8380events0000000" {
			t.Errorf("GET /v1/services/%s/events = %d %s, want serviceId srv-w8380events0000000", form, rec.Code, rec.Body.String())
		}
	}
}

func TestListAppliesRenderDefaultWindow(t *testing.T) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "web", Filter{}); err != nil {
		t.Fatal(err)
	}
	if want := now.Add(-DefaultWindow); !st.got.Since.Equal(want) {
		t.Errorf("default Since = %s, want %s (Render's now-1h default for this endpoint)", st.got.Since, want)
	}
	// An explicit startTime wins.
	since := now.Add(-48 * time.Hour)
	if _, err := svc.List(context.Background(), "web", Filter{Since: since}); err != nil {
		t.Fatal(err)
	}
	if !st.got.Since.Equal(since) {
		t.Errorf("explicit Since = %s, want %s", st.got.Since, since)
	}
}

// TestListClampsTooWideWindow is w2/m1008 t003: Render documents no range
// limit for events, so a start further back than BEX_MAX_QUERY_HOURS reads
// the latest hours of the window, as a log or metric read does
// (core.CapQueryStart), instead of a 400.
func TestListClampsTooWideWindow(t *testing.T) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	svc.MaxQueryHours = 24
	for _, tc := range []struct {
		name         string
		filter       Filter
		since, until time.Time
	}{
		{"open end", Filter{Since: now.Add(-25 * time.Hour)}, now.Add(-24 * time.Hour), time.Time{}},
		{"60 days back", Filter{Since: now.Add(-60 * 24 * time.Hour)}, now.Add(-24 * time.Hour), time.Time{}},
		{"past end", Filter{Since: now.Add(-60 * time.Hour), Until: now.Add(-10 * time.Hour)}, now.Add(-34 * time.Hour), now.Add(-10 * time.Hour)},
		{"future end", Filter{Since: now.Add(-30 * time.Hour), Until: now.Add(time.Hour)}, now.Add(-24 * time.Hour), now.Add(time.Hour)},
		{"inside the cap", Filter{Since: now.Add(-23 * time.Hour)}, now.Add(-23 * time.Hour), time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.List(context.Background(), "web", tc.filter); err != nil {
				t.Fatalf("List = %v, want the window read", err)
			}
			if !st.got.Since.Equal(tc.since) || !st.got.Until.Equal(tc.until) {
				t.Errorf("window = %s..%s, want %s..%s", st.got.Since, st.got.Until, tc.since, tc.until)
			}
		})
	}
}

// w1/m1201: GraphQL's include reads as Render's dashboard asks for Last
// purged, serviceEvents(serviceId, include, limit: 1): no window, whatever
// BEX_MAX_QUERY_HOURS says, and no Restart, whose deploy Render never opens. A
// startTime beside it is a window again, and type keeps both rules.
func TestGraphQLIncludeReadsTheWholeHistoryWithoutRestarts(t *testing.T) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	svc.MaxQueryHours = 24
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	lastPurged := []string{TypeDeployStarted, TypeEdgeCachePurged, TypeEdgeCacheEnabled}
	list := `"` + strings.Join(lastPurged, `", "`) + `"`
	old := now.Add(-40 * 24 * time.Hour).Format(time.RFC3339)
	for _, tc := range []struct {
		name, args      string
		since           time.Time
		withoutRestarts bool
	}{
		{"include", `include: [` + list + `], limit: 1`, time.Time{}, true},
		{"include with a window", `include: [` + list + `], limit: 1, startTime: "` + old + `"`, now.Add(-24 * time.Hour), true},
		{"type", `type: "` + strings.Join(lastPurged, ",") + `", limit: 1`, now.Add(-DefaultWindow), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
				RequestString: `{ serviceEvents(serviceId: "web", ` + tc.args + `) { type } }`})
			if len(res.Errors) > 0 {
				t.Fatal(res.Errors)
			}
			if !st.got.Since.Equal(tc.since) || st.got.WithoutRestarts != tc.withoutRestarts || st.got.Limit != 1 {
				t.Errorf("read since %s, without restarts %v, limit %d; want %s, %v, 1",
					st.got.Since, st.got.WithoutRestarts, st.got.Limit, tc.since, tc.withoutRestarts)
			}
			if want := pushDown(lastPurged); !slices.Equal(st.got.Verbs, want.Verbs) || !slices.Equal(st.got.Phases, want.Phases) || st.got.EdgeCache != want.EdgeCache {
				t.Errorf("types pushed down = %+v, want %+v", st.got, want)
			}
		})
	}
	for name, args := range map[string]string{
		"unknown type":     `include: ["nope"]`,
		"type and include": `type: "deploy_started", include: ["deploy_started"]`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
			RequestString: `{ serviceEvents(serviceId: "web", ` + args + `) { type } }`})
		if len(res.Errors) == 0 {
			t.Errorf("%s: answered, want a refusal", name)
		}
	}
}

// TestListNamesTheServicesOwningWorkspace pins what the store needs to keep a
// stranger out of this feed: the tenant that OWNS the service. (The scoping rule
// itself lives in the store's one query — see store.serviceEventsQuery — so that
// a future reader of `target` inherits it instead of having to remember it.)
func TestListNamesTheServicesOwningWorkspace(t *testing.T) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "web", Filter{}); err != nil {
		t.Fatal(err)
	}
	if st.gotOwner != "tea-a" {
		t.Errorf("owner workspace = %q, want the App's tenant (tea-a) — the store scopes audit rows to it", st.gotOwner)
	}
	// The unfiltered query asks for every verb the vocabulary names and both deploy
	// transitions, so nothing the feed can render is left behind in SQL.
	if len(st.got.Verbs) != len(eventTypes) || len(st.got.Phases) != 2 {
		t.Errorf("unfiltered push-down = %d verbs / %d phases, want %d / 2", len(st.got.Verbs), len(st.got.Phases), len(eventTypes))
	}
}

// TestTypeFilterIsPushedDown is the property a paging client depends on: the type
// filter runs in SQL, BEFORE the LIMIT. Filtering the result in Go afterwards
// would return short — sometimes empty — pages, and an empty page is exactly how
// a cursor client is told the feed has ended, so it would stop early and miss
// every older matching event.
func TestTypeFilterIsPushedDown(t *testing.T) {
	cases := []struct {
		eventType  string
		wantVerbs  []string
		wantPhases []string
	}{
		{TypeDeployStarted, nil, []string{store.EventPhaseStarted}},
		{TypeDeployEnded, nil, []string{store.EventPhaseEnded}},
		{TypeSuspenderAdded, []string{"apps.Suspend"}, nil},
		{TypeCommandsChanged, []string{"apps.SetCommands"}, nil},
		{TypeDockerfilePathChanged, []string{"apps.SetDockerfilePath"}, nil},
		{TypeSourceChanged, []string{"apps.SetRegistryCredential", "apps.SetSource", "apps.SetSourceAndRegistryCredential"}, nil},
		// One type, four verbs — all must reach the query, or an env-var delete (or
		// a blueprint seed) would silently vanish from an env_vars_changed filter.
		{TypeEnvVarsChanged, []string{"secrets.DeleteEnvVar", "secrets.SeedEnvVars", "secrets.SetEnvVar", "secrets.SetEnvVars"}, nil},
		{TypeServiceEnvironmentChanged, []string{"secrets.DeleteSecretFile", "secrets.PatchEnvironment", "secrets.SetSecretFile", "secrets.SetSecretFiles"}, nil},
		// An unknown type asks the store for nothing at all: an empty feed, not a
		// page of zero items a client can't tell from the end of the feed.
		{"no_such_type", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.eventType, func(t *testing.T) {
			st := &fakeStore{}
			svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
			if _, err := svc.List(context.Background(), "web", Filter{Types: []string{tc.eventType}}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(st.got.Verbs, tc.wantVerbs) {
				t.Errorf("verbs pushed down = %v, want %v", st.got.Verbs, tc.wantVerbs)
			}
			if !slices.Equal(st.got.Phases, tc.wantPhases) {
				t.Errorf("phases pushed down = %v, want %v", st.got.Phases, tc.wantPhases)
			}
		})
	}
}

// TestAutoDeployTypeFilterIsPushedDown verifies that the three auto-deploy event
// types push their SQL discrimination (auto_deploy_enabled = true/false/IS NULL)
// down into store.ServiceEventFilter.AutoDeploy rather than filtering in Go
// after the LIMIT — the same short-page hazard as the other type filters.
func TestAutoDeployTypeFilterIsPushedDown(t *testing.T) {
	cases := []struct {
		eventType      string
		wantAutoFilter store.AutoDeployFilter
	}{
		// Each type must push a distinct SQL predicate.
		{TypeAutoDeployEnabled, store.AutoDeployFilterEnabled},
		{TypeAutoDeployDisabled, store.AutoDeployFilterDisabled},
		{TypeAutoDeployChanged, store.AutoDeployFilterChanged},
	}
	for _, tc := range cases {
		t.Run(tc.eventType, func(t *testing.T) {
			st := &fakeStore{}
			svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
			if _, err := svc.List(context.Background(), "web", Filter{Types: []string{tc.eventType}}); err != nil {
				t.Fatal(err)
			}
			// The verb must be SetAutoDeploy — all three discriminate within the same verb.
			if !slices.Equal(st.got.Verbs, []string{"apps.SetAutoDeploy"}) {
				t.Errorf("verbs pushed down = %v, want [apps.SetAutoDeploy]", st.got.Verbs)
			}
			if st.got.AutoDeploy != tc.wantAutoFilter {
				t.Errorf("AutoDeploy filter = %v, want %v — filter runs in SQL before LIMIT, not in Go after", st.got.AutoDeploy, tc.wantAutoFilter)
			}
		})
	}
	// Unfiltered (type="") must carry AutoDeployFilterNone so all SetAutoDeploy
	// rows appear in the feed regardless of their auto_deploy_enabled value.
	t.Run("unfiltered passes all auto-deploy rows", func(t *testing.T) {
		st := &fakeStore{}
		svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
		if _, err := svc.List(context.Background(), "web", Filter{}); err != nil {
			t.Fatal(err)
		}
		if st.got.AutoDeploy != store.AutoDeployFilterNone {
			t.Errorf("unfiltered AutoDeploy = %v, want AutoDeployFilterNone (no constraint)", st.got.AutoDeploy)
		}
	})
}

// TestMultiTypeFilterIsTheUnionPushedDown is w1/m165's regression: Render's
// type filter takes several types at once (REST `?type=a,b`, MCP list_events'
// eventTypes array), and bex's filter held exactly one. The union must reach
// the store as SQL sets — a Go-side union after the LIMIT would page short.
func TestMultiTypeFilterIsTheUnionPushedDown(t *testing.T) {
	cases := []struct {
		name       string
		types      []string
		wantVerbs  []string
		wantPhases []string
		wantFacts  []string
		wantAuto   store.AutoDeployFilter
	}{
		// suspender_added is the owner's audit row and a platform hold's fact
		// (w5/m776).
		{"one source each", []string{TypeDeployEnded, TypeSuspenderAdded, TypeServerFailed},
			[]string{"apps.Suspend"}, []string{store.EventPhaseEnded}, []string{TypeSuspenderAdded, TypeServerFailed}, store.AutoDeployFilterNone},
		{"both deploy phases", []string{TypeDeployStarted, TypeDeployEnded},
			nil, []string{store.EventPhaseStarted, store.EventPhaseEnded}, nil, store.AutoDeployFilterNone},
		// Two auto-deploy sub-types share one verb: the verb appears once and the
		// SQL discrimination is the OR of both sub-types, not the last one seen.
		{"two auto-deploy sub-types", []string{TypeAutoDeployEnabled, TypeAutoDeployDisabled},
			[]string{"apps.SetAutoDeploy"}, nil, nil, store.AutoDeployFilterEnabled | store.AutoDeployFilterDisabled},
		{"auto-deploy plus another verb", []string{TypeAutoDeployEnabled, TypeSuspenderAdded},
			[]string{"apps.SetAutoDeploy", "apps.Suspend"}, nil, []string{TypeSuspenderAdded}, store.AutoDeployFilterEnabled},
		{"a repeated type is asked for once", []string{TypeSuspenderAdded, TypeSuspenderAdded},
			[]string{"apps.Suspend"}, nil, []string{TypeSuspenderAdded}, store.AutoDeployFilterNone},
		// Validation is the single-type filter's: an unknown type contributes
		// nothing, so it neither widens the query nor voids its known siblings.
		{"unknown beside a known type", []string{"no_such_type", TypeDeployEnded},
			nil, []string{store.EventPhaseEnded}, nil, store.AutoDeployFilterNone},
		{"only unknown types is an empty feed", []string{"no_such_type", "also_not_a_type"},
			nil, nil, nil, store.AutoDeployFilterNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &fakeStore{}
			svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
			if _, err := svc.List(context.Background(), "web", Filter{Types: tc.types}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(st.got.Verbs, tc.wantVerbs) {
				t.Errorf("verbs = %v, want %v", st.got.Verbs, tc.wantVerbs)
			}
			if !slices.Equal(st.got.Phases, tc.wantPhases) {
				t.Errorf("phases = %v, want %v", st.got.Phases, tc.wantPhases)
			}
			if !slices.Equal(st.got.FactTypes, tc.wantFacts) {
				t.Errorf("fact types = %v, want %v", st.got.FactTypes, tc.wantFacts)
			}
			if st.got.AutoDeploy != tc.wantAuto {
				t.Errorf("AutoDeploy = %v, want %v", st.got.AutoDeploy, tc.wantAuto)
			}
		})
	}
}

// TestFilterOfReadsRendersCommaWire pins the one translator's reading of the
// `type` wire: comma-separated on REST/GraphQL, an array on MCP, the same set.
func TestFilterOfReadsRendersCommaWire(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"absent", nil, nil},
		{"one type", []string{TypeDeployEnded}, []string{TypeDeployEnded}},
		{"comma list", []string{"deploy_ended,server_failed"}, []string{TypeDeployEnded, TypeServerFailed}},
		{"array entries", []string{TypeDeployEnded, TypeServerFailed}, []string{TypeDeployEnded, TypeServerFailed}},
		{"array and comma forms agree", []string{"deploy_ended,server_failed", "deploy_ended"}, []string{TypeDeployEnded, TypeServerFailed}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := FilterOf(typeArg, tc.in, nil, nil, "", 0)
			if err != nil || !slices.Equal(f.Types, tc.want) {
				t.Errorf("FilterOf(%q).Types = %q, %v; want %q", tc.in, f.Types, err, tc.want)
			}
		})
	}
}

// TestFilterOfRefusesWhatRESTRefuses is w2/m1008 t002/t003 at the one
// translator: what REST's request gate refuses is a 400 here too, so GraphQL
// and MCP, which do not pass that gate, cannot answer an empty list or the
// default window for it.
func TestFilterOfRefusesWhatRESTRefuses(t *testing.T) {
	str := func(s string) *string { return &s }
	t0, t1 := "2026-07-01T00:00:00Z", "2026-07-02T00:00:00Z"
	for _, tc := range []struct {
		name         string
		types        []string
		start, end   *string
		limit        int
		refusal      string
		wantSince    string
		wantNilTypes bool
	}{
		{name: "nothing", wantNilTypes: true},
		{name: "Render type bex serves", types: []string{TypeDeployEnded}},
		{name: "Render type bex does not emit", types: []string{"maintenance_started"}},
		{name: "bex type outside Render's enum", types: []string{TypeEdgeCacheEnabled, TypeEnvVarsChanged}},
		// Render's sentence repeats a type only when it is made of an id's
		// characters or is the feed's own (w6/422).
		{name: "unknown type", types: []string{"not_a_type"}, refusal: "event type is invalid"},
		{name: "unknown type of an id's characters", types: []string{"bogus"}, refusal: "event type is invalid: bogus"},
		{name: "unknown type in a comma list", types: []string{"deploy_ended,deploy_failed,bogus"}, refusal: "event type is invalid"},
		{name: "a datastore type the service feed has no home for", types: []string{TypePostgresCreated}, refusal: "event type is invalid"},
		{name: "empty type", types: []string{""}, refusal: "event type is invalid: "},
		{name: "blank type", types: []string{"  "}, refusal: "event type is invalid"},
		{name: "padded types", types: []string{" deploy_ended , server_failed "}, refusal: "event type is invalid"},
		{name: "a type in another case", types: []string{"DEPLOY_ENDED"}, refusal: "event type is invalid"},
		{name: "empty type beside a known one", types: []string{"", TypeDeployEnded}, refusal: "event type is invalid: "},
		{name: "stray comma", types: []string{"deploy_ended,"}, refusal: "event type is invalid: "},
		{name: "malformed start", start: str("yesterday"), refusal: "invalid filter parameter: could not parse input yesterday for field startTime"},
		{name: "empty end", end: str(""), refusal: "invalid filter parameter: could not parse input  for field endTime"},
		{name: "malformed start and end", start: str("x"), end: str(""), refusal: "invalid filter parameter: could not parse input x for field startTime"},
		// A window that ends before it starts holds no event (w6/m1173).
		{name: "inverted", start: str(t1), end: str(t0), wantSince: t1},
		{name: "one instant", start: str(t0), end: str(t0), wantSince: t0},
		{name: "limit 101", limit: 101, refusal: "invalid limit: too large"},
		{name: "limit -1", limit: -1, refusal: "invalid limit: negative"},
		{name: "limit 100", limit: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := FilterOf(typeArg, tc.types, tc.start, tc.end, "", tc.limit)
			if tc.refusal != "" {
				if !errors.Is(err, core.ErrBadRequest) || strings.TrimPrefix(err.Error(), "bad request: ") != tc.refusal {
					t.Fatalf("FilterOf = %+v, %v; want a 400 %q", f, err, tc.refusal)
				}
				return
			}
			if err != nil {
				t.Fatalf("FilterOf = %v, want it accepted", err)
			}
			if tc.wantSince != "" && f.Since.Format(time.RFC3339) != tc.wantSince {
				t.Errorf("Since = %s, want %s", f.Since, tc.wantSince)
			}
			if want := cmp.Or(tc.limit, core.DefaultPageLimit); f.Limit != want {
				t.Errorf("Limit = %d, want %d", f.Limit, want)
			}
		})
	}
}

// w5/m580 t001: GET /v1/services/{id}/events honors both comma-separated and
// repeated ?type= parameters instead of dropping keys after the first.
func TestRESTListEventsTypeFilterMultiValue(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
	}{
		{"comma-separated", "type=deploy_ended,server_failed"},
		{"repeated", "type=deploy_ended&type=server_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &fakeStore{}
			svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/services/srv-1/events?"+tc.query, nil)
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET events?%s = %d %s", tc.query, rec.Code, rec.Body.String())
			}
			if !slices.Contains(st.got.Phases, "ended") || !slices.Contains(st.got.FactTypes, TypeServerFailed) {
				t.Fatalf("store filter = %+v, want both deploy ended phase and server_failed fact type", st.got)
			}
		})
	}
}

// TestScheduledCronRunReachesTheFeed is w4/m118's behavioral regression, at the
// level the bug actually bit: what the service asks the store for, and what
// comes back.
//
// Live on 2026-09-19 an every-minute cron's first scheduled run failed after
// 10m 54s of crash-loop backoff. Recent Runs said Failed with a duration,
// webhooks fired, push said "Cron run failed" — and Activity showed only the
// two deploy events, because the unfiltered feed never asked for either cron
// fact type and a filtered one fell through to the intent verbs.
func TestScheduledCronRunReachesTheFeed(t *testing.T) {
	// The unfiltered feed must ask for both cron fact types. Nothing else in
	// this test can pass if it does not: the rows are never fetched.
	st := &fakeStore{}
	svc := newService(st, sampleApp("cron", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "cron", Filter{}); err != nil {
		t.Fatal(err)
	}
	for _, ft := range []string{TypeCronJobRunStarted, TypeCronJobRunEnded} {
		if !slices.Contains(st.got.FactTypes, ft) {
			t.Fatalf("unfiltered feed did not ask for %s: %v", ft, st.got.FactTypes)
		}
	}

	// A scheduled run leaves a started and an ended fact — no audit row at all,
	// because nobody pressed anything. Both must surface, and the ended one
	// must carry the terminal status: "it ran" without "it failed" is the
	// difference between a feed you can act on and one you cannot.
	st = &fakeStore{rows: []store.ServiceEventRow{{
		Key: "cron:srv-1:run-a:started", At: now, Source: store.EventSourceFact,
		FactType: TypeCronJobRunStarted,
	}, {
		Key: "cron:srv-1:run-a:ended", At: now, Source: store.EventSourceFact,
		FactType: TypeCronJobRunEnded, FactStatus: "failed",
	}}}
	svc = newService(st, sampleApp("cron", "srv-1", "tea-a"))
	out, err := svc.List(context.Background(), "cron", Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("feed returned %d events, want the run's start and end", len(out))
	}
	if out[0].Type != TypeCronJobRunStarted {
		t.Errorf("first event = %q, want %q", out[0].Type, TypeCronJobRunStarted)
	}
	if out[1].Type != TypeCronJobRunEnded {
		t.Errorf("second event = %q, want %q", out[1].Type, TypeCronJobRunEnded)
	}
	if got := out[1].Details.Status; got != "failed" {
		t.Errorf("ended event status = %q, want failed", got)
	}

	// Filtering by either type asks for that fact type and nothing else — no
	// fallback to the intent verbs, which is what made the filter useless.
	for _, ft := range []string{TypeCronJobRunStarted, TypeCronJobRunEnded} {
		st := &fakeStore{}
		svc := newService(st, sampleApp("cron", "srv-1", "tea-a"))
		if _, err := svc.List(context.Background(), "cron", Filter{Types: []string{ft}}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(st.got.FactTypes, []string{ft}) {
			t.Errorf("%s filter pushed fact types %v, want exactly [%s]", ft, st.got.FactTypes, ft)
		}
		if len(st.got.Verbs) != 0 {
			t.Errorf("%s filter fell back to intent verbs %v", ft, st.got.Verbs)
		}
	}
}

// TestManualCronRunIsNotCountedTwice is the other half of w4/m118: the run a
// person triggers is the SAME run the reconciler records a fact for
// (recordCronRunFacts does not special-case how a run was requested), so the
// feed must not also carry the intent verb. One press, one row.
func TestManualCronRunIsNotCountedTwice(t *testing.T) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("cron", "srv-1", "tea-a"))
	if _, err := svc.List(context.Background(), "cron", Filter{}); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"apps.TriggerCronRun", "apps.CancelCronRun", "apps.CancelCurrentCronRun"} {
		if slices.Contains(st.got.Verbs, verb) {
			t.Errorf("unfiltered feed still queries intent verb %q — every manual run would appear twice", verb)
		}
	}
}

// TestDeployTriggerNamesTheCauseItActuallyHad pins w4/100 and w4/104 together:
// the events feed and the deploys list must name one deploy's trigger the same
// way, and neither may claim a cause that did not happen.
//
// Live on 2026-09-19 the same deploy read "Config Change" in the Deploys tab and
// "Environment updated" in Events (a Settings command edit, where no environment
// value changed), and a deploy-hook POST read "Deploy Hook" in Deploys and
// "Manual deploy" in Events (a CI system hitting a secret URL — nobody clicked).
// w4/100's half is a dashboard relabel; this is the backend half it rests on.
func TestDeployTriggerNamesTheCauseItActuallyHad(t *testing.T) {
	for _, tc := range []struct {
		trigger string
		want    Trigger
	}{
		// A config change is an env/secret-file/env-group write: Render's
		// envUpdated. A settings save is settings_change and claims no
		// environment change (w8/m135), so like api it sets no flag.
		{store.TriggerConfigChange, Trigger{EnvUpdated: true}},
		{store.TriggerSettingsChange, Trigger{}},
		// Manual is now exclusively the dashboard trigger (w4/413): on
		// Render an API-key deploy reads trigger "api", manual false, so the
		// api cause sets no flag. The exactly-one-flag guard below therefore
		// exempts it; every other cause still sets exactly one.
		{store.TriggerAPI, Trigger{}},
		{store.TriggerManual, Trigger{Manual: true}},
		{store.TriggerDeployHook, Trigger{DeployHook: true}},
		{store.TriggerCreate, Trigger{FirstBuild: true}},
		{store.TriggerRollback, Trigger{Rollback: true}},
		// The deploy a resume opens (w3/m643): Render's trigger object has no
		// flag for a resume, so none is set and only its user names the cause.
		{store.TriggerServiceResumed, Trigger{}},
	} {
		t.Run(tc.trigger, func(t *testing.T) {
			ev := view(store.ServiceEventRow{
				Key: "dep-x:started", Source: store.EventSourceDeploy,
				Phase: store.EventPhaseStarted, DeployID: "dep-x", Trigger: tc.trigger,
			}, "srv-1")
			got := ev.Details.Trigger
			if got == nil {
				t.Fatalf("%s produced no trigger object", tc.trigger)
			}
			if *got != tc.want {
				t.Errorf("trigger = %+v, want %+v", *got, tc.want)
			}
			// The object documents its flags as mutually exclusive: two true
			// flags would just relocate the false statement rather than fix it.
			set := 0
			for _, flag := range []bool{got.FirstBuild, got.EnvUpdated, got.Manual, got.DeployedByRender, got.ClearCache, got.Rollback, got.DeployHook} {
				if flag {
					set++
				}
			}
			wantSet := 1
			if tc.trigger == store.TriggerAPI || tc.trigger == store.TriggerSettingsChange || tc.trigger == store.TriggerServiceResumed {
				wantSet = 0 // Render's api record sets no manual flag (w4/413)
			}
			if set != wantSet {
				t.Errorf("%s set %d flags, want %d: %+v", tc.trigger, set, wantSet, *got)
			}
		})
	}
}

// w4/621 + w36/m834 t004: a deploy event's details carry no image when the
// deploy was built from source (recorded DeployRepo, CommitID, or cluster-internal
// built image), while a historical image deploy keeps its image even after the
// service switches to Git.
func TestDeployEventImageOnlyForImageServices(t *testing.T) {
	const rawBuilt = "zot.bex-registry.svc:5000/ws/ws-svc:gen-1@sha256:abc"
	const pubBuilt = "ws/ws-svc:gen-1@sha256:abc"
	const extImg = "docker.io/traefik/whoami:v1.10"
	repo := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/bex"}}
	image := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Image: extImg}}
	linked := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{BuildSource: &appv1alpha1.BuildSourceLink{Name: "bds-1"}}}
	cases := []struct {
		name      string
		app       *appv1alpha1.App
		row       store.ServiceEventRow
		wantImage bool
	}{
		{"repo service, commit on the row", repo, store.ServiceEventRow{Image: rawBuilt, CommitID: "abc123"}, false},
		{"repo service, commit-less internal rollback row", repo, store.ServiceEventRow{Image: rawBuilt}, false},
		{"service on a build source, commit-less build on the row", linked, store.ServiceEventRow{Image: rawBuilt}, false},
		{"service on an image build source", linked, store.ServiceEventRow{Image: extImg}, true},
		{"repo service, recorded DeployRepo on the row", repo, store.ServiceEventRow{Image: extImg, DeployRepo: "https://github.com/bex-co/bex"}, false},
		{"service gone, commit on the row", nil, store.ServiceEventRow{Image: rawBuilt, CommitID: "abc123"}, false},
		{"image service", image, store.ServiceEventRow{Image: extImg}, true},
		{"historical image deploy after service switched to git", repo, store.ServiceEventRow{Image: extImg}, true},
		{"recorded git deploy after service switched to image", image, store.ServiceEventRow{Image: rawBuilt, DeployRepo: "https://github.com/bex-co/bex"}, false},
	}
	for _, c := range cases {
		for _, typ := range []string{TypeDeployStarted, TypeDeployEnded} {
			ev := Event{Type: typ, Details: Details{Image: store.PublicImageRef(c.row.Image), CommitID: c.row.CommitID}}
			withoutGitImage(&ev, c.row, c.app)
			if got := ev.Details.Image != ""; got != c.wantImage {
				t.Errorf("%s %s: image present = %v, want %v", typ, c.name, got, c.wantImage)
			}
		}
	}
	// Another event's image is a different fact: image_pull_failed's
	// imageURL, which Render requires, survives on a repo service.
	pullRow := store.ServiceEventRow{Image: rawBuilt, CommitID: "abc123"}
	pull := Event{Type: TypeImagePullFailed, Details: Details{Image: pubBuilt, CommitID: "abc123"}}
	withoutGitImage(&pull, pullRow, repo)
	if pull.Details.Image != pubBuilt {
		t.Errorf("image_pull_failed lost its image: %+v", pull.Details)
	}
}
