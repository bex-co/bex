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

// Package core is the leaf kernel every bex-api feature package imports: the
// shared Base (apiserver-thin client + namespace + clock + authorization gate),
// the caller Identity, the cross-feature error sentinels, and the HTTP/cache
// primitives the Ory-bound clients share. It imports the CRD types but no other
// bex package, and never the composition root — features depend on core, the
// root depends on features + core, so there is no import cycle.
package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const CodeAccountDeletionPending = "ACCOUNT_DELETION_PENDING"

// The domain error sentinels every feature returns and the REST adapter maps to
// status codes (see WriteErr). Shared here so one WriteErr can map them all and
// the surfaces stay authorization/error identical.
var (
	// ErrNotFound is returned when a resource does not exist. Its text is
	// neutral: it once read "app not found", which every 404 inherited — a
	// missing deploy on a real service read as a missing service (w8/021).
	// Use NotFound to name the resource. It is coded NOT_FOUND on every
	// surface, so a client decides on the code, not on "not found" in the
	// wording (w5/m130).
	ErrNotFound error = &CodedError{Code: NotFoundCode, msg: "not found"}
	// ErrNotInNamedWorkspace is the 404 for a resource that exists, but in
	// another workspace than the one the request names (ADR072's by-id matrix,
	// w5/086). It answers exactly like ErrNotFound; a caller that skips
	// genuinely missing rows tells the two apart with errors.Is.
	ErrNotInNamedWorkspace error = &CodedError{Code: NotFoundCode, sentinel: ErrNotFound, msg: "not found"}
	// ErrUnavailable is the class every "…Unavailable" sentinel below belongs to:
	// the verb exists but its backing dependency isn't wired. WriteErr maps the
	// class once (503) instead of naming each sentinel, so a feature declaring a
	// new one through Unavailable is mapped without editing this leaf package —
	// which is what let internal/projects and internal/environments delete their
	// package-local 503 shims. The members/jobs/blueprint sentinels are opted in
	// too: they answered 500 while api/server.go and jobs' own RegisterREST doc
	// promised 503, so the status change fixes a documented contract rather than
	// breaking one (see the REST tests in those packages).
	ErrUnavailable = errors.New("service unavailable")
	// ErrLogsUnavailable is returned by the logs verbs when no pod-log source is
	// wired (adapters surface it as 503, not 404 — the App exists, the source
	// doesn't).
	ErrLogsUnavailable error = NewUnavailableError("LOGS_UNAVAILABLE", "logs source not configured", nil)
	// ErrLogStoreUnavailable is returned by the logs verbs when a caller asks for
	// something only the durable log store can answer — request logs, or a
	// structured filter (level/statusCode/method/path/host) — while bex-api runs
	// in pod-log fallback mode (BEX_LOKI_URL unset). Adapters surface it as 503:
	// refusing beats silently ignoring the filter and returning unfiltered lines
	// (docs/ADR010-observability.md § Log filters).
	ErrLogStoreUnavailable error = NewUnavailableError("LOG_STORE_UNAVAILABLE", "request logs and structured log filters require the durable log store", nil)
	// ErrMetricsUnavailable is returned by the metrics verbs when the backend a
	// metric needs isn't wired (adapters surface it as 503).
	ErrMetricsUnavailable error = NewUnavailableError("METRICS_UNAVAILABLE", "metrics source not configured", nil)
	// ErrAPIKeysUnavailable is returned by the api-key verbs when no store is wired.
	ErrAPIKeysUnavailable = Unavailable("api-key store not configured")
	// ErrSSHKeysUnavailable is returned by the SSH-key verbs when the control-plane
	// store is not wired. SSH authentication cannot safely degrade to an in-memory
	// key registry because a restart would revoke access unpredictably.
	ErrSSHKeysUnavailable = Unavailable("ssh-key store not configured")
	// ErrSecretsUnavailable is returned by the env-vars verbs when no secret store
	// is wired (BEX_OPENBAO_URL unset); adapters surface it as 503.
	ErrSecretsUnavailable error = NewUnavailableError("SECRETS_UNAVAILABLE", "secret store not configured", nil)
	// ErrSecretsStoreFailed is a configured store failing a read or write
	// (w4/404): the same SECRETS_UNAVAILABLE code, but it must not claim the
	// store is "not configured". It unwraps to ErrSecretsUnavailable so
	// errors.Is callers keep matching, and HideCause logs the real cause.
	ErrSecretsStoreFailed error = &CodedError{Code: "SECRETS_UNAVAILABLE", sentinel: ErrSecretsUnavailable, msg: "the secret store could not be read; try again"}
	// ErrWorkspacesUnavailable is returned by the workspace verbs when the
	// control-plane store isn't wired (bex-api running without BEX_CP_DB_URI);
	// adapters surface it as 503 (the owners read API exists, the backing store
	// doesn't).
	ErrWorkspacesUnavailable = Unavailable("workspaces store not configured")
	// ErrIdentityLookupFailed reports that the identity provider could not be
	// read for some subjects, so their absence says nothing about whether
	// they have an address (w5/m136).
	ErrIdentityLookupFailed = Unavailable("identity provider lookup failed")
	// ErrDeploysUnavailable is returned by the deploy-history verbs when the
	// control-plane store isn't wired (BEX_CP_DB_URI unset); adapters surface it
	// as 503 — deploy history has no CR-only equivalent to fall back to.
	ErrDeploysUnavailable = Unavailable("deploy history store not configured")
	// ErrSandboxesUnavailable is returned by the sandbox verbs when the
	// OpenSandbox lifecycle client isn't wired (BEX_OPENSANDBOX_URL unset);
	// adapters surface it as 503 (pillar 5, ADR042/w3/m32).
	ErrSandboxesUnavailable = Unavailable("sandbox runtime not configured")
	// ErrAgentSessionsUnavailable is the stable, coded refusal when the agent-
	// session feature itself is not wired. Keep this sentinel as the legacy
	// errors.Is target, but do not use it for a configured dependency outage or
	// snapshot-store fault: callers need to tell operator action from retryable
	// failure without matching human copy (w4/m89).
	ErrAgentSessionsUnavailable error = NewUnavailableError(
		AgentSessionNotConfiguredCode,
		"agent sessions are not configured",
		nil,
	)
	// ErrBadRequest is returned for invalid caller input (adapters map it to 400).
	ErrBadRequest = errors.New("bad request")
	// ErrForbidden is returned when the caller lacks the permission a verb requires
	// (adapters map it to 403; distinct from the auth gate's 401). It carries the
	// code FORBIDDEN on every surface, so a client can branch on the code rather
	// than the wording (w5/m128). A more specific refusal (NewForbiddenError)
	// wraps it and keeps its own code.
	ErrForbidden error = &CodedError{Code: "FORBIDDEN", msg: "forbidden"}
	// errConnectedApp is a class gate's refusal of an app a person connected
	// over OAuth, and errUnattributedKey the export gate's of an API key with
	// no recorded creator (ADR012 §7). Each keeps ErrForbidden's code and says
	// what the caller can do instead: no role would change the answer.
	errConnectedApp error = &CodedError{Code: "FORBIDDEN", sentinel: ErrForbidden,
		msg: "apps connected with OAuth cannot do this; use the bex dashboard or CLI"}
	errUnattributedKey error = &CodedError{Code: "FORBIDDEN", sentinel: ErrForbidden,
		msg: "this API key has no recorded creator, which this action needs; create a new API key"}
	// ErrAPIKeyRefused refuses an API key where no key may act, whatever its
	// permissions (ADR024 I4): the mint gate's answer, and the key-grant
	// gate's to a scoped key there, which must not be told that a key with
	// All would do (w34-routine/555).
	ErrAPIKeyRefused error = &CodedError{Code: "FORBIDDEN", sentinel: ErrForbidden,
		msg: "API keys cannot do this; use the bex dashboard, or the CLI signed in as yourself"}
	// ErrConflict is returned when a verb refuses because of the resource's
	// current state (e.g. triggering a deploy on a suspended service); adapters
	// map it to 409.
	ErrConflict = errors.New("conflict")
	// ErrServiceReplaced refuses a write whose service was deleted, or deleted
	// and recreated under its name, since the request read it: an App at that
	// name now is another service, which the write must not touch (w5/118,
	// w5/157). It is a conflict.
	ErrServiceReplaced = fmt.Errorf("%w: the service changed since this request read it; refresh and retry", ErrConflict)
	// ErrAuthzUnavailable is returned when a wired authorization checker cannot be
	// consulted — requests fail closed (503), never pass through.
	ErrAuthzUnavailable = Unavailable("authorization service unavailable")
	// errAuthzAbandoned is ErrAuthzUnavailable, text included, for a check that
	// ended because its caller went away. It is context.Canceled too, so
	// WriteErr answers it as the hang-up it is (w37/100).
	errAuthzAbandoned error = &sentenceErr{sentinel: errors.Join(ErrAuthzUnavailable, context.Canceled), msg: ErrAuthzUnavailable.Error()}
	// ErrUsageUnavailable is returned by the usage verb when the store isn't
	// wired (BEX_CP_DB_URI unset); adapters surface it as 503.
	ErrUsageUnavailable = Unavailable("usage unavailable")
	// ErrBillingUnavailable is returned by the customer-billing verbs, the
	// paid-intent gate and workspace creation when Stripe is disabled or cannot
	// be reached, or a billing record cannot be read: billing fails closed as
	// one unit. It is deliberately distinct from ErrUsageUnavailable: advisory
	// usage remains available while hosted Checkout, Portal, and payment
	// readiness fail closed.
	ErrBillingUnavailable = Unavailable("billing integration unavailable")
	// ErrBillingEnforced blocks new billable work and tenant-driven resumes
	// while the durable dunning lifecycle owns reversible suspension.
	ErrBillingEnforced = errors.New("workspace billing enforcement is active")
	// ErrPaymentRequired blocks a paid-tier create or plan change until the
	// workspace has completed hosted payment-method setup. It is distinct from
	// dunning enforcement: free-tier and non-plan mutations remain available.
	ErrPaymentRequired = errors.New("payment method required")
	// ErrGone is returned by a verb bex deliberately does not serve: the route
	// stays registered so a Render client gets a named refusal instead of a bare
	// 404, but the operation itself is off-roadmap and retrying cannot succeed
	// (adapters map it to 410).
	ErrGone = errors.New("gone")
	// ErrTooLarge is the class of a request whose payload exceeds a verb's own
	// byte limit, such as an agent attachment over its cap (ADR095 D8);
	// adapters map it to 413. Use NewTooLargeError so the refusal is coded.
	ErrTooLarge = errors.New("payload too large")
	// ErrTooManyRequests is the class of a request refused because a bound on
	// concurrent work is full, such as a sandbox group at its concurrency limit
	// (Render answers 429 there, w22/m311); adapters map it to 429. It is not a
	// rate limit: waiting does not clear it, finishing or suspending other work
	// does. A coded refusal that a wait does clear uses it too, with the time
	// to wait for in its params (a workspace's daily 2FA reminders, w1/m647).
	// Use NewTooManyRequestsError so the refusal is coded.
	ErrTooManyRequests = errors.New("too many requests")
	// ErrAuditUnavailable is returned by the audit-log read verb when the
	// control-plane store isn't wired (BEX_CP_DB_URI unset); adapters surface it
	// as 503 — omitted, not faked (the deploy-history/env-vars precedent).
	ErrAuditUnavailable error = NewUnavailableError("AUDIT_LOG_UNAVAILABLE", "audit log store not configured", nil)
	// ErrGitHubUnavailable is returned by the git-connect verbs when the GitHub
	// App is not configured (BEX_GITHUB_APP_* unset) or the control-plane store
	// isn't wired (BEX_CP_DB_URI unset) — adapters surface it as 503
	// (docs/ADR026-github-integration.md).
	ErrGitHubUnavailable error = NewUnavailableError("GITHUB_UNAVAILABLE", "github integration not configured", nil)
	// ErrEventsUnavailable is returned by the service-events feed when the
	// control-plane store isn't wired (BEX_CP_DB_URI unset); adapters surface it
	// as 503. BOTH of the feed's sources (deploys, audit_events) are control-plane
	// tables, so there is no CR-only feed to degrade to — omitted, not faked
	// (w3/m7, the deploy-history precedent).
	ErrEventsUnavailable = Unavailable("events store not configured")
	// ErrNotificationsUnavailable is returned by the notification-settings verbs
	// when the control-plane store isn't wired (BEX_CP_DB_URI unset); adapters
	// surface it as 503 (w3/m9, the deploy-history precedent).
	ErrNotificationsUnavailable = Unavailable("notification settings store not configured")
	// ErrPushUnavailable is returned when a caller attempts to register a push
	// destination while the server transport is deliberately disabled. Reading
	// notification preferences and supervision remains available.
	ErrPushUnavailable = Unavailable("mobile push transport not configured")
	// ErrWebPushUnavailable is returned when a caller attempts to register a
	// browser push subscription while VAPID is unset. Native push and email
	// remain independently available.
	ErrWebPushUnavailable = Unavailable("browser web push transport not configured")
	// ErrRegistryCredentialsUnavailable is returned by the registry-credentials
	// verbs when the control-plane store (BEX_CP_DB_URI) or the secret store
	// (BEX_OPENBAO_URL) isn't wired — either is required, since a credential's
	// metadata lives in one and its secret in the other; adapters surface it
	// as 503.
	ErrRegistryCredentialsUnavailable = Unavailable("registry credential store not configured")
	// ErrWebhooksUnavailable is returned by the outbound-webhook verbs when the
	// control-plane store isn't wired (BEX_CP_DB_URI unset); adapters surface it
	// as 503 (w3/m11, the deploy-history precedent) — both the endpoint registry
	// and the delivery queue are control-plane tables, so there is nothing to
	// degrade to.
	ErrWebhooksUnavailable = Unavailable("webhook store not configured")
	// ErrCLITelemetryUnavailable is returned by the CLI-telemetry ingest verb
	// (POST /v1/cli-telemetry-events) when the control-plane store
	// (BEX_CP_DB_URI) isn't wired; adapters surface it as 503 (w5/m92).
	ErrCLITelemetryUnavailable = Unavailable("cli telemetry store not configured")
	// ErrLogoutUnavailable is returned by the CLI-logout revoke verb
	// (POST /v1/oauth/revoke) when the Hydra admin endpoint that clears a human's
	// consent chain is unwired (BEX_HYDRA_ADMIN_URL unset) or unreachable;
	// adapters surface it as 503. It exists so /v1/oauth/revoke — a Render-shaped
	// REST endpoint — speaks the one Render error dialect on every branch (w9/m38,
	// w9/008), unlike the RFC 8628 device endpoints whose OAuth-shaped bodies the
	// CLI parses as token responses.
	ErrLogoutUnavailable = Unavailable("logout revocation service unavailable")
	// ErrShellUnavailable is returned by the Web Shell ticket verb when the
	// browser-terminal transport is not configured (BEX_SHELL_TICKET_SECRET or
	// BEX_SHELL_WS_URL unset); adapters surface it as 503. Native `ssh` is
	// unaffected — the copy-ready command still works (docs/ADR035-ssh.md
	// § Browser Web Shell).
	ErrShellUnavailable error = NewUnavailableError("SHELL_UNAVAILABLE", "web shell transport not configured", nil)
)

