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

package metrics

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// metricRead is one metrics read as an adapter hands it to openMetricRead:
// the scope it names, what it reads of a project or environment, how it
// authorizes the resources it names alone, and how it judges its arguments.
// An adapter decodes its request into one and reads the scope openMetricRead
// answers; it never resolves a scope itself (w22/m1218).
type metricRead struct {
	// scope is the project, environment, region and resources the read
	// names.
	scope savedsearch.ScopeRequest
	// narrowed is what a scopeFirst read's parsed arguments make of scope,
	// when they narrow it (GraphQL's RESOURCE_TYPE, filterDocument and
	// replica selector); nil reads scope.
	narrowed *savedsearch.ScopeRequest
	// view reads a project's Service Metrics view: every resource its
	// project lists for one (loadProjectMetricsResources), which the read
	// filters itself.
	view bool
	// maxResources caps the resources the read reads (checkResourceCount).
	maxResources int
	// countRepeats counts a resource named alone twice twice, as Render's
	// bandwidth-sources does.
	countRepeats bool
	// keep is what a read of a whole project or environment reads of it.
	keep func(savedsearch.Resource) bool
	// named authorizes the resources a read names alone and answers the id
	// each of the scope's IDs resolves to, in their order, and the workspace
	// that holds them, refusing resources of two once each is found
	// (oneWorkspace); nil when the read authorizes each itself.
	named func(context.Context, savedsearch.ResolvedScope) ([]string, string, error)
	// parseErr is the first of the read's arguments that did not parse.
	parseErr error
	// arguments, when set, judges the arguments in parseErr's place, given
	// the scope's refusal (nil when the scope resolved): a read whose
	// argument checks depend on where the scope stands.
	arguments func(scopeErr error) error
	// judge refuses what a read of no resource refuses, on a read in
	// Render's order (argumentsBeforeResource); nil when nothing.
	judge func() error
	// scopeFirst is the order of bex's own reads, GraphQL's and
	// get_datastore_metrics': the scope and each resource it names refuse
	// before any argument, and a region beside resources alone after the
	// arguments (w34-routine/188). Every other read keeps Render's order,
	// argumentsBeforeResource.
	scopeFirst bool
}

// openMetricRead is the one place a metrics read, on REST, GraphQL and MCP
// alike, resolves its scope, authorizes it and judges its arguments, in the
// order the read keeps (metricRead.scopeFirst). It answers the scope to read,
// or the refusal the read answers before it reads anything.
func (s *Service) openMetricRead(ctx context.Context, read metricRead) (savedsearch.ResolvedScope, error) {
	resolved, err := s.loadMetricScope(ctx, read)
	if err == nil && !resolved.Scoped && read.named != nil {
		var ids []string
		if ids, resolved.WorkspaceID, err = read.named(ctx, resolved); err == nil {
			resolved.Named = make(map[string]string, len(ids))
			for i, name := range resolved.IDs {
				resolved.Named[name] = ids[i]
			}
			// A service named by its srv- id and by its name is read once
			// (w37/m923).
			resolved.IDs = savedsearch.Distinct(ids)
		}
	}
	if err == nil && !resolved.Scoped {
		err = read.checkResourceCount(resolved.IDs, read.scope.Resources, false)
	}
	if read.scopeFirst {
		if err != nil {
			return savedsearch.ResolvedScope{}, err
		}
		if err := read.argumentsErr(nil); err != nil {
			return savedsearch.ResolvedScope{}, err
		}
		return read.filter(resolved)
	}
	if err == nil {
		resolved, err = read.filter(resolved)
	}
	if err := argumentsBeforeResource(err, read.scope, read.argumentsErr(err), read.judge); err != nil {
		return savedsearch.ResolvedScope{}, err
	}
	return resolved, nil
}

// namedFilterTargets authorizes each resource a filters/application,
// filters/http or metricsFilters read names alone, as the filter discovery
// reads it (authorizeFilterTarget).
func (s *Service) namedFilterTargets(ctx context.Context, resolved savedsearch.ResolvedScope) ([]string, string, error) {
	return resolveNamed(core.WithAuditVerb(ctx, AuditVerbMetricsFilters), resolved.IDs, func(ctx context.Context, name string) (string, string, error) {
		target, err := s.authorizeFilterTarget(ctx, name)
		return target.resourceID, target.tenant, err
	})
}

