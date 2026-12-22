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

package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// pagedHydra is Hydra v26.2.0's client admin API as measured on the released
// image: clients in id order, 100 a page unless page_size asks for up to 500,
// and an opaque page_token in the Link header while clients remain.
type pagedHydra struct {
	*httptest.Server
	mu      sync.Mutex
	clients map[string]hydraClient
	// failPage, when positive, answers that page of a listing with a 500.
	failPage int
	// failGet answers every read of one client with a 500.
	failGet bool
	// listed is the query of every collection read.
	listed []string
}

func newPagedHydra(t *testing.T, otherClients int) *pagedHydra {
	t.Helper()
	h := &pagedHydra{clients: make(map[string]hydraClient, otherClients)}
	for i := range otherClients {
		id := fmt.Sprintf("client-%06d", i)
		h.clients[id] = hydraClient{ClientID: id}
	}
	h.Server = httptest.NewServer(h)
	t.Cleanup(h.Close)
	return h
}

// addKey registers a bex API key; "z" ids sort after every other client.
func (h *pagedHydra) addKey(id, createdBy string) {
	h.clients[id] = hydraClient{ClientID: id, ClientName: id, Metadata: map[string]any{apiKeyMarker: true, createdByKey: createdBy}}
}

func (h *pagedHydra) has(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.clients[id]
	return ok
}

func (h *pagedHydra) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id, one := strings.CutPrefix(r.URL.Path, "/admin/clients/"); one {
		c, ok := h.clients[id]
		switch {
		case h.failGet && r.Method == http.MethodGet:
			http.Error(w, "unavailable", http.StatusInternalServerError)
		case !ok:
			http.NotFound(w, r)
		case r.Method == http.MethodDelete:
			delete(h.clients, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			_ = json.NewEncoder(w).Encode(c)
		}
		return
	}
	if r.Method == http.MethodPost {
		var c hydraClient
		_ = json.NewDecoder(r.Body).Decode(&c)
		c.ClientID, c.ClientSecret = fmt.Sprintf("minted-%d", len(h.clients)), "s3cret"
		h.clients[c.ClientID] = c
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(c)
		return
	}
	h.listed = append(h.listed, r.URL.RawQuery)
	q := r.URL.Query()
	size, err := strconv.Atoi(q.Get("page_size"))
	if err != nil {
		size = 100
	}
	size = min(size, 500)
	start, _ := strconv.Atoi(q.Get("page_token"))
	if h.failPage > 0 && start/size+1 == h.failPage {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	ids := make([]string, 0, len(h.clients))
	for id := range h.clients {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	end := min(start+size, len(ids))
	page := make([]hydraClient, 0, size)
	for _, id := range ids[start:end] {
		page = append(page, h.clients[id])
	}
	if end < len(ids) {
		w.Header().Set("Link", fmt.Sprintf(`</admin/clients?page_size=%d&page_token=0>; rel="first",</admin/clients?page_size=%d&page_token=%d>; rel="next"`, size, size, end))
	}
	_ = json.NewEncoder(w).Encode(page)
}

func TestHydraListHoldsEveryKeyOfALargeRegistry(t *testing.T) {
	h := newPagedHydra(t, 12_000)
	want := []string{"a-key", "z-key-1", "z-key-2"}
	for _, id := range want {
		h.addKey(id, "bob")
	}
	keys, err := NewHydraAPIKeys(h.URL).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := keyIDs(keys); !slices.Equal(got, want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
	if h.listed[0] != "page_size=500" {
		t.Errorf("first page asked with %q, want page_size=500", h.listed[0])
	}
	if want := 12_003/500 + 1; len(h.listed) != want {
		t.Errorf("read %d pages, want %d", len(h.listed), want)
	}
}

// A listing that does not reach its last page is an error, never the keys
// read so far.
func TestHydraListIsCompleteOrAnError(t *testing.T) {
	key := []hydraClient{{ClientID: "k1", Metadata: map[string]any{apiKeyMarker: true}}}
	for name, tc := range map[string]struct {
		next       func(page int) string // the Link target of page (from 1)
		failAt     int
		incomplete bool
	}{
		"a page fails":          {next: func(p int) string { return fmt.Sprintf("/admin/clients?page_token=%d", p) }, failAt: 3},
		"a cursor repeats":      {next: func(int) string { return "/admin/clients?page_token=same" }, incomplete: true},
		"the cursors never end": {next: func(p int) string { return fmt.Sprintf("/admin/clients?page_token=%d", p) }, incomplete: true},
		"an unusable next link": {next: func(int) string { return "http://hydra/%zz" }, incomplete: true},
	} {
		t.Run(name, func(t *testing.T) {
			page := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				page++
				if page == tc.failAt {
					http.Error(w, "unavailable", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next"`, tc.next(page)))
				_ = json.NewEncoder(w).Encode(key)
			}))
			defer srv.Close()
			keys, err := NewHydraAPIKeys(srv.URL).List(context.Background())
			if err == nil || keys != nil {
				t.Fatalf("List = %d keys, %v; want no keys and an error", len(keys), err)
			}
			if got := errors.Is(err, errIncompleteKeyList); got != tc.incomplete {
				t.Errorf("List error = %v; errIncompleteKeyList = %v, want %v", err, got, tc.incomplete)
			}
		})
	}
}

// boundRegistry is a large registry holding two of bob's keys and one of
// alice's in tea-a, one of bob's in tea-b, and one of bob's with no binding.
func boundRegistry(t *testing.T) (*pagedHydra, *fakeBinder) {
	t.Helper()
	h, b := newPagedHydra(t, 12_000), newFakeBinder()
	for _, k := range []struct{ id, creator, workspace string }{
		{"z-bob-1", "bob", "tea-a"}, {"z-bob-2", "bob", "tea-a"}, {"z-alice", "alice", "tea-a"},
		{"z-bob-other", "bob", "tea-b"}, {"z-bob-unbound", "bob", ""},
	} {
		h.addKey(k.id, k.creator)
		if k.workspace != "" {
			b.bound[k.id] = k.workspace
		}
	}
	return h, b
}

func boundRegistryService(h *pagedHydra, b *fakeBinder, quota int) *Service {
	return &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"bob": "tea-a"}},
		APIKeys: NewHydraAPIKeys(h.URL), Binding: b, MaxActiveKeys: quota,
	}
}

