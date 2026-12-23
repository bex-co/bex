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
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// A sandbox's output (w1/m757, ADR104 § Sandbox logs). Render's list-logs
// takes a sandbox group as its `resource` ("the id of a server, cronjob, job,
// postgres, redis, workflow, or sandbox group") and narrows it with `sandbox`
// ("Filter logs by sandbox ID"). The exec wrapper copies each command's
// output to the sandbox container's log, and the shipper keeps those lines
// under the workspace's sandbox namespace and the sandbox's own id
// (log-shipper.yaml, render_sandbox_logs). A read resolves the group's
// sandboxes through the sandbox service's history authorization and selects
// only the namespace and ids that answers.

// LogTypeSandbox is a sandbox line's type, Render's (its log explorer's
// `sandbox` log type), and the only type a sandbox group carries.
const LogTypeSandbox = "sandbox"

// LabelSandbox is a sandbox line's sandbox id: Render's `sandbox` log label
// and the shipper's stream label.
const LabelSandbox = "sandbox"

// SandboxLogQuery asks the sandbox service which sandboxes one sandbox group
// read may return; see SandboxLogSource.
type SandboxLogQuery struct {
	Group     string
	Sandboxes []string
	// Since and Until bound a read that names no sandbox: only the sandboxes
	// that existed then can have lines in it.
	Since, Until time.Time
	// Fresh re-asks the caller's relation uncached (a tail's watchdog).
	Fresh bool
}

// SandboxLogScopesQuery asks the sandbox service to authorize a set of sandbox
// groups and partition a named sandbox selection across them; see
// SandboxLogSource.
type SandboxLogScopesQuery struct {
	Groups    []string
	Sandboxes []string
	Fresh     bool
}

// SandboxLogScope is the sandbox service's answer: the group id (populated on
// multi-group resolution), the group's workspace, its sandbox namespace and
// the public ids of the sandboxes to read.
type SandboxLogScope struct {
	Group     string
	Workspace string
	Namespace string
	Sandboxes []string
}

// SandboxLogSource resolves a sandbox group read as a read of the
// sandboxes' execution history: a group or sandbox the caller may not read
// answers the not-found an unknown id answers. The sandbox service
// implements it (wired in api/server.go).
type SandboxLogSource interface {
	SandboxLogWorkspace(ctx context.Context, group string) (SandboxLogScope, error)
	SandboxLogScope(ctx context.Context, q SandboxLogQuery) (SandboxLogScope, error)
	SandboxLogScopes(ctx context.Context, q SandboxLogScopesQuery) ([]SandboxLogScope, error)
}

// sandboxLogLabels are the labels a sandbox line carries for discovery: its
// level and its type.
var sandboxLogLabels = []string{LabelLevel, LabelType}

func isSandboxGroupResource(resource string) bool {
	kind, ok := ids.KindOf(resource)
	return ok && kind == ids.SandboxGroup
}

// sandboxFilters pins a sandbox read's contract: time range, direction,
// text, level, limit and `sandbox`. A sandbox line has no instance, request
// fields or build, and its one type is `sandbox`; each is refused by name,
// never ignored, and so is a type that names no line.
func (q LogQuery) sandboxFilters() error {
	if len(q.Instance) > 0 || q.Deploy != "" || len(q.Build) > 0 || len(q.requestFilters()) > 0 {
		return fmt.Errorf("%w: sandbox logs support the text, time range, direction, level, limit and sandbox filters", core.ErrBadRequest)
	}
	if q.noType {
		return fmt.Errorf("%w: a sandbox group's logs are of type %s", core.ErrBadRequest, LogTypeSandbox)
	}
	for _, t := range q.Types {
		if t != LogTypeSandbox {
			return fmt.Errorf("%w: a sandbox group's logs are of type %s, not %q", core.ErrBadRequest, LogTypeSandbox, t)
		}
	}
	return nil
}

