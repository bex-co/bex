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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Settings reads every workspace's metrics stream.
type Settings interface {
	ListAllMetricsStreamSettings(ctx context.Context) ([]store.MetricsStreamSetting, error)
	ListServiceGroupings(ctx context.Context, workspaceID string) (map[string]store.ServiceGrouping, error)
	// ListPlacementNames names the workspace's projects and environments, for
	// a Postgres's and Key Value's labels, which carry ids.
	ListPlacementNames(ctx context.Context, workspaceID string) (store.PlacementNames, error)
}

// MonitorSource lists the Postgres with Datadog monitoring (empty workspaceID:
// every workspace's).
type MonitorSource interface {
	ListPostgresDatadog(ctx context.Context, workspaceID string) ([]store.PostgresDatadog, error)
}

// Tokens reads a stream's token from OpenBao (SecretPath).
type Tokens interface {
	Get(ctx context.Context, path string) (map[string]string, error)
}

// Workload is one running service of a workspace: its App, its public id and
// name, its Traefik routers and each router's host.
type Workload struct {
	ID, Name string
	App      *appv1alpha1.App
	Routers  []string
	// RouterHost maps a router to the host it serves, for the `host` attribute.
	RouterHost map[string]string
}

// Workloads lists a workspace's streamable services: web services, private
// services and background workers. Static sites, cron jobs and one-off jobs
// emit no metrics, as on Render.
type Workloads interface {
	Workloads(ctx context.Context, workspaceID string) ([]Workload, error)
}

// Datastore is one managed Postgres or Key Value of a workspace, as the
// exporter reads it: its public id and name, and the queries that read it.
type Datastore struct {
	ID, Name string
	// ProjectID and EnvironmentID are its CR's placement labels (empty when
	// unplaced); a read replica takes its Postgres's.
	ProjectID, EnvironmentID string
	// Queries are the datastore's own reads (metrics.StreamPostgresQueries
	// or StreamKeyValueQueries).
	Queries []metrics.StreamQuery
	// ReplicaIDs maps a read replica's CNPG cluster to its public id, the
	// replication_host of its lag series. A cluster not in it is dropped.
	ReplicaIDs map[string]string
	// Replicas are the Postgres's read replicas, each its own resource.
	Replicas []Datastore
	// Cluster is the Postgres's CNPG cluster, whose slow locks the exporter
	// counts from its log lines (lockwaits.go); empty for a Key Value.
	Cluster string
}

// Datastores lists a workspace's streamable Postgres and Key Value instances.
type Datastores interface {
	Datastores(ctx context.Context, workspaceID string) ([]Datastore, error)
}

// Query runs an instant query against Prometheus.
type Query func(ctx context.Context, promql string) ([]Sample, error)

// Sample is one result series of an instant query.
type Sample struct {
	Labels map[string]string
	Value  float64
}

// Exporter pushes each streaming workspace's service metrics to its provider
// once an Interval (ADR129).
type Exporter struct {
	Settings  Settings
	Tokens    Tokens
	Workloads Workloads
	// Datastores adds the workspace's Postgres and Key Value series; nil
	// streams services only.
	Datastores Datastores
	// Monitors lists the Postgres with Datadog monitoring (w2/130), whose
	// series also go to their own Datadog account; nil sends none.
	Monitors MonitorSource
	// DatadogIntake is the API origin of a monitored Postgres's site; nil is
	// DatadogIntakeURL. Tests point it at a local receiver.
	DatadogIntake func(site string) string
	Query         Query
	// LockWaits counts a Postgres's slow lock waits from its log lines in Loki;
	// nil streams no slow-lock series.
	LockWaits metrics.LockWaitsSource
	// HTTP is the client every delivery goes through: its dialer refuses
	// non-public addresses (netutil.SafeDialContext).
	HTTP    *http.Client
	Metrics *ExporterMetrics
	// Interval is the push period; 60 seconds when zero.
	Interval time.Duration
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	startedAt time.Time
	mu        sync.Mutex
	locks     lockTotals
	tokens    map[string]string // last good token by workspace, kept through an OpenBao outage
}

// ExporterMetrics are the exporter's delivery counters. Labels are bounded
// reasons, never a workspace (ADR010's series budget); the detail is logged.
type ExporterMetrics struct {
	points   prometheus.Counter
	sends    *prometheus.CounterVec
	failures *prometheus.CounterVec
}

