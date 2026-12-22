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
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// decoded is what a recording OTLP receiver reads back out of a request.
type decoded struct {
	resource map[string]string
	metric   string
	unit     string
	sum      bool
	monotone bool
	cumul    bool
	points   []decodedPoint
}

type decodedPoint struct {
	attrs map[string]string
	value float64
	start uint64
	time  uint64
}

func fields(t *testing.T, b []byte, fn func(num protowire.Number, typ protowire.Type, v []byte, u uint64)) {
	t.Helper()
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			t.Fatalf("bad tag: %v", protowire.ParseError(n))
		}
		b = b[n:]
		switch typ {
		case protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			fn(num, typ, v, 0)
			b = b[n:]
		case protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			fn(num, typ, nil, v)
			b = b[n:]
		case protowire.Fixed64Type:
			v, n := protowire.ConsumeFixed64(b)
			fn(num, typ, nil, v)
			b = b[n:]
		default:
			t.Fatalf("unexpected wire type %d", typ)
		}
	}
}

func kv(t *testing.T, b []byte) (string, string) {
	var k, v string
	fields(t, b, func(num protowire.Number, _ protowire.Type, val []byte, _ uint64) {
		switch num {
		case 1:
			k = string(val)
		case 2:
			fields(t, val, func(n protowire.Number, _ protowire.Type, s []byte, _ uint64) {
				if n == 1 {
					v = string(s)
				}
			})
		}
	})
	return k, v
}

func decodeOTLP(t *testing.T, body []byte) []decoded {
	t.Helper()
	var out []decoded
	fields(t, body, func(_ protowire.Number, _ protowire.Type, rm []byte, _ uint64) {
		res := map[string]string{}
		var metrics [][]byte
		fields(t, rm, func(num protowire.Number, _ protowire.Type, v []byte, _ uint64) {
			switch num {
			case 1:
				fields(t, v, func(_ protowire.Number, _ protowire.Type, a []byte, _ uint64) {
					k, val := kv(t, a)
					res[k] = val
				})
			case 2:
				fields(t, v, func(n protowire.Number, _ protowire.Type, m []byte, _ uint64) {
					if n == 2 {
						metrics = append(metrics, m)
					}
				})
			}
		})
		for _, m := range metrics {
			d := decoded{resource: res}
			fields(t, m, func(num protowire.Number, _ protowire.Type, v []byte, _ uint64) {
				readPoints := func(body []byte) {
					fields(t, body, func(n protowire.Number, _ protowire.Type, p []byte, u uint64) {
						switch n {
						case 1:
							pt := decodedPoint{attrs: map[string]string{}}
							fields(t, p, func(pn protowire.Number, _ protowire.Type, pv []byte, pu uint64) {
								switch pn {
								case 2:
									pt.start = pu
								case 3:
									pt.time = pu
								case 4:
									pt.value = float64frombits(pu)
								case 7:
									k, val := kv(t, pv)
									pt.attrs[k] = val
								}
							})
							d.points = append(d.points, pt)
						case 2:
							d.cumul = u == otlpCumulative
						case 3:
							d.monotone = u == 1
						}
					})
				}
				switch num {
				case 1:
					d.metric = string(v)
				case 3:
					d.unit = string(v)
				case 5:
					readPoints(v)
				case 7:
					d.sum = true
					readPoints(v)
				}
			})
			out = append(out, d)
		}
	})
	return out
}

type recorder struct {
	mu      sync.Mutex
	paths   []string
	headers []http.Header
	bodies  [][]byte
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	b, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.paths = append(r.paths, req.URL.Path)
	r.headers = append(r.headers, req.Header.Clone())
	r.bodies = append(r.bodies, b)
	r.mu.Unlock()
}

type fakeSettings struct {
	rows      []store.MetricsStreamSetting
	groupings map[string]store.ServiceGrouping
	names     store.PlacementNames
}

func (f fakeSettings) ListPlacementNames(context.Context, string) (store.PlacementNames, error) {
	return f.names, nil
}

func (f fakeSettings) ListAllMetricsStreamSettings(context.Context) ([]store.MetricsStreamSetting, error) {
	return f.rows, nil
}

func (f fakeSettings) ListServiceGroupings(context.Context, string) (map[string]store.ServiceGrouping, error) {
	return f.groupings, nil
}

type fakeTokens map[string]string

func (f fakeTokens) Get(_ context.Context, path string) (map[string]string, error) {
	return map[string]string{SecretKey: f[path]}, nil
}

type fakeWorkloads []Workload

func (f fakeWorkloads) Workloads(context.Context, string) ([]Workload, error) { return f, nil }