// refuseSandboxFilters refuses, on any other resource, what only a sandbox
// group carries: the `sandbox` filter and the sandbox type. Either would
// otherwise select nothing, or widen an app read to its app lines. Callers
// run it after authorizing the named resource, so a caller who may not read
// it reads the authz refusal, never this argument's 400.
func (q LogQuery) refuseSandboxFilters() error {
	if len(q.Sandbox) > 0 {
		return fmt.Errorf("%w: the sandbox filter applies to a sandbox group resource (sbg-)", core.ErrBadRequest)
	}
	if slices.Contains(q.Types, LogTypeSandbox) {
		return fmt.Errorf("%w: log type %s applies to a sandbox group resource (sbg-)", core.ErrBadRequest, LogTypeSandbox)
	}
	return nil
}

// checkSandboxResources enforces the sandbox group key grants ahead of any
// sandbox-specific resource or filter refusal, refuses a sandbox group read
// beside another kind of resource, and refuses the `sandbox` filter or type
// without a group: a request reads sandbox groups alone, so every resource
// answers to one contract.
func (s *Service) checkSandboxResources(ctx context.Context, resources []string, q LogQuery) error {
	groups := 0
	for _, r := range resources {
		if isSandboxGroupResource(r) {
			groups++
		}
	}
	if groups == 0 {
		return q.refuseSandboxFilters()
	}
	if err := s.requireSandboxLogsGrant(ctx); err != nil {
		return err
	}
	if groups < len(resources) {
		return fmt.Errorf("%w: a sandbox group's logs are read on their own, without services, Postgres or Key Value", core.ErrBadRequest)
	}
	return nil
}

// checkSandboxShape is the adapters' upfront sandbox check: a read naming a
// sandbox group gets checkSandboxResources' grant and mixing refusals before
// any read; a read naming none needs neither here, because each resource's
// verb refuses the sandbox filters after authorizing that resource — so an
// unauthorized caller reads the authz refusal, never the argument's 400. An
// empty (scoped) read has no verb to refuse them, so it refuses here, after
// the scope already resolved it.
func (s *Service) checkSandboxShape(ctx context.Context, resources []string, q LogQuery) error {
	if slices.ContainsFunc(resources, isSandboxGroupResource) {
		return s.checkSandboxResources(ctx, resources, q)
	}
	if len(resources) == 0 {
		return q.refuseSandboxFilters()
	}
	return nil
}

// resolveSandboxSelection partitions a named `sandbox` filter once across
// multiple authorized sandbox groups (w36/m1047). Every requested group is
// authorized and every distinct named sandbox ID must match a visible member
// of one of them; any unknown, hidden, or out-of-scope ID returns the same
// SANDBOX_NOT_FOUND that a single-group read returns, before any store read or
// subscription admission runs. Groups with zero matched members are kept as
// empty entries in q.sandboxPartition (never widening to an unfiltered read)
// and omitted from the returned active resource list.
//
// Non-sandbox reads, unfiltered group reads (len(q.Sandbox) == 0), and
// single-group reads pass through unchanged (deduplicating repeated group IDs).
func (s *Service) resolveSandboxSelection(ctx context.Context, resources []string, q LogQuery) ([]string, LogQuery, error) {
	if len(resources) == 0 || !slices.ContainsFunc(resources, isSandboxGroupResource) {
		return resources, q, nil
	}
	groups := savedsearch.Distinct(resources)
	if err := s.checkSandboxResources(ctx, groups, q); err != nil {
		return nil, q, err
	}
	if len(q.Sandbox) == 0 {
		return groups, q, nil
	}
	if q.sandboxPartition != nil {
		active := make([]string, 0, len(groups))
		for _, g := range groups {
			if len(q.sandboxPartition[g].Sandboxes) > 0 {
				active = append(active, g)
			}
		}
		return active, q, nil
	}
	if len(groups) == 1 {
		return groups, q, nil
	}
	if err := q.validate(); err != nil {
		return nil, q, err
	}
	if err := q.sandboxFilters(); err != nil {
		return nil, q, err
	}
	if s.Sandboxes == nil {
		return nil, q, core.ErrSandboxesUnavailable
	}
	scopes, err := s.Sandboxes.SandboxLogScopes(ctx, SandboxLogScopesQuery{
		Groups:    groups,
		Sandboxes: q.Sandbox,
	})
	if err != nil {
		return nil, q, err
	}
	partition := make(map[string]SandboxLogScope, len(scopes))
	active := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		partition[sc.Group] = sc
		if len(sc.Sandboxes) > 0 {
			active = append(active, sc.Group)
		}
	}
	q.sandboxPartition = partition
	return active, q, nil
}

