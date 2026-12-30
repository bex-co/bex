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
	"slices"
	"strconv"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/healthprobe"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m350: a first web image release discovering its HTTP port checks any open
// port with the helper, pins no container port, and keeps that template when
// discovery moves the primary and when the release goes live. So does a
// release over a serving one while it discovers its port (w4/m320: the hold,
// not the probe, keeps it out of traffic, and discovery does not roll it
// again). A release whose port is already known, a service with a Health Check
// Path or an edge cache, and an operator without its own image keep the
// port-bound probe.
func TestFirstWebImageReleaseChecksAnyOpenPort(t *testing.T) {
	first := func() *appv1alpha1.App {
		app := webImageApp(1)
		app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", Revision: releaseRevision(app), PrimaryPort: 80, Ports: []int32{80}, ProcessPort: 10000}
		return app
	}
	params := func(port int) deploymentParams {
		p := execParams()
		p.port = port
		return p
	}
	app := first()
	dep := project(app, params(80))
	c := appContainerOf(t, dep)
	if len(c.Ports) != 0 {
		t.Fatalf("container ports = %+v, want none while discovery may move the primary", c.Ports)
	}
	for _, probe := range probesOf(c) {
		if !healthProbeChecksOpenPort(probe.Exec) || !slices.Contains(probe.Exec.Command, "18012,18013,19099") {
			t.Fatalf("probe = %+v, want the any-open-port helper skipping bex's reserved ports", probe.ProbeHandler)
		}
	}
	if got := probedHealthCheckPath(c); got == nil || *got != "" {
		t.Errorf("probedHealthCheckPath = %v, want the default check's empty path", got)
	}
	if len(dep.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("init containers = %+v, want the helper installer", dep.Spec.Template.Spec.InitContainers)
	}
	stored := dep.Spec.Template.DeepCopy()

	// Discovery picks 10000, then the release goes live: one template.
	network := app.Status.ImageNetwork
	network.PrimaryPort, network.Ports, network.HTTPSelection = 10000, []int32{80, 10000}, appv1alpha1.HTTPSelectionDetected
	applyDeploymentSpec(dep, app, params(10000))
	app.Status.ActiveRevision, app.Status.ServingNetwork = releaseRevision(app), network.DeepCopy()
	applyDeploymentSpec(dep, app, params(10000))
	if !apiequality.Semantic.DeepEqual(dep.Spec.Template, *stored) {
		t.Fatalf("the first release's template changed:\n%+v\nwant\n%+v", appContainerOf(t, dep), stored.Spec.Containers[0])
	}
	// An operator upgrade keeps the helper image the release was installed from.
	upgraded := params(10000)
	upgraded.healthProbeImage = "ghcr.io/bex-co/bex@sha256:2222"
	applyDeploymentSpec(dep, app, upgraded)
	if !apiequality.Semantic.DeepEqual(dep.Spec.Template, *stored) {
		t.Fatal("an operator upgrade rolled the served first release")
	}

	// The next release has a known port: the TCP probe on it, as before.
	next := app.DeepCopy()
	next.Status.ReleaseGeneration = 2
	next.Status.ImageNetwork.Revision = releaseRevision(next)
	for _, probe := range probesOf(appContainerOf(t, project(next, params(10000)))) {
		if probe.TCPSocket == nil || probe.TCPSocket.Port.IntValue() != 10000 {
			t.Fatalf("next release probe = %+v, want TCP on 10000", probe.ProbeHandler)
		}
	}

	// A release over a serving one that discovers its port checks the same way.
	over := first()
	over.Status.ActiveRevision = "rev-0"
	over.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:0", Revision: "rev-0", PrimaryPort: 80, Ports: []int32{80}, HTTPSelection: appv1alpha1.HTTPSelectionDetected}
	overDep := project(over, params(80))
	for _, probe := range probesOf(appContainerOf(t, overDep)) {
		if !healthProbeChecksOpenPort(probe.Exec) {
			t.Fatalf("release over a serving one: probe = %+v, want the any-open-port check", probe.ProbeHandler)
		}
	}
	overStored := overDep.Spec.Template.DeepCopy()
	over.Status.ImageNetwork.PrimaryPort, over.Status.ImageNetwork.Ports, over.Status.ImageNetwork.HTTPSelection = 10000, []int32{80, 10000}, appv1alpha1.HTTPSelectionDetected
	applyDeploymentSpec(overDep, over, params(10000))
	if !apiequality.Semantic.DeepEqual(overDep.Spec.Template, *overStored) {
		t.Fatalf("discovery rolled the release over a serving one:\n%+v\nwant\n%+v", appContainerOf(t, overDep), overStored.Spec.Containers[0])
	}

	for name, mutate := range map[string]func(*appv1alpha1.App, *deploymentParams){
		"a release over a serving one with a retained port": func(a *appv1alpha1.App, _ *deploymentParams) {
			a.Status.ActiveRevision = "rev-0"
			a.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionRetained
		},
		"a Health Check Path":    func(a *appv1alpha1.App, _ *deploymentParams) { a.Spec.HealthCheckPath = "/health" },
		"no helper image":        func(_ *appv1alpha1.App, p *deploymentParams) { p.healthProbeImage = "" },
		"the service's own PORT": func(a *appv1alpha1.App, _ *deploymentParams) { a.Status.EnvPort = 8080 },
	} {
		app, p := first(), params(80)
		mutate(app, &p)
		for _, probe := range probesOf(project(app, p).Spec.Template.Spec.Containers[0]) {
			if healthProbeChecksOpenPort(probe.Exec) {
				t.Errorf("%s: probe checks any open port, want the port-bound check", name)
			}
		}
	}
}

