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

package deploys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// DeployHookTokenAnnotation persists the rotatable credential on the App CR.
	// An annotation keeps the feature available in both store-backed and CR-only
	// modes without changing the App CRD or involving the operator. Tenants never
	// receive Kubernetes credentials; bex-api is the only public reveal surface.
	DeployHookTokenAnnotation = "bex.co/deploy-hook-token"
	// DeployHookTokenDigestLabel is the non-secret lookup index for the token.
	// A URL credential is never a label value; its SHA-256 digest lets the API
	// server perform an exact selector instead of returning every tenant App.
	DeployHookTokenDigestLabel = "bex.co/deploy-hook-token-digest"
	deployHookTokenPrefix      = "dhk-"
	deployHookTokenBytes       = 32 // 256 bits; intentionally stronger than xid

	// The per-token budget is Render's deploy row, ten a minute per service
	// (w8/410): a token names one service, so it never refuses what the
	// service's bucket (Service.ServiceDeployRate) admits, and it bounds the
	// lookups a leaked token can drive before the service is known. It is
	// independent of BEX_RATE_LIMIT because hook requests have no caller identity.
	DefaultDeployHookRPM   = 10.0
	DefaultDeployHookBurst = 10

	deployHookLimiterIdle       = 10 * time.Minute
	deployHookLimiterSweepEvery = 5 * time.Minute
)

// DeployHookView is the identical REST/GraphQL/MCP management shape. URL is the
// credential: callers must handle it like an API key and avoid logging it.
type DeployHookView struct {
	URL string `json:"url"`
}

// newDeployHookToken mints a URL-safe, prefixed 256-bit credential. This is a
// secret rather than a resource id, so crypto/rand is the right primitive;
// internal/id's xid values are identifiers and provide only 96 bits.
func newDeployHookToken() (string, error) {
	b := make([]byte, deployHookTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("mint deploy-hook token: %w", err)
	}
	return deployHookTokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func validDeployHookToken(token string) bool {
	raw, ok := strings.CutPrefix(token, deployHookTokenPrefix)
	if !ok {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	return err == nil && len(b) == deployHookTokenBytes
}

func deployHookTokenEqual(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func deployHookTokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	// Kubernetes label values must begin and end with an alphanumeric byte.
	// Unpadded base32 preserves the full digest in 52 label-safe characters;
	// raw URL-base64 can begin with '-' or '_' and makes the App patch invalid.
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:])
}

// legacyDeployHookPath is where bex served hooks before Render's URL shape
// (w4/m991): hooks already pasted into CI keep working there.
const legacyDeployHookPath = "/v1/deploy-hooks"

// deployHookPathService reads a hook request's path: Render's
// /deploy/{serviceId} (serviceID is the id the URL names) or the legacy path
// (serviceID empty). Any other path is not a hook.
func deployHookPathService(path string) (serviceID string, ok bool) {
	if path == legacyDeployHookPath {
		return "", true
	}
	id, found := strings.CutPrefix(path, "/deploy/")
	if !found || id == "" || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

func (s *Service) deployHookURL(serviceID, token string) string {
	// Render's shape: https://api.render.com/deploy/srv-…?key=… (w4/m991).
	path := "/deploy/" + url.PathEscape(serviceID) + "?key=" + url.QueryEscape(token)
	if base := strings.TrimRight(s.DeployHookBaseURL, "/"); base != "" {
		return base + path
	}
	return path
}

// GetDeployHook returns (and lazily mints) a service's stable deploy-hook URL.
// Reading this credential requires the same sensitive-read relation as database
// connection strings. Lazy minting avoids touching every existing App at once.
func (s *Service) GetDeployHook(ctx context.Context, service string) (DeployHookView, error) {
	// codex round-7 F3 (completing the fix): this verb HANDS OUT a deploy-hook
	// URL, and that URL is a durable bearer credential that authenticates on its
	// own at the open DeployHookHandler sink — no dependence on the caller that
	// obtained it. So the same credential-class rule the API-key and SSH-key
	// mints carry applies here: a machine (client_credentials) token or a
	// consented third-party client must not walk away with a capability that
	// outlives its own revocation. Gating only RegenerateDeployHook would be
	// theatre — an attacker does not need a FRESH token, just a working one, and
	// on a service that never had a hook this read is itself the mint.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return DeployHookView{}, err
	}
	a, err := s.AuthorizeApp(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return DeployHookView{}, err
	}
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return DeployHookView{}, err
	}
	token, err := s.writeDeployHookToken(ctx, a, false)
	if err != nil {
		return DeployHookView{}, err
	}
	return DeployHookView{URL: s.deployHookURL(core.AppPublicID(a), token)}, nil
}

