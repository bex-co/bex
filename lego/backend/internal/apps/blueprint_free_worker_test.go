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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m1000: a new background worker on Free is the one refusal of a
// render.yaml that lets the rest of the file apply. Render's records of the
// files these are rebuilt from are in ADR049 § A new background worker on Free
// ends the sync.

// freeWorkerFirst is the first of them: nothing references another service, and
// everything but the worker was created, whatever the file's order.
const freeWorkerFirst = `databases:
  - {name: ledger, plan: free, ipAllowList: []}
services:
  - {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free}
  - {name: site, type: web, runtime: static, repo: "https://github.com/a/other", branch: main, staticPublishPath: ./public}
  - {name: queue, type: keyvalue, plan: free, ipAllowList: []}
  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free}
`

// freeWorkerBetween is the second: front references api, another new service, and
// was not created.
const freeWorkerBetween = `databases:
  - {name: ledger, plan: free, ipAllowList: []}
services:
  - {name: queue, type: keyvalue, plan: free, ipAllowList: []}
  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free}
  - {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free}
  - {name: front, type: web, runtime: image, image: {url: "nginx:1"}, plan: free, envVars: [{key: API_HOST, fromService: {type: web, name: api, property: host}}]}
`

const jobsRefusal = `service "jobs": a background_worker requires a paid plan; plan must be one of starter|`

// recordedSyncs is the Blueprint store with what a sync's page reads: the actions
// each run planned, their states, and where its errors are.
type recordedSyncs struct {
	*fakeBlueprintStore
	plans, states, notices map[string]json.RawMessage
}

func (r *recordedSyncs) RecordBlueprintSyncPlan(_ context.Context, runID string, raw json.RawMessage) error {
	if r.plans[runID] == nil {
		r.plans[runID] = raw
	}
	return nil
}

func (r *recordedSyncs) RecordBlueprintSyncActionStates(_ context.Context, runID string, raw json.RawMessage) error {
	r.states[runID] = raw
	return nil
}

func (r *recordedSyncs) RecordBlueprintSyncErrorNotices(_ context.Context, runID string, raw json.RawMessage) error {
	r.notices[runID] = raw
	return nil
}

func (r *recordedSyncs) BlueprintPlannedSync(ctx context.Context, blueprintID, syncID string) (store.PlannedBlueprintSync, error) {
	p, err := r.fakeBlueprintStore.BlueprintPlannedSync(ctx, blueprintID, syncID)
	if raw := r.plans[syncID]; raw != nil && p.PlanActions == nil {
		p.PlanActions = raw
	}
	p.ActionStates, p.Notices = r.states[syncID], r.notices[syncID]
	return p, err
}

type freeWorkerWorkspace struct {
	*pushWorkspace
	syncs *recordedSyncs
}

func newFreeWorkerWorkspace(t *testing.T) freeWorkerWorkspace {
	t.Helper()
	w := newPushWorkspace(t)
	syncs := &recordedSyncs{fakeBlueprintStore: w.blueprints, plans: map[string]json.RawMessage{}, states: map[string]json.RawMessage{}, notices: map[string]json.RawMessage{}}
	w.svc.Blueprints = syncs
	return freeWorkerWorkspace{w, syncs}
}

// has reports which of names, each a service, Postgres or Key Value, the
// workspace has.
func (w freeWorkerWorkspace) has(t *testing.T, names ...string) string {
	t.Helper()
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	ctx := context.Background()
	if err := errors.Join(w.svc.Client.List(ctx, &apps), w.svc.Client.List(ctx, &databases), w.svc.Client.List(ctx, &keyValues)); err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{}
	for i := range apps.Items {
		live[core.AppPublicName(&apps.Items[i])] = true
	}
	for i := range databases.Items {
		live[databases.Items[i].Spec.Name] = true
	}
	for i := range keyValues.Items {
		live[keyValues.Items[i].Spec.Name] = true
	}
	return strings.Join(slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !live[name] }), " ")
}

// states are the actions of a sync that apply something, each with its state on
// the sync's page.
func (w freeWorkerWorkspace) states(t *testing.T, blueprintID, syncID string) (string, BlueprintSyncDetail) {
	t.Helper()
	d, err := w.svc.GetBlueprintSync(asMember("admin"), blueprintID, "tea-a", syncID)
	if err != nil {
		t.Fatalf("read sync %s: %v", syncID, err)
	}
	var out []string
	for i, a := range d.Actions {
		out = append(out, fmt.Sprintf("%s %s %s", a.Operation, a.Name, d.ActionStates[i].State))
	}
	return strings.Join(out, ", "), d
}

// lastSync is the newest run of a Blueprint, by both ids.
func (w freeWorkerWorkspace) lastSync() (blueprintID, syncID string) {
	run := w.blueprints.insertedSyncs[len(w.blueprints.insertedSyncs)-1]
	return run.BlueprintID, run.ID
}

func (w freeWorkerWorkspace) plan(t *testing.T, blueprintID, file string) string {
	t.Helper()
	v, err := w.svc.ValidateBlueprint(asMember("admin"), "tea-a", file, blueprintID)
	if err != nil || !v.Valid || v.Plan.Mode != "current_state" {
		t.Fatalf("plan = %+v, %v", v, err)
	}
	var out []string
	for _, a := range v.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			out = append(out, fmt.Sprintf("%s %s", a.Operation, a.Name))
		}
	}
	return strings.Join(out, ", ")
}

