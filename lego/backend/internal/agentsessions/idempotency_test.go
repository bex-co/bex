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

// A retry that omits the model endpoint where the first send spelled the
// registered endpoint out (or the reverse) is the same request: the
// endpoint is not the client's to choose — RegisteredModelEndpoint accepts
// only its own registered spelling and always resolves to it, so both
// sends store the identical config. It replays instead of conflicting on
// the key (ADR094 D4: same normalized request, as #682 for the endpoint's
// whitespace and trailing slash).
func TestIdempotentCreateOmittedModelEndpointReplay(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.AgentConfig.ModelEndpoint = ""
	req.IdempotencyKey = str("endpoint-omitted")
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
	// The mirror spelling: explicit first, omitted retry.
	svc2, st2, _, _ := fixture()
	req = createInput()
	req.IdempotencyKey = str("endpoint-explicit")
	first, err = svc2.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.AgentConfig.ModelEndpoint = ""
	second, err = svc2.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || len(st2.rows) != 1 {
		t.Fatalf("respelt retry = %+v rows=%d, want the first session only", second, len(st2.rows))
	}
}

// A retry that omits the model where the first send spelled out the
// pinned model (or the reverse) is the same request: a release-locked
// profile runs only its pinned model, so sessionModel stores that model
// either way and both sends store the identical config. It replays
// instead of conflicting on the key (ADR094 D4: same normalized request,
// as #690 for the model endpoint).
func TestIdempotentCreateOmittedPinnedModelReplay(t *testing.T) {
	enableMetaRoute(t)
	svc, st, _, _ := fixture()
	req := museInput()
	req.IdempotencyKey = str("pinned-model-omitted")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	if first.AgentConfig.Model != "muse-ember-1.1" {
		t.Fatalf("first create model = %q, want the pinned muse-ember-1.1", first.AgentConfig.Model)
	}
	req.AgentConfig.Model = "muse-ember-1.1"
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
	// The mirror spelling: pinned model first, omitted retry.
	svc2, st2, _, _ := fixture()
	req = museInput()
	req.AgentConfig.Model = "muse-ember-1.1"
	req.IdempotencyKey = str("pinned-model-explicit")
	first, err = svc2.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.AgentConfig.Model = ""
	second, err = svc2.Create(caller("alice"), req)
	if err != nil {
		t.Fatalf("respelt retry = %v, want replay of %s", err, first.ID)
	}
	if second.ID != first.ID || len(st2.rows) != 1 {
		t.Fatalf("respelt retry = %+v rows=%d, want the first session only", second, len(st2.rows))
	}
	// A different model is a different request under the same key.
	req.AgentConfig.Model = "muse-ember-1.0"
	if _, err := svc2.Create(caller("alice"), req); !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("different model, same key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", err)
	}
	if len(st2.rows) != 1 {
		t.Fatalf("a refused retry created a session: rows=%d", len(st2.rows))
	}
}

// A retry that spells the egress allowlist out as an empty list where the
// first send omitted it (or the reverse) is the same request: the effective
// allowlist carries no extra destinations either way
// (sessionegress.ExtraDestinations returns an empty list for both), so it
// replays instead of conflicting on the key (ADR094 D4: same normalized
// request, as #627 for the egress order and case).
func TestIdempotentCreateEmptyEgressAllowlistReplay(t *testing.T) {
	svc, st, _, _ := fixture()
	req := createInput()
	req.EgressAllowlist = []string{}
	req.IdempotencyKey = str("empty-egress")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	req.EgressAllowlist = nil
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
	// An empty list digests as an omitted one ("e":null), so a key recorded
	// by an omitted send still replays.
	if got := sortedDestinations([]string{}); got != nil {
		t.Fatalf("sortedDestinations([]) = %#v, want nil", got)
	}
	// A destination is a different request under the same key.
	req.EgressAllowlist = []string{"docs.example.com"}
	if _, err := svc.Create(caller("alice"), req); !isCode(err, "AGENT_SESSION_IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("different egress, same key = %v, want AGENT_SESSION_IDEMPOTENCY_KEY_REUSED", err)
	}
	if len(st.rows) != 1 {
		t.Fatalf("a refused retry created a session: rows=%d", len(st.rows))
	}
}

