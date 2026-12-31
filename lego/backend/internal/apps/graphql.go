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
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/managedoidc"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// graphql.go is the GraphQL fragment, matching the operation names Render's
// dashboard uses (captured live): query server(id) / services; mutations
// suspendService(id) / resumeService(id) / restartServer(id); type Service with
// the string `suspended` enum. Every resolver delegates to the Service — the
// schema is presentation, the behavior is shared with REST and MCP.

// autoscalingGQLType renders AutoscalingView — the per-service autoscaling
// config backed by spec.autoscaling (Render's Scaling tab shape).
var autoscalingGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Autoscaling",
	Fields: graphql.Fields{
		"enabled":             gqlutil.BoolField(func(a AutoscalingView) any { return a.Enabled }),
		"minInstances":        gqlutil.IntField(func(a AutoscalingView) any { return a.MinInstances }),
		"maxInstances":        gqlutil.IntField(func(a AutoscalingView) any { return a.MaxInstances }),
		"targetCPUPercent":    gqlutil.IntField(func(a AutoscalingView) any { return a.TargetCPUPercent }),
		"targetMemoryPercent": gqlutil.IntField(func(a AutoscalingView) any { return a.TargetMemoryPercent }),
		// The percentage kept for a criterion turned off, which Render's REST
		// reads back in criteria.{cpu,memory}.percentage (w9/111).
		"disabledCPUPercent":    gqlutil.IntField(func(a AutoscalingView) any { return a.DisabledCPUPercent }),
		"disabledMemoryPercent": gqlutil.IntField(func(a AutoscalingView) any { return a.DisabledMemoryPercent }),
		// bex extension (w4/m364): autoscaling is on but holds the instance
		// count because the service's utilization cannot be read.
		"metricsUnavailable": gqlutil.BoolField(func(a AutoscalingView) any { return a.MetricsUnavailable }),
	},
})

// serverPortGQLType is Render's serverPort: an open port and its protocol.
var serverPortGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServerPort",
	Fields: graphql.Fields{
		"port":     gqlutil.IntField(func(p ServerPortView) any { return p.Port }),
		"protocol": gqlutil.StrField(func(p ServerPortView) any { return p.Protocol }),
	},
})

// staticRouteGQLType / staticHeaderGQLType render a static_site's edge rules
// (Render's route and header objects, including deterministic rte-/hdr- ids and
// 0-based route priority); the *Input variants are their mutation inputs
// (setStaticRoutes/setStaticHeaders and createService).
var staticRouteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "StaticRoute",
	Fields: graphql.Fields{
		"id":          gqlutil.ReqStrField(func(r StaticRouteRule) any { return r.ID }),
		"type":        gqlutil.StrField(func(r StaticRouteRule) any { return r.Type }),
		"source":      gqlutil.StrField(func(r StaticRouteRule) any { return r.Source }),
		"destination": gqlutil.StrField(func(r StaticRouteRule) any { return r.Destination }),
		"priority":    gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(r StaticRouteRule) any { return r.Priority }),
	},
})

var staticHeaderGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "StaticHeader",
	Fields: graphql.Fields{
		"id":    gqlutil.ReqStrField(func(h StaticHeaderRule) any { return h.ID }),
		"path":  gqlutil.StrField(func(h StaticHeaderRule) any { return h.Path }),
		"name":  gqlutil.StrField(func(h StaticHeaderRule) any { return h.Name }),
		"value": gqlutil.StrField(func(h StaticHeaderRule) any { return h.Value }),
	},
})

var staticRouteInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "StaticRouteInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"type":        &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"source":      &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"destination": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

var staticHeaderInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "StaticHeaderInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"path":  &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"name":  &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"value": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

// buildFilterGQLType renders Render's Build Filters object (spec.buildFilter);
// buildFilterInputType is its mutation input (createService + setBuildFilter).
var buildFilterGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildFilter",
	Fields: graphql.Fields{
		"paths":        gqlutil.StrsField(func(f BuildFilterView) any { return f.Paths }),
		"ignoredPaths": gqlutil.StrsField(func(f BuildFilterView) any { return f.IgnoredPaths }),
	},
})

var buildFilterInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BuildFilterInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"paths":        &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.String)},
		"ignoredPaths": &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.String)},
	},
})

var secretFileInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "SecretFileInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":    &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"content": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

// maintenanceModeGQLType renders Render's maintenanceMode object
// (spec.maintenanceMode): {enabled, uri}; maintenanceModeInputType is its
// mutation input (createService + setMaintenanceMode). Unlike BuildFilter,
// never null — MaintenanceModeView is a value type that's always present
// (zero value == disabled), matching docs/render-artifacts/maintenance-mode.md.
var maintenanceModeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MaintenanceMode",
	Fields: graphql.Fields{
		"enabled": gqlutil.ReqBoolField(func(m MaintenanceModeView) any { return m.Enabled }),
		"uri":     gqlutil.ReqStrField(func(m MaintenanceModeView) any { return m.URI }),
	},
})

var maintenanceModeInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MaintenanceModeInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"enabled": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.Boolean)},
		"uri":     &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

var blueprintEnvVarValueInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BlueprintEnvVarValueInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"serviceType": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"serviceName": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"key":         &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"value":       &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

// gqlMaintenanceModeInput parses a MaintenanceModeInput argument into the
// neutral view. Returns nil when the argument is absent, so create leaves
// maintenanceMode unset (disabled) — same absence convention as
// gqlBuildFilterInput.
func gqlMaintenanceModeInput(args map[string]any, key string) *MaintenanceModeView {
	m, ok := args[key].(map[string]any)
	if !ok {
		return nil
	}
	enabled, _ := m["enabled"].(bool)
	return &MaintenanceModeView{Enabled: enabled, URI: gqlutil.Str(m, "uri")}
}

// blueprintEnvVarValues decodes GraphQL's list representation into the neutral
// request map used by REST and MCP. A list is necessary because GraphQL has no
// input-map type. Entries carrying serviceName are qualified via
// BlueprintEnvVarValueKey(serviceName, key) so two services sharing a
// sync:false key receive distinct values (w6/195); entries without serviceName
// stay bare keys for backward compatibility. serviceType, one of
// ManualEnvVarServiceTypes, tells a service from a build source of its name:
// without it the value answers both (w8-routine/607). Duplicate entries for the
// same target key are rejected rather than making a secret's winner depend on
// input ordering.
func blueprintEnvVarValues(raw any) (map[string]string, error) {
	entries, ok := raw.([]any)
	if !ok || len(entries) == 0 {
		return nil, nil
	}
	values := make(map[string]string, len(entries))
	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: envVarValues entries must contain key and value", core.ErrBadRequest)
		}
		serviceName := gqlutil.Str(entry, "serviceName")
		key, _ := entry["key"].(string)
		value, _ := entry["value"].(string)
		if key == "" {
			return nil, fmt.Errorf("%w: envVarValues key is required", core.ErrBadRequest)
		}
		mapKey := key
		if serviceName != "" {
			mapKey = BlueprintEnvVarValueKey(serviceName, key)
		}
		if serviceType := gqlutil.Str(entry, "serviceType"); serviceType != "" {
			if serviceName == "" {
				return nil, fmt.Errorf("%w: an envVarValues entry with serviceType needs serviceName", core.ErrBadRequest)
			}
			if !slices.Contains(ManualEnvVarServiceTypes, serviceType) {
				return nil, fmt.Errorf("%w: envVarValues serviceType must be one of %s", core.ErrBadRequest, strings.Join(ManualEnvVarServiceTypes, ", "))
			}
			mapKey = manualEnvVarValueKey(ManualEnvVar{ServiceType: serviceType, ServiceName: serviceName, Key: key})
		}
		if _, duplicate := values[mapKey]; duplicate {
			if serviceName != "" {
				return nil, fmt.Errorf("%w: envVarValues contains duplicate key %q for service %q", core.ErrBadRequest, key, serviceName)
			}
			return nil, fmt.Errorf("%w: envVarValues contains duplicate key %q", core.ErrBadRequest, key)
		}
		values[mapKey] = value
	}
	return values, nil
}

// gqlBuildFilterInput parses a BuildFilterInput argument into the neutral view
// (graphql-go delivers the input object as map[string]any and each [String] list
// as []any of strings). Returns nil when the argument is absent, so create leaves
// the filter unset.
func gqlBuildFilterInput(args map[string]any, key string) *BuildFilterView {
	m, ok := args[key].(map[string]any)
	if !ok {
		return nil
	}
	return &BuildFilterView{
		Paths:        gqlutil.StringList(m["paths"]),
		IgnoredPaths: gqlutil.StringList(m["ignoredPaths"]),
	}
}

// gqlObjectList parses a GraphQL list of input objects (graphql-go delivers
// each element as map[string]any). When required is true, an omitted or null
// argument is rejected with ErrBadRequest; non-list values and null/non-object
// elements are always rejected so a malformed bulk write can never silently
// wipe existing rules.
func gqlObjectList[T any](args map[string]any, key string, required bool, parse func(map[string]any) T) ([]T, error) {
	val, present := args[key]
	if !present || val == nil {
		if required {
			return nil, fmt.Errorf("%w: %s is required", core.ErrBadRequest, key)
		}
		return nil, nil
	}
	raw, ok := val.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be a list", core.ErrBadRequest, key)
	}
	out := make([]T, 0, len(raw))
	for i, e := range raw {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: %s[%d] must be an object", core.ErrBadRequest, key, i)
		}
		out = append(out, parse(m))
	}
	return out, nil
}

func gqlRouteInputs(args map[string]any, key string, required bool) ([]StaticRouteView, error) {
	return gqlObjectList(args, key, required, func(m map[string]any) StaticRouteView {
		return StaticRouteView{
			Type:        gqlutil.Str(m, "type"),
			Source:      gqlutil.Str(m, "source"),
			Destination: gqlutil.Str(m, "destination"),
		}
	})
}

func gqlHeaderInputs(args map[string]any, key string, required bool) ([]StaticHeaderView, error) {
	return gqlObjectList(args, key, required, func(m map[string]any) StaticHeaderView {
		return StaticHeaderView{
			Path:  gqlutil.Str(m, "path"),
			Name:  gqlutil.Str(m, "name"),
			Value: gqlutil.Str(m, "value"),
		}
	})
}

func gqlSecretFileInputs(args map[string]any, key string) []core.SecretFile {
	raw, ok := args[key].([]any)
	if !ok {
		return nil
	}
	out := make([]core.SecretFile, 0, len(raw))
	for _, e := range raw {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, core.SecretFile{Name: gqlutil.Str(m, "name"), Content: gqlutil.Str(m, "content")})
	}
	return out
}

// gqlEnvVarInputs resolves through toEnvVars, the one create-time check REST,
// MCP and createBuildSource share (w33/m803). graphql-go leaves a null field out
// of the element map, so a null value is not sent, as on every other surface.
func gqlEnvVarInputs(args map[string]any, key string) ([]appv1alpha1.EnvVar, error) {
	raw, ok := args[key].([]any)
	if !ok {
		return nil, nil
	}
	in := make([]envVarInput, 0, len(raw))
	for _, e := range raw {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		value, valueSet := m["value"].(string)
		generate, _ := m["generateValue"].(bool)
		in = append(in, envVarInput{Key: gqlutil.Str(m, "key"), Value: value, ValueSet: valueSet, GenerateValue: generate})
	}
	return toEnvVars(in)
}

var serviceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Service",
	Fields: graphql.Fields{
		// id is the minted Render-shaped srv-… id (w1/m46, closing ADR020's
		// GraphQL name-as-id deviation) — the same value REST/MCP serve; legacy
		// hand-applied CRs without LabelAppID fall back to the name (publicID).
		// Routing accepts BOTH shapes: every verb funnels through
		// core.Base.AuthorizeApp/GetApp, which resolve LabelAppID first and fall
		// back to LabelServiceName, so pre-flip name URLs keep working.
		"id": gqlutil.StrField(func(a AppView) any { return a.ID }),
		// name is Render's MUTABLE service.name — the human-facing label
		// (displayName when set, else the immutable name), through the ONE shared
		// helper REST/MCP/webhooks already use (renderServiceName). Before w6/m115
		// this read the raw immutable name, so GraphQL disagreed with the other
		// three read surfaces for any renamed service. The immutable, addressable
		// name now lives in `immutableName` (below); `id` addresses too.
		"name":          gqlutil.StrField(func(a AppView) any { return renderServiceName(a) }),
		"immutableName": gqlutil.StrField(func(a AppView) any { return a.Name }),
		// slug is the globally-unique platform-host segment (w4/m19/w4/m20/t002) —
		// distinct from name, which is only workspace-unique.
		"slug":        gqlutil.StrField(func(a AppView) any { return a.Slug }),
		"displayName": gqlutil.StrField(func(a AppView) any { return a.DisplayName }),
		"type":        gqlutil.StrField(func(a AppView) any { return a.Type }),
		"suspended":   gqlutil.StrField(func(a AppView) any { return core.SuspendedEnum(a.Suspended) }),
		// suspenders lists WHO suspended the service (Render's array; w4/014):
		// every holder while suspended (w5/m776), in Render's enum order —
		// "billing" (spent Free instance hours, included bandwidth without a
		// payment method, a Free web service's high egress, or
		// overdue-invoice enforcement), "user" and "stuck_crashlooping"
		// (w2/m253) — and [] otherwise.
		"suspenders": gqlutil.StrsField(func(a AppView) any { return a.Suspenders() }),
		// billingSuspension says what a "billing" suspender is for, in
		// Render's dashboard words: "free_tier_usage_exceeded" (spent Free
		// instance hours), "monthly_quota_exceeded" (included bandwidth
		// without a payment method) or "free_tier_high_egress" (a Free web
		// service's high service-initiated traffic, w5/m777), null otherwise.
		// The dashboard shows Render's banner for each (w3/125); REST and MCP
		// keep Render's suspenders enum, which has only "billing".
		"billingSuspension": gqlutil.OptionalStrField(func(a AppView) any { return a.BillingSuspension }),
		"dashboardUrl":      gqlutil.StrField(func(a AppView) any { return a.DashboardURL }),
		"url":               gqlutil.StrField(func(a AppView) any { return a.URL }),
		// verifiedDomains is Render's field of that name: the hosts the
		// service is served at, which the Logs page's Request host hint names
		// (Render's ServerVerifiedDomains, w4/817).
		"verifiedDomains": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))), func(a AppView) any { return a.VerifiedDomains }),
		// internalAddress is the private-network "<slug>:<port>" for web/private
		// services (empty otherwise) — the dashboard's Service Address / Connect
		// data source; a bex extension (docs/ADR041-service-addresses.md D4).
		"internalAddress": gqlutil.StrField(func(a AppView) any { return a.InternalAddress }),
		// See AppView.Port.
		"port": gqlutil.IntField(func(a AppView) any { return a.Port }),
		// See AppView.ConfiguredPort.
		"configuredPort": gqlutil.IntField(func(a AppView) any { return a.ConfiguredPort }),
		"portConfigured": gqlutil.BoolField(func(a AppView) any { return a.PortConfigured }),
		// See AppView.PortDetected.
		"portDetected": gqlutil.BoolField(func(a AppView) any { return a.PortDetected }),
		// openPorts is every TCP port the stable hostnames serve (Render's
		// serviceDetails.openPorts): null for types without a network address
		// (w6/m148).
		"openPorts": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(serverPortGQLType)), func(a AppView) any {
			if a.OpenPorts == nil {
				return nil // an untyped nil, or graphql-go renders the typed nil slice as []
			}
			return a.OpenPorts
		}),
		// imagePorts: the service's ports come from its image (w4/m243 t010).
		"imagePorts": gqlutil.BoolField(func(a AppView) any { return a.ImagePorts }),
		"createdAt":  gqlutil.StrField(func(a AppView) any { return a.CreatedAt }),
		"updatedAt":  gqlutil.StrField(func(a AppView) any { return a.UpdatedAt }),
		// lastDeployedAt is Render's field of that name, on GraphQL alone as on
		// Render: when a deploy of the service last went live, null when none
		// has. The dashboard's Updated column shows it before updatedAt
		// (w34-routine/595).
		"lastDeployedAt": &graphql.Field{Type: graphql.String, Resolve: lastDeployedAtResolve},
		"region":         gqlutil.StrField(func(a AppView) any { return a.Region }),
		"dataCenter":     gqlutil.DataCenterField(func(a AppView) datacenters.DataCenter { return a.DataCenter }),
		"sshAddress":     gqlutil.StrField(func(a AppView) any { return a.SSHAddress }),
		// bex-native extras.
		"phase": gqlutil.StrField(func(a AppView) any { return a.Phase }),
		// A canceled deploy left saved changes undeployed; they ship with the next
		// deploy (w1/m152 t003). false is the ordinary state.
		"undeployedChanges": gqlutil.BoolField(func(a AppView) any { return a.UndeployedChanges }),
		// Those saved changes are already rolling out (w4/m184).
		"undeployedChangesApplying": gqlutil.BoolField(func(a AppView) any { return a.UndeployedChangesApplying }),
		// Why the flag is set, and the override image when there is one (w4/414).
		"undeployedChangesReason": gqlutil.StrField(func(a AppView) any { return a.UndeployedChangesReason }),
		"servingImage":            gqlutil.StrField(func(a AppView) any { return a.ServingImage }),
		// Why an exposed service has no public address (w7/m79). Empty when it
		// is routed or is not the kind that carries a public URL.
		"publicRoutingNotice": gqlutil.StrField(func(a AppView) any { return a.PublicRoutingNotice }),
		"replicas":            gqlutil.IntField(func(a AppView) any { return a.Replicas }),
		// runningInstances is the live ready instance count for Deployment-backed
		// services (autoscaled count included; 0 when suspended/sleeping/unserved;
		// null for static_site/cron_job/build_source). REST serviceDetails.numInstances
		// stays spec.replicas per Render's OpenAPI contract (w10/m802).
		"runningInstances": gqlutil.IntField(func(a AppView) any {
			if a.RunningInstances == nil {
				return nil
			}
			return int(*a.RunningInstances)
		}),
		"revision": gqlutil.StrField(func(a AppView) any { return a.Revision }),
		// Env vars are nested under the service, Render-dashboard-shaped (captured
		// live: Render's `serviceEnvVarKeys` reads `service{ envVarKeys{ id key } }`):
		// envVarKeys lists keys only; envVar(key) fetches one variable's value on
		// demand ("Show secret"). Resolved through the core.EnvVarReader the root
		// injects — the secrets feature, reached via context so this shared type
		// stays stateless (no import of secrets, no per-server closure).
		"envVarKeys": &graphql.Field{
			Type:    graphql.NewList(envVarGQLType),
			Resolve: envVarKeysResolve,
		},
		"envVar": &graphql.Field{
			Type: envVarGQLType,
			Args: graphql.FieldConfigArgument{
				"key": gqlutil.ReqArg(graphql.String),
			},
			Resolve: envVarValueResolve,
		},
		// Secret files nest under the service the same way env vars do (through the
		// core.SecretFileReader the root injects): secretFileNames lists names only;
		// secretFile(name) fetches one file's contents on demand.
		"secretFileNames": &graphql.Field{
			Type:    graphql.NewList(secretFileGQLType),
			Resolve: secretFileNamesResolve,
		},
		"secretFile": &graphql.Field{
			Type: secretFileGQLType,
			Args: graphql.FieldConfigArgument{
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: secretFileContentResolve,
		},
		// plan is a bex extension (not yet captured live from Render's dashboard
		// traffic — the instance-type field/mutation naming there is unconfirmed);
		// it follows the existing suspendService/resumeService/restartServer
		// convention rather than inventing a different shape.
		"plan": gqlutil.StrField(func(a AppView) any { return a.Plan }),
		// runningPlan is the Render plan name for the tier the service's instances
		// currently run (App.RunningTier), distinct from plan during a save-only
		// compute-plan change awaiting the next deploy (w2/m770).
		"runningPlan": gqlutil.StrField(func(a AppView) any { return a.RunningPlan }),
		// schedule + command + runs describe a cron_job (empty/null for other
		// types): the cron's schedule, its entrypoint override, and its recent
		// run history (status.runs, newest first).
		"schedule": gqlutil.StrField(func(a AppView) any { return a.Schedule }),
		"command":  gqlutil.StrField(func(a AppView) any { return a.Command }),
		"runs": &graphql.Field{
			Type:    graphql.NewList(cronRunGQLType),
			Resolve: gqlutil.Field(func(a AppView) any { return a.Runs }),
		},
		"lastSuccessfulRunAt": gqlutil.StrField(func(a AppView) any { return a.LastSuccessfulRunAt }),
		// nextRunAt is a bex extension (Render has no next-run field): the cron's
		// next scheduled fire time (computed), empty for a suspended/non-cron.
		"nextRunAt": gqlutil.StrField(func(a AppView) any { return a.NextRunAt }),
		// ownerId mirrors Render's REST/MCP workspace-scoping field (w6/m2/t004).
		"ownerId":       gqlutil.StrField(func(a AppView) any { return a.OwnerID }),
		"projectId":     gqlutil.OptionalStrField(func(a AppView) any { return a.ProjectID }),
		"environmentId": gqlutil.OptionalStrField(func(a AppView) any { return a.EnvironmentID }),
		// blueprintId: the Git-connected Blueprint managing this service, null
		// when nothing does (w4/m125). A bex extension — Render has no field
		// for it because Render does not enforce Blueprint ownership.
		"blueprintId": gqlutil.OptionalStrField(func(a AppView) any { return a.BlueprintID }),
		// buildSourceId: the build source this service builds from (w2/m254),
		// null for a service with its own repo or image.
		"buildSourceId": gqlutil.OptionalStrField(func(a AppView) any { return a.BuildSourceID }),
		// rootDir is the subdirectory of the repo this App builds from (Render's
		// Root Directory setting, monorepo support); empty is the repo root.
		"rootDir": gqlutil.StrField(func(a AppView) any { return a.RootDir }),
		"runtime": gqlutil.StrField(func(a AppView) any { return a.Runtime }),
		// cacheProfile is Render's serviceDetails.cache.profile on a web
		// service (w5/m151); empty for other types.
		"cacheProfile": gqlutil.StrField(func(a AppView) any { return a.CacheProfile }),
		// savedCacheProfile is the web service's saved edge caching profile judged
		// on the saved plan (spec.tier), showing what takes effect on the next
		// deploy during a save-only plan change (w2/m770); empty for other types.
		"savedCacheProfile": gqlutil.StrField(func(a AppView) any { return a.SavedCacheProfile }),
		"buildCommand":      gqlutil.StrField(func(a AppView) any { return a.BuildCommand }),
		"startCommand":      gqlutil.StrField(func(a AppView) any { return a.StartCommand }),
		// dockerfilePath is Render's Dockerfile Path setting, relative to rootDir:
		// "./Dockerfile" on a Dockerfile build that sets none, as REST reports it
		// (w35/m1117); empty where no Dockerfile is built.
		"dockerfilePath": gqlutil.StrField(func(a AppView) any { return a.DockerfilePath }),
		// dockerContext is Render's Docker Build Context Directory, relative to
		// rootDir: "." on a Dockerfile build that sets none, as REST reports it
		// (w8/m128); empty where no Dockerfile is built.
		"dockerContext": gqlutil.StrField(func(a AppView) any { return a.DockerContext }),
		"builder":       gqlutil.StrField(func(a AppView) any { return a.Builder }),
		// repo/branch are the build-from-git source, empty for an image-backed App.
		"repo":   gqlutil.StrField(func(a AppView) any { return a.Repo }),
		"branch": gqlutil.StrField(func(a AppView) any { return a.Branch }),
		// imagePath is the CONFIGURED prebuilt image (REST's imagePath, from
		// SourceImage), empty for a repo-backed App — the dashboard Source card
		// reads it to show/edit an image-backed service's source (w5/m76). Distinct
		// from the observed running image digest.
		"imagePath": gqlutil.StrField(func(a AppView) any { return a.SourceImage }),
		"registryCredentialId": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(a AppView) any {
			if a.RegistryCredentialID == nil {
				return nil
			}
			return *a.RegistryCredentialID
		})},
		// buildFilter is Render's Build Filters (spec.buildFilter): the glob
		// patterns gating git-push auto-deploys. Null when unset.
		"buildFilter": &graphql.Field{
			Type: buildFilterGQLType,
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.BuildFilter == nil {
					return nil
				}
				return *a.BuildFilter
			}),
		},
		// linkedEnvGroupIds is the linked groups in PRECEDENCE order (last wins
		// a key or secret-file collision). The Environment page's Linked
		// Environment Groups panel orders and shadow-marks from it (w2/m94/t003).
		"linkedEnvGroupIds": &graphql.Field{
			Type:    graphql.NewList(graphql.String),
			Resolve: gqlutil.Field(func(a AppView) any { return a.LinkedEnvGroupIDs }),
		},
		"autoDeploy": gqlutil.BoolField(func(a AppView) any { return a.AutoDeploy }),
		// autoDeployTrigger is Render's newer enum for the same toggle
		// ("commit"|"off", w5/m53) mapped from bex's boolean spec.autoDeploy —
		// the dashboard's Auto-Deploy select reads it. bex never emits
		// "checksPass" (documented divergence).
		"autoDeployTrigger": gqlutil.StrField(func(a AppView) any { return a.AutoDeployTrigger }),
		// autoDeployDisabledReason is why auto-deploy is off when a dashboard
		// rollback (rollback) or a specific-commit deploy (manual_deploy) turned
		// it off, as Render's server.autoDeployDisabledReason; null otherwise
		// (w4/m992, w35/m1083). The service header's banner reads it.
		"autoDeployDisabledReason": gqlutil.OptionalStrField(func(a AppView) any { return a.AutoDeployDisabledReason }),
		// pushDeliveryMethod is whether a push can REACH bex for this repo, the
		// signal the autoDeploy setting alone cannot express (w6/m99). Populated
		// on server(id)/service(id), empty on the list — see pushdelivery.go.
		"pushDeliveryMethod": gqlutil.StrField(func(a AppView) any { return a.PushDeliveryMethod }),
		// repoAccessLost: bex's GitHub App connected this service's repository
		// and can no longer read it, so no push reaches bex (w10/m490). A bex
		// extension for Settings → Source; populated like pushDeliveryMethod.
		"repoAccessLost": gqlutil.BoolField(func(a AppView) any { return a.RepoAccessLost }),
		// notifyOnFail is Render's per-service deploy-failure notification
		// override (default | notify | ignore, docs/render-artifacts/
		// notify-on-fail.md); the Settings → Notifications section reads it and
		// writes it via setNotifyOnFail.
		"notifyOnFail":        gqlutil.StrField(func(a AppView) any { return a.NotifyOnFail }),
		"notificationsToSend": gqlutil.StrField(func(a AppView) any { return a.NotificationsToSend }),
		// previewNotificationsEnabled is the override's other half, default or
		// false (w9/112); bex has no previews, so it only reads back.
		"previewNotificationsEnabled": gqlutil.StrField(func(a AppView) any { return a.PreviewNotificationsEnabled }),
		// renderSubdomainPolicy is Render's field controlling whether the platform
		// subdomain <slug>.onbex.co is active (enabled|disabled, w7/m31). The
		// Settings → Custom Domains section reads it and writes it via
		// setSubdomainPolicy. OptionalStrField resolves the "" a non-ingress type
		// carries (view() empties it for private/worker/cron) to null, so GraphQL
		// agrees with REST's omission instead of reporting a phantom "enabled" for
		// a service that has no platform subdomain (w6/m130).
		"renderSubdomainPolicy": gqlutil.OptionalStrField(func(a AppView) any { return a.RenderSubdomainPolicy }),
		"healthCheckPath":       gqlutil.StrField(func(a AppView) any { return a.HealthCheckPath }),
		"maxShutdownDelaySeconds": &graphql.Field{Type: graphql.Int, Resolve: gqlutil.Field(func(a AppView) any {
			if a.MaxShutdownDelaySeconds == 0 {
				return nil
			}
			return a.MaxShutdownDelaySeconds
		})},
		// preDeployCommand is Render's Pre-Deploy Command (spec.preDeployCommand);
		// the Settings → Build & Deploy section reads it and writes via
		// setPreDeployCommand (w1/m33).
		"preDeployCommand": gqlutil.StrField(func(a AppView) any { return a.PreDeployCommand }),
		// autoscaling is the per-service autoscaling config (Render's Scaling tab).
		// Null when spec.autoscaling is unset (autoscaling never configured).
		"autoscaling": &graphql.Field{
			Type: autoscalingGQLType,
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.Autoscaling == nil {
					return nil
				}
				return *a.Autoscaling
			}),
		},
		// disk: the attached persistent disk's shape, null when the service has
		// none (docs/ADR082-persistent-disks.md).
		"disk": &graphql.Field{
			Type: serviceDiskGQLType,
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.Disk == nil {
					return nil
				}
				return *a.Disk
			}),
		},
		// publishPath/routes/headers describe a static_site (empty/null for other
		// types): the served output directory and its edge rules.
		"publishPath": gqlutil.StrField(func(a AppView) any { return a.PublishPath }),
		"routes": gqlutil.Typed(graphql.NewList(staticRouteGQLType), func(a AppView) any {
			if a.Type != appv1alpha1.TypeStaticSite {
				return nil
			}
			return toRenderRouteObjects(a.ID, a.Routes)
		}),
		"headers": gqlutil.Typed(graphql.NewList(staticHeaderGQLType), func(a AppView) any {
			if a.Type != appv1alpha1.TypeStaticSite {
				return nil
			}
			return toRenderHeaderObjects(a.ID, a.Headers)
		}),
		// ipAllowList is Render's inbound CIDR rule set for web_service and
		// static_site (core.ServiceAllowList): an empty list is a blocked
		// service, and one nobody restricted reads Render's default rule.
		// The dashboard's Networking section reads it and writes it via
		// setServiceIpAllowList.
		// Both are null for a type with no public endpoint: it has no list, and
		// [] would read as blocked.
		"ipAllowList": &graphql.Field{
			Type: graphql.NewList(graphql.String),
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.IPAllowList == nil {
					return nil
				}
				return core.AllowListCIDRs(a.IPAllowList)
			}),
		},
		"ipAllowListEntries": &graphql.Field{
			Type: graphql.NewList(gqlutil.IPAllowEntryType),
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.IPAllowList == nil {
					return nil
				}
				return a.IPAllowList
			}),
		},
		// ipAllowListProxiedDomains (bex extension, w1/m171) names the
		// Cloudflare-proxied custom domains on which the allowlist sees
		// Cloudflare's edge address instead of the client's. Computed by
		// service(id)/server(id) and setServiceIpAllowList; null on lists.
		"ipAllowListProxiedDomains": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(graphql.String)),
			func(a AppView) any { return a.IPAllowListProxiedDomains }),
		// maintenanceMode is Render's maintenanceMode object, and it is a
		// web_service property: Render declares it solely on
		// webServiceDetails, and REST/MCP omit the key entirely for every other
		// type. GraphQL returned {enabled:false, uri:""} for a cron job and a
		// private service, which is not "unset" — it is a claim that the
		// service is not in maintenance mode, about a service that has no such
		// mode (w4/125).
		//
		// Deliberately NULLABLE, where the field used to be NewNonNull. The
		// w6/m130 remedy for the sibling fields — empty the VALUE in view() so
		// GraphQL's flat field agrees with REST's omission — cannot reach an
		// object: emptying it still yields {enabled:false, uri:""}, which is
		// exactly the wrong answer. Only the schema can express "not
		// applicable", so the schema is what changed, matching
		// renderSubdomainPolicy's precedent one field over.
		//
		// Loosening a non-null output field is a breaking change for a client
		// that declared it non-null, so it was checked rather than assumed: the
		// dashboard already types this `MaintenanceModeView | null`, reads it
		// with `?.`, and renders the section only for a web service — so its
		// generated types loosen and nothing branches differently.
		"maintenanceMode": &graphql.Field{
			Type: maintenanceModeGQLType,
			Resolve: gqlutil.Field(func(a AppView) any {
				if a.Type != appv1alpha1.TypeWebService {
					return nil
				}
				return a.MaintenanceMode
			}),
		},
		// latestDeployId is the id of the deploy row the mutation just opened:
		// Create's first deploy (w3/m14), setRepo/setImage with deploy, a
		// settings or plan save (w3/105, w7/m1098) and resumeService's
		// service_resumed deploy (w3/m643). The dashboard uses it to navigate
		// straight to that in-flight deploy's page.
		//
		// Null — never "" — on every other path, which is w4/131 and the third
		// member of the url (w4/124) / maintenanceMode (w4/125) family: a
		// GraphQL field filled unconditionally from a view whose REST
		// counterpart gates emission. REST carries this id OUTSIDE the service
		// object, in Render's serviceAndDeploy create envelope (w2/m47), so
		// GET /v1/services/{id} has no deploy key at all; the view's
		// `omitempty` is what keeps it that way. An empty string here would
		// claim "there is no deploy" for a service with years of deploy
		// history, so reads say null — "we are not telling you" — and a caller
		// that wants the answer asks deploys(serviceId:), one field away.
		"latestDeployId": &graphql.Field{
			Type:    graphql.String,
			Resolve: gqlutil.Field(latestDeployIDOf),
		},
		// latestDeployWaits is true when the deploy a settings, plan or source
		// save just opened waits for the deploy in progress. Render's mutations answer a
		// null deploy then and its dashboard stays on the page, so ours reads
		// this before it opens latestDeployId (w7/m1098). False on every other
		// path, reads included.
		"latestDeployWaits": gqlutil.BoolField(func(a AppView) any { return a.latestDeployWaits }),
		// outboundIps is Render's retrieve-service-outbound-ips read nested under
		// the Service (w2/023; a bex extension — Render publishes no GraphQL
		// contract): {type, ips} of the shared tenant node pool's current
		// ExternalIPs. Resolved through the core.OutboundIPReader the root
		// injects — the same context seam env vars use, so this shared type
		// stays stateless.
		"outboundIps": &graphql.Field{
			Type:    outboundIPsGQLType,
			Resolve: outboundIPsResolve,
		},
		// Render's Deploy a specific commit picker reads
		// `server.repo.commits(branch, num)` and `server.repo.commit(ref)`
		// (queryServerRepoCommits, queryServerRepoCommit). bex's `repo` is
		// the repository URL, so the two nest here instead, each through the
		// core.RepoCommitReader the root injects (w2/m861).
		"repoCommits": repoCommitsGQLField,
		"repoCommit":  repoCommitGQLField,
		// isGithubRepoEmpty is Render's server.isGithubRepoEmpty: the Git
		// repository has no commits, so nothing has deployed and a deploy is
		// refused until one is pushed (w4/m995). The Deploys and Events pages
		// say so.
		"isGithubRepoEmpty": &graphql.Field{
			Type:    graphql.NewNonNull(graphql.Boolean),
			Resolve: repoEmptyResolve,
		},
	},
})