// Validate takes a file whose only fault is a new worker on Free, on every
// surface and at every nesting, and the plan warns at the worker's plan.
func TestAFileWithANewFreeWorkerValidatesWithAWarning(t *testing.T) {
	nested := `projects:
  - name: desk
    environments:
      - name: staging
        services:
          - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free}
          - name: jobs
            type: worker
            runtime: image
            image: {url: "nginx:1"}
            plan: free
`
	for name, tc := range map[string]struct {
		file, path string
		line       int
	}{
		"top level":      {freeWorkerFirst, "services[0].plan", 4},
		"an environment": {nested, "projects[0].environments[0].services[1].plan", 11},
	} {
		t.Run(name, func(t *testing.T) {
			w := newFreeWorkerWorkspace(t)
			direct, surfaces := validationSurfaces(t, core.WithWorkspace(asMember("admin"), "tea-a"), w.svc)(t, tc.file)
			if !direct.Valid || len(direct.Errors) != 0 {
				t.Fatalf("validate = %+v, want valid", direct)
			}
			for surface, answer := range surfaces {
				if fmt.Sprint(answer) != fmt.Sprint(direct) {
					t.Errorf("%s = %+v, want %+v", surface, answer, direct)
				}
			}
			v, err := w.svc.ValidateBlueprint(asMember("admin"), "tea-a", tc.file, "")
			if err != nil || len(v.warnings) != 1 {
				t.Fatalf("warnings = %+v, %v; want one", v.warnings, err)
			}
			warning := v.warnings[0]
			if !strings.Contains(warning.Error, jobsRefusal) || derefPath(warning.Path) != tc.path || warning.Line == nil || *warning.Line != tc.line {
				t.Errorf("warning = %q at %s, want the plan's refusal at %s, line %d", warning.Error, derefPath(warning.Path), tc.path, tc.line)
			}
			if !slices.ContainsFunc(v.Plan.Actions, func(a BlueprintPlanAction) bool {
				return a.Operation == BlueprintPlanCreate && a.Name == "jobs" && a.Plan == "free"
			}) {
				t.Errorf("plan = %+v, want the worker's create", v.Plan.Actions)
			}
			for _, line := range v.EstimatedPricing.Lines {
				if line.Name == "jobs" {
					t.Errorf("a worker the apply never creates is priced: %+v", line)
				}
			}
		})
	}
}

// Whatever else is wrong still refuses the file before the first write, and the
// answer keeps the worker's plan among the errors (w8-routine/241). So do the
// plans that stay refused: a private service's and an existing worker's.
func TestAFreeWorkerBesideAnotherFaultRefusesTheWholeFile(t *testing.T) {
	const web = `  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free}
`
	const worker = `  - {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free}
`
	for name, tc := range map[string]struct {
		setup func(t *testing.T, w freeWorkerWorkspace)
		file  string
		want  []string // each error's path
	}{
		"a private service on Free": {
			file: "services:\n" + web + worker + `  - {name: internal, type: pserv, runtime: image, image: {url: "nginx:1"}, plan: free}
`, want: []string{"services[1].plan", "services[2].plan"},
		},
		"another service's refusal": {
			file: "services:\n" + worker + `  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free, numInstances: 3}
`, want: []string{"services[0].plan", "services[1].numInstances"},
		},
		"a reference to a database nobody has": {
			file: "services:\n" + worker + `  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}, plan: free, envVars: [{key: URL, fromDatabase: {name: nowhere, property: host}}]}
`, want: []string{"services[0].plan", "services[1].envVars[0]"},
		},
		"another fault of the worker": {
			file: "services:\n" + web + `  - {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free, disk: {name: data, mountPath: relative, sizeGB: 1}}
`, want: []string{"services[1]", "services[1].plan"},
		},
		"an existing worker turned to Free": {
			setup: func(t *testing.T, w freeWorkerWorkspace) {
				w.mustSyncAsAdmin(t, "services:\n"+strings.Replace(worker, "plan: free", "plan: starter", 1))
			},
			file: "services:\n" + web + worker, want: []string{"services[1].plan"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newFreeWorkerWorkspace(t)
			if tc.setup != nil {
				tc.setup(t, w)
			}
			v, err := w.svc.ValidateBlueprint(asMember("admin"), "tea-a", tc.file, "")
			if err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, e := range v.Errors {
				paths = append(paths, derefPath(e.Path))
			}
			slices.Sort(paths)
			if v.Valid || !slices.Equal(paths, tc.want) {
				t.Fatalf("validate = valid %v, errors at %v (%+v); want refused at %v", v.Valid, paths, v.Errors, tc.want)
			}
			before := w.state(t)
			for apply, err := range map[string]error{
				"a sync": w.manualSync("admin", tc.file),
				"a push": w.pushError(tc.file),
				"a deploy": func() error {
					_, err := w.svc.DeployStack(asMember("admin"), DeployRequest{OwnerID: "tea-a", Manifest: tc.file})
					return err
				}(),
				"a create": func() error {
					_, err := w.svc.CreateBlueprint(asMember("admin"), "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/other", Branch: "main"})
					return err
				}(),
			} {
				if !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "Created before") {
					t.Errorf("%s = %v, want the file refused", apply, err)
				}
			}
			if after := w.state(t); after != before {
				t.Errorf("the refused file wrote:\n--- before\n%s\n--- after\n%s", before, after)
			}
		})
	}
}

