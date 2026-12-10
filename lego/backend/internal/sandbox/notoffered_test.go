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

// A create with empty exposedPorts and sharedFilesystems asks for nothing, so
// it goes ahead: nothing is mounted and the answer has no sharedFilesystems
// (Render's "Absent when there are none"). Ports are served since w22/m939
// (exposed_ports_test.go) and shared filesystems since w6/m888 t004
// (sharedfs_mount_test.go).
func TestCreateTakesEmptyPortAndSharedFilesystemLists(t *testing.T) {
	svc, sent := recordingUpstream(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes",
		strings.NewReader(`{"template":"node","exposedPorts":[],"sharedFilesystems":[]}`)).WithContext(callerCtx()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("a create with empty lists = %d %s, want 201", rec.Code, rec.Body)
	}
	if sent.Image.URI != "node:20" || len(sent.Volumes) != 0 || sent.Metadata[metadataSharedFilesystem] != "" {
		t.Fatalf("the runtime was asked for %+v, want the node template's sandbox with nothing mounted", sent)
	}
	var answer map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if _, present := answer["sharedFilesystems"]; present {
		t.Fatalf("the answer %s has sharedFilesystems, want it absent", rec.Body)
	}
}

// w34-routine/431: a create that asks for a sandbox port or a shared
// filesystem is authorized first, like every other create field. In a
// workspace the caller cannot create in it is a 403 with a denied audit row,
// and no shared filesystem is made, not the answer the workspace's own
// members get: the named 400 for a port or a sharedFilesystems Render's rule
// refuses, and for a mount this fixture's deployment cannot serve (no
// records, no store agent) its 503.
func TestCreateFieldRefusalsComeAfterAuthorization(t *testing.T) {
	for field, want := range map[string]struct {
		status int
		code   string
	}{
		`"exposedPorts":[{"port":8080,"protocol":"tcp"}]`:                                               {http.StatusBadRequest, CodeSandboxPortsUnavailable},
		`"exposedPorts":[{"port":44772,"protocol":"tcp"}]`:                                              {http.StatusBadRequest, CodeSandboxPortInvalid},
		`"sharedFilesystems":[{"name":"data","mountPath":"/data"}]`:                                     {http.StatusServiceUnavailable, CodeSharedFilesystemsUnavailable},
		`"sharedFilesystems":[{"name":"data","mountPath":"/data"},{"name":"more","mountPath":"/more"}]`: {http.StatusBadRequest, CodeSharedFilesystemMountInvalid},
	} {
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
		if n := f.store.writeCount(); n != 0 {
			t.Fatalf("a refused create in tea-b with %s wrote %d shared filesystems", field, n)
		}
		rec = f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a",`+field+`}`)
		if _, code, _ := errorBody(t, rec); rec.Code != want.status || code != want.code {
			t.Fatalf("create in tea-a with %s = %d %s, want %d %s", field, rec.Code, rec.Body, want.status, want.code)
		}
	}
}
