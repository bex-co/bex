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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// sandboxSuspendContract mirrors lego/cli/testdata/sandbox-suspend-contract.json:
// what bex-api answers a suspend with for a sandbox in each status, and the
// statuses its reads then report. The backend proves those answers
// (lego/backend/internal/sandbox/suspend_cli_contract_test.go); the tests
// here prove the pinned `sandboxes suspend` (v2.39.0) sends the contract's
// requests and reads the answers.
type sandboxSuspendContract struct {
	Workspace string          `json:"workspace"`
	Sandbox   map[string]any  `json:"sandbox"`
	Suspend   contractRequest `json:"suspend"`
	Read      contractRequest `json:"read"`
	Cases     map[string]struct {
		Before  string           `json:"before"`
		Status  int              `json:"status"`
		Reads   []string         `json:"reads"`
		Refusal *contractRefusal `json:"refusal"`
	} `json:"cases"`
}

// contractRefusal is an error body as bex-api's REST writes it; code is absent
// unless the refusal has one REST writes.
type contractRefusal struct {
	ID      string `json:"id"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// printed is the line the pinned client prints for the refusal: the status,
// the code when the body has one, and the message as it came.
func (r contractRefusal) printed(status int) string {
	line := fmt.Sprintf("Error: received response code %d", status)
	if r.Code != "" {
		line += " (" + r.Code + ")"
	}
	return line + ": " + r.Message + "\n"
}

func loadSandboxSuspendContract(t *testing.T) sandboxSuspendContract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "sandbox-suspend-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c sandboxSuspendContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// suspendContractServer answers one case: the suspend with the case's status
// (and refusal), and each read with the next of the case's statuses, the last
// one for good. It records every request.
func suspendContractServer(t *testing.T, c sandboxSuspendContract, name string) (*httptest.Server, func() []contractRequest) {
	t.Helper()
	tc := c.Cases[name]
	var mu sync.Mutex
	var seen []contractRequest
	reads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, contractRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery})
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case c.Suspend.Method + " " + c.Suspend.Path:
			w.WriteHeader(tc.Status)
			if tc.Refusal != nil {
				_ = json.NewEncoder(w).Encode(tc.Refusal)
			}
		case c.Read.Method + " " + c.Read.Path:
			if len(tc.Reads) == 0 {
				t.Errorf("%s: the client read a sandbox whose suspend was refused", name)
				http.NotFound(w, r)
				return
			}
			sandbox := maps.Clone(c.Sandbox)
			sandbox["status"] = tc.Reads[min(reads, len(tc.Reads)-1)]
			reads++
			_ = json.NewEncoder(w).Encode(sandbox)
		default:
			t.Errorf("%s: unexpected request %s %s", name, r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []contractRequest {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// wantSuspendRequests is the suspend followed by n reads.
func wantSuspendRequests(c sandboxSuspendContract, n int) []contractRequest {
	want := []contractRequest{c.Suspend}
	for range n {
		want = append(want, c.Read)
	}
	return want
}

// Without --wait the command suspends, reads the sandbox once and prints it
// as that read reports it: still suspending for a sandbox that was running,
// which is what the help promises ("returns while the sandbox is still
// suspending"). Suspending one that already is, or is suspended, succeeds.
func TestPinnedSandboxSuspendSendsTheContractAndPrintsTheSandbox(t *testing.T) {
	c := loadSandboxSuspendContract(t)
	id, _ := c.Sandbox["id"].(string)
	for _, name := range []string{"running", "suspending", "suspended"} {
		t.Run(name, func(t *testing.T) {
			tc := c.Cases[name]
			srv, requests := suspendContractServer(t, c, name)
			stdout, stderr, err := runBexAgainst(t, srv.URL, "sandboxes", "suspend", id, "-o", "json")
			if err != nil {
				t.Fatalf("suspend: %v\n%s", err, stderr)
			}
			var printed map[string]any
			if err := json.Unmarshal([]byte(stdout), &printed); err != nil {
				t.Fatalf("stdout %q: %v", stdout, err)
			}
			if printed["id"] != id || printed["status"] != tc.Reads[0] {
				t.Errorf("printed %v, want %s as the first read reports it (%s)", printed, id, tc.Reads[0])
			}
			if got, want := requests(), wantSuspendRequests(c, 1); !slices.EqualFunc(got, want, sameRequest) {
				t.Errorf("requests = %+v, want %+v", got, want)
			}
		})
	}
}

// --wait reads until the sandbox is suspended. bex-api's reads go from
// suspending to suspended, the two statuses the client waits through; any
// other status would end the wait as a failure ("is running, not suspended").
// In text output each new status is a line on stderr.
func TestPinnedSandboxSuspendWaitReadsUntilSuspended(t *testing.T) {
	c := loadSandboxSuspendContract(t)
	id, _ := c.Sandbox["id"].(string)
	for _, name := range []string{"running", "suspending", "suspended"} {
		t.Run(name, func(t *testing.T) {
			tc := c.Cases[name]
			srv, requests := suspendContractServer(t, c, name)
			stdout, stderr, err := runBexAgainst(t, srv.URL, "sandboxes", "suspend", id, "--wait", "-o", "text")
			if err != nil {
				t.Fatalf("suspend --wait: %v\n%s", err, stderr)
			}
			if !strings.Contains(stdout, "ID:      "+id) || !strings.Contains(stdout, "Status:  suspended") {
				t.Errorf("stdout = %q, want the sandbox suspended", stdout)
			}
			var progress []string
			for _, status := range tc.Reads {
				progress = append(progress, fmt.Sprintf("  %s %s", id, status))
			}
			if !strings.Contains(stderr, strings.Join(progress, "\n")+"\n") {
				t.Errorf("stderr = %q, want each status once, in order: %q", stderr, progress)
			}
			if got, want := requests(), wantSuspendRequests(c, len(tc.Reads)); !slices.EqualFunc(got, want, sameRequest) {
				t.Errorf("requests = %+v, want %+v", got, want)
			}
		})
	}
}

// A sandbox that is not running, and one that does not exist, are refused by
// bex-api, and the client prints the refusal as it came: the status, Render's
// code when the answer has one, and the message. It reads nothing after it
// and prints no sandbox.
func TestPinnedSandboxSuspendPrintsBexRefusals(t *testing.T) {
	c := loadSandboxSuspendContract(t)
	id, _ := c.Sandbox["id"].(string)
	for _, name := range []string{"creating", "resuming", "errored", "missing"} {
		for _, wait := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s wait=%t", name, wait), func(t *testing.T) {
				tc := c.Cases[name]
				srv, requests := suspendContractServer(t, c, name)
				args := []string{"sandboxes", "suspend", id, "-o", "text"}
				if wait {
					args = append(args, "--wait")
				}
				stdout, stderr, err := runBexAgainst(t, srv.URL, args...)
				if err == nil {
					t.Fatalf("suspend succeeded on a %d", tc.Status)
				}
				line := tc.Refusal.printed(tc.Status)
				if !strings.Contains(stderr, line) {
					t.Errorf("stderr = %q, want the line %q", stderr, line)
				}
				if stdout != "" {
					t.Errorf("stdout = %q, want nothing", stdout)
				}
				if got, want := requests(), wantSuspendRequests(c, 0); !slices.EqualFunc(got, want, sameRequest) {
					t.Errorf("requests = %+v, want %+v", got, want)
				}
			})
		}
	}
}