// RegenerateDeployHook atomically replaces the service's credential. Requests
// that resolve the old URL after this patch completes see no match and 404.
//
// SECURITY (codex #1): rotation RETURNS a fresh bearer secret, so it must be
// restricted to the same developer-and-up tier that gates reading the hook
// (GetDeployHook's can_view_sensitive) — not the weaker can_operate a contributor
// holds. It gates on can_create rather than can_view_sensitive because rotation is
// a state-changing WRITE (it must stay in the service events feed as
// deploy_hook_regenerated); can_view_sensitive would reclassify it as a read and
// drop the allowed rotation from the feed. Both relations deny contributors, so
// a role gets the same answer from either. Their OAuth scopes differ, so the
// verb asks a token for GetDeployHook's bex.sensitive as well.
func (s *Service) RegenerateDeployHook(ctx context.Context, service string) (DeployHookView, error) {
	// codex round-7 F3 (completing the fix): rotation returns a fresh durable
	// bearer, so the credential CLASS of the caller matters and not just the
	// relation — see GetDeployHook for the full reasoning.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return DeployHookView{}, err
	}
	if err := s.RequireVerbCapability(ctx, core.RelCanViewSensitive); err != nil {
		return DeployHookView{}, err
	}
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, service)
	if err != nil {
		return DeployHookView{}, err
	}
	if err := s.AuthorizeAppFresh(ctx, core.RelCanCreate, a); err != nil {
		return DeployHookView{}, err
	}
	token, err := s.writeDeployHookToken(ctx, a, true)
	if err != nil {
		return DeployHookView{}, err
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbRegenerateDeployHook)
	return DeployHookView{URL: s.deployHookURL(core.AppPublicID(a), token)}, nil
}

// writeDeployHookToken returns the current token unless rotate is true. The
// optimistic-lock merge prevents concurrent first reads from returning two
// different URLs: a loser refetches and returns the winner's token.
func (s *Service) writeDeployHookToken(ctx context.Context, a *appv1alpha1.App, rotate bool) (string, error) {
	for range 5 {
		var token string
		if !rotate {
			token = a.Annotations[DeployHookTokenAnnotation]
			if validDeployHookToken(token) && a.Labels[DeployHookTokenDigestLabel] == deployHookTokenDigest(token) {
				return token, nil
			}
		}
		if !validDeployHookToken(token) || rotate {
			var err error
			token, err = newDeployHookToken()
			if err != nil {
				return "", err
			}
		}
		base := client.MergeFromWithOptions(a.DeepCopy(), client.MergeFromWithOptimisticLock{})
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		a.Annotations[DeployHookTokenAnnotation] = token
		if a.Labels == nil {
			a.Labels = map[string]string{}
		}
		a.Labels[DeployHookTokenDigestLabel] = deployHookTokenDigest(token)
		if err := s.Client.Patch(ctx, a, base); err == nil {
			return token, nil
		} else if !apierrors.IsConflict(err) {
			return "", err
		}
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return "", err
		}
		// A rotate that lost a conflict still must replace the value it refetched;
		// a lazy mint returns the concurrent winner on the next loop iteration.
	}
	return "", fmt.Errorf("rotate deploy-hook token: too many concurrent App updates")
}

