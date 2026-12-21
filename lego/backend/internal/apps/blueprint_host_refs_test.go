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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// hostRefLocation is one validation entry's display path and authored
// line/column.
type hostRefLocation struct {
	path         any
	line, column any
}

// hostRefLocations are the validation entries' locations, in returned order.
func hostRefLocations(v BlueprintValidation) []hostRefLocation {
	got := make([]hostRefLocation, 0, len(v.Errors))
	for _, e := range v.Errors {
		got = append(got, hostRefLocation{ptrValue(e.Path), ptrValue(e.Line), ptrValue(e.Column)})
	}
	return got
}

// TestValidateBlueprintLocatesEveryMissingHostReference (w8/m74, sweep 314):
// a missing fromService host target is located at its own authored envVars
// entry. The pointer used to be recovered by matching quoted names in the
// message, so a valid self-reference, an earlier entry naming the same target,
// or another service's valid reference to the consumer took the error.
func TestValidateBlueprintLocatesEveryMissingHostReference(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
		want     []hostRefLocation
	}{
		{
			name: "self-only",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: OWN_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-consumer
      property: host
`,
			want: []hostRefLocation{},
		},
		{
			name: "missing-only",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
`,
			want: []hostRefLocation{{"services[0].envVars[0]", 9, 5}},
		},
		{
			name: "self-before-missing",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: OWN_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-consumer
      property: host
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
`,
			want: []hostRefLocation{{"services[0].envVars[1]", 14, 5}},
		},
		{
			name: "missing-before-self",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
  - key: OWN_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-consumer
      property: host
`,
			want: []hostRefLocation{{"services[0].envVars[0]", 9, 5}},
		},
		{
			name: "two-missing-same-target",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: MISSING_ONE
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
  - key: MISSING_TWO
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
`,
			want: []hostRefLocation{{"services[0].envVars[0]", 9, 5}, {"services[0].envVars[1]", 14, 5}},
		},
		{
			name: "project-self-before-missing",
			manifest: `projects:
- name: qa314-ebe6d7-project
  environments:
  - name: production
    services:
    - type: web
      name: qa314-ebe6d7-consumer
      runtime: image
      image:
        url: nginx:1.27
      plan: free
      envVars:
      - key: OWN_HOST
        fromService:
          type: web
          name: qa314-ebe6d7-consumer
          property: host
      - key: MISSING_HOST
        fromService:
          type: web
          name: qa314-ebe6d7-missing
          property: host
`,
			want: []hostRefLocation{{"projects[0].environments[0].services[0].envVars[1]", 18, 9}},
		},
		{
			name: "project-two-missing-same-target",
			manifest: `projects:
- name: qa314-ebe6d7-project
  environments:
  - name: production
    services:
    - type: web
      name: qa314-ebe6d7-consumer
      runtime: image
      image:
        url: nginx:1.27
      plan: free
      envVars:
      - key: MISSING_ONE
        fromService:
          type: web
          name: qa314-ebe6d7-missing
          property: host
      - key: MISSING_TWO
        fromService:
          type: web
          name: qa314-ebe6d7-missing
          property: host
`,
			want: []hostRefLocation{{"projects[0].environments[0].services[0].envVars[0]", 13, 9}, {"projects[0].environments[0].services[0].envVars[1]", 18, 9}},
		},
		{
			name: "cross-consumer-valid-reference-before-missing",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: OWN_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-consumer-two
      property: host
- type: web
  name: qa314-ebe6d7-consumer-two
  runtime: image
  image:
    url: nginx:1.27
  plan: starter
  envVars:
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
`,
			want: []hostRefLocation{{"services[1].envVars[0]", 21, 5}},
		},
		{
			name: "cross-consumer-two-missing-same-target",
			manifest: `services:
- type: web
  name: qa314-ebe6d7-consumer
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
- type: web
  name: qa314-ebe6d7-consumer-two
  runtime: image
  image:
    url: nginx:1.27
  plan: free
  envVars:
  - key: MISSING_HOST
    fromService:
      type: web
      name: qa314-ebe6d7-missing
      property: host
`,
			want: []hostRefLocation{{"services[0].envVars[0]", 9, 5}, {"services[1].envVars[0]", 21, 5}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newBlueprintValidator(t)
			svc.Workspace = fakeWorkspace{"id-a": connOwner}
			v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, tc.manifest, "")
			if err != nil {
				t.Fatal(err)
			}
			if v.Valid != (len(tc.want) == 0) {
				t.Fatalf("valid = %v, errors %+v", v.Valid, v.Errors)
			}
			if got := hostRefLocations(v); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("locations = %v, want %v", got, tc.want)
			}
			for _, e := range v.Errors {
				if !strings.Contains(e.Error, `fromService references unknown service "qa314-ebe6d7-missing"`) {
					t.Errorf("message changed: %q", e.Error)
				}
			}
		})
	}
}

