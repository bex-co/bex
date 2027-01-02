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
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/tiers"
)

// mcpKeyValuePlans is create_key_value's and update_key_value's advertised
// plan enum: every catalog Valkey tier, Render's size-named plan aliases, and
// the Blueprint space spellings the Service accepts (CanonicalID) — one source
// (tiers.SpaceVariants) with the REST gate, so the two cannot drift apart.
var mcpKeyValuePlans = mcputil.MergeEnums(tiers.Valkey.IDs(), renderSizePlans, tiers.SpaceVariants(tiers.Valkey.IDs()))

// MCPMaxmemoryPolicies / MCPPersistenceModes are create_key_value's and
// update_key_value's advertised setting enums: the Service accepts either
// separator (renderToCRD), as do REST's gate and GraphQL, and as Render's
// create does (read live 2026-12-26, w6/423), so the schemas admit the
// hyphenated spellings Render's own Blueprint schema uses. update_key_value's
// schema checks them; create_key_value's lists them and checks none, as
// Render's tool forwards both to the REST create, whose refusal it relays
// (relayedRefusal, api.mcpForwardedEnums).
var MCPMaxmemoryPolicies = mcputil.MergeEnums(validMaxmemoryPolicies, hyphenatedSpellings(validMaxmemoryPolicies))
var MCPPersistenceModes = mcputil.MergeEnums(validPersistenceModes, hyphenatedSpellings(validPersistenceModes))

// relayedRefusal is err with CreateKeyValue's renderRefusal as Render's
// create_key_value answers it, any other err as it is: the tool forwards the
// name and both settings to the REST create unchecked and relays `received
// response code 400: name is required` for a name sent empty, before every
// argument the create judges, and `… invalid max memory policy "<v>"` or `…
// invalid persistence mode "<v>"`, a blank value included, after the plan the
// handler checks and before the region (read live 2026-12-25 and 2026-12-26,
// w6/415, w6/423, w6/426).
func relayedRefusal(err error) error {
	var refused *renderRefusal
	if errors.As(err, &refused) {
		return mcputil.RelayedRefusal(refused.render)
	}
	return err
}

// hyphenatedSpellings returns every value's hyphenated sibling — the CRD-side
// separator for a Render underscore value — for the values that carry one.
func hyphenatedSpellings(vals []string) []string {
	var out []string
	for _, v := range vals {
		if hyphenated := strings.ReplaceAll(v, "_", "-"); hyphenated != v {
			out = append(out, hyphenated)
		}
	}
	return out
}

// mcp.go is the MCP fragment for managed key-value. Tool names track Render's
// official MCP server (render-oss/render-mcp-server): list_key_value /
// get_key_value / create_key_value, keyed on Render's `keyValueId`. Render's
// MCP server exposes no delete/suspend/resume KV tools. bex keeps delete
// absent, but exposes suspend_keyvalue / resume_keyvalue as a deliberate
// lifecycle extension so agents can use the same protected-environment safety
// gate (and restore path) as REST, GraphQL, and the dashboard. update_key_value
// carries rename + plan changes (w1/m74 retired the standalone rename tools).
// Every tool delegates to the same Service method REST and GraphQL call, so
// the surfaces can't drift.

// keyValueArgs is the shared single-instance argument. Render's tools key on
// `keyValueId`; bex round-trips the immutable red-... id returned by
// list_key_value.
type keyValueArgs struct {
	KeyValueID string `json:"keyValueId" jsonschema:"the immutable key-value id (red-...), as returned by list_key_value"`
}

// suspendKeyValueArgs keeps the protected-environment confirmation field older
// clients still send (w8/187) scoped to suspend_keyvalue instead of advertising
// it on get_key_value.
type suspendKeyValueArgs struct {
	KeyValueID string `json:"keyValueId" jsonschema:"the immutable key-value id (red-...), as returned by list_key_value"`
	Confirm    string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: a protected environment restricts this to workspace Admins and needs no phrase"`
}

