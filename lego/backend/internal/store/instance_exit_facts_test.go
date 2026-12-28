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
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// instance_exit_facts_test.go is w8/m158 t002. A running service's process
// that exits or is killed for memory was recorded as "The instance failed its
// health check", or, when it restarted before the second sampling pass, not
// at all. The operator records each exit; bex-api writes one server_failed
// per exit with its cause.

func TestInstanceExitFactsCarryTheCauseAndTheInstance(t *testing.T) {
	at := time.Date(2026, 11, 11, 13, 5, 14, 0, time.UTC)
	app := &appv1alpha1.App{}
	app.Status.InstanceExits = []appv1alpha1.InstanceExit{
		{Instance: "web-c", RestartCount: 1, ExitCode: 0, FinishedAt: metav1.NewTime(at.Add(3 * time.Minute))},
		{Instance: "web-b", RestartCount: 2, ExitCode: 137, OOMKilled: true, FinishedAt: metav1.NewTime(at.Add(90 * time.Second))},
		{Instance: "web-a", RestartCount: 1, ExitCode: 3, FinishedAt: metav1.NewTime(at)},
	}
	facts := instanceExitFacts("srv-1", app)
	if len(facts) != 3 {
		t.Fatalf("facts = %+v, want one per exit", facts)
	}
	for i, want := range []struct {
		key, instance, reason string
		exit                  *int32
	}{
		{"exit:srv-1:web-c:1", "web-c", EventReasonEarlyExit, nil},
		{"exit:srv-1:web-b:2", "web-b", EventReasonOOMKilled, nil},
		{"exit:srv-1:web-a:1", "web-a", EventReasonNonZeroExit, new(int32(3))},
	} {
		f := facts[i]
		// The event names the instance by its public id (w5/m87), never the
		// pod name; the key keeps the pod name.
		if f.SourceKey != want.key || f.InstanceID != id.ServiceInstanceID("srv-1", want.instance) || f.InstanceID == want.instance ||
			f.ReasonCode != want.reason || f.Type != EventFactServerFailed || f.AppID != "srv-1" {
			t.Errorf("fact %d = %+v, want key %s instance %s reason %s", i, f, want.key, want.instance, want.reason)
		}
		if (f.ExitCode == nil) != (want.exit == nil) || (f.ExitCode != nil && *f.ExitCode != *want.exit) {
			t.Errorf("fact %d exit code = %v, want %v", i, f.ExitCode, want.exit)
		}
		if err := validateServiceEventFact(f); err != nil {
			t.Errorf("fact %d is not a valid fact: %v", i, err)
		}
	}
	if !facts[2].At.Equal(at) {
		t.Errorf("the fact is dated %s, want the exit's own time %s", facts[2].At, at)
	}
	// w5/m930: a memory kill records the limit of the plan the instances run
	// as it happens, never a plan only saved for the next deploy (w6/m609).
	app.Spec.Tier, app.Status.ServedTier = "standard", "free"
	for i, f := range instanceExitFacts("srv-1", app) {
		if want := map[bool]string{true: "512Mi"}[i == 1]; f.MemoryLimit != want {
			t.Errorf("fact %d memory limit = %q, want %q", i, f.MemoryLimit, want)
		}
	}
	// w10/m780: an eviction is Render's evicted with its evictionReason, under
	// a key of its own, and records no exit status.
	evicted := &appv1alpha1.App{}
	evicted.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-d", RestartCount: 1, Evicted: true,
		EvictionMessage: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.", FinishedAt: metav1.NewTime(at)}}
	if got := instanceExitFacts("srv-1", evicted); len(got) != 1 || got[0].SourceKey != "evict:srv-1:web-d:1" ||
		got[0].ReasonCode != EventReasonEvicted || got[0].Message != "Size of ephemeral filesystem exceeded the limit of 1GB." ||
		got[0].ExitCode != nil || !got[0].isInstanceExit() || !IsEvictionFact("fact:"+got[0].SourceKey) || validateServiceEventFact(got[0]) != nil {
		t.Errorf("an eviction produced %+v", got)
	}
	// w5/m816: a health-check restart of an instance that had been serving is
	// Render's unhealthy with what the check got back, and its exit status
	// when that was not 0, under a key of its own, though it followed the
	// instance's own outage.
	restarted := &appv1alpha1.App{}
	restarted.Status.InstanceExits = []appv1alpha1.InstanceExit{
		{Instance: "web-e", RestartCount: 2, ExitCode: 137, Unhealthy: true, AfterUnready: true,
			HealthCheckResult: "HTTP health check failed with status code 500", FinishedAt: metav1.NewTime(at)},
		{Instance: "web-f", RestartCount: 1, ExitCode: 0, Unhealthy: true, AfterUnready: true, FinishedAt: metav1.NewTime(at)},
	}
	got := instanceExitFacts("srv-1", restarted)
	if len(got) != 2 || got[0].SourceKey != "unhealthy:srv-1:web-e:2" || got[0].ReasonCode != EventReasonHealthCheckRestart ||
		got[0].InstanceID != id.ServiceInstanceID("srv-1", "web-e") || got[0].Message != "HTTP health check failed with status code 500" ||
		got[0].ExitCode == nil || *got[0].ExitCode != 137 || !got[0].isInstanceExit() || !IsHealthCheckRestartFact("fact:"+got[0].SourceKey) ||
		IsEvictionFact("fact:"+got[0].SourceKey) || validateServiceEventFact(got[0]) != nil {
		t.Errorf("a health-check restart produced %+v", got)
	} else if got[1].ExitCode != nil || got[1].Message != "" || got[1].ReasonCode != EventReasonHealthCheckRestart {
		t.Errorf("a health-check restart the process answered with 0 produced %+v, want no exit status", got[1])
	}
	// An exit that followed the outage is not an event.
	followed := &appv1alpha1.App{}
	followed.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 2, ExitCode: 3, AfterUnready: true, FinishedAt: metav1.NewTime(at)}}
	if got := instanceExitFacts("srv-1", followed); len(got) != 0 {
		t.Errorf("an exit that followed the outage produced %+v", got)
	}
	// A service with nothing recorded writes nothing.
	if got := instanceExitFacts("srv-1", &appv1alpha1.App{}); len(got) != 0 {
		t.Errorf("no exits produced %+v", got)
	}
}

