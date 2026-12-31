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

package sshgateway

import (
	"sync"
	"time"
)

// exchangeBudgetSweepInterval / exchangeBudgetIdleTTL keep an ExchangeBudget's
// key set bounded: agent sessions are short-lived (minutes to hours), so a key
// that has seen no request — charged or refused — for a day belongs to a gone
// session and is pruned.
const (
	exchangeBudgetSweepInterval = 30 * time.Minute
	exchangeBudgetIdleTTL       = 24 * time.Hour
)

// ExchangeBudget is one credential proxy's cumulative exchange counter (ADR068
// round-13 #8), charged before the credential mint. Sessions are keyed by the
// verified namespace+session pair, workspaces by the verified workspace. The
// model and git proxies each build their own, so their caps are independent. A
// cap <= 0 disables that dimension.
type ExchangeBudget struct {
	perSession, perWorkspace int

	mu        sync.Mutex
	entries   map[string]budgetEntry
	nextSweep time.Time
}

type budgetEntry struct {
	charged  int
	lastSeen time.Time
}

// NewExchangeBudget returns a budget capping each session at perSession and
// each workspace at perWorkspace exchanges.
func NewExchangeBudget(perSession, perWorkspace int) *ExchangeBudget {
	return &ExchangeBudget{
		perSession:   perSession,
		perWorkspace: perWorkspace,
		entries:      make(map[string]budgetEntry),
	}
}

// Charge counts one exchange against both caps in one lock: either both
// dimensions count it or neither does, and it names the dimension that
// refused — "session" when the session is at its cap (named first, as the
// proxies always charged it first), else "workspace" — or "" when admitted.
// A refusal spends no token in either dimension (#722, #725, #734: the
// gateways' request tokens, core.ReserveEach's whole-request refusal), so a
// session retrying against an exhausted workspace budget never burns its own
// budget on exchanges that mint nothing and never comes to name its own cap.
// A cap <= 0 disables that dimension. There are no split per-dimension
// charges: no caller can spend one dimension and refuse on the other.
func (b *ExchangeBudget) Charge(namespace, sessionID, workspace string) string {
	return b.chargeBoth(namespace, sessionID, workspace, time.Now())
}

// chargeBoth is Charge at a stated time, for tests. A refusal still marks
// the refusing key as seen (and, on a workspace refusal, the session's too,
// as the split charges did): an exhausted key that keeps getting requests
// (a runaway loop retrying its 429s) must stay exhausted, not age out of the
// idle sweep and come back with a fresh budget. Counters move only together.
func (b *ExchangeBudget) chargeBoth(namespace, sessionID, workspace string, now time.Time) string {
	if b.perSession <= 0 && b.perWorkspace <= 0 {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sweepIdle(now)
	sessionKey := "session|" + namespace + "|" + sessionID
	workspaceKey := "workspace|" + workspace
	session := b.entries[sessionKey]
	if b.perSession > 0 && session.charged >= b.perSession {
		session.lastSeen = now
		b.entries[sessionKey] = session
		return "session"
	}
	ws := b.entries[workspaceKey]
	if b.perWorkspace > 0 && ws.charged >= b.perWorkspace {
		ws.lastSeen = now
		b.entries[workspaceKey] = ws
		if b.perSession > 0 {
			session.lastSeen = now
			b.entries[sessionKey] = session
		}
		return "workspace"
	}
	if b.perSession > 0 {
		session.charged++
		session.lastSeen = now
		b.entries[sessionKey] = session
	}
	if b.perWorkspace > 0 {
		ws.charged++
		ws.lastSeen = now
		b.entries[workspaceKey] = ws
	}
	return ""
}

// sweepIdle drops keys unseen for exchangeBudgetIdleTTL, at most once per
// exchangeBudgetSweepInterval, so the map cannot become its own unbounded
// state. Sweeping inline means a budget owns no goroutine and is collected with
// its broker. Callers hold mu.
func (b *ExchangeBudget) sweepIdle(now time.Time) {
	if now.Before(b.nextSweep) {
		return
	}
	b.nextSweep = now.Add(exchangeBudgetSweepInterval)
	horizon := now.Add(-exchangeBudgetIdleTTL)
	for key, entry := range b.entries {
		if entry.lastSeen.Before(horizon) {
			delete(b.entries, key)
		}
	}
}
