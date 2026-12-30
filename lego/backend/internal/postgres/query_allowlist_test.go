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
	"net/netip"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's texts at render-mcp-server ac41a6c (pkg/postgres/egress.go,
// tools.go), with the bex Dashboard in place of the Render Dashboard (w37/m944;
// the database's Networking section since w6/m1096). Written out here so a
// change to the sentences the code builds fails these tests.
const (
	wantBlocked       = "This database blocks all external connections because its IP allowlist is empty, so this tool can't reach it. "
	wantRestricted    = "This database only accepts external connections from IP addresses on its allowlist, which may not include the address this MCP server connects from. "
	wantUnknownAdvice = "To query it, add the IP address this MCP server connects from to the allowlist " +
		"in the Networking section of the database's page in the bex Dashboard. " +
		"If the MCP server runs on your own machine, that is your public IP address."
	wantFixedPrefix = "To query it, add the following to the allowlist " +
		"in the Networking section of the database's page in the bex Dashboard: "
	wantFixedSuffix = ". The MCP server can connect from any address listed, so add all of them."

	// The same texts for the environment's and the workspace's rules.
	wantEnvironmentBlocked      = "This database blocks all external connections because its environment's IP allowlist is empty, so this tool can't reach it. "
	wantEnvironmentRestricted   = "Error connecting to database: refused by the environment's IP allowlist\n\nThis database only accepts external connections from IP addresses on its environment's allowlist, which may not include the address this MCP server connects from. "
	wantEnvironmentFixedPrefix  = "To query it, add the following to the allowlist in the Networking section of the environment's settings in the bex Dashboard: "
	wantEnvironmentUnknownAddrs = "To query it, add the IP address this MCP server connects from to the allowlist " +
		"in the Networking section of the environment's settings in the bex Dashboard. " +
		"If the MCP server runs on your own machine, that is your public IP address."
	wantWorkspaceBlocked      = "This database blocks all external connections because its workspace's IP allowlist is empty, so this tool can't reach it. "
	wantWorkspaceRestricted   = "Error connecting to database: refused by the workspace's IP allowlist\n\nThis database only accepts external connections from IP addresses on its workspace's allowlist, which may not include the address this MCP server connects from. "
	wantWorkspaceFixedPrefix  = "To query it, add the following to the allowlist on the workspace's Network Access page in the bex Dashboard: "
	wantWorkspaceUnknownAddrs = "To query it, add the IP address this MCP server connects from to the allowlist " +
		"on the workspace's Network Access page in the bex Dashboard. " +
		"If the MCP server runs on your own machine, that is your public IP address."
)

func addrs(t *testing.T, ips ...string) []netip.Addr {
	t.Helper()
	out := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		out = append(out, netip.MustParseAddr(ip))
	}
	return out
}

func allowEntries(cidrs ...string) []core.IPAllowListEntry {
	out := make([]core.IPAllowListEntry, 0, len(cidrs))
	for _, cidr := range cidrs {
		out = append(out, core.IPAllowListEntry{CIDRBlock: cidr})
	}
	return out
}

// TestParseMCPEgressIPs is Render's TestEgressFromEnv for BEX_MCP_EGRESS_IPS:
// unset or blank is unknown, a list keeps its order, and anything but distinct
// plain addresses is an error naming the setting.
func TestParseMCPEgressIPs(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    []string
		wantErr string
	}{
		{value: ""},
		{value: "  "},
		{value: "192.0.2.1", want: []string{"192.0.2.1"}},
		{value: " 192.0.2.2 , 192.0.2.1,2001:db8::1 ", want: []string{"192.0.2.2", "192.0.2.1", "2001:db8::1"}},
		{value: "192.0.2.1,db.example.com", wantErr: `BEX_MCP_EGRESS_IPS: "db.example.com" is not an IP address`},
		{value: "192.0.2.0/24", wantErr: `BEX_MCP_EGRESS_IPS: "192.0.2.0/24" is not an IP address`},
		{value: "192.0.2.1,", wantErr: `BEX_MCP_EGRESS_IPS: "" is not an IP address`},
		{value: "::ffff:192.0.2.1", wantErr: "BEX_MCP_EGRESS_IPS: ::ffff:192.0.2.1 must be a plain IPv4 or IPv6 address"},
		{value: "fe80::1%eth0", wantErr: "BEX_MCP_EGRESS_IPS: fe80::1%eth0 must be a plain IPv4 or IPv6 address"},
		{value: "192.0.2.1,192.0.2.2, 192.0.2.1", wantErr: "BEX_MCP_EGRESS_IPS: 192.0.2.1 is listed twice"},
		{value: "2001:db8::7,2001:DB8:0::7", wantErr: "BEX_MCP_EGRESS_IPS: 2001:db8::7 is listed twice"},
	} {
		got, err := ParseMCPEgressIPs(tc.value)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || got != nil {
				t.Errorf("%q => %v, %v; want error %q", tc.value, got, err, tc.wantErr)
			}
			continue
		}
		if err != nil || !slices.Equal(got, addrs(t, tc.want...)) {
			t.Errorf("%q => %v, %v; want %v", tc.value, got, err, tc.want)
		}
	}
}

