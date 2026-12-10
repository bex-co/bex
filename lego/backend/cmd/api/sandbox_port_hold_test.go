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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

func TestParseSandboxPortHoldArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want sandbox.PortHoldRequest
	}{
		{[]string{"hold", "--sandbox", "sbx-1", "--reason", "phishing"}, sandbox.PortHoldRequest{Action: "hold", Sandbox: "sbx-1", Reason: "phishing"}},
		{[]string{"hold", "--workspace", "tea-1", "--reason", "abuse"}, sandbox.PortHoldRequest{Action: "hold", Workspace: "tea-1", Reason: "abuse"}},
		{[]string{"release", "--sandbox", "sbx-1"}, sandbox.PortHoldRequest{Action: "release", Sandbox: "sbx-1"}},
		{[]string{"list", "--workspace", "tea-1"}, sandbox.PortHoldRequest{Action: "list", Workspace: "tea-1"}},
	} {
		got, err := parseSandboxPortHoldArgs(tc.args)
		if err != nil || got != tc.want {
			t.Errorf("parse %q = %+v, %v; want %+v", tc.args, got, err, tc.want)
		}
	}
	for _, bad := range [][]string{
		nil,
		{"suspend", "--sandbox", "sbx-1"},
		{"hold", "--sandbox", "sbx-1"}, // a hold needs a reason
		{"release", "--sandbox", "sbx-1", "--reason", "done"}, // only a hold takes one
		{"hold", "--reason", "abuse"},                         // names nothing
		{"list"},
		{"release", "--sandbox", "sbx-1", "sbx-2"},
		{"hold", "--sandbox", "sbx-1", "--reason", "x", "--port", "8080"},
	} {
		if _, err := parseSandboxPortHoldArgs(bad); err == nil {
			t.Errorf("parse %q: want the usage error", bad)
		}
	}
}

// The CLI posts the parsed request to the control plane's verb with the
// pod's token and prints the answer; a refusal or no token exits non-zero.
func TestRunSandboxPortHoldPostsToTheControlPlane(t *testing.T) {
	var got sandbox.PortHoldRequest
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != sandbox.PortHoldPath || r.Header.Get("Authorization") != "Bearer cp-token" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"workspace":"tea-1","changed":true,"holds":[]}`))
	}))
	defer srv.Close()
	cfg := &Config{CPToken: "cp-token", CPAddr: strings.TrimPrefix(srv.URL, "http://")}
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := runSandboxPortHold(context.Background(), cfg, args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := run("hold", "--sandbox", "sbx-1", "--reason", "phishing"); code != 0 || !strings.Contains(out, `"changed":true`) ||
		got != (sandbox.PortHoldRequest{Action: "hold", Sandbox: "sbx-1", Reason: "phishing"}) {
		t.Errorf("hold: exit %d, output %q, request %+v", code, out, got)
	}
	if code, _ := run("hold", "--sandbox", "sbx-1"); code != 2 {
		t.Errorf("no reason: exit %d, want 2", code)
	}
	status = http.StatusNotFound
	if code, _ := run("release", "--workspace", "tea-404"); code != 1 {
		t.Errorf("refused: exit %d, want 1", code)
	}
	cfg.CPToken = ""
	if code, _ := run("list", "--workspace", "tea-1"); code != 2 {
		t.Errorf("no control-plane token: exit %d, want 2", code)
	}
}
