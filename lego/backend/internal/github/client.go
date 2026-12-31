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

// Package github is bex-api's GitHub App integration (docs/ADR026-github-integration.md):
// a small client that signs the app JWT, mints short-lived installation tokens,
// and lists an installation's repositories — plus the workspace-connection
// service verbs over the control-plane store. The operator never imports this;
// bex-api mints tokens and writes them into a k8s Secret the build Job consumes.
package github

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// defaultBaseURL is GitHub's REST API root. Overridable in tests.
const defaultBaseURL = "https://api.github.com"

// defaultOAuthBaseURL is GitHub's user-authorization (OAuth) host — where the
// install-callback `code` is exchanged for a user token (F2). Distinct from the
// REST API root; overridable in tests.
const defaultOAuthBaseURL = "https://github.com"

// defaultGitBaseURL is where GitHub serves Git itself: a clone's discovery
// reads <base>/<owner>/<repo>/info/refs. Overridable in tests.
const defaultGitBaseURL = "https://github.com"

// acceptHeader is GitHub's recommended REST media type.
const acceptHeader = "application/vnd.github+json"

const (
	maxInventoryPages       = 100
	maxInventoryItems       = 10_000
	maxInventoryPageBytes   = 8 << 20
	maxInventoryTotalBytes  = 64 << 20
	maxRepoPagesAtOnce      = 4
	maxRepoTreeBytes        = 2 << 20
	inventoryRequestTimeout = 30 * time.Second
)

var errInventoryBound = errors.New("github: inventory request exceeded safety bound")
var errRepoTreeBound = errors.New("github: repo tree response exceeded safety bound")

// Config is the GitHub App configuration read once at startup from
// BEX_GITHUB_APP_ID / BEX_GITHUB_APP_PRIVATE_KEY / BEX_GITHUB_APP_SLUG. Any
// field empty (or an unparseable id/key) => NewClient errors and the caller
// leaves the github service unconfigured (503).
type Config struct {
	AppID      string // numeric GitHub App id (the JWT `iss`)
	PrivateKey string // RSA private key, PEM (out-of-band secret)
	Slug       string // app slug, builds the install URL
	// ClientID / ClientSecret are the App's OAuth credentials, used ONLY to verify
	// that the user completing an install actually administers the installation
	// (F2, docs/ADR026-github-integration.md). Both empty leaves existing
	// connection reads/deploys available but makes every new binding fail closed;
	// exactly one set is invalid configuration. The App must enable "Request user
	// authorization (OAuth) during installation" so the callback carries a code.
	ClientID     string
	ClientSecret string
	// Registerer, when set, gets bex_github_installation_token_request_seconds.
	Registerer prometheus.Registerer
}

// Client talks to the GitHub REST API as a GitHub App. It is safe for
// concurrent use.
type Client struct {
	appID        int64
	privateKey   *rsa.PrivateKey
	slug         string
	baseURL      string
	oauthBaseURL string
	gitBaseURL   string
	clientID     string
	clientSecret string
	httpClient   *http.Client
	now          func() time.Time
	// mergeWait and mergePause bound and space the polls of an asynchronous
	// merge's result; zero is AsyncMergeWait and asyncMergePause.
	mergeWait, mergePause time.Duration
	// tokenRequests times each installation access-token POST; nil without
	// Config.Registerer.
	tokenRequests *prometheus.HistogramVec
	// refusals holds each refusalKey whose full permission set GitHub last
	// answered with 422 (mintWithFallback).
	refusals sync.Map
}

// NewClient parses the config (numeric app id, PEM private key) and returns a
// ready client. It errors if any field is missing or malformed.
func NewClient(cfg Config) (*Client, error) {
	if (strings.TrimSpace(cfg.ClientID) == "") != (strings.TrimSpace(cfg.ClientSecret) == "") {
		return nil, errors.New("github: OAuth client id and secret must be configured together")
	}
	if cfg.AppID == "" || cfg.PrivateKey == "" || cfg.Slug == "" {
		return nil, fmt.Errorf("github: incomplete config (need app id, private key, slug)")
	}
	appID, err := strconv.ParseInt(strings.TrimSpace(cfg.AppID), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("github: invalid app id %q: %w", cfg.AppID, err)
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(cfg.PrivateKey))
	if err != nil {
		return nil, fmt.Errorf("github: invalid private key: %w", err)
	}
	c := &Client{
		appID:        appID,
		privateKey:   key,
		slug:         strings.TrimSpace(cfg.Slug),
		baseURL:      defaultBaseURL,
		oauthBaseURL: defaultOAuthBaseURL,
		gitBaseURL:   defaultGitBaseURL,
		clientID:     strings.TrimSpace(cfg.ClientID),
		clientSecret: strings.TrimSpace(cfg.ClientSecret),
		httpClient:   &http.Client{Timeout: 30 * time.Second, Transport: retryTransport{base: http.DefaultTransport}},
		now:          time.Now,
	}
	if cfg.Registerer != nil {
		c.tokenRequests = prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "github", Name: "installation_token_request_seconds",
			Help:    "Round trips of GitHub's installation access-token POST, by its HTTP status (error when no answer came).",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 0.75, 1, 1.5, 2.5, 5, 10},
		}, []string{"status"})
		cfg.Registerer.MustRegister(c.tokenRequests)
	}
	return c, nil
}

// observeTokenRequest times one access-token POST that started at start.
// GitHub answers it 201, or 422 when the installation has not granted a
// permission and the mint falls back to fewer; every other answer is a
// refusal or a fault, counted by its class.
func (c *Client) observeTokenRequest(start time.Time, status int) {
	if c.tokenRequests == nil {
		return
	}
	label := "error"
	switch {
	case status == http.StatusCreated || status == http.StatusUnprocessableEntity:
		label = strconv.Itoa(status)
	case status >= 400 && status < 600:
		label = strconv.Itoa(status/100) + "xx"
	case status > 0:
		label = "other"
	}
	c.tokenRequests.WithLabelValues(label).Observe(time.Since(start).Seconds())
}

// InstallVerificationConfigured reports whether the OAuth credentials needed to
// verify installation administration are present (F2). The composition root
// wires the Service's Verifier only when this is true.
func (c *Client) InstallVerificationConfigured() bool {
	return c.clientID != "" && c.clientSecret != ""
}

