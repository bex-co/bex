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
// --expose-ports` (v2.40.0), each with the request it sends and bex-api's
// answer, which lego/backend/internal/api/sandbox_ports_contract_test.go
// proves bex-api gives (w22/m939).
type sandboxPortsContract struct {
	Sandbox string `json:"sandbox"`
	Steps   []struct {
		Name     string          `json:"name"`
		Args     []string        `json:"args"`
		Request  contractRequest `json:"request"`
		Response json.RawMessage `json:"response"`
		Refusal  json.RawMessage `json:"refusal"`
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
// nothing to read. A refusal prints the status, the code when the answer has
// one, and the message, and the command exits non-zero.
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
					var refusal contractRefusal
					if err := json.Unmarshal(step.Refusal, &refusal); err != nil {
						t.Fatal(err)
					}
					if runErr == nil || stdout != "" {
						t.Fatalf("bex %v succeeded on a %d (stdout %q)", step.Args, step.Request.Status, stdout)
					}
					if line := refusal.printed(step.Request.Status); !strings.Contains(stderr, line) {
						t.Errorf("stderr = %q, want the line %q", stderr, line)
					}
					return
				}
				if runErr != nil {
					t.Fatalf("bex %v: %v\n%s", step.Args, runErr, stderr)
				}
				checkPortsOutput(t, c.Sandbox, step.Args, step.Response, format, stdout)
			})
		}
	}
	if commands == 0 {
		t.Fatal("the contract has no command")
	}
}

// checkPortsOutput checks what a command printed against the answer it read.
func checkPortsOutput(t *testing.T, sandboxID string, args []string, response json.RawMessage, format, stdout string) {
	t.Helper()
	var ports []contractPort
	switch {
	case args[0] == "sandboxes" && args[1] == "create":
		var created struct {
			ID           string         `json:"id"`
			ExposedPorts []contractPort `json:"exposedPorts"`
		}
		if err := json.Unmarshal(response, &created); err != nil {
			t.Fatal(err)
		}
		ports = created.ExposedPorts
		if format == "json" {
			var printed struct {
				ID           string         `json:"id"`
				ExposedPorts []contractPort `json:"exposedPorts"`
			}
			if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed.ID != created.ID || !reflect.DeepEqual(printed.ExposedPorts, ports) {
				t.Errorf("printed %s, want %s with its ports %+v (%v)", stdout, created.ID, ports, err)
			}
			return
		}
		if !strings.Contains(stdout, "ID:      "+created.ID) {
			t.Errorf("stdout = %q, want the sandbox", stdout)
		}
		for i, p := range ports {
			label := "Ports:  "
			if i > 0 {
				label = "        "
			}
			if line := fmt.Sprintf("%s %d %s", label, p.Port, p.URL); !strings.Contains(stdout, line) {
				t.Errorf("stdout = %q, want the line %q", stdout, line)
			}
		}
	case args[2] == "list":
		if err := json.Unmarshal(response, &ports); err != nil {
			t.Fatal(err)
		}
		if format == "json" {
			var printed []contractPort
			if err := json.Unmarshal([]byte(stdout), &printed); err != nil || !reflect.DeepEqual(printed, ports) {
				t.Errorf("printed %s, want %+v (%v)", stdout, ports, err)
			}
			return
		}
		for _, p := range ports {
			if !strings.Contains(stdout, fmt.Sprint(p.Port)) || !strings.Contains(stdout, p.URL) {
				t.Errorf("stdout = %q, want port %d and %s", stdout, p.Port, p.URL)
			}
		}
	case args[2] == "expose":
		var p contractPort
		if err := json.Unmarshal(response, &p); err != nil {
			t.Fatal(err)
		}
		if format == "json" {
			var printed contractPort
			if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed != p {
				t.Errorf("printed %s, want %+v (%v)", stdout, p, err)
			}
			return
		}
		if want := fmt.Sprintf("Port: %d\nURL:  %s", p.Port, p.URL); !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	case args[2] == "hide":
		// The client prints what it sent: a 204 has nothing to read.
		if format == "json" {
			var printed struct {
				SandboxID string `json:"sandboxId"`
				Port      int    `json:"port"`
			}
			if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed.SandboxID != sandboxID || fmt.Sprint(printed.Port) != args[4] {
				t.Errorf("printed %s, want %s and port %s (%v)", stdout, sandboxID, args[4], err)
			}
			return
		}
		if want := fmt.Sprintf("Port %s on %s is not exposed", args[4], sandboxID); !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	default:
		t.Fatalf("no check for bex %v", args)
	}
}
