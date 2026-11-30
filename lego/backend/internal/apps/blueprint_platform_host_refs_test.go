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
	"errors"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A fromService reference to a sibling's platform hostname resolves at apply
// to the sibling's RENDER_EXTERNAL_HOSTNAME, which exists only while the
// sibling keeps its platform host (exposed, known base domain, subdomain
// policy not disabled). The plan must refuse exactly what the apply cannot
// resolve: accepting the reference and then silently dropping the consumer's
// variable deploys a service whose env is missing a key its manifest declares.
func TestBlueprintRefusesPlatformHostCopyFromSiblingWithoutOne(t *testing.T) {
	const refused = "has no platform hostname"
	manifest := func(targetDecl string, ref string) string {
		return fmt.Sprintf(`services:
  - {type: web, name: consumer, runtime: image, image: {url: nginx:1.27}, plan: starter, envVars: [{key: UPSTREAM, fromService: %s}]}
%s`, ref, targetDecl)
	}
	disabledWeb := `  - {type: web, name: target, runtime: image, image: {url: nginx:1.27}, plan: starter, domains: [api.example.com], renderSubdomainPolicy: disabled}`
	enabledWeb := `  - {type: web, name: target, runtime: image, image: {url: nginx:1.27}, plan: starter}`
	disabledStatic := `  - {type: web, name: target, runtime: static, repo: "https://github.com/o/r", staticPublishPath: ".", domains: [site.example.com], renderSubdomainPolicy: disabled}`
	for _, tc := range []struct {
		name   string
		target string
		ref    string
		refuse bool
	}{
		{"disabled web hostname copy", disabledWeb, `{type: web, name: target, envVarKey: RENDER_EXTERNAL_HOSTNAME}`, true},
		{"disabled web url copy", disabledWeb, `{type: web, name: target, envVarKey: RENDER_EXTERNAL_URL}`, true},
		{"disabled web service name copy stays valid", disabledWeb, `{type: web, name: target, envVarKey: RENDER_SERVICE_NAME}`, false},
		{"enabled web hostname copy stays valid", enabledWeb, `{type: web, name: target, envVarKey: RENDER_EXTERNAL_HOSTNAME}`, false},
		{"disabled static host ref", disabledStatic, `{type: static, name: target, property: host}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := workspaceValidator(t)
			doc := manifest(tc.target, tc.ref)
			v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc, "")
			if err != nil {
				t.Fatal(err)
			}
			if !tc.refuse {
				if !v.Valid {
					t.Fatalf("errors = %+v, want valid", v.Errors)
				}
				return
			}
			if v.Valid || len(v.Errors) != 1 || !strings.Contains(v.Errors[0].Error, refused) || !strings.Contains(v.Errors[0].Error, `envVars["UPSTREAM"]`) {
				t.Fatalf("validation = %+v, want one platform-host refusal at the envVars entry", v)
			}
			if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: doc}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), refused) {
				t.Fatalf("DeployStack = %v, want the same 400", err)
			}
		})
	}
}

// Every validate surface refuses the same reference the same way: the CLI's
// REST upload, the dashboard's GraphQL validateBlueprint and MCP
// validate_bex_yml share the core above.
func TestPlatformHostRefusalAgreesAcrossValidationSurfaces(t *testing.T) {
	validate := validationSurfaces(t, existingHostService(t))
	doc := `services:
  - {type: web, name: consumer, runtime: image, image: {url: nginx:1.27}, plan: starter, envVars: [{key: UPSTREAM, fromService: {type: web, name: target, envVarKey: RENDER_EXTERNAL_HOSTNAME}}]}
  - {type: web, name: target, runtime: image, image: {url: nginx:1.27}, plan: starter, domains: [api.example.com], renderSubdomainPolicy: disabled}
`
	direct, surfaces := validate(t, doc)
	if direct.Valid || len(direct.Errors) != 1 || !strings.Contains(direct.Errors[0].Error, "has no platform hostname") {
		t.Fatalf("direct = %+v, want one platform-host refusal", direct)
	}
	for surface, got := range surfaces {
		if fmt.Sprint(got) != fmt.Sprint(direct) {
			t.Errorf("%s = %+v, want %+v", surface, got, direct)
		}
	}
}

// The existing-App half of the same invariant: a static site's host ref to a
// workspace App that dropped its platform host must be refused, not resolved
// to an empty value at apply.
func TestBlueprintRefusesStaticHostRefToExistingAppWithoutOne(t *testing.T) {
	disabled := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "ex-site", Namespace: "default", Labels: map[string]string{core.LabelTenant: connOwner, core.LabelServiceName: "ex-site"}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Tier: "starter", Subdomain: "ex-site-slug", Expose: true, SubdomainPolicy: appv1alpha1.SubdomainPolicyDisabled},
	}
	enabled := disabled.DeepCopy()
	enabled.Name, enabled.Labels[core.LabelServiceName], enabled.Spec.SubdomainPolicy = "ex-host", "ex-host", ""
	doc := func(target string) string {
		return fmt.Sprintf(`services:
  - {type: web, name: consumer, runtime: image, image: {url: nginx:1.27}, plan: starter, envVars: [{key: UPSTREAM, fromService: {type: static, name: %s, property: host}}]}
`, target)
	}
	for _, tc := range []struct {
		name    string
		target  string
		refused bool
	}{
		{"existing disabled static host", "ex-site", true},
		{"existing enabled static host", "ex-host", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := workspaceValidator(t, disabled.DeepCopy(), enabled.DeepCopy())
			v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc(tc.target), "")
			if err != nil {
				t.Fatal(err)
			}
			if !tc.refused {
				if !v.Valid {
					t.Fatalf("errors = %+v, want valid", v.Errors)
				}
				return
			}
			if v.Valid || len(v.Errors) != 1 || !strings.Contains(v.Errors[0].Error, "has no platform hostname") {
				t.Fatalf("validation = %+v, want one platform-host refusal", v)
			}
		})
	}
}
