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
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// UpdatedAtAnnotation records the last successful bex-api resource mutation.
// The API's own write response reads it without waiting for a controller round
// trip, and no platform write moves it.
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
	if region == datacenters.Falkenstein {
		return DefaultRegion
	}
	return region
}

// RenderRegions is Render's region enum, as pinned in both its OpenAPI spec
// and its Blueprint schema (datacenters.RenderRegions).
var RenderRegions = datacenters.RenderRegions

// DefaultRegion is the region a new resource that names none is created with
// and reads back: frankfurt, the Render region bex's one data center (fsn1,
// Falkenstein, Germany) is the alias of (ADR049 D7). Render's own default is
// oregon; bex departs from it so the readback names the region nearest where
// the resource runs (docs/ADR128-regions-and-data-centers.md, user decision
// 2026-12-10/11, w10/m1020). StampRegion records it at creation, so what a
// resource reads back never depends on this constant again.
const DefaultRegion = "frankfurt"

// LegacyRegion is what a resource that records no region reads back:
// Render's default, oregon, which every resource created without a region
// read back before w10/m1020 (w8/m784). Every create records a region now, so
// this covers a hand-written CR, and what the projector records on the CR it
// makes for a row that has none.
const LegacyRegion = datacenters.LegacyRegion

// AnnotRegion records the Render region a service, Postgres or Key Value reads
// back. It is compatibility metadata only: Render reads back the region a
// resource was created in, and its Terraform provider stores the response's
// region and aborts an apply that reads back another (w9/105). The region
// places nothing and partitions nothing; the data center (AnnotDataCenter)
// is where the resource runs (ADR128).
const AnnotRegion = appv1alpha1.AnnotationRegion

// AnnotDataCenter records the data center a service, Postgres or Key Value
// was created in, mapped from its region (datacenters.ForRegion). It never
// changes after creation.
const AnnotDataCenter = appv1alpha1.AnnotationDataCenter

// StampRegion records, on a new resource, the region it reads back,
// CreateRegion(requested), and the data center that region maps to. Render's
// region is fixed at creation (render.com/docs/blueprint-spec: "You can't
// modify this value after creation"), so only creates call this, and a build
// source whose git build region a switch sets. The data center is kept when
// the resource already records one: it never changes after creation.
func StampRegion(obj metav1.Object, requested string) {
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	region := CreateRegion(requested)
	annotations[AnnotRegion] = region
	if _, ok := datacenters.Lookup(annotations[AnnotDataCenter]); !ok {
		annotations[AnnotDataCenter] = datacenters.ForRegion(region).ID
	}
	obj.SetAnnotations(annotations)
}

// CreateRegion is the region a resource whose create names requested reads
// back: requested when it is a Render region, else DefaultRegion.
func CreateRegion(requested string) string {
	if slices.Contains(RenderRegions, requested) {
		return requested
	}
	return DefaultRegion
}

// EffectiveRegion is the region a resource that records region reads back:
// region when it is a Render region, else LegacyRegion.
func EffectiveRegion(region string) string {
	return datacenters.EffectiveRegion(region)
}

// ResourceRegion is the region a resource reads back on every surface: the
// Render region it records (StampRegion), else LegacyRegion.
func ResourceRegion(obj metav1.Object) string {
	return EffectiveRegion(obj.GetAnnotations()[AnnotRegion])
}

// ResourceDataCenter is the data center a resource runs in: the one it
// records (StampRegion), else the one its region maps to.
func ResourceDataCenter(obj metav1.Object) datacenters.DataCenter {
	annotations := obj.GetAnnotations()
	return datacenters.Recorded(annotations[AnnotDataCenter], ResourceRegion(obj))
}

// CheckRequestedRegion is bex's one region policy for every create surface
// (REST, GraphQL, MCP; Blueprints apply the same rule through the schema enum
// and the capability registry). Any Render region is accepted, recorded so the
// resource reads it back, and mapped to the data center the resource runs in
// (StampRegion; ADR049 D7, user decision D1 2026-10-29, w8/152; w9/105;
// ADR128). BEX_REGION's own spelling
// is not one of Render's regions and no surface reads it back (D7, w8/218),
// so it is refused like any other value outside Render's enum (w8/415). The
// refusal is an *UnknownRegion.
func CheckRequestedRegion(region string) error {
	if region == "" || slices.Contains(RenderRegions, region) {
		return nil
	}
	return &UnknownRegion{Region: region}
}

// UnknownRegion is CheckRequestedRegion's refusal: UnknownRegionError, with
// the region the request named kept for the reads and creates that answer it
// in Render's own words (savedsearch.RESTUnknownRegion, w6/370;
// RESTDatastoreRegion, w6/400).
type UnknownRegion struct{ Region string }