// One event per outage: when the process exiting also shows up as a sampled
// outage, the outage adds no server_failed of its own, and its
// server_available still follows. A process that is running and not Ready has
// no exit and keeps the outage's server_failed, and an exit the operator
// marked as following the outage adds nothing, then or after the recovery.
func TestPGAnInstanceExitIsTheOutagesOnlyServerFailed(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)

	appCR := func(phase appv1alpha1.AppPhase, ready metav1.ConditionStatus, reason string) *appv1alpha1.App {
		cr := &appv1alpha1.App{}
		cr.Status.Phase = phase
		cr.Status.ActiveRevision = "rev-1"
		cr.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: ready, Reason: reason}}
		return cr
	}
	healthy := appCR(appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed")
	// What the operator's Ready says of an instance that is down, and "" when
	// it is up.
	const up, crash, check = "", appv1alpha1.ReasonCrashLoopBackOff, appv1alpha1.ReasonHealthCheckFailing

	// followed marks an exit of an instance that had already stopped being
	// ready, as the operator records it.
	exit := func(restart int32, code int32, after time.Duration, followed bool) appv1alpha1.InstanceExit {
		return appv1alpha1.InstanceExit{Instance: "web-a", RestartCount: restart, ExitCode: code, AfterUnready: followed, FinishedAt: metav1.NewTime(time.Now().Add(after))}
	}
	// Each step is what the operator's status shows on a run of passes: the
	// service down, and why, or up, and the exits recorded so far.
	type step struct {
		down  string
		exits []appv1alpha1.InstanceExit
		// transition dates the step's Ready condition now, as the operator
		// writes it: an outage's start, or a recovery's; without one the
		// pass's own time dates an edge.
		transition bool
	}
	// evicted is the kubelet evicting the instance, as the operator records
	// it (w10/m780).
	evicted := func(after time.Duration) appv1alpha1.InstanceExit {
		return appv1alpha1.InstanceExit{Instance: "web-a", RestartCount: 1, Evicted: true,
			EvictionMessage: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.", FinishedAt: metav1.NewTime(time.Now().Add(after))}
	}
	// restart is the kubelet restarting the instance, which had been serving,
	// because its health check kept failing (w5/m816).
	restart := func(code int32, after time.Duration) appv1alpha1.InstanceExit {
		e := exit(1, code, after, true)
		e.Unhealthy, e.HealthCheckResult = true, "HTTP health check failed with status code 500"
		return e
	}
	tableBuilt := time.Now()
	first := exit(1, 3, 0, false)
	// A crash that restarted before the sampler confirmed an outage: no
	// sampled outage, but its server_failed still gets its server_available
	// (t010).
	quick := exit(1, 3, -30*time.Second, false)
	for _, tc := range []struct {
		name          string
		steps         []step
		wantFailed    []string // reason codes of the server_failed facts
		wantAvailable int      // server_available facts; 0 reads as 1
	}{
		{"the process exited with status 3",
			[]step{{crash, []appv1alpha1.InstanceExit{first}, false}, {up, []appv1alpha1.InstanceExit{first}, false}},
			[]string{EventReasonNonZeroExit}, 0},
		{"a running process stopped passing its check",
			[]step{{check, nil, false}, {up, nil, false}},
			[]string{EventReasonReadinessFailed}, 0},
		// The kubelet restarts an instance that keeps failing its check, and a
		// process that handles the signal exits cleanly. The outage already
		// has its event; the exit is not the cause.
		{"a health-check restart of a process that exits cleanly",
			[]step{{check, nil, false}, {check, []appv1alpha1.InstanceExit{exit(1, 0, time.Minute, true)}, false}, {up, []appv1alpha1.InstanceExit{exit(1, 0, time.Minute, true)}, false}},
			[]string{EventReasonReadinessFailed}, 0},
		// A crash loop is one outage: its first exit is the event, and the
		// later ones fall inside it.
		{"a crash loop",
			[]step{
				{crash, []appv1alpha1.InstanceExit{first}, false},
				{crash, []appv1alpha1.InstanceExit{exit(2, 3, time.Minute, true), first}, false},
				{crash, []appv1alpha1.InstanceExit{exit(3, 3, 2*time.Minute, true), exit(2, 3, time.Minute, true), first}, false},
				{up, []appv1alpha1.InstanceExit{exit(3, 3, 2*time.Minute, true), exit(2, 3, time.Minute, true), first}, false},
			},
			[]string{EventReasonNonZeroExit}, 0},
		// The outage is confirmed before the exit reaches status (round 176,
		// w8/m158 t009): the exit arriving second is that outage's cause, and
		// the outage already has its event. One server_failed, not two, and it
		// blames no health check for the exit it could not name.
		{"the outage is recorded before the exit is read",
			[]step{{crash, nil, false}, {crash, []appv1alpha1.InstanceExit{first}, false}, {up, []appv1alpha1.InstanceExit{first}, false}},
			[]string{""}, 0},
		// A crash that recovered does not explain a later outage of a running
		// process (round 176): the later outage has its own event, and each
		// recovery pairs with a failure.
		{"a health-check outage after a recovered crash",
			[]step{
				{crash, []appv1alpha1.InstanceExit{first}, false},
				{up, []appv1alpha1.InstanceExit{first}, false},
				{check, []appv1alpha1.InstanceExit{first}, false},
				{up, []appv1alpha1.InstanceExit{first}, false},
			},
			[]string{EventReasonNonZeroExit, EventReasonReadinessFailed}, 2},
		// The outage starts half a minute after a quick crash: it is its own
		// outage (review of t009), and each failure has its recovery (t010).
		{"an outage half a minute after a crash that recovered unseen",
			[]step{
				{up, []appv1alpha1.InstanceExit{quick}, false},
				{check, []appv1alpha1.InstanceExit{quick}, true},
				{up, []appv1alpha1.InstanceExit{quick}, false},
			},
			[]string{EventReasonNonZeroExit, EventReasonReadinessFailed}, 2},
		// t010: a crash that restarted between two passes. The sampler never
		// saw an outage, and the exit's server_failed still gets one
		// server_available: from the next healthy pass when the recovery was
		// not seen yet...
		{"a crash the sampler never saw",
			[]step{{up, []appv1alpha1.InstanceExit{quick}, false}, {up, []appv1alpha1.InstanceExit{quick}, false}},
			[]string{EventReasonNonZeroExit}, 1},
		// ...and at the Ready transition when the exit is read after it.
		{"an exit read after its recovery was seen",
			[]step{
				{up, nil, true},
				{up, []appv1alpha1.InstanceExit{exit(1, 3, -10*time.Second, false)}, false},
				{up, []appv1alpha1.InstanceExit{exit(1, 3, -10*time.Second, false)}, false},
			},
			[]string{EventReasonNonZeroExit}, 1},
		// w10/m780: the kubelet evicted the only instance, and its replacement
		// starting is the outage. The eviction is its one server_failed, not
		// a failed health check.
		{"the kubelet evicted the instance",
			[]step{{check, []appv1alpha1.InstanceExit{evicted(0)}, false}, {up, []appv1alpha1.InstanceExit{evicted(0)}, false}},
			[]string{EventReasonEvicted}, 0},
		{"an eviction just before its outage's Ready transition",
			[]step{
				{check, []appv1alpha1.InstanceExit{evicted(-3 * time.Second)}, true},
				{up, []appv1alpha1.InstanceExit{evicted(-3 * time.Second)}, false},
			},
			[]string{EventReasonEvicted}, 1},
		// A replacement that came up before the sampler saw an outage.
		{"an eviction the sampler never saw",
			[]step{{up, []appv1alpha1.InstanceExit{evicted(-30 * time.Second)}, false}, {up, []appv1alpha1.InstanceExit{evicted(-30 * time.Second)}, false}},
			[]string{EventReasonEvicted}, 1},
		// w5/m816: the kubelet restarted one instance for its failing health
		// check while the others kept serving. The restart is the event, and
		// it gets its server_available like a crash the sampler never saw.
		{"a health-check restart of one instance among serving ones",
			[]step{{up, []appv1alpha1.InstanceExit{restart(137, -time.Minute)}, false}, {up, []appv1alpha1.InstanceExit{restart(137, -time.Minute)}, false}},
			[]string{EventReasonHealthCheckRestart}, 1},
		// An outage that already recovered does not take in a later restart.
		// (The only instance's restart during its outage is
		// TestPGAHealthCheckRestartDuringItsOutageAddsNothing.)
		{"a health-check restart after an outage recovered",
			[]step{
				{check, nil, false},
				{up, nil, false},
				{up, []appv1alpha1.InstanceExit{restart(137, time.Minute)}, false},
			},
			[]string{EventReasonReadinessFailed, EventReasonHealthCheckRestart}, 2},
		// The exit dated a few seconds before the Ready transition it caused.
		{"an exit just before its outage's Ready transition",
			[]step{
				{crash, []appv1alpha1.InstanceExit{exit(1, 3, -3*time.Second, false)}, true},
				{up, []appv1alpha1.InstanceExit{exit(1, 3, -3*time.Second, false)}, false},
			},
			[]string{EventReasonNonZeroExit}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The table's exits are dated when it was built; move them to now,
			// so a subtest's result does not depend on when it runs.
			shift := time.Since(tableBuilt)
			for i := range tc.steps {
				exits := make([]appv1alpha1.InstanceExit, len(tc.steps[i].exits))
				for j, e := range tc.steps[i].exits {
					e.FinishedAt = metav1.NewTime(e.FinishedAt.Add(shift))
					exits[j] = e
				}
				tc.steps[i].exits = exits
			}
			stamp := fmt.Sprintf("%d", time.Now().UnixNano())
			tenant, err := st.CreateWorkspace(ctx, "exit-"+stamp, PlanHobby, "exit-owner-"+stamp)
			if err != nil {
				t.Fatalf("create workspace: %v", err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
			app, err := st.CreateApp(ctx, App{
				TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami",
				Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
			})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			observe := func(cr *appv1alpha1.App, ticks int) {
				t.Helper()
				for range ticks {
					// The reconciler's order: the exits first, then the sampled state.
					if err := st.InsertServiceEventFacts(ctx, instanceExitFacts(app.ID, cr)); err != nil {
						t.Fatalf("record exits: %v", err)
					}
					if _, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, false)); err != nil {
						t.Fatalf("record observed state: %v", err)
					}
				}
			}
			observe(healthy, 3)
			for _, s := range tc.steps {
				cr := healthy.DeepCopy()
				if s.down != up {
					cr = appCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, s.down)
				}
				if s.transition {
					cr.Status.Conditions[0].LastTransitionTime = metav1.NewTime(time.Now())
				}
				cr.Status.InstanceExits = s.exits
				observe(cr, 3)
			}

			rows, err := pool.Query(ctx,
				`SELECT fact_type, reason_code FROM service_event_facts WHERE app_id = $1 AND fact_type IN ('server_failed', 'server_available') ORDER BY at, source_key`, app.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var failed []string
			available := 0
			for rows.Next() {
				var typ, reason string
				if err := rows.Scan(&typ, &reason); err != nil {
					t.Fatal(err)
				}
				if typ == string(EventFactServerFailed) {
					failed = append(failed, reason)
				} else {
					available++
				}
			}
			if !slices.Equal(failed, tc.wantFailed) {
				t.Errorf("server_failed reasons = %q, want %q", failed, tc.wantFailed)
			}
			want := max(tc.wantAvailable, 1)
			if available != want {
				t.Errorf("server_available facts = %d, want %d (one per recovery)", available, want)
			}
		})
	}
}

