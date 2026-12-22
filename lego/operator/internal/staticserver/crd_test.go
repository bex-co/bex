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

package staticserver

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/pintest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// asServed reads the v1alpha1 Apps apps holds through the view, decoded from
// their JSON as the API server sends it, so a resolver test writes its Apps as
// the operator and bex-api do and serves what the static server would.
func asServed(apps client.Reader) client.Reader { return servedApps{apps} }

type servedApps struct{ client.Reader }

func (r servedApps) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	view, ok := list.(*AppList)
	if !ok {
		return r.Reader.List(ctx, list, opts...)
	}
	var apps appv1alpha1.AppList
	if err := r.Reader.List(ctx, &apps, opts...); err != nil {
		return err
	}
	raw, err := json.Marshal(&apps)
	if err != nil {
		return err
	}
	*view = AppList{}
	return json.Unmarshal(raw, view)
}

// served is app as the static server's view decodes it.
func served(t *testing.T, app *appv1alpha1.App) *App {
	t.Helper()
	raw, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	var view App
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	return &view
}

// TestTheViewReadsTheCRDContract (w37/m1136): every field the view decodes is
// a field of the CRD, at the same JSON path and of the same kind. A served
// field renamed or retyped in lego/types/v1alpha1 fails here until the view
// follows it, and that change then rolls the static server, as it must.
func TestTheViewReadsTheCRDContract(t *testing.T) {
	if GroupVersion != appv1alpha1.SchemeGroupVersion {
		t.Errorf("GroupVersion = %v, want the CRD's %v", GroupVersion, appv1alpha1.SchemeGroupVersion)
	}
	if TypeStaticSite != appv1alpha1.TypeStaticSite {
		t.Errorf("TypeStaticSite = %q, the CRD's is %q", TypeStaticSite, appv1alpha1.TypeStaticSite)
	}
	for _, pair := range []struct{ view, crd any }{
		{App{}, appv1alpha1.App{}},
		{AppList{}, appv1alpha1.AppList{}},
		{StaticRoute{}, appv1alpha1.StaticRoute{}},
		{StaticHeader{}, appv1alpha1.StaticHeader{}},
	} {
		view, crd := reflect.TypeOf(pair.view), reflect.TypeOf(pair.crd)
		if view.Name() != crd.Name() {
			t.Errorf("view %s names kind %q, the CRD's is %q", view, view.Name(), crd.Name())
		}
		for _, problem := range pintest.Mismatches(view.Name(), view, crd) {
			t.Error(problem)
		}
	}
}

// TestTheViewDecodesWhatTheAPIServerSends: an App as the API server sends it,
// with fields the static server never reads set too, decodes through the
// static server's scheme into exactly the served fields.
func TestTheViewDecodesWhatTheAPIServerSends(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	// metav1.Time decodes into the local zone.
	created := metav1.NewTime(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC).Local())
	meta := metav1.ObjectMeta{
		Name: "site", Namespace: "ws-a", UID: types.UID("uid-1"), CreationTimestamp: created,
		Annotations: map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"},
	}
	routes := []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}}
	headers := []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}}
	raw, err := json.Marshal(&appv1alpha1.App{
		TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "App"},
		ObjectMeta: meta,
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeStaticSite, Host: "a.example", Hosts: []string{"*.b.example"}, Expose: true,
			Subdomain: "site-x1", SubdomainPolicy: "enabled", Suspended: true, Routes: routes, Headers: headers,
			Repo: "https://example.invalid/r.git", Branch: "main", PublishPath: "dist", Tier: "starter",
			HostRedirects: map[string]string{"old.example": "a.example"},
		},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-3", StaticPrefix: "tea-x/site/rev-3/",
			URL: "https://site-x1.onbex.co",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got App
	if _, _, err := serializer.NewCodecFactory(scheme).UniversalDeserializer().Decode(raw, nil, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	want := App{
		TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "App"},
		ObjectMeta: meta,
		Spec: AppSpec{
			Type: TypeStaticSite, Host: "a.example", Hosts: []string{"*.b.example"}, Expose: true,
			Subdomain: "site-x1", SubdomainPolicy: "enabled", Suspended: true,
			Routes:  []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
			Headers: []StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}},
		},
		Status: AppStatus{ActiveRevision: "rev-3", StaticPrefix: "tea-x/site/rev-3/"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded\n%+v\nwant\n%+v", got, want)
	}
}