// gitCommitGQLType is Render's `GitCommit` as its `commitFields` fragment
// reads it.
var gitCommitGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GitCommit",
	Fields: graphql.Fields{
		"id":      gqlutil.ReqStrField(func(c core.GitCommit) any { return c.ID }),
		"shortId": gqlutil.ReqStrField(func(c core.GitCommit) any { return c.ShortID }),
		"message": gqlutil.ReqStrField(func(c core.GitCommit) any { return c.Message }),
		"url":     gqlutil.ReqStrField(func(c core.GitCommit) any { return c.URL }),
		// A build's Commits tab shows each commit's time (Render's
		// artifactSourceRepoCommits reads createdAt, w2/m862).
		"createdAt": gqlutil.TimeField(func(c core.GitCommit) any { return c.CreatedAt }),
	},
})

// repoCommitsGQLField and repoCommitGQLField are the commit reads a Service
// and a BuildSource nest: Render's `server.repo` and
// `artifactSource.buildConfig.repoNode.repo` `commits(branch, num)` and
// `commit(ref)`.
var (
	repoCommitsGQLField = &graphql.Field{
		Type: graphql.NewList(graphql.NewNonNull(gitCommitGQLType)),
		Args: graphql.FieldConfigArgument{
			"branch": gqlutil.ReqArg(graphql.String),
			"num":    gqlutil.Arg(graphql.Int),
		},
		Resolve: repoCommitsResolve,
	}
	repoCommitGQLField = &graphql.Field{
		Type:    gitCommitGQLType,
		Args:    graphql.FieldConfigArgument{"ref": gqlutil.ReqArg(graphql.String)},
		Resolve: repoCommitResolve,
	}
)

// commitSourceTarget is the id a nested commit read names and the context it
// reads in: a service, or a build source under core.WithBuildSources.
func commitSourceTarget(ctx context.Context, source any) (context.Context, string, bool) {
	switch s := source.(type) {
	case AppView:
		return ctx, s.ID, true
	case BuildSourceView:
		return core.WithBuildSources(core.WithWorkspace(ctx, s.OwnerID)), s.ID, true
	default:
		return ctx, "", false
	}
}

func repoCommitsResolve(p graphql.ResolveParams) (any, error) {
	ctx, id, ok := commitSourceTarget(p.Context, p.Source)
	if !ok {
		return nil, nil
	}
	r, ok := core.RepoCommitsFrom(p.Context)
	if !ok {
		return nil, core.ErrUnavailable
	}
	num := defaultRepoCommits
	if n, ok := p.Args["num"].(int); ok {
		num = n
	}
	return r.RepoCommits(ctx, id, gqlutil.Str(p.Args, "branch"), num)
}

func repoEmptyResolve(p graphql.ResolveParams) (any, error) {
	a, ok := p.Source.(AppView)
	if !ok || a.Repo == "" {
		return false, nil
	}
	r, ok := core.RepoCommitsFrom(p.Context)
	if !ok {
		return false, nil
	}
	// A read that fails is not empty: the field is non-null and rides every
	// Server query, so an error here must not null the whole service.
	empty, err := r.RepoEmpty(core.WithRepoEmptyPageRead(p.Context), a.ID)
	return err == nil && empty, nil
}

func repoCommitResolve(p graphql.ResolveParams) (any, error) {
	ctx, id, ok := commitSourceTarget(p.Context, p.Source)
	if !ok {
		return nil, nil
	}
	r, ok := core.RepoCommitsFrom(p.Context)
	if !ok {
		return nil, core.ErrUnavailable
	}
	commit, err := r.RepoCommit(ctx, id, gqlutil.Str(p.Args, "ref"))
	if err != nil || commit == nil {
		return nil, err
	}
	return *commit, nil
}

// cronRunGQLType renders one CronRunView — a cron_job's execution history entry.
var cronRunGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CronRun",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(r CronRunView) any { return r.ID }),
		"name": gqlutil.StrField(func(r CronRunView) any { return r.Name }),
		// Render's startedAt/finishedAt are optional: a run that has not started
		// answers null, never "" (w4/m300).
		"startedAt":  gqlutil.OptionalStrField(func(r CronRunView) any { return r.StartedAt }),
		"finishedAt": gqlutil.OptionalStrField(func(r CronRunView) any { return r.FinishedAt }),
		"status":     gqlutil.StrField(func(r CronRunView) any { return r.Status }),
		// Render's cronJobRun.triggeredBy/canceledBy (w4/631): the users'
		// emails, null for a scheduled run and a run nobody canceled.
		"triggeredBy": gqlutil.OptionalStrField(func(r CronRunView) any { return r.TriggeredBy }),
		"canceledBy":  gqlutil.OptionalStrField(func(r CronRunView) any { return r.CanceledBy }),
	},
})

// instanceTypeGQLType renders InstanceType — the plan picker's data source.
// A bex extension (see InstanceType's doc comment): Render's dashboard has no
// public instanceTypes query to mirror, so this is REST/MCP-free by design,
// recorded in w5/m7's README rather than left silently asymmetric.
var instanceTypeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "InstanceType",
	Fields: graphql.Fields{
		"id": gqlutil.StrField(func(t InstanceType) any { return t.ID }),
		// Render's spec-based plan ID, beside the legacy name (w6/m483).
		"planId": gqlutil.ReqStrField(func(t InstanceType) any { return t.PlanID }),
		"name":   gqlutil.StrField(func(t InstanceType) any { return t.Name }),
		"cpu":    gqlutil.StrField(func(t InstanceType) any { return t.CPU }),
		"memory": gqlutil.StrField(func(t InstanceType) any { return t.Memory }),
		"monthlyUsd": gqlutil.StrField(func(t InstanceType) any {
			return t.MonthlyUSD
		}),
		// A cron job's price: per minute of run time (w4/546).
		"usdPerMinute": gqlutil.StrField(func(t InstanceType) any {
			return t.USDPerMinute
		}),
		// A paused tier (w2/m250) stays listed so a service already on it
		// still renders, but the picker must not offer it.
		"available":         gqlutil.ReqBoolField(func(t InstanceType) any { return t.Available }),
		"unavailableReason": gqlutil.ReqStrField(func(t InstanceType) any { return t.UnavailableReason }),
	},
})

// serviceInstanceGQLType backs serviceInstances — Render's per-service instance
// list ({id, createdAt}), the source for the Web Shell instance picker (w2/m55)
// and Render's own instance-selection UX. Mirrors REST GET /v1/services/{id}/instances,
// plus the two facts Render's dashboard reads for a deploy page's Scaling
// fact (w1/m661): the deploy the instance runs (null when no deploy row
// records its release) and its status. acceptsShell is bex's: the Web Shell's
// picker offers only an instance the gateway opens (w1/m691). Render's public
// serviceInstance has none of the three, so REST and MCP do not either.
var serviceInstanceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServiceInstance",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(v ServiceInstanceDeployView) any { return v.ID }),
		"createdAt":    gqlutil.TimeField(func(v ServiceInstanceDeployView) any { return v.CreatedAt }),
		"deployId":     gqlutil.OptionalStrField(func(v ServiceInstanceDeployView) any { return v.DeployID }),
		"status":       gqlutil.StrField(func(v ServiceInstanceDeployView) any { return v.Status }),
		"acceptsShell": gqlutil.ReqBoolField(func(v ServiceInstanceDeployView) any { return v.AcceptsShell }),
	},
})

// shellSessionGQLType backs createShellSession — the Browser Web Shell exec
// ticket the dashboard terminal opens the gateway WebSocket with
// (docs/ADR035-ssh.md § Browser Web Shell). bex extension over Render's GraphQL.
var shellSessionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ShellSession",
	Fields: graphql.Fields{
		"ticket":    gqlutil.StrField(func(v ShellSessionView) any { return v.Ticket }),
		"url":       gqlutil.StrField(func(v ShellSessionView) any { return v.URL }),
		"expiresAt": gqlutil.StrField(func(v ShellSessionView) any { return v.ExpiresAt }),
	},
})

// nameAvailabilityGQLType backs serviceNameAvailable — the create form's
// debounced availability check (w4/m19), a bex extension (Render has no
// public availability API, docs/render-artifacts/duplicate-service-names.md).
var nameAvailabilityGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "NameAvailability",
	Fields: graphql.Fields{
		"available":  gqlutil.BoolField(func(a NameAvailability) any { return a.Available }),
		"suggestion": gqlutil.StrField(func(a NameAvailability) any { return a.Suggestion }),
	},
})

// envVarGQLType renders the kernel's neutral core.EnvVar
// ({id,key,value,revision}), the
// object Render's dashboard nests under a service. bex has no separate id (the
// key is unique within a service), so id == key; the keys-only list leaves value
// empty (values are fetched per-key via envVar(key)). Revision is an opaque
// whole-environment CAS token: every item in one masked list and the explicit
// reveal carry the revision of the coherent map they observed.
var envVarGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvVar",
	Fields: graphql.Fields{
		"id":       gqlutil.StrField(func(v core.EnvVar) any { return v.ID }),
		"key":      gqlutil.StrField(func(v core.EnvVar) any { return v.Key }),
		"value":    gqlutil.StrField(func(v core.EnvVar) any { return v.Value }),
		"revision": gqlutil.StrField(func(v core.EnvVar) any { return v.Revision }),
		// managedBy is empty for the ordinary variable and "blueprint" for one
		// a render.yaml manifest declares with a value, which the next
		// Blueprint sync writes back (w4/m120, w4/m741). It rides the KEY list
		// too, so the dashboard can say so before anyone reveals its value.
		"managedBy": gqlutil.StrField(func(v core.EnvVar) any { return v.ManagedBy }),
	},
})

// gqlInt reads an optional argument, tolerating absence (graphql-go omits
// unset optional args from the map) — the create mutation's scalar args are
// all optional except name.

func gqlInt32Ptr(args map[string]any, key string) *int32 {
	v, ok := args[key].(int)
	if !ok {
		return nil
	}
	value := int32(v)
	return &value
}

// gqlCreateKeyGrantNeeds reads the composite-create grant needs off
// createService's raw arguments, by presence alone — the GraphQL twin of
// the MCP and REST heads (gqlEnvVarInputs reads the same []any shape).
func gqlCreateKeyGrantNeeds(args map[string]any) createKeyGrantNeeds {
	listPresent := func(name string) bool {
		items, ok := args[name].([]any)
		return ok && len(items) > 0
	}
	return createKeyGrantNeeds{
		envOrSecrets: listPresent("envVars") || listPresent("secretFiles"),
		buildSource:  strings.TrimSpace(gqlutil.Str(args, "buildSourceId")) != "",
		envGroups:    len(gqlutil.StringList(args["envGroups"])) > 0,
		environment:  strings.TrimSpace(gqlutil.Str(args, "environmentId")) != "",
	}
}

// blankServiceRegion is createService's refusal of a region sent blank.
var blankServiceRegion = "region must be one of: " + strings.Join(resourcemeta.RenderRegions, ", ") + "; leave it out to create the service in the default region"

// gqlCreateRequest maps createService's arguments onto the neutral
// CreateRequest: GraphQL's twin of REST's decodeCreateService and MCP's
// createRequest, so one guard drives every create transport
// (TestCreateWireFieldsReachTheRequest).
func gqlCreateRequest(args map[string]any) (CreateRequest, error) {
	env, err := gqlEnvVarInputs(args, "envVars")
	if err != nil {
		return CreateRequest{}, err
	}
	_, entriesSet := args["ipAllowListEntries"]
	_, cidrsSet := args["ipAllowList"]
	allowList, err := serviceAllowListInputs(core.FieldAllowListArgs,
		gqlutil.AllowList(args["ipAllowListEntries"]), entriesSet,
		gqlutil.StringList(args["ipAllowList"]), cidrsSet,
	)
	if err != nil {
		return CreateRequest{}, err
	}
	// autoDeployTrigger (off|commit|checksPass) or the boolean autoDeploy,
	// never both, as on REST (w1/m181, w8/347).
	autoDeploy, checksPass, err := parseAutoDeployBool(gqlutil.BoolPtr(args, "autoDeploy"), gqlutil.StrPtr(args, "autoDeployTrigger"))
	if err != nil {
		return CreateRequest{}, err
	}
	// replicas is this mutation's name for Render's numInstances (w8/364).
	replicas, err := optionalReplicas(gqlInt32Ptr(args, "replicas"))
	if err != nil {
		return CreateRequest{}, err
	}
	if err := checkCreatePort(int32(gqlutil.Int(args, "port"))); err != nil {
		return CreateRequest{}, err
	}
	// A blank branch made a service that tracks the default one
	// (w34-routine/622), and a blank type, plan, region, runtime, rootDir,
	// startCommand or healthCheckPath was read as left out, where MCP's
	// create tools refuse each (w7/m1092).
	if err := cmp.Or(
		core.BlankEnvironment(gqlutil.StrPtr(args, "environmentId"), core.CreateInNoEnvironment),
		core.BlankArgument(gqlutil.StrPtr(args, "branch"), "branch must name the branch to deploy; leave it out to deploy the repository's default branch"),
		core.BlankArgument(gqlutil.StrPtr(args, "type"), "type must be one of "+serviceTypes+"; leave it out to create a web service"),
		core.BlankArgument(gqlutil.StrPtr(args, "plan"), "plan must name a compute plan; leave it out to create the service on the default one"),
		core.BlankArgument(gqlutil.StrPtr(args, "region"), blankServiceRegion),
		core.BlankArgument(gqlutil.StrPtr(args, "runtime"), "runtime must name the runtime to build with; leave it out to read it from the source"),
		core.BlankArgument(gqlutil.StrPtr(args, "rootDir"), "rootDir must name a subdirectory of the repository; leave it out to use the repository root"),
		core.BlankArgument(gqlutil.StrPtr(args, "startCommand"), "startCommand cannot be empty; leave it out to run the image's own command"),
		core.BlankArgument(gqlutil.StrPtr(args, "healthCheckPath"), "healthCheckPath must name a path starting with /; leave it out to create the service without a health check"),
	); err != nil {
		return CreateRequest{}, err
	}
	svcType, command := gqlutil.Str(args, "type"), gqlutil.Str(args, "command")
	docker := dockerDetails{
		runtime:       gqlutil.Str(args, "runtime"),
		builder:       gqlutil.Str(args, "builder"),
		image:         gqlutil.Str(args, "image"),
		startCommand:  gqlutil.Str(args, "startCommand"),
		dockerCommand: gqlutil.Str(args, "dockerCommand"),
		dockerContext: gqlutil.Str(args, "dockerContext"),
	}
	// Only a cron job runs `command`: on any other type the create refuses it
	// by name and says what to send instead (errCronFieldNotApplicable).
	cron := svcType == appv1alpha1.TypeCronJob
	if cron {
		docker.command = command
	}
	if err := docker.conflict(); err != nil {
		return CreateRequest{}, err
	}
	startCommand, resolvedCommand, _ := docker.resolve()
	if cron {
		command = resolvedCommand
	}
	routes, err := gqlRouteInputs(args, "routes", false)
	if err != nil {
		return CreateRequest{}, err
	}
	headers, err := gqlHeaderInputs(args, "headers", false)
	if err != nil {
		return CreateRequest{}, err
	}
	return CreateRequest{
		BuildSourceID:           gqlutil.Str(args, "buildSourceId"),
		OwnerID:                 gqlutil.Str(args, "ownerId"),
		EnvironmentID:           gqlutil.Str(args, "environmentId"),
		Name:                    args["name"].(string),
		Type:                    svcType,
		Schedule:                gqlutil.Str(args, "schedule"),
		Command:                 command,
		Repo:                    gqlutil.Str(args, "repo"),
		Image:                   gqlutil.Str(args, "image"),
		RegistryCredentialID:    gqlutil.StrPtr(args, "registryCredentialId"),
		Branch:                  gqlutil.Str(args, "branch"),
		RootDir:                 gqlutil.Str(args, "rootDir"),
		BuildFilter:             gqlBuildFilterInput(args, "buildFilter"),
		Runtime:                 gqlutil.Str(args, "runtime"),
		BuildCommand:            gqlutil.Str(args, "buildCommand"),
		StartCommand:            startCommand,
		DockerfilePath:          gqlutil.Str(args, "dockerfilePath"),
		DockerContext:           gqlutil.Str(args, "dockerContext"),
		Builder:                 gqlutil.Str(args, "builder"),
		Plan:                    gqlutil.Str(args, "plan"),
		Region:                  gqlutil.Str(args, "region"),
		AutoDeploy:              autoDeploy,
		AutoDeployChecksPass:    checksPass,
		NotifyOnFail:            gqlutil.Str(args, "notifyOnFail"),
		Replicas:                replicas,
		replicasKey:             "replicas",
		Env:                     env,
		SecretFiles:             gqlSecretFileInputs(args, "secretFiles"),
		PublishPath:             gqlutil.Str(args, "publishPath"),
		Routes:                  routes,
		Headers:                 headers,
		HealthCheckPath:         gqlutil.Str(args, "healthCheckPath"),
		MaxShutdownDelaySeconds: gqlInt32Ptr(args, "maxShutdownDelaySeconds"),
		PreDeployCommand:        gqlutil.Str(args, "preDeployCommand"),
		MaintenanceMode:         gqlMaintenanceModeInput(args, "maintenanceMode"),
		Disk:                    gqlServiceDiskInput(args, "disk"),
		EnvGroupIDs:             gqlutil.StringList(args["envGroups"]),
		IPAllowList:             allowList,
		DryRun:                  gqlutil.Bool(args, "dryRun"),
		startIsDockerCommand:    docker.startIsDockerCommand(),
	}, nil
}

