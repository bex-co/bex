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
	"testing"
	"time"
)

func TestListFilterOfWindowsAndNames(t *testing.T) {
	at := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	f, err := ListFilterOf(map[string]any{
		"name":         []any{"a", "b"},
		"createdAfter": "2026-07-01T00:00:00Z", "updatedBefore": "2026-08-01T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !f.Keep("a", at, at) || f.Keep("c", at, at) || f.Keep("a", at.AddDate(0, -1, 0), at) || f.Keep("a", at, at.AddDate(0, 2, 0)) {
		t.Errorf("Keep disagrees with the filter: %+v", f)
	}
}

func TestListFilterOfRefusesWhatRESTRefuses(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"an unparseable time": {"createdAfter": "yesterday"},
		"an empty time":       {"updatedBefore": ""},
		"an inverted window":  {"createdAfter": "2026-08-01T00:00:00Z", "createdBefore": "2026-07-01T00:00:00Z"},
	} {
		if _, err := ListFilterOf(args); err == nil {
			t.Errorf("%s: no refusal", name)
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
