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

package keyvalue

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// The GraphQL noun is "keyValue" — matching bex's own KeyValue CRD and Render's
// current "Key Value" product branding (the same way the postgres feature's
// GraphQL noun "database" matches its Database CRD). If a live Render dashboard
// capture ever shows a legacy "redis" noun, that is a rename follow-up recorded
// in docs/ADR018-render-parity.md, not a silent divergence.
var keyValueGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "KeyValue",
	Fields: graphql.Fields{
		"id":               gqlutil.StrField(func(v KeyValueView) any { return v.ID }),
		"name":             gqlutil.StrField(func(v KeyValueView) any { return v.Name }),
		"plan":             gqlutil.StrField(func(v KeyValueView) any { return v.Plan }),
		"version":          gqlutil.StrField(func(v KeyValueView) any { return v.Version }),
		"status":           gqlutil.StrField(func(v KeyValueView) any { return v.Status }),
		"suspended":        gqlutil.StrField(func(v KeyValueView) any { return v.Suspended }),
		"suspenders":       gqlutil.StrsField(func(v KeyValueView) any { return v.Suspenders }),
		"statusReason":     gqlutil.OptionalStrField(func(v KeyValueView) any { return v.StatusReason }),
		"statusReasonCode": gqlutil.OptionalStrField(func(v KeyValueView) any { return v.StatusReasonCode }),
		"createdAt":        gqlutil.StrField(func(v KeyValueView) any { return v.CreatedAt }),
		"updatedAt":        gqlutil.StrField(func(v KeyValueView) any { return v.UpdatedAt }),
		"region":           gqlutil.StrField(func(v KeyValueView) any { return v.Region }),
		"dataCenter":       gqlutil.DataCenterField(func(v KeyValueView) datacenters.DataCenter { return v.DataCenter }),
		"dashboardUrl":     gqlutil.StrField(func(v KeyValueView) any { return v.DashboardURL }),
		"externalHost":     gqlutil.StrField(func(v KeyValueView) any { return v.ExternalHost }),
		// externalUrlHost: the host the External URL names, private or not;
		// the Environment editor's Use Internal URL matches a pasted URL on it
		// (w1/m699, bex extension).
		"externalUrlHost": gqlutil.OptionalStrField(func(v KeyValueView) any { return v.ExternalURLHost }),
		"public":          gqlutil.BoolField(func(v KeyValueView) any { return v.Public }),
		// externalCertificate: publiclyTrusted once the external endpoint is
		// open, pending or failed before that and once its certificate has
		// expired, null for a private store (w4/m357).
		"externalCertificate":       gqlutil.OptionalStrField(func(v KeyValueView) any { return v.ExternalCertificate }),
		"externalCertificateReason": gqlutil.OptionalStrField(func(v KeyValueView) any { return v.ExternalCertificateReason }),
		"internalAuth":              gqlutil.BoolField(func(v KeyValueView) any { return v.InternalAuth }),
		// internalAuthOptional: the proxy-cutover status behind the
		// Environment editor's Use Internal URL — the served internal URL
		// carries no credentials exactly while this is set and internalAuth
		// is off (w1/m699, bex extension).
		"internalAuthOptional": gqlutil.BoolField(func(v KeyValueView) any { return v.InternalAuthOptional }),
		// externalAccessRestarts: turning external access on would restart the
		// store (an older store's first enable, w4/m233; a store that switches TLS
		// at runtime never restarts for it, w8/m134). bex extension.
		"externalAccessRestarts": gqlutil.BoolField(func(v KeyValueView) any { return v.ExternalAccessRestarts }),
		"ipAllowList":            gqlutil.StrsField(func(v KeyValueView) any { return core.AllowListCIDRs(v.IPAllowList) }),
		"ipAllowListEntries":     gqlutil.Typed(graphql.NewList(gqlutil.IPAllowEntryType), func(v KeyValueView) any { return v.IPAllowList }),
		"maxmemoryPolicy":        gqlutil.StrField(func(v KeyValueView) any { return v.MaxmemoryPolicy }),
		"persistenceMode":        gqlutil.StrField(func(v KeyValueView) any { return v.PersistenceMode }),
		"ownerId":                gqlutil.StrField(func(v KeyValueView) any { return v.OwnerID }),
		"projectId":              gqlutil.OptionalStrField(func(v KeyValueView) any { return v.ProjectID }),
		"environmentId":          gqlutil.OptionalStrField(func(v KeyValueView) any { return v.EnvironmentID }),
		// blueprintId: the Blueprint managing this instance, null when nothing
		// does (w4/m125, bex extension).
		"blueprintId": gqlutil.OptionalStrField(func(v KeyValueView) any { return v.BlueprintID }),
		// inMemory: Render's in-memory Free Key Value, no disk, so a restart
		// or an upgrade deletes its data (w4/m726). bex extension.
		"inMemory": gqlutil.BoolField(func(v KeyValueView) any { return v.InMemory }),
	},
})

