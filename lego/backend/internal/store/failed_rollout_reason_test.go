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
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m44: a rollout that failed over a release that had served closed only at
// the health-gate timeout, as "did not become healthy … check the service
// logs", although the operator had named the image pull. The operator's
// ConditionRollout verdict now closes the row as soon as it is written, with
// its message.

const pullFailing = `image pull is failing: Back-off pulling image "docker.io/x/y:does-not-exist-999"`

func servingAppWithFailedRollout(gen int64, reason, msg string) *appv1alpha1.App {
	app := &appv1alpha1.App{}
	app.Generation = gen
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.ReleaseGeneration = gen
	app.Status.ActiveRevision = "rev-2"
	app.Status.Conditions = []metav1.Condition{
		{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue,
			Reason: appv1alpha1.ReasonPriorReleaseServing, ObservedGeneration: gen,
			Message: "the latest rollout failed: " + msg + "; the previously deployed release keeps serving"},
		{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: reason, Message: msg, ObservedGeneration: gen},
	}
	return app
}

func TestRolloutFailureOverServingReleaseClosesNowWithItsDiagnosis(t *testing.T) {
	for reason, wantCode := range map[string]string{
		"ImagePullBackOff":   EventReasonImagePullBackoff,
		"HealthCheckFailing": "",
	} {
		app := servingAppWithFailedRollout(3, reason, pullFailing)
		open := Deploy{Generation: 3, Status: DeployUpdateInProgress}
		// Not timed out: the verdict alone closes the row.
		if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
			t.Fatalf("%s: status = %q, want %q before the gate timeout", reason, got, DeployUpdateFailed)
		}
		for _, matches := range []bool{true, false} {
			if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, matches); got != pullFailing || code != wantCode {
				t.Errorf("%s matches=%v: reason = (%q, %q), want (%q, %q)", reason, matches, got, code, pullFailing, wantCode)
			}
		}
	}
}

// Another release's verdict never names or closes this row.
func TestRolloutVerdictForAnotherReleaseIsIgnored(t *testing.T) {
	app := servingAppWithFailedRollout(3, "ImagePullBackOff", pullFailing)
	app.Status.ReleaseGeneration = 4
	app.Generation = 4
	open := Deploy{Generation: 4, Status: DeployUpdateInProgress}
	if got := observedDeployStatus(open, app, false); got == DeployUpdateFailed {
		t.Errorf("release 4's row closed on release 3's rollout verdict")
	}
	if got, _ := deployCloseFailureReason(app, open, DeployUpdateFailed, false); got != "" {
		t.Errorf("reason = %q, want none from release 3's verdict", got)
	}
}

// w4/m155: a static site's failed replacement publish is the same shape — the
// operator keeps the prior revision Running and records ConditionRollout with
// Reason PublishFailed. The row closes update_failed with the exact clone
// message, also after suspend/resume moved metadata.generation past the
// failed release (w6/m100), and a later recovered release reads live.
func TestStaticPublishFailureOverServedReleaseClosesUpdateFailed(t *testing.T) {
	const missing = `clone: the publish directory "examples/static-site/qa-r23-missing-again" does not exist in the repository at "main" (exit 2)`
	app := servingAppWithFailedRollout(4, "PublishFailed", missing)
	app.Status.ActiveRevision = "rev-3"
	app.Generation = 6 // suspend + resume after the failure
	open := Deploy{Generation: 4, Status: DeployUpdateInProgress}
	if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
		t.Fatalf("status = %q, want %q", got, DeployUpdateFailed)
	}
	if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, false); got != missing || code != "" {
		t.Errorf("reason = (%q, %q), want (%q, \"\")", got, code, missing)
	}

	// Recovery: release 5 published and is active; release 4's verdict stays in
	// its slot but cannot fail the recovered row.
	app.Status.ReleaseGeneration = 5
	app.Status.ActiveRevision = "rev-5"
	app.Generation = 7
	app.Status.Conditions[0] = metav1.Condition{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue,
		Reason: "Published", ObservedGeneration: 7}
	recovered := Deploy{Generation: 5, Status: DeployUpdateInProgress}
	if got := observedDeployStatus(recovered, app, false); got != DeployLive {
		t.Errorf("recovered status = %q, want %q", got, DeployLive)
	}
}

