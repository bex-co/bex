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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// earlierWork is a workspace whose pushes reach it, for work that starts
// before a deploy and ends after it.
type earlierWork struct {
	*saveRig
	pushed int // the commit pushed last
}

func newEarlierWork(t *testing.T, service string) *earlierWork {
	t.Helper()
	i := slices.IndexFunc(tableServices, func(s tableService) bool { return s.name == service })
	r := &earlierWork{saveRig: newSaveRig(t, tableServices[i]), pushed: 2}
	r.srv.WebhookSecret = "earlier-work"
	r.h = buildHandler(t, r.srv)
	r.build(t, 1)
	return r
}

// newService creates a service of the rig's kind, live on build 1.
func (r *earlierWork) newService(t *testing.T) saveCell {
	t.Helper()
	c, _ := r.cell(t, tableSaveNamed(saveSetting))
	return c
}

// gitPush pushes the next commit to repository over the webhook, and answers
// its number.
func (r *earlierWork) gitPush(t *testing.T, repository string) int {
	t.Helper()
	r.pushed++
	r.push(r.pushed)
	body, err := json.Marshal(map[string]any{
		"ref": "refs/heads/main", "after": r.commit(r.pushed),
		"repository":  map[string]any{"clone_url": repository + ".git", "html_url": repository},
		"head_commit": map[string]string{"id": r.commit(r.pushed), "message": "ship", "timestamp": "2026-12-27T12:00:00Z"},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/git", strings.NewReader(string(body)))
	req.Header.Set("X-Hub-Signature-256", signGitWebhook(r.srv.WebhookSecret, body))
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-GitHub-Delivery", ids.New(ids.Workspace))
	got := httptest.NewRecorder()
	r.h.ServeHTTP(got, req)
	if got.Code != http.StatusOK {
		t.Fatalf("push = %d %s", got.Code, got.Body.String())
	}
	return r.pushed
}

// sourceBuild is a build of the rig's build source: its row, and the commit it
// builds.
type sourceBuild struct {
	store.Deploy
	n int
}

// trigger starts a build of the next commit that deploys as scope says, "" for
// the default.
func (r *earlierWork) trigger(t *testing.T, scope string) sourceBuild {
	t.Helper()
	r.pushed++
	r.push(r.pushed)
	body := `{}`
	if scope != "" {
		body = `{"deploy":` + scope + `}`
	}
	var answer any
	r.rest(t, http.MethodPost, "/v1/build-sources/"+r.source+"/builds", body, http.StatusCreated, &answer)
	return r.newest(t)
}

// newest is the source's newest build, which the operator starts, or holds
// behind the one in progress.
func (r *earlierWork) newest(t *testing.T) sourceBuild {
	t.Helper()
	b := sourceBuild{r.carrier().deploys(t)[0], r.pushed}
	if b.Status == store.DeployCreated {
		r.carrier().reportRelease(t, appv1alpha1.PhaseBuilding, b.Generation, metav1.ConditionFalse)
	}
	return b
}

// carrier is the rig's build source, whose deploys are its builds.
func (r *earlierWork) carrier() *saveTable {
	return &saveTable{groupDeployPG: groupDeployPG{r.buildSourcePG, r.source}}
}

// ends takes b live, and waits until its fan-out has deployed it.
func (r *earlierWork) ends(t *testing.T, b sourceBuild) {
	t.Helper()
	r.carrier().reportRelease(t, appv1alpha1.PhaseBuilding, b.Generation, metav1.ConditionFalse)
	r.carrier().live(t, b.Deploy, r.built(r.source, b.n))
	r.fannedOut(t, b.ID)
}

// fannedOut waits until the fan-out of the build source build that deploy id
// ran has ended.
func (f *buildSourcePG) fannedOut(t *testing.T, id string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var done bool
		if err := f.st.Pool.QueryRow(f.ctx, `SELECT fanned_out_at IS NOT NULL FROM deploys WHERE id = $1`, id).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the fan-out of build %s did not end", id)
		}
	}
}

