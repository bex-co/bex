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
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// memSharedFilesystems is SharedFilesystemStore over a slice, keyed as the
// table's unique key is (workspace, name).
type memSharedFilesystems struct {
	mu     sync.Mutex
	rows   []store.SharedFilesystem
	writes int
}

func (m *memSharedFilesystems) EnsureSharedFilesystem(_ context.Context, workspaceID, region, name string) (store.SharedFilesystem, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	for _, fs := range m.rows {
		if fs.WorkspaceID == workspaceID && fs.Name == name {
			return fs, false, nil
		}
	}
	fs := store.SharedFilesystem{ID: ids.New(ids.SharedFilesystem), WorkspaceID: workspaceID, Name: name, Region: region, CreatedAt: time.Now().UTC()}
	m.rows = append(m.rows, fs)
	return fs, true, nil
}

func (m *memSharedFilesystems) SharedFilesystems(_ context.Context, workspaceID string) ([]store.SharedFilesystem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []store.SharedFilesystem{}
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].WorkspaceID == workspaceID {
			out = append(out, m.rows[i])
		}
	}
	return out, nil
}

func (m *memSharedFilesystems) writeCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.writes
}

// sharedFilesystemFixture is the sandbox REST mux of a Service whose caller
// id-a belongs to tea-a only, over a runtime that fails the test when asked
// (no shared-filesystem route reads a sandbox), with its audit rows recorded.
type sharedFilesystemFixture struct {
	svc   *Service
	store *memSharedFilesystems
	audit *executionAuditRows
	mux   *http.ServeMux
}

func newSharedFilesystemFixture(t *testing.T) *sharedFilesystemFixture {
	t.Helper()
	f := &sharedFilesystemFixture{svc: refusingUpstream(t), store: &memSharedFilesystems{}, audit: &executionAuditRows{}}
	f.svc.SharedFilesystems = f.store
	f.svc.Audit = f.audit
	f.mux = http.NewServeMux()
	f.svc.RegisterREST(f.mux)
	return f
}

func (f *sharedFilesystemFixture) serve(method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(callerCtx()))
	return rec
}

func (f *sharedFilesystemFixture) create(owner, name string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"ownerId": owner, "name": name})
	return f.serve(http.MethodPost, "/v1/shared-filesystems", string(body))
}