// sentenceErr is an error whose text is its message alone while it reports
// membership in its sentinel's class: errors.Is, WriteErr's status and
// IsPublicError treat it as that sentinel, but its text does not lead with the
// sentinel's ("bad request: ", "conflict: "), and it carries no code for
// MCPError to put in front (Is matches the sentinel without Unwrap exposing a
// coded sentinel's *CodedError). It is a pointer type so two sentinels that
// happen to share a message stay distinct under errors.Is, exactly like
// errors.New.
type sentenceErr struct {
	sentinel error
	msg      string
}

func (e *sentenceErr) Error() string        { return e.msg }
func (e *sentenceErr) Is(target error) bool { return errors.Is(e.sentinel, target) }

// Unavailable declares a "dependency not wired" sentinel that WriteErr answers
// with 503. A feature package uses it for its own sentinel instead of a local
// response shim, since core (a leaf) cannot import the feature to name it.
func Unavailable(msg string) error { return &sentenceErr{sentinel: ErrUnavailable, msg: msg} }

// BadRequestSentence is a 400 whose text is msg alone, with no "bad request: ".
// An MCP tool that answers Render's MCP server's own sentence uses it: an
// agent reads that sentence word for word (w5/204).
func BadRequestSentence(msg string) error { return &sentenceErr{sentinel: ErrBadRequest, msg: msg} }

