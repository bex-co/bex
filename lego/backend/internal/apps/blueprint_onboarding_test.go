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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// --- fakeBlueprintStore: blueprintPlanStore (w2/m256) ---

// CreatePlannedBlueprint mirrors the store (w8/m153): always a new row.
func (f *fakeBlueprintStore) CreatePlannedBlueprint(_ context.Context, b store.Blueprint) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b.ID == "" {
		f.plannedCreates++
		b.ID = fmt.Sprintf("blp-fake%016d", f.plannedCreates)
	}
	if b.ExistingResources == "" {
		b.ExistingResources = store.BlueprintExistingAdopt
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now().UTC()
	}
	b.Status, b.ExecutionGeneration = store.BlueprintStatusCreated, 1
	if b.ExistingResources == store.BlueprintExistingCreateNew && b.ResourceSuffix == "" {
		// The PG store mints a random one; distinct per create here too.
		b.ResourceSuffix = fmt.Sprintf("t%03d", f.plannedCreates%1000)
	}
	f.blueprints[b.ID] = b
	return b, nil
}

func (f *fakeBlueprintStore) UndoPlannedBlueprintCreate(_ context.Context, created store.Blueprint) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.blueprints, created.ID)
	return nil
}

func (f *fakeBlueprintStore) BlueprintNameTaken(_ context.Context, tenantID, name, exceptID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.blueprints {
		if b.TenantID == tenantID && strings.EqualFold(b.Name, name) && b.ID != exceptID &&
			b.Status != "disconnected" && b.Status != store.BlueprintStatusCreated {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeBlueprintStore) InsertPlannedBlueprintSync(_ context.Context, p store.PlannedBlueprintSync) (store.PlannedBlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p.ID == "" {
		p.ID = ids.New(ids.BlueprintSync)
	}
	if f.planned == nil {
		f.planned = map[string]store.PlannedBlueprintSync{}
	}
	p.CreatedAt = time.Now()
	f.planned[p.ID] = p
	f.syncs[p.ID] = p.BlueprintSync
	f.insertedSyncs = append(f.insertedSyncs, p.BlueprintSync)
	return p, nil
}

func (f *fakeBlueprintStore) LatestBlueprintPlan(_ context.Context, blueprintID string, now time.Time) (store.PlannedBlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.insertedSyncs) - 1; i >= 0; i-- {
		id := f.insertedSyncs[i].ID
		p, planned := f.planned[id]
		run := f.syncs[id]
		if !planned || run.BlueprintID != blueprintID || waitingPlanExpired(run, now) {
			continue
		}
		p.BlueprintSync = run
		return p, nil
	}
	return store.PlannedBlueprintSync{}, fmt.Errorf("Blueprint sync: %w", store.ErrNotFound)
}

// waitingPlanExpired mirrors the store (w32/075): a plan still waiting for
// approval store.BlueprintPlanApprovalWindow after it was planned is deleted.
func waitingPlanExpired(run store.BlueprintSync, now time.Time) bool {
	return run.State == store.BlueprintSyncStateCreated && !run.StartedAt.After(now.Add(-store.BlueprintPlanApprovalWindow))
}

func (f *fakeBlueprintStore) DeleteExpiredBlueprintPlans(_ context.Context, now time.Time, limit int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	deleted := 0
	for _, inserted := range f.insertedSyncs {
		if deleted == limit {
			break
		}
		run, ok := f.syncs[inserted.ID]
		if !ok || !waitingPlanExpired(run, now) {
			continue
		}
		delete(f.syncs, run.ID)
		delete(f.planned, run.ID)
		deleted++
	}
	return deleted, nil
}

func (f *fakeBlueprintStore) SettleNoChangesPlan(_ context.Context, blueprintID, tenantID, manifest string) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[blueprintID]
	if !ok || b.TenantID != tenantID || b.Status == "disconnected" {
		return store.Blueprint{}, fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	// A plan still waiting is left as it is (w32/073).
	now := time.Now()
	b.NoChangesPlannedAt = &now
	if b.FirstAppliedAt == nil {
		b.FirstAppliedAt = &now
	}
	if b.Status == store.BlueprintStatusCreated && b.ActiveRunID == "" {
		b.Status, b.Manifest, b.LastSyncAt = fakeProjectStatus(store.BlueprintSyncStateSuccess, b.AutoSync), manifest, &now
	}
	f.blueprints[blueprintID] = b
	return b, nil
}

func (f *fakeBlueprintStore) BlueprintPlannedSync(_ context.Context, blueprintID, syncID string) (store.PlannedBlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	run, ok := f.syncs[syncID]
	if !ok || run.BlueprintID != blueprintID {
		return store.PlannedBlueprintSync{}, fmt.Errorf("Blueprint sync: %w", store.ErrNotFound)
	}
	p := f.planned[syncID]
	p.BlueprintSync = run
	return p, nil
}

// onboardingManifest declares one web service with one sync:false prompt.
const onboardingManifest = `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    envVars:
      - {key: API_TOKEN, sync: false}
`

func newOnboardingService(t *testing.T, manifest string) (*Service, *fakeBlueprintStore, context.Context) {
	t.Helper()
	st := newFakeBlueprintStore()
	svc := newBlueprintService(st, fakeWorkspace{"user-a": "tea-a"})
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifest}
	svc.EnvSeeder = &fakeSeeder{}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
	return svc, st, ctx
}

// approvedBlueprint is an approved Blueprint of manifest.
func approvedBlueprint(t *testing.T, manifest string) (*Service, *fakeBlueprintStore, context.Context, string) {
	t.Helper()
	svc, st, ctx := newOnboardingService(t, manifest)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	return svc, st, ctx, res.Blueprint.ID
}

func coded(t *testing.T, err error) string {
	t.Helper()
	var c *core.CodedError
	if !errors.As(err, &c) {
		t.Fatalf("err = %v, want a coded error", err)
	}
	return c.Code
}

