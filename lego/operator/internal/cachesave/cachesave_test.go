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

package cachesave

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachesave/cachesavetest"
)

const (
	bucket = "bex-build-cache"
	prefix = "ws/app/layer-cache/"
)

// rig is one cache-save run's world: BuildKit's layout and archive
// directories, an S3 store over a directory, and the phase's Config with
// BuildKit already done exporting.
type rig struct {
	t                  *testing.T
	dir, layout, xdg   string
	store              *cachesavetest.Store
	cfg                Config
	logFile, storeRoot string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	r := &rig{t: t, dir: dir, layout: filepath.Join(dir, "cache-out"), xdg: filepath.Join(dir, "xdg-out"),
		storeRoot: filepath.Join(dir, "store"), logFile: filepath.Join(dir, "requests")}
	for _, d := range []string{r.layout, r.xdg, r.storeRoot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.store = cachesavetest.New(t, r.storeRoot)
	r.store.LogTo(r.logFile)
	r.cfg = Config{
		Endpoint: r.store.URL, AccessKey: "key", SecretKey: "secret",
		Bucket: bucket, LayerPrefix: prefix, LayerDir: r.layout, LayerMax: 1 << 30,
		Budget:    30 * time.Second,
		ReadyFile: filepath.Join(dir, "cache-ready"), AliveFIFO: filepath.Join(dir, "buildkit-alive"),
		OutcomeFile: filepath.Join(dir, "termination-log"),
	}
	r.write(filepath.Join(dir, "cache-ready"), "")
	return r
}

func (r *rig) write(path, body string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o444); err != nil {
		r.t.Fatal(err)
	}
}

// writeLayout writes BuildKit's layout of blobs, each named for its digest,
// with the index and the layout marker, and returns the blobs' names.
func (r *rig) writeLayout(blobs ...string) []string {
	r.t.Helper()
	names := make([]string, 0, len(blobs))
	for _, b := range blobs {
		sum := sha256.Sum256([]byte(b))
		name := hex.EncodeToString(sum[:])
		r.write(filepath.Join(r.layout, "blobs", "sha256", name), b)
		names = append(names, name)
	}
	r.write(filepath.Join(r.layout, "index.json"), `{"schemaVersion":2,"manifests":[]}`)
	r.write(filepath.Join(r.layout, "oci-layout"), `{"imageLayoutVersion":"1.0.0"}`)
	return names
}

// run runs the phase, failing the test if it does not end within 20 s:
// nothing a tenant leaves in the trees may hold it.
func (r *rig) run() {
	r.t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(context.Background(), r.cfg, io.Discard)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		r.t.Fatal("cache-save is still running")
	}
}

