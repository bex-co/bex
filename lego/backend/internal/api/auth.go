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

package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/signins"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
)

// auth.go is the shared auth gate every HTTP surface sits behind (docs/ADR012-auth.md):
// a bearer token is introspected at Hydra's admin endpoint, and a bearer that is
// an API key is first exchanged for one (auth_apikey.go); otherwise an Ory
// session (cookie or X-Session-Token) is checked via Kratos' whoami. It attaches
// the resolved core.Identity to the request context, which the feature services'
// authorize gate reads. Upstream failures fail closed (401 / 503). The one
// deliberate exception is an otherwise-uncredentialed GET /v1/git/callback:
// GitHub's redirect authenticates with its short-lived HMAC-signed state query
// parameter inside the github feature handler. Exact method + path matching keeps
// that alternate credential from becoming a general auth bypass.

// introspectionTTL is how long one replica reuses a positive Hydra introspection
// of a bearer token (cache key: the raw token). It bounds how long a token revoked
// at Hydra by a path outside bex keeps working, because Hydra answers active=false
// at its very next introspection but has no hook to tell the replicas. The number
// is the revocation latency docs/ADR012-auth.md §8d states, and
// TestRevokedAtHydraIsRefusedWithinTheRevocationLatency pins it.
//
// Why 5 s, not 0: every miss is a Hydra round trip and spends the per-credential
// admission budget (authadmission.go, default 60/min per replica), so the floor is
// about 1 s. 5 s caps a live token at 12 misses/min/replica, a fifth of that
// budget. Revocations that pass through bex (logout, connected-app revoke, API-key
// revoke) do not wait for it: they evict every replica through the shared
// oauth_revocations marker.
const introspectionTTL = 5 * time.Second

// requestCredential is the single credential selected from an HTTP request.
type requestCredential struct {
	kind  string
	value string
	// cookie marks a session read from Kratos's session cookie, the one
	// credential a browser attaches by itself, as opposed to an
	// X-Session-Token its caller sets. kind is "session" for both, so the
	// admission budgets and metrics count them alike.
	cookie bool
}

// presentedCredential selects exactly one credential. A bearer header is
// authoritative even when its value is empty or invalid; a valid session must
// never rescue a request carrying a bad bearer (and admission/auth must hash
// the same credential).
func presentedCredential(r *http.Request) requestCredential {
	if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return requestCredential{kind: "bearer", value: tok}
	}
	if token := r.Header.Get("X-Session-Token"); token != "" {
		return requestCredential{kind: "session", value: token}
	}
	for _, name := range sessionCookieNames {
		if cookie, err := r.Cookie(name); err == nil {
			return requestCredential{kind: "session", value: cookie.Value, cookie: true}
		}
	}
	return requestCredential{}
}

// sessionCookieNames are the names Kratos's session cookie is read under:
// production's host-only __Host- one first, then Kratos's default, which a
// local Kratos on plain HTTP issues (scripts/gitops-checks/
// session-cookie-named-alike-everywhere.sh). The name only says that a browser
// sent a session. Kratos, sent the whole Cookie header (whoami), reads the name
// it is configured with and decides whose session it is.
var sessionCookieNames = [...]string{"__Host-ory_kratos_session", "ory_kratos_session"}

