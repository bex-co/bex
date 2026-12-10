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
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func portApp(name, serviceType string, port int32) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Type = serviceType
	a.Spec.Port = port
	return a
}

// TestPortIsEditableAfterCreate is w4/m121's core regression. The port was
// create-only on every surface: 23 Set… mutators and no SetPort, no `port` on
// the PATCH body (`unknown field "port"`), and no way to read it back
// (`Cannot query field "port" on type "Service"`). So an off-the-shelf image
// binding anything but 3000 was hostable through the create API and nowhere
// else, and bex's (since removed, w5/m149) reserved-PORT refusal told every
// caller to "change the service port instead", naming a setting that did not
// exist.
func TestPortIsEditableAfterCreate(t *testing.T) {
	svc, cl := newService(nil, portApp("web", appv1alpha1.TypeWebService, 3000))
	ctx := context.Background()

	view, err := svc.SetPort(ctx, "web", 8080)
	if err != nil {
		t.Fatalf("SetPort: %v", err)
	}
	if view.Port != 8080 {
		t.Errorf("returned view port = %d, want 8080", view.Port)
	}

	var a appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
		t.Fatalf("get: %v", err)
	}
	if a.Spec.Port != 8080 {
		t.Errorf("spec.port = %d, want 8080", a.Spec.Port)
	}
	// The port is release identity: the container binds PORT at startup, so a
	// change that did not roll the pods would leave the process on the old port
	// while the Service, Ingress and probe had already moved.
	if a.Spec.RestartedAt == "" {
		t.Error("a port change must bump restartedAt, or the running pods keep the old PORT")
	}
}

// TestPortIsReadableOnTheServiceView closes the other half of the gap: the
// number was only observable as the suffix of internalAddress, so a caller who
// had just set a port at create could not read it back. The two must agree —
// they are the same field, and a reader who compares them is entitled to find
// them equal.
func TestPortIsReadableOnTheServiceView(t *testing.T) {
	svc, _ := newService(nil, portApp("web", appv1alpha1.TypeWebService, 8080))
	view, err := svc.Get(context.Background(), "web")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.Port != 8080 {
		t.Fatalf("view.Port = %d, want 8080", view.Port)
	}
	if !strings.HasSuffix(view.InternalAddress, fmt.Sprintf(":%d", view.Port)) {
		t.Errorf("internalAddress %q does not end in the published port %d", view.InternalAddress, view.Port)
	}

	// A service that never named a port reads the platform default, not zero —
	// the number the operator actually injects.
	svc, _ = newService(nil, portApp("plain", appv1alpha1.TypeWebService, 0))
	view, err = svc.Get(context.Background(), "plain")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.Port != appv1alpha1.DefaultPort {
		t.Errorf("unset port reads %d, want the platform default %d", view.Port, appv1alpha1.DefaultPort)
	}
}

func TestImagePortViewFollowsServingRelease(t *testing.T) {
	for _, tc := range []struct {
		name               string
		candidate, serving *appv1alpha1.ImageNetworkStatus
		want               int32
	}{
		// Before the image is read: Render's default, as its create answers (w9/104).
		{name: "unresolved", want: appv1alpha1.DefaultPort},
		{name: "first discovery", candidate: &appv1alpha1.ImageNetworkStatus{PrimaryPort: 8123}, want: 8123},
		{name: "pending replacement", candidate: &appv1alpha1.ImageNetworkStatus{PrimaryPort: 9000}, serving: &appv1alpha1.ImageNetworkStatus{PrimaryPort: 8123}, want: 8123},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := portApp("clickhouse", appv1alpha1.TypePrivateService, 3000)
			app.Spec.PortMode = appv1alpha1.PortModeImageV1
			app.Status.ImageNetwork, app.Status.ServingNetwork = tc.candidate, tc.serving
			svc, _ := newService(nil, app)
			view, err := svc.Get(t.Context(), "clickhouse")
			if err != nil {
				t.Fatal(err)
			}
			if view.Port != tc.want {
				t.Fatalf("port = %d, want %d", view.Port, tc.want)
			}
			if !strings.HasSuffix(view.InternalAddress, fmt.Sprintf(":%d", tc.want)) {
				t.Fatalf("address %q disagrees with port %d", view.InternalAddress, tc.want)
			}
		})
	}
}

