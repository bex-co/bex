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
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The steps of a sequence besides the saves, whose steps are their names.
const (
	stepDeploy   = "deploy"
	stepRollback = "rollback"
	stepRestart  = "Restart"
	stepImageURL = "imageUrl deploy"
	stepCancel   = "cancel"
	stepFail     = "fail"
	stepLive     = "go live"
	stepSync     = "plan, then approve"
)

// sequenceDeploy is a deploy of the model: its row, the step or save that
// opened it, the build it runs, and how it ended ("" while it is open).
type sequenceDeploy struct {
	deploy      store.Deploy
	kind, ended string
	build       int
}

// saveSequenceModel is what a service runs, as w34-routine/649, w6/m1170 and
// w6/445 say it should, after each step of a sequence of deploys, rollbacks,
// cancels and saves. Build n is commit n, and a prebuilt image's digest n, pulled from
// tag 1.n by a standard deploy or 2.n by an imageUrl deploy.
type saveSequenceModel struct {
	live    int               // the build that serves
	saved   string            // the saved tag, on a prebuilt image
	history []*sequenceDeploy // every deploy that opened a release, oldest first
	ahead   *sequenceDeploy   // the deploy in flight
	waiting *sequenceDeploy   // the save's deploy that waits for it
	next    int               // the next new build
}

// runs is the build a save made now runs: the live one, except that a setting
// after a standard deploy that failed ships that deploy's code, and a setting
// that has to build builds the pinned commit.
func (m *saveSequenceModel) runs(save string) int {
	last := m.history[len(m.history)-1]
	switch {
	case save == saveBuilds:
		return m.pinned()
	case (save == saveSetting || save == saveStarts) && last.kind == stepDeploy && last.ended == store.DeployUpdateFailed:
		return last.build
	}
	return m.live
}

// pinned is the commit a build checks out: the last standard deploy's, or the
// newest canceled one's while it is the pin, unless a rollback since then
// that neither failed nor was canceled brought back its target's.
func (m *saveSequenceModel) pinned() int {
	canceled := 0
	for i := len(m.history) - 1; i >= 0; i-- {
		switch d := m.history[i]; {
		case d.kind == stepRollback:
			if d.ended != store.DeployUpdateFailed && d.ended != store.DeployCanceled {
				return d.build
			}
		case d.kind == stepDeploy && d.ended == store.DeployCanceled:
			if canceled == 0 {
				canceled = d.build
			}
		case d.kind == stepDeploy:
			if canceled != 0 {
				return canceled
			}
			return d.build
		}
	}
	return canceled
}

// buildOf finds the build number in what the played operator runs, an image
// or "builds <commit>", or in a commit.
var buildOf = regexp.MustCompile(`(?:gen-(\d+)@|nginx:[12]\.(\d+)$|@sha256:([0-9a-f]{64})$|^builds ([0-9a-f]{40})$|^([0-9a-f]{40})$)`)

// sequenceBuild is the build s names, 0 for "" and -1 for none.
func sequenceBuild(s string) int {
	if s == "" {
		return 0
	}
	m := buildOf.FindStringSubmatch(s)
	if m == nil {
		return -1
	}
	if m[1] != "" || m[2] != "" {
		n, _ := strconv.Atoi(m[1] + m[2])
		return n
	}
	n, _ := strconv.ParseInt(m[3]+m[4]+m[5], 16, 64)
	return int(n)
}

// w6/m1170: sequences nobody wrote down, of deploys, rollbacks, Restarts,
// imageUrl deploys, cancels, failures, deploys going live and saves of every
// kind but a group link, on a service built from its own repository and on a
// prebuilt image, under each Overlapping Deploy Policy. Behind a rollback or an
// imageUrl deploy in flight a save waits, and under Override it cancels that
// deploy, so the model needs no rule of its own there. After every save the build the played operator runs and the
// build its deploy names are the model's, after every step servingImage is,
// and at the end every surface names each save's build. The seeds are fixed,
// and a failing sequence prints its steps, so it fails the same way again.
func TestPGASaveSequenceRunsWhatTheModelSays(t *testing.T) {
	const seeds = 24
	for _, service := range tableServices {
		if service.native || service.linked {
			continue
		}
		for _, policy := range []string{store.OverlapWait, store.OverlapOverride} {
			t.Run(service.name+", "+policy, func(t *testing.T) {
				r := newSaveRig(t, service)
				t.Parallel()
				if err := r.st.SetOverlappingDeployPolicy(r.ctx, r.owner, policy); err != nil {
					t.Fatal(err)
				}
				for seed := uint64(1); seed <= seeds; seed++ {
					t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) { runSaveSequence(t, r, policy, seed) })
				}
			})
		}
	}
}

