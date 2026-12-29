package agentsessions

import (
	"context"
	"encoding/json"
	"log"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	// maxOutcomeSummaryChars bounds Outcome.Summary (ADR094 D7).
	maxOutcomeSummaryChars = 4000
	// outcomeTailItems bounds how many trailing items are scanned for the final
	// assistant text; a turn ends in text unless it ended mid tool call.
	outcomeTailItems      = 40
	outcomeTailBytesLimit = 1 << 20
)

// outcomeOf builds the outcome from the stored row alone (no transcript read).
func outcomeOf(record store.AgentSession) *Outcome {
	out := &Outcome{
		State:             stateOf(record.Phase),
		Steerable:         steerable(record),
		Turn:              record.Turns,
		DeliveryNote:      record.DeliveryNote,
		FailureReasonCode: record.FailureReasonCode,
	}
	if record.PRURL != "" {
		out.PullRequest = &PullRequest{URL: record.PRURL, Number: record.PRNumber, HeadSHA: record.HeadSHA, State: record.PRState}
	}
	return out
}

// fillOutcome adds what costs reads to an outcome built from the row alone: the
// latest completed turn's final assistant text (clipped head-and-tail) and the
// files the agent shared in it, and the current turn's final structured result.
// Each stays empty when there is nothing to report or a read fails: the outcome
// is a convenience, and the transcript, attachment list and turn rows stay the
// source of truth.
func (s *Service) fillOutcome(ctx context.Context, record store.AgentSession, out *Outcome) {
	turn := s.outcomeTurns(ctx, record, record.Turns)
	if !turn.ok {
		return
	}
	out.Cost = s.outcomeCost(ctx, record.ID)
	out.Result = turn.result
	if turn.latest >= 0 {
		out.Summary = s.outcomeSummary(ctx, record.ID, turn.latest)
		out.Files = s.outcomeFiles(ctx, record.ID, turn.latest)
	}
}

// Only these two values need to survive the read of the turn rows. Summary
// and files belong to the latest completed turn, the result to the current one.
type outcomeTurns struct {
	latest int
	result any
	ok     bool
}

// outcomeTurns reads them for record's session, whose row redacts a result
// stored unredacted (storedResult).
func (s *Service) outcomeTurns(ctx context.Context, record store.AgentSession, current int) outcomeTurns {
	latest, result, redacted, err := s.Store.AgentSessionOutcomeTurns(ctx, record.ID, current)
	if err != nil {
		log.Printf("agent-session outcome: read turns session=%s: %v", record.ID, err)
		return outcomeTurns{latest: -1}
	}
	return outcomeTurns{latest: latest, result: s.storedResult(ctx, record, current, result, redacted), ok: true}
}

// outcomeCost is what the session has cost so far (ADR094 D7, w9/m178): its
// platform-route model requests, to the micro-dollar from the same events
// ADR091 bills (ModelCost reads them to the cent), and its sandboxes, priced
// as the bill prices their rows: weighted compute before the agent switch,
// used CPU and allocated memory from it (w6/m566). Nil when it has neither,
// or when either read fails: a total missing one part would understate the
// bill while reading as authoritative.
func (s *Service) outcomeCost(ctx context.Context, sessionID string) *Cost {
	var model, requests int64
	if s.ModelCosts != nil {
		var err error
		requests, model, err = s.ModelCosts.AgentSessionModelTotals(ctx, sessionID)
		if err != nil {
			log.Printf("agent-session outcome: read model cost session=%s: %v", sessionID, err)
			return nil
		}
	}
	var compute int64
	if s.Compute != nil {
		usage, err := s.Compute.AgentSessionSandboxUsage(ctx, sessionID)
		if err != nil {
			log.Printf("agent-session outcome: read sandbox compute session=%s: %v", sessionID, err)
			return nil
		}
		compute = s.sheet().SandboxMicroUSD(usage)
	}
	if requests == 0 && compute == 0 {
		return nil
	}
	return &Cost{
		ModelUSD:   pricing.MicroUSDDecimal(model),
		ComputeUSD: pricing.MicroUSDDecimal(compute),
		TotalUSD:   pricing.MicroUSDDecimal(model + compute),
	}
}

func (s *Service) outcomeSummary(ctx context.Context, sessionID string, turn int) string {
	return agenttranscript.ClipHeadTail(s.finalText(ctx, sessionID, turn), maxOutcomeSummaryChars)
}

