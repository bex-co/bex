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
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestClientCreateSendsTenantKeyAndMapsStatus(t *testing.T) {
	var gotKey, gotPath, gotMethod string
	var gotBody createRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get(tenantKeyHeader)
		gotPath = r.URL.Path
		gotMethod = r.Method
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode create body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-abc","status":{"state":"Creating"}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	sandbox, err := c.Create(context.Background(), "wskey-123", "img:1", []string{"sh"}, osResourceLimits{CPU: "500m", Memory: "512Mi"}, 600, map[string]string{"A": "b"}, map[string]string{metadataOwner: "id-a"})
	if err != nil {
		t.Fatal(err)
	}
	if sandbox.ID != "os-abc" {
		t.Errorf("id = %q, want os-abc", sandbox.ID)
	}
	if mapOpenSandboxStatus(sandbox.Status.State) != StatusCreating {
		t.Errorf("status = %q, want creating", sandbox.Status.State)
	}
	if gotKey != "wskey-123" {
		t.Errorf("tenant key header = %q, want wskey-123", gotKey)
	}
	if gotMethod != http.MethodPost || gotPath != "/sandboxes" {
		t.Errorf("request = %s %s, want POST /sandboxes", gotMethod, gotPath)
	}
	if gotBody.Timeout != 600 || gotBody.Env["A"] != "b" || gotBody.Metadata[metadataOwner] != "id-a" {
		t.Errorf("create body = %+v, want timeout/env/security metadata", gotBody)
	}
	// The limit is sent verbatim; the request is the overcommit fraction so the
	// pod schedules on a fraction of its cap (see requestFor).
	if gotBody.ResourceLimits.CPU != "500m" || gotBody.ResourceLimits.Memory != "512Mi" {
		t.Errorf("limits = %+v, want 500m/512Mi", gotBody.ResourceLimits)
	}
	if gotBody.ResourceLimits.EphemeralStorage != "" || gotBody.ResourceRequests.EphemeralStorage != "" {
		t.Errorf("ephemeral storage = %q/%q, want none (the LimitRange default)", gotBody.ResourceLimits.EphemeralStorage, gotBody.ResourceRequests.EphemeralStorage)
	}
	if gotBody.ResourceRequests.CPU != "125m" || gotBody.ResourceRequests.Memory != "128Mi" {
		t.Errorf("requests = %+v, want overcommit 125m/128Mi", gotBody.ResourceRequests)
	}
}

// w9-routine/180: OpenSandbox gets a create's env and entrypoint unescaped. Its
// Kubernetes path escapes them once, so an escape here would reach the sandbox.
func TestClientCreateSendsDollarsAsTheyAre(t *testing.T) {
	svc, got := recordingUpstream(t)
	env := map[string]string{"QA_A": "pa$$word", "QA_B": "x$(QA_A)y", "QA_C": "$(NOT_SET)"}
	entrypoint := []string{"/bin/sh", "-c", `echo "$$ $1"`, "_", "/srv/a$$b$(QA_A)"}
	if _, err := svc.Client.Create(context.Background(), "", "img:1", entrypoint, osResourceLimits{CPU: "500m", Memory: "512Mi"}, 0, env, nil); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got.Env, env) || !slices.Equal(got.Entrypoint, entrypoint) {
		t.Errorf("OpenSandbox got env %q and entrypoint %q, want %q and %q", got.Env, got.Entrypoint, env, entrypoint)
	}
}

func TestRequestForQuartersLimitWithFloors(t *testing.T) {
	cases := []struct {
		cpu, mem      string
		wantCPU, wMem string
	}{
		// Agent template: a quarter lets ~4x as many pods schedule on a node.
		{"2", "4Gi", "500m", "1Gi"},
		// Base template: a quarter of a small limit, above the floors.
		{"500m", "512Mi", "125m", "128Mi"},
		// Floors keep a tiny limit's request non-trivial (never below 50m/128Mi).
		{"100m", "256Mi", "50m", "128Mi"},
		// An unparseable value falls through to the limit (pre-overcommit behaviour).
		{"garbage", "4Gi", "garbage", "1Gi"},
	}
	for _, tc := range cases {
		gotCPU, gotMem := requestFor(tc.cpu, tc.mem)
		if gotCPU != tc.wantCPU || gotMem != tc.wMem {
			t.Errorf("requestFor(%q,%q) = %q/%q, want %q/%q", tc.cpu, tc.mem, gotCPU, gotMem, tc.wantCPU, tc.wMem)
		}
	}
}

