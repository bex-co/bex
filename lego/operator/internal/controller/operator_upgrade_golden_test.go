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
	"encoding/hex"
	"encoding/json"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// An operator release must not open a release or roll a pod for an App
// nobody deployed. The operator keeps no adapter for a fingerprint or a pod
// template an older operator wrote (w22/m1226): every App on the cluster was
// made by an operator that computes them as this one does. These goldens
// were computed by the operator of bc15649116, before w22/m1226 deleted
// those adapters, so a change that moves what an untouched App fingerprints
// or projects fails here, before it reaches the fleet. A change that running
// services keep out of until their next deploy (keepStoredTemplate) moves the
// golden and keeps the one before it as "was", which the operator must leave
// as it is stored.

// TestReleaseFingerprintsHoldAcrossOperatorReleases pins the release-v2
// fingerprints of one App of each kind the identity treats apart: a native
// web service, a native cron job (whose command is operational), a static
// site and a health-checked image with a disk.
func TestReleaseFingerprintsHoldAcrossOperatorReleases(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		spec                               appv1alpha1.AppSpec
		artifact, release, settings, build string
	}{
		{
			name: "native web service",
			spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeWebService, Repo: "https://github.com/render-examples/express-hello-world", Branch: "main",
				Builder: "native", Runtime: "node", BuildCommand: "npm install", StartCommand: "npm start",
				Port: 3000, Tier: "starter", Env: []appv1alpha1.EnvVar{{Name: "GREETING", Value: "hello"}},
				EnvFromSecret: "web-env", RestartedAt: "2026-12-26T00:00:00Z",
			},
			artifact: "artifact-v1:5aae2b05bfdcaa442d6a51feb6fffbe10dc39e5f1d1bf1086c406f499ebb86e6",
			release:  "release-v2:b14415a25a26d66bcc727a2796edafce257a5269d1a42d7c0624e4c89f9ae91e",
			settings: "release-v2:cc56615818cc6f05759c88b559181fde67eb6be3e8b9a5d507efa901f067ccc4",
			build:    "build-v1:f45907551beee201f8ec75ad8f9467cc579ce073c16111849032992561ebe92c",
		},
		{
			name: "native cron job",
			spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeCronJob, Repo: "https://github.com/render-examples/cron", Builder: "native",
				Runtime: "python", BuildCommand: "pip install -r requirements.txt", Command: "python job.py",
				Schedule: "*/5 * * * *", Tier: "starter",
			},
			artifact: "artifact-v1:a9154d21ce25c354e155b9882c3e4ff83445aba4ba296522be1feda6b677d194",
			release:  "release-v2:1c4fd171ec971da3773c5d63e2584448fa713f0ea32fd6ee06271163dfe425b2",
			settings: "release-v2:1c4fd171ec971da3773c5d63e2584448fa713f0ea32fd6ee06271163dfe425b2",
			build:    "build-v1:a9154d21ce25c354e155b9882c3e4ff83445aba4ba296522be1feda6b677d194",
		},
		{
			name: "static site",
			spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/render-examples/create-react-app", Branch: "main",
				BuildCommand: "npm install && npm run build", PublishPath: "build",
			},
			artifact: "artifact-v1:b94825a82e164afea189f6968f0b09a5cb2a4ad350719dc0c0630de1a34d4275",
			release:  "release-v2:3fbc2fe538e38a89b402df6aa4e6108c46d97f658231d21fee1c71731e0f59d5",
			settings: "release-v2:3fbc2fe538e38a89b402df6aa4e6108c46d97f658231d21fee1c71731e0f59d5",
			build:    "build-v1:b94825a82e164afea189f6968f0b09a5cb2a4ad350719dc0c0630de1a34d4275",
		},
		{
			name: "health-checked image with a disk",
			spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeWebService, Image: "nginx:1.27", Port: 80, Tier: "standard",
				HealthCheckPath: "/healthz", MaxShutdownDelaySeconds: new(int32(60)),
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
			artifact: "artifact-v1:425f67ea157483d7242161136370b08c353a3558b4bbef668b45b16906a3ecc7",
			release:  "release-v2:d8b76e03957bdcfb88e14653430ceb3b35597b71f86bff887eb5b09be4bbd868",
			settings: "release-v2:d8b76e03957bdcfb88e14653430ceb3b35597b71f86bff887eb5b09be4bbd868",
			build:    "build-v1:425f67ea157483d7242161136370b08c353a3558b4bbef668b45b16906a3ecc7",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := desiredAppReleaseIdentity(tc.spec)
			for _, got := range []struct{ what, got, want string }{
				{"artifact fingerprint", id.artifact, tc.artifact},
				{"release fingerprint", id.release, tc.release},
				{"settings fingerprint", releaseSettingsFingerprint(tc.spec), tc.settings},
				{"build settings fingerprint", buildSettingsFingerprint(tc.spec), tc.build},
			} {
				if got.got != got.want {
					t.Errorf("%s = %q, want %q: every App of this shape would open a release on the operator's upgrade", got.what, got.got, got.want)
				}
			}
		})
	}
}