// namedPathFilterTargets authorizes each service a filters/path read names
// alone. One finds does not keep, when it is set, answers as one that exists
// nowhere.
func (s *Service) namedPathFilterTargets(finds func(savedsearch.Resource) bool) func(context.Context, savedsearch.ResolvedScope) ([]string, string, error) {
	return func(ctx context.Context, resolved savedsearch.ResolvedScope) ([]string, string, error) {
		workspaces := make([]string, 0, len(resolved.IDs))
		for _, id := range resolved.IDs {
			app, err := s.AuthorizeAppAs(ctx, AuditVerbPathFilterSuggestions, core.RelCanViewActivity, id)
			if err != nil {
				return nil, "", err
			}
			if finds != nil && !finds(savedsearch.Resource{ID: id, Type: app.Spec.Type}) {
				return nil, "", core.ErrNotFound
			}
			workspaces = append(workspaces, app.Labels[core.LabelTenant])
		}
		workspace, err := oneWorkspace(workspaces, errPathServicesOfTwoWorkspaces)
		return resolved.IDs, workspace, err
	}
}

// Render's refusals of a /metrics read whose resources two workspaces hold,
// every one of which the caller may read: filters/path's, and every other
// read's (read live 2026-12-27, w6/429).
var (
	errResourcesOfTwoWorkspaces    = core.BadRequestSentence("querying metrics for multiple owners is not supported")
	errPathServicesOfTwoWorkspaces = core.BadRequestSentence("cannot query for services owned by more than one user or team")
)

// oneWorkspace is the workspace that holds every resource of a read, given
// each one's, or refusal when they name two. A resource that names none (the
// store is off) is in any.
func oneWorkspace(workspaces []string, refusal error) (string, error) {
	var one string
	for _, workspace := range workspaces {
		switch {
		case one == "":
			one = workspace
		case workspace != "" && workspace != one:
			return "", refusal
		}
	}
	return one, nil
}

// namedDatastores authorizes the datastores a read names alone as kind, or
// each as its id's prefix names it when kind is "" (namedDatastoreResources).
func (s *Service) namedDatastores(kind string) func(context.Context, savedsearch.ResolvedScope) ([]string, string, error) {
	return func(ctx context.Context, resolved savedsearch.ResolvedScope) ([]string, string, error) {
		return s.namedDatastoreResources(ctx, resolved, kind)
	}
}

// loadMetricScope is a read's scope before its arguments narrow it: the
// resources it names alone, their number and its shape judged, or a project
// or environment loaded, with every resource it lists, and authorized as a
// whole. A caller without can_view_activity on its workspace is refused
// outright (w9/m621): the read skips each resource it may not read, so a
// Billing member would otherwise read an empty answer where every other
// surface answers 403. A blank resource the read names alone is refused once
// either holds; one beside a project or environment is a resource the scope
// does not hold, refused in its place among the others (filter), as Render
// refuses it (read live 2026-12-23, w6/356).
func (s *Service) loadMetricScope(ctx context.Context, read metricRead) (savedsearch.ResolvedScope, error) {
	req := read.scope
	var (
		resolved savedsearch.ResolvedScope
		err      error
	)
	switch {
	case req.Refusal != nil:
		err = req.Refusal
	case read.view:
		resolved.Scoped = true
		resolved.WorkspaceID, resolved.Resources, err = s.loadProjectMetricsResources(ctx, req.Project)
	case req.RegionErr != nil && (req.Project != "" || req.Environment != ""):
		// Before the project or environment is looked up, as Render refuses
		// a region that names no one region (read live 2026-12-24, w6/384).
		err = req.RegionErr
	case req.Project != "" || req.Environment != "":
		resolved.Scoped = true
		resolved.WorkspaceID, resolved.Resources, err = s.loadMetricScopeResources(ctx, req.Project, req.Environment)
	default:
		if read.scopeFirst {
			req = savedsearch.ScopeRequest{Resources: req.Resources}
		}
		resolved, err = savedsearch.ResolveScope(ctx, nil, req, read.policy())
	}
	if err == nil && !resolved.Scoped && slices.Contains(req.Resources, "") {
		err = errBlankResource
	}
	return resolved, err
}

