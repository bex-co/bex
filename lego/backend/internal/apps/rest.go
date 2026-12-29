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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// patchServiceRequest is the subset of Render's PATCH /v1/services/{id} body
// bex honors: plan and type-specific details nested under serviceDetails plus
// Render's top-level identity, source, and deploy settings. PATCH is partial —
// recognized fields that bex cannot honor are rejected explicitly, so an
// official CLI command never reports success after silently dropping intent;
// omitting a field leaves it unchanged.
type patchServiceRequest struct {
	ServiceDetails *struct {
		// Plan is presence-aware: an explicit "" or null is refused as
		// update_service and updateServicePlan refuse it, not skipped (w2/m1038).
		Plan optionalPlan `json:"plan"`
		// HealthCheckPath is presence-aware: "" clears the path, but null is
		// refused as update_service and setHealthCheckPath refuse it.
		HealthCheckPath optionalText `json:"healthCheckPath"`
		// PreDeployCommand is presence-aware the same way: "" clears it, null
		// is refused as GraphQL and MCP refuse it (w2/125).
		PreDeployCommand optionalText `json:"preDeployCommand"`
		// Schedule, PublishPath, BuildCommand, Runtime and IdleTTLSeconds are
		// presence-aware the same way: a null is refused as GraphQL and MCP
		// refuse it, not read as an omission (w2/125).
		Schedule     optionalText `json:"schedule"`
		PublishPath  optionalText `json:"publishPath"`
		BuildCommand optionalText `json:"buildCommand"`
		// RenderSubdomainPolicy is Render's webServiceDetails/staticSiteDetails
		// renderSubdomainPolicy (enabled|disabled) at its documented nesting. A
		// pointer so "absent" (leave unchanged) is distinct from an explicit value;
		// the nested spelling wins over the top-level one when both are sent,
		// matching healthCheckPath/preDeployCommand/schedule (w6/m130).
		RenderSubdomainPolicy optionalString  `json:"renderSubdomainPolicy"`
		EnvSpecific           json.RawMessage `json:"envSpecificDetails"`
		Previews              json.RawMessage `json:"previews"`
		// PullRequestPreviewsEnabled is declared by Render's PATCH schema and
		// refused by name (unsupportedField).
		PullRequestPreviewsEnabled json.RawMessage `json:"pullRequestPreviewsEnabled"`
		// Runtime is Render's runtime change (w5/m152).
		Runtime optionalText `json:"runtime"`
		// Cache is Render's edge caching, {profile} (w5/m151).
		Cache *struct {
			Profile string `json:"profile"`
		} `json:"cache"`
		MaintenanceMode json.RawMessage `json:"maintenanceMode"`
		IPAllowList     json.RawMessage `json:"ipAllowList"`
		// IdleTTLSeconds is not Render's: its Free spin-down window is a fixed
		// 15 minutes. It is still read so a positive value gets checkIdleTTL's
		// 400 instead of being ignored, and an echoed 0 is accepted (w1/m1124).
		IdleTTLSeconds optionalIdleTTL `json:"idleTTLSeconds"`
		// MaxShutdownDelaySeconds is Render's graceful SIGTERM window. The
		// custom optional integer preserves omission for PATCH and returns a
		// field-named 400 for strings, fractions, booleans, or null.
		MaxShutdownDelaySeconds optionalInt32 `json:"maxShutdownDelaySeconds"`
		// Port is not Render's: PORT sets it. It is still read so that a new
		// port gets portChange's 400, and one a caller read back here is
		// accepted (w1/m1203). The nested spelling wins when both are sent,
		// matching healthCheckPath and preDeployCommand.
		Port optionalPort `json:"port"`
	} `json:"serviceDetails"`
	// BuildSourceID is Render's top-level servicePATCH buildSourceId: a
	// non-empty value links the service to that build source.
	BuildSourceID *string `json:"buildSourceId"`
	// Render calls the mutable human-facing label `name`; displayName remains a
	// bex extension accepted for dashboard/backward compatibility.
	Name *string `json:"name"`
	Repo *string `json:"repo"`
	// Port is the top-level spelling of serviceDetails.port, which wins when
	// both are sent.
	Port *int32 `json:"port"`
	// IdleTTLSeconds is read at the top level too, where the REST read used to
	// return it (w4/455), so an old read-modify-write client gets the same
	// answer: 0 accepted, anything else checkIdleTTL's 400 (w1/m1124).
	// serviceDetails.idleTTLSeconds wins when both are sent.
	IdleTTLSeconds optionalIdleTTL `json:"idleTTLSeconds"`
	// Image is present when the official CLI updates an image-backed service.
	Image  *imageRef `json:"image"`
	Branch *string   `json:"branch"`
	// DisplayName is the mutable human label. A pointer distinguishes omission
	// (leave unchanged) from an explicit empty string (clear and fall back to the
	// immutable App name).
	DisplayName *string `json:"displayName"`
	// RootDir is a pointer so "absent" (leave unchanged) is distinct from an
	// explicit "" (restore the repo root) — Render's Root Directory setting,
	// the Settings → Build & Deploy save flow (w5/m13).
	RootDir *string `json:"rootDir"`
	// BuildFilter is Render's Build Filters object (top-level, verified against
	// Render's servicePATCH schema). A pointer so "absent" (leave unchanged) is
	// distinct from an explicit object (set, or clear when both arrays are empty)
	// — the Settings → Build & Deploy save flow (w1/m34).
	BuildFilter *BuildFilterView `json:"buildFilter"`
	// AutoDeploy is Render's "yes"/"no" toggle for push-to-deploy
	// (spec.autoDeploy, w2/m9). nil => absent (leave unchanged); any other
	// value, "" included, is refused (judgePatchInRendersOrder).
	AutoDeploy *string `json:"autoDeploy"`
	// AutoDeployTrigger is Render's newer autoDeployTrigger enum for the same
	// toggle (off|commit|checksPass, w5/m53). A request carrying it and
	// autoDeploy is refused, as Render's is (errAutoDeployBoth, w8/347);
	// "checksPass" gates the deploy on the commit's GitHub checks (w1/m181,
	// checks_pass.go); "" => absent.
	AutoDeployTrigger string `json:"autoDeployTrigger"`
	// NotifyOnFail is Render's exact per-service notifyOnFail enum (default |
	// notify | ignore, docs/render-artifacts/notify-on-fail.md). A pointer so
	// "absent" (leave unchanged) is distinct from an explicit value; an
	// unrecognized value is core.ErrBadRequest.
	NotifyOnFail optionalString `json:"notifyOnFail"`
	// RenderSubdomainPolicy is Render's renderSubdomainPolicy field: "enabled"
	// or "disabled". Presence-aware like NotifyOnFail: an explicit null reads as
	// "" and is refused. "disabled" without a custom domain is core.ErrBadRequest.
	RenderSubdomainPolicy optionalString `json:"renderSubdomainPolicy"`
	// Schedule + Command are a cron_job's schedule expression and entrypoint
	// override (w5/m18). Only honored when the target App is a cron_job
	// (core.ErrBadRequest otherwise). Pointers so "absent" (leave unchanged) is
	// distinct from an explicit ""; schedule must be a non-empty 5-field crontab.
	Schedule optionalText `json:"schedule"`
	Command  *string      `json:"command"`
	// HealthCheckPath is the HTTP path the ReadinessProbe pings (w1/m23/t001 +
	// w5/009). A pointer so "absent" is distinct from an explicit "" (reset to "/").
	HealthCheckPath *string `json:"healthCheckPath"`
	// PreDeployCommand is Render's Pre-Deploy Command (w1/m33). A pointer so
	// "absent" (leave unchanged) is distinct from an explicit "" (clear the step).
	PreDeployCommand *string `json:"preDeployCommand"`
	// DryRun, when true, previews the plan change without writing (w2/m29).
	// Honored when serviceDetails.plan is set; other PATCH fields are not previewed.
	// Can also be set via the ?dryRun=true query parameter.
	DryRun bool `json:"dryRun,omitempty"`
}

// scaleRequest is Render's POST /v1/services/{id}/scale body: the desired
// running instance count. numInstances < 1 or > 100 is core.ErrBadRequest.
type scaleRequest struct {
	NumInstances int32 `json:"numInstances"`
}

// optionalInt32 distinguishes an omitted JSON property from an explicit value
// without accepting encoding/json's usual float/string coercion. It is used by
// maxShutdownDelaySeconds on both create and PATCH so malformed types get the
// same named error before reaching the shared range/type validation.
type optionalInt32 struct {
	Value int32
	Set   bool
}

func (v *optionalInt32) UnmarshalJSON(data []byte) error {
	var value int32
	if string(data) == "null" || json.Unmarshal(data, &value) != nil {
		return &core.JSONFieldError{Message: "maxShutdownDelaySeconds must be a whole number of seconds"}
	}
	v.Value = value
	v.Set = true
	return nil
}

// optionalIdleTTL is idleTTLSeconds on PATCH: Set tells an omitted window
// (leave unchanged) from an explicit one, 0 included, and a null or
// non-integer is a field-named 400, as GraphQL and MCP refuse it (w2/125).
type optionalIdleTTL struct {
	Value int32
	Set   bool
}

func (v *optionalIdleTTL) UnmarshalJSON(data []byte) error {
	var value int32
	if string(data) == "null" || json.Unmarshal(data, &value) != nil {
		return &core.JSONFieldError{Message: "idleTTLSeconds must be a whole number of seconds"}
	}
	v.Value = value
	v.Set = true
	return nil
}

// ptr is the window as the patch carries it: nil when omitted.
func (v optionalIdleTTL) ptr() *int32 {
	if !v.Set {
		return nil
	}
	return &v.Value
}

// optionalPort is serviceDetails.port on PATCH: Set tells an omitted port
// (leave unchanged) from an explicit one, and a null or non-integer is a
// field-named 400, as GraphQL and MCP refuse it (w2/125).
type optionalPort struct {
	Value int32
	Set   bool
}

func (v *optionalPort) UnmarshalJSON(data []byte) error {
	var value int32
	if string(data) == "null" || json.Unmarshal(data, &value) != nil {
		return &core.JSONFieldError{Message: "port must be a whole number"}
	}
	v.Value = value
	v.Set = true
	return nil
}

// optionalString is an enum string on PATCH (notifyOnFail,
// renderSubdomainPolicy): Set tells an omitted field (leave unchanged) from an
// explicit one, and a null reads as "" so it reaches the enum's refusal, as
// GraphQL and MCP refuse it (w2/113). A non-string is a field-named 400.
type optionalString struct {
	Value string
	Set   bool
}

func (v *optionalString) UnmarshalJSON(data []byte) error {
	v.Set = true
	if string(data) == "null" {
		return nil
	}
	if json.Unmarshal(data, &v.Value) != nil {
		return &core.JSONFieldError{Message: "must be a string"}
	}
	return nil
}

// ptr is the field's value for the patch, nil when omitted.
func (v optionalString) ptr() *string {
	if !v.Set {
		return nil
	}
	return &v.Value
}

// optionalText is a free-text string on PATCH whose empty value is a real
// setting (healthCheckPath's clears the path): Set tells an omitted field from
// an explicit one, and a null or non-string is a field-named 400, as GraphQL
// and MCP refuse it.
type optionalText struct {
	Value string
	Set   bool
}

func (v *optionalText) UnmarshalJSON(data []byte) error {
	if string(data) == "null" || json.Unmarshal(data, &v.Value) != nil {
		return &core.JSONFieldError{Message: "must be a string"}
	}
	v.Set = true
	return nil
}

// ptr is the text as the patch carries it: nil when omitted.
func (v optionalText) ptr() *string {
	if !v.Set {
		return nil
	}
	return &v.Value
}

// optionalPlan is serviceDetails.plan on PATCH: Set tells an omitted plan
// (leave unchanged) from an explicit one, null included, which reads as "" and
// reaches checkPlanPolicy's refusal. A non-string is a field-named 400.
type optionalPlan struct {
	Value string
	Set   bool
}

func (v *optionalPlan) UnmarshalJSON(data []byte) error {
	v.Set = true
	if string(data) == "null" {
		return nil
	}
	if json.Unmarshal(data, &v.Value) != nil {
		return &core.JSONFieldError{Message: "serviceDetails.plan must be a string"}
	}
	return nil
}

// createServiceRequest is the POST /v1/services body — shaped to Render's create
// schema (verified against its public API: top-level name/repo/branch/image
// object/envVars, plan + numInstances + healthCheckPath nested under
// serviceDetails, type used to pick private_service). bex reads the Render
// fields it can honor, including native runtime/build/start commands, and adds
// a few extensions. Region remains a one-region platform concern. One of
// repo/image is required.
type createServiceRequest struct {
	// OwnerID is the workspace to create the service IN (Render's `ownerId`,
	// w6/m14). Render requires it; bex keeps it OPTIONAL — omitted, the service
	// lands in the caller's default workspace (their oldest membership), which
	// keeps every single-workspace client working unchanged. Naming a workspace
	// the caller is not a member of is 403, never a silent create somewhere else.
	OwnerID string `json:"ownerId"`
	// Render fields.
	Type          string    `json:"type"`     // web_service (default) | private_service | background_worker | cron_job
	Schedule      string    `json:"schedule"` // cron expression, required when type is cron_job
	Command       string    `json:"command"`  // overrides the image's entrypoint for a cron_job; empty runs its own command
	Name          string    `json:"name"`
	Repo          *string   `json:"repo"`  // a pointer: one sent empty is refused as no URL
	Image         *imageRef `json:"image"` // prebuilt image: Render nests the path in an object
	Branch        string    `json:"branch"`
	EnvironmentID string    `json:"environmentId"`
	AutoDeploy    string    `json:"autoDeploy"` // Render's "yes"|"no"; "" => default
	// AutoDeployTrigger is Render's off|commit|checksPass enum (w5/m53); sent
	// with autoDeploy it is refused (errAutoDeployBoth, w8/347); "" => default.
	AutoDeployTrigger string `json:"autoDeployTrigger"`
	// NotifyOnFail is Render's exact per-service notifyOnFail enum (default |
	// notify | ignore); "" => default (docs/render-artifacts/notify-on-fail.md).
	NotifyOnFail   string             `json:"notifyOnFail"`
	EnvVars        []envVarInput      `json:"envVars"`
	SecretFiles    []secretFileInput  `json:"secretFiles"`
	ServiceDetails *serviceDetailsReq `json:"serviceDetails"`
	// bex extensions (no Render create-body equivalent): the build strategy,
	// custom domains in one call, and a top-level plan convenience.
	Builder string `json:"builder"`
	// RootDir scopes build-from-git to a subdirectory of Repo, mirroring
	// Render's Root Directory setting (monorepo support). Empty is the repo root.
	RootDir string `json:"rootDir"`
	// BuildFilter is Render's Build Filters object (top-level, verified against
	// Render's servicePOST schema): glob patterns gating git-push auto-deploys.
	BuildFilter *BuildFilterView `json:"buildFilter"`
	// Port is refused, here and under serviceDetails; PORT sets it
	// (checkCreatePort, w1/m1203).
	Port    int32    `json:"port"`
	Plan    string   `json:"plan"`
	Domains []string `json:"domains"`
	// PublishPath is a static_site's publish directory; a top-level convenience
	// mirroring serviceDetails.publishPath (top level wins).
	PublishPath string `json:"publishPath"`
	// PreDeployCommand is Render's Pre-Deploy Command (w1/m33); a top-level
	// convenience mirroring serviceDetails.preDeployCommand (top level wins).
	PreDeployCommand string `json:"preDeployCommand"`
	// Routes/Headers are a static_site's edge rules at create time (mirroring
	// serviceDetails.routes/headers; top level wins).
	Routes  []staticRoutePostReq `json:"routes"`
	Headers []StaticHeaderView   `json:"headers"`
	// RenderSubdomainPolicy is Render's renderSubdomainPolicy field: "enabled"
	// (default) or "disabled". Cannot be "disabled" without at least one custom
	// domain in Domains.
	RenderSubdomainPolicy string `json:"renderSubdomainPolicy"`
	// DryRun, when true, resolves the spec and returns a preview without any
	// Kubernetes or store writes — zero side effects (w2/m29). Response status
	// is 200 (not 201 Created) to signal that no resource was actually created.
	// Can also be set via the ?dryRun=true query parameter.
	DryRun bool `json:"dryRun,omitempty"`
}

