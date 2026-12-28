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
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// patch is one PATCH a registry received: its Content-Range and length.
type patch struct {
	contentRange string
	length       int64
}

// recordPatches serves handler and records every PATCH it receives.
func recordPatches(handler http.Handler) (http.Handler, func() []patch) {
	var mu sync.Mutex
	var patches []patch
	record := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			mu.Lock()
			patches = append(patches, patch{r.Header.Get("Content-Range"), r.ContentLength})
			mu.Unlock()
		}
		handler.ServeHTTP(w, r)
	})
	return record, func() []patch {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(patches)
	}
}

// A blob goes up as consecutive chunks of at most the chunk size, the last one
// shorter or exactly full (never an empty one after it), and reads back whole.
func TestChunkedUploadsWriteABlobInChunks(t *testing.T) {
	const chunk = 4096
	for _, size := range []int{0, 1, chunk - 1, chunk, 2 * chunk, 2*chunk + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			handler, patches := recordPatches(registry.New())
			reg := httptest.NewServer(handler)
			t.Cleanup(reg.Close)
			repo, err := name.NewRepository(hostOf(reg) + "/acme/blobs")
			if err != nil {
				t.Fatal(err)
			}
			data := make([]byte, size)
			_, _ = rand.Read(data)
			layer := static.NewLayer(data, types.OCILayer)
			if err := remote.WriteLayer(repo, layer, remote.WithTransport(chunkedUploads{next: http.DefaultTransport, chunk: chunk})); err != nil {
				t.Fatalf("write a %d-byte blob: %v", size, err)
			}
			digest, _ := layer.Digest()
			back, err := remote.Layer(repo.Digest(digest.String()))
			if err != nil {
				t.Fatal(err)
			}
			rc, err := back.Compressed()
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(rc)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("the blob read back as %d bytes (%v), want the %d written", len(got), err, size)
			}
			want := max(1, (size+chunk-1)/chunk)
			sent := patches()
			if len(sent) != want {
				t.Fatalf("a %d-byte blob went up in %d PATCHes %v, want %d", size, len(sent), sent, want)
			}
			if size == 0 {
				return // one PATCH with no bytes and so no range
			}
			var at int64
			for i, p := range sent {
				if wantRange := fmt.Sprintf("%d-%d", at, at+p.length-1); p.contentRange != wantRange || p.length < 1 || p.length > chunk {
					t.Errorf("PATCH %d = %+v, want Content-Range %s and 1 to %d bytes", i, p, wantRange, chunk)
				}
				at += p.length
			}
		})
	}
}

// An import whose source serves a layer more slowly than the sandbox registry
// reads a request, as anaconda3's 1.4 GB layer reaches Zot's 60 s readTimeout
// (w22/047), writes it in chunks that each arrive in time, and succeeds.
func TestAnImportWritesASlowLayerInChunksTheRegistryReadsInTime(t *testing.T) {
	f := newImageFixture(t)
	const chunk = 16 << 10
	f.svc.Images.uploadChunk = chunk

	// The source dribbles every blob, 4 KiB at a time, so a 64 KiB layer takes
	// about two seconds to read.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.Contains(r.URL.Path, "/blobs/") {
			f.source.Config.Handler.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		f.source.Config.Handler.ServeHTTP(rec, r)
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		for body := rec.Body.Bytes(); len(body) > 0; {
			n := min(4096, len(body))
			_, _ = w.Write(body[:n])
			w.(http.Flusher).Flush()
			body = body[n:]
			time.Sleep(120 * time.Millisecond)
		}
	}))
	t.Cleanup(slow.Close)

	// The sandbox registry reads each request for at most a second, as Zot reads
	// one for at most 60 s, and keeps idle connections as Zot does. In 300 ms a
	// starved CPU did not always read a chunk that had arrived (w6/442).
	handler, patches := recordPatches(f.sink.Config.Handler)
	sink := httptest.NewUnstartedServer(handler)
	sink.Config.ReadTimeout, sink.Config.IdleTimeout = time.Second, time.Minute
	sink.Start()
	t.Cleanup(sink.Close)
	f.svc.Images.Registry.BaseURL = sink.URL
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: sink.URL, Prefix: DefaultSnapshotRepoPrefix}}

	ref := hostOf(slow) + "/acme/slow:1"
	pushImage(t, ref, linuxAMD64, 64<<10)
	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"slow","sourceImage":%q}`, ref)).ID)
	if b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("an import whose layers take the source longer than the registry reads a request = %+v (code %v, reason %v), want succeeded", b, deref(b.FailureCode), deref(b.FailureReason))
	}
	sent := patches()
	whole := 0
	for i, p := range sent {
		if p.length > chunk || (p.contentRange == "" && p.length != 0) {
			t.Errorf("PATCH %d = %+v, want a Content-Range and at most %d bytes", i, p, chunk)
		}
		if strings.HasPrefix(p.contentRange, "0-") && p.length == chunk {
			whole++
		}
	}
	if whole < 2 {
		t.Errorf("no layer went up in more than one chunk (PATCHes %v): the test proves nothing", sent)
	}
}