// An ephemeral storage limit requests a quarter, within the LimitRange's 1Gi
// default request (the floor) and 2Gi (the cap): a 40Gi limit must not ask the
// scheduler for 10Gi. No limit asks for nothing.
func TestEphemeralRequestForQuartersLimitWithinFloorAndCap(t *testing.T) {
	cases := map[string]string{
		"40Gi":    "2Gi",    // the base template: a quarter is 10Gi, capped
		"30Gi":    "2Gi",    // the agent templates
		"8Gi":     "2Gi",    // a quarter is exactly the cap
		"6Gi":     "1536Mi", // a quarter between floor and cap passes through
		"2Gi":     "1Gi",    // a quarter below the floor
		"":        "",
		"garbage": "",
	}
	for limit, want := range cases {
		if got := ephemeralRequestFor(limit); got != want {
			t.Errorf("ephemeralRequestFor(%q) = %q, want %q", limit, got, want)
		}
	}
}

// The ephemeral storage limit and its request travel in the create body.
func TestClientCreateSendsEphemeralStorage(t *testing.T) {
	var gotBody createRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-abc","status":{"state":"Creating"}}`))
	}))
	defer srv.Close()
	limits := osResourceLimits{CPU: "4", Memory: "8Gi", EphemeralStorage: "30Gi"}
	if _, err := NewClient(srv.URL).Create(context.Background(), "k", "img", []string{"sh"}, limits, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	if gotBody.ResourceLimits.EphemeralStorage != "30Gi" || gotBody.ResourceRequests.EphemeralStorage != "2Gi" {
		t.Errorf("ephemeral storage limit/request = %q/%q, want 30Gi/2Gi", gotBody.ResourceLimits.EphemeralStorage, gotBody.ResourceRequests.EphemeralStorage)
	}
}

func TestClientGetMapsRunningAndNotFound(t *testing.T) {
	var notFound bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if notFound {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"id":"os-abc","status":{"state":"Running"}}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	sandbox, err := c.Get(context.Background(), "k", "os-abc")
	if err != nil || mapOpenSandboxStatus(sandbox.Status.State) != StatusRunning {
		t.Fatalf("get running: sandbox=%+v err=%v", sandbox, err)
	}
	notFound = true
	_, err = c.Get(context.Background(), "k", "os-abc")
	if !errors.Is(err, errOpenSandboxNotFound) {
		t.Fatalf("get 404 error = %v, want errOpenSandboxNotFound", err)
	}
}

func TestClientEscapesSandboxIDAndNeverForwardsTenantKeyOnRedirect(t *testing.T) {
	var redirected bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected = true
	}))
	defer target.Close()

	var escapedPath, rawQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escapedPath, rawQuery = r.URL.EscapedPath(), r.URL.RawQuery
		http.Redirect(w, r, target.URL+"/capture", http.StatusFound)
	}))
	defer upstream.Close()

	_, err := NewClient(upstream.URL).Get(context.Background(), "workspace-capability", "../other?admin=1")
	if err == nil {
		t.Fatal("redirect response must not be treated as a sandbox")
	}
	if redirected {
		t.Fatal("OpenSandbox client followed a redirect carrying the tenant key")
	}
	if rawQuery != "" || escapedPath != "/sandboxes/..%2Fother%3Fadmin=1" {
		t.Fatalf("sandbox id contributed URL syntax: escapedPath=%q rawQuery=%q", escapedPath, rawQuery)
	}
}

func TestClientListHandlesArrayAndWrapped(t *testing.T) {
	bodies := []string{`[{"id":"a","status":{"state":"Running"}}]`, `{"items":[{"id":"b","status":{"state":"Paused"}}]}`}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(bodies[idx]))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	for i := range bodies {
		idx = i
		got, err := c.List(context.Background(), "k")
		if err != nil {
			t.Fatalf("list body %d: %v", i, err)
		}
		if len(got) != 1 {
			t.Fatalf("list body %d: got %d sandboxes, want 1", i, len(got))
		}
	}
}

