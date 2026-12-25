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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refusalNameApps are the services the refusal-name tests write to: a Free and a
// paid image service, a native one, a static site and a private service.
func refusalNameApps() []*appv1alpha1.App {
	paid := managedImageApp("paid")
	paid.Spec.Tier = "starter"
	free := managedImageApp("web")
	free.Spec.Tier = "free"
	native := managedRepoApp("native")
	native.Spec.Runtime, native.Spec.Builder = "node", "native"
	native.Spec.BuildCommand, native.Spec.StartCommand = "npm ci", "npm start"
	private := managedImageApp("private")
	private.Spec.Type, private.Spec.Tier = appv1alpha1.TypePrivateService, "starter"
	return []*appv1alpha1.App{free, paid, native, private, sampleStaticApp("site")}
}

// TestSettingRefusalNamesTheArgumentTheCallSent: a call that sends several
// settings learns which one was refused, because each refusal names the
// argument as that surface spells it (w34-routine/599, ADR006 § "A refusal names
// the field"). The whole sentence is compared, so none repeats the value sent.
func TestSettingRefusalNamesTheArgumentTheCallSent(t *testing.T) {
	long := strings.Repeat("a", 101)
	env := func(field, value string) string {
		return `{"serviceDetails":{"envSpecificDetails":{"` + field + `":"` + value + `"}}}`
	}
	for _, tc := range []struct {
		name, service string
		args          map[string]any
		body          string
		want          string
		restWant      string // where REST spells the argument differently
	}{
		{name: "schedule on a web service", service: "web", args: map[string]any{"schedule": "* * * * *"},
			body: `{"serviceDetails":{"schedule":"* * * * *"}}`, want: `schedule applies only to a cron job; service "web" is a web_service`},
		{name: "command on a static site", service: "site", args: map[string]any{"command": "echo hi"},
			body: `{"command":"echo hi"}`, want: `command applies only to a cron job; service "site" is a static_site`},
		{name: "schedule and command", service: "web", args: map[string]any{"schedule": "* * * * *", "command": "echo hi"},
			body: `{"schedule":"* * * * *","command":"echo hi"}`, want: `schedule and command apply only to a cron job; service "web" is a web_service`},
		{name: "publishPath on a web service", service: "web", args: map[string]any{"publishPath": "dist"},
			body: `{"serviceDetails":{"publishPath":"dist"}}`, want: `publishPath applies only to a static site; service "web" is a web_service`},
		{name: "a wrong argument beside a right one", service: "web",
			args: map[string]any{"displayName": "ok", "schedule": "* * * * *", "publishPath": "x"},
			body: `{"name":"ok","schedule":"* * * * *","serviceDetails":{"publishPath":"x"}}`,
			want: `schedule applies only to a cron job; service "web" is a web_service`},
		{name: "healthCheckPath without a slash", service: "web", args: map[string]any{"healthCheckPath": "healthz"},
			body: `{"serviceDetails":{"healthCheckPath":"healthz"}}`, want: "healthCheckPath must start with /"},
		{name: "healthCheckPath with a space", service: "web", args: map[string]any{"healthCheckPath": "/a b"},
			body: `{"serviceDetails":{"healthCheckPath":"/a b"}}`, want: "healthCheckPath must not contain whitespace or control characters"},
		{name: "healthCheckPath on a static site", service: "site", args: map[string]any{"healthCheckPath": "/healthz"},
			body: `{"serviceDetails":{"healthCheckPath":"/healthz"}}`, want: "healthCheckPath is not applicable to a static_site; only a web_service has an HTTP health check"},
		{name: "startCommand on a static site", service: "site", args: map[string]any{"startCommand": "npm start"},
			body: env("startCommand", "npm start"), want: "startCommand is not applicable to a static_site"},
		{name: "a Docker start command on a static site", service: "site", args: map[string]any{"startCommand": "npm start"},
			body: env("dockerCommand", "npm start"), want: "startCommand is not applicable to a static_site", restWant: "dockerCommand is not applicable to a static_site"},
		{name: "preDeployCommand on Free", service: "web", args: map[string]any{"preDeployCommand": "migrate"},
			body: `{"serviceDetails":{"preDeployCommand":"migrate"}}`,
			want: "preDeployCommand is available only for paid web services, private services, and background workers; choose a paid plan first"},
		{name: "preDeployCommand on a static site", service: "site", args: map[string]any{"preDeployCommand": "migrate"},
			body: `{"serviceDetails":{"preDeployCommand":"migrate"}}`, want: "preDeployCommand does not apply to a static_site"},
		{name: "dockerfilePath on an image", service: "web", args: map[string]any{"dockerfilePath": "Dockerfile.prod"},
			body: env("dockerfilePath", "Dockerfile.prod"), want: `dockerfilePath only applies to Dockerfile builds; service "web" has no repo to build`},
		{name: "dockerfilePath on a native build", service: "native", args: map[string]any{"dockerfilePath": "Dockerfile.prod"},
			body: env("dockerfilePath", "Dockerfile.prod"), want: "dockerfilePath only applies to a Dockerfile-built service"},
		{name: "dockerContext on an image", service: "web", args: map[string]any{"dockerContext": "api"},
			body: env("dockerContext", "api"), want: `dockerContext only applies to Dockerfile builds; service "web" has no repo to build`},
		{name: "dockerContext on a static site", service: "site", args: map[string]any{"dockerContext": "api"},
			body: env("dockerContext", "api"), want: "dockerContext is not applicable to a static_site"},
		{name: "rootDir on an image", service: "web", args: map[string]any{"rootDir": "api"},
			body: `{"rootDir":"api"}`, want: `rootDir only applies to build-from-git; service "web" has no repo to build`},
		{name: "buildFilter on an image", service: "web", args: map[string]any{"buildFilter": map[string]any{"paths": []string{"api/**"}, "ignoredPaths": []string{}}},
			body: `{"buildFilter":{"paths":["api/**"],"ignoredPaths":[]}}`, want: `buildFilter only applies to build-from-git; service "web" has no repo to build`},
		{name: "cacheProfile on Free", service: "web", args: map[string]any{"cacheProfile": "origin-controlled"},
			body:     `{"serviceDetails":{"cache":{"profile":"origin-controlled"}}}`,
			want:     "cacheProfile must be no-cache: edge caching is not available for free web services; choose a paid plan first",
			restWant: "cache.profile must be no-cache: edge caching is not available for free web services; choose a paid plan first"},
		{name: "cacheProfile on a private service", service: "private", args: map[string]any{"cacheProfile": "origin-controlled"},
			body: `{"serviceDetails":{"cache":{"profile":"origin-controlled"}}}`,
			want: "cacheProfile is available only for web services", restWant: "cache.profile is available only for web services"},
		{name: "renderSubdomainPolicy with no custom domain", service: "web", args: map[string]any{"renderSubdomainPolicy": "disabled"},
			body: `{"serviceDetails":{"renderSubdomainPolicy":"disabled"}}`,
			want: "renderSubdomainPolicy cannot be disabled yet: add a custom domain before disabling the platform subdomain"},
		{name: "displayName too long", service: "web", args: map[string]any{"displayName": long},
			body: `{"displayName":"` + long + `"}`, want: "displayName must be at most 100 Unicode code points"},
		{name: "Render's name for the label", service: "web", args: map[string]any{"displayName": long},
			body: `{"name":"` + long + `"}`, want: "displayName must be at most 100 Unicode code points", restWant: "name must be at most 100 Unicode code points"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(nil, refusalNameApps()...)
			before := getApp(t, cl, tc.service).ResourceVersion
			call, cleanup := appsMCPClientRaw(t, svc)
			defer cleanup()
			restWant := tc.want
			if tc.restWant != "" {
				restWant = tc.restWant
			}
			for _, dryRun := range []bool{true, false} {
				args := map[string]any{"serviceId": tc.service, "dryRun": dryRun}
				for k, v := range tc.args {
					args[k] = v
				}
				if res, text := call("update_service", args); !res.IsError || !strings.HasSuffix(text, ": "+tc.want) || strings.Contains(text, long) {
					t.Errorf("update_service(dryRun=%v) = %s, want %q", dryRun, text, tc.want)
				}
				path := "/v1/services/" + tc.service
				if dryRun {
					path += "?dryRun=true"
				}
				if status, message := restRefusal(t, svc, http.MethodPatch, path, tc.body); status != http.StatusBadRequest || strings.TrimPrefix(message, "bad request: ") != restWant {
					t.Errorf("PATCH %s = %d %q, want 400 %q", path, status, message, restWant)
				}
			}
			if after := getApp(t, cl, tc.service).ResourceVersion; after != before {
				t.Errorf("a refused write changed the service: resourceVersion %s -> %s", before, after)
			}
		})
	}
}

