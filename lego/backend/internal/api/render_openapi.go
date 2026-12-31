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
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/bex-co/bex/lego/backend/internal/api/openapi"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	"github.com/bex-co/bex/lego/types/tiers"
)

const (
	renderOpenAPISHA256 = "d32aa9a19a04490a39ffb9976e2d6bfc8caf7c486b58300dc684970afcc26c36"
	renderAPIPrefix     = "/v1"
)

// renderOpenAPISource is Render's complete, unversioned public contract,
// fetched on 2026-12-22 (round-16 drift, w6/332: still 279 operations; the
// credential create no longer says "Requires an admin", so a Developer
// creates one; round-15 drift on 2026-12-21, w41/m1: still 279 operations;
// trigger-build-source-build's commitId, served since w41/m2, the environment
// plan check, three sandbox plans, five errorCode values and Workflows'
// scheduleWithCursor; round-14 drift on 2026-12-14, w2/m1156: 275 -> 279
// operations, the four sandbox ports operations, six errorCode values, corrected success
// statuses and bodies, queuedServices, bandwidth-sources' series array;
// round-13 drift on 2026-12-12, w7/103: postgres and postgresDetail
// gain an optional minorVersion, still 275 operations. 2026-12-11 round-12 drift, w2/106: still 275 operations, a
// read-only passwordEncryption on postgres and postgresDetail and a writable
// one on postgresPATCHInput; round-11 drift on 2026-12-10, w7/m905: 267 -> 275 operations,
// seven Postgres metrics and bulk build-source linking; round-10 drift, w3/m746: 265 -> 267 operations,
// the Workflows deliverFlowRunSignal and stop-sandbox-execution, both
// omissions, and create-sandbox's idleTimeoutSeconds description; round 9 on
// 2026-11-23, w4/m596: 264 -> 265 operations,
// suspend-sandbox, trigger-build-source-build deploy scope and deploys/
// skippedServices response, logs and metrics project/environment/region
// filters, add-resources-to-environment 201, and create-sandbox-group
// environmentId; round 8 on 2026-11-16, w8/m442: 263 -> 264 operations,
// the Workflows step-attempt read, the logs build filter, an envGroup read's
// optional values and the reserved sbb- build name; round 7 on 2026-11-13,
// w3/m367: 255 -> 263, the sandbox build delete and sandbox-group
// credentials; round 6 on 2026-11-08
// added sandbox builds, round 5 on 2026-11-02 was w2/m251: 208 -> 252, and the
// 2026-09-11 pin came from w6/073). It is embedded by the leaf asset
// package so the test-only response validator (internal/rendertest) reads the
// very same bytes.
var renderOpenAPISource = openapi.RenderPublicAPI

type renderOpenAPIContract struct {
	document *openapi3.T
	router   routers.Router
	// allowedQuery is the per-operation set of accepted query names, resolved
	// once at load time. Keyed by the operation pointer rather than its id so
	// operations the upstream document leaves unnamed cannot collide on "".
	allowedQuery map[*openapi3.Operation]map[string]struct{}
	// explodeFalseQuery is the per-operation list of form/explode=false array
	// query parameter names, resolved once at load time after
	// applyRenderCompatibility.
	explodeFalseQuery map[*openapi3.Operation][]string
	// undeclaredQuery is each operation's undeclaredQueryAnswerFor, resolved
	// once at load time like allowedQuery.
	undeclaredQuery map[*openapi3.Operation]undeclaredQueryAnswer
	// errorCodes is the errorCode vocabulary: the only codes Render's error
	// body carries (w8/411).
	errorCodes map[string]bool
}

var renderContractOnce = sync.OnceValues(loadRenderOpenAPIContract)

// bex relaxes only requiredness that predates the runtime contract gate. The
// fields remain type-checked whenever supplied. Keeping this operation-keyed
// makes each compatibility concession visible and testable instead of
// weakening shared component schemas indiscriminately.
//
// `ownerId` is never relaxed on a create without its handler refusing it:
// Render requires it, and a create without it landed in the caller's default
// workspace, one the client never named (w8/355). The webhook create's own
// handler refuses it as WEBHOOK_OWNER_REQUIRED, and the Key Value create's in
// Render's turn, after the name (w6/m1169).
var renderRequiredCompatibility = map[string][]string{
	"create-env-group": {"envVars"},
	// Render's creates judge a name left out in their own turn (w6/m1169),
	// and the Postgres create a version left out (w6/424): the handlers
	// refuse each, as they refuse one sent blank.
	"create-key-value": {"plan", "name", "ownerId"},
	"create-postgres":  {"plan", "version", "name"},
	"create-service":   {"type", "name"},
	"create-webhook":   {"ownerId", "enabled", "eventFilter"},
	// bex names a registry by `host`, not Render's `registry` enum
	// (registrycreds/rest.go), and its PATCH is per-field partial. Requiring
	// Render's fields left no body the strict handler accepts (w8/135).
	"create-registry-credential": {"registry"},
	"update-registry-credential": {"name", "registry", "username", "authToken"},
}

// renderCommaListQueryCompatibility names query parameters whose pinned schema
// declares ONE enum value but whose live Render API accepts several,
// comma-separated. The pinned spec alone does not reveal it; Render's own MCP
// server does: render-mcp-server pkg/event/tools.go collapses list_events'
// eventTypes array onto this very parameter as strings.Join(eventTypes, ","),
// with the comment "The schema declares one `type` value, but the API accepts
// several separated by commas" (w1/m165).
//
// The parameter is re-declared, for that operation only, as OpenAPI's own
// encoding of a comma list — style=form, explode=false, an array whose items are
// the pinned single-value schema. The gate judges each element itself, in
// Render's words and before anything else (judgeEventTypes, w6/422), and
// leaves `type` out of the validation clone (renderListFilters).
var renderCommaListQueryCompatibility = map[string][]string{
	"list-events": {"type"},
}

// renderOpenQueryCompatibility names query parameters whose pinned enum the
// live Render API does not judge: it takes any value. The parameter is
// re-declared on a copy without its enum, its type and default kept.
//
// Render's live log reads take any `direction` and read every value but
// `forward`, `FORWARD` and `sideways` included, as the default, backward
// (read 2026-12-24, w6/364; logs.LogQuery.validate). Its audit log lists
// share the parameter and read it alike (read 2026-12-28, w6/451;
// audit.Filter.Direction).
var renderOpenQueryCompatibility = map[string][]string{
	"list-logs":                    {"direction"},
	"list-logs-values":             {"direction"},
	"subscribe-logs":               {"direction"},
	"list-owner-audit-logs":        {"direction"},
	"list-organization-audit-logs": {"direction"},
}

// renderEmptyQueryCompatibility names query parameters whose live Render API
// takes an empty value, which the pinned document does not allow
// (allowEmptyValue). Render's three log reads take a blank value of every
// array filter, alone and beside another (read live 2026-12-24, w6/363,
// w6/369, w6/383), and the handler gives each its reading: `instance=` reads
// the lines that name no instance (logs.namesNoInstance), `build=` those that
// name no build, `type=` none, a blank `resource` is dropped from the scope,
// and every other filter's blank reads as though it were absent
// (logs.LogQuery.withBlankValuesRead). Render's resource lists take a blank
// value of each filter below too (read live 2026-12-25, w6/414): GET
// /services and /projects read it as a value no row holds
// (core.QueryListNamesNothing) and the others as though it were absent
// (core.QueryList), or hold no row the reference account could read it on.
// GET /projects and /blueprints look a blank ownerId up as a workspace they
// cannot find, 404 `not found: owners ` (core.OwnersNotFoundBlankToo), and
// the notification override and resource log stream lists drop it (read live
// 2026-12-25, w6/421). GET /environments drops a blank projectId and asks for
// one after the owners, 400 `at least one projectID is required` (w6/422). A
// custom domain, route, header or owner filter reads a blank value as one no
// row holds, and the override, log stream and workflow lists, on which the
// reference account holds no row, took one (read live 2026-12-27, w6/m1173).
var renderEmptyQueryCompatibility = map[string][]string{
	"list-logs":                   logs.RenderListFilters,
	"list-logs-values":            logs.RenderListFilters,
	"subscribe-logs":              logs.RenderListFilters,
	"list-services":               {"name", "ownerId", "environmentId"},
	"list-postgres":               {"name", "ownerId", "environmentId"},
	"list-key-value":              {"name", "ownerId", "environmentId"},
	"list-projects":               {"name", "ownerId"},
	"list-blueprints":             {"ownerId"},
	"list-environments":           {"name", "ownerId", "environmentId", "projectId"},
	"list-env-groups":             {"name", "ownerId", "environmentId"},
	"list-disks":                  {"name", "ownerId", "serviceId"},
	"list-webhooks":               {"ownerId"},
	"list-registry-credentials":   {"name", "username", "ownerId"},
	"list-build-sources":          {"name", "ownerId"},
	"list-notification-overrides": {"ownerId", "serviceId"},
	"list-resource-log-streams":   {"ownerId", "logStreamId", "resourceId"},
	"list-custom-domains":         {"name"},
	"list-routes":                 {"source", "destination"},
	"list-headers":                {"name", "path", "value"},
	"list-owners":                 {"name", "email"},
	"listWorkflows":               {"name", "ownerId", "workflowID", "environmentId"},
}

// renderLiveQueryRefusals names query parameters the pinned document declares
// on an operation that Render's live API refuses as undeclared. Unlike the
// compatibility maps, it narrows the document, and only to what a dated live
// read of Render showed. list-http-filter-values takes `service` and answers
// `resource` with 400 "invalid filter parameter: resource is not a valid
// field" (w6/327, read 2026-12-22), though its siblings take both.
var renderLiveQueryRefusals = map[string][]string{
	"list-http-filter-values": {"resource"},
}

// undeclaredQueryAnswer is how Render's live API answers a query parameter an
// operation does not declare. A read-only sweep of every GET in the pinned
// document on the reference account (w6/335, 2026-12-22; ADR018 § API
// contract) found three answers, and its write routes were not read.
type undeclaredQueryAnswer uint8

const (
	// undeclaredQueryNamed is bex's own refusal, naming every undeclared
	// parameter and the operation, for an operation whose answer is unread:
	// every write.
	undeclaredQueryNamed undeclaredQueryAnswer = iota
	// undeclaredQueryFilterField is `invalid filter parameter: foo is not a
	// valid field`, naming one parameter bare.
	undeclaredQueryFilterField
	// undeclaredQuerySchemaPath is `could not parse filter parameters: schema:
	// invalid path "foo"`, naming one parameter quoted and counting the rest.
	undeclaredQuerySchemaPath
	// undeclaredQueryIgnored answers as though the parameter were absent.
	undeclaredQueryIgnored
)

// renderUndeclaredQueryAnswers names the answer of each read that declares
// query parameters, keyed by compatOperationID. The other reads follow
// undeclaredQueryAnswerFor's rules: every /metrics path answers
// undeclaredQueryFilterField (w6/327), and a read declaring no query parameter
// ignores one, as each of the 24 such reads swept did (retrieve-service,
// retrieve-deploy, retrieve-event, the Postgres reads, retrieve-project, ...).
// Two entries are their family's sentence: list-blueprint-syncs and
// list-builds-in-build-source answer 404 for an id that exists nowhere before
// it (renderParentFirstLists), and the reference account has neither. The
// sandbox reads ignore one on every route swept, so the family's others are
// taken to.
var renderUndeclaredQueryAnswers = map[string]undeclaredQueryAnswer{
	"list-services":                      undeclaredQueryFilterField,
	"list-deploys":                       undeclaredQueryFilterField,
	"get-env-vars-for-service":           undeclaredQueryFilterField,
	"list-secret-files-for-service":      undeclaredQueryFilterField,
	"list-events":                        undeclaredQueryFilterField,
	"list-headers":                       undeclaredQueryFilterField,
	"list-routes":                        undeclaredQueryFilterField,
	"list-custom-domains":                undeclaredQueryFilterField,
	"list-job":                           undeclaredQueryFilterField,
	"list-env-groups":                    undeclaredQueryFilterField,
	"list-blueprints":                    undeclaredQueryFilterField,
	"list-blueprint-syncs":               undeclaredQueryFilterField,
	"list-projects":                      undeclaredQueryFilterField,
	"list-registry-credentials":          undeclaredQueryFilterField,
	"list-build-sources":                 undeclaredQueryFilterField,
	"list-builds-in-build-source":        undeclaredQueryFilterField,
	"get-env-vars-for-build-source":      undeclaredQueryFilterField,
	"list-secret-files-for-build-source": undeclaredQueryFilterField,
	"list-owners":                        undeclaredQueryFilterField,

	"list-postgres":                undeclaredQuerySchemaPath,
	"list-key-value":               undeclaredQuerySchemaPath,
	"list-disks":                   undeclaredQuerySchemaPath,
	"list-environments":            undeclaredQuerySchemaPath,
	"list-webhooks":                undeclaredQuerySchemaPath,
	"list-webhook-events":          undeclaredQuerySchemaPath,
	"listWorkflows":                undeclaredQuerySchemaPath,
	"list-logs":                    undeclaredQuerySchemaPath,
	"list-logs-values":             undeclaredQuerySchemaPath,
	"subscribe-logs":               undeclaredQuerySchemaPath,
	"list-resource-log-streams":    undeclaredQuerySchemaPath,
	"list-notification-overrides":  undeclaredQuerySchemaPath,
	"list-owner-audit-logs":        undeclaredQuerySchemaPath,
	"list-organization-audit-logs": undeclaredQuerySchemaPath,

	"list-sandboxes":             undeclaredQueryIgnored,
	"retrieve-sandbox":           undeclaredQueryIgnored,
	"list-sandbox-ports":         undeclaredQueryIgnored,
	"retrieve-sandbox-port":      undeclaredQueryIgnored,
	"list-sandbox-executions":    undeclaredQueryIgnored,
	"retrieve-sandbox-execution": undeclaredQueryIgnored,
	"list-sandbox-groups":        undeclaredQueryIgnored,
	"list-sandbox-builds":        undeclaredQueryIgnored,
	"list-sandbox-snapshots":     undeclaredQueryIgnored,
	"retrieve-sandbox-snapshot":  undeclaredQueryIgnored,
}

// renderParentFirstLists are the lists that look their parent up between their
// two readings of the query, with the kind of parent (read live 2026-12-28 on
// ids of nothing, w6/457): the cursor and the limit answer first, then the
// parent's 404, then what the filter parser refuses, an undeclared parameter or
// an escape that does not unescape. The gate runs the handler without what it
// refuses and answers the refusal in place of the page (answerRefusedQuery).
// Every other list of the filter parser refuses its query before it looks a
// parent up.
var renderParentFirstLists = map[string]string{
	"list-blueprint-syncs":        "blueprint",
	"list-builds-in-build-source": "build source",
}

// parentFirst is the kind of parent the list route serves looks up first
// (renderParentFirstLists), "" for every other route and for one outside the
// contract, nil.
func parentFirst(route *routers.Route) string {
	if route == nil {
		return ""
	}
	return renderParentFirstLists[compatOperationID(route.Operation.OperationID)]
}

