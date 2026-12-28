package agentsessions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const maxIdempotencyKeyLen = 128

// codeIdempotencyKeyReused is the 409 for a key reused with another request.
const codeIdempotencyKeyReused = "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED"

// codeIdempotencyKeyInvalid is the 400 for a key checkIdempotencyKey refuses.
const codeIdempotencyKeyInvalid = "AGENT_SESSION_IDEMPOTENCY_KEY_INVALID"

// platformKeyPrefixes are the idempotency key namespaces bex's own creates
// use (a spawned child, a `/bex` takeover or review, an automation run). A client key
// in one of them is refused, so no client can claim, or collide with, a key
// bex will mint.
var platformKeyPrefixes = []string{spawnKeyPrefix, prStartKeyPrefix, automationKeyPrefix}

// checkIdempotencyKey refuses a key that is blank, too long, not printable
// ASCII, or in a namespace bex mints its own keys in (unless bex is the
// caller). A blank one read as no key let the retry it was sent to guard start
// a second session or turn (w34-routine/622).
func checkIdempotencyKey(sent *string, platformKey bool) error {
	if err := core.CodedBlankArgument(sent, codeIdempotencyKeyInvalid, "idempotencyKey",
		"idempotencyKey must be 1-128 printable ASCII characters; leave it out to send the request without one"); err != nil {
		return err
	}
	key := deref(sent)
	if len(key) > maxIdempotencyKeyLen {
		return core.NewBadRequestError(codeIdempotencyKeyInvalid, "idempotency key must be 1-128 printable ASCII characters", nil)
	}
	if !platformKey && slices.ContainsFunc(platformKeyPrefixes, func(prefix string) bool { return strings.HasPrefix(key, prefix) }) {
		return core.NewBadRequestError(codeIdempotencyKeyInvalid, "idempotency keys starting with "+strings.Join(platformKeyPrefixes, " or ")+" are reserved for the platform", nil)
	}
	for _, r := range key {
		if r < 0x21 || r > 0x7e {
			return core.NewBadRequestError(codeIdempotencyKeyInvalid, "idempotency key must be 1-128 printable ASCII characters", nil)
		}
	}
	return nil
}

// idempotencyOf validates the client's key and digests the normalized request
// it guards. The digest covers everything that shapes the session the client
// asked for, so retrying the same intent matches and changing any of it does
// not. No key means no idempotency (both results empty).
func idempotencyOf(workspaceID string, req CreateRequest, output store.AgentTurnOutput) (key, hash string, err error) {
	if err := checkIdempotencyKey(req.IdempotencyKey, req.platformKey); err != nil {
		return "", "", err
	}
	key = deref(req.IdempotencyKey)
	if key == "" {
		return "", "", nil
	}
	egress := sortedDestinations(req.EgressAllowlist)
	// The model endpoint is not the client's to choose: every spelling
	// RegisteredModelEndpoint accepts resolves to the registered endpoint,
	// so the digest carries the canonical spelling (omitted), and a retry
	// that omits it where the first send spelled it out (or the reverse)
	// hashes as the first send did.
	config := req.AgentConfig
	config.ModelEndpoint = agentsession.CanonicalModelEndpoint(config.Agent, config.ModelEndpoint)
	digest, err := json.Marshal(struct {
		Workspace string      `json:"w"`
		Repo      string      `json:"r"`
		Branch    string      `json:"b"`
		Config    AgentConfig `json:"c"`
		Egress    []string    `json:"e"`
		Title     string      `json:"t"`
		Tags      []string    `json:"g"`
		// omitempty keeps every digest made before attachments existed (ADR095).
		Attachments []string `json:"a,omitempty"`
		// The normalized output contract (ADR094 D5), likewise omitted when unset.
		OutputSchema   json.RawMessage `json:"o,omitempty"`
		OutputRequired bool            `json:"q,omitempty"`
		// The per-session spend ceiling (ADR094 D8), omitted when unset.
		MaxSpendUSD *float64 `json:"m,omitempty"`
		// Attached secret names (ADR098), never their values; omitted when none.
		Secrets []string `json:"s,omitempty"`
		// Invoked skills and their arguments (ADR099 D4); omitted when none.
		Skills []SkillInvocation `json:"k,omitempty"`
		// The parent (ADR102) and whether the child inherits all its parent's
		// secrets (no secretNames given); omitted for a top-level session.
		Parent  string `json:"p,omitempty"`
		Inherit bool   `json:"i,omitempty"`
		// The pull request a takeover works on; omitted otherwise.
		Takeover int `json:"x,omitempty"`
		// The pull request a review session reviews; omitted otherwise.
		Review int `json:"v,omitempty"`
	}{workspaceID, deref(req.Repo), req.Branch, config, egress, req.Title, sortedIDsOf(req.Tags), sortedIDsOf(req.AttachmentIDs), output.Schema, output.Required, req.MaxSpendUSD, secretNamesOf(req.SessionSecretsInput), sortedSkillsOf(req.Skills), req.parent(), req.parent() != "" && req.SecretNames == nil && len(req.Secrets) == 0, req.Takeover.number(), req.Review.number()})
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(digest)
	return key, hex.EncodeToString(sum[:]), nil
}

