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
	"maps"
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

// sandboxLogLabels are the labels of Render's documented six a sandbox line
// carries for discovery: its level and its type.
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
// service logs and View execution history, both (the api package's apiActions).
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
		return now.Add(-storeTailSkew)
	default:
		return defaultWindowStart(now)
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

// sandboxLogLabelValues discovers a sandbox group's type and sandbox values;
// its level answers Render's fixed list (renderListedValues), as every
// resource's does, and the other labels Render's read takes beyond its six
// (valueLabels) list nothing, a sandbox line carrying no build, path, task or
// text. The label is judged after the key's grant and before the group
// resolves, as sandboxTarget judges the filters, so an unsupported label
// reads the same 400 whether the group exists or not (w34-routine/452); the
// refusal of one of Render's six names the labels a group carries, never the
// one sent. Its type values come by day (labelValue), its sandboxes sorted.
func (s *Service) sandboxLogLabelValues(ctx context.Context, label string, q LogQuery) ([]labelValue, error) {
	if err := s.requireSandboxLogsGrant(ctx); err != nil {
		return nil, err
	}
	if slices.Contains(DiscoverableLabels, label) && !slices.Contains(sandboxLogLabels, label) {
		return nil, fmt.Errorf("%w: label must be one of %s for a sandbox group (sbg-)", core.ErrBadRequest, strings.Join(sandboxLogLabels, "|"))
	}
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	target, err := s.sandboxTarget(ctx, &q)
	if err != nil {
		return nil, err
	}
	if _, ok := listedValues(label); ok {
		return nil, nil // orderedValues answers its fixed list
	}
	if len(q.sandboxes) == 0 || (label != LabelType && label != LabelSandbox) {
		return nil, nil
	}
	if s.LabelValues == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	return s.readValues(ctx, target.namespace, label, q.valuesQuery())
}

const (
	// storeTailMaxPages is how many pages one poll of a store-backed tail
	// reads; a longer backlog continues at the next poll.
	storeTailMaxPages = 10
	// storeTailOverlap is how much of what it has read a caught-up tail reads
	// again at each poll, for lines the shipper had not stored yet.
	storeTailOverlap = time.Minute
	// storeTailOverlapLines shortens that for a busy sandbox group to the last
	// lines sent, so a poll keeps most of its pages for new ones.
	storeTailOverlapLines = 2 * maxLogLimit
	// storeTailSkew is how far back "now" is taken where a clock other than
	// bex-api's stamped what is compared with it (w8/288).
	storeTailSkew = time.Second
	// storeTailLateWindow is how long after a store outage its lines may still
	// arrive: the shipper retries a refused push with a backoff of up to five
	// minutes (docs/ADR010-observability.md, "Buffering limits").
	storeTailLateWindow = 6 * time.Minute
)

// storeTailState is the position of a store-backed tail (a sandbox group's, a
// one-off job's, a service's request lines') in its window (w36/m1045). The
// tail reads from the latest of the caller's startTime, its Last-Event-ID and
// the plan's retention floor, through the caller's inclusive end, or on without
// one.
type storeTailState struct {
	// query is what each page sends, but for its Since. Its End is the tail's.
	query LogQuery
	// cursors is what was sent of each sandbox the tail reads, by id, or of the
	// job, under "". A source's lines reach the store in the order it wrote
	// them, but two sandboxes' do not, so no sandbox's line moves another's
	// cursor (w36/m1046). A tail of request lines has none.
	cursors map[string]*requestCursor
	// sent is what a tail of request lines sent of the span it still reads
	// again: each line's identity and time. Nil for any other tail. Several
	// Traefik pods write one instance's request lines and each ships its own,
	// so a line can reach the store after newer ones of the same instance, and
	// a cursor would take it for sent.
	sent map[string]time.Time
	// scanFrom is where the store may still hold unread lines whatever the
	// cursors say: a span read whole and found empty moves it too.
	scanFrom time.Time
	// covered is the end of what has been read: every line before it that the
	// store held then.
	covered time.Time
	// recent holds the times of the last storeTailOverlapLines lines sent.
	recent []time.Time
	// newest is the newest line read. failing says the last read failed.
	newest  time.Time
	failing bool
	// Until lateUntil the store may still receive an outage's lines, none of them
	// older than lateFrom.
	lateFrom, lateUntil time.Time
}

