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

package usage

import (
	"cmp"
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// settled.go writes the settled watermarks (w2/m1204, ADR040 §3): after each
// complete pass, for each workspace and kind the rollup meters, the hour
// before which no meter will write another row of that workspace and kind.
// The Stripe export reads them to send a row minutes after its hour instead of
// at the 48-hour ceiling (store.settledUsage).
//
// A pass is complete when every resource it should have metered either has a
// row for each hour or left a trace of the hour it could not meter: a coverage
// health record, which the walk reads as a hole. A failure that leaves no
// trace (a list that could not be read, a health record that could not be
// written) would let a resource with no stream yet, such as an App created
// this hour, go unseen, so such a pass writes no rollup watermark and the
// previous ones stand.

// coverageFrontiers is every coverage stream expected inside the catch-up
// window with its oldest unmetered hour a meter will still write (Window zero
// for none). The unmetered-hour gauge, the disk meter's re-meter and the
// settled watermarks all read it, so they never disagree. A hole
// store.RetiredUsageDebts.Unfillable names is cleared: coverage passes it and
// reports the stream degraded, the same predicate (w4/637), and no meter will
// fill it.
func (s *Service) coverageFrontiers(ctx context.Context, now time.Time) ([]store.UsageHole, error) {
	frontiers, err := s.Store.UsageCoverageFrontiers(ctx, now)
	if err != nil || !slices.ContainsFunc(frontiers, func(f store.UsageHole) bool { return !f.Window.IsZero() }) {
		return frontiers, err
	}
	retired, err := s.Store.ListRetiredUsageResources(ctx, now.Add(-retiredRecordRetention))
	if err != nil {
		return nil, err
	}
	debts := store.RetiredUsageDebtsOf(retired)
	for i, f := range frontiers {
		if !f.Window.IsZero() && debts.Unfillable(f.ResourceKind, f.ServiceID, f.Kind) {
			frontiers[i].Window = time.Time{}
		}
	}
	return frontiers, nil
}

// rollupWatermarks is, for each workspace and store.RollupSettledKinds kind
// with a coverage stream, the start of its oldest fillable hole, or end with
// none: end is the end of the pass's last window, which also caps every value.
func rollupWatermarks(frontiers []store.UsageHole, end time.Time) []store.UsageSettledWatermark {
	type key struct{ workspace, kind string }
	marks := map[key]time.Time{}
	for _, f := range frontiers {
		if !slices.Contains(store.RollupSettledKinds, f.Kind) {
			continue
		}
		at := end
		if !f.Window.IsZero() && f.Window.Before(at) {
			at = f.Window
		}
		k := key{f.WorkspaceID, f.Kind}
		if current, seen := marks[k]; !seen || at.Before(current) {
			marks[k] = at
		}
	}
	out := make([]store.UsageSettledWatermark, 0, len(marks))
	for _, k := range slices.SortedFunc(maps.Keys(marks), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.workspace, b.workspace), cmp.Compare(a.kind, b.kind))
	}) {
		out = append(out, store.UsageSettledWatermark{WorkspaceID: k.workspace, Kind: k.kind, SettledBefore: marks[k]})
	}
	return out
}

// cursorWatermark is the watermark of a meter whose cursor is the newest
// window it metered: the hour after it, capped at end.
func cursorWatermark(cursor, end time.Time) time.Time {
	at := cursor.UTC().Truncate(time.Hour).Add(time.Hour)
	if end.Before(at) {
		return end
	}
	return at
}

// diskWatermark is the disk meter's fleet watermark: its cursorWatermark, or
// the oldest fillable disk hole if earlier, since the meter re-meters every
// disk from that hole forward (catchUpDisksThrough).
func diskWatermark(frontiers []store.UsageHole, cursor, end time.Time) time.Time {
	at := cursorWatermark(cursor, end)
	for _, f := range frontiers {
		if f.Kind == store.UsageKindDiskGBSeconds && !f.Window.IsZero() && f.Window.Before(at) {
			at = f.Window
		}
	}
	return at
}

// writeSettledWatermarks replaces the watermarks a pass through `through` can
// vouch for. rollup says the pass's Prometheus meters ran to the end with every
// failure traced; without it the rollup kinds keep the watermarks an earlier
// pass wrote. Disk and custom domains each need only their own cursor.
func (s *Service) writeSettledWatermarks(ctx context.Context, through time.Time, rollup bool) {
	if s.Store == nil {
		return
	}
	end := through.UTC().Truncate(time.Hour).Add(time.Hour)
	// The walk at end reads exactly the hours through `through`, as the pass
	// left them.
	frontiers, err := s.coverageFrontiers(ctx, end)
	if err != nil {
		log.Printf("usage: settled watermarks: coverage: %v", err)
		return
	}
	var kinds []string
	var marks []store.UsageSettledWatermark
	if rollup {
		kinds = append(kinds, store.RollupSettledKinds...)
		marks = append(marks, rollupWatermarks(frontiers, end)...)
	}
	// With no cursor yet a meter has written no row, so there is nothing of
	// its kind to settle.
	if cursor, ok, err := s.Store.LatestDiskUsageWindow(ctx); err != nil {
		log.Printf("usage: settled watermarks: disk cursor: %v", err)
	} else {
		kinds = append(kinds, store.UsageKindDiskGBSeconds)
		if ok {
			marks = append(marks, store.UsageSettledWatermark{WorkspaceID: store.FleetWatermark, Kind: store.UsageKindDiskGBSeconds,
				SettledBefore: diskWatermark(frontiers, cursor, end)})
		}
	}
	if cursor, ok, err := s.Store.UsageMeterCursor(ctx, store.UsageKindCustomDomainSeconds); err != nil {
		log.Printf("usage: settled watermarks: custom domain cursor: %v", err)
	} else {
		kinds = append(kinds, store.UsageKindCustomDomainSeconds)
		if ok {
			marks = append(marks, store.UsageSettledWatermark{WorkspaceID: store.FleetWatermark, Kind: store.UsageKindCustomDomainSeconds,
				SettledBefore: cursorWatermark(cursor, end)})
		}
	}
	if err := s.Store.ReplaceUsageSettledWatermarks(ctx, kinds, marks); err != nil {
		log.Printf("usage: settled watermarks through %s: %v", through.Format(time.RFC3339), err)
	}
}

// untraced records a failure that left no coverage trace, so the pass running
// now writes no rollup watermark (see the file comment).
func (s *Service) untraced(what string, err error) {
	s.passUntraced.Store(true)
	log.Printf("usage: %s: %v", what, err)
}
