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

package build

import (
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// w6/396: a failed build records the exit status Render's build_ended and
// deploy_ended read as failure.nonZeroExit: the tenant's build command's or
// Dockerfile step's that BuildKit reports (Render's own build container exits
// with it), 137 for a build killed for memory or stopped at its time limit
// (Render's builds that ran 120 minutes read 137), and nothing for an exit
// bex chose to name a failure's class.
func TestAFailedBuildRecordsItsExit(t *testing.T) {
	native := nativeLogOptions("npm run build")
	_, exited, exitedCode := runBuildkit(t, native, nativeRunTranscript(native, []string{"Error: boom"}, "2"), 1)
	_, killed, killedCode := runBuildkit(t, native, nativeRunTranscript(native, []string{"building..."}, "137"), 1)
	for _, tc := range []struct {
		name    string
		code    int
		message string
		want    int32
	}{
		{"native build command", exitedCode, exited, 2},
		{"native build command killed for memory", killedCode, killed, exitKilled},
		{"Dockerfile RUN", ExitTenantError, "#9 [4/4] RUN npm run build\n#9 ERROR: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 1\n" +
			"------\nerror: failed to solve: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 1\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.code != ExitTenantError {
				t.Fatalf("the phase exited %d, want the tenant class %d", tc.code, ExitTenantError)
			}
			if obs := failedBuildkit(t, native, tc.code, tc.message); obs.ExitCode == nil || *obs.ExitCode != tc.want {
				t.Errorf("exit = %v, want %d (observation %+v)", obs.ExitCode, tc.want, obs)
			}
		})
	}

	o := opts()
	for _, tc := range []struct {
		name   string
		reason string
		pod    []podOpt
		want   *int32
	}{
		{"buildkit killed for memory", batchv1.JobReasonPodFailurePolicy,
			[]podOpt{initTerminated(buildkitPhase, exitKilled, "OOMKilled", 10*time.Second, 90*time.Second)}, new(int32(exitKilled))},
		{"stopped at its time limit", batchv1.JobReasonDeadlineExceeded,
			[]podOpt{initTerminated(buildkitPhase, 143, "Error", 10*time.Second, 90*time.Second)}, new(int32(exitKilled))},
		{"stopped at its time limit with no pod left", batchv1.JobReasonDeadlineExceeded, nil, new(int32(exitKilled))},
		{"a push that failed", batchv1.JobReasonBackoffLimitExceeded, []podOpt{
			initTerminated(buildkitPhase, 0, "Completed", 10*time.Second, 90*time.Second),
			mainTerminated(pushContainer, 1, "Error", 90*time.Second, 95*time.Second),
		}, new(int32(1))},
		// The phase's own command's exit is replaced by its class.
		{"a tenant failure BuildKit names no process for", batchv1.JobReasonPodFailurePolicy,
			[]podOpt{initTerminated(clonePhase, ExitTenantError, "Error", 0, 10*time.Second)}, nil},
		{"a transient failure", batchv1.JobReasonBackoffLimitExceeded,
			[]podOpt{initTerminated(clonePhase, ExitTransient, "Error", 0, 10*time.Second)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := failedJob(verdictJob(o), tc.reason, 91*time.Second)
			objs := []podOpt{podPhase(corev1.PodFailed)}
			obs := observe(t, o, j, verdictPod(j, append(objs, tc.pod...)...))
			if obs.Phase != PhaseFailed {
				t.Fatalf("observation = %+v, want failed", obs)
			}
			switch {
			case tc.want == nil && obs.ExitCode != nil:
				t.Errorf("exit = %d, want none", *obs.ExitCode)
			case tc.want != nil && (obs.ExitCode == nil || *obs.ExitCode != *tc.want):
				t.Errorf("exit = %v, want %d", obs.ExitCode, *tc.want)
			}
		})
	}
}