func TestSetImagePrimaryPortPersistsExplicitIntent(t *testing.T) {
	app := portApp("clickhouse", appv1alpha1.TypePrivateService, 3000)
	app.Spec.PortMode = appv1alpha1.PortModeImageV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 8123, Ports: []int32{8123, 9000, 9009}}
	app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-clickhouse"}
	st := &recordingStore{}
	svc, cl := newService(st, app)
	view, err := svc.SetPort(t.Context(), "clickhouse", 3000)
	if err != nil {
		t.Fatal(err)
	}
	got := getApp(t, cl, "clickhouse")
	if got.Spec.PortMode != appv1alpha1.PortModeImageConfiguredV1 || got.Spec.Port != 3000 {
		t.Fatalf("explicit 3000 lost: mode=%s port=%d", got.Spec.PortMode, got.Spec.Port)
	}
	if len(st.portCalls) != 1 || st.portCalls[0].id != "srv-clickhouse" || st.portCalls[0].port != 3000 || st.portCalls[0].mode != appv1alpha1.PortModeImageConfiguredV1 {
		t.Fatalf("missing durable port update: %+v", st.portCalls)
	}
	if view.Port != 8123 || !strings.HasSuffix(view.InternalAddress, ":8123") {
		t.Fatal("port update replaced the serving address before readiness")
	}
}

func TestImagePrimaryPortRejectsReservedUpdateWithoutWrites(t *testing.T) {
	for _, port := range []int32{18012, 18013, 19099} {
		for _, patch := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/patch=%t", port, patch), func(t *testing.T) {
				app := portApp("clickhouse", appv1alpha1.TypePrivateService, 3000)
				app.Spec.PortMode = appv1alpha1.PortModeImageV1
				app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-clickhouse"}
				st := &recordingStore{}
				svc, cl := newService(st, app)
				before := getApp(t, cl, "clickhouse")
				var err error
				if patch {
					autoDeploy := !before.Spec.AutoDeploy
					_, err = svc.ApplyServicePatch(t.Context(), "clickhouse", ServicePatch{AutoDeploy: &autoDeploy, Port: &port})
				} else {
					_, err = svc.SetPort(t.Context(), "clickhouse", port)
				}
				if !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("reserved port %d: got %v, want bad request", port, err)
				}
				after := getApp(t, cl, "clickhouse")
				if !reflect.DeepEqual(before.Spec, after.Spec) || before.ResourceVersion != after.ResourceVersion || len(st.portCalls) != 0 {
					t.Fatal("rejected image port changed the service or durable port")
				}
			})
		}
	}
}

func TestLegacyPrivatePortKeepsConfiguredContract(t *testing.T) {
	svc, _ := newService(nil, portApp("legacy", appv1alpha1.TypePrivateService, 3000))
	svc.ImageCompatibilityWorkspaces = map[string]bool{"*": true}
	for _, port := range appv1alpha1.ReservedImagePorts() {
		if _, err := svc.SetPort(t.Context(), "legacy", port); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("reserved legacy private port %d: got %v, want bad request", port, err)
		}
	}
	got, err := svc.SetPort(t.Context(), "legacy", 8080)
	if err != nil || got.Port != 8080 || got.ImagePorts {
		t.Fatalf("legacy private port correction = port %d, imagePorts %t, error %v", got.Port, got.ImagePorts, err)
	}
}

// TestPortlessTypesHaveNoPortToChange pins the DoD's per-type table. A worker
// or cron job runs no server and a static site is served by the shared
// static-server on its own port, so for those a port is meaningless rather
// than merely unused: the verb refuses instead of writing a field the operator
// will ignore, and the read publishes nothing.
func TestPortlessTypesHaveNoPortToChange(t *testing.T) {
	for _, tc := range []struct {
		serviceType string
		addressable bool
	}{
		{"", true}, // the empty-type default is a web service
		{appv1alpha1.TypeWebService, true},
		{appv1alpha1.TypePrivateService, true},
		{appv1alpha1.TypeBackgroundWorker, false},
		{appv1alpha1.TypeCronJob, false},
		{appv1alpha1.TypeStaticSite, false},
	} {
		name := tc.serviceType
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			svc, _ := newService(nil, portApp("svc", tc.serviceType, 3000))
			_, err := svc.SetPort(context.Background(), "svc", 8080)
			view, getErr := svc.Get(context.Background(), "svc")
			if getErr != nil {
				t.Fatalf("Get: %v", getErr)
			}

			if tc.addressable {
				if err != nil {
					t.Fatalf("SetPort on an addressable type: %v", err)
				}
				if view.Port == 0 {
					t.Error("an addressable type must publish its port")
				}
				return
			}
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("SetPort on %q = %v, want ErrBadRequest", tc.serviceType, err)
			}
			if view.Port != 0 {
				t.Errorf("%q published port %d; it has no listener", tc.serviceType, view.Port)
			}
		})
	}
}