// Repeated keys and earlier literals do not move a missing host's location:
// the authored ordinal locates it, not the first entry sharing its key.
func TestValidateBlueprintLocatesRepeatedKeyMissingHost(t *testing.T) {
	const manifest = `services:
  - type: web
    name: consumer
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - {key: UPSTREAM, value: literal}
      - {key: OTHER, value: x}
      - {key: UPSTREAM, fromService: {type: web, name: absent, property: host}}
      - {key: UPSTREAM, fromService: {type: web, name: absent, property: host}}
`
	svc := newBlueprintValidator(t)
	svc.Workspace = fakeWorkspace{"id-a": connOwner}
	v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []hostRefLocation{{"services[0].envVars[2]", 9, 9}, {"services[0].envVars[3]", 10, 9}}
	if got := hostRefLocations(v); v.Valid || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("locations = %v (valid %v), want %v", got, v.Valid, want)
	}
}

// existingHostTargets are one workspace App per actual service kind, plus one
// whose stored type is empty (the web_service default).
var existingHostTargets = map[string]string{
	"ex-web":     appv1alpha1.TypeWebService,
	"ex-pserv":   appv1alpha1.TypePrivateService,
	"ex-worker":  appv1alpha1.TypeBackgroundWorker,
	"ex-cron":    appv1alpha1.TypeCronJob,
	"ex-static":  appv1alpha1.TypeStaticSite,
	"ex-default": "",
}

// existingHostService is a validator whose workspace already holds every
// existingHostTargets App.
func existingHostService(t *testing.T) *Service {
	t.Helper()
	apps := make([]*appv1alpha1.App, 0, len(existingHostTargets))
	for name, appType := range existingHostTargets {
		apps = append(apps, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{core.LabelTenant: connOwner, core.LabelServiceName: name}},
			Spec:       appv1alpha1.AppSpec{Type: appType, Tier: "starter", Image: "nginx:1.27", Port: 3000, Subdomain: name + "-slug"},
		})
	}
	return workspaceValidator(t, apps...)
}

// existingHostManifest is one consumer referencing target's host with refType,
// at the root or nested in a project environment, plus extra declarations.
func existingHostManifest(nested bool, refType, target, extra string) string {
	services := fmt.Sprintf(`- type: web
  name: consumer
  runtime: image
  image: {url: nginx:1.27}
  envVars:
    - key: UPSTREAM
      fromService:
        type: %s
        name: %s
        property: host
%s`, refType, target, extra)
	if !nested {
		return "services:\n" + services
	}
	indented := strings.ReplaceAll(strings.TrimRight(services, "\n"), "\n", "\n        ")
	return "projects:\n  - name: proj\n    environments:\n      - name: production\n        services:\n        " + indented + "\n"
}