// BackfillDeployHookTokenDigests migrates pre-index Apps before the public hook
// route starts serving. It performs the one intentional cluster-wide list at
// startup, then patches only Apps that already carry a valid hook credential.
// Conflicts are retried and recompute the digest from the latest token, making
// concurrent replicas and rotations safe.
func BackfillDeployHookTokenDigests(ctx context.Context, cl client.Client) error {
	var list appv1alpha1.AppList
	if err := cl.List(ctx, &list); err != nil {
		return fmt.Errorf("list Apps for deploy-hook index backfill: %w", err)
	}
	for i := range list.Items {
		a := list.Items[i].DeepCopy()
		for range 5 {
			token := a.Annotations[DeployHookTokenAnnotation]
			if !validDeployHookToken(token) {
				break
			}
			digest := deployHookTokenDigest(token)
			if a.Labels[DeployHookTokenDigestLabel] == digest {
				break
			}
			base := client.MergeFromWithOptions(a.DeepCopy(), client.MergeFromWithOptimisticLock{})
			if a.Labels == nil {
				a.Labels = map[string]string{}
			}
			a.Labels[DeployHookTokenDigestLabel] = digest
			if err := cl.Patch(ctx, a, base); err == nil {
				break
			} else if !apierrors.IsConflict(err) {
				return fmt.Errorf("backfill deploy-hook index for %s/%s: %w", a.Namespace, a.Name, err)
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(a), a); err != nil {
				return fmt.Errorf("refetch App during deploy-hook index backfill: %w", err)
			}
		}
		if token := a.Annotations[DeployHookTokenAnnotation]; validDeployHookToken(token) && a.Labels[DeployHookTokenDigestLabel] != deployHookTokenDigest(token) {
			return fmt.Errorf("backfill deploy-hook index for %s/%s: too many concurrent updates", a.Namespace, a.Name)
		}
	}
	return nil
}

// appForDeployHookToken resolves a credential without an identity. Unknown,
// malformed, and stale tokens intentionally collapse to the same 404.
func (s *Service) appForDeployHookToken(ctx context.Context, token string) (*appv1alpha1.App, error) {
	if !validDeployHookToken(token) {
		return nil, core.ErrNotFound
	}
	// Apps span tenant namespaces, so the selector is cluster-scoped but indexed:
	// the apiserver returns only the digest match rather than every tenant App.
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, client.MatchingLabels{
		DeployHookTokenDigestLabel: deployHookTokenDigest(token),
	}); err != nil {
		return nil, err
	}
	for i := range list.Items {
		want := list.Items[i].Annotations[DeployHookTokenAnnotation]
		if validDeployHookToken(want) && deployHookTokenEqual(token, want) {
			return list.Items[i].DeepCopy(), nil
		}
	}
	return nil, core.ErrNotFound
}

// DeployHookRateLimiter is a token-keyed bucket. Keys are SHA-256 digests so
// the raw credential is not retained in the limiter map or shared store. When
// SetSharedStore is wired (w8/m579), all bex-api replicas share one budget in
// control-plane Postgres and fall back fail-open to local buckets on outage.
type DeployHookRateLimiter struct {
	*core.KeyedRateLimiter[[sha256.Size]byte]
	// Now supplies the current time; nil => time.Now.
	Now func() time.Time
}

// NewDeployHookRateLimiter constructs a per-token limiter. Non-positive rpm
// disables it (nil), matching the main API limiter's constructor contract.
func NewDeployHookRateLimiter(rpm float64, burst int) *DeployHookRateLimiter {
	inner := core.NewKeyedRateLimiter[[sha256.Size]byte](rpm, burst, deployHookLimiterIdle, deployHookLimiterSweepEvery)
	if inner == nil {
		return nil
	}
	return &DeployHookRateLimiter{KeyedRateLimiter: inner}
}

// SetSharedStore backs the deploy-hook per-token buckets with a cross-replica
// RateLimitStore under namespace "deployhook:token".
func (rl *DeployHookRateLimiter) SetSharedStore(store core.RateLimitStore) {
	if rl == nil {
		return
	}
	rl.KeyedRateLimiter.SetSharedStore(store, "deployhook:token", func(digest [sha256.Size]byte) string {
		return hex.EncodeToString(digest[:])
	})
}

