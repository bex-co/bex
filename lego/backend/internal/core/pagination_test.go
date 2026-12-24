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
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQueryListAcceptsCommaAndRepeatedForms(t *testing.T) {
	q := url.Values{"name": {" alpha,bravo ", "bravo", "", "charlie"}}
	if got := QueryList(q, "name"); !slices.Equal(got, []string{"alpha", "bravo", "charlie"}) {
		t.Fatalf("QueryList = %v", got)
	}
}

// The raw queries below are the exact bytes the pinned CLI's generated
// NewListServicesRequest emits (w8/m55 evidence/probe.go.txt).
func TestQueryNameListSplitsRawCommasBeforeDecoding(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{"name=qa-literal%2C%E9%9B%AA%25%2B%26%3D", []string{"qa-literal,雪%+&="}},
		{"name=qa-first,qa-second", []string{"qa-first", "qa-second"}},
		{"name=qa-first,qa-literal%2C%E9%9B%AA%25%2B%26%3D", []string{"qa-first", "qa-literal,雪%+&="}},
		{"name=qa-literal%252C", []string{"qa-literal%2C"}},
		{"name=+alpha+,bravo&name=bravo&name=&name=charlie&type=web_service", []string{"alpha", "bravo", "charlie"}},
		{"na%6De=a%2Cb&other=x,y", []string{"a,b"}},
		{"name=bad%zz,ok", []string{"bad%zz", "ok"}},
		{"name=a;b&name=c", []string{"c"}},
		{"type=web_service", nil},
	} {
		if got := QueryNameList(&url.URL{RawQuery: tc.raw}, "name"); !slices.Equal(got, tc.want) {
			t.Errorf("QueryNameList(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestQueryTime(t *testing.T) {
	want := time.Date(2026, 7, 15, 10, 11, 12, 0, time.UTC)
	got, err := QueryTime(url.Values{"createdBefore": {want.Format(time.RFC3339)}}, "createdBefore")
	if err != nil || !got.Equal(want) {
		t.Fatalf("QueryTime = %v, %v", got, err)
	}
	_, err = QueryTime(url.Values{"createdBefore": {"yesterday"}}, "createdBefore")
	if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "createdBefore") {
		t.Fatalf("invalid QueryTime = %v", err)
	}
}

func TestParseTimeWindowArg(t *testing.T) {
	startWant := time.Date(2026, 7, 15, 10, 0, 0, 0, time.UTC)
	endWant := time.Date(2026, 7, 15, 11, 0, 0, 0, time.UTC)
	start, endText := startWant.Format(time.RFC3339), endWant.Format(time.RFC3339)
	since, end, err := ParseTimeWindowArg(&start, &endText)
	if err != nil || !since.Equal(startWant) || !end.Equal(endWant) {
		t.Fatalf("ParseTimeWindowArg valid = (%v, %v, %v)", since, end, err)
	}
	since, end, err = ParseTimeWindowArg(nil, nil)
	if err != nil || !since.IsZero() || !end.IsZero() {
		t.Fatalf("ParseTimeWindowArg omitted = (%v, %v, %v)", since, end, err)
	}

	sentinel := "FAKE-SECRET-DO-NOT-ECHO-999"
	for _, tc := range []struct {
		name  string
		start *string
		end   *string
		field string
	}{
		{"malformed startTime", &sentinel, nil, "startTime"},
		{"malformed endTime", &start, &sentinel, "endTime"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ParseTimeWindowArg(tc.start, tc.end)
			if !errors.Is(err, ErrBadRequest) {
				t.Fatalf("err = %v, want ErrBadRequest", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.field) || !strings.Contains(msg, "RFC3339") {
				t.Errorf("error %q should name %q and RFC3339", msg, tc.field)
			}
			for _, forbid := range []string{sentinel, "parsing time", "2006-01-02"} {
				if strings.Contains(msg, forbid) {
					t.Errorf("error %q leaked %q", msg, forbid)
				}
			}
		})
	}
}

// TestParseTimeArgTellsOmittedFromEmpty is w2/m1008: nil is an open bound,
// and a present "" is refused like any malformed value, as REST's gate
// refuses `?startTime=`, where ParseTime alone reads "" as omitted.
func TestParseTimeArgTellsOmittedFromEmpty(t *testing.T) {
	want := time.Date(2026, 7, 15, 10, 0, 0, 0, time.UTC)
	str := func(s string) *string { return &s }
	if got, err := ParseTimeArg("startTime", nil); err != nil || !got.IsZero() {
		t.Errorf("omitted = (%v, %v), want an open bound", got, err)
	}
	if got, err := ParseTimeArg("startTime", str(want.Format(time.RFC3339))); err != nil || !got.Equal(want) {
		t.Errorf("valid = (%v, %v), want %v", got, err, want)
	}
	for _, value := range []string{"", "yesterday"} {
		_, err := ParseTimeArg("endTime", str(value))
		if !errors.Is(err, ErrBadRequest) || err.Error() != "bad request: "+TimeRefusalSentence("endTime") {
			t.Errorf("%q = %v, want the endTime refusal", value, err)
		}
	}
	q, _ := url.ParseQuery("startTime=&cursor=x")
	if v := QueryArg(q, "startTime"); v == nil || *v != "" {
		t.Errorf("QueryArg(sent empty) = %v, want a pointer to \"\"", v)
	}
	if v := QueryArg(q, "endTime"); v != nil {
		t.Errorf("QueryArg(absent) = %q, want nil", *v)
	}
}

func TestValidateQueryRange(t *testing.T) {
	now := time.Date(2026, 9, 7, 6, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		start, end time.Time
		bad        bool
	}{
		{"inverted", now, now.Add(-time.Hour), true},
		{"equal", now, now, true},
		{"positive", now.Add(-time.Hour), now, false},
		{"open start", time.Time{}, now, false},
		{"open end", now.Add(-time.Hour), time.Time{}, false},
		{"no bounds", time.Time{}, time.Time{}, false},
	} {
		err := ValidateQueryRange(tc.start, tc.end)
		if tc.bad {
			// Render's metrics reads answer this sentence alone (w6/316).
			if !errors.Is(err, ErrBadRequest) || err.Error() != "end time must be after start time" {
				t.Errorf("%s = %v, want Render's range sentence", tc.name, err)
			}
		} else if err != nil {
			t.Errorf("%s = %v", tc.name, err)
		}
	}
}

// The cap log and metrics reads share clamps a start, measured back from the
// window's end or from now when that is earlier or open (w8/374, w6/m869).
func TestCapQueryStart(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name            string
		max             int
		start, end, out time.Time
	}{
		{"inside the cap", 24, now.Add(-time.Hour), now, now.Add(-time.Hour)},
		{"past the cap, open end", 24, now.Add(-48 * time.Hour), time.Time{}, now.Add(-24 * time.Hour)},
		{"past the cap, end in the past", 24, now.Add(-72 * time.Hour), now.Add(-24 * time.Hour), now.Add(-48 * time.Hour)},
		{"past the cap, end ahead", 24, now.Add(-48 * time.Hour), now.Add(240 * time.Hour), now.Add(-24 * time.Hour)},
		{"open start", 24, time.Time{}, now, time.Time{}},
		{"no cap", 0, now.Add(-480 * time.Hour), now, now.Add(-480 * time.Hour)},
	} {
		if got := CapQueryStart(tc.max, now, tc.start, tc.end); !got.Equal(tc.out) {
			t.Errorf("%s: CapQueryStart = %s, want %s", tc.name, got, tc.out)
		}
	}
}

