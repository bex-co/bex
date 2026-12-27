package agentsessions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestIdempotentCreateReplaysTheFirstSession(t *testing.T) {
	svc, st, _, lc := fixture()
	req := createInput()
	req.IdempotencyKey = str("retry-1")

	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Created == nil || !*first.Created {
		t.Fatalf("first create Created = %v, want true", first.Created)
	}
	sandboxesAfterFirst := lc.created

	second, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Created == nil || *second.Created {
		t.Fatalf("retry = %+v, want the first session with created=false", second)
	}
	if lc.created != sandboxesAfterFirst || len(st.rows) != 1 {
		t.Fatalf("retry provisioned again: sandboxes %d→%d rows=%d", sandboxesAfterFirst, lc.created, len(st.rows))
	}
}

func TestIdempotentCreateWithADifferentRequestIsRefused(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.IdempotencyKey = str("k")
	if _, err := svc.Create(caller("alice"), req); err != nil {
		t.Fatal(err)
	}
	req.AgentConfig.Task = "a different task"
	_, err := svc.Create(caller("alice"), req)
	if !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("different request, same key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", err)
	}
	if len(st.rows) != 1 {
		t.Fatalf("a refused retry created a session: rows=%d", len(st.rows))
	}
}

// A retry that only reorders the set-like lists (tags, attachmentIds),
// respells an egress destination's case (the effective allowlist lowercases
// it), is the same request and replays, as a reordered secretNames does on
// steer (ADR094 D4: same normalized request).
func TestIdempotentCreateReorderedSetLikeListsReplay(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.Tags = []string{"alpha", "beta"}
	req.EgressAllowlist = []string{"Docs.Example.Com"}
	req.IdempotencyKey = str("respell")
	// Attachments are not enabled in this fixture's store, so the
	// service-level replay covers tags and egress; the digest-level check
	// below covers attachmentIds.
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.Tags = []string{"beta", "alpha"}
	req.EgressAllowlist = []string{"docs.example.com"}
	second, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || second.Created == nil || *second.Created {
		t.Fatalf("respelt retry = %+v, want the first session with created=false", second)
	}
	if len(st.rows) != 1 {
		t.Fatalf("respelt retry created a session: rows=%d", len(st.rows))
	}

	// The digest itself: attachmentIds order changes nothing, a different
	// attachment does.
	base := createInput()
	base.IdempotencyKey = str("respell")
	base.AttachmentIDs = []string{"att-1", "att-2"}
	_, hash, err := idempotencyOf("tea-a", base, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	reordered := base
	reordered.AttachmentIDs = []string{"att-2", "att-1"}
	if _, got, err := idempotencyOf("tea-a", reordered, store.AgentTurnOutput{}); err != nil || got != hash {
		t.Fatalf("reordered attachmentIds digest = %s, %v; want %s", got, err, hash)
	}
	different := base
	different.AttachmentIDs = []string{"att-1", "att-3"}
	if _, got, err := idempotencyOf("tea-a", different, store.AgentTurnOutput{}); err != nil || got == hash {
		t.Fatalf("different attachmentIds digest = %s, %v; want a refusal-grade change from %s", got, err, hash)
	}

	// No allowlist digests as before ("e":null), so a key recorded by the
	// previous encoding still replays.
	if got := sortedDestinations(nil); got != nil {
		t.Fatalf("sortedDestinations(nil) = %#v, want nil", got)
	}
}

// A retry that only respells the task's surrounding whitespace is the same
// request: the stored initial prompt is the trimmed task (as a steer's
// prompt is trimmed before its digest), so it replays instead of conflicting
// on the key (ADR094 D4: same normalized request, as #627 for the set-like
// lists).
func TestIdempotentCreatePaddedTaskReplay(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.AgentConfig.Task = "  fix the tests\n"
	req.IdempotencyKey = str("padded-task")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.AgentConfig.Task = "fix the tests"
	second, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || second.Created == nil || *second.Created {
		t.Fatalf("respelt retry = %+v, want the first session with created=false", second)
	}
	if len(st.rows) != 1 {
		t.Fatalf("respelt retry created a session: rows=%d", len(st.rows))
	}
}

// A retry that only reorders the invoked skills is the same request: skill
// names are unique (a duplicate is refused) and dispatch keys invoked
// skills by name, so their sent order shapes nothing the session receives.
// It replays instead of conflicting on the key (ADR094 D4: same normalized
// request, as #627 for the other set-like lists).
func TestIdempotentCreateReorderedSkillsReplay(t *testing.T) {
	svc, st, _, _, _ := skillDispatchFixture(t)
	req := createInput()
	req.Skills = []SkillInvocation{
		{Name: "release", Arguments: "v1"},
		{Name: "deploy-staging", Arguments: "api"},
	}
	req.IdempotencyKey = str("skills-respell")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.Skills = []SkillInvocation{
		{Name: "deploy-staging", Arguments: "api"},
		{Name: "release", Arguments: "v1"},
	}
	second, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || second.Created == nil || *second.Created {
		t.Fatalf("respelt retry = %+v, want the first session with created=false", second)
	}
	if len(st.rows) != 1 {
		t.Fatalf("respelt retry created a session: rows=%d", len(st.rows))
	}
	// A different skill argument is a different request under the same key.
	req.Skills[0].Arguments = "web"
	if _, err := svc.Create(caller("alice"), req); !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("different skill arguments, same key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", err)
	}
	if len(st.rows) != 1 {
		t.Fatalf("a refused retry created a session: rows=%d", len(st.rows))
	}
}

