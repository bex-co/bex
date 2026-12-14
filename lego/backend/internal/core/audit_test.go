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
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeAuditSink records every event handed to it — the acceptance seam t001
// asked for ("unit-verifiable with a fake sink").
type fakeAuditSink struct {
	mu     sync.Mutex
	events []AuditEvent
}

func (f *fakeAuditSink) Record(_ context.Context, ev AuditEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, ev)
	return nil
}

func (f *fakeAuditSink) len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.events)
}

func TestServiceLifecycleAuditRecordsTheKeysCreatorForEvents(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}
	for _, tc := range []struct {
		name  string
		keys  KeyCreatorResolver
		actor string
	}{
		{"recorded creator", keyCreators{creators: map[string]string{"key-a": "person-a"}}, "person-a"},
		{"no recorded creator", keyCreators{creators: map[string]string{"key-a": ""}}, ""},
		{"lookup failed", keyCreators{err: errors.New("creator lookup unavailable")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink := &fakeAuditSink{}
			base := &Base{Audit: sink, KeyCreators: tc.keys}
			ctx := keyContext("key-a")
			for _, verb := range []string{AuditVerbSuspend, AuditVerbResume, AuditVerbAppsRestart, AuditVerbDeploysRestart} {
				base.RecordAppConfigChanged(ctx, app, verb)
			}
			base.RecordDiskSnapshotRestored(ctx, app, "dsk-example", nil)
			db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-example", Namespace: "default"}}
			base.RecordDatabaseHighAvailabilityChanged(ctx, db, true)
			base.RecordDatabaseBackupStarted(ctx, db, "exp-example")
			if sink.len() != 7 {
				t.Fatalf("recorded %d audit events, want 7", sink.len())
			}
			for _, ev := range sink.events {
				if ev.Caller != "key-a" || ev.ServiceEventActor != tc.actor {
					t.Errorf("%s caller = %q, service actor = %q, want key-a and %q", ev.Verb, ev.Caller, ev.ServiceEventActor, tc.actor)
				}
			}
			if got := sink.events[6].ExportID; got != "exp-example" {
				t.Errorf("backup started ExportID = %q, want exp-example", got)
			}
		})
	}
}

// batchAuditSink is an AuditBatchSink that keeps each RecordAll as one batch.
type batchAuditSink struct {
	fakeAuditSink
	batches [][]AuditEvent
}

func (f *batchAuditSink) RecordAll(_ context.Context, evs []AuditEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batches = append(f.batches, evs)
	return nil
}

// w9/088: a plan change that turned the edge cache hands its plan row and its
// toggle row to the sink in one RecordAll, so neither lands without the other;
// one that left the cache as it was records the plan row alone.
func TestPlanChangeAndItsEdgeCacheToggleLandTogether(t *testing.T) {
	sink := &batchAuditSink{}
	b := &Base{Audit: sink}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}
	b.RecordPlanChanged(context.Background(), app, "starter", "free", new(false))
	if len(sink.batches) != 1 || sink.len() != 0 {
		t.Fatalf("batches %d, single records %d, want one batch and none alone", len(sink.batches), sink.len())
	}
	batch := sink.batches[0]
	if len(batch) != 2 || batch[0].Verb != AuditVerbSetPlan || batch[1].Verb != AuditVerbSetPlanEdgeCache ||
		batch[1].EdgeCacheEnabledTo == nil || *batch[1].EdgeCacheEnabledTo || batch[0].Target != batch[1].Target {
		t.Fatalf("batch = %+v, want the plan row and its edge-cache-off toggle on one target", batch)
	}

	b.RecordPlanChanged(context.Background(), app, "starter", "standard", nil)
	if len(sink.batches) != 1 || sink.len() != 1 || sink.events[0].Verb != AuditVerbSetPlan {
		t.Fatalf("a plan change that left the cache recorded %+v beside %d batches", sink.events, len(sink.batches))
	}
}

