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

package apps

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const namesBlueprintID = "blp-names"

// servicesFile declares one image-backed web service per name, as typed: the
// first runs nginx:1, the second nginx:2.
func servicesFile(names ...string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	for i, name := range names {
		fmt.Fprintf(&b, "  - name: %q\n    type: web\n    runtime: image\n    plan: starter\n    image: {url: nginx:%d}\n", name, i+1)
	}
	return b.String()
}

// shownApp is tea-a's web service with resource name resource, shown as shown,
// as servicesFile declares it.
func shownApp(resource, shown string) *appv1alpha1.App {
	app := webApp("tea-a", resource, "nginx:1")
	app.Spec.Tier, app.Spec.Subdomain = "starter", resource
	if shown != resource {
		app.Spec.DisplayName = shown
	}
	return app
}

// managed is app under Blueprint namesBlueprintID, whose last sync declared it
// as declared; "" for a service last synced before w6/518, which recorded none.
func managed(app *appv1alpha1.App, declared string) *appv1alpha1.App {
	app.Labels[core.LabelBlueprint] = namesBlueprintID
	if declared != "" {
		app.Annotations = map[string]string{annotationBlueprintServiceName: declared}
	}
	return app
}

// namesService is tea-a holding apps and the Blueprint namesBlueprintID of file,
// which has a claim on each of claims.
func namesService(t *testing.T, file string, claims []string, apps ...*appv1alpha1.App) (*Service, *fakeBlueprintStore, context.Context) {
	t.Helper()
	svc, _, ctx := tenantStackService(apps...)
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: namesBlueprintID, TenantID: "tea-a", Name: "names", Repo: "https://github.com/acme/names", Branch: "main",
		Path: "render.yaml", Manifest: file, Status: store.BlueprintStatusInSync,
	})
	for _, claim := range claims {
		fs.claims[claimKey("tea-a", store.BlueprintClaimService, claim)] = namesBlueprintID
	}
	svc.Blueprints = fs
	svc.GitFetcher = fakeBlueprintFetcher{contents: file, sha: "abc1234"}
	return svc, fs, ctx
}

// liveServices is what tea-a runs: each service's shown name and spec, by
// resource name.
func liveServices(t *testing.T, svc *Service) map[string]string {
	t.Helper()
	var list appv1alpha1.AppList
	if err := svc.Client.List(context.Background(), &list, client.InNamespace("tea-a")); err != nil {
		t.Fatal(err)
	}
	live := map[string]string{}
	for i := range list.Items {
		app := &list.Items[i]
		live[core.AppPublicName(app)] = fmt.Sprintf("%q by %q: %+v", core.DisplayedAppName(app), app.Labels[core.LabelBlueprint], app.Spec)
	}
	return live
}

// syncNames syncs namesBlueprintID with file.
func syncNames(ctx context.Context, t *testing.T, svc *Service, file string) SyncBlueprintResult {
	t.Helper()
	res, err := svc.SyncBlueprint(ctx, namesBlueprintID, "tea-a", file, "", nil)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	return res
}

