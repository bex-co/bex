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
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	sigsyaml "sigs.k8s.io/yaml"
)

// policySources are the App sources a container policy projects the same way
// for: an image service and, since w32/m462, a native runtime service (the
// policy keys on the App's policy, never its runtime).
var policySources = map[string]func(*appv1alpha1.App){
	"image": func(a *appv1alpha1.App) { a.Spec.Image = "nginx:1" },
	"native": func(a *appv1alpha1.App) {
		a.Spec.Repo, a.Spec.Runtime, a.Spec.Builder = "https://github.com/example/app", "ruby", "native"
		a.Spec.BuildCommand, a.Spec.StartCommand = "bundle install", "bundle exec passenger start"
	},
}

func TestApplicationContainerPolicies(t *testing.T) {
	for _, policy := range []string{"", appv1alpha1.ContainerPolicyStrictV1, appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1} {
		for source, withSource := range policySources {
			t.Run(source+"/"+policy, func(t *testing.T) {
				testApplicationContainerPolicy(t, policy, withSource)
			})
		}
	}
	// Platform helpers must not inherit application-image compatibility.
	if len(execution.RestrictedContainerSecurityContext().Capabilities.Add) != 0 {
		t.Fatal("platform security policy widened")
	}
}

// testApplicationContainerPolicy checks policy's projection on every path
// that runs the App's image: the Deployment, the CronJob template (which the
// manual run reuses) and the pre-deploy Job.
func testApplicationContainerPolicy(t *testing.T, policy string, withSource func(*appv1alpha1.App)) {
	app := projectionApp(withSource, func(a *appv1alpha1.App) { a.Spec.ContainerPolicy = policy })
	dep := project(app, webParams())
	cron := (&AppReconciler{}).cronPodSpec(app, "image", 8123, nil, launchUnknown, "")
	app.Spec.PreDeployCommand = "true"
	app.UID = "policy-test"
	scheme := datastoreSecretScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
	if _, _, err := r.reconcilePreDeploy(t.Context(), app, "image", 8123); err != nil {
		t.Fatal(err)
	}
	var jobs batchv1.JobList
	if err := cl.List(t.Context(), &jobs); err != nil || len(jobs.Items) != 1 {
		t.Fatalf("pre-deploy jobs = %d, error = %v", len(jobs.Items), err)
	}
	for _, pod := range []corev1.PodSpec{dep.Spec.Template.Spec, cron.Spec, jobs.Items[0].Spec.Template.Spec} {
		if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken {
			t.Fatal("service account token exposed")
		}
		if pod.HostNetwork || pod.HostPID || pod.HostIPC {
			t.Fatal("host namespace exposed")
		}
		security := pod.Containers[0].SecurityContext
		if security.AllowPrivilegeEscalation == nil || *security.AllowPrivilegeEscalation {
			t.Fatal("privilege escalation enabled")
		}
		if security.Privileged != nil && *security.Privileged {
			t.Fatal("privileged container")
		}
		// Literal path, not the shared helper: render-v1 runs bex's
		// Localhost profile (w6/m150); every other policy RuntimeDefault.
		if policy == appv1alpha1.ContainerPolicyRenderV1 {
			if security.SeccompProfile == nil || security.SeccompProfile.Type != corev1.SeccompProfileTypeLocalhost ||
				security.SeccompProfile.LocalhostProfile == nil || *security.SeccompProfile.LocalhostProfile != "profiles/bex-render-v1.json" {
				t.Fatalf("render-v1 seccomp = %+v, want the bex Localhost profile", security.SeccompProfile)
			}
		} else if security.SeccompProfile == nil || security.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
			t.Fatal("seccomp disabled")
		}
		if !reflect.DeepEqual(security.Capabilities.Drop, []corev1.Capability{"ALL"}) {
			t.Fatal("default capabilities retained")
		}
		// Literal lists, not the shared table: a table edit must fail here.
		var want []corev1.Capability
		switch policy {
		case appv1alpha1.ContainerPolicyImageV1:
			want = []corev1.Capability{"CHOWN", "DAC_OVERRIDE", "SETUID", "SETGID"}
		case appv1alpha1.ContainerPolicyRenderV1:
			// Render's measured set (ADR089 § Privilege slice decisions).
			want = []corev1.Capability{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID", "SYS_CHROOT"}
		}
		if !reflect.DeepEqual(security.Capabilities.Add, want) {
			t.Fatalf("capabilities = %v, want %v", security.Capabilities.Add, want)
		}
	}
}

