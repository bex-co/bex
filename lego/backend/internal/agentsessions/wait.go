package agentsessions

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// wait_agent_sessions bounds (ADR094 D6). 25 s stays under bex-api's 30 s HTTP
// write timeout and the ~60 s tool-call timeout of common MCP clients; the
// caller calls again when timedOut is true.
const (
	maxWaitIDs         = agentsession.MaxSpawnWaitChildren
	maxWaitSeconds     = agentsession.MaxSpawnWaitSeconds
	defaultWaitSeconds = agentsession.MaxSpawnWaitSeconds
	defaultWaitPoll    = 2 * time.Second
	// waitAnswerMargin is what a wait leaves of its request to read the settled
	// sessions' outcomes and answer.
	waitAnswerMargin = time.Second
	waitUntilAny     = "any"
	waitUntilAll     = "all"
)

// WaitRequest is wait_agent_sessions' input.
type WaitRequest struct {
	IDs            []string `json:"ids" jsonschema:"the agent sessions to wait for (ags-…), 1 to 20"`
	Until          string   `json:"until,omitempty" jsonschema:"all (the default) returns when every session has settled, any when the first one has"`
	TimeoutSeconds *int     `json:"timeoutSeconds,omitempty" jsonschema:"the longest to wait, 1 to 25 seconds; default 25"`
}

// WaitSession is one waited-on session's id, state and outcome.
type WaitSession struct {
	ID      string   `json:"id"`
	State   string   `json:"state"`
	Outcome *Outcome `json:"outcome,omitempty"`
}

// WaitResult is what a wait returns: every requested session's current summary,
// which of them have settled (state other than working), and whether the wait
// ended on its deadline.
type WaitResult struct {
	Sessions []WaitSession `json:"sessions"`
	Settled  []string      `json:"settled"`
	TimedOut bool          `json:"timedOut"`
}

// stateBus fans the pod's single LISTEN connection out to waiters. A waiter
// subscribes to a channel that is poked on any session phase change; it then
// re-reads only its own sessions, so the payload needs no routing table.
type stateBus struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

func (b *stateBus) subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[chan struct{}]struct{}{}
	}
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs, ch)
		b.mu.Unlock()
	}
}

func (b *stateBus) poke() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- struct{}{}:
		default: // a wake-up is already pending
		}
	}
}

// bus starts the pod's one state listener on first use.
func (s *Service) bus() *stateBus {
	s.busOnce.Do(func() {
		s.stateBus = &stateBus{}
		if listener, ok := s.Store.(interface {
			ListenAgentSessionStates(ctx context.Context, fn func(id string)) error
		}); ok {
			go func() {
				_ = listener.ListenAgentSessionStates(context.Background(), func(string) { s.stateBus.poke() })
			}()
		}
	})
	return s.stateBus
}

func (s *Service) waitPoll() time.Duration {
	if s.WaitPoll > 0 {
		return s.WaitPoll
	}
	return defaultWaitPoll
}

// Wait blocks until the named sessions settle (until=all, default) or any of
// them does (until=any), or the deadline passes. It reads once up front, so an
// already-settled set returns immediately, then re-reads on every phase-change
// notification and on a slow timer that also covers a missed notification.
// progress, when non-nil, is called with a summary line on each change.
func (s *Service) Wait(ctx context.Context, req WaitRequest, progress func(line string)) (WaitResult, error) {
	// Authorize before judging the request, so an unauthorized caller is
	// refused, not told how to shape it: each named session as every by-id
	// verb authorizes it, before its id is validated (w34-routine/232), or the
	// workspace when none is named. Past maxWaitIDs the count is refused.
	if len(req.IDs) == 0 {
		if err := s.Authorize(ctx, core.RelCanOperate); err != nil {
			return WaitResult{}, err
		}
	}
	for _, id := range req.IDs[:min(len(req.IDs), maxWaitIDs)] {
		if _, _, err := s.authorizeSession(ctx, core.RelCanOperate, id); err != nil {
			return WaitResult{}, err
		}
	}
	ids, until, timeout, err := normalizeWait(req)
	if err != nil {
		return WaitResult{}, err
	}
	// Authorize and validate every id before blocking: a bad id fails fast.
	rows, err := s.waitSnapshot(ctx, ids)
	if err != nil {
		return WaitResult{}, err
	}
	// The gates and reads above spent some of the request. The wait gives that
	// up, so it still answers timedOut before the request runs out of time
	// (core.MCPCallBudget).
	if ends, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(ends)-waitAnswerMargin)
	}
	wake, unsubscribe := s.bus().subscribe()
	defer unsubscribe()

	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(s.waitPoll())
	defer tick.Stop()

	lastLine := ""
	for {
		result := waitResult(ids, rows)
		if progress != nil {
			if line := progressLine(result); line != lastLine {
				lastLine = line
				progress(line)
			}
		}
		if waitDone(result, until) {
			s.attachOutcomeDetail(ctx, result.Sessions, rows)
			return result, nil
		}
		select {
		case <-ctx.Done():
			return WaitResult{}, ctx.Err()
		case <-deadline.C:
			result.TimedOut = true
			s.attachOutcomeDetail(ctx, result.Sessions, rows)
			return result, nil
		case <-wake:
		case <-tick.C:
		}
		if rows, err = s.waitSnapshot(ctx, ids); err != nil {
			return WaitResult{}, err
		}
	}
}