func TestClientSuspendResumeTerminate(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	ctx := context.Background()

	if err := c.Suspend(ctx, "k", "id1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx, "k", "id1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Terminate(ctx, "k", "id1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /sandboxes/id1/pause", "POST /sandboxes/id1/resume", "DELETE /sandboxes/id1"}
	for i, w := range want {
		if paths[i] != w {
			t.Errorf("call %d = %q, want %q", i, paths[i], w)
		}
	}
}

// TestClientLifetimeCalls pins the OpenSandbox 0.2.2 wire shape of the
// metadata merge patch and renew-expiration (api/lifecycle.py,
// RenewSandboxExpirationRequest.expiresAt), and the 409 a sandbox without an
// expiry answers.
func TestClientLifetimeCalls(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get(tenantKeyHeader)+" "+string(body))
		if strings.HasPrefix(r.URL.Path, "/sandboxes/no-expiry/") {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	ctx := context.Background()
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.FixedZone("x", 3600))
	if err := c.PatchMetadata(ctx, "k", "id1", map[string]string{metadataResumedAt: "1"}); err != nil {
		t.Fatal(err)
	}
	if err := c.RenewExpiration(ctx, "k", "id1", at); err != nil {
		t.Fatal(err)
	}
	if err := c.RenewExpiration(ctx, "k", "no-expiry", at); !errors.Is(err, errOpenSandboxConflict) {
		t.Fatalf("renew without an expiry = %v, want errOpenSandboxConflict", err)
	}
	want := []string{
		`PATCH /sandboxes/id1/metadata k {"bex.co/resumed-at":"1"}`,
		`POST /sandboxes/id1/renew-expiration k {"expiresAt":"2026-12-07T11:00:00Z"}`,
	}
	if !slices.Equal(calls[:2], want) {
		t.Fatalf("calls = %q, want %q", calls[:2], want)
	}
}

func TestClientCreateErrorsOnBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`boom`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, err := c.Create(context.Background(), "k", "img", []string{"sh"}, osResourceLimits{CPU: "500m", Memory: "512Mi"}, 0, nil, nil); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestClientCreateMapsPodReadyTimeoutSignature(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	// The server's own error code for an elapsed synchronous pod-ready wait.
	body = `{"code":"KUBERNETES::POD_READY_TIMEOUT","message":"sandbox pod not ready within 300s"}`
	if _, err := c.Create(context.Background(), "k", "img", []string{"sh"}, osResourceLimits{CPU: "500m", Memory: "512Mi"}, 0, nil, nil); !errors.Is(err, errPodReadyTimeout) {
		t.Fatalf("timeout-signature create error = %v, want errPodReadyTimeout", err)
	}

	// Narrow mapping: any other failure — even the same status — keeps the
	// generic mapping and is never reported as a capacity refusal.
	body = `{"code":"KUBERNETES::INTERNAL","message":"boom"}`
	if _, err := c.Create(context.Background(), "k", "img", []string{"sh"}, osResourceLimits{CPU: "500m", Memory: "512Mi"}, 0, nil, nil); err == nil || errors.Is(err, errPodReadyTimeout) {
		t.Fatalf("non-timeout create error = %v, want a generic error without errPodReadyTimeout", err)
	}
}

// pagedSandboxServer serves OpenSandbox 0.2.2's paged list: newest first,
// page/pageSize query parameters (pageSize default 20), {items, pagination}.
func pagedSandboxServer(t *testing.T, ids func() []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/sandboxes" {
			http.NotFound(w, r)
			return
		}
		page, size := 1, 20
		if v := r.URL.Query().Get("page"); v != "" {
			page, _ = strconv.Atoi(v)
		}
		if v := r.URL.Query().Get("pageSize"); v != "" {
			size, _ = strconv.Atoi(v)
		}
		all := ids()
		start, end := min((page-1)*size, len(all)), min(page*size, len(all))
		items := make([]map[string]any, 0, end-start)
		for _, id := range all[start:end] {
			items = append(items, map[string]any{"id": id, "status": map[string]string{"state": "Running"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": items,
			"pagination": map[string]any{
				"page": page, "pageSize": size, "totalItems": len(all),
				"totalPages": (len(all) + size - 1) / size, "hasNextPage": end < len(all),
			},
		})
	}))
}

// TestListReadsEveryPage is round 24's S-1: OpenSandbox answers 20 sandboxes
// a page by default, and a first-page-only List hid every older sandbox from
// the meter, the caps and teardown.
func TestListReadsEveryPage(t *testing.T) {
	ids := make([]string, 450)
	for i := range ids {
		ids[i] = fmt.Sprintf("sbx-%03d", i)
	}
	srv := pagedSandboxServer(t, func() []string { return ids })
	defer srv.Close()

	got, err := NewClient(srv.URL).List(context.Background(), "key")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != len(ids) || got[0].ID != "sbx-000" || got[len(got)-1].ID != "sbx-449" {
		t.Fatalf("List returned %d sandboxes (%s…%s), want all %d", len(got), got[0].ID, got[len(got)-1].ID, len(ids))
	}
}

