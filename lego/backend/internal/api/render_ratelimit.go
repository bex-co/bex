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

package api

import (
	"context"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's public API rate limits (w8/410): "Rate limits are shared for a set
// of endpoints … All but one of these rate limits apply for your user except
// for deploys which is per service." (api-docs.render.com/reference/rate-limiting,
// read 2026-11-22.) A Render-contract REST operation, and a Render MCP tool,
// spends one token of exactly one row in place of bex-api's general budget
// (BEX_RATE_LIMIT). Sandbox operations keep their own table (w22/m443), asked
// first. GraphQL is the dashboard's transport, not a Render surface, so it
// keeps the general budget; so does a Kratos session on REST, which is the
// dashboard's browser (Render's public API takes API keys only).
//
// The deploy row is the exception to "one token of one row" at the limiter: it
// is ten a minute per service, so only a caller the verb has authorized spends
// it, keyed by the service's srv- id (core.SettleDeployRowSpend, w37/m980).
// Until then the request holds one token of the caller's own budget, which the
// settle gives back: a refused call (another workspace's, a read-only key's,
// an unknown id) costs the caller and never the service.

// renderRateRow is one row of Render's table.
type renderRateRow string

const (
	renderRowServiceCreate renderRateRow = "service_create" // POST /v1/services
	renderRowDeploy        renderRateRow = "deploy"         // update, deploy, resume, suspend, deploy hooks: per service
	renderRowCustomDomain  renderRateRow = "custom_domain"  // create and verify a custom domain
	renderRowJobs          renderRateRow = "jobs"           // POST /v1/services/{serviceId}/jobs
	renderRowLogs          renderRateRow = "logs"           // GET /v1/logs, /logs/subscribe, /logs/values
	renderRowWrite         renderRateRow = "write"          // every other POST, PATCH, PUT and DELETE
	renderRowRead          renderRateRow = "read"           // every other GET (and HEAD)
)

// renderRowRates is Render's table: requests per window.
var renderRowRates = map[renderRateRow]struct {
	requests int
	per      time.Duration
}{
	renderRowServiceCreate: {20, time.Hour},
	renderRowDeploy:        {10, time.Minute},
	renderRowCustomDomain:  {50, time.Hour},
	renderRowJobs:          {100, time.Minute},
	renderRowLogs:          {30, time.Minute},
	renderRowWrite:         {30, time.Minute},
	renderRowRead:          {400, time.Minute},
}

// renderOperationRows names the pinned spec's operations that have a row of
// their own. Every other operation takes the read row for a GET and the write
// row for anything else. Render's page lists POST, PATCH and DELETE as writes;
// a PUT (the env var and secret file writes) is one too.
var renderOperationRows = map[string]renderRateRow{
	"create-service":        renderRowServiceCreate,
	"update-service":        renderRowDeploy,
	"create-deploy":         renderRowDeploy,
	"resume-service":        renderRowDeploy,
	"suspend-service":       renderRowDeploy,
	"create-custom-domain":  renderRowCustomDomain,
	"refresh-custom-domain": renderRowCustomDomain,
	"post-job":              renderRowJobs,
	"list-logs":             renderRowLogs,
	"subscribe-logs":        renderRowLogs,
	"list-logs-values":      renderRowLogs,
}

func renderOperationRow(operationID, method string) renderRateRow {
	if row, ok := renderOperationRows[operationID]; ok {
		return row
	}
	if method == http.MethodGet {
		return renderRowRead
	}
	return renderRowWrite
}

// renderMCPToolRows gives each Render MCP tool bex serves the row of the REST
// request render-oss/render-mcp-server makes for it, one call one request:
// its tools call Render's public API with the caller's API key. The tools bex
// does not serve (mcpKnownUpstreamOnly: the workflow tools) have none, and
// neither do renderMCPToolsWithoutRequest. TestEveryRenderMCPToolHasARow
// holds this against the pin.
var renderMCPToolRows = map[string]renderRateRow{
	"create_web_service":           renderRowServiceCreate,
	"create_static_site":           renderRowServiceCreate,
	"create_cron_job":              renderRowServiceCreate,
	"trigger_deploy":               renderRowDeploy,
	"suspend_service":              renderRowDeploy,
	"resume_service":               renderRowDeploy,
	"list_logs":                    renderRowLogs,
	"list_log_label_values":        renderRowLogs,
	"create_postgres":              renderRowWrite,
	"create_key_value":             renderRowWrite,
	"update_environment_variables": renderRowWrite,
	"run_cron_job":                 renderRowWrite,
	"cancel_cron_job_run":          renderRowWrite,
	"create_blueprint":             renderRowWrite,
	"plan_blueprint":               renderRowWrite,
	"approve_blueprint":            renderRowWrite,
	"update_blueprint":             renderRowWrite,
	"get_blueprint":                renderRowRead,
	"list_blueprints":              renderRowRead,
	"get_deploy":                   renderRowRead,
	"get_key_value":                renderRowRead,
	"get_metrics":                  renderRowRead,
	"get_postgres":                 renderRowRead,
	"get_service":                  renderRowRead,
	"list_deploys":                 renderRowRead,
	"list_environment_variables":   renderRowRead,
	"list_events":                  renderRowRead,
	"list_key_value":               renderRowRead,
	"list_postgres_instances":      renderRowRead,
	"list_projects":                renderRowRead,
	"list_services":                renderRowRead,
	"list_workspaces":              renderRowRead,
	"query_render_postgres":        renderRowRead,
	"select_workspace":             renderRowRead, // RetrieveOwner
}

// renderMCPToolsWithoutRequest are the Render MCP tools that make no request
// of Render's API, so spend no row of its table: get_selected_workspace reads
// the session alone (render-mcp-server pkg/owner/tools.go).
var renderMCPToolsWithoutRequest = map[string]struct{}{
	"get_selected_workspace": {},
}

// RenderRateLimits holds Render's public API buckets: one keyed limiter per
// row. They are core's token buckets: each row admits its figure as a burst and
// refills continuously, and when SetSharedStore is wired (w8/m579) every
// replica shares one Postgres store. Render's page names no limit per
// workspace, and bex keeps none (w22/042): each member of a workspace, and
// each API key with no recorded creator, spends only their own rows.
type RenderRateLimits struct {
	// Keys resolves an API key to its creator, so a user's keys share that
	// user's rows (core.RateLimitUser).
	Keys core.KeyCreatorResolver

	rows map[renderRateRow]*core.KeyedRateLimiter[string]
}

// NewRenderRateLimits returns the buckets at Render's rates. A bucket is kept
// at least until it would be full again, so an hourly row cannot be reset by
// going idle for the general limiter's ten minutes.
func NewRenderRateLimits(keys core.KeyCreatorResolver) *RenderRateLimits {
	rows := make(map[renderRateRow]*core.KeyedRateLimiter[string], len(renderRowRates))
	for row, r := range renderRowRates {
		perMinute := float64(r.requests) * float64(time.Minute) / float64(r.per)
		rows[row] = core.NewKeyedRateLimiter[string](perMinute, r.requests, max(limiterIdle, r.per), limiterSweepEvery)
	}
	return &RenderRateLimits{Keys: keys, rows: rows}
}

// SetSharedStore backs every Render row with a cross-replica RateLimitStore.
func (l *RenderRateLimits) SetSharedStore(store core.RateLimitStore) {
	if l == nil {
		return
	}
	for row, limiter := range l.rows {
		limiter.SetSharedStore(store, "render:"+string(row), nil)
	}
}

// ServiceDeploys is the deploy row's limiter, keyed by service id. The verbs
// spend it once they have authorized the caller, and a deploy hook once its
// key names the service: Render counts hooks in the same ten a minute.
func (l *RenderRateLimits) ServiceDeploys() *core.KeyedRateLimiter[string] {
	return l.rows[renderRowDeploy]
}

// renderLimited reports whether a caller's requests take Render's rows:
// core.RenderLimitedCaller, shared with the verb settle so the middleware
// classification and the settle can never disagree.
func renderLimited(ctx context.Context) bool {
	return core.RenderLimitedCaller(ctx)
}

// bucket is what one request of a per-user row spends: the caller's user's
// bucket of that row. The deploy row is per service and spent by the verb
// (ServiceDeploys).
func (l *RenderRateLimits) bucket(ctx context.Context, row renderRateRow) core.RateLimitBucket {
	return l.rows[row].Handle(core.RateLimitUser(ctx, l.Keys))
}

// renderRESTOperations is the REST mount's hook into the general limiter
// (OperationLimits): a request bex's REST mux routes to a Render operation
// spends that operation's row. A bex-native route, an unknown path and a
// session caller spend the general budget.
type renderRESTOperations struct {
	limits   *RenderRateLimits
	rest     *http.ServeMux
	contract *renderOpenAPIContract
	// general is the limiter whose caller bucket a deploy-row request holds
	// until its verb settles (core.SettleDeployRowSpend).
	general *RateLimiter
}

func (o renderRESTOperations) RequestBuckets(r *http.Request) []core.RateLimitBucket {
	if !renderLimited(r.Context()) {
		return nil
	}
	probe := r
	if r.Method == http.MethodHead {
		// A HEAD is a GET without its body, on the mux and on Render's table.
		get := *r
		get.Method = http.MethodGet
		probe = &get
	}
	_, pattern := o.rest.Handler(probe)
	if pattern == "" {
		return nil
	}
	route, _, _, ok := o.contract.renderOperation(pattern, probe)
	if !ok {
		return nil
	}
	row := renderOperationRow(compatOperationID(route.Operation.OperationID), probe.Method)
	if row == renderRowDeploy {
		// The verb spends the service's bucket once it has authorized the
		// caller and gives this token back; its workspace's general bucket,
		// which no Render row spends (w22/042), is left alone.
		return []core.RateLimitBucket{o.general.Handle(o.general.callerKey(r))}
	}
	return []core.RateLimitBucket{o.limits.bucket(r.Context(), row)}
}

// restRateLimitMiddleware is the general limiter for the REST mount, which
// also classifies Render's operations into their rows (w8/410).
func (s *Server) restRateLimitMiddleware(restMux *http.ServeMux, contract *renderOpenAPIContract) func(http.Handler) http.Handler {
	if s.RateLimiter == nil || s.RenderRateLimits == nil {
		return s.rateLimitMiddleware()
	}
	rl := s.RateLimiter
	ops := operationChain{rl.Operations, renderRESTOperations{limits: s.RenderRateLimits, rest: restMux, contract: contract, general: rl}}
	return func(next http.Handler) http.Handler { return rl.middlewareWith(ops, next) }
}

// LimitRenderOperations gives the Render-contract REST operations and MCP
// tools Render's per-endpoint rates in place of the general budget, and deploy
// hooks the deploy row's per-service bucket (w8/410). It does nothing without
// a general limiter (BEX_RATE_LIMIT=0 turns both off), and must run before
// Handler().
func (s *Server) LimitRenderOperations() {
	if s.RateLimiter == nil {
		return
	}
	var keys core.KeyCreatorResolver
	if s.Apps != nil && s.Apps.Base != nil {
		keys = s.Apps.KeyCreators
	}
	s.RenderRateLimits = NewRenderRateLimits(keys)
	if s.RateLimitStore != nil {
		s.RenderRateLimits.SetSharedStore(s.RateLimitStore)
	}
	if s.Deploys != nil {
		s.Deploys.ServiceDeployRate = s.RenderRateLimits.ServiceDeploys()
	}
	// The suspend, resume and update verbs spend the same per-service bucket
	// the trigger verb and the deploy hook spend, so apps verbs share the
	// limiter instance (w22/042 limits deploys per service, however the
	// caller spells it).
	if s.Apps != nil {
		s.Apps.ServiceDeployRate = s.RenderRateLimits.ServiceDeploys()
	}
}

// mcpRenderRateLimits charges a Render MCP tool call to its row and gives the
// request's general token back, so the call is counted once, as its REST
// request is. A bex-only tool, a call no HTTP limiter admitted (stdio) and a
// session caller keep the general budget. A deploy-row tool keeps the general
// token until its verb has authorized the caller and spends the service's
// bucket in its place (core.SettleDeployRowSpend).
func (s *Server) mcpRenderRateLimits(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if method != "tools/call" || !ok || call.Params == nil || s.RenderRateLimits == nil || s.RateLimiter == nil {
			return next(ctx, method, req)
		}
		row, ok := renderMCPToolRows[call.Params.Name]
		scope := core.RateLimitScopeFrom(ctx)
		if !ok || row == renderRowDeploy || scope == nil || !renderLimited(ctx) {
			return next(ctx, method, req)
		}
		now := s.RateLimiter.clock()
		scope.Refund(ctx, now)
		states, err := core.ChargeRateLimit(ctx, scope.Header(), now, core.RateLimitedCode, s.RenderRateLimits.bucket(ctx, row))
		if err != nil {
			return mcpCallError(ctx, core.MCPError(err)), nil
		}
		if h := scope.Header(); h != nil {
			core.SetRateLimitHeaders(h, false, states...)
		}
		return next(ctx, method, req)
	}
}