// oryAuth validates real credentials against the Ory substrate. A bearer, when
// present, is authoritative — an inactive token is rejected without falling
// through to the session.
type oryAuth struct {
	hydraAdminURL string // e.g. http://hydra-admin.auth:4445 (required)
	kratosURL     string // e.g. http://kratos-public.auth:80; empty disables sessions
	client        *http.Client

	// Audience discipline (MCP authorization spec / RFC 8707, w4/m9): when set
	// (the resource's canonical URI, e.g. https://api.bex.co/mcp), a token whose
	// introspected `aud` list is non-empty must include it, or the token is
	// rejected. Tokens with an EMPTY aud are still accepted — Hydra doesn't
	// implement RFC 8707's `resource` parameter (it has its own `audience`
	// request param), so plain API-key (client_credentials) tokens carry no
	// audience and must keep working. A documented subset, not full RFC 8707.
	//
	// w1/m67 F1 narrowed the empty-aud exception: see platformClient. The blanket
	// form let ANY consented token — including one minted for a self-registered
	// (DCR) third-party client that never requested this resource — authorize a
	// human's full workspace rights here.
	resource string
	// apiScope is retained for constructor compatibility with round-14 tests.
	// The closed vocabulary (bex.read / bex.write / bex.sensitive, plus bex.api
	// as a platform-only compatibility alias) is not overridable: a deployment
	// cannot invent a second semantic matrix via BEX_OAUTH_API_SCOPE.
	apiScope string
	// platformClients is the operator-owned registry of OAuth client IDs bex
	// provisions itself (the official Render CLI and bex-mobile). It is kept
	// outside Hydra client records so trust cannot depend on public-registration
	// input or an upstream metadata-filtering policy.
	platformClients map[string]struct{}
	// requireAudience turns the narrowed rule on (BEX_OAUTH_REQUIRE_AUDIENCE=1).
	// Enforcing it without configuring the platform registry would reject the
	// official Render CLI's legitimately audience-less device-flow logins.
	// Activation runbook: docs/ADR012-auth.md §7.
	requireAudience bool
	// Issuer pinning (w6/m6): when set (Hydra's public issuer, e.g.
	// https://oauth.bex.co), a token whose introspected `iss` is non-empty must
	// match it. Defense-in-depth on top of introspecting one fixed Hydra admin
	// URL — bounds the residual risk of BEX_HYDRA_ADMIN_URL misconfiguration
	// pointing at the wrong/shared Hydra. Empty iss stays accepted (the same
	// defensive shape as the aud check: client_credentials tokens need not carry it).
	issuer string
	// challenge is the WWW-Authenticate value for 401s: bare "Bearer", or —
	// when discovery is configured — enriched with RFC 9728's
	// `resource_metadata="…"` so an MCP client can find the authorization
	// server. mcpChallenges replaces it on the MCP endpoints, by request path,
	// with each endpoint's own (Server.mcpChallenges).
	challenge     string
	mcpChallenges map[string]string

	// onboard, when set (the control-plane store is wired), mints a personal
	// tenant for a human identity on first login. nil => store off: no mint, the
	// legacy default-workspace behavior. Only session callers mint — machine
	// callers resolve via their key's tenant binding, never mint.
	onboard tenancy.Onboarding

	// requireVerifiedEmail (BEX_REQUIRE_VERIFIED_EMAIL, on unless 0) refuses
	// every caller whose person has not verified their email (ADR075 D8
	// revision, w2/m168): a human before onboarding can mint it a workspace, and
	// an API key by the person who made it.
	requireVerifiedEmail bool
	// emailVerification answers that for a bearer token, which carries no email
	// claim, unlike whoami: for a human's subject, or for a key's client id,
	// whose creator it finds (workspaces.CredentialOwners). An error, or a human
	// Kratos does not know, fails the introspection closed as an upstream error
	// (503), never as a pass. nil (BEX_KRATOS_ADMIN_URL unset) fails every human
	// token closed; a deployment with no identities has nobody to hold a key to.
	emailVerification func(ctx context.Context, subject string) (human, verified bool, err error)
	// unverifiedTTL caps how long a refused (unverified) token stays
	// cached: short enough that verifying takes effect within seconds, long
	// enough that a client retrying in a loop keeps getting the actionable 403
	// instead of exhausting its admission budget on Hydra+Kratos round trips.
	unverifiedTTL time.Duration

	// Positive introspections are cached briefly so a chatty agent doesn't cost
	// one Hydra round trip per request. Negatives are never cached. Concurrent
	// misses for one token coalesce into a single Hydra call (group), which also
	// writes the cache exactly once per upstream call.
	cache *core.TTLCache[cachedIdentity]
	// now is the clock for cache expiry, so a test can cross introspectionTTL
	// without sleeping (set it together with cache.Now). nil => time.Now.
	now   func() time.Time
	group singleflight.Group
	// revocations is the cross-replica positive-cache invalidation boundary.
	// nil preserves DB-free operation; production wires the control-plane store.
	revocations RevocationStore
	// revocationEpoch + epochMu make an upstream introspection's cache write
	// coherent with a concurrent local invalidation WITHOUT holding any lock
	// across the Hydra round trip (w4/m31 — the RWMutex this replaced blocked
	// every new cache-miss introspection process-wide for up to the full
	// Hydra RTT whenever a logout was in flight, since sync.RWMutex admits no
	// new readers once a writer is pending).
	//
	// introspectUpstream snapshots the epoch BEFORE the RTT (lock-free — a
	// stale snapshot only ever makes the later check stricter, never looser).
	// The RTT itself runs under no lock at all. Only the tail — the epoch
	// re-check immediately before the cache Put — takes epochMu, and
	// invalidate's epoch bump + cache delete also run under epochMu: this is
	// the part that MUST be atomic, because "Load the epoch, then Put" is not
	// one operation — a bare atomic re-check with no lock leaves a window
	// where invalidate's Add()+Delete() can complete strictly between the
	// Load() and the Put(), which would let the stale result land in the
	// cache anyway (found in review; a plain atomic re-check is NOT
	// sufficient). epochMu is held only for that instant — an atomic op plus
	// a map write/delete, no I/O — so invalidate can still never be blocked
	// by an in-flight Hydra RTT (the fix's whole point): it only ever
	// contends with introspectUpstream's tail, never its network wait.
	revocationEpoch atomic.Uint64
	epochMu         sync.Mutex

	// touch records a key's last-used metadata after a successful API-key
	// introspection (w4/m13). Fire-and-forget + self-throttling on the callee
	// side, so it adds no I/O to the request path; nil disables it (no apikeys
	// feature).
	touch func(clientID string)

	// admission bounds what an unauthenticated caller can spend on Hydra/Kratos
	// (w1/m67 F1). Only INVALID credentials are charged — see authadmission.go.
	// nil disables both bounds (pre-m67 behavior).
	admission *AuthAdmission

	// metrics counts what the introspection window costs: cache misses by
	// outcome, admission sheds by cause and the Hydra round trip (authmetrics.go,
	// w21/091), and the API keys refused as bearers (auth_apikey.go). nil
	// (tests, stdio) records nothing.
	metrics *OriginMetrics

	// signIns records a member's sign-in the first time a new Kratos session
	// reaches this gate (w9/m452). nil (no control-plane store) records none.
	signIns SignInObserver

	// whoamis lets the requests that carry one Kratos session at the same
	// moment share a whoami that began after each of them arrived
	// (w22/m1223/t002): at most one whoami per session is in flight from this
	// replica, and a session Kratos has revoked is refused on every request
	// that arrives after the revocation, as when each request asked alone
	// (docs/ADR012-auth.md §8d). Nothing is kept once Kratos answers.
	whoamis core.FreshFlight[whoamiAnswer]

	// keys accepts an API key as the bearer by exchanging it at Hydra's token
	// endpoint (auth_apikey.go, ADR012 §8e). nil when no issuer is configured:
	// the token endpoint is unknown, so a key-shaped bearer is introspected like
	// any other string and refused.
	keys *keyBearer

	// crossOrigin decides where a write the session cookie signs in may come
	// from (docs/ADR012-auth.md §5): bex-api's own origin, an origin in
	// BEX_API_CORS_ORIGIN (trustOrigins), or no browser at all. The zero
	// value trusts no other origin.
	crossOrigin http.CrossOriginProtection
}

