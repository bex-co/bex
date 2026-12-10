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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A create that asks for a port at a public URL or for a shared filesystem
// (Render CLI v2.40.0's --expose-ports and --shared-filesystem, w3/m747) is
// refused before the runtime is asked, with the feature, the field and the
// flag named: a sandbox never starts without something its caller asked for.
// An empty list asks for nothing, so that create goes ahead.
func TestCreateRefusesPortsAndSharedFilesystemsAndTakesAnEmptyList(t *testing.T) {
	post := func(svc *Service, body string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(body)).WithContext(callerCtx()))
		return rec
	}
	for _, tc := range []struct {
		name, body, code, feature, field, flag string
	}{
		{"one port", `{"template":"node","exposedPorts":[{"port":8080,"protocol":"tcp"}]}`,
			CodeSandboxPortsUnsupported, "sandbox ports at a public URL are not available on bex yet", "exposedPorts", "--expose-ports"},
		{"one mount", `{"template":"node","sharedFilesystems":[{"name":"data","mountPath":"/data"}]}`,
			CodeSharedFilesystemsUnsupported, "shared filesystems are not available on bex yet", "sharedFilesystems", "--shared-filesystem"},
		// A port the schema would refuse is still this refusal: nothing
		// about the entry is read.
		{"a port of the wrong shape", `{"template":"node","exposedPorts":["8080"]}`,
			CodeSandboxPortsUnsupported, "sandbox ports at a public URL are not available on bex yet", "exposedPorts", "--expose-ports"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(refusingUpstream(t), tc.body)
			var got struct {
				Code    string         `json:"code"`
				Message string         `json:"message"`
				Params  map[string]any `json:"params"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			if rec.Code != http.StatusBadRequest || got.Code != tc.code {
				t.Fatalf("= %d %s, want 400 %s", rec.Code, rec.Body, tc.code)
			}
			for _, want := range []string{tc.feature, tc.field, tc.flag} {
				if !strings.Contains(got.Message, want) {
					t.Errorf("message %q does not name %q", got.Message, want)
				}
			}
			if got.Params["field"] != tc.field || got.Params["flag"] != tc.flag {
				t.Errorf("params = %v, want the field %s and the flag %s", got.Params, tc.field, tc.flag)
			}
		})
	}

	svc, sent := recordingUpstream(t)
	if rec := post(svc, `{"template":"node","exposedPorts":[],"sharedFilesystems":[]}`); rec.Code != http.StatusCreated {
		t.Fatalf("a create with empty lists = %d %s, want 201", rec.Code, rec.Body)
	}
	if sent.Image.URI != "node:20" {
		t.Fatalf("the runtime was asked for %+v, want the node template's sandbox", sent)
	}
}

// w34-routine/431: a create that asks for a sandbox port or a shared
// filesystem is authorized first, like every other create field. In a
// workspace the caller cannot create in it is a 403 with a denied audit row,
// not the named 400, which only the workspace's own members get.
func TestCreateFieldRefusalsComeAfterAuthorization(t *testing.T) {
	for _, field := range []string{`"exposedPorts":[8080]`, `"sharedFilesystems":[{"name":"data","mountPath":"/data"}]`} {
		f := newSharedFilesystemFixture(t)
		rec := f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-b",`+field+`}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("create in tea-b with %s = %d %s, want 403 before the field is read", field, rec.Code, rec.Body)
		}
		f.audit.mu.Lock()
		events := append([]core.AuditEvent(nil), f.audit.events...)
		f.audit.mu.Unlock()
		if len(events) != 1 || events[0].Outcome != core.AuditDenied || events[0].Resource != core.WorkspaceObject("tea-b") {
			t.Fatalf("audit rows for %s = %+v, want one denied create on tea-b", field, events)
		}
		rec = f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a",`+field+`}`)
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusBadRequest ||
			(code != CodeSandboxPortsUnsupported && code != CodeSharedFilesystemsUnsupported) {
			t.Fatalf("create in tea-a with %s = %d %s, want the named 400", field, rec.Code, rec.Body)
		}
	}
}
