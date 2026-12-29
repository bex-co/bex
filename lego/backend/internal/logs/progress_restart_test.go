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

package logs

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// restartedLine is Render's line at a restart of instance (w6/m772, w6/228),
// copied byte for byte from MichaelAbateTSU/TradeAgent's Render log API
// captures (render-incident-20260908-r5-recorder-startup-logs.json at
// 39b0a0d25d, paper-sep11-event-startup-logs.json at b0c1f16ec8).
func restartedLine(instance string) string {
	return "\x1b[0;33m\x1b[1m==> \x1b[0m\x1b[1mInstance " + instance + " restarted\x1b[0m"
}

const restartInstance = "srv-d4restart0000000000-mk74w"

// w6/m772: each restart of an instance during the deploy writes Render's
// `==> Instance <id> restarted` at that start, after the first exit's verdict
// and before the restarted run's `==> Running` (BirkeHealth/moc#15), with the
// id the row recorded. Three starts with two restarts read two lines, each in
// its place, and a start command that exited 0 reads `Application exited
// early` there instead of `Exited with status 0`. A row with no restart
// recorded (one an older control plane stamped) reads as before.
func TestRestartLinesNameTheInstanceAtEachRestart(t *testing.T) {
	web := progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}
	built := []string{"==> Build queued", rolloutBuilding}
	run1Exit := firstAppStart.Add(4 * time.Second)
	run2, run3 := firstAppStart.Add(8*time.Second), firstAppStart.Add(22*time.Second)
	closedAt := firstAppStart.Add(35 * time.Second)
	code0, code1 := int32(0), int32(1)
	crashLoop := func(code *int32, restarts ...InstanceRestart) DeployProgress {
		d := nativeRollout("update_failed")
		d.FinishedAt = closedAt
		d.AppStartedAt = []time.Time{firstAppStart, run2, run3}
		d.AppRestarts = restarts
		d.FirstExitAt, d.FirstExitCode, d.ExitCode = run1Exit, code, code
		return d
	}
	restarts := []InstanceRestart{{At: run2, Instance: restartInstance}, {At: run3, Instance: restartInstance}}
	for _, c := range []struct {
		name string
		row  DeployProgress
		want []string
	}{
		{"a start command that exited 1", crashLoop(&code1, restarts...), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, rendersExited1, rendersTroubleshoot,
			restartedLine(restartInstance), rendersRunning, restartedLine(restartInstance), rendersRunning,
		})},
		{"a start command that exited 0", crashLoop(&code0, restarts...), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, rendersExitedEarly, rendersTroubleshoot,
			restartedLine(restartInstance), rendersRunning, restartedLine(restartInstance), rendersRunning,
		})},
		{"a row with no restart recorded", crashLoop(&code1), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, rendersExited1, rendersTroubleshoot, rendersRunning, rendersRunning,
		})},
		{"a restart recorded with no instance", crashLoop(&code1, InstanceRestart{At: run2}), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, rendersExited1, rendersTroubleshoot, rendersRunning, rendersRunning,
		})},
		{"a restart after the deploy closed is not the deploy's", func() DeployProgress {
			d := crashLoop(&code1, InstanceRestart{At: run2, Instance: restartInstance}, InstanceRestart{At: closedAt.Add(time.Minute), Instance: restartInstance})
			d.AppStartedAt = append(d.AppStartedAt, closedAt.Add(time.Minute))
			return d
		}(), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, rendersExited1, rendersTroubleshoot,
			restartedLine(restartInstance), rendersRunning, rendersRunning,
		})},
		{"a deploy that went live after a restart", func() DeployProgress {
			d := nativeRollout("live")
			d.AppStartedAt = []time.Time{firstAppStart, firstAppStart.Add(2 * time.Second)}
			d.AppRestarts = []InstanceRestart{{At: firstAppStart.Add(2 * time.Second), Instance: restartInstance}}
			return d
		}(), slices.Concat(built, []string{
			rendersDeploying, rendersWebConc1, rendersRunning, restartedLine(restartInstance), rendersRunning, rendersLive,
		})},
	} {
		t.Run(c.name, func(t *testing.T) {
			entries := progressLines(c.row, web)
			var got []string
			var prev time.Time
			for _, e := range entries {
				got = append(got, e.Message)
				at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
				if err != nil {
					t.Fatal(err)
				}
				if at.Before(prev) {
					t.Fatalf("%q at %s reads before the line ahead of it at %s", e.Message, at, prev)
				}
				prev = at
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("story:\n got %q\nwant %q", got, c.want)
			}
		})
	}

	// Each restart line sits at its restart's start, and never at or after
	// the close.
	for _, e := range progressLines(crashLoop(&code1, restarts...), web) {
		if e.Message != restartedLine(restartInstance) {
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
		if !at.Equal(run2) && !at.Equal(run3) {
			t.Fatalf("restart line at %s, want at a restart's start (%s or %s)", at, run2, run3)
		}
	}
}