// SignInObserver is told of every authenticated Kratos session request, and
// records the ones that are a new sign-in. *signins.Recorder is the production
// implementation; it returns at once.
type SignInObserver interface {
	ObserveSession(ctx context.Context, subject string, s signins.Session)
}

type cachedIdentity struct {
	Identity core.Identity
	CachedAt time.Time
}

// RevocationStore is the durable subject+client invalidation marker shared by
// every bex-api replica, which one grant's logout bumps.
type RevocationStore interface {
	BumpOAuthRevocation(context.Context, string, string) error
	OAuthRevokedAt(context.Context, string, string) (time.Time, bool, error)
}

// errEmailVerificationUnresolved fails an introspection closed when the
// verification gate is on but nothing can answer for the token's person.
var errEmailVerificationUnresolved = core.Err("could not resolve email verification")

// clock is the time the introspection cache is written at.
func (a *oryAuth) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func newOryAuth(hydraAdminURL, kratosURL, resource, issuer, resourceMetadataURL string, requireAudience bool, admission *AuthAdmission, onboard tenancy.Onboarding, touch func(string), apiScope string) *oryAuth {
	challenge := "Bearer"
	if resourceMetadataURL != "" {
		challenge = `Bearer resource_metadata="` + resourceMetadataURL + `"`
	}
	a := &oryAuth{
		hydraAdminURL:   strings.TrimSuffix(hydraAdminURL, "/"),
		kratosURL:       strings.TrimSuffix(kratosURL, "/"),
		resource:        resource,
		issuer:          issuer,
		challenge:       challenge,
		onboard:         onboard,
		client:          &http.Client{Timeout: 5 * time.Second, Transport: core.OryTransport},
		cache:           core.NewTTLCache[cachedIdentity](),
		platformClients: make(map[string]struct{}),
		unverifiedTTL:   5 * time.Second,
		requireAudience: requireAudience,
		admission:       admission,
		touch:           touch,
		apiScope:        apiScope,
	}
	if issuer != "" {
		a.keys = newKeyBearer(issuer, a.client, a.clock)
	}
	return a
}

// setPlatformClientIDs installs the operator-owned client registry. The copy
// prevents later mutation by the composition root from changing live auth.
func (a *oryAuth) setPlatformClientIDs(clientIDs []string) {
	a.platformClients = make(map[string]struct{}, len(clientIDs))
	for _, clientID := range clientIDs {
		if clientID = strings.TrimSpace(clientID); clientID != "" {
			a.platformClients[clientID] = struct{}{}
		}
	}
}

// trustOrigins trusts each origin of a comma-separated list (BEX_API_CORS_ORIGIN)
// to send writes the session cookie signs in. An entry that is not a bare
// origin (a path, a trailing slash, "*") is logged and skipped: CORS never
// matches it either, and bex-api still starts.
func (a *oryAuth) trustOrigins(origins string) {
	for _, origin := range originList(origins) {
		if err := a.crossOrigin.AddTrustedOrigin(origin); err != nil {
			log.Printf("auth: BEX_API_CORS_ORIGIN entry skipped: %v", err)
		}
	}
}

// originList splits a comma-separated origin list, dropping empty entries.
func originList(origins string) []string {
	var out []string
	for _, origin := range strings.Split(origins, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			out = append(out, origin)
		}
	}
	return out
}

// platformClient reports membership in the operator-owned registry. ctx is
// accepted for PlatformClientResolver compatibility; lookup is local and
// deterministic, so the cached and fresh interfaces are identical.
func (a *oryAuth) platformClient(_ context.Context, clientID string) (bool, error) {
	_, ok := a.platformClients[clientID]
	return ok && clientID != "", nil
}

// DefaultAPIScope is the platform-client compatibility alias for the closed
// capability vocabulary (w8/m27). Third-party human tokens cannot use it as
// an umbrella grant; they must carry bex.read / bex.write / bex.sensitive.
// The name is kept so existing tests and the BEX_OAUTH_API_SCOPE default stay
// byte-stable. It is not overridable into a second semantic matrix.
const DefaultAPIScope = core.ScopeAPICompatibility

// IsPlatformClient exposes the operator-owned platform-client lookup as a
// core.PlatformClientResolver for non-mint audience/scope classification.
func (a *oryAuth) IsPlatformClient(ctx context.Context, clientID string) (bool, error) {
	return a.platformClient(ctx, clientID)
}

// IsPlatformClientFresh uses the same immutable operator registry. There is no
// attacker-writable upstream state or positive cache that can become stale.
func (a *oryAuth) IsPlatformClientFresh(ctx context.Context, clientID string) (bool, error) {
	return a.platformClient(ctx, clientID)
}

// invalidate evicts a token whose upstream state changed. A human CLI logout
// revokes one grant in Hydra (the presented token's request ID, w8/037), and
// the official CLI refreshes before logout when its token expires within 24h,
// so deleting only the bearer would leave the immediately previous token of
// that grant usable until introspectionTTL. bex cannot map a cached token to its
// grant, so it evicts every positively cached token for the subject+client:
// the revoked grant's tokens then fail fresh introspection, while the user's
// other devices simply re-introspect as active.
func (a *oryAuth) invalidate(token string, identity core.Identity) {
	if identity.Method == "oauth2" && a.revocations != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := a.revocations.BumpOAuthRevocation(ctx, identity.Subject, identity.ClientID); err != nil {
			log.Printf("auth: persist OAuth revocation for subject/client failed: %v", err)
		}
		cancel()
	}
	// The bump must be serialized against introspectUpstream's epoch-check+Put
	// (epochMu — see its doc comment): a bare atomic Add here, with no lock,
	// would leave a window where introspectUpstream's Load()-then-Put() could
	// straddle this Add(), passing its check a moment before the bump and
	// still Putting a moment after it — resurrecting the very entry this call
	// means to revoke (found in review; this is not a hypothetical). Holding
	// epochMu only around the Add (not the deletes below, which are already
	// independently safe via the cache's own internal lock and only need to
	// run at some point after this Add, not atomically with it) keeps the
	// critical section to a single non-blocking instruction.
	a.epochMu.Lock()
	a.revocationEpoch.Add(1)
	a.epochMu.Unlock()
	a.cache.Delete(token)
	a.keys.forget(identity)
	if identity.Method == "oauth2" {
		a.cache.DeleteIf(func(entry cachedIdentity) bool {
			cached := entry.Identity
			if cached.Method != "oauth2" || cached.ClientID != identity.ClientID {
				return false
			}
			// A machine client owns the whole client_id, while the shared Render
			// client must evict only this human subject's consent chain.
			return !identity.Human || (cached.Human && cached.Subject == identity.Subject)
		})
	}
}

