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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type envVarInput struct {
	Key   string `json:"key" jsonschema:"the environment variable name"`
	Value string `json:"value,omitempty" jsonschema:"the literal value; omit when generateValue is true"`
	// GenerateValue asks for a freshly generated value instead of a literal
	// one (w4/m242), as on Render's create inputs and bex's own PATCH verbs.
	GenerateValue bool `json:"generateValue,omitempty" jsonschema:"generate a fresh value instead of providing one"`
	// ValueSet records whether "value" was present on the wire, so an
	// explicit empty literal stays distinct from no value at all.
	ValueSet bool `json:"-"`
}

// UnmarshalJSON records value presence: the oneOf value/generateValue
// validation needs it, and encoding/json cannot otherwise tell an explicit
// "" from an omitted field. A null value is not sent (w33/m803).
func (e *envVarInput) UnmarshalJSON(data []byte) error {
	type wire envVarInput
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*e = envVarInput(decoded)
	e.ValueSet = set
	return nil
}

type secretFileInput struct {
	Name    string `json:"name" jsonschema:"file name beneath /etc/secrets"`
	Content string `json:"content" jsonschema:"secret file contents"`
}

// toEnvVars resolves the literal-or-generated oneOf every create input
// shares (w4/m242): exactly one of value / generateValue, enforced with the
// same coded refusal as the env-var PATCH verbs.
func toEnvVars(in []envVarInput) ([]appv1alpha1.EnvVar, error) {
	var env []appv1alpha1.EnvVar
	for _, e := range in {
		value := e.Value
		// A non-empty literal counts as set even without wire presence, so
		// Go-constructed inputs (tests, internal callers) keep working.
		hasValue := e.ValueSet || e.Value != ""
		switch {
		case e.GenerateValue && hasValue:
			return nil, core.InvalidEnvVarValueInput(e.Key)
		case e.GenerateValue:
			generated, err := core.GenerateValue()
			if err != nil {
				return nil, err
			}
			value = generated
		case !hasValue:
			return nil, core.InvalidEnvVarValueInput(e.Key)
		}
		env = append(env, appv1alpha1.EnvVar{Name: e.Key, Value: value})
	}
	return env, nil
}

func toSecretFiles(in []secretFileInput) []core.SecretFile {
	var files []core.SecretFile
	for _, f := range in {
		files = append(files, core.SecretFile{Name: f.Name, Content: f.Content})
	}
	return files
}

// render.go maps AppView onto Render's public-API "service" shape, verified
// against Render's OpenAPI spec (render-public-api-1.json). A client written for
// Render sees the field names/enums/envelopes it expects; bex-only facts (phase,
// revision) are extra fields Render clients ignore — a superset, never a break.

// renderWebService is Render's default serviceType — reported for an App with no
// explicit spec.type set (view() already defaults empty => web_service).
const renderWebService = appv1alpha1.TypeWebService

// renderPrivateService is Render's serviceType for a private-network-only
// service — the one type whose serviceDetails `url` is its internal
// `<slug>:<port>`, not a public URL (Render's recorded responses,
// docs/render-artifacts/service-addresses.md §3).
const renderPrivateService = appv1alpha1.TypePrivateService

