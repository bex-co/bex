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
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deployCase is one service, its caller and its deploys, newest first.
type deployCase struct {
	svc     *Service
	ctx     context.Context
	history []store.Deploy
}

// deployVerbs is the real verb behind each action. A row speaks for the whole
// service while cancel and rollback name one deploy, so they are called on each
// deploy its control could offer.
var deployVerbs = map[string]func(deployCase) error{
	core.ActionDeploy: func(c deployCase) error { _, err := c.svc.Trigger(c.ctx, "web", TriggerParams{}); return err },
	core.ActionCancelDeploy: func(c deployCase) error {
		return c.onAnyDeploy(func(id string) error { _, err := c.svc.Cancel(c.ctx, "web", id); return err })
	},
	core.ActionRollback: func(c deployCase) error {
		return c.onAnyDeploy(func(id string) error { _, err := c.svc.Rollback(c.ctx, "web", id); return err })
	},
}

// onAnyDeploy is nil once verb accepts one of the service's deploys, and else
// its refusal of the newest one.
func (c deployCase) onAnyDeploy(verb func(id string) error) error {
	if len(c.history) == 0 {
		return coretest.NotCompared("the service has no deploy to name")
	}
	var refusal error
	for _, d := range c.history {
		err := verb(d.ID)
		if err == nil {
			return nil
		}
		if refusal == nil {
			refusal = err
		}
	}
	return refusal
}

// deployState is a state worth telling apart. A state starts from a paid web
// service running an image, with an older release to go back to, whose caller
// is an Admin.
type deployState struct {
	name    string
	app     func(*appv1alpha1.App)
	svc     func(*Service)
	source  *appv1alpha1.App // the build source the service is linked to
	history []store.Deploy
}

func deployRow(id, status string, generation int64, image string) store.Deploy {
	at := fixedNow().Add(time.Duration(generation) * time.Minute)
	d := store.Deploy{ID: id, AppID: "srv-1", Status: status, Generation: generation, Image: "web:v1", ResolvedImage: image,
		CreatedAt: at, UpdatedAt: at, Plan: "starter"}
	if !store.IsOpenDeployStatus(status) {
		d.FinishedAt = &at
	}
	return d
}

func newDeployCase(t *testing.T, st deployState) deployCase {
	t.Helper()
	a := sampleApp("web", "srv-1")
	a.Labels[core.LabelTenant] = "tea-a"
	a.Spec.Type, a.Spec.Tier, a.Status.ServedTier = appv1alpha1.TypeWebService, "starter", "starter"
	if st.app != nil {
		st.app(a)
	}
	objs := []client.Object{a}
	if st.source != nil {
		objs = append(objs, st.source.DeepCopy())
	}
	ds := newFakeStore()
	ds.byApp["srv-1"] = slices.Clone(st.history)
	svc, _ := newService(ds, objs...)
	svc.Workspace = coretest.Workspaces{"tea-a"}
	svc.Billing = &billingOrderGate{}
	recordLiveReleases(t, svc)
	if st.svc != nil {
		st.svc(svc)
	}
	return deployCase{svc: svc, history: st.history,
		ctx: core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})}
}