// TestPortBoundsAreRefusedBeforeAnyWrite: an update has no "0 means default"
// case — an explicit zero is a caller asking for a port that cannot be bound,
// not an omission, which is the one place update's validation deliberately
// differs from create's.
func TestPortBoundsAreRefusedBeforeAnyWrite(t *testing.T) {
	for _, port := range []int32{0, -1, 65536, 1 << 20} {
		svc, cl := newService(nil, portApp("web", appv1alpha1.TypeWebService, 3000))
		if _, err := svc.SetPort(context.Background(), "web", port); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("SetPort(%d) = %v, want ErrBadRequest", port, err)
			continue
		}
		var a appv1alpha1.App
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
			t.Fatalf("get: %v", err)
		}
		if a.Spec.Port != 3000 {
			t.Errorf("a refused port write changed the spec to %d", a.Spec.Port)
		}
	}
}

// TestPortsBelow1024AreAccepted: every pod runs with
// net.ipv4.ip_unprivileged_port_start=0 (containerd 2.x's CRI default), so a
// process binds :80 without NET_BIND_SERVICE, as on Render (w6/m149). Create
// and the port verb both keep it.
func TestPortsBelow1024AreAccepted(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil, portApp("web", appv1alpha1.TypeWebService, 3000))
	if _, err := svc.SetPort(ctx, "web", 80); err != nil {
		t.Fatalf("SetPort(80) = %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Port; got != 80 {
		t.Fatalf("spec.port = %d after SetPort(80)", got)
	}
	if _, err := svc.Create(ctx, CreateRequest{Name: "nginx", Image: "nginx:1", Port: 80}); err != nil {
		t.Fatalf("Create(port 80) = %v", err)
	}
	if got := getApp(t, cl, "nginx").Spec.Port; got != 80 {
		t.Fatalf("created spec.port = %d, want 80", got)
	}
}

// Render's PORT default is 10000 for a web service created without a port
// (w8/168); an explicit port is untouched.
func TestCreateDefaultsPortToRendersDefault(t *testing.T) {
	for _, tc := range []struct{ in, want int32 }{{0, 10000}, {8080, 8080}} {
		svc, cl := newService(nil)
		if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Image: "docker.io/library/nginx:1.27", Port: tc.in}); err != nil {
			t.Fatalf("Create port %d: %v", tc.in, err)
		}
		if got := getApp(t, cl, "web").Spec.Port; got != tc.want {
			t.Errorf("create with port %d stored %d, want %d", tc.in, got, tc.want)
		}
	}
}

// A literal PORT the operator would ignore is refused at create (w8/170).
func TestCreateRefusesUnusablePortEnv(t *testing.T) {
	for _, value := range []string{"abc", "0", "70000"} {
		svc, cl := newService(nil)
		_, err := svc.Create(context.Background(), CreateRequest{
			Name: "web", Image: "docker.io/library/nginx:1.27",
			Env: []appv1alpha1.EnvVar{{Name: "PORT", Value: value}},
		})
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("PORT=%s: create = %v, want a bad request", value, err)
		}
		if _, getErr := svc.Get(context.Background(), "web"); getErr == nil {
			t.Errorf("PORT=%s: a refused create left a service", value)
		}
		_ = cl
	}
}

