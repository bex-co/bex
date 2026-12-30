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

package logs

import (
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w32/127: a Git-backed service's restart, rollback and config-change deploy
// rerun bex's own build, and the row keeps that build's ref because a rollback
// runs it. No read of such a deploy names it (core.GitBacked, w10/m373), so
// its log names no `<workspace>/<workspace>-<service>:gen-N@sha256:…` either:
// Render's `==> Deploying...` opens its rollout. An image-backed service's
// rollback keeps naming the image the user configured.
func TestAGitBackedDeployThatRanNoBuildNamesNoArtifact(t *testing.T) {
	const artifact = "tea-ws/tea-ws-web:gen-1@sha256:4575b4172a9f6736e0db5f68dcb4cb40c25b21a67001b89a0fa19c934b0d58cb"
	web := progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}
	// reusing is d run again from bex's own build, as a restart, a rollback
	// or a config-change deploy does.
	reusing := func(d DeployProgress) DeployProgress {
		d.Built, d.Image, d.PlatformImage, d.InstanceAnnounces = false, artifact, true, true
		return d
	}
	reuse := func(change func(*DeployProgress)) DeployProgress {
		d := reusing(nativeRollout("live"))
		if change != nil {
			change(&d)
		}
		return d
	}
	failed := int32(1)
	for _, c := range []struct {
		name string
		row  DeployProgress
		pc   progressContext
		want []string
	}{
		{"a restart, which carries the live release's commit", reuse(nil), web,
			[]string{"==> Deploy queued", rendersDeploying, rendersWebConc1, rendersLive}},
		{"a rollback whose row has no commit", reuse(func(d *DeployProgress) { d.Commit = "" }), web,
			[]string{"==> Deploy queued", rendersDeploying, rendersWebConc1, rendersLive}},
		{"a restart read after the service switched to a prebuilt image", reuse(nil), progressContext{serviceType: appv1alpha1.TypeWebService},
			[]string{"==> Deploy queued", rendersDeploying, rendersWebConc1, rendersLive}},
		{"a restart still rolling out", reuse(func(d *DeployProgress) { d.Status, d.FinishedAt = "update_in_progress", time.Time{} }), web,
			[]string{"==> Deploy queued", rendersDeploying, rendersWebConc1}},
		{"a restart that failed before its rollout", reuse(func(d *DeployProgress) {
			d.Status, d.RolloutStartedAt, d.AppStartedAt, d.WebConcurrencyDefault = "update_failed", time.Time{}, nil, 0
		}), web, []string{"==> Deploy queued", "==> Deploy failed"}},
		{"a config-change deploy whose start command exited", reuse(func(d *DeployProgress) {
			d.Status, d.ExitCode = "update_failed", &failed
		}), web, []string{"==> Deploy queued", rendersDeploying, rendersWebConc1, rendersExited1, rendersTroubleshoot}},
		{"a restart whose pre-deploy step passed opens the rollout after it", reusing(stepPassed()),
			web, []string{"==> Deploy queued", rendersStepStart, rendersStepRunning, rendersStepComplete, rendersDeploying, rendersWebConc1, rendersLive}},
		{"an image-backed service's rollback still names its image", reuse(func(d *DeployProgress) {
			d.Commit, d.Image, d.PlatformImage, d.Rollback, d.StartCommand = "", "docker.io/traefik/whoami:v1.10.3", false, true, ""
		}), progressContext{serviceType: appv1alpha1.TypeWebService},
			[]string{"==> Deploy queued", "==> Deploying image docker.io/traefik/whoami:v1.10.3", rendersWebConc1, rendersLive}},
	} {
		got := story(c.row, c.pc)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		for _, line := range got {
			if strings.Contains(line, ":gen-1@sha256:") {
				t.Errorf("%s: %q names bex's own build", c.name, line)
			}
		}
	}
}