// customDomainGQLType renders a DomainView as Render's CustomDomain shape.
// Field names match Render's dashboard operations for custom domains.
// dnsRecordGQLType renders a DNSRecordView — the DNS record a tenant creates to
// point a custom domain at the service (Render's post-add DNS instructions).
var dnsRecordGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DNSRecord",
	Fields: graphql.Fields{
		"type":  gqlutil.StrField(func(r DNSRecordView) any { return r.Type }),
		"name":  gqlutil.StrField(func(r DNSRecordView) any { return r.Name }),
		"value": gqlutil.StrField(func(r DNSRecordView) any { return r.Value }),
	},
})

// serverGQLType is Render's customDomain.server {id, name} (w4/389).
var serverGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CustomDomainServer",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(d DomainView) any { return d.ServiceID }),
		"name": gqlutil.StrField(func(d DomainView) any { return d.ServiceName }),
	},
})

var customDomainGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CustomDomain",
	Fields: graphql.Fields{
		"id":                 gqlutil.StrField(func(d DomainView) any { return d.ID }),
		"name":               gqlutil.StrField(func(d DomainView) any { return d.Name }),
		"domainType":         gqlutil.StrField(func(d DomainView) any { return d.DomainType }),
		"publicSuffix":       gqlutil.StrField(func(d DomainView) any { return d.PublicSuffix }),
		"verificationStatus": gqlutil.StrField(func(d DomainView) any { return d.VerificationStatus }),
		// verificationReason is a bex extension (no Render field): explains
		// why traffic-DNS verification rejected conflicting AAAA or extra A
		// records (w22/m831), null once verified or when no conflict exists.
		"verificationReason": gqlutil.OptionalStrField(func(d DomainView) any { return d.VerificationReason }),
		"certificateStatus":  gqlutil.StrField(func(d DomainView) any { return d.CertificateStatus }),
		"serverStatus":       gqlutil.StrField(func(d DomainView) any { return d.ServerStatus }),
		"createdAt":          gqlutil.StrField(func(d DomainView) any { return d.CreatedAt }),
		"redirectForName": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(d DomainView) any {
			if d.RedirectForName == "" {
				return nil
			}
			return d.RedirectForName
		})},
		// certificateReason is a bex extension (no Render field): cert-manager's own
		// explanation of a stalled TLS issuance (a CAA refusal in plain words),
		// null once the certificate is issued.
		"certificateReason": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(d DomainView) any {
			if d.CertificateReason == "" {
				return nil
			}
			return d.CertificateReason
		})},
		// dnsRecord is the record the tenant must create (bex extension; the target is
		// the app's platform host <app>.<base-domain>).
		"dnsRecord": gqlutil.Typed(dnsRecordGQLType, func(d DomainView) any { return d.DNSRecord }),
		// challengeRecord is a wildcard domain's `_acme-challenge` CNAME, its
		// certificate's DNS-01 delegation (w4/m326); null for a concrete host.
		"challengeRecord": &graphql.Field{Type: dnsRecordGQLType, Resolve: gqlutil.Field(func(d DomainView) any {
			if d.ChallengeRecord == nil {
				return nil
			}
			return *d.ChallengeRecord
		})},
		"server": gqlutil.Typed(serverGQLType, func(d DomainView) any { return d }),
		// edgeAddresses is an apex domain's A-record fallback (ADR005): the one
		// committed edge address, BEX_EDGE_IPV4 (w4/740); empty for subdomains
		// and when no address is committed. REST and MCP carry it too.
		"edgeAddresses": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(d DomainView) any {
			if len(d.EdgeAddresses) == 0 {
				return []string{}
			}
			return d.EdgeAddresses
		})},
	},
})

// withParentWorkspace rebinds the request context to the parent service's own
// workspace before a nested resolver re-resolves that service by its
// workspace-scoped public name (round-21 finding 6). The GraphQL execution
// context carries no workspace selection, so without this a name lookup falls
// back to appCandidateNames(caller's-default-workspace, name) and can bind a
// same-named service in the caller's default workspace instead of the one the
// parent field selected — serving one workspace's secrets under another
// workspace's service object. The parent AppView was already resolved by its
// typed id, so its OwnerID is authoritative; an empty OwnerID (hand-applied App,
// never store-stamped) leaves the context unchanged, matching the bare-name
// resolution those Apps already use. The authorization boundary is unaffected —
// the reader still authorizes (and freshly re-asserts) against whichever
// workspace it resolves — so a mismatch fails closed rather than leaking.
func withParentWorkspace(ctx context.Context, a AppView) context.Context {
	if a.OwnerID == "" {
		return ctx
	}
	return core.WithWorkspace(ctx, a.OwnerID)
}

func envVarKeysResolve(p graphql.ResolveParams) (any, error) {
	a, ok := p.Source.(AppView)
	if !ok {
		return nil, nil
	}
	r, ok := core.EnvVarsFrom(p.Context)
	if !ok {
		return nil, core.ErrSecretsUnavailable
	}
	return r.EnvVarKeys(withParentWorkspace(p.Context, a), a.Name)
}

func envSourceTarget(ctx context.Context, source any) (context.Context, string, bool, error) {
	switch s := source.(type) {
	case AppView:
		return withParentWorkspace(ctx, s), s.Name, true, nil
	case BuildSourceView:
		if s.Image != nil {
			return ctx, "", false, fmt.Errorf("%w: image-backed build sources do not support build-time environment", core.ErrBadRequest)
		}
		return core.WithBuildSources(core.WithWorkspace(ctx, s.OwnerID)), s.ID, true, nil
	default:
		return ctx, "", false, nil
	}
}

func envVarValueResolve(p graphql.ResolveParams) (any, error) {
	ctx, target, ok, err := envSourceTarget(p.Context, p.Source)
	if err != nil || !ok {
		return nil, err
	}
	r, ok := core.EnvVarsFrom(p.Context)
	if !ok {
		return nil, core.ErrSecretsUnavailable
	}
	return r.EnvVarValue(ctx, target, p.Args["key"].(string))
}

// secretFileGQLType renders the kernel's neutral core.SecretFile ({id,name,content}),
// nested under a service like env vars. id == name; the names-only list leaves
// content empty (fetched per-file via secretFile(name)).
var secretFileGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SecretFile",
	Fields: graphql.Fields{
		"id":      gqlutil.StrField(func(f core.SecretFile) any { return f.ID }),
		"name":    gqlutil.StrField(func(f core.SecretFile) any { return f.Name }),
		"content": gqlutil.StrField(func(f core.SecretFile) any { return f.Content }),
	},
})

func secretFileNamesResolve(p graphql.ResolveParams) (any, error) {
	a, ok := p.Source.(AppView)
	if !ok {
		return nil, nil
	}
	r, ok := core.SecretFilesFrom(p.Context)
	if !ok {
		return nil, core.ErrSecretsUnavailable
	}
	return r.SecretFileNames(withParentWorkspace(p.Context, a), a.Name)
}

func secretFileContentResolve(p graphql.ResolveParams) (any, error) {
	ctx, target, ok, err := envSourceTarget(p.Context, p.Source)
	if err != nil || !ok {
		return nil, err
	}
	r, ok := core.SecretFilesFrom(p.Context)
	if !ok {
		return nil, core.ErrSecretsUnavailable
	}
	return r.SecretFileContent(ctx, target, p.Args["name"].(string))
}

// outboundIPsGQLType renders the kernel's neutral core.OutboundIPs — Render's
// outboundIps schema — nested under a Service like env vars.
var outboundIPsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OutboundIPs",
	Fields: graphql.Fields{
		"type": gqlutil.StrField(func(o core.OutboundIPs) any { return o.Type }),
		// dedicatedIpId is null in bex — always "shared" (dedicated egress IP
		// sets are a recorded non-goal), and Render emits the id only for
		// type=dedicated.
		"dedicatedIpId": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(o core.OutboundIPs) any {
			if o.DedicatedIPID == "" {
				return nil
			}
			return o.DedicatedIPID
		})},
		"ips": gqlutil.StrsField(func(o core.OutboundIPs) any { return o.IPs }),
	},
})

func outboundIPsResolve(p graphql.ResolveParams) (any, error) {
	a, ok := p.Source.(AppView)
	if !ok {
		return nil, nil
	}
	r, ok := core.OutboundIPsFrom(p.Context)
	if !ok {
		return nil, core.ErrUnavailable
	}
	return r.OutboundIPs(p.Context, a.ID)
}

// blueprintResourceGQLType is the GraphQL shape for a BlueprintResource (w2/m62).
var blueprintResourceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintResource",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(r BlueprintResource) any { return r.ID }),
		"name": gqlutil.StrField(func(r BlueprintResource) any { return r.Name }),
		"type": gqlutil.StrField(func(r BlueprintResource) any { return r.Type }),
	},
})

// blueprintSyncGQLType is the GraphQL shape for a BlueprintSyncView (w2/m62).
var blueprintSyncGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintSync",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(r BlueprintSyncView) any { return r.ID }),
		"commitId":     gqlutil.StrField(func(r BlueprintSyncView) any { return r.CommitID }),
		"state":        gqlutil.StrField(func(r BlueprintSyncView) any { return r.State }),
		"startedAt":    gqlutil.StrField(func(r BlueprintSyncView) any { return r.StartedAt }),
		"completedAt":  gqlutil.StrField(func(r BlueprintSyncView) any { return r.CompletedAt }),
		"errorMessage": gqlutil.StrField(func(r BlueprintSyncView) any { return r.ErrorMessage }),
		// note says what a run did that its state cannot — a confirmed
		// takeover naming the blueprint it replaced (w4/m125).
		"note": gqlutil.StrField(func(r BlueprintSyncView) any { return r.Note }),
		// commitMessage is the commit's message, which Render's sync card
		// shows beside its short id (w3/m678); "" when the host could not say.
		"commitMessage": gqlutil.StrField(func(r BlueprintSyncView) any { return r.CommitMessage }),
		// failureReason is the machine-readable BlueprintPreviewReason code
		// when the sync failed reading its repository (w3/143); "" otherwise.
		"failureReason": gqlutil.StrField(func(r BlueprintSyncView) any { return r.FailureReason }),
	},
})

// blueprintGQLType is the GraphQL shape for a BlueprintView (w2/m15 + w2/m62).
var blueprintGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Blueprint",
	Fields: graphql.Fields{
		"id":       gqlutil.StrField(func(b BlueprintView) any { return b.ID }),
		"name":     gqlutil.StrField(func(b BlueprintView) any { return b.Name }),
		"ownerId":  gqlutil.StrField(func(b BlueprintView) any { return b.OwnerID }),
		"repo":     gqlutil.StrField(func(b BlueprintView) any { return b.Repo }),
		"branch":   gqlutil.StrField(func(b BlueprintView) any { return b.Branch }),
		"path":     gqlutil.StrField(func(b BlueprintView) any { return b.Path }),
		"autoSync": gqlutil.BoolField(func(b BlueprintView) any { return b.AutoSync }),
		"manifest": gqlutil.StrField(func(b BlueprintView) any { return b.Manifest }),
		"status":   gqlutil.StrField(func(b BlueprintView) any { return b.Status }),
		"lastSync": gqlutil.StrField(func(b BlueprintView) any { return b.LastSync }),
		// resourceSuffix tells apart several Blueprints made from one file
		// (w8/m153): a create_new Blueprint's resources carry it.
		"resourceSuffix": gqlutil.StrField(func(b BlueprintView) any { return b.ResourceSuffix }),
		"resources":      gqlutil.Typed(graphql.NewList(blueprintResourceGQLType), func(b BlueprintView) any { return b.Resources }),
		"createdAt":      gqlutil.TimeField(func(b BlueprintView) any { return b.CreatedAt }),
		"updatedAt":      gqlutil.TimeField(func(b BlueprintView) any { return b.UpdatedAt }),
	},
})

var blueprintValidationErrorGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintValidationError",
	Fields: graphql.Fields{
		"code":   gqlutil.StrField(func(e BlueprintValidationError) any { return e.Code }),
		"error":  gqlutil.ReqStrField(func(e BlueprintValidationError) any { return e.Error }),
		"line":   gqlutil.IntField(func(e BlueprintValidationError) any { return e.Line }),
		"column": gqlutil.IntField(func(e BlueprintValidationError) any { return e.Column }),
		"path":   gqlutil.StrField(func(e BlueprintValidationError) any { return e.Path }),
	},
})

var blueprintValidationPlanGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintValidationPlan",
	Fields: graphql.Fields{
		"mode":                  gqlutil.StrField(func(p BlueprintValidationPlan) any { return p.Mode }),
		"services":              gqlutil.StrsField(func(p BlueprintValidationPlan) any { return p.Services }),
		"databases":             gqlutil.StrsField(func(p BlueprintValidationPlan) any { return p.Databases }),
		"keyValue":              gqlutil.StrsField(func(p BlueprintValidationPlan) any { return p.KeyValue }),
		"envGroups":             gqlutil.StrsField(func(p BlueprintValidationPlan) any { return p.EnvGroups }),
		"syncFalseVars":         gqlutil.StrsField(func(p BlueprintValidationPlan) any { return p.SyncFalseVars }),
		"requiredManualEnvVars": gqlutil.Typed(graphql.NewList(manualEnvVarGQLType), func(p BlueprintValidationPlan) any { return p.RequiredManualEnvVars }),
		"totalActions":          gqlutil.IntField(func(p BlueprintValidationPlan) any { return p.TotalActions }),
		"actions":               gqlutil.Typed(graphql.NewList(blueprintPlanActionGQLType), func(p BlueprintValidationPlan) any { return p.Actions }),
		"regions":               blueprintRegionsField(func(p BlueprintValidationPlan) []string { return p.Regions }),
	},
})

var blueprintReplicaChangesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintReplicaChanges",
	Fields: graphql.Fields{
		"removed": gqlutil.StrsField(func(c *BlueprintReplicaChanges) any { return c.Removed }),
		"added":   gqlutil.StrsField(func(c *BlueprintReplicaChanges) any { return c.Added }),
	},
})

var blueprintEnvChangesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintEnvChanges",
	Fields: graphql.Fields{
		"addedGroups": gqlutil.StrsField(func(c *BlueprintEnvChanges) any { return c.AddedGroups }),
		"created":     gqlutil.StrsField(func(c *BlueprintEnvChanges) any { return c.Created }),
		"updated":     gqlutil.StrsField(func(c *BlueprintEnvChanges) any { return c.Updated }),
		"released":    gqlutil.StrsField(func(c *BlueprintEnvChanges) any { return c.Released }),
		"partial":     gqlutil.BoolField(func(c *BlueprintEnvChanges) any { return c.Partial }),
	},
})

var blueprintMaintenanceURIChangeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintMaintenanceURIChange",
	Fields: graphql.Fields{
		"from": gqlutil.ReqStrField(func(c *BlueprintMaintenanceURIChange) any { return c.From }),
		"to":   gqlutil.ReqStrField(func(c *BlueprintMaintenanceURIChange) any { return c.To }),
	},
})

var blueprintDiskChangeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintDiskChange",
	Fields: graphql.Fields{
		"from": blueprintDiskField(func(c *BlueprintDiskChange) *ServiceDiskView { return c.From }),
		"to":   blueprintDiskField(func(c *BlueprintDiskChange) *ServiceDiskView { return c.To }),
	},
})

// blueprintDiskField is one side of a disk change, null when there is no disk.
func blueprintDiskField(side func(*BlueprintDiskChange) *ServiceDiskView) *graphql.Field {
	return gqlutil.Typed(serviceDiskGQLType, func(c *BlueprintDiskChange) any {
		if disk := side(c); disk != nil {
			return *disk
		}
		return nil
	})
}

var blueprintPlanFieldChangeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPlanFieldChange",
	Fields: graphql.Fields{
		"path":                 gqlutil.StrField(func(c BlueprintFieldChange) any { return c.Path }),
		"from":                 gqlutil.StrField(func(c BlueprintFieldChange) any { return c.From }),
		"to":                   gqlutil.StrField(func(c BlueprintFieldChange) any { return c.To }),
		"envChanges":           gqlutil.Typed(blueprintEnvChangesGQLType, func(c BlueprintFieldChange) any { return c.EnvChanges }),
		"maintenanceUriChange": gqlutil.Typed(blueprintMaintenanceURIChangeGQLType, func(c BlueprintFieldChange) any { return c.MaintenanceURIChange }),
		"replicaChanges":       gqlutil.Typed(blueprintReplicaChangesGQLType, func(c BlueprintFieldChange) any { return c.ReplicaChanges }),
		"diskChange":           gqlutil.Typed(blueprintDiskChangeGQLType, func(c BlueprintFieldChange) any { return c.DiskChange }),
	},
})

var blueprintPlanActionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPlanAction",
	Fields: graphql.Fields{
		"operation":     gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Operation }),
		"kind":          gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Kind }),
		"name":          gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Name }),
		"displayName":   gqlutil.StrField(func(a BlueprintPlanAction) any { return a.DisplayName }),
		"sourcePath":    gqlutil.StrField(func(a BlueprintPlanAction) any { return a.SourcePath }),
		"resourceId":    gqlutil.StrField(func(a BlueprintPlanAction) any { return a.ResourceID }),
		"serviceType":   gqlutil.StrField(func(a BlueprintPlanAction) any { return a.ServiceType }),
		"plan":          gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Plan }),
		"buildSource":   gqlutil.StrField(func(a BlueprintPlanAction) any { return a.BuildSource }),
		"project":       gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Project }),
		"changedFields": gqlutil.Typed(graphql.NewList(blueprintPlanFieldChangeGQLType), func(a BlueprintPlanAction) any { return a.ChangedFields }),
		"message":       gqlutil.StrField(func(a BlueprintPlanAction) any { return a.Message }),
		// associate: an update that also brings the resource under the
		// Blueprint (w36/m950).
		"associate": gqlutil.BoolField(func(a BlueprintPlanAction) any { return a.Associate }),
	},
})

// blueprintPricingLineGQLType is one priced row of the estimated-pricing
// projection (w8/m18) — plan label + monthly cost, with the instance/storage
// breakdown the panel's tooltip renders for datastores.
var blueprintPricingLineGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPricingLine",
	Fields: graphql.Fields{
		"name":         gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.Name }),
		"resourceKind": gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.ResourceKind }),
		"tier":         gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.Tier }),
		"tierLabel":    gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.TierLabel }),
		"monthlyUsd":   gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.MonthlyUSD }),
		"instanceUsd":  gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.InstanceUSD }),
		"storageUsd":   gqlutil.StrField(func(l pricing.MonthlyLine) any { return l.StorageUSD }),
		"storageGb":    gqlutil.IntField(func(l pricing.MonthlyLine) any { return l.StorageGB }),
	},
})

// blueprintVariableCostGQLType is a resource listed but excluded from the
// estimated total because its cost depends on runtime behavior.
var blueprintVariableCostGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintVariableCost",
	Fields: graphql.Fields{
		"name":   gqlutil.StrField(func(v pricing.VariableCost) any { return v.Name }),
		"reason": gqlutil.StrField(func(v pricing.VariableCost) any { return v.Reason }),
	},
})

// blueprintEstimatedPricingGQLType is the always-on monthly projection attached
// to a valid dry-run (the dashboard's Estimated pricing panel).
var blueprintEstimatedPricingGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintEstimatedPricing",
	Fields: graphql.Fields{
		"totalUsd": gqlutil.StrField(func(e pricing.MonthlyEstimate) any { return e.TotalUSD }),
		"lines":    gqlutil.Typed(graphql.NewList(blueprintPricingLineGQLType), func(e pricing.MonthlyEstimate) any { return e.Lines }),
		"variable": gqlutil.Typed(graphql.NewList(blueprintVariableCostGQLType), func(e pricing.MonthlyEstimate) any { return e.Variable }),
	},
})

// blueprintValidationGQLType preserves the dashboard's original errors:
// [String] field while also exposing Render's structured error details and plan.
var blueprintValidationGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintValidation",
	Fields: graphql.Fields{
		"valid": gqlutil.BoolField(func(v BlueprintValidation) any { return v.Valid }),
		"errors": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(v BlueprintValidation) any {
			messages := make([]string, len(v.Errors))
			for i, validationErr := range v.Errors {
				messages[i] = validationErr.Error
			}
			return messages
		})},
		"errorDetails": gqlutil.Typed(graphql.NewList(blueprintValidationErrorGQLType), func(v BlueprintValidation) any { return v.Errors }),
		"plan": &graphql.Field{Type: blueprintValidationPlanGQLType, Resolve: gqlutil.Field(func(v BlueprintValidation) any {
			if v.Plan == nil {
				return nil
			}
			return *v.Plan
		})},
		"estimatedPricing": &graphql.Field{Type: blueprintEstimatedPricingGQLType, Resolve: gqlutil.Field(func(v BlueprintValidation) any {
			if v.EstimatedPricing == nil {
				return nil
			}
			return *v.EstimatedPricing
		})},
	},
})

// generatedBlueprintGQLType is generateBlueprint's result (w8/m22).
var generatedBlueprintGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GeneratedBlueprint",
	Fields: graphql.Fields{
		"manifest": gqlutil.StrField(func(r GenerateBlueprintResult) any { return r.Manifest }),
		"filename": gqlutil.StrField(func(r GenerateBlueprintResult) any { return r.Filename }),
	},
})

// blueprintResourceRefGQLType names one resource a Blueprint file declares.
var blueprintResourceRefGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintResourceRef",
	Fields: graphql.Fields{
		"kind": gqlutil.ReqStrField(func(r BlueprintResourceRef) any { return r.Kind }),
		"name": gqlutil.ReqStrField(func(r BlueprintResourceRef) any { return r.Name }),
	},
})

// blueprintPreviewGQLType is the GraphQL shape for a BlueprintPreview — the
// pre-create fetch + dry-run behind the dashboard's Review step.
var blueprintPreviewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BlueprintPreview",
	Fields: graphql.Fields{
		"found":    gqlutil.BoolField(func(p BlueprintPreview) any { return p.Found }),
		"manifest": gqlutil.StrField(func(p BlueprintPreview) any { return p.Manifest }),
		"commitId": gqlutil.StrField(func(p BlueprintPreview) any { return p.CommitID }),
		"warning":  gqlutil.StrField(func(p BlueprintPreview) any { return p.Warning }),
		// branch is the branch previewed — the repository's default when the
		// request named none (w4/532).
		"branch": gqlutil.StrField(func(p BlueprintPreview) any { return p.Branch }),
		"error":  gqlutil.StrField(func(p BlueprintPreview) any { return p.Error }),
		// reason is the machine-readable cause the dashboard keys its copy off
		// (w2/m97); `error` stays a human sentence for API clients.
		"reason":    gqlutil.StrField(func(p BlueprintPreview) any { return string(p.Reason) }),
		"retryable": gqlutil.BoolField(func(p BlueprintPreview) any { return RetryableBlueprintFetch(p.Reason) }),
		// The mode a not-yet-created Blueprint was reviewed in, the suffix a
		// create_new review used, and the declared resources whose names
		// already exist in the workspace (w8/m153). A create passes the first
		// two back.
		"existingResources": gqlutil.StrField(func(p BlueprintPreview) any { return p.ExistingResources }),
		"resourceSuffix":    gqlutil.StrField(func(p BlueprintPreview) any { return p.ResourceSuffix }),
		// Set when the name the create would use is taken: a free name
		// derived from it (w8/250).
		"suggestedName": gqlutil.StrField(func(p BlueprintPreview) any { return p.SuggestedName }),
		// Whether a Blueprint created from this review auto-syncs (w10/m375).
		"autoSync": &graphql.Field{Type: graphql.Boolean, Resolve: gqlutil.Field(func(p BlueprintPreview) any {
			if p.AutoSync == nil {
				return nil
			}
			return *p.AutoSync
		})},
		"matchedResources": &graphql.Field{Type: graphql.NewList(graphql.NewNonNull(blueprintResourceRefGQLType)), Resolve: gqlutil.Field(func(p BlueprintPreview) any {
			return p.MatchedResources
		})},
		"validation": &graphql.Field{Type: blueprintValidationGQLType, Resolve: gqlutil.Field(func(p BlueprintPreview) any {
			if p.Validation == nil {
				return nil
			}
			return *p.Validation
		})},
		"notices": gqlutil.Typed(graphql.NewList(blueprintNoticeGQLType), func(p BlueprintPreview) any { return p.Notices }),
	},
})

// syncBlueprintResultGQLType is the GraphQL shape for SyncBlueprintResult.
var syncBlueprintResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SyncBlueprintResult",
	Fields: graphql.Fields{
		"blueprint":         gqlutil.Typed(blueprintGQLType, func(r SyncBlueprintResult) any { return r.Blueprint }),
		"detachedResources": gqlutil.Typed(graphql.NewList(blueprintResourceGQLType), func(r SyncBlueprintResult) any { return r.DetachedResources }),
		// The stack apply's resources — summary only (poll via server/postgres for
		// full state). Every kind the plan can act on is reported (w6/064):
		// databases set the names-only precedent, keyValues and envGroups follow it.
		"services": gqlutil.Typed(graphql.NewList(serviceGQLType), func(r SyncBlueprintResult) any { return r.Stack.Services }),
		"databases": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(r SyncBlueprintResult) any {
			names := make([]string, len(r.Stack.Databases))
			for i, d := range r.Stack.Databases {
				names[i] = d.Name
			}
			return names
		})},
		"keyValues": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(r SyncBlueprintResult) any {
			names := make([]string, len(r.Stack.KeyValues))
			for i, kv := range r.Stack.KeyValues {
				names[i] = kv.Name
			}
			return names
		})},
		"envGroups": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(r SyncBlueprintResult) any {
			names := make([]string, len(r.Stack.EnvGroups))
			for i, g := range r.Stack.EnvGroups {
				names[i] = g.Name
			}
			return names
		})},
		"buildSources": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(r SyncBlueprintResult) any {
			names := make([]string, len(r.Stack.BuildSources))
			for i, b := range r.Stack.BuildSources {
				names[i] = b.Name
			}
			return names
		})},
	},
})

// gqlServiceFilter is GET /v1/services' filters as a row predicate over
// GraphQL arguments, so the two surfaces keep the same rows (w2/117) and
// refuse in the same words: an env, region or suspended value outside
// Render's in Render's REST sentence (w6/385, w6/401), judged in that order
// where REST follows its query's, and a type Render does not know dropped.
func gqlServiceFilter(args map[string]any) (func(AppView) bool, error) {
	f, err := gqlutil.ListFilterOf(args, core.FilterFieldTimes)
	if err != nil {
		return nil, err
	}
	// A blank name or environment is one no service holds, as on REST
	// (w6/414).
	environments := gqlutil.StringList(args["environmentId"])
	none := f.NamesNothing || core.ListNamesNothing(environments)
	var environmentIDs []string
	for _, e := range core.ListValues(environments) {
		environmentIDs = append(environmentIDs, ids.EnvironmentPublicID(e))
	}
	runtimes, regions := gqlutil.StringList(args["env"]), gqlutil.StringList(args["region"])
	suspended := gqlutil.StringList(args["suspended"])
	for _, refusal := range []error{
		resourcemeta.ServiceListRuntimeError(runtimes),
		resourcemeta.ServiceListRegionError(regions),
		resourcemeta.ServiceListSuspendedError(suspended),
	} {
		if refusal != nil {
			return nil, refusal
		}
	}
	keepType := resourcemeta.ServiceListTypeFilter(gqlutil.StringList(args["type"]))
	return func(a AppView) bool {
		return !none && (len(f.Names) == 0 || f.HasName(renderServiceName(a))) &&
			(len(environmentIDs) == 0 || slices.Contains(environmentIDs, a.EnvironmentID)) &&
			keepType(effectiveType(a.Type)) &&
			(len(suspended) == 0 || slices.Contains(suspended, core.SuspendedEnum(a.Suspended))) &&
			(len(runtimes) == 0 || effectiveType(a.Type) != "static_site" && slices.Contains(runtimes, a.Runtime)) &&
			(len(regions) == 0 || slices.Contains(regions, a.Region)) &&
			f.Created.Contains(a.CreatedAt) && f.Updated.Contains(a.UpdatedAt)
	}, nil
}