// AuthorizeURL is the GitHub OAuth user-authorization endpoint for this app —
// the one GitHub flow that always carries `state` through, which is what makes
// the ADR078 §3a claim flow possible for already-installed accounts (the install
// URL's Configure path strips state). The caller appends &state=<signed token>.
func (c *Client) AuthorizeURL() string {
	return c.oauthBaseURL + "/login/oauth/authorize?client_id=" + neturl.QueryEscape(c.clientID)
}

// Slug is the configured app slug (used to build install URLs).
func (c *Client) Slug() string { return c.slug }

// InstallURL is where a workspace admin installs the app (and grants repos).
func (c *Client) InstallURL() string {
	return "https://github.com/apps/" + c.slug + "/installations/new"
}

// InstallationToken is a short-lived (1h) installation access token.
type InstallationToken struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Repo is the subset of a GitHub repository the repo picker and deploy path
// need. JSON tags are the bex-api camelCase shape (identical across surfaces),
// not GitHub's snake_case wire shape (decoded via ghRepo below).
type Repo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"fullName"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"defaultBranch"`
	HTMLURL       string `json:"htmlUrl"`
	CloneURL      string `json:"cloneUrl"`
	// AccountLogin and InstallationID are set by the service when it aggregates
	// repos across a workspace's several connections (ADR078 §4), so the picker
	// can group repos by GitHub account. The client itself leaves them zero.
	AccountLogin   string `json:"accountLogin,omitempty"`
	InstallationID int64  `json:"installationId,omitempty"`
}

// RepoTreeEntry is one immediate child returned by GitHub's contents API. The
// service keeps only Type == "file" before runtime detection; retaining Type at
// this seam prevents a same-named directory from masquerading as a manifest.
type RepoTreeEntry struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// APIError is a non-2xx GitHub response. Callers map it to a clean bex error
// (never a raw 500) so a GitHub outage surfaces as "GitHub said N", not a panic.
type APIError struct {
	Status int
	Body   string
	// RateLimited is GitHub refusing for budget, not permission: a 429, or a
	// 403 that carries x-ratelimit-remaining: 0 or Retry-After (w4/528).
	RateLimited bool
	// RetryAfter is GitHub's Retry-After in seconds, or the wait until
	// x-ratelimit-reset; 0 when it gave neither.
	RetryAfter int
}

// newAPIError records a non-2xx response, keeping the rate-limit headers (and
// rate-limit body text when headers are absent, w6/185) that tell a budget
// refusal from a permission one.
func newAPIError(resp *http.Response, body []byte) *APIError {
	e := &APIError{Status: resp.StatusCode, Body: string(body)}
	retryAfter, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
	exhausted := resp.Header.Get("X-Ratelimit-Remaining") == "0"
	if exhausted && retryAfter <= 0 {
		if reset, err := strconv.ParseInt(resp.Header.Get("X-Ratelimit-Reset"), 10, 64); err == nil {
			retryAfter = int(time.Until(time.Unix(reset, 0)).Seconds())
		}
	}
	e.RetryAfter = max(retryAfter, 0)
	e.RateLimited = resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && (exhausted || retryAfter > 0 || rateLimitBody(e.Body)))
	return e
}

// rateLimitBody catches GitHub 403 refusals whose rate-limit headers are absent
// (secondary rate limits, or primary refusals behind stripped headers) so they
// are never reported as "not authorized" (w6/185).
func rateLimitBody(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "secondary rate limit") ||
		strings.Contains(lower, "api rate limit exceeded")
}

func (e *APIError) Error() string {
	// Status only — the upstream response body is intentionally NOT interpolated
	// here. Error() flows into HTTP responses (core.WriteErr), and GitHub's
	// verbatim 4xx/5xx error text is upstream-error disclosure (w6/005). The body
	// stays on the struct for any internal/structured-log consumer that wants it.
	return fmt.Sprintf("github: unexpected status %d", e.Status)
}

// appJWT signs a short-lived (≤10m) RS256 assertion identifying the app itself.
// iat is backdated 60s to tolerate clock skew; exp is 9m out (GitHub's ceiling
// is 10m).
func (c *Client) appJWT() (string, error) {
	now := c.now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    strconv.FormatInt(c.appID, 10),
		IssuedAt:  jwt.NewNumericDate(now.Add(-60 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	})
	return tok.SignedString(c.privateKey)
}

// MintInstallationToken exchanges the app JWT for a 1h installation access
// token for the given installation. The existing deploy/list/commit path needs
// all installation repositories but remains explicitly read-only even though
// the App itself now holds contents:write for agent sessions.
func (c *Client) MintInstallationToken(ctx context.Context, installationID int64) (InstallationToken, error) {
	return c.mintInstallationToken(ctx, installationID, struct {
		Permissions map[string]string `json:"permissions"`
	}{Permissions: map[string]string{"contents": "read", "metadata": "read"}})
}

// MintSessionInstallationToken mints the Git credential used by one agent
// session. GitHub's request accepts repository NAMES (the installation itself
// fixes the owner), so callers must separately bind owner/account before
// reaching this method. It is a repository write token (see
// mintRepositoryWriteToken); metadata stays read-only. The token expires after
// GitHub's fixed one-hour TTL.
func (c *Client) MintSessionInstallationToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error) {
	return c.mintRepositoryWriteToken(ctx, installationID, repository)
}

// MintRepositoryReadToken mints the clone credential of a repository
// environment build (ADR111) and of a session that reviews a pull request
// (ADR047 D11): contents read-only, so the token cannot push whatever
// the gateway lets through.
func (c *Client) MintRepositoryReadToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error) {
	return c.mintRepositoryToken(ctx, installationID, repository, map[string]string{"contents": "read"})
}

// MintRepositoryAPIReadToken mints the read-only GitHub API credential of a
// session's `gh` route (ADR090 D4 amendment w10/m513): one repository and
// read permissions only (Actions runs and logs, check runs, commit statuses,
// pull requests, contents), so whatever the gateway lets through, the token
// can neither write nor reach another private repository. An installation
// that has not granted Actions or Commit statuses (an App from the older
// manifest) refuses that set with 422, so the mint retries with what that
// manifest holds; `gh run` then gets GitHub's own 403.
func (c *Client) MintRepositoryAPIReadToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error) {
	return c.mintWithFallback(ctx, installationID, repository, "api_read",
		map[string]string{"actions": "read", "checks": "read", "contents": "read", "pull_requests": "read", "statuses": "read"},
		map[string]string{"checks": "read", "contents": "read", "pull_requests": "read"})
}

// refusalKey names one installation's refusal of one full permission set.
type refusalKey struct {
	installationID int64
	set            string
}

// mintWithFallback mints a token for repository with the full permission set,
// or with fallback when the installation refuses full with 422 because it has
// not granted one of full's permissions.
//
// The first refusal is remembered, because an installation that refused full
// refuses it on every mint until its owner grants the permission, and asking
// again after each 422 cost every such mint a second GitHub round trip
// (w22/133). From then on the installation is asked for both sets at once, so
// a mint costs one round trip and full still gets its answer each time: once
// GitHub grants full, its token is the one handed out, and the installation
// is asked for full alone again. Any other answer to full hands out
// fallback's.
func (c *Client) mintWithFallback(ctx context.Context, installationID int64, repository, set string, full, fallback map[string]string) (InstallationToken, error) {
	key := refusalKey{installationID, set}
	if _, refused := c.refusals.Load(key); !refused {
		token, err := c.mintRepositoryToken(ctx, installationID, repository, full)
		if !unprocessable(err) {
			return token, err
		}
		c.refusals.Store(key, struct{}{})
		return c.mintRepositoryToken(ctx, installationID, repository, fallback)
	}
	type answer struct {
		token InstallationToken
		err   error
	}
	fullAnswer := make(chan answer, 1)
	go func() {
		token, err := c.mintRepositoryToken(ctx, installationID, repository, full)
		fullAnswer <- answer{token, err}
	}()
	token, err := c.mintRepositoryToken(ctx, installationID, repository, fallback)
	if granted := <-fullAnswer; granted.err == nil {
		c.refusals.Delete(key)
		return granted.token, nil
	}
	return token, err
}

// unprocessable reports whether err is GitHub's 422.
func unprocessable(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity
}

// RepositoryRefused reports whether err, from minting a token narrowed to one
// repository, is GitHub's answer that the installation does not serve it: the
// repository is not among those the installation was given or does not exist,
// which GitHub answers alike (422), or the installation is gone (404) or
// suspended (403). Any other error, a rate limit included, says nothing about
// the repository.
func RepositoryRefused(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.RateLimited {
		return false
	}
	switch apiErr.Status {
	case http.StatusUnprocessableEntity, http.StatusNotFound, http.StatusForbidden:
		return true
	}
	return false
}

// apiWritePermissions is the permission set of an admitted `gh` write (ADR090
// D4 amendment w10/m522): the read token's reads, plus write on pull requests
// (comments, reviews, labels, reviewers), issues and Actions (re-run and
// cancel). It never holds contents, workflows, statuses, checks or
// administration write: code and refs move only through the Git proxy.
func apiWritePermissions() map[string]string {
	return map[string]string{
		"actions": "write", "checks": "read", "contents": "read", "issues": "write", "pull_requests": "write", "statuses": "read",
	}
}

// MintRepositoryAPIWriteToken mints the credential of one admitted write of a
// session's `gh` route (w10/m522), narrowed to the one repository. An
// installation that has not granted all of apiWritePermissions refuses the
// set with 422; the mint then reads what the installation holds and asks for
// the intersection, so a write the installation lacks gets GitHub's own 403
// while the others still work.
func (c *Client) MintRepositoryAPIWriteToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error) {
	token, err := c.mintRepositoryToken(ctx, installationID, repository, apiWritePermissions())
	if !unprocessable(err) {
		return token, err
	}
	installation, getErr := c.GetInstallation(ctx, installationID)
	if getErr != nil {
		return InstallationToken{}, err
	}
	granted := grantedPermissions(apiWritePermissions(), installation.Permissions)
	if maps.Equal(granted, apiWritePermissions()) {
		return InstallationToken{}, err
	}
	return c.mintRepositoryToken(ctx, installationID, repository, granted)
}

// grantedPermissions narrows want to what an installation granted: a write
// it granted only as read becomes read, one it did not grant is dropped.
func grantedPermissions(want, granted map[string]string) map[string]string {
	out := map[string]string{}
	for name, level := range want {
		switch granted[name] {
		case "write", "admin":
			out[name] = level
		case "read":
			out[name] = "read"
		}
	}
	return out
}

// mintRepositoryWriteToken mints contents:write plus workflows:write for one
// repository, as Devin's App holds both (w10/014). GitHub refuses any ref
// update that changes a file under .github/workflows/ without workflows:write,
// and it compares a NEW branch with the default branch: a session that started
// from an older commit could not even push its branch once main had changed a
// workflow. An installation that has not granted Workflows (an App created
// from the older manifest, or an owner yet to approve the change) refuses the
// whole mint with 422, so that mint retries with contents alone, which still
// pushes every change that leaves the workflow files as they are.
func (c *Client) mintRepositoryWriteToken(ctx context.Context, installationID int64, repository string) (InstallationToken, error) {
	return c.mintWithFallback(ctx, installationID, repository, "write",
		map[string]string{"contents": "write", "workflows": "write"},
		map[string]string{"contents": "write"})
}

// mintRepositoryToken mints a token narrowed to one repository NAME with the
// given permissions and read-only metadata. It leaves permissions as it was.
func (c *Client) mintRepositoryToken(ctx context.Context, installationID int64, repository string, permissions map[string]string) (InstallationToken, error) {
	repository = strings.TrimSpace(repository)
	if repository == "" || strings.Contains(repository, "/") {
		return InstallationToken{}, fmt.Errorf("github: repository name is required")
	}
	permissions = maps.Clone(permissions)
	permissions["metadata"] = "read"
	return c.mintInstallationToken(ctx, installationID, struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}{Repositories: []string{repository}, Permissions: permissions})
}

func (c *Client) mintInstallationToken(ctx context.Context, installationID int64, payload any) (InstallationToken, error) {
	appTok, err := c.appJWT()
	if err != nil {
		return InstallationToken{}, err
	}
	url := fmt.Sprintf("%s/app/installations/%d/access_tokens", c.baseURL, installationID)
	var requestBody io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return InstallationToken{}, err
		}
		requestBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, requestBody)
	if err != nil {
		return InstallationToken{}, err
	}
	req.Header.Set("Authorization", "Bearer "+appTok)
	req.Header.Set("Accept", acceptHeader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.observeTokenRequest(start, 0)
		return InstallationToken{}, fmt.Errorf("github: mint token: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	c.observeTokenRequest(start, resp.StatusCode)
	if resp.StatusCode != http.StatusCreated {
		return InstallationToken{}, newAPIError(resp, body)
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return InstallationToken{}, fmt.Errorf("github: decode token response: %w", err)
	}
	return InstallationToken{Token: out.Token, ExpiresAt: out.ExpiresAt}, nil
}

// Installation identifies a GitHub App installation and the account it belongs
// to. Fetched with the app JWT, so a forged/unknown id fails authentication —
// which is how Connect validates a browser-supplied installation_id.
type Installation struct {
	ID           int64  `json:"id"`
	AccountLogin string `json:"accountLogin"`
	AccountType  string `json:"accountType"`
	// Events are the webhook events this installation receives — the App's
	// subscriptions the installation has accepted (w1/m181 reads check_suite).
	Events []string `json:"events,omitempty"`
	// Permissions are the App permissions the installation has granted
	// (name → "read"/"write"); the `gh` write mint narrows to them (w10/m522).
	Permissions map[string]string `json:"-"`
}

// GetInstallation fetches one installation by id (GET /app/installations/{id}),
// authenticated as the app. A non-existent or inaccessible id returns an
// *APIError (typically 404) — the authenticity check for the connect callback.
func (c *Client) GetInstallation(ctx context.Context, installationID int64) (Installation, error) {
	appTok, err := c.appJWT()
	if err != nil {
		return Installation{}, err
	}
	url := fmt.Sprintf("%s/app/installations/%d", c.baseURL, installationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Installation{}, err
	}
	req.Header.Set("Authorization", "Bearer "+appTok)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Installation{}, fmt.Errorf("github: get installation: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Installation{}, newAPIError(resp, body)
	}
	var out struct {
		ID          int64             `json:"id"`
		TargetType  string            `json:"target_type"`
		Events      []string          `json:"events"`
		Permissions map[string]string `json:"permissions"`
		Account     struct {
			Login string `json:"login"`
		} `json:"account"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Installation{}, fmt.Errorf("github: decode installation response: %w", err)
	}
	return Installation{ID: out.ID, AccountLogin: out.Account.Login, AccountType: out.TargetType, Events: out.Events, Permissions: out.Permissions}, nil
}

