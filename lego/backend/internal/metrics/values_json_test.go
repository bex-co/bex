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

package metrics

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/parser"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// seriesSchema answers `series` with the given series, as the metrics
// queries hand theirs to metricSeriesGQLType.
func seriesSchema(t testing.TB, series []QuantileSeries) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{"series": &graphql.Field{
			Type:    graphql.NewList(metricSeriesGQLType),
			Resolve: func(graphql.ResolveParams) (any, error) { return series, nil },
		}},
	})})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// answer runs document through exec, graphql-go's walk or gqlutil's, and
// encodes the result as bex-api does.
func answer(t testing.TB, exec func(graphql.ExecuteParams) *graphql.Result, schema graphql.Schema, document string, vars map[string]any) ([]byte, *graphql.Result, error) {
	t.Helper()
	doc, err := parser.Parse(parser.ParseParams{Source: document})
	if err != nil {
		t.Fatal(err)
	}
	if v := graphql.ValidateDocument(&schema, doc, nil); !v.IsValid {
		t.Fatalf("%s: %v", document, v.Errors)
	}
	res := exec(graphql.ExecuteParams{Schema: schema, AST: doc, Args: vars, Context: context.Background()})
	var buf bytes.Buffer
	err = json.NewEncoder(&buf).Encode(res)
	return buf.Bytes(), res, err
}

// points is n points 30 s apart from a fixed time, with every digit of a
// float64 in each value.
func points(n int) []MetricPoint {
	rng := rand.New(rand.NewPCG(3, 4))
	start := time.Unix(1_766_000_000, 0).UTC()
	out := make([]MetricPoint, n)
	for i := range out {
		out[i] = MetricPoint{Timestamp: start.Add(time.Duration(i) * 30 * time.Second).Format(time.RFC3339), Value: rng.Float64()}
	}
	return out
}

// w22/130: every values selection answers the bytes graphql-go's walk
// answers, whether its JSON is written in one pass or walked, for every point
// a series can hold.
func TestCompletedMetricValuesAnswerWhatTheWalkAnswers(t *testing.T) {
	awkward := []MetricPoint{
		{"2026-12-24T11:24:21Z", 0.47},
		{"2026-12-24T11:24:51Z", 0},
		{"2026-12-24T11:25:21Z", math.Copysign(0, -1)},
		{"2026-12-24T11:25:51Z", math.NaN()},
		{"2026-12-24T11:26:21Z", 1e-7},
		{"2026-12-24T11:26:51Z", 1e-6},
		{"2026-12-24T11:27:21Z", 123456789012345678901.0},
		{"2026-12-24T11:27:51Z", 1e21},
		{"2026-12-24T11:28:21Z", -2.5e-300},
		{"2026-12-24T11:28:51Z", math.MaxFloat64},
		{"2026-12-24T11:29:21Z", math.SmallestNonzeroFloat64},
		{"2026-12-24T11:29:51Z", float64(512 << 20)},
		{"", 1},
	}
	sets := map[string]struct {
		series []QuantileSeries
		// unwritten is the field whose answer the walk writes itself:
		// encoding/json escapes the times, and refuses an infinity.
		unwritten string
	}{
		"awkward values":  {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Points: awkward}}}, ""},
		"a chart read":    {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Labels: map[string]string{"instance": "web-1"}, Points: points(1_441)}}, {MetricSeries: MetricSeries{Unit: "cpu", Points: points(3)}}}, ""},
		"no points":       {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu"}}, {MetricSeries: MetricSeries{Unit: "cpu", Points: []MetricPoint{}}}}, ""},
		"an escaped time": {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Points: []MetricPoint{{"2026-12-24T11:24:21Z", 1}, {"<now>", 2}}}}}, "time"},
		"a quoted time":   {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Points: []MetricPoint{{`"é"`, 1}}}}}, "time"},
		"an infinity":     {[]QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Points: []MetricPoint{{"2026-12-24T11:24:21Z", math.Inf(1)}}}}}, "value"},
	}
	for _, tc := range []struct {
		document string
		// written is whether the selection's values are written in one pass,
		// and walkedFor the fields that, unwritten, leave every values field
		// of it to the walk.
		written   bool
		walkedFor string
	}{
		{`{ series { unit values { time value } } }`, true, "time value"},
		// The dashboard's, as Apollo sends it.
		{`{ series { __typename unit labels { __typename field value } values { __typename time value } parameters { __typename quantile } } }`, true, "time value"},
		{`{ series { values { value } } }`, true, "value"},
		{`{ series { values { __typename } } }`, true, ""},
		{`{ series { values { v: value t: time kind: __typename } } }`, true, "time value"},
		{`{ series { values { zz: time aa: value time } } }`, true, "time value"},
		{`{ series { values { time time value } } }`, true, "time value"},
		{`{ series { values { time } values { value time } } }`, true, "time value"},
		{`{ series { a: values { time } b: values { value } } }`, true, ""},
		{`{ series { values { ...point } } } fragment point on MetricValue { time value }`, false, ""},
		{`{ series { values { ... on MetricValue { time } value } } }`, false, ""},
		{`{ series { values { time @include(if: true) value @skip(if: false) } } }`, false, ""},
		{`query($on: Boolean!) { series { values { time value @include(if: $on) } } }`, false, ""},
	} {
		for name, set := range sets {
			series := set.series
			schema := seriesSchema(t, series)
			vars := map[string]any{"on": false}
			walked, _, walkErr := answer(t, graphql.Execute, schema, tc.document, vars)
			got, res, err := answer(t, gqlutil.Execute, schema, tc.document, vars)
			if (err == nil) != (walkErr == nil) || !bytes.Equal(got, walked) {
				t.Errorf("%s, %s:\n got  %.300s (%v)\n want %.300s (%v)", tc.document, name, got, err, walked, walkErr)
			}
			if len(res.Errors) > 0 {
				t.Errorf("%s, %s: %v", tc.document, name, res.Errors)
			}
			// The first series' values are written in one pass where they
			// can be, and walked everywhere else.
			written := false
			for _, field := range res.Data.(map[string]any)["series"].([]any)[0].(map[string]any) {
				_, raw := field.(json.RawMessage)
				written = written || raw
			}
			if want := tc.written && (set.unwritten == "" || !strings.Contains(tc.walkedFor, set.unwritten)); written != want {
				t.Errorf("%s, %s: values written in one pass = %v, want %v", tc.document, name, written, want)
			}
		}
	}
}

