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
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// ADR047 D12: an Idempotency-Key is honored for every keyed send,
// whether its first attempt started a turn, queued, or was already dispatched.
// A client that lost the first answer and sent again never runs the message
// twice and never queues a duplicate.

func (e queueEnv) sendKeyed(t *testing.T, sessionID, prompt, key string) (View, error) {
	t.Helper()
	return e.svc.Steer(caller("alice"), SteerRequest{SessionID: sessionID, Prompt: prompt, IdempotencyKey: str(key)})
}

// The first attempt started the turn and its answer was lost: the retry gets
// the turn that started, not a queued duplicate that would run as a second turn.
func TestARetriedKeyedSendThatStartedATurnStartsNoSecond(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	first, err := e.sendKeyed(t, e.id, "go", "k-start")
	if err != nil || first.Queued != nil || first.Turns != 2 {
		t.Fatalf("the first send = %+v, %v; want a started turn 2", first, err)
	}
	retry, err := e.sendKeyed(t, e.id, "go", "k-start")
	if err != nil || retry.Queued != nil || retry.ID != e.id || retry.Turns != 2 {
		t.Fatalf("the retry = %+v, %v; want the turn the first send started (200, not a queued message)", retry, err)
	}
	if got := e.prompts(t, e.id); len(got) != 2 || len(e.pending(t)) != 0 {
		t.Fatalf("the retry changed something: turns %v, queued %v", got, e.pending(t))
	}

	// Long after: the turn settled, the session is idle and its queue empty,
	// where the old code would start the same message again. The workspace is
	// now at its live-sandbox limit, which a new send would run into: a replay
	// starts nothing, so it is not refused for it.
	e.settle(t, e.id)
	e.create(t, "")
	e.svc.MaxLiveSandboxes = 1
	late, err := e.sendKeyed(t, e.id, "go", "k-start")
	if err != nil || late.Queued != nil || late.Turns != 2 {
		t.Fatalf("a late retry = %+v, %v", late, err)
	}
	if got := e.prompts(t, e.id); len(got) != 2 || e.phase(t, e.id) != PhaseCompleted {
		t.Fatalf("a late retry started a turn: turns %v, phase %s", got, e.phase(t, e.id))
	}

	// The same key with another message is the existing refusal.
	if _, err := e.sendKeyed(t, e.id, "something else", "k-start"); !isCode(err, codeIdempotencyKeyReused) {
		t.Fatalf("a key reused for another message = %v, want %s", err, codeIdempotencyKeyReused)
	}
	if got := e.prompts(t, e.id); len(got) != 2 {
		t.Fatalf("a refused reuse started a turn: %v", got)
	}
	// The key covers the whole request, not only the prompt.
	if _, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "go", IdempotencyKey: str("k-start"),
		SessionSecretsInput: SessionSecretsInput{SecretNames: []string{"OTHER"}}}); !isCode(err, codeIdempotencyKeyReused) {
		t.Fatalf("a key reused for the same prompt with other secrets = %v", err)
	}
}

// ADR047 D12, w34-routine/374: a direct send's inline secrets are part of what
// its key covers, by name: added, dropped or renamed they are another message,
// and no value reaches the digest.
func TestAKeyedSendCoversItsInlineSecretNames(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	send := func(key string, secrets ...SecretInput) (View, error) {
		return e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "deploy", IdempotencyKey: str(key),
			SessionSecretsInput: SessionSecretsInput{Secrets: secrets}})
	}
	if first, err := send("k-inline", SecretInput{Name: "A", Value: "v1"}); err != nil || first.Queued != nil || first.Turns != 2 {
		t.Fatalf("the first send = %+v, %v; want a started turn 2", first, err)
	}
	for _, value := range []string{"v1", "rotated"} {
		if retry, err := send("k-inline", SecretInput{Name: "A", Value: value}); err != nil || retry.Queued != nil || retry.Turns != 2 {
			t.Fatalf("the retry = %+v, %v; want the turn the first send started", retry, err)
		}
	}
	for name, secrets := range map[string][]SecretInput{
		"dropped": nil,
		"renamed": {{Name: "B", Value: "v1"}},
		"added":   {{Name: "A", Value: "v1"}, {Name: "B", Value: "v2"}},
	} {
		if _, err := send("k-inline", secrets...); !isCode(err, codeIdempotencyKeyReused) {
			t.Fatalf("a key reused with an inline secret %s = %v, want %s", name, err, codeIdempotencyKeyReused)
		}
	}

	// A message queued without secrets is not the answer to one that has some.
	if queued, err := send("k-queued"); err != nil || queued.Queued == nil {
		t.Fatalf("a send behind the running turn = %+v, %v; want it queued", queued, err)
	}
	if _, err := send("k-queued", SecretInput{Name: "A", Value: "v1"}); !isCode(err, codeIdempotencyKeyReused) {
		t.Fatalf("a queued message's key reused with an inline secret = %v, want %s", err, codeIdempotencyKeyReused)
	}
	if turns, queued := e.prompts(t, e.id), e.pending(t); len(turns) != 2 || len(queued) != 1 {
		t.Fatalf("the refused reuses changed something: turns %v, queued %v", turns, queued)
	}
}