// filter is what read keeps of its loaded scope: what a project or
// environment keeps of its resources by region, narrowing, the resources
// named and keep (savedsearch.FilterScope); on a scopeFirst read of resources
// alone, the refusal of a region beside them, and the resources its arguments
// name in their place (GraphQL's CUSTOM replication selector names a read
// replica of the Postgres the scope named).
func (read metricRead) filter(resolved savedsearch.ResolvedScope) (savedsearch.ResolvedScope, error) {
	req := read.scope
	if read.narrowed != nil {
		req = *read.narrowed
	}
	switch {
	case read.view:
		return resolved, nil
	case resolved.Scoped:
		scoped, err := savedsearch.FilterScope(resolved.WorkspaceID, resolved.Resources, req, read.policy())
		if err != nil {
			return scoped, err
		}
		return scoped, read.checkResourceCount(scoped.IDs, req.Resources, true)
	case read.scopeFirst && req.Region != "":
		return savedsearch.ResolvedScope{}, savedsearch.ErrMetricsRegionAlone
	case !slices.Equal(req.Resources, read.scope.Resources):
		resolved.IDs = req.Resources
	}
	return resolved, nil
}

// policy is how savedsearch resolves the read's scope. It caps nothing:
// Render looks up every resource a read names before it counts them
// (checkResourceCount).
func (read metricRead) policy() savedsearch.ScopePolicy {
	return savedsearch.ScopePolicy{Keep: read.keep}
}

// checkResourceCount refuses a read of more than maxResources resources,
// called once every resource it names is found, so a missing one answers its
// 404 whatever their number, as Render's do (read live 2026-12-25, w6/418).
// ids are the resources read and named the values sent. A project or
// environment counts every value named beside it, repeats included, else
// every resource it keeps, in Render's `too many resources in scope (max 50,
// got 51)`; resources named alone count once each (countRepeats aside), in
// bandwidth-sources' `too many resources requested (max 30, got 31)`.
func (read metricRead) checkResourceCount(ids, named []string, scoped bool) error {
	count := len(ids)
	if (scoped || read.countRepeats) && len(named) > 0 {
		count = len(named)
	}
	if read.maxResources <= 0 || count <= read.maxResources {
		return nil
	}
	where := "requested"
	if scoped && !read.countRepeats {
		where = "in scope"
	}
	return core.NewBadRequestError(
		savedsearch.TooManyResourcesCode,
		fmt.Sprintf("too many resources %s (max %d, got %d)", where, read.maxResources, count),
		map[string]any{"resources": count, "maxResources": read.maxResources},
	)
}

func (read metricRead) argumentsErr(scopeErr error) error {
	if read.arguments == nil {
		return read.parseErr
	}
	return read.arguments(scopeErr)
}

// argumentsBeforeResource is the refusal a read in Render's order answers
// before it reads, given scopeErr from resolving and authorizing its scope and
// parseErr from parsing its parameters (nil when the read may go on). Render
// judges a read's arguments before it looks up the resources the read names,
// and after the project or environment it names (read live 2026-12-22,
// w6/329): a resource that does not exist, or that the caller may not read,
// gives way to a refusal of the arguments. Such a refusal is the same for
// every resource, so it tells the caller nothing about the one named, and the
// scope has already been authorized, so a denied caller has left its denied
// row. Resources of two workspaces are refused in the same place, once every
// one is found (read live 2026-12-27, w6/429).
//
// parseErr, a parameter that did not parse, answers first on any scope, as
// Render's does, a scope that names nothing or a region alone included
// (savedsearch.IsScopeMissing, read live 2026-12-22, w6/337), and a region
// that names no one region (ScopeRequest.RegionErr, w6/384) or no one project
// or environment (ScopeRequest.Refusal, w6/539). judge refuses what a read of
// no resource refuses (the window, the step, the percentiles, the filters), on
// a read that names its resources alone. Any other refusal that is not a 404
// or 403 (a scope too large, a store that is down) stands.
func argumentsBeforeResource(scopeErr error, scope savedsearch.ScopeRequest, parseErr error, judge func() error) error {
	if scopeErr == nil {
		return parseErr
	}
	// A project or environment it cannot find reads as its 404 does, an
	// environment outside the project included (savedsearch.ScopeNotFound).
	var lost *savedsearch.ScopeNotFound
	unread := unreadable(scopeErr) || errors.As(scopeErr, &lost) || errors.Is(scopeErr, errResourcesOfTwoWorkspaces)
	if parseErr != nil && (unread || savedsearch.IsScopeMissing(scopeErr) || errors.Is(scopeErr, scope.RegionErr) || errors.Is(scopeErr, scope.Refusal)) {
		return parseErr
	}
	if !unread || scope.Project != "" || scope.Environment != "" || judge == nil {
		return scopeErr
	}
	if err := judge(); err != nil {
		return err
	}
	return scopeErr
}