// runsBuild checks that nothing waits behind c's deploy d, that the App asks for
// build n of the source, or commit n of its own repository, and that d goes
// live on it.
func (r *earlierWork) runsBuild(t *testing.T, c saveCell, d store.Deploy, n int) {
	t.Helper()
	if d = c.deploy(t, d.ID); d.Deferred {
		c.runWaiting(t, d.ID)
		d = c.deploy(t, d.ID)
	}
	for _, o := range c.deploys(t) {
		if o.ID != d.ID && o.Status == store.DeployQueued {
			t.Fatalf("deploy %+v waits behind %s, want nothing", o, d.ID)
		}
	}
	spec, asks := c.app(t, c.id).Spec, ""
	switch ref := spec.ReleaseConfig; {
	case ref != nil && ref.Generation == d.Generation:
		asks = ref.Image
	case spec.BuildSource != nil:
		asks = spec.BuildSource.Image
	default:
		asks = "builds " + spec.BuildCommit
	}
	if asks != r.image(c.name, n) && asks != r.built(r.source, n) && asks != "builds "+r.commit(n) {
		t.Fatalf("deploy %s asks for %s, want build %d", d.ID, asks, n)
	}
	c.adopt(t, r.image(c.name, n))
	c.live(t, d, r.image(c.name, n))
	r.named(t, c.id, d.ID, r.commit(n))
}

// canceledFor checks that REST, GraphQL and MCP list each of deploys of
// service as canceled, superseded by deploy id.
func (r *earlierWork) canceledFor(t *testing.T, service string, deploys []store.Deploy, id string) {
	t.Helper()
	type read struct {
		ID           string `json:"id"`
		Status       string `json:"status"`
		CancelReason string `json:"cancelReason"`
	}
	surfaces := map[string][]read{}
	var page []struct {
		Deploy read `json:"deploy"`
	}
	r.rest(t, http.MethodGet, "/v1/services/"+service+"/deploys?limit=100", "", http.StatusOK, &page)
	for _, d := range page {
		surfaces["REST"] = append(surfaces["REST"], d.Deploy)
	}
	for _, d := range gql(t, r.h, fmt.Sprintf(`{ deploys(serviceId:%q) { id status cancelReason } }`, service))["deploys"].([]any) {
		d := d.(map[string]any)
		reason, _ := d["cancelReason"].(string)
		surfaces["GraphQL"] = append(surfaces["GraphQL"], read{d["id"].(string), d["status"].(string), reason})
	}
	for _, d := range deploys {
		surfaces["MCP"] = append(surfaces["MCP"], callTool[read](t, r.session, "get_deploy", map[string]any{"serviceId": service, "deployId": d.ID}))
	}
	for on, listed := range surfaces {
		for _, d := range deploys {
			want := read{d.ID, store.DeployCanceled, "Superseded by " + id}
			if !slices.Contains(listed, want) {
				t.Errorf("%s does not list %+v among %+v", on, want, listed)
			}
		}
	}
}

