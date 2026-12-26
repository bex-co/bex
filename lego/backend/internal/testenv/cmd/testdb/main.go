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

// Command testdb gives each backend test binary a Postgres database of its
// own, so the packages that need the test Postgres can run side by side
// (w22/m1209). Packages TRUNCATE shared tables, sweep, take advisory locks and
// LISTEN; in databases of their own they never see each other's rows.
//
//	testdb --template                # build the migrated template from BEX_TEST_DB_URI
//	go test -p 4 -exec testdb ./...  # each test binary runs on a clone of it
//
// As go test's -exec program it creates a database from the template, points
// BEX_TEST_DB_URI at it, runs the test binary with its arguments, passes on
// INT, TERM, QUIT and HUP, drops the database and exits as the binary did. A
// create that fails fails the package: it never falls back to the shared
// database. The template is migrated once, so a package's own store.Migrate
// finds nothing to do and a clone takes tens of milliseconds where migrating
// an empty database takes seconds. Without BEX_TEST_DB_URI it only runs the
// binary.
//
// BEX_TEST_DB_PARTS="api=4 store=4" runs those packages in that many parts at
// once, each a process with some of the tests and a database of its own. Their
// tests wait on the services far more than they compute, so on a busy machine
// the parts finish in a fraction of the time (w9-routine/172). The last part
// skips what the others run instead of naming its own, so a test the listing
// missed still runs, and the parts' output comes whole, one part after another.
//
// BEX_TEST_DB_TEMPLATE names another template; BEX_TEST_KEEP_DEPS_ON_FAIL=1
// keeps a failed package's database for inspection.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

const (
	uriEnv          = "BEX_TEST_DB_URI"
	templateEnv     = "BEX_TEST_DB_TEMPLATE"
	partsEnv        = "BEX_TEST_DB_PARTS"
	keepEnv         = "BEX_TEST_KEEP_DEPS_ON_FAIL"
	defaultTemplate = "bex_test_template"
	adminTimeout    = time.Minute
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: testdb --template | testdb <test binary> [args...]")
		return 2
	}
	uri, template := os.Getenv(uriEnv), os.Getenv(templateEnv)
	if template == "" {
		template = defaultTemplate
	}
	if args[0] == "--template" {
		if err := buildTemplate(uri, template, stderr); err != nil {
			fmt.Fprintf(stderr, "testdb: %v\n", err)
			return 1
		}
		return 0
	}
	// Caught from here on, so a signal that arrives before the binary starts
	// still reaches it and the clone is still dropped.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP)
	defer signal.Stop(signals)
	if uri == "" {
		return runBinary(args, os.Environ(), signals, os.Stdout, stderr)
	}
	parts, err := split(args, os.Getenv(partsEnv))
	if err != nil {
		fmt.Fprintf(stderr, "testdb: split %s into parts: %v\n", filepath.Base(args[0]), err)
		return 1
	}
	if len(parts) == 1 {
		return runOnClone(uri, template, args, os.Environ(), signals, os.Stdout, stderr)
	}
	return runParts(uri, template, parts, signals, os.Stdout, stderr)
}

// runOnClone runs the binary on a database of its own and drops it.
func runOnClone(uri, template string, args, env []string, signals <-chan os.Signal, stdout, stderr io.Writer) int {
	name := cloneName(args[0])
	cloneURI, err := withDatabase(uri, name)
	if err == nil {
		err = admin(uri, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", ident(name), ident(template)))
	}
	if err != nil {
		fmt.Fprintf(stderr, "testdb: create a database of its own for %s from template %s: %v"+
			" (build the template with `testdb --template`, which `bash scripts/backend-test-deps.sh up` runs)\n",
			filepath.Base(args[0]), template, err)
		return 1
	}
	code := runBinary(args, append(env, uriEnv+"="+cloneURI), signals, stdout, stderr)
	if code != 0 && os.Getenv(keepEnv) == "1" {
		fmt.Fprintf(stderr, "testdb: kept database %s for inspection (%s=1)\n", name, keepEnv)
		return code
	}
	if err := admin(uri, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", ident(name))); err != nil {
		fmt.Fprintf(stderr, "testdb: drop database %s: %v\n", name, err)
	}
	return code
}

// split is the command line of each part of the package args[0] tests, or args
// alone when parts does not name the package or args already pick its tests or
// ask for more than a pass or a failure (a profile, a listing, -v).
func split(args []string, parts string) ([][]string, error) {
	pkg, n := packageName(args[0]), 1
	for _, field := range strings.Fields(parts) {
		name, count, _ := strings.Cut(field, "=")
		c, err := strconv.Atoi(count)
		if err != nil || c < 1 {
			return nil, fmt.Errorf("%s: %q is not <package>=<parts>", partsEnv, field)
		}
		if name == pkg {
			n = c
		}
	}
	if n == 1 || slices.ContainsFunc(args[1:], func(arg string) bool { return !wholeRunFlag.MatchString(arg) }) {
		return [][]string{args}, nil
	}
	out, err := exec.Command(args[0], "-test.list=.").Output()
	if err != nil {
		return nil, fmt.Errorf("list its tests: %w", err)
	}
	tests := testName.FindAllString(string(out), -1)
	if n = min(n, len(tests)); n < 2 {
		return [][]string{args}, nil
	}
	named := make([][]string, n)
	for i, test := range tests {
		named[i%n] = append(named[i%n], test)
	}
	runs := make([][]string, n)
	for i := range n - 1 {
		runs[i] = append(slices.Clone(args), "-test.run="+anyOf(named[i]))
	}
	runs[n-1] = append(slices.Clone(args), "-test.skip="+anyOf(slices.Concat(named[:n-1]...)))
	return runs, nil
}

var (
	wholeRunFlag = regexp.MustCompile(`^-test\.(paniconexit0|(timeout|count|parallel)=.*)$`)
	testName     = regexp.MustCompile(`(?m)^(Test|Example|Fuzz)\w*$`)
)

func anyOf(tests []string) string { return "^(" + strings.Join(tests, "|") + ")$" }

// runParts runs every part at once, writes each one's output when it ends,
// and returns the status of the first that failed.
func runParts(uri, template string, parts [][]string, signals <-chan os.Signal, stdout, stderr io.Writer) int {
	dir, err := os.MkdirTemp("", "testdb-parts-")
	if err != nil {
		fmt.Fprintf(stderr, "testdb: %v\n", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	env := append(os.Environ(), testenv.PartDirEnv+"="+dir, fmt.Sprintf("%s=%d", testenv.PartsEnv, len(parts)))

	each := make([]chan os.Signal, len(parts))
	for i := range each {
		each[i] = make(chan os.Signal, cap(signals))
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case sig := <-signals:
				for _, part := range each {
					part <- sig
				}
			case <-done:
				return
			}
		}
	}()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		code int
	)
	for i, args := range parts {
		wg.Go(func() {
			var out bytes.Buffer
			got := runOnClone(uri, template, args, slices.Clone(env), each[i], &out, &out)
			mu.Lock()
			defer mu.Unlock()
			fmt.Fprintf(stdout, "testdb: %s, part %d of %d, exit status %d\n", packageName(args[0]), i+1, len(parts), got)
			_, _ = out.WriteTo(stdout)
			if code == 0 {
				code = got
			}
		})
	}
	wg.Wait()
	return code
}

