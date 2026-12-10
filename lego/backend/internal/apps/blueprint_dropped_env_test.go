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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// droppedEnvManifest declares KEEP and DROP on one service; the file then
// drops DROP (droppedEnvLine).
const droppedEnvManifest = `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    envVars:
      - {key: KEEP, value: kept}
      - {key: DROP, value: dropped}
`

const droppedEnvLine = "      - {key: DROP, value: dropped}\n"

// A variable the file stops declaring stays on the service with its value, as
// on Render ("Render preserves existing environment variables, even if you omit
// them from the Blueprint file"), and is no longer the Blueprint's. The sync
// writes that into the record of what the file declares
// (core.AnnotationBlueprintEnv), so the plan has to offer it: a plan that read
// no_changes left the record naming DROP for good, and every surface kept
// listing it as managed (w33/m960, from w34-routine/548).
func TestADroppedEnvVarPlansAnUpdateAndTheSyncStopsManagingIt(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, droppedEnvManifest)
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bpID := created.Blueprint.ID
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatalf("approving the first sync: %v", err)
	}
	key := appKey(t, svc, "api")
	read := func() appv1alpha1.App {
		t.Helper()
		var app appv1alpha1.App
		if err := svc.Client.Get(ctx, key, &app); err != nil {
			t.Fatal(err)
		}
		return app
	}
	before := read()
	if got := before.Annotations[core.AnnotationBlueprintEnv]; got != "DROP,KEEP" {
		t.Fatalf("after the first sync the record is %q, want DROP,KEEP", got)
	}

	dropped := strings.Replace(droppedEnvManifest, droppedEnvLine, "", 1)
	svc.GitFetcher = fakeBlueprintFetcher{contents: dropped}
	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if plan.PlanningOutcome != PlanningPlanned || plan.Sync == nil {
		t.Fatalf("plan after the file dropped DROP = %+v, want a planned sync", plan)
	}
	var api *BlueprintPlanAction
	for i := range plan.Sync.Actions {
		if a := &plan.Sync.Actions[i]; a.Kind == BlueprintResourceService && a.Name == "api" {
			api = a
		}
	}
	if api == nil || api.Operation != BlueprintPlanUpdate || !slices.ContainsFunc(api.ChangedFields, func(c BlueprintFieldChange) bool { return c.Path == "envVars" }) {
		t.Fatalf("api's action = %+v, want an update naming envVars", api)
	}
	if want := "stops managing environment variable DROP, kept on the service"; api.Message != want {
		t.Errorf("api's plan message = %q, want %q", api.Message, want)
	}

	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", plan.Sync.ID, nil); err != nil {
		t.Fatalf("approving the plan: %v", err)
	}
	after := read()
	if got := after.Annotations[core.AnnotationBlueprintEnv]; got != "KEEP" {
		t.Errorf("after the sync the record is %q, want KEEP only", got)
	}
	values := map[string]string{}
	for _, e := range after.Spec.Env {
		values[e.Name] = e.Value
	}
	if values["DROP"] != "dropped" || values["KEEP"] != "kept" {
		t.Errorf("spec.Env after the sync = %v, want DROP and KEEP with their values", values)
	}
	// Only the record changed: the sync rolls no release for it.
	if a, b := after.Annotations[appv1alpha1.AnnotationReleaseGeneration], before.Annotations[appv1alpha1.AnnotationReleaseGeneration]; a != b {
		t.Errorf("release generation moved from %q to %q: a record change must not roll the service", b, a)
	}
	if got := st.blueprints[ids.BlueprintStorageID(bpID)].Manifest; got != dropped {
		t.Errorf("stored manifest after the sync = %q, want the file without DROP", got)
	}

	again, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan of the same file = %+v err=%v, want no_changes", again, err)
	}
}

// The plan offers the record's change only where it changes which variables
// read as the Blueprint's (secrets.declaredByBlueprint): a service the file
// still declares the same way, one no sync recorded a declaration for whose
// spec.Env is what the file declares, and one no Blueprint manages yet (the
// association records it) plan nothing for it.
func TestBlueprintEnvRecordChange(t *testing.T) {
	app := func(labeled bool, record *string, env ...string) *appv1alpha1.App {
		a := &appv1alpha1.App{}
		if labeled {
			a.Labels = map[string]string{core.LabelBlueprint: "exs-a"}
		}
		if record != nil {
			a.Annotations = map[string]string{core.AnnotationBlueprintEnv: *record}
		}
		for _, name := range env {
			a.Spec.Env = append(a.Spec.Env, appv1alpha1.EnvVar{Name: name, Value: "v"})
		}
		return a
	}
	record := func(s string) *string { return &s }
	for _, tc := range []struct {
		name     string
		live     *appv1alpha1.App
		owned    []string
		changed  bool
		released []string
	}{
		{"same record", app(true, record("DROP,KEEP"), "DROP", "KEEP"), []string{"DROP", "KEEP"}, false, nil},
		{"the file drops one", app(true, record("DROP,KEEP"), "DROP", "KEEP"), []string{"KEEP"}, true, []string{"DROP"}},
		{"the file drops every one", app(true, record("DROP,KEEP"), "DROP", "KEEP"), nil, true, []string{"DROP", "KEEP"}},
		{"the file declares a retained one again", app(true, record("KEEP"), "DROP", "KEEP"), []string{"DROP", "KEEP"}, true, nil},
		{"no record, the file declares every literal", app(true, nil, "DROP", "KEEP"), []string{"DROP", "KEEP"}, false, nil},
		{"no record, the file drops one", app(true, nil, "DROP", "KEEP"), []string{"KEEP"}, true, []string{"DROP"}},
		{"no record, debris no env verb accepts is never declared", app(true, nil, "KEEP", "BAD KEY"), []string{"KEEP"}, false, nil},
		{"no record, no variables", app(true, nil), nil, false, nil},
		{"no Blueprint manages it yet", app(false, nil, "DROP", "KEEP"), []string{"KEEP"}, false, nil},
		{"released by a disconnect", app(false, record(""), "DROP", "KEEP"), []string{"KEEP"}, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed, released := blueprintEnvRecordChange(tc.live, tc.owned)
			if changed != tc.changed || !slices.Equal(released, tc.released) {
				t.Errorf("blueprintEnvRecordChange = %v, %v; want %v, %v", changed, released, tc.changed, tc.released)
			}
		})
	}
}
