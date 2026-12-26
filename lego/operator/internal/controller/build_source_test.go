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

package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildSourceReconciler is a fake cluster holding app (and others), reconciled
// by the lifecycle fixture's reconciler.
func buildSourceReconciler(t *testing.T, app *appv1alpha1.App, others ...client.Object) (*AppReconciler, client.Client, types.NamespacedName) {
	t.Helper()
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(others, app)...).WithStatusSubresource(&appv1alpha1.App{}).Build()
	return wakeReconciler(cl, scheme), cl, types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
}

// carrierApp is the build source "src" in the fixture namespace, backed by
// image (or by a repo when image is empty).
func carrierApp(image string) *appv1alpha1.App {
	carrier := activeApp("tea-bsrc")
	carrier.Name = "src"
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	carrier.Spec.Tier, carrier.Spec.Expose = "", false
	carrier.Spec.Image = image
	if image == "" {
		carrier.Spec.Repo = "https://github.com/acme/mono"
	}
	return carrier
}

func workerLinkedTo(image string) *appv1alpha1.App {
	app := heldWorkerApp("tea-bsrc")
	app.Spec.Image = ""
	app.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "src", Image: image}
	return app
}

// workloadPod is the pod a service of type kind runs: its CronJob's or its
// Deployment's.
func workloadPod(t *testing.T, cl client.Client, nn types.NamespacedName, kind string) corev1.PodSpec {
	t.Helper()
	if kind == appv1alpha1.TypeCronJob {
		return cronJobOf(t, cl, nn).Spec.JobTemplate.Spec.Template.Spec
	}
	return deploymentTemplate(t, cl, nn).Spec
}

func deploymentImage(t *testing.T, cl client.Client, nn types.NamespacedName) string {
	t.Helper()
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), nn, &dep); err != nil {
		t.Fatalf("Deployment: %v", err)
	}
	return dep.Spec.Template.Spec.Containers[0].Image
}

// ADR097 §1: a carrier builds (here: names an image) and runs nothing — no
// Deployment, Service or Ingress — and its build is reported ready.
func TestBuildSourceCarrierRunsNothing(t *testing.T) {
	r, cl, nn := buildSourceReconciler(t, carrierApp("nginx:1"))
	reconcileTwice(t, r, nn)

	for _, obj := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}, &networkingv1.Ingress{}} {
		if err := cl.Get(context.Background(), nn, obj); !apierrors.IsNotFound(err) {
			t.Errorf("carrier has a %T (err %v)", obj, err)
		}
	}
	live := liveApp(t, cl, nn)
	ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
	if live.Status.Image != "nginx:1" || ready == nil || ready.Reason != "Built" || live.Status.ActiveRevision == "" || live.Status.URL != "" {
		t.Fatalf("carrier status = %+v, want its image recorded, Ready=Built, an active revision and no URL", live.Status)
	}
}

