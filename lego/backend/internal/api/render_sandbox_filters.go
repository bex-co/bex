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

// judgeSandboxGroupPath is Render's refusal of a malformed sandbox group id in
// a route's path, `invalid sandbox group ID`. Render judges it before
// everything else the route reads: the workspace, an undeclared parameter, a
// limit, a cursor and a status (read live 2026-12-24 on every GET under
// /sandbox-groups/{sandboxGroupId}, w6/378).
func judgeSandboxGroupPath(pathParams map[string]string) error {
	if group, ok := pathParams["sandboxGroupId"]; ok && !wellFormedSandboxGroupID(group) {
		return core.NewBadRequestError(sandbox.CodeInvalidSandboxGroupID, "invalid sandbox group ID", map[string]any{"field": "sandboxGroupId"})
	}
	return nil
}

func wellFormedSandboxGroupID(id string) bool {
	kind, ok := ids.KindOf(id)
	return ok && kind == ids.SandboxGroup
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
		case len(groups) == 1 && !wellFormedSandboxGroupID(groups[0]):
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
	statuses := core.QueryList(query, "status")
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