// A retry that says the same thing another way is the same message: padding
// around the prompt and the model, the order of egressAllowlist and
// secretNames, and outputRequired's default spelled out.
func TestAKeyedSendIgnoresHowTheSameRequestIsSpelled(t *testing.T) {
	e := newQueueEnv(t)
	request := func() SteerRequest {
		return SteerRequest{SessionID: e.id, Prompt: "report", IdempotencyKey: str("k-spelled"),
			Model: "gpt-5", EgressAllowlist: []string{"b.example.com", "a.example.com"}, OutputSchema: map[string]any{"type": "object"},
			SessionSecretsInput: SessionSecretsInput{SecretNames: []string{"TWO", "ONE"}}}
	}
	first, err := e.svc.Steer(caller("alice"), request())
	if err != nil || first.Queued == nil {
		t.Fatalf("the first send = %+v, %v; want it queued", first, err)
	}
	yes, no := true, false
	same := request()
	same.Prompt, same.Model = "  report\n", " gpt-5 "
	same.EgressAllowlist, same.SecretNames, same.OutputRequired = []string{"a.example.com", "b.example.com"}, []string{"ONE", "TWO"}, &yes
	retry, err := e.svc.Steer(caller("alice"), same)
	if err != nil || retry.Queued == nil || retry.Queued.ID != first.Queued.ID {
		t.Fatalf("the same request spelled another way = %+v, %v; want message %s", retry.Queued, err, first.Queued.ID)
	}
	optional := request()
	optional.OutputRequired = &no
	if _, err := e.svc.Steer(caller("alice"), optional); !isCode(err, codeIdempotencyKeyReused) {
		t.Fatalf("a key reused with an optional output = %v, want %s", err, codeIdempotencyKeyReused)
	}
	if got := e.pending(t); len(got) != 1 {
		t.Fatalf("the retries queued a duplicate: %v", got)
	}
}

// The digest a keyed send records is a stored format, as a create's is
// (TestCreateKeepsItsStoredDigests has the rule for editing a text). Each is
// read back from what Steer stored, after its validation.
func TestAKeyedSendKeepsItsStoredDigest(t *testing.T) {
	enableMetaRoute(t)
	e := newQueueEnv(t)
	muse, _ := agentsession.LookupAgentProfile("muse")
	in := e.input("")
	in.AgentConfig = museInput().AgentConfig
	fixed, err := e.svc.Create(caller("alice"), in)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		req  SteerRequest
		text string
	}{
		"only a prompt":             {SteerRequest{SessionID: e.id, Prompt: "report"}, `{"p":"report","r":{}}`},
		"a fixed model spelled out": {SteerRequest{SessionID: fixed.ID, Prompt: "report", Model: muse.Model}, `{"p":"report","r":{"model":"` + muse.Model + `"}}`},
	} {
		tc.req.IdempotencyKey = str("k-stored")
		if _, err := e.svc.Steer(caller("alice"), tc.req); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sent, err := e.pg.FindKeyedAgentSessionSend(context.Background(), tc.req.SessionID, "k-stored")
		if want := storedDigest(tc.text); err != nil || sent.RequestHash != want {
			t.Errorf("%s: Steer recorded digest %s, %v; want %s, that of %s", name, sent.RequestHash, err, want, tc.text)
		}
	}
}

