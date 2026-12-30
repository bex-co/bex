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
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w36/m951: what Blueprint validation refuses, every apply refuses before its
// first write. Each refusal below comes from a workspace that changed after
// the file was written (a quota, a group's environment, a repository's Checks
// permission): validate reports it located, and a direct deploy, a one-step
// create, a sync and the approval of a plan made before the change each refuse
// it leaving the workspace's projects, environments, env groups, services,
// build sources, Postgres and Key Value as they were. Each was refused only by
// its own write, after the file's earlier resources were written
// (w34-routine/300, 299, 282).

// refusedApplyFixture is the workspace each case starts from: a project and
// environment a group can move into, holding a paid web service and a paid
// Key Value a file can re-declare. The env group cfg exists at workspace
// scope.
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
          - type: keyvalue
            name: sessions
            plan: starter
            ipAllowList: []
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
	// The member uses the bex CLI. Taking its client out of the platform's
	// (asConnectedApp) makes the same caller an app a person connected.
	asTheCLI(svc)
	ctx = core.WithIdentity(ctx, core.Identity{Subject: "id-a", Method: core.MethodOAuth2, Human: true, ClientID: cliClient,
		CanonicalScopes: strings.Join([]string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive}, " ")})
	groups := newFakeEnvGroups("cfg")
	svc.EnvGroups = groups
	svc.EnvGroupPlacements = func(context.Context) (map[string]string, error) { return groups.environments, nil }
	svc.EnvGroupWritesOwed = groups.writesOwed
	svc.EnvSeeder = &fakeSeeder{}
	svc.Blueprints = newFakeBlueprintStore()
	svc.Checks = &fakeChecks{permitted: true}
	svc.RegistryCreds = hostBoundCredentials{"rcr-hub": "docker.io"}
	svc.ExitGuards = refusedApplyExitGuards(svc, st)
	svc.EnvironmentProtection = groupingProtection{st}
	svc.BlueprintGroupsTx = rollbackGroupingTx{st}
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
	// exempt are the callers the refusal does not bind, who still apply the
	// file: an Admin, a push's own sync.
	exempt []string
	// writeCheckElsewhere names where the write's own check is tested when
	// the harness's fakes do not model it
	// (TestTheApplyStillRefusesWhatChangesAfterItsPlan).
	writeCheckElsewhere string
}

const (
	anAdmin      = "an Admin"
	theCLI       = "the bex CLI"
	aDeveloper   = "a Developer"
	aPushOwnSync = "a push's own sync"
)

// cliClient is the client id newRefusedApplyWorkspace's caller signs in with.
const cliClient = "bex-cli"

func asTheCLI(svc *Service)       { svc.PlatformClients = coretest.PlatformClients{cliClient: true} }
func asConnectedApp(svc *Service) { svc.PlatformClients = coretest.PlatformClients{} }

// connectedAppRefusal is in the credential class's refusal of a connected app
// (core.AuthorizeExportClass).
const connectedAppRefusal = "apps connected with OAuth cannot do this"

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
			// The fake client admits every create.
			writeCheckElsewhere: "the tenant quota's admission",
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
			writeCheckElsewhere: "envgroups.LinkService (validateGroupServiceEnvironment)",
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
		{
			// w22/m1210: the binding a creds-less image change keeps.
			name: "an existing service's image moved off its registry credential's host",
			manifest: refusedApplyResources + `  - {name: legacy, type: web, runtime: image, image: {url: ghcr.io/acme/legacy:2}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.editApp(t, "legacy", func(a *appv1alpha1.App) { a.Spec.RegistryCredentialID = strPtr("rcr-hub") })
			},
			refusal: "the registry credential is for docker.io; it cannot pull from another registry", path: "services[1]",
		},
		{
			// w34-routine/627: the service was deleted and made again as
			// another type since the file was written.
			name: "another type for an existing service",
			manifest: refusedApplyResources + `  - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.editApp(t, "legacy", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeBackgroundWorker })
			},
			refusal: serviceTypeChangeRefusal, path: "services[1].type",
		},
		{
			// a page URL the service kept, on a host the file adds.
			name: "a kept maintenance page on a domain the file adds",
			manifest: refusedApplyResources + `  - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter, domains: [status.acme.dev]}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.editApp(t, "legacy", func(a *appv1alpha1.App) {
					a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{URI: "https://status.acme.dev/"}
				})
			},
			refusal: "maintenanceMode.uri cannot point to the same service", path: "services[1].maintenanceMode",
		},
		{
			// a non-Admin's change to a protected service's variables.
			name: "a non-Admin's change to a protected service's environment variables",
			manifest: refusedApplyResources + `  - name: legacy
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {key: MODE, value: live}
`,
			change:  protectOps,
			refusal: core.ProtectedPlacementCode, path: "services[1]",
			exempt: []string{anAdmin, aPushOwnSync},
		},
		{
			name: "a non-Admin's maintenance toggle on a protected service",
			manifest: refusedApplyResources + `  - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter, maintenanceMode: {enabled: true}}
