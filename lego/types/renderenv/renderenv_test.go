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

package renderenv

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRenderRepoSlugKeepsOwnerAndRepoInAnyURLForm(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/Acme/Web.git":    "Acme/Web",
		"https://github.com/acme/web/":       "acme/web",
		"git@github.com:acme/web.git":        "acme/web",
		"ssh://git@gitlab.com/group/sub/app": "sub/app",
		"https://github.com/acme":            "",
		"":                                   "",
	} {
		if got := RepoSlug(in); got != want {
			t.Errorf("RepoSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// RENDER_EXTERNAL_HOSTNAME/URL follow the one platform-host rule that
// AppSpec.EffectiveHosts owns: publicly routable, exposed, a permitted
// subdomain policy, and a known base domain (w5/m148).
func TestStaticExternalHostFollowsThePlatformHostRule(t *testing.T) {
	for _, tc := range []struct {
		name       string
		spec       appv1alpha1.AppSpec
		baseDomain string
		wantHost   string
	}{
		{"routed", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Expose: true}, "onbex.co", "web.onbex.co"},
		{"no base domain", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Expose: true}, "", ""},
		{"not exposed", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}, "onbex.co", ""},
		{"subdomain disabled", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Expose: true, SubdomainPolicy: appv1alpha1.SubdomainPolicyDisabled}, "onbex.co", ""},
		{"not publicly routable", appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Expose: true}, "onbex.co", ""},
	} {
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}, Spec: tc.spec}
		got := map[string]string{}
		for _, v := range Static(app, tc.baseDomain) {
			got[v.Name] = v.Value
		}
		if got[ExternalHostname] != tc.wantHost {
			t.Errorf("%s: %s = %q, want %q", tc.name, ExternalHostname, got[ExternalHostname], tc.wantHost)
		}
		wantURL := ""
		if tc.wantHost != "" {
			wantURL = "https://" + tc.wantHost
		}
		if got[ExternalURL] != wantURL {
			t.Errorf("%s: %s = %q, want %q", tc.name, ExternalURL, got[ExternalURL], wantURL)
		}
	}
}

func TestDiscoveryServiceNameFitsADNSLabel(t *testing.T) {
	long := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: strings.Repeat("a", 60)}}
	if n := DiscoveryServiceName(long); len(n) > 63 || !strings.HasSuffix(n, "-discovery") {
		t.Fatalf("discoveryServiceName = %q (%d)", n, len(n))
	}
}

func TestPlanCPUCountRoundsPlanCPUsUp(t *testing.T) {
	for tier, want := range map[string]int{
		"free": 1, "starter": 1, "standard": 1, "pro": 2, "pro-plus": 4, "pro-ultra": 8, "": 1, "no-such-plan": 1,
	} {
		if got := PlanCPUCount(tier); got != want {
			t.Errorf("PlanCPUCount(%q) = %d, want %d", tier, got, want)
		}
	}
}

// RENDER_CPU_COUNT is the plan's CPU, not a rounded-up count (w8/171).
func TestPlanCPUsIsTheDecimalPlanQuantity(t *testing.T) {
	for tier, want := range map[string]string{"starter": "0.5", "standard": "1", "pro": "2", "pro-plus": "4", "": "1", "no-such-plan": "1"} {
		if got := PlanCPUs(tier); got != want {
			t.Errorf("PlanCPUs(%q) = %q, want %q", tier, got, want)
		}
	}
	if got, ok := Value(&appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: "starter"}}, CPUCount, ""); !ok || got != "0.5" {
		t.Errorf("RENDER_CPU_COUNT for starter = %q, %v; want 0.5", got, ok)
	}
}

func TestAPIBaseURLAndOverridableContract(t *testing.T) {
	if IsPlatformName(APIURL) {
		t.Fatalf("IsPlatformName(%q) = true, want false so a service's own value wins", APIURL)
	}
	for in, want := range map[string]string{
		"https://api.bex.co":       "https://api.bex.co/v1",
		"https://api.bex.co/":      "https://api.bex.co/v1",
		"  https://api.bex.co/// ": "https://api.bex.co/v1",
		"":                         "",
		"   ":                      "",
	} {
		if got := APIBaseURL(in); got != want {
			t.Errorf("APIBaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStaticCronJobCarriesCronServiceID(t *testing.T) {
	const crnID = "crn-d0ibji4funbc73fd4h30"
	cron := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "tea-a-nightly", Labels: map[string]string{LabelAppID: crnID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Subdomain: "nightly", Tier: "starter"},
	}
	if got, ok := Value(cron, ServiceID, "onbex.co"); !ok || got != crnID {
		t.Fatalf("RENDER_SERVICE_ID = %q, %v; want %q", got, ok, crnID)
	}
	if got, ok := Value(cron, ServiceType, "onbex.co"); !ok || got != "cron" {
		t.Fatalf("RENDER_SERVICE_TYPE = %q, %v; want cron", got, ok)
	}
	if inst := PublicInstanceID(crnID, "tea-a-nightly-28901234-abcde"); !strings.HasPrefix(inst, crnID+"-") || len(inst) != len(crnID)+1+instanceSuffixLen {
		t.Fatalf("PublicInstanceID(%q, ...) = %q, want %s-<5 chars>", crnID, inst, crnID)
	}
}
