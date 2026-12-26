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

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/642: after a rollback, a setting saved in the dashboard keeps the
// code the rollback brought back. A native service's start command reruns the
// live build, and a setting that has to build builds the live deploy's commit,
// which the deploy names on every surface. Before, both built the commit the
// rollback undid, and the deploy named the other.
func TestPGASettingSavedAfterARollbackKeepsItsCommit(t *testing.T) {
	f := newBuildSourcePG(t)
	older := store.CommitInfo{Hash: strings.Repeat("c", 40), Message: "older"}
	newest := store.CommitInfo{Hash: strings.Repeat("0", 40), Message: "newest"}

	for _, service := range []struct{ name, body string }{
		{"native", `"type":"web_service","serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`},
		{"static", `"type":"static_site","serviceDetails":{"buildCommand":"npm run build","publishPath":"dist"}`},
	} {
		t.Run(service.name, func(t *testing.T) {
			name := "rolled-back-" + service.name
			image := func(n int) string {
				return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%s", f.owner, name, n, strings.Repeat(fmt.Sprint(n), 64))
			}
			deployAt := func(commit store.CommitInfo) {
				f.srv.Apps.Commits = fixedCommitResolver{commit: commit}
				f.srv.Deploys.Commits = fixedCommitResolver{commit: commit}
			}
			var id string
			// live takes the newest deploy live on image and answers it. A
			// static site's operator records where the release published.
			live := func(image string) store.Deploy {
				t.Helper()
				a := f.app(t, id)
				if service.name == "static" {
					rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.StaticPublicationRecordName(a.Name, a.Generation), Namespace: a.Namespace,
						OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: a.Name, UID: a.UID, Controller: new(true)}}},
						Data: map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: fmt.Appendf(nil, "%s/%s/rev-%d/", f.owner, a.Name, a.Generation)}}
					if err := f.cl.Create(f.ctx, rec); err != nil {
						t.Fatal(err)
					}
				}
				f.serve(t, id, image)
				rows, err := f.st.ListDeploys(f.ctx, id, store.DeployFilter{})
				if err != nil || len(rows) == 0 || rows[0].Status != store.DeployLive {
					t.Fatalf("deploys = %+v, %v; want the newest live", rows, err)
				}
				return rows[0]
			}
			// expect checks the release the newest deploy opened: the image it
			// reruns ("" when it builds) and the commit it checks out.
			expect := func(what, reruns, builds string) {
				t.Helper()
				a := f.app(t, id)
				selected := ""
				if ref := a.ActiveReleaseConfig(); ref != nil {
					selected = ref.Image
				}
				if selected != reruns || (reruns == "" && a.Spec.BuildCommit != builds) {
					t.Errorf("%s: the release selects %q and checks out %q, want %q and %q", what, selected, a.Spec.BuildCommit, reruns, builds)
				}
			}
			save := func(field, value string) {
				t.Helper()
				gql(t, f.h, fmt.Sprintf(`mutation { %s(id:%q, command:%q) { id } }`, field, id, value))
			}
			var answer map[string]any
			rollback := func(to store.Deploy) store.Deploy {
				t.Helper()
				f.rest(t, http.MethodPost, "/v1/services/"+id+"/rollback", fmt.Sprintf(`{"deployId":%q}`, to.ID), http.StatusCreated, &answer)
				return live(to.ResolvedImage)
			}

			deployAt(older)
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",%s}`,
				f.owner, name, service.body), http.StatusCreated, &created)
			id = created.Service.ID
			first := live(image(1))
			deployAt(newest)
			f.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &answer)
			undone := live(image(2))

			ran := map[string]string{first.ID: older.Hash, undone.ID: newest.Hash, rollback(first).ID: older.Hash}
			if service.name == "native" {
				gql(t, f.h, fmt.Sprintf(`mutation { setMaxShutdownDelay(id:%q, seconds:60) { id } }`, id))
				expect("a shutdown delay", "", newest.Hash) // it builds nothing, so the pin is not read
				ran[live(image(1)).ID] = older.Hash
				save("setStartCommand", "node ./app.js")
				expect("a start command", image(1), "")
				ran[live(image(1)).ID] = older.Hash
				save("setStartCommand", "node ./app.js --again")
				expect("a second start command", image(1), "")
				ran[live(image(1)).ID] = older.Hash
			}
			save("setBuildCommand", "npm ci")
			expect("a build command", "", older.Hash)
			ran[live(image(3)).ID] = older.Hash
			// The rollback stands until a standard deploy, which builds the
			// branch again.
			save("setBuildCommand", "npm ci --omit=dev")
			expect("a second build command", "", older.Hash)
			ran[live(image(4)).ID] = older.Hash
			f.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &answer)
			expect("a standard deploy", "", newest.Hash)
			ran[live(image(5)).ID] = newest.Hash
			save("setBuildCommand", "npm install")
			expect("a build command after it", "", newest.Hash)
			ran[live(image(6)).ID] = newest.Hash

			for on, byID := range f.shippedDeploys(t, id) {
				if len(byID) != len(ran) {
					t.Errorf("%s lists %d deploys, want %d", on, len(byID), len(ran))
				}
				for deploy, commit := range ran {
					if got := byID[deploy].Commit; got != commit {
						t.Errorf("%s says %s runs %q, want %q", on, deploy, got, commit)
					}
				}
			}
		})
	}
}