func (a *oryAuth) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id core.Identity
		var session signins.Session
		var err error
		credential := presentedCredential(r)
		// bearer becomes the OAuth access token that proved the caller: the
		// presented bearer, or the token an API key exchanged for.
		bearer := credential.value
		hasBearer := credential.kind == "bearer" && bearer != ""
		hasBearerHeader := credential.kind == "bearer"
		hasSession := a.kratosURL != "" && credential.kind == "session"
		if r.Method == http.MethodGet && r.URL.Path == "/v1/git/callback" && !hasBearerHeader && !hasSession {
			// The github handler must verify its state credential before acting.
			// A supplied OAuth/session credential still takes the ordinary path so
			// existing API/agent callback calls retain their Identity and authz.
			next.ServeHTTP(w, r)
			return
		}
		// Refuse an absurd credential before it is allocated into an upstream
		// request or forwarded as a header (w1/m67 F1). No real Hydra token or
		// Kratos session token comes close to this bound.
		if oversizedCredential(credential.value) {
			a.unauthorized(w, r)
			return
		}
		switch {
		case hasBearerHeader:
			if !hasBearer {
				a.unauthorized(w, r)
				return
			}
			id, bearer, err = a.authenticateBearer(r, bearer)
		case hasSession:
			// A browser attaches the cookie by itself, so where the write
			// came from is checked; a token its caller set is not.
			if credential.cookie && a.crossOrigin.Check(r) != nil {
				core.WriteErrStatus(w, http.StatusForbidden, crossOriginRefusal)
				return
			}
			id, session, err = a.whoami(r)
		default:
			a.unauthorized(w, r)
			return
		}
		switch {
		case errors.Is(err, errAuthOverloaded):
			// Shed before the upstream call: the caller is spending more
			// authentication work than its source is budgeted for.
			writeAuthOverloaded(w, r)
		case core.CallerCanceled(r.Context(), err):
			core.WriteHangUp(w)
		case err != nil: // Ory unreachable/broken — fail closed, honestly
			logGateFailure(r, "auth upstream unavailable", credential.kind, err)
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "auth upstream unavailable")
		case id == core.Identity{}:
			a.unauthorized(w, r)
		default:
			// Tenant onboarding (w1/m9): a human's first authenticated call mints
			// it a personal tenant. This includes Kratos sessions and OAuth tokens
			// with a real `sub` (authorization/device flow); client_credentials API
			// keys remain machine callers and resolve through their binding. A
			// broken store fails closed (503), like a broken Ory: a
			// request that can't be tenanted must not be served un-tenanted.
			if a.unverified(id) {
				core.WriteErr(w, core.NewEmailVerificationRequiredError())
				return
			}
			// Onboarding reads the identity off ctx to name a signup workspace
			// after the person (w3/m246).
			ctx := core.WithIdentity(r.Context(), id)
			if a.onboard != nil && id.Human {
				if _, err := a.onboard.EnsureTenant(ctx, id.Subject, id.Email); err != nil {
					var coded *core.CodedError
					if errors.As(err, &coded) {
						core.WriteErr(w, err)
						return
					}
					if core.CallerCanceled(ctx, err) {
						core.WriteHangUp(w)
						return
					}
					logGateFailure(r, "tenant onboarding unavailable", id.Method, err)
					core.WriteErrStatus(w, http.StatusServiceUnavailable, tenancy.UnavailableMessage(err))
					return
				}
			}
			if hasSession && session.ID != "" {
				ctx = signins.WithSessionID(ctx, session.ID)
				if a.signIns != nil {
					a.signIns.ObserveSession(ctx, id.Subject, signInSession(ctx, session))
				}
			}
			if hasBearer {
				validatedID := id
				validatedToken := bearer
				ctx = core.WithFreshBearerValidator(ctx, func(validateCtx context.Context) error {
					fresh, freshErr := a.introspectFresh(r.WithContext(validateCtx), validatedToken)
					if freshErr != nil {
						return freshErr
					}
					if fresh == (core.Identity{}) || fresh.Method != validatedID.Method || fresh.Subject != validatedID.Subject ||
						fresh.ClientID != validatedID.ClientID || fresh.Human != validatedID.Human ||
						fresh.CanonicalScopes != validatedID.CanonicalScopes || fresh.AcceptedAudience != validatedID.AcceptedAudience ||
						fresh.PlatformClient != validatedID.PlatformClient || fresh.SignIn != validatedID.SignIn {
						return core.ErrForbidden
					}
					return nil
				})
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		}
	})
}

// crossOriginRefusal is the gate's 403 for a write the session cookie signs in
// from an origin it does not trust.
const crossOriginRefusal = "cross-origin request refused: writes signed in with the session cookie are accepted only from the dashboard's origin"

// unverified reports whether the gate refuses id for its email: a person who
// has not verified it, or an API key such a person made.
func (a *oryAuth) unverified(id core.Identity) bool {
	return a.requireVerifiedEmail && (id.Human && !id.EmailVerified || id.CreatorUnverified)
}