// w4/608: a new service crashing in its first pass interval, before the
// sampler ever saw it healthy (availability "", or no checkpoint row yet), still
// gets one server_available for its exit's server_failed on the first healthy
// pass. A sleeping service's checkpoint keeps pairing through its wake.
func TestPGAnExitBeforeTheFirstHealthySightingIsPaired(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)

	healthy := &appv1alpha1.App{}
	healthy.Status.Phase = appv1alpha1.PhaseRunning
	healthy.Status.ActiveRevision = "rev-1"
	healthy.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Deployed"}}

	for _, tc := range []struct {
		name string
		seed func(appID string) error // the checkpoint before the exit
	}{
		{"no checkpoint row yet", func(string) error { return nil }},
		{"a checkpoint not yet seen healthy", func(appID string) error {
			_, err := pool.Exec(ctx,
				`INSERT INTO service_event_checkpoints (app_id, service_phase, availability, suspended, updated_at)
				 VALUES ($1, 'Deploying', '', false, now() - interval '1 minute')`, appID)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stamp := fmt.Sprintf("%d", time.Now().UnixNano())
			tenant, err := st.CreateWorkspace(ctx, "first-exit-"+stamp, PlanHobby, "first-exit-owner-"+stamp)
			if err != nil {
				t.Fatalf("create workspace: %v", err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
			app, err := st.CreateApp(ctx, App{
				TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami",
				Branch: "main", Port: 80, Replicas: 1, Tier: "free",
			})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			if err := tc.seed(app.ID); err != nil {
				t.Fatal(err)
			}
			cr := healthy.DeepCopy()
			cr.Status.InstanceExits = []appv1alpha1.InstanceExit{{
				Instance: "web-a", RestartCount: 1, ExitCode: 3, FinishedAt: metav1.NewTime(time.Now().Add(-5 * time.Second)),
			}}
			for range 3 {
				if err := st.InsertServiceEventFacts(ctx, instanceExitFacts(app.ID, cr)); err != nil {
					t.Fatalf("record exits: %v", err)
				}
				if _, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, false)); err != nil {
					t.Fatalf("record observed state: %v", err)
				}
			}
			var failed, available int
			if err := pool.QueryRow(ctx,
				`SELECT count(*) FILTER (WHERE fact_type = 'server_failed'), count(*) FILTER (WHERE fact_type = 'server_available')
				   FROM service_event_facts WHERE app_id = $1`, app.ID).Scan(&failed, &available); err != nil {
				t.Fatal(err)
			}
			if failed != 1 || available != 1 {
				t.Errorf("server_failed = %d, server_available = %d; want one of each", failed, available)
			}
		})
	}
}

