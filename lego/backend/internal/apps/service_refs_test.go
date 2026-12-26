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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// serviceRefsManifest: a web consumer with host, hostport and port references
// to a private service. The pserv's kind decides how its port is known: a
// configured image service has its effective port at once, a Git-built Docker
// one only after its first build (w6/m148).
func serviceRefsManifest(pserv string) string {
	return `
services:
  - name: web
    type: web
    runtime: image
    image: {url: 'web:1'}
    envVars:
      - key: API_HOST
        fromService: {name: api, type: pserv, property: host}
      - key: API_HOSTPORT
        fromService: {name: api, type: pserv, property: hostport}
      - key: API_PORT
        fromService: {name: api, type: pserv, property: port}
  - name: api
    type: pserv
` + pserv
}

func envValue(app *appv1alpha1.App, key string) (string, bool) {
	for _, e := range app.Spec.Env {
		if e.Name == key {
			return e.Value, true
		}
	}
	return "", false
}

// Changing a target updates its own address. Even consumers carrying the
// previous release's tracking metadata keep their last sync until apply.
func TestBlueprintPortReferencesFollowAnEditedTargetPort(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		external, suspended, legacy bool
	}{
		{name: "declared"},
		{name: "external", external: true},
		{name: "legacy", legacy: true},
		{name: "legacy suspended", suspended: true, legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := &recordingStore{}
			service, cl := newService(st, managedApp("web", "srv-web"))
			service.PrivateImagePortsDisabled = true
			manifest := serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")
			if tc.external {
				consumer, target, _ := strings.Cut(manifest, "  - name: api")
				if _, err := service.DeployStack(ctx, DeployRequest{Manifest: "services:\n  - name: api" + target}); err != nil {
					t.Fatal(err)
				}
				manifest = consumer
			}
			sync := func() {
				t.Helper()
				if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
					t.Fatal(err)
				}
			}
			sync()
			api := getApp(t, cl, "api")
			slug := api.Spec.PlatformSubdomain(api.Name)
			web := getApp(t, cl, "web")
			if web.Annotations[serviceRefsAnnotation] != "" || web.Labels[serviceRefsLabel] != "" {
				t.Error("configured target recorded for perpetual refresh")
			}
			checkPortEnv(t, web, slug, "10000")
			if tc.legacy {
				web.Labels[serviceRefsLabel] = "true"
				web.Annotations[serviceRefsAnnotation] = fmt.Sprintf(`[{"key":"API_HOSTPORT","target":%q,"property":"hostport"},{"key":"API_PORT","target":%q,"property":"port"}]`, api.Name, api.Name)
				web.Spec.Suspended = tc.suspended
				if err := cl.Update(ctx, web); err != nil {
					t.Fatal(err)
				}
			}
			st.deployCalls = nil
			if err := cl.Update(ctx, storedPort(getApp(t, cl, "api"), 8080)); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "api").InternalAddress(); got != slug+":8080" {
				t.Fatalf("target now serves %q", got)
			}
			before := len(st.deployCalls)
			worker := &InitialServicePorts{Svc: service}
			for range 2 {
				if err := worker.tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			unchanged := func() {
				t.Helper()
				got := getApp(t, cl, "web")
				if got.ResourceVersion != web.ResourceVersion || !reflect.DeepEqual(got.Spec, web.Spec) || len(st.deployCalls) != before {
					t.Fatalf("consumer changed before sync: %s -> %s, deploys %+v", web.ResourceVersion, got.ResourceVersion, st.deployCalls[before:])
				}
			}
			unchanged()
			for _, surface := range blueprintValidationSurfaces(t, service) {
				out := surface.validate(t, manifest)
				if out["valid"] != true {
					t.Fatalf("%s: %+v", surface.name, out)
				}
				action := planAction(t, decodeRawPlanActions(t, out["plan"]), "web")
				if action.Operation != BlueprintPlanUpdate || !slices.Equal(changedPaths(action), []string{"envVars"}) {
					t.Fatalf("%s plan: %+v", surface.name, action)
				}
			}
			unchanged()
			sync()
			got := getApp(t, cl, "web")
			checkPortEnv(t, got, slug, "8080")
			deploys := st.deployCalls[before:]
			if tc.suspended {
				if !got.Spec.Suspended || len(deploys) != 0 {
					t.Fatalf("suspended consumer redeployed: %+v", deploys)
				}
			} else if len(deploys) != 1 || deploys[0].AppID != "srv-web" || deploys[0].Trigger != store.TriggerBlueprintSync {
				t.Fatalf("want one Blueprint deploy, got %+v", deploys)
			}
			if action := planAction(t, planActionsForTest(ctx, t, service, manifest), "web"); action.Operation != BlueprintPlanNoop {
				t.Fatalf("repeat plan: %+v", action)
			}
			sync()
			if getApp(t, cl, "web").ResourceVersion != got.ResourceVersion || len(st.deployCalls) != before+len(deploys) {
				t.Fatal("repeat sync changed the consumer")
			}
		})
	}
}

