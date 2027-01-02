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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// BEX_HOST can name a website, such as the dashboard, whose pages the pinned
// CLI took for answers: it crashed on a nil result, printed the page, or said
// that a restart was done (w8-routine/650).

const (
	pageText = "Sign in to continue"
	pageKey  = "bex_key_k3ysecret"
)

func writePage(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, "<!DOCTYPE html>\n<html><body>"+pageText+"</body></html>\n")
}

// website answers like the dashboard at /, whose every path redirects to a
// sign-in page, and like a site with no such page under /missing/.
func website(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/auth/login":
			writePage(w, http.StatusOK)
		case strings.HasPrefix(r.URL.Path, "/missing/"):
			writePage(w, http.StatusNotFound)
		default:
			http.Redirect(w, r, "/auth/login", http.StatusTemporaryRedirect)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// pageEnv is the environment of a bex that sends nothing but its command.
func pageEnv(home string, extra ...string) []string {
	return append(updateTestEnv(home), append([]string{
		"BEX_WORKSPACE=" + namedWorkspaceID, "BEX_NO_UPDATE_NOTIFIER=1", "BEX_CLI_DISABLE_ANALYTICS=1",
	}, extra...)...)
}

// wantPageRefusal runs bex and checks that it exits 1 with one line, which
// ends with want and holds neither the page nor the key.
func wantPageRefusal(t *testing.T, env []string, want string, args ...string) {
	t.Helper()
	command := exec.Command(buildBex(), args...)
	command.Env = env
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	code := exitCodeOf(t, command.Run())
	got := stderr.String()
	if code != 1 || stdout.Len() != 0 || strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, want+"\n") {
		t.Errorf("bex %s\nexit %d\nstdout %q\nstderr %s\nwant exit 1 and one line that ends:\n%s", strings.Join(args, " "), code, stdout.String(), got, want)
	}
	if strings.Contains(got, pageText) || strings.Contains(got, pageKey) {
		t.Errorf("bex %s printed the page or the key:\n%s", strings.Join(args, " "), got)
	}
}

func TestWebPageInPlaceOfTheAPIIsRefused(t *testing.T) {
	site := website(t)
	host := strings.TrimPrefix(site.URL, "http://")
	reason := host + " answered with a web page, not the bex API; set BEX_HOST to the API's address, such as https://api.bex.co/v1/"
	for _, command := range []string{
		"services list -o json",
		"services list -o yaml",
		"services list -o text",
		"deploys create " + valueServiceID + " --confirm -o json",
		"deploys create " + valueServiceID + " --confirm -o yaml",
		"deploys create " + valueServiceID + " --confirm -o text",
		"deploys cancel " + valueServiceID + " dep-aaaaaaaaaaaaaaaaaaaa --confirm -o json", // said it was canceled
		"restart " + valueServiceID + " --confirm -o json",                                 // said it was restarted
		"postgres list -o json",                                                            // printed an empty list
		"psql " + namedDatabaseID + " -c select -o text",
		"logs -r " + valueServiceID + " -o json",
		"logs -r " + valueServiceID + " --tail -o text", // a WebSocket, outside the launcher's transport
		"workspaces -o json",
		"agent list", // bex's own commands
		"s3 keys list",
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			for _, base := range []string{site.URL, site.URL + "/missing/"} {
				env := pageEnv(t.TempDir(), "BEX_HOST="+base, "BEX_API_KEY="+pageKey)
				wantPageRefusal(t, env, reason, strings.Fields(command)...)
			}
		})
	}
	t.Run("login", func(t *testing.T) {
		t.Parallel()
		wantPageRefusal(t, pageEnv(t.TempDir(), "BEX_HOST="+site.URL), reason, "login")
	})
	t.Run("logs --tail on a terminal", func(t *testing.T) {
		t.Parallel()
		env := pageEnv(t.TempDir(), "BEX_HOST="+site.URL, "BEX_API_KEY="+pageKey)
		code, output := runPostgresPTY(t, env, nil, "logs", "-r", valueServiceID, "--tail")
		if code != 1 || !strings.Contains(output, reason) || strings.Contains(output, pageText) {
			t.Errorf("exit %d:\n%s\nwant exit 1 and %s", code, output, reason)
		}
	})
}

// The advice names what the address came from: the variable the user set, or
// the stored login, which BEX_HOST replaces only at the next login.
func TestWebPageRefusalNamesWhereTheAddressCameFrom(t *testing.T) {
	site := website(t)
	reason := strings.TrimPrefix(site.URL, "http://") + " answered with a web page, not the bex API; set "
	const address = " to the API's address, such as https://api.bex.co/v1/"

	wantPageRefusal(t, pageEnv(t.TempDir(), "RENDER_HOST="+site.URL, "BEX_API_KEY="+pageKey),
		reason+"RENDER_HOST"+address, "services", "list", "-o", "json")

	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".bex"), 0o700); err != nil {
		t.Fatal(err)
	}
	stored := "version: 1\napi:\n  key: " + pageKey + "\n  host: " + site.URL + "/v1/\n"
	if err := os.WriteFile(filepath.Join(home, ".bex", "cli.yaml"), []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"services", "list", "-o", "json"}, {"logs", "-r", valueServiceID, "--tail", "-o", "text"}} {
		wantPageRefusal(t, pageEnv(home), reason+"BEX_HOST"+address+", and run `bex login`", args...)
	}
}