// w34-routine/665: a build of a build source that started before a rollback,
// and ends after it, does not undo it. The deploys it had planned on the
// service, and those of a build queued behind it, end when the rollback is
// recorded, one that waits behind a deploy in progress included. A deploy of a
// chosen build (buildId) ends them too. Any other deploy runs a build older
// than the one in progress, whose deploy still follows it. The source's other
// services deploy the build either way, and a deploy the owner then asks for
// goes out on both.
//
// A push plans nothing: its build deploys the services whose auto-deploy is on
// when it ends (render.com/docs/build-reuse: "deploys each new build as soon as
// it's created"). A rollback has turned it off, and a chosen build has not.
func TestPGAnEarlierBuildEndsAfterARollback(t *testing.T) {
	const repository = "https://github.com/acme/mono"
	works := []struct {
		name  string
		plans int // the deploys it plans on the service
		start func(t *testing.T, r *earlierWork, web, other string) []sourceBuild
	}{
		{"a triggered build", 1, func(t *testing.T, r *earlierWork, _, _ string) []sourceBuild {
			return []sourceBuild{r.trigger(t, "")}
		}},
		{"a build of chosen services", 1, func(t *testing.T, r *earlierWork, web, other string) []sourceBuild {
			return []sourceBuild{r.trigger(t, fmt.Sprintf(`{"serviceScope":"custom","serviceIds":[%q,%q]}`, web, other))}
		}},
		{"a build and one queued behind it", 2, func(t *testing.T, r *earlierWork, _, _ string) []sourceBuild {
			return []sourceBuild{r.trigger(t, ""), r.trigger(t, "")}
		}},
		{"a build the services were linked during", 1, func(t *testing.T, r *earlierWork, web, other string) []sourceBuild {
			b := r.trigger(t, `{"serviceScope":"none"}`)
			var answer any
			r.rest(t, http.MethodPost, "/v1/build-sources/"+r.source+"/services",
				fmt.Sprintf(`{"serviceIds":[%q,%q],"deploy":{"serviceScope":"custom","serviceIds":[%q,%q]}}`, web, other, web, other), http.StatusOK, &answer)
			return []sourceBuild{b}
		}},
		{"a push's build", 0, func(t *testing.T, r *earlierWork, _, _ string) []sourceBuild {
			r.gitPush(t, repository)
			return []sourceBuild{r.newest(t)}
		}},
	}
	choices := []struct {
		name   string
		target bool // it runs build 1, and else the live one
		stays  bool // it ends the planned deploys
		make   func(t *testing.T, r *earlierWork, web saveCell, first sourceBuild)
	}{
		{"a rollback", true, true, func(t *testing.T, r *earlierWork, web saveCell, _ sourceBuild) {
			callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": web.id, "deployId": web.first.ID})
		}},
		{"a deploy of a chosen build", true, true, func(t *testing.T, r *earlierWork, web saveCell, first sourceBuild) {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": web.id, "buildId": store.DeployBuildID(first.ID)})
		}},
		{"a deploy", false, false, func(t *testing.T, r *earlierWork, web saveCell, _ sourceBuild) {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": web.id})
		}},
		{"a Restart", false, false, func(t *testing.T, r *earlierWork, web saveCell, _ sourceBuild) {
			callTool[any](t, r.session, "restart_service", map[string]any{"serviceId": web.id})
		}},
		{"an environment save", false, false, func(t *testing.T, r *earlierWork, web saveCell, _ sourceBuild) {
			gql(t, r.h, fmt.Sprintf(`mutation { patchServiceEnvironment(serviceId:%q, saveMode:"deploy", envVars:[{key:"B", value:%q}]) { rolledOut } }`, web.id, strconv.Itoa(r.pushed)))
		}},
	}
	for _, choice := range choices {
		for _, behind := range []bool{false, true} {
			name := choice.name
			if behind {
				name += " behind a deploy in progress"
			}
			t.Run(name, func(t *testing.T) {
				r := newEarlierWork(t, "linked")
				t.Parallel()
				first := r.newest(t)
				web, other := r.newService(t), r.newService(t)
				r.build(t, 2)
				current := 2
				for _, c := range []saveCell{web, other} {
					callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
					r.runsBuild(t, c, c.deploys(t)[0], current)
				}
				for _, work := range works {
					t.Run(work.name, func(t *testing.T) {
						web.autoDeployOn(t)
						other.autoDeployOn(t)
						var ahead store.Deploy
						if behind {
							callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": web.id})
							ahead = web.start(t)
						}
						builds := work.start(t, r, web.id, other.id)
						planned := slices.DeleteFunc(web.deploys(t), func(d store.Deploy) bool { return !d.AwaitingBuild })
						if len(planned) != work.plans {
							t.Fatalf("the build planned %+v, want %d deploys", planned, work.plans)
						}

						choice.make(t, r, web, first)
						chosen := web.deploys(t)[0]
						if slices.ContainsFunc(planned, func(d store.Deploy) bool { return d.ID == chosen.ID }) || (behind && chosen.Status != store.DeployQueued) {
							t.Fatalf("%s opened %+v, want a deploy of its own, queued behind the one in progress if any", choice.name, chosen)
						}
						runs := current
						if choice.target {
							runs = 1
						}
						if !behind {
							r.runsBuild(t, web, chosen, runs)
						}
						// A push's build reads auto-deploy when it ends.
						stays := choice.stays && (work.plans > 0 || !web.app(t, web.id).Spec.AutoDeploy)
						if choice.stays {
							r.canceledFor(t, web.id, planned, chosen.ID)
						}

						for _, b := range builds {
							r.ends(t, b)
							r.runsBuild(t, other, other.deploy(t, r.deployOf(t, other, b)), b.n)
							if !stays && !behind {
								r.runsBuild(t, web, web.deploy(t, r.deployOf(t, web, b)), b.n)
							}
						}
						if behind {
							web.adopt(t, r.image(web.name, current))
							web.live(t, ahead, r.image(web.name, current))
							last := chosen
							if !stays {
								r.canceledFor(t, web.id, []store.Deploy{chosen}, r.deployOf(t, web, builds[0]))
								newest := builds[len(builds)-1]
								last, runs = web.deploy(t, r.deployOf(t, web, newest)), newest.n
							}
							r.runsBuild(t, web, last, runs)
						}
						current = builds[len(builds)-1].n
						if stays {
							if got := web.deploy(t, chosen.ID); got.Status != store.DeployLive || web.deploys(t)[0].ID != chosen.ID {
								t.Fatalf("%s = %+v, and the newest deploy %+v; want it to stay live", choice.name, got, web.deploys(t)[0])
							}
						}

						// The owner's next deploys go out.
						for _, c := range []saveCell{web, other} {
							callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
							r.runsBuild(t, c, c.deploys(t)[0], current)
						}
					})
				}
				// So does a build that names a service just rolled back.
				choice.make(t, r, web, first)
				if chosen := web.deploys(t)[0]; choice.target {
					r.runsBuild(t, web, chosen, 1)
					b := r.trigger(t, fmt.Sprintf(`{"serviceScope":"custom","serviceIds":[%q]}`, web.id))
					r.ends(t, b)
					r.runsBuild(t, web, web.deploy(t, r.deployOf(t, web, b)), b.n)
				}
			})
		}
	}
}

