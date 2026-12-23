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

package metrics

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m869 t003: a router name carries its host, so a service's Prometheus
// reads that selected only its current Ingress's names lost the traffic a
// removed custom domain or a disabled onbex.co subdomain had served, and with
// no name left its WebSocket bytes too, while the bill kept them. Every
// reader now takes each name the service had in its window.

const routedID = "srv-d0000000000000000869"

// Router names the fixture's Ingress produces now and had before.
const (
	liveRouter = "default-web-web-onbex-co@kubernetes"
	// liveWebRouter is liveRouter's web-entrypoint sibling, which the live
	// Ingress also produces (core.traefikWebEntrypoint).
	liveWebRouter = "web-default-web-web-onbex-co@kubernetes"
	removedRouter = "websecure-default-web-shop-qa-example-com@kubernetes"
)

// routerHistoryFake answers AppRouterNamesSince from router → when it was
// seen gone (zero: current), as the store does.
type routerHistoryFake struct {
	gone map[string]time.Time
	err  error
	ids  []string
}

func (f *routerHistoryFake) AppRouterNamesSince(_ context.Context, id string, since time.Time) ([]string, error) {
	f.ids = append(f.ids, id)
	var out []string
	for router, gone := range f.gone {
		if gone.IsZero() || !gone.Before(since) {
			out = append(out, router)
		}
	}
	slices.Sort(out)
	return out, f.err
}

// removedHostService is a web service whose custom domain went two hours ago.
// subdomainOn says whether its onbex.co subdomain still serves: off, no host
// is left and it has no Ingress. Every Prometheus read records its routers.
func removedHostService(subdomainOn bool) (*Service, *routerHistoryFake, *[]RequestMetricsRequest) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: retentionTea, core.LabelAppID: routedID}
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Expose = true
	objs := []client.Object{app}
	history := &routerHistoryFake{gone: map[string]time.Time{removedRouter: retentionNow.Add(-2 * time.Hour)}}
	if subdomainOn {
		objs = append(objs, ingressFor("web", "web", "web.onbex.co"))
		history.gone[liveRouter] = time.Time{}
	} else {
		app.Spec.SubdomainPolicy = appv1alpha1.SubdomainPolicyDisabled
		history.gone[liveRouter] = retentionNow.Add(-90 * time.Minute)
	}
	got := &[]RequestMetricsRequest{}
	svc := newService(nil, func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		*got = append(*got, req)
		return []MetricSeries{{Points: []MetricPoint{{Timestamp: rfc(req.End), Value: 1}}}}, nil
	}, objs...)
	svc.Clock = func() time.Time { return retentionNow }
	svc.RouterHistory = history
	return svc, history, got
}

// specSources are the egress sources a read's specs select.
func specSources(specs []egressquery.Spec) []egressquery.Source {
	var out []egressquery.Source
	for _, spec := range specs {
		out = append(out, spec.Source)
	}
	return out
}

