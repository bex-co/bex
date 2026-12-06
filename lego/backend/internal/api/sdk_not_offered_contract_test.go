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

package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// w3/182: the calls of Render's SDK v1.13.0 for sandbox ports at a public URL
// (private alpha on Render) and shared filesystems (alpha), as
// internal/sandbox/testdata/sdk-v1.13.0-contract.json records them, go
// through the composed server and each gets the refusal the contract names:
// a sentence saying the feature is not offered, which both SDKs raise as a
// ClientError carrying it.
//
// The contract's routes are exactly the ones sandbox.NotOfferedRoutes mounts,
// so a route added to either side without the other fails here.
func TestSDKPortsAndSharedFilesystemsAreRefusedByName(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.13.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		NotOffered struct {
			Requests map[string]struct {
				Method  string          `json:"method"`
				Path    string          `json:"path"`
				Body    json.RawMessage `json:"body"`
				Refusal struct {
					Status  int    `json:"status"`
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"refusal"`
			} `json:"requests"`
		} `json:"notOffered"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	handler := notOfferedServer(t)
	bind := strings.NewReplacer("$SANDBOX", "sbx-"+strings.Repeat("s", 20), "$OWNER", "tea-bex", "$PORT", "8080").Replace
	pattern := strings.NewReplacer("$SANDBOX", "{id}", "$PORT", "{port}").Replace

	var routes []string
	for name, tc := range c.NotOffered.Requests {
		path, _, _ := strings.Cut(tc.Path, "?")
		if route := tc.Method + " /v1" + pattern(path); route != "POST /v1/sandboxes" {
			routes = append(routes, route)
		}
		t.Run(name, func(t *testing.T) {
			body := ""
			if len(tc.Body) > 0 {
				body = bind(string(tc.Body))
			}
			rec := do(t, handler, tc.Method, "/v1"+bind(tc.Path), testToken, body)
			// Python parses the body as JSON before it raises, and both SDKs
			// put its message in the error.
			var got struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("= %d %q, which is not the JSON error the SDKs parse: %v", rec.Code, rec.Body, err)
			}
			if rec.Code != tc.Refusal.Status || got.Message != tc.Refusal.Message || got.Code != tc.Refusal.Code {
				t.Errorf("= %d %s, want %d with code %q and message %q", rec.Code, rec.Body, tc.Refusal.Status, tc.Refusal.Code, tc.Refusal.Message)
			}
			if anonymous := do(t, handler, tc.Method, "/v1"+bind(tc.Path), "", body); anonymous.Code != http.StatusUnauthorized {
				t.Errorf("with no credential = %d %s, want 401", anonymous.Code, anonymous.Body)
			}
		})
	}
	slices.Sort(routes)
	if mounted := slices.Sorted(maps.Keys(sandbox.NotOfferedRoutes)); !slices.Equal(routes, mounted) {
		t.Errorf("the SDK contract refuses the routes %v, and bex-api mounts %v", routes, mounted)
	}
}
