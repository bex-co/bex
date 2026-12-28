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

package apps

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// servingApp is managedRepoApp serving its release of generation 4.
func servingApp(tweak func(*appv1alpha1.App)) *appv1alpha1.App {
	a := managedRepoApp("web")
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Status.ServedTier, a.Status.ActiveRevision, a.Status.ReleaseGeneration = a.Spec.Tier, "rev-4", 4
	if tweak != nil {
		tweak(a)
	}
	return a
}

// A settings save answers the deploy it opened, as Render's settings mutations
// do, and says that this deploy applies it. One that opens no deploy names none
// (w7/m1098).
func TestASettingsSaveAnswersTheDeployItOpened(t *testing.T) {
	docker := func(a *appv1alpha1.App) {
		a.Spec.Runtime, a.Spec.BuildCommand, a.Spec.StartCommand = "docker", "", ""
	}
	static := func(a *appv1alpha1.App) {
		a.Spec.Type, a.Spec.Runtime, a.Spec.StartCommand, a.Spec.PublishPath = appv1alpha1.TypeStaticSite, "", "", "dist"
	}
	cron := func(shape func(*appv1alpha1.App)) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.Schedule, a.Spec.Command = appv1alpha1.TypeCronJob, "0 3 * * *", "./report"
			shape(a)
		}
	}
	image := func(a *appv1alpha1.App) {
		a.Spec.Repo, a.Spec.Branch, a.Spec.Runtime, a.Spec.BuildCommand, a.Spec.StartCommand = "", "", "image", "", ""
		a.Spec.Image = "docker.io/library/nginx:1.27"
	}
	native := func(*appv1alpha1.App) {}
	for _, tc := range []struct {
		name string
		app  func(*appv1alpha1.App)
		save string
		held bool // it opens no deploy on a running service
	}{
		{name: "health check path", app: native, save: `setHealthCheckPath(id: "web", path: "/healthz")`},
		{name: "start command", app: native, save: `setStartCommand(id: "web", command: "./app --serve")`},
		{name: "Docker command", app: docker, save: `setStartCommand(id: "web", command: "./app --serve")`},
		{name: "build command", app: native, save: `setBuildCommand(id: "web", command: "go build -tags prod -o app .")`},
		{name: "Dockerfile path", app: docker, save: `setDockerfilePath(id: "web", dockerfilePath: "deploy/Dockerfile")`},
		{name: "Docker context", app: docker, save: `setDockerContext(id: "web", dockerContext: "deploy")`},
		{name: "pre-deploy command", app: native, save: `setPreDeployCommand(id: "web", command: "./migrate")`},
		{name: "root directory", app: native, save: `setRootDir(id: "web", rootDir: "api")`},
		{name: "root directory with its settings", app: native, save: `setRootDir(id: "web", rootDir: "api", buildCommand: "make", startCommand: "./api")`},
		{name: "publish directory", app: static, save: `setPublishPath(id: "web", publishPath: "build")`},
		{name: "plan", app: native, save: `updateServicePlan(id: "web", plan: "standard")`},
		{name: "a Docker cron's command", app: cron(docker), save: `updateCronJob(id: "web", schedule: "0 3 * * *", command: "./other")`},
		{name: "an image cron's command", app: cron(image), save: `updateCronJob(id: "web", schedule: "0 3 * * *", command: "./other")`},

		{name: "a native cron's command", app: cron(native), save: `setStartCommand(id: "web", command: "./other")`, held: true},
		{name: "a cron's schedule", app: cron(docker), save: `updateCronJob(id: "web", schedule: "0 4 * * *")`, held: true},
		{name: "a scale", app: native, save: `scaleService(id: "web", numInstances: 3)`, held: true},
	} {
		run := func(t *testing.T, app *appv1alpha1.App) (map[string]any, *recordingStore) {
			t.Helper()
			st := &recordingStore{}
			svc, _ := newService(st, app)
			res := execGQL(t, sourceSwapSchema(t, svc), `mutation { saved: `+tc.save+` {
				latestDeployId undeployedChanges undeployedChangesApplying undeployedChangesReason } }`, nil)
			if len(res.Errors) > 0 {
				t.Fatalf("%s: %v", tc.save, res.Errors)
			}
			return res.Data.(map[string]any)["saved"].(map[string]any), st
		}
		t.Run(tc.name, func(t *testing.T) {
			got, st := run(t, servingApp(tc.app))
			if tc.held {
				if got["latestDeployId"] != nil || len(st.deployCalls) != 0 {
					t.Errorf("latestDeployId = %v with %d deploys, want none", got["latestDeployId"], len(st.deployCalls))
				}
				return
			}
			if len(st.deployCalls) != 1 || got["latestDeployId"] != st.deployCalls[0].ID {
				t.Fatalf("latestDeployId = %v with rows %+v, want the one opened deploy's id", got["latestDeployId"], st.deployCalls)
			}
			// A static site compares with the release requested last, so
			// nothing of it waits.
			want := "[true true saved]"
			if servingApp(tc.app).Spec.Type == appv1alpha1.TypeStaticSite {
				want = "[false false ]"
			}
			if flags := fmt.Sprint([]any{got["undeployedChanges"], got["undeployedChangesApplying"], got["undeployedChangesReason"]}); flags != want {
				t.Errorf("undeployed changes = %s, want %s", flags, want)
			}
		})
		t.Run(tc.name+" on a suspended service", func(t *testing.T) {
			got, st := run(t, servingApp(func(a *appv1alpha1.App) {
				tc.app(a)
				a.Spec.Suspended = true
				a.Annotations = map[string]string{core.AnnotUserSuspended: "2026-12-27T00:00:00Z"}
			}))
			if got["latestDeployId"] != nil || len(st.deployCalls) != 0 || got["undeployedChangesApplying"] == true {
				t.Errorf("answered %v with %d deploys, want no deploy and nothing applying", got, len(st.deployCalls))
			}
		})
	}
	t.Run("a value already saved", func(t *testing.T) {
		st := &recordingStore{}
		svc, _ := newService(st, servingApp(nil))
		got, err := svc.SetRootDir(context.Background(), "web", "")
		if err != nil || got.LatestDeployID != "" || len(st.deployCalls) != 0 {
			t.Errorf("answered deploy %q with %d rows, %v; want none", got.LatestDeployID, len(st.deployCalls), err)
		}
	})
}

