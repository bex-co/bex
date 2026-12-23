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

package store

import (
	"context"
	"maps"
	"testing"
	"time"
)

// w27/008: the hours a Reader stores come back to the next one, by query and by
// window, until no read covers them.
func TestPGEgressHours(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	if _, err := st.Pool.Exec(ctx, `TRUNCATE egress_hours`); err != nil {
		t.Fatal(err)
	}
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	hour := func(n int) time.Time { return month.Add(time.Duration(n) * time.Hour) }
	holds := func(query string, first, last int, want map[time.Time]string) {
		t.Helper()
		got, err := st.EgressHours(ctx, query, hour(first), hour(last))
		if err != nil || !maps.Equal(got, want) {
			t.Errorf("%s in hours %d to %d = %v, %v, want %v", query, first, last, got, err, want)
		}
	}

	holds("bytes", 1, 4, map[time.Time]string{})
	if err := st.SaveEgressHours(ctx, "bytes", map[time.Time]string{hour(1): `[]`, hour(2): `[{"v":[2]}]`, hour(4): `[{"v":[4]}]`}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveEgressHours(ctx, "health", map[time.Time]string{hour(2): `[{"t":"up","v":[240]}]`}); err != nil {
		t.Fatal(err)
	}
	// An hour nothing was answered for is one the store holds.
	holds("bytes", 1, 4, map[time.Time]string{hour(1): `[]`, hour(2): `[{"v":[2]}]`, hour(4): `[{"v":[4]}]`})
	holds("bytes", 2, 3, map[time.Time]string{hour(2): `[{"v":[2]}]`})
	holds("health", 1, 4, map[time.Time]string{hour(2): `[{"t":"up","v":[240]}]`})

	// Another replica's save, or one over an answer nobody could read.
	if err := st.SaveEgressHours(ctx, "bytes", map[time.Time]string{hour(2): `[{"v":[2.5]}]`, hour(3): `[]`}); err != nil {
		t.Fatal(err)
	}
	holds("bytes", 2, 3, map[time.Time]string{hour(2): `[{"v":[2.5]}]`, hour(3): `[]`})

	if err := st.PruneEgressHours(ctx, hour(3)); err != nil {
		t.Fatal(err)
	}
	holds("bytes", 1, 4, map[time.Time]string{hour(3): `[]`, hour(4): `[{"v":[4]}]`})
	holds("health", 1, 4, map[time.Time]string{})

	// Past its bound the table is emptied, and takes answers again.
	if err := st.pruneEgressHours(ctx, hour(3), 1); err != nil {
		t.Fatal(err)
	}
	holds("bytes", 1, 4, map[time.Time]string{})
	if err := st.SaveEgressHours(ctx, "bytes", map[time.Time]string{hour(4): `[]`}); err != nil {
		t.Fatal(err)
	}
	holds("bytes", 1, 4, map[time.Time]string{hour(4): `[]`})
}
