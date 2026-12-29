/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at
https://www.apache.org/licenses/LICENSE-2.0
*/

package agentsessions

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Class guard for the respelt-request-conflicts-on-its-key chain (#627,
// #648, #680, #682, #685, #690): each landed fix normalized one more
// spelling at its own site. This guard enumerates every field of the
// create and steer requests, classifies how the field reaches the
// idempotency digest, and pins through the Create verb the scalar
// respellings validation normalizes away (must replay) and genuinely
// different values (must conflict). The list fields' cells are in
// TestCreateDigestListFieldsAreNormalized; the Steer verb's, which need
// Postgres, in queue_keys_pg_test.go. A new field on either request fails
// TestDigestRequestFieldsAreClassified until it is classified here, so the
// next field cannot silently join the digest unnormalized — or miss it
// entirely.
//
// Those cells compare two digests of one build, so they pass when a change
// moves both. TestCreateKeepsItsStoredDigests and
// TestAKeyedSendKeepsItsStoredDigest hold what the verbs record to its
// stored text.
//
// Invariant (ADR094 D4, ADR047 D12): the digest covers the normalized
// request. Two sends that produce the same session hash equal; two that
// produce different sessions do not. Defaults that resolve after the
// digest (model, template, model endpoint when omitted) hash as sent by
// design, so an environment change between sends does not break a retry;
// the model endpoint is the exception because each agent has exactly one
// registered endpoint (pinned in TestIdempotentCreateRespeltModelEndpointReplay
// and TestIdempotentCreateOmittedModelEndpointReplay). Inline secret
// values never enter the digest (names only); a child's secretNames: []
// differs from an omitted one on purpose (#699).

// classifiedDigestFields lists every field of the four request structs
// and how it reaches (or does not reach) the digest. The keys must stay
// exactly the struct fields; TestDigestRequestFieldsAreClassified
// enforces that against reflection, so adding a field to a request
// without classifying it here fails the build's tests.
var classifiedDigestFields = map[string]map[string]string{
	"CreateRequest": {
		"OwnerID":             "server-derived: the adapter sets the caller's workspace; the digest carries the resolved workspace id",
		"ResumeSessionID":     "resume path: Create returns through Resume before any digest",
		"Repo":                "digested; normalized by NormalizeRepository (case, .git, leading slash, padding)",
		"Branch":              "digested; padding trimmed, cleared without a repo",
		"AgentConfig":         "digested field by field, see AgentConfig",
		"EgressAllowlist":     "digested; case, order and repetition normalized in the digest",
		"IdempotencyKey":      "the key itself, never digested",
		"AutomationID":        "server-set (json:\"-\"): the scheduler's template, one per keyed run",
		"Title":               "digested; padding trimmed, omitted filled with the task's first line",
		"Tags":                "digested; duplicates collapsed by validation, order normalized in the digest",
		"AttachmentIDs":       "digested; order normalized in the digest (pinned in TestIdempotentCreateReorderedSetLikeListsReplay)",
		"OutputSchema":        "digested as the compiled output contract (parseTurnOutput marshals the decoded map)",
		"OutputRequired":      "digested resolved: omitted with a schema reads as true",
		"SessionSecretsInput": "digested by secret name, see SessionSecretsInput",
		"Skills":              "digested; order normalized in the digest (pinned in TestIdempotentCreateReorderedSkillsReplay)",
		"ParentSessionID":     "digested resolved parent; padding trimmed by parent()",
		"MaxSpendUSD":         "digested as sent (exact float; precision respelling closed in #689, do not reopen)",
		"Takeover":            "server-set (json:\"-\"); digested by pull request number",
		"Review":              "server-set (json:\"-\"); digested by pull request number",
		"platformKey":         "internal: marks a platform-minted key; shapes key validation only",
		"startedBy":           "internal: whom an agent's child works for; a replay returns the first child, whoever the retrying turn works for",
		"invalid":             "internal: an adapter-unreadable argument, refused before any digest is recorded",
	},
	"AgentConfig": {
		"Agent":         "digested; lowercased and trimmed by validateCreate",
		"Model":         "digested as sent after trimming; the omitted default resolves after the digest by design",
		"ModelEndpoint": "digested canonicalized (omitted); see the endpoint tests above",
		"Task":          "digested; surrounding whitespace trimmed by validateCreate (pinned in TestIdempotentCreatePaddedTaskReplay)",
		"Template":      "digested as sent after trimming; the omitted default resolves after the digest by design",
		"GitHubCLI":     "digested as sent (nil, false and true are three different bindings)",
	},
	"SessionSecretsInput": {
		"SecretNames": "digested by name, sorted and deduped",
		"Secrets":     "digested by name only, never by value",
	},
	"SteerRequest": {
		"SessionID":           "the scope: a key is unique per session, never digested",
		"Prompt":              "digested; surrounding whitespace trimmed by validatePrompt before the hash (pinned in TestAKeyedSendIgnoresHowTheSameRequestIsSpelled)",
		"IdempotencyKey":      "the key itself, never digested",
		"mode":                "server-set by bex's own callers (queue vs yield), never client-shaped",
		"queuedMessageID":     "server-set by the dispatcher; a delivering send takes no digest",
		"startedBy":           "internal: whom a parent's agent's message works for; such a send carries no key",
		"invalid":             "internal: an adapter-unreadable argument, refused before any digest is recorded",
		"EgressAllowlist":     "digested; case, order and repetition normalized in the digest (pinned in TestSteerRequestHashNormalizesSetLikeLists)",
		"AttachmentIDs":       "digested; order normalized in the digest (pinned there)",
		"OutputSchema":        "digested as the compiled output contract",
		"OutputRequired":      "digested resolved, and only spelled when false with a schema (stored-encoding pin in TestSteerRequestHashKeepsItsStoredEncoding)",
		"SessionSecretsInput": "digested by secret name, see SessionSecretsInput",
		"Skills":              "digested; order normalized in the digest (pinned there)",
		"Model":               "digested; padding trimmed by steerModel before the hash (pinned there; the pinned-model spelling itself is closed in #695, do not reopen)",
	},
}

func TestDigestRequestFieldsAreClassified(t *testing.T) {
	structs := map[string]any{
		"CreateRequest":       CreateRequest{},
		"AgentConfig":         AgentConfig{},
		"SessionSecretsInput": SessionSecretsInput{},
		"SteerRequest":        SteerRequest{},
	}
	for name, sample := range structs {
		typ := reflect.TypeOf(sample)
		fields := make(map[string]bool, typ.NumField())
		for i := range typ.NumField() {
			fields[typ.Field(i).Name] = true
		}
		for field := range fields {
			if _, ok := classifiedDigestFields[name][field]; !ok {
				t.Errorf("%s.%s is not classified in classifiedDigestFields: decide how it reaches the idempotency digest (digested and normalized, server-derived, or internal), give it a respelling cell, and record the disposition; a digested field needs omitempty, or every digest already recorded changes", name, field)
			}
		}
		for field := range classifiedDigestFields[name] {
			if !fields[field] {
				t.Errorf("%s.%s is classified but the struct has no such field (renamed or removed?)", name, field)
			}
		}
	}
}

// createPair sends first(createInput()) then second(createInput()) under
// one key through the real Create verb on a fresh fixture. It returns the
// first session's id, the second send's view and error, and the row count.
func createPair(t *testing.T, first, second func(*CreateRequest)) (string, View, error, int) {
	t.Helper()
	svc, st, _, _ := fixture()
	req := createInput()
	req.IdempotencyKey = str("guard")
	first(&req)
	created, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("first send = %v, want a created session", err)
	}
	retry := createInput()
	retry.IdempotencyKey = str("guard")
	second(&retry)
	view, err := svc.Create(caller("alice"), retry)
	return created.ID, view, err, len(st.rows)
}

