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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeBrokerStore struct {
	mu      sync.Mutex
	records map[string]store.SandboxRecord
	members map[string]store.SandboxGroupMember
	groups  map[string]store.SandboxGroup
	creds   map[string][]store.SandboxCredential
	err     error
}

func newFakeBrokerStore() *fakeBrokerStore {
	return &fakeBrokerStore{
		records: map[string]store.SandboxRecord{},
		members: map[string]store.SandboxGroupMember{},
		groups:  map[string]store.SandboxGroup{},
		creds:   map[string][]store.SandboxCredential{},
	}
}

func (f *fakeBrokerStore) GetSandboxRecord(_ context.Context, ws, id string) (store.SandboxRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return store.SandboxRecord{}, f.err
	}
	r, ok := f.records[ws+"|"+id]
	if !ok {
		return store.SandboxRecord{}, store.ErrNotFound
	}
	return r, nil
}

func (f *fakeBrokerStore) GetSandboxGroupMember(_ context.Context, ws, id string) (store.SandboxGroupMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return store.SandboxGroupMember{}, f.err
	}
	m, ok := f.members[ws+"|"+id]
	if !ok {
		return store.SandboxGroupMember{}, store.ErrNotFound
	}
	return m, nil
}

func (f *fakeBrokerStore) SandboxGroup(_ context.Context, ws, id string) (store.SandboxGroup, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return store.SandboxGroup{}, f.err
	}
	g, ok := f.groups[ws+"|"+id]
	if !ok {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}

func (f *fakeBrokerStore) ListSandboxGroupCredentials(_ context.Context, ws, gid string) ([]store.SandboxCredential, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return append([]store.SandboxCredential(nil), f.creds[ws+"|"+gid]...), nil
}

type fakeBrokerNonce struct {
	mu   sync.Mutex
	seen map[string]struct{}
	err  error
}

func (n *fakeBrokerNonce) ClaimShellNonce(_ context.Context, nonce string, _ time.Time) (bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.err != nil {
		return false, n.err
	}
	if n.seen == nil {
		n.seen = map[string]struct{}{}
	}
	if _, ok := n.seen[nonce]; ok {
		return false, nil
	}
	n.seen[nonce] = struct{}{}
	return true, nil
}

type fakeBrokerKV struct {
	mu   sync.Mutex
	data map[string]map[string]string
	err  error
}

func (k *fakeBrokerKV) Put(_ context.Context, path string, values map[string]string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	if k.data == nil {
		k.data = map[string]map[string]string{}
	}
	cp := make(map[string]string, len(values))
	for kk, vv := range values {
		cp[kk] = vv
	}
	k.data[path] = cp
	return nil
}

func (k *fakeBrokerKV) Get(_ context.Context, path string) (map[string]string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return nil, k.err
	}
	return k.data[path], nil
}

func (k *fakeBrokerKV) Delete(_ context.Context, path string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	delete(k.data, path)
	return nil
}

func (k *fakeBrokerKV) List(_ context.Context, _ string) ([]string, error) { return nil, nil }

