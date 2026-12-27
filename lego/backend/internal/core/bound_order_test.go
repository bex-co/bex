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

package core

import (
	"errors"
	"net/url"
	"testing"
	"time"
)

// TestBoundOrderRefusesAnInvertedWindow pins the one refusal of every list
// that refuses an inverted before/after pair (w2/m1011), in Render's words
// (w6/m1173).
func TestBoundOrderRefusesAnInvertedWindow(t *testing.T) {
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	const want = "createdBefore must be after createdAfter"

	err := TimeWindow{Before: early, After: late}.Validate("createdBefore", "createdAfter")
	if !errors.Is(err, ErrBadRequest) || err.Error() != want {
		t.Fatalf("inverted = %v, want %q", err, want)
	}
	for name, w := range map[string]TimeWindow{
		"equal": {Before: early, After: early}, "after only": {After: late}, "before only": {Before: early}, "open": {},
	} {
		if err := w.Validate("createdBefore", "createdAfter"); err != nil {
			t.Errorf("%s window = %v, want valid", name, err)
		}
	}

	q := url.Values{
		"updatedBefore": {early.Format(time.RFC3339)},
		"updatedAfter":  {late.Format(time.RFC3339)},
	}
	if _, err := QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter"); !errors.Is(err, ErrBadRequest) ||
		err.Error() != "updatedBefore must be after updatedAfter" {
		t.Fatalf("QueryOrderedTimeWindow inverted = %v", err)
	}
	if w, err := QueryTimeWindow(q, "updatedBefore", "updatedAfter"); err != nil || w != (TimeWindow{Before: early, After: late}) {
		t.Fatalf("QueryTimeWindow inverted = %v, %v, want the window", w, err)
	}
	if err := ValidateInclusiveQueryRange(late, early); err == nil || err.Error() != "bad request: startTime must be before or equal to endTime" {
		t.Fatalf("log window wording = %v", err)
	}
}

// TestAWindowNoInstantLiesInKeepsNoRow: a list that takes an inverted window
// lists nothing for it (w6/m1173), a row whose time cannot be placed included,
// which every other window admits (w2/m51).
func TestAWindowNoInstantLiesInKeepsNoRow(t *testing.T) {
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	for name, tc := range map[string]struct {
		window TimeWindow
		unread bool
	}{
		"inverted":    {TimeWindow{Before: early, After: late}, false},
		"equal":       {TimeWindow{Before: early, After: early}, false},
		"two sided":   {TimeWindow{Before: late, After: early}, true},
		"after only":  {TimeWindow{After: late}, true},
		"before only": {TimeWindow{Before: early}, true},
		"open":        {TimeWindow{}, true},
	} {
		for _, raw := range []string{"", "yesterday"} {
			if got := tc.window.Contains(raw); got != tc.unread {
				t.Errorf("%s window contains %q = %t, want %t", name, raw, got, tc.unread)
			}
		}
	}
	if (TimeWindow{Before: early, After: late}).Contains(early.Add(time.Minute).Format(time.RFC3339)) {
		t.Error("an inverted window contains a time between its bounds")
	}
}
