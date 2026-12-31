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
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// A retained image (ADR047 D12, w22/m413) is the disk of an agent turn a
// person stopped, kept as an image so the session's next turn boots from it.
// The row is the image's handle: it is deleted only once the registry no
// longer holds the image, and every transition is a compare-and-set on its
// state, so an expiry, a cancel and a continuation that race leave one winner.
//
//	saving  → kept     the Completer paused the sandbox and copied its disk
//	kept    → in_use   a dispatch claimed it to boot the next turn's sandbox
//	in_use  → kept     the dispatch let it go (the sandbox did not start for
//	                   a reason that is not the image's)
//	any     → released the image is to be deleted from the registry
//
// An image belongs to the turn or the editor's start that the session began
// last (whileBegunLast): its claim takes the image over from an earlier one
// that is over but still runs, and nothing the earlier one does then changes it.
//
// A released row is deleted from the registry by the purge, then removed.
const (
	RetainedImageSaving   = "saving"
	RetainedImageKept     = "kept"
	RetainedImageInUse    = "in_use"
	RetainedImageReleased = "released"
)

// A turn's retention outcome (agent_session_turns.retention). A stopped turn
// reads "" until its save has ended; TurnRetentionSaving is what a read says
// for it meanwhile, and TurnRetentionInUse what it says for a kept disk that a
// starting turn or editor holds, whose time does not run out until that start
// has ended. Both are derived from the image's row and never stored.
const (
	TurnRetentionKept      = "kept"
	TurnRetentionContinued = "continued"
	TurnRetentionLost      = "lost"
	TurnRetentionSaving    = "saving"
	TurnRetentionInUse     = "in_use"
)

// Why a retained image was released (agent_session_retained_images.release_reason).
const (
	RetainedReleaseContinued   = "continued"
	RetainedReleaseSuperseded  = "superseded"
	RetainedReleaseExpired     = "expired"
	RetainedReleaseCanceled    = "canceled"
	RetainedReleaseArchived    = "archived"
	RetainedReleaseDeleted     = "deleted"
	RetainedReleaseSaveFailed  = "save_failed"
	RetainedReleaseStorageFull = "storage_limit"
	RetainedReleaseUnusable    = "unusable"
	RetainedReleaseAbandoned   = "abandoned"
	RetainedReleaseNewAgent    = "agent_image_changed"
	// RetainedReleaseHeld is a save that gave up while the sandbox still has
	// the disk: nothing is lost, and the next save begins anew.
	RetainedReleaseHeld = "held"
	// RetainedNotSavedEditorOpen is recorded on a turn as the reason it kept
	// nothing: an editor was open on its sandbox, which a Stop must not end,
	// or which a message replaced, so no image was ever begun
	// (agent_session_turns.retention_reason).
	RetainedNotSavedEditorOpen = "editor_open"
	// RetainedNotSavedSandboxLost is recorded on a failed turn whose sandbox
	// was gone before its disk could be kept (w10/m491).
	RetainedNotSavedSandboxLost = "sandbox_lost"
)

// What ended the sandbox whose disk a turn kept or lost
// (agent_session_turns.retention_cause, w10/m491, ADR047 D12).
const (
	TurnRetentionCauseStopped    = "stopped"     // a person stopped the turn
	TurnRetentionCauseFailed     = "failed"      // the turn failed
	TurnRetentionCauseReplaced   = "replaced"    // the next message replaced the sandbox
	TurnRetentionCauseIdleClosed = "idle_closed" // the idle grace closed the sandbox
)

// AgentRetainedImage is one retained image's handle.
type AgentRetainedImage struct {
	ID          string
	SessionID   string
	WorkspaceID string
	// Turn is the stopped turn whose disk this is.
	Turn  int
	State string
	// BaseImage is the agent template image the disk ran on.
	BaseImage   string
	ImageDigest string
	// SizeBytes is the compressed image's size, reserved against the
	// workspace's storage cap before the copy; 0 until then.
	SizeBytes     int64
	CreatedAt     time.Time
	SaveDeadline  time.Time
	RetainedUntil *time.Time
	ClaimedUntil  *time.Time
	ReleasedAt    *time.Time
	ReleaseReason string
	PurgeAttempts int
}