// TestValidateBlueprintChecksExistingHostTargets (w8/m74, sweep 316): a host
// reference to an App that already exists in the workspace is held to the
// same contract as a declared sibling (w8/081, w8/096) — its supplied type
// must name the target's actual kind, and the target must have a network
// address (web/private only). Both used to validate clean.
func TestValidateBlueprintChecksExistingHostTargets(t *testing.T) {
	const (
		mismatch  = "does not match"
		noAddress = "has no network address"
		unknown   = "fromService references unknown service"
	)
	for _, tc := range []struct {
		target, refType string
		extra           string // further declarations
		want            string // "" = valid; else the refusal's message fragment
		field           string // the refusal's path under envVars[0]
	}{
		{target: "ex-web", refType: "web"},
		{target: "ex-pserv", refType: "pserv"},
		{target: "ex-default", refType: "web"},
		{target: "ex-web", refType: "worker", want: mismatch, field: ".fromService.type"},
		{target: "ex-web", refType: "pserv", want: mismatch, field: ".fromService.type"},
		{target: "ex-pserv", refType: "web", want: mismatch, field: ".fromService.type"},
		{target: "ex-default", refType: "worker", want: mismatch, field: ".fromService.type"},
		{target: "ex-worker", refType: "web", want: mismatch, field: ".fromService.type"},
		{target: "ex-worker", refType: "worker", want: noAddress},
		{target: "ex-cron", refType: "cron", want: noAddress},
		// A static site's host is its public hostname (w8/303).
		{target: "ex-static", refType: "web"},
		{target: "ex-static", refType: "static"},
		{target: "ex-missing", refType: "web", want: unknown},
		// A declared sibling takes precedence over the same-named existing App,
		// whichever way its own kind decides.
		{target: "ex-static", refType: "web", extra: "- {type: web, name: ex-static, runtime: image, image: {url: nginx:1.27}}\n"},
		{target: "ex-web", refType: "worker", extra: "- {type: worker, name: ex-web, runtime: image, image: {url: nginx:1.27}}\n", want: noAddress},
	} {
		for _, nested := range []bool{false, true} {
			name := fmt.Sprintf("%s/%s/nested=%v/declared=%v", tc.target, tc.refType, nested, tc.extra != "")
			t.Run(name, func(t *testing.T) {
				svc := existingHostService(t)
				v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, existingHostManifest(nested, tc.refType, tc.target, tc.extra), "")
				if err != nil {
					t.Fatal(err)
				}
				if tc.want == "" {
					if !v.Valid {
						t.Fatalf("errors = %+v, want valid", v.Errors)
					}
					return
				}
				prefix := "services[0]"
				if nested {
					prefix = "projects[0].environments[0].services[0]"
				}
				if v.Valid || len(v.Errors) != 1 {
					t.Fatalf("validation = %+v, want one refusal", v)
				}
				e := v.Errors[0]
				if got, want := fmt.Sprint(ptrValue(e.Path)), prefix+".envVars[0]"+tc.field; got != want || !strings.Contains(e.Error, tc.want) || e.Line == nil || e.Column == nil {
					t.Fatalf("refusal %q at %s line %v column %v, want %q at %s", e.Error, got, ptrValue(e.Line), ptrValue(e.Column), tc.want, want)
				}
				if tc.want == mismatch && !strings.Contains(e.Error, fmt.Sprintf(`fromService.type %q does not match %q`, tc.refType, tc.target)) {
					t.Fatalf("mismatch %q does not name the supplied type and target", e.Error)
				}
			})
		}
	}
}

