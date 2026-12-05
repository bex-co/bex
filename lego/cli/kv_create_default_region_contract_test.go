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

package main_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

// kvCreateDefaultRequest is the body `bex kv create` sends with no --region.
// lego/backend/internal/api's TestCLIDefaultKeyValueSharesANoRegionServicesNetwork
// replays it against the composed bex-api, so the pinned client and the server
// cannot drift apart on what "no region" means (w8/m784).
const kvCreateDefaultRequest = "testdata/kv-create-default-request.json"

// The pinned client fills in Render's default region itself when `kv create`
// names none (pkg/keyvalue/create.go: `input.Region == nil` → oregon), where
// `services create` and `pg create` send no region at all. bex-api must put
// that Key Value in the private network of the services created with no
// region, as Render's one default does; the backend half of this contract
// checks that. BEX_UPDATE_GOLDEN=1 rewrites the golden from what the client
// sends.
func TestKeyValueCreateWithNoRegionSendsRendersDefault(t *testing.T) {
	var (
		mu   sync.Mutex
		sent []byte
	)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/owners":
			_, _ = w.Write([]byte(`[{"owner":{"id":"tea-bex","name":"Bex","email":"bex@example.test","type":"team"}}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/key-value":
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			sent = body
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"red-dc9qpb88a4ks738emhf0","name":"cache","plan":"free","region":"oregon","status":"creating","owner":{"id":"tea-bex","name":"Bex","type":"team"},"createdAt":"2026-12-05T06:00:00Z","updatedAt":"2026-12-05T06:00:00Z"}`))
		default:
			t.Logf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)

	command := bexAgainst(t, api.URL, "kv", "create", "--name", "cache", "--plan", "free", "--confirm", "-o", "json")
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		t.Fatalf("kv create: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errOut.String())
	}
	mu.Lock()
	body := sent
	mu.Unlock()
	if body == nil {
		t.Fatalf("kv create sent no POST /v1/key-value\nstdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("POST /v1/key-value body %s: %v", body, err)
	}
	if got["region"] != "oregon" {
		t.Fatalf("kv create with no --region sent region %v, want Render's default oregon: %s", got["region"], body)
	}

	path := filepath.FromSlash(kvCreateDefaultRequest)
	if os.Getenv("BEX_UPDATE_GOLDEN") == "1" {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, body, "", "  "); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(pretty.Bytes(), '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the shared golden: %v", err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kv create's body drifted from %s, which bex-api's contract test replays\n got: %s\nwant: %s", path, body, raw)
	}
}
