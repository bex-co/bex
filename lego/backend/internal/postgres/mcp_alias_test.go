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

package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// TestCreatePostgresDiskSizeGbAlias covers w2/m91: Render's diskSizeGb wins
// over the legacy diskSizeGB alias when both are set; either alone applies.
func TestCreatePostgresDiskSizeGbAlias(t *testing.T) {
	gb := func(v int32) *int32 { return &v }

	tests := []struct {
		name string
		args createPostgresArgs
		want int32
	}{
		{"render spelling", createPostgresArgs{DiskSizeGb: gb(40)}, 40},
		{"legacy spelling", createPostgresArgs{DiskSizeGB: gb(25)}, 25},
		{"render wins when both set", createPostgresArgs{DiskSizeGb: gb(40), DiskSizeGB: gb(25)}, 40},
		{"neither", createPostgresArgs{}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.args.diskSizeGBValue(); got != tc.want {
				t.Errorf("diskSizeGBValue() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMCPCreatePostgresDiskSizeGb(t *testing.T) {
	svc, cl := newService()
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	got := call("create_postgres", map[string]any{
		"version":    16,
		"name":       "disk-render",
		"plan":       "basic-1gb",
		"diskSizeGb": 40,
		"dryRun":     true,
	})
	if got["diskSizeGB"] != float64(40) {
		t.Fatalf("diskSizeGb dry-run preview diskSizeGB = %v, want 40", got["diskSizeGB"])
	}

	got = call("create_postgres", map[string]any{
		"version":    16,
		"name":       "disk-legacy",
		"plan":       "basic-1gb",
		"diskSizeGB": 25,
		"dryRun":     true,
	})
	if got["diskSizeGB"] != float64(25) {
		t.Fatalf("diskSizeGB dry-run preview = %v, want 25", got["diskSizeGB"])
	}

	got = call("create_postgres", map[string]any{
		"version":    16,
		"name":       "disk-both",
		"plan":       "basic-1gb",
		"diskSizeGb": 40,
		"diskSizeGB": 25,
		"dryRun":     true,
	})
	if got["diskSizeGB"] != float64(40) {
		t.Fatalf("both-set precedence preview = %v, want 40 (Render wins)", got["diskSizeGB"])
	}

	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d", n)
	}
}

// TestMCPCreatePostgresVersionAcceptsRendersNumber is w5/m145: Render's MCP
// server types create_postgres' version as a number, so an agent
// sends 16, not "16". Both reach the same request; a fractional or non-scalar
// value is refused by name.
func TestMCPCreatePostgresVersionAcceptsRendersNumber(t *testing.T) {
	svc, _ := newService()
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	for _, v := range []any{16, "16"} {
		got := call("create_postgres", map[string]any{"name": "ver-render", "plan": "basic-1gb", "version": v, "dryRun": true})
		if got["version"] != "16" {
			t.Fatalf("version %v (%T) preview = %v, want \"16\"", v, v, got["version"])
		}
	}
	if _, err := mcputil.NumberOrString("version", 16.5); err == nil {
		t.Fatal("a fractional version should be refused")
	}
}

// TestMCPCreatePostgresVersionRejectsOutOfRangeNumber is the regression for
// w34-routine/073: passing an out-of-range float64 like 1e30 or -1e30 must be
// refused as a bad request ("version is out of range") rather than overflowing
// int64 into "-9223372036854775808" / "9223372036854775807" inside
// POSTGRES_VERSION_UNKNOWN.
func TestMCPCreatePostgresVersionRejectsOutOfRangeNumber(t *testing.T) {
	svc, cl := newService()
	cs, cleanup := pgMCPSession(t, svc)
	defer cleanup()

	for _, tc := range []struct {
		name    string
		version float64
	}{
		{name: "1e30", version: 1e30},
		{name: "-1e30", version: -1e30},
		{name: "1e20", version: 1e20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "create_postgres",
				Arguments: map[string]any{
					"name":    "qa-ver-ovf",
					"plan":    "basic-256mb",
					"version": tc.version,
					"dryRun":  true,
				},
			})
			if err != nil {
				t.Fatalf("CallTool transport error: %v", err)
			}
			if !res.IsError {
				t.Fatalf("expected error result for version=%v, got success", tc.version)
			}
			var sb strings.Builder
			for _, c := range res.Content {
				if text, ok := c.(*mcp.TextContent); ok {
					sb.WriteString(text.Text)
				}
			}
			got := sb.String()
			if !strings.Contains(got, "version is out of range") {
				t.Fatalf("create_postgres(version=%v) error = %q, want substring %q", tc.version, got, "version is out of range")
			}
			if strings.Contains(got, "-9223372036854775808") || strings.Contains(got, "9223372036854775807") {
				t.Fatalf("create_postgres(version=%v) leaked overflowed int64 in error %q", tc.version, got)
			}
		})
	}

	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d", n)
	}
}