// The scalar respellings validateCreate normalizes before the digest:
// each retry says the same thing another way and must replay the first
// session (created=false, no second row), never conflict on the key.
func TestIdempotentCreateScalarRespellingsReplay(t *testing.T) {
	respelt := map[string]struct {
		first, second func(*CreateRequest)
	}{
		"agent padded and cased": {
			func(r *CreateRequest) { r.AgentConfig.Agent = " Codex " },
			func(r *CreateRequest) { r.AgentConfig.Agent = "codex" },
		},
		"repo case and .git suffix": {
			func(r *CreateRequest) { r.Repo = str("BEX-CO/Example.git") },
			func(r *CreateRequest) { r.Repo = str("bex-co/example") },
		},
		"repo leading slash": {
			func(r *CreateRequest) { r.Repo = str("/bex-co/example") },
			func(r *CreateRequest) { r.Repo = str("bex-co/example") },
		},
		"branch padded": {
			func(r *CreateRequest) { r.Branch = " bex-agent/session-test " },
			func(r *CreateRequest) { r.Branch = "bex-agent/session-test" },
		},
		"title omitted then spelled out": {
			func(r *CreateRequest) { r.Title = "" },
			func(r *CreateRequest) { r.Title = "fix the tests" },
		},
		"title padded": {
			func(r *CreateRequest) { r.Title = "  fix the tests  " },
			func(r *CreateRequest) { r.Title = "fix the tests" },
		},
		"model padded": {
			func(r *CreateRequest) { r.AgentConfig.Model = " gpt-5 " },
			func(r *CreateRequest) { r.AgentConfig.Model = "gpt-5" },
		},
		"template padded": {
			func(r *CreateRequest) { r.AgentConfig.Template = " agent " },
			func(r *CreateRequest) { r.AgentConfig.Template = "agent" },
		},
		"template blank spaces": {
			func(r *CreateRequest) { r.AgentConfig.Template = "  " },
			func(r *CreateRequest) { r.AgentConfig.Template = "" },
		},
		"egress reordered and recased": {
			func(r *CreateRequest) { r.EgressAllowlist = []string{"b.example.com", "a.example.com"} },
			func(r *CreateRequest) { r.EgressAllowlist = []string{"A.Example.Com", "B.EXAMPLE.COM"} },
		},
		"tags duplicated": {
			func(r *CreateRequest) { r.Tags = []string{"alpha", "alpha"} },
			func(r *CreateRequest) { r.Tags = []string{"alpha"} },
		},
		"outputRequired default spelled out": {
			func(r *CreateRequest) {
				r.OutputSchema = map[string]any{"type": "object"}
			},
			func(r *CreateRequest) {
				r.OutputSchema = map[string]any{"type": "object"}
				r.OutputRequired = ptr(true)
			},
		},
	}
	for name, tc := range respelt {
		t.Run(name, func(t *testing.T) {
			firstID, view, err, rows := createPair(t, tc.first, tc.second)
			if err != nil {
				t.Fatalf("respelt retry = %v, want a replay of %s", err, firstID)
			}
			if view.ID != firstID {
				t.Fatalf("respelt retry = session %s, want the first session %s", view.ID, firstID)
			}
			if view.Created == nil || *view.Created {
				t.Fatalf("respelt retry Created = %v, want false (the first session)", view.Created)
			}
			if rows != 1 {
				t.Fatalf("respelt retry left %d rows, want 1", rows)
			}
		})
	}
}

