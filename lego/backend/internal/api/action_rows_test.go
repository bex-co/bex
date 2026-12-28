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
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// composedCase is one service behind a server wired as cmd/api wires it.
type composedCase struct {
	srv *Server
	ctx context.Context
}

// actionStore is the control plane's record of one service: its protection
// and its deploys. Any other call of a verb under test panics and names it.
type actionStore struct {
	apps.IntentStore
	protected string
	deploys   []store.Deploy
	listErr   error
}

// deployStore is the same record as deploys reads it. It opens every deploy
// asked of it.
type deployStore struct {
	deploys.DeployStore
	record *actionStore
}

func (s deployStore) ListDeploys(ctx context.Context, appID string, f store.DeployFilter) ([]store.Deploy, error) {
	return s.record.ListDeploys(ctx, appID, f)
}

func (deployStore) CreateDeploy(_ context.Context, appID, trigger, image string, generation int64, _ store.CommitInfo, _ string, _ ...bool) (store.Deploy, error) {
	return store.Deploy{ID: "dep-new", AppID: appID, Trigger: trigger, Image: image, Generation: generation, Status: store.DeployCreated}, nil
}

func (s deployStore) CreateRestartDeploy(ctx context.Context, appID, image string, generation int64, commit store.CommitInfo, by string) (store.Deploy, error) {
	return s.CreateDeploy(ctx, appID, store.TriggerRestart, image, generation, commit, by)
}

func (deployStore) SetAppSuspended(context.Context, string, bool) error { return nil }

func (*actionStore) SetAppSuspended(context.Context, string, bool) error { return nil }

func (s *actionStore) GetAppProtectedStatus(context.Context, string) (string, error) {
	return s.protected, nil
}

func (s *actionStore) ListDeploys(_ context.Context, _ string, f store.DeployFilter) ([]store.Deploy, error) {
	var out []store.Deploy
	for _, d := range s.deploys {
		if len(f.Statuses) == 0 || slices.Contains(f.Statuses, d.Status) {
			out = append(out, d)
		}
	}
	return out, s.listErr
}

type composedState struct {
	name    string
	types   []string
	app     func(*appv1alpha1.App)
	base    func(*core.Base)
	store   func(*actionStore)
	objects []client.Object
}

func newComposedCase(typ string, st composedState) composedCase {
	id := ids.New(ids.Service)
	a := releasedWeb("tea-a", id)
	a.Spec.Type, a.Status.ServedTier = typ, a.Spec.Tier
	if typ == appv1alpha1.TypeCronJob {
		a.Spec.Schedule = "0 * * * *"
	}
	if st.app != nil {
		st.app(a)
	}
	record := &actionStore{protected: core.ProtectedStatusUnprotected, deploys: []store.Deploy{{
		ID: "dep-live", AppID: id, Status: store.DeployLive, Image: a.Spec.Image, ResolvedImage: "registry.test/web@sha256:3", Generation: 3,
	}}}
	if st.store != nil {
		st.store(record)
	}
	base := &core.Base{Namespace: "default", Workspace: fixedWorkspaceResolver{tenant: "tea-a"}, Authz: allowAllChecker{},
		Client: fakeClient(append(st.objects, a)...)}
	if st.base != nil {
		st.base(base)
	}
	srv := NewServer(base, Deps{Store: record, DeployStore: deployStore{record: record}, JobStore: &conformJobStore{jobs: map[string]store.Job{}},
		ShellTicketSecret: []byte("test-shell-ticket-secret-32bytes!"), ShellWSURL: "wss://ssh.bex.co/shell"})
	return composedCase{srv: srv, ctx: core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})}
}