// VerifyInstallationAdmin reports whether the GitHub user identified by the
// install-callback OAuth `code` actually administers installationID — the
// principal proof the connect callback needs so an App-JWT lookup is never
// mistaken for ownership (F2). It exchanges the code for a short-lived user
// token, resolves the installation's owning account, and requires either the
// exact personal-account owner or an active organization membership with role
// `admin`. Merely seeing an installation or one selected repository is not an
// administration proof.
func (c *Client) VerifyInstallationAdmin(ctx context.Context, code string, installationID int64) (bool, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return false, fmt.Errorf("github: installation-admin verification not configured")
	}
	if strings.TrimSpace(code) == "" {
		return false, nil // no user-authorization code => cannot prove administration
	}
	token, err := c.exchangeUserCode(ctx, code)
	if err != nil {
		return false, err
	}
	if token == "" {
		return false, nil
	}
	installation, err := c.GetInstallation(ctx, installationID)
	if err != nil {
		return false, err
	}
	login, err := c.authenticatedUser(ctx, token)
	if err != nil {
		return false, err
	}
	switch installation.AccountType {
	case "User":
		return strings.EqualFold(login, installation.AccountLogin), nil
	case "Organization":
		return c.userIsOrganizationAdmin(ctx, token, installation.AccountLogin)
	default:
		return false, nil
	}
}