// GraphQLQuery returns the App read fields (Render dashboard names services /
// server(id)) for the composition root to merge into the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	fields := graphql.Fields{
		// autoscalingConfig: read the autoscaling config for a specific service by id.
		// A bex extension (Render exposes autoscaling only via REST PUT/DELETE).
		"autoscalingConfig": &graphql.Field{
			Type: autoscalingGQLType,
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				av, err := s.GetAutoscaling(p.Context, p.Args["id"].(string))
				if err != nil {
					return nil, err
				}
				return av, nil
			},
		},
		"services": &graphql.Field{
			Type: graphql.NewList(serviceGQLType),
			Args: gqlutil.ListFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				// ownerId mirrors Render's REST/MCP services list filter (w6/m2/t004).
				"ownerId": gqlutil.Arg(graphql.String),
				// The rest are GET /v1/services' filters (w2/117).
				"environmentId": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"type":          gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"suspended":     gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"env":           gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"region":        gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				out, err := s.List(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				keep, err := gqlServiceFilter(p.Args)
				if err != nil {
					return nil, err
				}
				out = core.Filter(out, keep)
				// PageInOrder, like REST's single-workspace list: a requested
				// page walks the list's own order instead of id order, so both
				// surfaces name the same first service.
				page, err := gqlutil.PageInOrder(p, core.ZeroEmpty, out, func(a AppView) string { return a.ID }, ids.Service, ids.CronJob)
				if err != nil {
					return nil, err
				}
				return s.gqlServices(p.Context, page), nil
			},
		},
		"server":  gqlutil.IDVerb(serviceGQLType, s.Get), // Render's dashboard query name
		"service": gqlutil.IDVerb(serviceGQLType, s.Get), // Render's dashboard also queries service(id) (e.g. serviceEnvVarKeys)
		// serverActions projects the lifecycle verbs' per-resource decisions
		// (ADR087, w6/m136): permission tri-state + blocking precondition per
		// action, from the same predicates the verbs enforce. A bex extension —
		// mobile gates its controls on it instead of guessing from state.
		"serverActions": gqlutil.OwnedIDVerb(gqlutil.ActionDecisionsOut, s.ActionCapabilities),
		// managedOidcRecommendedProviders: the Managed OIDC providers the
		// dashboard's Environment editor may recommend over a long-lived key,
		// as Render's editor does (w1/m701, docs/ADR116-managed-oidc.md D8).
		// None without an issuer, and only those whose delivery passed live.
		// A bex extension on GraphQL alone: it reads no resource and takes no
		// argument, so the dashboard asks the same whatever a card holds.
		"managedOidcRecommendedProviders": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
			Resolve: func(graphql.ResolveParams) (any, error) {
				return managedoidc.RecommendedProviders(s.ManagedOIDC), nil
			},
		},
		// First-class cron run reads (bex extensions over Render's current public
		// API, which only exposes trigger/cancel-current). Both delegate to the
		// same status.runs verbs REST/MCP use.
		"cronJobRuns": &graphql.Field{
			Type: graphql.NewList(cronRunGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"serviceId": gqlutil.ReqArg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the limit, like ListDomains: an
				// unauthorized caller reads the authz refusal, never the
				// limit's 400.
				a, err := s.authorizeCronRunsList(p.Context, p.Args["serviceId"].(string))
				if err != nil {
					return nil, err
				}
				var limit int
				if v, ok := p.Args["limit"].(int); ok {
					if err := core.CheckLimitRange(int64(v), core.MaxPageLimit); err != nil {
						return nil, err
					}
					limit = v
				}
				return s.listCronRunsFetched(p.Context, a, gqlutil.Str(p.Args, "cursor"), limit)
			},
		},
		"cronJobRun": &graphql.Field{
			Type: cronRunGQLType,
			Args: graphql.FieldConfigArgument{
				"serviceId": gqlutil.ReqArg(graphql.String),
				"runId":     gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetCronRun(p.Context, p.Args["serviceId"].(string), p.Args["runId"].(string))
			},
		},
		"instanceTypes": &graphql.Field{ // bex extension backing the plan picker (see InstanceType)
			Type:    graphql.NewList(instanceTypeGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) { return s.InstanceTypes(p.Context) },
		},
		// defaultDataCenter is where a resource whose create names no region
		// runs (ADR128 D4): the data center DefaultRegion maps to. A bex
		// extension the dashboard's create pages name, since they choose no
		// region (w10/m1021); identical for every workspace.
		"defaultDataCenter": &graphql.Field{
			Type: graphql.NewNonNull(gqlutil.DataCenterType),
			Resolve: func(graphql.ResolveParams) (any, error) {
				return datacenters.ForRegion(resourcemeta.DefaultRegion), nil
			},
		},
		// serviceInstances: Render's per-service instance list ({id, createdAt}) —
		// the source for the Web Shell instance picker (w2/m55). Mirrors REST
		// GET /v1/services/{id}/instances, with each instance's deploy, status
		// and whether a shell opens on it beside them (ListInstanceDeploys,
		// w1/m661, w1/m691).
		"serviceInstances": gqlutil.IDVerb(graphql.NewList(serviceInstanceGQLType), s.ListInstanceDeploys),
		// serviceNameAvailable: the create form's debounced availability check
		// (w4/m19), a bex extension backing the "Name is already in use" +
		// suggestion UX.
		"serviceNameAvailable": &graphql.Field{
			Type: nameAvailabilityGQLType,
			Args: graphql.FieldConfigArgument{
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.NameAvailable(p.Context, p.Args["name"].(string))
			},
		},
		// Custom domains — Render-dashboard-shaped queries.
		// cursor/limit + verificationStatus/domainType added in w7/m40 to match
		// the REST filters w7/m38 shipped; name and createdBefore/createdAfter in
		// w33/022. Omitting both cursor and limit keeps the full list (w2/m43).
		"customDomains": &graphql.Field{
			Type: graphql.NewList(customDomainGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"id":                 gqlutil.ReqArg(graphql.String),
				"name":               gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"verificationStatus": gqlutil.Arg(graphql.String),
				"domainType":         gqlutil.Arg(graphql.String),
				"createdBefore":      gqlutil.Arg(graphql.String),
				"createdAfter":       gqlutil.Arg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the limit, like the sibling
				// lists: an unauthorized caller reads the authz refusal,
				// never the limit's 400. The As seam in the head keeps
				// the verb the ListDomains call recorded.
				app, err := s.authorizeDomainsList(p.Context, p.Args["id"].(string))
				if err != nil {
					return nil, err
				}
				if _, _, err := gqlutil.PageLimitRange(p.Args, core.ZeroEveryRow); err != nil {
					return nil, err
				}
				out, err := s.listDomainsFetched(p.Context, app)
				if err != nil {
					return nil, err
				}
				out, err = filterDomains(out, domainFilter{
					Names:              gqlutil.StringList(p.Args["name"]),
					VerificationStatus: gqlutil.StrPtr(p.Args, "verificationStatus"), DomainType: gqlutil.StrPtr(p.Args, "domainType"),
					CreatedBefore: gqlutil.StrPtr(p.Args, "createdBefore"), CreatedAfter: gqlutil.StrPtr(p.Args, "createdAfter"),
				})
				if err != nil {
					return nil, err
				}
				return gqlutil.Page(p, core.ZeroEveryRow, out, func(d DomainView) string { return d.Name })
			},
		},
		"customDomain": gqlutil.ArgMutation(customDomainGQLType, "name", s.GetDomain),
		// blueprints: list known render.yaml stack sources for a workspace (w2/m15).
		"blueprints": &graphql.Field{
			Type: graphql.NewList(blueprintGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				views, err := s.ListBlueprints(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				// PageByID: REST and MCP answer id order (the store's is
				// newest-first), so an unpaged list sorts by id too (w2/121).
				return gqlutil.PageByID(p, core.ZeroEveryRow, views, func(b BlueprintView) string { return b.ID }, ids.Blueprint)
			},
		},
		// blueprint: fetch a single blueprint by id (w7/m27 — dashboard detail page).
		"blueprint": &graphql.Field{
			Type: blueprintGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetBlueprintByID(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"))
			},
		},
		// blueprintNameExists: live uniqueness check while typing a Blueprint's name
		// in Settings, matching Render's blueprintNameExists(name, ownerId) (w3/140).
		// Optional blueprintId (exs- or blp- form) excepts that Blueprint's own name.
		"blueprintNameExists": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"name":        gqlutil.ReqArg(graphql.String),
				"ownerId":     gqlutil.Arg(graphql.String),
				"blueprintId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.BlueprintNameExists(p.Context, gqlutil.Str(p.Args, "ownerId"), p.Args["name"].(string), gqlutil.Str(p.Args, "blueprintId"))
			},
		},
		// blueprintPlannedSync: the plan a created Blueprint waits to have approved,
		// null when there is none (w2/m256 t012).
		"blueprintPlannedSync": &graphql.Field{
			Type: syncWithPlanGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				planned, err := s.PlannedSync(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				return plannedSyncValue(planned), nil
			},
		},
		// validateBlueprint: dry-run parse render.yaml content — per-entry errors, no apply (w2/m15).
		"validateBlueprint": &graphql.Field{
			Type: blueprintValidationGQLType,
			Args: graphql.FieldConfigArgument{
				"bexYaml":     gqlutil.ReqArg(graphql.String),
				"ownerId":     gqlutil.Arg(graphql.String),
				"blueprintId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ValidateBlueprint(p.Context, gqlutil.Str(p.Args, "ownerId"), p.Args["bexYaml"].(string), gqlutil.Str(p.Args, "blueprintId"))
			},
		},
		// generateBlueprint: export selected resources as render.yaml (w8/m22).
		"generateBlueprint": &graphql.Field{
			Type: generatedBlueprintGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":     gqlutil.Arg(graphql.String),
				"serviceIds":  gqlutil.Arg(graphql.NewList(graphql.String)),
				"postgresIds": gqlutil.Arg(graphql.NewList(graphql.String)),
				"keyValueIds": gqlutil.Arg(graphql.NewList(graphql.String)),
				"envGroupIds": gqlutil.Arg(graphql.NewList(graphql.String)),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GenerateBlueprint(p.Context, GenerateBlueprintRequest{
					OwnerID:     gqlutil.Str(p.Args, "ownerId"),
					ServiceIDs:  gqlutil.StringList(p.Args["serviceIds"]),
					PostgresIDs: gqlutil.StringList(p.Args["postgresIds"]),
					KeyValueIDs: gqlutil.StringList(p.Args["keyValueIds"]),
					EnvGroupIDs: gqlutil.StringList(p.Args["envGroupIds"]),
				})
			},
		},
		// blueprintPreview: fetch a repo's render.yaml and dry-run validate it before
		// any create — the dashboard's Render-parity Review step.
		"blueprintPreview": &graphql.Field{
			Type: blueprintPreviewGQLType,
			Args: graphql.FieldConfigArgument{
				"repo": gqlutil.ReqArg(graphql.String),
				// branch defaults to the repository's default branch (w4/532).
				"branch":  gqlutil.Arg(graphql.String),
				"path":    gqlutil.Arg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
				// blueprintId previews on behalf of an existing blueprint, in
				// its own mode, so its own resources never conflict with it.
				"blueprintId": gqlutil.Arg(graphql.String),
				// existingResources reviews a not-yet-created Blueprint as
				// adopt (the default) or create_new (w8/m153).
				"existingResources": gqlutil.Arg(graphql.String),
				// name is the name the create would send, when that is not
				// the repository's; suggestedName is worked out against it
				// (w8/250).
				"name": gqlutil.Arg(graphql.String),
				// commitId pins the read to an exact commit SHA instead of
				// resolving branch HEAD (w3/m719).
				"commitId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.previewBlueprintWith(p.Context, gqlutil.Str(p.Args, "ownerId"),
					p.Args["repo"].(string), gqlutil.Str(p.Args, "branch"), gqlutil.Str(p.Args, "path"),
					blueprintPreviewOptions{ForBlueprintID: gqlutil.Str(p.Args, "blueprintId"),
						ExistingResources: gqlutil.Str(p.Args, "existingResources"), Name: gqlutil.Str(p.Args, "name"),
						CommitID: gqlutil.Str(p.Args, "commitId")})
			},
		},
		// blueprintSyncs: sync run history for a blueprint (w2/m62), with the
		// plan waiting for approval on its first page, as Render's dashboard
		// lists it (w3/m678).
		"blueprintSyncs": &graphql.Field{
			Type: graphql.NewList(blueprintSyncGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the limit, like the sibling
				// lists: an unauthorized caller reads the authz refusal,
				// never the limit's 400. The As seam in the head keeps
				// the verb the service call recorded.
				ctx, bpID, err := s.authorizeBlueprintSyncsList(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				limit, err := gqlutil.PageLimitOrDefault(p.Args, core.ZeroFirstThousand)
				if err != nil {
					return nil, err
				}
				return s.listBlueprintSyncsFetched(ctx, bpID, gqlutil.Str(p.Args, "cursor"), limit, true)
			},
		},
	}
	// Disk reads live in their own file beside the disk verbs (disks.go).
	maps.Copy(fields, s.diskGQLQueryFields())
	maps.Copy(fields, s.diskSnapshotGQLQueryFields())
	maps.Copy(fields, s.buildSourceGQLQueryFields())
	maps.Copy(fields, s.postgresAdminAppGQLQueryFields())
	maps.Copy(fields, s.blueprintSyncGQLQueryFields())
	maps.Copy(fields, s.customDomainEligibilityQueries())
	s.enrichServiceGQLFields(fields)
	return fields
}

