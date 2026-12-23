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

package oidcissuer_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
)

// TestRendersProviderRulesScopeABexToken evaluates each standard-service rule
// render.com/docs/oidc gives (§ Setup and § Controlling access for preview
// services, read 2026-12-22 at cbcf7e0e3504) against bex tokens, as each
// provider reads the decoded claims (ADR116 D3, w41/m7): a rule accepts a
// token for a service in its scope and refuses one outside it. There is no
// CEL in lego/backend, so the Anthropic expressions are written out in Go
// with CEL's typing: == false holds for the boolean only.
func TestRendersProviderRulesScopeABexToken(t *testing.T) {
	f := newFixture(t, "https://oidc.bex.co", time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	const srvB = "srv-d4ahtvtpdjhs73eclsmg"
	claimsOf := func(sub oidcissuer.Subject) map[string]any {
		t.Helper()
		tok, err := f.issuer.Mint(sub, "api.anthropic.com")
		if err != nil {
			t.Fatal(err)
		}
		_, payload := tokenParts(t, tok.Raw)
		return payload
	}
	inEnv := claimsOf(oidcissuer.Subject{Workspace: wsA, Environment: evmA, Service: srvA})     // srvA in evmA
	noEnv := claimsOf(oidcissuer.Subject{Workspace: wsA, Service: srvB})                        // srvB in no environment
	cron := claimsOf(oidcissuer.Subject{Workspace: wsA, Environment: evmA, Service: crnA})      // a cron job in evmA
	elsewhere := claimsOf(oidcissuer.Subject{Workspace: wsB, Environment: evmA, Service: srvA}) // another workspace

	member := func(group string) func(map[string]any) bool {
		return func(c map[string]any) bool {
			groups, _ := c["groups"].([]any)
			return slices.Contains(groups, any(group))
		}
	}
	standard := func(c map[string]any) bool { v, ok := c["is_preview"].(bool); return ok && !v }
	sub := func(c map[string]any) string { s, _ := c["sub"].(string); return s }
	envPrefix := "workspace:" + wsA + ":environment:" + evmA + ":"

	for _, rule := range []struct {
		name    string
		accepts func(map[string]any) bool
		want    []map[string]any // the tokens it accepts, of inEnv, noEnv, cron, elsewhere
	}{
		{"GCP google.groups=assertion.groups, principalSet group/workspace:<tea>", member("workspace:" + wsA), []map[string]any{inEnv, noEnv, cron}},
		{"Atlas Group Membership workspace:<tea>", member("workspace:" + wsA), []map[string]any{inEnv, noEnv, cron}},
		{"Atlas Group Membership workspace:<tea>:environment:<evm>", member("workspace:" + wsA + ":environment:" + evmA), []map[string]any{inEnv, cron}},
		{"Atlas Group Membership workspace:<tea>:environment:default", member("workspace:" + wsA + ":environment:default"), []map[string]any{noEnv}},
		{"Atlas Group Membership workspace:<tea>:service:<srv>", member("workspace:" + wsA + ":service:" + srvA), []map[string]any{inEnv}},
		{"Atlas Group Membership workspace:<tea>:service:<crn>", member("workspace:" + wsA + ":service:" + crnA), []map[string]any{cron}},
		{"Anthropic claims.is_preview == false", standard, []map[string]any{inEnv, noEnv, cron, elsewhere}},
		{"Anthropic claims.sub.startsWith(<env prefix>) && claims.is_preview == false",
			func(c map[string]any) bool { return strings.HasPrefix(sub(c), envPrefix) && standard(c) }, []map[string]any{inEnv, cron}},
		{"OpenAI sub workspace:<tea>:environment:<evm>:service:* with is_preview false",
			func(c map[string]any) bool { return strings.HasPrefix(sub(c), envPrefix+"service:") && standard(c) }, []map[string]any{inEnv, cron}},
		{"AWS StringEquals sub", func(c map[string]any) bool { return sub(c) == envPrefix+"service:"+srvA }, []map[string]any{inEnv}},
	} {
		for name, tok := range map[string]map[string]any{"in the environment": inEnv, "in no environment": noEnv, "a cron job": cron, "in another workspace": elsewhere} {
			want := slices.ContainsFunc(rule.want, func(w map[string]any) bool { return w["sub"] == tok["sub"] })
			if got := rule.accepts(tok); got != want {
				t.Errorf("%s: a service %s (sub %s): accepted %v, want %v", rule.name, name, tok["sub"], got, want)
			}
		}
	}
}