// TestDeployStackRefusesInvalidExistingHostTargetBeforeWriting: the apply
// shares validation's existing-target checks and refuses before any write,
// with the same message; the correctly typed existing web control applies
// and resolves the target's slug.
func TestDeployStackRefusesInvalidExistingHostTargetBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		name, refType, target, want string
	}{
		{"cron-host", "cron", "ex-cron", `envVars["UPSTREAM"] fromService host references "ex-cron" which has no network address`},
		{"web-wrong-type", "worker", "ex-web", `envVars["UPSTREAM"] fromService.type "worker" does not match "ex-web" (want type web)`},
		{"missing", "web", "ex-missing", `fromService references unknown service "ex-missing"`},
	} {
		for _, nested := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/nested=%v", tc.name, nested), func(t *testing.T) {
				svc := existingHostService(t)
				manifest := existingHostManifest(nested, tc.refType, tc.target, "")
				_, err := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: manifest})
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("DeployStack = %v, want a 400 containing %q", err, tc.want)
				}
				v, verr := svc.ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
				if verr != nil || len(v.Errors) != 1 || !strings.HasSuffix(err.Error(), v.Errors[0].Error) {
					t.Fatalf("validate %+v (err %v) disagrees with apply %v", v.Errors, verr, err)
				}
				var apps appv1alpha1.AppList
				if err := svc.Client.List(ownershipCtx(), &apps); err != nil {
					t.Fatal(err)
				}
				if len(apps.Items) != len(existingHostTargets) {
					t.Fatalf("refused apply left %d Apps, want only the %d existing", len(apps.Items), len(existingHostTargets))
				}
			})
		}
	}
	t.Run("existing-web-control", func(t *testing.T) {
		svc := existingHostService(t)
		if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: existingHostManifest(false, "web", "ex-web", "")}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
		var apps appv1alpha1.AppList
		if err := svc.Client.List(ownershipCtx(), &apps); err != nil {
			t.Fatal(err)
		}
		for i := range apps.Items {
			if core.AppPublicName(&apps.Items[i]) != "consumer" {
				continue
			}
			for _, env := range apps.Items[i].Spec.Env {
				if env.Name == "UPSTREAM" && env.Value == "ex-web-slug" {
					return
				}
			}
			t.Fatalf("consumer env = %+v, want UPSTREAM=ex-web-slug", apps.Items[i].Spec.Env)
		}
		t.Fatal("consumer was not created")
	})
}

// TestBlueprintChecksAndResolvesExistingPortTargets (w4/m742): Render's spec
// lets port and hostport, like host, name a service the file does not
// declare when it exists in the workspace. The target is held to the
// declared-sibling contract (type, network address, a static site's host
// only), and the reference resolves to the live service's serving port.
func TestBlueprintChecksAndResolvesExistingPortTargets(t *testing.T) {
	for _, property := range []string{serviceRefPropertyPort, serviceRefPropertyHostPort} {
		for _, tc := range []struct {
			target, refType string
			want            string // "" = resolves; else the refusal's message fragment
		}{
			{target: "ex-web", refType: "web"},
			{target: "ex-pserv", refType: "pserv"},
			{target: "ex-default", refType: "web"},
			{target: "ex-web", refType: "pserv", want: "does not match"},
			{target: "ex-worker", refType: "worker", want: "fromService " + property + ` references "ex-worker" which has no network address`},
			{target: "ex-cron", refType: "cron", want: "has no network address"},
			{target: "ex-static", refType: "web", want: `references static site "ex-static", which has no network address or port`},
			{target: "ex-missing", refType: "web", want: `fromService references unknown service "ex-missing"`},
		} {
			t.Run(property+"/"+tc.target+"/"+tc.refType, func(t *testing.T) {
				svc := existingHostService(t)
				manifest := strings.Replace(existingHostManifest(false, tc.refType, tc.target, ""), "property: host", "property: "+property, 1)
				v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
				if err != nil {
					t.Fatal(err)
				}
				_, applyErr := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: manifest})
				if tc.want != "" {
					if v.Valid || len(v.Errors) != 1 || !strings.Contains(v.Errors[0].Error, tc.want) || !strings.HasPrefix(ptrValue(v.Errors[0].Path).(string), "services[0].envVars[0]") {
						t.Fatalf("validation = %+v, want one located refusal containing %q", v.Errors, tc.want)
					}
					if !errors.Is(applyErr, core.ErrBadRequest) || !strings.Contains(applyErr.Error(), tc.want) {
						t.Fatalf("DeployStack = %v, want a 400 containing %q", applyErr, tc.want)
					}
					return
				}
				if !v.Valid || applyErr != nil {
					t.Fatalf("validation %+v, apply %v; want both to accept", v.Errors, applyErr)
				}
				want := "3000"
				if property == serviceRefPropertyHostPort {
					want = tc.target + "-slug:3000"
				}
				var apps appv1alpha1.AppList
				if err := svc.Client.List(ownershipCtx(), &apps); err != nil {
					t.Fatal(err)
				}
				for i := range apps.Items {
					if core.AppPublicName(&apps.Items[i]) == "consumer" {
						if got := specEnv(&apps.Items[i])["UPSTREAM"]; got != want {
							t.Fatalf("UPSTREAM = %q, want the live %s %q", got, property, want)
						}
						return
					}
				}
				t.Fatal("consumer was not created")
			})
		}
	}
}