// keyValueInstanceTypeGQLType renders KeyValueInstanceType — the create dialog's
// plan-picker source, the managed key-value sibling of databaseInstanceTypes. A
// bex extension (Render's dashboard has no public query to mirror), REST/MCP-free
// by design and recorded in the milestone rather than left silently asymmetric.
var keyValueInstanceTypeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "KeyValueInstanceType",
	Fields: graphql.Fields{
		"id":         gqlutil.StrField(func(t KeyValueInstanceType) any { return t.ID }),
		"name":       gqlutil.StrField(func(t KeyValueInstanceType) any { return t.Name }),
		"cpu":        gqlutil.StrField(func(t KeyValueInstanceType) any { return t.CPU }),
		"memory":     gqlutil.StrField(func(t KeyValueInstanceType) any { return t.Memory }),
		"storageGB":  gqlutil.IntField(func(t KeyValueInstanceType) any { return t.StorageGB }),
		"monthlyUsd": gqlutil.StrField(func(t KeyValueInstanceType) any { return t.MonthlyUSD }),
		// The plan's connection limit, shown beside its RAM as on Render's plan
		// cards (w6/m459).
		"connectionLimit": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(t KeyValueInstanceType) any { return t.ConnectionLimit }),
		// A paused tier is listed but not selectable.
		"available":         gqlutil.ReqBoolField(func(t KeyValueInstanceType) any { return t.Available }),
		"unavailableReason": gqlutil.ReqStrField(func(t KeyValueInstanceType) any { return t.UnavailableReason }),
	},
})

var keyValueConnectionInfoGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "KeyValueConnectionInfo",
	Fields: graphql.Fields{
		"internalConnectionString":  gqlutil.StrField(func(v KeyValueConnectionInfo) any { return v.InternalConnectionString }),
		"externalConnectionString":  gqlutil.StrField(func(v KeyValueConnectionInfo) any { return v.ExternalConnectionString }),
		"cliCommand":                gqlutil.StrField(func(v KeyValueConnectionInfo) any { return v.CLICommand }),
		"externalCertificate":       gqlutil.OptionalStrField(func(v KeyValueConnectionInfo) any { return v.ExternalCertificate }),
		"externalCertificateReason": gqlutil.OptionalStrField(func(v KeyValueConnectionInfo) any { return v.ExternalCertificateReason }),
	},
})

// keyValueLogGQLType is one Valkey log line — timestamp, message, and labels
// (instance, type). Mirrors databaseLogGQLType in postgres/graphql.go.
var keyValueLogGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "KeyValueLogEntry",
	Fields: graphql.Fields{
		"timestamp": gqlutil.StrField(func(e KeyValueLogEntry) any { return e.Timestamp }),
		"message":   gqlutil.StrField(func(e KeyValueLogEntry) any { return e.Message }),
		"instance":  gqlutil.StrField(func(e KeyValueLogEntry) any { return e.Labels["instance"] }),
		"type":      gqlutil.StrField(func(e KeyValueLogEntry) any { return e.Labels["type"] }),
	},
})

