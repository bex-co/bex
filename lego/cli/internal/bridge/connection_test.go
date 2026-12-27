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

package bridge

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const (
	testAPI     = "https://api.example.test/v1/"
	testAPIHost = "api.example.test"
)

// answer is what a command reads when the control plane answers every request
// with status and body.
func answer(t *testing.T, transport *controlPlaneTransport, status int, method, url, body string) *http.Response {
	t.Helper()
	transport.hosts = hostSet(t, testAPI)
	transport.base = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestConnectionValuesReachTheCommandUnchanged(t *testing.T) {
	const (
		postgres = testAPI + "postgres/dpg-a/connection-info"
		keyValue = testAPI + "key-value/red-a/connection-info"
	)
	type row struct{ url, body string }
	rows := []row{
		{testAPI + "services", `[]`},
		{testAPI + "services?name=web", `[{"cursor":"c","service":{"id":"srv-a","serviceDetails":{"sshAddress":"srv-a@ssh.bex.co"}}}]`},
		{testAPI + "services/srv-a", `{"id":"srv-a","serviceDetails":{"sshAddress":"srv-a@ssh.oregon.render.com"}}`},
		{testAPI + "services/crn-a", `{"id":"crn-a","serviceDetails":{}}`},
		{testAPI + "services/srv-a/instances", `[{"id":"srv-a-x7k2p","createdAt":"2026-01-01T00:00:00Z"}]`},
		{testAPI + "services/srv-a/ephemeral-shell", `{"id":"shl-a"}`},
		{keyValue, jsonOf(t, map[string]string{"externalConnectionString": "rediss://red-a:p%2Fw@oregon-keyvalue.kv.bex.co:6379"})},
	}
	raw, err := os.ReadFile("../../testdata/connection-values-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var served struct {
		URLs     []string `json:"externalConnectionString"`
		Commands []string `json:"cliCommand"`
	}
	if err := json.Unmarshal(raw, &served); err != nil || len(served.URLs) == 0 || len(served.Commands) == 0 {
		t.Fatalf("contract %+v: %v", served, err)
	}
	for _, value := range append(served.URLs,
		"", // a private database on a server with no database domain
		"postgresql://app:pw@127.0.0.1:15432/app?sslmode=require&connect_timeout=5",
		"postgres://app:pw@dpg-a.oregon-postgres.render.com/app",
	) {
		rows = append(rows, row{postgres, jsonOf(t, map[string]string{"externalConnectionString": value})})
	}
	for _, command := range append(served.Commands,
		"", // none served
		// What bex-api served before Render's shape, still on older servers.
		"redis-cli -u rediss://default:pw@red-a.kv.bex.co:6379",
		"redis-cli --sni red-a.kv.bex.co -u rediss://default:pw@red-a.kv.bex.co:6379",
	) {
		rows = append(rows, row{keyValue, jsonOf(t, map[string]string{"cliCommand": command})})
	}
	for _, page := range []string{
		"", // none served
		"https://dashboard.example.test/auth/device?user_code=CODE",
		"HTTPS://dashboard.example.test/auth/device",
		"http://localhost:3000/auth/device",
		"http://bex.home.arpa:3000/auth/device",
		"http://nas/auth/device",
		"http://10.0.0.5/auth/device",
		"http://[fd00::5]:3000/auth/device",
	} {
		rows = append(rows, row{testAPI + "device-grant", jsonOf(t, map[string]string{"verification_uri": page, "verification_uri_complete": page})})
	}
	for _, tc := range rows {
		resp := answer(t, &controlPlaneTransport{}, http.StatusOK, http.MethodGet, tc.url, tc.body)
		if got := readAll(t, resp.Body); resp.StatusCode != http.StatusOK || got != tc.body {
			t.Errorf("GET %s\nanswered %s\nthe command read %d %s", tc.url, tc.body, resp.StatusCode, got)
		}
	}
}

func TestConnectionValuesOfAnotherShapeAreRefused(t *testing.T) {
	const secret = "s3cretvalue"
	postgres := func(value string) string {
		return jsonOf(t, map[string]string{"externalConnectionString": value})
	}
	keyValue := func(command string) string { return jsonOf(t, map[string]string{"cliCommand": command}) }
	service := func(address string) string {
		return jsonOf(t, map[string]any{"id": "srv-a", "serviceDetails": map[string]string{"sshAddress": address}})
	}
	loginPage := func(page string) string { return jsonOf(t, map[string]string{"verification_uri_complete": page}) }
	for _, tc := range []struct{ name, path, field, body string }{
		{"login file", "device-grant", "verification_uri_complete", loginPage("file:///" + secret)},
		{"login other scheme", "device-grant", "verification_uri_complete", loginPage("vscode://" + secret + "/x")},
		{"login option", "device-grant", "verification_uri_complete", loginPage("-a" + secret)},
		{"login path", "device-grant", "verification_uri_complete", loginPage("/" + secret)},
		{"login scheme alone", "device-grant", "verification_uri_complete", loginPage("https:" + secret)},
		{"login port alone", "device-grant", "verification_uri_complete", loginPage("http://:3000/" + secret)},
		{"login user part", "device-grant", "verification_uri_complete", loginPage("https://dashboard.example.test:" + secret + "@h/")},
		{"login control character", "device-grant", "verification_uri_complete", loginPage("https://h/\n" + secret)},
		{"login dashboard", "device-grant", "verification_uri",
			jsonOf(t, map[string]string{"verification_uri": "smb://" + secret, "verification_uri_complete": "https://h/"})},
		// The login reads the first JSON value and stops.
		{"login first of two values", "device-grant", "verification_uri_complete", loginPage("file:///"+secret) + "{}"},

		{"postgres option", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("--" + secret)},
		{"postgres keywords", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("host=h password=" + secret)},
		{"postgres other scheme", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("https://u:" + secret + "@h/d")},
		{"postgres local key", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("postgresql://u:" + secret + "@h/d?sslmode=require&sslkey=k")},
		{"postgres encoded parameter", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("postgresql://u:" + secret + "@h/d?%73slkey=k")},
		{"postgres parameter after a semicolon", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("postgresql://u:" + secret + "@h/d?sslkey=k;")},
		{"postgres parameter after a hash", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("postgresql://u:" + secret + "@h/d#?sslkey=k")},
		{"postgres second question mark", "postgres/dpg-a/connection-info", "externalConnectionString", postgres("postgresql://u?sslmode=" + secret + "@h/d?sslkey=k")},
		{"postgres last of two spellings", "postgres/dpg-a/connection-info", "externalConnectionString",
			`{"externalConnectionString":"postgresql://u@h/d","ExternalConnectionString":"--` + secret + `"}`},
		// An id the server chose must not move its answer out of the check.
		{"postgres id is a parent segment", "connection-info", "externalConnectionString", postgres("--" + secret)},
		{"postgres id holds a slash", "postgres/x%2Fkey-value%2Fy/connection-info", "externalConnectionString", postgres("redis://u:" + secret + "@h")},

		{"key value other program", "key-value/red-a/connection-info", "cliCommand", keyValue("other-cli -h " + secret)},
		{"key value program before the client", "key-value/red-a/connection-info", "cliCommand", keyValue("other valkey-cli -h " + secret)},
		{"key value environment", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret + " OTHER=1 valkey-cli -h h")},
		{"key value no program", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret)},
		{"key value flag", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret + " valkey-cli -h h --other f")},
		{"key value client as a value", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret + " valkey-cli -h valkey-cli -p --other f")},
		{"key value command word", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret + " valkey-cli -h h FLUSHALL")},
		{"key value flag without its value", "key-value/red-a/connection-info", "cliCommand", keyValue("REDISCLI_AUTH=" + secret + " valkey-cli -h")},
		{"key value URL", "key-value/red-a/connection-info", "cliCommand", keyValue("redis-cli -u https://u:" + secret + "@h")},
		{"key value external", "key-value/red-a/connection-info", "externalConnectionString", postgres("--" + secret)},

		{"service option", "services/srv-a", "sshAddress", service("-" + secret + "@h")},
		{"service host option", "services/srv-a", "sshAddress", service("srv-a@-" + secret)},
		{"service no user", "services/srv-a", "sshAddress", service(secret)},
		{"service space", "services/srv-a", "sshAddress", service("srv-a@h " + secret)},
		{"service newline", "services/srv-a", "sshAddress", service("srv-a@" + secret + "\n")},
		{"service other character", "services/srv-a", "sshAddress", service("srv-a@h/" + secret)},
		{"service list", "services", "sshAddress", `[{"cursor":"c","service":` + service("srv-a@h") + `},{"cursor":"d","service":` + service("-"+secret+"@h") + `}]`},
		{"service id", "services/srv-a", "id", `{"id":"-` + secret + `"}`},
		{"instance id", "services/srv-a/instances", "id", `[{"id":"srv-a-x"},{"id":"-` + secret + `"}]`},
		{"instance id of a parent segment", "instances", "id", `[{"id":"-` + secret + `"}]`},
		{"ephemeral shell id", "services/srv-a/ephemeral-shell", "id", `{"id":"-` + secret + `"}`},
		// encoding/json keeps the first value and reports the second.
		{"ephemeral shell id read despite an error", "services/srv-a/ephemeral-shell", "id", `{"id":"-` + secret + `","id":5}`},
		{"ephemeral shell of an id with a query", "services/x?y/ephemeral-shell", "id", `{"id":"-` + secret + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := answer(t, &controlPlaneTransport{}, http.StatusOK, http.MethodGet, testAPI+tc.path, tc.body)
			got := readAll(t, resp.Body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("the command read %d %s", resp.StatusCode, got)
			}
			for _, text := range []string{got, resp.Status} {
				if !strings.Contains(text, testAPIHost+" sent an "+tc.field+" that is not ") &&
					!strings.Contains(text, testAPIHost+" sent a "+tc.field+" that is not ") {
					t.Errorf("%q does not name the server and %s", text, tc.field)
				}
				if strings.Contains(text, secret) {
					t.Errorf("%q quotes the value", text)
				}
			}
		})
	}
}

