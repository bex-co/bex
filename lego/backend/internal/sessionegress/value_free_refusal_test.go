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

package sessionegress

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// An egress refusal names the entry by its index in the list the caller sent,
// never by its value: a secret pasted into an allowlist must not come back in
// the message, REST params or GraphQL extensions (ADR006, w22/m1215).

// marker stands for a token pasted into an allowlist; refusals are checked
// for it in any case.
const marker = "sk-live-M1214MARKER"

// refusedAt fails unless err is code's 400 with reason, naming index (none
// for noIndex), and repeating the marker nowhere.
func refusedAt(t *testing.T, label string, err error, code, reason string, index int) *core.CodedError {
	t.Helper()
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != code {
		t.Fatalf("%s: err = %#v, want %s", label, err, code)
	}
	params, _ := json.Marshal(coded.Params)
	extensions, _ := json.Marshal(coded.Extensions())
	for part, text := range map[string]string{"message": err.Error(), "params": string(params), "extensions": string(extensions)} {
		if strings.Contains(strings.ToLower(text), "m1214marker") {
			t.Errorf("%s: the %s repeats the value: %s", label, part, text)
		}
	}
	if coded.Params["reason"] != reason {
		t.Errorf("%s: reason = %v, want %s", label, coded.Params["reason"], reason)
	}
	got, named := coded.Params["index"]
	switch {
	case index == noIndex && named:
		t.Errorf("%s: params = %v, want no index", label, coded.Params)
	case index != noIndex && got != index:
		t.Errorf("%s: params = %v, want index %d", label, coded.Params, index)
	}
	return coded
}

func TestAllowlistRefusalsNameTheIndexNotTheValue(t *testing.T) {
	host := strings.ToLower(marker) + ".example.com"
	for _, tc := range []struct {
		name    string
		entries []string
		reason  string
		index   int
	}{
		{"whitespace", []string{"docs.example.com", " " + host}, "whitespace", 1},
		{"scheme", []string{"https://" + marker + ".example.com"}, "not_a_hostname", 0},
		{"single label", []string{"docs.example.com", "api.example.net", marker}, "not_a_hostname", 2},
		{"ip literal", []string{host, "192.0.2.1"}, "ip_literal", 1},
		{"private name", []string{marker + ".internal"}, "private_name", 0},
		{"duplicate", []string{host, strings.ToUpper(host)}, "duplicate", 1},
		{"baseline", []string{host, "api.anthropic.com"}, "already_baseline", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ExtraDestinations(tc.entries)
			refusedAt(t, "ExtraDestinations", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", tc.reason, tc.index)
		})
	}

	tooMany := make([]string, maxExtraDestinations+1)
	for i := range tooMany {
		tooMany[i] = marker + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".example.com"
	}
	_, err := ExtraDestinations(tooMany)
	refusedAt(t, "too many", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", "too_many_entries", noIndex)

	// A stored or merged list is not in the caller's order: its refusal keeps
	// the reason and names no position.
	_, err = MergedDestinations([]string{host, " " + host})
	refusedAt(t, "MergedDestinations", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", "whitespace", noIndex)

	// A session's policy is rendered from the list the session stored: its
	// refusal names no position either.
	err = (&Manager{Client: fakePolicyClient(t)}).PrepareSetup(context.Background(), "tea-test-sandbox", "ags-test", "https://models.example.com/v1", Egress{Hosts: []string{host, " " + host}})
	refusedAt(t, "PrepareSetup", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", "whitespace", noIndex)

	// The policy renders a sorted list: its baseline refusal names no position.
	_, err = (&Manager{}).policy("tea-test-sandbox", "ags-test", PhaseSetup, "https://models.example.com/v1", Egress{Hosts: []string{host, "github.com"}})
	refusedAt(t, "policy", err, "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", "already_baseline", noIndex)
}

func TestSandboxRuleRefusalsNameTheIndexNotTheValue(t *testing.T) {
	host := strings.ToLower(marker) + ".example.com"
	for _, tc := range []struct {
		name    string
		domains []string
		reason  string
		index   int
	}{
		{"scheme", []string{"docs.example.com", "https://" + host}, "not_a_hostname", 1},
		{"space", []string{host + " "}, "not_a_hostname", 0},
		{"uppercase", []string{"docs.example.com", "api.example.net", marker + ".example.com"}, "not_lowercase", 2},
		{"ip literal", []string{host, "192.0.2.1"}, "ip_literal", 1},
		{"single label", []string{strings.ToLower(marker)}, "not_a_hostname", 0},
		{"private name", []string{"docs.example.com", strings.ToLower(marker) + ".internal"}, "private_name", 1},
		{"duplicate", []string{host, "docs.example.com", host}, "duplicate", 2},
		{"too long", []string{strings.Repeat(strings.ToLower(marker)+".", 15) + "com"}, "too_long", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := SandboxAllowList(tc.domains)
			coded := refusedAt(t, "SandboxAllowList", err, CodeSandboxPolicyInvalid, tc.reason, tc.index)
			if coded.Params["field"] != "networkPolicy.rules" {
				t.Errorf("params = %v, want field networkPolicy.rules", coded.Params)
			}
		})
	}
}