// One workspace's keys are found from its bindings, so the reads do not grow
// with the registry.
func TestWorkspaceKeyReadsStartFromTheBindings(t *testing.T) {
	h, b := boundRegistry(t)
	b.bound["gone-from-hydra"] = "tea-a" // no active key: neither shown nor counted
	ctx := asPerson("bob")

	keys, err := boundRegistryService(h, b, 0).ListAPIKeys(ctx, "", true)
	if want := []string{"z-alice", "z-bob-1", "z-bob-2"}; err != nil || !slices.Equal(keyIDs(keys), want) {
		t.Fatalf("ListAPIKeys = %v, %v; want %v", keyIDs(keys), err, want)
	}

	var limit *core.CodedError
	if _, err := boundRegistryService(h, b, 3).CreateAPIKey(ctx, "", "one more", nil); !errors.As(err, &limit) || limit.Code != "API_KEY_ACTIVE_LIMIT" {
		t.Fatalf("mint at the quota = %v, want API_KEY_ACTIVE_LIMIT", err)
	}
	if _, err := boundRegistryService(h, b, 4).CreateAPIKey(ctx, "", "one more", nil); err != nil {
		t.Fatalf("mint below the quota: %v", err)
	}

	revoked, err := AccountTeardown{Store: NewHydraAPIKeys(h.URL), Binding: b}.CleanupSubjectInWorkspace(ctx, "bob", "tea-a")
	if err != nil || h.has("z-bob-1") || h.has("z-bob-2") {
		t.Fatalf("member removal = %v, %v; want both of bob's keys in tea-a revoked", revoked, err)
	}
	for _, id := range []string{"z-alice", "z-bob-other", "z-bob-unbound"} {
		if !h.has(id) {
			t.Errorf("%s was revoked but is out of scope", id)
		}
	}
	if len(h.listed) != 0 {
		t.Errorf("workspace reads listed the whole registry: %v", h.listed)
	}
}

func TestAccountDeletionRevokesEveryKeyOfALargeRegistry(t *testing.T) {
	h, b := boundRegistry(t)
	if err := (AccountTeardown{Store: NewHydraAPIKeys(h.URL), Binding: b}).CleanupSubject(context.Background(), "bob"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"z-bob-1", "z-bob-2", "z-bob-other", "z-bob-unbound"} {
		if _, bound := b.bound[id]; bound || h.has(id) {
			t.Errorf("%s survived the account's deletion", id)
		}
	}
	if !h.has("z-alice") {
		t.Error("another subject's key was revoked")
	}
}

// A read that cannot see every key refuses: nothing is minted, listed short or
// reported revoked.
func TestKeyVerbsFailWhenAKeyCannotBeRead(t *testing.T) {
	h, b := boundRegistry(t)
	h.failGet, h.failPage = true, 5
	clients := len(h.clients)
	ctx := asPerson("bob")
	td := AccountTeardown{Store: NewHydraAPIKeys(h.URL), Binding: b}

	if keys, err := boundRegistryService(h, b, 0).ListAPIKeys(ctx, "", true); err == nil {
		t.Errorf("ListAPIKeys = %v, want an error", keyIDs(keys))
	}
	if _, err := boundRegistryService(h, b, 3).CreateAPIKey(ctx, "", "one more", nil); err == nil {
		t.Error("a mint succeeded without counting the workspace's keys")
	}
	if revoked, err := td.CleanupSubjectInWorkspace(ctx, "bob", "tea-a"); err == nil || len(revoked) != 0 {
		t.Errorf("member removal = %v, %v; want an error", revoked, err)
	}
	if err := td.CleanupSubject(ctx, "bob"); err == nil {
		t.Error("account cleanup reported success over a partial listing")
	}
	if _, err := td.List(ctx); err == nil {
		t.Error("the account preview read a partial listing")
	}
	if len(h.clients) != clients || len(b.unbound) != 0 {
		t.Errorf("a refused verb changed keys: %d clients (want %d), unbound %v", len(h.clients), clients, b.unbound)
	}
}
