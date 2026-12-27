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
	"sort"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
)

// TranscriptItemMerge is one Completer harvest of a turn: the items folded
// from the driver log (agenttranscript.Coalescer), ascending by index.
type TranscriptItemMerge struct {
	Turn  int
	Items []AgentSessionTranscriptPart
	// Quota is the session's cumulative transcript byte cap.
	Quota int64
}

// TranscriptMergeResult reports what one harvest merge wrote.
type TranscriptMergeResult struct {
	Inserted, Upgraded int
	QuotaReached       bool
}

type transcriptRowInfo struct {
	state int16
	bytes int64
}

// MergeAgentSessionTranscriptItems idempotently merges a harvested turn under
// the session's append lock: it inserts every missing item index and replaces a
// partial item the live tee stored at disconnect with its complete copy (a
// delete + insert under a fresh seq, so seq-keyset pollers see the upgrade).
// Every write is charged against Quota cumulatively; the first item that would
// exceed it stops the merge (QuotaReached).
//
// bex-api only: the gateway's database role may INSERT, never UPDATE or
// DELETE, transcript rows.
func (s *PGStore) MergeAgentSessionTranscriptItems(ctx context.Context, sessionID string, m TranscriptItemMerge) (TranscriptMergeResult, error) {
	var res TranscriptMergeResult
	if len(m.Items) == 0 {
		return res, nil
	}
	items := append([]AgentSessionTranscriptPart(nil), m.Items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].PartIndex < items[j].PartIndex })
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		res = TranscriptMergeResult{}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, sessionID); err != nil {
			return err
		}
		var total, seq int64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(sum(octet_length(part)), 0), COALESCE(max(seq), -1)
			FROM agent_session_transcripts WHERE session_id=$1`, sessionID).Scan(&total, &seq); err != nil {
			return err
		}
		existing, err := turnRowInfo(ctx, tx, sessionID, m.Turn)
		if err != nil {
			return err
		}
		fullOutputs := toolOutputWriter{tx: tx, sessionID: sessionID}
		for _, it := range items {
			if err := fullOutputs.insert(ctx, m.Turn, it.FullOutputs); err != nil {
				return err
			}
			row, upgrade := existing[it.PartIndex]
			if upgrade && (row.state != transcriptRowPartialItem || it.Partial) {
				continue
			}
			part := storable(string(it.Part))
			size := int64(len(part))
			if upgrade {
				if total-row.bytes+size > m.Quota {
					res.QuotaReached = true
					return nil
				}
				// The complete copy takes a NEW seq (the partial row is deleted),
				// so a poll client already past the partial's seq still receives
				// it; it keeps (turn, part_index), so ordered replay is unchanged
				// and pollers merge it over the partial by that identity.
				if _, err := tx.Exec(ctx, `
					DELETE FROM agent_session_transcripts
					WHERE session_id=$1 AND turn=$2 AND part_index=$3`,
					sessionID, m.Turn, it.PartIndex); err != nil {
					return err
				}
				total -= row.bytes
			}
			if total+size > m.Quota {
				res.QuotaReached = true
				return nil
			}
			it.Item = true
			if _, err := tx.Exec(ctx, `
				INSERT INTO agent_session_transcripts (session_id, seq, turn, part_index, part, item_state)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				sessionID, seq+1, m.Turn, it.PartIndex, part, transcriptRowState(it)); err != nil {
				return err
			}
			seq++
			total += size
			if upgrade {
				res.Upgraded++
			} else {
				res.Inserted++
			}
		}
		return nil
	})
	return res, classify("agent session transcript", err)
}

// MaxAgentSessionToolOutputBytes caps the full tool outputs one session
// stores out of line (agent_session_tool_outputs, w10/m18). It is separate from
// the inline transcript quota (MaxAgentSessionTranscriptBytes): the inline
// transcript is what every replay pays for, the full copies only a click. A
// copy that would exceed it is not stored; its item keeps the inline head and
// tail, and the read answers not-found.
const MaxAgentSessionToolOutputBytes = 64 << 20

// toolOutputWriter idempotently stores clipped outputs' complete texts for one
// session, inside a transaction that holds the session's append lock (every
// caller takes pg_advisory_xact_lock first). The gateway role may only INSERT
// (and SELECT), so a repeat write is ON CONFLICT DO NOTHING. The per-session
// cap reads the session's stored bytes once, on the first output, and then
// counts the writer's own inserts: the lock rules out any other writer, so
// this equals re-summing before every insert.
type toolOutputWriter struct {
	tx        pgx.Tx
	sessionID string
	used      int64
	loaded    bool
}

func (w *toolOutputWriter) insert(ctx context.Context, turn int, outputs []agenttranscript.FullOutput) error {
	for _, f := range outputs {
		f.Text = storable(f.Text)
		if !w.loaded {
			if err := w.tx.QueryRow(ctx, `
				SELECT COALESCE(sum(octet_length(output)), 0) FROM agent_session_tool_outputs WHERE session_id = $1`,
				w.sessionID).Scan(&w.used); err != nil {
				return err
			}
			w.loaded = true
		}
		size := int64(len(f.Text))
		if w.used+size > MaxAgentSessionToolOutputBytes {
			continue // over the session cap: the item keeps only its inline head + tail
		}
		tag, err := w.tx.Exec(ctx, `
			INSERT INTO agent_session_tool_outputs (session_id, turn, tool_call_id, field, output)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (session_id, turn, tool_call_id, field) DO NOTHING`,
			w.sessionID, turn, f.ToolCallID, f.Field, f.Text)
		if err != nil {
			return err
		}
		w.used += size * tag.RowsAffected()
	}
	return nil
}

// AgentSessionToolOutputs returns the stored full outputs of one tool call in
// one turn, by field ("output", "errorText", "terminal:<id>"). An empty map
// means no full copy was kept (an output under the inline cap, one clipped
// before w10/m18, or one over the session cap).
func (s *PGStore) AgentSessionToolOutputs(ctx context.Context, sessionID string, turn int, toolCallID string) (map[string]string, error) {
	if !textBindable(sessionID) || !textBindable(toolCallID) {
		return map[string]string{}, nil // no such tool call, as for any unknown id (w4/518)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT field, output FROM agent_session_tool_outputs
		WHERE session_id = $1 AND turn = $2 AND tool_call_id = $3`, sessionID, turn, toolCallID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var field, output string
		if err := rows.Scan(&field, &output); err != nil {
			return nil, err
		}
		out[field] = output
	}
	return out, rows.Err()
}

func turnRowInfo(ctx context.Context, tx pgx.Tx, sessionID string, turn int) (map[int64]transcriptRowInfo, error) {
	rows, err := tx.Query(ctx, `
		SELECT part_index, item_state, octet_length(part)
		FROM agent_session_transcripts WHERE session_id=$1 AND turn=$2`, sessionID, turn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]transcriptRowInfo{}
	for rows.Next() {
		var index int64
		var row transcriptRowInfo
		if err := rows.Scan(&index, &row.state, &row.bytes); err != nil {
			return nil, err
		}
		out[index] = row
	}
	return out, rows.Err()
}