// freeWorkerVerbs are the ways a file is applied. first applies one, and next is
// the way the same Blueprint, or a direct deploy, gets the corrected file.
var freeWorkerVerbs = map[string]struct {
	first, next func(w freeWorkerWorkspace, file string) error
	direct      bool // no sync records first
}{
	"deploy": {first: deploysFile(""), next: deploysFile(""), direct: true},
	// It registers its Blueprint once it applies the whole file.
	"deploy with a repo": {first: deploysFile("https://github.com/a/other"), next: deploysFile("https://github.com/a/other"), direct: true},
	"create":             {first: createsBlueprint, next: createsBlueprint},
	"create, then a push": {first: createsBlueprint, next: func(w freeWorkerWorkspace, file string) error {
		blueprintID, _ := w.lastSync()
		return pushesFile(blueprintID)(w, file)
	}},
	"approve": {
		first: func(w freeWorkerWorkspace, file string) error {
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
			planned, err := w.svc.CreatePlannedBlueprint(asMember("admin"), RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/other"}})
			if err != nil {
				return err
			}
			if planned.PlanningOutcome != PlanningPlanned || len(planned.Notices) == 0 || planned.Notices[0].Severity != "warning" || !strings.Contains(planned.Notices[0].Message, jobsRefusal) {
				return fmt.Errorf("the plan = %+v, want planned with the worker's warning", planned)
			}
			_, err = w.svc.ApproveBlueprint(asMember("admin"), planned.Blueprint.ID, "tea-a", "", nil)
			return err
		},
		// Render's next push finished the Blueprint with no approval.
		next: func(w freeWorkerWorkspace, file string) error {
			blueprintID, _ := w.lastSync()
			return pushesFile(blueprintID)(w, file)
		},
	},
	"sync": {first: syncsFile, next: syncsFile},
	"push": {first: pushesFile(pushTestBlueprint), next: pushesFile(pushTestBlueprint)},
}

func deploysFile(repo string) func(freeWorkerWorkspace, string) error {
	return func(w freeWorkerWorkspace, file string) error {
		_, err := w.svc.DeployStack(asMember("admin"), DeployRequest{OwnerID: "tea-a", Repo: repo, Manifest: file})
		return err
	}
}

func createsBlueprint(w freeWorkerWorkspace, file string) error {
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	_, err := w.svc.CreateBlueprint(asMember("admin"), "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/other", Branch: "main"})
	return err
}

func syncsFile(w freeWorkerWorkspace, file string) error { return w.manualSync("admin", file) }

// pushesFile runs the auto-sync a push of file starts. An Admin has put nothing
// under the Blueprint yet, so the push is an ordinary one.
func pushesFile(blueprintID string) func(freeWorkerWorkspace, string) error {
	return func(w freeWorkerWorkspace, file string) error {
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
		b := w.blueprints.blueprints[ids.BlueprintStorageID(blueprintID)]
		ctx := core.WithActingTenant(core.WithWorkspace(context.Background(), "tea-a"), "tea-a")
		_, err := w.svc.runSync(core.WithBlueprintSync(ctx), b, "", "", nil, nil)
		return err
	}
}

// The two files, through every verb: the same resources as on Render, the
// worker's refusal in the answer with what was created, one Blueprint that has
// them, and a corrected file that finishes it.
func TestEveryApplyOfAFreeWorkerCreatesTheRestAndTheNextOneFinishes(t *testing.T) {
	all := []string{"ledger", "queue", "site", "api", "front", "jobs"}
	for file, tc := range map[string]struct {
		manifest, created, waits string
		states, left             string
	}{
		"nothing references a new service": {
			manifest: freeWorkerFirst, created: "ledger queue site api",
			states: "create ledger success, create queue success, create api success, create jobs error, create site success", left: "create jobs",
		},
		"one references another": {
			manifest: freeWorkerBetween, created: "ledger queue api", waits: "front",
			states: "create ledger success, create queue success, create api success, create front created, create jobs error", left: "create front, create jobs",
		},
	} {
		for verb, v := range freeWorkerVerbs {
			for fix, corrected := range map[string]string{
				"without the worker": removeLine(tc.manifest, "name: jobs"),
				"on a paid plan":     strings.Replace(tc.manifest, `name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free`, `name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: starter`, 1),
			} {
				t.Run(file+"/"+verb+"/"+fix, func(t *testing.T) {
					w := newFreeWorkerWorkspace(t)
					known := len(w.blueprints.blueprints)
					err := v.first(w, tc.manifest)
					var coded *core.CodedError
					if !errors.As(err, &coded) || coded.Code != BlueprintStoppedCode || !errors.Is(err, core.ErrBadRequest) || !strings.HasPrefix(err.Error(), jobsRefusal) {
						t.Fatalf("%s = %v, want the worker's refusal, %s", verb, err, BlueprintStoppedCode)
					}
					for _, name := range strings.Fields(tc.created) {
						if !strings.Contains(err.Error(), fmt.Sprintf("%q (", name)) {
							t.Errorf("the answer does not name %s with its id: %v", name, err)
						}
					}
					if waits := strings.Contains(err.Error(), "Not applied"); waits != (tc.waits != "") || !strings.Contains(err.Error(), tc.waits) {
						t.Errorf("the answer = %v, want it to say that %q waits", err, tc.waits)
					}
					if got := w.has(t, all...); got != tc.created {
						t.Fatalf("created %q, want %q", got, tc.created)
					}
					if v.direct {
						if len(coded.Params) != 0 || len(w.blueprints.blueprints) != known || len(w.blueprints.insertedSyncs) != 0 {
							t.Errorf("a failed deploy recorded a Blueprint: %v", coded.Params)
						}
					} else {
						blueprintID, syncID := w.lastSync()
						if coded.Params["blueprintId"] != ids.BlueprintPublicID(blueprintID) || coded.Params["syncId"] != ids.BlueprintSyncPublicID(syncID) ||
							!strings.Contains(err.Error(), ids.BlueprintPublicID(blueprintID)) {
							t.Errorf("the answer names %v, want Blueprint %s and sync %s", coded.Params, blueprintID, syncID)
						}
						if b := w.blueprints.blueprints[blueprintID]; b.Status != store.BlueprintStatusError {
							t.Errorf("the Blueprint's status = %s, want error", b.Status)
						}
						states, sync := w.states(t, blueprintID, syncID)
						if sync.State != store.BlueprintSyncStateError || sync.ErrorMessage == nil || !strings.HasPrefix(*sync.ErrorMessage, jobsRefusal) {
							t.Errorf("the sync = %s %v, want error with the worker's refusal", sync.State, sync.ErrorMessage)
						}
						if states != tc.states {
							t.Errorf("states = %s\nwant %s", states, tc.states)
						}
						i := slices.IndexFunc(sync.Actions, func(a BlueprintPlanAction) bool { return a.Name == "jobs" })
						if !strings.HasPrefix(sync.ActionStates[i].Message, jobsRefusal) {
							t.Errorf("the worker's action says %q", sync.ActionStates[i].Message)
						}
						if len(sync.Errors) != 1 || !strings.HasPrefix(sync.Errors[0].Message, jobsRefusal) || !strings.HasSuffix(derefPath(sync.Errors[0].Path), "].plan") || sync.Errors[0].Line == nil {
							t.Errorf("the sync's errors = %+v, want the refusal where validation has it", sync.Errors)
						}
						// What the failed sync wrote is the Blueprint's.
						if got := w.plan(t, blueprintID, tc.manifest); got != tc.left {
							t.Errorf("the next plan of the same file = %q, want %q", got, tc.left)
						}
					}

					if err := v.next(w, corrected); err != nil {
						t.Fatalf("the corrected file = %v, want applied", err)
					}
					want := strings.Join(slices.DeleteFunc(slices.Clone(all), func(name string) bool {
						return !strings.Contains(corrected, "name: "+name+",")
					}), " ")
					if got := w.has(t, all...); got != want {
						t.Errorf("the corrected file leaves %q, want %q", got, want)
					}
					if verb == "deploy" {
						return
					}
					blueprintID, _ := w.lastSync()
					if b := w.blueprints.blueprints[blueprintID]; b.Status != store.BlueprintStatusInSync {
						t.Errorf("the finished Blueprint's status = %s, want in_sync", b.Status)
					}
					wantBlueprints := known
					if blueprintID != pushTestBlueprint {
						wantBlueprints++
					}
					if len(w.blueprints.blueprints) != wantBlueprints {
						t.Errorf("%d Blueprints, want %d: the corrected file continues the same one", len(w.blueprints.blueprints), wantBlueprints)
					}
					if got := w.plan(t, blueprintID, corrected); got != "" {
						t.Errorf("a plan of the finished file = %q, want no change", got)
					}
				})
			}
		}
	}
}