// discoveryCheck reports whether every probe of c checks path on the port
// discovery would choose, trying declared first, and returns those ports.
func discoveryCheckOf(t *testing.T, c corev1.Container, path string) []int32 {
	t.Helper()
	var declared []int32
	for i, probe := range probesOf(c) {
		ports, ok := healthProbeDiscoveryPorts(probe.Exec)
		got, _, port, _ := healthProbeExecArgs(probe.Exec)
		if !ok || got != path || port != 0 || !slices.Contains(probe.Exec.Command, "18012,18013,19099") {
			t.Fatalf("probe %d = %+v, want the helper checking %s on the port discovery would choose, bex's reserved ports aside", i, probe.ProbeHandler, path)
		}
		declared = ports
	}
	return declared
}

// w22/m1236: a web image release with a Health Check Path whose HTTP port is
// being discovered checks its path on the port discovery would choose, naming
// no port and pinning no container port, so its template is the same before
// and after the port is chosen: on a first release, a rolling one and a
// Recreate one, whether the port chosen was declared or not. The ports it
// tries first stay those its template was projected with. A later release
// whose port is known checks it by number again.
func TestWebImageReleaseWithAPathChecksThePortDiscoveryWouldChoose(t *testing.T) {
	release := func(mutate func(*appv1alpha1.App)) *appv1alpha1.App {
		app := webImageApp(1)
		app.Spec.HealthCheckPath = "/health"
		app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", Revision: releaseRevision(app), PrimaryPort: 3000, Ports: []int32{3000, 3030}, ProcessPort: 10000}
		if mutate != nil {
			mutate(app)
		}
		return app
	}
	params := func(port int) deploymentParams {
		p := execParams()
		p.port = port
		return p
	}
	for _, shape := range []struct {
		name   string
		mutate func(*appv1alpha1.App)
	}{
		{"a first release", nil},
		{"a rolling release", func(a *appv1alpha1.App) {
			a.Status.ActiveRevision = "rev-0"
			a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:0", Revision: "rev-0", PrimaryPort: 3030, Ports: []int32{3000, 3030}, HTTPSelection: appv1alpha1.HTTPSelectionDetected}
		}},
		{"a Recreate release", func(a *appv1alpha1.App) {
			a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1}
		}},
	} {
		for _, chosen := range []int32{3030, 10000} {
			t.Run(shape.name+", "+strconv.Itoa(int(chosen))+" chosen", func(t *testing.T) {
				app := release(shape.mutate)
				dep := project(app, params(3000))
				if recreate := dep.Spec.Strategy.Type == appsv1.RecreateDeploymentStrategyType; recreate != (app.Spec.Disk != nil) {
					t.Fatalf("strategy = %s for a disk %v", dep.Spec.Strategy.Type, app.Spec.Disk)
				}
				c := appContainerOf(t, dep)
				if len(c.Ports) != 0 {
					t.Fatalf("container ports = %+v, want none while discovery may move the primary", c.Ports)
				}
				if declared := discoveryCheckOf(t, c, "/health"); !slices.Equal(declared, []int32{3000, 3030}) {
					t.Fatalf("declared ports = %v, want the image's 3000,3030", declared)
				}
				if got := probedHealthCheckPath(c); got == nil || *got != "/health" {
					t.Errorf("probedHealthCheckPath = %v, want /health", got)
				}
				stored := dep.Spec.Template.DeepCopy()

				if !chooseWebHTTPPort(app.Status.ImageNetwork, chosen, appv1alpha1.HTTPSelectionDetected) {
					t.Fatal("the port was not chosen")
				}
				applyDeploymentSpec(dep, app, params(int(chosen)))
				app.Status.ActiveRevision, app.Status.ServingNetwork = releaseRevision(app), app.Status.ImageNetwork.DeepCopy()
				applyDeploymentSpec(dep, app, params(int(chosen)))
				if !apiequality.Semantic.DeepEqual(dep.Spec.Template, *stored) {
					t.Fatalf("choosing %d changed the template:\n%+v\nwant\n%+v", chosen, appContainerOf(t, dep), stored.Spec.Containers[0])
				}

				// The next release of the same image keeps the port chosen
				// and checks it by number.
				next := app.DeepCopy()
				next.Generation, next.Status.ReleaseGeneration = 2, 2
				next.Status.ImageNetwork.Revision = releaseRevision(next)
				nc := appContainerOf(t, project(next, params(int(chosen))))
				for _, probe := range probesOf(nc) {
					path, _, port, ok := healthProbeExecArgs(probe.Exec)
					if _, discovers := healthProbeDiscoveryPorts(probe.Exec); !ok || discovers || path != "/health" || port != int(chosen) {
						t.Fatalf("next release probe = %+v, want check --port %d", probe.ProbeHandler, chosen)
					}
				}
				if !slices.ContainsFunc(nc.Ports, func(p corev1.ContainerPort) bool { return p.ContainerPort == chosen }) {
					t.Fatalf("next release container ports = %+v, want them pinned with %d", nc.Ports, chosen)
				}
			})
		}
	}

	for name, mutate := range map[string]func(*appv1alpha1.App, *deploymentParams){
		"no Health Check Path": func(a *appv1alpha1.App, _ *deploymentParams) { a.Spec.HealthCheckPath = "" },
		"a known port": func(a *appv1alpha1.App, _ *deploymentParams) {
			a.Status.ImageNetwork.HTTPSelection = appv1alpha1.HTTPSelectionRetained
		},
		"no helper image":        func(_ *appv1alpha1.App, p *deploymentParams) { p.healthProbeImage = "" },
		"the service's own PORT": func(a *appv1alpha1.App, _ *deploymentParams) { a.Status.EnvPort = 8080 },
	} {
		app, p := release(nil), params(3000)
		mutate(app, &p)
		for _, probe := range probesOf(appContainerOf(t, project(app, p))) {
			if _, ok := healthProbeDiscoveryPorts(probe.Exec); ok {
				t.Errorf("%s: probe checks the port discovery would choose, want it unchanged", name)
			}
		}
	}
}

