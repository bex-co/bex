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
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/event"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// routeApp runs the part of a pass that writes app's Middlewares and Ingresses.
func routeApp(ctx context.Context, r *AppReconciler, app *appv1alpha1.App) error {
	hosts := app.Spec.EffectiveHosts(app.Name, r.BaseDomain)
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		_, err := r.convergeStaticRouting(ctx, app, hosts)
		return err
	}
	_, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, app.Name, 3000)
	return err
}

// middlewaresByName is every Middleware there is.
func middlewaresByName(t *testing.T, cl client.Client) map[string]*unstructured.Unstructured {
	t.Helper()
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(traefikHTTPMiddlewareGVK.GroupVersion().WithKind("MiddlewareList"))
	if err := cl.List(context.Background(), list); err != nil {
		t.Fatal(err)
	}
	out := map[string]*unstructured.Unstructured{}
	for i := range list.Items {
		out[list.Items[i].GetName()] = &list.Items[i]
	}
	return out
}

// chainsByIngress is the Middlewares each Ingress names, in router order.
func chainsByIngress(t *testing.T, cl client.Client) map[string][]string {
	t.Helper()
	var list networkingv1.IngressList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for i := range list.Items {
		out[list.Items[i].Name] = chainedMiddlewares(&list.Items[i])
	}
	return out
}

// ruledSources is the source ranges the Ingress's chain lets in, one entry for
// each inbound-IP layer, in router order.
func ruledSources(t *testing.T, cl client.Client, ingress string, owner *appv1alpha1.App) []string {
	t.Helper()
	middlewares := middlewaresByName(t, cl)
	var out []string
	for _, name := range chainsByIngress(t, cl)[ingress] {
		mw := middlewares[name]
		if mw == nil {
			t.Fatalf("Ingress %s names Middleware %s, which does not exist", ingress, name)
		}
		if !metav1.IsControlledBy(mw, owner) {
			t.Fatalf("Ingress %s names Middleware %s of %v", ingress, name, mw.GetOwnerReferences())
		}
		if ranges, ok, _ := unstructured.NestedStringSlice(mw.Object, "spec", "ipAllowList", "sourceRange"); ok {
			out = append(out, strings.Join(ranges, ","))
		}
	}
	return out
}

// Every service keeps its route and each of its inbound IP rules, whatever the
// other services of its workspace are called and whichever is reconciled first.
func TestEveryServiceKeepsItsInboundIPRules(t *testing.T) {
	names := []string{"web", "web-env", "web-ws", "web-ip-allow", "web-ip-allow-env"}
	for _, projected := range []bool{false, true} {
		for _, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("projected layers %v, reversed %v", projected, reversed), func(t *testing.T) {
				ctx := context.Background()
				apps := make([]*appv1alpha1.App, 0, len(names))
				want := map[string][]string{}
				for i, name := range names {
					own := fmt.Sprintf("203.0.113.%d/32", i)
					app := exposedApp(name, appv1alpha1.AppSpec{IPAllowListEntries: []appv1alpha1.IPAllowEntry{{CIDR: own}}})
					want[name] = []string{own}
					if name == "web" {
						// Only the service the others are named after has no rules of its own.
						app.Spec.IPAllowListEntries, want[name] = nil, nil
						if projected {
							app.Spec.EnvironmentIPAllowList = []string{"198.51.100.0/24"}
							app.Spec.WorkspaceIPAllowList = []string{"192.0.2.0/24"}
							want[name] = []string{"198.51.100.0/24", "192.0.2.0/24"}
						}
					}
					apps = append(apps, app)
				}
				r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", apps...)
				if reversed {
					slices.Reverse(apps)
				}
				for range 2 {
					for _, app := range apps {
						if err := routeApp(ctx, r, app); err != nil {
							t.Fatalf("route %s: %v", app.Name, err)
						}
						// After every pass: each leaves the other services' rules alone.
						for _, routed := range apps {
							if _, ok := chainsByIngress(t, cl)[routed.Name]; !ok {
								continue
							}
							if got := ruledSources(t, cl, routed.Name, routed); !slices.Equal(got, want[routed.Name]) {
								t.Fatalf("after %s's pass, %s lets in %v, want %v", app.Name, routed.Name, got, want[routed.Name])
							}
						}
					}
				}
			})
		}
	}
}