// Admission keys on the policy label, so it must carry each widened policy's
// own name, and strict templates must stay byte-identical (no label at all).
func TestAppPolicyLabelsNameTheWidenedPolicy(t *testing.T) {
	for policy, want := range map[string]string{
		"":                                  "",
		appv1alpha1.ContainerPolicyStrictV1: "",
		appv1alpha1.ContainerPolicyImageV1:  appv1alpha1.ContainerPolicyImageV1,
		appv1alpha1.ContainerPolicyRenderV1: appv1alpha1.ContainerPolicyRenderV1,
	} {
		// Paid, so the free-plan label (w8/m127) stays out of this policy's view.
		app := projectionApp(func(a *appv1alpha1.App) {
			a.Spec.ContainerPolicy = policy
			a.Spec.Tier = "starter"
		})
		app.UID = "uid-1"
		base := map[string]string{"k": "v"}
		got := appPolicyLabels(app, base)
		if want == "" {
			if !reflect.DeepEqual(got, base) {
				t.Errorf("%q: strict labels changed: %v", policy, got)
			}
			continue
		}
		if got[execution.LabelContainerPolicy] != want || got[execution.LabelAppUID] != "uid-1" || got[execution.LabelApp] != app.Name {
			t.Errorf("%q: labels = %v", policy, got)
		}
		if _, leaked := base[execution.LabelContainerPolicy]; leaked {
			t.Errorf("%q: the caller's map was mutated", policy)
		}
	}
}

// The workload admission policy cannot import the capability table, so its
// containerPolicyCaps map is pinned to it here: a policy that gains a
// capability in one place and not the other fails this test instead of every
// deploy (w4/m142's failure mode, w6/m149).
func TestAdmissionCapabilityListsMatchTheTable(t *testing.T) {
	raw, err := os.ReadFile("../../../../deploy/gitops/base/operator-workload-admission.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var expression, seccomp string
	for doc := range bytes.SplitSeq(raw, []byte("\n---")) {
		var policy admissionregistrationv1.ValidatingAdmissionPolicy
		if err := sigsyaml.Unmarshal(doc, &policy); err != nil {
			t.Fatal(err)
		}
		if policy.Kind != "ValidatingAdmissionPolicy" || policy.Name != "bex-operator-workloads" {
			continue
		}
		for _, v := range policy.Spec.Variables {
			switch v.Name {
			case "containerPolicyCaps":
				expression = v.Expression
			case "containerPolicySeccomp":
				seccomp = v.Expression
			}
		}
	}
	if expression == "" {
		t.Fatal("bex-operator-workloads has no containerPolicyCaps variable")
	}
	profiles := map[string]string{}
	for _, entry := range regexp.MustCompile(`'([a-z0-9-]+)':\s*'([^']+)'`).FindAllStringSubmatch(seccomp, -1) {
		profiles[entry[1]] = entry[2]
	}
	admitted := map[string][]string{}
	for _, entry := range regexp.MustCompile(`'([a-z0-9-]+)':\s*\[([^\]]*)\]`).FindAllStringSubmatch(expression, -1) {
		var caps []string
		for _, c := range regexp.MustCompile(`'([A-Z_]+)'`).FindAllStringSubmatch(entry[2], -1) {
			caps = append(caps, c[1])
		}
		admitted[entry[1]] = caps
	}
	for _, policy := range []string{"", appv1alpha1.ContainerPolicyStrictV1, appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1} {
		want := appv1alpha1.ContainerPolicyCapabilities(policy)
		if got := admitted[policy]; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: admission admits %v, the projection adds %v", policy, got, want)
		}
		delete(admitted, policy)
	}
	if len(admitted) != 0 {
		t.Errorf("admission admits capabilities for policies the table does not know: %v", admitted)
	}
	for _, policy := range []string{"", appv1alpha1.ContainerPolicyStrictV1, appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1} {
		if got, want := profiles[policy], appv1alpha1.ContainerPolicySeccompProfile(policy); got != want {
			t.Errorf("%q: admission admits seccomp profile %q, the projection uses %q", policy, got, want)
		}
		delete(profiles, policy)
	}
	if len(profiles) != 0 {
		t.Errorf("admission admits seccomp profiles for policies the table does not know: %v", profiles)
	}
}

