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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// The test binary stands in for the binaries testdb runs: TESTDB_CHILD makes
// it report the database it was given to the file named by its argument (and
// then wait, or exit 3), and TESTDB_WRAPPER makes it testdb itself, so a
// signal can be sent to a wrapper process. TESTDB_SUITE makes it a package of
// tests testdb may split.
func TestMain(m *testing.M) {
	if os.Getenv("TESTDB_WRAPPER") == "1" {
		_ = os.Unsetenv("TESTDB_WRAPPER")
		os.Exit(run(os.Args[1:], os.Stderr))
	}
	if dir := os.Getenv("TESTDB_SUITE"); dir != "" {
		os.Exit(suite(dir, os.Args[1:]))
	}
	if mode := os.Getenv("TESTDB_CHILD"); mode != "" {
		if err := report(os.Args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(4)
		}
		switch mode {
		case "wait":
			time.Sleep(time.Hour)
		case "fail":
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// suite is a package of five tests that lists only four of them. A process of
// it writes the tests it was asked to run to a file in dir, and exits 3 when
// TESTDB_FAILS is one of them.
func suite(dir string, args []string) int {
	tests := []string{"TestA", "TestAB", "TestC", "ExampleD", "TestUnlisted"}
	run, skip := regexp.MustCompile(""), regexp.MustCompile("^$")
	for _, arg := range args {
		switch name, value, _ := strings.Cut(arg, "="); name {
		case "-test.list":
			fmt.Println("a line a package prints as it starts")
			fmt.Println(strings.Join(tests[:4], "\n") + "\nBenchmarkE")
			return 0
		case "-test.run":
			run = regexp.MustCompile(value)
		case "-test.skip":
			skip = regexp.MustCompile(value)
		}
	}
	r := suiteReport{Parts: os.Getenv(testenv.PartsEnv), PartDir: os.Getenv(testenv.PartDirEnv)}
	for _, test := range tests {
		if run.MatchString(test) && !skip.MatchString(test) {
			r.Ran = append(r.Ran, test)
		}
	}
	if err := report(filepath.Join(dir, "database-"+strconv.Itoa(os.Getpid()))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	b, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(dir, "ran-"+strconv.Itoa(os.Getpid())), b, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	for _, test := range r.Ran {
		fmt.Println("ran " + test)
		if test == os.Getenv("TESTDB_FAILS") {
			return 3
		}
	}
	return 0
}

type suiteReport struct {
	Ran     []string `json:"ran"`
	Parts   string   `json:"parts"`
	PartDir string   `json:"part_dir"`
}

type childReport struct {
	PID      int    `json:"pid"`
	URI      string `json:"uri"`
	Database string `json:"database"`
	Marker   bool   `json:"marker"` // the template's table is there
}

func report(path string) error {
	r := childReport{PID: os.Getpid(), URI: os.Getenv(uriEnv)}
	if r.URI != "" {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, r.URI)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close(ctx) }()
		if err := conn.QueryRow(ctx, `SELECT current_database(), to_regclass('public.testdb_marker') IS NOT NULL`).Scan(&r.Database, &r.Marker); err != nil {
			return err
		}
	}
	b, _ := json.Marshal(r)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path) // whole once it is there
}

func readReport(t *testing.T, path string) childReport {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the binary left no report: %v", err)
	}
	var r childReport
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// serverURI is a database on the test Postgres to run admin statements from.
func serverURI(t *testing.T) string {
	t.Helper()
	uri := os.Getenv(uriEnv)
	if uri == "" {
		testenv.Skip(t, uriEnv+" not set")
	}
	return uri
}

func databaseExists(t *testing.T, uri, name string) bool {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var exists bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

// smallTemplate makes a template holding one marker table, closed to
// connections as testdb --template leaves its own, and points testdb at it.
func smallTemplate(t *testing.T, uri string) string {
	t.Helper()
	name := fmt.Sprintf("testdb_tpl_%d", time.Now().UnixNano())
	if err := admin(uri, "CREATE DATABASE "+ident(name)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin(uri, "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)"); err != nil {
			t.Errorf("drop template: %v", err)
		}
	})
	tplURI, err := withDatabase(uri, name)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin(tplURI, "CREATE TABLE testdb_marker (id int)"); err != nil {
		t.Fatal(err)
	}
	if err := admin(uri, "ALTER DATABASE "+ident(name)+" WITH ALLOW_CONNECTIONS false"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(uriEnv, uri)
	t.Setenv(templateEnv, name)
	return name
}

// Two test binaries running at once each get a clone of the template of their
// own, neither the database testdb was given, and each is dropped when its
// binary exits.
func TestEachBinaryGetsADatabaseOfItsOwn(t *testing.T) {
	uri := serverURI(t)
	smallTemplate(t, uri)
	t.Setenv("TESTDB_CHILD", "report")
	dir := t.TempDir()
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() {
			codes[i] = run([]string{os.Args[0], filepath.Join(dir, fmt.Sprint(i))}, os.Stderr)
		})
	}
	wg.Wait()
	a, b := readReport(t, filepath.Join(dir, "0")), readReport(t, filepath.Join(dir, "1"))
	given := readURIDatabase(t, uri)
	for i, r := range []childReport{a, b} {
		if codes[i] != 0 {
			t.Errorf("binary %d: testdb exited %d, want 0", i, codes[i])
		}
		if r.Database == "" || r.Database == given || !strings.HasPrefix(r.Database, "bex_test_testdb_") {
			t.Errorf("binary %d ran on database %q, want a bex_test_testdb_… clone, not %q", i, r.Database, given)
		}
		if !r.Marker {
			t.Errorf("binary %d's database %s is not a clone of the template", i, r.Database)
		}
		if databaseExists(t, uri, r.Database) {
			t.Errorf("database %s outlived its binary", r.Database)
		}
	}
	if a.Database == b.Database {
		t.Errorf("both binaries ran on %s, want a database each", a.Database)
	}
}

