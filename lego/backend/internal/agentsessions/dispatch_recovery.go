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

package agentsessions

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

const interruptedDispatchReason = "Sandbox provisioning was interrupted before it could be recorded. Send the prompt again to retry."

func (s *Service) abandonDispatch(ctx context.Context, row store.AgentSession, turn int, failure store.AgentSessionFailure) {
	d := store.AgentDispatch{SessionID: row.ID, WorkspaceID: row.WorkspaceID, Turn: turn}
	fact, err := s.Store.AbandonAgentDispatch(ctx, d, time.Now(), failure)
	if err != nil {
		log.Printf("agent-session dispatch: failure persistence failed (session=%s turn=%d): %v", row.ID, turn, err)
		return
	}
	s.Metrics.observeDispatchFailed(fact)
	if err := s.Sandbox.CleanupAgentDispatches(ctx, []store.AgentDispatch{d}); err != nil {
		log.Printf("agent-session dispatch: cleanup deferred (session=%s turn=%d): %v", row.ID, turn, err)
	}
}

// Recovery follows normal completion and spends at most ten seconds per tick.
// Successful tombstones are revisited hourly; failures rotate after a minute.
// A dispatch that waited for a sandbox machine when its replica stopped is
// resumed here instead of abandoned (w10/022).
func (c *Completer) recoverDispatches(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	due, err := c.Store.ListAgentDispatchesDue(ctx, c.now())
	if err != nil {
		log.Printf("agent-session dispatch recovery: list: %v", err)
		return
	}
	groups := make(map[string][]store.AgentDispatch)
	for _, d := range due {
		if ctx.Err() != nil {
			return
		}
		if d.Waiting && !d.SessionDeleted && c.Waits != nil && c.Waits.resumeWait(ctx, d) {
			continue
		}
		if c.holdInterrupted(ctx, d) {
			continue
		}
		fact, err := c.Store.AbandonAgentDispatch(ctx, d, c.now(), store.AgentSessionFailure{Reason: interruptedDispatchReason})
		if err != nil {
			continue
		}
		c.Metrics.observeDispatchFailed(fact)
		// Rotate before remote I/O so an unavailable workspace cannot starve others.
		if err := c.Store.DeferAgentDispatchCleanup(ctx, d, c.now().Add(time.Minute)); err != nil {
			continue
		}
		groups[d.WorkspaceID] = append(groups[d.WorkspaceID], d)
	}
	for workspace, dispatches := range groups {
		if ctx.Err() != nil {
			return
		}
		if err := c.Sandbox.CleanupAgentDispatches(ctx, dispatches); err != nil {
			log.Printf("agent-session dispatch recovery: cleanup failed (workspace=%s): %v", workspace, err)
			continue
		}
		for _, d := range dispatches {
			if err := c.Store.DeferAgentDispatchCleanup(ctx, d, c.now().Add(time.Hour)); err != nil {
				log.Printf("agent-session dispatch recovery: schedule cleanup: %v", err)
			}
		}
	}
}

// holdInterrupted keeps the previous turn's sandbox of a dispatch whose
// replica stopped while it was saving that sandbox's disk: abandoning the
// dispatch would end the only copy of the work. A disk that was saved needs no
// sandbox, and the next message starts from it. While the database does not
// answer which of the two it is, the dispatch stays as it is for the next tick.
func (c *Completer) holdInterrupted(ctx context.Context, d store.AgentDispatch) bool {
	if !c.Retention.retains() || d.PreviousSandboxID == "" || d.SessionDeleted || d.Turn < 2 {
		return false
	}
	undecided := func(err error) bool {
		log.Printf("agent-session dispatch recovery: decide whether to hold the previous sandbox failed (session=%s turn=%d): %v", d.SessionID, d.Turn, err)
		return true
	}
	if _, err := c.Retention.Store.AgentSessionRetainedImage(ctx, d.SessionID); err == nil {
		return false
	} else if !errors.Is(err, store.ErrNotFound) {
		return undecided(err)
	}
	prev, found, err := c.currentTurn(ctx, store.AgentSession{ID: d.SessionID, Turns: d.Turn - 1})
	if err != nil {
		return undecided(err)
	}
	if !found {
		return false
	}
	if checkout, known := prev.Checkout(); !known || !checkout.Undelivered() {
		return false
	}
	fact, err := c.Store.HoldAgentSessionSandbox(ctx, d.SessionID, d.Turn, d.PreviousSandboxID, heldSandboxFailure, c.now())
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		return undecided(err)
	}
	c.Metrics.observeDispatchFailed(fact)
	return true
}
