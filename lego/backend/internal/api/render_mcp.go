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

package api

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/api/openapi"
)

// render_mcp.go pins Render's official MCP tool surface, closing the asymmetry
// that let bex's MCP adapter grow to many times upstream's size without anyone
// deciding to. REST parity has been machine-checked since w7/m49 —
// renderOpenAPISHA256 pins the spec, TestRenderConformance checks the surface
// against it, and render-schema-drift.yml watches upstream. MCP parity, until
// this file, was ten hand-written comments carrying manual check dates
// ("checked live 2026-07-13", "@ 2a00be1", "v0.3.0") that nothing verified and
// that had already gone stale in both directions.
//
// The pin records what upstream ACTUALLY registers: scripts/render-mcp-capture.py
// builds render-oss/render-mcp-server and drives it through the MCP stdio
// handshake to read its own tools/list. Tool names and argument names are the
// contractual surface; descriptions and annotations are excluded because they
// drift editorially. What each shared tool ANSWERS is pinned beside it in
// openapi/render-mcp-results.json (w4/m378, TestRenderMCPResultsCoverEverySharedTool
// and rendertest.AssertRenderMCPResult).

// renderMCPToolsSHA256 pins the embedded capture the way renderOpenAPISHA256
// pins the REST spec: a hand-edit or a truncated file fails loudly at load
// rather than silently weakening every parity assertion built on it.
const renderMCPToolsSHA256 = "05deba64c00bab54c4b9c8e8476af2b2381b3533b104007bab581e357898116c"

// renderMCPTool is one upstream tool reduced to its contractual surface.
type renderMCPTool struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
	// Required is upstream's required-argument set. bex may relax a requirement
	// (its own ids differ), but a Parity1to1 tool may never ADD one — that would
	// reject a call the official server accepts.
	Required []string `json:"required"`
	// ArgTypes is each argument's JSON type (and enum), and Annotations the
	// tool's behavior hints (w5/m145): a call whose argument type differs fails
	// as surely as one missing an argument, and a client prompts before any
	// tool not marked read-only.
	ArgTypes    map[string]renderMCPArgType `json:"argTypes"`
	Annotations map[string]bool             `json:"annotations"`
	// Feature names the FEATURES_ENABLED feature upstream registers the tool
	// behind (cmd/features.go), empty for a tool it always registers (w5/m774).
	// bex serves a gated tool as it serves any other: the gate is upstream's
	// rollout step, and its contract is the one an agent meets once Render
	// turns the feature on.
	Feature string `json:"feature,omitempty"`
	// AdditionalProperties is the top level's additionalProperties, recorded
	// only where upstream's tools/list advertises one (w5/211). None does at
	// the pin: Render's server reads the arguments it knows and ignores the
	// rest, so bex's same-named tool must not refuse an unknown one.
	AdditionalProperties json.RawMessage `json:"additionalProperties,omitempty"`
}

// renderMCPArgType is one upstream argument's JSON type, plus its enum.
type renderMCPArgType struct {
	Type string   `json:"type"`
	Enum []string `json:"enum,omitempty"`
}

// renderMCPContract is the parsed pin.
type renderMCPContract struct {
	Source struct {
		Repo       string `json:"repo"`
		Ref        string `json:"ref"`
		Commit     string `json:"commit"`
		CommitDate string `json:"commitDate"`
	} `json:"source"`
	Tools []renderMCPTool `json:"tools"`

	byName map[string]renderMCPTool
}

// Tool returns the upstream tool of that name, if upstream registers one.
func (c *renderMCPContract) Tool(name string) (renderMCPTool, bool) {
	t, ok := c.byName[name]
	return t, ok
}

// Names returns every upstream tool name, sorted.
func (c *renderMCPContract) Names() []string {
	names := make([]string, 0, len(c.Tools))
	for _, t := range c.Tools {
		names = append(names, t.Name)
	}
	slices.Sort(names)
	return names
}

func loadRenderMCPContract() (*renderMCPContract, error) {
	return loadRenderMCPContractData(openapi.RenderMCPTools, renderMCPToolsSHA256)
}

func loadRenderMCPContractData(data []byte, expectedSHA256 string) (*renderMCPContract, error) {
	if err := verifyPinnedArtifact("Render MCP tool pin", data, expectedSHA256,
		"refresh with scripts/render-mcp-capture.py and update renderMCPToolsSHA256"); err != nil {
		return nil, err
	}

	var c renderMCPContract
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse embedded Render MCP tool pin: %w", err)
	}
	if len(c.Tools) == 0 {
		return nil, fmt.Errorf("embedded Render MCP tool pin contains no tools")
	}
	if c.Source.Commit == "" {
		return nil, fmt.Errorf("embedded Render MCP tool pin records no upstream commit")
	}

	c.byName = make(map[string]renderMCPTool, len(c.Tools))
	for _, t := range c.Tools {
		if t.Name == "" {
			return nil, fmt.Errorf("embedded Render MCP tool pin contains an unnamed tool")
		}
		if _, dup := c.byName[t.Name]; dup {
			return nil, fmt.Errorf("embedded Render MCP tool pin lists %q twice", t.Name)
		}
		c.byName[t.Name] = t
	}
	return &c, nil
}
