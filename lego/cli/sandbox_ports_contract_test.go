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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// sandboxPortsContract mirrors lego/cli/testdata/sandbox-ports-contract.json:
// the pinned client's sandbox ports commands and `sandboxes create
// --expose-ports` (v2.40.0), each with the request it sends, bex-api's
// answer, which lego/backend/internal/api/sandbox_ports_contract_test.go
// proves bex-api gives (w22/m939), and the lines the command prints for it
// (w9/155).
type sandboxPortsContract struct {
	Sandbox string `json:"sandbox"`
	Steps   []struct {
		Name     string          `json:"name"`
		Args     []string        `json:"args"`
		Request  contractRequest `json:"request"`
		Response json.RawMessage `json:"response"`
		Refusal  json.RawMessage `json:"refusal"`
		Prints   []string        `json:"prints"`
	} `json:"steps"`
}

type contractPort struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	URL      string `json:"url"`
}

// Each command sends the contract's request and reads bex-api's answer: a
// create prints the sandbox with each exposed port and its URL, a list the
// table of them, an expose the port and its URL, and a hide succeeds with
// nothing to read. With -o text each prints the lines the contract records
// (w9/155); with -o json, the answer it read. A refusal prints the status,
// the code when the answer has one, and the message on stderr in both
// formats, and the command exits non-zero.
func TestPinnedSandboxPortsCommandsReadBexAnswers(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "sandbox-ports-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c sandboxPortsContract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	commands := 0
	for _, step := range c.Steps {
		if len(step.Args) == 0 {
			continue // a request no command sends
		}
		commands++
		if len(step.Prints) == 0 {
			t.Fatalf("%s records no line the command prints", step.Name)
		}
		for _, format := range []string{"json", "text"} {
			t.Run(step.Name+"/"+format, func(t *testing.T) {
				var mu sync.Mutex
				var seen []contractRequest
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					sent, _ := io.ReadAll(r.Body)
					var body map[string]any
					_ = json.Unmarshal(sent, &body)
					mu.Lock()
					seen = append(seen, contractRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body})
					mu.Unlock()
					answer := step.Response
					if step.Refusal != nil {
						answer = step.Refusal
					}
					if answer != nil {
						w.Header().Set("Content-Type", "application/json")
					}
					w.WriteHeader(step.Request.Status)
					_, _ = w.Write(answer)
				}))
				t.Cleanup(srv.Close)

				stdout, stderr, runErr := runBexAgainst(t, srv.URL, append(step.Args, "-o", format)...)
				mu.Lock()
				requests := append([]contractRequest(nil), seen...)
				mu.Unlock()
				if len(requests) != 1 {
					t.Fatalf("the client made %d requests, want one: %+v", len(requests), requests)
				}
				got := requests[0]
				if got.Method != step.Request.Method || got.Path != step.Request.Path || !sameQuery(got.Query, step.Request.Query) {
					t.Errorf("request = %s %s?%s, want %s %s?%s", got.Method, got.Path, got.Query, step.Request.Method, step.Request.Path, step.Request.Query)
				}
				for field, want := range step.Request.Body {
					if !reflect.DeepEqual(got.Body[field], want) {
						t.Errorf("request body %s = %v, want %v", field, got.Body[field], want)
					}
				}

				if step.Refusal != nil {
					if runErr == nil || stdout != "" {
						t.Fatalf("bex %v succeeded on a %d (stdout %q)", step.Args, step.Request.Status, stdout)
					}
					checkPrints(t, "stderr", stderr, step.Prints)
					return
				}
				if runErr != nil {
					t.Fatalf("bex %v: %v\n%s", step.Args, runErr, stderr)
				}
				if format == "text" {
					checkPrints(t, "stdout", stdout, step.Prints)
					return
				}
				checkPortsJSON(t, c.Sandbox, step.Args, step.Response, stdout)
			})
		}
	}
	if commands == 0 {
		t.Fatal("the contract has no command")
	}
}

// checkPrints checks that out, a command's stdout or stderr, holds every line
// the contract records for it.
func checkPrints(t *testing.T, stream, out string, lines []string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains(out, line) {
			t.Errorf("%s = %q, want the line %q", stream, out, line)
		}
	}
}

// checkPortsJSON checks what a command printed with -o json against the
// answer it read.
func checkPortsJSON(t *testing.T, sandboxID string, args []string, response json.RawMessage, stdout string) {
	t.Helper()
	switch {
	case args[0] == "sandboxes" && args[1] == "create":
		var created, printed struct {
			ID           string         `json:"id"`
			ExposedPorts []contractPort `json:"exposedPorts"`
		}
		if err := json.Unmarshal(response, &created); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(stdout), &printed); err != nil || !reflect.DeepEqual(printed, created) {
			t.Errorf("printed %s, want %s with its ports %+v (%v)", stdout, created.ID, created.ExposedPorts, err)
		}
	case args[2] == "list":
		var ports, printed []contractPort
		if err := json.Unmarshal(response, &ports); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(stdout), &printed); err != nil || !reflect.DeepEqual(printed, ports) {
			t.Errorf("printed %s, want %+v (%v)", stdout, ports, err)
		}
	case args[2] == "expose":
		var p, printed contractPort
		if err := json.Unmarshal(response, &p); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed != p {
			t.Errorf("printed %s, want %+v (%v)", stdout, p, err)
		}
	case args[2] == "hide":
		// The client prints what it sent: a 204 has nothing to read.
		var printed struct {
			SandboxID string `json:"sandboxId"`
			Port      int    `json:"port"`
		}
		if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed.SandboxID != sandboxID || fmt.Sprint(printed.Port) != args[4] {
			t.Errorf("printed %s, want %s and port %s (%v)", stdout, sandboxID, args[4], err)
		}
	default:
		t.Fatalf("no check for bex %v", args)
	}
}
