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

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's timeoutSeconds contract, the same for every workspace (CLI v2.36
// commit c280b0b6, INF-7261 "remove the 24-hour sandbox lifetime limit for
// Hobby"; render.com/docs/sandboxes-limits; the pinned CreateSandbox
// description "Use 0 for no timeout. Positive values must be at least 60"):
// omitted means 86400 s, 0 means no timeout, and positive values run from 60
// to 2592000 s (30 days). w3/m303 dropped the Hobby cap w2/m263 D3=A had
// matched, because Render dropped it. Render's minimum meets OpenSandbox's own
// floor (CreateSandboxRequest.timeout ge=60), so a resolved timeout goes to
// OpenSandbox as it is; 0 omits the field and leaves no expireTime.
const (
	defaultSandboxTimeout = 86400
	minSandboxTimeout     = 60
	maxSandboxTimeout     = 2592000
	// timeoutNone is the bex.co/timeout-seconds value of a sandbox created
	// with no timeout. A distinct marker, not "0": pre-w5/m99 metadata "0"
	// keeps meaning the 86400 s default, so no legacy sandbox becomes
	// immortal, and an older bex-api reading "none" falls back to 86400 s.
	timeoutNone = "none"
)

// DefaultLifetime is a sandbox's lifetime when its timeout is omitted, which
// is how every agent-session sandbox is created; a turn bounded past it would
// be cut by its sandbox's end first.
const DefaultLifetime = defaultSandboxTimeout * time.Second

// resolveTimeout applies Render's timeoutSeconds contract. requested nil is an
// omitted timeout. The result uses Render's semantics: 0 is no timeout,
// otherwise the lifetime in seconds.
func resolveTimeout(requested *int) (int, error) {
	if requested == nil {
		return defaultSandboxTimeout, nil
	}
	t := *requested
	if t < 0 || t > maxSandboxTimeout || t > 0 && t < minSandboxTimeout {
		msg := fmt.Sprintf("sandbox timeoutSeconds must be 0 (no timeout) or between %d and %d", minSandboxTimeout, maxSandboxTimeout)
		return 0, core.NewBadRequestError(CodeInvalidTimeoutSeconds, msg, map[string]any{"field": "timeoutSeconds", "minimumNonZero": minSandboxTimeout, "max": maxSandboxTimeout})
	}
	return t, nil
}

// timeoutMetadata is the bex.co/timeout-seconds value for a resolved timeout.
func timeoutMetadata(timeout int) string {
	if timeout == 0 {
		return timeoutNone
	}
	return strconv.Itoa(timeout)
}

// timeoutFromMetadata reads bex.co/timeout-seconds back in Render's
// semantics (0 = no timeout). Missing, legacy "0" and malformed values mean
// the 86400 s default — never an immortal sandbox (w5/m99).
func timeoutFromMetadata(v string) int {
	if v == timeoutNone {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return defaultSandboxTimeout
	}
	return n
}

// Runtime timeout across suspension (w2/m278 t010). Render restarts the
// runtime timeout when a suspended sandbox resumes, does not run it while the
// sandbox is suspended, and keeps a suspended sandbox resumable for 30 days
// (render.com/docs/sandboxes-limits, checked 2026-11-07). bex stamps each
// transition on the sandbox's own OpenSandbox metadata, so the inventory
// reconcile reads it from the list it already makes, with or without a store.
const (
	// metadataResumedAt is the Unix second of the sandbox's last resume. The
	// runtime timeout runs from max(createdAt, resumedAt).
	metadataResumedAt = "bex.co/resumed-at"
	// metadataSuspendedAt is the Unix second of the sandbox's last suspension.
	// While it is suspended, it is reaped at suspendedAt + suspendedRetention.
	metadataSuspendedAt = "bex.co/suspended-at"
	// suspendedRetention is how long a suspended sandbox stays resumable.
	suspendedRetention = 30 * 24 * time.Hour
	// metadataCreatedAt is the sandbox's creation instant in Unix
	// microseconds, stamped by bex at create (w32/020). Without it a live read
	// took OpenSandbox's whole-second Kubernetes time and the create echo and
	// the ended record bex-api's own clock, so one sandbox read two createdAt
	// values. Digits only: OpenSandbox keeps metadata as Kubernetes labels.
	metadataCreatedAt = "bex.co/created-at"
)