func checkPortEnv(t *testing.T, app *appv1alpha1.App, slug, port string) {
	t.Helper()
	for key, want := range map[string]string{"API_HOST": slug, "API_HOSTPORT": slug + ":" + port, "API_PORT": port} {
		if got, _ := envValue(app, key); got != want {
			t.Fatalf("%s=%q, want %q", key, got, want)
		}
	}
}

// ADR089 port decision 5: a service's own port never depends on its
// consumers' environment, so two services that reference each other's
// hostport need no cycle rule. Both resolve on first apply and each follows
// the other's port change.
func TestMutualPortReferencesResolveWithoutACycleRule(t *testing.T) {
	ctx := context.Background()
	service, client := newService(nil)
	service.PrivateImagePortsDisabled = true // configured-port pservs, as above
	manifest := `
services:
  - name: left
    type: pserv
    runtime: image
    image: {url: 'left:1'}
    envVars:
      - key: PEER
        fromService: {name: right, type: pserv, property: hostport}
  - name: right
    type: pserv
    runtime: image
    image: {url: 'right:1'}
    envVars:
      - key: PEER
        fromService: {name: left, type: pserv, property: hostport}
`
	if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("mutual references refused: %v", err)
	}
	peers := func() (string, string) {
		left, _ := envValue(getApp(t, client, "left"), "PEER")
		right, _ := envValue(getApp(t, client, "right"), "PEER")
		return left, right
	}
	leftApp, rightApp := getApp(t, client, "left"), getApp(t, client, "right")
	leftSlug, rightSlug := leftApp.Spec.PlatformSubdomain(leftApp.Name), rightApp.Spec.PlatformSubdomain(rightApp.Name)
	if left, right := peers(); left != rightSlug+":10000" || right != leftSlug+":10000" {
		t.Fatalf("first apply: left.PEER=%q right.PEER=%q", left, right)
	}
	if err := client.Update(ctx, storedPort(getApp(t, client, "right"), 8080)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	if left, right := peers(); left != rightSlug+":8080" || right != leftSlug+":10000" {
		t.Fatalf("after right's port changed: left.PEER=%q right.PEER=%q", left, right)
	}
}

