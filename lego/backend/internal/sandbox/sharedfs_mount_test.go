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
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// settlingRecords is fakeRecords whose creates settle, as the store's do, so
// a create under test runs to its end without the sweep.
type settlingRecords struct{ fakeRecords }

func (*settlingRecords) SettleSandboxCreate(context.Context, string, string) (bool, error) {
	return true, nil
}

// fakeSFSAgent is the shared filesystem store's agent. It answers each PUT
// /v1/workspaces/{ws}/filesystems/{id} with the filesystem's usage, recording
// "<ws>/<id>"; GET /v1/workspaces with the workspaces it holds, recording
// "LIST"; GET /v1/workspaces/{ws} with one's usage and filesystems, recording
// "GET <ws>"; DELETE /v1/workspaces/{ws} by forgetting it, recording "DELETE
// <ws>"; and DELETE /v1/workspaces/{ws}/filesystems/{id} by forgetting that
// filesystem, recording "DELETE <ws>/<id>". With status set it answers that
// and body instead. It records the OpenSandbox lifecycle calls made before
// each call.
type fakeSFSAgent struct {
	mu        sync.Mutex
	calls     []string
	before    [][]string // OpenSandbox's lifecycle calls when each call came
	status    int
	body      string
	usedBytes int64           // what each filesystem reports using
	held      map[string]bool // the workspaces the store holds data of
	// filesystems are the filesystem directories it holds, by workspace.
	filesystems map[string][]string
	os          *fakeOpenSandbox
}

func (a *fakeSFSAgent) serve(w http.ResponseWriter, r *http.Request) {
	rest, _ := strings.CutPrefix(r.URL.Path, "/v1/workspaces")
	rest = strings.TrimPrefix(rest, "/")
	ws, id, isFilesystem := strings.Cut(rest, "/filesystems/")
	var call string
	switch {
	case r.Method == http.MethodPut && isFilesystem:
		call = ws + "/" + id
	case r.Method == http.MethodDelete && isFilesystem:
		call = "DELETE " + ws + "/" + id
	case r.Method == http.MethodGet && rest == "":
		call = "LIST"
	case r.Method == http.MethodGet && !strings.Contains(rest, "/"):
		call = "GET " + rest
	case r.Method == http.MethodDelete && rest != "" && !strings.Contains(rest, "/"):
		call = "DELETE " + rest
	default:
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, call)
	if a.os != nil {
		a.before = append(a.before, a.os.lifecycleCalls())
	}
	if a.status != 0 {
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
		return
	}
	if a.held == nil {
		a.held = map[string]bool{}
	}
	if a.filesystems == nil {
		a.filesystems = map[string][]string{}
	}
	switch {
	case isFilesystem && r.Method == http.MethodDelete:
		a.filesystems[ws] = slices.DeleteFunc(a.filesystems[ws], func(held string) bool { return held == id })
		w.WriteHeader(http.StatusNoContent)
	case isFilesystem:
		a.held[ws] = true
		if !slices.Contains(a.filesystems[ws], id) {
			a.filesystems[ws] = append(a.filesystems[ws], id)
		}
		_, _ = fmt.Fprintf(w, `{"workspaceId":%q,"id":%q,"usedBytes":%d,"limitBytes":107374182400}`, ws, id, a.usedBytes)
	case call == "LIST":
		var listed []map[string]any
		for _, held := range slices.Sorted(maps.Keys(a.held)) {
			listed = append(listed, map[string]any{"workspaceId": held, "usedBytes": a.usedBytes})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"workspaces": listed})
	case r.Method == http.MethodGet:
		listed := []map[string]any{}
		for _, held := range a.filesystems[rest] {
			listed = append(listed, map[string]any{"id": held, "usedBytes": a.usedBytes, "limitBytes": 107374182400})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"workspaceId": rest, "usedBytes": a.usedBytes, "filesystems": listed})
	default:
		delete(a.held, rest)
		delete(a.filesystems, rest)
		w.WriteHeader(http.StatusNoContent)
	}
}

// holdFilesystems makes the store hold a directory of each filesystem of ws.
func (a *fakeSFSAgent) holdFilesystems(ws string, filesystems ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.held == nil {
		a.held = map[string]bool{}
	}
	if a.filesystems == nil {
		a.filesystems = map[string][]string{}
	}
	a.held[ws] = true
	a.filesystems[ws] = append(a.filesystems[ws], filesystems...)
}

// heldFilesystems are the filesystem directories the store holds of ws.
func (a *fakeSFSAgent) heldFilesystems(ws string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.filesystems[ws])
}

// hold makes the store hold data of each workspace.
func (a *fakeSFSAgent) hold(workspaces ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.held == nil {
		a.held = map[string]bool{}
	}
	for _, ws := range workspaces {
		a.held[ws] = true
	}
}

func (a *fakeSFSAgent) recorded() ([]string, [][]string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls), slices.Clone(a.before)
}

func (a *fakeSFSAgent) fail(status int, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.status, a.body = status, body
}

func newSFSAgent(t *testing.T, os *fakeOpenSandbox) (*fakeSFSAgent, *SharedFilesystemAgent) {
	t.Helper()
	a := &fakeSFSAgent{os: os}
	srv := httptest.NewServer(http.HandlerFunc(a.serve))
	t.Cleanup(srv.Close)
	return a, NewSharedFilesystemAgent(srv.URL)
}

// mountFixture is the idle fixture's stateful OpenSandbox with what a mount
// needs: the shared filesystems, records and the store's agent.
type mountFixture struct {
	*idleFixture
	fs      *memSharedFilesystems
	records *settlingRecords
	agent   *fakeSFSAgent
	mux     *http.ServeMux
}

func newMountFixture(t *testing.T) *mountFixture {
	t.Helper()
	f := &mountFixture{idleFixture: newIdleFixture(t), fs: &memSharedFilesystems{}, records: &settlingRecords{}}
	f.svc.Templates = map[string]Template{"node": {Image: "node:20", Entrypoint: []string{"sh"}, CPU: "500m", Memory: "512Mi"}}
	f.svc.DefaultTemplate = "node"
	f.svc.SharedFilesystems, f.svc.Records = f.fs, f.records
	f.agent, f.svc.SharedFilesystemAgent = newSFSAgent(t, f.os)
	f.mux = http.NewServeMux()
	f.svc.RegisterREST(f.mux)
	return f
}

func (f *mountFixture) serve(method, path, body string) *httptest.ResponseRecorder {
	return f.serveAs(callerCtx(), method, path, body)
}

func (f *mountFixture) serveAs(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx))
	return rec
}

// create posts a create in tea-a with the given sharedFilesystems JSON ("" for
// none) and waits for a create that answered to settle.
func (f *mountFixture) create(t *testing.T, mounts string) *httptest.ResponseRecorder {
	t.Helper()
	return f.createAs(callerCtx(), mounts)
}

