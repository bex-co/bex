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
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// RecordStore keeps each sandbox's durable record (w3/m318), so an ended
// sandbox stays readable as on Render: GET answers it with status terminated
// and terminatedAt, list-sandboxes returns it under status=terminated, and a
// connect-token mint answers 409. *store.PGStore implements it; nil (store
// off) keeps none, and an ended sandbox is not found, as before.
type RecordStore interface {
	RecordSandbox(ctx context.Context, r store.SandboxRecord) error
	SetSandboxExpiry(ctx context.Context, workspaceID, sandboxID string, expiresAt *time.Time) error
	EndAbsentSandboxes(ctx context.Context, workspaceID string, live []string, at time.Time) error
	ExpireSandboxRecords(ctx context.Context, now time.Time) error
	GetSandboxRecord(ctx context.Context, workspaceID, sandboxID string) (store.SandboxRecord, error)
	// The ended reads take the service's clock: a settled record past its
	// lifetime deadline reads ended at that deadline before the sweep records
	// it (w8-routine/434).
	EndedSandbox(ctx context.Context, workspaceID, sandboxID string, now time.Time) (store.SandboxRecord, error)
	EndedSandboxes(ctx context.Context, workspaceID string, erroredOnly bool, now time.Time) ([]store.SandboxRecord, error)
	RecordedSandboxWorkspaces(ctx context.Context, sandboxID string, now time.Time) ([]string, error)
	// The asynchronous create (w22/m791, creating.go).
	CreatingSandboxes(ctx context.Context, workspaceID string) ([]store.SandboxRecord, error)
	SettleSandboxCreate(ctx context.Context, workspaceID, sandboxID string) (bool, error)
	FailSandboxCreate(ctx context.Context, workspaceID, sandboxID string, at time.Time) (bool, error)
	ClearSandboxCreate(ctx context.Context, workspaceID, sandboxID string) error
	EndErroredSandbox(ctx context.Context, workspaceID, sandboxID string, at time.Time) (bool, error)
	// The shared filesystems each sandbox mounts, written with its record at
	// create (w6/m888 t004).
	SandboxSharedFilesystems(ctx context.Context, workspaceID string, sandboxIDs []string) (map[string][]store.SandboxSharedFilesystemMount, error)
}

// CodeSandboxNotRunning is the 409 a connect-token mint (and the exec and file
// transfer they authorize), suspend or resume answers for a terminated
// sandbox, and a mint for an errored one: Render's sandbox_not_running, which
// the CLI turns into "sandbox … was terminated at …" from a GET of the sandbox.
const CodeSandboxNotRunning = "sandbox_not_running"

// recordWriteTimeout bounds a record write, which never fails the verb.
const recordWriteTimeout = 5 * time.Second

func sandboxEndedError(box Sandbox) error {
	details := map[string]any{"id": box.ID, "status": string(box.Status)}
	message := fmt.Sprintf("sandbox %s errored", box.ID)
	if box.details.lostInSuspension {
		message += lostInSuspensionNote
	}
	if box.Status == StatusTerminated {
		message = fmt.Sprintf("sandbox %s was terminated", box.ID)
		if box.TerminatedAt != nil {
			at := box.TerminatedAt.UTC().Format(time.RFC3339)
			message += " at " + at
			details["terminatedAt"] = at
		}
	}
	return core.NewConflictError(CodeSandboxNotRunning, message, details)
}

// endedLive reports whether a live sandbox's reported state is one Render
// refuses a connect token for, terminated or errored. A state OpenSandbox has
// not reported yet is not a failure.
func endedLive(raw osSandbox) bool {
	status := mapOpenSandboxStatus(raw.Status.State)
	return raw.Status.State != "" && (status == StatusTerminated || status == StatusErrored)
}

// recordCreating writes the record of a sandbox whose create answered before
// its pod runs (w22/m791): its creating view, its lifetime deadline,
// createdAt + timeoutSeconds (none for a sandbox without a timeout), and until
// when its create may run, with the shared filesystems it mounts. Unlike the
// other record writes it fails the create: the record is what answers for the
// sandbox until OpenSandbox lists it, and what settles it if this replica
// stops.
func (s *Service) recordCreating(ctx context.Context, ws string, box Sandbox, mounts []store.SandboxSharedFilesystemMount) error {
	view, err := json.Marshal(box)
	if err != nil {
		return fmt.Errorf("encode sandbox record %s: %w", box.ID, err)
	}
	var expiresAt *time.Time
	if box.CreatedAt != nil && box.TimeoutSeconds > 0 {
		at := box.CreatedAt.Add(time.Duration(box.TimeoutSeconds) * time.Second).UTC()
		expiresAt = &at
	}
	until := s.Now().Add(createLease).UTC()
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordWriteTimeout)
	defer cancel()
	err = s.Records.RecordSandbox(writeCtx, store.SandboxRecord{
		WorkspaceID: ws, SandboxID: box.ID, Owner: box.Owner, View: view, ExpiresAt: expiresAt, CreatingUntil: &until,
		SharedFilesystems: mounts, AgentSessionID: box.agentSession,
	})
	if errors.Is(err, store.ErrSharedFilesystemDeleted) {
		// A delete of a filesystem this create mounts committed after the
		// create resolved it (w8-routine/m986): nothing was started.
		return core.NewConflictError(CodeSharedFilesystemDeleted,
			"a shared filesystem this sandbox mounts was deleted while the sandbox was created; create the sandbox again to mount a new, empty filesystem by that name",
			map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem"})
	}
	return err
}