func webWorkload(withDisk bool) Workload {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService},
	}
	if withDisk {
		app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "d", MountPath: "/data", SizeGB: 2}
	}
	return Workload{ID: "srv-1", Name: "api", App: app, Routers: []string{"tea-a-web-api-example-com-x"},
		RouterHost: map[string]string{"tea-a-web-api-example-com-x": "api.example.com"}}
}

// promByMetric answers each of the exporter's queries by the series it reads.
func promByMetric(q string) []Sample {
	pod := map[string]string{"pod": "web-abc-1"}
	switch {
	case strings.Contains(q, "kube_pod_container_resource_limits"):
		return []Sample{{Labels: pod, Value: 0.5}}
	case strings.Contains(q, "histogram_quantile"):
		return []Sample{{Labels: map[string]string{"router": "tea-a-web-api-example-com-x", "code": "200"}, Value: 0.25}}
	case strings.Contains(q, "traefik_router_requests_total"):
		return []Sample{
			{Labels: map[string]string{"router": "tea-a-web-api-example-com-x", "code": "200"}, Value: 40},
			{Labels: map[string]string{"router": "tea-a-web-api-example-com-x", "code": "500"}, Value: 2},
		}
	case strings.Contains(q, "kubelet_volume_stats_used_bytes"):
		return []Sample{{Labels: map[string]string{}, Value: 1024}}
	}
	return []Sample{{Labels: pod, Value: 7}}
}

func newExporter(rec *recorder, provider string, w ...Workload) (*Exporter, *httptest.Server) {
	srv := httptest.NewServer(rec)
	return &Exporter{
		Settings: fakeSettings{
			rows:      []store.MetricsStreamSetting{{WorkspaceID: "tea-a", Provider: provider, URL: srv.URL, HasToken: true}},
			groupings: map[string]store.ServiceGrouping{"srv-1": {Project: "shop", Environment: "prod"}},
			names: store.PlacementNames{
				Projects:     map[string]string{"prj-1": "shop"},
				Environments: map[string]string{"env-1": "prod"},
			},
		},
		Tokens:    fakeTokens{SecretPath("tea-a"): "s3cret"},
		Workloads: fakeWorkloads(w),
		Query:     func(_ context.Context, q string) ([]Sample, error) { return promByMetric(q), nil },
		HTTP:      srv.Client(),
		Now:       func() time.Time { return time.Unix(1_800_000_000, 0) },
	}, srv
}

func TestExporterPushesEveryServiceMetricUnderRendersNamesAndAttributes(t *testing.T) {
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderCustom, webWorkload(true))
	defer srv.Close()
	e.Tick(context.Background())

	if len(rec.bodies) != 1 {
		t.Fatalf("want one delivery, got %d", len(rec.bodies))
	}
	if rec.paths[0] != "/v1/metrics" {
		t.Errorf("OTLP path = %q", rec.paths[0])
	}
	if got := rec.headers[0].Get("Authorization"); got != "Bearer s3cret" {
		t.Errorf("Authorization = %q", got)
	}
	if got := rec.headers[0].Get("Content-Type"); got != "application/x-protobuf" {
		t.Errorf("Content-Type = %q", got)
	}
	byName := map[string][]decoded{}
	for _, d := range decodeOTLP(t, rec.bodies[0]) {
		byName[d.metric] = append(byName[d.metric], d)
	}
	cumulative := map[string]bool{
		"render.service.cpu.time": true, "render.service.network.transmit.bytes": true,
		"render.service.network.receive.bytes": true, "render.service.http.requests.total": true,
	}
	for _, name := range []string{
		"render.service.cpu.limit", "render.service.cpu.time",
		"render.service.memory.limit", "render.service.memory.usage", "render.service.memory.rss", "render.service.memory.cache",
		"render.service.network.transmit.bytes", "render.service.network.receive.bytes",
		"render.service.http.requests.total", "render.service.http.requests.latency",
		"render.service.disk.capacity", "render.service.disk.usage",
	} {
		ds := byName[name]
		if len(ds) == 0 {
			t.Errorf("%s was not sent", name)
			continue
		}
		for _, d := range ds {
			if d.resource["service.name"] != "api" || d.resource["service.id"] != "srv-1" || d.resource["service.instance.id"] == "" {
				t.Errorf("%s resource = %v", name, d.resource)
			}
			if d.resource["service.project"] != "shop" || d.resource["service.environment"] != "prod" {
				t.Errorf("%s resource lacks project and environment: %v", name, d.resource)
			}
			if d.sum != cumulative[name] || d.cumul != cumulative[name] || d.monotone != cumulative[name] {
				t.Errorf("%s: sum=%v cumulative=%v monotonic=%v, want sum %v", name, d.sum, d.cumul, d.monotone, cumulative[name])
			}
			if d.unit == "" {
				t.Errorf("%s has no unit", name)
			}
		}
	}
	// HTTP series are the service's: instance id is the service id, and they
	// carry the host and status code, latency also the quantile.
	for _, d := range byName["render.service.http.requests.total"] {
		if d.resource["service.instance.id"] != "srv-1" || len(d.points) != 2 {
			t.Errorf("http total = %+v", d)
		}
		for _, p := range d.points {
			if p.attrs["host"] != "api.example.com" || p.attrs["status_code"] == "" {
				t.Errorf("http point attrs = %v", p.attrs)
			}
		}
	}
	var quantiles []string
	for _, d := range byName["render.service.http.requests.latency"] {
		for _, p := range d.points {
			quantiles = append(quantiles, p.attrs["quantile"])
		}
	}
	slices.Sort(quantiles)
	if strings.Join(quantiles, ",") != "0.50,0.95,0.99" {
		t.Errorf("latency quantiles = %v", quantiles)
	}
	if got := byName["render.service.disk.capacity"][0].points[0].value; got != 2*(1<<30) {
		t.Errorf("disk capacity = %v, want 2 GiB", got)
	}
	if p := byName["render.service.cpu.time"][0].points[0]; p.start == 0 || p.time != uint64(time.Unix(1_800_000_000, 0).UnixNano()) {
		t.Errorf("cumulative point times = %+v", p)
	}
}