// IsBadRequestSentence reports whether err is a BadRequestSentence: a 400 in
// a sentence of Render's, where bex's own words lead with "bad request: ".
func IsBadRequestSentence(err error) bool {
	var sentence *sentenceErr
	return errors.As(err, &sentence) && errors.Is(sentence.sentinel, ErrBadRequest)
}

// ConflictSentence is BadRequestSentence's 409, with no "conflict: ".
func ConflictSentence(msg string) error { return &sentenceErr{sentinel: ErrConflict, msg: msg} }

// NotFoundSentence is BadRequestSentence's 404, with no "NOT_FOUND: " or code.
func NotFoundSentence(msg string) error { return &sentenceErr{sentinel: ErrNotFound, msg: msg} }

// ForbiddenSentence is BadRequestSentence's 403, with no "FORBIDDEN: " or code.
func ForbiddenSentence(msg string) error { return &sentenceErr{sentinel: ErrForbidden, msg: msg} }

// BlankArgument refuses an argument that was sent and is blank, "" or spaces,
// as a 400 saying refusal. A caller whose variable is empty sends one: read as
// left out (nil), it would run the default, which that caller did not ask for.
func BlankArgument(v *string, refusal string) error {
	if v == nil || strings.TrimSpace(*v) != "" {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrBadRequest, refusal)
}

// CodedBlankArgument is BlankArgument for a feature whose refusals carry a
// code and name the field, so a client reads the same ones here.
func CodedBlankArgument(v *string, code, field, refusal string) error {
	if BlankArgument(v, refusal) == nil {
		return nil
	}
	return NewBadRequestError(code, refusal, map[string]any{"field": field})
}

// refuseOnceAuthorizedKey carries RefuseOnceAuthorized's refusal.
type refuseOnceAuthorizedKey struct{}

// RefuseOnceAuthorized is ctx carrying refusal, an argument an adapter found
// wrong before the verb ran, for the verb's gate to answer the moment it
// admits the caller (authorizeAndRecord). A caller the gate refuses reads
// that refusal instead, as for an argument the verb judges itself (ADR006's
// blank arguments, the authorize-first sweep). It is for an argument the verb
// takes no part in reading, such as GraphQL's ownerId. A nil refusal leaves
// ctx as it is.
func RefuseOnceAuthorized(ctx context.Context, refusal error) context.Context {
	if refusal == nil {
		return ctx
	}
	return context.WithValue(ctx, refuseOnceAuthorizedKey{}, refusal)
}

// constErr is a comparable string error for fixed messages (config refusals,
// upstream "not found" summaries) — like the standard library's errors.New but
// usable as a package-level constant.
type constErr string

func (e constErr) Error() string { return string(e) }

// Err returns a comparable constant error carrying msg.
func Err(msg string) error { return constErr(msg) }

// CodedError is a domain error carrying a machine-readable Code and Params
// alongside its human-readable message. REST callers receive code+params in the
// JSON body alongside the error string; GraphQL callers receive them in the
// error's extensions field (graphql-go's gqlerrors.ExtendedError interface
// picks up Extensions() automatically). The wrapped sentinel keeps errors.Is
// checks working — e.g. errors.Is(err, ErrBadRequest) is true for a
// *CodedError that wraps ErrBadRequest.
type CodedError struct {
	Code   string
	Params map[string]any
	// Fields are written at the top of a REST error body beside its message
	// and code, for a contract whose error schema names fields of its own
	// (Render's sandboxPortLimitError carries limit and usage there).
	Fields   map[string]any
	sentinel error
	msg      string
	// resource is the kind of resource NotFound and NotInNamedWorkspace did
	// not find (NotFoundResource).
	resource string
}

func (e *CodedError) Error() string { return e.msg }
func (e *CodedError) Unwrap() error { return e.sentinel }

// Extensions satisfies gqlerrors.ExtendedError so the graphql-go formatter
// includes Code+Params in the GraphQL error's extensions field.
func (e *CodedError) Extensions() map[string]any {
	m := CodeExtensions(e.Code)
	for k, v := range e.Params {
		m[k] = v
	}
	return m
}

// CodeExtensions is a coded GraphQL error's extensions: the code under
// `code`, which installed mobile builds read, and again under `errorCode`,
// where Render's dashboard reads it (its errors helper checks
// `graphQLErrors[].extensions.errorCode` against its code list, w2/087), and
// so do bex's dashboard and mobile source. A refusal Render's list names is
// spelled there as Render spells it (renderErrorCodes). REST and MCP carry the
// code their own way and never read this.
func CodeExtensions(code string) map[string]any {
	return map[string]any{"code": code, "errorCode": cmp.Or(renderErrorCodes[code], code)}
}

