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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// restartedLine is Render's line at a restart of instance (w6/m772), plain
// until a capture of Render's log API shows its codes (w32/085).
func restartedLine(instance string) string {
	return "==> Instance " + instance + " restarted"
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
			rendersDeploying, rendersWebConc1, rendersRunning, exitedEarly, rendersTroubleshoot,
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
// restart usually starts in the first exit's own whole second. The live build
// tail sends that restart's line while the deploy runs, and once the deploy
// settles failed the verdict pair is placed before it: the line keeps the id
// it was sent with, so the tail does not send it a second time, and a history
// read names it by the same id.
func TestBuildTailSendsTheRestartLineOnceAcrossTheVerdict(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = rolloutRepo
	opened := time.Now()
	soon := func(d time.Duration) time.Time { return opened.Add(d).UTC() }
	svc := newService(map[string][]string{
		"bld-web-gen-4-a": {soon(time.Hour).Format(time.RFC3339Nano) + " ==> Build successful 🎉"},
	}, app)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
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
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&type=build", nil)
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
	history, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}, Since: opened, End: soon(2 * time.Hour)})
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
