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
	"unicode"
	"unicode/utf8"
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

// The reasons that open with the brand (platform_error) or a value
// ({host}, {cause}, {noun}) rather than a word of their own (w3-routine/245).
var reasonsOpeningWithAValue = []string{
	DeployReasonPlatformError, DeployReasonImageCredential, DeployReasonImageSourceCredential, DeployReasonImageUnavailableServing, DeployReasonQueuedBuildLimit,
}

// sentenceReasons is every reason and every part that stands as a sentence of
// its own (a never-started build's queue wait is one too), formatted with
// sample values; a hint continues the sentence before it.
func sentenceReasons() map[string]string {
	values := map[string]string{
		"image": "ghcr.io/acme/app:1", "host": "ghcr.io", "status": "403", "minutes": "10", "size": "12.5",
		"user": "app", "platform": "linux/amd64", "memory": "512MB", "code": "1", "kind": "startup", "path": "/healthz", "port": "3000",
		"restarts": "2", "hint": " The process is listening on port 8080.", "wait": "3h0m0s", "deploy": "dep-abc",
		"cause": "workspace has 2/2 concurrent builds active; waiting for a slot", "detail": "the scheduler is busy",
		"resources": "cpu, memory", "active": "2", "limit": "2", "noun": "workspace", "ref": "abc123",
		"database": "dpg-abc", "keyvalue": "red-abc", "service": "srv-abc", "ports": "8080, 9090", "result": "HTTP 503",
		"reserved": "18012", "previous": "8080", "env": "10000", "program": "/app/run",
	}
	reasons := map[string]string{}
	for code, tmpl := range DeployReasonTemplates() {
		if strings.HasPrefix(code, "hint_") {
			continue
		}
		var params []DeployReasonParam
		for _, m := range deployReasonParam.FindAllStringSubmatch(tmpl, -1) {
			params = append(params, DeployReasonParam{Name: m[1], Value: values[m[1]]})
		}
		reasons[code] = FormatDeployReason(code, params...)
	}
	return reasons
}

// w3-routine/245: every reason opens a sentence in the deploy page's Notices,
// the deploys list row, the Events row, REST, MCP and the failure email, as
// w1/171 made the health-check stall do: a crash, a missing image, a
// pre-deploy failure, a timed-out build and a queued build alike.
func TestEveryDeployReasonOpensASentence(t *testing.T) {
	reasons := sentenceReasons()
	reasons["StartupCrashReason"] = StartupCrashReason(1, 10000)
	reasons["StartupCrashReason exit 0"] = StartupCrashReason(0, 10000)
	for name, s := range reasons {
		if slices.Contains(reasonsOpeningWithAValue, name) {
			continue
		}
		for _, form := range []string{s, TerminalStallText(s)} {
			if r, _ := utf8.DecodeRuneInString(form); !unicode.IsUpper(r) {
				t.Errorf("%s opens in lower case: %q", name, form)
			}
		}
	}
	for _, code := range reasonsOpeningWithAValue {
		if _, ok := reasons[code]; !ok {
			t.Errorf("%s is no reason", code)
		}
	}
}

// A reason stored before its template opened a sentence (w1/171,
// w3-routine/245), in lower case, still reads as the code and values it was
// written from, so a past deploy reads the sentence in en and its own words
// in every other language; so does a queue wait stored as a never-started
// build's cause.
func TestALowerCaseReasonStoredBeforeStillReadsAsItsCode(t *testing.T) {
	parts := DeployReasonPartTemplates()
	for code, s := range sentenceReasons() {
		stored := strings.ToLower(s[:1]) + s[1:]
		if _, part := parts[code]; part {
			got, remainder := ParseDeployReasonParts(stored)
			want, _ := ParseDeployReasonParts(s)
			if len(got) != 1 || remainder != "" || got[0].Code != code || got[0].Text != stored || !slices.Equal(got[0].Params, want[0].Params) {
				t.Errorf("ParseDeployReasonParts(%q) = %v %q, want %s", stored, got, remainder, code)
			}
			continue
		}
		gotCode, gotParams, ok := ParseDeployReason(stored)
		_, wantParams, _ := ParseDeployReason(s)
		if !ok || gotCode != code || !slices.Equal(gotParams, wantParams) {
			t.Errorf("ParseDeployReason(%q) = %q %v %v, want %q %v", stored, gotCode, gotParams, ok, code, wantParams)
		}
	}
	// A cause stored in lower case reads as its part.
	stored := "the build never started: the cluster's build capacity is full; waiting for a slot"
	code, params, ok := ParseDeployReason(stored)
	if !ok || code != DeployReasonBuildNeverStarted || len(params) != 1 {
		t.Fatalf("ParseDeployReason(%q) = %q %v %v", stored, code, params, ok)
	}
	if got, remainder := ParseDeployReasonParts(params[0].Value); len(got) != 1 || got[0].Code != DeployReasonQueuedClusterFull || remainder != "" {
		t.Errorf("the cause %q reads as %v %q", params[0].Value, got, remainder)
	}
	// The pre-deploy launch failure the deploy log closes with exit 128.
	if !IsPreDeployCouldNotLaunch("the pre-deploy command could not start: the program \"x\" does not exist in this image" + PreDeployNeverRanSuffix) {
		t.Error("a lower-case pre-deploy launch failure is no longer one")
	}
	// Only a template's own opening is read that way.
	for _, text := range []string{"the container is running but its owner stopped it", "container exited because its owner stopped it"} {
		if code, _, ok := ParseDeployReason(text); ok {
			t.Errorf("an unrelated sentence %q parsed as %q", text, code)
		}
	}
}