`,
			change:  protectOps,
			refusal: core.ProtectedPlacementCode, path: "services[1]",
			exempt: []string{anAdmin, aPushOwnSync},
		},
		{
			name: "a non-Admin's change to a protected service's inbound IP rules",
			manifest: refusedApplyResources + `  - name: legacy
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    ipAllowList: [{source: 203.0.113.7/32, description: office}]
`,
			change:  protectOps,
			refusal: core.ProtectedPlacementCode, path: "services[1]",
			exempt: []string{anAdmin, aPushOwnSync},
		},
		{
			// the datastore's own access rules.
			name: "a non-Admin's change to a protected Key Value's inbound IP rules",
			manifest: refusedApplyResources + `  - {type: keyvalue, name: sessions, plan: starter, ipAllowList: [{source: 203.0.113.7/32, description: office}]}
`,
			change:  protectOps,
			refusal: core.ProtectedPlacementCode, path: "services[1]",
			exempt: []string{anAdmin, aPushOwnSync},
		},
		{
			// leaving a protected environment is its Admin's action.
			name: "a non-Admin's move out of a protected environment",
			manifest: refusedApplyResources + `ungrouped:
  services:
    - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusProtected, false)
				asNonAdmin(w.svc)
			},
			refusal: core.ProtectedPlacementCode, path: "ungrouped.services[0]",
			exempt: []string{anAdmin},
		},
		{
			// leaving one that is only isolated is a Developer's too, not an
			// app's (w6/m1175).
			name: "a connected app's move out of an isolated environment",
			manifest: refusedApplyResources + `ungrouped:
  services:
    - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusUnprotected, true)
				asConnectedApp(w.svc)
			},
			refusal: connectedAppRefusal, path: "ungrouped.services[0]",
			exempt: []string{theCLI, aDeveloper, aPushOwnSync},
		},
		{
			// an existing environment's own controls.
			name: "a non-Admin's change to an existing environment's isolation",
			manifest: "projects:\n  - name: ops\n    environments:\n      - name: prod\n        networking: {isolation: enabled}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				asNonAdmin(w.svc)
			},
			refusal: "forbidden", path: "projects[0].environments[0].networking.isolation",
			exempt: []string{anAdmin},
		},
		{
			// the class the environment API asks of the same settings.
			name: "a connected app's change to an existing environment's isolation",
			manifest: "projects:\n  - name: ops\n    environments:\n      - name: prod\n        networking: {isolation: enabled}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change:  func(_ *testing.T, w refusedApplyWorkspace) { asConnectedApp(w.svc) },
			refusal: connectedAppRefusal, path: "projects[0].environments[0].networking.isolation",
			exempt:              []string{theCLI},
			writeCheckElsewhere: classCheckedBeforeTheTransaction,
		},
		{
			name: "a connected app's end to an environment's protection",
			manifest: "projects:\n  - name: ops\n    environments:\n      - name: prod\n        permissions: {protection: disabled}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusProtected, false)
				asConnectedApp(w.svc)
			},
			refusal: connectedAppRefusal, path: "projects[0].environments[0].permissions.protection",
			exempt:              []string{theCLI},
			writeCheckElsewhere: classCheckedBeforeTheTransaction,
		},
		{
			name: "a connected app's new protected environment",
			manifest: "projects:\n  - name: lab\n    environments:\n      - name: trial\n        permissions: {protection: enabled}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change:  func(_ *testing.T, w refusedApplyWorkspace) { asConnectedApp(w.svc) },
			refusal: connectedAppRefusal, path: "projects[0].environments[0].permissions.protection",
			exempt:              []string{theCLI, aPushOwnSync},
			writeCheckElsewhere: classCheckedBeforeTheTransaction,
		},
		{
			name: "a connected app's create in a protected environment",
			manifest: "projects:\n  - name: ops\n    environments:\n      - name: prod\n        services:\n          - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusProtected, false)
				asConnectedApp(w.svc)
			},
			refusal: connectedAppRefusal, path: "projects[0].environments[0].services[0]",
			exempt:              []string{theCLI, aPushOwnSync},
			writeCheckElsewhere: "TestEnvironmentACLMutationsEnforceAuthorizeExportClass (environments' RequirePlacement)",
		},
		{
			name: "a connected app's move out of a protected environment",
			manifest: refusedApplyResources + `ungrouped:
  services:
    - {name: legacy, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusProtected, false)
				asConnectedApp(w.svc)
			},
			refusal: connectedAppRefusal, path: "ungrouped.services[0]",
			exempt: []string{theCLI},
		},
		{
			// the workspace's grouping limit, over the whole file.
			name: "a project past the workspace's grouping limit",
			manifest: refusedApplyResources + `  - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				w.svc.MaxGroupings = 1
			},
			refusal: "BLUEPRINT_GROUPING_LIMIT", path: "projects[0].environments[0]",
		},
		{
			// a protected environment's group is an Admin's to write.
			name: "a non-Admin's variables for a group in a protected environment",
			manifest: "projects:\n  - name: ops\n    environments:\n      - name: prod\n        envVarGroups:\n          - name: cfg\n            envVars:\n              - {key: MODE, value: live}\n" +
				strings.TrimPrefix(refusedApplyResources, "projects:\n"),
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				w.setOpsACL(t, core.ProtectedStatusProtected, false)
				ops := storageEnvID(t, w.st, "ops", "prod")
				w.groups.environments["cfg"] = ops
				w.groups.adminOnly = func(ctx context.Context, name string) error {
					if name != "cfg" {
						return nil
					}
					return core.ProtectedAdminError(ops, core.VerbEnvironmentVariables, w.svc.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject("tea-a")))
				}
				asNonAdmin(w.svc)
			},
			refusal: core.ProtectedPlacementCode, path: "projects[0].environments[0].envVarGroups[0]",
			exempt: []string{anAdmin, aPushOwnSync},
		},
		{
			// A link adds the group's values to the service's variables.
			name: "a non-Admin's new group link on a protected service",
			manifest: refusedApplyResources + `  - name: legacy
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {fromGroup: cfg}
`,
			change: func(t *testing.T, w refusedApplyWorkspace) {
				t.Helper()
				protectOps(t, w)
				w.groups.environments["cfg"] = storageEnvID(t, w.st, "ops", "prod")
			},
			refusal: core.ProtectedPlacementCode, path: "services[1]",
			// A push may not start reading cfg either: an Admin syncs once.
			exempt:              []string{anAdmin},
			writeCheckElsewhere: "TestProtectedEnvGroupVerbsNeedAnAdmin (envgroups.LinkService)",
		},
		{
			// the workspace's group limit, over every group the file
			// creates.
			name: "a group past the workspace's group limit",
			manifest: refusedApplyResources + `  - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter}
