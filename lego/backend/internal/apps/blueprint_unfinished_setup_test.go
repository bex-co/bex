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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Blueprint is being set up until its whole file has been applied once, so
// what a first sync that failed halfway left out is still asked for
// (w8-routine/603).

// unfinishedFile is a first sync that creates api and then fails at jobs, on
// Free. front waits for both: it copies a variable of each.
var unfinishedFile = "services:\n" + webEntry("  ", "api", "a:1", "{key: API_KEY, sync: false}") +
	webEntry("  ", "front", "a:1", "{key: STRIPE_KEY, sync: false}",
		"{key: API_COPY, fromService: {type: web, name: api, envVarKey: API_KEY}}",
		"{key: QUEUE_COPY, fromService: {type: worker, name: jobs, envVarKey: QUEUE_KEY}}") +
	strings.Replace(freeJobs, "plan: free", "plan: free, envVars: [{key: QUEUE_KEY, sync: false}]", 1)

// finishedFile is it with the fault corrected.
var finishedFile = strings.Replace(unfinishedFile, "plan: free", "plan: starter", 1)

const unfinishedRepo = "https://github.com/a/other"

// answers gives each variable a plan asks for a value that starts with prefix.
func answers(required []ManualEnvVar, prefix string) []ManualEnvVar {
	out := slices.Clone(required)
	for i := range out {
		out[i].Value = new(prefix + out[i].Key)
	}
	return out
}

// asked is what a plan asks for, as "KEY of service".
func asked(required []ManualEnvVar) string {
	var out []string
	for _, v := range required {
		out = append(out, v.Key+" of "+v.ServiceName)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// refusedAppCreate fails the create of one App, by its public name, as an API
// server that goes away mid-apply does.
type refusedAppCreate struct {
	client.Client
	name *string
}

func (c refusedAppCreate) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	options := &client.CreateOptions{}
	options.ApplyOptions(opts)
	if app, isApp := obj.(*appv1alpha1.App); isApp && len(options.DryRun) == 0 && core.AppPublicName(app) == *c.name {
		return errors.New("apiserver unavailable")
	}
	return c.Client.Create(ctx, obj, opts...)
}

// newUnfinished is a workspace whose Blueprint was planned and approved with a
// value for every variable, and whose first sync created api alone.
func newUnfinished(t *testing.T, file, unavailable string) (freeWorkerWorkspace, string) {
	t.Helper()
	w := newFreeWorkerWorkspace(t)
	w.svc.Client = refusedAppCreate{w.svc.Client, &unavailable}
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	planned, err := w.svc.CreatePlannedBlueprint(asMember("admin"), RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: unfinishedRepo}})
	if err != nil {
		t.Fatal(err)
	}
	if got := asked(planned.Sync.RequiredManualEnvVars); got != "API_KEY of api, QUEUE_KEY of jobs, STRIPE_KEY of front" {
		t.Fatalf("the first plan asks for %q", got)
	}
	_, err = w.svc.ApproveBlueprint(asMember("admin"), planned.Blueprint.ID, "tea-a", "", answers(planned.Sync.RequiredManualEnvVars, "first-"))
	if err == nil || strings.Contains(err.Error(), "first-") {
		t.Fatalf("the first approval = %v, want a failure that names no value", err)
	}
	unavailable = ""
	if got := w.has(t, "api", "front", "jobs"); got != "api" {
		t.Fatalf("the first approval created %q, want api alone", got)
	}
	return w, ids.BlueprintStorageID(planned.Blueprint.ID)
}

func (w freeWorkerWorkspace) mustPlan(t *testing.T, blueprintID, file string) BlueprintPlanResult {
	t.Helper()
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	p, err := w.svc.PlanBlueprint(asMember("admin"), blueprintID, "tea-a")
	if err != nil || p.PlanningOutcome != PlanningPlanned {
		t.Fatalf("plan = %+v, %v; want planned", p, err)
	}
	return p
}

// wantEnv checks the variables a service's store holds.
func (w freeWorkerWorkspace) wantEnv(t *testing.T, service string, want map[string]string) {
	t.Helper()
	if got := w.stored(t, service); !maps.Equal(got, want) {
		t.Errorf("%s has %v, want %v", service, got, want)
	}
}