// imageRef is Render's prebuilt-image object: the image path lives under
// `image.imagePath`, not a bare top-level string. The official CLI always
// serializes ownerId because its generated Image.OwnerId field is required;
// create/update currently send the empty string and rely on the top-level or
// existing service owner. registryCredentialId is a RawMessage so omission
// remains distinct from an explicit empty-string clear.
type imageRef struct {
	ImagePath            string          `json:"imagePath"`
	OwnerID              string          `json:"ownerId"`
	RegistryCredentialID json.RawMessage `json:"registryCredentialId"`
}

// serviceDetailsReq is where Render nests plan, numInstances and healthCheckPath
// on create — the same location PATCH and GET report them. schedule is Render's
// cronJobDetails.schedule (accepted here or at the top level, top level wins).
type serviceDetailsReq struct {
	Plan string `json:"plan"`
	// Region is emitted by the official CLI on service creation. bex is a
	// single-region platform: Create checks it against the shared policy
	// (resourcemeta.CheckRequestedRegion) and normalizes it to the configured
	// placement, as Blueprints do (w8/152). A pointer, because Render refuses
	// one sent blank where it reads one left out as its default (w6/400).
	Region                  *string       `json:"region"`
	NumInstances            *int32        `json:"numInstances"`
	HealthCheckPath         string        `json:"healthCheckPath"`
	MaxShutdownDelaySeconds optionalInt32 `json:"maxShutdownDelaySeconds"`
	Runtime                 string        `json:"runtime"`
	Port                    int32         `json:"port"` // refused, as the top-level port is, unless the default
	// Env is Render's deprecated spelling for Runtime; Runtime wins.
	Env                string                 `json:"env"`
	EnvSpecificDetails *envSpecificDetailsReq `json:"envSpecificDetails"`
	Schedule           string                 `json:"schedule"`
	Command            string                 `json:"command"`
	// BuildCommand is staticSiteDetails.buildCommand. Runtime-backed service
	// types carry it inside envSpecificDetails instead.
	BuildCommand string `json:"buildCommand"`
	// PublishPath is Render's staticSiteDetails.publishPath — the built output
	// directory a static_site serves. Accepted here or at the top level (top
	// level wins), mirroring schedule/command.
	PublishPath string `json:"publishPath"`
	// PreDeployCommand is Render's serviceDetails.preDeployCommand — the command
	// run against the new image before it serves traffic (w1/m33). Accepted here
	// (Render-faithful) or at the top level (top level wins).
	PreDeployCommand string `json:"preDeployCommand"`
	// RenderSubdomainPolicy is Render's webServiceDetails/staticSiteDetails
	// renderSubdomainPolicy (enabled|disabled). Render's spec declares it here —
	// never on the top-level service — so a Render-shaped client sends it nested.
	// bex accepts it here (Render-faithful) or at the top level (top level wins),
	// mirroring publishPath/preDeployCommand (w6/m130).
	RenderSubdomainPolicy string          `json:"renderSubdomainPolicy"`
	Previews              json.RawMessage `json:"previews"`
	MaintenanceMode       json.RawMessage `json:"maintenanceMode"`
	IPAllowList           json.RawMessage `json:"ipAllowList"`
	// Disk is Render's serviceDetails.disk (schema `serviceDisk`) on the
	// web/private/worker POST bodies — how a Render client attaches a disk at
	// create time. Before w1/m88/t001 bex had no such field, and because
	// Render-matched routes decode strictly, a Render-shaped create carrying it
	// failed with `unknown field "disk"` rather than being honored or ignored.
	//
	// Render requires only name + mountPath here (sizeGB is optional and
	// defaults to 1), which is why the standalone POST /v1/disks still requires
	// sizeGB while this path does not — that asymmetry is Render's, and bex
	// reproduces it rather than smoothing it out.
	Disk *serviceDiskReq `json:"disk"`
	// Routes/Headers are Render's staticSiteDetailsPOST edge rules, and
	// Autoscaling its webServiceDetailsPOST/privateServiceDetailsPOST/
	// backgroundWorkerDetailsPOST autoscaling — where Render's schema puts them.
	// bex also takes routes/headers at the top level (top level wins).
	// Autoscaling stays raw so it is one whole policy, not seven independent
	// leaves: no single leaf means anything without the others.
	Routes      []staticRoutePostReq `json:"routes"`
	Headers     []StaticHeaderView   `json:"headers"`
	Autoscaling json.RawMessage      `json:"autoscaling"`
	// PullRequestPreviewsEnabled is refused by name like previews (PR previews
	// are a recorded non-goal).
	PullRequestPreviewsEnabled json.RawMessage `json:"pullRequestPreviewsEnabled"`
	// InternalRouting is Render's webServiceDetailsPOST internalRouting
	// (`ipOnly`), which only its generated clients know and Render grants to
	// workspaces one by one: refused by name (internalRoutingRefusal, w22/056).
	InternalRouting json.RawMessage `json:"internalRouting"`
	// BuildSourceID links the new service to a Render Build Source, which
	// then provides all its source and build configuration (w2/m254 t005).
	BuildSourceID *string `json:"buildSourceId"`
}

// internalRoutingRefusal refuses Render's serviceDetails.internalRouting
// (w22/056, ADR018 § Render operation omissions): a service never starts with
// routing other than what its caller asked for. null asks for nothing, as an
// omitted field does, and both are Render's standard routing.
func internalRoutingRefusal(value json.RawMessage) error {
	if len(value) == 0 || string(value) == "null" {
		return nil
	}
	return core.NewBadRequestError("SERVICE_INTERNAL_ROUTING_UNSUPPORTED",
		"internal routing (serviceDetails.internalRouting) is not available on bex: create the service without it, and other services reach it through standard routing",
		map[string]any{"field": "serviceDetails.internalRouting"})
}

// serviceDiskReq is Render's `serviceDisk` create schema.
type serviceDiskReq struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SizeGB    *int32 `json:"sizeGB"`
}

func (d serviceDiskReq) view() *ServiceDiskView {
	return &ServiceDiskView{Name: d.Name, MountPath: d.MountPath, SizeGB: ptr.Deref(d.SizeGB, diskRESTCreateDefaultSizeGB)}
}

// staticRoutePostReq is Render's `routePost` schema: a redirect/rewrite rule
// plus its optional 0-based priority ("Defaults to last in the priority list",
// w4/751). Used on POST /v1/services and POST /v1/services/{id}/routes; bulk
// PUT /v1/services/{id}/routes keeps []StaticRouteView (Render's `routePut`,
// which carries no priority). Fields are declared directly rather than
// embedding StaticRouteView so jsonWireLeaves sees flat JSON paths.
type staticRoutePostReq struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Priority    *int   `json:"priority"`
}

func (r staticRoutePostReq) view() StaticRouteView {
	return StaticRouteView{Type: r.Type, Source: r.Source, Destination: r.Destination}
}

func orderRESTCreateRoutes(in []staticRoutePostReq) ([]StaticRouteView, error) {
	if len(in) == 0 {
		return nil, nil
	}
	items := make([]prioritizedRoute, len(in))
	for i, r := range in {
		items[i] = prioritizedRoute{route: r.view(), priority: r.Priority}
	}
	return orderCreateRoutes(items)
}

// decodeMaintenanceMode preserves Render's required-key semantics: when the
// object is supplied, both enabled and uri must be present (including explicit
// false and the empty string).
func decodeMaintenanceMode(ctx context.Context, raw json.RawMessage) (*MaintenanceModeView, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var wire struct {
		Enabled *bool   `json:"enabled"`
		URI     *string `json:"uri"`
	}
	if string(raw) == "null" || core.UnmarshalJSON(ctx, raw, &wire) != nil || wire.Enabled == nil || wire.URI == nil {
		return nil, fmt.Errorf("%w: serviceDetails.maintenanceMode requires enabled and uri", core.ErrBadRequest)
	}
	return &MaintenanceModeView{Enabled: *wire.Enabled, URI: *wire.URI}, nil
}

type envSpecificDetailsReq struct {
	BuildCommand         string          `json:"buildCommand"`
	StartCommand         string          `json:"startCommand"`
	DockerCommand        string          `json:"dockerCommand"`
	DockerContext        string          `json:"dockerContext"`
	DockerfilePath       string          `json:"dockerfilePath"`
	RegistryCredentialID json.RawMessage `json:"registryCredentialId"`
	// RegistryCredential is the credential object Render's Terraform provider
	// sends on every Docker or image cron job create, because it builds that
	// request from Render's response type (DockerDetails). Render answers it
	// 201 (w9/m472 t003). Only its id is read.
	RegistryCredential *registryCredentialObject `json:"registryCredential"`
}

// registryCredentialObject is Render's registryCredential response object as
// a create body carries it. With no credential configured the provider sends
// it zero-valued: an empty id and updatedAt "0001-01-01T00:00:00Z". name,
// registry, username and updatedAt describe the credential the id names, so
// they are decoded (strict decoding refuses an undeclared key) and ignored.
type registryCredentialObject struct {
	ID        string          `json:"id"`
	Name      json.RawMessage `json:"name"`
	Registry  json.RawMessage `json:"registry"`
	Username  json.RawMessage `json:"username"`
	UpdatedAt json.RawMessage `json:"updatedAt"`
}

// registryCredentialID is the credential the create's envSpecificDetails
// names, in registryCredentialId's raw form: that field, or a non-empty
// registryCredential.id, which binds the same way. An empty object id binds
// none. Both naming different credentials is refused by name.
func (d envSpecificDetailsReq) registryCredentialID() (json.RawMessage, error) {
	if d.RegistryCredential == nil {
		return d.RegistryCredentialID, nil
	}
	id := strings.TrimSpace(d.RegistryCredential.ID)
	if id == "" {
		return d.RegistryCredentialID, nil
	}
	byID, err := decodeRegistryCredentialID(d.RegistryCredentialID)
	if err != nil {
		return nil, err
	}
	if byID != nil && *byID != id {
		return nil, fmt.Errorf("%w: serviceDetails.envSpecificDetails.registryCredential.id conflicts with registryCredentialId", core.ErrBadRequest)
	}
	return json.Marshal(id)
}

// unsupportedField names an official-CLI field that the platform cannot yet
// enforce. Rejecting it is materially safer than accepting a command whose
// requested runtime behavior is then absent.
func (r createServiceRequest) unsupportedField() string {
	if r.ServiceDetails == nil {
		return ""
	}
	return unsupportedPreviewsField(r.ServiceDetails.Previews, r.ServiceDetails.PullRequestPreviewsEnabled)
}

func (r patchServiceRequest) unsupportedField() string {
	if r.ServiceDetails == nil {
		return ""
	}
	if field := unsupportedPreviewsField(r.ServiceDetails.Previews, r.ServiceDetails.PullRequestPreviewsEnabled); field != "" {
		return field
	}
	return ""
}

// linkBuildSourcePatch serves a PATCH carrying buildSourceId (w2/m254 t005).
func (s *Service) linkBuildSourcePatch(w http.ResponseWriter, r *http.Request, raw []byte, buildSourceID string) {
	id := r.PathValue("id")
	startCommand, dryRun, err := decodeBuildSourcePatch(raw)
	if err != nil {
		core.WriteErr(w, s.refuseLinkBuildSource(r.Context(), id, err))
		return
	}
	app, err := s.LinkBuildSource(core.WithSettleDeployRow(r.Context()), id, buildSourceID, startCommand, core.DryRunRequested(r, dryRun))
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, s.restService(r.Context(), app))
}

// decodeBuildSourcePatch reads what a PATCH carrying buildSourceId may send
// with it: Render accepts no other field but
// serviceDetails.envSpecificDetails.startCommand, and bex adds dryRun.
func decodeBuildSourcePatch(raw []byte) (startCommand *string, dryRun bool, err error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, false, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	for _, key := range slices.Sorted(maps.Keys(body)) {
		value := body[key]
		switch key {
		case "buildSourceId":
		case "dryRun":
			if json.Unmarshal(value, &dryRun) != nil {
				return nil, false, fmt.Errorf("%w: dryRun must be a boolean", core.ErrBadRequest)
			}
		case "serviceDetails":
			var details map[string]json.RawMessage
			if err := json.Unmarshal(value, &details); err != nil {
				return nil, false, fmt.Errorf("%w: serviceDetails must be an object", core.ErrBadRequest)
			}
			for _, detail := range slices.Sorted(maps.Keys(details)) {
				inner := details[detail]
				var env map[string]json.RawMessage
				if detail == "envSpecificDetails" && json.Unmarshal(inner, &env) == nil {
					if cmd, ok := env["startCommand"]; ok && len(env) == 1 {
						var v string
						if json.Unmarshal(cmd, &v) == nil {
							startCommand = &v
							continue
						}
					}
				}
				return nil, false, fmt.Errorf("%w: serviceDetails.%s cannot be combined with buildSourceId (only envSpecificDetails.startCommand can)", core.ErrBadRequest, detail)
			}
		default:
			return nil, false, fmt.Errorf("%w: %s cannot be combined with buildSourceId (only serviceDetails.envSpecificDetails.startCommand can)", core.ErrBadRequest, key)
		}
	}
	return startCommand, dryRun, nil
}

// unsupportedPreviewsField names the Render serviceDetails field bex cannot
// honor, so create and patch refuse it identically rather than one silently
// dropping it. The two requests spell serviceDetails with different Go types,
// so the shared part is the field, not the struct.
func unsupportedPreviewsField(previews, pullRequestPreviewsEnabled json.RawMessage) string {
	switch {
	case len(previews) > 0 && !previewsDisabledJSON(previews, false):
		return "previews"
	case len(pullRequestPreviewsEnabled) > 0 && !previewsDisabledJSON(pullRequestPreviewsEnabled, true):
		return "pullRequestPreviewsEnabled"
	}
	return ""
}

// previewsDisabled accepts only the no-op form of Render's preview object:
// generation "off", or no generation at all, which Render reads as off (its
// API schema defaults generation to "off", and its Blueprint spec disables
// previews when the field is omitted). Render's Terraform provider sends
// `previews: {}` for every service with no previews block (w9/m472 t001).
// Extra options remain refused rather than silently enabling unsupported behavior.
func previewsDisabled(value any) bool {
	object, ok := value.(map[string]any)
	if !ok {
		return false
	}
	if generation, present := object["generation"]; present && generation != "off" {
		return false
	}
	for field := range object {
		if field != "generation" && field != "expireAfterDays" {
			return false
		}
	}
	if expiry, present := object["expireAfterDays"]; present {
		encoded, err := json.Marshal(expiry)
		if err != nil {
			return false
		}
		days, err := strconv.ParseUint(string(encoded), 10, 64)
		if err != nil || days == 0 {
			return false
		}
	}
	return true
}

func previewsDisabledJSON(raw json.RawMessage, legacy bool) bool {
	var value any
	return json.Unmarshal(raw, &value) == nil && ((legacy && value == "no") || (!legacy && previewsDisabled(value)))
}

// decodeRegistryCredentialID preserves the PATCH tri-state: omitted => nil,
// string => set/change, empty string => clear. Render's OpenAPI declares a
// string (not nullable), so null and non-string values are named bad requests.
func decodeRegistryCredentialID(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if string(raw) == "null" {
		return nil, fmt.Errorf("%w: registryCredentialId must be a string", core.ErrBadRequest)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("%w: registryCredentialId must be a string", core.ErrBadRequest)
	}
	value = strings.TrimSpace(value)
	return &value, nil
}

