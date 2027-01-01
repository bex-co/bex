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

// w8/385: the reconciler's pass over an open row times the port scan from the
// operator's Ready diagnosis, through the same write as the stall reason.
func TestReconcilerTimesThePortScanFromTheReadyDiagnosis(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	m.deploys["dep-1"] = Deploy{ID: "dep-1", Generation: 2, Status: DeployUpdateInProgress, CreatedAt: time.Now()}
	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout}
	app := &appv1alpha1.App{}
	app.Generation = 2
	app.Status.ReleaseGeneration = 2
	app.Status.Phase = appv1alpha1.PhaseDeploying
	pass := func(reason, message string) Deploy {
		t.Helper()
		app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
			Reason: reason, Message: message, ObservedGeneration: 2}}
		r.recordDeploy(ctx, DesiredApp{}, m.deploys["dep-1"], app)
		return m.deploys["dep-1"]
	}

	if d := pass(appv1alpha1.ReasonHTTPPortDiscovery, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHTTPPortWaiting)); d.PortScanSince != nil {
		t.Fatalf("waiting to start: scan started at %v", d.PortScanSince)
	}
	d := pass(appv1alpha1.ReasonHTTPPortDiscovery, appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHTTPPortNoneYet))
	if d.PortScanSince == nil || d.PortScanUntil != nil {
		t.Fatalf("no open port: scan = (%v, %v), want started", d.PortScanSince, d.PortScanUntil)
	}
	since := *d.PortScanSince
	noOpenPort := appv1alpha1.OpenPortProbeStallReason("startup", 0) +
		appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintBackgroundWorker)
	if d := pass("HealthCheckFailing", noOpenPort); !d.PortScanSince.Equal(since) || d.PortScanUntil != nil {
		t.Fatalf("still scanning: scan = (%v, %v), want (%v, nil)", d.PortScanSince, d.PortScanUntil, since)
	}
	if d := pass("RolloutProgressing", ""); d.PortScanUntil == nil {
		t.Fatalf("check passed: scan = (%v, nil), want ended", d.PortScanSince)
	}
}

// What Ready says of a rollout stalled on its TCP check, before the port scan
// has read the instance and once it found no open port.
var (
	stallUnscanned  = appv1alpha1.ProbeStallReason("startup", true, "", "10000", 0)
	stallNoOpenPort = stallUnscanned + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintNoOpenPort,
		appv1alpha1.DeployReasonParam{Name: "port", Value: "10000"})
)

// w3-routine/371: a pass whose reading says nothing newer of the rollout leaves
// the stall and its scan alone: one that read the status before another
// replica's pass did, and one that read Ready before the operator observed a
// setting saved during the rollout.
func TestReconcilerKeepsTheScanOnAReadingThatSaysNothingNew(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	m.deploys["dep-1"] = Deploy{ID: "dep-1", Generation: 2, Status: DeployUpdateInProgress, CreatedAt: time.Now()}
	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout}
	app := &appv1alpha1.App{}
	app.Generation, app.Status.ReleaseGeneration, app.Status.Phase = 2, 2, appv1alpha1.PhaseDeploying
	read := time.Now()
	pass := func(after time.Duration, message string) Deploy {
		t.Helper()
		app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
			Reason: appv1alpha1.ReasonHealthCheckFailing, Message: message, ObservedGeneration: 2}}
		r.recordDeploy(ctx, DesiredApp{StatusReadAt: read.Add(after)}, m.deploys["dep-1"], app)
		return m.deploys["dep-1"]
	}
	scanning := func(d Deploy, when string) {
		t.Helper()
		if d.StallReason != stallNoOpenPort || d.PortScanSince == nil || d.PortScanUntil != nil {
			t.Fatalf("%s: stall %q, scan = (%v, %v), want the no-open-port stall and a running scan", when, d.StallReason, d.PortScanSince, d.PortScanUntil)
		}
	}

	scanning(pass(10*time.Second, stallNoOpenPort), "no open port")
	scanning(pass(9*time.Second, stallUnscanned), "another replica's older reading")
	app.Generation = 3
	scanning(pass(20*time.Second, stallNoOpenPort), "a setting saved during the rollout")
	app.Generation = 2
	if d := pass(30*time.Second, stallUnscanned); d.StallReason != stallUnscanned || d.PortScanUntil == nil {
		t.Fatalf("a newer reading: stall %q, scan until %v, want it over", d.StallReason, d.PortScanUntil)
	}
}