// A progressing rollout still clears its stall reason, and a specific Ready
// diagnosis at close keeps winning over the row's older one (with its code).
func TestStallReasonClearsOnProgressAndReadyDiagnosisWins(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	m.deploys["dep-1"] = Deploy{ID: "dep-1", Generation: 2, Status: DeployUpdateInProgress, CreatedAt: time.Now(), StallReason: "old"}
	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout}
	app := &appv1alpha1.App{}
	app.Generation = 2
	app.Status.ReleaseGeneration = 2
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "RolloutProgressing", ObservedGeneration: 2}}
	r.recordDeploy(ctx, DesiredApp{}, m.deploys["dep-1"], app)
	if got := m.deploys["dep-1"].StallReason; got != "" {
		t.Fatalf("stall reason = %q, want cleared while progressing", got)
	}

	app.Status.Conditions[0] = metav1.Condition{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "ImagePullBackOff", Message: pullFailing, ObservedGeneration: 2}
	open := Deploy{ID: "dep-1", Generation: 2, Status: DeployUpdateInProgress, StallReason: "an older stall"}
	// Restated as the failure it now is (w8/352), as the row's own stall is.
	want := `image pull failed: Back-off pulling image "docker.io/x/y:does-not-exist-999"`
	if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, true); got != want || code != EventReasonImagePullBackoff {
		t.Fatalf("reason = (%q, %q), want the current Ready diagnosis %q with its code", got, code, want)
	}
	if got, _ := deployCloseFailureReason(app, Deploy{Generation: 2}, DeployUpdateFailed, false); got != "" {
		t.Fatalf("reason = %q for another release's row with no stall, want none", got)
	}
}

// w27/014: a row the gate closes from a pull the platform failed, worded while
// the rollout was open, asks for a new deploy: nothing retries a failed one.
func TestAFailedRowsPlatformPullAsksForANewDeploy(t *testing.T) {
	image := appv1alpha1.DeployReasonParam{Name: "image", Value: "ghcr.io/acme/web:v1"}
	stall := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalRetrying, image)
	want := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed, image)
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{ReleaseGeneration: 3}}
	app.Generation = 3
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: "ImagePullBackOff", Message: stall, ObservedGeneration: 3}}
	open := Deploy{Generation: 3, Status: DeployUpdateInProgress, StallReason: stall}
	if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, true); got != want || code != EventReasonImagePullBackoff {
		t.Errorf("from Ready: reason = (%q, %q), want %q as an image pull failure", got, code, want)
	}
	if got, _ := deployCloseFailureReason(app, open, DeployUpdateFailed, false); got != want {
		t.Errorf("from the row's stall: reason = %q, want %q", got, want)
	}
}

// A later deploy that times out while the previous release keeps serving closes
// from its last stall diagnosis, which was worded while the rollout was still
// open; the closed row must read as the failure it is (w8/219, the 2026-10-29
// hosted replay: "…has not succeeded, so the rollout is waiting…" on an
// update_failed row).
func TestAFailedRowsStallReasonReadsAsTheOutcome(t *testing.T) {
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{ReleaseGeneration: 3}}
	stall := "The readiness check GET /hc on port 10000 " + appv1alpha1.ProbeStallWaiting + "."
	open := Deploy{Generation: 3, Status: DeployUpdateInProgress, StallReason: stall}
	got, _ := deployCloseFailureReason(app, open, DeployUpdateFailed, false)
	want := "The readiness check GET /hc on port 10000 " + appv1alpha1.ProbeStallFailed + "."
	if got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
}

