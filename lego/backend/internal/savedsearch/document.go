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

// Package savedsearch is the model of a project's observability view (w3/m505,
// docs/ADR010-observability.md § Project views): Render's saved-search types,
// its versioned filter document, the one validator every read and write path
// shares, and the rule that narrows a project's resources to a view's scope.
// It is a leaf: the projects feature serves the views and the logs feature
// reads a view's scope, and neither depends on the other.
package savedsearch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's SavedSearchType, less WORKFLOW_RUNS: Render Workflows is a bex
// non-goal (ADR018), so no view of that type exists.
const (
	TypeApplicationLogs = "APPLICATION_LOGS"
	TypeMetrics         = "METRICS"
	TypeRequestLogs     = "REQUEST_LOGS"
)

// Types lists the view types in Render's enum order.
var Types = []string{TypeApplicationLogs, TypeMetrics, TypeRequestLogs}

// Version is the only filter document version Render writes.
const Version = 1

// Render's filter operators: CONTAINS is Text Search's, and only its.
const (
	OpContains = "CONTAINS"
	OpIs       = "IS"
	OpIsNot    = "IS_NOT"
)

var operators = []string{OpContains, OpIs, OpIsNot}

// The filter fields, in Render's saved-search field enum's spellings (its
// dashboard bundle, 2026-11-19, ADR010). The time range is no filter row: it
// is the document's top-level timeRange.relative.
const (
	FieldEnvironment  = "ENVIRONMENT"
	FieldResource     = "RESOURCE"
	FieldResourceType = "RESOURCE_TYPE"
	FieldLevel        = "LEVEL"
	FieldInstance     = "INSTANCE"
	FieldTextSearch   = "TEXT_SEARCH"
	FieldMethod       = "METHOD"
	FieldStatusCode   = "STATUS_CODE"
	FieldHost         = "HOST"
	FieldPath         = "PATH"
)

// bex's own spellings before w3/083, in every view stored until migration
// 0316 rewrote them: Text Search as TEXT with IS, and the time range as a
// TIME_RANGE row taking IS and one preset. Parse still reads them, into
// Render's shape, so a client or a link that kept one goes on working.
const (
	legacyFieldText      = "TEXT"
	legacyFieldTimeRange = "TIME_RANGE"
)

// The Resource Types a view narrows to, Services (every service, a static site
// included), Cron jobs, Postgres and Key Value, in Render's spellings: its
// dashboard writes them into a view's document and sends them as a metrics
// query's RESOURCE_TYPE filter (its project-metrics-config chunk, read
// 2026-12-08, w2/m852).
const (
	ResourceTypeService  = "server"
	ResourceTypeCronJob  = "cron_job"
	ResourceTypePostgres = "postgres"
	ResourceTypeKeyValue = "redis"
)

// RenderResourceTypes lists Render's Resource Types in its order, for a
// refusal that names what a value may be.
var RenderResourceTypes = []string{ResourceTypeService, ResourceTypeCronJob, ResourceTypePostgres, ResourceTypeKeyValue}

// legacyResourceTypes are bex's own spellings of the same four, which its
// dashboard wrote until w2/088 and migration 0385 rewrote. Parse reads them
// as Render's, so a client or a link that kept one goes on working.
var legacyResourceTypes = map[string]string{
	"SERVICE":   ResourceTypeService,
	"CRON_JOB":  ResourceTypeCronJob,
	"POSTGRES":  ResourceTypePostgres,
	"KEY_VALUE": ResourceTypeKeyValue,
}

// CanonicalResourceType is a Resource Type value in either spelling, Render's
// or bex's earlier one, as Render's; false for any other value.
func CanonicalResourceType(v string) (string, bool) {
	if t, ok := legacyResourceTypes[v]; ok {
		return t, true
	}
	if slices.Contains(RenderResourceTypes, v) {
		return v, true
	}
	return "", false
}

// CanonicalResourceTypes is each value CanonicalResourceType knows, in
// Render's spelling, dropping the rest.
func CanonicalResourceTypes(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if t, ok := CanonicalResourceType(v); ok {
			out = append(out, t)
		}
	}
	return out
}

