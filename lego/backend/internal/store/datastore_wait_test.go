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

package store

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/184: an image service waiting for a linked Postgres or KeyValue to finish
// provisioning sits in PhaseDeploying / ReasonDatastorePending. The control
// plane maps it to DeployQueued (never update_in_progress, and if it times
// out, update_failed — never build_failed), surfaces the wait sentence as its
// live stall reason and timeout failure reason, and never marks the service
// unhealthy.
func TestDatastorePendingDeployProjection(t *testing.T) {
	msg := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingDatabase,
		appv1alpha1.DeployReasonParam{Name: "database", Value: "dpg-umami"})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "srv-umami", Namespace: "tea-a", Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "ghcr.io/umami-software/umami:3", Type: appv1alpha1.TypeWebService},
		Status: appv1alpha1.AppStatus{
			Phase:              appv1alpha1.PhaseDeploying,
			ObservedGeneration: 1,
			ReleaseGeneration:  1,
			Conditions: []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionFalse,
				Reason:             appv1alpha1.ReasonDatastorePending,
				Message:            msg,
				ObservedGeneration: 1,
			}},
		},
	}
	open := Deploy{ID: "dep-1", AppID: "srv-umami", Status: DeployCreated, Generation: 1, Image: app.Spec.Image}

	if got := observedDeployStatus(open, app, false); got != DeployQueued {
		t.Fatalf("observedDeployStatus(waiting) = %q, want %q", got, DeployQueued)
	}
	if !CanTransitionDeploy(DeployCreated, DeployQueued) || !CanTransitionDeploy(DeployQueued, DeployUpdateInProgress) {
		t.Fatal("queued datastore wait must fit created -> queued -> update_in_progress")
	}
	if got := observedDeployStatus(open, app, true); got != DeployUpdateFailed {
		t.Fatalf("observedDeployStatus(timedOut) = %q, want %q", got, DeployUpdateFailed)
	}
	if got := timedOutDeployStatus(Deploy{Status: DeployQueued, Image: app.Spec.Image}); got != DeployUpdateFailed {
		t.Fatalf("timedOutDeployStatus(image queued) = %q, want %q", got, DeployUpdateFailed)
	}
	if got := timedOutDeployStatus(Deploy{Status: DeployQueued}); got != DeployBuildFailed {
		t.Fatalf("timedOutDeployStatus(source queued) = %q, want %q", got, DeployBuildFailed)
	}
	if got := deployStallReason(app); got != msg {
		t.Fatalf("deployStallReason = %q, want %q", got, msg)
	}
	if got, _ := failureReasonFor(app, DeployUpdateFailed); got != msg {
		t.Fatalf("failureReasonFor = %q, want %q", got, msg)
	}
	obs := observedServiceStateFor("srv-umami", app, false)
	if obs.Availability == "unhealthy" {
		t.Fatalf("observedServiceStateFor marked datastore wait unhealthy: %+v", obs)
	}
}

// w6/189: a service waiting for a linked Blueprint sibling to go live sits in
// PhaseDeploying / ReasonServicePending. From created/queued it maps to
// DeployQueued (and DeployUpdateInProgress if the deploy had already advanced
// to build_in_progress, never regressing), closes as update_failed on timeout,
// surfaces the wait sentence as its live stall and timeout failure reason, and
// never marks the service unhealthy.
func TestServicePendingDeployProjection(t *testing.T) {
	msg := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonWaitingService,
		appv1alpha1.DeployReasonParam{Name: "service", Value: "srv-history"})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "srv-worker", Namespace: "tea-a", Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "temporal-worker:1", Type: appv1alpha1.TypePrivateService},
		Status: appv1alpha1.AppStatus{
			Phase:              appv1alpha1.PhaseDeploying,
			ObservedGeneration: 1,
			ReleaseGeneration:  1,
			Conditions: []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionFalse,
				Reason:             appv1alpha1.ReasonServicePending,
				Message:            msg,
				ObservedGeneration: 1,
			}},
		},
	}
	open := Deploy{ID: "dep-1", AppID: "srv-worker", Status: DeployCreated, Generation: 1, Image: app.Spec.Image}

	if got := observedDeployStatus(open, app, false); got != DeployQueued {
		t.Fatalf("observedDeployStatus(created, waiting) = %q, want %q", got, DeployQueued)
	}
	building := Deploy{ID: "dep-1", AppID: "srv-worker", Status: DeployBuildInProgress, Generation: 1}
	if got := observedDeployStatus(building, app, false); got != DeployUpdateInProgress {
		t.Fatalf("observedDeployStatus(build_in_progress, waiting) = %q, want %q", got, DeployUpdateInProgress)
	}
	if got := observedDeployStatus(open, app, true); got != DeployUpdateFailed {
		t.Fatalf("observedDeployStatus(timedOut) = %q, want %q", got, DeployUpdateFailed)
	}
	if got := deployStallReason(app); got != msg {
		t.Fatalf("deployStallReason = %q, want %q", got, msg)
	}
	if got, _ := failureReasonFor(app, DeployUpdateFailed); got != msg {
		t.Fatalf("failureReasonFor = %q, want %q", got, msg)
	}
	obs := observedServiceStateFor("srv-worker", app, false)
	if obs.Availability == "unhealthy" {
		t.Fatalf("observedServiceStateFor marked service wait unhealthy: %+v", obs)
	}
}