func TestQueryTimeWindow(t *testing.T) {
	before := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)
	after := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	got, err := QueryTimeWindow(url.Values{
		"createdBefore": {before.Format(time.RFC3339)},
		"createdAfter":  {after.Format(time.RFC3339)},
	}, "createdBefore", "createdAfter")
	if err != nil || !got.Before.Equal(before) || !got.After.Equal(after) {
		t.Fatalf("QueryTimeWindow = %+v, %v", got, err)
	}

	// An absent pair is the zero window, not an error.
	if got, err = QueryTimeWindow(url.Values{}, "createdBefore", "createdAfter"); err != nil || (TimeWindow{}) != got {
		t.Fatalf("absent window = %+v, %v; want zero value", got, err)
	}

	// Either malformed bound is a bad request naming the offending key, so a
	// caller never sees its filter silently ignored.
	for _, key := range []string{"createdBefore", "createdAfter"} {
		_, err := QueryTimeWindow(url.Values{key: {"yesterday"}}, "createdBefore", "createdAfter")
		if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=yesterday = %v, want a bad request naming %s", key, err, key)
		}
	}
}

func TestTimeWindowContains(t *testing.T) {
	at := func(day int) time.Time { return time.Date(2026, 7, day, 0, 0, 0, 0, time.UTC) }
	stamp := func(day int) string { return at(day).Format(time.RFC3339) }

	cases := []struct {
		name   string
		window TimeWindow
		raw    string
		want   bool
	}{
		{"zero window admits everything", TimeWindow{}, stamp(15), true},
		{"before excludes later", TimeWindow{Before: at(10)}, stamp(15), false},
		{"before admits earlier", TimeWindow{Before: at(10)}, stamp(5), true},
		{"after excludes earlier", TimeWindow{After: at(10)}, stamp(5), false},
		{"after admits later", TimeWindow{After: at(10)}, stamp(15), true},
		{"both bounds admit the middle", TimeWindow{Before: at(20), After: at(10)}, stamp(15), true},
		{"both bounds exclude outside", TimeWindow{Before: at(20), After: at(10)}, stamp(25), false},
		// Render's bounds are exclusive on both ends.
		{"equal to before is excluded", TimeWindow{Before: at(10)}, stamp(10), false},
		{"equal to after is excluded", TimeWindow{After: at(10)}, stamp(10), false},
		// A timestamp the window cannot place is admitted, never silently
		// dropped (w2/m51): records pre-dating timestamp stamping have an empty
		// value, and a malformed one is likewise not evidence of exclusion.
		{"empty timestamp is admitted", TimeWindow{Before: at(10)}, "", true},
		{"unparseable timestamp is admitted", TimeWindow{Before: at(10)}, "not-a-time", true},
		{"empty timestamp with zero window", TimeWindow{}, "", true},
	}
	for _, c := range cases {
		if got := c.window.Contains(c.raw); got != c.want {
			t.Errorf("%s: Contains(%q) = %v, want %v", c.name, c.raw, got, c.want)
		}
	}
}