const agentRetainedImageColumns = `id, session_id, workspace_id, turn, state, base_image, coalesce(image_digest, ''),
	coalesce(size_bytes, 0), created_at, save_deadline, retained_until, claimed_until, released_at,
	coalesce(release_reason, ''), purge_attempts`

func scanAgentRetainedImage(row pgx.Row) (AgentRetainedImage, error) {
	var r AgentRetainedImage
	err := row.Scan(&r.ID, &r.SessionID, &r.WorkspaceID, &r.Turn, &r.State, &r.BaseImage, &r.ImageDigest,
		&r.SizeBytes, &r.CreatedAt, &r.SaveDeadline, &r.RetainedUntil, &r.ClaimedUntil, &r.ReleasedAt,
		&r.ReleaseReason, &r.PurgeAttempts)
	return r, err
}

// NewAgentRetainedImage is a retention to begin for a stopped turn.
type NewAgentRetainedImage struct {
	ID string
	// BaseImage is the agent template image the sandbox runs on.
	BaseImage string
	// SaveDeadline is when the save lapses unless its owner extends it
	// (ExtendAgentSessionRetention): past it the save has no owner any more,
	// and nobody waits for it.
	SaveDeadline time.Time
}

// ExtendAgentSessionRetention moves a saving retention's deadline to until, for
// as long as its owner is still saving. false when it is no longer saving: a
// cancel, an archive, a delete or the sweep released it.
func (s *PGStore) ExtendAgentSessionRetention(ctx context.Context, id string, until time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_session_retained_images SET save_deadline = $2
		WHERE id = $1 AND state = 'saving'`, id, until)
	return tag.RowsAffected() > 0, err
}

// heldSandboxReapAfter is when the Completer first tries again to save the disk
// of a sandbox a session holds.
const heldSandboxReapAfter = 2 * time.Minute

// endedWhileStartingSQL holds for a session s whose turn EndMemberAgentTurns
// ended while its dispatch was still preparing it: the turn reads failed, and
// the dispatch, not abandoned, still owns the previous turn's sandbox and the
// undelivered work in it.
const endedWhileStartingSQL = `(s.phase = 'failed' AND EXISTS (
	SELECT 1 FROM agent_session_dispatches o WHERE o.session_id = s.id AND o.turn = s.turns AND NOT o.abandoned))`

// HoldAgentSessionSandbox settles turn, which did not start because the turn
// before it left work that exists only in sandboxID, as failed, and gives the
// session that sandbox back, in one transaction: the dispatch's intent to end
// it goes, and turn takes over what the checkout holds undelivered, so the
// next save and the next message treat the sandbox as turn's own. A turn that
// EndMemberAgentTurns ended while it was starting keeps the failure recorded
// then, and its fact is zero: it was counted then. ErrNotFound when the
// session is no longer provisioning turn.
func (s *PGStore) HoldAgentSessionSandbox(ctx context.Context, sessionID string, turn int, sandboxID string, failure AgentSessionFailure, now time.Time) (TerminalTurnFact, error) {
	failure.Reason = storable(failure.Reason)
	fact := TerminalTurnFact{Turn: turn, TerminalAt: now}
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var phase string
		var recorded AgentSessionFailure
		if err := tx.QueryRow(ctx, `SELECT phase, failure_reason, failure_reason_code, failure_cause FROM agent_sessions s
			WHERE id = $1 AND turns = $2 AND sandbox_id = '' AND archived_at IS NULL
			  AND (phase = 'redispatching' OR `+endedWhileStartingSQL+`) FOR UPDATE`, sessionID, turn).Scan(&phase, &recorded.Reason, &recorded.Code, &recorded.Cause); err != nil {
			return err
		}
		ended := phase == "failed"
		if ended {
			failure = recorded
		}
		if _, err := tx.Exec(ctx, `UPDATE agent_sessions
			SET sandbox_id = $2, phase = 'failed', status = 'failed', failure_reason = $3, failure_reason_code = $4, failure_cause = $5,
			    sandbox_wait_since = NULL, sandbox_reap_after = $7, updated_at = $6
			WHERE id = $1`,
			sessionID, sandboxID, failure.Reason, failure.Code, failure.Cause, now, now.Add(heldSandboxReapAfter)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM agent_session_dispatches WHERE session_id = $1 AND turn = $2`, sessionID, turn); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE agent_session_turns t
			SET completed_at = COALESCE(t.completed_at, $3), transcript_complete = false, truncation_reason = $4,
			    checkout_dirty = p.checkout_dirty, unpushed_commits = p.unpushed_commits
			FROM agent_session_turns p
			WHERE t.session_id = $1 AND t.turn = $2 AND p.session_id = $1 AND p.turn = $2 - 1
			RETURNING t.created_at, t.started_at`, sessionID, turn, now, failure.Reason).Scan(&fact.AcceptedAt, &fact.StartedAt); err != nil {
			return err
		}
		if ended {
			fact = TerminalTurnFact{}
		}
		return nil
	})
	if err != nil {
		return TerminalTurnFact{}, classify("agent session", err)
	}
	return fact, nil
}

// FinalizeAgentSessionRetaining is FinalizeAgentSession for a turn a person
// stopped (phase completed), which also begins the retention of its disk in
// the same transaction: the session becomes steerable at the instant its
// retained image exists as a saving row, so the next turn can never slip in
// between and start without waiting for the save. The row is the claim on
// pausing the sandbox, so two replicas never do. It is inserted only for a
// session that is not archived and whose turn is flagged interrupted, and not
// when one is already live; with none the returned row is nil and the session
// is finalized as FinalizeAgentSession would. ErrNotFound, as for that, when
// the session does not run turn any more.
func (s *PGStore) FinalizeAgentSessionRetaining(ctx context.Context, id string, turn int, headSHA, deliveryNote string, in NewAgentRetainedImage) (AgentSession, TerminalTurnFact, *AgentRetainedImage, error) {
	var out AgentSession
	var fact TerminalTurnFact
	var retained *AgentRetainedImage
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		if out, fact, err = finalizeAgentSessionTx(ctx, tx, id, turn, "completed", headSHA, deliveryNote, ""); err != nil {
			return err
		}
		row, err := scanAgentRetainedImage(tx.QueryRow(ctx, `
			INSERT INTO agent_session_retained_images (id, session_id, workspace_id, turn, base_image, save_deadline)
			SELECT $1, s.id, s.workspace_id, s.turns, $3, $4
			FROM agent_sessions s
			JOIN agent_session_turns t ON t.session_id = s.id AND t.turn = s.turns
			WHERE s.id = $2 AND s.archived_at IS NULL AND t.interrupted
			ON CONFLICT (session_id) WHERE state <> 'released' DO NOTHING
			RETURNING `+agentRetainedImageColumns,
			in.ID, id, in.BaseImage, in.SaveDeadline))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		retained = &row
		_, err = tx.Exec(ctx, `UPDATE agent_session_turns SET retention_cause = $3
			WHERE session_id = $1 AND turn = $2`, id, row.Turn, TurnRetentionCauseStopped)
		return err
	})
	if err != nil {
		return AgentSession{}, TerminalTurnFact{}, nil, classify("agent session", err)
	}
	return out, fact, retained, nil
}

// FinalizeAgentSessionNotRetaining is FinalizeAgentSession for a turn a person
// stopped whose disk is deliberately not kept (an editor is open on its
// sandbox, which Stop must not end): the same transaction that settles the turn
// records on it that its disk was lost and why, so no read sees the settled turn
// without the reason and no failed second write leaves it unsaid. No image is
// begun. ErrNotFound, as for FinalizeAgentSession, when the session does not
// run turn any more, in which case nothing is recorded.
func (s *PGStore) FinalizeAgentSessionNotRetaining(ctx context.Context, id string, turn int, headSHA, deliveryNote, reason string) (AgentSession, TerminalTurnFact, error) {
	var out AgentSession
	var fact TerminalTurnFact
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		if out, fact, err = finalizeAgentSessionTx(ctx, tx, id, turn, "completed", headSHA, deliveryNote, ""); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE agent_session_turns SET retention = $4, retention_reason = $3, retention_cause = $5
			WHERE session_id = $1 AND turn = $2 AND interrupted AND retention = ''`, id, turn, reason, TurnRetentionLost, TurnRetentionCauseStopped)
		return err
	})
	if err != nil {
		return AgentSession{}, TerminalTurnFact{}, classify("agent session", err)
	}
	return out, fact, nil
}