// A linked service with no selected build waits instead of building its own.
func TestLinkedServiceWaitsForABuild(t *testing.T) {
	r, cl, nn := buildSourceReconciler(t, workerLinkedTo(""))
	reconcileTwice(t, r, nn)
	if err := cl.Get(context.Background(), nn, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("a linked service with no build has a Deployment (err %v)", err)
	}
	ready := meta.FindStatusCondition(liveApp(t, cl, nn).Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Reason != "AwaitingBuildSource" {
		t.Fatalf("Ready = %+v, want AwaitingBuildSource", ready)
	}
}

// An image-backed source's image lives outside the platform registry: the
// linked service runs it as is.
func TestLinkedServiceRunsAnExternalImage(t *testing.T) {
	r, cl, nn := buildSourceReconciler(t, workerLinkedTo("docker.io/library/nginx:1.27"), carrierApp("docker.io/library/nginx:1.27"))
	reconcileTwice(t, r, nn)
	if got := deploymentImage(t, cl, nn); got != "docker.io/library/nginx:1.27" {
		t.Fatalf("Deployment image = %q", got)
	}
}

// ADR097 §4: a platform build is copied into the service's own repository
// under the same digest, and the service runs that copy; selecting another
// build is a new release.
func TestLinkedServiceDeploysACopyOfThePlatformBuild(t *testing.T) {
	reg := &linkRegistry{manifests: map[string]string{
		appIdentity(carrierApp("")).Repo() + "@" + digestA: `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`,
		appIdentity(carrierApp("")).Repo() + "@" + digestB: `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`,
	}}
	srv := httptest.NewServer(reg)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	carrier := carrierApp("")
	src := appIdentity(carrier).Repo()
	app := workerLinkedTo(host + "/" + src + ":gen-1@" + digestA)
	r, cl, nn := buildSourceReconciler(t, app, carrier)
	r.Registry = host
	reconcileTwice(t, r, nn)
	own := appIdentity(app).Repo()
	if got, want := deploymentImage(t, cl, nn), host+"/"+own+"@"+digestA; got != want {
		t.Fatalf("Deployment image = %q, want the copy %q", got, want)
	}
	copied, tagged := reg.holds(own+"@"+digestA), reg.holds(own+"@"+linkedBuildTagPrefix+strings.Repeat("a", 12))
	if !copied || !tagged {
		t.Fatalf("the build was not copied (%v) and tagged (%v) into %s", copied, tagged, own)
	}

	live := liveApp(t, cl, nn)
	live.Spec.BuildSource.Image = host + "/" + src + ":gen-2@" + digestB
	if err := cl.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	reconcileTwice(t, r, nn)
	if got, want := deploymentImage(t, cl, nn), host+"/"+own+"@"+digestB; got != want {
		t.Fatalf("after selecting the next build: Deployment image = %q, want %q", got, want)
	}
}

var digestCfg = "sha256:" + strings.Repeat("c", 64)

// linkRegistry is a registry a linked service's build is copied through: it
// serves manifests ("<repo>@<ref>") and blobs ("<repo>/blobs/<digest>"),
// accepts blob mounts and manifest pushes, and answers 401 to what deny names.
type linkRegistry struct {
	mu        sync.Mutex
	manifests map[string]string
	blobs     map[string]string
	deny      func(*http.Request) bool
	flaky     func(*http.Request) (int, bool)
}

func (g *linkRegistry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.flaky != nil {
		if status, ok := g.flaky(req); ok {
			w.WriteHeader(status)
			return
		}
	}
	path := strings.TrimPrefix(req.URL.Path, "/v2/")
	repo, ref, manifest := strings.Cut(path, "/manifests/")
	blob, isBlob := g.blobs[path]
	switch {
	case g.deny != nil && g.deny(req):
		w.WriteHeader(http.StatusUnauthorized)
	case strings.HasSuffix(path, "/blobs/uploads/"):
		w.WriteHeader(http.StatusCreated)
	case isBlob:
		_, _ = io.WriteString(w, blob)
	case manifest && req.Method == http.MethodPut:
		body, _ := io.ReadAll(req.Body)
		g.manifests[repo+"@"+ref] = string(body)
		w.WriteHeader(http.StatusCreated)
	case manifest && g.manifests[repo+"@"+ref] != "":
		_, _ = io.WriteString(w, g.manifests[repo+"@"+ref])
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (g *linkRegistry) holds(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.manifests[key]
	return ok
}

// A link is checked against its carrier before anything is copied with the
// builder's credential: an image outside the carrier's repository (another
// tenant's, say) or a name that is not a build source is refused.
func TestLinkedServiceRefusesAnImageOutsideItsBuildSource(t *testing.T) {
	carrier := carrierApp("")
	for name, tc := range map[string]struct {
		image  string
		others []client.Object
	}{
		"another repository": {"zot.test:5000/tea-other/secret@" + digestA, []client.Object{carrier}},
		"not a build source": {"zot.test:5000/" + appIdentity(carrier).Repo() + "@" + digestA, []client.Object{heldWorkerApp("tea-bsrc")}},
		"external mismatch":  {"docker.io/library/redis:7", []client.Object{carrierApp("docker.io/library/nginx:1.27")}},
		"unpinned":           {"zot.test:5000/" + appIdentity(carrier).Repo() + ":gen-1", []client.Object{carrier}},
	} {
		t.Run(name, func(t *testing.T) {
			app := workerLinkedTo(tc.image)
			if name == "not a build source" {
				tc.others[0].SetName("src")
			}
			r, cl, nn := buildSourceReconciler(t, app, tc.others...)
			r.Registry = "zot.test:5000"
			reconcileTwice(t, r, nn)
			if err := cl.Get(context.Background(), nn, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
				t.Fatalf("a refused link has a Deployment (err %v)", err)
			}
			if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseFailed {
				t.Fatalf("phase = %s, want Failed", live.Status.Phase)
			}
		})
	}
}

// A canceled build on a carrier that already built keeps its previous build
// current and still runs nothing.
func TestBuildSourceCanceledBuildRunsNothing(t *testing.T) {
	r, cl, nn := buildSourceReconciler(t, carrierApp("nginx:1"))
	reconcileTwice(t, r, nn)
	// The fake client does not bump metadata.generation, so settle the
	// canceled release directly over the carrier that already built.
	live := liveApp(t, cl, nn)
	live.Spec.Image = "nginx:2"
	if _, err := r.settleCanceledRelease(context.Background(), &live, 0); err != nil {
		t.Fatal(err)
	}
	for _, obj := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}} {
		if err := cl.Get(context.Background(), nn, obj); !apierrors.IsNotFound(err) {
			t.Errorf("canceled carrier has a %T (err %v)", obj, err)
		}
	}
	if got := liveApp(t, cl, nn).Status.Image; got != "nginx:1" {
		t.Fatalf("image after the canceled build = %q, want the previous build", got)
	}
}

// w2/m254 t016: a native git build source has no start command of its own
// (each linked service supplies one), and its build still dispatches instead
// of failing with "native runtime requires startCommand".
func TestNativeBuildSourceDispatchesWithoutAStartCommand(t *testing.T) {
	carrier := carrierApp("")
	carrier.Spec.Runtime, carrier.Spec.Builder = "node", "native"
	carrier.Spec.BuildCommand, carrier.Spec.StartCommand = "yarn", ""
	carrier.UID = "carrier-uid"
	r, cl, nn := buildSourceReconciler(t, carrier)
	reconcileTwice(t, r, nn)

	live := liveApp(t, cl, nn)
	for _, c := range live.Status.Conditions {
		if strings.Contains(c.Message, "requires startCommand") {
			t.Fatalf("carrier condition %s = %s: %s; a build source needs no start command", c.Type, c.Reason, c.Message)
		}
	}
	if live.Status.Phase == appv1alpha1.PhaseFailed {
		t.Fatalf("native carrier failed: %+v", live.Status.Conditions)
	}
}

// w2/m254 t017: a service linked to a native build source runs its start
// command as bash arguments to the image's entrypoint (native-init), and the
// recorded launch reads back the same way; otherwise it keeps the shell launch.
func TestServiceLinkedToANativeSourceStartsLikeANativeService(t *testing.T) {
	const start = "[[ -n $PORT ]] && npm start"
	app := projectionApp(func(a *appv1alpha1.App) {
		a.Spec = appv1alpha1.AppSpec{StartCommand: start, BuildSource: &appv1alpha1.BuildSourceLink{Name: "src", Image: "zot/src@sha256:a"}}
	})
	p := webParams()
	p.image, p.launch = "zot/web@sha256:a", launchNativeArgs
	c := appContainerOf(t, project(app, p))
	if want := []string{"/bin/bash", "-c", "[[ -n $$PORT ]] && npm start"}; len(c.Command) != 0 || !slices.Equal(c.Args, want) {
		t.Fatalf("container command %q args %q, want no command and args %q", c.Command, c.Args, want)
	}
	rec := m202Record(start, p.image, nil)
	rec.template.Spec.Containers[0].Args = c.Args
	if got := rec.launch(app); got != launchNativeArgs {
		t.Fatalf("recorded launch = %q, want %q", got, launchNativeArgs)
	}
	p.launch = launchUnknown
	if c := appContainerOf(t, project(app, p)); !slices.Equal(c.Command, shellCommand(start)) || len(c.Args) != 0 {
		t.Fatalf("shell launch: command %q args %q, want the shell override", c.Command, c.Args)
	}
}

// Native-args only for the carrier's current native build: a Docker source,
// an older digest, or a build made before the source switched to native keeps
// the shell launch, which runs on any image.
func TestLinkedToNativeSourceOnlyForTheCurrentNativeBuild(t *testing.T) {
	const current = "zot/src@sha256:new"
	native := carrierApp("")
	native.Spec.Runtime, native.Spec.Builder, native.Spec.BuildCommand = "node", "native", "yarn"
	native.Status.ArtifactImage, native.Status.ArtifactFingerprint = current, desiredAppReleaseIdentity(native.Spec).artifact
	switched := native.DeepCopy()
	switched.Name, switched.Status.ArtifactFingerprint = "switched", "built-as-docker"
	docker := carrierApp("")
	docker.Name, docker.Spec.Runtime = "dsrc", "docker"
	docker.Status.ArtifactImage, docker.Status.ArtifactFingerprint = current, desiredAppReleaseIdentity(docker.Spec).artifact
	linkedTo := func(name, image string) *appv1alpha1.App {
		a := workerLinkedTo(image)
		a.Spec.BuildSource.Name = name
		return a
	}
	r, _, _ := buildSourceReconciler(t, linkedTo("src", current), native, switched, docker)
	for name, tc := range map[string]struct {
		app  *appv1alpha1.App
		want bool
	}{
		"current native build":             {linkedTo("src", current), true},
		"an older digest":                  {linkedTo("src", "zot/src@sha256:old"), false},
		"built before switching to native": {linkedTo("switched", current), false},
		"a Docker source":                  {linkedTo("dsrc", current), false},
		"a missing source":                 {linkedTo("gone", current), false},
	} {
		if got := r.linkedToNativeSource(context.Background(), tc.app); got != tc.want {
			t.Errorf("%s: native-args = %v, want %v", name, got, tc.want)
		}
	}
}

// w2/m262 t004: a cron job linked to a native build source runs its command
// as bash arguments to the image's entrypoint, like a linked web service; any
// other launch keeps the shell Command.
func TestCronLinkedToANativeSourceRunsUnderItsEntrypoint(t *testing.T) {
	const command = "[[ -n $PORT ]] && node job.js"
	app := projectionApp(func(a *appv1alpha1.App) {
		a.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Command: command,
			BuildSource: &appv1alpha1.BuildSourceLink{Name: "src", Image: "zot/src@sha256:a"}}
	})
	c := (&AppReconciler{}).cronPodSpec(app, "zot/cron@sha256:a", 0, nil, launchNativeArgs, "").Spec.Containers[0]
	if want := []string{"/bin/bash", "-c", "[[ -n $$PORT ]] && node job.js"}; len(c.Command) != 0 || !slices.Equal(c.Args, want) {
		t.Fatalf("cron command %q args %q, want no command and args %q", c.Command, c.Args, want)
	}
	c = (&AppReconciler{}).cronPodSpec(app, "zot/cron@sha256:a", 0, nil, launchUnknown, "").Spec.Containers[0]
	if !slices.Equal(c.Command, shellCommand(command)) || len(c.Args) != 0 {
		t.Fatalf("shell launch: command %q args %q, want the shell Command", c.Command, c.Args)
	}
}

// w3/069: a Blueprint stores the dockerCommand of a service linked to a Docker
// or image build source as its StartCommand, a cron's included. The container
// runs it through the shell in place of the image's command.
func TestServiceLinkedToADockerSourceRunsItsDockerCommand(t *testing.T) {
	const command = "httpd -f -p 10000"
	link := &appv1alpha1.BuildSourceLink{Name: "src", Image: "docker.io/library/busybox:1.36.1"}
	web := projectionApp(func(a *appv1alpha1.App) {
		a.Spec = appv1alpha1.AppSpec{StartCommand: command, BuildSource: link}
	})
	p := webParams()
	p.image = link.Image
	if c := appContainerOf(t, project(web, p)); !slices.Equal(c.Command, shellCommand(command)) || len(c.Args) != 0 {
		t.Fatalf("web command %q args %q, want the shell override", c.Command, c.Args)
	}
	cron := projectionApp(func(a *appv1alpha1.App) {
		a.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, StartCommand: command, BuildSource: link}
	})
	c := (&AppReconciler{}).cronPodSpec(cron, link.Image, 0, nil, launchUnknown, "").Spec.Containers[0]
	if !slices.Equal(c.Command, shellCommand(command)) || len(c.Args) != 0 {
		t.Fatalf("cron command %q args %q, want the shell Command", c.Command, c.Args)
	}
}