// w6/188: a Docker or prebuilt-image private service learns its final port only
// after its first build and promotion, so a first apply resolves hostport and
// port to Render's default 10000 (matching InternalAddress and Render's create
// response, w9/104) — never empty — or to the target's explicit PORT env var
// when declared. Only unresolved ports await first promotion.
// A second, unchanged sync writes nothing at all.
func TestBlueprintPortReferencesToAnImagePortTargetDefaultToRenderPort(t *testing.T) {
	for _, tc := range []struct {
		name     string
		pserv    string
		wantPort string
		pending  bool
	}{
		{
			name:     "docker without PORT defaults to 10000",
			pserv:    "    runtime: docker\n    repo: https://github.com/example/api\n",
			wantPort: "10000", pending: true,
		},
		{
			name:     "prebuilt image without PORT defaults to 10000",
			pserv:    "    runtime: image\n    image: {url: 'redis:6-alpine'}\n",
			wantPort: "10000", pending: true,
		},
		{
			name:     "docker with explicit PORT resolves to PORT",
			pserv:    "    runtime: docker\n    repo: https://github.com/example/api\n    envVars:\n      - {key: PORT, value: '6379'}\n",
			wantPort: "6379",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			service, client := newService(nil)
			manifest := serviceRefsManifest(tc.pserv)
			if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			api := getApp(t, client, "api")
			if api.Spec.PortMode != appv1alpha1.PortModeImageV1 {
				t.Fatalf("target is not an image-port service: mode=%q", api.Spec.PortMode)
			}
			slug := api.Spec.PlatformSubdomain(api.Name)
			web := getApp(t, client, "web")
			checkPortEnv(t, web, slug, tc.wantPort)
			if raw := web.Annotations[appv1alpha1.AnnotationPendingFirstPorts]; (raw != "") != tc.pending {
				t.Fatalf("unexpected pending ports: %s", raw)
			}
			before := web.ResourceVersion
			if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			if after := getApp(t, client, "web"); after.ResourceVersion != before {
				t.Fatalf("an unchanged sync rewrote the consumer: %s -> %s", before, after.ResourceVersion)
			}
			// Before promotion discovery must leave the provisional value alone.
			if err := (&InitialServicePorts{Svc: service}).tick(ctx); err != nil {
				t.Fatal(err)
			}
			if after := getApp(t, client, "web"); after.ResourceVersion != before {
				t.Fatalf("discovery rewrote the consumer before promotion: %s -> %s", before, after.ResourceVersion)
			}
		})
	}
}

