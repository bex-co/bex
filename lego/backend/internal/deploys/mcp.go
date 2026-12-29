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

package deploys

import (
	"cmp"
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mcp.go is the MCP fragment: list_deploys/get_deploy, under Render's
// official tool names (render-oss/render-mcp-server) — the deferral w2/m1's
// README recorded ("no list_deploys/get_deploy — add them when Core grows
// those verbs") closed in w2/m5. cancel_deploy/rollback_deploy (w2/m10) are
// bex extensions: Render's official MCP server ships neither, but "that
// deploy broke, roll it back" is the highest-value verb an agent driving the
// list_deploys/get_deploy poll loop is missing. All four delegate to the same
// List/Get/Cancel/Rollback the REST adapter calls, so the surfaces cannot
// drift.

// listDeploysArgs is list_deploys' input — Render keys deploy tools on
// serviceId, like every other single-service tool. Limit/Cursor (w2/m31)
// match Render's own MCP tool's pagination knobs (render-oss/render-mcp-server
// pkg/deploy/tools.go: limit default 10, declared mcp.Min(1), mcp.Max(100) and
// forwarded to its REST API, which refuses one outside 0-100; cursor from the
// previous result). Limit is a pointer so an explicit 0 is told from an
// omitted one (w37/m978), and a number, not an integer, since Render's handler
// drops a fraction (w6/476).
type listDeploysArgs struct {
	ServiceID      string   `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Statuses       []string `json:"status,omitempty" jsonschema:"include deploys in any of these Render lifecycle statuses"`
	CreatedBefore  *string  `json:"createdBefore,omitempty" jsonschema:"include deploys created before this RFC3339 timestamp"`
	CreatedAfter   *string  `json:"createdAfter,omitempty" jsonschema:"include deploys created after this RFC3339 timestamp"`
	UpdatedBefore  *string  `json:"updatedBefore,omitempty" jsonschema:"include deploys updated before this RFC3339 timestamp"`
	UpdatedAfter   *string  `json:"updatedAfter,omitempty" jsonschema:"include deploys updated after this RFC3339 timestamp"`
	FinishedBefore *string  `json:"finishedBefore,omitempty" jsonschema:"include deploys finished before this RFC3339 timestamp"`
	FinishedAfter  *string  `json:"finishedAfter,omitempty" jsonschema:"include deploys finished after this RFC3339 timestamp"`
	Limit          *float64 `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 10)"`
	Cursor         string   `json:"cursor,omitempty" jsonschema:"resume after this cursor (the cursor of the previous list_deploys result); omit for the first page"`
}

// getDeployArgs is get_deploy's input — the deploy to poll after a trigger.
type getDeployArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	DeployID  string `json:"deployId" jsonschema:"the deploy id (dep-…), as returned by list_deploys"`
}

// queuedTriggerText is Render's MCP trigger_deploy answer when the API took
// the deploy as 202 Queued (render-mcp-server pkg/deploy/tools.go).
const queuedTriggerText = "The deploy request was accepted, but the deploy has not been created yet. Use list_deploys to check on the service's deploys."

// triggerDeployArgs is trigger_deploy's input (w2/m44).
type triggerDeployArgs struct {
	ServiceID  string  `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	ImageURL   *string `json:"imageUrl,omitempty" jsonschema:"image-backed services only: deploy this specific image tag or digest instead of the saved image; rejected for repo-backed services"`
	CommitID   *string `json:"commitId,omitempty" jsonschema:"repo-backed services only: build from this git ref instead of Branch HEAD; rejected for image-backed and cron_job services"`
	DeployMode *string `json:"deployMode,omitempty" jsonschema:"build_and_deploy (default) or deploy_only (deploys the code of the service's newest deploy again, even one that failed, was canceled or is in progress, not the branch's latest commit; it reuses the stored build of that commit and builds only when there is none; a service that never went live is refused; cannot be combined with commitId, imageUrl, clearCache true/clear, or buildId)"`
	BuildID    *string `json:"buildId,omitempty" jsonschema:"services linked to a build source only: deploy this build (a bld- id from the build source's builds) instead of the source's current build; cannot be combined with imageUrl, commitId or deployMode"`
	// ClearCache is a boolean on Render's MCP server (w5/m145); bex also keeps
	// accepting its REST clear|do_not_clear spelling.
	ClearCache any    `json:"clearCache,omitempty" jsonschema:"true clears the build cache (Render's MCP boolean); the REST strings clear and do_not_clear are also accepted. With the build cache on, as it is in every bex workspace, clearing deletes the service's cached build layers, rebuilds without them, and caches the fresh build for later deploys."`
	Confirm    string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment"`
}