// finalText is a turn's final assistant text, unclipped: "" when the turn
// ended without text or the read fails.
func (s *Service) finalText(ctx context.Context, sessionID string, turn int) string {
	items, err := s.Store.AgentSessionTurnTail(ctx, sessionID, turn, outcomeTailBytesLimit, outcomeTailItems)
	if err != nil {
		log.Printf("agent-session outcome: read turn tail session=%s: %v", sessionID, err)
		return ""
	}
	for _, item := range items { // newest first
		var part struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(item.Part, &part) == nil && part.Type == "text" && part.Text != "" {
			return part.Text
		}
	}
	return ""
}

func (s *Service) outcomeFiles(ctx context.Context, sessionID string, turn int) []TurnAttachment {
	if s.AttachmentRows == nil {
		return nil
	}
	rows, err := s.AttachmentRows.ListAgentSessionAttachments(ctx, sessionID, store.AgentAttachmentListQuery{
		Direction: store.AgentAttachmentOutput, Turn: turn, Limit: store.MaxAgentSessionAttachments,
	})
	if err != nil {
		log.Printf("agent-session outcome: list shared files session=%s: %v", sessionID, err)
		return nil
	}
	files := make([]TurnAttachment, 0, len(rows))
	for _, a := range rows {
		files = append(files, TurnAttachment{ID: a.ID, Name: a.Name, MediaType: a.MediaType, Size: a.SizeBytes})
	}
	return files
}

// TurnOutcomes is the webhook worker's read of a turn event's outcome
// (webhooks.AgentSessionOutcomes). It is a separate type, not a Service verb:
// it acts for the platform delivering to a subscribed endpoint and has no
// caller identity to authorize, so it must stay out of the verb surface the
// transports and the authorization sweep enumerate.
type TurnOutcomes struct{ Service *Service }

// AgentSessionTurnOutcome is the payload of an agent_session_turn_* webhook
// (ADR094 D9): the session's state for the phase its turn ended in and the
// outcome the session read carries, without the summary (which can quote
// the repository and tool output) and the file list. It acts for the platform
// delivering to a subscribed endpoint, not for a caller, so it does no
// authorization. When the session has since moved on to another turn, only the
// state and turn are reported: the row's other fields belong to the newer
// turn. store.ErrNotFound when the session is gone.
func (o TurnOutcomes) AgentSessionTurnOutcome(ctx context.Context, sessionID string, turn int, phase string) (string, json.RawMessage, error) {
	s := o.Service
	record, err := s.Store.GetAgentSession(ctx, sessionID)
	if err != nil {
		return "", nil, err
	}
	state := stateOf(phase)
	out := &Outcome{State: state, Turn: turn}
	if record.Turns == turn {
		out = outcomeOf(record)
		out.State = state
		out.Steerable = steerable(record)
		s.fillOutcome(ctx, record, out)
		out.Summary, out.Files = "", nil
	}
	raw, err := json.Marshal(out)
	return state, raw, err
}

// AutomationFinalResponses is the automation email worker's read of a run's
// final agent response (ADR101 D7, Devin's include_final_response). Like
// TurnOutcomes it is a separate type, not a Service verb: the platform mails
// the automation's creator, and no caller asked.
type AutomationFinalResponses struct{ Service *Service }

// AutomationFinalResponse is the final assistant text of the latest completed
// turn of the session a's run started, unclipped: the text `bex agent get`
// shows as the outcome summary. It reads as a's creator, through the check a
// session read runs (agentsessions.Get), so a creator who can no longer read
// the session is refused (core.ErrForbidden) and a session outside a's
// workspace is not found. "" when the session left no text. Session secrets
// are already gone from it: the driver scrubs them before it publishes a part
// (ADR098 D6).
func (r AutomationFinalResponses) AutomationFinalResponse(ctx context.Context, a store.AgentAutomation, sessionID string) (string, error) {
	s := r.Service
	if a.CreatedBy == "" {
		return "", core.ErrForbidden
	}
	id, err := s.backgroundIdentity(ctx, a.CreatedBy)
	if err != nil {
		return "", err
	}
	if !s.enabled() {
		return "", core.ErrAgentSessionsUnavailable
	}
	// The named workspace makes the check refuse a session that is missing or
	// not a's, so the row need not be read again.
	ctx = core.WithWorkspace(core.WithIdentity(ctx, id), a.WorkspaceID)
	if err := s.authorizeSessionAs(ctx, "agentsessions.Get", core.RelCanOperate, sessionID); err != nil {
		return "", err
	}
	// No current turn: only the latest completed one is read, and no result,
	// so nothing but the id of the row is needed.
	turn := s.outcomeTurns(ctx, store.AgentSession{ID: sessionID}, -1)
	if turn.latest < 0 {
		return "", nil
	}
	return s.finalText(ctx, sessionID, turn.latest), nil
}