// w6/188: render-examples/redash wires a web service and workers to a Docker
// private service's hostport declared later in the same Blueprint. Every
// consumer's first deploy gets <slug>:10000 (never empty), with zero
// corrective redeploys, and an unchanged re-plan reports no changes.
func TestRedashShapeFirstSyncNeverLeavesHostportEmpty(t *testing.T) {
	const manifest = `
services:
  - name: redash
    type: web
    runtime: docker
    repo: https://github.com/render-examples/redash
    envVars:
      - key: REDIS_HOSTPORT
        fromService: {type: pserv, name: redash-redis, property: hostport}
  - name: redash-worker
    type: worker
    runtime: docker
    repo: https://github.com/render-examples/redash
    envVars:
      - key: REDIS_HOSTPORT
        fromService: {type: pserv, name: redash-redis, property: hostport}
  - name: redash-redis
    type: pserv
    runtime: docker
    repo: https://github.com/render-examples/redis
`
	ctx := context.Background()
	st := &recordingStore{}
	service, client := newService(st)
	if _, err := service.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	if len(st.deployCalls) != 0 {
		t.Fatalf("first apply opened corrective redeploys: %+v", st.deployCalls)
	}
	redis := getApp(t, client, "redash-redis")
	want := redis.Spec.PlatformSubdomain(redis.Name) + ":10000"
	for _, name := range []string{"redash", "redash-worker"} {
		got, ok := envValue(getApp(t, client, name), "REDIS_HOSTPORT")
		if !ok || got != want {
			t.Fatalf("%s REDIS_HOSTPORT = %q (present=%v), want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{"redash", "redash-worker"} {
		action := planAction(t, planActionsForTest(ctx, t, service, manifest), name)
		if action.Operation != BlueprintPlanNoop {
			t.Fatalf("re-plan of %s = %+v, want noop", name, action)
		}
	}
}

// A sync which removes a reference cancels discovery for it.
func TestBlueprintDroppingReferencesCancelsPortDiscovery(t *testing.T) {
	ctx := context.Background()
	service, client := newService(nil)
	if _, err := service.DeployStack(ctx, DeployRequest{Manifest: serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")}); err != nil {
		t.Fatal(err)
	}
	if getApp(t, client, "web").Annotations[appv1alpha1.AnnotationPendingFirstPorts] == "" {
		t.Fatal("references were not recorded")
	}
	without := `
services:
  - name: web
    type: web
    runtime: image
    image: {url: 'web:1'}
  - name: api
    type: pserv
    runtime: image
    image: {url: 'api:1'}
`
	if _, err := service.DeployStack(ctx, DeployRequest{Manifest: without}); err != nil {
		t.Fatal(err)
	}
	if raw, ok := getApp(t, client, "web").Annotations[appv1alpha1.AnnotationPendingFirstPorts]; ok {
		t.Fatalf("record kept after the file dropped its references: %s", raw)
	}
}

// The default is a provisional address only until first promotion. Even when
// the first image serves 10000, discovery is finished for this reference.
func TestBlueprintImagePortDiscoveryEndsAtFirstPromotion(t *testing.T) {
	for _, port := range []int32{10000, 8123} {
		t.Run(strconv.Itoa(int(port)), func(t *testing.T) {
			ctx := context.Background()
			st := &recordingStore{}
			svc, cl := newService(st, managedApp("web", "srv-web"))
			manifest := serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")
			sync := func() {
				t.Helper()
				if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
					t.Fatal(err)
				}
			}
			sync()
			st.deployCalls = nil
			api := getApp(t, cl, "api")
			slug := api.Spec.PlatformSubdomain(api.Name)
			web := getApp(t, cl, "web")
			checkPortEnv(t, web, slug, "10000")
			worker := &InitialServicePorts{Svc: svc}
			publish := func(candidate int32, promote bool) {
				t.Helper()
				a := getApp(t, cl, "api")
				a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "api:1", Revision: fmt.Sprint(candidate), PrimaryPort: candidate, Ports: []int32{candidate}}
				if promote {
					a.Status.ServingNetwork = a.Status.ImageNetwork.DeepCopy()
				}
				if err := cl.Update(ctx, a); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if err := worker.tick(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}
			publish(6379, false)
			if got := getApp(t, cl, "web"); got.ResourceVersion != web.ResourceVersion || len(st.deployCalls) != 0 {
				t.Fatal("an unpromoted first candidate changed the consumer")
			}
			if action := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web"); action.Operation != BlueprintPlanNoop {
				t.Fatalf("candidate leaked into plan: %+v", action)
			}
			// The operator can read a linked group's PORT after creation
			// but before a listener has been promoted.
			pending := getApp(t, cl, "api")
			pending.Status.EnvPort = port
			if err := cl.Update(ctx, pending); err != nil {
				t.Fatal(err)
			}
			if err := worker.tick(ctx); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "web"); got.ResourceVersion != web.ResourceVersion {
				t.Fatal("PORT alone completed discovery before promotion")
			}
			publish(port, true)
			web = getApp(t, cl, "web")
			checkPortEnv(t, web, slug, fmt.Sprint(port))
			wantDeploys := 0
			if port != 10000 {
				wantDeploys = 1
			}
			if len(st.deployCalls) != wantDeploys {
				t.Fatalf("first discovery: %+v, want %d deploys", st.deployCalls, wantDeploys)
			}
			publish(7000, false)
			if action := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web"); action.Operation != BlueprintPlanNoop {
				t.Fatalf("replacement candidate leaked into plan: %+v", action)
			}
			publish(7000, true)
			if getApp(t, cl, "web").ResourceVersion != web.ResourceVersion || len(st.deployCalls) != wantDeploys {
				t.Fatal("later promotion rewrote the consumer outside a sync")
			}
			if action := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web"); action.Operation != BlueprintPlanUpdate {
				t.Fatalf("promoted target not reflected by plan: %+v", action)
			}
			sync()
			checkPortEnv(t, getApp(t, cl, "web"), slug, "7000")
			sync()
			if len(st.deployCalls) != wantDeploys+1 || st.deployCalls[wantDeploys].Trigger != store.TriggerBlueprintSync {
				t.Fatalf("sync and replay: %+v", st.deployCalls)
			}
		})
	}
}

