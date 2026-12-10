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
// the shared-filesystem commands (v2.40.0, v2.41.0's create), which bex
// refused by name until w6/m888 served them, each with its request and
// bex-api's answer (lego/backend/internal/api/sandbox_not_offered_contract_test.go).
// Sandbox ports are served since w22/m939 (sandbox_ports_contract_test.go).
type notOfferedContract struct {
	Served map[string]struct {
		Args    []string        `json:"args"`
		Request contractRequest `json:"request"`
		// Again is the status of the same request sent a second time, where
		// it differs (a create that finds what the first made: 200).
		Again  int             `json:"again"`
		Answer json.RawMessage `json:"answer"`
		Prints []string        `json:"prints"`
	} `json:"served"`
}

func loadNotOfferedContract(t *testing.T) notOfferedContract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "sandbox-not-offered-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c notOfferedContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// w6/m888 t007: the pinned shared-filesystem commands read bex-api's answers.
// `shared-filesystems create` sends the contract's request and prints the
// filesystem, the first time (201) and again (200, the one the workspace
// has); `sfs list` prints it in its table; and `sandboxes create
// --shared-filesystem` sends the mount and prints it. Each succeeds with one
// request and prints no error.
func TestPinnedSharedFilesystemCommandsReadBexAnswers(t *testing.T) {
	c := loadNotOfferedContract(t)
	if len(c.Served) != 3 {
		t.Fatalf("the contract has %d served commands, want shared-filesystems create, sfs list and sandboxes create --shared-filesystem", len(c.Served))
	}
	for name, tc := range c.Served {
		t.Run(name, func(t *testing.T) {
			statuses := []int{tc.Request.Status}
			if tc.Again != 0 {
				statuses = append(statuses, tc.Again)
			}
			var seen []contractRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent, _ := io.ReadAll(r.Body)
				var body map[string]any
				_ = json.Unmarshal(sent, &body)
				seen = append(seen, contractRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body})
				if r.Method != tc.Request.Method || r.URL.Path != tc.Request.Path {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(statuses[min(len(seen), len(statuses))-1])
				_, _ = w.Write(tc.Answer)
			}))
			t.Cleanup(srv.Close)

			for run, status := range statuses {
				stdout, stderr, err := runBexAgainst(t, srv.URL, append(tc.Args, "-o", "text")...)
				if err != nil || strings.Contains(stderr, "Error") {
					t.Fatalf("bex %v on a %d = %v\nstdout: %s\nstderr: %s", tc.Args, status, err, stdout, stderr)
				}
				for _, line := range tc.Prints {
					if !strings.Contains(stdout, line) {
						t.Errorf("bex %v on a %d printed %q, want %q in it", tc.Args, status, stdout, line)
					}
				}
				if len(seen) != run+1 {
					t.Fatalf("the client made %d requests by run %d, want one a run: %+v", len(seen), run+1, seen)
				}
				got := seen[run]
				if got.Method != tc.Request.Method || got.Path != tc.Request.Path || !sameQuery(got.Query, tc.Request.Query) {
					t.Errorf("request = %s %s?%s, want %s %s?%s", got.Method, got.Path, got.Query, tc.Request.Method, tc.Request.Path, tc.Request.Query)
				}
				for field, want := range tc.Request.Body {
					if !reflect.DeepEqual(got.Body[field], want) {
						t.Errorf("request body %s = %v, want %v", field, got.Body[field], want)
					}
				}
			}
		})
	}
}

// w6/m888 t007: the shared-filesystem help says bex, never render, wherever
// it names a command or the workspace.
func TestPinnedSharedFilesystemHelpUsesBexBranding(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"shared-filesystems", "--help"}, "bex shared-filesystems create --name NAME"},
		{[]string{"sfs", "create", "--help"}, "bex shared-filesystems create --name data"},
		{[]string{"sfs", "list", "--help"}, "bex shared-filesystems list"},
		{[]string{"sandboxes", "create", "--help"}, "bex sandboxes create --shared-filesystem data:/data"},
	} {
		stdout, stderr, err := runBexAgainst(t, srv.URL, tc.args...)
		if err != nil {
			t.Fatalf("%v failed: %v\n%s", tc.args, err, stderr)
		}
		for _, leak := range []string{"render shared-filesystems", "render sfs", "render sandboxes", "Render workspace"} {
			if strings.Contains(stdout+stderr, leak) {
				t.Errorf("%v help leaked %q:\n%s", tc.args, leak, stdout)
			}
		}
		if !strings.Contains(stdout, tc.want) {
			t.Errorf("%v help lacks %q:\n%s", tc.args, tc.want, stdout)
		}
	}
}