func TestExporterSendsNoHTTPOrDiskMetricsForAServiceWithoutThem(t *testing.T) {
	rec := &recorder{}
	w := webWorkload(false)
	w.App.Spec.Type = appv1alpha1.TypeBackgroundWorker
	w.Routers = nil
	e, srv := newExporter(rec, ProviderCustom, w)
	defer srv.Close()
	e.Tick(context.Background())
	for _, d := range decodeOTLP(t, rec.bodies[0]) {
		if strings.Contains(d.metric, ".http.") || strings.Contains(d.metric, ".disk.") {
			t.Errorf("a worker without a disk sent %s", d.metric)
		}
	}
}

func TestExporterSendsNothingForAWorkspaceWithoutServices(t *testing.T) {
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderCustom)
	defer srv.Close()
	e.Tick(context.Background())
	if len(rec.bodies) != 0 {
		t.Fatalf("a workspace with no streamable service pushed %d request(s)", len(rec.bodies))
	}
}

func TestAuthHeaderPerProvider(t *testing.T) {
	want := map[string]Header{
		ProviderCustom:      {"Authorization", "Bearer k"},
		ProviderGrafana:     {"Authorization", "Bearer k"},
		ProviderBetterStack: {"Authorization", "Bearer k"},
		ProviderHoneycomb:   {"x-honeycomb-team", "k"},
		ProviderNewRelic:    {"api-key", "k"},
		ProviderSigNoz:      {"signoz-ingestion-key", "k"},
		ProviderGroundcover: {"apikey", "k"},
		ProviderLogfire:     {"Authorization", "k"},
		ProviderDatadog:     {"DD-API-KEY", "k"},
	}
	if len(want) != len(providers) {
		t.Fatalf("a provider has no expected header: %d of %d", len(want), len(providers))
	}
	for p, h := range want {
		if got := AuthHeader(p, "k"); len(got) != 1 || got[0] != h {
			t.Errorf("%s: %v, want %v", p, got, h)
		}
	}
	if AuthHeader(ProviderCustom, "") != nil {
		t.Error("no token must send no header")
	}
}

func TestDeliveryURL(t *testing.T) {
	for _, c := range []struct{ provider, in, want string }{
		{ProviderCustom, "https://o.example.com", "https://o.example.com/v1/metrics"},
		{ProviderGrafana, "https://g.example.com/otlp/", "https://g.example.com/otlp/v1/metrics"},
		{ProviderCustom, "https://o.example.com/v1/metrics", "https://o.example.com/v1/metrics"},
		{ProviderDatadog, "https://api.datadoghq.com", "https://api.datadoghq.com/api/v2/series"},
	} {
		if got := DeliveryURL(c.provider, c.in); got != c.want {
			t.Errorf("%s %s = %s, want %s", c.provider, c.in, got, c.want)
		}
	}
}