// GraphQLQuery returns the key-value read fields.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"keyValues": &graphql.Field{
			Type: graphql.NewList(keyValueGQLType),
			Args: gqlutil.DatastoreFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				// ownerId mirrors Render's REST/MCP key-value list filter (w6/m4/t002).
				"ownerId": gqlutil.Arg(graphql.String),
				// Keep the dashboard's existing [KeyValue] result shape; these optional
				// args only select a stable page when a caller opts in.
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ownerID := gqlutil.Str(p.Args, "ownerId")
				out, err := s.ListKeyValues(p.Context, ownerID)
				if err != nil {
					return nil, err
				}
				keep, err := gqlutil.DatastoreFilterOf(p.Args, gqlutil.AnySuspended)
				if err != nil {
					return nil, err
				}
				// An environment the caller cannot find, as REST answers it
				// (w6/421).
				if err := core.FirstEnvironmentNotFound(p.Context, gqlutil.StringList(p.Args["environmentId"]), s.EnvironmentWorkspace); err != nil {
					return nil, err
				}
				out = core.Filter(out, func(kv KeyValueView) bool {
					return keep(gqlutil.DatastoreRow{ID: kv.ID, Name: kv.Name, EnvironmentID: kv.EnvironmentID, Region: kv.Region,
						Suspended: kv.Suspended, CreatedAt: kv.CreatedAt, UpdatedAt: kv.UpdatedAt})
				})
				// PageByID: REST answers id order, so an unpaged list sorts
				// by id too (w2/121) — the cluster-wide store list orders by
				// namespace then name and disagrees mid-cutover.
				return gqlutil.PageByID(p, core.ZeroEveryRow, out, func(kv KeyValueView) string { return kv.ID }, ids.KeyValue)
			},
		},
		"keyValue": gqlutil.IDVerb(keyValueGQLType, s.GetKeyValue),
		// keyValueActions projects the lifecycle verbs' per-store decisions
		// (ADR087, w6/m136): no restart row — Key Value has no restart verb
		// and the projection must not invent one. A bex extension.
		"keyValueActions":        gqlutil.OwnedIDVerb(gqlutil.ActionDecisionsOut, s.ActionCapabilities),
		"keyValueConnectionInfo": gqlutil.IDVerb(keyValueConnectionInfoGQLType, s.KeyValueConnectionInfo),
		"keyValueInstanceTypes": &graphql.Field{ // bex extension backing the create dialog's plan picker
			Type:    graphql.NewList(keyValueInstanceTypeGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) { return s.InstanceTypes(p.Context) },
		},
		"keyValueIpAllowList": &graphql.Field{ // strings; the KeyValue type's ipAllowListEntries carries descriptions
			Type: graphql.NewList(graphql.String),
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				list, err := s.GetIPAllowList(p.Context, p.Args["id"].(string))
				if err != nil {
					return nil, err
				}
				return core.AllowListCIDRs(list), nil
			},
		},
		// --- logs (w3/m30) ---
		"keyValueLogs": &graphql.Field{
			Type: graphql.NewList(keyValueLogGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"id":        gqlutil.ReqArg(graphql.String),
				"text":      gqlutil.Arg(graphql.String),
				"startTime": gqlutil.Arg(graphql.String),
				"endTime":   gqlutil.Arg(graphql.String),
				"direction": gqlutil.Arg(graphql.String),
				"instance":  gqlutil.Arg(graphql.NewList(graphql.String)),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Raw filter inputs ride through unresolved so authorization
				// runs before input validation, like databaseLogs.
				var limitPtr *int
				if v, ok := p.Args["limit"].(int); ok {
					limitPtr = &v
				}
				return s.QueryKeyValueLogs(p.Context, p.Args["id"].(string), KeyValueLogQuery{
					Search:       gqlutil.Str(p.Args, "text"),
					StartTimeRaw: gqlutil.StrPtr(p.Args, "startTime"),
					EndTimeRaw:   gqlutil.StrPtr(p.Args, "endTime"),
					LimitPtr:     limitPtr,
					Direction:    gqlutil.Str(p.Args, "direction"),
					Instance:     gqlutil.StringList(p.Args["instance"]),
				})
			},
		},
	}
}

