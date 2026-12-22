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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A list entry's refusal names the list, the index and the rule, answers a
// 400 on every surface, and has nowhere to carry the entry itself.
func TestBadEntryNamesTheIndexNotTheValue(t *testing.T) {
	err := BadEntry("eventTypes", 2, "must be one of deploy_started|deploy_ended")
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("errors.Is(err, ErrBadRequest) = false for %v", err)
	}
	if got, want := err.Error(), "bad request: eventTypes[2] must be one of deploy_started|deploy_ended"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "eventTypes[2]") || strings.Contains(body, "params") {
		t.Errorf("body = %s, want the index and no params", body)
	}
}
