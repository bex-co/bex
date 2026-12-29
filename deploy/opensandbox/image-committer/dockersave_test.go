// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeRegistry is as much of a registry as a save uses. Like a real one it
// takes a manifest only when it has every blob the manifest names.
type fakeRegistry struct {
	mu        sync.Mutex
	host      string
	blobs     map[string][]byte
	manifests map[string][]byte // by tag
	stored    map[string][]byte // every manifest ever tagged, by digest
	mediaType string
	uploads   map[string][]byte
	calls     []string
	fail      map[string]int    // how many of the next requests, "PUT manifests", fail
	password  string            // asked for when set
	elsewhere map[string]string // the origin a request, "PATCH blobs", is sent on to
}

func newFakeRegistry(t *testing.T, mediaType string) *fakeRegistry {
	t.Helper()
	f := &fakeRegistry{blobs: map[string][]byte{}, manifests: map[string][]byte{}, stored: map[string][]byte{}, uploads: map[string][]byte{}, fail: map[string]int{}, mediaType: mediaType}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	f.host = strings.TrimPrefix(server.URL, "http://")
	return f
}

const fakeRepository = "snapshots/tenant-a/sbx-sandbox"

func (f *fakeRegistry) uri(tag string) string { return f.host + "/" + fakeRepository + ":" + tag }

func (f *fakeRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rest, ok := strings.CutPrefix(r.URL.Path, "/v2/"+fakeRepository+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	kind, name, _ := strings.Cut(rest, "/")
	call := r.Method + " " + kind
	f.calls = append(f.calls, call)
	if _, password, _ := r.BasicAuth(); password != f.password {
		http.Error(w, "UNAUTHORIZED", http.StatusUnauthorized)
		return
	}
	if f.fail[call] > 0 {
		f.fail[call]--
		http.Error(w, "the registry is busy", http.StatusInternalServerError)
		return
	}
	body, _ := io.ReadAll(r.Body)
	manifest := f.manifests[name]
	if manifest == nil {
		manifest = f.stored[name]
	}
	upload, isUpload := strings.CutPrefix(name, "uploads/")
	switch {
	case f.elsewhere[call] != "" && r.Method != http.MethodPost && r.Method != http.MethodPatch:
		http.Redirect(w, r, f.elsewhere[call]+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	case kind == "manifests" && r.Method == http.MethodGet && manifest != nil:
		w.Header().Set("Content-Type", f.mediaType)
		w.Write(manifest)
	case kind == "manifests" && r.Method == http.MethodPut:
		if missing := f.missing(body); missing != "" || r.Header.Get("Content-Type") != f.mediaType {
			http.Error(w, "BLOB_UNKNOWN "+missing, http.StatusNotFound)
			return
		}
		f.manifests[name], f.stored[sha256Digest(body)] = body, body
		w.WriteHeader(http.StatusCreated)
	case kind == "manifests" && r.Method == http.MethodDelete && f.manifests[name] != nil:
		delete(f.manifests, name)
		w.WriteHeader(http.StatusAccepted)
	case kind == "blobs" && isUpload && r.Method == http.MethodPost:
		id := fmt.Sprint(len(f.uploads))
		f.uploads[id] = []byte{}
		w.Header().Set("Location", f.elsewhere[call]+"/v2/"+fakeRepository+"/blobs/uploads/"+id+"?state=0")
		w.WriteHeader(http.StatusAccepted)
	case kind == "blobs" && isUpload && r.Method == http.MethodPatch && f.uploads[upload] != nil:
		if want := fmt.Sprintf("%d-%d", len(f.uploads[upload]), len(f.uploads[upload])+len(body)-1); r.Header.Get("Content-Range") != want {
			http.Error(w, "want the range "+want, http.StatusRequestedRangeNotSatisfiable)
			return
		}
		f.uploads[upload] = append(f.uploads[upload], body...)
		w.Header().Set("Location", fmt.Sprintf("%s/v2/%s/blobs/uploads/%s?state=%d", f.elsewhere[call], fakeRepository, upload, len(f.uploads[upload])))
		w.WriteHeader(http.StatusAccepted)
	case kind == "blobs" && isUpload && r.Method == http.MethodPut && r.URL.Query().Get("state") == fmt.Sprint(len(f.uploads[upload])):
		if digest := sha256Digest(f.uploads[upload]); digest != r.URL.Query().Get("digest") {
			http.Error(w, "DIGEST_INVALID", http.StatusBadRequest)
			return
		}
		f.blobs[r.URL.Query().Get("digest")] = f.uploads[upload]
		w.WriteHeader(http.StatusCreated)
	case kind == "blobs" && !isUpload && f.blobs[name] != nil:
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.blobs[name]))
	default:
		http.NotFound(w, r)
	}
}

type fakeManifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	Config        layerDescriptor   `json:"config"`
	Layers        []layerDescriptor `json:"layers"`
}

type fakeConfig struct {
	Created string `json:"created"`
	Config  any    `json:"config"`
	RootFS  struct {
		Type    string   `json:"type"`
		DiffIDs []string `json:"diff_ids"`
	} `json:"rootfs"`
	History []map[string]any `json:"history,omitempty"`
}

func (f *fakeRegistry) missing(manifest []byte) string {
	var m fakeManifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		return err.Error()
	}
	for _, blob := range append(m.Layers, m.Config) {
		if int64(len(f.blobs[blob.Digest])) != blob.Size || blob.Size == 0 {
			return blob.Digest
		}
	}
	return ""
}

// commit does what `nerdctl commit` and `nerdctl push` do: the image from,
// "" for a base image, with one more layer. It returns the manifest's digest.
func (f *fakeRegistry) commit(t *testing.T, from, to, text string) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	m, c := fakeManifest{SchemaVersion: 2}, fakeConfig{Created: "2026-12-25T00:00:00Z", Config: map[string]any{"Env": []string{"A=b"}}}
	c.RootFS.Type = "layers"
	c.History = []map[string]any{{"created_by": "ENV A=b", "empty_layer": true}}
	if from != "" {
		must(t, json.Unmarshal(f.manifests[from], &m))
		c = fakeConfig{}
		must(t, json.Unmarshal(f.blobs[m.Config.Digest], &c))
	}
	put := func(mediaType string, data []byte) layerDescriptor {
		f.blobs[sha256Digest(data)] = data
		return layerDescriptor{MediaType: mediaType, Digest: sha256Digest(data), Size: int64(len(data))}
	}
	m.Layers = append(m.Layers, put("application/vnd.oci.image.layer.v1.tar+gzip", []byte(text)))
	c.RootFS.DiffIDs = append(c.RootFS.DiffIDs, "sha256:uncompressed-"+text)
	c.History = append(c.History, map[string]any{"created_by": text})
	config, err := json.Marshal(c)
	must(t, err)
	m.Config = put("application/vnd.oci.image.config.v1+json", config)
	manifest, err := json.Marshal(m)
	must(t, err)
	f.manifests[to], f.stored[sha256Digest(manifest)] = manifest, manifest
	return sha256Digest(manifest)
}

// image describes a tag's layers, one of Docker's data by the files in it.
func (f *fakeRegistry) image(t *testing.T, tag string) (layers []string, size int64) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var m fakeManifest
	var c fakeConfig
	if f.manifests[tag] == nil {
		t.Fatalf("no tag %s", tag)
	}
	must(t, json.Unmarshal(f.manifests[tag], &m))
	must(t, json.Unmarshal(f.blobs[m.Config.Digest], &c))
	filled := 0
	for _, entry := range c.History {
		if entry["empty_layer"] == nil {
			filled++
		}
	}
	if len(c.RootFS.DiffIDs) != len(m.Layers) || c.History != nil && filled != len(m.Layers) || c.Created == "" || c.Config == nil || m.SchemaVersion != 2 {
		t.Fatalf("%d layers, manifest %+v, config %+v", len(m.Layers), m, c)
	}
	for i, layer := range m.Layers {
		size += layer.Size
		if blob := f.blobs[layer.Digest]; len(blob) >= layerHeaderBytes && isDockerLayer(blob[:layerHeaderBytes], layer.Size) {
			if c.RootFS.DiffIDs[i] != layer.Digest || layer.MediaType != map[string]string{ociManifestType: ociTarType, dockerManifestType: dockerTarType}[f.mediaType] {
				t.Fatalf("Docker's layer: %+v, diff id %s", layer, c.RootFS.DiffIDs[i])
			}
			gz, err := gzip.NewReader(io.LimitReader(bytes.NewReader(blob[layerHeaderBytes:]), layer.Size-layerHeaderBytes-layerEndBytes))
			must(t, err)
			gz.Multistream(false) // zeros follow the archive's one member
			text := "docker:"
			for _, name := range readArchive(t, gz).names {
				if !strings.HasSuffix(name, "/") {
					text += " " + name
				}
			}
			layers = append(layers, text)
			continue
		}
		layers = append(layers, strings.TrimPrefix(c.RootFS.DiffIDs[i], "sha256:uncompressed-"))
	}
	return layers, size
}