// createAs is create as the caller ctx names.
func (f *mountFixture) createAs(ctx context.Context, mounts string) *httptest.ResponseRecorder {
	body := `{"ownerId":"tea-a"}`
	if mounts != "" {
		body = `{"ownerId":"tea-a","sharedFilesystems":` + mounts + `}`
	}
	rec := f.serveAs(ctx, http.MethodPost, "/v1/sandboxes", body)
	f.settleCreates()
	return rec
}

// mountsOf is the sharedFilesystems of a sandbox answer, and whether the key
// is there at all.
func mountsOf(t *testing.T, raw []byte) ([]SandboxSharedFilesystem, bool) {
	t.Helper()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("answer %s: %v", raw, err)
	}
	field, present := keys["sharedFilesystems"]
	if !present {
		return nil, false
	}
	var mounts []SandboxSharedFilesystem
	if err := json.Unmarshal(field, &mounts); err != nil {
		t.Fatalf("sharedFilesystems %s: %v", field, err)
	}
	return mounts, true
}

// listed is the list's item for the sandbox id, as raw JSON.
func (f *mountFixture) listed(t *testing.T, id string) []byte {
	t.Helper()
	rec := f.serve(http.MethodGet, "/v1/sandboxes?ownerId=tea-a", "")
	var items []struct {
		Sandbox json.RawMessage `json:"sandbox"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	for _, item := range items {
		var box struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(item.Sandbox, &box)
		if box.ID == id {
			return item.Sandbox
		}
	}
	t.Fatalf("list %s has no %s", rec.Body, id)
	return nil
}

// admittedSubPath is what the bex-sandbox-pods admission policy admits as a
// subPath of the shared-filesystems claim.
var admittedSubPath = regexp.MustCompile(`^sfs-[0-9a-v]{20}$`)

// w6/m888 t004: `--shared-filesystem agent-data:/data/` on a workspace with no
// filesystem by that name creates it, as the first sandbox to use a name does
// on Render, and the create, the workspace's list of filesystems, get and
// list all agree on it. The store's agent makes its directory before
// OpenSandbox is asked for anything, and OpenSandbox is asked to mount its
// directory of the namespace's shared-filesystems claim at the cleaned path,
// read-write, in a shape the admission policy admits. A second sandbox with
// the name mounts the same filesystem and creates none.
func TestSandboxCreateMountsASharedFilesystem(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, `[{"name":"agent-data","mountPath":"/data/"}]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	want := []SandboxSharedFilesystem{{Name: "agent-data", MountPath: "/data"}}
	if got, _ := mountsOf(t, rec.Body.Bytes()); !slices.Equal(got, want) {
		t.Fatalf("the create answered sharedFilesystems %+v, want %+v", got, want)
	}
	var created Sandbox
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	var filesystems []SharedFilesystem
	if err := json.Unmarshal(list.Body.Bytes(), &filesystems); err != nil || len(filesystems) != 1 || filesystems[0].Name != "agent-data" {
		t.Fatalf("shared filesystems = %d %s, want the one the mount created", list.Code, list.Body)
	}
	sfsID := filesystems[0].ID

	calls, before := f.agent.recorded()
	if !slices.Equal(calls, []string{"tea-a/" + sfsID}) || len(before[0]) != 0 {
		t.Fatalf("store agent calls = %v with OpenSandbox calls before them %v, want one for tea-a/%s before any", calls, before, sfsID)
	}
	box := f.os.box(f.os.idOf(created.ID))
	wantVolume := osVolume{
		Name: sfsID,
		PVC: &osPVC{
			ClaimName: "shared-filesystems", CreateIfNotExists: true, DeleteOnSandboxTermination: false,
			StorageClass: "bex-sfs", Storage: "1Gi", AccessModes: []string{"ReadWriteMany"},
		},
		MountPath: "/data", ReadOnly: false, SubPath: sfsID,
	}
	if len(box.volumes) != 1 || !reflect.DeepEqual(box.volumes[0], wantVolume) {
		t.Fatalf("OpenSandbox was asked for volumes %+v, want [%+v]", box.volumes, wantVolume)
	}
	if !admittedSubPath.MatchString(box.volumes[0].SubPath) {
		t.Fatalf("subPath %q is not one the admission policy admits", box.volumes[0].SubPath)
	}
	if box.metadata[metadataSharedFilesystem] != sfsID {
		t.Fatalf("metadata %s = %q, want %s", metadataSharedFilesystem, box.metadata[metadataSharedFilesystem], sfsID)
	}

	get := f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "")
	if got, _ := mountsOf(t, get.Body.Bytes()); get.Code != http.StatusOK || !slices.Equal(got, want) {
		t.Fatalf("get = %d %s, want sharedFilesystems %+v", get.Code, get.Body, want)
	}
	if got, _ := mountsOf(t, f.listed(t, created.ID)); !slices.Equal(got, want) {
		t.Fatalf("list item sharedFilesystems = %+v, want %+v", got, want)
	}

	second := f.create(t, `[{"name":"agent-data","mountPath":"/shared"}]`)
	if second.Code != http.StatusCreated {
		t.Fatalf("second create = %d %s, want 201", second.Code, second.Body)
	}
	var other Sandbox
	_ = json.Unmarshal(second.Body.Bytes(), &other)
	if volumes := f.os.box(f.os.idOf(other.ID)).volumes; len(volumes) != 1 || volumes[0].SubPath != sfsID || volumes[0].MountPath != "/shared" {
		t.Fatalf("the second sandbox mounts %+v, want %s at /shared", volumes, sfsID)
	}
	if n := len(f.fs.rows); n != 1 {
		t.Fatalf("the workspace has %d shared filesystems, want the one both mount", n)
	}
}

// A sandbox that mounts nothing is created as before: no volume, no stamp, no
// store call, and no sharedFilesystems on create, get or list (Render:
// "Absent when there are none"); its resume calls no store either.
func TestSandboxWithoutSharedFilesystemsMountsNothing(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	var created Sandbox
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	box := f.os.box(f.os.idOf(created.ID))
	if len(box.volumes) != 0 || box.metadata[metadataSharedFilesystem] != "" {
		t.Fatalf("OpenSandbox was asked for volumes %+v and stamp %q, want none", box.volumes, box.metadata[metadataSharedFilesystem])
	}
	get := f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "")
	for name, raw := range map[string][]byte{"create": rec.Body.Bytes(), "get": get.Body.Bytes(), "list": f.listed(t, created.ID)} {
		if _, present := mountsOf(t, raw); present {
			t.Errorf("%s answered %s with sharedFilesystems, want it absent", name, raw)
		}
	}
	f.suspendAndResume(t, created.ID)
	if calls, _ := f.agent.recorded(); len(calls) != 0 {
		t.Fatalf("store agent calls = %v, want none", calls)
	}
}