// The first attempt queued, was dispatched and the queue drained: the retry
// returns the delivered message and starts nothing.
func TestARetriedKeyedSendThatQueuedReturnsItsMessageInEveryState(t *testing.T) {
	e := newQueueEnv(t)
	e.send(t, "alice", "ahead of it")
	queued, err := e.sendKeyed(t, e.id, "later", "k-queued")
	if err != nil || queued.Queued == nil || queued.Queued.Position != 2 {
		t.Fatalf("the first send = %+v, %v", queued.Queued, err)
	}
	// Pending: the same message, with its place, and nothing queued twice.
	again, err := e.sendKeyed(t, e.id, "later", "k-queued")
	if err != nil || again.Queued == nil || again.Queued.ID != queued.Queued.ID || again.Queued.State != QueuedPending || again.Queued.Position != 2 {
		t.Fatalf("a retry while queued = %+v, %v; want the same message at place 2", again.Queued, err)
	}
	if got := e.pending(t); len(got) != 2 {
		t.Fatalf("the retry queued a duplicate: %v", got)
	}

	// Dispatched: both messages run, one turn each, and the queue drains.
	d := e.dispatcher()
	for range 2 {
		e.settle(t, e.id)
		if err := d.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	e.settle(t, e.id)
	if got := e.prompts(t, e.id); len(got) != 3 || len(e.pending(t)) != 0 {
		t.Fatalf("after the queue drained: turns %v, queued %v", got, e.pending(t))
	}
	delivered, err := e.sendKeyed(t, e.id, "later", "k-queued")
	if err != nil || delivered.Queued == nil || delivered.Queued.ID != queued.Queued.ID ||
		delivered.Queued.State != QueuedDispatched || delivered.Queued.Turn != 3 {
		t.Fatalf("a retry after delivery = %+v, %v; want the dispatched message of turn 3", delivered.Queued, err)
	}
	if got := e.prompts(t, e.id); len(got) != 3 || e.phase(t, e.id) != PhaseCompleted {
		t.Fatalf("a retry after delivery started a turn: %v phase %s", got, e.phase(t, e.id))
	}
	if _, err := e.sendKeyed(t, e.id, "other", "k-queued"); !isCode(err, codeIdempotencyKeyReused) {
		t.Fatalf("a delivered message's key reused for another message = %v", err)
	}
}

// Keys are per session: the same key starts one turn on each of two sessions,
// and each retry finds its own.
func TestAnIdempotencyKeyBelongsToItsSession(t *testing.T) {
	e := newQueueEnv(t)
	other := e.create(t, "").ID
	e.settle(t, e.id)
	e.settle(t, other)
	for _, id := range []string{e.id, other} {
		view, err := e.sendKeyed(t, id, "same words", "shared-key")
		if err != nil || view.Queued != nil || view.Turns != 2 {
			t.Fatalf("session %s: first send = %+v, %v; want a started turn 2", id, view, err)
		}
		if retry, err := e.sendKeyed(t, id, "same words", "shared-key"); err != nil || retry.Queued != nil || retry.Turns != 2 {
			t.Fatalf("session %s: retry = %+v, %v", id, retry, err)
		}
		if got := e.prompts(t, id); len(got) != 2 {
			t.Fatalf("session %s: turns = %v", id, got)
		}
	}
}

// A send with no key is never a replay: the same message sent twice is two
// messages, as before.
func TestAKeylessSendIsNeverReplayed(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	first, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "again"})
	second, err2 := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "again"})
	if err != nil || err2 != nil || first.Queued != nil || second.Queued == nil || second.Queued.Position != 1 {
		t.Fatalf("keyless sends = %+v / %+v, %v %v; want a start, then a queued message", first.Queued, second.Queued, err, err2)
	}
}

// Retries racing the first attempt (a client that timed out and sent again
// while the first was still running) start one turn between them and queue
// nothing: every attempt is answered, with the turn or its replay.
func TestRacingRetriesOfAKeyedSendStartOneTurn(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	const senders = 8
	views := make([]View, senders)
	errs := make([]error, senders)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			views[i], errs[i] = e.sendKeyed(t, e.id, "race", "k-race")
		}()
	}
	close(start)
	wg.Wait()
	for i := range senders {
		if errs[i] != nil || views[i].Queued != nil || views[i].Turns != 2 {
			t.Fatalf("attempt %d = %+v, %v; want the started turn 2 and no queued message", i, views[i], errs[i])
		}
	}
	if got := e.prompts(t, e.id); len(got) != 2 || len(e.pending(t)) != 0 {
		t.Fatalf("racing retries left turns %v and queued %v", got, e.pending(t))
	}
}