// An envVarKey copy of an existing service's Render platform variable
// resolves from that App at apply, as a sibling's does (w4/m742).
func TestBlueprintCopiesAnExistingServicesPlatformVariable(t *testing.T) {
	svc := existingHostService(t)
	manifest := `services:
- type: web
  name: consumer
  runtime: image
  image: {url: nginx:1.27}
  envVars:
    - key: UPSTREAM_NAME
      fromService: {type: web, name: ex-web, envVarKey: RENDER_SERVICE_NAME}
    - key: WORKER_URL
      fromService: {type: worker, name: ex-worker, envVarKey: RENDER_EXTERNAL_URL}
`
	v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
	if err != nil || v.Valid || len(v.Errors) != 1 || ptrValue(v.Errors[0].Path) != "services[0].envVars[1]" || !strings.Contains(v.Errors[0].Error, "copies ex-worker's RENDER_EXTERNAL_URL, which a background_worker does not have") {
		t.Fatalf("validation = %+v, %v; want the worker's copy refused at its entry", v, err)
	}
	manifest = strings.SplitAfter(manifest, "envVarKey: RENDER_SERVICE_NAME}\n")[0]
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ownershipCtx(), &apps); err != nil {
		t.Fatal(err)
	}
	for i := range apps.Items {
		if core.AppPublicName(&apps.Items[i]) == "consumer" {
			if got := specEnv(&apps.Items[i])["UPSTREAM_NAME"]; got != "ex-web-slug" {
				t.Fatalf("UPSTREAM_NAME = %q, want ex-web's RENDER_SERVICE_NAME", got)
			}
			return
		}
	}
	t.Fatal("consumer was not created")
}

// TestHostReferenceRefusalsAgreeAcrossValidationSurfaces: the CLI's REST
// multipart validation, the dashboard's GraphQL validateBlueprint (legacy
// errors and errorDetails) and MCP validate_bex_yml return the same located
// host-reference refusals as the shared core, with REST answering 200.
func TestHostReferenceRefusalsAgreeAcrossValidationSurfaces(t *testing.T) {
	validate := validationSurfaces(t, existingHostService(t))
	for name, doc := range map[string]string{
		"missing twice": `services:
  - type: web
    name: consumer
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - {key: ONE, fromService: {type: web, name: absent, property: host}}
      - {key: TWO, fromService: {type: web, name: absent, property: host}}
`,
		"existing worker and wrong type": `services:
  - type: web
    name: consumer
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - {key: JOBS, fromService: {type: worker, name: ex-worker, property: host}}
      - {key: API, fromService: {type: worker, name: ex-web, property: host}}
`,
	} {
		t.Run(name, func(t *testing.T) {
			direct, surfaces := validate(t, doc)
			if direct.Valid || len(direct.Errors) != 2 {
				t.Fatalf("direct = %+v; want two refusals", direct)
			}
			for surface, got := range surfaces {
				if fmt.Sprint(got) != fmt.Sprint(direct) {
					t.Errorf("%s = %+v, want %+v", surface, got, direct)
				}
			}
		})
	}
}