// renderErrorCodes is Render's spelling, on its dashboard's errorCode list, of
// a bex refusal it names otherwise (w2/095). Only GraphQL's errorCode takes
// it: code, REST bodies and MCP text keep bex's.
var renderErrorCodes = map[string]string{
	PaymentRequiredCode:    "payment_info_required",
	"CUSTOM_DOMAIN_IN_USE": "domain_name_conflict", // apps.errDomainInUse
	"LOGS_UNAVAILABLE":     "logs_unavailable",     // ErrLogsUnavailable
	"RATE_LIMITED":         "rate_limited",         // the rate limiter's 429, a sandbox field's budget
}

// Compile-time assertion: *CodedError satisfies gqlerrors.ExtendedError.
var _ interface {
	error
	Extensions() map[string]any
} = (*CodedError)(nil)

// joinHintError attaches Render's GraphQL-only joinHint.workspaceId to a
// refused by-id read of a resource in an org workspace whose org the caller
// belongs to (w3/158). Unwrapping yields the plain ErrForbidden so REST
// WriteErr (which keeps Render's bare 403 body), MCP MCPError, errors.Is, and
// IsRoleRefusal all see plain ErrForbidden untouched; only GraphQL reads
// Extensions() or JoinHintWorkspaceID.
type joinHintError struct {
	err         error
	workspaceID string
}

func (e *joinHintError) Error() string { return e.err.Error() }
func (e *joinHintError) Unwrap() error { return e.err }

func (e *joinHintError) Extensions() map[string]any {
	var ext map[string]any
	var coded *CodedError
	if errors.As(e.err, &coded) {
		ext = coded.Extensions()
	} else {
		ext = CodeExtensions("FORBIDDEN")
	}
	ext["joinHint"] = map[string]any{"workspaceId": e.workspaceID}
	return ext
}

// WithJoinHint wraps a refused read error with the org workspace id that
// GraphQL exposes as extensions.joinHint.workspaceId (w3/158). Empty
// workspaceID or nil err returns err unchanged.
func WithJoinHint(err error, workspaceID string) error {
	if err == nil || workspaceID == "" {
		return err
	}
	if JoinHintWorkspaceID(err) != "" {
		return err
	}
	return &joinHintError{err: err, workspaceID: workspaceID}
}

// JoinHintWorkspaceID returns the org workspace id attached to err by
// WithJoinHint, or "" when none is attached.
func JoinHintWorkspaceID(err error) string {
	var hint *joinHintError
	if errors.As(err, &hint) {
		return hint.workspaceID
	}
	return ""
}

// MCPError prefixes a *CodedError's stable Code onto the message an MCP tool
// returns. MCP has no structured error envelope like REST's JSON body or
// GraphQL's extensions, so the code has to travel in the text or an agent
// cannot tell a plan limit from a validation failure. A plain error passes
// through untouched. A payment refusal that offers Checkout also names its
// tool, which an MCP client alone can call.
//
// Applied once, by the shared tool seam (internal/mcputil.AddTool). It is
// idempotent so a handler that also wraps its own error cannot produce
// "CODE: CODE: msg" or name the tool twice.
func MCPError(err error) error {
	if err == nil {
		return nil
	}
	var coded *CodedError
	if errors.As(err, &coded) {
		if offersCheckout(err) && !strings.Contains(err.Error(), checkoutHint) {
			err = fmt.Errorf("%w %s", err, checkoutHint)
		}
		if strings.HasPrefix(err.Error(), coded.Code+": ") {
			return err
		}
		return fmt.Errorf("%s: %w", coded.Code, err)
	}
	if timedOut(err) {
		log.Printf("bex-api mcp: request timed out: %v", err)
		return fmt.Errorf("%s: %s", RequestTimeoutCode, RequestTimedOutMessage)
	}
	// Parity with WriteErr (REST) and the GraphQL sanitizer: an unclassified
	// internal failure must not spill its raw text (pgx/Kubernetes internals)
	// into the tool result. Log the real cause and return a generic error; every
	// sentinel-classified error keeps its message so the client still sees
	// "not found"/"forbidden"/etc.
	if !IsPublicError(err) {
		log.Printf("bex-api mcp: internal error: %v", err)
		return errors.New("internal error")
	}
	return err
}

// HideCause answers refusal, a public error, without cause's text, and logs
// the cause server-side. A public error's whole message reaches REST, GraphQL
// and MCP, and a dependency's error (a provider response, a store error, a
// stream failure) can name hosts, accounts and internal addresses (w5/123).
// The cause is not wrapped, so errors.Is and errors.As see only the refusal.
// A canceled request is the caller's own doing, so it is not logged.
func HideCause(refusal, cause error) error {
	if !errors.Is(cause, context.Canceled) {
		log.Printf("bex-api: %v: %v", refusal, cause)
	}
	return refusal
}

// CallerCanceled reports whether err is the cancellation of ctx, a request's
// own context, by a caller that went away before the answer: no failure of
// bex-api's. An error that wraps context.Canceled while ctx is still live
// comes from something the code canceled itself, and is a fault like any
// other.
func CallerCanceled(ctx context.Context, err error) bool {
	return errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled)
}

// NewPlanLimitError returns a *CodedError for plan capacity and role
// restrictions. plan is the workspace's current plan name; limit is the
// per-plan maximum (member count for a seat cap, 0 for a role-gate refusal).
// Wraps ErrBadRequest so errors.Is(err, ErrBadRequest) holds and REST/GraphQL
// adapters map it to 400.
func NewPlanLimitError(msg, plan string, limit int) *CodedError {
	return &CodedError{
		Code:     PlanLimitCode,
		Params:   map[string]any{"plan": plan, "limit": limit},
		sentinel: ErrBadRequest,
		msg:      msg,
	}
}

// NewBadRequestError returns a machine-readable 400 error for feature-specific
// validation failures. Params are included in REST's `params` object and
// GraphQL's `extensions`, while ErrBadRequest keeps the shared transport
// mapping intact.
func NewBadRequestError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrBadRequest, msg: msg}
}

// NewPreviewNotificationsUnsupportedError is the one refusal of
// previewNotificationsEnabled true, on the workspace policy and on a service's
// override alike: preview notifications belong to PR previews, which bex does
// not build (.pm/DO_NOT_DO.md).
func NewPreviewNotificationsUnsupportedError() *CodedError {
	return NewBadRequestError("NOTIFICATION_PREVIEWS_UNSUPPORTED",
		"previewNotificationsEnabled cannot be true: bex has no preview environments",
		map[string]any{"field": "previewNotificationsEnabled"})
}

// ResourceNameRule is the one wording of what a service, Postgres, Key Value
// or workspace may be named (appv1alpha1.ValidResourceName).
var ResourceNameRule = fmt.Sprintf("must use lowercase letters, digits, and hyphens, be at most %d characters, and not start or end with a hyphen", appv1alpha1.MaxResourceNameLength)

// CheckResourceName refuses a name outside the resource-name rule with 400
// RESOURCE_NAME_INVALID, params field and maxLength, so a client can branch
// on the code rather than the wording (w5/093).
func CheckResourceName(field, name string) error {
	if appv1alpha1.ValidResourceName(name) {
		return nil
	}
	return NewBadRequestError("RESOURCE_NAME_INVALID", field+" "+ResourceNameRule,
		map[string]any{"field": field, "maxLength": appv1alpha1.MaxResourceNameLength})
}

// MaxLabelLength is how many code points CheckLabel lets a label keep.
const MaxLabelLength = 100