// outcome is the phase's termination log.
func (r *rig) outcome() []string {
	b, _ := os.ReadFile(r.cfg.OutcomeFile)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func (r *rig) requests() []string {
	b, _ := os.ReadFile(r.logFile)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// TestCacheSaveStoresRegularLayout: what is stored is the layout aws-cli's
// script stored, byte for byte under the same keys, and nothing else in the
// tree: the index, the layout marker and every regular blob named for its
// digest, a large one in parts. A blob the store already holds at its size is
// not sent again, and one no layout names any more is pruned.
func TestCacheSaveStoresRegularLayout(t *testing.T) {
	r := newRig(t)
	large := strings.Repeat("0123456789abcdef", partSize/16) + "tail"
	names := r.writeLayout("config", "layer bytes", large, "unchanged layer")
	unchanged := names[3]
	r.write(filepath.Join(r.storeRoot, bucket, prefix, "blobs", "sha256", unchanged), "unchanged layer")
	stale := strings.Repeat("0", 64)
	r.write(filepath.Join(r.storeRoot, bucket, prefix, "blobs", "sha256", stale), "old")
	// What the tree holds beyond the layout is never stored.
	outside := filepath.Join(r.dir, "outside")
	r.write(outside, "not the tenant's to store")
	r.write(filepath.Join(r.layout, "ingest", "partial"), "half a blob")
	r.write(filepath.Join(r.layout, "blobs", "sha256", "not-a-digest"), "stray")
	for _, link := range []struct{ name, target string }{
		{strings.Repeat("e", 64), outside},
		{strings.Repeat("f", 64), names[0]},
	} {
		if err := os.Symlink(link.target, filepath.Join(r.layout, "blobs", "sha256", link.name)); err != nil {
			t.Fatal(err)
		}
	}

	r.run()

	want := map[string]string{
		bucket + "/" + prefix + "index.json": `{"schemaVersion":2,"manifests":[]}`,
		bucket + "/" + prefix + "oci-layout": `{"imageLayoutVersion":"1.0.0"}`,
	}
	var bytes int64
	for _, body := range want {
		bytes += int64(len(body))
	}
	for i, body := range []string{"config", "layer bytes", large, "unchanged layer"} {
		want[bucket+"/"+prefix+"blobs/sha256/"+names[i]] = body
		bytes += int64(len(body))
	}
	if got := r.store.Objects(t); !reflect.DeepEqual(got, want) {
		t.Errorf("stored %v, want exactly the layout %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	if got := r.outcome(); !slices.Equal(got, []string{WaitedLine + " 0", Saved + " " + strconv.FormatInt(bytes, 10)}) {
		t.Errorf("outcome %q, want the layout saved with its %d bytes", got, bytes)
	}
	requests := r.requests()
	at := func(request string) int { return slices.Index(requests, request) }
	index := at("PUT " + bucket + "/" + prefix + "index.json")
	switch {
	case at("PUT "+bucket+"/"+prefix+"blobs/sha256/"+unchanged) >= 0:
		t.Errorf("a blob stored at its size was sent again: %q", requests)
	case at("COMPLETE "+bucket+"/"+prefix+"blobs/sha256/"+names[2]) < 0:
		t.Errorf("the large blob was not stored in parts: %q", requests)
	case index < 0 || at("COMPLETE "+bucket+"/"+prefix+"blobs/sha256/"+names[2]) > index || at("PUT "+bucket+"/"+prefix+"oci-layout") > index:
		t.Errorf("the index was stored ahead of its layout: %q", requests)
	case at("DELETE "+bucket+"/"+prefix+"blobs/sha256/"+stale) < index:
		t.Errorf("the stale blob was not pruned after the index: %q", requests)
	}
}

// A file of the layout is swapped while the first blob is on its way: for a
// link out of the tree, a link to the phase's own environment, a FIFO no one
// writes. Nothing is stored but what the tree held when it was listed,
// nothing holds the phase, and a layout that is no longer the one listed is
// not published: its index is not stored, and the save fails.
func TestSaveReadsNothingSwappedInAfterTheListing(t *testing.T) {
	const canary = "never-stored-canary"
	t.Setenv("BEX_CACHE_SAVE_TEST_CANARY", canary)
	for _, tc := range []struct {
		name string
		swap func(r *rig, names []string, secret, environ string) error
	}{
		{"links out of the tree", func(r *rig, names []string, secret, environ string) error {
			for i, name := range names {
				if err := replace(r.layout, "blobs/sha256/"+name, func(p string) error { return os.Symlink([]string{secret, environ}[i%2], p) }); err != nil {
					return err
				}
			}
			return replace(r.layout, "index.json", func(p string) error { return os.Symlink(environ, p) })
		}},
		{"a FIFO no one writes", func(r *rig, _ []string, _, _ string) error {
			return replace(r.layout, "oci-layout", func(p string) error { return syscall.Mkfifo(p, 0o644) })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			secret := filepath.Join(r.dir, "environ")
			r.write(secret, "AWS_SECRET_ACCESS_KEY="+canary)
			environ := secret
			if _, err := os.Stat("/proc/self/environ"); err == nil {
				environ = "/proc/self/environ"
			}
			bodies := make([]string, 40) // more than are uploaded at once
			for i := range bodies {
				bodies[i] = "layer " + strconv.Itoa(i)
			}
			blobs := map[string]string{}
			for i, name := range r.writeLayout(bodies...) {
				blobs[name] = bodies[i]
			}
			var swap sync.Once
			r.store.Before(func(op, key string) {
				if op == "PUT" && strings.Contains(key, "/blobs/") {
					swap.Do(func() {
						if err := tc.swap(r, slices.Collect(maps.Keys(blobs)), secret, environ); err != nil {
							t.Error(err)
						}
					})
				}
			})

			r.run()

			for key, body := range r.store.Objects(t) {
				name, isBlob := strings.CutPrefix(key, bucket+"/"+prefix+"blobs/sha256/")
				if !isBlob || body != blobs[name] {
					t.Errorf("stored %s = %q, which the tree did not hold when it was listed", key, body)
				}
			}
			if got := r.outcome(); !slices.Equal(got, []string{WaitedLine + " 0", Failed}) {
				t.Errorf("outcome %q, want the save failed", got)
			}
		})
	}
}

// replace puts with's file where rel in dir was.
func replace(dir, rel string, with func(string) error) error {
	p := filepath.Join(dir, rel)
	if err := os.Remove(p); err != nil {
		return err
	}
	return with(p)
}

// A store that does not answer costs the save its budget, never more.
func TestSaveGivesUpAtItsBudget(t *testing.T) {
	r := newRig(t)
	r.writeLayout("layer")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	r.store.Before(func(string, string) { <-release })
	r.cfg.Budget = time.Second
	start := time.Now()
	r.run()
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the save took %s past a 1 s budget", took)
	}
	if got := r.outcome(); !slices.Equal(got, []string{WaitedLine + " 0", Failed}) {
		t.Errorf("outcome %q, want the save failed", got)
	}
}

// The wait for BuildKit is reported and is not the save's own time: a wait
// longer than the whole budget still leaves the budget to store in.
func TestTheBudgetStartsOnceTheCacheIsExported(t *testing.T) {
	r := newRig(t)
	r.writeLayout("layer")
	r.store.CloseConnections()
	if err := os.Remove(r.cfg.ReadyFile); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(r.cfg.AliveFIFO, 0o644); err != nil {
		t.Fatal(err)
	}
	holder, err := os.OpenFile(r.cfg.AliveFIFO, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })
	synctest.Test(t, func(*testing.T) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			Run(context.Background(), r.cfg, io.Discard)
		}()
		time.Sleep(2*r.cfg.Budget + pollInterval/2)
		r.write(r.cfg.ReadyFile, "")
		<-done
	})
	got := r.outcome()
	if len(got) != 2 || got[0] != WaitedLine+" 60" || !strings.HasPrefix(got[1], Saved+" ") {
		t.Errorf("outcome %q, want the layout saved after a 60 s wait", got)
	}
}