// w9/m180: a web service linked to an image-backed source gets the carrier's
// image-port mode, so its network is read from the source's image — the
// image the service deploys — not refused for lacking an own build (the
// production failure "image port discovery requires this service's built
// image repository").
func TestLinkedServiceResolvesTheSourceImageNetwork(t *testing.T) {
	const image = "docker.io/library/nginx:1.27"
	app := workerLinkedTo(image)
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.PortMode = appv1alpha1.PortModeWebImageV1
	r, _, _ := buildSourceReconciler(t, app, carrierApp(image))
	r.Registry = "registry.test"
	r.HTTPClient = imageConfigRegistry(t, `"8080/tcp":{}`)

	_, port, err := r.resolveImageNetwork(t.Context(), app, image)
	if err != nil {
		t.Fatalf("resolve the linked image's network: %v", err)
	}
	if port != 8080 {
		t.Fatalf("primary port = %d, want the source image's 8080", port)
	}

	// Only the linked image itself reads as the source's: anything else a
	// linked service might be handed stays refused.
	if _, _, err := r.resolveImageNetwork(t.Context(), app, "docker.io/library/redis:7"); err == nil {
		t.Fatal("a linked service resolved an image that is not its source's")
	}
}

// w9/083: a private image-backed source's registry credential lives on the
// source; the linked service's pods name it so the kubelet can pull the
// source's image, next to the service's own pull secret and never twice.
func TestLinkedServicePullsAPrivateSourceImageWithTheSourceCredential(t *testing.T) {
	const image = "ghcr.io/acme/private:1"
	carrier := carrierApp(image)
	carrier.Spec.ExternalRegistryPullSecret = "src-registry"
	app := workerLinkedTo(image)
	r, cl, nn := buildSourceReconciler(t, app, carrier)
	reconcileTwice(t, r, nn)
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), nn, &dep); err != nil {
		t.Fatalf("Deployment: %v", err)
	}
	if got := dep.Spec.Template.Spec.ImagePullSecrets; len(got) != 1 || got[0].Name != "src-registry" {
		t.Fatalf("Deployment imagePullSecrets = %v, want the source's src-registry", got)
	}

	ctx := t.Context()
	own := workerLinkedTo(image)
	own.Spec.ExternalRegistryPullSecret = "src-registry"
	base := r.imagePullSecrets(own, image)
	if got := r.withLinkedSourcePullSecret(ctx, own, image, base); len(got) != 1 {
		t.Fatalf("the source's secret already named by the service was added twice: %v", got)
	}
	// Another image (not the source's) and an unlinked App get nothing extra.
	if got := r.withLinkedSourcePullSecret(ctx, app, "docker.io/library/redis:7", nil); len(got) != 0 {
		t.Fatalf("a non-source image got %v", got)
	}
	plain := heldWorkerApp("tea-bsrc")
	plain.Spec.ExternalRegistryPullSecret = "mine"
	if got, want := r.withLinkedSourcePullSecret(ctx, plain, plain.Spec.Image, r.imagePullSecrets(plain, plain.Spec.Image)), r.imagePullSecrets(plain, plain.Spec.Image); !localObjectReferencesEqual(got, want) {
		t.Fatalf("an unlinked App's pull secrets changed: %v, want %v", got, want)
	}
}

