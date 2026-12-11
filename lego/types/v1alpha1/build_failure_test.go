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

package v1alpha1

import (
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestIsBuildFailedReadsOnlyWhatFormatBuildFailedWrote is w8/393: bex-api
// closes a build's log with Render's `==> Build failed 😞` only for a build
// whose own work failed, so the reason the operator formats must read back as
// one, and the build's other failures must not.
func TestIsBuildFailedReadsOnlyWhatFormatBuildFailedWrote(t *testing.T) {
	for _, c := range []struct{ step, tail, want string }{
		{"build command", "error: build command 'exit 3' exited with code 3",
			"Build failed in the build command step:\nerror: build command 'exit 3' exited with code 3"},
		{"docker build", "", "Build failed in the docker build step — check the build logs for the failing step's output"},
		{"", "boom", "Build failed:\nboom"},
		{"", "", "Build failed — check the build logs for the failing step's output"},
	} {
		got := FormatBuildFailed(c.step, c.tail)
		if got != c.want {
			t.Fatalf("FormatBuildFailed(%q, %q) = %q, want %q", c.step, c.tail, got, c.want)
		}
		if !IsBuildFailed(got) {
			t.Fatalf("IsBuildFailed(%q) = false, want true", got)
		}
	}
	for _, reason := range []string{
		"",
		"Build failed",
		"build failed",
		"boom",
		BuildInfrastructureFailureMessage + " — this was not caused by a change in your code; trigger a new deploy to retry, and contact support if it keeps happening",
		BuildTimeLimitMessage + " (60 minutes) — reduce work done at build time, or enable the build cache so unchanged layers are reused",
		// Rows stored before w3-routine/248.
		"build failed for an infrastructure reason and was retried — this was not caused by a change in your code; trigger a new deploy to retry, and contact support if it keeps happening",
		"build exceeded its time limit (60 minutes) — reduce work done at build time, or enable the build cache so unchanged layers are reused",
		FormatDeployReason(DeployReasonBuildTimedOut),
		FormatDeployReason(DeployReasonBuildAbandoned),
		BuildMinutesExhaustedMessage,
		"build source bld-1: not found",
		"Build failed in the build command",
		"build failed in the build command",
	} {
		if IsBuildFailed(reason) {
			t.Fatalf("IsBuildFailed(%q) = true, want false", reason)
		}
	}
}

// TestEveryBuildFailureReasonOpensASentence is w3-routine/248: Notices, the
// Deploys row and Events print a build's reason as a sentence of its own, as
// Render's are ("Exited with status 1 while building your code."), so each
// reason the build writes opens with a capital, whatever step failed and
// whether its output survived.
func TestEveryBuildFailureReasonOpensASentence(t *testing.T) {
	reasons := []string{BuildInfrastructureFailureMessage, BuildTimeLimitMessage, BuildOutOfMemoryReason("8G")}
	for _, step := range []string{"", "build command", "docker build", "install", "source checkout", PublishStep} {
		for _, tail := range []string{"", "Publish directory nope does not exist!", "npm ERR! missing script: build"} {
			reasons = append(reasons, FormatBuildFailed(step, tail))
		}
	}
	for _, reason := range reasons {
		if first, _ := utf8.DecodeRuneInString(reason); !unicode.IsUpper(first) {
			t.Errorf("%q opens in lower case", reason)
		}
	}
}

// TestABuildFailureStoredInLowerCaseStillReads is w3-routine/248's other
// half: a deploy that failed before its reason opened a sentence stored it in
// lower case, and its log must still close as Render's does, the publish
// step's own output first.
func TestABuildFailureStoredInLowerCaseStillReads(t *testing.T) {
	const said = "Publish directory does-not-exist does not exist!"
	for _, stored := range []string{
		"build failed in the build command step:\nerror: build command 'exit 3' exited with code 3",
		"build failed in the docker build step — check the build logs for the failing step's output",
		"build failed:\nboom",
		"build failed — check the build logs for the failing step's output",
		"build failed in the publish step:\n" + said,
	} {
		if !IsBuildFailed(stored) {
			t.Errorf("IsBuildFailed(%q) = false, want true", stored)
		}
	}
	if got, ok := PublishOutput("build failed in the publish step:\n" + said); !ok || got != said {
		t.Errorf("PublishOutput of a stored publish failure = %q, %v; want %q", got, ok, said)
	}
	if got, ok := PublishOutput("build failed in the build command step:\n" + said); ok {
		t.Errorf("PublishOutput of a stored build command failure = %q, true; want false", got)
	}
}

// TestPublishOutputReadsOnlyThePublishStep is w8/395: the publish Job's output
// never reaches the build log, so bex-api writes what its step said, and only
// that step's; a build's own output is in the log already.
func TestPublishOutputReadsOnlyThePublishStep(t *testing.T) {
	const said = "Publish directory nope does not exist!"
	reason := FormatBuildFailed(PublishStep, said)
	if !IsBuildFailed(reason) {
		t.Fatalf("IsBuildFailed(%q) = false, want true", reason)
	}
	if got, ok := PublishOutput(reason); !ok || got != said {
		t.Fatalf("PublishOutput(%q) = %q, %v; want %q", reason, got, ok, said)
	}
	for _, other := range []string{
		FormatBuildFailed("publish directory", said),
		FormatBuildFailed("", said),
		FormatBuildFailed(PublishStep, ""),
		said,
	} {
		if got, ok := PublishOutput(other); ok {
			t.Fatalf("PublishOutput(%q) = %q, true; want false", other, got)
		}
	}
}

// w33/m590: a build that ran out of its memory reads Render's own sentence
// with its limit in Render's words, and reads back as a build failure whose
// own work failed, so bex-api closes its log with Render's verdict.
func TestABuildOutOfMemoryReasonIsRendersSentence(t *testing.T) {
	for limit, shown := range map[string]string{"8G": "8GB", "16Gi": "16GB", "512Mi": "512MB", "1.5G": "1.5GB", "100m": "100m"} {
		reason := BuildOutOfMemoryReason(limit)
		if want := "Ran out of memory (used over " + shown + ") while building your code. "; len(reason) <= len(want) || reason[:len(want)] != want {
			t.Errorf("BuildOutOfMemoryReason(%q) = %q, want it to open %q", limit, reason, want)
		}
		if !IsBuildOutOfMemory(reason) || !IsBuildFailed(reason) {
			t.Errorf("%q does not read back as a build that ran out of memory", reason)
		}
		code, params, ok := ParseDeployReason(reason)
		if !ok || code != DeployReasonBuildOutOfMemory || len(params) != 1 || params[0] != (DeployReasonParam{Name: "memory", Value: shown}) {
			t.Errorf("ParseDeployReason(%q) = %s %v %v, want %s with memory %s", reason, code, params, ok, DeployReasonBuildOutOfMemory, shown)
		}
	}
	for _, other := range []string{
		"Ran out of memory (used over 8GB) while running your code",
		FormatBuildFailed("build command", "error: build command 'npm run build' exited with code 137"),
		"The instance ran out of memory during startup (512Mi limit on its compute plan; exit code 137) — reduce memory use or choose a larger compute plan",
	} {
		if IsBuildOutOfMemory(other) {
			t.Errorf("IsBuildOutOfMemory(%q) = true", other)
		}
	}
}
