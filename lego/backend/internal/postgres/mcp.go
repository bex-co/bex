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

package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"

	"github.com/bex-co/bex/lego/types/tiers"
)

// mcpPostgresPlans is create_postgres's advertised plan enum: Render's pinned
// Postgres plans plus bex's hyphenated catalog IDs.
var mcpPostgresPlans = mcputil.MergeEnums(
	tiers.Postgres.IDs(),
	[]string{
		"0.1c-256mb", "0.5c-1g", "1c-2g", "1c-4g", "2c-4g", "2c-8g", "2c-16g",
		"4c-16g", "4c-32g", "8c-32g", "8c-64g", "16c-64g", "16c-128g",
		"32c-128g", "32c-256g", "48c-192g", "48c-384g", "64c-256g", "64c-512g",
		"96c-384g", "96c-768g", "128c-512g", "128c-1024g",
		"accelerated_16gb", "accelerated_32gb", "accelerated_64gb", "accelerated_128gb",
		"accelerated_256gb", "accelerated_384gb", "accelerated_512gb", "accelerated_768gb", "accelerated_1024gb",
		"basic_256mb", "basic_1gb", "basic_4gb",
		"free",
		"pro_4gb", "pro_8gb", "pro_16gb", "pro_32gb", "pro_64gb",
		"pro_128gb", "pro_192gb", "pro_256gb", "pro_384gb", "pro_512gb",
	},
)

// mcp.go is the MCP fragment for managed Postgres. Tool names track Render's
// official MCP server (render-oss/render-mcp-server): list_postgres_instances /
// get_postgres / create_postgres, keyed on Render's `postgresId`, plus Render's
// query_render_postgres (run a read-only SQL query) — MCP-only, exactly like
// Render, which exposes no REST/GraphQL equivalent (see query.go for the rails).
// Every read/create tool delegates to the same Service method REST and GraphQL
// call, so those three surfaces can't drift.

// postgresArgs is the shared single-instance argument. Render's tools key on
// `postgresId`; bex round-trips the immutable dpg-... id returned by
// list_postgres_instances.
type postgresArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id, as returned by list_postgres_instances"`
}

// suspendPostgresArgs keeps the confirm argument older clients still send
// (w8/187) on suspend_postgres instead of advertising it on every tool.
type suspendPostgresArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id, as returned by list_postgres_instances"`
	Confirm    string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: a protected environment restricts this to workspace Admins and needs no phrase"`
}

// failoverPostgresArgs is failover_postgres's input. Unlike a suspend, a
// failover is open to a non-Admin in a protected environment (w8/187).
type failoverPostgresArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id, as returned by list_postgres_instances"`
	Confirm    string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment"`
}

// createPostgresArgs mirrors the create body the REST/GraphQL surfaces accept
// (bex's Render subset). name is required; the rest default.
type createPostgresArgs struct {
	EnvironmentID *string `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...; legacy env-... accepted) in the target workspace; assignment also joins its project; an empty value is refused"`
	Name          string  `json:"name" jsonschema:"the database name"`
	DatabaseName  string  `json:"databaseName,omitempty" jsonschema:"optional physical PostgreSQL database name; lowercase letters, digits, and underscores"`
	DatabaseUser  string  `json:"databaseUser,omitempty" jsonschema:"optional physical PostgreSQL owner role; lowercase letters, digits, and underscores"`
	Plan          string  `json:"plan,omitempty" jsonschema:"the instance plan, e.g. free, basic-256mb, basic-1gb, 1c-2g, pro-4gb, basic-4gb (high availability needs at least 1 CPU: 1c-2g, pro-4gb or basic-4gb)"`
	Region        *string `json:"region,omitempty" jsonschema:"Render region (frankfurt, ohio, oregon, singapore, virginia); defaults to frankfurt. Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany. The resource reads back the region it was created in; a region partitions nothing, so it reaches and is reached over the private network by every resource of its environment, whatever region each names. Any other value is refused"`
	// Version is a number on Render's MCP server (w5/m145); bex also keeps
	// accepting the string form. The schema leaves it optional, as Render's
	// does, and the create refuses a call without it (w6/424).
	Version any `json:"version,omitempty" jsonschema:"the PostgreSQL major version, 13 to 19, e.g. 18 (a number, as Render's MCP server sends; \"18\" also accepted). Required: a call without it is refused with version is required, as on Render"`
	// DiskSizeGb is Render's MCP spelling. DiskSizeGB is the legacy bex alias
	// (w2/m91); when both are set, DiskSizeGb wins.
	DiskSizeGb            *int32             `json:"diskSizeGb,omitempty" jsonschema:"disk size in GB, 1 or a multiple of 5 (omit for the plan default); Render's MCP spelling"`
	DiskSizeGB            *int32             `json:"diskSizeGB,omitempty" jsonschema:"legacy bex alias of diskSizeGb; ignored when diskSizeGb is also set"`
	EnableDiskAutoscaling bool               `json:"enableDiskAutoscaling,omitempty" jsonschema:"automatically grow storage at 90 percent full; requires a paid plan"`
	ReadReplicas          []ReadReplicaInput `json:"readReplicas,omitempty" jsonschema:"named read replicas; at most five, requiring at least 0.5 CPU and 10 GB storage"`
	ConnectionPool        *string            `json:"connectionPool,omitempty" jsonschema:"pgbouncer enables connection pooling on paid plans; none disables it"`
	Public                *bool              `json:"public,omitempty" jsonschema:"expose an external TLS endpoint; omitted, it is exposed as on Render unless the allowlist is explicitly empty; false keeps the database private"`
	IPAllowList           []string           `json:"ipAllowList,omitempty" jsonschema:"CIDR restriction for the external endpoint; when the database is exposed and neither this nor ipAllowListEntries is sent, every address may connect (0.0.0.0/0 and ::/0) as on Render; an explicitly empty list with public omitted keeps it private"`
	// IPAllowListEntries is the description-carrying form (w4/m24); when
	// present it wins over ipAllowList.
	IPAllowListEntries     []core.IPAllowListEntry `json:"ipAllowListEntries,omitempty" jsonschema:"allowlist entries as {cidrBlock, description} objects; use instead of ipAllowList to keep per-entry descriptions"`
	EnableHighAvailability bool                    `json:"enableHighAvailability,omitempty" jsonschema:"provision a replicated cluster for high availability: a primary, and a standby in the same data center on another node; requires a plan with at least 1 CPU"`
	// DatadogAPIKey and DatadogSite are REST's create fields (w6/m1097).
	DatadogAPIKey *string `json:"datadogAPIKey,omitempty" jsonschema:"a Datadog organization API key: a Datadog agent runs beside the database and reports its Postgres, disk, network, CPU and memory metrics, tagged database-id:<id>. Write-only: no read returns it"`
	DatadogSite   *string `json:"datadogSite,omitempty" jsonschema:"the Datadog site the metrics go to: US1 (the default), US3, US5 or EU1 (EU)"`
	DryRun        bool    `json:"dryRun,omitempty" jsonschema:"if true, return the resolved spec preview without any writes — zero side effects"` // w2/m29
}

