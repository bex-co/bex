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
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/notserving"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	ruledRange  = "203.0.113.0/24"
	insideRange = "203.0.113.7"
	outOfRange  = "198.51.100.7"
)

// inboundLevels write one rule at each level an App carries inbound IP rules
// at, the service's own in both of its stored forms.
var inboundLevels = map[string]func(*appv1alpha1.AppSpec, string){
	"service": func(s *appv1alpha1.AppSpec, rule string) {
		s.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: rule}}
	},
	"service, flat": func(s *appv1alpha1.AppSpec, rule string) { s.IPAllowList = []string{rule} },
	"environment":   func(s *appv1alpha1.AppSpec, rule string) { s.EnvironmentIPAllowList = []string{rule} },
	"workspace":     func(s *appv1alpha1.AppSpec, rule string) { s.WorkspaceIPAllowList = []string{rule} },
}

// inboundFixture is the handler in front of app, which is ready at once when
// ready is set and else once it has been woken. What the handler passes on, to
// the app or to the static server, is answered "served" and counted.
func inboundFixture(
	t *testing.T, ready bool, app *appv1alpha1.App, objs ...client.Object,
) (http.Handler, *countingClient, *atomic.Int32) {
	t.Helper()
	cache, base := primedHostCache(t, append([]client.Object{app}, objs...)...)
	cl := &countingClient{Client: base}
	served := &atomic.Int32{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served.Add(1)
		_, _ = io.WriteString(w, "served")
	}))
	t.Cleanup(upstream.Close)
	h := newHolder(cl)
	h.bound, h.pollInterval = 5*time.Second, 5*time.Millisecond
	h.static, _ = url.Parse(upstream.URL)
	h.target = func(context.Context, *appv1alpha1.App) *url.URL { return h.static }
	h.ready = func(context.Context, *appv1alpha1.App) bool { return ready || cl.patches.Load() > 0 }
	return newHoldingHandler(cl, cache, logr.Discard(), h), cl, served
}

// inboundAnswer is the handler's answer to a request of host for accept, with
// header's fields besides.
func inboundAnswer(handler http.Handler, host, accept string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil)
	req.Header.Set("Accept", accept)
	maps.Copy(req.Header, header)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func from(address string) http.Header { return http.Header{"X-Real-Ip": {address}} }

// checkForbidden checks for a 403 with the body of Traefik's ipAllowList and none
// of the activator's marks.
func checkForbidden(t *testing.T, rr *httptest.ResponseRecorder) {
	t.Helper()
	h := rr.Header()
	if rr.Code != http.StatusForbidden || rr.Body.String() != "Forbidden" || len(h) != 2 ||
		h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("Content-Length") != "9" {
		t.Errorf("response = %d %v %q, want a bare 403 Forbidden", rr.Code, h, rr.Body.String())
	}
}

