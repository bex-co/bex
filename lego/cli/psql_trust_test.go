package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// While a public database serves CNPG's certificate, its external connection
// string pins sslmode=verify-full against the CNPG cluster's private CA (lego/backend/internal/postgres/service.go), so
// a stock client holds no trust root for it. These tests drive the real
// launcher binary against a stub bex-api and a stub `psql` that reports the
// trust material it was handed.
const (
	trustDatabaseID  = "dpg-d3k9q2s1f7v4h8n0m2ab"
	trustServerCAPEM = "-----BEGIN CERTIFICATE-----\nbex-cnpg-test-ca\n-----END CERTIFICATE-----\n"
	trustConnection  = "postgresql://u:p@db.example.test:5432/d?sslmode=verify-full"
)

// psqlTrustStub serves the two reads a `bex psql <id> -c …` makes: the database
// itself (for the client-side allow-list gate) and its connection info.
func psqlTrustStub(t *testing.T, connectionStatus int, connectionBody string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/postgres/" + trustDatabaseID:
			_, _ = fmt.Fprintf(w, `{"id":%q,"name":"qa-trust-db","ipAllowList":[{"cidrBlock":"0.0.0.0/0","description":"test"}]}`, trustDatabaseID)
		case "/v1/postgres/" + trustDatabaseID + "/connection-info":
			w.WriteHeader(connectionStatus)
			_, _ = w.Write([]byte(connectionBody))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func connectionInfoWithCA(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"password":                 "p",
		"externalConnectionString": trustConnection,
		"serverCaCertificate":      trustServerCAPEM,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// stubPSQL puts a `psql` on PATH that reports the trust root it inherited and
// records that it ran at all. It returns the directory to prepend to PATH and
// the path of the ran-marker.
func stubPSQL(t *testing.T) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stub psql is a POSIX shell script")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "psql-ran")
	script := "#!/bin/sh\n" +
		"touch " + marker + "\n" +
		`echo "PGSSLROOTCERT=${PGSSLROOTCERT:-unset}"` + "\n" +
		`echo "CONNINFO=$1"` + "\n" +
		`if [ -n "${PGSSLROOTCERT:-}" ] && [ -f "${PGSSLROOTCERT}" ]; then cat "${PGSSLROOTCERT}"; fi` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "psql"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir, marker
}

func runBexPSQL(t *testing.T, api *httptest.Server, stubDir, home string, extraEnv ...string) (string, error) {
	t.Helper()
	command := exec.Command(buildBex(), "psql", trustDatabaseID, "-c", "SELECT 1", "-o", "text")
	command.Env = append(withoutRenderEnv(os.Environ()),
		"HOME="+home,
		"PATH="+stubDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"BEX_HOST="+api.URL+"/v1/",
		"BEX_ACCESS_TOKEN=test-access-token",
		"BEX_NO_UPDATE_NOTIFIER=1",
	)
	command.Env = append(command.Env, extraEnv...)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.String(), err
}

// psqlReads is the environment variable name as the psql `bex psql` starts
// reads it, "unset" when it is absent. That psql inherits bex's own process
// environment, unlike the programs bex replaces itself with.
func psqlReads(t *testing.T, name string, extraEnv ...string) string {
	t.Helper()
	dir := t.TempDir()
	seen := filepath.Join(dir, "seen")
	script := "#!/bin/sh\necho \"${" + name + "-unset}\" > " + seen + "\n"
	if err := os.WriteFile(filepath.Join(dir, "psql"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	api := psqlTrustStub(t, http.StatusOK, connectionInfoWithCA(t))
	if output, err := runBexPSQL(t, api, dir, t.TempDir(), extraEnv...); err != nil {
		t.Fatalf("bex psql: %v\n%s", err, output)
	}
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(got))
}

// Without launcher-side provisioning this is the filed bug: psql is handed a
// verify-full URL and no CA, and fails before any SQL runs.
func TestBexPSQLProvisionsTheServerCAForTheChildProcess(t *testing.T) {
	api := psqlTrustStub(t, http.StatusOK, connectionInfoWithCA(t))
	stubDir, marker := stubPSQL(t)

	output, err := runBexPSQL(t, api, stubDir, t.TempDir())
	if err != nil {
		t.Fatalf("bex psql: %v\n%s", err, output)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("psql never ran: %v\n%s", err, output)
	}
	if !strings.Contains(output, "bex-cnpg-test-ca") {
		t.Fatalf("psql was not handed the database's server CA:\n%s", output)
	}

	// The temporary trust root is the launcher's own and must not survive it.
	path := ""
	for _, line := range strings.Split(output, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "PGSSLROOTCERT="); ok {
			path = rest
		}
	}
	if path == "" || path == "unset" {
		t.Fatalf("PGSSLROOTCERT was not reported by the child:\n%s", output)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temporary CA %q outlived the command: %v", path, err)
	}
}

// A user who already points PGSSLROOTCERT somewhere keeps that choice.
func TestBexPSQLKeepsAUserProvidedPGSSLROOTCERT(t *testing.T) {
	api := psqlTrustStub(t, http.StatusOK, connectionInfoWithCA(t))
	stubDir, _ := stubPSQL(t)

	home := t.TempDir()
	userCA := filepath.Join(home, "my-own-ca.crt")
	if err := os.WriteFile(userCA, []byte("-----BEGIN CERTIFICATE-----\nuser-chosen-ca\n-----END CERTIFICATE-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	output, err := runBexPSQL(t, api, stubDir, home, "PGSSLROOTCERT="+userCA)
	if err != nil {
		t.Fatalf("bex psql: %v\n%s", err, output)
	}
	if !strings.Contains(output, "PGSSLROOTCERT="+userCA) {
		t.Fatalf("the user's PGSSLROOTCERT was overridden:\n%s", output)
	}
	if !strings.Contains(output, "user-chosen-ca") || strings.Contains(output, "bex-cnpg-test-ca") {
		t.Fatalf("psql read the launcher's CA instead of the user's:\n%s", output)
	}
}

// When bex-api cannot serve the CA (503), the user must get a message that
// names the cause rather than psql's opaque certificate error.
func TestBexPSQLReportsAnUnavailableServerCA(t *testing.T) {
	api := psqlTrustStub(t, http.StatusServiceUnavailable,
		`{"error":"service unavailable: Postgres \"`+trustDatabaseID+`\" server CA is not provisioned yet; retry shortly",`+
			`"message":"service unavailable: Postgres \"`+trustDatabaseID+`\" server CA is not provisioned yet; retry shortly","id":"e-503"}`)
	stubDir, marker := stubPSQL(t)

	output, err := runBexPSQL(t, api, stubDir, t.TempDir())
	if err == nil {
		t.Fatalf("bex psql succeeded without a trust root:\n%s", output)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("psql was launched even though it could not possibly connect:\n%s", output)
	}
	for _, want := range []string{"server CA", "verify-full", trustDatabaseID} {
		if !strings.Contains(output, want) {
			t.Errorf("refusal does not mention %q:\n%s", want, output)
		}
	}
}

// A public database serving a publicly trusted certificate (w2/m245) returns
// Render's URL with no sslmode and no serverCaCertificate. The launcher must
// then provision nothing and hand psql the URL exactly as Render's CLI would,
// so libpq verifies against the system roots like any Render connection.
func TestBexPSQLProvisionsNothingForAPubliclyTrustedDatabase(t *testing.T) {
	const renderShaped = "postgresql://u:p@db.example.test/d"
	body, err := json.Marshal(map[string]string{"password": "p", "externalConnectionString": renderShaped})
	if err != nil {
		t.Fatal(err)
	}
	api := psqlTrustStub(t, http.StatusOK, string(body))
	stubDir, marker := stubPSQL(t)

	output, err := runBexPSQL(t, api, stubDir, t.TempDir())
	if err != nil {
		t.Fatalf("bex psql: %v\n%s", err, output)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("psql never ran: %v\n%s", err, output)
	}
	if !strings.Contains(output, "PGSSLROOTCERT=unset") {
		t.Fatalf("a trust root was provisioned for a publicly trusted database:\n%s", output)
	}
	if !strings.Contains(output, "CONNINFO="+renderShaped+"\n") {
		t.Fatalf("psql was not handed the Render-shaped URL verbatim:\n%s", output)
	}
}

type recordedChild struct {
	ran       bool
	rootCert  string
	caMode    string
	caContent string
	args      []string
}

type namedPostgresFixture struct {
	server *httptest.Server

	mu            sync.Mutex
	ownerLookups  []string
	postgresCalls int
	connInfoCalls int
	sentOwners    []string
	totalRequests int

	connInfoStatus int
	connInfoBody   string
}

const (
	namedWorkspaceID       = "tea-aaaaaaaaaaaaaaaaaaaa"
	otherWorkspaceID       = "tea-bbbbbbbbbbbbbbbbbbbb"
	namedDatabaseID        = "dpg-cccccccccccccccccccc"
	namedDatabaseReplicaID = "dpg-cccccccccccccccccccc-a"
	missingDatabaseID      = "dpg-00000000000000000000"
	namedDatabaseName      = "db-name"
	namedConnString        = "postgresql://u:p@db.example.test:5432/d?sslmode=verify-full"
	namedPublicConnString  = "postgresql://u:p@db.example.test/d"
	namedServerCA          = "-----BEGIN CERTIFICATE-----\nfixture-ca-data\n-----END CERTIFICATE-----\n"
)

func newNamedPostgresFixture(t *testing.T) *namedPostgresFixture {
	t.Helper()
	f := &namedPostgresFixture{
		connInfoStatus: http.StatusOK,
		connInfoBody:   mustMarshalJSON(t, map[string]string{"externalConnectionString": namedConnString, "serverCaCertificate": namedServerCA}),
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.totalRequests++
		connStatus := f.connInfoStatus
		connBody := f.connInfoBody
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/owners":
			name := r.URL.Query().Get("name")
			f.mu.Lock()
			f.ownerLookups = append(f.ownerLookups, name)
			f.mu.Unlock()
			switch name {
			case "sample":
				_, _ = fmt.Fprintf(w, `[{"cursor":"end","owner":{"id":%q,"name":"Sample","type":"team"}}]`, namedWorkspaceID)
			case "duplicate":
				_, _ = fmt.Fprintf(w, `[{"cursor":"a","owner":{"id":%q,"name":"Duplicate","type":"team"}},{"cursor":"b","owner":{"id":%q,"name":"Duplicate","type":"team"}}]`, namedWorkspaceID, otherWorkspaceID)
			default:
				_, _ = io.WriteString(w, `[]`)
			}
		case "/v1/postgres":
			owner := r.URL.Query().Get("ownerId")
			f.mu.Lock()
			f.postgresCalls++
			if owner != "" {
				f.sentOwners = append(f.sentOwners, owner)
			}
			f.mu.Unlock()
			if owner != namedWorkspaceID {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"message":"forbidden"}`)
				return
			}
			if r.URL.Query().Get("name") == namedDatabaseName {
				_, _ = fmt.Fprintf(w, `[{"cursor":%q,"postgres":{"id":%q,"name":%q,"ipAllowList":[],"owner":{"id":%q,"name":"Sample","type":"team"},"plan":"free","region":"frankfurt","version":"16","status":"available"}}]`,
					namedDatabaseID, namedDatabaseID, namedDatabaseName, namedWorkspaceID)
				return
			}
			_, _ = io.WriteString(w, `[]`)
		case "/v1/postgres/" + namedDatabaseID, "/v1/postgres/" + namedDatabaseReplicaID:
			id := strings.TrimPrefix(r.URL.Path, "/v1/postgres/")
			f.mu.Lock()
			f.postgresCalls++
			f.mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"id":%q,"name":%q,"ipAllowList":[],"owner":{"id":%q,"name":"Sample","type":"team"},"plan":"free","region":"frankfurt","version":"16","status":"available"}`,
				id, namedDatabaseName, namedWorkspaceID)
		case "/v1/postgres/" + namedDatabaseID + "/connection-info", "/v1/postgres/" + namedDatabaseReplicaID + "/connection-info":
			f.mu.Lock()
			f.connInfoCalls++
			f.mu.Unlock()
			w.WriteHeader(connStatus)
			_, _ = io.WriteString(w, connBody)
		case "/v1/postgres/" + missingDatabaseID, "/v1/postgres/" + missingDatabaseID + "/connection-info":
			f.mu.Lock()
			f.postgresCalls++
			f.mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"not found"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *namedPostgresFixture) reset(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ownerLookups = nil
	f.postgresCalls = 0
	f.connInfoCalls = 0
	f.sentOwners = nil
	f.totalRequests = 0
	f.connInfoStatus = status
	f.connInfoBody = body
}

func (f *namedPostgresFixture) snapshot() (owners []string, sentOwners []string, pgCalls, connCalls, total int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ownerLookups...),
		append([]string(nil), f.sentOwners...),
		f.postgresCalls,
		f.connInfoCalls,
		f.totalRequests
}

func mustMarshalJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// stubPostgresClients puts recording `psql` and `pgcli` shims on PATH. Each
// writes the inherited PGSSLROOTCERT path, file mode, CA bytes, and NUL-delimited
// argv into BEX_TEST_RECORD_DIR, then exits with BEX_TEST_CHILD_EXIT (default 0).
func stubPostgresClients(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("recording psql/pgcli shims are POSIX shell scripts")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
set -eu
rec="${BEX_TEST_RECORD_DIR:?}"
printf '%s' "${PGSSLROOTCERT:-}" > "$rec/rootcert"
if [ -n "${PGSSLROOTCERT:-}" ] && [ -f "${PGSSLROOTCERT}" ]; then
  (stat -c '%a' "${PGSSLROOTCERT}" 2>/dev/null || stat -f '%Lp' "${PGSSLROOTCERT}") > "$rec/mode"
  cp "${PGSSLROOTCERT}" "$rec/ca"
fi
: > "$rec/args"
for arg in "$@"; do
  printf '%s\0' "$arg" >> "$rec/args"
done
touch "$rec/done"
if [ -n "${BEX_TEST_CHILD_STDERR:-}" ]; then
  printf '%s\n' "${BEX_TEST_CHILD_STDERR}" >&2
fi
exit "${BEX_TEST_CHILD_EXIT:-0}"
`
	for _, tool := range []string{"psql", "pgcli"} {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readRecordedChild(t *testing.T, recDir string) recordedChild {
	t.Helper()
	var rec recordedChild
	if _, err := os.Stat(filepath.Join(recDir, "done")); err != nil {
		return rec
	}
	rec.ran = true
	if b, err := os.ReadFile(filepath.Join(recDir, "rootcert")); err == nil {
		rec.rootCert = string(b)
	}
	if b, err := os.ReadFile(filepath.Join(recDir, "mode")); err == nil {
		rec.caMode = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(recDir, "ca")); err == nil {
		rec.caContent = string(b)
	}
	if b, err := os.ReadFile(filepath.Join(recDir, "args")); err == nil && len(b) > 0 {
		for _, part := range bytes.Split(bytes.TrimSuffix(b, []byte{0}), []byte{0}) {
			rec.args = append(rec.args, string(part))
		}
	}
	return rec
}

func isolatedPostgresEnv(api *httptest.Server, stubDir, home, tmpDir, recDir string, extra ...string) []string {
	var env []string
	for _, item := range withoutRenderEnv(os.Environ()) {
		name, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(name, "BEX_") || strings.HasPrefix(name, "PG") {
			continue
		}
		switch strings.ToUpper(name) {
		case "HOME", "PATH", "TMPDIR", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
			continue
		}
		env = append(env, item)
	}
	env = append(env,
		"HOME="+home,
		"TMPDIR="+tmpDir,
		"PATH="+stubDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"BEX_HOST="+api.URL+"/v1/",
		"BEX_ACCESS_TOKEN=test-access-token",
		"BEX_NO_UPDATE_NOTIFIER=1",
		"BEX_CLI_DISABLE_ANALYTICS=1",
		// Disable upstream's external https://api.ipify.org probe deterministically
		// without affecting the loopback http:// fixture API.
		"HTTPS_PROXY=http://127.0.0.1:1",
		"NO_PROXY=127.0.0.1,localhost",
		"BEX_TEST_RECORD_DIR="+recDir,
	)
	return append(env, extra...)
}

func assertNoLeakedTempCA(t *testing.T, tmpDir, recordedPath string) {
	t.Helper()
	if recordedPath != "" {
		if _, err := os.Stat(recordedPath); !os.IsNotExist(err) {
			t.Errorf("temporary CA %q outlived the command: %v", recordedPath, err)
		}
	}
	leftovers, err := filepath.Glob(filepath.Join(tmpDir, "bex-postgres-ca-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Errorf("leaked temporary CA files in %s: %v", tmpDir, leftovers)
	}
}

func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	t.Fatalf("unexpected exec error: %v", err)
	return -1
}

func runPostgresNonTTY(t *testing.T, env []string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, buildBex(), args...)
	command.Env = env
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	code := exitCodeOf(t, command.Run())
	return code, stdout.String(), stderr.String()
}

// runPostgresPTY runs an interactive session (such as `pgcli`) inside a bounded
// pseudo-terminal, wide enough that messages do not wrap. Once quitWhen (nil is
// never) accepts the output so far, it quits Bubble Tea's error screen.
func runPostgresPTY(t *testing.T, env []string, quitWhen func(output string) bool, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, buildBex(), args...)
	// tmux-256color is an interactive color terminal that skips termenv's
	// 5-second OSC 11 background-color probe timeout on an unattended PTY.
	command.Env = append(env, "TERM=tmux-256color")

	ptmx, err := pty.StartWithSize(command, &pty.Winsize{Rows: 24, Cols: 400})
	if err != nil {
		t.Fatalf("start PTY for %v: %v", args, err)
	}
	defer func() { _ = ptmx.Close() }()

	var captured lockedBuffer
	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(&captured, ptmx)
		close(drained)
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- command.Wait()
	}()

	if quitWhen != nil {
		go func() {
			ticker := time.NewTicker(25 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if quitWhen(captured.String()) {
						// Give Bubble Tea a moment to render the error view, then quit.
						time.Sleep(150 * time.Millisecond)
						_, _ = ptmx.Write([]byte("q"))
						time.Sleep(150 * time.Millisecond)
						_, _ = ptmx.Write([]byte{3}) // Ctrl-C fallback
						return
					}
				}
			}
		}()
	}

	var runErr error
	select {
	case runErr = <-waitDone:
	case <-ctx.Done():
		t.Fatalf("PTY command %v timed out; output:\n%s", args, captured.String())
	}
	_ = ptmx.Close()
	select {
	case <-drained:
	case <-time.After(5 * time.Second):
		t.Fatalf("PTY output for %v did not drain", args)
	}
	return exitCodeOf(t, runErr), strings.ReplaceAll(captured.String(), "\r\n", "\n")
}

// lockedBuffer is a buffer one goroutine fills while another reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestBexPostgresNamedWorkspaceTrust covers w8-routine/466: resolving a named
// BEX_WORKSPACE once before CA preparation for both `psql` and `pgcli`, without
// leaking the raw workspace name as ownerId or stranding temporary CA files.
func TestBexPostgresNamedWorkspaceTrust(t *testing.T) {
	stubDir := stubPostgresClients(t)
	fixture := newNamedPostgresFixture(t)
	defaultBody := mustMarshalJSON(t, map[string]string{
		"externalConnectionString": namedConnString,
		"serverCaCertificate":      namedServerCA,
	})
	publicBody := mustMarshalJSON(t, map[string]string{
		"externalConnectionString": namedPublicConnString,
	})
	unavailableBody := `{"error":"service unavailable: Postgres \"` + namedDatabaseID + `\" server CA is not provisioned yet; retry shortly",` +
		`"message":"service unavailable: Postgres \"` + namedDatabaseID + `\" server CA is not provisioned yet; retry shortly","id":"e-503"}`

	assertNoRawOwners := func(t *testing.T, sent []string) {
		t.Helper()
		for _, owner := range sent {
			if owner != namedWorkspaceID {
				t.Errorf("API received raw/unexpected ownerId %q (sent=%v)", owner, sent)
			}
		}
	}
	assertProvisioned := func(t *testing.T, rec recordedChild, wantArgs []string) {
		t.Helper()
		if !rec.ran {
			t.Fatal("database client never ran")
		}
		if rec.rootCert == "" {
			t.Fatal("child received no PGSSLROOTCERT")
		}
		if rec.caMode != "600" {
			t.Errorf("CA file mode = %q, want 600", rec.caMode)
		}
		if rec.caContent != namedServerCA {
			t.Errorf("CA content = %q, want %q", rec.caContent, namedServerCA)
		}
		if !slices.Equal(rec.args, wantArgs) {
			t.Errorf("child args = %q, want %q", rec.args, wantArgs)
		}
	}

	t.Run("psql named workspace and database succeeds and cleans up", func(t *testing.T) {
		fixture.reset(http.StatusOK, defaultBody)
		tmpDir, recDir := t.TempDir(), t.TempDir()
		env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=sample")

		code, _, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
		if code != 0 {
			t.Fatalf("bex psql exited %d: %s", code, stderr)
		}
		rec := readRecordedChild(t, recDir)
		assertProvisioned(t, rec, []string{namedConnString, "-c", "select 1", "--csv", "-q"})
		assertNoLeakedTempCA(t, tmpDir, rec.rootCert)

		owners, sent, _, _, _ := fixture.snapshot()
		if !slices.Equal(owners, []string{"sample"}) {
			t.Errorf("owner lookups = %v, want [sample]", owners)
		}
		assertNoRawOwners(t, sent)
	})

	t.Run("psql child error still receives CA and cleans up temp file", func(t *testing.T) {
		fixture.reset(http.StatusOK, defaultBody)
		tmpDir, recDir := t.TempDir(), t.TempDir()
		env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir,
			"BEX_WORKSPACE=sample", "BEX_TEST_CHILD_EXIT=3", "BEX_TEST_CHILD_STDERR=fixture child failure")

		code, stdout, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "exit status 3: fixture child failure") {
			t.Fatalf("bex psql = (%d, %q, %q), want exit 1 with child failure", code, stdout, stderr)
		}
		rec := readRecordedChild(t, recDir)
		assertProvisioned(t, rec, []string{namedConnString, "-c", "select 1", "--csv", "-q"})
		assertNoLeakedTempCA(t, tmpDir, rec.rootCert)

		owners, sent, _, _, _ := fixture.snapshot()
		if !slices.Equal(owners, []string{"sample"}) {
			t.Errorf("owner lookups = %v, want [sample]", owners)
		}
		assertNoRawOwners(t, sent)
	})

	t.Run("pgcli named workspace and database in PTY succeeds and cleans up", func(t *testing.T) {
		fixture.reset(http.StatusOK, defaultBody)
		tmpDir, recDir := t.TempDir(), t.TempDir()
		env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=sample")

		code, out := runPostgresPTY(t, env, nil, "pgcli", namedDatabaseName, "-o", "interactive", "--", "--csv", "-q")
		if code != 0 {
			t.Fatalf("bex pgcli exited %d:\n%s", code, out)
		}
		rec := readRecordedChild(t, recDir)
		assertProvisioned(t, rec, []string{namedConnString, "--csv", "-q"})
		assertNoLeakedTempCA(t, tmpDir, rec.rootCert)

		owners, sent, _, _, _ := fixture.snapshot()
		if !slices.Equal(owners, []string{"sample"}) {
			t.Errorf("owner lookups = %v, want [sample]", owners)
		}
		assertNoRawOwners(t, sent)
	})

	t.Run("pgcli child error in PTY receives CA and cleans up temp file on exit", func(t *testing.T) {
		fixture.reset(http.StatusOK, defaultBody)
		tmpDir, recDir := t.TempDir(), t.TempDir()
		env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir,
			"BEX_WORKSPACE=sample", "BEX_TEST_CHILD_EXIT=3", "BEX_TEST_CHILD_STDERR=fixture pgcli error")

		childRan := func(string) bool { return readRecordedChild(t, recDir).ran }
		_, _ = runPostgresPTY(t, env, childRan, "pgcli", namedDatabaseName, "-o", "interactive", "--", "--csv", "-q")
		rec := readRecordedChild(t, recDir)
		assertProvisioned(t, rec, []string{namedConnString, "--csv", "-q"})
		assertNoLeakedTempCA(t, tmpDir, rec.rootCert)

		owners, sent, _, _, _ := fixture.snapshot()
		if !slices.Equal(owners, []string{"sample"}) {
			t.Errorf("owner lookups = %v, want [sample]", owners)
		}
		assertNoRawOwners(t, sent)
	})

	t.Run("stale and duplicate workspace names refuse both session tools before postgres calls", func(t *testing.T) {
		for _, ws := range []struct {
			name    string
			wantErr string
		}{
			{"stale", `no workspace named "stale"`},
			{"duplicate", `several workspaces are named "duplicate"`},
		} {
			for _, tool := range []string{"psql", "pgcli"} {
				t.Run(ws.name+"_"+tool, func(t *testing.T) {
					fixture.reset(http.StatusOK, defaultBody)
					tmpDir, recDir := t.TempDir(), t.TempDir()
					env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE="+ws.name)

					var code int
					var out string
					if tool == "psql" {
						var stdout, stderr string
						code, stdout, stderr = runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
						if stdout != "" {
							t.Errorf("unexpected stdout: %q", stdout)
						}
						out = stderr
					} else {
						code, out = runPostgresPTY(t, env, nil, "pgcli", namedDatabaseName, "-o", "interactive", "--", "--csv", "-q")
					}
					if code != 1 || !strings.Contains(out, ws.wantErr) {
						t.Fatalf("%s with %s = (%d, %q), want exit 1 containing %q", tool, ws.name, code, out, ws.wantErr)
					}
					if readRecordedChild(t, recDir).ran {
						t.Fatalf("%s child unexpectedly ran", tool)
					}
					assertNoLeakedTempCA(t, tmpDir, "")
					owners, sent, pgCalls, connCalls, _ := fixture.snapshot()
					if !slices.Equal(owners, []string{ws.name}) {
						t.Errorf("owner lookups = %v, want [%s]", owners, ws.name)
					}
					if len(sent) != 0 || pgCalls != 0 || connCalls != 0 {
						t.Errorf("unexpected postgres traffic: sent=%v pgCalls=%d connCalls=%d", sent, pgCalls, connCalls)
					}
				})
			}
		}
	})

	t.Run("direct ID recovery succeeds under stale or duplicate workspace and never leaks raw owner", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			workspace string
			tool      string
			dbID      string
		}{
			{"psql stale primary", "stale", "psql", namedDatabaseID},
			{"psql duplicate replica", "duplicate", "psql", namedDatabaseReplicaID},
			{"pgcli stale primary", "stale", "pgcli", namedDatabaseID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fixture.reset(http.StatusOK, defaultBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE="+tc.workspace)

				if tc.tool == "psql" {
					code, _, stderr := runPostgresNonTTY(t, env, "psql", tc.dbID, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex psql %s exited %d: %s", tc.dbID, code, stderr)
					}
					rec := readRecordedChild(t, recDir)
					assertProvisioned(t, rec, []string{namedConnString, "-c", "select 1", "--csv", "-q"})
					assertNoLeakedTempCA(t, tmpDir, rec.rootCert)
				} else {
					code, out := runPostgresPTY(t, env, nil, "pgcli", tc.dbID, "-o", "interactive", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex pgcli %s exited %d:\n%s", tc.dbID, code, out)
					}
					rec := readRecordedChild(t, recDir)
					assertProvisioned(t, rec, []string{namedConnString, "--csv", "-q"})
					assertNoLeakedTempCA(t, tmpDir, rec.rootCert)
				}
				owners, sent, _, _, _ := fixture.snapshot()
				if !slices.Equal(owners, []string{tc.workspace}) {
					t.Errorf("owner lookups = %v, want [%s]", owners, tc.workspace)
				}
				if len(sent) != 0 {
					t.Errorf("direct ID sent ownerId query: %v", sent)
				}
			})
		}

		// Missing direct ID with stale workspace must bar the fallback list search.
		fixture.reset(http.StatusOK, defaultBody)
		tmpDir, recDir := t.TempDir(), t.TempDir()
		env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=stale")
		code, _, stderr := runPostgresNonTTY(t, env, "psql", missingDatabaseID, "-c", "select 1", "-o", "json")
		if code != 1 || !strings.Contains(stderr, `no workspace named "stale"`) {
			t.Fatalf("missing direct ID = (%d, %q), want unknown-workspace refusal", code, stderr)
		}
		if readRecordedChild(t, recDir).ran {
			t.Fatal("psql unexpectedly ran for missing direct ID")
		}
		assertNoLeakedTempCA(t, tmpDir, "")
		_, sent, _, _, _ := fixture.snapshot()
		if len(sent) != 0 {
			t.Errorf("missing direct ID leaked ownerId to API: %v", sent)
		}
	})

	t.Run("503 connection-info produces actionable refusal for named workspace on both tools", func(t *testing.T) {
		for _, tool := range []string{"psql", "pgcli"} {
			t.Run(tool, func(t *testing.T) {
				fixture.reset(http.StatusServiceUnavailable, unavailableBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=sample")

				var code int
				var out string
				if tool == "psql" {
					var stdout, stderr string
					code, stdout, stderr = runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json")
					if stdout != "" {
						t.Errorf("unexpected stdout: %q", stdout)
					}
					out = stderr
				} else {
					code, out = runPostgresPTY(t, env, nil, "pgcli", namedDatabaseName, "-o", "interactive")
				}
				if code != 1 {
					t.Fatalf("%s exited %d, want 1:\n%s", tool, code, out)
				}
				for _, want := range []string{tool, namedDatabaseName, "server CA", "verify-full"} {
					if !strings.Contains(out, want) {
						t.Errorf("%s 503 refusal missing %q:\n%s", tool, want, out)
					}
				}
				if readRecordedChild(t, recDir).ran {
					t.Fatalf("%s child unexpectedly ran despite 503 CA refusal", tool)
				}
				assertNoLeakedTempCA(t, tmpDir, "")
				owners, sent, _, connCalls, _ := fixture.snapshot()
				if !slices.Equal(owners, []string{"sample"}) || connCalls != 1 {
					t.Errorf("owners=%v connCalls=%d, want [sample] and 1", owners, connCalls)
				}
				assertNoRawOwners(t, sent)
			})
		}
	})

	t.Run("explicit trust overrides win without provisioning a temporary CA", func(t *testing.T) {
		for _, tool := range []string{"psql", "pgcli"} {
			t.Run("PGSSLROOTCERT env_"+tool, func(t *testing.T) {
				fixture.reset(http.StatusOK, defaultBody)
				home, tmpDir, recDir := t.TempDir(), t.TempDir(), t.TempDir()
				userCA := filepath.Join(home, "custom-ca.crt")
				const userPEM = "-----BEGIN CERTIFICATE-----\nuser-ca\n-----END CERTIFICATE-----\n"
				if err := os.WriteFile(userCA, []byte(userPEM), 0o600); err != nil {
					t.Fatal(err)
				}
				env := isolatedPostgresEnv(fixture.server, stubDir, home, tmpDir, recDir,
					"BEX_WORKSPACE=sample", "PGSSLROOTCERT="+userCA)

				if tool == "psql" {
					code, _, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex psql exited %d: %s", code, stderr)
					}
				} else {
					code, out := runPostgresPTY(t, env, nil, "pgcli", namedDatabaseName, "-o", "interactive", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex pgcli exited %d:\n%s", code, out)
					}
				}
				rec := readRecordedChild(t, recDir)
				if !rec.ran || rec.rootCert != userCA || rec.caContent != userPEM {
					t.Fatalf("%s explicit PGSSLROOTCERT was not preserved: %+v", tool, rec)
				}
				assertNoLeakedTempCA(t, tmpDir, "")
				owners, sent, _, connCalls, _ := fixture.snapshot()
				if !slices.Equal(owners, []string{"sample"}) || connCalls != 1 {
					t.Errorf("owners=%v connCalls=%d, want [sample] and 1 (upstream only)", owners, connCalls)
				}
				assertNoRawOwners(t, sent)
			})
		}

		t.Run("existing user root.crt", func(t *testing.T) {
			fixture.reset(http.StatusOK, defaultBody)
			home, tmpDir, recDir := t.TempDir(), t.TempDir(), t.TempDir()
			if err := os.MkdirAll(filepath.Join(home, ".postgresql"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".postgresql", "root.crt"), []byte("user-root"), 0o600); err != nil {
				t.Fatal(err)
			}
			env := isolatedPostgresEnv(fixture.server, stubDir, home, tmpDir, recDir, "BEX_WORKSPACE=sample")

			code, _, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json")
			if code != 0 {
				t.Fatalf("bex psql exited %d: %s", code, stderr)
			}
			rec := readRecordedChild(t, recDir)
			if !rec.ran || rec.rootCert != "" {
				t.Fatalf("PGSSLROOTCERT was set despite ~/.postgresql/root.crt: %+v", rec)
			}
			assertNoLeakedTempCA(t, tmpDir, "")
			owners, sent, _, connCalls, _ := fixture.snapshot()
			if !slices.Equal(owners, []string{"sample"}) || connCalls != 1 {
				t.Errorf("owners=%v connCalls=%d, want [sample] and 1 (upstream only)", owners, connCalls)
			}
			assertNoRawOwners(t, sent)
		})
	})

	t.Run("publicly trusted database with no CA provisions nothing", func(t *testing.T) {
		for _, tool := range []string{"psql", "pgcli"} {
			t.Run(tool, func(t *testing.T) {
				fixture.reset(http.StatusOK, publicBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=sample")

				var wantArgs []string
				if tool == "psql" {
					code, _, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex psql exited %d: %s", code, stderr)
					}
					wantArgs = []string{namedPublicConnString, "-c", "select 1", "--csv", "-q"}
				} else {
					code, out := runPostgresPTY(t, env, nil, "pgcli", namedDatabaseName, "-o", "interactive", "--", "--csv", "-q")
					if code != 0 {
						t.Fatalf("bex pgcli exited %d:\n%s", code, out)
					}
					wantArgs = []string{namedPublicConnString, "--csv", "-q"}
				}
				rec := readRecordedChild(t, recDir)
				if !rec.ran || rec.rootCert != "" {
					t.Fatalf("%s unexpectedly provisioned PGSSLROOTCERT: %+v", tool, rec)
				}
				if !slices.Equal(rec.args, wantArgs) {
					t.Errorf("%s args = %q, want %q", tool, rec.args, wantArgs)
				}
				assertNoLeakedTempCA(t, tmpDir, "")
				owners, sent, _, _, _ := fixture.snapshot()
				if !slices.Equal(owners, []string{"sample"}) {
					t.Errorf("owners = %v, want [sample]", owners)
				}
				assertNoRawOwners(t, sent)
			})
		}
	})

	t.Run("mixed flags resolve workspace and provision CA", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			ptyMode  bool
			args     []string
			wantArgs []string
		}{
			{
				name:     "global output flag before psql",
				args:     []string{"-o", "json", "psql", "-c", "select 1", namedDatabaseName, "--", "--csv", "-q"},
				wantArgs: []string{namedConnString, "-c", "select 1", "--csv", "-q"},
			},
			{
				name:     "inline command and confirm before selector",
				args:     []string{"--confirm", "-o", "json", "psql", "--command=select 1", namedDatabaseName, "--", "--csv", "-q"},
				wantArgs: []string{namedConnString, "-c", "select 1", "--csv", "-q"},
			},
			{
				name:     "literal --help in command value and passthrough",
				args:     []string{"psql", "-o", "json", "-c", "--help", namedDatabaseName, "--", "--help", "-q"},
				wantArgs: []string{namedConnString, "-c", "--help", "--help", "-q"},
			},
			{
				name:     "explicit --help=false",
				args:     []string{"psql", "--help=false", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q"},
				wantArgs: []string{namedConnString, "-c", "select 1", "--csv", "-q"},
			},
			{
				name:     "global flags before pgcli",
				ptyMode:  true,
				args:     []string{"-o", "interactive", "--confirm", "pgcli", namedDatabaseName, "--", "--csv", "-q"},
				wantArgs: []string{namedConnString, "--csv", "-q"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fixture.reset(http.StatusOK, defaultBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE=sample")

				if tc.ptyMode {
					code, out := runPostgresPTY(t, env, nil, tc.args...)
					if code != 0 {
						t.Fatalf("bex %v exited %d:\n%s", tc.args, code, out)
					}
				} else {
					code, _, stderr := runPostgresNonTTY(t, env, tc.args...)
					if code != 0 {
						t.Fatalf("bex %v exited %d: %s", tc.args, code, stderr)
					}
				}
				rec := readRecordedChild(t, recDir)
				assertProvisioned(t, rec, tc.wantArgs)
				assertNoLeakedTempCA(t, tmpDir, rec.rootCert)
				owners, sent, _, _, _ := fixture.snapshot()
				if !slices.Equal(owners, []string{"sample"}) {
					t.Errorf("owners = %v, want [sample]", owners)
				}
				assertNoRawOwners(t, sent)
			})
		}
	})

	t.Run("offline help makes zero API requests under valid or stale workspace", func(t *testing.T) {
		for _, ws := range []string{"sample", "stale"} {
			for _, args := range [][]string{
				{"psql", namedDatabaseName, "--help"},
				{"psql", "--help", namedDatabaseName},
				{"psql", namedDatabaseName, "-h"},
				{"pgcli", namedDatabaseName, "--help"},
				{"pgcli", namedDatabaseName, "-h"},
				{"help", "psql"},
				{"help", "pgcli"},
			} {
				fixture.reset(http.StatusServiceUnavailable, unavailableBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, "BEX_WORKSPACE="+ws)

				code, stdout, stderr := runPostgresNonTTY(t, env, args...)
				if code != 0 || stderr != "" || !strings.Contains(stdout, "[postgresID|postgresName]") {
					t.Errorf("BEX_WORKSPACE=%s bex %v = (%d, %q, %q), want offline help", ws, args, code, stdout, stderr)
				}
				if readRecordedChild(t, recDir).ran {
					t.Errorf("BEX_WORKSPACE=%s bex %v unexpectedly ran child", ws, args)
				}
				assertNoLeakedTempCA(t, tmpDir, "")
				_, _, _, _, total := fixture.snapshot()
				if total != 0 {
					t.Errorf("BEX_WORKSPACE=%s bex %v made %d API requests, want 0", ws, args, total)
				}
			}
		}
	})

	t.Run("workspace ID and explicit RENDER_WORKSPACE semantics stay intact", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			extraEnv    []string
			wantCode    int
			wantRan     bool
			wantRawSent string
		}{
			{
				name:     "BEX_WORKSPACE ID skips owner lookup",
				extraEnv: []string{"BEX_WORKSPACE=" + namedWorkspaceID},
				wantCode: 0,
				wantRan:  true,
			},
			{
				name:     "explicit RENDER_WORKSPACE ID wins over stale BEX_WORKSPACE",
				extraEnv: []string{"BEX_WORKSPACE=stale", "RENDER_WORKSPACE=" + namedWorkspaceID},
				wantCode: 0,
				wantRan:  true,
			},
			{
				name:        "explicit RENDER_WORKSPACE name stays untouched escape hatch",
				extraEnv:    []string{"BEX_WORKSPACE=sample", "RENDER_WORKSPACE=raw-override"},
				wantCode:    1,
				wantRan:     false,
				wantRawSent: "raw-override",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fixture.reset(http.StatusOK, defaultBody)
				tmpDir, recDir := t.TempDir(), t.TempDir()
				env := isolatedPostgresEnv(fixture.server, stubDir, t.TempDir(), tmpDir, recDir, tc.extraEnv...)

				code, _, stderr := runPostgresNonTTY(t, env, "psql", namedDatabaseName, "-c", "select 1", "-o", "json", "--", "--csv", "-q")
				if code != tc.wantCode {
					t.Fatalf("bex psql exited %d, want %d: %s", code, tc.wantCode, stderr)
				}
				rec := readRecordedChild(t, recDir)
				if rec.ran != tc.wantRan {
					t.Fatalf("child ran = %v, want %v", rec.ran, tc.wantRan)
				}
				if tc.wantRan {
					assertProvisioned(t, rec, []string{namedConnString, "-c", "select 1", "--csv", "-q"})
				}
				assertNoLeakedTempCA(t, tmpDir, rec.rootCert)

				owners, sent, _, _, _ := fixture.snapshot()
				if len(owners) != 0 {
					t.Errorf("owner lookups = %v, want none", owners)
				}
				if tc.wantRawSent != "" {
					if !slices.Contains(sent, tc.wantRawSent) {
						t.Errorf("sent owners = %v, want untouched %q", sent, tc.wantRawSent)
					}
				} else {
					assertNoRawOwners(t, sent)
				}
			})
		}
	})
}