func TestRemovedHostsTrafficStaysInEveryReader(t *testing.T) {
	threeHours := url.Values{"resource": {"web"}, "startTime": {rfc(retentionNow.Add(-3 * time.Hour))}, "endTime": {rfc(retentionNow)}}.Encode()
	lastHour := url.Values{"resource": {"web"}, "startTime": {rfc(retentionNow.Add(-time.Hour))}, "endTime": {rfc(retentionNow)}}.Encode()
	readers := map[string]func(*testing.T, *Service, string){
		"bandwidth": func(t *testing.T, svc *Service, window string) {
			restOK(t, svc, "/v1/metrics/bandwidth?"+window)
		},
		"bandwidth-sources": func(t *testing.T, svc *Service, window string) {
			restOK(t, svc, "/v1/metrics/bandwidth-sources?"+window)
		},
		"http-requests (Prometheus)": func(t *testing.T, svc *Service, window string) {
			restOK(t, svc, "/v1/metrics/http-requests?"+window)
		},
		"http-latency (Prometheus)": func(t *testing.T, svc *Service, window string) {
			restOK(t, svc, "/v1/metrics/http-latency?quantile=0.95&"+window)
		},
	}
	for _, subdomainOn := range []bool{true, false} {
		state := map[bool]string{true: "domain removed", false: "subdomain disabled too"}[subdomainOn]
		for name, read := range readers {
			t.Run(state+"/"+name, func(t *testing.T) {
				svc, history, got := removedHostService(subdomainOn)
				read(t, svc, threeHours)
				if len(*got) == 0 {
					t.Fatal("no Prometheus read")
				}
				for _, req := range *got {
					if !slices.Contains(req.Routers, removedRouter) || !slices.Contains(req.Routers, liveRouter) {
						t.Fatalf("read routers %v, want the removed domain's %s beside %s", req.Routers, removedRouter, liveRouter)
					}
				}
				if len(history.ids) == 0 || history.ids[0] != routedID {
					t.Fatalf("history read for %v, want the service id %s", history.ids, routedID)
				}
				// A window after the domain went does not name it.
				*got = nil
				read(t, svc, lastHour)
				for _, req := range *got {
					if slices.Contains(req.Routers, removedRouter) {
						t.Fatalf("a window after the removal read routers %v", req.Routers)
					}
				}
			})
		}
	}

	// With no host left, the read still has the HTTP and WebSocket sources
	// the service had: no router name used to drop both (egressquery.App).
	svc, _, got := removedHostService(false)
	restOK(t, svc, "/v1/metrics/bandwidth?"+threeHours)
	if sources := specSources(bandwidthSpecs((*got)[0])); !slices.Contains(sources, egressquery.HTTP) || !slices.Contains(sources, egressquery.WebSocket) {
		t.Fatalf("bandwidth sources %v, want http and websocket beside direct", sources)
	}
}

// Month-to-date bandwidth reads the month with every router name the service
// had in it, so the figure keeps what the usage meter billed before the host
// went (the meter reads each hour with the names it resolved then).
func TestMonthToDateKeepsARemovedHostsBytes(t *testing.T) {
	for _, subdomainOn := range []bool{true, false} {
		svc, _, _ := removedHostService(subdomainOn)
		var asked []egressquery.Spec
		svc.MonthToDateBandwidthSource = func(_ context.Context, specs []egressquery.Spec, _, _ time.Time) (BandwidthBytes, []string, error) {
			asked = specs
			return BandwidthBytes{HTTP: 1 << 20}, nil, nil
		}
		if _, err := svc.MonthToDateBandwidth(context.Background(), "web"); err != nil {
			t.Fatalf("MonthToDateBandwidth: %v", err)
		}
		had := []string{liveRouter, removedRouter}
		if subdomainOn {
			had = []string{liveRouter, liveWebRouter, removedRouter}
		}
		want := egressquery.App(routedID, had, true)
		if !slices.EqualFunc(asked, want, func(a, b egressquery.Spec) bool { return a.Source == b.Source && a.Matchers == b.Matchers }) {
			t.Fatalf("subdomain on %v: month specs %+v, want the billed composition %+v", subdomainOn, asked, want)
		}
	}
}

// Status-code discovery offers the codes a removed host's traffic answered
// inside the window, as the chart above it counts them.
func TestStatusCodeDiscoveryReadsARemovedHostsRouter(t *testing.T) {
	svc, _, _ := removedHostService(true)
	var routers []string
	svc.MetricsFilterValuesSource = func(_ context.Context, req MetricsFilterValuesRequest) ([]string, error) {
		routers = req.Routers
		return []string{"200"}, nil
	}
	if _, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{
		App: "web", Start: retentionNow.Add(-3 * time.Hour), End: retentionNow, OutputFilters: []string{filterFieldStatusCode},
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(routers, removedRouter) {
		t.Fatalf("discovery routers %v, want the removed domain's %s", routers, removedRouter)
	}
}

// An unreadable history fails the read: a chart without the removed host's
// traffic would look like a real drop.
func TestUnreadableRouterHistoryFailsTheRead(t *testing.T) {
	svc, history, got := removedHostService(true)
	history.err = errors.New("db down")
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricBandwidth}); err == nil || !strings.Contains(err.Error(), "router history") || len(*got) != 0 {
		t.Fatalf("err %v with %d reads, want the history's error and no read", err, len(*got))
	}
}
