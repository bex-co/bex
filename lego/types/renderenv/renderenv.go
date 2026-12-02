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

// Package renderenv is Render's default environment variables
// (render.com/docs/environment-variables) as bex computes them for an App
// (w5/m148; ADR018). The operator injects them; bex-api resolves a Blueprint
// fromService.envVarKey that copies one from a sibling. Both read this one
// definition, so the two can never disagree.
package renderenv

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's documented variable names.
const (
	Render           = "RENDER"
	IsPullRequest    = "IS_PULL_REQUEST"
	CPUCount         = "RENDER_CPU_COUNT"
	DiscoveryService = "RENDER_DISCOVERY_SERVICE"
	ExternalHostname = "RENDER_EXTERNAL_HOSTNAME"
	ExternalURL      = "RENDER_EXTERNAL_URL"
	GitBranch        = "RENDER_GIT_BRANCH"
	GitCommit        = "RENDER_GIT_COMMIT"
	GitRepoSlug      = "RENDER_GIT_REPO_SLUG"
	InstanceID       = "RENDER_INSTANCE_ID"
	ServiceID        = "RENDER_SERVICE_ID"
	ServiceName      = "RENDER_SERVICE_NAME"
	ServiceType      = "RENDER_SERVICE_TYPE"
	WebConcurrency   = "RENDER_WEB_CONCURRENCY"
)

// APIURL is the bex default pointing Render's webhook templates
// (webhook-receiver, webhook-github-action, webhook-discord-bot) at this
// platform's Render-compatible v1 API (w6/m720; ADR018, user sign-off
// 2026-11-26). It is deliberately outside names/IsPlatformName: Render does not
// set it, and a service's own RENDER_API_URL always wins.
const APIURL = "RENDER_API_URL"

// APIBaseURL formats a platform public API origin (e.g. "https://api.bex.co")
// as the v1 API base URL ("https://api.bex.co/v1") injected into RENDER_API_URL.
// Returns "" when origin is empty or whitespace.
func APIBaseURL(origin string) string {
	o := strings.TrimRight(strings.TrimSpace(origin), "/")
	if o == "" {
		return ""
	}
	return o + "/v1"
}

// LabelAppID is the label carrying a store-managed App's id: the same value
// as the operator's labelAppID and bex-api's core.LabelAppID, neither of
// which types can import.
const LabelAppID = "bex.co/app-id"

// Var is one variable and its value.
type Var struct{ Name, Value string }

// names is every documented variable.
var names = map[string]bool{
	Render: true, IsPullRequest: true, CPUCount: true, DiscoveryService: true,
	ExternalHostname: true, ExternalURL: true, GitBranch: true, GitCommit: true,
	GitRepoSlug: true, InstanceID: true, ServiceID: true, ServiceName: true,
	ServiceType: true, WebConcurrency: true,
}

// IsPlatformName reports a documented name the platform owns. Any other
// RENDER_-prefixed name is an ordinary user variable.
func IsPlatformName(name string) bool { return names[name] }

// UnprefixedWebConcurrency is Render's WEB_CONCURRENCY, the recommended
// worker count that Gunicorn, Uvicorn and Puma read. Unlike the names above,
// a service's own value of it wins, so it is not a platform name.
const UnprefixedWebConcurrency = "WEB_CONCURRENCY"

// excludedFromBlueprintReferences is the five default variables Render's
// Blueprint spec excludes from self-reference (render.com/docs/blueprint-spec
// § Self-referencing environment variables, read 2026-12-01): the per-deploy
// commit, the per-instance id and the three plan-derived counts. Each is just
// as per-deploy, per-instance or plan-derived on a sibling, so bex refuses a
// sibling's copy too.
var excludedFromBlueprintReferences = map[string]bool{
	CPUCount: true, GitCommit: true, InstanceID: true, WebConcurrency: true, UnprefixedWebConcurrency: true,
}

// ExcludedFromBlueprintReferences reports a default variable that a Blueprint
// may not copy with fromService.envVarKey.
func ExcludedFromBlueprintReferences(name string) bool {
	return excludedFromBlueprintReferences[name]
}

// ServiceTypeOf is Render's short type name: web, pserv, cron, worker or static.
func ServiceTypeOf(t string) string {
	switch t {
	case appv1alpha1.TypePrivateService:
		return "pserv"
	case appv1alpha1.TypeCronJob:
		return "cron"
	case appv1alpha1.TypeBackgroundWorker:
		return "worker"
	case appv1alpha1.TypeStaticSite:
		return "static"
	}
	return "web"
}

