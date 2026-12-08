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

package edgecache

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// w9/m850. A tier replica's proxy that restarts in place (an OOM kill, a
// crash, a liveness restart) keeps its pod's emptyDir, and reloads what it
// stored there: every entry filled under the stamps its control file still
// shows answers HIT with no request to the app, and none filled before a purge,
// a deploy or a profile switch it missed is served again.

// versioned is an app whose pages name the version it serves now, so a page
// stored before a version change is told from one after.
type versioned struct {
	hits    atomic.Int64
	version atomic.Int64
}

func (o *versioned) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.hits.Add(1)
	w.Header().Set("Cache-Control", "max-age=600")
	switch r.URL.Path {
	case "/moved":
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(http.StatusMovedPermanently)
		return
	case "/big.css":
		_, _ = fmt.Fprintf(w, "v%d:%s", o.version.Load(), strings.Repeat("b", 3*diskBlock))
		return
	}
	_, _ = fmt.Fprintf(w, "v%d:%s", o.version.Load(), r.URL.Path)
}

// tierProcess is one run of a tier replica's proxy on dir, as cmd/edge-cache
// starts it: a persisting cache with no profile of its own, which its control
// file gives it, read once before it serves.
type tierProcess struct {
	h    *Handler
	c    *Controller
	logs []string
}

func startTierProcess(t *testing.T, upstream *url.URL, dir, control string, now func() time.Time) *tierProcess {
	t.Helper()
	h := mustNew(t, upstream, Config{MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Dir: dir, Persist: true, Now: now})
	p := &tierProcess{h: h, c: NewController(h, control)}
	p.c.Logf = func(format string, args ...any) { p.logs = append(p.logs, fmt.Sprintf(format, args...)) }
	if err := p.c.Sync(); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *tierProcess) sync(t *testing.T) {
	t.Helper()
	if err := p.c.Sync(); err != nil {
		t.Fatal(err)
	}
}

// read sends the edge's GET for path and returns its status and body.
func read(h http.Handler, path string) (string, string) {
	w := get(h, "GET", "http://app.test"+path, map[string]string{"Accept-Encoding": "identity"})
	return w.Header().Get(StatusHeader), w.Body.String()
}

// restartFixture is an app and a control file with a purge stamp, a revision
// and a profile, as the operator annotates a tier pod.
type restartFixture struct {
	app         *versioned
	upstream    *url.URL
	dir         string
	control     string
	annotations map[string]string
}

func newRestartFixture(t *testing.T) *restartFixture {
	t.Helper()
	f := &restartFixture{app: &versioned{}, dir: t.TempDir(), control: filepath.Join(t.TempDir(), "annotations")}
	srv := httptest.NewServer(f.app)
	t.Cleanup(srv.Close)
	f.upstream, _ = url.Parse(srv.URL)
	f.annotations = map[string]string{
		PurgedAtAnnotation: "2026-12-07T10:00:00Z", RevisionAnnotation: "rev-1", ProfileAnnotation: ProfileAll,
	}
	writeControl(t, f.control, f.annotations)
	return f
}

func (f *restartFixture) start(t *testing.T) *tierProcess {
	t.Helper()
	return startTierProcess(t, f.upstream, f.dir, f.control, nil)
}

func (f *restartFixture) set(t *testing.T, name, value string) {
	t.Helper()
	f.annotations[name] = value
	writeControl(t, f.control, f.annotations)
}

var warmPaths = []string{"/a.css", "/b.js", "/moved", "/big.css"}

func (f *restartFixture) warm(t *testing.T, p *tierProcess) {
	t.Helper()
	for _, path := range warmPaths {
		if s, _ := read(p.h, path); s != statusMiss {
			t.Fatalf("warming %s = %s, want MISS", path, s)
		}
		if s, _ := read(p.h, path); s != statusHit {
			t.Fatalf("warmed %s = %s, want HIT", path, s)
		}
	}
}