// diskSizeGBValue applies the w2/m91 alias policy: Render's diskSizeGb wins
// when both spellings are present; either alone is accepted.
func (a createPostgresArgs) diskSizeGBValue() int32 {
	return mcputil.PreferPtrOrZero(a.DiskSizeGb, a.DiskSizeGB)
}

// Render's create_postgres refusals for diskSizeGb, worded as render-oss/
// render-mcp-server@5a70a99 words them (pkg/validate/params.go
// PostgresDiskSizeGb; pkg/postgres/tools.go): the step check runs first, then
// the free plan's, both before any admission (w2/m1037).
var (
	errPostgresDiskSizeStep = core.BadRequestSentence("diskSizeGb can be 0 for the free plan, otherwise it must be either 1, or a multiple of 5")
	errFreePostgresDiskSize = core.BadRequestSentence("Free plan does not support custom disk size")
)

// checkDiskSize applies Render's two diskSizeGb checks to a size the caller
// sent. An omitted size, and 0, pass; an omitted plan is the default plan, as
// on Render's server (free).
func (a createPostgresArgs) checkDiskSize() error {
	size := a.diskSizeGBValue()
	if size == 0 {
		return nil
	}
	if size != 1 && size%5 != 0 {
		return errPostgresDiskSizeStep
	}
	plan := tiers.Postgres.CanonicalID(a.Plan)
	if plan == "" {
		plan = tiers.Postgres.Default().ID
	}
	if plan == core.FreePlanID && size > 0 {
		return errFreePostgresDiskSize
	}
	return nil
}

// listPostgresArgs contains only feature arguments; the composition root adds
// Render's shared optional workspaceId parameter.
type listPostgresArgs struct{}

// queryPostgresArgs mirrors Render's query_render_postgres arguments verbatim
// (postgresId, sql) — a Render-trained agent calls the tool literally, so the
// names can't drift.
type queryPostgresArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id, as returned by list_postgres_instances"`
	SQL        string `json:"sql" jsonschema:"the read-only SQL query to run (SELECT/SHOW/EXPLAIN); writes, DDL and multi-statement input are rejected"`
}

// relayedRefusal is err with CreatePostgres' renderRefusal as Render's
// create_postgres answers it, any other err as it is: the tool forwards the
// name and the version to the REST create, sending no version when the call
// names none, and relays `received response code 400: name is required` for
// a name sent empty, after diskSizeGb, and then `… version is required` or
// `… invalid Postgres major version: <v>`, before the region (read live
// 2026-12-25 and 2026-12-26, w6/415, w6/424, w6/426).
func relayedRefusal(err error) error {
	var refused *renderRefusal
	if errors.As(err, &refused) {
		return mcputil.RelayedRefusal(refused.error)
	}
	return err
}