// TestMCPAllowlistAdvice is Render's TestEgressAllowlistAdvice: unknown
// addresses are covered only by 0.0.0.0/0; known ones are named, as /32 or
// /128 blocks in their configured order, unless an entry covers them.
func TestMCPAllowlistAdvice(t *testing.T) {
	three := []string{"192.0.2.1", "192.0.2.2", "198.51.100.7"}
	for _, tc := range []struct {
		name      string
		egress    []string
		allowList []core.IPAllowListEntry
		want      string
	}{
		{"unknown, restricted", nil, allowEntries("203.0.113.0/24"), wantUnknownAdvice},
		{"unknown, empty", nil, nil, wantUnknownAdvice},
		{"unknown, open", nil, allowEntries("0.0.0.0/0"), ""},
		{"unknown, open after others", nil, allowEntries("203.0.113.0/24", "0.0.0.0/0"), ""},
		{"unknown, bex's unrestricted pair", nil, core.UnrestrictedAllowList(), ""},
		{"none covered", three, allowEntries("203.0.113.0/24"), wantFixedPrefix + "192.0.2.1/32, 192.0.2.2/32, 198.51.100.7/32" + wantFixedSuffix},
		{"empty covers nothing", three, nil, wantFixedPrefix + "192.0.2.1/32, 192.0.2.2/32, 198.51.100.7/32" + wantFixedSuffix},
		{"one covered by its own entry", three, allowEntries("203.0.113.0/24", "192.0.2.2/32"), wantFixedPrefix + "192.0.2.1/32, 198.51.100.7/32" + wantFixedSuffix},
		{"two covered by a wider entry", three, allowEntries("192.0.2.0/24"), wantFixedPrefix + "198.51.100.7/32."},
		{"just outside an entry", []string{"192.0.2.127", "192.0.2.128"}, allowEntries("192.0.2.0/25"), wantFixedPrefix + "192.0.2.128/32."},
		{"all covered across entries", three, allowEntries("192.0.2.0/24", "198.51.100.7/32"), ""},
		{"all covered by an open entry", three, allowEntries("0.0.0.0/0"), ""},
		{"not a CIDR block covers nothing", []string{"192.0.2.1"}, allowEntries("192.0.2.1", "office"), wantFixedPrefix + "192.0.2.1/32."},
		{"IPv6 outside an open IPv4 entry", []string{"192.0.2.1", "2001:db8::1"}, allowEntries("0.0.0.0/0"), wantFixedPrefix + "2001:db8::1/128."},
		{"IPv6 inside bex's unrestricted pair", []string{"192.0.2.1", "2001:db8::1"}, core.UnrestrictedAllowList(), ""},
	} {
		layer := mcpAllowlistLayer{location: "in the Networking section of the database's page in the bex Dashboard", allowList: tc.allowList}
		if got := layer.advice(addrs(t, tc.egress...)); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// TestMCPQueryDescriptionNamesTheEntry: the tool says that the allowlists
// apply, and with the addresses known names the entries a restricted database
// needs, so an agent can ask for them before a query is refused.
func TestMCPQueryDescriptionNamesTheEntry(t *testing.T) {
	const levels = "The inbound IP allowlists of the database, its environment and its workspace apply: "
	for _, tc := range []struct {
		egress []string
		want   string
	}{
		{nil, levels + "if one of them blocks all external connections, the query is refused."},
		{[]string{"203.0.113.7"}, levels + "the query is refused unless each one that restricts access admits this MCP server, 203.0.113.7/32."},
		{[]string{"203.0.113.7", "2001:db8::7"}, levels + "the query is refused unless each one that restricts access admits this MCP server, 203.0.113.7/32, 2001:db8::7/128."},
	} {
		svc, _ := newService()
		svc.MCPEgressIPs = addrs(t, tc.egress...)
		if got := advertisedQueryTool(t, svc).Description; !strings.HasSuffix(got, " "+tc.want) {
			t.Errorf("egress %v: description %q, want it to end %q", tc.egress, got, tc.want)
		}
	}
}

// setDatabaseAccess sets a seeded database's external access as a write of
// public and ipAllowList leaves it.
func setDatabaseAccess(t *testing.T, svc *Service, name string, public bool, cidrs ...string) {
	t.Helper()
	updateDatabaseSpec(t, svc, name, func(spec *appv1alpha1.DatabaseSpec) {
		spec.Public = public
		spec.IPAllowList = core.AllowListToSpec(allowEntries(cidrs...))
	})
}

// setDatabaseLayers projects a seeded database's environment and workspace
// rules as their fan-outs do: nil is no layer, an empty list the placeholder.
func setDatabaseLayers(t *testing.T, svc *Service, name string, environment, workspace []string) {
	t.Helper()
	layer := func(cidrs []string) []string {
		if cidrs == nil {
			return nil
		}
		return core.EnvironmentLayerCIDRs(allowEntries(cidrs...))
	}
	updateDatabaseSpec(t, svc, name, func(spec *appv1alpha1.DatabaseSpec) {
		spec.EnvironmentIPAllowList = layer(environment)
		spec.WorkspaceIPAllowList = layer(workspace)
	})
}

func updateDatabaseSpec(t *testing.T, svc *Service, name string, change func(*appv1alpha1.DatabaseSpec)) {
	t.Helper()
	ctx := context.Background()
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &db); err != nil {
		t.Fatal(err)
	}
	change(&db.Spec)
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
}

// TestMCPQueryHonorsAllowlist pins the definition of done over the real MCP
// registration: an empty served allowlist is refused in Render's words and
// runs no SQL; with BEX_MCP_EGRESS_IPS set, an allowlist that misses one of
// its addresses is Render's failed connection naming the missing blocks and
// runs no SQL; every other database answers rows, as before. The rules of the
// database's environment and workspace are held to the same, whatever its own
// allow, and the refusal says whose they are.
func TestMCPQueryHonorsAllowlist(t *testing.T) {
	const rows = `[{"one":1}]`
	both := []string{"203.0.113.7", "2001:db8::7"}
	for _, tc := range []struct {
		name   string
		egress []string
		public bool
		cidrs  []string
		// environment and workspace are those levels' rules: nil when the
		// database has none from there, empty when they block everyone.
		environment, workspace []string
		want                   string // the tool error, or rows
	}{
		{name: "private", want: wantBlocked + wantUnknownAdvice},
		{name: "public with no saved rules", public: true, want: rows},
		{name: "0.0.0.0/0", public: true, cidrs: []string{"0.0.0.0/0"}, want: rows},
		{name: "restricted, addresses unknown", public: true, cidrs: []string{"203.0.113.0/24"}, want: rows},
		{name: "private, addresses known", egress: both, want: wantBlocked + wantFixedPrefix + "203.0.113.7/32, 2001:db8::7/128" + wantFixedSuffix},
		{
			name: "one address missed", egress: both, public: true, cidrs: []string{"203.0.113.0/24"},
			want: "Error connecting to database: refused by the database's IP allowlist\n\n" + wantRestricted + wantFixedPrefix + "2001:db8::7/128.",
		},
		{
			name: "every address missed", egress: both, public: true, cidrs: []string{"198.51.100.0/24"},
			want: "Error connecting to database: refused by the database's IP allowlist\n\n" + wantRestricted + wantFixedPrefix + "203.0.113.7/32, 2001:db8::7/128" + wantFixedSuffix,
		},
		{name: "every address covered", egress: both, public: true, cidrs: []string{"203.0.113.0/24", "2001:db8::/32"}, want: rows},
		{name: "0.0.0.0/0 with an IPv6 address known", egress: both, public: true, cidrs: []string{"0.0.0.0/0"},
			want: "Error connecting to database: refused by the database's IP allowlist\n\n" + wantRestricted + wantFixedPrefix + "2001:db8::7/128."},
		{name: "public with no saved rules, addresses known", egress: both, public: true, want: rows},

		{name: "environment blocks everyone", public: true, environment: []string{}, want: wantEnvironmentBlocked + wantEnvironmentUnknownAddrs},
		{name: "workspace blocks everyone", public: true, workspace: []string{}, want: wantWorkspaceBlocked + wantWorkspaceUnknownAddrs},
		{
			name: "environment blocks everyone, addresses known", egress: both, public: true, environment: []string{},
			want: wantEnvironmentBlocked + wantEnvironmentFixedPrefix + "203.0.113.7/32, 2001:db8::7/128" + wantFixedSuffix,
		},
		{
			name: "workspace blocks everyone, addresses known", egress: both, public: true, workspace: []string{},
			want: wantWorkspaceBlocked + wantWorkspaceFixedPrefix + "203.0.113.7/32, 2001:db8::7/128" + wantFixedSuffix,
		},
		{
			name: "environment misses one address", egress: both, public: true, environment: []string{"203.0.113.0/24"},
			want: wantEnvironmentRestricted + wantEnvironmentFixedPrefix + "2001:db8::7/128.",
		},
		{
			name: "workspace misses one address", egress: both, public: true, workspace: []string{"2001:db8::/32"},
			want: wantWorkspaceRestricted + wantWorkspaceFixedPrefix + "203.0.113.7/32.",
		},
		{
			name: "the database's own rules admit, the workspace's do not", egress: both, public: true, cidrs: []string{"203.0.113.0/24", "2001:db8::/32"},
			environment: []string{"0.0.0.0/0", "::/0"}, workspace: []string{"198.51.100.0/24"},
			want: wantWorkspaceRestricted + wantWorkspaceFixedPrefix + "203.0.113.7/32, 2001:db8::7/128" + wantFixedSuffix,
		},
		{name: "private is refused for its own list first", environment: []string{}, workspace: []string{}, want: wantBlocked + wantUnknownAdvice},
		{name: "environment is refused before workspace", public: true, environment: []string{}, workspace: []string{}, want: wantEnvironmentBlocked + wantEnvironmentUnknownAddrs},
		{name: "both restricted, addresses unknown", public: true, environment: []string{"203.0.113.0/24"}, workspace: []string{"198.51.100.0/24"}, want: rows},
		{
			name: "every address covered at each level", egress: both, public: true, cidrs: []string{"203.0.113.7/32", "2001:db8::7/128"},
			environment: []string{"203.0.113.0/24", "2001:db8::/32"}, workspace: []string{"0.0.0.0/0", "::/0"}, want: rows,
		},
		// The front doors let a 0.0.0.0/0 at these levels admit IPv6 too.
		{name: "0.0.0.0/0 alone at both levels", egress: both, public: true, environment: []string{"0.0.0.0/0"}, workspace: []string{"0.0.0.0/0"}, want: rows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService()
			svc.MCPEgressIPs = addrs(t, tc.egress...)
			seedDatabaseAt(t, svc, "acl-db", "postgres://resolved/uri")
			setDatabaseAccess(t, svc, "acl-db", tc.public, tc.cidrs...)
			setDatabaseLayers(t, svc, "acl-db", tc.environment, tc.workspace)
			ran := false
			svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
				ran = true
				return QueryResult{Columns: []string{"one"}, Rows: [][]any{{int64(1)}}, RowCount: 1}, nil
			}

			res := mcpQueryWire(t, svc, `{"postgresId":"acl-db","sql":"SELECT 1 AS one"}`)
			got := mcpQueryText(t, res)
			if got != tc.want {
				t.Fatalf("text\n got %q\nwant %q", got, tc.want)
			}
			if refused := tc.want != rows; refused != (string(res["isError"]) == "true") || refused == ran {
				t.Fatalf("isError=%s executor ran=%v, want refused=%v", res["isError"], ran, refused)
			}
		})
	}
}