// A send that queues records its key with the queued row, before dispatch
// validates the egress allowlist it carries: an allowlist no dispatch can
// ever accept (a scheme, an IP literal, a repeat, padding) was queued, burned
// the key, and only failed when the dispatcher reached it — where a direct
// send of the same request is refused before anything is recorded. Pure
// validation of the request's own fields answers at send time, as the
// attachments, secrets, skills and output schema already do, so a refused
// send queues nothing and its corrected retry under the same key still sends.
func TestAKeyedQueuedSendWithAnInvalidEgressAllowlistIsRefusedAndBurnsNoKey(t *testing.T) {
	e := newQueueEnv(t)
	invalid := map[string][]string{
		"a scheme and path":      {"https://docs.example.com/guide"},
		"an IP literal":          {"10.0.0.1"},
		"a repeated destination": {"docs.example.com", "docs.example.com"},
		"a padded destination":   {" docs.example.com "},
		"an empty destination":   {""},
		"a single-label name":    {"localhost"},
	}
	var firstKey string
	cell := 0
	for name, egress := range invalid {
		key := fmt.Sprintf("k-egress-%d", cell)
		cell++
		if firstKey == "" {
			firstKey = key
		}
		_, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "reach the docs",
			IdempotencyKey: str(key), EgressAllowlist: egress})
		if !isCode(err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID") {
			t.Fatalf("a queued send with %s = %v, want the egress refusal at send time", name, err)
		}
	}
	if got := e.pending(t); len(got) != 0 {
		t.Fatalf("the refused sends queued messages: %v", got)
	}
	// The corrected retry under a refused send's key queues as first sends do:
	// the refusal recorded no key for it to conflict with.
	view, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "reach the docs",
		IdempotencyKey: str(firstKey), EgressAllowlist: []string{"docs.example.com"}})
	if err != nil || view.Queued == nil {
		t.Fatalf("the corrected retry = %+v, %v; want it queued", view.Queued, err)
	}
	if got := e.pending(t); len(got) != 1 || got[0] != "reach the docs" {
		t.Fatalf("queue = %v, want the one corrected message", got)
	}
	if got := e.prompts(t, e.id); len(got) != 1 {
		t.Fatalf("the refused sends started turns: %v", got)
	}
}

// The census behind the cell above: every pure field a steer carries is
// judged in validateSteerRequest, before the queueing write and its key —
// prompt, idempotency key, attachment ids, secret names, skills, output
// schema and egress allowlist. A send behind a running turn that fails any
// of them is refused at send time, queues nothing, and its corrected retry
// under the same key queues as a first send. A new pure field joins this
// table with its refusal, or the send path has grown a field judged only
// at dispatch.
func TestASteerThatQueuesJudgesEveryPureFieldBeforeRecordingItsKey(t *testing.T) {
	e := newQueueEnv(t)
	cells := []struct {
		name      string
		mutate    func(*SteerRequest)
		corrected func(*SteerRequest)
	}{
		{"a blank prompt", func(r *SteerRequest) { r.Prompt = "  " }, func(r *SteerRequest) { r.Prompt = "do the thing" }},
		{"an invalid key", func(r *SteerRequest) { r.IdempotencyKey = str("has space") }, func(r *SteerRequest) { r.IdempotencyKey = str("k-census-key") }},
		{"a malformed attachment id", func(r *SteerRequest) { r.AttachmentIDs = []string{"not-an-attachment"} }, func(r *SteerRequest) { r.AttachmentIDs = nil }},
		{"an invalid secret name", func(r *SteerRequest) { r.SecretNames = []string{"lower-name"} }, func(r *SteerRequest) { r.SecretNames = []string{"GOOD_NAME"} }},
		{"a duplicated skill", func(r *SteerRequest) {
			r.Skills = []SkillInvocation{{Name: "release"}, {Name: "release"}}
		}, func(r *SteerRequest) { r.Skills = nil }},
		{"an output schema with an outside ref", func(r *SteerRequest) {
			r.OutputSchema = map[string]any{"$ref": "https://example.com/schema.json"}
		}, func(r *SteerRequest) { r.OutputSchema = nil }},
	}
	queued := 0
	for i, cell := range cells {
		key := fmt.Sprintf("k-census-%d", i)
		req := SteerRequest{SessionID: e.id, Prompt: "do the thing", IdempotencyKey: str(key)}
		cell.mutate(&req)
		if _, err := e.svc.Steer(caller("alice"), req); err == nil {
			t.Fatalf("a queued send with %s was accepted, want a refusal at send time", cell.name)
		}
		if got := e.pending(t); len(got) != queued {
			t.Fatalf("a send with %s queued a message: %v", cell.name, got)
		}
		retry := SteerRequest{SessionID: e.id, Prompt: "do the thing", IdempotencyKey: str(key)}
		cell.corrected(&retry)
		view, err := e.svc.Steer(caller("alice"), retry)
		if err != nil || view.Queued == nil {
			t.Fatalf("the corrected retry after %s = %+v, %v; want it queued", cell.name, view.Queued, err)
		}
		queued++
		if got := e.pending(t); len(got) != queued {
			t.Fatalf("after the corrected retry for %s: queue = %v, want %d messages", cell.name, got, queued)
		}
	}
	if got := e.prompts(t, e.id); len(got) != 1 {
		t.Fatalf("the refused sends started turns: %v", got)
	}
}