func (e *UnknownRegion) Error() string { return UnknownRegionError().Error() }
func (e *UnknownRegion) Unwrap() error { return core.ErrBadRequest }

// UnknownRegionError is the 400 for a region outside Render's enum, worded
// like the pinned Render CLI's own check (`ParseRegion`, pkg/types/region.go):
// it lists Render's regions and nothing of bex's placement (w8/415).
func UnknownRegionError() error {
	return fmt.Errorf("%w: region must be one of: %s", core.ErrBadRequest, strings.Join(RenderRegions, ", "))
}

// renderCreateRegionOrder is the order Render's service create lists its
// regions in, the same on every read (read live 2026-12-25, w6/400), where
// its service list's order changes from one read to the next.
var renderCreateRegionOrder = []string{"oregon", "frankfurt", "ohio", "singapore", "virginia"}

// ServiceCreateRegionError is Render's REST service create's answer to a
// serviceDetails.region it does not know, a blank one included: 400 `invalid
// region: <r>. valid regions are: [oregon, frankfurt, ohio, singapore,
// virginia]`, nil for one of Render's (read live 2026-12-25, w6/400). It
// repeats the region only when it is made of an id's characters
// (core.IDCharacters, ADR006), where Render repeats any value.
func ServiceCreateRegionError(region string) error {
	if slices.Contains(RenderRegions, region) {
		return nil
	}
	return core.BadRequestSentence(withListedValue("invalid region", region) + ". valid regions are: [" + strings.Join(renderCreateRegionOrder, ", ") + "]")
}

// CheckSentRegion is CheckRequestedRegion for a create that tells a region
// sent blank from one left out: sent blank, it is refused, as Render's REST
// Postgres and Key Value creates refuse it (read live 2026-12-25, w6/400).
func CheckSentRegion(region string, sent bool) error {
	if sent && region == "" {
		return &UnknownRegion{}
	}
	return CheckRequestedRegion(region)
}

// RESTDatastoreRegion is err with CheckSentRegion's refusal in the words of
// Render's REST Postgres and Key Value creates, any other err as it is: 400
// `<r> must be one of [...]`, a blank region included, the five in an order
// that changes from one read to the next, which bex lists in its own fixed
// order (read live 2026-12-25, w6/400). A region not made of an id's
// characters (core.IDCharacters, ADR006) is named by its field, `region must
// be one of [...]`, where Render repeats any value.
func RESTDatastoreRegion(err error) error {
	var unknown *UnknownRegion
	if !errors.As(err, &unknown) {
		return err
	}
	subject := "region"
	if core.IDCharacters.MatchString(unknown.Region) {
		subject = unknown.Region
	}
	return core.BadRequestSentence(subject + " must be one of [" + strings.Join(RenderRegions, ", ") + "]")
}

// MCPDatastoreRegion is err with CheckSentRegion's refusal as Render's MCP
// create_postgres and create_key_value answer it, any other err as it is:
// their handlers forward the region to the REST create unchecked and relay its
// RESTDatastoreRegion sentence as `received response code 400: <r> must be
// one of [...]`, a blank region included (read live 2026-12-25, w6/415).
func MCPDatastoreRegion(err error) error {
	var unknown *UnknownRegion
	if !errors.As(err, &unknown) {
		return err
	}
	return mcputil.RelayedRefusal(RESTDatastoreRegion(err))
}

// ServiceListRegionError and DatastoreListRegionError are Render's lists'
// answers to the first of regions it does not know (core.ListedValues). GET
// /services refuses a blank one too, with 400 `invalid region: <r>. valid
// regions are [...]`, which it lists in an order that changes from one read
// to the next. GET /postgres, /key-value and /redis drop a blank one and
// answer 404 `not found: region: <r>`. Both repeat the region only when it is
// made of an id's characters (core.IDCharacters, ADR006), where Render
// repeats any value.
func ServiceListRegionError(regions []string) error {
	return firstOutside(regions, RenderRegions, "invalid region", "valid regions are")
}

func DatastoreListRegionError(regions []string) error {
	for _, region := range regions {
		if region != "" && !slices.Contains(RenderRegions, region) {
			return core.NotFoundSentence(withListedValue("not found: region", region))
		}
	}
	return nil
}

// serviceListRuntimes is GET /services' env filter's values, in the order
// its refusal lists them on every read.
var serviceListRuntimes = []string{"docker", "python", "ruby", "node", "elixir", "go", "rust", "image"}

