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
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// graphql.go is the metrics GraphQL fragment. This shape is Render's *dashboard*
// GraphQL contract, captured live (docs/ADR010-observability.md): `metrics(query:
// MetricsQueryInput!)`, filters as an array, an uppercase `name` enum, and values
// as `{time, value}` (not `{timestamp, value}` — that field name is REST-only).

// renderMetricNames maps Render's uppercase dashboard `name` enum onto bex's
// metric ids. ENRICHED_BANDWIDTH, the name Render's Outbound Bandwidth chart
// reads, is bandwidth split by traffic type (w6/m868);
// BANDWIDTH, the project page's, is the total.
var renderMetricNames = map[string]string{
	"MEMORY":                         MetricMemory,
	"MEMORY_LIMIT":                   MetricMemoryLimit,
	"CPU":                            MetricCPU,
	"CPU_LIMIT":                      MetricCPULimit,
	"INSTANCES":                      MetricInstanceCount,
	"HTTP_REQUESTS":                  MetricHTTPRequests,
	"HTTP_LATENCY":                   MetricHTTPLatency,
	"ENRICHED_BANDWIDTH":             MetricBandwidth,
	"REPLICATION_LAG":                MetricReplicationLag,
	"DATABASE_REPLICATION_APPLY_LAG": MetricReplicationApplyLag,
	"BANDWIDTH":                      MetricBandwidth,
	// Render's project Service Metrics page reads these per resource kind
	// (w2/m852): a Postgres's backends or a Key Value's clients, as REST's
	// /metrics/active-connections and MCP's active_connections read them, and
	// the disk of a service, a Postgres or a Key Value, as REST's
	// /metrics/disk-usage does.
	"ACTIVE_CONNECTIONS": renderActiveConnections,
	"DISK_USAGE":         MetricDisk,
	// bex extensions (w3/m10): App-scoped autoscale-target values.
	"CPU_TARGET":    MetricCPUTarget,
	"MEMORY_TARGET": MetricMemoryTarget,
}

// datastoreMetricNames is the datastoreMetrics query's `name` enum (w3/m10) —
// the Database/KeyValue-scoped sibling of renderMetricNames. CPU, MEMORY and
// the limits are the series Render's metrics API scopes to a datastore id
// (w1/m180); a Key Value's MEMORY is its used memory, as it always was.
var datastoreMetricNames = map[string]string{
	"DISK":                           MetricDisk,
	"DISK_CAPACITY":                  MetricDiskCapacity,
	"DB_CONNECTIONS":                 MetricDBConnections,
	"REPLICATION_LAG":                MetricReplicationLag,
	"DATABASE_REPLICATION_APPLY_LAG": MetricReplicationApplyLag,
	"CPU":                            MetricCPU,
	"CPU_LIMIT":                      MetricCPULimit,
	"MEMORY":                         MetricMemory,
	"MEMORY_LIMIT":                   MetricMemoryLimit,
	// Render's names for the Memory chart's other two lines (w6/m871).
	"MEMORY_RSS":   MetricMemoryRSS,
	"MEMORY_CACHE": MetricMemoryCache,
	"CONNECTIONS":  MetricKVConnections, // key-value only
	"BANDWIDTH":    MetricBandwidth,     // its public proxy's egress (w6/m868)
	// Render's database-activity and disk graphs (w7/m430).
	"NETWORK_ACTIVITY":                       MetricNetworkActivity,
	"TRANSACTION_VOLUME":                     MetricTransactionVolume,
	"LOCK_DELAYED_QUERIES":                   MetricLockDelayedQueries,
	"LOCK_DELAYED_SECONDS":                   MetricLockDelayedSeconds, // w2/104
	"DISK_ACTIVITY":                          MetricDiskActivity,
	"DISK_OPERATIONS":                        MetricDiskOperations,
	"DATABASE_SIZE":                          MetricDatabaseSize,
	"DATABASE_INDEXES_SIZE":                  MetricDatabaseIndexesSize,
	"DATABASE_TRANSACTION_EXHAUSTION":        MetricDatabaseTransactionExhaustion,
	"DATABASE_TRANSACTION_EXHAUSTION_LIMIT":  MetricDatabaseTransactionExhaustionLimit,
	"DATABASE_REPLICATION_SLOT_LAG":          MetricDatabaseReplicationSlotLag,
	"DATABASE_REPLICATION_SLOT_RETAINED_WAL": MetricDatabaseReplicationSlotRetainedWAL,
}

// datastoreMetricsQueryInputType is datastoreMetrics' query input — the
// Database/KeyValue-scoped sibling of metricsQueryInputType. It names one
// resource directly (kind + resource), not a RESOURCE filter array: a
// datastore metric always targets exactly one instance, mirroring
// GET /v1/postgres/{id} and GET /v1/key-value/{id} rather than the app
// metrics' multi-resource filter shape.
var datastoreMetricsQueryInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "DatastoreMetricsQueryInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"kind":       &graphql.InputObjectFieldConfig{Type: graphql.String}, // DATABASE | KEYVALUE | SERVICE; default DATABASE
		"resource":   &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"name":       &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"start":      &graphql.InputObjectFieldConfig{Type: graphql.String},
		"end":        &graphql.InputObjectFieldConfig{Type: graphql.String},
		"resolution": &graphql.InputObjectFieldConfig{Type: graphql.Int},
		// percentage reads CPU and the Memory lines as 0..100 of each
		// instance's limit, as `metrics` does (w5/m90): the datastore
		// Metrics page's Percentage tab (w6/m871).
		"percentage": &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

var metricsFilterInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MetricsFilterInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"field":  &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"values": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))},
	},
})

var metricsParameterInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MetricsParameterInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"quantile": &graphql.InputObjectFieldConfig{Type: graphql.Float},
	},
})