func TestExporterDatadogUsesItsOwnFormatAndKey(t *testing.T) {
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderDatadog, webWorkload(true))
	defer srv.Close()
	e.Tick(context.Background())

	if len(rec.bodies) != 1 {
		t.Fatalf("want one delivery, got %d", len(rec.bodies))
	}
	if rec.paths[0] != "/api/v2/series" || rec.headers[0].Get("DD-API-KEY") != "s3cret" || rec.headers[0].Get("Authorization") != "" {
		t.Errorf("path %q, headers %v", rec.paths[0], rec.headers[0])
	}
	if rec.headers[0].Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", rec.headers[0].Get("Content-Type"))
	}
	var body struct {
		Series []struct {
			Metric string
			Type   int
			Tags   []string
			Points []struct {
				Timestamp int64
				Value     float64
			}
		}
	}
	if err := json.Unmarshal(rec.bodies[0], &body); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, s := range body.Series {
		names[s.Metric] = true
		if s.Type != 3 || len(s.Points) != 1 || s.Points[0].Timestamp != 1_800_000_000 {
			t.Errorf("series %s = %+v", s.Metric, s)
		}
		for _, tag := range []string{"service.name:api", "service.id:srv-1", "service.project:shop", "service.environment:prod"} {
			if !slices.Contains(s.Tags, tag) {
				t.Errorf("%s lacks tag %s: %v", s.Metric, tag, s.Tags)
			}
		}
		if s.Metric == "render.service.http.requests.total" && !slices.Contains(s.Tags, "host:api.example.com") {
			t.Errorf("http series lacks host tag: %v", s.Tags)
		}
	}
	for _, n := range []string{"render.service.cpu.time", "render.service.memory.rss", "render.service.http.requests.latency", "render.service.disk.usage"} {
		if !names[n] {
			t.Errorf("%s missing from Datadog's series", n)
		}
	}
}

func TestExporterRefusalNamesTheStatusAndLeaksNoToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	e, unused := newExporter(&recorder{}, ProviderCustom, webWorkload(false))
	unused.Close()
	e.HTTP = srv.Client()
	e.Metrics = NewExporterMetrics(nil)
	err := e.push(context.Background(), store.MetricsStreamSetting{WorkspaceID: "tea-a", Provider: ProviderCustom, URL: srv.URL, HasToken: true})
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("err = %v", err)
	}
}

// gatedTokens holds every read until release closes, then answers as
// fakeTokens does, or with err.
type gatedTokens struct {
	fakeTokens
	reached chan string
	release chan struct{}
	err     error
}

func (g gatedTokens) Get(ctx context.Context, path string) (map[string]string, error) {
	g.reached <- path
	<-g.release
	if g.err != nil {
		return nil, g.err
	}
	return g.fakeTokens.Get(ctx, path)
}

// TestExporterReadsTokensAtOnceAndKeepsTheLastGoodOnes: a slow OpenBao holds
// up no workspace behind another's read, and once its reads fail, each
// workspace read before is still delivered to under its own last good token.
func TestExporterReadsTokensAtOnceAndKeepsTheLastGoodOnes(t *testing.T) {
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderCustom, webWorkload(false))
	defer srv.Close()
	e.Settings = fakeSettings{rows: []store.MetricsStreamSetting{
		{WorkspaceID: "tea-a", Provider: ProviderCustom, URL: srv.URL, HasToken: true},
		{WorkspaceID: "tea-b", Provider: ProviderCustom, URL: srv.URL, HasToken: true},
	}}
	secrets := fakeTokens{SecretPath("tea-a"): "token-a", SecretPath("tea-b"): "token-b"}

	for _, c := range []struct {
		name string
		err  error
	}{{"slow", nil}, {"slow, then failing", errors.New("openbao is down")}} {
		tokens := gatedTokens{fakeTokens: secrets, reached: make(chan string, 2), release: make(chan struct{}), err: c.err}
		e.Tokens = tokens
		rec.headers = nil
		done := make(chan struct{})
		go func() {
			defer close(done)
			e.Tick(context.Background())
		}()
		for n := range 2 {
			select {
			case <-tokens.reached:
			case <-time.After(5 * time.Second):
				t.Errorf("%s: %d of 2 token reads started while none had returned", c.name, n)
			}
		}
		close(tokens.release)
		<-done

		var got []string
		for _, h := range rec.headers {
			got = append(got, h.Get("Authorization"))
		}
		slices.Sort(got)
		if want := []string{"Bearer token-a", "Bearer token-b"}; !slices.Equal(got, want) {
			t.Errorf("%s: delivered with %q, want %q", c.name, got, want)
		}
	}
}