// sandboxTarget opens every sandbox group read (history, label discovery and
// the live tail): the key's grant, the filters, group authorization and
// workspace resolution, retention floor clamping, then member resolution, so
// missing grants fail before sandbox-specific filter errors, log permissions
// fail before listing, and sandboxes ending before retention never count
// against maxLogResources.
func (s *Service) sandboxTarget(ctx context.Context, q *LogQuery) (tailTarget, error) {
	group := q.App
	if err := s.requireSandboxLogsGrant(ctx); err != nil {
		return tailTarget{}, err
	}
	if err := q.validate(); err != nil {
		return tailTarget{}, err
	}
	if err := q.sandboxFilters(); err != nil {
		return tailTarget{}, err
	}
	if s.Sandboxes == nil {
		return tailTarget{}, core.ErrSandboxesUnavailable
	}
	if q.sandboxResolved {
		if err := s.scopeToRetention(ctx, q.sandboxScope.Workspace, q, false); err != nil {
			return tailTarget{}, err
		}
		q.App, q.sandboxes, q.Types = "", slices.Clone(q.sandboxScope.Sandboxes), nil
		return tailTarget{resource: group, workspace: q.sandboxScope.Workspace, namespace: q.sandboxScope.Namespace}, nil
	}
	// Resolve the group's workspace and apply its plan retention floor before
	// listing members whenever the query can reach past the shortest retention
	// window, so pre-retention sandboxes never count against maxLogResources.
	if q.mayReachPastFloor(time.Now(), false) {
		wsScope, err := s.Sandboxes.SandboxLogWorkspace(ctx, group)
		if err != nil {
			return tailTarget{}, err
		}
		if err := s.scopeToRetention(ctx, wsScope.Workspace, q, false); err != nil {
			return tailTarget{}, err
		}
		if since := q.readFrom(); len(q.Sandbox) == 0 && !since.IsZero() && !q.End.IsZero() && q.End.Before(since) {
			q.App, q.sandboxes, q.Types = "", []string{}, nil
			return tailTarget{resource: group, workspace: wsScope.Workspace, namespace: wsScope.Namespace}, nil
		}
	}
	scope, err := s.Sandboxes.SandboxLogScope(ctx, SandboxLogQuery{
		Group: group, Sandboxes: q.Sandbox, Since: q.readFrom(), Until: q.End,
	})
	if err != nil {
		return tailTarget{}, err
	}
	// A group-wide read selects at most a log read's resources; a read naming
	// its sandboxes is bounded by the request instead.
	if len(q.Sandbox) == 0 {
		if err := checkSandboxCountLimit(len(scope.Sandboxes)); err != nil {
			return tailTarget{}, err
		}
	}
	q.App, q.sandboxes, q.Types = "", scope.Sandboxes, nil
	return tailTarget{resource: group, workspace: scope.Workspace, namespace: scope.Namespace}, nil
}

// checkSandboxCountLimit applies Render's 100-resource cap to one unfiltered
// sandbox group selection, both at initial read and on every live tail refresh.
func checkSandboxCountLimit(n int) error {
	if n > maxLogResources {
		return core.NewBadRequestError(savedsearch.TooManyResourcesCode,
			fmt.Sprintf("the sandbox group had %d sandboxes in this time range; at most %d are read at once — provide sandbox to narrow the query", n, maxLogResources),
			map[string]any{"sandboxes": n, "maxSandboxes": maxLogResources})
	}
	return nil
}