// metricsQueryInputType mirrors Render's real MetricsQueryInput, field-for-field.
var metricsQueryInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MetricsQueryInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"filters": &graphql.InputObjectFieldConfig{
			Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(metricsFilterInputType))),
			Description: "RESOURCE, or PROJECT or ENVIRONMENT with REGION and RESOURCE_TYPE (server, cron_job, postgres, redis) narrowing them; STATUS_CODE, HOST, PATH and INSTANCE narrow the series.",
		},
		// filterDocument is a project view's saved filter document, which
		// Render's project Service Metrics page sends beside PROJECT (w2/m852):
		// it narrows the scope as the view does, and its timeRange and display
		// leave the read alone.
		"filterDocument": &graphql.InputObjectFieldConfig{Type: gqlutil.JSONObject},
		"start":          &graphql.InputObjectFieldConfig{Type: graphql.String},
		"end":            &graphql.InputObjectFieldConfig{Type: graphql.String},
		"name":           &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"resolution": &graphql.InputObjectFieldConfig{
			Type:        graphql.Int,
			Description: "Step in seconds; default 60. BANDWIDTH (bex) reads a step below 60 at 60, its finest bucket, and refuses a window shorter than 60 seconds.",
		},
		"parameters": &graphql.InputObjectFieldConfig{Type: graphql.NewList(metricsParameterInputType)},
		"aggregateBy": &graphql.InputObjectFieldConfig{
			Type:        graphql.NewList(graphql.String),
			Description: "RESOURCE, STATUS_CODE, METHOD or HOST. Without RESOURCE, a PROJECT or ENVIRONMENT read adds each status code, method or host up across its resources.",
		},
		"aggregationMethod": &graphql.InputObjectFieldConfig{
			Type:        graphql.String,
			Description: "How a resource's instances combine: NONE (one series per instance), MIN, AVG, MAX or SUM; QUANTILE for HTTP_LATENCY.",
		},
		"aggregateAllMethod": &graphql.InputObjectFieldConfig{Type: graphql.String},
		// percentage is a bex extension (w5/m90, no Render equivalent — Render's
		// dashboard divides client-side): report cpu/memory as 0..100 per
		// instance, each replica normalized by its own trustworthy limit
		// before any replica aggregation. Mirrors REST ?percentage=true and
		// MCP get_metrics percentage.
		"percentage": &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

// metricValueGQLType is Render's `{time, value}` sample — note the field is
// `time`, not `timestamp` (REST's name for the same data).
var metricValueGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricValue",
	Fields: graphql.Fields{
		"time": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MetricPoint).Timestamp, nil
		}},
		"value": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MetricPoint).Value, nil
		}},
	},
})

var metricLabelGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricLabel",
	Fields: graphql.Fields{
		"field": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(renderMetricLabel).Field, nil
		}},
		"value": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(renderMetricLabel).Value, nil
		}},
	},
})

// metricResultParametersGQLType is Render's MetricResultParameters: one object
// per series, whose quantile is the percentile an HTTP_LATENCY series was read
// at and null on every other series (w3/095).
var metricResultParametersGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricResultParameters",
	Fields: graphql.Fields{
		"quantile": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			r := p.Source.(QuantileSeries)
			if !r.HasQuantile {
				return nil, nil
			}
			return r.Quantile, nil
		}},
	},
})

// metricSeriesGQLType projects a QuantileSeries; labels are exposed as Render's
// sorted {field,value} array, named as Render's GraphQL names them.
var metricSeriesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricSeries",
	Fields: graphql.Fields{
		"unit": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(QuantileSeries).Unit, nil
		}},
		"labels": &graphql.Field{Type: graphql.NewList(metricLabelGQLType), Resolve: func(p graphql.ResolveParams) (any, error) {
			return toGraphQLLabels(p.Source.(QuantileSeries).MetricSeries), nil
		}},
		"values": &graphql.Field{Type: graphql.NewList(metricValueGQLType), Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(QuantileSeries).Points, nil
		}},
		"parameters": &graphql.Field{Type: metricResultParametersGQLType, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source, nil
		}},
	},
})

// metricsResult is Render's MetricsResult: `metrics` answers its series under
// `series`, as every metrics query in Render's dashboard reads them
// (`metrics(query:) { series { … } }`, its bundle read 2026-12-08, w2/m852).
type metricsResult struct {
	Series []QuantileSeries
}

var metricsResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsResult",
	Fields: graphql.Fields{
		"series": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(metricSeriesGQLType))),
			func(r metricsResult) any { return r.Series },
		),
	},
})

var monthToDateBandwidthGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MonthToDateBandwidth",
	Fields: graphql.Fields{
		"egressBandwidthMB": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).EgressBandwidthMB, nil
		}},
		"httpEgressBandwidthMB": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).HTTPEgressBandwidthMB, nil
		}},
		"natEgressBandwidthMB": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).NATEgressBandwidthMB, nil
		}},
		"privateLinkEgressBandwidthMB": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).PrivateLinkEgressBandwidthMB, nil
		}},
		"websocketEgressBandwidthMB": &graphql.Field{Type: graphql.Float, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).WebsocketEgressBandwidthMB, nil
		}},
		// bex extension (w1/m50, ADR023 § Observability reads vs billing
		// reads): egress sources whose health product failed inside the month
		// window. The MB figures still include what those sources recorded.
		"degradedSources": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MonthToDateBandwidth).DegradedSources, nil
		}},
	},
})

// metricsFiltersQueryInputType mirrors Render's MetricsFiltersQueryInput. ownerId
// is accepted (so a Render-shaped client's query validates) but silently ignored:
// the metric query is already scoped to the App's own workspace via AuthorizeApp,
// so ownerId carries no additional filtering power and validating it would
// duplicate that seam. Recorded decision: ignore (w3/m18).
var metricsFiltersQueryInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MetricsFiltersQueryInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"filters":       &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(metricsFilterInputType)))},
		"start":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"end":           &graphql.InputObjectFieldConfig{Type: graphql.String},
		"type":          &graphql.InputObjectFieldConfig{Type: graphql.String}, // APPLICATION | HTTP
		"outputFilters": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))},
		"ownerId":       &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

var metricsFilterValuesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsFilterValues",
	Fields: graphql.Fields{
		"field": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MetricsFilterValues).Field, nil
		}},
		"values": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(MetricsFilterValues).Values, nil
		}},
	},
})

// metricsFiltersResult wraps []MetricsFilterValues under a "values" field —
// Render's response is {values: [{field, values}]}, not a bare list.
type metricsFiltersResult struct {
	Values []MetricsFilterValues
}

var metricsFiltersResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsFiltersResult",
	Fields: graphql.Fields{
		"values": &graphql.Field{Type: graphql.NewList(metricsFilterValuesGQLType), Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(metricsFiltersResult).Values, nil
		}},
	},
})

// metricsPathFilterSuggestionsInputType mirrors Render's input; served by
// Service.PathFilterSuggestions from the request-log store (Loki, w34/m587).
var metricsPathFilterSuggestionsInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "MetricsPathFilterSuggestionsInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"serviceIDs": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))},
		"paths":      &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.String)},
	},
})

type metricsPathFilterSuggestionsResult struct {
	Paths []string
}

var metricsPathFilterSuggestionsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsPathFilterSuggestions",
	Fields: graphql.Fields{
		"paths": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: func(p graphql.ResolveParams) (any, error) {
			return p.Source.(metricsPathFilterSuggestionsResult).Paths, nil
		}},
	},
})

// metricsRetentionGQLType is one resource's metrics window (w7/m427, a Bex
// extension the dashboard bounds its range presets and custom picker by): the
// workspace plan's core.MetricsRetention, at which every REST, GraphQL and MCP
// chart read is floored. Render's API has no retention read.
var metricsRetentionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsRetention",
	Fields: graphql.Fields{
		// plan is the resource's workspace plan; days how far back it keeps metrics.
		"plan": gqlutil.ReqStrField(func(r *RetentionWindow) any { return r.Plan }),
		"days": retentionDaysField(func(r *RetentionWindow) time.Duration { return r.Window }),
		// upgrades is each longer window, shortest first, with the cheapest plan
		// that has it; empty on the longest.
		"upgrades": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(metricsRetentionUpgradeGQLType))),
			func(r *RetentionWindow) any { return r.Upgrades },
		),
	},
})

var metricsRetentionUpgradeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MetricsRetentionUpgrade",
	Fields: graphql.Fields{
		"plan": gqlutil.ReqStrField(func(u core.RetentionUpgrade) any { return u.Plan }),
		"days": retentionDaysField(func(u core.RetentionUpgrade) time.Duration { return u.Window }),
	},
})

// retentionDaysField is a retention window as whole days: every plan window is.
func retentionDaysField[T any](window func(T) time.Duration) *graphql.Field {
	return gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(src T) any {
		return int(window(src) / (24 * time.Hour))
	})
}

// projectMetricsQueryInputType is one chart of a project's Service Metrics
// view (w3/m508, a Bex extension: Render's own query for the view was never
// captured, its page being gated). It names the project and the view's filter
// document, as Render's project logs query does, in place of RESOURCE filters;
// name, the window and parameters are MetricsQueryInput's.
var projectMetricsQueryInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "ProjectMetricsQueryInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"project":        &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"filterDocument": &graphql.InputObjectFieldConfig{Type: gqlutil.JSONObject},
		"region": &graphql.InputObjectFieldConfig{
			Type:        graphql.String,
			Description: "A Render region to keep only the resources that read it back. Omitted reads every resource the view keeps, whatever regions they name (every region maps to one data center, ADR128).",
		},
		"name": &graphql.InputObjectFieldConfig{
			Type:        graphql.NewNonNull(graphql.String),
			Description: "CPU, MEMORY, INSTANCES, HTTP_REQUESTS, HTTP_LATENCY or BANDWIDTH.",
		},
		"start":      &graphql.InputObjectFieldConfig{Type: graphql.String},
		"end":        &graphql.InputObjectFieldConfig{Type: graphql.String},
		"resolution": &graphql.InputObjectFieldConfig{Type: graphql.Int},
		"parameters": &graphql.InputObjectFieldConfig{Type: graphql.NewList(metricsParameterInputType)},
		"groupBy": &graphql.InputObjectFieldConfig{
			Type:        graphql.String,
			Description: "Render's metrics-view group-by: RESOURCE (default; one series per resource), STATUS_CODE (HTTP_REQUESTS only) or NONE (one series for the view; not HTTP_LATENCY).",
		},
	},
})

// projectMetricResourceGQLType is one readable resource of the view and what
// the read did with it: CHARTED, NOT_CHARTED (the metric has no series for its
// type) or FAILED (its read failed and it adds nothing to the series).
var projectMetricResourceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ProjectMetricResource",
	Fields: graphql.Fields{
		"id":            gqlutil.ReqStrField(func(r ProjectMetricResource) any { return r.ID }),
		"name":          gqlutil.ReqStrField(func(r ProjectMetricResource) any { return r.Name }),
		"type":          gqlutil.ReqStrField(func(r ProjectMetricResource) any { return r.Type }),
		"environmentId": gqlutil.OptionalStrField(func(r ProjectMetricResource) any { return r.EnvironmentID }),
		"status":        gqlutil.ReqStrField(func(r ProjectMetricResource) any { return r.Status }),
	},
})

var projectMetricsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ProjectMetrics",
	Fields: graphql.Fields{
		// series carry `RESOURCE` (group by RESOURCE), `STATUS_CODE` (STATUS_CODE)
		// or no label (NONE), and `quantile` beside `RESOURCE` for several
		// percentiles.
		"series": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(metricSeriesGQLType))),
			func(m ProjectMetrics) any { return m.Series },
		),
		// resources is every resource of the view the caller may read, in the
		// project's order (services, then datastores).
		"resources": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(projectMetricResourceGQLType))),
			func(m ProjectMetrics) any { return m.Resources },
		),
	},
})

