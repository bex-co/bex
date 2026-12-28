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
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// outage_cause_test.go is w3-routine/289: an outage names what stopped the
// instance. A deploy of a service with a disk stops the old instance first, so
// a release that crashes as it starts takes the service down, and its
// server_failed read "The instance failed its health check" for a process that
// had exited with a status.

// crashedDeploy is a service with a disk whose release 2 rolls out over the
// served release 1, down since at for reason. failure is what the operator
// recorded of the release's last exit, nil for none.
func crashedDeploy(reason string, at time.Time, failure *appv1alpha1.RolloutFailureStatus) *appv1alpha1.App {
	cr := readyCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, reason, at)
	cr.Generation, cr.Status.ReleaseGeneration = 2, 2
	cr.Spec.Disk = &appv1alpha1.DiskSpec{SizeGB: 1}
	cr.Status.ServedTier = "starter"
	cr.Status.RolloutFailure = failure
	return cr
}

func rolloutExit(generation int64, code int32, oomKilled bool) *appv1alpha1.RolloutFailureStatus {
	return &appv1alpha1.RolloutFailureStatus{Generation: generation, ExitCode: &code, OOMKilled: oomKilled}
}

func TestObservedOutageNamesItsCause(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	down := now.Add(-20 * time.Second)
	const crash = appv1alpha1.ReasonCrashLoopBackOff
	exits := func(cr *appv1alpha1.App, exits ...appv1alpha1.InstanceExit) *appv1alpha1.App {
		cr.Status.InstanceExits = exits
		return cr
	}
	exit := func(code int32, at time.Time) appv1alpha1.InstanceExit {
		return appv1alpha1.InstanceExit{Instance: "web-a", RestartCount: 1, ExitCode: code, AfterUnready: true, FinishedAt: metav1.NewTime(at)}
	}
	restart := exit(137, now.Add(-time.Second))
	restart.Unhealthy, restart.HealthCheckResult = true, "HTTP health check failed with status code 500"
	evicted := exit(0, now.Add(-time.Second))
	evicted.Evicted = true
	// A build over a served release whose own instance stopped passing its
	// check: the one failing health check an open deploy does not hide.
	building := healthCheckOutage(appv1alpha1.ReasonHealthCheckFailing, "HTTP health check failed with status code 503")
	building.Generation, building.Status.Phase = 2, appv1alpha1.PhaseBuilding
	building.Status.Conditions = append(building.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionServing,
		Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonServingRevisionUnavailable, ObservedGeneration: 2, LastTransitionTime: metav1.NewTime(down)})
	seven, three := int32(7), int32(3)
	for _, tc := range []struct {
		name string
		cr   *appv1alpha1.App
		open bool
		// what the outage names: its reason code, a crash's status, a memory
		// kill's limit, and what a failing health check last got back.
		reason string
		exit   *int32
		memory string
		result string
	}{
		{"a deploy's release exits with a status", crashedDeploy(crash, down, rolloutExit(2, 7, false)), true, EventReasonNonZeroExit, &seven, "", ""},
		{"a deploy's release exits with 0", crashedDeploy(crash, down, rolloutExit(2, 0, false)), true, EventReasonEarlyExit, nil, "", ""},
		{"a deploy's release runs out of memory", crashedDeploy(crash, down, rolloutExit(2, 137, true)), true, EventReasonOOMKilled, nil, "512Mi", ""},
		{"a deploy's image cannot be pulled", crashedDeploy(appv1alpha1.ReasonImagePullBackOff, down, nil), true, EventReasonImagePullBackoff, nil, "", ""},
		{"a deploy's image name is invalid", crashedDeploy(appv1alpha1.ReasonInvalidImageName, down, nil), true, EventReasonImagePullBackoff, nil, "", ""},
		{"a deploy's configuration does not resolve", crashedDeploy(appv1alpha1.ReasonCreateContainerConfigError, down, nil), true, "", nil, "", ""},
		{"the health check fails while a deploy builds", building, true, EventReasonReadinessFailed, nil, "", "HTTP health check failed with status code 503"},

		{"a crash whose exit is not recorded", crashedDeploy(crash, down, nil), true, "", nil, "", ""},
		{"an exit of an earlier failed deploy", crashedDeploy(crash, down, rolloutExit(1, 7, false)), true, "", nil, "", ""},
		{"the served release crashes after a failed deploy", exits(crashedDeploy(crash, down, rolloutExit(2, 7, false)), exit(3, now)), false, EventReasonNonZeroExit, &three, "", ""},

		{"a crash loop names its newest exit", exits(crashedCR(down), exit(3, now), exit(1, now.Add(-10*time.Second))), false, EventReasonNonZeroExit, &three, "", ""},
		{"an exit just before Ready says so", exits(crashedCR(down), exit(3, down.Add(-2*time.Second))), false, EventReasonNonZeroExit, &three, "", ""},
		{"an exit of an earlier outage", exits(crashedCR(down), exit(3, down.Add(-time.Hour))), false, "", nil, "", ""},
		{"an eviction is no exit", exits(crashedCR(down), evicted), false, "", nil, "", ""},
		{"restarts for a failing health check", exits(crashedCR(down), restart), false, EventReasonReadinessFailed, nil, "", restart.HealthCheckResult},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := observedServiceStateFor("srv-1", tc.cr, tc.open)
			if !obs.AvailabilityObserved || obs.Availability != "unhealthy" {
				t.Fatalf("observation = %+v, want an outage", obs)
			}
			facts := observedStateFacts(obs, string(appv1alpha1.PhaseRunning), "healthy", false, time.Time{})
			if len(facts) != 1 || facts[0].Type != EventFactServerFailed {
				t.Fatalf("facts = %+v, want one server_failed", facts)
			}
			f := facts[0]
			if f.ReasonCode != tc.reason || f.MemoryLimit != tc.memory || f.Message != tc.result ||
				!equalPtr(f.ExitCode, tc.exit) {
				t.Errorf("server_failed = %+v (exit %v), want reason %q", f, f.ExitCode, tc.reason)
			}
			if err := validateServiceEventFact(f); err != nil {
				t.Errorf("not a valid fact: %v", err)
			}
			// A guard that holds the conclusion back holds back its cause too.
			held := suppressAvailability(obs)
			if held.ReasonCode != "" || held.ExitCode != nil || held.MemoryLimit != "" || held.HealthCheckResult != "" {
				t.Errorf("a suppressed observation keeps its cause: %+v", held)
			}
		})
	}
}

