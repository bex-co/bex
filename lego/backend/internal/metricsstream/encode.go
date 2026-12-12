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

package metricsstream

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// Point is one data point of a metric, with its own attributes.
type Point struct {
	Attrs []Attr
	Value float64
}

// Attr is a string attribute.
type Attr struct{ Key, Value string }

// Metric is one named series group of a resource.
type Metric struct {
	Name, Unit string
	Cumulative bool
	Points     []Point
}

// Resource is one instance of a service and its metrics: Render's resource
// attributes service.name, service.id and service.instance.id, with
// service.project and service.environment where set.
type Resource struct {
	Attrs   []Attr
	Metrics []Metric
}

// otlpCumulative is OTLP's AGGREGATION_TEMPORALITY_CUMULATIVE.
const otlpCumulative = 2

// EncodeOTLP encodes resources as an OTLP ExportMetricsServiceRequest
// (protobuf, for OTLP/HTTP). startedAt is the start time of every cumulative
// series; now the time of every point.
func EncodeOTLP(resources []Resource, startedAt, now time.Time) []byte {
	var req []byte
	for _, r := range resources {
		var res []byte
		var resource []byte
		for _, a := range r.Attrs {
			resource = protowire.AppendTag(resource, 1, protowire.BytesType)
			resource = protowire.AppendBytes(resource, keyValue(a))
		}
		res = protowire.AppendTag(res, 1, protowire.BytesType)
		res = protowire.AppendBytes(res, resource)
		var scope []byte
		scope = protowire.AppendTag(scope, 1, protowire.BytesType) // InstrumentationScope.name
		scope = protowire.AppendBytes(scope, []byte("bex"))
		sm := protowire.AppendTag(nil, 1, protowire.BytesType)
		sm = protowire.AppendBytes(sm, scope)
		for _, m := range r.Metrics {
			sm = protowire.AppendTag(sm, 2, protowire.BytesType)
			sm = protowire.AppendBytes(sm, encodeMetric(m, startedAt, now))
		}
		res = protowire.AppendTag(res, 2, protowire.BytesType)
		res = protowire.AppendBytes(res, sm)
		req = protowire.AppendTag(req, 1, protowire.BytesType)
		req = protowire.AppendBytes(req, res)
	}
	return req
}

func keyValue(a Attr) []byte {
	val := protowire.AppendTag(nil, 1, protowire.BytesType) // AnyValue.string_value
	val = protowire.AppendString(val, a.Value)
	kv := protowire.AppendTag(nil, 1, protowire.BytesType)
	kv = protowire.AppendString(kv, a.Key)
	kv = protowire.AppendTag(kv, 2, protowire.BytesType)
	return protowire.AppendBytes(kv, val)
}

func encodeMetric(m Metric, startedAt, now time.Time) []byte {
	var points []byte
	for _, p := range m.Points {
		var dp []byte
		if m.Cumulative {
			dp = protowire.AppendTag(dp, 2, protowire.Fixed64Type) // start_time_unix_nano
			dp = protowire.AppendFixed64(dp, uint64(startedAt.UnixNano()))
		}
		dp = protowire.AppendTag(dp, 3, protowire.Fixed64Type) // time_unix_nano
		dp = protowire.AppendFixed64(dp, uint64(now.UnixNano()))
		dp = protowire.AppendTag(dp, 4, protowire.Fixed64Type) // as_double
		dp = protowire.AppendFixed64(dp, math.Float64bits(p.Value))
		for _, a := range p.Attrs {
			dp = protowire.AppendTag(dp, 7, protowire.BytesType)
			dp = protowire.AppendBytes(dp, keyValue(a))
		}
		points = protowire.AppendTag(points, 1, protowire.BytesType)
		points = protowire.AppendBytes(points, dp)
	}
	out := protowire.AppendTag(nil, 1, protowire.BytesType)
	out = protowire.AppendString(out, m.Name)
	out = protowire.AppendTag(out, 3, protowire.BytesType)
	out = protowire.AppendString(out, m.Unit)
	if m.Cumulative {
		sum := protowire.AppendTag(points, 2, protowire.VarintType) // aggregation_temporality
		sum = protowire.AppendVarint(sum, otlpCumulative)
		sum = protowire.AppendTag(sum, 3, protowire.VarintType) // is_monotonic
		sum = protowire.AppendVarint(sum, 1)
		out = protowire.AppendTag(out, 7, protowire.BytesType) // Metric.sum
		return protowire.AppendBytes(out, sum)
	}
	out = protowire.AppendTag(out, 5, protowire.BytesType) // Metric.gauge
	return protowire.AppendBytes(out, points)
}

// EncodeDatadog encodes resources as Datadog's v2 series intake body: every
// attribute becomes a `key:value` tag. Cumulative values are sent as they are,
// as gauges (Datadog's rate and count types take deltas).
func EncodeDatadog(resources []Resource, now time.Time) ([]byte, error) {
	type point struct {
		Timestamp int64   `json:"timestamp"`
		Value     float64 `json:"value"`
	}
	type series struct {
		Metric string   `json:"metric"`
		Type   int      `json:"type"` // 3 = gauge
		Points []point  `json:"points"`
		Tags   []string `json:"tags"`
		Unit   string   `json:"unit,omitempty"`
	}
	out := []series{}
	for _, r := range resources {
		for _, m := range r.Metrics {
			for _, p := range m.Points {
				tags := make([]string, 0, len(r.Attrs)+len(p.Attrs))
				for _, a := range append(append([]Attr{}, r.Attrs...), p.Attrs...) {
					tags = append(tags, a.Key+":"+a.Value)
				}
				out = append(out, series{Metric: m.Name, Type: 3, Tags: tags, Unit: m.Unit,
					Points: []point{{Timestamp: now.Unix(), Value: p.Value}}})
			}
		}
	}
	return json.Marshal(map[string]any{"series": out})
}

// Header is one request header.
type Header struct{ Key, Value string }

// AuthHeader is how each provider's intake takes the token. Render's pages
// say only that a custom endpoint takes it as a bearer token; the others'
// headers are each provider's own OTLP documentation, and not yet verified
// against a live account (ADR129).
func AuthHeader(provider, token string) []Header {
	if token == "" {
		return nil
	}
	switch provider {
	case ProviderDatadog:
		return []Header{{"DD-API-KEY", token}}
	case ProviderHoneycomb:
		return []Header{{"x-honeycomb-team", token}}
	case ProviderNewRelic:
		return []Header{{"api-key", token}}
	case ProviderSigNoz:
		return []Header{{"signoz-ingestion-key", token}}
	case ProviderGroundcover:
		return []Header{{"apikey", token}}
	case ProviderLogfire:
		return []Header{{"Authorization", token}}
	}
	return []Header{{"Authorization", "Bearer " + token}} // CUSTOM, GRAFANA, BETTER_STACK
}

// DeliveryURL is the URL a batch is posted to: OTLP's /v1/metrics signal path
// appended to the one the workspace set, and Datadog's series intake under its
// site.
func DeliveryURL(provider, base string) string {
	base = strings.TrimRight(base, "/")
	if provider == ProviderDatadog {
		if strings.HasSuffix(base, "/api/v2/series") {
			return base
		}
		return base + "/api/v2/series"
	}
	if strings.HasSuffix(base, "/v1/metrics") {
		return base
	}
	return base + "/v1/metrics"
}
