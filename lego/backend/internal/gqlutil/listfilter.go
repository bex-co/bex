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
	"slices"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
)

// ListFilterArgs adds the filters Render's REST lists share (name,
// created* and updated*) to a list's arguments, so a GraphQL list declares the
// ones REST declares (w2/117).
func ListFilterArgs(args graphql.FieldConfigArgument) graphql.FieldConfigArgument {
	if args == nil {
		args = graphql.FieldConfigArgument{}
	}
	args["name"] = Arg(graphql.NewList(graphql.NewNonNull(graphql.String)))
	for _, key := range []string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter"} {
		args[key] = Arg(graphql.String)
	}
	return args
}

// ListFilter is the row predicate ListFilterArgs' arguments describe.
type ListFilter struct {
	// Names are the name argument's elements as REST reads its pieces: each
	// as sent, a blank one dropped (core.ListValues).
	Names []string
	// NamesNothing is a name argument of blank elements alone, which the
	// services and projects lists read as a name no row holds
	// (core.ListNamesNothing, w6/414).
	NamesNothing     bool
	Created, Updated core.TimeWindow
}

// ListFilterOf reads ListFilterArgs' arguments, refusing a time REST would
// refuse with the same sentence: the one times words for the list's REST
// twin (core.ListTimes). An inverted window keeps no row, as on REST
// (core.QueryTimeWindow); a list that refuses one reads OrderedListFilterOf.
func ListFilterOf(args map[string]any, times core.ListTimes) (ListFilter, error) {
	names := StringList(args["name"])
	f := ListFilter{Names: core.ListValues(names), NamesNothing: core.ListNamesNothing(names)}
	fields := []string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter"}
	values := make([]*string, len(fields))
	for i, field := range fields {
		values[i] = StrPtr(args, field)
	}
	parsed, err := times.ParseArgs(fields, values)
	if err != nil {
		return ListFilter{}, err
	}
	f.Created = core.TimeWindow{Before: parsed[0], After: parsed[1]}
	f.Updated = core.TimeWindow{Before: parsed[2], After: parsed[3]}
	return f, nil
}

// OrderedListFilterOf is ListFilterOf for a list that refuses an inverted
// window, the created pair first (core.QueryOrderedTimeWindow).
func OrderedListFilterOf(args map[string]any, times core.ListTimes) (ListFilter, error) {
	f, err := ListFilterOf(args, times)
	if err != nil {
		return ListFilter{}, err
	}
	if err := f.Created.Validate("createdBefore", "createdAfter"); err != nil {
		return ListFilter{}, err
	}
	if err := f.Updated.Validate("updatedBefore", "updatedAfter"); err != nil {
		return ListFilter{}, err
	}
	return f, nil
}

// HasName reports whether name passes the name filter (no name filter passes all).
func (f ListFilter) HasName(name string) bool {
	return len(f.Names) == 0 || slices.Contains(f.Names, name)
}

// Keep reports whether a row with a name and timestamps passes the filter.
func (f ListFilter) Keep(name string, created, updated time.Time) bool {
	return f.HasName(name) && f.Created.ContainsTime(created) && f.Updated.ContainsTime(updated)
}

// KeepRFC3339 is Keep for a row whose timestamps are RFC3339 strings, which
// admits a timestamp it cannot place, as REST does.
func (f ListFilter) KeepRFC3339(name, created, updated string) bool {
	return f.HasName(name) && f.Created.Contains(created) && f.Updated.Contains(updated)
}

// RegionFilterEnum is the region enum Render's list endpoints pin for their
// region filter, in Render's order (the census holds the sentence to REST's).
var RegionFilterEnum = []string{"frankfurt", "oregon", "ohio", "singapore", "virginia"}

// DatastoreRow is what the Postgres and Key Value lists filter on.
type DatastoreRow struct {
	ID, Name, EnvironmentID, Region, Suspended, CreatedAt, UpdatedAt string
}

// DatastoreFilterArgs adds the filters GET /v1/postgres and /v1/key-value
// share (name, environmentId, region, suspended, created*, updated*).
func DatastoreFilterArgs(args graphql.FieldConfigArgument) graphql.FieldConfigArgument {
	for _, key := range []string{"environmentId", "region", "suspended"} {
		args[key] = Arg(graphql.NewList(graphql.NewNonNull(graphql.String)))
	}
	return ListFilterArgs(args)
}

// DatastoreFilterOf reads DatastoreFilterArgs' arguments as REST's predicate:
// a time is refused in the schema decoder's words (core.SchemaDecodedTimes),
// a name matches the row's name or id, a timestamp it cannot place passes,
// and suspended reads the suspended argument as the list's REST filter does,
// returning the values a row may hold (none for every row).
func DatastoreFilterOf(args map[string]any, readSuspended func([]string) ([]string, error)) (func(DatastoreRow) bool, error) {
	f, err := OrderedListFilterOf(args, core.SchemaDecodedTimes)
	if err != nil {
		return nil, err
	}
	var envIDs []string
	for _, e := range core.ListValues(StringList(args["environmentId"])) {
		envIDs = append(envIDs, id.EnvironmentPublicID(e))
	}
	regions := StringList(args["region"])
	for _, region := range regions {
		if _, err := core.ParseEnum("region", region, RegionFilterEnum...); err != nil {
			return nil, err
		}
	}
	suspended, err := readSuspended(StringList(args["suspended"]))
	if err != nil {
		return nil, err
	}
	return func(r DatastoreRow) bool {
		return (len(f.Names) == 0 || f.HasName(r.Name) || f.HasName(r.ID)) &&
			(len(envIDs) == 0 || slices.Contains(envIDs, r.EnvironmentID)) &&
			(len(regions) == 0 || slices.Contains(regions, r.Region)) &&
			(len(suspended) == 0 || slices.Contains(suspended, r.Suspended)) &&
			f.Created.Contains(r.CreatedAt) && f.Updated.Contains(r.UpdatedAt)
	}, nil
}

// AnySuspended reads a suspended argument as a list of alternatives, each
// one of Render's two values or the named 400: GET /v1/key-value's
// suspended, a bex extension (w5/060).
func AnySuspended(values []string) ([]string, error) {
	for _, value := range values {
		if _, err := core.ParseEnum("suspended", value, core.RenderSuspended, core.RenderNotSuspended); err != nil {
			return nil, err
		}
	}
	return values, nil
}