func oneRegistryCredentialID(first, second json.RawMessage) (*string, error) {
	a, err := decodeRegistryCredentialID(first)
	if err != nil {
		return nil, err
	}
	b, err := decodeRegistryCredentialID(second)
	if err != nil {
		return nil, err
	}
	if a != nil && b != nil && *a != *b {
		return nil, fmt.Errorf("%w: registryCredentialId is set to conflicting values", core.ErrBadRequest)
	}
	if a != nil {
		return a, nil
	}
	return b, nil
}

// effectiveImageOwnerID reconciles the two owner spellings in Render's create
// payload. The generated CLI sends image.ownerId:"" while setting the actual
// workspace in the top-level ownerId field, so blank nested ownership inherits
// the top-level/default value. A non-blank nested value is validation only: it
// must match that effective owner and never becomes a second workspace selector.
func effectiveImageOwnerID(ownerID, defaultOwnerID string, image *imageRef) (string, error) {
	ownerID = strings.TrimSpace(ownerID)
	effectiveOwnerID := ownerID
	if effectiveOwnerID == "" {
		effectiveOwnerID = strings.TrimSpace(defaultOwnerID)
	}
	if image == nil {
		return effectiveOwnerID, nil
	}
	imageOwnerID := strings.TrimSpace(image.OwnerID)
	if imageOwnerID == "" {
		return effectiveOwnerID, nil
	}
	if effectiveOwnerID == "" || effectiveOwnerID != imageOwnerID {
		return "", fmt.Errorf("%w: image.ownerId conflicts with ownerId", core.ErrBadRequest)
	}
	return effectiveOwnerID, nil
}

// ipAllowEntry is Render's components.schemas.cidrBlockAndDescription. Alias
// the shared Core entry so services, Postgres, KeyValue, GraphQL, and MCP use
// one description-preserving shape.
type ipAllowEntry = core.IPAllowListEntry

// decodeIPAllowList decodes a serviceDetails.ipAllowList RawMessage; provided
// reports whether the field carried a value (absent/null leaves it unchanged).
// A provided list is never nil: [] blocks the service (w8/m157).
func decodeIPAllowList(ctx context.Context, raw json.RawMessage) (entries []core.IPAllowListEntry, provided bool, err error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, nil
	}
	var in []ipAllowEntry
	if err := core.UnmarshalJSON(ctx, raw, &in); err != nil {
		return nil, false, fmt.Errorf("%w: ipAllowList: %v", core.ErrBadRequest, err)
	}
	return core.ProvidedAllowList(in), true, nil
}

// preferTopLevel resolves a field sent both at the top level and nested under
// serviceDetails: the top-level value wins, the nested one is the fallback.
func preferTopLevel(top, nested string) string {
	if top != "" {
		return top
	}
	return nested
}

// toCreateRequest folds the Render-nested and bex top-level fields into the
// neutral CreateRequest. serviceDetails is Render's canonical location for
// plan/numInstances/healthCheckPath; the top-level plan is a bex convenience
// fallback. type:private_service maps to the in-cluster-only flag.
func (r createServiceRequest) toCreateRequest(ctx context.Context, defaultOwnerID string) (CreateRequest, error) {
	plan, health, schedule, command, publishPath := r.Plan, "", r.Schedule, r.Command, r.PublishPath
	rootDir := r.RootDir
	subdomainPolicy := r.RenderSubdomainPolicy
	var runtime, region, buildCommand, startCommand, dockerfilePath, dockerContext string
	var startIsDockerCommand bool
	var nestedRegistryCredentialID json.RawMessage
	preDeploy := r.PreDeployCommand
	var replicas int32
	var maxShutdownDelaySeconds *int32
	var maintenanceMode *MaintenanceModeView
	var disk *ServiceDiskView
	rawRoutes, headers := r.Routes, r.Headers
	var autoscaling *SetAutoscalingRequest
	var autoscalingDisabled bool
	imagePath := ""
	if r.Image != nil {
		imagePath = r.Image.ImagePath
	}
	if r.ServiceDetails != nil {
		var err error
		if maintenanceMode, err = decodeMaintenanceMode(ctx, r.ServiceDetails.MaintenanceMode); err != nil {
			return CreateRequest{}, err
		}
		if r.ServiceDetails.Plan != "" {
			plan = r.ServiceDetails.Plan
		}
		if r.ServiceDetails.Region != nil {
			region = *r.ServiceDetails.Region
		}
		health = r.ServiceDetails.HealthCheckPath
		runtime = r.ServiceDetails.Runtime
		if runtime == "" {
			runtime = r.ServiceDetails.Env
		}
		if d := r.ServiceDetails.EnvSpecificDetails; d != nil {
			buildCommand = d.BuildCommand
			if nestedRegistryCredentialID, err = d.registryCredentialID(); err != nil {
				return CreateRequest{}, err
			}
			// Render's envSpecificDetails is docker-or-native details, read
			// the same way for every service type. startCommand stays the
			// command unless the build reads a dockerCommand: the pinned
			// CLI's cron builder sends a cron's command as startCommand on
			// every runtime (pkg/service/create.go
			// buildCronEnvSpecificDetails, w9/m165), and a prebuilt image's
			// CMD override travels as dockerCommand (w4/188). dockerContext
			// is its own spec field (repo-root-relative, independent of
			// rootDir); the pre-w8/m19 rootDir fold was a lossy approximation.
			docker := dockerDetails{runtime: runtime, builder: r.Builder, image: imagePath,
				startCommand: d.StartCommand, dockerCommand: d.DockerCommand, dockerContext: d.DockerContext}
			startCommand, _, dockerContext = docker.resolve()
			startIsDockerCommand = docker.startIsDockerCommand()
			dockerfilePath = docker.dockerfileOnly(d.DockerfilePath)
		}
		if r.ServiceDetails.BuildCommand != "" {
			buildCommand = r.ServiceDetails.BuildCommand
		}
		replicas = ptr.Deref(r.ServiceDetails.NumInstances, 0) // judged by judgeAfterEnvironment
		if r.ServiceDetails.MaxShutdownDelaySeconds.Set {
			value := r.ServiceDetails.MaxShutdownDelaySeconds.Value
			maxShutdownDelaySeconds = &value
		}
		schedule = preferTopLevel(schedule, r.ServiceDetails.Schedule)
		command = preferTopLevel(command, r.ServiceDetails.Command)
		// The official CLI encodes a cron's command as
		// envSpecificDetails.startCommand. A native runtime bakes it into its
		// image's Bash CMD; any other build runs it as the cron's command
		// (w8/m69).
		if command == "" && r.Type == appv1alpha1.TypeCronJob &&
			!nativeBuild((dockerDetails{runtime: runtime, builder: r.Builder, image: imagePath}).build()) {
			command = startCommand
		}
		publishPath = preferTopLevel(publishPath, r.ServiceDetails.PublishPath)
		preDeploy = preferTopLevel(preDeploy, r.ServiceDetails.PreDeployCommand)
		subdomainPolicy = preferTopLevel(subdomainPolicy, r.ServiceDetails.RenderSubdomainPolicy)
		if len(rawRoutes) == 0 {
			rawRoutes = r.ServiceDetails.Routes
		}
		if len(headers) == 0 {
			headers = r.ServiceDetails.Headers
		}
		if raw := r.ServiceDetails.Autoscaling; len(raw) > 0 {
			var a renderAutoscalingConfig
			if err := core.UnmarshalJSON(ctx, raw, &a); err != nil {
				return CreateRequest{}, fmt.Errorf("%w: serviceDetails.autoscaling: %v", core.ErrBadRequest, err)
			}
			req, enable, err := setAutoscalingRequestFromRender(a)
			if err != nil {
				return CreateRequest{}, fmt.Errorf("serviceDetails.autoscaling: %w", err)
			}
			if enable {
				req.fields = renderAutoscalingFields("serviceDetails.autoscaling.")
				autoscaling = &req
			}
			autoscalingDisabled = !enable
		}
		if d := r.ServiceDetails.Disk; d != nil {
			// specFromCreate runs this through the same validateCreateDisk the
			// Blueprint path uses, so eligibility, tier, replica count and the
			// mount-path denylist cannot drift between the two ways in.
			disk = d.view()
		}
	}
	routes, err := orderRESTCreateRoutes(rawRoutes)
	if err != nil {
		return CreateRequest{}, err
	}
	var imageRegistryCredentialID json.RawMessage
	if r.Image != nil {
		imageRegistryCredentialID = r.Image.RegistryCredentialID
	}
	registryCredentialID, err := oneRegistryCredentialID(imageRegistryCredentialID, nestedRegistryCredentialID)
	if err != nil {
		return CreateRequest{}, err
	}
	ownerID, err := effectiveImageOwnerID(r.OwnerID, defaultOwnerID, r.Image)
	if err != nil {
		return CreateRequest{}, err
	}
	env, err := toEnvVars(r.EnvVars)
	if err != nil {
		return CreateRequest{}, err
	}
	secretFiles := toSecretFiles(r.SecretFiles)
	var ipAllowList []core.IPAllowListEntry
	if r.ServiceDetails != nil {
		var err error
		if ipAllowList, _, err = decodeIPAllowList(ctx, r.ServiceDetails.IPAllowList); err != nil {
			return CreateRequest{}, err
		}
	}
	// Auto-Deploy: autoDeployTrigger (off|commit|checksPass) or the legacy
	// autoDeploy enum, never both (w8/347); refused before Create, so a dryRun
	// refuses it too.
	autoDeploy, checksPass, err := parseAutoDeploy(r.AutoDeploy, r.AutoDeployTrigger)
	if err != nil {
		return CreateRequest{}, err
	}
	// Render's staticSiteDetailsPOST.publishPath "Defaults to \"public\"": the
	// wire boundary fills it so a bare `services create --type static_site`
	// works; bex's own surfaces (Blueprint, GraphQL) keep requiring it.
	if r.Type == appv1alpha1.TypeStaticSite && strings.TrimSpace(publishPath) == "" {
		publishPath = "public"
	}
	var buildSourceID string
	if r.ServiceDetails != nil && r.ServiceDetails.BuildSourceID != nil {
		buildSourceID = *r.ServiceDetails.BuildSourceID
	}
	return CreateRequest{
		BuildSourceID:           buildSourceID,
		OwnerID:                 ownerID,
		EnvironmentID:           r.EnvironmentID,
		Region:                  region,
		Name:                    r.Name,
		Type:                    r.Type,
		Schedule:                schedule,
		Command:                 command,
		Repo:                    withRepoScheme(ptr.Deref(r.Repo, "")),
		Image:                   imagePath,
		RegistryCredentialID:    registryCredentialID,
		Branch:                  r.Branch,
		Builder:                 r.Builder,
		Runtime:                 runtime,
		BuildCommand:            buildCommand,
		StartCommand:            startCommand,
		RootDir:                 rootDir,
		BuildFilter:             r.BuildFilter,
		MaintenanceMode:         maintenanceMode,
		DockerfilePath:          dockerfilePath,
		DockerContext:           dockerContext,
		Replicas:                replicas,
		Plan:                    plan,
		HealthCheckPath:         health,
		MaxShutdownDelaySeconds: maxShutdownDelaySeconds,
		Env:                     env,
		SecretFiles:             secretFiles,
		Hosts:                   r.Domains,
		AutoDeploy:              autoDeploy,
		AutoDeployChecksPass:    checksPass,
		NotifyOnFail:            r.NotifyOnFail,
		SubdomainPolicy:         subdomainPolicy,
		PreDeployCommand:        preDeploy,
		Disk:                    disk,
		PublishPath:             publishPath,
		Routes:                  routes,
		Headers:                 headers,
		Autoscaling:             autoscaling,
		autoscalingDisabled:     autoscalingDisabled,
		IPAllowList:             ipAllowList,
		DryRun:                  r.DryRun,
		startIsDockerCommand:    startIsDockerCommand,
	}, nil
}

// parseYesNo maps Render's autoDeploy enum ("yes"/"no", or the bool-ish
// "true"/"false") to a tri-state *bool; "" => nil (use the platform default).
func parseYesNo(s string) *bool {
	switch s {
	case "yes", "true":
		t := true
		return &t
	case "no", "false":
		f := false
		return &f
	default:
		return nil
	}
}

var errInvalidAutoDeployTrigger = fmt.Errorf("%w: autoDeployTrigger must be %q, %q or %q", core.ErrBadRequest, "off", "commit", checksPassTrigger)

// parseTrigger maps Render's autoDeployTrigger enum to whether a push
// deploys (autoDeploy) and whether it first waits for CI checks (checksPass,
// w1/m181). "" => both nil (not provided); any other value is a bad request.
func parseTrigger(s string) (autoDeploy, checksPass *bool, err error) {
	on, off := true, false
	switch s {
	case "":
		return nil, nil, nil
	case "commit":
		return &on, &off, nil
	case "off":
		return &off, &off, nil
	case checksPassTrigger:
		return &on, &on, nil
	default:
		return nil, nil, errInvalidAutoDeployTrigger
	}
}

// errAutoDeployBoth refuses a request that carries both Auto-Deploy fields.
// Render's API does: "You can't set both `autoDeploy` and `autoDeployTrigger`
// in the same request." (pinned OpenAPI components.schemas.autoDeploy, w8/347).
// REST, GraphQL createService and MCP update_service share it. A Blueprint
// keeps Render's Blueprint rule instead, where autoDeployTrigger takes
// precedence (manifestStartAndAutoDeploy).
var errAutoDeployBoth = fmt.Errorf("%w: you can't set both autoDeploy and autoDeployTrigger in the same request; use autoDeployTrigger", core.ErrBadRequest)

// parseAutoDeploy resolves Render's two Auto-Deploy fields into one tri-state
// *bool, validating whichever one is sent; both at once is errAutoDeployBoth.
//
// The legacy enum knows no checks gate, so it leaves the gate as it is
// (checksPass nil) on every surface; only autoDeployTrigger sets it.
func parseAutoDeploy(autoDeploy, trigger string) (enabled, checksPass *bool, err error) {
	if autoDeploy != "" && trigger != "" {
		return nil, nil, errAutoDeployBoth
	}
	if trigger != "" {
		return parseTrigger(trigger)
	}
	legacy := parseYesNo(autoDeploy)
	if legacy == nil && autoDeploy != "" {
		return nil, nil, fmt.Errorf("%w: autoDeploy must be yes or no", core.ErrBadRequest)
	}
	return legacy, nil, nil
}

// parseAutoDeployBool is parseAutoDeploy for the surfaces whose legacy
// autoDeploy is a boolean (GraphQL createService, MCP update_service): nil
// legacy and nil trigger are absent; an explicit empty trigger ("") is present
// and refused as invalid (or errAutoDeployBoth when paired with legacy).
func parseAutoDeployBool(legacy *bool, trigger *string) (enabled, checksPass *bool, err error) {
	if legacy != nil && trigger != nil {
		return nil, nil, errAutoDeployBoth
	}
	if trigger != nil {
		if *trigger == "" {
			return nil, nil, errInvalidAutoDeployTrigger
		}
		return parseTrigger(*trigger)
	}
	return legacy, nil, nil
}

// servicesBase is Render's canonical /v1/services route prefix, shared by the
// registrars that mount /v1/services/{id}/… subresources.
const servicesBase = "/v1/services"

// RegisterREST mounts the App-lifecycle routes — Render-public-API compatible.
// Paths, the {service, cursor} list envelope, the string suspended enum, and the
// verb status codes and empty bodies (suspend/resume 202, restart 200, scale
// 202) all match Render's OpenAPI spec. Served at Render's canonical
// /v1/services route;
// it holds no logic beyond routing + Render serialization. Each registrar
// mounts one route family into the same shared mux — the internal/api layer
// requires one root — in the same family order the routes were registered in
// before the split.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	s.registerCronRunRoutes(mux)
	s.registerBlueprintRoutes(mux)
	s.registerBuildSourceRoutes(mux)
	s.registerNotificationOverrideRoutes(mux)
	s.registerServiceRoutes(mux)
	s.registerDomainRoutes(mux)
	s.registerDiskRoutes(mux)
	s.registerDiskSnapshotRoutes(mux)
}