// No name the operator gives a Middleware or an Ingress of an App is one it
// gives another App's, whatever the two are called: no suffix is the end of
// another one after a name an App can have.
func TestNoTwoAppsShareAMiddlewareOrIngressName(t *testing.T) {
	ctx := context.Background()
	suffixes := map[string]map[string]bool{}
	for _, app := range []*appv1alpha1.App{
		exposedApp("web", pairedSpec(func(s *appv1alpha1.AppSpec) { s.Type = appv1alpha1.TypeWebService })),
		exposedApp("web", pairedSpec(func(s *appv1alpha1.AppSpec) { s.Type = appv1alpha1.TypeStaticSite })),
	} {
		app.Spec.Hosts = append(app.Spec.Hosts, "*.example.com")
		app.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}}
		app.Spec.EnvironmentIPAllowList = []string{"198.51.100.0/24"}
		app.Spec.WorkspaceIPAllowList = []string{"192.0.2.0/24"}
		for _, httpsRedirect := range []bool{true, false} {
			r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app.DeepCopy())
			r.HTTPSRedirect = httpsRedirect
			r.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				gvk, err := c.GroupVersionKindFor(obj)
				if err != nil {
					return err
				}
				if suffix, ok := strings.CutPrefix(obj.GetName(), app.Name); ok {
					if suffixes[gvk.Kind] == nil {
						suffixes[gvk.Kind] = map[string]bool{}
					}
					suffixes[gvk.Kind][suffix] = true
				}
				return c.Create(ctx, obj, opts...)
			}})
			if err := routeApp(ctx, r, app); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(suffixes["Middleware"]) < 10 || len(suffixes["Ingress"]) != 3 {
		t.Fatalf("the Apps have %v, want every kind of Middleware and Ingress", suffixes)
	}
	for kind, all := range suffixes {
		for long := range all {
			for short := range all {
				between, ok := strings.CutSuffix(long, short)
				if other := "web" + between; ok && long != short && appv1alpha1.ValidResourceName(other) {
					t.Errorf("%s web%s is App web's and App %s's", kind, long, other)
				}
			}
		}
	}
}

// edgeView is what Traefik could read at one moment: the Middlewares there
// are, and the ones each Ingress names.
type edgeView struct {
	at          time.Time
	middlewares map[string]*unstructured.Unstructured
	chains      map[string][]string
}

// watchEdge looks at the edge every half second for till, and after each pass
// over app's routes: one at the start, one whenever a timer wakes app, one after
// each of edits, which change app one every editEvery, and, when busy, one every
// half second, as an App's events make.
func watchEdge(t *testing.T, r *AppReconciler, cl client.Client, app *appv1alpha1.App, till, editEvery time.Duration, busy bool, edits []func(*appv1alpha1.App), afterPass func()) []edgeView {
	t.Helper()
	var seen []edgeView
	look := func() {
		seen = append(seen, edgeView{time.Now(), middlewaresByName(t, cl), chainsByIngress(t, cl)})
	}
	pass := func() {
		if err := routeApp(t.Context(), r, app); err != nil {
			t.Fatal(err)
		}
		afterPass()
		look()
	}
	look()
	start, edited := time.Now(), 0
	pass()
	ticks := time.NewTicker(500 * time.Millisecond)
	defer ticks.Stop()
	for time.Since(start) < till {
		select {
		case <-r.appWoken:
			pass()
		case <-ticks.C:
			due := edited < len(edits) && time.Since(start) >= time.Duration(1+edited)*editEvery
			if due {
				edits[edited](app)
				edited++
			}
			if busy || due {
				pass()
			} else {
				look()
			}
		}
	}
	return seen
}

