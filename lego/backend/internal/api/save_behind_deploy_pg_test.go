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
	"net/http"
	"strconv"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// saveTable is one service of the table below, with the operator's part of
// each deploy played: what the operator last adopted and would rerun.
type saveTable struct {
	groupDeployPG
	static   bool
	adopted  appv1alpha1.AppSpec
	artifact string
}

// runs is what the operator runs for the release a requests: the image it
// selects, the saved image or linked build when the release has to take it
// again, a new build of the pinned commit, or the artifact it has.
func (s *saveTable) runs(a *appv1alpha1.App) string {
	switch ref := a.ActiveReleaseConfig(); {
	case ref != nil && ref.StaticPrefix == "":
		return ref.Image
	case a.Spec.Image != "":
		return a.Spec.Image
	case !appv1alpha1.SpecBuilds(s.adopted, a.Spec):
		return s.artifact
	case a.Spec.BuildSource != nil:
		return a.Spec.BuildSource.Image
	}
	return "builds " + a.Spec.BuildCommit
}

// adopt is the operator taking up the release requested last, on image.
func (s *saveTable) adopt(t *testing.T, image string) {
	s.adopted, s.artifact = *s.app(t, s.id).Spec.DeepCopy(), image
}

// live is the operator serving deploy d on image, and the control plane
// recording it.
func (s *saveTable) live(t *testing.T, d store.Deploy, image string) {
	t.Helper()
	a := s.app(t, s.id)
	if s.static {
		rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.StaticPublicationRecordName(a.Name, d.Generation), Namespace: a.Namespace,
			OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: a.Name, UID: a.UID, Controller: new(true)}}},
			Data: map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: fmt.Appendf(nil, "%s/%s/rev-%d/", s.owner, a.Name, d.Generation)}}
		if err := s.cl.Create(s.ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	a.Status.ActiveRevision, a.Status.Image = fmt.Sprintf("rev-%d", d.Generation), image
	if err := s.cl.Update(s.ctx, a); err != nil {
		t.Fatal(err)
	}
	s.reportRelease(t, appv1alpha1.PhaseRunning, d.Generation, metav1.ConditionTrue)
	if d := s.deploy(t, d.ID); d.Status != store.DeployLive {
		t.Fatalf("deploy %s is %s (%s), want it live", d.ID, d.Status, d.CancelReason)
	}
}

// deployed takes the newest deploy live on image, and answers it.
func (s *saveTable) deployed(t *testing.T, image string) store.Deploy {
	t.Helper()
	d := s.deploys(t)[0]
	s.adopt(t, image)
	s.live(t, d, image)
	return d
}