func removeLine(file, containing string) string {
	return strings.Join(slices.DeleteFunc(strings.SplitAfter(file, "\n"), func(line string) bool { return strings.Contains(line, containing) }), "")
}

const (
	freeJobs = `  - {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free}
`
	apiHost = `{key: API_HOST, fromService: {type: web, name: api, property: host}}`
)

// ownedBy is the Blueprint whose durable claim a resource has, and "" for none.
func (w freeWorkerWorkspace) ownedBy(kind store.BlueprintClaimKind, name string) string {
	return w.blueprints.claims[claimKey("tea-a", kind, name)]
}

// mustStop applies file as an Admin's Manual sync and asserts that it ended at a
// Free worker.
func (w freeWorkerWorkspace) mustStop(t *testing.T, file string) error {
	t.Helper()
	err := w.manualSync("admin", file)
	if !refusedBy(BlueprintStoppedCode, err) {
		t.Fatalf("sync = %v, want %s", err, BlueprintStoppedCode)
	}
	return err
}

// A sync that ends at the worker updates the services that exist, and leaves one
// that references a new service as it was. So it leaves one that copies a variable
// of that service, and one that service copies from: written apart, the two would
// run with different values until the next sync.
func TestASyncThatEndsAtAFreeWorkerUpdatesWhatWaitsForNothing(t *testing.T) {
	const token = `{key: TOKEN, value: %s}`
	copies := `{key: TOKEN, fromService: {type: web, name: gateway, envVarKey: TOKEN}}`
	file := func(image, secret, jobs string, gateway ...string) string {
		return "services:\n" + webEntry("  ", "plain", image) +
			webEntry("  ", "gateway", image, append([]string{fmt.Sprintf(token, secret)}, gateway...)...) +
			webEntry("  ", "client", image, copies) + webEntry("  ", "caller", image, `{key: GATEWAY, fromService: {type: web, name: gateway, property: host}}`) +
			webEntry("  ", "issuer", image, fmt.Sprintf(token, secret)) + webEntry("  ", "holder", image, append([]string{strings.Replace(copies, "gateway", "issuer", 1)}, gateway...)...) + jobs
	}
	w := newFreeWorkerWorkspace(t)
	w.mustSyncAsAdmin(t, file("a:1", "one", ""))

	api := webEntry("  ", "api", "a:2")
	err := w.mustStop(t, file("a:2", "two", api+freeJobs, apiHost))
	if !strings.Contains(err.Error(), `Not applied, because it needs a service that is not created yet: service "gateway", service "client", service "holder", service "issuer"`) {
		t.Errorf("answer = %v, want the four that wait named", err)
	}
	assert := func(when string, want map[string]string) {
		t.Helper()
		for name, image := range want {
			if got := w.app(t, name).Spec.Image; got != image {
				t.Errorf("%s: %s runs %s, want %s", when, name, got, image)
			}
		}
	}
	assert("after the failed sync", map[string]string{"plain": "a:2", "caller": "a:2", "api": "a:2", "gateway": "a:1", "client": "a:1", "issuer": "a:1", "holder": "a:1"})
	value := func(name, key string) string {
		for _, e := range w.app(t, name).Spec.Env {
			if e.Name == key {
				return e.Value
			}
		}
		return ""
	}
	for _, name := range []string{"gateway", "client", "issuer", "holder"} {
		if got := value(name, "TOKEN"); got != "one" {
			t.Errorf("%s runs with %q, want what it had", name, got)
		}
	}
	blueprintID, syncID := w.lastSync()
	if got, _ := w.states(t, blueprintID, syncID); !strings.Contains(got, "update gateway created") || !strings.Contains(got, "update client created") || !strings.Contains(got, "update plain success") {
		t.Errorf("states = %s", got)
	}

	w.mustSyncAsAdmin(t, file("a:2", "two", api, apiHost))
	for _, name := range []string{"gateway", "client", "issuer", "holder"} {
		if got := value(name, "TOKEN"); got != "two" {
			t.Errorf("%s runs with %q after the corrected file, want the file's", name, got)
		}
	}
	assert("after the corrected file", map[string]string{"gateway": "a:2", "client": "a:2", "issuer": "a:2", "holder": "a:2"})
}