// The dashboard's percentage read of the busiest service answers, through
// the Service and gqlutil.Execute, the bytes graphql-go's walk answers.
func TestDashboardChartReadAnswersWhatTheWalkAnswers(t *testing.T) {
	end := fixedClock()
	start := end.Add(-12 * time.Hour)
	usage, limits := busyServiceSource(end)
	svc := rangeService(usage, nil, sampleApp("web"))
	svc.ResourceLimitRange = limits
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CPU", "MEMORY", "INSTANCES"} {
		for _, percentage := range []bool{true, false} {
			if percentage && name == "INSTANCES" {
				continue // a percentage is of CPU and memory only
			}
			vars := map[string]any{"query": map[string]any{
				"filters": []any{map[string]any{"field": "RESOURCE", "values": []any{"web"}}}, "name": name,
				"start": start.Format(time.RFC3339), "end": end.Format(time.RFC3339), "resolution": 30, "percentage": percentage,
			}}
			walked, _, walkErr := answer(t, graphql.Execute, schema, dashboardMetricsQuery, vars)
			got, _, err := answer(t, gqlutil.Execute, schema, dashboardMetricsQuery, vars)
			if err != nil || walkErr != nil || !bytes.Equal(got, walked) {
				t.Errorf("%s percentage=%v: answers differ (%v, %v):\n got  %.300s\n want %.300s", name, percentage, err, walkErr, got, walked)
			}
			if !bytes.Contains(got, []byte(`"values":[{"__typename":"MetricValue","time":"`)) {
				t.Errorf("%s percentage=%v answers no values: %.300s", name, percentage, got)
			}
		}
	}
}