func seedBrokerFixture(t *testing.T, policy *NetworkPolicy) (*fakeBrokerStore, *fakeBrokerKV, *CredentialVault) {
	t.Helper()
	st := newFakeBrokerStore()
	kv := &fakeBrokerKV{}
	vault := NewCredentialVault(kv)
	view, err := json.Marshal(Sandbox{
		ID:             "sbx-12345",
		SandboxGroupID: "sbg-12345",
		NetworkPolicy:  policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	st.groups["tea-1|sbg-12345"] = store.SandboxGroup{ID: "sbg-12345", WorkspaceID: "tea-1"}
	st.members["tea-1|sbx-12345"] = store.SandboxGroupMember{GroupID: "sbg-12345"}
	st.records["tea-1|sbx-12345"] = store.SandboxRecord{
		WorkspaceID: "tea-1",
		SandboxID:   "sbx-12345",
		View:        view,
	}
	if err := vault.Put(context.Background(), "tea-1", "sbg-12345", "cred-b", "ref-b", "super-secret-b"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Put(context.Background(), "tea-1", "sbg-12345", "cred-a", "ref-a", "super-secret-a"); err != nil {
		t.Fatal(err)
	}
	st.creds["tea-1|sbg-12345"] = []store.SandboxCredential{
		{
			ID:               "cred-b",
			CurrentSecretRef: "ref-b",
			CurrentVersion:   store.SandboxCredentialVersion{ID: 2, Fingerprint: "fp-b"},
			Config: store.SandboxCredentialConfig{
				Domain:    "api.example.com",
				Enabled:   true,
				Methods:   []string{"GET"},
				Paths:     []string{"/v1/**"},
				Injection: store.SandboxCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
			},
		},
		{
			ID:               "cred-disabled",
			CurrentSecretRef: "ref-disabled",
			CurrentVersion:   store.SandboxCredentialVersion{ID: 1, Fingerprint: "fp-disabled"},
			Config: store.SandboxCredentialConfig{
				Domain:    "disabled.example.com",
				Enabled:   false,
				Injection: store.SandboxCredentialInjection{Type: "header", Name: "X-Api-Key"},
			},
		},
		{
			ID:               "cred-a",
			CurrentSecretRef: "ref-a",
			CurrentVersion:   store.SandboxCredentialVersion{ID: 1, Fingerprint: "fp-a"},
			Config: store.SandboxCredentialConfig{
				Domain:    "api.example.com",
				Enabled:   true,
				Injection: store.SandboxCredentialInjection{Type: "query", Name: "key"},
			},
		},
	}
	return st, kv, vault
}

func TestBrokerLookupHandlerAndClient(t *testing.T) {
	policy := &NetworkPolicy{
		Default: NetworkPolicyAllowList,
		Rules:   []NetworkPolicyRule{{Domain: "api.example.com", Protocol: NetworkPolicyProtocolHTTPS}},
	}
	st, kv, vault := seedBrokerFixture(t, policy)
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	secret := []byte("0123456789abcdef0123456789abcdef")
	nonce := &fakeBrokerNonce{}

	handler := &BrokerLookupHandler{
		Secret:   secret,
		Resolver: &BrokerLookupResolver{Store: st, Vault: vault, Now: clock},
		Nonce:    nonce,
		Now:      clock,
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()

	var cacheHits, cacheMisses int
	client := &BrokerLookupClient{
		URL:      srv.URL,
		Secret:   secret,
		CacheTTL: 30 * time.Second, // must be clamped to <= 5s
		Now:      clock,
		OnCacheEvent: func(hit bool) {
			if hit {
				cacheHits++
			} else {
				cacheMisses++
			}
		},
	}
	req := BrokerLookupRequest{
		WorkspaceID:    "tea-1",
		SandboxID:      "sbx-12345",
		SandboxGroupID: "sbg-12345",
		PodName:        "sbx-12345-0",
		PodUID:         "uid-1",
	}

	resp, err := client.Lookup(context.Background(), req)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if resp.NetworkPolicy.Default != NetworkPolicyAllowList || len(resp.NetworkPolicy.Rules) != 1 || resp.NetworkPolicy.Rules[0].Domain != "api.example.com" {
		t.Fatalf("unexpected networkPolicy: %+v", resp.NetworkPolicy)
	}
	if len(resp.Credentials) != 2 {
		t.Fatalf("got %d creds, want 2 (disabled excluded)", len(resp.Credentials))
	}
	// Sorted lexicographically ascending by ID.
	if resp.Credentials[0].ID != "cred-a" || resp.Credentials[0].Value != "super-secret-a" {
		t.Fatalf("first cred = %+v, want cred-a", resp.Credentials[0])
	}
	if resp.Credentials[1].ID != "cred-b" || resp.Credentials[1].Value != "super-secret-b" {
		t.Fatalf("second cred = %+v, want cred-b", resp.Credentials[1])
	}
	if resp.VersionStamp == "" {
		t.Fatal("expected non-empty VersionStamp")
	}
	// Redaction check on String/GoString.
	if strings.Contains(fmt.Sprintf("%v %#v", resp.Credentials[0], resp.Credentials[0]), "super-secret-a") {
		t.Fatal("BrokerCredential formatting leaked secret value")
	}

	// Within 5s TTL: served from cache (no second HTTP call).
	now = now.Add(4 * time.Second)
	resp2, err := client.Lookup(context.Background(), req)
	if err != nil {
		t.Fatalf("cached Lookup: %v", err)
	}
	if hits.Load() != 1 || cacheHits != 1 || cacheMisses != 1 {
		t.Fatalf("expected cache hit: hits=%d cacheHits=%d cacheMisses=%d", hits.Load(), cacheHits, cacheMisses)
	}
	if resp2.VersionStamp != resp.VersionStamp {
		t.Fatalf("cached VersionStamp mismatch")
	}

	// Past 5s clamped TTL (even though 30s was requested): re-fetches live state.
	now = now.Add(2 * time.Second)
	st.mu.Lock()
	st.creds["tea-1|sbg-12345"][2].Config.Enabled = false // disable cred-a
	st.mu.Unlock()
	resp3, err := client.Lookup(context.Background(), req)
	if err != nil {
		t.Fatalf("refreshed Lookup: %v", err)
	}
	if hits.Load() != 2 || len(resp3.Credentials) != 1 || resp3.Credentials[0].ID != "cred-b" {
		t.Fatalf("expected cred-a disabled after TTL: hits=%d creds=%v", hits.Load(), resp3.Credentials)
	}
	if resp3.VersionStamp == resp.VersionStamp {
		t.Fatal("expected VersionStamp to change after disabling cred-a")
	}

	// OpenBao failure fails closed with 503 and is NOT cached.
	now = now.Add(6 * time.Second)
	kv.mu.Lock()
	kv.err = errors.New("vault sealed")
	kv.mu.Unlock()
	_, err = client.Lookup(context.Background(), req)
	if !errors.Is(err, ErrBrokerUnavailable) {
		t.Fatalf("vault failure err = %v, want ErrBrokerUnavailable", err)
	}
	// Recovering OpenBao succeeds immediately on next call (503 was not cached).
	kv.mu.Lock()
	kv.err = nil
	kv.mu.Unlock()
	if _, err := client.Lookup(context.Background(), req); err != nil {
		t.Fatalf("expected immediate recovery after vault unseals: %v", err)
	}
}

func TestBrokerLookupSecurityRejections(t *testing.T) {
	st, _, vault := seedBrokerFixture(t, &NetworkPolicy{Default: NetworkPolicyAllowAll})
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	secret := []byte("0123456789abcdef0123456789abcdef")
	nonce := &fakeBrokerNonce{}

	handler := &BrokerLookupHandler{
		Secret:   secret,
		Resolver: &BrokerLookupResolver{Store: st, Vault: vault, Now: clock},
		Nonce:    nonce,
		Now:      clock,
	}

	postSigned := func(t *testing.T, body []byte, macInput []byte, signSecret []byte, tsTime time.Time) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, InternalBrokerLookupPath, bytes.NewReader(body))
		if signSecret != nil {
			ts, sig := agentsession.Sign(signSecret, macInput, tsTime)
			req.Header.Set(agentsession.TimestampHeader, ts)
			req.Header.Set(agentsession.SignatureHeader, sig)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	validBody, _ := json.Marshal(BrokerLookupRequest{
		Kind:           BrokerLookupKind,
		WorkspaceID:    "tea-1",
		SandboxID:      "sbx-12345",
		SandboxGroupID: "sbg-12345",
		PodName:        "sbx-12345-0",
		PodUID:         "uid-1",
		Nonce:          "nonce-1",
	})

	// 1. GET rejected 405.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, InternalBrokerLookupPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", rec.Code)
	}

	// 2. Unsigned / wrong secret / wrong MAC domain (bare body) / expired timestamp -> 401.
	if r := postSigned(t, validBody, brokerMACInput(validBody), nil, now); r.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned status = %d, want 401", r.Code)
	}
	if r := postSigned(t, validBody, brokerMACInput(validBody), []byte("wrong-secret"), now); r.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret status = %d, want 401", r.Code)
	}
	if r := postSigned(t, validBody, validBody, secret, now); r.Code != http.StatusUnauthorized {
		t.Fatalf("bare-body MAC domain status = %d, want 401", r.Code)
	}
	if r := postSigned(t, validBody, brokerMACInput(validBody), secret, now.Add(-2*time.Minute)); r.Code != http.StatusUnauthorized {
		t.Fatalf("expired timestamp status = %d, want 401", r.Code)
	}

	// 3. Valid request succeeds once with Cache-Control: no-store, replay rejected 401.
	r1 := postSigned(t, validBody, brokerMACInput(validBody), secret, now)
	if r1.Code != http.StatusOK {
		t.Fatalf("valid status = %d, want 200", r1.Code)
	}
	if cc := r1.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	if r2 := postSigned(t, validBody, brokerMACInput(validBody), secret, now); r2.Code != http.StatusUnauthorized {
		t.Fatalf("replayed nonce status = %d, want 401", r2.Code)
	}

	// 4. Unknown JSON field rejected 400.
	unknownField := []byte(`{"kind":"sandbox-broker-lookup","workspaceId":"tea-1","sandboxId":"sbx-12345","sandboxGroupId":"sbg-12345","podName":"p","podUid":"u","nonce":"n2","extra":1}`)
	if r := postSigned(t, unknownField, brokerMACInput(unknownField), secret, now); r.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", r.Code)
	}

	// 5. Rejections in Resolver: agent session, mismatched group, foreign workspace, ended sandbox, expired sandbox, deleting group.
	cases := []struct {
		name   string
		mutate func()
		req    BrokerLookupRequest
		want   error
	}{
		{
			name: "agent session rejected",
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u", AgentSession: true,
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "non-sbx id rejected",
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "ags-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "mismatched group rejected",
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-other",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "foreign workspace rejected",
			req: BrokerLookupRequest{
				WorkspaceID: "tea-other", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "ended sandbox rejected",
			mutate: func() {
				ended := now.Add(-time.Second)
				rec := st.records["tea-1|sbx-12345"]
				rec.TerminatedAt = &ended
				st.records["tea-1|sbx-12345"] = rec
			},
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "expired sandbox rejected",
			mutate: func() {
				exp := now.Add(-time.Second)
				rec := st.records["tea-1|sbx-12345"]
				rec.TerminatedAt = nil
				rec.ExpiresAt = &exp
				st.records["tea-1|sbx-12345"] = rec
			},
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
		{
			name: "deleting or absent group rejected",
			mutate: func() {
				rec := st.records["tea-1|sbx-12345"]
				rec.TerminatedAt = nil
				rec.ExpiresAt = nil
				st.records["tea-1|sbx-12345"] = rec
				delete(st.groups, "tea-1|sbg-12345")
			},
			req: BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: "u",
			},
			want: ErrBrokerForbidden,
		},
	}

	resolver := &BrokerLookupResolver{Store: st, Vault: vault, Now: clock}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mutate != nil {
				tc.mutate()
			}
			_, err := resolver.Lookup(context.Background(), tc.req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

type fakeBrokerEgress struct {
	rules []string
	err   error
}

func (f fakeBrokerEgress) Apply(context.Context, string, string, string, []string) error { return nil }
func (f fakeBrokerEgress) Delete(context.Context, string, string) error                  { return nil }
func (f fakeBrokerEgress) Rules(context.Context, string, string) ([]string, error) {
	return f.rules, f.err
}

func TestBrokerLookupPolicyFallbackAndClientCacheBounds(t *testing.T) {
	// Missing NetworkPolicy on record fails closed to deny-all.
	st, _, vault := seedBrokerFixture(t, nil)
	res := &BrokerLookupResolver{Store: st, Vault: vault}
	got, err := res.Lookup(context.Background(), BrokerLookupRequest{
		WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345", PodName: "p", PodUID: "u",
	})
	if err != nil {
		t.Fatalf("Lookup nil policy: %v", err)
	}
	if got.NetworkPolicy.Default != NetworkPolicyDenyAll {
		t.Fatalf("nil policy default = %q, want deny-all", got.NetworkPolicy.Default)
	}

	// allow-list record with empty rules falls back to SandboxEgress.Rules.
	st2, _, vault2 := seedBrokerFixture(t, &NetworkPolicy{Default: NetworkPolicyAllowList})
	res2 := &BrokerLookupResolver{
		Store:         st2,
		Vault:         vault2,
		SandboxEgress: fakeBrokerEgress{rules: []string{"b.example.com", "a.example.com"}},
	}
	got2, err := res2.Lookup(context.Background(), BrokerLookupRequest{
		WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345", PodName: "p", PodUID: "u",
	})
	if err != nil {
		t.Fatalf("Lookup allow-list fallback: %v", err)
	}
	if len(got2.NetworkPolicy.Rules) != 2 || got2.NetworkPolicy.Rules[0].Domain != "a.example.com" {
		t.Fatalf("fallback rules = %+v", got2.NetworkPolicy.Rules)
	}

	// Concurrent client lookups + bounded eviction at MaxCacheEntries=3.
	secret := []byte("0123456789abcdef0123456789abcdef")
	srv := httptest.NewServer(&BrokerLookupHandler{
		Secret:   secret,
		Resolver: res2,
		Nonce:    &fakeBrokerNonce{},
	})
	defer srv.Close()

	client := &BrokerLookupClient{
		URL:             srv.URL,
		Secret:          secret,
		CacheTTL:        5 * time.Second,
		MaxCacheEntries: 3,
	}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, callErr := client.Lookup(context.Background(), BrokerLookupRequest{
				WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345",
				PodName: "p", PodUID: fmt.Sprintf("uid-%d", i%6),
			})
			if callErr != nil {
				t.Errorf("concurrent Lookup(%d): %v", i, callErr)
			}
		}(i)
	}
	wg.Wait()
	client.mu.Lock()
	cacheLen := len(client.cache)
	client.mu.Unlock()
	if cacheLen > 3 {
		t.Fatalf("client cache grew past MaxCacheEntries=3: got %d", cacheLen)
	}
}

// The gateway gets each credential's creation time and the credentials
// earliest-created first, so an overlap applies the earliest-created match
// (ADR122 D5).
func TestBrokerLookupOrdersEarliestCreatedFirst(t *testing.T) {
	st, _, vault := seedBrokerFixture(t, &NetworkPolicy{Default: NetworkPolicyAllowAll})
	created := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st.mu.Lock()
	// The store lists by id, cred-a first, as Postgres does.
	slices.Reverse(st.creds["tea-1|sbg-12345"])
	for i := range st.creds["tea-1|sbg-12345"] {
		c := &st.creds["tea-1|sbg-12345"][i]
		switch c.ID {
		case "cred-a": // the smaller id, created a minute after cred-b
			c.CreatedAt = created.Add(time.Minute)
		case "cred-b":
			c.CreatedAt = created
		}
	}
	st.mu.Unlock()

	secret := []byte("0123456789abcdef0123456789abcdef")
	srv := httptest.NewServer(&BrokerLookupHandler{
		Secret:   secret,
		Resolver: &BrokerLookupResolver{Store: st, Vault: vault},
		Nonce:    &fakeBrokerNonce{},
	})
	defer srv.Close()
	client := &BrokerLookupClient{URL: srv.URL, Secret: secret}
	resp, err := client.Lookup(context.Background(), BrokerLookupRequest{
		WorkspaceID: "tea-1", SandboxID: "sbx-12345", SandboxGroupID: "sbg-12345", PodName: "p", PodUID: "u",
	})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(resp.Credentials) != 2 {
		t.Fatalf("got %d creds, want 2", len(resp.Credentials))
	}
	first, second := resp.Credentials[0], resp.Credentials[1]
	if first.ID != "cred-b" || !first.CreatedAt.Equal(created) {
		t.Fatalf("first = %s created %s, want cred-b created %s", first.ID, first.CreatedAt, created)
	}
	if second.ID != "cred-a" || !second.CreatedAt.Equal(created.Add(time.Minute)) {
		t.Fatalf("second = %s created %s, want cred-a created %s", second.ID, second.CreatedAt, created.Add(time.Minute))
	}
}

// brokerStub is bex-api's lookup route as BrokerLookupClient sees it: it
// counts the requests it is sent, holds each until answer is called, and
// answers with status (200 when zero) and, on 200, the sandbox's identity, an
// allow-list rule and one credential.
type brokerStub struct {
	requests     atomic.Int32
	hits, misses atomic.Int32
	status       atomic.Int32
	release      chan struct{}
	releaseOnce  sync.Once
	// takes moves clock this far while a request is being answered.
	takes atomic.Int64
	clock *stubClock
}

// answer lets every held request, and every later one, answer.
func (s *brokerStub) answer() { s.releaseOnce.Do(func() { close(s.release) }) }

// stubClock is a test clock safe to read from a lookup's own goroutine.
type stubClock struct{ nanos atomic.Int64 }

func (c *stubClock) Now() time.Time          { return time.Unix(0, c.nanos.Load()) }
func (c *stubClock) Set(t time.Time)         { c.nanos.Store(t.UnixNano()) }
func (c *stubClock) Advance(d time.Duration) { c.nanos.Add(int64(d)) }

// handlerTransport answers a request by calling its handler in process. A
// goroutine that waits on a real connection never counts as blocked in a
// synctest bubble, and one that waits in the handler does.
type handlerTransport func(http.ResponseWriter, *http.Request)

func (h handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h(w, r)
	return w.Result(), nil
}

func newBrokerStub(t *testing.T, clock *stubClock) (*brokerStub, *BrokerLookupClient) {
	t.Helper()
	stub := &brokerStub{release: make(chan struct{}), clock: clock}
	transport := handlerTransport(func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		var req BrokerLookupRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if d := stub.takes.Load(); d != 0 {
			stub.clock.Advance(time.Duration(d))
		}
		<-stub.release
		if status := int(stub.status.Load()); status != 0 && status != http.StatusOK {
			http.Error(w, http.StatusText(status), status)
			return
		}
		_ = json.NewEncoder(w).Encode(BrokerLookupResponse{
			WorkspaceID:    req.WorkspaceID,
			SandboxID:      req.SandboxID,
			SandboxGroupID: req.SandboxGroupID,
			NetworkPolicy: NetworkPolicy{
				Default: NetworkPolicyAllowList,
				Rules:   []NetworkPolicyRule{{Domain: "api.example.com", Protocol: NetworkPolicyProtocolHTTPS}},
			},
			Credentials: []BrokerCredential{{
				ID: "cred-a", Domain: "api.example.com", Methods: []string{"GET"}, Paths: []string{"/v1"},
				Injection: GroupCredentialInjection{Type: "header", Name: "Authorization"},
				Value:     "secret-" + req.SandboxID,
			}},
			VersionStamp: "v1",
		})
	})
	t.Cleanup(stub.answer) // a test that fails early leaves no lookup held
	client := &BrokerLookupClient{
		URL:    "http://bex-api.test" + InternalBrokerLookupPath,
		Secret: []byte("0123456789abcdef0123456789abcdef"),
		HTTP:   &http.Client{Transport: transport},
		OnCacheEvent: func(hit bool) {
			if hit {
				stub.hits.Add(1)
			} else {
				stub.misses.Add(1)
			}
		},
	}
	if clock != nil {
		client.Now = clock.Now
	}
	return stub, client
}