// CheckLabel is the one rule for a free-form, human-facing label other than a
// service's, a Postgres's or a Key Value's name (CheckTypedName) — a project,
// an environment, an environment group, a build source: no control characters
// or line separators, at most 100 code points once trimmed. It returns the
// trimmed label. field is the name the caller sent the label as, which a
// refusal repeats (ADR006 § "A refusal names the field").
func CheckLabel(field, value string) (string, error) {
	for _, c := range value {
		if unicode.IsControl(c) || c == '\u2028' || c == '\u2029' {
			return "", NewBadRequestError("DISPLAY_NAME_CONTROL_CHARACTER", field+" must not contain control characters or line separators", nil)
		}
	}
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > MaxLabelLength {
		return "", NewBadRequestError("DISPLAY_NAME_TOO_LONG", fmt.Sprintf("%s must be at most %d Unicode code points", field, MaxLabelLength), map[string]any{"maxLength": MaxLabelLength})
	}
	return value, nil
}

// TrimmedLabel trims value and holds what remains to CheckLabel, so a
// whitespace-only name stays the caller's own "required" refusal rather than
// a control-character one (w4/419). Blank returns "". A refusal says "name",
// what a call sends such a label as; TrimmedLabelAs takes another field's name.
func TrimmedLabel(value string) (string, error) {
	return TrimmedLabelAs("name", value)
}

// TrimmedLabelAs is TrimmedLabel for a label the caller sent as field.
func TrimmedLabelAs(field, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	return CheckLabel(field, value)
}

// CheckTypedName is the rule of a service's, a Postgres's or a Key Value's
// name on every way in; a recovery and a Blueprint's datastore refuse an empty
// one in their own words. Render refuses an empty name alone and keeps every other as typed, one of
// spaces, a padded one and a long one included (read live 2026-12-28, w6/465),
// so nothing trims or bounds it here: whatever prints a name escapes or
// shortens it for itself. Text no store can hold never arrives (ValidText, at
// the API boundary and in a Blueprint's own check). field is the name the
// caller sent it as.
func CheckTypedName(field, name string) error {
	if name == "" {
		return nameRequiredAs(field)
	}
	return nil
}

// NameRequiredError refuses an empty name.
func NameRequiredError() error { return nameRequiredAs("name") }

func nameRequiredAs(field string) error {
	return NewBadRequestError("RESOURCE_NAME_INVALID", field+" must not be empty", map[string]any{"field": field})
}

// NameInUseError is the refusal of a name another service, Postgres or Key
// Value of the workspace has, compared as typed: bex's CONFLICT on GraphQL and
// MCP, carrying the name for the sentence REST answers in its place
// (resourcemeta.RESTNameInUse).
type NameInUseError struct {
	*CodedError
	Name string
}

func (e *NameInUseError) Unwrap() error { return e.CodedError }

// NewNameInUseError is a NameInUseError for name, saying msg.
func NewNameInUseError(name, msg string) error {
	return &NameInUseError{CodedError: NewConflictError("CONFLICT", msg, nil), Name: name}
}

// NewForbiddenError returns a machine-readable 403 for a caller class or
// permission that cannot perform a feature-specific operation.
func NewForbiddenError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrForbidden, msg: msg}
}

// NewNotFoundError returns a machine-readable 404 for a feature-specific
// resource lookup. It deliberately wraps the shared ErrNotFound sentinel so all
// transports keep the same status mapping while avoiding the App-specific
// sentinel text in another feature's response.
func NewNotFoundError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrNotFound, msg: msg}
}

// NewNotInNamedWorkspaceError returns a machine-readable 404 for a resource
// that exists in another workspace than the one the request explicitly named
// (ADR072's by-id matrix, w5/086). It wraps ErrNotInNamedWorkspace (which
// wraps ErrNotFound), so callers keep the feature's code and message while
// errors.Is matches both ErrNotInNamedWorkspace and ErrNotFound.
func NewNotInNamedWorkspaceError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrNotInNamedWorkspace, msg: msg}
}

// NotFoundCode is a missing resource's code: ErrNotFound's, and NotFound's.
// A feature-specific not-found keeps its own (NewNotFoundError).
const NotFoundCode = "NOT_FOUND"

// CodeQueryTimeout marks a read that ran out of its execution budget. Retrying
// the same request will time out again, so clients should narrow it instead
// (w4/m140).
const CodeQueryTimeout = "QUERY_TIMEOUT"

// CodeWriteOutcomeUnknown marks a write that ran out of its execution budget.
// Unlike a read, it may have been applied in part or in full: the client must
// read the current state before deciding whether to write again (w4/m206).
const CodeWriteOutcomeUnknown = "WRITE_OUTCOME_UNKNOWN"

// CodeInternal marks a GraphQL error bex-api redacted to "internal error": an
// unclassified failure whose cause is logged, not a refusal. GraphQL answers
// 200 whatever failed, so a client needs the code to tell it from a refusal
// worth showing; REST answers the 500 status and MCP the bare text (w5/168).
const CodeInternal = "INTERNAL"

// CodeOperationNotStarted marks a GraphQL batch member that was never
// dispatched because the batch's shared execution budget was already spent.
// It did nothing, but earlier members of the same request may have committed
// (w4/m211).
const CodeOperationNotStarted = "OPERATION_NOT_STARTED"

// NewConflictError returns a machine-readable 409 error for a valid operation
// that the resource's current state makes unsafe.
func NewConflictError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrConflict, msg: msg}
}

// NewAccountDeletionPendingError keeps onboarding and credential writers on
// the same durable-tombstone wire contract.
func NewAccountDeletionPendingError() *CodedError {
	return NewConflictError(CodeAccountDeletionPending, "account deletion is in progress", nil)
}

// CodeEmailVerificationRequired is the auth gate's refusal for a human caller
// whose Kratos trait email is not verified (ADR075 D8 revision, 2026-10-06).
// The middleware writes it as a REST-shaped 403 before any surface runs.
// GraphQL, MCP and bex-native REST clients receive the code; on one of Render's
// REST operations FilterErrorCodes drops it, as Render's errorCode vocabulary
// has no such value.
const CodeEmailVerificationRequired = "EMAIL_VERIFICATION_REQUIRED"

// NewEmailVerificationRequiredError is the shared unverified-email refusal.
func NewEmailVerificationRequiredError() *CodedError {
	return NewForbiddenError(CodeEmailVerificationRequired,
		"verify your email address before using bex; check your inbox for the code or request a new one at sign-in", nil)
}

// CodeOpsWorkspaceProtected is the stable refusal when a product-lifecycle
// verb targets the pinned platform ops workspace (BEX_OPS_WORKSPACE,
// docs/ADR088-platform-observability-ui.md §4): its membership is the
// observability-UI ACL, so deleting or suspending it would lock every operator
// out of Grafana at once. Declared in core because two features refuse with it
// — workspaces (delete/teardown) and billing (dunning suspension).
const CodeOpsWorkspaceProtected = "OPS_WORKSPACE_PROTECTED"

// NewOpsWorkspaceProtectedError is the shared ops-workspace refusal — a 409:
// the operation is valid, the target's platform role makes it unsafe.
func NewOpsWorkspaceProtectedError() *CodedError {
	return NewConflictError(CodeOpsWorkspaceProtected,
		"this workspace is the pinned platform ops workspace; deleting or suspending it would lock every operator out of the observability UI", nil)
}