func readURIDatabase(t *testing.T, uri string) string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var name string
	if err := conn.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// A create that fails fails the package with a message that says how to
// build the template, and the binary never runs on the shared database.
func TestAFailedCreateFailsWithoutRunningTheBinary(t *testing.T) {
	t.Setenv(uriEnv, serverURI(t))
	t.Setenv(templateEnv, "testdb_no_such_template")
	t.Setenv("TESTDB_CHILD", "report")
	out := filepath.Join(t.TempDir(), "report")
	var stderr bytes.Buffer
	if code := run([]string{os.Args[0], out}, &stderr); code == 0 {
		t.Fatal("testdb exited 0 without a database for the binary")
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the binary ran (report: %v), want it never started", err)
	}
	for _, want := range []string{"testdb_no_such_template", "does not exist", "testdb --template"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr %q does not say %q", stderr.String(), want)
		}
	}
}

// The binary's exit status is testdb's, and BEX_TEST_KEEP_DEPS_ON_FAIL=1 keeps
// a failed binary's database for inspection.
func TestAFailedBinaryFailsAndCanKeepItsDatabase(t *testing.T) {
	uri := serverURI(t)
	smallTemplate(t, uri)
	t.Setenv("TESTDB_CHILD", "fail")
	for _, keep := range []bool{false, true} {
		t.Run(fmt.Sprintf("keep=%v", keep), func(t *testing.T) {
			if keep {
				t.Setenv(keepEnv, "1")
			}
			out := filepath.Join(t.TempDir(), "report")
			var stderr bytes.Buffer
			if code := run([]string{os.Args[0], out}, &stderr); code != 3 {
				t.Errorf("testdb exited %d, want the binary's 3 (stderr %q)", code, stderr.String())
			}
			r := readReport(t, out)
			if kept := databaseExists(t, uri, r.Database); kept != keep {
				t.Errorf("database %s kept = %v, want %v", r.Database, kept, keep)
			}
			if keep {
				if !strings.Contains(stderr.String(), r.Database) {
					t.Errorf("stderr %q does not name the kept database %s", stderr.String(), r.Database)
				}
				if err := admin(uri, "DROP DATABASE "+ident(r.Database)+" WITH (FORCE)"); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// Without a test database testdb only runs the binary, with its status.
func TestWithoutADatabaseItOnlyRunsTheBinary(t *testing.T) {
	t.Setenv(uriEnv, "")
	t.Setenv("TESTDB_CHILD", "fail")
	out := filepath.Join(t.TempDir(), "report")
	if code := run([]string{os.Args[0], out}, os.Stderr); code != 3 {
		t.Errorf("testdb exited %d, want the binary's 3", code)
	}
	if r := readReport(t, out); r.URI != "" {
		t.Errorf("the binary was given %s=%q, want none", uriEnv, r.URI)
	}
}

// An interrupt or a termination sent to testdb stops the binary, and the
// database is still dropped.
func TestASignalStopsTheBinaryAndDropsItsDatabase(t *testing.T) {
	uri := serverURI(t)
	smallTemplate(t, uri)
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "report")
			wrapper := exec.Command(os.Args[0], os.Args[0], out)
			wrapper.Env = append(os.Environ(), "TESTDB_WRAPPER=1", "TESTDB_CHILD=wait")
			wrapper.Stderr = os.Stderr
			if err := wrapper.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- wrapper.Wait() }()
			for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(out); err == nil {
					break
				}
				if time.Now().After(deadline) {
					_ = wrapper.Process.Kill()
					t.Fatal("the binary never started")
				}
			}
			r := readReport(t, out)
			if err := wrapper.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-exited:
			case <-time.After(30 * time.Second):
				_ = wrapper.Process.Kill()
				_ = syscall.Kill(r.PID, syscall.SIGKILL)
				t.Fatalf("testdb did not exit after %v", sig)
			}
			if got, want := wrapper.ProcessState.ExitCode(), 128+int(sig); got != want {
				t.Errorf("testdb exited %d, want %d (the binary ended by %v)", got, want, sig)
			}
			if err := syscall.Kill(r.PID, 0); !errors.Is(err, syscall.ESRCH) {
				_ = syscall.Kill(r.PID, syscall.SIGKILL)
				t.Errorf("the binary (pid %d) is still running after testdb exited: %v", r.PID, err)
			}
			if databaseExists(t, uri, r.Database) {
				t.Errorf("database %s outlived its binary", r.Database)
			}
		})
	}
}