// w6/m151: BEX_RENDER_V1_USER_NAMESPACES puts render-v1 runtime pods (the
// Deployment and the cron/manual-run template) in a pod user namespace; every
// other policy, and every policy with the switch off, keeps hostUsers unset so
// its template stays byte-identical.
func TestRenderV1UserNamespacesSwitch(t *testing.T) {
	for _, policy := range []string{"", appv1alpha1.ContainerPolicyStrictV1, appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1} {
		for _, on := range []bool{false, true} {
			for source, withSource := range policySources {
				testRenderV1UserNamespaces(t, source, policy, on, withSource)
			}
		}
	}
}

func testRenderV1UserNamespaces(t *testing.T, source, policy string, on bool, withSource func(*appv1alpha1.App)) {
	t.Helper()
	app := projectionApp(withSource, func(a *appv1alpha1.App) { a.Spec.ContainerPolicy = policy })
	params := webParams()
	params.userNamespaces = on
	dep := project(app, params)
	var set map[string]bool
	if on {
		set = map[string]bool{"*": true}
	}
	cron := (&AppReconciler{RenderV1UserNamespaces: set}).cronPodSpec(app, "image", 8123, nil, launchUnknown, "")
	want := on && policy == appv1alpha1.ContainerPolicyRenderV1
	for name, got := range map[string]*bool{"deployment": dep.Spec.Template.Spec.HostUsers, "cron": cron.Spec.HostUsers} {
		if want && (got == nil || *got) {
			t.Errorf("%s %q on=%t %s: hostUsers = %v, want false", source, policy, on, name, got)
		}
		if !want && got != nil {
			t.Errorf("%s %q on=%t %s: hostUsers = %v, want unset", source, policy, on, name, *got)
		}
	}
}

// The switch is scoped by workspace (the App's namespace) so a canary
// workspace proves idmapped volumes before "*" widens it.
func TestRenderV1UserNamespacesAreWorkspaceScoped(t *testing.T) {
	app := projectionApp(func(a *appv1alpha1.App) {
		a.Namespace = "tea-canary"
		a.Spec.ContainerPolicy = appv1alpha1.ContainerPolicyRenderV1
	})
	for value, want := range map[string]bool{
		"": false, "tea-other": false, "tea-canary": true, " tea-other , tea-canary ": true, "on": true, "*": true,
	} {
		r := &AppReconciler{RenderV1UserNamespaces: ParseWorkspaceSet(value)}
		got := r.cronPodSpec(app, "image", 8123, nil, launchUnknown, "").Spec.HostUsers
		if (got != nil && !*got) != want {
			t.Errorf("BEX_RENDER_V1_USER_NAMESPACES=%q: hostUsers = %v, want userns %t", value, got, want)
		}
	}
}

