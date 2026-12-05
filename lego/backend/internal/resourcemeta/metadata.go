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

// Package resourcemeta holds the neutral, cross-feature contract for the
// Render metadata projected by REST adapters. It deliberately contains no
// REST wire structs: apps, postgres, and keyvalue remain responsible for their
// own JSON shapes.
package resourcemeta

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// UpdatedAtAnnotation records the last successful bex-api resource mutation.
// Kubernetes managedFields supply reconciliation/update times for changes made
// by other writers; this annotation makes the API's own write response
// immediately authoritative without waiting for a controller round trip.
const UpdatedAtAnnotation = "app.bex.co/updated-at"

// AnnotCheckedDeployReceipt keeps a checked release's handoff authoritative
// until its rollback-image override and deploy history settle in Postgres.
const AnnotCheckedDeployReceipt = "app.bex.co/checks-dispatch"

// AnnotCheckedImageVersion records the apps.source_revision superseded by a
// checked release. It survives receipt cleanup so delayed row snapshots cannot
// restore the image override that release consumed.
const AnnotCheckedImageVersion = "app.bex.co/checks-image-version"

// Owner is the neutral workspace identity shared by resource adapters.
// Email is optional; Type is currently "team" for every bex workspace.
type Owner struct {
	ID    string
	Name  string
	Email string
	Type  string
}

// Available reports whether the minimum truthful Render owner identity can be
// emitted. Adapters share this omission rule while retaining package-local
// wire structs.
func (o Owner) Available() bool { return o.ID != "" && o.Name != "" }

// OwnerResolver resolves a batch of workspace ids visible to the caller. A
// missing key means the owner is unavailable or not visible and must be
// omitted, never replaced with an id-as-name placeholder.
type OwnerResolver interface {
	ResolveResourceOwners(context.Context, []string) map[string]Owner
}

// ResolveOwners de-duplicates ids before invoking the shared resolver. It is a
// no-op when the control-plane store is unavailable or every resource is a
// legacy unlabeled object.
func ResolveOwners(ctx context.Context, resolver OwnerResolver, ownerIDs []string) map[string]Owner {
	if resolver == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(ownerIDs))
	ids := make([]string, 0, len(ownerIDs))
	for _, id := range ownerIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	return resolver.ResolveResourceOwners(ctx, ids)
}

// Config is the explicit platform metadata source. DashboardBaseURL is
// BEX_DASHBOARD_URL.
type Config struct {
	DashboardBaseURL string
}

// DashboardConfigured reports whether DashboardBaseURL is an absolute URL
// DashboardURL can build links on.
func (c Config) DashboardConfigured() bool {
	_, ok := c.dashboardBase()
	return ok
}

func (c Config) dashboardBase() (*url.URL, bool) {
	base := strings.TrimSpace(c.DashboardBaseURL)
	if base == "" {
		return nil, false
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, false
	}
	return u, true
}

// RenderRegion maps physical placement to the public region accepted by the
// Render CLI. Internal placement stays fsn1; its public alias is frankfurt
// (user decision D7, 2026-10-29, w8/218). Only a surface that reports where
// bex runs uses it (sandboxes); a service, Postgres or Key Value reads back
// its own region (ResourceRegion).
func RenderRegion(region string) string {
	region = strings.TrimSpace(region)
	if region == "fsn1" {
		return "frankfurt"
	}
	return region
}

// RenderRegions is Render's region enum, as pinned in both its OpenAPI spec
// and its Blueprint schema.
var RenderRegions = []string{"frankfurt", "ohio", "oregon", "singapore", "virginia"}

// DefaultRegion is the region a resource created without one is in: Render's
// default, `"default": "oregon"` in its OpenAPI region schema and "If omitted,
// the default value is oregon" for services, Postgres and Key Value in its
// Blueprint spec. The pinned Render CLI sends it itself from `kv create` with
// no --region, so a resource from any default path shares the private network
// with that Key Value, as on Render (w8/m784; amends D7 of w8/218, which read
// back BEX_REGION's alias).
const DefaultRegion = "oregon"

// AnnotRegion records the Render region a service, Postgres or Key Value was
// created with. Placement stays BEX_REGION; the annotation is only what the
// resource reads back, as Render reads back the region it was created in
// (w9/105: Render's Terraform provider stores the response's region and
// aborts an apply that reads back another). The operator copies it onto the
// resource's pods as their private-network region (appv1alpha1.LabelRegion,
// w4/m712).
const AnnotRegion = appv1alpha1.AnnotationRegion

// StampRegion records requested on a new resource when it is a Render region.
// An omitted region records nothing, so the resource reads back DefaultRegion.
// Render's region is fixed at creation
// (render.com/docs/blueprint-spec: "You can't modify this value after
// creation"), so only creates call this.
func StampRegion(obj metav1.Object, requested string) {
	if !slices.Contains(RenderRegions, requested) {
		return
	}
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[AnnotRegion] = requested
	obj.SetAnnotations(annotations)
}

// EffectiveRegion returns the Render region a resource created with requested
// is in: requested when it is a Render region, else DefaultRegion. It is the
// region the resource reads back on every surface and the private network its
// pods join (w4/m712), whatever BEX_REGION places it in.
func EffectiveRegion(requested string) string {
	if slices.Contains(RenderRegions, requested) {
		return requested
	}
	return DefaultRegion
}

// ResourceRegion is the region a resource reads back on every surface: the
// Render region it was created with (StampRegion), else DefaultRegion.
func ResourceRegion(obj metav1.Object) string {
	return EffectiveRegion(obj.GetAnnotations()[AnnotRegion])
}

