/*
Copyright 2027.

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
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/bex-co/bex/lego/operator/internal/healthprobe"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// kubeletCheckParams is imageVolumeParams, production's form, on an operator
// with BEX_KUBELET_HEALTH_CHECK on.
func kubeletCheckParams() deploymentParams {
	p := imageVolumeParams()
	p.kubeletHealthCheck = true
	return p
}

// With BEX_KUBELET_HEALTH_CHECK only who asks a running app changes
// (w8-routine/m1010): the kubelet, for the helper's path, port, Host and
// User-Agent, on the same periods, thresholds and timeout. The startup check,
// the drain and the rest of the template stay the helper's.
func TestKubeletHealthCheckChangesOnlyWhoAsksARunningApp(t *testing.T) {
	old := project(httpHealthApp(), imageVolumeParams())
	dep := project(httpHealthApp(), kubeletCheckParams())
	was, app := appContainerOf(t, old), appContainerOf(t, dep)

	want := corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
		Path: "/cgi-bin/health", Port: intstr.FromInt(8080), Scheme: corev1.URISchemeHTTP,
		HTTPHeaders: []corev1.HTTPHeader{
			{Name: "Host", Value: "shop-x1." + probeTestBaseDomain},
			{Name: "User-Agent", Value: healthprobe.UserAgent},
		},
	}}
	for name, probe := range map[string][2]*corev1.Probe{
		"readiness": {was.ReadinessProbe, app.ReadinessProbe},
		"liveness":  {was.LivenessProbe, app.LivenessProbe},
	} {
		if !apiequality.Semantic.DeepEqual(probe[1].ProbeHandler, want) {
			t.Errorf("%s asks %+v, want the kubelet's GET %+v", name, probe[1].ProbeHandler, want.HTTPGet)
		}
		probe[1].ProbeHandler = probe[0].ProbeHandler
		if !apiequality.Semantic.DeepEqual(probe[1], probe[0]) {
			t.Errorf("%s timing = %+v, want the helper's %+v", name, probe[1], probe[0])
		}
	}
	// The two handlers written back above were the only difference.
	if !equalPodTemplate(dep.Spec.Template, old.Spec.Template) {
		t.Errorf("the setting changed more than the running app's checks:\n%+v\nwant\n%+v", dep.Spec.Template.Spec, old.Spec.Template.Spec)
	}
}

// The kubelet asks only what it can: a path on a port the release knows. Every
// other check stays as it is without the setting.
func TestKubeletHealthCheckOnlyForAPathOnAKnownPort(t *testing.T) {
	for name, tc := range map[string]struct {
		app    *appv1alpha1.App
		mutate func(*deploymentParams)
	}{
		"no path":                   {httpHealthApp(func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "" }), nil},
		"private service":           {httpHealthApp(func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Expose = appv1alpha1.TypePrivateService, false }), nil},
		"worker":                    {httpHealthApp(), func(p *deploymentParams) { p.worker = true }},
		"a path the helper refuses": {httpHealthApp(func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "//elsewhere/health" }), nil},
		"no helper image":           {httpHealthApp(), func(p *deploymentParams) { p.healthProbeImage, p.healthProbeImageVolume = "", false }},
		"the port is being discovered": {httpHealthApp(func(a *appv1alpha1.App) {
			a.Spec.Image = "ghcr.io/example/app:v1"
			a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Ports: []int32{8080}}
		}), func(p *deploymentParams) { p.discoveryCheck, p.discoveryPorts = true, []int32{8080} }},
	} {
		off, on := imageVolumeParams(), kubeletCheckParams()
		if tc.mutate != nil {
			tc.mutate(&off)
			tc.mutate(&on)
		}
		without, with := project(tc.app, off), project(tc.app, on)
		if name == "the port is being discovered" {
			// applyDeploymentSpec decides the discovery check from the App; project it as decided.
			projectDeployment(without, tc.app, off, "")
			projectDeployment(with, tc.app, on, "")
			if _, ok := healthProbeDiscoveryPorts(appContainerOf(t, with).ReadinessProbe.Exec); !ok {
				t.Fatalf("%s: readiness = %+v, want the helper's discovery check", name, appContainerOf(t, with).ReadinessProbe.ProbeHandler)
			}
		}
		if !equalPodTemplate(with.Spec.Template, without.Spec.Template) {
			t.Errorf("%s: the setting changed the template's checks to %+v", name, appContainerOf(t, with).ReadinessProbe)
		}
	}
}

// Turning the setting on or off, or a new operator image with it, rolls no
// service: each stored form, one from before the helper included, stays until
// a deploy, restart or settings change, which takes the current one.
func TestKubeletHealthCheckIsAdoptedOnTheNextRollNotOnUpgrade(t *testing.T) {
	startsOnce := imageVolumeParams() // the startup check before w8-routine/m1009
	startsOnce.startupOnce = true
	for name, before := range map[string]deploymentParams{
		"asked by the helper":               imageVolumeParams(),
		"asked by the kubelet":              kubeletCheckParams(),
		"the helper from an installer":      execParams(),
		"the startup check of every second": startsOnce,
		"before the helper":                 probeParams(),
	} {
		stored := project(httpHealthApp(), before)
		if name == "the startup check of every second" && !storedStartupChecksOnce(stored.Spec.Template.Spec) {
			t.Fatalf("%s: the stored template has the current startup check", name)
		}
		for _, on := range []bool{true, false} {
			after := imageVolumeParams()
			after.kubeletHealthCheck = on
			for _, image := range []string{probeTestImage, "ghcr.io/bex-co/bex@sha256:2222"} {
				after.healthProbeImage = image
				upgraded := stored.DeepCopy()
				applyDeploymentSpec(upgraded, httpHealthApp(), after)
				if !equalPodTemplate(upgraded.Spec.Template, stored.Spec.Template) {
					t.Errorf("%s: an operator at %s with the setting %v changed an unchanged template; that rolls every such service at once", name, image, on)
				}
			}

			next := stored.DeepCopy()
			applyDeploymentSpec(next, httpHealthApp(restartedAt("2027-01-02T00:00:00Z")), after)
			if got := storedKubeletHealthCheck(next.Spec.Template.Spec); got != on {
				t.Errorf("%s: after a restart with the setting %v the kubelet asks = %v", name, on, got)
			}
		}
	}
}

// What reads a stored template's check back reads the same path, port and Host
// whoever asks, and the drain still runs the helper's own check.
func TestKubeletHealthCheckReadsBackLikeTheHelpers(t *testing.T) {
	old := project(httpHealthApp(), imageVolumeParams())
	dep := project(httpHealthApp(), kubeletCheckParams())
	was, app := appContainerOf(t, old), appContainerOf(t, dep)
	for name, probe := range map[string]*corev1.Probe{"readiness": app.ReadinessProbe, "liveness": app.LivenessProbe} {
		if path, port, ok := probeGET(probe); !ok || path != "/cgi-bin/health" || port != "8080" {
			t.Errorf("%s: probeGET = %q %q %v", name, path, port, ok)
		}
		if kind := healthCheckKind(probe); kind != healthprobe.HTTPFailed {
			t.Errorf("%s: a failure is worded %q", name, kind)
		}
	}
	if got := probedHealthCheckPath(app); got == nil || *got != "/cgi-bin/health" {
		t.Errorf("probedHealthCheckPath = %v", got)
	}
	if host, ok := retainedProbeHost(dep.Spec.Template, httpHealthApp()); !ok || host != "shop-x1."+probeTestBaseDomain {
		t.Errorf("retainedProbeHost = %q %v", host, ok)
	}
	if !slices.Equal(app.Lifecycle.PreStop.Exec.Command, was.Lifecycle.PreStop.Exec.Command) {
		t.Errorf("drain = %v, want the helper's check %v", app.Lifecycle.PreStop.Exec.Command, was.Lifecycle.PreStop.Exec.Command)
	}
}

// The operator's setting reaches the Deployment a release is written as.
func TestKubeletHealthCheckSettingReachesARelease(t *testing.T) {
	for _, on := range []bool{true, false} {
		app := httpHealthApp(func(a *appv1alpha1.App) { a.Spec.Image, a.Spec.Port = "ghcr.io/example/app:v1", 8080 })
		r, store, nn := lifecycleFixture(t, app)
		r.BackupHelperImage, r.HealthProbeImageVolume, r.KubeletHealthCheck = probeTestImage, true, on
		for range 3 {
			reconcileOnce(t, r, nn)
		}
		var dep appsv1.Deployment
		if err := store.Get(t.Context(), nn, &dep); err != nil {
			t.Fatal(err)
		}
		if got := storedKubeletHealthCheck(dep.Spec.Template.Spec); got != on {
			t.Errorf("BEX_KUBELET_HEALTH_CHECK=%v: the kubelet asks = %v, readiness %+v", on, got, appContainerOf(t, &dep).ReadinessProbe)
		}
	}
}
