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
	"slices"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// w33/m590: a build that runs out of its 8 GB fails on its first attempt as
// the tenant's, as ADR060 D2 decided, instead of spending two retries and
// reading as an infrastructure failure.

// policyAction is the action the Job controller takes for a failed pod under
// policy, as Kubernetes evaluates it (pkg/controller/job/pod_failure_policy.go):
// the first rule that matches, a rule on exit codes matching a terminated
// init or regular container with a non-zero exit, optionally only the
// container it names. "" is no rule: the failure counts against backoffLimit.
func policyAction(policy *batchv1.PodFailurePolicy, pod *corev1.Pod) batchv1.PodFailurePolicyAction {
	for _, r := range policy.Rules {
		if req := r.OnExitCodes; req != nil {
			for _, cs := range containerStatuses(pod) {
				t := cs.State.Terminated
				if t == nil || t.ExitCode == 0 || (req.ContainerName != nil && *req.ContainerName != cs.Name) {
					continue
				}
				if slices.Contains(req.Values, t.ExitCode) == (req.Operator == batchv1.PodFailurePolicyOnExitCodesOpIn) {
					return r.Action
				}
			}
		}
		for _, want := range r.OnPodConditions {
			for _, c := range pod.Status.Conditions {
				if c.Type == want.Type && c.Status == want.Status {
					return r.Action
				}
			}
		}
	}
	return ""
}

func TestAnOOMKillOfTheBuildFailsItsJobAtOnce(t *testing.T) {
	killed := func(phase string) podOpt {
		if phase == pushContainer {
			return mainTerminated(phase, exitKilled, "OOMKilled", 90*time.Second, 95*time.Second)
		}
		return initTerminated(phase, exitKilled, "OOMKilled", 10*time.Second, 90*time.Second)
	}
	for _, tc := range []struct {
		name string
		pod  []podOpt
		want batchv1.PodFailurePolicyAction
	}{
		{"buildkit OOM-killed", []podOpt{killed(buildkitPhase)}, batchv1.PodFailurePolicyActionFailJob},
		// The kubelet's node-pressure eviction SIGKILLs too, and marks the pod.
		{"buildkit evicted", []podOpt{killed(buildkitPhase), disrupted()}, batchv1.PodFailurePolicyActionIgnore},
		{"a build step OOM-killed inside buildkit", []podOpt{initTerminated(buildkitPhase, ExitTenantError, "OOMKilled", 10*time.Second, 90*time.Second)}, batchv1.PodFailurePolicyActionFailJob},
		// bex's own phases run under limits bex chose: the platform's, retried.
		{"clone OOM-killed", []podOpt{killed(clonePhase)}, ""},
		{"cache restore OOM-killed", []podOpt{killed(cacheRestorePhase)}, ""},
		{"push OOM-killed", []podOpt{initTerminated(buildkitPhase, 0, "Completed", 10*time.Second, 90*time.Second), killed(pushContainer)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := BuildJob(opts(), "img:1")
			if got := policyAction(j.Spec.PodFailurePolicy, verdictPod(j, tc.pod...)); got != tc.want {
				t.Errorf("action = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestABuildThatRanOutOfMemoryIsTheTenants(t *testing.T) {
	o := opts()
	oomKilled := initTerminated(buildkitPhase, exitKilled, "OOMKilled", 10*time.Second, 90*time.Second)
	for _, tc := range []struct {
		name   string
		reason string
		pod    []podOpt
		fault  Fault
		oom    bool
	}{
		{"on its first attempt", batchv1.JobReasonPodFailurePolicy, []podOpt{oomKilled}, FaultTenant, true},
		{"after an older operator's Job spent its retries", batchv1.JobReasonBackoffLimitExceeded, []podOpt{oomKilled}, FaultTenant, true},
		{"then out of time", batchv1.JobReasonDeadlineExceeded, []podOpt{oomKilled}, FaultTimeout, false},
		{"in its push", batchv1.JobReasonBackoffLimitExceeded, []podOpt{
			initTerminated(buildkitPhase, 0, "Completed", 10*time.Second, 90*time.Second),
			mainTerminated(pushContainer, exitKilled, "OOMKilled", 90*time.Second, 95*time.Second),
		}, FaultInfra, false},
		{"killed but not for memory", batchv1.JobReasonBackoffLimitExceeded, []podOpt{
			initTerminated(buildkitPhase, exitKilled, "Error", 10*time.Second, 90*time.Second),
		}, FaultInfra, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := failedJob(verdictJob(o), tc.reason, 91*time.Second)
			obs := observe(t, o, j, verdictPod(j, append([]podOpt{podPhase(corev1.PodFailed)}, tc.pod...)...))
			if obs.Phase != PhaseFailed || obs.Fault != tc.fault || obs.OOMKilled != tc.oom {
				t.Fatalf("observation = %+v, want failed, fault %q, OOMKilled %v", obs, tc.fault, tc.oom)
			}
			if want := map[bool]string{true: "8G"}[tc.oom]; obs.MemoryLimit != want {
				t.Errorf("memory limit = %q, want %q, the buildkit container's", obs.MemoryLimit, want)
			}
		})
	}
}

// A build step the kernel killed inside the buildkit container (cgroup v1, or
// a kernel that kills one process rather than the container) ends BuildKit's
// solve with exit code 137, and the phase exits as a tenant failure.
func TestABuildStepKilledForMemoryIsTheBuildRunningOutOfIt(t *testing.T) {
	native := nativeLogOptions("npm run build")
	_, nativeMessage, nativeExit := runBuildkit(t, native, nativeRunTranscript(native, []string{"vite v5.4.0 building SSR bundle for production..."}, "137"), 1)
	_, crashMessage, _ := runBuildkit(t, native, nativeRunTranscript(native, []string{"Error: boom"}, "1"), 1)
	if nativeExit != ExitTenantError {
		t.Fatalf("the phase exited %d on a killed build step, want %d, which fails the Job at once", nativeExit, ExitTenantError)
	}
	docker := "#9 [4/4] RUN npm run build\n#9 41.2 building...\n#9 ERROR: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 137\n" +
		"------\nerror: failed to solve: process \"/bin/sh -c npm run build\" did not complete successfully: exit code: 137\n"
	for _, tc := range []struct {
		name    string
		o       Options
		message string
		oom     bool
		step    string
	}{
		{"native build command", native, nativeMessage, true, nativeBuildCommandStep},
		{"Dockerfile RUN", opts(), docker, true, buildStepNames[buildkitPhase]},
		{"native build command that crashed", native, crashMessage, false, nativeBuildCommandStep},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := failedJob(verdictJob(tc.o), batchv1.JobReasonPodFailurePolicy, 91*time.Second)
			step := initTerminated(buildkitPhase, ExitTenantError, "Error", 10*time.Second, 90*time.Second)
			withMessage := func(p *corev1.Pod) {
				step(p)
				p.Status.InitContainerStatuses[len(p.Status.InitContainerStatuses)-1].State.Terminated.Message = tc.message
			}
			obs := observe(t, tc.o, j, verdictPod(j, podPhase(corev1.PodFailed), withMessage))
			if obs.Fault != FaultTenant || obs.OOMKilled != tc.oom || obs.FailedStep != tc.step {
				t.Fatalf("observation = %+v, want the tenant's, OOMKilled %v, step %q", obs, tc.oom, tc.step)
			}
			if obs.PlatformFetch != nil {
				t.Errorf("platform fetch = %+v, want none", obs.PlatformFetch)
			}
		})
	}
}
