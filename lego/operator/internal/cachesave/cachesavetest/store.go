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

// Package cachesavetest is an S3 endpoint over a directory for tests of the
// cache-save phase: bucket b's key k is the file <dir>/b/k, the layout the
// build package's fake aws-cli keeps too, so a layout cache-save stores is one
// the shell restore reads back.
package cachesavetest

import (
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Store is the endpoint. It answers path-style requests for the operations
// cache-save makes: ListObjectsV2, PutObject, DeleteObject and a multipart
// upload. Every request is logged as "<OP> <bucket>/<key>", OP one of LIST,
// PUT, DELETE, CREATE, PART, COMPLETE and ABORT.
type Store struct {
	URL    string
	dir    string
	server *httptest.Server

	mu   sync.Mutex
	log  string
	fail func(op, key string) bool
	hook func(op, key string)
	ups  map[string]map[int][]byte
	next int
}

// New serves dir until the test ends.
func New(t testing.TB, dir string) *Store {
	t.Helper()
	s := &Store{dir: dir, ups: map[string]map[int][]byte{}}
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	s.URL, s.server = server.URL, server
	return s
}

// CloseConnections ends every connection with its answer. A client in a
// testing/synctest bubble needs that: the bubble does not end while a
// connection it opened is kept alive.
func (s *Store) CloseConnections() { s.server.Config.SetKeepAlivesEnabled(false) }

// LogTo appends every request to file from now on, "" for nowhere.
func (s *Store) LogTo(file string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = file
}

// FailWhen refuses, with AccessDenied, every request fail reports true for.
func (s *Store) FailWhen(fail func(op, key string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

// Before runs hook ahead of every request, after it is logged and before it
// is answered.
func (s *Store) Before(hook func(op, key string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hook = hook
}

// Objects returns every stored key and its bytes.
func (s *Store) Objects(t testing.TB) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(s.dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/")
	q := r.URL.Query()
	op := ""
	switch {
	case r.Method == http.MethodGet && q.Get("list-type") == "2":
		op, key = "LIST", strings.TrimSuffix(key, "/")+"/"+q.Get("prefix")
	case r.Method == http.MethodPut && q.Has("uploadId"):
		op = "PART"
	case r.Method == http.MethodPut:
		op = "PUT"
	case r.Method == http.MethodPost && q.Has("uploads"):
		op = "CREATE"
	case r.Method == http.MethodPost && q.Has("uploadId"):
		op = "COMPLETE"
	case r.Method == http.MethodDelete && q.Has("uploadId"):
		op = "ABORT"
	case r.Method == http.MethodDelete:
		op = "DELETE"
	default:
		http.Error(w, "unsupported", http.StatusNotImplemented)
		return
	}
	s.mu.Lock()
	logFile, fail, hook := s.log, s.fail, s.hook
	s.mu.Unlock()
	if logFile != "" {
		if f, err := os.OpenFile(logFile, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644); err == nil {
			_, _ = fmt.Fprintf(f, "%s %s\n", op, key)
			_ = f.Close()
		}
	}
	if hook != nil {
		hook(op, key)
	}
	if fail != nil && fail(op, key) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`)
		return
	}
	switch op {
	case "LIST":
		s.list(w, key)
	case "PUT":
		s.put(w, r, key)
	case "DELETE":
		_ = os.Remove(s.file(key))
		w.WriteHeader(http.StatusNoContent)
	case "CREATE":
		s.mu.Lock()
		s.next++
		id := fmt.Sprintf("upload-%d", s.next)
		s.ups[id] = map[int][]byte{}
		s.mu.Unlock()
		writeXML(w, struct {
			XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
			UploadID string   `xml:"UploadId"`
		}{UploadID: id})
	case "PART":
		s.part(w, r)
	case "COMPLETE":
		s.complete(w, r, key)
	case "ABORT":
		s.mu.Lock()
		delete(s.ups, q.Get("uploadId"))
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Store) file(key string) string {
	return filepath.Join(s.dir, filepath.FromSlash(path.Clean("/"+key)))
}

func (s *Store) list(w http.ResponseWriter, prefix string) {
	type object struct {
		Key          string
		Size         int64
		LastModified string
	}
	bucket, _, _ := strings.Cut(prefix, "/")
	var found []object
	_ = filepath.WalkDir(filepath.Join(s.dir, bucket), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(s.dir, p)
		if rel = filepath.ToSlash(rel); strings.HasPrefix(rel, prefix) {
			info, _ := d.Info()
			found = append(found, object{Key: strings.TrimPrefix(rel, bucket+"/"), Size: info.Size(), LastModified: "2026-12-20T00:00:00.000Z"})
		}
		return nil
	})
	slices.SortFunc(found, func(a, b object) int { return strings.Compare(a.Key, b.Key) })
	writeXML(w, struct {
		XMLName     xml.Name `xml:"ListBucketResult"`
		Name        string
		KeyCount    int
		IsTruncated bool
		Contents    []object
	}{Name: bucket, KeyCount: len(found), Contents: found})
}

func (s *Store) put(w http.ResponseWriter, r *http.Request, key string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.writeObject(s.file(key), body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("ETag", `"etag"`)
}

func (s *Store) part(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var n int
	if _, err := fmt.Sscan(r.URL.Query().Get("partNumber"), &n); err != nil {
		http.Error(w, "partNumber", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	parts, ok := s.ups[r.URL.Query().Get("uploadId")]
	if ok {
		parts[n] = body
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "NoSuchUpload", http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", fmt.Sprintf(`"part-%d"`, n))
}

func (s *Store) complete(w http.ResponseWriter, r *http.Request, key string) {
	var req struct {
		Parts []struct{ PartNumber int } `xml:"Part"`
	}
	if err := xml.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := r.URL.Query().Get("uploadId")
	s.mu.Lock()
	parts, ok := s.ups[id]
	delete(s.ups, id)
	s.mu.Unlock()
	var body []byte
	for i, p := range req.Parts {
		if !ok || p.PartNumber != i+1 || parts[p.PartNumber] == nil {
			http.Error(w, "InvalidPart", http.StatusBadRequest)
			return
		}
		body = append(body, parts[p.PartNumber]...)
	}
	if !ok || len(req.Parts) != len(parts) {
		http.Error(w, "InvalidPart", http.StatusBadRequest)
		return
	}
	if err := s.writeObject(s.file(key), body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeXML(w, struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
		Key     string
		ETag    string
	}{Key: key, ETag: `"etag"`})
}

// writeObject stores body as file whole or not at all, as S3 makes an object
// visible: a reader never sees part of one, even from a request whose client
// has already gone. The part written so far sits beside the store's
// directory, where no listing finds it.
func (s *Store) writeObject(file string, body []byte) error {
	partials := s.dir + ".partial"
	for _, dir := range []string{filepath.Dir(file), partials} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	partial, err := os.CreateTemp(partials, "object-*")
	if err != nil {
		return err
	}
	_, err = partial.Write(body)
	if closeErr := partial.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(partial.Name(), file)
	}
	if err != nil {
		_ = os.Remove(partial.Name())
	}
	return err
}

func writeXML(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(v)
}