// GraphQLMutation returns the create / delete / suspend / resume mutations.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createKeyValue": &graphql.Field{
			Type: keyValueGQLType,
			Args: graphql.FieldConfigArgument{
				"name": gqlutil.ReqArg(graphql.String),
				// ownerId is the workspace to create IN (w6/m14) — the write-side
				// twin of the key-value list filter; optional, defaulting to the
				// caller's default workspace, forbidden for a non-member.
				"ownerId":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
				"plan":          gqlutil.Arg(graphql.String),
				"region":        gqlutil.Arg(graphql.String),
				"storageGB":     gqlutil.Arg(graphql.Int),
				"public":        gqlutil.Arg(graphql.Boolean),
				"ipAllowList":   gqlutil.Arg(graphql.NewList(graphql.String)),
				// ipAllowListEntries is the description-carrying form (w4/m24);
				// when present it wins over ipAllowList.
				"ipAllowListEntries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
				"maxmemoryPolicy":    gqlutil.Arg(graphql.String),
				"persistenceMode":    gqlutil.Arg(graphql.String),
				// dryRun, when true, returns the resolved spec without any writes (w2/m29).
				"dryRun": gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				entries := gqlutil.AllowList(p.Args["ipAllowListEntries"])
				allowList := core.AllowListOrCIDRs(entries, gqlutil.StringList(p.Args["ipAllowList"]))
				kv, err := s.CreateKeyValue(p.Context, CreateKeyValueRequest{
					Name:                p.Args["name"].(string),
					OwnerID:             gqlutil.Str(p.Args, "ownerId"),
					EnvironmentID:       gqlutil.Str(p.Args, "environmentId"),
					invalid:             core.BlankEnvironment(gqlutil.StrPtr(p.Args, "environmentId"), core.CreateInNoEnvironment),
					Plan:                gqlutil.Str(p.Args, "plan"),
					planSent:            gqlutil.StrPtr(p.Args, "plan") != nil,
					Region:              gqlutil.Str(p.Args, "region"),
					regionSent:          gqlutil.StrPtr(p.Args, "region") != nil,
					StorageGB:           int32(gqlutil.Int(p.Args, "storageGB")),
					Public:              CreateExposure(gqlutil.BoolPtr(p.Args, "public"), allowList),
					MaxmemoryPolicy:     gqlutil.Str(p.Args, "maxmemoryPolicy"),
					maxmemoryPolicySent: gqlutil.StrPtr(p.Args, "maxmemoryPolicy") != nil,
					PersistenceMode:     gqlutil.Str(p.Args, "persistenceMode"),
					persistenceModeSent: gqlutil.StrPtr(p.Args, "persistenceMode") != nil,
					IPAllowList:         allowList,
					DryRun:              gqlutil.Bool(p.Args, "dryRun"),
				})
				return kv, core.FieldAllowListArgs.Refusal(err, entries)
			},
		},
		"deleteKeyValue": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteKeyValue(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string))
				return err == nil, err
			},
		},
		"updateKeyValuePlan": withDescription(gqlutil.PlanMutation(keyValueGQLType, s.SetPlan, s.SetPlanDryRun), updateKeyValuePlanDescription),
		// setKeyValueMaxmemoryPolicy is the GraphQL/MCP mirror of the REST PATCH's
		// maxmemoryPolicy field (w7/m45): the per-field verb pattern updateKeyValuePlan
		// / setKeyValueIpAllowList already follow, routed through the shared
		// UpdateKeyValue so all surfaces normalize + validate the policy identically.
		"setKeyValueMaxmemoryPolicy": withDescription(gqlutil.PatchMutation(keyValueGQLType, "maxmemoryPolicy",
			func(policy string) KeyValuePatch { return KeyValuePatch{MaxmemoryPolicy: &policy} },
			s.UpdateKeyValue, s.UpdateKeyValueDryRun), setKeyValueMaxmemoryPolicyDescription),
		// setKeyValuePersistenceMode is the sibling of setKeyValueMaxmemoryPolicy
		// (w6/m127): persistenceMode becomes updatable post-create through the same
		// shared UpdateKeyValue, so a store created on `off` can reach durable
		// persistence without being recreated. Render's PATCH input carries it too.
		"setKeyValuePersistenceMode": withDescription(gqlutil.PatchMutation(keyValueGQLType, "persistenceMode",
			func(mode string) KeyValuePatch { return KeyValuePatch{PersistenceMode: &mode} },
			s.UpdateKeyValue, s.UpdateKeyValueDryRun), setKeyValuePersistenceModeDescription),
		"renameKeyValue": gqlutil.PatchMutation(keyValueGQLType, "name",
			func(name string) KeyValuePatch { return KeyValuePatch{Name: &name} },
			s.UpdateKeyValue, s.UpdateKeyValueDryRun),
		"suspendKeyValue": &graphql.Field{
			Type: keyValueGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Suspend(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string))
			},
		},
		"resumeKeyValue": gqlutil.IDVerb(keyValueGQLType, s.Resume),
		// Enable-only: open unauthenticated internal connections drop.
		"enableKeyValueInternalAuth": gqlutil.IDVerb(keyValueGQLType, s.EnableInternalAuth),
		// setKeyValuePublic is the explicit external-endpoint control (w4/m116),
		// overriding the publication a nonempty or empty allowlist infers.
		// confirm carries the restart phrase a first enable needs on a
		// Persistence Off store (w4/m233).
		"setKeyValuePublic": &graphql.Field{
			Type: keyValueGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"public":  gqlutil.ReqArg(graphql.Boolean),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				public := p.Args["public"].(bool)
				return s.UpdateKeyValue(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string), KeyValuePatch{Public: &public})
			},
		},
		"setKeyValueIpAllowList": &graphql.Field{
			Type: keyValueGQLType,
			Args: graphql.FieldConfigArgument{
				"id":    gqlutil.ReqArg(graphql.String),
				"cidrs": gqlutil.Arg(graphql.NewList(graphql.String)),
				// entries is the description-carrying form; precedence over cidrs
				// lives in core.AllowListOrCIDRs.
				"entries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				entries := gqlutil.AllowList(p.Args["entries"])
				allowList, err := core.RequiredAllowListOrCIDRs(entries, gqlutil.StringList(p.Args["cidrs"]))
				if err != nil {
					return nil, s.refuseIPAllowList(p.Context, p.Args["id"].(string), err)
				}
				kv, err := s.SetIPAllowList(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string), allowList)
				return kv, core.SetAllowListArgs.Refusal(err, entries)
			},
		},
	}
}

