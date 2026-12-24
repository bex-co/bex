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
	"fmt"
	"sort"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// A cron job's run lines (w6/m1166). Render's cron job log opens each run
// with `==> Cron job run started` and closes a successful one with `==> Cron
// job run finished successfully`, each labeled `resource` and `type: app`
// alone, so an empty `instance=` reads them and a run's instance does not
// (read live and read-only on the reference account's cron jobs,
// 2026-12-24). Render's log API returns the started line in its blue step
// form and the finished line in green. No run on the reference account failed
// or was canceled in its log window, and no quoted Render log shows either
// ending, so those two lines are bex's own, plain (renderlog.Plain).
const (
	cronRunStartedLine   = "==> Cron job run started"
	cronRunSucceededLine = "==> Cron job run finished successfully"
	// bex's own lines, until a Render log shows its endings.
	cronRunFailedLine   = "==> Cron job run failed"
	cronRunCanceledLine = "==> Cron job run canceled"
)

// cronRunLines are the lines the cron job's run history has earned: each
// run's started line at its Job's start and its ending at its finish, app
// lines named by the run's public crr- id, with no instance. A run
// that never started writes none. The operator keeps the newest runs alone
// (status.runs), so a run it has let go of reads no line. A finish recorded in
// whole seconds is held at the close of its second, so the run's own output,
// which the kubelet stamps in nanoseconds, reads before it (as hookMoments
// holds a hook's end).
func cronRunLines(runs []appv1alpha1.CronRun) []LogEntry {
	var out []LogEntry
	for _, run := range runs {
		started, err := time.Parse(time.RFC3339Nano, run.StartedAt)
		if err != nil || run.Name == "" {
			continue
		}
		id := ids.Derive(ids.CronRun, run.Name)
		out = append(out, rolloutEntry(id, started, styled(renderlog.PlatformStep, cronRunStartedLine)))
		finished, err := time.Parse(time.RFC3339Nano, run.FinishedAt)
		line := cronRunEnding(run)
		if err != nil || line == "" {
			continue
		}
		if finished.Nanosecond() == 0 {
			finished = finished.Add(time.Second - time.Nanosecond)
		}
		if !finished.After(started) {
			finished = started.Add(rolloutLineStep)
		}
		out = append(out, rolloutEntry(id, finished, line))
	}
	return out
}

// cronRunEnding is the line a finished run closes with; "" while it runs. A
// run that exited names its status, as the run's record does.
func cronRunEnding(run appv1alpha1.CronRun) string {
	switch run.Status {
	case appv1alpha1.CronRunSucceeded:
		return styled(renderlog.PlatformSuccess, cronRunSucceededLine)
	case appv1alpha1.CronRunFailed:
		if run.FailureReason == appv1alpha1.CronRunReasonNonZeroExit && run.ExitCode != nil {
			return fmt.Sprintf("%s: exited with status %d", cronRunFailedLine, *run.ExitCode)
		}
		return cronRunFailedLine
	case appv1alpha1.CronRunCanceled:
		return cronRunCanceledLine
	}
	return ""
}

// appCronRuns is a cron job's run history, nil for every other App.
func appCronRuns(app *appv1alpha1.App) []appv1alpha1.CronRun {
	if app == nil || app.Spec.Type != appv1alpha1.TypeCronJob {
		return nil
	}
	return app.Status.Runs
}

// rolloutFollower narrates onto an app tail the platform's app lines as their
// records earn them (w6/m1166): each deploy's rollout lines and a cron job's
// run lines, which no pod writes. Each line is sent once, judged by the
// tail's filters and window, the rows read on the tail's own cadence. Source
// errors are swallowed: narration never tears down a tail.
type rolloutFollower struct {
	s        *Service
	q        LogQuery
	resource string
	pc       progressContext
	emitted  map[string]bool
	// floored is set once the tail has a lower bound: its own, or for a tail
	// with none, the newest deploy's creation when it opened, so a tail that
	// asks for no history replays only the deploy under way, as a build tail
	// does.
	floored bool
}

// newRolloutFollower is the follower of an app tail q that reads rollout
// lines (readsRollout), nil for any other (every method is nil-safe). A
// static site's and a Build Source's lines are all build lines.
func (s *Service) newRolloutFollower(q LogQuery, resource string, pc progressContext) *rolloutFollower {
	q, narrates := q.narrating()
	if !narrates || !q.readsRollout() || pc.isBuildSource() || pc.serviceType == appv1alpha1.TypeStaticSite {
		return nil
	}
	if s.DeployProgress == nil && pc.serviceType != appv1alpha1.TypeCronJob {
		return nil
	}
	return &rolloutFollower{s: s, q: q, resource: resource, pc: pc, emitted: map[string]bool{}, floored: !q.readFrom().IsZero()}
}

// defaultRolloutPollInterval is how often an app tail reads the records its
// platform lines come from; TailRelistInterval overrides it, as tests do.
const defaultRolloutPollInterval = 5 * time.Second

func (s *Service) rolloutPollInterval() time.Duration {
	if s.TailRelistInterval > 0 {
		return s.TailRelistInterval
	}
	return defaultRolloutPollInterval
}

// emitReached sends every line the records have earned that the tail has not
// sent, oldest first. Emit errors propagate (the client is gone).
func (f *rolloutFollower) emitReached(ctx context.Context, emit func(LogEntry) error) error {
	if f == nil {
		return nil
	}
	var rows []DeployProgress
	if f.s.DeployProgress != nil {
		rows, _ = f.s.DeployProgress(ctx, f.resource, time.Time{})
	}
	f.refresh(ctx, rows)
	if !f.floored {
		f.floored = true
		f.q.Since = time.Now()
		if len(rows) > 0 && !rows[0].CreatedAt.IsZero() {
			f.q.Since = rows[0].CreatedAt
		}
	}
	var due []LogEntry
	take := func(e LogEntry, d DeployProgress, closingEarned bool) {
		key := logID(e)
		if f.emitted[key] || isBuildLine(e) || !f.q.keepProgressLine(d, e, closingEarned) {
			return
		}
		f.emitted[key] = true
		due = append(due, e)
	}
	for i, d := range rows {
		if ended := rowEnd(d, f.pc); !ended.IsZero() && ended.Before(f.q.Since) {
			continue
		}
		lines, earned := rowProgress(d, f.pc, i == 0)
		for _, e := range lines {
			take(e, d, earned[logID(e)])
		}
	}
	for _, e := range cronRunLines(f.pc.runs) {
		take(e, DeployProgress{}, false)
	}
	sort.SliceStable(due, func(i, j int) bool { return core.TimestampLess(due[i].Timestamp, due[j].Timestamp) })
	for _, e := range due {
		setLogEntryResource(&e, f.resource)
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

// refresh re-reads what the App says now: a cron job's run history, and the
// current wait of a newest deploy still queued, as a build tail's refreshWait
// does. Other tails cost no read. A failed read keeps what it had.
func (f *rolloutFollower) refresh(ctx context.Context, rows []DeployProgress) {
	queued := len(rows) > 0 && rows[0].Status == deployStatusQueued
	if (f.pc.serviceType != appv1alpha1.TypeCronJob && !queued) || f.pc.name == "" || f.s.Client == nil {
		return
	}
	var fresh appv1alpha1.App
	if err := f.s.Client.Get(ctx, client.ObjectKey{Namespace: f.pc.namespace, Name: f.pc.name}, &fresh); err != nil {
		return
	}
	f.pc.runs, f.pc.wait = appCronRuns(&fresh), appBuildWait(&fresh)
}