// undeclaredQueryAnswerFor is the answer an operation gives a query parameter
// it does not declare.
func undeclaredQueryAnswerFor(path, method string, item *openapi3.PathItem, operation *openapi3.Operation) undeclaredQueryAnswer {
	if answer, ok := renderUndeclaredQueryAnswers[compatOperationID(operation.OperationID)]; ok {
		return answer
	}
	switch {
	case method != http.MethodGet:
		return undeclaredQueryNamed
	case strings.HasPrefix(path, "/metrics/"):
		return undeclaredQueryFilterField
	case !declaresQuery(item, operation):
		return undeclaredQueryIgnored
	}
	return undeclaredQueryNamed
}

// declaresQuery reports whether the document gives the operation, or its path,
// a query parameter.
func declaresQuery(item *openapi3.PathItem, operation *openapi3.Operation) bool {
	for _, parameters := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
		for _, ref := range parameters {
			if ref != nil && ref.Value != nil && ref.Value.In == openapi3.ParameterInQuery {
				return true
			}
		}
	}
	return false
}

var renderOptionalParameterCompatibility = map[string][]string{
	// The three log reads' ownerId is judged outside the document, in
	// Render's place (judgeLogOwner): the document would judge it before a
	// time or limit that does not convert, which Render answers first.
	"list-logs": {"ownerId"},
	// list-logs-values' label is judged before the gate (judgeLogLabel).
	"list-logs-values": {"ownerId", "label"},
	"subscribe-logs":   {"ownerId"},
	// list-environments answers an ownerId it cannot find before it asks for
	// a projectId (read live 2026-12-25, w6/421), so the handler asks for
	// one, sent blank or left out alike, as Render's does.
	"list-environments": {"projectId"},
}

// renderPathParameterPatternCompatibility widens a path parameter's id-shape
// regex to also accept the prefix bex actually mints (w6/m96). Keyed
// operationId → parameter name → replacement pattern, the same
// one-concession-per-line shape as the three maps above.
//
// Render pins each id path parameter to its own historical prefix, and bex
// deliberately mints the SAME prefix for every kind these routes address —
// dsk-, whk-, evt-, job- — so ids are drop-in for Render-shaped clients
// (docs/ADR020-identifiers.md). Blueprint is the one exception: it predates
// this gate and was minted blp- against Render's exs-, which meant the
// validator rejected every REST call to a blueprint-id route with
// `invalid path parameter "blueprintId"` BEFORE authz or lookup ever ran.
// Since w2/m269 every surface shows a Blueprint as its exs- public alias
// (id.BlueprintPublicID), which Render's own pattern accepts; the durable blp-
// key stays in storage and in links saved earlier, so the widening keeps it
// addressable.
//
// Every override here must be a strict SUPERSET of the pattern it replaces —
// enforced by TestRenderPathParameterOverridesOnlyWiden. That is the invariant
// every compatibility map in this file keeps (each of the others only
// relaxes; renderLiveQueryRefusals is not one), and it is what makes this a
// compatibility concession rather than a quiet narrowing of Render's contract:
// a client holding a real Render-shaped id still gets it through the gate and
// gets an honest 404 from the store, not a syntax error about an id shape
// Render itself documents.
var renderPathParameterPatternCompatibility = map[string]map[string]string{
	"retrieve-blueprint":   {"blueprintId": renderBlueprintIDPattern},
	"update-blueprint":     {"blueprintId": renderBlueprintIDPattern},
	"disconnect-blueprint": {"blueprintId": renderBlueprintIDPattern},
	"list-blueprint-syncs": {"blueprintId": renderBlueprintIDPattern},
	// Render's sandbox ids carry 25 characters after `sbx-`; bex mints the
	// same prefix with xid's 20 (id.Sandbox, w9/m94). The routes predate
	// these operations entering the pin (round-5 drift, w2/m251), so without
	// the widening every existing sandbox call would 400 on its own id.
	"retrieve-sandbox":      {"sandboxId": renderSandboxIDPattern},
	"suspend-sandbox":       {"sandboxId": renderSandboxIDPattern},
	"terminate-sandbox":     {"sandboxId": renderSandboxIDPattern},
	"connect-sandbox-run":   {"sandboxId": renderSandboxIDPattern},
	"connect-sandbox-files": {"sandboxId": renderSandboxIDPattern},
	// Render's sandbox snapshots (w32/m285) are captured by sandbox id too.
	"create-sandbox-snapshot": {"sandboxId": renderSandboxIDPattern},
	// The members list answers each userId as Render's usr- (w5/m277); the
	// own- ids it handed out before (w6/m7) must keep resolving.
	"update-workspace-member": {"userId": renderUserIDPattern},
	"remove-workspace-member": {"userId": renderUserIDPattern},
}

// renderAnyIDReads are the reads whose path parameters Render's REST looks
// up whatever their shape, keyed operationId → parameter names. Render's
// document pins each id to its prefix, yet an id of another shape
// (`nonexistent`, `whk-short`, `DSK_X`) reads Render's 404 for the route
// (renderNotFound), not a refusal of its shape: read live with the reference
// account's Render CLI login (2026-12-25, w6/409). Each read takes an
// operation-level copy of the path item's parameter that takes any value
// (anyIDParameter); the path's writes, whose answers were not read, keep the
// shared one and its pattern.
var renderAnyIDReads = map[string][]string{
	"retrieve-webhook":     {"webhookId"},
	"list-webhook-events":  {"webhookId"},
	"retrieve-disk":        {"diskId"},
	"retrieve-blueprint":   {"blueprintId"},
	"list-blueprint-syncs": {"blueprintId"},
	"retrieve-job":         {"jobId"},
	"retrieve-event":       {"eventId"},
	// A sandbox it cannot find, `bogus` included, reads `not found` on the
	// sandbox and its executions and `not found: sandbox` on its ports
	// (2026-12-24 and 2026-12-25, w6/395, w6/411). Render looks the sandbox
	// up before it judges an execution id or a port, so `bogus/execs/bogus`
	// and `bogus/ports/abc` read those 404s too (w6/420), and the Service
	// judges the port once it has found the sandbox.
	"retrieve-sandbox":           {"sandboxId"},
	"list-sandbox-executions":    {"sandboxId"},
	"retrieve-sandbox-execution": {"sandboxId", "execId"},
	"list-sandbox-ports":         {"sandboxId"},
	"retrieve-sandbox-port":      {"sandboxId", "port"},
}

// renderQueryMaximumCompatibility raises a query parameter's declared maximum
// for one operation, keyed operationId → parameter name → new maximum. Like the
// maps above it may only widen: every entry must raise the pinned maximum
// (TestRenderQueryMaximumsOnlyWiden).
//
// list-logs: the pinned Render CLI's log viewer asks for
// logs.PaginationLogLimit (1000) lines on every scroll-to-load request
// (render-oss/cli pkg/tui/views/logview.go), against Render's own API, while
// the pinned spec declares `limit` at most 100. The gate admits the CLI's
// 1000 (w3/m475), and the logs service serves a page that size, as Render's
// live /v1/logs does (w6/359).
var renderQueryMaximumCompatibility = map[string]map[string]float64{
	"list-logs": {"limit": 1000},
}

// renderUserIDPattern accepts bex's own- user ids alongside Render's usr-.
const renderUserIDPattern = `^(?:usr|own)-[0-9a-v]{20}$`

// renderSandboxIDPattern accepts bex's 20-character sbx- ids alongside
// Render's 25-character ones.
const renderSandboxIDPattern = `^sbx-[0-9a-v]{20}(?:[0-9a-v]{5})?$`

// renderBlueprintIDPattern accepts bex's durable blp- alongside Render's exs-
// (the public alias bex returns, w2/m269). The
// character class stays Render's [0-9a-z] rather than narrowing to xid's own
// base32-hex [0-9a-v]: a real bex id satisfies both, and widening is the only
// direction this layer is allowed to move.
const renderBlueprintIDPattern = `^(?:blp|exs)-[0-9a-z]{20}$`

// These are deliberate bex query extensions on otherwise Render-shaped
// operations. All other query names must come from the matched OpenAPI
// operation (including its path-level parameters).
var renderQueryExtensions = map[string]map[string]struct{}{
	"create-service": {"dryRun": {}},
	// confirm arms a guarded patch on a protected member (w4/m126); the
	// refusal names it, so the validator must let it through.
	"update-service": {"dryRun": {}, "confirm": {}},
	// Override deploys and rollback swap the running code (w4/m176).
	"create-deploy":   {"confirm": {}},
	"rollback-deploy": {"confirm": {}},
	"delete-service":  {"confirm": {}},
	"suspend-service": {"confirm": {}},
	"resume-service":  {"confirm": {}},
	"restart-service": {"confirm": {}},

	"create-key-value": {"dryRun": {}},
	// confirm arms a protected rename, eviction or durability change
	// (w4/m127) and the first enable of external access on a Persistence
	// Off store (w4/m233).
	"update-key-value":  {"dryRun": {}, "confirm": {}},
	"delete-key-value":  {"confirm": {}},
	"suspend-key-value": {"confirm": {}},
	"resume-key-value":  {"confirm": {}},
	// Render's list-key-value omits ?suspended= (postgres has it). bex keeps the
	// handler filter as a deliberate extension so REST matches the documented
	// w2/m53 list shape (w5/060).
	"list-key-value": {"suspended": {}},

	"create-postgres": {"dryRun": {}},
	// confirm arms a protected rename or major-version upgrade, and a
	// protected failover (w4/m127).
	"update-postgres":   {"dryRun": {}, "confirm": {}},
	"failover-postgres": {"confirm": {}},
	"delete-postgres":   {"confirm": {}},
	"suspend-postgres":  {"confirm": {}},
	"resume-postgres":   {"confirm": {}},
	"restart-postgres":  {"confirm": {}},

	// Render's endpoint-id operations do not carry a workspace selector. Bex
	// accepts one consistently so a caller can address a non-default workspace
	// without weakening the endpoint-scoped store lookup.
	"retrieve-webhook": {"ownerId": {}},
	"update-webhook":   {"ownerId": {}},
	"delete-webhook":   {"ownerId": {}},
	// Render's public history envelope is unchanged; bex additionally lets the
	// dashboard and live verifier select immutable attempt outcomes directly.
	"list-webhook-events": {"ownerId": {}, "status": {}},
	// Bex's dashboard carries its selected workspace explicitly. Render's event
	// route has no owner selector, so this remains a labeled query extension.
	"retrieve-event": {"ownerId": {}},
	// Registry credentials retain workspace-scoped storage; optional selection
	// makes credentials outside the caller's default workspace manageable.
	"retrieve-registry-credential": {"ownerId": {}},
	"update-registry-credential":   {"ownerId": {}},
	"delete-registry-credential":   {"ownerId": {}},

	// The same concession the webhook and event routes above already make, for
	// the blueprint-id routes it was never extended to (w6/m96). All four bex
	// handlers read ownerId (internal/apps/rest.go), and none of Render's four
	// operations declares it, so the strict-query gate 400'd every call that
	// named a workspace — the second half of the same bug the blueprintId
	// pattern override fixes, and invisible until a test drove these routes
	// through the real composed server rather than a bare mux.
	"retrieve-blueprint":   {"ownerId": {}},
	"update-blueprint":     {"ownerId": {}},
	"disconnect-blueprint": {"ownerId": {}},
	"list-blueprint-syncs": {"ownerId": {}},

	// textMode=display matches log text against the terminal-display message
	// instead of raw bytes (w4/m189); omitted keeps Render's raw contract. The
	// dashboard's service Logs tab sends it on history and its live tail.
	"list-logs":        {"textMode": {}},
	"list-logs-values": {"textMode": {}},
	// filterDocument tails a project's saved log view (w3/m505): Render's
	// public API pins project/environment/region (round 9, w4/m596) while its
	// dashboard's saved-search filter document stays private GraphQL.
	// replayRequests is the dashboard's: it reads history beside its tail
	// (false, w4/868), and names where the request lines of a view it reopens
	// stopped (a time, w4/872).
	"subscribe-logs": {"textMode": {}, "filterDocument": {}, "replayRequests": {}},

	// Render's disk-capacity series covers only its own service disks, so its
	// schema has no `kind`. Bex reads capacity for three resource kinds through
	// one verb — a managed Postgres, a managed Key Value, and (since ADR082) a
	// service's attached disk — and selects between them with `kind`. Without
	// this entry the strict-query gate 400s the parameter, which left REST able
	// to read a disk's USED bytes (that route is bex-native, so ungated) but not
	// its capacity, while GraphQL and MCP could read both. Found by the w1/m86
	// parity audit.
	// Render's live disk-capacity, disk-usage and active-connections take
	// `instance`, which their document does not declare, as cpu takes it
	// (read 2026-12-24, w6/358; metrics.instanceTaken). Its live
	// active-connections and replication-lag take `service` too, as every other
	// /metrics read does (read 2026-12-29, w6/482).
	//
	// Every /metrics read of Render's but the three filter reads takes
	// `aggregationMethod`, which only cpu's document declares, with methods
	// of its own (read live 2026-12-24, w6/m1168; metrics.restAggregations).
	"get-disk-capacity":      {"kind": {}, "instance": {}, "aggregationMethod": {}},
	"get-disk-usage":         {"instance": {}, "aggregationMethod": {}},
	"get-active-connections": {"service": {}, "instance": {}, "aggregationMethod": {}},

	// Bex's replica-percentage surface (w5/m89's aggregateAllMethod +
	// w5/m90's percentage) on the eight App-metrics operations sharing
	// metrics.parseMetricParams. Render's pinned schema names neither, so
	// without these entries the strict-query gate 400s the exact DoD call
	// (?percentage=true&aggregateAllMethod=AVG) while GraphQL and MCP serve
	// it — found by the w5/m90 t008 live walkthrough driving the real
	// composed server (bare-mux tests never see the gate, the same shape as
	// the w6/m96 blueprint ownerId miss above).
	"get-cpu":           {"percentage": {}, "aggregateAllMethod": {}},
	"get-memory":        {"percentage": {}, "aggregateAllMethod": {}, "aggregationMethod": {}},
	"get-cpu-target":    {"percentage": {}, "aggregateAllMethod": {}, "aggregationMethod": {}},
	"get-memory-target": {"percentage": {}, "aggregateAllMethod": {}, "aggregationMethod": {}},
	"get-cpu-limit":     {"aggregationMethod": {}},
	"get-memory-limit":  {"aggregationMethod": {}},
	// Render's live instance-count, http-requests and http-latency take
	// `instance`, which their document does not declare, to refuse it as
	// cpu-target and memory-target do: `invalid filter for query name` (read
	// 2026-12-23, w6/351; metrics.instanceRefusal).
	"get-instance-count": {"percentage": {}, "aggregateAllMethod": {}, "instance": {}, "aggregationMethod": {}},
	// Render's live http-requests and http-latency take `statusCode`, which
	// its document does not declare: one integer, the requests answered with
	// it (read 2026-12-22, w6/342; metrics.parseRESTStatusCode). Render's
	// http-latency also takes `aggregateBy`, a breakdown by host or status
	// code as http-requests declares it (read 2026-12-23, w6/351).
	"get-http-requests": {"percentage": {}, "aggregateAllMethod": {}, "statusCode": {}, "instance": {}, "aggregationMethod": {}},
	"get-http-latency":  {"percentage": {}, "aggregateAllMethod": {}, "statusCode": {}, "instance": {}, "aggregateBy": {}, "aggregationMethod": {}},
	// Render's live bandwidth, bandwidth-sources and replication-lag take
	// `instance`, which their document does not declare, to refuse it as
	// instance-count does (read 2026-12-24, w6/358). Its bandwidth and
	// bandwidth-sources take `resolutionSeconds` as every other /metrics read
	// declares it, judged alike (judgeResolutionSeconds), and answer hours
	// whatever it says (read 2026-12-24, w6/388).
	"get-bandwidth":         {"percentage": {}, "aggregateAllMethod": {}, "instance": {}, "aggregationMethod": {}, "resolutionSeconds": {}},
	"get-bandwidth-sources": {"instance": {}, "aggregationMethod": {}, "resolutionSeconds": {}},
	"get-replication-lag":   {"service": {}, "instance": {}, "aggregationMethod": {}},
	// Render's live filters/application takes `instance`, which its document
	// does not declare, and lists only the instances it names (read
	// 2026-12-22, w6/336).
	"list-application-filter-values": {"instance": {}},
	// Render's seven live Postgres gauge reads take the scope every other
	// /metrics read declares, which their document does not (read 2026-12-23,
	// w6/348): a project's or environment's Postgres, `service` as an alias of
	// `resource`, and a region beside a project or environment. They take
	// `instance` to refuse it (read 2026-12-24, w6/358), and
	// `aggregationMethod` (w6/m1168).
	"get-postgres-load":                            postgresGaugeQuery,
	"get-postgres-database-size":                   postgresGaugeQuery,
	"get-postgres-replication-slot-active":         postgresGaugeQuery,
	"get-postgres-replication-slot-lag":            postgresGaugeQuery,
	"get-postgres-replication-slot-retained-wal":   postgresGaugeQuery,
	"get-postgres-transaction-id-exhaustion":       postgresGaugeQuery,
	"get-postgres-transaction-id-exhaustion-limit": postgresGaugeQuery,

	// The audit-log lists answer only Render's events, the closed enum its
	// SDKs read, unless includeBexEvents=true asks for bex's own rows beside
	// them (w22/m903); the dashboard's CSV exports send it.
	"list-owner-audit-logs":        {"includeBexEvents": {}},
	"list-organization-audit-logs": {"includeBexEvents": {}},
	// The service-events list does the same for its `type` (w22/m984), and
	// with the flag its `type` filter may name bex's types too
	// (judgeEventTypes).
	"list-events": {"includeBexEvents": {}},
}

