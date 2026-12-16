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
// "LIST"; GET /v1/workspaces/{ws} with one's usage, recording "GET <ws>"; and
// DELETE /v1/workspaces/{ws} by forgetting it, recording "DELETE <ws>". With
// status set it answers that and body instead. It records the OpenSandbox
// lifecycle calls made before each call.
type fakeSFSAgent struct {
	mu        sync.Mutex
	calls     []string
	before    [][]string // OpenSandbox's lifecycle calls when each call came
	status    int
	body      string
	usedBytes int64           // what each filesystem reports using
	held      map[string]bool // the workspaces the store holds data of
	os        *fakeOpenSandbox
}

func (a *fakeSFSAgent) serve(w http.ResponseWriter, r *http.Request) {
	rest, _ := strings.CutPrefix(r.URL.Path, "/v1/workspaces")
	rest = strings.TrimPrefix(rest, "/")
	ws, id, isFilesystem := strings.Cut(rest, "/filesystems/")
	var call string
	switch {
	case r.Method == http.MethodPut && isFilesystem:
		call = ws + "/" + id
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
	switch {
	case isFilesystem:
		a.held[ws] = true
		_, _ = fmt.Fprintf(w, `{"workspaceId":%q,"id":%q,"usedBytes":%d,"limitBytes":107374182400}`, ws, id, a.usedBytes)
	case call == "LIST":
		var listed []map[string]any
		for _, held := range slices.Sorted(maps.Keys(a.held)) {
			listed = append(listed, map[string]any{"workspaceId": held, "usedBytes": a.usedBytes})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"workspaces": listed})
	case r.Method == http.MethodGet:
		_, _ = fmt.Fprintf(w, `{"workspaceId":%q,"usedBytes":%d,"filesystems":[]}`, rest, a.usedBytes)
	default:
		delete(a.held, rest)
		w.WriteHeader(http.StatusNoContent)
	}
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
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(callerCtx()))
	return rec
}

// create posts a create in tea-a with the given sharedFilesystems JSON ("" for
// none) and waits for a create that answered to settle.
func (f *mountFixture) create(t *testing.T, mounts string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"ownerId":"tea-a"}`
	if mounts != "" {
		body = `{"ownerId":"tea-a","sharedFilesystems":` + mounts + `}`
	}
	rec := f.serve(http.MethodPost, "/v1/sandboxes", body)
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
		"five entries":               {`[{"name":"a","mountPath":"/a"},{"name":"b","mountPath":"/b"},{"name":"c","mountPath":"/c"},{"name":"d","mountPath":"/d"},{"name":"e","mountPath":"/e"}]`, CodeSharedFilesystemMountInvalid},
		"the same entry twice":       {`[{"name":"a","mountPath":"/a"},{"name":"a","mountPath":"/a"}]`, CodeSharedFilesystemMountInvalid},
		"one filesystem twice":       {`[{"name":"a","mountPath":"/a"},{"name":"a","mountPath":"/b"}]`, CodeSharedFilesystemMountInvalid},
		"two at one path":            {`[{"name":"a","mountPath":"/a"},{"name":"b","mountPath":"/a/"}]`, CodeSharedFilesystemMountInvalid},
		"one inside another":         {`[{"name":"a","mountPath":"/data"},{"name":"b","mountPath":"/data/x"}]`, CodeSharedFilesystemMountInvalid},
		"one over another":           {`[{"name":"a","mountPath":"/data/x"},{"name":"b","mountPath":"/data"}]`, CodeSharedFilesystemMountInvalid},
		"an uppercase name":          {`[{"name":"Data","mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"no name":                    {`[{"mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"a 64-character name":        {`[{"name":"` + strings.Repeat("a", 64) + `","mountPath":"/data"}]`, CodeSharedFilesystemNameInvalid},
		"no mount path":              {`[{"name":"data"}]`, CodeSharedFilesystemMountInvalid},
		"a relative path":            {`[{"name":"data","mountPath":"data"}]`, CodeSharedFilesystemMountInvalid},
		"the root":                   {`[{"name":"data","mountPath":"/"}]`, CodeSharedFilesystemMountInvalid},
		"the root, uncleaned":        {`[{"name":"data","mountPath":"/./"}]`, CodeSharedFilesystemMountInvalid},
		"/proc":                      {`[{"name":"data","mountPath":"/proc"}]`, CodeSharedFilesystemMountInvalid},
		"inside /proc":               {`[{"name":"data","mountPath":"/proc/x"}]`, CodeSharedFilesystemMountInvalid},
		"/etc":                       {`[{"name":"data","mountPath":"/etc"}]`, CodeSharedFilesystemMountInvalid},
		"inside /usr":                {`[{"name":"data","mountPath":"/usr/local"}]`, CodeSharedFilesystemMountInvalid},
		"inside /sys":                {`[{"name":"data","mountPath":"/sys/fs/cgroup"}]`, CodeSharedFilesystemMountInvalid},
		"inside /dev":                {`[{"name":"data","mountPath":"/dev/shm"}]`, CodeSharedFilesystemMountInvalid},
		"inside /var/run":            {`[{"name":"data","mountPath":"/var/run/x"}]`, CodeSharedFilesystemMountInvalid},
		"/etc through ..":            {`[{"name":"data","mountPath":"/data/../etc"}]`, CodeSharedFilesystemMountInvalid},
		"the runtime's own files":    {`[{"name":"data","mountPath":"/opt/opensandbox"}]`, CodeSharedFilesystemMountInvalid},
		"inside the runtime's":       {`[{"name":"data","mountPath":"/opt/opensandbox/bin"}]`, CodeSharedFilesystemMountInvalid},
		"over the runtime's":         {`[{"name":"data","mountPath":"/opt"}]`, CodeSharedFilesystemMountInvalid},
		"over the runtime's, via ..": {`[{"name":"data","mountPath":"/opt/opensandbox/.."}]`, CodeSharedFilesystemMountInvalid},
		"the /tmp keeper":            {`[{"name":"data","mountPath":"/tmp/.bex-keep"}]`, CodeSharedFilesystemMountInvalid},
		"over the /tmp keeper":       {`[{"name":"data","mountPath":"/tmp"}]`, CodeSharedFilesystemMountInvalid},
		"a control character":        {`[{"name":"data","mountPath":"/da\nta"}]`, CodeSharedFilesystemMountInvalid},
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