// registerServiceRoutes mounts the /v1/services core: list · create · get ·
// patch · delete · the lifecycle verbs (suspend/resume/restart) · scale ·
// instances · outbound IPs · shell tickets.
func (s *Service) registerServiceRoutes(mux *http.ServeMux) {
	list := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		environmentIDs := core.QueryList(q, "environmentId")
		for i := range environmentIDs {
			environmentIDs[i] = ids.EnvironmentPublicID(environmentIDs[i])
		}
		// An owner the caller cannot find lists no row (read live 2026-12-25,
		// w6/421), as an environment it cannot find does.
		owners := core.EnvironmentOwners(r.Context(), core.ListedValues(q, "ownerId"), environmentIDs, s.EnvironmentWorkspace)
		apps, err := core.ListForCaller(r.Context(), s.Base, core.OwnersSkipped, owners, s.List)
		if err != nil {
			return nil, err
		}
		// name filters by exact name, OR'd across repeated ?name= values (Render's
		// documented "Filter by name" — the official CLI resolves a bare
		// name/id argument to a service id by calling this with ?name=, and
		// requires it to narrow to exactly one match). The name is the one each
		// service is shown as, Render's service.name: a renamed service's
		// creation name no longer finds it (w8/367), so a newcomer shown under
		// that name is the one match. environmentId and Render's serviceType
		// enum (type=, w2/m52) OR the same way, a type Render does not know
		// dropped (resourcemeta.ServiceListTypeFilter, w6/401). A blank piece of
		// name, ownerId or environmentId is a value no service holds, so one
		// sent with blank pieces alone lists none (read live 2026-12-25, w6/414).
		names := core.QueryList(q, "name")
		none := core.QueryListNamesNothing(q, "name") || core.QueryListNamesNothing(q, "ownerId") ||
			core.QueryListNamesNothing(q, "environmentId")
		keepType := resourcemeta.ServiceListTypeFilter(core.ListedValues(q, "type"))
		// Render ORs repeated suspension, runtime (deprecated env alias), and
		// region values. Region is compared literally with platform metadata.
		suspended := core.QueryList(q, "suspended")
		runtimes := core.QueryList(q, "env")
		regions := core.QueryList(q, "region")
		// Time-window filters (w2/m52): Render's createdBefore/createdAfter and
		// updatedBefore/updatedAfter RFC3339 params.
		created, err := core.QueryTimeWindow(q, "createdBefore", "createdAfter")
		if err != nil {
			return nil, err
		}
		updated, err := core.QueryTimeWindow(q, "updatedBefore", "updatedAfter")
		if err != nil {
			return nil, err
		}
		// A region, env or suspended value outside Render's, after the time
		// filters, in Render's words; the request gate has answered it before
		// the limit and the cursor (resourcemeta.ServiceListFilterError, w6/401).
		if err := resourcemeta.ServiceListFilterError(r.URL.RawQuery); err != nil {
			return nil, err
		}
		apps = core.Filter(apps, func(a AppView) bool {
			return !none && (len(names) == 0 || slices.Contains(names, renderServiceName(a))) &&
				(len(environmentIDs) == 0 || slices.Contains(environmentIDs, a.EnvironmentID)) &&
				keepType(effectiveType(a.Type)) &&
				(len(suspended) == 0 || slices.Contains(suspended, core.SuspendedEnum(a.Suspended))) &&
				(len(runtimes) == 0 || effectiveType(a.Type) != "static_site" && slices.Contains(runtimes, a.Runtime)) &&
				(len(regions) == 0 || slices.Contains(regions, a.Region)) &&
				created.Contains(a.CreatedAt) && updated.Contains(a.UpdatedAt)
		})
		// Render's cursor pagination (docs/render-artifacts/owners-api.md): a
		// service's cursor is its name; `cursor`/`limit` page the result, and
		// a zero limit is no service, as Render's /services answers it
		// (w6/m1164).
		after, limit := core.ZeroEmpty.PageParams(q)
		cursorOf := func(a AppView) string { return a.Name }
		if len(owners) > 1 {
			// Names are unique within a workspace, not across them, so a name
			// cursor could resume after the wrong one of two equal names. A
			// multi-workspace list pages by id in id order instead; Render's
			// cursors are opaque, and single-workspace paging is unchanged.
			cursorOf = func(a AppView) string { return a.ID }
			apps = core.StablePage(apps, after, limit, true, cursorOf)
		} else {
			apps = core.Page(apps, after, limit, cursorOf)
		}
		return s.restServiceList(r.Context(), apps, cursorOf), nil // [{service, cursor}, ...]
	})
	listInstances := core.HandleByID(s.ListInstances)
	// shellTicket mints a Browser Web Shell exec ticket (docs/ADR035-ssh.md
	// § Browser Web Shell). bex extension over Render's REST — the dashboard
	// terminal opens the gateway WebSocket with it. Optional ?instance=<id>
	// pins one Ready replica; omitted selects a random one, matching SSH.
	// Sent blank, it is refused after the verb's authorization checks, as
	// GraphQL's instanceId is: read as left out, it opened the shell in any
	// running instance instead of the one the caller meant (w7/114).
	shellTicket := core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return s.CreateShellSession(r.Context(), r.PathValue("id"), q.Get("instance"), core.BlankArgument(core.QueryArg(q, "instance"),
			"instance must name an instance of the service; leave it out to open the shell in any running one"))
	})
	// scale handles POST /v1/services/{id}/scale — sets the running instance
	// count (numInstances); out-of-range is core.ErrBadRequest => 400. Render's
	// pinned spec answers "202 Service scaled successfully" with no content, so
	// success carries no body (w4/738); errors keep their JSON shapes.
	scale := core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
		req, err := core.DecodeBody[scaleRequest](r)
		if err != nil {
			return err
		}
		_, err = s.Scale(r.Context(), r.PathValue("id"), req.NumInstances)
		return err
	})

	// deleteSvc handles DELETE /v1/services/{id} — remove the service and let the
	// operator's ownerRefs cascade its derived resources. Render returns 204 No
	// Content with an empty body; unknown id => core.ErrNotFound => 404.
	// ?confirm=<phrase> arms the delete when the service is a member of a
	// protectedStatus=protected Environment (w6/m19, ProtectedConfirmation);
	// ignored (harmless) otherwise.
	deleteSvc := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
		return s.Delete(ctx, r.PathValue("id"))
	})

	mux.HandleFunc("GET "+servicesBase, list)
	mux.HandleFunc("POST "+servicesBase, s.createService) // Render: create => 201
	mux.HandleFunc("GET "+servicesBase+"/{id}", s.getService)
	// Render's official CLI uses /services.
	mux.HandleFunc("GET "+servicesBase+"/{id}/instances", listInstances)
	// Render's retrieve-service-outbound-ips (w2/023): the shared tenant
	// pool's current node ExternalIPs — see Service.OutboundIPs.
	mux.HandleFunc("GET "+servicesBase+"/{id}/outbound-ips", core.HandleByID(s.OutboundIPs))
	mux.HandleFunc("POST "+servicesBase+"/{id}/shell-ticket", shellTicket)
	mux.HandleFunc("PATCH "+servicesBase+"/{id}", s.patchService)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}", deleteSvc) // Render: delete => 204
	mux.HandleFunc("POST "+servicesBase+"/{id}/suspend", s.restSuspend)
	// Render: resume => 202, or 400 unless a user is one of its suspenders
	// (Resume under Render's API rules, w5/m776).
	mux.HandleFunc("POST "+servicesBase+"/{id}/resume", core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
		ctx, _ := withAPIRules(confirmed(r))
		ctx = core.WithSettleDeployRow(ctx)
		_, err := s.Resume(ctx, r.PathValue("id"))
		return err
	}))
	mux.HandleFunc("POST "+servicesBase+"/{id}/restart", s.restVerb(http.StatusOK, s.Restart)) // Render: restart => 200
	mux.HandleFunc("POST "+servicesBase+"/{id}/scale", scale)                                  // Render: scale => 202
	// Render's purge-cache: 200, no body (202 until its 2026-12-14 document,
	// round 14, w2/m1156).
	mux.HandleFunc("POST "+servicesBase+"/{id}/cache/purge", core.HandleNoBody(http.StatusOK, func(r *http.Request) error {
		_, err := s.PurgeCache(r.Context(), r.PathValue("id"))
		return err
	}))
}

// restVerb maps a Service lifecycle action (restart) to a handler with
// Render's status code and empty response body (w4/756; errors keep their JSON
// shapes).
func (s *Service) restVerb(status int, fn func(context.Context, string) (AppView, error)) http.HandlerFunc {
	return core.HandleNoBody(status, func(r *http.Request) error {
		ctx := confirmed(r)
		_, err := fn(ctx, r.PathValue("id"))
		return err
	})
}

// confirmed is r's context carrying its ?confirm=<phrase> (core.WithConfirm)
// for the lifecycle verbs: a no-op for most, it arms the protected-environment
// guard on suspend and resume (w6/m19, ProtectedConfirmation).
func confirmed(r *http.Request) context.Context {
	return core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
}