// w2/072: a deploy of a tag that does not exist, or of an image the registry
// will not serve without a credential, is what Render reports as Image Pull
// Failed. The operator's registry pre-check refuses it before any pod is
// dispatched, under ReasonImagePullFailed: the row closes update_failed with
// the image-pull code, so TransitionDeploy records the image_pull_failed fact
// (and the Image Pull Failed email) exactly as for a kubelet ImagePullBackOff.
func TestImagePullRefusedBeforeDispatchClosesAsAnImagePullFailure(t *testing.T) {
	const notFound = "The image docker.io/library/busybox:no-such-tag was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists"
	open := Deploy{ID: "dep-tag", AppID: "srv-tag", Image: "docker.io/library/busybox:no-such-tag", Generation: 3, Status: DeployUpdateInProgress}

	t.Run("over a served release", func(t *testing.T) {
		app := servingAppWithFailedRollout(3, appv1alpha1.ReasonImagePullFailed, notFound)
		if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
			t.Fatalf("status = %q, want %q", got, DeployUpdateFailed)
		}
		for _, matches := range []bool{true, false} {
			if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, matches); got != notFound || code != EventReasonImagePullBackoff {
				t.Errorf("matches=%v: reason = (%q, %q), want (%q, %q)", matches, got, code, notFound, EventReasonImagePullBackoff)
			}
		}
	})

	t.Run("with nothing served", func(t *testing.T) {
		app := &appv1alpha1.App{}
		app.Generation = 3
		app.Spec.Image = open.Image
		app.Status.Phase = appv1alpha1.PhaseFailed
		app.Status.ReleaseGeneration = 3
		app.Status.Conditions = []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonImagePullFailed,
			Message: notFound, ObservedGeneration: 3, LastTransitionTime: metav1.Now(),
		}}
		if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, true); got != notFound || code != EventReasonImagePullBackoff {
			t.Errorf("reason = (%q, %q), want (%q, %q)", got, code, notFound, EventReasonImagePullBackoff)
		}
		fact, ok := observedImagePullFailure(open, app)
		if !ok || fact.Type != EventFactImagePullFailed || fact.SourceKey != "deploy:dep-tag:image_pull_failed" || fact.Image != open.Image {
			t.Errorf("image-pull fact = %+v, %v; want image_pull_failed for the missing tag", fact, ok)
		}

		// The verdict is final for a first release too (w9-routine/171): the
		// release's own Rollout record closes the row whatever Ready says by then.
		app.Status.Conditions = append(app.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonImagePullFailed,
			Message: notFound, ObservedGeneration: 3, LastTransitionTime: metav1.Now(),
		})
		app.Generation = 4
		if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
			t.Errorf("status = %q, want %q", got, DeployUpdateFailed)
		}
		if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, false); got != notFound || code != EventReasonImagePullBackoff {
			t.Errorf("after a later save: reason = (%q, %q), want (%q, %q)", got, code, notFound, EventReasonImagePullBackoff)
		}
	})

	// Any other metadata failure stays a plain failed deploy.
	other := servingAppWithFailedRollout(3, "ImageMetadataUnavailable", "served release has no matching image network metadata")
	if _, code := deployCloseFailureReason(other, open, DeployUpdateFailed, true); code != "" {
		t.Errorf("ImageMetadataUnavailable code = %q, want none", code)
	}
}

// The operator passes an unparseable image reference through as the Ready and
// Rollout reason InvalidImageName (stuckPodMessage, permanentRolloutPullFailure):
// an image pull failure the backend must classify as one. While the backend
// did not know the spelling, the row closed with the generic health-gate line
// and recorded no image_pull_failed event, although the operator had already
// named the exact defect.
func TestInvalidImageNameClosesAsAnImagePullFailure(t *testing.T) {
	const invalid = "image reference is invalid: invalid reference format: repository name must be lowercase"
	open := Deploy{ID: "dep-badref", AppID: "srv-badref", Image: "example.org/Web:latest", Generation: 3, Status: DeployUpdateInProgress}

	t.Run("over a served release", func(t *testing.T) {
		app := servingAppWithFailedRollout(3, appv1alpha1.ReasonInvalidImageName, invalid)
		if got := observedDeployStatus(open, app, false); got != DeployUpdateFailed {
			t.Fatalf("status = %q, want %q", got, DeployUpdateFailed)
		}
		for _, matches := range []bool{true, false} {
			if got, code := deployCloseFailureReason(app, open, DeployUpdateFailed, matches); got != invalid || code != EventReasonImagePullBackoff {
				t.Errorf("matches=%v: reason = (%q, %q), want (%q, %q)", matches, got, code, invalid, EventReasonImagePullBackoff)
			}
		}
	})

	t.Run("with nothing served", func(t *testing.T) {
		app := &appv1alpha1.App{}
		app.Generation = 3
		app.Spec.Image = open.Image
		app.Status.Phase = appv1alpha1.PhaseDeploying
		app.Status.ReleaseGeneration = 3
		app.Status.Conditions = []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonInvalidImageName,
			Message: invalid, ObservedGeneration: 3, LastTransitionTime: metav1.Now(),
		}}
		if !stallDiagnosis(appv1alpha1.ReasonInvalidImageName) {
			t.Errorf("stallDiagnosis(InvalidImageName) = false, want the in-flight stall surfaced")
		}
		if !concreteContainerFailure(appv1alpha1.ReasonInvalidImageName) {
			t.Errorf("concreteContainerFailure(InvalidImageName) = false, want the failed instance observed")
		}
		fact, ok := observedImagePullFailure(open, app)
		if !ok || fact.Type != EventFactImagePullFailed || fact.SourceKey != "deploy:dep-badref:image_pull_failed" {
			t.Errorf("image-pull fact = %+v, %v; want image_pull_failed for the invalid reference", fact, ok)
		}
		if got, code, ok := currentFailureReason(app); !ok || got != invalid || code != EventReasonImagePullBackoff {
			t.Errorf("current reason = (%q, %q, %v), want (%q, %q, true)", got, code, ok, invalid, EventReasonImagePullBackoff)
		}
	})
}
