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
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestValidateCredentialRules(t *testing.T) {
	// Credential IDs.
	for _, good := range []string{"a", "my-inference-key", "Api_Key.v1~2", "UPPER.lower"} {
		if err := ValidateCredentialID(good); err != nil {
			t.Errorf("ValidateCredentialID(%q) = %v, want nil", good, err)
		}
	}
	for _, bad := range []string{"", ".", "..", "rnd-123", "rnd-", "a/b", "a b", "a:b", "a@b", "a?b", "a#b"} {
		if err := ValidateCredentialID(bad); err == nil {
			t.Errorf("ValidateCredentialID(%q) = nil, want 400", bad)
		}
	}

	// Domains.
	if got, err := NormalizeCredentialDomain("API.Example.COM"); err != nil || got != "api.example.com" {
		t.Fatalf("NormalizeCredentialDomain uppercase = (%q, %v), want api.example.com", got, err)
	}
	for _, bad := range []string{
		"", "localhost", "intranet", "127.0.0.1", "8.8.8.8", "::1", "[::1]",
		"api.example.com:443", "https://api.example.com", "api.example.com/v1",
		"*.example.com", "a.*.example.com", "api.local", "db.internal",
		"api.bex-system.svc.cluster.local", "foo.svc", "my.localhost", "printer.home.arpa",
		"1.2.3.4", "a.1234",
	} {
		if got, err := NormalizeCredentialDomain(bad); err == nil {
			t.Errorf("NormalizeCredentialDomain(%q) = %q, want 400", bad, got)
		}
	}

	// Secret value bounds (never echoed in errors).
	if err := ValidateCredentialValue(strings.Repeat("x", MaxSandboxCredentialValueBytes)); err != nil {
		t.Errorf("5120-byte value rejected: %v", err)
	}
	secretMarker := "TOP_SECRET_VALUE_999"
	over := secretMarker + strings.Repeat("x", MaxSandboxCredentialValueBytes)
	if err := ValidateCredentialValue(over); err == nil || strings.Contains(err.Error(), secretMarker) {
		t.Errorf("over-5KiB value err = %v, want 400 without echoing secret", err)
	}
	// An empty value is allowed, as on Render (w6/253); a basic rule still
	// needs username:password after the template.
	if err := ValidateCredentialValue(""); err != nil {
		t.Errorf("empty value refused: %v, want allowed as on Render", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: CredentialInjectionHeader, Name: "X-Api-Key"}, ""); err != nil {
		t.Errorf("header rule with an empty value refused: %v", err)
	}
	for _, tmpl := range []string{"", "svc:${SECRET}", "${SECRET}:pw"} {
		if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: CredentialInjectionBasic, Template: tmpl}, ""); err == nil {
			t.Errorf("basic rule with template %q and an empty value accepted, want 400", tmpl)
		}
	}
	if err := ValidateCredentialValue("bad\x00nul"); err == nil {
		t.Error("NUL byte accepted, want 400")
	}
	if err := ValidateCredentialValue(string([]byte{0xff, 0xfe})); err == nil {
		t.Error("invalid UTF-8 accepted, want 400")
	}

	// Methods.
	gotM, err := NormalizeCredentialMethods([]string{"post", "GET", "Post"})
	if err != nil || !slices.Equal(gotM, []string{"GET", "POST"}) {
		t.Fatalf("NormalizeCredentialMethods = (%v, %v), want [GET POST]", gotM, err)
	}
	for _, bad := range []string{"", "TRACE", "CONNECT", "CUSTOM"} {
		if _, err := NormalizeCredentialMethods([]string{bad}); err == nil {
			t.Errorf("NormalizeCredentialMethods(%q) = nil, want 400", bad)
		}
	}

	// Paths.
	gotP, err := NormalizeCredentialPaths([]string{"/v1/**", "/v1/*", "/", "/a/b/c"})
	if err != nil || len(gotP) != 4 {
		t.Fatalf("NormalizeCredentialPaths valid = (%v, %v)", gotP, err)
	}
	for _, bad := range []string{
		"", "v1/no-slash", "/a?query=1", "/a#frag", `/a\*`, "/a b", "/a\tb",
		"/a/foo*", "/a/*bar", "/a/***", "/a/*x*",
	} {
		if _, err := NormalizeCredentialPaths([]string{bad}); err == nil {
			t.Errorf("NormalizeCredentialPaths(%q) = nil, want 400", bad)
		}
	}

	// Injection specs.
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"}, "tok"); err != nil {
		t.Errorf("valid header injection failed: %v", err)
	}
	for _, forbidden := range []string{
		"Host", "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"TE", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length",
		"X-Forwarded-For", "x-forwarded-host", "Forwarded", "Via",
	} {
		if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: forbidden}, "tok"); err == nil {
			t.Errorf("forbidden header %q accepted, want 400", forbidden)
		}
	}
	// Template 1-5 occurrences.
	five := strings.Repeat("${SECRET}-", 5)
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "X-Key", Template: five}, "tok"); err != nil {
		t.Errorf("5 placeholders rejected: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "X-Key", Template: "no-placeholder"}, "tok"); err == nil {
		t.Error("0 placeholders accepted, want 400")
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "X-Key", Template: strings.Repeat("${SECRET}", 6)}, "tok"); err == nil {
		t.Error("6 placeholders accepted, want 400")
	}
	// Basic auth rules.
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "basic"}, "alice:secret"); err != nil {
		t.Errorf("valid basic failed: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "basic", Template: "alice:${SECRET}"}, "secret"); err != nil {
		t.Errorf("valid basic template failed: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "basic", Name: "Authorization"}, "alice:secret"); err == nil {
		t.Error("basic with name accepted, want 400")
	}
	for _, badBasic := range []string{"no-colon", ":onlypass", "onlyuser:", "user:bad\r\nline"} {
		err := func() error {
			_, e := ValidateCredentialInjection(&GroupCredentialInjection{Type: "basic"}, badBasic)
			return e
		}()
		if err == nil || strings.Contains(err.Error(), badBasic) {
			t.Errorf("basic(%q) = %v, want 400 without echoing secret", badBasic, err)
		}
	}
	// Cookie & query rules.
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "cookie", Name: "session"}, "abc=123"); err != nil {
		t.Errorf("valid cookie failed: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "cookie", Name: "session"}, "abc;evil=1"); err == nil {
		t.Error("cookie with semicolon accepted, want 400")
	}
	// ADR123 F5: reject non-CRLF ASCII control characters in header/cookie values.
	for _, ctl := range []string{"val\x0bue", "val\x0cue", "val\x1fue", "val\x7fue"} {
		if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "X-Key"}, ctl); err == nil {
			t.Errorf("header value with control char %q accepted, want 400", ctl)
		}
		if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "cookie", Name: "session"}, ctl); err == nil {
			t.Errorf("cookie value with control char %q accepted, want 400", ctl)
		}
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "header", Name: "X-Key"}, "tok\tpart"); err != nil {
		t.Errorf("header with HTAB rejected: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "cookie", Name: "session"}, "tok\tpart"); err == nil {
		t.Error("cookie with HTAB accepted, want 400")
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "cookie", Name: ""}, "abc"); err == nil {
		t.Error("cookie without name accepted, want 400")
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "query", Name: "api_key"}, "abc"); err != nil {
		t.Errorf("valid query failed: %v", err)
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "query", Name: ""}, "abc"); err == nil {
		t.Error("query without name accepted, want 400")
	}
	if _, err := ValidateCredentialInjection(&GroupCredentialInjection{Type: "unknown"}, "abc"); err == nil {
		t.Error("unknown injection type accepted, want 400")
	}
}

// --- In-memory credential store for service/RBAC/REST unit tests ---

type memCredRecord struct {
	cred        store.SandboxCredential
	nextVersion int64
	versions    []store.SandboxCredentialVersion
}

type memCredStore struct {
	mu           sync.Mutex
	groups       map[string]store.SandboxGroup // groupID -> group
	salts        map[string][]byte
	creds        map[string]map[string]*memCredRecord // groupID -> credID -> rec
	failOnCommit error
	busyErr      bool
}