// RecordAgentSessionTurnCheckout records what a turn left undelivered in its
// checkout, as its sandbox reported it when the turn ended (w10/m491). It is
// written before the turn settles, so every reader that decides from it (the
// next message, the idle close) sees it.
func (s *PGStore) RecordAgentSessionTurnCheckout(ctx context.Context, sessionID string, turn int, c TurnCheckout) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns SET checkout_dirty = $3, unpushed_commits = $4
		WHERE session_id = $1 AND turn = $2`, sessionID, turn, c.Dirty, c.UnpushedCommits)
	return err
}

// BeginAgentSessionRetention begins keeping the disk of a settled turn whose
// checkout holds undelivered work (ADR047 D12, w10/m491): the turn failed, the
// idle grace is closing its sandbox, or the next message is replacing it. It
// inserts the saving row, the claim on pausing sandboxID, only while the
// session still holds that sandbox, is not archived, and either is settled on
// turn (the Completer's close), is resuming from it (an editor's start that
// found it closing, BeginAgentSessionEditorStart) or has just begun turn+1 (a
// message replacing it, which blanked the session's sandbox id and recorded
// sandboxID as the dispatch's previous sandbox; that turn may have been ended
// since, before it started), and not when a live row exists; and records on the
// turn the cause and the checkout that decided it, with its retention reset for
// the save to answer. A turn whose kept disk already continued into a sandbox
// is kept again only from the editor sandbox that booted from it (w6/m564): the
// disk it spent holds the turn's work. nil when nothing was begun.
func (s *PGStore) BeginAgentSessionRetention(ctx context.Context, sessionID string, turn int, sandboxID, cause string, c TurnCheckout, in NewAgentRetainedImage) (*AgentRetainedImage, error) {
	var retained *AgentRetainedImage
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := scanAgentRetainedImage(tx.QueryRow(ctx, `
			INSERT INTO agent_session_retained_images (id, session_id, workspace_id, turn, base_image, save_deadline)
			SELECT $1, s.id, s.workspace_id, t.turn, $5, $6
			FROM agent_sessions s
			JOIN agent_session_turns t ON t.session_id = s.id AND t.turn = $3
			WHERE s.id = $2 AND $4 <> '' AND s.archived_at IS NULL
			  AND (t.retention IN ('', 'lost') OR (t.retention = 'continued' AND s.editor_sandbox_id = $4))
			  AND ((s.turns = $3 AND s.phase IN ('completed', 'failed') AND s.sandbox_id = $4)
			    OR (s.turns = $3 AND s.phase = 'resuming' AND s.sandbox_id = '' AND s.editor_sandbox_id = $4)
			    OR (s.turns = $3 + 1 AND (s.phase = 'redispatching' OR `+endedWhileStartingSQL+`) AND EXISTS (
			          SELECT 1 FROM agent_session_dispatches d
			          WHERE d.session_id = s.id AND d.turn = s.turns AND d.previous_sandbox_id = $4)))
			ON CONFLICT (session_id) WHERE state <> 'released' DO NOTHING
			RETURNING `+agentRetainedImageColumns,
			in.ID, sessionID, turn, sandboxID, in.BaseImage, in.SaveDeadline))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		retained = &row
		_, err = tx.Exec(ctx, `UPDATE agent_session_turns
			SET retention = '', retention_reason = '', retained_until = NULL,
			    retention_cause = $3, checkout_dirty = $4, unpushed_commits = $5
			WHERE session_id = $1 AND turn = $2`, sessionID, turn, cause, c.Dirty, c.UnpushedCommits)
		return err
	})
	if err != nil {
		return nil, classify("agent session retained image", err)
	}
	return retained, nil
}

// LoseAgentSessionTurnRetention records on a settled turn that its
// undelivered work was not kept, with the cause, the reason and, when known,
// the checkout at stake, for a loss no image was begun for (an editor open on
// a sandbox a message replaced, a failed turn's sandbox already gone). A turn
// whose retention is already decided keeps it.
func (s *PGStore) LoseAgentSessionTurnRetention(ctx context.Context, sessionID string, turn int, cause, reason string, c *TurnCheckout) error {
	var dirty *bool
	var unpushed *int
	if c != nil {
		dirty, unpushed = &c.Dirty, &c.UnpushedCommits
	}
	_, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns
		SET retention = $3, retention_reason = $4, retention_cause = $5,
		    checkout_dirty = coalesce($6, checkout_dirty), unpushed_commits = coalesce($7, unpushed_commits)
		WHERE session_id = $1 AND turn = $2 AND retention = ''`, sessionID, turn, TurnRetentionLost, reason, cause, dirty, unpushed)
	return err
}

