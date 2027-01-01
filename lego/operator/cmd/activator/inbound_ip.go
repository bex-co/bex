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

package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// admitsSource reports whether the App's inbound IP rules admit the request.
// The service's own rules, its environment's and its workspace's each have to
// (Render: "an inbound IP must be allowed by each level's rules"), and a level
// with no rules admits everyone.
//
// It decides as the middlewares on the App's own route do
// (ensureIPAllowListMiddlewares in internal/controller), on the same address:
// the one that connected to the edge, which the edge writes to X-Real-Ip over
// whatever the caller sent. Rules that cannot be judged admit nobody, and the
// error says why.
func admitsSource(app *appv1alpha1.App, r *http.Request) (bool, error) {
	own, ownErr := parseSourceRanges(app.Spec.EffectiveIPAllowListCIDRs())
	environment, environmentErr := parseSourceRanges(app.Spec.EnvironmentIPAllowList)
	workspace, workspaceErr := parseSourceRanges(app.Spec.WorkspaceIPAllowList)
	if err := errors.Join(ownErr, environmentErr, workspaceErr); err != nil {
		return false, err
	}
	if len(own)+len(environment)+len(workspace) == 0 {
		return true, nil
	}
	source, err := netip.ParseAddr(r.Header.Get("X-Real-Ip"))
	if err != nil {
		return false, err
	}
	return sniproxy.AllowLayers{Own: own, Environment: environment, Workspace: workspace}.Admits(source), nil
}

func parseSourceRanges(rules []string) ([]netip.Prefix, error) {
	ranges := make([]netip.Prefix, len(rules))
	for i, rule := range rules {
		var err error
		if ranges[i], err = parseSourceRange(rule); err != nil {
			return nil, err
		}
	}
	return ranges, nil
}

// parseSourceRange reads a rule as Traefik's ipAllowList reads a sourceRange: an
// address alone is a range of one, and an IPv4-mapped range is the IPv4 one. The
// datastores' sniproxy.ParseAllowList is stricter on how a rule is written, and
// its 0.0.0.0/0 admits IPv6 too, which an App's route does not.
func parseSourceRange(rule string) (netip.Prefix, error) {
	ip, bits := net.ParseIP(rule), 128
	if ip == nil {
		_, network, err := net.ParseCIDR(rule)
		if err != nil {
			return netip.Prefix{}, err
		}
		ones, size := network.Mask.Size()
		ip, bits = network.IP, 128-size+ones
	}
	addr, _ := netip.AddrFromSlice(ip.To16())
	if addr.Is4In6() {
		return netip.PrefixFrom(addr.Unmap(), bits-96), nil
	}
	return netip.PrefixFrom(addr, bits), nil
}

// writeForbidden answers a request that the inbound IP rules refuse with
// Render's documented 403 Forbidden and the body that the App's own route gives,
// with no routing tag and no cache directive.
func writeForbidden(w http.ResponseWriter, r *http.Request) {
	body := http.StatusText(http.StatusForbidden)
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusForbidden)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}