// NewExporterMetrics registers the counters on reg (nil registers none).
func NewExporterMetrics(reg prometheus.Registerer) *ExporterMetrics {
	m := &ExporterMetrics{
		points: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bex_metrics_exporter_points_sent_total", Help: "Metric data points delivered to a metrics stream destination."}),
		sends: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_metrics_exporter_sends_total", Help: "Deliveries to metrics stream destinations, by provider."}, []string{"provider"}),
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_metrics_exporter_failures_total", Help: "Failed collections and deliveries, by reason (settings, token, services, query, rejected, transport)."}, []string{"reason"}),
	}
	if reg != nil {
		reg.MustRegister(m.points, m.sends, m.failures)
	}
	return m
}

func (m *ExporterMetrics) failure(reason string) {
	if m != nil {
		m.failures.WithLabelValues(reason).Inc()
	}
}

func (e *Exporter) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Run pushes every Interval until ctx ends.
func (e *Exporter) Run(ctx context.Context) {
	interval := e.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	e.startedAt = e.now()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		e.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick collects and pushes once for every workspace with a stream. Workspaces
// are independent: one's failure does not hold up another's push.
func (e *Exporter) Tick(ctx context.Context) {
	if e.startedAt.IsZero() {
		e.startedAt = e.now()
	}
	rows, err := e.Settings.ListAllMetricsStreamSettings(ctx)
	if err != nil {
		e.Metrics.failure("settings")
		log.Printf("metrics-exporter: read settings: %v", err)
		return
	}
	var wg sync.WaitGroup
	for _, row := range rows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := e.push(ctx, row); err != nil {
				log.Printf("metrics-exporter: workspace %s (%s): %v", row.WorkspaceID, row.Provider, err)
			}
		}()
	}
	for ws, monitored := range e.monitoredByWorkspace(ctx) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.pushMonitored(ctx, ws, monitored)
		}()
	}
	wg.Wait()
}

// monitoredByWorkspace groups the Postgres with Datadog monitoring by workspace.
func (e *Exporter) monitoredByWorkspace(ctx context.Context) map[string][]store.PostgresDatadog {
	if e.Monitors == nil || e.Datastores == nil {
		return nil
	}
	rows, err := e.Monitors.ListPostgresDatadog(ctx, "")
	if err != nil {
		e.Metrics.failure("settings")
		log.Printf("metrics-exporter: read postgres datadog: %v", err)
		return nil
	}
	out := map[string][]store.PostgresDatadog{}
	for _, r := range rows {
		out[r.WorkspaceID] = append(out[r.WorkspaceID], r)
	}
	return out
}

// pushMonitored sends each monitored Postgres's series (and its read
// replicas') to its own Datadog account, with its own key. A database's key
// or delivery failure holds up no other.
func (e *Exporter) pushMonitored(ctx context.Context, workspaceID string, monitored []store.PostgresDatadog) {
	only := map[string]bool{}
	for _, m := range monitored {
		only[m.PostgresID] = true
	}
	byID, err := e.collectDatastores(ctx, workspaceID, only)
	if err != nil {
		log.Printf("metrics-exporter: workspace %s: %v", workspaceID, err)
		return
	}
	for _, m := range monitored {
		resources := byID[m.PostgresID]
		if len(resources) == 0 {
			continue
		}
		data, err := e.Tokens.Get(ctx, PostgresSecretPath(workspaceID, m.PostgresID))
		if err != nil || data[SecretKey] == "" {
			e.Metrics.failure("token")
			log.Printf("metrics-exporter: workspace %s postgres %s: read datadog key", workspaceID, m.PostgresID)
			continue
		}
		if _, ok := datadogSites[m.Site]; !ok {
			continue
		}
		intake := DatadogIntakeURL
		if e.DatadogIntake != nil {
			intake = e.DatadogIntake
		}
		if err := e.deliver(ctx, ProviderDatadog, intake(m.Site), data[SecretKey], resources); err != nil {
			log.Printf("metrics-exporter: workspace %s postgres %s (DATADOG): %v", workspaceID, m.PostgresID, err)
		}
	}
}

