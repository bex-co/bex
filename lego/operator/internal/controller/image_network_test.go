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
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

type imageNetworkTransport func(*http.Request) (*http.Response, error)

func (f imageNetworkTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImageNetworkUsesVerifiedBuildMetadata(t *testing.T) {
	config := `{"architecture":"amd64","os":"linux","config":{"ExposedPorts":{"8123/tcp":{},"9000/tcp":{},"9009/tcp":{}}}}`
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(config)))
	manifest := fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q}}`, configDigest)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(manifest)))
	requests := 0
	httpClient := &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		var body string
		switch request.URL.Path {
		case "/v2/clickhouse/manifests/gen-1", "/v2/clickhouse/manifests/" + digest:
			body = manifest
		case "/v2/clickhouse/blobs/" + configDigest:
			body = config
		default:
			t.Fatalf("unexpected metadata request %s", request.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	r := &AppReconciler{Registry: "registry.test", HTTPClient: httpClient}
	app := projectionApp(func(a *appv1alpha1.App) {
		a.Name = "clickhouse"
		a.Generation = 1
		a.Spec.Type = appv1alpha1.TypePrivateService
		a.Spec.PortMode = appv1alpha1.PortModeImageV1
		a.Spec.Port = 3000
	})
	image, port, err := r.resolveImageNetwork(context.Background(), app, "registry.test/clickhouse:gen-1")
	if err != nil {
		t.Fatal(err)
	}
	if image != "registry.test/clickhouse@"+digest || port != 8123 {
		t.Fatalf("image=%q port=%d", image, port)
	}
	container := appContainer(app, deploymentParams{image: image, port: port, replicas: 1}, "")
	if len(container.Ports) != 3 || container.StartupProbe.TCPSocket == nil || container.StartupProbe.TCPSocket.Port.IntVal != 8123 {
		t.Fatalf("wrong listener/probe projection: %+v", container)
	}
	if _, _, err := r.resolveImageNetwork(context.Background(), app, image); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("immutable metadata cache made %d requests", requests)
	}
	if _, _, err := r.resolveImageNetwork(context.Background(), app, "registry.test/someone-else:gen-1"); err == nil {
		t.Fatal("inspected another tenant's image")
	}
	if requests != 2 {
		t.Fatal("unauthorized image reached registry")
	}
	// An explicit port is distinct from an omitted 3000, and changing the
	// override must rederive the set so a prior manual listener does not linger.
	app.Spec.PortMode = appv1alpha1.PortModeImageConfiguredV1
	for _, primary := range []int32{9000, 3000, 8123} {
		app.Spec.Port = primary
		_, gotPort, err := r.resolveImageNetwork(t.Context(), app, image)
		if err != nil || int32(gotPort) != primary {
			t.Fatalf("explicit %d resolved %d: %v", primary, gotPort, err)
		}
		wantPorts := []int32{8123, 9000, 9009}
		if primary == 3000 {
			wantPorts = []int32{3000, 8123, 9000, 9009}
		}
		if !reflect.DeepEqual(app.Status.ImageNetwork.Ports, wantPorts) {
			t.Fatalf("explicit primary discarded or retained the wrong listeners: %v", app.Status.ImageNetwork.Ports)
		}
	}
}

func TestImageNetworkPromotesBothHostnames(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "clickhouse", Namespace: "default", UID: "fixture", Generation: 2},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, PortMode: appv1alpha1.PortModeImageV1, Subdomain: "clickhouse-qa", Port: 3000},
	}
	app.Status.ReleaseGeneration = 2
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "old@digest", Revision: "rev-1", PrimaryPort: 3000, Ports: []int32{3000}}
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "new@digest", Revision: releaseRevision(app), PrimaryPort: 8123, Ports: []int32{8123, 9000, 9009}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme}
	ctx := context.Background()
	for _, name := range []string{app.Name, app.Spec.Subdomain} {
		if err := r.applyClusterIPService(ctx, app, name, 8123); err != nil {
			t.Fatal(err)
		}
		var service corev1.Service
		if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &service); err != nil {
			t.Fatal(err)
		}
		if len(service.Spec.Ports) != 1 || service.Spec.Ports[0].Port != 3000 || service.Spec.Selector[labelRevision] != "rev-1" {
			t.Fatalf("candidate changed active service: %+v", service.Spec)
		}
	}
	if app.InternalAddress() != "clickhouse-qa:3000" {
		t.Fatal("candidate changed active address")
	}
	if _, err := r.promoteImageNetwork(ctx, app, "new@digest", 8123); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{app.Name, app.Spec.Subdomain} {
		var service corev1.Service
		if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &service); err != nil {
			t.Fatal(err)
		}
		ports := make([]int32, 0, len(service.Spec.Ports))
		for _, port := range service.Spec.Ports {
			ports = append(ports, port.Port)
			if port.Name == "" {
				t.Fatal("unnamed multiport service")
			}
		}
		// Promoted, nothing port-changing is pending, so the Services pin no
		// revision: the next same-port rollout keeps an endpoint (w4/m243 t012).
		if _, pinned := service.Spec.Selector[labelRevision]; !reflect.DeepEqual(ports, []int32{8123, 9000, 9009}) || pinned {
			t.Fatalf("wrong promoted service: %+v", service.Spec)
		}
	}
	if app.InternalAddress() != "clickhouse-qa:8123" {
		t.Fatal("serving address did not move")
	}
	if _, err := r.promoteImageNetwork(ctx, app, "mismatched@digest", 8123); err == nil {
		t.Fatal("mismatched image promoted")
	}
}

func TestImageNetworkFailedPublicationPreservesServingStatus(t *testing.T) {
	for _, failName := range []string{"clickhouse", "clickhouse-qa"} {
		t.Run(failName, func(t *testing.T) {
			scheme := runtime.NewScheme()
			_ = corev1.AddToScheme(scheme)
			_ = appv1alpha1.AddToScheme(scheme)
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "clickhouse", Namespace: "default", UID: "fixture", Generation: 2},
				Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService,
					PortMode: appv1alpha1.PortModeImageV1, Subdomain: "clickhouse-qa"},
			}
			app.Status.ReleaseGeneration = 2
			app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "old", Revision: "rev-1", PrimaryPort: 3000, Ports: []int32{3000}}
			app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "new", Revision: "rev-2", PrimaryPort: 8123, Ports: []int32{8123, 9000}}
			old := app.Status.ServingNetwork.DeepCopy()
			cl := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
				Create: func(ctx context.Context, underlying client.WithWatch, object client.Object, opts ...client.CreateOption) error {
					if object.GetName() == failName {
						return fmt.Errorf("injected service write failure")
					}
					return underlying.Create(ctx, object, opts...)
				},
			}).Build()
			r := &AppReconciler{Client: cl, Scheme: scheme}
			if _, err := r.promoteImageNetwork(t.Context(), app, "new", 8123); err == nil {
				t.Fatal("service write unexpectedly succeeded")
			}
			if !reflect.DeepEqual(app.Status.ServingNetwork, old) || app.InternalAddress() != "clickhouse-qa:3000" {
				t.Fatal("failed publication changed the serving address")
			}
		})
	}
}

func TestImageNetworkLeavesLegacyServicesUnchanged(t *testing.T) {
	app := projectionApp()
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 8123, Ports: []int32{8123, 9000}}
	selector, ports, err := privateServiceProjection(app, 3000)
	if _, revisioned := selector[labelRevision]; err != nil || revisioned || len(ports) != 1 || ports[0].Port != 3000 || ports[0].Name != "" {
		t.Fatalf("legacy routing changed: %v %v %v", selector, ports, err)
	}
	app.Spec.Type = appv1alpha1.TypePrivateService
	app.Spec.PortMode = appv1alpha1.PortModeImageV1
	app.Status.ImageNetwork = nil
	// Before the image is read the address names Render's default port, as
	// Render's create does (w9/104), while nothing routes it yet.
	if _, resolved := app.ResolvedServicePort(); resolved || !strings.HasSuffix(app.InternalAddress(), ":10000") {
		t.Fatalf("unresolved service: address %q, resolved %v; want Render's default, unresolved", app.InternalAddress(), resolved)
	}
	if _, _, err := privateServiceProjection(app, 3000); err == nil {
		t.Fatal("unresolved discovery silently used port 3000")
	}
}

func TestImageNetworkCancelRestoresServingRelease(t *testing.T) {
	for _, tc := range []struct{ recorded, early bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		recorded := tc.recorded
		// early: the port change had already routed to its first ready pod
		// (w4/428), so ServingNetwork is the candidate and the served network
		// is recorded as prior.
		t.Run(fmt.Sprintf("recorded-template=%t/early=%t", recorded, tc.early), func(t *testing.T) {
			ctx := t.Context()
			serving := &appv1alpha1.ImageNetworkStatus{
				Image: "registry.test/clickhouse@sha256:served", Revision: "rev-1",
				PrimaryPort: 8123, Ports: []int32{8123, 9000, 9009},
			}
			candidate := &appv1alpha1.ImageNetworkStatus{
				Image: "registry.test/clickhouse@sha256:canceled", Revision: "rev-2",
				PrimaryPort: 9000, Ports: []int32{9000, 9009},
			}
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "clickhouse", Namespace: "default", UID: "fixture", Generation: 2,
					Annotations: map[string]string{appv1alpha1.AnnotationCanceledReleaseGeneration: "2"},
				},
				Spec: appv1alpha1.AppSpec{
					Type: appv1alpha1.TypePrivateService, Subdomain: "clickhouse-qa",
					Repo: "https://github.com/render-examples/clickhouse", Port: 9000,
					PortMode: appv1alpha1.PortModeImageConfiguredV1,
				},
				Status: appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-1",
					ReleaseGeneration: 2, ObservedGeneration: 1,
					// A failed candidate has already reached reportRolloutProgress,
					// which records its image without making it the serving release.
					Image: candidate.Image, ArtifactImage: candidate.Image,
					ImageNetwork: candidate.DeepCopy(), ServingNetwork: serving.DeepCopy(),
				},
			}
			if tc.early {
				app.Status.ServingNetwork, app.Status.PriorServingNetwork = candidate.DeepCopy(), serving.DeepCopy()
			}
			savedSpec := app.Spec.DeepCopy()
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app).
				WithStatusSubresource(&appv1alpha1.App{}, &appsv1.Deployment{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			if recorded {
				prior := app.DeepCopy()
				prior.Status.ReleaseGeneration = 1
				prior.Status.ImageNetwork = serving.DeepCopy()
				dep := project(prior, deploymentParams{image: serving.Image, port: 8123, replicas: 1})
				if err := r.recordReleasePodTemplate(ctx, prior, dep.Spec.Template); err != nil {
					t.Fatal(err)
				}
			}
			if !prepareAppReleaseDecision(app, nil).canceled {
				t.Fatal("fixture did not select the canceled release path")
			}
			if _, err := r.settleCanceledRelease(ctx, app, 9000); err != nil {
				t.Fatal(err)
			}
			var dep appsv1.Deployment
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &dep); err != nil {
				t.Fatal(err)
			}
			container := appContainerOf(t, &dep)
			if container.Image != serving.Image || container.StartupProbe.TCPSocket.Port.IntVal != 8123 || len(container.Ports) != 3 {
				t.Fatalf("canceled candidate changed the restored container: %+v", container)
			}
			dep.Status = appsv1.DeploymentStatus{
				ObservedGeneration: dep.Generation, UpdatedReplicas: 1,
				Replicas: 1, AvailableReplicas: 1, ReadyReplicas: 1,
			}
			if err := cl.Status().Update(ctx, &dep); err != nil {
				t.Fatal(err)
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
				t.Fatal(err)
			}
			prepareAppReleaseDecision(app, nil)
			if _, err := r.settleCanceledRelease(ctx, app, 9000); err != nil {
				t.Fatalf("restored release could not settle ready: %v", err)
			}
			if app.Status.Phase != appv1alpha1.PhaseRunning || app.Status.Image != serving.Image ||
				app.InternalAddress() != "clickhouse-qa:8123" || !reflect.DeepEqual(app.Status.ServingNetwork, serving) {
				t.Fatalf("cancel did not preserve the serving release: %+v", app.Status)
			}
			if !reflect.DeepEqual(&app.Spec, savedSpec) || app.Status.ArtifactImage != candidate.Image {
				t.Fatal("cancel lost the saved configuration or the artifact for a later deploy")
			}
			for _, name := range []string{app.Name, app.Spec.Subdomain} {
				var svc corev1.Service
				if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &svc); err != nil {
					t.Fatal(err)
				}
				// The restored network is the serving one, so no port change is
				// pending and the Services pin no revision (w4/m243 t012).
				if _, pinned := svc.Spec.Selector[labelRevision]; pinned || len(svc.Spec.Ports) != 3 || svc.Spec.Ports[0].Port != 8123 {
					t.Fatalf("cancel changed %s routing: %+v", name, svc.Spec)
				}
			}
		})
	}
}

// TestServingSelectorExcludesJobPods is w4/m181: both stable Services used the
// bare labelApp selector, which pre-deploy Job pods also carry. Live, a ready
// migration pod (no listener) joined the endpoints and a share of public
// requests answered 502 while it ran. The selector must admit the runtime pod
// template, old and new revisions alike, and no Job pod of the same App.
func TestServingSelectorExcludesJobPods(t *testing.T) {
	for _, app := range []*appv1alpha1.App{
		projectionApp(func(a *appv1alpha1.App) { a.Labels = map[string]string{labelAppID: "srv-hello"} }),
		projectionApp(), // hand-applied: no public id, the name stands in
	} {
		raw, _, err := privateServiceProjection(app, 3000)
		if err != nil {
			t.Fatal(err)
		}
		selector := labels.SelectorFromSet(raw)
		serving := appPodLabels(app, false)
		if !selector.Matches(labels.Set(serving)) {
			t.Errorf("%s: selector %v drops the runtime pod %v", app.Name, raw, serving)
		}
		previous := maps.Clone(serving)
		previous[labelRevision] = "rev-1"
		if !selector.Matches(labels.Set(previous)) {
			t.Errorf("%s: selector %v drops the previous revision's pod during a rolling deploy", app.Name, raw)
		}
		jobs := []map[string]string{
			diskBackupLabels(app),
			execution.PodLabels(app.Name, "uid", predeploy.ComponentValue, "tea-1", app.Namespace, false),
			execution.PodLabels(app.Name, "uid", "build", "tea-1", app.Namespace, false),
		}
		for _, job := range jobs {
			if selector.Matches(labels.Set(job)) {
				t.Errorf("%s: selector %v admits a Job pod %v", app.Name, raw, job)
			}
		}
	}
}

// TestConfiguredPortServiceTargetsEachPodsOwnListener is w4/m182: see
// servingTargetPort. Covers the named target and the pre-upgrade adoption.
func TestConfiguredPortServiceTargetsEachPodsOwnListener(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := projectionApp(func(a *appv1alpha1.App) { a.Labels = map[string]string{labelAppID: "srv-hello"} })
	if c := appContainer(app, deploymentParams{port: 3001}, ""); len(c.Ports) != 1 || c.Ports[0].Name != servingPortName || c.Ports[0].ContainerPort != 3001 {
		t.Fatalf("container ports = %+v, want one %q port 3001", c.Ports, servingPortName)
	}
	pod := func(name string, ports ...corev1.ContainerPort) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, Labels: appPodLabels(app, false)},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Ports: ports}}},
		}
	}
	named := func(port int32) corev1.ContainerPort {
		return corev1.ContainerPort{Name: servingPortName, ContainerPort: port}
	}
	terminating := pod("old-0", corev1.ContainerPort{ContainerPort: 3000})
	terminating.DeletionTimestamp, terminating.Finalizers = &metav1.Time{Time: time.Now()}, []string{"test"}
	cases := []struct {
		name string
		pods []client.Object
		want intstr.IntOrString
	}{
		{"no pods (parked)", nil, intstr.FromString(servingPortName)},
		{"old and new named pods mid port edit", []client.Object{pod("old-0", named(3000)), pod("new-0", named(3001))}, intstr.FromString(servingPortName)},
		{"pre-upgrade unnamed pod keeps its own port", []client.Object{pod("old-0", corev1.ContainerPort{ContainerPort: 3000}), pod("new-0", named(3001))}, intstr.FromInt32(3000)},
		{"a terminating unnamed pod does not hold adoption", []client.Object{terminating, pod("new-0", named(3001))}, intstr.FromString(servingPortName)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.pods...).Build()
			r := &AppReconciler{Client: cl, Scheme: scheme}
			if err := r.applyClusterIPService(t.Context(), app, app.Name, 3001); err != nil {
				t.Fatal(err)
			}
			var svc corev1.Service
			if err := cl.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &svc); err != nil {
				t.Fatal(err)
			}
			p := svc.Spec.Ports
			// The web service's private 10000 follows the same target (w3/m273).
			if len(p) != 2 || p[0].Name != servingPortName || p[0].Port != 3001 || p[0].TargetPort != tc.want ||
				p[1].Port != appv1alpha1.PrivateHTTPPort || p[1].TargetPort != tc.want {
				t.Fatalf("service ports = %+v, want %q port 3001 and 10000 → %v", p, servingPortName, tc.want)
			}
		})
	}
}

// resolveImageNetwork is resolveImageNetworkWithUser without the image
// config's user, which these tests do not read.
func (r *AppReconciler) resolveImageNetwork(ctx context.Context, app *appv1alpha1.App, image string) (string, int, error) {
	resolved, port, _, _, err := r.resolveImageNetworkWithUser(ctx, app, image)
	return resolved, port, err
}
