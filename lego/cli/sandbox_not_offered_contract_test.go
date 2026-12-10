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

package main_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// notOfferedContract mirrors lego/cli/testdata/sandbox-not-offered-contract.json:
// the commands and flags of shared filesystems (v2.40.0, and v2.41.0's
// shared-filesystems create), which bex does not offer whole, each with the
// request the pinned client sends and the refusal bex-api answers
// (lego/backend/internal/api/sandbox_not_offered_contract_test.go). Sandbox
// ports are served since w22/m939 (sandbox_ports_contract_test.go).
type notOfferedContract struct {
	Commands map[string]struct {
		Args    []string        `json:"args"`
		Request contractRequest `json:"request"`
		Refusal contractRefusal `json:"refusal"`
	} `json:"commands"`
}

// Each command reaches bex-api with the contract's request, prints bex-api's
// sentence, which names the feature, and exits non-zero. The client adds the
// status and, when the answer has one, the code. A flag is never dropped: the
// create carries it, and nothing is created.
func TestPinnedSharedFilesystemCommandsPrintBexRefusals(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "sandbox-not-offered-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c notOfferedContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Commands) != 3 {
		t.Fatalf("the contract has %d commands, want v2.40.0's list and create flag and v2.41.0's create", len(c.Commands))
	}
	for name, tc := range c.Commands {
		t.Run(name, func(t *testing.T) {
			var seen []contractRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent, _ := io.ReadAll(r.Body)
				var body map[string]any
				_ = json.Unmarshal(sent, &body)
				seen = append(seen, contractRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body})
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.Request.Status)
				_ = json.NewEncoder(w).Encode(tc.Refusal)
			}))
			t.Cleanup(srv.Close)

			stdout, stderr, err := runBexAgainst(t, srv.URL, append(tc.Args, "-o", "text")...)
			if err == nil {
				t.Fatalf("bex %v succeeded on a %d:\n%s", tc.Args, tc.Request.Status, stdout)
			}
			line := tc.Refusal.printed(tc.Request.Status)
			if !strings.Contains(stderr, line) {
				t.Errorf("stderr = %q, want the line %q", stderr, line)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}

			if len(seen) != 1 {
				t.Fatalf("the client made %d requests, want one: %+v", len(seen), seen)
			}
			got := seen[0]
			if got.Method != tc.Request.Method || got.Path != tc.Request.Path || !sameQuery(got.Query, tc.Request.Query) {
				t.Errorf("request = %s %s?%s, want %s %s?%s", got.Method, got.Path, got.Query, tc.Request.Method, tc.Request.Path, tc.Request.Query)
			}
			for field, want := range tc.Request.Body {
				if !reflect.DeepEqual(got.Body[field], want) {
					t.Errorf("request body %s = %v, want %v", field, got.Body[field], want)
				}
			}
		})
	}
}
