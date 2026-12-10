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
// tools.go), with bex's dashboard and its Access control section in place of
// the Render Dashboard's Networking section (w37/m944). Written out here so a
// change to the sentences the code builds fails these tests.
const (
	wantBlocked       = "This database blocks all external connections because its IP allowlist is empty, so this tool can't reach it. "
	wantRestricted    = "This database only accepts external connections from IP addresses on its allowlist, which may not include the address this MCP server connects from. "
	wantUnknownAdvice = "To query it, add the IP address this MCP server connects from to the allowlist " +
		"in the Access control section of the database's page in the bex Dashboard. " +
		"If the MCP server runs on your own machine, that is your public IP address."
	wantFixedPrefix = "To query it, add the following to the allowlist " +
		"in the Access control section of the database's page in the bex Dashboard: "
	wantFixedSuffix = ". The MCP server can connect from any address listed, so add all of them."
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
		if got := mcpAllowlistAdvice(addrs(t, tc.egress...), tc.allowList); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// setDatabaseAccess sets a seeded database's external access as a write of
// public and ipAllowList leaves it.
func setDatabaseAccess(t *testing.T, svc *Service, name string, public bool, cidrs ...string) {
	t.Helper()
	ctx := context.Background()
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Public = public
	db.Spec.IPAllowList = core.AllowListToSpec(allowEntries(cidrs...))
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
}

// TestMCPQueryHonorsAllowlist pins the definition of done over the real MCP
// registration: an empty served allowlist is refused in Render's words and
// runs no SQL; with BEX_MCP_EGRESS_IPS set, an allowlist that misses one of
// its addresses is Render's failed connection naming the missing blocks and
// runs no SQL; every other database answers rows, as before.
func TestMCPQueryHonorsAllowlist(t *testing.T) {
	const rows = `[{"one":1}]`
	both := []string{"203.0.113.7", "2001:db8::7"}
	for _, tc := range []struct {
		name   string
		egress []string
		public bool
		cidrs  []string
		want   string // the tool error, or rows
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService()
			svc.MCPEgressIPs = addrs(t, tc.egress...)
			seedDatabaseAt(t, svc, "acl-db", "postgres://resolved/uri")
			setDatabaseAccess(t, svc, "acl-db", tc.public, tc.cidrs...)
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
// counterpart; they still query a private database and one whose allowlist
// misses BEX_MCP_EGRESS_IPS.
func TestSQLConsoleIgnoresMCPAllowlist(t *testing.T) {
	for _, cidrs := range [][]string{nil, {"198.51.100.0/24"}} {
		svc, _ := newService()
		svc.MCPEgressIPs = addrs(t, "203.0.113.7")
		seedDatabaseAt(t, svc, "console-db", "postgres://resolved/uri")
		setDatabaseAccess(t, svc, "console-db", len(cidrs) > 0, cidrs...)
		ran := false
		svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
			ran = true
			return QueryResult{Columns: []string{"one"}, Rows: [][]any{{int64(1)}}, RowCount: 1}, nil
		}
		if _, err := svc.ExecuteQuery(context.Background(), "console-db", "SELECT 1", false); err != nil || !ran {
			t.Fatalf("allowlist %v: ExecuteQuery = %v (executor ran=%v), want rows", cidrs, err, ran)
		}
	}
}

// TestMCPQueryAllowlistIntegration is the definition of done against a real
// PostgreSQL (BEX_TEST_DB_URI): the same database is refused while private
// and while its allowlist misses a known egress address, and answers its rows
// once 0.0.0.0/0 is allowed with the addresses unknown, as production runs.
func TestMCPQueryAllowlistIntegration(t *testing.T) {
	uri := testDBURI(t)
	svc, _ := newService()
	seedDatabaseAt(t, svc, "live-acl-db", uri)
	query := func(egress []string) string {
		t.Helper()
		svc.MCPEgressIPs = addrs(t, egress...)
		return mcpQueryText(t, mcpQueryWire(t, svc, `{"postgresId":"live-acl-db","sql":"SELECT 41 + 1 AS answer"}`))
	}

	setDatabaseAccess(t, svc, "live-acl-db", false)
	if got := query(nil); got != wantBlocked+wantUnknownAdvice {
		t.Fatalf("private => %q", got)
	}
	setDatabaseAccess(t, svc, "live-acl-db", true, "203.0.113.0/24")
	if got := query([]string{"203.0.113.7", "2001:db8::7"}); got != "Error connecting to database: refused by the database's IP allowlist\n\n"+
		wantRestricted+wantFixedPrefix+"2001:db8::7/128." {
		t.Fatalf("missed egress address => %q", got)
	}
	setDatabaseAccess(t, svc, "live-acl-db", true, "0.0.0.0/0")
	if got := query(nil); got != `[{"answer":42}]` {
		t.Fatalf("0.0.0.0/0 => %q, want the row", got)
	}
}