// w34-routine/647: a rollback that was canceled or failed never served, so a
// change saved after it runs what is still live, and its deploy names that
// commit or build. On a service built from its repository a setting that builds
// nothing ran the rollback's build, which the operator keeps as the App's
// artifact however that release ended. A setting, an environment save and an
// environment group's change agree on every kind of service.
func TestPGAChangeAfterARollbackThatNeverServedRunsTheLiveBuild(t *testing.T) {
	f := newBuildSourcePG(t, func(d *Deps) { d.EnvGroupsStore, d.Secrets = d.Store.(*store.PGStore), newMemSecretStore() })
	push := func(n int) {
		resolver := fixedCommitResolver{commit: store.CommitInfo{Hash: strings.Repeat(fmt.Sprint(n), 40), Message: "ship"}}
		f.srv.Apps.Commits, f.srv.Deploys.Commits = resolver, resolver
	}
	built := func(name string, n int) string {
		return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%s", f.owner, name, n, strings.Repeat(fmt.Sprint(n), 64))
	}
	pulled := func(_ string, n int) string {
		return "docker.io/library/nginx@sha256:" + strings.Repeat(fmt.Sprint(n), 64)
	}
	call := func(t *testing.T, tool string, args map[string]any) {
		t.Helper()
		if res, err := f.session.CallTool(f.ctx, &mcp.CallToolParams{Name: tool, Arguments: args}); err != nil || res.IsError {
			t.Fatalf("%s = %+v, %v", tool, res, err)
		}
	}
	var created struct {
		ID      string `json:"id"`
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	var answer any
	const repo = `"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",`

	for _, service := range []struct {
		name, details string
		linked        bool // to a build source
		ran           func(name string, n int) string
	}{
		{name: "docker", details: repo + `"serviceDetails":{"plan":"free","runtime":"docker"}`, ran: built},
		{name: "native", details: repo + `"serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`, ran: built},
		{name: "linked", details: `"autoDeploy":"no","serviceDetails":{"plan":"free","buildSourceId":%q}`, linked: true, ran: built},
		{name: "image", details: `"image":{"ownerId":"` + f.owner + `","imagePath":"docker.io/library/nginx:1.27"},"serviceDetails":{"plan":"free","runtime":"image"}`, ran: pulled},
	} {
		for _, ends := range []string{store.DeployCanceled, store.DeployUpdateFailed} {
			t.Run(service.name+" "+ends, func(t *testing.T) {
				name := service.name + "-" + strings.ReplaceAll(ends, "_", "-")
				image := func(n int) string { return service.ran(name, n) }
				push(1)
				details := service.details
				var source string
				if service.linked {
					f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":%q,"git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`,
						f.owner, "src-"+name), http.StatusCreated, &created)
					source, details = created.ID, fmt.Sprintf(details, created.ID)
					f.serve(t, source, built(source, 1))
				}
				f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service",%s}`, f.owner, name, details), http.StatusCreated, &created)
				s := groupDeployPG{f, created.Service.ID}
				f.serve(t, s.id, image(1))
				first := s.deploys(t)[0]

				push(2)
				args := map[string]any{"serviceId": s.id}
				if service.linked {
					f.rest(t, http.MethodPost, "/v1/build-sources/"+source+"/builds", `{"deploy":{"serviceScope":"none"}}`, http.StatusCreated, &answer)
					f.serve(t, source, built(source, 2))
				} else if service.name == "image" {
					args["imageUrl"] = "docker.io/library/nginx:1.28"
				}
				call(t, "trigger_deploy", args)
				f.serve(t, s.id, image(2))
				live := s.deploys(t)[0]
				if service.name != "image" && live.Commit == first.Commit {
					t.Fatalf("both deploys ran commit %q", live.Commit)
				}
				group := callTool[struct {
					ID string `json:"id"`
				}](t, f.session, "create_env_group", map[string]any{"name": "group-" + name, "envVars": []map[string]any{{"key": "A", "value": "1"}}}).ID

				runsLive := map[string]bool{live.ID: true}
				for _, change := range []struct{ what, mutation string }{
					{"a shutdown delay", `setMaxShutdownDelay(id:$id, seconds:60) { id }`},
					{"a start command", `setStartCommand(id:$id, command:"node other.js") { id }`},
					{"an environment save", `patchServiceEnvironment(serviceId:$id, saveMode:"deploy", envVars:[{key:"B", value:"1"}]) { rolledOut }`},
					{"a linked group", `linkEnvGroup(id:$group, serviceId:$id, deployMode:DEPLOY_ONLY) { deployId }`},
					{"a group's variable", `patchEnvGroupEnvironment(id:$group, saveMode:"deploy", envVars:[{key:"A", value:"2"}]) { rolledOut }`},
					{"another shutdown delay", `setMaxShutdownDelay(id:$id, seconds:90) { id }`},
				} {
					call(t, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
					rollback := s.start(t)
					if ends == store.DeployCanceled {
						call(t, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": rollback.ID})
						s.settleCanceled(t)
					} else {
						s.report(t, appv1alpha1.PhaseFailed)
					}
					if d := s.deploy(t, rollback.ID); d.RollbackOf != first.ID || d.Status != ends {
						t.Fatalf("the rollback = %+v, want it %s", d, ends)
					}
					if service.name != "image" {
						// The rollback turned it off, and a group's variable deploys
						// only a service that has it on.
						gql(t, f.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:true) { id } }`, s.id))
					}

					gql(t, f.h, "mutation { "+strings.NewReplacer("$id", strconv.Quote(s.id), "$group", strconv.Quote(group)).Replace(change.mutation)+" }")
					opened := s.deploys(t)[0]
					ref := s.app(t, s.id).ActiveReleaseConfig()
					if opened.ID == rollback.ID || ref == nil || ref.Image != image(2) {
						t.Errorf("%s: its deploy %s selects %+v, want %s, which is live", change.what, opened.ID, ref, image(2))
					}
					runsLive[opened.ID] = true
					f.serve(t, s.id, image(2))
				}

				for on, byID := range f.shippedDeploys(t, s.id) {
					for id := range runsLive {
						if got := byID[id]; got.Commit != live.Commit || got.BuildID != live.BuildID {
							t.Errorf("%s says %s ran %+v, want commit %q and build %q", on, id, got, live.Commit, live.BuildID)
						}
					}
				}
			})
		}
	}
}
