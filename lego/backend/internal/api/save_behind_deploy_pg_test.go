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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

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
	leaveReleaseRecord(t, s.cl, a, d.Generation)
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
		repo  = tableRepo
		image = `"image":{"ownerId":%q,"imagePath":%q},"serviceDetails":{"plan":"free","runtime":"image"}`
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
				for _, save := range tableSaves {
					mutation := save.mutation
					if save.name == saveBuilds {
						mutation = service.buildSetting
					}
					static := service.kind == appv1alpha1.TypeStaticSite
					// A static site has no such setting, and a link rebuilds it
					// as a manual deploy does.
					if mutation == "" || (static && (save.name == saveSetting || save.name == saveStarts || save.name == saveLink)) ||
						(behind != rollback && save.name == saveLink) ||
						(service.name == "pinned-image" && save.name != saveSetting && save.name != saveGroup) {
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
					if save.name == saveGroup {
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
								c.autoDeployOn(t)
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
							if c.save == saveLink {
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
							if c.save == saveBuilds || c.static {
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

// The saves and the kinds of service the tables of w34-routine/649 and
// w6/m1170 cover. $n numbers a save, so that each changes something.
const (
	saveSetting = "a setting that builds nothing"
	saveStarts  = "a start command"
	saveBuilds  = "a setting that has to build"
	saveEnv     = "an environment save"
	saveGroup   = "a group's variable"
	saveLink    = "a linked group"
	saveMCP     = "an environment save over MCP"
	saveVar     = "a variable set over MCP"

	tableRepo = `"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",`
)

// tableSave is a kind of save, and the GraphQL mutation that makes it: none
// for a setting that has to build, which each kind of service has its own of.
type tableSave struct{ name, mutation string }

var tableSaves = []tableSave{
	{saveSetting, `setMaxShutdownDelay(id:$id, seconds:1$n) { id }`},
	{saveStarts, `setStartCommand(id:$id, command:"node other$n.js") { id }`},
	{saveBuilds, ""},
	{saveEnv, `patchServiceEnvironment(serviceId:$id, saveMode:"deploy", envVars:[{key:"B", value:"$n"}]) { rolledOut }`},
	{saveGroup, `patchEnvGroupEnvironment(id:$group, saveMode:"deploy", envVars:[{key:"A", value:"1$n"}]) { rolledOut }`},
	{saveLink, `linkEnvGroup(id:$group, serviceId:$id, deployMode:DEPLOY_ONLY) { deployId }`},
}

// tableSaveNamed is the save of tableSaves named name.
func tableSaveNamed(name string) tableSave {
	return tableSaves[slices.IndexFunc(tableSaves, func(s tableSave) bool { return s.name == name })]
}

// tableService is a kind of service of those tables: one built from its own
// repository with Docker or natively, one linked to a build source, and a
// prebuilt image. details is the create's body after its type; a linked
// service's names its build source, and a prebuilt image's its owner.
type tableService struct {
	name, details, buildSetting string
	native, linked, image       bool
}

var tableServices = []tableService{
	{name: "docker", details: tableRepo + `"serviceDetails":{"plan":"free","runtime":"docker"}`, buildSetting: `setRootDir(id:$id, rootDir:"dir$n") { id }`},
	{name: "native", native: true, details: tableRepo + `"serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`,
		buildSetting: `setBuildCommand(id:$id, command:"npm ci $n") { id }`},
	{name: "linked", linked: true, details: `"autoDeploy":"no","serviceDetails":{"plan":"free","buildSourceId":%q}`},
	{name: "image", image: true, details: `"image":{"ownerId":%q,"imagePath":"docker.io/library/nginx:1.27"},"serviceDetails":{"plan":"free","runtime":"image"}`},
}

// autoDeployOn turns the service's Auto-Deploy on, which a rollback turns off:
// a group's variable deploys only a service that has it on.
func (f groupDeployPG) autoDeployOn(t *testing.T) {
	t.Helper()
	gql(t, f.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:true) { id } }`, f.id))
}

// saveRig is a workspace of one kind of service, in a copy per cell of a
// table, whose builds are numbered: build n is commit n, a build source's
// build n and a prebuilt image's digest n.
type saveRig struct {
	*buildSourcePG
	// blueprint plans and approves Blueprint syncs in the rig's workspace.
	blueprint *agreementPG
	service   tableService
	source    string // the build source, for a linked service
	made      int    // the services made
	saves     int    // the saves made
}

func newSaveRig(t *testing.T, service tableService) *saveRig {
	t.Helper()
	a := newAgreementPG(t)
	r := &saveRig{buildSourcePG: a.buildSourcePG, blueprint: a, service: service}
	r.push(1)
	if service.linked {
		var created struct {
			ID string `json:"id"`
		}
		r.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":"src","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`, r.owner), http.StatusCreated, &created)
		r.source = created.ID
	}
	return r
}

func (r *saveRig) commit(n int) string { return fmt.Sprintf("%040x", n) }

func (r *saveRig) push(n int) {
	resolver := fixedCommitResolver{commit: store.CommitInfo{Hash: r.commit(n), Message: "ship"}}
	r.srv.Apps.Commits, r.srv.Deploys.Commits = resolver, resolver
}

func (r *saveRig) built(name string, n int) string {
	return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%064x", r.owner, name, n, n)
}

// image is the image build n of service name runs.
func (r *saveRig) image(name string, n int) string {
	if r.service.image {
		return fmt.Sprintf("docker.io/library/nginx@sha256:%064x", n)
	}
	return r.built(name, n)
}

// build makes build n the newest: commit n is pushed, and a build source
// builds it.
func (r *saveRig) build(t *testing.T, n int) {
	t.Helper()
	r.push(n)
	if !r.service.linked {
		return
	}
	if n > 1 {
		var answer any
		r.rest(t, http.MethodPost, "/v1/build-sources/"+r.source+"/builds", `{"deploy":{"serviceScope":"none"}}`, http.StatusCreated, &answer)
	}
	r.serve(t, r.source, r.built(r.source, n))
}

func (r *saveRig) group(t *testing.T, name string, links []string) string {
	t.Helper()
	return callTool[struct {
		ID string `json:"id"`
	}](t, r.session, "create_env_group", map[string]any{"name": "group-" + name, "envVars": []map[string]any{{"key": "A", "value": "1"}}, "serviceIds": links}).ID
}

// saveCell is one service of a table, which save makes.
type saveCell struct {
	*saveTable
	name, save, mutation, group string
	first                       store.Deploy
}

// mutation is the mutation that makes save on the rig's kind of service, ""
// when it has no such save.
func (r *saveRig) mutation(save tableSave) string {
	if save.name == saveBuilds {
		return r.service.buildSetting
	}
	return save.mutation
}

// cell creates a service for save, live on build 1: a group's variable on a
// group it links. It answers false when save has no such service.
func (r *saveRig) cell(t *testing.T, save tableSave) (saveCell, bool) {
	t.Helper()
	mutation := r.mutation(save)
	if mutation == "" {
		return saveCell{}, false
	}
	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	r.made++
	name := fmt.Sprintf("%s-%d", r.service.name, r.made)
	details := r.service.details
	if r.service.linked {
		details = fmt.Sprintf(details, r.source)
	} else if r.service.image {
		details = fmt.Sprintf(details, r.owner)
	}
	r.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service",%s}`, r.owner, name, details), http.StatusCreated, &created)
	c := saveCell{saveTable: &saveTable{groupDeployPG: groupDeployPG{r.buildSourcePG, created.Service.ID}}, name: name, save: save.name, mutation: mutation}
	c.first = c.deployed(t, r.image(name, 1))
	if save.name == saveGroup {
		c.group = r.group(t, name, []string{c.id})
		if d := c.deploys(t)[0]; d.ID != c.first.ID {
			c.deployed(t, r.image(name, 1))
		}
	}
	return c, true
}

// save makes c's save, a link on a group made for it, and answers the newest
// deploy.
func (r *saveRig) save(t *testing.T, c *saveCell) store.Deploy {
	t.Helper()
	if c.save == saveLink {
		c.group = r.group(t, fmt.Sprintf("%s-link-%d", c.name, r.saves), []string{})
	}
	r.saves++
	if c.save == saveVar {
		callTool[any](t, r.session, "set_env_var", map[string]any{"serviceId": c.id, "key": "B", "value": strconv.Itoa(r.saves)})
		return c.deploys(t)[0]
	}
	if c.save == saveMCP {
		callTool[any](t, r.session, "patch_service_environment", map[string]any{"serviceId": c.id, "saveMode": "deploy", "envVars": []map[string]any{{"key": "B", "value": strconv.Itoa(r.saves)}}})
		return c.deploys(t)[0]
	}
	gql(t, r.h, "mutation { "+strings.NewReplacer("$id", strconv.Quote(c.id), "$group", strconv.Quote(c.group), "$n", strconv.Itoa(r.saves)).Replace(c.mutation)+" }")
	return c.deploys(t)[0]
}

// ran checks that c's save, whose deploy is saved, runs want, and that its
// deploy goes live on build n and every surface names that build: its commit,
// or a prebuilt image's want.
func (r *saveRig) ran(t *testing.T, c saveCell, saved store.Deploy, n int, want string) {
	t.Helper()
	if got := c.runs(c.app(t, c.id)); got != want {
		t.Errorf("it runs %s, want %s", got, want)
	}
	c.live(t, c.deploy(t, saved.ID), r.image(c.name, n))
	named := r.commit(n)
	if r.service.image {
		named = want
	}
	r.named(t, c.id, saved.ID, named)
}

// named checks that every surface says deploy id of service ran want: its
// commit, or for a prebuilt image the image.
func (r *saveRig) named(t *testing.T, service, id, want string) {
	t.Helper()
	for on, byID := range r.shippedDeploys(t, service) {
		if got := byID[id]; (!r.service.image && got.Commit != want) || (r.service.image && !store.SameImageRef(got.Image, want)) || (r.service.linked && got.BuildID == "") {
			t.Errorf("%s says that deploy %s ran %+v; want %s", on, id, got, want)
		}
	}
}

// w6/m1170: a save after a standard deploy (a push, a manual deploy) that was
// canceled or failed, on a service live on its last standard deploy and on one
// live on a rollback. A canceled deploy never served, so a save that builds
// nothing runs the build that was live, and its deploy names that build: the
// rollback's, over a live rollback. By decision (docs/ADR004 § Saved settings
// and selected runtime configuration), a setting that has to build builds the
// pinned commit, and a setting after a failed deploy ships that deploy's code.
// An environment save and a group's change run the live build either way. The
// table is .pm/w6/done/m1170/README.md's.
func TestPGASaveAfterAStandardDeployThatNeverServed(t *testing.T) {
	const (
		whileBuilding = "canceled while it builds"
		whileRolling  = "canceled while it rolls out"
		failed        = "failed"
		nextImage     = "docker.io/library/nginx:1.29"
	)
	for _, service := range tableServices {
		for _, overRollback := range []bool{false, true} {
			name, live := service.name, 2
			if overRollback {
				name, live = name+" over a live rollback", 1
			}
			t.Run(name, func(t *testing.T) {
				r := newSaveRig(t, service)
				t.Parallel()
				type cell struct {
					saveCell
					ends string
				}
				r.build(t, 1)
				var cells []cell
				for _, save := range tableSaves {
					for _, ends := range []string{whileBuilding, whileRolling, failed} {
						if c, ok := r.cell(t, save); ok {
							cells = append(cells, cell{c, ends})
						}
					}
				}
				// Then build 2, which a standard deploy puts live, and the
				// rollback to build 1 over it.
				r.build(t, 2)
				for _, c := range cells {
					callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
					c.deployed(t, r.image(c.name, 2))
					if overRollback {
						callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
						rollback := c.start(t)
						c.adopt(t, r.image(c.name, 1))
						c.live(t, rollback, r.image(c.name, 1))
					}
					if !service.image {
						c.autoDeployOn(t)
					}
				}
				// And then build 3, which the standard deploy ahead of the save
				// runs: a new commit, a build source's new build, a new saved
				// image.
				r.build(t, 3)
				for _, c := range cells {
					t.Run(c.save+", the deploy ahead "+c.ends, func(t *testing.T) {
						if service.image {
							var answer any
							r.rest(t, http.MethodPatch, "/v1/services/"+c.id, fmt.Sprintf(`{"image":{"ownerId":%q,"imagePath":%q}}`, r.owner, nextImage), http.StatusOK, &answer)
						}
						callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
						var ahead store.Deploy
						if c.ends == whileBuilding {
							// The operator builds it, so its artifact stays the live one.
							ahead = c.deploys(t)[0]
							c.reportRelease(t, appv1alpha1.PhaseBuilding, ahead.Generation, metav1.ConditionFalse)
						} else {
							ahead = c.start(t)
							c.adopt(t, r.image(c.name, 3))
						}
						status := store.DeployCanceled
						if c.ends == failed {
							status = store.DeployUpdateFailed
							c.reportRelease(t, appv1alpha1.PhaseFailed, ahead.Generation, metav1.ConditionFalse)
						} else {
							callTool[any](t, r.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": ahead.ID})
							c.settleCanceled(t)
						}
						if d := c.deploy(t, ahead.ID); d.Status != status {
							t.Fatalf("the deploy ahead is %s (%s), want it %s", d.Status, d.CancelReason, status)
						}
						saved := r.save(t, &c.saveCell)
						if saved.ID == ahead.ID || saved.Deferred {
							t.Fatalf("the save's deploy = %+v, want one of its own that does not wait", saved)
						}

						leaves, want := live, r.image(c.name, live)
						switch {
						case c.save == saveBuilds:
							// The pinned commit, which a rollback since the last
							// standard deploy replaces unless the deploy failed.
							leaves = 3
							if overRollback && c.ends != failed {
								leaves = 1
							}
							want = "builds " + r.commit(leaves)
						case c.ends != failed || c.save == saveEnv || c.save == saveGroup || c.save == saveLink:
						case c.save == saveStarts && service.native:
							leaves, want = 3, "builds "+r.commit(3)
						case service.image:
							leaves, want = 3, nextImage
						default:
							leaves, want = 3, r.image(c.name, 3)
						}
						r.ran(t, c.saveCell, saved, leaves, want)
					})
				}
			})
		}
	}
}

// w7/127: under the Override policy a save cancels a rollback in progress, does
// not wait for it, and runs the build it was bringing back with the saved
// change, as Render's API was read to do
// (docs/render-artifacts/save-behind-a-push.md). Its deploy names that build. A
// setting that has to build builds that build's commit, and nothing else
// builds, whether or not the operator had adopted the rollback. A second save,
// which cancels the first one's deploy, runs it too, and so does a setting that
// builds once that is live. A deploy_only that had itself canceled the rollback
// changes none of that (w7/130). An image deploy in progress is canceled as
// well, and the build that was live runs (w6/445).
func TestPGASaveUnderOverrideBehindARollbackInProgress(t *testing.T) {
	const rollback, deployOnly, imageURL = "a rollback", "a deploy_only that canceled a rollback", "an imageUrl deploy"
	for _, service := range tableServices {
		t.Run(service.name, func(t *testing.T) {
			r := newSaveRig(t, service)
			t.Parallel()
			if err := r.st.SetOverlappingDeployPolicy(r.ctx, r.owner, store.OverlapOverride); err != nil {
				t.Fatal(err)
			}
			type cell struct {
				saveCell
				behind  string
				adopted bool
			}
			behinds := []string{rollback}
			switch {
			case service.image:
				behinds = append(behinds, imageURL)
			case !service.linked: // whose deploy_only is a standard deploy
				behinds = append(behinds, deployOnly)
			}
			r.build(t, 1)
			var cells []cell
			for _, save := range append(slices.Clone(tableSaves), tableSave{saveMCP, "over MCP"}, tableSave{saveVar, "over MCP"}) {
				for _, behind := range behinds {
					if save.name == saveVar && behind == imageURL {
						continue // it pulls the saved image, as a standard deploy does
					}
					for _, adopted := range []bool{false, true} {
						if c, ok := r.cell(t, save); ok {
							cells = append(cells, cell{c, behind, adopted})
						}
					}
				}
			}
			r.build(t, 2)
			for _, c := range cells {
				callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
				c.deployed(t, r.image(c.name, 2))
				if got := c.app(t, c.id).Labels[appv1alpha1.LabelOverlappingDeployPolicy]; got != appv1alpha1.OverlappingDeployPolicyOverride {
					t.Fatalf("the service's overlapping deploy policy = %q, want Override", got)
				}
			}
			for _, c := range cells {
				t.Run(fmt.Sprintf("%s behind %s, adopted %v", c.save, c.behind, c.adopted), func(t *testing.T) {
					runs := 1
					if c.behind == imageURL {
						runs = 3
						callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "imageUrl": "docker.io/library/nginx:1.29"})
					} else {
						callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
					}
					if c.behind == deployOnly {
						if c.adopted {
							c.start(t)
							c.adopt(t, r.image(c.name, runs))
						}
						callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "deployMode": "deploy_only"})
					}
					ahead := c.deploys(t)[0]
					if c.adopted {
						c.start(t)
						c.adopt(t, r.image(c.name, runs))
					}
					if !service.image {
						c.autoDeployOn(t)
					}
					n := 1
					if c.behind == imageURL {
						n = 2
					}
					want := r.image(c.name, n)
					if c.save == saveBuilds || (c.save == saveVar && !service.image && !service.linked) {
						want = "builds " + r.commit(n)
					}
					var saved store.Deploy
					for range 2 { // the second save cancels the first one's deploy
						saved = r.save(t, &c.saveCell)
						if saved.ID == ahead.ID || saved.Deferred {
							t.Fatalf("the save's deploy = %+v, want one of its own that does not wait", saved)
						}
						if d := c.deploy(t, ahead.ID); d.Status != store.DeployCanceled {
							t.Errorf("the deploy ahead is %s, want it canceled", d.Status)
						}
						if got := c.runs(c.app(t, c.id)); got != want {
							t.Errorf("the save runs %s, want %s", got, want)
						}
						ahead = saved
					}
					r.ran(t, c.saveCell, saved, n, want)
					if building := r.mutation(tableSaveNamed(saveBuilds)); building != "" && c.behind != imageURL {
						c.adopt(t, r.image(c.name, n))
						c.save, c.mutation = saveBuilds, building
						r.ran(t, c.saveCell, r.save(t, &c.saveCell), n, "builds "+r.commit(n))
					}
				})
			}
		})
	}
}