`,
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				w.groups.maxGroups = 2
				w.svc.EnvGroupCreatesFit = w.groups.createsFit
			},
			// The apply creates the workspace's groups first, so the
			// environment's is the first past the limit.
			refusal: "ENV_GROUP_LIMIT", path: "projects[0].environments[0].envVarGroups[0]",
		},
		{
			// a group's variable limits, on the variables it keeps.
			name: "a group's variables past its limits once merged",
			manifest: refusedApplyResources[:strings.Index(refusedApplyResources, "envVarGroups:\n  - name: shared")] +
				"envVarGroups:\n  - name: cfg\n    envVars:\n      - {key: MODE, value: live}\n" +
				refusedApplyResources[strings.Index(refusedApplyResources, "buildSources:"):],
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				w.groups.refuseWrites = map[string]error{"cfg": core.NewBadRequestError(secrets.EnvVarLimitCode, "environment variable limit of 500 exceeded", nil)}
			},
			refusal: secrets.EnvVarLimitCode, path: "envVarGroups[0]",
		},
		{
			// a service's variable limits, on the variables it holds.
			name: "a service's seeded variables past its limits once merged",
			manifest: refusedApplyResources + `  - name: legacy
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {key: SECRET, generateValue: true}
`,
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				full := core.NewBadRequestError(secrets.EnvVarLimitCode, "environment variable limit of 500 exceeded", nil)
				w.svc.EnvSeeder = &fakeSeeder{err: full}
				w.svc.EnvSeedsFit = func(context.Context, string, map[string]string, []string) error { return full }
			},
			refusal: secrets.EnvVarLimitCode, path: "services[1]",
		},
		{
			// the workspace's custom-domain limit, over the file.
			name: "two services' domains that fit the workspace's limit alone and not together",
			manifest: refusedApplyResources + `  - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter, domains: [a.acme.dev, b.acme.dev]}
  - {name: www, type: web, runtime: image, image: {url: nginx:1}, plan: starter, domains: [c.acme.dev, d.acme.dev]}