// GraphQLQuery returns the metrics dashboard queries for the composition root.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"metrics": &graphql.Field{
			Type: metricsResultGQLType,
			Args: graphql.FieldConfigArgument{
				"query": gqlutil.ReqArg(metricsQueryInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				rawScope, err := metricsScopeFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				var (
					workspace string
					all       []savedsearch.Resource
					resolved  savedsearch.ResolvedScope
				)
				if rawScope.Project != "" || rawScope.Environment != "" {
					if workspace, all, err = s.loadMetricScopeResources(p.Context, rawScope.Project, rawScope.Environment); err != nil {
						return nil, err
					}
				} else {
					resolved, err = savedsearch.ResolveScope(p.Context, nil, savedsearch.ScopeRequest{Resources: rawScope.Resources}, savedsearch.ScopePolicy{
						MaxResources: maxMetricResources,
					})
					if err != nil {
						return nil, err
					}
					if resolved.IDs, err = s.namedResources(p.Context, resolved); err != nil {
						return nil, err
					}
				}
				in, err := metricsQueryInputFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				if rawScope.Project != "" || rawScope.Environment != "" {
					resolved, err = savedsearch.FilterScope(workspace, all, in.scope, savedsearch.ScopePolicy{
						MaxResources: maxMetricResources,
						Keep:         metricResourcePredicate(in.query.Metric),
					})
					if err != nil {
						return nil, err
					}
				} else {
					if in.scope.Region != "" {
						return nil, fmt.Errorf("%w: region requires project or environment", core.ErrBadRequest)
					}
					if len(in.scope.Resources) == 1 && len(rawScope.Resources) == 1 && in.scope.Resources[0] != rawScope.Resources[0] {
						// CUSTOM replication selector rewrote primary -> read replica.
						resolved.IDs = in.scope.Resources
					}
				}
				series, err := s.graphQLMetrics(p.Context, in, resolved)
				if err != nil {
					return nil, err
				}
				return metricsResult{Series: series}, nil
			},
		},
		// One chart of a project's Service Metrics view (w3/m508).
		"projectMetrics": &graphql.Field{
			Type: projectMetricsGQLType,
			Args: graphql.FieldConfigArgument{
				"query": gqlutil.ReqArg(projectMetricsQueryInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				input, ok := p.Args["query"].(map[string]any)
				if !ok {
					return nil, fmt.Errorf("%w: query is required", core.ErrBadRequest)
				}
				project, _ := input["project"].(string)
				ctx := core.WithRequestMemo(core.WithAuditVerb(p.Context, AuditVerbMetrics))
				workspace, all, err := s.loadProjectMetricsResources(ctx, project)
				if err != nil {
					return nil, err
				}
				q, err := projectMetricsQueryFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				result, err := s.runProjectMetrics(ctx, workspace, all, q)
				if err == nil && q.Metric == MetricBandwidth {
					for i := range result.Series {
						bandwidthInMB(&result.Series[i].MetricSeries)
					}
				}
				return result, err
			},
		},
		"datastoreMetrics": &graphql.Field{
			Type: graphql.NewList(metricSeriesGQLType),
			Args: graphql.FieldConfigArgument{
				"query": gqlutil.ReqArg(datastoreMetricsQueryInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				input, ok := p.Args["query"].(map[string]any)
				if !ok {
					return nil, fmt.Errorf("%w: query is required", core.ErrBadRequest)
				}
				resource, _ := input["resource"].(string)
				if resource == "" {
					return nil, fmt.Errorf("%w: resource is required", core.ErrBadRequest)
				}
				rawKind, _ := input["kind"].(string)
				kind := strings.ToLower(strings.TrimSpace(rawKind))
				if kind == "" {
					kind = DatastoreDatabase
				}
				if err := s.authorizeDatastoreResource(p.Context, kind, resource); err != nil {
					return nil, err
				}
				q, err := datastoreMetricsQueryInputFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				series, err := s.DatastoreMetrics(p.Context, q)
				if err != nil {
					return nil, err
				}
				out := make([]QuantileSeries, 0, len(series))
				for _, ser := range series {
					if q.Metric == MetricBandwidth {
						bandwidthInMB(&ser)
					}
					out = append(out, QuantileSeries{MetricSeries: ser})
				}
				return out, nil
			},
		},
		// How far back the resource's metrics reach on its workspace plan
		// (w7/m427); null where no plan applies.
		"metricsRetention": gqlutil.KeyVerb(metricsRetentionGQLType, "resource", s.MetricsRetention),
		"monthToDateBandwidth": &graphql.Field{
			Type: monthToDateBandwidthGQLType,
			Args: graphql.FieldConfigArgument{
				"resourceId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.MonthToDateBandwidth(p.Context, p.Args["resourceId"].(string))
			},
		},
		"metricsFilters": &graphql.Field{
			Type: metricsFiltersResultGQLType,
			Args: graphql.FieldConfigArgument{
				"query": gqlutil.ReqArg(metricsFiltersQueryInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				scopeReq, q, httpOnly, err := metricsFiltersQueryFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				input, _ := p.Args["query"].(map[string]any)
				filters := metricsFilterValues(input)
				var resolved savedsearch.ResolvedScope
				if scopeReq.Project != "" || scopeReq.Environment != "" {
					workspace, all, err := s.loadMetricScopeResources(p.Context, scopeReq.Project, scopeReq.Environment)
					if err != nil {
						return nil, err
					}
					if err := applyGQLScopeNarrowing(&scopeReq, filters, nil); err != nil {
						return nil, err
					}
					resolved, err = savedsearch.FilterScope(workspace, all, scopeReq, savedsearch.ScopePolicy{
						MaxResources: maxMetricResources,
						Keep:         keepFilterResource(httpOnly),
					})
					if err != nil {
						return nil, err
					}
				} else {
					resolved, err = savedsearch.ResolveScope(p.Context, nil, savedsearch.ScopeRequest{Resources: scopeReq.Resources}, savedsearch.ScopePolicy{
						MaxResources: maxMetricResources,
					})
					if err != nil {
						return nil, err
					}
					if _, err := s.authorizeFilterTargets(core.WithAuditVerb(p.Context, AuditVerbMetricsFilters), resolved.IDs); err != nil {
						return nil, err
					}
					if scopeReq.Region != "" {
						return nil, fmt.Errorf("%w: region requires project or environment", core.ErrBadRequest)
					}
					if err := applyGQLScopeNarrowing(&scopeReq, filters, nil); err != nil {
						return nil, err
					}
				}
				// The window is judged only past authorization, like
				// projectMetrics: an unauthorized caller reads the
				// scope's refusal, never the window's 400.
				if input != nil {
					start, end, _, err := windowFromInput(input)
					if err != nil {
						return nil, err
					}
					q.Start, q.End = start, end
				}
				q.Resources = resolved.IDs
				if resolved.Scoped && len(scopeReq.Resources) == 0 {
					if q.Resources, err = s.readableMetricResourceIDs(p.Context, resolved.Resources); err != nil {
						return nil, err
					}
				}
				if len(q.Resources) == 0 {
					if err := s.checkEmptyMetricsFilters(q); err != nil {
						return nil, err
					}
					empty := make([]MetricsFilterValues, len(q.OutputFilters))
					for i, f := range q.OutputFilters {
						empty[i] = MetricsFilterValues{Field: f, Values: []string{}}
					}
					return metricsFiltersResult{Values: empty}, nil
				}
				values, err := s.MetricsFilters(p.Context, q)
				if err != nil {
					return nil, err
				}
				return metricsFiltersResult{Values: values}, nil
			},
		},
		"metricsPathFilterSuggestions": &graphql.Field{
			Type: metricsPathFilterSuggestionsGQLType,
			Args: graphql.FieldConfigArgument{
				"query": gqlutil.ReqArg(metricsPathFilterSuggestionsInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				q, err := metricsPathFilterSuggestionsQueryFromArgs(p.Args["query"])
				if err != nil {
					return nil, err
				}
				resolved, err := s.resolveMetricScope(p.Context, savedsearch.ScopeRequest{Resources: q.Apps}, maxMetricResources, nil)
				if err != nil {
					return nil, err
				}
				q.Apps = resolved.IDs
				paths, err := s.PathFilterSuggestions(p.Context, q)
				if err != nil {
					return nil, err
				}
				return metricsPathFilterSuggestionsResult{Paths: paths}, nil
			},
		},
	}
}

// graphQLMetrics answers GraphQL `metrics`: every resource of the scope the
// metric applies to, each read through the verb its own page reads, and, for
// a PROJECT or ENVIRONMENT read grouped by status code, method or host without
// RESOURCE, each group added up across the resources, as Render's project
// Service Metrics page charts Total Requests by status code (w2/m852).
func (s *Service) graphQLMetrics(ctx context.Context, in gqlMetricsQuery, resolved savedsearch.ResolvedScope) ([]QuantileSeries, error) {
	q := in.query
	if err := checkFanOut(max(len(in.scope.Resources), len(resolved.IDs)), 1, latencyFan(q.Metric, q.Quantiles)); err != nil {
		return nil, err
	}
	out := []QuantileSeries{}
	if len(resolved.IDs) == 0 {
		if err := s.checkEmptyMetricRead(ctx, resolved.WorkspaceID, q); err != nil {
			return nil, err
		}
		return out, nil
	}
	var err error
	isBandwidth := q.Metric == MetricBandwidth
	var completeThrough time.Time
	if isBandwidth {
		if q.Start, err = s.capStart(q.Start, q.End); err != nil {
			return nil, err
		}
		if q.Resolution == time.Hour {
			now := s.Now()
			q = q.normalized(now)
			if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
				return nil, err
			}
			if err := checkBandwidthGranularity(q.Start, q.End, q.Resolution); err != nil {
				return nil, err
			}
			completeThrough = q.End.UTC().Truncate(time.Hour)
			if latest := now.UTC().Truncate(time.Hour); completeThrough.After(latest) {
				completeThrough = latest
			}
			q.Start, q.End, q.Resolution = hourlyRead(q.Start, completeThrough, now)
		}
	}
	skipUnreadable := resolved.Scoped && len(in.scope.Resources) == 0
	anyRead := false
	for _, res := range resolved.IDs {
		var series []QuantileSeries
		if isBandwidth {
			series, err = s.graphQLBandwidth(ctx, q, res, in.byTrafficSource, completeThrough)
		} else {
			series, err = s.readGraphQLResource(ctx, q, res)
		}
		if err != nil {
			if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
				continue
			}
			return nil, err
		}
		anyRead = true
		out = append(out, series...)
	}
	if skipUnreadable && !anyRead {
		if err := s.checkEmptyMetricRead(ctx, resolved.WorkspaceID, in.query); err != nil {
			return nil, err
		}
	}
	if resolved.Scoped && !in.byResource && q.GroupBy != "" && q.Metric != MetricHTTPLatency {
		out = sumByLabel(seriesGroupLabel(q.GroupBy), out)
	}
	return out, nil
}