// TestTheViewAppliesTheCRDsRules: each rule the view copies from v1alpha1
// answers what v1alpha1's does, for every combination of the fields it reads.
// A rule changed there fails here until the copy follows.
func TestTheViewAppliesTheCRDsRules(t *testing.T) {
	t.Run("hosts", func(t *testing.T) {
		for _, host := range []string{"", "a.example"} {
			for _, hosts := range [][]string{nil, {"a.example"}, {"c.example", "*.d.example", "c.example"}, {"site.onbex.co"}} {
				for _, expose := range []bool{false, true} {
					for _, policy := range []string{"", "enabled", appv1alpha1.SubdomainPolicyDisabled} {
						for _, subdomain := range []string{"", "site-x1"} {
							spec := appv1alpha1.AppSpec{
								Type: appv1alpha1.TypeStaticSite, Host: host, Hosts: hosts, Expose: expose,
								SubdomainPolicy: policy, Subdomain: subdomain,
							}
							view := served(t, &appv1alpha1.App{Spec: spec}).Spec
							for _, base := range []string{"", "onbex.co"} {
								at := strconv.Quote(host) + " " + strings.Join(hosts, ",") + " expose=" + strconv.FormatBool(expose) +
									" policy=" + policy + " subdomain=" + subdomain + " base=" + base
								if got, want := view.effectiveHosts("site", base), spec.EffectiveHosts("site", base); !slices.Equal(got, want) {
									t.Errorf("%s: effectiveHosts = %q, v1alpha1's = %q", at, got, want)
								}
								if got, want := view.usesPlatformHost(base), spec.UsesPlatformHost(base); got != want {
									t.Errorf("%s: usesPlatformHost = %t, v1alpha1's = %t", at, got, want)
								}
							}
							if got, want := view.platformSubdomain("site"), spec.PlatformSubdomain("site"); got != want {
								t.Errorf("subdomain %q: platformSubdomain = %q, v1alpha1's = %q", subdomain, got, want)
							}
						}
					}
				}
			}
		}
	})

	t.Run("wildcard", func(t *testing.T) {
		for _, host := range []string{"", "localhost", "a.example", "api.shop.example.com", "a.", ".a", "*.a.example", "a..b"} {
			if got, want := wildcardHostFor(host), appv1alpha1.WildcardHostFor(host); got != want {
				t.Errorf("wildcardHostFor(%q) = %q, v1alpha1's = %q", host, got, want)
			}
		}
	})

	t.Run("header rules", func(t *testing.T) {
		names := make([]string, 0, 6+4*len(reservedStaticHeaders))
		names = append(names, "", "X-Frame-Options", "Set-Cookie", "Cache-Control", "Upgrade-Insecure-Requests", "Tea")
		for name := range reservedStaticHeaders {
			names = append(names, name, strings.ToLower(name), strings.ToUpper(name), " "+name+"\t")
		}
		for _, name := range names {
			if got, want := reservedStaticHeader(name), appv1alpha1.ReservedStaticHeader(name); got != want {
				t.Errorf("reservedStaticHeader(%q) = %t, v1alpha1's = %t", name, got, want)
			}
		}
		// Every Set-Cookie spelling against values built from the pieces
		// the rule splits and trims on, so a change to either side's parsing
		// shows here.
		pieces := []string{"a=1", ";", "; ", "=", " ", "\t", "Domain", "domain", "DOMAIN", " Domain ", "Domainx", "x.co", ".onbex.co", "Path=/", "Secure"}
		rng := rand.New(rand.NewPCG(37, 1136))
		for _, name := range []string{"Set-Cookie", " set-cookie\t", "SET-COOKIE", "Set-Cookie2", "X-Set-Cookie", ""} {
			for range 2000 {
				var value strings.Builder
				for range 1 + rng.IntN(6) {
					value.WriteString(pieces[rng.IntN(len(pieces))])
				}
				if got, want := crossTenantSetCookie(name, value.String()), appv1alpha1.CrossTenantSetCookie(name, value.String()); got != want {
					t.Errorf("crossTenantSetCookie(%q, %q) = %t, v1alpha1's = %t", name, value.String(), got, want)
				}
			}
		}
	})

	// Every annotation v1alpha1 names, so a platform hold added there fails
	// here until the view holds it too.
	t.Run("platform suspension", func(t *testing.T) {
		keys := annotationKeys(t)
		if len(keys) < len(platformSuspensions) {
			t.Fatalf("read %d annotation keys from v1alpha1, fewer than the view's %d holds", len(keys), len(platformSuspensions))
		}
		for _, key := range append(keys, platformSuspensions[:]...) {
			for _, suspended := range []bool{false, true} {
				app := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{key: "2026-11"}},
					Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Suspended: suspended},
				}
				if got, want := served(t, app).platformSuspended(), app.PlatformSuspended(); got != want {
					t.Errorf("%s, suspended=%t: platformSuspended = %t, v1alpha1's = %t", key, suspended, got, want)
				}
			}
		}
	})
}

