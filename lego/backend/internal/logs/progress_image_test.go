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

// w6/504: Render's log of a prebuilt image's deploy opens with `==> Starting
// service...`, then the WEB_CONCURRENCY line 0.06 s later, with no line before
// them and no image named (read live 2026-12-28, a first deploy and a
// redeploy; lss233/kirara-ai#1498 is one that went live). The line comes from
// the rollout the operator recorded, so a deploy that never starts its service
// never says it does.
func TestAnImageDeploysLogOpensWithStartingService(t *testing.T) {
	web := progressContext{serviceType: appv1alpha1.TypeWebService}
	image := func(change func(*DeployProgress)) DeployProgress {
		d := nativeRollout("live")
		d.Built, d.Commit, d.Image, d.StartCommand = false, "", "docker.io/library/alpine:3.20", ""
		if change != nil {
			change(&d)
		}
		return d
	}
	unstarted := func(d *DeployProgress) {
		d.RolloutStartedAt, d.AppStartedAt, d.WebConcurrencyDefault = time.Time{}, nil, 0
	}
	// waiting is a deploy that waits for the one ahead of it, whose row
	// records no image yet.
	waiting := func(d *DeployProgress) {
		unstarted(d)
		d.Status, d.Image, d.StartedAt, d.FinishedAt = deployStatusQueued, "", time.Time{}, time.Time{}
	}
	notFound := int32(127)
	const refused = `the registry has no image "docker.io/library/alpine:no-such-tag"`
	named := []string{"==> Deploy queued", "==> Deploying image docker.io/library/alpine:3.20"}
	for _, c := range []struct {
		name string
		row  DeployProgress
		pc   progressContext
		want []string
	}{
		{"a deploy that went live", image(nil), web, []string{rendersStarting, rendersWebConc1, rendersLive}},
		{"a private service's", image(nil), progressContext{serviceType: appv1alpha1.TypePrivateService},
			[]string{rendersStarting, rendersWebConc1, rendersLive}},
		{"a background worker's, which gets no default", image(func(d *DeployProgress) { d.WebConcurrencyDefault = 0 }),
			progressContext{serviceType: appv1alpha1.TypeBackgroundWorker}, []string{rendersStarting, rendersLive}},
		{"the captured first deploy, whose command exited 127", image(func(d *DeployProgress) {
			d.Status, d.FirstExitAt, d.FirstExitCode = "update_failed", firstAppStart, &notFound
		}), web, []string{rendersStarting, rendersWebConc1, "\x1b[0;31m\x1b[1m==> Exited with status 127\x1b[0m", rendersTroubleshoot}},
		{"an image the registry refused before the rollout", image(func(d *DeployProgress) {
			unstarted(d)
			d.Status, d.FailureReason = "update_failed", refused
		}), web, []string{"==> Deploy failed: " + refused}},
		{"an image the instance could not pull", image(func(d *DeployProgress) {
			d.Status, d.FailureReason, d.AppStartedAt = "update_failed", refused, nil
		}), web, []string{rendersStarting, rendersWebConc1, "==> Deploy failed: " + refused}},
		{"canceled before the rollout", image(func(d *DeployProgress) {
			unstarted(d)
			d.Status = deployStatusCanceled
		}), web, []string{"==> Deploy canceled"}},
		{"canceled during the rollout", image(func(d *DeployProgress) { d.Status = deployStatusCanceled }), web,
			[]string{rendersStarting, rendersWebConc1, "==> Deploy canceled"}},
		{"in flight, its rollout not started", image(func(d *DeployProgress) {
			unstarted(d)
			d.Status, d.FinishedAt = "update_in_progress", time.Time{}
		}), web, nil},
		{"waiting for the deploy ahead", image(waiting), web, nil},
		{"canceled as it waited", image(func(d *DeployProgress) {
			waiting(d)
			d.Status, d.FinishedAt = deployStatusCanceled, rolloutClose
		}), web, []string{"==> Deploy canceled"}},
		// No Render log of these is read (w32/085), so bex's own lines stay.
		{"a rollback", image(func(d *DeployProgress) { d.Rollback = true }), web, append(named, rendersWebConc1, rendersLive)},
		{"a cron job's", image(func(d *DeployProgress) { d.AppStartedAt, d.WebConcurrencyDefault = nil, 0 }),
			progressContext{serviceType: appv1alpha1.TypeCronJob}, append(named, rendersLive)},
	} {
		if got := story(c.row, c.pc); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}

	lines := progressLines(image(nil), web)
	if at := lines[0].Timestamp; at != rolloutStart.Format(time.RFC3339Nano) {
		t.Errorf("the opening line is at %s, want the rollout's start %s", at, rolloutStart.Format(time.RFC3339Nano))
	}
	if at := lines[1].Timestamp; at != rolloutStart.Add(rolloutLineStep).Format(time.RFC3339Nano) {
		t.Errorf("the WEB_CONCURRENCY line is at %s, want just after the opening line", at)
	}
}

// An app tail opened while an image's deploy waits sends its lines as the row
// earns them, each once: none before `==> Starting service...`.
func TestATailOfAnImageDeployOpensWithStartingService(t *testing.T) {
	want := []string{rendersStarting, rendersWebConc1, rendersLive}
	for _, sse := range []bool{false, true} {
		rt := newRolloutTail(t)
		rt.update(func(d *DeployProgress) {
			d.Status, d.Built, d.Commit, d.StartedAt = deployStatusQueued, false, "", time.Time{}
			d.Image = "docker.io/library/alpine:3.20"
		})
		path := rt.server + "/v1/logs/subscribe?resource=" + rolloutLinesRes + "&type=app"
		var next func(time.Duration) (renderLog, bool)
		if sse {
			next = sseNext(t, path)
		} else {
			_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(path, "http"))
			next = wsNext(ch)
		}
		time.Sleep(30 * time.Millisecond)
		rt.update(func(d *DeployProgress) { d.StartedAt = rt.soon(69 * time.Minute) })
		rt.goLive()
		var sent []string
		for _, l := range collect(t, next, want, 150*time.Millisecond) {
			if l.Message != rolloutAppLine {
				sent = append(sent, l.Message)
			}
		}
		if !slices.Equal(sent, want) {
			t.Errorf("sse=%v sent %q, want %q each once", sse, sent, want)
		}
	}
}