// w34-routine/649: a save runs the build the service runs once the deploy
// ahead of it has ended, and one that has to build builds that build's commit:
// the rollback's or image deploy's when it went live, else the one still live.
// It does not matter whether that deploy had ended when the save was made: a
// save made while it rolls out waits, and decides when it runs. Its deploy
// names what it runs.
//
// The table is the note's (.pm/w34-routine/done/649.md): every kind of save,
// on every kind of service, behind a rollback, a Restart and an image deploy
// that is live, canceled or failed, before the save or after it.
func TestPGASaveRunsWhatTheDeployAheadLeaves(t *testing.T) {
	const (
		repo    = `"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",`
		image   = `"image":{"ownerId":%q,"imagePath":%q},"serviceDetails":{"plan":"free","runtime":"image"}`
		group   = "a group's variable"
		link    = "a linked group"
		setting = "a setting that builds nothing"
		builds  = "a setting that has to build"
	)
	pulled := func(_ string, n int) string {
		return "docker.io/library/nginx@sha256:" + strings.Repeat(fmt.Sprint(n), 64)
	}
	services := []struct {
		name, kind, details string
		buildSetting        string
		linked, image       bool
	}{
		{name: "docker", details: repo + `"serviceDetails":{"plan":"free","runtime":"docker"}`, buildSetting: `setRootDir(id:$id, rootDir:"dir$n") { id }`},
		{name: "native", details: repo + `"serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`,
			buildSetting: `setBuildCommand(id:$id, command:"npm ci $n") { id }`},
		{name: "static", kind: appv1alpha1.TypeStaticSite, details: repo + `"serviceDetails":{"buildCommand":"npm run build","publishPath":"dist"}`,
			buildSetting: `setBuildCommand(id:$id, command:"npm ci $n") { id }`},
		{name: "linked", details: `"autoDeploy":"no","serviceDetails":{"plan":"free","buildSourceId":%q}`, linked: true},
		{name: "image", details: fmt.Sprintf(strings.ReplaceAll(image, "%q}", "%%q}"), "$owner"), image: true},
		// Its rollback runs the image it saved, a digest.
		{name: "pinned-image", image: true},
	}
	saves := []struct{ name, mutation string }{
		{setting, `setMaxShutdownDelay(id:$id, seconds:1$n) { id }`},
		{"a start command", `setStartCommand(id:$id, command:"node other$n.js") { id }`},
		{builds, ""},
		{"an environment save", `patchServiceEnvironment(serviceId:$id, saveMode:"deploy", envVars:[{key:"B", value:"$n"}]) { rolledOut }`},
		{group, `patchEnvGroupEnvironment(id:$group, saveMode:"deploy", envVars:[{key:"A", value:"1$n"}]) { rolledOut }`},
		{link, `linkEnvGroup(id:$group, serviceId:$id, deployMode:DEPLOY_ONLY) { deployId }`},
	}
	const rollback, restart, imageURL = "a rollback", "a Restart", "an imageUrl deploy"

	for _, service := range services {
		for _, behind := range []string{rollback, restart, imageURL} {
			if (behind == imageURL && !service.image) || (behind != rollback && service.name == "pinned-image") {
				continue
			}
			t.Run(service.name+" behind "+behind, func(t *testing.T) {
				f := newBuildSourcePG(t, func(d *Deps) { d.EnvGroupsStore, d.Secrets = d.Store.(*store.PGStore), newMemSecretStore() })
				t.Parallel()
				commit := func(n int) string { return strings.Repeat(fmt.Sprint(n), 40) }
				push := func(n int) {
					resolver := fixedCommitResolver{commit: store.CommitInfo{Hash: commit(n), Message: "ship"}}
					f.srv.Apps.Commits, f.srv.Deploys.Commits = resolver, resolver
				}
				built := func(name string, n int) string {
					return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%s", f.owner, name, n, strings.Repeat(fmt.Sprint(n), 64))
				}
				var created struct {
					ID      string `json:"id"`
					Service struct {
						ID string `json:"id"`
					} `json:"service"`
				}
				var answer any
				var source string
				push(1)
				if service.linked {
					f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":"src","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`, f.owner), http.StatusCreated, &created)
					source = created.ID
				}
				sourceBuild := func(n int) {
					push(n)
					if !service.linked {
						return
					}
					if n > 1 {
						f.rest(t, http.MethodPost, "/v1/build-sources/"+source+"/builds", `{"deploy":{"serviceScope":"none"}}`, http.StatusCreated, &answer)
					}
					f.serve(t, source, built(source, n))
				}

				newGroup := func(t *testing.T, name string, links []string) string {
					t.Helper()
					return callTool[struct {
						ID string `json:"id"`
					}](t, f.session, "create_env_group", map[string]any{"name": "group-" + name, "envVars": []map[string]any{{"key": "A", "value": "1"}}, "serviceIds": links}).ID
				}

				// Every service of the kind first runs build 1.
				sourceBuild(1)
				n := 0
				type cell struct {
					*saveTable
					save, mutation, group string
					first                 store.Deploy
					image                 func(int) string
				}
				var cells []cell
				for _, save := range saves {
					mutation := save.mutation
					if save.name == builds {
						mutation = service.buildSetting
					}
					static := service.kind == appv1alpha1.TypeStaticSite
					// A static site has no such setting, and a link rebuilds it
					// as a manual deploy does.
					if mutation == "" || (static && (save.name == setting || save.name == "a start command" || save.name == link)) ||
						(behind != rollback && save.name == link) ||
						(service.name == "pinned-image" && save.name != setting && save.name != group) {
						continue
					}
					n++
					name := fmt.Sprintf("%s-%d", service.name, n)
					details, kind := service.details, service.kind
					switch {
					case service.linked:
						details = fmt.Sprintf(details, source)
					case service.image:
						saved := "docker.io/library/nginx:1.27"
						if service.name == "pinned-image" {
							saved = pulled("", 1)
						}
						details = fmt.Sprintf(image, f.owner, saved)
					}
					if kind == "" {
						kind = appv1alpha1.TypeWebService
					}
					f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":%q,%s}`, f.owner, name, kind, details), http.StatusCreated, &created)
					c := cell{saveTable: &saveTable{groupDeployPG: groupDeployPG{f, created.Service.ID}, static: kind == appv1alpha1.TypeStaticSite}, save: save.name, mutation: mutation}
					c.image = func(n int) string { return built(name, n) }
					if service.image {
						c.image = func(n int) string { return pulled("", n) }
					}
					c.first = c.deployed(t, c.image(1))
					if save.name == group {
						c.group = newGroup(t, name, []string{c.id})
						if d := c.deploys(t)[0]; d.ID != c.first.ID {
							c.deployed(t, c.image(1))
						}
					}
					cells = append(cells, c)
				}
				// And then build 2, which is live when the deploy ahead starts.
				sourceBuild(2)

				for _, c := range cells {
					ran := map[string]string{} // the commit or image each save's deploy runs
					for i, ends := range []struct {
						status string
						before bool // it had ended when the save was made
					}{
						{store.DeployLive, true}, {store.DeployCanceled, true}, {store.DeployUpdateFailed, true},
						{store.DeployLive, false}, {store.DeployCanceled, false}, {store.DeployUpdateFailed, false},
					} {
						if behind == restart && ends.before {
							continue // it runs the build that was live
						}
						when := "behind"
						if ends.before {
							when = "after"
						}
						t.Run(fmt.Sprintf("%s %s %s, %s", c.save, when, behind, ends.status), func(t *testing.T) {
							args := map[string]any{"serviceId": c.id}
							if service.image {
								args["imageUrl"] = "docker.io/library/nginx:1.28"
							}
							callTool[any](t, f.session, "trigger_deploy", args)
							c.deployed(t, c.image(2))

							leaves := 2
							switch behind {
							case rollback:
								leaves = 1
								callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
							case restart:
								callTool[any](t, f.session, "restart_service", map[string]any{"serviceId": c.id})
							case imageURL:
								leaves = 3
								args["imageUrl"] = "docker.io/library/nginx:1.29"
								callTool[any](t, f.session, "trigger_deploy", args)
							}
							ahead := c.start(t)
							c.adopt(t, c.image(leaves))
							if !service.image {
								// The rollback turned it off, and a group's variable
								// deploys only a service that has it on.
								gql(t, f.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:true) { id } }`, c.id))
							}
							end := func() {
								switch ends.status {
								case store.DeployLive:
									c.live(t, ahead, c.image(leaves))
								case store.DeployCanceled:
									callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": ahead.ID})
									c.settleCanceled(t)
								default:
									c.reportRelease(t, appv1alpha1.PhaseFailed, ahead.Generation, metav1.ConditionFalse)
								}
								if d := c.deploy(t, ahead.ID); d.Status != ends.status {
									t.Fatalf("the deploy ahead is %s (%s), want it %s", d.Status, d.CancelReason, ends.status)
								}
							}
							if ends.before {
								end()
							}
							if c.save == link {
								c.group = newGroup(t, fmt.Sprintf("%s-%d", c.id, i), []string{})
							}
							gql(t, f.h, "mutation { "+strings.NewReplacer("$id", strconv.Quote(c.id), "$group", strconv.Quote(c.group), "$n", strconv.Itoa(i)).Replace(c.mutation)+" }")
							saved := c.deploys(t)[0]
							if saved.ID == ahead.ID {
								t.Fatal("the save opened no deploy")
							}
							if !ends.before {
								if saved.Status != store.DeployQueued {
									t.Fatalf("the save's deploy = %+v, want it queued behind the deploy in progress", saved)
								}
								if ref := c.app(t, c.id).Spec.ReleaseConfig; saved.Deferred && (ref == nil || ref.Generation != ahead.Generation) {
									t.Errorf("the save that waits left the App selecting %+v, want the deploy in progress's selection", ref)
								}
								end()
								if c.deploy(t, saved.ID).Deferred {
									c.runWaiting(t, saved.ID)
								}
							}

							if ends.status != store.DeployLive {
								leaves = 2
							}
							want := c.image(leaves)
							if c.save == builds || c.static {
								want = "builds " + commit(leaves)
							}
							if got := c.runs(c.app(t, c.id)); got != want {
								t.Errorf("it runs %s, want %s", got, want)
							}
							ran[saved.ID] = commit(leaves)
							if service.image {
								ran[saved.ID] = c.image(leaves)
							}
							c.live(t, c.deploy(t, saved.ID), c.image(leaves))
						})
					}
					for on, byID := range f.shippedDeploys(t, c.id) {
						for id, want := range ran {
							if got := byID[id]; (!service.image && got.Commit != want) || (service.image && !store.SameImageRef(got.Image, want)) || (service.linked && got.BuildID == "") {
								t.Errorf("%s says that %s behind %s, %s, ran %+v; want %s", on, c.save, behind, id, got, want)
							}
						}
					}
				}
			})
		}
	}
}

// While a setting waits for a rollback in progress, every surface reads it as
// applying. Canceling its deploy ends that deploy alone: the rollback goes on,
// and the setting stays saved. Each newer save takes the place of the waiting
// one and ships what it had to, except that an environment "Save and deploy"
// builds nothing and leaves a build setting for the next deploy.
func TestPGASettingWaitsForTheRollbackInProgress(t *testing.T) {
	f := newBuildSourcePG(t, func(d *Deps) { d.EnvGroupsStore, d.Secrets = d.Store.(*store.PGStore), newMemSecretStore() })
	commit := func(n int) string { return strings.Repeat(fmt.Sprint(n), 40) }
	push := func(n int) {
		resolver := fixedCommitResolver{commit: store.CommitInfo{Hash: commit(n), Message: "ship"}}
		f.srv.Apps.Commits, f.srv.Deploys.Commits = resolver, resolver
	}
	image := func(n int) string {
		return fmt.Sprintf("zot.bex-registry.svc:5000/%s/web:gen-%d@sha256:%s", f.owner, n, strings.Repeat(fmt.Sprint(n), 64))
	}
	push(1)
	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":"web","repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no","type":"web_service","serviceDetails":{"plan":"free","runtime":"docker"}}`,
		f.owner), http.StatusCreated, &created)
	s := &saveTable{groupDeployPG: groupDeployPG{f, created.Service.ID}}
	first := s.deployed(t, image(1))
	push(2)
	callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
	s.deployed(t, image(2))
	group := callTool[struct {
		ID string `json:"id"`
	}](t, f.session, "create_env_group", map[string]any{"name": "shared", "envVars": []map[string]any{{"key": "A", "value": "1"}}, "serviceIds": []string{}}).ID

	save := func(mutation string) store.Deploy {
		t.Helper()
		gql(t, f.h, "mutation { "+strings.NewReplacer("$id", strconv.Quote(s.id), "$group", strconv.Quote(group)).Replace(mutation)+" }")
		return s.deploys(t)[0]
	}
	rollBack := func() store.Deploy {
		t.Helper()
		callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
		return s.start(t)
	}
	// applying is whether each surface reads the saved changes as undeployed,
	// which the operator reports, and as applying.
	applying := func(when string, want bool) {
		t.Helper()
		a := s.app(t, s.id)
		a.Status.UndeployedChanges = true
		if err := f.cl.Update(f.ctx, a); err != nil {
			t.Fatal(err)
		}
		type read struct {
			UndeployedChanges, UndeployedChangesApplying bool
		}
		reads := map[string]read{"MCP": callTool[read](t, f.session, "get_service", map[string]any{"serviceId": s.id})}
		var rest read
		f.rest(t, http.MethodGet, "/v1/services/"+s.id, "", http.StatusOK, &rest)
		reads["REST"] = rest
		q := gql(t, f.h, fmt.Sprintf(`{ service(id:%q) { undeployedChanges undeployedChangesApplying } }`, s.id))["service"].(map[string]any)
		reads["GraphQL"] = read{q["undeployedChanges"] == true, q["undeployedChangesApplying"] == true}
		for on, got := range reads {
			if got != (read{true, want}) {
				t.Errorf("%s, %s reads %+v, want undeployed and applying %v", when, on, got, want)
			}
		}
	}

	rollback := rollBack()
	applying("before the save", false)
	delay := save(`setMaxShutdownDelay(id:$id, seconds:60) { id }`)
	if delay.Trigger != store.TriggerSettingsChange || !delay.Deferred {
		t.Fatalf("the setting's deploy = %+v, want it waiting", delay)
	}
	applying("while it waits", true)
	callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": delay.ID})
	if d := s.deploy(t, rollback.ID); d.Status != store.DeployUpdateInProgress {
		t.Fatalf("canceling the setting's deploy left the rollback %s (%s), want it in progress", d.Status, d.CancelReason)
	}
	applying("once it is canceled", false)
	callTool[any](t, f.session, "restart_service", map[string]any{"serviceId": s.id})
	applying("while a Restart waits, which runs what is running", false)
	callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": s.deploys(t)[0].ID})
	if got := s.app(t, s.id).Spec.MaxShutdownDelaySeconds; got == nil || *got != 60 {
		t.Fatalf("the saved delay = %v, want 60", got)
	}
	s.live(t, rollback, image(1))

	// ends fails the rollback, runs the save that waits last and answers it.
	ends := func(rollback store.Deploy, waiting store.Deploy) store.Deploy {
		t.Helper()
		s.reportRelease(t, appv1alpha1.PhaseFailed, rollback.Generation, metav1.ConditionFalse)
		s.runWaiting(t, waiting.ID)
		return s.deploy(t, waiting.ID)
	}
	standard := func() {
		t.Helper()
		callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
		s.deployed(t, image(2))
	}
	var named string // the deploy of a setting that waited and then ran
	for _, tc := range []struct {
		name   string
		saves  []string
		builds bool
	}{
		{"a delay after a root directory", []string{`setRootDir(id:$id, rootDir:"a") { id }`, `setMaxShutdownDelay(id:$id, seconds:70) { id }`}, true},
		{"a group's link after a root directory", []string{`setRootDir(id:$id, rootDir:"b") { id }`, `linkEnvGroup(id:$group, serviceId:$id, deployMode:DEPLOY_ONLY) { deployId }`}, true},
		{"two delays", []string{`setMaxShutdownDelay(id:$id, seconds:80) { id }`, `setMaxShutdownDelay(id:$id, seconds:90) { id }`}, false},
		{"an environment save after a root directory", []string{`setRootDir(id:$id, rootDir:"c") { id }`,
			`patchServiceEnvironment(serviceId:$id, saveMode:"deploy", envVars:[{key:"B", value:"1"}]) { rolledOut }`}, false},
	} {
		standard()
		rollback := rollBack()
		var last store.Deploy
		for _, m := range tc.saves {
			if last.ID != "" && s.deploy(t, last.ID).Status != store.DeployQueued {
				t.Fatalf("%s: the first save's deploy = %+v, want it queued", tc.name, s.deploy(t, last.ID))
			}
			last = save(m)
		}
		ran := ends(rollback, last)
		a := s.app(t, s.id)
		if got, want := a.ActiveReleaseConfig(), !tc.builds; (got != nil) != want || (want && got.Image != image(2)) || a.Spec.BuildCommit != commit(2) || ran.Commit != commit(2) {
			t.Errorf("%s: its deploy selects %+v, pins %q and names %q; want the live build's commit, built %v", tc.name, got, a.Spec.BuildCommit, ran.Commit, tc.builds)
		}
		s.live(t, ran, image(2))
		if tc.name == "two delays" {
			named = ran.ID
		}
	}
	if root := s.app(t, s.id).Spec.RootDir; root != "c" {
		t.Errorf("the root directory the environment save left waiting = %q, want it saved", root)
	}

	var page []struct {
		Event struct {
			Type    string `json:"type"`
			Details struct {
				DeployID string `json:"deployId"`
				Trigger  struct {
					UpdatedProperty string `json:"updatedProperty"`
				} `json:"trigger"`
			} `json:"details"`
		} `json:"event"`
	}
	f.rest(t, http.MethodGet, "/v1/services/"+s.id+"/events?type=deploy_started&limit=100", "", http.StatusOK, &page)
	for _, e := range page {
		if e.Event.Details.DeployID == named && e.Event.Details.Trigger.UpdatedProperty == "Max shutdown delay" {
			return
		}
	}
	t.Errorf("no event of the setting's deploy %s names the setting, among %d", named, len(page))
}