// The pods name the digest the operator pinned the source's tag to, not the
// tag the link holds, and still pull with the source's credential (w9/083: on
// production the pinned reference matched no source, so the pod had no pull
// secret and the registry refused it). The registry here serves only a read
// that carries that credential, whatever kind of service is linked.
func TestLinkedServicePullsThePinnedPrivateImageWithTheSourceCredential(t *testing.T) {
	const (
		image  = "registry.example.com/acme/private:v1"
		basic  = "Basic Ym90OnMzY3JldA==" // bot:s3cret
		secret = "src-registry"
	)
	open := imageConfigRegistry(t, `"8080/tcp":{}`)
	private := &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Authorization") != basic {
			return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{"Www-Authenticate": {`Basic realm="private"`}}, Body: http.NoBody}, nil
		}
		return open.Transport.RoundTrip(request)
	})}
	for name, mutate := range map[string]func(*appv1alpha1.App){
		"web service": func(app *appv1alpha1.App) {
			app.Spec.Type, app.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1
		},
		"background worker": func(*appv1alpha1.App) {},
		"cron job": func(app *appv1alpha1.App) {
			app.Spec.Type, app.Spec.Schedule = appv1alpha1.TypeCronJob, "0 0 * * *"
		},
	} {
		t.Run(name, func(t *testing.T) {
			carrier := carrierApp(image)
			carrier.Spec.ExternalRegistryPullSecret = secret
			app := workerLinkedTo(image)
			mutate(app)
			r, cl, nn := buildSourceReconciler(t, app, carrier, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: secret, Namespace: app.Namespace},
				Type:       corev1.SecretTypeDockerConfigJson,
				Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"registry.example.com":{"username":"bot","password":"s3cret"}}}`)},
			})
			r.Registry, r.HTTPClient = "registry.test", private
			reconcileTwice(t, r, nn)

			pod := workloadPod(t, cl, nn, app.Spec.Type)
			if got := pod.Containers[0].Image; !strings.HasPrefix(got, "registry.example.com/acme/private@sha256:") {
				t.Fatalf("pod image = %q, want the source's image pinned to its digest", got)
			}
			if got := pod.ImagePullSecrets; len(got) != 1 || got[0].Name != secret {
				t.Fatalf("pod imagePullSecrets = %v, want the source's %s", got, secret)
			}
		})
	}
}

// The source's credential reads and pulls every image of the source's
// repository for a service that has run no other (mayRunExternalImage):
// the tag, the digest it is pinned to, and the older digest a rollback selects.
// An image of another repository, and one left behind by a source that has
// moved to another repository, is not the source's.
func TestExternalImageCredentialsCoverTheSourceRepository(t *testing.T) {
	const image = "ghcr.io/acme/private:v2"
	for name, tc := range map[string]struct {
		source, image string
		want          bool
	}{
		"the tag":                  {image, image, true},
		"the pinned digest":        {image, "ghcr.io/acme/private@" + digestA, true},
		"an older tag":             {image, "ghcr.io/acme/private:v1", true},
		"another repository":       {image, "ghcr.io/acme/other@" + digestA, false},
		"the same path elsewhere":  {image, "quay.io/acme/private@" + digestA, false},
		"a source that moved":      {"quay.io/acme/moved:v1", image, false},
		"a source that builds git": {"", image, false},
	} {
		t.Run(name, func(t *testing.T) {
			app, carrier := workerLinkedTo(image), carrierApp(tc.source)
			r, _, _ := buildSourceReconciler(t, app, carrier)
			r.Registry = "registry.test"
			holder, external, err := r.externalImageCredentials(t.Context(), app, tc.image)
			if err != nil || external != tc.want || external && holder.Name != carrier.Name {
				t.Fatalf("external = %v (%v), want %v with the source's credential", external, err, tc.want)
			}
		})
	}
}

// A git-built source's image is a platform-registry digest the service runs
// from its own repository copy: no source credential applies, and a source
// that cannot be read leaves the service's own secrets for the kubelet to fail
// on visibly.
func TestLinkedSourcePullSecretSkipsPlatformBuildsAndMissingSources(t *testing.T) {
	carrier := carrierApp("")
	carrier.Spec.ExternalRegistryPullSecret = "src-registry"
	r, _, _ := buildSourceReconciler(t, workerLinkedTo(""), carrier)
	r.Registry = "registry.test"
	platform := "registry.test/tea-bsrc/src@sha256:" + strings.Repeat("a", 64)
	app := workerLinkedTo(platform)
	if got := r.withLinkedSourcePullSecret(t.Context(), app, platform, nil); len(got) != 0 {
		t.Fatalf("a platform build got the source's secret: %v", got)
	}
	orphan := workerLinkedTo("ghcr.io/acme/private:1")
	orphan.Spec.BuildSource.Name = "gone"
	base := []corev1.LocalObjectReference{{Name: "own"}}
	if got := r.withLinkedSourcePullSecret(t.Context(), orphan, "ghcr.io/acme/private:1", base); !localObjectReferencesEqual(got, base) {
		t.Fatalf("a missing source changed the pull secrets: %v", got)
	}
}

// w1/215: a web service linked to a git build source reads its image's port
// from its own repository in the pass that mints its per-App registry
// credential. While the registry has not loaded that credential, the first
// deploy waits and re-probes it shortly, instead of failing with "image
// registry credential is not active yet"; once it is active, the deploy goes
// live.
func TestLinkedServiceFirstDeployWaitsForItsRegistryCredential(t *testing.T) {
	config := `{"architecture":"amd64","os":"linux","config":{"ExposedPorts":{"3000/tcp":{}}}}`
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(config)))
	manifest := fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q},"layers":[]}`, configDigest)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(manifest)))

	carrier := carrierApp("")
	app := activeApp("tea-bsrc")
	app.Spec.Image = ""
	app.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
	src, own, user := appIdentity(carrier).Repo(), appIdentity(app).Repo(), appIdentity(app).ZotUsername()

	var active atomic.Bool
	srv := httptest.NewServer(&linkRegistry{
		manifests: map[string]string{src + "@" + digest: manifest},
		blobs:     map[string]string{own + "/blobs/" + configDigest: config},
		deny: func(req *http.Request) bool { // zot has not loaded the credential yet
			name, _, ok := req.BasicAuth()
			return ok && name == user && !active.Load()
		},
	})
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	app.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "src", Image: host + "/" + src + ":gen-1@" + digest}

	htpasswd := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "zot-htpasswd", Namespace: "zot"}, Data: map[string][]byte{"htpasswd": {}}}
	r, cl, nn := buildSourceReconciler(t, app, carrier, htpasswd)
	r.Registry, r.HTTPClient = host, srv.Client()
	r.PerAppRegistry = &registry.Creds{
		Client: cl, ZotNamespace: "zot", HTPasswdName: "zot-htpasswd", ConfigName: "zot-config",
		Registry: host, HTTPClient: srv.Client(), ActivationGrace: time.Hour,
	}

	var res reconcile.Result
	for range 3 {
		var err error
		if res, err = r.Reconcile(t.Context(), reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
	waiting := liveApp(t, cl, nn)
	if waiting.Status.Phase != appv1alpha1.PhaseDeploying || waiting.Status.RegistryWait == nil {
		t.Fatalf("phase %q registryWait %+v (Ready %+v), want a bounded Deploying wait for the credential",
			waiting.Status.Phase, waiting.Status.RegistryWait, meta.FindStatusCondition(waiting.Status.Conditions, appv1alpha1.ConditionReady))
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > registryCredsPendingRequeue {
		t.Fatalf("requeue %v, want the credential re-probed within %v", res.RequeueAfter, registryCredsPendingRequeue)
	}
	if err := cl.Get(t.Context(), nn, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("a Deployment rolled before the credential was active (err %v)", err)
	}

	active.Store(true)
	reconcileTwice(t, r, nn)
	if got, want := deploymentImage(t, cl, nn), host+"/"+own+"@"+digest; got != want {
		t.Fatalf("Deployment image = %q, want the copy %q", got, want)
	}
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision == "" || live.Status.RegistryWait != nil {
		t.Fatalf("phase %q activeRevision %q registryWait %+v, want the first deploy live", live.Status.Phase, live.Status.ActiveRevision, live.Status.RegistryWait)
	}
}

// A registry answer a later copy may not repeat (429, 5xx) holds a linked
// service's deploy open, bounded by the rollout budget — the same contract
// every sibling metadata read honors (registryWaitExpired/imageRegistryWait)
// — instead of failing the release before anything was dispatched.
func TestLinkedServiceCopyWaitsOnATransientRegistry(t *testing.T) {
	for name, tc := range map[string]struct{ status int }{
		"throttled":    {http.StatusTooManyRequests},
		"server error": {http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			var attempts atomic.Int64
			var failing atomic.Bool
			failing.Store(true)
			reg := &linkRegistry{
				manifests: map[string]string{
					appIdentity(carrierApp("")).Repo() + "@" + digestA: `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`,
				},
				flaky: func(*http.Request) (int, bool) {
					if !failing.Load() {
						return 0, false
					}
					attempts.Add(1)
					return tc.status, true
				},
			}
			srv := httptest.NewServer(reg)
			defer srv.Close()
			host := strings.TrimPrefix(srv.URL, "http://")

			carrier := carrierApp("")
			src := appIdentity(carrier).Repo()
			app := workerLinkedTo(host + "/" + src + ":gen-1@" + digestA)
			r, cl, nn := buildSourceReconciler(t, app, carrier)
			r.Registry = host

			var res reconcile.Result
			for range 3 {
				var err error
				if res, err = r.Reconcile(t.Context(), reconcile.Request{NamespacedName: nn}); err != nil {
					t.Fatalf("reconcile: %v", err)
				}
			}
			if attempts.Load() == 0 {
				t.Fatal("the copy never met the failing registry")
			}
			waiting := liveApp(t, cl, nn)
			if waiting.Status.Phase != appv1alpha1.PhaseDeploying || waiting.Status.RegistryWait == nil {
				t.Fatalf("phase %q registryWait %+v, want a bounded Deploying wait, not a failed release",
					waiting.Status.Phase, waiting.Status.RegistryWait)
			}
			if res.RequeueAfter <= 0 {
				t.Fatalf("requeue %v, want the registry re-probed", res.RequeueAfter)
			}
			if err := cl.Get(t.Context(), nn, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
				t.Fatalf("a Deployment rolled while the copy kept failing (err %v)", err)
			}

			failing.Store(false)
			reconcileTwice(t, r, nn)
			own := appIdentity(app).Repo()
			if got, want := deploymentImage(t, cl, nn), host+"/"+own+"@"+digestA; got != want {
				t.Fatalf("Deployment image = %q, want the copy %q", got, want)
			}
		})
	}
}

// A definitive refusal of the copy (the carrier's build is gone, or the
// registry refuses the credential) fails the release at once, with no wait
// recorded: no later copy repeats a different answer.
func TestLinkedServiceCopyRefusalFailsFast(t *testing.T) {
	for name, tc := range map[string]struct {
		manifests map[string]string
		deny      func(*http.Request) bool
	}{
		"unknown build": {manifests: map[string]string{}},
		"denied credential": {
			manifests: map[string]string{
				appIdentity(carrierApp("")).Repo() + "@" + digestA: `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`,
			},
			deny: func(*http.Request) bool { return true },
		},
	} {
		t.Run(name, func(t *testing.T) {
			reg := &linkRegistry{manifests: tc.manifests, deny: tc.deny}
			srv := httptest.NewServer(reg)
			defer srv.Close()
			host := strings.TrimPrefix(srv.URL, "http://")

			carrier := carrierApp("")
			src := appIdentity(carrier).Repo()
			app := workerLinkedTo(host + "/" + src + ":gen-1@" + digestA)
			r, cl, nn := buildSourceReconciler(t, app, carrier)
			r.Registry = host

			reconcileTwice(t, r, nn)
			live := liveApp(t, cl, nn)
			if live.Status.Phase != appv1alpha1.PhaseFailed {
				t.Fatalf("phase = %s, want Failed", live.Status.Phase)
			}
			if live.Status.RegistryWait != nil {
				t.Fatalf("registryWait = %+v, want no wait on a refusal", live.Status.RegistryWait)
			}
			if err := cl.Get(context.Background(), nn, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
				t.Fatalf("a refused copy has a Deployment (err %v)", err)
			}
		})
	}
}

// w36/m834 t001: defense in depth in the operator — when a build-source-linked
// worker carries spec.releaseConfig.image, foreign external images, other
// platform repositories, and unpinned platform tags are refused before
// dispatch, while Rollback/Restart to the App's own copied digest or the
// image-backed build source's repository still succeed.
func TestLinkedServiceSelectedReleaseImageVerification(t *testing.T) {
	const registryHost = "zot.test:5000"
	linkedWithReleaseConfig := func(linkImage, selectedImage string) *appv1alpha1.App {
		app := workerLinkedTo(linkImage)
		app.Generation = 2
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{
			Generation: 2,
			Image:      selectedImage,
		}
		return app
	}

	ownRepo := appIdentity(workerLinkedTo("")).Repo()
	carrierGit := carrierApp("")
	carrierImg := carrierApp("docker.io/library/nginx:1.27")

	for name, tc := range map[string]struct {
		carrier       *appv1alpha1.App
		linkImage     string
		selectedImage string
		wantAllowed   bool
	}{
		"foreign external on image source": {
			carrier: carrierImg, linkImage: "docker.io/library/nginx:1.27",
			selectedImage: "traefik/whoami:v1.10", wantAllowed: false,
		},
		"foreign external on git source": {
			carrier: carrierGit, linkImage: registryHost + "/" + appIdentity(carrierGit).Repo() + "@" + digestA,
			selectedImage: "traefik/whoami:v1.10", wantAllowed: false,
		},
		"other tenant platform repo": {
			carrier: carrierGit, linkImage: registryHost + "/" + appIdentity(carrierGit).Repo() + "@" + digestA,
			selectedImage: registryHost + "/tea-other/secret@" + digestA, wantAllowed: false,
		},
		"unpinned own platform repo": {
			carrier: carrierGit, linkImage: registryHost + "/" + appIdentity(carrierGit).Repo() + "@" + digestA,
			selectedImage: registryHost + "/" + ownRepo + ":latest", wantAllowed: false,
		},
		"own copied digest rollback or restart": {
			carrier: carrierGit, linkImage: registryHost + "/" + appIdentity(carrierGit).Repo() + "@" + digestB,
			selectedImage: registryHost + "/" + ownRepo + "@" + digestA, wantAllowed: true,
		},
		"same external image repo tag rollback": {
			carrier: carrierImg, linkImage: "docker.io/library/nginx:1.27",
			selectedImage: "nginx:1.26", wantAllowed: true,
		},
		"same external image repo digest restart": {
			carrier: carrierImg, linkImage: "docker.io/library/nginx:1.27",
			selectedImage: "docker.io/library/nginx@" + digestA, wantAllowed: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := linkedWithReleaseConfig(tc.linkImage, tc.selectedImage)
			r, cl, nn := buildSourceReconciler(t, app, tc.carrier)
			r.Registry = registryHost
			reconcileTwice(t, r, nn)

			live := liveApp(t, cl, nn)
			var dep appsv1.Deployment
			err := cl.Get(context.Background(), nn, &dep)
			if tc.wantAllowed {
				if err != nil {
					t.Fatalf("allowed selected release has no Deployment: %v (phase=%s conditions=%+v)", err, live.Status.Phase, live.Status.Conditions)
				}
				if got := dep.Spec.Template.Spec.Containers[0].Image; got != tc.selectedImage {
					t.Fatalf("Deployment image = %q, want %q", got, tc.selectedImage)
				}
				return
			}
			if !apierrors.IsNotFound(err) {
				t.Fatalf("refused selected release created a Deployment (err %v)", err)
			}
			if live.Status.Phase != appv1alpha1.PhaseFailed {
				t.Fatalf("phase = %s, want Failed", live.Status.Phase)
			}
		})
	}
}