// createKeyValueArgs mirrors the create body the REST/GraphQL surfaces accept
// (bex's Render subset). name is required; the rest default.
type createKeyValueArgs struct {
	EnvironmentID *string  `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...; legacy env-... accepted) in the target workspace; assignment also joins its project; an empty value is refused"`
	Name          string   `json:"name" jsonschema:"the key-value store name"`
	Plan          string   `json:"plan,omitempty" jsonschema:"the instance plan, e.g. free, starter, standard, 3g, pro, pro_plus, pro_max (Render's size ids 256mb, 1g, 5g, 10g, 20g also work; pro_ultra/40g and 50g are temporarily unavailable: INSTANCE_TYPE_UNAVAILABLE)"`
	Region        *string  `json:"region,omitempty" jsonschema:"Render region (frankfurt, ohio, oregon, singapore, virginia); defaults to frankfurt. Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany. The resource reads back the region it was created in; a region partitions nothing, so it reaches and is reached over the private network by every resource of its environment, whatever region each names. Any other value is refused"`
	StorageGB     int32    `json:"storageGB,omitempty" jsonschema:"disk size in GB, up to 100 (omit for the plan default); a paid plan only, since a free store has no disk"`
	Public        *bool    `json:"public,omitempty" jsonschema:"expose an external TLS endpoint; omitted, a non-empty ipAllowList/ipAllowListEntries enables external access while an omitted or empty allowlist stays private; an explicit public value always wins"`
	IPAllowList   []string `json:"ipAllowList,omitempty" jsonschema:"CIDR restriction for the external endpoint; a non-empty list enables external access when public is omitted; empty or omitted stays private unless public:true"`
	// IPAllowListEntries is the description-carrying form (w4/m24); when
	// present it wins over ipAllowList.
	IPAllowListEntries []core.IPAllowListEntry `json:"ipAllowListEntries,omitempty" jsonschema:"allowlist entries as {cidrBlock, description} objects; use instead of ipAllowList to keep per-entry descriptions"`
	MaxmemoryPolicy    *string                 `json:"maxmemoryPolicy,omitempty" jsonschema:"key-eviction policy at the memory budget (omit for the default allkeys_lru), e.g. noeviction, allkeys_lru, volatile_ttl"`
	PersistenceMode    *string                 `json:"persistenceMode,omitempty" jsonschema:"persistence: journal_snapshot (default on a paid plan), snapshot (RDB only), or off; a free store is in memory, always off, and refuses the other two (KEY_VALUE_FREE_IN_MEMORY)"`
	DryRun             bool                    `json:"dryRun,omitempty" jsonschema:"if true, return the resolved spec preview without any writes — zero side effects"` // w2/m29
}

// updateKeyValueArgs is update_key_value's input: the patch-shaped fold of
// set_key_value_maxmemory_policy and set_key_value_ip_allow_list (w1/m71).
// Each field is a pointer to the value KeyValuePatch already documents as
// "nil = unchanged", and the tool mirrors update_postgres field for field so the
// two managed-datastore grammars stay symmetric.
//
// Plan and name keep their own tools (update_key_value_plan, rename_key_value).
type updateKeyValueArgs struct {
	KeyValueID string `json:"keyValueId" jsonschema:"the key-value id, as returned by list_key_value"`
	// Name and Plan folded in from rename_key_value / update_key_value_plan
	// (w1/m74): both are KeyValuePatch fields REST carries in this same PATCH
	// body, and dryRun — which both had — is already this tool's preview path.
	Name             *string                  `json:"name,omitempty" jsonschema:"the new name, kept exactly as sent and never empty. A rename changes only the name — the id, connection details, and data plane stay put"`
	Plan             *string                  `json:"plan,omitempty" jsonschema:"the target instance plan (free, starter, standard, 3g, pro, pro_plus, pro_max, or Render's size ids; pro_ultra/40g and 50g are temporarily unavailable). Applying it RESTARTS the store (unavailable for a minute or two; persistenceMode off loses every key), and it CHANGES WHAT THE WORKSPACE IS BILLED"`
	MaxmemoryPolicy  *string                  `json:"maxmemoryPolicy,omitempty" jsonschema:"the eviction policy at the memory budget, e.g. noeviction (job queue) or allkeys_lru (cache); underscore or hyphen forms both accepted. It applies to the running store without a restart"`
	PersistenceMode  *string                  `json:"persistenceMode,omitempty" jsonschema:"the durability setting: journal_snapshot (AOF + RDB, durable), snapshot (RDB only), or off (in-memory cache, lost on restart); underscore or hyphen forms both accepted. Changing it RESTARTS the store (unavailable for up to a minute), and a switch to or from off deletes every key"`
	IPAllowList      *[]core.IPAllowListEntry `json:"ipAllowList,omitempty" jsonschema:"replaces the external-endpoint CIDR allowlist with these {cidrBlock, description} entries; [] disables external connections, a nonempty list enables matching sources, omission preserves intent; an explicit public value wins"`
	IPAllowListCidrs *[]string                `json:"ipAllowListCidrs,omitempty" jsonschema:"the plain-CIDR-string form of ipAllowList, for callers with no descriptions to keep; setting both to conflicting values is rejected"`
	// Confirm answers requireRestartConfirmation (w4/m233). No change in a
	// protected environment asks for a phrase (w8/187).
	Confirm string `json:"confirm,omitempty" jsonschema:"exact confirmation phrase returned by a KEY_VALUE_RESTART_CONFIRMATION_REQUIRED refusal, when a first enable of external access would restart a persistence-off store and delete every key; no other change asks for one"`
	Public  *bool  `json:"public,omitempty" jsonschema:"expose (true) or withdraw (false) the external TLS endpoint; overrides publication inferred from ipAllowList in the same call. public:true with [] deliberately enables external access without resource-level IP restrictions; environment rules still apply"`
	DryRun  bool   `json:"dryRun,omitempty" jsonschema:"if true, validate and preview without any writes"`
}

