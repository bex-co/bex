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

// Class guard for the container-cannot-be-created fixes (#702 one-off jobs,
// #731 cron runs, and the service rollout stall): each surface that waits on
// a pod learned to name Waiting/CreateContainerError instead of timing out
// unexplained. The bex-api half of that invariant is agreement across the
// four lists that read the operator's pass-through Ready reasons —
// stallDiagnosis (the in-flight stall and the deploy's failure_reason),
// concreteContainerFailure (a truthful failed-instance observation),
// imagePullFailure (the image_pull_failed event), and withOutageCause (the
// outage's reason code) — because a reason admitted to one list and missed
// by another closes with the generic health-gate line although the operator
// already named the exact defect (w7/m79). This guard enumerates every
// kubelet Waiting reason lego/types passes through as a Ready reason and
// pins each one's classification at every list, so the next reason joins
// all of them here or fails.
//
// CrashLoopBackOff is the fifth pass-through reason: concrete and a stall,
// with its outage cause named by the exit it repeats (withOutageCause's
// crash branch, pinned in outage_cause_test.go), so it carries no fixed
// code here.
func TestPassThroughReasonsAreClassifiedConsistently(t *testing.T) {
	for _, tc := range []struct {
		reason string
		// imagePull names the reason in imagePullFailure, earning the
		// image_pull_failed event and its outage code.
		imagePull bool
		// noOutageCode is withOutageCause's silent branch: the defect is
		// concrete but no health check ever ran to name.
		noOutageCode bool
	}{
		{appv1alpha1.ReasonImagePullBackOff, true, false},
		{appv1alpha1.ReasonInvalidImageName, true, false},
		{appv1alpha1.ReasonCreateContainerConfigError, false, true},
		{appv1alpha1.ReasonCreateContainerError, false, true},
		{appv1alpha1.ReasonCrashLoopBackOff, false, false},
	} {
		if !stallDiagnosis(tc.reason) {
			t.Errorf("%s: stallDiagnosis misses it — the stall projection and the deploy's failure_reason fall back to the generic line", tc.reason)
		}
		if !concreteContainerFailure(tc.reason) {
			t.Errorf("%s: concreteContainerFailure misses it — the instance goes unobserved for the whole health-gate window", tc.reason)
		}
		if got := imagePullFailure(tc.reason); got != tc.imagePull {
			t.Errorf("%s: imagePullFailure = %v, want %v", tc.reason, got, tc.imagePull)
		}
		ready := &metav1.Condition{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: tc.reason}
		obs := withOutageCause(ObservedServiceState{}, &appv1alpha1.App{}, ready, true)
		switch {
		case tc.imagePull && obs.ReasonCode != EventReasonImagePullBackoff:
			t.Errorf("%s: outage cause = %q, want %q", tc.reason, obs.ReasonCode, EventReasonImagePullBackoff)
		case tc.noOutageCode && obs.ReasonCode != "":
			t.Errorf("%s: outage cause = %q, want none — no health check ever ran", tc.reason, obs.ReasonCode)
		case tc.noOutageCode && obs.HealthCheckResult != "":
			t.Errorf("%s: outage names a health-check result %q for a check that never ran", tc.reason, obs.HealthCheckResult)
		}
	}
}