// serviceListTypes is GET /services' type filter's values.
var serviceListTypes = []string{
	appv1alpha1.TypeStaticSite, appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService,
	appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob,
}

// renderSuspendedValues is the suspended filter's two values.
var renderSuspendedValues = []string{core.RenderSuspended, core.RenderNotSuspended}

// ServiceListRuntimeError and ServiceListSuspendedError are GET /services'
// answers to the first value of its env and suspended filters outside
// Render's (read live 2026-12-25, w6/401), a blank, padded or capitalised one
// included: 400 `invalid runtime: <v>. valid runtimes are [docker, python,
// ruby, node, elixir, go, rust, image]` and `invalid suspended value: <v>.
// valid values are [suspended, not_suspended]`. Each repeats the value only
// when it is made of an id's characters (ADR006), where Render repeats any.
func ServiceListRuntimeError(runtimes []string) error {
	return firstOutside(runtimes, serviceListRuntimes, "invalid runtime", "valid runtimes are")
}

func ServiceListSuspendedError(values []string) error {
	return firstOutside(values, renderSuspendedValues, "invalid suspended value", "valid values are")
}

// ServiceListFilterError is GET /services' refusal of the first of its
// region, env and suspended filters to hold a value outside Render's. Render
// judges the three in the order of a Go map of the query, which follows the
// order the query first names them on most reads and not on every one (read
// live 2026-12-25, w6/401); bex follows the query's order on every read.
func ServiceListFilterError(rawQuery string) error {
	checks := map[string]func([]string) error{
		"region": ServiceListRegionError, "env": ServiceListRuntimeError, "suspended": ServiceListSuspendedError,
	}
	query, _ := url.ParseQuery(rawQuery)
	for pair := range strings.SplitSeq(rawQuery, "&") {
		key, _, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(key)
		check := checks[name]
		if err != nil || check == nil {
			continue
		}
		delete(checks, name)
		if err := check(core.ListedValues(query, name)); err != nil {
			return err
		}
	}
	return nil
}

// ServiceListTypeFilter is GET /services' type filter as Render's list reads
// it (read live 2026-12-25, w6/401): a piece that names no service type, a
// blank, padded or capitalised one included, is dropped and never refused,
// and a filter sent with none left keeps every service but the cron jobs.
// With no piece it keeps every service.
func ServiceListTypeFilter(pieces []string) func(serviceType string) bool {
	if len(pieces) == 0 {
		return func(string) bool { return true }
	}
	var known []string
	for _, piece := range pieces {
		if slices.Contains(serviceListTypes, piece) {
			known = append(known, piece)
		}
	}
	if len(known) == 0 {
		return func(serviceType string) bool { return serviceType != appv1alpha1.TypeCronJob }
	}
	return func(serviceType string) bool { return slices.Contains(known, serviceType) }
}

// PostgresListSuspended is GET /postgres' suspended filter as Render's list
// reads it (read live 2026-12-25, w6/401). Its pieces, blanks dropped, must be
// exactly one of suspended and not_suspended, so two are refused even when
// both are, with 400 `invalid value for suspended: [<pieces>]`, the pieces
// joined by a space (`[]` when every piece was blank). It returns the one
// value, or "" when no piece was sent. The pieces are listed only when each
// is one of the two or made of an id's characters (ADR006), otherwise
// `invalid value for suspended`.
func PostgresListSuspended(pieces []string) (string, error) {
	if len(pieces) == 0 {
		return "", nil
	}
	kept := slices.DeleteFunc(slices.Clone(pieces), func(piece string) bool { return piece == "" })
	if len(kept) == 1 && slices.Contains(renderSuspendedValues, kept[0]) {
		return kept[0], nil
	}
	sentence := "invalid value for suspended"
	if !slices.ContainsFunc(kept, func(piece string) bool {
		return !slices.Contains(renderSuspendedValues, piece) && !core.IDCharacters.MatchString(piece)
	}) {
		sentence += ": [" + strings.Join(kept, " ") + "]"
	}
	return "", core.BadRequestSentence(sentence)
}

// CustomDomainListTypeError and CustomDomainListStatusError are a service's
// custom domain list's answers to its domainType and verificationStatus
// filters, each one value of Render's two (read live 2026-12-27, w6/m1173): a
// second piece, a blank or repeated one included, is refused with 400
// `domainType filter only accepts one value`, and any other value, a blank,
// padded or capitalised one included, with `invalid domainType: <v>. Valid
// domain types are [apex, subdomain]`. No piece is no filter.
func CustomDomainListTypeError(pieces []string) error {
	return oneOf(pieces, customDomainTypes, "domainType", "Valid domain types are")
}