// timeRanges are the presets a view's timeRange.relative names: the
// dashboard's Metrics ladder, Render's log ranges (Last hour … Last 30 days)
// plus the 30m and 12h a metrics view adds. A log view's editor offers only
// Render's log ranges, and a log explorer opens a stored 30m or 12h on the
// nearest of them (w3/100).
var timeRanges = []string{"30m", "1h", "4h", "12h", "24h", "2d", "7d", "14d", "30d"}

// fieldsByType is which filter fields each view type's editor offers (the
// capture's table, less Time Range, which every type takes as timeRange). A
// metrics view narrows only its resources (w3/m508): its charts have no line
// to filter.
var fieldsByType = map[string][]string{
	TypeApplicationLogs: {FieldEnvironment, FieldResource, FieldResourceType, FieldLevel, FieldInstance, FieldTextSearch},
	TypeRequestLogs:     {FieldEnvironment, FieldResource, FieldResourceType, FieldLevel, FieldInstance, FieldMethod, FieldStatusCode, FieldHost, FieldPath},
	TypeMetrics:         {FieldEnvironment, FieldResource, FieldResourceType},
}

// fieldOperators are the operators a field takes, as Render's Edit view
// offers them (w3/m523): Environment `is` one value, Text Search `contains`,
// and every other field `is one of` and `is not one of`.
func fieldOperators(field string) []string {
	switch field {
	case FieldEnvironment:
		return []string{OpIs}
	case FieldTextSearch:
		return []string{OpContains}
	}
	return []string{OpIs, OpIsNot}
}

// Bounds on one document, so a stored view cannot grow without limit.
const (
	maxValues       = 50
	maxValueBytes   = 512
	maxDisplayBytes = 4096
)

// Filter is one condition row: a field, an operator and the values it takes.
type Filter struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// Document is Render's saved-search filter document, `{version, filters,
// timeRange: {relative}, display}` (its SavedViewFiltersModal, w3/083).
// Display is a metrics view's display options (Render's aggregationMethod,
// requestGroupBy, groupBy, rootTasksOnly), kept as written. The dashboard's
// Service Metrics page opens a view on its aggregationMethod and
// requestGroupBy (w2/m854), so those two take Render's values only
// (displayChoices); every other key round-trips unread.
type Document struct {
	Filters   []Filter        `json:"filters"`
	Version   int             `json:"version"`
	TimeRange *TimeRange      `json:"timeRange,omitempty"`
	Display   json.RawMessage `json:"display,omitempty"`
}

// TimeRange is a view's default range: one preset, the range its page reads
// when the URL names none.
type TimeRange struct {
	Relative string `json:"relative"`
}

// Default is the document of Render's default views: no filters.
func Default() Document { return Document{Filters: []Filter{}, Version: Version} }

// ValidType reports whether t is a view type bex serves.
func ValidType(t string) bool { return slices.Contains(Types, t) }

// CheckType refuses a view type bex does not serve, naming the types it does
// and never the one sent (w22/m1214).
func CheckType(t string) error {
	if ValidType(t) {
		return nil
	}
	return fmt.Errorf("%w: type must be one of %s", core.ErrBadRequest, strings.Join(Types, "|"))
}

// knownField reports whether f is a filter field some view type takes: a
// name from Render's closed field enum, which a refusal may repeat.
func knownField(f string) bool {
	for _, fields := range fieldsByType {
		if slices.Contains(fields, f) {
			return true
		}
	}
	return false
}