func newMemCredStore(ws, groupID string) *memCredStore {
	g := store.SandboxGroup{
		ID:               groupID,
		WorkspaceID:      ws,
		Name:             "Default",
		Region:           "oregon",
		ConcurrencyLimit: 100,
		IsDefault:        true,
	}
	return &memCredStore{
		groups: map[string]store.SandboxGroup{groupID: g},
		salts:  map[string][]byte{groupID: []byte("0123456789abcdef0123456789abcdef")},
		creds:  map[string]map[string]*memCredRecord{groupID: {}},
	}
}

// Implement minimal GroupStore methods needed by Service credential verbs.
func (m *memCredStore) CreateSandboxGroup(context.Context, string, string, string, string, int, int) (store.SandboxGroup, error) {
	return store.SandboxGroup{}, errors.New("unused")
}
func (m *memCredStore) EnsureDefaultSandboxGroup(context.Context, string, int) (store.SandboxGroup, error) {
	return store.SandboxGroup{}, errors.New("unused")
}
func (m *memCredStore) DefaultSandboxGroup(context.Context, string) (store.SandboxGroup, error) {
	return store.SandboxGroup{}, errors.New("unused")
}
func (m *memCredStore) SandboxGroups(context.Context, string) ([]store.SandboxGroup, error) {
	return nil, errors.New("unused")
}
func (m *memCredStore) SandboxGroup(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}
func (m *memCredStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}
func (m *memCredStore) UpdateSandboxGroup(context.Context, string, string, *string, *int) (store.SandboxGroup, bool, error) {
	return store.SandboxGroup{}, false, errors.New("unused")
}
func (m *memCredStore) SetDefaultSandboxGroup(context.Context, string, string) (store.SandboxGroup, bool, error) {
	return store.SandboxGroup{}, false, errors.New("unused")
}
func (m *memCredStore) MarkSandboxGroupDeleting(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}
func (m *memCredStore) ClaimStaleSandboxGroupDeletes(context.Context, time.Duration) ([]store.SandboxGroup, error) {
	return nil, nil
}
func (m *memCredStore) DeleteSandboxGroup(_ context.Context, workspaceID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g, ok := m.groups[id]; ok && g.WorkspaceID == workspaceID {
		delete(m.groups, id)
		delete(m.creds, id)
	}
	return nil
}
func (m *memCredStore) SandboxGroupMembers(context.Context, string) (map[string]store.SandboxGroupMember, error) {
	return map[string]store.SandboxGroupMember{}, nil
}
func (m *memCredStore) WithSandboxAdmission(context.Context, string, func(store.SandboxAdmission) error) error {
	return nil
}
func (m *memCredStore) SetSandboxSlotLease(context.Context, string, string, *time.Time) error {
	return nil
}
func (m *memCredStore) ReleaseSandboxSlot(context.Context, string, string) error         { return nil }
func (m *memCredStore) PruneSandboxGroupMembers(context.Context, string, []string) error { return nil }

func (m *memCredStore) ListSandboxGroupCredentials(_ context.Context, workspaceID, groupID string) ([]store.SandboxCredential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.SandboxCredential, 0)
	for _, rec := range m.creds[groupID] {
		if rec.cred.WorkspaceID == workspaceID {
			out = append(out, rec.cred)
		}
	}
	slices.SortFunc(out, func(a, b store.SandboxCredential) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (m *memCredStore) SandboxGroupBrokered(ctx context.Context, workspaceID, groupID string) (bool, error) {
	creds, err := m.ListSandboxGroupCredentials(ctx, workspaceID, groupID)
	return len(creds) > 0, err
}

func (m *memCredStore) GetSandboxGroupCredential(_ context.Context, workspaceID, groupID, credID string) (store.SandboxCredential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.creds[groupID][credID]
	if !ok || rec.cred.WorkspaceID != workspaceID {
		return store.SandboxCredential{}, store.ErrNotFound
	}
	return rec.cred, nil
}

func (m *memCredStore) ListSandboxGroupCredentialVersions(_ context.Context, workspaceID, groupID, credID string) ([]store.SandboxCredentialVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.creds[groupID][credID]
	if !ok || rec.cred.WorkspaceID != workspaceID {
		return nil, store.ErrNotFound
	}
	out := slices.Clone(rec.versions)
	slices.SortFunc(out, func(a, b store.SandboxCredentialVersion) int { return int(b.ID - a.ID) })
	return out, nil
}

func (m *memCredStore) CreateSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, prepare store.SandboxCredentialPrepareCreateFn) (store.SandboxCredential, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busyErr {
		return store.SandboxCredential{}, "", store.ErrSandboxCredentialBusy
	}
	if _, exists := m.creds[groupID][credID]; exists {
		return store.SandboxCredential{}, "", store.ErrSandboxCredentialExists
	}
	prepared, err := prepare(ctx, m.salts[groupID])
	if err != nil {
		return store.SandboxCredential{}, "", err
	}
	wroteRef := ""
	if prepared.OnBeforeCommit != nil {
		if err := prepared.OnBeforeCommit(ctx, prepared.SecretRef, false); err != nil {
			return store.SandboxCredential{}, "", err
		}
		wroteRef = prepared.SecretRef
	}
	if m.failOnCommit != nil {
		return store.SandboxCredential{}, wroteRef, m.failOnCommit
	}
	now := time.Now().UTC()
	cfg := store.CanonicalSandboxCredentialConfig(prepared.Config)
	v := store.SandboxCredentialVersion{
		ID: 1, UpdatedAt: now, UpdatedBy: prepared.UpdatedBy,
		Fingerprint: prepared.Fingerprint, SecretRef: prepared.SecretRef,
		Config: cfg, SecretBytes: prepared.SecretBytes,
	}
	c := store.SandboxCredential{
		WorkspaceID: workspaceID, SandboxGroupID: groupID, ID: credID,
		Config: cfg, CurrentVersion: v, CurrentSecretRef: prepared.SecretRef,
		CreatedAt: now, UpdatedAt: now,
	}
	if m.creds[groupID] == nil {
		m.creds[groupID] = map[string]*memCredRecord{}
	}
	m.creds[groupID][credID] = &memCredRecord{cred: c, nextVersion: 2, versions: []store.SandboxCredentialVersion{v}}
	return c, wroteRef, nil
}

func (m *memCredStore) UpdateSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, prepare store.SandboxCredentialPrepareUpdateFn) (store.SandboxCredential, []string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busyErr {
		return store.SandboxCredential{}, nil, "", store.ErrSandboxCredentialBusy
	}
	rec, ok := m.creds[groupID][credID]
	if !ok || rec.cred.WorkspaceID != workspaceID {
		return store.SandboxCredential{}, nil, "", store.ErrNotFound
	}
	prepared, err := prepare(ctx, m.salts[groupID], rec.cred)
	if err != nil {
		return store.SandboxCredential{}, nil, "", err
	}
	alreadyRetained := false
	for _, v := range rec.versions {
		if v.SecretRef == prepared.SecretRef {
			alreadyRetained = true
			break
		}
	}
	wroteNewRef := ""
	if prepared.OnBeforeCommit != nil {
		if err := prepared.OnBeforeCommit(ctx, prepared.SecretRef, alreadyRetained); err != nil {
			return store.SandboxCredential{}, nil, "", err
		}
		if !alreadyRetained {
			wroteNewRef = prepared.SecretRef
		}
	}
	if m.failOnCommit != nil {
		return store.SandboxCredential{}, nil, wroteNewRef, m.failOnCommit
	}
	now := time.Now().UTC()
	cfg := store.CanonicalSandboxCredentialConfig(prepared.Config)
	v := store.SandboxCredentialVersion{
		ID: rec.nextVersion, UpdatedAt: now, UpdatedBy: prepared.UpdatedBy,
		Fingerprint: prepared.Fingerprint, SecretRef: prepared.SecretRef,
		Config: cfg, SecretBytes: prepared.SecretBytes,
	}
	rec.nextVersion++
	rec.versions = append(rec.versions, v)
	evicted := m.pruneLocked(rec, v.Fingerprint)
	rec.cred.Config = cfg
	rec.cred.CurrentVersion = v
	rec.cred.CurrentSecretRef = v.SecretRef
	rec.cred.UpdatedAt = now
	return rec.cred, evicted, wroteNewRef, nil
}