// readGraphQLResource reads one resource of a GraphQL `metrics` read: active
// connections and disk usage by the resource's kind, a datastore's App
// metrics, or a service's through MetricsWithQuantiles, which echoes the
// percentile of each latency series in its `parameters` (w5/m56).
func (s *Service) readGraphQLResource(ctx context.Context, q MetricQuery, res string) ([]QuantileSeries, error) {
	var series []MetricSeries
	var err error
	switch {
	case q.Metric == renderActiveConnections:
		series, err = s.activeConnections(ctx, q, res)
	case q.Metric == MetricDisk:
		series, err = s.diskUsage(ctx, q, res)
	case q.Metric == MetricReplicationLag || q.Metric == MetricReplicationApplyLag:
		// Percentage rides along so the read refuses it past authorization,
		// as every other read with no limit to divide by does.
		series, err = s.DatastoreMetrics(ctx, DatastoreMetricQuery{
			Kind: datastoreKindFor(res), Resource: res, Metric: q.Metric,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
			Percentage: q.Percentage,
		})
		for i := range series {
			if replica := series[i].Labels[LabelReplica]; replica != "" {
				id := core.ReadReplicaID(postgresName(series[i].Labels[LabelResource]), replica)
				series[i].SetLabel("CUSTOM", id)
				host := series[i].Labels["instance"]
				if host == "" {
					host = id
				}
				series[i].SetLabel("HOST", host)
			}
		}
	case core.IsDatastoreResource(res):
		series, err = s.datastoreAppMetric(ctx, q, res)
	default:
		q.App = res
		return s.MetricsWithQuantiles(ctx, q)
	}
	if err != nil {
		return nil, err
	}
	out := make([]QuantileSeries, 0, len(series))
	for _, ser := range series {
		out = append(out, QuantileSeries{MetricSeries: ser})
	}
	return out, nil
}

// diskUsage is Render's DISK_USAGE for one resource, the series REST's
// /metrics/disk-usage reads: a Postgres's or Key Value's disk, or a service's
// own, none when it has no disk. Window first, then authorization, then the
// refusals, as activeConnections; instance selection and replica aggregation
// apply to its per-instance series as to a service's CPU.
func (s *Service) diskUsage(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	kind := DatastoreService
	if core.IsDatastoreResource(resource) {
		kind = datastoreKindFor(resource)
	}
	if err := s.authorizeDatastoreResource(ctx, kind, resource); err != nil {
		return nil, err
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		return nil, err
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	q.Metric = MetricDisk
	if _, err := checkMetricArgs(q); err != nil {
		return nil, err
	}
	series, err := s.DatastoreMetrics(ctx, DatastoreMetricQuery{
		Kind: kind, Resource: resource, Metric: MetricDisk,
		Start: q.Start, End: q.End, Resolution: q.Resolution,
	})
	if err != nil {
		return nil, err
	}
	q.App = resource
	return applyInstanceSelection(q, series, nil)
}

// seriesGroupLabel is the series label a request group-by breaks a read out
// by: the sources' code for a status code, else the group-by's own name.
func seriesGroupLabel(groupBy string) string {
	if groupBy == groupByStatus {
		return sourceStatusCodeLabel
	}
	return groupBy
}

// metricsScopeFromArgs extracts the raw RESOURCE/PROJECT/ENVIRONMENT/REGION
// scope from a GraphQL MetricsQueryInput without judging metric names,
// filterDocument, RESOURCE_TYPE, windows, or aggregation arguments.
func metricsScopeFromArgs(raw any) (savedsearch.ScopeRequest, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return savedsearch.ScopeRequest{}, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}
	return rawScopeFromGQLFilters(metricsFilterValues(input))
}