// Every shape a service a Blueprint manages can have before w6/518 deploys, and
// every one it can get after: the plan of the file it was declared by changes
// nothing, and so does the sync. Finding none would create a second service and
// release the first.
func TestASyncFindsEveryShapeOfAManagedService(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []string
		apps    []*appv1alpha1.App // the managed ones in the order of their entries
		claims  []string           // by default, each managed service's resource name
	}{
		{name: "named as its entry", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "")}},
		{name: "named as its entry, synced since", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "web")}},
		{name: "free-form name (since w5/m150)", entries: []string{" Web API "}, apps: []*appv1alpha1.App{managed(shownApp("web-api", " Web API "), "")}},
		{name: "free-form name, trimmed before w4/383", entries: []string{" Web API "}, apps: []*appv1alpha1.App{managed(shownApp("web-api", "Web API"), "")}},
		{name: "claimed under its raw name before w5/m150, so shown as it", entries: []string{"web-1"}, apps: []*appv1alpha1.App{managed(shownApp("web-1", "web-1"), "")}},
		{name: "file in another case than the service shows", entries: []string{"Web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "")}},
		{name: "file with other spaces than the service shows", entries: []string{"my  api"}, apps: []*appv1alpha1.App{managed(shownApp("my-api", "my api"), "")}},
		{name: "renamed", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "Storefront"), "")}},
		{name: "renamed, synced since", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "Storefront"), "web")}},
		{name: "renamed, and another service took the name", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "Storefront"), ""), shownApp("web-ab12", "web")}},
		{name: "renamed, synced since, and another service took the name", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "Storefront"), "web"), shownApp("web-ab12", "web")}},
		{name: "suffixed resource name, adopted", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web-ab12", "web"), "web"), shownApp("web", "Web")}},
		{name: "suffixed resource name, adopted and renamed", entries: []string{"web"}, apps: []*appv1alpha1.App{managed(shownApp("web-ab12", "Storefront"), "web"), shownApp("web", "Web")}},
		{name: "suffixed resource name, declared by it before w6/518", entries: []string{"web-ab12"}, apps: []*appv1alpha1.App{managed(shownApp("web-ab12", "web"), "")}},
		{name: "suffixed resource name declared before w6/518, beside the one shown", entries: []string{"web-ab12"}, apps: []*appv1alpha1.App{managed(shownApp("web-ab12", "Web"), ""), shownApp("web", "web")}},
		{name: "accents dropped before w4/385", entries: []string{"Ünï form"}, apps: []*appv1alpha1.App{managed(shownApp("n-form", "Ünï form"), "")}, claims: []string{"uni-form"}},
		{name: "accents dropped, claimed by its own name", entries: []string{"Ünï form"}, apps: []*appv1alpha1.App{managed(shownApp("n-form", "Ünï form"), "")}},
		{name: "no Latin letters before w4/385", entries: []string{"前端"}, apps: []*appv1alpha1.App{managed(shownApp("resource", "前端"), "")}, claims: []string{blueprintResourceSlug("前端")}},
		{name: "hyphen run before w8/230", entries: []string{"my--app"}, apps: []*appv1alpha1.App{managed(shownApp("my--app", "my--app"), "")}, claims: []string{"my-app"}},
		{name: "hyphen run, file spelled as today's resource name", entries: []string{"my-app"}, apps: []*appv1alpha1.App{managed(shownApp("my--app", "my--app"), "")}, claims: []string{"my-app"}},
		{name: "two that share a slug", entries: []string{"web", " web ", "Web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "web"), managed(shownApp("web-aa11", " web "), " web "), managed(shownApp("web-bb22", "Web"), "Web")}},
		{name: "shown under one name with another, from before w8/m47", entries: []string{"web"}, apps: []*appv1alpha1.App{shownApp("api", "web"), managed(shownApp("web", "web"), "")}},
		{name: "two shown under one name, both managed", entries: []string{"api", "web"}, apps: []*appv1alpha1.App{managed(shownApp("api", "web"), ""), managed(shownApp("web", "web"), "")}},
		{name: "two that swapped names before w6/518", entries: []string{"api", "web"}, apps: []*appv1alpha1.App{managed(shownApp("api", "web"), ""), managed(shownApp("web", "api"), "")}},
		{name: "two that swapped free-form names before w6/518", entries: []string{"My API", "My Web"}, apps: []*appv1alpha1.App{managed(shownApp("my-api", "My Web"), ""), managed(shownApp("my-web", "My API"), "")}},
		{name: "renamed as another entry is created", entries: []string{"api", "web"}, apps: []*appv1alpha1.App{managed(shownApp("api", "API"), ""), managed(shownApp("web", "api"), "")}},
		{name: "two that swapped names", entries: []string{"api", "web"}, apps: []*appv1alpha1.App{managed(shownApp("api", "web"), "api"), managed(shownApp("web", "api"), "web")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := servicesFile(tc.entries...)
			var claims []string
			entryOf := map[string]string{} // by resource name
			for _, app := range tc.apps {
				if app.Labels[core.LabelBlueprint] != "" {
					resource := app.Labels[core.LabelServiceName]
					entryOf[resource] = tc.entries[len(claims)]
					claims = append(claims, resource)
					app.Spec.Image = fmt.Sprintf("nginx:%d", len(claims))
				}
			}
			if tc.claims != nil {
				claims = tc.claims
			}
			svc, fs, ctx := namesService(t, file, claims, tc.apps...)
			before, claimed := liveServices(t, svc), maps.Clone(fs.claims)

			validation, err := svc.ValidateBlueprint(ctx, "tea-a", file, namesBlueprintID)
			if err != nil || !validation.Valid || validation.Plan == nil {
				t.Fatalf("validate: %+v, %v", validation, err)
			}
			for _, action := range validation.Plan.Actions {
				if action.Operation != BlueprintPlanNoop || action.Kind != BlueprintResourceService {
					t.Errorf("the plan has %+v, want nothing to do", action)
				}
			}
			for range 2 { // the first records the names, the second reads them
				if res := syncNames(ctx, t, svc, file); len(res.DetachedResources) != 0 {
					t.Errorf("the sync detached %+v", res.DetachedResources)
				}
				if after := liveServices(t, svc); !reflect.DeepEqual(after, before) {
					t.Errorf("services after the sync:\n%+v\nwant them unchanged:\n%+v", after, before)
				}
			}
			for key, owner := range claimed {
				if tc.claims == nil && fs.claims[key] != owner {
					t.Errorf("claim on %s = %q, want %q kept", key.Name, fs.claims[key], owner)
				}
			}
			view, err := svc.GetBlueprintByID(ctx, ids.BlueprintPublicID(namesBlueprintID), "tea-a")
			if err != nil || len(view.Resources) != len(tc.entries) {
				t.Errorf("the Blueprint lists %+v (%v), want its %d services", view.Resources, err, len(tc.entries))
			}
			// The name recorded, and the service renamed again: still the same one.
			var list appv1alpha1.AppList
			if err := svc.Client.List(ctx, &list, client.InNamespace("tea-a"), client.MatchingLabels{core.LabelBlueprint: namesBlueprintID}); err != nil {
				t.Fatal(err)
			}
			for i := range list.Items {
				app := &list.Items[i]
				resource := core.AppPublicName(app)
				if declared := app.Annotations[annotationBlueprintServiceName]; declared != entryOf[resource] {
					t.Errorf("%s records %q as its declared name, want %q", resource, declared, entryOf[resource])
				}
				app.Spec.DisplayName = "Renamed " + app.Name
				if err := svc.Client.Update(ctx, app); err != nil {
					t.Fatal(err)
				}
			}
			before = liveServices(t, svc)
			syncNames(ctx, t, svc, file)
			if after := liveServices(t, svc); !reflect.DeepEqual(after, before) {
				t.Errorf("services after a rename and a sync:\n%+v\nwant them unchanged:\n%+v", after, before)
			}
		})
	}
}

// shownByResource is tea-a's services as resource name to shown name.
func shownByResource(t *testing.T, svc *Service) map[string]string {
	t.Helper()
	var list appv1alpha1.AppList
	if err := svc.Client.List(context.Background(), &list, client.InNamespace("tea-a")); err != nil {
		t.Fatal(err)
	}
	shown := map[string]string{}
	for i := range list.Items {
		shown[core.AppPublicName(&list.Items[i])] = core.DisplayedAppName(&list.Items[i])
	}
	return shown
}

// A resource is its name on Render, so an entry in another case or with other
// spaces than a service shows is another service, created beside it under a
// resource name the plan already gave it.
func TestAnEntryWithAnotherSpellingIsAnotherService(t *testing.T) {
	spaced, upper := derivedResourceName(" web ", "web", 0), derivedResourceName("Web", "web", 0)
	for _, tc := range []struct {
		name     string
		entries  []string
		apps     []*appv1alpha1.App
		want     map[string]string
		detached []string
	}{
		{name: "two in one file", entries: []string{"web", " web "}, want: map[string]string{"web": "web", spaced: " web "}},
		{name: "in the other order", entries: []string{" web ", "web"}, want: map[string]string{"web": "web", spaced: " web "}},
		{name: "alone beside a service it does not manage", entries: []string{"Web"}, apps: []*appv1alpha1.App{shownApp("web", "web")},
			want: map[string]string{"web": "web", upper: "Web"}},
		{name: "beside one that has its slug and shows another name", entries: []string{"web"}, apps: []*appv1alpha1.App{shownApp("web", "Storefront")},
			want: map[string]string{"web": "Storefront", derivedResourceName("web", "web", 0): "web"}},
		{name: "of a service it managed under the old spelling", entries: []string{"Web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "web")},
			want: map[string]string{"web": "web", upper: "Web"}, detached: []string{"web"}},
		{name: "of a service it manages, which keeps its own entry", entries: []string{"web", "Web"}, apps: []*appv1alpha1.App{managed(shownApp("web", "web"), "")},
			want: map[string]string{"web": "web", upper: "Web"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := servicesFile(tc.entries...)
			var claims []string
			for _, app := range tc.apps {
				if app.Labels[core.LabelBlueprint] != "" {
					claims = append(claims, app.Labels[core.LabelServiceName])
				}
			}
			svc, _, ctx := namesService(t, file, claims, tc.apps...)
			validation, err := svc.ValidateBlueprint(ctx, "tea-a", file, namesBlueprintID)
			if err != nil || !validation.Valid {
				t.Fatalf("validate: %+v, %v", validation, err)
			}
			if got := slices.Sorted(slices.Values(validation.Plan.Services)); !slices.Equal(got, slices.Sorted(slices.Values(tc.entries))) {
				t.Errorf("validation names the services %q, want them as typed %q", got, tc.entries)
			}
			var planned []string
			for _, action := range validation.Plan.Actions {
				if action.Operation == BlueprintPlanCreate {
					planned = append(planned, action.Name)
				}
			}
			first := syncNames(ctx, t, svc, file)
			got := shownByResource(t, svc)
			if !maps.Equal(got, tc.want) {
				t.Fatalf("services = %q, want %q", got, tc.want)
			}
			var created []string
			for resource := range got {
				if !slices.ContainsFunc(tc.apps, func(a *appv1alpha1.App) bool { return a.Labels[core.LabelServiceName] == resource }) {
					created = append(created, resource)
				}
			}
			slices.Sort(created)
			slices.Sort(planned)
			if !slices.Equal(created, planned) {
				t.Errorf("the sync created %q, the plan said %q", created, planned)
			}
			var detached []string
			for _, r := range first.DetachedResources {
				detached = append(detached, r.Name)
			}
			if !slices.Equal(detached, tc.detached) {
				t.Errorf("the sync detached %q, want %q", detached, tc.detached)
			}
			before := liveServices(t, svc)
			if res := syncNames(ctx, t, svc, file); len(res.DetachedResources) != 0 {
				t.Errorf("a second sync detached %+v", res.DetachedResources)
			}
			if after := liveServices(t, svc); !reflect.DeepEqual(after, before) {
				t.Errorf("services after a second sync:\n%+v\nwant them unchanged:\n%+v", after, before)
			}
		})
	}
}

// A claim from before w4/385, w8/230 or w6/465 names the slug of a service that
// kept another resource name: a file that drops the service detaches it still.
func TestASyncDetachesADroppedServiceClaimedUnderItsSlug(t *testing.T) {
	file := servicesFile("other")
	svc, _, ctx := namesService(t, file, []string{"uni-form"}, managed(shownApp("n-form", "Ünï form"), ""))
	if res := syncNames(ctx, t, svc, file); len(res.DetachedResources) != 1 || res.DetachedResources[0].Name != "Ünï form" {
		t.Errorf("detached %+v, want the dropped service", res.DetachedResources)
	}
	if got, want := shownByResource(t, svc), map[string]string{"n-form": "Ünï form", "other": "other"}; !maps.Equal(got, want) {
		t.Errorf("services = %q, want %q", got, want)
	}
}

// A service leaves its Blueprint with no name recorded, so one that takes it up
// again later finds it by the name it shows then.
func TestADisconnectClearsTheRecordedServiceName(t *testing.T) {
	file := servicesFile("web")
	svc, _, ctx := namesService(t, file, []string{"web"}, managed(shownApp("web", "Storefront"), "web"))
	if err := svc.DisconnectBlueprint(ctx, namesBlueprintID, "tea-a"); err != nil {
		t.Fatal(err)
	}
	var list appv1alpha1.AppList
	if err := svc.Client.List(ctx, &list, client.InNamespace("tea-a")); err != nil || len(list.Items) != 1 {
		t.Fatalf("services = %d, %v", len(list.Items), err)
	}
	if name, ok := list.Items[0].Annotations[annotationBlueprintServiceName]; ok {
		t.Errorf("a service no Blueprint manages records the declared name %q", name)
	}
}

// References read the declared service they name. One spelled another way than
// any entry reads the one that shares its slug, as every file written before
// w6/518 could, and none when two do.
func TestAReferenceAmongServicesThatShareASlug(t *testing.T) {
	names := newBlueprintServiceNames([]string{"Web", "web", "Api"})
	names.shown = map[string]string{"Storefront": "shop"}
	names.legacy = map[string]string{"uni": "n"}
	for ref, want := range map[string]string{
		"web":        "web",
		"Web":        derivedResourceName("Web", "web", 0),
		"WEB":        "WEB",
		"api":        "api",
		"Api":        "api",
		"Storefront": "shop",
		"Ünï":        "n",
		"Gone Away":  "gone-away",
	} {
		if got := names.target(ref); got != want {
			t.Errorf("target(%q) = %q, want %q", ref, got, want)
		}
	}
}

// A name an entry gets is a valid resource name that keeps no hyphen run, the
// same one on every compile, whatever the order of the file.
func TestADeclaredNameGetsAStableResourceName(t *testing.T) {
	long := strings.Repeat("a", appv1alpha1.MaxResourceNameLength-6) + " bcd"
	held := func(resource string) bool { return resource == blueprintResourceSlug(long) }
	first := blueprintServiceNames{declared: map[string]string{}, typed: map[string]string{}}
	first.declare([]string{long, "WEB", "Web", "web"}, held)
	second := blueprintServiceNames{declared: map[string]string{}, typed: map[string]string{}}
	second.declare([]string{long, "WEB", "Web", "web"}, held)
	if !maps.Equal(first.declared, second.declared) {
		t.Errorf("two compiles name them %q and %q", first.declared, second.declared)
	}
	if first.declared["web"] != "web" {
		t.Errorf("web is %q, want its own name", first.declared["web"])
	}
	seen := map[string]string{}
	for name, resource := range first.declared {
		if !slugKeepsName(resource) {
			t.Errorf("%q gets %q, which is no routable resource name", name, resource)
		}
		if other := seen[resource]; other != "" {
			t.Errorf("%q and %q both get %q", name, other, resource)
		}
		seen[resource] = name
	}
}

// The copies of a create_new Blueprint keep two names that share a slug apart,
// and a second sync finds them.
func TestCopiesOfServicesThatShareASlug(t *testing.T) {
	file := servicesFile("web", "Web")
	svc, _, ctx := namesService(t, file, nil, shownApp("web", "web"), shownApp("web-zz99", "Web"))
	created, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
		Repo: "https://github.com/acme/copies", Branch: "main", ExistingResources: "create_new",
	})
	if err != nil {
		t.Fatal(err)
	}
	shown := slices.Sorted(maps.Values(shownByResource(t, svc)))
	want := slices.Sorted(slices.Values([]string{"web", "Web", "web-" + created.ResourceSuffix, "Web-" + created.ResourceSuffix}))
	if !slices.Equal(shown, want) {
		t.Fatalf("services show %q, want %q", shown, want)
	}
	before := liveServices(t, svc)
	if _, err := svc.SyncBlueprint(ctx, created.ID, "tea-a", file, "", nil); err != nil {
		t.Fatal(err)
	}
	if after := liveServices(t, svc); !reflect.DeepEqual(after, before) {
		t.Errorf("services after a sync of the copies:\n%+v\nwant them unchanged:\n%+v", after, before)
	}
}

