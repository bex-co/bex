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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/630: a file validate refuses is refused by the deploy tool in the
// same sentence, the resource named once and no class inside it, and a sync
// records that text. deploy said `plan service "legacy": bad request: service
// "legacy" bad request: scaling: …`.
func TestARefusedBlueprintReadsTheSameFromValidateDeployAndSyncHistory(t *testing.T) {
	const legacy = "services:\n  - name: legacy\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n    plan: starter\n"
	for name, tc := range map[string]struct {
		workspacePlan, manifest string
		change                  func(t *testing.T, w refusedApplyWorkspace)
		// lead is what the deploy tool puts before the sentence: the code, or
		// the class of a refusal without one.
		lead, sentence, path string
	}{
		"scaling below Pro": {
			workspacePlan: "hobby",
			manifest:      legacy + "    scaling: {minInstances: 1, maxInstances: 2, targetCPUPercent: 60}\n",
			lead:          core.PlanFeatureRequiredCode + ": ",
			sentence:      `service "legacy": scaling: autoscaling requires the Pro plan or higher; this workspace is on Hobby`,
			path:          "services[0].scaling",
		},
		"ipAllowList below Scale": {
			workspacePlan: "pro",
			manifest:      legacy + "    ipAllowList: [{source: 203.0.113.0/24, description: office}]\n",
			lead:          "bad request: ",
			sentence:      `service "legacy": ipAllowList: ` + core.InboundIPRulesMessage,
			path:          "services[0].ipAllowList",
		},
		"a smaller disk": {
			workspacePlan: "pro",
			manifest:      legacy + "    disk: {name: data, mountPath: /data, sizeGB: 5}\n",
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.editApp(t, "legacy", func(a *appv1alpha1.App) {
					a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}
				})
			},
			lead:     "bad request: ",
			sentence: `service "legacy": disk.sizeGB: cannot decrease disk size from 10 to 5`,
			path:     "services[0].disk.sizeGB",
		},
		// Its own words name no store, and deploy's answer carries no path.
		"a smaller Key Value": {
			workspacePlan: "pro",
			manifest:      "services:\n  - {type: keyvalue, name: sessions, plan: free, ipAllowList: []}\n",
			lead:          "KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED: ",
			sentence:      `key value "sessions": a Key Value instance cannot move to a smaller plan (Starter to Free); create a new instance on the smaller plan and move the data to it`,
			path:          "services[0].plan",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newRefusedApplyWorkspace(t)
			withWorkspacePlan(w.svc, tc.workspacePlan)
			if tc.change != nil {
				tc.change(t, w)
			}
			direct, surfaces := validationSurfaces(t, w.ctx, w.svc)(t, tc.manifest)
			surfaces["core"] = direct
			for surface, answer := range surfaces {
				if len(answer.Errors) != 1 || answer.Errors[0].Error != tc.sentence || answer.Errors[0].Path != tc.path {
					t.Errorf("%s validate = %+v, want only %q at %s", surface, answer, tc.sentence, tc.path)
				}
			}

			res, err := blueprintMCPSession(t, w.svc, w.ctx).CallTool(w.ctx, &mcp.CallToolParams{Name: "deploy", Arguments: map[string]any{"bexYaml": tc.manifest}})
			if err != nil {
				t.Fatal(err)
			}
			if got, want := mcpResultText(res), tc.lead+tc.sentence; !res.IsError || got != want {
				t.Errorf("deploy = %q, want %q", got, want)
			}

			w.svc.GitFetcher = fakeBlueprintFetcher{contents: refusedApplyFixture}
			bp, err := w.svc.CreateBlueprint(w.ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/app", Branch: "main"})
			if err != nil {
				t.Fatalf("create the Blueprint the sync syncs: %v", err)
			}
			_, syncErr := w.svc.SyncBlueprint(w.ctx, bp.ID, "tea-a", tc.manifest, "", nil)
			var recorded []string
			for _, run := range w.svc.Blueprints.(*fakeBlueprintStore).syncs {
				if view := toBlueprintSyncView(run); view.State == store.BlueprintSyncStateError && view.ErrorMessage != nil {
					recorded = append(recorded, *view.ErrorMessage)
				}
			}
			if want := refusalText(syncErr, tc.sentence); len(recorded) != 1 || recorded[0] != want {
				t.Errorf("sync history says %q, want %q", recorded, want)
			}
		})
	}
}

// The wording changes what a refusal says, never what it is.
func TestABlueprintRefusalIsWordedOnce(t *testing.T) {
	coded := core.NewBadRequestError("SOME_CODE", "bad request: too big", nil)
	conflict := core.NewConflictError("TAKEN", "it is taken", nil)
	for name, tc := range map[string]struct {
		kind     BlueprintResourceKind
		resource string
		err      error
		want     string
		is       error
	}{
		"every class below it goes":  {BlueprintResourceService, "web", fmt.Errorf("%w: disk: %w", core.ErrBadRequest, fmt.Errorf("%w: too big", core.ErrBadRequest)), `bad request: service "web": disk: too big`, core.ErrBadRequest},
		"a conflict stays one":       {BlueprintResourcePostgres, "db", fmt.Errorf("%w: it is busy", core.ErrConflict), `conflict: database "db": it is busy`, core.ErrConflict},
		"a code stands for a class":  {BlueprintResourceKeyValue, "kv", fmt.Errorf("%w: plan: %w", core.ErrBadRequest, coded), `key value "kv": plan: too big`, coded},
		"a coded conflict":           {BlueprintResourceEnvVarGroup, "cfg", conflict, `env group "cfg": it is taken`, core.ErrConflict},
		"a refusal that names it":    {BlueprintResourceBuildSource, "mono", fmt.Errorf("%w: build source %q moved", core.ErrBadRequest, "mono"), `bad request: build source "mono" moved`, core.ErrBadRequest},
		"an entry without a name":    {BlueprintResourceEnvVarGroup, "", fmt.Errorf("%w: an entry is missing its name", core.ErrBadRequest), `bad request: an entry is missing its name`, core.ErrBadRequest},
		"the manifest's field names": {BlueprintResourceService, "site", fmt.Errorf("%w: publishPath is required", core.ErrBadRequest), `bad request: service "site": staticPublishPath is required`, core.ErrBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			err := error(blueprintResourceErrors{{kind: tc.kind, name: tc.resource, err: tc.err}})
			if err.Error() != tc.want {
				t.Errorf("reads %q, want %q", err, tc.want)
			}
			if !errors.Is(err, tc.is) {
				t.Errorf("%v no longer is %v", err, tc.is)
			}
		})
	}
}