// recordExpiry moves a live sandbox's recorded lifetime deadline, as a suspend
// or a resume moves its own (lifetimeDeadline), so the sweeper ends it at that
// time once OpenSandbox deletes it (w32/017), and reads answer that end
// meanwhile (w8-routine/434). Best effort, like the other record writes: a
// sandbox whose deadline was not moved ends at the sweep.
func (s *Service) recordExpiry(ctx context.Context, raw osSandbox, expiresAt *time.Time) {
	if s.Records == nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordWriteTimeout)
	defer cancel()
	if err := s.Records.SetSandboxExpiry(writeCtx, raw.Metadata[metadataWorkspace], canonicalID(raw), expiresAt); err != nil {
		log.Printf("sandbox: record expiry of %s: %v", canonicalID(raw), err)
	}
}

// recordEnded records a sandbox's end now. raw is the sandbox as last read;
// its view is kept only for a sandbox created before records existed.
// An ended sandbox serves no port: Render deletes its ports with it.
func (s *Service) recordEnded(ctx context.Context, ws string, raw osSandbox) {
	at := s.Now().UTC()
	box := s.sandboxView(raw)
	if box.ID != "" {
		s.dropExposedPorts(ctx, ws, box.ID)
	}
	s.writeRecord(ctx, ws, box, &at, nil)
}

func (s *Service) writeRecord(ctx context.Context, ws string, box Sandbox, endedAt, expiresAt *time.Time) {
	if err := s.writeRecordErr(ctx, ws, box, endedAt, expiresAt); err != nil {
		log.Printf("sandbox: write record of %s: %v", box.ID, err)
	}
}

func (s *Service) writeRecordErr(ctx context.Context, ws string, box Sandbox, endedAt, expiresAt *time.Time) error {
	if s.Records == nil || box.ID == "" {
		return nil
	}
	view, err := json.Marshal(box)
	if err != nil {
		return fmt.Errorf("encode record of %s: %w", box.ID, err)
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordWriteTimeout)
	defer cancel()
	r := store.SandboxRecord{WorkspaceID: ws, SandboxID: box.ID, Owner: box.Owner, View: view, TerminatedAt: endedAt, ExpiresAt: expiresAt, AgentSessionID: box.agentSession}
	return s.Records.RecordSandbox(writeCtx, r)
}

// endedSandbox is ws's ended sandbox id as Render reads it. A sandbox with no
// ended record, another member's that the caller may not see (the same
// owner-or-admin boundary as a live one), or an agent session's that the
// caller's key may not see (agentSessionGate, as a live one), is not found.
func (s *Service) endedSandbox(ctx context.Context, ws, id string) (Sandbox, error) {
	if !validOpenSandboxID(id) || s.Records == nil {
		return Sandbox{}, sandboxNotFound(id)
	}
	r, err := s.Records.EndedSandbox(ctx, ws, id, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		return Sandbox{}, sandboxNotFound(id)
	}
	if err != nil {
		return Sandbox{}, err
	}
	allowed, err := s.ownerCheck(ctx, ws)(r.Owner)
	if err != nil {
		return Sandbox{}, err
	}
	if !allowed {
		return Sandbox{}, sandboxNotFound(id)
	}
	if err := s.agentSessionGate(ctx)(r.AgentSessionID, id, core.KeyAgentsView); err != nil {
		return Sandbox{}, err
	}
	return s.endedView(r)
}

// orEnded answers a by-id read whose live lookup failed: ws's ended sandbox
// when the live sandbox was not found and an ended record exists, else err.
func (s *Service) orEnded(ctx context.Context, ws, id string, err error) (Sandbox, error) {
	if !errors.Is(err, core.ErrNotFound) {
		return Sandbox{}, err
	}
	box, endedErr := s.endedSandbox(ctx, ws, id)
	if errors.Is(endedErr, core.ErrNotFound) {
		return Sandbox{}, err
	}
	return box, endedErr
}