// deployOf is the one deploy of c that ships build b.
func (r *earlierWork) deployOf(t *testing.T, c saveCell, b sourceBuild) string {
	t.Helper()
	ships := slices.DeleteFunc(c.deploys(t), func(d store.Deploy) bool { return d.BuildID != store.DeployBuildID(b.ID) })
	if len(ships) != 1 {
		t.Fatalf("deploys of build %s = %+v, want one", b.ID, ships)
	}
	return ships[0].ID
}

// w34-routine/665, for a service built from its own repository. The build in
// progress when the rollback is asked for goes live, and the rollback after it
// (Render's Wait). A build queued behind that one never starts. A push that
// arrives while the rollback waits, rolls out or is live opens no deploy: the
// rollback turned auto-deploy off. A deploy the owner asks for goes out, and so
// does a push once auto-deploy is on again.
func TestPGEarlierBuildsOfItsOwnRepositoryEndAfterARollback(t *testing.T) {
	const repository = "https://github.com/acme/web"
	for _, queued := range []bool{false, true} {
		name := "a build"
		if queued {
			name = "a build and one queued behind it"
		}
		t.Run(name, func(t *testing.T) {
			r := newEarlierWork(t, "docker")
			t.Parallel()
			web := r.newService(t)
			r.build(t, 2)
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": web.id})
			r.runsBuild(t, web, web.deploys(t)[0], 2)

			web.autoDeployOn(t)
			n := r.gitPush(t, repository)
			web.report(t, appv1alpha1.PhaseBuilding)
			building := web.deploys(t)[0]
			if building.Status != store.DeployBuildInProgress || building.Commit != r.commit(n) {
				t.Fatalf("the push's deploy = %+v, want it building commit %d", building, n)
			}
			web.adopt(t, r.image(web.name, n))
			var waiting []store.Deploy
			if queued {
				r.gitPush(t, repository)
				waiting = web.deploys(t)[:1]
			}

			callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": web.id, "deployId": web.first.ID})
			rollback := web.deploys(t)[0]
			if rollback.Trigger != store.TriggerRollback || rollback.Status != store.DeployQueued {
				t.Fatalf("the newest deploy = %+v, want the rollback, queued", rollback)
			}
			r.canceledFor(t, web.id, waiting, rollback.ID)
			pushOpensNothing := func(when string) {
				t.Helper()
				r.gitPush(t, repository)
				if newest := web.deploys(t)[0]; newest.ID != rollback.ID {
					t.Fatalf("a push while the rollback %s opened %+v", when, newest)
				}
			}
			pushOpensNothing("waits")

			web.live(t, building, r.image(web.name, n))
			web.runWaiting(t, rollback.ID)
			pushOpensNothing("starts")
			r.runsBuild(t, web, rollback, 1)
			pushOpensNothing("is live")
			if got := web.deploy(t, rollback.ID); got.Status != store.DeployLive {
				t.Fatalf("the rollback = %+v, want it to stay live", got)
			}

			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": web.id})
			r.runsBuild(t, web, web.deploys(t)[0], r.pushed)
			web.autoDeployOn(t)
			n = r.gitPush(t, repository)
			r.runsBuild(t, web, web.deploys(t)[0], n)
		})
	}
}

