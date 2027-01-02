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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// exerciseResumedStart plays a Suspend undone at once, and what resembles one,
// through the reconciler's own guards against one store (w8-routine/649).
// newApp returns a fresh app id with no checkpoint. delivered lists the types
// of the facts the webhook and alert email workers read for it, or is nil.
func exerciseResumedStart(t *testing.T, st Store, newApp func(t *testing.T) string, delivered func(t *testing.T, appID string) []string) {
	base := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	// app is the App at generation, with a Ready condition the operator wrote
	// at generation observed and last flipped at since.
	app := func(generation, observed int64, phase appv1alpha1.AppPhase, ready metav1.ConditionStatus, reason string, since int) *appv1alpha1.App {
		cr := readyCR(phase, ready, reason, at(since))
		cr.Generation, cr.Status.Conditions[0].ObservedGeneration = generation, observed
		return cr
	}
	up := func(generation, observed int64, since int) *appv1alpha1.App {
		return app(generation, observed, appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed", since)
	}
	down := func(generation int64, phase appv1alpha1.AppPhase, reason string, since int) *appv1alpha1.App {
		return app(generation, generation, phase, metav1.ConditionFalse, reason, since)
	}
	starting := func(generation int64, since int) *appv1alpha1.App {
		return down(generation, appv1alpha1.PhaseDeploying, "RolloutProgressing", since)
	}
	unready := func(generation int64, since int) *appv1alpha1.App {
		return down(generation, appv1alpha1.PhaseRunning, appv1alpha1.ReasonHealthCheckFailing, since)
	}
	// building is a release that builds while the operator's verdict on the
	// active revision's pods, last flipped at since, is serving.
	building := func(generation int64, serving metav1.ConditionStatus, since int) *appv1alpha1.App {
		reason := appv1alpha1.ReasonReleaseServing
		if serving == metav1.ConditionFalse {
			reason = appv1alpha1.ReasonServingRevisionUnavailable
		}
		cr := down(generation, appv1alpha1.PhaseBuilding, appv1alpha1.ReasonBuilding, 5)
		cr.Status.Conditions = append(cr.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionServing, Status: serving, Reason: reason,
			ObservedGeneration: generation, LastTransitionTime: metav1.NewTime(at(since)),
		})
		return cr
	}
	type step struct {
		sec    int
		action string           // "suspend" or "resume"; "" for a pass
		cr     *appv1alpha1.App // what the pass at sec reads
		open   bool             // a deploy row is open at the pass
	}
	suspend := func(sec int) step { return step{sec: sec, action: "suspend"} }
	resume := func(sec int) step { return step{sec: sec, action: "resume"} }
	pass := func(sec int, cr *appv1alpha1.App) step { return step{sec: sec, cr: cr} }
	deploying := func(sec int, cr *appv1alpha1.App) step { return step{sec: sec, cr: cr, open: true} }
	const pair = "service_suspended@10 service_resumed@11"

	for _, tc := range []struct {
		name  string
		steps []step
		want  string
	}{
		// The start that follows the pair is no event of its own.
		{"the resumed instance starts, no deploy open", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, starting(3, 12)), pass(15, starting(3, 12)), pass(22, starting(3, 12)), pass(25, up(3, 3, 24)),
		}, pair},
		{"the suspend ended a deploy", []step{
			pass(0, up(1, 1, -60)), deploying(5, starting(2, 4)), suspend(10), resume(11),
			pass(12, starting(4, 4)), pass(15, starting(4, 4)), pass(22, starting(4, 4)), pass(25, up(4, 4, 24)),
		}, pair},
		{"a pass runs between the two", []step{
			pass(0, up(1, 1, -60)), suspend(10), pass(10, up(2, 1, -60)), resume(11),
			pass(12, starting(3, 12)), pass(15, starting(3, 12)), pass(22, starting(3, 12)), pass(25, up(3, 3, 24)),
		}, pair},
		{"a pass reads the status from before the suspend", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, up(3, 1, -60)), pass(13, starting(3, 12)), pass(16, starting(3, 12)), pass(23, starting(3, 12)), pass(25, up(3, 3, 24)),
		}, pair},
		{"a pass reads the old instance still serving under a build", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, building(3, metav1.ConditionTrue, -60)),
			pass(13, starting(3, 5)), pass(16, starting(3, 5)), pass(23, starting(3, 5)), pass(25, up(3, 3, 24)),
		}, pair},
		{"a pass reads the stop after the resume", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, app(3, 2, appv1alpha1.PhaseHibernated, metav1.ConditionFalse, appv1alpha1.ReasonSuspended, 11)),
			pass(13, starting(3, 11)), pass(16, starting(3, 11)), pass(23, starting(3, 11)), pass(25, up(3, 3, 24)),
		}, pair},
		{"the pair comes as an earlier resume's instance got ready", []step{
			pass(0, up(1, 1, -60)), suspend(4), pass(6, down(2, appv1alpha1.PhaseHibernated, appv1alpha1.ReasonSuspended, 5)),
			resume(7), pass(8, starting(3, 5)), suspend(10), resume(11), pass(12, up(5, 3, 9)),
			pass(13, starting(5, 12)), pass(16, starting(5, 12)), pass(23, starting(5, 12)), pass(25, up(5, 5, 24)),
		}, "service_suspended@6 service_resumed@9 " + pair},
		{"two pairs in a row", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)), suspend(13), resume(14),
			pass(15, starting(5, 12)), pass(18, starting(5, 12)), pass(25, starting(5, 12)), pass(27, up(5, 5, 26)),
		}, pair + " service_suspended@13 service_resumed@14"},
		{"maintenance mode is switched during the start", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, starting(3, 12)), pass(15, starting(4, 12)), pass(22, starting(4, 12)), pass(25, up(4, 4, 24)),
		}, pair},

		// A start that fails is still a failure.
		{"the resumed instance crash-loops", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)), pass(15, starting(3, 12)),
			pass(18, down(3, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonCrashLoopBackOff, 12)),
			pass(48, down(3, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonCrashLoopBackOff, 12)), pass(62, up(3, 3, 60)),
		}, pair + " server_failed@18 server_available@60"},
		{"the resumed instance cannot pull its image", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11),
			pass(12, down(3, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonImagePullBackOff, 12)),
			pass(15, down(3, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonImagePullBackOff, 12)), pass(62, up(3, 3, 60)),
		}, pair + " server_failed@15 server_available@60"},
		{"the resumed instance's node is lost", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)),
			pass(15, down(3, appv1alpha1.PhaseDeploying, appv1alpha1.ReasonNodeLost, 12)), pass(62, up(3, 3, 60)),
		}, pair + " server_hardware_failure@15 server_available@60"},
		{"the resumed instance never gets ready", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)), pass(15, starting(3, 12)),
			pass(160, starting(3, 12)), pass(310, starting(3, 12)),
			pass(311, starting(3, 12)), pass(341, starting(3, 12)), pass(402, up(3, 3, 400)),
		}, pair + " server_failed@311 server_available@400"},
		{"the first pass over a start that never gets ready comes after its budget", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, up(3, 1, -60)),
			pass(400, starting(3, 12)), pass(403, starting(3, 12)), pass(502, up(3, 3, 500)),
		}, pair + " server_failed@403 server_available@500"},
		{"the service was down before the suspend", []step{
			pass(0, up(1, 1, -60)), pass(5, unready(1, 4)), pass(8, unready(1, 4)), suspend(10), resume(11),
			pass(12, starting(3, 4)), pass(15, starting(3, 4)), pass(25, up(3, 3, 24)),
		}, "server_failed@4 " + pair + " server_available@24"},

		// Nothing else is held: each of these ends in an outage that counts at
		// once.
		{"an outage after the resumed instance was ready", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)), pass(15, up(3, 3, 14)),
			pass(30, unready(3, 29)), pass(33, unready(3, 29)), pass(41, up(3, 3, 40)),
		}, pair + " server_failed@29 server_available@40"},
		{"an outage under a build that began during the start", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)),
			deploying(13, building(4, metav1.ConditionFalse, 12)), deploying(16, building(4, metav1.ConditionFalse, 12)), deploying(20, building(4, metav1.ConditionTrue, 19)),
			deploying(30, building(4, metav1.ConditionFalse, 29)), deploying(33, building(4, metav1.ConditionFalse, 29)), pass(41, up(4, 4, 40)),
		}, pair + " server_failed@29 server_available@40"},
		{"an outage of a service the pair never stopped", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, up(3, 1, -60)), pass(14, up(3, 3, -60)),
			pass(30, unready(3, 29)), pass(33, unready(3, 29)), pass(41, up(3, 3, 40)),
		}, pair + " server_failed@29 server_available@40"},
		{"an outage after a second suspend stopped the service", []step{
			pass(0, up(1, 1, -60)), suspend(10), resume(11), pass(12, starting(3, 12)), suspend(13),
			pass(16, down(4, appv1alpha1.PhaseHibernated, appv1alpha1.ReasonSuspended, 12)), resume(20),
			pass(21, starting(5, 12)), pass(24, starting(5, 12)), pass(27, up(5, 5, 26)),
			pass(30, unready(5, 29)), pass(33, unready(5, 29)), pass(41, up(5, 5, 40)),
		}, pair + " service_suspended@16 service_resumed@26 server_failed@29 server_available@40"},
		{"an outage after a restart during a deploy", []step{
			pass(0, up(1, 1, -60)), deploying(5, starting(2, 4)), deploying(8, starting(3, 4)), deploying(15, starting(3, 4)), pass(21, up(3, 3, 20)),
			pass(30, unready(3, 29)), pass(33, unready(3, 29)), pass(41, up(3, 3, 40)),
		}, "server_failed@29 server_available@40"},
		{"an outage after a sleeping service woke", []step{
			pass(0, up(1, 1, -60)), pass(10, down(1, appv1alpha1.PhaseHibernated, appv1alpha1.ReasonAutoHibernated, 9)),
			pass(20, starting(1, 9)), pass(23, starting(1, 9)), pass(27, up(1, 1, 26)),
			pass(30, unready(1, 29)), pass(33, unready(1, 29)), pass(41, up(1, 1, 40)),
		}, "service_hibernated@10 service_woken@26 server_failed@29 server_available@40"},
		{"an outage after maintenance mode was switched", []step{
			pass(0, up(1, 1, -60)), pass(10, up(2, 1, -60)), pass(12, up(2, 2, -60)),
			pass(30, unready(2, 29)), pass(33, unready(2, 29)), pass(41, up(2, 2, 40)),
		}, "server_failed@29 server_available@40"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			appID := newApp(t)
			r := &Reconciler{Store: st, UnhealthyConfirmGap: defaultUnhealthyConfirmGap}
			var got, types []string
			suspended := false
			for _, s := range tc.steps {
				if s.action != "" {
					suspended = s.action == "suspend"
					if err := st.(SuspensionLogger).RecordServiceSuspensionChange(ctx, appID, suspended, at(s.sec)); err != nil {
						t.Fatal(err)
					}
					continue
				}
				s.cr.Spec.Suspended = suspended
				obs := observedServiceStateFor(appID, s.cr, s.open)
				obs.At, obs.SpecReadAt, obs.StatusReadAt = at(s.sec), at(s.sec), at(s.sec)
				facts, err := st.RecordObservedServiceState(ctx, r.guardServiceObservation(ctx, obs))
				if err != nil {
					t.Fatalf("the pass at %d: %v", s.sec, err)
				}
				for _, f := range facts {
					got = append(got, fmt.Sprintf("%s@%d", f.Type, int(f.At.Sub(base)/time.Second)))
					types = append(types, string(f.Type))
				}
			}
			if joined := strings.Join(got, " "); joined != tc.want {
				t.Fatalf("recorded %q, want %q", joined, tc.want)
			}
			if delivered != nil {
				sent := delivered(t, appID)
				slices.Sort(sent)
				slices.Sort(types)
				if !slices.Equal(sent, types) {
					t.Errorf("webhooks and alert emails read %v, want every recorded fact: %v", sent, types)
				}
			}
		})
	}
}

func TestAResumedStartIsNoOutage(t *testing.T) {
	n := 0
	exerciseResumedStart(t, newMemStore(), func(*testing.T) string {
		n++
		return fmt.Sprintf("srv-resumed-%d", n)
	}, nil)
}

func TestPGAResumedStartIsNoOutage(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	started := time.Now().Add(-time.Minute)
	n := 0
	exerciseResumedStart(t, st, func(t *testing.T) string {
		n++
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("resumed-%d-%s", n, tenant.ID), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatalf("create app: %v", err)
		}
		return app.ID
	}, func(t *testing.T, appID string) []string {
		rows, err := st.ListWebhookEvents(ctx, started, "", time.Now().Add(time.Minute), nil, []string{tenant.ID}, 1000)
		if err != nil {
			t.Fatalf("list webhook events: %v", err)
		}
		var types []string
		for _, row := range rows {
			if row.AppID == appID && row.FactType != "" {
				types = append(types, row.FactType)
			}
		}
		return types
	})
}
