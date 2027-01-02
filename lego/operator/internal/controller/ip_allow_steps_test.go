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

package controller

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	officeRule = "203.0.113.0/24"
	vpnRule    = "198.51.100.0/24"
)

func setOwnRules(cidrs ...string) func(*appv1alpha1.App) {
	return func(app *appv1alpha1.App) {
		app.Spec.IPAllowListEntries = nil
		for _, cidr := range cidrs {
			app.Spec.IPAllowListEntries = append(app.Spec.IPAllowListEntries, appv1alpha1.IPAllowEntry{CIDR: cidr})
		}
	}
}

// pairedApp is an App of typ with a serving, a wildcard and a redirect Ingress.
func pairedApp(typ string, change ...func(*appv1alpha1.App)) *appv1alpha1.App {
	app := exposedApp("web", pairedSpec(func(s *appv1alpha1.AppSpec) {
		s.Type = typ
		s.Hosts = append(s.Hosts, "*.example.com")
	}))
	for _, c := range change {
		c(app)
	}
	return app
}

// liveRouteFixture is an App whose routes have been up for an hour.
func liveRouteFixture(t *testing.T, app *appv1alpha1.App) (*AppReconciler, client.Client) {
	t.Helper()
	r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app)
	r.appWoken = make(chan event.GenericEvent, 16)
	if err := routeApp(t.Context(), r, app); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Hour)
	return r, cl
}

// A live App's routes answer throughout when a layer of inbound IP rules is set
// for the first time and when its last rule goes: no Ingress names a Middleware
// Traefik may not have read, or has read the end of, though it reads the two
// kinds at different times. The rules are in force on every route a few seconds
// later, and the layers the App had before stay in force.
func TestInboundIPLayersComeAndGoWithTheRoutesUp(t *testing.T) {
	const (
		readDelay = 2 * time.Second
		editEvery = 30 * time.Second
	)
	environment := func(cidrs ...string) func(*appv1alpha1.App) {
		return func(app *appv1alpha1.App) { app.Spec.EnvironmentIPAllowList = cidrs }
	}
	for _, typ := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		for _, tc := range []struct {
			name      string
			busy      bool
			before    func(*appv1alpha1.App)
			editEvery time.Duration
			edits     []func(*appv1alpha1.App)
			always    []string // the rules in force at every moment
			want      []string // the rules in force at the end
		}{
			{name: "first rule", edits: []func(*appv1alpha1.App){setOwnRules(officeRule)}, want: []string{officeRule}},
			{name: "first rule, a pass every half second", busy: true,
				edits: []func(*appv1alpha1.App){setOwnRules(officeRule)}, want: []string{officeRule}},
			{name: "last rule", before: setOwnRules(officeRule), edits: []func(*appv1alpha1.App){setOwnRules()}},
			{name: "last rule, a pass every half second", busy: true, before: setOwnRules(officeRule),
				edits: []func(*appv1alpha1.App){setOwnRules()}},
			{name: "a second layer comes and goes", before: setOwnRules(officeRule), always: []string{officeRule},
				edits: []func(*appv1alpha1.App){environment(vpnRule), environment()}, want: []string{officeRule}},
			{name: "set, and cleared before it is in force", editEvery: 3 * time.Second,
				edits: []func(*appv1alpha1.App){setOwnRules(officeRule), setOwnRules()}},
			{name: "cleared, and set again before it is deleted", editEvery: 3 * time.Second, before: setOwnRules(officeRule),
				edits: []func(*appv1alpha1.App){setOwnRules(), setOwnRules(vpnRule)}, want: []string{vpnRule}},
			{name: "cleared again at once", editEvery: 8 * time.Second, before: setOwnRules(officeRule),
				edits: []func(*appv1alpha1.App){setOwnRules(), setOwnRules(vpnRule), setOwnRules()}},
		} {
			t.Run(typ+", "+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					app := pairedApp(typ)
					if tc.before != nil {
						tc.before(app)
					}
					r, cl := liveRouteFixture(t, app)
					every := tc.editEvery
					if every == 0 {
						every = editEvery
					}
					lastEdit := time.Now().Add(time.Duration(len(tc.edits)) * every)
					seen := watchEdge(t, r, cl, app, time.Duration(len(tc.edits))*every+30*time.Second, every, tc.busy, tc.edits, func() {
						for ingress := range chainsByIngress(t, cl) {
							got := ruledSources(t, cl, ingress, app)
							for _, rule := range tc.always {
								if !slices.Contains(got, rule) {
									t.Errorf("%s lets in %v, want %s among them", ingress, got, rule)
								}
							}
							if time.Since(lastEdit) >= firstRuleReadGrace && !slices.Equal(got, tc.want) {
								t.Errorf("%s lets in %v, %v after the last edit, want %v", ingress, got, time.Since(lastEdit), tc.want)
							}
						}
					})
					requireNoUnreadMiddleware(t, seen, readDelay)

					last := seen[len(seen)-1]
					if len(last.chains) != 3 {
						t.Fatalf("Ingresses = %v, want the serving, the wildcard and the redirect one", last.chains)
					}
					for ingress := range last.chains {
						if got := ruledSources(t, cl, ingress, app); !slices.Equal(got, tc.want) {
							t.Errorf("%s lets in %v at the end, want %v", ingress, got, tc.want)
						}
					}
					layers := 0
					for _, suffix := range []string{ipAllowMiddlewareSuffix, envIPAllowMiddlewareSuffix, wsIPAllowMiddlewareSuffix} {
						if last.middlewares[app.Name+suffix] != nil {
							layers++
						}
					}
					if layers != len(tc.want) {
						t.Errorf("%d inbound-IP Middlewares are left at the end, want %d", layers, len(tc.want))
					}
				})
			})
		}
	}
}