// TestMCPAllowlistRefusalPrecedesAvailability: Render's server reads the
// allowlist before it connects, so a private database that is also suspended
// answers the allowlist refusal, not the unavailable one.
func TestMCPAllowlistRefusalPrecedesAvailability(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "asleep-db", "postgres://resolved/uri")
	setDatabaseAccess(t, svc, "asleep-db", false)
	ctx := context.Background()
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, types.NamespacedName{Namespace: "default", Name: "asleep-db"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Suspended = true
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Query(ctx, "asleep-db", "SELECT 1"); err == nil || err.Error() != wantBlocked+wantUnknownAdvice {
		t.Fatalf("Query = %v, want the allowlist refusal", err)
	}
}

// TestSQLConsoleIgnoresMCPAllowlist: the dashboard SQL console and its REST
// and GraphQL backing (ExecuteQuery) are bex extensions with no Render
// counterpart; they still query a private database, one whose allowlist
// misses BEX_MCP_EGRESS_IPS, and one whose environment and workspace block
// everyone.
func TestSQLConsoleIgnoresMCPAllowlist(t *testing.T) {
	for _, tc := range []struct{ cidrs, environment, workspace []string }{
		{},
		{cidrs: []string{"198.51.100.0/24"}},
		{cidrs: []string{"0.0.0.0/0"}, environment: []string{}, workspace: []string{}},
	} {
		svc, _ := newService()
		svc.MCPEgressIPs = addrs(t, "203.0.113.7")
		seedDatabaseAt(t, svc, "console-db", "postgres://resolved/uri")
		setDatabaseAccess(t, svc, "console-db", len(tc.cidrs) > 0, tc.cidrs...)
		setDatabaseLayers(t, svc, "console-db", tc.environment, tc.workspace)
		ran := false
		svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
			ran = true
			return QueryResult{Columns: []string{"one"}, Rows: [][]any{{int64(1)}}, RowCount: 1}, nil
		}
		if _, err := svc.ExecuteQuery(context.Background(), "console-db", "SELECT 1", false); err != nil || !ran {
			t.Fatalf("%+v: ExecuteQuery = %v (executor ran=%v), want rows", tc, err, ran)
		}
	}
}

