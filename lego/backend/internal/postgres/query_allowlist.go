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
// connecting. The sentences are Render's, except that they name bex's
// dashboard and its Access control section where Render's name the Render
// Dashboard and its Networking section: bex never calls itself Render.

// MCPEgressIPsEnv is bex-api's counterpart of Render's MCP_EGRESS_IPS: the
// addresses its MCP server connects to databases from, comma-separated.
const MCPEgressIPsEnv = "BEX_MCP_EGRESS_IPS"

const (
	mcpAllowlistLocation = "in the Access control section of the database's page in the bex Dashboard"
	// mcpExternalAccessBlocked is Render's externalAccessBlocked.
	mcpExternalAccessBlocked = "This database blocks all external connections because its IP allowlist is empty, " +
		"so this tool can't reach it."
	// mcpIPRestricted is Render's ipRestricted, which follows a failed
	// connection's error.
	mcpIPRestricted = "This database only accepts external connections from IP addresses on its allowlist, " +
		"which may not include the address this MCP server connects from."
	// mcpAllowlistRefusal stands where Render's server quotes pgx's connection
	// error: bex makes no external connection, so it names what refused it.
	mcpAllowlistRefusal = "refused by the database's IP allowlist"
)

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

// mcpAllowlistAdvice is Render's allowlistAdvice: what to add to allowList so
// the MCP server can connect, or "" when there is nothing to add. With the
// addresses unknown (egress empty) only 0.0.0.0/0 is known to cover them;
// with them known, it names each one no entry covers.
func mcpAllowlistAdvice(egress []netip.Addr, allowList []core.IPAllowListEntry) string {
	if len(egress) == 0 {
		for _, entry := range allowList {
			if entry.CIDRBlock == "0.0.0.0/0" {
				return ""
			}
		}
		return "To query it, add the IP address this MCP server connects from to the allowlist " + mcpAllowlistLocation + ". " +
			"If the MCP server runs on your own machine, that is your public IP address."
	}
	var allowed []netip.Prefix
	for _, entry := range allowList {
		// An entry that isn't a CIDR block covers no address.
		if prefix, err := netip.ParsePrefix(entry.CIDRBlock); err == nil {
			allowed = append(allowed, prefix)
		}
	}
	var missing []string
	for _, ip := range egress {
		if !slices.ContainsFunc(allowed, func(prefix netip.Prefix) bool { return prefix.Contains(ip) }) {
			missing = append(missing, netip.PrefixFrom(ip, ip.BitLen()).String())
		}
	}
	if len(missing) == 0 {
		return ""
	}
	advice := "To query it, add the following to the allowlist " + mcpAllowlistLocation + ": " + strings.Join(missing, ", ") + "."
	if len(missing) > 1 {
		advice += " The MCP server can connect from any address listed, so add all of them."
	}
	return advice
}

// mcpAllowlistError is what query_render_postgres answers instead of
// querying db, or nil when its allowlist admits the MCP server. An empty
// served list is Render's refusal before connecting. With the egress
// addresses known, a list that misses any of them is Render's failed
// connection and its advice; with them unknown, any other list admits, since
// bex-api's own connection never crosses it.
func (s *Service) mcpAllowlistError(db *appv1alpha1.Database) error {
	allowList := core.EffectiveAllowList(db.Spec.Public, db.Spec.IPAllowList)
	advice := mcpAllowlistAdvice(s.MCPEgressIPs, allowList)
	switch {
	case len(allowList) == 0:
		return core.BadRequestSentence(mcpExternalAccessBlocked + " " + advice)
	case len(s.MCPEgressIPs) > 0 && advice != "":
		return core.BadRequestSentence("Error connecting to database: " + mcpAllowlistRefusal + "\n\n" + mcpIPRestricted + " " + advice)
	}
	return nil
}
