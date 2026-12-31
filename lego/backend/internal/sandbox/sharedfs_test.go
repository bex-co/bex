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
	"slices"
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
	// inUse are the ids a sandbox that has not ended mounts, which a delete
	// refuses as the store's mount read would.
	inUse map[string]bool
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

func (m *memSharedFilesystems) SharedFilesystemWorkspace(_ context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fs := range m.rows {
		if fs.ID == id {
			return fs.WorkspaceID, nil
		}
	}
	return "", store.ErrNotFound
}

func (m *memSharedFilesystems) DeleteSharedFilesystem(_ context.Context, workspaceID, id string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, fs := range m.rows {
		if fs.WorkspaceID != workspaceID || fs.ID != id {
			continue
		}
		if m.inUse[id] {
			return store.ErrSharedFilesystemInUse
		}
		m.rows = slices.Delete(m.rows, i, i+1)
		return nil
	}
	return store.ErrNotFound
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
// each with one denied audit row naming the verb and the workspace but not the
// caller, who does not belong to it, and nothing is read from or written to it.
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
		if ev.Verb != want[i] || ev.Outcome != core.AuditDenied || ev.Resource != core.WorkspaceObject("tea-b") || ev.Caller != "" {
			t.Errorf("audit row %d = %+v, want %s denied on tea-b with no caller", i, ev, want[i])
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

// With the store off, every route answers 503 by name, after authorization.
func TestSharedFilesystemsNeedTheStore(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	f.svc.SharedFilesystems = nil
	for _, rec := range []*httptest.ResponseRecorder{
		f.create("tea-a", "data"),
		f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", ""),
		f.deleteFS(ids.New(ids.SharedFilesystem), ""),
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

// deleteFS sends Render's delete-shared-filesystem for id, with query
// appended as sent ("" for none, as Render's clients send it).
func (f *sharedFilesystemFixture) deleteFS(id, query string) *httptest.ResponseRecorder {
	return f.serve(http.MethodDelete, "/v1/shared-filesystems/"+id+query, "")
}

// w8-routine/m986: Render's delete-shared-filesystem. A filesystem the
// workspace has answers 204 with no body and leaves the list; a second delete
// of it, an id that exists nowhere and one that is no sfs- id answer the 404
// Render's clients read as not found ("shared filesystem not found"). The
// name is free at once: a create of it makes a new filesystem with a new id.
// The delete is a write, audited with the filesystem's id.
func TestSharedFilesystemDeleteAnswersAsRenders(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	var created SharedFilesystem
	if rec := f.create("tea-a", "data"); rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &created) != nil {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}

	rec := f.deleteFS(created.ID, "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete = %d %q, want 204 and no body", rec.Code, rec.Body)
	}
	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	if strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("list after the delete = %d %s, want []", list.Code, list.Body)
	}
	for _, id := range []string{created.ID, ids.New(ids.SharedFilesystem), "sfs-nope", "srv-" + strings.Repeat("a", 20)} {
		rec := f.deleteFS(id, "")
		if _, code, msg := errorBody(t, rec); rec.Code != http.StatusNotFound || code != CodeSharedFilesystemNotFound || msg != "shared filesystem not found" {
			t.Errorf("delete of %s = %d %s, want 404 %s \"shared filesystem not found\"", id, rec.Code, rec.Body, CodeSharedFilesystemNotFound)
		}
	}

	var again SharedFilesystem
	if rec := f.create("tea-a", "data"); rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &again) != nil || again.ID == created.ID {
		t.Fatalf("a create of the deleted name = %d %s, want 201 with a new id (not %s)", rec.Code, rec.Body, created.ID)
	}

	f.audit.mu.Lock()
	defer f.audit.mu.Unlock()
	var deletes []core.AuditEvent
	for _, ev := range f.audit.events {
		if ev.Verb == "sandbox.DeleteSharedFilesystem" {
			deletes = append(deletes, ev)
		}
	}
	if len(deletes) != 5 || deletes[0].Outcome != core.AuditAllowed || deletes[0].Target != created.ID || deletes[0].Resource != core.WorkspaceObject("tea-a") {
		t.Fatalf("delete audit rows = %+v, want one allowed row per delete, the first naming %s on tea-a", deletes, created.ID)
	}
}