// restSuspend serves POST /v1/services/{id}/suspend with Render's codes and
// an empty body (w4/756): 202 once it adds the user's suspension, 200 when a
// user already held it and nothing was done (Suspend under Render's API rules,
// #291, w5/m776).
func (s *Service) restSuspend(w http.ResponseWriter, r *http.Request) {
	ctx, changed := withAPIRules(confirmed(r))
	ctx = core.WithSettleDeployRow(ctx)
	if _, err := s.Suspend(ctx, r.PathValue("id")); err != nil {
		core.WriteErr(w, err)
		return
	}
	if changed() {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// getService serves GET /v1/services/{id}.
func (s *Service) getService(w http.ResponseWriter, r *http.Request) {
	app, err := s.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, s.restService(r.Context(), app))
}

// patchFields is the PATCH /v1/services/{id} body coalesced to one value per
// setting by resolveFields, so the ServicePatch fill (toServicePatch) reads a
// single source of truth per field.
type patchFields struct {
	plan                                                                   *string
	idleTTL                                                                *int32
	maxShutdownDelay                                                       optionalInt32
	publishPath, buildCommand, startCommand, dockerfilePath, dockerContext *string
	healthCheckPath, preDeployCommand, schedule                            *string
	renderSubdomainPolicy                                                  *string
	displayName                                                            *string
	cacheProfile                                                           *string
	runtime                                                                *string
	image, imageOwnerID                                                    *string
	registryCredentialID                                                   *string
	ipAllowList                                                            *[]core.IPAllowListEntry // nil = not provided (leave unchanged); non-nil = replace
	autoDeploy                                                             *bool
	autoDeployChecksPass                                                   *bool
	port                                                                   *int32
	// startCommandKey is the envSpecificDetails key startCommand arrived
	// under (ServicePatch.StartCommandKey).
	startCommandKey string
	// displayNameKey is "name" when displayName arrived as Render's name
	// (ServicePatch.DisplayNameKey).
	displayNameKey string
}

// resolveFields decodes and coalesces the wire fields into patchFields.
// Fields with both a top-level and a nested serviceDetails spelling
// coalesce to one apply; the nested spelling wins when a body carries
// both.
func (req patchServiceRequest) resolveFields(ctx context.Context) (patchFields, error) {
	f := patchFields{
		healthCheckPath:       req.HealthCheckPath,
		preDeployCommand:      req.PreDeployCommand,
		schedule:              req.Schedule.ptr(),
		renderSubdomainPolicy: req.RenderSubdomainPolicy.ptr(),
		displayName:           req.DisplayName,
		port:                  req.Port,
		idleTTL:               req.IdleTTLSeconds.ptr(),
	}
	var nestedRegistryCredentialID json.RawMessage
	if req.ServiceDetails != nil {
		if req.ServiceDetails.Plan.Set {
			f.plan = &req.ServiceDetails.Plan.Value
		}
		if req.ServiceDetails.IdleTTLSeconds.Set {
			f.idleTTL = req.ServiceDetails.IdleTTLSeconds.ptr()
		}
		f.maxShutdownDelay = req.ServiceDetails.MaxShutdownDelaySeconds
		if req.ServiceDetails.HealthCheckPath.Set {
			f.healthCheckPath = &req.ServiceDetails.HealthCheckPath.Value
		}
		if req.ServiceDetails.PreDeployCommand.Set {
			f.preDeployCommand = &req.ServiceDetails.PreDeployCommand.Value
		}
		if req.ServiceDetails.Schedule.Set {
			f.schedule = req.ServiceDetails.Schedule.ptr()
		}
		if req.ServiceDetails.RenderSubdomainPolicy.Set {
			f.renderSubdomainPolicy = req.ServiceDetails.RenderSubdomainPolicy.ptr()
		}
		if req.ServiceDetails.Port.Set {
			f.port = &req.ServiceDetails.Port.Value
		}
		if c := req.ServiceDetails.Cache; c != nil {
			f.cacheProfile = &c.Profile
		}
		f.runtime = req.ServiceDetails.Runtime.ptr()
		f.publishPath = req.ServiceDetails.PublishPath.ptr()
		f.buildCommand = req.ServiceDetails.BuildCommand.ptr()
		// An explicit null is refused, as setServiceIpAllowList and
		// update_service refuse it: [] is how a caller blocks every request.
		if string(req.ServiceDetails.IPAllowList) == "null" {
			return patchFields{}, fmt.Errorf("%w: serviceDetails.ipAllowList must be an array", core.ErrBadRequest)
		}
		allowList, provided, err := decodeIPAllowList(ctx, req.ServiceDetails.IPAllowList)
		if err != nil {
			return patchFields{}, err
		}
		if provided {
			f.ipAllowList = &allowList
		}
		if len(req.ServiceDetails.EnvSpecific) > 0 && string(req.ServiceDetails.EnvSpecific) != "null" {
			var envSpecific struct {
				BuildCommand         *string         `json:"buildCommand"`
				StartCommand         *string         `json:"startCommand"`
				DockerCommand        *string         `json:"dockerCommand"`
				DockerfilePath       *string         `json:"dockerfilePath"`
				DockerContext        *string         `json:"dockerContext"`
				RegistryCredentialID json.RawMessage `json:"registryCredentialId"`
			}
			if err := core.UnmarshalJSON(ctx, req.ServiceDetails.EnvSpecific, &envSpecific); err != nil {
				// Name the offending field (unknown key like the GET-emitted
				// preDeployCommand, or a wrong-typed value) exactly as the
				// top-level strict decoder does, instead of a bare sentinel
				// (w4/369). preDeployCommand stays unwritable here — the
				// write channel is serviceDetails.preDeployCommand.
				return patchFields{}, fmt.Errorf("%w: %s", core.ErrBadRequest, err.Error())
			}
			if envSpecific.BuildCommand != nil {
				// Two spellings of one setting must agree: keeping either
				// would drop the caller's other value (w33/026).
				if f.buildCommand != nil && commandText(*f.buildCommand) != commandText(*envSpecific.BuildCommand) {
					return patchFields{}, fmt.Errorf("%w: serviceDetails.buildCommand conflicts with serviceDetails.envSpecificDetails.buildCommand", core.ErrBadRequest)
				}
				f.buildCommand = envSpecific.BuildCommand
			}
			// Render's envSpecificDetailsPATCH is a oneOf: dockerCommand is
			// dockerDetailsPATCH's, startCommand nativeEnvironmentDetailsPATCH's.
			// Keep which one arrived, so the commands row can refuse the one
			// the service's build does not read (w33/026).
			switch {
			case envSpecific.StartCommand != nil && envSpecific.DockerCommand != nil:
				return patchFields{}, errBothCommands(startCommandKeyDocker, startCommandKeyNative)
			case envSpecific.DockerCommand != nil:
				f.startCommand, f.startCommandKey = envSpecific.DockerCommand, startCommandKeyDocker
			case envSpecific.StartCommand != nil:
				f.startCommand, f.startCommandKey = envSpecific.StartCommand, startCommandKeyNative
			}
			f.dockerfilePath = envSpecific.DockerfilePath
			f.dockerContext = envSpecific.DockerContext
			nestedRegistryCredentialID = envSpecific.RegistryCredentialID
		}
	}
	var imageRegistryCredentialID json.RawMessage
	if req.Image != nil {
		imageRegistryCredentialID = req.Image.RegistryCredentialID
		f.image = &req.Image.ImagePath
		f.imageOwnerID = &req.Image.OwnerID
	}
	registryCredentialID, registryErr := oneRegistryCredentialID(imageRegistryCredentialID, nestedRegistryCredentialID)
	if registryErr != nil {
		return patchFields{}, registryErr
	}
	f.registryCredentialID = registryCredentialID
	// Auto-Deploy: autoDeployTrigger (off|commit|checksPass) or the legacy
	// autoDeploy enum, never both (w8/347); refused before any op runs, so
	// the service keeps what it held.
	autoDeploy, checksPass, autoDeployErr := parseAutoDeploy(ptr.Deref(req.AutoDeploy, ""), req.AutoDeployTrigger)
	if autoDeployErr != nil {
		return patchFields{}, autoDeployErr
	}
	f.autoDeploy, f.autoDeployChecksPass = autoDeploy, checksPass
	if req.Name != nil {
		f.displayName, f.displayNameKey = req.Name, "name"
	}
	return f, nil
}

// patchService handles PATCH /v1/services/{id} — a plan change (serviceDetails.plan),
// an idle-timeout change (serviceDetails.idleTTLSeconds), and/or a root
// directory change (rootDir); an unknown plan or a new rootDir on an
// image-backed App is core.ErrBadRequest => 400.
// Pass `dryRun: true` in the body or `?dryRun=true` to run the whole patch's
// checks without writing; returns 200 with the resolved spec (w2/m29, w5/m116).
func (s *Service) patchService(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var req patchServiceRequest
	if err := core.DecodeJSON(r, &req); err != nil {
		core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
		return
	}
	if req.BuildSourceID != nil {
		s.linkBuildSourcePatch(w, r, raw, *req.BuildSourceID)
		return
	}
	id, dryRun := r.PathValue("id"), core.DryRunRequested(r, req.DryRun)
	if err := s.judgePatchInRendersOrder(r.Context(), id, dryRun, req); err != nil {
		core.WriteErr(w, err)
		return
	}
	patch, err := req.servicePatch(r.Context())
	if err != nil {
		core.WriteErr(w, s.refuseServicePatch(r.Context(), id, dryRun, err))
		return
	}
	// One ordered op table for both patch surfaces (ApplyServicePatch,
	// settings.go, w1/m78); this handler only maps the wire body onto the
	// neutral ServicePatch. A body with no supported field runs no ops and
	// reflects current state — the read-only no-op, as before.
	// ?confirm=<phrase> rides the context for the patch ops a protected
	// environment guards — source repointing, the build/run commands, and
	// enabling maintenance mode (w4/m126) — the same query parameter the
	// delete and suspend routes already take, and a harmless no-op for the
	// rest of the table. A dry-run is the same patch stopped before its first
	// write (w5/m116), so it meets the same guards.
	ctx := core.WithSettleDeployRow(core.WithConfirm(r.Context(), r.URL.Query().Get("confirm")))
	apply := s.ApplyServicePatch
	if dryRun {
		apply = s.ApplyServicePatchDryRun
	}
	app, err := apply(ctx, id, patch)
	if err != nil {
		core.WriteErr(w, resourcemeta.RESTNameInUse(restRepoRefusal(err, req.repo())))
		return
	}
	core.WriteJSON(w, http.StatusOK, s.restService(r.Context(), app))
}

// repo is the repository the body names, nil for none: one of a host of
// repoHosts sent without a scheme is its https URL, as on a create.
func (req patchServiceRequest) repo() *string {
	if req.Repo == nil {
		return nil
	}
	return ptr.To(withRepoScheme(strings.TrimSpace(*req.Repo)))
}

// judgePatchInRendersOrder judges the fields Render's service update refuses
// first, in its order (read live 2026-12-29, w7/126) and in the create's words:
// a plan it does not know, a repo the create does not take
// (createSource.repoIsRefused), then autoDeploy, all before the name and the
// branch. Render's own words for autoDeploy are unread on an update (w7/129).
//
// The repo a read of the service answers is no change, so one built from
// another host can still be edited (w7/125). An empty plan, a static site's
// plan and a repo beside an image keep bex's refusals. A repository that is not
// there is known only once the patch looks it up (restRepoRefusal).
func (s *Service) judgePatchInRendersOrder(ctx context.Context, id string, dryRun bool, req patchServiceRequest) error {
	var plan string
	if req.ServiceDetails != nil {
		plan = req.ServiceDetails.Plan.Value
	}
	_, planErr := normalizeTierOrPlan(plan)
	repo := req.repo()
	badRepo := req.Image == nil && (createSource{repo: repo}).repoIsRefused()
	badAutoDeploy := req.AutoDeploy != nil && !takesAutoDeploy(*req.AutoDeploy)
	if planErr == nil && !badRepo && !badAutoDeploy {
		return nil
	}
	a, err := s.authorizeRefusedPatch(ctx, id, dryRun)
	if err != nil {
		return err
	}
	switch {
	case planErr != nil && a.Spec.Type == appv1alpha1.TypeStaticSite:
		return errStaticSitePlanNotApplicable
	case planErr != nil:
		return resourcemeta.ServiceCreatePlanError(plan, takesPaidPlan)
	case badRepo && (*repo == "" || *repo != store.RedactRepoURL(a.Spec.Repo)):
		return resourcemeta.ServiceCreateRepoInvalid(*repo)
	case badAutoDeploy:
		return resourcemeta.ServiceCreateAutoDeployError(*req.AutoDeploy)
	}
	return nil
}

// restRepoRefusal is err with the refusal of a repository bex looked up and
// could not read in the words Render's service update gives one that does not
// exist (read live 2026-12-29, w7/126), any other err as it is. GitHub answers
// a missing repository and a private one alike, so a GitHub repository's
// refusal goes on to say how to grant one, as Render's MCP server adds to this
// sentence.
func restRepoRefusal(err error, repo *string) error {
	notGranted := errors.Is(err, github.ErrRepoNotGranted)
	if repo == nil || !notGranted && !errors.Is(err, github.ErrNotPublicGit) {
		return err
	}
	refusal := resourcemeta.ServiceCreateRepoInvalid(*repo)
	if !notGranted {
		return refusal
	}
	return core.BadRequestSentence(refusal.Error() + " " + privateRepoHint + " Connect the repository's owner under the workspace's GitHub connection and grant the bex GitHub app access to it.")
}

// servicePatch is the body's whole wire-to-ServicePatch step: its refusals,
// then toServicePatch.
func (req patchServiceRequest) servicePatch(ctx context.Context) (ServicePatch, error) {
	if field := req.unsupportedField(); field != "" {
		return ServicePatch{}, fmt.Errorf("%w: services %s is not supported by this platform", core.ErrBadRequest, field)
	}
	f, err := req.resolveFields(ctx)
	if err != nil {
		return ServicePatch{}, err
	}
	var maintenanceMode *MaintenanceModeView
	if req.ServiceDetails != nil {
		if maintenanceMode, err = decodeMaintenanceMode(ctx, req.ServiceDetails.MaintenanceMode); err != nil {
			return ServicePatch{}, err
		}
	}
	return req.toServicePatch(f, maintenanceMode), nil
}

// toServicePatch maps the coalesced REST fields onto the neutral ServicePatch
// consumed by ApplyServicePatch — the REST-specific half of PATCH
// /v1/services/{id} after decoding: which wire spelling feeds which field.
//
// The three documented routing divergences (w1/073) are expressed here
// rather than resolved:
//   - Repo/Image/ImageOwnerID are REST-only — filled here, never by
//     update_service's fill (mcp.go applyServicePatch).
//   - NotificationsToSend, PreviewNotificationsEnabled and Autoscaling are
//     MCP-only — Render's PATCH body has no spelling for them, so they stay
//     nil here.
//
// MaintenanceBeforeFreeDowngrade is armed here AND in applyServicePatch.
func (req patchServiceRequest) toServicePatch(f patchFields, maintenanceMode *MaintenanceModeView) ServicePatch {
	p := ServicePatch{
		DisplayName:    f.displayName,
		DisplayNameKey: f.displayNameKey,
		// REST-only (divergence): Render's PATCH source object. MCP's
		// update_service carries branch/registryCredentialId but has no
		// repo/image/imageOwnerId argument.
		Repo:                 req.repo(),
		Image:                f.image,
		ImageOwnerID:         f.imageOwnerID,
		Branch:               req.Branch,
		RegistryCredentialID: f.registryCredentialID,
		MaintenanceMode:      maintenanceMode,
		// Arm the maintenance-before-plan-on-free-downgrade reorder. The
		// condition itself lives in the core table; MCP's fill sets the
		// same flag (w1/073) so both surfaces apply maintenance first.
		MaintenanceBeforeFreeDowngrade: true,
		PreDeployBeforeFreeDowngrade:   true,
		IdleTTLSeconds:                 f.idleTTL,
		RootDir:                        req.RootDir,
		BuildFilter:                    req.BuildFilter,
		AutoDeploy:                     f.autoDeploy,
		AutoDeployChecksPass:           f.autoDeployChecksPass,
		Schedule:                       f.schedule,
		Command:                        req.Command,
		HealthCheckPath:                f.healthCheckPath,
		PreDeployCommand:               f.preDeployCommand,
		PublishPath:                    f.publishPath,
		BuildCommand:                   f.buildCommand,
		StartCommand:                   f.startCommand,
		StartCommandKey:                f.startCommandKey,
		DockerfilePath:                 f.dockerfilePath,
		DockerContext:                  f.dockerContext,
		Port:                           f.port,
		NotifyOnFail:                   req.NotifyOnFail.ptr(),
		RenderSubdomainPolicy:          f.renderSubdomainPolicy,
		IPAllowList:                    f.ipAllowList,
		CacheProfile:                   f.cacheProfile,
		CacheProfileKey:                "cache.profile",
		Runtime:                        f.runtime,
		// MCP-only (divergence): NotificationsToSend,
		// PreviewNotificationsEnabled and Autoscaling stay nil — Render's
		// PATCH body has no spelling for them; only update_service fills them
		// (mcp.go applyServicePatch).
	}
	p.Plan = f.plan
	if f.maxShutdownDelay.Set {
		p.MaxShutdownDelaySeconds = &f.maxShutdownDelay.Value
	}
	return p
}

// createService handles POST /v1/services — create-or-update a service from a
// Render-shaped body; deploy-from-chat rides this with a repo (no bespoke
// deploy endpoint). Render returns 201 Created on success. `ownerId` names the
// workspace to create in (w6/m14) — carried on CreateRequest, membership-checked
// by the verb: a non-member gets 403, not a service in the wrong workspace.
// Pass `dryRun: true` in the body or `?dryRun=true` in the query to preview
// the resolved spec without any writes; response is 200 (not 201) (w2/m29).
func (s *Service) createService(w http.ResponseWriter, r *http.Request) {
	req, err := s.decodeCreateService(r)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	req.unnamedFileAfterWrite = true
	app, err := s.Create(r.Context(), req)
	if err != nil {
		err = cmp.Or(renderNameInUse(err), err)
		core.WriteErr(w, core.RESTEnvironmentNotFound(err, req.EnvironmentID))
		return
	}
	if req.DryRun {
		core.WriteJSON(w, http.StatusOK, s.restService(r.Context(), app)) // dry-run: 200 (nothing created)
		return
	}
	// Render: create => 201, body wraps the service under serviceAndDeploy.
	core.WriteJSON(w, http.StatusCreated, serviceAndDeploy{Service: s.restService(r.Context(), app), DeployID: app.LatestDeployID})
}

// decodeCreateService is POST /v1/services' whole wire-to-request step: the
// body's refusals, then toCreateRequest (TestCreateWireFieldsReachTheRequest
// drives it).
func (s *Service) decodeCreateService(r *http.Request) (CreateRequest, error) {
	var req createServiceRequest
	if err := core.DecodeJSON(r, &req); err != nil {
		var mistyped *core.JSONTypeError
		if errors.As(err, &mistyped) {
			return CreateRequest{}, resourcemeta.InvalidJSON()
		}
		return CreateRequest{}, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	// Authorize before judging any field below: an unauthorized caller
	// reads the authz refusal, not the body's 400. The head changes no
	// behavior for an authorized caller (Create re-runs it on the
	// resolved request). A workspace the caller cannot reach is Render's
	// owner refusal, which reads the same for one that does not exist.
	ctx, err := s.authorizeCreate(r.Context(), req.OwnerID, req.Type, createKeyGrantNeeds{
		envOrSecrets: len(req.EnvVars) > 0 || len(req.SecretFiles) > 0,
		buildSource:  req.buildSourceID() != "",
		environment:  strings.TrimSpace(req.EnvironmentID) != "",
	})
	if err != nil {
		if errors.Is(s.ValidateNamedWorkspace(ctx), core.ErrForbidden) {
			return CreateRequest{}, resourcemeta.ServiceCreateOwnerError(req.OwnerID)
		}
		return CreateRequest{}, err
	}
	if err := req.judgeInRendersOrder(); err != nil {
		return CreateRequest{}, err
	}
	if field := req.unsupportedField(); field != "" {
		return CreateRequest{}, fmt.Errorf("%w: services %s is not supported by this platform", core.ErrBadRequest, field)
	}
	if err := checkCreatePort(req.Port); err != nil {
		return CreateRequest{}, err
	}
	if req.ServiceDetails != nil {
		// Every read of a service with no port of its own carries the default
		// under serviceDetails, so a read sent back as a create may name it.
		if port := req.ServiceDetails.Port; port != appv1alpha1.DefaultPort {
			if err := checkCreatePort(port); err != nil {
				return CreateRequest{}, err
			}
		}
		if err := internalRoutingRefusal(req.ServiceDetails.InternalRouting); err != nil {
			return CreateRequest{}, err
		}
	}
	req.DryRun = core.DryRunRequested(r, req.DryRun)
	defaultOwnerID, _ := s.Tenant(r.Context())
	created, err := req.toCreateRequest(r.Context(), defaultOwnerID)
	if err != nil {
		return CreateRequest{}, err
	}
	if err := s.judgeAfterEnvironment(ctx, req); err != nil {
		return CreateRequest{}, err
	}
	return created, nil
}

// judgeInRendersOrder judges the fields Render's service create refuses
// first, in its order and words (read live 2026-12-25, w6/400 and w6/m1169):
// the plan, autoDeploy, the type, the region, the runtime, a missing repo or
// image, a repo it does not take, a native runtime with no envSpecificDetails
// and an env var's key. bex's own stand-ins for a runtime (an image, a
// builder, a build source) keep standing in for one, and a plan or a runtime
// keeps bex's spellings (a tier id, "pro plus", "Node"). GraphQL keeps
// Create's own answers; the MCP create tools relay these for what they forward (checkMCPForwarded).
func (r createServiceRequest) judgeInRendersOrder() error {
	details := ptr.Deref(r.ServiceDetails, serviceDetailsReq{})
	plan := cmp.Or(details.Plan, r.Plan)
	if plan != "" && r.Type != appv1alpha1.TypeStaticSite {
		if _, err := normalizeTierOrPlan(plan); err != nil {
			return resourcemeta.ServiceCreatePlanError(plan, takesPaidPlan)
		}
	}
	if r.AutoDeploy != "" && !takesAutoDeploy(r.AutoDeploy) {
		return resourcemeta.ServiceCreateAutoDeployError(r.AutoDeploy)
	}
	if !takesServiceType(r.Type) {
		return resourcemeta.ServiceCreateTypeError(r.Type, takesServiceType)
	}
	if err := r.judgeRegion(); err != nil {
		return err
	}
	sent := cmp.Or(details.Runtime, details.Env)
	runtime := strings.ToLower(strings.TrimSpace(sent))
	standIn := r.Builder != "" || r.buildSourceID() != "" || r.imagePath() != ""
	if r.Type != appv1alpha1.TypeStaticSite && ((runtime == "" && !standIn) || (runtime != "" && !takesRuntime(runtime))) {
		return resourcemeta.ServiceCreateRuntimeError(sent, takesRuntime)
	}
	source := createSource{serviceType: r.Type, runtime: sent, repo: r.Repo, image: r.imagePath(), buildSourceID: r.buildSourceID()}
	if err := source.refusal(); err != nil {
		return err
	}
	// Render's sentence exempts Docker, and the pinned CLI sends an image
	// service without the object.
	if r.Type != appv1alpha1.TypeStaticSite && blueprintNativeRuntime(runtime) && r.buildSourceID() == "" && details.EnvSpecificDetails == nil {
		return resourcemeta.ServiceCreateEnvSpecificDetailsRequired()
	}
	return createEnvKeyRefusal(r.EnvVars)
}

// createSource is what a REST or MCP service create builds or runs. A nil repo
// is one left out.
type createSource struct {
	serviceType, runtime, image, buildSourceID string
	repo                                       *string
}

// refusal is Render's service create's answer to a source left out, or to a
// repo it does not take, judged after the runtime and before the env vars, the
// environment, numInstances and the name: no repo for a static site, a native
// runtime or docker, no image for the image runtime (read live 2026-12-25,
// w6/m1169, and through Render's MCP server 2026-12-26 and 2026-12-27,
// w6/436). bex's stand-ins pass: a build source is one, and Create judges a
// call with no runtime, where an empty repo reads as one left out; the repo a
// builder builds is judged like any other.
func (c createSource) refusal() error {
	runtime := strings.ToLower(strings.TrimSpace(c.runtime))
	var builds string
	switch {
	case strings.TrimSpace(c.buildSourceID) != "":
		return nil
	case c.serviceType == appv1alpha1.TypeStaticSite:
		builds = "service type: " + c.serviceType
	case runtime == "docker" || blueprintNativeRuntime(runtime):
		builds = "runtime: " + runtime
	case runtime == "image" && strings.TrimSpace(c.image) == "":
		return resourcemeta.ServiceCreateImageRequired()
	case strings.TrimSpace(c.image) == "" && strings.TrimSpace(ptr.Deref(c.repo, "")) != "" && c.repoIsRefused():
		return resourcemeta.ServiceCreateRepoInvalid(*c.repo)
	default:
		return nil
	}
	switch {
	case c.repo == nil:
		return resourcemeta.ServiceCreateRepoRequired(builds)
	case c.repoIsRefused():
		return resourcemeta.ServiceCreateRepoInvalid(*c.repo)
	}
	return nil
}

// repoIsRefused reports whether the repo sent is anything but the https URL of
// a repository on one of repoHosts: an empty one, an SSH URL, another host's,
// or a page of a Git host that is no repository. Render answers them all alike
// (read live 2026-12-29, w7/116), on an update too (judgePatchInRendersOrder).
// A service already built from another host keeps deploying (w7/125), and
// GraphQL, MCP's update_service and Blueprints keep taking what bex can clone.
func (c createSource) repoIsRefused() bool {
	if c.repo == nil {
		return false
	}
	repo := withRepoScheme(*c.repo)
	return !store.ValidRepo(repo) || !namesRepository(repo)
}

// repoHosts are the Git hosts whose repository URLs Render's service create
// takes. bex can clone cursor.com's only where they are public.
var repoHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "cursor.com"}

// withRepoScheme is repo with the https:// that Render's service create reads
// into a URL of one of repoHosts sent without a scheme (read live 2026-12-29,
// w7/116), and any other repo as it is.
func withRepoScheme(repo string) string {
	if host, _, found := strings.Cut(repo, "/"); found && slices.Contains(repoHosts, strings.ToLower(host)) {
		return "https://" + repo
	}
	return repo
}

// namesRepository reports whether repo is the https URL of a repository on one
// of repoHosts, and not an account's page, or a folder or file page, which
// would fail the first build at checkout. A GitLab project may sit in
// subgroups, and "-" starts GitLab's own pages.
func namesRepository(repo string) bool {
	u, err := url.Parse(repo)
	if err != nil || u.Scheme != "https" {
		return false
	}
	path := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "bitbucket.org":
		return len(path) == 2
	case "gitlab.com":
		return len(path) >= 2 && !slices.Contains(path, "-")
	case "cursor.com":
		return len(path) == 3 && path[0] == "codebase"
	}
	return false
}