// rawScopeFromGQLFilters extracts RESOURCE, PROJECT, ENVIRONMENT and REGION
// entries from a GraphQL MetricsFilterInput list without validating
// RESOURCE_TYPE or filterDocument.
func rawScopeFromGQLFilters(filters map[string][]string) (savedsearch.ScopeRequest, error) {
	single := func(field string) (string, error) {
		vals := savedsearch.NonBlank(filters[field])
		if len(vals) > 1 {
			return "", fmt.Errorf("%w: filters.%s accepts at most one value", core.ErrBadRequest, field)
		}
		if len(vals) == 1 {
			return vals[0], nil
		}
		return "", nil
	}
	project, err := single(filterFieldProject)
	if err != nil {
		return savedsearch.ScopeRequest{}, err
	}
	env, err := single(filterFieldEnvironment)
	if err != nil {
		return savedsearch.ScopeRequest{}, err
	}
	region, err := single(filterFieldRegion)
	if err != nil {
		return savedsearch.ScopeRequest{}, err
	}
	resources := savedsearch.NonBlank(filters[filterFieldResource])
	if len(resources) == 0 && project == "" && env == "" {
		return savedsearch.ScopeRequest{}, fmt.Errorf("%w: filters must include a RESOURCE, PROJECT, or ENVIRONMENT entry", core.ErrBadRequest)
	}
	return savedsearch.ScopeRequest{
		Project:     project,
		Environment: env,
		Region:      region,
		Resources:   resources,
	}, nil
}

// applyGQLScopeNarrowing validates RESOURCE_TYPE and filterDocument and attaches
// the resulting Narrow predicate to scope.
func applyGQLScopeNarrowing(scope *savedsearch.ScopeRequest, filters map[string][]string, rawDoc any) error {
	narrow, err := gqlScopeNarrowing(scope.Environment, savedsearch.NonBlank(filters[filterFieldResourceType]), rawDoc)
	if err != nil {
		return err
	}
	if narrow != nil && scope.Project == "" && scope.Environment == "" {
		return fmt.Errorf("%w: filters.%s and filterDocument narrow a PROJECT or ENVIRONMENT read; add one", core.ErrBadRequest, filterFieldResourceType)
	}
	scope.Narrow = narrow
	return nil
}

// scopeFromGQLFilters extracts RESOURCE, PROJECT, ENVIRONMENT and REGION
// entries from a GraphQL MetricsFilterInput list, and the narrowing its
// RESOURCE_TYPE entry and a filterDocument (rawDoc, nil for none) make of a
// PROJECT or ENVIRONMENT scope (w2/m852).
func scopeFromGQLFilters(filters map[string][]string, rawDoc any) (savedsearch.ScopeRequest, error) {
	scope, err := rawScopeFromGQLFilters(filters)
	if err != nil {
		return savedsearch.ScopeRequest{}, err
	}
	if err := applyGQLScopeNarrowing(&scope, filters, rawDoc); err != nil {
		return savedsearch.ScopeRequest{}, err
	}
	return scope, nil
}

