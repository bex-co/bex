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
	"net/http"
	"slices"
	"strings"
	"testing"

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

// storedPort gives a a port as a create or setPort before w1/m1203 stored it:
// an image-port service moves to its configured mode.
func storedPort(a *appv1alpha1.App, port int32) *appv1alpha1.App {
	a.Spec.Port = port
	switch a.Spec.PortMode {
	case appv1alpha1.PortModeImageV1:
		a.Spec.PortMode = appv1alpha1.PortModeImageConfiguredV1
	case appv1alpha1.PortModeWebImageV1:
		a.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
	}
	return a
}

// portKinds are the services a port could be stored on before w1/m1203, by
// how they keep it: spec.port alone, or beside one of the two image modes.
var portKinds = []struct{ name, typ, mode, cleared string }{
	{"native", appv1alpha1.TypeWebService, "", ""},
	{"private image", appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageConfiguredV1, appv1alpha1.PortModeImageV1},
	{"web image", appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageConfiguredV1, appv1alpha1.PortModeWebImageV1},
}

// w1/m1203: no update sets a port, whatever the service and the value, and a
// refused one writes nothing: a patch that also names a good field included.
func TestNewPortIsRefusedOnEveryKindWithoutWrites(t *testing.T) {
	for _, kind := range portKinds {
		for _, port := range []int32{8080, appv1alpha1.DefaultPort, 18012, -1, 65536} {
			t.Run(fmt.Sprintf("%s/%d", kind.name, port), func(t *testing.T) {
				app := portApp("web", kind.typ, 3000)
				app.Spec.PortMode = kind.mode
				app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"}
				st := &recordingStore{}
				svc, cl := newService(st, app)
				before := getApp(t, cl, "web")
				delay := int32(45)
				patch := ServicePatch{MaxShutdownDelaySeconds: &delay, Port: &port}
				for name, call := range map[string]func() error{
					"SetPort": func() error { _, err := svc.SetPort(t.Context(), "web", port); return err },
					"patch":   func() error { _, err := svc.ApplyServicePatch(t.Context(), "web", patch); return err },
					"dry run": func() error { _, err := svc.ApplyServicePatchDryRun(t.Context(), "web", patch); return err },
				} {
					var coded *core.CodedError
					if err := call(); !errors.As(err, &coded) || !errors.Is(err, core.ErrBadRequest) ||
						coded.Code != "SERVICE_PORT_UNSUPPORTED" || !strings.Contains(err.Error(), "PORT environment variable") {
						t.Errorf("%s = %v, want SERVICE_PORT_UNSUPPORTED naming PORT", name, err)
					}
				}
				after := getApp(t, cl, "web")
				if after.ResourceVersion != before.ResourceVersion || len(st.portCalls) != 0 || len(st.deployCalls) != 0 {
					t.Fatal("a refused port changed the service, its row or its deploys")
				}
			})
		}
	}
}

