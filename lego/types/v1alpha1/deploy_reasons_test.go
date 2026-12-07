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
	"slices"
	"strings"
	"testing"
)

// healthCheckStalls is every health-check stall code with its sentence,
// found by the wording rather than by the head the templates share, so a head
// reworded in lower case is still checked.
func healthCheckStalls(t *testing.T) map[string]string {
	t.Helper()
	stalls := map[string]string{}
	for code, tmpl := range deployReasonTemplates {
		if !strings.Contains(tmpl, " is running but its {kind} health check ") {
			continue
		}
		stalls[code] = FormatDeployReason(code,
			DeployReasonParam{Name: "kind", Value: "startup"},
			DeployReasonParam{Name: "path", Value: "/healthz"},
			DeployReasonParam{Name: "port", Value: "3000"},
			DeployReasonParam{Name: "restarts", Value: "2"},
			DeployReasonParam{Name: "hint", Value: " The process is listening on port 8080."})
	}
	var waiting, failed bool
	for _, s := range stalls {
		waiting = waiting || strings.Contains(s, ProbeStallWaiting)
		failed = failed || strings.Contains(s, ProbeStallFailed)
	}
	if !waiting || !failed {
		t.Fatalf("health-check stalls %v lack the waiting or the failed form", stalls)
	}
	return stalls
}

// w1/171: the health-check stall is a sentence of its own in the deploy
// page's Notices, the deploys list row, the Events row, REST's stallReason
// and failureReason, MCP and the failure email, so every form of it opens
// with a capital, waiting and failed alike, and so does the in-flight stall
// once the deploy has failed.
func TestEveryHealthCheckStallOpensASentence(t *testing.T) {
	const opening = "The container is running but its startup health check "
	forms := healthCheckStalls(t)
	forms["ProbeStallReason GET"] = ProbeStallReason("startup", false, "/healthz", "3000", 0)
	forms["ProbeStallReason TCP"] = ProbeStallReason("startup", true, "", "3000", 2)
	forms["OtherProbeStallReason"] = OtherProbeStallReason("startup", 0)
	forms["OpenPortProbeStallReason"] = OpenPortProbeStallReason("startup", 1)
	for name, s := range forms {
		for _, form := range []string{s, TerminalStallText(s)} {
			if !strings.HasPrefix(form, opening) {
				t.Errorf("%s reads %q, want it to open with %q", name, form, opening)
			}
		}
	}
}

// A stall stored before w1/171, opening in lower case, still reads as the
// code and values it was written from, so a past deploy's reason keeps its
// wording in every language the dashboard speaks.
func TestALowerCaseHealthCheckStallStoredBeforeStillReadsAsItsCode(t *testing.T) {
	for code, s := range healthCheckStalls(t) {
		stored := strings.ToLower(s[:1]) + s[1:]
		gotCode, gotParams, ok := ParseDeployReason(stored)
		_, wantParams, _ := ParseDeployReason(s)
		if !ok || gotCode != code || !slices.Equal(gotParams, wantParams) {
			t.Errorf("ParseDeployReason(%q) = %q %v %v, want %q %v", stored, gotCode, gotParams, ok, code, wantParams)
		}
	}
	// Only the stall's own opening is read that way.
	if code, _, ok := ParseDeployReason("the container is running but its owner stopped it"); ok {
		t.Errorf("an unrelated sentence parsed as %q", code)
	}
}

// A suspend's cancel reads Render's CancelReasonText (w1/232), and a row
// stored before, "Canceled: the service was suspended", still reads as the
// same code, so a past deploy keeps the sentence in every language.
func TestASuspendCancelReadsRendersSentenceAndTheOldOneStillParses(t *testing.T) {
	if got := FormatDeployReason(DeployReasonCanceledSuspended); got != "Canceled when the service was suspended" {
		t.Errorf("canceled_suspended reads %q", got)
	}
	for _, stored := range []string{FormatDeployReason(DeployReasonCanceledSuspended), LegacyCanceledSuspendedReason} {
		if code, params, ok := ParseDeployReason(stored); !ok || code != DeployReasonCanceledSuspended || len(params) != 0 {
			t.Errorf("ParseDeployReason(%q) = %q %v %v, want %q", stored, code, params, ok, DeployReasonCanceledSuspended)
		}
	}
	// Only the whole old sentence is read that way.
	if code, _, ok := ParseDeployReason(LegacyCanceledSuspendedReason + " twice"); ok {
		t.Errorf("an extended sentence parsed as %q", code)
	}
}