// GraphQLMutation returns the lifecycle mutations (Render dashboard names
// suspendService / resumeService / restartServer).
func (s *Service) GraphQLMutation() graphql.Fields {
	// confirmIDArgs is gqlutil.IDArg() plus an optional confirm — used by the
	// verbs w6/m19's protected-environment guard can block (suspendService,
	// deleteService below); confirm is a no-op (never read) for verbs whose
	// Args omit it, since verb reads it with a safe comma-ok assert.
	confirmIDArgs := func() graphql.FieldConfigArgument {
		return graphql.FieldConfigArgument{
			"id":      gqlutil.ReqArg(graphql.String),
			"confirm": gqlutil.Arg(graphql.String),
		}
	}
	verb := func(fn func(context.Context, string) (AppView, error)) graphql.FieldResolveFn {
		return func(p graphql.ResolveParams) (any, error) {
			confirm := gqlutil.Str(p.Args, "confirm")
			ctx := core.WithConfirm(p.Context, confirm)
			return fn(ctx, p.Args["id"].(string))
		}
	}
	fields := graphql.Fields{
		// createService: create-or-update a service (the create half of the
		// lifecycle). A bex extension — the create mutation's name/shape is not
		// confirmed against a live Render dashboard capture (same caveat as
		// updateServicePlan/scaleService); it follows their scalar-arg convention.
		// One of repo/image is required, the rest fall back to platform defaults.
		"createService": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"name": gqlutil.ReqArg(graphql.String),
				// ownerId is the workspace to create IN (w6/m14) — the write-side
				// twin of the services list filter above, and the same optional
				// contract REST's create body has: omitted => the caller's default
				// workspace; a workspace they don't belong to => forbidden.
				"ownerId":              gqlutil.Arg(graphql.String),
				"environmentId":        gqlutil.Arg(graphql.String),
				"type":                 gqlutil.Arg(graphql.String), // web_service (default) | private_service | background_worker | cron_job
				"schedule":             gqlutil.Arg(graphql.String), // cron expression, required when type is cron_job
				"command":              gqlutil.Arg(graphql.String), // overrides the image's entrypoint for a cron_job
				"repo":                 gqlutil.Arg(graphql.String),
				"image":                gqlutil.Arg(graphql.String),
				"buildSourceId":        gqlutil.Arg(graphql.String),
				"registryCredentialId": gqlutil.Arg(graphql.String),
				"branch":               gqlutil.Arg(graphql.String),
				"rootDir":              gqlutil.Arg(graphql.String),       // subdirectory of repo to build from (monorepo support)
				"buildFilter":          gqlutil.Arg(buildFilterInputType), // Render's Build Filters: globs gating push auto-deploys
				"runtime":              gqlutil.Arg(graphql.String),       // Render runtime: native language | docker | image
				"buildCommand":         gqlutil.Arg(graphql.String),
				"startCommand":         gqlutil.Arg(graphql.String),
				"dockerCommand":        gqlutil.Arg(graphql.String),
				// dockerfilePath is Render's Dockerfile Path, relative to rootDir; docker runtime only.
				"dockerfilePath": gqlutil.Arg(graphql.String),
				// dockerContext is Render's Docker Build Context Directory,
				// relative to rootDir; Dockerfile builds only (w8/m128).
				"dockerContext": gqlutil.Arg(graphql.String),
				"builder":       gqlutil.Arg(graphql.String), // auto (default) | buildpack | dockerfile
				"plan":          gqlutil.Arg(graphql.String),
				// region is Render's; checked and recorded like every create
				// surface (w8/152, ADR128).
				"region":     gqlutil.Arg(graphql.String),
				"autoDeploy": gqlutil.Arg(graphql.Boolean),
				// autoDeployTrigger: off | commit | checksPass (w1/m181); sent
				// with autoDeploy it is refused, as on REST (w8/347).
				"autoDeployTrigger": gqlutil.Arg(graphql.String),
				// notifyOnFail is Render's per-service deploy-failure notification
				// override (default | notify | ignore); omitted => "default".
				"notifyOnFail": gqlutil.Arg(graphql.String),
				// port is refused; PORT sets it (w1/m1203).
				"port": &graphql.ArgumentConfig{
					Type:        graphql.Int,
					Description: "Deprecated: " + portDeprecation,
				},
				"replicas": gqlutil.Arg(graphql.Int),
				// envVars sets literal (non-secret) environment variables at create time
				// (Render parity, w5/m19): REST/MCP parity — those surfaces accepted
				// envVars at create since w2/m2; GraphQL now reaches the same shape.
				// envVars: reuses gqlutil.EnvVarInputType (shared with secrets.setEnvVars
				// to avoid duplicate type names in the composed schema).
				"envVars":     gqlutil.Arg(graphql.NewList(gqlutil.EnvVarInputType)),
				"secretFiles": gqlutil.Arg(graphql.NewList(secretFileInputType)),
				// static_site create fields.
				"publishPath":             gqlutil.Arg(graphql.String),
				"routes":                  gqlutil.Arg(graphql.NewList(staticRouteInputType)),
				"headers":                 gqlutil.Arg(graphql.NewList(staticHeaderInputType)),
				"healthCheckPath":         gqlutil.Arg(graphql.String),
				"maxShutdownDelaySeconds": gqlutil.Arg(graphql.Int),
				// preDeployCommand is Render's Pre-Deploy Command (spec.preDeployCommand, w1/m33).
				"preDeployCommand": gqlutil.Arg(graphql.String),
				// maintenanceMode is Render's maintenanceMode object at create time
				// (w1/m37); web_service only. Omitted => disabled.
				"maintenanceMode": gqlutil.Arg(maintenanceModeInputType),
				// disk is Render's create-time persistent disk (REST's
				// serviceDetails.disk, w4/m652): checked as REST checks it, so
				// a static site, a cron job, Free, more than one instance and
				// autoscaling are refused with REST's messages.
				"disk": gqlutil.Arg(serviceDiskInputType),
				// envGroups are the environment groups (`evg-` ids) the new
				// service links before its first deploy: Render's create form
				// sends its Linked Environment Groups under this name (w4/731).
				// REST and MCP take none, as Render's POST /v1/services has none.
				"envGroups": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				// Description-aware service allowlist plus the legacy CIDR list.
				// Conflicting simultaneous values are rejected by Core.
				"ipAllowList":        gqlutil.Arg(graphql.NewList(graphql.String)),
				"ipAllowListEntries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
				// dryRun, when true, returns the resolved spec without any writes (w2/m29).
				"dryRun": gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging any argument below: an
				// unauthorized caller reads the authz refusal, not
				// the argument's 400.
				if _, err := s.authorizeCreate(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "type"), gqlCreateKeyGrantNeeds(p.Args)); err != nil {
					return nil, err
				}
				req, err := gqlCreateRequest(p.Args)
				if err != nil {
					return nil, err
				}
				v, err := s.Create(p.Context, req)
				return v, core.FieldAllowListArgs.Refusal(err, gqlutil.AllowList(p.Args["ipAllowListEntries"]))
			},
		},
		// deleteService: delete a service (the delete half of the lifecycle).
		// Returns a success boolean like deleteCustomDomain — there is no service
		// object left to return. A bex extension (Render's dashboard delete
		// mutation name wasn't captured), following the deleteCustomDomain shape.
		"deleteService": &graphql.Field{
			Type: graphql.Boolean,
			// confirm arms a delete blocked by w6/m19's protected-environment
			// guard (apps.ProtectedConfirmation) — a no-op otherwise.
			Args: confirmIDArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				confirm := gqlutil.Str(p.Args, "confirm")
				err := s.Delete(core.WithConfirm(p.Context, confirm), p.Args["id"].(string))
				return err == nil, err
			},
		},
		// updateCronJob: change a cron_job's schedule and/or command (w5/m18).
		// Rejected for a non-cron service (core.ErrBadRequest). schedule is
		// required; command is optional (empty clears the image-entrypoint override).
		"updateCronJob": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":       gqlutil.ReqArg(graphql.String),
				"schedule": gqlutil.ReqArg(graphql.String),
				"command":  gqlutil.Arg(graphql.String),
				"confirm":  gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				sched := p.Args["schedule"].(string)
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetCronJob(ctx, p.Args["id"].(string), &sched, gqlutil.StrPtr(p.Args, "command"))
			},
		},
		// runCronJob returns the deterministic pending run, matching REST's
		// Render-shaped trigger response instead of returning the parent service.
		"runCronJob": &graphql.Field{
			Type: cronRunGQLType, Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				run, _, err := s.TriggerCronRun(p.Context, p.Args["id"].(string), true)
				return run, err
			},
		},
		"cancelCronJobRun": &graphql.Field{
			Type: cronRunGQLType,
			Args: graphql.FieldConfigArgument{
				"serviceId": gqlutil.ReqArg(graphql.String),
				"runId":     gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.CancelCronRun(p.Context, p.Args["serviceId"].(string), p.Args["runId"].(string))
			},
		},
		// confirmIDArgs, not gqlutil.IDArg(): suspend can be blocked by w6/m19's
		// protected-environment guard, armed via the optional confirm arg.
		"suspendService": &graphql.Field{Type: serviceGQLType, Args: confirmIDArgs(), Resolve: verb(s.Suspend)},
		// setCacheProfile / purgeServiceCache: Render's edge caching for a
		// web service (w5/m151), the same verbs REST's PATCH and
		// POST …/cache/purge call.
		"setCacheProfile": gqlutil.ArgMutation(serviceGQLType, "profile", s.SetCacheProfile),
		// setRuntime: Render's runtime change (w5/m152), rebuilding the
		// service with the builder the runtime selects. buildCommand and
		// startCommand are the commands Render's change asks for unless the new
		// runtime is Docker, judged with it as REST PATCH judges the three
		// (w33/028).
		"setRuntime": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":           gqlutil.ReqArg(graphql.String),
				"runtime":      gqlutil.ReqArg(graphql.String),
				"buildCommand": gqlutil.Arg(graphql.String),
				"startCommand": gqlutil.Arg(graphql.String),
				"confirm":      gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetRuntime(ctx, p.Args["id"].(string), p.Args["runtime"].(string),
					gqlutil.StrPtr(p.Args, "buildCommand"), gqlutil.StrPtr(p.Args, "startCommand"))
			},
		},
		"purgeServiceCache": &graphql.Field{Type: serviceGQLType, Args: confirmIDArgs(), Resolve: verb(s.PurgeCache)},
		"resumeService":     &graphql.Field{Type: serviceGQLType, Args: gqlutil.IDArg(), Resolve: verb(s.Resume)},
		// restartServer moved to deploys.GraphQLMutation (w2/m30): routing through
		// deploys.Restart ensures every restart opens a deploy-history row.
		// updateServicePlan: a bex extension (naming unconfirmed against a live
		// Render dashboard capture — see the "plan" field comment above). It
		// returns the deploy the change opened in latestDeployId, which a cron
		// job's plan page opens, as Render's updateCronJobPlan returns its build
		// (w3/105).
		"updateServicePlan": gqlutil.PlanMutation(serviceGQLType, s.SetPlan, s.SetPlanDryRun),
		// setDisplayName relabels a service for humans while leaving its immutable
		// App name/id, platform hostname, and derived Kubernetes resources alone.
		// An empty displayName is refused (core.CheckTypedName).
		"setDisplayName": gqlutil.ArgMutation(serviceGQLType, "displayName", s.SetDisplayName),
		// setRegistryCredential binds an image-backed service or Dockerfile build
		// to one stored workspace credential. Empty clears the binding; the
		// service verb owns the same membership/source checks used by REST/MCP.
		"setRegistryCredential": gqlutil.ArgMutation(serviceGQLType, "registryCredentialId", s.SetRegistryCredential),
		// scaleService: Render's manual-scaling verb. numInstances mirrors the
		// REST scale body field; out-of-range is a GraphQL error (core.ErrBadRequest).
		"scaleService": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":           gqlutil.ReqArg(graphql.String),
				"numInstances": gqlutil.ReqArg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Scale(p.Context, p.Args["id"].(string), int32(p.Args["numInstances"].(int)))
			},
		},
		// createShellSession: mints a Browser Web Shell exec ticket the dashboard
		// terminal opens the gateway WebSocket with (docs/ADR035-ssh.md § Browser
		// Web Shell). bex extension over Render's GraphQL. Optional instanceId pins
		// one Ready replica; omitted selects a random one, matching native SSH.
		// 503 (ErrShellUnavailable) when the browser transport is unconfigured.
		"createShellSession": &graphql.Field{
			Type: shellSessionGQLType,
			Args: graphql.FieldConfigArgument{
				"id":         gqlutil.ReqArg(graphql.String),
				"instanceId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Read as left out, a blank instanceId opened the shell in any
				// running instance instead of the one the caller meant (w7/114).
				// The verb answers it after its authorization checks.
				return s.CreateShellSession(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "instanceId"),
					core.BlankArgument(gqlutil.StrPtr(p.Args, "instanceId"),
						"instanceId must name an instance of the service; leave it out to open the shell in any running one"))
			},
		},
		// setRootDir writes Render's Root Directory setting (spec.rootDir) on
		// an existing App and optionally the root-relative fields Render's
		// Verify Settings dialog reviews alongside it (buildCommand,
		// startCommand / command / dockerCommand, publishPath, dockerfilePath,
		// dockerContext; w35/m1081). Validated together through
		// preflightServicePatch so an invalid field writes nothing, and applied
		// in one patch opening at most one settings_change deploy.
		"setRootDir": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":             gqlutil.ReqArg(graphql.String),
				"rootDir":        gqlutil.ReqArg(graphql.String),
				"buildCommand":   gqlutil.Arg(graphql.String),
				"startCommand":   gqlutil.Arg(graphql.String),
				"command":        gqlutil.Arg(graphql.String),
				"dockerCommand":  gqlutil.Arg(graphql.String),
				"publishPath":    gqlutil.Arg(graphql.String),
				"dockerfilePath": gqlutil.Arg(graphql.String),
				"dockerContext":  gqlutil.Arg(graphql.String),
				"confirm":        gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id, rootDir := p.Args["id"].(string), p.Args["rootDir"].(string)
				buildCommand := gqlutil.StrPtr(p.Args, "buildCommand")
				startCommand := gqlutil.StrPtr(p.Args, "startCommand")
				command := gqlutil.StrPtr(p.Args, "command")
				dockerCommand := gqlutil.StrPtr(p.Args, "dockerCommand")
				publishPath := gqlutil.StrPtr(p.Args, "publishPath")
				dockerfilePath := gqlutil.StrPtr(p.Args, "dockerfilePath")
				dockerContext := gqlutil.StrPtr(p.Args, "dockerContext")
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				if buildCommand == nil && startCommand == nil && command == nil && dockerCommand == nil &&
					publishPath == nil && dockerfilePath == nil && dockerContext == nil {
					return s.SetRootDir(ctx, id, rootDir)
				}
				commandsSet := 0
				for _, cmd := range []*string{startCommand, command, dockerCommand} {
					if cmd != nil {
						commandsSet++
					}
				}
				patch := ServicePatch{
					RootDir:        &rootDir,
					BuildCommand:   buildCommand,
					StartCommand:   startCommand,
					Command:        command,
					PublishPath:    publishPath,
					DockerfilePath: dockerfilePath,
					DockerContext:  dockerContext,
				}
				if dockerCommand != nil {
					patch.StartCommand = dockerCommand
					patch.StartCommandKey = startCommandKeyDocker
				}
				return s.setRootDirWithSettings(ctx, id, patch, commandsSet > 1)
			},
		},
		// setBranch changes the Git branch a repo-backed service builds and
		// deploys from (Render's editable Branch field, w5/m48/t005). Delegates
		// to the shared source verb — the same path Render's REST PATCH `branch`
		// field takes — so validation and push-to-deploy semantics cannot drift
		// between surfaces. Empty restores the default "main".
		"setBranch": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"branch":  gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				branch := p.Args["branch"].(string)
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetSourceAndRegistryCredential(ctx, p.Args["id"].(string), sourcePatch{Branch: &branch})
			},
		},
		// setRepo switches the Git repository a service builds from (Render's
		// editable Source field, w5/m54, w4/m593). Accepts the confirmed build
		// settings Render's Update Source dialog collects (runtime, buildCommand,
		// startCommand / cron command, static-site publishPath) and applies them
		// atomically through ApplyServicePatch. When deploy is true (used by the
		// dashboard's Update Source), starts one deploy immediately and returns
		// its id in latestDeployId (null when the service is suspended); REST
		// PATCH and default callers keep save-without-deploy.
		"setRepo": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":           gqlutil.ReqArg(graphql.String),
				"repo":         gqlutil.ReqArg(graphql.String),
				"branch":       gqlutil.Arg(graphql.String),
				"runtime":      gqlutil.Arg(graphql.String),
				"buildCommand": gqlutil.Arg(graphql.String),
				"startCommand": gqlutil.Arg(graphql.String),
				"command":      gqlutil.Arg(graphql.String),
				"publishPath":  gqlutil.Arg(graphql.String),
				"confirm":      gqlutil.Arg(graphql.String),
				"deploy":       &graphql.ArgumentConfig{Type: graphql.Boolean, DefaultValue: false},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id, repo := p.Args["id"].(string), p.Args["repo"].(string)
				branch := gqlutil.StrPtr(p.Args, "branch")
				runtime := gqlutil.StrPtr(p.Args, "runtime")
				buildCommand := gqlutil.StrPtr(p.Args, "buildCommand")
				startCommand := gqlutil.StrPtr(p.Args, "startCommand")
				command := gqlutil.StrPtr(p.Args, "command")
				publishPath := gqlutil.StrPtr(p.Args, "publishPath")
				deploy, _ := p.Args["deploy"].(bool)
				if deploy {
					if err := s.RequireKeyGrant(p.Context, core.KeyDeploysRun); err != nil {
						return nil, err
					}
				}
				if startCommand != nil && command != nil {
					return nil, s.refuseServicePatch(p.Context, id, false, errBothCommands(startCommandKeyNative, "command"))
				}
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				var (
					updated AppView
					err     error
				)
				if runtime != nil || buildCommand != nil || startCommand != nil || command != nil || publishPath != nil {
					updated, err = s.ApplyServicePatch(ctx, id, ServicePatch{
						Repo: &repo, Branch: branch, Runtime: runtime,
						BuildCommand: buildCommand, StartCommand: startCommand,
						Command: command, PublishPath: publishPath,
					})
				} else {
					updated, err = s.SetSourceAndRegistryCredential(ctx, id, sourcePatch{Repo: &repo, Branch: branch})
				}
				if err != nil {
					return nil, err
				}
				if deploy {
					return s.triggerSourceDeploy(ctx, id, updated)
				}
				return updated, nil
			},
		},
		// setImage switches a service to a prebuilt container image (Render's
		// Update-Source repo→image half, w5/m76, w4/m593). The same shared source
		// verb as setRepo/setBranch and REST PATCH `image`, so mutual exclusion
		// and validation cannot drift; optional registryCredentialId is validated
		// against the image host before either reaches the App. When deploy is
		// true (used by Settings → Update Source), starts one deploy immediately
		// and returns its id in latestDeployId.
		"setImage": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":                   gqlutil.ReqArg(graphql.String),
				"image":                gqlutil.ReqArg(graphql.String),
				"registryCredentialId": gqlutil.Arg(graphql.String),
				"confirm":              gqlutil.Arg(graphql.String),
				"deploy":               &graphql.ArgumentConfig{Type: graphql.Boolean, DefaultValue: false},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id := p.Args["id"].(string)
				image := p.Args["image"].(string)
				deploy, _ := p.Args["deploy"].(bool)
				if deploy {
					if err := s.RequireKeyGrant(p.Context, core.KeyDeploysRun); err != nil {
						return nil, err
					}
				}
				patch := sourcePatch{Image: &image}
				if cred, ok := p.Args["registryCredentialId"].(string); ok {
					patch.RegistryCredentialID = &cred
				}
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				updated, err := s.SetSourceAndRegistryCredential(ctx, id, patch)
				if err != nil {
					return nil, err
				}
				if deploy {
					return s.triggerSourceDeploy(ctx, id, updated)
				}
				return updated, nil
			},
		},
		// setBuildCommand changes the build command for a repo-backed service.
		// Applies to static_site (the primary user) and native-runtime services.
		// The shared SetCommands verb also backs Render's REST PATCH shape; this
		// scalar setter is the dashboard-friendly GraphQL projection.
		"setBuildCommand": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"command": gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				command := p.Args["command"].(string)
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetCommands(ctx, p.Args["id"].(string), &command, nil)
			},
		},
		// setStartCommand changes the command used to start an existing service.
		// The shared SetCommands verb also backs Render's REST PATCH shape; this
		// scalar setter is the dashboard-friendly GraphQL projection.
		"setStartCommand": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"command": gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				command := p.Args["command"].(string)
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetCommands(ctx, p.Args["id"].(string), nil, &command)
			},
		},
		// setDockerfilePath changes Render's Dockerfile Path on an existing
		// repo-backed Docker service. Empty restores the default Dockerfile.
		"setDockerfilePath": gqlutil.ArgMutation(serviceGQLType, "dockerfilePath", s.SetDockerfilePath),
		// setDockerContext changes the Docker build context, relative to the
		// root directory as on Render (w8/m128). Empty restores the default.
		"setDockerContext": gqlutil.ArgMutation(serviceGQLType, "dockerContext", s.SetDockerContext),
		// setBuildFilter: the Settings → Build & Deploy Build Filters rows (w1/m34)
		// write Render's Build Filters (spec.buildFilter) — the glob patterns gating
		// git-push auto-deploys — on an existing App. Passing an all-empty object
		// clears the filter. Rejected for an image-backed App (nothing to build).
		// Follows the scalar/object-arg setter grammar (setRootDir/setStaticRoutes).
		"setBuildFilter": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":          gqlutil.ReqArg(graphql.String),
				"buildFilter": gqlutil.ReqArg(buildFilterInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetBuildFilter(p.Context, p.Args["id"].(string), gqlBuildFilterInput(p.Args, "buildFilter"))
			},
		},
		// setMaintenanceMode: the Settings → Maintenance Mode toggle (w1/m37)
		// writes Render's maintenanceMode object (spec.maintenanceMode) — takes a
		// web service offline behind an interstitial page without touching its
		// pods. Rejected for a non-web_service (core.ErrBadRequest).
		"setMaintenanceMode": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":              gqlutil.ReqArg(graphql.String),
				"maintenanceMode": gqlutil.ReqArg(maintenanceModeInputType),
				"confirm":         gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				in := gqlMaintenanceModeInput(p.Args, "maintenanceMode")
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				return s.SetMaintenanceMode(ctx, p.Args["id"].(string), *in)
			},
		},
		// setHealthCheckPath: the Settings → Health & Alerts health-check path
		// (w5/009). Changes spec.healthCheckPath — the path the startup,
		// readiness, and liveness probes GET (w1/m23/t001, w7/m81). An empty path clears the field and
		// selects the TCP probe instead (w7/m80), so this is the surface a caller
		// uses to move a service off the strict HTTP check. Rejected for
		// cron_job/background_worker (no HTTP port).
		"setHealthCheckPath": gqlutil.ArgMutation(serviceGQLType, "path", s.SetHealthCheckPath),
		// setMaxShutdownDelay changes Render's per-service SIGTERM grace window.
		// The shared service verb enforces 1-300, rejects cron/static services,
		// and takes only the default 30 on a service with a disk (w6/m548).
		"setMaxShutdownDelay": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"seconds": gqlutil.ReqArg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetMaxShutdownDelay(p.Context, p.Args["id"].(string), int32(p.Args["seconds"].(int)))
			},
		},
		// setPort set the port the container listens on. Deprecated: PORT sets
		// it, and any port but the service's own or 0 gets the 400 REST and MCP
		// give (portChange, w1/m1203).
		"setPort": &graphql.Field{
			Type:              serviceGQLType,
			DeprecationReason: portDeprecation,
			Args: graphql.FieldConfigArgument{
				"id":   gqlutil.ReqArg(graphql.String),
				"port": gqlutil.ReqArg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetPort(p.Context, p.Args["id"].(string), int32(p.Args["port"].(int)))
			},
		},
		// setPreDeployCommand: the Settings → Build & Deploy Pre-Deploy Command
		// field (w1/m33). Changes spec.preDeployCommand — the command run against
		// the new image before it serves traffic. An empty command clears the
		// step. Rejected for cron_job/static_site (the field doesn't apply).
		"setPreDeployCommand": gqlutil.ArgMutation(serviceGQLType, "command", s.SetPreDeployCommand),
		// setAutoDeploy: the Settings → Build & Deploy Auto-Deploy toggle (w2/m9)
		// flips whether a signed git push redeploys the App (spec.autoDeploy). A
		// bex extension name (Render's dashboard mutation is uncaptured), following
		// the scalar-arg convention.
		"setAutoDeploy": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"enabled": gqlutil.ReqArg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetAutoDeploy(p.Context, p.Args["id"].(string), p.Args["enabled"].(bool))
			},
		},
		// setAutoDeployTrigger: the Settings Auto-Deploy picker with Render's
		// three choices — off | commit | checksPass (w1/m181).
		"setAutoDeployTrigger": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"trigger": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetAutoDeployTrigger(p.Context, p.Args["id"].(string), p.Args["trigger"].(string))
			},
		},
		// setNotifyOnFail: the Settings → Notifications per-service override
		// (w4/m21, docs/render-artifacts/notify-on-fail.md). Changes
		// spec.notifyOnFail — default | notify | ignore, Render's exact
		// name/enum. Unrecognized value ⇒ core.ErrBadRequest.
		"setNotifyOnFail":        gqlutil.ArgMutation(serviceGQLType, "value", s.SetNotifyOnFail),
		"setNotificationsToSend": gqlutil.ArgMutation(serviceGQLType, "value", s.SetNotificationsToSend),
		// setPreviewNotificationsEnabled: default | false; true is refused by
		// name, as on REST's override PATCH (w9/112).
		"setPreviewNotificationsEnabled": gqlutil.ArgMutation(serviceGQLType, "value", s.SetPreviewNotificationsEnabled),
		// setSubdomainPolicy: the Settings → Custom Domains platform-subdomain
		// toggle (w7/m31). Changes spec.subdomainPolicy — enabled | disabled,
		// Render's exact renderSubdomainPolicy enum. "disabled" without a custom
		// domain ⇒ core.ErrBadRequest (would silently kill the service).
		"setSubdomainPolicy": gqlutil.ArgMutation(serviceGQLType, "policy", s.SetSubdomainPolicy),
		// setServiceIpAllowList replaces the inbound rule set of a web_service
		// or static_site. entries preserves descriptions; cidrs is the legacy
		// compatibility input. An empty list blocks every public request, so a
		// call that names neither argument is refused instead of being read as
		// one (w8/m157).
		"setServiceIpAllowList": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"cidrs":   gqlutil.Arg(graphql.NewList(graphql.String)),
				"entries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging any argument below: an
				// unauthorized caller reads the authz refusal, not
				// the argument's 400.
				if _, _, err := s.authorizeSetIPAllowList(p.Context, p.Args["id"].(string)); err != nil {
					return nil, err
				}
				_, entriesSet := p.Args["entries"]
				_, cidrsSet := p.Args["cidrs"]
				if !entriesSet && !cidrsSet {
					return nil, fmt.Errorf("%w: setServiceIpAllowList needs entries or cidrs; an empty list blocks all inbound traffic and the rule 0.0.0.0/0 allows all", core.ErrBadRequest)
				}
				entries := gqlutil.AllowList(p.Args["entries"])
				allowList, err := serviceAllowListInputs(core.SetAllowListArgs, entries, entriesSet,
					gqlutil.StringList(p.Args["cidrs"]), cidrsSet)
				if err != nil {
					return nil, err
				}
				v, err := s.SetIPAllowList(p.Context, p.Args["id"].(string), allowList)
				return v, core.SetAllowListArgs.Refusal(err, entries)
			},
		},
		// Static-site edge-rule mutations: replace the whole routes/headers list
		// (Render's bulk PUT), or change the publish directory. Rejected for a
		// non-static_site (core.ErrBadRequest).
		"setStaticRoutes": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":     gqlutil.ReqArg(graphql.String),
				"routes": gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(staticRouteInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				routes, err := gqlRouteInputs(p.Args, "routes", true)
				if err != nil {
					return nil, err
				}
				return s.SetRoutes(p.Context, p.Args["id"].(string), routes)
			},
		},
		"setStaticHeaders": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"headers": gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(staticHeaderInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				headers, err := gqlHeaderInputs(p.Args, "headers", true)
				if err != nil {
					return nil, err
				}
				return s.SetHeaders(p.Context, p.Args["id"].(string), headers)
			},
		},
		"setPublishPath": gqlutil.ArgMutation(serviceGQLType, "publishPath", s.SetPublishPath),
		// Custom domain mutations — Render-dashboard-shaped operation names.
		"addCustomDomain": gqlutil.ArgMutation(customDomainGQLType, "name", s.AddDomain),
		"deleteCustomDomain": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":   gqlutil.ReqArg(graphql.String),
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteDomain(p.Context, p.Args["id"].(string), p.Args["name"].(string))
				return err == nil, err
			},
		},
		// verifyCustomDomain checks the traffic DNS record now (the sweep also
		// does this automatically) and promotes a pointed claim into serving intent.
		"verifyCustomDomain": gqlutil.ArgMutation(customDomainGQLType, "name", s.VerifyDomain),
		// setAutoscaling: enable/update autoscaling on a service (mirrors Render's
		// PUT /v1/services/{id}/autoscaling). Returns the updated autoscaling config.
		"setAutoscaling": &graphql.Field{
			Type: autoscalingGQLType,
			Args: graphql.FieldConfigArgument{
				"id":                    gqlutil.ReqArg(graphql.String),
				"minInstances":          gqlutil.ReqArg(graphql.Int),
				"maxInstances":          gqlutil.ReqArg(graphql.Int),
				"targetCPUPercent":      gqlutil.Arg(graphql.Int),
				"targetMemoryPercent":   gqlutil.Arg(graphql.Int),
				"disabledCPUPercent":    gqlutil.Arg(graphql.Int),
				"disabledMemoryPercent": gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				req := SetAutoscalingRequest{
					MinInstances:          int32(p.Args["minInstances"].(int)),
					MaxInstances:          int32(p.Args["maxInstances"].(int)),
					TargetCPUPercent:      gqlInt32Ptr(p.Args, "targetCPUPercent"),
					TargetMemoryPercent:   gqlInt32Ptr(p.Args, "targetMemoryPercent"),
					DisabledCPUPercent:    gqlInt32Ptr(p.Args, "disabledCPUPercent"),
					DisabledMemoryPercent: gqlInt32Ptr(p.Args, "disabledMemoryPercent"),
				}
				return s.SetAutoscaling(p.Context, p.Args["id"].(string), req)
			},
		},
		// disableAutoscaling: disable autoscaling on a service (mirrors Render's
		// DELETE /v1/services/{id}/autoscaling). Returns true on success.
		"disableAutoscaling": &graphql.Field{
			Type: graphql.Boolean,
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteAutoscaling(p.Context, p.Args["id"].(string))
				return err == nil, err
			},
		},
		// createBlueprint: create a Git-connected Blueprint from a repo (w2/m62).
		"createBlueprint": &graphql.Field{
			Type: blueprintGQLType,
			Args: graphql.FieldConfigArgument{
				"repo": gqlutil.ReqArg(graphql.String),
				// branch defaults to the repository's default branch (w4/532).
				"branch":       gqlutil.Arg(graphql.String),
				"path":         gqlutil.Arg(graphql.String),
				"name":         gqlutil.Arg(graphql.String),
				"ownerId":      gqlutil.Arg(graphql.String),
				"envVarValues": gqlutil.Arg(graphql.NewList(blueprintEnvVarValueInputType)),
				"confirm":      gqlutil.Arg(graphql.String),
				// Render's existingResources (adopt, the default here, or
				// create_new) and the create_new suffix the preview reviewed
				// (w8/m153).
				"existingResources": gqlutil.Arg(graphql.String),
				"resourceSuffix":    gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				values, valuesErr := blueprintEnvVarValues(p.Args["envVarValues"])
				return s.CreateBlueprint(p.Context, gqlutil.Str(p.Args, "ownerId"), CreateBlueprintRequest{
					Repo:              p.Args["repo"].(string),
					Branch:            gqlutil.Str(p.Args, "branch"),
					Path:              gqlutil.Str(p.Args, "path"),
					Name:              gqlutil.Str(p.Args, "name"),
					EnvVarValues:      values,
					Confirm:           gqlutil.Str(p.Args, "confirm"),
					ExistingResources: gqlutil.Str(p.Args, "existingResources"),
					ResourceSuffix:    gqlutil.Str(p.Args, "resourceSuffix"),
					invalid: cmp.Or(blankBlueprintSource(gqlutil.StrPtr(p.Args, "name"), gqlutil.StrPtr(p.Args, "branch"), gqlutil.StrPtr(p.Args, "path")),
						blankExistingResources(gqlutil.StrPtr(p.Args, "existingResources")), valuesErr),
				})
			},
		},
		// syncBlueprint: re-apply a stored blueprint idempotently (w2/m15 + w2/m62).
		// If bexYaml is provided, the stored manifest is replaced before re-apply.
		// Optional commitId/path/repo pin the reviewed source (w8/m41); omit to
		// resolve the branch HEAD (auto-sync / older clients).
		"syncBlueprint": &graphql.Field{
			Type: syncBlueprintResultGQLType,
			Args: graphql.FieldConfigArgument{
				"id":       gqlutil.ReqArg(graphql.String),
				"bexYaml":  gqlutil.Arg(graphql.String),
				"ownerId":  gqlutil.Arg(graphql.String),
				"confirm":  gqlutil.Arg(graphql.String),
				"commitId": gqlutil.Arg(graphql.String),
				"path":     gqlutil.Arg(graphql.String),
				"repo":     gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				res, err := s.syncBlueprintAsSent(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"), sentBlueprintSync{
					BexYAML:  gqlutil.StrPtr(p.Args, "bexYaml"),
					CommitID: gqlutil.StrPtr(p.Args, "commitId"),
					Path:     gqlutil.StrPtr(p.Args, "path"),
					Repo:     gqlutil.StrPtr(p.Args, "repo"),
					Confirm:  gqlutil.Str(p.Args, "confirm"),
				})
				if err != nil {
					return nil, err
				}
				res.Stack.Services = s.gqlServices(p.Context, res.Stack.Services)
				return res, nil
			},
		},
		// updateBlueprint: PATCH name/autoSync/path (w2/m62) and branch (w2/065).
		"updateBlueprint": &graphql.Field{
			Type: blueprintGQLType,
			Args: graphql.FieldConfigArgument{
				"id":       gqlutil.ReqArg(graphql.String),
				"name":     gqlutil.Arg(graphql.String),
				"autoSync": gqlutil.Arg(graphql.Boolean),
				"path":     gqlutil.Arg(graphql.String),
				"branch":   gqlutil.Arg(graphql.String),
				"ownerId":  gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var name, bpPath, branch *string
				var autoSync *bool
				if v, ok := p.Args["name"].(string); ok {
					name = &v
				}
				if v, ok := p.Args["path"].(string); ok {
					bpPath = &v
				}
				if v, ok := p.Args["autoSync"].(bool); ok {
					autoSync = &v
				}
				if v, ok := p.Args["branch"].(string); ok {
					branch = &v
				}
				return s.UpdateBlueprint(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"), UpdateBlueprintRequest{
					Name:     name,
					AutoSync: autoSync,
					Path:     bpPath,
					Branch:   branch,
				})
			},
		},
		// disconnectBlueprint: stop syncing + hide; resources remain (w2/m62).
		"disconnectBlueprint": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DisconnectBlueprint(p.Context, p.Args["id"].(string), gqlutil.Str(p.Args, "ownerId"))
				return err == nil, err
			},
		},
	}
	maps.Copy(fields, s.diskGQLMutationFields())
	maps.Copy(fields, s.diskSnapshotGQLMutationFields())
	maps.Copy(fields, s.onboardingGraphQLMutations())
	maps.Copy(fields, s.buildSourceGQLMutationFields())
	maps.Copy(fields, s.postgresAdminAppGQLMutationFields())
	s.enrichServiceGQLFields(fields)
	return fields
}

