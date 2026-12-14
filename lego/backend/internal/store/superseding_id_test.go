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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m146: newDeploy.id comes only from the cancel reasons bex itself writes.
func TestSupersedingDeployIDReadsOnlyBexsOwnReasons(t *testing.T) {
	for reason, want := range map[string]string{
		supersededByReason("dep-abc123"):    "dep-abc123",
		restartCanceledReason("dep-abc123"): "dep-abc123",
		"Superseded by a newer release":     "",
		suspendCancelReason:                 "",
		"":                                  "",
		"Superseded by dep-x, and more":     "",
		"superseded by dep-abc":             "",
	} {
		if got := SupersedingDeployID(reason); got != want {
			t.Errorf("SupersedingDeployID(%q) = %q, want %q", reason, got, want)
		}
	}
}

// w37/024: supersededCancelSQL and isSupersededCancelReason allow-list only
// DeployReasonSupersededByNewer and DeployReasonSupersededBy; every other
// cancel reason the deploy code writes carries no superseded reason code.
func TestIsSupersededCancelReasonAllowList(t *testing.T) {
	if got := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededByNewer); got != supersededByNewerCancelReason {
		t.Fatalf("DeployReasonSupersededByNewer = %q, want %q", got, supersededByNewerCancelReason)
	}
	if got := supersededByReason("dep-abc123"); got != supersededByPrefix+"dep-abc123" {
		t.Fatalf("supersededByReason = %q, want %q", got, supersededByPrefix+"dep-abc123")
	}

	cases := []struct {
		name   string
		reason string
		want   bool
	}{
		{"superseded by newer release", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededByNewer), true},
		{"superseded by deploy id", supersededByReason("dep-abc123"), true},
		{"user cancel", "", false},
		{"suspend cancel", suspendCancelReason, false},
		{"legacy suspend cancel", appv1alpha1.LegacyCanceledSuspendedReason, false},
		{"restart cancel", restartCanceledReason("dep-abc123"), false},
		{"canceled along with deploy", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongWith, deployParam("dep-abc123")), false},
		{"canceled along with newer", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongNewer), false},
		{"service gone", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartServiceGone), false},
		{"restart wait timed out", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartWaitTimedOut, appv1alpha1.DeployReasonParam{Name: "wait", Value: "3h0m0s"}), false},
		{"deploy wait timed out", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonDeployWaitTimedOut, appv1alpha1.DeployReasonParam{Name: "wait", Value: "3h0m0s"}), false},
		{"deferred deploy could not run", `the deploy could not run: conflict: service "web" is suspended`, false},
		{"deferred restart could not run", `the restart could not run: conflict: service "web" is suspended`, false},
		{"deferred rollback could not run", `the rollback could not run: conflict: service "web" is suspended`, false},
		{"build trigger failed", "the build trigger failed", false},
		{"planned service deleted", "the service was deleted", false},
		{"planned service suspended", "the service is suspended", false},
		{"planned service unlinked", "the service was unlinked from the build source", false},
		{"carrier build canceled", "build bld-abc123 was canceled", false},
		{"trailing text after dep id", "Superseded by dep-x, and more", false},
		{"empty dep id", "Superseded by dep-", false},
		{"arbitrary superseded text", "Superseded by something else", false},
		{"lowercase superseded", "superseded by dep-abc123", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isSupersededCancelReason(tc.reason); got != tc.want {
				t.Errorf("isSupersededCancelReason(%q) = %v, want %v", tc.reason, got, tc.want)
			}
		})
	}
}

// The close records only its own release's structured cause.
func TestDeployCloseEndIsReleaseAttributed(t *testing.T) {
	exit := int32(2)
	app := appWithRolloutFailure(7, &exit, 900)
	if got := deployCloseEnd(app, Deploy{Generation: 7}, DeployUpdateFailed); got.ExitCode == nil || *got.ExitCode != 2 || got.TimedOutSeconds != 900 {
		t.Fatalf("own release = %+v", got)
	}
	// w10/m780: an eviction closes with Render's evictionReason, in its words.
	evicted := appWithRolloutFailure(7, nil, 900)
	evicted.Status.RolloutFailure.Evicted = true
	evicted.Status.RolloutFailure.EvictionMessage = "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi."
	if got := deployCloseEnd(evicted, Deploy{Generation: 7}, DeployUpdateFailed); got.EvictionReason != "Size of ephemeral filesystem exceeded the limit of 1GB." ||
		got.ExitCode != nil || got.TimedOutSeconds != 900 {
		t.Fatalf("evicted release = %+v", got)
	}
	if got := deployCloseEnd(app, Deploy{Generation: 7}, DeployUpdateFailed); got.EvictionReason != "" {
		t.Fatalf("a crash closes with an eviction reason: %+v", got)
	}
	for name, got := range map[string]DeployEnd{
		"other release": deployCloseEnd(app, Deploy{Generation: 6}, DeployUpdateFailed),
		"not a rollout": deployCloseEnd(app, Deploy{Generation: 7}, DeployBuildFailed),
		"no generation": deployCloseEnd(app, Deploy{}, DeployUpdateFailed),
	} {
		if got != (DeployEnd{}) {
			t.Errorf("%s = %+v, want nothing", name, got)
		}
	}
}

func appWithRolloutFailure(generation int64, exit *int32, timedOut int32) *appv1alpha1.App {
	return &appv1alpha1.App{Status: appv1alpha1.AppStatus{RolloutFailure: &appv1alpha1.RolloutFailureStatus{
		Generation: generation, ExitCode: exit, TimedOutSeconds: timedOut,
	}}}
}
