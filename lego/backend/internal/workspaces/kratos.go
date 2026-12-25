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

package workspaces

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// kratos.go is the IdentityReader implementation over Kratos' admin API
// (BEX_KRATOS_ADMIN_URL) — Kratos' own service, on its admin port, distinct
// from the public port api/auth.go's session whoami hits (BEX_KRATOS_URL). The
// admin API is required here because a workspace's owners/members endpoints
// look up OTHER members' identities, not just the caller's own session.

// KratosIdentities looks up identity attributes at Kratos' admin API
// (GET /admin/identities/{id}; LookupMany and LookupEmails use ?ids=…).
// Satisfies IdentityReader.
type KratosIdentities struct {
	AdminURL string // Kratos admin base URL, e.g. http://kratos-admin.auth.svc:4434
	Client   *http.Client
}

// NewKratosIdentities builds a reader against the given admin base URL.
func NewKratosIdentities(adminURL string) *KratosIdentities {
	return &KratosIdentities{AdminURL: strings.TrimSuffix(adminURL, "/")}
}

func (k *KratosIdentities) client() *http.Client {
	if k.Client != nil {
		return k.Client
	}
	return defaultKratosClient
}

// defaultKratosClient bounds every admin lookup: the auth gate now calls one on
// the request path (w2/m168), where http.DefaultClient's missing timeout would
// let a hung Kratos hold the introspection singleflight indefinitely.
var defaultKratosClient = &http.Client{Timeout: 5 * time.Second, Transport: core.OryTransport}

// kratosIdentity is the subset of Kratos' identity schema this reader needs:
// the `email` trait plus the optional `name` display-name trait (w4/m25; ""
// for identities that never set it). Credentials are requested via
// include_credential so mfaEnabled can be derived without a second call.
type kratosIdentity struct {
	ID     string `json:"id"`
	State  string `json:"state"` // "inactive" for a disabled account
	Traits struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"traits"`
	// VerifiableAddresses carries Kratos' own verification state per address;
	// only the entry matching the email trait decides EmailVerified.
	VerifiableAddresses []struct {
		Value    string `json:"value"`
		Verified bool   `json:"verified"`
	} `json:"verifiable_addresses"`
	Credentials map[string]struct {
		Type string `json:"type"`
		// Identifiers of an oidc credential are "<provider>:<subject>", one
		// per linked provider (Kratos' OIDCUniqueID).
		Identifiers []string `json:"identifiers"`
		Config      struct {
			Credentials []json.RawMessage `json:"credentials"`
			// Providers is an oidc credential's linked accounts, with the ID
			// token each was linked with; present only when the oidc
			// credential is included (GoogleAccountMatches).
			Providers []struct {
				Provider       string `json:"provider"`
				InitialIDToken string `json:"initial_id_token"`
			} `json:"providers"`
			// PasswordSet is whether a password credential holds a password;
			// present only when the password credential is included.
			PasswordSet isSet `json:"hashed_password"`
		} `json:"config"`
	} `json:"credentials"`
}

// isSet decodes a JSON string into whether it holds anything, so a password's
// hash in Kratos' answer is never kept.
type isSet bool

func (s *isSet) UnmarshalJSON(b []byte) error {
	*s = isSet(string(b) != "null" && string(b) != `""`)
	return nil
}

// Lookup fetches one identity's email + name + MFA state. ok=false on any failure
// (not found, admin API unreachable, bad response) — the honest-omit contract
// IdentityReader documents; a Kratos outage degrades the owners/members
// responses (fields missing) rather than failing the request.
//
// Only the webauthn credential is included. Kratos v26.2.0 (chart 0.62.1) lists
// every credential type, with config only for the included ones, so a TOTP
// enrollment shows without its config, which holds the secret (w5/127).
func (k *KratosIdentities) Lookup(ctx context.Context, subject string) (IdentityAttrs, bool) {
	var id kratosIdentity
	if !k.get(ctx, "/admin/identities/"+url.PathEscape(subject)+"?include_credential=webauthn", &id) {
		return IdentityAttrs{}, false
	}
	return id.attrs(), true
}

// kratosBatchSize keeps one batch request inside Kratos' limits (at most
// 500 ids, a default page of 250); 100 ids is about 4 KB of query string.
const kratosBatchSize = 100

// LookupMany resolves many identities with one admin request per
// kratosBatchSize subjects (w5/116), with the same credential include as
// Lookup. This list endpoint lists credentials only when one is included, so
// the webauthn include also keeps TOTP enrollments visible.
func (k *KratosIdentities) LookupMany(ctx context.Context, subjects []string) map[string]IdentityAttrs {
	found, _ := k.lookupMany(ctx, subjects, "webauthn")
	return found
}

// LookupEmails resolves many identities' emails; an identity with no email
// trait maps to "". With no credential included, Kratos' list endpoint loads
// none (w5/133). A failed batch answers core.ErrIdentityLookupFailed beside
// the emails that did resolve (w5/m136).
func (k *KratosIdentities) LookupEmails(ctx context.Context, subjects []string) (map[string]string, error) {
	found, err := k.lookupMany(ctx, subjects)
	return emailsOf(found), err
}

// emailsOf keeps only each identity's email.
func emailsOf(identities map[string]IdentityAttrs) map[string]string {
	out := make(map[string]string, len(identities))
	for subject, attrs := range identities {
		out[subject] = attrs.Email
	}
	return out
}

// lookupMany reads subjects in batches of kratosBatchSize, including the
// named credentials. It returns the subjects that resolved, keyed as asked. A
// subject Kratos does not know is absent, and so is one that is not a UUID,
// such as a named platform client (bex-bootstrap), which is never sent: Kratos
// refuses a whole batch over one malformed id. A failed batch leaves its
// subjects absent too, and answers core.ErrIdentityLookupFailed, so a caller
// can tell them from subjects Kratos does not know.
func (k *KratosIdentities) lookupMany(ctx context.Context, subjects []string, credentials ...string) (map[string]IdentityAttrs, error) {
	asked := map[string][]string{} // Kratos' canonical id → the subjects spelling it
	var ids []string
	for _, subject := range subjects {
		id, err := uuid.Parse(subject)
		if err != nil {
			continue
		}
		canonical := id.String()
		if asked[canonical] == nil {
			ids = append(ids, canonical)
		}
		asked[canonical] = append(asked[canonical], subject)
	}
	out := make(map[string]IdentityAttrs, len(subjects))
	var err error
	for batch := range slices.Chunk(ids, kratosBatchSize) {
		query := url.Values{
			"ids":       batch,
			"page_size": {strconv.Itoa(len(batch))},
		}
		if len(credentials) > 0 {
			query["include_credential"] = credentials
		}
		var found []kratosIdentity
		if !k.get(ctx, "/admin/identities?"+query.Encode(), &found) {
			err = core.ErrIdentityLookupFailed
			continue
		}
		for _, id := range found {
			for _, subject := range asked[id.ID] {
				out[subject] = id.attrs()
			}
		}
	}
	return out, err
}

// BrowserSession reads one session: whether it is active, and when it expires.
// Kratos (v26.2.0) keeps a revoked session as inactive with its expiry
// unchanged, and answers core.ErrNotFound for one that was deleted with the rest
// of its identity's sessions. The errors leave out the session's id, which the
// request URL holds, because callers log them.
func (k *KratosIdentities) BrowserSession(ctx context.Context, id string) (active bool, expiresAt time.Time, err error) {
	var session struct {
		ID        string    `json:"id"`
		Active    bool      `json:"active"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	err = core.DoJSON(ctx, k.client(), http.MethodGet, k.AdminURL+"/admin/sessions/"+url.PathEscape(id), "", nil, http.StatusOK, &session)
	var status *core.HTTPStatusError
	var transport *url.Error
	switch {
	case errors.As(err, &status) && status.Code == http.StatusNotFound:
		return false, time.Time{}, core.ErrNotFound
	case errors.As(err, &status):
		return false, time.Time{}, fmt.Errorf("kratos session read returned %d", status.Code)
	case errors.As(err, &transport):
		return false, time.Time{}, fmt.Errorf("kratos session read: %w", transport.Err)
	case err != nil:
		return false, time.Time{}, fmt.Errorf("kratos session read: %w", err)
	case session.ID != id || session.ExpiresAt.IsZero():
		return false, time.Time{}, errors.New("kratos session read: the answer is not that session")
	}
	return session.Active, session.ExpiresAt, nil
}