// wantUpdate checks that the Blueprint ignores sync: false from now on, for a
// service its file gains too.
func (w freeWorkerWorkspace) wantUpdate(t *testing.T, blueprintID, file string) {
	t.Helper()
	p := w.mustPlan(t, blueprintID, file+webEntry("  ", "extra", "a:1", "{key: EXTRA_KEY, sync: false}"))
	if got := asked(p.Sync.RequiredManualEnvVars); got != "" {
		t.Errorf("a plan after the whole file was applied asks for %q", got)
	}
}

func TestAPlanAfterAFailedFirstSyncAsksForWhatIsMissing(t *testing.T) {
	for name, tc := range map[string]struct {
		file, unavailable string // what the first approval applies, and the service it cannot create
	}{
		"it ended at a Free worker":          {file: unfinishedFile},
		"the API server refused one service": {file: finishedFile, unavailable: "jobs"},
	} {
		t.Run(name, func(t *testing.T) {
			w, id := newUnfinished(t, tc.file, tc.unavailable)
			p := w.mustPlan(t, id, finishedFile)
			if got := asked(p.Sync.RequiredManualEnvVars); got != "QUEUE_KEY of jobs, STRIPE_KEY of front" {
				t.Fatalf("the next plan asks for %q", got)
			}
			waiting, err := w.svc.PlannedSync(asMember("admin"), id, "tea-a")
			if err != nil || waiting == nil || asked(waiting.RequiredManualEnvVars) != asked(p.Sync.RequiredManualEnvVars) {
				t.Errorf("the waiting plan = %+v, %v; want the same variables", waiting, err)
			}
			if raw, err := json.Marshal(p); err != nil || strings.Contains(string(raw), "first-") {
				t.Errorf("the plan repeats a value: %s, %v", raw, err)
			}
			if _, err := w.svc.ApproveBlueprint(asMember("admin"), id, "tea-a", p.Sync.ID, nil); !refusedBy("BLUEPRINT_MANUAL_ENV_VARS_MISSING", err) {
				t.Errorf("an approval without them = %v", err)
			}
			if _, err := w.svc.ApproveBlueprint(asMember("admin"), id, "tea-a", p.Sync.ID, answers(p.Sync.RequiredManualEnvVars, "second-")); err != nil {
				t.Fatal(err)
			}
			w.wantEnv(t, "api", map[string]string{"API_KEY": "first-API_KEY"})
			w.wantEnv(t, "jobs", map[string]string{"QUEUE_KEY": "second-QUEUE_KEY"})
			w.wantEnv(t, "front", map[string]string{"STRIPE_KEY": "second-STRIPE_KEY", "API_COPY": "first-API_KEY", "QUEUE_COPY": "second-QUEUE_KEY"})
			w.wantUpdate(t, id, finishedFile)
		})
	}
}

// A push, or a manual sync, asks nobody: it creates what is missing, leaves a
// copy of an unanswered variable empty as a first create does, and names what it
// left unset where its history is read.
func TestASyncAfterAFailedFirstOneNamesTheVariablesItLeftUnset(t *testing.T) {
	const note = `Created without a value, so set it: STRIPE_KEY of "front", QUEUE_KEY of "jobs"`
	for verb, apply := range map[string]func(w freeWorkerWorkspace, id string) error{
		"push": func(w freeWorkerWorkspace, id string) error { return pushesFile(id)(w, finishedFile) },
		"manual sync": func(w freeWorkerWorkspace, id string) error {
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: finishedFile}
			res, err := w.svc.SyncBlueprint(asMember("admin"), id, "tea-a", "", "", nil)
			if got := asked(res.Stack.RequiredManualEnvVars); err == nil && got != "QUEUE_KEY of jobs, STRIPE_KEY of front" {
				return fmt.Errorf("the answer leaves %q unset", got)
			}
			return err
		},
	} {
		t.Run(verb, func(t *testing.T) {
			w, id := newUnfinished(t, unfinishedFile, "")
			if err := apply(w, id); err != nil {
				t.Fatal(err)
			}
			w.wantEnv(t, "api", map[string]string{"API_KEY": "first-API_KEY"})
			w.wantEnv(t, "jobs", map[string]string{})
			w.wantEnv(t, "front", map[string]string{"API_COPY": "first-API_KEY"})
			if _, syncID := w.lastSync(); w.blueprints.syncs[syncID].Note != note {
				t.Errorf("the sync's note = %q, want %q", w.blueprints.syncs[syncID].Note, note)
			}
			// An update refuses the copy of a variable that its source does not have.
			if _, err := w.env.SetEnvVar(asMember("admin"), "jobs", "QUEUE_KEY", secrets.EnvVarWrite{Value: "set-later", ValueSet: true}); err != nil {
				t.Fatal(err)
			}
			w.wantUpdate(t, id, finishedFile)
		})
	}
}