// postgresGaugeQuery is what Render's live Postgres gauge reads take beyond
// `resource` (renderQueryExtensions).
var postgresGaugeQuery = map[string]struct{}{"project": {}, "environment": {}, "service": {}, "region": {}, "instance": {}, "aggregationMethod": {}}

// renderListFilters are, per list, the filters the gate leaves out of the
// validation clone, whose enum, boolean or pattern would answer `<name> must
// be one of …` or `invalid query parameter "<name>"` where Render answers in
// its own words and place, or takes any value (read live 2026-12-24, w6/385,
// 2026-12-25, w6/401 and w6/422, and 2026-12-27, w6/m1173):
//   - list-services drops a type it does not know (resourcemeta.ServiceListTypeFilter);
//   - list-postgres refuses an includeReplicas it cannot convert with an
//     undeclared parameter (judgeIncludeReplicas), a suspended value it does
//     not take after the limit and the cursor (resourcemeta.PostgresListSuspended),
//     and a region in the handler, after the workspace;
//   - the Key Value lists answer a region in the handler, after all of those
//     (resourcemeta.DatastoreListRegionError);
//   - list-deploys and list-job refuse a status after the service, an
//     undeclared parameter, a cursor, a time filter and a limit, and before a
//     zero limit's rows, in the handler (deploys.FilterOf, jobs.FilterFromStrings);
//   - list-events refuses a type first of all (judgeEventTypes);
//   - list-resource-log-streams refuses a setting after an undeclared
//     parameter, a cursor and a limit, and before the owners, in the handler;
//   - list-disks takes any diskId and lists no disk for one it does not hold;
//   - list-routes drops the filter for a type outside its two, and
//     list-registry-credentials lists none for a type it does not hold.
//
// A filter the gate refuses first in Render's words (earlyListFilterError) is
// not here: what it passes on, the document takes.
//
// Each such filter splits at commas as Render's does, an encoded `%2C` too
// (core.ListedValues, w6/414), which the document's decoder would not.
var renderListFilters = map[string][]string{
	"list-services":             {"type"},
	"list-postgres":             {"region", "suspended", "includeReplicas"},
	"list-key-value":            {"region"},
	"list-deploys":              {"status"},
	"list-job":                  {"status"},
	"list-events":               {"type"},
	"list-resource-log-streams": {"setting"},
	"list-disks":                {"diskId"},
	"list-routes":               {"type"},
	"list-registry-credentials": {"type"},
}

// earlyListFilterError is Render's refusal of a list filter it judges once an
// undeclared parameter and a time filter that does not parse have answered,
// and before a limit, a cursor and every other filter: a region, env or
// suspended value outside Render's on the service list, in the order the query
// names them (read live 2026-12-25, w6/401), and a domainType or
// verificationStatus on a custom domain list and an includePreviews on the
// build source list (read live 2026-12-27, w6/m1173).
func earlyListFilterError(operationID string, r *http.Request) error {
	switch operationID {
	case "list-services":
		return resourcemeta.ServiceListFilterError(r.URL.RawQuery)
	case "list-custom-domains":
		return resourcemeta.CustomDomainListFilterError(r.URL.Query())
	case "list-build-sources":
		return resourcemeta.BuildSourceListPreviewsError(core.ListedValues(r.URL.Query(), "includePreviews"))
	}
	return nil
}

// admitListFilters drops a list's renderListFilters from the validation clone.
func admitListFilters(operationID string, validationRequest *http.Request) {
	if names := renderListFilters[operationID]; names != nil {
		validationRequest.URL.RawQuery = withoutQueryNames(validationRequest.URL.RawQuery, names)
	}
}

// listTimesOf is how a Render list reads its time filters (core.ListTimes):
// with the decoder its answer to an undeclared parameter names (read live
// 2026-12-25, w6/417, and 2026-12-27 for the three log reads, w6/m1173). It is
// 0 for a read that declares none, one whose answer is not one of the two, and
// the /metrics reads, whose times the gate judges elsewhere
// (judgeMetricWindow).
func (c *renderOpenAPIContract) listTimesOf(operationID string, route *routers.Route) core.ListTimes {
	if strings.HasPrefix(route.Path, "/metrics/") || len(renderTimeFilterNames(route)) == 0 {
		return 0
	}
	switch c.undeclaredQuery[route.Operation] {
	case undeclaredQueryFilterField:
		return core.FilterFieldTimes
	case undeclaredQuerySchemaPath:
		return core.SchemaDecodedTimes
	}
	return 0
}

// renderSchemaDecodeRefusals counts the refusals of a schema-decoded list's
// pass other than its undeclared parameters, which Render's decoder answers
// in one sentence that names one and counts the others, `(and N other
// errors)`: a time filter that does not parse (w6/417) and Postgres'
// includeReplicas (w6/401). Render names whichever its map of them yields
// first; bex names an undeclared parameter first, then includeReplicas, then
// the time filters.
func (c *renderOpenAPIContract) renderSchemaDecodeRefusals(operationID string, route *routers.Route, rawQuery string) int {
	n := 0
	if c.listTimesOf(operationID, route) == core.SchemaDecodedTimes {
		n = len(renderUnparsedTimes(route, rawQuery))
	}
	if operationID == "list-postgres" {
		query, _ := url.ParseQuery(rawQuery)
		if _, err := postgres.ParseIncludeReplicas(query); err != nil {
			n++
		}
	}
	return n
}

// judgeIncludeReplicas is list-postgres' refusal of an includeReplicas it
// cannot convert, beside no undeclared parameter: Render's sentence
// (postgres.IncludeReplicasRefusal), counting a time filter that does not
// parse as another error, before the cursor and the limit (w6/401).
func judgeIncludeReplicas(operationID string, route *routers.Route, r *http.Request) error {
	if operationID != "list-postgres" {
		return nil
	}
	if _, err := postgres.ParseIncludeReplicas(r.URL.Query()); err != nil {
		return core.BadRequestSentence(postgres.IncludeReplicasRefusal + core.SchemaOtherErrors(len(renderUnparsedTimes(route, r.URL.RawQuery))))
	}
	return nil
}

// judgeListTimeFilters answers a Render list's time filters as its handler's
// decoder reads them (core.ListTimes, read live 2026-12-25, w6/417), where
// the document's date-time format answered core.TimeRefusalSentence: after an
// undeclared parameter and Postgres' includeReplicas, and before every other
// parameter, the limit and the cursor included, and the path's id. The filter
// parser judges each in the order the query names it; the schema decoder
// names the first that does not parse and counts the others, and the handler
// is handed the one value it reads of each. What is left for the document to
// validate are RFC 3339 times.
func (c *renderOpenAPIContract) judgeListTimeFilters(operationID string, route *routers.Route, r, validationRequest *http.Request) (*http.Request, error) {
	times := c.listTimesOf(operationID, route)
	if times == 0 {
		return r, nil
	}
	names := renderTimeFilterNames(route)
	query := r.URL.Query()
	if times == core.FilterFieldTimes {
		for _, name := range core.NamesInQueryOrder(r.URL.RawQuery, names) {
			value, _, err := core.FilterSingleValue(query, name)
			if err != nil {
				return r, err
			}
			if _, err := time.Parse(core.FilterTimeLayout, value); err != nil {
				return r, times.Refusal(name, value, 0)
			}
		}
		return r, nil
	}
	if unparsed := renderUnparsedTimes(route, r.URL.RawQuery); len(unparsed) > 0 {
		return r, times.Refusal(unparsed[0], core.LastListedPiece(query[unparsed[0]]), len(unparsed)-1)
	}
	for _, name := range names {
		if sent := query[name]; len(sent) > 0 {
			r = withReadValue(r, validationRequest, name, sent, core.LastListedPiece(sent))
		}
	}
	return r, nil
}

// admitAggregationMethod leaves cpu's aggregationMethod to its handler, as
// every other /metrics read's is (renderQueryExtensions): the document's enum
// would answer `aggregationMethod must be one of AVG|MAX|MIN` before the
// scope, where Render's read takes NONE too, refuses another value after the
// scope, the region and the instance in a sentence of its own, and more than
// one once the window parses (read live 2026-12-24, w6/m1168;
// metrics.restAggregations).
func admitAggregationMethod(operationID string, validationRequest *http.Request) {
	if operationID == "get-cpu" {
		validationRequest.URL.RawQuery = withoutQueryNames(validationRequest.URL.RawQuery, []string{"aggregationMethod"})
	}
}

// judgeStatusCodeFirst refuses the statusCode of http-requests, http-latency
// and filters/http as Render's live reads do, before the scope
// (metrics.CheckRESTStatusCode). Beside another parameter Render refuses, one
// the document does not declare or a startTime that does not parse, it names
// either, at random (read 2026-12-31, w6/539), and bex the statusCode.
func judgeStatusCodeFirst(operationID string, r *http.Request) error {
	switch operationID {
	case "get-http-requests", "get-http-latency", "list-http-filter-values":
		return metrics.CheckRESTStatusCode(r.URL.Query())
	}
	return nil
}

// judgeEventTypes refuses list-events' `type` as Render's live list does:
// first of all, before an undeclared parameter, a service it cannot find, a
// cursor, a limit and a time filter (read live 2026-12-25, w6/422), with
// `event type is invalid: <v>` (events.RefuseEventType) for the first piece
// it does not know, split at commas, a blank or padded piece included.
// includeBexEvents=true admits bex's own types too (w22/m984); a flag that
// does not parse admits Render's alone and is refused in its own turn. The
// gate leaves `type` out of the validation clone (renderListFilters).
func judgeEventTypes(operationID string, r *http.Request) error {
	if operationID != "list-events" || r.URL.RawQuery == "" {
		return nil
	}
	query := r.URL.Query()
	known := events.RenderEventType
	if includeBex, err := core.IncludeBexEvents(query); err == nil && includeBex {
		known = events.KnownEventType
	}
	for _, eventType := range core.ListedValues(query, "type") {
		if !known(eventType) {
			return events.RefuseEventType(eventType)
		}
	}
	return nil
}

// judgeMetricWindow answers a /metrics read's startTime and endTime as
// Render's live reads do, all 26 that take a window alike (read 2026-12-25,
// w6/407; metrics.CheckRESTWindow): one RFC 3339 time each, refused in
// Render's sentences when one comes twice or does not parse, a blank one
// included, where the document's date-time format answered
// core.TimeRefusalSentence. The gate writes its refusal before the document
// is validated: after a statusCode and an undeclared parameter, and before a
// quantile or step that does not parse, an aggregateBy and everything the
// read judges itself. Render judges these in about the order the query names
// them, so bex keeps one of its orders. It leaves both out of the validation
// clone. The handler reads the original request.
func judgeMetricWindow(route *routers.Route, validationRequest *http.Request) error {
	if !strings.HasPrefix(route.Path, "/metrics/") {
		return nil
	}
	query := validationRequest.URL.Query()
	if !query.Has("startTime") && !query.Has("endTime") {
		return nil
	}
	validationRequest.URL.RawQuery = withoutQueryNames(validationRequest.URL.RawQuery, []string{"startTime", "endTime"})
	return metrics.CheckRESTWindow(query)
}

// judgeQuantile refuses http-latency's quantile that does not parse in
// Render's sentence (read live 2026-12-22, w6/342;
// metrics.CheckRESTQuantilesParse), after the window and before the document
// is validated, where an aggregateBy gives way to it (judgeAggregateBy). The
// document's number would refuse Inf, -Inf and infinity, which Render refuses
// as out of range, and 0x1p-1, which it reads (w6/407), so it leaves quantile
// out of the validation clone, and the read judges the range. The handler
// reads the original request.
func judgeQuantile(operationID string, validationRequest *http.Request) error {
	if operationID != "get-http-latency" {
		return nil
	}
	query := validationRequest.URL.Query()
	if !query.Has("quantile") {
		return nil
	}
	validationRequest.URL.RawQuery = withoutQueryNames(validationRequest.URL.RawQuery, []string{"quantile"})
	return metrics.CheckRESTQuantilesParse(query)
}