func TestParseEnum(t *testing.T) {
	// Absent means unfiltered, and an allowed value passes through unchanged.
	for _, value := range []string{"", "pending", "verified"} {
		got, err := ParseEnum("verificationStatus", value, "pending", "verified")
		if err != nil || got != value {
			t.Errorf("ParseEnum(%q) = (%q, %v), want (%q, nil)", value, got, err, value)
		}
	}

	// An unrecognized value names both the parameter and the accepted
	// vocabulary, so every surface reports the same 400.
	_, err := ParseEnum("verificationStatus", "maybe", "pending", "verified")
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("unknown value = %v, want ErrBadRequest", err)
	}
	for _, want := range []string{"verificationStatus", "must be one of", "pending|verified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestFilter(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	even := func(n int) bool { return n%2 == 0 }

	if got := Filter(items, even); !slices.Equal(got, []int{2, 4}) {
		t.Errorf("Filter(even) = %v, want [2 4]", got)
	}
	if !slices.Equal(items, []int{1, 2, 3, 4, 5}) {
		t.Errorf("Filter mutated its input: %v", items)
	}
	if got := Filter(items, func(int) bool { return true }); !slices.Equal(got, items) {
		t.Errorf("Filter(always) = %v, want the input unchanged", got)
	}
	if got := Filter(items, func(int) bool { return false }); len(got) != 0 {
		t.Errorf("Filter(never) = %v, want empty", got)
	}
	if got := Filter(nil, even); len(got) != 0 {
		t.Errorf("Filter(nil) = %v, want empty", got)
	}
}

func TestPageParams(t *testing.T) {
	q := func(s string) url.Values { v, _ := url.ParseQuery(s); return v }
	cases := []struct {
		raw       string
		wantAfter string
		wantLimit int
	}{
		{"", "", DefaultPageLimit},                  // absent ⇒ default 20
		{"limit=5", "", 5},                          // honored
		{"limit=0", "", 1},                          // clamp min
		{"limit=-3", "", 1},                         // clamp min
		{"limit=1000", "", MaxPageLimit},            // clamp max
		{"limit=notanint", "", DefaultPageLimit},    // unparseable ⇒ default
		{"cursor=tea-9", "tea-9", DefaultPageLimit}, // cursor passthrough
		{"cursor=tea-9&limit=2", "tea-9", 2},        // both
	}
	for _, c := range cases {
		after, limit := PageParams(q(c.raw))
		if after != c.wantAfter || limit != c.wantLimit {
			t.Errorf("PageParams(%q) = (%q, %d), want (%q, %d)", c.raw, after, limit, c.wantAfter, c.wantLimit)
		}
	}
}