// Such a sync ends the management of nothing: what the file no longer names stays
// the Blueprint's, and the sync that applies the whole file detaches it and says
// so.
func TestASyncThatEndsAtAFreeWorkerDetachesNothing(t *testing.T) {
	const flags = "envVarGroups:\n  - {name: flags, envVars: [{key: A, value: b}]}\n"
	w := newFreeWorkerWorkspace(t)
	w.mustSyncAsAdmin(t, flags+webFile("old", "a:1"))
	next := "envVarGroups:\n  - {name: fresh, envVars: [{key: A, value: b}]}\n" + webFile("api", "a:1")
	w.mustStop(t, next+freeJobs)

	if got := w.ownedBy(store.BlueprintClaimService, "old"); got != pushTestBlueprint {
		t.Errorf("old is claimed by %q, want the Blueprint that still manages it", got)
	}
	if got := w.app(t, "old").Labels[core.LabelBlueprint]; got != pushTestBlueprint {
		t.Errorf("old carries the label of %q", got)
	}
	groups := w.blueprints.envGroupClaims["tea-a|"+pushTestBlueprint]
	if groups["flags"] == "" || groups["fresh"] == "" {
		t.Errorf("env group claims = %v, want the dropped group's kept and the new one's added", groups)
	}
	for _, name := range []string{"jobs"} {
		if got := w.ownedBy(store.BlueprintClaimService, name); got != "" {
			t.Errorf("%s was never created and is claimed by %q", name, got)
		}
	}
	blueprintID, syncID := w.lastSync()
	states, sync := w.states(t, blueprintID, syncID)
	if !strings.Contains(states, "detach old created") || sync.Note != "" {
		t.Errorf("states = %s, note %q; want the detach not reached", states, sync.Note)
	}
	if got := w.plan(t, pushTestBlueprint, next); !strings.Contains(got, "detach old") || !strings.Contains(got, "detach flags") {
		t.Errorf("the next plan = %q, want it to detach old and flags", got)
	}

	w.mustSyncAsAdmin(t, next)
	if got := w.ownedBy(store.BlueprintClaimService, "old"); got != "" {
		t.Errorf("old is still claimed by %q after a whole sync", got)
	}
	if _, kept := w.blueprints.envGroupClaims["tea-a|"+pushTestBlueprint]["flags"]; kept {
		t.Error("the dropped group is still claimed after a whole sync")
	}
	_, syncID = w.lastSync()
	if run := w.blueprints.syncs[syncID]; !strings.Contains(run.Note, `"old"`) {
		t.Errorf("note = %q, want the detach named", run.Note)
	}
}