// judgeAggregateBy refuses http-requests' and http-latency's aggregateBy as
// Render's live reads do (read 2026-12-24, w6/358, w6/388;
// metrics.CheckRESTGroupBy): each value, repeated or comma-separated, judged
// after a window (judgeMetricWindow) or resolutionSeconds that does not parse
// and http-latency's quantile, and before resolutionSeconds under 30
// (judgeResolutionSeconds). It leaves aggregateBy out of the validation
// clone, whose one-value enum on http-requests would refuse a breakdown by
// status code and host. The handler reads the original request.
func judgeAggregateBy(operationID string, validationRequest *http.Request) error {
	if operationID != "get-http-requests" && operationID != "get-http-latency" {
		return nil
	}
	query := validationRequest.URL.Query()
	if !query.Has("aggregateBy") {
		return nil
	}
	refusal := metrics.CheckRESTGroupBy(query)
	query.Del("aggregateBy")
	validationRequest.URL.RawQuery = query.Encode()
	if refusal == nil || !metrics.RESTResolutionParses(query) || metrics.CheckRESTQuantiles(query) != nil {
		return nil
	}
	return refusal
}

// judgeResolutionSeconds answers a /metrics read's resolutionSeconds as
// Render's live reads do (read 2026-12-24, w6/388;
// metrics.CheckRESTResolution): one base-10 integer of at least 30, refused
// in Render's sentences when it comes twice, does not parse or is under 30,
// where the document's `minimum: 30` answered `invalid query parameter
// "resolutionSeconds"` and took 60.0. It leaves resolutionSeconds out of the
// validation clone, and the gate writes its refusal once the document passes:
// after an undeclared parameter, a window or quantile that does not parse and
// an aggregateBy, and before everything the read judges itself (the scope,
// the region, the resources' 404, the instance, the aggregationMethod, a
// quantile out of range and the window's order). The handler reads the
// original request.
func judgeResolutionSeconds(route *routers.Route, validationRequest *http.Request) error {
	query := validationRequest.URL.Query()
	if !strings.HasPrefix(route.Path, "/metrics/") || !query.Has("resolutionSeconds") {
		return nil
	}
	refusal := metrics.CheckRESTResolution(query)
	query.Del("resolutionSeconds")
	validationRequest.URL.RawQuery = query.Encode()
	return refusal
}

// judgeLogLabel refuses list-logs-values' label as Render's live read does
// (read 2026-12-23, w6/348; logs.CheckRESTLabel): after a startTime, endTime
// or limit that does not convert, which the gate refuses, and before every
// other parameter. The gate itself does not judge it, since Render reads the
// last of several labels and takes some its document's enum does not list:
// the label is optional there (renderOptionalParameterCompatibility) and left
// out of the validation clone. The handler reads the original request.
func judgeLogLabel(operationID string, validationRequest *http.Request) error {
	if operationID != "list-logs-values" {
		return nil
	}
	query := validationRequest.URL.Query()
	refusal := logs.CheckRESTLabel(query)
	query.Del("label")
	validationRequest.URL.RawQuery = query.Encode()
	if refusal == nil || !logQueryConverts(operationID, query) {
		return nil
	}
	return refusal
}

// admitLogReadValues leaves to a log read's handler a zero limit, which the
// document refuses and Render's three log reads judge after the scope (read
// live 2026-12-24, w6/369): /logs and /logs/values refuse it once the
// project, environment and resources they cannot find have answered, and
// before a region none of the scope's resources are in, and the tail takes
// one. The gate still refuses a negative or too large limit, which does not
// convert (w6/361). A blank filter value is the document's to admit
// (renderEmptyQueryCompatibility).
func admitLogReadValues(operationID string, r, validationRequest *http.Request) *http.Request {
	if !renderLogReads[operationID] {
		return r
	}
	if limits := r.URL.Query()["limit"]; len(limits) > 0 {
		if n, err := strconv.ParseInt(limits[0], 10, 64); err == nil && n == 0 {
			if operationID == "subscribe-logs" {
				r = withoutQuery(r, validationRequest, []string{"limit"})
			} else {
				validationRequest.URL.RawQuery = withoutQueryNames(validationRequest.URL.RawQuery, []string{"limit"})
			}
		}
	}
	return r
}

// judgeLogOwner refuses a log read that names no workspace, or a blank one,
// as Render's live reads do: `ownerId is required` (read 2026-12-23,
// w6/354). Render judges it after an undeclared parameter, a startTime,
// endTime or limit that does not convert and list-logs-values' label, and
// before a direction, a limit out of range, an instance and the scope. The
// gate writes it before the document is validated when the query converts,
// and once the document passes otherwise.
func judgeLogOwner(operationID string, validationRequest *http.Request) error {
	if renderLogReads[operationID] && validationRequest.URL.Query().Get("ownerId") == "" {
		return ownerRequiredError()
	}
	return nil
}

// renderLogReads are Render's three log reads.
var renderLogReads = map[string]bool{"list-logs": true, "list-logs-values": true, "subscribe-logs": true}

// ownerRequiredError is Render's refusal of a request that names no
// workspace, on a create's body (w8/355) and a log read's query (w6/354).
func ownerRequiredError() error {
	return core.NewBadRequestError("OWNER_REQUIRED", "ownerId is required", map[string]any{"field": "ownerId"})
}

// mistypedBodyField reports whether err refuses a body field for its JSON
// type: a value of the wrong type, or an object of branches (serviceDetails)
// sent as anything but an object, which the schema refuses as matching none
// of them.
func mistypedBodyField(err error, constraint string) bool {
	if constraint == "type" {
		return true
	}
	var schemaError *openapi3.SchemaError
	if !errors.As(err, &schemaError) || schemaError.Schema == nil || len(schemaError.Schema.AnyOf) == 0 {
		return false
	}
	_, object := schemaError.Value.(map[string]any)
	return !object
}

// createOwnerRequired is a create's refusal of a body that names no
// workspace, or a blank one, in the words of Render's create where it has its
// own (read live 2026-12-25, w6/m1169): the service create's 400 `ownerID is
// a required field` and the Postgres create's 404 `not found`, each before
// every field but a mistyped one.
func createOwnerRequired(operationID string) error {
	switch operationID {
	case "create-service":
		return resourcemeta.ServiceCreateOwnerRequired()
	case "create-postgres":
		return resourcemeta.DatastoreOwnerNotFound()
	}
	return ownerRequiredError()
}

// logQueryConverts reports whether a log read's limit converts as Render
// decodes it before it judges the workspace and the label, an integer from 0
// to the read's maximum: a negative or too large one is refused before them,
// and a zero after them (w6/361). The gate has answered the read's times by
// then (judgeListTimeFilters).
func logQueryConverts(operationID string, query url.Values) bool {
	if query.Has("limit") {
		n, err := strconv.ParseInt(query.Get("limit"), 10, 64)
		if err != nil || n < 0 || n > renderLimitMaximum(operationID) {
			return false
		}
	}
	return true
}

// These are deliberate bex body extensions on Render-shaped operations. The
// runtime contract is widened before validation so fields the handler already
// supports are not rejected as unknown by the pinned upstream schema.
var renderBodyPropertyExtensions = map[string]map[string]*openapi3.SchemaRef{
	"create-key-value": {"public": {Value: openapi3.NewBoolSchema()}},
	"create-postgres":  {"public": {Value: openapi3.NewBoolSchema()}},
	"create-registry-credential": {
		"host":      {Value: openapi3.NewStringSchema()},
		"expiresAt": {Value: openapi3.NewStringSchema()},
	},
	"update-registry-credential": {"expiresAt": {Value: openapi3.NewStringSchema()}},
}

// renderNullableBodyOperations take a JSON null body as the empty list. Render's
// Terraform provider clears a service's environment variables or secret files
// with a null replace-all PUT, and Render's recordings answer each 200 []
// (w9/109). The handlers already decode null as a nil list. The body schema is
// replaced by a nullable copy: create-service's envVars and the build-source
// PUT share it by $ref and keep their own contracts.
var renderNullableBodyOperations = []string{"update-env-vars-for-service", "update-secret-files-for-service"}

// renderRequestBodyExtensions declares an optional JSON body on an operation
// whose pinned Render schema declares none, for a client that still sends one.
// Render's 2026-11-13 contract (round 7, w3/m367) dropped connect-sandbox-run's
// {"command"} body, but the pinned CLI v2.36 still posts it (`sandboxes exec`,
// pkg/sandbox/repo.go connect), and bex then binds the connect token to that
// command; a mint without one takes the redeem's command (w3/065). Drop the
// entry when the CLI pin stops sending it.
var renderRequestBodyExtensions = map[string]func() *openapi3.Schema{
	// Open, as the round-6 pin's body was, with the handler's ownerId (query
	// or body) beside the command.
	"connect-sandbox-run": func() *openapi3.Schema {
		return openapi3.NewObjectSchema().
			WithProperty("command", openapi3.NewStringSchema()).
			WithProperty("ownerId", openapi3.NewStringSchema())
	},
}

// legacyRedisOperations maps each of Render's deprecated /redis operations to
// its Key Value twin (w3/m274). bex serves both spellings from the same
// handlers, so every per-operation concession above applies to the pair
// through compatOperationID rather than a second, drift-prone set of entries.
var legacyRedisOperations = map[string]string{
	"list-redis":                     "list-key-value",
	"create-redis":                   "create-key-value",
	"retrieve-redis":                 "retrieve-key-value",
	"update-redis":                   "update-key-value",
	"delete-redis":                   "delete-key-value",
	"retrieve-redis-connection-info": "retrieve-key-value-connection-info",
	"suspend-redis":                  "suspend-key-value",
	"resume-redis":                   "resume-key-value",
}

// compatOperationID is the operation id the compatibility tables are keyed
// by: the Key Value twin for a legacy /redis operation, else the id itself.
func compatOperationID(operationID string) string {
	if twin, ok := legacyRedisOperations[operationID]; ok {
		return twin
	}
	return operationID
}

func loadRenderOpenAPIContract() (*renderOpenAPIContract, error) {
	return loadRenderOpenAPIContractData(renderOpenAPISource, renderOpenAPISHA256)
}

// verifyPinnedArtifact checks an embedded upstream pin against its recorded
// digest. Shared by the REST spec and the MCP tool surface so both fail the same
// way on a hand-edit; `fix` names the refresh path for whoever tripped it.
func verifyPinnedArtifact(what string, data []byte, expectedSHA256, fix string) error {
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if digest == expectedSHA256 {
		return nil
	}
	if fix != "" {
		return fmt.Errorf("%s integrity mismatch: got %s, want %s (%s)", what, digest, expectedSHA256, fix)
	}
	return fmt.Errorf("%s integrity mismatch: got %s, want %s", what, digest, expectedSHA256)
}

func loadRenderOpenAPIContractData(data []byte, expectedSHA256 string) (*renderOpenAPIContract, error) {
	if err := verifyPinnedArtifact("Render OpenAPI", data, expectedSHA256, ""); err != nil {
		return nil, err
	}

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc, err := loader.LoadFromData(data)
	if err != nil {
		return nil, fmt.Errorf("load embedded Render OpenAPI: %w", err)
	}
	// The upstream server includes both the Render hostname and /v1. bex accepts
	// its own hostnames, so the request wrapper removes /v1 on a cloned URL and
	// routes against the document paths without a server constraint.
	doc.Servers = nil
	applyRenderCompatibility(doc)

	router, err := legacy.NewRouter(doc, openapi3.AllowExtraSiblingFields("description", "default"))
	if err != nil {
		return nil, fmt.Errorf("validate embedded Render OpenAPI: %w", err)
	}
	errorCodes, err := renderErrorCodes(doc)
	if err != nil {
		return nil, err
	}
	return &renderOpenAPIContract{
		document:          doc,
		router:            router,
		allowedQuery:      buildAllowedQueryNames(doc),
		explodeFalseQuery: buildExplodeFalseQueryNames(doc),
		undeclaredQuery:   buildUndeclaredQueryAnswers(doc),
		errorCodes:        errorCodes,
	}, nil
}

// renderErrorCodes reads the spec's errorCode vocabulary, so a re-pin carries
// Render's new codes with it. A pin without one fails to load rather than
// strip every code.
func renderErrorCodes(doc *openapi3.T) (map[string]bool, error) {
	schema := doc.Components.Schemas["errorCode"]
	if schema == nil || schema.Value == nil || len(schema.Value.Enum) == 0 {
		return nil, errors.New("embedded Render OpenAPI has no errorCode vocabulary")
	}
	codes := make(map[string]bool, len(schema.Value.Enum))
	for _, value := range schema.Value.Enum {
		code, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("embedded Render OpenAPI errorCode value %v is not a string", value)
		}
		codes[code] = true
	}
	return codes, nil
}

// buildAllowedQueryNames resolves every operation's accepted query names — its
// own parameters, its path item's, and any deliberate bex extension — once at
// load time. The inputs are immutable after the one-shot contract load, and
// hasUnknownRenderQuery runs on every request to the Render-compatible surface.
func buildAllowedQueryNames(doc *openapi3.T) map[*openapi3.Operation]map[string]struct{} {
	index := map[*openapi3.Operation]map[string]struct{}{}
	for _, item := range doc.Paths.Map() {
		for _, operation := range item.Operations() {
			allowed := map[string]struct{}{}
			for _, parameters := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
				for _, ref := range parameters {
					if ref != nil && ref.Value != nil && ref.Value.In == openapi3.ParameterInQuery {
						allowed[ref.Value.Name] = struct{}{}
					}
				}
			}
			maps.Copy(allowed, renderQueryExtensions[compatOperationID(operation.OperationID)])
			index[operation] = allowed
		}
	}
	return index
}

// buildUndeclaredQueryAnswers resolves every operation's undeclaredQueryAnswerFor.
func buildUndeclaredQueryAnswers(doc *openapi3.T) map[*openapi3.Operation]undeclaredQueryAnswer {
	index := map[*openapi3.Operation]undeclaredQueryAnswer{}
	for path, item := range doc.Paths.Map() {
		for method, operation := range item.Operations() {
			index[operation] = undeclaredQueryAnswerFor(path, method, item, operation)
		}
	}
	return index
}

// isExplodeFalseArray reports whether p is a form-style explode=false array
// query parameter.
func isExplodeFalseArray(p *openapi3.Parameter) bool {
	if p == nil || p.Schema == nil || p.Schema.Value == nil {
		return false
	}
	if p.Style != "" && p.Style != openapi3.SerializationForm {
		return false
	}
	if p.Schema.Value.Type == nil || !p.Schema.Value.Type.Is(openapi3.TypeArray) {
		return false
	}
	return p.Explode != nil && !*p.Explode
}

