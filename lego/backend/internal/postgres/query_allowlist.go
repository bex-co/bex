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
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// query_allowlist.go is query_render_postgres' IP allowlist check, as
// Render's server makes it since render-oss/render-mcp-server #301 (ac41a6c,
// pkg/postgres/egress.go and tools.go; w37/m944). Render's server queries
// over the database's external URL, so the allowlist applies to it: an empty
// list is refused before connecting, and a list that misses the server's
// address fails the connection, followed by advice naming what to allow.
// bex-api connects over the in-cluster URI, which no allowlist gates, so it
// answers both from the served list (core.EffectiveAllowList) instead of
// connecting. The rules of the database's environment and workspace apply to
// an external connection too, so each is checked the same way after the
// database's own. The sentences are Render's, except that they say whose
// allowlist refused, and name the bex Dashboard where Render's name the
// Render Dashboard: bex never calls itself Render. The database's Networking
// section is its Info page's Networking card, as on Render (w6/m1096).

// MCPEgressIPsEnv is bex-api's counterpart of Render's MCP_EGRESS_IPS: the
// addresses its MCP server connects to databases from, comma-separated. Since
// bex-api connects in-cluster, they are only the entries that admit it.
const MCPEgressIPsEnv = "BEX_MCP_EGRESS_IPS"

// mcpAllowlistLayer is one inbound IP allowlist an external connection to a
// database must pass, and how the sentences name it.
type mcpAllowlistLayer struct {
	its, the  string // whose it is: "its environment's", "the environment's"
	location  string // where the bex Dashboard edits it
	allowList []core.IPAllowListEntry
}

// mcpAllowlistLayers are the allowlists in force on db: its own as served,
// then its environment's and its workspace's when they restrict anyone. The
// front doors open a 0.0.0.0/0 in either to IPv6 sources too
// (sniproxy.ParseAllowList), so such a list restricts nobody. An empty list,
// projected as core.DenyAllCIDR, is read back as empty.
func mcpAllowlistLayers(db *appv1alpha1.Database) []mcpAllowlistLayer {
	layers := []mcpAllowlistLayer{{
		its:       "its",
		the:       "the database's",
		location:  "in the Networking section of the database's page in the bex Dashboard",
		allowList: core.EffectiveAllowList(db.Spec.Public, db.Spec.IPAllowList),
	}}
	for _, layer := range []mcpAllowlistLayer{
		{
			its:       "its environment's",
			the:       "the environment's",
			location:  "in the Networking section of the environment's settings in the bex Dashboard",
			allowList: core.AllowListFromCIDRs(db.Spec.EnvironmentIPAllowList),
		},
		{
			its:       "its workspace's",
			the:       "the workspace's",
			location:  "on the workspace's Network Access page in the bex Dashboard",
			allowList: core.AllowListFromCIDRs(db.Spec.WorkspaceIPAllowList),
		},
	} {
		if !core.AllowListRestricts(layer.allowList) {
			continue
		}
		if len(layer.allowList) == 1 && layer.allowList[0].CIDRBlock == core.DenyAllCIDR {
			layer.allowList = nil
		}
		layers = append(layers, layer)
	}
	return layers
}

// ParseMCPEgressIPs reads BEX_MCP_EGRESS_IPS as Render's EgressFromEnv reads
// MCP_EGRESS_IPS: empty means the addresses are unknown (nil), and anything
// but distinct plain IPv4 or IPv6 addresses is an error.
func ParseMCPEgressIPs(value string) ([]netip.Addr, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var ips []netip.Addr
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		ip, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not an IP address: %w", MCPEgressIPsEnv, entry, err)
		}
		if ip.Is4In6() || ip.Zone() != "" {
			return nil, fmt.Errorf("%s: %s must be a plain IPv4 or IPv6 address", MCPEgressIPsEnv, ip)
		}
		if slices.Contains(ips, ip) {
			return nil, fmt.Errorf("%s: %s is listed twice", MCPEgressIPsEnv, ip)
		}
		ips = append(ips, ip)
	}
	return ips, nil
}