// composedStates start from a live, paid service in a workspace that pays its
// bills, whose caller is an Admin.
func composedStates() []composedState {
	web, cron := []string{appv1alpha1.TypeWebService}, []string{appv1alpha1.TypeCronJob}
	each := []string{appv1alpha1.TypeWebService, appv1alpha1.TypeCronJob}
	all := coretest.Each[*appv1alpha1.App]
	unreleased := func(a *appv1alpha1.App) { a.Status.ActiveRevision, a.Status.Image = "", "" }
	unmanaged := func(a *appv1alpha1.App) {
		delete(a.Labels, core.LabelAppID)
		delete(a.Labels, store.LabelManagedBy)
	}
	noDeploys := func(s *actionStore) { s.deploys = nil }
	heldBy := func(annotation, value string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) {
			a.Spec.Suspended = true
			a.Annotations = map[string]string{annotation: value}
		}
	}
	suspended := heldBy(core.AnnotUserSuspended, "2026-12-01T00:00:00Z")
	plans := func(saved, running string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) { a.Spec.Tier, a.Status.ServedTier = saved, running }
	}
	linked := func(a *appv1alpha1.App) {
		a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Name: "bds-new"}
	}
	unbuilt := []client.Object{&appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "bds-new", Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: "bds-new", store.LabelManagedBy: store.ManagedByValue}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/web", Branch: "main"},
	}}
	enforced := func(b *core.Base) { b.Billing = scalingBillingEnforced{} }
	cardless := func(b *core.Base) { b.Payment = noCard{} }
	as := func(relations ...string) func(*core.Base) {
		allow := map[string]bool{}
		for _, relation := range relations {
			allow[relation] = true
		}
		return func(b *core.Base) { b.Authz = apiRoleChecker{allow: allow} }
	}

	return []composedState{
		{name: "live", types: append(each, appv1alpha1.TypeStaticSite)},
		{name: "never released", types: each, app: unreleased, store: noDeploys},
		{name: "first deploy failed", types: web, app: unreleased, store: func(s *actionStore) { s.deploys[0].Status = store.DeployBuildFailed }},
		{name: "deploy history unreadable", types: web, store: func(s *actionStore) { s.listErr = errors.New("deploy store down") }},
		{name: "not store-managed", types: each, app: unmanaged},
		{name: "suspended", types: each, app: suspended},
		{name: "suspended, never released", types: each, app: all(suspended, unreleased), store: noDeploys},
		{name: "suspended, no payment method", types: each, app: suspended, base: cardless},
		{name: "suspended, billing enforced", types: each, app: suspended, base: enforced},
		{name: "suspended for spent Free hours", types: web, app: all(plans("free", "free"), heldBy(core.AnnotFreeHoursSuspended, apps.FreeHoursMonth(time.Now())))},
		{name: "suspended for spent Free hours, a paid plan saved", types: web, app: all(plans("starter", "free"), heldBy(core.AnnotFreeHoursSuspended, apps.FreeHoursMonth(time.Now())))},
		{name: "suspended for high egress, a paid plan saved", types: web, app: all(plans("starter", "free"), heldBy(core.AnnotHighEgressSuspended, "2026-12-01T00:00:00Z"))},
		{name: "billing enforced", types: each, base: enforced},
		{name: "no payment method", types: each, base: cardless},
		{name: "never released, billing enforced", types: each, app: unreleased, store: noDeploys, base: enforced},
		{name: "never released, no payment method", types: cron, app: unreleased, store: noDeploys, base: cardless},
		{name: "Free", types: web, app: plans("free", "free")},
		{name: "Free, billing enforced", types: each, app: plans("free", "free"), base: enforced},
		{name: "billing unreadable", types: each, base: func(b *core.Base) { b.Billing, b.Payment = unreadableBilling{}, unreadableBilling{} }},
		{name: "protected", types: each, store: func(s *actionStore) { s.protected = core.ProtectedStatusProtected }},
		{name: "protected and suspended, for a Developer", types: each, app: suspended,
			store: func(s *actionStore) { s.protected = core.ProtectedStatusProtected },
			base:  as(core.RelCanView, core.RelCanViewLogs, core.RelCanViewSensitive, core.RelCanOperate, core.RelCanCreate)},
		{name: "for a Contributor", types: each, base: as(core.RelCanView, core.RelCanViewLogs, core.RelCanOperate)},
		{name: "for a Viewer", types: each, base: as(core.RelCanView)},

		// The restart runs the release that is live; the deploy a Resume opens
		// ships the build source's build.
		{name: "linked to a build source that never built", types: web, app: linked, objects: unbuilt},
		{name: "suspended, linked to a build source that never built", types: web, app: all(linked, suspended), objects: unbuilt},
		// A Free one, and one not store-managed, resume without a deploy.
		{name: "Free and suspended, linked to a build source that never built", types: web, app: all(linked, suspended, plans("free", "free")), objects: unbuilt},
		{name: "not store-managed and suspended, linked to a build source that never built", types: web, app: all(linked, suspended, unmanaged), objects: unbuilt},
	}
}

