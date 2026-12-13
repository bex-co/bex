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
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/types/k8sname"
)

// CronJobName is the scheduled CronJob backing a cron App (w7/m154). The App
// name itself while it fits the API server's 52-character CronJob limit — so
// every existing schedule keeps its identity — and a stable bounded fit beyond
// it. Every operator path that creates, reads or patches the CronJob uses this.
func CronJobName(appName string) string {
	return k8sname.FitCronJob(appName)
}

// ManualCronRunJobName is the deterministic Kubernetes Job name for a manual
// cron run. It lives in the leaf contract module because both sides of the App
// CR boundary need the same identity: the backend returns the run id before the
// operator has materialized the Job, and the operator must later create exactly
// that Job. The public crr- id remains a backend concern derived from this name.
//
// It is the CronJob's own name plus one segment, `-r<8 hex>` (at most 62
// characters, so never hashed), so a manual run's pods are named like a
// scheduled run's (`<cronjob>-<minute>`): one segment after the CronJob name,
// then the generated suffix, or the single segment the 63-character cut leaves.
// The metrics and usage pod selector matches both (egressquery.PodNameRegex,
// w4/m322). The former `<app>-run-<8 hex>` added two segments, and no run it
// created was charted or metered.
func ManualCronRunJobName(appName, runAt string) string {
	sum := sha256.Sum256([]byte(runAt))
	return fmt.Sprintf("%s-r%x", CronJobName(appName), sum[:4])
}

// LegacyManualCronRunJobName is ManualCronRunJobName before w4/m322. An
// operator that meets a Job of this name for the current runAt (created by
// the previous release while a deploy rolled) adopts it instead of starting
// the run a second time.
func LegacyManualCronRunJobName(appName, runAt string) string {
	sum := sha256.Sum256([]byte(runAt))
	return k8sname.Fit(fmt.Sprintf("%s-run-%x", appName, sum[:4]))
}

// NewestSuccessfulRunAt is the newer of a recorded last success and any
// Succeeded run in runs: the operator folds it into status.lastSuccessfulRunAt
// so the last success outlives the ten-run history, and bex-api applies it to
// read an operator from before that field (w3/m366). An unparseable time is
// never kept and never wins.
func NewestSuccessfulRunAt(recorded string, runs []CronRun) string {
	out := ""
	best, err := time.Parse(time.RFC3339Nano, recorded)
	if err == nil {
		out = recorded
	}
	for _, run := range runs {
		if run.Status != CronRunSucceeded {
			continue
		}
		if at, perr := time.Parse(time.RFC3339Nano, run.FinishedAt); perr == nil && (out == "" || at.After(best)) {
			best, out = at, run.FinishedAt
		}
	}
	return out
}

// MaxCronRunCancellations bounds AppSpec.CancelRuns so rapid trigger/cancel
// bursts stay small in etcd while preserving pending cancellations (w22/m847).
const MaxCronRunCancellations = 16

// CronRunStatusTerminal reports whether status is a terminal CronRun outcome.
func CronRunStatusTerminal(status string) bool {
	switch status {
	case CronRunSucceeded, CronRunFailed, CronRunCanceled:
		return true
	default:
		return false
	}
}

// TracksContainerStart reports whether r's empty ContainerStartedAt is an
// authoritative observation that the app container has not started (or never
// started), rather than a historical entry written before w35/m934.
func (r CronRun) TracksContainerStart() bool {
	return r.ContainerStartedAt != "" || r.ContainerStartTracked || r.FailureReason == CronRunReasonImagePullFailed
}

// EffectiveStartedAt is the start timestamp projected onto cronJobRun.startedAt
// and metered by usage (w35/m934): ContainerStartedAt when tracked (empty while
// waiting for a node/image pull or when the container never started), falling
// back to StartedAt (the Job start) only for historical or untracked records.
func (r CronRun) EffectiveStartedAt() string {
	if r.ContainerStartedAt != "" {
		return r.ContainerStartedAt
	}
	if r.TracksContainerStart() {
		return ""
	}
	return r.StartedAt
}

