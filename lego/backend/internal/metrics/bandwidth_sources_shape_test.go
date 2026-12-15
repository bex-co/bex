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
	"time"
)

// Render's 2026-12-14 document answers GET /metrics/bandwidth-sources as the
// array every other /metrics read answers (round 14, w2/m1156): one series per
// (resource, trafficSource), labels as {field, value} entries, RFC 3339
// timestamps and a unit. The tests below read it as the struct they were
// written against, so a series that breaks the shape fails the decode.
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
		if s.Unit != "MB" || len(s.Labels) != 2 {
			return fmt.Errorf("series %+v: want unit MB and the resource and trafficSource labels", s)
		}
		var out bandwidthSourceSeries
		for _, l := range s.Labels {
			switch l.Field {
			case LabelResource:
				out.Labels.Resource = l.Value
			case LabelTrafficSource:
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
			out.Values = append(out.Values, bandwidthSourcePoint{Timestamp: at.Unix(), Value: v.Value})
		}
		b.Data = append(b.Data, out)
	}
	return nil
}