// A genuinely different value in any digested scalar is a different
// request: the same key must conflict and create nothing.
func TestIdempotentCreateDifferentScalarsConflict(t *testing.T) {
	different := map[string]func(*CreateRequest){
		"branch":   func(r *CreateRequest) { r.Branch = "bex-agent/other" },
		"title":    func(r *CreateRequest) { r.Title = "another title" },
		"model":    func(r *CreateRequest) { r.AgentConfig.Model = "gpt-4o" },
		"template": func(r *CreateRequest) { r.AgentConfig.Template = "agent" },
		"repo":     func(r *CreateRequest) { r.Repo = str("other/repo") },
	}
	for name, mutate := range different {
		t.Run(name, func(t *testing.T) {
			_, _, err, rows := createPair(t, func(r *CreateRequest) {}, mutate)
			if !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
				t.Fatalf("different %s under one key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", name, err)
			}
			if rows != 1 {
				t.Fatalf("refused retry left %d rows, want 1", rows)
			}
		})
	}
}

// The digest-level cells for fields the fixture's verb cannot reach
// (a parent session, a GitHub CLI grant): parent padding is normalized
// by parent() itself, so it hashes equal however the verb is reached;
// the GitHub CLI binding's three spellings are three requests.
func TestIdempotentCreateDigestOnlyFields(t *testing.T) {
	base := createInput()
	base.IdempotencyKey = str("guard")
	_, want, err := idempotencyOf("tea-a", base, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	paddedParent := base
	paddedParent.ParentSessionID = str(" ags-parent ")
	trimmedParent := base
	trimmedParent.ParentSessionID = str("ags-parent")
	_, paddedHash, err := idempotencyOf("tea-a", paddedParent, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	_, trimmedHash, err := idempotencyOf("tea-a", trimmedParent, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	if paddedHash != trimmedHash {
		t.Fatalf("padded parent digest = %s, want the trimmed spelling's %s", paddedHash, trimmedHash)
	}
	if trimmedHash == want {
		t.Fatalf("naming a parent hashes as no parent (%s), want a change", want)
	}
	off := base
	off.AgentConfig.GitHubCLI = ptr(false)
	if _, got, err := idempotencyOf("tea-a", off, store.AgentTurnOutput{}); err != nil || got == want {
		t.Fatalf("githubCli false digest = %s, %v; want a change from the omitted binding's %s", got, err, want)
	}
	// Skill arguments are literal prompt text: padding them changes the
	// turn, so it changes the digest.
	skills := base
	skills.Skills = []SkillInvocation{{Name: "release", Arguments: "v1"}}
	_, skillWant, err := idempotencyOf("tea-a", skills, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	padded := skills
	padded.Skills = []SkillInvocation{{Name: "release", Arguments: " v1 "}}
	if _, got, err := idempotencyOf("tea-a", padded, store.AgentTurnOutput{}); err != nil || got == skillWant {
		t.Fatalf("padded skill arguments digest = %s, %v; want a change from %s", got, err, skillWant)
	}
}

// storedDigest is the digest of a stored text.
func storedDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// A create's digest is a stored format: its key is honored for 24 hours, so a
// change to the text it hashes answers a retry sent across the deploy with
// AGENT_SESSION_IDEMPOTENCY_KEY_REUSED instead of the first session. #689,
// #695 and #699 each changed one of these and were closed for it, while every
// other test passed.
//
// Each cell is read back from the row Create stored, because validation
// normalizes the request before the digest: a create without tags records
// "g":[], not the null its Go value would give. Edit a text only when the
// recorded one is itself the bug, and say in the change which retries it
// refuses. A new field takes omitempty, which leaves every text as it is.
func TestCreateKeepsItsStoredDigests(t *testing.T) {
	enablePlatformCatalog(t)
	enableMetaRoute(t)
	muse, _ := agentsession.LookupAgentProfile("muse")
	for name, tc := range map[string]struct {
		req  CreateRequest
		text string
	}{
		"only an agent and a task": {
			CreateRequest{AgentConfig: AgentConfig{Agent: "claude", Task: "fix the tests"}},
			`{"w":"tea-a","r":"","b":"","c":{"agent":"claude","task":"fix the tests"},"e":null,"t":"fix the tests","g":[]}`,
		},
		"a repository": {
			CreateRequest{Repo: str("bex-co/example"), AgentConfig: AgentConfig{Agent: "claude", Task: "fix the tests"}},
			`{"w":"tea-a","r":"bex-co/example","b":"","c":{"agent":"claude","task":"fix the tests"},"e":null,"t":"fix the tests","g":[]}`,
		},
		// SpawnChild sends its parent's model, so a child of a session whose
		// agent has one fixed model always spells that model out.
		"a fixed model spelled out": {
			CreateRequest{AgentConfig: AgentConfig{Agent: "muse", Model: muse.Model, Task: "fix the tests"}},
			`{"w":"tea-a","r":"","b":"","c":{"agent":"muse","model":"` + muse.Model + `","task":"fix the tests"},"e":null,"t":"fix the tests","g":[]}`,
		},
		"a full request": {
			CreateRequest{
				Repo: str("bex-co/example"), Branch: "bex-agent/session-test", Title: "Tests", Tags: []string{"beta", "alpha"},
				AgentConfig:     AgentConfig{Agent: "claude", Model: catalogOpus, Task: "fix the tests", Template: "agent"},
				EgressAllowlist: []string{"docs.example.com"}, OutputSchema: map[string]any{"type": "object"}, MaxSpendUSD: ptr(5.5),
				SessionSecretsInput: SessionSecretsInput{SecretNames: []string{"STRIPE_KEY"}, Secrets: []SecretInput{{Name: "TEST_TOKEN", Value: inlineValue}}},
				Skills:              []SkillInvocation{{Name: "release", Arguments: "v1"}},
			},
			`{"w":"tea-a","r":"bex-co/example","b":"bex-agent/session-test","c":{"agent":"claude","model":"` + catalogOpus + `","task":"fix the tests","template":"agent"},` +
				`"e":["docs.example.com"],"t":"Tests","g":["alpha","beta"],"o":{"type":"object"},"q":true,"m":5.5,"s":["STRIPE_KEY","TEST_TOKEN"],"k":[{"name":"release","arguments":"v1"}]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _, _, _ := skillDispatchFixture(t)
			keys := fixtureModelKeys("tea-a")
			keys.data[workspaceSecretPath("tea-a", "STRIPE_KEY")] = map[string]string{agentSecretValueField: stripeValue}
			svc.ModelKeys = keys
			tc.req.OwnerID, tc.req.IdempotencyKey = "tea-a", str("stored")
			created, err := svc.Create(caller("alice"), tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := st.rows[created.ID].IdempotencyHash, storedDigest(tc.text); got != want {
				t.Fatalf("Create recorded digest %s, want %s, that of %s: a retry of a create recorded before this change would be refused", got, want, tc.text)
			}
		})
	}
}