// rollbackDeployArgs is rollback_deploy's input: getDeployArgs plus the
// confirm argument older clients still send (w8/187).
type rollbackDeployArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	DeployID  string `json:"deployId" jsonschema:"the deploy id (dep-…), as returned by list_deploys"`
	Confirm   string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment"`
}

type serviceArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
}

// RegisterMCP adds the deploy-history tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_deploy_hook",
		Title:       "Get deploy hook URL",
		Description: "Get (or lazily create) a service's secret deploy-hook URL. Anyone holding the URL can trigger a deploy without an API key; treat it as a credential and do not log it. API keys cannot call this tool. Returns {url}. Render shows this URL only in its dashboard.",
		// Its first call mints the hook and every call reveals a credential,
		// so it is not read-only, whatever its get_ prefix says: a host that
		// auto-approves reads still asks (w34-routine/136).
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, DeployHookView, error) {
		hook, err := s.GetDeployHook(ctx, in.ServiceID)
		return nil, hook, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "regenerate_deploy_hook",
		Title:       "Regenerate deploy hook URL",
		Description: "Rotate a service's secret deploy-hook URL. The old URL stops working immediately, so update every CI system that used it. API keys cannot call this tool. Returns {url}, the new one. Render rotates it only in its dashboard.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, DeployHookView, error) {
		hook, err := s.RegenerateDeployHook(ctx, in.ServiceID)
		return nil, hook, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_deploys",
		Title:       "List deploys",
		Description: "List a service's deploy history, newest first, with Render lifecycle status and created/updated/finished timestamp filters. Returns Render's text: a JSON array of up to `limit` deploys (default 10), then `cursor: <id>` — pass it back as cursor to fetch the next page; an empty page (`[]`, cursor \"\") means the end.",
		InputSchema: mcputil.InputSchema[listDeploysArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listDeploysArgs) (*mcp.CallToolResult, any, error) {
		// Authorize first, so a denied caller leaves its row; the As seam names
		// the deploys.List audit verb the s.List call recorded instead of the
		// closure's frame.
		a, found := s.AuthorizeVisibleAppAs(ctx, "deploys.List", core.RelCanViewActivity, in.ServiceID)
		// The two arguments Render's tool forwards to its REST list answer that
		// list's refusal, relayed, the cursor's first, and both before the
		// service (read live 2026-12-28, w6/476, w6/477).
		limit, set, refusal := mcputil.RelayedPageLimit(core.ZeroFirstThousand, mcputil.TruncatedNumber(in.Limit))
		if err := core.CheckBareCursor(in.Cursor, nil, ids.Deploy); err != nil {
			refusal = mcputil.RelayedRefusal(err)
		}
		if err := mcputil.ServiceListRefusal(found, refusal, " ", in.ServiceID); err != nil {
			return nil, nil, err
		}
		// Render's own tool's default page of 10 when unset (w2/m31: an agent
		// polling a long-lived service should not re-fetch hundreds of deploys
		// per call; page with cursor), and REST's first 1000 for a zero
		// (w6/m1164).
		if !set {
			limit = 10
		}
		// The status and the times are bex's own: they keep FilterOf's words
		// and wait for the service.
		filter, err := FilterOf(
			in.Statuses,
			in.CreatedBefore, in.CreatedAfter,
			in.UpdatedBefore, in.UpdatedAfter,
			in.FinishedBefore, in.FinishedAfter,
			in.Cursor, limit,
		)
		if err != nil {
			return nil, nil, err
		}
		deploys, err := s.listFetched(ctx, a, filter)
		if err != nil {
			return nil, nil, err
		}
		// Render's text (pkg/deploy/tools.go): the bare deploy array, then
		// "\n\n cursor: " and the last deploy's id to echo back as cursor, or
		// "" when this page is empty (the end of the history).
		out := make([]renderDeploy, len(deploys))
		cursor := ""
		for i, d := range deploys {
			out[i] = toRenderDeploy(d)
			cursor = d.ID
		}
		return mcputil.RenderListWithCursor(out, cursor)
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_deploy",
		Title:       "Get deploy details",
		Description: "Get one deploy by id — poll this after triggering a deploy until status is live (or a *_failed/canceled status).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getDeployArgs) (*mcp.CallToolResult, renderDeploy, error) {
		d, err := s.Get(ctx, in.ServiceID, in.DeployID)
		if err != nil {
			return nil, renderDeploy{}, err
		}
		return nil, toRenderDeploy(d), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "cancel_deploy",
		Title:       "Cancel deploy",
		Description: "Cancel a still-in-progress deploy — kills its in-flight build (if any), marks it canceled and returns it. 409s once the deploy has already reached a final status (live/*_failed/canceled).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getDeployArgs) (*mcp.CallToolResult, renderDeploy, error) {
		d, err := s.Cancel(ctx, in.ServiceID, in.DeployID)
		if err != nil {
			return nil, renderDeploy{}, err
		}
		return nil, toRenderDeploy(d), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "rollback_deploy",
		Title:       "Roll back deploy",
		Description: "Roll back to a previously-live deploy's artifact and retained configuration without overwriting saved settings. Creates a new deploy and returns it. The new deploy runs the target's commands, environment variables and secret files; a target whose build or settings are no longer stored is refused with the reason, and no deploy is created. Turns auto-deploy off for the service, as every Render rollback does, even if the rollback deploy fails.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in rollbackDeployArgs) (*mcp.CallToolResult, renderDeploy, error) {
		d, err := s.Rollback(core.WithConfirm(ctx, in.Confirm), in.ServiceID, in.DeployID)
		if err != nil {
			return nil, renderDeploy{}, err
		}
		return nil, toRenderDeploy(d), nil
	})

	// trigger_deploy fires a new deploy — Render's POST .../deploys as an MCP
	// tool (w2/m44). imageUrl allows image-backed services to deploy a specific
	// tag or digest without re-applying the whole service spec. commitId/deployMode carry
	// the same semantics as the REST body.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "trigger_deploy",
		Title:       "Trigger deploy",
		Description: "Trigger a new deploy for a service. For image-backed services, imageUrl deploys another tag or digest of the configured image (host, repository and image name must match). For repo-backed services, commitId pins the build to a specific git ref (default: Branch HEAD). deployMode: deploy_only deploys the code of the service's newest deploy again, even one that failed, was canceled or is in progress, not the branch's latest commit; it reuses the stored build of that commit and builds only when there is none (it is refused on a service that never went live, and cannot be combined with commitId, imageUrl, clearCache true/clear, or buildId). clearCache: true (Render's MCP boolean, or the REST string clear) rebuilds without importing prior layers when registry build caching is enabled (and still exports a fresh cache); with caching off it is a no-op. Returns the new deploy; poll with get_deploy until status is live. A deploy that waits behind the one in progress answers a sentence instead; find it with list_deploys (status queued).",
		InputSchema: mcputil.InputSchema[triggerDeployArgs](
			mcputil.PropTypes("clearCache", "boolean", "string"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in triggerDeployArgs) (*mcp.CallToolResult, renderDeploy, error) {
		clearCache, clearErr := clearCacheArg(in.ClearCache)
		deployMode, modeErr := deployModeArg(in.DeployMode)
		p := paramsAsSent(in.CommitID, in.ImageURL, in.BuildID)
		p.DeployMode, p.ClearCache = deployMode, clearCache
		p.invalid = cmp.Or(clearErr, modeErr, p.invalid)
		d, err := s.Trigger(core.WithSettleDeployRow(core.WithConfirm(ctx, in.Confirm)), in.ServiceID, p)
		if err != nil {
			return nil, renderDeploy{}, err
		}
		// A deploy waiting behind the one in progress is REST's 202 Queued
		// (w8/378): the text is Render's sentence, and structuredContent still
		// carries the queued row for a client that reads it.
		if d.Status == store.DeployQueued {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: queuedTriggerText}}}, toRenderDeploy(d), nil
		}
		return nil, toRenderDeploy(d), nil
	}, func(in triggerDeployArgs) error {
		// With no workspace selected (w37/m971), Render's handler refuses
		// clearCache before it reads the workspace, with no check of the
		// caller first; the gate has checked the call's scope.
		_, err := clearCacheArg(in.ClearCache)
		return err
	})
	s.registerBuildTools(srv)
}