func brokerStubRequest(sandboxID string) BrokerLookupRequest {
	return BrokerLookupRequest{
		WorkspaceID: "tea-1", SandboxID: sandboxID, SandboxGroupID: "sbg-12345",
		PodName: sandboxID + "-0", PodUID: "uid-" + sandboxID,
	}
}

type brokerLookupResult struct {
	resp BrokerLookupResponse
	err  error
}

// lookupTogether starts n lookups of each req, waits until every one of them
// waits on a request in flight, releases bex-api's answer and returns each
// caller's result. It must run in a synctest bubble.
func lookupTogether(t *testing.T, stub *brokerStub, client *BrokerLookupClient, n int, reqs ...BrokerLookupRequest) []brokerLookupResult {
	t.Helper()
	results := make([]brokerLookupResult, n*len(reqs))
	var done sync.WaitGroup
	for i := range results {
		done.Go(func() {
			resp, err := client.Lookup(context.Background(), reqs[i%len(reqs)])
			results[i] = brokerLookupResult{resp, err}
		})
	}
	synctest.Wait()
	stub.answer()
	done.Wait()
	return results
}

// A burst of lookups for one sandbox sends bex-api one request, and each
// sandbox gets its own; the cache metric counts one miss per request sent.
func TestBrokerLookupClientJoinsConcurrentMisses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub, client := newBrokerStub(t, nil)
		a, b := brokerStubRequest("sbx-a"), brokerStubRequest("sbx-b")
		results := lookupTogether(t, stub, client, 20, a, b)

		if got := stub.requests.Load(); got != 2 {
			t.Fatalf("40 concurrent lookups for 2 sandboxes sent %d requests, want 2", got)
		}
		if misses, hits := stub.misses.Load(), stub.hits.Load(); misses != 2 || hits != 38 {
			t.Fatalf("cache events: %d misses and %d hits, want 2 and 38", misses, hits)
		}
		for i, r := range results {
			want := []BrokerLookupRequest{a, b}[i%2].SandboxID
			if r.err != nil {
				t.Fatalf("lookup %d: %v", i, r.err)
			}
			if r.resp.SandboxID != want || len(r.resp.Credentials) != 1 || r.resp.Credentials[0].Value != "secret-"+want {
				t.Fatalf("lookup %d for %s got sandbox %s and %v", i, want, r.resp.SandboxID, r.resp.Credentials)
			}
		}
	})
}