// listKeyValueArgs contains only feature arguments; the composition root adds
// Render's shared optional workspaceId parameter.
type listKeyValueArgs struct{}

// RegisterMCP adds the managed key-value tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_key_value",
		Title:       "List Key Value instances",
		Description: "List all managed key-value (Valkey/Redis) stores in a workspace with their status.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listKeyValueArgs) (*mcp.CallToolResult, any, error) {
		list, err := s.ListKeyValues(ctx, core.NamedWorkspace(ctx))
		if err != nil {
			return nil, nil, err
		}
		// Render's text (pkg/keyvalue/tools.go): this sentence for an empty
		// workspace, else the bare array of the REST detail objects (owner,
		// options), never bex's flat KeyValueView (w4/m378).
		if len(list) == 0 {
			return mcputil.RenderPlainText("No Key Value instances found")
		}
		return mcputil.RenderText(s.renderKeyValues(ctx, list))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_key_value",
		Title:       "Get Key Value instance details",
		Description: "Get details about a specific managed key-value store by id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in keyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		v, err := s.GetKeyValue(ctx, in.KeyValueID)
		return s.mcpKeyValue(ctx, v, mcputil.RelayedMissing(err, mcputil.MissingKeyValue(in.KeyValueID)))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_key_value",
		Title:       "Create Key Value instance",
		Description: "Create a managed key-value (Valkey/Redis) store; a new store runs Valkey 8. name is required; plan, region, storageGB, public, ipAllowList, maxmemoryPolicy and persistenceMode are optional. A free store is Render's: 25 MB in memory with no disk, so persistenceMode is off and a restart or an upgrade to a paid plan deletes its data. Pass dryRun:true to preview the resolved spec without any writes.",
		InputSchema: mcputil.InputSchema[createKeyValueArgs](
			mcputil.PropEnum("plan", mcpKeyValuePlans...),
			// maxmemoryPolicy, persistenceMode and region declare no enum:
			// Render's tool forwards them to the REST create, whose refusals
			// the tool relays (relayedRefusal,
			// resourcemeta.MCPDatastoreRegion, api.mcpForwardedEnums).
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createKeyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		allowList := core.AllowListOrCIDRs(in.IPAllowListEntries, in.IPAllowList)
		v, err := s.CreateKeyValue(ctx, CreateKeyValueRequest{
			OwnerID:             core.NamedWorkspace(ctx),
			EnvironmentID:       ptr.Deref(in.EnvironmentID, ""),
			invalid:             core.BlankEnvironment(in.EnvironmentID, core.CreateInNoEnvironment),
			Name:                in.Name,
			Plan:                in.Plan,
			Region:              ptr.Deref(in.Region, ""),
			regionSent:          in.Region != nil,
			StorageGB:           in.StorageGB,
			Public:              CreateExposure(in.Public, allowList),
			IPAllowList:         allowList,
			MaxmemoryPolicy:     ptr.Deref(in.MaxmemoryPolicy, ""),
			maxmemoryPolicySent: in.MaxmemoryPolicy != nil,
			PersistenceMode:     ptr.Deref(in.PersistenceMode, ""),
			persistenceModeSent: in.PersistenceMode != nil,
			DryRun:              in.DryRun,
		})
		return s.mcpKeyValue(ctx, v, resourcemeta.MCPDatastoreRegion(relayedRefusal(core.FieldAllowListArgs.Refusal(err, in.IPAllowListEntries))))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "suspend_keyvalue",
		Title:       "Suspend Key Value instance",
		Description: "Suspend a managed key-value store (stop compute; resume_keyvalue starts it again). What is kept follows the store's persistenceMode: journal_snapshot keeps writes up to about the last second, snapshot keeps data up to the last snapshot, and off, which a free store in memory (inMemory on the answer) always is, DELETES EVERY KEY. Returns the instance, as get_key_value does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in suspendKeyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		v, err := s.Suspend(core.WithConfirm(ctx, in.Confirm), in.KeyValueID)
		return s.mcpKeyValue(ctx, v, err)
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "enable_keyvalue_internal_auth",
		Title:       "Require Key Value internal auth",
		Description: "Require the password on a managed key-value store's internal (private-network) connections — Render's Enable Internal Authentication. Enable-only: open unauthenticated internal connections drop, the internal connection string then carries the password, and linked services pick it up on their next deploy. Returns the instance, as get_key_value does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in keyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		v, err := s.EnableInternalAuth(ctx, in.KeyValueID)
		return s.mcpKeyValue(ctx, v, err)
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "resume_keyvalue",
		Title:       "Resume Key Value instance",
		Description: "Resume a suspended managed key-value store (restart compute; the password and endpoint are unchanged). The data that comes back follows the store's persistenceMode: with journal_snapshot, writes up to about the last second before the suspend; with snapshot, data up to the last snapshot; with off, which a free store in memory (inMemory on the answer) always is, no keys at all. Returns the instance, as get_key_value does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in keyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		v, err := s.Resume(ctx, in.KeyValueID)
		return s.mcpKeyValue(ctx, v, err)
	})

	// A store created since w8-routine/m134 (live 2026-10-30) switches its TLS
	// listener at runtime, so its first external enable restarts nothing.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_key_value",
		Title:       "Update Key Value instance",
		Description: "Update a managed key-value store's settings in one call: the eviction policy (maxmemoryPolicy), the durability setting (persistenceMode: journal_snapshot | snapshot | off), and/or the external-endpoint IP allowlist (Render's Networking control). Pass only what you want to change — an omitted argument is left alone; a present ipAllowList REPLACES the whole list. Pass [] to disable external connections; a nonempty list enables access for its source CIDRs. An explicit public value overrides that inferred publication state. An app connected with OAuth is refused a change that lets in more addresses: the person makes it in the bex dashboard or CLI. Only an older store's first enable of external access restarts it (one created since November 2026 never restarts for it); on a store with persistenceMode off that deletes every key, so it is refused unless confirm carries the phrase the refusal names. A persistenceMode change RESTARTS the store too (up to a minute), and a switch to or from off deletes every key. Pass dryRun:true to validate and preview without writes. Also carries the name and the plan — a plan change is billable and RESTARTS the store (unavailable for a minute or two); with persistenceMode off that restart deletes every key, and unlike the external-access enable it is accepted without a confirm, as Render does. A free store is in memory (inMemory on the answer, as on REST and get_key_value): it refuses snapshot and journal_snapshot, and its upgrade to a paid plan deletes its data and gives it a disk with journal_snapshot unless persistenceMode says otherwise. A maxmemoryPolicy change applies to the running store without a restart. The REST mirror is PATCH /v1/key-value/{id} plus PUT .../ip-allow-list.",
		// The same enums create_key_value advertises: SDK validation refuses
		// a value outside them by property, never repeating it (w34-routine/432).
		InputSchema: mcputil.InputSchema[updateKeyValueArgs](
			mcputil.PropEnum("maxmemoryPolicy", MCPMaxmemoryPolicies...),
			mcputil.PropEnum("persistenceMode", MCPPersistenceModes...),
			mcputil.PropEnum("plan", mcpKeyValuePlans...),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateKeyValueArgs) (*mcp.CallToolResult, renderKeyValue, error) {
		patch := KeyValuePatch{
			Name:             in.Name,
			Plan:             in.Plan,
			MaxmemoryPolicy:  in.MaxmemoryPolicy,
			PersistenceMode:  in.PersistenceMode,
			IPAllowList:      in.IPAllowList,
			IPAllowListCidrs: in.IPAllowListCidrs,
			Public:           in.Public,
		}
		// The restart confirmation phrase reaches the dry-run too: it is the
		// real call stopped before its first write (w5/m116).
		ctx = core.WithConfirm(ctx, in.Confirm)
		update := s.UpdateKeyValue
		if in.DryRun {
			update = s.UpdateKeyValueDryRun
		}
		v, err := update(ctx, in.KeyValueID, patch)
		return s.mcpKeyValue(ctx, v, err)
	})

	// The lines come from Loki, so they outlive a restart. Without BEX_LOKI_URL
	// the read falls back to the running pods' own logs, which do not.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_key_value_logs",
		Title:       "Get Key Value logs",
		Description: "Return recent log lines from a managed Valkey/Redis key-value store, oldest-first and capped at limit (default 20, max 100). Logs outlive a restart: lines written before one are still returned.",
		InputSchema: mcputil.InputSchema[kvLogsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in kvLogsArgs) (*mcp.CallToolResult, kvLogsResult, error) {
		// Raw filter inputs ride through unresolved so authorization runs
		// before input validation, like get_postgres_logs.
		entries, err := s.QueryKeyValueLogs(ctx, in.KeyValueID, KeyValueLogQuery{
			Search:       in.Text,
			StartTimeRaw: in.StartTime,
			EndTimeRaw:   in.EndTime,
			LimitPtr:     in.Limit,
			Direction:    in.Direction,
			Instance:     in.Instance,
		})
		if err != nil {
			return nil, kvLogsResult{}, err
		}
		return nil, kvLogsResult{Logs: entries}, nil
	})
}

