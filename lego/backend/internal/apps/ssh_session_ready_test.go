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

package apps

import (
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// noLiveDeployRefusal is what both transports answer before a first release
// goes live. It says what to do whether a deploy is running or the only one
// failed, when waiting never helps (w42-routine/034).
const noLiveDeployRefusal = "conflict: the service has no live deploy yet; deploy it first, or wait for a running deploy to go live"

// w4/506: the shell and SSH gate names which of four blockers refused the
// session, always as a 409.
func TestSSHSessionReadyNamesTheBlocker(t *testing.T) {
	ready := AppView{
		Type: appv1alpha1.TypeWebService, Plan: "starter", RunningPlan: "starter",
		Phase: string(appv1alpha1.PhaseRunning), Revision: "rev-1", Image: "img:v1",
	}
	with := func(mutate func(*AppView)) AppView {
		v := ready
		mutate(&v)
		return v
	}
	for _, tc := range []struct {
		name string
		view AppView
		want string // "" = ready
	}{
		{"ready", ready, ""},
		{"suspended", with(func(v *AppView) { v.Suspended = true }), "suspended; resume it first"},
		{"free plan", with(func(v *AppView) { v.Plan, v.RunningPlan = "free", "free" }), "needs a paid compute plan; Free services have no SSH or shell"},
		{"unknown plan", with(func(v *AppView) { v.Plan, v.RunningPlan = "", "" }), "needs a paid compute plan"},
		// w5/m928: the plan the instances run decides, so a saved upgrade
		// names the deploy that applies it, and a saved downgrade waits for
		// its deploy.
		{"free running, starter saved", with(func(v *AppView) { v.RunningPlan = "free" }), "needs a paid compute plan; deploy the saved starter plan first"},
		{"starter running, free saved", with(func(v *AppView) { v.Plan = "free" }), ""},
		{"static site", with(func(v *AppView) { v.Type = appv1alpha1.TypeStaticSite; v.Plan, v.RunningPlan = "", "" }), "web services, private services and background workers"},
		{"cron job", with(func(v *AppView) { v.Type = appv1alpha1.TypeCronJob }), "web services, private services and background workers"},
		{"no revision", with(func(v *AppView) { v.Revision = "" }), noLiveDeployRefusal},
		{"no image", with(func(v *AppView) { v.Image = "" }), noLiveDeployRefusal},
	} {
		err := sshSessionReady(tc.view)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: err = %v, want ready", tc.name, err)
			}
			continue
		}
		if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want a 409 containing %q", tc.name, err, tc.want)
		}
		if strings.Contains(err.Error(), "not eligible and running") {
			t.Errorf("%s: err = %v still the one-sentence refusal", tc.name, err)
		}
	}
}

// w4/m352: the gate reads the serving release, never the App phase, which
// tracks the latest deploy. Every phase over a live release opens; every phase
// over a release that never went live refuses with the first-deploy sentence.
func TestSSHSessionReadyIgnoresThePhase(t *testing.T) {
	phases := []appv1alpha1.AppPhase{
		appv1alpha1.PhasePending, appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying,
		appv1alpha1.PhaseRunning, appv1alpha1.PhaseHibernated, appv1alpha1.PhaseCanceled,
		appv1alpha1.PhaseFailed, "",
	}
	for _, phase := range phases {
		serving := AppView{
			Type: appv1alpha1.TypeWebService, Plan: "starter", RunningPlan: "starter",
			Phase: string(phase), Revision: "rev-1", Image: "img:v1",
		}
		if err := sshSessionReady(serving); err != nil {
			t.Errorf("phase %q over a live release: err = %v, want open", phase, err)
		}
		for name, neverServed := range map[string]AppView{
			"no revision": {Type: serving.Type, Plan: serving.Plan, RunningPlan: serving.RunningPlan, Phase: serving.Phase, Image: serving.Image},
			"no image":    {Type: serving.Type, Plan: serving.Plan, RunningPlan: serving.RunningPlan, Phase: serving.Phase, Revision: serving.Revision},
		} {
			err := sshSessionReady(neverServed)
			var refusal *ShellRefusal
			if !errors.Is(err, core.ErrConflict) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalInstanceGone ||
				err.Error() != noLiveDeployRefusal {
				t.Errorf("phase %q, %s: err = %v, want the first-deploy refusal", phase, name, err)
			}
		}
	}
}

// Each refusal carries the reason code the web shell names when it ends a live
// session, without changing the 409 or its sentence.
func TestSSHSessionReadyRefusalReasons(t *testing.T) {
	base := AppView{Type: appv1alpha1.TypeWebService, Plan: "starter", RunningPlan: "starter", Revision: "rev-1", Image: "img:v1"}
	for _, tc := range []struct {
		mutate func(*AppView)
		reason string
	}{
		{func(v *AppView) { v.Suspended = true }, ShellRefusalSuspended},
		{func(v *AppView) { v.Plan, v.RunningPlan = "free", "free" }, ShellRefusalIneligible},
		{func(v *AppView) { v.RunningPlan = "free" }, ShellRefusalIneligible},
		{func(v *AppView) { v.Type = appv1alpha1.TypeCronJob }, ShellRefusalIneligible},
		{func(v *AppView) { v.Revision = "" }, ShellRefusalInstanceGone},
	} {
		v := base
		tc.mutate(&v)
		var refusal *ShellRefusal
		if err := sshSessionReady(v); !errors.As(err, &refusal) || refusal.Reason != tc.reason {
			t.Errorf("%+v: err = %v, want reason %q", v, err, tc.reason)
		}
	}
}