// surfaceValidation is one surface's decoded validity and located errors.
type surfaceValidation struct {
	Valid  bool `json:"valid"`
	Errors []struct {
		Error  string `json:"error"`
		Path   string `json:"path"`
		Line   int    `json:"line"`
		Column int    `json:"column"`
	} `json:"errors"`
}

// validationSurfaces validates a document as connOwner's member through the
// shared core and through every exposed surface: the CLI's REST multipart
// upload (which must answer 200), the dashboard's GraphQL validateBlueprint
// (errorDetails, and the legacy errors strings as messages only) and MCP
// validate_bex_yml.
func validationSurfaces(t *testing.T, svc *Service) func(*testing.T, string) (surfaceValidation, map[string]surfaceValidation) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := blueprintSchema(t, svc)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ownershipCtx(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	mc, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mc.Close() })
	decode := func(t *testing.T, raw []byte) surfaceValidation {
		t.Helper()
		var out surfaceValidation
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		return out
	}
	return func(t *testing.T, doc string) (surfaceValidation, map[string]surfaceValidation) {
		t.Helper()
		v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc, "")
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(v)
		direct := decode(t, raw)
		surfaces := map[string]surfaceValidation{}

		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, multipartBlueprintRequest(t, connOwner, "render.yaml", doc).WithContext(ownershipCtx()))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST %d %s", rec.Code, rec.Body)
		}
		surfaces["REST"] = decode(t, rec.Body.Bytes())

		res := graphql.Do(graphql.Params{Schema: schema, Context: ownershipCtx(), RequestString: `query($y: String!, $o: String) { validateBlueprint(bexYaml: $y, ownerId: $o) { valid errors errorDetails { error path line column } } }`,
			VariableValues: map[string]any{"y": doc, "o": connOwner}})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL: %v", res.Errors)
		}
		raw, _ = json.Marshal(res.Data.(map[string]any)["validateBlueprint"])
		var gql struct {
			Valid        bool            `json:"valid"`
			Errors       []string        `json:"errors"`
			ErrorDetails json.RawMessage `json:"errorDetails"`
		}
		if err := json.Unmarshal(raw, &gql); err != nil {
			t.Fatal(err)
		}
		surfaces["GraphQL"] = decode(t, []byte(fmt.Sprintf(`{"valid":%v,"errors":%s}`, gql.Valid, gql.ErrorDetails)))
		messages := make([]string, 0, len(direct.Errors))
		for _, e := range direct.Errors {
			messages = append(messages, e.Error)
		}
		if !slices.Equal(gql.Errors, messages) {
			t.Errorf("GraphQL legacy errors = %q, want %q", gql.Errors, messages)
		}

		call, err := mc.CallTool(context.Background(), &mcp.CallToolParams{Name: "validate_bex_yml", Arguments: map[string]any{"bexYaml": doc}})
		if err != nil || call.IsError {
			t.Fatalf("MCP: %v %+v", err, call)
		}
		raw, _ = json.Marshal(call.StructuredContent)
		surfaces["MCP"] = decode(t, raw)
		return direct, surfaces
	}
}