func (f *fakeRegistry) tags() (tags []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for tag := range f.manifests {
		tags = append(tags, tag)
	}
	return tags
}

// saveJob is one attempt of a save Job. The sandbox runs the image from.
type saveJob struct {
	volume    string
	from, tag string
	live      bool // a snapshot of a sandbox that runs on
	retries   []time.Duration
	pushed    func() // runs once the committed image is pushed
}

func (j saveJob) run(t *testing.T, f *fakeRegistry, c *fakeContainerd) (snapshotContainerResult, error) {
	t.Helper()
	useFakeContainerd(t, c)
	pushRetryDelays = j.retries
	if j.live {
		t.Setenv("SNAPSHOT_KEEP_PAUSED", "")
		t.Setenv("SNAPSHOT_FROZEN_MARKER", "")
	}
	nerdctl, stdout := commandCombinedOutput, commandStdout
	var local, manifest string // the image commit made
	commandCombinedOutput = func(name string, args ...string) ([]byte, error) {
		out, err := nerdctl(name, args...)
		target := args[len(args)-1]
		switch {
		case err != nil:
		case args[4] == "commit":
			local = target
		case args[4] == "push" && target != local:
			return []byte("no such image"), errors.New("exit status 1")
		case args[4] == "push":
			manifest = f.commit(t, j.from, target[strings.LastIndex(target, ":")+1:], "files of "+j.tag)
			if j.pushed != nil {
				j.pushed()
			}
		}
		return out, err
	}
	commandStdout = func(name string, args ...string) ([]byte, error) {
		out, err := stdout(name, args...)
		if err == nil && strings.HasPrefix(string(out), testManifest) {
			return []byte(manifest + "\n"), nil
		}
		return out, err
	}
	t.Setenv("SNAPSHOT_DOCKER_DATA", "sandbox:"+j.volume) // the name the controller sets
	err := runCommit("pod-1", "tenant-a", []ContainerSpec{{Name: "sandbox", URI: f.uri(j.tag)}})
	var result snapshotResult
	if data, readErr := os.ReadFile(terminationMessagePath); readErr == nil {
		must(t, json.Unmarshal(data, &result))
	} else if err == nil {
		t.Fatal(readErr)
	}
	return append(result.Containers, snapshotContainerResult{})[0], err
}

// save is a Job that must succeed.
func save(t *testing.T, f *fakeRegistry, volume, from, tag string) snapshotContainerResult {
	t.Helper()
	result, err := saveJob{volume: volume, from: from, tag: tag}.run(t, f, &fakeContainerd{status: "running"})
	must(t, err)
	return result
}

func dockerVolume(t *testing.T, marker string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	if marker != "" {
		write(t, filepath.Join(dir, ".bex-restored"), marker+"\n") // the name bex-docker-restore writes
	}
	for _, name := range files {
		write(t, filepath.Join(dir, name), name)
	}
	return dir
}