// A filesystem a sandbox that has not ended mounts is Render's 409
// shared_filesystem_in_use, with its message, and stays; once nothing that
// has not ended mounts it, the delete answers 204.
func TestSharedFilesystemDeleteInUseIsRenders409(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	var created SharedFilesystem
	if rec := f.create("tea-a", "data"); json.Unmarshal(rec.Body.Bytes(), &created) != nil {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	f.store.inUse = map[string]bool{created.ID: true}
	rec := f.deleteFS(created.ID, "")
	_, code, msg := errorBody(t, rec)
	if rec.Code != http.StatusConflict || code != "shared_filesystem_in_use" ||
		msg != "shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it" {
		t.Fatalf("delete of a mounted filesystem = %d %s, want Render's 409 shared_filesystem_in_use", rec.Code, rec.Body)
	}
	if listed, _ := f.store.SharedFilesystems(context.Background(), "tea-a"); len(listed) != 1 {
		t.Fatalf("a refused delete removed the filesystem: %+v", listed)
	}
	f.store.inUse = nil
	if rec := f.deleteFS(created.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete once nothing mounts it = %d %s, want 204", rec.Code, rec.Body)
	}
}

// Another workspace's filesystem id answers the same 404 as an id that
// exists nowhere and is not deleted: the delete finds a filesystem only in
// the caller's own workspaces. Naming that workspace with ownerId is the 403
// of any workspace the caller does not belong to, audited, and a repeated or
// empty ownerId is Render's invalid_owner_id. A viewer of the caller's own
// workspace is refused the delete, a write.
func TestSharedFilesystemDeleteStaysInTheCallersWorkspaces(t *testing.T) {
	f := newSharedFilesystemFixture(t)
	theirs, _, err := f.store.EnsureSharedFilesystem(context.Background(), "tea-b", "oregon", "theirs")
	if err != nil {
		t.Fatal(err)
	}
	rec := f.deleteFS(theirs.ID, "")
	if _, code, msg := errorBody(t, rec); rec.Code != http.StatusNotFound || code != CodeSharedFilesystemNotFound || msg != "shared filesystem not found" {
		t.Fatalf("delete of tea-b's filesystem = %d %s, want the unknown id's 404", rec.Code, rec.Body)
	}
	if rec := f.deleteFS(theirs.ID, "?ownerId=tea-b"); rec.Code != http.StatusForbidden {
		t.Fatalf("delete naming tea-b = %d %s, want 403", rec.Code, rec.Body)
	}
	for _, query := range []string{"?ownerId=", "?ownerId=tea-a&ownerId=tea-a"} {
		if rec := f.deleteFS(theirs.ID, query); rec.Code != http.StatusBadRequest {
			t.Errorf("delete with %s = %d %s, want 400 %s", query, rec.Code, rec.Body, CodeInvalidOwnerID)
		}
	}
	if left, _ := f.store.SharedFilesystems(context.Background(), "tea-b"); len(left) != 1 {
		t.Fatalf("tea-b's filesystem was deleted: %+v", left)
	}

	var ours SharedFilesystem
	if rec := f.create("tea-a", "data"); json.Unmarshal(rec.Body.Bytes(), &ours) != nil {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	f.svc.Authz = viewerChecker{}
	if rec := f.deleteFS(ours.ID, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("a viewer's delete = %d %s, want 403", rec.Code, rec.Body)
	}
	f.svc.Authz = nil
	if rec := f.deleteFS(ours.ID, "?ownerId=tea-a"); rec.Code != http.StatusNoContent {
		t.Fatalf("a developer's delete naming tea-a = %d %s, want 204", rec.Code, rec.Body)
	}
}
