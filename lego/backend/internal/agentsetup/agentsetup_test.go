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

package agentsetup

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func mustNew(t *testing.T, mcpURL, dashboardURL string) *Docs {
	t.Helper()
	d, err := New(mcpURL, dashboardURL)
	if err != nil {
		t.Fatalf("New(%q, %q): %v", mcpURL, dashboardURL, err)
	}
	return d
}

func get(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// The documents are written with production's URLs, so production serves them
// exactly as committed.
func TestProductionServesTheDocumentsAsWritten(t *testing.T) {
	d := mustNew(t, ProductionMCPURL, productionDashboardURL)
	for _, p := range d.Paths() {
		want, err := docs.ReadFile("docs" + p)
		if err != nil {
			t.Fatal(err)
		}
		if got := get(t, d, http.MethodGet, p).Body.Bytes(); !bytes.Equal(got, want) {
			t.Errorf("%s differs from docs%s on production", p, p)
		}
	}
}

// A self-hosted install points agents at its own MCP server, API origin and
// dashboard, and keeps every other link (bex.co's docs, the bex-co/bex
// repository) as written.
func TestAnInstallServesItsOwnURLs(t *testing.T) {
	d := mustNew(t, "https://bex.example.test/api/mcp", "https://console.example.test/")
	agents := get(t, d, http.MethodGet, "/agents.md").Body.String()
	for _, want := range []string{
		"The server name is `bex` and the URL is `https://bex.example.test/api/mcp`.",
		"https://bex.example.test/agents/claude.md",
		"https://bex.example.test/agents/tasks.md",
		"https://console.example.test/settings#api-keys",
		"https://bex.co/llms.txt",
		"npx skills add bex-co/skills",
	} {
		if !strings.Contains(agents, want) {
			t.Errorf("/agents.md lacks %q", want)
		}
	}
	for _, p := range d.Paths() {
		body := get(t, d, http.MethodGet, p).Body.String()
		for _, stale := range []string{"api.bex.co", "dashboard.bex.co"} {
			if strings.Contains(body, stale) {
				t.Errorf("%s still names %s", p, stale)
			}
		}
	}
	claude := get(t, d, http.MethodGet, "/agents/claude.md").Body.String()
	if !strings.Contains(claude, "claude mcp add --transport http --client-id claude bex https://bex.example.test/api/mcp") {
		t.Errorf("/agents/claude.md's manual OAuth command does not carry the install's MCP URL:\n%s", claude)
	}

	// Without a dashboard URL the link stays production's rather than breaking.
	agents = get(t, mustNew(t, "https://bex.example.test/mcp", ""), http.MethodGet, "/agents.md").Body.String()
	if !strings.Contains(agents, "https://dashboard.bex.co/settings#api-keys") {
		t.Error("an empty dashboard URL must keep production's API key link")
	}
}

func TestNewRefusesAnInstallWithoutAnMCPURL(t *testing.T) {
	for _, u := range []string{"", "api.bex.co/mcp", "/mcp", "https://", "::"} {
		if _, err := New(u, ""); err == nil {
			t.Errorf("New(%q) = nil error, want a refusal", u)
		}
	}
}

func TestServesMarkdownAnd404sEverythingElse(t *testing.T) {
	d := mustNew(t, ProductionMCPURL, "")
	for _, p := range d.Paths() {
		rec := get(t, d, http.MethodGet, p)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", p, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/markdown; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", p, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=300" {
			t.Errorf("GET %s Cache-Control = %q", p, got)
		}
		if !strings.HasPrefix(rec.Body.String(), "# ") {
			t.Errorf("GET %s does not start with a title", p)
		}
	}
	for _, p := range []string{"/agents/windsurf.md", "/agents/claude", "/agents/", "/agents", "/agents/agents.md", "/agents.md/claude.md"} {
		rec := get(t, d, http.MethodGet, p)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("GET %s 404 Content-Type = %q, want bex-api's JSON error", p, got)
		}
	}
}

// Every agent product has a contract, the procedure routes each one to it, and
// every guide link in any document resolves to a served document.
func TestEveryGuideLinkResolves(t *testing.T) {
	d := mustNew(t, ProductionMCPURL, "")
	want := []string{"/agents.md", "/agents/tasks.md"}
	for _, tool := range Tools {
		want = append(want, "/agents/"+tool+".md")
	}
	got := d.Paths()
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("served %v, want %v", got, want)
	}

	agents := get(t, d, http.MethodGet, "/agents.md").Body.String()
	for _, tool := range Tools {
		link := productionAPIOrigin + "/agents/" + tool + ".md"
		if strings.Count(agents, link) != 2 {
			t.Errorf("/agents.md names %s %d times, want twice (the Step 1 table and Setup guides)", link, strings.Count(agents, link))
		}
	}

	link := regexp.MustCompile(regexp.QuoteMeta(productionAPIOrigin) + `(/agents[^\s)\x60"]*)`)
	for _, p := range got {
		for _, m := range link.FindAllStringSubmatch(get(t, d, http.MethodGet, p).Body.String(), -1) {
			if rec := get(t, d, http.MethodGet, m[1]); rec.Code != http.StatusOK {
				t.Errorf("%s links %s, which answers %d", p, m[0], rec.Code)
			}
		}
	}
}

// The image build's context (lego/.dockerignore) excludes everything it does
// not re-include, and go:embed fails to compile without its files.
func TestImageBuildContextCarriesTheDocuments(t *testing.T) {
	b, err := os.ReadFile("../../../.dockerignore")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	for _, want := range []string{"!backend/internal/agentsetup/docs/*.md", "!backend/internal/agentsetup/docs/agents/*.md"} {
		if !slices.Contains(lines, want) {
			t.Errorf("lego/.dockerignore lacks %q, so the bex-api image would not build", want)
		}
	}
}