// TestBlueprintResolvesPrivateAddressOfFreeServices (w8-routine/473): Render's
// Blueprint spec names no plan rule for a fromService reference, and Render
// syncs a free web service's host into a sibling (render-examples/
// preview-environment's static site reads its free backend's host). So a host
// or hostport reference to a free web service, declared in the file, declared
// without plan while it already exists on Free, or only in the workspace,
// compiles and resolves at apply to the target's slug (and port) as a paid
// target's does, from a static site as from a web service. The target stays
// free: the address receives no private traffic, which the platform policy
// enforces (ADR022), not the compiler.
func TestBlueprintResolvesPrivateAddressOfFreeServices(t *testing.T) {
	free := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "ex-free", Namespace: "default", Labels: map[string]string{core.LabelTenant: connOwner, core.LabelServiceName: "ex-free"}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "free", Image: "nginx:1.27", Port: 3000, Subdomain: "ex-free-slug"},
	}
	consumers := map[string]string{
		"static site":      "{type: web, name: consumer, runtime: static, repo: https://github.com/render-examples/express-hello-world, buildCommand: echo ok, staticPublishPath: ., envVars: [{key: UPSTREAM, fromService: {type: web, name: %s, property: %s}}]}",
		"paid web service": "{type: web, name: consumer, runtime: image, image: {url: nginx:1.27}, plan: starter, envVars: [{key: UPSTREAM, fromService: {type: web, name: %s, property: %s}}]}",
	}
	for _, tc := range []struct {
		name, consumer, property, target string
		// entry is the target's plan field in the file ("-" leaves the
		// target undeclared).
		entry string
		// port follows the target's slug in the value (hostport).
		port string
	}{
		{"declared free host from a static site", "static site", "host", "dec", "plan: free", ""},
		{"declared free hostport from a static site", "static site", "hostport", "dec", "plan: free", ":3000"},
		{"declared free host from a web service", "paid web service", "host", "dec", "plan: free", ""},
		{"declared free hostport from a web service", "paid web service", "hostport", "dec", "plan: free", ":3000"},
		{"existing free host from a static site", "static site", "host", "ex-free", "-", ""},
		{"existing free host", "paid web service", "host", "ex-free", "-", ""},
		{"existing free hostport", "paid web service", "hostport", "ex-free", "-", ":3000"},
		// Render keeps an existing service's plan when its entry leaves plan
		// out, so the target stays Free and the reference still resolves.
		{"existing free re-declared without plan host", "paid web service", "host", "ex-free", "", ""},
		{"existing free re-declared without plan hostport", "paid web service", "hostport", "ex-free", "", ":3000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := workspaceValidator(t, free.DeepCopy())
			doc := "services:\n  - " + fmt.Sprintf(consumers[tc.consumer], tc.target, tc.property) + "\n"
			if tc.entry != "-" {
				doc += fmt.Sprintf("  - {type: web, name: %s, runtime: image, image: {url: nginx:1.27}, envVars: [{key: PORT, value: '3000'}], %s}\n", tc.target, tc.entry)
			}
			v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc, "")
			if err != nil || !v.Valid {
				t.Fatalf("validation = %+v, %v; want valid", v.Errors, err)
			}
			if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: doc}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			// The existing target keeps its App; a declared one is created.
			target := getApp(t, svc.Client, "ex-free")
			if tc.target == "dec" {
				target = getTenantApp(t, svc.Client, connOwner, "dec")
			}
			if target.Spec.Tier != "free" {
				t.Fatalf("target tier = %q after apply, want free", target.Spec.Tier)
			}
			want := target.Spec.PlatformSubdomain(target.Name) + tc.port
			if got := findEnv(t, getTenantApp(t, svc.Client, connOwner, "consumer").Spec.Env, "UPSTREAM").Value; got != want {
				t.Fatalf("UPSTREAM = %q, want the target's slug %q", got, want)
			}
		})
	}
}