// A filesystem snapshot holds none of its source's shared filesystems: the
// capture commits the root filesystem, and each mount is a volume beside it
// (ADR104 § Shared filesystems). So a sandbox created from the snapshot
// mounts only what its own create names: nothing, or another filesystem at
// another path, never the source's mounts. Only a runtime snapshot's restore
// must mount its source's again (render.com/docs/shared-filesystems), which
// bex cannot capture yet (w6/444). w6/m888/t008 walked both restores on
// production.
func TestASandboxFromASnapshotMountsOnlyWhatItsCreateNames(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, `[{"name":"data","mountPath":"/data"},{"name":"cache","mountPath":"/cache"}]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("source create = %d %s, want 201", rec.Code, rec.Body)
	}
	var source Sandbox
	_ = json.Unmarshal(rec.Body.Bytes(), &source)
	cacheID := ""
	for _, row := range f.fs.rows {
		if row.Name == "cache" {
			cacheID = row.ID
		}
	}
	group := store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "default", Region: f.svc.region(), ConcurrencyLimit: RenderMaxGroupConcurrency, IsDefault: true}
	digest := "sha256:" + strings.Repeat("a", 64)
	snap := store.SandboxSnapshot{
		ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: group.ID, SourceSandboxID: source.ID,
		Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: "1c-2g", ImageDigest: &digest,
	}
	f.svc.Groups = &fakeGroupStore{defaultGroup: group, groups: map[string]store.SandboxGroup{group.ID: group}}
	f.svc.Snapshots = &Snapshots{Store: &availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: snap}}
	f.svc.Images = &Images{Registry: RegistryConfig{BaseURL: "https://registry.test", Prefix: DefaultSnapshotRepoPrefix}}
	baseline, _ := f.agent.recorded()
	agentCalls := func() []string {
		calls, _ := f.agent.recorded()
		return calls[len(baseline):]
	}

	restore := func(mounts string) (Sandbox, fakeBox, []byte) {
		t.Helper()
		body := fmt.Sprintf(`{"ownerId":"tea-a","snapshotId":%q}`, snap.ID)
		if mounts != "" {
			body = fmt.Sprintf(`{"ownerId":"tea-a","snapshotId":%q,"sharedFilesystems":%s}`, snap.ID, mounts)
		}
		rec := f.serve(http.MethodPost, "/v1/sandboxes", body)
		f.settleCreates()
		var sb Sandbox
		if err := json.Unmarshal(rec.Body.Bytes(), &sb); rec.Code != http.StatusCreated || err != nil {
			t.Fatalf("restore %s = %d %s, want 201", body, rec.Code, rec.Body)
		}
		box := f.os.box(f.os.idOf(sb.ID))
		if !strings.HasSuffix(box.image, "@"+digest) {
			t.Fatalf("restore %s started image %q, want the snapshot's", body, box.image)
		}
		return sb, box, rec.Body.Bytes()
	}

	bare, box, raw := restore("")
	if len(box.volumes) != 0 || len(mountedSharedFilesystemIDs(box.metadata)) != 0 {
		t.Fatalf("a restore that names no mount was given volumes %+v and stamps %v, want none", box.volumes, box.metadata)
	}
	if _, present := mountsOf(t, raw); present {
		t.Fatalf("a restore that names no mount answered %s with sharedFilesystems, want it absent", raw)
	}
	if calls := agentCalls(); len(calls) != 0 {
		t.Fatalf("a restore that names no mount called the store agent: %v", calls)
	}
	f.suspendAndResume(t, bare.ID)
	if calls := agentCalls(); len(calls) != 0 {
		t.Fatalf("resuming a restore that names no mount called the store agent: %v", calls)
	}

	_, box, raw = restore(`[{"name":"cache","mountPath":"/elsewhere"}]`)
	if len(box.volumes) != 1 || box.volumes[0].SubPath != cacheID || box.volumes[0].MountPath != "/elsewhere" {
		t.Fatalf("a restore that names cache at /elsewhere was given volumes %+v, want only %s there", box.volumes, cacheID)
	}
	if stamped := mountedSharedFilesystemIDs(box.metadata); !slices.Equal(stamped, []string{cacheID}) {
		t.Fatalf("a restore that names cache stamps %v, want [%s]", stamped, cacheID)
	}
	if got, _ := mountsOf(t, raw); !slices.Equal(got, []SandboxSharedFilesystem{{Name: "cache", MountPath: "/elsewhere"}}) {
		t.Fatalf("a restore that names cache at /elsewhere answered sharedFilesystems %+v", got)
	}
}

// w2/142: a create that mounts a shared filesystem also asks an API key for
// Shared filesystems Read & write, as Render's create() does ("Only required
// if you provide sharedFilesystems"). A key with Sandbox lifecycle and
// snapshots Read & write alone, or with Shared filesystems Read beside it,
// gets the key-permission 403 naming sharedfilesystems.create for a mount,
// read-only or not, valid or not, and the refusal creates nothing: no
// filesystem, no store call, no sandbox. The same key still creates a sandbox
// that mounts nothing, and with Shared filesystems Read & write as well it
// mounts, creating the filesystem.
func TestSandboxCreateThatMountsAsksTheKeyForSharedFilesystems(t *testing.T) {
	f := newMountFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"key-sbx": "tea-a", "key-sbx-sfs-read": "tea-a", "key-sbx-sfs": "tea-a"}
	f.svc.Base.KeyGrants = coretest.KeyGrants{
		"key-sbx":          core.KeyGrantFromEntries([]string{"sandboxes:read_write"}),
		"key-sbx-sfs-read": core.KeyGrantFromEntries([]string{"sandboxes:read_write", "shared_filesystems:read"}),
		"key-sbx-sfs":      core.KeyGrantFromEntries([]string{"sandboxes:read_write", "shared_filesystems:read_write"}),
	}
	createAs := func(key, mounts string) *httptest.ResponseRecorder { return f.createAs(keyIdentityCtx(key), mounts) }
	const mount = `[{"name":"agent-data","mountPath":"/data"}]`
	for _, c := range []struct{ key, mounts string }{
		{"key-sbx", mount},
		{"key-sbx", `[{"name":"agent-data","mountPath":"/data","readOnly":true}]`},
		{"key-sbx", `[{"name":"Agent-Data","mountPath":"/"}]`},
		{"key-sbx-sfs-read", mount},
	} {
		rec := createAs(c.key, c.mounts)
		var got struct {
			Code   string `json:"code"`
			Params struct {
				Required []string `json:"required"`
			} `json:"params"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != http.StatusForbidden || got.Code != core.KeyPermissionDeniedCode ||
			!slices.Equal(got.Params.Required, []string{string(core.KeySharedFilesystemsCreate)}) {
			t.Fatalf("%s mounting %s = %d %s, want 403 %s requiring %s", c.key, c.mounts, rec.Code, rec.Body, core.KeyPermissionDeniedCode, core.KeySharedFilesystemsCreate)
		}
	}
	if calls, _ := f.agent.recorded(); len(f.fs.rows) != 0 || len(calls) != 0 || f.os.creates() != 0 {
		t.Fatalf("refused mounts left %d filesystems, store calls %v and %d sandboxes, want none", len(f.fs.rows), calls, f.os.creates())
	}

	if rec := createAs("key-sbx", ""); rec.Code != http.StatusCreated {
		t.Fatalf("key-sbx creating without a mount = %d %s, want 201", rec.Code, rec.Body)
	}
	rec := createAs("key-sbx-sfs", mount)
	if rec.Code != http.StatusCreated {
		t.Fatalf("key-sbx-sfs mounting = %d %s, want 201", rec.Code, rec.Body)
	}
	if got, _ := mountsOf(t, rec.Body.Bytes()); len(got) != 1 || got[0].Name != "agent-data" || len(f.fs.rows) != 1 {
		t.Fatalf("key-sbx-sfs's create mounts %+v with %d filesystems, want agent-data, created", got, len(f.fs.rows))
	}
}