// advice is Render's allowlistAdvice: what to add to the layer's allowlist so
// the MCP server can connect, or "" when there is nothing to add. With the
// addresses unknown (egress empty) only 0.0.0.0/0 is known to cover them;
// with them known, it names each one no entry covers.
func (l mcpAllowlistLayer) advice(egress []netip.Addr) string {
	if len(egress) == 0 {
		for _, entry := range l.allowList {
			if entry.CIDRBlock == "0.0.0.0/0" {
				return ""
			}
		}
		return "To query it, add the IP address this MCP server connects from to the allowlist " + l.location + ". " +
			"If the MCP server runs on your own machine, that is your public IP address."
	}
	var allowed []netip.Prefix
	for _, entry := range l.allowList {
		// An entry that isn't a CIDR block covers no address.
		if prefix, err := netip.ParsePrefix(entry.CIDRBlock); err == nil {
			allowed = append(allowed, prefix)
		}
	}
	var missing []string
	for _, ip := range egress {
		if !slices.ContainsFunc(allowed, func(prefix netip.Prefix) bool { return prefix.Contains(ip) }) {
			missing = append(missing, addrBlock(ip))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	advice := "To query it, add the following to the allowlist " + l.location + ": " + strings.Join(missing, ", ") + "."
	if len(missing) > 1 {
		advice += " The MCP server can connect from any address listed, so add all of them."
	}
	return advice
}

// addrBlock is the allowlist entry that admits ip alone: its /32 or /128.
func addrBlock(ip netip.Addr) string {
	return netip.PrefixFrom(ip, ip.BitLen()).String()
}

// mcpAllowlistNote is what query_render_postgres' description says of the
// allowlists, so an agent knows the entry a restricted database needs before
// a query is refused.
func mcpAllowlistNote(egress []netip.Addr) string {
	const levels = "The inbound IP allowlists of the database, its environment and its workspace apply: "
	if len(egress) == 0 {
		return levels + "if one of them blocks all external connections, the query is refused."
	}
	blocks := make([]string, 0, len(egress))
	for _, ip := range egress {
		blocks = append(blocks, addrBlock(ip))
	}
	return levels + "the query is refused unless each one that restricts access admits this MCP server, " +
		strings.Join(blocks, ", ") + "."
}

// refusal is what query_render_postgres answers when the layer does not admit
// the MCP server, or "" when it does. An empty allowlist is Render's
// externalAccessBlocked, answered before connecting. With the egress
// addresses known, one that misses any of them is Render's failed connection,
// its ipRestricted and its advice; bex makes no external connection, so where
// Render's server quotes pgx's error it names what refused. With them
// unknown, any other allowlist admits, since bex-api's own connection never
// crosses it.
func (l mcpAllowlistLayer) refusal(egress []netip.Addr) string {
	advice := l.advice(egress)
	switch {
	case len(l.allowList) == 0:
		return "This database blocks all external connections because " + l.its + " IP allowlist is empty, " +
			"so this tool can't reach it. " + advice
	case len(egress) > 0 && advice != "":
		return "Error connecting to database: refused by " + l.the + " IP allowlist\n\n" +
			"This database only accepts external connections from IP addresses on " + l.its + " allowlist, " +
			"which may not include the address this MCP server connects from. " + advice
	}
	return ""
}

// mcpAllowlistError is what query_render_postgres answers instead of querying
// db, or nil when every allowlist in force on it admits the MCP server. It
// speaks for the first that does not.
func (s *Service) mcpAllowlistError(db *appv1alpha1.Database) error {
	for _, layer := range mcpAllowlistLayers(db) {
		if refusal := layer.refusal(s.MCPEgressIPs); refusal != "" {
			return core.BadRequestSentence(refusal)
		}
	}
	return nil
}