// Each of two services that share a slug asks for its own value, on the plan's
// prompts, GraphQL's envVarValues and the apply.
func TestPromptsOfServicesThatShareASlug(t *testing.T) {
	entry := func(name string) string {
		return strings.TrimPrefix(servicesFile(name), "services:\n") + "    envVars:\n      - {key: TOKEN, sync: false}\n"
	}
	file := "services:\n" + entry("web") + entry("Web")
	svc, _, ctx := namesService(t, file, nil)
	st, _, err := svc.compileStack(ctx, DeployRequest{Manifest: file}, "", svc.newWorkspaceSnapshot(ctx))
	if err != nil {
		t.Fatal(err)
	}
	var prompts []string
	for _, v := range requiredManualEnvVarsFromStack(st, nil) {
		prompts = append(prompts, v.ServiceName)
	}
	slices.Sort(prompts)
	if !slices.Equal(prompts, []string{"Web", "web"}) {
		t.Fatalf("prompts are for %q, want one for each service as typed", prompts)
	}
	values, err := blueprintEnvVarValues([]any{
		map[string]any{"serviceName": "web", "key": "TOKEN", "value": "lower"},
		map[string]any{"serviceName": "Web", "key": "TOKEN", "value": "upper"},
	})
	if err != nil {
		t.Fatal(err)
	}
	manual := manualEnvVarValues([]ManualEnvVar{
		{ServiceType: "webService", ServiceName: "web", Key: "TOKEN", Value: ptr.To("lower")},
		{ServiceType: "webService", ServiceName: "Web", Key: "TOKEN", Value: ptr.To("upper")},
	})
	for surface, values := range map[string]map[string]string{"GraphQL envVarValues": values, "manualEnvVars": manual} {
		st, _, err := svc.compileStack(ctx, DeployRequest{Manifest: file, EnvVarValues: values}, "", svc.newWorkspaceSnapshot(ctx))
		if err != nil {
			t.Fatalf("%s: %v", surface, err)
		}
		got := map[string]string{}
		for _, parsed := range st.services {
			got[parsed.typedName()] = parsed.seedLiterals["TOKEN"]
		}
		if want := map[string]string{"web": "lower", "Web": "upper"}; !maps.Equal(got, want) {
			t.Errorf("%s gives %q, want %q", surface, got, want)
		}
	}
}