// A service that would wait and moves to another environment, is about to be
// isolated in its own or gives up a domain keeps the file refused whole: the
// groups it links and the settings of the environment it leaves go with it, and
// isolation would cut it off from what its old settings name. One that only gains a
// domain waits, and so does one whose environment stops being isolated, which it
// does with the next sync.
func TestAFreeWorkerBesideAHalfMoveRefusesTheWholeFile(t *testing.T) {
	in := func(environment, entry string) string {
		return "projects:\n  - name: desk\n    environments:\n      - name: " + environment + "\n        services:\n" + entry
	}
	const indent = "          "
	isolated := func(isolation, entry string) string {
		return strings.Replace(in("blue", entry), "        services:", "        networking: {isolation: "+isolation+"}\n        services:", 1)
	}
	api, domains := webEntry("  ", "api", "a:1"), func(list string) string {
		return strings.Replace(webEntry("  ", "front", "a:1", apiHost), "plan: starter", "plan: starter, domains: ["+list+"]", 1)
	}
	for name, tc := range map[string]struct {
		before, after string
		whole         bool
	}{
		"it moves to another environment": {
			before: in("blue", webEntry(indent, "front", "a:1")), after: in("green", webEntry(indent, "front", "a:1", apiHost)) + "services:\n" + api + freeJobs, whole: true,
		},
		"it leaves its environment": {
			before: in("blue", webEntry(indent, "front", "a:1")), after: "ungrouped:\n  services:\n  " + webEntry("  ", "front", "a:1", apiHost) + "services:\n" + api + freeJobs, whole: true,
		},
		"it gives up a domain": {
			before: "services:\n" + domains("a.acme.dev, b.acme.dev") + api, after: "services:\n" + domains("a.acme.dev") + strings.ReplaceAll(api, "api", "api2") + freeJobs + `  - {name: front2, type: web, runtime: image, image: {url: "a:1"}, plan: starter}
`, whole: true,
		},
		"its environment is isolated": {
			before: in("blue", webEntry(indent, "front", "a:1")), after: isolated("enabled", webEntry(indent, "front", "a:1", apiHost)) + "services:\n" + api + freeJobs, whole: true,
		},
		"its environment stops being isolated": {
			before: isolated("enabled", webEntry(indent, "front", "a:1")), after: isolated("disabled", webEntry(indent, "front", "a:1", apiHost)) + "services:\n" + api + freeJobs,
		},
		"it stays where it is": {
			before: in("blue", webEntry(indent, "front", "a:1")), after: in("blue", webEntry(indent, "front", "a:1", apiHost)) + "services:\n" + api + freeJobs,
		},
		"it gains a domain": {
			before: "services:\n" + webEntry("  ", "front", "a:1"), after: "services:\n" + domains("a.acme.dev") + api + freeJobs,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "it gives up a domain" {
				// front references the api the workspace has, and api2, a new one.
				tc.after = strings.Replace(tc.after, "name: api, property: host", "name: api2, property: host", 1)
			}
			w := newFreeWorkerWorkspace(t)
			w.svc.DomainTraffic = allowDomainTraffic{}
			w.mustSyncAsAdmin(t, tc.before)
			before := w.state(t)
			v, err := w.svc.ValidateBlueprint(asMember("admin"), "tea-a", tc.after, pushTestBlueprint)
			if err != nil || v.Valid == tc.whole {
				t.Fatalf("validate = %+v, %v; want valid %v", v, err, !tc.whole)
			}
			err = w.manualSync("admin", tc.after)
			if err == nil || !strings.Contains(err.Error(), jobsRefusal) {
				t.Fatalf("sync = %v, want the worker's refusal", err)
			}
			if !tc.whole {
				if !refusedBy(BlueprintStoppedCode, err) || w.has(t, "api", "jobs") != "api" {
					t.Fatalf("sync = %v, workspace has %q; want api created", err, w.has(t, "api", "jobs"))
				}
				return
			}
			if len(v.Errors) != 1 || !strings.HasSuffix(derefPath(v.Errors[0].Path), ".plan") {
				t.Errorf("errors = %+v, want the worker's plan alone", v.Errors)
			}
			if after := w.state(t); refusedBy(BlueprintStoppedCode, err) || after != before {
				t.Errorf("sync = %v, want the file refused with nothing written", err)
			}
		})
	}
}

// protection is the production environment's setting.
func (w freeWorkerWorkspace) protection(t *testing.T) string {
	t.Helper()
	for _, e := range w.st.environments {
		if e.Name == "production" {
			return e.ProtectedStatus
		}
	}
	t.Fatal("no production environment")
	return ""
}

// A looser setting of an environment is applied once what the sync writes has
// landed, the worker's refusal after it. It waits for the next sync while an
// existing service does: its own settings are still those of the file before.
func TestASyncThatEndsAtAFreeWorkerAppliesTheHeldSettings(t *testing.T) {
	file := func(services string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: production\n        permissions: {protection: disabled}\n        services:\n" + services
	}
	const indent = "          "
	jobs := indent + strings.TrimLeft(freeJobs, " ")
	for name, tc := range map[string]struct{ services, protection, state string }{
		"nothing that exists waits": {webEntry(indent, "api", "a:1") + webEntry(indent, "front", "a:1", apiHost) + jobs, core.ProtectedStatusUnprotected, "update production success"},
		"an existing service waits": {webEntry(indent, "api", "a:1") + webEntry(indent, "legacy", "a:1", apiHost) + jobs, core.ProtectedStatusProtected, "update production created"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newFreeWorkerWorkspace(t)
			w.mustStop(t, file(tc.services))
			if got := w.protection(t); got != tc.protection {
				t.Errorf("production is %s after the failed sync, want %s", got, tc.protection)
			}
			blueprintID, syncID := w.lastSync()
			if got, _ := w.states(t, blueprintID, syncID); !strings.Contains(got, tc.state) {
				t.Errorf("states = %s, want %q", got, tc.state)
			}
			w.mustSyncAsAdmin(t, file(removeLine(tc.services, "name: jobs")))
			if got := w.protection(t); got != core.ProtectedStatusUnprotected {
				t.Errorf("production is %s after the corrected file", got)
			}
		})
	}
}

// An env group a refused worker or a waiting service links in a protected
// environment stays an Admin's until a sync makes the link or drops it: its
// variables were written for that environment. One that a service the sync wrote
// links there is protected by that link.
func TestASyncThatEndsAtAFreeWorkerKeepsTheGroupsItHolds(t *testing.T) {
	const indent = "          "
	link := func(group string) string { return "envVars: [{fromGroup: " + group + "}]" }
	worker := indent + `- {name: jobs, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free, ` + link("for-jobs") + "}\n"
	groups := "envVarGroups:\n  - {name: for-jobs, envVars: [{key: K, value: v}]}\n  - {name: for-front, envVars: [{key: K, value: v}]}\n  - {name: for-api, envVars: [{key: K, value: v}]}\n"
	file := func(jobs string) string {
		return groups + "projects:\n  - name: shop\n    environments:\n      - name: production\n        services:\n" +
			webEntry(indent, "api", "a:1", "{fromGroup: for-api}") + webEntry(indent, "front", "a:1", apiHost, "{fromGroup: for-front}") + jobs
	}
	w := newFreeWorkerWorkspace(t)
	holds := func() map[string]int {
		listed, err := w.groups.ListEnvGroups(context.Background(), "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, g := range listed {
			if n := len(g.SyncHolds); n > 0 {
				out[g.Name] = n
			}
		}
		return out
	}
	w.mustStop(t, file(worker))
	if got := holds(); len(got) != 2 || got["for-jobs"] != 1 || got["for-front"] != 1 {
		t.Errorf("held after the failed sync: %v, want the groups of jobs and front", got)
	}
	w.mustSyncAsAdmin(t, file(""))
	if got := holds(); len(got) != 0 {
		t.Errorf("held after the corrected file: %v, want none", got)
	}
}