// Class guard for the respelt-retry fixes (#627 set-like lists, #648 padded
// task, #680 skills order, #682 model endpoint, and the empty egress list
// above): every list field the create digest covers, with the respelling
// the effective request normalizes away and one genuinely different value.
// A new list field joining the digest joins this table, so its respelling
// is settled here instead of in a fifth follow-up fix. Scalar fields are
// normalized by validateCreate before the digest and pinned beside their
// fixes, except the model endpoint and a pinned profile's model, whose
// omitted-vs-resolved spellings the digest itself canonicalizes and
// which are pinned here; the steer digest's lists are enumerated in
// TestSteerRequestHashNormalizesSetLikeLists.
func TestCreateDigestListFieldsAreNormalized(t *testing.T) {
	base := createInput()
	base.IdempotencyKey = str("guard")
	base.Tags = []string{"alpha", "beta"}
	base.AttachmentIDs = []string{"att-1", "att-2"}
	base.EgressAllowlist = []string{"a.example.com", "b.example.com"}
	base.SecretNames = []string{"ONE", "TWO"}
	base.Skills = []SkillInvocation{{Name: "release", Arguments: "v1"}, {Name: "deploy", Arguments: "api"}}
	_, want, err := idempotencyOf("tea-a", base, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	respelt := map[string]func(*CreateRequest){
		"tags reordered":        func(r *CreateRequest) { r.Tags = []string{"beta", "alpha"} },
		"attachments reordered": func(r *CreateRequest) { r.AttachmentIDs = []string{"att-2", "att-1"} },
		"egress respelt": func(r *CreateRequest) {
			r.EgressAllowlist = []string{"B.Example.Com", "a.example.com", "b.example.com"}
		},
		"secret names reordered": func(r *CreateRequest) { r.SecretNames = []string{"TWO", "ONE"} },
		"secret inline by name": func(r *CreateRequest) {
			r.SecretNames = []string{"ONE"}
			r.Secrets = []SecretInput{{Name: "TWO", Value: "v"}}
		},
		"skills reordered": func(r *CreateRequest) {
			r.Skills = []SkillInvocation{{Name: "deploy", Arguments: "api"}, {Name: "release", Arguments: "v1"}}
		},
		"model endpoint omitted": func(r *CreateRequest) { r.AgentConfig.ModelEndpoint = "" },
		"model endpoint padded": func(r *CreateRequest) {
			r.AgentConfig.ModelEndpoint = "  https://api.openai.com/v1/  "
		},
	}
	// The empty-egress case needs its own base (emptying the list above
	// would change the digest), so it is checked separately below.
	for name, mutate := range respelt {
		req := base
		mutate(&req)
		if _, got, err := idempotencyOf("tea-a", req, store.AgentTurnOutput{}); err != nil || got != want {
			t.Errorf("%s: digest = %s, %v; want %s", name, got, err, want)
		}
	}
	empty := base
	empty.EgressAllowlist = nil
	_, emptyWant, err := idempotencyOf("tea-a", empty, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	empty.EgressAllowlist = []string{}
	if _, got, err := idempotencyOf("tea-a", empty, store.AgentTurnOutput{}); err != nil || got != emptyWant {
		t.Errorf("egress empty vs omitted: digest = %s, %v; want %s", got, err, emptyWant)
	}
	different := map[string]func(*CreateRequest){
		"model endpoint": func(r *CreateRequest) {
			r.AgentConfig.ModelEndpoint = "https://api.anthropic.com/v1"
		},
		"tags":        func(r *CreateRequest) { r.Tags = []string{"alpha", "gamma"} },
		"attachments": func(r *CreateRequest) { r.AttachmentIDs = []string{"att-1", "att-3"} },
		"egress":      func(r *CreateRequest) { r.EgressAllowlist = []string{"a.example.com", "c.example.com"} },
		"secrets":     func(r *CreateRequest) { r.SecretNames = []string{"ONE", "THREE"} },
		"skills":      func(r *CreateRequest) { r.Skills[0].Arguments = "v2" },
	}
	for name, mutate := range different {
		req := base
		mutate(&req)
		if _, got, err := idempotencyOf("tea-a", req, store.AgentTurnOutput{}); err != nil || got == want {
			t.Errorf("different %s: digest = %s, %v; want a change from %s", name, got, err, want)
		}
	}
	// A pinned profile's model needs its own base (the table above is a
	// non-pinned agent): omitted and the pinned model spelled out digest
	// as one, any other model as itself.
	pinned := base
	pinned.AgentConfig.Agent = "muse"
	pinned.AgentConfig.Model = ""
	pinned.AgentConfig.ModelEndpoint = ""
	_, pinnedWant, err := idempotencyOf("tea-a", pinned, store.AgentTurnOutput{})
	if err != nil {
		t.Fatal(err)
	}
	pinned.AgentConfig.Model = "muse-ember-1.1"
	if _, got, err := idempotencyOf("tea-a", pinned, store.AgentTurnOutput{}); err != nil || got != pinnedWant {
		t.Errorf("pinned model spelled out: digest = %s, %v; want %s", got, err, pinnedWant)
	}
	pinned.AgentConfig.Model = "muse-ember-1.0"
	if _, got, err := idempotencyOf("tea-a", pinned, store.AgentTurnOutput{}); err != nil || got == pinnedWant {
		t.Errorf("different pinned-profile model: digest = %s, %v; want a change from %s", got, err, pinnedWant)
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