// An App whose projected layers have the names they had until 2027-01-02 moves
// them by itself. No Ingress names a Middleware Traefik may not have read, or
// has read the end of, though it reads the two kinds at different times, and the
// rules in force are the App's at every step, an edit in between included.
func TestProjectedIPRulesMoveOffTheirPriorNames(t *testing.T) {
	const (
		env, ws           = "web-ip-allow-env", "web-ip-allow-ws"
		priorEnv, priorWs = "web-env-ip-allow", "web-ws-ip-allow"
		readDelay         = 2 * time.Second
		editEvery         = 5 * time.Second
		observeTill       = time.Minute
	)
	environment := func(cidrs ...string) func(*appv1alpha1.App) {
		return func(app *appv1alpha1.App) { app.Spec.EnvironmentIPAllowList = cidrs }
	}
	for _, typ := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		for _, tc := range []struct {
			name string
			// busy makes another pass every half second, as an App's events do.
			busy bool
			// edits change the App during the move, one every editEvery.
			edits []func(*appv1alpha1.App)
			want  []string // the rules in force at the end
		}{
			{name: "no other event", want: []string{"198.51.100.0/24", "192.0.2.0/24"}},
			{name: "a pass every half second", busy: true, want: []string{"198.51.100.0/24", "192.0.2.0/24"}},
			{name: "the rules change", busy: true, want: []string{"198.51.100.7/32", "192.0.2.0/24"},
				edits: []func(*appv1alpha1.App){environment("198.51.100.7/32")}},
			{name: "a layer goes", busy: true, want: []string{"192.0.2.0/24"},
				edits: []func(*appv1alpha1.App){environment()}},
			{name: "a layer goes and comes back", busy: true, want: []string{"198.51.100.7/32", "192.0.2.0/24"},
				edits: []func(*appv1alpha1.App){environment(), environment("198.51.100.7/32")}},
		} {
			t.Run(typ+", "+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx := t.Context()
					app := exposedApp("web", pairedSpec(func(s *appv1alpha1.AppSpec) {
						s.Type = typ
						s.Hosts = append(s.Hosts, "*.example.com")
						s.EnvironmentIPAllowList = []string{"198.51.100.0/24"}
						s.WorkspaceIPAllowList = []string{"192.0.2.0/24"}
					}))
					r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app)
					r.appWoken = make(chan event.GenericEvent, 16)
					if err := routeApp(ctx, r, app); err != nil {
						t.Fatal(err)
					}
					backToPriorIPRules(t, cl, app, map[string]string{env: priorEnv, ws: priorWs})
					time.Sleep(time.Hour)

					seen := watchEdge(t, r, cl, app, observeTill, editEvery, tc.busy, tc.edits, func() {
						rules := [][]string{app.Spec.EnvironmentIPAllowList, app.Spec.WorkspaceIPAllowList}
						var want []string
						for _, cidrs := range rules {
							if len(cidrs) > 0 {
								want = append(want, strings.Join(cidrs, ","))
							}
						}
						for ingress := range chainsByIngress(t, cl) {
							if got := ruledSources(t, cl, ingress, app); !slices.Equal(got, want) {
								t.Errorf("%s lets in %v, want %v", ingress, got, want)
							}
						}
					})

					requireNoUnreadMiddleware(t, seen, readDelay)
					last := seen[len(seen)-1]
					for _, prior := range []string{priorEnv, priorWs} {
						if last.middlewares[prior] != nil {
							t.Errorf("Middleware %s is still there a minute later", prior)
						}
					}
					if len(last.chains) != 3 {
						t.Fatalf("Ingresses = %v, want the serving, the wildcard and the redirect one", last.chains)
					}
					for ingress := range last.chains {
						if got := ruledSources(t, cl, ingress, app); !slices.Equal(got, tc.want) {
							t.Errorf("%s lets in %v at the end, want %v", ingress, got, tc.want)
						}
					}
				})
			})
		}
	}
}

// requireNoUnreadMiddleware fails on a Middleware that an Ingress names in one
// view and that another view at most delay away does not have: Traefik may
// route by the first with the Middlewares of the second.
func requireNoUnreadMiddleware(t *testing.T, seen []edgeView, delay time.Duration) {
	t.Helper()
	for _, routes := range seen {
		for _, read := range seen {
			if read.at.Sub(routes.at).Abs() > delay {
				continue
			}
			for ingress, chain := range routes.chains {
				for _, name := range chain {
					if read.middlewares[name] == nil {
						t.Fatalf("Ingress %s names %s at %s, and there is none at %s", ingress, name,
							routes.at.Format(time.TimeOnly), read.at.Format(time.TimeOnly))
					}
				}
			}
		}
	}
}