// NewUnavailableError returns a machine-readable 503 for a verb whose backing
// dependency is not wired — the deployment never configured it, as opposed to
// it having failed.
//
// The distinction matters to whoever is reading the screen. "Not configured" is
// an operator's job and nothing the tenant can act on; a genuine outage is
// neither. Without a code a client can only match on message text, and a
// sanitized message ("internal error") tells the tenant their service is broken
// when nothing is (w1/m87/t005 — this is exactly what the Disk tab's Snapshots
// card did on production, 2026-08-24).
func NewUnavailableError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrUnavailable, msg: msg}
}

// NewTooLargeError returns a machine-readable 413 for a payload over a verb's
// byte limit.
func NewTooLargeError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrTooLarge, msg: msg}
}

// NewTooManyRequestsError returns a machine-readable 429 for a request refused
// because a bound on concurrent work is full.
func NewTooManyRequestsError(code, msg string, params map[string]any) *CodedError {
	return &CodedError{Code: code, Params: params, sentinel: ErrTooManyRequests, msg: msg}
}

// Agent-session availability codes deliberately distinguish a platform that
// was never configured from a configured dependency that is temporarily down.
// Both remain 503: a retry cannot repair missing operator configuration, but
// neither is caller input or a resource-state conflict.
const (
	AgentSessionNotConfiguredCode         = "AGENT_SESSION_NOT_CONFIGURED"
	AgentSessionDependencyUnavailableCode = "AGENT_SESSION_DEPENDENCY_UNAVAILABLE"
)

// CodeAgentSessionNotAttachable is the 409 for an attach or an SSH login into
// an agent session that has no sandbox to reach now. The SSH resolver returns
// it only after the caller passed can_view_sensitive on the session, so the
// gateway may tell its message to the SSH client (w10/043).
const CodeAgentSessionNotAttachable = "AGENT_SESSION_NOT_ATTACHABLE"

// NewAgentSessionDependencyUnavailableError returns the sanitized retryable
// refusal for a configured agent-session dependency. Callers must log the
// underlying cause before returning this error; wrapping it would expose the
// dependency detail through the public CodedError message.
func NewAgentSessionDependencyUnavailableError() *CodedError {
	return NewUnavailableError(
		AgentSessionDependencyUnavailableCode,
		"agent session dependencies are temporarily unavailable",
		nil,
	)
}

// paymentInformationRequired opens every refusal for a missing payment method.
// It is the description of the 402PaymentRequired response in Render's public
// OpenAPI. The body Render sends has not been captured.
const paymentInformationRequired = "You must enter payment information to perform this request."

// PaymentRequiredMessage is the paid-intent refusal on every surface. It names
// no tool, because only an MCP client has one (MCPError adds it there).
const PaymentRequiredMessage = paymentInformationRequired + " Add a payment method on the Billing page of the bex dashboard, then retry."

// checkoutTool is the MCP tool that opens Checkout, and checkoutHint is how
// MCPError offers it.
const (
	checkoutTool = "create_billing_checkout_session"
	checkoutHint = "You can also call " + checkoutTool + " for a link to add one."
)

// PaymentRequiredCode is the machine-readable code the paid-intent gate returns
// on every surface.
const PaymentRequiredCode = "PAYMENT_REQUIRED"

const (
	BillingErrorEnforced   = "BILLING_ENFORCED"
	BillingEnforcedMessage = "workspace billing enforcement is active"
)

// NewBillingEnforcedError is the stable cross-surface refusal for mutations
// blocked by the durable billing-enforcement lifecycle. It is deliberately
// distinct from PAYMENT_REQUIRED: enforcement is a 409 state conflict, while
// paid-intent onboarding is a 402 missing-payment-method refusal.
func NewBillingEnforcedError() *CodedError {
	return &CodedError{
		Code:     BillingErrorEnforced,
		sentinel: ErrBillingEnforced,
		msg:      BillingEnforcedMessage,
	}
}

// NewPaymentRequiredError is the one cross-surface refusal for paid intent.
// graphql-go projects Code into extensions.code, REST maps the wrapped
// sentinel to 402, and MCP adds the Checkout tool to the message (MCPError).
func NewPaymentRequiredError() *CodedError {
	return &CodedError{
		Code:     PaymentRequiredCode,
		Params:   map[string]any{"checkoutTool": checkoutTool},
		sentinel: ErrPaymentRequired,
		msg:      PaymentRequiredMessage,
	}
}

// newPaymentRequiredWithoutCheckoutError is NewPaymentRequiredError with msg,
// for a caller Checkout cannot help: the same code, offering no Checkout tool.
func newPaymentRequiredWithoutCheckoutError(msg string) *CodedError {
	return &CodedError{Code: PaymentRequiredCode, sentinel: ErrPaymentRequired, msg: msg}
}

// NewWorkspaceCreatePaymentRequiredError refuses creating, in one call, a
// workspace that needs a payment method. A new workspace never uses another
// workspace's, and Checkout needs a workspace that exists, so this and
// NewWorkspaceFinalizePaymentRequiredError name the New Workspace page instead.
func NewWorkspaceCreatePaymentRequiredError() *CodedError {
	return newPaymentRequiredWithoutCheckoutError(paymentInformationRequired +
		" A new workspace needs its own payment method. Create the workspace on the New Workspace page of the bex dashboard, which asks for one.")
}

// NewWorkspaceFinalizePaymentRequiredError refuses finalizing a workspace whose
// payment method is not saved.
func NewWorkspaceFinalizePaymentRequiredError() *CodedError {
	return newPaymentRequiredWithoutCheckoutError(paymentInformationRequired +
		" The new workspace's payment method is not saved yet. Save one under Payment Method on the New Workspace page of the bex dashboard, then create the workspace.")
}

// offersCheckout reports whether err is the paid-intent refusal that offers the
// Checkout tool (NewPaymentRequiredError).
func offersCheckout(err error) bool {
	var coded *CodedError
	return errors.As(err, &coded) && coded.Code == PaymentRequiredCode && coded.Params["checkoutTool"] != nil
}

// CodeBillingBalanceDue refuses an operation while the workspace owes an
// unpaid balance (ADR091 D10.3–D10.4): the agent-model mint, and workspace and
// account deletion and the card's removal when settling the unbilled usage
// failed to charge.
const CodeBillingBalanceDue = "BILLING_BALANCE_DUE"

// BalanceDue describes the unpaid invoice a BILLING_BALANCE_DUE refusal points
// at. HostedInvoiceURL is Stripe's hosted payment page for it.
type BalanceDue struct {
	WorkspaceID      string
	InvoiceID        string
	HostedInvoiceURL string
	AmountDueCents   int64
	Currency         string
}

// NewBillingBalanceDueError is the one refusal of a deletion or a card's
// removal for an unpaid balance (ADR091 D10.4, ADR086): a 409, because the
// action is valid but the workspace's unpaid balance makes it unsafe. REST
// carries the params in its body, GraphQL in extensions, and MCP reads the
// payment link in the message.
func NewBillingBalanceDueError(due BalanceDue) *CodedError {
	params := map[string]any{"workspaceId": due.WorkspaceID, "amountDueCents": due.AmountDueCents, "currency": due.Currency}
	if due.InvoiceID != "" {
		params["invoiceId"] = due.InvoiceID
	}
	msg := "this workspace has an unpaid balance; pay the outstanding invoice, then try again"
	if due.HostedInvoiceURL != "" {
		params["hostedInvoiceUrl"] = due.HostedInvoiceURL
		msg = "this workspace has an unpaid balance; pay the outstanding invoice at " + due.HostedInvoiceURL + ", then try again"
	}
	return NewConflictError(CodeBillingBalanceDue, msg, params)
}

