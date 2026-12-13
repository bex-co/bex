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

package api

import (
	"net/http"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w2/m1063: Render's API-key table lists the stream-settings read at
// Monitoring Read and at Workspaces Read; only Workspaces Read & write
// updates them.
var streamReads = []struct{ method, path, op string }{
	{http.MethodGet, "/v1/logs/streams/owner/own-1", "REST GET /v1/logs/streams/owner/{ownerId}"},
	{http.MethodGet, "/v1/logs/streams/resource", "REST GET /v1/logs/streams/resource"},
	{http.MethodGet, "/v1/logs/streams/resource/web", "REST GET /v1/logs/streams/resource/{resourceId}"},
	{http.MethodGet, "/v1/metrics-stream/own-1", "REST GET /v1/metrics-stream/{ownerId}"},
}

var streamWrites = []struct{ method, path, op string }{
	{http.MethodPut, "/v1/logs/streams/owner/own-1", "REST PUT /v1/logs/streams/owner/{ownerId}"},
	{http.MethodDelete, "/v1/logs/streams/resource/web", "REST DELETE /v1/logs/streams/resource/{resourceId}"},
	{http.MethodPut, "/v1/metrics-stream/own-1", "REST PUT /v1/metrics-stream/{ownerId}"},
	{http.MethodDelete, "/v1/metrics-stream/own-1", "REST DELETE /v1/metrics-stream/{ownerId}"},
}

func TestStreamSettingsReadsAcceptMonitoringOrWorkspacesRead(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	monitoring, workspaces, writer, neither := keyOf("key-mon"), keyOf("key-ws"), keyOf("key-ws-rw"), keyOf("key-svc")
	grants.set(monitoring.Subject, grantOf("monitoring:read"))
	grants.set(workspaces.Subject, grantOf("workspaces:read"))
	grants.set(writer.Subject, grantOf("workspaces:read_write"))
	grants.set(neither.Subject, grantOf("services:read"))

	for _, c := range streamReads {
		for name, key := range map[string]core.Identity{"monitoring": monitoring, "workspaces": workspaces, "workspaces rw": writer} {
			if status, body := restAs(t, srv, key, c.method, c.path, ""); grantRefused(status, body) {
				t.Errorf("%s key refused %s: %v", name, c.op, body)
			}
		}
		status, body := restAs(t, srv, neither, c.method, c.path, "")
		if !grantRefused(status, body) {
			t.Fatalf("Services Read key %s = %d %v, want 403", c.op, status, body)
		}
		if req, _ := body["params"].(map[string]any)["required"].([]any); len(req) != 2 {
			t.Errorf("%s refusal names %v, want both alternatives", c.op, body)
		}
	}
	for _, c := range streamWrites {
		for name, key := range map[string]core.Identity{"monitoring": monitoring, "workspaces read": workspaces} {
			if status, body := restAs(t, srv, key, c.method, c.path, `{}`); !grantRefused(status, body) {
				t.Errorf("%s key %s = %d %v, want 403 %s", name, c.op, status, body, core.KeyPermissionDeniedCode)
			}
		}
		if status, body := restAs(t, srv, writer, c.method, c.path, `{}`); grantRefused(status, body) {
			t.Errorf("Workspaces Read & write refused %s: %v", c.op, body)
		}
	}
	for _, doc := range []string{`{ logStreamSettings(ownerId: "own-1") { endpoint } }`, `{ otelIntegrationForOwner(ownerId: "own-1") { id } }`, `{ ownerLogStreamEligability(ownerId: "own-1") }`} {
		if out := graphqlDo(t, srv, monitoring, doc); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("Monitoring Read key refused %s: %v", doc, out)
		}
		if out := graphqlDo(t, srv, neither, doc); graphqlCode(out) != core.KeyPermissionDeniedCode {
			t.Errorf("Services Read key ran %s: %v", doc, out)
		}
	}
	for _, doc := range []string{`mutation { deleteLogStreamSetting(ownerId: "own-1") }`, `mutation { deleteOtelIntegration(ownerId: "own-1") }`} {
		if out := graphqlDo(t, srv, monitoring, doc); graphqlCode(out) != core.KeyPermissionDeniedCode {
			t.Errorf("Monitoring Read key ran %s: %v", doc, out)
		}
	}
}

// An alternative is checked like its entry: a base entry exists, its actions
// are known, and a write never gains a Read-only way in.
func TestKeyPermissionAlternativesAreWellFormed(t *testing.T) {
	reads := readLevelActions()
	for op, alts := range keyPermissionAlternatives {
		if _, ok := keyPermissionOps[op]; !ok {
			t.Errorf("alternative for %q has no base entry", op)
		}
		class := classifiedOps[op]
		isWrite := (class == core.OpClassWrite || class == core.OpClassMint) && !writesThatOnlyRead[op]
		for _, set := range alts {
			if len(set) == 0 {
				t.Errorf("%s: empty alternative", op)
			}
			for _, a := range set {
				if !core.KnownKeyAction(a) {
					t.Errorf("%s: unknown action %q", op, a)
				}
			}
			if isWrite && !slices.ContainsFunc(set, func(a core.KeyAction) bool { return !reads[a] }) {
				t.Errorf("%s is a %s operation but alternative %v holds only Read actions", op, class, set)
			}
		}
	}
}

// Every action in the catalog is required by some operation, alone or as an
// alternative: an action no operation requires grants nothing.
func TestEveryCatalogActionIsRequiredByAnOperation(t *testing.T) {
	required := requiredKeyActions()
	var orphans []string
	for _, info := range core.KeyActions {
		if !required[info.ID] {
			orphans = append(orphans, string(info.ID))
		}
	}
	if len(orphans) > 0 {
		t.Fatalf("catalog actions no operation requires (a key granted only these passes nothing): %v\n"+
			"Add the action to an operation's keyPermissionOps entry or keyPermissionAlternatives, or drop it from core.KeyPermissionCatalog.", orphans)
	}
	// The census has teeth: without the stream alternatives, Monitoring's
	// stream action is orphaned.
	saved := keyPermissionAlternatives
	keyPermissionAlternatives = nil
	defer func() { keyPermissionAlternatives = saved }()
	if requiredKeyActions()[core.KeyMonitoringStreams] {
		t.Errorf("monitoring.streams reported required with no alternatives")
	}
}

func requiredKeyActions() map[core.KeyAction]bool {
	out := map[core.KeyAction]bool{}
	add := func(set []core.KeyAction) {
		for _, a := range set {
			out[a] = true
		}
	}
	for _, t := range []map[string][]core.KeyAction{keyPermissionOps, buildSourceKeyPermissionOps, keyGrantPseudoOps} {
		for _, set := range t {
			add(set)
		}
	}
	for _, alts := range keyPermissionAlternatives {
		for _, set := range alts {
			add(set)
		}
	}
	return out
}