// logGateFailure records the cause of a 503 the gate answers, with the edge's
// request id (Rndr-Id, which the caller also gets back) so one failed call can
// be traced to its line (w32/m446). It names the route (loggedRoute) and the
// kind of credential, never the credential, the person or their email.
func logGateFailure(r *http.Request, answer, credentialKind string, err error) {
	log.Printf("auth: %s: rndr-id=%q %s credential=%s: %v", answer, edgeRequestID(r), loggedRoute(r), credentialKind, err)
}

// edgeRequestID is the edge's request id (Rndr-Id) for a log line, "-" when
// the request carries none.
func edgeRequestID(r *http.Request) string {
	if id := r.Header.Get("Rndr-Id"); id != "" {
		return id
	}
	return "-"
}

// authenticateBearer resolves a bearer to its identity and to the OAuth access
// token that proved it. An API key (apikeys.IsBearerKey) is exchanged for its
// token first; every other bearer is the token.
func (a *oryAuth) authenticateBearer(r *http.Request, bearer string) (core.Identity, string, error) {
	if a.keys != nil && apikeys.IsBearerKey(bearer) {
		return a.authenticateKey(r, bearer)
	}
	id, err := a.introspect(r, bearer)
	return id, bearer, err
}

// introspectFresh bypasses the positive token cache for durable credential
// minting. AuthorizeMintClass rechecks the platform-client registry; this
// companion check refreshes the bearer itself so a revoked token cannot mint an
// API key during introspectionTTL.
func (a *oryAuth) introspectFresh(r *http.Request, token string) (core.Identity, error) {
	a.cache.Delete(token)
	return a.introspect(r, token)
}

// introspect validates an OAuth2 token at Hydra's admin API. Returns the zero
// Identity for an inactive/unknown token, an error when Hydra is unreachable.
func (a *oryAuth) introspect(r *http.Request, token string) (core.Identity, error) {
	ctx := r.Context()
	if entry, ok := a.cache.Get(token); ok {
		if a.revocations != nil && entry.Identity.Method == "oauth2" {
			revokedAt, revoked, err := a.revocations.OAuthRevokedAt(ctx, entry.Identity.Subject, entry.Identity.ClientID)
			if err != nil {
				return core.Identity{}, err
			}
			// API keys are unique, disposable clients. Their durable marker is a
			// tombstone, not just a cache timestamp: an in-flight Hydra response
			// on another replica must not revive a key after membership exit.
			if revoked && !entry.Identity.Human {
				a.cache.Delete(token)
				return core.Identity{}, nil
			}
			if revoked && revokedAt.After(entry.CachedAt) {
				a.cache.Delete(token)
			} else {
				return entry.Identity, nil
			}
		} else {
			return entry.Identity, nil
		}
	}
	// A cache miss is the expensive event: it costs one Hydra round trip. Meter
	// it (w1/m67 F1) so a flood of DISTINCT invalid tokens — which defeats both
	// the positive cache and singleflight — cannot amplify into the shared
	// identity service. A legitimate caller pays at most one token per
	// credential per introspectionTTL.
	release, err := a.admission.admit(r)
	if err != nil {
		a.metrics.observeIntrospectionMiss(missShed)
		a.metrics.observeAuthShed(credentialBearer, err, a.admission.wasAuthenticated(r))
		return core.Identity{}, err
	}
	defer release()
	// Coalesce concurrent misses for the same token into one Hydra call, which
	// does not end with the request that started it. Every request waits for the
	// call to end, whether or not its caller stayed, so its admission slot
	// covers the whole call and a refused token is charged to its source.
	_, err, _ = a.group.Do(token, func() (any, error) {
		callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), core.LoadTimeout)
		defer cancel()
		return nil, a.introspectUpstream(callCtx, token)
	})
	if err != nil {
		a.metrics.observeIntrospectionMiss(missError)
		return core.Identity{}, err
	}
	// Read the cache instead of returning singleflight's shared value directly.
	// A revocation may have completed between the upstream call and this waiter
	// resuming; in that case invalidate deleted the entry and this request must
	// observe the token as inactive.
	if entry, ok := a.cache.Get(token); ok {
		a.metrics.observeIntrospectionMiss(missActive)
		a.admission.markAuthenticated(r)
		return entry.Identity, nil
	}
	a.metrics.observeIntrospectionMiss(missRefused)
	// The token was rejected upstream: charge this source (w1/m67 F1). Only
	// failures are metered, so a busy legitimate caller is never throttled while
	// a flood of distinct invalid tokens exhausts its budget within seconds.
	a.admission.penalize(r)
	return core.Identity{}, nil
}