// One crash of a service with a disk on its deploy records one server_failed,
// which names the exit on the feed and in the sentence its email and push read,
// and one server_available once the served release is back. A service that
// sleeps, and crashes as it wakes, records the same (w4/m230); an instance that
// served before it crashed has recorded its own exit, and the outage adds none.
func TestPGACrashOnADeployRecordsOneFailureNamedByItsExit(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	const crash = appv1alpha1.ReasonCrashLoopBackOff
	asleep := func(at time.Time) *appv1alpha1.App {
		return readyCR(appv1alpha1.PhaseHibernated, metav1.ConditionFalse, appv1alpha1.ReasonAutoHibernated, at)
	}
	deploying := func(reason string, failure *appv1alpha1.RolloutFailureStatus) func(time.Time) *appv1alpha1.App {
		return func(at time.Time) *appv1alpha1.App { return crashedDeploy(reason, at, failure) }
	}
	waking := func(served bool) func(time.Time) *appv1alpha1.App {
		return func(at time.Time) *appv1alpha1.App {
			cr := crashedCR(at.Add(-10 * time.Second))
			cr.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 1, ExitCode: 3, AfterUnready: !served, FinishedAt: metav1.NewTime(at)}}
			return cr
		}
	}
	for _, tc := range []struct {
		name     string
		wake     bool
		down     func(at time.Time) *appv1alpha1.App
		reason   string
		sentence string
		// instance is whether the event is the instance's own exit.
		instance bool
	}{
		{"exit-7", false, deploying(crash, rolloutExit(2, 7, false)), EventReasonNonZeroExit, "An instance exited with status 7.", false},
		{"exit-0", false, deploying(crash, rolloutExit(2, 0, false)), EventReasonEarlyExit, "An instance exited early, with status 0. A service is expected to keep running.", false},
		{"oom", false, deploying(crash, rolloutExit(2, 137, true)), EventReasonOOMKilled, "An instance ran out of memory (512MB limit).", false},
		{"image-pull", false, deploying(appv1alpha1.ReasonImagePullBackOff, nil), EventReasonImagePullBackoff, "", false},
		{"config", false, deploying(appv1alpha1.ReasonCreateContainerConfigError, nil), "", "", false},
		{"wake", true, waking(false), EventReasonNonZeroExit, "An instance exited with status 3.", false},
		{"wake-served", true, waking(true), EventReasonNonZeroExit, "An instance exited with status 3.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "outage-" + tc.name, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			start := time.Now().UTC().Truncate(time.Second).Add(-5 * time.Minute)
			// Two passes at at, in the reconciler's order: the exits first,
			// then the sampled state.
			observe := func(cr *appv1alpha1.App, open bool, at time.Time) {
				t.Helper()
				for i := range 2 {
					if err := st.InsertServiceEventFacts(ctx, instanceExitFacts(app.ID, cr)); err != nil {
						t.Fatalf("record exits: %v", err)
					}
					obs := observedServiceStateFor(app.ID, cr, open)
					obs.At = at.Add(time.Duration(i) * time.Second)
					if _, err := st.RecordObservedServiceState(ctx, obs); err != nil {
						t.Fatalf("record observed state: %v", err)
					}
				}
			}
			observe(healthyCR(start), false, start.Add(time.Second))
			if tc.wake {
				observe(asleep(start.Add(20*time.Second)), false, start.Add(30*time.Second))
			}
			observe(tc.down(start.Add(time.Minute)), !tc.wake, start.Add(70*time.Second))
			observe(healthyCR(start.Add(2*time.Minute)), false, start.Add(125*time.Second))

			rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{FactTypes: []string{string(EventFactServerFailed), string(EventFactServerAvailable)}})
			if err != nil {
				t.Fatal(err)
			}
			var types []string
			for _, r := range rows {
				types = append(types, r.FactType)
			}
			if !slices.Equal(types, []string{string(EventFactServerAvailable), string(EventFactServerFailed)}) {
				t.Fatalf("events, newest first = %v, want one server_failed and its server_available", types)
			}
			failed := rows[1]
			if failed.ReasonCode != tc.reason || (failed.InstanceID != "") != tc.instance {
				t.Errorf("server_failed = %+v, want reason %q, and an instance only for its own exit", failed, tc.reason)
			}
			feed := WebhookEventRow{Key: failed.Key, Source: EventSourceFact, FactType: failed.FactType, ReasonCode: failed.ReasonCode}
			messages, err := st.AlertFactMessages(ctx, []WebhookEventRow{feed})
			if err != nil || messages[failed.Key] != tc.sentence {
				t.Errorf("alert sentence = %q (%v), want %q", messages[failed.Key], err, tc.sentence)
			}
			if IsExitFailure(feed) != (tc.sentence != "") {
				t.Errorf("IsExitFailure = %v for %q", IsExitFailure(feed), tc.reason)
			}
		})
	}
}