// TestK8sWorkloadsStreamsServicesButNeverStaticSitesOrCronJobs: Render "does
// not emit metrics for static sites, cron jobs and one-off jobs".
func TestK8sWorkloadsStreamsServicesButNeverStaticSitesOrCronJobs(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := func(ws, name, typ string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ws, Labels: map[string]string{
				core.LabelTenant: ws, core.LabelAppID: "srv-" + name, core.LabelServiceName: "pub-" + name}},
			Spec: appv1alpha1.AppSpec{Type: typ},
		}
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		app("tea-a", "web", appv1alpha1.TypeWebService), app("tea-a", "pserv", appv1alpha1.TypePrivateService),
		app("tea-a", "worker", appv1alpha1.TypeBackgroundWorker), app("tea-a", "cron", appv1alpha1.TypeCronJob),
		app("tea-a", "site", appv1alpha1.TypeStaticSite), app("tea-a", "carrier", appv1alpha1.TypeBuildSource),
		app("tea-b", "other", appv1alpha1.TypeWebService),
	).Build()
	got, err := K8sWorkloads{Client: kube}.Workloads(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, w := range got {
		ids = append(ids, w.ID+"/"+w.Name)
	}
	slices.Sort(ids)
	if want := "srv-pserv/pub-pserv,srv-web/pub-web,srv-worker/pub-worker"; strings.Join(ids, ",") != want {
		t.Errorf("workloads = %v, want %s", ids, want)
	}
}

func float64frombits(u uint64) float64 { return math.Float64frombits(u) }

func TestMergeHTTPAddsCountsAndKeepsTheSlowestQuantile(t *testing.T) {
	a := []Attr{{"host", "h"}, {"status_code", "200"}}
	pts := []Point{{Attrs: a, Value: 3}, {Attrs: a, Value: 4}, {Attrs: []Attr{{"host", "h"}, {"status_code", "500"}}, Value: 1}}
	if got := mergeHTTP(append([]Point{}, pts...), true); len(got) != 2 || got[0].Value != 7 || got[1].Value != 1 {
		t.Errorf("counts = %+v", got)
	}
	if got := mergeHTTP(append([]Point{}, pts...), false); len(got) != 2 || got[0].Value != 4 {
		t.Errorf("quantiles = %+v", got)
	}
}

type fakeDatastores []Datastore

func (f fakeDatastores) Datastores(context.Context, string) ([]Datastore, error) { return f, nil }

// datastoreProm answers a datastore's reads by the series each names.
func datastoreProm(q string) []Sample {
	pod := map[string]string{"pod": "dpg-1-1"}
	switch {
	case strings.Contains(q, "cnpg_pg_database_size_bytes"):
		return []Sample{{Labels: map[string]string{"pod": "dpg-1-1", "datname": "app"}, Value: 4096}}
	case strings.Contains(q, "cnpg_pg_stat_database_conflicts"):
		return []Sample{{Labels: map[string]string{"pod": "dpg-1-r-0123456789-1", "datname": "app"}, Value: 3}}
	case strings.Contains(q, "cnpg_pg_replication_lag"):
		return []Sample{
			{Labels: map[string]string{"cnpg_io_cluster": "dpg-1-r-0123456789"}, Value: 1500},
			{Labels: map[string]string{"cnpg_io_cluster": "dpg-1-r-removed00000"}, Value: 9000},
		}
	case strings.Contains(q, "cnpg_pg_stat_replication_replay_lag_seconds"):
		return []Sample{{Labels: map[string]string{"cnpg_io_cluster": "dpg-1-r-0123456789"}, Value: 250}}
	case strings.Contains(q, "kubelet_volume_stats_used_bytes"):
		return []Sample{{Labels: map[string]string{}, Value: 512}}
	case strings.Contains(q, "redis_connected_clients"):
		return []Sample{{Labels: map[string]string{"pod": "red-1-0"}, Value: 4}}
	}
	return []Sample{{Labels: pod, Value: 7}}
}

func postgresFixture() Datastore {
	cluster, replica := "dpg-1-r-0123456789", "dpg-1-ro-reports"
	return Datastore{
		ID: "dpg-1", Name: "orders", Cluster: "dpg-1", ReplicaIDs: map[string]string{cluster: replica},
		Queries: metrics.StreamPostgresQueries(metrics.PostgresStream{Namespace: "tea-a", Cluster: "dpg-1",
			ReplicaClusters: []string{cluster}, ConnectionLimit: 100, DiskBytes: 1 << 30}),
		Replicas: []Datastore{{ID: replica, Name: "orders-reports", Cluster: cluster,
			Queries: metrics.StreamPostgresQueries(metrics.PostgresStream{Namespace: "tea-a", Cluster: cluster, Replica: true, ConnectionLimit: 100, DiskBytes: 1 << 30})}},
	}
}