// w22/m1236: the readers of a check on the port discovery would choose read
// it as the HTTP check it is. Its stall names no port 0 while the port is
// being discovered and the port its release chose once it is (w22/176), a
// failure it printed reads as an HTTP check's, the release record keeps its
// path, the Host is kept for the release, and the drain runs the same check.
func TestTheDiscoveryCheckReadsAsAnHTTPCheck(t *testing.T) {
	handler := healthProbeDiscoveryHandler("/health", []int32{3000, 3030}, "web.onbex.co")
	probe := &corev1.Probe{ProbeHandler: handler, TimeoutSeconds: healthCheckTimeoutSeconds}

	for _, restarts := range []int32{0, 2} {
		text := probeStallText("startup", probe, 0, restarts)
		if want := appv1alpha1.OtherProbeStallReason("startup", restarts); text != want || strings.Contains(text, "port 0") {
			t.Errorf("stall after %d restarts while discovering = %q, want %q", restarts, text, want)
		}
		text = probeStallText("startup", probe, 3030, restarts)
		if want := appv1alpha1.ProbeStallReason("startup", false, "/health", "3030", restarts); text != want {
			t.Errorf("stall after %d restarts with 3030 chosen = %q, want %q", restarts, text, want)
		}
	}
	if kind := healthCheckKind(probe); kind != healthprobe.HTTPFailed {
		t.Errorf("kind = %q, want the HTTP check's", kind)
	}
	for message, want := range map[string]string{
		"Readiness probe failed: HTTP health check failed with status code 503":       "HTTP health check failed with status code 503",
		"Startup probe failed: HTTP health check failed: no open HTTP ports detected": "HTTP health check failed: no open HTTP ports detected",
		`Liveness probe failed: command "/bex-health/health-probe check" timed out`:   "HTTP health check failed (timed out after 5 seconds)",
	} {
		if got := healthCheckResultText(message, probe); got != want {
			t.Errorf("result of %q = %q, want %q", message, got, want)
		}
	}

	c := corev1.Container{Name: appContainerName, StartupProbe: probe, ReadinessProbe: probe, LivenessProbe: probe}
	if got := probedHealthCheckPath(c); got == nil || *got != "/health" {
		t.Errorf("release record path = %v, want /health", got)
	}
	app := webImageApp(1)
	stored := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: releaseRevision(app)}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{c}},
	}
	if host, ok := retainedProbeHost(stored, app); !ok || host != "web.onbex.co" {
		t.Errorf("retained Host = %q, %v; want web.onbex.co kept for the release", host, ok)
	}
	drain := healthProbeDrainHandler(handler, 60)
	if drain == nil || !slices.Equal(drain.Exec.Command[4:], handler.Exec.Command[1:]) {
		t.Fatalf("drain = %+v, want drain --seconds 60 running the same check", drain)
	}
}

