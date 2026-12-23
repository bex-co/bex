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
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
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

// storeTailSince is where a store-backed tail of q's window begins: its
// startTime or Last-Event-ID, clamped to BEX_MAX_QUERY_HOURS as a history
// read's start is. With neither it begins when it opens (one second back for
// clock skew, w8/288), or, with an endTime alone, where a history read does.
func (s *Service) storeTailSince(q LogQuery) time.Time {
	now := time.Now()
	switch {
	case !q.Since.IsZero():
		return core.CapQueryStart(s.MaxQueryHours, now, q.Since, q.End)
	case q.End.IsZero():
		return now.Add(-time.Second)
	default:
		return defaultWindowStart(q.End, now)
	}
}

// sandboxTailTarget resolves a sandbox group live tail's target from
// storeTailSince, so subscription admission and the stream itself evaluate the
// same window and sandbox selection.
func (s *Service) sandboxTailTarget(ctx context.Context, q *LogQuery) (tailTarget, error) {
	q.Since = s.storeTailSince(*q)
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

const (
	// storeTailMaxPages is how many pages one poll of a store-backed tail
	// reads; a longer backlog continues at the next poll.
	storeTailMaxPages = 10
	// storeTailOverlap is how much of what it has read a caught-up tail reads
	// again at each poll, for lines the shipper had not stored yet.
	storeTailOverlap = time.Minute
)

// storeTailState is the position of a store-backed tail (a sandbox group's, a
// one-off job's) in its window (w36/m1045). The tail reads from start, the
// latest of the caller's startTime, its Last-Event-ID and the plan's retention
// floor, through the caller's inclusive end, or on without one.
type storeTailState struct {
	start, end time.Time
	cursor     requestCursor
	// scanFrom is where the store may still hold unread lines whatever the
	// cursor says: a span read whole and found empty moves it too.
	scanFrom time.Time
	// membersSince is recheckSince's answer: the poll writes it, and the
	// watchdog reads it from its own goroutine.
	membersSince atomic.Pointer[time.Time]
}

// newStoreTailState is q's tail at its window's start, and the query each of its
// polls sends.
func newStoreTailState(q LogQuery) (LogQuery, *storeTailState) {
	pq := q.normalized()
	pq.Direction, pq.Limit = DirectionForward, maxLogLimit
	start := q.readFrom()
	st := &storeTailState{start: start, end: q.End, scanFrom: start, cursor: requestCursor{at: start, seen: map[string]struct{}{}}}
	st.setMembersSince(start)
	return pq, st
}

// next is where the tail's next read starts.
func (st *storeTailState) next() time.Time { return later(st.cursor.at, st.scanFrom) }

// ended reports whether at lies past the caller's inclusive end.
func (st *storeTailState) ended(at time.Time) bool { return !st.end.IsZero() && at.After(st.end) }

// settle records a read, begun at readAt, that covered every line before edge.
// Later reads start there, or storeTailOverlap before readAt when that is
// earlier, so a caught-up tail's polls stay that short and the first one after
// a store outage still reads all of it.
func (st *storeTailState) settle(edge, readAt time.Time) {
	st.scanFrom = later(st.scanFrom, earlier(edge, readAt.Add(-storeTailOverlap)))
	st.setMembersSince(st.scanFrom)
}

func (st *storeTailState) setMembersSince(at time.Time) {
	if st.ended(at) {
		// Never an inverted window, unless the floor left the tail none.
		at = later(st.start, st.end)
	}
	st.membersSince.Store(&at)
}

// recheckSince is the lower bound of a sandbox group's membership refresh: a
// sandbox that ended before the tail's position has no line left to read, and
// one that ended after it stays until its lines are.
func (st *storeTailState) recheckSince() time.Time { return *st.membersSince.Load() }

// drainStoreTail is one poll of a store-backed tail: up to storeTailMaxPages
// pages from st's position, each line emitted once and labeled with resource.
// It reports whether the backlog is longer than that. The next poll continues
// from there, as it does where a scan ran out of time or the store failed.
func (s *Service) drainStoreTail(ctx context.Context, namespace, resource string, pq LogQuery, st *storeTailState, emit func(LogEntry) error) (behind bool, err error) {
	for range storeTailMaxPages {
		if ctx.Err() != nil {
			return false, context.Cause(ctx)
		}
		pq.Since = st.next()
		if st.ended(pq.Since) {
			return false, nil
		}
		readAt := time.Now()
		entries, err := s.History(ctx, namespace, pq)
		var partial *ScanIncompleteError
		if errors.As(err, &partial) {
			entries = partial.Entries
		} else if err != nil {
			if ctx.Err() != nil {
				return false, context.Cause(ctx)
			}
			return false, nil
		}
		fresh := 0
		for _, e := range setLogResource(entries, resource) {
			if ctx.Err() != nil {
				return false, context.Cause(ctx)
			}
			ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
			if err != nil || st.ended(ts) || !st.cursor.admitAt(ts, e) {
				continue
			}
			fresh++
			if err := emit(e); err != nil {
				return false, err
			}
		}
		switch {
		case partial != nil:
			st.settle(partial.ScannedTo, readAt)
			return false, nil
		case len(entries) < int(pq.Limit):
			st.settle(readAt, readAt)
			return false, nil
		case fresh == 0:
			// A page full of one instant's lines, all sent before: only a read
			// past that instant can find more.
			st.scanFrom = st.next().Add(time.Nanosecond)
		}
	}
	st.setMembersSince(st.next())
	return true, nil
}

// runStoreTail polls a store-backed tail when it opens, again at once while
// it is behind, and then every RequestPollInterval, and writes its keepalives,
// until ctx ends or a callback fails.
func (s *Service) runStoreTail(ctx context.Context, poll func() (behind bool, err error), heartbeat func() error) error {
	next := time.NewTimer(0)
	defer next.Stop()
	beat := time.NewTicker(s.tailHeartbeatInterval())
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-next.C:
			behind, err := poll()
			if err != nil {
				return err
			}
			wait := s.requestPollInterval()
			if behind {
				wait = 0
			}
			next.Reset(wait)
		case <-beat.C:
			if heartbeat != nil {
				if err := heartbeat(); err != nil {
					return err
				}
			}
		}
	}
}

// followSandboxLogs is a sandbox group's live tail. Its lines exist only in
// the store, so it reads its window from there and then polls it, as a one-off
// job's tail does. A tail with no sandbox named follows the group's sandboxes
// of its window, refreshed at each authorization tick. The watchdog re-reads
// the key's grant and re-resolves the group and its sandboxes uncached, so a
// revoked membership or key, a sandbox the boundary now hides and a deleted
// group each end the tail within one interval.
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
	pq, st := newStoreTailState(q)
	sandboxes := make(chan []string, 1)
	recheck := func(ctx context.Context) error {
		scope, err := s.Sandboxes.SandboxLogScope(ctx, SandboxLogQuery{
			Group: target.resource, Sandboxes: named, Since: st.recheckSince(), Until: q.End, Fresh: true,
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

	return s.runStoreTail(ctx, func() (bool, error) {
		select {
		case latest := <-sandboxes:
			pq.sandboxes = latest
		default:
		}
		if len(pq.sandboxes) == 0 {
			// No sandbox, so no line: the tail is up to date.
			now := time.Now()
			st.settle(now, now)
			return false, nil
		}
		return s.drainStoreTail(ctx, target.namespace, target.resource, pq, st, emit)
	}, heartbeat)
}
