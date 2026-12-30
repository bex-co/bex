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
	"slices"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// DeployReads read an App's deploys for the history of its log, by the public
// resource id a DeployProgressSource takes. DeployProgress alone reads the
// newest ones, which left a page that reaches further back without the lines
// of the older ones (w3-routine/345).
type DeployReads struct {
	// InWindow reads a batch of the deploys open in a window
	// (store.PGStore.DeploysInWindow).
	InWindow func(ctx context.Context, resource string, w store.DeployWindow) (rows []DeployProgress, reached time.Time, err error)
	// OfReleases reads the deploys deployIDs name, with every other deploy of
	// their releases and of generations (store.PGStore.DeploysOfReleases).
	OfReleases func(ctx context.Context, resource string, deployIDs []string, generations ...int64) ([]DeployProgress, error)
}

const (
	// maxDeployBatches bounds the deploys one read looks at, a hundred to a
	// batch. A page that needs more, as a search few deploys answer does, ends
	// at the last deploy it read, and the next page goes on from there.
	maxDeployBatches = 10
	// deployLead is how long before its deploy's creation a line can come: a
	// start the operator stamps in whole seconds.
	deployLead = time.Second
	// deployTail is how long after its deploy's finish a line can come (rowEnd):
	// the port confirmation is the last. The initial deploy hook, which can run
	// at any later time, is the exception (deployReader.takeHook).
	deployTail = portConfirmationDelay
)

// deployWindow asks for the deploys that can have a line in [from, to].
func deployWindow(from, to time.Time, forward bool) store.DeployWindow {
	w := store.DeployWindow{Forward: forward}
	if !from.IsZero() {
		w.Since = from.Add(-deployTail)
	}
	if !to.IsZero() {
		w.End = to.Add(deployLead)
	}
	return w
}

// namedDeploys are the ids of the deploys q's deploy and build filters name. A
// build's id is its deploy's, re-kinded (store.DeployBuildID).
func (q LogQuery) namedDeploys() []string {
	var named []string
	for _, id := range append([]string{q.Deploy}, q.Build...) {
		if deploy, ok := ids.Rekind(ids.Deploy, id); ok {
			named = append(named, deploy)
		}
	}
	return named
}

// deploysOfReleases reads the deploys q names, with the others of their
// releases, or the App's newest deploys when no source reads them by name.
func (s *Service) deploysOfReleases(ctx context.Context, resource string, q LogQuery) ([]DeployProgress, error) {
	switch {
	case s.DeployReads != nil:
		return s.DeployReads.OfReleases(ctx, resource, q.namedDeploys())
	case s.DeployProgress != nil:
		return s.DeployProgress(ctx, resource, time.Time{})
	}
	return nil, nil
}

// deployRead is what a read found of the deploys of its window.
type deployRead struct {
	// rows are the deploys, newest first, and lines the lines the read keeps of
	// them, in the same order.
	rows  []DeployProgress
	lines []LogEntry
	// edge is where a read that reached its bound stopped, as
	// ScanIncompleteError's ScannedTo, or zero.
	edge time.Time
	// err is why no more deploys were read, when a read of them failed.
	err error
}

// readDeploys reads the deploys whose lines can be on q's page, from the end of
// the window q's direction names, until the page is full or none is left. page
// is what the page holds already, oldest first. A failed read reads no more
// deploys, and a read of lines goes on without them: narration never breaks it.
func (s *Service) readDeploys(ctx context.Context, q LogQuery, resource string, pc progressContext, page []LogEntry) deployRead {
	r := &deployReader{s: s, q: q, pc: pc, from: q.readFrom(), to: q.End, forward: q.Direction == DirectionForward, seen: map[string]bool{}}
	if pc.wait != (buildWait{}) && s.DeployProgress != nil {
		// What the App waits for now is its newest deploy's wait, which a page of
		// the older ones must not give to another that is queued.
		if rows, _ := s.DeployProgress(ctx, resource, time.Time{}); len(rows) > 0 {
			r.newest = rows[0].ID
		}
	}
	if (q.Deploy != "" || len(q.Build) > 0) && s.DeployReads != nil {
		rows, err := s.deploysOfReleases(ctx, resource, q)
		r.take(ctx, rows)
		return r.read(time.Time{}, err)
	}
	r.narrow(page)
	r.takeHook(ctx, resource)
	w := deployWindow(r.from, r.to, r.forward)
	var edge time.Time
	for batch := 1; ; batch++ {
		rows, reached, err := s.deployBatch(ctx, resource, w)
		if err != nil {
			return r.read(edge, err)
		}
		r.take(ctx, rows)
		if reached.IsZero() {
			return r.read(time.Time{}, nil)
		}
		if edge = r.edgeAt(reached); !edge.IsZero() {
			if r.full(page, edge) {
				return r.read(time.Time{}, nil)
			}
			if batch >= maxDeployBatches {
				return r.read(edge, nil)
			}
		}
		w.After = reached
	}
}

