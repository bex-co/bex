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

package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// TestVerifyReportsRendersClaimsAsTheTokenHasThem: scripts/oidc-issuer-verify.sh
// reads Render's groups and structured claims from this report, so each
// prints as the token has it, a claim the token lacks as null (never false),
// and the report names every claim the token carries.
func TestVerifyReportsRendersClaimsAsTheTokenHasThem(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public := jose.JSONWebKey{Key: &key.PublicKey, Algorithm: string(jose.ES256), Use: "sig"}
	thumbprint, err := public.Thumbprint(crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	public.KeyID = base64.RawURLEncoding.EncodeToString(thumbprint)
	var issuer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tea-c0000000000000000000/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "jwks_uri": issuer + "/.well-known/jwks.json", "id_token_signing_alg_values_supported": []string{"ES256"}})
		case "/tea-c0000000000000000000/.well-known/jwks.json":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{public}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	issuer = srv.URL + "/tea-c0000000000000000000"
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: key, KeyID: public.KeyID}}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	report := func(claims map[string]any) map[string]any {
		t.Helper()
		payload, err := json.Marshal(claims)
		if err != nil {
			t.Fatal(err)
		}
		signed, err := signer.Sign(payload)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := signed.CompactSerialize()
		if err != nil {
			t.Fatal(err)
		}
		rep, err := verify(issuer, "bex-oidc-verify", raw)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		out, err := json.Marshal(rep)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(out, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	now := time.Now().Unix()
	five := map[string]any{"iss": issuer, "sub": "workspace:tea-c0000000000000000000:environment:default:service:srv-c0000000000000000000", "aud": "bex-oidc-verify", "iat": now, "exp": now + 3600}
	groups := []any{"workspace:tea-c0000000000000000000", "workspace:tea-c0000000000000000000:environment:default", "workspace:tea-c0000000000000000000:service:srv-c0000000000000000000"}
	render := maps.Clone(five)
	maps.Copy(render, map[string]any{"groups": groups, "workspace_id": "tea-c0000000000000000000", "environment_id": "default", "service_id": "srv-c0000000000000000000", "is_preview": false})

	render["jti"] = "8b7696d4-40d4-4bb6-a26a-36ad32f47a21"
	got := report(render)
	want := map[string]any{"groups": groups, "workspace_id": "tea-c0000000000000000000", "environment_id": "default", "service_id": "srv-c0000000000000000000", "is_preview": false, "parent_service_id": nil,
		"jti":    "8b7696d4-40d4-4bb6-a26a-36ad32f47a21",
		"claims": []any{"aud", "environment_id", "exp", "groups", "iat", "is_preview", "iss", "jti", "service_id", "sub", "workspace_id"}}
	for k, v := range want {
		if !reflect.DeepEqual(got[k], v) {
			t.Errorf("Render's token: %s = %#v, want %#v", k, got[k], v)
		}
	}
	if got["kid"] != public.KeyID || !reflect.DeepEqual(got["jwksKids"], []any{public.KeyID}) {
		t.Errorf("kid %v jwksKids %v, want %s", got["kid"], got["jwksKids"], public.KeyID)
	}

	// A token signed before the claims: each prints as null, never false.
	got = report(five)
	for _, k := range []string{"groups", "workspace_id", "environment_id", "service_id", "is_preview", "jti"} {
		if v, present := got[k]; !present || v != nil {
			t.Errorf("a token without %s reports %#v (present %v), want null", k, v, present)
		}
	}
	if !reflect.DeepEqual(got["claims"], []any{"aud", "exp", "iat", "iss", "sub"}) {
		t.Errorf("claims = %v, want the five", got["claims"])
	}

	// is_preview as a string is reported as the string a CEL == false refuses.
	render["is_preview"] = "false"
	if got = report(render); got["is_preview"] != "false" {
		t.Errorf("a string is_preview reports %#v, want the string", got["is_preview"])
	}
}

// TestExchangeOnceRefusesAReplayedJTI is the relying party
// the kind proof (lego/operator/internal/oidccsi, TestKindProof) exchanges each
// instance's token with:
// as Anthropic's check_jti, a jti it accepted is refused until its token
// expires, another jti is accepted, and a token without one is not subject to
// the check.
func TestExchangeOnceRefusesAReplayedJTI(t *testing.T) {
	path := t.TempDir() + "/seen"
	now := time.Now()
	token := func(jti string, exp time.Time) report {
		r := report{Expiry: exp.Unix()}
		if jti != "" {
			r.JTI = json.RawMessage(`"` + jti + `"`)
		}
		return r
	}
	one, two := token("11111111-1111-4111-8111-111111111111", now.Add(time.Hour)), token("22222222-2222-4222-8222-222222222222", now.Add(time.Hour))
	if err := exchangeOnce(path, one, now); err != nil {
		t.Fatalf("first exchange: %v", err)
	}
	if err := exchangeOnce(path, two, now); err != nil {
		t.Fatalf("another jti's first exchange: %v", err)
	}
	for _, r := range []report{one, two} {
		if err := exchangeOnce(path, r, now); !errors.Is(err, errJTIReused) {
			t.Fatalf("second exchange of %s: %v, want jti_reused", r.JTI, err)
		}
	}
	for range 2 {
		if err := exchangeOnce(path, token("", now.Add(time.Hour)), now); err != nil {
			t.Fatalf("a token without a jti: %v", err)
		}
	}
	// Past the token's exp its jti is forgotten (the token itself no longer
	// verifies), so the file does not grow without bound.
	if err := exchangeOnce(path, one, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("after exp: %v", err)
	}
	if err := exchangeOnce(path, token("not-a-string", now), now); err != nil {
		t.Fatalf("a well-formed jti: %v", err)
	}
	bad := report{rendersClaims: rendersClaims{JTI: json.RawMessage(`42`)}, Expiry: now.Add(time.Hour).Unix()}
	if err := exchangeOnce(path, bad, now); err == nil {
		t.Fatal("a numeric jti was accepted")
	}
}