// A client that sends back the port it read keeps working, whichever of the
// service's ports the read gave: PORT's, the image's, the detected one or the
// stored one, a stored reserved port included. None of them writes anything.
func TestEchoedPortIsAccepted(t *testing.T) {
	for _, tc := range []struct {
		name string
		app  func(*appv1alpha1.App)
		echo []int32
	}{
		{"no port", func(*appv1alpha1.App) {}, []int32{10000}},
		{"stored", func(a *appv1alpha1.App) { a.Spec.Port = 8080 }, []int32{8080}},
		{"stored reserved", func(a *appv1alpha1.App) { a.Spec.Port = 18012 }, []int32{18012}},
		{"stored under PORT", func(a *appv1alpha1.App) { a.Spec.Port, a.Status.EnvPort = 8080, 9000 }, []int32{8080, 9000}},
		{"detected", func(a *appv1alpha1.App) { a.Status.DetectedPort = 3000 }, []int32{3000}},
		{"image", func(a *appv1alpha1.App) {
			a.Spec.PortMode = appv1alpha1.PortModeWebImageV1
			a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 80, Ports: []int32{80}}
		}, []int32{80}},
		{"stored beside a serving image", func(a *appv1alpha1.App) {
			a.Spec.PortMode, a.Spec.Port = appv1alpha1.PortModeWebImageConfiguredV1, 8080
			a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 80, Ports: []int32{80}}
		}, []int32{80, 8080}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := portApp("web", appv1alpha1.TypeWebService, 0)
			tc.app(app)
			svc, cl := newService(nil, app)
			view, err := svc.Get(t.Context(), "web")
			if err != nil || !slices.Contains(tc.echo, view.Port) || !slices.Contains(tc.echo, view.ConfiguredPort) {
				t.Fatalf("read port %d configuredPort %d (%v), want both in %v", view.Port, view.ConfiguredPort, err, tc.echo)
			}
			before := getApp(t, cl, "web").ResourceVersion
			for _, port := range tc.echo {
				if _, err := svc.SetPort(t.Context(), "web", port); err != nil {
					t.Errorf("SetPort(%d) = %v, want the service's own port accepted", port, err)
				}
				if _, err := svc.ApplyServicePatch(t.Context(), "web", ServicePatch{Port: &port}); err != nil {
					t.Errorf("patch port %d = %v, want the service's own port accepted", port, err)
				}
			}
			if getApp(t, cl, "web").ResourceVersion != before {
				t.Error("an echoed port wrote the service")
			}
		})
	}
	// The image chooses 80, so 10000, spec.port's default, is a new port.
	app := portApp("web", appv1alpha1.TypeWebService, 0)
	app.Spec.PortMode = appv1alpha1.PortModeWebImageV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 80, Ports: []int32{80}}
	svc, _ := newService(nil, app)
	if _, err := svc.SetPort(t.Context(), "web", 10000); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("port 10000 on an image serving 80 = %v, want a bad request", err)
	}
}

// A stored port outlives every change that does not name it: a setting, and a
// Blueprint sync, whose render.yaml has no port.
func TestStoredPortOutlivesUnrelatedChanges(t *testing.T) {
	for _, kind := range portKinds {
		t.Run(kind.name, func(t *testing.T) {
			ctx := t.Context()
			manifestType, runtime := "web", "    runtime: image\n    image: {url: 'nginx:1'}\n"
			if kind.typ == appv1alpha1.TypePrivateService {
				manifestType = "pserv"
			}
			if kind.mode == "" {
				runtime = "    runtime: node\n    repo: https://github.com/acme/web\n    buildCommand: yarn\n    startCommand: node app.js\n"
			}
			manifest := func(extra string) string {
				return "services:\n  - name: web\n    type: " + manifestType + "\n" + runtime + extra
			}
			svc, cl := newService(nil)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest("")}); err != nil {
				t.Fatal(err)
			}
			if err := cl.Update(ctx, storedPort(getApp(t, cl, "web"), 8123)); err != nil {
				t.Fatal(err)
			}
			kept := func(after string) {
				t.Helper()
				if spec := getApp(t, cl, "web").Spec; spec.Port != 8123 || spec.PortMode != kind.mode {
					t.Fatalf("after %s: port %d mode %q, want 8123 %q", after, spec.Port, spec.PortMode, kind.mode)
				}
			}
			delay := int32(45)
			if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{MaxShutdownDelaySeconds: &delay}); err != nil {
				t.Fatal(err)
			}
			kept("an unrelated setting")
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest("    maxShutdownDelaySeconds: 60\n")}); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "web").Spec.MaxShutdownDelaySeconds; got == nil || *got != 60 {
				t.Fatalf("the sync did not apply: maxShutdownDelaySeconds = %v", got)
			}
			kept("a Blueprint sync")
		})
	}
}

