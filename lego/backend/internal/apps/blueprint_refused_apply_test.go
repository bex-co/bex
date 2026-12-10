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
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w36/m951: what Blueprint validation refuses, every apply refuses before its
// first write. Each refusal below comes from a workspace that changed after
// the file was written (a quota, a group's environment, a service's plan, a
// repository's Checks permission): validate reports it located, and a direct
// deploy, a one-step create, a sync and the approval of a plan made before the
// change each refuse it leaving the workspace's projects, environments, env
// groups, services, build sources, Postgres and Key Value as they were. Each
// was refused only by its own write, after the file's earlier resources were
// written (w34-routine/300, 299, 419, 282).

// refusedApplyFixture is the workspace each case starts from: a project and
// environment a group can move into, and a paid web service a file can
// re-declare. The env group cfg exists at workspace scope.
const refusedApplyFixture = `projects:
  - name: ops
    environments:
      - name: prod
services:
  - name: legacy
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
`

// refusedApplyResources is written before any service of a refused file: a
// project and environment, a group in it, a workspace group, a build source,
// a Postgres and a Key Value.
const refusedApplyResources = `projects:
  - name: shop
    environments:
      - name: production
        envVarGroups:
          - name: prod-cfg
            envVars:
              - {key: MODE, value: live}
envVarGroups:
  - name: shared
    envVars:
      - {key: A, value: b}
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
databases:
  - name: orders
    plan: free
services:
  - type: keyvalue
    name: cache
    plan: free
    ipAllowList: []
`

type refusedApplyWorkspace struct {
	svc    *Service
	ctx    context.Context
	groups *fakeEnvGroups
	st     *blueprintGroupingTestStore
}

func newRefusedApplyWorkspace(t *testing.T) refusedApplyWorkspace {
	t.Helper()
	svc, _, _, ctx, st := groupingStackService(t)
	groups := newFakeEnvGroups("cfg")
	svc.EnvGroups = groups
	svc.EnvGroupPlacements = func(context.Context) (map[string]string, error) { return groups.environments, nil }
	svc.EnvGroupWritesOwed = groups.writesOwed
	svc.EnvSeeder = &fakeSeeder{}
	svc.Blueprints = newFakeBlueprintStore()
	svc.Checks = &fakeChecks{permitted: true}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: refusedApplyFixture}); err != nil {
		t.Fatalf("deploy the fixture: %v", err)
	}
	return refusedApplyWorkspace{svc: svc, ctx: ctx, groups: groups, st: st}
}

// state is everything a refused apply must leave as it found.
func (w refusedApplyWorkspace) state(t *testing.T) string {
	t.Helper()
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	if err := w.svc.Client.List(context.Background(), &apps); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Client.List(context.Background(), &databases); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Client.List(context.Background(), &keyValues); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range apps.Items {
		names = append(names, fmt.Sprintf("app %s %s@%s", a.Name, a.Spec.Tier, a.Labels[core.LabelEnvironment]))
	}
	for _, d := range databases.Items {
		names = append(names, "postgres "+d.Spec.Name)
	}
	for _, kv := range keyValues.Items {
		names = append(names, "keyvalue "+kv.Spec.Name)
	}
	for _, p := range w.st.projects {
		names = append(names, "project "+p.Name)
	}
	for _, e := range w.st.environments {
		names = append(names, "environment "+e.Name)
	}
	groupNames, err := w.groups.GroupNames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groupNames {
		names = append(names, "env group "+g+"@"+w.groups.environments[g])
	}
	slices.Sort(names)
	return strings.Join(names, "\n") + fmt.Sprintf("\nlinks %v", w.groups.links)
}

type refusedApplyCase struct {
	name     string
	manifest string
	// change turns the workspace the file was written for into one that
	// refuses it.
	change func(t *testing.T, w refusedApplyWorkspace)
	// refusal is in validate's located error and the apply's.
	refusal, path string
}