// Parse decodes and validates a filter document for a view of type viewType,
// in Render's shape and spellings or bex's earlier ones, and returns it in
// Render's.
// Every refusal is core.ErrBadRequest naming what it objects to: a field, the
// rule or the values it accepts, never a value the caller sent (w22/m1214).
func Parse(raw []byte, viewType string) (Document, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		return Document{}, notADocument(err)
	}
	if dec.More() {
		return Document{}, fmt.Errorf("%w: filterDocument is not a filter document: trailing data", core.ErrBadRequest)
	}
	if doc.Filters == nil {
		doc.Filters = []Filter{}
	}
	// An empty timeRange sets no range, and a null display is none.
	if doc.TimeRange != nil && doc.TimeRange.Relative == "" {
		doc.TimeRange = nil
	}
	if bytes.Equal(doc.Display, []byte("null")) {
		doc.Display = nil
	}
	if err := doc.upgrade(); err != nil {
		return Document{}, err
	}
	return doc, doc.Validate(viewType)
}

// notADocument is the 400 for a document encoding/json refused. The
// decoder's own error quotes the input, so only what core.SafeJSONDecodeError
// keeps is named: an identifier-shaped unknown or mistyped field.
func notADocument(err error) error {
	detail, ok := strings.CutPrefix(core.SafeJSONDecodeError(err).Error(), "request body contains ")
	if !ok {
		return fmt.Errorf("%w: filterDocument is not a filter document", core.ErrBadRequest)
	}
	return fmt.Errorf("%w: filterDocument is not a filter document: %s", core.ErrBadRequest, detail)
}

// upgrade rewrites bex's earlier spellings into Render's: a TEXT row is
// TEXT_SEARCH (its IS, CONTAINS), a TIME_RANGE row, `is` one preset, is the
// top-level timeRange (both before w3/083), and a Resource Type of bex's
// (SERVICE, CRON_JOB, POSTGRES, KEY_VALUE; before w2/088) is Render's.
func (d *Document) upgrade() error {
	filters := d.Filters[:0:0]
	for _, f := range d.Filters {
		switch f.Field {
		case FieldResourceType:
			values := make([]string, len(f.Values))
			for i, v := range f.Values {
				if t, ok := legacyResourceTypes[v]; ok {
					v = t
				}
				values[i] = v
			}
			f.Values = values
		case legacyFieldText:
			f.Field = FieldTextSearch
			if f.Operator == OpIs {
				f.Operator = OpContains
			}
		case legacyFieldTimeRange:
			switch {
			case d.TimeRange != nil:
				return fmt.Errorf("%w: filter field %q appears more than once, or beside timeRange", core.ErrBadRequest, f.Field)
			case f.Operator != OpIs:
				return f.operatorRefusal()
			case len(f.Values) != 1:
				return fmt.Errorf("%w: filter field %q takes exactly one value", core.ErrBadRequest, f.Field)
			}
			d.TimeRange = &TimeRange{Relative: f.Values[0]}
			continue
		}
		filters = append(filters, f)
	}
	d.Filters = filters
	return nil
}

// ParseValue is Parse for an already-decoded JSON value (a GraphQL JSONObject
// argument).
func ParseValue(v any, viewType string) (Document, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return Document{}, fmt.Errorf("%w: filterDocument is not a filter document", core.ErrBadRequest)
	}
	return Parse(raw, viewType)
}