func TestAProxyRestartedInPlaceAnswersWhatItStoredWithNoRequestToTheApp(t *testing.T) {
	f := newRestartFixture(t)
	first := f.start(t)
	f.warm(t, first)
	want := map[string]string{}
	for _, path := range warmPaths {
		_, want[path] = read(first.h, path)
	}
	firstSize, firstIndex := first.h.size, first.h.index
	before := f.app.hits.Load()

	// The process dies with no warning (kill -9): nothing it holds in memory
	// survives, the directory does.
	second := f.start(t)
	for _, path := range warmPaths {
		w := get(second.h, "GET", "http://app.test"+path, map[string]string{"Accept-Encoding": "identity"})
		if s := w.Header().Get(StatusHeader); s != statusHit || w.Body.String() != want[path] {
			t.Fatalf("after the restart %s = %s %q, want the stored page as a HIT", path, s, w.Body.String())
		}
		if w.Header().Get("Age") == "" {
			t.Fatalf("a reloaded page carries no Age")
		}
	}
	if w := get(second.h, "GET", "http://app.test/moved", nil); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/elsewhere" {
		t.Fatalf("a reloaded redirect answers %d to %q", w.Code, w.Header().Get("Location"))
	}
	if got := f.app.hits.Load(); got != before {
		t.Fatalf("app requests after the restart = %d, want none", got-before)
	}
	if second.h.size != firstSize || second.h.index != firstIndex {
		t.Fatalf("reloaded charges %d disk and %d index bytes, want the first process's %d and %d", second.h.size, second.h.index, firstSize, firstIndex)
	}
	if !slices.Contains(second.logs, fmt.Sprintf("edge-cache: reloaded %d entries, dropped 0", len(warmPaths))) {
		t.Fatalf("logged %q, want the reload counted", second.logs)
	}
}

// A purge, a deploy or a profile switch the control file shows when the
// process comes back empties what it reloaded.
func TestAPurgeADeployOrASwitchMissedWhileDownDropsWhatWasReloaded(t *testing.T) {
	for name, change := range map[string][2]string{
		"a manual purge":     {PurgedAtAnnotation, "2026-12-07T11:00:00Z"},
		"a deploy":           {RevisionAnnotation, "rev-2"},
		"a profile switch":   {ProfileAnnotation, ProfileStatic},
		"caching turned off": {ProfileAnnotation, ProfileNone},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRestartFixture(t)
			first := f.start(t)
			f.warm(t, first)
			f.app.version.Store(2)
			f.set(t, change[0], change[1])
			second := f.start(t)
			if second.h.size != 0 || second.h.index != 0 || len(second.h.entries) != 0 {
				t.Fatalf("kept %d entries (%d bytes) filled before the change", len(second.h.entries), second.h.size)
			}
			if got := files(t, f.dir); len(got) != 0 {
				t.Fatalf("%s holds %v, want what was dropped removed", f.dir, got)
			}
			if change[0] == ProfileAnnotation && change[1] != ProfileStatic {
				return // not a caching profile: every request passes through
			}
			if s, body := read(second.h, "/a.css"); s != statusMiss || !strings.HasPrefix(body, "v2:") {
				t.Fatalf("after the change = %s %q, want the new version filled", s, body)
			}
		})
	}
}

// The kubelet refreshes the control file on its own schedule, so a process
// that restarts right after a purge can read the file from before it. It
// keeps what it reloaded until the file shows the purge, and then drops it,
// as a process that never stopped would: it never serves a pre-purge page once
// it has read the purge.
func TestAReloadReadingALaggingControlFilePurgesWhenTheFileCatchesUp(t *testing.T) {
	f := newRestartFixture(t)
	first := f.start(t)
	f.warm(t, first)
	f.app.version.Store(2)
	second := f.start(t) // the file does not show the purge yet
	if s, body := read(second.h, "/a.css"); s != statusHit || !strings.HasPrefix(body, "v0:") {
		t.Fatalf("before the file shows the purge = %s %q", s, body)
	}
	f.set(t, PurgedAtAnnotation, "2026-12-07T11:00:00Z")
	second.sync(t)
	for _, path := range []string{"/a.css", "/b.js", "/big.css"} {
		for _, want := range []string{statusMiss, statusHit} {
			if s, body := read(second.h, path); s != want || !strings.HasPrefix(body, "v2:") {
				t.Fatalf("%s once the file shows the purge = %s %q, want a %s of the new version", path, s, body, want)
			}
		}
	}
	if got := files(t, f.dir); len(got) != 6 {
		// The three refilled pages, a body and a metadata file each: the
		// pre-purge files are gone.
		t.Fatalf("%s holds %v after the refills", f.dir, got)
	}
}