// TestEvictionReasonIsRendersWords is w10/m780: Render words an instance that
// outgrew its temporary storage "Size of temporary storage volume /tmp
// exceeded the limit of 2GB."; bex's limit is the whole ephemeral filesystem.
// Node pressure names the resource without the machine's figures.
func TestEvictionReasonIsRendersWords(t *testing.T) {
	for msg, want := range map[string]string{
		"Pod ephemeral local storage usage exceeds the total limit of containers 1Gi. ":                                                                                         "Size of ephemeral filesystem exceeded the limit of 1GB.",
		"Pod ephemeral local storage usage exceeds the total limit of containers 512Mi.":                                                                                        "Size of ephemeral filesystem exceeded the limit of 512MB.",
		`Container app exceeded its local ephemeral storage limit "16Gi". `:                                                                                                     "Size of ephemeral filesystem exceeded the limit of 16GB.",
		"Pod ephemeral local storage usage exceeds the total limit of containers 2G.":                                                                                           "Size of ephemeral filesystem exceeded the limit of 2G.",
		"The node was low on resource: memory. Threshold quantity: 100Mi, available: 80Mi. Container app was using 300Mi, request is 256Mi, has larger consumption of memory. ": "The machine running the instance ran low on memory.",
		"The node was low on resource: ephemeral-storage. Threshold quantity: 10Gi, available: 9Gi. ":                                                                           "The machine running the instance ran low on disk space.",
		"The node was low on resource: pids. ":                                                                                                                                  "The machine running the instance ran low on process IDs.",
		`Usage of EmptyDir volume "x" exceeds the limit "1Gi". `:                                                                                                                "The instance was evicted from the machine it ran on.",
		"": "The instance was evicted from the machine it ran on.",
	} {
		if got := EvictionReason(msg); got != want {
			t.Errorf("EvictionReason(%q) = %q, want %q", msg, got, want)
		}
	}
}

