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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The pre-deploy step and the one-time initialDeployHook are two commands
// (w33/m435). From w8/m63 until then the operator ran the hook as the step
// until a release completed it, so the first release never ran its own
// preDeployCommand. These tests pin the step's side: it runs the release's
// command and nothing else.

const (
	stepNamespace = "default"
	stepImage     = "registry.example/app:1"
)

// stepApp is release gen of a service with the hook and the regular command
// given, whose pre-deploy step last recorded prior.
func stepApp(gen int64, hook, regular string, completed bool, prior *appv1alpha1.PreDeployStatus) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: stepNamespace, Generation: gen, UID: "app-uid"},
		Spec:       appv1alpha1.AppSpec{Image: stepImage, Port: 3000, PreDeployCommand: regular, InitialDeployHook: hook},
		Status:     appv1alpha1.AppStatus{ReleaseGeneration: gen, PreDeploy: prior, InitialDeployHookCompleted: completed},
	}
}

// runStep runs the pre-deploy gate once over app, and reports whether it held
// the rollout.
func runStep(t *testing.T, app *appv1alpha1.App) (client.Client, bool, error) {
	t.Helper()
	scheme := reachScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, Mode: ModeKubernetes}
	_, halt, err := r.reconcilePreDeploy(context.Background(), app, stepImage, 3000)
	return cl, halt, err
}

func stepJobScript(t *testing.T, cl client.Client, gen int64) (string, bool) {
	t.Helper()
	job, ok := storedJob(t, cl, client.ObjectKey{Namespace: stepNamespace, Name: predeploy.JobName("web", appv1alpha1.BuildRevision(gen))})
	if !ok {
		return "", false
	}
	return jobScript(job), true
}

func TestPreDeployStepRunsTheReleasesOwnCommandNeverTheHook(t *testing.T) {
	succeeded := func(gen int64) *appv1alpha1.PreDeployStatus {
		return &appv1alpha1.PreDeployStatus{Generation: gen, Status: appv1alpha1.PreDeploySucceeded}
	}
	t.Run("the first release runs its pre-deploy command", func(t *testing.T) {
		cl, halt, err := runStep(t, stepApp(1, "echo initial", "echo regular", false, nil))
		if got, ok := stepJobScript(t, cl, 1); err != nil || !halt || !ok || got != "echo regular" {
			t.Fatalf("gen-1 Job = %q (exists %v, halt %v, err %v), want the regular command gating the first rollout", got, ok, halt, err)
		}
	})
	t.Run("a first release with only a hook has no step", func(t *testing.T) {
		cl, halt, err := runStep(t, stepApp(1, "echo initial", "", false, nil))
		if err != nil || halt || len(jobsIn(t, cl, stepNamespace)) != 0 {
			t.Fatalf("halt %v, err %v, %d Jobs; want the rollout to proceed with no pre-deploy Job", halt, err, len(jobsIn(t, cl, stepNamespace)))
		}
	})
	t.Run("a later release runs the regular command", func(t *testing.T) {
		cl, _, _ := runStep(t, stepApp(2, "echo initial", "echo regular", true, succeeded(1)))
		if got, ok := stepJobScript(t, cl, 2); !ok || got != "echo regular" {
			t.Fatalf("gen-2 Job command = %q (exists %v), want the regular command", got, ok)
		}
	})
	t.Run("text equal to the hook's still runs as the step", func(t *testing.T) {
		cl, _, _ := runStep(t, stepApp(1, "echo same", "echo same", false, nil))
		job, ok := storedJob(t, cl, client.ObjectKey{Namespace: stepNamespace, Name: predeploy.JobName("web", "gen-1")})
		if !ok || jobScript(job) != "echo same" || job.Labels[predeploy.LabelStep] != string(predeploy.StepPreDeploy) {
			t.Fatalf("gen-1 Job = %+v (exists %v), want the pre-deploy step", job, ok)
		}
	})
	t.Run("a pre-deploy success never completes the hook", func(t *testing.T) {
		app := stepApp(1, "echo initial", "echo regular", false, nil)
		cl, _, _ := runStep(t, app)
		endJob(t, cl, client.ObjectKey{Namespace: stepNamespace, Name: predeploy.JobName("web", "gen-1")}, true)
		r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, halt, err := r.reconcilePreDeploy(context.Background(), app, stepImage, 3000); halt || err != nil {
			t.Fatalf("after the step passed: halt %v, err %v", halt, err)
		}
		if stored := storedApp(t, cl, app); stored.Status.InitialDeployHookCompleted || stored.Status.PreDeploy.Status != appv1alpha1.PreDeploySucceeded {
			t.Fatalf("status = completed %v, preDeploy %+v; want the step passed and the hook still owed", stored.Status.InitialDeployHookCompleted, stored.Status.PreDeploy)
		}
	})
}