// RegisterMCP adds the managed-Postgres tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_instances",
		Title:       "List Postgres instances",
		Description: "List all managed Postgres databases in a workspace with their status.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listPostgresArgs) (*mcp.CallToolResult, any, error) {
		list, err := s.listPostgres(ctx, core.NamedWorkspace(ctx), true)
		if err != nil {
			return nil, nil, err
		}
		// Render's text (pkg/postgres/tools.go): this sentence for an empty
		// workspace, else the bare array of the REST objects, owner included
		// (w4/m378).
		if len(list) == 0 {
			return mcputil.RenderPlainText("No Postgres instances found")
		}
		return mcputil.RenderText(s.renderPostgres(ctx, list))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_postgres",
		Title:       "Get Postgres instance details",
		Description: "Get details about a specific managed Postgres database by id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		v, err := s.GetPostgres(ctx, in.PostgresID)
		if err != nil {
			return nil, renderPostgres{}, mcputil.RelayedMissing(err, mcputil.MissingByID(in.PostgresID))
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_postgres",
		Title:       "Create Postgres instance",
		Description: "Create a managed Postgres database. name and version are required, as on Render, whose create refuses a call with no version; databaseName, databaseUser, plan, region, diskSizeGb (legacy alias diskSizeGB), public, ipAllowList/ipAllowListEntries, enableHighAvailability, readReplicas and connectionPool are optional. Free storage is fixed at 1 GB; autoscaling and connection pooling require paid plans. Pass dryRun:true to preview the resolved spec without any writes.",
		InputSchema: mcputil.InputSchema[createPostgresArgs](
			mcputil.PropEnum("plan", mcpPostgresPlans...),
			// region declares no enum: Render's tool forwards it to the
			// REST create, whose refusal the tool relays
			// (resourcemeta.MCPDatastoreRegion, api.mcpForwardedEnums), as it
			// relays the name's and the version's (relayedRefusal).
			mcputil.PropTypes("version", "number", "string"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createPostgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		// Authorize before judging the version spelling or diskSizeGb below:
		// an unauthorized caller reads the authz refusal, not the argument's
		// 400. The head is the verb's own (deferred audit), so CreatePostgres
		// still records the one row.
		headCtx, err := s.authorizeCreatePostgres(ctx, CreatePostgresRequest{
			OwnerID:       core.NamedWorkspace(ctx),
			EnvironmentID: ptr.Deref(in.EnvironmentID, ""),
			DatadogAPIKey: in.DatadogAPIKey,
		})
		if err != nil {
			return nil, renderPostgres{}, err
		}
		ctx = headCtx
		var versionPtr *string
		if in.Version != nil {
			if raw, ok := in.Version.(string); ok && raw == "" {
				empty := ""
				versionPtr = &empty
			} else {
				version, err := mcputil.NumberOrString("version", in.Version)
				if err != nil {
					return nil, renderPostgres{}, err
				}
				versionPtr = &version
			}
		}
		if err := in.checkDiskSize(); err != nil {
			return nil, renderPostgres{}, err
		}
		public, allowList := CreateExposure(in.Public, core.ProvidedAllowListOrCIDRs(in.IPAllowListEntries, in.IPAllowList))
		v, err := s.CreatePostgres(ctx, CreatePostgresRequest{
			OwnerID:                core.NamedWorkspace(ctx),
			EnvironmentID:          ptr.Deref(in.EnvironmentID, ""),
			invalid:                core.BlankEnvironment(in.EnvironmentID, core.CreateInNoEnvironment),
			Name:                   in.Name,
			DatabaseName:           in.DatabaseName,
			DatabaseUser:           in.DatabaseUser,
			Plan:                   in.Plan,
			Region:                 ptr.Deref(in.Region, ""),
			regionSent:             in.Region != nil,
			Version:                versionPtr,
			renderCreate:           true,
			DiskSizeGB:             in.diskSizeGBValue(),
			EnableDiskAutoscaling:  in.EnableDiskAutoscaling,
			Public:                 public,
			IPAllowList:            allowList,
			EnableHighAvailability: in.EnableHighAvailability,
			ReadReplicas:           in.ReadReplicas,
			ConnectionPool:         in.ConnectionPool,
			DatadogAPIKey:          in.DatadogAPIKey,
			DatadogSite:            in.DatadogSite,
			DryRun:                 in.DryRun,
		})
		if err != nil {
			return nil, renderPostgres{}, resourcemeta.MCPDatastoreRegion(relayedRefusal(core.FieldAllowListArgs.Refusal(err, in.IPAllowListEntries)))
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})

	// Render's text, not structured output (w4/m378): a JSON array of row
	// objects keyed by column name, at most 5 MB of it, then Render's
	// truncation notice as a second text item. encoding/json writes the value
	// policy's exact values once, so a bigint above 2^53 or an exact numeric
	// keeps every digit (w4/m158); the SDK's typed output path would round it
	// through float64.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "query_render_postgres",
		Title:       "Query Postgres",
		Description: "Run a read-only SQL query against a managed Postgres database and return its rows as a JSON array of objects keyed by column name. The statement runs inside a read-only transaction with a 10-second server-side timeout; writes, DDL and multi-statement input are rejected. At most 5 MB of JSON is returned: past it, the rows that fit come back followed by a notice saying how many. " + mcpAllowlistNote(s.MCPEgressIPs),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in queryPostgresArgs) (*mcp.CallToolResult, any, error) {
		res, err := s.Query(ctx, in.PostgresID, in.SQL)
		if err != nil {
			return nil, nil, err
		}
		body, kept, cut, err := renderQueryRows(res.Columns, res.Rows)
		if err != nil {
			return nil, nil, err
		}
		content := []mcp.Content{&mcp.TextContent{Text: string(body)}}
		if cut || res.Truncated {
			content = append(content, &mcp.TextContent{Text: renderTruncatedMessage(kept)})
		}
		return &mcp.CallToolResult{Content: content}, nil, nil
	})

	s.registerLifecycleMCP(srv)
	s.registerRecoveryMCP(srv)
	s.registerAccessMCP(srv)
	s.registerCredentialsMCP(srv)
	s.registerInsightsMCP(srv)
	s.registerLogsMCP(srv)
}