// w3-routine/299: a program the runtime could not start was a sentence with no
// template, the container's in lower case. A row stored then reads as its code
// and program, and so does today's sentence, word for word but the capital.
func TestAStartFailureStoredBeforeItsTemplateReadsAsItsCode(t *testing.T) {
	const (
		neverRan  = " The program never ran, so there is no application output in the logs."
		check     = neverRan + " Check the Docker Command and the image's entrypoint."
		shell     = neverRan + " A Docker Command runs through /bin/sh -c, so clear the Docker Command to use the image's default program, or use an image that includes /bin/sh."
		preDeploy = "; the program never ran, so there are no pre-deploy logs"
	)
	for _, tc := range []struct{ code, program, stored string }{
		{DeployReasonStartProgramMissing, "/no/such/binary", `container could not start: the startup program "/no/such/binary" does not exist in this image.` + check},
		{DeployReasonStartProgramNotExecutable, "./run-app", `container could not start: the startup program "./run-app" is not executable in this image.` + check},
		{DeployReasonStartProgramNotExecuted, "server", `container could not start: the container runtime could not execute the startup program "server".` + check},
		{DeployReasonStartShellMissing, "/bin/sh", `container could not start: the startup program "/bin/sh" does not exist in this image.` + shell},
		{DeployReasonStartShellNotExecutable, "/bin/sh", `container could not start: the startup program "/bin/sh" is not executable in this image.` + shell},
		{DeployReasonStartShellNotExecuted, "/bin/sh", `container could not start: the container runtime could not execute the startup program "/bin/sh".` + shell},
		{DeployReasonStartEnvironmentTooLarge, "/whoami", `container could not start: the environment is too large to start "/whoami": one variable can be at most 128 KiB and the whole environment about 2 MiB.` +
			neverRan + " Move large values into secret files, or unlink an environment group."},
		{DeployReasonStartCouldNotLaunch, "", "container could not start: the container runtime could not launch the startup program." + check},
		{DeployReasonPreDeployProgramMissing, "release", `the pre-deploy command could not start: the program "release" does not exist in this image` + preDeploy},
		{DeployReasonPreDeployProgramNotExecutable, "./migrate", `the pre-deploy command could not start: the program "./migrate" is not executable in this image` + preDeploy},
		{DeployReasonPreDeployProgramNotExecuted, "./migrate", `the pre-deploy command could not start: the container runtime could not execute "./migrate"` + preDeploy},
	} {
		var want []DeployReasonParam
		if tc.program != "" {
			want = []DeployReasonParam{{Name: "program", Value: tc.program}}
		}
		sentence := strings.ToUpper(tc.stored[:1]) + tc.stored[1:]
		if got := FormatDeployReason(tc.code, want...); got != sentence {
			t.Errorf("%s reads %q, want %q", tc.code, got, sentence)
		}
		for _, text := range []string{tc.stored, sentence} {
			if code, params, ok := ParseDeployReason(text); !ok || code != tc.code || !slices.Equal(params, want) {
				t.Errorf("ParseDeployReason(%q) = %q %v %v, want %q %v", text, code, params, ok, tc.code, want)
			}
			if got := IsPreDeployCouldNotLaunch(text); got != strings.HasPrefix(tc.code, "pre_deploy_") {
				t.Errorf("IsPreDeployCouldNotLaunch(%q) = %v", text, got)
			}
		}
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

// w1/m1128: as on Render, the dashboard sets a service's port only through
// its PORT variable, so no reason or hint may send the reader to a port
// setting: every fix that moves the port names PORT.
func TestNoReasonSendsTheReaderToAPortSetting(t *testing.T) {
	retired := []string{"in Settings", "service's port to", "service's port in", "service port to"}
	for _, templates := range []map[string]string{deployReasonTemplates, deployReasonPartTemplates} {
		for code, tmpl := range templates {
			for _, phrase := range retired {
				if strings.Contains(tmpl, phrase) {
					t.Errorf("%s: %q names a port setting (%q); name the PORT environment variable instead", code, tmpl, phrase)
				}
			}
		}
	}
	for _, code := range []string{
		DeployReasonHintImageDeclaredPorts,
		DeployReasonHintEnvPortOnly,
		DeployReasonHintConfiguredPortOnly,
		DeployReasonHintConfiguredPortDeclared,
		DeployReasonHintListeningPorts,
	} {
		if !strings.Contains(deployReasonPartTemplates[code], "PORT environment variable") {
			t.Errorf("%s: %q does not name the PORT environment variable", code, deployReasonPartTemplates[code])
		}
	}
}