// CodeBillingSettling refuses a deletion or a card's removal whose final usage
// Stripe has not finished aggregating yet (ADR091 D10.4): retryable, nothing
// was charged, torn down or detached.
const CodeBillingSettling = "BILLING_SETTLING"

// NewBillingSettlingError is the retryable 503 a settle returns while the
// usage it just exported is still being aggregated by Stripe.
func NewBillingSettlingError(workspaceID string) *CodedError {
	return NewUnavailableError(CodeBillingSettling,
		"Final usage is still being processed; try again in a minute",
		map[string]any{"workspaceId": workspaceID})
}

// PaymentMethodDate is how a refusal writes the day a card can be added again.
func PaymentMethodDate(at time.Time) string { return at.UTC().Format("January 2, 2006") }

// NewPaymentRequiredUntilError is NewPaymentRequiredError for a workspace that
// removed its card and cannot add one before until (ADR046 § 7): the same code,
// but no Checkout to offer.
func NewPaymentRequiredUntilError(until time.Time) *CodedError {
	return &CodedError{
		Code:     PaymentRequiredCode,
		Params:   map[string]any{"paymentMethodLockedUntil": until.UTC().Format(time.RFC3339)},
		sentinel: ErrPaymentRequired,
		msg: paymentInformationRequired + " This workspace's payment method was removed, and a new one can be added from " +
			PaymentMethodDate(until) + ".",
	}
}

// CodePaymentMethodLocked refuses adding a payment method before the wait that
// follows removing one is over.
const CodePaymentMethodLocked = "PAYMENT_METHOD_LOCKED"

// NewPaymentMethodLockedError is the refusal of a Checkout or a billing portal
// session until a payment method can be added again.
func NewPaymentMethodLockedError(until time.Time) *CodedError {
	return NewConflictError(CodePaymentMethodLocked,
		"This workspace's payment method was removed; a new one can be added from "+PaymentMethodDate(until),
		map[string]any{"paymentMethodLockedUntil": until.UTC().Format(time.RFC3339)})
}

// CodePaymentMethodRemovalInProgress refuses a second removal, and adding a
// card, while a removal of the workspace's card runs.
const CodePaymentMethodRemovalInProgress = "PAYMENT_METHOD_REMOVAL_IN_PROGRESS"

// NewPaymentMethodRemovalInProgressError is that refusal; it clears by itself.
func NewPaymentMethodRemovalInProgressError() *CodedError {
	return NewConflictError(CodePaymentMethodRemovalInProgress,
		"This workspace's payment method is being removed; try again in a minute", nil)
}

type settledBalanceKey struct{}

// WithSettledBalance marks ctx as running a deletion whose workspaces were
// settled moments ago (account deletion settles before its intent commits),
// so the teardown does not settle them a second time.
func WithSettledBalance(ctx context.Context) context.Context {
	return context.WithValue(ctx, settledBalanceKey{}, true)
}

// SettledBalance reports whether WithSettledBalance marked ctx.
func SettledBalance(ctx context.Context) bool {
	settled, _ := ctx.Value(settledBalanceKey{}).(bool)
	return settled
}

type settleWaitKey struct{}

// WithSettleWait sets how long a settle before delete under ctx may wait for
// Stripe to aggregate the usage it exported, for a caller that is not bound
// by an API request's timeout (the account-deletion worker).
func WithSettleWait(ctx context.Context, wait time.Duration) context.Context {
	return context.WithValue(ctx, settleWaitKey{}, wait)
}

// SettleWait is the wait WithSettleWait set on ctx.
func SettleWait(ctx context.Context) (time.Duration, bool) {
	wait, ok := ctx.Value(settleWaitKey{}).(time.Duration)
	return wait, ok && wait > 0
}

// InsufficientScopeCode is the one machine-readable refusal when a third-party
// human OAuth token lacks the capability a relation requires. REST, GraphQL,
// and MCP all project it; the required capability is the only parameter so the
// response cannot reveal whether an inaccessible target exists. The value is
// Render's own errorCode for a scoped token below an endpoint's minimum scope
// (w2/068; was bex's own INSUFFICIENT_SCOPE).
const (
	InsufficientScopeCode    = "insufficient_token_scope"
	InsufficientScopeMessage = "insufficient OAuth scope"
)

// NewInsufficientScopeError is the shared insufficient-scope refusal. It wraps
// ErrForbidden so transports stay on 403 (RFC 6750's insufficient_scope
// status) rather than inventing a 401 that would look like an expired token.
// required is one of the closed capabilities, or empty when the relation
// itself is unknown (still fail closed, still the same code).
func NewInsufficientScopeError(required string) *CodedError {
	params := map[string]any{}
	msg := InsufficientScopeMessage
	if required != "" {
		params["required"] = required
		// Render's 403 message lists the minimum required scope.
		msg += "; requires " + required
	}
	return &CodedError{
		Code:     InsufficientScopeCode,
		Params:   params,
		sentinel: ErrForbidden,
		msg:      msg,
	}
}

// IsInsufficientScope reports whether err is the shared insufficient-scope
// refusal (NewInsufficientScopeError), which wraps ErrForbidden like every
// other denial. Forbidden-to-not-found mappings must let it through: a
// narrowed token reads insufficient_scope, never an existence answer.
func IsInsufficientScope(err error) bool {
	var coded *CodedError
	return errors.As(err, &coded) && coded.Code == InsufficientScopeCode
}

// NotFound is ErrNotFound naming the missing resource ("deploy not found"), so
// the message points at what is actually absent while status mapping, GraphQL
// and MCP still see errors.Is(err, ErrNotFound) and its code.
func NotFound(resource string) error {
	return NewResourceNotFoundError(resource, NotFoundCode, resource+" not found", nil)
}

// NewResourceNotFoundError is NewNotFoundError for a lookup of one kind of
// resource (NotFoundResource): GraphQL and MCP answer its code, msg and params,
// and a REST route with a sentence of its own for that kind answers that
// instead (AnswerNotFound).
func NewResourceNotFoundError(resource, code, msg string, params map[string]any) *CodedError {
	e := NewNotFoundError(code, msg, params)
	e.resource = resource
	return e
}

// NotInNamedWorkspace is NotFound for a resource another workspace than the
// one the request names holds (ErrNotInNamedWorkspace). Its text is NotFound's,
// so the answer does not tell that the resource exists.
func NotInNamedWorkspace(resource string) error {
	e := NewNotInNamedWorkspaceError(NotFoundCode, resource+" not found", nil)
	e.resource = resource
	return e
}

// NotFoundResource is the kind of resource err says was not found ("service"
// for ErrServiceNotFound) when err is a NotFound or NotInNamedWorkspace, and
// "" otherwise.
func NotFoundResource(err error) string {
	var ce *CodedError
	if errors.As(err, &ce) {
		return ce.resource
	}
	return ""
}