// postgresLogsArgs is get_postgres_logs' input — the postgres id and the same
// filter vocabulary as Render's app list_logs. A datastore's lines name no
// instance (w6/345, w6/365), so Instance selects none of them.
type postgresLogsArgs struct {
	PostgresID string   `json:"postgresId" jsonschema:"the immutable postgres id, as returned by list_postgres_instances"`
	Text       string   `json:"text,omitempty" jsonschema:"case-insensitive substring to match against log lines"`
	StartTime  *string  `json:"startTime,omitempty" jsonschema:"RFC3339 lower bound (inclusive)"`
	EndTime    *string  `json:"endTime,omitempty" jsonschema:"RFC3339 upper bound (exclusive)"`
	Limit      *int     `json:"limit,omitempty" jsonschema:"max lines to return (1–100, default 20)"`
	Direction  string   `json:"direction,omitempty" jsonschema:"backward (default, newest) or forward (oldest)"`
	Instance   []string `json:"instance,omitempty" jsonschema:"leave unset: a database's log lines name no instance, as on Render, so any value matches no line or is refused"`
}

type postgresLogsResult struct {
	Logs []DatabaseLogEntry `json:"logs"`
}

func (s *Service) registerLogsMCP(srv *mcp.Server) {
	// The lines come from Loki, so they outlive a restart. Without BEX_LOKI_URL
	// the read falls back to the running pods' own logs, which do not.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_postgres_logs",
		Title:       "Get Postgres logs",
		Description: "Return recent log lines from a managed Postgres database, oldest-first and capped at limit (default 20, max 100). Logs outlive a restart: lines written before one are still returned.",
		InputSchema: mcputil.InputSchema[postgresLogsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresLogsArgs) (*mcp.CallToolResult, postgresLogsResult, error) {
		entries, err := s.QueryDatabaseLogs(ctx, in.PostgresID, DatabaseLogQuery{
			Search:       in.Text,
			StartTimeRaw: in.StartTime,
			EndTimeRaw:   in.EndTime,
			LimitPtr:     in.Limit,
			Direction:    in.Direction,
			Instance:     in.Instance,
		})
		if err != nil {
			return nil, postgresLogsResult{}, err
		}
		return nil, postgresLogsResult{Logs: entries}, nil
	})
}