// requireSandboxLogsGrant is a scoped key's part of a sandbox group read: View
// service logs and View execution history, both (key_permission_ops.go).
func (s *Service) requireSandboxLogsGrant(ctx context.Context) error {
	return s.RequireKeyGrant(ctx, core.KeyMonitoringLogs, core.KeySandboxesHistory)
}

// sandboxGroupWorkspace authorizes a read of group's logs and answers its
// workspace without listing group members (used by LogRetention).
func (s *Service) sandboxGroupWorkspace(ctx context.Context, group string) (string, error) {
	if err := s.requireSandboxLogsGrant(ctx); err != nil {
		return "", err
	}
	if s.Sandboxes == nil {
		return "", core.ErrSandboxesUnavailable
	}
	scope, err := s.Sandboxes.SandboxLogWorkspace(ctx, group)
	return scope.Workspace, err
}

// sandboxTailTarget resolves a sandbox group live tail's target, defaulting an
// omitted lower bound to the moment the tail opens so subscription admission
// and the stream itself evaluate the same window and sandbox selection.
func (s *Service) sandboxTailTarget(ctx context.Context, q *LogQuery) (tailTarget, error) {
	if q.Since.IsZero() {
		q.Since = time.Now().Add(-time.Second)
	}
	return s.sandboxTarget(ctx, q)
}

// sandboxSubscriptionWorkspace validates a sandbox group subscription's grant,
// filters, group, selected sandboxes (or retention-clamped window count), and
// log store availability before acquiring a slot or writing streaming headers.
func (s *Service) sandboxSubscriptionWorkspace(ctx context.Context, q LogQuery) (string, error) {
	target, err := s.sandboxTailTarget(ctx, &q)
	if err != nil {
		return "", err
	}
	if s.History == nil {
		return "", core.ErrLogStoreUnavailable
	}
	return target.workspace, nil
}

// querySandboxLogs is a sandbox group's history read: the store is the only
// source (the lines are the wrapper's copies, not the container's whole log).
func (s *Service) querySandboxLogs(ctx context.Context, q LogQuery) ([]LogEntry, error) {
	target, err := s.sandboxTarget(ctx, &q)
	if err != nil {
		return nil, err
	}
	if len(q.sandboxes) == 0 {
		return []LogEntry{}, nil
	}
	if s.History == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	entries, err := s.History(ctx, target.namespace, q.normalized())
	return labelHistory(entries, err, target.resource)
}

// sandboxLogLabelValues discovers a sandbox group's type values; its level
// answers Render's fixed list (renderListedValues), as every resource's does.
// The label is judged after the key's grant and before the group resolves,
// as sandboxTarget judges the filters, so an unsupported label reads the same
// 400 whether the group exists or not (w34-routine/452); the refusal names
// the labels a group carries, never the one sent.
func (s *Service) sandboxLogLabelValues(ctx context.Context, label string, q LogQuery) ([]string, error) {
	if err := s.requireSandboxLogsGrant(ctx); err != nil {
		return nil, err
	}
	if !slices.Contains(sandboxLogLabels, label) {
		return nil, fmt.Errorf("%w: label must be one of %s for a sandbox group (sbg-)", core.ErrBadRequest, strings.Join(sandboxLogLabels, "|"))
	}
	target, err := s.sandboxTarget(ctx, &q)
	if err != nil {
		return nil, err
	}
	if listed, ok := listedValues(label); ok {
		return listed, nil
	}
	if len(q.sandboxes) == 0 {
		return []string{}, nil
	}
	if s.LabelValues == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	values, err := s.LabelValues(ctx, target.namespace, label, q.normalized())
	if err != nil {
		return nil, err
	}
	return slices.Compact(slices.Sorted(slices.Values(values))), nil
}

