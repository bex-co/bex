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
	"net/http"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// judgeSandboxPathIDs is Render's refusal of a malformed id in a sandbox
// group route's path. The group id comes first, `invalid sandbox group ID`:
// one without an `sbg-` id's shape, or whose xid does not decode (w6/395).
// Then a snapshot's, `invalid snapshot ID` (invalid_snapshot_id), and a
// build's, `invalid build ID` with no code, each judged the same way (w6/410).
// Render judges them before everything else the route reads: the workspace, an
// undeclared parameter, a limit, a cursor, a status and the group's own lookup
// (read live 2026-12-24 and 2026-12-25 on every GET under
// /sandbox-groups/{sandboxGroupId}, w6/378, w6/410).
func judgeSandboxPathIDs(pathParams map[string]string) error {
	group, ok := pathParams["sandboxGroupId"]
	if !ok {
		return nil
	}
	if !ids.Is(ids.SandboxGroup, group) {
		return core.NewBadRequestError(sandbox.CodeInvalidSandboxGroupID, "invalid sandbox group ID", map[string]any{"field": "sandboxGroupId"})
	}
	if snapshot, ok := pathParams["snapshotId"]; ok && !ids.Is(ids.SandboxSnapshot, snapshot) {
		return core.NewBadRequestError(sandbox.CodeInvalidSnapshotID, "invalid snapshot ID", map[string]any{"field": "snapshotId"})
	}
	if build, ok := pathParams["buildId"]; ok && !ids.Is(ids.SandboxBuild, build) {
		// REST keeps only the pinned vocabulary's codes, so this one reaches
		// it as Render's: none.
		return core.NewBadRequestError(sandbox.CodeSandboxImageInvalid, "invalid build ID", map[string]any{"field": "buildId"})
	}
	return nil
}

// renderSandboxStatusChecks are the sandbox lists that filter by status, and
// the Service's check of each list's statuses.
var renderSandboxStatusChecks = map[string]func([]string) error{
	"list-sandboxes":         sandbox.CheckSandboxStatuses,
	"list-sandbox-snapshots": sandbox.CheckSnapshotStatuses,
	"list-sandbox-builds":    sandbox.CheckBuildStatuses,
}

// judgeSandboxListFilters reads a sandbox list's sandboxGroupId and status as
// Render's live API does (read 2026-12-24, w6/378), once the workspace is read
// and before a limit, a cursor or an undeclared parameter. Each value is split
// at commas, and a blank piece is dropped and the others are read trimmed.
// list-sandboxes' group comes first: more than one is `sandboxGroupId accepts
// at most one value` and a malformed one `invalid sandboxGroupId`, both
// invalid_sandbox_group_id. Then a status outside the list's enum is `invalid
// status "<v>"`, the Service's own check (sandbox.CheckSandboxStatuses). The
// request the document and the handler read carries the values as read.
func judgeSandboxListFilters(operationID string, r, validationRequest *http.Request) (*http.Request, error) {
	checkStatuses, ok := renderSandboxStatusChecks[operationID]
	if !ok {
		return r, nil
	}
	query := r.URL.Query()
	if operationID == "list-sandboxes" && query.Has("sandboxGroupId") {
		var groups []string
		for _, raw := range query["sandboxGroupId"] {
			for group := range strings.SplitSeq(raw, ",") {
				if group = strings.TrimSpace(group); group != "" {
					groups = append(groups, group)
				}
			}
		}
		refuse := func(message string) error {
			return core.NewBadRequestError(sandbox.CodeInvalidSandboxGroupID, message, map[string]any{"field": "sandboxGroupId"})
		}
		switch {
		case len(groups) > 1:
			return r, refuse("sandboxGroupId accepts at most one value")
		case len(groups) == 1 && !ids.Is(ids.SandboxGroup, groups[0]):
			return r, refuse("invalid sandboxGroupId")
		case len(groups) == 0:
			r = withoutQuery(r, validationRequest, []string{"sandboxGroupId"})
		default:
			r = withReadValue(r, validationRequest, "sandboxGroupId", query["sandboxGroupId"], groups[0])
		}
	}
	if !query.Has("status") {
		return r, nil
	}
	// Render's sandbox lists read each status trimmed, where its resource
	// lists take a piece as sent (core.QueryList, w6/414).
	var statuses []string
	for _, status := range core.ListedValues(query, "status") {
		statuses = core.AppendListValue(statuses, status)
	}
	if err := checkStatuses(statuses); err != nil {
		return r, err
	}
	if len(statuses) == 0 {
		return withoutQuery(r, validationRequest, []string{"status"}), nil
	}
	return withReadValue(r, validationRequest, "status", query["status"], strings.Join(statuses, ",")), nil
}

// withReadValue leaves read as the one value of the query parameter name,
// unless that is what the request already sent.
func withReadValue(r, validationRequest *http.Request, name string, sent []string, read string) *http.Request {
	if len(sent) == 1 && sent[0] == read {
		return r
	}
	return withQueryValue(r, validationRequest, name, read)
}