// registerLifecycleMCP adds suspend/resume/restart/failover — bex extensions
// over Render's MCP (which has no Postgres lifecycle tools), named like the
// service lifecycle tools. failover_postgres mirrors Render's REST failover.
func (s *Service) registerLifecycleMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "failover_postgres",
		Title:       "Fail over Postgres instance",
		Description: "Trigger a planned failover on an HA-enabled managed Postgres database. Promotes a standby to primary, dropping the current primary's connections. Mirrors Render's POST /postgres/{id}/failover. A protected environment does not restrict it: anyone who may operate the database may fail it over, and no confirm phrase is needed.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in failoverPostgresArgs) (*mcp.CallToolResult, struct {
		Accepted bool `json:"accepted"`
	}, error) {
		err := s.Failover(core.WithConfirm(ctx, in.Confirm), in.PostgresID)
		return nil, struct {
			Accepted bool `json:"accepted"`
		}{Accepted: err == nil}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "suspend_postgres",
		Title:       "Suspend Postgres instance",
		Description: "Suspend a managed Postgres database (hibernate: stop compute, keep the data volume). Returns the database, as get_postgres does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in suspendPostgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		v, err := s.Suspend(core.WithConfirm(ctx, in.Confirm), in.PostgresID)
		if err != nil {
			return nil, renderPostgres{}, err
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "resume_postgres",
		Title:       "Resume Postgres instance",
		Description: "Resume a suspended managed Postgres database (un-hibernate). Returns the database, as get_postgres does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		v, err := s.Resume(ctx, in.PostgresID)
		if err != nil {
			return nil, renderPostgres{}, err
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "restart_postgres",
		Title:       "Restart Postgres instance",
		Description: "Restart a managed Postgres database (rolling restart of the primary, or of a single read replica when given its replica id). Returns the database or replica, as get_postgres does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		v, err := s.Restart(ctx, in.PostgresID)
		if err != nil {
			return nil, renderPostgres{}, err
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})
}

// recoverPostgresArgs is recover_postgres' input: the source id, the new
// instance name, and an optional PITR target time.
type recoverPostgresArgs struct {
	PostgresID    string  `json:"postgresId" jsonschema:"the immutable source postgres id (dpg-...) to recover from"`
	Name          string  `json:"name" jsonschema:"the name of the NEW database to restore into (must differ from the source)"`
	TargetTime    *string `json:"targetTime,omitempty" jsonschema:"an RFC3339 point in time to recover to; omit to restore the latest available point; an empty value is refused"`
	Plan          string  `json:"plan,omitempty" jsonschema:"the new instance's plan, no lower a tier than the source's (get_postgres_recovery_info lists them as recoveryPlans); omit to match the source"`
	Version       string  `json:"version,omitempty" jsonschema:"must match the source database's PostgreSQL major version if supplied (omit to inherit; major-version upgrades are performed on the recovered copy afterward)"`
	EnvironmentID *string `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...; legacy env-... accepted) in the target workspace; omit to default to the source database's environment; an empty value is refused"`
	// DatadogAPIKey and DatadogSite are REST's recovery fields, spelled as
	// REST spells them there (w6/m1097).
	DatadogAPIKey *string `json:"datadogApiKey,omitempty" jsonschema:"the Datadog API key the new database reports with; omit to copy the source's, or send an empty string to copy none"`
	DatadogSite   *string `json:"datadogSite,omitempty" jsonschema:"the Datadog site (US1, US3, US5 or EU1); omit to copy the source's, or send an empty string for US1"`
}

// exportsResult wraps the export list in an object, bex's choice for this
// bex-only tool (w4/659).
type exportsResult struct {
	Exports []ExportView `json:"exports"`
}

// registerRecoveryMCP adds recovery info, recover-to-new, and exports.
func (s *Service) registerRecoveryMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_postgres_recovery_info",
		Title:       "Get Postgres recovery info",
		Description: "Get the point-in-time recovery window and backup list for a managed Postgres database. earliestRecoveryTime is the first restorable time. latestRecoveryTime is the end of the last completed base backup, not the last restorable time: a recovery can also reach later changes. The window covers the workspace plan's retention (3 days on Hobby, 7 on Pro and higher) and starts at the newest base backup completed at or before it, and a recovery target must be at least ten minutes ago. recoveryPlans lists the plans a recovery may choose: the source's and every higher tier. Returns enabled=false for plans without backups.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, RecoveryInfoView, error) {
		v, err := s.RecoveryInfo(ctx, in.PostgresID)
		return nil, v, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "recover_postgres",
		Title:       "Recover Postgres instance",
		Description: "Recover a managed Postgres database to a NEW instance restored to a point in time (the source is never modified).",
		Annotations: mcputil.NonDestructiveAnnotations(false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in recoverPostgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		v, err := s.Recover(ctx, in.PostgresID, RecoverRequest{
			Name:          in.Name,
			TargetTime:    in.TargetTime,
			Plan:          in.Plan,
			Version:       in.Version,
			EnvironmentID: ptr.Deref(in.EnvironmentID, ""),
			invalid:       blankRecoveryEnvironment(in.EnvironmentID),
			DatadogAPIKey: in.DatadogAPIKey,
			DatadogSite:   in.DatadogSite,
		})
		if err != nil {
			return nil, renderPostgres{}, err
		}
		return nil, s.renderOnePostgres(ctx, v), nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_exports",
		Title:       "List Postgres exports",
		Description: "List logical pg_dump exports for a managed Postgres database. An export contains the instance's primary database (databaseName) only; other databases created in the instance are not included. Available exports include a short-lived authenticated download URL.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, exportsResult, error) {
		list, err := s.ListExports(ctx, in.PostgresID)
		if err != nil {
			return nil, exportsResult{}, err
		}
		return nil, exportsResult{Exports: list}, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_postgres_export",
		Title:       "Create Postgres export",
		Description: "Trigger a logical pg_dump directory-format export of a managed Postgres database. It contains the instance's primary database (databaseName) only; other databases created in the instance are not included. The artifact is retained for seven days; only one export may run at once.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, ExportView, error) {
		v, err := s.CreateExport(ctx, in.PostgresID)
		return nil, v, err
	})
}