// followSandboxLogs is a sandbox group's live tail. Its lines exist only in
// the store, so it polls the store as the request-line producer does
// (pollRequestLogs), every RequestPollInterval from its window's start or
// the moment it opened. A tail with no sandbox named picks up the group's
// new sandboxes at each authorization tick. The watchdog re-reads the key's
// grant and re-resolves the group and its sandboxes uncached, so a revoked
// membership or key, a sandbox the boundary now hides and a deleted group
// each end the tail within one interval.
// drainStoreTail is one poll of a store-backed tail (a sandbox group's, a
// one-off job's): the lines since cursor, up to ten pages, each emitted once
// and labeled with resource. It reads no further back than a minute, and a
// store error is left for the next poll, as the request poll does.
func (s *Service) drainStoreTail(ctx context.Context, namespace, resource string, pq LogQuery, cursor *requestCursor, emit func(LogEntry) error) error {
	for range 10 {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		pq.Since = cursor.at
		if floor := time.Now().Add(-time.Minute); pq.Since.Before(floor) {
			pq.Since = floor
		}
		entries, err := s.History(ctx, namespace, pq)
		if err != nil {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			return nil
		}
		fresh := 0
		for _, e := range setLogResource(entries, resource) {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if !cursor.admit(e) {
				continue
			}
			fresh++
			if err := emit(e); err != nil {
				return err
			}
		}
		if len(entries) < int(pq.Limit) || fresh == 0 {
			return nil
		}
	}
	return nil
}

func (s *Service) followSandboxLogs(ctx context.Context, q LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	named := q.Sandbox
	resolved := q.sandboxResolved
	// Keep admission/initial-read memoization strictly local to sandboxTailTarget;
	// the live stream and its watchdog ticks run unmemoized (w36/008).
	target, err := s.sandboxTailTarget(core.WithRequestMemo(ctx), &q)
	if err != nil {
		return err
	}
	if s.History == nil {
		return core.ErrLogStoreUnavailable
	}
	if resolved && len(named) == 0 {
		return nil
	}
	pq := q.normalized()
	pq.Direction, pq.Limit, pq.End = DirectionForward, maxLogLimit, time.Time{}
	sandboxes := make(chan []string, 1)
	recheck := func(ctx context.Context) error {
		scope, err := s.Sandboxes.SandboxLogScope(ctx, SandboxLogQuery{
			Group: target.resource, Sandboxes: named, Since: time.Now().Add(-time.Minute), Fresh: true,
		})
		if err != nil {
			return err
		}
		if !resolved && len(named) == 0 {
			if err := checkSandboxCountLimit(len(scope.Sandboxes)); err != nil {
				return err
			}
			select {
			case <-sandboxes:
			default:
			}
			sandboxes <- scope.Sandboxes
		}
		return nil
	}
	liveCtx := core.WithoutRequestMemo(ctx)
	ctx, stopWatchdog := core.WithRevalidation(liveCtx, s.revalidateInterval(), func(ctx context.Context) error {
		if err := s.requireSandboxLogsGrant(ctx); err != nil {
			return err
		}
		return recheck(ctx)
	})
	defer stopWatchdog()

	cursor := &requestCursor{at: q.Since, seen: map[string]struct{}{}}
	applyLatest := func() {
		select {
		case latest := <-sandboxes:
			pq.sandboxes = latest
		default:
		}
	}
	poll := func() error {
		applyLatest()
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if len(pq.sandboxes) == 0 {
			return nil
		}
		return s.drainStoreTail(ctx, target.namespace, target.resource, pq, cursor, emit)
	}
	if err := poll(); err != nil {
		return err
	}
	ticker := time.NewTicker(s.requestPollInterval())
	defer ticker.Stop()
	beat := time.NewTicker(s.tailHeartbeatInterval())
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case latest := <-sandboxes:
			pq.sandboxes = latest
		case <-ticker.C:
			if err := poll(); err != nil {
				return err
			}
		case <-beat.C:
			if heartbeat != nil {
				if err := heartbeat(); err != nil {
					return err
				}
			}
		}
	}
}