// w36/m834 t002: adopting a build-source-linked release records its adopted
// release snapshot (adoptedSpec), and an overlapping rolling write while that
// release is still Deploying queues in status.pendingReleaseGeneration instead
// of superseding the in-flight Deployment.
func TestLinkedServiceRecordsAdoptedReleaseAndQueuesOverlappingDeploy(t *testing.T) {
	const image = "docker.io/library/nginx:1.27"
	carrier := carrierApp(image)
	app := workerLinkedTo(image)
	app.Generation = 1
	app.Spec.StartCommand = "serve-v1"
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}

	r, cl, nn := buildSourceReconciler(t, app, carrier)
	reconcileTwice(t, r, nn)

	adopted := liveApp(t, cl, nn)
	if adopted.Status.Phase != appv1alpha1.PhaseDeploying || adopted.Status.ReleaseGeneration != 1 {
		t.Fatalf("adopted status = phase %s releaseGen %d, want Deploying gen 1", adopted.Status.Phase, adopted.Status.ReleaseGeneration)
	}
	var rec corev1.Secret
	if err := cl.Get(context.Background(), types.NamespacedName{
		Namespace: adopted.Namespace,
		Name:      appv1alpha1.ReleaseRecordName(adopted.Name, 1),
	}, &rec); err != nil {
		t.Fatalf("recordAdoptedRelease did not write release record Secret: %v", err)
	}
	if len(rec.Data[appv1alpha1.ReleaseRecordAdoptedSpecKey]) == 0 {
		t.Fatalf("release record Secret missing %s", appv1alpha1.ReleaseRecordAdoptedSpecKey)
	}

	// While generation 1 is still Deploying, a newer rolling write arrives.
	adopted.Generation = 2
	adopted.Spec.StartCommand = "serve-v2"
	adopted.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "2"
	if err := cl.Update(context.Background(), &adopted); err != nil {
		t.Fatal(err)
	}
	reconcileTwice(t, r, nn)

	pinned := liveApp(t, cl, nn)
	if pinned.Status.ReleaseGeneration != 1 || pinned.Status.PendingReleaseGeneration != 2 {
		t.Fatalf("overlapping write: releaseGen=%d pendingGen=%d, want 1 pinned with 2 pending",
			pinned.Status.ReleaseGeneration, pinned.Status.PendingReleaseGeneration)
	}
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), nn, &dep); err != nil {
		t.Fatal(err)
	}
	if cmd := strings.Join(dep.Spec.Template.Spec.Containers[0].Command, " "); !strings.Contains(cmd, "serve-v1") {
		t.Fatalf("Deployment command = %q, want in-flight serve-v1 preserved under Wait", cmd)
	}
}

