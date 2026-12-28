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

package agentsessions

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// Digests are kept with every keyed turn and queued message, so the encoding
// is a stored format: a change to it answers a retry sent across the deploy
// with AGENT_SESSION_IDEMPOTENCY_KEY_REUSED.
func TestSteerRequestHashKeepsItsStoredEncoding(t *testing.T) {
	no := false
	for name, tc := range map[string]struct {
		req  SteerRequest
		body string
	}{
		"prompt only": {SteerRequest{}, `{"p":"go","r":{}}`},
		"everything": {
			SteerRequest{EgressAllowlist: []string{"a.example.com"}, AttachmentIDs: []string{"att-1"}, OutputSchema: map[string]any{"type": "object"},
				OutputRequired: &no, SessionSecretsInput: SessionSecretsInput{SecretNames: []string{"ONE"}}, Model: "m"},
			`{"p":"go","r":{"egressAllowlist":["a.example.com"],"attachmentIds":["att-1"],"outputSchema":{"type":"object"},"outputRequired":false,"secretNames":["ONE"],"model":"m"}}`,
		},
		"output required by default": {SteerRequest{OutputSchema: map[string]any{"type": "object"}}, `{"p":"go","r":{"outputSchema":{"type":"object"}}}`},
		"inline secret by name only": {
			SteerRequest{SessionSecretsInput: SessionSecretsInput{SecretNames: []string{"TWO"}, Secrets: []SecretInput{{Name: "ONE", Value: "hidden"}}}},
			`{"p":"go","r":{"secretNames":["ONE","TWO"]}}`,
		},
	} {
		output, err := parseTurnOutput(tc.req.OutputSchema, tc.req.OutputRequired)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := steerRequestHash("go", tc.req, output)
		sum := sha256.Sum256([]byte(tc.body))
		if want := hex.EncodeToString(sum[:]); err != nil || got != want {
			t.Errorf("%s: digest = %s, %v; want that of %s", name, got, err, tc.body)
		}
	}
}

// The digest covers the normalized request (ADR047 D12, as idempotencyOf
// does for a create): reordering attachmentIds, egressAllowlist or the
// invoked skills (unique by name, dispatched by name), or repeating an
// egress entry the effective allowlist dedupes, is the same message and
// hashes the same; a different attachment, destination or skill argument
// does not.
func TestSteerRequestHashNormalizesSetLikeLists(t *testing.T) {
	base := SteerRequest{
		EgressAllowlist: []string{"a.example.com", "b.example.com"},
		AttachmentIDs:   []string{"att-1", "att-2"},
		Skills:          []SkillInvocation{{Name: "release", Arguments: "v1"}, {Name: "deploy", Arguments: "api"}},
	}
	output, err := parseTurnOutput(base.OutputSchema, base.OutputRequired)
	if err != nil {
		t.Fatal(err)
	}
	want, err := steerRequestHash("go", base, output)
	if err != nil {
		t.Fatal(err)
	}
	variants := map[string]SteerRequest{
		"reordered": {
			EgressAllowlist: []string{"b.example.com", "a.example.com"},
			AttachmentIDs:   []string{"att-2", "att-1"},
			Skills:          []SkillInvocation{{Name: "deploy", Arguments: "api"}, {Name: "release", Arguments: "v1"}},
		},
		"respelt egress case": {
			EgressAllowlist: []string{"A.Example.Com", "B.EXAMPLE.COM"},
			AttachmentIDs:   []string{"att-1", "att-2"},
			Skills:          []SkillInvocation{{Name: "release", Arguments: "v1"}, {Name: "deploy", Arguments: "api"}},
		},
		"duplicated egress": {
			EgressAllowlist: []string{"a.example.com", "a.example.com", "b.example.com"},
			AttachmentIDs:   []string{"att-1", "att-2"},
			Skills:          []SkillInvocation{{Name: "release", Arguments: "v1"}, {Name: "deploy", Arguments: "api"}},
		},
	}
	for name, req := range variants {
		got, err := steerRequestHash("go", req, output)
		if err != nil || got != want {
			t.Errorf("%s: digest = %s, %v; want %s", name, got, err, want)
		}
	}
	different := base
	different.AttachmentIDs = []string{"att-1", "att-3"}
	if got, err := steerRequestHash("go", different, output); err != nil || got == want {
		t.Errorf("different attachmentIds digest = %s, %v; want a change from %s", got, err, want)
	}
	different = base
	different.EgressAllowlist = []string{"a.example.com", "c.example.com"}
	if got, err := steerRequestHash("go", different, output); err != nil || got == want {
		t.Errorf("different egressAllowlist digest = %s, %v; want a change from %s", got, err, want)
	}
	different = base
	different.Skills = []SkillInvocation{{Name: "release", Arguments: "v2"}, {Name: "deploy", Arguments: "api"}}
	if got, err := steerRequestHash("go", different, output); err != nil || got == want {
		t.Errorf("different skill arguments digest = %s, %v; want a change from %s", got, err, want)
	}
	// An empty list digests as an omitted one on every list field, as the
	// create digest's census pins (#685's egress cell; sortedIDsOf now
	// nils an empty result, and the steer's fields carry omitempty).
	omitted, err := steerRequestHash("go", SteerRequest{}, output)
	if err != nil {
		t.Fatal(err)
	}
	spelt := SteerRequest{EgressAllowlist: []string{}, AttachmentIDs: []string{}, Skills: []SkillInvocation{}}
	if got, err := steerRequestHash("go", spelt, output); err != nil || got != omitted {
		t.Errorf("empty lists vs omitted: digest = %s, %v; want %s", got, err, omitted)
	}
}