// w2/m256: Render's onboarding — create plans without applying, approve
// applies the planned sync with its manual env vars, and a sync that changes
// nothing is not saved.
func TestBlueprintOnboardingCreatePlanApprove(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.example"}

	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.PlanningOutcome != PlanningPlanned || res.Sync == nil || res.Sync.State != store.BlueprintSyncStateCreated {
		t.Fatalf("create = %+v, want a planned sync in the created state", res)
	}
	if res.Blueprint == nil || res.Blueprint.Status != store.BlueprintStatusCreated || res.Blueprint.OwnerID != "tea-a" || res.Blueprint.Branch != DefaultBlueprintBranch {
		t.Fatalf("blueprint = %+v, want created on main owned by tea-a", res.Blueprint)
	}
	want := []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN"}}
	if got := res.Sync.RequiredManualEnvVars; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("requiredManualEnvVars = %+v, want %+v", got, want)
	}
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 0 {
		t.Fatalf("create applied resources: %d Apps, err %v", len(apps.Items), err)
	}
	bpID := res.Blueprint.ID
	// w2/m269: the create answers with Render's exs- spelling (the pinned CLI
	// refuses anything else) and links the planned sync's own page by it, in
	// Render's /blueprint/<id>/sync/<syncId> shape ("Link to this Sync in the
	// Render Dashboard", w3/m678).
	if want := "https://dashboard.example/blueprint/" + bpID + "/sync/" + res.Sync.ID; !strings.HasPrefix(bpID, "exs-") || !strings.HasPrefix(res.Sync.ID, "exe-") || res.Sync.DashboardURL != want {
		t.Fatalf("blueprint id %q / dashboardUrl %q, want %q", bpID, res.Sync.DashboardURL, want)
	}

	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err == nil || coded(t, err) != "BLUEPRINT_MANUAL_ENV_VARS_MISSING" {
		t.Fatalf("approve without the prompt value: err = %v", err)
	}
	unknown := "x"
	// The durable blp- key addresses the same Blueprint as its exs- alias.
	if _, err := svc.ApproveBlueprint(ctx, ids.BlueprintStorageID(bpID), "tea-a", "", []ManualEnvVar{{ServiceType: "web", ServiceName: "other", Key: "API_TOKEN", Value: &unknown}}); err == nil || coded(t, err) != "BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN" {
		t.Fatalf("approve with an unknown value: err = %v", err)
	}

	token := "s3cret"
	approved, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN", Value: &token}})
	if err != nil {
		t.Fatal(err)
	}
	if approved.ID != res.Sync.ID || approved.State != store.BlueprintSyncStateSuccess || approved.Commit.ID != res.Sync.Commit.ID {
		t.Fatalf("approved = %+v, want the planned sync %s applied", approved, res.Sync.ID)
	}
	// Render: "Link to the sync in the Render Dashboard" (w3/m678).
	if want := "https://dashboard.example/blueprint/" + bpID + "/sync/" + approved.ID; approved.DashboardURL != want {
		t.Fatalf("approved dashboardUrl = %q, want %q (w3/m678)", approved.DashboardURL, want)
	}
	if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("approve created %d Apps (err %v), want 1", len(apps.Items), err)
	}
	if b := st.blueprints[ids.BlueprintStorageID(bpID)]; b.Status != store.BlueprintStatusInSync {
		t.Errorf("status after approval = %q, want in_sync", b.Status)
	}
	seeds := svc.EnvSeeder.(*fakeSeeder).seeds
	if len(seeds) != 1 || seeds[0].literals["API_TOKEN"] != token {
		t.Errorf("seeded = %+v, want API_TOKEN=%q on api", seeds, token)
	}

	// Re-planning the unchanged file finds nothing to approve.
	again, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges || again.Sync != nil {
		t.Fatalf("re-plan = %+v err=%v, want no_changes with no sync", again, err)
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err == nil || coded(t, err) != "BLUEPRINT_NOTHING_TO_APPROVE" {
		t.Fatalf("approve after an applied sync: err = %v", err)
	}
}

// w22/071: a blank sync:false answer is what Render makes of it. Render's
// /blueprint/new records a value only once its field is typed in, so a field
// left blank sends no entry and the service gets no variable, which keeps an
// image's ENV default (deploy-zulip's "leave empty to use onrender.com
// domain"); bex's page leaves blank fields out of envVarValues. An approve
// entry whose value is "" sets the variable to an empty string, as Render's
// CLI says of the same manualEnvVars: "any value you leave as an empty string
// is set to an empty string" (render-oss/cli v2.43.0 blueprints approve).
func TestBlueprintBlankPromptAnswerIsWhatRenderMakesOfIt(t *testing.T) {
	seeded := func(svc *Service) (value string, ok bool) {
		for _, seed := range svc.EnvSeeder.(*fakeSeeder).seeds {
			if v, set := seed.literals["API_TOKEN"]; set {
				value, ok = v, true
			}
		}
		return value, ok
	}

	t.Run("a field left blank on the dashboard creates no variable", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, onboardingManifest)
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: `mutation {
			createBlueprint(repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a", name:"stack") { id }
		}`})
		if len(out.Errors) != 0 {
			t.Fatal(out.Errors)
		}
		getTenantApp(t, svc.Client, "tea-a", "api")
		if value, ok := seeded(svc); ok {
			t.Fatalf("an unanswered prompt set API_TOKEN=%q, want no variable", value)
		}
	})

	t.Run("an empty approve value sets an empty variable", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, onboardingManifest)
		res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"},
		})
		if err != nil {
			t.Fatal(err)
		}
		empty := ""
		if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN", Value: &empty}}); err != nil {
			t.Fatalf("approve with an empty value: %v", err)
		}
		if value, ok := seeded(svc); !ok || value != "" {
			t.Fatalf("API_TOKEN seeded = %q (set %v), want an empty string", value, ok)
		}
	})
}

