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

// Each service's key stays with that service, against the built launcher: what
// bex itself sends, and what a program it starts is handed.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/cli/internal/desktop"
)

const (
	launchBexKey    = "bex_launch-key-id_launch-key-secret"
	launchRenderKey = "rnd_DUMMYdummyDUMMYdummy0000"
	launchStoredKey = "stored-bex-token"
)

// bearerStub answers the calls these tests make and records each as
// "<host> <bearer>".
type bearerStub struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newBearerStub(t *testing.T) *bearerStub {
	t.Helper()
	stub := &bearerStub{}
	stub.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.seen = append(stub.seen, r.Host+" "+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/agent-sessions/"+contractSession {
			_, _ = w.Write([]byte(sessionAnswer("working")))
			return
		}
		_, _ = w.Write([]byte(`[{"owner":{"id":"tea-bex","name":"Bex","email":"bex@example.test","type":"team"}}]`))
	}))
	t.Cleanup(stub.Close)
	return stub
}

// requests are the distinct "<host> <bearer>" pairs seen so far.
func (s *bearerStub) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Compact(slices.Sorted(slices.Values(s.seen)))
}

// homeWithLogin is a home directory with a stored bex login.
func homeWithLogin(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".bex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".bex", "cli.yaml"), []byte("version: 1\napi:\n  key: "+launchStoredKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// cliSettings are the RENDER_* and BEX_* items of an environment, sorted.
func cliSettings(environment []string) []string {
	var settings []string
	for _, item := range environment {
		if strings.HasPrefix(item, "RENDER_") || strings.HasPrefix(item, "BEX_") {
			settings = append(settings, item)
		}
	}
	slices.Sort(settings)
	return settings
}

// TestLaunchedProgramsGetTheUsersOwnEnvironment: the editor `bex edit` opens
// and the ssh `bex agent ssh` runs read the RENDER_* and BEX_* settings the
// user started bex with and no other, so a `render` run there uses the user's
// own Render account. A bex run there signs in as the outer one did.
func TestLaunchedProgramsGetTheUsersOwnEnvironment(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  func(apiURL string) []string
		want string // the credential every bex request carries
	}{
		{"a bex key", func(api string) []string {
			return []string{"BEX_HOST=" + api + "/v1/", "BEX_API_KEY=" + launchBexKey}
		}, launchBexKey},
		{"a Render key", func(api string) []string {
			return []string{"BEX_HOST=" + api + "/v1/", "RENDER_API_KEY=" + launchRenderKey}
		}, launchStoredKey},
		{"both keys", func(api string) []string {
			return []string{"BEX_HOST=" + api + "/v1/", "BEX_API_KEY=" + launchBexKey, "RENDER_API_KEY=" + launchRenderKey}
		}, launchBexKey},
		{"a Render key and bex's host in another spelling", func(api string) []string {
			return []string{"BEX_HOST=" + api + "/v1/", "RENDER_HOST=" + strings.Replace(api, "http://", "HTTP://", 1) + "/v1", "RENDER_API_KEY=" + launchRenderKey}
		}, launchStoredKey},
		{"a self-hosted bex named by RENDER_HOST", func(api string) []string {
			return []string{"RENDER_HOST=" + api + "/v1/", "BEX_API_KEY=" + launchBexKey}
		}, launchBexKey},
	} {
		for _, launch := range []struct {
			program string
			args    []string
		}{
			{desktop.LauncherName, []string{"edit", "."}},
			{"ssh", []string{"agent", "ssh", contractSession}},
		} {
			t.Run(launch.program+" with "+tc.name, func(t *testing.T) {
				t.Parallel()
				api := newBearerStub(t)
				dir := t.TempDir()
				seen, nested := filepath.Join(dir, "seen"), filepath.Join(dir, "nested")
				script := "#!/bin/sh\nenv > " + seen + "\n" + buildBex() + " workspaces -o json > " + nested + " 2>&1\n"
				if err := os.WriteFile(filepath.Join(dir, launch.program), []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
				environment := append(withoutRenderEnv(os.Environ()), "HOME="+homeWithLogin(t), "BEX_NO_UPDATE_NOTIFIER=1",
					"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
				environment = append(environment, tc.env(api.URL)...)

				// bex edit opens a GUI only from a terminal.
				runOnTerminal(t, environment, launch.args...)

				got, err := os.ReadFile(seen)
				if err != nil {
					t.Fatalf("%s never ran: %v", launch.program, err)
				}
				if got, want := cliSettings(strings.Split(string(got), "\n")), cliSettings(environment); !slices.Equal(got, want) {
					t.Errorf("%s read %q, want the user's %q", launch.program, got, want)
				}
				if output, err := os.ReadFile(nested); err != nil || !strings.Contains(string(output), "tea-bex") {
					t.Errorf("bex run by %s did not list the workspace (err %v):\n%s", launch.program, err, output)
				}
				if got, want := api.requests(), []string{strings.TrimPrefix(api.URL, "http://") + " " + tc.want}; !slices.Equal(got, want) {
					t.Errorf("requests = %q, want %q", got, want)
				}
			})
		}
	}
}

// TestBexSendsRenderOnlyARenderKey: with RENDER_HOST on Render's API, a Render
// key goes there and a bex credential does not. bex then says what to change
// rather than run against bex with the stored login. The stub stands in for
// Render as the HTTP proxy, so no request leaves this machine.
func TestBexSendsRenderOnlyARenderKey(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		env      []string
		requests []string
		stderr   string
	}{
		{"a Render key", []string{"RENDER_API_KEY=" + launchRenderKey}, []string{"api.render.com " + launchRenderKey}, ""},
		{"both keys", []string{"RENDER_API_KEY=" + launchRenderKey, "BEX_API_KEY=" + launchBexKey}, []string{"api.render.com " + launchRenderKey}, ""},
		{"a bex key", []string{"BEX_API_KEY=" + launchBexKey}, nil,
			"bex: RENDER_HOST points at Render's API, and the only key set is BEX_API_KEY, which bex does not send to Render: unset RENDER_HOST to use bex, or set RENDER_API_KEY to use Render\n"},
		{"a bex access token", []string{"BEX_ACCESS_TOKEN=" + launchBexKey}, nil,
			"bex: RENDER_HOST points at Render's API, and the only key set is BEX_ACCESS_TOKEN, which bex does not send to Render: unset RENDER_HOST to use bex, or set RENDER_API_KEY to use Render\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			render := newBearerStub(t)
			command := exec.Command(buildBex(), "workspaces", "-o", "json")
			command.Env = append(withoutRenderEnv(os.Environ()), "HOME="+homeWithLogin(t), "BEX_NO_UPDATE_NOTIFIER=1",
				"RENDER_HOST=http://api.render.com/v1/", "HTTP_PROXY="+render.URL, "NO_PROXY=")
			command.Env = append(command.Env, tc.env...)
			var stderr strings.Builder
			command.Stderr = &stderr
			err := command.Run()
			if failed := err != nil; failed != (tc.stderr != "") || stderr.String() != tc.stderr {
				t.Errorf("bex workspaces: %v, stderr %q, want %q", err, stderr.String(), tc.stderr)
			}
			if got := render.requests(); !slices.Equal(got, tc.requests) {
				t.Errorf("requests = %q, want %q", got, tc.requests)
			}
		})
	}
}