// Upstream follows a failed read by ID with a search by name and reports only
// the search, so the search has to carry the reason.
func TestRefusalReasonReachesTheSearchByName(t *testing.T) {
	transport := &controlPlaneTransport{}
	const bad = `{"id":"srv-a","serviceDetails":{"sshAddress":"-x@h"}}`
	answer(t, transport, http.StatusOK, http.MethodGet, testAPI+"services/srv-a", bad)

	search := answer(t, transport, http.StatusOK, http.MethodGet, testAPI+"services?name=srv-a", `[]`)
	if got := readAll(t, search.Body); search.StatusCode != http.StatusBadRequest || !strings.Contains(got, "sent an sshAddress that is not user@host") {
		t.Errorf("the search by name read %d %s, want the reason", search.StatusCode, got)
	}
	other := answer(t, transport, http.StatusOK, http.MethodGet, testAPI+"services/srv-b", `{"id":"srv-b"}`)
	if other.StatusCode != http.StatusOK {
		t.Errorf("another read = %d, want it sent on", other.StatusCode)
	}
}

func TestConnectionChecksReadOnlyControlPlaneSuccesses(t *testing.T) {
	const body = `{"id":"-x","message":"no such service"}`
	for _, tc := range []struct {
		name, url string
		status    int
	}{
		{"an error answer", testAPI + "services/srv-a", http.StatusNotFound},
		{"another resource", testAPI + "agent-sessions/ags-a", http.StatusOK},
		{"another host", "https://storage.example.test/v1/services/srv-a", http.StatusOK},
	} {
		resp := answer(t, &controlPlaneTransport{}, tc.status, http.MethodGet, tc.url, body)
		if got := readAll(t, resp.Body); resp.StatusCode != tc.status || got != body {
			t.Errorf("%s: read %d %s, want it unchanged", tc.name, resp.StatusCode, got)
		}
	}
}

// The check follows the request the command made, wherever the control plane
// redirects it, and needs no release version.
func TestRedirectedConnectionValuesAreChecked(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(VersionHeader); got != "" {
			t.Errorf("%s = %q reached another host", VersionHeader, got)
		}
		_, _ = io.WriteString(w, `{"externalConnectionString":"--x"}`)
	}))
	defer elsewhere.Close()
	var version []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version = r.Header.Values(VersionHeader)
		http.Redirect(w, r, elsewhere.URL+"/anything", http.StatusFound)
	}))
	defer api.Close()

	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	InstallControlPlaneHeaders("")
	http.DefaultTransport.(*controlPlaneTransport).hosts = hostSet(t, api.URL)

	resp, err := http.Get(api.URL + "/v1/postgres/dpg-a/connection-info")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got := readAll(t, resp.Body); resp.StatusCode != http.StatusBadRequest || !strings.Contains(got, strings.TrimPrefix(api.URL, "http://")) {
		t.Errorf("read %d %s, want a refusal naming the host the command asked", resp.StatusCode, got)
	}
	if len(version) != 0 {
		t.Errorf("a build without a version sent %s = %q", VersionHeader, version)
	}
}