// w8-routine/606: a field left blank on a sync's page is a field left blank on
// Create Blueprint: the approval says so, and its variable is not created. A
// variable the approval does not mention is still refused, by name.
func TestApprovalLeavesAVariableUnsetOnPurpose(t *testing.T) {
	const secret = "sk-typed"
	approve := func(t *testing.T, w freeWorkerWorkspace, id string, entries ...map[string]any) string {
		t.Helper()
		out := graphql.Do(graphql.Params{
			Schema: blueprintSchema(t, w.svc), Context: asMember("admin"), VariableValues: map[string]any{"id": id, "vars": entries},
			RequestString: `mutation($id: String!, $vars: [BlueprintManualEnvVarInput]) {
				approveBlueprint(id: $id, ownerId: "tea-a", manualEnvVars: $vars) { state } }`,
		})
		if len(out.Errors) == 0 {
			return ""
		}
		return out.Errors[0].Message
	}
	entry := func(service, serviceType, key string, answer map[string]any) map[string]any {
		out := map[string]any{"serviceName": service, "serviceType": serviceType, "key": key}
		maps.Copy(out, answer)
		return out
	}
	value, unset := map[string]any{"value": secret}, map[string]any{"leaveUnset": true}
	planned := func(t *testing.T) (freeWorkerWorkspace, string) {
		t.Helper()
		w := newFreeWorkerWorkspace(t)
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: finishedFile}
		p, err := w.svc.CreatePlannedBlueprint(asMember("admin"), RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: unfinishedRepo}})
		if err != nil {
			t.Fatal(err)
		}
		return w, p.Blueprint.ID
	}

	t.Run("applies without it", func(t *testing.T) {
		w, id := planned(t)
		if refusal := approve(t, w, id, entry("api", "web", "API_KEY", value), entry("front", "web", "STRIPE_KEY", value), entry("jobs", "worker", "QUEUE_KEY", unset)); refusal != "" {
			t.Fatal(refusal)
		}
		w.wantEnv(t, "api", map[string]string{"API_KEY": secret})
		w.wantEnv(t, "jobs", map[string]string{})
		// The copy of a variable that has no value is left out too.
		w.wantEnv(t, "front", map[string]string{"STRIPE_KEY": secret, "API_COPY": secret})
		const note = `Created without a value, so set it: QUEUE_KEY of "jobs"`
		var notes []string
		for _, run := range w.blueprints.syncs {
			notes = append(notes, run.Note)
		}
		if !slices.Equal(notes, []string{note}) {
			t.Errorf("the sync's note = %q, want %q", notes, note)
		}
	})

	for name, tc := range map[string]struct {
		queue map[string]any // the answer for QUEUE_KEY, nil for none
		want  string
	}{
		"not mentioned":           {nil, `approving this sync requires values for: worker "jobs" key "QUEUE_KEY"`},
		"mentioned with no value": {map[string]any{}, `approving this sync requires values for: worker "jobs" key "QUEUE_KEY"`},
		"leaveUnset false":        {map[string]any{"leaveUnset": false}, `approving this sync requires values for: worker "jobs" key "QUEUE_KEY"`},
		"a value and leaveUnset":  {map[string]any{"value": secret, "leaveUnset": true}, "manualEnvVars[2] has both value and leaveUnset; send one"},
	} {
		t.Run(name, func(t *testing.T) {
			w, id := planned(t)
			entries := []map[string]any{entry("api", "web", "API_KEY", value), entry("front", "web", "STRIPE_KEY", unset)}
			if tc.queue != nil {
				entries = append(entries, entry("jobs", "worker", "QUEUE_KEY", tc.queue))
			}
			if refusal := approve(t, w, id, entries...); !strings.Contains(refusal, tc.want) || strings.Contains(refusal, secret) || strings.Contains(refusal, "STRIPE_KEY") {
				t.Errorf("refusal = %q, want %q", refusal, tc.want)
			}
			if got := w.has(t, "api", "front", "jobs"); got != "" {
				t.Errorf("a refused approval created %q", got)
			}
		})
	}
}

// w8-routine/607: a file can give a build source and a service one name, and
// each asks for a value of its own.
func TestBlueprintTellsABuildSourceFromAServiceOfItsName(t *testing.T) {
	const manifest = `buildSources:
  - name: shared
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
      envVars:
        - key: TOKEN
          sync: false
services:
  - type: web
    name: shared
    buildSource: shared
    envVars:
      - key: TOKEN
        sync: false
`
	const forSource, forService = "sk-build", "sk-run"
	wantTokens := func(t *testing.T, svc *Service, source, service string) {
		t.Helper()
		got := map[bool]string{} // keyed by whether it is the build source
		for _, seed := range svc.EnvSeeder.(*fakeSeeder).seeds {
			got[strings.HasPrefix(seed.service, "bds-")] = seed.literals["TOKEN"]
		}
		if got[true] != source || got[false] != service {
			t.Errorf("TOKEN of the build source = %q and of the service = %q, want %q and %q", got[true], got[false], source, service)
		}
	}

	entry := func(serviceType, serviceName, value string) map[string]any {
		return map[string]any{"serviceType": serviceType, "serviceName": serviceName, "key": "TOKEN", "value": value}
	}
	for name, tc := range map[string]struct {
		values          []any
		source, service string // the TOKEN each is created with, "" for none
		refusal         string // which repeats no value
	}{
		"create with both":                  {[]any{entry("buildSource", "shared", forSource), entry("web", "shared", forService)}, forSource, forService, ""},
		"create with the service's alone":   {[]any{entry("web", "shared", forService)}, "", forService, ""},
		"create with the source's alone":    {[]any{entry("buildSource", "shared", forSource)}, forSource, "", ""},
		"create with no type answers both":  {[]any{entry("", "shared", forService)}, forService, forService, ""},
		"create with one resource twice":    {[]any{entry("web", "shared", forService), entry("web", "shared", forSource)}, "", "", "duplicate key"},
		"create with a type of no resource": {[]any{entry("build_source", "shared", forSource)}, "", "", "serviceType must be one of web, pserv, worker, cron, buildSource"},
		"create with a type and no name":    {[]any{entry("buildSource", "", forSource)}, "", "", "with serviceType needs serviceName"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, manifest)
			out := graphql.Do(graphql.Params{
				Schema: blueprintSchema(t, svc), Context: ctx, VariableValues: map[string]any{"values": tc.values},
				RequestString: `mutation($values: [BlueprintEnvVarValueInput]) {
					createBlueprint(repo: "https://github.com/acme/mono", branch: "main", ownerId: "tea-a", name: "stack", envVarValues: $values) { id } }`,
			})
			var refusal string
			if len(out.Errors) > 0 {
				refusal = out.Errors[0].Message
			}
			if (refusal == "") != (tc.refusal == "") || !strings.Contains(refusal, tc.refusal) || strings.Contains(refusal, forSource) || strings.Contains(refusal, forService) {
				t.Fatalf("refusal = %q, want %q", refusal, tc.refusal)
			}
			wantTokens(t, svc, tc.source, tc.service)
		})
	}

	t.Run("an approval's note names the one left unset", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, manifest)
		p, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/acme/mono"}})
		if err != nil {
			t.Fatal(err)
		}
		value := forService
		if _, err := svc.ApproveBlueprint(ctx, p.Blueprint.ID, "tea-a", "", []ManualEnvVar{
			{ServiceType: "buildSource", ServiceName: "shared", Key: "TOKEN", LeaveUnset: true},
			{ServiceType: "web", ServiceName: "shared", Key: "TOKEN", Value: &value},
		}); err != nil {
			t.Fatal(err)
		}
		wantTokens(t, svc, "", forService)
		const note = `Created without a value, so set it: TOKEN of build source "shared"`
		var notes []string
		for _, run := range st.syncs {
			notes = append(notes, run.Note)
		}
		if !slices.Equal(notes, []string{note}) {
			t.Errorf("the sync's note = %q, want %q", notes, note)
		}
	})
}