func (m *memCredStore) RestoreSandboxGroupCredential(_ context.Context, workspaceID, groupID, credID string, targetVersionID int64, updatedBy string, moveSecret error) (store.SandboxCredential, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.creds[groupID][credID]
	if !ok || rec.cred.WorkspaceID != workspaceID {
		return store.SandboxCredential{}, nil, store.ErrNotFound
	}
	var target *store.SandboxCredentialVersion
	for i := range rec.versions {
		if rec.versions[i].ID == targetVersionID {
			target = &rec.versions[i]
			break
		}
	}
	if target == nil {
		return store.SandboxCredential{}, nil, store.ErrSandboxCredentialVersionNotFound
	}
	secretDomain := ""
	for _, v := range rec.versions { // oldest first
		if v.SecretRef == target.SecretRef {
			secretDomain = v.Config.Domain
		}
	}
	if d := target.Config.Domain; moveSecret != nil && (d != rec.cred.Config.Domain || d != secretDomain) {
		return store.SandboxCredential{}, nil, moveSecret
	}
	now := time.Now().UTC()
	from := targetVersionID
	v := store.SandboxCredentialVersion{
		ID: rec.nextVersion, UpdatedAt: now, UpdatedBy: updatedBy,
		Fingerprint: target.Fingerprint, RestoredFromVersionID: &from,
		SecretRef: target.SecretRef, Config: target.Config, SecretBytes: target.SecretBytes,
	}
	rec.nextVersion++
	rec.versions = append(rec.versions, v)
	evicted := m.pruneLocked(rec, v.Fingerprint)
	rec.cred.Config = target.Config
	rec.cred.CurrentVersion = v
	rec.cred.CurrentSecretRef = v.SecretRef
	rec.cred.UpdatedAt = now
	return rec.cred, evicted, nil
}

func (m *memCredStore) pruneLocked(rec *memCredRecord, currentFP string) []string {
	type fpLast struct {
		fp  string
		vid int64
	}
	priorMax := map[string]int64{}
	for _, v := range rec.versions {
		if v.Fingerprint == currentFP {
			continue
		}
		if v.ID > priorMax[v.Fingerprint] {
			priorMax[v.Fingerprint] = v.ID
		}
	}
	priors := make([]fpLast, 0, len(priorMax))
	for fp, vid := range priorMax {
		priors = append(priors, fpLast{fp, vid})
	}
	slices.SortFunc(priors, func(a, b fpLast) int { return int(b.vid - a.vid) })
	keptFP := map[string]bool{currentFP: true}
	for i := 0; i < len(priors) && i < store.SandboxCredentialMaxPriorConfigs; i++ {
		keptFP[priors[i].fp] = true
	}
	var kept []store.SandboxCredentialVersion
	keptRefs := map[string]bool{}
	deletedRefs := map[string]bool{}
	for _, v := range rec.versions {
		if keptFP[v.Fingerprint] {
			kept = append(kept, v)
			keptRefs[v.SecretRef] = true
		} else {
			deletedRefs[v.SecretRef] = true
		}
	}
	rec.versions = kept
	var evicted []string
	for ref := range deletedRefs {
		if !keptRefs[ref] {
			evicted = append(evicted, ref)
		}
	}
	slices.Sort(evicted)
	return evicted
}

func (m *memCredStore) DeleteSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, onBeforeCommit func(ctx context.Context, secretRefs []string) error) ([]string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[groupID]
	if !ok || g.WorkspaceID != workspaceID {
		return nil, false, store.ErrNotFound
	}
	var refs []string
	rec, exists := m.creds[groupID][credID]
	if exists {
		seen := map[string]bool{}
		for _, v := range rec.versions {
			if !seen[v.SecretRef] {
				seen[v.SecretRef] = true
				refs = append(refs, v.SecretRef)
			}
		}
	}
	if onBeforeCommit != nil {
		if err := onBeforeCommit(ctx, refs); err != nil {
			return nil, false, err
		}
	}
	delete(m.creds[groupID], credID)
	return refs, exists, nil
}

func (m *memCredStore) ListSandboxGroupCredentialSecretRefs(_ context.Context, workspaceID, groupID string) ([]store.SandboxCredentialSecretRefEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.SandboxCredentialSecretRefEntry
	for gid, byCred := range m.creds {
		if groupID != "" && gid != groupID {
			continue
		}
		for cid, rec := range byCred {
			if rec.cred.WorkspaceID != workspaceID {
				continue
			}
			for _, v := range rec.versions {
				out = append(out, store.SandboxCredentialSecretRefEntry{
					SandboxGroupID: gid, CredentialID: cid, SecretRef: v.SecretRef,
				})
			}
		}
	}
	return out, nil
}

type roleAuthzChecker struct {
	roles map[string]string // subject -> "viewer" | "developer" | "admin"
}

func (c roleAuthzChecker) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	role := c.roles[strings.TrimPrefix(subject, "user:")]
	switch relation {
	case core.RelCanView:
		return role == "viewer" || role == "developer" || role == "admin", nil
	case core.RelCanCreate:
		return role == "developer" || role == "admin", nil
	case core.RelCanManage:
		return role == "admin", nil
	default:
		return false, nil
	}
}

type credWorkspaceResolver struct {
	members map[string][]string // subject -> workspaces
}

func (r credWorkspaceResolver) Tenant(_ context.Context, id core.Identity) (string, bool) {
	if ws := r.members[id.Subject]; len(ws) > 0 {
		return ws[0], true
	}
	return "", false
}

func (r credWorkspaceResolver) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	return slices.Contains(r.members[id.Subject], tenantID), nil
}

type credAuditSpy struct {
	events []core.AuditEvent
}

func (s *credAuditSpy) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