// What a crash leaves half-written is never served: a metadata file cut
// short, a body of another size than its record, a body no record names (a
// fill in flight) and a record whose body is gone are removed, and the cache
// is charged for exactly what it kept.
func TestAReloadDropsWhatACrashLeftHalfWritten(t *testing.T) {
	f := newRestartFixture(t)
	first := f.start(t)
	f.warm(t, first)
	metaOf := func(path string) (*entry, string) {
		t.Helper()
		el := first.h.entries[cacheKey(request("GET", path))]
		if el == nil {
			t.Fatalf("%s is not stored", path)
		}
		e := el.Value.(*entry)
		return e, e.meta
	}
	_, tornMeta := metaOf("/a.css")
	raw, err := os.ReadFile(tornMeta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tornMeta, raw[:len(raw)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	short, _ := metaOf("/big.css")
	if err := os.Truncate(short.file, short.size-1); err != nil {
		t.Fatal(err)
	}
	gone, _ := metaOf("/b.js")
	if err := os.Remove(gone.file); err != nil {
		t.Fatal(err)
	}
	inFlight := filepath.Join(f.dir, "fill-123456")
	if err := os.WriteFile(inFlight, []byte("half a body"), 0o600); err != nil {
		t.Fatal(err)
	}
	strayTemp := filepath.Join(f.dir, "999.meta.tmp")
	if err := os.WriteFile(strayTemp, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	second := f.start(t)
	if len(second.h.entries) != 1 {
		t.Fatalf("kept %d entries, want only the whole redirect", len(second.h.entries))
	}
	if s, _ := read(second.h, "/moved"); s != statusHit {
		t.Fatalf("the whole entry = %s, want HIT", s)
	}
	var size, index int64
	for el := second.h.lru.Front(); el != nil; el = el.Next() {
		s, i := second.h.charge(el.Value.(*entry))
		size, index = size+s, index+i
	}
	if second.h.size != size || second.h.index != index || size != diskBlock {
		t.Fatalf("charged %d disk and %d index bytes, want the kept entries' %d and %d (one metadata block)", second.h.size, second.h.index, size, index)
	}
	got := files(t, f.dir)
	if len(got) != 1 || !strings.HasSuffix(got[0], metaSuffix) {
		t.Fatalf("%s holds %v, want only the kept redirect's metadata", f.dir, got)
	}
	for _, path := range []string{"/a.css", "/b.js", "/big.css"} {
		if s, body := read(second.h, path); s != statusMiss || !strings.HasPrefix(body, "v0:") {
			t.Fatalf("%s whose files were damaged = %s %q, want a MISS filled whole", path, s, body)
		}
	}
}

// A metadata file names its body by name alone; one naming a path out of the
// directory does not parse.
func TestARecordNamesItsBodyInTheCacheDirectoryOnly(t *testing.T) {
	for _, body := range []string{"../escape", "/etc/passwd", ".", "..", `a\b`} {
		raw := fmt.Sprintf(`{"key":"k","status":200,"header":{},"size":1,"body":%q,"profile":"x"}`, body)
		if _, err := decodeRecord([]byte(raw)); err == nil {
			t.Errorf("a record naming %q parsed", body)
		}
	}
	if _, err := decodeRecord([]byte(`{"key":"k","status":200,"header":{},"size":1,"body":"fill-1","profile":"x"}`)); err != nil {
		t.Fatalf("a record naming a file in the directory: %v", err)
	}
}

// A page past its retention when the process comes back is dropped, and of
// two records of one key (a revalidation that replaced an entry as the
// process died) the later is kept.
func TestAReloadDropsExpiredPagesAndKeepsTheLatestRecordOfAKey(t *testing.T) {
	f := newRestartFixture(t)
	clock := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	first := startTierProcess(t, f.upstream, f.dir, f.control, now)
	read(first.h, "/a.css")
	read(first.h, "/b.js")
	clock = clock.Add(11 * time.Minute) // past max-age=600, no validator to keep them
	second := startTierProcess(t, f.upstream, f.dir, f.control, now)
	if len(second.h.entries) != 0 || len(files(t, f.dir)) != 0 {
		t.Fatalf("kept %d expired entries, %v on disk", len(second.h.entries), files(t, f.dir))
	}

	// A second record of /b.js, as if its replacement was written and the
	// process died before removing the first: it is older, so it loses.
	third := newRestartFixture(t)
	p := startTierProcess(t, third.upstream, third.dir, third.control, nil)
	read(p.h, "/b.js")
	el := p.h.entries[cacheKey(request("GET", "/b.js"))]
	older := *el.Value.(*entry)
	older.meta, older.stored = "", older.stored.Add(-time.Minute)
	older.header = older.header.Clone()
	older.header.Set("X-Older", "1")
	p.h.writeMeta(&older)
	if older.meta == "" {
		t.Fatal("no metadata written")
	}
	again := startTierProcess(t, third.upstream, third.dir, third.control, nil)
	w := get(again.h, "GET", "http://app.test/b.js", map[string]string{"Accept-Encoding": "identity"})
	if w.Header().Get(StatusHeader) != statusHit || w.Header().Get("X-Older") != "" {
		t.Fatalf("of two records of a key = %s X-Older %q, want the later one", w.Header().Get(StatusHeader), w.Header().Get("X-Older"))
	}
	if metas := slices.DeleteFunc(files(t, third.dir), func(n string) bool { return !strings.HasSuffix(n, metaSuffix) }); len(metas) != 1 {
		t.Fatalf("metadata files %v, want the older record removed", metas)
	}
}

// Until its first control read a restarted process serves nothing it
// reloaded: it cannot yet tell what the file allows.
func TestAReloadedEntryWaitsForTheFirstControlRead(t *testing.T) {
	f := newRestartFixture(t)
	first := f.start(t)
	f.warm(t, first)
	h := mustNew(t, f.upstream, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Dir: f.dir, Persist: true})
	if len(h.entries) != 0 || len(h.reloaded) != len(warmPaths) {
		t.Fatalf("before the first read: %d entries served, %d waiting", len(h.entries), len(h.reloaded))
	}
	if s, _ := read(h, "/a.css"); s != statusMiss {
		t.Fatalf("a reloaded page before the first read = %s, want MISS", s)
	}
}

// Every way an entry leaves a persisting cache removes its metadata file too:
// a purge, an eviction and a replacement.
func TestAPersistingCacheRemovesTheMetadataOfEveryEntryThatLeaves(t *testing.T) {
	f := newRestartFixture(t)
	p := f.start(t)
	f.warm(t, p)
	if got := files(t, f.dir); len(got) != 2*len(warmPaths)-1 {
		t.Fatalf("%s holds %v, want a body and a metadata file per page", f.dir, got)
	}
	f.set(t, PurgedAtAnnotation, "2026-12-07T11:00:00Z")
	p.sync(t)
	if got := files(t, f.dir); len(got) != 0 {
		t.Fatalf("after a purge %s holds %v", f.dir, got)
	}

	// Room for two one-block pages and their metadata blocks.
	small := mustNew(t, f.upstream, Config{MaxBytes: 4 * diskBlock, MaxIndexBytes: 1 << 20, MaxObjectBytes: 1 << 16,
		Dir: t.TempDir(), Persist: true, Profile: ProfileAll})
	read(small, "/a.css")
	read(small, "/b.js")
	read(small, "/c.js") // evicts /a.css
	if got := files(t, small.cfg.Dir); len(got) != 4 {
		t.Fatalf("after an eviction %s holds %v, want two pages' four files", small.cfg.Dir, got)
	}
	if small.size != 4*diskBlock {
		t.Fatalf("charged %d, want two bodies and two metadata files, a block each", small.size)
	}
}

// A header value HTTP allows but JSON cannot carry (a byte that is not
// UTF-8) would come back altered, so such an entry is neither reloaded nor
// transferred: it is served while the process lives, and refills after.
func TestAnEntryWhoseHeaderIsNotUTF8NeitherReloadsNorTransfers(t *testing.T) {
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Disposition", "attachment; filename=\"caf\xe9.txt\"")
		_, _ = w.Write([]byte("latin-1"))
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	upstream, _ := url.Parse(srv.URL)
	dir, control := t.TempDir(), filepath.Join(t.TempDir(), "annotations")
	writeControl(t, control, map[string]string{ProfileAnnotation: ProfileAll})
	first := startTierProcess(t, upstream, dir, control, nil)
	read(first.h, "/file.txt")
	w := get(first.h, "GET", "http://app.test/file.txt", map[string]string{"Accept-Encoding": "identity"})
	if w.Header().Get(StatusHeader) != statusHit || w.Header().Get("Content-Disposition") != "attachment; filename=\"caf\xe9.txt\"" {
		t.Fatalf("while the process lives = %s %q", w.Header().Get(StatusHeader), w.Header().Get("Content-Disposition"))
	}
	el := first.h.entries[cacheKey(request("GET", "/file.txt"))]
	if _, err := transferHead(el.Value.(*entry)); err == nil {
		t.Fatal("an entry with a non-UTF-8 header has a transfer record")
	}
	second := startTierProcess(t, upstream, dir, control, nil)
	if s, _ := read(second.h, "/file.txt"); s != statusMiss {
		t.Fatalf("after a restart = %s, want a MISS: the header could not be kept as it came", s)
	}
}