// w2/m261: create_new manages a suffixed copy of every resource beside the
// same-named ones another Blueprint already manages, and keeps managing that
// copy on later plans.
func TestBlueprintOnboardingCreateNewManagesASuffixedCopy(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	token := "s3cret"
	answer := func(service string) []ManualEnvVar {
		return []ManualEnvVar{{ServiceType: "web", ServiceName: service, Key: "API_TOKEN", Value: &token}}
	}
	adopted, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "first", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, adopted.Blueprint.ID, "tea-a", "", answer("api")); err != nil {
		t.Fatal(err)
	}
	original := &appv1alpha1.App{}
	if err := svc.Client.Get(ctx, appKey(t, svc, "api"), original); err != nil {
		t.Fatalf("adopt Blueprint's api: %v", err)
	}

	createNew := store.BlueprintExistingCreateNew
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "second", OwnerID: "tea-a",
		Source: RenderBlueprintSource{Repo: "https://github.com/a/copy"}, ExistingResources: &createNew})
	if err != nil {
		t.Fatal(err)
	}
	b := st.blueprints[ids.BlueprintStorageID(res.Blueprint.ID)]
	if b.ExistingResources != store.BlueprintExistingCreateNew || b.ResourceSuffix == "" {
		t.Fatalf("stored blueprint = %+v, want create_new with a suffix", b)
	}
	copyName := "api-" + b.ResourceSuffix
	want := ManualEnvVar{ServiceType: "web", ServiceName: copyName, Key: "API_TOKEN"}
	if res.PlanningOutcome != PlanningPlanned || len(res.Sync.RequiredManualEnvVars) != 1 || res.Sync.RequiredManualEnvVars[0] != want {
		t.Fatalf("plan = %+v, want the suffixed service's manual env var %+v", res, want)
	}
	if _, err := svc.ApproveBlueprint(ctx, b.ID, "tea-a", "", answer(copyName)); err != nil {
		t.Fatal(err)
	}
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 2 {
		t.Fatalf("Apps after the create_new approval = %d (err %v), want api and %s", len(apps.Items), err, copyName)
	}
	if err := svc.Client.Get(ctx, appKey(t, svc, copyName), &appv1alpha1.App{}); err != nil {
		t.Fatalf("suffixed copy: %v", err)
	}
	untouched := &appv1alpha1.App{}
	if err := svc.Client.Get(ctx, appKey(t, svc, "api"), untouched); err != nil || untouched.ResourceVersion != original.ResourceVersion {
		t.Fatalf("the adopt Blueprint's api changed: resourceVersion %s → %s (err %v)", original.ResourceVersion, untouched.ResourceVersion, err)
	}
	// The suffix sticks: re-planning the same file changes nothing.
	again, err := svc.PlanBlueprint(ctx, b.ID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}

func TestBlueprintOnboardingFailedPlanCannotBeApproved(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: "services:\n  - type: web\n    name: api\n    runtime: nope\n"}
	failed, err := svc.PlanBlueprint(ctx, res.Blueprint.ID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if failed.PlanningOutcome != PlanningFailed || len(failed.Notices) == 0 || failed.Notices[0].Severity != "error" ||
		failed.Sync == nil || failed.Sync.State != store.BlueprintSyncStateError {
		t.Fatalf("plan = %+v, want failed with an error notice and an error sync", failed)
	}
	if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", nil); err == nil || coded(t, err) != "BLUEPRINT_SYNC_PLANNING_FAILED" {
		t.Fatalf("approve after a failed plan: err = %v", err)
	}
	if b := st.blueprints[ids.BlueprintStorageID(res.Blueprint.ID)]; b.Status != store.BlueprintStatusCreated {
		t.Errorf("a refused approval changed the status to %q", b.Status)
	}
}

func TestBlueprintOnboardingRefusals(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	st.blueprints["blp-existing0000000001"] = store.Blueprint{ID: "blp-existing0000000001", TenantID: "tea-a", Name: "Stack",
		Repo: "https://github.com/a/other", Branch: "main", Status: store.BlueprintStatusInSync}
	_, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err == nil || coded(t, err) != "BLUEPRINT_NAME_TAKEN" {
		t.Fatalf("a name an approved Blueprint uses (any case): err = %v", err)
	}
	// A plan needs the workspace's current resources; without them it is
	// unavailable, never a false "no changes".
	blind, _, blindCtx := newOnboardingService(t, "envVarGroups:\n  - name: shared\n    envVars:\n      - {key: A, value: b}\n"+onboardingManifest)
	blind.EnvGroups = nil
	if _, err := blind.CreatePlannedBlueprint(blindCtx, RenderCreateBlueprintRequest{Name: "blind", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/blind"}}); err == nil || coded(t, err) != "BLUEPRINT_PLAN_UNAVAILABLE" {
		t.Fatalf("plan without current state: err = %v", err)
	}
	bogus := "replace"
	_, err = svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "fresh", OwnerID: "tea-a",
		Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}, ExistingResources: &bogus})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("existingResources outside adopt|create_new: err = %v", err)
	}
	for _, req := range []RenderCreateBlueprintRequest{
		{OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}},
		{Name: "x", OwnerID: "tea-a"},
	} {
		if _, err := svc.CreatePlannedBlueprint(ctx, req); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v: err = %v, want bad request", req, err)
		}
	}
}

// The REST face speaks Render's shapes and status codes: create 201, plan 201
// with a sync and 200 without, approve 200.
func noManualPrompts(result map[string]any) bool {
	sync, _ := result["sync"].(map[string]any)
	prompts, ok := sync["requiredManualEnvVars"].([]any)
	return ok && len(prompts) == 0
}

