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

package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type enforcementCapture struct {
	entries   map[string]store.BillingEnforcement
	rowWrites []bool
}

func enforcementKey(kind, name string) string { return kind + "/" + name }

func (s *enforcementCapture) EnsureBillingEnforcement(_ context.Context, e store.BillingEnforcement) (store.BillingEnforcement, error) {
	if prior, ok := s.entries[enforcementKey(e.ResourceKind, e.ResourceName)]; ok {
		return prior, nil
	}
	e.EnforcedAt = time.Date(2026, 7, 28, 0, 0, 0, 0, time.UTC)
	s.entries[enforcementKey(e.ResourceKind, e.ResourceName)] = e
	return e, nil
}

func (s *enforcementCapture) ListActiveBillingEnforcements(_ context.Context, workspaceID string) ([]store.BillingEnforcement, error) {
	var out []store.BillingEnforcement
	for _, e := range s.entries {
		if e.WorkspaceID == workspaceID && e.RecoveredAt == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *enforcementCapture) MarkBillingEnforcementRecovered(_ context.Context, workspaceID, kind, name string, at time.Time) error {
	e := s.entries[enforcementKey(kind, name)]
	if e.WorkspaceID == workspaceID {
		e.RecoveredAt = &at
		s.entries[enforcementKey(kind, name)] = e
	}
	return nil
}

func (s *enforcementCapture) SetAppSuspended(_ context.Context, _ string, suspended bool) error {
	s.rowWrites = append(s.rowWrites, suspended)
	return nil
}

func TestKubernetesEnforcerPreservesDataAndOnlyRecoversOwnedIntent(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	labels := map[string]string{core.LabelTenant: "tea-a"}
	managedLabels := map[string]string{core.LabelTenant: "tea-a", store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-running"}
	objects := []client.Object{
		// App CRs live in their own per-tenant namespace (ADR043); Database/KeyValue stay in the shared "apps" namespace.
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "running", Namespace: "tea-a", Labels: managedLabels}},
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "user-suspended", Namespace: "tea-a", Labels: labels}, Spec: appv1alpha1.AppSpec{Suspended: true}},
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "static", Namespace: "tea-a", Labels: labels}, Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite}},
		&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "apps", Labels: labels}},
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "cache", Namespace: "apps", Labels: labels}, Spec: appv1alpha1.KeyValueSpec{Suspended: true}},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	capture := &enforcementCapture{entries: map[string]store.BillingEnforcement{}}
	enforcer := &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", Clock: func() time.Time {
		return time.Date(2026, 7, 28, 1, 0, 0, 0, time.UTC)
	}}
	state := store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 4}
	if err := enforcer.Enforce(ctx, state); err != nil {
		t.Fatalf("enforce: %v", err)
	}

	assertApp := func(name string, suspended bool, marker string) *appv1alpha1.App {
		t.Helper()
		var got appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: name}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Suspended != suspended || got.Annotations[BillingEnforcementAnnotation] != marker {
			t.Fatalf("App %s suspended=%v marker=%q", name, got.Spec.Suspended, got.Annotations[BillingEnforcementAnnotation])
		}
		return &got
	}
	running := assertApp("running", true, "tea-a:4")
	// A suspension is a set of holds (w5/m776): the owner's mark-less
	// suspension is stamped down as the owner's and dunning's stacks beside
	// it, so a later platform lift cannot release it while overdue.
	legacy := assertApp("user-suspended", true, "tea-a:4")
	if legacy.Annotations[appv1alpha1.AnnotationUserSuspended] == "" {
		t.Fatalf("user-suspended acquired no owner hold to survive dunning's recovery")
	}
	assertApp("static", false, "")
	var db appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: "db"}, &db); err != nil {
		t.Fatal(err)
	}
	if !db.Spec.Suspended || db.Annotations[BillingEnforcementAnnotation] != "tea-a:4" {
		t.Fatalf("Database not reversibly suspended: %+v", db.Spec)
	}
	var kv appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: "cache"}, &kv); err != nil {
		t.Fatal(err)
	}
	if kv.Annotations[BillingEnforcementAnnotation] != "" {
		t.Fatalf("pre-suspended KeyValue acquired marker %q", kv.Annotations[BillingEnforcementAnnotation])
	}
	if len(capture.entries) != 3 {
		t.Fatalf("markers = %d, want running App + user-suspended App + Database", len(capture.entries))
	}

	// An independent operator replaces the App marker. Recovery must release its
	// database row but preserve the operator's suspended intent.
	base := running.DeepCopy()
	running.Annotations[BillingEnforcementAnnotation] = "operator-owned"
	if err := cl.Patch(ctx, running, client.MergeFrom(base)); err != nil {
		t.Fatal(err)
	}
	if err := enforcer.Recover(ctx, store.BillingLifecycle{WorkspaceID: "tea-a"}); err != nil {
		t.Fatalf("recover: %v", err)
	}
	assertApp("running", true, "operator-owned")
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: "db"}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Suspended || db.Annotations[BillingEnforcementAnnotation] != "" {
		t.Fatalf("owned Database recovery = suspended %v marker %q", db.Spec.Suspended, db.Annotations[BillingEnforcementAnnotation])
	}
	if len(capture.rowWrites) != 1 || !capture.rowWrites[0] {
		t.Fatalf("managed App row writes = %v; replaced marker must not resume row", capture.rowWrites)
	}
}