func pushDatastores(t *testing.T, stores ...Datastore) map[string][]decoded {
	t.Helper()
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderCustom)
	defer srv.Close()
	e.Datastores = fakeDatastores(stores)
	e.Query = func(_ context.Context, q string) ([]Sample, error) { return datastoreProm(q), nil }
	e.Tick(context.Background())
	if len(rec.bodies) != 1 {
		t.Fatalf("want one delivery, got %d", len(rec.bodies))
	}
	byName := map[string][]decoded{}
	for _, d := range decodeOTLP(t, rec.bodies[0]) {
		byName[d.metric] = append(byName[d.metric], d)
	}
	return byName
}

func TestExporterSendsAPostgresAndItsReplicaUnderTheirOwnIDs(t *testing.T) {
	byName := pushDatastores(t, postgresFixture())

	var size []decoded
	for _, d := range byName["render.postgres.database.size"] {
		if d.resource["service.id"] == "dpg-1" {
			size = append(size, d)
		}
	}
	if len(size) != 1 || size[0].resource["service.id"] != "dpg-1" || size[0].resource["service.name"] != "orders" ||
		size[0].resource["service.instance.id"] != "dpg-1-1" {
		t.Fatalf("database size = %+v", size)
	}
	if p := size[0].points[0]; p.attrs["database_name"] != "app" || p.value != 4096 || size[0].unit != "By" {
		t.Errorf("database size point = %+v unit %s", p, size[0].unit)
	}
	// recovery.conflicts is the replica's, under the replica's id.
	conflicts := byName["render.postgres.recovery.conflicts"]
	if len(conflicts) != 1 || conflicts[0].resource["service.id"] != "dpg-1-ro-reports" || !conflicts[0].cumul {
		t.Errorf("recovery conflicts = %+v", conflicts)
	}
	// Lag is milliseconds from the primary, one point per live replica; a
	// replica that is gone is dropped, not sent under its cluster name.
	for name, want := range map[string]float64{"render.postgres.replication.lag": 1500, "render.postgres.replication.apply.lag": 250} {
		lag := byName[name]
		if len(lag) != 1 || lag[0].resource["service.id"] != "dpg-1" || len(lag[0].points) != 1 {
			t.Fatalf("%s = %+v", name, lag)
		}
		if p := lag[0].points[0]; p.attrs["replication_host"] != "dpg-1-ro-reports" || p.value != want || lag[0].unit != "ms" {
			t.Errorf("%s point = %+v unit %s", name, p, lag[0].unit)
		}
	}
	// The limit and the disk's capacity and usage are the service's, not an instance's.
	for name, want := range map[string]float64{"render.postgres.connection.limit": 100, "render.service.disk.capacity": 1 << 30, "render.service.disk.usage": 512} {
		var primary *decoded
		for i, d := range byName[name] {
			if d.resource["service.id"] == "dpg-1" {
				primary = &byName[name][i]
			}
		}
		if primary == nil || primary.resource["service.instance.id"] != "dpg-1" || primary.points[0].value != want {
			t.Errorf("%s = %+v, want %v under the service id", name, primary, want)
		}
	}
	for _, name := range []string{"render.postgres.connection.pool.client.active", "render.postgres.slow.lock.count"} {
		if len(byName[name]) != 0 {
			t.Errorf("%s must not be sent without a pooler or a Loki source", name)
		}
	}
}

// TestExporterGroupsDatastoresByProjectAndEnvironment pins service.project and
// service.environment on a Postgres, its read replica (which takes the
// Postgres's) and a Key Value, and their absence on an unplaced datastore.
func TestExporterGroupsDatastoresByProjectAndEnvironment(t *testing.T) {
	pg := postgresFixture()
	pg.ProjectID, pg.EnvironmentID = "prj-1", "env-1"
	kv := Datastore{ID: "red-1", Name: "cache", ProjectID: "prj-1", EnvironmentID: "env-1", Queries: metrics.StreamKeyValueQueries(
		metrics.KeyValueStream{Namespace: "tea-a", Name: "red-1", ConnectionLimit: 50})}
	byName := pushDatastores(t, pg, kv)
	seen := map[string]bool{}
	for _, ds := range byName {
		for _, d := range ds {
			seen[d.resource["service.id"]] = true
			if d.resource["service.project"] != "shop" || d.resource["service.environment"] != "prod" {
				t.Fatalf("%s resource = %v, want project shop and environment prod", d.resource["service.id"], d.resource)
			}
		}
	}
	for _, id := range []string{"dpg-1", "dpg-1-ro-reports", "red-1"} {
		if !seen[id] {
			t.Errorf("no resource for %s", id)
		}
	}
	unplaced := pushDatastores(t, postgresFixture())
	for _, d := range unplaced["render.postgres.database.size"] {
		if _, ok := d.resource["service.project"]; ok {
			t.Errorf("an unplaced Postgres carries a project: %v", d.resource)
		}
	}
}

