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
	"os"
	"regexp"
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
	for code, want := range map[string]bool{"406": true, "4xx": true, "404": false, "0": false, "14": false, "": false} { // 14 is a gRPC status
		if got := RequestStatusInLine(code); got != want {
			t.Errorf("the code %q of a series is read from its lines: %v, want %v", code, got, want)
		}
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

// The edge names the code of a request's series by the same set as the shipper
// names a line's, so a reader of either takes both alike: codeLabel, in bex's
// patch to Traefik's metrics middleware, lists requestStatusCodes, 0 aside,
// which it answers for a code that is none.
func TestTheEdgesSeriesNameACodeAsTheRequestLogDoes(t *testing.T) {
	patch, err := os.ReadFile("../../../../deploy/traefik/traefik-patches/0026-middlewares-metrics-take-the-code-of-a-series-from-a-fixed-set.patch")
	if err != nil {
		t.Fatal(err)
	}
	listed := regexp.MustCompile(`(?s)\n\+func codeLabel\(code int\) string \{\n\+\tswitch code \{\n\+\tcase ([\d,\s+]+):\n\+\t\treturn strconv\.Itoa\(code\)\n`).FindSubmatch(patch)
	if listed == nil {
		t.Fatal("the patch's codeLabel lists no codes")
	}
	var codes []string
	for _, code := range regexp.MustCompile(`\d+`).FindAll(listed[1], -1) {
		codes = append(codes, string(code))
	}
	if want := requestStatusCodes[1:]; requestStatusCodes[0] != "0" || !slices.Equal(codes, want) {
		t.Errorf("the edge lists the codes %v, want %v", codes, want)
	}
}