func TestBlueprintSyncRefreshesPortsAcrossSurfaces(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, _ := connectionService(t)
			st := &recordingStore{}
			svc.Store = st
			svc.PrivateImagePortsDisabled = true
			manifest := serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")
			svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: manifest}}
			bp := connectA(t, svc)
			target := getTenantApp(t, svc.Client, connOwner, "api")
			slug := target.Spec.PlatformSubdomain(target.Name)
			web := func() *appv1alpha1.App { return getTenantApp(t, svc.Client, connOwner, "web") }
			checkPortEnv(t, web(), slug, "10000")
			target.Spec.Port = 8080
			if err := svc.Client.Update(ownershipCtx(), target); err != nil {
				t.Fatal(err)
			}
			st.deployCalls = nil
			syncBlueprintOnSurface(t, svc, surface, bp.ID, manifest)
			checkPortEnv(t, web(), slug, "8080")
			syncBlueprintOnSurface(t, svc, surface, bp.ID, manifest)
			if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerBlueprintSync {
				t.Fatalf("sync and replay: %+v", st.deployCalls)
			}
		})
	}
}

// A pending correction belongs to exactly one target and to the provisional
// literals the sync wrote. It cannot undo an edit, revive a removed key or
// race another API replica into a second deploy.
func TestInitialPortsRespectLaterEditsAndStaleReads(t *testing.T) {
	for _, scenario := range []string{"two replicas", "edited", "missing", "replacement", "suspended"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			st := &recordingStore{}
			svc, cl := newService(st, managedApp("web", "srv-web"))
			manifest := serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			st.deployCalls = nil
			web := getApp(t, cl, "web")
			target := getApp(t, cl, "api")
			worker := &InitialServicePorts{Svc: svc}
			target.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "r1", PrimaryPort: 8123, Ports: []int32{8123}}
			expectedDeploys := 0
			switch scenario {
			case "edited":
				web.Spec.Env = []appv1alpha1.EnvVar{{Name: "API_PORT", Value: "1234"}}
			case "missing":
				target = nil
			case "replacement":
				target.UID = "other"
			case "suspended":
				web.Spec.Suspended = true
			case "two replicas":
				expectedDeploys = 1
			}
			if err := cl.Update(ctx, web); err != nil {
				t.Fatal(err)
			}
			stale := web.DeepCopy()
			for _, snapshot := range []*appv1alpha1.App{web.DeepCopy(), stale} {
				if err := worker.finish(ctx, snapshot, func(client.ObjectKey) (*appv1alpha1.App, error) { return target, nil }); err != nil {
					t.Fatal(err)
				}
			}
			got := getApp(t, cl, "web")
			if got.Annotations[appv1alpha1.AnnotationPendingFirstPorts] != "" || got.Labels[appv1alpha1.LabelAwaitingFirstPorts] != "" || len(st.deployCalls) != expectedDeploys {
				t.Fatalf("pending=%q, deploys=%+v", got.Annotations[appv1alpha1.AnnotationPendingFirstPorts], st.deployCalls)
			}
			if scenario == "two replicas" || scenario == "suspended" {
				checkPortEnv(t, got, target.Spec.PlatformSubdomain(target.Name), "8123")
				if got.Spec.Suspended != web.Spec.Suspended {
					t.Fatal("discovery changed suspension")
				}
			} else if !reflect.DeepEqual(got.Spec, web.Spec) {
				t.Fatalf("discovery overwrote the consumer: %+v", got.Spec.Env)
			}
		})
	}
}

// A target declared after its consumer can gain PORT in the same sync.
// The consumer's pending record must reflect the snapshot that supplied
// its provisional literal, even if the target has changed by the last pass.
func TestInitialPortDiscoveryUsesTheResolvedSnapshot(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil)
	manifest := serviceRefsManifest("    runtime: image\n    image: {url: 'api:1'}\n")
	for _, file := range []string{manifest, manifest + "    envVars:\n      - {key: PORT, value: '8123'}\n"} {
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: file}); err != nil {
			t.Fatal(err)
		}
	}
	api := getApp(t, cl, "api")
	slug := api.Spec.PlatformSubdomain(api.Name)
	checkPortEnv(t, getApp(t, cl, "web"), slug, "10000")
	api.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "r1", PrimaryPort: 8123, Ports: []int32{8123}}
	if err := cl.Update(ctx, api); err != nil {
		t.Fatal(err)
	}
	if err := (&InitialServicePorts{Svc: svc}).tick(ctx); err != nil {
		t.Fatal(err)
	}
	checkPortEnv(t, getApp(t, cl, "web"), slug, "8123")
}