// Validate checks the version, each filter's field against the view type, its
// operator and its values, the time range's preset and the display options'
// bounds. A field appears at most once.
func (d Document) Validate(viewType string) error {
	if err := CheckType(viewType); err != nil {
		return err
	}
	allowed := fieldsByType[viewType]
	if d.Version != Version {
		return fmt.Errorf("%w: filterDocument version must be %d", core.ErrBadRequest, Version)
	}
	if d.TimeRange != nil && !slices.Contains(timeRanges, d.TimeRange.Relative) {
		return fmt.Errorf("%w: timeRange.relative must be one of %s", core.ErrBadRequest, strings.Join(timeRanges, "|"))
	}
	if d.Display != nil {
		display, ok := displayObject(d.Display)
		if !ok {
			return fmt.Errorf("%w: display must be a JSON object of valid text, at most %d bytes", core.ErrBadRequest, maxDisplayBytes)
		}
		if err := validateDisplayChoices(display); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, f := range d.Filters {
		if !slices.Contains(allowed, f.Field) {
			// A field of another view type is named; any other name is
			// not, as it may be anything pasted into the document.
			subject := "a filter field"
			if knownField(f.Field) {
				subject = fmt.Sprintf("filter field %q", f.Field)
			}
			return fmt.Errorf("%w: %s is not a field of a %s view (want one of %v)", core.ErrBadRequest, subject, viewType, allowed)
		}
		if seen[f.Field] {
			return fmt.Errorf("%w: filter field %q appears more than once", core.ErrBadRequest, f.Field)
		}
		seen[f.Field] = true
		if err := f.validate(); err != nil {
			return err
		}
	}
	return nil
}

// operatorRefusal is the 400 for an operator f's field does not take. An
// operator outside Render's three is not repeated, as it may be anything.
func (f Filter) operatorRefusal() error {
	if !slices.Contains(operators, f.Operator) {
		return fmt.Errorf("%w: filter field %q has an unknown operator (want one of %v)", core.ErrBadRequest, f.Field, operators)
	}
	return fmt.Errorf("%w: filter field %q does not support operator %s", core.ErrBadRequest, f.Field, f.Operator)
}

func (f Filter) validate() error {
	if !slices.Contains(fieldOperators(f.Field), f.Operator) {
		return f.operatorRefusal()
	}
	if len(f.Values) == 0 {
		return fmt.Errorf("%w: filter field %q needs at least one value", core.ErrBadRequest, f.Field)
	}
	if len(f.Values) > maxValues {
		return fmt.Errorf("%w: filter field %q takes at most %d values", core.ErrBadRequest, f.Field, maxValues)
	}
	if f.Field == FieldEnvironment && len(f.Values) != 1 {
		return fmt.Errorf("%w: filter field %q takes exactly one value", core.ErrBadRequest, f.Field)
	}
	for i, v := range f.Values {
		if v == "" || len(v) > maxValueBytes || !core.ValidText(v) {
			return fmt.Errorf("%w: filter field %q has an empty, invalid or over-long value", core.ErrBadRequest, f.Field)
		}
		if err := f.validateValue(i, v); err != nil {
			return err
		}
	}
	return nil
}

// validateValue refuses the i-th value of f when its field cannot take it,
// naming the index and what the field takes, never the value.
func (f Filter) validateValue(i int, v string) error {
	var rule string
	switch f.Field {
	case FieldEnvironment:
		if kind, known := ids.KindOf(ids.EnvironmentPublicID(v)); !known || kind != ids.Environment {
			rule = "must be an environment id (evm-)"
		}
	case FieldResource:
		if kind, known := ids.KindOf(v); !known || !(ids.IsServiceKind(kind) || kind == ids.Postgres || kind == ids.KeyValue) {
			rule = "must be a service, Postgres or Key Value id"
		}
	case FieldResourceType:
		if _, ok := CanonicalResourceType(v); !ok {
			rule = "must be one of " + strings.Join(RenderResourceTypes, "|")
		}
	}
	if rule != "" {
		return fmt.Errorf("%w: filter field %q has an invalid value: values[%d] %s", core.ErrBadRequest, f.Field, i, rule)
	}
	return nil
}

// displayObject decodes raw when it is a JSON object of valid text within
// maxDisplayBytes: anything Render keeps there, and nothing Postgres refuses.
func displayObject(raw json.RawMessage) (map[string]any, bool) {
	if len(raw) > maxDisplayBytes || !utf8.Valid(raw) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil, false
	}
	obj, ok := v.(map[string]any)
	return obj, ok && validJSONText(obj)
}

// displayChoices are the display options bex reads, each with the values
// Render's Edit view keeps for it (its SavedViewFiltersModal writes a value of
// the GraphQL enum and drops any other; ProjectMetrics chunk, read
// 2026-12-08, w2/m854): aggregationMethod is MetricsAggregationMethod, the
// Aggregation select writing NONE, MIN, AVG or MAX; requestGroupBy is the
// saved-search group-by, Request Grouping writing RESOURCE or STATUS_CODE.
var displayChoices = []struct {
	key    string
	values []string
}{
	{"aggregationMethod", []string{"AVG", "MAX", "MIN", "NONE", "QUANTILE", "SUM"}},
	{"requestGroupBy", []string{"NONE", "RESOURCE", "STATUS_CODE"}},
}