// w36/m834 t002 + w22/m787: a build-source-linked deploy stamped before a
// save-only update runs on its requested spec across pass 1 (adoption) and
// pass 2 (PhaseDeploying), keeping the newer saved startCommand held until
// the next deploy.
func TestLinkedServiceRequestedReleaseSurvivesHeldSaveAcrossPasses(t *testing.T) {
	const image = "docker.io/library/nginx:1.27"
	carrier := carrierApp(image)
	app := workerLinkedTo(image)
	app.Generation = 1
	app.Spec.StartCommand = "serve-v1"
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}

	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(carrier, app).WithStatusSubresource(&appv1alpha1.App{}).
		WithInterceptorFuncs(interceptor.Funcs{Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if dep, ok := obj.(*appsv1.Deployment); ok {
				dep.Generation++
			}
			return c.Update(ctx, obj, opts...)
		}}).Build()
	r := wakeReconciler(cl, scheme)
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	reconcileTwice(t, r, nn)
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)

	live := liveApp(t, cl, nn)
	if live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision != "rev-1" {
		t.Fatalf("precondition: phase=%s activeRevision=%q", live.Status.Phase, live.Status.ActiveRevision)
	}

	// Deploy 2 was requested with "serve-v2", then a save-only update changed
	// the saved spec to "serve-v3" (PendingSourceGeneration=3) before the
	// operator adopted generation 2.
	requestedSpec := live.Spec.DeepCopy()
	requestedSpec.StartCommand = "serve-v2"
	live.Generation = 3
	live.Spec.StartCommand = "serve-v3"
	live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "2"
	live.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "3"
	if err := appv1alpha1.SetRequestedRelease(&live, 2, *requestedSpec); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}

	// Pass 1 (adoption) rolls the Deployment to requested "serve-v2" without
	// leaking held save "serve-v3" and stays Deploying while the new template
	// rolls out.
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("pass 1 reconcile: %v", err)
	}
	mid1 := liveApp(t, cl, nn)
	if mid1.Status.ReleaseGeneration != 2 || mid1.Status.Phase != appv1alpha1.PhaseDeploying {
		t.Fatalf("after pass 1: phase=%s releaseGen=%d, want Deploying gen 2", mid1.Status.Phase, mid1.Status.ReleaseGeneration)
	}
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), nn, &dep); err != nil {
		t.Fatal(err)
	}
	if cmd := strings.Join(dep.Spec.Template.Spec.Containers[0].Command, " "); !strings.Contains(cmd, "serve-v2") || strings.Contains(cmd, "serve-v3") {
		t.Fatalf("pass 1 Deployment command = %q, want requested serve-v2 and not held save serve-v3", cmd)
	}
	// Pass 2 (in-flight PhaseDeploying): the adopted view must keep holding
	// "serve-v2" and never leak "serve-v3".
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("pass 2 reconcile: %v", err)
	}
	mid2 := liveApp(t, cl, nn)
	if mid2.Status.ReleaseGeneration != 2 || mid2.Status.Phase != appv1alpha1.PhaseDeploying {
		t.Fatalf("after pass 2: phase=%s releaseGen=%d, want Deploying gen 2", mid2.Status.Phase, mid2.Status.ReleaseGeneration)
	}
	if err := cl.Get(context.Background(), nn, &dep); err != nil {
		t.Fatal(err)
	}
	if cmd := strings.Join(dep.Spec.Template.Spec.Containers[0].Command, " "); !strings.Contains(cmd, "serve-v2") || strings.Contains(cmd, "serve-v3") {
		t.Fatalf("pass 2 Deployment command = %q, want requested serve-v2 and not held save serve-v3", cmd)
	}
}

// linkedDeploys drives a service linked to a build source through its deploys
// and reads what the saved-configuration status says after each.
type linkedDeploys struct {
	r  *AppReconciler
	cl client.Client
	nn types.NamespacedName
}

// release requests the deploy change describes, as generation, and serves it.
func (d linkedDeploys) release(t *testing.T, generation int64, change func(*appv1alpha1.App)) {
	t.Helper()
	updateApp(t, d.cl, d.nn, func(a *appv1alpha1.App) {
		a.Generation = generation
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(generation, 10)
		a.Spec.RestartedAt = fmt.Sprintf("2026-12-24T00:00:%02dZ", generation)
		a.Spec.ReleaseConfig = nil
		change(a)
	})
	d.serve(t, generation)
}

func (d linkedDeploys) serve(t *testing.T, generation int64) {
	t.Helper()
	reconcileTwice(t, d.r, d.nn)
	if liveApp(t, d.cl, d.nn).Spec.Type != appv1alpha1.TypeCronJob {
		setDeploymentStatus(t, d.cl, d.nn, statusRolledOut)
		reconcileTwice(t, d.r, d.nn)
	}
	if live := liveApp(t, d.cl, d.nn); live.Status.ActiveRevision != fmt.Sprintf("rev-%d", generation) {
		t.Fatalf("deploy %d never went live: phase %s, active %q, conditions %+v", generation, live.Status.Phase, live.Status.ActiveRevision, live.Status.Conditions)
	}
}

// rerun is the selection a Restart or a rollback of generation writes.
func (d linkedDeploys) rerun(t *testing.T, generation, target int64, image string, restart bool) {
	t.Helper()
	d.release(t, generation, func(a *appv1alpha1.App) {
		a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{
			Generation: generation, SourceGeneration: target, Image: image, PreserveGroupValues: restart,
		}
	})
}

// wants reads the status; an empty reason wants no flag.
func (d linkedDeploys) wants(t *testing.T, after, reason string) {
	t.Helper()
	if _, err := d.r.reconcileSavedConfigurationStatus(t.Context(), reconcile.Request{NamespacedName: d.nn}); err != nil {
		t.Fatal(err)
	}
	if got := liveApp(t, d.cl, d.nn).Status; got.UndeployedChanges != (reason != "") || got.UndeployedChangesReason != reason {
		t.Fatalf("after %s: undeployedChanges = %v (%q), want reason %q", after, got.UndeployedChanges, got.UndeployedChangesReason, reason)
	}
}

// w34-routine/596: a service linked to a build source has no spec.image, so
// its served image was compared with "" and every deploy read as undeployed.
// The saved image is the build the link selects, which a Git source's service
// runs from its own repository and an image source's runs as the digest its
// tag resolved to.
func TestLinkedServiceReadsUndeployedOnlyWhenItsBuildDiffers(t *testing.T) {
	src := appIdentity(carrierApp("")).Repo()
	manifest := `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`
	srv := httptest.NewServer(&linkRegistry{manifests: map[string]string{src + "@" + digestA: manifest, src + "@" + digestB: manifest}})
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	git := [2]string{host + "/" + src + ":gen-1@" + digestA, host + "/" + src + ":gen-2@" + digestB}
	tag := [2]string{"docker.io/traefik/whoami:v1.10", "docker.io/traefik/whoami:v1.11"}
	for _, tc := range []struct {
		name, kind, portMode string
		builds               [2]string
	}{
		{"worker on a Git source", appv1alpha1.TypeBackgroundWorker, "", git},
		{"cron job on a Git source", appv1alpha1.TypeCronJob, "", git},
		{"web service on an image source", appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageConfiguredV1, tag},
		{"private service on an image source", appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageV1, tag},
		{"worker on an image source", appv1alpha1.TypeBackgroundWorker, "", tag},
		{"cron job on an image source", appv1alpha1.TypeCronJob, "", tag},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := workerLinkedTo(tc.builds[0])
			app.Generation = 1
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
			app.Spec.Type, app.Spec.PortMode = tc.kind, tc.portMode
			if tc.kind == appv1alpha1.TypeCronJob {
				app.Spec.Schedule = "0 0 1 1 *"
			}
			external := tc.builds == tag
			carrier := carrierApp("")
			if external {
				carrier = carrierApp(tc.builds[0])
			}
			r, cl, nn := buildSourceReconciler(t, app, carrier)
			r.Registry = host
			if external {
				r.HTTPClient = imageConfigRegistry(t, `"8080/tcp":{}`)
			}
			d := linkedDeploys{r, cl, nn}

			d.serve(t, 1)
			first := liveApp(t, cl, nn).Status.Image
			if first == tc.builds[0] {
				t.Fatalf("the service runs its link's reference %s as written: the fixture proves nothing", first)
			}
			d.wants(t, "the first deploy", "")
			d.release(t, 2, func(*appv1alpha1.App) {})
			d.wants(t, "a redeploy", "")
			d.rerun(t, 3, 2, first, true)
			d.wants(t, "a Restart", "")
			d.release(t, 4, func(*appv1alpha1.App) {})

			// The source builds again and the link moves to it, saved only.
			if external {
				updateApp(t, cl, types.NamespacedName{Namespace: nn.Namespace, Name: carrier.Name}, func(a *appv1alpha1.App) { a.Spec.Image = tc.builds[1] })
			}
			updateApp(t, cl, nn, func(a *appv1alpha1.App) {
				a.Generation = 5
				a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "5"
				a.Spec.BuildSource.Image = tc.builds[1]
			})
			reconcileTwice(t, r, nn)
			d.wants(t, "a link saved without a deploy", appv1alpha1.UndeployedReasonSaved)

			// An environment "Save and deploy" reruns the served build, so the
			// link still waits, and nothing overrode the image.
			d.release(t, 6, func(a *appv1alpha1.App) {
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, Image: first}
			})
			d.wants(t, "a rerun of the served build", appv1alpha1.UndeployedReasonSaved)

			d.release(t, 7, func(*appv1alpha1.App) {})
			d.wants(t, "deploying the link", "")
			d.rerun(t, 8, 1, first, false)
			d.wants(t, "a rollback to the older build", appv1alpha1.UndeployedReasonHistoricalRelease)
		})
	}
}