// Several workers, one of them in a project's environment, each fail with a reason
// of their own, and what they share with a created service is that service's: an
// env group and a build source. A service that takes a variable of a worker waits.
func TestEachRefusedWorkerFailsOnItsOwn(t *testing.T) {
	file := `envVarGroups:
  - {name: flags, envVars: [{key: A, value: b}]}
buildSources:
  - name: mono
    git: {repo: "https://github.com/a/app", branch: main, runtime: docker}
projects:
  - name: desk
    environments:
      - name: staging
        services:
          - {name: mailer, type: worker, runtime: image, image: {url: "nginx:1"}, plan: free}
services:
  - {name: jobs, type: worker, buildSource: mono, plan: free, envVars: [{fromGroup: flags}, {key: MODE, value: batch}]}
  - {name: api, type: web, buildSource: mono, plan: starter, envVars: [{fromGroup: flags}]}
  - {name: reader, type: web, runtime: image, image: {url: "nginx:1"}, plan: starter, envVars: [{key: MODE, fromService: {type: worker, name: jobs, envVarKey: MODE}}]}
`
	w := newFreeWorkerWorkspace(t)
	err := w.mustStop(t, file)
	const mailer = `service "mailer": a background_worker requires a paid plan`
	if !strings.Contains(err.Error(), jobsRefusal) || !strings.Contains(err.Error(), mailer) || !strings.Contains(err.Error(), `not created yet: service "reader"`) {
		t.Errorf("answer = %v, want both workers' refusals and reader waiting", err)
	}
	if got := w.has(t, "api", "jobs", "mailer", "reader"); got != "api" {
		t.Errorf("created %q, want api alone", got)
	}
	api := w.app(t, "api")
	if api.Spec.BuildSource == nil {
		t.Error("api has no build source")
	}
	if linked, err := w.svc.EnvGroups.LinkedGroupNames(asMember("admin"), api); err != nil || !slices.Equal(linked, []string{"flags"}) {
		t.Errorf("api links %v, %v; want flags", linked, err)
	}
	blueprintID, syncID := w.lastSync()
	states, sync := w.states(t, blueprintID, syncID)
	for i, a := range sync.Actions {
		want := map[string]string{"jobs": jobsRefusal, "mailer": mailer}[a.Name]
		if got := sync.ActionStates[i]; want != "" && (got.State != store.BlueprintSyncStateError || !strings.Contains(got.Message, want)) || want == "" && got.State == store.BlueprintSyncStateError {
			t.Errorf("%s = %+v, want %q (%s)", a.Name, got, want, states)
		}
	}
	var paths []string
	for _, e := range sync.Errors {
		paths = append(paths, derefPath(e.Path))
	}
	if !slices.Equal(paths, []string{"projects[0].environments[0].services[0].plan", "services[0].plan"}) {
		t.Errorf("the sync's errors are at %v", paths)
	}
}

// The answer of a direct deploy is the only place that names the sync: false
// variables of what it created.
func TestADeployThatEndsAtAFreeWorkerNamesTheVariablesItLeftUnset(t *testing.T) {
	w := newFreeWorkerWorkspace(t)
	_, err := w.svc.DeployStack(asMember("admin"), DeployRequest{OwnerID: "tea-a", Manifest: webFile("api", "a:1", "{key: STRIPE_KEY, sync: false}") +
		strings.Replace(freeJobs, "plan: free", "plan: free, envVars: [{key: QUEUE_KEY, sync: false}]", 1)})
	if !refusedBy(BlueprintStoppedCode, err) || !strings.Contains(err.Error(), `Created without a value, so set it: STRIPE_KEY of "api"`) || strings.Contains(err.Error(), "QUEUE_KEY") {
		t.Errorf("deploy = %v, want STRIPE_KEY named and not the variable of the worker it did not create", err)
	}
}