func TestBlueprintOnboardingREST(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		if body != "" {
			req.ContentLength = int64(len(body))
		}
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, created := call(http.MethodPost, "/v1/blueprints", `{"name":"stack","ownerId":"tea-a","source":{"repo":"https://github.com/a/app","branch":"main"}}`)
	if code != http.StatusCreated || created["planningOutcome"] != PlanningPlanned {
		t.Fatalf("create = %d %v", code, created)
	}
	bp := created["blueprint"].(map[string]any)
	id := bp["id"].(string)
	if bp["status"] != "created" || bp["ownerId"] != "tea-a" {
		t.Fatalf("blueprint = %v", bp)
	}
	code, approved := call(http.MethodPost, "/v1/blueprints/"+id+"/approve", `{}`)
	if code != http.StatusOK || approved["state"] != store.BlueprintSyncStateSuccess {
		t.Fatalf("approve = %d %v", code, approved)
	}
	code, planned := call(http.MethodPost, "/v1/blueprints/"+id+"/syncs", "")
	if code != http.StatusOK || planned["planningOutcome"] != PlanningNoChanges || planned["sync"] != nil {
		t.Fatalf("plan = %d %v, want 200 no_changes with a null sync", code, planned)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: onboardingManifest + manualWorker}
	code, planned = call(http.MethodPost, "/v1/blueprints/"+id+"/syncs", "")
	if code != http.StatusCreated || planned["planningOutcome"] != PlanningPlanned || !noManualPrompts(planned) {
		t.Fatalf("adding a worker: %d %v", code, planned)
	}
	code, approved = call(http.MethodPost, "/v1/blueprints/"+id+"/approve", `{}`)
	if code != http.StatusOK || approved["state"] != store.BlueprintSyncStateSuccess {
		t.Fatalf("approving the worker: %d %v", code, approved)
	}
	// bex's earlier create body still creates and applies at once.
	svc.GitFetcher = fakeBlueprintFetcher{contents: "services:\n  - type: web\n    name: legacy\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1.27\n"}
	code, legacy := call(http.MethodPost, "/v1/blueprints", `{"repo":"https://github.com/a/legacy","branch":"main","ownerId":"tea-a"}`)
	if code != http.StatusCreated || legacy["status"] == "created" {
		t.Fatalf("legacy create = %d %v", code, legacy)
	}
}

// appKey finds the App the Blueprint named service in svc's fake cluster.
func appKey(t *testing.T, svc *Service, service string) client.ObjectKey {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := svc.Client.List(context.Background(), &apps); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range apps.Items {
		if a.Name == service || a.Name == core.CRName("tea-a", service) {
			return client.ObjectKeyFromObject(&a)
		}
		names = append(names, a.Namespace+"/"+a.Name)
	}
	t.Fatalf("no App for service %q among %v", service, names)
	return client.ObjectKey{}
}

// w2/m256 t012: a created Blueprint applies only by approving its plan, so the
// manual sync refuses it by name on every surface and creates nothing.
func TestBlueprintManualSyncRefusesACreatedBlueprint(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, st, ctx := newOnboardingService(t, onboardingManifest)
			res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
			if err != nil {
				t.Fatal(err)
			}
			id := res.Blueprint.ID
			var refusal string
			switch surface {
			case "REST":
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+id+"/sync", strings.NewReader(`{"ownerId":"tea-a"}`)).WithContext(ctx))
				if rec.Code != http.StatusConflict {
					t.Fatalf("sync = %d %s, want 409", rec.Code, rec.Body.String())
				}
				refusal = rec.Body.String()
			case "GraphQL":
				out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
					RequestString: fmt.Sprintf(`mutation { syncBlueprint(id:%q,ownerId:"tea-a") { blueprint { id } } }`, id)})
				if len(out.Errors) == 0 {
					t.Fatal("syncBlueprint succeeded on a created Blueprint")
				}
				refusal = fmt.Sprint(out.Errors[0].Extensions["code"], out.Errors[0].Message)
			case "MCP":
				server := mcp.NewServer(&mcp.Implementation{Name: "t012", Version: "0"}, nil)
				svc.RegisterMCP(server)
				a, b := mcp.NewInMemoryTransports()
				if _, err := server.Connect(ctx, a, nil); err != nil {
					t.Fatal(err)
				}
				session, err := mcp.NewClient(&mcp.Implementation{Name: "t012", Version: "0"}, nil).Connect(ctx, b, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = session.Close() }()
				out, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "sync_blueprint", Arguments: map[string]any{"id": id}})
				if err != nil {
					t.Fatal(err)
				}
				if !out.IsError {
					t.Fatal("sync_blueprint succeeded on a created Blueprint")
				}
				for _, c := range out.Content {
					if text, ok := c.(*mcp.TextContent); ok {
						refusal += text.Text
					}
				}
			}
			if !strings.Contains(refusal, BlueprintAwaitingApprovalCode) {
				t.Errorf("refusal = %s, want %s", refusal, BlueprintAwaitingApprovalCode)
			}
			var apps appv1alpha1.AppList
			if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 0 {
				t.Fatalf("the refused sync created %d Apps (err %v)", len(apps.Items), err)
			}
			if b := st.blueprints[ids.BlueprintStorageID(id)]; b.Status != store.BlueprintStatusCreated {
				t.Errorf("status after the refusal = %q, want created", b.Status)
			}
		})
	}
}

