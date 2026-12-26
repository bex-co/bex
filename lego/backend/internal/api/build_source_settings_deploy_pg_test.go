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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w34-routine/640, w34-routine/643: a settings change and a Blueprint sync of a
// service linked to a build source name the build whose image their release
// runs, and a Git build's commit: the one the service last deployed, not a newer
// build of the source. After a rollback the settings changes keep the build it
// brought back, and a sync, a standard deploy, runs the last deployed one again.
// Every deploy of an image source says which image it ran.
func TestPGSettingsAndBlueprintDeploysNameTheBuildTheyShip(t *testing.T) {
	f := newBuildSourcePG(t)
	digest := func(build int) string { return "@sha256:" + strings.Repeat(fmt.Sprint(build), 64) }
	platformImage := func(name string, build int) string {
		return "zot.bex-registry.svc:5000/" + f.owner + "/" + name + digest(build)
	}
	commits := map[int]store.CommitInfo{
		1: {Hash: strings.Repeat("a", 40), Message: "first"},
		2: {Hash: strings.Repeat("b", 40), Message: "second"},
	}
	push := func(build int) {
		f.srv.Apps.Commits = fixedCommitResolver{commit: commits[build]}
		f.srv.Deploys.Commits = fixedCommitResolver{commit: commits[build]}
	}
	externalImage := func(build int) string { return fmt.Sprintf("docker.io/acme/web:v%d", build) }

	for _, source := range []struct {
		name, body string
		git        bool
		// rebuild gives source its second build.
		rebuild func(source string) (method, path, body string, status int)
		// built is the image build n of source made, and ran the one the
		// service runs of it: its own copy of a Git build.
		built, ran func(name string, n int) string
	}{
		{
			name: "git", git: true,
			body: `"git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}`,
			rebuild: func(source string) (string, string, string, int) {
				return http.MethodPost, "/v1/build-sources/" + source + "/builds", `{"deploy":{"serviceScope":"none"}}`, http.StatusCreated
			},
			built: platformImage, ran: platformImage,
		},
		{
			name: "image",
			body: fmt.Sprintf(`"image":{"ownerId":%q,"imageUrl":%q}`, f.owner, externalImage(1)),
			rebuild: func(source string) (string, string, string, int) {
				return http.MethodPatch, "/v1/build-sources/" + source, fmt.Sprintf(`{"image":{"imageUrl":%q}}`, externalImage(2)), http.StatusOK
			},
			built: func(_ string, n int) string { return externalImage(n) },
			ran:   func(_ string, n int) string { return "docker.io/acme/web" + digest(n) },
		},
	} {
		t.Run(source.name, func(t *testing.T) {
			push(1)
			sourceName, name := "src-"+source.name, "web-"+source.name
			var created struct {
				ID      string `json:"id"`
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":%q,%s}`, f.owner, sourceName, source.body), http.StatusCreated, &created)
			sourceID := created.ID
			builds := map[int]string{}
			serveBuild := func(n int) {
				t.Helper()
				f.serve(t, sourceID, source.built(sourceID, n))
				rows, err := f.st.ListDeploys(f.ctx, sourceID, store.DeployFilter{})
				if err != nil || len(rows) != n || rows[0].Status != store.DeployLive {
					t.Fatalf("builds of the source = %+v, %v; want %d, the newest live", rows, err, n)
				}
				builds[n] = store.DeployBuildID(rows[0].ID)
			}
			serveBuild(1)

			type step struct {
				what, deploy string
				build        int
			}
			var steps []step
			service := ""
			// did records the deploy what opened, once it runs build n.
			did := func(what string, n int) string {
				t.Helper()
				f.serve(t, service, source.ran(name, n))
				rows, err := f.st.ListDeploys(f.ctx, service, store.DeployFilter{})
				if err != nil || len(rows) != len(steps)+1 || rows[0].Status != store.DeployLive {
					t.Fatalf("deploys after %s = %+v, %v; want one more, live", what, rows, err)
				}
				steps = append(steps, step{what, rows[0].ID, n})
				return rows[0].ID
			}
			var answer map[string]any
			settings := func(command string) {
				t.Helper()
				gql(t, f.h, fmt.Sprintf(`mutation { setStartCommand(id:%q, command:%q) { id } }`, service, command))
			}
			// sync applies settings, whose plan says which build the deploy
			// replaces with which, or names none when it keeps the build.
			sync := func(settings string, replaces ...int) {
				t.Helper()
				body, _ := json.Marshal(map[string]string{"ownerId": f.owner, "bexYaml": fmt.Sprintf(
					"services:\n- type: web\n  name: %s\n  plan: free\n  buildSource: %s\n%s", name, sourceName, settings)})
				var checked struct {
					Plan apps.BlueprintPlan `json:"plan"`
				}
				f.rest(t, http.MethodPost, "/v1/blueprints/validate", string(body), http.StatusOK, &checked)
				var got, want string
				for _, action := range checked.Plan.Actions {
					for _, change := range action.ChangedFields {
						if change.Path == "build" {
							got = change.From + " to " + change.To + ", " + action.Message
						}
					}
					if got == "" && strings.Contains(action.Message, "running build") {
						got = action.Message
					}
				}
				if len(replaces) == 2 {
					from, to := builds[replaces[0]], builds[replaces[1]]
					want = fmt.Sprintf("%s to %s, replaces the running build %s with %s", from, to, from, to)
				}
				if got != want {
					t.Errorf("the plan of %q replaces %q, want %q", settings, got, want)
				}
				f.rest(t, http.MethodPost, "/v1/blueprints/deploy", string(body), http.StatusOK, &answer)
			}
			restart := func(service string) {
				t.Helper()
				if got := do(t, f.h, http.MethodPost, "/v1/services/"+service+"/restart", testToken, ""); got.Code != http.StatusOK {
					t.Fatalf("restart = %d %s", got.Code, got.Body.String())
				}
			}
			rollback := func(deploy string) {
				t.Helper()
				f.rest(t, http.MethodPost, "/v1/services/"+service+"/rollback", fmt.Sprintf(`{"deployId":%q}`, deploy), http.StatusCreated, &answer)
			}

			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(
				`{"ownerId":%q,"name":%q,"type":"web_service","autoDeploy":"no","serviceDetails":{"plan":"free","buildSourceId":%q}}`, f.owner, name, sourceID), http.StatusCreated, &created)
			service = created.Service.ID
			first := did("the create", 1)
			settings("serve-a")
			did("a settings change", 1)
			sync("  dockerCommand: serve-b\n")
			did("a Blueprint sync", 1)

			push(2)
			method, path, body, status := source.rebuild(sourceID)
			f.rest(t, method, path, body, status, &answer)
			serveBuild(2)
			settings("serve-c")
			did("a settings change behind the source", 1)
			sync("  dockerCommand: serve-d\n")
			did("a Blueprint sync behind the source", 1)

			var triggered struct {
				BuildID string `json:"buildId"`
				Image   struct {
					Ref string `json:"ref"`
				} `json:"image"`
			}
			f.rest(t, http.MethodPost, "/v1/services/"+service+"/deploys", `{}`, http.StatusCreated, &triggered)
			wantRef := ""
			if !source.git {
				wantRef = externalImage(2)
			}
			if triggered.BuildID != builds[2] || triggered.Image.Ref != wantRef {
				t.Errorf("the triggered deploy answers %+v, want build %s of image %q", triggered, builds[2], wantRef)
			}
			did("a deploy", 2)
			// opens checks which build the release of what selects, "" for the
			// link's, which a rollback leaves on the second.
			opens := func(what, selected string) {
				t.Helper()
				a, got := f.app(t, service), ""
				if ref := a.ActiveReleaseConfig(); ref != nil {
					got = ref.Image
				}
				if got != selected || a.Spec.BuildSource.Image != source.built(sourceID, 2) {
					t.Fatalf("%s selects %q over the link %+v, want %q over the second build", what, got, a.Spec.BuildSource, selected)
				}
			}
			settings("serve-e")
			opens("a settings change after a deploy", "")
			did("a settings change after a deploy", 2)
			rollback(first)
			did("a rollback", 1)
			for _, command := range []string{"serve-f", "serve-g"} {
				settings(command)
				opens("a settings change after a rollback", source.ran(name, 1))
				did("a settings change after a rollback", 1)
			}
			f.rest(t, http.MethodPatch, "/v1/services/"+service, `{"serviceDetails":{"maxShutdownDelaySeconds":45}}`, http.StatusOK, &answer)
			settings("serve-h")
			opens("a settings change over a setting saved before it", source.ran(name, 1))
			did("a settings change over a setting saved before it", 1)
			sync("  dockerCommand: serve-i\n", 1, 2)
			opens("a Blueprint sync after a rollback", "")
			did("a Blueprint sync after a rollback", 2)
			settings("serve-j")
			opens("a settings change after the sync", "")
			did("a settings change after the sync", 2)
			restart(service)
			opens("a Restart", source.ran(name, 2))
			did("a Restart", 2)
			sync("  dockerCommand: serve-m\n")
			did("a Blueprint sync after a Restart", 2)
			// The rollback turned auto-deploy off; turning it on again is a
			// change of the service, and a sync deploys each one it changes.
			rollback(first)
			did("a second rollback", 1)
			sync("  dockerCommand: serve-m\n  autoDeployTrigger: commit\n", 1, 2)
			opens("a Blueprint sync of auto-deploy after a rollback", "")
			did("a Blueprint sync of auto-deploy after a rollback", 2)

			// A service linked from its own repository ships the source's current
			// build, which none of its deploys has named, whether a sync links
			// it or a settings change deploys a link saved before, after a
			// Restart too, whose build the change would keep without the link.
			own := store.CommitInfo{Hash: strings.Repeat("c", 40), Message: "its own"}
			saveLink := func(service string) {
				gql(t, f.h, fmt.Sprintf(`mutation { linkBuildSource(serviceId:%q, buildSourceId:%q) { id } }`, service, sourceID))
				gql(t, f.h, fmt.Sprintf(`mutation { setStartCommand(id:%q, command:"serve-l") { id } }`, service))
			}
			for what, link := range map[string]func(service string){
				"sync":     func(string) { sync("  dockerCommand: serve-k\n") },
				"settings": saveLink,
				"settings-after-a-restart": func(service string) {
					restart(service)
					f.serve(t, service, platformImage(name, 9))
					saveLink(service)
				},
			} {
				name = "own-" + source.name + "-" + what
				f.srv.Apps.Commits = fixedCommitResolver{commit: own}
				f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(
					`{"ownerId":%q,"name":%q,"type":"web_service","repo":"https://github.com/acme/own","branch":"main","serviceDetails":{"plan":"free","runtime":"docker"}}`, f.owner, name), http.StatusCreated, &created)
				f.serve(t, created.Service.ID, platformImage(name, 9))
				link(created.Service.ID)
				want := ""
				if source.git {
					want = commits[2].Hash
				}
				rows, err := f.st.ListDeploys(f.ctx, created.Service.ID, store.DeployFilter{})
				if err != nil || len(rows) < 2 || rows[1].Commit != own.Hash || rows[0].BuildID != builds[2] || rows[0].Commit != want {
					t.Errorf("deploys of a service linked by a %s = %+v, %v; want the newest of build %s at %q", what, rows, err, builds[2], want)
				}
			}

			shipped := f.shippedDeploys(t, service)
			for _, s := range steps {
				want := shippedDeploy{BuildID: builds[s.build]}
				if source.git {
					want.Commit = commits[s.build].Hash
				}
				for on, byID := range shipped {
					got := byID[s.deploy]
					if !source.git && got.Image != externalImage(s.build) && got.Image != source.ran("web-"+source.name, s.build) {
						t.Errorf("%s on %s names image %q, want build %d's", s.what, on, got.Image, s.build)
					}
					if !source.git {
						got.Image = ""
					}
					if got != want {
						t.Errorf("%s on %s ships %+v, want %+v", s.what, on, got, want)
					}
				}
			}
			for n, id := range builds {
				listed := map[string]bool{}
				build := gql(t, f.h, fmt.Sprintf(`{ build(buildSourceId:%q, id:%q) { deploys { deployId } } }`, sourceID, id))["build"].(map[string]any)
				for _, d := range build["deploys"].([]any) {
					listed[d.(map[string]any)["deployId"].(string)] = true
				}
				for _, s := range steps {
					if listed[s.deploy] != (s.build == n) {
						t.Errorf("build %d lists %s = %v, want %v", n, s.what, listed[s.deploy], s.build == n)
					}
				}
			}
		})
	}
}
