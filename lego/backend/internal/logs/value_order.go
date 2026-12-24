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
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// value_order.go orders a label's values as Render's /logs/values orders them
// (read 2026-12-24, w6/m1162). Render's store is Loki with a 24-hour index,
// which reads a label one UTC day at a time and keeps each value at the first
// day that lists it. So `instance`, `type` and `build` come by the UTC day of
// their first line, oldest day first, over the whole UTC days the window
// touches; a day's values are sorted, except a cron job's runs, which come in
// the order they started. Every other label answers sorted over the window's
// lines, or its fixed list. bex's Loki answers one label read sorted whatever
// its window, so bex reads these labels day by day and orders them itself.

// dayLabels are the labels whose values come day by day (byDay).
var dayLabels = []string{LabelInstance, LabelType, LabelBuild}

func isDayLabel(label string) bool { return slices.Contains(dayLabels, label) }

const dayLength = 24 * time.Hour

// labelValue is one value of a label and its place in an answer: day is the
// UTC midnight beginning the day of its first line (zero for a label answered
// sorted), at that line's instant where the read knows it, and key orders the
// value within its day when the value itself does not: a cron job's
// instance's start (runKey). from is the day's store read that listed it, if
// one did.
type labelValue struct {
	value string
	day   time.Time
	at    time.Time
	key   string
	from  *LogQuery
}

// sortedValues are values as an answer sorted over the window lists them.
func sortedValues(values []string) []labelValue {
	out := make([]labelValue, 0, len(values))
	for _, v := range values {
		out = append(out, labelValue{value: v})
	}
	return out
}

// orderedValues is the answer of a read of label: its fixed list
// (renderListedValues), or each value once, at the earliest day any read
// placed it, the days oldest first and a day's values by key. Several
// resources' values merge day by day the same way, whatever order the
// resources were read in. Never nil: an empty answer is the bare array [].
func orderedValues(label string, values []labelValue) []string {
	if listed, ok := listedValues(label); ok {
		return listed
	}
	ordered := firstPlacings(values)
	slices.SortFunc(ordered, func(a, b labelValue) int {
		return cmp.Or(a.day.Compare(b.day), strings.Compare(cmp.Or(a.key, a.value), cmp.Or(b.key, b.value)), strings.Compare(a.value, b.value))
	})
	return valuesOf(ordered)
}

// firstPlacings is each value of values once, where it was seen first
// (compareFirst), in no particular order.
func firstPlacings(values []labelValue) []labelValue {
	first := make(map[string]labelValue, len(values))
	for _, v := range values {
		if seen, ok := first[v.value]; !ok || compareFirst(v, seen) < 0 {
			first[v.value] = v
		}
	}
	return slices.Collect(maps.Values(first))
}

// compareFirst orders two placings of one value by which saw it first: the
// earlier day, then the earlier known instant.
func compareFirst(a, b labelValue) int {
	if c := a.day.Compare(b.day); c != 0 {
		return c
	}
	switch {
	case a.at.IsZero():
		return 1
	case b.at.IsZero():
		return -1
	}
	return a.at.Compare(b.at)
}

// utcDay is the UTC midnight beginning t's day.
func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dayEnd is the last instant a store read of the UTC day beginning at d
// reaches: a millisecond before the next midnight, as Loki reads its bounds
// to the millisecond and would consult the next day's index at midnight.
func dayEnd(d time.Time) time.Time { return d.Add(dayLength - time.Millisecond) }

// wholeDays widens q's window to the whole UTC days it touches, as Render's
// read of a day label lists them (w6/m1162/t002): a 10-minute window lists
// its day's every cron run. The read's own floors still bound it (lokiRange):
// the plan's retention and the App's creation below, now above. A query
// marked byDay has the plan's floor taken over the widened window
// (mayReachPastFloor), so a first day reaching past it is floored. A window
// that holds no instant the store can hold (one that has not begun) stays as
// it is, and reads nothing.
func (q *LogQuery) wholeDays(now time.Time) {
	start, end := lokiRange(*q, now)
	if start.After(end) {
		return
	}
	q.Since, q.End = utcDay(start), dayEnd(utcDay(end))
}

// maxValueDays bounds the reads of one day-ordered discovery: Loki keeps 30
// days (retention_period 720h, deploy/gitops/base/loki.yaml), so a window
// reaching further reads the days before its newest maxValueDays as one.
const maxValueDays = 31

// maxConcurrentDayReads bounds how many days one discovery reads at once. A
// project's discovery already reads maxConcurrentLogReads resources at once,
// and Loki's frontend split a many-day read into as many day reads before.
const maxConcurrentDayReads = 4