func TestPage(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e"}
	id := func(s string) string { return s }
	join := func(ss []string) string { return strings.Join(ss, "") }

	cases := []struct {
		name  string
		after string
		limit int
		want  string
	}{
		{"head within limit", "", 3, "abc"},
		{"head over limit", "", 10, "abcde"},
		{"after cursor", "b", 2, "cd"},
		{"after cursor to end", "c", 10, "de"},
		{"after last ⇒ empty", "e", 5, ""},
		{"unknown cursor ⇒ empty", "zzz", 5, ""},
		{"limit 1", "", 1, "a"},
	}
	for _, c := range cases {
		got := join(Page(items, c.after, c.limit, id))
		if got != c.want {
			t.Errorf("%s: Page(after=%q, limit=%d) = %q, want %q", c.name, c.after, c.limit, got, c.want)
		}
	}

	// nil input is safe and yields an empty page, never a panic.
	if got := Page(nil, "", 10, id); len(got) != 0 {
		t.Errorf("Page(nil) = %v, want empty", got)
	}
}

func TestStablePage(t *testing.T) {
	items := []string{"d", "b", "c", "a"}
	id := func(s string) string { return s }

	// No paging args means compatibility mode: the full slice and its original
	// ordering are preserved exactly.
	if got := StablePage(items, "", DefaultPageLimit, false, id); !slices.Equal(got, items) {
		t.Fatalf("omitted paging args = %v, want original %v", got, items)
	}

	// Once paging is requested, the cursor order is deterministic without
	// mutating the backing-store order supplied by the caller.
	if got := StablePage(items, "", 2, true, id); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("first stable page = %v, want [a b]", got)
	}
	if got := StablePage(items, "b", 2, true, id); !slices.Equal(got, []string{"c", "d"}) {
		t.Fatalf("second stable page = %v, want [c d]", got)
	}
	if !slices.Equal(items, []string{"d", "b", "c", "a"}) {
		t.Fatalf("StablePage mutated input: %v", items)
	}
}

// TestPageLimitOrDefaultTreatsZeroAsAbsent pins the distinction that makes this
// a separate function from PageLimit, which is the whole reason it exists: for
// a typed adapter argument 0 means OMITTED, and PageLimit would clamp it UP to
// 1 rather than defaulting it — serving one item per page. list_environments
// shipped that way (it called PageLimit directly), and it is invisible except
// in the page size, so the seam is pinned here for every consumer at once.
func TestPageLimitOrDefaultTreatsZeroAsAbsent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		want  int
	}{
		{"absent defaults", 0, DefaultPageLimit},
		{"in range passes through", 7, 7},
		{"oversized clamps", MaxPageLimit + 50, MaxPageLimit},
		{"exactly the max is kept", MaxPageLimit, MaxPageLimit},
		// A negative is a caller error, not an absence: it clamps to the floor
		// like any other out-of-range value rather than silently becoming a
		// default page. Callers that want negatives treated as absent keep
		// their own `< 1` branch (see this function's doc).
		{"negative clamps to the floor", -5, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PageLimitOrDefault(tc.limit); got != tc.want {
				t.Errorf("PageLimitOrDefault(%d) = %d, want %d", tc.limit, got, tc.want)
			}
		})
	}
	// The contrast that motivates the function at all.
	if PageLimit(0) == PageLimitOrDefault(0) {
		t.Error("PageLimit and PageLimitOrDefault agree on 0; the distinction this function exists for is gone")
	}
}

// TestPageLimitOrAbsentTreatsAnyNonPositiveAsAbsent pins the second, more
// forgiving of core's two limit rules, and — crucially — pins how it DIFFERS
// from PageLimitOrDefault. The two are one character apart at the call site and
// disagree on exactly one input, the negative: this one answers with a default
// page, the other with the one-row floor. A list that picks the wrong one is
// not a compile error and not a visible failure, only a differently sized page.
func TestPageLimitOrAbsentTreatsAnyNonPositiveAsAbsent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		want  int
	}{
		{"absent defaults", 0, DefaultPageLimit},
		{"negative is absent too", -5, DefaultPageLimit},
		{"in range passes through", 7, 7},
		{"exactly the max is kept", MaxPageLimit, MaxPageLimit},
		// The arm three separate lists got wrong by folding it in with "absent":
		// an oversized limit must clamp DOWN TO THE MAX, never back to the
		// default, or asking for more returns less than asking for nothing.
		{"oversized clamps to the max, not the default", MaxPageLimit + 400, MaxPageLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PageLimitOrAbsent(tc.limit); got != tc.want {
				t.Errorf("PageLimitOrAbsent(%d) = %d, want %d", tc.limit, got, tc.want)
			}
		})
	}

	// The one input the two rules disagree on. If this ever passes, they have
	// collapsed into each other and one of the call sites is now wrong.
	if PageLimitOrAbsent(-5) == PageLimitOrDefault(-5) {
		t.Error("PageLimitOrAbsent and PageLimitOrDefault agree on a negative; " +
			"the distinction the two helpers exist for is gone")
	}
}