func (e *Exporter) token(ctx context.Context, row store.MetricsStreamSetting) (string, error) {
	if !row.HasToken {
		return "", nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	data, err := e.Tokens.Get(ctx, SecretPath(row.WorkspaceID))
	if err == nil && data[SecretKey] != "" {
		if e.tokens == nil {
			e.tokens = map[string]string{}
		}
		e.tokens[row.WorkspaceID] = data[SecretKey]
		return data[SecretKey], nil
	}
	if last, ok := e.tokens[row.WorkspaceID]; ok && err != nil {
		return last, nil
	}
	e.Metrics.failure("token")
	return "", fmt.Errorf("read token: %v", err)
}

func (e *Exporter) push(ctx context.Context, row store.MetricsStreamSetting) error {
	token, err := e.token(ctx, row)
	if err != nil {
		return err
	}
	resources, err := e.Collect(ctx, row.WorkspaceID)
	if err != nil {
		return err
	}
	return e.deliver(ctx, row.Provider, row.URL, token, resources)
}

// deliver encodes resources for provider and posts them to its intake at url.
func (e *Exporter) deliver(ctx context.Context, provider, rawURL, token string, resources []Resource) error {
	if len(resources) == 0 {
		return nil
	}
	now := e.now()
	var body []byte
	var err error
	contentType := "application/x-protobuf"
	if provider == ProviderDatadog {
		contentType = "application/json"
		if body, err = EncodeDatadog(resources, now); err != nil {
			return err
		}
	} else {
		body = EncodeOTLP(resources, e.startedAt, now)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, DeliveryURL(provider, rawURL), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	for _, h := range AuthHeader(provider, token) {
		req.Header.Set(h.Key, h.Value)
	}
	resp, err := e.HTTP.Do(req)
	if err != nil {
		e.Metrics.failure("transport")
		return fmt.Errorf("deliver: %s", redactURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		e.Metrics.failure("rejected")
		return fmt.Errorf("the destination answered %d", resp.StatusCode)
	}
	if e.Metrics != nil {
		e.Metrics.sends.WithLabelValues(provider).Inc()
		n := 0
		for _, r := range resources {
			for _, m := range r.Metrics {
				n += len(m.Points)
			}
		}
		e.Metrics.points.Add(float64(n))
	}
	return nil
}

// redactURLError keeps a transport error's reason and drops the URL, which a
// workspace may have put a credential in.
func redactURLError(err error) string {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err.Error()
	}
	return err.Error()
}

// Collect reads a workspace's services' metrics from Prometheus and shapes
// them as Render's resources, one per service instance.
func (e *Exporter) Collect(ctx context.Context, workspaceID string) ([]Resource, error) {
	workloads, err := e.Workloads.Workloads(ctx, workspaceID)
	if err != nil {
		e.Metrics.failure("services")
		return nil, fmt.Errorf("list services: %v", err)
	}
	groupings, err := e.Settings.ListServiceGroupings(ctx, workspaceID)
	if err != nil {
		// Project and environment are optional attributes; push without them.
		log.Printf("metrics-exporter: workspace %s: read groupings: %v", workspaceID, err)
		groupings = nil
	}
	var out []Resource
	for _, svc := range workloads {
		g := groupings[svc.ID]
		resources, err := e.collectService(ctx, svc, g)
		if err != nil {
			e.Metrics.failure("query")
			log.Printf("metrics-exporter: workspace %s service %s: %v", workspaceID, svc.ID, err)
			continue
		}
		out = append(out, resources...)
	}
	if e.Datastores == nil {
		return out, nil
	}
	byID, err := e.collectDatastores(ctx, workspaceID, nil)
	if err != nil {
		log.Printf("metrics-exporter: workspace %s: %v", workspaceID, err)
		return out, nil
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		out = append(out, byID[id]...)
	}
	return out, nil
}

// collectDatastores reads the series of the workspace's Postgres and Key
// Values (only those named in only, when it is set), each with its read
// replicas', keyed by the datastore's id.
func (e *Exporter) collectDatastores(ctx context.Context, workspaceID string, only map[string]bool) (map[string][]Resource, error) {
	stores, err := e.Datastores.Datastores(ctx, workspaceID)
	if err != nil {
		e.Metrics.failure("services")
		return nil, fmt.Errorf("list datastores: %v", err)
	}
	names, err := e.Settings.ListPlacementNames(ctx, workspaceID)
	if err != nil {
		// Project and environment are optional attributes; push without them.
		log.Printf("metrics-exporter: workspace %s: read placement names: %v", workspaceID, err)
	}
	out := map[string][]Resource{}
	for _, d := range stores {
		if only != nil && !only[d.ID] {
			continue
		}
		g := names.Grouping(d.ProjectID, d.EnvironmentID)
		for _, target := range append([]Datastore{d}, d.Replicas...) {
			resources, err := e.collect(ctx, target.ID, target.Name, g, target.Queries, nil, target.ReplicaIDs)
			if err != nil {
				e.Metrics.failure("query")
				log.Printf("metrics-exporter: workspace %s datastore %s: %v", workspaceID, target.ID, err)
				continue
			}
			out[d.ID] = append(out[d.ID], e.withSlowLocks(ctx, workspaceID, target, resources)...)
		}
	}
	return out, nil
}

func (e *Exporter) collectService(ctx context.Context, svc Workload, g store.ServiceGrouping) ([]Resource, error) {
	return e.collect(ctx, svc.ID, svc.Name, g, metrics.StreamServiceQueries(svc.App, svc.Routers), svc.RouterHost, nil)
}

// collect runs one resource's queries and shapes their samples as its
// instances' resources. routerHost resolves the HTTP series' host and
// replicaID the lag series' replication_host.
func (e *Exporter) collect(ctx context.Context, svcID, svcName string, g store.ServiceGrouping, queries []metrics.StreamQuery, routerHost, replicaID map[string]string) ([]Resource, error) {
	byInstance := map[string]*Resource{}
	var order []string
	instance := func(id string) *Resource {
		r := byInstance[id]
		if r == nil {
			attrs := []Attr{{"service.name", svcName}, {"service.id", svcID}, {"service.instance.id", id}}
			if g.Project != "" {
				attrs = append(attrs, Attr{"service.project", g.Project})
			}
			if g.Environment != "" {
				attrs = append(attrs, Attr{"service.environment", g.Environment})
			}
			r = &Resource{Attrs: attrs}
			byInstance[id] = r
			order = append(order, id)
		}
		return r
	}
	var firstErr error
	for _, q := range queries {
		samples := []Sample{{Labels: map[string]string{}, Value: q.Constant}}
		if q.Query != "" {
			var err error
			if samples, err = e.Query(ctx, q.Query); err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %v", q.Name, err)
				}
				continue
			}
		}
		// HTTP and disk series are the service's, not an instance's: Render's
		// service.instance.id is the service id for them.
		points := map[string][]Point{}
		for _, s := range samples {
			if math.IsNaN(s.Value) || math.IsInf(s.Value, 0) {
				continue
			}
			id := s.Labels["pod"]
			attrs, ok := labelAttrs(q.Attrs, s.Labels, replicaID)
			if !ok {
				continue
			}
			if q.HTTP {
				id = svcID
				attrs = []Attr{{"host", routerHost[s.Labels["router"]]}, {"status_code", s.Labels["code"]}}
				if q.Quantile != "" {
					attrs = append([]Attr{{"quantile", q.Quantile}}, attrs...)
				}
			}
			if id == "" || q.Disk {
				id = svcID
			}
			points[id] = append(points[id], Point{Attrs: attrs, Value: s.Value})
		}
		for id, pts := range points {
			if q.HTTP {
				pts = mergeHTTP(pts, q.Cumulative)
			}
			r := instance(id)
			r.Metrics = append(r.Metrics, Metric{Name: q.Name, Unit: q.Unit, Cumulative: q.Cumulative, Points: pts})
		}
	}
	slices.Sort(order)
	out := make([]Resource, 0, len(order))
	for _, id := range order {
		out = append(out, *byInstance[id])
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// labelAttrs turns a sample's labels into the attributes a query names, in
// key order. A replication_host is the replica's public id, and a sample of a
// replica that is gone reports false and is dropped.
func labelAttrs(names, labels, replicaID map[string]string) ([]Attr, bool) {
	var attrs []Attr
	for _, label := range slices.Sorted(maps.Keys(names)) {
		key, value := names[label], labels[label]
		if key == metrics.StreamAttrReplicationHost {
			if value = replicaID[value]; value == "" {
				return nil, false
			}
		}
		if value != "" {
			attrs = append(attrs, Attr{key, value})
		}
	}
	return attrs, true
}

// mergeHTTP joins the points of routers that serve one host (a service's
// www and apex redirect routers, say) into one per host and status code, so
// Render's series is unique by its attributes: request counts add up, and a
// latency quantile keeps the largest.
func mergeHTTP(pts []Point, sum bool) []Point {
	byKey := map[string]int{}
	var out []Point
	for _, p := range pts {
		key := fmt.Sprint(p.Attrs)
		if i, ok := byKey[key]; ok {
			if sum {
				out[i].Value += p.Value
			} else {
				out[i].Value = max(out[i].Value, p.Value)
			}
			continue
		}
		byKey[key] = len(out)
		out = append(out, p)
	}
	return out
}

// PrometheusQuery returns a Query over Prometheus's instant-query API at base.
func PrometheusQuery(hc *http.Client, base string) Query {
	return func(ctx context.Context, promql string) ([]Sample, error) {
		u := fmt.Sprintf("%s/api/v1/query?%s", trimSlash(base), url.Values{"query": {promql}}.Encode())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("prometheus: status %d", resp.StatusCode)
		}
		var body struct {
			Status string `json:"status"`
			Data   struct {
				Result []struct {
					Metric map[string]string  `json:"metric"`
					Value  [2]json.RawMessage `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&body); err != nil {
			return nil, fmt.Errorf("decode prometheus response: %w", err)
		}
		out := make([]Sample, 0, len(body.Data.Result))
		for _, r := range body.Data.Result {
			var s string
			if err := json.Unmarshal(r.Value[1], &s); err != nil {
				continue
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				continue
			}
			out = append(out, Sample{Labels: r.Metric, Value: v})
		}
		return out, nil
	}
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