func TestDockerSaveTable(t *testing.T) {
	earlier := []string{"base", "files of earlier", "docker: image/old"}
	for name, tc := range map[string]struct {
		marker string
		files  []string
		from   string
		want   []string
	}{
		"first data":                          {"none", []string{"image/db"}, "base", []string{"base", "files of new", "docker: image/db"}},
		"data after a restore":                {"done", []string{"image/db"}, "earlier", []string{"base", "files of earlier", "files of new", "docker: image/db"}},
		"data after a choice to start empty":  {"empty", []string{"image/db"}, "earlier", []string{"base", "files of earlier", "files of new", "docker: image/db"}},
		"never restored, no data":             {"", nil, "earlier", append(earlier[:3:3], "files of new")},
		"never restored, new data":            {"", []string{"image/db"}, "earlier", append(earlier[:3:3], "files of new")},
		"a restore cut short":                 {"", []string{".bex-restoring/image/db"}, "earlier", append(earlier[:3:3], "files of new")},
		"emptied after a restore":             {"done", nil, "earlier", []string{"base", "files of earlier", "files of new"}},
		"emptied, with bex's own files left":  {"done", []string{".bex-restoring/image/db"}, "earlier", []string{"base", "files of earlier", "files of new"}},
		"emptied by choice":                   {"empty", nil, "earlier", []string{"base", "files of earlier", "files of new"}},
		"Docker never used":                   {"none", nil, "base", []string{"base", "files of new"}},
		"a marker with nothing in it":         {" ", []string{"image/db"}, "base", []string{"base", "files of new", "docker: image/db"}},
		"an image that cannot restore":        {"", []string{"image/db"}, "base", []string{"base", "files of new"}},
		"a marker that says none, and a copy": {"none", nil, "earlier", append(earlier[:3:3], "files of new")},
	} {
		t.Run(name, func(t *testing.T) {
			for _, mediaType := range []string{ociManifestType, dockerManifestType} {
				f := newFakeRegistry(t, mediaType)
				f.commit(t, "", "base", "base")
				save(t, f, dockerVolume(t, "none", "image/old"), "base", "earlier")
				if got, _ := f.image(t, "earlier"); !reflect.DeepEqual(got, earlier) {
					t.Fatalf("the earlier save holds %q", got)
				}
				result := save(t, f, dockerVolume(t, tc.marker, tc.files...), tc.from, "new")
				got, _ := f.image(t, "new")
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("the save holds %q, want %q", got, tc.want)
				}
				if saved := strings.HasPrefix(tc.want[len(tc.want)-1], "docker"); saved != (result.DockerLayerBytes > 0) {
					t.Fatalf("the result reports %d bytes", result.DockerLayerBytes)
				}
				if digest := sha256Digest(f.manifests["new"]); result.Digest != digest || result.Image != f.uri("new")+"@"+digest {
					t.Fatalf("the result names %s (%s), want the manifest %s", result.Image, result.Digest, digest)
				}
				if tags := f.tags(); len(tags) != 3 {
					t.Fatalf("tags left: %q", tags)
				}
			}
		})
	}
}

// The pending tag may name another image by the time the save is published.
func TestDockerSavePublishesTheImageItCommitted(t *testing.T) {
	f := newFakeRegistry(t, ociManifestType)
	f.commit(t, "", "base", "base")
	_, err := saveJob{volume: dockerVolume(t, "none", "image/db"), from: "base", tag: "new", pushed: func() {
		f.commit(t, "", "pending-new", "another image")
	}}.run(t, f, &fakeContainerd{status: "running"})
	must(t, err)
	if got, _ := f.image(t, "new"); !reflect.DeepEqual(got, []string{"base", "files of new", "docker: image/db"}) {
		t.Fatalf("the save holds %q", got)
	}
}

func TestDockerLayersReplaceEachOther(t *testing.T) {
	f := newFakeRegistry(t, ociManifestType)
	f.commit(t, "", "gen0", "base")
	want := []string{"base"}
	for i := 1; i <= 3; i++ {
		files := []string{}
		for n := range 100 * i {
			files = append(files, fmt.Sprintf("%04d", n))
		}
		tag := fmt.Sprintf("gen%d", i)
		result := save(t, f, dockerVolume(t, "done", files...), fmt.Sprintf("gen%d", i-1), tag)
		want = append(want, "files of "+tag)
		layers, size := f.image(t, tag)
		if !reflect.DeepEqual(layers, append(want[:len(want):len(want)], "docker: "+strings.Join(files, " "))) {
			t.Fatalf("save %d holds %q", i, layers)
		}
		rest := int64(len("base") + i*len("files of gen1"))
		if size != rest+result.DockerLayerBytes {
			t.Fatalf("save %d is %d bytes: %d of files and %d of Docker's", i, size, rest, result.DockerLayerBytes)
		}
	}
}