// Attaching and removing a disk each answer the deploy they opened, on GraphQL
// alone: Render's REST disk has no such field.
func TestADiskSaveAnswersTheDeployItOpened(t *testing.T) {
	for _, suspended := range []bool{false, true} {
		t.Run(fmt.Sprintf("suspended %v", suspended), func(t *testing.T) {
			a := diskEligibleApp("web")
			a.Spec.Suspended = suspended
			svc, _, st := newDiskService(a)
			schema := sourceSwapSchema(t, svc)
			save := func(mutation string) map[string]any {
				t.Helper()
				before := len(st.deployCalls)
				res := execGQL(t, schema, `mutation { saved: `+mutation+` { id latestDeployId } }`, nil)
				if len(res.Errors) > 0 {
					t.Fatalf("%s: %v", mutation, res.Errors)
				}
				got := res.Data.(map[string]any)["saved"].(map[string]any)
				opened := st.deployCalls[before:]
				if suspended {
					if len(opened) != 0 || got["latestDeployId"] != nil {
						t.Errorf("%s: latestDeployId = %v with rows %+v, want none", mutation, got["latestDeployId"], opened)
					}
				} else if len(opened) != 1 || got["latestDeployId"] != opened[0].ID {
					t.Errorf("%s: latestDeployId = %v with rows %+v, want the one opened deploy's id", mutation, got["latestDeployId"], opened)
				}
				return got
			}
			disk := save(`addDisk(serviceId: "web", name: "data", mountPath: "/var/data", sizeGB: 10)`)
			res := execGQL(t, schema, fmt.Sprintf(`{ disk(id: %q) { latestDeployId } }`, disk["id"]), nil)
			if read := res.Data.(map[string]any)["disk"].(map[string]any); read["latestDeployId"] != nil {
				t.Errorf("a read answers latestDeployId %v, want null", read["latestDeployId"])
			}
			if removed := save(fmt.Sprintf(`removeDisk(id: %q)`, disk["id"])); removed["id"] != disk["id"] {
				t.Errorf("removeDisk answers disk %v, want %v", removed["id"], disk["id"])
			}
		})
	}
	t.Run("REST", func(t *testing.T) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/disks", strings.NewReader(`{"serviceId":"web","name":"data","mountPath":"/var/data","sizeGB":10}`)))
		if rec.Code != http.StatusCreated || strings.Contains(strings.ToLower(rec.Body.String()), "deploy") {
			t.Errorf("POST /v1/disks = %d %s, want 201 naming no deploy", rec.Code, rec.Body)
		}
	})
}

// Every service mutation answers with a type that names the deploy it opened, or
// says here why it cannot. A new one that deploys and reports nothing fails
// (w7/m1098).
func TestEveryServiceMutationCanNameItsDeploy(t *testing.T) {
	const (
		opensNone = "it opens no service deploy"
		run       = "it answers the cron run, not a deploy"
		sync      = "it can deploy many services: its sync names each one's deploy"
	)
	exempt := map[string]string{
		"addCustomDomain": opensNone, "deleteCustomDomain": opensNone, "verifyCustomDomain": opensNone,
		"setAutoscaling": opensNone, "disableAutoscaling": opensNone,
		"createShellSession": opensNone, "deleteService": opensNone,
		"createBuildSource": opensNone, "updateBuildSource": opensNone, "deleteBuildSource": opensNone,
		"disconnectBlueprint": opensNone, "planBlueprintSync": opensNone,
		"runCronJob": run, "cancelCronJobRun": run,
		"approveBlueprint": sync, "createBlueprint": sync, "createPlannedBlueprint": sync,
		"syncBlueprint": sync, "updateBlueprint": sync,
		"deleteDisk": "deprecated for removeDisk, which answers the disk and its deploy",
	}
	svc, _ := newService(&recordingStore{}, servingApp(nil))
	mutations := svc.GraphQLMutation()
	for name, field := range mutations {
		answer, _ := graphql.GetNamed(field.Type).(*graphql.Object)
		reports := answer != nil && answer.Fields()["latestDeployId"] != nil
		if _, ok := exempt[name]; ok == reports {
			t.Errorf("%s: names its deploy %v, exempt %v; answer a type with latestDeployId, or exempt it with the reason", name, reports, ok)
		}
	}
	for name := range exempt {
		if mutations[name] == nil {
			t.Errorf("%s is exempt and does not exist", name)
		}
	}
}