// deployBatch reads the batch of deploys w asks for, or the App's newest ones,
// as the only batch, when no source reads a window.
func (s *Service) deployBatch(ctx context.Context, resource string, w store.DeployWindow) ([]DeployProgress, time.Time, error) {
	switch {
	case s.DeployReads != nil:
		return s.DeployReads.InWindow(ctx, resource, w)
	case s.DeployProgress != nil:
		rows, err := s.DeployProgress(ctx, resource, w.End)
		return rows, time.Time{}, err
	}
	return nil, time.Time{}, nil
}

// deployReader gathers the deploys of one read (readDeploys).
type deployReader struct {
	s        *Service
	q        LogQuery
	pc       progressContext
	from, to time.Time // the part of q's window that can still be on its page
	forward  bool
	newest   string // the App's newest deploy, read while the App waits
	seen     map[string]bool
	deploys  []deployLines
}

// deployLines is a deploy and the lines the read keeps of it.
type deployLines struct {
	DeployProgress
	lines []LogEntry
}

// narrow leaves out the part of the window a page that is full without the
// deploys' lines cannot reach: what lies beyond the last line it keeps.
func (r *deployReader) narrow(page []LogEntry) {
	limit := lokiLimit(r.q)
	if int64(len(page)) < limit {
		return
	}
	last := int64(len(page)) - limit
	if r.forward {
		last = limit - 1
	}
	at, err := time.Parse(time.RFC3339Nano, page[last].Timestamp)
	switch {
	case err != nil:
	case r.forward:
		r.to = at
	default:
		r.from = later(r.from, at)
	}
}

// takeHook takes the deploy the initial deploy hook ran for when the hook has a
// line in the window, however long after that deploy closed. The hook's lines
// are build lines.
func (r *deployReader) takeHook(ctx context.Context, resource string) {
	h := r.pc.hook
	if r.s.DeployReads == nil || !r.q.includesBuild() || h.generation <= 0 || (!r.to.IsZero() && h.startedAt.After(r.to)) ||
		(!h.finishedAt.IsZero() && h.finishedAt.Add(time.Second).Before(r.from)) {
		return
	}
	rows, _ := r.s.DeployReads.OfReleases(ctx, resource, nil, h.generation)
	r.take(ctx, slices.DeleteFunc(rows, func(d DeployProgress) bool { return !h.ranFor(d) }))
}

// take adds the deploys of rows the read has not seen.
func (r *deployReader) take(ctx context.Context, rows []DeployProgress) {
	for _, d := range rows {
		if d.ID != "" && r.seen[d.ID] {
			continue
		}
		r.seen[d.ID] = true
		r.deploys = append(r.deploys, deployLines{d, r.linesOf(ctx, d)})
	}
}

// linesOf are the lines q keeps of d: its build's when q reads them, and its
// rollout's when it reads those (readsRollout).
func (r *deployReader) linesOf(ctx context.Context, d DeployProgress) []LogEntry {
	if ended := rowEnd(d, r.pc); !ended.IsZero() && ended.Before(r.from) {
		return nil
	}
	builds := r.q.includesBuild() && r.q.keepPod(store.DeployBuildID(d.ID)) && matchesDeployFilter(r.q, r.pc.isBuildSource(), d.ID)
	rollout := r.q.readsRollout()
	if !builds && !rollout {
		return nil
	}
	lines, earned := rowProgress(d, r.pc, d.ID == r.newest)
	if builds {
		lines = r.s.closeAfterBuild(ctx, r.q, r.pc, d, lines, earned)
	}
	return slices.DeleteFunc(lines, func(e LogEntry) bool { return !keepsPhase(e, builds, rollout) || !r.q.keep(e) })
}

// edgeAt is where the window is read up to once each deploy left finished
// before reached, or was created after it when the read goes forward
// (store.PGStore.DeploysInWindow). It is zero while a deploy that is left can
// still have a line at the end the read began from.
func (r *deployReader) edgeAt(reached time.Time) time.Time {
	if r.forward {
		if edge := reached.Add(-deployLead); edge.After(r.from) {
			return edge
		}
		return time.Time{}
	}
	end := r.to
	if end.IsZero() {
		end = time.Now()
	}
	if edge := reached.Add(deployTail); !edge.After(end) {
		return edge
	}
	return time.Time{}
}

// full reports whether the lines on the read side of edge fill q's page.
func (r *deployReader) full(page []LogEntry, edge time.Time) bool {
	left := lokiLimit(r.q)
	count := func(entries []LogEntry) {
		for _, e := range entries {
			if r.q.inScan(e, edge) {
				left--
			}
		}
	}
	count(page)
	for _, d := range r.deploys {
		count(d.lines)
	}
	return left <= 0
}

// read is what r gathered, up to edge when it stopped there, for err when a
// read failed.
func (r *deployReader) read(edge time.Time, err error) deployRead {
	slices.SortStableFunc(r.deploys, func(a, b deployLines) int { return b.CreatedAt.Compare(a.CreatedAt) })
	out := deployRead{edge: edge, err: err}
	for _, d := range r.deploys {
		out.rows = append(out.rows, d.DeployProgress)
		out.lines = append(out.lines, d.lines...)
	}
	return out
}