// buildExplodeFalseQueryNames resolves every operation's form/explode=false
// array query parameters once at load time, after applyRenderCompatibility
// has rewritten comma-list compatibility parameters such as list-events' `type`.
func buildExplodeFalseQueryNames(doc *openapi3.T) map[*openapi3.Operation][]string {
	index := map[*openapi3.Operation][]string{}
	for _, item := range doc.Paths.Map() {
		for _, operation := range item.Operations() {
			byName := map[string]*openapi3.Parameter{}
			for _, parameters := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
				for _, ref := range parameters {
					if ref != nil && ref.Value != nil && ref.Value.In == openapi3.ParameterInQuery {
						byName[ref.Value.Name] = ref.Value
					}
				}
			}
			var names []string
			for name, param := range byName {
				if isExplodeFalseArray(param) {
					names = append(names, name)
				}
			}
			if len(names) > 0 {
				slices.Sort(names)
				index[operation] = names
			}
		}
	}
	return index
}

// joinExplodeFalseQuery combines repeated keys for every precomputed
// form/explode=false array query parameter on the validation clone. kin's
// explode=false decoder validates only the first repeated value, so without
// this repeated keys like ?region=frankfurt&region=BOGUS bypass enum checks.
// The original request passed to the handler is untouched.
func (c *renderOpenAPIContract) joinExplodeFalseQuery(route *routers.Route, validationRequest *http.Request) {
	names := c.explodeFalseQuery[route.Operation]
	if len(names) == 0 || validationRequest.URL.RawQuery == "" {
		return
	}
	query := validationRequest.URL.Query()
	changed := false
	for _, name := range names {
		if values := query[name]; len(values) > 1 {
			query.Set(name, strings.Join(values, ","))
			changed = true
		}
	}
	if changed {
		validationRequest.URL.RawQuery = query.Encode()
	}
}

// dropQueryParameters removes each named query parameter from an operation and
// its path item, so the strict query gate refuses it as undeclared. The slices
// are cloned first: their refs are components other operations share.
func dropQueryParameters(item *openapi3.PathItem, operation *openapi3.Operation, names []string) {
	if len(names) == 0 {
		return
	}
	named := func(p *openapi3.ParameterRef) bool {
		return p != nil && p.Value != nil && p.Value.In == openapi3.ParameterInQuery && slices.Contains(names, p.Value.Name)
	}
	item.Parameters = slices.DeleteFunc(slices.Clone(item.Parameters), named)
	operation.Parameters = slices.DeleteFunc(slices.Clone(operation.Parameters), named)
}

func applyRenderCompatibility(doc *openapi3.T) {
	for _, item := range doc.Paths.Map() {
		for _, operation := range item.Operations() {
			operationID := compatOperationID(operation.OperationID)
			dropQueryParameters(item, operation, renderLiveQueryRefusals[operationID])
			optional := renderOptionalParameterCompatibility[operationID]
			patterns := renderPathParameterPatternCompatibility[operationID]
			commaLists := renderCommaListQueryCompatibility[operationID]
			open := renderOpenQueryCompatibility[operationID]
			empty := renderEmptyQueryCompatibility[operationID]
			maxima := renderQueryMaximumCompatibility[operationID]
			zero := renderZeroLimits[operationID]
			for _, parameters := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
				for i, ref := range parameters {
					if ref == nil || ref.Value == nil {
						continue
					}
					// Each rewrite below takes a fresh ref, not an edit through
					// the shared one: the pinned parameter is a component other
					// operations reuse.
					if ref.Value.In == openapi3.ParameterInQuery && slices.Contains(commaLists, ref.Value.Name) {
						ref = &openapi3.ParameterRef{Value: commaListParameter(ref.Value)}
						parameters[i] = ref
					}
					if ref.Value.In == openapi3.ParameterInQuery && slices.Contains(open, ref.Value.Name) {
						ref = &openapi3.ParameterRef{Value: withParameterSchema(ref.Value, func(s *openapi3.Schema) { s.Enum = nil })}
						parameters[i] = ref
					}
					if ref.Value.In == openapi3.ParameterInQuery && slices.Contains(empty, ref.Value.Name) {
						taken := *ref.Value
						taken.AllowEmptyValue = true
						ref = &openapi3.ParameterRef{Value: &taken}
						parameters[i] = ref
					}
					if maximum, ok := maxima[ref.Value.Name]; ok && ref.Value.In == openapi3.ParameterInQuery {
						ref = &openapi3.ParameterRef{Value: withParameterSchema(ref.Value, func(s *openapi3.Schema) { s.Max = &maximum })}
						parameters[i] = ref
					}
					if zero.taken() && ref.Value.Name == "limit" && ref.Value.In == openapi3.ParameterInQuery {
						// A list that takes a zero limit (renderZeroLimits).
						ref = &openapi3.ParameterRef{Value: withParameterSchema(ref.Value, func(s *openapi3.Schema) { s.Min = new(0.0) })}
						parameters[i] = ref
					}
					if slices.Contains(optional, ref.Value.Name) {
						ref.Value.Required = false
					}
					if pattern, ok := patterns[ref.Value.Name]; ok && ref.Value.Schema != nil && ref.Value.Schema.Value != nil {
						ref.Value.Schema.Value.Pattern = pattern
					}
				}
			}

			for _, name := range renderAnyIDReads[operationID] {
				anyIDParameter(item, operation, name)
			}

			remove := renderRequiredCompatibility[operationID]
			if body, ok := renderRequestBodyExtensions[operationID]; ok && (operation.RequestBody == nil || operation.RequestBody.Value == nil) {
				operation.RequestBody = &openapi3.RequestBodyRef{Value: openapi3.NewRequestBody().WithJSONSchema(body())}
			}
			if operation.RequestBody == nil || operation.RequestBody.Value == nil {
				continue
			}
			if operation.OperationID == "validate-blueprint" {
				// The existing bex JSON adapter complements Render's multipart
				// upload; keep both behind schema validation and the body cap.
				schema := openapi3.NewObjectSchema()
				schema.Required = []string{"bexYaml"}
				schema.Properties = openapi3.Schemas{
					"bexYaml":     {Value: openapi3.NewStringSchema()},
					"ownerId":     {Value: openapi3.NewStringSchema()},
					"blueprintId": {Value: openapi3.NewStringSchema()},
				}
				allowUnknown := false
				schema.AdditionalProperties.Has = &allowUnknown
				operation.RequestBody.Value.Content["application/json"] = &openapi3.MediaType{Schema: &openapi3.SchemaRef{Value: schema}}
			}
			media := operation.RequestBody.Value.Content.Get("application/json")
			if media == nil || media.Schema == nil || media.Schema.Value == nil {
				continue
			}
			if slices.Contains(renderNullableBodyOperations, operationID) {
				media.Schema = nullableCopy(media.Schema)
			}
			maps.Copy(media.Schema.Value.Properties, renderBodyPropertyExtensions[operationID])
			if len(remove) > 0 {
				media.Schema.Value.Required = slices.DeleteFunc(media.Schema.Value.Required, func(name string) bool {
					return slices.Contains(remove, name)
				})
			}
			requireNamedOwner(media.Schema.Value)
			applyRenderSchemaCompatibility(operationID, media.Schema.Value)
		}
	}
}

// anyIDParameter gives operation its own copy of the path item's path
// parameter name that takes any string (renderAnyIDReads): no pattern, and a
// port's integer type and range go too. The validator takes an operation's
// parameter over the path item's of the same name, and the path's other
// operations keep sharing the path item's.
func anyIDParameter(item *openapi3.PathItem, operation *openapi3.Operation, name string) {
	shared := item.Parameters.GetByInAndName(openapi3.ParameterInPath, name)
	if shared == nil {
		return
	}
	own := *shared
	own.Schema = &openapi3.SchemaRef{Value: openapi3.NewStringSchema()}
	operation.Parameters = append(slices.Clone(operation.Parameters), &openapi3.ParameterRef{Value: &own})
}

// requireNamedOwner refuses a blank `ownerId` wherever the body requires one.
// A generated Render client always serializes the field, so a caller that never
// set it sends "", which presence alone lets through to the caller's default
// workspace (w8/355). The property is re-declared on a copy: the pinned one may
// be a shared component.
func requireNamedOwner(body *openapi3.Schema) {
	owner := body.Properties["ownerId"]
	if !slices.Contains(body.Required, "ownerId") || owner == nil || owner.Value == nil {
		return
	}
	named := *owner.Value
	named.MinLength = 1
	body.Properties["ownerId"] = &openapi3.SchemaRef{Value: &named}
}

// commaListParameter re-declares a single-value query parameter as a
// comma-separated list of that value (style=form, explode=false). A one-branch
// anyOf wrapper is unwrapped so an enum failure still names the allowed values.
func commaListParameter(p *openapi3.Parameter) *openapi3.Parameter {
	item := p.Schema
	if item == nil || item.Value == nil {
		return p
	}
	if len(item.Value.AnyOf) == 1 {
		item = item.Value.AnyOf[0]
	}
	explode := false
	list := *p
	list.Style = openapi3.SerializationForm
	list.Explode = &explode
	list.Schema = openapi3.NewSchemaRef("", openapi3.NewArraySchema().WithItems(item.Value))
	return &list
}

// withParameterSchema re-declares a parameter with edit applied to its
// schema, on copies of the parameter and its schema: the pinned parameter is
// a component other operations share.
func withParameterSchema(p *openapi3.Parameter, edit func(*openapi3.Schema)) *openapi3.Parameter {
	if p.Schema == nil || p.Schema.Value == nil {
		return p
	}
	schema := *p.Schema.Value
	edit(&schema)
	widened := *p
	widened.Schema = &openapi3.SchemaRef{Value: &schema}
	return &widened
}

func applyRenderSchemaCompatibility(operationID string, schema *openapi3.Schema) {
	if operationID == "update-postgres" {
		extendSchemaEnum(schema.Properties["plan"], tiers.Postgres.IDs())
	}
	// Render's creates judge these fields in their own order and words (read
	// live 2026-12-25, w6/400 and w6/m1169), and its service update judges
	// autoDeploy after the repo (read live 2026-12-29, w7/126), so the handlers judge them
	// (resourcemeta), where the document's enum would refuse them in
	// alphabetical turn and in its words.
	openEnums(schema, renderOpenEnums[operationID]...)
	if operationID == "update-key-value" {
		// Render's pinned keyValuePlan has no 3g, pro_max, pro_ultra or 50g.
		// GraphQL and MCP accept every tier, so REST does too, and the Service
		// refuses a paused one by name (w32/124). The Service also accepts
		// Render's Blueprint space spellings ("pro plus"), which CanonicalID
		// pins, so the gate passes those too, derived from the catalog rather
		// than listed, so a new multi-word tier cannot drift apart.
		extendSchemaEnum(schema.Properties["plan"], tiers.Valkey.IDs())
		extendSchemaEnum(schema.Properties["plan"], valkeySpacePlans())
		for _, name := range []string{"maxmemoryPolicy", "persistenceMode"} {
			if ref := schema.Properties[name]; ref != nil && ref.Value != nil {
				schema.Properties[name] = withHyphenatedEnum(ref)
			}
		}
	}
	if operationID == "create-webhook" || operationID == "update-webhook" {
		widenWebhookEventFilter(schema)
		// Render's Terraform provider sends a render_webhook with no
		// event_filter as "eventFilter": null on create (no omitempty), which
		// Render answers 201 with an all-events webhook (w9/m472 t002), and on
		// every update (a pointer to that nil list), which bex reads as the
		// same all-events subscription (w9/103).
		nullableProperties(schema, "eventFilter")
	}
	if operationID == "create-postgres" || operationID == "update-postgres" {
		// The provider sends a database with no read replicas as
		// "readReplicas": null on both writes, and Render accepts it as
		// omitted (w9/m472 t004).
		nullableProperties(schema, "readReplicas")
	}
	if operationID == "create-postgres" {
		// Render's create answers a null version as one left out, `version
		// is required`, in its turn (read live 2026-12-26, w6/424).
		nullableProperties(schema, "version")
	}
	if operationID == "create-sandbox-group" {
		// Render pinned environmentId as a non-null string in round 9 (w4/m596),
		// while w22/m412 accepted explicit null to match the response's nullable
		// environmentId; keep accepting null as omitted.
		nullableProperties(schema, "environmentId")
	}
	if operationID != "create-service" && operationID != "update-service" {
		return
	}
	nullableBuildFilterLists(schema)
	if operationID == "create-service" {
		// The provider sends a service with no environment variables or
		// secret files as null lists, and Render accepts them as omitted
		// (w9/m472 t004).
		nullableProperties(schema, "envVars", "secretFiles")
		// Render's create answers an env var with no key, and a secret file
		// with no name, as one with an empty one, in its turn (read live
		// 2026-12-27 and 2026-12-29, w6/437, w7/116).
		for list, key := range map[string]string{"envVars": "key", "secretFiles": "name"} {
			if ref := schema.Properties[list]; ref != nil && ref.Value != nil {
				schema.Properties[list] = withOptionalItemKey(ref.Value, key)
			}
		}
	}
	details := schema.Properties["serviceDetails"]
	if details == nil || details.Value == nil || len(details.Value.OneOf) == 0 {
		return
	}
	// Render's serviceDetails request branches overlap by design (for example a
	// plan-only PATCH matches web, private, worker, and cron details). kin's
	// literal oneOf evaluation rejects that valid common subset, so request
	// validation uses anyOf while all branch constraints remain active.
	details.Value.AnyOf = append(details.Value.AnyOf, details.Value.OneOf...)
	details.Value.OneOf = nil
	if operationID == "create-service" {
		// A static site with no routes is "serviceDetails.routes": null from
		// the provider, which Render accepts as omitted (w9/m472 t004).
		for i, branch := range details.Value.AnyOf {
			if branch != nil && branch.Value != nil && branch.Value.Properties["routes"] != nil {
				details.Value.AnyOf[i] = withNullableProperties(branch.Value, "routes")
			}
		}
	}
}

// nullableBuildFilterLists lets either buildFilter list be JSON null on the
// two service writes. The pinned Render CLI builds each list from its own
// repeatable flag and serializes an unused one as null (no omitempty), so an
// include-only or ignore-only filter failed the pinned schema, which requires
// two arrays (w8/m54). The domain already reads null as empty. The component
// is cloned because the service response shares it and must stay non-null.
func nullableBuildFilterLists(schema *openapi3.Schema) {
	if ref := schema.Properties["buildFilter"]; ref != nil && ref.Value != nil {
		schema.Properties["buildFilter"] = withNullableProperties(ref.Value, "paths", "ignoredPaths")
	}
}

// nullableProperties lets each named property of a request schema also be
// JSON null, which the domain reads as omitted. Each property schema is
// replaced by a nullable copy, never edited in place: a property is often a
// $ref to a component that other requests and responses share (envVars is
// PUT /env-vars' body, which the build-source PUT also uses), and those keep
// their own contracts.
func nullableProperties(schema *openapi3.Schema, names ...string) {
	for _, name := range names {
		ref := schema.Properties[name]
		if ref == nil || ref.Value == nil {
			continue
		}
		schema.Properties[name] = nullableCopy(ref)
	}
}