// A value given for a service the sync did not create is in no store, so the
// answer and the sync's page say that it is gone and where to give it again.
func TestAnApplyThatEndsAtAFreeWorkerNamesTheValuesItDidNotKeep(t *testing.T) {
	file := "services:\n" + webEntry("  ", "api", "a:1", "{key: API_KEY, sync: false}") + webEntry("  ", "front", "a:1", apiHost, "{key: STRIPE_KEY, sync: false}") +
		strings.Replace(freeJobs, "plan: free", "plan: free, envVars: [{key: QUEUE_KEY, sync: false}]", 1)
	const note = `A value given for a service that was not created is not kept. Give it again when you approve the next plan, or set it once a push has created the service: STRIPE_KEY of "front", QUEUE_KEY of "jobs"`
	const repo = "https://github.com/a/other"
	for verb, apply := range map[string]func(w freeWorkerWorkspace) error{
		"create": func(w freeWorkerWorkspace) error {
			_, err := w.svc.CreateBlueprint(asMember("admin"), "tea-a", CreateBlueprintRequest{Repo: repo, Branch: "main",
				EnvVarValues: map[string]string{"API_KEY": "s3cret-1", "STRIPE_KEY": "s3cret-2", "QUEUE_KEY": "s3cret-3"}})
			return err
		},
		"approve": func(w freeWorkerWorkspace) error {
			planned, err := w.svc.CreatePlannedBlueprint(asMember("admin"), RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: repo}})
			if err != nil {
				return err
			}
			values := planned.Sync.RequiredManualEnvVars
			for i := range values {
				value := fmt.Sprintf("s3cret-%d", i)
				values[i].Value = &value
			}
			_, err = w.svc.ApproveBlueprint(asMember("admin"), planned.Blueprint.ID, "tea-a", "", values)
			return err
		},
	} {
		t.Run(verb, func(t *testing.T) {
			w := newFreeWorkerWorkspace(t)
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
			err := apply(w)
			if !refusedBy(BlueprintStoppedCode, err) || !strings.Contains(err.Error(), note) || strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s = %v, want the keys named and no value", verb, err)
			}
			if _, sync := w.states(t, w.blueprints.insertedSyncs[0].BlueprintID, w.blueprints.insertedSyncs[0].ID); sync.Note != note {
				t.Errorf("the sync's note = %q, want %q", sync.Note, note)
			}
			if got := w.stored(t, "api")["API_KEY"]; !strings.HasPrefix(got, "s3cret") {
				t.Errorf("api was created with API_KEY %q", got)
			}
		})
	}
}

// unstampedSyncs fails the last claims a sync records.
type unstampedSyncs struct{ *recordedSyncs }

func (unstampedSyncs) RecordBlueprintEnvGroupClaims(context.Context, string, string, map[string]string) error {
	return errors.New("the database went away")
}

// A sync that ended at the worker and then fails to finish what it wrote fails
// with that, and its page does not answer the worker's refusal instead.
func TestALaterFailureOfASyncThatEndedAtAFreeWorkerIsItsError(t *testing.T) {
	w := newFreeWorkerWorkspace(t)
	w.svc.Blueprints = unstampedSyncs{w.syncs}
	err := w.manualSync("admin", webFile("api", "a:1")+freeJobs)
	if err == nil || refusedBy(BlueprintStoppedCode, err) || strings.Contains(err.Error(), "background_worker") {
		t.Errorf("sync = %v, want its own failure", err)
	}
	blueprintID, syncID := w.lastSync()
	states, sync := w.states(t, blueprintID, syncID)
	if len(sync.Errors) != 1 || sync.Errors[0].Message != "internal error" {
		t.Errorf("the sync's errors = %+v, want its own", sync.Errors)
	}
	if !strings.Contains(states, "create api success") || !strings.Contains(states, "create jobs error") {
		t.Errorf("states = %s, want what was created and what was refused", states)
	}
}

// An automatic sync of such a file updates the other services and fails once for
// the push: the queue does not try it again, and the next push is a sync of its
// own.
func TestAPushWithAFreeWorkerFailsOncePerPush(t *testing.T) {
	w := newFreeWorkerWorkspace(t)
	for i, image := range []string{"a:1", "a:2"} {
		state, message := w.push(t, webFile("api", image)+freeJobs)
		if state != store.BlueprintSyncStateError || !strings.HasPrefix(message, jobsRefusal) {
			t.Fatalf("push %d = %s (%s), want the worker's refusal", i+1, state, message)
		}
		if got := w.app(t, "api").Spec.Image; got != image {
			t.Errorf("push %d leaves api on %s, want %s", i+1, got, image)
		}
		if err := (&BlueprintAutoSyncWorker{Svc: w.svc}).tick(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := len(w.blueprints.insertedSyncs); got != i+1 {
			t.Fatalf("%d syncs after push %d, want one for each push", got, i+1)
		}
	}
	for _, intent := range w.blueprints.autoSyncIntents {
		if intent.State != store.BlueprintAutoSyncIntentFailed {
			t.Errorf("intent %s is %s, want failed", intent.ID, intent.State)
		}
	}
	w.mustPush(t, webFile("api", "a:2"))
}

// REST, GraphQL and MCP answer a sync and an approval that end at the worker with
// the same sentence, and the file's validation with the same verdict
// (TestAFileWithANewFreeWorkerValidatesWithAWarning).
func TestAnApplyThatEndsAtAFreeWorkerReadsTheSameOnEverySurface(t *testing.T) {
	for verb, surfaces := range map[string]blueprintSurfaces{"sync": syncSurfaces, "approve": approveSurfaces} {
		for _, surface := range blueprintSurfaceNames {
			t.Run(verb+" on "+surface, func(t *testing.T) {
				w := newFreeWorkerWorkspace(t)
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: freeWorkerBetween}
				if verb == "approve" {
					if _, err := w.svc.PlanBlueprint(asMember("admin"), pushTestBlueprint, "tea-a"); err != nil {
						t.Fatal(err)
					}
				}
				got := strings.ReplaceAll(surfaces.call(t, w.svc, asMember("admin"), surface, pushTestBlueprint, nil), `\"`, `"`)
				_, syncID := w.lastSync()
				for _, want := range []string{jobsRefusal, `Created before the apply stopped there: database "ledger" (dpg-`,
					`Not applied, because it needs a service that is not created yet: service "front"`, "Sync " + ids.BlueprintSyncPublicID(syncID)} {
					if !strings.Contains(got, want) {
						t.Errorf("answer = %q, want it to say %q", got, want)
					}
				}
				if surface != "GraphQL" && !strings.Contains(got, BlueprintStoppedCode) { // GraphQL's code is an extension
					t.Errorf("answer = %q, want the code %s", got, BlueprintStoppedCode)
				}
			})
		}
	}
}