// suspendAndResume suspends the sandbox through the API, lets OpenSandbox
// settle it Paused, and resumes it through the API.
func (f *mountFixture) suspendAndResume(t *testing.T, id string) *httptest.ResponseRecorder {
	t.Helper()
	f.os.set(f.os.idOf(id), func(b *fakeBox) { b.state, b.next = "Running", "" })
	if rec := f.serve(http.MethodPost, "/v1/sandboxes/"+id+"/suspend?ownerId=tea-a", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("suspend = %d %s", rec.Code, rec.Body)
	}
	f.os.set(f.os.idOf(id), func(b *fakeBox) { b.state, b.next = "Paused", "" })
	return f.serve(http.MethodPost, "/v1/sandboxes/"+id+"/resume?ownerId=tea-a", "")
}

// w6/m888 t005: a resume starts the sandbox's pod again from its BatchSandbox
// spec, which carries the volume, so bex sends OpenSandbox nothing new; it
// asks the store's agent for the filesystem's directory first, as at create.
// When the agent does not answer, the resume is refused and OpenSandbox is
// not asked.
func TestResumeAsksTheStoreAgentFirst(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, `[{"name":"agent-data","mountPath":"/data"}]`)
	var created Sandbox
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	osID := f.os.idOf(created.ID)
	sfsID := f.os.box(osID).metadata[metadataSharedFilesystem]

	if resumed := f.suspendAndResume(t, created.ID); resumed.Code != http.StatusNoContent {
		t.Fatalf("resume = %d %s, want 204", resumed.Code, resumed.Body)
	}
	calls, before := f.agent.recorded()
	if want := []string{"tea-a/" + sfsID, "tea-a/" + sfsID}; !slices.Equal(calls, want) {
		t.Fatalf("store agent calls = %v, want %v (create, resume)", calls, want)
	}
	if last := before[1]; slices.Contains(last, "resume "+osID) || !slices.Contains(last, "pause "+osID) {
		t.Fatalf("OpenSandbox calls before the resume's store call = %v, want the pause and no resume yet", last)
	}
	if lifecycle := f.os.lifecycleCalls(); !slices.Contains(lifecycle, "resume "+osID) {
		t.Fatalf("OpenSandbox calls = %v, want the resume", lifecycle)
	}
	if got, _ := mountsOf(t, f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "").Body.Bytes()); len(got) != 1 || got[0].MountPath != "/data" {
		t.Fatalf("the resumed sandbox reads sharedFilesystems %+v, want agent-data at /data", got)
	}

	f.agent.fail(http.StatusServiceUnavailable, `{"error":"restarting"}`)
	resumes := countCalls(f.os.lifecycleCalls(), "resume ")
	refused := f.suspendAndResume(t, created.ID)
	if _, code, _ := errorBody(t, refused); refused.Code != http.StatusServiceUnavailable || code != CodeSharedFilesystemsUnavailable {
		t.Fatalf("resume with the store down = %d %s, want 503 %s", refused.Code, refused.Body, CodeSharedFilesystemsUnavailable)
	}
	if n := countCalls(f.os.lifecycleCalls(), "resume "); n != resumes {
		t.Fatalf("OpenSandbox was asked to resume with the store down (%d resumes, want %d)", n, resumes)
	}
}

func countCalls(calls []string, prefix string) int {
	n := 0
	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			n++
		}
	}
	return n
}