// nullableCopy is a copy of ref's schema that also accepts JSON null; the
// shared original is left as it is.
func nullableCopy(ref *openapi3.SchemaRef) *openapi3.SchemaRef {
	nullable := *ref.Value
	nullable.Nullable = true
	return &openapi3.SchemaRef{Value: &nullable}
}

// withNullableProperties is a copy of a shared object schema whose named
// properties also accept JSON null (nullableProperties on a clone).
func withNullableProperties(shared *openapi3.Schema, names ...string) *openapi3.SchemaRef {
	clone := *shared
	clone.Properties = maps.Clone(shared.Properties)
	nullableProperties(&clone, names...)
	return &openapi3.SchemaRef{Value: &clone}
}

// withOptionalItemKey is a copy of a list schema whose object items, of one
// shape or each one of several, may leave name out. The shared originals stay
// as they are, as in nullableProperties.
func withOptionalItemKey(shared *openapi3.Schema, name string) *openapi3.SchemaRef {
	list := *shared
	if shared.Items == nil || shared.Items.Value == nil {
		return &openapi3.SchemaRef{Value: &list}
	}
	optional := func(required []string) []string {
		return slices.DeleteFunc(slices.Clone(required), func(field string) bool { return field == name })
	}
	item := *shared.Items.Value
	item.Required = optional(item.Required)
	item.OneOf = slices.Clone(item.OneOf)
	for i, ref := range item.OneOf {
		if ref == nil || ref.Value == nil {
			continue
		}
		shape := *ref.Value
		shape.Required = optional(shape.Required)
		item.OneOf[i] = &openapi3.SchemaRef{Value: &shape}
	}
	list.Items = &openapi3.SchemaRef{Value: &item}
	return &openapi3.SchemaRef{Value: &list}
}

// widenWebhookEventFilter accepts every subscribable bex event type in the
// webhook writes' eventFilter. Render pins the list to its own event enum, so
// the bex extensions (agent session turn outcomes) were refused on REST with
// "invalid request body at /eventFilter/0" while GraphQL and MCP accepted them
// and GET /v1/webhooks/event-types advertised them. The domain still validates
// each value. The array and its items are cloned because the item component is
// the event type every events response shares.
func widenWebhookEventFilter(schema *openapi3.Schema) {
	ref := schema.Properties["eventFilter"]
	if ref == nil || ref.Value == nil || ref.Value.Items == nil || ref.Value.Items.Value == nil {
		return
	}
	item := *ref.Value.Items.Value
	item.Enum = slices.Clone(item.Enum)
	widened := &openapi3.SchemaRef{Value: &item}
	extendSchemaEnum(widened, webhooks.AcceptedEventTypes())
	list := *ref.Value
	list.Items = widened
	schema.Properties["eventFilter"] = &openapi3.SchemaRef{Value: &list}
}

// withHyphenatedEnum is ref's enum widened with each value's hyphenated
// spelling. Key Value's maxmemoryPolicy and persistenceMode are underscore on
// Render's wire and hyphenated in the CRD; the handler normalizes either, as
// GraphQL and MCP accept both, so REST must not refuse the hyphen alone
// (w8/139). The component is cloned because the Key Value response shares it.
func withHyphenatedEnum(ref *openapi3.SchemaRef) *openapi3.SchemaRef {
	var hyphenated []string
	for _, value := range ref.Value.Enum {
		if s, ok := value.(string); ok {
			hyphenated = append(hyphenated, strings.ReplaceAll(s, "_", "-"))
		}
	}
	return withExtendedEnum(ref, hyphenated)
}

// withExtendedEnum is ref's schema with values added to its enum, on a copy:
// the pinned component is shared, and its other users keep Render's list.
func withExtendedEnum(ref *openapi3.SchemaRef, values []string) *openapi3.SchemaRef {
	widened := *ref.Value
	widened.Enum = slices.Clone(ref.Value.Enum)
	clone := &openapi3.SchemaRef{Value: &widened}
	extendSchemaEnum(clone, values)
	return clone
}

// renderOpenEnums are the enum fields an operation's handler judges in
// Render's turn and words (applyRenderSchemaCompatibility).
var renderOpenEnums = map[string][]string{
	"create-service":   {"type", "autoDeploy"},
	"update-service":   {"autoDeploy"},
	"create-postgres":  {"region", "plan", "version"},
	"create-key-value": {"region", "plan", "maxmemoryPolicy", "persistenceMode"},
}

// openEnums takes the enum off each named property of a request schema, on
// a copy: the responses share the component.
func openEnums(schema *openapi3.Schema, names ...string) {
	for _, name := range names {
		if ref := schema.Properties[name]; ref != nil && ref.Value != nil {
			open := *ref.Value
			open.Enum = nil
			schema.Properties[name] = &openapi3.SchemaRef{Value: &open}
		}
	}
}

// valkeySpacePlans is every Valkey tier id's Render Blueprint spelling —
// CanonicalID underscories spaces before lookup, so these are exactly the
// multi-word spellings the Service accepts beyond the catalog ids. One
// source (tiers.SpaceVariants) with the MCP create schema, so the two gates
// cannot drift apart.
func valkeySpacePlans() []string {
	return tiers.SpaceVariants(tiers.Valkey.IDs())
}

func extendSchemaEnum(schema *openapi3.SchemaRef, values []string) {
	if schema == nil || schema.Value == nil {
		return
	}
	for _, value := range values {
		// ContainsFunc, not Contains: Enum is []any, and == on an interface
		// holding an uncomparable dynamic type panics.
		if !slices.ContainsFunc(schema.Value.Enum, func(existing any) bool { return existing == value }) {
			schema.Value.Enum = append(schema.Value.Enum, value)
		}
	}
}

type renderRequestValidator struct {
	next     *http.ServeMux
	contract *renderOpenAPIContract
}

func newRenderRequestValidator(next *http.ServeMux) (*renderRequestValidator, error) {
	contract, err := renderContractOnce()
	if err != nil {
		return nil, err
	}
	return &renderRequestValidator{next: next, contract: contract}, nil
}

// bexPatternPath splits a Go 1.22 ServeMux pattern
// ("GET /v1/webhooks/event-types") into its method and its Render-relative path
// ("GET", "/webhooks/event-types"), reporting whether one was present. A
// host-qualified or non-/v1 pattern yields false rather than a guess; a pattern
// with no method yields an empty method, which matches any operation.
func bexPatternPath(pattern string) (method, path string, ok bool) {
	path = pattern
	if space := strings.LastIndex(pattern, " "); space >= 0 {
		method = strings.TrimSpace(pattern[:space])
		path = pattern[space+1:]
	}
	if !strings.HasPrefix(path, renderAPIPrefix+"/") {
		return "", "", false
	}
	return method, strings.TrimPrefix(path, renderAPIPrefix), true
}

// shadowsBexLiteral reports whether renderTemplate would capture bexPath only
// because bexPath has a literal segment where the template has a {parameter}.
// Same-arity paths only; a wildcard-suffixed bex pattern is not a literal
// route and is left to the ordinary matcher.
func shadowsBexLiteral(renderTemplate, bexPath string) bool {
	renderSegments := strings.Split(strings.Trim(renderTemplate, "/"), "/")
	bexSegments := strings.Split(strings.Trim(bexPath, "/"), "/")
	if len(renderSegments) != len(bexSegments) {
		return false
	}
	shadowed := false
	for i, renderSegment := range renderSegments {
		bexSegment := bexSegments[i]
		renderIsParam := strings.HasPrefix(renderSegment, "{") && strings.HasSuffix(renderSegment, "}")
		bexIsParam := strings.HasPrefix(bexSegment, "{") && strings.HasSuffix(bexSegment, "}")
		switch {
		case renderIsParam && bexIsParam:
			// Both variable: the real intersection this validator exists for.
		case renderIsParam:
			shadowed = true
		case bexIsParam:
			// bex is more general than Render here; not a literal shadow.
			return false
		case renderSegment != bexSegment:
			return false
		}
	}
	return shadowed
}

// isBexNativeLiteralRoute decides whether a request that bex's mux routed to
// `pattern`, and that kin-openapi matched to a Render template, is really a
// bex-native route wearing a Render-shaped path.
//
// It is one only when the bex pattern is literal where Render's template is
// parameterised AND the pinned spec has no exact path of its own for that
// literal. The second half is what keeps every genuine intersection validated:
// if Render itself documents the literal path, that operation wins.
func isBexNativeLiteralRoute(contract *renderOpenAPIContract, pattern string) bool {
	method, bexPath, ok := bexPatternPath(pattern)
	if !ok {
		return false
	}
	if contract.document.Paths.Find(bexPath) != nil {
		return false
	}
	for path, item := range contract.document.Paths.Map() {
		if !shadowsBexLiteral(path, bexPath) {
			continue
		}
		// Only a template that Render serves for THIS method can shadow the
		// route. `POST /v1/blueprints/deploy` sits under a path Render
		// parameterises, but Render publishes no POST there, so nothing
		// shadows it and it is not this rule's business.
		for candidate := range item.Operations() {
			if method == "" || strings.EqualFold(candidate, method) {
				return true
			}
		}
	}
	return false
}

