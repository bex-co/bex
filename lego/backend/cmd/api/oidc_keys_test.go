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
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// The OIDC operator commands refuse a bad invocation or a missing dependency
// with exit 2 before they open the database, and print nothing to stdout.
func TestOIDCCommandsRefuseWithoutDependencies(t *testing.T) {
	for _, tc := range []struct {
		run  func(context.Context, *Config, []string, io.Writer, io.Writer) int
		cfg  Config
		args []string
		want string
	}{
		{runOIDCRotateKey, Config{}, []string{"--now"}, "usage: oidc-rotate-key"},
		{runOIDCRotateKey, Config{}, []string{"--apply"}, "BEX_CP_DB_URI is required"},
		{runOIDCTestToken, Config{}, []string{"tea-c0000000000000000000"}, "usage: oidc-test-token"},
		{runOIDCTestToken, Config{}, []string{"tea-abc", "srv-c0000000000000000000"}, "is not a workspace id"},
		{runOIDCTestToken, Config{CPDBURI: "postgres://cp"}, []string{"tea-c0000000000000000000", "srv-c0000000000000000000"}, "BEX_OIDC_ISSUER_URL and BEX_CP_DB_URI are required"},
	} {
		var out, errOut bytes.Buffer
		if code := tc.run(context.Background(), &tc.cfg, tc.args, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), tc.want) || out.Len() != 0 {
			t.Errorf("%q: exit %d, stderr %q, stdout %q; want 2 and %q", tc.args, code, errOut.String(), out.String(), tc.want)
		}
	}
}

// oidc-test-token, which scripts/oidc-issuer-verify.sh mints with, prints a
// token for a service in no environment with Render's standard-service
// claims beside the five it always had (ADR116 D3, w41/m7), and a UUID jti,
// since one person tests with it (w41/m9).
func TestOIDCTestTokenCarriesRendersClaims(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	const ws, srv = "tea-c0000000000000000000", "srv-c0000000000000000000"
	// A key that signs already. The one the command would bootstrap starts
	// signing at Postgres's now(), which a database in a Docker VM can put a
	// few milliseconds ahead of this host's clock: the command then found no
	// key signing yet.
	pool := openControlPlaneDB(context.Background(), uri)
	kid, der, err := oidcissuer.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO oidc_signing_keys (kid, private_key, created_at, activates_at)
		 VALUES ($1, $2, now() - interval '1 hour', now() - interval '1 hour')`, kid, der); err != nil {
		t.Fatal(err)
	}
	pool.Close()
	var out, errOut bytes.Buffer
	cfg := Config{OIDCIssuerURL: "https://oidc.bex.test", CPDBURI: uri}
	if code := runOIDCTestToken(context.Background(), &cfg, []string{ws, srv}, &out, &errOut); code != 0 {
		t.Fatalf("oidc-test-token: exit %d, stderr %q", code, errOut.String())
	}
	parts := strings.Split(strings.TrimSpace(out.String()), ".")
	if len(parts) != 3 {
		t.Fatalf("oidc-test-token printed %q, want one compact JWS", out.String())
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"iat", "exp"} {
		if _, ok := claims[k].(float64); !ok {
			t.Errorf("claim %s = %v, want a number", k, claims[k])
		}
		delete(claims, k)
	}
	if jti, _ := claims["jti"].(string); uuid.Validate(jti) != nil || len(jti) != 36 {
		t.Errorf("claim jti = %v, want a UUID string", claims["jti"])
	}
	delete(claims, "jti")
	want := map[string]any{
		"iss":            "https://oidc.bex.test/" + ws,
		"sub":            "workspace:" + ws + ":environment:default:service:" + srv,
		"aud":            oidcTestTokenAudience,
		"groups":         []any{"workspace:" + ws, "workspace:" + ws + ":environment:default", "workspace:" + ws + ":service:" + srv},
		"workspace_id":   ws,
		"environment_id": "default",
		"service_id":     srv,
		"is_preview":     false,
	}
	if !reflect.DeepEqual(claims, want) {
		t.Errorf("claims besides iat, exp and jti = %v, want exactly %v", claims, want)
	}
}