// w2/m256 t012: a waiting plan stays readable — actions and required manual
// env vars — without planning again, and is gone once approved.
func TestBlueprintPlannedSyncIsReadableUntilApproved(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, onboardingManifest)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Blueprint.ID
	// The plan mutation's own sync reads through the same type: its fields
	// must not come back null.
	replanned := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString: fmt.Sprintf(`mutation { planBlueprintSync(id:%q, ownerId:"tea-a") { sync { id state } } }`, id)})
	if len(replanned.Errors) != 0 {
		t.Fatal(replanned.Errors)
	}
	sync, _ := replanned.Data.(map[string]any)["planBlueprintSync"].(map[string]any)["sync"].(map[string]any)
	if sync["id"] == nil || sync["state"] != store.BlueprintSyncStateCreated {
		t.Fatalf("planBlueprintSync sync = %v, want its id and created state", sync)
	}
	res.Sync.ID = sync["id"].(string)
	query := fmt.Sprintf(`{ blueprintPlannedSync(id:%q, ownerId:"tea-a") { id state rawPlan requiredManualEnvVars { serviceName key } } }`, id)
	out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: query})
	if len(out.Errors) != 0 {
		t.Fatal(out.Errors)
	}
	planned, _ := out.Data.(map[string]any)["blueprintPlannedSync"].(map[string]any)
	if planned["id"] != res.Sync.ID || planned["state"] != store.BlueprintSyncStateCreated {
		t.Fatalf("planned sync = %v, want %s waiting", planned, res.Sync.ID)
	}
	if raw, _ := planned["rawPlan"].(string); !strings.Contains(raw, `"operation":"create"`) || !strings.Contains(raw, `"name":"api"`) {
		t.Errorf("rawPlan = %v, want the create of api", planned["rawPlan"])
	}
	if vars, _ := planned["requiredManualEnvVars"].([]any); len(vars) != 1 || vars[0].(map[string]any)["key"] != "API_TOKEN" {
		t.Errorf("requiredManualEnvVars = %v, want API_TOKEN", planned["requiredManualEnvVars"])
	}

	token := "s3cret"
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", "", []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN", Value: &token}}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.PlannedSync(ctx, id, "tea-a"); err != nil || got != nil {
		t.Fatalf("planned sync after approval = %+v err=%v, want none", got, err)
	}
	out = graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: query})
	if len(out.Errors) != 0 || out.Data.(map[string]any)["blueprintPlannedSync"] != nil {
		t.Fatalf("GraphQL after approval = %v %v, want null", out.Data, out.Errors)
	}
}

// w8/m153 (was w2/m256 t013 and w4/120): a Blueprint created after another on
// the same source was deleted is a new Blueprint with its own id. The deleted
// row is not revived, so the new one has no inherited history to mark off.
func TestPlannedCreateAfterADeleteIsANewBlueprint(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	req := RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}}
	first, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Sync == nil {
		t.Fatal("a first create planned no sync")
	}
	firstID := ids.BlueprintStorageID(first.Blueprint.ID)
	if err := st.DisconnectBlueprint(ctx, firstID, "tea-a"); err != nil {
		t.Fatal(err)
	}
	again, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if again.Blueprint.ID == first.Blueprint.ID || again.Sync == nil {
		t.Fatalf("create after a delete = %+v, want a new Blueprint (not %s) with a planned sync", again, first.Blueprint.ID)
	}
	if note := st.syncs[ids.BlueprintSyncStorageID(again.Sync.ID)].Note; note != "" {
		t.Errorf("the new Blueprint's planned sync note = %q, want none", note)
	}
	if got := st.blueprints[firstID].Status; got != "disconnected" {
		t.Errorf("the deleted Blueprint's row status = %q, want it left disconnected", got)
	}
}

// Render ignores a sync:false variable inside an env group instead of refusing
// the Blueprint (w8/293): the plan succeeds, the key is not prompted for, and
// one warning notice locates the entry.
func TestBlueprintPlanWarnsAboutAnIgnoredGroupSecret(t *testing.T) {
	manifest := `
envVarGroups:
  - name: shared
    envVars:
      - {key: API_KEY, sync: false}
      - {key: MODE, value: prod}
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    envVars:
      - fromGroup: shared
`
	svc, _, ctx := newOnboardingService(t, manifest)
	svc.EnvGroups = newFakeEnvGroups()
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.PlanningOutcome != PlanningPlanned || len(res.Notices) != 1 {
		t.Fatalf("plan = %+v, want planned with one notice", res)
	}
	n := res.Notices[0]
	if n.Severity != "warning" || n.Line == nil || *n.Line != 5 || n.Path == nil || !strings.HasSuffix(*n.Path, "envVarGroups[0].envVars[0]") ||
		!strings.Contains(n.Message, `envVars["API_KEY"]: sync: false is ignored in an environment group`) {
		t.Errorf("notice = %+v, want a warning at envVarGroups[0].envVars[0], line 5", n)
	}
	if res.Sync == nil || len(res.Sync.RequiredManualEnvVars) != 0 {
		t.Errorf("an ignored group key is not prompted for: %+v", res.Sync)
	}
}