// A first rule waits only on a route that already leads to the service without
// it. A new service, and a route that only now moves to the service, have every
// rule from their first moment, and keep it on the passes that follow.
func TestNoRouteReachesAServiceWithoutTheRulesItStartsWith(t *testing.T) {
	route := func(t *testing.T, r *AppReconciler, app *appv1alpha1.App, svc string) {
		t.Helper()
		hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
		if _, err := r.reconcileIngressWithMiddlewares(t.Context(), app, hosts, svc, 3000); err != nil {
			t.Fatal(err)
		}
	}
	requireRuled := func(t *testing.T, r *AppReconciler, cl client.Client, app *appv1alpha1.App) {
		t.Helper()
		for pass := range 6 {
			route(t, r, app, app.Name)
			for ingress := range chainsByIngress(t, cl) {
				if got := ruledSources(t, cl, ingress, app); !slices.Equal(got, []string{officeRule}) {
					t.Errorf("pass %d: %s lets in %v, want %s", pass, ingress, got, officeRule)
				}
			}
			time.Sleep(time.Second)
		}
	}
	t.Run("a new service", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			app := pairedApp(appv1alpha1.TypeWebService, setOwnRules(officeRule))
			r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app)
			requireRuled(t, r, cl, app)
		})
	})
	t.Run("a route that moves to the service", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			app := pairedApp(appv1alpha1.TypeWebService)
			r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app)
			route(t, r, app, "activator")
			time.Sleep(time.Hour)
			setOwnRules(officeRule)(app)
			requireRuled(t, r, cl, app)
		})
	})
}

// A pass on a build's few-second poll leaves a matching route alone, and takes
// the steps that bring the App's inbound IP rules into force all the same.
func TestInboundIPRulesTakeEffectWhileABuildIsPolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := exposedApp("web", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Hosts: []string{"example.com"}})
		r, cl := liveRouteFixture(t, app)
		hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
		if matches, err := r.ingressRoutes(t.Context(), app, hosts, app.Name, 3000); err != nil || !matches {
			t.Fatalf("the route matches: %v, %v, want a pass that may skip it", matches, err)
		}
		for _, step := range []struct {
			cidrs []string
			after time.Duration
		}{
			{[]string{officeRule}, firstRuleReadGrace},
			{[]string{vpnRule}, 0},
			{nil, 0},
		} {
			setOwnRules(step.cidrs...)(app)
			for range 2 {
				if _, err := r.convergePublicRoute(t.Context(), app, hosts, 3000, replicaPlan{}, true, true); err != nil {
					t.Fatal(err)
				}
				time.Sleep(step.after)
			}
			for ingress := range chainsByIngress(t, cl) {
				if got := ruledSources(t, cl, ingress, app); !slices.Equal(got, step.cidrs) {
					t.Errorf("%s lets in %v, want %v", ingress, got, step.cidrs)
				}
			}
			time.Sleep(time.Minute)
		}
	})
}

// A wake that meets a full channel comes later instead of never: the App's next
// pass may be hours away.
func TestAWakeThatMeetsAFullChannelComesLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &AppReconciler{appWoken: make(chan event.GenericEvent, 1)}
		r.wakeApp(client.ObjectKey{Name: "other"})
		r.wakeAppAfter(exposedApp("web", appv1alpha1.AppSpec{}), firstRuleReadGrace)
		time.Sleep(time.Minute)
		for _, want := range []string{"other", "web"} {
			if got := (<-r.appWoken).Object.GetName(); got != want {
				t.Errorf("woken %s, want %s", got, want)
			}
		}
	})
}