// ReserveAgentSessionRetainedImage records a saving image's size before it is
// copied, under the workspace's storage lock that imports and repository
// environment builds take too, refused with *SandboxStorageLimitError when the
// workspace's retained images would pass limitBytes (ADR047 D6). ErrNotFound
// when the retention is no longer saving: it was released meanwhile.
func (s *PGStore) ReserveAgentSessionRetainedImage(ctx context.Context, workspaceID, id string, sizeBytes, limitBytes int64) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockSandboxStorage(ctx, tx, workspaceID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, sandboxStorageBytesSQL, workspaceID).Scan(&used); err != nil {
			return err
		}
		if used+sizeBytes > limitBytes {
			return &SandboxStorageLimitError{UsedBytes: used}
		}
		tag, err := tx.Exec(ctx, `UPDATE agent_session_retained_images SET size_bytes = $3
			WHERE id = $1 AND workspace_id = $2 AND state = 'saving'`, id, workspaceID, sizeBytes)
		if err == nil && tag.RowsAffected() == 0 {
			return fmt.Errorf("agent session retained image: %w", ErrNotFound)
		}
		return err
	})
}

// KeepAgentSessionRetainedImage settles a saving retention with the image it
// copied, kept until `until`, and records on the turn that its disk is kept. A
// repeat for the same image changes nothing and says the same, so a call whose
// answer was lost can be made again. false when the retention was released
// while the copy ran, and the image it just wrote is then named by nothing.
func (s *PGStore) KeepAgentSessionRetainedImage(ctx context.Context, id, digest string, until time.Time) (bool, error) {
	kept := false
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var sessionID string
		var turn int
		err := tx.QueryRow(ctx, `UPDATE agent_session_retained_images
			SET state = 'kept', image_digest = $2, retained_until = $3
			WHERE id = $1 AND state = 'saving'
			RETURNING session_id, turn`, id, digest, until).Scan(&sessionID, &turn)
		if errors.Is(err, pgx.ErrNoRows) {
			return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_session_retained_images
				WHERE id = $1 AND state IN ('kept', 'in_use') AND image_digest = $2)`, id, digest).Scan(&kept)
		}
		if err != nil {
			return err
		}
		kept = true
		_, err = tx.Exec(ctx, `UPDATE agent_session_turns SET retention = $4, retained_until = $3, retention_reason = ''
			WHERE session_id = $1 AND turn = $2`, sessionID, turn, until, TurnRetentionKept)
		return err
	})
	return kept, err
}

// AgentSessionRetainedImage is the session's live retained image: saving,
// kept or in use. ErrNotFound when it has none.
func (s *PGStore) AgentSessionRetainedImage(ctx context.Context, sessionID string) (AgentRetainedImage, error) {
	row, err := scanAgentRetainedImage(s.Pool.QueryRow(ctx, `SELECT `+agentRetainedImageColumns+`
		FROM agent_session_retained_images WHERE session_id = $1 AND state <> 'released'`, sessionID))
	if err != nil {
		return AgentRetainedImage{}, classify("agent session retained image", err)
	}
	return row, nil
}

// AgentSessionRetainedImages lists every retained image handle of the session,
// whatever its state: the Delete verb removes each from the registry before
// the session row, which owns the handles, goes.
func (s *PGStore) AgentSessionRetainedImages(ctx context.Context, sessionID string) ([]AgentRetainedImage, error) {
	rows, err := collectWith(scanAgentRetainedImage)(s.Pool.Query(ctx, `SELECT `+agentRetainedImageColumns+`
		FROM agent_session_retained_images WHERE session_id = $1 ORDER BY created_at`, sessionID))
	if err != nil {
		return nil, fmt.Errorf("list agent session retained images: %w", err)
	}
	return rows, nil
}

// whileBegunLast runs fn while begun, a session as the begin of a turn or of an
// editor's start returned it, is the last thing the session began, and holds the
// next begin back until fn is committed. ErrNotFound, and nothing done, when
// another has begun since: the session's retained image is that one's.
func (s *PGStore) whileBegunLast(ctx context.Context, begun AgentSession, fn func(tx pgx.Tx) error) error {
	return classify("agent session retained image", s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM agent_sessions
			WHERE id = $1 AND turns = $2 AND editor_starts = $3 FOR UPDATE`, begun.ID, begun.Turns, begun.EditorStarts).Scan(new(string)); err != nil {
			return err
		}
		return fn(tx)
	}))
}