func deployStates() []deployState {
	image := func(c string) string { return "web@sha256:" + strings.Repeat(c, 64) }
	live, prior := deployRow("dep-2", store.DeployLive, 2, image("b")), deployRow("dep-1", store.DeployDeactivated, 1, image("a"))
	building := deployRow("dep-3", store.DeployBuildInProgress, 3, "")
	settled := []store.Deploy{live, prior}

	as := func(relations ...string) func(*Service) {
		grants := roleRelations{}
		for _, relation := range relations {
			grants[relation] = true
		}
		return func(svc *Service) { svc.Authz = grants }
	}
	enforced := func(svc *Service) { svc.Billing = &billingOrderGate{enforced: "tea-a"} }
	repo := func(a *appv1alpha1.App) {
		a.Spec.Image, a.Spec.Repo, a.Spec.Branch = "", "https://github.com/acme/web", "main"
	}
	linked := func(source string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) {
			a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Name: source}
		}
	}
	unbuilt := sampleBuildSource("bds-new", "https://github.com/acme/web")
	both := coretest.Each[*appv1alpha1.App]
	suspended := func(a *appv1alpha1.App) { a.Spec.Suspended = true }
	freeHours := func(a *appv1alpha1.App) {
		a.Spec.Suspended, a.Status.ServedTier = true, "free"
		a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: "2026-12"}
	}
	cron := func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Schedule = appv1alpha1.TypeCronJob, "0 * * * *" }

	return []deployState{
		{name: "live, with an older release", history: settled},
		{name: "built from a repository", app: repo, history: settled},
		{name: "never deployed"},
		{name: "live on its first deploy", history: []store.Deploy{deployRow("dep-1", store.DeployLive, 1, image("a"))},
			app: func(a *appv1alpha1.App) { a.Spec.Image = image("a") }},
		{name: "live on its first deploy, another image saved", history: []store.Deploy{deployRow("dep-1", store.DeployLive, 1, image("a"))},
			app: func(a *appv1alpha1.App) { a.Spec.Image = "web:v2-failed" }},
		{name: "first deploy building", history: []store.Deploy{deployRow("dep-1", store.DeployBuildInProgress, 1, "")}},
		{name: "first deploy failed", history: []store.Deploy{deployRow("dep-1", store.DeployBuildFailed, 1, "")}},
		{name: "building over a live release", history: append([]store.Deploy{building}, settled...)},
		{name: "suspended", app: suspended, history: settled},
		{name: "suspended, building", app: suspended, history: append([]store.Deploy{building}, settled...)},
		{name: "suspended for spent Free hours, a paid plan saved", app: freeHours, history: settled},
		{name: "suspended for spent Free hours, a paid plan saved, billing enforced", app: freeHours, history: settled, svc: enforced},
		{name: "billing enforced", history: append([]store.Deploy{building}, settled...), svc: enforced},
		{name: "suspended, billing enforced", app: suspended, history: settled, svc: enforced},
		{name: "billing unreadable", history: settled, svc: func(svc *Service) { svc.Billing = unanswerableBilling{} }},
		{name: "not store-managed", history: settled, app: func(a *appv1alpha1.App) { delete(a.Labels, store.LabelAppID) }},
		{name: "a cron job", app: cron, history: settled},
		{name: "a cron job, building", app: cron, history: append([]store.Deploy{building}, settled...)},
		{name: "for a Developer", history: append([]store.Deploy{building}, settled...), svc: as(core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate, core.RelCanCreate)},
		{name: "for a Contributor", history: append([]store.Deploy{building}, settled...), svc: as(core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate)},
		{name: "for a Viewer", history: append([]store.Deploy{building}, settled...), svc: as(core.RelCanView, core.RelCanViewActivity)},
		{name: "for a Billing member", history: settled, svc: as(core.RelCanView, core.RelCanViewBilling)},

		// A linked service deploys its build source's build.
		{name: "linked to a build source that built", app: linked("bds-built"), source: builtCarrier("bds-built", "zot/src@sha256:new"), history: settled},
		{name: "linked to a build source that never built", app: linked("bds-new"), source: unbuilt, history: settled},
		{name: "linked to a build source that never built, suspended", app: both(linked("bds-new"), suspended), source: unbuilt, history: settled},
		{name: "linked to a build source that never built, billing enforced", app: linked("bds-new"), source: unbuilt, history: settled, svc: enforced},
		{name: "linked to a build source that is gone", app: linked("bds-gone"), history: settled},

		{name: "built from an empty repository", app: repo, svc: func(svc *Service) { svc.Commits = &emptinessResolver{empty: true} }},
	}
}

// Each action's row says what its verb answers, as the service rows do
// (apps action_rows_test.go, w27/m1143).
func TestDeployActionRowsSayWhatTheVerbsDo(t *testing.T) {
	table := coretest.ActionTable[deployCase]{
		Rows:  func(c deployCase) ([]core.ActionDecision, error) { return c.svc.ActionCapabilities(c.ctx, "web") },
		Verbs: deployVerbs,
		Intended: []coretest.IntendedDifference{
			{Action: core.ActionDeploy, Refusal: "Git repository is empty", States: []string{"built from an empty repository"},
				Why: "Render's dashboard offers the deploy and refuses it after the click (w4/m995), and the row would have to ask the Git host on every read"},
		},
	}
	for _, st := range deployStates() {
		table.States = append(table.States, coretest.ActionState[deployCase]{
			Name: st.name, New: func(t *testing.T) deployCase { return newDeployCase(t, st) },
		})
	}
	table.Run(t)
}