// stampCreatedAt is t as metadataCreatedAt holds it, and the instant every
// read then reports: whole microseconds, the store's precision.
func stampCreatedAt(t time.Time) string { return strconv.FormatInt(t.UnixMicro(), 10) }

// metadataMicroTime reads a stamp written by stampCreatedAt; a sandbox
// created before w32/020 has none, and reads nil.
func metadataMicroTime(v string) *time.Time {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	t := time.UnixMicro(n).UTC()
	return &t
}

func stampMetadataTime(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }

// metadataTime reads a stamp written by stampMetadataTime; missing or
// malformed reads as nil.
func metadataTime(v string) *time.Time {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	t := time.Unix(n, 0).UTC()
	return &t
}

// lifetimeDeadline is when the inventory reconcile reaps raw; ok false means
// never. A suspended (or suspending) sandbox stamped with its suspension is
// kept for suspendedRetention from it, whatever its timeout, including no
// timeout. Otherwise the timeout (Render semantics: 0 never expires) runs
// from the later of createdAt and the last resume. A sandbox with neither
// time never expires (conservative: leave it for a tick once OpenSandbox
// supplies a create time). An unstamped suspended sandbox (paused before
// t010, or an agent-session sandbox) keeps the running rule.
func lifetimeDeadline(raw osSandbox) (time.Time, bool) {
	switch mapOpenSandboxStatus(raw.Status.State) {
	case StatusSuspending, StatusSuspended:
		if at := metadataTime(raw.Metadata[metadataSuspendedAt]); at != nil {
			return at.Add(suspendedRetention), true
		}
	}
	timeout := timeoutFromMetadata(raw.Metadata[metadataTimeout])
	if timeout == 0 {
		return time.Time{}, false
	}
	start := raw.Created
	if start != nil && start.IsZero() {
		start = nil
	}
	// A suspension that could not be saved ends as a resume does, whether or
	// not its return is stamped yet (settleFailedSuspension).
	for _, back := range []*time.Time{metadataTime(raw.Metadata[metadataResumedAt]), failedSuspension(raw)} {
		if back != nil && (start == nil || back.After(*start)) {
			start = back
		}
	}
	if start == nil {
		return time.Time{}, false
	}
	return start.Add(time.Duration(timeout) * time.Second), true
}

// beforeSuspend runs ahead of every pause of an ordinary running sandbox
// (idle sweeper or explicit verb). It stamps the suspension, then moves the
// OpenSandbox expiry to the end of the 30-day suspended window: the
// BatchSandbox controller deletes a sandbox at spec.expireTime whatever its
// pause state, so without this a paused sandbox would still be deleted at
// createdAt + timeout. Both writes come first so a failure leaves the
// sandbox running, never paused under the old expiry; the carried controller
// patch (controller-pause-generation-race.patch, w3-routine/m820) ensures the
// spec.expireTime write on a resumed (spec.pause=false) sandbox never triggers
// a spurious resume or swallows the immediately following pause generation. If
// Client.Suspend still fails afterwards, afterSuspend and recordLifecycle do
// not run, and lifetimeDeadline ignores bex.co/suspended-at while Running so
// inventory reconcile still reaps the sandbox at its runtime timeout. A
// no-timeout sandbox has no expireTime to move (OpenSandbox answers 409); the
// reconcile reaps it at the end of the window.
func (s *Service) beforeSuspend(ctx context.Context, key string, raw osSandbox) error {
	if !idleTracked(raw) || mapOpenSandboxStatus(raw.Status.State) != StatusRunning {
		return nil
	}
	if err := s.checkStorageCap(ctx, raw, "suspend"); err != nil {
		return err
	}
	now := s.Now()
	if err := s.Client.PatchMetadata(ctx, key, raw.ID, map[string]string{metadataSuspendedAt: stampMetadataTime(now)}); err != nil {
		return fmt.Errorf("stamp sandbox suspension: %w", err)
	}
	if timeoutFromMetadata(raw.Metadata[metadataTimeout]) == 0 {
		return nil
	}
	if err := s.Client.RenewExpiration(ctx, key, raw.ID, now.Add(suspendedRetention)); err != nil && !errors.Is(err, errOpenSandboxConflict) {
		return fmt.Errorf("extend suspended sandbox expiry: %w", err)
	}
	return nil
}

