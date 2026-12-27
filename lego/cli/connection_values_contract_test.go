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
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The pinned upstream CLI runs psql, pgcli, ssh, valkey-cli and the desktop's
// opener with values the API serves. These tests drive the real launcher with
// those programs replaced by ones that record how they were run.

const (
	valueServiceID  = "srv-aaaaaaaaaaaaaaaaaaaa"
	valueInstanceID = valueServiceID + "-x7k2p"
	valueKeyValueID = "red-aaaaaaaaaaaaaaaaaaaa"
)

type connectionValues struct{ postgres, keyValue, ssh, shell string }

func connectionValuesAPI(t *testing.T, v connectionValues) *httptest.Server {
	t.Helper()
	encode := func(value any) string { return mustMarshalJSON(t, value) }
	service := encode(map[string]any{
		"id": valueServiceID, "name": "web", "type": "web_service", "suspended": "not_suspended",
		"createdAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-01-01T00:00:00Z",
		"serviceDetails": map[string]string{"sshAddress": v.ssh},
	})
	routes := map[string]string{
		"/v1/owners":                                            `[]`,
		"/v1/postgres/" + namedDatabaseID:                       encode(map[string]any{"id": namedDatabaseID, "name": "db", "ipAllowList": []any{}}),
		"/v1/services/" + valueServiceID:                        service,
		"/v1/services/" + valueServiceID + "/deploys":           `[{"cursor":"c","deploy":{"id":"dep-a","status":"live"}}]`,
		"/v1/services/" + valueServiceID + "/ephemeral-shell":   encode(map[string]string{"id": v.shell}),
		"/v1/postgres/" + namedDatabaseID + "/connection-info":  encode(map[string]string{"externalConnectionString": v.postgres}),
		"/v1/key-value/" + valueKeyValueID + "/connection-info": encode(map[string]string{"cliCommand": v.keyValue}),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, ok := routes[r.URL.Path]
		if !ok {
			// The search by name after a refused read finds nothing.
			body = `[]`
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

// recordingClients puts the programs on PATH; each writes its name, its
// REDISCLI_AUTH and its arguments, one a line, to the returned file.
func recordingClients(t *testing.T) (dir, record string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the recording programs are POSIX shell scripts")
	}
	dir, record = t.TempDir(), filepath.Join(t.TempDir(), "run")
	for _, name := range []string{"psql", "pgcli", "ssh", "valkey-cli", "redis-cli", "open", "xdg-open"} {
		script := "#!/bin/sh\n{ echo " + name + "; echo \"auth=$REDISCLI_AUTH\"; for arg in \"$@\"; do echo \"$arg\"; done; } > '" + record + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir, record
}

// runSession runs bex on a terminal, which pgcli and kv-cli need, or without.
func runSession(t *testing.T, env []string, terminal bool, args ...string) string {
	t.Helper()
	if terminal {
		refused := func(output string) bool { return strings.Contains(output, "so bex did not use it") }
		_, output := runPostgresPTY(t, env, refused, args...)
		return output
	}
	_, stdout, stderr := runPostgresNonTTY(t, env, args...)
	return stdout + stderr
}

func TestSessionCommandsRunTheirProgramWithExactlyTheServedValue(t *testing.T) {
	const (
		url     = "postgresql://app:pw@db.example.test:15432/app?sslmode=verify-full"
		kv      = " REDISCLI_AUTH=pw valkey-cli --user red-a -h kv.example.test -p 16379 --tls"
		address = valueServiceID + "@ssh.example.test"
	)
	api := connectionValuesAPI(t, connectionValues{postgres: url, keyValue: kv, ssh: address, shell: "shl-a"})
	dir, record := recordingClients(t)
	for _, tc := range []struct {
		name     string
		terminal bool
		args     []string
		want     []string
	}{
		{"psql", false, []string{"psql", namedDatabaseID, "-c", "select 1", "-o", "text", "--", "-q"}, []string{"psql", "auth=", url, "-c", "select 1", "-q"}},
		{"pgcli", true, []string{"pgcli", namedDatabaseID, "--", "-q"}, []string{"pgcli", "auth=", url, "-q"}},
		{"kv-cli", true, []string{"kv-cli", valueKeyValueID, "--", "--raw"}, []string{"valkey-cli", "auth=pw", "--user", "red-a", "-h", "kv.example.test", "-p", "16379", "--tls", "--raw"}},
		{"ssh", false, []string{"ssh", valueServiceID, "-o", "text", "--", "-v", "uptime"}, []string{"ssh", "auth=", address, "-v", "uptime"}},
		{"ssh instance", false, []string{"ssh", valueInstanceID, "-o", "text"}, []string{"ssh", "auth=", valueInstanceID + "@ssh.example.test"}},
		{"ssh ephemeral", false, []string{"ssh", valueServiceID, "--ephemeral", "-o", "text"}, []string{"ssh", "auth=", "shl-a." + address}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(record)
			env := isolatedPostgresEnv(api, dir, t.TempDir(), t.TempDir(), t.TempDir(), "BEX_WORKSPACE="+namedWorkspaceID)
			output := runSession(t, env, tc.terminal, tc.args...)
			got, err := os.ReadFile(record)
			if err != nil {
				t.Fatalf("no program ran:\n%s", output)
			}
			if want := strings.Join(tc.want, "\n") + "\n"; string(got) != want {
				t.Errorf("ran\n%swant\n%s", got, want)
			}
		})
	}
}

func TestSessionCommandsRunNothingWithAValueOfAnotherShape(t *testing.T) {
	const secret = "s3cretvalue"
	api := connectionValuesAPI(t, connectionValues{
		postgres: "--" + secret,
		keyValue: "REDISCLI_AUTH=" + secret + " OTHER=1 valkey-cli -h h",
		ssh:      "-" + secret + "@h",
	})
	shells := connectionValuesAPI(t, connectionValues{ssh: valueServiceID + "@h", shell: "-" + secret})
	dir, record := recordingClients(t)
	for _, tc := range []struct {
		name     string
		terminal bool
		api      *httptest.Server
		field    string
		args     []string
	}{
		{"psql", false, api, "externalConnectionString", []string{"psql", namedDatabaseID, "-c", "select 1", "-o", "text"}},
		{"pgcli", true, api, "externalConnectionString", []string{"pgcli", namedDatabaseID}},
		{"kv-cli", true, api, "cliCommand", []string{"kv-cli", valueKeyValueID}},
		{"ssh", false, api, "sshAddress", []string{"ssh", valueServiceID, "-o", "text", "--", "uptime"}},
		{"ssh ephemeral", false, shells, "id", []string{"ssh", valueServiceID, "--ephemeral", "-o", "text"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := isolatedPostgresEnv(tc.api, dir, t.TempDir(), t.TempDir(), t.TempDir(), "BEX_WORKSPACE="+namedWorkspaceID)
			output := runSession(t, env, tc.terminal, tc.args...)
			if ran, err := os.ReadFile(record); err == nil {
				t.Fatalf("a program ran:\n%s", ran)
			}
			host := strings.TrimPrefix(tc.api.URL, "http://")
			if !strings.Contains(output, host+" sent a") || !strings.Contains(output, tc.field+" that is not ") {
				t.Errorf("the message does not name %s and %s:\n%s", host, tc.field, output)
			}
			if strings.Contains(output, secret) {
				t.Errorf("the message quotes the value:\n%s", output)
			}
		})
	}
}

// The opener gets the served page and the config keeps its origin, or the login
// stops before either.
func TestLoginOpensAndSavesOnlyAWebPage(t *testing.T) {
	const page = "https://dashboard.example.test/auth/device"
	same := func(uri string) map[string]any {
		return map[string]any{"verification_uri": uri, "verification_uri_complete": uri + "?user_code=CODE"}
	}
	other := func(complete string) map[string]any {
		return map[string]any{"verification_uri": page, "verification_uri_complete": complete}
	}
	for _, tc := range []struct {
		name   string
		grant  map[string]any
		origin string // "" when the login is refused
		after  string // what follows the grant in the answer
	}{
		{"https", same(page), "https://dashboard.example.test", ""},
		{"localhost", same("http://localhost:3000/auth/device"), "http://localhost:3000", ""},
		{"private name", same("http://bex.home.arpa:3000/auth/device"), "http://bex.home.arpa:3000", ""},
		{"bare name", same("http://nas/auth/device"), "http://nas", ""},
		{"IPv6 host", same("http://[fd00::5]:3000/auth/device"), "http://[fd00::5]:3000", ""},
		{"file", other("file:///tmp/page"), "", ""},
		{"share", other("smb://files.example.test/share"), "", ""},
		{"app", other("vscode://some.extension/x"), "", ""},
		{"path", other("/tmp/page"), "", ""},
		{"option", other("-aApp"), "", ""},
		{"user part", other("https://dashboard.example.test@h/auth/device"), "", ""},
		{"more after the grant", other("file:///tmp/page"), "", "{}"},
		{"dashboard", map[string]any{"verification_uri": "smb://files.example.test/share", "verification_uri_complete": page}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := map[string]any{"device_code": "device", "user_code": "CODE", "expires_in": 30, "interval": 1}
			maps.Copy(body, tc.grant)
			answers := map[string]string{
				"/v1/device-grant": mustMarshalJSON(t, body) + tc.after,
				"/v1/device-token": `{"access_token":"access","token_type":"Bearer","expires_in":3600,"refresh_token":"refresh"}`,
			}
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer, ok := answers[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, answer)
			}))
			t.Cleanup(api.Close)
			dir, record := recordingClients(t)
			home := t.TempDir()
			command := exec.Command(buildBex(), "login")
			command.Env = append(updateTestEnv(home), "BEX_HOST="+api.URL+"/v1/", "BEX_NO_UPDATE_NOTIFIER=1",
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			raw, err := command.CombinedOutput()
			output := string(raw)
			config, _ := os.ReadFile(filepath.Join(home, ".bex", "cli.yaml"))

			if tc.origin == "" {
				want := strings.TrimPrefix(api.URL, "http://") + " sent a verification_uri"
				if err == nil || !strings.Contains(output, want) || strings.Contains(output, `{"`) {
					t.Errorf("login = %v, want an error that says %q:\n%s", err, want, output)
				}
				if got, err := os.ReadFile(record); err == nil || strings.Contains(output, "Opening your browser") {
					t.Errorf("the opener got %q:\n%s", got, output)
				}
				if strings.Contains(string(config), "dashboard_url") {
					t.Errorf("the config has a dashboard:\n%s", config)
				}
				return
			}
			if err != nil {
				t.Fatalf("login: %v\n%s", err, output)
			}
			// The login does not wait for the opener, whose name is the platform's.
			want := "open\nauth=\n" + tc.grant["verification_uri_complete"].(string) + "\n"
			var got string
			for deadline := time.Now().Add(20 * time.Second); !strings.HasSuffix(got, want); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("the opener ran as %q, want %q", got, want)
				}
				raw, _ := os.ReadFile(record)
				got = string(raw)
			}
			if want := "dashboard_url: " + tc.origin + "\n"; !strings.Contains(string(config), want) {
				t.Errorf("the config lacks %q:\n%s", want, config)
			}
		})
	}
}