// endedConflict is a connect-token mint's answer when its live lookup failed:
// Render's 409 for an ended sandbox, else err.
func (s *Service) endedConflict(ctx context.Context, ws, id string, err error) error {
	box, endedErr := s.orEnded(ctx, ws, id, err)
	if endedErr != nil {
		return endedErr
	}
	return sandboxEndedError(box)
}

// endedSandboxes are ws's ended sandboxes the caller may see, less any id the
// live list still holds and any agent session's that gate hides; with
// erroredOnly, only the errored ones.
func (s *Service) endedSandboxes(ctx context.Context, ws string, live []Sandbox, erroredOnly bool, gate agentSessionGate) ([]Sandbox, error) {
	if s.Records == nil {
		return nil, nil
	}
	records, err := s.Records.EndedSandboxes(ctx, ws, erroredOnly, s.Now())
	if err != nil {
		return nil, err
	}
	listed := make(map[string]bool, len(live))
	for _, box := range live {
		listed[box.ID] = true
	}
	visible := s.ownerCheck(ctx, ws)
	var out []Sandbox
	for _, r := range records {
		if listed[r.SandboxID] {
			continue
		}
		if ok, err := visible(r.Owner); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if ok, err := gate.sees(r.AgentSessionID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		box, err := s.endedView(r)
		if err != nil {
			return nil, err
		}
		out = append(out, box)
	}
	return out, nil
}

// endedView is an ended record as Render reads it: terminated with its
// terminatedAt, or errored when its create failed after its answer (w22/m791).
// Its region is the one a live sandbox reads, not the one saved at create, so
// it agrees with its group.
func (s *Service) endedView(r store.SandboxRecord) (Sandbox, error) {
	box, err := s.recordView(r)
	if err != nil {
		return Sandbox{}, err
	}
	if r.Errored {
		box.Status = StatusErrored
		return box, nil
	}
	box.Status = StatusTerminated
	if r.TerminatedAt != nil {
		// In UTC, as Render writes it ("…Z") and the SDKs' SandboxEndedError
		// repeats it, whatever the host's zone the database read used.
		at := r.TerminatedAt.UTC()
		box.TerminatedAt = &at
	}
	return box, nil
}

// recordView is the view a record saved, in the region a live sandbox reads.
func (s *Service) recordView(r store.SandboxRecord) (Sandbox, error) {
	var box Sandbox
	if err := json.Unmarshal(r.View, &box); err != nil {
		return Sandbox{}, fmt.Errorf("read sandbox record %s: %w", r.SandboxID, err)
	}
	if isInternalImageURI(box.Image) {
		box.Image = displayImage(box.Image)
	}
	box.Region = s.region()
	box.agentSession = r.AgentSessionID
	return box, nil
}

// recordImageBatchStore is implemented by *store.PGStore to fetch create-time
// view->>'image' values in one query for a slice of resumed sandboxes.
type recordImageBatchStore interface {
	SandboxRecordImages(ctx context.Context, workspaceID string, sandboxIDs []string) (map[string]string, error)
}

// recordedImages returns, by sandbox id, the create-time `image` recorded in
// sandbox_records for sandboxIDs in ws. Missing records are omitted without error.
func (s *Service) recordedImages(ctx context.Context, ws string, sandboxIDs []string) (map[string]string, error) {
	if s.Records == nil || len(sandboxIDs) == 0 {
		return nil, nil
	}
	if batch, ok := s.Records.(recordImageBatchStore); ok {
		return batch.SandboxRecordImages(ctx, ws, sandboxIDs)
	}
	out := make(map[string]string, len(sandboxIDs))
	for _, id := range sandboxIDs {
		r, err := s.Records.GetSandboxRecord(ctx, ws, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var box Sandbox
		if err := json.Unmarshal(r.View, &box); err != nil {
			continue
		}
		if box.Image != "" {
			out[id] = box.Image
		}
	}
	return out, nil
}

// withOriginImages recovers the create-time display image from sandbox_records
// for any live sandbox whose raw.Image.URI was rewritten by OpenSandbox's
// suspend/resume commit (`snap-gen<N>`) and that carries no immutable
// metadataSourceImage stamp (template sandboxes and pre-fix build/snapshot
// sandboxes). Sandboxes whose origin image is already known from metadata or
// raw.Image.URI cost zero database queries.
func (s *Service) withOriginImages(ctx context.Context, ws string, raws []osSandbox, boxes []Sandbox) error {
	if s.Records == nil || len(raws) == 0 {
		return nil
	}
	var ids []string
	var idxs []int
	for i, r := range raws {
		if needsRecordedOriginImage(r) {
			ids = append(ids, boxes[i].ID)
			idxs = append(idxs, i)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	recImages, err := s.recordedImages(ctx, ws, ids)
	if err != nil {
		return store.MapError(err)
	}
	for _, i := range idxs {
		if img := displayImage(recImages[boxes[i].ID]); img != "" {
			boxes[i].Image = img
		}
	}
	return nil
}