func TestExporterSendsAKeyValueUnderItsRedID(t *testing.T) {
	kv := Datastore{ID: "red-1", Name: "cache", Queries: metrics.StreamKeyValueQueries(
		metrics.KeyValueStream{Namespace: "tea-a", Name: "red-1", ConnectionLimit: 50})}
	byName := pushDatastores(t, kv)
	conns, limit := byName["render.keyvalue.connections"], byName["render.keyvalue.connection.limit"]
	if len(conns) != 1 || conns[0].resource["service.id"] != "red-1" || conns[0].resource["service.instance.id"] != "red-1-0" || conns[0].points[0].value != 4 {
		t.Errorf("connections = %+v", conns)
	}
	if len(limit) != 1 || limit[0].points[0].value != 50 {
		t.Errorf("connection limit = %+v", limit)
	}
	if len(byName["render.service.disk.capacity"]) != 0 || len(byName["render.service.disk.read.bytes"]) != 1 {
		t.Error("an in-memory Key Value sends disk I/O and no capacity")
	}
}

func TestK8sDatastoresListsPostgresReplicasAndKeyValuesOfTheWorkspaceOnly(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	db := func(ws, id string) *appv1alpha1.Database {
		return &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws, core.LabelProject: "prj-1", core.LabelEnvironment: "env-1"}},
			Spec: appv1alpha1.DatabaseSpec{Name: "orders", Plan: "basic-256mb", Pooler: true, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reports"}}}}
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		db("tea-a", "dpg-1"), db("tea-b", "dpg-2"),
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-1", Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a", core.LabelProject: "prj-1", core.LabelEnvironment: "env-1"}},
			Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"}},
	).Build()
	got, err := K8sWorkloads{Client: kube}.Datastores(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "dpg-1" || got[0].Name != "orders" || got[1].ID != "red-1" || got[1].Name != "cache" {
		t.Fatalf("datastores = %+v", got)
	}
	if got[0].ProjectID != "prj-1" || got[0].EnvironmentID != "env-1" || got[1].ProjectID != "prj-1" || got[1].EnvironmentID != "env-1" {
		t.Errorf("placement labels = %q/%q and %q/%q", got[0].ProjectID, got[0].EnvironmentID, got[1].ProjectID, got[1].EnvironmentID)
	}
	if len(got[0].Replicas) != 1 || got[0].Replicas[0].ID != "dpg-1-ro-reports" || got[0].Replicas[0].Name != "orders-reports" {
		t.Errorf("replicas = %+v", got[0].Replicas)
	}
	if id := got[0].ReplicaIDs[appv1alpha1.ReadReplicaClusterName("dpg-1", "reports")]; id != "dpg-1-ro-reports" {
		t.Errorf("replica ids = %v", got[0].ReplicaIDs)
	}
	for resource, pooler := range map[string]string{"primary": "dpg-1-pooler", "replica": "dpg-1-rp-reports"} {
		queries := got[0].Queries
		if resource == "replica" {
			queries = got[0].Replicas[0].Queries
		}
		found := false
		for _, q := range queries {
			if q.Name == "render.postgres.connection.pool.client.active" {
				found = strings.Contains(q.Query, `pooler="`+pooler+`"`)
			}
		}
		if !found {
			t.Errorf("%s does not read pooler %s", resource, pooler)
		}
	}
}

// TestPostgresDatastoreKeepsARenamedReplicaUnderItsKey (w6/m1160): a replica
// renamed from "reports" keeps it as its key, so its stream keeps the id, the
// CNPG cluster and the PgBouncer it had; only its display name follows.
func TestPostgresDatastoreKeepsARenamedReplicaUnderItsKey(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-1", Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Name: "orders", Plan: "basic-256mb", Pooler: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "Reports EU", Key: "reports"}}}}
	got := postgresDatastore(db)
	cluster := appv1alpha1.ReadReplicaClusterName("dpg-1", "reports")
	if len(got.Replicas) != 1 || got.Replicas[0].ID != "dpg-1-ro-reports" || got.Replicas[0].Cluster != cluster {
		t.Fatalf("renamed replica = %+v, want id dpg-1-ro-reports on cluster %s", got.Replicas, cluster)
	}
	if got.ReplicaIDs[cluster] != "dpg-1-ro-reports" {
		t.Errorf("replica ids = %v, want the key's cluster", got.ReplicaIDs)
	}
	pooled := false
	for _, q := range got.Replicas[0].Queries {
		if q.Name == "render.postgres.connection.pool.client.active" {
			pooled = strings.Contains(q.Query, `pooler="dpg-1-rp-reports"`)
		}
	}
	if !pooled {
		t.Error("the renamed replica does not read its key's PgBouncer")
	}
}