// A sharedFilesystems Render's rule refuses is a 400 that names the field and
// the CLI's flag, before any filesystem is made, the store is called or
// OpenSandbox is asked: more than four entries, a repeated filesystem, a mount
// path equal to or inside another, a name outside the name rule, or
// a mount path that is relative, `/`, a system directory or inside one, or
// where the runtime keeps its own files. A path is judged once cleaned, so
// `..` reaches no refused directory.
func TestSandboxCreateRefusesSharedFilesystemsTheRuleRefuses(t *testing.T) {
	for name, tc := range map[string]struct{ mounts, code string }{
		"five entries":            {`[{"name":"a","mountPath":"/a"},{"name":"b","mountPath":"/b"},{"name":"c","mountPath":"/c"},{"name":"d","mountPath":"/d"},{"name":"e","mountPath":"/e"}]`, CodeSharedFilesystemMountInvalid},
		"the same entry twice":    {`[{"name":"a","mountPath":"/a"},{"name":"a","mountPath":"/a"}]`, CodeSharedFilesystemMountInvalid},
		"one filesystem twice":    {`[{"name":"a","mountPath":"/a"},{"name":"a","mountPath":"/b"}]`, CodeSharedFilesystemMountInvalid},
		"two at one path":         {`[{"name":"a","mountPath":"/a"},{"name":"b","mountPath":"/a/"}]`, CodeSharedFilesystemMountInvalid},
		"one inside another":      {`[{"name":"a","mountPath":"/data"},{"name":"b","mountPath":"/data/x"}]`, CodeSharedFilesystemMountInvalid},
		"one over another":        {`[{"name":"a","mountPath":"/data/x"},{"name":"b","mountPath":"/data"}]`, CodeSharedFilesystemMountInvalid},
		"an uppercase name":       {`[{"name":"Data","mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"no name":                 {`[{"mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"a 64-character name":     {`[{"name":"` + strings.Repeat("a", 64) + `","mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"no mount path":           {`[{"name":"data"}]`, CodeSharedFilesystemMountInvalid},
		"a relative path":         {`[{"name":"data","mountPath":"data"}]`, CodeSharedFilesystemMountInvalid},
		"the root":                {`[{"name":"data","mountPath":"/"}]`, CodeSharedFilesystemMountInvalid},
		"the root, uncleaned":     {`[{"name":"data","mountPath":"/./"}]`, CodeSharedFilesystemMountInvalid},
		"/proc":                   {`[{"name":"data","mountPath":"/proc"}]`, CodeSharedFilesystemMountInvalid},
		"inside /proc":            {`[{"name":"data","mountPath":"/proc/x"}]`, CodeSharedFilesystemMountInvalid},
		"/etc":                    {`[{"name":"data","mountPath":"/etc"}]`, CodeSharedFilesystemMountInvalid},
		"inside /usr":             {`[{"name":"data","mountPath":"/usr/local"}]`, CodeSharedFilesystemMountInvalid},
		"inside /sys":             {`[{"name":"data","mountPath":"/sys/fs/cgroup"}]`, CodeSharedFilesystemMountInvalid},
		"inside /dev":             {`[{"name":"data","mountPath":"/dev/shm"}]`, CodeSharedFilesystemMountInvalid},
		"inside /var/run":         {`[{"name":"data","mountPath":"/var/run/x"}]`, CodeSharedFilesystemMountInvalid},
		"/etc through ..":         {`[{"name":"data","mountPath":"/data/../etc"}]`, CodeSharedFilesystemMountInvalid},
		"the runtime's own files": {`[{"name":"data","mountPath":"/opt/opensandbox"}]`, CodeSharedFilesystemMountInvalid},
		"inside the runtime's":    {`[{"name":"data","mountPath":"/opt/opensandbox/bin"}]`, CodeSharedFilesystemMountInvalid},
		"the /tmp keeper":         {`[{"name":"data","mountPath":"/tmp/.bex-keep"}]`, CodeSharedFilesystemMountInvalid},
		"a control character":     {`[{"name":"data","mountPath":"/da\nta"}]`, CodeSharedFilesystemMountInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSharedFilesystemFixture(t) // its OpenSandbox fails the test when asked
			f.svc.Records = &settlingRecords{}
			agent, client := newSFSAgent(t, nil)
			f.svc.SharedFilesystemAgent = client
			rec := f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","sharedFilesystems":`+tc.mounts+`}`)
			var got struct {
				Code    string         `json:"code"`
				Message string         `json:"message"`
				Params  map[string]any `json:"params"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			if rec.Code != http.StatusBadRequest || got.Code != tc.code {
				t.Fatalf("= %d %s, want 400 %s", rec.Code, rec.Body, tc.code)
			}
			for _, want := range []string{"sharedFilesystems", "--shared-filesystem"} {
				if !strings.Contains(got.Message, want) {
					t.Errorf("message %q does not name %s", got.Message, want)
				}
			}
			if got.Params["field"] != "sharedFilesystems" || got.Params["flag"] != "--shared-filesystem" {
				t.Errorf("params = %v, want the field sharedFilesystems and the flag --shared-filesystem", got.Params)
			}
			if calls, _ := agent.recorded(); len(calls) != 0 || f.store.writeCount() != 0 {
				t.Fatalf("a refused mount called the store %v and wrote %d filesystems", calls, f.store.writeCount())
			}
		})
	}
}

// Up to four mounts are accepted, and a path that only starts like another is
// not inside it (/data and /data2).
func TestSharedFilesystemMountsUpToFour(t *testing.T) {
	for n := 1; n <= maxSharedFilesystemMounts; n++ {
		var in []SandboxSharedFilesystem
		for _, name := range []string{"a", "b", "c", "d"}[:n] {
			in = append(in, SandboxSharedFilesystem{Name: name, MountPath: "/" + name})
		}
		if got, err := validateSharedFilesystemMounts(in); err != nil || !slices.Equal(got, in) {
			t.Errorf("%d mounts = %+v (%v), want them all, in order", n, got, err)
		}
	}
	beside := []SandboxSharedFilesystem{{Name: "a", MountPath: "/data"}, {Name: "b", MountPath: "/data2"}}
	if _, err := validateSharedFilesystemMounts(beside); err != nil {
		t.Errorf("/data with /data2 = %v, want both accepted", err)
	}
}

// Two mounts reach OpenSandbox as two volumes of the one claim, each at its
// own subPath and path, with each id stamped; the sandbox reads back both in
// request order; a resume asks the store's agent for both directories; and a
// sandbox stamped with the single-id form only still resumes.
func TestSandboxMountsSeveralSharedFilesystems(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, `[{"name":"data","mountPath":"/data"},{"name":"cache","mountPath":"/cache/"}]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	want := []SandboxSharedFilesystem{{Name: "data", MountPath: "/data"}, {Name: "cache", MountPath: "/cache"}}
	if got, _ := mountsOf(t, rec.Body.Bytes()); !slices.Equal(got, want) {
		t.Fatalf("create answered %+v, want %+v", got, want)
	}
	var created Sandbox
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	osID := f.os.idOf(created.ID)
	box := f.os.box(osID)
	if len(box.volumes) != 2 || box.volumes[0].MountPath != "/data" || box.volumes[1].MountPath != "/cache" || box.volumes[0].SubPath == box.volumes[1].SubPath {
		t.Fatalf("volumes = %+v, want /data then /cache at different subPaths", box.volumes)
	}
	for _, v := range box.volumes {
		if !admittedSubPath.MatchString(v.SubPath) || v.PVC == nil || v.PVC.ClaimName != "shared-filesystems" {
			t.Fatalf("volume %+v is not one the admission policy admits", v)
		}
	}
	ids := []string{box.volumes[0].SubPath, box.volumes[1].SubPath}
	if got := mountedSharedFilesystemIDs(box.metadata); !slices.Equal(got, ids) {
		t.Fatalf("stamped ids = %v, want %v", got, ids)
	}
	if got, _ := mountsOf(t, f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "").Body.Bytes()); !slices.Equal(got, want) {
		t.Fatalf("get = %+v, want %+v", got, want)
	}

	if resumed := f.suspendAndResume(t, created.ID); resumed.Code != http.StatusNoContent {
		t.Fatalf("resume = %d %s, want 204", resumed.Code, resumed.Body)
	}
	calls, _ := f.agent.recorded()
	wantCalls := []string{"tea-a/" + ids[0], "tea-a/" + ids[1], "tea-a/" + ids[0], "tea-a/" + ids[1]}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("store agent calls = %v, want %v (create, resume)", calls, wantCalls)
	}
}

// A sandbox created before several mounts carried only the single-id key; it
// reads back as one id.
func TestMountedSharedFilesystemIDsReadsTheSingleIDForm(t *testing.T) {
	if got := mountedSharedFilesystemIDs(map[string]string{metadataSharedFilesystem: "sfs-x"}); !slices.Equal(got, []string{"sfs-x"}) {
		t.Errorf("single-id metadata = %v, want [sfs-x]", got)
	}
	if got := mountedSharedFilesystemIDs(map[string]string{}); len(got) != 0 {
		t.Errorf("no metadata = %v, want none", got)
	}
}

// The mount paths Render's rule allows are mounted cleaned: a trailing slash,
// a doubled one and a `..` that stays out of refused directories fold away,
// and a path that only starts like a system directory, or sits beside the
// runtime's own files, is not inside one.
func TestSharedFilesystemMountPathsTheRuleAllows(t *testing.T) {
	for raw, want := range map[string]string{
		"/data":            "/data",
		"/data/":           "/data",
		"//data//x":        "/data/x",
		"/etc/../data":     "/data",
		"/procfs":          "/procfs",
		"/usrdata":         "/usrdata",
		"/opt/data":        "/opt/data",
		"/opt":             "/opt",
		"/tmp/work":        "/tmp/work",
		"/var/lib/data":    "/var/lib/data",
		"/home/user/cache": "/home/user/cache",
		"/a:b":             "/a:b", // the pinned CLI parses NAME:MOUNT_PATH at the first colon
	} {
		got, err := validateSharedFilesystemMounts([]SandboxSharedFilesystem{{Name: "data", MountPath: raw}})
		if err != nil || len(got) != 1 || got[0].MountPath != want {
			t.Errorf("mountPath %q = %+v (%v), want it mounted at %s", raw, got, err, want)
		}
	}
	if got, err := validateSharedFilesystemMounts(nil); got != nil || err != nil {
		t.Errorf("no mounts = %+v (%v), want none", got, err)
	}
}

// A sandbox mounts only a filesystem of its own region: a name the workspace
// holds in another region is t003's 409 SHARED_FILESYSTEM_REGION_CONFLICT,
// naming the field and the flag, and nothing is started.
func TestSandboxCreateRefusesASharedFilesystemOfAnotherRegion(t *testing.T) {
	f := newMountFixture(t)
	f.fs.rows = append(f.fs.rows, store.SharedFilesystem{ID: "sfs-" + strings.Repeat("f", 20), WorkspaceID: "tea-a", Name: "agent-data", Region: "frankfurt", CreatedAt: time.Now()})
	rec := f.create(t, `[{"name":"agent-data","mountPath":"/data"}]`)
	_, code, message := errorBody(t, rec)
	if rec.Code != http.StatusConflict || code != CodeSharedFilesystemRegionConflict ||
		!strings.Contains(message, "sharedFilesystems") || !strings.Contains(message, "--shared-filesystem") || !strings.Contains(message, "frankfurt") {
		t.Fatalf("create = %d %s, want 409 %s naming the field, the flag and the region", rec.Code, rec.Body, CodeSharedFilesystemRegionConflict)
	}
	if calls, _ := f.agent.recorded(); len(calls) != 0 || len(f.os.lifecycleCalls()) != 0 {
		t.Fatalf("store calls %v and OpenSandbox calls %v, want none", calls, f.os.lifecycleCalls())
	}
}

// When the store's agent cannot make the filesystem's directory the create is
// refused, with no sandbox started: a 503 the caller may retry when the agent
// is down or failing, and a 500 when it refuses bex-api's request or answers
// for another filesystem.
func TestSandboxCreateFailsWhenTheStoreAgentFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status     int
		body, code string
		want       int
	}{
		"agent down":            {http.StatusServiceUnavailable, `{"error":"restarting"}`, CodeSharedFilesystemsUnavailable, http.StatusServiceUnavailable},
		"agent failing":         {http.StatusInternalServerError, `{"error":"xfs_quota: no such project"}`, CodeSharedFilesystemsUnavailable, http.StatusServiceUnavailable},
		"agent refuses":         {http.StatusBadRequest, `{"error":"bad id"}`, "", http.StatusInternalServerError},
		"another filesystem":    {http.StatusOK, `{"workspaceId":"tea-a","id":"sfs-00000000000000000000","usedBytes":0,"limitBytes":1}`, "", http.StatusInternalServerError},
		"an answer of no shape": {http.StatusOK, `ok`, "", http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSharedFilesystemFixture(t) // its OpenSandbox fails the test when asked
			f.svc.Records, f.svc.DefaultTemplate = &settlingRecords{}, "node"
			agent, client := newSFSAgent(t, nil)
			f.svc.SharedFilesystemAgent = client
			agent.fail(tc.status, tc.body)
			rec := f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","sharedFilesystems":[{"name":"agent-data","mountPath":"/data"}]}`)
			if rec.Code != tc.want {
				t.Fatalf("create = %d %s, want %d", rec.Code, rec.Body, tc.want)
			}
			if tc.code != "" {
				if _, code, _ := errorBody(t, rec); code != tc.code {
					t.Fatalf("create = %s, want code %s", rec.Body, tc.code)
				}
			}
			if calls, _ := agent.recorded(); len(calls) != 1 {
				t.Fatalf("store agent calls = %v, want one", calls)
			}
		})
	}

	t.Run("agent unreachable", func(t *testing.T) {
		f := newSharedFilesystemFixture(t)
		f.svc.Records, f.svc.DefaultTemplate = &settlingRecords{}, "node"
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close() // nothing listens there any more
		f.svc.SharedFilesystemAgent = NewSharedFilesystemAgent(srv.URL)
		rec := f.serve(http.MethodPost, "/v1/sandboxes", `{"ownerId":"tea-a","sharedFilesystems":[{"name":"agent-data","mountPath":"/data"}]}`)
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != CodeSharedFilesystemsUnavailable {
			t.Fatalf("create = %d %s, want 503 %s", rec.Code, rec.Body, CodeSharedFilesystemsUnavailable)
		}
	})
}

// A deployment that runs no store agent (BEX_SFS_AGENT_URL unset) answers a
// create that mounts a shared filesystem with the named 503, before any
// filesystem is made; a create that mounts none, and the shared-filesystem
// routes, work as before.
func TestSandboxCreateWithoutTheStoreAgentIsUnavailable(t *testing.T) {
	f := newMountFixture(t)
	f.svc.SharedFilesystemAgent = nil
	rec := f.create(t, `[{"name":"agent-data","mountPath":"/data"}]`)
	_, code, message := errorBody(t, rec)
	if rec.Code != http.StatusServiceUnavailable || code != CodeSharedFilesystemsUnavailable || !strings.Contains(message, "no shared filesystem store") {
		t.Fatalf("create = %d %s, want 503 %s saying there is no store", rec.Code, rec.Body, CodeSharedFilesystemsUnavailable)
	}
	if f.fs.writeCount() != 0 || len(f.os.lifecycleCalls()) != 0 {
		t.Fatalf("the refused create wrote %d filesystems and asked OpenSandbox %v", f.fs.writeCount(), f.os.lifecycleCalls())
	}
	if rec := f.create(t, ""); rec.Code != http.StatusCreated {
		t.Fatalf("a create that mounts nothing = %d %s, want 201", rec.Code, rec.Body)
	}
	if rec := f.serve(http.MethodPost, "/v1/shared-filesystems", `{"ownerId":"tea-a","name":"agent-data"}`); rec.Code != http.StatusCreated {
		t.Fatalf("shared filesystem create = %d %s, want 201", rec.Code, rec.Body)
	}
}

// w6/m888 t004 on the real store: a mount is kept with the sandbox's record,
// so get and list answer it while the sandbox lives and after it was
// terminated (status=terminated), the filesystem the mount created lists with
// the workspace's, and another sandbox of the workspace answers none.
func TestSandboxMountReadsBackPG(t *testing.T) {
	f := recordsFixture(t)
	f.svc.SharedFilesystems = f.st
	agent, client := newSFSAgent(t, f.os)
	f.svc.SharedFilesystemAgent = client

	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sharedFilesystems":[{"name":"agent-data","mountPath":"/data"}]}`, f.ws))
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, body)
	}
	f.settleCreates()
	var mounted Sandbox
	_ = json.Unmarshal([]byte(body), &mounted)
	plain := f.mustCreate(t, "")
	want := []SandboxSharedFilesystem{{Name: "agent-data", MountPath: "/data"}}

	code, body = f.do(t, http.MethodGet, "/v1/shared-filesystems?ownerId="+f.ws, "")
	var filesystems []SharedFilesystem
	if err := json.Unmarshal([]byte(body), &filesystems); err != nil || code != http.StatusOK || len(filesystems) != 1 || filesystems[0].Name != "agent-data" {
		t.Fatalf("shared filesystems = %d %s, want the one the mount created", code, body)
	}
	if calls, _ := agent.recorded(); !slices.Equal(calls, []string{f.ws + "/" + filesystems[0].ID}) {
		t.Fatalf("store agent calls = %v, want one for %s", calls, filesystems[0].ID)
	}

	check := func(when, query string) {
		t.Helper()
		_, _, raw := f.getSandbox(t, "id-a", mounted.ID)
		if got, _ := mountsOf(t, []byte(raw)); !slices.Equal(got, want) {
			t.Fatalf("get %s = %s, want sharedFilesystems %+v", when, raw, want)
		}
		code, body := f.do(t, http.MethodGet, "/v1/sandboxes?ownerId="+f.ws+query, "")
		var items []struct {
			Sandbox json.RawMessage `json:"sandbox"`
		}
		if err := json.Unmarshal([]byte(body), &items); err != nil || code != http.StatusOK {
			t.Fatalf("list %s = %d %s", when, code, body)
		}
		seen := 0
		for _, item := range items {
			var box struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(item.Sandbox, &box)
			got, present := mountsOf(t, item.Sandbox)
			switch box.ID {
			case mounted.ID:
				seen++
				if !slices.Equal(got, want) {
					t.Fatalf("list %s item %s, want sharedFilesystems %+v", when, item.Sandbox, want)
				}
			case plain.ID:
				if present {
					t.Fatalf("list %s item %s has sharedFilesystems, want it absent", when, item.Sandbox)
				}
			}
		}
		if seen != 1 {
			t.Fatalf("list %s = %s, want %s once", when, body, mounted.ID)
		}
	}
	check("while it runs", "")
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+mounted.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", code, body)
	}
	check("once terminated", "&status=terminated")
}