// An App's inbound IP rules hold, at every level, for whatever the activator
// answers in the App's place. An address that they refuse gets a 403, and its
// request reaches, wakes and changes nothing. One that they admit gets the
// answer of an App with no rules.
func TestInboundIPRulesHoldInEveryState(t *testing.T) {
	web := func(phase appv1alpha1.AppPhase, change func(*appv1alpha1.AppSpec)) []client.Object {
		app, dep := sleepingApp()
		app.Status.Phase = phase
		change(&app.Spec)
		return []client.Object{app, dep}
	}
	unchanged := func(*appv1alpha1.AppSpec) {}
	static := firstDeployApp()
	static.Spec.Type = appv1alpha1.TypeStaticSite
	static.Status.Phase, static.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-1"
	for _, state := range []struct {
		name     string
		objs     []client.Object // the App first
		host     string
		ready    bool
		wantJSON int // the status of an admitted request, by what it accepts
		wantPage int
		wantBody string // its answer to JSON
		wakes    bool
	}{
		{
			"ready", web(appv1alpha1.PhaseRunning, unchanged), "sleeping.onbex.co", true,
			http.StatusOK, http.StatusOK, "served", false,
		},
		{
			"asleep", web(appv1alpha1.PhaseHibernated, unchanged), "sleeping.onbex.co", false,
			http.StatusOK, http.StatusServiceUnavailable, "served", true,
		},
		{
			"static site", []client.Object{static}, "first.onbex.co", false,
			http.StatusOK, http.StatusOK, "served", false,
		},
		{
			"first deploy", []client.Object{firstDeployApp()}, "first.onbex.co", false,
			http.StatusBadGateway, http.StatusBadGateway, noDeployText, false,
		},
		{
			"suspended", web(appv1alpha1.PhaseRunning, func(s *appv1alpha1.AppSpec) { s.Suspended = true }),
			"sleeping.onbex.co", false,
			http.StatusServiceUnavailable, http.StatusServiceUnavailable, notserving.SuspendedPage, false,
		},
		{
			"maintenance", web(appv1alpha1.PhaseRunning, func(s *appv1alpha1.AppSpec) {
				s.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			}), "sleeping.onbex.co", true,
			http.StatusServiceUnavailable, http.StatusServiceUnavailable, maintenancePage, false,
		},
	} {
		for level, restrict := range inboundLevels {
			for accept, want := range map[string]int{"application/json": state.wantJSON, "text/html": state.wantPage} {
				t.Run(state.name+"/"+level+"/"+accept, func(t *testing.T) {
					app := state.objs[0].DeepCopyObject().(*appv1alpha1.App)
					restrict(&app.Spec, ruledRange)
					handler, cl, served := inboundFixture(t, state.ready, app, state.objs[1:]...)

					checkForbidden(t, inboundAnswer(handler, state.host, accept, from(outOfRange)))
					if cl.patches.Load() != 0 || served.Load() != 0 {
						t.Errorf("a refused request made %d patches and was passed on %d times, want neither",
							cl.patches.Load(), served.Load())
					}

					rr := inboundAnswer(handler, state.host, accept, from(insideRange))
					if rr.Code != want || accept == "application/json" && rr.Body.String() != state.wantBody {
						t.Errorf("an admitted request = %d %q, want %d %q", rr.Code, rr.Body.String(), want, state.wantBody)
					}
					if woke := cl.patches.Load() != 0; woke != state.wakes {
						t.Errorf("an admitted request woke the App: %v, want %v", woke, state.wakes)
					}
				})
			}
		}
	}
}

func TestForbiddenHeadHasNoBody(t *testing.T) {
	rr := httptest.NewRecorder()
	writeForbidden(rr, httptest.NewRequest(http.MethodHead, "https://web.onbex.co/", nil))
	if rr.Code != http.StatusForbidden || rr.Body.Len() != 0 || rr.Header().Get("Content-Length") != "9" {
		t.Errorf("HEAD = %d %v %q, want the 403's header alone", rr.Code, rr.Header(), rr.Body.String())
	}
}

// The address judged is the one that the edge sets, X-Real-Ip, whatever else
// the request names. An App with rules admits no request whose address cannot
// be read, and one without rules reads no address.
func TestInboundIPRulesJudgeTheAddressTheEdgeSets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header http.Header
		admit  bool
	}{
		{"an admitted address", from(insideRange), true},
		{"an admitted address, a refused one forwarded", http.Header{
			"X-Real-Ip": {insideRange}, "X-Forwarded-For": {outOfRange},
		}, true},
		{"a refused address, an admitted one forwarded", http.Header{
			"X-Real-Ip": {outOfRange}, "X-Forwarded-For": {insideRange}, "Forwarded": {"for=" + insideRange},
			"True-Client-Ip": {insideRange}, "Cf-Connecting-Ip": {insideRange},
		}, false},
		{"no address", nil, false},
		{"no address, an admitted one forwarded", http.Header{"X-Forwarded-For": {insideRange}}, false},
		{"an empty address", from(""), false},
		{"a name", from("localhost"), false},
		{"an address and a port", from(insideRange + ":443"), false},
		{"a list", from(insideRange + ", " + outOfRange), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, ruled := range []bool{true, false} {
				app, dep := sleepingApp()
				app.Status.Phase = appv1alpha1.PhaseRunning
				if ruled {
					app.Spec.EnvironmentIPAllowList = []string{ruledRange}
				}
				handler, _, _ := inboundFixture(t, true, app, dep)
				rr := inboundAnswer(handler, "sleeping.onbex.co", "application/json", tc.header)
				if ruled && !tc.admit {
					checkForbidden(t, rr)
				} else if rr.Code != http.StatusOK || rr.Body.String() != "served" {
					t.Errorf("with rules %v: response = %d %q, want the App's own", ruled, rr.Code, rr.Body.String())
				}
			}
		})
	}
}