// w6/m772: an instance that writes its own `==> Running` (w32/m575) and a
// Dockerfile service, which writes none (aulak11238-eng/meovv#1), still get
// the restart line from the narration, in the read that interleaves the app's
// output: after run 1's output and the verdict, before run 2's output.
func TestRestartLinesInterleaveWithTheInstancesOwnOutput(t *testing.T) {
	run1Exit := firstAppStart.Add(4 * time.Second)
	run2 := run1Exit.Add(time.Second)
	closedAt := run1Exit.Add(30 * time.Second)
	code := int32(1)
	for _, c := range []struct {
		name      string
		announces bool
		command   string
		app       []LogEntry
		want      []string
	}{
		{"an announcing native image", true, "npm start", []LogEntry{
			typedLine(firstAppStart.Add(120*time.Millisecond), LogTypeApp, rendersRunning),
			typedLine(run1Exit.Add(350*time.Millisecond), LogTypeApp, "Error: boom on run 1"),
			typedLine(run2.Add(100*time.Millisecond), LogTypeApp, rendersRunning),
			typedLine(run2.Add(400*time.Millisecond), LogTypeApp, "Error: boom on run 2"),
		}, []string{
			"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1,
			rendersRunning, "Error: boom on run 1", rendersExited1, rendersTroubleshoot,
			restartedLine(restartInstance), rendersRunning, "Error: boom on run 2",
		}},
		{"a Dockerfile service", false, "", []LogEntry{
			typedLine(run1Exit.Add(450*time.Millisecond), LogTypeApp, "Error: unable to open database file"),
			typedLine(run2.Add(150*time.Millisecond), LogTypeApp, "Error: unable to open database file"),
		}, []string{
			"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1,
			"Error: unable to open database file", rendersExited1, rendersTroubleshoot,
			restartedLine(restartInstance), "Error: unable to open database file",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := nativeRollout("update_failed")
			d.FinishedAt = closedAt
			d.StartCommand, d.InstanceAnnounces = c.command, c.announces
			d.AppStartedAt = []time.Time{firstAppStart, run2}
			d.AppRestarts = []InstanceRestart{{At: run2, Instance: restartInstance}}
			d.FirstExitAt, d.FirstExitCode, d.ExitCode = run1Exit, &code, &code

			app := sampleApp("web")
			app.Spec.Repo = rolloutRepo
			svc := newService(nil, app, podFor("web", "web-1"))
			svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
				var in []LogEntry
				for _, e := range c.app {
					if q.keep(e) && (len(q.Types) == 0 || slices.Contains(q.Types, e.Labels[LabelType])) {
						in = append(in, e)
					}
				}
				return in, nil
			}
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{d}, nil }
			mixed, err := svc.QueryLogs(context.Background(), LogQuery{
				App: "web", Types: []string{LogTypeApp, LogTypeBuild}, Since: rolloutCreated, End: closedAt,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := inOrder(mixed); !slices.Equal(got, c.want) {
				t.Fatalf("interleaved:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// w6/m772: the kubelet restarts a crashed command at once, so the first
// restart usually starts in the first exit's own whole second. The live tail
// sends that restart's line while the deploy runs, and once the deploy
// settles failed the verdict pair is placed before it: the line keeps the id
// it was sent with, so the tail does not send it a second time, and a history
// read names it by the same id.
func TestTailSendsTheRestartLineOnceAcrossTheVerdict(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = rolloutRepo
	opened := time.Now()
	soon := func(d time.Duration) time.Time { return opened.Add(d).UTC() }
	svc := newService(map[string][]string{
		"bld-web-gen-4-a": {soon(time.Hour).Format(time.RFC3339Nano) + " ==> Build successful 🎉"},
	}, app)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	svc.TailRelistInterval = 10 * time.Millisecond
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	var mu sync.Mutex
	row := DeployProgress{
		ID: "dep-rs", Generation: 4, Status: deployStatusBuildInProgress, Built: true, Commit: "abc1234def5678",
		CreatedAt: soon(30 * time.Minute), StartedAt: soon(31 * time.Minute),
	}
	update := func(change func(*DeployProgress)) { mu.Lock(); change(&row); mu.Unlock() }
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		mu.Lock()
		defer mu.Unlock()
		return []DeployProgress{row}, nil
	}
	srv := revalidationTestServer(svc)
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	if err := svc.Client.Create(context.Background(), buildPodFor("web", "bld-web-gen-4-a", "builds", "buildkit", opened)); err != nil {
		t.Fatal(err)
	}
	ch := make(chan renderLog, 64)
	go func() {
		defer close(ch)
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var line renderLog
			if err := json.Unmarshal(payload, &line); err == nil {
				ch <- line
			}
		}
	}()
	var got []string
	ids := map[string]string{}
	take := func(line renderLog) {
		got = append(got, line.Message)
		ids[line.Message] = line.ID
	}
	readUntil := func(want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for !slices.Contains(got, want) {
			select {
			case line, ok := <-ch:
				if !ok {
					t.Fatalf("stream closed waiting for %q after %q", want, got)
				}
				take(line)
			case <-deadline:
				t.Fatalf("timed out waiting for %q after %q", want, got)
			}
		}
	}
	drain := func(d time.Duration) {
		timer := time.NewTimer(d)
		defer timer.Stop()
		for {
			select {
			case line, ok := <-ch:
				if !ok {
					return
				}
				take(line)
			case <-timer.C:
				return
			}
		}
	}
	readUntil("==> Build successful 🎉")

	code := int32(1)
	exit := soon(71 * time.Minute).Truncate(time.Second)
	update(func(d *DeployProgress) {
		d.Status = "update_in_progress"
		d.RolloutStartedAt = soon(70 * time.Minute)
		d.StartCommand, d.InstanceAnnounces = "npm start", true
		d.WebConcurrencyDefault = 1
		d.AppStartedAt = []time.Time{soon(70*time.Minute + 10*time.Second).Truncate(time.Second), exit}
		d.AppRestarts = []InstanceRestart{{At: exit, Instance: restartInstance}}
		d.FirstExitAt, d.FirstExitCode = exit, &code
	})
	readUntil(restartedLine(restartInstance))

	update(func(d *DeployProgress) {
		d.Status = "update_failed"
		d.ExitCode = &code
		d.FinishedAt = soon(72 * time.Minute)
	})
	readUntil(rendersTroubleshoot)
	drain(150 * time.Millisecond)

	want := []string{rendersDeploying, rendersWebConc1, restartedLine(restartInstance), rendersExited1, rendersTroubleshoot}
	var sent []string
	for _, m := range got {
		if slices.Contains(want, m) {
			sent = append(sent, m)
		}
	}
	if !slices.Equal(sent, want) {
		t.Fatalf("tail sent %q, want %q once each (all %q)", sent, want, got)
	}
	history, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeApp}, Since: opened, End: soon(2 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	read := map[string]string{}
	for _, e := range history {
		if slices.Contains(want, e.Message) {
			order = append(order, e.Message)
		}
		read[e.Message] = logID(e)
	}
	for _, m := range want {
		if read[m] == "" || read[m] != ids[m] {
			t.Errorf("%q: history id %q, tail id %q", m, read[m], ids[m])
		}
	}
	if wantOrder := []string{rendersDeploying, rendersWebConc1, rendersExited1, rendersTroubleshoot, restartedLine(restartInstance)}; !slices.Equal(order, wantOrder) {
		t.Errorf("history order %q, want %q: the verdict before the restart it led to", order, wantOrder)
	}
}

// w6/227: each restart line carries the sub-second moment the platform noticed
// the restart (ObservedAt), so it can land among the restarted run's first
// output as Render's does (aulak11238-eng/meovv#1), two restarts in the same
// whole second keep distinct timestamps, and a row an older control plane
// wrote (zero ObservedAt) keeps today's whole-second start stamp.
func TestRestartLinesUseObservedAtSubSecondAndInterleaveWithOutput(t *testing.T) {
	run1Exit := firstAppStart.Add(4 * time.Second)
	run2 := run1Exit.Add(time.Second)
	run2Observed := run2.Add(605123 * time.Microsecond)
	closedAt := run1Exit.Add(30 * time.Second)
	code := int32(1)

	for _, c := range []struct {
		name      string
		announces bool
		command   string
		app       []LogEntry
		want      []string
	}{
		{"a Dockerfile service with output before ObservedAt (meovv#1)", false, "", []LogEntry{
			typedLine(run1Exit.Add(82*time.Millisecond), LogTypeApp, "Error: boom on run 1"),
			typedLine(run2.Add(151*time.Millisecond), LogTypeApp, "Error: boom on run 2"),
		}, []string{
			"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1,
			"Error: boom on run 1", rendersExited1, rendersTroubleshoot,
			"Error: boom on run 2", restartedLine(restartInstance),
		}},
		{"an announcing native image with Running and output before ObservedAt", true, "npm start", []LogEntry{
			typedLine(firstAppStart.Add(120*time.Millisecond), LogTypeApp, rendersRunning),
			typedLine(run1Exit.Add(350*time.Millisecond), LogTypeApp, "Error: boom on run 1"),
			typedLine(run2.Add(100*time.Millisecond), LogTypeApp, rendersRunning),
			typedLine(run2.Add(250*time.Millisecond), LogTypeApp, "Error: boom on run 2"),
		}, []string{
			"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1,
			rendersRunning, "Error: boom on run 1", rendersExited1, rendersTroubleshoot,
			rendersRunning, "Error: boom on run 2", restartedLine(restartInstance),
		}},
		{"a pre-w32/m575 native image keeps Running at start and restart at ObservedAt", false, "npm start", []LogEntry{
			typedLine(run1Exit.Add(350*time.Millisecond), LogTypeApp, "Error: boom on run 1"),
			typedLine(run2.Add(250*time.Millisecond), LogTypeApp, "Error: boom on run 2"),
		}, []string{
			"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1,
			rendersRunning, "Error: boom on run 1", rendersExited1, rendersTroubleshoot,
			rendersRunning, "Error: boom on run 2", restartedLine(restartInstance),
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := nativeRollout("update_failed")
			d.FinishedAt = closedAt
			d.StartCommand, d.InstanceAnnounces = c.command, c.announces
			d.AppStartedAt = []time.Time{firstAppStart, run2}
			d.AppRestarts = []InstanceRestart{{At: run2, ObservedAt: run2Observed, Instance: restartInstance}}
			d.FirstExitAt, d.FirstExitCode, d.ExitCode = run1Exit, &code, &code

			app := sampleApp("web")
			app.Spec.Repo = rolloutRepo
			svc := newService(nil, app, podFor("web", "web-1"))
			svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
				var in []LogEntry
				for _, e := range c.app {
					if q.keep(e) && (len(q.Types) == 0 || slices.Contains(q.Types, e.Labels[LabelType])) {
						in = append(in, e)
					}
				}
				return in, nil
			}
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{d}, nil }
			mixed, err := svc.QueryLogs(context.Background(), LogQuery{
				App: "web", Types: []string{LogTypeApp, LogTypeBuild}, Since: rolloutCreated, End: closedAt,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := inOrder(mixed); !slices.Equal(got, c.want) {
				t.Fatalf("interleaved:\n got %q\nwant %q", got, c.want)
			}
			var foundTS string
			for _, e := range mixed {
				if e.Message == restartedLine(restartInstance) {
					foundTS = e.Timestamp
				}
			}
			if wantTS := run2Observed.UTC().Format(time.RFC3339Nano); foundTS != wantTS {
				t.Fatalf("restart timestamp = %q, want ObservedAt %q", foundTS, wantTS)
			}
		})
	}

	// Two restarts in the same whole second carry distinct ObservedAt instants
	// and sort by when each was noticed, not by instance id.
	t.Run("two restarts in the same second carry distinct ObservedAt timestamps", func(t *testing.T) {
		instA := "srv-d4restart0000000000-mk74w"
		instB := "srv-d4restart0000000000-7gvr2"
		obsA := run2.Add(180500 * time.Microsecond)
		obsB := run2.Add(620750 * time.Microsecond)
		d := nativeRollout("update_failed")
		d.FinishedAt = closedAt
		d.InstanceAnnounces = true
		d.AppStartedAt = []time.Time{firstAppStart, run2}
		// Storage order is instB ("-7gvr2") before instA ("-mk74w"), but instA
		// was observed first.
		d.AppRestarts = []InstanceRestart{
			{At: run2, ObservedAt: obsB, Instance: instB},
			{At: run2, ObservedAt: obsA, Instance: instA},
		}
		d.FirstExitAt, d.FirstExitCode, d.ExitCode = run1Exit, &code, &code

		var got []string
		for _, e := range progressLines(d, progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}) {
			if strings.Contains(e.Message, " restarted") {
				got = append(got, e.Message+" @ "+e.Timestamp)
			}
		}
		want := []string{
			restartedLine(instA) + " @ " + obsA.UTC().Format(time.RFC3339Nano),
			restartedLine(instB) + " @ " + obsB.UTC().Format(time.RFC3339Nano),
		}
		if !slices.Equal(got, want) {
			t.Fatalf("same-second restarts = %q, want %q", got, want)
		}
	})

	// Same-second crash+restart (run 0, FirstExitAt, and restart 1 all in the
	// same whole second), capped AppStartedAt, and multi-instance initial start
	// before FirstExitAt.
	t.Run("same-second crash places verdict before ObservedAt restart, capped AppStartedAt still emits restart, multi-instance start stays before verdict", func(t *testing.T) {
		web := progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}

		// Case 1: run 0, FirstExitAt, and restart 1 all share whole second T.
		obs := firstAppStart.Add(605 * time.Millisecond)
		for _, announces := range []bool{true, false} {
			d := nativeRollout("update_failed")
			d.FinishedAt = closedAt
			d.InstanceAnnounces = announces
			d.AppStartedAt = []time.Time{firstAppStart}
			d.AppRestarts = []InstanceRestart{{At: firstAppStart, ObservedAt: obs, Instance: restartInstance}}
			d.FirstExitAt, d.FirstExitCode, d.ExitCode = firstAppStart, &code, &code

			var msgs []string
			var verdictIdx, restartIdx = -1, -1
			for i, e := range progressLines(d, web) {
				msgs = append(msgs, e.Message)
				if e.Message == rendersTroubleshoot {
					verdictIdx = i
				}
				if e.Message == restartedLine(restartInstance) {
					restartIdx = i
				}
			}
			if verdictIdx < 0 || restartIdx < 0 || restartIdx <= verdictIdx {
				t.Fatalf("announces=%v: verdictIdx=%d restartIdx=%d in %q, want restart after verdict", announces, verdictIdx, restartIdx, msgs)
			}
		}

		// Case 2: AppStartedAt hit its 10-entry cap before restart #10.
		d := nativeRollout("update_failed")
		d.FinishedAt = firstAppStart.Add(2 * time.Minute)
		d.InstanceAnnounces = true
		for i := range appv1alpha1.MaxReleaseRolloutAppStarts {
			d.AppStartedAt = append(d.AppStartedAt, firstAppStart.Add(time.Duration(i)*time.Second))
		}
		extra := firstAppStart.Add(20 * time.Second)
		extraObs := extra.Add(340 * time.Millisecond)
		d.AppRestarts = []InstanceRestart{{At: extra, ObservedAt: extraObs, Instance: restartInstance}}
		d.FirstExitAt, d.FirstExitCode, d.ExitCode = firstAppStart.Add(15*time.Second), &code, &code
		var found string
		for _, e := range progressLines(d, web) {
			if e.Message == restartedLine(restartInstance) {
				found = e.Timestamp
			}
		}
		if want := extraObs.UTC().Format(time.RFC3339Nano); found != want {
			t.Fatalf("capped AppStartedAt restart timestamp = %q, want %q", found, want)
		}

		// Case 3: multi-instance initial start strictly before FirstExitAt.
		t1 := firstAppStart.Add(2 * time.Second)
		exit := firstAppStart.Add(5 * time.Second)
		t2 := firstAppStart.Add(6 * time.Second)
		t2Obs := t2.Add(420 * time.Millisecond)
		dm := nativeRollout("update_failed")
		dm.FinishedAt = closedAt
		dm.InstanceAnnounces = false
		dm.AppStartedAt = []time.Time{firstAppStart, t1, t2}
		dm.AppRestarts = []InstanceRestart{{At: t2, ObservedAt: t2Obs, Instance: restartInstance}}
		dm.FirstExitAt, dm.FirstExitCode, dm.ExitCode = exit, &code, &code
		var runningBeforeVerdict int
		for _, e := range progressLines(dm, web) {
			if e.Message == rendersExited1 {
				break
			}
			if e.Message == rendersRunning {
				runningBeforeVerdict++
			}
		}
		if runningBeforeVerdict != 2 {
			t.Fatalf("runningBeforeVerdict = %d, want 2 (both pods' initial starts precede FirstExitAt)", runningBeforeVerdict)
		}
	})
}

// w34-routine/490: on a native image that writes no `==> Running` itself, every
// restarted run reads its own narrated copy, also when the row's starts do not
// show it: a restart in the first start's whole second shares that start's
// record, two instances that restart in one second share one, and a restart
// past the tenth start has none. The first exit's verdict stays between the
// first run and the restart it led to, and each line keeps the id the live
// tail sent it with before the deploy settled.
func TestEveryRestartedRunNarratesItsRunningLine(t *testing.T) {
	web := progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}
	opening := []string{"==> Build queued", rolloutBuilding, rendersDeploying, rendersWebConc1}
	otherInstance := "srv-d4restart0000000000-7gvr2"
	code0, code1 := int32(0), int32(1)
	run2 := firstAppStart.Add(6 * time.Second)
	tenStarts := make([]time.Time, appv1alpha1.MaxReleaseRolloutAppStarts)
	for i := range tenStarts {
		tenStarts[i] = firstAppStart.Add(time.Duration(i) * time.Second)
	}
	pastTen := firstAppStart.Add(20 * time.Second)
	tenRunning := slices.Repeat([]string{rendersRunning}, len(tenStarts))
	for _, c := range []struct {
		name     string
		starts   []time.Time
		exit     time.Time
		code     *int32
		restarts []InstanceRestart
		want     []string
	}{
		{
			"a restart in the first start's second, exit 1", []time.Time{firstAppStart}, firstAppStart, &code1,
			[]InstanceRestart{{At: firstAppStart, Instance: restartInstance}},
			[]string{rendersRunning, rendersExited1, rendersTroubleshoot, restartedLine(restartInstance), rendersRunning},
		},
		{
			"a restart in the first start's second, exit 0", []time.Time{firstAppStart}, firstAppStart, &code0,
			[]InstanceRestart{{At: firstAppStart, Instance: restartInstance}},
			[]string{rendersRunning, rendersExitedEarly, rendersTroubleshoot, restartedLine(restartInstance), rendersRunning},
		},
		{
			"a restart in the first start's second, noticed later in it", []time.Time{firstAppStart}, firstAppStart, &code1,
			[]InstanceRestart{{At: firstAppStart, ObservedAt: firstAppStart.Add(605 * time.Millisecond), Instance: restartInstance}},
			[]string{rendersRunning, rendersExited1, rendersTroubleshoot, rendersRunning, restartedLine(restartInstance)},
		},
		{
			"two instances that restart in one second", []time.Time{firstAppStart, run2}, firstAppStart.Add(4 * time.Second), &code1,
			[]InstanceRestart{
				{At: run2, ObservedAt: run2.Add(180 * time.Millisecond), Instance: otherInstance},
				{At: run2, ObservedAt: run2.Add(420 * time.Millisecond), Instance: restartInstance},
			},
			[]string{
				rendersRunning, rendersExited1, rendersTroubleshoot, rendersRunning, rendersRunning,
				restartedLine(otherInstance), restartedLine(restartInstance),
			},
		},
		{
			"a restart past the tenth start", tenStarts, firstAppStart.Add(15 * time.Second), &code1,
			[]InstanceRestart{{At: pastTen, Instance: restartInstance}},
			slices.Concat(tenRunning, []string{rendersExited1, rendersTroubleshoot, restartedLine(restartInstance), rendersRunning}),
		},
		{
			"a restart past the tenth start, noticed after it", tenStarts, firstAppStart.Add(15 * time.Second), &code1,
			[]InstanceRestart{{At: pastTen, ObservedAt: pastTen.Add(340 * time.Millisecond), Instance: restartInstance}},
			slices.Concat(tenRunning, []string{rendersExited1, rendersTroubleshoot, rendersRunning, restartedLine(restartInstance)}),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			open := nativeRollout("update_in_progress")
			open.FinishedAt = time.Time{}
			open.AppStartedAt, open.AppRestarts = c.starts, c.restarts
			open.FirstExitAt, open.FirstExitCode = c.exit, c.code
			settled := open
			settled.Status, settled.FinishedAt, settled.ExitCode = "update_failed", firstAppStart.Add(35*time.Second), c.code

			if got, want := story(settled, web), slices.Concat(opening, c.want); !slices.Equal(got, want) {
				t.Errorf("story:\n got %q\nwant %q", got, want)
			}
			ids := map[string]bool{}
			for _, e := range progressLines(settled, web) {
				if ids[logID(e)] {
					t.Errorf("two lines share the id of %q at %s", e.Message, e.Timestamp)
				}
				ids[logID(e)] = true
			}
			for _, e := range progressLines(open, web) {
				if !ids[logID(e)] {
					t.Errorf("%q at %s changes its id once the deploy settles, so the tail sends it again", e.Message, e.Timestamp)
				}
			}
			settled.InstanceAnnounces = true
			if got := story(settled, web); slices.Contains(got, rendersRunning) {
				t.Errorf("an instance that writes its own Running line has it narrated too: %q", got)
			}
		})
	}
}

