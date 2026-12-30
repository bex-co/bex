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

package sfsstore

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	// The target is parsed as it arrives on the wire, so %2F stays inside
	// its segment and a literal ".." reaches the mux's path cleaning.
	req := httptest.NewRequest(method, "http://sfs-agent"+path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decode reads the body as JSON into a generic map, so the test sees the
// exact keys bex-api reads.
func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type %q, want application/json (body %q)", ct, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return body
}

func keys(m map[string]any) string {
	return strings.Join(slices.Sorted(maps.Keys(m)), ",")
}

func TestHTTPAPIShapes(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	h := NewHandler(s, quietLogger())

	rec := serve(t, h, http.MethodPut, "/v1/workspaces/"+wsA+"/filesystems/"+sfs1)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	if keys(body) != "id,limitBytes,usedBytes,workspaceId" || body["workspaceId"] != wsA || body["id"] != sfs1 ||
		body["usedBytes"] != 0.0 || body["limitBytes"] != float64(100*gib) {
		t.Fatalf("PUT body = %v", body)
	}
	k.use(t, s, wsA, sfs1, 2*gib)
	if rec := serve(t, h, http.MethodPut, "/v1/workspaces/"+wsA+"/filesystems/"+sfs1); rec.Code != http.StatusOK ||
		decode(t, rec)["usedBytes"] != float64(2*gib) {
		t.Fatalf("a repeated PUT = %d %s, want 200 with the current usage", rec.Code, rec.Body)
	}

	rec = serve(t, h, http.MethodGet, "/v1/workspaces/"+wsA)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET workspace = %d %s", rec.Code, rec.Body)
	}
	body = decode(t, rec)
	filesystems, _ := body["filesystems"].([]any)
	if keys(body) != "filesystems,usedBytes,workspaceId" || body["usedBytes"] != float64(2*gib) || len(filesystems) != 1 {
		t.Fatalf("GET workspace body = %v", body)
	}
	if f, _ := filesystems[0].(map[string]any); keys(f) != "id,limitBytes,usedBytes" || f["id"] != sfs1 {
		t.Fatalf("GET workspace's filesystem = %v", filesystems[0])
	}

	// A workspace directory with no SFS left in it lists an empty array.
	if err := os.Mkdir(filepath.Join(s.cfg.Root, wsB+"-sandbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rec := serve(t, h, http.MethodGet, "/v1/workspaces/"+wsB); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != `{"workspaceId":"`+wsB+`","usedBytes":0,"filesystems":[]}` {
		t.Fatalf("GET an empty workspace = %d %s", rec.Code, rec.Body)
	}

	rec = serve(t, h, http.MethodGet, "/v1/workspaces")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET workspaces = %d %s", rec.Code, rec.Body)
	}
	want := `{"workspaces":[{"workspaceId":"` + wsA + `","usedBytes":2147483648},{"workspaceId":"` + wsB + `","usedBytes":0}]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("GET workspaces = %s, want %s", got, want)
	}

	rec = serve(t, h, http.MethodGet, "/v1/workspaces/tea-cccccccccccccccccccc")
	if rec.Code != http.StatusNotFound || decode(t, rec)["error"] == "" {
		t.Fatalf("GET a missing workspace = %d %s, want 404 with an error", rec.Code, rec.Body)
	}

	if rec := serve(t, h, http.MethodDelete, "/v1/workspaces/"+wsA); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("DELETE = %d %q, want 204 and no body", rec.Code, rec.Body)
	}
	if rec := serve(t, h, http.MethodDelete, "/v1/workspaces/"+wsA); rec.Code != http.StatusNoContent {
		t.Fatalf("a repeated DELETE = %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := serve(t, h, http.MethodGet, "/v1/workspaces"); !strings.Contains(rec.Body.String(), wsB) ||
		strings.Contains(rec.Body.String(), wsA) {
		t.Fatalf("GET workspaces after DELETE = %s", rec.Body)
	}

	empty := NewHandler(storeWith(t, k, 100*gib, 200*gib), quietLogger())
	if rec := serve(t, empty, http.MethodGet, "/v1/workspaces"); strings.TrimSpace(rec.Body.String()) != `{"workspaces":[]}` {
		t.Fatalf("GET workspaces of an empty store = %s, want an empty array", rec.Body)
	}
}

// w8-routine/m986: one SFS's DELETE answers 204 with no body, removes that
// SFS alone, and is done again when it is already gone.
func TestHTTPDeletesOneFilesystem(t *testing.T) {
	s := storeWith(t, newFakeKernel(), 100*gib, 200*gib)
	h := NewHandler(s, quietLogger())
	mustPut(t, s, wsA, sfs1)
	mustPut(t, s, wsA, sfs2)
	for range 2 {
		if rec := serve(t, h, http.MethodDelete, "/v1/workspaces/"+wsA+"/filesystems/"+sfs2); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("DELETE a filesystem = %d %q, want 204 and no body", rec.Code, rec.Body)
		}
	}
	filesystems, _ := decode(t, serve(t, h, http.MethodGet, "/v1/workspaces/"+wsA))["filesystems"].([]any)
	if len(filesystems) != 1 || filesystems[0].(map[string]any)["id"] != sfs1 {
		t.Fatalf("GET workspace after one filesystem's DELETE lists %v, want only %s", filesystems, sfs1)
	}
}

func TestHTTPRefusesBadIDsAndTouchesNothing(t *testing.T) {
	k := newFakeKernel()
	s := storeWith(t, k, 100*gib, 200*gib)
	h := NewHandler(s, quietLogger())
	mustPut(t, s, wsA, sfs1)
	sentinel := filepath.Join(s.cfg.Root, wsA+"-sandbox", sfs1, "keep")
	if err := os.WriteFile(sentinel, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/v1/workspaces/tea-x/filesystems/" + sfs1},
		{http.MethodPut, "/v1/workspaces/" + wsA + "/filesystems/sfs-x"},
		{http.MethodPut, "/v1/workspaces/" + wsA + "/filesystems/srv-1111111111111111111a"},
		{http.MethodPut, "/v1/workspaces/..%2F..%2Fetc/filesystems/" + sfs1},
		{http.MethodPut, "/v1/workspaces/" + wsA + "/filesystems/..%2F" + sfs1},
		{http.MethodPut, "/v1/workspaces/" + wsA + "%2F..%2F" + wsB + "/filesystems/" + sfs1},
		{http.MethodGet, "/v1/workspaces/TEA-AAAAAAAAAAAAAAAAAAAA"},
		{http.MethodDelete, "/v1/workspaces/%2E%2E"},
		{http.MethodDelete, "/v1/workspaces/..%2F" + filepath.Base(s.cfg.Root)},
		{http.MethodDelete, "/v1/workspaces/" + wsA + "%2F" + sfs1},
		{http.MethodDelete, "/v1/workspaces/" + wsA + "-sandbox"},
		{http.MethodDelete, "/v1/workspaces/" + wsA + "/filesystems/sfs-x"},
		{http.MethodDelete, "/v1/workspaces/" + wsA + "/filesystems/..%2F" + sfs1},
		{http.MethodDelete, "/v1/workspaces/" + wsA + "/filesystems/%2E%2E"},
		{http.MethodDelete, "/v1/workspaces/..%2F..%2Fetc/filesystems/" + sfs1},
	} {
		rec := serve(t, h, c.method, c.path)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s = %d %s, want 400", c.method, c.path, rec.Code, rec.Body)
			continue
		}
		if msg, _ := decode(t, rec)["error"].(string); !strings.Contains(msg, "invalid id") {
			t.Errorf("%s %s error %q, want it to name the invalid id", c.method, c.path, msg)
		}
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("a refused request removed a file: %v", err)
	}
	entries, _ := os.ReadDir(s.cfg.Root)
	if len(entries) != 2 {
		t.Fatalf("refused requests left %d entries in the store, want only its trash and the one workspace", len(entries))
	}
	// A path the mux cleans (a literal "..") is redirected, never served.
	for _, path := range []string{"/v1/workspaces/..", "/v1/workspaces/../../etc", "/v1/workspaces/" + wsA + "/../" + wsA} {
		if rec := serve(t, h, http.MethodDelete, path); rec.Code == http.StatusNoContent {
			t.Fatalf("DELETE %s was served: %d", path, rec.Code)
		}
	}
	if _, err := os.Stat(sentinel); errors.Is(err, fs.ErrNotExist) {
		t.Fatal("a cleaned path removed the workspace")
	}
}

func TestHTTPUnknownRoutesAndMethods(t *testing.T) {
	h := NewHandler(storeWith(t, newFakeKernel(), 100*gib, 200*gib), quietLogger())
	for _, c := range []struct {
		method, path string
		code         int
		allow        string
	}{
		{http.MethodGet, "/", http.StatusNotFound, ""},
		{http.MethodGet, "/v1/filesystems", http.StatusNotFound, ""},
		{http.MethodGet, "/v1/workspaces/" + wsA + "/filesystems", http.StatusNotFound, ""},
		{http.MethodPost, "/v1/workspaces", http.StatusMethodNotAllowed, "GET"},
		{http.MethodPut, "/v1/workspaces/" + wsA, http.StatusMethodNotAllowed, "GET, DELETE"},
		{http.MethodGet, "/v1/workspaces/" + wsA + "/filesystems/" + sfs1, http.StatusMethodNotAllowed, "PUT, DELETE"},
		{http.MethodPost, "/v1/workspaces/" + wsA + "/filesystems/" + sfs1, http.StatusMethodNotAllowed, "PUT, DELETE"},
	} {
		rec := serve(t, h, c.method, c.path)
		if rec.Code != c.code || rec.Header().Get("Allow") != c.allow {
			t.Errorf("%s %s = %d (Allow %q), want %d (Allow %q)", c.method, c.path, rec.Code, rec.Header().Get("Allow"), c.code, c.allow)
			continue
		}
		if decode(t, rec)["error"] == "" {
			t.Errorf("%s %s has no error message", c.method, c.path)
		}
	}
}

func TestHTTPInternalErrorIsJSON(t *testing.T) {
	k := newFakeKernel()
	h := NewHandler(storeWith(t, k, 100*gib, 200*gib), quietLogger())
	k.fail = errors.New("quotactl: input/output error")
	rec := serve(t, h, http.MethodPut, "/v1/workspaces/"+wsA+"/filesystems/"+sfs1)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(decode(t, rec)["error"].(string), "input/output error") {
		t.Fatalf("PUT with a failing kernel = %d %s, want 500 with the cause", rec.Code, rec.Body)
	}
}
