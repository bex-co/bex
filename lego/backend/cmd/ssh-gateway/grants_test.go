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
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

const waitTestRole = "bex_ssh_gw_wait_test"

// gatewayProcess is main in a child process of this test binary.
type gatewayProcess struct {
	cmd               *exec.Cmd
	ssh, metrics, log string
	exited            chan error
}

// output is what the gateway has logged so far.
func (g *gatewayProcess) output() string {
	out, err := os.ReadFile(g.log)
	if err != nil {
		return err.Error()
	}
	return string(out)
}

// startGateway runs main against dbURI with every ticketed listener off. No
// Kubernetes API and no OpenFGA answers it, which its start does not need.
func startGateway(t *testing.T, dbURI string) *gatewayProcess {
	t.Helper()
	dir := t.TempDir()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	key, kubeconfig := filepath.Join(dir, "host_key"), filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(key, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kubeconfig, []byte(`{"apiVersion": "v1", "kind": "Config", "current-context": "none",
		"contexts": [{"name": "none", "context": {"cluster": "none", "user": "none"}}], "users": [{"name": "none", "user": {}}],
		"clusters": [{"name": "none", "cluster": {"server": "http://127.0.0.1:1"}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	g := &gatewayProcess{log: filepath.Join(dir, "log"), ssh: freeAddr(t), metrics: freeAddr(t), exited: make(chan error, 1)}
	g.cmd = exec.Command(os.Args[0], "-test.run=^TestGatewayMainInAChild$")
	g.cmd.Env = []string{
		"BEX_SSH_GATEWAY_TEST_RUN_MAIN=1", "HOME=" + dir, "KUBECONFIG=" + kubeconfig,
		"BEX_CP_DB_URI=" + dbURI, "BEX_OPENFGA_URL=http://127.0.0.1:1", "BEX_SSH_HOST_KEY_PATH=" + key,
		"BEX_SSH_ADDR=" + g.ssh, "BEX_SSH_METRICS_ADDR=" + g.metrics, "BEX_SSH_ACCEPT_WINDOW=1ms",
	}
	logFile, err := os.Create(g.log)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = logFile.Close() }()
	g.cmd.Stdout, g.cmd.Stderr = logFile, logFile
	if err := g.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { g.exited <- g.cmd.Wait() }()
	t.Cleanup(func() { _ = g.cmd.Process.Kill() })
	return g
}

// probe is the status the kubelet would get, or 0 with no answer.
func (g *gatewayProcess) probe(path string) int {
	client := http.Client{Timeout: time.Second}
	resp, err := client.Get("http://" + g.metrics + path)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// becomes waits until path answers status.
func (g *gatewayProcess) becomes(t *testing.T, path string, status int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for g.probe(path) != status {
		select {
		case err := <-g.exited:
			t.Fatalf("the gateway exited (%v) before %s answered %d:\n%s", err, path, status, g.output())
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never answered %d:\n%s", path, status, g.output())
		}
	}
}

// staysWaiting looks for many of the child's polls: alive, not Ready, and taking
// no SSH connection.
func (g *gatewayProcess) staysWaiting(t *testing.T, when string) {
	t.Helper()
	for until := time.Now().Add(time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
		if healthy, ready := g.probe("/healthz"), g.probe("/readyz"); healthy != http.StatusOK || ready != http.StatusServiceUnavailable {
			t.Fatalf("%s: /healthz %d and /readyz %d, want 200 and 503:\n%s", when, healthy, ready, g.output())
		}
		if conn, err := net.DialTimeout("tcp", g.ssh, time.Second); err == nil {
			_ = conn.Close()
			t.Fatalf("%s: the gateway takes SSH connections", when)
		}
	}
}

func (g *gatewayProcess) stops(t *testing.T) {
	t.Helper()
	if err := g.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-g.exited:
		if err != nil {
			t.Errorf("the gateway ended with %v after SIGTERM:\n%s", err, g.output())
		}
	case <-time.After(15 * time.Second):
		t.Errorf("the gateway outlived SIGTERM by 15 s:\n%s", g.output())
	}
}

func TestGatewayMainInAChild(t *testing.T) {
	if os.Getenv("BEX_SSH_GATEWAY_TEST_RUN_MAIN") != "1" {
		t.Skip("run by the tests below")
	}
	os.Args = []string{"ssh-gateway"}
	releasePoll = 50 * time.Millisecond
	main()
}

// waitTestRoleURI creates the gateway's role for a test and returns an empty
// database's URI as a superuser and as that role. As in production, its schema
// is open to nobody but the roles it is granted to.
func waitTestRoleURI(t *testing.T) (admin, scoped string) {
	t.Helper()
	ctx := context.Background()
	testenv.FreshRole(t, waitTestRole)
	admin = testenv.EmptyDatabase(t)
	db, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	password := fmt.Sprintf("%x", time.Now().UnixNano())
	if _, err := db.Exec(ctx, "REVOKE ALL ON SCHEMA public FROM PUBLIC; CREATE ROLE "+waitTestRole+
		" LOGIN PASSWORD '"+password+"' NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT"); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(waitTestRole, password)
	return admin, u.String()
}

// A release rolls the gateway and bex-api together (w33/m1199). The new gateway
// finds none of the release's tables, then the tables without its grants, and
// is alive and not Ready through both; once bex-api granted, it serves.
func TestGatewayWaitsForItsReleasesTablesAndGrants(t *testing.T) {
	ctx := context.Background()
	admin, scoped := waitTestRoleURI(t)
	g := startGateway(t, scoped)
	g.becomes(t, "/healthz", http.StatusOK)
	g.staysWaiting(t, "before the migrations")

	if err := store.Migrate(admin); err != nil {
		t.Fatalf("migrate, as bex-api does: %v", err)
	}
	g.staysWaiting(t, "after the migrations, before the grants")
	if !strings.Contains(g.output(), "public.agent_session_turns:SELECT") {
		t.Errorf("the gateway does not say what it waits for:\n%s", g.output())
	}

	pool, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := dbrole.GrantMissing(ctx, pool, waitTestRole); err != nil {
		t.Fatalf("grant, as bex-api does: %v", err)
	}
	g.becomes(t, "/readyz", http.StatusOK)
	conn, err := net.DialTimeout("tcp", g.ssh, 5*time.Second)
	if err != nil {
		t.Fatalf("a Ready gateway takes no SSH connection: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if banner, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.HasPrefix(banner, "SSH-2.0-") {
		t.Errorf("SSH banner %q, %v", banner, err)
	}
	_ = conn.Close()
	g.stops(t)
}

// Most releases add a column to a table the gateway may already read, and no
// grant. The new gateway waits for that migration too: its queries can name the
// column. On 2026-12-29 one was Ready seconds before its release's migration
// ran (w33/m1199/t006).
func TestGatewayWaitsForAMigrationThatNeedsNoGrant(t *testing.T) {
	ctx := context.Background()
	admin, scoped := waitTestRoleURI(t)
	if err := store.Migrate(admin); err != nil {
		t.Fatal(err)
	}
	db, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := dbrole.GrantMissing(ctx, db, waitTestRole); err != nil {
		t.Fatal(err)
	}
	// The older release's schema, as far as the gateway can tell.
	if _, err := db.Exec(ctx, "UPDATE schema_migrations SET version = version - 1"); err != nil {
		t.Fatal(err)
	}
	g := startGateway(t, scoped)
	g.becomes(t, "/healthz", http.StatusOK)
	g.staysWaiting(t, "before the newest migration")
	if !strings.Contains(g.output(), "the schema is at migration") {
		t.Errorf("the gateway does not say what it waits for:\n%s", g.output())
	}
	if _, err := db.Exec(ctx, "UPDATE schema_migrations SET version = version + 1"); err != nil {
		t.Fatal(err)
	}
	g.becomes(t, "/readyz", http.StatusOK)
	g.stops(t)
}

// A waiting gateway that a newer release or a rollback replaces ends at once: it
// holds no session to drain.
func TestAWaitingGatewayEndsAtSIGTERM(t *testing.T) {
	_, scoped := waitTestRoleURI(t)
	g := startGateway(t, scoped)
	g.becomes(t, "/healthz", http.StatusOK)
	g.staysWaiting(t, "with no tables")
	g.stops(t)
}

// Waiting helps neither a refused password nor another answer it cannot read as
// "not yet": the gateway returns it, and main exits with it.
func TestWaitForReleaseReturnsWhatWaitingCannotFix(t *testing.T) {
	calls := 0
	refused := &pgconn.PgError{Code: "28P01"}
	err := waitForRelease(context.Background(), func(ctx context.Context) error {
		if calls++; calls < 3 {
			return &dbrole.MissingError{Privileges: []string{"public.x:SELECT"}}
		}
		return refused
	}, time.Millisecond)
	if !errors.Is(err, refused) || calls != 3 {
		t.Errorf("waitForRelease = %v after %d checks, want %v at the third", err, calls, refused)
	}
}