// A generated file names each service as it shows, so a Blueprint of it finds
// the services it was generated from, two that share a slug included.
func TestAGeneratedBlueprintFindsTheServicesItNames(t *testing.T) {
	web, upper, renamed := shownApp("web", "web"), shownApp("web-ab12", "Web"), shownApp("api", "Storefront")
	svc, _, ctx := namesService(t, "", nil, web, upper, renamed)
	var idsOf []string
	for _, app := range []*appv1alpha1.App{web, upper, renamed} {
		idsOf = append(idsOf, app.Labels[core.LabelAppID])
	}
	generated, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: idsOf})
	if err != nil {
		t.Fatal(err)
	}
	validation, err := svc.ValidateBlueprint(ctx, "tea-a", generated.Manifest, namesBlueprintID)
	if err != nil || !validation.Valid {
		t.Fatalf("validate the generated file: %+v, %v\n%s", validation, err, generated.Manifest)
	}
	for _, action := range validation.Plan.Actions {
		if action.Operation == BlueprintPlanCreate {
			t.Errorf("the generated file creates %+v", action)
		}
	}
	before := slices.Sorted(maps.Keys(liveServices(t, svc)))
	syncNames(ctx, t, svc, generated.Manifest)
	if after := slices.Sorted(maps.Keys(liveServices(t, svc))); !slices.Equal(after, before) {
		t.Errorf("services after a sync of the generated file = %q, want %q", after, before)
	}
}
