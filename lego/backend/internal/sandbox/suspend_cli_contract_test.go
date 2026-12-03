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

package sandbox

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// w3/m747 t003: Render CLI v2.39.0's `sandboxes suspend [--wait]` sends the
// two requests lego/cli/testdata/sandbox-suspend-contract.json records, and
// lego/cli/sandbox_suspend_contract_test.go proves the pinned client sends
// exactly those and reads the contract's answers. Here bex-api gives those
// answers: for a sandbox in each case's status the suspend answers the
// contract's status and refusal, and the reads that follow report the
// contract's statuses, in the contract's sandbox shape. The client's --wait
// accepts `suspending` and ends on `suspended`; any other status after a 202
// would end it as a failure.
func TestPinnedCLISuspendReadsBexAnswers(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "sandbox-suspend-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Workspace string         `json:"workspace"`
		Sandbox   map[string]any `json:"sandbox"`
		Suspend   struct{ Method, Path, Query string }
		Read      struct{ Method, Path, Query string }
		Cases     map[string]struct {
			Before  string         `json:"before"`
			Status  int            `json:"status"`
			Reads   []string       `json:"reads"`
			Refusal map[string]any `json:"refusal"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	// The runtime state behind each status the contract names (models.go
	// openSandboxStatus); "" is a sandbox the runtime does not have.
	runtimeState := map[string]string{
		"running": "Running", "suspending": "Pausing", "suspended": "Paused",
		"creating": "Allocated", "resuming": "Resuming", "errored": "Failed", "": "",
	}
	if len(c.Cases) != len(runtimeState) {
		t.Fatalf("the contract has cases %v, this test knows the statuses %v", slices.Sorted(maps.Keys(c.Cases)), slices.Sorted(maps.Keys(runtimeState)))
	}

	contractID, _ := c.Sandbox["id"].(string)
	for name, tc := range c.Cases {
		t.Run(name, func(t *testing.T) {
			state, known := runtimeState[tc.Before]
			if !known {
				t.Fatalf("the contract names the status %q, which this test cannot put a sandbox in", tc.Before)
			}
			f := newIdleFixture(t)
			mux := http.NewServeMux()
			f.svc.RegisterREST(mux)
			// The fixture's sandbox and workspace stand for the contract's.
			const id = "os-1"
			bind := strings.NewReplacer(contractID, id, c.Workspace, "tea-a").Replace
			do := func(method, path, query string) (int, string) {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(method, bind(path)+"?"+bind(query), nil).WithContext(callerCtx()))
				return rec.Code, rec.Body.String()
			}
			if state != "" {
				f.os.add(id, state, f.now.Add(-time.Minute), "900", nil)
			}

			code, body := do(c.Suspend.Method, c.Suspend.Path, c.Suspend.Query)
			if code != tc.Status {
				t.Fatalf("suspend of a %s sandbox = %d %s, the pinned CLI was given %d", tc.Before, code, body, tc.Status)
			}
			if tc.Refusal != nil {
				var got map[string]any
				if err := json.Unmarshal([]byte(body), &got); err != nil {
					t.Fatalf("refusal %q: %v", body, err)
				}
				// The contract carries a refusal's code only where REST
				// writes one (bex-api's REST mount drops a bex code such as
				// SANDBOX_NOT_FOUND on Render's operations, w8/411).
				for key, want := range tc.Refusal {
					if want, _ := want.(string); got[key] != bind(want) {
						t.Errorf("refusal %s = %v, the pinned CLI was given %q", key, got[key], bind(want))
					}
				}
				return
			}
			if body != "" {
				t.Errorf("a 202 carries no body, got %q", body)
			}
			// A runtime that was running takes a moment to pause; the others
			// already are where the first read finds them.
			if tc.Before == "running" {
				f.os.set(id, func(b *fakeBox) { b.delay = 1 })
			}
			if tc.Before == "suspending" {
				f.os.set(id, func(b *fakeBox) { b.next, b.delay = "Paused", 1 })
			}
			for i, want := range tc.Reads {
				code, body := do(c.Read.Method, c.Read.Path, c.Read.Query)
				var got map[string]any
				if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK {
					t.Fatalf("read %d = %d %s", i+1, code, body)
				}
				if got["status"] != want {
					t.Errorf("read %d reports %v, the pinned CLI was given %q", i+1, got["status"], want)
				}
				sameShape(t, "sandbox", got, c.Sandbox)
			}
		})
	}
}