// introspectUpstream performs the Hydra round trip and populates the cache;
// its only output channel is the cache — introspect re-reads it afterward so
// a concurrent revocation is always observed (see introspect's comment). The
// round trip itself runs lock-free (see revocationEpoch's doc comment); only
// the epoch snapshot at entry and the epoch check immediately before Put
// guard against a stale positive result racing a concurrent invalidate.
func (a *oryAuth) introspectUpstream(ctx context.Context, token string) error {
	epoch := a.revocationEpoch.Load()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		a.hydraAdminURL+"/admin/oauth2/introspect",
		strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Introspection only reads, so a call that lands on a keep-alive connection
	// Hydra's side already dropped is resent on a fresh one instead of
	// answering 503 auth upstream unavailable (w32/m446, as w4/695 did for
	// OpenFGA Checks).
	core.MarkReplayable(req)
	started := time.Now()
	resp, err := a.client.Do(req)
	if err != nil {
		a.metrics.observeHydraIntrospection(hydraError, time.Since(started))
		return err
	}
	defer core.DrainClose(resp)
	if resp.StatusCode != http.StatusOK {
		a.metrics.observeHydraIntrospection(hydraError, time.Since(started))
		return core.Err("hydra introspection returned " + resp.Status)
	}
	a.metrics.observeHydraIntrospection(hydraOK, time.Since(started))
	var out struct {
		Active   bool     `json:"active"`
		Sub      string   `json:"sub"`
		ClientID string   `json:"client_id"`
		Iss      string   `json:"iss"`
		Exp      float64  `json:"exp"`
		Aud      []string `json:"aud"`
		Scope    string   `json:"scope"`
		// Ext is the access token's session claims, set only by the
		// dashboard's consent acceptor (it holds Hydra admin); a client can
		// never write them. bex_sign_in is how the browser session that
		// consented signed in (w7/m465, docs/ADR012-auth.md §9b).
		Ext struct {
			SignIn string `json:"bex_sign_in"`
		} `json:"ext"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	if !out.Active {
		return nil
	}
	// Hydra may return sub=client_id for client_credentials tokens. A human
	// authorization/device token instead carries the end-user subject, distinct
	// from the OAuth client that obtained it. The class decides how strict the
	// audience rule below is, so it is computed before the check.
	human := out.Sub != "" && out.Sub != out.ClientID

	// Audience discipline (see the resource field): a token minted for another
	// resource must not authorize this one.
	if a.resource != "" && len(out.Aud) > 0 && !slices.Contains(out.Aud, a.resource) {
		return nil
	}

	grant, err := core.NormalizeOAuthGrant(out.Scope, out.Aud, out.ClientID, a.resource)
	if err != nil {
		log.Printf("auth: rejecting malformed OAuth grant from client %q: %v", out.ClientID, err)
		return nil
	}

	// Granular capabilities are mandatory for non-platform human OAuth clients
	// (w8/m27), independent of BEX_OAUTH_RESOURCE and of whether aud contains
	// the resource. An audience-less or identity-only third-party human token
	// must not hold full authority. Legacy bex.api (and identity-only grants)
	// remain compatibility-only for clients in the operator-owned platform registry.
	// Machine tokens never enter this branch. Registry membership is checked only
	// when the exemption is actually needed.
	platform := false
	needPlatform := human && !grant.HasGranular()
	emptyAudHuman := a.requireAudience && a.resource != "" && len(out.Aud) == 0 && human
	if needPlatform || emptyAudHuman {
		var err error
		platform, err = a.platformClient(ctx, out.ClientID)
		if err != nil {
			return err // Hydra unreachable => 503, never a silent downgrade
		}
	}
	if needPlatform && !platform {
		log.Printf("auth: rejecting non-granular token for human subject from non-platform client %q (w8/m27)", out.ClientID)
		return nil
	}
	if emptyAudHuman && !platform {
		log.Printf("auth: rejecting audience-less token for human subject from non-platform client %q (w1/m67 F1)", out.ClientID)
		return nil
	}
	// Issuer discipline (see the issuer field): a token from a different issuer
	// must not authorize this resource. Empty iss stays accepted.
	if a.issuer != "" && out.Iss != "" && out.Iss != a.issuer {
		return nil
	}
	subject := out.Sub
	if subject == "" {
		subject = out.ClientID
	}
	id := core.Identity{
		Subject:  subject,
		Method:   "oauth2",
		ClientID: out.ClientID,
		Human:    human,
	}
	if !human && a.revocations != nil {
		_, revoked, err := a.revocations.OAuthRevokedAt(ctx, subject, out.ClientID)
		if err != nil {
			return err
		}
		if revoked {
			return nil
		}
	}
	if a.requireVerifiedEmail && (human || a.emailVerification != nil) {
		if a.emailVerification == nil {
			return errEmailVerificationUnresolved
		}
		person, verified, err := a.emailVerification(ctx, subject)
		if err != nil || human && !person {
			return errEmailVerificationUnresolved
		}
		id.EmailVerified = human && verified
		id.CreatorUnverified = !human && person && !verified
	}
	if human {
		id.CanonicalScopes = grant.Scopes
		id.AcceptedAudience = grant.AcceptedAudience
		id.PlatformClient = platform
		// A machine key's sign-in is its Hydra client's stamp, read by the
		// gate; only a human token carries the consenting session's.
		id.SignIn = core.ParseSignIn(out.Ext.SignIn)
	}

	// Record last-used on the key this token was minted for (w4/m13). Keyed on
	// client_id (the API key's own id for client_credentials tokens), not the
	// subject — a user token's subject is the Kratos id, not a key. The callee
	// throttles + runs async and no-ops non-api-key clients, so this is cheap and
	// only fires on cache misses (≤ once per introspectionTTL per token).
	if a.touch != nil && out.ClientID != "" {
		a.touch(out.ClientID)
	}

	now := a.clock()
	expires := now.Add(introspectionTTL)
	if a.unverified(id) {
		expires = now.Add(a.unverifiedTTL)
	}
	if exp := time.Unix(int64(out.Exp), 0); out.Exp > 0 && exp.Before(expires) {
		expires = exp
	}
	// If a revocation ran anywhere during the RTT above, this result may be
	// stale (Hydra can still answer active=true for a token whose revoke
	// hasn't finished propagating server-side) — drop it rather than risk
	// resurrecting a just-revoked credential. The token simply misses the
	// cache on the next call and gets a fresh, authoritative introspection.
	//
	// The check and the Put below MUST happen in the same epochMu critical
	// section as one unit — a bare "Load, then Put" (no lock) leaves a gap
	// where invalidate's Add() can complete strictly between them, which
	// would let this stale result land anyway (found in review). epochMu is
	// held only for this instant (an atomic load + a map write, no I/O), so
	// it can never be the thing an in-flight invalidate blocks behind.
	a.epochMu.Lock()
	defer a.epochMu.Unlock()
	if a.revocationEpoch.Load() != epoch {
		return nil
	}
	a.cache.Put(token, cachedIdentity{Identity: id, CachedAt: now}, expires)
	return nil
}

// whoami validates an Ory session at Kratos' public API, forwarding the caller's
// session credential (cookie or X-Session-Token). Returns the zero Identity for a
// missing/expired session, an error when Kratos is unreachable.
func (a *oryAuth) whoami(r *http.Request) (core.Identity, signins.Session, error) {
	// Kratos sessions are not positively cached here, so every session request
	// waits for an upstream call and is metered as one (w1/m67 F1), shared or
	// not.
	release, admitErr := a.admission.admit(r)
	if admitErr != nil {
		a.metrics.observeAuthShed(credentialSession, admitErr, a.admission.wasAuthenticated(r))
		return core.Identity{}, signins.Session{}, admitErr
	}
	defer release()
	// Kratos is sent these two headers and nothing else of the request, so
	// requests that carry the same ones ask it the same question.
	cookie, token := r.Header.Get("Cookie"), r.Header.Get("X-Session-Token")
	asked := sha256.Sum256([]byte(cookie + "\x00" + token))
	// The request waits for its whoami to end, whether or not its caller stayed:
	// its admission slot then covers the whole call, and a refused session is
	// charged to its source. The wait is at most two client timeouts: the whoami
	// in flight when it arrived, and its own.
	answer, err := a.whoamis.Do(context.WithoutCancel(r.Context()), string(asked[:]), func(ctx context.Context) (whoamiAnswer, error) {
		return a.askKratos(ctx, cookie, token)
	})
	switch {
	case err != nil:
		return core.Identity{}, signins.Session{}, err
	case answer.refused:
		// Invalid/expired session: charge this source (w1/m67 F1). A legitimate
		// dashboard SSR pod, whose users all share its IP, is never charged
		// because its sessions authenticate.
		a.admission.penalize(r)
		return core.Identity{}, signins.Session{}, nil
	case answer.id == core.Identity{}:
		return core.Identity{}, signins.Session{}, nil
	}
	a.admission.markAuthenticated(r)
	return answer.id, answer.session, nil
}

// whoamiAnswer is Kratos's answer to one whoami: the session's identity and
// sign-in, nothing for an answer that names no identity, or refused for a
// session Kratos does not accept.
type whoamiAnswer struct {
	id      core.Identity
	session signins.Session
	refused bool
}

// askKratos sends Kratos one whoami with the session's cookie and token.
func (a *oryAuth) askKratos(ctx context.Context, cookie, token string) (whoamiAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.kratosURL+"/sessions/whoami", nil)
	if err != nil {
		return whoamiAnswer{}, err
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if token != "" {
		req.Header.Set("X-Session-Token", token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return whoamiAnswer{}, err
	}
	defer core.DrainClose(resp)
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return whoamiAnswer{refused: true}, nil
	case resp.StatusCode != http.StatusOK:
		return whoamiAnswer{}, core.Err("kratos whoami returned " + resp.Status)
	}
	var out struct {
		// The session's own id, when it authenticated and the device it
		// authenticated from: a new session is a sign-in (w9/m452).
		ID              string `json:"id"`
		AuthenticatedAt string `json:"authenticated_at"`
		// How the session signed in (w7/m465): a workspace that requires
		// Google login reads it, and a key this session creates is stamped
		// with it (docs/ADR012-auth.md §9b).
		AuthenticationMethods []core.KratosAuthMethod `json:"authentication_methods"`
		Devices               []struct {
			IPAddress string `json:"ip_address"`
			UserAgent string `json:"user_agent"`
		} `json:"devices"`
		Identity struct {
			ID     string `json:"id"`
			Traits struct {
				Email string `json:"email"`
				Name  string `json:"name"`
			} `json:"traits"`
			// verifiable_addresses carries Kratos's own verified-state for each
			// address, so bex can tell a not-yet-verified trait email apart from a
			// proven one (w1/m53) rather than trusting the raw trait.
			VerifiableAddresses []struct {
				Value    string `json:"value"`
				Verified bool   `json:"verified"`
			} `json:"verifiable_addresses"`
		} `json:"identity"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return whoamiAnswer{}, err
	}
	if out.Identity.ID == "" {
		return whoamiAnswer{}, nil
	}
	// traits.email is the standard Kratos identity schema's email field — the
	// address an invite must be sent to for this caller to accept it (w10/m1104).
	// traits.name is bex's optional display-name trait (w4/m25); "" when unset.
	email := strings.ToLower(out.Identity.Traits.Email)
	emailVerified := false
	for _, a := range out.Identity.VerifiableAddresses {
		if a.Verified && strings.EqualFold(a.Value, email) {
			emailVerified = true
			break
		}
	}
	// An unreadable time records no sign-in; it never fails the request.
	authenticatedAt, _ := time.Parse(time.RFC3339Nano, out.AuthenticatedAt)
	session := signins.Session{ID: out.ID, AuthenticatedAt: authenticatedAt}
	if len(out.Devices) > 0 {
		session.SourceIP, session.UserAgent = out.Devices[0].IPAddress, out.Devices[0].UserAgent
	}
	return whoamiAnswer{id: core.Identity{
		Subject:       out.Identity.ID,
		Method:        "session",
		Human:         true,
		Email:         email,
		EmailVerified: emailVerified,
		Name:          out.Identity.Traits.Name,
		SignIn:        core.SignInFromKratos(out.AuthenticationMethods),
		// CanonicalScopes / AcceptedAudience / PlatformClient stay zero: a
		// Kratos session is not a human-delegation OAuth grant.
	}, session: session}, nil
}