// Render's open-notebook-render reader, built from its repository or run
// from its published image.
const (
	notebookFromSource = "    runtime: docker\n    repo: https://github.com/lfnovo/open-notebook\n"
	notebookImage      = "    runtime: image\n    image: {url: 'lfnovo/open_notebook:v1-latest'}\n"
)

// heldBeforeRollout is a release that builds nothing, held at its gate.
func heldBeforeRollout(gen int64) appv1alpha1.AppStatus {
	return appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseDeploying,
		ReleaseStart: &appv1alpha1.ReleaseStart{Generation: gen}}
}

// w22/m1225: Render's open-notebook-render. A web service reads the hostport
// of a private service the same sync creates, whose image listens on 8000
// and sets no PORT, and its first deploy waits for that service (w6/189). The
// operator holds the reader's release at its gate until the address is
// rewritten, so the rewrite is that release's environment and no deploy of
// its own: a source-built reader is held before its build, a prebuilt one
// before its rollout. A release that left its gate, or a reader that served,
// gets the address in a config_change deploy, as before.
func TestFirstPortRewriteJoinsAReleaseHeldAtItsGate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader string
		status func(gen int64) appv1alpha1.AppStatus
		// unwaited drops the reader's wait for the service.
		unwaited bool
		// deploys is how many deploys the rewrite opens.
		deploys int
	}{
		{
			name:   "source build held before its build",
			reader: notebookFromSource,
			status: func(gen int64) appv1alpha1.AppStatus {
				return appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseBuilding,
					BuildHold: &appv1alpha1.BuildHoldStatus{Generation: gen, Cause: appv1alpha1.BuildHoldDatastore}}
			},
		},
		{
			name:   "prebuilt image held before its rollout",
			reader: notebookImage,
			status: heldBeforeRollout,
		},
		{
			// A reader that does not wait for the service (a reference
			// cycle) is not held for the rewrite, and may be starting now.
			name:     "held release that does not wait for the service",
			reader:   notebookImage,
			status:   heldBeforeRollout,
			unwaited: true,
			deploys:  1,
		},
		{
			name:   "source build that started building",
			reader: notebookFromSource,
			status: func(gen int64) appv1alpha1.AppStatus {
				return appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseBuilding}
			},
			deploys: 1,
		},
		{
			name:    "source build held at the rollout gate after it built",
			reader:  notebookFromSource,
			status:  heldBeforeRollout,
			deploys: 1,
		},
		{
			name:   "prebuilt image rolling out",
			reader: notebookImage,
			status: func(gen int64) appv1alpha1.AppStatus {
				return appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseDeploying,
					ReleaseStart: &appv1alpha1.ReleaseStart{Generation: gen, StartedAt: "2026-12-26T00:23:30Z"}}
			},
			deploys: 1,
		},
		{
			name:   "reader that served",
			reader: notebookImage,
			status: func(gen int64) appv1alpha1.AppStatus {
				return appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseRunning, ActiveRevision: fmt.Sprintf("rev-%d", gen)}
			},
			deploys: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := &recordingStore{}
			svc, cl := newService(st, managedApp("open-notebook", "srv-notebook"))
			manifest := `
services:
  - name: open-notebook
    type: web
` + tc.reader + `    envVars:
      - key: SURREAL_ADDRESS
        fromService: {type: pserv, name: surrealdb, property: hostport}
  - name: surrealdb
    type: pserv
    runtime: docker
    repo: https://github.com/render-examples/open-notebook-render
`
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			st.deployCalls = nil
			surreal := getApp(t, cl, "surrealdb")
			slug := surreal.Spec.PlatformSubdomain(surreal.Name)
			reader := getApp(t, cl, "open-notebook")
			if got, _ := envValue(reader, "SURREAL_ADDRESS"); got != slug+":10000" {
				t.Fatalf("seeded SURREAL_ADDRESS = %q, want Render's default %s:10000", got, slug)
			}
			if !slices.Contains(strings.Split(reader.Annotations[appv1alpha1.AnnotationWaitForServices], ","), surreal.Name) {
				t.Fatalf("reader waits for %q, want it to wait for surrealdb", reader.Annotations[appv1alpha1.AnnotationWaitForServices])
			}
			gen, ok := appv1alpha1.GenerationAnnotation(reader, appv1alpha1.AnnotationReleaseGeneration)
			if !ok {
				t.Fatal("the sync requested no release of the reader")
			}
			// The operator adopted the sync's release and holds it, or let it go.
			reader.Status = tc.status(gen)
			if tc.unwaited {
				delete(reader.Annotations, appv1alpha1.AnnotationWaitForServices)
			}
			if err := cl.Update(ctx, reader); err != nil {
				t.Fatal(err)
			}
			// SurrealDB is promoted on the port its process listens on.
			surreal.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "r1", PrimaryPort: 8000, Ports: []int32{8000}}
			if err := cl.Update(ctx, surreal); err != nil {
				t.Fatal(err)
			}
			if err := (&InitialServicePorts{Svc: svc}).tick(ctx); err != nil {
				t.Fatal(err)
			}
			got := getApp(t, cl, "open-notebook")
			if value, _ := envValue(got, "SURREAL_ADDRESS"); value != slug+":8000" {
				t.Fatalf("SURREAL_ADDRESS = %q, want %s:8000, the port surrealdb serves", value, slug)
			}
			if _, pending := got.Annotations[appv1alpha1.AnnotationPendingFirstPorts]; pending {
				t.Fatal("the rewrite left the reader's pending record, which keeps it at its gate")
			}
			if len(st.deployCalls) != tc.deploys {
				t.Fatalf("the rewrite opened %+v, want %d deploys", st.deployCalls, tc.deploys)
			}
			stamped, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationReleaseGeneration)
			if tc.deploys == 0 {
				if stamped != gen {
					t.Fatalf("release stamp = %d, want the sync's release %d to run the rewrite", stamped, gen)
				}
				if raw, saved := got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; saved {
					t.Fatalf("pending-source %s: the rewrite was held for a deploy that never comes", raw)
				}
				return
			}
			if st.deployCalls[0].Trigger != store.TriggerConfigChange {
				t.Fatalf("deploys %+v: want one config_change release", st.deployCalls)
			}
		})
	}
}