// A lookup that misses the cache, but gets to the request in flight only after
// it has ended, is answered from the cache and sends no request of its own.
func TestBrokerLookupClientLateMissSendsNoRequest(t *testing.T) {
	clock := &stubClock{}
	clock.Set(time.Date(2026, 12, 26, 2, 30, 0, 0, time.UTC))
	stub, client := newBrokerStub(t, clock)
	stub.answer()
	req := brokerStubRequest("sbx-a")
	if _, err := client.Lookup(context.Background(), req); err != nil {
		t.Fatalf("first lookup: %v", err)
	}
	clock.Advance(BrokerLookupMaxCacheTTL) // the next lookup misses

	// A lookup reads the clock, under the client's lock, once it has found an
	// answer in the cache. Another request's answer replaces that one here, so
	// this lookup misses and finds no request to join.
	key := brokerCacheKey(req)
	other := client.cache[key]
	other.expires = clock.Now().Add(BrokerLookupMaxCacheTTL)
	var once sync.Once
	client.Now = func() time.Time {
		once.Do(func() { client.cache[key] = other })
		return clock.Now()
	}
	resp, err := client.Lookup(context.Background(), req)
	if err != nil || len(resp.Credentials) != 1 || resp.Credentials[0].Value != "secret-sbx-a" {
		t.Fatalf("late lookup: %v, %v", resp.Credentials, err)
	}
	if got := stub.requests.Load(); got != 1 {
		t.Fatalf("sent %d requests, want only the first lookup's", got)
	}
	if misses, hits := stub.misses.Load(), stub.hits.Load(); misses != 1 || hits != 1 {
		t.Fatalf("cache events: %d misses and %d hits, want 1 and 1", misses, hits)
	}
}

