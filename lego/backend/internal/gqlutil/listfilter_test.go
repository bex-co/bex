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

package gqlutil

import (
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestListFilterOfWindowsAndNames(t *testing.T) {
	at := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	f, err := ListFilterOf(map[string]any{
		"name":         []any{"a", "b"},
		"createdAfter": "2026-07-01T00:00:00Z", "updatedBefore": "2026-08-01T00:00:00Z",
	}, core.FilterFieldTimes)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Keep("a", at, at) || f.Keep("c", at, at) || f.Keep("a", at.AddDate(0, -1, 0), at) || f.Keep("a", at, at.AddDate(0, 2, 0)) {
		t.Errorf("Keep disagrees with the filter: %+v", f)
	}
}

// TestListFilterOfRefusesWhatRESTRefuses holds each refusal to the sentence
// REST's gate answers for the list's decoder (w6/417).
func TestListFilterOfRefusesWhatRESTRefuses(t *testing.T) {
	const schema = `could not parse filter parameters: schema: error converting value for `
	for _, tc := range []struct {
		name  string
		args  map[string]any
		times core.ListTimes
		want  string
	}{
		{"an unparseable time", map[string]any{"createdAfter": "yesterday"}, core.FilterFieldTimes,
			"invalid filter parameter: could not parse input yesterday for field createdAfter"},
		{"an empty time", map[string]any{"updatedBefore": ""}, core.FilterFieldTimes,
			"invalid filter parameter: could not parse input  for field updatedBefore"},
		{"a time not made of an id's characters", map[string]any{"createdBefore": "2026-02-30T00:00:00Z"}, core.FilterFieldTimes,
			"invalid filter parameter: could not parse input for field createdBefore"},
		{"two unparseable times", map[string]any{"createdAfter": "x", "updatedBefore": "y"}, core.FilterFieldTimes,
			"invalid filter parameter: could not parse input x for field createdAfter"},
		{"an unparseable time", map[string]any{"createdAfter": "yesterday"}, core.SchemaDecodedTimes,
			schema + `"createdAfter". Details: parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`},
		{"an empty time", map[string]any{"updatedBefore": ""}, core.SchemaDecodedTimes,
			schema + `"updatedBefore". Details: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`},
		{"a time not made of an id's characters", map[string]any{"createdBefore": "2026-02-30T00:00:00Z"}, core.SchemaDecodedTimes,
			schema + `"createdBefore"`},
		{"two unparseable times", map[string]any{"createdBefore": "x", "updatedAfter": "y"}, core.SchemaDecodedTimes,
			schema + `"createdBefore". Details: parsing time "x" as "2006-01-02T15:04:05Z07:00": cannot parse "x" as "2006" (and 1 other error)`},
		{"an inverted window", map[string]any{"createdAfter": "2026-08-01T00:00:00Z", "createdBefore": "2026-07-01T00:00:00Z"},
			core.SchemaDecodedTimes, "bad request: createdAfter must be before or equal to createdBefore"},
	} {
		_, err := ListFilterOf(tc.args, tc.times)
		if err == nil || err.Error() != tc.want || !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s (%d): err = %v, want %q", tc.name, tc.times, err, tc.want)
		}
	}
}

func TestDatastoreFilterRefusesAnUnknownEnum(t *testing.T) {
	for _, args := range []map[string]any{{"region": []any{"mars"}}, {"suspended": []any{"maybe"}}} {
		if _, err := DatastoreFilterOf(args, AnySuspended); err == nil {
			t.Errorf("%v: no refusal", args)
		}
	}
	keep, err := DatastoreFilterOf(map[string]any{"name": []any{"db-1"}, "region": []any{"oregon"}}, AnySuspended)
	if err != nil {
		t.Fatal(err)
	}
	if !keep(DatastoreRow{ID: "db-1", Name: "other", Region: "oregon"}) || keep(DatastoreRow{Name: "db-1", Region: "ohio"}) {
		t.Error("a name matches the row's id or name, and the region must match")
	}
}
