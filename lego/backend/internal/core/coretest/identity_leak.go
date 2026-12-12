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

package coretest

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

var ownIDPattern = regexp.MustCompile(`own-[0-9a-v]{20}`)

// AssertNoIdentityLeak fails when a response body names a person by anything
// but their usr- id (w9/m1019): body is marshalled to JSON and searched for
// each sentinel (a person's identity subject, an API key's client id, a
// deleted person's marker, as the test seeded them) and for any own- id. Every
// contract test that seeds known UUIDs runs each REST, GraphQL and MCP reply
// through it, so a projection that stops naming people fails the suite on the
// surface that leaked.
func AssertNoIdentityLeak(t testing.TB, surface string, body any, sentinels ...string) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("%s: marshal: %v", surface, err)
	}
	text := string(raw)
	for _, s := range sentinels {
		if s != "" && strings.Contains(text, s) {
			t.Errorf("%s answered the identity %q: a person is named by their usr- id\n%s", surface, s, text)
		}
	}
	if own := ownIDPattern.FindString(text); own != "" {
		t.Errorf("%s answered the internal id %q: a person is named by their usr- id\n%s", surface, own, text)
	}
}