// The create response reports the port a literal PORT selects, not the
// default the operator has not yet replaced (w8/169).
func TestCreateResponseReportsLiteralPortEnv(t *testing.T) {
	svc, _ := newService(nil)
	view, err := svc.Create(context.Background(), CreateRequest{
		Name: "web", Image: "docker.io/library/nginx:1.27",
		Env: []appv1alpha1.EnvVar{{Name: "PORT", Value: "8085"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Port != 8085 || len(view.OpenPorts) != 1 || view.OpenPorts[0].Port != 8085 {
		t.Fatalf("create response port %d openPorts %+v, want 8085", view.Port, view.OpenPorts)
	}
	plain, err := svc.Create(context.Background(), CreateRequest{Name: "plain", Image: "docker.io/library/nginx:1.27"})
	if err != nil {
		t.Fatal(err)
	}
	// Without PORT, a new Docker web service's port is discovery-pending
	// (w4/m243): until the operator reads the image it reads Render's default
	// 10000, as Render's create of an nginx web service answers openPorts
	// [10000] (render-oss/terraform-provider-render 06af456,
	// web_service_image_cassette.yaml; w9/104).
	if plain.Port != appv1alpha1.DefaultPort || len(plain.OpenPorts) != 1 || plain.OpenPorts[0].Port != appv1alpha1.DefaultPort {
		t.Fatalf("create without PORT reports %d %+v, want Render's default 10000", plain.Port, plain.OpenPorts)
	}
}

// w4/m182: a web image service (web-image-v1) ignored a saved port, so
// SetPort reported success while the operator kept the image's port. An
// explicit port selects the configured web variant, as create does.
func TestSetPortOnWebImageServiceSelectsConfiguredMode(t *testing.T) {
	app := portApp("web", appv1alpha1.TypeWebService, 10000)
	app.Spec.PortMode = appv1alpha1.PortModeWebImageV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 10000}
	app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"}
	st := &recordingStore{}
	svc, cl := newService(st, app)
	view, err := svc.SetPort(t.Context(), "web", 3001)
	if err != nil {
		t.Fatal(err)
	}
	// The published port moves at promotion; the Settings row reads the saved
	// one straight away (w4/433).
	if view.Port != 10000 || view.ConfiguredPort != 3001 {
		t.Fatalf("view port=%d configuredPort=%d, want 10000 and 3001", view.Port, view.ConfiguredPort)
	}
	got := getApp(t, cl, "web")
	if got.Spec.PortMode != appv1alpha1.PortModeWebImageConfiguredV1 || got.Spec.Port != 3001 {
		t.Fatalf("saved port not honored: mode=%s port=%d", got.Spec.PortMode, got.Spec.Port)
	}
	if len(st.portCalls) != 1 || st.portCalls[0].mode != appv1alpha1.PortModeWebImageConfiguredV1 || st.portCalls[0].port != 3001 {
		t.Fatalf("durable port update = %+v, want web-image-configured-v1 3001", st.portCalls)
	}
	// A web service's own PORT env wins over the saved port (w4/m243), so the
	// Settings row shows it.
	got.Status.EnvPort = 8080
	if view := svc.view(got); view.ConfiguredPort != 8080 {
		t.Fatalf("configuredPort with PORT env = %d, want 8080", view.ConfiguredPort)
	}
	if _, err := svc.SetPort(t.Context(), "web", 18012); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("reserved web image port: got %v, want bad request", err)
	}
}

// w4/m323: the rollout stall reason tells an image-port service whose port is
// set to "remove it to use the image's port", and port 0 now does that on every
// surface (they all reach SetPort or the PATCH rule): the service returns to
// its unconfigured image mode, as a create with no port stamps it. A service
// whose image does not supply its ports still refuses 0.
func TestClearingAnImagePortServicesPortReturnsItToTheImage(t *testing.T) {
	for _, tc := range []struct {
		typ, from, want string
	}{
		{appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageConfiguredV1, appv1alpha1.PortModeImageV1},
		{appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageConfiguredV1, appv1alpha1.PortModeWebImageV1},
	} {
		app := portApp("svc", tc.typ, 10000)
		app.Spec.PortMode = tc.from
		app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-svc"}
		st := &recordingStore{}
		svc, cl := newService(st, app)
		view, err := svc.SetPort(t.Context(), "svc", 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.from, err)
		}
		got := getApp(t, cl, "svc")
		if got.Spec.PortMode != tc.want || got.Spec.RestartedAt == "" {
			t.Fatalf("%s cleared: mode=%s restartedAt=%q, want %s and a new deploy", tc.from, got.Spec.PortMode, got.Spec.RestartedAt, tc.want)
		}
		if len(st.portCalls) != 1 || st.portCalls[0].mode != tc.want {
			t.Fatalf("%s: durable port update = %+v, want %s", tc.from, st.portCalls, tc.want)
		}
		if view.ConfiguredPort != 0 || view.PortConfigured {
			t.Fatalf("%s: after clearing configuredPort=%d portConfigured=%v, want none", tc.from, view.ConfiguredPort, view.PortConfigured)
		}
	}
	// Clearing a port that is not set deploys nothing.
	unset := portApp("unset", appv1alpha1.TypePrivateService, 10000)
	unset.Spec.PortMode = appv1alpha1.PortModeImageV1
	unset.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-unset"}
	st := &recordingStore{}
	svc, cl := newService(st, unset)
	if view, err := svc.SetPort(t.Context(), "unset", 0); err != nil || view.PortConfigured {
		t.Fatalf("clearing an unset port: view=%+v err=%v", view, err)
	}
	if got := getApp(t, cl, "unset"); got.Spec.RestartedAt != "" || len(st.portCalls) != 0 {
		t.Fatalf("clearing an unset port deployed: restartedAt=%q store=%+v", got.Spec.RestartedAt, st.portCalls)
	}
	native := portApp("native", appv1alpha1.TypePrivateService, 10000)
	svc, _ = newService(&recordingStore{}, native)
	if _, err := svc.SetPort(t.Context(), "native", 0); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("clearing a native service's port: got %v, want bad request", err)
	}
}

