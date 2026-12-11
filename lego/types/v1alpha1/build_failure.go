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
	"regexp"
	"strings"
)

// BuildFailedMessage opens the reason of a build whose own work failed: its
// build command, a Dockerfile step, or another phase of the build Job, as
// FormatBuildFailed words it (w6/m123). Render's deploy log closes such a
// build with `==> Build failed 😞` (w8/393). It opens a sentence, as Render's
// reasons do (w3-routine/248).
const BuildFailedMessage = "Build failed"

// The reasons of the build's two other terminal failures open with these
// (w3-routine/248): one that failed for an infrastructure fault, and one reaped
// at its time limit. Neither is the build's own failure (IsBuildFailed).
const (
	BuildInfrastructureFailureMessage = "Build failed for an infrastructure reason and was retried"
	BuildTimeLimitMessage             = "Build exceeded its time limit"
)

// buildFailedNoTail ends a build failure whose output capture did not survive.
const buildFailedNoTail = " — check the build logs for the failing step's output"

// FormatBuildFailed is the reason of a build whose own work failed: the step
// that failed ("" when none is named), then that step's output tail, or a
// pointer at the build logs when the capture did not survive.
func FormatBuildFailed(step, tail string) string {
	msg := BuildFailedMessage
	if step != "" {
		msg += " in the " + step + " step"
	}
	if tail == "" {
		return msg + buildFailedNoTail
	}
	return msg + ":\n" + tail
}

// PublishStep is the step FormatBuildFailed names for a static site's publish
// Job: its checkout of a site with no build command, or its copy out of a
// built image. That Job's output never reaches the build log, so bex-api
// writes what the step said into the log before Render's verdict (w8/395).
const PublishStep = "publish"

// PublishOutput is what the publish Job's failing step said, from a reason
// FormatBuildFailed(PublishStep, output) wrote; ok is false for any other
// reason, a build's own failure included.
func PublishOutput(reason string) (output string, ok bool) {
	rest, ok := cutBuildFailedMessage(reason)
	if !ok {
		return "", false
	}
	return strings.CutPrefix(rest, " in the "+PublishStep+" step:\n")
}

// cutBuildFailedMessage is reason after the opening FormatBuildFailed wrote.
// A row stored before w3-routine/248 opened in lower case, and its log still
// closes as Render's does.
func cutBuildFailedMessage(reason string) (rest string, ok bool) {
	raised, _ := raiseOpening(reason)
	return strings.CutPrefix(raised, BuildFailedMessage)
}

// IsBuildFailed reports a reason FormatBuildFailed or BuildOutOfMemoryReason
// wrote: a build whose own work failed, running out of its memory included,
// which Render's log closes with `==> Build failed` (w33/m590). A build that
// ran out of its time limit, failed for an infrastructure fault, or never ran
// reads otherwise, and so does any reason the control plane wrote.
func IsBuildFailed(reason string) bool {
	if IsBuildOutOfMemory(reason) {
		return true
	}
	rest, ok := cutBuildFailedMessage(reason)
	if !ok {
		return false
	}
	if step, named := strings.CutPrefix(rest, " in the "); named {
		if _, rest, ok = strings.Cut(step, " step"); !ok {
			return false
		}
	}
	return strings.HasPrefix(rest, ":\n") || rest == buildFailedNoTail
}

// BuildOutOfMemoryReason is the reason of a build whose image phase ran out of
// its memory limit (w33/m590), a Kubernetes quantity ("8G"): Render's own
// sentence, "Ran out of memory (used over 8GB) while building your code", then
// what to do about it. It replaces the failing step's output tail, which
// stops wherever the kernel's kill cut it off.
func BuildOutOfMemoryReason(limit string) string {
	return FormatDeployReason(DeployReasonBuildOutOfMemory, DeployReasonParam{Name: "memory", Value: memoryInRenderWords(limit)})
}

// buildOutOfMemoryHead opens every BuildOutOfMemoryReason, so IsBuildOutOfMemory
// parses only a reason that can be one.
const buildOutOfMemoryHead = "Ran out of memory (used over "

// IsBuildOutOfMemory reports a reason BuildOutOfMemoryReason wrote.
func IsBuildOutOfMemory(reason string) bool {
	if !strings.HasPrefix(reason, buildOutOfMemoryHead) {
		return false
	}
	code, _, ok := ParseDeployReason(reason)
	return ok && code == DeployReasonBuildOutOfMemory
}

var memoryQuantity = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([KMGT])i?$`)

// memoryInRenderWords is a memory quantity as Render words a limit, "8GB",
// "1.5GB" or "512MB": decimal and binary units read alike, as the
// dashboard reads a plan's "512Mi". Any other quantity is given as it is.
func memoryInRenderWords(quantity string) string {
	m := memoryQuantity.FindStringSubmatch(quantity)
	if m == nil {
		return quantity
	}
	return m[1] + m[2] + "B"
}