// appendJSONFloat writes every float64 as encoding/json writes it, and NaN as
// the null graphql-go answers for it.
func TestAppendJSONFloatWritesWhatEncodingJSONWrites(t *testing.T) {
	values := []float64{0, math.Copysign(0, -1), 1, -1, 0.1, 1e-6, 1e-7, 9.999999e-7, 1e20, 1e21, 1e-300, 5e-324,
		math.MaxFloat64, -math.MaxFloat64, math.SmallestNonzeroFloat64, 123456789, 0.000001234, 1.5e-10, 2.5e+25}
	rng := rand.New(rand.NewPCG(5, 6))
	for range 200_000 {
		values = append(values, math.Float64frombits(rng.Uint64()), rng.Float64(), rng.NormFloat64()*1e9)
	}
	for _, f := range values {
		got, ok := appendJSONFloat([]byte("x"), f)
		want, err := json.Marshal(f)
		switch {
		case math.IsNaN(f):
			if !ok || string(got) != "xnull" {
				t.Fatalf("NaN = %q, %v; want null", got, ok)
			}
		case math.IsInf(f, 0):
			if ok || err == nil {
				t.Fatalf("%v: written %v, encoding/json error %v; want both to refuse it", f, ok, err)
			}
		case !ok || err != nil || string(got) != "x"+string(want):
			t.Fatalf("%v (%#x) = %q, %v; encoding/json writes %q", f, math.Float64bits(f), got, ok, want)
		}
	}
}

// A string plainJSONString passes is one encoding/json writes as it is,
// between quotes, and every RFC 3339 time passes.
func TestPlainJSONStringsAreTheOnesEncodingJSONLeavesAlone(t *testing.T) {
	for c := range 256 {
		s := "2026-12-24T11:24:21Z" + string([]byte{byte(c)})
		want, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if plain, unchanged := plainJSONString(s), string(want) == `"`+s+`"`; plain && !unchanged {
			t.Errorf("byte %#x: plain, but encoding/json writes %s", c, want)
		}
	}
	for _, s := range []string{"2026-12-24T11:24:21Z", "2026-12-24T11:24:21+01:00", "2026-12-24T11:24:21.123456789-07:00", ""} {
		if !plainJSONString(s) {
			t.Errorf("%q is not plain", s)
		}
	}
}

// w22/130: answering a 1,441-point series' values costs a few allocations,
// however many points it has. graphql-go's walk made about forty a point:
// 60,000 for the series, which took 110 to 130 ms of a chart read on
// production.
func TestCompletedMetricValuesCostNothingPerPoint(t *testing.T) {
	const withValues = `{ series { __typename unit labels { __typename field value } values { __typename time value } parameters { __typename quantile } } }`
	const withoutValues = `{ series { __typename unit labels { __typename field value } parameters { __typename quantile } } }`
	cost := func(n int, document string) float64 {
		schema := seriesSchema(t, []QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Labels: map[string]string{"instance": "web-1"}, Points: points(n)}}})
		doc, err := parser.Parse(parser.ParseParams{Source: document})
		if err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(20, func() {
			res := gqlutil.Execute(graphql.ExecuteParams{Schema: schema, AST: doc, Context: context.Background()})
			if _, err := json.Marshal(res); err != nil || len(res.Errors) > 0 {
				t.Fatal(err, res.Errors)
			}
		})
	}
	const most = 32
	for _, n := range []int{1_441, 2_882} {
		if values := cost(n, withValues) - cost(n, withoutValues); values > most {
			t.Errorf("answering %d points' values took %.0f allocations, want at most %d whatever the count", n, values, most)
		}
	}
}

// BenchmarkMetricValuesAnswer times answering a 1,441-point series' values,
// encoded as bex-api encodes them: written in one pass, and walked by
// graphql-go as before w22/130.
func BenchmarkMetricValuesAnswer(b *testing.B) {
	schema := seriesSchema(b, []QuantileSeries{{MetricSeries: MetricSeries{Unit: "cpu", Points: points(1_441)}}})
	doc, err := parser.Parse(parser.ParseParams{Source: `{ series { __typename unit values { __typename time value } } }`})
	if err != nil {
		b.Fatal(err)
	}
	for name, exec := range map[string]func(graphql.ExecuteParams) *graphql.Result{"written": gqlutil.Execute, "walked": graphql.Execute} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				res := exec(graphql.ExecuteParams{Schema: schema, AST: doc, Context: context.Background()})
				if _, err := json.Marshal(res); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