// newStoreTailState is a tail of sources at the start of q's window.
func newStoreTailState(q LogQuery, sources ...string) *storeTailState {
	start := q.readFrom()
	st := &storeTailState{query: q.normalized(), scanFrom: start, cursors: make(map[string]*requestCursor, len(sources))}
	st.query.Direction, st.query.Limit = DirectionForward, maxLogLimit
	for _, id := range sources {
		st.cursors[id] = newRequestCursor(start)
	}
	return st
}

// newRequestTailState is a tail of q's request lines, opened at now. Without a
// start to replay from it begins storeTailOverlap back, or at its requestsFrom
// when that is earlier.
func newRequestTailState(q LogQuery, now time.Time) *storeTailState {
	st := newStoreTailState(q)
	st.sent = map[string]time.Time{}
	from := st.scanFrom
	if q.Since.IsZero() || q.noReplay {
		back := now.Add(-storeTailOverlap)
		if !q.requestsFrom.IsZero() {
			back = earlier(back, q.requestsFrom)
		}
		from = later(from, back)
	}
	st.skipTo(from)
	return st
}

// failed records a read from from on, begun at readAt, that the store did not
// answer.
func (st *storeTailState) failed(from, readAt time.Time) {
	if !st.failing && !readAt.Before(st.lateUntil) {
		st.lateFrom = later(from, readAt.Add(-requestTailMaxAge))
	}
	st.failing = true
}

// answered records a read begun at readAt that the store answered.
func (st *storeTailState) answered(readAt time.Time) {
	if st.failing {
		st.failing, st.lateUntil = false, readAt.Add(storeTailLateWindow)
	}
}

// skipTo moves the tail past everything before at, read or not.
func (st *storeTailState) skipTo(at time.Time) {
	st.scanFrom, st.covered = later(st.scanFrom, at), later(st.covered, at)
}

// next is where the tail's next read starts: at the cursor furthest behind,
// but never before scanFrom, where a tail of request lines starts.
func (st *storeTailState) next() time.Time {
	var behind time.Time
	for _, c := range st.cursors {
		if behind.IsZero() || c.at.Before(behind) {
			behind = c.at
		}
	}
	return later(st.scanFrom, behind)
}

// ended reports whether at lies past the tail's inclusive end.
func (st *storeTailState) ended(at time.Time) bool {
	return !st.query.End.IsZero() && at.After(st.query.End)
}

// admit reports whether e, stamped ts, is a line to send: one of a source the
// tail reads, and not sent before.
func (st *storeTailState) admit(ts time.Time, e LogEntry) bool {
	if st.sent != nil {
		key := logEntryKey(e)
		if _, dup := st.sent[key]; dup || ts.Before(st.scanFrom) {
			return false
		}
		st.sent[key] = ts
	} else if c := st.cursors[e.Labels[LabelSandbox]]; c == nil || !c.admitAt(ts, e) {
		return false
	}
	if st.recent = append(st.recent, ts); len(st.recent) > storeTailOverlapLines {
		st.recent = st.recent[1:]
	}
	return true
}