// A group's sync:false entries are skipped, with or without a value, and
// reported by index and key; its other entries parse as before (w8/293).
func TestParseEnvGroupIgnoresSyncFalse(t *testing.T) {
	no := false
	pg, err := parseEnvGroup(bexEnvGroup{Name: "shared", EnvVars: []bexEnvVar{
		{Key: "A", Sync: &no}, {Key: "B", Sync: &no, Value: "v"}, {Key: "C", Value: "c"},
		{Key: "D", Sync: &no, GenerateValue: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.literals) != 1 || pg.literals["C"] != "c" || len(pg.generates) != 1 || pg.generates[0] != "D" {
		t.Errorf("literals = %v, generates = %v; want C, and D generated as a service's generateValue wins over sync:false", pg.literals, pg.generates)
	}
	if len(pg.ignored) != 2 {
		t.Fatalf("ignored = %v, want A and B", pg.ignored)
	}
	for i, key := range []string{"A", "B"} {
		var entry *envEntryError
		if !errors.As(pg.ignored[i], &entry) || entry.index != i || !strings.Contains(pg.ignored[i].Error(), `envVars["`+key+`"]: sync: false is ignored`) {
			t.Errorf("ignored[%d] = %v, want entry %d naming %s", i, pg.ignored[i], i, key)
		}
	}
}

func TestBlueprintCopySeedsDeclaredServicePromptsAcrossCreateSurfaces(t *testing.T) {
	const longName = "batch-service-with-a-deliberately-long-name"
	const manifest = `services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars:
      - {key: TOKEN, sync: false}
  - name: ` + longName + `
    type: worker
    runtime: image
    image: {url: busybox:latest}
    envVars:
      - {key: TOKEN, sync: false}
`
	for _, surface := range []string{"dashboard GraphQL", "REST"} {
		t.Run(surface, func(t *testing.T) {
			svc, st, ctx := newOnboardingService(t, manifest)
			switch surface {
			case "dashboard GraphQL":
				out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: `mutation {
					createBlueprint(repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a", name:"copy",
						existingResources:"create_new", envVarValues:[
							{serviceName:"api", key:"TOKEN", value:"api-value"},
							{serviceName:"` + longName + `", key:"TOKEN", value:"worker-value"}
						]) { id }
				}`})
				if len(out.Errors) != 0 {
					t.Fatal(out.Errors)
				}
			case "REST":
				body, err := json.Marshal(map[string]any{
					"repo": "https://github.com/a/app", "branch": "main", "ownerId": "tea-a", "name": "copy",
					"existingResources": "create_new", "resourceSuffix": "abcd",
					"envVarValues": map[string]string{
						BlueprintEnvVarValueKey("api-abcd", "TOKEN"):      "api-value",
						BlueprintEnvVarValueKey("api", "TOKEN"):           "api-value",
						BlueprintServiceEnvVarValueKey(longName, "TOKEN"): "worker-value",
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				req := httptest.NewRequest(http.MethodPost, "/v1/blueprints", strings.NewReader(string(body))).WithContext(ctx)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusCreated {
					t.Fatalf("POST /v1/blueprints = %d %s", rec.Code, rec.Body.String())
				}
			}
			if len(st.blueprints) != 1 {
				t.Fatalf("created %d Blueprints, want 1", len(st.blueprints))
			}
			var suffix string
			for _, bp := range st.blueprints {
				suffix = bp.ResourceSuffix
			}
			if suffix == "" {
				t.Fatal("copy has no suffix")
			}
			seeds := svc.EnvSeeder.(*fakeSeeder).seeds
			for declared, want := range map[string]string{"api": "api-value", longName: "worker-value"} {
				app := getTenantApp(t, svc.Client, "tea-a", blueprintResourceSlug(declared+"-"+suffix))
				var got string
				for _, seed := range seeds {
					if seed.service == core.AppPublicID(app) {
						got = seed.literals["TOKEN"]
					}
				}
				if got != want {
					t.Errorf("copy of %q did not receive its own prompt value", declared)
				}
			}
		})
	}
}

func TestBlueprintCopyRefusesConflictingServicePromptAliasesBeforeWrites(t *testing.T) {
	const manifest = `services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars: [{key: TOKEN, sync: false}]
  - name: api-abcd
    type: worker
    runtime: image
    image: {url: busybox:latest}
    envVars: [{key: OTHER_TOKEN, sync: false}]
`
	for _, tc := range []struct {
		name, manifest, message string
		values                  map[string]string
	}{
		{"conflicting aliases", manifest, "conflicting envVarValues", map[string]string{
			BlueprintEnvVarValueKey("api", "TOKEN"):             "declared-test-value",
			BlueprintServiceEnvVarValueKey("api-abcd", "TOKEN"): "managed-test-value",
		}},
		{"ambiguous alias", strings.ReplaceAll(manifest, "OTHER_TOKEN", "TOKEN"), "matches multiple Blueprint prompts", map[string]string{
			BlueprintEnvVarValueKey("api-abcd", "TOKEN"): "ambiguous-test-value",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, st, ctx := newOnboardingService(t, tc.manifest)
			_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
				Repo: "https://github.com/a/app", Branch: "main", Name: "copy",
				ExistingResources: "create_new", ResourceSuffix: "abcd", EnvVarValues: tc.values,
			})
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("CreateBlueprint = %v, want %q", err, tc.message)
			}
			for _, value := range tc.values {
				if strings.Contains(err.Error(), value) {
					t.Fatal("error exposed a prompt value")
				}
			}
			var resources appv1alpha1.AppList
			if err := svc.Client.List(ctx, &resources); err != nil {
				t.Fatal(err)
			}
			if len(st.blueprints) != 0 || len(resources.Items) != 0 || len(svc.EnvSeeder.(*fakeSeeder).seeds) != 0 {
				t.Fatal("rejected create wrote Blueprint, resource, or secret data")
			}
		})
	}
	t.Run("planned approval uses managed names", func(t *testing.T) {
		parsed, _, err := compileStack(DeployRequest{
			Manifest: strings.ReplaceAll(manifest, "OTHER_TOKEN", "TOKEN"), resourceSuffix: "abcd",
			EnvVarValues: map[string]string{
				BlueprintServiceEnvVarValueKey("api-abcd", "TOKEN"):      "first",
				BlueprintServiceEnvVarValueKey("api-abcd-abcd", "TOKEN"): "second",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, service := range parsed.services {
			want := map[string]string{"api-abcd": "first", "api-abcd-abcd": "second"}[service.req.Name]
			if want == "" || service.seedLiterals["TOKEN"] != want {
				t.Errorf("planned prompt answer assigned to the wrong service %q", service.req.Name)
			}
		}
	})
}

func TestBlueprintCopyRetrySeedsPromptsWithOriginalSuffix(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	failing := &atomic.Bool{}
	svc.Client = failingAppWrites{Client: svc.Client, failing: failing}
	req := CreateBlueprintRequest{
		Repo: "https://github.com/a/app", Branch: "main", Name: "copy", ExistingResources: "create_new",
		EnvVarValues: map[string]string{BlueprintEnvVarValueKey("api", "API_TOKEN"): "retry-value"},
	}
	failing.Store(true)
	if _, err := svc.CreateBlueprint(ctx, "tea-a", req); err == nil || len(st.blueprints) != 1 {
		t.Fatalf("first create = %v with %d persisted Blueprints, want apply failure and one retryable row", err, len(st.blueprints))
	}
	var failed store.Blueprint
	for _, bp := range st.blueprints {
		failed = bp
	}
	failing.Store(false)
	retried, err := svc.CreateBlueprint(ctx, "tea-a", req)
	if err != nil {
		t.Fatal(err)
	}
	if ids.BlueprintStorageID(retried.ID) != failed.ID || retried.ResourceSuffix != failed.ResourceSuffix || retried.ResourceSuffix == "" || len(st.blueprints) != 1 {
		t.Fatalf("retry did not reuse the original Blueprint and suffix")
	}
	app := getTenantApp(t, svc.Client, "tea-a", "api-"+retried.ResourceSuffix)
	for _, seed := range svc.EnvSeeder.(*fakeSeeder).seeds {
		if seed.service == core.AppPublicID(app) && seed.literals["API_TOKEN"] == "retry-value" {
			return
		}
	}
	t.Fatal("the retried copy did not receive its declared prompt value")
}

// The action is a create in all three cases. Only the first belongs to setup.
func TestBlueprintManualEnvOnlyAtSetup(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	seeds := svc.EnvSeeder.(*fakeSeeder)
	svc.EnvNames = seeds
	const repo = "https://github.com/a/app"
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: repo}})
	if err != nil {
		t.Fatal(err)
	}
	id := created.Blueprint.ID
	again, err := svc.PlanBlueprint(ctx, id, "tea-a")
	if err != nil || again.Sync == nil || len(again.Sync.RequiredManualEnvVars) != 1 || again.Sync.RequiredManualEnvVars[0] != (ManualEnvVar{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN"}) {
		t.Fatalf("re-plan before approval: %+v, %v", again.Sync, err)
	}
	answer := again.Sync.RequiredManualEnvVars[0]
	answer.Value = new("initial")
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", again.Sync.ID, []ManualEnvVar{answer}); err != nil {
		t.Fatal(err)
	}
	if len(seeds.seeds) != 1 || seeds.seeds[0].literals["API_TOKEN"] != "initial" {
		t.Fatalf("initial seeds: %+v", seeds.seeds)
	}

	const update = onboardingManifest + `  - type: web
    name: second
    runtime: image
    image: {url: nginx:1}
    envVars:
      - {key: MANUAL, sync: false}
      - {key: LITERAL, value: ignored, sync: false}
buildSources:
  - name: shared
    git:
      repo: https://github.com/a/app
      runtime: docker
      envVars:
        - {key: BUILD_TOKEN, sync: false}
        - {key: BUILD_LITERAL, value: ignored, sync: false}
`
	svc.GitFetcher = fakeBlueprintFetcher{contents: update}
	preview, err := svc.PreviewBlueprint(ctx, "tea-a", repo, "main", "", id)
	if err != nil || preview.Validation == nil || preview.Validation.Plan == nil {
		t.Fatalf("preview: %+v, %v", preview.Validation, err)
	}
	if p := preview.Validation.Plan; len(p.RequiredManualEnvVars) != 0 || len(p.SyncFalseVars) != 0 {
		t.Errorf("update preview asks for %v / %v", p.RequiredManualEnvVars, p.SyncFalseVars)
	}
	plan, err := svc.PlanBlueprint(ctx, id, "tea-a")
	if err != nil || plan.Sync == nil || plan.PlanningOutcome != PlanningPlanned {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	if len(plan.Sync.RequiredManualEnvVars) != 0 {
		t.Errorf("update prompts: %v", plan.Sync.RequiredManualEnvVars)
	}
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", plan.Sync.ID, nil); err != nil {
		t.Fatal(err)
	}
	appKey(t, svc, "second")
	if len(seeds.seeds) != 1 {
		t.Fatalf("update seeded manual values: %+v", seeds.seeds)
	}

	if err := svc.Delete(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	next, err := svc.PlanBlueprint(ctx, id, "tea-a")
	if err != nil || next.Sync == nil || len(next.Sync.RequiredManualEnvVars) != 0 || planAction(t, next.Sync.Actions, "second").Operation != BlueprintPlanCreate {
		t.Fatalf("recreate: %+v, %v", next.Sync, err)
	}
	// An update planned by the previous version can still be waiting.
	key := ids.BlueprintSyncStorageID(next.Sync.ID)
	old := st.planned[key]
	old.RequiredManualEnvVars = json.RawMessage(`[{"serviceType":"web","serviceName":"second","key":"MANUAL"}]`)
	st.planned[key] = old
	waiting, err := svc.PlannedSync(ctx, id, "tea-a")
	if err != nil || waiting == nil || len(waiting.RequiredManualEnvVars) != 0 {
		t.Fatalf("stored plan: %+v, %v", waiting, err)
	}
	detail, err := svc.GetBlueprintSync(ctx, id, "tea-a", next.Sync.ID)
	if err != nil || len(detail.RequiredManualEnvVars) != 0 {
		t.Fatalf("sync page: %v, %v", detail.RequiredManualEnvVars, err)
	}
	stale := ManualEnvVar{ServiceType: "web", ServiceName: "second", Key: "MANUAL", Value: new("stale")}
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", next.Sync.ID, []ManualEnvVar{stale}); err == nil || coded(t, err) != "BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN" {
		t.Fatalf("stale answer: %v", err)
	}
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", next.Sync.ID, nil); err != nil {
		t.Fatal(err)
	}
	appKey(t, svc, "second")
	if len(seeds.seeds) != 1 {
		t.Fatalf("recreate seeded manual values: %+v", seeds.seeds)
	}
}