type unreadableBilling struct{}

func (unreadableBilling) CheckBillingMutationAllowed(context.Context, string) error {
	return core.ErrBillingUnavailable
}

func (unreadableBilling) RequirePaymentMethod(context.Context, string) error {
	return core.ErrBillingUnavailable
}

// The rows of the three service actions whose verb ends in another package
// say what that verb answers once the server composes it (w27/m1143): apps'
// own table has only its half.
func TestComposedServiceActionRowsSayWhatTheVerbsDo(t *testing.T) {
	table := coretest.ActionTable[composedCase]{
		Covers: coretest.ActionsWithVerbsElsewhere,
		Rows: func(c composedCase) ([]core.ActionDecision, error) {
			return c.srv.Apps.ActionCapabilities(c.ctx, "web")
		},
		Verbs: map[string]func(composedCase) error{
			core.ActionRestart: func(c composedCase) error { _, err := c.srv.Apps.Restart(c.ctx, "web"); return err },
			core.ActionResume:  func(c composedCase) error { _, err := c.srv.Apps.Resume(c.ctx, "web"); return err },
			core.ActionShell: func(c composedCase) error {
				_, err := c.srv.Apps.CreateShellSession(c.ctx, "web", "", nil)
				return err
			},
		},
		Intended: []coretest.IntendedDifference{
			{Action: core.ActionResume, Precondition: core.PrecondNotSuspended,
				Why: "a Resume of a running service succeeds and changes nothing, on every surface (w37/m977); a control has nothing to offer there"},
		},
	}
	for _, st := range composedStates() {
		for _, typ := range st.types {
			table.States = append(table.States, coretest.ActionState[composedCase]{
				Name: typ + ", " + st.name, New: func(*testing.T) composedCase { return newComposedCase(typ, st) },
			})
		}
	}
	table.Run(t)
}

// TestEveryActionPackageComparesItsRows names a package that starts to project
// actions with no test that compares them with their verbs. The test it names
// then finds each action by itself (coretest.EveryActionCompared).
func TestEveryActionPackageComparesItsRows(t *testing.T) {
	dirs, err := filepath.Glob("../*")
	if err != nil {
		t.Fatal(err)
	}
	projecting := 0
	for _, dir := range dirs {
		actions, err := coretest.ProjectedActions(dir)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
		}
		if len(actions) == 0 {
			continue
		}
		projecting++
		if !testsMention(t, dir, "coretest.ActionTable[", "coretest.EveryActionCompared(") {
			t.Errorf("%s projects %v and no test there compares them with their verbs: add a coretest.ActionTable", dir, actions)
		}
	}
	if projecting < 5 {
		t.Errorf("found %d packages that project actions, want at least apps, deploys, envgroups, keyvalue and postgres; the walk looks broken", projecting)
	}
}

func testsMention(t *testing.T, dir string, words ...string) bool {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(words, func(word string) bool { return bytes.Contains(body, []byte(word)) }) {
			return true
		}
	}
	return false
}