// failingAuditSink always errors — proves a sink outage never fails the verb.
type failingAuditSink struct{}

func (failingAuditSink) Record(context.Context, AuditEvent) error {
	return errors.New("sink unreachable")
}

// suspendLikeVerb stands in for a feature verb (e.g. apps.Service.Suspend):
// its whole body is the one Authorize call every verb makes, so callerVerb
// resolves to this function's own name — the case the inventory sweep (t004)
// depends on for every real write verb in the codebase.
func suspendLikeVerb(ctx context.Context, b *Base) error {
	return b.Authorize(ctx, RelCanOperate)
}

// deleteWorkspaceLikeVerb stands in for a verb that calls AuthorizeOn directly
// against a named object (workspaces.Service.Delete's shape) — the
// cross-tenant-capable entry point.
func deleteWorkspaceLikeVerb(ctx context.Context, b *Base, object string) error {
	return b.AuthorizeOn(ctx, RelCanManage, object)
}

// listLikeVerb stands in for a workspace-wide read verb (apps.Service.List's
// shape): an ALLOWED read relation must never reach the sink; a DENIED one
// must (w4/m20/t001).
func listLikeVerb(ctx context.Context, b *Base) error {
	return b.Authorize(ctx, RelCanView)
}

// getAppLikeVerb stands in for a resource-scoped read verb
// (apps.Service.Get's AuthorizeApp-family shape): same allowed/denied split
// as listLikeVerb, but with a Target recorded on denial.
func getAppLikeVerb(ctx context.Context, b *Base, service string) error {
	return b.AuthorizeOnTarget(ctx, RelCanView, DefaultWorkspace, ServiceTarget(service))
}

// scaleLikeVerb stands in for a SERVICE-SCOPED write verb (apps.Service.Scale's
// shape, w3/m7): it names the resource it acts on, which is what makes its audit
// row attributable to one service — and therefore what makes the events feed a
// view rather than a second write path.
func scaleLikeVerb(ctx context.Context, b *Base, service string) error {
	return b.AuthorizeOnTarget(ctx, RelCanOperate, DefaultWorkspace, ServiceTarget(service))
}

func resendWebhookLikeVerb(ctx context.Context, b *Base, endpointID, attemptID string) error {
	return b.AuthorizeTarget(ctx, RelCanManage, WebhookAttemptTarget(endpointID, attemptID))
}