// ClaimableInstallations resolves the ADR078 §3a claim callback's missing
// installation id server-side: it exchanges the OAuth `code` for a user token,
// lists THIS app's installations the authorizing user can reach
// (GET /user/installations — the endpoint is app-scoped by the user-to-server
// token), and keeps only those the user ADMINISTERS — the same proof
// VerifyInstallationAdmin applies (exact personal-account owner, or active org
// membership with role admin). Reachability alone (an org member who can see the
// installation) is never an administration proof. A declined code exchange
// yields zero candidates (the flow must be restarted), not an error.
func (c *Client) ClaimableInstallations(ctx context.Context, code string) ([]Installation, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return nil, fmt.Errorf("github: installation-admin verification not configured")
	}
	if strings.TrimSpace(code) == "" {
		return nil, nil
	}
	token, err := c.exchangeUserCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, nil
	}
	login, err := c.authenticatedUser(ctx, token)
	if err != nil {
		return nil, err
	}
	installations, err := c.listUserInstallations(ctx, token)
	if err != nil {
		return nil, err
	}
	admined := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		switch inst.AccountType {
		case "User":
			if strings.EqualFold(login, inst.AccountLogin) {
				admined = append(admined, inst)
			}
		case "Organization":
			ok, err := c.userIsOrganizationAdmin(ctx, token, inst.AccountLogin)
			if err != nil {
				return nil, err
			}
			if ok {
				admined = append(admined, inst)
			}
		}
	}
	return admined, nil
}