// afterSuspend moves the record's deadline to the end of the suspended window
// once OpenSandbox accepted the pause, never before: a refused or failed pause
// leaves the sandbox running under its old deadline (w32/017).
func (s *Service) afterSuspend(ctx context.Context, raw osSandbox) {
	retained := s.Now().Add(suspendedRetention).UTC()
	s.recordExpiry(ctx, raw, &retained)
}

// beforeResume stamps the resume of an ordinary suspended sandbox ahead of
// the call, so the reconcile never reads a resumed sandbox's timeout from an
// older start, and ensures the immutable bex.co/sandbox-group label is present
// (w2/m535) even for sandboxes suspended before it was stamped at create.
// It also stamps where an allow-all group sandbox's TCP 443 goes from now on
// (sandboxHTTPS, w8-routine/m989), which bex's OpenSandbox server carries into
// the Pod template the resume starts the Pod from
// (deploy/opensandbox/patches/server-resume-template-labels.py): a sandbox
// started before its group's first credential gets it now, as Render's
// "suspend and resume" does. A sandbox that mounts a shared filesystem has its
// directory made on the store first (w6/m888 t005): the resumed pod mounts it
// again from the BatchSandbox's spec. A failed stamp, credential read or store
// call refuses the resume.
func (s *Service) beforeResume(ctx context.Context, key, ws string, raw osSandbox, groupID string) error {
	if !idleTracked(raw) || mapOpenSandboxStatus(raw.Status.State) != StatusSuspended {
		return nil
	}
	if err := s.ensureMountedSharedFilesystems(ctx, raw); err != nil {
		return err
	}
	patch := map[string]string{metadataResumedAt: stampMetadataTime(s.Now())}
	group := raw.Metadata[metadataSandboxGroup]
	if group == "" && groupID != "" {
		group = groupID
		patch[metadataSandboxGroup] = groupID
	}
	https, err := s.sandboxHTTPS(ctx, ws, group, NetworkPolicyDefault(raw.Metadata[metadataEgress]))
	if err != nil {
		return err
	}
	if https != "" {
		patch[metadataHTTPS] = https
	}
	if err := s.Client.PatchMetadata(ctx, key, raw.ID, patch); err != nil {
		return fmt.Errorf("stamp sandbox resume: %w", err)
	}
	return nil
}

// afterResume restarts the OpenSandbox expiry at resume time + timeout once
// a resume is accepted. A failure is logged: the reconcile still reaps the
// sandbox at its own deadline, and the old expiry is the end of the
// suspended window.
func (s *Service) afterResume(ctx context.Context, key string, raw osSandbox) {
	if !idleTracked(raw) || mapOpenSandboxStatus(raw.Status.State) != StatusSuspended {
		return
	}
	s.restartLifetime(ctx, key, raw)
}

// restartLifetime starts raw's runtime timeout from now, in its record and as
// OpenSandbox's expiry.
func (s *Service) restartLifetime(ctx context.Context, key string, raw osSandbox) {
	lifetime := timeoutFromMetadata(raw.Metadata[metadataTimeout])
	if lifetime == 0 {
		s.recordExpiry(ctx, raw, nil)
		return
	}
	at := s.Now().Add(time.Duration(lifetime) * time.Second).UTC()
	s.recordExpiry(ctx, raw, &at)
	if err := s.Client.RenewExpiration(ctx, key, raw.ID, at); err != nil && !errors.Is(err, errOpenSandboxConflict) {
		log.Printf("sandbox lifetime: restart expiry sandbox=%s: %v", raw.ID, err)
	}
}