func TestAuthorizeTargetUsesActingWorkspaceAndRecordsOpaqueTarget(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	if err := resendWebhookLikeVerb(ctx, b, "whk-endpoint", "whd-source"); err != nil {
		t.Fatalf("resendWebhookLikeVerb: %v", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want 1", sink.len())
	}
	ev := sink.events[0]
	if ev.Verb != "core.resendWebhookLikeVerb" || ev.Resource != DefaultWorkspace || ev.Target != "webhook_attempt:whk-endpoint/whd-source" {
		t.Fatalf("audit event = %+v", ev)
	}
	if ev.Caller != "user-1" || ev.Outcome != AuditAllowed {
		t.Fatalf("audit actor/outcome = %+v", ev)
	}
}

// TestAuditTargetNamesTheResourceActedOn is w3/m7's write side: AuthorizeOnTarget
// records WHICH service a verb changed (Resource stays the workspace it was
// authorized against — the two are different questions), it resolves the verb
// name from the same frame depth Authorize does, and a plain Authorize still
// records no target at all.
func TestAuditTargetNamesTheResourceActedOn(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	if err := scaleLikeVerb(ctx, b, "web"); err != nil {
		t.Fatalf("scaleLikeVerb: %v", err)
	}
	if err := suspendLikeVerb(ctx, b); err != nil { // a workspace-wide verb, for contrast
		t.Fatalf("suspendLikeVerb: %v", err)
	}
	if sink.len() != 2 {
		t.Fatalf("got %d events, want 2", sink.len())
	}
	targeted, untargeted := sink.events[0], sink.events[1]
	if targeted.Target != "service:web" {
		t.Errorf("Target = %q, want %q — the events feed keys on this", targeted.Target, "service:web")
	}
	if targeted.Resource != DefaultWorkspace {
		t.Errorf("Resource = %q, want the workspace the verb was authorized against (%q)", targeted.Resource, DefaultWorkspace)
	}
	// The frame skip must be identical on both entry points, or the verb name
	// silently becomes "Base.AuthorizeOnTarget" and every event type goes unmapped.
	if targeted.Verb != "core.scaleLikeVerb" {
		t.Errorf("Verb = %q, want %q", targeted.Verb, "core.scaleLikeVerb")
	}
	if untargeted.Target != "" {
		t.Errorf("a workspace-wide verb recorded Target = %q, want empty", untargeted.Target)
	}
}

// TestAuditTargetRecordsDeniedAttempts pins the property internal/events relies
// on to keep a stranger out of a service's feed: a DENIED authorize still writes
// a targeted row (that is the audit log's job), so the feed — not the writer —
// must be what filters it out (store.ListServiceEvents: allowed-only,
// workspace-scoped).
func TestAuditTargetRecordsDeniedAttempts(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeDenyChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "stranger", Method: "oauth2"})

	if err := scaleLikeVerb(ctx, b, "victim"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("denied verb = %v, want ErrForbidden", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want 1 (a denial is recorded, not swallowed)", sink.len())
	}
	if ev := sink.events[0]; ev.Outcome != AuditDenied || ev.Target != "service:victim" {
		t.Errorf("denied event = %+v, want outcome=denied target=service:victim", ev)
	}
}

func TestAuditRecordsWriteVerbSuccessWithResolvedVerbName(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	if err := suspendLikeVerb(ctx, b); err != nil {
		t.Fatalf("suspendLikeVerb: %v", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want exactly 1", sink.len())
	}
	ev := sink.events[0]
	if ev.Outcome != AuditAllowed {
		t.Errorf("Outcome = %q, want %q", ev.Outcome, AuditAllowed)
	}
	if ev.Caller != "user-1" || ev.CallerMethod != "oauth2" {
		t.Errorf("Caller/CallerMethod = %q/%q, want user-1/oauth2", ev.Caller, ev.CallerMethod)
	}
	if ev.Verb != "core.suspendLikeVerb" {
		t.Errorf("Verb = %q, want %q", ev.Verb, "core.suspendLikeVerb")
	}
	if ev.Resource != DefaultWorkspace {
		t.Errorf("Resource = %q, want %q", ev.Resource, DefaultWorkspace)
	}
	if ev.At.IsZero() {
		t.Error("At must be set")
	}
}

func TestAuditRecordsDenialOnCrossTenantAuthorizeOn(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeDenyChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	err := deleteWorkspaceLikeVerb(ctx, b, WorkspaceObject("tea-other"))
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want exactly 1", sink.len())
	}
	ev := sink.events[0]
	if ev.Outcome != AuditDenied {
		t.Errorf("Outcome = %q, want %q", ev.Outcome, AuditDenied)
	}
	if ev.Resource != "workspace:tea-other" {
		t.Errorf("Resource = %q, want workspace:tea-other", ev.Resource)
	}
	if ev.Verb != "core.deleteWorkspaceLikeVerb" {
		t.Errorf("Verb = %q, want core.deleteWorkspaceLikeVerb", ev.Verb)
	}
}

// TestAuditSkipsAllowedReadRelations pins the volume-driven half of
// w4/m20/t001: a successful read (list, get, metrics, …) never reaches the
// sink, regardless of entry point (plain Authorize or the AuthorizeApp-family
// AuthorizeTarget) — the read traffic that made recording every read
// prohibitive in the first place.
func TestAuditSkipsAllowedReadRelations(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	if err := listLikeVerb(ctx, b); err != nil {
		t.Fatalf("listLikeVerb: %v", err)
	}
	if err := getAppLikeVerb(ctx, b, "web"); err != nil {
		t.Fatalf("getAppLikeVerb: %v", err)
	}
	if sink.len() != 0 {
		t.Fatalf("got %d events for allowed reads, want 0", sink.len())
	}
}