// w22/m1225: Render's librechat-render and open-archiver read two private
// services' hostports. When one is promoted on Render's default port and the
// other is still detecting, the held reader keeps waiting with the first
// literal unchanged; the second promotion writes its port into the same held
// release, and neither opens a deploy.
func TestFirstPortRewritesOfTwoServicesJoinTheHeldRelease(t *testing.T) {
	ctx := context.Background()
	st := &recordingStore{}
	svc, cl := newService(st, managedApp("open-notebook", "srv-notebook"))
	manifest := `
services:
  - name: open-notebook
    type: web
` + notebookImage + `    envVars:
      - key: SEARCH_ADDRESS
        fromService: {type: pserv, name: search, property: hostport}
      - key: SURREAL_ADDRESS
        fromService: {type: pserv, name: surrealdb, property: hostport}
  - name: search
    type: pserv
    runtime: docker
    repo: https://github.com/render-examples/open-notebook-render
  - name: surrealdb
    type: pserv
    runtime: docker
    repo: https://github.com/render-examples/open-notebook-render
`
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	st.deployCalls = nil
	search, surreal := getApp(t, cl, "search"), getApp(t, cl, "surrealdb")
	searchSlug, surrealSlug := search.Spec.PlatformSubdomain(search.Name), surreal.Spec.PlatformSubdomain(surreal.Name)
	reader := getApp(t, cl, "open-notebook")
	gen, ok := appv1alpha1.GenerationAnnotation(reader, appv1alpha1.AnnotationReleaseGeneration)
	if !ok {
		t.Fatal("the sync requested no release of the reader")
	}
	reader.Status = heldBeforeRollout(gen)
	if err := cl.Update(ctx, reader); err != nil {
		t.Fatal(err)
	}
	promote := func(target *appv1alpha1.App, port int32) {
		t.Helper()
		target.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "r1", PrimaryPort: port, Ports: []int32{port}}
		if err := cl.Update(ctx, target); err != nil {
			t.Fatal(err)
		}
		if err := (&InitialServicePorts{Svc: svc}).tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when, search, surreal string, pending []string) {
		t.Helper()
		got := getApp(t, cl, "open-notebook")
		for key, want := range map[string]string{"SEARCH_ADDRESS": search, "SURREAL_ADDRESS": surreal} {
			if value, _ := envValue(got, key); value != want {
				t.Fatalf("%s: %s = %q, want %q", when, key, value, want)
			}
		}
		refs, err := appv1alpha1.PendingFirstPortsOf(got)
		if err != nil {
			t.Fatal(err)
		}
		var targets []string
		for _, ref := range refs {
			targets = append(targets, ref.Target)
		}
		if !slices.Equal(targets, pending) {
			t.Fatalf("%s: the reader still waits for the first ports of %v, want %v", when, targets, pending)
		}
		if len(st.deployCalls) != 0 {
			t.Fatalf("%s: the rewrite opened %+v, want it in the held release", when, st.deployCalls)
		}
		if stamped, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationReleaseGeneration); stamped != gen {
			t.Fatalf("%s: release stamp = %d, want the sync's release %d", when, stamped, gen)
		}
	}

	promote(search, appv1alpha1.DefaultPort)
	check("search promoted on 10000", searchSlug+":10000", surrealSlug+":10000", []string{surreal.Name})
	promote(surreal, 8000)
	check("surrealdb promoted on 8000", searchSlug+":10000", surrealSlug+":8000", nil)
}

