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
	"os"
	"path/filepath"
	"strings"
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
// bex chose to name a failure's class. w6/412: a failure BuildKit names no
// process for reads the exit of the command the phase ran, which bex's class
// replaced: buildctl's 1 for a Dockerfile that does not parse or COPYs a
// missing file (and for the missing Dockerfile the clone step refuses in
// BuildKit's words), git's 128 for a clone of a ref the repository does not
// have, and the failure reason never shows the line that carried it.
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
		// A class whose phase reported no command's exit: its status file
		// was lost, or an older operator's phase wrote none.
		{"a tenant failure that reported no exit", batchv1.JobReasonPodFailurePolicy,
			[]podOpt{initTerminated(clonePhase, ExitTenantError, "Error", 0, 10*time.Second)}, nil},
		{"a transient failure that reported no exit", batchv1.JobReasonBackoffLimitExceeded,
			[]podOpt{initFailed(clonePhase, ExitTransient, "fatal: unable to access 'https://github.com/bex-co/hello/': Could not resolve host: github.com\n")}, nil},
		{"a transient failure", batchv1.JobReasonBackoffLimitExceeded,
			[]podOpt{initFailed(clonePhase, ExitTransient, phaseExitMarker+"128\nfatal: unable to access 'https://github.com/bex-co/hello/': Could not resolve host: github.com\n")}, new(int32(128))},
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

	// w6/412: the phases bex classifies, run as BuildJob gives them, report
	// the exit of the command they ran.
	dockerfile := opts()
	dockerfile.Builder = BuilderDockerfile
	for _, tc := range []struct {
		name, transcript, verdict string
	}{
		{"a Dockerfile that does not parse", "#1 [internal] load build definition from Dockerfile\n#1 transferring dockerfile: 66B done\n#1 DONE 0.0s\n" +
			"Dockerfile:3\n--------------------\n   1 |     FROM node:20\n   2 |     WORKDIR /app\n   3 | >>> RUNN npm ci\n--------------------\n",
			"error: failed to solve: dockerfile parse error on line 3: unknown instruction: RUNN"},
		{"a COPY of a missing file", "#7 [2/3] COPY missing.txt /app/\n#7 ERROR: failed to calculate checksum of ref 6f7c::abc: \"/missing.txt\": not found\n" +
			"------\n > [2/3] COPY missing.txt /app/:\n------\n",
			"error: failed to solve: failed to compute cache key: failed to calculate checksum of ref 6f7c::abc: \"/missing.txt\": not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, message, code := runBuildkit(t, dockerfile, tc.transcript+tc.verdict+"\n", 1)
			if code != ExitTenantError {
				t.Fatalf("the phase exited %d, want the tenant class %d", code, ExitTenantError)
			}
			obs := failedBuildkit(t, dockerfile, code, message)
			if obs.ExitCode == nil || *obs.ExitCode != 1 {
				t.Errorf("exit = %v, want buildctl's 1 (message %q)", obs.ExitCode, message)
			}
			if strings.Contains(obs.Tail, phaseExitMarker) || !strings.HasSuffix(obs.Tail, tc.verdict) {
				t.Errorf("failure reason %q, want BuildKit's words alone, ending %q", obs.Tail, tc.verdict)
			}
		})
	}

	t.Run("the missing Dockerfile the clone step refuses", func(t *testing.T) {
		dir := t.TempDir()
		said, code, ran := runSourceChecksExit(t, Options{Builder: BuilderDockerfile, DockerfilePath: "Dockerfile.prod"}, dir)
		if code != ExitTenantError || ran == nil || *ran != 1 {
			t.Errorf("exit %d reporting %v, want the tenant class reporting BuildKit's 1:\n%s", code, ran, said)
		}
		// A refusal of bex's own stands in for no command, and reports none.
		if _, code, ran := runSourceChecksExit(t, Options{Builder: BuilderDockerfile, RootDir: "app"}, dir); code != ExitTenantError || ran != nil {
			t.Errorf("a missing root directory exited %d reporting %v, want the tenant class reporting none", code, ran)
		}
	})

	t.Run("a clone of a ref the repository does not have", func(t *testing.T) {
		repo, _ := cloneFixture(t)
		o := opts()
		o.Repo, o.Ref, o.Branch = "file://"+repo, "no-such-branch-412", "no-such-branch-412"
		term := filepath.Join(t.TempDir(), "termination-log")
		out, code := runCloneRewritten(t, o, t.TempDir(), strings.NewReplacer("/dev/termination-log", term))
		if code != ExitTenantError {
			t.Fatalf("clone exited %d, want the tenant class %d:\n%s", code, ExitTenantError, out)
		}
		message, err := os.ReadFile(term)
		if err != nil {
			t.Fatal(err)
		}
		j := failedJob(verdictJob(o), batchv1.JobReasonPodFailurePolicy, 11*time.Second)
		obs := observe(t, o, j, verdictPod(j, podPhase(corev1.PodFailed), initFailed(clonePhase, int32(code), string(message))))
		if obs.ExitCode == nil || *obs.ExitCode != 128 {
			t.Errorf("exit = %v, want git's 128 (message %q)", obs.ExitCode, message)
		}
		if strings.Contains(obs.Tail, phaseExitMarker) || !strings.Contains(obs.Tail, "no-such-branch-412") {
			t.Errorf("failure reason %q, want git's words alone", obs.Tail)
		}
	})
}

// initFailed adds a terminated init container that exited exit and left
// message as its termination message.
func initFailed(name string, exit int32, message string) podOpt {
	return func(p *corev1.Pod) {
		cs := terminatedStatus(name, exit, "Error", 0, 10*time.Second)
		cs.State.Terminated.Message = message
		p.Status.InitContainerStatuses = append(p.Status.InitContainerStatuses, cs)
	}
}