// A stored port stays through a switch from a native runtime to an image and
// back: the switch keeps the service's port mode, so it serves on spec.port.
func TestStoredPortOutlivesASourceSwitch(t *testing.T) {
	svc, cl := newService(nil, storedPort(m461NativeApp("web", appv1alpha1.TypeWebService), 8123))
	kept := func(after string) {
		t.Helper()
		if app := getApp(t, cl, "web"); app.Spec.Port != 8123 || app.ServicePort() != 8123 {
			t.Fatalf("after %s: spec.port %d, serving %d, want 8123", after, app.Spec.Port, app.ServicePort())
		}
	}
	m461Switch(t, svc, "web", "")
	kept("the switch to the image")
	if code, _ := m461REST(t, svc, http.MethodPatch, "/v1/services/web", `{"repo":"`+m461Repo+`","branch":"main"}`); code != http.StatusOK {
		t.Fatalf("switch back = %d", code)
	}
	kept("the switch back")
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
			_, err := svc.SetPort(context.Background(), "svc", 0)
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

// TestPortsBelow1024AreAccepted: every pod runs with
// net.ipv4.ip_unprivileged_port_start=0 (containerd 2.x's CRI default), so a
// process binds :80 without NET_BIND_SERVICE, as on Render (w6/m149).
func TestPortsBelow1024AreAccepted(t *testing.T) {
	svc, cl := newService(nil)
	if _, err := svc.Create(t.Context(), CreateRequest{Name: "nginx", Image: "nginx:1", Port: 80}); err != nil {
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

// The published port moves at promotion; the Settings row reads the saved one
// straight away (w4/433), and a web service's own PORT env wins over it
// (w4/m243).
func TestStoredWebImagePortReadsAsConfigured(t *testing.T) {
	app := storedPort(portApp("web", appv1alpha1.TypeWebService, 0), 3001)
	app.Spec.PortMode = appv1alpha1.PortModeWebImageConfiguredV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{PrimaryPort: 10000}
	svc, _ := newService(nil, app)
	if view := svc.view(app); view.Port != 10000 || view.ConfiguredPort != 3001 {
		t.Fatalf("view port=%d configuredPort=%d, want 10000 and 3001", view.Port, view.ConfiguredPort)
	}
	app.Status.EnvPort = 8080
	if view := svc.view(app); view.ConfiguredPort != 8080 {
		t.Fatalf("configuredPort with PORT env = %d, want 8080", view.ConfiguredPort)
	}
}

// w4/m323: port 0 clears a stored port on every surface (they all reach SetPort
// or the PATCH rule), for every kind of service (w1/m1203): an image-port
// service returns to its unconfigured image mode, as a create with no port
// stamps it, and a native one to the default port.
func TestClearingAStoredPortReturnsTheServiceToNone(t *testing.T) {
	for _, tc := range portKinds {
		app := portApp("svc", tc.typ, 8080)
		app.Spec.PortMode = tc.mode
		app.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-svc"}
		st := &recordingStore{}
		svc, cl := newService(st, app)
		view, err := svc.SetPort(t.Context(), "svc", 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := getApp(t, cl, "svc")
		if got.Spec.PortMode != tc.cleared || got.Spec.Port != appv1alpha1.DefaultPort || got.Spec.RestartedAt == "" {
			t.Fatalf("%s cleared: port=%d mode=%s restartedAt=%q, want the default, %q and a new deploy", tc.name, got.Spec.Port, got.Spec.PortMode, got.Spec.RestartedAt, tc.cleared)
		}
		if len(st.portCalls) != 1 || st.portCalls[0].mode != tc.cleared {
			t.Fatalf("%s: durable port update = %+v, want %s", tc.name, st.portCalls, tc.cleared)
		}
		// An image not read yet leaves the port blank; a native service has
		// the default.
		want := int32(0)
		if tc.mode == "" {
			want = appv1alpha1.DefaultPort
		}
		if view.ConfiguredPort != want || view.PortConfigured {
			t.Fatalf("%s: after clearing configuredPort=%d portConfigured=%v, want %d and false", tc.name, view.ConfiguredPort, view.PortConfigured, want)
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