// TestAuditRecordsDeniedReadRelations closes the w4/m10 cut (w4/m20/t001): a
// DENIED read is security-relevant (someone probed a resource they can't
// see) and now reaches the sink exactly like a denied write — for BOTH
// entry-point shapes, workspace-wide (Authorize/AuthorizeOn) and
// resource-scoped (the AuthorizeApp family via AuthorizeTarget, which also
// records a Target — the same split write-verb recording already uses).
func TestAuditRecordsDeniedReadRelations(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeDenyChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	if err := listLikeVerb(ctx, b); !errors.Is(err, ErrForbidden) {
		t.Fatalf("listLikeVerb err = %v, want ErrForbidden", err)
	}
	if err := getAppLikeVerb(ctx, b, "web"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("getAppLikeVerb err = %v, want ErrForbidden", err)
	}
	if sink.len() != 2 {
		t.Fatalf("got %d events for denied reads, want 2", sink.len())
	}
	workspaceWide, scoped := sink.events[0], sink.events[1]
	if workspaceWide.Outcome != AuditDenied || workspaceWide.Target != "" {
		t.Errorf("workspace-wide denied read = %+v, want outcome=denied target=\"\"", workspaceWide)
	}
	if scoped.Outcome != AuditDenied || scoped.Target != "service:web" {
		t.Errorf("scoped denied read = %+v, want outcome=denied target=service:web", scoped)
	}
}

// TestAuditRecordsDeniedReadOnCrossTenantAuthorizeOn: the AuthorizeOn entry
// point (workspace-scoped read verbs like environments.List) records a denied
// read exactly like Authorize/AuthorizeTarget do — no entry-point split
// (t001's second open question).
func TestAuditRecordsDeniedReadOnCrossTenantAuthorizeOn(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeDenyChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	err := b.AuthorizeOn(ctx, RelCanView, WorkspaceObject("tea-other"))
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want exactly 1", sink.len())
	}
	if ev := sink.events[0]; ev.Outcome != AuditDenied || ev.Resource != "workspace:tea-other" {
		t.Errorf("event = %+v, want outcome=denied resource=workspace:tea-other", ev)
	}
}

func TestAuditNilSinkIsNoop(t *testing.T) {
	b := &Base{Authz: &fakeAllowChecker{}} // Audit left nil — store-off mode
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})
	if err := suspendLikeVerb(ctx, b); err != nil {
		t.Fatalf("suspendLikeVerb: %v", err)
	}
	// No assertion beyond "did not panic/block" — NoopAuditSink is exercised.
}

func TestAuditSinkFailureNeverFailsTheVerb(t *testing.T) {
	b := &Base{Authz: &fakeAllowChecker{}, Audit: failingAuditSink{}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})
	if err := suspendLikeVerb(ctx, b); err != nil {
		t.Fatalf("suspendLikeVerb: %v — a failing audit sink must not fail the verb", err)
	}
}

// fakeDenyChecker denies everything — the counterpart to fakeAllowChecker.
type fakeDenyChecker struct{}

