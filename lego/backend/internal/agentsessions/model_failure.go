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
	"fmt"
	"net/http"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The failureReasonCode of a turn that ended because its model provider failed
// (w9/m1195), as Devin's typed cause for an upstream error. The driver names
// one with its sentence (lego/agent-image/driver/src/errors.ts);
// believedFailure decides whether it is recorded.
const (
	// FailureCodeModelProviderUnavailable is a provider's 5xx or no answer at
	// all; its failureCause is http_<status>.
	FailureCodeModelProviderUnavailable = "AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE"
	// FailureCodeModelRateLimited is a provider's 429; its failureCause is
	// failureCauseRateLimited.
	FailureCodeModelRateLimited = "AGENT_SESSION_MODEL_RATE_LIMITED"

	failureCauseRateLimited = "rate_limited"
)

// FailureCodeTurnLimitReached is the failureReasonCode of a turn that ended on
// one of its limits rather than on a fault (w36/040); its failureCause says
// which. The driver names both (lego/agent-image/driver/src/errors.ts), and
// failOverdueTurn for a turn whose driver did not end it.
const FailureCodeTurnLimitReached = "AGENT_SESSION_TURN_LIMIT_REACHED"

// failureCauseTurnTimeout is the limit a turn's ceiling (TurnTimeout) is.
const failureCauseTurnTimeout = "turn_timeout"

// turnLimitCauses are the failureCause values of FailureCodeTurnLimitReached:
// bex's own bounds (TurnTimeout, TurnIdleTimeout, ToolCallTimeout), the ACP stop
// reasons of a prompt that was cut short, then the model proxy's limits
// (w36/043, sshgateway/modelproxy).
var turnLimitCauses = []string{
	failureCauseTurnTimeout, "no_progress", "tool_call_timeout",
	"max_tokens", "max_turn_requests",
	"model_request_size", "model_concurrency", "session_model_requests", "workspace_model_requests",
}

// believedFailure is the code and cause to record for a failed turn. The
// status file is the sandbox's own word, so it alone sets only the codes that
// say how its own turn went: a failed clone, which cloneFailure has already
// taken, a setup failure (ADR109 D5) and a limit, whose cause is one of
// turnLimitCauses or none. A model-provider failure is recorded
// only when the model proxy saw the provider answer that way during the turn;
// any other code is dropped and the reason stands alone.
func (c *Completer) believedFailure(ctx context.Context, record store.AgentSession, report statusReport) (code, cause string, err error) {
	switch report.Code {
	case FailureCodeSetupFailed:
		return FailureCodeSetupFailed, "", nil
	case FailureCodeTurnLimitReached:
		if slices.Contains(turnLimitCauses, report.Cause) {
			cause = report.Cause
		}
		return FailureCodeTurnLimitReached, cause, nil
	case FailureCodeModelProviderUnavailable, FailureCodeModelRateLimited:
	default:
		return "", "", nil
	}
	seen, err := c.Store.AgentSessionModelFailures(ctx, record.ID, record.Turns)
	if err != nil {
		return "", "", err
	}
	if report.Code == FailureCodeModelRateLimited {
		if slices.Contains(seen, http.StatusTooManyRequests) {
			return report.Code, failureCauseRateLimited, nil
		}
		return "", "", nil
	}
	// The status the driver names, or the latest 5xx when its adapter named
	// none.
	for _, status := range slices.Backward(seen) {
		seenCause := fmt.Sprintf("http_%d", status)
		if status >= 500 && (report.Cause == "" || report.Cause == seenCause) {
			return report.Code, seenCause, nil
		}
	}
	return "", "", nil
}