// annotationKeys are the values of every exported Annotation constant in
// v1alpha1's source.
func annotationKeys(t *testing.T) []string {
	t.Helper()
	b := pintest.NewBuilder(t, filepath.Join("..", ".."))
	const crd = "github.com/bex-co/bex/lego/types/v1alpha1"
	dir := b.PackageDir(crd)
	fset := token.NewFileSet()
	var keys []string
	for name := range strings.FieldsSeq(b.Go("list", "-f", `{{join .GoFiles " "}}`, crd)) {
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.CONST {
				for _, spec := range gen.Specs {
					keys = append(keys, annotationValues(t, spec.(*ast.ValueSpec))...)
				}
			}
		}
	}
	return keys
}

// annotationValues are the string values of the Annotation names spec
// declares.
func annotationValues(t *testing.T, spec *ast.ValueSpec) []string {
	t.Helper()
	var values []string
	for i, ident := range spec.Names {
		if !strings.HasPrefix(ident.Name, "Annotation") || i >= len(spec.Values) {
			continue
		}
		lit, ok := spec.Values[i].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			t.Fatalf("%s is not a string literal; read its value here another way", ident.Name)
		}
		value, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	return values
}

// TestDeepCopyObjectSharesNothing: the informer cache hands each reader a deep
// copy, so a copy must share no slice or map with the cached object.
func TestDeepCopyObjectSharesNothing(t *testing.T) {
	app := App{
		ObjectMeta: metav1.ObjectMeta{Name: "x", Annotations: map[string]string{"a": "b"}, Finalizers: []string{"f"}},
		Spec: AppSpec{
			Hosts:   []string{"a.example"},
			Routes:  []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
			Headers: []StaticHeader{{Path: "/*", Name: "X-A", Value: "1"}},
		},
	}
	scribble := func(c *App) {
		c.Annotations["a"], c.Finalizers[0] = "changed", "changed"
		c.Spec.Hosts[0], c.Spec.Routes[0].Source, c.Spec.Headers[0].Value = "changed", "changed", "changed"
	}
	for _, tc := range []struct {
		name     string
		original runtime.Object
		mutate   func(runtime.Object)
	}{
		{"App", &app, func(o runtime.Object) { scribble(o.(*App)) }},
		{"AppList", &AppList{Items: []App{app}}, func(o runtime.Object) { scribble(&o.(*AppList).Items[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := json.Marshal(tc.original)
			if err != nil {
				t.Fatal(err)
			}
			copied := tc.original.DeepCopyObject()
			if !reflect.DeepEqual(copied, tc.original) {
				t.Fatalf("copy %+v differs from %+v", copied, tc.original)
			}
			tc.mutate(copied)
			if after, _ := json.Marshal(tc.original); !bytes.Equal(before, after) {
				t.Errorf("changing the copy changed the original:\n%s\nwas\n%s", after, before)
			}
		})
	}
}
