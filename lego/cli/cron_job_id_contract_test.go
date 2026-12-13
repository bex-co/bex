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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/render-oss/cli/pkg/resource"
	"github.com/render-oss/cli/pkg/validate"
)

// TestPinnedCLICronJobIDContract exercises the pinned upstream Render CLI's
// IsCronJobID and crn- routing paths:
//   - validate.IsCronJobID accepts Render's Terraform cron cassette id;
//   - `bex restart crn-… --confirm` refuses client-side with "cron jobs cannot
//     be restarted" without sending any HTTP request;
//   - `bex deploys create crn-… --confirm -o json` and `bex services delete
//     crn-… --confirm -o json` treat crn- as a service id directly;
//   - upstream resource.GetResource treats crn- identically to Render's (no
//     crn- branch, returning "unknown resource type" in interactive pickers —
//     parity with Render, not a regression).
func TestPinnedCLICronJobIDContract(t *testing.T) {
	t.Parallel()
	const crnID = "crn-d0ibji4funbc73fd4h30"
	if !validate.IsCronJobID(crnID) {
		t.Fatalf("pinned CLI validate.IsCronJobID(%q) = false, want true", crnID)
	}
	if validate.IsCronJobID("srv-d0ibji4funbc73fd4h30") || validate.IsCronJobID("crn-short") {
		t.Fatal("validate.IsCronJobID accepted non-cron or short id")
	}

	// 1. Client-side restart refusal for crn- sends zero HTTP requests.
	t.Run("restart refuses crn- client-side", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusInternalServerError)
		}))
		t.Cleanup(api.Close)

		stdout, stderr, err := runBexAgainst(t, api.URL, "restart", crnID, "--confirm")
		if err == nil {
			t.Fatalf("restart %s succeeded, want client-side refusal\nstdout: %s\nstderr: %s", crnID, stdout, stderr)
		}
		combined := stdout + stderr
		if !strings.Contains(combined, "cron jobs cannot be restarted") {
			t.Fatalf("restart %s output = %q, want Render's 'cron jobs cannot be restarted'", crnID, combined)
		}
		if hits.Load() != 0 {
			t.Fatalf("restart %s made %d HTTP requests, want 0 (client-side refusal)", crnID, hits.Load())
		}
	})

	// 2. deploys create crn-… hits /v1/services/crn-…/deploys directly.
	t.Run("deploys create addresses crn- directly", func(t *testing.T) {
		t.Parallel()
		var mu sync.Mutex
		var gotPath string
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			gotPath = r.Method + " " + r.URL.Path
			mu.Unlock()
			if r.Method == http.MethodPost && r.URL.Path == "/v1/services/"+crnID+"/deploys" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"dep-crn00000000000000000","status":"created","trigger":"api"}`))
				return
			}
			http.NotFound(w, r)
		}))
		t.Cleanup(api.Close)

		stdout, stderr, err := runBexAgainst(t, api.URL, "deploys", "create", crnID, "-o", "json", "--confirm")
		if err != nil {
			t.Fatalf("deploys create %s: %v\nstdout:\n%s\nstderr:\n%s", crnID, err, stdout, stderr)
		}
		var dep struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(stdout), &dep); err != nil || dep.ID != "dep-crn00000000000000000" {
			t.Fatalf("deploys create stdout = %s (err %v)", stdout, err)
		}
		mu.Lock()
		req := gotPath
		mu.Unlock()
		if req != "POST /v1/services/"+crnID+"/deploys" {
			t.Errorf("request = %q, want POST /v1/services/%s/deploys", req, crnID)
		}
	})

	// 3. services delete crn-… resolves crn- as a service ID (looksLikeServiceID)
	// instead of searching by name.
	t.Run("services delete resolves crn- by ID", func(t *testing.T) {
		t.Parallel()
		var mu sync.Mutex
		var paths []string
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			paths = append(paths, r.Method+" "+r.URL.Path)
			mu.Unlock()
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/v1/services/"+crnID:
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"` + crnID + `","name":"nightly","type":"cron_job","ownerId":"tea-bex","serviceDetails":{"schedule":"0 * * * *"}}`))
			case r.Method == http.MethodDelete && r.URL.Path == "/v1/services/"+crnID:
				w.WriteHeader(http.StatusNoContent)
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(api.Close)

		stdout, stderr, err := runBexAgainst(t, api.URL, "services", "delete", crnID, "--confirm", "-o", "json")
		if err != nil {
			t.Fatalf("services delete %s: %v\nstdout:\n%s\nstderr:\n%s", crnID, err, stdout, stderr)
		}
		mu.Lock()
		gotPaths := append([]string(nil), paths...)
		mu.Unlock()
		if slices.Contains(gotPaths, "GET /v1/services") {
			t.Errorf("services delete listed services by name instead of addressing %s directly: %v", crnID, gotPaths)
		}
		if !slices.Contains(gotPaths, "DELETE /v1/services/"+crnID) {
			t.Errorf("services delete requests = %v, want DELETE /v1/services/%s", gotPaths, crnID)
		}
	})

	// 4. Document upstream interactive-picker parity: upstream
	// resource.Service.GetResource has no crn- branch and answers "unknown
	// resource type" on Render and bex alike.
	t.Run("upstream GetResource treats crn- identically to Render", func(t *testing.T) {
		t.Parallel()
		var rs resource.Service
		_, err := rs.GetResource(context.Background(), crnID)
		if err == nil || err.Error() != "unknown resource type" {
			t.Fatalf("upstream GetResource(%q) = %v, want 'unknown resource type'", crnID, err)
		}
	})
}