// Callers that shared one request each get an answer of their own.
func TestBrokerLookupClientCallersGetTheirOwnCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub, client := newBrokerStub(t, nil)
		req := brokerStubRequest("sbx-a")
		results := lookupTogether(t, stub, client, 2, req)
		if got := stub.requests.Load(); got != 1 {
			t.Fatalf("2 concurrent lookups sent %d requests, want 1", got)
		}
		first, second := results[0], results[1]
		if first.err != nil || second.err != nil {
			t.Fatalf("lookups: %v, %v", first.err, second.err)
		}
		first.resp.NetworkPolicy.Rules[0].Domain = "evil.example.com"
		first.resp.Credentials[0].Value = "changed"
		first.resp.Credentials[0].Methods[0] = "DELETE"
		first.resp.Credentials[0].Paths[0] = "/admin"

		cached, err := client.Lookup(context.Background(), req)
		if err != nil {
			t.Fatalf("cached lookup: %v", err)
		}
		for name, got := range map[string]BrokerLookupResponse{"other caller": second.resp, "cache": cached} {
			cred := got.Credentials[0]
			if got.NetworkPolicy.Rules[0].Domain != "api.example.com" || cred.Value != "secret-sbx-a" || cred.Methods[0] != "GET" || cred.Paths[0] != "/v1" {
				t.Fatalf("%s's answer changed with the first caller's: rules %v, credential %s %v %v", name, got.NetworkPolicy.Rules, cred, cred.Methods, cred.Paths)
			}
		}
	})
}