// dayQueries are the store reads of a day-ordered discovery of q: one for
// each UTC day its window touches, oldest first, each reaching from the day's
// midnight (or the window's floor) to the day's last instant, and marked
// dayRead for the store.
func dayQueries(q LogQuery, now time.Time) []LogQuery {
	start, end := lokiRange(q, now)
	if start.After(end) {
		return nil
	}
	var out []LogQuery
	for d := utcDay(start); !d.After(end); d = d.Add(dayLength) {
		dq := q
		dq.Since, dq.End, dq.dayRead = later(d, start), dayEnd(d), true
		out = append(out, dq)
	}
	if cut := len(out) - maxValueDays; cut > 0 {
		out[cut].Since = out[0].Since
		out = out[cut:]
	}
	return out
}

// readByDay reads values for each day of q's window (dayQueries), at most
// maxConcurrentDayReads at once, and places each value at the day whose read
// listed it.
func readByDay(ctx context.Context, q LogQuery, read func(context.Context, LogQuery) ([]string, error)) ([]labelValue, error) {
	reads := dayQueries(q, time.Now())
	got := make([][]string, len(reads))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentDayReads)
	for i, dq := range reads {
		g.Go(func() error {
			var err error
			got[i], err = read(gctx, dq)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var out []labelValue
	for i, values := range got {
		d := utcDay(reads[i].Since)
		for _, v := range values {
			out = append(out, labelValue{value: v, day: d, from: &reads[i]})
		}
	}
	return out, nil
}

// valuesQuery is q normalized for a value discovery, a day label's widened to
// the whole UTC days its window touches (wholeDays).
func (q LogQuery) valuesQuery() LogQuery {
	q = q.normalized()
	if q.byDay {
		q.wholeDays(time.Now())
	}
	return q
}

// readValues reads label's values in nq's lines from the store: a day
// label's by day (storeValues), any other's over the window, sorted.
func (s *Service) readValues(ctx context.Context, namespace, label string, nq LogQuery) ([]labelValue, error) {
	if nq.byDay {
		return s.storeValues(ctx, namespace, label, nq)
	}
	var values []string
	for _, part := range nq.storeReads() {
		vals, err := s.LabelValues(ctx, namespace, label, part)
		if err != nil {
			return nil, err
		}
		values = append(values, vals...)
	}
	return sortedValues(values), nil
}

// storeValues reads the values label takes in q's lines from the store, each
// placed at the UTC day of its first line: each part of q (storeReads) read
// one day at a time (readByDay), or, for a read narrowed by a line filter, the
// lines it samples (sampleValues), which carry their own times.
func (s *Service) storeValues(ctx context.Context, namespace, label string, q LogQuery) ([]labelValue, error) {
	var out []labelValue
	for _, part := range q.storeReads() {
		var got []labelValue
		var err error
		if lokiScansLines(part) && s.History != nil {
			got, err = s.sampleValues(ctx, namespace, label, part)
		} else {
			got, err = readByDay(ctx, part, func(ctx context.Context, dq LogQuery) ([]string, error) {
				return s.LabelValues(ctx, namespace, label, dq)
			})
		}
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

// sampleValues answers a line-filtered discovery of label from the lines a
// /logs read of the same query returns (sampleLines), as lokiLineValues does,
// each value at the day of its earliest sampled line (w6/m1162/t003): a read
// per day would scan up to a page of lines for each.
func (s *Service) sampleValues(ctx context.Context, namespace, label string, q LogQuery) ([]labelValue, error) {
	entries, err := sampleLines(ctx, s.History, namespace, q)
	if err != nil {
		return nil, err
	}
	return sampledValues(entries, label), nil
}

// sampledValues are the maxSampledValues values label takes most often on
// entries, each at the day of its earliest line, sorted.
func sampledValues(entries []LogEntry, label string) []labelValue {
	counts := map[string]int{}
	first := map[string]time.Time{}
	for _, e := range entries {
		v := e.Labels[label]
		if v == "" {
			continue
		}
		counts[v]++
		if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil && (first[v].IsZero() || at.Before(first[v])) {
			first[v] = at
		}
	}
	values := mostFrequent(counts, maxSampledValues)
	out := make([]labelValue, len(values))
	for i, v := range values {
		out[i] = labelValue{value: v, day: utcDay(first[v]), at: first[v]}
	}
	return out
}

// valuesOf is the values of found, in its order.
func valuesOf(found []labelValue) []string {
	out := make([]string, len(found))
	for i, v := range found {
		out[i] = v.value
	}
	return out
}

// nameInstances gives each pod found its public instance id. The pods are
// named together over the whole answer (ids.ServiceInstanceIDs), so two whose
// 5-character ids collide stay apart and each keeps the id its log lines
// carry. A resource without an id keeps its pod names.
func nameInstances(resource string, found []labelValue) []labelValue {
	named := ids.ServiceInstanceIDs(resource, valuesOf(found))
	out := make([]labelValue, len(found))
	for i, v := range found {
		if resource != "" && v.value != "" {
			v.value = named[v.value]
		}
		out[i] = v
	}
	return out
}

// maxRunStartPods bounds the runs one read of their first lines names
// (LogFirstLinesSource): the read answers a series for each, which keeps it
// well under Loki's max_query_series (its default of 500, which
// deploy/gitops/base/loki.yaml keeps).
const maxRunStartPods = 250

// maxRunStartReads bounds how many such reads one discovery makes,
// maxConcurrentDayReads at a time: a run whose pod name carries its schedule
// needs none, so these are manual runs and the runs of a cron job whose name
// is too long to leave its pods the schedule. 128 reads of 250 runs hold an
// every-2-minutes cron job's 30 days.
const maxRunStartReads = 128

// scheduledRun is when the CronJob cronJob scheduled the run whose pod is
// named pod. Kubernetes names a scheduled run's Job `<cronjob>-<minutes since
// the epoch>` and its pod `<job>-<5 characters>`, cutting the name before the
// suffix to 58 characters (the API server's generateName limit). So a CronJob
// name of up to 48 characters leaves `<8 digits>-<suffix>`, one of 49 the 8
// digits with the suffix right after them, and a longer one fewer digits,
// which name no minute. ok is false for those, for a manual run's pod
// (`<cronjob>-r<8 hex>`, appv1alpha1.ManualCronRunJobName) and for any other
// pod.
func scheduledRun(cronJob, pod string) (time.Time, bool) {
	rest, ok := strings.CutPrefix(pod, cronJob+"-")
	const digits = 8
	if !ok || !digitsOnly(rest[:min(digits, len(rest))]) {
		return time.Time{}, false
	}
	switch {
	case len(rest) == digits+1+5 && rest[digits] == '-':
	case len(rest) == digits+5 && len(pod) == 63:
	default:
		return time.Time{}, false
	}
	minutes, err := strconv.ParseInt(rest[:digits], 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(minutes*60, 0).UTC(), true
}

// runStarts gives each instance of a cron job found when it started, so its
// day lists its runs in the order they ran: a run's scheduled minute where its
// pod's name carries it (scheduledRun), the instant of its first line where
// the read knows it (a deploy's narrated lines, a sampled read), and
// otherwise its first line in the day whose read listed it, read from the
// store for many runs at once (readRunStarts). An instance whose start stays
// unknown keeps a zero at. found holds pod names; namespace is the App's.
func (s *Service) runStarts(ctx context.Context, namespace, cronJob string, found []labelValue) []labelValue {
	out := firstPlacings(found)
	unread := map[*LogQuery][]int{}
	for i, v := range out {
		if started, ok := scheduledRun(cronJob, v.value); ok {
			out[i].at = started
		} else if v.at.IsZero() && v.from != nil {
			unread[v.from] = append(unread[v.from], i)
		}
	}
	if s.FirstLines != nil {
		s.readRunStarts(ctx, namespace, out, unread)
	}
	return out
}

// runStartRead is one read of the first lines of runs, out's indices, in the
// day q reads.
type runStartRead struct {
	q    LogQuery
	runs []int
}

// readRunStarts sets each run of out that unread names, by the day read that
// listed it, to start at its first line in that day: one read of the store
// (FirstLines) for up to maxRunStartPods runs of a day, the newest days
// first, at most maxRunStartReads of them. A run the store cannot say keeps
// its zero start.
func (s *Service) readRunStarts(ctx context.Context, namespace string, out []labelValue, unread map[*LogQuery][]int) {
	var reads []runStartRead
	for from, runs := range unread {
		slices.SortFunc(runs, func(a, b int) int { return strings.Compare(out[a].value, out[b].value) })
		for chunk := range slices.Chunk(runs, maxRunStartPods) {
			q := *from
			q.Instance = make([]string, len(chunk))
			for j, i := range chunk {
				q.Instance[j] = out[i].value
			}
			q.negated = slices.DeleteFunc(slices.Clone(q.negated), func(l string) bool { return l == LabelInstance })
			reads = append(reads, runStartRead{q, chunk})
		}
	}
	slices.SortFunc(reads, func(a, b runStartRead) int {
		return cmp.Or(b.q.Since.Compare(a.q.Since), strings.Compare(a.q.Instance[0], b.q.Instance[0]))
	})
	var g errgroup.Group
	g.SetLimit(maxConcurrentDayReads)
	for _, r := range reads[:min(len(reads), maxRunStartReads)] {
		g.Go(func() error {
			starts, err := s.FirstLines(ctx, namespace, r.q)
			if err != nil {
				return nil // the runs keep their unknown start
			}
			for _, i := range r.runs {
				out[i].at = starts[out[i].value]
			}
			return nil
		})
	}
	_ = g.Wait()
}

// runKey orders a cron job's instance within its day by when it started: the
// resource's id, which keeps one cron job's runs together beside another
// resource's values, then the start. One whose start is unknown comes after
// the day's started ones, by its id.
func runKey(resource string, v labelValue) string {
	if v.at.IsZero() {
		return resource + "-~" + v.value
	}
	return resource + "-" + fmt.Sprintf("%020d", v.at.UnixNano())
}
