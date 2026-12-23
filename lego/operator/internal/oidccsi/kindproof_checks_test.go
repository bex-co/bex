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

package oidccsi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// The checks the kind proof (kindproof_test.go, build tag oidcproof) runs on
// what each pod reads. They are pure, so these tests pin them in every run,
// without a cluster.

// tokenRead is one pod's reading of one provider's token file.
type tokenRead struct {
	what, pod, provider string
	fileEnv             string // the provider's file variable in the container
	writable            bool   // a write to the file succeeded
	raw                 string // the token; never printed
}

// proofAudience is each provider the proof's pods read, by its audience.
var proofAudience = map[string]string{"aws": "sts.amazonaws.com", "anthropic": "api.anthropic.com"}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// jwtPayload decodes a token's payload without verifying it: the exchange
// verifies.
func jwtPayload(raw string) (map[string]any, error) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return nil, errors.New("not a compact JWT")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	return claims, json.Unmarshal(body, &claims)
}

// jtiOf is the token's jti, "" when it has none or is unreadable.
func jtiOf(raw string) string {
	claims, err := jwtPayload(raw)
	if err != nil {
		return ""
	}
	jti, _ := claims["jti"].(string)
	return jti
}

// checkReads checks each read: the path its variable names, a read-only
// file, Render's sub and the provider's audience, a 60-minute life, and a
// UUID v4 jti that no token in seen carries; then exchanges it once. seen
// gains each jti, for the reads after these. lines name what passed, by jti
// prefix only.
func checkReads(reads []tokenRead, sub string, seen map[string]string, exchange func(raw, audience string) error) (lines, failures []string) {
	for _, r := range reads {
		at := r.what + " " + r.pod + ": " + r.provider
		audience := proofAudience[r.provider]
		if want := "/var/lib/render/oidc/" + r.provider + ".jwt"; r.fileEnv != want {
			failures = append(failures, fmt.Sprintf("%s's variable names %q, not %s", at, r.fileEnv, want))
		}
		if r.writable {
			failures = append(failures, at+".jwt is writable")
		}
		claims, err := jwtPayload(r.raw)
		if err != nil {
			failures = append(failures, at+"'s file holds no token")
			continue
		}
		exp, _ := claims["exp"].(float64)
		iat, _ := claims["iat"].(float64)
		if claims["sub"] != sub || claims["aud"] != audience || exp-iat != 3600 {
			failures = append(failures, fmt.Sprintf("%s's claims are not Render's for aud %s", at, audience))
		}
		jti, _ := claims["jti"].(string)
		if !uuidV4.MatchString(jti) {
			failures = append(failures, at+"'s token carries no UUID v4 jti")
			continue
		}
		if earlier, ok := seen[jti]; ok {
			failures = append(failures, fmt.Sprintf("%s's jti %s… is the one %s carries", at, jti[:8], earlier))
			continue
		}
		seen[jti] = at
		if err := exchange(r.raw, audience); err != nil {
			failures = append(failures, fmt.Sprintf("%s's first exchange was refused: %v", at, err))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s.jwt jti %s…: exchanged once", at, jti[:8]))
	}
	return lines, failures
}

// proofToken is an unsigned token with the proof service's claims.
func proofToken(t *testing.T, jti, aud string) string {
	t.Helper()
	claims := map[string]any{"sub": proofSub, "aud": aud, "iat": 1000, "exp": 4600}
	if jti != "" {
		claims["jti"] = jti
	}
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return "eyJhbGciOiJFUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(body) + ".c2ln"
}

// proofSub is the sub of the proof's service.
const proofSub = "workspace:tea-d4ahtvtpdjhs73eclslg:environment:evm-d4ahtvtpdjhs73eclsm0:service:srv-d4ahtvtpdjhs73eclsmg"

// TestCheckReadsCatchesWhatTheKindProofExistsFor: pods that each read tokens
// of their own pass, and each failure the proof is for fails it.
func TestCheckReadsCatchesWhatTheKindProofExistsFor(t *testing.T) {
	read := func(pod, provider, jti string) tokenRead {
		return tokenRead{what: "instance", pod: pod, provider: provider, fileEnv: "/var/lib/render/oidc/" + provider + ".jwt",
			raw: proofToken(t, jti, proofAudience[provider])}
	}
	jti := func(n int) string { return fmt.Sprintf("%08x-0000-4000-8000-000000000000", n) }
	healthy := []tokenRead{read("web-a", "aws", jti(1)), read("web-a", "anthropic", jti(2)), read("web-b", "aws", jti(3)), read("web-b", "anthropic", jti(4))}
	replays := map[string]bool{}
	once := func(raw, _ string) error { // a relying party that refuses a replay
		if id := jtiOf(raw); replays[id] {
			return errors.New("jti_reused")
		} else if id != "" {
			replays[id] = true
		}
		return nil
	}
	lines, failures := checkReads(healthy, proofSub, map[string]string{}, once)
	if len(failures) != 0 || len(lines) != 4 {
		t.Fatalf("healthy reads: lines %v failures %v", lines, failures)
	}
	if strings.Contains(strings.Join(lines, "\n"), "eyJ") {
		t.Fatal("a line printed a token")
	}

	for name, tc := range map[string]struct {
		reads []tokenRead
		want  string
	}{
		"two instances share a jti": {[]tokenRead{read("web-a", "aws", jti(5)), read("web-b", "aws", jti(5))}, "web-b: aws's jti 00000005… is the one instance web-a: aws carries"},
		"a token without a jti":     {[]tokenRead{read("web-a", "aws", "")}, "carries no UUID v4 jti"},
		"a jti that is not v4":      {[]tokenRead{read("web-a", "aws", "00000006-0000-1000-8000-000000000000")}, "carries no UUID v4 jti"},
		"another path":              {[]tokenRead{func() tokenRead { r := read("web-a", "aws", jti(7)); r.fileEnv = "/tmp/aws"; return r }()}, `variable names "/tmp/aws"`},
		"a writable file":           {[]tokenRead{func() tokenRead { r := read("web-a", "aws", jti(8)); r.writable = true; return r }()}, "aws.jwt is writable"},
		"another audience": {[]tokenRead{func() tokenRead {
			r := read("web-a", "aws", jti(9))
			r.raw = proofToken(t, jti(9), "api.openai.com")
			return r
		}()}, "not Render's for aud sts.amazonaws.com"},
		"no token at all": {[]tokenRead{func() tokenRead { r := read("web-a", "aws", jti(10)); r.raw = ""; return r }()}, "holds no token"},
	} {
		_, failures := checkReads(tc.reads, proofSub, map[string]string{}, once)
		if !strings.Contains(strings.Join(failures, "\n"), tc.want) {
			t.Errorf("%s: failures %v, want one naming %q", name, failures, tc.want)
		}
	}
	refused := func(string, string) error { return errors.New("issuer unreachable") }
	if _, failures := checkReads([]tokenRead{read("web-a", "aws", jti(11))}, proofSub, map[string]string{}, refused); len(failures) != 1 ||
		!strings.Contains(failures[0], "first exchange was refused") {
		t.Errorf("a refused exchange: failures %v", failures)
	}
}
