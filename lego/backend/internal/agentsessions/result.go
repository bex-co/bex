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
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// withOutputEnv adds a structured-output turn's contract to the driver env
// (ADR094 D5): the Pod-bound result URL, the schema the driver checks a result
// against before it posts, and whether the turn must end with a final one. A
// free-form turn adds nothing, so its sandbox has no submit_result tool.
func (s *Service) withOutputEnv(env map[string]string, record store.AgentSession, output store.AgentTurnOutput) map[string]string {
	if len(output.Schema) == 0 {
		return env
	}
	url, err := agentsession.ResultURL(s.gitProxyURL(), store.SandboxNamespace(record.WorkspaceID), record.ID)
	if err != nil {
		// Without the URL the agent cannot submit; a required result then fails
		// the turn STRUCTURED_OUTPUT_MISSING instead of hanging it.
		log.Printf("agent-session dispatch: result URL invalid (session=%s): %v", record.ID, err)
		return env
	}
	env["BEX_AGENT_RESULT_URL"] = url
	env["BEX_AGENT_OUTPUT_SCHEMA"] = string(output.Schema)
	env["BEX_AGENT_OUTPUT_REQUIRED"] = "0"
	if output.Required {
		env["BEX_AGENT_OUTPUT_REQUIRED"] = "1"
	}
	return env
}

// SubmitResult stores a result the agent submitted for its turn's outputSchema
// (ADR094 D5). The gateway has already bound the request to a Pod carrying the
// session's labels and signed the envelope, so there is no caller identity to
// authorize. The session row is re-read and the Pod held to the same
// current-sandbox rule as every other gateway verb, then the result is checked
// against the schema stored on the turn: the driver's own check is a courtesy
// to the agent, this one is the authority. The last valid submission wins.
func (s *Service) SubmitResult(ctx context.Context, envelope agentsession.ResultEnvelope) (agentsession.ResultResponse, error) {
	record, err := s.Store.GetAgentSession(ctx, envelope.SessionID)
	if err != nil || !agentsession.CurrentSandboxCaller(record, envelope.Workspace, envelope.PodName, envelope.PodUID) {
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultForbidden, "this session is not running a sandbox")
	}
	turns, err := s.Store.AgentSessionTurns(ctx, record.ID)
	if err != nil {
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultUnavailable, "the turn could not be read")
	}
	var schema []byte
	for _, turn := range turns {
		if turn.Turn == record.Turns {
			schema = turn.OutputSchema
		}
	}
	if len(schema) == 0 {
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultNotExpected, "this turn has no outputSchema")
	}
	if problems := checkResult(schema, envelope.Result); len(problems) > 0 {
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultSchemaMismatch, strings.Join(problems, "; "))
	}
	result, err := s.redactResult(ctx, record, schema, envelope.Result)
	if err != nil {
		return agentsession.ResultResponse{}, err
	}
	stored, err := s.Store.RecordAgentSessionResult(ctx, record.ID, record.Turns, result, envelope.Final)
	if err != nil {
		log.Printf("agent-session result: store failed (session=%s): %v", record.ID, err)
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultUnavailable, "the result could not be stored")
	}
	if !stored { // the turn ended between the check above and the write
		return agentsession.ResultResponse{}, agentsession.NewResultError(agentsession.ResultForbidden, "this session is no longer running this turn")
	}
	return agentsession.ResultResponse{Accepted: true, Final: envelope.Final}, nil
}

// redactResult replaces each session secret's value in a result with
// [redacted:NAME], as the driver does in the transcript (ADR098 D6), so that
// the stored row, every read and the turn webhook carry the same clean copy.
// A result with no value in it is kept as submitted. One that changed must
// still match the turn's schema and the size limit, or it is refused: the
// agent can then submit it without the value. When the values cannot be
// read, nothing is stored.
func (s *Service) redactResult(ctx context.Context, record store.AgentSession, schema, result json.RawMessage) (json.RawMessage, error) {
	out, changed, err := s.withoutSecrets(ctx, record, result)
	if err != nil {
		log.Printf("agent-session result: secrets unreadable (session=%s): %v", record.ID, err)
		return nil, agentsession.NewResultError(agentsession.ResultUnavailable, "the session's secrets could not be read")
	}
	if !changed {
		return result, nil
	}
	const replaced = "with each session secret's value replaced by [redacted:NAME], "
	if len(out) > agentsession.MaxResultBytes {
		return nil, agentsession.NewResultError(agentsession.ResultTooLarge, fmt.Sprintf(replaced+"the result is %d bytes", len(out)))
	}
	if problems := checkResult(schema, out); len(problems) > 0 {
		return nil, agentsession.NewResultError(agentsession.ResultSchemaMismatch, replaced+"the result no longer matches the output schema: "+strings.Join(problems, "; "))
	}
	return out, nil
}

// storedResult is a turn's stored result as every read answers it: with
// [redacted:NAME] where it holds a session secret's value (ADR098 D6).
// SubmitResult stores a result redacted, and the row says so. A result the
// row does not say so of is redacted here as SubmitResult redacts, then
// written back redacted and marked, so only its first read reads a secret; a
// session given no secret reads none. While the values cannot be read it
// answers nil, never the stored copy. The redacted copy is answered and kept
// even where it no longer matches the turn's outputSchema: it is what the
// agent submitted, less the values.
func (s *Service) storedResult(ctx context.Context, record store.AgentSession, turn int, result json.RawMessage, redacted bool) any {
	if len(result) == 0 || redacted {
		return jsonValue(result)
	}
	clean, _, err := s.withoutSecrets(ctx, record, result)
	if err != nil {
		log.Printf("agent-session result: secrets unreadable, result withheld (session=%s turn=%d): %v", record.ID, turn, err)
		return nil
	}
	if err := s.Store.RedactAgentSessionResult(ctx, record.ID, turn, result, clean); err != nil {
		// The read still answers the redacted copy; the next read tries again.
		log.Printf("agent-session result: write back redacted failed (session=%s turn=%d): %v", record.ID, turn, err)
	}
	return jsonValue(clean)
}

// withoutSecrets is result with each value of the session's secrets
// (resultSecrets) replaced by [redacted:NAME], and whether that changed it.
// Unchanged, it is result itself.
func (s *Service) withoutSecrets(ctx context.Context, record store.AgentSession, result json.RawMessage) (json.RawMessage, bool, error) {
	secrets, err := s.resultSecrets(ctx, record)
	if err != nil {
		return nil, false, err
	}
	redactor := newSecretRedactor(secrets)
	if len(redactor) == 0 {
		return result, false, nil
	}
	redacted, changed := redactor.redact(jsonValue(result))
	if !changed {
		return result, false, nil
	}
	out, _ := json.Marshal(redacted) // a value decoded from JSON always encodes
	return out, true, nil
}