// --template migrates a database no session may connect to, and a second
// run replaces it.
func TestTemplateIsMigratedAndClosedToConnections(t *testing.T) {
	uri := serverURI(t)
	name := fmt.Sprintf("testdb_migrated_%d", time.Now().UnixNano())
	t.Setenv(uriEnv, uri)
	t.Setenv(templateEnv, name)
	t.Cleanup(func() { _ = admin(uri, "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)") })
	for range 2 {
		var stderr bytes.Buffer
		if code := run([]string{"--template"}, &stderr); code != 0 {
			t.Fatalf("testdb --template exited %d: %s", code, stderr.String())
		}
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var allowConn bool
	if err := conn.QueryRow(ctx, `SELECT datallowconn FROM pg_database WHERE datname = $1`, name).Scan(&allowConn); err != nil {
		t.Fatal(err)
	}
	if allowConn {
		t.Errorf("template %s accepts connections", name)
	}
	// A clone of it holds every migration.
	clone := fmt.Sprintf("testdb_check_%d", time.Now().UnixNano())
	if err := admin(uri, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", ident(clone), ident(name))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin(uri, "DROP DATABASE IF EXISTS "+ident(clone)+" WITH (FORCE)") })
	cloneURI, _ := withDatabase(uri, clone)
	cc, err := pgx.Connect(ctx, cloneURI)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Close(ctx) }()
	var version int
	var dirty bool
	if err := cc.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}
	entries, err := filepath.Glob("../../../store/migrations/*.up.sql")
	if err != nil || len(entries) == 0 {
		t.Fatalf("list migrations: %v", err)
	}
	var latest int
	if _, err := fmt.Sscanf(filepath.Base(entries[len(entries)-1]), "%d_", &latest); err != nil {
		t.Fatal(err)
	}
	if version != latest || dirty {
		t.Errorf("template at migration %d (dirty %v), want %d", version, dirty, latest)
	}
}

// BEX_TEST_DB_PARTS runs a package it names in parts, each on a database of
// its own, and every test runs once, one the listing left out included. The
// parts share a directory that is gone afterwards.
func TestANamedPackageRunsInPartsAndEveryTestOnce(t *testing.T) {
	uri := serverURI(t)
	smallTemplate(t, uri)
	pkg := packageName(os.Args[0])
	for _, tc := range []struct {
		parts string
		want  [][]string
	}{
		{"", [][]string{{"TestA", "TestAB", "TestC", "ExampleD", "TestUnlisted"}}},
		{"another=3", [][]string{{"TestA", "TestAB", "TestC", "ExampleD", "TestUnlisted"}}},
		{"another=2 " + pkg + "=3", [][]string{{"TestA", "ExampleD"}, {"TestAB"}, {"TestC", "TestUnlisted"}}},
		{pkg + "=9", [][]string{{"TestA"}, {"TestAB"}, {"TestC"}, {"ExampleD", "TestUnlisted"}}},
	} {
		t.Run(tc.parts, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TESTDB_SUITE", dir)
			t.Setenv(partsEnv, tc.parts)
			if code := run([]string{os.Args[0], "-test.paniconexit0", "-test.timeout=1h0m0s", "-test.count=1"}, os.Stderr); code != 0 {
				t.Fatalf("testdb exited %d, want 0", code)
			}
			var got [][]string
			for _, path := range globbed(t, filepath.Join(dir, "ran-*")) {
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var r suiteReport
				if err := json.Unmarshal(b, &r); err != nil {
					t.Fatal(err)
				}
				got = append(got, r.Ran)
				if split := len(tc.want) > 1; split != (r.PartDir != "") || split && r.Parts != strconv.Itoa(len(tc.want)) {
					t.Errorf("a process was told it is one of %q parts in %q, want %d", r.Parts, r.PartDir, len(tc.want))
				}
				if _, err := os.Stat(r.PartDir); r.PartDir != "" && !errors.Is(err, os.ErrNotExist) {
					t.Errorf("the parts' directory outlived them: %v", err)
				}
			}
			slices.SortFunc(got, slices.Compare)
			slices.SortFunc(tc.want, slices.Compare)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("the processes ran %v, want %v", got, tc.want)
			}
			databases := map[string]bool{}
			for _, path := range globbed(t, filepath.Join(dir, "database-*")) {
				r := readReport(t, path)
				databases[r.Database] = true
				if databaseExists(t, uri, r.Database) {
					t.Errorf("database %s outlived its part", r.Database)
				}
			}
			if len(databases) != len(tc.want) {
				t.Errorf("%d parts ran on databases %v, want one each", len(tc.want), databases)
			}
		})
	}
}