// TestBlueprintCopiesAMissingPlatformVariableAsEmpty: a fromService copy of a
// platform variable the target instance lacks (a git variable on a repo-less
// service) validates by type and materializes as an empty literal, as on
// Render — on a sibling or an existing target, on create and on re-sync, and
// through a forward reference. Before the fix the apply silently dropped the
// key, so the consumer ran without a variable the plan had passed.
func TestBlueprintCopiesAMissingPlatformVariableAsEmpty(t *testing.T) {
	literalOf := func(app *appv1alpha1.App, key string) (string, bool) {
		found := false
		value := ""
		for _, e := range app.Spec.Env {
			if e.Name == key && e.ValueFrom == nil {
				if found {
					t.Fatalf("spec.Env carries %q twice: %v", key, app.Spec.Env)
				}
				found, value = true, e.Value
			}
		}
		return value, found
	}
	const imageService = `
services:
  - name: img
    type: web
    runtime: image
    image: {url: nginx:1}
`
	consumerOf := func(target string) string {
		return `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY_BRANCH
        fromService: {type: web, name: ` + target + `, envVarKey: RENDER_GIT_BRANCH}
      - key: UPSTREAM_NAME
        fromService: {type: web, name: ` + target + `, envVarKey: RENDER_SERVICE_NAME}
`
	}
	t.Run("existing image service", func(t *testing.T) {
		svc, _ := newCopyEnvService()
		ctx := context.Background()
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: imageService}); err != nil {
			t.Fatalf("source: %v", err)
		}
		manifest := consumerOf("img")
		if v, err := svc.ValidateBlueprint(ctx, "", manifest, ""); err != nil || !v.Valid {
			t.Fatalf("validation = %+v, %v; want valid", v, err)
		}
		for i := 0; i < 2; i++ {
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("deploy %d: %v", i, err)
			}
		}
		consumer := getApp(t, svc.Client, "consumer")
		if got, found := literalOf(consumer, "COPY_BRANCH"); !found || got != "" {
			t.Fatalf("COPY_BRANCH = %q, found=%v; want a present empty literal", got, found)
		}
		if got, found := literalOf(consumer, "UPSTREAM_NAME"); !found || got == "" {
			t.Fatalf("UPSTREAM_NAME = %q, found=%v; want the service name", got, found)
		}
	})
	t.Run("sibling image service", func(t *testing.T) {
		svc, _ := newCopyEnvService()
		ctx := context.Background()
		const manifest = `
services:
  - name: img
    type: web
    runtime: image
    image: {url: nginx:1}
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY_BRANCH
        fromService: {type: web, name: img, envVarKey: RENDER_GIT_BRANCH}
`
		if v, err := svc.ValidateBlueprint(ctx, "", manifest, ""); err != nil || !v.Valid {
			t.Fatalf("validation = %+v, %v; want valid", v, err)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
		consumer := getApp(t, svc.Client, "consumer")
		if got, found := literalOf(consumer, "COPY_BRANCH"); !found || got != "" {
			t.Fatalf("COPY_BRANCH = %q, found=%v; want a present empty literal", got, found)
		}
	})
	t.Run("forward reference in a cycle", func(t *testing.T) {
		svc, _ := newCopyEnvService()
		ctx := context.Background()
		const manifest = `
services:
  - name: a
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - {key: LITERAL, value: lit}
      - key: COPY_BRANCH
        fromService: {type: web, name: b, envVarKey: RENDER_GIT_BRANCH}
  - name: b
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY_LIT
        fromService: {type: web, name: a, envVarKey: LITERAL}
      - key: COPY_BRANCH
        fromService: {type: web, name: a, envVarKey: RENDER_GIT_BRANCH}
`
		if v, err := svc.ValidateBlueprint(ctx, "", manifest, ""); err != nil || !v.Valid {
			t.Fatalf("validation = %+v, %v; want valid", v, err)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
		for _, tc := range []struct{ svc, key, want string }{
			{"a", "COPY_BRANCH", ""},
			{"b", "COPY_BRANCH", ""},
			{"b", "COPY_LIT", "lit"},
		} {
			got, found := literalOf(getApp(t, svc.Client, tc.svc), tc.key)
			if !found || got != tc.want {
				t.Fatalf("%s %s = %q, found=%v; want %q", tc.svc, tc.key, got, found, tc.want)
			}
		}
	})
}