// get decodes the admin API's answer to path, query included, into v; false on
// any failure.
func (k *KratosIdentities) get(ctx context.Context, path string, v any) bool {
	return core.DoJSON(ctx, k.client(), http.MethodGet, k.AdminURL+path, "", nil, http.StatusOK, v) == nil
}

func (id kratosIdentity) attrs() IdentityAttrs {
	// totp is presence-based: Kratos only writes the entry on enrollment.
	// webauthn needs its config inspected: Kratos mints a stub entry
	// (config.user_handle only, no registered keys) at password registration
	// because webauthn is an enabled method with identifier: true — so only a
	// non-empty config.credentials list counts as an enrolled second factor
	// (w4/020).
	_, totp := id.Credentials["totp"]
	webauthn := len(id.Credentials["webauthn"].Config.Credentials) > 0
	attrs := IdentityAttrs{Email: id.Traits.Email, EmailVerified: id.traitEmailVerified(), Name: id.Traits.Name, MFAEnabled: totp || webauthn}
	for _, identifier := range id.Credentials["oidc"].Identifiers {
		if userID, ok := strings.CutPrefix(identifier, githubOIDCProvider+":"); ok && userID != "" {
			attrs.GitHubUserID = userID
		}
	}
	return attrs
}

// githubOIDCProvider is the Kratos provider id of "Sign in with GitHub"
// (ADR012 §10, scripts/ops/auth-secrets.sh); its subject is the GitHub user id.
const githubOIDCProvider = "github"

// googleOIDCProvider is the Kratos provider id of "Sign in with Google"
// (ADR012 §10, w7/m465, scripts/ops/lib/kratos-oidc-fragment.sh).
const googleOIDCProvider = "google"

// GitHubUserIDs resolves which of subjects signed in with GitHub to their
// numeric GitHub user ids (ADR047 D11 links a PR commenter to a member this
// way). A subject without a GitHub sign-in is absent; a failed batch answers
// core.ErrIdentityLookupFailed beside the ones that resolved.
func (k *KratosIdentities) GitHubUserIDs(ctx context.Context, subjects []string) (map[string]string, error) {
	found, err := k.lookupMany(ctx, subjects, "oidc")
	out := make(map[string]string, len(found))
	for subject, attrs := range found {
		if attrs.GitHubUserID != "" {
			out[subject] = attrs.GitHubUserID
		}
	}
	return out, err
}