func runSaveSequence(t *testing.T, r *saveRig, policy string, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 1170))
	image := r.service.image
	tag := func(n int) string { return fmt.Sprintf("docker.io/library/nginx:1.%d", n) }
	m := &saveSequenceModel{live: 1, saved: "docker.io/library/nginx:1.27", next: 3}
	var steps []string
	fatal := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("after %s: %s", strings.Join(steps, ", "), fmt.Sprintf(format, args...))
	}

	r.build(t, 1)
	c, _ := r.cell(t, tableSaveNamed(saveGroup))
	r.blueprint.name, r.blueprint.bpID = c.name, "" // a Blueprint of its own, once a step plans one
	if !image {
		c.autoDeployOn(t)
	}
	// sources is the tag each build of a prebuilt image was pulled from.
	sources := map[int]string{1: m.saved}
	// serve is the operator taking d live on build n, resolved from its tag.
	serve := func(d store.Deploy, n int) {
		t.Helper()
		if image {
			a := c.app(t, c.id)
			a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: r.image(c.name, n), Source: sources[n]}
			a.Status.UndeployedChanges = !store.SameImageRef(sources[n], a.Spec.Image)
			if err := r.cl.Update(r.ctx, a); err != nil {
				t.Fatal(err)
			}
		}
		c.adopt(t, r.image(c.name, n))
		c.live(t, d, r.image(c.name, n))
	}
	m.history = append(m.history, &sequenceDeploy{deploy: c.first, kind: stepDeploy, build: 1, ended: store.DeployLive})
	// deploy opens a standard deploy of build n: commit n, or the saved tag 1.n.
	deploy := func(n int) {
		t.Helper()
		r.build(t, n)
		if image {
			var answer any
			sources[n], m.saved = tag(n), tag(n)
			r.rest(t, http.MethodPatch, "/v1/services/"+c.id, fmt.Sprintf(`{"image":{"ownerId":%q,"imagePath":%q}}`, r.owner, tag(n)), http.StatusOK, &answer)
		}
		callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
	}
	// Then build 2 goes live, so that a rollback has somewhere to go.
	deploy(2)
	second := c.deploys(t)[0]
	serve(second, 2)
	m.live = 2
	m.history = append(m.history, &sequenceDeploy{deploy: second, kind: stepDeploy, build: 2, ended: store.DeployLive})

	named := map[string]string{} // what each save's deploy is to be named by
	// saveRan checks d, the deploy of save, which has its release: it runs and
	// names the build the model says, and then goes live.
	saveRan := func(save string, d store.Deploy) {
		t.Helper()
		want := m.runs(save)
		if runs := c.runs(c.app(t, c.id)); sequenceBuild(runs) != want {
			fatal("%s runs %s, want build %d", save, runs, want)
		}
		name := d.Commit
		if image {
			name = d.Image
		}
		if got := sequenceBuild(name); got != want {
			fatal("the deploy of %s names %q, build %d; want build %d", save, name, got, want)
		}
		named[d.ID] = name
		serve(d, want)
		m.live = want
		m.history = append(m.history, &sequenceDeploy{deploy: d, kind: save, build: want, ended: store.DeployLive})
	}
	// start is the operator adopting the release of a deploy verb's kind,
	// which runs build n.
	start := func(kind string, n int) {
		t.Helper()
		ahead := c.start(t)
		c.adopt(t, r.image(c.name, n))
		m.ahead = &sequenceDeploy{deploy: ahead, kind: kind, build: n}
		m.history = append(m.history, m.ahead)
	}
	end := func(how string) {
		t.Helper()
		ahead := m.ahead
		switch how {
		case stepCancel:
			callTool[any](t, r.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": ahead.deploy.ID})
			c.settleCanceled(t)
			ahead.ended = store.DeployCanceled
		case stepFail:
			c.reportRelease(t, appv1alpha1.PhaseFailed, ahead.deploy.Generation, metav1.ConditionFalse)
			ahead.ended = store.DeployUpdateFailed
		case stepLive:
			serve(ahead.deploy, ahead.build)
			ahead.ended, m.live = store.DeployLive, ahead.build
		}
		if d := c.deploy(t, ahead.deploy.ID); d.Status != ahead.ended {
			fatal("the deploy in flight is %s (%s), want it %s", d.Status, d.CancelReason, ahead.ended)
		}
		m.ahead = nil
		if waiting := m.waiting; waiting != nil {
			m.waiting = nil
			c.runWaiting(t, waiting.deploy.ID)
			saveRan(waiting.kind, c.deploy(t, waiting.deploy.ID))
		}
	}
	var saves []string
	for _, save := range tableSaves {
		if save.name != saveLink && r.mutation(save) != "" {
			saves = append(saves, save.name)
		}
	}

	for range 4 + rng.IntN(5) {
		var targets []*sequenceDeploy // the standard deploys a rollback can go back to
		for _, d := range m.history {
			if d.kind == stepDeploy && d.ended == store.DeployLive && d.build != m.live {
				targets = append(targets, d)
			}
		}
		var choices []string
		switch {
		case m.ahead == nil:
			choices = append([]string{stepDeploy, stepRestart, stepSync}, saves...)
			if image {
				choices = append(choices, stepImageURL)
			}
			if len(targets) > 0 {
				choices = append(choices, stepRollback)
			}
		case m.waiting == nil && (m.ahead.kind == stepRollback || m.ahead.kind == stepImageURL):
			choices = append([]string{stepCancel, stepFail, stepLive}, saves...)
		default:
			choices = []string{stepCancel, stepFail, stepLive}
		}
		step := choices[rng.IntN(len(choices))]
		steps = append(steps, step)
		switch step {
		case stepDeploy:
			build := m.next
			m.next++
			deploy(build)
			start(stepDeploy, build)
		case stepRollback:
			to := targets[rng.IntN(len(targets))]
			callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": to.deploy.ID})
			start(stepRollback, to.build)
			if !image {
				c.autoDeployOn(t)
			}
		case stepRestart:
			callTool[any](t, r.session, "restart_service", map[string]any{"serviceId": c.id})
			start(stepRestart, m.live)
		case stepImageURL:
			build := m.next
			m.next++
			sources[build] = fmt.Sprintf("docker.io/library/nginx:2.%d", build)
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "imageUrl": sources[build]})
			start(stepImageURL, build)
		case stepCancel, stepFail, stepLive:
			end(step)
		case stepSync:
			// A Blueprint that declares the service as it is, with a health
			// check path of its own, plans the change and is approved. The sync
			// makes what its plan says, and its deploy runs the branch's latest
			// commit, or the saved tag again.
			want, head := m.next-1, r.commit(m.next-1)
			file := fmt.Sprintf("services:\n- type: web\n  name: %s\n  plan: free\n  healthCheckPath: /health-%d\n", c.name, len(steps))
			if image {
				want, head = sequenceBuild(m.saved), ""
				file += fmt.Sprintf("  runtime: image\n  image: {url: %s}\n", m.saved)
			} else {
				file += "  runtime: docker\n  repo: https://github.com/acme/web\n  branch: main\n  autoDeployTrigger: commit\n"
			}
			pulls := map[string]string{}
			for n, tag := range sources {
				pulls[r.image(c.name, n)] = tag
			}
			r.blueprint.file = file
			r.blueprint.agrees(t, releases{head: head, pulls: pulls})
			if t.Failed() {
				fatal("the sync is not what its plan says")
			}
			d := c.deploys(t)[0]
			if runs := c.runs(c.app(t, c.id)); sequenceBuild(runs) != want {
				fatal("the sync runs %s, want build %d", runs, want)
			}
			name := d.Commit
			if image {
				name = d.Image
			}
			if got := sequenceBuild(name); got != want {
				fatal("the sync's deploy names %q, build %d; want build %d", name, got, want)
			}
			named[d.ID] = name
			serve(d, want)
			m.live = want
			m.history = append(m.history, &sequenceDeploy{deploy: d, kind: stepDeploy, build: want, ended: store.DeployLive})
		default: // a save
			before := c.deploys(t)[0]
			c.save, c.mutation = step, r.mutation(tableSaveNamed(step))
			saved := r.save(t, &c)
			switch {
			case saved.ID == before.ID:
				fatal("%s opened no deploy", step)
			case m.ahead != nil && policy == store.OverlapOverride:
				if d := c.deploy(t, m.ahead.deploy.ID); saved.Deferred || d.Status != store.DeployCanceled {
					fatal("%s opened %+v and left the deploy in flight %s, want that one canceled", step, saved, d.Status)
				}
				m.ahead.ended, m.ahead = store.DeployCanceled, nil
				saveRan(step, saved)
			case m.ahead != nil && !saved.Deferred:
				fatal("the deploy of %s = %+v, want it waiting for the deploy in flight", step, saved)
			case m.ahead != nil:
				m.waiting = &sequenceDeploy{deploy: saved, kind: step}
			case saved.Deferred:
				fatal("the deploy of %s = %+v waits, with nothing in flight", step, saved)
			default:
				saveRan(step, saved)
			}
		}
		// servingImage names the live build when it is not the saved image's.
		var read struct {
			ServingImage string `json:"servingImage"`
		}
		r.rest(t, http.MethodGet, "/v1/services/"+c.id, "", http.StatusOK, &read)
		want := 0
		if image && sources[m.live] != m.saved {
			want = m.live
		}
		if got := sequenceBuild(read.ServingImage); got != want {
			fatal("servingImage is %q, want build %d", read.ServingImage, want)
		}
	}
	if m.ahead != nil {
		steps = append(steps, stepLive)
		end(stepLive)
	}
	for id, name := range named {
		r.named(t, c.id, id, name)
	}
}
