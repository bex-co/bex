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

package secrets

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w33/m803 (w31/031): every service and build-source variable write takes
// exactly one of a value ("" included) or generateValue, as Render's
// addUpdateEnvVarInput oneOf does, and answers neither or both with the code
// every patch and create surface answers.
func TestResolveValueTakesExactlyOneOfValueOrGenerate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write EnvVarWrite
		want  string // "generated", "refused", or the stored value
	}{
		{name: "neither", write: EnvVarWrite{}, want: "refused"},
		{name: "empty value with generate", write: EnvVarWrite{ValueSet: true, GenerateValue: true}, want: "refused"},
		{name: "a value with generate", write: EnvVarWrite{Value: "x", GenerateValue: true}, want: "refused"},
		{name: "an empty value", write: EnvVarWrite{ValueSet: true}, want: ""},
		{name: "a value", write: EnvVarWrite{Value: "x"}, want: "x"},
		{name: "generate", write: EnvVarWrite{GenerateValue: true}, want: "generated"},
	} {
		got, err := resolveValue("K", tc.write)
		var coded *core.CodedError
		switch tc.want {
		case "refused":
			if !errors.As(err, &coded) || coded.Code != "ENVIRONMENT_VALUE_INPUT_INVALID" || !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("%s = %q %v, want ENVIRONMENT_VALUE_INPUT_INVALID", tc.name, got, err)
			}
		case "generated":
			if err != nil || len(got) != 44 {
				t.Errorf("%s = %q %v, want a generated value", tc.name, got, err)
			}
		default:
			if err != nil || got != tc.want {
				t.Errorf("%s = %q %v, want %q", tc.name, got, err, tc.want)
			}
		}
	}
}

// The REST bodies record whether a value was sent; a JSON null is not one.
func TestEnvVarWriteDecodersReadNullAsNotSent(t *testing.T) {
	for body, want := range map[string]bool{`{"value":null}`: false, `{"value":""}`: true, `{}`: false, `{"generateValue":true}`: false} {
		var write EnvVarWrite
		if err := json.Unmarshal([]byte(body), &write); err != nil || write.ValueSet != want {
			t.Errorf("EnvVarWrite %s: ValueSet = %v (%v), want %v", body, write.ValueSet, err, want)
		}
		var view EnvVarView
		if err := json.Unmarshal([]byte(body), &view); err != nil || view.ValueSet != want {
			t.Errorf("EnvVarView %s: ValueSet = %v (%v), want %v", body, view.ValueSet, err, want)
		}
	}
}

// The secret-file bodies record whether a content was sent; a JSON null is
// not one, so a replace-all item without content is refused, never stored as
// an empty file.
func TestSecretFileViewDecodersReadNullAsNotSent(t *testing.T) {
	for body, want := range map[string]bool{`{"name":"x","content":null}`: false, `{"name":"x","content":""}`: true, `{"name":"x"}`: false} {
		var view SecretFileView
		if err := json.Unmarshal([]byte(body), &view); err != nil || view.ContentSet != want {
			t.Errorf("SecretFileView %s: ContentSet = %v (%v), want %v", body, view.ContentSet, err, want)
		}
	}
}