// restRefusal sends one REST request and returns its status and refusal message.
func restRefusal(t *testing.T, svc *Service, method, path, body string) (int, string) {
	t.Helper()
	rec := serveRESTStrict(t, svc, method, path, body)
	var out struct{ Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s = %d %s: %v", method, path, rec.Code, rec.Body, err)
	}
	return rec.Code, out.Message
}

// GraphQL names the setting too where its mutation takes the value as `path` or
// `profile`, and a create names the argument it took (w34-routine/599). The
// exception is setSubdomainPolicy, whose sentence the dashboard shows under its
// switch: TestDisablingTheSubdomainNeedsAnyCustomDomain (w4/142).
func TestSettingRefusalNamesTheSettingOnGraphQLAndCreate(t *testing.T) {
	svc, _ := newService(nil, refusalNameApps()...)
	schema := mustSchema(t, svc)
	for mutation, want := range map[string]string{
		`setHealthCheckPath(id: "web", path: "healthz")`:                                "healthCheckPath must start with /",
		`setCacheProfile(id: "web", profile: "origin-controlled")`:                      "cacheProfile must be no-cache: ",
		`updateCronJob(id: "web", schedule: "* * * * *")`:                               "schedule applies only to a cron job; ",
		`setStaticHeaders(id: "web", headers: [{path: "/*", name: "X-A", value: "1"}])`: "headers apply only to a static site; ",
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(), RequestString: `mutation { ` + mutation + ` { id } }`})
		if len(res.Errors) != 1 || !strings.HasPrefix(res.Errors[0].Message, "bad request: "+want) {
			t.Errorf("%s = %+v, want %q", mutation, res.Errors, want)
		}
	}

	for body, want := range map[string]string{
		`{"name":"` + strings.Repeat("a b", 40) + `","type":"web_service","image":{"imagePath":"nginx:1.27"}}`:                                                                                                                  "name must be at most 100 Unicode code points",
		`{"name":"new","type":"static_site","repo":"https://github.com/acme/site","serviceDetails":{"runtime":"docker","publishPath":"dist","envSpecificDetails":{"dockerCommand":"npm start","dockerfilePath":"Dockerfile"}}}`: "dockerCommand is not applicable to a static_site",
	} {
		if status, message := restRefusal(t, svc, http.MethodPost, "/v1/services", body); status != http.StatusBadRequest || strings.TrimPrefix(message, "bad request: ") != want {
			t.Errorf("POST %s = %d %q, want 400 %q", body, status, message, want)
		}
	}
}