// factCapture is enforcementCapture with the production store's event-fact
// writer, which records the billing suspender the enforcer adds and lifts.
type factCapture struct {
	*enforcementCapture
	facts []store.ServiceEventFact
}

func (s *factCapture) InsertServiceEventFact(_ context.Context, f store.ServiceEventFact) (bool, error) {
	s.facts = append(s.facts, f)
	return true, nil
}

// w5/m776: a user who suspends a service the enforcer suspended keeps it
// suspended after the enforcer's recovery lifts its own hold, and each
// billing hold the enforcer adds or lifts is one suspender event.
func TestRecoveryLeavesTheUsersSuspension(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	labels := map[string]string{core.LabelTenant: "tea-a", store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Labels: labels}},
	).Build()
	capture := &factCapture{enforcementCapture: &enforcementCapture{entries: map[string]store.BillingEnforcement{}}}
	enforcer := &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", Clock: func() time.Time {
		return time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	}}
	if err := enforcer.Enforce(ctx, store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 1}); err != nil {
		t.Fatal(err)
	}
	var app appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	// The user suspends it too.
	base := app.DeepCopy()
	app.HoldSuspension(appv1alpha1.AnnotationUserSuspended, "2026-12-04T02:00:00Z", time.Now())
	if err := cl.Patch(ctx, &app, client.MergeFrom(base)); err != nil {
		t.Fatal(err)
	}
	if err := enforcer.Recover(ctx, store.BillingLifecycle{WorkspaceID: "tea-a"}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	if !app.Spec.Suspended || app.Annotations[BillingEnforcementAnnotation] != "" || !app.UserSuspended() {
		t.Fatalf("recovery left suspended=%v %v, want suspended by the user alone", app.Spec.Suspended, app.Annotations)
	}
	if want := []bool{true, true}; len(capture.rowWrites) != 2 || capture.rowWrites[1] != want[1] {
		t.Fatalf("row writes = %v, want the recovery to keep the row suspended", capture.rowWrites)
	}
	var got []string
	for _, f := range capture.facts {
		got = append(got, string(f.Type)+":"+f.ReasonCode)
	}
	if want := []string{"suspender_added:billing", "suspender_removed:billing"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("facts = %v, want %v", got, want)
	}
}