// A retry that only respells the model endpoint's surrounding whitespace
// or trailing slash is the same request: RegisteredModelEndpoint trims
// both before accepting it, so it replays instead of conflicting on the
// key (ADR094 D4: same normalized request, as #648 for the padded task).
func TestIdempotentCreateRespeltModelEndpointReplay(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.AgentConfig.ModelEndpoint = "  https://api.openai.com/v1/  "
	req.IdempotencyKey = str("endpoint-respell")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.AgentConfig.ModelEndpoint = "https://api.openai.com/v1"
	second, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || second.Created == nil || *second.Created {
		t.Fatalf("respelt retry = %+v, want the first session with created=false", second)
	}
	if len(st.rows) != 1 {
		t.Fatalf("respelt retry created a session: rows=%d", len(st.rows))
	}
	// A different endpoint is a different request under the same key.
	req.AgentConfig.ModelEndpoint = "https://api.anthropic.com/v1"
	if _, err := svc.Create(caller("alice"), req); !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("different endpoint, same key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", err)
	}
	if len(st.rows) != 1 {
		t.Fatalf("a refused retry created a session: rows=%d", len(st.rows))
	}
}

func TestIdempotencyKeyIsScopedToTheWorkspaceAndExpires(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.IdempotencyKey = str("shared")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	// The same key in another workspace is a different key.
	other := createInput()
	other.OwnerID, other.IdempotencyKey = "tea-b", str("shared")
	got, err := svc.Create(caller("bob"), other)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == first.ID || *got.Created != true {
		t.Fatalf("cross-workspace key replayed %s", got.ID)
	}
	// After the 24 h window the key no longer names the old session.
	st.now = st.now.Add(25 * time.Hour)
	again, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == first.ID || !*again.Created {
		t.Fatalf("expired key replayed the old session %s", again.ID)
	}
}

func TestIdempotencyKeyIsValidated(t *testing.T) {
	svc, _, _, _ := fixture()
	for name, key := range map[string]string{
		"too long": strings.Repeat("k", 129),
		"space":    "has space",
		"control":  "a\x01b",
		"unicode":  "café",
	} {
		req := createInput()
		req.IdempotencyKey = str(key)
		if _, err := svc.Create(caller("alice"), req); !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_INVALID") {
			t.Errorf("%s: err = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_INVALID", name, err)
		}
	}
}

func TestIdempotentCreateLosingTheRaceReplaysTheWinner(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.IdempotencyKey = str("race")
	winner, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the lookup missing the winner: the create hits the unique key
	// and must fall back to replaying it.
	svc.Store = &blindFirstFind{fakeStore: st}
	got, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != winner.ID || *got.Created {
		t.Fatalf("race loser = %+v, want replay of %s", got, winner.ID)
	}
}

// blindFirstFind answers the first idempotency lookup as if the key were free,
// the way a concurrent create that has not committed yet looks to a rival.
type blindFirstFind struct {
	*fakeStore
	blinded bool
}

func (b *blindFirstFind) FindAgentSessionByIdempotencyKey(ctx context.Context, ws, key string) (store.AgentSession, string, error) {
	if !b.blinded {
		b.blinded = true
		return store.AgentSession{}, "", store.ErrNotFound
	}
	return b.fakeStore.FindAgentSessionByIdempotencyKey(ctx, ws, key)
}

func TestRESTIdempotencyKeyHeaderReplaysWith200(t *testing.T) {
	svc, _, _, _ := fixture()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	post := func(header string) *httptest.ResponseRecorder {
		body := `{"ownerId":"tea-a","repo":"bex-co/example","branch":"bex-agent/session-test","agentConfig":{"agent":"codex","task":"fix the tests"}}`
		r := httptest.NewRequest(http.MethodPost, "/v1/agent-sessions", strings.NewReader(body)).WithContext(caller("alice"))
		if header != "" {
			r.Header.Set("Idempotency-Key", header)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := post("rest-key"); w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"created":true`) {
		t.Fatalf("first = %d %s", w.Code, w.Body.String())
	}
	if w := post("rest-key"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"created":false`) {
		t.Fatalf("replay = %d %s, want 200 created=false", w.Code, w.Body.String())
	}
}