func TestValidateOptionalPageLimit(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	for _, tc := range []struct {
		name    string
		in      *int
		want    int
		wantSet bool
		wantErr string // Render's sentence (w6/361); "" when accepted
	}{
		{"nil is omitted", nil, 0, false, ""},
		{"min bound accepted", intPtr(1), 1, true, ""},
		{"mid range accepted", intPtr(20), 20, true, ""},
		{"max bound accepted", intPtr(MaxPageLimit), MaxPageLimit, true, ""},
		{"explicit zero rejected", intPtr(0), 0, true, "limit must be greater than 0"},
		{"negative rejected", intPtr(-1), 0, true, "invalid limit: negative"},
		{"above max rejected", intPtr(MaxPageLimit + 1), 0, true, "invalid limit: too large"},
		{"large value rejected", intPtr(500), 0, true, "invalid limit: too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, set, err := ValidateOptionalPageLimit(tc.in)
			if tc.wantErr != "" {
				if !errors.Is(err, ErrBadRequest) || err.Error() != "bad request: "+tc.wantErr {
					t.Fatalf("err = %v, want ErrBadRequest %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err = %v", err)
			}
			if got != tc.want || set != tc.wantSet {
				t.Errorf("got (%d, %v), want (%d, %v)", got, set, tc.want, tc.wantSet)
			}
		})
	}
	if got, err := ZeroRefused.PageLimitOrDefault(nil); err != nil || got != DefaultPageLimit {
		t.Errorf("ZeroRefused.PageLimitOrDefault(nil) = (%d, %v), want (%d, nil)", got, err, DefaultPageLimit)
	}
	if _, err := ZeroRefused.PageLimitOrDefault(intPtr(0)); !errors.Is(err, ErrBadRequest) {
		t.Errorf("ZeroRefused.PageLimitOrDefault(0) err = %v, want ErrBadRequest", err)
	}
}

// TestAZeroLimitReadsItsListsPage: an explicit zero is the page its list's
// ZeroLimit names, spelled as Render's parser reads one (`0`, `-0`, `+0`,
// `00`), on REST's query and a typed adapter alike, and a deep clamp lets that
// page through; every other value is judged as before (w6/m1164).
func TestAZeroLimitReadsItsListsPage(t *testing.T) {
	zero := 0
	for _, z := range []ZeroLimit{ZeroEmpty, ZeroFirstThousand, ZeroEveryRow} {
		for _, raw := range []string{"0", "-0", "+0", "00"} {
			if after, got := z.PageParams(url.Values{"limit": {raw}, "cursor": {"c"}}); got != int(z) || after != "c" {
				t.Errorf("%d.PageParams(limit=%s) = (%q, %d), want (c, %d)", z, raw, after, got, z)
			}
			if got, err := z.QueryPageLimit(url.Values{"limit": {raw}}); err != nil || got != int(z) {
				t.Errorf("%d.QueryPageLimit(limit=%s) = (%d, %v), want %d", z, raw, got, err, z)
			}
		}
		if got, set, err := z.OptionalPageLimit(&zero); err != nil || !set || got != int(z) {
			t.Errorf("%d.OptionalPageLimit(0) = (%d, %v, %v), want (%d, true, nil)", z, got, set, err, z)
		}
		if _, after := z.PageParams(url.Values{"limit": {"7"}}); after != 7 {
			t.Errorf("%d.PageParams(limit=7) = %d, want 7", z, after)
		}
		if _, got := z.PageParams(url.Values{}); got != DefaultPageLimit {
			t.Errorf("%d.PageParams() = %d, want the default page", z, got)
		}
		if got, err := z.QueryPageLimit(url.Values{"limit": {"-1"}}); err == nil {
			t.Errorf("%d.QueryPageLimit(limit=-1) = %d, want a refusal", z, got)
		}
	}
	if _, got := ZeroRefused.PageParams(url.Values{"limit": {"0"}}); got != 1 {
		t.Errorf("ZeroRefused.PageParams(limit=0) = %d, want PageParams' floor of 1", got)
	}
	if _, _, err := ZeroRefused.OptionalPageLimit(&zero); !errors.Is(err, ErrBadRequest) {
		t.Errorf("ZeroRefused.OptionalPageLimit(0) err = %v, want the refusal", err)
	}
	for _, tc := range []struct {
		z            ZeroLimit
		limit, clamp int
		orAbsent     int
	}{
		{ZeroEveryRow, int(ZeroEveryRow), int(ZeroEveryRow), int(ZeroEveryRow)},
		{ZeroFirstThousand, 1000, 1000, 1000},
		{ZeroFirstThousand, 999, MaxPageLimit, MaxPageLimit},
		{ZeroFirstThousand, int(ZeroEveryRow), MaxPageLimit, MaxPageLimit},
		// No row is the adapter's to answer: below it a zero is also absent.
		{ZeroEmpty, 0, 1, DefaultPageLimit},
		{ZeroRefused, 0, 1, DefaultPageLimit},
	} {
		if got := tc.z.PageLimit(tc.limit); got != tc.clamp {
			t.Errorf("%d.PageLimit(%d) = %d, want %d", tc.z, tc.limit, got, tc.clamp)
		}
		if got := tc.z.PageLimitOrAbsent(tc.limit); got != tc.orAbsent {
			t.Errorf("%d.PageLimitOrAbsent(%d) = %d, want %d", tc.z, tc.limit, got, tc.orAbsent)
		}
	}
}