// renderService mirrors components.schemas.service (the fields bex has a real
// equivalent for) plus bex-native extras.
type renderService struct {
	ID   string `json:"id"`   // stable Render-shaped srv- id; legacy hand-applied CRs fall back to their name
	Name string `json:"name"` // Render's MUTABLE service.name: renderServiceName(a) — displayName when set, else the immutable name
	// ImmutableName is bex's immutable, workspace-unique App name — the stable
	// key that (with `id`) addresses the service by name (core.GetApp resolves
	// LabelServiceName). `name` above is the mutable label and may not round-trip
	// through a by-name read after a rename; this always does. A bex superset
	// (Render has no mutable/immutable split); distinct from `slug`, which a
	// cross-tenant collision can push to `<name>-<suffix>` (w6/m115).
	ImmutableName string `json:"immutableName"`
	Slug          string `json:"slug"` // globally-unique platform-host segment (w4/m19/w4/m20)
	DisplayName   string `json:"displayName"`
	Type          string `json:"type"` // serviceType enum: web_service | private_service | background_worker | cron_job
	Suspended     string `json:"suspended"`
	// Render also requires dashboardUrl, createdAt, updatedAt, serviceDetails
	// and ownerId; each is omitted only when bex truthfully has no value
	// (ADR018 §Resource metadata contract, re-audited w4/421).
	DashboardURL       string                           `json:"dashboardUrl,omitempty"`
	CreatedAt          string                           `json:"createdAt,omitempty"`
	UpdatedAt          string                           `json:"updatedAt,omitempty"`
	Owner              *renderOwner                     `json:"owner,omitempty"` // safe Render superset; official Service clients still use ownerId
	ServiceDetails     map[string]any                   `json:"serviceDetails,omitempty"`
	ImagePath          string                           `json:"imagePath,omitempty"`
	RegistryCredential *renderRegistryCredentialSummary `json:"registryCredential,omitempty"`
	// RegistryCredentialID is a bex convenience extension. Render reports the
	// canonical {id,name} summary above; retaining the id keeps GraphQL/MCP and
	// existing bex clients symmetric.
	RegistryCredentialID string `json:"registryCredentialId,omitempty"`
	// Suspenders is who suspended it (Render's array; w4/014, core.SuspendersFor):
	// every holder while suspended (w5/m776) — "billing" for a platform
	// billing suspension (a spent allowance or overdue-invoice enforcement),
	// "user" for an owner suspension, "stuck_crashlooping" for a crash loop,
	// e.g. ["billing","user"] — and [] otherwise. Free-tier idle
	// auto-hibernation is NOT suspension: it scales the Deployment to 0 and
	// observes phase Hibernated without touching spec.suspended, so an
	// auto-slept service reports no suspenders. The event vocabulary keeps the
	// same split — service_hibernated/service_woken for the idle cycle,
	// service_suspended/service_resumed for this verb (w6/m47).
	Suspenders []string `json:"suspenders"`

	// OwnerID is Render's workspace-scoping field (w6/m2/t004) — omitted for
	// Apps the control-plane projector never labeled (see AppView.OwnerID).
	OwnerID string `json:"ownerId,omitempty"`
	// ProjectID/EnvironmentID are the create-time grouping forward pointers.
	// EnvironmentID is Render's field; ProjectID is a safe bex superset that
	// makes the automatic parent-project join observable without another list.
	ProjectID     string `json:"projectId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	// BlueprintID names the Blueprint managing this service (w4/m125). A bex
	// extension: Render does not enforce Blueprint ownership, so it has no
	// field to mirror.
	BlueprintID string `json:"blueprintId,omitempty"`

	// bex-native superset (ignored by Render clients).
	// PublicRoutingNotice explains why an exposed service has no public address
	// (w7/m79). Render has no equivalent — it always has a platform host to give
	// — so this is a bex extension rather than a parity gap.
	PublicRoutingNotice string `json:"publicRoutingNotice,omitempty"`
	Phase               string `json:"phase,omitempty"`
	// UndeployedChanges is a bex extension for saved configuration that differs
	// from the serving release. Render has no equivalent field. Omitted when
	// false, so matching saved/running configuration keeps its existing shape.
	UndeployedChanges bool `json:"undeployedChanges,omitempty"`
	// UndeployedChangesApplying (bex extension, w4/m184): a rolling deploy
	// already carries those changes. Omitted when false.
	UndeployedChangesApplying bool `json:"undeployedChangesApplying,omitempty"`
	// UndeployedChangesReason (bex extension, w4/414): why the flag is set.
	UndeployedChangesReason string `json:"undeployedChangesReason,omitempty"`
	// ServingImage (bex extension, w4/414): the override image the serving
	// release runs, when it differs from the saved image.
	ServingImage string   `json:"servingImage,omitempty"`
	Replicas     int32    `json:"replicas"`
	Revision     string   `json:"revision,omitempty"`
	URLs         []string `json:"urls,omitempty"`
	// Schedule/Command/Runs describe a cron_job (Render nests schedule/command
	// under cronJobDetails and exposes runs at /cron-jobs/{id}/runs); empty
	// otherwise.
	Schedule            string        `json:"schedule,omitempty"`
	Command             string        `json:"command,omitempty"`
	Runs                []CronRunView `json:"runs,omitempty"`
	LastSuccessfulRunAt string        `json:"lastSuccessfulRunAt,omitempty"`
	NextRunAt           string        `json:"nextRunAt,omitempty"` // bex extension: next scheduled cron run (computed)
	IdleTTLSeconds      int32         `json:"idleTTLSeconds"`      // free-tier auto-sleep window (bex extension; 0 or unset = platform default, 15 min)
	// RootDir is the subdirectory of the repo this service builds from (Render's
	// Root Directory setting, monorepo support). Empty is the repo root, and
	// every image service; Render requires the key, so it is never omitted
	// (w4/421).
	RootDir string `json:"rootDir"`
	// BuildFilter is Render's Build Filters object ({paths, ignoredPaths}, verified
	// against Render's service schema as a top-level field); omitted when unset.
	BuildFilter *BuildFilterView `json:"buildFilter,omitempty"`
	// Repo/Branch are the build-from-git source, empty for an image-backed App.
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
	// BuildSourceID is the Build Source the service builds and deploys from,
	// if any (w2/m254 t005).
	BuildSourceID string `json:"buildSourceId,omitempty"`
	// Autoscaling is bex's own dialect of the policy (minInstances /
	// maxInstances / targetCPUPercent / targetMemoryPercent), kept beside
	// Render's serviceDetails.autoscaling; omitted when autoscaling is not
	// configured.
	Autoscaling *renderAutoscaling `json:"autoscaling,omitempty"`
	// AutoDeploy is Render's Auto-Deploy toggle: whether a signed git push
	// redeploys this service (spec.autoDeploy). Render's public API represents
	// this as the string enum "yes"|"no" (components.schemas.autoDeploy), not a
	// JSON boolean — a client generated from Render's OpenAPI spec (e.g. the
	// official CLI) fails to unmarshal a bool here.
	AutoDeploy string `json:"autoDeploy"`
	// LinkedEnvGroupIDs is a bex extension: the linked environment groups in
	// PRECEDENCE order (last wins a key or secret-file collision): the most
	// recently created group last, as Render resolves it (w4/m355). Render's
	// service object carries no such list — see AppView.LinkedEnvGroupIDs and
	// docs/ADR018-render-parity.md.
	LinkedEnvGroupIDs []string `json:"linkedEnvGroupIds,omitempty"`
	// AutoDeployTrigger is Render's newer representation of the same Auto-Deploy
	// toggle (components.schemas.autoDeployTrigger): "off"|"commit"|"checksPass",
	// from spec.autoDeploy and spec.autoDeployTrigger (core.RenderAutoDeployTrigger; checksPass
	// since w1/m181). Emitted alongside the legacy string enum so both Render API
	// generations read it.
	AutoDeployTrigger string `json:"autoDeployTrigger"`
	// PushDeliveryMethod is a bex extension (no Render counterpart): whether a
	// push can actually reach bex for THIS repo, which the AutoDeploy setting
	// above cannot express. Omitted on projections that don't compute it — see
	// pushdelivery.go.
	PushDeliveryMethod string `json:"pushDeliveryMethod,omitempty"`
	// NotifyOnFail is Render's per-service deploy-failure notification override
	// (spec.notifyOnFail): default | notify | ignore. Required on Render's
	// service object (never omitted) — docs/render-artifacts/notify-on-fail.md.
	NotifyOnFail        string `json:"notifyOnFail"`
	NotificationsToSend string `json:"notificationsToSend"`
	// PreviewNotificationsEnabled is a bex extension, like NotificationsToSend:
	// the rest of the service's notification override (w9/112). Omitted at
	// its default, so only a service whose override says "false" carries it.
	PreviewNotificationsEnabled string `json:"previewNotificationsEnabled,omitempty"`
	// HealthCheckPath is the HTTP path the ReadinessProbe pings (w1/m23/t001);
	// empty means the default "/". Render's healthCheckPath field.
	HealthCheckPath string `json:"healthCheckPath,omitempty"`
	// NOTE: neither renderSubdomainPolicy nor the inbound IP allowlist is a
	// top-level service field. Render's schema declares both inside serviceDetails
	// (webServiceDetails / staticSiteDetails only) and not on the top-level
	// service object at all, so both are emitted from renderServiceDetails(), not
	// here — see the renderSubdomainPolicy and ipAllowList blocks there
	// (renderSubdomainPolicy w6/m130, ipAllowList w6/m106).
}

type renderRegistryCredentialSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type renderOwner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Type  string `json:"type"`
}

// renderAutoscaling is the nested autoscaling object on a service list/detail
// payload. It uses bex's GraphQL/MCP dialect (minInstances / targetCPUPercent)
// — deliberate: the nested service shape is a bex extension over Render's
// service schema. The dedicated PUT/GET …/autoscaling subresource uses
// renderAutoscalingConfig (Render's pinned OpenAPI: min/max/criteria) instead.
type renderAutoscaling struct {
	Enabled             bool   `json:"enabled"`
	MinInstances        int32  `json:"minInstances"`
	MaxInstances        int32  `json:"maxInstances"`
	TargetCPUPercent    *int32 `json:"targetCPUPercent,omitempty"`
	TargetMemoryPercent *int32 `json:"targetMemoryPercent,omitempty"`
}

// renderAutoscalingConfig is Render's PUT /services/{id}/autoscaling request
// and response body (pinned OpenAPI: required enabled/min/max/criteria).
type renderAutoscalingConfig struct {
	Enabled  bool                      `json:"enabled"`
	Min      int32                     `json:"min"`
	Max      int32                     `json:"max"`
	Criteria renderAutoscalingCriteria `json:"criteria"`
}

// renderAutoscalingRead is the autoscaling bex reads back (GET/PUT
// …/autoscaling, and serviceDetails.autoscaling while it is on): Render's
// body plus the bex extension metricsUnavailable, present only while
// autoscaling is paused because the service's utilization cannot be read
// (w4/m364). It is a response type only, so a request carrying the field is
// still refused.
type renderAutoscalingRead struct {
	renderAutoscalingConfig
	MetricsUnavailable bool `json:"metricsUnavailable,omitempty"`
}

type renderAutoscalingCriteria struct {
	CPU    renderAutoscalingCriterion `json:"cpu"`
	Memory renderAutoscalingCriterion `json:"memory"`
}

type renderAutoscalingCriterion struct {
	Enabled    bool `json:"enabled"`
	Percentage int  `json:"percentage"`
}

// split is the criterion's percentage as a target when it is on, else as the
// percentage kept for it turned off.
func (c renderAutoscalingCriterion) split() (target, disabled *int32) {
	p := int32(c.Percentage)
	if c.Enabled {
		return &p, nil
	}
	return nil, &p
}

// renderAutoscalingCriterionFrom is split's inverse: an unset percentage
// reads 0.
func renderAutoscalingCriterionFrom(target, disabled *int32) renderAutoscalingCriterion {
	switch {
	case target != nil:
		return renderAutoscalingCriterion{Enabled: true, Percentage: int(*target)}
	case disabled != nil:
		return renderAutoscalingCriterion{Percentage: int(*disabled)}
	default:
		return renderAutoscalingCriterion{}
	}
}

// setAutoscalingRequestFromRender maps the Render wire body onto the shared
// SetAutoscalingRequest used by GraphQL/MCP/Blueprint. enabled:false means
// disable (caller should DeleteAutoscaling); ok is false in that case. A
// criterion turned off still names its percentage, which Render keeps and
// reads back (w9/111).
func setAutoscalingRequestFromRender(body renderAutoscalingConfig) (SetAutoscalingRequest, bool, error) {
	if !body.Enabled {
		return SetAutoscalingRequest{}, false, nil
	}
	req := SetAutoscalingRequest{
		MinInstances: body.Min,
		MaxInstances: body.Max,
	}
	req.TargetCPUPercent, req.DisabledCPUPercent = body.Criteria.CPU.split()
	req.TargetMemoryPercent, req.DisabledMemoryPercent = body.Criteria.Memory.split()
	if req.TargetCPUPercent == nil && req.TargetMemoryPercent == nil {
		return SetAutoscalingRequest{}, true, fmt.Errorf(
			"%w: at least one of criteria.cpu or criteria.memory must have enabled:true",
			core.ErrBadRequest,
		)
	}
	return req, true, nil
}

func renderAutoscalingConfigFromView(v AutoscalingView) renderAutoscalingRead {
	out := renderAutoscalingConfig{
		Enabled: v.Enabled,
		Min:     v.MinInstances,
		Max:     v.MaxInstances,
		Criteria: renderAutoscalingCriteria{
			CPU:    renderAutoscalingCriterionFrom(v.TargetCPUPercent, v.DisabledCPUPercent),
			Memory: renderAutoscalingCriterionFrom(v.TargetMemoryPercent, v.DisabledMemoryPercent),
		},
	}
	return renderAutoscalingRead{renderAutoscalingConfig: out, MetricsUnavailable: v.MetricsUnavailable}
}

// serviceWithCursor is components.schemas.serviceWithCursor — the list-item
// envelope. Render's GET /v1/services returns an array of these.
type serviceWithCursor struct {
	Service renderService `json:"service"`
	Cursor  string        `json:"cursor"`
}

// serviceAndDeploy is components.schemas.serviceAndDeploy — the envelope
// Render's POST /v1/services (create) returns, verified against the
// render-oss/cli generated client (ServiceAndDeploy: {deployId?, service?}). A
// client that unwraps `.service` from the create response (the official CLI's
// ServiceRepo.CreateService does exactly this) breaks against a bare service
// object. DeployID is omitted when no control-plane store is active (no deploy
// row is minted without a store) — an honest subset, never a wrong value.
type serviceAndDeploy struct {
	Service  renderService `json:"service"`
	DeployID string        `json:"deployId,omitempty"`
}

// renderServiceInstance is the official CLI's serviceInstance wire shape.
type renderServiceInstance struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
}

// yesNoEnum renders Render's autoDeploy bool as its wire enum ("yes"/"no").
func yesNoEnum(autoDeploy bool) string {
	if autoDeploy {
		return "yes"
	}
	return "no"
}

func toRenderService(a AppView) renderService {
	return toRenderServiceWithMetadata(a, resourcemeta.Config{})
}

func toRenderServiceWithMetadata(a AppView, metadata resourcemeta.Config) renderService {
	publicID := a.ID
	if publicID == "" {
		publicID = a.Name // hand-applied/store-less compatibility
	}
	svcType := effectiveType(a.Type) // defensive; view() already defaults this
	// The view's region is the service's own (resourcemeta.ResourceRegion,
	// w9/105); a view built without one reads oregon, as a resource that
	// records none does (resourcemeta.LegacyRegion).
	region := resourcemeta.EffectiveRegion(a.Region)
	dashboardURL := metadata.DashboardURL(resourcemeta.ServiceDashboardRoute(svcType), publicID)
	if dashboardURL == "" {
		dashboardURL = a.DashboardURL
	}
	registryCredentialID := ""
	if a.RegistryCredentialID != nil {
		registryCredentialID = *a.RegistryCredentialID
	}
	return renderService{
		ID:                        publicID,
		Name:                      renderServiceName(a),
		ImmutableName:             a.Name,
		Slug:                      a.Slug,
		DisplayName:               a.DisplayName,
		Type:                      svcType,
		Suspended:                 core.SuspendedEnum(a.Suspended),
		DashboardURL:              dashboardURL,
		CreatedAt:                 a.CreatedAt,
		UpdatedAt:                 a.UpdatedAt,
		ServiceDetails:            renderServiceDetails(a, svcType, region),
		ImagePath:                 a.SourceImage,
		RegistryCredentialID:      registryCredentialID,
		Suspenders:                a.Suspenders(),
		OwnerID:                   a.OwnerID,
		ProjectID:                 a.ProjectID,
		EnvironmentID:             a.EnvironmentID,
		BlueprintID:               a.BlueprintID,
		Phase:                     a.Phase,
		UndeployedChanges:         a.UndeployedChanges,
		UndeployedChangesApplying: a.UndeployedChangesApplying,
		UndeployedChangesReason:   a.UndeployedChangesReason,
		ServingImage:              a.ServingImage,
		PublicRoutingNotice:       a.PublicRoutingNotice,
		Replicas:                  a.Replicas,
		Revision:                  a.Revision,
		URLs:                      a.URLs,
		Schedule:                  a.Schedule,
		Command:                   a.Command,
		Runs:                      a.Runs,
		LastSuccessfulRunAt:       a.LastSuccessfulRunAt,
		NextRunAt:                 a.NextRunAt,
		IdleTTLSeconds:            a.IdleTTLSeconds,
		RootDir:                   a.RootDir,
		BuildFilter:               a.BuildFilter,
		Repo:                      a.Repo,
		Branch:                    a.Branch,
		BuildSourceID:             a.BuildSourceID,
		Autoscaling:               toRenderAutoscaling(a.Autoscaling),
		AutoDeploy:                yesNoEnum(a.AutoDeploy),
		LinkedEnvGroupIDs:         a.LinkedEnvGroupIDs,
		AutoDeployTrigger:         a.AutoDeployTrigger,
		PushDeliveryMethod:        a.PushDeliveryMethod,
		NotifyOnFail:              a.NotifyOnFail,
		NotificationsToSend:       a.NotificationsToSend,
		HealthCheckPath:           a.HealthCheckPath,

		PreviewNotificationsEnabled: previewNotificationsOverride(a.PreviewNotificationsEnabled),
	}
}

// renderDefaultBuildPlan is Render's default build plan (its buildPlan enum:
// starter, performance), the only one bex offers. Every member of Render's
// serviceDetails union requires the field (w4/626).
const renderDefaultBuildPlan = "starter"

// renderServiceDetails builds Render's serviceDetails map. Most keys are plain
// omit-when-empty strings and travel through the table; the rest carry a
// type-specific condition or a nested shape Render specifies exactly.
func renderServiceDetails(a AppView, svcType, region string) map[string]any {
	details := map[string]any{"buildPlan": renderDefaultBuildPlan}
	// numInstances is required on Render's web, private and worker members,
	// the instance-bearing types autoscaling applies to, and absent from the
	// cron and static ones: a cron job runs nothing between runs and a static
	// site has no instances (w4/606).
	if appv1alpha1.TypeSupportsScaling(svcType) {
		details["numInstances"] = int(a.Replicas)
	}
	// The port is published for the types that have one, beside the
	// internalAddress whose `<slug>:<port>` suffix used to be the only place a
	// caller could read it (w4/m121).
	if a.Port > 0 {
		details["port"] = int(a.Port)
	}
	// openPorts is required on Render's webServiceDetails and
	// privateServiceDetails, and absent on every other type (w6/m148).
	if svcType == appv1alpha1.TypeWebService || svcType == renderPrivateService {
		open := make([]any, 0, len(a.OpenPorts))
		for _, p := range a.OpenPorts {
			open = append(open, map[string]any{"port": int(p.Port), "protocol": p.Protocol})
		}
		details["openPorts"] = open
	}
	for _, field := range []struct{ key, value string }{
		// internalAddress is a documented bex extension (ADR041 D4): Render has no
		// such key — a private service's address is its `url`, and a web service's
		// is derived from slug + port — so agents and scripts get it on both.
		{"internalAddress", a.InternalAddress},
		{"plan", a.Plan}, // webServiceDetails.plan (render-public-api-1.json)
		{"sshAddress", a.SSHAddress},
		{"region", region},
		{"schedule", a.Schedule},                       // cronJobDetails.schedule (render-public-api-1.json)
		{"command", a.Command},                         // cronJobDetails.command (render-public-api-1.json)
		{"lastSuccessfulRunAt", a.LastSuccessfulRunAt}, // cronJobDetails.lastSuccessfulRunAt
		{"nextRunAt", a.NextRunAt},                     // bex extension: next scheduled cron run (computed)
		{"publishPath", a.PublishPath},                 // staticSiteDetails.publishPath (render-public-api-1.json)
		{"preDeployCommand", a.PreDeployCommand},       // webServiceDetails.preDeployCommand (w1/m33)
		{"initialDeployHook", a.InitialDeployHook},     // w2/m45: blueprint-only one-time first-deploy command
	} {
		if field.value != "" {
			details[field.key] = field.value
		}
	}
	// healthCheckPath is required on Render's webServiceDetails, so a web
	// service states an unset path as "" (w4/626). No other type's details
	// carry the field (w8/406).
	if svcType == renderWebService {
		details["healthCheckPath"] = a.HealthCheckPath
	}
	// Render's serviceDetails carries the public URL for web_service/static_site
	// and, for private_service, the internal `<slug>:<port>` with no scheme
	// (every private-service recording in Render's Terraform provider,
	// docs/render-artifacts/service-addresses.md §3; its pinned
	// privateServiceDetails requires it). The view's URL is public-only, so a
	// private service reads its internal address, `<slug>:10000` before its
	// image's ports are discovered, as Render's create answers (w9/104).
	if svcType == renderPrivateService {
		if a.InternalAddress != "" {
			details["url"] = a.InternalAddress
		}
	} else if a.URL != "" {
		details["url"] = a.URL
	}
	if a.Runtime != "" {
		details["runtime"] = a.Runtime
		details["env"] = a.Runtime // deprecated Render response field, still required by its schema
	}
	if specific, ok := envSpecificDetails(a, svcType); ok {
		details["envSpecificDetails"] = specific
	}
	if svcType == appv1alpha1.TypeStaticSite {
		details["buildCommand"] = a.BuildCommand
	}
	if a.MaxShutdownDelaySeconds > 0 {
		// Render places this on web/private/background-worker serviceDetails.
		// view() supplies the shared Render/Kubernetes default (30) when the CR
		// pointer is unset, so legacy services read back exactly like Render.
		details["maxShutdownDelaySeconds"] = a.MaxShutdownDelaySeconds
	}
	if a.CacheProfile != "" {
		details["cache"] = map[string]any{"profile": a.CacheProfile} // w5/m151
	}
	// Render's web, private and worker serviceDetails carry the policy in the
	// PUT …/autoscaling shape (w4/596), mapped as GET …/autoscaling maps it so
	// the two reads agree. Omitted unless autoscaling is on: after DELETE
	// …/autoscaling, Render's reads carry no key, and its Terraform provider
	// reads any key as a configured policy (w9/123). The settings a disable
	// keeps (w4/597) still read on GET …/autoscaling, GraphQL and MCP
	// get_autoscaling.
	if a.Autoscaling != nil && a.Autoscaling.Enabled && appv1alpha1.TypeSupportsScaling(svcType) {
		details["autoscaling"] = renderAutoscalingConfigFromView(*a.Autoscaling)
	}
	// Render's web, private, worker and static serviceDetails always carry
	// the preview settings; its cron details have none. bex builds no
	// previews and refuses every value but off on create and PATCH
	// (unsupportedPreviewsField), so each read states Render's off. Render's
	// Terraform provider stores previews.generation from the read, and a null
	// after a configured "off" aborts the apply (w9/129).
	switch svcType {
	case renderWebService, renderPrivateService, appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeStaticSite:
		details["previews"] = map[string]any{"generation": "off"}
		details["pullRequestPreviewsEnabled"] = "no" // deprecated, still read
	}
	if svcType == renderWebService {
		// Render's maintenanceMode is required on webServiceDetails (never
		// omitted), unlike the mostly-optional fields above — docs/render-
		// artifacts/maintenance-mode.md.
		details["maintenanceMode"] = map[string]any{
			"enabled": a.MaintenanceMode.Enabled,
			"uri":     a.MaintenanceMode.URI,
		}
	}
	// Render's schema puts the attached disk inside serviceDetails (its
	// `serviceDisk`), not beside it — so a Render client reads
	// serviceDetails.disk and finds nothing if it is only on the sibling view
	// (ADR082 D6; the omission was caught by the w1/m86 parity audit). Omitted
	// entirely when the service has no disk, like every optional field above.
	if a.Disk != nil {
		details["disk"] = map[string]any{
			"name":      a.Disk.Name,
			"mountPath": a.Disk.MountPath,
			"sizeGB":    a.Disk.SizeGB,
		}
	}
	// Render's schema puts the inbound ipAllowList INSIDE serviceDetails — on
	// webServiceDetails/staticSiteDetails only; private/worker/cron omit the
	// property entirely (render-public-api-1.json) — as [{cidrBlock,
	// description}], NOT beside it. A Render REST/MCP client reads
	// serviceDetails.ipAllowList and finds nothing if the value is only on the
	// sibling top-level view (the identical nesting-level omission the w1/m86
	// disk audit caught; w6/m106). The create/PATCH decode already reads this
	// nested location (rest.go decodeIPAllowList), so emitting it here closes a
	// read/write asymmetry. Gated to the two ingress types, and always present
	// on them: [] is a blocked service and an untouched one reads Render's
	// default rule (core.ServiceAllowList, w8/m157, w8/284), so the key must
	// not be dropped when empty.
	if a.IPAllowList != nil && appv1alpha1.TypePubliclyRoutable(svcType) {
		details["ipAllowList"] = slices.Clone(a.IPAllowList)
	}
	// ipAllowListProxiedDomains is a bex extension beside the field it warns
	// about (w1/m171; Render has no counterpart): the custom domains on which
	// that allowlist sees Cloudflare's edge, not the client. Omitted when empty
	// or not computed, so every other response stays byte-identical.
	if len(a.IPAllowListProxiedDomains) > 0 && appv1alpha1.TypePubliclyRoutable(svcType) {
		details["ipAllowListProxiedDomains"] = append([]string(nil), a.IPAllowListProxiedDomains...)
	}
	// Render declares renderSubdomainPolicy only on webServiceDetails/
	// staticSiteDetails — the platform subdomain is a property only a routable
	// type HAS. private/worker/cron omit it entirely (render-public-api-1.json),
	// and it is never a top-level service field (the top-level `service` schema
	// has no such property) — the identical nesting-level omission the w1/m86
	// disk and w6/m106 ipAllowList audits caught. Gated to the two ingress types
	// here at the emission site; view() also empties it for the rest so GraphQL's
	// flat field agrees with this omission (w6/m130).
	if a.RenderSubdomainPolicy != "" && appv1alpha1.TypePubliclyRoutable(svcType) {
		details["renderSubdomainPolicy"] = a.RenderSubdomainPolicy
	}
	return details
}

// envSpecificDetails mirrors Render's runtime-keyed envSpecificDetails: the
// docker shape for a Dockerfile build and a prebuilt image, the buildpack shape
// for a native runtime. Absent only for a runtime-less App, which names no
// member to report.
//
// A prebuilt "image" runtime reads Render's docker shape with empty build
// fields, as every image-backed service in Render's Terraform provider
// recordings answers: dockerCommand ("" when none), dockerContext "",
// dockerfilePath "", and preDeployCommand when set. The pinned CLI clones a
// web/private/worker pre-deploy command only from this block (w2/042) and an
// image service's Docker Command reads back here (w4/209); Render's own
// Terraform provider reads an image service's start command through
// AsDockerDetails and fails on a missing block.
func envSpecificDetails(a AppView, svcType string) (map[string]any, bool) {
	if a.Runtime == "" {
		return nil, false
	}
	if a.Runtime == "docker" || a.Runtime == "image" {
		// A cron stores its command in spec.Command, not spec.StartCommand
		// (SetCommands folds it there), so projecting StartCommand reported an
		// empty dockerCommand for every docker cron that had a perfectly good
		// one — making `services update --cron-command` look like a no-op it
		// had not performed, and `create --from` clone an empty command
		// (w9/m165). The native branch below already folds the same way.
		dockerCommand := a.StartCommand
		if svcType == appv1alpha1.TypeCronJob {
			dockerCommand = a.Command
		}
		// An image has no build, so its build fields are Render's empty strings,
		// and its credential is the top-level registryCredential.
		docker := map[string]any{"dockerCommand": dockerCommand, "dockerContext": "", "dockerfilePath": ""}
		if a.Runtime == "docker" {
			docker["dockerContext"] = cmp.Or(a.DockerContext, ".")
			docker["dockerfilePath"] = cmp.Or(a.DockerfilePath, "./Dockerfile")
			if a.RegistryCredentialID != nil && *a.RegistryCredentialID != "" {
				docker["registryCredentialId"] = *a.RegistryCredentialID
			}
		}
		if svcType == appv1alpha1.TypeCronJob {
			// A cron's command is canonically runtime-independent on the wire:
			// the pinned client writes it as envSpecificDetails.startCommand for
			// EVERY runtime (its cron builder has no docker branch) and reads it
			// back the same way — `create --from` resolves a cron's command
			// through AsNativeEnvironmentDetails().StartCommand only
			// (pkg/service/clone.go:143,328-334). Emitting the docker spelling
			// alone therefore round-trips through bex's own surfaces but clones
			// as empty through the client. Emit both: dockerCommand for the
			// runtime-keyed readers (dashboard, blueprint generation), and
			// startCommand for the client that actually re-sends it (w9/m165).
			docker["startCommand"] = dockerCommand
		}
		if a.PreDeployCommand != "" {
			docker["preDeployCommand"] = a.PreDeployCommand
		}
		return docker, true
	}
	// A cron's command override runs in place of its native start command,
	// so it is what the cron runs when set (w8/m69).
	startCommand := a.StartCommand
	if svcType == appv1alpha1.TypeCronJob && a.Command != "" {
		startCommand = a.Command
	}
	return map[string]any{
		"buildCommand":     a.BuildCommand,
		"startCommand":     startCommand,
		"preDeployCommand": a.PreDeployCommand,
	}, true
}

func toRenderAutoscaling(as *AutoscalingView) *renderAutoscaling {
	if as == nil {
		return nil
	}
	return &renderAutoscaling{
		Enabled:             as.Enabled,
		MinInstances:        as.MinInstances,
		MaxInstances:        as.MaxInstances,
		TargetCPUPercent:    as.TargetCPUPercent,
		TargetMemoryPercent: as.TargetMemoryPercent,
	}
}

func ownerToRender(owner resourcemeta.Owner) *renderOwner {
	if !owner.Available() {
		return nil
	}
	return &renderOwner{ID: owner.ID, Name: owner.Name, Email: owner.Email, Type: owner.Type}
}

// renderService projects metadata shared by REST/GraphQL/MCP without adding
// REST-only nested owner structure.
func (s *Service) renderService(a AppView) renderService {
	return toRenderServiceWithMetadata(a, s.Metadata)
}

// renderServices enriches a page of services through one registry-credential
// batch query, one read per linked build source (linkedBuildView), metadata
// projection, and per-service disk id lookup — plus one owner batch lookup when
// includeOwner is true (REST includes nested owner; MCP omits it to match
// Render's pinned MCP result contract).
func (s *Service) renderServices(ctx context.Context, apps []AppView, includeOwner bool) []renderService {
	var owners map[string]resourcemeta.Owner
	if includeOwner {
		ownerIDs := make([]string, 0, len(apps))
		for _, app := range apps {
			ownerIDs = append(ownerIDs, app.OwnerID)
		}
		owners = resourcemeta.ResolveOwners(ctx, s.Owners, ownerIDs)
	}
	credNames := s.resolveCredentialNames(ctx, apps)
	carriers := map[string]*appv1alpha1.App{}
	out := make([]renderService, 0, len(apps))
	for _, app := range apps {
		rendered := s.renderService(s.linkedBuildView(ctx, app, carriers))
		if owner, ok := owners[app.OwnerID]; ok {
			rendered.Owner = ownerToRender(owner)
		}
		if app.RegistryCredentialID != nil && *app.RegistryCredentialID != "" {
			id := *app.RegistryCredentialID
			if name, ok := credNames[id]; ok {
				rendered.RegistryCredential = &renderRegistryCredentialSummary{ID: id, Name: name}
			}
		}
		s.addServiceDiskID(ctx, app, rendered.ServiceDetails)
		out = append(out, rendered)
	}
	return out
}

func (s *Service) restServices(ctx context.Context, apps []AppView) []renderService {
	return s.renderServices(ctx, apps, true)
}

// addServiceDiskID sets Render's serviceDetails.disk.id from the disk's
// control-plane row: the App CR the view is projected from carries the disk's
// shape but not its dsk- id (w3/053). A read failure leaves the id out.
func (s *Service) addServiceDiskID(ctx context.Context, app AppView, details map[string]any) {
	disk, ok := details["disk"].(map[string]any)
	if !ok || s.Store == nil {
		return
	}
	rows, err := s.Store.ListDisks(ctx, app.OwnerID, app.ID)
	if err != nil || len(rows) == 0 {
		return
	}
	disk["id"] = rows[0].ID
}

// resolveCredentialNames collects the unique credential ids from apps and
// resolves them per owning workspace (one IN(…) batch per workspace, not per
// app). Grouping by each App's OwnerID keeps the lookup workspace-scoped — a
// credential id is only ever resolved against the workspace of the App that
// references it, so display enrichment can never reach across tenants. In
// practice a render is single-workspace, so this is one query.
func (s *Service) resolveCredentialNames(ctx context.Context, apps []AppView) map[string]string {
	if s.RegistryCreds == nil {
		return nil
	}
	seen := make(map[string]struct{})
	byWorkspace := make(map[string][]string)
	for _, app := range apps {
		if app.RegistryCredentialID == nil || *app.RegistryCredentialID == "" {
			continue
		}
		id := *app.RegistryCredentialID
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		byWorkspace[app.OwnerID] = append(byWorkspace[app.OwnerID], id)
	}
	if len(byWorkspace) == 0 {
		return nil
	}
	out := make(map[string]string)
	for workspaceID, ids := range byWorkspace {
		for id, name := range s.RegistryCreds.ResolveCredentialNames(ctx, workspaceID, ids) {
			out[id] = name
		}
	}
	return out
}

func (s *Service) restService(ctx context.Context, app AppView) renderService {
	return s.restServices(ctx, []AppView{app})[0]
}

// renderServiceName maps bex's immutable public name + mutable display label
// onto Render's contract, where service.name itself is mutable. The typed id
// remains stable and continues to address the App CR through LabelAppID.
func renderServiceName(a AppView) string {
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return a.Name
}

// renderCronJobRun mirrors Render's cronJobRun schema. triggeredBy/canceledBy
// name the users who triggered and canceled the run by email (w4/631); a
// scheduled run and a run nobody canceled omit them.
type renderCronJobRun struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	StartedAt   string `json:"startedAt,omitempty"`
	FinishedAt  string `json:"finishedAt,omitempty"`
	TriggeredBy string `json:"triggeredBy,omitempty"`
	CanceledBy  string `json:"canceledBy,omitempty"`
}

func toRenderCronJobRun(run CronRunView) renderCronJobRun {
	return renderCronJobRun{
		ID: run.ID, Status: run.Status,
		StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
		TriggeredBy: run.TriggeredBy, CanceledBy: run.CanceledBy,
	}
}

// cronJobRunWithCursor is the standard Render list-item envelope. Render's
// current public spec does not expose this historical list route; bex keeps the
// milestone's first-class list as a documented extension using Render's normal
// {resource,cursor} grammar.
type cronJobRunWithCursor struct {
	CronJobRun renderCronJobRun `json:"cronJobRun"`
	Cursor     string           `json:"cursor"`
}

func toCronJobRunList(runs []CronRunView) []cronJobRunWithCursor {
	out := make([]cronJobRunWithCursor, 0, len(runs))
	for _, run := range runs {
		out = append(out, cronJobRunWithCursor{CronJobRun: toRenderCronJobRun(run), Cursor: run.ID})
	}
	return out
}

// toRenderRoutes / toRenderHeaders keep MCP's bare rule shapes (type/source/
// destination, path/name/value) and only normalize an empty list to `[]`. REST
// answers Render's id-bearing objects instead (toRenderRouteObjects).
func toRenderRoutes(routes []StaticRouteView) []StaticRouteView {
	if routes == nil {
		return []StaticRouteView{}
	}
	return routes
}

func toRenderHeaders(headers []StaticHeaderView) []StaticHeaderView {
	if headers == nil {
		return []StaticHeaderView{}
	}
	return headers
}

// StaticRouteRule / StaticHeaderRule (aliased internally as renderRoute /
// renderHeader) are Render's `route` and `header` REST objects (w8/062): the
// stored rule plus its canonical derived id and, for routes, its 0-based
// priority (the list index, the order rules apply in).
type StaticRouteRule struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Priority    int    `json:"priority"`
}

type StaticHeaderRule struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type (
	renderRoute  = StaticRouteRule
	renderHeader = StaticHeaderRule
)

// routeWithCursor / headerWithCursor are Render's list-item envelopes; the
// cursor is the rule id.
type routeWithCursor struct {
	Route  renderRoute `json:"route"`
	Cursor string      `json:"cursor"`
}

type headerWithCursor struct {
	Header renderHeader `json:"header"`
	Cursor string       `json:"cursor"`
}

// withRuleIDs maps rules to their Render objects, giving each an id derived
// from the service, the rule's content and its occurrence ordinal among
// identical rules: stable across a no-op re-PUT and a reorder, distinct for
// duplicates. build receives the rule, its id and its index (route priority).
func withRuleIDs[V, O any](kind id.Kind, serviceID string, rules []V, content func(V) []string, build func(V, string, int) O) []O {
	seen := make(map[string]int, len(rules))
	out := make([]O, len(rules))
	for i, rule := range rules {
		key := strings.Join(content(rule), "\x00")
		out[i] = build(rule, id.Derive(kind, serviceID, key, strconv.Itoa(seen[key])), i)
		seen[key]++
	}
	return out
}

func toRenderRouteObjects(serviceID string, routes []StaticRouteView) []renderRoute {
	return withRuleIDs(id.StaticRoute, serviceID, routes,
		func(r StaticRouteView) []string { return []string{r.Type, r.Source, r.Destination} },
		func(r StaticRouteView, ruleID string, i int) renderRoute {
			return renderRoute{ID: ruleID, Type: r.Type, Source: r.Source, Destination: r.Destination, Priority: i}
		})
}

func toRenderHeaderObjects(serviceID string, headers []StaticHeaderView) []renderHeader {
	return withRuleIDs(id.StaticHeader, serviceID, headers,
		func(h StaticHeaderView) []string { return []string{h.Path, h.Name, h.Value} },
		func(h StaticHeaderView, ruleID string, _ int) renderHeader {
			return renderHeader{ID: ruleID, Path: h.Path, Name: h.Name, Value: h.Value}
		})
}

func (s *Service) restServiceList(ctx context.Context, apps []AppView, cursorOf func(AppView) string) []serviceWithCursor {
	rendered := s.restServices(ctx, apps)
	out := make([]serviceWithCursor, 0, len(apps))
	for i, app := range apps {
		out = append(out, serviceWithCursor{Service: rendered[i], Cursor: cursorOf(app)})
	}
	return out
}
