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
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The driver's redact.test.ts runs the same cases against its redactor, so
// the transcript and a stored result replace exactly the same text.
func TestSecretRedactionMatchesTheDriversFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/secret-redaction.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string          `json:"name"`
		Secrets [][2]string     `json:"secrets"`
		Input   json.RawMessage `json:"input"`
		Want    json.RawMessage `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the fixture has no case")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			secrets := make([]secretValue, len(c.Secrets))
			for i, pair := range c.Secrets {
				secrets[i] = secretValue{name: pair[0], value: pair[1]}
			}
			got, changed := newSecretRedactor(secrets).redact(jsonValue(c.Input))
			want := jsonValue(c.Want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("redacted = %s, want %s", mustJSON(got), c.Want)
			}
			if wantChanged := !reflect.DeepEqual(jsonValue(c.Input), want); changed != wantChanged {
				t.Fatalf("changed = %v, want %v", changed, wantChanged)
			}
		})
	}
}