// w22/m1236: a release that checked its path on the port discovery would
// choose keeps that check when a cancel restores it as the served release,
// though the release canceled over it would check a port by number: the
// restore is the served release's recorded template, probes included.
func TestCancelRestoresTheServedDiscoveryCheck(t *testing.T) {
	r, app := selectedReleaseFixture(t)
	live := materializeSelectedTestRelease(t, r, app)
	app.Status.ActiveRevision, app.Status.Image = "rev-3", "image:A"
	app.Generation = 4
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "4"
	app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "4"
	if err := r.Update(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	app.Status.ActiveRevision, app.Status.ReleaseGeneration, app.Status.Image = "rev-3", 3, "image:A"
	first := webImageApp(1)
	first.Spec.HealthCheckPath = "/health"
	first.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", PrimaryPort: 3000, Ports: []int32{3000, 3030}}
	served := project(first, execParams()).Spec.Template
	if _, ok := storedDiscoveryPorts(served.Spec); !ok {
		t.Fatal("the served release does not check the port discovery would choose")
	}
	if _, err := r.applyServingDeployment(t.Context(), app, live, deploymentParams{image: "image:A", port: 3030, replicas: 1}, served.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	c := appContainerOf(t, live)
	for i, probe := range probesOf(c) {
		if !apiequality.Semantic.DeepEqual(probe.ProbeHandler, served.Spec.Containers[0].StartupProbe.ProbeHandler) {
			t.Fatalf("probe %d = %+v, want the served release's own check", i, probe.ProbeHandler)
		}
	}
	if declared, _ := storedDiscoveryPorts(live.Spec.Template.Spec); !slices.Equal(declared, []int32{3000, 3030}) {
		t.Fatalf("declared = %v, want the served release's 3000,3030", declared)
	}
}

// w22/m1236: a first release that chose its port and then failed leaves the
// choice to the next release of the same image, which checks that port by
// number and pins it. A path changed while the port is still being
// discovered opens a release whose template checks the new path on the port
// discovery would choose.
func TestADiscoveredPortOrAChangedPathOpensItsOwnTemplate(t *testing.T) {
	p := execParams()
	first := webImageApp(1)
	first.Spec.HealthCheckPath = "/health"
	first.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", Revision: releaseRevision(first), PrimaryPort: 3000, Ports: []int32{3000, 3030}, ProcessPort: 10000}
	dep := project(first, p)

	t.Run("the next release after a failed first one", func(t *testing.T) {
		p := p
		p.port = 3030
		next := webImageApp(2)
		next.Spec.HealthCheckPath = "/health"
		failed := first.Status.ImageNetwork.DeepCopy()
		failed.ConfiguredPort = new(int32(0))
		chooseWebHTTPPort(failed, 3030, appv1alpha1.HTTPSelectionDetected)
		next.Status.ImageNetwork = failed
		fresh := &appv1alpha1.ImageNetworkStatus{Image: "img@sha256:1", Revision: releaseRevision(next), PrimaryPort: 3000, Ports: []int32{3000, 3030}, ProcessPort: 10000, ConfiguredPort: new(int32(0))}
		retainWebHTTPSelection(next, fresh, false)
		if fresh.HTTPSelection != appv1alpha1.HTTPSelectionDetected || fresh.PrimaryPort != 3030 {
			t.Fatalf("network = %+v, want the failed release's choice of 3030 kept", fresh)
		}
		next.Status.ImageNetwork = fresh
		rolled := dep.DeepCopy()
		applyDeploymentSpec(rolled, next, p)
		c := appContainerOf(t, rolled)
		for _, probe := range probesOf(c) {
			if _, discovers := healthProbeDiscoveryPorts(probe.Exec); discovers {
				t.Fatalf("probe = %+v, want check --port 3030", probe.ProbeHandler)
			}
			if path, _, port, ok := healthProbeExecArgs(probe.Exec); !ok || path != "/health" || port != 3030 {
				t.Fatalf("probe = %+v, want check --port 3030 --path /health", probe.ProbeHandler)
			}
		}
		if len(c.Ports) != 2 {
			t.Fatalf("container ports = %+v, want 3000 and 3030 pinned", c.Ports)
		}
	})

	t.Run("a changed path while the port is discovered", func(t *testing.T) {
		next := webImageApp(2)
		next.Spec.HealthCheckPath = "/ready"
		next.Status.ImageNetwork = first.Status.ImageNetwork.DeepCopy()
		next.Status.ImageNetwork.Revision = releaseRevision(next)
		rolled := dep.DeepCopy()
		applyDeploymentSpec(rolled, next, p)
		if got := rolled.Spec.Template.Labels[labelRevision]; got != releaseRevision(next) {
			t.Fatalf("revision = %q, want the new release's", got)
		}
		discoveryCheckOf(t, appContainerOf(t, rolled), "/ready")
	})
}