// w8-routine/m986: Render's `readOnly` mount. A create that mounts one
// filesystem read-only and another read-write answers 201 with readOnly true
// on the first and no readOnly on the second, as Render's clients omit it when
// false (an explicit false included); OpenSandbox is asked to mount the first
// read-only and the second read-write; get and list answer the same, and so
// does the sandbox after a resume, which mounts it again from the spec its
// create sent. A read-only mount of a name the workspace does not have still
// creates the filesystem, as a read-write one does.
func TestSandboxMountsASharedFilesystemReadOnly(t *testing.T) {
	f := newMountFixture(t)
	rec := f.create(t, `[{"name":"dataset","mountPath":"/data","readOnly":true},{"name":"scratch","mountPath":"/scratch","readOnly":false},{"name":"out","mountPath":"/out"}]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	want := []SandboxSharedFilesystem{{Name: "dataset", MountPath: "/data", ReadOnly: true}, {Name: "scratch", MountPath: "/scratch"}, {Name: "out", MountPath: "/out"}}
	wantJSON := `[{"name":"dataset","mountPath":"/data","readOnly":true},{"name":"scratch","mountPath":"/scratch"},{"name":"out","mountPath":"/out"}]`
	answered := func(what string, raw []byte) {
		t.Helper()
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			t.Fatalf("%s answer %s: %v", what, raw, err)
		}
		if got := string(keys["sharedFilesystems"]); got != wantJSON {
			t.Fatalf("%s answered sharedFilesystems %s, want %s", what, got, wantJSON)
		}
	}
	answered("the create", rec.Body.Bytes())
	var created Sandbox
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	list := f.serve(http.MethodGet, "/v1/shared-filesystems?ownerId=tea-a", "")
	var filesystems []SharedFilesystem
	if err := json.Unmarshal(list.Body.Bytes(), &filesystems); err != nil || len(filesystems) != 3 {
		t.Fatalf("shared filesystems = %s, want the three the mounts created, the read-only one included", list.Body)
	}
	readOnly := map[string]bool{}
	for _, v := range f.os.box(f.os.idOf(created.ID)).volumes {
		readOnly[v.MountPath] = v.ReadOnly
	}
	if !maps.Equal(readOnly, map[string]bool{"/data": true, "/scratch": false, "/out": false}) {
		t.Fatalf("OpenSandbox was asked to mount %v (mount path: read-only), want only /data read-only", readOnly)
	}

	get := f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "")
	answered("get", get.Body.Bytes())
	answered("the list", f.listed(t, created.ID))
	if got, _ := mountsOf(t, get.Body.Bytes()); !slices.Equal(got, want) {
		t.Fatalf("get reads %+v, want %+v", got, want)
	}

	creates := countCalls(f.os.lifecycleCalls(), "create ")
	if resumed := f.suspendAndResume(t, created.ID); resumed.Code != http.StatusNoContent {
		t.Fatalf("resume = %d %s, want 204", resumed.Code, resumed.Body)
	}
	answered("get after a resume", f.serve(http.MethodGet, "/v1/sandboxes/"+created.ID+"?ownerId=tea-a", "").Body.Bytes())
	if n := countCalls(f.os.lifecycleCalls(), "create "); n != creates {
		t.Fatalf("the resume created %d sandboxes; it mounts from the create's spec", n-creates)
	}
	if v := f.os.box(f.os.idOf(created.ID)).volumes; len(v) != 3 || !v[0].ReadOnly || v[1].ReadOnly {
		t.Fatalf("after the resume the sandbox's spec mounts %+v, want /data still read-only", v)
	}
}

// w8-routine/m986: once the delete answers, the store's agent is asked to
// remove the filesystem's directory, and a purge that fails is retried until
// it is done; the delete's 204 never waits for it.
func TestSharedFilesystemDeletePurgesItsDataAfterTheAnswer(t *testing.T) {
	backoff := sharedFilesystemPurgeBackoff
	sharedFilesystemPurgeBackoff = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond}
	t.Cleanup(func() { sharedFilesystemPurgeBackoff = backoff })
	f := newMountFixture(t)
	if rec := f.create(t, `[{"name":"data","mountPath":"/data"},{"name":"other","mountPath":"/other"}]`); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	idOf := func(name string) string {
		for _, fs := range f.fs.rows {
			if fs.Name == name {
				return fs.ID
			}
		}
		t.Fatalf("no filesystem %s", name)
		return ""
	}
	data, other := idOf("data"), idOf("other")
	waitPurged := func(id string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for slices.Contains(f.agent.heldFilesystems("tea-a"), id) {
			if time.Now().After(deadline) {
				calls, _ := f.agent.recorded()
				t.Fatalf("the store still holds %s's directory (agent calls %v)", id, calls)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	if rec := f.serve(http.MethodDelete, "/v1/shared-filesystems/"+data, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s, want 204", rec.Code, rec.Body)
	}
	waitPurged(data)
	if held := f.agent.heldFilesystems("tea-a"); !slices.Equal(held, []string{other}) {
		t.Fatalf("the store holds %v, want only %s", held, other)
	}

	f.agent.fail(http.StatusServiceUnavailable, `{"error":"restarting"}`)
	if rec := f.serve(http.MethodDelete, "/v1/shared-filesystems/"+other, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete with the store down = %d %s, want 204: the purge runs after the answer", rec.Code, rec.Body)
	}
	for deadline := time.Now().Add(5 * time.Second); countCalls(func() []string { c, _ := f.agent.recorded(); return c }(), "DELETE tea-a/"+other) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the purge never asked the store")
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.agent.fail(0, "")
	waitPurged(other)
}

// deletedDuringCreate is a record store whose shared filesystems a delete
// removed while a create resolved them: it refuses the create's live record,
// as the store's share-locked read does.
type deletedDuringCreate struct{ settlingRecords }

func (d *deletedDuringCreate) RecordSandbox(ctx context.Context, r store.SandboxRecord) error {
	if len(r.SharedFilesystems) > 0 && r.TerminatedAt == nil {
		return fmt.Errorf("sandbox %s: %w", r.SandboxID, store.ErrSharedFilesystemDeleted)
	}
	return d.settlingRecords.RecordSandbox(ctx, r)
}

// A create whose filesystem a delete removed before its record was written is
// refused with a 409 naming the field, and OpenSandbox is never asked: no
// sandbox mounts a filesystem that no longer exists.
func TestSandboxCreateRacingADeleteOfItsFilesystemIsRefused(t *testing.T) {
	f := newMountFixture(t)
	f.svc.Records = &deletedDuringCreate{}
	rec := f.create(t, `[{"name":"data","mountPath":"/data"}]`)
	if _, code, _ := errorBody(t, rec); rec.Code != http.StatusConflict || code != CodeSharedFilesystemDeleted {
		t.Fatalf("create = %d %s, want 409 %s", rec.Code, rec.Body, CodeSharedFilesystemDeleted)
	}
	if n := countCalls(f.os.lifecycleCalls(), "create "); n != 0 {
		t.Fatalf("OpenSandbox was asked to create %d sandboxes", n)
	}
}

// w8-routine/m986 end to end on the control-plane store: a read-only mount
// reads back from the record as readOnly, and the filesystem it mounts cannot
// be deleted while its sandbox has not ended, running or suspended (Render's
// 409 shared_filesystem_in_use). Once the sandbox is terminated the delete
// answers 204, the store's agent removes the directory, and the name is free:
// a create of it makes a new filesystem.
func TestSharedFilesystemDeleteWaitsForItsSandboxesPG(t *testing.T) {
	f := recordsFixture(t)
	f.svc.SharedFilesystems = f.st
	agent, client := newSFSAgent(t, f.os)
	f.svc.SharedFilesystemAgent = client

	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sharedFilesystems":[{"name":"dataset","mountPath":"/data","readOnly":true}]}`, f.ws))
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, body)
	}
	f.settleCreates()
	var mounted Sandbox
	_ = json.Unmarshal([]byte(body), &mounted)
	if _, _, raw := f.getSandbox(t, "id-a", mounted.ID); !strings.Contains(raw, `"sharedFilesystems":[{"name":"dataset","mountPath":"/data","readOnly":true}]`) {
		t.Fatalf("get = %s, want the read-only mount", raw)
	}
	code, body = f.do(t, http.MethodGet, "/v1/shared-filesystems?ownerId="+f.ws, "")
	var filesystems []SharedFilesystem
	if err := json.Unmarshal([]byte(body), &filesystems); err != nil || len(filesystems) != 1 {
		t.Fatalf("shared filesystems = %d %s", code, body)
	}
	sfsID := filesystems[0].ID

	inUse := func(when string) {
		t.Helper()
		code, body := f.do(t, http.MethodDelete, "/v1/shared-filesystems/"+sfsID, "")
		if code != http.StatusConflict || !strings.Contains(body, `"code":"shared_filesystem_in_use"`) {
			t.Fatalf("delete while the sandbox %s = %d %s, want 409 shared_filesystem_in_use", when, code, body)
		}
	}
	inUse("runs")
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+mounted.ID+"/suspend?ownerId="+f.ws, ""); code != http.StatusAccepted && code != http.StatusNoContent {
		t.Fatalf("suspend = %d %s", code, body)
	}
	inUse("is suspended")
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+mounted.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", code, body)
	}
	if code, body := f.do(t, http.MethodDelete, "/v1/shared-filesystems/"+sfsID, ""); code != http.StatusNoContent {
		t.Fatalf("delete once the sandbox is terminated = %d %s, want 204", code, body)
	}
	for deadline := time.Now().Add(5 * time.Second); slices.Contains(agent.heldFilesystems(f.ws), sfsID); {
		if time.Now().After(deadline) {
			calls, _ := agent.recorded()
			t.Fatalf("the store still holds %s (agent calls %v)", sfsID, calls)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if code, body := f.do(t, http.MethodDelete, "/v1/shared-filesystems/"+sfsID, ""); code != http.StatusNotFound {
		t.Fatalf("a second delete = %d %s, want 404", code, body)
	}
	code, body = f.do(t, http.MethodPost, "/v1/shared-filesystems", fmt.Sprintf(`{"ownerId":%q,"name":"dataset"}`, f.ws))
	if code != http.StatusCreated || strings.Contains(body, sfsID) {
		t.Fatalf("a create of the deleted name = %d %s, want 201 with a new id", code, body)
	}
	// The terminated sandbox still reads its mount, as an ended sandbox does.
	if _, _, raw := f.getSandbox(t, "id-a", mounted.ID); !strings.Contains(raw, `"readOnly":true`) {
		t.Fatalf("the terminated sandbox reads %s, want its read-only mount", raw)
	}
}
