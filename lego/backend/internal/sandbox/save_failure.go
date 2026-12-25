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
	"log"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A suspension whose files could not be saved (ADR042 § D5, "When a save
// fails"). The sandbox reads suspending or suspended while its frozen
// container is saved; when that fails the controller thaws the container and
// the sandbox runs on, with its files, processes and memory. What bex changed
// ahead of the pause (its expiry, its record, its idle window) is put back
// here, and its timeline says it runs again.

// osReasonPauseFailed is the reason bex's OpenSandbox server gives a sandbox
// whose last pause could not be saved, running or errored
// (deploy/opensandbox/patches/server-status-last-transition.py).
const osReasonPauseFailed = "PAUSE_FAILED"

// failedSuspension is when raw's last suspension failed to save and left it
// running, or nil. A failure from before the last suspension request is an
// earlier one's: the provider still reports it while a new pause begins.
func failedSuspension(raw osSandbox) *time.Time {
	if mapOpenSandboxStatus(raw.Status.State) != StatusRunning || raw.Status.Reason != osReasonPauseFailed {
		return nil
	}
	asked, failed := metadataTime(raw.Metadata[metadataSuspendedAt]), raw.transitionAt()
	if asked == nil || failed == nil || failed.Unix() <= asked.Unix() {
		return nil
	}
	return failed
}

// unsettledFailedSuspension is failedSuspension until settleFailedSuspension
// has stamped the sandbox's return to running, as a resume does.
func unsettledFailedSuspension(raw osSandbox) *time.Time {
	failed := failedSuspension(raw)
	if failed == nil {
		return nil
	}
	if back := metadataTime(raw.Metadata[metadataResumedAt]); back != nil && back.Unix() >= metadataTime(raw.Metadata[metadataSuspendedAt]).Unix() {
		return nil
	}
	return failed
}

// settleFailedSuspension puts a sandbox whose suspension could not be saved
// back to running for bex: its runtime timeout and its idle window start
// again, as after a resume, so it is neither reaped for the time it stood
// frozen nor suspended again at the next sweep; and its timeline records that
// bex returned it. Each step repeats safely on another replica, and the stamp
// is written last, so a step that fails is taken again at the next sweep.
func (s *Service) settleFailedSuspension(ctx context.Context, key, ws string, raw osSandbox) {
	failed := unsettledFailedSuspension(raw)
	if failed == nil || !idleTracked(raw) {
		return
	}
	log.Printf("sandbox: the suspension of %s could not be saved; it runs on (workspace=%s): %s", canonicalID(raw), ws, raw.Status.Message)
	s.touchActivityAt(ctx, ws, raw.ID, *failed)
	s.clearSuspendClaim(ctx, ws, raw.ID)
	s.restartLifetime(ctx, key, raw)
	s.writeLifecycle(ctx, store.SandboxLifecycleEvent{
		WorkspaceID: ws, SandboxID: canonicalID(raw), LifecycleType: LifecycleReady, Resumed: true,
		Trigger: systemCause.trigger, At: *failed,
	})
	if err := s.Client.PatchMetadata(ctx, key, raw.ID, map[string]string{metadataResumedAt: stampMetadataTime(*failed)}); err != nil {
		log.Printf("sandbox: stamp the return of %s to running: %v", canonicalID(raw), err)
	}
}

// lostInSuspension reports whether raw errored because its Pod was lost while
// a suspension was being saved: the one case in which the files written since
// the last good save cannot be kept.
func lostInSuspension(raw osSandbox) bool {
	return mapOpenSandboxStatus(raw.Status.State) == StatusErrored && raw.Status.Reason == osReasonPauseFailed
}

// lostInSuspensionNote ends an errored sandbox's message with what was lost.
const lostInSuspensionNote = ": its machine was lost while its files were being saved, so what was written since its last suspension is gone"

// lostEventWindow is how long after such a loss a sweep still records it.
const lostEventWindow = 10 * time.Minute

// recordLostInSuspension puts the loss on the sandbox's timeline, once.
func (s *Service) recordLostInSuspension(ctx context.Context, ws string, raw osSandbox) {
	at := raw.transitionAt()
	if !lostInSuspension(raw) || !idleTracked(raw) || at == nil || s.Now().Sub(*at) > lostEventWindow {
		return
	}
	s.recordLifecycleAt(ctx, ws, canonicalID(raw), LifecycleErrored, systemCause, *at)
}
