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

// Command oidc-verify checks a Managed OIDC token the way a relying party
// does, given only an issuer URL (docs/ADR116-managed-oidc.md). It is the
// independent half of scripts/oidc-issuer-verify.sh: go-oidc and go-jose,
// sharing no code with bex-api's signer.
//
//	oidc-verify --issuer https://oidc.bex.co/tea-… --audience bex-oidc-verify < token
//
// It fetches the issuer's discovery document (whose issuer must equal the
// URL given), then its JWKS, verifies the token's ES256 signature, iss, aud
// and exp, checks that every published kid is its key's RFC 7638 thumbprint,
// and prints the verified claims, the name of every claim the token carries
// and the published kids as JSON. Render's groups, structured claims and jti
// print as the token has them, null when it lacks one, so a missing
// is_preview never reads as false. Any failure exits 1.
//
//	oidc-verify --issuer … --audience … --seen <file> < token
//
// With --seen it is also a relying party that checks replay, as Anthropic's
// check_jti and OpenAI's "Prevent assertion replay" do: it accepts a token
// whose jti it has not accepted before, and records the jti in the file until
// the token's exp; a jti already there is refused, exit 1, "jti_reused". A
// token without a jti is not subject to it ("Assertions without a jti claim
// are not subject to it"). The kind proof (lego/operator/internal/oidccsi,
// TestKindProof) exchanges
// each instance's token with it (w41/m9).
package main

import (
	"bufio"
	"context"
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

type report struct {
	Issuer   string   `json:"iss"`
	Subject  string   `json:"sub"`
	Audience []string `json:"aud"`
	IssuedAt int64    `json:"iat"`
	Expiry   int64    `json:"exp"`
	rendersClaims
	Claims []string `json:"claims"`
	KeyID  string   `json:"kid"`
	Kids   []string `json:"jwksKids"`
}

// rendersClaims are Render's groups and structured claims
// (render.com/docs/oidc § Scoping access with claims), byte for byte as the
// token has them: is_preview the string "false" prints as such, and an
// absent claim as null.
type rendersClaims struct {
	Groups          json.RawMessage `json:"groups"`
	WorkspaceID     json.RawMessage `json:"workspace_id"`
	EnvironmentID   json.RawMessage `json:"environment_id"`
	ServiceID       json.RawMessage `json:"service_id"`
	IsPreview       json.RawMessage `json:"is_preview"`
	ParentServiceID json.RawMessage `json:"parent_service_id"`
	// JTI is Render's "unique token ID, represented as a UUID string".
	JTI json.RawMessage `json:"jti"`
}

func main() {
	issuer := flag.String("issuer", "", "the workspace's issuer URL, e.g. https://oidc.bex.co/tea-…")
	audience := flag.String("audience", "", "the audience the token must carry")
	seen := flag.String("seen", "", "a file of the jtis already exchanged: refuse one of them, record a new one")
	flag.Parse()
	if *issuer == "" || *audience == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: oidc-verify --issuer <url> --audience <aud> [--seen <file>] < token")
		os.Exit(2)
	}
	raw, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && raw == "" {
		fmt.Fprintln(os.Stderr, "oidc-verify: no token on stdin")
		os.Exit(2)
	}
	out, err := verify(*issuer, *audience, strings.TrimSpace(raw))
	if err == nil && *seen != "" {
		err = exchangeOnce(*seen, out, time.Now())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "oidc-verify:", err)
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

// errJTIReused is a second exchange of one jti, as Anthropic names it.
var errJTIReused = errors.New("jti_reused: this token's jti was already exchanged")

// exchangeOnce is the replay check of a relying party that keeps every jti it
// accepted until that token's exp, in the file at path: one line per jti,
// "<jti> <exp>". It refuses rep's jti when the file holds it, and records it
// otherwise. A token without a jti passes unrecorded.
func exchangeOnce(path string, rep report, now time.Time) error {
	var jti string
	if len(rep.JTI) == 0 || string(rep.JTI) == "null" {
		return nil
	}
	if err := json.Unmarshal(rep.JTI, &jti); err != nil || jti == "" {
		return fmt.Errorf("the token's jti %s is not a string", rep.JTI)
	}
	held, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var kept []string
	for line := range strings.Lines(string(held)) {
		var seenJTI string
		var exp int64
		if _, err := fmt.Sscanf(line, "%s %d", &seenJTI, &exp); err != nil || exp <= now.Unix() {
			continue // expired: the token itself is refused now
		}
		if seenJTI == jti {
			return errJTIReused
		}
		kept = append(kept, fmt.Sprintf("%s %d\n", seenJTI, exp))
	}
	kept = append(kept, fmt.Sprintf("%s %d\n", jti, rep.Expiry))
	return os.WriteFile(path, []byte(strings.Join(kept, "")), 0o600)
}

func verify(issuer, audience, raw string) (report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return report{}, err
	}
	idt, err := provider.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}}).Verify(ctx, raw)
	if err != nil {
		return report{}, err
	}
	var meta struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := provider.Claims(&meta); err != nil {
		return report{}, err
	}
	kids, err := publishedKids(ctx, meta.JWKSURI)
	if err != nil {
		return report{}, err
	}
	sig, err := jose.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return report{}, err
	}
	var render rendersClaims
	var all map[string]json.RawMessage
	if err := idt.Claims(&render); err != nil {
		return report{}, err
	}
	if err := idt.Claims(&all); err != nil {
		return report{}, err
	}
	return report{
		Issuer: idt.Issuer, Subject: idt.Subject, Audience: idt.Audience,
		IssuedAt: idt.IssuedAt.Unix(), Expiry: idt.Expiry.Unix(),
		rendersClaims: render, Claims: slices.Sorted(maps.Keys(all)),
		KeyID: sig.Signatures[0].Header.KeyID, Kids: kids,
	}, nil
}

// publishedKids reads the JWKS and refuses a key that is not a P-256 ES256
// signing key named by its RFC 7638 thumbprint.
func publishedKids(ctx context.Context, uri string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", uri, resp.Status)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, err
	}
	if len(set.Keys) == 0 {
		return nil, errors.New("the JWKS publishes no key")
	}
	kids := make([]string, 0, len(set.Keys))
	for _, k := range set.Keys {
		tp, err := k.Thumbprint(crypto.SHA256)
		if err != nil {
			return nil, err
		}
		if want := base64.RawURLEncoding.EncodeToString(tp); k.KeyID != want {
			return nil, fmt.Errorf("kid %q is not the key's RFC 7638 thumbprint %q", k.KeyID, want)
		}
		if k.Algorithm != string(jose.ES256) || k.Use != "sig" || !k.IsPublic() || !k.Valid() {
			return nil, fmt.Errorf("key %s is not a public ES256 signing key", k.KeyID)
		}
		kids = append(kids, k.KeyID)
	}
	return kids, nil
}