// backToPriorIPRules gives app's Middlewares called the keys of names the names
// they had until 2027-01-02, as an operator of then left them.
func backToPriorIPRules(t *testing.T, cl client.Client, app *appv1alpha1.App, names map[string]string) {
	t.Helper()
	ctx := context.Background()
	all := middlewaresByName(t, cl)
	renames := make([]string, 0, 2*len(names))
	for name, prior := range names {
		mw := all[name].DeepCopy()
		mw.SetName(prior)
		mw.SetResourceVersion("")
		if err := cl.Create(ctx, mw); err != nil {
			t.Fatal(err)
		}
		if err := cl.Delete(ctx, all[name]); err != nil {
			t.Fatal(err)
		}
		renames = append(renames, traefikMiddlewareRef(app.Namespace, name), traefikMiddlewareRef(app.Namespace, prior))
	}
	var ingresses networkingv1.IngressList
	if err := cl.List(ctx, &ingresses); err != nil {
		t.Fatal(err)
	}
	for i := range ingresses.Items {
		ing := &ingresses.Items[i]
		ing.Annotations[traefikRouterMiddlewaresAnnotation] = strings.NewReplacer(renames...).Replace(ing.Annotations[traefikRouterMiddlewaresAnnotation])
		if err := cl.Update(ctx, ing); err != nil {
			t.Fatal(err)
		}
	}
}

// Once an App has moved off a prior name, the App whose own rules have that name
// has them, and its route, beside it.
func TestPriorNameIsFreeOnceItsAppMovedOffIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		web := exposedApp("web", appv1alpha1.AppSpec{EnvironmentIPAllowList: []string{"198.51.100.0/24"}})
		named := exposedApp("web-env", appv1alpha1.AppSpec{IPAllowListEntries: []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}}})
		r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", web, named)
		if err := routeApp(ctx, r, web); err != nil {
			t.Fatal(err)
		}
		backToPriorIPRules(t, cl, web, map[string]string{"web-ip-allow-env": "web-env-ip-allow"})
		if err := routeApp(ctx, r, named); err == nil {
			t.Fatal("web-env's rules took web's Middleware")
		}
		for range 3 {
			if err := routeApp(ctx, r, web); err != nil {
				t.Fatal(err)
			}
			time.Sleep(middlewareReadGrace)
		}
		for range 2 {
			for _, app := range []*appv1alpha1.App{named, web} {
				if err := routeApp(ctx, r, app); err != nil {
					t.Fatal(err)
				}
			}
			for app, want := range map[*appv1alpha1.App]string{web: "198.51.100.0/24", named: "203.0.113.0/24"} {
				if got := ruledSources(t, cl, app.Name, app); !slices.Equal(got, []string{want}) {
					t.Errorf("%s lets in %v, want %s", app.Name, got, want)
				}
			}
		}
	})
}

// deleteOwned deletes the owner's object and one with no controller, and leaves
// the one another controller owns.
func TestDeleteOwnedLeavesWhatAnotherControllerOwns(t *testing.T) {
	ctx := context.Background()
	owner, other := exposedApp("web", appv1alpha1.AppSpec{}), exposedApp("web-env", appv1alpha1.AppSpec{})
	r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", owner, other)
	gvk := traefikHTTPMiddlewareGVK
	for name, controller := range map[string]*appv1alpha1.App{"own": owner, "others": other, "nobodys": nil} {
		mw := &unstructured.Unstructured{}
		mw.SetGroupVersionKind(gvk)
		mw.SetName(name)
		mw.SetNamespace(owner.Namespace)
		if controller != nil {
			mw.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(controller, schema.GroupVersionKind{Group: appv1alpha1.SchemeGroupVersion.Group, Version: appv1alpha1.SchemeGroupVersion.Version, Kind: appKind})})
		}
		if err := cl.Create(ctx, mw); err != nil {
			t.Fatal(err)
		}
		if err := deleteOwned(ctx, r.Client, owner, gvk, name); err != nil {
			t.Fatal(err)
		}
	}
	left := middlewaresByName(t, cl)
	if len(left) != 1 || left["others"] == nil {
		t.Errorf("left = %v, want only the one another App owns", left)
	}
}