// w6/227: when a restart carries ObservedAt in the first exit's own second,
// the live tail emits it at ObservedAt before the deploy settles and does not
// duplicate it once settlement places the verdict pair ahead of it; history
// names it by the same id and places it after the verdict pair.
func TestTailSendsObservedRestartLineOnceAcrossTheVerdict(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = rolloutRepo
	opened := time.Now()
	soon := func(d time.Duration) time.Time { return opened.Add(d).UTC() }
	svc := newService(map[string][]string{
		"bld-web-gen-4-a": {soon(time.Hour).Format(time.RFC3339Nano) + " ==> Build successful 🎉"},
	}, app)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	svc.TailRelistInterval = 10 * time.Millisecond
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	var mu sync.Mutex
	row := DeployProgress{
		ID: "dep-rs-obs", Generation: 4, Status: deployStatusBuildInProgress, Built: true, Commit: "abc1234def5678",
		CreatedAt: soon(30 * time.Minute), StartedAt: soon(31 * time.Minute),
	}
	update := func(change func(*DeployProgress)) { mu.Lock(); change(&row); mu.Unlock() }
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		mu.Lock()
		defer mu.Unlock()
		return []DeployProgress{row}, nil
	}
	srv := revalidationTestServer(svc)
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	if err := svc.Client.Create(context.Background(), buildPodFor("web", "bld-web-gen-4-a", "builds", "buildkit", opened)); err != nil {
		t.Fatal(err)
	}
	ch := make(chan renderLog, 64)
	go func() {
		defer close(ch)
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var line renderLog
			if err := json.Unmarshal(payload, &line); err == nil {
				ch <- line
			}
		}
	}()
	var got []string
	ids := map[string]string{}
	stamps := map[string]string{}
	take := func(line renderLog) {
		got = append(got, line.Message)
		ids[line.Message] = line.ID
		stamps[line.Message] = line.Timestamp
	}
	readUntil := func(want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for !slices.Contains(got, want) {
			select {
			case line, ok := <-ch:
				if !ok {
					t.Fatalf("stream closed waiting for %q after %q", want, got)
				}
				take(line)
			case <-deadline:
				t.Fatalf("timed out waiting for %q after %q", want, got)
			}
		}
	}
	drain := func(d time.Duration) {
		timer := time.NewTimer(d)
		defer timer.Stop()
		for {
			select {
			case line, ok := <-ch:
				if !ok {
					return
				}
				take(line)
			case <-timer.C:
				return
			}
		}
	}
	readUntil("==> Build successful 🎉")

	code := int32(1)
	exit := soon(71 * time.Minute).Truncate(time.Second)
	observed := exit.Add(605123 * time.Microsecond)
	update(func(d *DeployProgress) {
		d.Status = "update_in_progress"
		d.RolloutStartedAt = soon(70 * time.Minute)
		d.StartCommand, d.InstanceAnnounces = "npm start", true
		d.WebConcurrencyDefault = 1
		d.AppStartedAt = []time.Time{exit}
		d.AppRestarts = []InstanceRestart{{At: exit, ObservedAt: observed, Instance: restartInstance}}
		d.FirstExitAt, d.FirstExitCode = exit, &code
	})
	readUntil(restartedLine(restartInstance))
	if wantTS := observed.UTC().Format(time.RFC3339Nano); stamps[restartedLine(restartInstance)] != wantTS {
		t.Fatalf("live tail restart timestamp = %q, want ObservedAt %q", stamps[restartedLine(restartInstance)], wantTS)
	}

	update(func(d *DeployProgress) {
		d.Status = "update_failed"
		d.ExitCode = &code
		d.FinishedAt = soon(72 * time.Minute)
	})
	readUntil(rendersTroubleshoot)
	drain(150 * time.Millisecond)

	want := []string{rendersDeploying, rendersWebConc1, restartedLine(restartInstance), rendersExited1, rendersTroubleshoot}
	var sent []string
	for _, m := range got {
		if slices.Contains(want, m) {
			sent = append(sent, m)
		}
	}
	if !slices.Equal(sent, want) {
		t.Fatalf("tail sent %q, want %q once each (all %q)", sent, want, got)
	}
	history, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeApp}, Since: opened, End: soon(2 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	read := map[string]string{}
	for _, e := range history {
		if slices.Contains(want, e.Message) {
			order = append(order, e.Message)
		}
		read[e.Message] = logID(e)
	}
	for _, m := range want {
		if read[m] == "" || read[m] != ids[m] {
			t.Errorf("%q: history id %q, tail id %q", m, read[m], ids[m])
		}
	}
	if wantOrder := []string{rendersDeploying, rendersWebConc1, rendersExited1, rendersTroubleshoot, restartedLine(restartInstance)}; !slices.Equal(order, wantOrder) {
		t.Errorf("history order %q, want %q: the verdict before the restart it led to", order, wantOrder)
	}
}