// gqlScopeNarrowing is what a RESOURCE_TYPE filter (types, Render's spelling
// or bex's) and a filterDocument keep of a scope: a resource both keep, each
// by the rule a project's Service Metrics view narrows its resources with
// (savedsearch.Document.Scope, so a static site is a Service). nil when
// neither is given. The two must agree: a filterDocument naming another
// environment than filters.ENVIRONMENT, or keeping none of filters'
// resource types, is refused by field.
func gqlScopeNarrowing(env string, types []string, rawDoc any) (func(savedsearch.Resource) bool, error) {
	var docs []savedsearch.Document
	if len(types) > 0 {
		for _, v := range types {
			if _, ok := savedsearch.CanonicalResourceType(v); !ok {
				return nil, fmt.Errorf("%w: filters.%s values must be one of %s", core.ErrBadRequest, filterFieldResourceType, strings.Join(savedsearch.RenderResourceTypes, "|"))
			}
		}
		docs = append(docs, savedsearch.Document{Version: savedsearch.Version, Filters: []savedsearch.Filter{
			{Field: savedsearch.FieldResourceType, Operator: savedsearch.OpIs, Values: types},
		}})
	}
	if rawDoc != nil {
		doc, err := savedsearch.ParseValue(rawDoc, savedsearch.TypeMetrics)
		if err != nil {
			return nil, err
		}
		if err := checkDocumentAgrees(doc, env, types); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	if len(docs) == 0 {
		return nil, nil
	}
	return func(r savedsearch.Resource) bool {
		for _, d := range docs {
			if len(d.Scope(savedsearch.TypeMetrics, []savedsearch.Resource{r})) == 0 {
				return false
			}
		}
		return true
	}, nil
}

// checkDocumentAgrees refuses a filterDocument that contradicts the query's
// own filters: Render's page sends the two alike, so a document whose
// environment or resource types leave nothing of the filters' is a client
// error, named, rather than an empty chart.
func checkDocumentAgrees(doc savedsearch.Document, env string, types []string) error {
	if docEnv, _ := doc.Values(savedsearch.FieldEnvironment); env != "" && len(docEnv) > 0 &&
		ids.EnvironmentPublicID(docEnv[0]) != ids.EnvironmentPublicID(env) {
		return fmt.Errorf("%w: filters.%s and filterDocument's %s name different environments", core.ErrBadRequest, filterFieldEnvironment, savedsearch.FieldEnvironment)
	}
	docTypes, negated := doc.Values(savedsearch.FieldResourceType)
	if len(types) == 0 || len(docTypes) == 0 {
		return nil
	}
	kept := savedsearch.CanonicalResourceTypes(docTypes)
	for _, t := range savedsearch.CanonicalResourceTypes(types) {
		if slices.Contains(kept, t) != negated {
			return nil
		}
	}
	return fmt.Errorf("%w: filters.%s and filterDocument's %s keep no resource type in common", core.ErrBadRequest, filterFieldResourceType, savedsearch.FieldResourceType)
}

// gqlMetricsQuery is one GraphQL `metrics` read: its scope, the read each
// resource gets, whether aggregateBy keeps RESOURCE, and whether the name was
// ENRICHED_BANDWIDTH, a series per traffic type.
type gqlMetricsQuery struct {
	scope           savedsearch.ScopeRequest
	query           MetricQuery
	byResource      bool
	byTrafficSource bool
}

// metricsQueryInputFromArgs maps Render's dashboard `metrics(query:
// MetricsQueryInput!)` shape onto a scope and a MetricQuery.
func metricsQueryInputFromArgs(raw any) (gqlMetricsQuery, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return gqlMetricsQuery{}, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}

	name, _ := input["name"].(string)
	metric, ok := renderMetricNames[name]
	if !ok {
		return gqlMetricsQuery{}, unknownNameError(renderMetricNames)
	}
	q := MetricQuery{Metric: metric}
	if pct, ok := input["percentage"].(bool); ok {
		q.Percentage = pct
	}

	filters := metricsFilterValues(input)
	q.StatusCodes = nonEmptyValues(filters[filterFieldStatusCode])
	// HOST/PATH are parsed only so Metrics can refuse them (see MetricQuery.Hosts).
	q.Hosts = nonEmptyValues(filters[filterFieldHost])
	q.Paths = nonEmptyValues(filters[filterFieldPath])
	q.Instances = filters[filterFieldInstance]

	scopeReq, err := scopeFromGQLFilters(filters, input["filterDocument"])
	if err != nil {
		return gqlMetricsQuery{}, err
	}

	if q.Metric == MetricReplicationLag || q.Metric == MetricReplicationApplyLag {
		if custom := savedsearch.NonBlank(filters["CUSTOM"]); len(custom) > 0 {
			// Render's replica Metrics page sends the parent RESOURCE and
			// "<replica-id>-.*" as CUSTOM. Interpret it as an exact replica
			// selector rather than running an arbitrary pattern over names.
			replica, ok := strings.CutSuffix(custom[0], "-.*")
			primary, _, isReplica := core.SplitReadReplicaID(replica)
			if len(custom) != 1 || len(scopeReq.Resources) != 1 || !ok || !isReplica || scopeReq.Resources[0] != primary {
				return gqlMetricsQuery{}, fmt.Errorf("%w: CUSTOM replication filter must select a replica of its RESOURCE", core.ErrBadRequest)
			}
			scopeReq.Resources[0] = replica
		}
	}
	if q.Start, q.End, q.Resolution, err = windowFromInput(input); err != nil {
		return gqlMetricsQuery{}, err
	}
	// Render's project Service Metrics page asks bandwidth at its CPU step,
	// 30 seconds up to a 12-hour window; bex's finest bandwidth bucket is
	// minBandwidthStep, so a finer step reads at it rather than failing the
	// chart (w2/m852). REST and MCP keep refusing one.
	if q.Metric == MetricBandwidth && q.Resolution > 0 && q.Resolution < minBandwidthStep {
		q.Resolution = minBandwidthStep
	}
	q.Quantiles = parameterQuantiles(input)
	if method, _ := input["aggregateAllMethod"].(string); method != "" {
		replica, aggMax, parseErr := parseReplicaAggregate(method)
		if parseErr != nil {
			return gqlMetricsQuery{}, parseErr
		}
		q.ReplicaAggregate, q.AggregateMax = replica, aggMax
	}
	method, _ := input["aggregationMethod"].(string)
	if err := gqlAggregation(method, &q); err != nil {
		return gqlMetricsQuery{}, err
	}
	in := gqlMetricsQuery{scope: scopeReq, byTrafficSource: name == "ENRICHED_BANDWIDTH"}
	for i, v := range gqlutil.StringList(input["aggregateBy"]) {
		var groupBy string
		switch field := strings.ToUpper(v); field {
		case filterFieldResource:
			in.byResource = true
			continue
		case filterFieldInstance:
			// Render's own value for a series per instance, which cpu, memory
			// and disk reads already are; a request read stays summed across
			// instances (TestGraphQLAggregateByMapsToGroupBy).
			continue
		case filterFieldStatusCode, filterFieldMethod:
			// A status code or method groups http_requests only (w3/080): no
			// other metric's series carries the axis, so grouping one would
			// collapse every resource into a single series labeled with an
			// empty group. projectMetrics refuses the same combination by
			// name; HOST is refused per resource by Metrics.
			if q.Metric != MetricHTTPRequests {
				return gqlMetricsQuery{}, fmt.Errorf("%w: aggregateBy %s applies only to %s", core.ErrBadRequest, field, MetricHTTPRequests)
			}
			groupBy = groupByStatus
			if field == filterFieldMethod {
				groupBy = groupByMethod
			}
		case filterFieldHost:
			groupBy = groupByHost
		default:
			// An unknown value used to be dropped, answering the ungrouped
			// series with a 200 (w34-routine/280).
			return gqlMetricsQuery{}, core.BadEntry("aggregateBy", i, fmt.Sprintf("must be one of %s|%s|%s|%s|%s", filterFieldResource, filterFieldInstance, filterFieldStatusCode, filterFieldMethod, filterFieldHost))
		}
		// A read groups by one request field: a second one used to replace
		// the first without a word.
		if q.GroupBy != "" && q.GroupBy != groupBy {
			return gqlMetricsQuery{}, fmt.Errorf("%w: aggregateBy groups by one of %s, %s and %s, not two", core.ErrBadRequest, filterFieldStatusCode, filterFieldMethod, filterFieldHost)
		}
		q.GroupBy = groupBy
	}
	in.query = q
	return in, nil
}

// Render's dashboard aggregationMethod values beside the replica reductions
// (MIN, AVG, MAX, SUM): NONE keeps a series per instance, and QUANTILE is
// HTTP_LATENCY's percentile read (its bundle's enum, read 2026-12-08, w2/m852).
const (
	aggregationNone     = "NONE"
	aggregationQuantile = "QUANTILE"
)

// gqlAggregation applies Render's dashboard aggregationMethod to q: how a
// resource's instances combine (its Aggregation control's None, Min, Average
// and Max, and SUM for request counts), not REST's CPU interval aggregation,
// which REST's aggregationMethod and MCP's cpuUsageAggregationMethod keep.
// A method aggregateAllMethod contradicts is refused by both names.
func gqlAggregation(method string, q *MetricQuery) error {
	switch m := strings.ToUpper(strings.TrimSpace(method)); m {
	case "", aggregationNone:
	case replicaAggregateMin, replicaAggregateAvg, replicaAggregateMax, replicaAggregateSum:
		if q.ReplicaAggregate != "" && q.ReplicaAggregate != m {
			return fmt.Errorf("%w: aggregationMethod %s and aggregateAllMethod %s disagree", core.ErrBadRequest, m, q.ReplicaAggregate)
		}
		q.ReplicaAggregate = m
	case aggregationQuantile:
		if q.Metric != MetricHTTPLatency {
			return fmt.Errorf("%w: aggregationMethod %s applies only to HTTP_LATENCY", core.ErrBadRequest, aggregationQuantile)
		}
	default:
		return fmt.Errorf("%w: aggregationMethod must be one of NONE|MIN|AVG|MAX|SUM|QUANTILE", core.ErrBadRequest)
	}
	return nil
}