// TestMCPQueryAllowlistIntegration is the definition of done against a real
// PostgreSQL (BEX_TEST_DB_URI), with one address known, as production runs:
// the same database is refused while private and while its allowlist misses
// the address, names the entry to add, and answers its rows once that entry is
// added. One open to everyone answers them with the address known or not.
func TestMCPQueryAllowlistIntegration(t *testing.T) {
	uri := testDBURI(t)
	svc, _ := newService()
	seedDatabaseAt(t, svc, "live-acl-db", uri)
	const (
		row   = `[{"answer":42}]`
		entry = "203.0.113.7/32"
	)
	known := []string{"203.0.113.7"}
	for _, step := range []struct {
		name   string
		egress []string
		public bool
		cidrs  []string
		want   string
	}{
		{"private", known, false, nil, wantBlocked + wantFixedPrefix + entry + "."},
		{"restricted", known, true, []string{"198.51.100.0/24"},
			"Error connecting to database: refused by the database's IP allowlist\n\n" + wantRestricted + wantFixedPrefix + entry + "."},
		{"the entry added", known, true, []string{"198.51.100.0/24", entry}, row},
		{"open to everyone", known, true, []string{"0.0.0.0/0"}, row},
		{"no saved rules", known, true, nil, row},
		{"private, address unknown", nil, false, nil, wantBlocked + wantUnknownAdvice},
		{"open to everyone, address unknown", nil, true, []string{"0.0.0.0/0"}, row},
	} {
		svc.MCPEgressIPs = addrs(t, step.egress...)
		setDatabaseAccess(t, svc, "live-acl-db", step.public, step.cidrs...)
		if got := mcpQueryText(t, mcpQueryWire(t, svc, `{"postgresId":"live-acl-db","sql":"SELECT 41 + 1 AS answer"}`)); got != step.want {
			t.Fatalf("%s\n got %q\nwant %q", step.name, got, step.want)
		}
	}
}
