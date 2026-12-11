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
	"path"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/healthprobe"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The SSH gateway execs the ssh-helper at v1alpha1.SSHHelperPath (w6/m996).
// The helper reaches a pod as one of bex's helpers in the directory mounted at
// healthProbeMountPath, from bex's image or the installer's copy, so the path
// the gateway names must be that directory and a name the installer copies.
func TestSSHHelperPathIsWhereThePodsMountIt(t *testing.T) {
	dir, name := path.Split(appv1alpha1.SSHHelperPath)
	if path.Clean(dir) != healthProbeMountPath || !slices.Contains(healthprobe.Helpers, name) {
		t.Fatalf("SSHHelperPath %q is not a helper (%v) in %s", appv1alpha1.SSHHelperPath, healthprobe.Helpers, healthProbeMountPath)
	}
}

// sshApp is a paid App of serviceType with no health path, so its pods carry
// bex's helpers for SSH alone; a disk takes its drain, and with it the
// helper's other use, away.
func sshApp(serviceType, tier string) *appv1alpha1.App {
	return projectionApp(func(a *appv1alpha1.App) {
		a.Spec.Type, a.Spec.Tier = serviceType, tier
		a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	})
}

// sshParams is the projection the reconciler makes for app on an operator
// that knows its image, a worker's included.
func sshParams(app *appv1alpha1.App, imageVolume bool) deploymentParams {
	p := execParams()
	p.worker = app.Spec.Type == appv1alpha1.TypeBackgroundWorker
	p.healthProbeImageVolume = imageVolume
	return p
}

// Every service SSH reaches carries bex's helpers, read-only, in either form
// the health probe uses, so `scp -s` and `sftp` find the ssh-helper there:
// a paid web service, private service and background worker. A Free service,
// and any service on an operator that does not know its image, carries none
// for SSH, which refuses them anyway.
func TestPaidServicesCarryTheSSHHelper(t *testing.T) {
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		want bool
	}{
		{"a paid web service with a disk", sshApp(appv1alpha1.TypeWebService, "starter"), true},
		{"a paid private service with a disk", sshApp(appv1alpha1.TypePrivateService, "standard"), true},
		{"a paid background worker", sshApp(appv1alpha1.TypeBackgroundWorker, "pro"), true},
		{"an untyped paid service, a web service", sshApp("", "starter"), true},
		{"a free web service with a disk", sshApp(appv1alpha1.TypeWebService, "free"), false},
		{"an untiered background worker", sshApp(appv1alpha1.TypeBackgroundWorker, ""), false},
	} {
		for form, imageVolume := range map[string]bool{"image volume": true, "installer": false} {
			dep := project(tc.app, sshParams(tc.app, imageVolume))
			got := helperForm(t, dep)
			if tc.want && got != form || !tc.want && got != "none" {
				t.Errorf("%s (%s cluster): helpers %s", tc.name, form, got)
			}
		}
	}
	unknown := sshApp(appv1alpha1.TypeBackgroundWorker, "pro")
	p := sshParams(unknown, false)
	p.healthProbeImage = ""
	if got := helperForm(t, project(unknown, p)); got != "none" {
		t.Errorf("an operator that does not know its image: helpers %s, want none", got)
	}
}

// The helpers carry nothing else into the pod for SSH's sake: a worker's
// probes and its plain preStop sleep stay as they were, so only the mount
// tells it apart.
func TestTheSSHHelperChangesNoWorkersProbeOrDrain(t *testing.T) {
	app := sshApp(appv1alpha1.TypeBackgroundWorker, "pro")
	p := sshParams(app, true)
	with := appContainerOf(t, project(app, p))
	p.healthProbeImage = ""
	without := appContainerOf(t, project(app, p))
	if with.ReadinessProbe != nil || with.LivenessProbe != nil || with.StartupProbe != nil {
		t.Fatalf("a worker gained probes: %+v", with)
	}
	with.VolumeMounts = slices.DeleteFunc(with.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == healthProbeVolumeName })
	if with.String() != without.String() {
		t.Fatalf("beyond its mount the helper changed the worker's container:\n%s\nvs\n%s", with.String(), without.String())
	}
}

// A paid service stored without bex's helpers gains them on its next deploy,
// restart or settings change, never on the operator upgrade that ships the
// ssh-helper: that would roll every paid service, and Recreate every disk one,
// at once. Until then its instances answer sftp with the redeploy message.
func TestTheSSHHelperIsAdoptedOnTheNextRollNotOnUpgrade(t *testing.T) {
	for _, serviceType := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeBackgroundWorker} {
		for form, imageVolume := range map[string]bool{"image volume": true, "installer": false} {
			app := sshApp(serviceType, "starter")
			p := sshParams(app, imageVolume)
			// What an operator from before the ssh-helper stored: a disk
			// service with no health path, or a worker, carried no helpers.
			before := p
			before.healthProbeImage = ""
			legacy := project(app, before)
			if got := helperForm(t, legacy); got != "none" {
				t.Fatalf("%s on a %s cluster: setup stored helpers %s", serviceType, form, got)
			}

			upgraded := legacy.DeepCopy()
			applyDeploymentSpec(upgraded, app, p)
			if !equalPodTemplate(upgraded.Spec.Template, legacy.Spec.Template) {
				t.Fatalf("%s on a %s cluster: the upgrade that ships the ssh-helper changed an unchanged service's template", serviceType, form)
			}

			restarted := app.DeepCopy()
			restarted.Spec.RestartedAt = "2026-12-11T00:00:00Z"
			next := legacy.DeepCopy()
			applyDeploymentSpec(next, restarted, p)
			if got := helperForm(t, next); got != form {
				t.Fatalf("%s on a %s cluster: the next roll carries helpers %s", serviceType, form, got)
			}
		}
	}
}
