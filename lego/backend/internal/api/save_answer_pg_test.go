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
	// mutate makes a GraphQL save and reads its answer.
	mutate := func(t *testing.T, name, args string) savedAnswer {
		t.Helper()
		got := gql(t, f.h, fmt.Sprintf(`mutation { %s(%s) { undeployedChanges undeployedChangesApplying undeployedChangesReason } }`, name, args))[name].(map[string]any)
		return savedAnswer{got["undeployedChanges"] == true, got["undeployedChangesApplying"] == true, fmt.Sprint(got["undeployedChangesReason"])}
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