// createEnvKeyRefusal is Render's service create's answer to the first env var
// with no key or an empty one, or whose key breaks Render's rule, judged after
// the source and before the environment (read live 2026-12-26 to 2026-12-29,
// w6/425, w6/437, w7/116). A new service alone is held to that rule: one
// that already has a key with a leading digit keeps it (core.CheckEnvKey). A
// key only bex refuses keeps bex's words, in the same place (toEnvVars).
func createEnvKeyRefusal(vars []envVarInput) error {
	for _, v := range vars {
		switch {
		case v.Key == "":
			return resourcemeta.ServiceCreateEnvKeyRequired()
		case !resourcemeta.ServiceCreateTakesEnvKey(v.Key):
			return resourcemeta.ServiceCreateEnvKeyInvalid()
		}
	}
	return nil
}

// judgeRegion is Render's service create's answer to a serviceDetails.region
// it does not know, a blank one included, in its words
// (resourcemeta.ServiceCreateRegionError) and place: once the type, the owner
// and the plan are judged, and before the runtime, a blank name, the
// environment, the env vars, numInstances and a missing repo or image (read
// live 2026-12-25, w6/400). A paid-only type's free plan, and a static site's
// plan, keep their own places. GraphQL and MCP answer Create's
// CheckRequestedRegion.
func (r createServiceRequest) judgeRegion() error {
	if r.ServiceDetails == nil || r.ServiceDetails.Region == nil {
		return nil
	}
	refusal := resourcemeta.ServiceCreateRegionError(*r.ServiceDetails.Region)
	if refusal == nil {
		return nil
	}
	if r.Type != appv1alpha1.TypeStaticSite {
		if _, err := resolveTierForType(r.Type, cmp.Or(r.ServiceDetails.Plan, r.Plan)); err != nil {
			return err
		}
	}
	return refusal
}

// judgeAfterEnvironment is Render's service create's answer to a numInstances
// it does not take, to a name left out or sent empty, and to a bad disk, which
// it judges in that order after the environment: an environment that names
// nothing answers first, in Render's words, on a create that names itself too
// (read live 2026-12-25 to 2026-12-27, w6/m1169, w6/425, w6/437). Any other
// name passes it, and one bex does not take, a name of spaces included, Create
// refuses in bex's words after every other argument (w6/439). A name in use,
// and then a secret file with no name, are Create's to answer
// (CreateRequest.unnamedFileAfterWrite).
func (s *Service) judgeAfterEnvironment(ctx context.Context, r createServiceRequest) error {
	refusal := r.countOrNameRefusal()
	if refusal == nil {
		refusal = r.diskRefusal()
	}
	if refusal == nil {
		return nil
	}
	tenantID, _ := s.Tenant(ctx)
	if _, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, r.EnvironmentID, tenantID); err != nil {
		return core.RESTEnvironmentNotFound(err, r.EnvironmentID)
	}
	return refusal
}

// countOrNameRefusal is judgeAfterEnvironment's refusal of a count or a name:
// a cron job takes no numInstances, any other type none below 1 and a static
// site none at all, a disk none above 1, and then a missing name and a count
// above the limit answer together.
func (r createServiceRequest) countOrNameRefusal() error {
	var refusals []error
	if r.Name == "" {
		refusals = append(refusals, resourcemeta.ServiceCreateNameRequired())
	}
	if r.ServiceDetails != nil && r.ServiceDetails.NumInstances != nil {
		n := *r.ServiceDetails.NumInstances
		switch {
		case n < 1 && r.Type != appv1alpha1.TypeCronJob:
			return resourcemeta.ServiceCreateInstancesNotPositive(n)
		case !appv1alpha1.TypeSupportsScaling(r.Type):
			return resourcemeta.ServiceCreateInstancesNotTaken(r.Type)
		case n > 1 && r.ServiceDetails.Disk != nil:
			return resourcemeta.ServiceCreateDiskNotScalable()
		case n > appv1alpha1.MaxReplicas:
			refusals = append(refusals, resourcemeta.ServiceCreateInstancesOverLimit())
		}
	}
	return resourcemeta.ServiceCreateRefusals(refusals...)
}

// diskRefusal is judgeAfterEnvironment's refusal of a disk on a service that
// may have one: a mount path that is not absolute and a size below 1 GB in
// Render's words, alone or as a list, a size above Render's largest too, and
// bex's own rules (its smaller size cap, its reserved paths) in bex's. A
// service that may have no disk keeps Create's refusal.
func (r createServiceRequest) diskRefusal() error {
	if r.ServiceDetails == nil || r.ServiceDetails.Disk == nil {
		return nil
	}
	tier, err := resolveTierForType(r.Type, cmp.Or(r.ServiceDetails.Plan, r.Plan))
	if err != nil {
		return nil
	}
	service := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: r.Type, Tier: tier, Replicas: ptr.Deref(r.ServiceDetails.NumInstances, 0)}}
	if _, err := diskServiceRefusal(service); err != nil {
		return nil
	}
	disk := r.ServiceDetails.Disk.view()
	var refusals []error
	if path := strings.TrimSpace(disk.MountPath); path != "" && !strings.HasPrefix(path, "/") {
		refusals = append(refusals, resourcemeta.ServiceCreateDiskMountPathError(path))
	}
	if disk.SizeGB < diskMinSizeGB || disk.SizeGB > resourcemeta.RenderMaxDiskSizeGB {
		refusals = append(refusals, resourcemeta.ServiceCreateDiskSizeError(disk.SizeGB, diskMaxSizeGB))
	}
	if len(refusals) > 0 {
		return resourcemeta.ServiceCreateRefusals(refusals...)
	}
	_, _, _, err = validateDisk(service, disk.Name, disk.MountPath, disk.SizeGB, 0)
	return err
}

func (r createServiceRequest) buildSourceID() string {
	if r.ServiceDetails == nil || r.ServiceDetails.BuildSourceID == nil {
		return ""
	}
	return strings.TrimSpace(*r.ServiceDetails.BuildSourceID)
}

func (r createServiceRequest) imagePath() string {
	if r.Image == nil {
		return ""
	}
	return strings.TrimSpace(r.Image.ImagePath)
}

// takesPaidPlan reports whether a create takes plan, one of Render's
// PaidPlans, for a service type that runs an instance.
func takesPaidPlan(plan string) bool {
	tier, ok := tiers.Compute.ByRenderPlan(plan)
	return ok && !tier.Paused && core.PaidPlan(tier.ID)
}

// takesAutoDeploy reports whether value is one of Render's autoDeploy values.
func takesAutoDeploy(value string) bool { return value == "yes" || value == "no" }

// takesServiceType reports whether a create takes serviceType, one left out
// not included.
func takesServiceType(serviceType string) bool {
	_, err := normalizeType(serviceType)
	return serviceType != "" && err == nil
}

// takesRuntime reports whether a create takes runtime, already lower-cased.
func takesRuntime(runtime string) bool {
	return runtime == "docker" || runtime == "image" || blueprintNativeRuntime(runtime)
}

// registerCronRunRoutes mounts the cron-job run routes, under both Render's
// canonical /v1/cron-jobs noun and the /v1/services/{id}/runs subresource form.
func (s *Service) registerCronRunRoutes(mux *http.ServeMux) {
	// runCron handles Render's current POST /cron-jobs/{id}/runs contract. The
	// deterministic pending run is returned immediately; if another run is active,
	// the same intent patch asks the operator to cancel it before replacement.
	runCron := core.HandleMapped(http.StatusOK, func(r *http.Request) (CronRunView, error) {
		run, _, err := s.TriggerCronRun(r.Context(), r.PathValue("id"), true)
		return run, err
	}, toRenderCronJobRun)
	listCronRuns := core.HandleMapped(http.StatusOK, func(r *http.Request) ([]CronRunView, error) {
		// Authorize before judging the limit, like ListDomains: an
		// unauthorized caller reads the authz refusal, never the limit's 400.
		a, err := s.authorizeCronRunsList(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		limit, err := core.QueryLimitRange64(q, "limit", core.MaxPageLimit)
		if err != nil {
			return nil, err
		}
		return s.listCronRunsFetched(r.Context(), a, q.Get("cursor"), int(limit))
	}, toCronJobRunList)
	getCronRun := core.HandleMapped(http.StatusOK, func(r *http.Request) (CronRunView, error) {
		return s.GetCronRun(r.Context(), r.PathValue("id"), r.PathValue("runId"))
	}, toRenderCronJobRun)
	cancelCronRun := core.HandleMapped(http.StatusOK, func(r *http.Request) (CronRunView, error) {
		return s.CancelCronRun(r.Context(), r.PathValue("id"), r.PathValue("runId"))
	}, toRenderCronJobRun)
	// Render's current cancel route addresses the active run implicitly and
	// returns 204. The per-run POST route above is a documented bex extension.
	cancelCurrentCronRun := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		_, err := s.CancelCurrentCronRun(r.Context(), r.PathValue("id"))
		return err
	})
	// Render's canonical cron-job noun. The service subresource form is also
	// registered below; the retired public /v1/apps family is not.
	mux.HandleFunc("GET /v1/cron-jobs/{id}/runs", listCronRuns)
	mux.HandleFunc("POST /v1/cron-jobs/{id}/runs", runCron)
	mux.HandleFunc("DELETE /v1/cron-jobs/{id}/runs", cancelCurrentCronRun)
	mux.HandleFunc("GET /v1/cron-jobs/{id}/runs/{runId}", getCronRun)
	mux.HandleFunc("POST /v1/cron-jobs/{id}/runs/{runId}/cancel", cancelCronRun)
	mux.HandleFunc("GET "+servicesBase+"/{id}/runs", listCronRuns)
	mux.HandleFunc("POST "+servicesBase+"/{id}/runs", runCron)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}/runs", cancelCurrentCronRun)
	mux.HandleFunc("GET "+servicesBase+"/{id}/runs/{runId}", getCronRun)
	mux.HandleFunc("POST "+servicesBase+"/{id}/runs/{runId}/cancel", cancelCronRun)
}