// signInSession is session as its sign-in row records it: from where the
// request that first carried it came, through the trusted proxies like every
// other audit row (w9/m450), and from the device Kratos recorded only when
// the request says nothing.
func signInSession(ctx context.Context, session signins.Session) signins.Session {
	if origin, ok := core.RequestOriginFrom(ctx); ok && (origin.SourceIP != "" || origin.UserAgent != "") {
		session.SourceIP, session.UserAgent = origin.SourceIP, origin.UserAgent
	}
	return session
}

// unauthorized answers 401 with the precomputed WWW-Authenticate challenge
// (RFC 9728 resource_metadata when discovery is configured — how an MCP client
// that hit the API unauthenticated finds the authorization server): the MCP
// endpoint's own for a request to one, the API's otherwise. An MCP endpoint's
// 401 has no body, as Render's MCP server answers every method (w37/053).
func (a *oryAuth) unauthorized(w http.ResponseWriter, r *http.Request) {
	challenge, ok := a.mcpChallenges[r.URL.Path]
	if !ok {
		challenge = a.challenge
	}
	w.Header().Set("WWW-Authenticate", challenge)
	if slices.Contains(mcpEndpointPaths, r.URL.Path) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	core.WriteErrStatus(w, http.StatusUnauthorized, "unauthorized")
}