// mcpKeyValue answers a tool that names one store with the Render detail
// get_key_value and REST answer (renderKeyValue: owner, options), whether the
// tool reads it or changes it (w4/m378, w36/m981).
func (s *Service) mcpKeyValue(ctx context.Context, v KeyValueView, err error) (*mcp.CallToolResult, renderKeyValue, error) {
	if err != nil {
		return nil, renderKeyValue{}, err
	}
	return nil, s.renderOneKeyValue(ctx, v), nil
}

// kvLogsArgs is get_key_value_logs' input. A datastore's lines name no
// instance (w6/345, w6/365), so Instance selects none of them.
type kvLogsArgs struct {
	KeyValueID string   `json:"keyValueId" jsonschema:"the key-value id, as returned by list_key_value"`
	Text       string   `json:"text,omitempty" jsonschema:"case-insensitive substring to match against log lines"`
	StartTime  *string  `json:"startTime,omitempty" jsonschema:"RFC3339 lower bound (inclusive)"`
	EndTime    *string  `json:"endTime,omitempty" jsonschema:"RFC3339 upper bound (exclusive)"`
	Limit      *int     `json:"limit,omitempty" jsonschema:"max lines to return (1–100, default 20)"`
	Direction  string   `json:"direction,omitempty" jsonschema:"backward (default, newest) or forward (oldest)"`
	Instance   []string `json:"instance,omitempty" jsonschema:"leave unset: a store's log lines name no instance, as on Render, so any value matches no line or is refused"`
}

type kvLogsResult struct {
	Logs []KeyValueLogEntry `json:"logs"`
}
