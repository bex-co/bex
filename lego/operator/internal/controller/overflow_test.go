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
	"encoding/json"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The overflow pool (ADR053 § Overflow onto cpx, w22/m1231) takes only pods the
// cluster autoscaler can move back onto bex-tenant-0: an App's own web
// service, private service, background worker or cron job, on a plan with no
// serving pool, with no persistentVolumeClaim and no emptyDir. Every other pod
// would keep an overflow node from being handed back.

// overflowToleration is the one shape the admission policy admits.
var overflowToleration = corev1.Toleration{
	Key: "bex.co/overflow", Operator: corev1.TolerationOpEqual, Value: "true", Effect: corev1.TaintEffectNoSchedule,
}

func toleratesOverflow(spec corev1.PodSpec) bool {
	return slices.ContainsFunc(spec.Tolerations, func(t corev1.Toleration) bool { return t.Key == overflowToleration.Key })
}

// expectOverflow fails unless spec carries exactly the overflow toleration
// when want, and none of it otherwise.
func expectOverflow(t *testing.T, where string, spec corev1.PodSpec, want bool) {
	t.Helper()
	got := slices.DeleteFunc(slices.Clone(spec.Tolerations), func(t corev1.Toleration) bool { return t.Key != overflowToleration.Key })
	switch {
	case want && !equality.Semantic.DeepEqual(got, []corev1.Toleration{overflowToleration}):
		t.Errorf("%s: overflow tolerations = %v, want exactly %v", where, got, overflowToleration)
	case !want && len(got) > 0:
		t.Errorf("%s: carries %v; this pod would keep an overflow node from being handed back", where, got)
	}
}

func TestOverflowTolerationOnlyOnServicesTheAutoscalerCanMoveBack(t *testing.T) {
	const helper = "zot.local:5000/bex-backup-helper@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name   string
		app    func(*appv1alpha1.App)
		params func(*deploymentParams)
		want   bool
	}{
		{"free web service", func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, nil, true},
		{"private service", func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Tier = appv1alpha1.TypePrivateService, "starter" }, nil, true},
		{"background worker", func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeBackgroundWorker, "pro" },
			func(p *deploymentParams) { p.worker = true }, true},
		{"web service with a health check, helper from an image volume",
			func(a *appv1alpha1.App) { a.Spec.Tier, a.Spec.HealthCheckPath = "standard", "/healthz" },
			func(p *deploymentParams) { p.healthProbeImage, p.healthProbeImageVolume = helper, true }, true},
		{"web service with a health check, helper installed into an emptyDir",
			func(a *appv1alpha1.App) { a.Spec.Tier, a.Spec.HealthCheckPath = "standard", "/healthz" },
			func(p *deploymentParams) { p.healthProbeImage = helper }, false},
		{"web service with a disk", func(a *appv1alpha1.App) {
			a.Spec.Tier, a.Spec.Disk = "starter", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
		}, nil, false},
		{"pro-plus web service on its serving pool", func(a *appv1alpha1.App) { a.Spec.Tier = "pro-plus" }, nil, false},
		{"pro-ultra web service on its serving pool", func(a *appv1alpha1.App) { a.Spec.Tier = "pro-ultra" }, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := webParams()
			p.overflow = true
			if tc.params != nil {
				tc.params(&p)
			}
			spec := project(projectionApp(tc.app), p).Spec.Template.Spec
			expectOverflow(t, "deployment", spec, tc.want)
			if pool := tiers.Compute.ServingPool(projectionApp(tc.app).Spec.Tier); pool != "" &&
				!slices.ContainsFunc(spec.Tolerations, func(t corev1.Toleration) bool { return t.Key == execution.ServingPoolKey && t.Value == pool }) {
				t.Errorf("lost the serving pool's own toleration: %v", spec.Tolerations)
			}
		})
	}
}

// No platform workload beside the App's own takes the toleration: Postgres,
// Key Value, the edge cache tier, a build.
func TestOverflowTolerationOnNoPlatformWorkload(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	cluster, err := json.Marshal(cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", highAvailability: true}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cluster), "bex.co/overflow") || strings.Contains(string(cluster), "tolerations") {
		t.Errorf("a Postgres Cluster tolerates a pool taint: %s", cluster)
	}

	var valkey corev1.PodSpec
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-x"}}
	applyValkeyPodSpec(&valkey, kv, keyValueIntent{plan: tiers.ValkeyTier{ID: "standard", CPU: "500m", Memory: "1Gi", StorageGB: 1, Instances: 1},
		authSecretName: "a", platformSecretName: "p"})
	expectOverflow(t, "Key Value", valkey, false)

	edge := &appsv1.Deployment{}
	projectEdgeCacheTier(edge, projectionApp(func(a *appv1alpha1.App) { a.Spec.Tier = "starter" }), "ghcr.io/bex-co/bex:test")
	expectOverflow(t, "edge cache tier", edge.Spec.Template.Spec, false)

	o := build.Options{Repo: "https://github.com/bex-co/hello", Ref: "main", Name: "hello", AppUID: "uid-hello",
		Registry: "zot.example", Revision: "gen-1", Namespace: "builds", AppNamespace: "tea-x"}
	expectOverflow(t, "build", build.BuildJob(o, o.ImageRef()).Spec.Template.Spec, false)
}

