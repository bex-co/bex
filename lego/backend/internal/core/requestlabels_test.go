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
	"slices"
	"strconv"
	"testing"
)

// The request labels take a value from a fixed set, whatever a line's code and
// method: a listed one its own, every other its class's or RequestOtherMethod.
func TestRequestLabelsAreAFixedSet(t *testing.T) {
	statuses, methods := slices.Concat(requestStatusCodes, requestStatusClasses), append(slices.Clone(requestMethods), RequestOtherMethod)
	if n := len(statuses) * len(methods); n != 304 {
		t.Errorf("%d request streams a service, want the 304 of docs/ADR010-observability.md", n)
	}
	own := 0
	for code := 100; code <= 999; code++ {
		status := strconv.Itoa(code)
		label := RequestStatusLabel(status)
		if !slices.Contains(statuses, label) || label[0] != status[0] {
			t.Errorf("code %s is labelled %q", status, label)
		}
		if label == status {
			own++
		}
	}
	if want := len(requestStatusCodes) - 1; own != want { // but for 0, no answer
		t.Errorf("%d codes label a line as they are, want %d", own, want)
	}
	if got := RequestStatusLabel("0"); got != "0" {
		t.Errorf("a line without an answer is labelled %q, want 0", got)
	}
	for method, want := range map[string]string{"GET": "GET", "OPTIONS": "OPTIONS", "PROPFIND": RequestOtherMethod, "get": RequestOtherMethod, "": RequestOtherMethod} {
		if got := RequestMethodLabel(method); got != want || !slices.Contains(methods, got) {
			t.Errorf("method %q is labelled %q, want %q", method, got, want)
		}
	}
}