func globbed(t *testing.T, pattern string) []string {
	t.Helper()
	paths, err := filepath.Glob(pattern)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no %s: %v", pattern, err)
	}
	return paths
}

// A part that fails fails the package with its status, whichever part it is,
// and the other parts still run to their end.
func TestAFailedPartFailsThePackage(t *testing.T) {
	smallTemplate(t, serverURI(t))
	t.Setenv(partsEnv, packageName(os.Args[0])+"=3")
	for _, test := range []string{"TestA", "TestAB", "TestUnlisted"} {
		dir := t.TempDir()
		t.Setenv("TESTDB_SUITE", dir)
		t.Setenv("TESTDB_FAILS", test)
		if code := run([]string{os.Args[0], "-test.count=1"}, os.Stderr); code != 3 {
			t.Errorf("testdb exited %d when %s failed, want its part's 3", code, test)
		}
		if ran := globbed(t, filepath.Join(dir, "ran-*")); len(ran) != 3 {
			t.Errorf("%d parts ran when %s failed, want 3", len(ran), test)
		}
	}
}

// A run that picks tests, or that asks for more than a pass or a failure, is
// never split, and a setting nobody can mean is refused.
func TestWhatIsNotSplit(t *testing.T) {
	t.Setenv("TESTDB_SUITE", t.TempDir())
	parts := packageName(os.Args[0]) + "=3"
	for _, flag := range []string{"-test.run=TestA", "-test.skip=TestA", "-test.list=.", "-test.v=true", "-test.coverprofile=c.out", "-test.fuzz=FuzzX", "report"} {
		runs, err := split([]string{os.Args[0], "-test.count=1", flag}, parts)
		if err != nil || len(runs) != 1 || !slices.Equal(runs[0], []string{os.Args[0], "-test.count=1", flag}) {
			t.Errorf("with %s: split into %v, %v; want the command as it was", flag, runs, err)
		}
	}
	for _, parts := range []string{"api", "api=", "api=0", "api=many"} {
		if runs, err := split([]string{os.Args[0]}, parts); err == nil {
			t.Errorf("%s=%q split into %v, want a refusal", partsEnv, parts, runs)
		}
	}
}

func TestCloneNamesAreUniqueIdentifiersThatNameThePackage(t *testing.T) {
	seen := map[string]bool{}
	for _, binary := range []string{"/tmp/go-build1/b001/agent-toolchain.test", `C:\b\store.test.exe`, "/x/" + strings.Repeat("Very-Long-Package_", 4) + ".test"} {
		name := cloneName(binary)
		if len(name) > 63 || seen[name] || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			t.Errorf("cloneName(%q) = %q, want a new lowercase identifier of at most 63 bytes", binary, name)
		}
		seen[name] = true
	}
	if name := cloneName("/b/agent-toolchain.test"); !strings.HasPrefix(name, fmt.Sprintf("bex_test_agent_toolchain_%d_", os.Getpid())) {
		t.Errorf("cloneName = %q, want it to name the package and the process", name)
	}
	if a, b := cloneName("/b/store.test"), cloneName("/b/store.test"); a == b {
		t.Errorf("two clones of one package are both named %q", a)
	}
}

func TestWithDatabaseKeepsTheRestOfTheURI(t *testing.T) {
	got, err := withDatabase("postgres://postgres:pw@127.0.0.1:5432/postgres?sslmode=disable", "bex_test_x")
	if want := "postgres://postgres:pw@127.0.0.1:5432/bex_test_x?sslmode=disable"; err != nil || got != want {
		t.Errorf("withDatabase = %q, %v; want %q", got, err, want)
	}
	if _, err := withDatabase("host=127.0.0.1 dbname=postgres", "x"); err == nil {
		t.Error("withDatabase accepted a keyword/value string it cannot rewrite")
	}
}
