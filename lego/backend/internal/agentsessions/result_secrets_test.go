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
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// ADR098 D6: a structured result is stored with [redacted:NAME] where it held
// a session secret's value, so the row, every read and the turn webhook carry
// the same copy the transcript shows.

var notesSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"notes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"by":    map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		"token": map[string]any{"type": "string", "pattern": "^org-"},
	},
}

// secretResultSession is a running session on bex-co/example whose turn asks
// for a notesSchema result. In scopedSessionFixture it is given ORG_TOKEN
// (workspace scope) and REPO_TOKEN (repo scope) without naming them.
func secretResultSession(t *testing.T, svc *Service, st *fakeStore, in CreateRequest) string {
	t.Helper()
	in.OutputSchema, in.OutputRequired = notesSchema, yes()
	view, err := svc.Create(caller("alice"), in)
	if err != nil {
		t.Fatal(err)
	}
	setSession(st, view.ID, func(r *store.AgentSession) { r.SandboxID, r.Turns, r.Phase = "sbx-live", 1, PhaseRunning })
	return view.ID
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func assertNoValue(t *testing.T, where, body string, values ...string) {
	t.Helper()
	for _, v := range values {
		if strings.Contains(body, v) || strings.Contains(body, b64(v)) {
			t.Fatalf("%s carries a secret value or its base64: %s", where, body)
		}
	}
}

// secretResultSessionInput names ONLY_NAMED and gives TEST_TOKEN inline,
// beside the scoped ORG_TOKEN and REPO_TOKEN scopedSessionFixture applies.
func secretResultSessionInput() CreateRequest {
	in := createInput()
	in.SecretNames = []string{"ONLY_NAMED"}
	in.Secrets = []SecretInput{{Name: "TEST_TOKEN", Value: inlineValue}}
	return in
}

// secretResult holds each value secretResultSessionInput's session is given,
// two of them base64-encoded, and OTHER_REPO's, which is scoped to another
// repository: the session never had it. redactedSecretResult is its stored
// and read copy.
var (
	secretResult = map[string]any{
		"notes": []any{"org-value", b64("repo-value"), "named: named-value", inlineValue + " and " + b64(inlineValue), "other-value"},
		"by":    map[string]any{"org-value": "workspace"},
	}
	secretResultValues   = []string{"org-value", "repo-value", "named-value", inlineValue}
	redactedSecretResult = `{"by":{"[redacted:ORG_TOKEN]":"workspace"},"notes":["[redacted:ORG_TOKEN]","[redacted:REPO_TOKEN]","named: [redacted:ONLY_NAMED]","[redacted:TEST_TOKEN] and [redacted:TEST_TOKEN]","other-value"]}`
)

// unredactedResultSession is a finished session whose turn holds result as
// stored before results were redacted: final, and not marked redacted.
func unredactedResultSession(t *testing.T, svc *Service, st *fakeStore, in CreateRequest, result string) string {
	t.Helper()
	id := secretResultSession(t, svc, st, in)
	setSession(st, id, func(r *store.AgentSession) { r.Phase = PhaseCompleted })
	row := st.turns[id][1]
	row.Result, row.ResultFinal, row.ResultRedacted = json.RawMessage(result), true, false
	st.turns[id][1] = row
	return id
}

func TestAResultIsStoredReadAndSentWithEachSessionSecretRedacted(t *testing.T) {
	t.Run("submitted", func(t *testing.T) {
		svc, st, _, keys, _ := scopedSessionFixture(t)
		id := secretResultSession(t, svc, st, secretResultSessionInput())
		if _, err := svc.SubmitResult(context.Background(), resultEnvelope(id, secretResult, true)); err != nil {
			t.Fatal(err)
		}
		row := st.turns[id][1]
		if got := mustJSON(jsonValue(row.Result)); got != redactedSecretResult || !row.ResultRedacted {
			t.Fatalf("stored result = %s redacted=%v, want %s marked redacted", got, row.ResultRedacted, redactedSecretResult)
		}
		assertNoValue(t, "the stored row", string(row.Result), secretResultValues...)

		// Stored redacted, it is read without a secret read.
		keys.err = errors.New("secret store down")
		setSession(st, id, func(r *store.AgentSession) { r.Phase = PhaseCompleted })
		assertResultOnEverySurface(t, svc, id, redactedSecretResult)
	})

	// A result stored before results were redacted reads redacted on each
	// surface, the first to read it, which writes the redacted copy back: the
	// next read reads no secret.
	plain := mustJSON(secretResult)
	for _, surface := range resultSurfaces {
		t.Run("stored unredacted, read first by "+surface.name, func(t *testing.T) {
			svc, st, _, keys, _ := scopedSessionFixture(t)
			id := unredactedResultSession(t, svc, st, secretResultSessionInput(), plain)
			if got := surface.read(t, svc, id); got != redactedSecretResult {
				t.Fatalf("first read = %s, want %s", got, redactedSecretResult)
			}
			row := st.turns[id][1]
			if got := mustJSON(jsonValue(row.Result)); got != redactedSecretResult || !row.ResultRedacted {
				t.Fatalf("after the first read the row holds %s redacted=%v, want the redacted copy marked", got, row.ResultRedacted)
			}
			keys.err = errors.New("secret store down")
			assertResultOnEverySurface(t, svc, id, redactedSecretResult)
		})
	}
}

// While the secrets cannot be read, a result stored unredacted reads null on
// every surface and stays as stored, so a later read still redacts it.
func TestAResultStoredUnredactedReadsNullWhileTheSecretsCannotBeRead(t *testing.T) {
	svc, st, _, keys, _ := scopedSessionFixture(t)
	plain := mustJSON(secretResult)
	id := unredactedResultSession(t, svc, st, secretResultSessionInput(), plain)
	keys.err = errors.New("secret store down")
	assertResultOnEverySurface(t, svc, id, "null")
	if row := st.turns[id][1]; string(row.Result) != plain || row.ResultRedacted {
		t.Fatalf("the row holds %s redacted=%v, want it as stored", row.Result, row.ResultRedacted)
	}
	keys.err = nil
	assertResultOnEverySurface(t, svc, id, redactedSecretResult)
}

// A session given no secret reads none for a result stored unredacted: with
// the secret store failing, the result reads as stored, and the row is marked
// so no later read looks again.
func TestAResultStoredUnredactedOfASessionWithoutSecretsReadsNoSecret(t *testing.T) {
	svc, st, _, keys := secretSessionFixture(t) // STRIPE_KEY exists but is explicit and not named
	plain := `{"notes":["` + stripeValue + `"]}`
	id := unredactedResultSession(t, svc, st, createInput(), plain)
	keys.err = errors.New("secret store down")
	assertResultOnEverySurface(t, svc, id, plain)
	if row := st.turns[id][1]; string(row.Result) != plain || !row.ResultRedacted {
		t.Fatalf("the row holds %s redacted=%v, want it as stored and marked", row.Result, row.ResultRedacted)
	}
}

// A secret the turn's dispatch applied is still in the sandbox after a
// rescope, and one that applies now counts even when the dispatch's record of
// what it applied was not written.
func TestAResultIsRedactedOfWhatTheTurnAppliedAndWhatAppliesNow(t *testing.T) {
	svc, st, _, _, scopes := scopedSessionFixture(t)
	id := secretResultSession(t, svc, st, createInput())
	scopes.put("tea-a", "ORG_TOKEN", store.AgentSecretScopeExplicit, "")
	setSession(st, id, func(r *store.AgentSession) {
		r.AppliedSecrets = []store.AppliedSecret{{Name: "ORG_TOKEN", Source: store.AgentSecretScopeWorkspace}}
	})
	if _, err := svc.SubmitResult(context.Background(), resultEnvelope(id, map[string]any{"notes": []any{"org-value", "repo-value"}}, true)); err != nil {
		t.Fatal(err)
	}
	if got, want := mustJSON(jsonValue(st.turns[id][1].Result)), `{"notes":["[redacted:ORG_TOKEN]","[redacted:REPO_TOKEN]"]}`; got != want {
		t.Fatalf("stored result = %s, want %s", got, want)
	}
}

func TestAResultIsNotStoredWhenTheSecretsCannotBeRead(t *testing.T) {
	for name, fail := range map[string]func(*fakeModelKeys, *fakeSecretScopes){
		"the secret store":  func(keys *fakeModelKeys, _ *fakeSecretScopes) { keys.err = errors.New("secret store down") },
		"the scope listing": func(_ *fakeModelKeys, scopes *fakeSecretScopes) { scopes.listErr = errors.New("postgres down") },
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _, keys, scopes := scopedSessionFixture(t)
			id := secretResultSession(t, svc, st, createInput())
			fail(keys, scopes)
			_, err := svc.SubmitResult(context.Background(), resultEnvelope(id, map[string]any{"notes": []any{"org-value"}}, true))
			if resultCode(err) != agentsession.ResultUnavailable {
				t.Fatalf("err = %v, want unavailable", err)
			}
			if result := st.turns[id][1].Result; result != nil {
				t.Fatalf("a result was stored without its secrets read: %s", result)
			}
		})
	}
}

