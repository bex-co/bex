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

package core

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSentenceErrorsAnswerTheSentenceAlone (w5/204, w37/025):
// BadRequestSentence, ConflictSentence and NotFoundSentence read as their
// sentence alone on MCP and REST, with no sentinel prefix and no code, and
// stay a public 400, 409 and 404 to errors.Is and the status mapping.
func TestSentenceErrorsAnswerTheSentenceAlone(t *testing.T) {
	const msg = "serviceId is empty. Pass the ID of the service; list_services returns it"
	for _, tc := range []struct {
		name     string
		err      error
		sentinel error
		status   int
	}{
		{"bad request", BadRequestSentence(msg), ErrBadRequest, http.StatusBadRequest},
		{"conflict", ConflictSentence(msg), ErrConflict, http.StatusConflict},
		{"not found", NotFoundSentence(msg), ErrNotFound, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != msg {
				t.Errorf("Error() = %q, want %q", got, msg)
			}
			if !errors.Is(tc.err, tc.sentinel) || !IsPublicError(tc.err) {
				t.Errorf("%v: want a public error that is %v", tc.err, tc.sentinel)
			}
			if got := MCPError(tc.err); got == nil || got.Error() != msg {
				t.Errorf("MCPError = %v, want %q", got, msg)
			}

			rec := httptest.NewRecorder()
			WriteErr(rec, tc.err)
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tc.status || body["message"] != msg || body["code"] != nil {
				t.Errorf("WriteErr = %d %v, want %d with the sentence alone and no code", rec.Code, body, tc.status)
			}
		})
	}
}