// listUserInstallations pages GET /user/installations — the installations of
// THIS app that the user token can reach.
func (c *Client) listUserInstallations(ctx context.Context, userToken string) ([]Installation, error) {
	var out []Installation
	err := c.pagedGet(ctx, c.baseURL+"/user/installations?per_page=100", "Bearer "+userToken, "list user installations", 1, func(body []byte) error {
		var page struct {
			Installations []struct {
				ID      int64 `json:"id"`
				Account struct {
					Login string `json:"login"`
					Type  string `json:"type"`
				} `json:"account"`
			} `json:"installations"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("github: decode user installations: %w", err)
		}
		if len(out)+len(page.Installations) > maxInventoryItems {
			return errInventoryBound
		}
		for _, i := range page.Installations {
			out = append(out, Installation{ID: i.ID, AccountLogin: i.Account.Login, AccountType: i.Account.Type})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// exchangeUserCode swaps an install-callback OAuth code for a user access token
// (POST https://github.com/login/oauth/access_token). Returns "" (no error) when
// GitHub declines the exchange with an error payload rather than a token.
func (c *Client) exchangeUserCode(ctx context.Context, code string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"client_id":     c.clientID,
		"client_secret": c.clientSecret,
		"code":          code,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.oauthBaseURL+"/login/oauth/access_token", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("github: exchange user code: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", newAPIError(resp, raw)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("github: decode user token: %w", err)
	}
	return out.AccessToken, nil // "" when out.Error is set (GitHub declined)
}

func (c *Client) authenticatedUser(ctx context.Context, userToken string) (string, error) {
	var out struct {
		Login string `json:"login"`
	}
	if err := c.getAsUser(ctx, userToken, "/user", &out); err != nil {
		return "", err
	}
	return out.Login, nil
}

func (c *Client) userIsOrganizationAdmin(ctx context.Context, userToken, organization string) (bool, error) {
	var membership struct {
		State string `json:"state"`
		Role  string `json:"role"`
	}
	err := c.getAsUser(ctx, userToken, "/user/memberships/orgs/"+neturl.PathEscape(organization), &membership)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return membership.State == "active" && membership.Role == "admin", nil
}

func (c *Client) getAsUser(ctx context.Context, userToken, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: verify user authority: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return newAPIError(resp, raw)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("github: decode user authority: %w", err)
	}
	return nil
}

// LookupRepo reads owner/repo (GET /repos/{owner}/{repo}) with the given
// installation token, or anonymously when token is "". An installation token
// only reaches repos in the installation's grant, so 404 => not reachable
// (ok=false, no error); 2xx => reachable, with the repository's metadata
// (default branch included); any other status is an *APIError.
func (c *Client) LookupRepo(ctx context.Context, token, owner, repo string) (Repo, bool, error) {
	url := fmt.Sprintf("%s/repos/%s/%s", c.baseURL, owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Repo{}, false, err
	}
	setTokenAuth(req, token)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Repo{}, false, fmt.Errorf("github: check repo access: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Repo{}, false, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		var r ghRepo
		if err := json.Unmarshal(body, &r); err != nil {
			return Repo{}, false, fmt.Errorf("github: decode repo response: %w", err)
		}
		return r.toRepo(), true, nil
	default:
		return Repo{}, false, newAPIError(resp, body)
	}
}

// MintChecksToken mints an installation token that may read check runs
// (w1/m181). GitHub refuses the mint with 422 when the installation has not
// granted Checks: read, which is reported as permitted=false rather than an
// error: it is the answer to "can this connection gate on checks".
func (c *Client) MintChecksToken(ctx context.Context, installationID int64) (InstallationToken, bool, error) {
	tok, err := c.mintInstallationToken(ctx, installationID, struct {
		Permissions map[string]string `json:"permissions"`
	}{Permissions: map[string]string{"checks": "read", "metadata": "read"}})
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity {
		return InstallationToken{}, false, nil
	}
	if err != nil {
		return InstallationToken{}, false, err
	}
	return tok, true, nil
}

// CheckRun is one GitHub check run on a commit: status is queued,
// in_progress or completed; conclusion is set once completed (success,
// neutral, skipped, failure, cancelled, timed_out, action_required, stale).
type CheckRun struct {
	Name       string `json:"name"`
	HeadSHA    string `json:"head_sha"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
	Output     struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
	} `json:"output"`
}

// maxCheckRunPages bounds ListCheckRuns: 10 pages of 100 is far beyond any
// real commit, and a runaway listing must not hold a webhook delivery open.
const maxCheckRunPages = 10

// ListCheckRuns lists the latest check run of every check on sha
// (GET /repos/{owner}/{repo}/commits/{sha}/check-runs?filter=latest).
func (c *Client) ListCheckRuns(ctx context.Context, token, owner, repo, sha string) ([]CheckRun, error) {
	var runs []CheckRun
	for page := 1; page <= maxCheckRunPages; page++ {
		url := fmt.Sprintf("%s/repos/%s/%s/commits/%s/check-runs?filter=latest&per_page=100&page=%d",
			c.baseURL, owner, repo, neturl.PathEscape(sha), page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		setTokenAuth(req, token)
		req.Header.Set("Accept", acceptHeader)
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("github: list check runs: %w", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, newAPIError(resp, body)
		}
		var out struct {
			TotalCount int        `json:"total_count"`
			CheckRuns  []CheckRun `json:"check_runs"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, fmt.Errorf("github: decode check runs: %w", err)
		}
		runs = append(runs, out.CheckRuns...)
		if len(out.CheckRuns) < 100 || len(runs) >= out.TotalCount {
			return runs, nil
		}
	}
	return nil, fmt.Errorf("github: commit %s has more than %d check runs", sha, maxCheckRunPages*100)
}

// storableCommitMessage is a host commit message as its deploy and
// blueprint-sync rows can store it (core.BoundText): the hosts answer
// JSON, and a NUL in the message survives decoding as a NUL rune, which
// Postgres refuses in the commit_message text columns (SQLSTATE 22021) —
// failing the deploy's row insert on every attempt. Only the unstorable
// bytes drop; a valid message is unchanged.
func storableCommitMessage(message string) string {
	return core.BoundText(message, len(message))
}

// Commit is the resolved tip of a ref — the SHA plus its message and author
// timestamp (w9/001 + w2/m42). The subset of GitHub's commit object the
// deploy path stamps onto a deploy row as provenance.
type Commit struct {
	SHA      string     `json:"sha"`
	Message  string     `json:"message"`
	AuthorAt *time.Time `json:"authorAt,omitempty"`
}

// GetCommit resolves ref (a branch name, tag, or SHA) to the exact commit it
// points at (GET /repos/{owner}/{repo}/commits/{ref}). An unknown ref or an
// out-of-grant repo returns an *APIError (404/422) — callers treat those as
// "unresolvable", not a failure.
func (c *Client) GetCommit(ctx context.Context, token, owner, repo, ref string) (Commit, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/commits/%s", c.baseURL, owner, repo, neturl.PathEscape(ref))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Commit{}, err
	}
	setTokenAuth(req, token)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Commit{}, fmt.Errorf("github: get commit: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Commit{}, newAPIError(resp, body)
	}
	var out struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Date *time.Time `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Commit{}, fmt.Errorf("github: decode commit response: %w", err)
	}
	return Commit{SHA: out.SHA, Message: storableCommitMessage(out.Commit.Message), AuthorAt: out.Commit.Author.Date}, nil
}

// ErrNoBranchCommits is ListCommits' answer when GitHub has no history for
// the branch: a 404 (which a missing repository answers too, so the caller
// tells them apart) or a 409 for an empty repository.
var ErrNoBranchCommits = errors.New("github: the branch has no commits")

// ErrEmptyRepository is ListCommits' answer for GitHub's 409: the repository
// has no commits at all. It is an ErrNoBranchCommits too.
var ErrEmptyRepository = fmt.Errorf("%w: the repository is empty", ErrNoBranchCommits)

// ListCommits reads branch's newest n commits, newest first (GET
// /repos/{owner}/{repo}/commits?sha=<branch>&per_page=n), with an
// installation token or anonymously when token is "". n is GitHub's page
// size, 1 to 100. An empty branch reads the default branch.
func (c *Client) ListCommits(ctx context.Context, token, owner, repo, branch string, n int) ([]Commit, error) {
	var out []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Date *time.Time `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	query := "?per_page=" + strconv.Itoa(n)
	if branch != "" {
		query = "?sha=" + neturl.QueryEscape(branch) + "&per_page=" + strconv.Itoa(n)
	}
	err := c.tokenJSON(ctx, token, http.MethodGet, c.repoURL(owner, repo)+"/commits"+query, nil, http.StatusOK, &out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
		return nil, ErrEmptyRepository
	}
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return nil, ErrNoBranchCommits
	}
	if err != nil {
		return nil, err
	}
	commits := make([]Commit, 0, len(out))
	for _, entry := range out {
		commits = append(commits, Commit{SHA: entry.SHA, Message: storableCommitMessage(entry.Commit.Message), AuthorAt: entry.Commit.Author.Date})
	}
	return commits, nil
}

// AdvertisedCommit is the commit ref names in the repository's Git
// smart-HTTP advertisement on github.com: the commit `git fetch origin <ref>`
// gets at that moment (see Service.advertisedTip for why). token is an
// installation token, sent as the x-access-token credential a clone uses; ""
// reads anonymously.
//
// "" with a nil error: the advertisement names no such ref (a short SHA, a
// non-default branch past the size bound). A non-nil error: no usable
// advertisement (a refusal, an outage, a redirect, a timeout).
func (c *Client) AdvertisedCommit(ctx context.Context, token, owner, repo, ref string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, publicCommitResolveTimeout)
	defer cancel()
	client := &http.Client{Transport: c.httpClient.Transport, CheckRedirect: publicGitRedirect}
	answer, err := getGitAdvertisement(ctx, client, githubAdvertisementURL(c.gitBaseURL, owner, repo), token)
	switch {
	case err != nil:
		return "", fmt.Errorf("github: git advertisement: %w", err)
	case !answer.advertisement():
		return "", fmt.Errorf("github: git advertisement answered status %d", answer.status)
	}
	return advertisedRefCommit(answer.body, ref), nil
}

// AdvertisedBranchesNamed answers which of names are branches of owner/repo
// on github.com, from its Git smart-HTTP advertisement read as
// AdvertisedCommit reads it: one request answers for every name (w2/m863),
// and the read stops past the branches (advertisedBranchesNamed).
func (c *Client) AdvertisedBranchesNamed(ctx context.Context, token, owner, repo string, names []string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, publicCommitResolveTimeout)
	defer cancel()
	client := &http.Client{Transport: c.httpClient.Transport, CheckRedirect: publicGitRedirect}
	return advertisedBranchesNamed(ctx, client, githubAdvertisementURL(c.gitBaseURL, owner, repo), token, names)
}

// ghRepo is GitHub's wire shape; mapped to the exported Repo.
type ghRepo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
	CloneURL      string `json:"clone_url"`
}

// public reports whether GitHub said anyone can read the repository. An
// internal one, or an answer that does not say, is not public.
func (r ghRepo) public() bool { return !r.Private && r.Visibility == "public" }

func (r ghRepo) toRepo() Repo {
	return Repo{
		ID:            r.ID,
		FullName:      r.FullName,
		Private:       r.Private,
		DefaultBranch: r.DefaultBranch,
		HTMLURL:       r.HTMLURL,
		CloneURL:      r.CloneURL,
	}
}

// ListRepos returns the bounded repository inventory the installation can
// access, following pagination (per_page=100, GitHub `Link` header rel="next")
// with up to maxRepoPagesAtOnce pages read at a time, because someone waits at
// the repository picker. Page, item, byte, origin, cycle, and wall-clock limits
// prevent a connected installation from consuming an API worker or GitHub quota
// indefinitely.
func (c *Client) ListRepos(ctx context.Context, installationID int64) ([]Repo, error) {
	inventoryCtx, cancel := context.WithTimeout(ctx, inventoryRequestTimeout)
	defer cancel()
	tok, err := c.MintInstallationToken(inventoryCtx, installationID)
	if err != nil {
		return nil, err
	}
	var repos []Repo
	err = c.pagedGet(inventoryCtx, c.baseURL+"/installation/repositories?per_page=100", "token "+tok.Token, "list repos", maxRepoPagesAtOnce, func(body []byte) error {
		var page struct {
			Repositories []ghRepo `json:"repositories"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("github: decode repos response: %w", err)
		}
		if len(repos)+len(page.Repositories) > maxInventoryItems {
			return errInventoryBound
		}
		for _, r := range page.Repositories {
			repos = append(repos, r.toRepo())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return repos, nil
}

// pagedGet walks a bounded Link-paginated GitHub collection (per_page=100,
// rel="next"), invoking onPage with each raw response body, in page order.
// authorization is the full header value (scheme included) — installation
// tokens use "token …", user tokens "Bearer …". One copy of the loop for the
// three paginated readers (repos, branches, user installations).
//
// Up to atOnce pages are read at a time; 1 reads one after another. The second
// page is asked for with the first, before anything says it exists, and the
// first page's rel="last" says how far the later ones go. The walk still
// follows rel="next": a page read ahead is used only when the link names it, so
// one past the end is dropped, whatever it answered.
func (c *Client) pagedGet(ctx context.Context, url, authorization, opDesc string, atOnce int, onPage func(body []byte) error) error {
	// Returning cancels the pages still being read ahead.
	inventoryCtx, cancel := context.WithTimeout(ctx, inventoryRequestTimeout)
	defer cancel()
	firstURL, last := url, 2
	ahead := map[int]chan inventoryPage{}
	seen := map[string]struct{}{url: {}}
	totalBytes := 0
	for page := 1; url != ""; page++ {
		if page > maxInventoryPages {
			return errInventoryBound
		}
		for n := page + 1; n < page+atOnce && n <= min(last, maxInventoryPages); n++ {
			if ahead[n] != nil {
				continue
			}
			answer := make(chan inventoryPage, 1)
			ahead[n] = answer
			go func() {
				answer <- c.getInventoryPage(inventoryCtx, firstURL+"&page="+strconv.Itoa(n), authorization, opDesc)
			}()
		}
		var got inventoryPage
		if ahead[page] != nil && pageNumber(url) == page {
			got = <-ahead[page]
		} else {
			got = c.getInventoryPage(inventoryCtx, url, authorization, opDesc)
		}
		if got.err != nil {
			return got.err
		}
		totalBytes += len(got.body)
		if totalBytes > maxInventoryTotalBytes {
			return errInventoryBound
		}
		if err := onPage(got.body); err != nil {
			return err
		}
		nextURL := nextLink(got.link)
		if nextURL != "" {
			if !sameOrigin(c.baseURL, nextURL) {
				return errInventoryBound
			}
			if _, ok := seen[nextURL]; ok {
				return errInventoryBound
			}
			seen[nextURL] = struct{}{}
		}
		last = max(last, pageNumber(linkTo(got.link, "last")))
		url = nextURL
	}
	return nil
}

// inventoryPage is one page of a paginated collection: its body and Link
// header, or why it could not be read.
type inventoryPage struct {
	body []byte
	link string
	err  error
}

func (c *Client) getInventoryPage(ctx context.Context, url, authorization, opDesc string) inventoryPage {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return inventoryPage{err: err}
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return inventoryPage{err: fmt.Errorf("github: %s: %w", opDesc, err)}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxInventoryPageBytes+1))
	if err != nil {
		return inventoryPage{err: fmt.Errorf("github: read %s response: %w", opDesc, err)}
	}
	if len(body) > maxInventoryPageBytes {
		return inventoryPage{err: errInventoryBound}
	}
	if resp.StatusCode != http.StatusOK {
		return inventoryPage{err: newAPIError(resp, body)}
	}
	return inventoryPage{body: body, link: resp.Header.Get("Link")}
}

// pageNumber is the page a GitHub collection URL names, or 0.
func pageNumber(url string) int {
	u, err := neturl.Parse(url)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(u.Query().Get("page"))
	return n
}

// ghBranch is one entry of GitHub's list-branches response.
type ghBranch struct {
	Name string `json:"name"`
}

// ListBranches returns a bounded branch inventory of owner/repo, following
// pagination (per_page=100, `Link` rel="next"). It mints a fresh installation
// token first. (w5/m54 — feeds the dashboard's searchable Branch combobox.)
func (c *Client) ListBranches(ctx context.Context, installationID int64, owner, repo string) ([]string, error) {
	inventoryCtx, cancel := context.WithTimeout(ctx, inventoryRequestTimeout)
	defer cancel()
	tok, err := c.MintInstallationToken(inventoryCtx, installationID)
	if err != nil {
		return nil, err
	}
	var branches []string
	err = c.pagedGet(inventoryCtx, c.baseURL+"/repos/"+owner+"/"+repo+"/branches?per_page=100", "token "+tok.Token, "list branches", 1, func(body []byte) error {
		var page []ghBranch
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("github: decode branches response: %w", err)
		}
		if len(branches)+len(page) > maxInventoryItems {
			return errInventoryBound
		}
		for _, b := range page {
			branches = append(branches, b.Name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return branches, nil
}

// ListRepoTree returns one non-recursive directory listing at path and ref.
// The contents response is bounded because this runs interactively from the
// create wizard and must not let one repository occupy an API worker with an
// unbounded body. A missing path remains an *APIError{Status: 404}; the service
// converts it (and other probe failures) to its typed unknown outcome.
func (c *Client) ListRepoTree(ctx context.Context, token, owner, repo, path, ref string) ([]RepoTreeEntry, error) {
	contentsURL := c.baseURL + "/repos/" + neturl.PathEscape(owner) + "/" + neturl.PathEscape(repo) + "/contents"
	if path != "" {
		parts := strings.Split(path, "/")
		for i := range parts {
			parts[i] = neturl.PathEscape(parts[i])
		}
		contentsURL += "/" + strings.Join(parts, "/")
	}
	if ref != "" {
		contentsURL += "?ref=" + neturl.QueryEscape(ref)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, contentsURL, nil)
	if err != nil {
		return nil, err
	}
	setTokenAuth(req, token)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: list repo tree: %w", err)
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRepoTreeBytes+1))
	if readErr != nil {
		return nil, fmt.Errorf("github: read repo tree response: %w", readErr)
	}
	if len(body) > maxRepoTreeBytes {
		return nil, errRepoTreeBound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newAPIError(resp, body)
	}
	var entries []RepoTreeEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("github: decode repo tree response: %w", err)
	}
	return entries, nil
}

func sameOrigin(base, candidate string) bool {
	baseURL, err := neturl.Parse(base)
	if err != nil {
		return false
	}
	candidateURL, err := neturl.Parse(candidate)
	if err != nil {
		return false
	}
	return baseURL.Scheme == candidateURL.Scheme && baseURL.Host == candidateURL.Host
}

// FileContents is the decoded content of a repository file (w2/m62 — blueprint
// manifest fetch). The caller names the exact ref (branch or immutable commit)
// it wants; provenance comes from the ref it passed, never from this struct —
// w8/m36 removed the old blob-SHA-as-commit fallback, which fabricated sync
// provenance whenever branch resolution failed.
type FileContents struct {
	Contents string
}

// maxBlueprintFileBytes bounds one Blueprint manifest read. GitHub's raw
// content can exceed it; the reader refuses over-limit bodies rather than
// applying a silently truncated prefix as the whole file (w8/m36 t001).
const maxBlueprintFileBytes = 1 << 20

// ErrFileTooLarge classifies an over-limit manifest for callers that refuse
// partial content without raising the accepted Blueprint size limit.
// Exported so the Blueprint fetch classifier can tell a deterministic size
// refusal (never retryable) from a transient outage.
var ErrFileTooLarge = errors.New("github: file exceeds the 1 MiB blueprint limit")

// validCommitSHA is the GitHub client's local name for core.ValidCommitSHA.
func validCommitSHA(sha string) bool { return core.ValidCommitSHA(sha) }

// GetFileContents fetches the raw contents of path at ref in owner/repo using
// the supplied installation access token (GitHub GET /repos/{owner}/{repo}/contents/{path}).
// Returns ErrNotFound when the file does not exist; any other non-2xx is an *APIError.
// The response body is bounded to 1 MiB (same as render.yaml in practice).
// setTokenAuth sets the token Authorization header, omitting it entirely for
// an empty token: the blueprint fetcher's documented anonymous public-repo
// path passes "" — an empty "Authorization: token " header makes GitHub
// return 401 where sending no header at all succeeds.
func setTokenAuth(req *http.Request, token string) {
	if token != "" {
		req.Header.Set("Authorization", "token "+token)
	}
}

func (c *Client) GetFileContents(ctx context.Context, token, owner, repo, path, ref string) (FileContents, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/contents/%s?ref=%s", c.baseURL, owner, repo, neturl.PathEscape(path), neturl.QueryEscape(ref))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return FileContents{}, err
	}
	setTokenAuth(req, token)
	// Ask for the raw file directly — avoids base64 decoding.
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return FileContents{}, fmt.Errorf("github: get file: %w", err)
	}
	defer resp.Body.Close()
	// Read one byte past the bound: exactly-at-limit content is complete and
	// accepted, limit-plus-one is refused — and a transport/read failure after
	// a valid YAML prefix stays an error instead of a successful partial file
	// (w8/m36 t001). Only caller-supplied path/ref interpolate into errors;
	// upstream bodies and credentials never do.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBlueprintFileBytes+1))
	if err != nil {
		return FileContents{}, fmt.Errorf("github: get file: read response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return FileContents{}, fmt.Errorf("github: file %q not found at ref %q: %w", path, ref, newAPIError(resp, body))
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return FileContents{}, fmt.Errorf("github: rate limited fetching file %q at ref %q: %w", path, ref, newAPIError(resp, body))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		apiErr := newAPIError(resp, body)
		if apiErr.RateLimited {
			return FileContents{}, fmt.Errorf("github: rate limited fetching file %q at ref %q: %w", path, ref, apiErr)
		}
		return FileContents{}, fmt.Errorf("github: access denied fetching file %q at ref %q: %w", path, ref, apiErr)
	}
	if resp.StatusCode != http.StatusOK {
		return FileContents{}, newAPIError(resp, body)
	}
	if len(body) > maxBlueprintFileBytes {
		return FileContents{}, fmt.Errorf("%w: file %q at ref %q", ErrFileTooLarge, path, ref)
	}
	return FileContents{Contents: string(body)}, nil
}

// branchInfo is the part of GitHub's get-branch answer bex reads.
type branchInfo struct {
	Name   string `json:"name"`
	Commit struct {
		SHA string `json:"sha"`
	} `json:"commit"`
}

// getBranch reads one branch through the branch info endpoint. A branch the
// repository lacks is GitHub's 404 "Branch not found" (classifyBlueprintCommitLookup).
func (c *Client) getBranch(ctx context.Context, token, owner, repo, branch string) (branchInfo, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/branches/%s", c.baseURL, owner, repo, neturl.PathEscape(branch))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return branchInfo{}, err
	}
	setTokenAuth(req, token)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return branchInfo{}, fmt.Errorf("github: get branch: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return branchInfo{}, fmt.Errorf("github: get branch: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return branchInfo{}, newAPIError(resp, body)
	}
	var out branchInfo
	if err := json.Unmarshal(body, &out); err != nil {
		return branchInfo{}, fmt.Errorf("github: decode branch response: %w", err)
	}
	return out, nil
}