// w4/m433: a Restart or rollback keeps serving its selected release's port
// while a saved one waits for a deploy. The published port and openPorts name
// the running port, and the Settings row reads back the saved one, as w4/433
// requires after any save. Production showed configuredPort reading the
// running 10000 after a save-only PATCH of 8080 (t005, 2026-11-16).
func TestSettingsPortReadsTheSaveWhileASelectionRunsTheRecordedPort(t *testing.T) {
	selected := func(a *appv1alpha1.App, runtime appv1alpha1.ReleaseRuntimeSettings) {
		a.Generation, a.Status.ReleaseGeneration = 4, 4
		a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: "image:A", Runtime: &runtime}
	}
	app := portApp("web", appv1alpha1.TypeWebService, 8080)
	selected(app, appv1alpha1.ReleaseRuntimeSettings{Port: 10000})
	svc, _ := newService(nil, app)
	view := svc.view(app)
	if view.Port != 10000 || len(view.OpenPorts) != 1 || view.OpenPorts[0].Port != 10000 {
		t.Fatalf("serving port=%d openPorts=%v, want the running 10000", view.Port, view.OpenPorts)
	}
	if view.ConfiguredPort != 8080 {
		t.Fatalf("configuredPort=%d, want the saved 8080", view.ConfiguredPort)
	}

	image := portApp("web", appv1alpha1.TypeWebService, 3001)
	image.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
	image.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 3000}
	selected(image, appv1alpha1.ReleaseRuntimeSettings{Port: 3000, PortMode: appv1alpha1.PortModeWebImageConfiguredV1})
	if view := svc.view(image); view.Port != 3000 || view.ConfiguredPort != 3001 {
		t.Fatalf("image port: port=%d configuredPort=%d, want the running 3000 and the saved 3001", view.Port, view.ConfiguredPort)
	}
}

// w8/338: a service that names no port and serves on the listener bex
// detected reads that port in Settings as detected, not as a saved port, since
// PORT stays 10000; one that names a port, or sets PORT, reads it as saved.
func TestSettingsPortReportsADetectedPortAsDetected(t *testing.T) {
	for _, tc := range []struct {
		name         string
		typ          string
		port         int32
		envPort      int32
		wantPort     int32
		wantDetected bool
	}{
		{name: "private service, no port", typ: appv1alpha1.TypePrivateService, port: appv1alpha1.DefaultPort, wantPort: 80, wantDetected: true},
		{name: "web service, unset port", typ: appv1alpha1.TypeWebService, wantPort: 80, wantDetected: true},
		{name: "explicit port", typ: appv1alpha1.TypeWebService, port: 8080, wantPort: 8080},
		{name: "PORT variable", typ: appv1alpha1.TypeWebService, port: appv1alpha1.DefaultPort, envPort: 3000, wantPort: 3000},
	} {
		app := portApp("svc", tc.typ, tc.port)
		app.Status.DetectedPort, app.Status.EnvPort = 80, tc.envPort
		svc, _ := newService(nil, app)
		view := svc.view(app)
		if view.ConfiguredPort != tc.wantPort || view.PortDetected != tc.wantDetected {
			t.Errorf("%s: configuredPort=%d portDetected=%v, want %d and %v", tc.name, view.ConfiguredPort, view.PortDetected, tc.wantPort, tc.wantDetected)
		}
	}
	// A type with no port has nothing detected to show.
	worker := portApp("worker", appv1alpha1.TypeBackgroundWorker, 0)
	worker.Status.DetectedPort = 80
	svc, _ := newService(nil, worker)
	if view := svc.view(worker); view.PortDetected || view.ConfiguredPort != 0 {
		t.Errorf("worker: configuredPort=%d portDetected=%v, want none", view.ConfiguredPort, view.PortDetected)
	}
}