// A sandbox created or deleted while List reads shifts others across pages,
// so pages read across the change do not add up to the list: List reads it
// again, and refuses a list that keeps changing.
func TestListRereadsOrRefusesAListThatMovedWhileItRead(t *testing.T) {
	base := make([]string, 250)
	for i := range base {
		base[i] = fmt.Sprintf("sbx-%03d", i)
	}
	for _, tc := range []struct {
		name   string
		change func(ids []string) []string
		moves  int // reads after which the list keeps changing (0: every read)
	}{
		{name: "a create between pages", change: func(ids []string) []string { return append([]string{"sbx-new"}, ids...) }, moves: 1},
		{name: "a delete between pages", change: func(ids []string) []string { return ids[1:] }, moves: 1},
		{name: "a list that never settles", change: func(ids []string) []string { return append([]string{fmt.Sprintf("sbx-x%d", len(ids))}, ids...) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids := slices.Clone(base)
			calls := 0
			srv := pagedSandboxServer(t, func() []string {
				calls++
				// Change between a read's first and second page.
				if calls%2 == 0 && (tc.moves == 0 || calls/2 <= tc.moves) {
					ids = tc.change(ids)
				}
				return ids
			})
			defer srv.Close()

			got, err := NewClient(srv.URL).List(context.Background(), "key")
			if tc.moves == 0 {
				if err == nil {
					t.Fatalf("List returned %d sandboxes from a list that never settled, want an error", len(got))
				}
				return
			}
			if err != nil || len(got) != len(ids) {
				t.Fatalf("List = %d sandboxes (%v), want the settled list's %d after one re-read", len(got), err, len(ids))
			}
		})
	}
}

// ListByMetadata asks the server to filter, so one sandbox costs one page.
func TestListByMetadataSendsTheServerFilter(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("metadata")
		_, _ = io.WriteString(w, `{"items":[],"pagination":{"page":1,"pageSize":200,"totalItems":0,"totalPages":0,"hasNextPage":false}}`)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL).ListByMetadata(context.Background(), "key", map[string]string{"bex.co/sandbox-id": "sbx-abc"}); err != nil {
		t.Fatal(err)
	}
	if got != "bex.co%2Fsandbox-id=sbx-abc" {
		t.Fatalf("metadata filter = %q, want the URL-encoded key=value OpenSandbox parses", got)
	}
}

// TestATransitionTimeThatIsOnlyTheCreationTimeReadsAsNone: upstream's
// BatchSandbox provider answers the creation time as every state's
// lastTransitionAt, and a malformed one must not fail the read.
func TestATransitionTimeThatIsOnlyTheCreationTimeReadsAsNone(t *testing.T) {
	stamped := strconv.FormatInt(time.Date(2026, 12, 10, 8, 0, 0, 123000, time.UTC).UnixMicro(), 10)
	for _, tc := range []struct{ name, body, want string }{
		{"the creation time", `{"id":"a","createdAt":"2026-12-10T08:00:00Z","status":{"state":"Paused","lastTransitionAt":"2026-12-10T08:00:00Z"}}`, ""},
		{"the creation time beside bex's own stamp", `{"id":"a","createdAt":"2026-12-10T08:00:00Z","metadata":{"` + metadataCreatedAt + `":"` + stamped + `"},"status":{"state":"Paused","lastTransitionAt":"2026-12-10T08:00:00+00:00"}}`, ""},
		{"malformed", `{"id":"a","createdAt":"2026-12-10T08:00:00Z","status":{"state":"Paused","lastTransitionAt":"yesterday"}}`, ""},
		{"a transition", `{"id":"a","createdAt":"2026-12-10T08:00:00Z","status":{"state":"Paused","lastTransitionAt":"2026-12-10T08:05:01Z"}}`, "2026-12-10T08:05:01Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var box osSandbox
			if err := json.Unmarshal([]byte(tc.body), &box); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			got := ""
			if at := box.transitionAt(); at != nil {
				got = at.Format(time.RFC3339)
			}
			if got != tc.want {
				t.Fatalf("transitionAt = %q, want %q", got, tc.want)
			}
		})
	}
}