// replayCreate returns the session an idempotency key already names. found is
// false when no live session holds the key; the same key with a different
// request digest is AGENT_SESSION_IDEMPOTENCY_KEY_REUSED.
func (s *Service) replayCreate(ctx context.Context, workspaceID, key, hash string) (View, bool, error) {
	existing, storedHash, err := s.Store.FindAgentSessionByIdempotencyKey(ctx, workspaceID, key)
	if errors.Is(err, store.ErrNotFound) {
		return View{}, false, nil
	}
	if err != nil {
		return View{}, false, err
	}
	if storedHash != hash {
		return View{}, false, core.NewConflictError(codeIdempotencyKeyReused,
			"this idempotency key was already used for a different agent session request", map[string]any{"id": existing.ID})
	}
	view, err := s.toView(ctx, existing)
	if err != nil {
		return View{}, false, err
	}
	created := false
	view.Created = &created
	return view, true, nil
}

// sortedIDsOf is the digest spelling of a set-like id list (tags,
// attachmentIds): sorted and deduped, so a retry that only reorders it hashes
// as the first send did. The stored request keeps its order; only the digest
// normalizes. An empty list digests as an omitted one (nil), as
// sortedDestinations does: the tags field carries no omitempty, so "tags":[]
// hashed apart from no tags at all, and a retry respelling the one as the
// other was refused as a different request under its key. A create that sent
// no tags keeps the digest it was recorded with.
func sortedIDsOf(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// sortedDestinations is the digest spelling of an egress allowlist: the
// lowercased, sorted, deduped entries the effective allowlist carries
// (sessionegress.ExtraDestinations lowercases and sorts, and a queued
// message's hash is recorded before that validation runs), so a retry that
// only respells a destination's case or repeats an entry hashes as the
// first send did. An empty list digests as an omitted one (nil, "e":null),
// so a create that sent none keeps the digest it was recorded with and a
// retry that spells the empty list out hashes as the first send did.
func sortedDestinations(in []string) []string {
	out := slices.Clone(in)
	for i, host := range out {
		out[i] = strings.ToLower(host)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// sortedSkillsOf is the digest spelling of a turn's invoked skills: sorted
// by name (then arguments), so a retry that only reorders them hashes as
// the first send did. The stored request keeps its order; only the digest
// normalizes. Skill names are unique (validateSkillInvocations refuses a
// duplicate) and dispatch keys invoked skills by name, so their sent order
// shapes nothing the session receives. A nil list stays nil, so a request
// that invoked none keeps the digest it was recorded with.
func sortedSkillsOf(in []SkillInvocation) []SkillInvocation {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b SkillInvocation) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Arguments, b.Arguments)
	})
	return out
}

// secretNamesOf is the sorted, distinct names a request attaches.
func secretNamesOf(in SessionSecretsInput) []string {
	names := slices.Clone(in.SecretNames)
	for _, secret := range in.Secrets {
		names = append(names, secret.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}