// A part the store refuses fails the upload, which is aborted rather than
// left half-made, and the index is not stored ahead of its blob.
func TestSaveAbortsAFailedUploadInParts(t *testing.T) {
	r := newRig(t)
	r.writeLayout(strings.Repeat("x", partSize+1))
	r.store.FailWhen(func(op, _ string) bool { return op == "PART" })
	r.run()
	if got := r.outcome(); !slices.Equal(got, []string{WaitedLine + " 0", Failed}) {
		t.Errorf("outcome %q, want the save failed", got)
	}
	if !slices.ContainsFunc(r.requests(), func(req string) bool { return strings.HasPrefix(req, "ABORT ") }) {
		t.Errorf("the failed upload was not aborted: %q", r.requests())
	}
	if stored := r.store.Objects(t); len(stored) != 0 {
		t.Errorf("a failed save stored %v", slices.Sorted(maps.Keys(stored)))
	}
}

// The archive goes beside the layout, in parts once it is large, under the
// key the operator set.
func TestSaveStoresTheArchiveBesideTheLayout(t *testing.T) {
	r := newRig(t)
	r.writeLayout("layer")
	archive := strings.Repeat("a", 2*partSize+3)
	r.write(filepath.Join(r.xdg, XDGObject), archive)
	r.cfg.XDGKey, r.cfg.XDGDir, r.cfg.XDGMax = "ws/app/"+XDGObject, r.xdg, 7_000_000_000
	r.run()
	if got := r.store.Objects(t)[bucket+"/ws/app/"+XDGObject]; got != archive {
		t.Errorf("stored archive of %d bytes, want %d", len(got), len(archive))
	}
	lines := r.outcome()
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, Saved+" ") }) ||
		!slices.ContainsFunc(lines, func(l string) bool {
			return strings.HasPrefix(l, XDGKind+" "+Saved+" "+strconv.Itoa(len(archive))+" ")
		}) {
		t.Errorf("outcome %q, want both saved", lines)
	}
}