// w37/m977: dunning that lands while a user's Resume rolls its deploy ends
// that rollout, as the user's Suspend does: the resume's marks go, so the
// operator parks the service and the control plane cancels the deploy, and no
// resume build or instance runs while the workspace is held. The user's hold
// stays beside billing, and the feed logs it back, keyed by the resume's
// release, after the billing suspender_added.
func TestEnforceEndsAResumeInFlight(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	labels := map[string]string{core.LabelTenant: "tea-a", store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"}
	resuming := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Labels: labels, Annotations: map[string]string{
			appv1alpha1.AnnotationUserSuspended:           "2026-12-04T00:00:00Z",
			appv1alpha1.AnnotationReleaseGeneration:       "7",
			appv1alpha1.AnnotationResumeReleaseGeneration: "7",
		}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Suspended: true},
	}
	if !resuming.ResumeRolling() {
		t.Fatal("fixture: the resume does not roll")
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(resuming).Build()
	capture := &factCapture{enforcementCapture: &enforcementCapture{entries: map[string]store.BillingEnforcement{}}}
	enforcer := &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", Clock: func() time.Time {
		return time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	}}
	if err := enforcer.Enforce(ctx, store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 1}); err != nil {
		t.Fatal(err)
	}
	var app appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	if app.ResumeRolling() || app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] != "" || !app.Spec.Suspended {
		t.Fatalf("after dunning: suspended %v, annotations %v; want the resume ended", app.Spec.Suspended, app.Annotations)
	}
	if got := core.AppSuspenders(&app); len(got) != 2 || got[0] != core.SuspenderBilling || got[1] != core.SuspenderUser {
		t.Fatalf("suspenders = %v, want [billing user]", got)
	}
	var got []string
	for _, f := range capture.facts {
		got = append(got, string(f.Type)+":"+f.ReasonCode)
	}
	if want := []string{"suspender_added:billing", "suspender_added:user"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("facts = %v, want %v", got, want)
	}
	if key := capture.facts[1].SourceKey; !strings.HasSuffix(key, ":resume-7") {
		t.Fatalf("the user's fact is keyed %q, want the resume's release", key)
	}

	// A dunning hold a rolling resume is to lift once live (the workspace
	// paid before recovery ran) applies again under the same marker: it is
	// placed again, which ends that resume.
	base := app.DeepCopy()
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "8"
	app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "8"
	app.Annotations[appv1alpha1.AnnotationResumeLifts] = BillingEnforcementAnnotation
	if err := cl.Patch(ctx, &app, client.MergeFrom(base)); err != nil {
		t.Fatal(err)
	}
	if err := enforcer.Enforce(ctx, store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	if app.ResumeRolling() || app.ResumeLifts() != nil || app.Annotations[BillingEnforcementAnnotation] == "" {
		t.Fatalf("after dunning again: annotations %v, want the resume ended and dunning in place", app.Annotations)
	}
	if n := len(capture.facts); n != 3 || capture.facts[2].ReasonCode != core.SuspenderUser {
		t.Fatalf("facts = %+v, want the user's hold logged back once more", capture.facts)
	}
}

// TestEnforceRefusesOpsWorkspace is the ADR088 §4 suspension guard: dunning
// enforcement against the pinned ops workspace fails with the stable
// OPS_WORKSPACE_PROTECTED code (409-class conflict) BEFORE touching any CR,
// while an ordinary workspace — and an unset pin — enforce exactly as before.
// Recover stays allowed for the ops workspace (un-suspending is always safe).
func TestEnforceRefusesOpsWorkspace(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	build := func(opsID string) (*KubernetesEnforcer, client.Client, *enforcementCapture) {
		labels := map[string]string{core.LabelTenant: "tea-ops"}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "grafana-adjacent", Namespace: "tea-ops", Labels: labels}},
		).Build()
		capture := &enforcementCapture{entries: map[string]store.BillingEnforcement{}}
		return &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", OpsWorkspaceID: opsID}, cl, capture
	}
	state := store.BillingLifecycle{WorkspaceID: "tea-ops", TransitionVersion: 1}

	// Pinned: refused with the coded error, no CR mutated, no marker written.
	enforcer, cl, capture := build("tea-ops")
	err := enforcer.Enforce(ctx, state)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.CodeOpsWorkspaceProtected {
		t.Fatalf("want code %s, got %v", core.CodeOpsWorkspaceProtected, err)
	}
	var app appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-ops", Name: "grafana-adjacent"}, &app); err != nil {
		t.Fatal(err)
	}
	if app.Spec.Suspended || len(capture.entries) != 0 {
		t.Fatalf("refused enforcement still acted: suspended=%v markers=%d", app.Spec.Suspended, len(capture.entries))
	}
	// Recovery of the pinned workspace stays allowed.
	if err := enforcer.Recover(ctx, state); err != nil {
		t.Fatalf("recover of the ops workspace must stay allowed: %v", err)
	}

	// Pin naming another workspace, and unset pin: enforcement proceeds.
	for _, opsID := range []string{"tea-other", ""} {
		enforcer, cl, _ := build(opsID)
		if err := enforcer.Enforce(ctx, state); err != nil {
			t.Fatalf("pin %q must not block enforcement of tea-ops: %v", opsID, err)
		}
		var got appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-ops", Name: "grafana-adjacent"}, &got); err != nil {
			t.Fatal(err)
		}
		if !got.Spec.Suspended {
			t.Fatalf("pin %q: enforcement did not suspend", opsID)
		}
	}
}