// w7/130: a deploy_only can select a build that never went live, the one a push
// it canceled had made. A save that cancels the deploy_only ships that build,
// or its commit when it has to build, over a live rollback too.
func TestPGASaveBehindADeployOnlyOfAPushThatNeverServed(t *testing.T) {
	for _, overRollback := range []bool{false, true} {
		t.Run(fmt.Sprintf("over a live rollback: %v", overRollback), func(t *testing.T) {
			r := newEarlierWork(t, "docker")
			t.Parallel()
			if err := r.st.SetOverlappingDeployPolicy(r.ctx, r.owner, store.OverlapOverride); err != nil {
				t.Fatal(err)
			}
			for _, save := range tableSaves {
				t.Run(save.name, func(t *testing.T) {
					r.push(1)
					c, _ := r.cell(t, save)
					r.push(2)
					callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
					c.deployed(t, r.image(c.name, 2))
					if overRollback {
						callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
						c.deployed(t, r.image(c.name, 1))
					}
					c.autoDeployOn(t) // for this service alone
					defer gql(t, r.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:false) { id } }`, c.id))

					n := r.ships(t, c)
					want := r.image(c.name, n)
					push := c.start(t)
					a := c.app(t, c.id)
					a.Status.ArtifactImage, a.Status.ArtifactFingerprint, a.Status.ReleaseArtifactFingerprint = want, "built", "built"
					if err := r.cl.Update(r.ctx, a); err != nil {
						t.Fatal(err)
					}
					c.adopt(t, want)
					callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "deployMode": "deploy_only"})
					if got := c.runs(c.app(t, c.id)); got != want || c.deploy(t, push.ID).Status != store.DeployCanceled {
						t.Fatalf("deploy_only runs %s, want %s in place of the push", got, want)
					}
					if c.save == saveBuilds {
						want = "builds " + r.commit(n)
					}
					r.ran(t, c, r.save(t, &c), n, want)
				})
			}
		})
	}
}

// w4/880: a setting that builds nothing, saved before the operator has picked
// up the deploy ahead, runs the build of that deploy. It chose its build before
// it waited, so it built the same commit again. Behind a Restart or an
// environment save the write waits for the operator; behind a deploy that
// selected no build it answers at once, and its deploy waits (w7/118).
func TestPGASaveBeforeTheDeployAheadIsAdoptedBuildsNothing(t *testing.T) {
	service := tableServices[0] // its own repository, with Docker
	aheads := []struct {
		name  string
		build int  // the build the deploy ahead runs
		waits bool // the save's deploy waits, not its write
		open  func(*testing.T, *saveRig, saveCell)
	}{
		{"a Restart", 2, false, func(t *testing.T, r *saveRig, c saveCell) {
			callTool[any](t, r.session, "restart_service", map[string]any{"serviceId": c.id})
		}},
		{"another setting", 2, true, func(t *testing.T, r *saveRig, c saveCell) {
			gql(t, r.h, fmt.Sprintf(`mutation { setHealthCheckPath(id:%q, path:"/up") { id } }`, c.id))
		}},
		{"an environment save", 2, false, func(t *testing.T, r *saveRig, c saveCell) {
			gql(t, r.h, fmt.Sprintf(`mutation { patchServiceEnvironment(serviceId:%q, saveMode:"deploy", envVars:[{key:"B", value:"1"}]) { rolledOut } }`, c.id))
		}},
		{"a new deploy", 3, true, func(t *testing.T, r *saveRig, c saveCell) {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
		}},
	}
	for _, save := range []tableSave{tableSaveNamed(saveSetting), {"a Docker Command", tableSaveNamed(saveStarts).mutation}} {
		for _, ahead := range aheads {
			t.Run(save.name+" behind "+ahead.name, func(t *testing.T) {
				r := newSaveRig(t, service)
				t.Parallel()
				r.build(t, 1)
				c, _ := r.cell(t, save)
				r.build(t, 2)
				callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
				c.deployed(t, r.image(c.name, 2))
				if ahead.build > 2 {
					r.build(t, ahead.build)
				}
				ahead.open(t, r, c)
				first := c.deploys(t)
				requested := c.app(t, c.id)

				// The operator takes the deploy ahead up while the save waits.
				adopted := make(chan error, 1)
				adopt := func() {
					time.Sleep(500 * time.Millisecond)
					live := &appv1alpha1.App{}
					if err := r.cl.Get(r.ctx, client.ObjectKeyFromObject(requested), live); err != nil {
						adopted <- err
						return
					}
					if live.Generation != requested.Generation {
						adopted <- fmt.Errorf("the save wrote generation %d before the operator picked up %d", live.Generation, requested.Generation)
						return
					}
					live.Status.Phase, live.Status.ReleaseGeneration, live.Status.ObservedGeneration = appv1alpha1.PhaseDeploying, first[0].Generation, live.Generation
					adopted <- r.cl.Update(r.ctx, live)
				}
				c.adopt(t, r.image(c.name, ahead.build))
				if ahead.waits {
					adopted <- nil
				} else {
					go adopt()
				}
				saved := r.save(t, &c)
				if saved.Deferred != ahead.waits {
					t.Fatalf("the save's deploy = %+v, want it waiting: %v", saved, ahead.waits)
				}
				if err := <-adopted; err != nil {
					t.Fatal(err)
				}
				if rows := c.deploys(t); len(rows) != len(first)+1 || saved.ID == first[0].ID || saved.Trigger != store.TriggerSettingsChange {
					t.Fatalf("the save left %d deploys, the newest %+v; want one more than %d", len(rows), saved, len(first))
				}
				c.live(t, first[0], r.image(c.name, ahead.build))
				if ahead.waits {
					c.runWaiting(t, saved.ID)
				}
				r.ran(t, c, saved, ahead.build, r.image(c.name, ahead.build))
			})
		}
	}
}