// A layer that a customer put in an image of its own goes as ours would, and
// takes nothing else with it. History that does not match the layers goes too.
func TestDockerLayerOfACustomersOwnImage(t *testing.T) {
	f := newFakeRegistry(t, ociManifestType)
	save(t, f, dockerVolume(t, "none", "theirs"), "", "theirs")
	save(t, f, dockerVolume(t, "done", "ours"), "theirs", "ours")
	if got, _ := f.image(t, "ours"); !reflect.DeepEqual(got, []string{"files of theirs", "files of ours", "docker: ours"}) {
		t.Fatalf("the save holds %q", got)
	}

	raw, err := historyWithout(json.RawMessage(`[{"created_by":"one"}]`), []bool{true, false})
	if raw != nil || err != nil {
		t.Fatalf("a history of one of two layers: %s, %v", raw, err)
	}
	if raw, err := historyWithout(nil, []bool{false}); raw != nil || err != nil {
		t.Fatalf("no history: %s, %v", raw, err)
	}
}

func TestDockerSaveThatFailsLeavesTheSandboxAndItsLastSave(t *testing.T) {
	for name, tc := range map[string]struct {
		disk    uint64 // free, of 100
		volume  string
		nerdctl string // the subcommand that fails
		call    string // the request that fails
	}{
		"the archive":        {disk: 1},
		"the volume":         {volume: "/no/such/volume"},
		"the pause":          {nerdctl: "pause"},
		"the commit":         {nerdctl: "commit"},
		"the push":           {nerdctl: "push"},
		"a look at the blob": {call: "HEAD blobs"},
		"Docker's blob":      {call: "PATCH blobs"},
		"the manifest":       {call: "PUT manifests"},
	} {
		for _, live := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, live %t", name, live), func(t *testing.T) {
				f := newFakeRegistry(t, ociManifestType)
				f.commit(t, "", "earlier", "base")
				f.fail[tc.call] = 1
				if tc.disk > 0 {
					old := freeDisk
					freeDisk = func(*os.File) (uint64, uint64, error) { return tc.disk, 100, nil }
					t.Cleanup(func() { freeDisk = old })
				}
				volume := tc.volume
				if volume == "" {
					volume = dockerVolume(t, "none", "image/db")
				}
				// A commit that fails ends the Job while the volume is still being
				// archived. The archive's two looks at the disk come before the next
				// case, which counts its own.
				looks := make(chan struct{}, 2)
				if tc.nerdctl == "commit" {
					old := freeDisk
					freeDisk = func(*os.File) (uint64, uint64, error) {
						looks <- struct{}{}
						return 100, 100, nil
					}
					t.Cleanup(func() { freeDisk = old })
				}
				c := &fakeContainerd{status: "running", failures: map[string]int{tc.nerdctl: 1}}
				if _, err := (saveJob{volume: volume, from: "earlier", tag: "new", live: live}).run(t, f, c); err == nil {
					t.Fatal("the save succeeded")
				}
				if tc.nerdctl == "commit" {
					<-looks
					<-looks
				}
				want := "paused" // for the next attempt
				if live || tc.nerdctl == "pause" {
					want = "running"
				}
				if c.status != want || c.count("kill") != 0 {
					t.Fatalf("the container is %s, want %s, after %q", c.status, want, c.ops)
				}
				for _, tag := range f.tags() {
					if tag != "earlier" && tag != "pending-new" { // the name bex-api deletes
						t.Fatalf("a failed save left the tag %s", tag)
					}
				}
				if got, _ := f.image(t, "earlier"); !reflect.DeepEqual(got, []string{"base"}) {
					t.Fatalf("the last save now holds %q", got)
				}
			})
		}
	}
}

// The volume is read while its sandbox is frozen, also when the commit is over
// long before.
func TestDockerDataIsReadWhileTheSandboxIsFrozen(t *testing.T) {
	c := &fakeContainerd{status: "running"}
	old := freeDisk
	t.Cleanup(func() { freeDisk = old })
	var seen []string
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	freeDisk = func(file *os.File) (uint64, uint64, error) {
		if !strings.HasPrefix(file.Name(), scratch) {
			return 100, 100, nil // an earlier case's archive, whose Job failed
		}
		time.Sleep(50 * time.Millisecond)
		c.mu.Lock()
		defer c.mu.Unlock()
		seen = append(seen, c.status)
		return 100, 100, nil
	}
	f := newFakeRegistry(t, ociManifestType)
	f.commit(t, "", "base", "base")
	if _, err := (saveJob{volume: dockerVolume(t, "none", "image/db"), from: "base", tag: "new", live: true}).run(t, f, c); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, []string{"paused", "paused"}) {
		t.Fatalf("the sandbox was %q while its volume was read", seen)
	}
}

