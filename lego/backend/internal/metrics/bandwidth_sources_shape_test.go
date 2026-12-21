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
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// Render's 2026-12-14 document answers GET /metrics/bandwidth-sources as the
// array every other /metrics read answers (round 14, w2/m1156): one series per
// (resource, trafficSource), labels as {field, value} entries, RFC 3339
// timestamps and a unit. Its live API, read 2026-12-21 (w6/300), answers the
// unit "mb", whole UTC hours, and a series only for a source with traffic and
// a point only for an hour with some. The tests below read it as the struct
// they were written against, so a series that breaks the shape fails the
// decode.
type bandwidthSourcePoint struct {
	Timestamp int64
	Value     float64
}

type bandwidthSourceSeries struct {
	Labels struct {
		Resource      string
		TrafficSource string
	}
	Values []bandwidthSourcePoint
}

type bandwidthSourcesBody struct{ Data []bandwidthSourceSeries }

func (b *bandwidthSourcesBody) UnmarshalJSON(raw []byte) error {
	var series []renderMetricSeries
	if err := json.Unmarshal(raw, &series); err != nil {
		return fmt.Errorf("bandwidth-sources is not Render's array of series: %w", err)
	}
	b.Data = nil
	for _, s := range series {
		if s.Unit != "mb" || len(s.Labels) != 2 || len(s.Values) == 0 {
			return fmt.Errorf("series %+v: want unit mb, the resource and trafficSource labels and a point", s)
		}
		var out bandwidthSourceSeries
		for _, l := range s.Labels {
			switch l.Field {
			case LabelResource:
				out.Labels.Resource = l.Value
			case LabelTrafficSource:
				if !slices.Contains([]string{"total", "http", "websocket", "nat"}, l.Value) {
					return fmt.Errorf("trafficSource %q is none of Render's that bex meters", l.Value)
				}
				out.Labels.TrafficSource = l.Value
			default:
				return fmt.Errorf("unexpected label %q", l.Field)
			}
		}
		for _, v := range s.Values {
			at, err := time.Parse(time.RFC3339, v.Timestamp)
			if err != nil {
				return err
			}
			if at.Location() != time.UTC || !at.Equal(at.Truncate(time.Hour)) || v.Value <= 0 {
				return fmt.Errorf("point %+v: want a whole UTC hour holding traffic", v)
			}
			out.Values = append(out.Values, bandwidthSourcePoint{Timestamp: at.Unix(), Value: v.Value})
		}
		b.Data = append(b.Data, out)
	}
	return nil
}

// The answer validates against the pinned Render OpenAPI's get-bandwidth-sources
// 200, which since round 14 is the series array and no longer the {data}
// object (w6/300).
func TestBandwidthSourcesValidatesAgainstRendersSchema(t *testing.T) {
	route := rendertest.Load(t).Operation("get-bandwidth-sources")
	if route == nil {
		t.Fatal("the pinned Render OpenAPI has no get-bandwidth-sources")
	}
	window := url.Values{"resource": {"web"}, "startTime": {"2026-11-23T00:00:00Z"}, "endTime": {"2026-11-23T02:11:06Z"}}
	rec := serveREST(sourcesService(sampleApp("web")), "/v1/metrics/bandwidth-sources?"+window.Encode())
	if rec.Code != http.StatusOK || len(seriesFrom(t, rec.Body.Bytes())) == 0 {
		t.Fatalf("bandwidth-sources = %d %s, want series", rec.Code, rec.Body)
	}
	if violations := rendertest.Validate(route, rec.Code, rec.Header(), rec.Body.Bytes()); len(violations) > 0 {
		t.Errorf("bandwidth-sources does not match Render's schema: %v", violations)
	}
	if violations := rendertest.Validate(route, http.StatusOK, nil, []byte(`{"data":[]}`)); len(violations) == 0 {
		t.Error("the pinned schema still takes the pre-round-14 {data} object")
	}
}