// validateDisplayChoices refuses a display option bex reads whose value is
// not one of Render's, naming the option (`display.requestGroupBy`) and its
// values, never the value written.
func validateDisplayChoices(display map[string]any) error {
	for _, choice := range displayChoices {
		v, present := display[choice.key]
		if !present {
			continue
		}
		if s, ok := v.(string); ok && slices.Contains(choice.values, s) {
			continue
		}
		return fmt.Errorf("%w: display.%s must be one of %s", core.ErrBadRequest, choice.key, strings.Join(choice.values, "|"))
	}
	return nil
}

// validJSONText reports whether every key and string in v is core.ValidText.
func validJSONText(v any) bool {
	switch v := v.(type) {
	case string:
		return core.ValidText(v)
	case []any:
		for _, e := range v {
			if !validJSONText(e) {
				return false
			}
		}
	case map[string]any:
		for k, e := range v {
			if !core.ValidText(k) || !validJSONText(e) {
				return false
			}
		}
	}
	return true
}

// Values returns the values the document's filter on field takes, and whether
// the operator negates them. nil when the document does not filter on field.
func (d Document) Values(field string) (values []string, negated bool) {
	for _, f := range d.Filters {
		if f.Field == field {
			return f.Values, f.Operator == OpIsNot
		}
	}
	return nil, false
}

// Resource is one resource a project view can read: its id, shown name, type,
// environment and region. Type is the service type (web_service,
// private_service, background_worker, cron_job, static_site) or KindPostgres /
// KindKeyValue. Region is the Render region the resource reads back; "" is
// the region an unstamped resource is in (resourcemeta.EffectiveRegion).
type Resource struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Region        string `json:"-"`
}

// The Resource.Type of a datastore.
const (
	KindPostgres = "postgres"
	KindKeyValue = "key_value"
)

// ResourceType is r's Render Resource Type, "" for a resource no log view
// reads (a static site, which has no application log; a metrics view reads it
// as a Service, see Scope).
func (r Resource) ResourceType() string {
	switch r.Type {
	case KindPostgres:
		return ResourceTypePostgres
	case KindKeyValue:
		return ResourceTypeKeyValue
	case appv1alpha1.TypeCronJob:
		return ResourceTypeCronJob
	case "", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
		return ResourceTypeService
	}
	return ""
}

// servesRequests reports whether r has request lines: a web service, the one
// type behind the public edge (an empty type is a pre-w6/m46 web service).
func (r Resource) servesRequests() bool {
	return r.Type == "" || r.Type == appv1alpha1.TypeWebService
}

// Scope narrows a project's resources to the ones a view of viewType reads:
// every service, cron job, Postgres and Key Value (Request Logs: every web
// service; Service Metrics: static sites too, as Services, for their requests
// and bandwidth), then the document's ENVIRONMENT, RESOURCE and RESOURCE_TYPE
// filters. The order of resources is kept.
func (d Document) Scope(viewType string, resources []Resource) []Resource {
	env, _ := d.Values(FieldEnvironment)
	named, notNamed := d.Values(FieldResource)
	written, notTypes := d.Values(FieldResourceType)
	types := CanonicalResourceTypes(written)
	out := []Resource{}
	for _, r := range resources {
		kind := r.ResourceType()
		if viewType == TypeMetrics && r.Type == appv1alpha1.TypeStaticSite {
			kind = ResourceTypeService
		}
		switch {
		case kind == "":
		case viewType == TypeRequestLogs && !r.servesRequests():
		case len(env) > 0 && ids.EnvironmentPublicID(env[0]) != r.EnvironmentID:
		case len(named) > 0 && slices.Contains(named, r.ID) == notNamed:
		case len(written) > 0 && slices.Contains(types, kind) == notTypes:
		default:
			out = append(out, r)
		}
	}
	return out
}