// The digest is taken once the sandbox may run again, so a read that fails
// then is a push that fails: nothing is sent or tagged.
func TestDockerSavePublishesNothingItCannotReadBack(t *testing.T) {
	f := newFakeRegistry(t, ociManifestType)
	layer, err := buildDockerLayer(open(t, dockerVolume(t, "none", "image/db")), t.TempDir(), defaultArchiveBounds)
	must(t, err)
	layer.Close()
	d := &dockerSave{container: "sandbox", action: dockerReplace, layer: layer, hashed: make(chan struct{}), hashErr: layer.hash()}
	close(d.hashed)
	if err := d.publish(f.uri("new")); err == nil || len(f.calls) != 0 {
		t.Fatalf("err %v after the requests %q", err, f.calls)
	}
}

func TestDockerLayerIsSentOnceAndInChunks(t *testing.T) {
	oldChunk, oldCredentials := blobChunkBytes, registryCredentialsPath
	t.Cleanup(func() { blobChunkBytes, registryCredentialsPath = oldChunk, oldCredentials })
	blobChunkBytes = 1000
	f := newFakeRegistry(t, ociManifestType)
	f.commit(t, "", "base", "base")
	f.password = "hunter2"
	registryCredentialsPath = filepath.Join(t.TempDir(), "config.json")
	write(t, registryCredentialsPath, fmt.Sprintf(`{"auths":{%q:{"username":"pusher","password":"hunter2"}}}`, f.host))
	f.fail["PUT manifests"], f.fail["PATCH blobs"] = 1, 1
	result, err := saveJob{volume: dockerVolume(t, "none", "image/db"), from: "base", tag: "new", retries: []time.Duration{0, 0}}.
		run(t, f, &fakeContainerd{status: "running"})
	must(t, err)
	patches := 0
	for _, call := range f.calls {
		if call == "PATCH blobs" {
			patches++
		}
	}
	// One refused, the layer in chunks, and an image config that fits in one.
	if want := 1 + int((result.DockerLayerBytes+999)/1000) + 1; patches != want || want < 5 {
		t.Fatalf("%d chunks for a layer of %d bytes, want %d", patches, result.DockerLayerBytes, want)
	}
	if got, _ := f.image(t, "new"); !reflect.DeepEqual(got, []string{"base", "files of new", "docker: image/db"}) {
		t.Fatalf("the save holds %q", got)
	}
}

// Every request carries the push credential, and the registry's answers name the
// address of the next one.
func TestDockerLayerGoesToTheRegistryAlone(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.Add(1)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(other.Close)
	for _, call := range []string{"HEAD blobs", "POST blobs", "PATCH blobs", "PUT blobs"} {
		f := newFakeRegistry(t, ociManifestType)
		for _, origin := range []string{other.URL, "https://" + f.host} {
			f.elsewhere = map[string]string{call: origin}
			registry, _, err := registryFor(f.uri("new"))
			must(t, err)
			err = registry.pushBlob(strings.NewReader("layer"), 5, sha256Digest([]byte("layer")))
			if err == nil || !strings.Contains(err.Error(), "status 307") && !strings.Contains(err.Error(), "not the registry's") {
				t.Errorf("%s sent on to %s: %v", call, origin, err)
			}
		}
	}
	if n := elsewhere.Load(); n != 0 {
		t.Errorf("another host got %d requests", n)
	}
}

func TestDockerSaveRefusesAnImageItDoesNotKnow(t *testing.T) {
	f := newFakeRegistry(t, "application/vnd.oci.image.index.v1+json")
	f.commit(t, "", "base", "base")
	if _, err := (saveJob{volume: dockerVolume(t, "none", "image/db"), from: "base", tag: "new"}).run(t, f, &fakeContainerd{status: "running"}); err == nil {
		t.Fatal("an image index was taken for an image")
	}
}