// TestPodTemplatesHoldAcrossOperatorReleases pins the pod template the
// operator projects for one App of each kind that runs a Deployment, by the
// SHA-256 of its JSON, and checks that projecting it again over the stored
// template changes nothing. A case with "was" does the same over the template
// operators before w8-routine/m1009 wrote.
func TestPodTemplatesHoldAcrossOperatorReleases(t *testing.T) {
	const helper = "zot.local:5000/bex-backup-helper@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	params := func(p deploymentParams) deploymentParams {
		p.image, p.port, p.baseDomain = "zot.local:5000/tea-x/svc:gen-3@sha256:aaaa", 10000, "onbex.co"
		p.healthProbeImage, p.diskChownImage, p.renderAPIURL = helper, helper, "https://api.bex.co/v1"
		p.pullSecrets = []corev1.LocalObjectReference{{Name: "svc-pull"}}
		p.platform.gitCommit = "0123456789abcdef0123456789abcdef01234567"
		return p
	}
	app := func(name string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-x"}, Spec: spec}
	}
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		p    deploymentParams
		want string
		was  string
	}{
		{
			name: "free native web service, TCP check",
			app: app("web-free", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "free", Port: 10000,
				Repo: "https://github.com/acme/web", Builder: "native", Runtime: "node", StartCommand: "npm start", Subdomain: "web-free",
				Env: []appv1alpha1.EnvVar{{Name: "GREETING", Value: "hello"}}, EnvFromSecret: "web-free-env"}),
			p:    params(deploymentParams{replicas: 1, webConcurrency: 1}),
			want: "e0df796fab021aa208e0fda706cc92463d989538ee555efa48ce6a4d9dc5845b",
			was:  "c187d1604ce6dc3d892e16c69f23044ad3446915f524cebf98c33505269bb9e6",
		},
		{
			name: "paid web service with a health check path and a custom domain",
			app: app("web-paid", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "standard", Port: 10000,
				Image: "nginx:1.27", HealthCheckPath: "/healthz", MaxShutdownDelaySeconds: new(int32(45)), Subdomain: "web-paid",
				Hosts: []string{"www.example.com"}, Replicas: 3}),
			p:    params(deploymentParams{replicas: 3, verifyImage: true}),
			want: "b5c931fae66e1cd59f6b89f09374b04286b4b03fddcc831c3d8fdd7e4f21820c",
			was:  "fae540ef1b3a175a8b8c96c2df23287b7f332336fd33479ec311f1252598c1ff",
		},
		{
			name: "private service with a saved health check path",
			app: app("pserv", appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Tier: "starter", Port: 10000,
				Image: "redis:7", HealthCheckPath: "/ignored"}),
			p:    params(deploymentParams{replicas: 2}),
			want: "a2ff9d1a5d785aa8c07fc694fc4077861751a3440c8f672ded4ec0af0b04a27e",
		},
		{
			name: "background worker",
			app: app("worker", appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Tier: "starter",
				Repo: "https://github.com/acme/worker", Builder: "native", Runtime: "python", StartCommand: "python worker.py"}),
			p:    params(deploymentParams{replicas: 2, worker: true}),
			want: "eb0fcb0380c7ff2ea443efadcffca7f5e2d0af73511f246894d0d6b121c81c3f",
		},
		{
			name: "web service with a disk and a non-root image",
			app: app("disk-web", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "starter", Port: 10000,
				Image: "ghcr.io/acme/app:1", Subdomain: "disk-web",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}}),
			p:    params(deploymentParams{replicas: 1, diskNode: "node-1", diskOwner: &diskOwnership{uid: 1000, gid: 1000}}),
			want: "ad46a57f3f803b49b455a91f6632aef7496993b8c055869296aa7dc4e73b66b5",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: tc.app.Name, Namespace: tc.app.Namespace}}
			applyDeploymentSpec(dep, tc.app, tc.p)
			raw, err := json.Marshal(dep.Spec.Template)
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != tc.want {
				t.Errorf("pod template sha256 = %x, want %s: every App of this shape would roll on the operator's upgrade. Template:\n%s", sum, tc.want, raw)
			}
			applyDeploymentSpec(dep, tc.app, tc.p)
			if again, _ := json.Marshal(dep.Spec.Template); string(again) != string(raw) {
				t.Errorf("projecting over the stored template moved it:\n%s\nwant\n%s", again, raw)
			}
			if tc.was == "" {
				return
			}
			stored := dep.DeepCopy()
			asBeforeCPULimits(&stored.Spec.Template)
			before, err := json.Marshal(stored.Spec.Template)
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(before); hex.EncodeToString(sum[:]) != tc.was {
				t.Fatalf("the earlier template's sha256 = %x, want %s. Template:\n%s", sum, tc.was, before)
			}
			applyDeploymentSpec(stored, tc.app, tc.p)
			if kept, _ := json.Marshal(stored.Spec.Template); string(kept) != string(before) {
				t.Errorf("the operator's upgrade rolls a running service: its template became\n%s\nwant it kept as\n%s", kept, before)
			}
			restarted := tc.app.DeepCopy()
			restarted.Spec.RestartedAt = "2027-01-02T00:00:00Z"
			applyDeploymentSpec(stored, restarted, tc.p)
			fresh := &appsv1.Deployment{ObjectMeta: stored.ObjectMeta}
			applyDeploymentSpec(fresh, restarted, tc.p)
			if !equalPodTemplate(stored.Spec.Template, fresh.Spec.Template) {
				t.Error("a restart does not take the current CPU limit and startup check")
			}
		})
	}
}

// asBeforeCPULimits turns a template this operator projects into the one
// operators before w8-routine/m1009 projected for the same App: the CPU limit
// is the plan's, and the helper's startup check is one process a second.
func asBeforeCPULimits(template *corev1.PodTemplateSpec) {
	for _, containers := range [][]corev1.Container{template.Spec.InitContainers, template.Spec.Containers} {
		for i := range containers {
			if r := containers[i].Resources; r.Limits != nil {
				r.Limits[corev1.ResourceCPU] = r.Requests[corev1.ResourceCPU]
			}
		}
	}
	probe := template.Spec.Containers[0].StartupProbe
	if probe == nil || probe.Exec == nil {
		return
	}
	command := probe.Exec.Command
	probe.Exec.Command = command[:len(command)-2]
	probe.TimeoutSeconds, probe.FailureThreshold = healthCheckTimeoutSeconds, healthCheckStartupFailureThreshold
}
