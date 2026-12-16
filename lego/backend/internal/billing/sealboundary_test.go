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

package billing

import (
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The seal admits a row once window_start < seal.Before. No hour the usage
// catch-up can still write may be admitted (w2/m1203): at 10:30 a seal of
// now-48h admitted the hour starting 10:00 two days earlier, which the App
// catch-up (floor = last + 1h - 48h, last = the latest closed hour) can still
// write, and the disk catch-up (floor = last - 48h) one hour more.
func TestSealNeverAdmitsAnHourACatchUpCanWrite(t *testing.T) {
	e := &Emitter{SealHours: DefaultSealHours}
	for _, now := range []time.Time{
		time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC),
		time.Date(2026, 12, 15, 10, 59, 59, 0, time.UTC),
		time.Date(2026, 12, 15, 0, 0, 1, 0, time.UTC),
		time.Date(2026, 3, 1, 23, 59, 0, 0, time.UTC),
	} {
		last := now.Truncate(time.Hour).Add(-time.Hour) // the window a rollup meters now
		appFloor := last.Add(time.Hour - store.UsageCatchupWindow)
		diskFloor := last.Add(-store.UsageCatchupWindow)
		before := e.seal(now, false).Before
		if before.After(diskFloor) || before.After(appFloor) {
			t.Errorf("at %s the seal admits hours before %s, but the disk catch-up writes from %s and the App catch-up from %s",
				now.Format(time.RFC3339), before.Format(time.RFC3339), diskFloor.Format(time.RFC3339), appFloor.Format(time.RFC3339))
		}
		if wide := now.Add(-e.SealHours); before.After(wide) {
			t.Errorf("at %s the seal %s is later than SealHours' %s", now.Format(time.RFC3339), before, wide)
		}
	}
}

func TestLongerSealHoursKeepTheirMargin(t *testing.T) {
	e := &Emitter{SealHours: 72 * time.Hour}
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	if got, want := e.seal(now, false).Before, now.Add(-72*time.Hour); !got.Equal(want) {
		t.Fatalf("seal = %s, want %s", got, want)
	}
}