// registerDomainRoutes mounts the per-service decoration sub-resources:
// custom domains, autoscaling, and the static-site edge rules.
func (s *Service) registerDomainRoutes(mux *http.ServeMux) {
	// Custom-domains sub-resource (Render-compatible).
	listDomains := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		domains, err := s.ListDomains(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		domains, err = filterDomains(domains, domainFilter{
			Names:              core.ListedValues(q, "name"),
			VerificationStatus: core.QueryArg(q, "verificationStatus"), DomainType: core.QueryArg(q, "domainType"),
			CreatedBefore: core.QueryArg(q, "createdBefore"), CreatedAfter: core.QueryArg(q, "createdAfter"),
		})
		if err != nil {
			return nil, err
		}
		// Cursor/limit pagination — cursor is the domain name, matching the per-item cursor
		// emitted by toCustomDomainList. Omitted cursor and limit are the first page of 20,
		// as on Render (w8/191).
		after, limit := core.ZeroEveryRow.PageParams(q)
		domains = core.StablePage(domains, after, limit, true,
			func(d DomainView) string { return d.Name })
		return toCustomDomainList(domains), nil
	})
	addDomain := core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		var req struct {
			Name string `json:"name"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		// Authorize before judging the name's presence, like addOne: an
		// unauthorized caller reads the authz refusal, never that 400.
		if err := s.authorizeAddDomain(r.Context(), r.PathValue("id")); err != nil {
			return nil, err
		}
		if req.Name == "" {
			return nil, fmt.Errorf("%w: name: must not be blank", core.ErrBadRequest)
		}
		d, sibling, err := s.addDomainPair(r.Context(), r.PathValue("id"), req.Name)
		if err != nil {
			return nil, err
		}
		// Render's add answers 201 with an ARRAY: the requested domain plus
		// the auto-paired www/apex sibling the same call created (w5/m137).
		out := []renderCustomDomain{toRenderCustomDomain(d)}
		if sibling != nil {
			out = append(out, toRenderCustomDomain(*sibling))
		}
		return out, nil
	})
	getDomain := core.HandleMapped(http.StatusOK, func(r *http.Request) (DomainView, error) {
		return s.GetDomain(r.Context(), r.PathValue("id"), r.PathValue("name"))
	}, toRenderCustomDomain)
	deleteDomain := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteDomain(r.Context(), r.PathValue("id"), r.PathValue("name"))
	})
	// verifyDomain is Render's asynchronous trigger: 202 with no body. The
	// shared check runs now (and again in the background sweep); an unpointed
	// domain is still a 202, never a conflict.
	verifyDomain := core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
		_, err := s.VerifyDomain(r.Context(), r.PathValue("id"), r.PathValue("name"))
		return err
	})

	// Autoscaling sub-resource (Render-compatible).
	// GET   …/autoscaling — current config (bex extension; Render has no GET)
	// PUT   …/autoscaling — upsert autoscaling (Render: PUT, 200)
	// DELETE …/autoscaling — disable autoscaling (Render: DELETE, 204)
	// REST wire: Render OpenAPI {enabled,min,max,criteria}. GraphQL/MCP keep
	// minInstances/targetCPUPercent (ADR006/ADR018, w4/m104).
	getAutoscaling := core.HandleMapped(http.StatusOK, func(r *http.Request) (AutoscalingView, error) {
		return s.GetAutoscaling(r.Context(), r.PathValue("id"))
	}, renderAutoscalingConfigFromView)
	putAutoscaling := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[renderAutoscalingConfig](r)
		if err != nil {
			return nil, err
		}
		req, enable, err := setAutoscalingRequestFromRender(body)
		if err != nil {
			// Authorize before surfacing the criteria refusal, like
			// SetAutoscaling: an unauthorized caller reads the authz
			// refusal, never that 400.
			if authErr := s.authorizeSetAutoscaling(r.Context(), r.PathValue("id")); authErr != nil {
				return nil, authErr
			}
			return nil, err
		}
		if !enable {
			// The answer is the settings the disable kept, turned off (w4/597),
			// not GetAutoscaling's, which would answer 403 to a token without
			// bex.read, whose change is already live (w36/037).
			saved, err := s.deleteAutoscaling(r.Context(), r.PathValue("id"), true)
			if err == nil {
				err = core.NotFoundIfDeleting(saved)
			}
			if err != nil {
				return nil, err
			}
			return renderAutoscalingConfigFromView(autoscalingView(saved)), nil
		}
		view, err := s.SetAutoscaling(r.Context(), r.PathValue("id"), req)
		if err != nil {
			return nil, err
		}
		return renderAutoscalingConfigFromView(view), nil
	})
	deleteAutoscaling := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteAutoscaling(r.Context(), r.PathValue("id"))
	})

	// Static-site edge rules (Render-compatible): /routes (redirects/rewrites) and
	// /headers (custom response headers). GET lists; PUT replaces the whole list.
	// A rule's id derives from the service's public id, never from the path, so
	// a service addressed by its srv- id, slug or display name gives each rule
	// one id (w8/380).
	listRoutes := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		serviceID, views, err := s.ListRoutes(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		// A blank or padded source or destination is one no route has, and one
		// type outside the two drops the filter (read live 2026-12-27, w6/m1173).
		types, sources, destinations := core.ListedValues(q, "type"), core.ListedValues(q, "source"), core.ListedValues(q, "destination")
		if slices.ContainsFunc(types, func(t string) bool { return !slices.Contains(routeTypes, t) }) {
			types = nil
		}
		routes := core.Filter(toRenderRouteObjects(serviceID, views), func(rt renderRoute) bool {
			return matchesAny(types, rt.Type) && matchesAny(sources, rt.Source) && matchesAny(destinations, rt.Destination)
		})
		// Route order is priority, the order the rules apply in, so the page
		// keeps it; unpaged is Render's first page of 20 (w10/m377).
		after, limit := core.ZeroEveryRow.PageParams(q)
		routes = core.Page(routes, after, limit, func(rt renderRoute) string { return rt.ID })
		out := make([]routeWithCursor, len(routes))
		for i, rt := range routes {
			out[i] = routeWithCursor{Route: rt, Cursor: rt.ID}
		}
		return out, nil
	})
	putRoutes := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[[]StaticRouteView](r)
		if err != nil {
			return nil, err
		}
		if body == nil {
			return nil, fmt.Errorf("%w: routes must be a JSON array", core.ErrBadRequest)
		}
		app, err := s.SetRoutes(r.Context(), r.PathValue("id"), body)
		if err != nil {
			return nil, err
		}
		return toRenderRouteObjects(app.ID, app.Routes), nil
	})
	listHeaders := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		serviceID, views, err := s.ListHeaders(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		// Render's list listed nothing for a blank or unknown value of each, on
		// a service with no header (read live 2026-12-27, w6/m1173): a blank
		// one is read as a route's is.
		paths, names, values := core.ListedValues(q, "path"), core.ListedValues(q, "name"), core.ListedValues(q, "value")
		headers := core.Filter(toRenderHeaderObjects(serviceID, views), func(h renderHeader) bool {
			return matchesAny(paths, h.Path) && matchesAnyFold(names, h.Name) && matchesAny(values, h.Value)
		})
		after, limit := core.ZeroEveryRow.PageParams(q)
		headers = core.Page(headers, after, limit, func(h renderHeader) string { return h.ID })
		out := make([]headerWithCursor, len(headers))
		for i, h := range headers {
			out[i] = headerWithCursor{Header: h, Cursor: h.ID}
		}
		return out, nil
	})
	putHeaders := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[[]StaticHeaderView](r)
		if err != nil {
			return nil, err
		}
		if body == nil {
			return nil, fmt.Errorf("%w: headers must be a JSON array", core.ErrBadRequest)
		}
		app, err := s.SetHeaders(r.Context(), r.PathValue("id"), body)
		if err != nil {
			return nil, err
		}
		return toRenderHeaderObjects(app.ID, app.Headers), nil
	})

	// Render's single-rule edge operations (w8/137) edit the lists the bulk PUTs
	// replace. Their responses mirror the pinned schema: the bare rule, for
	// add-headers and patch-route too (Render's 2026-12-14 document dropped
	// their "headers" wrapper, an asymmetry the earlier document had; round 14,
	// w2/m1156).
	addRoute := core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[staticRoutePostReq](r)
		if err != nil {
			return nil, err
		}
		return s.AddRoute(r.Context(), r.PathValue("id"), body.view(), body.Priority)
	})
	patchRoute := core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[struct {
			Priority *int `json:"priority"`
		}](r)
		if err != nil {
			return nil, err
		}
		// Authorize before judging the priority's presence, like
		// MoveRoute: an unauthorized caller reads the authz refusal,
		// never that 400.
		if err := s.authorizeMoveRoute(r.Context(), r.PathValue("id")); err != nil {
			return nil, err
		}
		if body.Priority == nil {
			return nil, fmt.Errorf("%w: priority is required", core.ErrBadRequest)
		}
		moved, err := s.MoveRoute(r.Context(), r.PathValue("id"), r.PathValue("routeId"), *body.Priority)
		if err != nil {
			return nil, err
		}
		return moved, nil
	})
	deleteRoute := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteRoute(r.Context(), r.PathValue("id"), r.PathValue("routeId"))
	})
	addHeader := core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[StaticHeaderView](r)
		if err != nil {
			return nil, err
		}
		added, err := s.AddHeader(r.Context(), r.PathValue("id"), body)
		if err != nil {
			return nil, err
		}
		return added, nil
	})
	deleteHeader := core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteHeader(r.Context(), r.PathValue("id"), r.PathValue("headerId"))
	})

	mux.HandleFunc("GET "+servicesBase+"/{id}/autoscaling", getAutoscaling)
	mux.HandleFunc("PUT "+servicesBase+"/{id}/autoscaling", putAutoscaling)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}/autoscaling", deleteAutoscaling)
	mux.HandleFunc("GET "+servicesBase+"/{id}/custom-domains", listDomains)
	mux.HandleFunc("POST "+servicesBase+"/{id}/custom-domains", addDomain)
	mux.HandleFunc("GET "+servicesBase+"/{id}/custom-domains/{name}", getDomain)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}/custom-domains/{name}", deleteDomain)
	mux.HandleFunc("POST "+servicesBase+"/{id}/custom-domains/{name}/verify", verifyDomain)
	mux.HandleFunc("GET "+servicesBase+"/{id}/routes", listRoutes)
	mux.HandleFunc("PUT "+servicesBase+"/{id}/routes", putRoutes)
	mux.HandleFunc("GET "+servicesBase+"/{id}/headers", listHeaders)
	mux.HandleFunc("PUT "+servicesBase+"/{id}/headers", putHeaders)
	mux.HandleFunc("POST "+servicesBase+"/{id}/routes", addRoute)
	mux.HandleFunc("PATCH "+servicesBase+"/{id}/routes/{routeId}", patchRoute)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}/routes/{routeId}", deleteRoute)
	mux.HandleFunc("POST "+servicesBase+"/{id}/headers", addHeader)
	mux.HandleFunc("DELETE "+servicesBase+"/{id}/headers/{headerId}", deleteHeader)
}

// registerBlueprintRoutes mounts the Blueprint routes (w2/m15 + w2/m41 +
// w2/m62): validate · create · list · get-by-id · sync · list-syncs · update ·
// disconnect.
// POST /v1/blueprints/validate is registered before POST /v1/blueprints/{id}/sync
// — Go 1.22+ ServeMux resolves the more specific (literal) path first.
func (s *Service) registerBlueprintRoutes(mux *http.ServeMux) {
	createBlueprint := core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		// Render's createBlueprintRequest names its repository under "source"
		// (w2/m256): it plans the first sync. bex's earlier body (repo/branch at
		// the top level) still creates and applies at once.
		var probe map[string]json.RawMessage
		if json.Unmarshal(raw, &probe) == nil {
			render := false
			for key := range probe {
				render = render || strings.EqualFold(key, "source")
			}
			if render {
				var req RenderCreateBlueprintRequest
				if err := core.DecodeJSON(r, &req); err != nil {
					return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
				}
				return s.CreatePlannedBlueprint(r.Context(), req)
			}
		}
		var body struct {
			Repo         string            `json:"repo"`
			Branch       string            `json:"branch"`
			Path         string            `json:"path"`
			Name         string            `json:"name"`
			OwnerID      string            `json:"ownerId"`
			EnvVarValues map[string]string `json:"envVarValues"`
			Confirm      string            `json:"confirm"`
			// Render's existingResources (adopt, the default, or create_new)
			// and the create_new suffix a preview reviewed (w8/m153).
			ExistingResources string `json:"existingResources"`
			ResourceSuffix    string `json:"resourceSuffix"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		return s.CreateBlueprint(r.Context(), body.OwnerID, CreateBlueprintRequest{
			Repo:              body.Repo,
			Branch:            body.Branch,
			Path:              body.Path,
			Name:              body.Name,
			EnvVarValues:      body.EnvVarValues,
			Confirm:           body.Confirm,
			ExistingResources: body.ExistingResources,
			ResourceSuffix:    body.ResourceSuffix,
		})
	})
	mux.HandleFunc("POST /v1/blueprints", func(w http.ResponseWriter, r *http.Request) {
		// A JSON-escaped manifest can be several times its raw size; past this
		// bound the body is refused, never silently cut short.
		r.Body = http.MaxBytesReader(w, r.Body, 4*blueprintMaxManifestBytes)
		if r.ContentLength > 4*blueprintMaxManifestBytes {
			core.WriteErrStatus(w, http.StatusRequestEntityTooLarge, ErrBlueprintTooLarge.Error())
			return
		}
		createBlueprint(w, r)
	})
	// Render's plan (w2/m256): 201 with the persisted sync, 200 when planning
	// persisted none (no changes, or a failure before a sync was recorded).
	mux.HandleFunc("POST /v1/blueprints/{id}/syncs", func(w http.ResponseWriter, r *http.Request) {
		res, err := s.PlanBlueprint(r.Context(), r.PathValue("id"), r.URL.Query().Get("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		status := http.StatusOK
		if res.Sync != nil {
			status = http.StatusCreated
		}
		core.WriteJSON(w, status, res)
	})
	mux.HandleFunc("POST /v1/blueprints/{id}/approve", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			ManualEnvVars []ManualEnvVar `json:"manualEnvVars"`
			// SyncID binds the approval to the plan the caller reviewed (bex
			// extension, w5/m384).
			SyncID *string `json:"syncId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		return s.approveBlueprintAsSent(r.Context(), r.PathValue("id"), r.URL.Query().Get("ownerId"), body.SyncID, body.ManualEnvVars)
	}))
	mux.HandleFunc("GET /v1/blueprints/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		v, err := s.GetBlueprintByID(r.Context(), r.PathValue("id"), r.URL.Query().Get("ownerId"))
		if err != nil {
			return nil, err
		}
		return toBlueprintDetail(v), nil
	}))
	mux.HandleFunc("PATCH /v1/blueprints/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			Name     *string `json:"name"`
			AutoSync *bool   `json:"autoSync"`
			Path     *string `json:"path"`
			Branch   *string `json:"branch"`
			OwnerID  string  `json:"ownerId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		return s.UpdateBlueprint(r.Context(), r.PathValue("id"), body.OwnerID, UpdateBlueprintRequest{
			Name:     body.Name,
			AutoSync: body.AutoSync,
			Path:     body.Path,
			Branch:   body.Branch,
		})
	}))
	mux.HandleFunc("DELETE /v1/blueprints/{id}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DisconnectBlueprint(r.Context(), r.PathValue("id"), r.URL.Query().Get("ownerId"))
	}))
	mux.HandleFunc("GET /v1/blueprints/{id}/syncs/subscribe", s.blueprintSyncSubscription())
	mux.HandleFunc("GET /v1/blueprints/{id}/syncs", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		cursor, limit := core.ZeroFirstThousand.PageParams(q)
		runs, err := s.ListBlueprintSyncs(r.Context(), r.PathValue("id"), q.Get("ownerId"), cursor, limit)
		if err != nil {
			return nil, err
		}
		return renderSyncsWithCursor(runs), nil
	}))
	mux.HandleFunc("POST "+BlueprintValidationPath, func(w http.ResponseWriter, r *http.Request) {
		ownerID, bexYAML, blueprintID, err := decodeBlueprintValidationRequest(w, r)
		if errors.Is(err, ErrBlueprintTooLarge) {
			core.WriteErrStatus(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
		if err != nil {
			// Name what is wrong (a missing ownerId or file part, an
			// unsupported content type) instead of a bare "bad request".
			if !errors.Is(err, core.ErrBadRequest) {
				err = fmt.Errorf("%w: %v", core.ErrBadRequest, err)
			}
			core.WriteErr(w, err)
			return
		}
		v, err := s.ValidateBlueprint(r.Context(), ownerID, bexYAML, blueprintID)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("POST /v1/blueprints/deploy", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			OwnerID string  `json:"ownerId"`
			Repo    *string `json:"repo"`
			Branch  *string `json:"branch"`
			BexYAML string  `json:"bexYaml"`
			Confirm string  `json:"confirm"`
			// ManualEnvVars are values for the file's sync: false variables,
			// as POST /v1/blueprints/{id}/approve takes them.
			ManualEnvVars []ManualEnvVar `json:"manualEnvVars"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		res, err := s.DeployStack(r.Context(), DeployRequest{
			OwnerID: body.OwnerID, Manifest: body.BexYAML, Confirm: body.Confirm, ManualEnvVars: body.ManualEnvVars,
		}.of(body.Repo, body.Branch))
		if err != nil {
			return nil, err
		}
		return toRenderStack(res, s.restServices(r.Context(), res.Services)), nil
	}))
	mux.HandleFunc("POST /v1/blueprints/generate", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			OwnerID     string   `json:"ownerId"`
			ServiceIDs  []string `json:"serviceIds"`
			PostgresIDs []string `json:"postgresIds"`
			KeyValueIDs []string `json:"keyValueIds"`
			EnvGroupIDs []string `json:"envGroupIds"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid blueprint generate body", core.ErrBadRequest)
		}
		return s.GenerateBlueprint(r.Context(), GenerateBlueprintRequest{
			OwnerID:     body.OwnerID,
			ServiceIDs:  body.ServiceIDs,
			PostgresIDs: body.PostgresIDs,
			KeyValueIDs: body.KeyValueIDs,
			EnvGroupIDs: body.EnvGroupIDs,
		})
	}))
	mux.HandleFunc("POST /v1/blueprints/preview", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			Repo    string `json:"repo"`
			Branch  string `json:"branch"`
			Path    string `json:"path"`
			OwnerID string `json:"ownerId"`
			// blueprintId previews on behalf of an existing blueprint, in its
			// own mode. Omitted by a pre-create preview.
			BlueprintID string `json:"blueprintId"`
			// existingResources reviews a not-yet-created Blueprint as adopt
			// (the default) or create_new (w8/m153).
			ExistingResources string `json:"existingResources"`
			// commitId pins the file read to an exact Git commit SHA (w3/m719).
			CommitID string `json:"commitId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		return s.previewBlueprintWith(r.Context(), body.OwnerID, body.Repo, body.Branch, body.Path,
			blueprintPreviewOptions{ForBlueprintID: body.BlueprintID, ExistingResources: body.ExistingResources, CommitID: body.CommitID})
	}))
	mux.HandleFunc("GET /v1/blueprints", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// The owners it cannot find, a blank one included, are 404 `not found:
		// owners <ids>` (read live 2026-12-25, w6/421).
		views, err := core.ListForCaller(r.Context(), s.Base, core.OwnersNotFoundBlankToo, core.ListedValues(q, "ownerId"), s.listApprovedBlueprintViews)
		if err != nil {
			return nil, err
		}
		after, limit := core.ZeroEveryRow.PageParams(q)
		// Cursors are the public exs- ids the rows carry; a cursor saved
		// before w2/m269 names the same Blueprint as blp-.
		page := core.StablePage(views, ids.BlueprintPublicID(after), limit, true, func(v BlueprintView) string { return v.ID })
		return renderBlueprintsWithCursor(page), nil
	}))
	mux.HandleFunc("POST /v1/blueprints/{id}/sync", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		var body struct {
			BexYAML  *string `json:"bexYaml"`
			OwnerID  string  `json:"ownerId"`
			Confirm  string  `json:"confirm"`
			Repo     *string `json:"repo"`
			Path     *string `json:"path"`
			CommitID *string `json:"commitId"`
		}
		// An empty body syncs the blueprint as stored; a malformed one is a 400.
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: %s", core.ErrBadRequest, err)
		}
		res, err := s.syncBlueprintAsSent(r.Context(), r.PathValue("id"), body.OwnerID, sentBlueprintSync{
			BexYAML: body.BexYAML, CommitID: body.CommitID, Path: body.Path, Repo: body.Repo, Confirm: body.Confirm})
		if err != nil {
			return nil, err
		}
		return toRenderBlueprintSync(res, s.restServices(r.Context(), res.Stack.Services)), nil
	}))
}