// w22/m1225: two services that read each other's hostport wait for
// neither (acyclicServiceDeps drops the cycle's edges, w6/189), so no release
// is held for the rewrite: the reader gets the detected port in one
// config_change deploy, as before.
func TestAMutualHostportCycleGetsItsFirstPortInOneConfigChange(t *testing.T) {
	ctx := context.Background()
	st := &recordingStore{}
	svc, cl := newService(st, managedApp("api", "srv-api"))
	manifest := `
services:
  - name: api
    type: web
` + notebookImage + `    envVars:
      - key: DB_ADDRESS
        fromService: {type: pserv, name: surrealdb, property: hostport}
  - name: surrealdb
    type: pserv
    runtime: docker
    repo: https://github.com/render-examples/open-notebook-render
    envVars:
      - key: API_ADDRESS
        fromService: {type: web, name: api, property: hostport}
`
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	st.deployCalls = nil
	surreal, reader := getApp(t, cl, "surrealdb"), getApp(t, cl, "api")
	if waits := reader.WaitForServices(); len(waits) != 0 {
		t.Fatalf("api waits for %v inside a reference cycle, want no wait", waits)
	}
	gen, ok := appv1alpha1.GenerationAnnotation(reader, appv1alpha1.AnnotationReleaseGeneration)
	if !ok {
		t.Fatal("the sync requested no release of api")
	}
	reader.Status = appv1alpha1.AppStatus{ReleaseGeneration: gen, Phase: appv1alpha1.PhaseBuilding,
		BuildHold: &appv1alpha1.BuildHoldStatus{Generation: gen, Cause: appv1alpha1.BuildHoldDatastore}}
	if err := cl.Update(ctx, reader); err != nil {
		t.Fatal(err)
	}
	surreal.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Revision: "r1", PrimaryPort: 8000, Ports: []int32{8000}}
	if err := cl.Update(ctx, surreal); err != nil {
		t.Fatal(err)
	}
	if err := (&InitialServicePorts{Svc: svc}).tick(ctx); err != nil {
		t.Fatal(err)
	}
	slug := surreal.Spec.PlatformSubdomain(surreal.Name)
	if value, _ := envValue(getApp(t, cl, "api"), "DB_ADDRESS"); value != slug+":8000" {
		t.Fatalf("DB_ADDRESS = %q, want %s:8000", value, slug)
	}
	if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerConfigChange {
		t.Fatalf("the rewrite opened %+v, want one config_change deploy", st.deployCalls)
	}
}
