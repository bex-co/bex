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
	"errors"
	"fmt"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w34-routine/245: a sync's page answers only for the plan approve would
// apply. Render's approve takes the newest `created` sync and deletes one not
// approved within 24 hours, so a plan a re-plan replaced, or one 24 hours old
// that the sweep has not deleted yet, reads on GraphQL blueprintSync exactly
// as a sync that never existed does: the page shows its not-found state, stops
// polling and offers no Approve. The newest plan opens with the values
// approving it needs, and an applied or failed sync opens as before.
func TestBlueprintSyncOpensOnlyThePlanApproveWouldApply(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, onboardingManifest)
	elapse := expiryClock(svc)
	schema := blueprintSchema(t, svc)
	// read is blueprintSync's state and required keys, or its error.
	read := func(bpID, syncID string) string {
		t.Helper()
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(
			`{ blueprintSync(id:%q, ownerId:"tea-a", syncId:%q) { id state requiredManualEnvVars { key } } }`, bpID, syncID)})
		if len(out.Errors) > 0 {
			return fmt.Sprintf("%v: %s", out.Errors[0].Extensions["code"], out.Errors[0].Message)
		}
		got, _ := out.Data.(map[string]any)["blueprintSync"].(map[string]any)
		if got["id"] != syncID {
			t.Fatalf("blueprintSync(%s) read sync %v", syncID, got["id"])
		}
		return fmt.Sprintf("%v %v", got["state"], got["requiredManualEnvVars"])
	}

	first, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "s", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || first.PlanningOutcome != PlanningPlanned {
		t.Fatalf("create = %+v err=%v, want planned", first, err)
	}
	bpID := first.Blueprint.ID
	const waiting = "created [map[key:API_TOKEN]]"
	if got := read(bpID, first.Sync.ID); got != waiting {
		t.Fatalf("the first plan reads %q, want %q", got, waiting)
	}
	gone := read(bpID, ids.BlueprintSyncPublicID(ids.New(ids.BlueprintSync)))
	if gone != "NOT_FOUND: blueprint_sync not found" {
		t.Fatalf("a sync that never existed reads %q", gone)
	}

	// A re-plan replaces the first plan: only the newest opens with Approve.
	second, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || second.PlanningOutcome != PlanningPlanned || second.Sync.ID == first.Sync.ID {
		t.Fatalf("re-plan = %+v err=%v, want a new plan", second, err)
	}
	if got := read(bpID, first.Sync.ID); got != gone {
		t.Fatalf("the replaced plan reads %q, want %q", got, gone)
	}
	if _, err := svc.GetBlueprintSync(ctx, bpID, "tea-a", first.Sync.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetBlueprintSync(replaced plan) err = %v, want not found", err)
	}
	if got := read(bpID, second.Sync.ID); got != waiting {
		t.Fatalf("the newest plan reads %q, want %q", got, waiting)
	}

	// Applied, the newest plan opens as a success; the replaced one stays gone.
	token := "s3cret"
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", second.Sync.ID, []ManualEnvVar{{ServiceType: "web", ServiceName: "api", Key: "API_TOKEN", Value: &token}}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	const applied = "success []"
	if got := read(bpID, second.Sync.ID); got != applied {
		t.Fatalf("the applied plan reads %q, want %q", got, applied)
	}
	if got := read(bpID, first.Sync.ID); got != gone {
		t.Fatalf("the replaced plan reads %q after the approval, want %q", got, gone)
	}

	// A failed plan, then a plan after it: both open, the failed one as
	// before.
	svc.GitFetcher = fakeBlueprintFetcher{contents: "services:\n  - type: web\n    name: api\n    runtime: rocket\n"}
	failed, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || failed.PlanningOutcome != PlanningFailed || failed.Sync == nil {
		t.Fatalf("plan a broken file = %+v err=%v, want a failed plan", failed, err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: onboardingManifest + `  - type: worker
    name: jobs
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`}
	third, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || third.PlanningOutcome != PlanningPlanned {
		t.Fatalf("plan a worker = %+v err=%v, want planned", third, err)
	}
	const failedRead = "error []"
	for syncID, want := range map[string]string{failed.Sync.ID: failedRead, third.Sync.ID: "created []", second.Sync.ID: applied} {
		if got := read(bpID, syncID); got != want {
			t.Errorf("sync %s reads %q, want %q", syncID, got, want)
		}
	}

	// 24 hours on, the waiting plan is deleted on Render whether or not the
	// sweep has run here; the settled syncs still open.
	elapse(store.BlueprintPlanApprovalWindow)
	for syncID, want := range map[string]string{third.Sync.ID: gone, failed.Sync.ID: failedRead, second.Sync.ID: applied} {
		if got := read(bpID, syncID); got != want {
			t.Errorf("after 24 hours sync %s reads %q, want %q", syncID, got, want)
		}
	}
}