// notificationOverrideResponse is the per-service notification-override wire
// shape served under /v1/notification-settings/overrides/services/{id}.
// notificationOverrideResponse is Render's single override object, which
// requires serviceId like the list's rows (w8/138).
type notificationOverrideResponse struct {
	ServiceID                   string `json:"serviceId"`
	NotificationsToSend         string `json:"notificationsToSend"`
	PreviewNotificationsEnabled string `json:"previewNotificationsEnabled"`
}

func toNotificationOverride(app AppView) notificationOverrideResponse {
	return notificationOverrideResponse{
		ServiceID:                   app.ID,
		NotificationsToSend:         app.NotificationsToSend,
		PreviewNotificationsEnabled: app.PreviewNotificationsEnabled,
	}
}

// notificationOverrideEntry is Render's `notificationOverrideWithCursor`: the
// override object plus its opaque page cursor. The envelope key is `override`
// (the pinned spec's own spelling), not `notificationOverride`.
type notificationOverrideEntry struct {
	Override notificationOverrideItem `json:"override"`
	Cursor   string                   `json:"cursor"`
}

// notificationOverrideItem is the list's per-row object. `type` is required by
// the pinned schema but carries no schema of its own there (no enum, no
// description), so bex emits the kind of thing the override is attached to.
// See the m100 README's Render-semantics note.
type notificationOverrideItem struct {
	Type                        string `json:"type"`
	ServiceID                   string `json:"serviceId"`
	PreviewNotificationsEnabled string `json:"previewNotificationsEnabled"`
	NotificationsToSend         string `json:"notificationsToSend"`
}

const notificationOverrideTypeService = "service"

// registerNotificationOverrideRoutes mounts the per-service notification
// override pair — read the effective override, and PATCH notificationsToSend
// and previewNotificationsEnabled — plus Render's workspace-wide list (w2/m100
// t002), which bex answered with a bare 404 while ADR018 claimed
// notifications parity on every surface.
//
// The list is a read-only projection of the same `App.spec` fields the
// per-service GET reads; there is no second source of truth.
func (s *Service) registerNotificationOverrideRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/notification-settings/overrides", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// Workspace scoping is s.List's, so this route cannot see further than
		// any other list: the named workspaces when the caller belongs to them,
		// 404 `not found: owners <ids>` for those it cannot find (read live
		// 2026-12-25, w6/421) — and, when unnamed, every workspace the caller
		// belongs to, as Render documents (w8/191).
		apps, err := core.ListForCaller(r.Context(), s.Base, core.OwnersNotFound, core.ListedValues(q, "ownerId"), s.List)
		if err != nil {
			return nil, err
		}
		// Render takes any serviceId here (read live 2026-12-27, w6/m1173, on an
		// account with no override to list), split at commas and a blank one
		// dropped, as its ownerId beside it is (w6/421).
		if services := core.QueryList(q, "serviceId"); len(services) > 0 {
			apps = core.Filter(apps, func(a AppView) bool { return slices.Contains(services, a.ID) })
		}
		after, limit := core.ZeroEveryRow.PageParams(q)
		apps = core.StablePage(apps, after, limit, true,
			func(a AppView) string { return a.ID })
		out := make([]notificationOverrideEntry, 0, len(apps))
		for _, app := range apps {
			override := toNotificationOverride(app)
			out = append(out, notificationOverrideEntry{
				Override: notificationOverrideItem{
					Type:                        notificationOverrideTypeService,
					ServiceID:                   app.ID,
					PreviewNotificationsEnabled: override.PreviewNotificationsEnabled,
					NotificationsToSend:         override.NotificationsToSend,
				},
				Cursor: app.ID,
			})
		}
		return out, nil
	}))
	mux.HandleFunc("GET /v1/notification-settings/overrides/services/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		app, err := s.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return toNotificationOverride(app), nil
	}))
	mux.HandleFunc("PATCH /v1/notification-settings/overrides/services/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[struct {
			NotificationsToSend         *string `json:"notificationsToSend"`
			PreviewNotificationsEnabled *string `json:"previewNotificationsEnabled"`
		}](r)
		if err != nil {
			return nil, err
		}
		// The service patch's own rows: both fields are checked before either
		// is written, and a body naming neither reads the override back.
		// previewNotificationsEnabled "false" is kept so it reads back, as on
		// Render; "true" is refused by name (w9/112).
		app, err := s.ApplyServicePatch(r.Context(), r.PathValue("id"), ServicePatch{
			NotificationsToSend:         body.NotificationsToSend,
			PreviewNotificationsEnabled: body.PreviewNotificationsEnabled,
		})
		if err != nil {
			return nil, err
		}
		return toNotificationOverride(app), nil
	}))
}

// MaxBlueprintValidationBodyBytes accommodates the compiler's manifest byte
// limit even when each byte is JSON-escaped as \uXXXX, plus bounded metadata
// and multipart headers. The decoded manifest retains its own stricter cap.
// The composition root applies this bound before OpenAPI decodes the body.
const MaxBlueprintValidationBodyBytes = 6*blueprintMaxManifestBytes + (1 << 20)

// BlueprintValidationPath is the route MaxBlueprintValidationBodyBytes covers.
const BlueprintValidationPath = "/v1/blueprints/validate"

// decodeBlueprintValidationRequest accepts Render's multipart contract used by
// the official CLI (ownerId field + file part), while retaining bex's original
// JSON contract for direct API callers.
func decodeBlueprintValidationRequest(w http.ResponseWriter, r *http.Request) (ownerID, bexYAML, blueprintID string, err error) {
	// Keep a local bound because feature-level tests and embedders can mount this
	// router without the composition root's middleware. Read the full envelope
	// before DecodeJSON, which otherwise can stop at the first value or mask a
	// MaxBytesError during strict decoding.
	body := http.MaxBytesReader(w, r.Body, MaxBlueprintValidationBodyBytes)
	bodyBytes, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil {
		if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
			return "", "", "", ErrBlueprintTooLarge
		}
		return "", "", "", err
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	contentType := r.Header.Get("Content-Type")
	mediaType := "application/json"
	if contentType != "" {
		mediaType, _, err = mime.ParseMediaType(contentType)
		if err != nil {
			return "", "", "", err
		}
	}
	if mediaType != "multipart/form-data" {
		if mediaType != "application/json" {
			return "", "", "", fmt.Errorf("unsupported content type %q", mediaType)
		}
		var body struct {
			BexYAML     *string `json:"bexYaml"`
			OwnerID     string  `json:"ownerId"`
			BlueprintID string  `json:"blueprintId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			return "", "", "", err
		}
		// An absent manifest is a malformed request; an empty one is a
		// Blueprint to validate like any other (w8/041).
		if body.BexYAML == nil {
			return "", "", "", fmt.Errorf("bexYaml is required")
		}
		if len(*body.BexYAML) > blueprintMaxManifestBytes {
			return "", "", "", ErrBlueprintTooLarge
		}
		return body.OwnerID, *body.BexYAML, body.BlueprintID, nil
	}

	if err := r.ParseMultipartForm(MaxBlueprintValidationBodyBytes); err != nil {
		return "", "", "", err
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll() //nolint:errcheck // best-effort temp-file cleanup
	}
	ownerID = strings.TrimSpace(r.FormValue("ownerId"))
	if ownerID == "" {
		return "", "", "", fmt.Errorf("ownerId is required")
	}
	file, _, err := r.FormFile("file")
	if errors.Is(err, http.ErrMissingFile) {
		return "", "", "", fmt.Errorf("file is required")
	}
	if err != nil {
		return "", "", "", err
	}
	defer file.Close() //nolint:errcheck // read-only multipart file
	// A zero-byte file (touch, a truncating merge) is validated, not refused:
	// it gets the same valid:false "one YAML document" result as a file
	// holding only a newline (w8/041).
	content, err := io.ReadAll(io.LimitReader(file, int64(blueprintMaxManifestBytes)+1))
	if err != nil {
		return "", "", "", fmt.Errorf("read file: %w", err)
	}
	if len(content) > blueprintMaxManifestBytes {
		return "", "", "", ErrBlueprintTooLarge
	}
	return ownerID, string(content), strings.TrimSpace(r.FormValue("blueprintId")), nil
}

// renderBlueprint is Render's `blueprint` list object (render-public-api-1.json:
// id name status autoSync repo branch path, plus lastSync). The manifest stays
// on the by-id read; a list row does not carry a whole YAML file.
type renderBlueprint struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	OwnerID  string  `json:"ownerId"`
	Status   string  `json:"status"`
	AutoSync bool    `json:"autoSync"`
	Repo     string  `json:"repo"`
	Branch   string  `json:"branch"`
	Path     string  `json:"path"`
	LastSync *string `json:"lastSync,omitempty"`
}

type blueprintWithCursor struct {
	Blueprint renderBlueprint `json:"blueprint"`
	Cursor    string          `json:"cursor"`
}

// renderBlueprintsWithCursor wraps each row in Render's `blueprintWithCursor`,
// the envelope every other bex list already uses (w4/157). A bare row array
// decoded as `blueprintWithCursor` gave a Render client empty objects.
// blueprintDetail is Render's retrieve-blueprint object, which requires
// resources: a Blueprint that declares none answers [] where the shared view
// omits the key (w3/m272).
type blueprintDetail struct {
	BlueprintView
	Resources []BlueprintResource `json:"resources"`
}

func renderBlueprintsWithCursor(views []BlueprintView) []blueprintWithCursor {
	out := make([]blueprintWithCursor, len(views))
	for i, v := range views {
		out[i] = blueprintWithCursor{
			Blueprint: toRenderBlueprint(v),
			Cursor:    v.ID,
		}
	}
	return out
}

// renderSync is Render's `sync` object: `commit.id` is nested and required.
// A run with no resolved commit (a manual sync from pasted YAML, or before
// commit pinning) reports an empty id rather than a fabricated one.
// errorMessage and note are bex extensions.
type renderSync struct {
	ID           string           `json:"id"`
	Commit       renderSyncCommit `json:"commit"`
	State        string           `json:"state"`
	StartedAt    string           `json:"startedAt"`
	CompletedAt  *string          `json:"completedAt,omitempty"`
	ErrorMessage *string          `json:"errorMessage,omitempty"`
	Note         string           `json:"note,omitempty"`
}

type renderSyncCommit struct {
	ID string `json:"id"`
}

type syncWithCursor struct {
	Sync   renderSync `json:"sync"`
	Cursor string     `json:"cursor"`
}

// renderSyncsWithCursor wraps each run in Render's `syncWithCursor`. The
// cursor is the run id, which the store pages past (newest first).
func renderSyncsWithCursor(runs []BlueprintSyncView) []syncWithCursor {
	out := make([]syncWithCursor, len(runs))
	for i, r := range runs {
		out[i] = syncWithCursor{
			Sync: renderSync{
				ID: r.ID, Commit: renderSyncCommit{ID: r.CommitID}, State: r.State,
				StartedAt: r.StartedAt, CompletedAt: r.CompletedAt,
				ErrorMessage: r.ErrorMessage, Note: r.Note,
			},
			Cursor: r.ID,
		}
	}
	return out
}

// matchesAny reports whether value is one of the requested filter values; an
// empty filter matches everything.
func matchesAny(filter []string, value string) bool {
	return len(filter) == 0 || slices.Contains(filter, value)
}

// matchesAnyFold reports whether value matches any requested filter value
// case-insensitively (RFC 9110 §5.1 HTTP header field names); an empty filter
// matches everything.
func matchesAnyFold(filter []string, value string) bool {
	return len(filter) == 0 || slices.ContainsFunc(filter, func(want string) bool {
		return strings.EqualFold(want, value)
	})
}