func TestTimestampLessIsChronological(t *testing.T) {
	ordered := []string{
		"2026-10-03T11:34:27.999999999Z",
		"2026-10-03T11:34:28Z",
		"2026-10-03T11:34:28.5Z",
		"2026-10-03T11:34:28.92Z",
		"2026-10-03T11:34:28.922Z",
		"2026-10-03T11:34:29Z",
	}
	for i := range ordered {
		for j := range ordered {
			if got := TimestampLess(ordered[i], ordered[j]); got != (i < j) {
				t.Errorf("TimestampLess(%s, %s) = %v, want %v", ordered[i], ordered[j], got, i < j)
			}
		}
	}
	if !TimestampLess("garbage-a", "garbage-b") || TimestampLess("garbage-b", "garbage-a") {
		t.Error("unparseable stamps must fall back to string order")
	}
}

func TestQueryLimit64NeverEchoesCallerInput(t *testing.T) {
	const sentinel = "SECRET_LIMIT_INPUT_999"
	q := url.Values{"limit": {sentinel}}
	_, err := QueryLimit64(q, "limit")
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("QueryLimit64(%q) = %v, want ErrBadRequest", sentinel, err)
	}
	if strings.Contains(err.Error(), sentinel) || strings.Contains(err.Error(), "strconv.ParseInt") {
		t.Fatalf("QueryLimit64 leaked caller input or strconv internals: %v", err)
	}
	if _, err := ParseLimitRange64("limit", sentinel, 100); !errors.Is(err, ErrBadRequest) ||
		strings.Contains(err.Error(), sentinel) || strings.Contains(err.Error(), "strconv.ParseInt") {
		t.Fatalf("ParseLimitRange64(%q) = %v, want value-free ErrBadRequest", sentinel, err)
	}
	if got, err := ParseLimitRange64("limit", "", 100); err != nil || got != 0 {
		t.Fatalf("ParseLimitRange64 empty = (%d, %v), want (0, nil)", got, err)
	}
	if got, err := ParseLimitRange64("limit", "42", 100); err != nil || got != 42 {
		t.Fatalf("ParseLimitRange64(42) = (%d, %v), want (42, nil)", got, err)
	}
}

// w6/361: a limit sent empty is absent, as on every Render list and log read
// (read live 2026-12-23); w2/m1039 had refused it.
func TestQueryLimitRange64ReadsAnEmptyLimitAsAbsent(t *testing.T) {
	for _, q := range []url.Values{{}, {"limit": {""}}, {"limit": {"", "abc"}}} {
		if n, err := QueryLimitRange64(q, "limit", 100); n != 0 || err != nil {
			t.Errorf("%v = %d, %v; want 0, nil", q, n, err)
		}
	}
	if n, err := QueryLimitRange64(url.Values{"limit": {"7"}}, "limit", 100); n != 7 || err != nil {
		t.Errorf("limit=7 = %d, %v", n, err)
	}
	_, err := QueryLimitRange64(url.Values{"limit": {"101"}}, "limit", 100)
	if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "invalid limit: too large") {
		t.Errorf("limit=101 = %v; want Render's too large", err)
	}
}