// TestEnforceStacksDunningBesideExistingHolds is the hold-set half of w5/m776
// the add path missed: a suspension is a set of holds, so dunning enforcement
// adds its hold beside one it did not create — its owner's, a platform's, or
// a legacy mark-less one it stamps down first — instead of leaving the
// service unmarked. Without the mark, suspenders hides the billing holder and
// the next platform lift (a month's turn, a card) releases the service into
// the overdue workspace until the next dunning pass. Datastores keep the
// single-boolean skip: with no second mark to stack, recovery would resume a
// suspension its owner still holds.
func TestEnforceStacksDunningBesideExistingHolds(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	labels := map[string]string{core.LabelTenant: "tea-a"}
	web := func(name string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a", Labels: labels},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService},
		}
	}
	suspend := func(a *appv1alpha1.App, marks map[string]string) *appv1alpha1.App {
		a.Spec.Suspended = true
		a.Annotations = marks
		return a
	}
	stamp := "2026-12-04T02:00:00Z"
	legacy := suspend(web("legacy"), nil)
	user := suspend(web("user"), map[string]string{appv1alpha1.AnnotationUserSuspended: stamp})
	combo := suspend(web("combo"), map[string]string{
		appv1alpha1.AnnotationUserSuspended: stamp,
		core.AnnotFreeHoursSuspended:        "2026-12",
	})
	platformOnly := suspend(web("platform-only"), map[string]string{core.AnnotFreeHoursSuspended: "2026-12"})
	dunning := suspend(web("dunning"), map[string]string{BillingEnforcementAnnotation: "tea-a:4"})
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		web("running"), legacy, user, combo, platformOnly, dunning,
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "cache", Namespace: "apps", Labels: labels}, Spec: appv1alpha1.KeyValueSpec{Suspended: true}},
	).Build()
	capture := &enforcementCapture{entries: map[string]store.BillingEnforcement{
		// The dunning hold is already recorded: re-enforcement is a no-op.
		"service/dunning": {WorkspaceID: "tea-a", ResourceKind: store.ResourceKindService, ResourceName: "dunning", MarkerID: "tea-a:4"},
	}}
	enforcer := &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", Clock: func() time.Time {
		return time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	}}
	if err := enforcer.Enforce(ctx, store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 4}); err != nil {
		t.Fatalf("enforce: %v", err)
	}

	type want struct {
		marks    map[string]string // marks besides dunning that must survive
		user     bool              // UserSuspended after enforcement
		suspends []string          // core.AppSuspenders after enforcement
		branched string            // coverage flag for the branch this row proves
	}
	cases := []struct {
		name string
		want want
	}{
		{"running", want{marks: nil, user: false, suspends: []string{"billing"}, branched: "running"}},
		{"legacy", want{marks: nil, user: true, suspends: []string{"billing", "user"}, branched: "legacy-stamped"}},
		{"user", want{marks: map[string]string{appv1alpha1.AnnotationUserSuspended: stamp}, user: true, suspends: []string{"billing", "user"}, branched: "user-kept"}},
		{"combo", want{marks: map[string]string{
			appv1alpha1.AnnotationUserSuspended: stamp,
			core.AnnotFreeHoursSuspended:        "2026-12",
		}, user: true, suspends: []string{"billing", "user"}, branched: "combo-kept"}},
		{"platform-only", want{marks: map[string]string{core.AnnotFreeHoursSuspended: "2026-12"}, user: false, suspends: []string{"billing"}, branched: "platform-kept"}},
		{"dunning", want{marks: nil, user: false, suspends: []string{"billing"}, branched: "already-noop"}},
	}
	hit := map[string]bool{}
	count := len(cases)
	for _, tc := range cases {
		var got appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: tc.name}, &got); err != nil {
			t.Fatal(err)
		}
		hit[tc.want.branched] = true
		if !got.Spec.Suspended {
			t.Errorf("%s: suspended=%v, want still suspended", tc.name, got.Spec.Suspended)
		}
		if got.Annotations[BillingEnforcementAnnotation] != "tea-a:4" {
			t.Errorf("%s: dunning mark=%q, want tea-a:4 stacked beside the holds it found", tc.name, got.Annotations[BillingEnforcementAnnotation])
		}
		for k, v := range tc.want.marks {
			if got.Annotations[k] != v {
				t.Errorf("%s: mark %s=%q, want %q preserved", tc.name, k, got.Annotations[k], v)
			}
		}
		if tc.name == "legacy" && got.Annotations[appv1alpha1.AnnotationUserSuspended] == "" {
			t.Errorf("legacy: the owner's hold was not stamped down before the platform hold landed")
		}
		if got.UserSuspended() != tc.want.user {
			t.Errorf("%s: UserSuspended=%v, want %v", tc.name, got.UserSuspended(), tc.want.user)
		}
		if suspends := core.AppSuspenders(&got); len(suspends) != len(tc.want.suspends) || suspends[0] != tc.want.suspends[0] ||
			(len(suspends) > 1 && suspends[1] != tc.want.suspends[1]) {
			t.Errorf("%s: suspenders=%v, want %v: every holder shows on every surface", tc.name, suspends, tc.want.suspends)
		}
	}
	if len(hit) != count {
		t.Fatalf("covered %d of %d branches %v", len(hit), count, hit)
	}
	for _, kind := range []string{"service/running", "service/legacy", "service/user", "service/combo", "service/platform-only"} {
		if e, ok := capture.entries[kind]; !ok || e.MarkerID != "tea-a:4" {
			t.Errorf("entry %s = %+v, want the enforcement recorded for recovery", kind, e)
		}
	}
	var kv appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: "cache"}, &kv); err != nil {
		t.Fatal(err)
	}
	hit["datastore-skip"] = true
	if kv.Annotations[BillingEnforcementAnnotation] != "" {
		t.Errorf("datastore: dunning mark=%q, want the single-boolean skip preserved", kv.Annotations[BillingEnforcementAnnotation])
	}
	if _, ok := capture.entries["key_value/cache"]; ok {
		t.Errorf("datastore: enforcement recorded, want no entry for a suspension its owner holds")
	}

	// The leak itself: the platform-only service's month turns while the
	// workspace is still overdue. Only the month's hold lifts; dunning keeps
	// it down.
	var held appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "platform-only"}, &held); err != nil {
		t.Fatal(err)
	}
	if held.SuspensionHeldWithout(core.AnnotFreeHoursSuspended) != true {
		t.Fatalf("platform-only: SuspensionHeldWithout(free-hours)=false, the month's turn would run it while overdue")
	}
	held.LiftSuspension(core.AnnotFreeHoursSuspended)
	if !held.Spec.Suspended {
		t.Fatalf("platform-only: the month's turn resumed it while dunning still holds")
	}
	if suspends := core.AppSuspenders(&held); len(suspends) != 1 || suspends[0] != core.SuspenderBilling {
		t.Fatalf("platform-only: suspenders=%v after the turn, want [billing]", suspends)
	}
}