// settle records a read, begun at readAt, that covered every line before edge.
// Later reads start there, or storeTailOverlap before readAt when that is
// earlier (storeTailOverlapLines back in a busy group), so a caught-up tail's
// polls stay that short and the first one after a store outage still reads all
// of it. Until lateUntil a caught-up tail waits for the outage's lines the
// shipper has yet to store: one of request lines starts no later than the newest
// line read, and one of a single source no later than lateFrom, since next moves
// on with that source's cursor. A group of several has lateSandboxes instead.
func (st *storeTailState) settle(edge, readAt time.Time) {
	st.covered = later(st.covered, edge)
	if edge.Equal(readAt) && readAt.Before(st.lateUntil) {
		if st.sent != nil {
			edge = earlier(edge, st.newest)
		} else if len(st.cursors) == 1 {
			edge = earlier(edge, st.lateFrom)
		}
	}
	overlap := readAt.Add(-storeTailOverlap)
	if len(st.recent) == storeTailOverlapLines {
		overlap = later(overlap, st.recent[0])
	}
	st.scanFrom = later(st.scanFrom, earlier(edge, overlap))
	// No later read reaches back before scanFrom.
	maps.DeleteFunc(st.sent, func(_ string, ts time.Time) bool { return ts.Before(st.scanFrom) })
}