// isBexNativeShortRoute is isBexNativeLiteralRoute's other half (w8/109):
// the legacy router also matches a shorter bex route to a longer Render
// template by leaving that template's trailing parameters empty, so
// `PUT /v1/env-groups/{id}/env-vars` (bex's whole-list replace) met Render's
// single-key `/env-groups/{envGroupId}/env-vars/{envVarKey}` and died on an
// empty envVarKey. It is one when the bex route's segments are the template's
// prefix, the template only adds parameters, and Render documents no exact
// path of its own for the bex route.
func isBexNativeShortRoute(contract *renderOpenAPIContract, pattern, template string) bool {
	_, bexPath, ok := bexPatternPath(pattern)
	if !ok || strings.Contains(bexPath, "...}") || contract.document.Paths.Find(bexPath) != nil {
		return false
	}
	bexSegments := strings.Split(strings.Trim(bexPath, "/"), "/")
	renderSegments := strings.Split(strings.Trim(template, "/"), "/")
	if len(bexSegments) >= len(renderSegments) {
		return false
	}
	isParam := func(segment string) bool { return strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") }
	for i, segment := range bexSegments {
		if !isParam(renderSegments[i]) && segment != renderSegments[i] {
			return false
		}
	}
	for _, segment := range renderSegments[len(bexSegments):] {
		if !isParam(segment) {
			return false
		}
	}
	return true
}

func (v *renderRequestValidator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if retiredPublicRESTAlias(r) {
		// The same JSON 404 every other miss answers (w4/470); generic on purpose,
		// since this runs before authentication.
		core.WriteErrStatus(w, http.StatusNotFound, "not found")
		return
	}
	// A route that exists only in Render's much larger spec must retain bex's
	// existing 404/405. Conversely, bex-native routes are outside
	// this contract and pass through byte-for-byte.
	_, pattern := v.next.Handler(r)
	if pattern == "" {
		serveMuxJSON(v.next, w, r)
		return
	}
	route, pathParams, validationRequest, ok := v.contract.renderOperation(pattern, r)
	parent := parentFirst(route)
	r, queryRefusal := v.contract.withFilterQueryDecoded(route, r, validationRequest)
	if queryRefusal != nil && parent == "" {
		core.WriteErr(w, queryRefusal)
		return
	}
	if !ok {
		v.next.ServeHTTP(w, r)
		return
	}
	if strayBody(route, r) {
		core.WriteErrStatus(w, http.StatusBadRequest, "request body is not allowed for this operation")
		return
	}
	operationID := compatOperationID(route.Operation.OperationID)
	if err := cmp.Or(judgeStatusCodeFirst(operationID, r), judgeEventTypes(operationID, r), judgeSandboxPathIDs(pathParams)); err != nil {
		core.WriteErr(w, err)
		return
	}
	r, undeclared := v.contract.judgeUndeclaredQuery(operationID, route, r, validationRequest)
	queryRefusal = cmp.Or(queryRefusal, undeclared)
	if queryRefusal != nil && parent == "" {
		core.WriteErr(w, queryRefusal)
		return
	}
	if err := judgeIncludeReplicas(operationID, route, r); err != nil {
		core.WriteErr(w, err)
		return
	}
	r, err := v.contract.judgeListTimeFilters(operationID, route, r, validationRequest)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	// A blank first limit (`?limit=`) is absent, as on every Render list and
	// log read (read live 2026-12-23, w6/361).
	if values := r.URL.Query()["limit"]; len(values) > 0 && values[0] == "" {
		r = withoutQuery(r, validationRequest, []string{"limit"})
	}
	r = admitLogReadValues(operationID, r, validationRequest)
	if renderSandboxListOwners[operationID] {
		owners := r.URL.Query()["ownerId"]
		owner, err := sandbox.RequireOwnerID(owners)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		r = withReadValue(r, validationRequest, "ownerId", owners, owner)
	}
	r, err = judgeSandboxListFilters(operationID, r, validationRequest)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := earlyListFilterError(operationID, r); err != nil {
		core.WriteErr(w, err)
		return
	}
	var suspendedRefusal error
	if operationID == "list-postgres" {
		_, suspendedRefusal = resourcemeta.PostgresListSuspended(core.ListedValues(r.URL.Query(), "suspended"))
	}
	r, cursor := judgeRenderCursor(operationID, r, validationRequest)
	if cursor.refusal != nil {
		core.WriteErr(w, cursor.refusal)
		return
	}
	v.contract.joinExplodeFalseQuery(route, validationRequest)
	admitListFilters(operationID, validationRequest)
	admitAggregationMethod(operationID, validationRequest)
	if err := judgeLogLabel(operationID, validationRequest); err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := judgeMetricWindow(route, validationRequest); err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := judgeAggregateBy(operationID, validationRequest); err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := judgeQuantile(operationID, validationRequest); err != nil {
		core.WriteErr(w, err)
		return
	}
	resolutionRefusal := judgeResolutionSeconds(route, validationRequest)
	ownerRefusal := judgeLogOwner(operationID, validationRequest)
	if ownerRefusal != nil && logQueryConverts(operationID, validationRequest.URL.Query()) {
		core.WriteErr(w, ownerRefusal)
		return
	}

	// Clone copied the original Body interface. kin consumes and restores the
	// clone, so transfer its restored reader back before the real handler runs.
	validationRequest.Body = r.Body
	validationRequest.GetBody = r.GetBody
	validationRequest.ContentLength = r.ContentLength
	if requestHasBody(r) && validationRequest.Header.Get("Content-Type") == "" {
		validationRequest.Header = validationRequest.Header.Clone()
		validationRequest.Header.Set("Content-Type", "application/json")
	}
	err = validateRenderRequest(r.Context(), validationRequest, route, pathParams)
	r.Body = validationRequest.Body
	r.GetBody = validationRequest.GetBody
	r.ContentLength = validationRequest.ContentLength
	if err != nil {
		message := safeRenderValidationMessage(err)
		field, constraint, value := renderValidationField(err)
		if value == nil {
			// A path or query parameter's refused text.
			if text, isPath := pathParams[field]; isPath {
				value = text
			} else if query := r.URL.Query(); query.Has(field) {
				value = query.Get(field)
			}
		}
		if refusal := renderLimitRefusal(operationID, err, r.URL.Query().Get("limit")); refusal != nil {
			core.WriteErr(w, refusal)
			return
		}
		if override, ok := renderOperationRefusals[operationID][field]; ok && (override.constraint == "" || override.constraint == constraint) {
			core.WriteErr(w, override.refuse(message, value))
			return
		}
		if operationID == "create-service" && (message == invalidJSONBody || mistypedBodyField(err, constraint)) {
			// Render's service create decodes its body before it judges a
			// field (w6/m1169). That it answers broken syntax the same way is
			// inferred from that order, not read (w1/318).
			core.WriteErr(w, resourcemeta.InvalidJSON())
			return
		}
		if field == "ownerId" && (constraint == "required" || constraint == "minLength") {
			// An absent or blank body ownerId on a create (w8/355).
			core.WriteErr(w, createOwnerRequired(operationID))
			return
		}
		if code := renderValidationErrorCodes[field]; code != "" {
			core.WriteErr(w, core.NewBadRequestError(code, message, map[string]any{"field": field}))
			return
		}
		core.WriteErrStatus(w, http.StatusBadRequest, message)
		return
	}
	if message := bodyLetterCaseRefusal(route, r, validationRequest); message != "" {
		core.WriteErrStatus(w, http.StatusBadRequest, message)
		return
	}
	if resolutionRefusal != nil {
		core.WriteErr(w, resolutionRefusal)
		return
	}
	if ownerRefusal != nil {
		core.WriteErr(w, ownerRefusal)
		return
	}
	if suspendedRefusal != nil {
		// list-postgres' suspended, after the limit and the cursor and before
		// the workspace (w6/401).
		core.WriteErr(w, suspendedRefusal)
		return
	}

	r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
	if queryRefusal != nil {
		answerRefusedQuery(v.next, w, r, parent, queryRefusal)
		return
	}
	if cursor.listed() {
		cursor.serveListCursors(v.next, w, r)
		return
	}
	v.next.ServeHTTP(w, r)
}

// renderOperation resolves the Render operation a request that bex's REST mux
// routed to pattern is validated as, together with the /v1-stripped clone the
// validator reads. ok is false for a route outside the contract: one the
// pinned spec has no path for, or a bex-native route that merely looks like a
// Render path. The test-only response
// validator calls it too, so requests and responses are matched alike.
func (c *renderOpenAPIContract) renderOperation(pattern string, r *http.Request) (route *routers.Route, pathParams map[string]string, validationRequest *http.Request, ok bool) {
	validationRequest = r.Clone(r.Context())
	urlCopy := *validationRequest.URL
	urlCopy.Path = strings.TrimPrefix(urlCopy.Path, renderAPIPrefix)
	if urlCopy.Path == "" {
		urlCopy.Path = "/"
	}
	validationRequest.URL = &urlCopy

	route, pathParams, err := c.router.FindRoute(validationRequest)
	if err != nil {
		return nil, nil, nil, false
	}
	// A bex-native route whose literal segment merely *looks* like a value for
	// one of Render's path parameters is not that Render operation, and must
	// not be validated as one (w2/m100). `GET /v1/webhooks/event-types` matched
	// Render's `GET /webhooks/{webhookId}`, failed the id pattern, and died
	// with 400 before its handler ever ran — the route was registered,
	// authz-classified and documented, and unreachable.
	if isBexNativeLiteralRoute(c, pattern) || isBexNativeShortRoute(c, pattern, route.Path) {
		return nil, nil, nil, false
	}
	return route, pathParams, validationRequest, true
}

// renderCLIOperationsOutsideSpec names the Render CLI REST patterns bex serves
// that are not yet published in the embedded render-public-api-1.json (w32/100).
// They are still Render operations from the pinned render-oss/cli client, so
// withRenderErrorCodes holds their error bodies to Render's errorCode
// vocabulary just like operations matched by renderOperation.
// TestRenderCLIOperationsOutsideSpecAreLiveAndDisjoint guards that every entry
// is a live route pattern and none duplicates an operation already in the spec.
var renderCLIOperationsOutsideSpec = map[string]bool{
	"POST /v1/blueprints":                                  true,
	"POST /v1/blueprints/{id}/syncs":                       true,
	"POST /v1/blueprints/{id}/approve":                     true,
	"DELETE /v1/sandbox-groups/{sandboxGroupId}":           true,
	"POST /v1/sandbox-groups/{sandboxGroupId}/set-default": true,
	"GET /v1/objects/{ownerId}/{region}":                   true,
	"PUT /v1/objects/{ownerId}/{region}/{key...}":          true,
	"GET /v1/objects/{ownerId}/{region}/{key...}":          true,
	"DELETE /v1/objects/{ownerId}/{region}/{key...}":       true,
	"GET /v1/postgres/{id}/parameter-overrides":            true,
	"GET /v1/postgres/{id}/parameter-overrides/available":  true,
	"POST /v1/cli-telemetry-events":                        true,
	"POST /v1/services/{id}/ephemeral-shell":               true,
}

// renderPattern is the pattern rest routes r to, and whether it serves one of
// Render's operations: one the pinned OpenAPI spec matches (renderOperation) or
// one the pinned CLI calls outside it (renderCLIOperationsOutsideSpec).
func (c *renderOpenAPIContract) renderPattern(rest *http.ServeMux, r *http.Request) (pattern string, ok bool) {
	if _, pattern = rest.Handler(r); pattern == "" {
		return "", false
	}
	_, _, _, ok = c.renderOperation(pattern, r)
	return pattern, ok || renderCLIOperationsOutsideSpec[pattern]
}

// withRenderErrorCodes drops from an error on one of Render's operations any
// code outside the errorCode vocabulary (w8/411, w32/100). Render's 404 carries
// none, and the pinned CLI prints whatever code it gets: `received response
// code 404 (NOT_FOUND): …` where Render's reads `received response code 404: …`.
// Every operation renderPattern reports is filtered. bex-native routes keep
// bex's codes, which the bex CLI's own commands read. It wraps the whole REST
// mount, so the gate's and the middlewares' refusals answer alike, and routes
// the request only when an error is written.
func withRenderErrorCodes(rest *http.ServeMux, contract *renderOpenAPIContract, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolved, onRender := false, false
		keep := func(code string) bool {
			if !resolved {
				resolved = true
				_, onRender = contract.renderPattern(rest, r)
			}
			return !onRender || contract.errorCodes[code]
		}
		next.ServeHTTP(core.FilterErrorCodes(w, keep), r)
	})
}

func retiredPublicRESTAlias(r *http.Request) bool {
	path := r.URL.Path
	switch {
	case path == "/v1/apps" || strings.HasPrefix(path, "/v1/apps/"):
		return true
	case path == "/v1/databases" || strings.HasPrefix(path, "/v1/databases/"):
		return true
	case path == "/v1/registry-credentials" || strings.HasPrefix(path, "/v1/registry-credentials/"):
		return true
	case path == "/v1/webhooks/endpoints" || strings.HasPrefix(path, "/v1/webhooks/endpoints/"):
		return true
	case strings.HasPrefix(path, "/v1/postgres/") && strings.HasSuffix(path, "/exports"):
		return true
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/v1/postgres/") && strings.HasSuffix(path, "/recovery-info"):
		return true
	default:
		return false
	}
}

func validateRenderRequest(ctx context.Context, request *http.Request, route *routers.Route, pathParams map[string]string) (err error) {
	// Validation is an untrusted-input boundary. A library panic must not take
	// down the API process or expose the submitted payload in a panic page.
	defer func() {
		if recover() != nil {
			err = errors.New("Render OpenAPI request validation failed")
		}
	}()
	return openapi3filter.ValidateRequest(ctx, &openapi3filter.RequestValidationInput{
		Request:    request,
		PathParams: pathParams,
		Route:      route,
		Options: &openapi3filter.Options{
			AuthenticationFunc:  openapi3filter.NoopAuthenticationFunc,
			MultiError:          false,
			SkipSettingDefaults: true,
			SchemaValidationOptions: []openapi3.SchemaValidationOption{
				openapi3.EnableFormatValidation(),
			},
		},
	})
}

func operationHasNoBody(route *routers.Route) bool {
	return route == nil || route.Operation == nil || route.Operation.RequestBody == nil
}

func requestHasBody(r *http.Request) bool {
	return r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0
}

// strayBody reports a body on an operation that declares none. A body of
// unknown length that holds no bytes, such as an empty chunked body, is no
// body: the request goes on with none. A byte read to find out is put back for
// whoever reads the body next.
func strayBody(route *routers.Route, r *http.Request) bool {
	if !operationHasNoBody(route) || !requestHasBody(r) {
		return false
	}
	if r.ContentLength > 0 {
		return true
	}
	var first [1]byte
	n, err := io.ReadFull(r.Body, first[:])
	if n == 0 && errors.Is(err, io.EOF) {
		r.Body, r.GetBody, r.ContentLength, r.TransferEncoding = http.NoBody, nil, 0, nil
		return false
	}
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(first[:n]), r.Body))
	return true
}