// ipAllowListArgs / userArgs are the access-tool inputs.
// updatePostgresArgs is update_postgres's input: the patch-shaped fold of
// set_postgres_ip_allow_list and set_postgres_parameter_overrides (w1/m71);
// parameterOverrides has since been retired (w2/066) and is kept only so it is
// refused by name.
// Each field is a pointer to the value the underlying PostgresPatch already
// documents as "nil = unchanged", so an omitted argument writes nothing while a
// present one replaces that whole list or map — the same semantics REST PATCH
// has, because both go through UpdatePostgres.
//
// Pointer fields preserve omission when changing multiple settings together.
type updatePostgresArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id (dpg-...)"`
	// Name, Plan, Version and EnableDiskAutoscaling folded in from
	// rename_postgres / update_postgres_plan / update_postgres_version /
	// update_postgres_disk_autoscaling (w1/m74): all four are PostgresPatch
	// fields REST already carries in this same PATCH body, and dryRun (which
	// three of them had) is already this tool's own preview path.
	Name                  *string `json:"name,omitempty" jsonschema:"the new name, kept exactly as sent and never empty. A rename changes only the name — the id, connection details, and data plane stay put. On a read replica's id (dpg-...-ro-...) name is the one field taken: at most 100 characters, not blank or padded, and unique among its Postgres's replicas"`
	Plan                  *string `json:"plan,omitempty" jsonschema:"the target instance plan (free, basic-256mb, basic-1gb, 1c-2g, pro-4gb, basic-4gb). A rolling update, not a data-loss operation — and it CHANGES WHAT THE WORKSPACE IS BILLED"`
	Version               *string `json:"version,omitempty" jsonschema:"the target PostgreSQL major version; must be a supported major newer than the running version, from 16 through 18 (upgrades to 14 or 15 are refused, and PostgreSQL 19 is for new databases only: move an existing database there by migrating to a new instance). The database is OFFLINE during the upgrade, and durable plans require a completed physical backup first"`
	DiskSizeGB            *int32  `json:"diskSizeGB,omitempty" jsonschema:"requested logical storage in GB: a multiple of 5 GB above the current size, at most one increase every 6 hours (as on Render); grow-only, and fixed at 1 GB on free"`
	ConnectionPool        *string `json:"connectionPool,omitempty" jsonschema:"pgbouncer enables connection pooling on paid plans; none disables it; omission leaves it unchanged"`
	EnableDiskAutoscaling *bool   `json:"enableDiskAutoscaling,omitempty" jsonschema:"paid plans only; automatic grow-only storage scaling: at 90% full, storage grows by 50% rounded up to 5 GB, capped, at most once every 6 hours"`
	// EnableHighAvailability is REST's PATCH enableHighAvailability (w2/m171).
	EnableHighAvailability *bool                    `json:"enableHighAvailability,omitempty" jsonschema:"true adds a standby in the primary's data center, on another node (billed like the primary), and requires a plan with at least 1 CPU; false removes it; omission leaves it unchanged. A plan change below 1 CPU while it stays on is refused"`
	IPAllowList            *[]core.IPAllowListEntry `json:"ipAllowList,omitempty" jsonschema:"replaces the external-endpoint CIDR allowlist with these {cidrBlock, description} entries; [] disables external connections, a nonempty list enables matching sources, omission preserves intent; an explicit public value wins"`
	IPAllowListCidrs       *[]string                `json:"ipAllowListCidrs,omitempty" jsonschema:"the plain-CIDR-string form of ipAllowList, for callers with no descriptions to keep; setting both to conflicting values is rejected"`
	ParameterOverrides     *map[string]string       `json:"parameterOverrides,omitempty" jsonschema:"no longer supported and refused if present (Render retired the field): set session defaults with SQL instead, as the database owner over a regular connection (query_render_postgres is read-only) — ALTER DATABASE <name> SET <parameter> = <value> or ALTER ROLE <role> SET <parameter> = <value>"`
	// Confirm is ignored: older clients still send it (w8/187).
	Confirm string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment, where only a workspace Admin may change public or the IP allowlist"`
	Public  *bool  `json:"public,omitempty" jsonschema:"expose (true) or withdraw (false) the external TLS endpoint; overrides publication inferred from ipAllowList in the same call. public:true with [] deliberately enables external access without resource-level IP restrictions; environment rules still apply"`
	// ReadReplicas is REST's postgresPATCHInput.readReplicas (w5/m138).
	ReadReplicas *[]ReadReplicaInput `json:"readReplicas,omitempty" jsonschema:"replaces the named read replica set with these {name} entries; [] removes every replica, omission leaves them unchanged"`
	// PasswordEncryption is REST's postgresPATCHInput.passwordEncryption (w2/106).
	PasswordEncryption *string `json:"passwordEncryption,omitempty" jsonschema:"scram-sha-256 switches the default for future password changes to SCRAM on the primary and its read replicas, a configuration reload without a restart, and changes nothing on a database already there; existing passwords keep their format until they are next set. Any other value is refused; omission leaves it unchanged"`
	// DatadogAPIKey and DatadogSite are REST's PATCH fields (w6/m1097).
	DatadogAPIKey *string `json:"datadogAPIKey,omitempty" jsonschema:"a Datadog organization API key to report the database's metrics with; an empty string removes it. Adding, changing or removing it RESTARTS the database. Write-only: no read returns it"`
	DatadogSite   *string `json:"datadogSite,omitempty" jsonschema:"the Datadog site (US1, US3, US5 or EU1); with a key, omitted keeps the current site (US1 for a new key); alone, it moves the current key and restarts the database"`
	DryRun        bool    `json:"dryRun,omitempty" jsonschema:"if true, validate and return the resolved preview without any writes"`
}

type userArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id (dpg-...)"`
	Name       string `json:"name" jsonschema:"the login role name (lowercase letters, digits and underscores)"`
}

// allowListResult / usersResult wrap arrays for MCP object outputs.
type allowListResult struct {
	// CIDRs is kept for compatibility with agents that parsed this tool's
	// pre-m24 {cidrs} result; it is always AllowListCIDRs(Entries).
	CIDRs []string `json:"cidrs"`
	// Entries carries each entry's description alongside its CIDR (w4/m24).
	Entries []core.IPAllowListEntry `json:"entries"`
}
type usersResult struct {
	Users []PostgresUserView `json:"users"`
}