func TestBlueprintManualEnvIgnoredOnSync(t *testing.T) {
	svc, _, ctx, id := approvedBlueprint(t, recreateManifest)
	seeds := svc.EnvSeeder.(*fakeSeeder)
	svc.EnvNames = seeds
	const ignored = onboardingManifest + "      - {key: LITERAL, value: ignored, sync: false}\n"
	svc.GitFetcher = fakeBlueprintFetcher{contents: ignored}
	if p, err := svc.PlanBlueprint(ctx, id, "tea-a"); err != nil || p.PlanningOutcome != PlanningNoChanges {
		t.Errorf("manual-only plan: %s, %v", plannedActions(p), err)
	}
	if _, err := svc.SyncBlueprint(ctx, id, "tea-a", ignored, "", nil); err != nil {
		t.Fatal(err)
	}
	if len(seeds.seeds) != 0 {
		t.Errorf("manual-only sync seeded %+v", seeds.seeds)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: ignored + "      - {key: SESSION, generateValue: true}\n"}
	p, err := svc.PlanBlueprint(ctx, id, "tea-a")
	if err != nil || p.Sync == nil || planAction(t, p.Sync.Actions, "api").Message != "creates environment variable SESSION" {
		t.Fatalf("mixed plan: %+v, %v", p.Sync, err)
	}
	if _, err := svc.ApproveBlueprint(ctx, id, "tea-a", p.Sync.ID, nil); err != nil {
		t.Fatal(err)
	}
	if len(seeds.seeds) != 1 || len(seeds.seeds[0].literals) > 0 || strings.Join(seeds.seeds[0].generates, ",") != "SESSION" {
		t.Fatalf("mixed seeds: %+v", seeds.seeds)
	}
	if p, err := svc.PlanBlueprint(ctx, id, "tea-a"); err != nil || p.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("repeat plan: %s, %v", plannedActions(p), err)
	}
}

const manualWorker = `  - type: worker
    name: jobs
    runtime: image
    image: {url: docker.io/library/nginx:1.27}
    envVars:
      - {key: JOBS_TOKEN, sync: false}
`