// w34-routine/665, for an image source: a new image deploys no service by
// itself, so one saved before a rollback, whose build ends after it, leaves the
// rollback live, and so does one saved after it. The next deploy of either
// service ships it.
func TestPGANewImageOfAnImageSourceLeavesARollbackLive(t *testing.T) {
	f := newBuildSourcePG(t)
	image := func(n int) string { return fmt.Sprintf("docker.io/acme/web@sha256:%064x", n) }
	var source struct {
		ID string `json:"id"`
	}
	f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":"src","image":{"ownerId":%q,"imageUrl":%q}}`, f.owner, f.owner, image(1)), http.StatusCreated, &source)
	f.serve(t, source.ID, image(1))
	saves := func(n int) {
		t.Helper()
		var answer any
		f.rest(t, http.MethodPatch, "/v1/build-sources/"+source.ID, fmt.Sprintf(`{"image":{"imageUrl":%q}}`, image(n)), http.StatusOK, &answer)
	}
	var services []groupDeployPG
	for _, name := range []string{"web", "other"} {
		var created struct {
			Service struct {
				ID string `json:"id"`
			} `json:"service"`
		}
		f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service","autoDeploy":"yes","serviceDetails":{"plan":"free","buildSourceId":%q}}`,
			f.owner, name, source.ID), http.StatusCreated, &created)
		f.serve(t, created.Service.ID, image(1))
		services = append(services, groupDeployPG{f, created.Service.ID})
	}
	web := services[0]
	first := web.deploys(t)[0]
	deploysBoth := func(n int) {
		t.Helper()
		for _, s := range services {
			callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
			if link := f.app(t, s.id).Spec.BuildSource; link == nil || link.Image != image(n) {
				t.Fatalf("the owner's deploy ships %+v, want image %d", link, n)
			}
			f.serve(t, s.id, image(n))
			if d := s.deploys(t)[0]; d.Status != store.DeployLive || d.BuildID == "" {
				t.Fatalf("the owner's deploy = %+v, want it live, naming its build", d)
			}
		}
	}
	saves(2)
	f.serve(t, source.ID, image(2))
	deploysBoth(2)

	for i, before := range []bool{true, false} {
		n := 3 + i
		if before {
			saves(n)
		}
		callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": web.id, "deployId": first.ID})
		f.serve(t, web.id, image(1))
		if !before {
			saves(n)
		}
		newest := []string{web.deploys(t)[0].ID, services[1].deploys(t)[0].ID}
		f.serve(t, source.ID, image(n))
		f.fannedOut(t, groupDeployPG{f, source.ID}.deploys(t)[0].ID)
		for i, s := range services {
			if d := s.deploys(t)[0]; d.ID != newest[i] || d.Status != store.DeployLive {
				t.Fatalf("image %d, saved before the rollback: %v, left %+v newest, want %s live", n, before, d, newest[i])
			}
		}
		if d := web.deploys(t)[0]; d.RollbackOf != first.ID {
			t.Fatalf("the service runs %+v, want its rollback", d)
		}
		deploysBoth(n)
	}
}