func (rl *DeployHookRateLimiter) clock() time.Time {
	if rl != nil && rl.Now != nil {
		return rl.Now()
	}
	return time.Now()
}

// reserve returns the post-take token bucket state, whether a request may
// proceed, and when denied the delay until the next token is available.
func (rl *DeployHookRateLimiter) reserve(ctx context.Context, h http.Header, token string) (core.RateLimitBucketState, bool, time.Duration) {
	if rl == nil {
		return core.RateLimitBucketState{}, true, 0
	}
	states, wait, _ := core.TakeRateLimitBuckets(ctx, rl.clock(), 1, rl.Handle(sha256.Sum256([]byte(token))))
	var state core.RateLimitBucketState
	if len(states) > 0 {
		state = states[0]
	}
	if wait > 0 {
		core.SetRateLimitHeaders(h, true, states...)
		return state, false, wait
	}
	core.SetRateLimitHeaders(h, false, states...)
	return state, true, 0
}

// DeployHookHandler serves the open credential-gated endpoint. It accepts GET
// and POST like Render, supports Render's `ref` commit query parameter and
// `imgURL` image override, and returns Render's {deploy:{id}} success envelope
// when the deploy starts at once, or Render's bare 202 when it waits.
func (s *Service) DeployHookHandler() http.Handler {
	limiter := s.DeployHookLimiter
	if limiter == nil {
		limiter = NewDeployHookRateLimiter(DefaultDeployHookRPM, DefaultDeployHookBurst)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// GET is deliberately mutating for Render/curl compatibility. Never let a
		// browser or intermediary cache the credential-bearing request or replay a
		// stale success without actually starting another deploy.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		serviceID, ok := deployHookPathService(r.URL.Path)
		if !ok {
			core.WriteErr(w, core.ErrNotFound)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			core.WriteErrStatus(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		// Query parameters are explicitly dropped from Traefik access logs. Keeping
		// the credential out of RequestPath prevents it from reaching either the
		// raw edge log or the tenant request-log pipeline (finding 25).
		token := r.URL.Query().Get("key")
		// Render: `key` is "Required. If it's missing, the response is 401. If
		// it's invalid, the response is 404" (w4/689). Answered before the
		// limiter, so every keyless caller does not share the empty key's bucket
		// and get a 429 for what is a missing credential.
		if token == "" {
			core.WriteErrStatus(w, http.StatusUnauthorized, "deploy hook key is required")
			return
		}
		tokenState, ok, retry := limiter.reserve(r.Context(), w.Header(), token)
		if !ok {
			writeDeployHookRateLimited(w, retry)
			return
		}
		a, err := s.appForDeployHookToken(r.Context(), token)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// Render's URL names the service, and a key opens only that service:
		// another service's key is as unknown as a mistyped one.
		if serviceID != "" && core.AppPublicID(a) != serviceID {
			core.WriteErr(w, core.ErrNotFound)
			return
		}
		if !s.reserveServiceDeploy(r.Context(), w, a, tokenState) {
			return
		}
		// Render: "Deploying a specific commit through the Dashboard or a
		// deploy hook disables auto-deploys" (w4/m431), so a ref pins the
		// commit and turns auto-deploy off in the same write.
		ref := r.URL.Query().Get("ref")
		params := TriggerParams{
			CommitID:          ref,
			ImageURL:          r.URL.Query().Get("imgURL"),
			DisableAutoDeploy: ref != "",
		}
		// Validation first, in triggerFetched's own order (deleting, then
		// validateTrigger), as the authenticated Trigger verb's: a suspended
		// service, a ref this service cannot build, or an unusable imgURL is
		// refused on its own merits, never masked by the billing refusal a
		// valid hook meets below. Both checks are pure reads of the fetched
		// App and the query params, so triggerFetched re-judging them on the
		// same App cannot diverge. The token already named this service, so
		// the refusal discloses nothing the non-enforced path would not.
		if err := core.NotFoundIfDeleting(a); err != nil {
			core.WriteErr(w, inHookVocabulary(err))
			return
		}
		if err := s.validateTrigger(core.AppPublicName(a), a, params); err != nil {
			core.WriteErr(w, inHookVocabulary(err))
			return
		}
		// codex #6: enforce the same billing lifecycle gate as the authenticated
		// Trigger verb — a delinquent workspace must not trigger builds via an
		// unguessable deploy-hook URL.
		if err := s.RequireBillingMutation(r.Context(), a.Labels[core.LabelTenant]); err != nil {
			core.WriteErr(w, err)
			return
		}
		d, err := s.triggerFetched(r.Context(), core.AppPublicName(a), a, params, store.TriggerDeployHook)
		if err != nil {
			core.WriteErr(w, inHookVocabulary(err))
			return
		}
		// Render's Wait overlap policy (w4/635): a call that lands in the
		// latest-pending slot behind a deploy in progress answers 202 with no
		// deploy id, "Render will start a new deploy after the current one
		// completes"; a later call replaces it there.
		if d.Status == store.DeployQueued {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		core.WriteJSON(w, http.StatusOK, map[string]any{
			"deploy": map[string]string{"id": d.ID},
		})
	})
}

// reserveServiceDeploy spends one token of the hook's service from Render's
// deploy row, the bucket its REST deploys spend too, and answers the hook's
// 429 when it is empty. The headers then report the tighter of that bucket and
// the token's own, which reserve already spent.
func (s *Service) reserveServiceDeploy(ctx context.Context, w http.ResponseWriter, a *appv1alpha1.App, tokenState core.RateLimitBucketState) bool {
	bucket := s.ServiceDeployRate.Handle(core.AppPublicID(a))
	if bucket.IsZero() {
		return true
	}
	now := time.Now()
	if s.RateLimitNow != nil {
		now = s.RateLimitNow()
	}
	states, wait, _ := core.TakeRateLimitBuckets(ctx, now, 1, bucket)
	if wait > 0 {
		core.SetRateLimitHeaders(w.Header(), true, states...)
		writeDeployHookRateLimited(w, wait)
		return false
	}
	if tokenState.Burst > 0 {
		states = append(states, tokenState)
	}
	core.SetRateLimitHeaders(w.Header(), false, states...)
	return true
}

// writeDeployHookRateLimited answers a refused hook call: Retry-After in whole
// seconds, at least one, and the hook's 429 body.
func writeDeployHookRateLimited(w http.ResponseWriter, retry time.Duration) {
	seconds := max(1, int(math.Ceil(retry.Seconds())))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	core.WriteJSON(w, http.StatusTooManyRequests, map[string]any{
		"id":      "rate_limited",
		"message": "deploy hook rate limit exceeded; see Retry-After header",
	})
}

// hookFieldNames maps the trigger body's field names onto the hook's query
// parameters, which the hook passes through as CommitID and ImageURL.
var hookFieldNames = strings.NewReplacer("commitId", "ref", "imageUrl", "imgURL")

// inHookVocabulary renames the trigger's field names in a bad-request message,
// and the parameter an unknown commit names, to the hook parameters the
// caller actually sent (w8/141, w8/280). The rule text and
// status are unchanged, and the authenticated surfaces keep their own names.
func inHookVocabulary(err error) error {
	var coded *core.CodedError
	if errors.As(err, &coded) && coded.Code == commitNotFoundCode {
		return core.NewNotFoundError(coded.Code, hookFieldNames.Replace(coded.Error()), map[string]any{"field": "ref"})
	}
	if !errors.Is(err, core.ErrBadRequest) {
		return err
	}
	return renamedError{err: err, msg: hookFieldNames.Replace(err.Error())}
}

type renamedError struct {
	err error
	msg string
}

func (e renamedError) Error() string { return e.msg }
func (e renamedError) Unwrap() error { return e.err }