func (fakeDenyChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// helperVerbService stands in for a feature service whose exported verb
// (Suspend) delegates to shared UNEXPORTED helper methods before reaching an
// authorize entry point — apps.Service's post-w2/m30 shape (Suspend →
// setSuspended → writeThroughStore → AuthorizeTarget). callerVerb must walk
// past the helpers and record the VERB, or every consolidated verb collapses
// into one meaningless helper name and vanishes from the events feed's and
// outbound webhooks' verb-keyed vocabularies (found live by w3/m11/t008).
type helperVerbService struct{ base *Base }

func (s *helperVerbService) Suspend(ctx context.Context, service string) error {
	return s.setSuspended(ctx, service)
}

func (s *helperVerbService) setSuspended(ctx context.Context, service string) error {
	return s.writeThroughStore(ctx, service)
}

func (s *helperVerbService) writeThroughStore(ctx context.Context, service string) error {
	return s.base.AuthorizeOnTarget(ctx, RelCanOperate, DefaultWorkspace, ServiceTarget(service))
}

func TestCallerVerbWalksPastUnexportedHelperMethods(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"})

	svc := &helperVerbService{base: b}
	if err := svc.Suspend(ctx, "web"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if sink.len() != 1 {
		t.Fatalf("got %d events, want 1", sink.len())
	}
	if got := sink.events[0].Verb; got != "core.Suspend" {
		t.Errorf("Verb = %q, want %q — helper frames must not be recorded as the verb", got, "core.Suspend")
	}

	// A plain unexported FUNCTION is a terminal caller (the stand-in-verb
	// shape above), never walked past — the two shapes must coexist.
	if err := scaleLikeVerb(ctx, b, "web"); err != nil {
		t.Fatalf("scaleLikeVerb: %v", err)
	}
	if got := sink.events[1].Verb; got != "core.scaleLikeVerb" {
		t.Errorf("Verb = %q, want %q — plain functions are terminal", got, "core.scaleLikeVerb")
	}
}

// TestCanManageBillingIsAuditedWrite pins can_manage_billing into the write
// audit tier (w1/m60). The billing verbs it gates (Checkout, Portal and the
// pipeline spend limit) are management actions, so a billing check must leave
// an audit trail — allowed and denied — exactly as the admin-only can_manage
// it replaced did. Dropping it from writeRelations (so a denied billing check
// leaves no trail) turns this red.
func TestCanManageBillingIsAuditedWrite(t *testing.T) {
	if !writeRelations[RelCanManageBilling] {
		t.Error("RelCanManageBilling missing from writeRelations — a billing management check must be audited (allowed and denied)")
	}
	if !auditsDenial(RelCanManageBilling) {
		t.Error("auditsDenial(RelCanManageBilling) = false — a denied billing check would leave no audit trail")
	}
	if readRelations[RelCanManageBilling] {
		t.Error("RelCanManageBilling is in readRelations — billing management is a write, not a read")
	}
}

// TestRoleScopedReadRelationsAreAuditedReads pins the read relations a role
// table row added into the read tier: can_view_billing (w9/m620, Render's
// "View billing details") and can_view_activity (w9/m621, "View service
// events" and "View service metrics"). An allowed read records nothing, and a
// refused one (a Viewer's billing read, a Billing member's events read)
// records its denial, as every read relation's does.
func TestRoleScopedReadRelationsAreAuditedReads(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "session"})
	for relation, verb := range map[string]string{
		RelCanViewBilling:  "billing.Status",
		RelCanViewActivity: "events.List",
	} {
		if writeRelations[relation] {
			t.Errorf("%s is in writeRelations — every allowed read would write an audit row", relation)
		}
		if !readRelations[relation] {
			t.Errorf("%s missing from readRelations — a refused read would leave no audit trail", relation)
		}
		allowed := &fakeAuditSink{}
		b := &Base{Authz: &fakeAllowChecker{}, Audit: allowed}
		if err := b.authorizeAndRecord(ctx, relation, DefaultWorkspace, "", verb, nil, true, nil); err != nil {
			t.Fatalf("%s allowed: %v", relation, err)
		}
		if allowed.len() != 0 {
			t.Errorf("an allowed %s read recorded %+v, want nothing", relation, allowed.events)
		}
		denied := &fakeAuditSink{}
		b = &Base{Authz: fakeDenyChecker{}, Audit: denied}
		if err := b.authorizeAndRecord(ctx, relation, DefaultWorkspace, "", verb, nil, true, nil); err == nil {
			t.Fatalf("%s: a denying checker allowed", relation)
		}
		if denied.len() != 1 || denied.events[0].Outcome != AuditDenied || denied.events[0].Relation != relation {
			t.Errorf("a refused %s read recorded %+v, want one denied row", relation, denied.events)
		}
	}
}

