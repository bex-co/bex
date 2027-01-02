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

package store

import (
	"context"
	"regexp"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/publichost"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGAServiceCannotTakeAPublicBucketsHost: a service whose name has the shape
// of a public bucket's host label (pub-<xid>) would claim <name>.<base domain>,
// the host objectgw serves that bucket at (ADR112 D4), and a service called
// objects would claim the direct API host. It keeps its name and, as for a taken
// subdomain on Render, gets a suffixed slug. A service that is only called
// pub-something is untouched.
func TestPGAServiceCannotTakeAPublicBucketsHost(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	ten, err := st.CreateTenant(ctx, "public-slug", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(ctx, ten.ID) })

	bucketLabel, _ := publichost.Label(ids.New(ids.ObjectBucket))
	create := func(name string) App {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: name, Image: "nginx:1", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatalf("CreateApp(%q): %v", name, err)
		}
		forgetSlugAtCleanup(t, st, app)
		return app
	}

	shaped := create(bucketLabel)
	if shaped.Name != bucketLabel {
		t.Errorf("the service lost its name: %q", shaped.Name)
	}
	if shaped.Slug == bucketLabel || !strings.HasPrefix(shaped.Slug, bucketLabel+"-") || len(shaped.Slug) != len(bucketLabel)+len("-xxxx") {
		t.Errorf("slug = %q, want %s plus a four-character suffix: the bare name is a bucket's host", shaped.Slug, bucketLabel)
	}
	if publichost.Reserved(shaped.Slug) {
		t.Errorf("the suffixed slug %q still has a bucket host's shape", shaped.Slug)
	}
	got, err := st.GetApp(ctx, shaped.ID)
	if err != nil || got.Slug != shaped.Slug {
		t.Errorf("stored slug = %q, %v; want %q", got.Slug, err, shaped.Slug)
	}

	// objects.<base domain> is the direct host of the S3 API (ADR112 D3), so a
	// service called objects gets a suffixed slug too.
	objects := create(publichost.APILabel)
	if objects.Name != publichost.APILabel || objects.Slug == publichost.APILabel || !strings.HasPrefix(objects.Slug, publichost.APILabel+"-") {
		t.Errorf("service %q got name %q and slug %q, want its name kept and a suffixed slug: the bare name is the API's host", publichost.APILabel, objects.Name, objects.Slug)
	}

	// Names that merely start with pub- keep the bare slug: Render lets a service be called that.
	for _, name := range []string{"pub-site", "pub-" + strings.Repeat("z", 20), "pub-" + strings.Repeat("0", 19), "pub", "xpub-" + strings.Repeat("0", 20)} {
		if app := create(name); app.Slug != name {
			t.Errorf("service %q got slug %q, want its own name: only the exact shape of a bucket host is reserved", name, app.Slug)
		}
	}

	// <sbx-id>--<port>.<base domain> is a sandbox port's public URL (w22/m937),
	// so a service of that exact name gets a suffixed slug, and one that only
	// starts with sbx- keeps its own.
	portLabel, _ := sandboxhost.Label(ids.New(ids.Sandbox), 8080)
	if port := create(portLabel); port.Name != portLabel || !strings.HasPrefix(port.Slug, portLabel+"-") || sandboxhost.Reserved(port.Slug) {
		t.Errorf("service %q got name %q and slug %q, want its name kept and a suffixed slug: the bare name is a sandbox port's host", portLabel, port.Name, port.Slug)
	}
	for _, name := range []string{"sbx-site", portLabel + "x", strings.Replace(portLabel, "--", "-", 1)} {
		if app := create(name); app.Slug != name {
			t.Errorf("service %q got slug %q, want its own name: only the exact shape of a sandbox port host is reserved", name, app.Slug)
		}
	}
}

// TestPGASlugIsNoServicesObjectName: the private network of a workspace knows
// each of its services by its slug and by its App's name, "<workspace id>-<name>",
// so no slug starts as those names do. The service keeps the name it was given,
// and the rest of it gets a suffix, as a taken subdomain does on Render.
func TestPGASlugIsNoServicesObjectName(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	tenant := func(name string) Tenant {
		t.Helper()
		ten, err := st.CreateTenant(ctx, name, "hobby")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, ten.ID) })
		return ten
	}
	ten, other := tenant("object-slug"), tenant("object-slug-other")
	create := func(tenantID, name string) App {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: tenantID, Name: name, Image: "nginx:1", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatalf("CreateApp(%q): %v", name, err)
		}
		forgetSlugAtCleanup(t, st, app)
		return app
	}

	for name, rest := range map[string]string{
		CRName(ten.ID, "qz7"):  "qz7",
		CRName(ten.ID, "-qz8"): "qz8", // a slug starts with a letter or digit
	} {
		app := create(ten.ID, name)
		if app.Name != name || !regexp.MustCompile("^"+rest+"-[0-9a-z]{4}$").MatchString(app.Slug) {
			t.Errorf("service %q got name %q and slug %q, want its name kept and %s plus a four-character suffix", name, app.Name, app.Slug, rest)
		}
		if got, err := st.GetApp(ctx, app.ID); err != nil || got.Slug != app.Slug {
			t.Errorf("stored slug = %q, %v; want %q", got.Slug, err, app.Slug)
		}
	}

	// Another workspace's id names nothing on this one's private network.
	for _, name := range []string{CRName(other.ID, "qz9"), ten.ID, ten.ID + "x"} {
		if app := create(ten.ID, name); app.Slug != name {
			t.Errorf("service %q got slug %q, want its own name", name, app.Slug)
		}
	}
}

