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

package apps

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMCPCreateStaticSiteAutoDeployBuildCommand covers w2/m91: Render's
// autoDeploy + buildCommand reach the created App spec.
func TestMCPCreateStaticSiteAutoDeployBuildCommand(t *testing.T) {
	svc, cl := newService(nil)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	got := call("create_static_site", map[string]any{
		"name":         "site-mcp",
		"repo":         "https://github.com/acme/site",
		"publishPath":  "dist",
		"buildCommand": "npm run build",
		"autoDeploy":   "no",
		"dryRun":       true,
	})
	if got["autoDeploy"] != "no" {
		t.Fatalf("autoDeploy = %v, want no", got["autoDeploy"])
	}
	details, _ := got["serviceDetails"].(map[string]any)
	if details["buildCommand"] != "npm run build" {
		t.Fatalf("serviceDetails.buildCommand = %v, want npm run build (details=%v)", details["buildCommand"], details)
	}
	if n := countApps(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d", n)
	}

	got = call("create_static_site", map[string]any{
		"name":         "site-live",
		"repo":         "https://github.com/acme/site",
		"publishPath":  "dist",
		"buildCommand": "yarn build",
		"autoDeploy":   "yes",
	})
	crName, _ := got["immutableName"].(string)
	if crName == "" {
		crName = "site-live"
	}
	a := getApp(t, cl, crName)
	if a.Spec.BuildCommand != "yarn build" {
		t.Errorf("spec.BuildCommand = %q, want yarn build", a.Spec.BuildCommand)
	}
	if !a.Spec.AutoDeploy {
		t.Errorf("spec.AutoDeploy = false, want true")
	}
}

// TestMCPCreateStaticSiteDefaultPublishPath covers w5/201: omitting or leaving
// publishPath blank on MCP create_static_site defaults it to "public" (matching
// Render's MCP and REST), while an explicit publishPath is preserved.
func TestMCPCreateStaticSiteDefaultPublishPath(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        map[string]any
		wantPublish string
	}{
		{
			name: "omitted",
			args: map[string]any{
				"name":         "site-default-pub",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "npm run build",
			},
			wantPublish: "public",
		},
		{
			name: "blank",
			args: map[string]any{
				"name":         "site-blank-pub",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "npm run build",
				"publishPath":  "   ",
			},
			wantPublish: "public",
		},
		{
			name: "explicit",
			args: map[string]any{
				"name":         "site-explicit-pub",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "npm run build",
				"publishPath":  "dist",
			},
			wantPublish: "dist",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(nil)
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()

			got := call("create_static_site", tc.args)
			details, _ := got["serviceDetails"].(map[string]any)
			if details["publishPath"] != tc.wantPublish {
				t.Fatalf("serviceDetails.publishPath = %v, want %q (details=%v)", details["publishPath"], tc.wantPublish, details)
			}
			crName, _ := got["immutableName"].(string)
			if crName == "" {
				crName, _ = tc.args["name"].(string)
			}
			a := getApp(t, cl, crName)
			if a.Spec.PublishPath != tc.wantPublish {
				t.Errorf("spec.PublishPath = %q, want %q", a.Spec.PublishPath, tc.wantPublish)
			}
		})
	}
}

// TestMCPCreateStaticSiteRoutePriority covers w4/751: MCP create_static_site
// orders routes by optional 0-based priority (ties and omitted priorities keep
// array order, omitted after prioritized) and refuses negative priorities.
func TestMCPCreateStaticSiteRoutePriority(t *testing.T) {
	svc, cl := newService(nil)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	got := call("create_static_site", map[string]any{
		"name":         "site-prio-mcp",
		"repo":         "https://github.com/acme/site",
		"publishPath":  "dist",
		"buildCommand": "npm run build",
		"routes": []map[string]any{
			{"type": "redirect", "source": "/u1", "destination": "/x"},
			{"type": "redirect", "source": "/t1", "destination": "/x", "priority": 1},
			{"type": "rewrite", "source": "/first", "destination": "/a", "priority": 0},
			{"type": "redirect", "source": "/u2", "destination": "/x"},
			{"type": "redirect", "source": "/t2", "destination": "/x", "priority": 1},
		},
	})
	crName, _ := got["immutableName"].(string)
	if crName == "" {
		crName = "site-prio-mcp"
	}
	a := getApp(t, cl, crName)
	sources := make([]string, len(a.Spec.Routes))
	for i, r := range a.Spec.Routes {
		sources[i] = r.Source
	}
	want := []string{"/first", "/t1", "/t2", "/u1", "/u2"}
	if !slices.Equal(sources, want) {
		t.Fatalf("spec.Routes sources = %v, want %v", sources, want)
	}

	// Negative priority is refused without creating an App.
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_static_site",
		Arguments: map[string]any{
			"name":         "site-neg-prio",
			"repo":         "https://github.com/acme/site",
			"publishPath":  "dist",
			"buildCommand": "npm run build",
			"routes": []map[string]any{
				{"type": "redirect", "source": "/bad", "destination": "/x", "priority": -1},
			},
		},
	})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatalf("negative priority succeeded, want error")
	}
	var msg string
	if err != nil {
		msg = err.Error()
	} else if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			msg = tc.Text
		}
	}
	if !strings.Contains(msg, "priority must be 0 or more") {
		t.Fatalf("negative priority error = %q, want priority must be 0 or more", msg)
	}
	if n := countApps(t, cl); n != 1 {
		t.Fatalf("expected only 1 created app, got %d", n)
	}
}

// TestMCPCreateStaticSiteSchemaOmitsImage covers w34-routine/035: static sites
// only build from Git repositories (prebuilt images are refused across backend
// and CRD and absent from Render's pinned create_static_site schema), so the
// MCP tool schema must not advertise an image argument or instruct callers to
// omit repo in favor of image.
func TestMCPCreateStaticSiteSchemaOmitsImage(t *testing.T) {
	svc, _ := newService(nil)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	toolsRes, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var found bool
	for _, tool := range toolsRes.Tools {
		if tool.Name != "create_static_site" {
			continue
		}
		found = true
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal input schema: %v", err)
		}
		var sch struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(raw, &sch); err != nil {
			t.Fatalf("unmarshal input schema: %v", err)
		}
		if prop, exists := sch.Properties["image"]; exists {
			t.Errorf("create_static_site schema must not advertise unsupported image property (got description %q)", prop.Description)
		}
		repo, ok := sch.Properties["repo"]
		if !ok {
			t.Fatal("create_static_site schema missing repo property")
		}
		if strings.Contains(strings.ToLower(repo.Description), "image") {
			t.Errorf("create_static_site repo description = %q, must not mention image", repo.Description)
		}
		if slices.Contains(sch.Required, "repo") {
			t.Errorf("create_static_site schema must keep repo optional to match Render's pinned schema (required=%v)", sch.Required)
		}
		for name, prop := range sch.Properties {
			if strings.Contains(strings.ToLower(prop.Description), "image") {
				t.Errorf("create_static_site property %q description = %q, must not mention image", name, prop.Description)
			}
		}
	}
	if !found {
		t.Fatal("create_static_site not found in tools/list")
	}
}
