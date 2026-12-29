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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// savedAnswer is what an answer says of the saved changes; reason is "" when it
// says that nothing waits for a deploy.
type savedAnswer struct {
	UndeployedChanges         bool   `json:"undeployedChanges"`
	UndeployedChangesApplying bool   `json:"undeployedChangesApplying"`
	UndeployedChangesReason   string `json:"undeployedChangesReason"`
}

// w34-routine/658: a save that deploys nothing answers that it waits for a
// deploy, before the operator has recorded it, and says that a deploy on its
// way applies it only when one does. REST and MCP answer alike.
func TestPGASaveAnswersWhetherItWaitsForADeploy(t *testing.T) {
	f := newSaveRig(t, tableService{})
	image := func(n int) string { return f.built("web", n) }
	create := func(t *testing.T, name, details string) *saveTable {
		t.Helper()
		var created struct {
			Service struct {
				ID string `json:"id"`
			} `json:"service"`
		}
		f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,%s}`, f.owner, name, details), http.StatusCreated, &created)
		return &saveTable{groupDeployPG: groupDeployPG{f.buildSourcePG, created.Service.ID}}
	}
	const native = tableRepo + `"type":"web_service","serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`
	var (
		nothing  = savedAnswer{}
		waits    = savedAnswer{true, false, appv1alpha1.UndeployedReasonSaved}
		applying = savedAnswer{true, true, appv1alpha1.UndeployedReasonSaved}
	)
	// start is the operator taking up the newest deploy, with the settings it
	// was requested with.
	start := func(t *testing.T, s *saveTable) store.Deploy {
		t.Helper()
		d := s.start(t)
		leaveReleaseRecord(t, f.cl, s.app(t, s.id), d.Generation)
		return d
	}
	// builds is the operator taking up a service's first deploy, which builds.
	builds := func(t *testing.T, s *saveTable) store.Deploy {
		t.Helper()
		d := s.deploys(t)[0]
		s.reportRelease(t, appv1alpha1.PhaseBuilding, d.Generation, metav1.ConditionFalse)
		leaveReleaseRecord(t, f.cl, s.app(t, s.id), d.Generation)
		return d
	}
	deploy := func(t *testing.T, s *saveTable) store.Deploy {
		t.Helper()
		callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
		return start(t, s)
	}
	const savedFields = `{ undeployedChanges undeployedChangesApplying undeployedChangesReason }`
	graph := func(t *testing.T, name, document string) savedAnswer {
		t.Helper()
		got := gql(t, f.h, document)[name].(map[string]any)
		return savedAnswer{got["undeployedChanges"] == true, got["undeployedChangesApplying"] == true, fmt.Sprint(got["undeployedChangesReason"])}
	}
	// mutate makes a GraphQL save and reads its answer.
	mutate := func(t *testing.T, name, args string) savedAnswer {
		t.Helper()
		return graph(t, name, fmt.Sprintf(`mutation { %s(%s) %s }`, name, args, savedFields))
	}
	// records is the operator recording what it reads of the saved changes.
	records := func(t *testing.T, s *saveTable, is savedAnswer) {
		t.Helper()
		a := s.app(t, s.id)
		a.Status.UndeployedChanges, a.Status.UndeployedChangesApplying, a.Status.UndeployedChangesReason = is.UndeployedChanges, is.UndeployedChangesApplying, is.UndeployedChangesReason
		if err := f.cl.Update(f.ctx, a); err != nil {
			t.Fatal(err)
		}
	}

	for surface, patch := range map[string]func(t *testing.T, id, build, name string) savedAnswer{
		"REST": func(t *testing.T, id, build, name string) (out savedAnswer) {
			var fields []string
			if build != "" {
				fields = append(fields, fmt.Sprintf(`"serviceDetails":{"envSpecificDetails":{"buildCommand":%q}}`, build))
			}
			if name != "" {
				fields = append(fields, fmt.Sprintf(`"name":%q`, name))
			}
			f.rest(t, http.MethodPatch, "/v1/services/"+id, "{"+strings.Join(fields, ",")+"}", http.StatusOK, &out)
			return out
		},
		"MCP": func(t *testing.T, id, build, name string) savedAnswer {
			args := map[string]any{"serviceId": id}
			if build != "" {
				args["buildCommand"] = build
			}
			if name != "" {
				args["displayName"] = name
			}
			return callTool[savedAnswer](t, f.session, "update_service", args)
		},
	} {
		t.Run(surface, func(t *testing.T) {
			s := create(t, "web-"+strings.ToLower(surface), native)
			save := func(when, build, name string, want savedAnswer) {
				t.Helper()
				if got := patch(t, s.id, build, name); got != want {
					t.Errorf("%s: the save answers %+v, want %+v", when, got, want)
				}
			}
			save("before the first deploy's build, which picks it up", "npm ci", "", nothing)
			// w34-routine/660: that build misses what is saved from here on.
			builds(t, s)
			save("while the first deploy builds", "make a", "", waits)
			records(t, s, waits)
			save("a second one", "make b", "", waits)
			save("what the first deploy builds, put back", "npm ci", "", nothing)
			records(t, s, nothing)
			s.deployed(t, image(1))

			save("nothing saved before", "make a", "", waits)
			records(t, s, waits)
			save("a second one", "make b", "", waits)
			save("the live settings put back", "npm ci", "", nothing)
			records(t, s, nothing)

			first := deploy(t, s)
			save("while a deploy runs the live settings again", "make a", "", waits)
			records(t, s, waits)
			s.live(t, first, image(2))

			carries := deploy(t, s)
			records(t, s, applying)
			save("a name, while a deploy applies an earlier save", "", "renamed-"+strings.ToLower(surface), applying)
			save("while a deploy applies an earlier save", "make b", "", waits)
			records(t, s, waits)
			save("what that deploy applies, put back", "make a", "", applying)
			save("the settings live until that deploy ends, put back", "npm ci", "", nothing)
			save("after it", "make c", "", waits)
			s.live(t, carries, image(3))

			// A setting that waits for a rollback ships what is saved after it too.
			callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
			start(t, s)
			if got := mutate(t, "setMaxShutdownDelay", fmt.Sprintf(`id:%q, seconds:60`, s.id)); got != applying {
				t.Errorf("a setting whose deploy waits for a rollback answers %+v, want %+v", got, applying)
			}
			save("while a deploy waits for a rollback", "make d", "", applying)
		})
	}

	// w34-routine/660: the same source saves while the first deploy builds, and
	// saves after that deploy failed.
	t.Run("before a first deploy is live", func(t *testing.T) {
		s := create(t, "first", native)
		branch := func(when, args string, want savedAnswer) {
			t.Helper()
			if got := mutate(t, "setRepo", fmt.Sprintf(`id:%q, repo:"https://github.com/acme/web", %s`, s.id, args)); got != want {
				t.Errorf("a branch saved %s answers %+v, want %+v", when, got, want)
			}
		}
		builds(t, s)
		branch("while it builds", `branch:"next"`, waits)
		callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
		branch("behind a deploy that waits for that build", `branch:"other"`, waits)
		branch("back to what it builds", `branch:"main"`, nothing)

		s = create(t, "failed", native)
		s.reportRelease(t, appv1alpha1.PhaseFailed, builds(t, s).Generation, metav1.ConditionFalse)
		branch("after it failed", `branch:"next"`, waits)
		branch("back to what failed", `branch:"main"`, nothing)
		branch("and deployed after it failed", `branch:"other", deploy:true`, applying)
	})

	t.Run("a cron job's schedule and command", func(t *testing.T) {
		s := create(t, "cron", tableRepo+`"type":"cron_job","serviceDetails":{"plan":"starter","runtime":"node","schedule":"0 * * * *","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node job.js"}}`)
		s.deployed(t, image(1))
		var rest savedAnswer
		f.rest(t, http.MethodPatch, "/v1/services/"+s.id, `{"serviceDetails":{"schedule":"5 * * * *","envSpecificDetails":{"startCommand":"node a.js"}}}`, http.StatusOK, &rest)
		tool := callTool[savedAnswer](t, f.session, "update_service", map[string]any{"serviceId": s.id, "schedule": "6 * * * *", "command": "node b.js"})
		if rest != nothing || tool != nothing {
			t.Errorf("REST answers %+v and MCP %+v, want that nothing waits: the next run reads both", rest, tool)
		}
		if got := s.app(t, s.id).Spec; got.Schedule != "6 * * * *" || got.Command != "node b.js" {
			t.Errorf("saved %q and %q", got.Schedule, got.Command)
		}
	})

	t.Run("a source on GraphQL", func(t *testing.T) {
		s := create(t, "source", native)
		s.deployed(t, image(1))
		for _, tc := range []struct {
			name, args string
			want       savedAnswer
		}{
			{"saved alone", `branch:"next"`, waits},
			{"deployed at once", `branch:"other", deploy:true`, applying},
		} {
			if is := mutate(t, "setRepo", fmt.Sprintf(`id:%q, repo:"https://github.com/acme/web", %s`, s.id, tc.args)); is != tc.want {
				t.Errorf("a branch %s answers %+v, want %+v", tc.name, is, tc.want)
			}
		}
	})

	// w34-routine/662: a static site's values reach it only through a build. One
	// saved without a deploy keeps the field over a setting put back, and reads
	// as applying while a deploy that carries it waits for the one in progress.
	t.Run("a static site's variable", func(t *testing.T) {
		s := create(t, "site", tableRepo+`"type":"static_site","serviceDetails":{"buildCommand":"npm run build","publishPath":"dist"}`)
		s.static = true
		variable := func(value, mode string) {
			t.Helper()
			callTool[any](t, f.session, "patch_service_environment", map[string]any{"serviceId": s.id, "saveMode": mode,
				"envVars": []map[string]any{{"key": "A", "value": value}}})
		}
		command := map[string]func(string) savedAnswer{
			"REST": func(command string) (out savedAnswer) {
				f.rest(t, http.MethodPatch, "/v1/services/"+s.id, fmt.Sprintf(`{"serviceDetails":{"buildCommand":%q}}`, command), http.StatusOK, &out)
				return out
			},
			"MCP": func(command string) savedAnswer {
				return callTool[savedAnswer](t, f.session, "update_service", map[string]any{"serviceId": s.id, "buildCommand": command})
			},
		}
		saves := func(when string, want savedAnswer) {
			t.Helper()
			for surface, save := range command {
				if got := save("npm run other"); got != waits {
					t.Errorf("%s, a build command on %s answers %+v, want %+v", when, surface, got, waits)
				}
				if got := save("npm run build"); got != want {
					t.Errorf("%s, the live build command put back on %s answers %+v, want %+v", when, surface, got, want)
				}
			}
		}
		// settings is the operator recording those of the release it took up, and
		// of the publication that serves once that is the one.
		settings := func(serves bool) {
			t.Helper()
			a := s.app(t, s.id)
			a.Status.ReleaseSettingsFingerprint = appv1alpha1.ReleaseSettingsFingerprint(a.Spec)
			if serves {
				a.Status.ServedSettingsFingerprint = a.Status.ReleaseSettingsFingerprint
			}
			if err := f.cl.Update(f.ctx, a); err != nil {
				t.Fatal(err)
			}
		}
		variable("one", "deploy")
		first := s.deployed(t, image(1))
		settings(true)
		saves("nothing else saved", nothing)
		variable("two", "save_only")
		saves("a variable saved", waits)
		variable("one", "save_only")
		saves("the live variable put back", nothing)

		variable("two", "deploy")
		building := start(t, s)
		settings(false)
		saves("a deploy that builds the variable", nothing)
		variable("three", "save_only")
		saves("a variable saved while it builds", waits)
		s.live(t, building, image(2))

		callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
		start(t, s)
		records(t, s, waits)
		reads := func(when string, want savedAnswer) {
			t.Helper()
			var rest savedAnswer
			f.rest(t, http.MethodGet, "/v1/services/"+s.id, "", http.StatusOK, &rest)
			tool := callTool[savedAnswer](t, f.session, "get_service", map[string]any{"serviceId": s.id})
			server := graph(t, "server", fmt.Sprintf(`{ server(id:%q) %s }`, s.id, savedFields))
			if rest != want || tool != want || server != want {
				t.Errorf("%s: REST reads %+v, MCP %+v and GraphQL %+v, want %+v", when, rest, tool, server, want)
			}
		}
		reads("a variable saved, during a rollback", waits)
		variable("four", "deploy")
		reads("a variable whose deploy waits for the rollback", applying)
	})

	// w7/m1098: a GraphQL save deploys and names that deploy, the one REST and MCP
	// list. A REST or MCP save deploys nothing, and neither answer has the field.
	t.Run("the deploy a save opened", func(t *testing.T) {
		s := create(t, "opened", native)
		s.deployed(t, image(1))
		waited := false // whether the last save's deploy waits for another
		saves := func(name, args string) string {
			t.Helper()
			got := gql(t, f.h, fmt.Sprintf(`mutation { %s(%s) { latestDeployId latestDeployWaits undeployedChangesApplying } }`, name, args))[name].(map[string]any)
			id, _ := got["latestDeployId"].(string)
			waited = got["latestDeployWaits"] == true
			if (got["undeployedChangesApplying"] == true) != (id != "") {
				t.Errorf("%s answers %+v: a save that opens a deploy, and no other, is being applied", name, got)
			}
			return id
		}
		newest := func() (rest, tool string) {
			t.Helper()
			var listed []struct {
				Deploy struct {
					ID string `json:"id"`
				} `json:"deploy"`
			}
			f.rest(t, http.MethodGet, "/v1/services/"+s.id+"/deploys?limit=1", "", http.StatusOK, &listed)
			return listed[0].Deploy.ID, s.deploys(t)[0].ID
		}
		id := saves("setHealthCheckPath", fmt.Sprintf(`id:%q, path:"/healthz"`, s.id))
		if rest, stored := newest(); id == "" || rest != id || stored != id || waited {
			t.Errorf("a health check path answers deploy %q, waiting %v, want the newest, which starts: REST lists %q, stored %q", id, waited, rest, stored)
		}
		// Behind a deploy in progress the save's own waits, and says so.
		start(t, s)
		for name, args := range map[string]string{
			"setHealthCheckPath": fmt.Sprintf(`id:%q, path:"/ready"`, s.id),
			"updateServicePlan":  fmt.Sprintf(`id:%q, plan:"starter"`, s.id),
		} {
			id := saves(name, args)
			if row := s.deploys(t)[0]; id == "" || row.ID != id || row.Status != store.DeployQueued || !waited {
				t.Errorf("%s during a deploy answers deploy %q, waiting %v, want the queued one: %s is %s", name, id, waited, row.ID, row.Status)
			}
		}
		// w7/122: so does a disk's, on the plan just saved.
		disk := gql(t, f.h, fmt.Sprintf(`mutation { addDisk(serviceId:%q, name:"data", mountPath:"/var/data", sizeGB:10) { latestDeployId latestDeployWaits } }`, s.id))["addDisk"].(map[string]any)
		if row := s.deploys(t)[0]; disk["latestDeployId"] != row.ID || disk["latestDeployWaits"] != true || row.Status != store.DeployQueued {
			t.Errorf("a disk added during a deploy answers %+v, want the queued one: %s is %s", disk, row.ID, row.Status)
		}
		_, before := newest()
		var rest map[string]any
		f.rest(t, http.MethodPatch, "/v1/services/"+s.id, `{"serviceDetails":{"healthCheckPath":"/rest"}}`, http.StatusOK, &rest)
		tool := callTool[map[string]any](t, f.session, "update_service", map[string]any{"serviceId": s.id, "healthCheckPath": "/tool"})
		for surface, answer := range map[string]map[string]any{"REST": rest, "MCP": tool} {
			if _, ok := answer["latestDeployId"]; ok {
				t.Errorf("a save on %s answers latestDeployId", surface)
			}
		}
		if _, after := newest(); after != before {
			t.Errorf("a REST and an MCP save opened deploy %q, want none", after)
		}
	})

	// w7/121: a source saved with a deploy says the same of the deploy it opened.
	t.Run("the deploy a source save opened", func(t *testing.T) {
		var source struct {
			ID string `json:"id"`
		}
		f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":"opened-src","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`, f.owner), http.StatusCreated, &source)
		f.serve(t, source.ID, f.built(source.ID, 1))
		for name, args := range map[string]string{
			"setRepo":         `id:%q, repo:"https://github.com/acme/web", branch:"next", deploy:true`,
			"setImage":        `id:%q, image:"docker.io/library/nginx:1.27", deploy:true`,
			"linkBuildSource": `serviceId:%q, buildSourceId:"` + source.ID + `", deploy:true`,
		} {
			for _, waits := range []bool{false, true} {
				s := create(t, fmt.Sprintf("%s-%v", strings.ToLower(name), waits), native)
				s.deployed(t, image(1))
				if waits {
					deploy(t, s)
				}
				got := gql(t, f.h, fmt.Sprintf(`mutation { %s(%s) { latestDeployId latestDeployWaits } }`, name, fmt.Sprintf(args, s.id)))[name].(map[string]any)
				row := s.deploys(t)[0]
				if got["latestDeployId"] != row.ID || got["latestDeployWaits"] != waits || (row.Status == store.DeployQueued) != waits {
					t.Errorf("%s, behind a deploy %v, answers %+v, want the newest deploy %s (%s), waiting %v", name, waits, got, row.ID, row.Status, waits)
				}
			}
		}
	})

	t.Run("the saved image deployed again over another one", func(t *testing.T) {
		const tag = "docker.io/library/nginx:1.27"
		s := create(t, "image", fmt.Sprintf(`"type":"web_service","image":{"ownerId":%q,"imagePath":%q},"serviceDetails":{"plan":"free","runtime":"image"}`, f.owner, tag))
		s.deployed(t, "docker.io/library/nginx@sha256:"+strings.Repeat("1", 64))
		callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id, "imageUrl": "docker.io/library/nginx:1.28"})
		s.deployed(t, "docker.io/library/nginx@sha256:"+strings.Repeat("2", 64))
		override := savedAnswer{true, false, appv1alpha1.UndeployedReasonImageOverride}
		records(t, s, override)
		if got := mutate(t, "setImage", fmt.Sprintf(`id:%q, image:%q, deploy:true`, s.id, tag)); got != override {
			t.Errorf("answers %+v, want %+v: nothing saved waits", got, override)
		}
	})
}