`,
			change: func(_ *testing.T, w refusedApplyWorkspace) {
				limitWorkspaceDomains(w, 3)
			},
			refusal: "CUSTOM_DOMAIN_LIMIT", path: "services[2].domains",
		},
	}
}

// classCheckedBeforeTheTransaction is why a case about an environment's own
// settings is not refused at the write by a change made inside its transaction.
const classCheckedBeforeTheTransaction = "TestBlueprintEnvironmentSettingsAskTheCredentialClass (the class is read before the transaction)"

// protectOps makes ops/prod protected and the caller a Developer.
func protectOps(t *testing.T, w refusedApplyWorkspace) {
	t.Helper()
	w.setOpsACL(t, core.ProtectedStatusProtected, false)
	asNonAdmin(w.svc)
}

// setOpsACL sets ops/prod's protection and isolation, and the protection its
// members' rows report.
func (w refusedApplyWorkspace) setOpsACL(t *testing.T, protectedStatus string, isolated bool) {
	t.Helper()
	if err := w.st.SetEnvironmentACL(context.Background(), storageEnvID(t, w.st, "ops", "prod"), protectedStatus, isolated, nil); err != nil {
		t.Fatal(err)
	}
	// The fake store's rows share an id, so legacy's row placement is
	// recorded by hand, as the PG store holds it.
	legacy := managedAppID(w.app(t, "legacy"))
	w.st.protectedStatus = map[string]string{legacy: protectedStatus}
	project, environment, _ := strings.Cut(groupingAt(t, w.st, "ops", "prod"), "/")
	w.st.placements = map[string][2]string{legacy: {project, environment}}
}

// limitWorkspaceDomains sets the workspace's custom-domain limit as production
// runs it: with a base domain, under which each service has a host of its own.
func limitWorkspaceDomains(w refusedApplyWorkspace, limit int) {
	w.svc.BaseDomain = "onbex.co"
	w.svc.MaxCustomDomainsPerWorkspace = limit
	w.svc.Store = domainCountingStore{blueprintGroupingTestStore: w.st, cl: w.svc.Client}
}

// The workspace's custom-domain limit is judged for a service the file would
// create too, which has no platform host yet: validating one crashed
// (w34-routine/279).
func TestNewServicesWithinTheWorkspaceDomainLimitValidate(t *testing.T) {
	for name, domains := range map[string]string{
		"no domains":     "",
		"custom domains": ", domains: [a.acme.dev, www.acme.dev]",
	} {
		t.Run(name, func(t *testing.T) {
			w := newRefusedApplyWorkspace(t)
			limitWorkspaceDomains(w, 5)
			manifest := "services:\n  - {name: api, type: web, runtime: image, image: {url: nginx:1}, plan: starter" + domains + "}\n"
			v, err := w.svc.ValidateBlueprint(w.ctx, "tea-a", manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("validate = %+v, %v; want valid", v, err)
			}
		})
	}
}

// domainCountingStore counts the workspace's custom domains as the hosts its
// services store, as PGStore counts their claims.
type domainCountingStore struct {
	*blueprintGroupingTestStore
	cl client.Client
}

func (s domainCountingStore) CountWorkspaceDomainClaims(ctx context.Context, workspaceID string) (int, error) {
	var apps appv1alpha1.AppList
	if err := s.cl.List(ctx, &apps); err != nil {
		return 0, err
	}
	count := 0
	for i := range apps.Items {
		if apps.Items[i].Labels[core.LabelTenant] == workspaceID {
			count += claimedHostCount(&apps.Items[i])
		}
	}
	return count, nil
}

// groupingProtection answers an environment's protection from the grouping
// store, as the PG store does.
type groupingProtection struct{ st *blueprintGroupingTestStore }

func (p groupingProtection) GetEnvironmentProtectedStatus(_ context.Context, id string) (string, error) {
	for _, e := range p.st.environments {
		if e.ID == id {
			return e.ProtectedStatus, nil
		}
	}
	return "", store.ErrNotFound
}

func (w refusedApplyWorkspace) app(t *testing.T, name string) *appv1alpha1.App {
	t.Helper()
	return getTenantApp(t, w.svc.Client, "tea-a", name)
}

// editApp changes a service as an edit outside the file would.
func (w refusedApplyWorkspace) editApp(t *testing.T, name string, edit func(*appv1alpha1.App)) {
	t.Helper()
	a := w.app(t, name)
	edit(a)
	if err := w.svc.Client.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
}

// hostBoundCredentials is a PullSecretSource whose credentials, by id, each
// authenticate to one registry host, as registrycreds' refuse another's.
type hostBoundCredentials map[string]string

func (c hostBoundCredentials) check(image string, credentialID *string) (bool, error) {
	if credentialID == nil || *credentialID == "" {
		return false, nil
	}
	host, _, _ := strings.Cut(image, "/")
	if !strings.ContainsAny(host, ".:") {
		host = "docker.io"
	}
	if c[*credentialID] != host {
		return false, fmt.Errorf("%w: the registry credential is for %s; it cannot pull from another registry", core.ErrBadRequest, c[*credentialID])
	}
	return true, nil
}

func (c hostBoundCredentials) ValidatePullSecret(_ context.Context, _, image string, credentialID *string) error {
	_, err := c.check(image, credentialID)
	return err
}

func (c hostBoundCredentials) MaterializePullSecret(_ context.Context, _ string, a *appv1alpha1.App, image string, credentialID *string) (string, bool, error) {
	ok, err := c.check(image, credentialID)
	if !ok || err != nil {
		return "", false, err
	}
	return a.Name + "-registry-pull", true, nil
}

func (hostBoundCredentials) RefreshHistoricalPullSecret(_ context.Context, _ string, a *appv1alpha1.App, _, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error) {
	return appv1alpha1.ReleaseRegistryBinding{CredentialID: credentialID, PullSecret: a.Name + "-registry-pull"}, nil
}

func (hostBoundCredentials) ResolveCredentialNames(context.Context, string, []string) map[string]string {
	return nil
}

func (hostBoundCredentials) FindCredentialIDByName(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

// refusedApplyExitGuards is environments.loadExitGuard over the grouping
// store: leaving a protected environment needs the workspace's fresh can_manage
// and a credential of the export class, and one that is only isolated or
// allow-listed the credential alone.
func refusedApplyExitGuards(svc *Service, st *blueprintGroupingTestStore) core.ExitGuardLoader {
	return func(ctx context.Context, workspaceID string) (core.EnvironmentExitGuard, error) {
		class := svc.AuthorizeExportClass(ctx)
		admin := svc.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID))
		if admin == nil {
			admin = class
		}
		return func(environmentIDs ...string) error {
			for _, id := range environmentIDs {
				for _, e := range st.environments {
					if e.ID != id {
						continue
					}
					switch e.Access().Gate() {
					case core.EnvironmentGateAdmin:
						return core.PlacementRefusal(id, admin)
					case core.EnvironmentGateClass:
						return class
					}
				}
			}
			return nil
		}, nil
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

// refusalText is how an apply's refusal err reads when it says sentence: alone
// when a code classes it, else behind its class.
func refusalText(err error, sentence string) string {
	var coded *core.CodedError
	switch {
	case errors.As(err, &coded):
		return sentence
	case errors.Is(err, core.ErrConflict):
		return "conflict: " + sentence
	default:
		return "bad request: " + sentence
	}
}

func TestEveryBlueprintApplyRefusesWhatValidateRefusesBeforeItWrites(t *testing.T) {
	for _, tc := range refusedApplyCases() {
		t.Run(tc.name, func(t *testing.T) {
			var sentence string // validate's, which every apply repeats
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
				sentence = got.Error
				// REST POST /v1/blueprints/validate, GraphQL validateBlueprint
				// and MCP validate_bex_yml answer the same located refusal.
				direct, surfaces := validationSurfaces(t, w.ctx, w.svc)(t, tc.manifest)
				if len(direct.Errors) != 1 || direct.Errors[0].Error != sentence {
					t.Errorf("a second validation = %+v, want %q", direct, sentence)
				}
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
					err := apply.run(t, w)
					if !refusedBy(tc.refusal, err) {
						t.Fatalf("%s = %v, want refused with %q", apply.name, err, tc.refusal)
					}
					if want := refusalText(err, sentence); sentence != "" && err.Error() != want {
						t.Errorf("%s says %q, want validate's sentence %q", apply.name, err, want)
					}
				})
			}
		})
	}
}

// A Manual sync and an approval refused for the workspace's limits, or for what
// a repository's connection allows, leave the Blueprint's status and file as
// they were, and a create leaves no Blueprint.
func TestARefusedApplyRecordsNothing(t *testing.T) {
	cases := map[string]refusedApplyCase{}
	for _, tc := range refusedApplyCases() {
		cases[tc.name] = tc
	}
	for _, name := range []string{
		"a create past the service count cap",
		"a group past the workspace's group limit",
		"two services' domains that fit the workspace's limit alone and not together",
		"checksPass on a repository without the Checks permission",
	} {
		tc, found := cases[name]
		if !found {
			t.Fatalf("no case %q", name)
		}
		// Each prepares the Blueprint its apply is of, while the file is still
		// one the workspace takes.
		for apply, prepare := range map[string]func(*testing.T, refusedApplyWorkspace) func() error{
			"create": func(_ *testing.T, w refusedApplyWorkspace) func() error {
				return func() error {
					_, err := w.svc.CreateBlueprint(w.ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/app", Branch: "main"})
					return err
				}
			},
			"sync": func(t *testing.T, w refusedApplyWorkspace) func() error {
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: refusedApplyFixture}
				bp, err := w.svc.CreateBlueprint(w.ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/app", Branch: "main"})
				if err != nil {
					t.Fatal(err)
				}
				return func() error {
					_, err := w.svc.SyncBlueprint(w.ctx, bp.ID, "tea-a", "", "", nil)
					return err
				}
			},
			"approve": func(t *testing.T, w refusedApplyWorkspace) func() error {
				planned, err := w.svc.CreatePlannedBlueprint(w.ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/acme/app"}})
				if err != nil || planned.PlanningOutcome != PlanningPlanned {
					t.Fatalf("plan = %+v, %v; want planned", planned, err)
				}
				return func() error {
					_, err := w.svc.ApproveBlueprint(w.ctx, planned.Blueprint.ID, "tea-a", "", nil)
					return err
				}
			},
		} {
			t.Run(name+"/"+apply, func(t *testing.T) {
				w := newRefusedApplyWorkspace(t)
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.manifest}
				run := prepare(t, w)
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.manifest}
				tc.change(t, w)
				blueprints := w.svc.Blueprints.(*fakeBlueprintStore)
				rows := blueprints.recorded()
				if err := run(); !refusedBy(tc.refusal, err) {
					t.Fatalf("%s = %v, want refused with %q", apply, err, tc.refusal)
				}
				if after := blueprints.recorded(); !reflect.DeepEqual(after, rows) {
					t.Errorf("the refused %s left the Blueprints %+v, want %+v", apply, after, rows)
				}
			})
		}
	}
}

// So do a create and a Manual sync of a file that names a group, a datastore or
// a service the workspace does not have.
func TestAnApplyRefusedForItsReferencesRecordsNothing(t *testing.T) {
	for name, entry := range map[string]string{
		"an environment group": "{fromGroup: nope}",
		"a Postgres":           "{key: D, fromDatabase: {name: nope, property: connectionString}}",
		"a service":            "{key: D, fromService: {type: web, name: nope, property: host}}",
	} {
		t.Run(name, func(t *testing.T) {
			w, file := newPushWorkspace(t), webFile("fresh", "nginx:1", entry)
			for apply, run := range map[string]func() error{
				"create":      func() error { return w.create("dev", file) },
				"Manual sync": func() error { return w.manualSync("dev", file) },
			} {
				before := w.blueprints.recorded()
				if err := run(); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), `"nope"`) {
					t.Fatalf("%s = %v, want refused for the name", apply, err)
				}
				if after := w.blueprints.recorded(); !reflect.DeepEqual(after, before) {
					t.Errorf("the refused %s left the Blueprints %+v, want %+v", apply, after, before)
				}
			}
		})
	}
}

// TestTheCallersABlueprintRefusalExemptsStillApply is the other half of
// the preflights above: the plan refuses only the caller the apply would, so
// an Admin and a push's own sync still validate and apply what they may.
func TestTheCallersABlueprintRefusalExemptsStillApply(t *testing.T) {
	for _, tc := range refusedApplyCases() {
		for _, caller := range tc.exempt {
			t.Run(tc.name+"/"+caller, func(t *testing.T) {
				w := newRefusedApplyWorkspace(t)
				tc.change(t, w)
				ctx, req := w.ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest}
				switch caller {
				default:
					t.Fatalf("unknown caller %q", caller)
				case anAdmin, theCLI, aDeveloper:
					asAdmin(w.svc)
					if caller == aDeveloper {
						asNonAdmin(w.svc)
					}
					asTheCLI(w.svc)
					if v, err := w.svc.ValidateBlueprint(ctx, "tea-a", tc.manifest, ""); err != nil || !v.Valid {
						t.Fatalf("validate = %+v, %v; want valid", v.Errors, err)
					}
				case aPushOwnSync:
					// A push's sync carries no member and validates nothing. Its
					// Blueprint manages what the environment holds.
					ctx = core.WithBlueprintSync(core.WithActingTenant(context.Background(), "tea-a"))
					req.BlueprintID = pushTestBlueprint
					manageAs(t, w.svc, pushTestBlueprint, store.BlueprintClaimService, "legacy")
					manageAs(t, w.svc, pushTestBlueprint, store.BlueprintClaimKeyValue, "sessions")
					groups, err := w.groups.GroupIDsByName(ctx)
					if err := errors.Join(err, w.svc.Blueprints.RecordBlueprintEnvGroupClaims(ctx, "tea-a", pushTestBlueprint, groups)); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := w.svc.DeployStack(ctx, req); err != nil {
					t.Fatalf("deploy = %v, want applied", err)
				}
			})
		}
	}
}

// TestTheApplyStillRefusesWhatChangesAfterItsPlan keeps the write-time
// checks the plan's preflights repeat: a workspace that changes after the
// plan, here as the apply opens its groupings' transaction, is refused at the
// resource's own write, as it was before the plan judged it (w22/m1210).
func TestTheApplyStillRefusesWhatChangesAfterItsPlan(t *testing.T) {
	for _, tc := range refusedApplyCases() {
		t.Run(tc.name, func(t *testing.T) {
			if tc.writeCheckElsewhere != "" {
				t.Skipf("the fakes do not model the write's own check: %s", tc.writeCheckElsewhere)
			}
			w := newRefusedApplyWorkspace(t)
			w.svc.BlueprintGroupsTx = changeOnGroupingTx{passThroughGroupingTx{groups: w.st}, func() { tc.change(t, w) }, new(bool)}
			_, err := w.svc.DeployStack(w.ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest})
			if !refusedBy(tc.refusal, err) {
				t.Fatalf("deploy = %v, want refused with %q", err, tc.refusal)
			}
		})
	}
}

// changeOnGroupingTx runs change once, as the apply opens its first
// groupings' transaction: after the plan, before any resource's write.
type changeOnGroupingTx struct {
	passThroughGroupingTx
	change  func()
	changed *bool
}

func (c changeOnGroupingTx) RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error {
	if !*c.changed {
		*c.changed = true
		c.change()
	}
	return c.passThroughGroupingTx.RunGroupingTx(ctx, fn)
}

// rollbackGroupingTx keeps nothing of a grouping transaction that fails, as the
// production store does.
type rollbackGroupingTx struct{ st *blueprintGroupingTestStore }

func (r rollbackGroupingTx) RunGroupingTx(_ context.Context, fn func(store.GroupingStore) error) error {
	projects, environments := slices.Clone(r.st.projects), slices.Clone(r.st.environments)
	err := fn(r.st)
	if err != nil {
		r.st.projects, r.st.environments = projects, environments
	}
	return err
}

func assertUnwritten(t *testing.T, w refusedApplyWorkspace, before string) {
	t.Helper()
	if after := w.state(t); after != before {
		t.Errorf("the refused apply wrote:\n--- before\n%s\n--- after\n%s", before, after)
	}
}
