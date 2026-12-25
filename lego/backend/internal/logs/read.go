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

package logs

import (
	"context"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// logRead is one logs read as an adapter hands it to openLogRead: the scope
// it names, the filters its scope reads, and how it judges its arguments. An
// adapter decodes its request into one and reads the scope and query
// openLogRead answers; it never resolves a scope itself (w22/m1218).
type logRead struct {
	// scope is the project, environment, region and resources the read
	// names.
	scope savedsearch.ScopeRequest
	// filters is what the scope reads of the read's filters: the types and
	// resource types its Keep and the request-log plan gate judge
	// (scopeQueryFromValues and its GraphQL and MCP twins).
	filters LogQuery
	// view reads a project's log view: every resource its project lists
	// for one (loadProjectLogResources), which the read scopes itself
	// (scopeProjectView).
	view bool
	// followed is the resources a live tail already follows, when it
	// resolves its scope again (resolveLogScope).
	followed map[string]bool
	// byOwnWorkspace reads each resource named by its id with no project in
	// its own workspace, whatever workspace ctx names, and refuses resources
	// of two workspaces, as Render's REST reads do (resolveNamedResources,
	// w6/398), and its MCP logs tools, which forward a call to them (w6/413).
	// The scope's WorkspaceID is then theirs, which the read names
	// (inResourcesWorkspace).
	byOwnWorkspace bool
	// arguments judges the read's arguments once its scope holds and answers
	// the query it reads; nil reads filters.
	arguments func() (LogQuery, error)
}

// openLogRead is the one place a logs read, on REST, GraphQL and MCP alike,
// resolves its scope, authorizes it and judges its arguments: the scope
// refuses first, so a caller who may not read it never reads an argument's
// 400 (w34-routine/188). A region none of the scope's resources are in is
// refused once the arguments hold, as Render's /logs reads refuse it after
// the window and a zero limit and before an instance (read live 2026-12-24,
// w6/369); a tail's re-resolution, which judges no arguments, reads it as
// empty. It answers the scope to read and the query, with what a scope that
// is not a view makes of it (LogQuery.projectScope, mixedResources); a view's
// query is its own (newProjectView).
func (s *Service) openLogRead(ctx context.Context, read logRead) (savedsearch.ResolvedScope, LogQuery, error) {
	var (
		resolved savedsearch.ResolvedScope
		err      error
	)
	scoped := read.filters
	if read.view {
		resolved.Scoped = true
		resolved.WorkspaceID, resolved.Resources, err = s.loadProjectLogResources(ctx, read.scope.Project)
	} else {
		resolved, err = s.resolveLogScope(ctx, read.scope, &scoped, read.followed, read.byOwnWorkspace)
	}
	if err != nil {
		return savedsearch.ResolvedScope{}, LogQuery{}, err
	}
	if read.arguments == nil {
		return resolved, scoped, nil
	}
	q, err := read.arguments()
	if err != nil {
		return savedsearch.ResolvedScope{}, LogQuery{}, err
	}
	if resolved.RegionHoldsNone {
		return savedsearch.ResolvedScope{}, LogQuery{}, savedsearch.LogsRegionHoldsNone(read.scope.Region)
	}
	if !read.view {
		q.mixedResources, q.projectScope = scoped.mixedResources, scoped.projectScope
	}
	return resolved, q, nil
}

// inResourcesWorkspace is ctx naming the workspace the resources a read
// names with no project are in (logRead.byOwnWorkspace), so the read runs
// there as if the call had named it: REST's ownerId, or the workspace an MCP
// call names or selects. A project's or environment's read, one whose
// resources are in no workspace, and one whose ctx names none keep ctx: with
// none named (an MCP caller of one workspace, an API key) each resource is
// read where it was authorized already.
func inResourcesWorkspace(ctx context.Context, resolved savedsearch.ResolvedScope) context.Context {
	if _, named := core.WorkspaceFrom(ctx); resolved.Scoped || !named {
		return ctx
	}
	return core.WithWorkspace(ctx, resolved.WorkspaceID)
}
