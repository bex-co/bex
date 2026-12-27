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

package sandboxbroker

import (
	"path"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// NormalizeHost lowercases a hostname and strips whitespace and a trailing dot.
func NormalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

// HasCredentialForHost reports whether any enabled broker credential targets
// host by exact lowercase hostname match.
func HasCredentialForHost(creds []sandbox.BrokerCredential, host string) bool {
	target := NormalizeHost(host)
	if target == "" {
		return false
	}
	for _, c := range creds {
		if NormalizeHost(c.Domain) == target {
			return true
		}
	}
	return false
}

// matchCredentialPaths selects the single winning credential for an outbound
// HTTPS (port 443) request using Render's matching semantics (domain, methods,
// paths) and ADR122 D5's single-match non-combination rule: the earliest-created
// match wins, the id breaking ties (sandbox.CompareBrokerCredentials). overlap
// is true when at least two credentials matched the request. It cross-checks
// an optional raw/escaped path: when rawPath is non-empty and differs from
// reqPath (for example due to percent-encoded slashes %2f), any credential with
// non-empty Paths must match BOTH the decoded and escaped path forms so parser
// differentials between the broker and upstream cannot bypass path
// restrictions (ADR123 F3).
func matchCredentialPaths(creds []sandbox.BrokerCredential, host, method, reqPath, rawPath string) (*sandbox.BrokerCredential, bool) {
	target := NormalizeHost(host)
	if target == "" || len(creds) == 0 {
		return nil, false
	}
	normMethod := strings.ToUpper(strings.TrimSpace(method))
	cleanPath := normalizeRequestPath(reqPath)
	cleanRawPath := ""
	if rawPath != "" {
		cleanRawPath = normalizeRequestPath(rawPath)
	}

	ordered := creds
	if !slices.IsSortedFunc(creds, sandbox.CompareBrokerCredentials) {
		ordered = slices.Clone(creds)
		slices.SortFunc(ordered, sandbox.CompareBrokerCredentials)
	}

	var winner *sandbox.BrokerCredential
	for i := range ordered {
		c := &ordered[i]
		if NormalizeHost(c.Domain) != target {
			continue
		}
		if !matchMethod(c.Methods, normMethod) {
			continue
		}
		if !matchAnyPath(c.Paths, cleanPath) {
			continue
		}
		if cleanRawPath != "" && cleanRawPath != cleanPath && !matchAnyPath(c.Paths, cleanRawPath) {
			continue
		}
		if winner != nil {
			return winner, true
		}
		copyCred := *c
		winner = &copyCred
	}
	return winner, false
}

// matchMethod reports whether a credential with the methods list allowed
// covers normMethod. No list covers TRACE or TRACK, `[]` included, since their
// response carries the request back: they are forwarded without a credential
// (ADR122 D1).
func matchMethod(allowed []string, normMethod string) bool {
	if normMethod == "TRACE" || normMethod == "TRACK" {
		return false
	}
	if len(allowed) == 0 {
		return true
	}
	for _, m := range allowed {
		if strings.EqualFold(m, normMethod) {
			return true
		}
	}
	return false
}

func matchAnyPath(patterns []string, cleanPath string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, pat := range patterns {
		if matchCleanPath(pat, cleanPath) {
			return true
		}
	}
	return false
}

// normalizeRequestPath cleans a request path for matchCleanPath. raw is a
// url.URL's Path or EscapedPath, which never holds the query, so a `?` or `#`
// in it belongs to a segment and stays.
func normalizeRequestPath(raw string) string {
	if raw == "" {
		return "/"
	}
	if raw[0] != '/' {
		raw = "/" + raw
	}
	hadTrailingSlash := len(raw) > 1 && strings.HasSuffix(raw, "/")
	endsWithDot := strings.HasSuffix(raw, "/.") || strings.HasSuffix(raw, "/..")
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	if hadTrailingSlash && !endsWithDot && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

func splitPathSegments(p string) []string {
	if p == "/" {
		return nil
	}
	return strings.Split(p[1:], "/")
}

// matchCleanPath evaluates one Render credential path pattern against a request
// path that normalizeRequestPath cleaned (dot segments resolved against
// traversal).
//
// Semantics (Render Public OpenAPI):
//   - Pattern matches the entire absolute path.
//   - `*` matches exactly one nonempty path segment.
//   - `**` matches one or more nonempty path segments.
//   - Example: `/a/*` matches `/a/b`; `/a/**` matches `/a/b` and `/a/b/c`;
//     neither matches `/a`.
func matchCleanPath(pattern, cleanPath string) bool {
	if pattern == "" || pattern[0] != '/' {
		return false
	}
	patSegs := splitPathSegments(pattern)
	reqSegs := splitPathSegments(cleanPath)

	n, m := len(patSegs), len(reqSegs)
	// Rolling 1D DP: next[j] holds dp[i+1][j], cur[j] holds dp[i][j].
	next := make([]bool, m+1)
	cur := make([]bool, m+1)
	next[m] = true
	for i := n - 1; i >= 0; i-- {
		clear(cur)
		for j := m - 1; j >= 0; j-- {
			switch patSegs[i] {
			case "**":
				// One or more nonempty path segments.
				cur[j] = reqSegs[j] != "" && (next[j+1] || cur[j+1])
			case "*":
				// Exactly one nonempty path segment.
				cur[j] = reqSegs[j] != "" && next[j+1]
			default:
				cur[j] = patSegs[i] == reqSegs[j] && next[j+1]
			}
		}
		next, cur = cur, next
	}
	return next[0]
}

// AllowsDestination reports whether policy allows outbound HTTPS to host.
// Fails closed on deny-all or any unrecognized policy default.
func AllowsDestination(policy sandbox.NetworkPolicy, host string) bool {
	target := NormalizeHost(host)
	if target == "" {
		return false
	}
	switch policy.Default {
	case sandbox.NetworkPolicyAllowAll:
		return true
	case sandbox.NetworkPolicyDenyAll:
		return false
	case sandbox.NetworkPolicyAllowList:
		for _, rule := range policy.Rules {
			if rule.Protocol != "" && rule.Protocol != sandbox.NetworkPolicyProtocolHTTPS {
				continue
			}
			if matchAllowListDomain(rule.Domain, target) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// matchAllowListDomain matches Render's allow-list domain rules (matching
// sessionegress.SandboxAllowList): exact match, or a single leftmost `*.`
// wildcard label covering exactly one subdomain level and NOT the apex.
func matchAllowListDomain(pattern, host string) bool {
	pat := NormalizeHost(pattern)
	if pat == "" || host == "" {
		return false
	}
	if !strings.HasPrefix(pat, "*.") {
		return pat == host
	}
	suffix := pat[1:] // ".example.com"
	if !strings.HasSuffix(host, suffix) || len(host) <= len(suffix) {
		return false
	}
	label := host[:len(host)-len(suffix)]
	return label != "" && !strings.Contains(label, ".")
}