// A level with a rule that does not parse admits nobody, whatever the other
// levels admit.
func TestAnUnreadableInboundIPRuleAdmitsNobody(t *testing.T) {
	for level, restrict := range inboundLevels {
		for _, rule := range []string{
			"", "office", "203.0.113.0/33", "203.0.113.0-203.0.113.9", "fe80::1%eth0", ruledRange + "," + ruledRange,
		} {
			t.Run(level+" "+rule, func(t *testing.T) {
				app, dep := sleepingApp()
				app.Spec.EnvironmentIPAllowList, app.Spec.WorkspaceIPAllowList = []string{ruledRange}, []string{ruledRange}
				restrict(&app.Spec, rule)
				handler, cl, _ := inboundFixture(t, false, app, dep)
				checkForbidden(t, inboundAnswer(handler, "sleeping.onbex.co", "application/json", from(insideRange)))
				if cl.patches.Load() != 0 {
					t.Errorf("a refused request made %d patches", cl.patches.Load())
				}
			})
		}
	}
}

// The rules admit the addresses that Traefik's ipAllowList (v3.7.17) admits, so
// an App answers the same visitors here and on its own route.
func TestInboundIPRulesReadAsTheAppsOwnRoute(t *testing.T) {
	const v6, mapped, denyAll = "2001:db8::7", "::ffff:" + insideRange, "255.255.255.255/32"
	type list = []string
	for _, tc := range []struct {
		name                            string
		service, environment, workspace list
		admitted, refused               list
	}{
		{"no rules", nil, nil, nil, list{insideRange, v6}, nil},
		{"empty levels", list{}, list{}, list{}, list{insideRange, v6}, nil},
		{
			"a range", list{ruledRange}, nil, nil,
			list{"203.0.113.0", "203.0.113.255", mapped},
			list{"203.0.112.255", "203.0.114.0", "::ffff:" + outOfRange, v6},
		},
		{"a range with host bits", list{"203.0.113.9/24"}, nil, nil, list{insideRange}, list{outOfRange}},
		{"a zero-padded range", list{"203.0.113.0/024"}, nil, nil, list{insideRange}, list{outOfRange}},
		{"an address alone", list{insideRange}, nil, nil, list{insideRange, mapped}, list{"203.0.113.8", v6}},
		{"an IPv6 address alone", list{v6}, nil, nil, list{v6}, list{"2001:db8::8", insideRange}},
		{"an IPv4-mapped range", list{"::ffff:203.0.113.0/120"}, nil, nil, list{insideRange}, list{outOfRange, v6}},
		{"every IPv4 address", list{"0.0.0.0/0"}, nil, nil, list{insideRange, mapped}, list{v6}},
		{"every IPv6 address", list{"::/0"}, nil, nil, list{v6}, list{insideRange, mapped}},
		{"every address", nil, list{"0.0.0.0/0", "::/0"}, nil, list{insideRange, v6}, nil},
		{"nobody", nil, nil, list{denyAll}, nil, list{insideRange, v6}},
		{
			"any range of a level", list{"192.0.2.0/24", ruledRange, "2001:db8::/32"}, nil, nil,
			list{insideRange, v6}, list{outOfRange},
		},
		{
			"every level", list{"203.0.0.0/16"}, list{ruledRange}, list{"203.0.113.0/28", outOfRange},
			list{insideRange}, list{"203.0.113.16", "203.0.1.1", outOfRange},
		},
		{"an open service, a closed workspace", list{"0.0.0.0/0"}, nil, list{denyAll}, nil, list{insideRange}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{
				IPAllowList: tc.service, EnvironmentIPAllowList: tc.environment, WorkspaceIPAllowList: tc.workspace,
			}}
			for want, sources := range map[bool]list{true: tc.admitted, false: tc.refused} {
				for _, source := range sources {
					got, err := admitsSource(app, &http.Request{Header: from(source)})
					if err != nil || got != want {
						t.Errorf("%s admitted = %v, %v; want %v", source, got, err, want)
					}
				}
			}
		})
	}
}