// w4/m321: a verb gated by a write relation that changes nothing (an admin or
// operator read) records its denials only, as a read relation does; a
// mutation through the same relation still records its success.
func TestReadVerbsGatedByAWriteRelationRecordDenialsOnly(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "session"})
	for verb, relation := range map[string]string{
		"audit.List":          RelCanManage,
		"members.ListInvites": RelCanManage,
		"agentsessions.Wait":  RelCanOperate,
		"sshkeys.List":        RelCanManageSSHKeys,
		// w4/683: the repository environment reads authorize can_create.
		"agentsessions.RepoEnvironments":      RelCanCreate,
		"agentsessions.RepoEnvironmentBuilds": RelCanCreate,
		"agentsessions.RepoEnvironmentBuild":  RelCanCreate,
	} {
		allowed := &fakeAuditSink{}
		b := &Base{Authz: &fakeAllowChecker{}, Audit: allowed}
		if err := b.authorizeAndRecord(ctx, relation, DefaultWorkspace, "", verb, nil, true, nil); err != nil {
			t.Fatalf("%s allowed: %v", verb, err)
		}
		if allowed.len() != 0 {
			t.Errorf("%s allowed recorded %+v, want nothing", verb, allowed.events)
		}
		denied := &fakeAuditSink{}
		b = &Base{Authz: fakeDenyChecker{}, Audit: denied}
		if err := b.authorizeAndRecord(ctx, relation, DefaultWorkspace, "", verb, nil, true, nil); err == nil {
			t.Fatalf("%s: a denying checker allowed", verb)
		}
		if denied.len() != 1 || denied.events[0].Outcome != AuditDenied || denied.events[0].Verb != verb {
			t.Errorf("%s denied recorded %+v, want one denied row", verb, denied.events)
		}
	}
	for verb, relation := range map[string]string{"members.Invite": RelCanManage, "apps.Create": RelCanCreate, "apps.PlanBlueprint": RelCanCreate} {
		sink := &fakeAuditSink{}
		b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
		if err := b.authorizeAndRecord(ctx, relation, DefaultWorkspace, "", verb, nil, true, nil); err != nil {
			t.Fatal(err)
		}
		if sink.len() != 1 || sink.events[0].Outcome != AuditAllowed {
			t.Errorf("mutation %s recorded %+v, want its allowed row", verb, sink.events)
		}
	}
}

// readVerbs are callerVerb names: each must still name an exported method on
// its feature package's *Service, or a rename silently starts recording the
// read again.
func TestReadVerbsNameServiceMethods(t *testing.T) {
	methods := map[string]map[string]bool{}
	for verb := range readVerbs {
		pkg, method, ok := strings.Cut(verb, ".")
		if !ok {
			t.Errorf("read verb %q is not <pkg>.<Method>", verb)
			continue
		}
		if methods[pkg] == nil {
			methods[pkg] = map[string]bool{}
			fset := token.NewFileSet()
			pkgs, err := parser.ParseDir(fset, filepath.Join("..", pkg), nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", pkg, err)
			}
			for _, p := range pkgs {
				for _, file := range p.Files {
					for _, decl := range file.Decls {
						if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil && len(fn.Recv.List) > 0 {
							if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
								if ident, ok := star.X.(*ast.Ident); ok && ident.Name == "Service" {
									methods[pkg][fn.Name.Name] = true
								}
							}
						}
					}
				}
			}
		}
		if !methods[pkg][method] {
			t.Errorf("read verb %q names no *Service method in %s", verb, pkg)
		}
	}
}