// A datastore's suspension is a set of platform holds, as an App's is:
// recovering dunning's hold resumes the database only when no other hold
// (the free-plan expiry's, storage-full's) remains, and lifts only its own
// mark either way.
func TestRecoveryKeepsAnotherDatastoreHold(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	labels := map[string]string{core.LabelTenant: "tea-a"}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "expired", Namespace: "apps", Labels: labels}},
		&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "full", Namespace: "apps", Labels: labels}},
	).Build()
	capture := &enforcementCapture{entries: map[string]store.BillingEnforcement{}}
	enforcer := &KubernetesEnforcer{Client: cl, Store: capture, Namespace: "apps", Clock: func() time.Time {
		return time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	}}
	if err := enforcer.Enforce(ctx, store.BillingLifecycle{WorkspaceID: "tea-a", TransitionVersion: 1}); err != nil {
		t.Fatal(err)
	}
	// The free-plan expiry and the storage-full operator land their holds
	// beside dunning's.
	for name, mark := range map[string]string{
		"expired": core.AnnotFreeExpirySuspended,
		"full":    appv1alpha1.AnnotationStorageFullSuspended,
	} {
		var db appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: name}, &db); err != nil {
			t.Fatal(err)
		}
		base := db.DeepCopy()
		db.Annotations[mark] = "hold"
		if err := cl.Patch(ctx, &db, client.MergeFrom(base)); err != nil {
			t.Fatal(err)
		}
	}
	if err := enforcer.Recover(ctx, store.BillingLifecycle{WorkspaceID: "tea-a"}); err != nil {
		t.Fatal(err)
	}
	for name, mark := range map[string]string{
		"expired": core.AnnotFreeExpirySuspended,
		"full":    appv1alpha1.AnnotationStorageFullSuspended,
	} {
		var db appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: name}, &db); err != nil {
			t.Fatal(err)
		}
		if !db.Spec.Suspended {
			t.Errorf("%s: recovery resumed a database %s still suspends", name, mark)
		}
		if db.Annotations[BillingEnforcementAnnotation] != "" {
			t.Errorf("%s: recovery left its own mark %q", name, db.Annotations[BillingEnforcementAnnotation])
		}
		if db.Annotations[mark] == "" {
			t.Errorf("%s: recovery dropped the other hold's mark", name)
		}
	}
}
