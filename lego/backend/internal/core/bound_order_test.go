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

// TestBoundOrderRefusesAnInvertedWindow pins the one refusal every list's
// before/after pair answers through (w2/m1011).
func TestBoundOrderRefusesAnInvertedWindow(t *testing.T) {
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	const want = "bad request: createdAfter must be before or equal to createdBefore"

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
	if _, err := QueryTimeWindow(q, "updatedBefore", "updatedAfter"); !errors.Is(err, ErrBadRequest) ||
		err.Error() != "bad request: updatedAfter must be before or equal to updatedBefore" {
		t.Fatalf("QueryTimeWindow inverted = %v", err)
	}
	if err := ValidateInclusiveQueryRange(late, early); err == nil || err.Error() != "bad request: startTime must be before or equal to endTime" {
		t.Fatalf("log window wording = %v", err)
	}
}