// A cron run, a one-off job and a pre-deploy command of an eligible service
// may start on the overflow pool too; each is pinned against scale-down while
// it runs, so a hand-back never kills one.
func TestOverflowTolerationOnAServicesRuns(t *testing.T) {
	r := &AppReconciler{}
	for tier, want := range map[string]bool{"starter": true, "pro-plus": false} {
		cron := projectionApp(func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeCronJob, tier })
		tmpl := r.cronPodSpec(cron, "image", 0, nil, launchUnknown, "")
		expectOverflow(t, "cron run on "+tier, tmpl.Spec, want)
		if tmpl.Annotations[execution.SafeToEvictAnnotation] != "false" {
			t.Errorf("cron run on %s: safe-to-evict = %q, want false", tier, tmpl.Annotations[execution.SafeToEvictAnnotation])
		}
	}

	opts := predeploy.Options{Name: "api", Namespace: "tea-x", AppNamespace: "tea-x", AppUID: "uid-api", Revision: "gen-1",
		Command: []string{"/bin/sh", "-c", "true"}, Resources: resourcesForTier("starter")}
	job := predeploy.Job(opts)
	expectOverflow(t, "pre-deploy command", job.Spec.Template.Spec, true)
	if got := job.Spec.Template.Annotations[execution.SafeToEvictAnnotation]; got != "false" {
		t.Errorf("pre-deploy pod safe-to-evict = %q, want false: it never retries, so a hand-back must not kill it", got)
	}
	beside := opts
	beside.Volumes = []corev1.Volume{{Name: "disk", VolumeSource: corev1.VolumeSource{
		PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "api-disk"}}}}
	expectOverflow(t, "pre-deploy command beside a disk", predeploy.Job(beside).Spec.Template.Spec, false)
	serving := opts
	serving.ServingPool = "xl"
	expectOverflow(t, "pre-deploy command on a serving pool", predeploy.Job(serving).Spec.Template.Spec, false)
	unowned := opts
	unowned.AppUID = ""
	expectOverflow(t, "pre-deploy Job no App controls", predeploy.Job(unowned).Spec.Template.Spec, false)

	// A shell instance mounts bex's helper: from an image volume it may run
	// on the overflow pool, installed into an emptyDir it may not.
	for _, run := range []jobRun{{"command", appv1alpha1.AppJobKindCommand, false}, {"shell", appv1alpha1.AppJobKindShell, false}} {
		for _, imageVolume := range []bool{true, false} {
			h := newJobSecrets(t, run, func(*appv1alpha1.App) {})
			h.jobs.Apps.HealthProbeImageVolume = imageVolume
			tmpl, _, err := h.jobs.Apps.appJobPodTemplate(t.Context(), h.app, h.job)
			if err != nil {
				t.Fatal(err)
			}
			want := run.kind == appv1alpha1.AppJobKindCommand || imageVolume
			expectOverflow(t, "one-off "+run.name+" (image volume "+map[bool]string{true: "on", false: "off"}[imageVolume]+")", tmpl.Spec, want)
		}
	}
}

// The operator release that adds the toleration rolls no service: a stored
// template keeps its absence until the next deploy, restart or settings
// change (ADR004 § Rollout headroom).
func TestOverflowTolerationIsAdoptedWithTheNextRoll(t *testing.T) {
	app := projectionApp(func(a *appv1alpha1.App) { a.Spec.Tier = "starter" })
	dep := project(app, webParams())
	stored := dep.Spec.Template.DeepCopy()
	if toleratesOverflow(stored.Spec) {
		t.Fatal("the operator before w22/m1231 projected no overflow toleration")
	}
	p := webParams()
	p.overflow = true
	applyDeploymentSpec(dep, app, p)
	if !equality.Semantic.DeepEqual(&dep.Spec.Template, stored) {
		t.Fatalf("the operator upgrade alone moved the stored template:\n%v\nwant\n%v", dep.Spec.Template, stored)
	}
	app.Spec.Env = append(app.Spec.Env, appv1alpha1.EnvVar{Name: "GREETING", Value: "hello"})
	applyDeploymentSpec(dep, app, p)
	expectOverflow(t, "template after a settings change", dep.Spec.Template.Spec, true)
	again := dep.Spec.Template.DeepCopy()
	applyDeploymentSpec(dep, app, p)
	if !equality.Semantic.DeepEqual(&dep.Spec.Template, again) {
		t.Error("projecting over a template that carries the toleration moved it")
	}
}