// buildTemplate (re)creates template and migrates it. No session may connect
// to it afterwards: one would make every clone fail.
func buildTemplate(uri, template string, stderr io.Writer) error {
	if uri == "" {
		return fmt.Errorf("%s is not set", uriEnv)
	}
	start := time.Now()
	templateURI, err := withDatabase(uri, template)
	if err != nil {
		return err
	}
	for _, sql := range []string{
		fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", ident(template)),
		fmt.Sprintf("CREATE DATABASE %s", ident(template)),
	} {
		if err := admin(uri, sql); err != nil {
			return fmt.Errorf("%s: %w", sql, err)
		}
	}
	if err := store.Migrate(templateURI); err != nil {
		return fmt.Errorf("migrate template %s: %w", template, err)
	}
	if err := admin(uri, fmt.Sprintf("ALTER DATABASE %s WITH ALLOW_CONNECTIONS false", ident(template))); err != nil {
		return fmt.Errorf("close template %s to connections: %w", template, err)
	}
	fmt.Fprintf(stderr, "testdb: migrated template %s in %s\n", template, time.Since(start).Round(time.Millisecond))
	return nil
}

// runBinary runs args[0] with the rest as its arguments and env as its
// environment, passes it every signal that arrives on signals, and returns
// its exit status, 128 plus the signal's number when a signal ended it.
func runBinary(args, env []string, signals <-chan os.Signal, stdout, stderr io.Writer) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "testdb: %v\n", err)
		return 1
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case sig := <-signals:
				_ = cmd.Process.Signal(sig)
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		fmt.Fprintf(stderr, "testdb: %v\n", err)
		return 1
	}
	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return cmd.ProcessState.ExitCode()
}

// admin runs one statement on its own connection to the server uri names.
// CREATE and DROP DATABASE cannot run in a transaction, and no connection is
// held while the test binary runs.
func admin(uri, sql string) error {
	ctx, cancel := context.WithTimeout(context.Background(), adminTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

// packageName is the package a test binary is built from, as go test names it.
func packageName(binary string) string {
	return strings.TrimSuffix(strings.TrimSuffix(filepath.Base(binary), ".exe"), ".test")
}

var notIdent = regexp.MustCompile(`[^a-z0-9]+`)

// cloneName names a test binary's database after its package, so a kept or
// leaked one says whose it was, and makes it unique on the server.
func cloneName(binary string) string {
	pkg := strings.Trim(notIdent.ReplaceAllString(strings.ToLower(packageName(binary)), "_"), "_")
	if len(pkg) > 24 {
		pkg = pkg[:24]
	}
	suffix := make([]byte, 3)
	_, _ = rand.Read(suffix)
	return fmt.Sprintf("bex_test_%s_%d_%s", pkg, os.Getpid(), hex.EncodeToString(suffix))
}

// withDatabase is uri with its database replaced by name.
func withDatabase(uri, name string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", fmt.Errorf("%s is not a postgres:// URI", uriEnv)
	}
	u.Path, u.RawPath = "/"+name, ""
	return u.String(), nil
}

func ident(name string) string { return pgx.Identifier{name}.Sanitize() }