// ClaimAgentSessionRetainedImage takes the session's image for begun
// (whileBegunLast), which will boot from it: kept, or still held by an earlier
// start that is over, and not past its time at now, which is decided in this
// one statement, so an expiry and a claim cannot both win. The claim lasts
// lease; an unfinished one is let go by the sweep. ErrNotFound when there is
// nothing to take.
func (s *PGStore) ClaimAgentSessionRetainedImage(ctx context.Context, begun AgentSession, now time.Time, lease time.Duration) (row AgentRetainedImage, err error) {
	err = s.whileBegunLast(ctx, begun, func(tx pgx.Tx) error {
		row, err = scanAgentRetainedImage(tx.QueryRow(ctx, `
			UPDATE agent_session_retained_images
			SET state = 'in_use', claimed_until = $2::timestamptz + make_interval(secs => $3)
			WHERE session_id = $1 AND state IN ('kept', 'in_use') AND retained_until > $2
			RETURNING `+agentRetainedImageColumns, begun.ID, now, lease.Seconds()))
		return err
	})
	return row, err
}

// UnclaimAgentSessionRetainedImage lets go of the claim of begun, which did not
// use the image, so a later message can: it is kept until its time, and at
// least until atLeast. A claim already released, by a cancel or the sweep,
// stays released. ErrNotFound as for whileBegunLast.
func (s *PGStore) UnclaimAgentSessionRetainedImage(ctx context.Context, begun AgentSession, id string, atLeast time.Time) error {
	return s.whileBegunLast(ctx, begun, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			WITH kept AS (
			  UPDATE agent_session_retained_images
			  SET state = 'kept', claimed_until = NULL, retained_until = greatest(retained_until, $2)
			  WHERE id = $1 AND state = 'in_use'
			  RETURNING session_id, turn, retained_until
			)
			UPDATE agent_session_turns t SET retained_until = k.retained_until
			FROM kept k WHERE t.session_id = k.session_id AND t.turn = k.turn`, id, atLeast)
		return err
	})
}

// RefuseAgentSessionRetainedImage releases the image begun claimed and cannot
// use, for reason. ErrNotFound as for whileBegunLast.
func (s *PGStore) RefuseAgentSessionRetainedImage(ctx context.Context, begun AgentSession, id, reason string, now time.Time) error {
	return s.whileBegunLast(ctx, begun, func(tx pgx.Tx) error {
		return releaseRetainedImagesTx(ctx, tx, `id = $1`, reason, now, id)
	})
}

// FinishAgentSessionRetainedImages settles a session's retained images once
// begun has its sandbox: the one the sandbox booted from (used, nil for a turn
// that started fresh) is released as continued, and every other live one as
// superseded, since a turn has since changed the session's disk and an older
// image would carry it back. Their turns record the outcome. The used one's
// turn reads continued also when the claim lapsed before this, and the clock
// let the image go or released it: its work is in begun's sandbox. ErrNotFound
// as for whileBegunLast.
func (s *PGStore) FinishAgentSessionRetainedImages(ctx context.Context, begun AgentSession, used *AgentRetainedImage, now time.Time) error {
	return s.whileBegunLast(ctx, begun, func(tx pgx.Tx) error {
		if used != nil {
			if err := releaseRetainedImagesTx(ctx, tx, `id = $1 AND session_id = $2`, RetainedReleaseContinued, now, used.ID, begun.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE agent_session_turns SET retention = $3, retention_reason = ''
				WHERE session_id = $1 AND turn = $2 AND retention = $4 AND retention_reason = $5`,
				begun.ID, used.Turn, TurnRetentionContinued, TurnRetentionLost, RetainedReleaseExpired); err != nil {
				return err
			}
		}
		return releaseRetainedImagesTx(ctx, tx, `session_id = $1`, RetainedReleaseSuperseded, now, begun.ID)
	})
}