func refusedApplyCases() []refusedApplyCase {
	return []refusedApplyCase{
		{
			// The count cap refuses the stack's last create at admission.
			name: "a create past the service count cap",
			manifest: refusedApplyResources + `  - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
  - {name: worker, type: worker, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				quota := &corev1.ResourceQuota{ObjectMeta: metav1.ObjectMeta{Name: core.TenantQuotaName, Namespace: w.svc.TenantNamespace("tea-a")}}
				quota.Status.Hard = corev1.ResourceList{corev1.ResourceName(store.AppsQuotaCountKey): resource.MustParse("3")}
				quota.Status.Used = corev1.ResourceList{corev1.ResourceName(store.AppsQuotaCountKey): resource.MustParse("2")}
				if err := w.svc.Client.Create(context.Background(), quota); err != nil {
					t.Fatal(err)
				}
			},
			refusal: core.WorkspaceResourceLimitCode, path: "services[2]",
		},
		{
			name: "a fromGroup link to a group scoped to another environment",
			manifest: refusedApplyResources + `  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {fromGroup: cfg}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.groups.environments["cfg"] = storageEnvID(t, w.st, "ops", "prod")
			},
			refusal: "ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH", path: "services[1].envVars[0]",
		},
		{
			name: "a host reference to an existing Free web service the file declares without plan",
			manifest: refusedApplyResources + `  - {name: legacy, type: web, runtime: image, image: {url: nginx:1}}
  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - key: UPSTREAM
        fromService: {type: web, name: legacy, property: host}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				legacy := getTenantApp(t, w.svc.Client, "tea-a", "legacy")
				legacy.Spec.Tier = "free"
				if err := w.svc.Client.Update(context.Background(), legacy); err != nil {
					t.Fatal(err)
				}
			},
			refusal: core.FreePrivateTrafficMessage, path: "services[2].envVars[0]",
		},
		{
			name: "checksPass on a repository without the Checks permission",
			manifest: refusedApplyResources + `  - name: api
    type: web
    runtime: docker
    repo: https://github.com/acme/api
    branch: main
    plan: starter
    autoDeployTrigger: checksPass
`,
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				w.svc.Checks = &fakeChecks{permitted: false}
			},
			refusal: "Checks: read", path: "services[1].autoDeployTrigger",
		},
	}
}

// refusedBy reports whether err carries the refusal, as its code or in its
// words.
func refusedBy(refusal string, err error) bool {
	if err == nil {
		return false
	}
	var c *core.CodedError
	if errors.As(err, &c) && c.Code == refusal {
		return true
	}
	return strings.Contains(err.Error(), refusal)
}

func TestEveryBlueprintApplyRefusesWhatValidateRefusesBeforeItWrites(t *testing.T) {
	for _, tc := range refusedApplyCases() {
		t.Run(tc.name, func(t *testing.T) {
			// The file applies to the workspace it was written for.
			t.Run("validate", func(t *testing.T) {
				w := newRefusedApplyWorkspace(t)
				if v, err := w.svc.ValidateBlueprint(w.ctx, "tea-a", tc.manifest, ""); err != nil || !v.Valid {
					t.Fatalf("validate before the change = %+v, %v; want valid", v.Errors, err)
				}
				tc.change(t, w)
				v, err := w.svc.ValidateBlueprint(w.ctx, "tea-a", tc.manifest, "")
				if err != nil {
					t.Fatal(err)
				}
				if v.Valid || len(v.Errors) != 1 {
					t.Fatalf("validate = valid %v errors %+v, want one refusal", v.Valid, v.Errors)
				}
				got := v.Errors[0]
				if (got.Code != tc.refusal && !strings.Contains(got.Error, tc.refusal)) || got.Path == nil || *got.Path != tc.path || got.Line == nil {
					t.Fatalf("refusal = %q (%s) at %s, want %q at %s", got.Error, got.Code, derefPath(got.Path), tc.refusal, tc.path)
				}
				// REST POST /v1/blueprints/validate, GraphQL validateBlueprint
				// and MCP validate_bex_yml answer the same located refusal.
				direct, surfaces := validationSurfaces(t, w.svc)(t, tc.manifest)
				for surface, answer := range surfaces {
					if fmt.Sprint(answer) != fmt.Sprint(direct) {
						t.Errorf("%s = %+v, want %+v", surface, answer, direct)
					}
				}
			})
			for _, apply := range []struct {
				name string
				run  func(t *testing.T, w refusedApplyWorkspace) error
			}{
				{"deploy", func(t *testing.T, w refusedApplyWorkspace) error {
					tc.change(t, w)
					before := w.state(t)
					_, err := w.svc.DeployStack(w.ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest})
					assertUnwritten(t, w, before)
					return err
				}},
				{"create", func(t *testing.T, w refusedApplyWorkspace) error {
					tc.change(t, w)
					w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.manifest}
					before := w.state(t)
					_, err := w.svc.CreateBlueprint(w.ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/app", Branch: "main"})
					assertUnwritten(t, w, before)
					return err
				}},
				{"sync", func(t *testing.T, w refusedApplyWorkspace) error {
					w.svc.GitFetcher = fakeBlueprintFetcher{contents: refusedApplyFixture}
					bp, err := w.svc.CreateBlueprint(w.ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/app", Branch: "main"})
					if err != nil {
						t.Fatalf("create the Blueprint the sync syncs: %v", err)
					}
					tc.change(t, w)
					before := w.state(t)
					_, err = w.svc.SyncBlueprint(w.ctx, bp.ID, "tea-a", tc.manifest, "", nil)
					assertUnwritten(t, w, before)
					return err
				}},
				{"approve", func(t *testing.T, w refusedApplyWorkspace) error {
					w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.manifest}
					planned, err := w.svc.CreatePlannedBlueprint(w.ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/acme/app"}})
					if err != nil || planned.PlanningOutcome != PlanningPlanned {
						t.Fatalf("plan before the change = %+v, %v; want planned", planned, err)
					}
					tc.change(t, w)
					before := w.state(t)
					_, err = w.svc.ApproveBlueprint(w.ctx, planned.Blueprint.ID, "tea-a", "", nil)
					assertUnwritten(t, w, before)
					return err
				}},
			} {
				t.Run(apply.name, func(t *testing.T) {
					w := newRefusedApplyWorkspace(t)
					if err := apply.run(t, w); !refusedBy(tc.refusal, err) {
						t.Fatalf("%s = %v, want refused with %q", apply.name, err, tc.refusal)
					}
				})
			}
		})
	}
}

func assertUnwritten(t *testing.T, w refusedApplyWorkspace, before string) {
	t.Helper()
	if after := w.state(t); after != before {
		t.Errorf("the refused apply wrote:\n--- before\n%s\n--- after\n%s", before, after)
	}
}
