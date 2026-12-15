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
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// imageConfigRegistry serves one image whose config declares exposed.
func imageConfigRegistry(t interface{ Helper() }, exposed string) *http.Client {
	t.Helper()
	config := fmt.Sprintf(`{"architecture":"amd64","os":"linux","config":{"ExposedPorts":{%s}}}`, exposed)
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(config)))
	manifest := fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q}}`, configDigest)
	return &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
		body := manifest
		if strings.HasSuffix(request.URL.Path, "/blobs/"+configDigest) {
			body = config
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

// declaredRange is an EXPOSE fixture declaring every TCP port from lo to hi.
func declaredRange(lo, hi int) string {
	keys := make([]string, 0, hi-lo+1)
	for port := lo; port <= hi; port++ {
		keys = append(keys, fmt.Sprintf(`"%d/tcp":{}`, port))
	}
	return strings.Join(keys, ",")
}

// portRange is every port from lo to hi, ascending.
func portRange(lo, hi int32) []int32 {
	ports := make([]int32, 0, hi-lo+1)
	for port := lo; port <= hi; port++ {
		ports = append(ports, port)
	}
	return ports
}

// The primary rule (ADR089 § Port slice decisions, w6/m148): an explicit port,
// else 3000 when declared, else the lowest declared TCP port — ports below 1024
// included, because tenant nodes run ip_unprivileged_port_start=0 — else 3000.
// Every declared TCP port is published up to 75, the primary kept and the
// lowest others, and the strict policy adds nothing.
func TestImagePortPrimarySelection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		exposed   string
		explicit  int32
		primary   int
		published []int32
	}{
		{"low port is bindable and lowest", `"80/tcp":{},"8123/tcp":{},"9000/tcp":{}`, 0, 80, []int32{80, 8123, 9000}},
		{"declared 3000 wins", `"3000/tcp":{},"8080/tcp":{}`, 0, 3000, []int32{3000, 8080}},
		// An image inheriting EXPOSE 80 whose server binds $PORT keeps 3000.
		{"declared 3000 wins over a lower port", `"80/tcp":{},"3000/tcp":{}`, 0, 3000, []int32{80, 3000}},
		{"no declarations fall back to the default port", ``, 0, 10000, []int32{10000}},
		{"udp is not published", `"53/udp":{},"9000/tcp":{}`, 0, 9000, []int32{9000}},
		{"explicit port selects the primary and keeps the rest", `"8123/tcp":{},"9000/tcp":{}`, 9100, 9100, []int32{8123, 9000, 9100}},
		{"explicit port below 1024 is bindable", `"8123/tcp":{}`, 80, 80, []int32{80, 8123}},
		// No EXPOSE content fails the deploy, as on Render (w6/181).
		{"reserved and sctp declarations are left out", `"19099/tcp":{},"8123/sctp":{},"9000/tcp":{}`, 0, 9000, []int32{9000}},
		{"a reserved port alone falls back to the default port", `"18012/tcp":{}`, 0, 10000, []int32{10000}},
		{"more than 75 ports publish the lowest 75", `"19099/tcp":{},` + declaredRange(8000, 8100), 0, 8000, portRange(8000, 8074)},
		{"declared 3000 stays the primary beyond the 75th port", declaredRange(1, 100) + `,"3000/tcp":{}`, 0, 3000, slices.Concat(portRange(1, 74), []int32{3000})},
		{"an explicit primary beyond the 75th port is kept", declaredRange(8000, 8100), 9100, 9100, slices.Concat(portRange(8000, 8073), []int32{9100})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &AppReconciler{Registry: "registry.test", HTTPClient: imageConfigRegistry(t, tc.exposed)}
			app := projectionApp(func(a *appv1alpha1.App) {
				a.Name = "multi"
				a.Generation = 1
				a.Spec.Type = appv1alpha1.TypePrivateService
				a.Spec.PortMode = appv1alpha1.PortModeImageV1
				if tc.explicit != 0 {
					a.Spec.PortMode, a.Spec.Port = appv1alpha1.PortModeImageConfiguredV1, tc.explicit
				}
			})
			image, port, err := r.resolveImageNetwork(t.Context(), app, "registry.test/multi:gen-1")
			if err != nil {
				t.Fatal(err)
			}
			if port != tc.primary || !reflect.DeepEqual(app.Status.ImageNetwork.Ports, tc.published) {
				t.Fatalf("primary=%d ports=%v, want %d %v", port, app.Status.ImageNetwork.Ports, tc.primary, tc.published)
			}
			container := appContainer(app, deploymentParams{image: image, port: port, replicas: 1}, "")
			if container.StartupProbe.TCPSocket == nil || container.StartupProbe.TCPSocket.Port.IntValue() != tc.primary {
				t.Fatalf("health check is not on the primary: %+v", container.StartupProbe)
			}
			if caps := container.SecurityContext.Capabilities; len(caps.Add) != 0 || !reflect.DeepEqual(caps.Drop, appSecCtx(appv1alpha1.AppSpec{}).Capabilities.Drop) {
				t.Fatalf("an image-port service under the strict policy gained capabilities: %+v", caps)
			}
			for _, env := range container.Env {
				if env.Name == portEnvName && env.Value != fmt.Sprint(tc.primary) {
					t.Fatalf("PORT=%s, want the primary %d", env.Value, tc.primary)
				}
			}
		})
	}
}

// A TCP check that never connects on an image-port service names the primary
// and the declared ports (w6/m148), and the terminal rewrite still applies.
func TestImagePortStallHint(t *testing.T) {
	image := projectionApp(func(a *appv1alpha1.App) {
		a.Spec.Type = appv1alpha1.TypePrivateService
		a.Spec.PortMode = appv1alpha1.PortModeImageV1
		a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "i", Revision: "r", PrimaryPort: 8123, Ports: []int32{8123, 9000, 9009}}
	})
	hint := imagePortStallHint(image, 8123)
	for _, want := range []string{"port 8123", "(8123, 9000, 9009)", "0.0.0.0"} {
		if !strings.Contains(hint, want) {
			t.Fatalf("hint %q lacks %q", hint, want)
		}
	}
	msg := "The container is running but its readiness health check " + probeStallWaiting + ": a TCP connect to port 8123." + hint
	if got := terminalStallMessage(reasonHealthCheckFailing, msg); !strings.Contains(got, probeStallFailed) || !strings.Contains(got, "(8123, 9000, 9009)") {
		t.Fatalf("terminal diagnosis lost the outcome or the ports: %q", got)
	}
	// A private service's stored path has no effect (w8/406), so its TCP
	// check keeps the hint; a web service's HTTP check gets none.
	stored := image.DeepCopy()
	stored.Spec.HealthCheckPath = "/ping"
	if got := imagePortStallHint(stored, 8123); got != hint {
		t.Errorf("private service with a stored path: hint %q, want %q", got, hint)
	}
	httpCheck := stored.DeepCopy()
	httpCheck.Spec.Type, httpCheck.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1
	configured := projectionApp(func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypePrivateService })
	pending := image.DeepCopy()
	pending.Status.ImageNetwork = nil
	for name, app := range map[string]*appv1alpha1.App{"http check": httpCheck, "configured port": configured, "pending metadata": pending} {
		if hint := imagePortStallHint(app, 8123); hint != "" {
			t.Errorf("%s: unexpected hint %q", name, hint)
		}
	}
}

// A primary the owner chose is named as configured, never as a port the image
// declared, and the advice points at the service's port (w4/m243 t011).
func TestImagePortStallHintNamesAConfiguredPrimary(t *testing.T) {
	web := func(mode string, envPort int32, ports ...int32) *appv1alpha1.App {
		return projectionApp(func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.PortMode = appv1alpha1.TypeWebService, mode
			a.Status.EnvPort = envPort
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "i", Revision: "r", PrimaryPort: 10000, Ports: ports}
		})
	}
	privatePORT := projectionApp(func(a *appv1alpha1.App) {
		a.Spec.Type, a.Spec.PortMode = appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageV1
		a.Status.EnvPort = 8080
		a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "i", Revision: "r", PrimaryPort: 8080, Ports: []int32{80, 8080}}
	})
	for _, tc := range []struct {
		name      string
		app       *appv1alpha1.App
		port      int
		want, not []string
	}{
		{"discovery is unchanged", web(appv1alpha1.PortModeWebImageV1, 0, 80), 80,
			[]string{"selected from the image's declared TCP ports (80)"}, []string{"configured"}},
		{"explicit port the image does not declare", web(appv1alpha1.PortModeWebImageConfiguredV1, 0, 80, 10000), 10000,
			// w1/m1128: the dashboard sets a port only through PORT, as Render's
			// does, so the fix names the variable and no Settings row.
			[]string{"port 10000, set by the service's configured port", "declares TCP ports (80)", "Set the PORT environment variable"},
			[]string{"80, 10000", "Bind the server", "Settings"}},
		// w4/m323: the variable wins over any port setting, so the advice is
		// to change or remove the variable, not the setting. On a web service
		// it is Render's PORT fix, and the image's ports are not Render's
		// business once PORT is set (w8/416).
		{"PORT env the image does not declare", web(appv1alpha1.PortModeWebImageV1, 9999, 80, 9999), 9999,
			[]string{"port 9999, set by the service's PORT environment variable", "update the PORT environment variable"},
			[]string{"(80)", "80, 9999", "in Settings", "background worker"}},
		{"explicit port the image declares", web(appv1alpha1.PortModeWebImageConfiguredV1, 0, 80, 8080), 8080,
			[]string{"set by the service's configured port", "(80)"}, []string{"8080)", "80, 8080"}},
		{"explicit port and no other declared", web(appv1alpha1.PortModeWebImageConfiguredV1, 0, 10000), 10000,
			[]string{"declares no other TCP port"}, nil},
		// w3/m273 t010: a private service's PORT is its primary too.
		{"private PORT env the image does not declare", privatePORT, 8080,
			[]string{"port 8080, set by the service's PORT environment variable", "(80)"}, []string{"80, 8080"}},
	} {
		hint := imagePortStallHint(tc.app, tc.port) + envPortStallHint(tc.app, tc.port)
		for _, want := range tc.want {
			if !strings.Contains(hint, want) {
				t.Errorf("%s: hint %q lacks %q", tc.name, hint, want)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(hint, not) {
				t.Errorf("%s: hint %q contains %q", tc.name, hint, not)
			}
		}
	}
}

// w21/059: a web service whose TCP check never connects is told Render's two
// points whatever its image declares: bind 0.0.0.0 on the port in PORT, and a
// service that takes no traffic belongs in a background worker. An image that
// declares no ports is not told to "set PORT to the HTTP listener" when nothing
// listens at all.
func TestImagePortStallHintOffersABackgroundWorker(t *testing.T) {
	web := func(mode string, envPort int32, noDeclared bool, ports ...int32) *appv1alpha1.App {
		return projectionApp(func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.PortMode = appv1alpha1.TypeWebService, mode
			a.Status.EnvPort = envPort
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "i", Revision: "r", PrimaryPort: 10000, Ports: ports, NoDeclaredPorts: noDeclared}
		})
	}
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		port int
		want []string
	}{
		{"the image declares no ports", web(appv1alpha1.PortModeWebImageV1, 0, true, 10000), 10000,
			[]string{"the default because the image declares no TCP ports", "bind host 0.0.0.0 on the port in PORT (10000)"}},
		{"the image declares ports", web(appv1alpha1.PortModeWebImageV1, 0, false, 80, 8080), 80,
			[]string{"selected from the image's declared TCP ports (80, 8080)", "0.0.0.0"}},
		{"a configured port the image does not declare", web(appv1alpha1.PortModeWebImageConfiguredV1, 0, false, 80, 10000), 10000,
			[]string{"set by the service's configured port", "declares TCP ports (80)"}},
		{"a configured port and no other declared", web(appv1alpha1.PortModeWebImageConfiguredV1, 0, false, 10000), 10000,
			[]string{"declares no other TCP port", "0.0.0.0"}},
	} {
		hint := imagePortStallHint(tc.app, tc.port)
		for _, want := range append(tc.want, "create a background worker instead") {
			if !strings.Contains(hint, want) {
				t.Errorf("%s: hint %q lacks %q", tc.name, hint, want)
			}
		}
		if strings.Contains(hint, "HTTP listener") {
			t.Errorf("%s: hint %q sends a process that listens nowhere to the HTTP listener", tc.name, hint)
		}
	}

	// The assembled text for a service whose discovery found no HTTP listener
	// says so, and says no more than it knows. One that fell back, and one
	// still looking, which the diagnosis meets only at its budget
	// (w8-routine/m818), found none; one that found a port, or that names its
	// own, has nothing to say about it.
	for selection, unfound := range map[string]bool{
		appv1alpha1.HTTPSelectionFallback: true, "": true, appv1alpha1.HTTPSelectionDetected: false,
	} {
		app := web(appv1alpha1.PortModeWebImageV1, 0, true, 10000)
		app.Status.ImageNetwork.HTTPSelection = selection
		note := imageStallNote(app, 10000)
		if said := strings.Contains(note, "No port answered HTTP during startup discovery."); said != unfound || strings.Contains(note, "set PORT to the HTTP listener") {
			t.Errorf("selection %q: note = %q", selection, note)
		}
	}
	if plain := imageStallNote(web(appv1alpha1.PortModeWebImageConfiguredV1, 0, false, 10000), 10000); strings.Contains(plain, "startup discovery") {
		t.Errorf("a configured port mentions discovery: %q", plain)
	}
	// A PORT the service sets is Render's PORT case, whose fix offers no
	// background worker: the service means to serve on it (w8/416).
	if got := imagePortStallHint(web(appv1alpha1.PortModeWebImageV1, 9999, false, 80, 9999), 9999) +
		envPortStallHint(web(appv1alpha1.PortModeWebImageV1, 9999, false, 80, 9999), 9999); !strings.Contains(got, "update the PORT environment variable") ||
		strings.Contains(got, "background worker") {
		t.Errorf("a PORT variable the image does not declare: hint %q", got)
	}
	// An HTTP health check is about the path, not the listener: no hint at all.
	checked := web(appv1alpha1.PortModeWebImageV1, 0, true, 10000)
	checked.Spec.HealthCheckPath = "/healthz"
	if got := imagePortStallHint(checked, 10000); got != "" {
		t.Errorf("an HTTP health check got a listener hint: %q", got)
	}
}

// w8-routine/431: a web image service with no port of its own is given
// Render's PORT whatever its image declares (w4/615), and a listener there is
// served (w8-routine/m818), so a closed primary tells it to bind that PORT and
// still names the declared ports. A network resolved before w4/615 gave the
// process its primary as PORT, so that is the PORT it names. A private image
// service's PORT is its primary, and its hint is unchanged.
func TestImagePortStallHintNamesTheWebServicesPORT(t *testing.T) {
	app := func(typ, mode string, primary, process int32, ports ...int32) *appv1alpha1.App {
		return projectionApp(func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.PortMode = typ, mode
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "i", Revision: "r", PrimaryPort: primary, ProcessPort: process, Ports: ports}
		})
	}
	for _, tc := range []struct {
		name      string
		app       *appv1alpha1.App
		port      int
		want, not []string
	}{
		{"web image, EXPOSE 3000", app(appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1, 3000, 10000, 3000), 3000,
			[]string{"port 3000, the primary port selected from the image's declared TCP ports (3000)", "bind host 0.0.0.0 on the port in PORT (10000)",
				"or on one of the image's declared ports", "create a background worker instead"},
			[]string{"set the service's port"}},
		{"web image, several declared", app(appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1, 80, 10000, 80, 8080), 80,
			[]string{"declared TCP ports (80, 8080)", "the port in PORT (10000)"}, nil},
		{"web image resolved before w4/615", app(appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1, 3000, 0, 3000), 3000,
			[]string{"the port in PORT (3000)"}, []string{"10000"}},
		{"private image", app(appv1alpha1.TypePrivateService, appv1alpha1.PortModeImageV1, 8123, 0, 8123, 9000), 8123,
			[]string{"declared TCP ports (8123, 9000). Bind the server to 0.0.0.0 on one of those ports, or set the PORT environment variable to the port it listens on."},
			[]string{"service's port", "Settings", "port in PORT"}},
	} {
		hint := imagePortStallHint(tc.app, tc.port)
		for _, want := range tc.want {
			if !strings.Contains(hint, want) {
				t.Errorf("%s: hint %q lacks %q", tc.name, hint, want)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(hint, not) {
				t.Errorf("%s: hint %q contains %q", tc.name, hint, not)
			}
		}
	}
}