// ReleaseAgentSessionRetainedImage releases one live retained image, whatever
// its state, for reason. false when it was already released or is gone.
func (s *PGStore) ReleaseAgentSessionRetainedImage(ctx context.Context, id, reason string, now time.Time) (bool, error) {
	released := false
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		n, err := releaseRetainedImagesCount(ctx, tx, `id = $1`, reason, now, id)
		released = n > 0
		return err
	})
	return released, err
}

// ReleaseAgentSessionRetainedImages releases the session's live retained
// image for reason: the Delete verb's, which then deletes the image itself
// before it removes the session row that would take the handle with it.
func (s *PGStore) ReleaseAgentSessionRetainedImages(ctx context.Context, sessionID, reason string, now time.Time) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		return releaseRetainedImagesTx(ctx, tx, `session_id = $1`, reason, now, sessionID)
	})
}

// releaseRetainedImagesTx releases the live retained images matching where,
// whose own placeholders are $1 to $len(args), and records the outcome on
// their turns: continued for a continuation, undecided again for a save that
// left the disk in its sandbox, lost, with the reason, for every other. A turn that already continued stays so.
func releaseRetainedImagesTx(ctx context.Context, tx pgx.Tx, where, reason string, now time.Time, args ...any) error {
	_, err := releaseRetainedImagesCount(ctx, tx, where, reason, now, args...)
	return err
}