const (
	// Two hours is Chromium's cache ceiling: it removes the round trip without
	// leaving an old policy cached for a full day after a future route change.
	corsMaxAge = "7200"
	// This is a reviewed browser-input allowlist, not a raw inventory of every
	// header mentioned in the process. Idempotency-Key reaches the authenticated
	// webhook resend route. X-Api-Key is deliberately absent: it is only set on
	// outbound model-provider requests by sshgateway/modelproxy, never read by an
	// inbound browser handler. Last-Event-ID is browser-owned too: EventSource
	// reconnects send it without a preflight, so advertising it would not affect
	// whether it reaches logs.
	corsAllowHeaders = "Authorization, Content-Type, Idempotency-Key, X-Session-Token"
)

// corsRoutes is the composed router topology that CORS consults. root delegates
// authenticated REST traffic through its method-less /v1/ mount, so delegated
// maps that root pattern to the actual REST mux where the method-qualified
// patterns live.
type corsRoutes struct {
	root      *http.ServeMux
	delegated map[string]*http.ServeMux
}

// routes reports whether the same muxes that will serve r accept method. This
// request-specific lookup is deliberately more precise than a global verb
// union: a preflight advertises only the requested method plus OPTIONS,
// and a future method starts working as soon as its route is registered. GET's
// implicit HEAD support comes from ServeMux.Handler itself.
func (c corsRoutes) routesMethod(r *http.Request, method string) bool {
	if c.root == nil {
		return false
	}
	probe := *r
	probe.Method = method
	_, pattern := c.root.Handler(&probe)
	if pattern == "" {
		return false
	}
	if mux := c.delegated[pattern]; mux != nil {
		_, pattern = mux.Handler(&probe)
		return pattern != ""
	}
	return true
}

func (c corsRoutes) allowMethods(r *http.Request) string {
	method := strings.TrimSpace(r.Header.Get("Access-Control-Request-Method"))
	if method == "" {
		method = r.Method
	}
	if method == http.MethodOptions || (!c.routesMethod(r, method) && !standardRESTMethod(method)) {
		return http.MethodOptions
	}
	return method + ", " + http.MethodOptions
}

// Standard REST methods may reach a routing error, which an allowed origin
// must be able to read. This does not register a route or authorize a request;
// unknown extension methods still require an actual route.
func standardRESTMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// withCORS adds CORS for a comma-separated allowlist of origins and answers
// preflight. Empty origins => no CORS headers (same-origin / server-to-server).
// The matched request Origin is echoed back; Allow-Credentials is required for
// the dashboard's Kratos-session cookie to be readable cross-origin.
//
// origins and its credentials are for the API alone. /mcp gets no CORS, as
// render-mcp-server configures none: every method, OPTIONS included, reaches
// the endpoint's own chain, so a request without a credential meets the gate's
// 401 and one with a credential mcp-go's 404 (w37/053). /mcp/cloud-agents gets
// Devin's, any origin and no credentials (admitDevinOrigin, w37/096), and so
// does its discovery document (w37/101). The root document and /mcp's get
// none: any method but GET and HEAD, OPTIONS included, meets the mux's 405 with
// Allow: GET, HEAD in the plain-text words mcp.render.com answers it with
// (w37/066). No first-party browser code fetches any of them.
func withCORS(origins string, routes corsRoutes) http.Handler {
	allowed := map[string]bool{}
	for _, o := range originList(origins) {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cloudAgentsMountPath:
			if !admitDevinOrigin(w, r, devinCORSEndpointExposed) || r.Method == http.MethodOptions && !admitDevinRequest(w, r) {
				return
			}
		case cloudAgentsMetadataPath:
			if !admitDevinOrigin(w, r, devinCORSExposed) {
				return
			}
		}
		if slices.Contains(mcpEndpointPaths, r.URL.Path) {
			serveMuxJSON(routes.root, w, r)
			return
		}
		if isProtectedResourceMetadata(r.URL.Path) {
			serveMuxWith(routes.root, w, r, func(w http.ResponseWriter, status int) {
				http.Error(w, strings.ToLower(http.StatusText(status)), status)
			})
			return
		}
		if len(allowed) > 0 {
			// Add, not Set: an outer middleware (withGzip) may already have
			// contributed Vary: Accept-Encoding, and Set would clobber it —
			// dropping the cache-safety header that keeps a shared cache from
			// handing a gzip body to an identity-only client (w9/m61, w9/044).
			w.Header().Add("Vary", "Origin")
			// allowMethods is requested-method-specific. Keep a shared
			// cache from reusing (for example) a DELETE preflight for PATCH.
			if r.Method == http.MethodOptions {
				w.Header().Add("Vary", "Access-Control-Request-Method")
			}
			if origin := r.Header.Get("Origin"); allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				if r.Method == http.MethodOptions {
					w.Header().Set("Access-Control-Allow-Headers", corsAllowHeaders)
					w.Header().Set("Access-Control-Allow-Methods", routes.allowMethods(r))
					w.Header().Set("Access-Control-Max-Age", corsMaxAge)
				}
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		serveMuxJSON(routes.root, w, r)
	})
}