// errorBody is a refusal in Render's error shape.
func errorBody(t *testing.T, rec *httptest.ResponseRecorder) (id, code, message string) {
	t.Helper()
	var got struct {
		ID      string `json:"id"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %s is not Render's error shape: %v", rec.Body, err)
	}
	return got.ID, got.Code, got.Message
}

var renderSharedFilesystemID = regexp.MustCompile(`^sfs-[0-9a-v]{20}$`)

// The pinned CLI's create answers 201 with Render's SharedFilesystem: an sfs-
// id, the workspace as ownerId, the name, the region every sandbox of the
// workspace reads, and createdAt. The same create again answers 200 with the
// same filesystem and changes nothing, and the list is a plain array (no
// cursor envelope) holding it. Another name is another filesystem, listed
// newest first.
func TestSharedFilesystemCreateIsIdempotentAndListed(t *testing.T) {
	f := newSharedFilesystemFixture(t)

	first := f.create("tea-a", "agent-data")
	if first.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", first.Code, first.Body)
	}
	var created SharedFilesystem
	if err := json.Unmarshal(first.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !renderSharedFilesystemID.MatchString(created.ID) || created.OwnerID != "tea-a" || created.Name != "agent-data" ||
		created.Region != f.svc.region() || created.Region != "oregon" || created.CreatedAt.IsZero() {
		t.Fatalf("created %+v, want an sfs- id in tea-a, named agent-data, in oregon, with createdAt", created)
	}

	again := f.create("tea-a", "agent-data")
	if again.Code != http.StatusOK {
		t.Fatalf("the same create again = %d %s, want 200", again.Code, again.Body)
	}
	if strings.TrimSpace(again.Body.String()) != strings.TrimSpace(first.Body.String()) {
		t.Fatalf("the same create again = %s, want the first %s unchanged", again.Body, first.Body)
	}

	if other := f.create("tea-a", "scratch"); other.Code != http.StatusCreated {
		t.Fatalf("another name = %d %s, want 201", other.Code, other.Body)
	}
	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	var listed []SharedFilesystem
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil || list.Code != http.StatusOK {
		t.Fatalf("list = %d %s, want 200 and a plain array", list.Code, list.Body)
	}
	if len(listed) != 2 || listed[0].Name != "scratch" || listed[1] != created {
		t.Fatalf("list = %+v, want scratch, then %+v", listed, created)
	}
}

// A workspace with none lists an empty array, never null.
func TestSharedFilesystemListOfNoneIsAnEmptyArray(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	if list.Code != http.StatusOK || strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("list = %d %s, want 200 []", list.Code, list.Body)
	}
}

// A name outside Render's rule (1-63 lowercase letters, digits or hyphens,
// starting and ending with a letter or digit) is a 400 in Render's error
// shape naming the field, and nothing is written. The rule's edges pass.
func TestSharedFilesystemNameFollowsRendersRule(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	for _, name := range []string{
		"", "Data", "-data", "data-", "da_ta", "da ta", " data", "data.v1", "dätä",
		strings.Repeat("a", 64), "data\n", "data\x00",
	} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			rec := f.create("tea-a", name)
			id, code, message := errorBody(t, rec)
			if rec.Code != http.StatusBadRequest || id != "bad_request" || code != CodeSharedFilesystemNameInvalid {
				t.Fatalf("create %q = %d %s, want 400 %s", name, rec.Code, rec.Body, CodeSharedFilesystemNameInvalid)
			}
			if !strings.Contains(message, "1-63 lowercase letters, digits, or hyphens") {
				t.Errorf("message %q does not state the rule", message)
			}
		})
	}
	if n := f.store.writeCount(); n != 0 {
		t.Fatalf("refused names reached the store %d times", n)
	}
	for _, name := range []string{"a", "0", "a-0", strings.Repeat("a", 63), "agent--data"} {
		if rec := f.create("tea-a", name); rec.Code != http.StatusCreated {
			t.Errorf("create %q = %d %s, want 201", name, rec.Code, rec.Body)
		}
	}
}

// The list and the create name their workspace exactly once: a missing,
// blank or repeated ownerId is Render's 400 invalid_owner_id, before anything
// is read or written.
func TestSharedFilesystemsNeedOneOwnerID(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/shared-filesystems", ""},
		{http.MethodGet, "/v1/shared-filesystems?ownerId=", ""},
		{http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a&ownerId=tea-a", ""},
		{http.MethodPost, "/v1/shared-filesystems", `{"name":"data"}`},
		{http.MethodPost, "/v1/shared-filesystems", `{"name":"data","ownerId":"  "}`},
		{http.MethodPost, "/v1/shared-filesystems", ""},
	} {
		rec := f.serve(tc.method, tc.path, tc.body)
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusBadRequest || code != CodeInvalidOwnerID {
			t.Errorf("%s %s %s = %d %s, want 400 %s", tc.method, tc.path, tc.body, rec.Code, rec.Body, CodeInvalidOwnerID)
		}
	}
	if f.store.writeCount() != 0 || len(f.audit.events) != 0 {
		t.Fatalf("a request with no workspace reached the store (%d) or the audit log (%+v)", f.store.writeCount(), f.audit.events)
	}
}

// Authorization comes first: a workspace the caller is not a member of gets
// 403 on the list and on the create, whatever the name (a bad one included),
// each with one denied audit row naming the verb and the workspace, and
// nothing is read from or written to it.
func TestSharedFilesystemsInAForeignWorkspaceAreForbiddenAndAudited(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	if rec := f.create("tea-b", "data"); rec.Code != http.StatusForbidden {
		t.Fatalf("create in tea-b = %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := f.create("tea-b", "NOT A NAME"); rec.Code != http.StatusForbidden {
		t.Fatalf("create of a bad name in tea-b = %d %s, want 403 before the name is read", rec.Code, rec.Body)
	}
	if rec := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-b", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("list of tea-b = %d %s, want 403", rec.Code, rec.Body)
	}
	if n := f.store.writeCount(); n != 0 {
		t.Fatalf("refused creates reached the store %d times", n)
	}
	f.audit.mu.Lock()
	defer f.audit.mu.Unlock()
	want := []string{"sandbox.CreateSharedFilesystem", "sandbox.CreateSharedFilesystem", "sandbox.ListSharedFilesystems"}
	if len(f.audit.events) != len(want) {
		t.Fatalf("audit rows = %+v, want one denial per request", f.audit.events)
	}
	for i, ev := range f.audit.events {
		if ev.Verb != want[i] || ev.Outcome != core.AuditDenied || ev.Resource != core.WorkspaceObject("tea-b") || ev.Caller != "id-a" {
			t.Errorf("audit row %d = %+v, want %s denied on tea-b for id-a", i, ev, want[i])
		}
	}
}

// A create is a write: an allowed one records its audit row, and a member
// without can_create (a viewer) is refused it, audited, while still listing.
func TestSharedFilesystemCreateNeedsCanCreate(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	f.svc.Authz = viewerChecker{}
	if rec := f.create("tea-a", "data"); rec.Code != http.StatusForbidden {
		t.Fatalf("a viewer's create = %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", ""); rec.Code != http.StatusOK {
		t.Fatalf("a viewer's list = %d %s, want 200", rec.Code, rec.Body)
	}
	f.svc.Authz = nil
	if rec := f.create("tea-a", "data"); rec.Code != http.StatusCreated {
		t.Fatalf("a developer's create = %d %s, want 201", rec.Code, rec.Body)
	}
	f.audit.mu.Lock()
	defer f.audit.mu.Unlock()
	if len(f.audit.events) != 2 {
		t.Fatalf("audit rows = %+v, want the viewer's denied create, then the allowed create", f.audit.events)
	}
	for i, outcome := range []core.AuditOutcome{core.AuditDenied, core.AuditAllowed} {
		if ev := f.audit.events[i]; ev.Verb != "sandbox.CreateSharedFilesystem" || ev.Outcome != outcome || ev.Resource != core.WorkspaceObject("tea-a") {
			t.Errorf("audit row %d = %+v, want sandbox.CreateSharedFilesystem %s on tea-a", i, ev, outcome)
		}
	}
}

// viewerChecker allows can_view and refuses every other relation.
type viewerChecker struct{}

func (viewerChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation == core.RelCanView, nil
}

// With the store off, both routes answer 503 by name, after authorization.
func TestSharedFilesystemsNeedTheStore(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	f.svc.SharedFilesystems = nil
	for _, rec := range []*httptest.ResponseRecorder{
		f.create("tea-a", "data"),
		f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", ""),
	} {
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != CodeSharedFilesystemsUnavailable {
			t.Errorf("store off = %d %s, want 503 %s", rec.Code, rec.Body, CodeSharedFilesystemsUnavailable)
		}
	}
}

// A name is unique in its workspace (Render: "Name of the filesystem, unique
// in the workspace"). Once the deployment's region is another than the one a
// filesystem was created in, a create of its name answers Render's 409 and
// changes nothing; the list still shows it in its own region.
func TestSharedFilesystemNameInAnotherRegionIsAConflict(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	if rec := f.create("tea-a", "data"); rec.Code != http.StatusCreated {
		t.Fatalf("create in oregon = %d %s", rec.Code, rec.Body)
	}
	f.svc.Region = "frankfurt"
	rec := f.create("tea-a", "data")
	if id, code, message := errorBody(t, rec); rec.Code != http.StatusConflict || id != "conflict" ||
		code != CodeSharedFilesystemRegionConflict || !strings.Contains(message, "oregon") {
		t.Fatalf("create in frankfurt = %d %s, want 409 %s naming oregon", rec.Code, rec.Body, CodeSharedFilesystemRegionConflict)
	}
	if rec := f.create("tea-a", "scratch"); rec.Code != http.StatusCreated {
		t.Fatalf("a new name in frankfurt = %d %s, want 201", rec.Code, rec.Body)
	}
	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	var listed []SharedFilesystem
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil || len(listed) != 2 ||
		listed[0].Region != "frankfurt" || listed[1].Name != "data" || listed[1].Region != "oregon" {
		t.Fatalf("list = %s, want scratch in frankfurt, then data in oregon", list.Body)
	}
}