// ErrServiceNotFound is the not-found of a service looked up by id or name.
// GraphQL and MCP answer "service not found". REST answers Render's sentence
// for the route (AnswerNotFound), or the bare "not found" on a route that
// names none (w34-routine/586, w6/390).
var ErrServiceNotFound = NotFound("service")

// errServiceNotInNamedWorkspace is ErrServiceNotFound for a service another
// workspace than the one the request names holds. Its answer is the same on
// every surface.
var errServiceNotInNamedWorkspace = NotInNamedWorkspace("service")

// restMessage is err's text on REST, which names no missing service.
func restMessage(err error) string {
	msg := err.Error()
	if msg == ErrServiceNotFound.Error() && (errors.Is(err, ErrServiceNotFound) || errors.Is(err, errServiceNotInNamedWorkspace)) {
		return ErrNotFound.Error()
	}
	return msg
}

// missing is what a by-id lookup of one kind of resource answers when it finds
// nothing: absent, and elsewhere for a resource another workspace than the
// named one holds. The two read the same.
type missing struct{ absent, elsewhere error }

var missingService = missing{ErrServiceNotFound, errServiceNotInNamedWorkspace}

func missingKind(resource string) missing {
	return missing{NotFound(resource), NotInNamedWorkspace(resource)}
}

// name answers a lookup's err with its not-found naming the resource. Any
// other error, a denial included, is returned as it is.
func (m missing) name(err error) error {
	switch {
	case errors.Is(err, ErrNotInNamedWorkspace):
		return m.elsewhere
	case errors.Is(err, ErrNotFound):
		return m.absent
	}
	return err
}

// SandboxGroupNotFoundCode is the 404 of a sandbox group id that names no group
// of the caller's workspace.
const SandboxGroupNotFoundCode = "SANDBOX_GROUP_NOT_FOUND"

// SandboxGroupNotFound is that 404, "sandbox group not found" as Render's
// clients read it: the group routes answer it, and so do the
// environment-resources routes Render's CLI and SDK move a group with
// (w22/m603).
func SandboxGroupNotFound(id string) error {
	return NewNotFoundError(SandboxGroupNotFoundCode, "sandbox group not found", map[string]any{"id": id})
}

// DefaultSandboxGroupNotDeletableCode is Render's 409 for deleting the
// workspace's default sandbox group (CLI v2.36 pkg/sandboxgroup), and for
// deleting an environment or a project that contains it: Render's dashboard
// reads this errorCode from its server's deleteEnvironment and deleteProject
// refusals (bundle read 2026-12-04, w22/030).
const DefaultSandboxGroupNotDeletableCode = "default_sandbox_group_not_deletable"

// ContainsDefaultSandboxGroup is the refusal to delete an environment or a
// project (kind) that contains the workspace's default sandbox group, in the
// words Render's dashboard shows for it (w22/030).
func ContainsDefaultSandboxGroup(kind, id string) error {
	return NewConflictError(DefaultSandboxGroupNotDeletableCode,
		fmt.Sprintf("This %s contains the default sandbox group. Make another group the default first.", kind),
		map[string]any{"id": id})
}

// EnvironmentContainsResources is the sentence Render's REST API refuses with
// when a deleted environment, or an environment of a deleted project, still
// holds resources (read live 2026-11-08 and 2026-12-06, w1/316). environmentID
// is the occupied environment's public id on both routes.
func EnvironmentContainsResources(environmentID string) string {
	return "cannot delete environment that contains resources: " + environmentID
}

// DefaultSandboxGroupNotAllowedInEnvironmentCode is Render's 409 for adding the
// workspace's default sandbox group to an environment (its 2026-12-14
// OpenAPI, add-resources-to-environment; round 14, w2/m1156).
const DefaultSandboxGroupNotAllowedInEnvironmentCode = "default_sandbox_group_not_allowed_in_environment"

// DefaultSandboxGroupNotAllowedInEnvironment is that refusal, in Render's words
// ("The resources include the workspace's default sandbox group, which can't be
// in an environment. Set another group as the default first.").
func DefaultSandboxGroupNotAllowedInEnvironment(id string) error {
	return NewConflictError(DefaultSandboxGroupNotAllowedInEnvironmentCode,
		"The resources include the workspace's default sandbox group, which can't be in an environment. Set another group as the default first.",
		map[string]any{"id": id})
}

// SandboxGroupInEnvironmentNotDefault is the same code's refusal to make a
// group that is in an environment the default, in the words Render's
// set-default-sandbox-group documents for it (render-oss/sdk f2aa950888,
// 2026-12-15).
func SandboxGroupInEnvironmentNotDefault(id string) error {
	return NewConflictError(DefaultSandboxGroupNotAllowedInEnvironmentCode,
		"The group is in an environment. The default group can't be in one.",
		map[string]any{"id": id})
}

// BadEntry is the 400 for one entry of a list argument: it names the list, the
// entry's index and the rule ("eventTypes[2] must be one of a|b"), and never
// repeats the entry's value, which may be a secret pasted into the wrong field
// (ADR006 § A refusal names the field and what it accepts, w22/m1214).
func BadEntry(field string, index int, rule string) error {
	return fmt.Errorf("%w: %s[%d] %s", ErrBadRequest, field, index, rule)
}

// AtEntry names the entry of the list argument that err refuses, for a check
// that refuses one id and knows no list: "postgresIds[1]: Postgres not found".
// A 400's entry follows its "bad request: ", where BadEntry puts it. err keeps
// its class, code and params.
func AtEntry(field string, index int, err error) error {
	return &entryError{entry: fmt.Sprintf("%s[%d]: ", field, index), err: err}
}

type entryError struct {
	entry string
	err   error
}

func (e *entryError) Error() string {
	lead := ErrBadRequest.Error() + ": "
	if rule, ok := strings.CutPrefix(e.err.Error(), lead); ok {
		return lead + e.entry + rule
	}
	return e.entry + e.err.Error()
}

func (e *entryError) Unwrap() error { return e.err }

// WorkspaceMemberError refuses a project or environment membership write that
// names a resource id not belonging to WorkspaceID, as `databaseIds[0] does
// not belong to workspace "tea-…"`: the list and the entry's index
// (w34-routine/587), never the id, which is untrusted caller input (w31/482).
// The refusal is the same for a nonexistent, a carrier and a foreign-workspace
// id.
type WorkspaceMemberError struct {
	List        string // the argument the call sent the ids as
	Index       int
	ID          string // for MemberWithin; never part of the text
	WorkspaceID string
}

func (e *WorkspaceMemberError) Error() string {
	return fmt.Sprintf("%v: %s[%d] does not belong to workspace %q", ErrForbidden, e.List, e.Index, e.WorkspaceID)
}

func (e *WorkspaceMemberError) Unwrap() error { return ErrForbidden }

// MemberWithin renames a WorkspaceMemberError in err to its entry of list,
// which sent memberIDs: a write that takes every kind in one list checks each
// kind on its own, under that kind's name and index. Any other err is returned
// as is.
func MemberWithin(err error, list string, memberIDs []string) error {
	var refused *WorkspaceMemberError
	if !errors.As(err, &refused) {
		return err
	}
	named := *refused
	named.List, named.Index = list, slices.Index(memberIDs, refused.ID)
	return &named
}