// A push that fails halfway too names only what it created: the next plan asks
// for the rest.
func TestAPushThatFailsHalfwayAgainNamesOnlyWhatItCreated(t *testing.T) {
	// front needs api alone, which exists by the second sync.
	file := strings.Replace(unfinishedFile, ", {key: QUEUE_COPY, fromService: {type: worker, name: jobs, envVarKey: QUEUE_KEY}}", "", 1)
	for name, tc := range map[string]struct{ file, unavailable, refusal, unset, asks string }{
		"at the Free worker": {file: file, refusal: BlueprintStoppedCode, unset: `STRIPE_KEY of "front"`, asks: "QUEUE_KEY of jobs"},
		// front copies a variable of a service that exists, so it is created last.
		"at the API server": {file: strings.Replace(file, "plan: free", "plan: starter", 1), unavailable: "front", refusal: "apiserver unavailable",
			unset: `QUEUE_KEY of "jobs"`, asks: "STRIPE_KEY of front"},
	} {
		t.Run(name, func(t *testing.T) {
			w, id := newUnfinished(t, file, "")
			unavailable := tc.unavailable
			w.svc.Client = refusedAppCreate{w.svc.Client, &unavailable}
			err := pushesFile(id)(w, tc.file)
			if !refusedBy(tc.refusal, err) {
				t.Fatalf("push = %v, want %s", err, tc.refusal)
			}
			note := "Created without a value, so set it: " + tc.unset
			if tc.refusal == BlueprintStoppedCode && !strings.Contains(err.Error(), note) {
				t.Errorf("the answer = %v, want %q in it", err, note)
			}
			if _, syncID := w.lastSync(); w.blueprints.syncs[syncID].Note != note {
				t.Errorf("the sync's note = %q, want %q", w.blueprints.syncs[syncID].Note, note)
			}
			unavailable = ""
			p := w.mustPlan(t, id, strings.Replace(file, "plan: free", "plan: starter", 1))
			if got := asked(p.Sync.RequiredManualEnvVars); got != tc.asks {
				t.Errorf("the next plan asks for %q, want %q", got, tc.asks)
			}
		})
	}
}

// Turning auto-sync off and on again rewrites the status, not what was applied.
func TestAFailedFirstSyncIsUnfinishedWhateverTheStatusSays(t *testing.T) {
	w, id := newUnfinished(t, unfinishedFile, "")
	for _, on := range []bool{false, true} {
		b, err := w.svc.UpdateBlueprint(asMember("admin"), id, "tea-a", UpdateBlueprintRequest{AutoSync: &on})
		if err != nil {
			t.Fatal(err)
		}
		p := w.mustPlan(t, id, finishedFile)
		if got := asked(p.Sync.RequiredManualEnvVars); got != "QUEUE_KEY of jobs, STRIPE_KEY of front" {
			t.Errorf("a plan with the status %s asks for %q", b.Status, got)
		}
	}
}

// A Blueprint that has once been in sync stays an update when a later sync fails
// halfway, and so does one whose plan found nothing left to do.
func TestALaterFailedSyncDoesNotStartSetupAgain(t *testing.T) {
	w, id := newUnfinished(t, unfinishedFile, "")
	apiOnly := webFile("api", "a:1", "{key: API_KEY, sync: false}")
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: apiOnly}
	if p, err := w.svc.PlanBlueprint(asMember("admin"), id, "tea-a"); err != nil || p.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("plan of what exists = %+v, %v; want no changes", p, err)
	}
	if status := w.blueprints.blueprints[id].Status; status != store.BlueprintStatusError {
		t.Fatalf("the status = %s, want error, which the plan leaves alone", status)
	}
	w.wantUpdate(t, id, apiOnly)
	const without = "services:\n"
	stops := without + webEntry("  ", "api", "a:1") + webEntry("  ", "late", "a:1", "{key: LATE_KEY, sync: false}") + freeJobs
	if err := pushesFile(id)(w, stops); !refusedBy(BlueprintStoppedCode, err) || strings.Contains(err.Error(), "LATE_KEY") {
		t.Fatalf("push = %v, want %s and no word of an ignored variable", err, BlueprintStoppedCode)
	}
	w.wantUpdate(t, id, stops)
}