// TestExporterSendsSlowLocksCountedFromLoki pins both slow-lock series: each
// window's waits add to a running total since the exporter's start, per
// instance, a Postgres without a wait reads zero, and a failed Loki read adds
// nothing and loses nothing.
func TestExporterSendsSlowLocksCountedFromLoki(t *testing.T) {
	clock := time.Unix(1_800_000_000, 0)
	var reqs []metrics.LockWaitsRequest
	fail := false
	src := func(_ context.Context, req metrics.LockWaitsRequest) ([]metrics.MetricSeries, error) {
		reqs = append(reqs, req)
		if fail {
			return nil, errors.New("loki down")
		}
		if req.Database != "dpg-1" {
			return nil, nil
		}
		v := 2.0
		if req.Metric == metrics.MetricLockDelayedSeconds {
			v = 3.5
		}
		// Two buckets of one window: the exporter adds them up.
		return []metrics.MetricSeries{{Labels: map[string]string{"instance": "dpg-1-1"},
			Points: []metrics.MetricPoint{{Value: v / 2}, {Value: v / 2}}}}, nil
	}
	rec := &recorder{}
	e, srv := newExporter(rec, ProviderCustom)
	defer srv.Close()
	e.Datastores = fakeDatastores([]Datastore{postgresFixture()})
	e.Query = func(_ context.Context, q string) ([]Sample, error) { return datastoreProm(q), nil }
	e.LockWaits = src
	e.Now = func() time.Time { return clock }
	e.startedAt = clock
	tick := func() map[string][]decoded {
		rec.bodies = nil
		e.Tick(context.Background())
		if len(rec.bodies) != 1 {
			t.Fatalf("want one delivery, got %d", len(rec.bodies))
		}
		byName := map[string][]decoded{}
		for _, d := range decodeOTLP(t, rec.bodies[0]) {
			byName[d.metric] = append(byName[d.metric], d)
		}
		return byName
	}
	value := func(byName map[string][]decoded, name, instance string) (float64, bool) {
		for _, d := range byName[name] {
			if d.resource["service.instance.id"] == instance {
				return d.points[0].value, d.cumul
			}
		}
		return -1, false
	}

	clock = clock.Add(2 * time.Minute)
	got := tick()
	if n, cum := value(got, "render.postgres.slow.lock.count", "dpg-1-1"); n != 2 || !cum {
		t.Errorf("slow.lock.count = %v cumulative %v, want 2", n, cum)
	}
	if s, _ := value(got, "render.postgres.slow.lock.time", "dpg-1-1"); s != 3.5 {
		t.Errorf("slow.lock.time = %v, want 3.5", s)
	}
	if got["render.postgres.slow.lock.count"][0].unit != "{lock}" || got["render.postgres.slow.lock.time"][0].unit != "s" {
		t.Errorf("units = %q, %q", got["render.postgres.slow.lock.count"][0].unit, got["render.postgres.slow.lock.time"][0].unit)
	}
	// The replica's cluster has no waits: zero, under the replica's own id.
	if n, _ := value(got, "render.postgres.slow.lock.count", "dpg-1-r-0123456789-1"); n != 0 {
		t.Errorf("replica slow.lock.count = %v, want 0", n)
	}
	// The service's own disk and limit series carry no slow locks.
	if n, _ := value(got, "render.postgres.slow.lock.count", "dpg-1"); n != -1 {
		t.Errorf("slow.lock.count sent for the service itself: %v", n)
	}
	first := reqs[0]
	if first.Namespace != "tea-a" || first.Database != "dpg-1" || !first.Start.After(e.startedAt) || first.End != clock.Add(-lockWaitLag) {
		t.Errorf("first window = %+v", first)
	}

	// A failed read sends no slow-lock series and does not advance the window.
	fail, clock = true, clock.Add(time.Minute)
	if _, ok := value(tick(), "render.postgres.slow.lock.count", "dpg-1-1"); ok {
		t.Error("slow locks sent while Loki was down")
	}
	// The next read covers the failed window as well, and adds to the total.
	fail, clock = false, clock.Add(time.Minute)
	reqs = nil
	got = tick()
	if n, _ := value(got, "render.postgres.slow.lock.count", "dpg-1-1"); n != 4 {
		t.Errorf("slow.lock.count = %v, want 4 after a second window", n)
	}
	if s, _ := value(got, "render.postgres.slow.lock.time", "dpg-1-1"); s != 7 {
		t.Errorf("slow.lock.time = %v, want 7", s)
	}
	if want := first.End.Add(time.Nanosecond); !reqs[0].Start.Equal(want) {
		t.Errorf("second window starts %v, want %v (just after the first)", reqs[0].Start, want)
	}
}