// drainStoreTail is one poll of a store-backed tail: up to storeTailMaxPages
// pages from st's position, each line emitted once and labeled with resource.
// It reports whether the backlog is longer than that. The next poll continues
// from there, as it does where a scan ran out of time or the store failed.
//
// A line that reached the store late is sent after newer ones, of other
// sandboxes or, for a request line, of any instance. An SSE client that reconnects from it reads those again; it never
// misses one.
func (s *Service) drainStoreTail(ctx context.Context, namespace, resource string, st *storeTailState, emit func(LogEntry) error) (behind bool, err error) {
	pq, at, readAt := st.query, st.next(), time.Now()
	defer func() { st.settle(at, readAt) }()
	for range storeTailMaxPages {
		if ctx.Err() != nil {
			return false, context.Cause(ctx)
		}
		if st.ended(at) {
			return false, nil
		}
		pq.Since, readAt = at, time.Now()
		entries, err := s.History(ctx, namespace, pq)
		var partial *ScanIncompleteError
		if errors.As(err, &partial) {
			entries = partial.Entries
		} else if err != nil {
			if ctx.Err() != nil {
				return false, context.Cause(ctx)
			}
			st.failed(st.scanFrom, readAt)
			return false, nil
		}
		st.answered(readAt)
		newest := at
		for _, e := range setLogResource(entries, resource) {
			if ctx.Err() != nil {
				return false, context.Cause(ctx)
			}
			ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
			if err != nil || st.ended(ts) {
				continue
			}
			newest, st.newest = later(newest, ts), later(st.newest, ts)
			if !st.admit(ts, e) {
				continue
			}
			if err := emit(e); err != nil {
				return false, err
			}
		}
		switch {
		case partial != nil:
			at = partial.ScannedTo
			return false, nil
		case len(entries) < int(pq.Limit):
			at = readAt
			return false, nil
		case newest.Equal(at):
			// A page full of one instant's lines, read before: only a read past
			// that instant can find more.
			at = at.Add(time.Nanosecond)
		default:
			at = newest
		}
	}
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

// sandboxMembers is what one membership refresh of a group answered, and when it
// was asked.
type sandboxMembers struct {
	sandboxes []string
	asked     time.Time
}

// sandboxTail is a sandbox group's tail and the membership it follows.
type sandboxTail struct {
	*storeTailState
	start time.Time // the window's
	// checkedAt is when the membership the tail follows was asked for. A
	// sandbox the next refresh adds started after it, or was hidden then.
	checkedAt time.Time
	// joined reads what the sandboxes a refresh added wrote since the one before
	// it, up to where the tail's own reads start. Nil when nothing is left to
	// catch up on. It shares those sandboxes' cursors with the tail.
	joined *storeTailState
	// late is the read of lateSandboxes a poll has begun. Nil between polls
	// unless it is longer than one.
	late *storeTailState
	// left keeps the cursors of sandboxes a refresh dropped for as long as a
	// later one could bring them back to lines already sent.
	left map[string]*requestCursor
	// membersSince is recheckSince's answer: the poll writes it, and the
	// watchdog reads it from its own goroutine.
	membersSince atomic.Pointer[time.Time]
}

// newSandboxTail is the tail of q, whose sandboxes were asked for at checkedAt.
func newSandboxTail(q LogQuery, checkedAt time.Time) *sandboxTail {
	t := &sandboxTail{storeTailState: newStoreTailState(q, q.sandboxes...), start: q.readFrom(), checkedAt: checkedAt, left: map[string]*requestCursor{}}
	t.setMembersSince()
	return t
}

// follow makes latest the sandboxes the tail reads. One it did not read before
// is read from the refresh before latest on, whatever the others have sent, and
// one no longer there is not read again.
func (t *sandboxTail) follow(latest sandboxMembers) {
	from := later(t.start, earlier(t.checkedAt, t.scanFrom))
	var joining []string
	cursors := make(map[string]*requestCursor, len(latest.sandboxes))
	for _, id := range latest.sandboxes {
		c, followed := t.cursors[id]
		if !followed {
			if c = t.left[id]; c == nil || c.at.Before(from) {
				c = newRequestCursor(from)
			}
		}
		cursors[id] = c
		if !followed || (t.joined != nil && t.joined.cursors[id] != nil) {
			joining = append(joining, id)
		}
	}
	maps.Copy(t.left, t.cursors)
	maps.DeleteFunc(t.left, func(id string, c *requestCursor) bool {
		return cursors[id] != nil || c.at.Before(latest.asked)
	})
	t.query.sandboxes, t.cursors, t.checkedAt = latest.sandboxes, cursors, latest.asked
	t.late = nil // it may read a sandbox no longer there

	if t.joined != nil {
		from = earlier(from, t.joined.scanFrom)
	}
	t.joined = nil
	if len(joining) == 0 || !from.Before(t.scanFrom) {
		return // the tail's own reads start early enough
	}
	q := t.query
	q.sandboxes, q.End = joining, t.scanFrom.Add(-time.Nanosecond)
	if t.ended(q.End) {
		q.End = t.query.End
	}
	t.joined = &storeTailState{query: q, scanFrom: from, cursors: make(map[string]*requestCursor, len(joining))}
	for _, id := range joining {
		t.joined.cursors[id] = cursors[id]
	}
}

// setMembersSince moves recheckSince to the tail's position after a poll.
func (t *sandboxTail) setMembersSince() {
	at := earlier(t.checkedAt, t.scanFrom)
	if t.joined != nil {
		at = earlier(at, t.joined.scanFrom)
	}
	if time.Now().Before(t.lateUntil) {
		at = earlier(at, t.lateFrom)
	}
	if t.ended(at) {
		// Never an inverted window, unless the floor left the tail none.
		at = later(t.start, t.query.End)
	}
	t.membersSince.Store(&at)
}

// lateSandboxes is a read of the sandboxes the tail's own reads have passed,
// from the last line each sent on: after an outage one shipper may bring its
// lines minutes after another. Those reads leave out the sandboxes it covers, so
// a newer line cannot reach the tail first and hide an older one. It holds no
// line sent before, so waiting for a quiet sandbox costs one short read a poll
// however busy the others are. Nil when no late line can come.
func (t *sandboxTail) lateSandboxes() *storeTailState {
	if len(t.cursors) < 2 || !time.Now().Before(t.lateUntil) {
		return nil
	}
	st := &storeTailState{query: t.query, scanFrom: t.lateFrom, cursors: map[string]*requestCursor{}}
	st.query.sandboxes = nil
	for _, id := range t.query.sandboxes {
		if c := t.cursors[id]; c.at.Before(t.scanFrom) {
			st.cursors[id] = c
			st.query.sandboxes = append(st.query.sandboxes, id)
		}
	}
	if len(st.cursors) == 0 {
		return nil
	}
	return st
}

// recheckSince is the lower bound of a sandbox group's membership refresh. It
// reaches back to the refresh before it, so a sandbox that started and ended
// between the two is found, and to the tail's position, or the outage whose
// lines may still arrive, so one that has ended stays until its lines are read.
func (t *sandboxTail) recheckSince() time.Time { return *t.membersSince.Load() }

// drainSandboxTail is one poll of a sandbox group's tail: of what its new
// sandboxes wrote earlier until all of that is sent, and of the whole group
// otherwise. The two never share a poll, so each stays within one page budget,
// and an SSE client that reconnects from the last line it got misses none. After
// an outage a poll first reads lateSandboxes, and then only the others.
func (s *Service) drainSandboxTail(ctx context.Context, target tailTarget, t *sandboxTail, emit func(LogEntry) error) (behind bool, err error) {
	defer t.setMembersSince()
	if t.joined != nil && len(t.query.sandboxes) > 0 {
		behind, err := s.drainStoreTail(ctx, target.namespace, target.resource, t.joined, emit)
		if t.joined.failing {
			t.failed(t.joined.scanFrom, time.Now())
		}
		if err != nil || !t.joined.ended(t.joined.covered) {
			return behind, err
		}
		t.joined = nil
		return true, nil
	}
	all := t.query.sandboxes
	defer func() { t.query.sandboxes = all }()
	if t.late == nil {
		t.late = t.lateSandboxes()
	}
	if late := t.late; late != nil {
		began := time.Now()
		behind, err := s.drainStoreTail(ctx, target.namespace, target.resource, late, emit)
		if late.failing {
			t.failed(late.scanFrom, time.Now())
		}
		if err != nil || (late.covered.Before(began) && !late.ended(late.covered)) {
			return behind, err // it goes on from there at the next poll
		}
		t.late = nil
		t.query.sandboxes = slices.DeleteFunc(slices.Clone(all), func(id string) bool { return late.cursors[id] != nil })
	}
	if len(t.query.sandboxes) == 0 {
		// No sandbox left to read, so no line: the tail is up to date.
		now := time.Now()
		if len(all) > 0 {
			t.answered(now) // the late read was
		}
		t.settle(now, now)
		return false, nil
	}
	return s.drainStoreTail(ctx, target.namespace, target.resource, t.storeTailState, emit)
}

// followSandboxLogs is a sandbox group's live tail. Its lines exist only in
// the store, so it reads its window from there and then polls it, as a one-off
// job's tail does. A tail with no sandbox named follows the group's sandboxes
// of its window, refreshed at each authorization tick (sandboxTail.follow). The
// watchdog re-reads the key's grant and re-resolves the group and its sandboxes
// uncached, so a revoked membership or key, a sandbox the boundary now hides and
// a deleted group each end the tail within one interval.
func (s *Service) followSandboxLogs(ctx context.Context, q LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	named := q.Sandbox
	resolved := q.sandboxResolved
	asked := time.Now().Add(-storeTailSkew)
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
	tail := newSandboxTail(q, asked)
	members := make(chan sandboxMembers, 1)
	recheck := func(ctx context.Context) error {
		asked := time.Now().Add(-storeTailSkew)
		scope, err := s.Sandboxes.SandboxLogScope(ctx, SandboxLogQuery{
			Group: target.resource, Sandboxes: named, Since: tail.recheckSince(), Until: q.End, Fresh: true,
		})
		if err != nil {
			return err
		}
		if !resolved && len(named) == 0 {
			if err := checkSandboxCountLimit(len(scope.Sandboxes)); err != nil {
				return err
			}
			// The newest answer replaces one the poll has not taken yet: it
			// reaches back as far, because recheckSince moves with the poll.
			select {
			case <-members:
			default:
			}
			members <- sandboxMembers{sandboxes: scope.Sandboxes, asked: asked}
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
		case latest := <-members:
			tail.follow(latest)
		default:
		}
		return s.drainSandboxTail(ctx, target, tail, emit)
	}, heartbeat)
}
