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

// Package agentsetup serves bex's equivalent of render.com/agents.md (w4/m632):
// the setup procedure a coding agent follows from one URL, one setup contract
// per agent product (render.com/agents/<tool>.md), and the task-routing page
// (render.com/agents/tasks.md). bex-api serves them without a credential at
// GET /agents.md and GET /agents/<name>.md, because the dashboard's /agents/*
// is the cloud-agent session page and bex.co's source is not in this
// repository.
//
// The documents in docs/ are written with production's URLs, so they read as
// served. New swaps those for the install's own: the MCP URL is the configured
// OAuth resource (BEX_OAUTH_RESOURCE), the API origin is that URL's, and the
// dashboard is BEX_DASHBOARD_URL, so a self-hosted install points agents at
// its own server.
package agentsetup

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

//go:embed docs
var docs embed.FS

// The URLs the documents are written with, swapped by New.
const (
	ProductionMCPURL       = "https://api.bex.co/mcp"
	productionAPIOrigin    = "https://api.bex.co"
	productionDashboardURL = "https://dashboard.bex.co"
)

// Tools are the agent products with a setup contract, in the order of
// Render's "Identify yourself" table.
var Tools = []string{"claude", "cursor", "codex", "opencode", "pi", "claude-desktop", "codex-desktop"}

// Docs is the rendered document set, keyed by the path it is served at.
type Docs struct {
	files map[string][]byte
}

// New renders the documents for an install whose MCP server is at mcpURL and
// whose dashboard is at dashboardURL. An empty dashboardURL keeps
// production's. mcpURL must be an absolute URL: without one there is no
// server to point an agent at.
func New(mcpURL, dashboardURL string) (*Docs, error) {
	u, err := url.Parse(mcpURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("agentsetup: MCP URL %q is not an absolute URL", mcpURL)
	}
	// strings.Replacer tries its pairs in argument order at each position, so
	// the MCP URL is replaced whole before its origin would match.
	pairs := []string{ProductionMCPURL, mcpURL, productionAPIOrigin, u.Scheme + "://" + u.Host}
	if dashboardURL != "" {
		pairs = append(pairs, productionDashboardURL, strings.TrimSuffix(dashboardURL, "/"))
	}
	r := strings.NewReplacer(pairs...)
	d := &Docs{files: map[string][]byte{}}
	err = fs.WalkDir(docs, "docs", func(name string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := docs.ReadFile(name)
		if err != nil {
			return err
		}
		d.files[strings.TrimPrefix(name, "docs")] = []byte(r.Replace(string(b)))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

// Paths lists the paths New serves.
func (d *Docs) Paths() []string {
	return slices.Collect(maps.Keys(d.files))
}

// ServeHTTP answers a document as markdown, and bex-api's JSON 404 for any
// other path, such as an agent product with no contract.
func (d *Docs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, ok := d.files[r.URL.Path]
	if !ok {
		core.WriteErrStatus(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(b)
}
