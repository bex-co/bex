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

	"github.com/jackc/pgx/v5"
)

// EditorSandbox reports whether the session's sandbox is the one Resume
// started, or kept, for a person's editor (w6/m564, ADR054 D8).
func (s AgentSession) EditorSandbox() bool {
	return s.SandboxID != "" && s.SandboxID == s.EditorSandboxID
}

// BeginAgentSessionEditorStart takes a completed or failed session to
// resuming, the phase it reads while Resume starts a sandbox for the editor of
// openedBy, a member. closing is the sandbox the session still names although it no longer
// runs, "" for none: the session stops naming it, and editor_sandbox_id holds
// it until it is ended (ClearAgentSessionSandbox) or the start settles without
// a sandbox, which gives it back. The row it returns names the start
// (AgentSession.EditorStarts). ErrNotFound when the session is no longer in
// that state: a turn began, a start already runs, its sandbox changed, or it
// was archived or canceled.
func (s *PGStore) BeginAgentSessionEditorStart(ctx context.Context, id, closing, openedBy string) (AgentSession, error) {
	return s.updateAgentSession(ctx, `
		UPDATE agent_sessions SET phase='resuming', status='resuming', sandbox_id='', editor_sandbox_id=$2, editor_opened_by=$3, editor_starts=editor_starts+1, updated_at=now()
		WHERE id=$1 AND phase IN ('completed','failed') AND sandbox_id=$2 AND archived_at IS NULL
		RETURNING `+agentSessionColumns, id, closing, openedBy)
}

// BindAgentSessionEditorSandbox records the sandbox the editor start numbered
// start made, on a session still resuming for it with none and not archived.
// ErrNotFound when it is not: a cancel, an archive or a settle came first,
// after which a later resume may have begun another start, and the caller ends
// the sandbox it made.
func (s *PGStore) BindAgentSessionEditorSandbox(ctx context.Context, id string, start int, sandboxID string) (AgentSession, error) {
	return s.updateAgentSession(ctx, `
		UPDATE agent_sessions SET sandbox_id=$3, editor_sandbox_id=$3, updated_at=now()
		WHERE id=$1 AND phase='resuming' AND editor_starts=$2 AND sandbox_id='' AND archived_at IS NULL
		RETURNING `+agentSessionColumns, id, start, sandboxID)
}

// settleEditorStartSQL returns resuming sessions to the terminal phase they were
// resumed from, keeping whatever sandbox they have: failed when one carries a
// failure reason (a completed turn records none), else completed. A start that
// bound none gives back the closing sandbox it began from, unless that one was
// ended, so work only it holds is still the session's to save. updated_at, the
// idle clock, starts now.
const settleEditorStartSQL = `
	UPDATE agent_sessions
	SET phase = CASE WHEN failure_reason <> '' THEN 'failed' ELSE 'completed' END,
	    status = CASE WHEN failure_reason <> '' THEN 'failed' ELSE 'completed' END,
	    sandbox_id = CASE WHEN sandbox_id = '' THEN editor_sandbox_id ELSE sandbox_id END,
	    updated_at = now()
	WHERE phase = 'resuming'`

// SettleAgentSessionEditorStart settles the editor start numbered start
// (settleEditorStartSQL). ErrNotFound when the session is not resuming for it
// any more: it was settled, and a later resume may have begun another since the
// caller read it.
func (s *PGStore) SettleAgentSessionEditorStart(ctx context.Context, id string, start int) (AgentSession, error) {
	return s.updateAgentSession(ctx, settleEditorStartSQL+` AND id=$1 AND editor_starts=$2 RETURNING `+agentSessionColumns, id, start)
}

// KeepAgentSessionSandboxForEditor marks a finished session's live sandbox as
// opened for the editor of openedBy, a member, and restarts its idle clock, the Resume of a session
// whose sandbox is still up. ErrNotFound when the session no longer has that
// sandbox in a completed or failed phase, or was archived.
func (s *PGStore) KeepAgentSessionSandboxForEditor(ctx context.Context, id, sandboxID, openedBy string) (AgentSession, error) {
	return s.updateAgentSession(ctx, `
		UPDATE agent_sessions SET editor_sandbox_id=sandbox_id, editor_opened_by=$3, updated_at=now()
		WHERE id=$1 AND sandbox_id=$2 AND sandbox_id <> '' AND phase IN ('completed','failed') AND archived_at IS NULL
		RETURNING `+agentSessionColumns, id, sandboxID, openedBy)
}

// EndMemberAgentEditors ends what members have open in the sandboxes of
// workspaceID's sessions, and returns the sessions whose editor sandbox was
// opened for one of them.
//
//   - Their open shells (an SSH login, a Terminal) count as ended from now, so
//     they admit no Git mint and hold no sandbox open. The gateway closes the
//     shells themselves at its next authorization check.
//   - An editor sandbox opened for them is nobody's (AgentSession.EditorOpenedBy).
//     The session keeps it, so its close still saves undelivered work, and a
//     colleague's Resume makes it theirs.
//   - A start still under way for them settles: one that has bound no sandbox
//     ends the one it makes.
func (s *PGStore) EndMemberAgentEditors(ctx context.Context, workspaceID string, members []string) ([]string, error) {
	var sessionIDs []string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE ssh_sessions l SET ended_at = now(), result = 'revoked'
			FROM agent_sessions s
			WHERE s.id = l.service_id AND s.workspace_id = $1 AND l.subject = ANY($2)
			  AND l.ended_at IS NULL AND l.transport IN ($3, $4)`,
			workspaceID, members, SSHTransportSSH, SSHTransportWebShell); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, settleEditorStartSQL+` AND workspace_id = $1 AND editor_opened_by = ANY($2)`, workspaceID, members); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			UPDATE agent_sessions SET editor_opened_by = ''
			WHERE workspace_id = $1 AND editor_opened_by = ANY($2)
			RETURNING id`, workspaceID, members)
		if err != nil {
			return err
		}
		sessionIDs, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return nil, classify("agent session", err)
	}
	return sessionIDs, nil
}

func (s *PGStore) updateAgentSession(ctx context.Context, sql string, args ...any) (AgentSession, error) {
	out, err := scanAgentSession(s.Pool.QueryRow(ctx, sql, args...))
	if err != nil {
		return AgentSession{}, classify("agent session", err)
	}
	return out, nil
}