// updateKeyValuePlanDescription tells API callers what the dashboard's confirm
// tells its users: the plan change is accepted as Render accepts it, with no
// confirmation, and it restarts the store (w4/m263).
const updateKeyValuePlanDescription = "Change the store's instance plan. The change restarts the store, which is unavailable for a minute or two, and it changes what the workspace is billed. A store with persistenceMode off loses every key in the restart; journal-snapshot and snapshot stores keep their persisted data. A Free store is in memory (inMemory): its upgrade deletes its data and gives it a disk with journal-snapshot persistence."

// setKeyValueMaxmemoryPolicyDescription says the eviction policy, unlike the
// plan and the persistence mode, applies to the running store, as on Render
// (w4/m330).
const setKeyValueMaxmemoryPolicyDescription = "Change the store's eviction policy. It applies to the running store within seconds, without a restart, so no connection drops and no key is lost to a restart. Accepted without a confirmation outside a protected environment; in one, pass the confirm phrase the refusal names."

// setKeyValuePersistenceModeDescription is the same disclosure for the
// durability setting, Render's own words included: a switch to or from off
// loses the data (w4/570). The dashboard asks for a phrase; the API, like
// Render's, does not.
const setKeyValuePersistenceModeDescription = "Change the store's persistence mode. The change restarts the store, which is unavailable for up to a minute. A switch to or from off deletes every key in the restart; a switch between journal-snapshot and snapshot keeps the persisted data. Accepted without a confirmation outside a protected environment; in one, pass the confirm phrase the refusal names."

func withDescription(f *graphql.Field, description string) *graphql.Field {
	f.Description = description
	return f
}