// A session given no secret reads none: with the secret store failing, its
// result is still stored, exactly as submitted.
func TestAResultOfASessionWithoutSecretsReadsNoSecret(t *testing.T) {
	svc, st, _, keys := secretSessionFixture(t) // STRIPE_KEY exists but is explicit and not named
	id := secretResultSession(t, svc, st, createInput())
	keys.err = errors.New("secret store down")
	envelope := resultEnvelope(id, nil, true)
	envelope.Result = json.RawMessage(` {"notes" : ["` + stripeValue + `"]} `)
	if _, err := svc.SubmitResult(context.Background(), envelope); err != nil {
		t.Fatalf("err = %v, want the result stored without a secret read", err)
	}
	if got := string(st.turns[id][1].Result); got != string(envelope.Result) {
		t.Fatalf("stored %q, want the submission as it was sent", got)
	}
}

func TestARedactedResultMustStillMatchTheSchemaAndTheSizeLimit(t *testing.T) {
	svc, st, _, _, _ := scopedSessionFixture(t)
	id := secretResultSession(t, svc, st, createInput())

	// "org-value" matches ^org-; [redacted:ORG_TOKEN] does not.
	_, err := svc.SubmitResult(context.Background(), resultEnvelope(id, map[string]any{"token": "org-value"}, true))
	if resultCode(err) != agentsession.ResultSchemaMismatch || !strings.Contains(err.Error(), "/token") || !strings.Contains(err.Error(), "[redacted:NAME]") {
		t.Fatalf("err = %v, want schema_mismatch naming /token and the redaction", err)
	}
	assertNoValue(t, "the refusal", err.Error(), "org-value")

	// Each 12-byte `"org-value",` becomes 23 bytes: under the limit as
	// sent, over it redacted.
	notes := make([]any, agentsession.MaxResultBytes/14)
	for i := range notes {
		notes[i] = "org-value"
	}
	_, err = svc.SubmitResult(context.Background(), resultEnvelope(id, map[string]any{"notes": notes}, true))
	if resultCode(err) != agentsession.ResultTooLarge {
		t.Fatalf("err = %v, want too_large", err)
	}
	if result := st.turns[id][1].Result; result != nil {
		t.Fatalf("a refused result was stored: %.200s", result)
	}
}