// w34-routine/643: which build a linked service runs once a rollback has left
// its link on the build it undid. A settings change selects the build the
// rollback runs, as bex-api writes it (rollout keepSelectedImage), and runs it
// with the new setting: behind a rollback still rolling out only once that has
// gone live, and again for the next change. A Blueprint sync, like any deploy
// that restamps the release, runs the link's build. After a rollback that never
// went live the selection is what keeps the serving build: with none, the
// change would run the build the rollback failed on.
func TestLinkedServiceBuildAfterARollback(t *testing.T) {
	src := appIdentity(carrierApp("")).Repo()
	manifest := `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`
	srv := httptest.NewServer(&linkRegistry{manifests: map[string]string{src + "@" + digestA: manifest, src + "@" + digestB: manifest}})
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	images := newMovableTagRegistry()
	images.push("v1", "first")
	images.push("v2", "second")

	for _, tc := range []struct {
		name, kind, portMode string
		builds               [2]string
	}{
		{"worker on a Git source", appv1alpha1.TypeBackgroundWorker, "", [2]string{host + "/" + src + ":gen-1@" + digestA, host + "/" + src + ":gen-2@" + digestB}},
		{"web service on an image source", appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageConfiguredV1, [2]string{"ghcr.io/acme/web:v1", "ghcr.io/acme/web:v2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := workerLinkedTo(tc.builds[0])
			app.Generation = 1
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
			app.Spec.Type, app.Spec.PortMode = tc.kind, tc.portMode
			carrier := carrierApp("")
			if tc.kind == appv1alpha1.TypeWebService {
				carrier = carrierApp(tc.builds[1])
			}
			r, cl, nn := buildSourceReconciler(t, app, carrier)
			r.Registry = host
			if tc.kind == appv1alpha1.TypeWebService {
				r.HTTPClient = images.client()
			}
			d := linkedDeploys{r, cl, nn}
			// request writes the release change describes, without serving it.
			request := func(generation int64, change func(*appv1alpha1.App)) {
				t.Helper()
				updateApp(t, cl, nn, func(a *appv1alpha1.App) {
					a.Generation = generation
					a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(generation, 10)
					change(a)
				})
			}
			rollback := func(generation int64, image string) {
				t.Helper()
				request(generation, func(a *appv1alpha1.App) {
					a.Spec.RestartedAt = fmt.Sprintf("2026-12-24T00:00:%02dZ", generation)
					a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: generation, SourceGeneration: 1, Image: image}
				})
				rolling := statusRollingSlowly(2, 2, 1)
				setDeploymentStatus(t, cl, nn, rolling)
				reconcileTwice(t, r, nn)
				setDeploymentStatus(t, cl, nn, rolling)
			}
			command := func(generation int64) string { return fmt.Sprintf("serve-%d", generation) }
			setting := func(generation int64, selected string) {
				t.Helper()
				request(generation, func(a *appv1alpha1.App) {
					a.Spec.StartCommand = command(generation)
					a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: generation, Image: selected}
				})
			}
			runs := func(after, image, command string) {
				t.Helper()
				c := workloadPod(t, cl, nn, tc.kind).Containers[0]
				if c.Image != image || strings.Contains(strings.Join(c.Command, " "), "serve-") != (command != "") || !strings.Contains(strings.Join(c.Command, " "), command) {
					t.Fatalf("after %s the pods run %q on %s, want %q on %s", after, c.Command, c.Image, command, image)
				}
			}

			d.serve(t, 1)
			first := workloadPod(t, cl, nn, tc.kind).Containers[0].Image
			d.release(t, 2, func(a *appv1alpha1.App) { a.Spec.BuildSource.Image = tc.builds[1] })
			second := workloadPod(t, cl, nn, tc.kind).Containers[0].Image
			if first == second {
				t.Fatalf("both builds run %s: the fixture proves nothing", first)
			}

			rollback(3, first)
			setting(4, first)
			reconcileTwice(t, r, nn)
			runs("a settings change behind the rollback", first, "")
			if live := liveApp(t, cl, nn).Status; live.ReleaseGeneration != 3 || live.PendingReleaseGeneration != 4 {
				t.Fatalf("release %d in flight with %d pending, want the rollback with the settings change behind it", live.ReleaseGeneration, live.PendingReleaseGeneration)
			}
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			d.serve(t, 4)
			runs("the settings change", first, command(4))
			setting(5, first)
			d.serve(t, 5)
			runs("a second settings change", first, command(5))

			request(6, func(a *appv1alpha1.App) { a.Spec.RestartedAt = "2026-12-24T00:00:06Z" })
			d.serve(t, 6)
			runs("a Blueprint sync", second, command(5))

			rollback(7, first)
			startRolloutAt(t, cl, nn, pastReleaseWindow())
			reconcileTwice(t, r, nn)
			if live := liveApp(t, cl, nn).Status; live.ActiveRevision != "rev-6" || live.ArtifactImage != first {
				t.Fatalf("the rollback left %s serving with artifact %s, want it failed over rev-6", live.ActiveRevision, live.ArtifactImage)
			}
			setting(8, second)
			d.serve(t, 8)
			runs("a settings change after a failed rollback", second, command(8))
		})
	}
}

// A settings change of a prebuilt image behind an imageUrl deploy selects that
// deploy's image, and waits for it to go live as Render's Wait has it
// (w34-routine/643). A newer selection of another image still replaces it.
func TestSettingsChangeWaitsForTheImageOverrideItKeeps(t *testing.T) {
	const override = "docker.io/library/busybox:1.37"
	for _, tc := range []struct {
		name, selected string
		release        int64
	}{
		{"the override's image", override, 2},
		{"another image", "docker.io/library/busybox:1.38", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := heldWorkerApp("tea-bsrc")
			app.Generation = 1
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
			r, cl, nn := buildSourceReconciler(t, app)
			linkedDeploys{r, cl, nn}.serve(t, 1)
			setDeploymentStatus(t, cl, nn, statusRollingSlowly(2, 2, 1))
			for i, image := range []string{override, tc.selected} {
				generation := int64(i + 2)
				updateApp(t, cl, nn, func(a *appv1alpha1.App) {
					a.Generation = generation
					a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(generation, 10)
					a.Spec.StartCommand = fmt.Sprintf("serve-%d", generation)
					a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: generation, Image: image}
				})
				reconcileTwice(t, r, nn)
				setDeploymentStatus(t, cl, nn, statusRollingSlowly(2, 2, 1))
			}
			if got := liveApp(t, cl, nn).Status; got.ReleaseGeneration != tc.release || got.ActiveRevision != "rev-1" {
				t.Fatalf("release %d in flight over %s, want release %d over rev-1", got.ReleaseGeneration, got.ActiveRevision, tc.release)
			}
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			linkedDeploys{r, cl, nn}.serve(t, 3)
			if got := deploymentImage(t, cl, nn); got != tc.selected {
				t.Fatalf("the settings change runs %s, want %s", got, tc.selected)
			}
		})
	}
}

