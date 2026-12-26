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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// movingBranch resolves a commit by its SHA to itself, and a branch to its head.
type movingBranch struct{ head string }

func (b *movingBranch) ResolveCommit(_ context.Context, _, _, ref string) (store.CommitInfo, bool, error) {
	if len(ref) != 40 {
		ref = b.head
	}
	return store.CommitInfo{Hash: ref, Message: "ship"}, true, nil
}

// w34-routine/650, w34-routine/651: a sync that changes a service built from its
// own repository builds the branch's latest commit, so it takes a rollback, or
// a commit someone chose to deploy, out of service, and its plan names the
// commit that runs, or is being put live. One that was canceled or failed runs
// nothing, and a service nobody did either to only moves on. Before, the plan
// named the changed setting alone.
func TestPGABlueprintPlanNamesTheCommitItMovesOff(t *testing.T) {
	const repo = `"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",`
	commit := func(n int) string { return strings.Repeat(fmt.Sprint(n), 40) }
	for _, service := range []struct {
		name, kind, details, manifest string
		direct                        bool // published from the repository, with no build image
	}{
		{name: "docker", kind: appv1alpha1.TypeWebService, details: `"serviceDetails":{"plan":"free","runtime":"docker"}`,
			manifest: "type: web\n  plan: free\n  runtime: docker\n  maxShutdownDelaySeconds: 77\n"},
		{name: "static", kind: appv1alpha1.TypeStaticSite, details: `"serviceDetails":{"buildCommand":"npm run build","publishPath":"dist"}`,
			manifest: "type: web\n  runtime: static\n  buildCommand: npm run build\n  staticPublishPath: dist\n  autoDeployTrigger: commit\n"},
		{name: "static-direct", kind: appv1alpha1.TypeStaticSite, details: `"serviceDetails":{"publishPath":"dist"}`, direct: true,
			manifest: "type: web\n  runtime: static\n  staticPublishPath: dist\n  autoDeployTrigger: commit\n"},
	} {
		t.Run(service.name, func(t *testing.T) {
			f := newBuildSourcePG(t)
			branch := &movingBranch{}
			f.srv.Apps.Commits, f.srv.Deploys.Commits = branch, branch
			push := func(n int) { branch.head = commit(n) }
			image := func(n int) string {
				if service.direct {
					return ""
				}
				return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%s", f.owner, service.name, n, strings.Repeat(fmt.Sprint(n), 64))
			}
			body := func(settings string) string {
				file, _ := json.Marshal(map[string]string{"ownerId": f.owner, "bexYaml": fmt.Sprintf("services:\n- name: %s\n  repo: https://github.com/acme/web\n  branch: main\n  %s", service.name, settings)})
				return string(file)
			}
			manifest := body(service.manifest)

			// names checks what the plan says its sync replaces: commit n,
			// which runs or is still rolling out, or nothing for 0.
			names := func(when string, n int, rolling bool) {
				t.Helper()
				var checked struct {
					Plan apps.BlueprintPlan `json:"plan"`
				}
				f.rest(t, http.MethodPost, "/v1/blueprints/validate", manifest, http.StatusOK, &checked)
				action := checked.Plan.Actions[0]
				var message string
				var got, want apps.BlueprintFieldChange
				if n > 0 {
					want = apps.BlueprintFieldChange{Path: "commit", From: commit(n), To: "main"}
					message = fmt.Sprintf("replaces the running commit %s with the latest commit on main", commit(n)[:7])
					if rolling {
						message = fmt.Sprintf("replaces the commit %s, which is still rolling out, with the latest commit on main", commit(n)[:7])
					}
				}
				if i := slices.IndexFunc(action.ChangedFields, func(c apps.BlueprintFieldChange) bool { return c.Path == "commit" }); i >= 0 {
					got = action.ChangedFields[i]
				}
				if action.Operation != apps.BlueprintPlanUpdate || action.Message != message || got != want {
					t.Errorf("%s: the plan says %q, %+v; want %q, %+v", when, action.Message, got, message, want)
				}
			}

			push(1)
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":%q,%s%s}`, f.owner, service.name, service.kind, repo, service.details), http.StatusCreated, &created)
			s := &saveTable{groupDeployPG: groupDeployPG{f, created.Service.ID}, static: service.kind == appv1alpha1.TypeStaticSite}
			first := s.deployed(t, image(1))
			names("after the first deploy", 0, false)
			deploy := func() { callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id}) }
			push(2)
			deploy()
			names("behind a deploy", 0, false)
			s.deployed(t, image(2))
			names("on a service that only has newer commits waiting", 0, false)

			// ends is the operator and the user ending deploy d, on commit n.
			ends := func(d store.Deploy, status string, n int) {
				t.Helper()
				switch status {
				case store.DeployLive:
					s.live(t, d, image(n))
				case store.DeployCanceled:
					callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": d.ID})
					s.settleCanceled(t)
				default:
					s.reportRelease(t, appv1alpha1.PhaseFailed, d.Generation, metav1.ConditionFalse)
				}
				if got := s.deploy(t, d.ID); got.Status != status {
					t.Fatalf("the deploy is %s (%s), want it %s", got.Status, got.CancelReason, status)
				}
			}
			rollBack := func() {
				callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
			}
			var answer any
			// A commit is chosen on each surface.
			choose := func(end string) {
				switch end {
				case store.DeployCanceled:
					callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id, "commitId": commit(1)})
				case store.DeployUpdateFailed:
					f.rest(t, http.MethodPost, "/v1/services/"+s.id+"/deploys", fmt.Sprintf(`{"commitId":%q}`, commit(1)), http.StatusCreated, &answer)
				default:
					gql(t, f.h, fmt.Sprintf(`mutation { triggerDeploy(serviceId:%q, commitId:%q, disableAutoDeploy:true) { id } }`, s.id, commit(1)))
				}
			}
			for _, pick := range []struct {
				what    string
				request func(end string)
			}{{"a rollback", func(string) { rollBack() }}, {"a deploy of a chosen commit", choose}} {
				what := pick.what
				deploy()
				s.deployed(t, image(2))
				for _, end := range []string{store.DeployCanceled, store.DeployUpdateFailed, store.DeployLive} {
					pick.request(end)
					names("when "+what+" is requested", 1, true)
					d := s.start(t)
					names("while "+what+" rolls out", 1, true)
					ends(d, end, 1)
					if end == store.DeployLive {
						names("once "+what+" is live", 1, false)
					} else {
						names("once "+what+" is "+end, 0, false)
					}
				}
				// What reruns or rebuilds its code leaves it running.
				callTool[any](t, f.session, "restart_service", map[string]any{"serviceId": s.id})
				names("while a Restart of "+what+" rolls out", 1, true)
				s.live(t, s.start(t), image(1))
				names("after a Restart of "+what, 1, false)
				callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id, "deployMode": "deploy_only"})
				names("while the stored build of "+what+" rolls out again", 1, true)
				s.live(t, s.start(t), image(1))
				names("after the stored build of "+what, 1, false)
				gql(t, f.h, fmt.Sprintf(`mutation { setRootDir(id:%q, rootDir:%q) { id } }`, s.id, "site"+fmt.Sprint(len(what))))
				s.live(t, s.start(t), image(1))
				names("after a setting that builds "+what+" again", 1, false)
			}
			push(1)
			names("while it is the branch's latest commit", 0, false)
			push(2)
			// Another branch or repository is a change of its own; the same
			// repository in another spelling is none.
			same := manifest
			for from, to := range map[string]struct {
				file string
				n    int
			}{"branch: main": {"branch: dev", 0}, "acme/web": {"acme/other", 0}, "/acme/web": {"/acme/web.git", 1}} {
				manifest = strings.Replace(same, from, to.file, 1)
				names("in a file with "+to.file, to.n, false)
			}
			manifest = same

			deploy()
			names("behind a deploy that ends it", 0, false)
			ends(s.start(t), store.DeployUpdateFailed, 2)
			names("after that deploy failed", 1, false)

			// A chosen commit that waits for the deploy in progress, a rollback,
			// is named once it is the one in progress. A setting corrected after
			// it failed builds it again, so it runs after all.
			rollBack()
			ahead := s.start(t)
			callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id, "commitId": commit(3)})
			waiting := s.deploys(t)[0]
			names("while a chosen commit waits", 1, true)
			ends(ahead, store.DeployLive, 1)
			s.runWaiting(t, waiting.ID)
			names("once it no longer waits", 3, true)
			ends(s.start(t), store.DeployUpdateFailed, 3)
			names("after it failed over a rollback", 1, false)
			gql(t, f.h, fmt.Sprintf(`mutation { setRootDir(id:%q, rootDir:"app") { id } }`, s.id))
			s.live(t, s.start(t), image(3))
			names("after a setting that builds it", 3, false)

			// The sync does what its plan says.
			f.rest(t, http.MethodPost, "/v1/blueprints/deploy", manifest, http.StatusOK, &answer)
			if d := s.deployed(t, image(2)); d.Trigger != store.TriggerBlueprintSync || d.Commit != commit(2) {
				t.Errorf("the sync's deploy = %s of %s, want %s of %s", d.Trigger, d.Commit, store.TriggerBlueprintSync, commit(2))
			}
			manifest = body(service.manifest + "  buildFilter: {paths: [site/**]}\n")
			names("after the sync", 0, false)
		})
	}
}