// CheckRequestedRegion is bex's one region policy for every create surface
// (REST, GraphQL, MCP; Blueprints apply the same rule through the schema enum
// and the capability registry). bex runs one region per control plane, so any
// Render region is accepted and the resource is placed in BEX_REGION; the
// region is recorded so the resource reads it back and joins that region's
// private network (StampRegion; ADR049 D7, user decision D1 2026-10-29,
// w8/152; w9/105; w4/m712). BEX_REGION's own spelling
// is not one of Render's regions and no surface reads it back (D7, w8/218),
// so it is refused like any other value outside Render's enum (w8/415).
func CheckRequestedRegion(region string) error {
	if region == "" || slices.Contains(RenderRegions, region) {
		return nil
	}
	return UnknownRegionError()
}

// UnknownRegionError is the 400 for a region outside Render's enum, worded
// like the pinned Render CLI's own check (`ParseRegion`, pkg/types/region.go):
// it lists Render's regions and nothing of bex's placement (w8/415).
func UnknownRegionError() error {
	return fmt.Errorf("%w: region must be one of: %s", core.ErrBadRequest, strings.Join(RenderRegions, ", "))
}

// Render dashboard path segments (docs/render-artifacts/dashboard-routes.md).
// Render's API returns `<dashboard>/{segment}/{id}` dashboardUrl values and its
// official CLI constructs the same shapes client-side, so bex emits them too;
// the dashboard serves them as redirect aliases onto its canonical routes.
const (
	PostgresDashboardRoute = "d"
	KeyValueDashboardRoute = "r"
	// BlueprintDashboardRoute is Render's `/blueprint/<exs-id>`, the
	// Blueprint's Resources page (w3/m677,
	// docs/render-artifacts/blueprint-pages.md).
	BlueprintDashboardRoute = "blueprint"
)

// serviceTypesShort maps Render serviceType enum values to its serviceTypeShort
// spellings.
var serviceTypesShort = map[string]string{
	"web_service":       "web",
	"private_service":   "pserv",
	"background_worker": "worker",
	"cron_job":          "cron",
	"static_site":       "static",
}

// ServiceTypeShort is Render's serviceTypeShort for a service type, the
// spelling of its env-group links, with Render's own CLI fallback (`web`) for
// an empty or unknown type. Unlike render.yaml's, it spells a static site
// "static".
func ServiceTypeShort(serviceType string) string {
	if short, ok := serviceTypesShort[serviceType]; ok {
		return short
	}
	return "web"
}

// ServiceDashboardRoute returns the type-aware Render dashboard segment for a
// service, which is its serviceTypeShort.
func ServiceDashboardRoute(serviceType string) string {
	return ServiceTypeShort(serviceType)
}

// DashboardURL joins a known dashboard route and resource id onto the trusted
// dashboard origin. Invalid/relative configuration and empty ids are omitted.
func (c Config) DashboardURL(route, id string) string {
	u, ok := c.dashboardBase()
	if !ok || id == "" {
		return ""
	}
	u.Path = path.Join(u.Path, route, id)
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// BlueprintSyncDashboardURL is Render's `/blueprint/<exs-id>/sync/<exe-id>`,
// one sync's page: Render documents a sync's dashboardUrl as "Link to this
// Sync in the Render Dashboard" (w3/m678,
// docs/render-artifacts/blueprint-pages.md). Either id empty omits it.
func (c Config) BlueprintSyncDashboardURL(blueprintID, syncID string) string {
	if blueprintID == "" || syncID == "" {
		return ""
	}
	return c.DashboardURL(BlueprintDashboardRoute, path.Join(blueprintID, "sync", syncID))
}

// Touch records a real API mutation on obj. Callers invoke it immediately
// before the Kubernetes write so a failed write never reports a new time.
func Touch(obj metav1.Object, now time.Time) {
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[UpdatedAtAnnotation] = now.UTC().Format(time.RFC3339Nano)
	obj.SetAnnotations(annotations)
}

// UpdatedAt returns the resource's last API mutation time (ADR006):
// the app.bex.co/updated-at annotation Touch stamps on every API write is
// authoritative when present — later reads return it unchanged until the
// next write. The operator's status-subresource writes also land in
// managedFields with fresh times, so they must never move updatedAt: a
// crash loop is not an update (w4/373).
//
// Legacy objects without the annotation fall back to managed-field times,
// still ignoring subresource: status entries — a status change is never an
// update. An object with neither source returns empty instead of copying
// creationTimestamp into a fake update time.
//
// It is never earlier than the object's creationTimestamp: a create stamps
// bex-api's nanosecond clock before the write, and the API server keeps
// creation to the whole second, so the two can cross (w4/579).
func UpdatedAt(obj metav1.Object) string {
	if raw := obj.GetAnnotations()[UpdatedAtAnnotation]; raw != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return notBeforeCreation(obj, parsed)
		}
	}
	var latest time.Time
	for _, field := range obj.GetManagedFields() {
		if field.Subresource == "status" {
			continue
		}
		if field.Time != nil && field.Time.After(latest) {
			latest = field.Time.Time
		}
	}
	if latest.IsZero() {
		return ""
	}
	return notBeforeCreation(obj, latest)
}

// notBeforeCreation formats t, or obj's creationTimestamp when t is earlier.
func notBeforeCreation(obj metav1.Object, t time.Time) string {
	if created := obj.GetCreationTimestamp().Time; t.Before(created) {
		t = created
	}
	return t.UTC().Format(time.RFC3339Nano)
}