func TestGroupCredentialsSplitRBACAndLifecycle(t *testing.T) {
	ws := ids.New(ids.Workspace)
	otherWS := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	foreignGroupID := ids.New(ids.SandboxGroup)

	st := newMemCredStore(ws, groupID)
	st.groups[foreignGroupID] = store.SandboxGroup{ID: foreignGroupID, WorkspaceID: otherWS, Name: "Other", Region: "oregon", ConcurrencyLimit: 10}
	kv := newMemCredentialKV()
	audit := &credAuditSpy{}
	base := &core.Base{
		Authz: roleAuthzChecker{roles: map[string]string{
			"viewer-1": "viewer",
			"dev-1":    "developer",
			"admin-1":  "admin",
		}},
		Workspace: credWorkspaceResolver{members: map[string][]string{
			"viewer-1": {ws},
			"dev-1":    {ws},
			"admin-1":  {ws},
		}},
		Audit: audit,
	}
	svc := &Service{
		Base:            base,
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
	}

	ctxAs := func(sub string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: sub, Method: core.MethodSession, Human: true})
	}
	adminCtx := ctxAs("admin-1")
	devCtx := ctxAs("dev-1")
	viewerCtx := ctxAs("viewer-1")

	secretVal := "sk-live-super-secret-42"
	createReq := CreateGroupCredentialRequest{
		ID:        "openai",
		Domain:    "API.OpenAI.com",
		Value:     secretVal,
		Methods:   []string{"post"},
		Paths:     []string{"/v1/**"},
		Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
	}

	// Viewer cannot create (403). A Developer can (TestDeveloperCreatesCredentialButCannotReplaceOne).
	if _, err := svc.CreateGroupCredential(viewerCtx, groupID, createReq); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer create = %v, want ErrForbidden", err)
	}

	// Foreign group answers 404.
	if _, err := svc.CreateGroupCredential(adminCtx, foreignGroupID, createReq); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign group create = %v, want ErrNotFound", err)
	}

	// Admin creates credential.
	created, err := svc.CreateGroupCredential(adminCtx, groupID, createReq)
	if err != nil {
		t.Fatalf("admin create: %v", err)
	}
	if created.Domain != "api.openai.com" || !created.Enabled || created.Version.ID != 1 || !slices.Equal(created.Methods, []string{"POST"}) {
		t.Fatalf("unexpected created cred: %+v", created)
	}
	// Secret must never appear in marshaled response or audit events.
	rawResp, _ := json.Marshal(created)
	if strings.Contains(string(rawResp), secretVal) {
		t.Fatalf("create response leaked secret: %s", rawResp)
	}

	// Viewer can read list, get, versions.
	list, err := svc.ListGroupCredentials(viewerCtx, groupID)
	if err != nil || len(list) != 1 || list[0].ID != "openai" {
		t.Fatalf("viewer list = (%+v, %v)", list, err)
	}
	if _, err := svc.GetGroupCredential(viewerCtx, groupID, "openai"); err != nil {
		t.Fatalf("viewer get: %v", err)
	}
	if vers, err := svc.ListGroupCredentialVersions(viewerCtx, groupID, "openai"); err != nil || len(vers) != 1 {
		t.Fatalf("viewer versions = (%+v, %v)", vers, err)
	}

	// Developer CAN patch injection/methods/paths/enabled.
	emptyMethods := []string{}
	disabled := false
	patched, err := svc.UpdateGroupCredential(devCtx, groupID, "openai", UpdateGroupCredentialRequest{
		Enabled:   &disabled,
		Methods:   &emptyMethods,
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-API-Key"}, // template omitted -> defaults to ${SECRET}
	})
	if err != nil {
		t.Fatalf("developer patch non-admin fields: %v", err)
	}
	if patched.Version.ID != 2 || patched.Enabled || len(patched.Methods) != 0 || patched.Injection.Name != "X-API-Key" || patched.Injection.Template != "" {
		t.Fatalf("unexpected patched cred: %+v", patched)
	}

	// Developer trying to switch injection to basic when stored secret lacks username:password -> 400 without leaking secret.
	if _, err := svc.UpdateGroupCredential(devCtx, groupID, "openai", UpdateGroupCredentialRequest{
		Injection: &GroupCredentialInjection{Type: "basic"},
	}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), secretVal) {
		t.Fatalf("developer basic patch on non-colon secret = %v, want 400 without secret leak", err)
	}

	// Developer CANNOT patch domain or value (403).
	newDomain := "api.anthropic.com"
	if _, err := svc.UpdateGroupCredential(devCtx, groupID, "openai", UpdateGroupCredentialRequest{Domain: &newDomain}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer patch domain = %v, want ErrForbidden", err)
	}
	newSecret := "sk-new-secret"
	if _, err := svc.UpdateGroupCredential(devCtx, groupID, "openai", UpdateGroupCredentialRequest{Value: &newSecret}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer patch value = %v, want ErrForbidden", err)
	}

	// Developer CANNOT delete or restore (403).
	if err := svc.DeleteGroupCredential(devCtx, groupID, "openai"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer delete = %v, want ErrForbidden", err)
	}
	if _, err := svc.RestoreGroupCredential(devCtx, groupID, "openai", 1); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer restore = %v, want ErrForbidden", err)
	}

	// Admin patching same secret value STILL mints a new version (Render rule).
	sameSecret := secretVal
	v3, err := svc.UpdateGroupCredential(adminCtx, groupID, "openai", UpdateGroupCredentialRequest{Value: &sameSecret})
	if err != nil || v3.Version.ID != 3 {
		t.Fatalf("admin patch same value = (%+v, %v), want v3", v3, err)
	}

	// No-op patch without value returns current without minting a new version.
	noop, err := svc.UpdateGroupCredential(devCtx, groupID, "openai", UpdateGroupCredentialRequest{})
	if err != nil || noop.Version.ID != 3 {
		t.Fatalf("noop patch = (%+v, %v), want v3 unchanged", noop, err)
	}

	// Admin restores v1 -> v4 with restoredFromVersionId=1 and matching fingerprint.
	restored, err := svc.RestoreGroupCredential(adminCtx, groupID, "openai", 1)
	if err != nil {
		t.Fatalf("admin restore: %v", err)
	}
	if restored.Version.ID != 4 || restored.Version.RestoredFromVersionID == nil || *restored.Version.RestoredFromVersionID != 1 {
		t.Fatalf("restored = %+v, want v4 restoredFrom=1", restored.Version)
	}
	if restored.Version.Fingerprint != created.Version.Fingerprint {
		t.Fatalf("restored fp %s != v1 fp %s", restored.Version.Fingerprint, created.Version.Fingerprint)
	}

	// Admin deletes credential -> OpenBao secret purged; repeat delete succeeds idempotently.
	if err := svc.DeleteGroupCredential(adminCtx, groupID, "openai"); err != nil {
		t.Fatalf("admin delete: %v", err)
	}
	if kv.count() != 0 {
		t.Fatalf("after delete, OpenBao still holds %d entries", kv.count())
	}
	if err := svc.DeleteGroupCredential(adminCtx, groupID, "openai"); err != nil {
		t.Fatalf("repeat delete: %v", err)
	}

	// Audit events recorded for write verbs and denials, and contain zero secret values.
	auditJSON, _ := json.Marshal(audit.events)
	if strings.Contains(string(auditJSON), secretVal) || strings.Contains(string(auditJSON), newSecret) {
		t.Fatalf("audit trail leaked secret material: %s", auditJSON)
	}
	var allowedVerbs []string
	for _, ev := range audit.events {
		if ev.Outcome == core.AuditAllowed {
			allowedVerbs = append(allowedVerbs, ev.Verb)
		}
	}
	for _, want := range []string{"sandbox.CreateGroupCredential", "sandbox.UpdateGroupCredential", "sandbox.RestoreGroupCredential", "sandbox.DeleteGroupCredential"} {
		if !slices.Contains(allowedVerbs, want) {
			t.Errorf("missing audit verb %q in %v", want, allowedVerbs)
		}
	}
}

// TestDeveloperCreatesCredentialButCannotReplaceOne holds Render's create as
// its OpenAPI and CLI v2.46.1 have it since 2026-12-22 (w6/332): a Developer
// creates a credential, its secret included, and the version records them; a
// create on an id that exists answers 409 and leaves the stored secret alone,
// so replacing a secret or a domain, deleting and restoring stay Admin's.
func TestDeveloperCreatesCredentialButCannotReplaceOne(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	kv := newMemCredentialKV()
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"viewer-1": "viewer", "dev-1": "developer", "admin-1": "admin"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{"viewer-1": {ws}, "dev-1": {ws}, "admin-1": {ws}}},
			Audit:     &credAuditSpy{},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
	}
	as := func(sub string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: sub, Method: core.MethodSession, Human: true})
	}
	req := CreateGroupCredentialRequest{
		ID:        "openai",
		Domain:    "api.openai.com",
		Value:     "sk-developer-1",
		Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
	}

	if _, err := svc.CreateGroupCredential(as("viewer-1"), groupID, req); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer create = %v, want ErrForbidden", err)
	}
	created, err := svc.CreateGroupCredential(as("dev-1"), groupID, req)
	if err != nil {
		t.Fatalf("developer create: %v", err)
	}
	if created.Domain != "api.openai.com" || created.Version.ID != 1 || created.Version.UpdatedBy != "dev-1" {
		t.Fatalf("developer create = %+v, want version 1 by dev-1 on api.openai.com", created)
	}
	refs := slices.Collect(maps.Keys(kv.data))

	replace := req
	replace.Domain = "attacker.example.com"
	replace.Value = "sk-developer-2"
	for _, actor := range []string{"dev-1", "admin-1"} {
		var coded *core.CodedError
		if _, err := svc.CreateGroupCredential(as(actor), groupID, replace); !errors.As(err, &coded) || coded.Code != CodeSandboxCredentialExists {
			t.Fatalf("%s create on an existing id = %v, want %s", actor, err, CodeSandboxCredentialExists)
		}
	}
	got, err := svc.GetGroupCredential(as("viewer-1"), groupID, "openai")
	if err != nil || got.Domain != "api.openai.com" || got.Version.ID != 1 {
		t.Fatalf("credential after refused creates = (%+v, %v), want version 1 on api.openai.com", got, err)
	}
	if after := slices.Collect(maps.Keys(kv.data)); !slices.Equal(slices.Sorted(slices.Values(after)), slices.Sorted(slices.Values(refs))) {
		t.Fatalf("refused creates changed the stored secrets: %v -> %v", refs, after)
	}

	newValue, newDomain := "sk-developer-3", "api.example.com"
	for name, call := range map[string]func() error{
		"update value": func() error {
			_, err := svc.UpdateGroupCredential(as("dev-1"), groupID, "openai", UpdateGroupCredentialRequest{Value: &newValue})
			return err
		},
		"update domain": func() error {
			_, err := svc.UpdateGroupCredential(as("dev-1"), groupID, "openai", UpdateGroupCredentialRequest{Domain: &newDomain})
			return err
		},
		"delete":  func() error { return svc.DeleteGroupCredential(as("dev-1"), groupID, "openai") },
		"restore": func() error { _, err := svc.RestoreGroupCredential(as("dev-1"), groupID, "openai", 1); return err },
	} {
		if err := call(); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("developer %s = %v, want ErrForbidden", name, err)
		}
	}
}