// GetRepoCommitSHA resolves the HEAD commit SHA for a branch using the branch
// info endpoint. Used by the blueprint fetcher to stamp the commitID on each
// sync run when we already hold the file contents.
func (c *Client) GetRepoCommitSHA(ctx context.Context, token, owner, repo, branch string) (string, error) {
	out, err := c.getBranch(ctx, token, owner, repo, branch)
	if err != nil {
		return "", err
	}
	// An empty or malformed commit ID is an actionable error, never provenance
	// (w8/m36 t002): only the validated SHA below may be stamped on a sync run.
	if !validCommitSHA(out.Commit.SHA) {
		return "", fmt.Errorf("github: branch %q returned an empty or malformed commit id", branch)
	}
	return out.Commit.SHA, nil
}

// GetBranch answers the name of owner/repo's branch as the repository spells
// it, the branch info endpoint's own answer (w2/m863). A branch the repository
// lacks is GitHub's 404 "Branch not found".
func (c *Client) GetBranch(ctx context.Context, token, owner, repo, branch string) (string, error) {
	out, err := c.getBranch(ctx, token, owner, repo, branch)
	if err != nil {
		return "", err
	}
	if out.Name == "" {
		return "", fmt.Errorf("github: branch %q answered no name", branch)
	}
	return out.Name, nil
}

// nextLink extracts the rel="next" URL from a GitHub `Link` header, or "".
func nextLink(header string) string { return linkTo(header, "next") }

// linkTo extracts the URL of one rel from a GitHub `Link` header, or "".
func linkTo(header, rel string) string {
	if header == "" {
		return ""
	}
	for _, part := range strings.Split(header, ",") {
		segs := strings.Split(strings.TrimSpace(part), ";")
		if len(segs) < 2 {
			continue
		}
		var isRel bool
		for _, s := range segs[1:] {
			if strings.TrimSpace(s) == `rel="`+rel+`"` {
				isRel = true
				break
			}
		}
		if !isRel {
			continue
		}
		u := strings.TrimSpace(segs[0])
		u = strings.TrimPrefix(u, "<")
		u = strings.TrimSuffix(u, ">")
		return u
	}
	return ""
}