// w6/227: REST /v1/logs, GraphQL logs and MCP list_logs return the exact same
// sub-second ObservedAt timestamp, id and message bytes for each restart line,
// while a row written by an older control plane (zero ObservedAt) keeps its
// whole-second start timestamp on every surface.
func TestObservedRestartLineReadsTheSameOnRESTGraphQLAndMCP(t *testing.T) {
	run1Start := firstAppStart
	run1Exit := firstAppStart.Add(4 * time.Second)
	run2Start := run1Exit.Add(2 * time.Second)
	run2Observed := run2Start.Add(605123 * time.Microsecond)
	run3Start := run1Exit.Add(10 * time.Second)
	closedAt := run1Exit.Add(30 * time.Second)
	code1 := int32(1)
	legacyInst := "srv-d4restart0000000000-7gvr2"

	d := nativeRollout("update_failed")
	d.FinishedAt = closedAt
	d.InstanceAnnounces = true
	d.AppStartedAt = []time.Time{run1Start, run2Start, run3Start}
	d.AppRestarts = []InstanceRestart{
		{At: run2Start, ObservedAt: run2Observed, Instance: restartInstance},
		{At: run3Start, Instance: legacyInst},
	}
	d.FirstExitAt, d.FirstExitCode, d.ExitCode = run1Exit, &code1, &code1

	app := sampleApp("web")
	app.Spec.Repo = rolloutRepo
	svc := newService(nil, app, podFor("web", "web-1"))
	svc.PodLogs, svc.PodLogsFollow = nil, nil
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{d}, nil }
	start, end := rolloutCreated.Format(time.RFC3339), closedAt.Format(time.RFC3339)

	type row struct{ id, ts, msg string }
	extract := func(rows []row) []row {
		var out []row
		for _, r := range rows {
			if strings.Contains(r.msg, " restarted") || r.msg == rendersExited1 || r.msg == rendersTroubleshoot {
				out = append(out, r)
			}
		}
		return out
	}

	// REST (which also backs `bex logs`)
	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=app&startTime="+start+"&endTime="+end)
	var restEnv renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &restEnv); err != nil {
		t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
	}
	var restRows []row
	for _, l := range restEnv.Logs {
		restRows = append(restRows, row{l.ID, l.Timestamp, l.Message})
	}
	restGot := extract(restRows)
	wantObsTS := run2Observed.UTC().Format(time.RFC3339Nano)
	wantLegacyTS := run3Start.UTC().Format(time.RFC3339Nano)
	// Default direction is backward (newest first): legacy restart at [0],
	// ObservedAt restart at [1], verdict pair at [2] and [3].
	if len(restGot) != 4 ||
		restGot[0].msg != restartedLine(legacyInst) || restGot[0].ts != wantLegacyTS ||
		restGot[1].msg != restartedLine(restartInstance) || restGot[1].ts != wantObsTS ||
		restGot[2].msg != rendersTroubleshoot || restGot[3].msg != rendersExited1 {
		t.Fatalf("REST rows = %+v, want newest-first legacy (%s), observed (%s), verdict pair", restGot, wantLegacyTS, wantObsTS)
	}

	// GraphQL (which backs the dashboard)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"web", type:"app", startTime:"`+start+`", endTime:"`+end+`") { logs { id timestamp message } } }`)
	var gqlRows []row
	for _, item := range data["logs"].(map[string]any)["logs"].([]any) {
		m := item.(map[string]any)
		gqlRows = append(gqlRows, row{m["id"].(string), m["timestamp"].(string), m["message"].(string)})
	}
	if gqlGot := extract(gqlRows); !slices.Equal(gqlGot, restGot) {
		t.Fatalf("GraphQL rows %+v != REST %+v", gqlGot, restGot)
	}

	// MCP
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"web"}, "type": []string{LogTypeApp}, "startTime": start, "endTime": end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("list_logs: %v %+v", err, res)
	}
	var mcpEnv renderLogList
	rendertest.DecodeMCPText(t, res, &mcpEnv)
	var mcpRows []row
	for _, l := range mcpEnv.Logs {
		mcpRows = append(mcpRows, row{l.ID, l.Timestamp, l.Message})
	}
	if mcpGot := extract(mcpRows); !slices.Equal(mcpGot, restGot) {
		t.Fatalf("MCP rows %+v != REST %+v", mcpGot, restGot)
	}
}