// TestPGAServiceHasItsPrivateHostsToItself: a service answers on its workspace's
// private network at its slug and at "<slug>-discovery" (docs/ADR041 D1, D6).
// Whichever of two services comes second gets a suffixed slug when it would
// share one of those names with the first, and only then, as Render suffixes a
// subdomain only when it is in use.
func TestPGAServiceHasItsPrivateHostsToItself(t *testing.T) {
	const (
		web    = appv1alpha1.TypeWebService
		pserv  = appv1alpha1.TypePrivateService
		worker = appv1alpha1.TypeBackgroundWorker
		cron   = appv1alpha1.TypeCronJob
		static = appv1alpha1.TypeStaticSite
	)
	type service struct {
		kind, name string
		suffixed   bool // the slug is the name and a suffix, not the bare name
	}
	long := strings.Repeat("q", 60)
	longDiscovery := strings.Repeat("q", 44) + "-50ddcf81-discovery" // ADR041 D6: hashed to fit a DNS label
	for _, tc := range []struct {
		name     string
		services []service
	}{
		{"the service with the discovery host first", []service{{web, "qd1", false}, {web, "qd1-discovery", true}}},
		{"the service called like it first", []service{{web, "qd2-discovery", false}, {web, "qd2", true}}},
		{"a private service and the default type", []service{{pserv, "qd3", false}, {"", "qd3-discovery", true}}},
		{"a worker, which has a discovery host and no address", []service{{worker, "qd4", false}, {pserv, "qd4-discovery", true}}},
		{"a service called like a worker", []service{{web, "qd5", false}, {worker, "qd5-discovery", false}}},
		{"a long slug", []service{{web, long, false}, {web, longDiscovery, true}}},
		{"alone", []service{{web, "qd6-discovery", false}}},
		{"a static site and a cron job have no discovery host", []service{{static, "qd7", false}, {web, "qd7-discovery", false}, {cron, "qd8", false}, {web, "qd8-discovery", false}}},
		{"a static site has no private address", []service{{web, "qd9", false}, {static, "qd9-discovery", false}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newReplayTestStore(t)
			ctx := context.Background()
			ten, err := st.CreateTenant(ctx, "private-hosts", "hobby")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(ctx, ten.ID) })
			for _, want := range tc.services {
				app, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: want.name, Type: want.kind, Image: "nginx:1", Port: 80, Replicas: 1, Tier: "starter"})
				if err != nil {
					t.Fatalf("CreateApp(%q): %v", want.name, err)
				}
				forgetSlugAtCleanup(t, st, app)
				pattern := "^" + want.name + "$"
				if want.suffixed {
					pattern = "^" + want.name + "-[0-9a-z]{4}$"
				}
				if app.Name != want.name || !regexp.MustCompile(pattern).MatchString(app.Slug) {
					t.Errorf("service %q got name %q and slug %q, want its name kept and a slug like %s", want.name, app.Name, app.Slug, pattern)
				}
			}
		})
	}
}

// TestPGAnotherWorkspacesPrivateHostsAreItsOwn: each workspace has a private
// network of its own, and a deleted service answers on none, so neither keeps a
// service from the bare slug.
func TestPGAnotherWorkspacesPrivateHostsAreItsOwn(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	create := func(tenantID, name string) App {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: tenantID, Name: name, Image: "nginx:1", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatalf("CreateApp(%q): %v", name, err)
		}
		forgetSlugAtCleanup(t, st, app)
		return app
	}
	var tenants []string
	for _, name := range []string{"private-hosts-a", "private-hosts-b"} {
		ten, err := st.CreateTenant(ctx, name, "hobby")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, ten.ID) })
		tenants = append(tenants, ten.ID)
	}

	create(tenants[0], "qe1")
	if app := create(tenants[1], "qe1-discovery"); app.Slug != app.Name {
		t.Errorf("service %q got slug %q beside another workspace's, want its own name", app.Name, app.Slug)
	}
	gone := create(tenants[0], "qe2")
	if err := st.DeleteApp(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	if app := create(tenants[0], "qe2-discovery"); app.Slug != app.Name {
		t.Errorf("service %q got slug %q after the other was deleted, want its own name", app.Name, app.Slug)
	}
}