// registerAccessMCP adds the IP-allowlist and Postgres-users tools.
func (s *Service) registerAccessMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_postgres_ip_allow_list",
		Title:       "Get Postgres IP allow list",
		Description: "Get the CIDR allowlist that governs a managed Postgres database's external endpoint. An empty list means external connections are blocked; a public database with no saved rules lists 0.0.0.0/0 and ::/0. Writing the list back unchanged keeps access as it is; clearing it disables external connections unless an explicit public override is supplied.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, allowListResult, error) {
		list, err := s.GetIPAllowList(ctx, in.PostgresID)
		if err != nil {
			return nil, allowListResult{}, err
		}
		// Both fields are declared arrays: an empty allowlist must read as [],
		// never null (w4/m116/t006). GetIPAllowList and AllowListCIDRs never
		// return nil.
		return nil, allowListResult{CIDRs: core.AllowListCIDRs(list), Entries: list}, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "update_postgres",
		Title: "Update Postgres instance",
		// The disk-autoscaling cap is interpolated from the shared plan catalog
		// rather than written out, so the number an agent reads cannot drift from
		// the number the operator enforces (pinned by the adapter-parity test).
		Description: fmt.Sprintf("Update a managed Postgres database's settings in one call: name, plan, major version, disk size, disk autoscaling, high availability (a standby, on plans with at least 1 CPU), connection pooling, external access, IP allowlist, read replicas, the switch of future passwords to SCRAM (passwordEncryption), and Datadog monitoring (datadogAPIKey, datadogSite; a change restarts the database). Omitted fields stay unchanged; supplied lists replace the declared set (empty clears it). An empty ipAllowList disables external connections; a nonempty list enables access for its source CIDRs. An explicit public value overrides that inferred publication state. Internal access is unchanged. An app connected with OAuth is refused a change that lets in more addresses: the person makes it in the bex dashboard or CLI. Pass dryRun:true to validate and preview without writes. A plan change is billable, and a version upgrade takes the database offline during pg_upgrade. Free storage is fixed at 1 GB; autoscaling and connection pooling require a paid plan. With enableDiskAutoscaling on, storage grows by 50%% rounded up to 5 GB at 90%% full, capped at %d TB, at most once every 6 hours. readReplicas replaces the named replica set: at most %d, on plans with at least %s CPU and %d GB of storage; a new name is a lowercase DNS label of at most %d characters, and each replica is a billed instance.", tiers.Postgres.DiskAutoscalingCapGB()/1024, tiers.PostgresMaxReadReplicas, tiers.PostgresReadReplicaMinCPU, tiers.PostgresReadReplicaMinStorageGB, readReplicaNameMaxLength),
		InputSchema: mcputil.InputSchema[updatePostgresArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updatePostgresArgs) (*mcp.CallToolResult, renderPostgres, error) {
		patch := PostgresPatch{
			Name:                   in.Name,
			Plan:                   in.Plan,
			DiskSizeGB:             in.DiskSizeGB,
			ConnectionPool:         in.ConnectionPool,
			Version:                in.Version,
			EnableDiskAutoscaling:  in.EnableDiskAutoscaling,
			EnableHighAvailability: in.EnableHighAvailability,
			ParameterOverrides:     in.ParameterOverrides,
			IPAllowList:            in.IPAllowList,
			IPAllowListCidrs:       in.IPAllowListCidrs,
			Public:                 in.Public,
			ReadReplicas:           in.ReadReplicas,
			PasswordEncryption:     in.PasswordEncryption,
			DatadogAPIKey:          in.DatadogAPIKey,
			DatadogSite:            in.DatadogSite,
		}
		// The protected-environment phrase reaches the dry-run too: it is the
		// real call stopped before its first write (w5/m116).
		ctx = core.WithConfirm(ctx, in.Confirm)
		update := s.UpdatePostgres
		if in.DryRun {
			update = s.UpdatePostgresDryRun
		}
		v, err := update(ctx, in.PostgresID, patch)
		if err != nil {
			return nil, renderPostgres{}, err
		}
		rendered := s.renderOnePostgres(ctx, v)
		// An upgrade that drops a publisher's logical slots says so beside
		// the result, as on REST and GraphQL (w34/m543).
		return mcputil.WithWarning(rendered, v.UpgradeNotice), rendered, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_users",
		Title:       "List Postgres users",
		Description: "List the additional managed login roles on a managed Postgres database (not the owner role).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, usersResult, error) {
		users, err := s.ListUsers(ctx, in.PostgresID)
		if err != nil {
			return nil, usersResult{}, err
		}
		return nil, usersResult{Users: users}, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_postgres_user",
		Title:       "Create Postgres user",
		Description: "Create an additional managed login role on a managed Postgres database. Returns the generated password once.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in userArgs) (*mcp.CallToolResult, CreateUserResult, error) {
		v, err := s.CreateUser(ctx, in.PostgresID, in.Name)
		return nil, v, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_postgres_user",
		Title:       "Delete Postgres user",
		Description: "Delete an additional managed login role from a managed Postgres database. Accepted asynchronously: the role is retired (NOLOGIN, NULL password) shortly after the call returns, so its credential stops authenticating while its grants and owned objects are kept.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in userArgs) (*mcp.CallToolResult, deleteResult, error) {
		err := s.DeleteUser(ctx, in.PostgresID, in.Name)
		return nil, deleteResult{Deleted: err == nil}, err
	})
}

// registerCredentialsMCP adds Render's credential-rotation tools (w5/m265).
func (s *Service) registerCredentialsMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_credentials",
		Title:       "List Postgres credentials",
		Description: "List a managed Postgres database's credentials (the owner, unless its login was retired, and every added login), marking which one is the default that connection info and Blueprint references use, with each one's createdAt and openConnections (its sessions now; left out when the database cannot be queried). Delete an old credential once its openConnections reads 0. A suspended database answers not found: resume it first.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, credentialsResult, error) {
		v, err := s.ListCredentials(ctx, in.PostgresID)
		return nil, credentialsResult{Credentials: v}, err
	})
	addCredentialTool(srv, "create_postgres_credential", "Create Postgres credential",
		"Rotate a managed Postgres database's credentials: add a login that becomes the default. Connection info then returns its password, and Blueprint fromDatabase references move to it on their next sync; earlier credentials keep working until deleted. A suspended database answers not found: resume it first.",
		s.CreateCredential)
	addCredentialTool(srv, "delete_postgres_credential", "Delete Postgres credential",
		"Delete a managed Postgres credential that is not the default (add a new credential first). Deleting the original owner revokes its login; it keeps owning the database's objects. A suspended database answers not found: resume it first.",
		s.DeleteCredential)
}