// The caller whose lookup sent the request can go away without failing the
// callers waiting on it.
func TestBrokerLookupClientCanceledCallerDoesNotFailOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub, client := newBrokerStub(t, nil)
		req := brokerStubRequest("sbx-a")

		ctx, cancel := context.WithCancel(context.Background())
		firstDone := make(chan error, 1)
		go func() {
			_, err := client.Lookup(ctx, req)
			firstDone <- err
		}()
		synctest.Wait() // its request is in flight
		secondDone := make(chan brokerLookupResult, 1)
		go func() {
			resp, err := client.Lookup(context.Background(), req)
			secondDone <- brokerLookupResult{resp, err}
		}()
		synctest.Wait() // the second caller has joined it
		cancel()
		if err := <-firstDone; !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled caller's lookup = %v, want context.Canceled", err)
		}
		stub.answer()
		second := <-secondDone
		if second.err != nil || second.resp.Credentials[0].Value != "secret-sbx-a" {
			t.Fatalf("waiting caller got %v, %v after the first caller was canceled", second.resp.Credentials, second.err)
		}
		if got := stub.requests.Load(); got != 1 {
			t.Fatalf("sent %d requests, want 1", got)
		}
	})
}

// A refusal or failure reaches every caller waiting on its request, grants
// nothing, and is not cached: the next lookup asks bex-api again.
func TestBrokerLookupClientSharedFailureIsNotCached(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusForbidden:          ErrBrokerForbidden,
		http.StatusServiceUnavailable: ErrBrokerUnavailable,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stub, client := newBrokerStub(t, nil)
				stub.status.Store(int32(status))
				req := brokerStubRequest("sbx-a")
				for i, r := range lookupTogether(t, stub, client, 5, req) {
					if !errors.Is(r.err, want) {
						t.Fatalf("lookup %d = %v, want %v", i, r.err, want)
					}
					if len(r.resp.Credentials) != 0 || r.resp.NetworkPolicy.Default != "" {
						t.Fatalf("lookup %d failed but carried a grant: %+v", i, r.resp.NetworkPolicy)
					}
				}
				if got := stub.requests.Load(); got != 1 {
					t.Fatalf("5 concurrent lookups sent %d requests, want 1", got)
				}

				stub.status.Store(http.StatusOK)
				resp, err := client.Lookup(context.Background(), req)
				if err != nil || len(resp.Credentials) != 1 {
					t.Fatalf("lookup after the failure: %v, %v", resp.Credentials, err)
				}
				if got := stub.requests.Load(); got != 2 {
					t.Fatalf("the failure was cached: %d requests, want 2", got)
				}
			})
		})
	}
}