// CronRunCancelToken is the stable name@requestedAt identity persisted in
// AppStatus.CancelRunRecorded / CancelRunsRecorded for an unmaterialized
// cancellation so an evicted history entry is never added back.
func CronRunCancelToken(c CronRunCancellation) string {
	return c.Name + "@" + c.RequestedAt
}

// CronRunCancelRecorded reports whether status has already recorded c's
// unmaterialized cancellation in either legacy CancelRunRecorded or
// CancelRunsRecorded.
func CronRunCancelRecorded(status AppStatus, c CronRunCancellation) bool {
	if c.Name == "" {
		return false
	}
	token := CronRunCancelToken(c)
	return status.CancelRunRecorded == token || slices.Contains(status.CancelRunsRecorded, token)
}

// PendingCronRunCancellations returns the deduplicated union of spec.CancelRuns
// and legacy spec.CancelRun, skipping entries with an empty Name and preserving
// oldest-to-newest order. When both fields name the same run, the newer
// RequestedAt wins (ties or unparseable timestamps keep the later entry).
func PendingCronRunCancellations(spec AppSpec) []CronRunCancellation {
	if len(spec.CancelRuns) == 0 {
		if spec.CancelRun == nil || spec.CancelRun.Name == "" {
			return nil
		}
		return []CronRunCancellation{*spec.CancelRun}
	}
	out := make([]CronRunCancellation, 0, len(spec.CancelRuns)+1)
	idxByName := make(map[string]int, len(spec.CancelRuns)+1)
	merge := func(c CronRunCancellation) {
		if c.Name == "" {
			return
		}
		if idx, ok := idxByName[c.Name]; ok {
			if cronCancelSupersedes(out[idx], c) {
				out[idx] = c
			}
			return
		}
		idxByName[c.Name] = len(out)
		out = append(out, c)
	}
	for _, c := range spec.CancelRuns {
		merge(c)
	}
	if spec.CancelRun != nil {
		merge(*spec.CancelRun)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FindPendingCronRunCancellation looks up one run's pending cancellation across
// spec.CancelRuns and legacy spec.CancelRun.
func FindPendingCronRunCancellation(spec AppSpec, name string) (CronRunCancellation, bool) {
	if name == "" {
		return CronRunCancellation{}, false
	}
	for _, c := range PendingCronRunCancellations(spec) {
		if c.Name == name {
			return c, true
		}
	}
	return CronRunCancellation{}, false
}

// MergeRecordedCronRunCancels returns the bounded CancelRunsRecorded slice
// containing token plus any previously recorded tokens (from CancelRunsRecorded
// or legacy CancelRunRecorded) that still match a pending cancellation in spec.
func MergeRecordedCronRunCancels(spec AppSpec, status AppStatus, token string) []string {
	active := PendingCronRunCancellations(spec)
	activeTokens := make(map[string]struct{}, len(active))
	for _, c := range active {
		activeTokens[CronRunCancelToken(c)] = struct{}{}
	}
	out := make([]string, 0, len(status.CancelRunsRecorded)+2)
	add := func(t string) {
		if t == "" || slices.Contains(out, t) {
			return
		}
		out = append(out, t)
	}
	for _, existing := range status.CancelRunsRecorded {
		if _, ok := activeTokens[existing]; ok {
			add(existing)
		}
	}
	if status.CancelRunRecorded != "" {
		if _, ok := activeTokens[status.CancelRunRecorded]; ok {
			add(status.CancelRunRecorded)
		}
	}
	add(token)
	return out
}

func cronCancelSupersedes(existing, candidate CronRunCancellation) bool {
	et, err1 := time.Parse(time.RFC3339Nano, existing.RequestedAt)
	ct, err2 := time.Parse(time.RFC3339Nano, candidate.RequestedAt)
	if err1 == nil && err2 == nil {
		return !ct.Before(et)
	}
	return true
}