func TestCreateCredentialRollbackCleansOpenBaoOnDBCommitFailure(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	st.failOnCommit = errors.New("simulated commit abort")
	kv := newMemCredentialKV()
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"admin-1": "admin"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}}},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true})
	_, err := svc.CreateGroupCredential(ctx, groupID, CreateGroupCredentialRequest{
		ID:        "will-fail",
		Domain:    "api.example.com",
		Value:     "ephemeral-secret",
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Key"},
	})
	if err == nil {
		t.Fatal("expected commit failure, got nil")
	}
	if kv.count() != 0 {
		t.Fatalf("failed DB commit left %d orphaned OpenBao secret(s)", kv.count())
	}
}

func TestCredentialRESTStatusCodesAndContentionHeaders(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	kv := newMemCredentialKV()
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"admin-1": "admin"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}}},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	req := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true}))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	// Empty list -> 200 [].
	w := req(http.MethodGet, "/v1/sandbox-groups/"+groupID+"/credentials", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("empty list = %d %q, want 200 []", w.Code, w.Body.String())
	}

	// Create -> 201.
	w = req(http.MethodPost, "/v1/sandbox-groups/"+groupID+"/credentials",
		`{"id":"k1","domain":"api.example.com","value":"s1","injection":{"type":"header","name":"X-Key"}}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", w.Code, w.Body.String())
	}

	// Unknown JSON field rejected strictly (400).
	w = req(http.MethodPost, "/v1/sandbox-groups/"+groupID+"/credentials",
		`{"id":"k2","domain":"api.example.com","value":"s1","injection":{"type":"header","name":"X-Key"},"bogus":1}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d, want 400", w.Code)
	}

	// Contention -> 429 with Retry-After.
	st.busyErr = true
	w = req(http.MethodPatch, "/v1/sandbox-groups/"+groupID+"/credentials/k1", `{"enabled":false}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("contention = %d Retry-After=%q body=%s, want 429 with Retry-After", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
	st.busyErr = false

	// Delete -> 202 Accepted with empty body (and idempotent repeat -> 202).
	w = req(http.MethodDelete, "/v1/sandbox-groups/"+groupID+"/credentials/k1", "")
	if w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Fatalf("delete = %d %q, want 202 empty", w.Code, w.Body.String())
	}
	w = req(http.MethodDelete, "/v1/sandbox-groups/"+groupID+"/credentials/k1", "")
	if w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Fatalf("repeat delete = %d %q, want 202 empty", w.Code, w.Body.String())
	}
}

type failingAfterKeyCreators struct {
	creators     map[string]string
	unattributed map[string]bool
	failAfter    int // fail once calls > failAfter when failErr != nil
	calls        int
	failErr      error
}

func (f *failingAfterKeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	f.calls++
	if f.failErr != nil && f.calls > f.failAfter {
		return "", false, f.failErr
	}
	if creator, ok := f.creators[clientID]; ok {
		return creator, true, nil
	}
	if f.unattributed[clientID] {
		return "", true, nil
	}
	return "", false, nil
}

func TestGroupCredentialsAPIKeyActorAttributionAcrossSurfaces(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)

	const (
		adminSub   = "11111111-1111-4111-8111-111111111111"
		devSub     = "22222222-2222-4222-8222-222222222222"
		adminKeyID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		devKeyID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		adminOwnID = "own-cph1rs3idesc73a2b2mg"
		devOwnID   = "own-cph1rs3idesc73a2b2mh"
	)
	adminPubID := ids.UserPublicID(adminOwnID)
	devPubID := ids.UserPublicID(devOwnID)

	st := newMemCredStore(ws, groupID)
	kv := newMemCredentialKV()
	audit := &credAuditSpy{}
	creators := &failingAfterKeyCreators{
		creators: map[string]string{
			adminKeyID: adminSub,
			devKeyID:   devSub,
		},
	}
	base := &core.Base{
		Authz: roleAuthzChecker{roles: map[string]string{
			adminSub:   "admin",
			devSub:     "developer",
			adminKeyID: "admin",
			devKeyID:   "developer",
		}},
		Workspace: credWorkspaceResolver{members: map[string][]string{
			adminSub:   {ws},
			devSub:     {ws},
			adminKeyID: {ws},
			devKeyID:   {ws},
		}},
		KeyCreators: creators,
		Audit:       audit,
	}
	svc := &Service{
		Base:            base,
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
		UserIDs: fakeUserIDs{
			adminSub: adminOwnID,
			devSub:   devOwnID,
		},
	}

	humanCtx := func(sub string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: sub, Method: core.MethodSession, Human: true,
		})
	}
	keyCtx := func(clientID string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: clientID, ClientID: clientID, Method: core.MethodOAuth2,
		})
	}

	// 1. Human session creates cred-human -> v1 updatedBy is admin's public usr- ID.
	humanCred, err := svc.CreateGroupCredential(humanCtx(adminSub), groupID, CreateGroupCredentialRequest{
		ID:        "cred-human",
		Domain:    "api.example.com",
		Value:     "secret-human-v1",
		Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
	})
	if err != nil {
		t.Fatalf("human create: %v", err)
	}
	if humanCred.Version.UpdatedBy != adminPubID {
		t.Fatalf("human create updatedBy = %q, want %q", humanCred.Version.UpdatedBy, adminPubID)
	}

	// 2. Attributed API key creates cred-key -> stores human creator subject and emits same usr- ID.
	keyCred, err := svc.CreateGroupCredential(keyCtx(adminKeyID), groupID, CreateGroupCredentialRequest{
		ID:        "cred-key",
		Domain:    "api.example.com",
		Value:     "secret-key-v1",
		Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
	})
	if err != nil {
		t.Fatalf("key create: %v", err)
	}
	if keyCred.Version.UpdatedBy != adminPubID {
		t.Fatalf("key create updatedBy = %q, want %q (same as human session)", keyCred.Version.UpdatedBy, adminPubID)
	}
	if keyCred.Version.UpdatedBy != humanCred.Version.UpdatedBy {
		t.Fatalf("key updatedBy %q != human updatedBy %q", keyCred.Version.UpdatedBy, humanCred.Version.UpdatedBy)
	}
	rawStored, err := st.GetSandboxGroupCredential(context.Background(), ws, groupID, "cred-key")
	if err != nil {
		t.Fatalf("raw stored cred: %v", err)
	}
	if rawStored.CurrentVersion.UpdatedBy != adminSub {
		t.Fatalf("stored updated_by = %q, want creator subject %q (not key UUID %q)", rawStored.CurrentVersion.UpdatedBy, adminSub, adminKeyID)
	}

	// 3. Developer's attributed API key updates cred-key -> v2 stores devSub and emits devPubID.
	disabled := false
	updated, err := svc.UpdateGroupCredential(keyCtx(devKeyID), groupID, "cred-key", UpdateGroupCredentialRequest{
		Enabled: &disabled,
	})
	if err != nil {
		t.Fatalf("dev key update: %v", err)
	}
	if updated.Version.ID != 2 || updated.Version.UpdatedBy != devPubID {
		t.Fatalf("dev key update version = %+v, want v2 updatedBy=%q", updated.Version, devPubID)
	}

	// 4. Admin's attributed API key restores v1 -> v3 stores adminSub and emits adminPubID.
	restored, err := svc.RestoreGroupCredential(keyCtx(adminKeyID), groupID, "cred-key", 1)
	if err != nil {
		t.Fatalf("admin key restore: %v", err)
	}
	if restored.Version.ID != 3 || restored.Version.UpdatedBy != adminPubID {
		t.Fatalf("admin key restore version = %+v, want v3 updatedBy=%q", restored.Version, adminPubID)
	}

	// 5. Verify raw stored version rows all hold human creator subjects, never Hydra client UUIDs.
	rawVers, err := st.ListSandboxGroupCredentialVersions(context.Background(), ws, groupID, "cred-key")
	if err != nil {
		t.Fatalf("raw versions: %v", err)
	}
	wantStored := []string{adminSub, devSub, adminSub} // newest first: v3, v2, v1
	if len(rawVers) != len(wantStored) {
		t.Fatalf("raw versions len = %d, want %d", len(rawVers), len(wantStored))
	}
	for i, want := range wantStored {
		if rawVers[i].UpdatedBy != want {
			t.Errorf("raw version[%d] (v%d) updated_by = %q, want %q", i, rawVers[i].ID, rawVers[i].UpdatedBy, want)
		}
	}

	// 6. Verify REST, GraphQL, and MCP all return the exact usr-… IDs and never the raw Hydra UUID.
	wantPub := []string{adminPubID, devPubID, adminPubID}

	// REST GET credential & versions.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restGet := func(path string) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r = r.WithContext(keyCtx(adminKeyID))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("REST GET %s = %d %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), adminKeyID) || strings.Contains(w.Body.String(), devKeyID) {
			t.Fatalf("REST GET %s leaked raw API key UUID: %s", path, w.Body.String())
		}
		return w.Body.String()
	}
	var restCred GroupCredential
	if err := json.Unmarshal([]byte(restGet("/v1/sandbox-groups/"+groupID+"/credentials/cred-key")), &restCred); err != nil {
		t.Fatal(err)
	}
	if restCred.Version.UpdatedBy != adminPubID {
		t.Fatalf("REST get updatedBy = %q, want %q", restCred.Version.UpdatedBy, adminPubID)
	}
	var restVers []GroupCredentialVersion
	if err := json.Unmarshal([]byte(restGet("/v1/sandbox-groups/"+groupID+"/credentials/cred-key/versions")), &restVers); err != nil {
		t.Fatal(err)
	}
	for i, want := range wantPub {
		if restVers[i].UpdatedBy != want {
			t.Errorf("REST versions[%d].updatedBy = %q, want %q", i, restVers[i].UpdatedBy, want)
		}
	}

	// GraphQL sandboxGroupCredential & sandboxGroupCredentialVersions.
	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema: gqlSchema,
		RequestString: `query($g: String!, $id: String!) {
			cred: sandboxGroupCredential(sandboxGroupId: $g, id: $id) { id version { id updatedBy } }
			vers: sandboxGroupCredentialVersions(sandboxGroupId: $g, id: $id) { id updatedBy }
		}`,
		VariableValues: map[string]any{"g": groupID, "id": "cred-key"},
		Context:        keyCtx(adminKeyID),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL query errors: %v", gqlRes.Errors)
	}
	gqlBytes, _ := json.Marshal(gqlRes.Data)
	if strings.Contains(string(gqlBytes), adminKeyID) || strings.Contains(string(gqlBytes), devKeyID) {
		t.Fatalf("GraphQL response leaked raw API key UUID: %s", gqlBytes)
	}
	var gqlParsed struct {
		Cred struct {
			Version struct {
				UpdatedBy string `json:"updatedBy"`
			} `json:"version"`
		} `json:"cred"`
		Vers []struct {
			UpdatedBy string `json:"updatedBy"`
		} `json:"vers"`
	}
	if err := json.Unmarshal(gqlBytes, &gqlParsed); err != nil {
		t.Fatal(err)
	}
	if gqlParsed.Cred.Version.UpdatedBy != adminPubID {
		t.Fatalf("GraphQL cred updatedBy = %q, want %q", gqlParsed.Cred.Version.UpdatedBy, adminPubID)
	}
	for i, want := range wantPub {
		if gqlParsed.Vers[i].UpdatedBy != want {
			t.Errorf("GraphQL versions[%d].updatedBy = %q, want %q", i, gqlParsed.Vers[i].UpdatedBy, want)
		}
	}

	// MCP get_sandbox_group_credential, list_sandbox_group_credentials, list_sandbox_group_credential_versions.
	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "bex-test", Version: "0"}, nil)
	mcpSrv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			return next(keyCtx(adminKeyID), method, req)
		}
	})
	svc.RegisterMCP(mcpSrv)
	stT, ctT := mcp.NewInMemoryTransports()
	if _, err := mcpSrv.Connect(context.Background(), stT, nil); err != nil {
		t.Fatal(err)
	}
	mcpClient, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), ctT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mcpClient.Close() })

	mcpCallText := func(tool string, args map[string]any) string {
		t.Helper()
		res, err := mcpClient.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		if res.IsError {
			t.Fatalf("MCP %s error: %+v", tool, res.Content)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if strings.Contains(text, adminKeyID) || strings.Contains(text, devKeyID) {
			t.Fatalf("MCP %s leaked raw API key UUID: %s", tool, text)
		}
		return text
	}
	var mcpCred GroupCredential
	if err := json.Unmarshal([]byte(mcpCallText("get_sandbox_group_credential", map[string]any{
		"sandboxGroupId": groupID, "credentialId": "cred-key",
	})), &mcpCred); err != nil {
		t.Fatal(err)
	}
	if mcpCred.Version.UpdatedBy != adminPubID {
		t.Fatalf("MCP get updatedBy = %q, want %q", mcpCred.Version.UpdatedBy, adminPubID)
	}
	var mcpVers listGroupCredentialVersionsResult
	if err := json.Unmarshal([]byte(mcpCallText("list_sandbox_group_credential_versions", map[string]any{
		"sandboxGroupId": groupID, "credentialId": "cred-key",
	})), &mcpVers); err != nil {
		t.Fatal(err)
	}
	for i, want := range wantPub {
		if mcpVers.Versions[i].UpdatedBy != want {
			t.Errorf("MCP versions[%d].updatedBy = %q, want %q", i, mcpVers.Versions[i].UpdatedBy, want)
		}
	}

	// 7. Audit events still record the calling API key identity from ctx.
	var keyAuditVerbs []string
	for _, ev := range audit.events {
		if ev.Outcome == core.AuditAllowed && (ev.Caller == adminKeyID || ev.Caller == devKeyID) {
			keyAuditVerbs = append(keyAuditVerbs, ev.Verb+":"+ev.Caller)
		}
	}
	for _, want := range []string{
		"sandbox.CreateGroupCredential:" + adminKeyID,
		"sandbox.UpdateGroupCredential:" + devKeyID,
		"sandbox.RestoreGroupCredential:" + adminKeyID,
	} {
		if !slices.Contains(keyAuditVerbs, want) {
			t.Errorf("audit missing key caller entry %q in %v", want, keyAuditVerbs)
		}
	}
}

func TestGroupCredentialsKeyCreatorLookupFailureFailsClosed(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)

	const (
		adminSub   = "11111111-1111-4111-8111-111111111111"
		adminKeyID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	)

	newSvc := func(creators core.KeyCreatorResolver) (*Service, *memCredStore, *memCredentialKV) {
		st := newMemCredStore(ws, groupID)
		kv := newMemCredentialKV()
		base := &core.Base{
			Authz: roleAuthzChecker{roles: map[string]string{
				adminSub:   "admin",
				adminKeyID: "admin",
			}},
			Workspace: credWorkspaceResolver{members: map[string][]string{
				adminSub:   {ws},
				adminKeyID: {ws},
			}},
			KeyCreators: creators,
		}
		return &Service{
			Base:            base,
			Groups:          st,
			Credentials:     st,
			CredentialVault: NewCredentialVault(kv),
		}, st, kv
	}

	keyCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: adminKeyID, ClientID: adminKeyID, Method: core.MethodOAuth2,
	})
	humanCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: adminSub, Method: core.MethodSession, Human: true,
	})

	// Create: KeyCreators fails after Authorize's keyCeiling check (call 2 fails) ->
	// credentialActorSubject must fail closed with ErrAuthzUnavailable without
	// writing to OpenBao or Postgres.
	t.Run("create fails closed on KeyCreators error", func(t *testing.T) {
		// Authorize's keyCeiling calls APIKeyCreator twice (key->creator, then creator->!isKey),
		// so failing on call > 2 hits credentialActorSubject specifically.
		creators := &failingAfterKeyCreators{
			creators:  map[string]string{adminKeyID: adminSub},
			failAfter: 2,
			failErr:   errors.New("hydra unavailable"),
		}
		svc, st, kv := newSvc(creators)
		_, err := svc.CreateGroupCredential(keyCtx, groupID, CreateGroupCredentialRequest{
			ID:        "fail-create",
			Domain:    "api.example.com",
			Value:     "secret-1",
			Injection: &GroupCredentialInjection{Type: "header", Name: "X-Key"},
		})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("create err = %v, want ErrAuthzUnavailable", err)
		}
		if kv.count() != 0 {
			t.Fatalf("failed create wrote %d OpenBao entries, want 0", kv.count())
		}
		if creds, _ := st.ListSandboxGroupCredentials(context.Background(), ws, groupID); len(creds) != 0 {
			t.Fatalf("failed create stored %d credentials, want 0", len(creds))
		}
	})

	// Update & Restore: seed credential with human session, then fail on credentialActorSubject.
	t.Run("update and restore fail closed on KeyCreators error", func(t *testing.T) {
		creators := &failingAfterKeyCreators{
			creators: map[string]string{adminKeyID: adminSub},
		}
		svc, st, _ := newSvc(creators)
		if _, err := svc.CreateGroupCredential(humanCtx, groupID, CreateGroupCredentialRequest{
			ID:        "seed-cred",
			Domain:    "api.example.com",
			Value:     "secret-1",
			Injection: &GroupCredentialInjection{Type: "header", Name: "X-Key"},
		}); err != nil {
			t.Fatalf("seed create: %v", err)
		}

		// Fail on call 3 (after Authorize's 2 keyCeiling calls) during Update.
		creators.calls = 0
		creators.failAfter = 2
		creators.failErr = errors.New("hydra unavailable")
		disabled := false
		if _, err := svc.UpdateGroupCredential(keyCtx, groupID, "seed-cred", UpdateGroupCredentialRequest{
			Enabled: &disabled,
		}); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("update err = %v, want ErrAuthzUnavailable", err)
		}

		// Fail on call 3 during Restore.
		creators.calls = 0
		if _, err := svc.RestoreGroupCredential(keyCtx, groupID, "seed-cred", 1); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("restore err = %v, want ErrAuthzUnavailable", err)
		}

		// Only the original v1 should exist; neither failed call wrote a version.
		vers, err := st.ListSandboxGroupCredentialVersions(context.Background(), ws, groupID, "seed-cred")
		if err != nil || len(vers) != 1 {
			t.Fatalf("versions after failed update+restore = (%d, %v), want 1", len(vers), err)
		}
	})
}

func TestGroupCredentialsLegacyKeyUUIDResolutionOnRead(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)

	const (
		adminSub        = "11111111-1111-4111-8111-111111111111"
		liveKeyUUID     = "33333333-3333-4333-8333-333333333333"
		unattribKeyUUID = "44444444-4444-4444-8444-444444444444"
		revokedKeyUUID  = "55555555-5555-4555-8555-555555555555"
		adminOwnID      = "own-cph1rs3idesc73a2b2mg"
	)
	adminPubID := ids.UserPublicID(adminOwnID)

	st := newMemCredStore(ws, groupID)
	now := time.Now().UTC()
	cfg := store.CanonicalSandboxCredentialConfig(store.SandboxCredentialConfig{
		Domain:    "api.example.com",
		Enabled:   true,
		Injection: store.SandboxCredentialInjection{Type: "header", Name: "X-Key"},
	})
	v1 := store.SandboxCredentialVersion{ID: 1, UpdatedAt: now, UpdatedBy: liveKeyUUID, Fingerprint: strings.Repeat("a", 64), SecretRef: strings.Repeat("a", 64), Config: cfg}
	v2 := store.SandboxCredentialVersion{ID: 2, UpdatedAt: now, UpdatedBy: unattribKeyUUID, Fingerprint: strings.Repeat("b", 64), SecretRef: strings.Repeat("b", 64), Config: cfg}
	v3 := store.SandboxCredentialVersion{ID: 3, UpdatedAt: now, UpdatedBy: revokedKeyUUID, Fingerprint: strings.Repeat("c", 64), SecretRef: strings.Repeat("c", 64), Config: cfg}
	v4 := store.SandboxCredentialVersion{ID: 4, UpdatedAt: now, UpdatedBy: adminSub, Fingerprint: strings.Repeat("d", 64), SecretRef: strings.Repeat("d", 64), Config: cfg}
	st.creds[groupID]["legacy-cred"] = &memCredRecord{
		cred: store.SandboxCredential{
			WorkspaceID: ws, SandboxGroupID: groupID, ID: "legacy-cred",
			Config: cfg, CurrentVersion: v1, CurrentSecretRef: v1.SecretRef,
			CreatedAt: now, UpdatedAt: now,
		},
		nextVersion: 5,
		versions:    []store.SandboxCredentialVersion{v1, v2, v3, v4},
	}

	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{adminSub: "admin"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{adminSub: {ws}}},
			KeyCreators: &failingAfterKeyCreators{
				creators:     map[string]string{liveKeyUUID: adminSub},
				unattributed: map[string]bool{unattribKeyUUID: true},
			},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(newMemCredentialKV()),
		UserIDs:         fakeUserIDs{adminSub: adminOwnID},
	}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: adminSub, Method: core.MethodSession, Human: true})

	// Current version (v1, live legacy key UUID) resolves to creator's usr-… ID.
	got, err := svc.GetGroupCredential(ctx, groupID, "legacy-cred")
	if err != nil {
		t.Fatalf("GetGroupCredential: %v", err)
	}
	if got.Version.UpdatedBy != adminPubID {
		t.Fatalf("current legacy version updatedBy = %q, want %q", got.Version.UpdatedBy, adminPubID)
	}

	// All 4 versions (newest first: v4 human, v3 revoked key, v2 unattributed key, v1 live legacy key).
	vers, err := svc.ListGroupCredentialVersions(ctx, groupID, "legacy-cred")
	if err != nil {
		t.Fatalf("ListGroupCredentialVersions: %v", err)
	}
	wantByID := map[int64]string{
		4: adminPubID,
		3: "unknown",
		2: "unknown",
		1: adminPubID,
	}
	for _, v := range vers {
		if want := wantByID[v.ID]; v.UpdatedBy != want {
			t.Errorf("version %d updatedBy = %q, want %q", v.ID, v.UpdatedBy, want)
		}
		for _, leaked := range []string{liveKeyUUID, unattribKeyUUID, revokedKeyUUID, adminSub} {
			if v.UpdatedBy == leaked {
				t.Errorf("version %d leaked raw UUID %q", v.ID, leaked)
			}
		}
	}
}

func TestNormalizeCredentialDomainRejectsNonCanonicalIPv4AndAllowsPublicTLDs(t *testing.T) {
	for _, bad := range []string{
		"127.0.0.0x1",
		"169.254.169.0xfe",
		"0177.0.0.0x1",
		"127.1",
		"127.0.1",
		"0x7f000001",
		"0177.0.0.1",
		"0x7f.0.0.1",
		"0x7f.0x0.0x0.0x1",
		"2130706433",
		"a.0x1",
		"a.1234",
		"example.xn--",
		"example.xn--1",
		"example.xn---a",
		"example.x",
	} {
		if got, err := NormalizeCredentialDomain(bad); err == nil {
			t.Errorf("NormalizeCredentialDomain(%q) = %q, want 400", bad, got)
		}
	}
	for _, good := range []string{
		"api.openai.com",
		"api.github.com",
		"123.example.com",
		"0x1.example.com",
		"example.xn--p1ai",
		"sub.xn--p1ai",
	} {
		if got, err := NormalizeCredentialDomain(good); err != nil || got != good {
			t.Errorf("NormalizeCredentialDomain(%q) = (%q, %v), want (%q, nil)", good, got, err, good)
		}
	}
}

func TestUpdateGroupCredentialTemplateCanonicalNoOp(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	kv := newMemCredentialKV()
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"admin-1": "admin", "dev-1": "developer"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}, "dev-1": {ws}}},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(kv),
	}
	adminCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true})
	devCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "dev-1", Method: core.MethodSession, Human: true})

	// 1. Created with omitted template (""); updating with template="${SECRET}" is a no-op.
	c1, err := svc.CreateGroupCredential(adminCtx, groupID, CreateGroupCredentialRequest{
		ID:        "omitted-tpl",
		Domain:    "api.example.com",
		Value:     "secret-alpha",
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key"},
	})
	if err != nil {
		t.Fatalf("create omitted-tpl: %v", err)
	}
	noop1, err := svc.UpdateGroupCredential(devCtx, groupID, "omitted-tpl", UpdateGroupCredentialRequest{
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key", Template: "${SECRET}"},
	})
	if err != nil {
		t.Fatalf("update omitted -> ${SECRET}: %v", err)
	}
	if noop1.Version.ID != 1 || !noop1.Version.UpdatedAt.Equal(c1.Version.UpdatedAt) || noop1.Injection.Template != "" {
		t.Fatalf("omitted -> ${SECRET} = %+v, want unchanged v1 with omitted template", noop1)
	}
	if vers, err := svc.ListGroupCredentialVersions(adminCtx, groupID, "omitted-tpl"); err != nil || len(vers) != 1 {
		t.Fatalf("versions after omitted -> ${SECRET} = (%d, %v), want 1", len(vers), err)
	}

	// 2. Reverse: created with template="${SECRET}"; updating with omitted template ("") is a no-op.
	c2, err := svc.CreateGroupCredential(adminCtx, groupID, CreateGroupCredentialRequest{
		ID:        "explicit-tpl",
		Domain:    "api.example.com",
		Value:     "secret-beta",
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key", Template: "${SECRET}"},
	})
	if err != nil {
		t.Fatalf("create explicit-tpl: %v", err)
	}
	noop2, err := svc.UpdateGroupCredential(devCtx, groupID, "explicit-tpl", UpdateGroupCredentialRequest{
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key"},
	})
	if err != nil {
		t.Fatalf("update ${SECRET} -> omitted: %v", err)
	}
	if noop2.Version.ID != 1 || !noop2.Version.UpdatedAt.Equal(c2.Version.UpdatedAt) || noop2.Injection.Template != "${SECRET}" {
		t.Fatalf("${SECRET} -> omitted = %+v, want unchanged v1 with ${SECRET}", noop2)
	}

	// 3. Control: changing template to "Bearer ${SECRET}" mints v2 with a distinct fingerprint.
	v2, err := svc.UpdateGroupCredential(devCtx, groupID, "omitted-tpl", UpdateGroupCredentialRequest{
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key", Template: "Bearer ${SECRET}"},
	})
	if err != nil || v2.Version.ID != 2 || v2.Version.Fingerprint == c1.Version.Fingerprint {
		t.Fatalf("update to Bearer template = (%+v, %v), want v2 with new fingerprint", v2, err)
	}

	// 4. Render OpenAPI rule: explicit req.Value != nil STILL creates a new version even with same value & equivalent template.
	sameVal := "secret-beta"
	v2Explicit, err := svc.UpdateGroupCredential(adminCtx, groupID, "explicit-tpl", UpdateGroupCredentialRequest{
		Value:     &sameVal,
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Api-Key"},
	})
	if err != nil || v2Explicit.Version.ID != 2 {
		t.Fatalf("update with explicit value = (%+v, %v), want v2 per Render OpenAPI", v2Explicit, err)
	}
}

func TestCredentialMutationsCheckExistenceBeforeValidation(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	svc := &Service{
		Base: &core.Base{
			Authz:     roleAuthzChecker{roles: map[string]string{"admin-1": "admin", "dev-1": "developer"}},
			Workspace: credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}, "dev-1": {ws}}},
		},
		Groups:          st,
		Credentials:     st,
		CredentialVault: NewCredentialVault(newMemCredentialKV()),
	}
	adminCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true})
	devCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "dev-1", Method: core.MethodSession, Human: true})

	badDomain := "http://bad"
	badValue := "bad\x00nul"
	badMethods := []string{"BOGUS"}
	badPaths := []string{"relative/path"}
	for name, req := range map[string]UpdateGroupCredentialRequest{
		"bad domain":    {Domain: &badDomain},
		"bad value":     {Value: &badValue},
		"bad methods":   {Methods: &badMethods},
		"bad paths":     {Paths: &badPaths},
		"bad injection": {Injection: &GroupCredentialInjection{Type: "basic", Name: "Forbidden"}},
	} {
		_, err := svc.UpdateGroupCredential(adminCtx, groupID, "missing-cred", req)
		if !errors.Is(err, core.ErrNotFound) || !hasCode(err, CodeSandboxCredentialNotFound) {
			t.Errorf("UpdateGroupCredential(missing, %s) = %v, want 404 %s", name, err, CodeSandboxCredentialNotFound)
		}
	}

	// Split RBAC still runs before existence: Developer setting domain/value on missing cred -> 403.
	if _, err := svc.UpdateGroupCredential(devCtx, groupID, "missing-cred", UpdateGroupCredentialRequest{Domain: &badDomain}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Developer UpdateGroupCredential(missing, bad domain) = %v, want 403", err)
	}
	if _, err := svc.UpdateGroupCredential(devCtx, groupID, "missing-cred", UpdateGroupCredentialRequest{Value: &badValue}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Developer UpdateGroupCredential(missing, bad value) = %v, want 403", err)
	}

	// RestoreGroupCredential checks cred existence before versionId < 1, keeping RBAC first.
	for _, vid := range []int64{0, -3} {
		if _, err := svc.RestoreGroupCredential(adminCtx, groupID, "missing-cred", vid); !errors.Is(err, core.ErrNotFound) || !hasCode(err, CodeSandboxCredentialNotFound) {
			t.Errorf("RestoreGroupCredential(missing, %d) = %v, want 404 %s", vid, err, CodeSandboxCredentialNotFound)
		}
	}
	if _, err := svc.RestoreGroupCredential(devCtx, groupID, "missing-cred", 0); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Developer RestoreGroupCredential(missing, 0) = %v, want 403", err)
	}

	// Existing credential with versionId < 1 still answers 400 SANDBOX_CREDENTIAL_INVALID.
	if _, err := svc.CreateGroupCredential(adminCtx, groupID, CreateGroupCredentialRequest{
		ID: "real-cred", Domain: "api.example.com", Value: "secret-1",
		Injection: &GroupCredentialInjection{Type: "header", Name: "X-Key"},
	}); err != nil {
		t.Fatalf("create real-cred: %v", err)
	}
	if _, err := svc.RestoreGroupCredential(adminCtx, groupID, "real-cred", 0); !errors.Is(err, core.ErrBadRequest) || !hasCode(err, CodeSandboxCredentialInvalid) {
		t.Errorf("RestoreGroupCredential(real-cred, 0) = %v, want 400 %s", err, CodeSandboxCredentialInvalid)
	}
}