// projectMetricsQueryFromArgs maps projectMetrics' input onto a
// ProjectMetricQuery.
func projectMetricsQueryFromArgs(raw any) (ProjectMetricQuery, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return ProjectMetricQuery{}, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}
	name, _ := input["name"].(string)
	metric, ok := renderMetricNames[name]
	if !ok {
		return ProjectMetricQuery{}, unknownNameError(renderMetricNames)
	}
	q := ProjectMetricQuery{FilterDocument: input["filterDocument"], Metric: metric}
	q.Project, _ = input["project"].(string)
	q.Region, _ = input["region"].(string)
	q.GroupBy, _ = input["groupBy"].(string)
	var err error
	if q.Start, q.End, q.Resolution, err = windowFromInput(input); err != nil {
		return ProjectMetricQuery{}, err
	}
	q.Quantiles = parameterQuantiles(input)
	return q, nil
}

// unknownNameError refuses a query's name by the names it accepts, in order,
// never the one sent, which may be a secret pasted into the wrong field
// (w22/m1214).
func unknownNameError(names map[string]string) error {
	return fmt.Errorf("%w: name must be one of %s", core.ErrBadRequest, strings.Join(slices.Sorted(maps.Keys(names)), "|"))
}

// datastoreMetricsQueryInputFromArgs maps datastoreMetrics' input onto a
// DatastoreMetricQuery — the sibling of metricsQueryInputFromArgs.
func datastoreMetricsQueryInputFromArgs(raw any) (DatastoreMetricQuery, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return DatastoreMetricQuery{}, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}

	resource, _ := input["resource"].(string)
	if resource == "" {
		return DatastoreMetricQuery{}, fmt.Errorf("%w: resource is required", core.ErrBadRequest)
	}
	name, _ := input["name"].(string)
	metric, ok := datastoreMetricNames[strings.ToUpper(name)]
	if !ok {
		return DatastoreMetricQuery{}, unknownNameError(datastoreMetricNames)
	}
	rawKind, _ := input["kind"].(string)
	kind := strings.ToLower(strings.TrimSpace(rawKind))
	if kind == "" {
		kind = DatastoreDatabase
	}
	percentage, _ := input["percentage"].(bool)
	q := DatastoreMetricQuery{Kind: kind, Resource: resource, Metric: metric, Percentage: percentage}

	var err error
	if q.Start, q.End, q.Resolution, err = windowFromInput(input); err != nil {
		return DatastoreMetricQuery{}, err
	}

	return q, nil
}

// parameterQuantiles reads Render's `parameters` list: each entry names a
// quantile. A single entry is the ordinary percentile pick, several entries
// are the percentile "All" overlay (w5/m56) — collect them all and let
// MetricsWithQuantiles fan out.
func parameterQuantiles(input map[string]any) []float64 {
	var out []float64
	params, _ := input["parameters"].([]any)
	for _, pr := range params {
		if m, ok := pr.(map[string]any); ok {
			if ql, ok := m["quantile"].(float64); ok {
				out = append(out, ql)
			}
		}
	}
	return out
}

// metricsFilterValues indexes Render's `filters: [{field, values}]` array by
// field name, shared by both GraphQL query inputs. Entries that aren't objects,
// and entries naming a field bex doesn't honor, are ignored — Render's clients
// send the full vocabulary regardless of which metric is being read.
func metricsFilterValues(input map[string]any) map[string][]string {
	filters, _ := input["filters"].([]any)
	values := make(map[string][]string, len(filters))
	for _, f := range filters {
		filter, ok := f.(map[string]any)
		if !ok {
			continue
		}
		field, _ := filter["field"].(string)
		values[field] = append(values[field], gqlutil.StringList(filter["values"])...)
	}
	return values
}

// windowFromInput parses the start/end/resolution window shared by both
// GraphQL query inputs. Malformed timestamps error (core.ParseTime) rather
// than silently falling back to the default window, which would answer a
// window other than the one the caller asked for.
func windowFromInput(input map[string]any) (start, end time.Time, resolution time.Duration, err error) {
	if start, err = core.ParseTimeArg("start", gqlutil.StrPtr(input, "start")); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	if end, err = core.ParseTimeArg("end", gqlutil.StrPtr(input, "end")); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	if n, ok := input["resolution"].(int); ok {
		if resolution, err = parseResolutionSeconds("resolution", float64(n), 1); err != nil {
			return time.Time{}, time.Time{}, 0, err
		}
	}
	return start, end, resolution, nil
}

func metricsFiltersQueryFromArgs(raw any) (savedsearch.ScopeRequest, MetricsFiltersQuery, bool, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return savedsearch.ScopeRequest{}, MetricsFiltersQuery{}, false, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}
	filters := metricsFilterValues(input)
	scopeReq, err := rawScopeFromGQLFilters(filters)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricsFiltersQuery{}, false, err
	}
	// The window is not judged here: the resolver parses it only after
	// the scope resolves and authorizes, so an unauthorized caller reads
	// the scope's refusal instead of the window's 400.
	outFilters := gqlutil.StringList(input["outputFilters"])
	httpOnly := strings.EqualFold(gqlutil.Str(input, "type"), "HTTP")
	return scopeReq, MetricsFiltersQuery{
		Resources:     scopeReq.Resources,
		Hosts:         nonEmptyValues(filters[filterFieldHost]),
		StatusCodes:   nonEmptyValues(filters[filterFieldStatusCode]),
		Instances:     filters[filterFieldInstance],
		OutputFilters: outFilters,
	}, httpOnly, nil
}

func metricsPathFilterSuggestionsQueryFromArgs(raw any) (PathFilterSuggestionsQuery, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return PathFilterSuggestionsQuery{}, fmt.Errorf("%w: query is required", core.ErrBadRequest)
	}
	serviceIDs := savedsearch.NonBlank(gqlutil.StringList(input["serviceIDs"]))
	if len(serviceIDs) == 0 {
		return PathFilterSuggestionsQuery{}, fmt.Errorf("%w: serviceIDs must include at least one service", core.ErrBadRequest)
	}
	return PathFilterSuggestionsQuery{
		Apps:  serviceIDs,
		Paths: nonEmptyValues(gqlutil.StringList(input["paths"])),
	}, nil
}