// releaseRetainedImagesCount is releaseRetainedImagesTx reporting how many
// images it released.
func releaseRetainedImagesCount(ctx context.Context, tx pgx.Tx, where, reason string, now time.Time, args ...any) (int64, error) {
	outcome, lostReason := TurnRetentionLost, reason
	switch reason {
	case RetainedReleaseContinued:
		outcome, lostReason = TurnRetentionContinued, ""
	case RetainedReleaseHeld:
		outcome, lostReason = "", ""
	}
	n := len(args)
	sql := fmt.Sprintf(`
		WITH released AS (
		  UPDATE agent_session_retained_images
		  SET state = 'released', released_at = $%d, release_reason = $%d, claimed_until = NULL
		  WHERE (%s) AND state <> 'released'
		  RETURNING session_id, turn
		), turns AS (
		  UPDATE agent_session_turns t SET retention = $%d, retention_reason = $%d
		  FROM released r
		  WHERE t.session_id = r.session_id AND t.turn = r.turn AND t.retention <> 'continued'
		)
		SELECT count(*) FROM released`, n+1, n+2, where, n+3, n+4)
	var count int64
	if err := tx.QueryRow(ctx, sql, append(args, now, reason, outcome, lostReason)...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// ExpireAgentSessionRetainedImages applies the clock to the retained images:
// a kept one past its time is released as expired, a saving one past its
// deadline (its Completer is gone) as abandoned, and a claim whose dispatch
// never finished is let go. A message that waits for a sandbox machine keeps
// its claim past the lease for as long as its session waits: that wait has a
// bound of its own, and one whose replica stopped is resumed or abandoned by
// dispatch recovery. It reports how many images it released.
func (s *PGStore) ExpireAgentSessionRetainedImages(ctx context.Context, now time.Time) (int64, error) {
	var released int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE agent_session_retained_images i
			SET state = 'kept', claimed_until = NULL
			WHERE state = 'in_use' AND claimed_until <= $1 AND NOT EXISTS (
			  SELECT 1 FROM agent_sessions s
			  WHERE s.id = i.session_id AND s.phase = 'redispatching' AND s.sandbox_wait_since IS NOT NULL)`, now); err != nil {
			return err
		}
		for _, r := range []struct{ where, reason string }{
			{`state = 'kept' AND retained_until <= $1`, RetainedReleaseExpired},
			{`state = 'saving' AND save_deadline <= $1`, RetainedReleaseAbandoned},
		} {
			// $1 is now in the where; the shared placeholders follow it.
			n, err := releaseRetainedImagesCount(ctx, tx, r.where, r.reason, now, now)
			if err != nil {
				return err
			}
			released += n
		}
		return nil
	})
	return released, err
}

// RetainedImagePurge paces the deletion of released images from the registry.
type RetainedImagePurge struct {
	// Backoff is the wait after a claim, doubled per earlier attempt up to
	// MaxBackoff: the next claim of an image whose delete failed.
	Backoff    time.Duration
	MaxBackoff time.Duration
	Limit      int
	// SessionID, when set, claims only that session's images.
	SessionID string
}

// ClaimAgentSessionRetainedImagePurges claims released images whose delete is
// due and defers each one's next attempt, so one replica deletes each and a
// failed delete backs off.
func (s *PGStore) ClaimAgentSessionRetainedImagePurges(ctx context.Context, now time.Time, p RetainedImagePurge) ([]AgentRetainedImage, error) {
	rows, err := collectWith(scanAgentRetainedImage)(s.Pool.Query(ctx, `
		UPDATE agent_session_retained_images
		SET purge_attempts = purge_attempts + 1,
		    purge_after = $1::timestamptz + least(make_interval(secs => $2) * power(2, purge_attempts), make_interval(secs => $3))
		WHERE id IN (SELECT id FROM agent_session_retained_images
		             WHERE state = 'released' AND (purge_after IS NULL OR purge_after <= $1)
		               AND ($5 = '' OR session_id = $5)
		             ORDER BY released_at LIMIT $4 FOR UPDATE SKIP LOCKED)
		RETURNING `+agentRetainedImageColumns,
		now, p.Backoff.Seconds(), p.MaxBackoff.Seconds(), p.Limit, p.SessionID))
	if err != nil {
		return nil, fmt.Errorf("claim agent session retained image purges: %w", err)
	}
	return rows, nil
}

// DeleteAgentSessionRetainedImage removes a released image's handle once the
// registry no longer holds the image.
func (s *PGStore) DeleteAgentSessionRetainedImage(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM agent_session_retained_images WHERE id = $1 AND state = 'released'`, id)
	return err
}

// AgentRetainedImageIDs lists every retained image of a workspace whose handle
// exists, for the workspace delete to remove from the registry before its rows
// cascade away.
func (s *PGStore) AgentRetainedImageIDs(ctx context.Context, workspaceID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM agent_session_retained_images WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// AgentSessionsSavingRetainedImage reports which of the sessions have a
// retention being saved, so the idle reaper leaves their sandboxes alone.
func (s *PGStore) AgentSessionsSavingRetainedImage(ctx context.Context, sessionIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `SELECT session_id FROM agent_session_retained_images
		WHERE state = 'saving' AND session_id = ANY($1)`, sessionIDs)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// SetAgentSessionTurnStartNote records the sentence a turn adds to its
// delivery note when it finishes: it started from a fresh sandbox although
// the stopped turn's disk was kept.
func (s *PGStore) SetAgentSessionTurnStartNote(ctx context.Context, sessionID string, turn int, note string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns SET start_note = $3 WHERE session_id = $1 AND turn = $2`, sessionID, turn, storable(note))
	return err
}