// BuildKit holds its FIFO for as long as it runs: the phase sees it end only
// once nothing does, and never takes anything else for it.
func TestExportEndedOnlyOnceNothingHoldsTheFIFO(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "alive")
	if exportEnded(fifo) {
		t.Error("a FIFO not made yet ended")
	}
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	holder, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if exportEnded(fifo) {
		t.Error("a held FIFO ended")
	}
	_ = holder.Close()
	if !exportEnded(fifo) {
		t.Error("a FIFO nothing holds did not end")
	}
	regular := filepath.Join(dir, "regular")
	if err := os.WriteFile(regular, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if exportEnded(regular) {
		t.Error("a regular file in the FIFO's place ended")
	}
}

// BuildKit ended without the cache: nothing is stored and nothing recorded.
func TestSaveStoresNothingWhenBuildKitEndedFirst(t *testing.T) {
	r := newRig(t)
	r.writeLayout("layer")
	if err := os.Remove(r.cfg.ReadyFile); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(r.cfg.AliveFIFO, 0o644); err != nil {
		t.Fatal(err)
	}
	r.run()
	if b, err := os.ReadFile(r.cfg.OutcomeFile); err == nil || len(r.store.Objects(t)) != 0 {
		t.Errorf("outcome %q, stored %v", b, r.store.Objects(t))
	}
}

func TestFromEnvReadsWhatTheOperatorSets(t *testing.T) {
	env := map[string]string{
		EnvLayerURI: "s3://bex-build-cache/ws/app/layer-cache/", EnvLayerDir: "/cache-out", EnvLayerMax: "8000000000",
		EnvXDGURI: "s3://bex-build-cache/ws/app/xdg-cache.tar.gz", EnvXDGDir: "/xdg-out", EnvXDGMax: "7000000000",
		EnvEndpoint: "https://s3.example", EnvBudget: "600", EnvReadyFile: "/output/ready", EnvAliveFIFO: "/output/alive",
		EnvOutcomeFile: "/dev/termination-log", "AWS_DEFAULT_REGION": "eu-central-2",
	}
	cfg, err := FromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bucket != "bex-build-cache" || cfg.LayerPrefix != "ws/app/layer-cache/" || cfg.XDGKey != "ws/app/xdg-cache.tar.gz" ||
		cfg.Budget != 600*time.Second || cfg.LayerMax != 8_000_000_000 || cfg.XDGMax != 7_000_000_000 || cfg.Region != "eu-central-2" {
		t.Errorf("FromEnv = %+v", cfg)
	}
	for k, v := range map[string]string{
		EnvLayerURI: "s3://bex-build-cache/ws/app/layer-cache", // not a prefix
		EnvXDGURI:   "s3://another-bucket/ws/app/xdg-cache.tar.gz",
		EnvBudget:   "0",
		EnvLayerDir: "",
	} {
		bad := maps.Clone(env)
		bad[k] = v
		if _, err := FromEnv(func(k string) string { return bad[k] }); err == nil {
			t.Errorf("%s=%q read without error", k, v)
		}
	}
}
