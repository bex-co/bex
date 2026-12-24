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

import "github.com/bex-co/bex/lego/backend/internal/core"

// renderZeroLimit is one Render list's answer to an explicit `limit` of zero.
type renderZeroLimit struct {
	// rows is the page a zero reads (core.ZeroEmpty, core.ZeroFirstThousand,
	// core.ZeroEveryRow), or core.ZeroRefused where the list refuses one.
	rows core.ZeroLimit
	// refusal is a refused zero's sentence.
	refusal string
	// read is Render's live answer this row records.
	read string
}

func (z renderZeroLimit) taken() bool { return z.rows.Taken() }

// renderZeroLimits is every pinned operation that declares `limit`, with
// Render's answer to a zero (read live 2026-12-24 with the reference
// account's Render CLI login, w6/m1164; the refusals w6/361's of 2026-12-23).
// "Total" is the rows paging with limit=100 reached, "default" the unpaged
// page. The gate admits a zero where a row takes one (the limit's minimum is
// lowered to 0, applyRenderCompatibility) and answers a refused one in its
// row's sentence (renderLimitRefusal). Each handler names the same answer
// (core.ZeroLimit), GraphQL and MCP alike, and
// TestRESTListsAnswerAZeroLimitAsRendersDo holds them to it through the
// composed server. A list the read could not tell (too few rows, or none)
// takes the every-row rule, the rule of every list with more than 20 rows
// but services and the audit logs. A history that grows with use (a service's
// deploys and jobs, a build source's builds, a blueprint's syncs, a webhook's
// deliveries) reads its first 1000 rows, as Render's events do, so a zero
// never makes bex-api read an unbounded history (store.clampHistoryLimit).
// TestEveryPinnedListAnswersAZeroLimit fails on a re-pin that adds a list
// until it has a row.
var renderZeroLimits = map[string]renderZeroLimit{
	// `[]`.
	"list-services":         {rows: core.ZeroEmpty, read: "46 services (default 20): [], and -0 too"},
	"list-owner-audit-logs": {rows: core.ZeroEmpty, read: "81 rows (default 20): []"},
	"list-organization-audit-logs": {rows: core.ZeroEmpty,
		read: "not read: the reference plan answers `audit logs not available for this plan` whatever the limit; the owner list's rule"},

	// The first 1000 rows.
	"list-events": {rows: core.ZeroFirstThousand,
		read: "1,864 events (default 20): the first 1000, those the paged reads give first; a cursor at the 1000th reads the other 864"},
	// Histories: every row on Render, the first 1000 on bex.
	"list-deploys": {rows: core.ZeroFirstThousand,
		read: "409 deploys: all 409 in the paged order, `00` too; a cursor at the 100th reads the 309 after it"},
	"list-job":                    {rows: core.ZeroFirstThousand, read: "64 jobs: all 64"},
	"list-builds-in-build-source": {rows: core.ZeroFirstThousand, read: "no build source: a zero reaches the build source's 404"},
	"list-blueprint-syncs":        {rows: core.ZeroFirstThousand, read: "no blueprint: a zero reaches the blueprint's 404"},
	"list-webhook-events":         {rows: core.ZeroFirstThousand, read: "no webhook: a zero reaches the webhook's 404"},

	// Every row, read.
	"get-env-vars-for-service": {rows: core.ZeroEveryRow, read: "30 env vars (default 20): all 30"},
	"list-custom-domains":      {rows: core.ZeroEveryRow, read: "28 custom domains (default 20): all 28"},
	"list-owners":              {rows: core.ZeroEveryRow, read: "2 owners: both, too few to tell every row from the default page"},
	"list-postgres":            {rows: core.ZeroEveryRow, read: "3 databases: all 3, too few to tell"},
	"list-projects":            {rows: core.ZeroEveryRow, read: "4 projects: all 4, too few to tell"},
	"list-environments":        {rows: core.ZeroEveryRow, read: "a project's 1 environment: it, too few to tell"},
	"list-routes":              {rows: core.ZeroEveryRow, read: "a static site's 1 route: it, too few to tell"},

	// Every row: the account holds none, and Render answers 200 [].
	"list-key-value":                {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-redis":                    {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-env-groups":               {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-blueprints":               {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-disks":                    {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-registry-credentials":     {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-webhooks":                 {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-notification-overrides":   {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-build-sources":            {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-resource-log-streams":     {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"listWorkflows":                 {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"listWorkflowVersions":          {rows: core.ZeroEveryRow, read: "none: 200 []"},
	"list-secret-files-for-service": {rows: core.ZeroEveryRow, read: "no service holds one: 200 []"},
	"list-headers":                  {rows: core.ZeroEveryRow, read: "no static site holds one: 200 []"},

	// Every row: no parent to read. Render parses the zero and answers the
	// parent's 404, where a negative limit is refused first.
	"get-env-vars-for-build-source":      {rows: core.ZeroEveryRow, read: "no build source to read"},
	"list-secret-files-for-build-source": {rows: core.ZeroEveryRow, read: "no build source to read"},
	"listFlowRunSteps": {rows: core.ZeroEveryRow,
		read: "no flow run: Render judges the flow run id before a zero (`invalid flow run ID`), where a negative limit is refused first"},

	// The log stream: its backlog does not follow the limit. Render's tail
	// served the same 100 lines from before it opened under a limit of 0, 1,
	// 5, 50 and 100 and none, then the live lines; the gate reads a zero as
	// absent (admitLogReadValues).
	"subscribe-logs": {rows: core.ZeroEveryRow,
		read: "a stream: the same 100-line backlog and live tail under every limit, a zero included; 426 without an upgrade"},

	// Refused.
	"list-logs": {rows: core.ZeroRefused, refusal: core.ZeroLimitSentence,
		read: "`limit must be greater than 0`, after the workspace, the label and the scope (w6/361, w6/369)"},
	"list-logs-values": {rows: core.ZeroRefused, refusal: core.ZeroLimitSentence,
		read: "`limit must be greater than 0`, after the workspace, the label and the scope (w6/361, w6/369)"},
	"list-sandboxes":          {rows: core.ZeroRefused, refusal: core.SandboxZeroLimitSentence, read: "w6/361"},
	"list-sandbox-executions": {rows: core.ZeroRefused, refusal: core.SandboxZeroLimitSentence, read: "w6/361"},
	"list-sandbox-groups":     {rows: core.ZeroRefused, refusal: core.SandboxZeroLimitSentence, read: "w6/361"},
	// A record: renderLimitRefusal answers these two with
	// sandbox.HistoryLimitError before it reads the table.
	"list-sandbox-builds":    {rows: core.ZeroRefused, refusal: `invalid limit "0": must be between 1 and 100`, read: "w6/361"},
	"list-sandbox-snapshots": {rows: core.ZeroRefused, refusal: `invalid limit "0": must be between 1 and 100`, read: "w6/361"},
	// Render Workflows, which bex does not serve (renderOperationOmissions).
	"listTasks":    {rows: core.ZeroRefused, refusal: "definition page limit must be positive", read: "400"},
	"listFlows":    {rows: core.ZeroRefused, refusal: "definition page limit must be positive", read: "400"},
	"listTaskRuns": {rows: core.ZeroRefused, refusal: core.ZeroLimitSentence, read: "400"},
	"listFlowRuns": {rows: core.ZeroRefused, refusal: core.ZeroLimitSentence, read: "400"},
}