// w34-routine/616: an owner who moved a source to another image could deploy
// no linked service again: the operator admitted only the source's image as
// written, and a deploy named the one before. An edit reaches a service with
// its next deploy. Until then the service runs on untouched, its settings
// changes and Restarts still go live on the image it has, and after it a
// rollback still returns to that image with the credential it had, whichever
// repository or credential the source moved to.
func TestLinkedServiceAcrossAnEditOfItsSourceImage(t *testing.T) {
	const first = "ghcr.io/acme/web:v1"
	pullSecret := func(credential string) string {
		return appv1alpha1.ExternalRegistryPullSecretName("src", credential)
	}
	secretA, secretB := pullSecret("rgc-aaaaaaaaaaaaaaaaaaaa"), pullSecret("rgc-bbbbbbbbbbbbbbbbbbbb")
	images := newMovableTagRegistry()
	images.push("v1", "first")
	images.push("v2", "second")
	login := func(name, image string) *corev1.Secret {
		host, _, _ := strings.Cut(image, "/")
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: carrierApp(first).Namespace, Name: name},
			Data:       map[string][]byte{corev1.DockerConfigJsonKey: fmt.Appendf(nil, `{"auths":{%q:{"username":"bot","password":"s3cret"}}}`, host)},
		}
	}
	for edit, tc := range map[string]struct{ image, secret string }{
		"another tag":                     {"ghcr.io/acme/web:v2", secretA},
		"another tag and credential":      {"ghcr.io/acme/web:v2", secretB},
		"another repository":              {"ghcr.io/acme/next:v2", secretA},
		"another registry and credential": {"quay.io/acme/web:v2", secretB},
		"another registry, now public":    {"quay.io/acme/web:v2", ""},
	} {
		for kind, portMode := range map[string]string{
			appv1alpha1.TypeWebService:       appv1alpha1.PortModeWebImageConfiguredV1,
			appv1alpha1.TypePrivateService:   appv1alpha1.PortModeImageV1,
			appv1alpha1.TypeBackgroundWorker: "",
			appv1alpha1.TypeCronJob:          "",
		} {
			t.Run(edit+"/"+kind, func(t *testing.T) {
				app := workerLinkedTo(first)
				app.Generation = 1
				app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
				app.Spec.Type, app.Spec.PortMode = kind, portMode
				if kind == appv1alpha1.TypeCronJob {
					app.Spec.Schedule = "0 0 1 1 *"
				}
				carrier := carrierApp(first)
				carrier.Spec.ExternalRegistryPullSecret = secretA
				source := types.NamespacedName{Namespace: carrier.Namespace, Name: carrier.Name}
				r, cl, nn := buildSourceReconciler(t, app, carrier, login(secretA, first), login(secretB, tc.image))
				// ghcr.io serves nobody anonymously, and quay.io only when the
				// source moved there without a credential.
				open := images.client()
				r.Registry, r.HTTPClient = "zot.test:5000", &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
					if request.Header.Get("Authorization") == "" && (request.URL.Host == "ghcr.io" || tc.secret != "") {
						return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{"Www-Authenticate": {`Basic realm="private"`}}, Body: http.NoBody}, nil
					}
					return open.Transport.RoundTrip(request)
				})}
				d := linkedDeploys{r, cl, nn}
				runs := func(after, repository, secret string) string {
					t.Helper()
					pod := workloadPod(t, cl, nn, kind)
					image := pod.Containers[0].Image
					if !strings.HasPrefix(image, repository+"@sha256:") {
						t.Fatalf("after %s the pods run %s, want a digest of %s", after, image, repository)
					}
					var want []corev1.LocalObjectReference
					if secret != "" {
						want = []corev1.LocalObjectReference{{Name: secret}}
					}
					if !localObjectReferencesEqual(pod.ImagePullSecrets, want) {
						t.Fatalf("after %s the pods pull with %v, want %v", after, pod.ImagePullSecrets, want)
					}
					return image
				}

				const firstRepository = "ghcr.io/acme/web"
				nextRepository, _, _ := strings.Cut(tc.image, ":")
				d.serve(t, 1)
				served := runs("the first deploy", firstRepository, secretA)

				reconcileTwice(t, r, source)
				updateApp(t, cl, source, func(a *appv1alpha1.App) {
					a.Generation++
					a.Spec.Image, a.Spec.ExternalRegistryPullSecret = tc.image, tc.secret
				})
				reconcileTwice(t, r, source)
				reconcileTwice(t, r, nn)
				if got := runs("the edit, with no deploy", firstRepository, secretA); got != served {
					t.Fatalf("the edit alone moved the pods from %s to %s", served, got)
				}
				if live := liveApp(t, cl, nn); live.Status.Phase == appv1alpha1.PhaseFailed || live.Status.ActiveRevision != "rev-1" {
					t.Fatalf("the edit alone left the service %s on %s", live.Status.Phase, live.Status.ActiveRevision)
				}

				// A release of the image the service has pulls with the
				// source's credential while that image is still the source's.
				held := secretA
				if nextRepository == firstRepository {
					held = tc.secret
				}
				d.release(t, 2, func(*appv1alpha1.App) {})
				if got := runs("a settings change", firstRepository, held); got != served {
					t.Fatalf("a settings change moved the pods from %s to %s", served, got)
				}
				d.rerun(t, 3, 2, served, true)
				if got := runs("a Restart", firstRepository, held); got != served {
					t.Fatalf("a Restart moved the pods from %s to %s", served, got)
				}

				d.release(t, 4, func(a *appv1alpha1.App) { a.Spec.BuildSource.Image = tc.image })
				if got := runs("a deploy of the edited source", nextRepository, tc.secret); got == served {
					t.Fatalf("a deploy of the edited source still runs %s", got)
				}
				d.wants(t, "a deploy of the edited source", "")

				d.rerun(t, 5, 1, served, false)
				// An image the source has left pulls with what it pulled with.
				if got := runs("a rollback", firstRepository, held); got != served {
					t.Fatalf("a rollback runs %s, want %s", got, served)
				}
			})
		}
	}
}

// A source switched from an image to Git keeps that image as its current build
// until the new repository has built, so its services still deploy it, and pull
// it with the credential they have (w34-routine/616).
func TestLinkedServiceDeploysTheImageOfASourceSwitchedToGit(t *testing.T) {
	const image = "ghcr.io/acme/web:v1"
	secret := appv1alpha1.ExternalRegistryPullSecretName("src", "rgc-aaaaaaaaaaaaaaaaaaaa")
	carrier := carrierApp(image)
	carrier.Spec.ExternalRegistryPullSecret = secret
	source := types.NamespacedName{Namespace: carrier.Namespace, Name: carrier.Name}
	app := workerLinkedTo(image)
	app.Generation = 1
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
	app.Spec.Type, app.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageConfiguredV1
	r, cl, nn := buildSourceReconciler(t, app, carrier, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: carrier.Namespace, Name: secret},
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)},
	})
	r.Registry, r.HTTPClient = "zot.test:5000", imageConfigRegistry(t, `"8080/tcp":{}`)
	d := linkedDeploys{r, cl, nn}
	d.serve(t, 1)
	reconcileTwice(t, r, source)
	updateApp(t, cl, source, func(a *appv1alpha1.App) {
		a.Generation++
		a.Spec.Image, a.Spec.Repo = "", "https://github.com/acme/mono"
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, strconv.FormatInt(a.Generation, 10))
	})
	reconcileTwice(t, r, source)
	if held := liveApp(t, cl, source); held.Status.Image != image {
		t.Fatalf("the switched source's current build = %q before its first Git build, want %s", held.Status.Image, image)
	}

	d.release(t, 2, func(*appv1alpha1.App) {})
	pod := workloadPod(t, cl, nn, appv1alpha1.TypeWebService)
	if !strings.HasPrefix(pod.Containers[0].Image, "ghcr.io/acme/web@sha256:") || !localObjectReferencesEqual(pod.ImagePullSecrets, []corev1.LocalObjectReference{{Name: secret}}) {
		t.Fatalf("the pods run %s with %v, want the image the source had, with %s", pod.Containers[0].Image, pod.ImagePullSecrets, secret)
	}
}

// Two sources can hold the same build. Moving a link between them changes no
// digest, and still waits for a deploy.
func TestLinkMovedToAnotherSourceOfTheSameDigestReadsUndeployed(t *testing.T) {
	src := appIdentity(carrierApp("")).Repo()
	srv := httptest.NewServer(&linkRegistry{manifests: map[string]string{src + "@" + digestA: `{"config":{"digest":"` + digestCfg + `"},"layers":[]}`}})
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	app := workerLinkedTo(host + "/" + src + "@" + digestA)
	app.Generation = 1
	r, cl, nn := buildSourceReconciler(t, app, carrierApp(""))
	r.Registry = host
	d := linkedDeploys{r, cl, nn}
	d.serve(t, 1)
	d.wants(t, "the first deploy", "")
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "other", Image: host + "/tea-bsrc/other@" + digestA}
	})
	d.wants(t, "moving the link", appv1alpha1.UndeployedReasonSaved)
}