// unknownRenderQuery returns the request's query names the operation does not
// declare, sorted so the refusal names them deterministically (w8/059).
func (c *renderOpenAPIContract) unknownRenderQuery(route *routers.Route, r *http.Request) []string {
	allowed := c.allowedQuery[route.Operation]
	var unknown []string
	for name := range r.URL.Query() {
		if _, ok := allowed[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	return unknown
}

// judgeUndeclaredQuery is r without the query parameters its operation does not
// declare, as the handler of a read that ignores them reads it, and the refusal
// of them, nil when there are none or the read ignores them.
func (c *renderOpenAPIContract) judgeUndeclaredQuery(operationID string, route *routers.Route, r, validationRequest *http.Request) (*http.Request, error) {
	unknown := c.unknownRenderQuery(route, r)
	if len(unknown) == 0 {
		return r, nil
	}
	declared := withoutQuery(r, validationRequest, unknown)
	answer := c.undeclaredQuery[route.Operation]
	if answer == undeclaredQueryIgnored {
		return declared, nil
	}
	others := c.renderSchemaDecodeRefusals(operationID, route, r.URL.RawQuery)
	return declared, core.BadRequestSentence(undeclaredQueryMessage(answer, unknown, route, others))
}

const (
	maxNamedUnknownQuery   = 5
	maxUnknownQueryNameLen = 64
)

// undeclaredQueryMessage is the refusal an operation answers undeclared query
// parameters with. The names are caller-supplied, so each is truncated and
// escaped as %q escapes it.
//
// Render's two sentences name one parameter, at random when there are several;
// bex names the first in sorted order. Render's schema sentence counts the
// others as gorilla/schema does, ` (and 1 other error)`, and its filter
// sentence names the parameter bare, which bex escapes all the same (w6/335).
// others is the schema decoder's refusals other than an undeclared parameter
// (renderSchemaDecodeRefusals), which it counts too (w6/401). An operation
// whose answer is unread keeps bex's own refusal, which names
// the first few parameters and the operation (w8/059).
func undeclaredQueryMessage(answer undeclaredQueryAnswer, unknown []string, route *routers.Route, others int) string {
	switch answer {
	case undeclaredQueryFilterField:
		quoted := quoteQueryName(unknown[0])
		return fmt.Sprintf("invalid filter parameter: %s is not a valid field", quoted[1:len(quoted)-1])
	case undeclaredQuerySchemaPath:
		return "could not parse filter parameters: schema: invalid path " + quoteQueryName(unknown[0]) + core.SchemaOtherErrors(len(unknown)-1+others)
	}
	named := unknown[:min(len(unknown), maxNamedUnknownQuery)]
	quoted := make([]string, 0, len(named))
	for _, name := range named {
		quoted = append(quoted, quoteQueryName(name))
	}
	list := strings.Join(quoted, ", ")
	if extra := len(unknown) - len(quoted); extra > 0 {
		list += fmt.Sprintf(" and %d more", extra)
	}
	noun := "parameter"
	if len(unknown) > 1 {
		noun = "parameters"
	}
	return fmt.Sprintf("unsupported query %s %s for %s", noun, list, route.Operation.OperationID)
}

// withoutQuery is r with every query pair named in names dropped, and the
// validation clone, whose query is still r's, read the same way.
func withoutQuery(r, validationRequest *http.Request, names []string) *http.Request {
	return withRawQuery(r, validationRequest, withoutQueryNames(r.URL.RawQuery, names))
}

// withRawQuery is r with rawQuery as its query, on a URL of its own, and the
// validation clone, nil for a route outside the contract, given it too.
func withRawQuery(r, validationRequest *http.Request, rawQuery string) *http.Request {
	u := *r.URL
	u.RawQuery = rawQuery
	r = r.WithContext(r.Context())
	r.URL = &u
	if validationRequest != nil {
		validationRequest.URL.RawQuery = rawQuery
	}
	return r
}

// withoutQueryNames drops from a raw query every pair whose name is one of
// names and keeps the others byte for byte.
func withoutQueryNames(rawQuery string, names []string) string {
	pairs := strings.Split(rawQuery, "&")
	kept := pairs[:0]
	for _, pair := range pairs {
		key, _, _ := strings.Cut(pair, "=")
		if name, err := url.QueryUnescape(key); err == nil && slices.Contains(names, name) {
			continue
		}
		kept = append(kept, pair)
	}
	return strings.Join(kept, "&")
}

// quoteQueryName truncates a caller-supplied parameter name and %q-quotes it.
func quoteQueryName(name string) string {
	if len(name) > maxUnknownQueryNameLen {
		name = strings.ToValidUTF8(name[:maxUnknownQueryNameLen], "") + "…"
	}
	return fmt.Sprintf("%q", name)
}

// renderValidationErrorCodes names the machine code a refused value of a
// parameter (path, query or top-level body field) answers, for names that mean
// the same thing in every operation. The pinned OpenAPI's `errorCode`
// vocabulary says an id that is not a well-formed `sbg-` identifier is
// `invalid_sandbox_group_id`; and `update-sandbox-group` requires an integer
// `concurrencyLimit` of at least 1, which the gate refuses before the Service's
// own check (SANDBOX_GROUP_LIMIT_INVALID) can. The gate otherwise answers a
// codeless 400, so without these a malformed group id or an absent or zero limit
// on REST would carry no code while GraphQL and MCP, which reach the Service's
// own checks, do (w22/m311). Since w8/411 REST keeps only the vocabulary's
// codes, so SANDBOX_GROUP_LIMIT_INVALID reaches REST as its params alone.
var renderValidationErrorCodes = map[string]string{
	"sandboxGroupId":   sandbox.CodeInvalidSandboxGroupID,
	"concurrencyLimit": sandbox.CodeSandboxGroupLimitInvalid,
	// A snapshot id that is not a well-formed `snp-` id, in a snapshot route's
	// path or a create's body, is Render's `invalid_snapshot_id` (w32/m285).
	"snapshotId": sandbox.CodeInvalidSnapshotID,
}

// renderOperationRefusal overrides the gate's answer for one operation's field,
// optionally only for one schema constraint. refuse gets the gate's message and
// the refused value.
type renderOperationRefusal struct {
	constraint string // a schema keyword such as "maxLength"; "" for any
	refuse     func(message string, value any) error
}

// renderOperationRefusals are per-operation overrides for field names whose
// meaning differs by operation: the Service's own refusal, so REST answers
// what GraphQL and MCP do (w8/312). The gate refuses create-sandbox's
// over-long name and malformed exposedPorts and a snapshot capture's
// malformed fields before the Service, a Key Value update's maxmemoryPolicy
// or persistenceMode outside the enum, a Postgres or Key Value update's plan
// outside it, which the Service answers with the plans to choose from
// (w32/121), and a deploy's deployMode or clearCache outside theirs
// (w37/m978). The creates' handlers judge those fields in Render's turn and
// words (renderOpenEnums, w6/m1169).
var renderOperationRefusals = map[string]map[string]renderOperationRefusal{
	"create-sandbox": {
		"name":         {constraint: "maxLength", refuse: func(string, any) error { return sandbox.InvalidSandboxNameError() }},
		"snapshotName": {refuse: func(string, any) error { return sandbox.InvalidSnapshotNameError("snapshotName") }},
		// Render's invalid_port for every exposedPorts its schema refuses (w6/298).
		"exposedPorts": {refuse: func(_ string, value any) error { return sandbox.InvalidExposedPortsError(value) }},
	},
	"create-sandbox-snapshot": {
		"name":       {refuse: func(string, any) error { return sandbox.InvalidSnapshotNameError("name") }},
		"kind":       {refuse: refuseInvalidSnapshotField("kind")},
		"ttlSeconds": {refuse: refuseInvalidSnapshotField("ttlSeconds")},
		"expiresAt":  {refuse: refuseInvalidSnapshotField("expiresAt")},
	},
	// A port outside 1-65535 in a port write's path is Render's invalid_port,
	// worded as the Service words it (the gate would say "port must be an
	// integer between 1 and 65535"). The read takes any port, which the
	// Service judges once it has found the sandbox (renderAnyIDReads).
	"expose-sandbox-port": invalidPortRefusal,
	"hide-sandbox-port":   invalidPortRefusal,
	"update-key-value":    keyValueEnumRefusals,
	"update-postgres":     {"plan": refuseUnknownString(postgres.UnknownPlanError)},
	"create-deploy": {
		"deployMode": refuseUnknownString(deploys.UnknownDeployModeError),
		"clearCache": refuseUnknownString(deploys.UnknownClearCacheError),
	},
	"trigger-build-source-build": {"clearCache": refuseUnknownString(deploys.UnknownClearCacheError)},
}

var invalidPortRefusal = map[string]renderOperationRefusal{
	"port": {refuse: func(_ string, value any) error { return sandbox.InvalidPortError(value) }},
}

// keyValueEnumRefusals answer an update's maxmemoryPolicy or persistenceMode
// outside the enum with the Service's refusal, which lists Render's
// spellings, where the gate names only the field (w32/051). A value that is
// not a string keeps the gate's message. A plan outside the enum is the
// Service's refusal, which lists the selectable plans (w32/121).
var keyValueEnumRefusals = map[string]renderOperationRefusal{
	"maxmemoryPolicy": refuseUnknownString(keyvalue.UnknownMaxmemoryPolicyError),
	"persistenceMode": refuseUnknownString(keyvalue.UnknownPersistenceModeError),
	"plan":            refuseUnknownString(keyvalue.UnknownPlanError),
}

// refuseUnknownString answers a string outside the enum with the Service's
// refusal, which names the field and the values it accepts and never the one
// sent (w22/m1214). A value that is not a string keeps the gate's message.
func refuseUnknownString(unknown func() error) renderOperationRefusal {
	return renderOperationRefusal{constraint: "enum", refuse: func(message string, value any) error {
		if _, ok := value.(string); ok {
			return unknown()
		}
		return fmt.Errorf("%w: %s", core.ErrBadRequest, message)
	}}
}

// refuseInvalidSnapshotField is the Service's SANDBOX_SNAPSHOT_INVALID for a
// capture field the schema gate refuses first (w32/m285).
func refuseInvalidSnapshotField(field string) func(string, any) error {
	return func(message string, _ any) error {
		return core.NewBadRequestError(sandbox.CodeSandboxSnapshotInvalid, message, map[string]any{"field": field})
	}
}

// renderLimitRefusal is Render's refusal of the `limit` the gate refused, or
// nil when err refuses another parameter (read live 2026-12-23 on 30 lists,
// w6/361). Every Render list reads the first limit as a base-10 int64, so a
// sign and leading zeros pass, and answers one that does not parse `invalid
// limit: "<v>"`, and one outside the range in core.LimitRangeSentence's
// words. A zero is the list's own call (renderZeroLimits): most take it, and
// one that refuses it answers its row's sentence, `limit must be greater
// than 0` on the log reads and `invalid limit: must be at least 1` on the
// sandbox lists. The sandbox image and snapshot lists answer every refused
// value in their own words (sandbox.HistoryLimitError). A value is repeated
// only when it is made of an id's characters, as in every refusal in Render's
// words (core.IDCharacters, ADR006). The sandbox group, image and snapshot
// lists carry the pinned vocabulary's `invalid_limit` (w22/004, w22/016).
func renderLimitRefusal(operationID string, err error, raw string) error {
	var requestError *openapi3filter.RequestError
	if !errors.As(err, &requestError) || requestError.Parameter == nil ||
		requestError.Parameter.In != openapi3.ParameterInQuery || requestError.Parameter.Name != "limit" {
		return nil
	}
	if operationID == "list-sandbox-builds" || operationID == "list-sandbox-snapshots" {
		return sandbox.HistoryLimitError(raw)
	}
	maximum := int64(core.MaxPageLimit)
	if schema := requestError.Parameter.Schema; schema != nil && schema.Value != nil && schema.Value.Max != nil {
		maximum = int64(*schema.Value.Max)
	}
	n, parseErr := strconv.ParseInt(raw, 10, 64)
	var message string
	switch {
	case parseErr != nil && core.IDCharacters.MatchString(raw):
		message = fmt.Sprintf("invalid limit: %q", raw)
	case parseErr != nil:
		message = "invalid limit"
	default:
		message = core.LimitRangeSentence(n, maximum, renderZeroLimits[operationID].refusal)
	}
	if operationID == "list-sandbox-groups" {
		return sandbox.InvalidLimitError(message)
	}
	return core.BadRequestSentence(message)
}

// renderLimitMaximum is the largest limit an operation admits: the pinned
// 100, or the maximum renderQueryMaximumCompatibility raises it to.
func renderLimitMaximum(operationID string) int64 {
	if maximum, ok := renderQueryMaximumCompatibility[operationID]["limit"]; ok {
		return int64(maximum)
	}
	return core.MaxPageLimit
}

// renderSandboxListOwners are Render's sandbox lists that require a
// workspace. Render judges it before every other parameter, a limit, a status,
// a cursor and a sandbox group included, and reads one value left once the
// blank ones are dropped, trimmed (live read 2026-12-24, w6/366): the gate
// refuses as Render does (sandbox.RequireOwnerID) and leaves that one value
// for the document and the handler (withOwnerID).
var renderSandboxListOwners = map[string]bool{
	"list-sandboxes": true, "list-sandbox-groups": true, "list-sandbox-snapshots": true,
}

// renderValidationField is the parameter or top-level body field a request
// error refuses, and for a body field the schema keyword it failed and the
// value refused.
func renderValidationField(err error) (field, constraint string, value any) {
	var requestError *openapi3filter.RequestError
	if !errors.As(err, &requestError) {
		return "", "", nil
	}
	if requestError.Parameter != nil {
		return requestError.Parameter.Name, "", nil
	}
	var schemaError *openapi3.SchemaError
	if requestError.RequestBody != nil && errors.As(err, &schemaError) {
		if pointer := schemaError.JSONPointer(); len(pointer) > 0 {
			return pointer[0], schemaError.SchemaField, schemaError.Value
		}
	}
	return "", "", nil
}

func safeRenderValidationMessage(err error) string {
	var requestError *openapi3filter.RequestError
	if errors.As(err, &requestError) {
		if requestError.Parameter != nil {
			if msg := parameterConstraintMessage(requestError); msg != "" {
				return msg
			}
			return fmt.Sprintf("invalid %s parameter %q", requestError.Parameter.In, requestError.Parameter.Name)
		}
		if requestError.RequestBody != nil {
			if message := bodySyntaxMessage(requestError); message != "" {
				return message
			}
			var schemaError *openapi3.SchemaError
			if errors.As(err, &schemaError) {
				if pointer := refusedBodyPath(schemaError); len(pointer) > 0 {
					return "invalid request body at /" + strings.Join(pointer, "/")
				}
				if expected := expectedBody(schemaError); expected != "" {
					return "invalid request body: expected " + expected
				}
			}
			return "request body does not match the Render API schema"
		}
	}
	return "request does not match the Render API schema"
}

const invalidJSONBody = "invalid JSON request body"

// bodySyntaxMessage is the refusal of a JSON body that does not parse, and
// empty for any other error (w1/318). An empty or blank body (io.EOF) is not
// broken syntax, and an error with a path is a multipart body's part. Built
// with Go 1.27 (go.work), kin's decoder also refuses a repeated field name, as
// a syntax error told apart only by its text; with the release image's Go 1.26
// it takes the last value, and the body never gets here.
func bodySyntaxMessage(requestError *openapi3filter.RequestError) string {
	var parseError *openapi3filter.ParseError
	if !errors.As(requestError.Err, &parseError) || len(parseError.Path()) > 0 {
		return ""
	}
	var syntaxError *json.SyntaxError
	switch {
	case errors.As(parseError.Cause, &syntaxError):
		if strings.HasPrefix(syntaxError.Error(), "duplicate object member name") {
			return "request body repeats a field name"
		}
		return invalidJSONBody
	case errors.Is(parseError.Cause, io.ErrUnexpectedEOF):
		return invalidJSONBody
	}
	return ""
}

// refusedBodyPath is the path of the body field err refuses. A value that
// matches no branch of a oneOf is refused at the value itself, so the path is
// the one field sent that its branches refuse, or the one field they all miss.
// When they name different fields it stays at the value (w1/315).
func refusedBodyPath(err *openapi3.SchemaError) []string {
	pointer := err.JSONPointer()
	var branches openapi3.MultiError
	if err.SchemaField != "oneOf" || !errors.As(err, &branches) || len(branches) == 0 {
		return pointer
	}
	var sent, missing [][]string
	for _, branch := range branches {
		var refused *openapi3.SchemaError
		if !errors.As(branch, &refused) {
			return pointer
		}
		path := refusedBodyPath(refused)
		if refused.SchemaField == "required" && len(path) == len(pointer)+1 {
			missing = append(missing, path)
		} else {
			sent = append(sent, path)
		}
	}
	candidates := sent
	if len(candidates) == 0 {
		candidates = missing
	}
	for _, path := range candidates {
		if !slices.Equal(path, candidates[0]) {
			return pointer
		}
	}
	return candidates[0]
}

// expectedBody is what the schema takes in place of a whole body err refuses:
// its JSON type, or the fields of which it takes exactly one. It is empty when
// neither is what the body got wrong.
func expectedBody(err *openapi3.SchemaError) string {
	schema := err.Schema
	switch {
	case schema == nil:
		return ""
	case err.SchemaField == "oneOf":
		if _, object := err.Value.(map[string]any); !object {
			return "an object"
		}
		var fields []string
		for _, branch := range schema.OneOf {
			if len(branch.Value.Required) != 1 {
				return ""
			}
			fields = append(fields, branch.Value.Required[0])
		}
		return "exactly one of " + strings.Join(fields, " or ")
	case err.SchemaField != "type" && err.SchemaField != "nullable":
		return ""
	case schema.Type.Is(openapi3.TypeArray):
		return "an array"
	case schema.Type.Is(openapi3.TypeObject):
		return "an object"
	}
	return ""
}

// parameterConstraintMessage turns a kin-openapi parameter SchemaError into a
// bex-shaped constraint message (w5/063): name the bound or enum from the
// schema so REST matches the actionable vocabulary ParseEnum already uses
// on GraphQL/MCP, instead of bare `invalid query parameter "x"`.
func parameterConstraintMessage(requestError *openapi3filter.RequestError) string {
	var schemaError *openapi3.SchemaError
	if !errors.As(requestError.Err, &schemaError) && !errors.As(requestError, &schemaError) {
		return ""
	}
	name := requestError.Parameter.Name
	schema := schemaError.Schema
	if schema == nil && requestError.Parameter.Schema != nil {
		schema = requestError.Parameter.Schema.Value
	}
	switch schemaError.SchemaField {
	case "enum":
		allowed := enumValues(schema)
		if len(allowed) == 0 && schema != nil && schema.Items != nil {
			allowed = enumValues(schema.Items.Value)
		}
		if len(allowed) == 0 {
			return ""
		}
		return fmt.Sprintf("%s must be one of %s", name, strings.Join(allowed, "|"))
	case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "type":
		if schema == nil {
			return ""
		}
		// Array query params (e.g. postgres ?suspended=) validate the item schema.
		boundSchema := schema
		if schema.Items != nil && schema.Items.Value != nil && (schema.Min == nil || schema.Max == nil) {
			if schema.Items.Value.Min != nil && schema.Items.Value.Max != nil {
				boundSchema = schema.Items.Value
			}
		}
		min, max, ok := numericBounds(boundSchema)
		if !ok {
			if schemaError.SchemaField == "type" && boundSchema.Type != nil && boundSchema.Type.Is("integer") {
				return fmt.Sprintf("%s must be an integer", name)
			}
			return ""
		}
		if boundSchema.Type != nil && boundSchema.Type.Is("integer") {
			return fmt.Sprintf("%s must be an integer between %g and %g", name, min, max)
		}
		return fmt.Sprintf("%s must be between %g and %g", name, min, max)
	case "format":
		// A date-time bound answers the sentence GraphQL and MCP answer for
		// the same value (core.ParseTimeArg), so all three refuse alike
		// (w2/m1008).
		if schema != nil && schema.Format == "date-time" {
			return core.TimeRefusalSentence(name)
		}
		return ""
	default:
		return ""
	}
}

func enumValues(schema *openapi3.Schema) []string {
	if schema == nil || len(schema.Enum) == 0 {
		return nil
	}
	out := make([]string, 0, len(schema.Enum))
	for _, v := range schema.Enum {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

func numericBounds(schema *openapi3.Schema) (min, max float64, ok bool) {
	if schema == nil || schema.Min == nil || schema.Max == nil {
		return 0, 0, false
	}
	return *schema.Min, *schema.Max, true
}