func CustomDomainListStatusError(pieces []string) error {
	return oneOf(pieces, customDomainStatuses, "verificationStatus", "Valid verification statuses are")
}

// CustomDomainListFilterError is the REST list's refusal of either filter:
// Render judges domainType first, whichever the query names first.
func CustomDomainListFilterError(query url.Values) error {
	if err := CustomDomainListTypeError(core.ListedValues(query, "domainType")); err != nil {
		return err
	}
	return CustomDomainListStatusError(core.ListedValues(query, "verificationStatus"))
}

var (
	customDomainTypes    = []string{"apex", "subdomain"}
	customDomainStatuses = []string{"verified", "unverified"}
)

// oneOf refuses a filter that takes one of values and was sent more than one
// piece, or a piece outside them.
func oneOf(pieces, values []string, filter, valid string) error {
	if len(pieces) > 1 {
		return core.BadRequestSentence(filter + " filter only accepts one value")
	}
	return firstOutside(pieces, values, "invalid "+filter, valid)
}

// BuildSourceListPreviewsError is GET /build-sources' answer to its
// includePreviews (read live 2026-12-27, w6/m1173): one value
// strconv.ParseBool takes, or 400 `includePreviews accepts a single boolean`
// for a second piece and `includePreviews must be a boolean: <ParseBool's
// error>` otherwise, a blank one included. The error, which quotes the value,
// is left out of one not made of an id's characters (ADR006). bex has no
// preview services, so a value it takes lists the same rows
// (.pm/DO_NOT_DO.md).
func BuildSourceListPreviewsError(pieces []string) error {
	if len(pieces) == 0 {
		return nil
	}
	if len(pieces) > 1 {
		return core.BadRequestSentence("includePreviews accepts a single boolean")
	}
	_, err := strconv.ParseBool(pieces[0])
	if err == nil {
		return nil
	}
	sentence := "includePreviews must be a boolean"
	if core.IDCharacters.MatchString(pieces[0]) {
		sentence += ": " + err.Error()
	}
	return core.BadRequestSentence(sentence)
}

// firstOutside answers `<refusal>: <v>. <valid> [<values>]` for the first of
// pieces outside values, listing values in their order.
func firstOutside(pieces, values []string, refusal, valid string) error {
	for _, piece := range pieces {
		if !slices.Contains(values, piece) {
			return core.BadRequestSentence(withListedValue(refusal, piece) + ". " + valid + " [" + strings.Join(values, ", ") + "]")
		}
	}
	return nil
}

func withListedValue(sentence, value string) string {
	if core.IDCharacters.MatchString(value) {
		return sentence + ": " + value
	}
	return sentence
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

// StampRelease pins an App's open deploy to the release generation whose work
// it represents, so the operator adopts that identity instead of inferring one
// from whatever metadata generation it observes first (see
// AnnotationReleaseGeneration's own contract). It is the one writer of that
// annotation: every write that opens a deploy goes through it.
//
// The same write moves updatedAt, as Render moves a service's when its deploy
// is created (w34-routine/592), so no deploy trigger can leave it behind. It
// also ends the wait of a service created with no deploy (w7/125).
func StampRelease(a *appv1alpha1.App, generation int64, now time.Time) {
	metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration,
		strconv.FormatInt(generation, 10))
	delete(a.Annotations, appv1alpha1.AnnotationAwaitingFirstDeploy)
	Touch(a, now)
}

// UpdatedAt returns the resource's last API mutation time (ADR006): the
// app.bex.co/updated-at annotation Touch stamps on every API write, which later
// reads return unchanged until the next write.
//
// An object without the annotation reads its creation time (core.CreatedAt),
// never a managedFields time: the operator's last-active stamp, a label or a
// maintenance patch moves those, and none is an update (w4/373,
// w34-routine/584). The store projector gives a managed App that lost its
// annotation one from its row (stampLabels). An object not yet written has
// neither time and returns empty.
//
// It is never earlier than the object's creation: a create stamps bex-api's
// nanosecond clock before the write, and the API server keeps creation to the
// whole second, so the two can cross (w4/579). A restored CR's fresh
// creationTimestamp does not count as an update (w8-routine/467).
func UpdatedAt(obj metav1.Object) string {
	updated := core.CreatedAt(obj)
	if raw := obj.GetAnnotations()[UpdatedAtAnnotation]; raw != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil && parsed.After(updated) {
			updated = parsed
		}
	}
	if updated.IsZero() {
		return ""
	}
	return updated.UTC().Format(time.RFC3339Nano)
}