func addCredentialTool(srv *mcp.Server, name, title, description string, op func(context.Context, string, string) ([]PostgresCredentialView, error)) {
	mcputil.AddTool(srv, &mcp.Tool{Name: name, Title: title, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, in credentialArgs) (*mcp.CallToolResult, credentialsResult, error) {
			v, err := op(ctx, in.PostgresID, in.Username)
			return nil, credentialsResult{Credentials: v}, err
		})
}

type credentialArgs struct {
	PostgresID string `json:"postgresId" jsonschema:"the immutable postgres id (dpg-...)"`
	Username   string `json:"username" jsonschema:"the login name (lowercase letters, digits and underscores)"`
}

type credentialsResult struct {
	Credentials []PostgresCredentialView `json:"credentials"`
}

// deleteResult is the boolean-shaped output for delete_postgres_user.
type deleteResult struct {
	Deleted bool `json:"deleted"`
}

// --- MCP results for insights ---

type processesResult struct {
	Processes []ProcessView `json:"processes"`
}

type topQueriesResult struct {
	Queries []TopQueryView `json:"queries"`
}

type tableScansResult struct {
	TableScans []TableScanView `json:"tableScans"`
}

type parameterOverridesResult struct {
	Overrides []ParameterOverrideView `json:"overrides"`
}

type parameterSpecResult struct {
	Parameters []ParameterSpecView `json:"parameters"`
}

// registerInsightsMCP adds the five observability tools (processes, top-queries,
// sizes, table-scans, parameter-overrides) to the shared MCP server.
func (s *Service) registerInsightsMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_processes",
		Title:       "List Postgres processes",
		Description: "List active backend processes for a managed Postgres database (pg_stat_activity snapshot). Includes each process's pid, user, application name, state, current query, wait event, and how long it has been running. A row whose query PostgreSQL hid from the reading role reports masked=true with an empty query. Password values in query text are published as '<redacted>'.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, processesResult, error) {
		out, err := s.Processes(ctx, in.PostgresID)
		if err != nil {
			return nil, processesResult{}, err
		}
		return nil, processesResult{Processes: out}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_top_queries",
		Title:       "List Postgres top queries",
		Description: "List the top 25 queries by total execution time for a managed Postgres database (pg_stat_statements). Returns query text, call count, total/mean time in milliseconds, row count, and block hit/read stats. A row whose query PostgreSQL hid from the reading role reports masked=true with an empty query, its statistics still real. Password values in query text are published as '<redacted>'. Returns unavailable when the database or pg_stat_statements cannot be read.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, topQueriesResult, error) {
		out, err := s.TopQueries(ctx, in.PostgresID)
		if err != nil {
			return nil, topQueriesResult{}, err
		}
		return nil, topQueriesResult{Queries: out}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_postgres_sizes",
		Title:       "Get Postgres database sizes",
		Description: "Get the total database size and per-table and per-index sizes for a managed Postgres database. Returns the overall database size (bytes + human-readable), up to 50 tables and up to 50 indexes, each ordered by size descending. A table's size excludes its indexes, which are listed separately.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, SizesView, error) {
		v, err := s.Sizes(ctx, in.PostgresID)
		return nil, v, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_table_scans",
		Title:       "List Postgres table scans",
		Description: "List sequential vs index scan stats per table for a managed Postgres database (pg_stat_user_tables). High sequential scan counts on large tables indicate missing indexes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, tableScansResult, error) {
		out, err := s.TableScans(ctx, in.PostgresID)
		if err != nil {
			return nil, tableScansResult{}, err
		}
		return nil, tableScansResult{TableScans: out}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_parameter_overrides",
		Title:       "List Postgres parameter overrides",
		Description: "List non-default postgresql.conf parameters for a managed Postgres database (pg_settings where source is not 'default'). Shows name, current setting, unit, and source of each override. This is the OBSERVED effective configuration and is mostly set by the platform, not by you — a database nobody has configured still returns ~48 rows, including the platform's WAL archive/restore commands and TLS paths. It is read-only diagnostics. To see what this database itself declares, use list_postgres_parameters. To set a session default, run ALTER DATABASE <name> SET <parameter> = <value> (or ALTER ROLE ... SET) as the database owner over a regular connection.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, parameterOverridesResult, error) {
		out, err := s.ParameterOverrides(ctx, in.PostgresID)
		if err != nil {
			return nil, parameterOverridesResult{}, err
		}
		return nil, parameterOverridesResult{Overrides: out}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_postgres_parameters",
		Title:       "List Postgres parameters",
		Description: "List the postgresql.conf parameters THIS database declares. Read-only: parameter overrides are no longer accepted, but any a database already declares keep applying. Empty for most databases. To set a session default instead, run ALTER DATABASE <name> SET <parameter> = <value> (or ALTER ROLE ... SET) as the database owner over a regular connection. Each declaration includes observationStatus (observed, not_observed, or unavailable), observedSetting and observedUnit. Observed means the name exists in non-default pg_settings, not that the requested value has applied; units may differ.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postgresArgs) (*mcp.CallToolResult, parameterSpecResult, error) {
		out, err := s.ParameterSpec(ctx, in.PostgresID)
		if err != nil {
			return nil, parameterSpecResult{}, err
		}
		return nil, parameterSpecResult{Parameters: out}, nil
	})

}
