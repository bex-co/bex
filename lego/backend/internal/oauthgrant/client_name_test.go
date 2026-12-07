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

package oauthgrant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// nonAddressableHydra emulates Ory Hydra's admin API the way w34-routine/027
// proved it behaves: GET /admin/clients and GET /admin/clients/ answer 200
// with a JSON array of clients (which fails struct unmarshaling into a single
// client), and a dot segment addresses the collection the same way. A real
// client id answers its registration; anything else is 404.
type nonAddressableHydra struct {
	mu       sync.Mutex
	requests []string
}

func (h *nonAddressableHydra) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.requests = append(h.requests, r.Method+" "+r.URL.RequestURI())
		h.mu.Unlock()
		if r.Method != http.MethodGet {
			http.Error(w, "unexpected "+r.Method, http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/admin/clients", "/admin/clients/", "/admin/clients/.":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"client_id": "existing"}})
		case "/admin/clients/cli":
			_ = json.NewEncoder(w).Encode(map[string]string{"client_name": "bex CLI"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (h *nonAddressableHydra) calls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.requests...)
}

// TestClientNameNeverAsksHydraAboutNonAddressableIDs pins the oauthgrant half
// of the w34-routine/027 invariant: "", ".", and ".." can never address a
// single Hydra client (url.PathEscape leaves dot segments unescaped, so they
// address the collection or parent endpoints instead), so clientName resolves
// them as unknown without issuing the request. A request that went out would
// decode Hydra's client array into a single-client struct and fail.
func TestClientNameNeverAsksHydraAboutNonAddressableIDs(t *testing.T) {
	fake := &nonAddressableHydra{}
	srv := fake.server(t)
	h := newHydraAdmin(srv.URL, nil)
	ctx := context.Background()

	for _, id := range []string{"", ".", ".."} {
		name, known, err := h.clientName(ctx, id)
		if err != nil || known || name != "" {
			t.Errorf("clientName(%q) = (%q, %v, %v), want (\"\", false, nil)", id, name, known, err)
		}
	}
	if got := fake.calls(); len(got) > 0 {
		t.Fatalf("expected zero Hydra HTTP requests for non-addressable ids, got %v", got)
	}

	name, known, err := h.clientName(ctx, "cli")
	if err != nil || !known || name != "bex CLI" {
		t.Errorf("clientName(cli) = (%q, %v, %v), want (bex CLI, true, nil)", name, known, err)
	}
	if got := fake.calls(); len(got) != 1 {
		t.Fatalf("expected one Hydra request for a real id, got %v", got)
	}

	name, known, err = h.clientName(ctx, "gone")
	if err != nil || known || name != "" {
		t.Errorf("clientName(gone) = (%q, %v, %v), want (\"\", false, nil)", name, known, err)
	}
}

// TestRecordRevokeOfANonAddressableClientIDRecordsNothing proves the audit
// half: revoking "." is the revocation of nothing Hydra knows, so it records
// no row (and, with the guard above, asks Hydra nothing).
func TestRecordRevokeOfANonAddressableClientIDRecordsNothing(t *testing.T) {
	fake := &nonAddressableHydra{}
	srv := fake.server(t)
	sink := &trail{}
	a := newAccess(srv, sink)

	if err := a.RecordRevoke(context.Background(), "human-1", "."); err != nil {
		t.Fatalf("RecordRevoke(.) = %v, want nil", err)
	}
	if len(sink.rows) != 0 {
		t.Fatalf("RecordRevoke(.) recorded %d audit rows, want none", len(sink.rows))
	}
	if got := fake.calls(); len(got) > 0 {
		t.Fatalf("expected zero Hydra HTTP requests, got %v", got)
	}
}