// A cached answer lives 5 seconds from when its request was sent, however
// long bex-api took to answer, so a revoked credential stops within 5 seconds
// of the lookup that last saw it.
func TestBrokerLookupClientTTLCountsFromRequestSent(t *testing.T) {
	sent := time.Date(2026, 12, 25, 1, 30, 0, 0, time.UTC)
	clock := &stubClock{}
	clock.Set(sent)
	stub, client := newBrokerStub(t, clock)
	stub.answer()
	stub.takes.Store(int64(2 * time.Second))
	req := brokerStubRequest("sbx-a")

	if _, err := client.Lookup(context.Background(), req); err != nil {
		t.Fatalf("lookup: %v", err)
	}
	stub.takes.Store(0)
	clock.Set(sent.Add(BrokerLookupMaxCacheTTL - time.Millisecond))
	if _, err := client.Lookup(context.Background(), req); err != nil || stub.requests.Load() != 1 {
		t.Fatalf("lookup within 5s of the request: %v, %d requests, want a cache hit", err, stub.requests.Load())
	}
	clock.Set(sent.Add(BrokerLookupMaxCacheTTL))
	if _, err := client.Lookup(context.Background(), req); err != nil || stub.requests.Load() != 2 {
		t.Fatalf("lookup 5s after the request: %v, %d requests, want a new request", err, stub.requests.Load())
	}

	// An answer that arrives past its TTL serves its own lookup and is not cached.
	clock.Set(sent.Add(time.Minute))
	stub.takes.Store(int64(BrokerLookupMaxCacheTTL + time.Second))
	if _, err := client.Lookup(context.Background(), req); err != nil {
		t.Fatalf("slow lookup: %v", err)
	}
	stub.takes.Store(0)
	if _, err := client.Lookup(context.Background(), req); err != nil || stub.requests.Load() != 4 {
		t.Fatalf("lookup after a slow answer: %v, %d requests, want 4", err, stub.requests.Load())
	}
}