// lastDeployedAtResolve resolves Service.lastDeployedAt through the read
// gqlServices gave every service of the answer.
func lastDeployedAtResolve(p graphql.ResolveParams) (any, error) {
	a, ok := p.Source.(AppView)
	if !ok || a.lastDeployed == nil {
		return nil, nil
	}
	times, err := a.lastDeployed()
	if err != nil {
		return nil, err
	}
	at, ok := times[a.ID]
	if !ok {
		return nil, nil
	}
	return at.UTC().Format(time.RFC3339Nano), nil
}

// gqlServices projects a GraphQL page of services through linkedBuildView,
// reading each linked build source at most once per page — matching REST's
// restServices (w3/070) and MCP's mcpServices (w3/071) — and gives them the
// images they run and one shared read of their last deploy times.
func (s *Service) gqlServices(ctx context.Context, apps []AppView) []AppView {
	if len(apps) == 0 {
		return apps
	}
	carriers, images := map[string]*appv1alpha1.App{}, s.runningImages(ctx, apps)
	lastDeployed := sync.OnceValues(func() (map[string]time.Time, error) { return s.lastDeployedAt(ctx, apps) })
	out := make([]AppView, len(apps))
	for i, app := range apps {
		out[i] = s.linkedBuildView(ctx, app, carriers)
		out[i].ServingImage = cmp.Or(images[app.ID], app.ServingImage)
		out[i].lastDeployed = lastDeployed
	}
	return out
}

func (s *Service) gqlService(ctx context.Context, app AppView) AppView {
	return s.gqlServices(ctx, []AppView{app})[0]
}

// enrichServiceGQLFields wraps every GraphQL field returning serviceGQLType so
// single-service queries and mutations project linked build sources through
// linkedBuildView consistently with REST, MCP, and services(ownerId).
func (s *Service) enrichServiceGQLFields(fields graphql.Fields) {
	for _, f := range fields {
		if f.Type != serviceGQLType || f.Resolve == nil {
			continue
		}
		orig := f.Resolve
		f.Resolve = func(p graphql.ResolveParams) (any, error) {
			res, err := orig(p)
			if err != nil {
				return nil, err
			}
			if app, ok := res.(AppView); ok {
				return s.gqlService(p.Context, app), nil
			}
			return res, nil
		}
	}
}

// latestDeployIDOf is the latestDeployId resolver's body, exported to the
// package's tests so the populated-create-path control can assert it without
// standing up a create. See the field's comment for why empty means null.
func latestDeployIDOf(a AppView) any {
	if a.LatestDeployID == "" {
		return nil
	}
	return a.LatestDeployID
}