func normalizeWait(req WaitRequest) (ids []string, until string, timeout time.Duration, err error) {
	if len(req.IDs) == 0 || len(req.IDs) > maxWaitIDs {
		return nil, "", 0, core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "ids must name 1-20 agent sessions", map[string]any{"field": "ids"})
	}
	for _, id := range req.IDs {
		if err := validateSessionID(id); err != nil {
			return nil, "", 0, err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	switch until = req.Until; until {
	case "":
		until = waitUntilAll
	case waitUntilAny, waitUntilAll:
	default:
		return nil, "", 0, core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", "until must be any or all", map[string]any{"field": "until"})
	}
	secs := defaultWaitSeconds
	if req.TimeoutSeconds != nil {
		secs = *req.TimeoutSeconds
	}
	if secs < 1 || secs > maxWaitSeconds {
		return nil, "", 0, core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID", fmt.Sprintf("timeoutSeconds must be 1-%d", maxWaitSeconds), map[string]any{"field": "timeoutSeconds"})
	}
	return ids, until, time.Duration(secs) * time.Second, nil
}

// waitSnapshot reads each session once, authorized per id (can_operate, as Get).
func (s *Service) waitSnapshot(ctx context.Context, ids []string) (map[string]store.AgentSession, error) {
	if !s.enabled() {
		return nil, core.ErrAgentSessionsUnavailable
	}
	rows := make(map[string]store.AgentSession, len(ids))
	for _, id := range ids {
		row, loaded, err := s.authorizeSession(ctx, core.RelCanOperate, id)
		if err != nil {
			return nil, err
		}
		if !loaded {
			row, err = s.Store.GetAgentSession(ctx, id)
			if err != nil {
				return nil, mapStoreError(id, err)
			}
		}
		rows[id] = row
	}
	return rows, nil
}

func waitResult(ids []string, rows map[string]store.AgentSession) WaitResult {
	out := WaitResult{Sessions: make([]WaitSession, 0, len(ids)), Settled: []string{}}
	for _, id := range ids {
		o := outcomeOf(rows[id])
		out.Sessions = append(out.Sessions, WaitSession{ID: id, State: o.State, Outcome: o})
		if o.State != StateWorking {
			out.Settled = append(out.Settled, id)
		}
	}
	return out
}

func waitDone(r WaitResult, until string) bool {
	if until == waitUntilAny {
		return len(r.Settled) > 0
	}
	return len(r.Settled) == len(r.Sessions)
}

func progressLine(r WaitResult) string {
	return fmt.Sprintf("%d of %d agent sessions settled", len(r.Settled), len(r.Sessions))
}

// attachOutcomeDetail fills the final-answer summary, shared files and result for
// settled sessions; the per-poll reads skip them so waiting costs no extra reads.
func (s *Service) attachOutcomeDetail(ctx context.Context, sessions []WaitSession, rows map[string]store.AgentSession) {
	for i := range sessions {
		if sessions[i].State == StateWorking {
			continue
		}
		s.fillOutcome(ctx, rows[sessions[i].ID], sessions[i].Outcome)
	}
}

func (s *Service) registerWaitMCP(server *mcp.Server) {
	mcputil.AddTool(server, &mcp.Tool{
		Name:  "wait_agent_sessions",
		Title: "Wait for agent sessions",
		Description: "Block until cloud coding-agent sessions settle, instead of polling get_agent_session in a loop. " +
			"ids: 1-20 sessions. until: all (default) returns when every session has left state working, any when the first does. " +
			"timeoutSeconds: 1-25 (default 25). Returns each session's id, state and outcome, the ids that settled, and timedOut. " +
			"When timedOut is true the sessions are still working: call again.",
		InputSchema: mcputil.InputSchema[WaitRequest](),
		Annotations: mcputil.ReadOnlyAnnotations(),
	}, func(ctx context.Context, req *mcp.CallToolRequest, in WaitRequest) (*mcp.CallToolResult, WaitResult, error) {
		var progress func(string)
		if req != nil && req.Params != nil && req.Session != nil {
			if token := req.Params.GetProgressToken(); token != nil {
				n := 0.0
				progress = func(line string) {
					n++
					_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Message: line, Progress: n})
				}
			}
		}
		out, err := s.Wait(ctx, in, progress)
		return nil, out, err
	})
}