// RepoSlug is Render's "$username/$reponame" for a git URL in any form
// (https, ssh, scp), keeping the repository's own case; "" when the URL does
// not carry an owner and a repository.
func RepoSlug(repo string) string {
	s := strings.TrimSpace(repo)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if at := strings.LastIndex(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	s = strings.TrimSuffix(strings.TrimRight(strings.ReplaceAll(s, ":", "/"), "/"), ".git")
	owner, name, ok := lastTwoPathSegments(s)
	if !ok {
		return ""
	}
	return owner + "/" + name
}

// lastTwoPathSegments splits a host-qualified path ("host/owner/repo") into its
// final two non-empty segments. The host is required, so a bare "owner/repo"
// carries no owner to report.
func lastTwoPathSegments(s string) (owner, name string, ok bool) {
	parts := strings.Split(s, "/")
	if len(parts) < 3 {
		return "", "", false
	}
	owner, name = parts[len(parts)-2], parts[len(parts)-1]
	if owner == "" || name == "" {
		return "", "", false
	}
	return owner, name, true
}

// PlanCPUCount is max(1, ceil(plan CPUs)): the recommended web concurrency
// (RENDER_WEB_CONCURRENCY). A tier without a CPU count (unset, best-effort)
// gets 1, like Render's smallest plans.
func PlanCPUCount(tier string) int {
	cpu, _, _, ok := tiers.Compute.Resources(tier)
	if !ok {
		return 1
	}
	q := resource.MustParse(cpu)
	return max(1, int(q.Value())) // Value rounds up: 500m is 1
}

// PlanCPUs is the plan's CPU as a decimal string, Render's RENDER_CPU_COUNT
// ("0.5", "1", "2"): the quantity itself, not rounded up. A tier without a CPU
// count gets "1" (w8/171).
func PlanCPUs(tier string) string {
	cpu, _, _, ok := tiers.Compute.Resources(tier)
	if !ok {
		return "1"
	}
	q := resource.MustParse(cpu)
	milli := q.MilliValue()
	if milli%1000 == 0 {
		return strconv.FormatInt(milli/1000, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", milli/1000, milli%1000), "0")
}

const discoverySuffix = "-discovery"

// HasDiscoveryService reports the types RENDER_DISCOVERY_SERVICE resolves for:
// the long-running, scalable ones.
func HasDiscoveryService(app *appv1alpha1.App) bool {
	return app.Spec.InternallyAddressable() || app.Spec.Type == appv1alpha1.TypeBackgroundWorker
}

// DiscoveryServiceName is Render's "<service>-discovery" for app's slug, kept
// within a DNS label.
func DiscoveryServiceName(app *appv1alpha1.App) string {
	slug := app.Spec.PlatformSubdomain(app.Name)
	if len(slug)+len(discoverySuffix) <= 63 {
		return slug + discoverySuffix
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(slug)))[:8]
	return slug[:63-len(discoverySuffix)-1-len(sum)] + "-" + sum + discoverySuffix
}

// Static is every variable whose value follows from the App and the platform
// base domain alone, in a stable order. It leaves out the per-instance
// RENDER_INSTANCE_ID and the per-image RENDER_GIT_COMMIT.
func Static(app *appv1alpha1.App, baseDomain string) []Var {
	slug := app.Spec.PlatformSubdomain(app.Name)
	concurrency := strconv.Itoa(PlanCPUCount(app.Spec.Tier))
	vars := []Var{
		{Render, "true"},
		{IsPullRequest, "false"},
		{CPUCount, PlanCPUs(app.Spec.Tier)},
		{ServiceID, cmp.Or(app.Labels[LabelAppID], app.Name)},
		{ServiceName, slug},
		{ServiceType, ServiceTypeOf(app.Spec.Type)},
	}
	if HasDiscoveryService(app) {
		vars = append(vars, Var{DiscoveryService, DiscoveryServiceName(app)})
	}
	// Only when the platform host actually routes: the routing rule
	// AppSpec.EffectiveHosts owns, plus the type gate a public hostname needs.
	if app.Spec.PubliclyRoutable() && app.Spec.UsesPlatformHost(baseDomain) {
		host := slug + "." + baseDomain
		vars = append(vars, Var{ExternalHostname, host}, Var{ExternalURL, "https://" + host})
	}
	if app.Spec.Repo != "" {
		vars = append(vars, Var{GitBranch, cmp.Or(app.Spec.Branch, appv1alpha1.DefaultBranch)})
		if s := RepoSlug(app.Spec.Repo); s != "" {
			vars = append(vars, Var{GitRepoSlug, s})
		}
	}
	if app.Spec.InternallyAddressable() {
		vars = append(vars, Var{WebConcurrency, concurrency})
	}
	return vars
}

// Value is one Static variable of app, and whether app has it.
func Value(app *appv1alpha1.App, name, baseDomain string) (string, bool) {
	for _, v := range Static(app, baseDomain) {
		if v.Name == name {
			return v.Value, true
		}
	}
	return "", false
}
