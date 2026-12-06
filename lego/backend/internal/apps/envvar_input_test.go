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

package apps

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func decodeEnvVars(t *testing.T, body string) []envVarInput {
	t.Helper()
	var in []envVarInput
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return in
}

func TestEnvVarInputGenerateValue(t *testing.T) {
	env, err := toEnvVars(decodeEnvVars(t, `[{"key":"GEN","generateValue":true},{"key":"LIT","value":"abc"}]`))
	if err != nil {
		t.Fatalf("toEnvVars: %v", err)
	}
	if len(env) != 2 || env[1].Value != "abc" {
		t.Fatalf("env = %+v", env)
	}
	if len(env[0].Value) != 44 {
		t.Fatalf("generated value len = %d, want 44", len(env[0].Value))
	}
	again, err := toEnvVars(decodeEnvVars(t, `[{"key":"GEN","generateValue":true}]`))
	if err != nil || again[0].Value == env[0].Value {
		t.Fatalf("generated values must be fresh: err=%v", err)
	}
}

func TestEnvVarInputBothAndNeitherRefused(t *testing.T) {
	for _, body := range []string{
		`[{"key":"X","value":"v","generateValue":true}]`,
		`[{"key":"X","value":"","generateValue":true}]`,
		`[{"key":"X"}]`,
		`[{"key":"X","generateValue":false}]`,
		// A null value is not one (w33/m803, w31/359).
		`[{"key":"X","value":null}]`,
	} {
		_, err := toEnvVars(decodeEnvVars(t, body))
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "ENVIRONMENT_VALUE_INPUT_INVALID" {
			t.Fatalf("%s => %v, want ENVIRONMENT_VALUE_INPUT_INVALID", body, err)
		}
	}
	// An explicit empty literal is a value, not "neither".
	env, err := toEnvVars(decodeEnvVars(t, `[{"key":"X","value":""}]`))
	if err != nil || len(env) != 1 || env[0].Value != "" {
		t.Fatalf("empty literal => env=%+v err=%v", env, err)
	}
}

// A null value does not stop a generate (w33/m803, w31/359).
func TestEnvVarInputNullValueWithGenerateValueGenerates(t *testing.T) {
	env, err := toEnvVars(decodeEnvVars(t, `[{"key":"X","value":null,"generateValue":true}]`))
	if err != nil || len(env) != 1 || len(env[0].Value) != 44 {
		t.Fatalf("env=%+v err=%v, want one generated value", env, err)
	}
}

// GraphQL createService resolves through toEnvVars (w33/m803, w31/513).
// graphql-go leaves a null field out of the element map, so a null value
// arrives as an omitted one.
func TestGraphQLCreateServiceEnvVarsTakeTheCreateCheck(t *testing.T) {
	for _, tc := range []struct {
		entry map[string]any
		want  string // "" stored, "generated", or "refused"
	}{
		{entry: map[string]any{"key": "X"}, want: "refused"},
		{entry: map[string]any{"key": "X", "generateValue": false}, want: "refused"},
		{entry: map[string]any{"key": "X", "value": "", "generateValue": true}, want: "refused"},
		{entry: map[string]any{"key": "X", "value": "abc", "generateValue": true}, want: "refused"},
		{entry: map[string]any{"key": "X", "value": ""}, want: ""},
		{entry: map[string]any{"key": "X", "generateValue": true}, want: "generated"},
	} {
		env, err := gqlEnvVarInputs(map[string]any{"envVars": []any{tc.entry}}, "envVars")
		var coded *core.CodedError
		switch tc.want {
		case "refused":
			if !errors.As(err, &coded) || coded.Code != "ENVIRONMENT_VALUE_INPUT_INVALID" {
				t.Errorf("%v => %v, want ENVIRONMENT_VALUE_INPUT_INVALID", tc.entry, err)
			}
		case "generated":
			if err != nil || len(env) != 1 || len(env[0].Value) != 44 {
				t.Errorf("%v => %+v %v, want a generated value", tc.entry, env, err)
			}
		default:
			if err != nil || len(env) != 1 || env[0].Name != "X" || env[0].Value != tc.want {
				t.Errorf("%v => %+v %v, want X=%q", tc.entry, env, err, tc.want)
			}
		}
	}
}