// TestPGAnEvictionKeepsItsReason is w10/m780 t002: an eviction's reason is
// stored with its server_failed fact and read back on the feed, by id and
// for the alert email and the push.
func TestPGAnEvictionKeepsItsReason(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, err := st.CreateWorkspace(ctx, "evict-"+stamp, PlanHobby, "evict-owner-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	evictedAt := time.Now().Truncate(time.Second)
	cr := &appv1alpha1.App{}
	cr.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 1, Evicted: true,
		EvictionMessage: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.", FinishedAt: metav1.NewTime(evictedAt)}}
	for range 2 {
		if err := st.InsertServiceEventFacts(ctx, instanceExitFacts(app.ID, cr)); err != nil {
			t.Fatalf("record the eviction: %v", err)
		}
	}
	// An outage sampled after the eviction is that eviction's: it adds no
	// readiness_failed of its own.
	outage := evictedAt.Add(2 * time.Second)
	var explained bool
	if err := pool.QueryRow(ctx, instanceExitExplainsOutageSQL, app.ID, outage.Add(-instanceExitOutageLead), outage.Add(instanceExitOutageLag), outage).Scan(&explained); err != nil || !explained {
		t.Fatalf("the eviction explains the outage after it = %v (%v), want true", explained, err)
	}
	const reason = "Size of ephemeral filesystem exceeded the limit of 1GB."
	rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{FactTypes: []string{string(EventFactServerFailed)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ReasonCode != EventReasonEvicted || rows[0].ServerFailedMessage != reason || !IsEvictionFact(rows[0].Key) {
		t.Fatalf("server_failed rows = %+v, want one eviction with %q", rows, reason)
	}
	byID, err := st.GetServiceEvent(ctx, tenant.ID, id.Derive(id.Event, rows[0].Key))
	if err != nil || byID.Event.ServerFailedMessage != reason {
		t.Fatalf("by id = %+v (%v), want %q", byID.Event, err, reason)
	}
	messages, err := st.AlertFactMessages(ctx, []WebhookEventRow{{Key: rows[0].Key, Source: EventSourceFact, FactType: string(EventFactServerFailed)}})
	if err != nil || messages[rows[0].Key] != reason {
		t.Fatalf("alert messages = %v (%v), want %q", messages, err, reason)
	}
}

// w5/m816: the only instance failed its health check, so the service was down
// from its Ready transition on, and that outage is the one event. The kubelet
// restarts the instance about two minutes later (45 s of failed checks, then
// the drain), and the replacement is ready a few seconds after that. The
// restart adds no second server_failed, then or on any later replay.
func TestPGAHealthCheckRestartDuringItsOutageAddsNothing(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)

	appCR := func(ready metav1.ConditionStatus, since time.Time, exits ...appv1alpha1.InstanceExit) *appv1alpha1.App {
		cr := &appv1alpha1.App{}
		cr.Status.Phase, cr.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-1"
		reason := "Deployed"
		if ready != metav1.ConditionTrue {
			cr.Status.Phase, reason = appv1alpha1.PhaseDeploying, "HealthCheckFailing"
		}
		cr.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: ready, Reason: reason, LastTransitionTime: metav1.NewTime(since)}}
		cr.Status.InstanceExits = exits
		return cr
	}
	for _, tc := range []struct {
		name string
		// the outage's start and the restart, before now; the recovery is now.
		outage, restart time.Duration
		code            int32
		want            []string
	}{
		{"the restart two minutes into the outage", -150 * time.Second, -15 * time.Second, 143, []string{EventReasonReadinessFailed}},
		{"the restart after the longest drain and shutdown delay", -8 * time.Minute, -10 * time.Second, 137, []string{EventReasonReadinessFailed}},
		// An outage that began long before is not this restart's: the
		// instance served in between, and the sampler missed it.
		{"an outage older than any restart's", -20 * time.Minute, -10 * time.Second, 137, []string{EventReasonReadinessFailed, EventReasonHealthCheckRestart}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stamp := fmt.Sprintf("%d", time.Now().UnixNano())
			tenant, err := st.CreateWorkspace(ctx, "hc-"+stamp, PlanHobby, "hc-owner-"+stamp)
			if err != nil {
				t.Fatalf("create workspace: %v", err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
			app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			// observe is three passes made at at, the reconciler's order: the
			// exits first, then the sampled state.
			observe := func(cr *appv1alpha1.App, at time.Time) {
				t.Helper()
				for range 3 {
					if err := st.InsertServiceEventFacts(ctx, instanceExitFacts(app.ID, cr)); err != nil {
						t.Fatalf("record exits: %v", err)
					}
					obs := observedServiceStateFor(app.ID, cr, false)
					obs.At = at
					if _, err := st.RecordObservedServiceState(ctx, obs); err != nil {
						t.Fatalf("record observed state: %v", err)
					}
				}
			}
			now := time.Now().Truncate(time.Second)
			restart := appv1alpha1.InstanceExit{Instance: "web-a", RestartCount: 1, ExitCode: tc.code, Unhealthy: true, AfterUnready: true,
				FinishedAt: metav1.NewTime(now.Add(tc.restart))}
			observe(appCR(metav1.ConditionTrue, now.Add(tc.outage-time.Hour)), now.Add(tc.outage-time.Hour))
			observe(appCR(metav1.ConditionFalse, now.Add(tc.outage)), now.Add(tc.outage+10*time.Second))
			observe(appCR(metav1.ConditionFalse, now.Add(tc.outage), restart), now.Add(tc.restart+2*time.Second))
			observe(appCR(metav1.ConditionTrue, now.Add(-5*time.Second), restart), now)
			observe(appCR(metav1.ConditionTrue, now.Add(-5*time.Second), restart), now.Add(30*time.Second))

			rows, err := pool.Query(ctx, `SELECT reason_code FROM service_event_facts WHERE app_id = $1 AND fact_type = 'server_failed' ORDER BY at`, app.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var failed []string
			for rows.Next() {
				var reason string
				if err := rows.Scan(&reason); err != nil {
					t.Fatal(err)
				}
				failed = append(failed, reason)
			}
			if fmt.Sprint(failed) != fmt.Sprint(tc.want) {
				t.Errorf("server_failed reasons = %v, want %v", failed, tc.want)
			}
		})
	}
}