// A restored release takes the user namespace setting of today, not of the day
// its template was recorded, on every path that writes a recorded template
// back: a failed rollout, and a canceled deploy of a service or a cron job.
// The template's own policy decides, not the one the App has saved since.
func TestRestoresFollowTheCurrentUserNamespaceSetting(t *testing.T) {
	const renderV1, imageV1 = appv1alpha1.ContainerPolicyRenderV1, appv1alpha1.ContainerPolicyImageV1
	const served = "rev-1"
	restores := map[string]func(*testing.T, *AppReconciler, *appv1alpha1.App, *appsv1.Deployment) *corev1.PodTemplateSpec{
		"failed rollout": func(t *testing.T, r *AppReconciler, app *appv1alpha1.App, dep *appsv1.Deployment) *corev1.PodTemplateSpec {
			if restored, _, err := r.restoreServedTemplate(t.Context(), app, dep, 1); err != nil || !restored {
				t.Fatalf("restored=%v err=%v", restored, err)
			}
			return &dep.Spec.Template
		},
		"canceled deploy": func(t *testing.T, r *AppReconciler, app *appv1alpha1.App, dep *appsv1.Deployment) *corev1.PodTemplateSpec {
			restore, err := r.servedPodTemplateForCancel(t.Context(), app)
			if err != nil || restore == nil {
				t.Fatalf("restore=%v err=%v", restore, err)
			}
			if _, err := r.applyServingDeployment(t.Context(), app, dep, webParams(), restore); err != nil {
				t.Fatal(err)
			}
			return &dep.Spec.Template
		},
		"canceled cron deploy": func(t *testing.T, r *AppReconciler, app *appv1alpha1.App, _ *appsv1.Deployment) *corev1.PodTemplateSpec {
			app.Spec.Type, app.Spec.Schedule = appv1alpha1.TypeCronJob, "*/5 * * * *"
			if _, err := r.reconcileCronJob(t.Context(), app, app.Spec.Image, 0); err != nil {
				t.Fatal(err)
			}
			cj := &batchv1.CronJob{}
			if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, cj); err != nil {
				t.Fatal(err)
			}
			return &cj.Spec.JobTemplate.Spec.Template
		},
	}
	for path, restore := range restores {
		for _, tc := range []struct {
			name, recorded, saved string
			recordedIn, on, want  bool
		}{
			{"recorded before the setting", renderV1, renderV1, false, true, true},
			{"recorded under the setting", renderV1, renderV1, true, true, true},
			{"setting turned off since", renderV1, renderV1, true, false, false},
			{"policy saved since", imageV1, renderV1, false, true, false},
			{"policy left since", renderV1, imageV1, false, true, true},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				app := projectionApp(func(a *appv1alpha1.App) {
					a.UID, a.Generation, a.Spec.Image = "restore-uid", 2, "nginx:1"
					a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2", appv1alpha1.AnnotationCanceledReleaseGeneration: "2"}
					a.Status = appv1alpha1.AppStatus{ReleaseGeneration: 1, ActiveRevision: served, Image: a.Spec.Image}
					a.Spec.ContainerPolicy = tc.recorded
				})
				params := webParams()
				params.userNamespaces = tc.recordedIn
				recorded := project(app, params).Spec.Template
				recorded.Labels[labelRevision] = served
				raw, err := json.Marshal(recorded)
				if err != nil {
					t.Fatal(err)
				}
				app.Spec.ContainerPolicy = tc.saved
				rec := &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(app.Name, 1), Namespace: app.Namespace},
					Data:       map[string][]byte{appv1alpha1.ReleaseRecordPodTemplateKey: raw, appv1alpha1.ReleaseRecordSpecKey: []byte(`{"version":1}`)},
				}
				dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
				dep.Spec.Template.Labels = map[string]string{labelRevision: "rev-2"}
				scheme := wakeScheme()
				if err := controllerutil.SetControllerReference(app, rec, scheme); err != nil {
					t.Fatal(err)
				}
				r := wakeReconciler(fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, dep, rec).
					WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build(), scheme)
				if tc.on {
					r.RenderV1UserNamespaces = ParseWorkspaceSet("*")
				}
				got := restore(t, r, app, dep)
				if got.Labels[labelRevision] != served {
					t.Fatalf("restored revision %q, want the served release's", got.Labels[labelRevision])
				}
				if users := got.Spec.HostUsers; (users != nil && !*users) != tc.want || (users != nil && *users) {
					t.Fatalf("hostUsers = %v, want a user namespace: %t", users, tc.want)
				}
			})
		}
	}
}
