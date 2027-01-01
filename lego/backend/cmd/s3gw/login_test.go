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

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/dbrole"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/s3client"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// dependencies is an OpenFGA that allows every check and an OpenBao that holds
// one secret for every key.
func dependencies(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stores":
			_, _ = io.WriteString(w, `{"stores":[{"id":"store","name":"bex"}]}`)
		case strings.HasSuffix(r.URL.Path, "/check"):
			_, _ = io.WriteString(w, `{"allowed":true}`)
		case r.URL.Path == "/v1/auth/kubernetes/login":
			_, _ = io.WriteString(w, `{"auth":{"client_token":"t","lease_duration":3600}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{"data":{"secret":"the-secret"},"metadata":{"version":1}}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A release rolls the gateway beside the bex-api that migrates its database and
// grants its login. Until both are done the new pod is alive, not Ready and takes
// no request, while the old ones serve; then it serves with that login alone.
func TestTheGatewayWaitsForItsLoginsGrantsAndServesWithThem(t *testing.T) {
	ctx := context.Background()
	uri := testenv.EmptyDatabase(t)
	db, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, "REVOKE ALL ON SCHEMA public FROM PUBLIC"); err != nil {
		t.Fatal(err)
	}
	role := dbrole.S3Gateway
	var loginURI string
	role.Name, loginURI = testenv.NewLogin(t, uri)
	jwt := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(jwt, []byte("a-pod-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	deps := dependencies(t)
	cfg := &config{
		DBURI: loginURI, OpenFGAURL: deps.URL, OpenBaoURL: deps.URL, OpenBaoJWTPath: jwt, Namespace: "bex-system",
		ObjectStorage: objectstorage.Credentials{AccessKey: "a", SecretKey: "s"},
	}
	on := listen{s3: freeAddr(t), probes: freeAddr(t), drain: time.Millisecond, poll: 20 * time.Millisecond}
	serving, sigterm := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- run(serving, cfg, on) }()
	stopped := func() {
		t.Helper()
		sigterm()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("run = %v after SIGTERM", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("the gateway outlived SIGTERM by 20 s")
		}
	}
	defer stopped()

	probe := func(path string) int {
		resp, err := http.Get("http://" + on.probes + path)
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	waits := func(when string) {
		t.Helper()
		for until := time.Now().Add(300 * time.Millisecond); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if alive, ready := probe("/healthz"), probe("/readyz"); alive != http.StatusOK || ready != http.StatusServiceUnavailable {
				t.Fatalf("%s: /healthz %d and /readyz %d, want 200 and 503", when, alive, ready)
			}
			if c, err := net.Dial("tcp", on.s3); err == nil {
				_ = c.Close()
				t.Fatalf("%s: the gateway takes connections", when)
			}
		}
	}
	waitListening(t, on.probes)
	waits("with no tables")
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	waits("with the tables and no grants")
	if _, err := role.GrantMissing(ctx, db); err != nil {
		t.Fatal(err)
	}
	waitListening(t, on.s3)
	if got := probe("/readyz"); got != http.StatusOK {
		t.Errorf("/readyz = %d once it serves, want 200", got)
	}

	// The program as main wires it, under that login: the key, the login
	// requirements, the billing state, the bucket and its audit row.
	owner := store.NewPGStore(db)
	tenant, err := owner.CreateTenant(ctx, "s3gw-run", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	key, err := owner.CreateObjectAccessKey(ctx, store.ObjectAccessKey{ID: ids.New(ids.ObjectAccessKey), WorkspaceID: tenant.ID, CreatedBy: "usr-a", Name: "k", Permission: objectstorage.KeyPermissionReadWrite}, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{key.CreatedBy, "usr-another-admin"} {
		if err := owner.AddMember(ctx, member, tenant.ID, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	client := s3client.New(s3client.Config{Endpoint: "http://" + on.s3, Region: "oregon", AccessKey: key.ID, SecretKey: "the-secret", MaxAttempts: 1})
	bucket := "photos"
	// A key does no more than its creator's role, whatever OpenFGA still says.
	if err := owner.UpdateMemberRole(ctx, tenant.ID, key.CreatedBy, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); !isAccessDenied(err) {
		t.Errorf("CreateBucket for a creator queued as viewer = %v, want AccessDenied", err)
	}
	if got, err := client.ListBuckets(ctx, &s3.ListBucketsInput{}); err != nil || len(got.Buckets) != 0 {
		t.Errorf("ListBuckets for a creator queued as viewer = %+v, %v, want it answered", got, err)
	}
	if err := owner.UpdateMemberRole(ctx, tenant.ID, key.CreatedBy, "developer"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); err != nil {
		t.Errorf("CreateBucket: %v", err)
	}
	if got, err := client.ListBuckets(ctx, &s3.ListBucketsInput{}); err != nil || len(got.Buckets) != 1 {
		t.Errorf("ListBuckets = %+v, %v, want the bucket", got, err)
	}
	var used bool
	var rows int
	if err := db.QueryRow(ctx, `SELECT last_used_at IS NOT NULL, (SELECT count(*) FROM audit_events WHERE workspace_id = $2 AND verb = $3)
		FROM object_access_keys WHERE id = $1`, key.ID, tenant.ID, objectstorage.AuditVerbCreateBucket).Scan(&used, &rows); err != nil || !used || rows != 2 {
		t.Errorf("the key's use recorded %t, %d audit rows, %v; want true and 2, the refused create and the one done: the gateway logs a write its login refuses and goes on", used, rows, err)
	}
}

func isAccessDenied(err error) bool {
	var answer interface{ ErrorCode() string } // smithy.APIError, without importing it
	return errors.As(err, &answer) && answer.ErrorCode() == "AccessDenied"
}

// A refused password does not end by waiting, so the pod restarts, and reads the
// Secret again.
func TestTheGatewayExitsOnARefusedPassword(t *testing.T) {
	uri := testenv.EmptyDatabase(t)
	_, loginURI := testenv.NewLogin(t, uri)
	wrong := strings.Replace(loginURI, "@", "x@", 1)
	err := run(t.Context(), &config{DBURI: wrong, OpenBaoURL: "http://127.0.0.1:1", ObjectStorage: objectstorage.Credentials{AccessKey: "a", SecretKey: "s"}},
		listen{s3: freeAddr(t), probes: freeAddr(t), poll: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "database preflight") {
		t.Errorf("run with a refused password = %v, want it to end", err)
	}
	if err != nil && strings.Contains(err.Error(), "x@") {
		t.Error("the error holds the connection string")
	}
}
