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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/types/podmetrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const webInst = "web-1"

const (
	managedAppID         = "srv-c185th5c2rvvnhbfiltg"
	managedAppName       = "tea-d98210cbbpdc73dcrkvg-bex"
	managedAppPublicName = "bex"
	managedAppPod        = managedAppName + "-6d5896f9c9-abcde"
)

func testScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return scheme
}

func fixedClock() time.Time { return time.Unix(1_000_000, 0).UTC() }

func sampleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
}

// distinctApps is n services named web-00, web-01, …: a read of more
// resources than a cap takes, each found and counted once (w6/418).
func distinctApps(n int) ([]string, []client.Object) {
	names := make([]string, n)
	objs := make([]client.Object, n)
	for i := range names {
		names[i] = fmt.Sprintf("web-%02d", i)
		objs[i] = sampleApp(names[i])
	}
	return names, objs
}

func podFor(app, name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", Labels: map[string]string{core.PodLabelApp: app},
	}}
}

func ingressFor(app, backend string, hosts ...string) *networkingv1.Ingress {
	class := "traefik"
	pathType := networkingv1.PathTypePrefix
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: app, Namespace: "default"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &class},
	}
	for _, host := range hosts {
		ingress.Spec.Rules = append(ingress.Spec.Rules, networkingv1.IngressRule{
			Host: host,
			IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{
					Path:     "/",
					PathType: &pathType,
					Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
						Name: backend,
					}},
				}},
			}},
		})
	}
	return ingress
}

// podWithLimitsFor is podFor(app, name) plus a 1-core / 1Gi limit, so
// percentage-mode metrics have a denominator.
func podWithLimitsFor(app, name string) *corev1.Pod {
	p := podFor(app, name)
	p.Spec.Containers = []corev1.Container{{
		Name: core.AppContainer,
		Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("1"),
			corev1.ResourceMemory: resource.MustParse("1Gi"),
		}},
	}}
	return p
}

func podWithLimits(name string) *corev1.Pod {
	return podWithLimitsFor("web", name)
}

func staticResourceMetrics(usage map[string]PodResourceUsage) ResourceMetricsSource {
	return func(_ context.Context, _, _ string) ([]PodResourceUsage, error) {
		out := make([]PodResourceUsage, 0, len(usage))
		for pod, u := range usage {
			u.Pod = pod
			out = append(out, u)
		}
		return out, nil
	}
}

func newService(rm ResourceMetricsSource, req RequestMetricsSource, objs ...client.Object) *Service {
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(objs...).Build()
	return &Service{
		Base:            &core.Base{Client: cl, Namespace: "default", Clock: fixedClock},
		ResourceMetrics: rm,
		RequestMetrics:  req,
	}
}

type managedMetricsCalls struct {
	ranged  []ResourceMetricsRangeRequest
	request []RequestMetricsRequest
	filters []string
}

// newManagedMetricsService reproduces the production identity shape: the
// public service name, stable srv- id, and Kubernetes App name are all
// different. Every backend source rejects the public id so a test can only pass
// when the service resolves operational selectors through the authorized App.
func newManagedMetricsService(t *testing.T) (*Service, *managedMetricsCalls) {
	t.Helper()
	app := sampleApp(managedAppName)
	app.Labels = map[string]string{
		core.LabelAppID:       managedAppID,
		core.LabelServiceName: managedAppPublicName,
	}
	app.Spec.Host = managedAppPublicName + ".onbex.co"

	calls := &managedMetricsCalls{}
	svc := newService(nil, nil,
		app,
		podWithLimitsFor(managedAppName, managedAppPod),
		ingressFor(managedAppName, managedAppName, app.Spec.Host),
	)
	svc.ResourceMetricsRange = func(_ context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		calls.ranged = append(calls.ranged, req)
		if req.App != managedAppName {
			return nil, fmt.Errorf("resource selector app = %q, want %q", req.App, managedAppName)
		}
		labels := map[string]string{"resource": managedAppName}
		value := float64(1)
		if req.Metric != MetricInstanceCount {
			labels["instance"] = managedAppPod
		}
		switch req.Metric {
		case MetricCPU:
			value = 0.5
		case MetricMemory:
			value = 512 << 20
		}
		return []MetricSeries{{
			Labels: labels,
			Points: []MetricPoint{{Timestamp: fixedClock().Format(time.RFC3339), Value: value}},
		}}, nil
	}
	svc.RequestMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		calls.request = append(calls.request, req)
		if req.App != managedAppName {
			return nil, fmt.Errorf("request selector app = %q, want %q", req.App, managedAppName)
		}
		if req.AppID != managedAppID {
			return nil, fmt.Errorf("request app id = %q, want %q", req.AppID, managedAppID)
		}
		return []MetricSeries{{
			Points: []MetricPoint{{Timestamp: fixedClock().Format(time.RFC3339), Value: 7}},
		}}, nil
	}
	svc.MetricsFilterValuesSource = func(_ context.Context, req MetricsFilterValuesRequest) ([]string, error) {
		app, label := req.App, req.Label
		calls.filters = append(calls.filters, app)
		if app != managedAppName {
			return nil, fmt.Errorf("filter selector app = %q, want %q", app, managedAppName)
		}
		if label != "code" {
			return nil, fmt.Errorf("filter label = %q, want code", label)
		}
		return []string{"200", "500"}, nil
	}
	return svc, calls
}

// --- Verb logic ---

func TestResourceMetricsAbsoluteAndPercentage(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
		"web-2": {CPUCores: 0.25, MemoryBytes: 256 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst), podWithLimits("web-2"))

	abs, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU})
	wantWeb1 := ids.ServiceInstanceID("web", webInst)
	if err != nil || len(abs) != 2 || abs[0].Unit != unitCores {
		t.Fatalf("cpu: %v %+v", err, abs)
	}
	byInst := map[string]float64{}
	for _, ser := range abs {
		byInst[ser.Labels["instance"]] = ser.Points[0].Value
	}
	if byInst[wantWeb1] != 0.5 {
		t.Errorf("web-1 cpu should be 0.5, got %v in %+v", byInst[wantWeb1], abs)
	}
	pct, _ := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Percentage: true})
	pctBy := map[string]MetricSeries{}
	for _, ser := range pct {
		pctBy[ser.Labels["instance"]] = ser
	}
	if ser := pctBy[wantWeb1]; ser.Unit != unitPercentage || ser.Points[0].Value != 50 {
		t.Errorf("cpu%% should be 50, got %+v", ser)
	}
	mem, _ := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricMemory, Percentage: true})
	memBy := map[string]float64{}
	for _, ser := range mem {
		memBy[ser.Labels["instance"]] = ser.Points[0].Value
	}
	if memBy[wantWeb1] != 50 {
		t.Errorf("mem%% should be 50, got %v", memBy[wantWeb1])
	}
}

func TestLimitAndInstanceCountNeedNoResourceSource(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), podWithLimits(webInst), podWithLimits("web-2"))

	cpuLim, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPULimit})
	if err != nil || len(cpuLim) != 2 || cpuLim[0].Points[0].Value != 1 {
		t.Fatalf("cpu_limit: %v %+v", err, cpuLim)
	}
	memLim, _ := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricMemoryLimit})
	if memLim[0].Unit != unitBytes || memLim[0].Points[0].Value != float64(1<<30) {
		t.Errorf("memory_limit should be 1Gi bytes, got %+v", memLim[0])
	}
	// aggregateAllMethod MAX collapses the instances to one series.
	agg, _ := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPULimit, ReplicaAggregate: replicaAggregateMax})
	if len(agg) != 1 || agg[0].Points[0].Value != 1 {
		t.Fatalf("aggregateMax => one series value 1, got %+v", agg)
	}
	if _, has := agg[0].Labels["instance"]; has {
		t.Errorf("aggregated series should drop instance label: %+v", agg[0].Labels)
	}
	ic, _ := newService(nil, nil, sampleApp("web"), podFor("web", webInst), podFor("web", "web-2")).
		Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricInstanceCount})
	if len(ic) != 1 || ic[0].Unit != unitCount || ic[0].Points[0].Value != 2 {
		t.Fatalf("instance_count should be 2: %+v", ic)
	}
}

func TestResourceLimitOmitsPodsWithNoLimit(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
	series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPULimit})
	if err != nil || len(series) != 0 {
		t.Errorf("pod with no limit should be omitted: %v %+v", err, series)
	}
}

func TestMetricsErrors(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"))
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU}); err != core.ErrMetricsUnavailable {
		t.Errorf("cpu without source => ErrMetricsUnavailable, got %v", err)
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests}); err != core.ErrMetricsUnavailable {
		t.Errorf("http_requests without source => ErrMetricsUnavailable, got %v", err)
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "nope", Metric: MetricInstanceCount}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown app => ErrNotFound, got %v", err)
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: "bogus"}); err == nil {
		t.Error("unknown metric should error")
	}
}

func TestRequestMetricResolvesQueryAndUnits(t *testing.T) {
	var got RequestMetricsRequest
	req := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{{Points: []MetricPoint{{Value: 42}}}}, nil
	}
	svc := newService(nil, req, sampleApp("web"))
	series, err := svc.Metrics(context.Background(), MetricQuery{
		App: "web", Metric: MetricHTTPRequests, StatusCodes: []string{"2xx"}, GroupBy: "status", Resolution: 30 * time.Second,
	})
	if err != nil || series[0].Unit != unitCount || series[0].Points[0].Value != 42 {
		t.Fatalf("request metric: %v %+v", err, series)
	}
	if !slices.Equal(got.StatusCodes, []string{"2xx"}) || got.GroupBy != "status" || got.Resolution != 30*time.Second {
		t.Errorf("source got wrong request: %+v", got)
	}
	// latency defaults the quantile to p95.
	_, _ = svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency})
	if got.Quantile != defaultQuantile {
		t.Errorf("latency should default quantile to p95, got %v", got.Quantile)
	}
}

func TestManagedServiceIDUsesResolvedAppNameForEveryMetricsLookup(t *testing.T) {
	svc, calls := newManagedMetricsService(t)
	ctx := context.Background()

	resourceCases := []struct {
		metric     string
		percentage bool
		wantValue  float64
	}{
		{metric: MetricCPU, percentage: true, wantValue: 50},
		{metric: MetricMemory, wantValue: 512 << 20},
		{metric: MetricCPULimit, wantValue: 1},
		{metric: MetricMemoryLimit, wantValue: 1 << 30},
		{metric: MetricInstanceCount, wantValue: 1},
	}
	for _, tc := range resourceCases {
		t.Run(tc.metric, func(t *testing.T) {
			series, err := svc.Metrics(ctx, MetricQuery{
				App: managedAppID, Metric: tc.metric, Percentage: tc.percentage,
			})
			if err != nil || len(series) != 1 {
				t.Fatalf("Metrics: err=%v series=%+v", err, series)
			}
			if got := series[0].Labels["resource"]; got != managedAppID {
				t.Errorf("response resource = %q, want public id %q", got, managedAppID)
			}
			if got := series[0].Points[0].Value; got != tc.wantValue {
				t.Errorf("value = %v, want %v", got, tc.wantValue)
			}
		})
	}

	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth} {
		t.Run(metric, func(t *testing.T) {
			series, err := svc.Metrics(ctx, MetricQuery{App: managedAppID, Metric: metric})
			if err != nil || len(series) != 1 || series[0].Points[0].Value != 7 {
				t.Fatalf("Metrics: err=%v series=%+v", err, series)
			}
			if got := series[0].Labels["resource"]; got != managedAppID {
				t.Errorf("response resource = %q, want public id %q", got, managedAppID)
			}
		})
	}

	if len(calls.ranged) != 3 {
		t.Fatalf("ranged source calls = %d, want CPU, memory, and instance count", len(calls.ranged))
	}
	for _, req := range calls.ranged {
		if req.App != managedAppName {
			t.Errorf("ranged source app = %q, want %q", req.App, managedAppName)
		}
	}
	if len(calls.request) != 3 {
		t.Fatalf("request source calls = %d, want request count, latency, and bandwidth", len(calls.request))
	}
	for _, req := range calls.request {
		if req.App != managedAppName || req.AppID != managedAppID {
			t.Errorf("request source identity = app %q id %q", req.App, req.AppID)
		}
		// One public host: its router plus the web entrypoint split (w1/069).
		if req.Metric == MetricBandwidth && len(req.Routers) != 2 {
			t.Errorf("bandwidth routers = %v, want the resolved App ingress router", req.Routers)
		}
	}

	filters, err := svc.MetricsFilters(ctx, MetricsFiltersQuery{
		App: managedAppID, OutputFilters: []string{filterFieldResource, "INSTANCE", "STATUS_CODE"},
	})
	if err != nil {
		t.Fatalf("MetricsFilters: %v", err)
	}
	if len(filters) != 3 || len(filters[0].Values) != 1 || filters[0].Values[0] != managedAppID {
		t.Fatalf("resource filter should retain public id: %+v", filters)
	}
	if len(filters[1].Values) != 1 || filters[1].Values[0] != ids.ServiceInstanceID(managedAppID, managedAppPod) {
		t.Errorf("instance filter should come from resolved App pods: %+v", filters[1])
	}
	if len(filters[2].Values) != 2 || filters[2].Values[1] != "500" {
		t.Errorf("status filter should come from resolved Prometheus selector: %+v", filters[2])
	}
	if len(calls.filters) != 1 || calls.filters[0] != managedAppName {
		t.Errorf("filter source apps = %v, want [%s]", calls.filters, managedAppName)
	}
}

// w8/380: bex accepts a service's name where Render's resource takes only its
// srv- id. Each series' resource label and instance id echoed that name, so
// an instance id read under one form matched nothing under the other; every
// form now answers the service's own id.
func TestMetricsByNameAnswerTheServiceID(t *testing.T) {
	svc, _ := newManagedMetricsService(t)
	ctx := context.Background()
	wantInstance := ids.ServiceInstanceID(managedAppID, managedAppPod)
	series, err := svc.Metrics(ctx, MetricQuery{App: managedAppName, Metric: MetricCPU, Instances: []string{wantInstance}})
	if err != nil || len(series) != 1 {
		t.Fatalf("Metrics by name: err=%v series=%+v", err, series)
	}
	if got := series[0].Labels["resource"]; got != managedAppID {
		t.Errorf("resource = %q, want %q", got, managedAppID)
	}
	if got := series[0].Labels["instance"]; got != wantInstance {
		t.Errorf("instance = %q, want %q", got, wantInstance)
	}
	filters, err := svc.MetricsFilters(ctx, MetricsFiltersQuery{
		App: managedAppName, OutputFilters: []string{filterFieldResource, filterFieldInstance},
	})
	if err != nil || len(filters) != 2 {
		t.Fatalf("MetricsFilters by name: err=%v filters=%+v", err, filters)
	}
	if !slices.Equal(filters[0].Values, []string{managedAppID}) || !slices.Equal(filters[1].Values, []string{wantInstance}) {
		t.Errorf("filters by name = %+v, want resource %s and instance %s", filters, managedAppID, wantInstance)
	}
}

func TestManagedServiceIDMetricsAcrossRESTGraphQLAndMCP(t *testing.T) {
	svc, _ := newManagedMetricsService(t)

	var rest []renderMetricSeries
	rec := serveREST(svc, "/v1/metrics/cpu?resource="+managedAppID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST status = %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || len(rest) != 1 {
		t.Fatalf("REST decode: err=%v series=%+v", err, rest)
	}
	var restResource string
	for _, label := range rest[0].Labels {
		if label.Field == "resource" {
			restResource = label.Value
		}
	}
	if restResource != managedAppID {
		t.Errorf("REST resource label = %q, want %q", restResource, managedAppID)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("GraphQL schema: %v", err)
	}
	gql := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(),
		RequestString: fmt.Sprintf(`{ metrics(query: {filters: [{field: "RESOURCE", values: [%q]}], name: "CPU"}) { series { unit labels { field value } values { value } } } }`, managedAppID),
	})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	gqlSeries := gql.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)
	if len(gqlSeries) != 1 || gqlSeries[0].(map[string]any)["unit"] != unitCores {
		t.Fatalf("GraphQL series = %+v", gqlSeries)
	}
	var gqlResource string
	for _, label := range gqlSeries[0].(map[string]any)["labels"].([]any) {
		fields := label.(map[string]any)
		if fields["field"] == "RESOURCE" {
			gqlResource, _ = fields["value"].(string)
		}
	}
	if gqlResource != managedAppID {
		t.Errorf("GraphQL resource label = %q, want %q", gqlResource, managedAppID)
	}

	ctx := context.Background()
	clientSession := mcpSession(t, svc)
	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resource": []string{managedAppID}, "metricTypes": []string{MetricCPU},
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("MCP get_metrics: err=%v result=%+v", err, result)
	}
	mcpSeries := decodeGetMetrics(t, result).series()
	if len(mcpSeries) != 1 {
		t.Fatalf("MCP series = %+v, want one", mcpSeries)
	}
	if got := mcpSeries[0].label("resource"); got != managedAppID {
		t.Errorf("MCP resource label = %q, want %q", got, managedAppID)
	}
}

func TestLegacyLabelLessAppNameMetricsCompatibility(t *testing.T) {
	const (
		appName = "legacy"
		podName = "legacy-6d5896f9c9-abcde"
	)
	var resourceApp string
	resourceSource := func(_ context.Context, _, app string) ([]PodResourceUsage, error) {
		resourceApp = app
		return []PodResourceUsage{{Pod: podName, CPUCores: 0.25}}, nil
	}
	var request RequestMetricsRequest
	requestSource := func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		request = req
		return []MetricSeries{{Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc := newService(resourceSource, requestSource,
		sampleApp(appName), // no id or public-name labels: legacy hand-applied CR
		podFor(appName, podName),
	)

	cpu, err := svc.Metrics(context.Background(), MetricQuery{App: appName, Metric: MetricCPU})
	if err != nil || len(cpu) != 1 || cpu[0].Points[0].Value != 0.25 {
		t.Fatalf("legacy CPU metrics: err=%v series=%+v", err, cpu)
	}
	if resourceApp != appName || cpu[0].Labels["resource"] != appName {
		t.Errorf("legacy resource identity: selector=%q labels=%+v", resourceApp, cpu[0].Labels)
	}

	httpSeries, err := svc.Metrics(context.Background(), MetricQuery{App: appName, Metric: MetricHTTPRequests})
	if err != nil || len(httpSeries) != 1 || httpSeries[0].Points[0].Value != 3 {
		t.Fatalf("legacy HTTP metrics: err=%v series=%+v", err, httpSeries)
	}
	if request.App != appName || request.AppID != appName || httpSeries[0].Labels["resource"] != appName {
		t.Errorf("legacy request identity: request=%+v labels=%+v", request, httpSeries[0].Labels)
	}
}

// TestHostPathFiltersRouteToLogStore: a host/path filter on a request metric is
// served from the request-log store (Loki), never from Prometheus (which has no
// host/path axis) — with the Loki source unwired it is an explicit store-
// unavailable, and on a metric that has no per-request host/path axis it is a
// named ErrBadRequest. It never silently returns whole-service Prometheus numbers
// dressed up as host/path-scoped (w5/m58, retiring the w3/m12 blanket refusal).
//
// Since w4/m119 Loki also serves the UNFILTERED http_requests read, for
// exactness rather than for the host/path axis — so the invariant this test
// pins is no longer "Loki only with a filter" but the routing table in
// TestUnfilteredRequestCountsComeFromTheAccessLog below (which, since w4/605,
// sends unfiltered http_latency there too). What stays true here: bandwidth
// never reaches the access log.
func TestHostPathFiltersRouteToLogStore(t *testing.T) {
	var promCalled, lokiCalled bool
	prom := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		promCalled = true
		return []MetricSeries{{Points: []MetricPoint{{Value: 1}}}}, nil
	}
	loki := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		lokiCalled = true
		if len(r.Hosts) == 0 && len(r.Paths) == 0 && r.Metric != MetricHTTPRequests && r.Metric != MetricHTTPLatency {
			t.Errorf("loki source reached without a host/path filter on %s: %+v", r.Metric, r)
		}
		return []MetricSeries{{Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5},
	}), prom, sampleApp("web"), podWithLimits(webInst))
	svc.RequestLogMetrics = loki

	// http_requests/http_latency + host/path => served from Loki, Prometheus untouched.
	for _, q := range []MetricQuery{
		{App: "web", Metric: MetricHTTPRequests, Hosts: []string{"web.example.com"}},
		{App: "web", Metric: MetricHTTPLatency, Paths: []string{"/api"}},
	} {
		series, err := svc.Metrics(context.Background(), q)
		if err != nil {
			t.Errorf("%s host=%q path=%q: want Loki series, got %v", q.Metric, q.Hosts, q.Paths, err)
		} else if len(series) != 1 || series[0].Points[0].Value != 3 {
			t.Errorf("%s: want the Loki source's series, got %+v", q.Metric, series)
		}
	}
	if promCalled {
		t.Error("a host/path-filtered read must not reach the Prometheus source")
	}
	if !lokiCalled {
		t.Error("a host/path-filtered read must reach the Loki source")
	}

	// A metric with no per-request host/path axis is rejected before any store.
	for _, q := range []MetricQuery{
		{App: "web", Metric: MetricBandwidth, Hosts: []string{"web.example.com"}, Paths: []string{"/api"}},
		{App: "web", Metric: MetricCPU, Paths: []string{"/api"}},
	} {
		if _, err := svc.Metrics(context.Background(), q); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s with host/path: want ErrBadRequest, got %v", q.Metric, err)
		}
	}

	// Loki unwired => host/path filter is an explicit store-unavailable, never a
	// silent Prometheus fall-through.
	noLoki := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
	if _, err := noLoki.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests, Hosts: []string{"web.example.com"}}); !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Errorf("host filter with no Loki source: want ErrLogStoreUnavailable, got %v", err)
	}

	// The same queries without host/path still answer, both from the access
	// log (w4/m119, w4/605).
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests, StatusCodes: []string{"5xx"}}); err != nil {
		t.Errorf("unfiltered http_requests should succeed, got %v", err)
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency}); err != nil {
		t.Errorf("unfiltered http_latency should succeed, got %v", err)
	}
	called := false
	svc.RequestMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		called = true
		return nil, nil
	}
	svc.RequestLogMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		called = true
		return nil, nil
	}
	for _, bad := range [][]string{
		{`5xx"} or vector(1) #`},
		{"200", "bogus"},
		{"4xx", "600"},
	} {
		if _, err := svc.Metrics(context.Background(), MetricQuery{
			App: "web", Metric: MetricHTTPRequests, StatusCodes: bad,
		}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("invalid statusCodes %v: want ErrBadRequest, got %v", bad, err)
		}
		if called {
			t.Fatalf("invalid statusCodes %v must be rejected before reaching a metrics backend", bad)
		}
	}
	tooMany := make([]string, maxStatusCodeFilters+1)
	for i := range tooMany {
		tooMany[i] = "200"
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{
		App: "web", Metric: MetricHTTPRequests, StatusCodes: tooMany,
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("oversized statusCodes (%d): want ErrBadRequest, got %v", len(tooMany), err)
	}
	if called {
		t.Error("oversized statusCodes must be rejected before reaching a metrics backend")
	}
}

// TestStatusCodeFilterRefusedWithoutAStatusAxis: only http_requests and
// http_latency have a per-request status axis (Prometheus `code` / Loki
// `status`). A statusCode filter on any other metric must fail closed like
// the sibling host/path filters instead of answering an unfiltered 200 —
// an accepted filter must narrow the read.
func TestStatusCodeFilterRefusedWithoutAStatusAxis(t *testing.T) {
	var snapshotCalled, promCalled, lokiCalled, rangedCalled bool
	snapshot := func(_ context.Context, _, _ string) ([]PodResourceUsage, error) {
		snapshotCalled = true
		return []PodResourceUsage{{Pod: webInst, CPUCores: 0.5}}, nil
	}
	prom := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		promCalled = true
		return []MetricSeries{{Points: []MetricPoint{{Value: 1}}}}, nil
	}
	loki := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		lokiCalled = true
		return []MetricSeries{{Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc := newService(snapshot, prom, sampleApp("web"), podWithLimits(webInst))
	svc.RequestLogMetrics = loki
	svc.ResourceMetricsRange = func(_ context.Context, _ ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		rangedCalled = true
		return []MetricSeries{{Points: []MetricPoint{{Value: 2}}}}, nil
	}

	// A metric with no per-request status axis refuses the filter before any
	// store, valid or not — never an unfiltered series.
	for _, q := range []MetricQuery{
		{App: "web", Metric: MetricCPU, StatusCodes: []string{"5xx"}},
		{App: "web", Metric: MetricMemory, StatusCodes: []string{"2xx"}},
		{App: "web", Metric: MetricCPULimit, StatusCodes: []string{"5xx"}},
		{App: "web", Metric: MetricMemoryLimit, StatusCodes: []string{"500"}},
		{App: "web", Metric: MetricInstanceCount, StatusCodes: []string{"4xx", "500"}},
		{App: "web", Metric: MetricCPUTarget, StatusCodes: []string{"5xx"}},
		{App: "web", Metric: MetricMemoryTarget, StatusCodes: []string{"5xx"}},
		{App: "web", Metric: MetricBandwidth, StatusCodes: []string{"2xx"}},
		{App: "web", Metric: MetricCPU, StatusCodes: []string{"bogus"}},
		{App: "web", Metric: MetricBandwidth, StatusCodes: []string{"999"}},
	} {
		if _, err := svc.Metrics(context.Background(), q); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s statusCodes=%v: want ErrBadRequest, got %v", q.Metric, q.StatusCodes, err)
		}
	}
	if snapshotCalled || promCalled || lokiCalled || rangedCalled {
		t.Error("a statusCode-filtered read of a metric with no status axis must not reach any metrics backend")
	}

	// The two request metrics keep accepting the filter.
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests, StatusCodes: []string{"5xx"}}); err != nil {
		t.Errorf("http_requests with a statusCode filter: want success, got %v", err)
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency, StatusCodes: []string{"4xx", "500"}}); err != nil {
		t.Errorf("http_latency with statusCode filters: want success, got %v", err)
	}
}

// TestMetricsFiltersOfferNoHostPathValues: the Prometheus filter-discovery verb
// reports empty HOST/PATH values even when the App has live hosts — Prometheus
// has no host/path axis. Host/Path values for the metrics UI come from the logs
// label-values read instead (w5/m58), so this verb stays honestly empty rather
// than fabricating a value from a store it can't query.
func TestMetricsFiltersOfferNoHostPathValues(t *testing.T) {
	app := sampleApp("web")
	app.Status.URLs = []string{"https://web.example.com"}
	svc := newService(nil, nil, app)

	vals, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{
		App: "web", OutputFilters: []string{"HOST", "PATH", "RESOURCE"},
	})
	if err != nil {
		t.Fatalf("filters: %v", err)
	}
	for _, v := range vals {
		if v.Field == filterFieldResource {
			continue // RESOURCE stays answerable
		}
		if len(v.Values) != 0 {
			t.Errorf("%s should offer no values, got %v", v.Field, v.Values)
		}
	}
}

func TestMetricsFiltersRejectUnboundedOrDuplicateOutput(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"))
	tooMany := make([]string, maxMetricsOutputFilters+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("FIELD_%d", i)
	}
	if _, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{App: "web", OutputFilters: tooMany}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("oversized outputFilters error = %v, want bad request", err)
	}
	if _, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{App: "web", OutputFilters: []string{"RESOURCE", "RESOURCE"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("duplicate outputFilters error = %v, want bad request", err)
	}
}

// TestMetricsSnapshotAndFilterDiscoveryUseAppNamespace: the metrics-server
// snapshot fallback and the Prometheus filter-value discovery must read from
// the App's per-tenant `<ws>` namespace (ADR043), never the shared s.Namespace
// the Service was configured with — the migration emptied the shared namespace
// of pods, so querying it silently returns empty series instead of an error.
func TestMetricsSnapshotAndFilterDiscoveryUseAppNamespace(t *testing.T) {
	const appID = "srv-nstest0000000000"
	app := sampleApp("web")
	app.Namespace = "ws-tenant"
	app.Labels = map[string]string{core.LabelAppID: appID, core.LabelTenant: "ws-tenant"}

	var snapNS string
	rm := func(_ context.Context, namespace, _ string) ([]PodResourceUsage, error) {
		snapNS = namespace
		return []PodResourceUsage{{Pod: "web-1", CPUCores: 0.5}}, nil
	}
	svc := newService(rm, nil, app)

	var filterNS string
	svc.MetricsFilterValuesSource = func(_ context.Context, req MetricsFilterValuesRequest) ([]string, error) {
		filterNS = req.Namespace
		return []string{"200"}, nil
	}

	if _, err := svc.Metrics(context.Background(), MetricQuery{App: appID, Metric: MetricCPU}); err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	if snapNS != "ws-tenant" {
		t.Errorf("snapshot source namespace = %q, want the App's %q", snapNS, "ws-tenant")
	}

	if _, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{
		App: appID, OutputFilters: []string{"STATUS_CODE"},
	}); err != nil {
		t.Fatalf("MetricsFilters: %v", err)
	}
	if filterNS != "ws-tenant" {
		t.Errorf("filter-values source namespace = %q, want the App's %q", filterNS, "ws-tenant")
	}
}

func TestBandwidthMetricResolvesExactIngressRouters(t *testing.T) {
	var got RequestMetricsRequest
	req := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{}, nil
	}
	app := sampleApp("static")
	app.Labels = map[string]string{core.LabelAppID: "srv-static"}
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Spec.Host = "site.onbex.co"
	app.Spec.Hosts = []string{"www.example.com"}
	svc := newService(nil, req, app, ingressFor("static", "shared-static-server", "site.onbex.co", "www.example.com"))

	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "static", Metric: MetricBandwidth}); err != nil {
		t.Fatalf("bandwidth metric: %v", err)
	}
	want := []string{
		"default-static-site-onbex-co@kubernetes",
		"default-static-www-example-com@kubernetes",
		"web-default-static-site-onbex-co@kubernetes",
		"web-default-static-www-example-com@kubernetes",
	}
	if !slices.Equal(got.Routers, want) {
		t.Fatalf("resolved routers: got %v, want %v", got.Routers, want)
	}
	if got.AppID != "srv-static" || got.Direct {
		t.Fatalf("bandwidth attribution/applicability: appID=%q direct=%v", got.AppID, got.Direct)
	}
}

func TestMonthToDateBandwidthReportsRealCategoriesAndExpandedTotal(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web"}
	app.Spec.Host = "web.onbex.co"
	svc := newService(nil, nil, app, ingressFor("web", "web", "web.onbex.co"))
	svc.MonthToDateBandwidthSource = func(_ context.Context, specs []egressquery.Spec, _, _ time.Time) (BandwidthBytes, []string, error) {
		sources := make([]egressquery.Source, 0, len(specs))
		for _, spec := range specs {
			sources = append(sources, spec.Source)
		}
		want := []egressquery.Source{egressquery.HTTP, egressquery.WebSocket, egressquery.Direct}
		if !slices.Equal(sources, want) || specs[1].Matchers != `app_id="srv-web"` || strings.Count(specs[0].Matchers, "|") != 1 {
			t.Fatalf("source identity/applicability: %+v", specs)
		}
		return BandwidthBytes{HTTP: 1 << 20, NAT: 2 << 20, WebSocket: 3 << 20}, []string{"direct"}, nil
	}
	got, err := svc.MonthToDateBandwidth(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if got.HTTPEgressBandwidthMB != 1 || got.NATEgressBandwidthMB != 2 || got.WebsocketEgressBandwidthMB != 3 || got.EgressBandwidthMB != 6 || got.PrivateLinkEgressBandwidthMB != 0 {
		t.Fatalf("month bandwidth categories: %+v", got)
	}
	// The degraded list passes through as data — best-effort, never an error
	// (w1/m50, ADR023 § Observability reads vs billing reads).
	if len(got.DegradedSources) != 1 || got.DegradedSources[0] != "direct" {
		t.Fatalf("degraded sources: %+v", got.DegradedSources)
	}
}

// --- REST fragment ---

func serveREST(svc *Service, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestRESTMetricsShapeAndErrors(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst))

	var series []renderMetricSeries
	_ = json.Unmarshal(serveREST(svc, "/v1/metrics/cpu?resource=web").Body.Bytes(), &series)
	if len(series) != 1 || series[0].Unit != unitCores || series[0].Values[0].Value != 0.5 {
		t.Fatalf("cpu series: %+v", series)
	}
	// labels sorted {field,value}: instance, resource, then service (w6/405).
	if len(series[0].Labels) != 3 || series[0].Labels[0].Field != "instance" || series[0].Labels[1].Field != "resource" || series[0].Labels[2] != (renderMetricLabel{Field: LabelService, Value: "web"}) {
		t.Errorf("labels should be sorted: %+v", series[0].Labels)
	}
	_ = json.Unmarshal(serveREST(svc, "/v1/metrics/instance-count?resource=web").Body.Bytes(), &series)
	if series[0].Unit != unitUnitless || series[0].Values[0].Value != 1 {
		t.Errorf("instance-count should be 1: %+v", series)
	}

	// errors: missing resource => 400, unknown app => 404, no source => 503.
	if serveREST(svc, "/v1/metrics/cpu").Code != 400 {
		t.Error("missing resource => 400")
	}
	if serveREST(svc, "/v1/metrics/cpu?resource=nope").Code != 404 {
		t.Error("unknown app => 404")
	}
	if serveREST(newService(nil, nil, sampleApp("web"), podFor("web", webInst)), "/v1/metrics/http-requests?resource=web").Code != 503 {
		t.Error("no request source => 503")
	}
}

func TestRESTMetricsBlankResourceExistsNowhereNot500(t *testing.T) {
	// w4/370, w6/348: a present-but-empty resource= (or service=) is a
	// resource that exists nowhere, as Render reads it: 404 `not found: `,
	// alone or beside a real resource, never a 500 from an empty id reaching
	// lookup.
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst))

	for _, path := range []string{
		"/v1/metrics/cpu?resource=",
		"/v1/metrics/cpu?service=",
		"/v1/metrics/cpu?resource=%20",
		"/v1/metrics/disk-usage?resource=",
		"/v1/metrics/active-connections?resource=",
		"/v1/metrics/filters/application?resource=",
		"/v1/metrics/cpu?resource=&resource=web",
		"/v1/metrics/cpu?resource=web&service=",
	} {
		rec := serveREST(svc, path)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"not found: "`) {
			t.Errorf("GET %s => %d %s, want the 404 of a resource that exists nowhere", path, rec.Code, rec.Body)
		}
	}
	// Controls stay put: unknown id still 404s, a bad time still names itself.
	if rec := serveREST(svc, "/v1/metrics/cpu?resource=nope"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown resource => %d, want 404", rec.Code)
	}
	if rec := serveREST(svc, "/v1/metrics/cpu?resource=web&startTime=banana"); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "startTime") {
		t.Errorf("bad startTime => %d %s, want a named 400", rec.Code, rec.Body)
	}
}

// TestRESTHostPathFilters: REST serves a host/path filter on a request metric
// from the log store (200 with the Loki series when wired, 503 store-unavailable
// when not), and refuses it on bandwidth with a named 400 — never a silently
// unfiltered 200 (w5/m58).
func TestRESTHostPathFilters(t *testing.T) {
	prom := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Points: []MetricPoint{{Value: 1}}}}, nil
	}
	loki := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
	svc.RequestLogMetrics = loki

	// The two request metrics serve the filter from Loki (200).
	for _, seg := range []string{"http-requests", "http-latency"} {
		for _, filter := range []string{"host=web.example.com", "path=%2Fapi"} {
			if rec := serveREST(svc, "/v1/metrics/"+seg+"?resource=web&quantile=0.95&"+filter); rec.Code != 200 {
				t.Errorf("%s?%s: want 200 (Loki-served), got %d (%s)", seg, filter, rec.Code, rec.Body.String())
			}
		}
	}
	// Bandwidth has no per-request host/path axis => named 400.
	if rec := serveREST(svc, "/v1/metrics/bandwidth?resource=web&host=web.example.com"); rec.Code != 400 {
		t.Errorf("bandwidth+host: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Loki unwired => the request-metric filter is an explicit 503, not a silent
	// unfiltered 200.
	noLoki := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
	if rec := serveREST(noLoki, "/v1/metrics/http-requests?resource=web&host=web.example.com"); rec.Code != 503 {
		t.Errorf("host filter with no Loki source: want 503, got %d (%s)", rec.Code, rec.Body.String())
	}
	// The two request metrics with a statusCode filter still answer from the
	// narrowed read. Bandwidth has no per-request status axis, so the filter
	// is refused with a named 400 like host/path — never a silently
	// unfiltered 200 (only /metrics/http-requests declares the axis in
	// Render's OpenAPI; see docs/render-artifacts/metrics-page.md).
	for _, seg := range []string{"http-requests", "http-latency"} {
		if rec := serveREST(svc, "/v1/metrics/"+seg+"?resource=web&quantile=0.95&statusCode=500"); rec.Code != 200 {
			t.Errorf("%s?statusCode=500: want 200, got %d (%s)", seg, rec.Code, rec.Body.String())
		}
	}
	if rec := serveREST(svc, "/v1/metrics/bandwidth?resource=web&statusCode=500"); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "statusCode filters apply only") {
		t.Errorf("bandwidth+statusCode: want a named 400, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// --- GraphQL fragment (Render dashboard shape) ---

func gqlSchema(svc *Service) (graphql.Schema, error) {
	return graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
}

func TestGraphQLMetrics(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst))
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU"}) { series { unit values { value } } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	first := res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)[0].(map[string]any)
	if first["unit"] != unitCores || first["values"].([]any)[0].(map[string]any)["value"].(float64) != 0.5 {
		t.Errorf("cpu value should be 0.5: %+v", first)
	}

	// aggregateAllMethod:MAX collapses CPU_LIMIT to one label-less series.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU_LIMIT", aggregateAllMethod: "MAX"}) { series { values { value } } } }`})
	if len(res.Errors) > 0 || len(res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)) != 1 {
		t.Errorf("cpu_limit MAX should collapse to 1 series: %v %+v", res.Errors, res.Data)
	}

	// filters without a RESOURCE entry errors.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [], name: "CPU"}) { series { unit } } }`})
	if len(res.Errors) == 0 {
		t.Error("filters without RESOURCE should error")
	}

	// A HOST/PATH filter on a request metric with no Loki source is an explicit
	// store-unavailable error (mirroring REST's 503), never a silent unfiltered
	// result (w5/m58). This svc has no RequestLogMetrics wired.
	for _, field := range []string{"HOST", "PATH"} {
		res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}, {field: "` + field + `", values: ["x"]}], name: "HTTP_REQUESTS"}) { series { unit } } }`})
		if len(res.Errors) == 0 {
			t.Errorf("%s filter with no log store should error", field)
		}
	}
	// With a Loki source wired, the same HOST filter succeeds and returns the
	// store's series.
	lokiSvc := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
	lokiSvc.RequestLogMetrics = func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: unitCount, Points: []MetricPoint{{Value: 9}}}}, nil
	}
	lokiSchema, _ := gqlSchema(lokiSvc)
	res = graphql.Do(graphql.Params{Schema: lokiSchema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}, {field: "HOST", values: ["web.example.com"]}], name: "HTTP_REQUESTS"}) { series { unit values { value } } } }`})
	if len(res.Errors) > 0 {
		t.Errorf("HOST filter with a log store should succeed, got %v", res.Errors)
	} else if got := res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)[0].(map[string]any)["values"].([]any)[0].(map[string]any)["value"].(float64); got != 9 {
		t.Errorf("HOST-filtered value should be the Loki series' 9, got %v", got)
	}
}

// TestGraphQLAggregateByMapsToGroupBy: aggregateBy carries Render's per-chart
// "Group by" (STATUS_CODE/METHOD) onto Core's GroupBy — the same knob REST's
// `groupBy` param sets, keeping the two surfaces parity-equal. Instance-
// flavored values stay ignored (bex always sums across instances).
func TestGraphQLAggregateByMapsToGroupBy(t *testing.T) {
	var got RequestMetricsRequest
	req := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{{Points: []MetricPoint{{Timestamp: "2026-07-05T00:00:00Z", Value: 1}}}}, nil
	}
	svc := newService(nil, req, sampleApp("web"))
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	ask := func(aggregateBy string) {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}, {field: "STATUS_CODE", values: ["5xx"]}], name: "HTTP_REQUESTS", aggregateBy: [` + aggregateBy + `]}) { series { unit } } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("gql: %v", res.Errors)
		}
	}

	ask(`"STATUS_CODE"`)
	if got.GroupBy != "status" || !slices.Equal(got.StatusCodes, []string{"5xx"}) {
		t.Errorf(`aggregateBy STATUS_CODE => groupBy "status" (+ filter passthrough), got %+v`, got)
	}
	ask(`"METHOD"`)
	if got.GroupBy != "method" {
		t.Errorf(`aggregateBy METHOD => groupBy "method", got %q`, got.GroupBy)
	}
	ask(`"instance"`)
	if got.GroupBy != "" {
		t.Errorf("instance-flavored aggregateBy should stay ignored, got %q", got.GroupBy)
	}
}

// runPromtoolTests evaluates a `promtool test rules` file, so a PromQL builder
// is checked in Prometheus' own engine; a failed expectation fails t with
// promtool's report and the file.
func runPromtoolTests(t *testing.T, promtool, tests string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tests.yml")
	if err := os.WriteFile(path, []byte(tests), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(promtool, "test", "rules", path).CombinedOutput(); err != nil {
		t.Fatalf("promtool: %v\n%s\n%s", err, out, tests)
	}
}

// --- Production source parsers (no live backend) ---

func TestParsePodMetrics(t *testing.T) {
	raw := []byte(`{"items":[
	  {"metadata":{"name":"web-1"},"timestamp":"2026-07-05T00:00:00Z","containers":[
	    {"name":"app","usage":{"cpu":"500m","memory":"536870912"}}]},
	  {"metadata":{"name":"web-2"},"timestamp":"2026-07-05T00:00:00Z","containers":[
	    {"name":"app","usage":{"cpu":"250m","memory":"268435456"}},
	    {"name":"sidecar","usage":{"cpu":"250m","memory":"0"}}]}
	]}`)
	got, err := podmetrics.Parse(raw)
	if err != nil || len(got) != 2 {
		t.Fatalf("parse: %v len=%d", err, len(got))
	}
	if got[0].Pod != webInst || got[0].CPUCores != 0.5 || got[0].MemoryBytes != 536870912 {
		t.Errorf("web-1 wrong: %+v", got[0])
	}
	if got[1].CPUCores != 0.5 { // 250m + 250m summed across containers
		t.Errorf("web-2 cpu should sum to 0.5, got %v", got[1].CPUCores)
	}
}

func TestPromQueryFor(t *testing.T) {
	q := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: 60 * time.Second, StatusCodes: []string{"5xx"}, GroupBy: "status"})
	if want := `sum(increase(traefik_router_requests_total{router=~"^(default-web-web-onbex-co@kubernetes)$",code=~"5.."}[60s])) by (code)`; q != want {
		t.Errorf("http_requests:\n got %q\nwant %q", q, want)
	}
	multiClass := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: 60 * time.Second, StatusCodes: []string{"4xx", "5xx"}})
	if want := `sum(increase(traefik_router_requests_total{router=~"^(default-web-web-onbex-co@kubernetes)$",code=~"^(4..|5..)$"}[60s]))`; multiClass != want {
		t.Errorf("http_requests multi-class:\n got %q\nwant %q", multiClass, want)
	}
	mixed := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPLatency, Resolution: 60 * time.Second, Quantile: 0.9, StatusCodes: []string{"4xx", "500", "502", "4XX"}})
	if want := `histogram_quantile(0.9, sum(rate(traefik_router_request_duration_seconds_bucket{router=~"^(default-web-web-onbex-co@kubernetes)$",code=~"^(4..|500|502)$"}[60s])) by (le))`; mixed != want {
		t.Errorf("http_latency mixed statusCodes:\n got %q\nwant %q", mixed, want)
	}
	// The counters name 418 by its class from bex.61 on, and by itself before.
	unlisted := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: 60 * time.Second, StatusCodes: []string{"418"}})
	if want := `sum(increase(traefik_router_requests_total{router=~"^(default-web-web-onbex-co@kubernetes)$",code=~"^(418|4xx)$"}[60s]))`; unlisted != want {
		t.Errorf("http_requests of a code a class stands for:\n got %q\nwant %q", unlisted, want)
	}
	// Ungrouped http_requests: increase over the step (same step as query_range).
	ungrouped := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: 45 * time.Second})
	if want := `sum(increase(traefik_router_requests_total{router=~"^(default-web-web-onbex-co@kubernetes)$"}[45s]))`; ungrouped != want {
		t.Errorf("http_requests ungrouped:\n got %q\nwant %q", ungrouped, want)
	}
	lat := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPLatency, Resolution: 60 * time.Second, Quantile: 0.9})
	if want := `histogram_quantile(0.9, sum(rate(traefik_router_request_duration_seconds_bucket{router=~"^(default-web-web-onbex-co@kubernetes)$"}[60s])) by (le))`; lat != want {
		t.Errorf("latency:\n got %q\nwant %q", lat, want)
	}
	for _, bad := range [][]string{
		{`5xx"} or vector(1) #`},
		{"200", `5xx"} or vector(1) #`},
	} {
		injected := promQueryFor(RequestMetricsRequest{
			App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: time.Minute, StatusCodes: bad,
		})
		if strings.Contains(injected, "vector") || strings.Contains(injected, `code=~`) {
			t.Errorf("defensive builder accepted invalid statusCodes %v: %q", bad, injected)
		}
	}
	bandwidth := promQueryFor(RequestMetricsRequest{
		Metric: MetricBandwidth, Resolution: 60 * time.Second, AppID: "srv-web", Direct: true,
		Routers: []string{"default-web-web.onbex.co@kubernetes", "default-web-api-web.onbex.co@kubernetes"},
	})
	if strings.Contains(bandwidth, "rate(") {
		t.Errorf("bandwidth chart must use increase, not rate: %q", bandwidth)
	}
	for _, metric := range []string{"traefik_router_responses_bytes_total", "bex_websocket_egress_bytes_total", "bex_app_direct_egress_bytes_total"} {
		if strings.Count(bandwidth, "increase("+metric) != 1 {
			t.Errorf("bandwidth query should contain increase(%s) exactly once: %q", metric, bandwidth)
		}
	}
}

func TestCodesMatcherAndNormalization(t *testing.T) {
	for _, tc := range []struct {
		name     string
		in       []string
		wantNorm []string
		wantRe   string
		wantErr  bool
	}{
		{"empty", nil, nil, "", false},
		{"blank only", []string{"", "  "}, nil, "", false},
		{"single exact", []string{"500"}, []string{"500"}, "500", false},
		{"single class", []string{"5XX"}, []string{"5xx"}, "5..", false},
		{"dedup to single", []string{"4xx", " 4XX "}, []string{"4xx"}, "4..", false},
		{"two classes", []string{"4xx", "5xx"}, []string{"4xx", "5xx"}, "^(4..|5..)$", false},
		{"two exact codes", []string{"500", "502"}, []string{"500", "502"}, "^(500|502)$", false},
		{"mixed class and exact", []string{"4xx", "500", "502"}, []string{"4xx", "500", "502"}, "^(4..|500|502)$", false},
		{"invalid single", []string{"600"}, nil, "", true},
		{"invalid second", []string{"200", "5x"}, nil, "", true},
		{"injection member", []string{"200", `5xx"} or vector(1)`}, nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeStatusCodeFilters(tc.in)
			if tc.wantErr {
				if !errors.Is(err, core.ErrBadRequest) {
					t.Errorf("normalizeStatusCodeFilters(%v) err = %v, want ErrBadRequest", tc.in, err)
				}
			} else if err != nil || !slices.Equal(got, tc.wantNorm) {
				t.Errorf("normalizeStatusCodeFilters(%v) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.wantNorm)
			}
			if re := codesMatcher(tc.in); re != tc.wantRe {
				t.Errorf("codesMatcher(%v) = %q, want %q", tc.in, re, tc.wantRe)
			}
		})
	}
	over := make([]string, maxStatusCodeFilters+1)
	for i := range over {
		over[i] = "200"
	}
	if _, err := normalizeStatusCodeFilters(over); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("normalizeStatusCodeFilters(len=%d) = %v, want ErrBadRequest", len(over), err)
	}
	if re := codesMatcher(over); re != "" {
		t.Errorf("codesMatcher(len=%d) = %q, want empty", len(over), re)
	}
}

// TestMultiValueStatusCodeOnPrometheus: the counters answer a filter of status
// codes by the listed codes themselves, and one a class stands for (0026 of
// deploy/traefik/traefik-patches) by its class, whose requests a filter of the
// whole class counts too.
func TestMultiValueStatusCodeOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const router = "default-web-web-onbex-co@kubernetes"
	query := func(codes ...string) string {
		return promQueryFor(RequestMetricsRequest{
			Namespace: "default", App: "web", Routers: []string{router},
			Metric: MetricHTTPRequests, Resolution: time.Minute, StatusCodes: codes,
		})
	}
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n")
	for _, s := range []struct {
		code   string
		values string
	}{
		{"200", "0+10x4"}, // increase over 60s = 40
		{"404", "0+2x4"},  // increase over 60s = 8
		{"500", "0+1x4"},  // increase over 60s = 4
		{"502", "0+3x4"},  // increase over 60s = 12
		{"503", "0+5x4"},  // increase over 60s = 20
		{"4xx", "0+6x4"},  // increase over 60s = 24
		{"5xx", "0+7x4"},  // increase over 60s = 28
	} {
		fmt.Fprintf(&b, "      - series: 'traefik_router_requests_total{router=%q,code=%q}'\n        values: '%s'\n", router, s.code, s.values)
	}
	b.WriteString("    promql_expr_test:\n")
	for _, tc := range []struct {
		codes []string
		want  float64
	}{
		{[]string{"5xx"}, 64},
		{[]string{"4xx", "5xx"}, 96},
		{[]string{"500", "502"}, 16},
		{[]string{"4xx", "500", "502"}, 48},
		{[]string{"404"}, 8},
		{[]string{"418"}, 24},
		{[]string{"404", "520"}, 36},
		{nil, 136},
	} {
		fmt.Fprintf(&b, "      - expr: 'round(%s)'\n        eval_time: 1m\n        exp_samples:\n          - labels: '{}'\n            value: %g\n", query(tc.codes...), tc.want)
	}
	runPromtoolTests(t, promtool, b.String())
}

// TestPromQueryBuildersEscapeQuoteInValue guards the PromQL string-literal
// terminator: a value carrying a double-quote must be emitted escaped (%q) so it
// cannot close the matcher's quoted literal and inject a new expression. The
// App/Resource/Cluster values are DNS-constrained server-side today, so this is
// defense-in-depth — but the builders must not rely on that. The invariant is
// robust to QuoteMeta's regex escaping: whatever else happens, the payload's
// `"` must appear escaped as `\"` and never raw (`web"`), which is exactly what
// distinguishes the %q builder from the old hand-quoted `".*%s.*"`.
func TestPromQueryBuildersEscapeQuoteInValue(t *testing.T) {
	const payload = `web"} or vector(1) #`

	// Request-metrics router selector: the exact identities inside router=~"...".
	q := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{payload}, Metric: MetricHTTPRequests, Resolution: time.Minute})
	if !strings.Contains(q, `web\"`) || strings.Contains(q, `web"`) {
		t.Fatalf("router selector did not escape the quote (breakout risk): %q", q)
	}

	// Resource-metrics kubelet pod selector: <app>-... inside pod=~"...".
	r := promResourceQueryFor(ResourceMetricsRangeRequest{Namespace: "default", App: payload, Metric: MetricMemory, Resolution: time.Minute})
	if !strings.Contains(r, `web\"`) || strings.Contains(r, `web"`) {
		t.Fatalf("pod selector did not escape the quote in App (breakout risk): %q", r)
	}
}

func TestParsePromMatrixDropsNaN(t *testing.T) {
	pr := promRangeResponse{Status: "success"}
	pr.Data.Result = []struct {
		Metric map[string]string `json:"metric"`
		Values [][]any           `json:"values"`
	}{{
		Metric: map[string]string{"code": "200"},
		Values: [][]any{{float64(1_000_000), "1.5"}, {float64(1_000_060), "NaN"}, {float64(1_000_120), "2.5"}},
	}}
	got, err := parsePromMatrix(pr)
	if err != nil || len(got) != 1 || len(got[0].Points) != 2 {
		t.Fatalf("want 1 series/2 points (NaN dropped): %v %+v", err, got)
	}
	if got[0].Points[0].Value != 1.5 || got[0].Points[1].Value != 2.5 {
		t.Errorf("point values wrong: %+v", got[0].Points)
	}
}

func TestParsePromMatrixTotalPointsBudget(t *testing.T) {
	// w4/375: the per-series request budget cannot bound upstream series
	// cardinality, so the matrix parser itself caps the TOTAL samples one
	// response may materialize — and fails rather than truncating.
	mk := func(series, points int) promRangeResponse {
		pr := promRangeResponse{Status: "success"}
		for i := 0; i < series; i++ {
			vals := make([][]any, points)
			for j := range vals {
				vals[j] = []any{float64(1_000_000 + j*60), "1"}
			}
			pr.Data.Result = append(pr.Data.Result, struct {
				Metric map[string]string `json:"metric"`
				Values [][]any           `json:"values"`
			}{Metric: map[string]string{"code": "200"}, Values: vals})
		}
		return pr
	}
	if _, err := parsePromMatrix(mk(3, 2)); err != nil {
		t.Fatalf("small matrix must pass: %v", err)
	}
	// 26 series × 10k points = 260k > the 250k total budget, while each
	// series alone sits under the per-series request budget.
	if _, err := parsePromMatrix(mk(26, 10_000)); err == nil ||
		!strings.Contains(err.Error(), "exceeds the") {
		t.Fatalf("over-total-budget matrix must fail naming the budget, got %v", err)
	}
}

func TestPrometheusRequestSourceRoundTrip(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"code":"200"},"values":[[1000000,"7"]]}]}}`))
	}))
	defer ts.Close()
	series, err := NewPrometheusRequestSource(ts.URL, ts.Client(), egressquery.NewReader(ts.URL, ts.Client()))(context.Background(), RequestMetricsRequest{
		App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests,
		Start: time.Unix(1_000_000, 0), End: time.Unix(1_000_120, 0), Resolution: 60 * time.Second,
	})
	if err != nil || gotQuery == "" || len(series) != 1 || series[0].Points[0].Value != 7 {
		t.Fatalf("roundtrip: %v q=%q %+v", err, gotQuery, series)
	}
}

func TestPrometheusRequestSourceSkipsPrivateBandwidthQuery(t *testing.T) {
	called := false
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer ts.Close()
	series, err := NewPrometheusRequestSource(ts.URL, ts.Client(), egressquery.NewReader(ts.URL, ts.Client()))(context.Background(), RequestMetricsRequest{
		Metric: MetricBandwidth, Start: time.Now().Add(-time.Minute), End: time.Now(), Resolution: time.Minute,
	})
	if err != nil || len(series) != 0 || called {
		t.Fatalf("private bandwidth: series=%v err=%v called=%v, want empty/no query", series, err, called)
	}
}

func TestMonthToDateBandwidthSourceUsesExactRouterCounter(t *testing.T) {
	var mu sync.Mutex
	var gotQueries []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		mu.Lock()
		gotQueries = append(gotQueries, query)
		mu.Unlock()
		value := "1"
		switch {
		case strings.Contains(query, "traefik_router_responses_bytes_total"):
			value = "1048576"
		case strings.Contains(query, "bex_websocket_egress_bytes_total"):
			value = "2097152"
		case strings.Contains(query, "bex_app_direct_egress_bytes_total"):
			value = "3145728"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer ts.Close()
	// Inside one UTC hour, so the read is the single increase() whatever the clock says.
	now := time.Date(2026, 11, 4, 10, 40, 0, 0, time.UTC)
	value, degraded, err := NewMonthToDateBandwidthSource(egressquery.NewReader(ts.URL, ts.Client()))(
		context.Background(), egressquery.App("srv-web", []string{"default-web-web-onbex-co@kubernetes"}, true), now.Add(-30*time.Minute), now)
	if err != nil || value.HTTP != 1048576 || value.WebSocket != 2097152 || value.NAT != 3145728 {
		t.Fatalf("month source: value=%v err=%v", value, err)
	}
	if len(degraded) != 0 {
		t.Fatalf("healthy fixture reported degraded sources: %v", degraded)
	}
	mu.Lock()
	gotQuery := strings.Join(gotQueries, "\n")
	mu.Unlock()
	if !strings.Contains(gotQuery, "traefik_router_responses_bytes_total") ||
		!strings.Contains(gotQuery, `router=~"^(default-web-web-onbex-co@kubernetes)$"`) ||
		strings.Contains(gotQuery, "traefik_service_responses_bytes_total") {
		t.Fatalf("month source query is not exact-router based: %q", gotQuery)
	}
}

// w4/468: the month-to-date figure is whole ended hours (each a fixed window
// evaluated on its own hour, so a later read adds the same terms) plus the
// current partial hour, so a flat counter never reads lower than before.
func TestMonthToDateBandwidthSourceSplitsEndedHoursFromTheCurrentHour(t *testing.T) {
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 11, 4, 10, 40, 0, 0, time.UTC)
	hourStart := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	prom := &egressProm{}
	_, month := prom.sources()
	value, degraded, err := month(context.Background(), egressquery.App("srv-web", []string{"default-web-web-onbex-co@kubernetes"}, false), since, at)
	if err != nil || len(degraded) != 0 {
		t.Fatalf("degraded %v, %v", degraded, err)
	}
	// One HTTP source: 82 ended hours and the current partial hour.
	if want := float64(82*egressPromHour + egressPromCurrent); value != (BandwidthBytes{HTTP: want}) {
		t.Fatalf("bytes = %+v, want %v over HTTP", value, want)
	}
	var sawEnded, sawPartial bool
	for _, q := range prom.asked() {
		switch {
		case q.step == 3600 && strings.Contains(q.query, "increase("):
			sawEnded = true
			if q.start != since.Add(time.Hour).Unix() || q.end != hourStart.Unix() {
				t.Errorf("ended hours read from %d to %d, want every hour's end from %d to %d", q.start, q.end, since.Add(time.Hour).Unix(), hourStart.Unix())
			}
			// w6/m455: each ended hour is what the meter billed for it, so a
			// router series that started inside the hour counts from zero.
			if !strings.Contains(q.query, `unless last_over_time(traefik_router_responses_bytes_total`) {
				t.Errorf("ended-hours read %q is not the billed per-hour figure", q.query)
			}
		case strings.Contains(q.query, "offset 2400s"):
			sawPartial = q.end == at.Unix()
		}
	}
	if !sawEnded || !sawPartial {
		t.Errorf("reads = %+v, want the ended hours and the current one", prom.asked())
	}
}

func TestPrometheusFilterValuesRoundTrip(t *testing.T) {
	var gotMatch string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMatch = r.URL.Query().Get("match[]")
		_, _ = w.Write([]byte(`{"status":"success","data":["200","404","500"]}`))
	}))
	defer ts.Close()
	values, err := NewPrometheusFilterValuesSource(ts.URL, ts.Client())(context.Background(), MetricsFilterValuesRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Label: "code"})
	if err != nil || len(values) != 3 || values[0] != "200" {
		t.Fatalf("filter values: %v %+v", err, values)
	}
	if !strings.Contains(gotMatch, `traefik_router_requests_total{router=~"^(default-web-web-onbex-co@kubernetes)$"}`) {
		t.Errorf("unexpected match[]: %q", gotMatch)
	}
}

// TestPromQueryForAndFilterValuesAreNamespaceScoped pins codex-security round-19
// #6: the prior selectors were an unanchored `.*<app>.*` substring match with no
// namespace, so an authorized tenant's request for its own legacy bare-name App
// could aggregate or enumerate another tenant's Traefik series whose label
// merely contained the same text. The selector is the App's exact,
// namespace-qualified router identities, anchored, so same-named Apps in
// different namespaces — or an app name that is a substring of another's —
// never collide (w4/559 kept the property when it moved to routers).
func TestPromQueryForAndFilterValuesAreNamespaceScoped(t *testing.T) {
	routers := []string{"tenant-a-web-web-onbex-co@kubernetes"}
	q := promQueryFor(RequestMetricsRequest{Namespace: "tenant-a", App: "web", Routers: routers, Metric: MetricHTTPRequests, Resolution: time.Minute})
	if !strings.Contains(q, `router=~"^(tenant-a-web-web-onbex-co@kubernetes)$"`) {
		t.Errorf("selector is not the anchored namespace-qualified router identity: %q", q)
	}
	if strings.Contains(q, "tenant-b") || strings.Contains(q, ".*") {
		t.Errorf("selector could match a sibling: %q", q)
	}

	var gotMatch string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMatch = r.URL.Query().Get("match[]")
		_, _ = w.Write([]byte(`{"status":"success","data":[]}`))
	}))
	defer ts.Close()
	if _, err := NewPrometheusFilterValuesSource(ts.URL, ts.Client())(context.Background(), MetricsFilterValuesRequest{Namespace: "tenant-a", App: "web", Routers: routers, Label: "code"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotMatch, `router=~"^(tenant-a-web-web-onbex-co@kubernetes)$"`) {
		t.Errorf("filter-values match[] is not the anchored router identity: %q", gotMatch)
	}
	// No routers, no query: never an unbounded match.
	if q := promQueryFor(RequestMetricsRequest{Namespace: "tenant-a", App: "web", Metric: MetricHTTPRequests, Resolution: time.Minute}); q != "" {
		t.Errorf("a read without routers built %q", q)
	}
}

// TestLokiRequestQueryFor pins the pure LogQL builder for host/path-filtered
// request metrics (w5/m58, w4/m108): count_over_time for the per-bucket count,
// quantile_over_time over the unwrapped ns Duration for latency, the json stage
// extracting exactly the filtered fields, and "" for a metric with no
// per-request host/path axis.
func TestLokiRequestQueryFor(t *testing.T) {
	base := RequestMetricsRequest{Namespace: "default", App: "web", Resolution: time.Minute}
	with := func(mut func(*RequestMetricsRequest)) RequestMetricsRequest {
		r := base
		mut(&r)
		return r
	}
	cases := []struct {
		name string
		req  RequestMetricsRequest
		// clip renders the read with lokiEntryWindow's clip, as an edge
		// bucket's read is (w4/m175).
		clip bool
		want string
	}{
		{
			name: "requests host filter",
			req:  with(func(r *RequestMetricsRequest) { r.Metric = MetricHTTPRequests; r.Hosts = []string{"web.example.com"} }),
			want: `sum(count_over_time({namespace="default", app="web", type="request"} | json request_host="RequestHost" | request_host="web.example.com" [60s]))`,
		},
		{
			name: "requests path filter, group by status, 5xx",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.GroupBy, r.StatusCodes = MetricHTTPRequests, "status", []string{"5xx"}
				r.Paths = []string{"/api"}
			}),
			want: `sum by (status) (count_over_time({namespace="default", app="web", type="request", status=~"5.."} | json request_path="RequestPath" | request_path="/api" [60s]))`,
		},
		{
			name: "requests multi-value status codes ORed (classes and exact)",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric = MetricHTTPRequests
				r.StatusCodes = []string{"4xx", "500", "502"}
			}),
			want: `sum(count_over_time({namespace="default", app="web", type="request", status=~"^(4..|500|502)$"} [60s]))`,
		},
		{
			name: "latency multi-value status classes ORed",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile = MetricHTTPLatency, 0.9
				r.StatusCodes = []string{"4xx", "5xx"}
			}),
			want: `quantile_over_time(0.9, {namespace="default", app="web", type="request", status=~"^(4..|5..)$"} | json latency_ns="Duration" | unwrap latency_ns [60s]) by () / 1000000000`,
		},
		{
			name: "latency host+path, p90",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile = MetricHTTPLatency, 0.9
				r.Hosts = []string{"web.example.com"}
				r.Paths = []string{"/api"}
			}),
			want: `quantile_over_time(0.9, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost", request_path="RequestPath" | request_host="web.example.com" | request_path="/api" | unwrap latency_ns [60s]) by () / 1000000000`,
		},
		{
			name: "latency host-only",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile = MetricHTTPLatency, 0.95
				r.Hosts = []string{"web.example.com"}
			}),
			want: `quantile_over_time(0.95, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost" | request_host="web.example.com" | unwrap latency_ns [60s]) by () / 1000000000`,
		},
		{
			// The service resolves the default before the read, so a 0 is
			// asked for: the minimum, never p95 (w34-routine/547).
			name: "latency p0 is the minimum",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile = MetricHTTPLatency, 0
				r.Hosts = []string{"web.example.com"}
			}),
			want: `quantile_over_time(0, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost" | request_host="web.example.com" | unwrap latency_ns [60s]) by () / 1000000000`,
		},
		{
			name: "latency group by status",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile, r.GroupBy = MetricHTTPLatency, 0.95, "status"
				r.Hosts = []string{"web.example.com"}
			}),
			want: `quantile_over_time(0.95, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost" | request_host="web.example.com" | unwrap latency_ns [60s]) by (status) / 1000000000`,
		},
		{
			name: "latency group by code",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile, r.GroupBy = MetricHTTPLatency, 0.95, "code"
				r.Hosts = []string{"web.example.com"}
			}),
			want: `quantile_over_time(0.95, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost" | request_host="web.example.com" | unwrap latency_ns [60s]) by (status) / 1000000000`,
		},
		{
			name: "latency group by method",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric, r.Quantile, r.GroupBy = MetricHTTPLatency, 0.95, "method"
				r.Hosts = []string{"web.example.com"}
			}),
			want: `quantile_over_time(0.95, {namespace="default", app="web", type="request"} | json latency_ns="Duration", request_host="RequestHost" | request_host="web.example.com" | unwrap latency_ns [60s]) by (method) / 1000000000`,
		},
		{
			name: "requests clipped to the entry-time window (w4/m175)",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric = MetricHTTPRequests
				r.Paths = []string{"/api"}
				r.Start, r.End = time.Unix(1791852980, 123456789), time.Unix(1791853000, 0)
			}),
			clip: true,
			want: `sum(count_over_time({namespace="default", app="web", type="request"} | json request_path="RequestPath" | request_path="/api" | label_format bex_ts_s="{{ unixEpoch (__timestamp__) }}", bex_ts_ns="{{ (__timestamp__).Nanosecond }}" | (bex_ts_s > 1791852980 or (bex_ts_s == 1791852980 and bex_ts_ns >= 123456789)) and (bex_ts_s < 1791853000 or (bex_ts_s == 1791853000 and bex_ts_ns <= 0)) | drop bex_ts_s, bex_ts_ns [60s]))`,
		},
		{
			name: "requests two paths ORed, host ANDed (w4/401)",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric = MetricHTTPRequests
				r.Hosts = []string{"web.example.com"}
				r.Paths = []string{"/nf", "/err"}
			}),
			want: `sum(count_over_time({namespace="default", app="web", type="request"} | json request_host="RequestHost", request_path="RequestPath" | request_host="web.example.com" | request_path="/nf" or request_path="/err" [60s]))`,
		},
		{
			name: "requests two hosts ORed (w4/401)",
			req: with(func(r *RequestMetricsRequest) {
				r.Metric = MetricHTTPRequests
				r.Hosts = []string{"a.example.com", "b.example.com"}
			}),
			want: `sum(count_over_time({namespace="default", app="web", type="request"} | json request_host="RequestHost" | request_host="a.example.com" or request_host="b.example.com" [60s]))`,
		},
		{
			// w22/m1176: status and method are stream labels, so a read with
			// no host or path filter parses no line.
			name: "requests unfiltered: no parser stage",
			req:  with(func(r *RequestMetricsRequest) { r.Metric = MetricHTTPRequests }),
			want: `sum(count_over_time({namespace="default", app="web", type="request"} [60s]))`,
		},
		{
			name: "requests unfiltered, group by method: no parser stage",
			req:  with(func(r *RequestMetricsRequest) { r.Metric, r.GroupBy = MetricHTTPRequests, "method" }),
			want: `sum by (method) (count_over_time({namespace="default", app="web", type="request"} [60s]))`,
		},
		{
			name: "requests by host extracts only the host",
			req:  with(func(r *RequestMetricsRequest) { r.Metric, r.GroupBy = MetricHTTPRequests, groupByHost }),
			want: `sum by (request_host) (count_over_time({namespace="default", app="web", type="request"} | json request_host="RequestHost" [60s]))`,
		},
		{
			name: "latency unfiltered extracts only the duration",
			req:  with(func(r *RequestMetricsRequest) { r.Metric, r.Quantile = MetricHTTPLatency, 0.9 }),
			want: `quantile_over_time(0.9, {namespace="default", app="web", type="request"} | json latency_ns="Duration" | unwrap latency_ns [60s]) by () / 1000000000`,
		},
		{
			name: "bandwidth has no host/path axis",
			req:  with(func(r *RequestMetricsRequest) { r.Metric = MetricBandwidth; r.Hosts = []string{"web.example.com"} }),
			want: "",
		},
	}
	for _, tc := range cases {
		window := ""
		if tc.clip {
			window = lokiEntryWindow(tc.req.Start, tc.req.End)
		}
		if got := lokiRequestQueryFor(tc.req, window); got != tc.want {
			t.Errorf("%s:\n got  %s\n want %s", tc.name, got, tc.want)
		}
	}
}

// TestLokiRequestMetricsSourceRoundTrip drives the real source against a fake
// Loki matrix reply, asserting it parses the Prometheus-shaped body and relabels
// the store's `status` group label onto Prometheus's `code` vocabulary so a
// filtered group-by series legends identically to the unfiltered one.
func TestLokiRequestMetricsSourceRoundTrip(t *testing.T) {
	var mu sync.Mutex
	var gotQueries []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if noSharedLabel(w, r) {
			return
		}
		mu.Lock()
		gotQueries = append(gotQueries, r.URL.Query().Get("query"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"status":"200"},"values":[[1000000,"1.5"]]}]}}`))
	}))
	defer ts.Close()
	series, err := NewRecordedRequestMetricsSource(ts.URL, "", ts.Client())(context.Background(), RequestMetricsRequest{
		Namespace: "default", App: "web", Metric: MetricHTTPRequests, GroupBy: "status",
		Hosts: []string{"web.example.com"}, Resolution: time.Minute, Start: time.Unix(1000, 0), End: time.Unix(2000, 0),
	})
	if err != nil {
		t.Fatalf("loki source: %v", err)
	}
	if len(series) != 1 || series[0].Labels["code"] != "200" {
		t.Fatalf("status should be relabelled to code: %+v", series)
	}
	if _, ok := series[0].Labels["status"]; ok {
		t.Errorf("raw status label should be removed: %+v", series[0].Labels)
	}
	if series[0].Points[0].Value != 1.5 {
		t.Errorf("value should parse from the matrix: %+v", series[0].Points)
	}
	for _, q := range gotQueries {
		if !strings.Contains(q, "sum by (status)") || !strings.Contains(q, `request_host="web.example.com"`) {
			t.Errorf("query missing group-by/host: %s", q)
		}
	}
}

// TestLokiRequestCountsIncludeTheBucketContainingEnd is w4/m175. A fake Loki
// applies the pinned query frontend's step alignment (StepAlignMiddleware floors
// start and end to the step) and evaluates count_over_time at each point t over
// (t-step, t]. 125 requests sent just after a step boundary and read at once
// must all be counted on every dashboard preset; before the fix the 24h and 7d
// presets returned nothing.
func TestLokiRequestCountsIncludeTheBucketContainingEnd(t *testing.T) {
	presets := []struct{ span, step int64 }{
		{1800, 15}, {3600, 30}, {14400, 120}, {43200, 300},
		{86400, 720}, {172800, 1440}, {604800, 5040}, {1209600, 10080},
	}
	for _, p := range presets {
		// Traffic starts 61 s after a step boundary (so it is after the last
		// boundary for every coarse step), and the read comes 4 minutes later.
		boundary := (int64(1_790_000_000) / 100800) * 100800 // a multiple of every step
		var requests []int64
		for i := range int64(125) {
			requests = append(requests, (boundary+61)*1e9+i*int64(time.Second/2))
		}
		readAt := time.Unix(boundary+61+240, 123)
		// One request a full span before the window must never be counted.
		requests = append(requests, readAt.Add(-time.Duration(p.span)*time.Second).UnixNano()-p.step*2e9)

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
			end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
			step, _ := strconv.ParseInt(q.Get("step"), 10, 64)
			stepNs := step * 1e9
			start, end = start/stepNs*stepNs, end/stepNs*stepNs
			var values []string
			for at := start; at <= end; at += stepNs {
				n := 0
				for _, req := range requests {
					if req > at-stepNs && req <= at {
						n++
					}
				}
				if n > 0 {
					values = append(values, fmt.Sprintf(`[%d,"%d"]`, at/1e9, n))
				}
			}
			if len(values) == 0 {
				_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(values, ","))
		}))
		series, err := NewRecordedRequestMetricsSource(ts.URL, "", ts.Client())(context.Background(), RequestMetricsRequest{
			Namespace: "default", App: "web", Metric: MetricHTTPRequests,
			Resolution: time.Duration(p.step) * time.Second,
			Start:      readAt.Add(-time.Duration(p.span) * time.Second), End: readAt,
		})
		ts.Close()
		if err != nil {
			t.Fatalf("span %d: %v", p.span, err)
		}
		var sum float64
		var last time.Time
		for _, ser := range series {
			for _, pt := range ser.Points {
				sum += pt.Value
				if at, err := time.Parse(time.RFC3339Nano, pt.Timestamp); err == nil {
					last = at
				}
			}
		}
		if sum != 125 {
			t.Errorf("span %d step %d: counted %v requests, want 125", p.span, p.step, sum)
		}
		if newest := time.Unix(0, requests[124]); last.Before(newest) {
			t.Errorf("span %d step %d: last point %v ends before the newest request at %v", p.span, p.step, last, newest)
		}
	}
}

// TestHostPathFilterCrossSurfaceParity: REST, GraphQL, and MCP must all route a
// host+path filter to the SAME RequestLogMetrics source with identical Host/Path
// values — no adapter drift (w5/m58, TestSurfaceParityAndWiring).
func TestHostPathFilterCrossSurfaceParity(t *testing.T) {
	newSurfaceSvc := func() (*Service, *[]RequestMetricsRequest) {
		got := &[]RequestMetricsRequest{}
		svc := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
		svc.RequestLogMetrics = func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			*got = append(*got, r)
			return []MetricSeries{{Points: []MetricPoint{{Value: 1}}}}, nil
		}
		return svc, got
	}
	const host, path = "web.example.com", "/api"

	restSvc, restGot := newSurfaceSvc()
	if rec := serveREST(restSvc, "/v1/metrics/http-requests?resource=web&host="+host+"&path=%2Fapi"); rec.Code != 200 {
		t.Fatalf("REST: %d %s", rec.Code, rec.Body.String())
	}

	gqlSvc, gqlGot := newSurfaceSvc()
	schema, _ := gqlSchema(gqlSvc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field:"RESOURCE",values:["web"]},{field:"HOST",values:["` + host + `"]},{field:"PATH",values:["` + path + `"]}], name:"HTTP_REQUESTS"}) { series { unit } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}

	mcpSvc, mcpGot := newSurfaceSvc()
	ctx := context.Background()
	cs := mcpSession(t, mcpSvc)
	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web"}, "metricTypes": []string{MetricHTTPRequests}, "host": host, "path": path,
	}}); err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]*[]RequestMetricsRequest{"REST": restGot, "GraphQL": gqlGot, "MCP": mcpGot} {
		if len(*got) != 1 || len((*got)[0].Hosts) != 1 || (*got)[0].Hosts[0] != host || len((*got)[0].Paths) != 1 || (*got)[0].Paths[0] != path {
			t.Errorf("%s routed %+v, want one call with host=%q path=%q", name, *got, host, path)
		}
	}
}

// --- w4/m113: static sites are not dark on request observability ---
//
// Live on 2026-09-17 a static site that had just served ~25 requests read "No
// data in range" on Total Requests and Response Times, `[]` on GraphQL and
// REST, and an empty Status Code dropdown — while router-attributed bandwidth
// for the same service in the same window showed five nonzero buckets. The
// PromQL selector named `<ns>-<app>-<port>@kubernetes`, a Kubernetes Service a
// static site does not have: ADR029 points every static host's Ingress at the
// SHARED static server.

// staticSiteFixture is the shape the selector split turns on: a static_site
// App with one Ingress, so TraefikRouterNames resolves a real router.
func staticSiteFixture(t *testing.T, capture *RequestMetricsRequest) *Service {
	t.Helper()
	app := sampleApp("site")
	app.Labels = map[string]string{core.LabelAppID: "srv-site"}
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Spec.Host = "site.onbex.co"
	return newService(nil, func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		*capture = r
		return []MetricSeries{}, nil
	}, app, ingressFor("site", "shared-static-server", "site.onbex.co"))
}

func TestStaticSiteRequestMetricsSelectRouterSeries(t *testing.T) {
	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
		t.Run(metric, func(t *testing.T) {
			var got RequestMetricsRequest
			svc := staticSiteFixture(t, &got)
			if _, err := svc.Metrics(context.Background(), MetricQuery{App: "site", Metric: metric, Quantile: 0.9}); err != nil {
				t.Fatalf("%s: %v", metric, err)
			}
			// The service must resolve routers for a static request read, not
			// only for bandwidth — without them the query cannot be built.
			if !slices.Equal(got.Routers, []string{"default-site-site-onbex-co@kubernetes", "web-default-site-site-onbex-co@kubernetes"}) {
				t.Fatalf("routers = %v, want the App's own Ingress router", got.Routers)
			}
			query := promQueryFor(got)
			if !strings.Contains(query, "traefik_router_") {
				t.Errorf("query %q does not select Traefik's per-router counters", query)
			}
			if strings.Contains(query, "traefik_service_") {
				t.Errorf("query %q still selects the per-App Service a static site does not have", query)
			}
			if !strings.Contains(query, `router=~"^(default-site-site-onbex-co@kubernetes|web-default-site-site-onbex-co@kubernetes)$"`) {
				t.Errorf("query %q is not anchored to this App's own routers", query)
			}
		})
	}
}

// w4/559: a compute service's request reads count every request its public
// routes answered, the wake activator's included, so they select its own
// Ingress routers, not the per-App Service the activator never is.
func TestComputeRequestMetricsSelectRouterSeries(t *testing.T) {
	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
		t.Run(metric, func(t *testing.T) {
			var got RequestMetricsRequest
			app := sampleApp("web")
			app.Labels = map[string]string{core.LabelAppID: "srv-web"}
			app.Spec.Host = "web.onbex.co"
			svc := newService(nil, func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
				got = r
				return []MetricSeries{}, nil
			}, app, ingressFor("web", "web", "web.onbex.co"))

			if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: metric, Quantile: 0.99}); err != nil {
				t.Fatalf("%s: %v", metric, err)
			}
			if !slices.Equal(got.Routers, []string{"default-web-web-onbex-co@kubernetes", "web-default-web-web-onbex-co@kubernetes"}) {
				t.Fatalf("request = %+v, want router-scoped with the App's own routers", got)
			}
			query := promQueryFor(got)
			if !strings.Contains(query, "traefik_router_") || strings.Contains(query, "traefik_service_") {
				t.Errorf("query %q must read the App's router series", query)
			}
		})
	}
}

// w4/559: the Status Code picker lists what the chart counts — for a compute
// service too, whose first-deploy 503s the wake activator answered.
func TestComputeStatusCodeDiscoveryUsesRouterSeries(t *testing.T) {
	var got MetricsFilterValuesRequest
	app := sampleApp("web")
	app.Spec.Host = "web.onbex.co"
	svc := newService(nil, nil, app, ingressFor("web", "web", "web.onbex.co"))
	svc.MetricsFilterValuesSource = func(_ context.Context, r MetricsFilterValuesRequest) ([]string, error) {
		got = r
		return []string{"200", "503"}, nil
	}
	if _, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{App: "web", OutputFilters: []string{filterFieldStatusCode}}); err != nil {
		t.Fatalf("metricsFilters: %v", err)
	}
	match := filterValuesMatch(got)
	if !strings.Contains(match, "traefik_router_requests_total") || strings.Contains(match, "traefik_service_") {
		t.Errorf("discovery %+v selects %q, want the App's router series", got, match)
	}
}

// A static site whose routers cannot be resolved must produce NO query rather
// than an unbounded router match — that would serve one tenant another
// tenant's request counts.
func TestStaticSiteWithoutRoutersBuildsNoQuery(t *testing.T) {
	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
		req := RequestMetricsRequest{
			Namespace: "default", App: "site", Routers: nil, Metric: metric, Resolution: time.Minute,
		}
		if q := promQueryFor(req); q != "" {
			t.Fatalf("%s with no routers built %q, want no query at all", metric, q)
		}
	}
	if m := filterValuesMatch(MetricsFilterValuesRequest{
		Namespace: "default", App: "site", Label: "code",
	}); m != "" {
		t.Fatalf("filter discovery with no routers built %q, want no selector", m)
	}
}

// Discovery must read the SAME series the chart reads, or the Status Code
// dropdown and the graph disagree — for static it offered nothing at all.
func TestStaticSiteStatusCodeDiscoveryUsesRouterSeries(t *testing.T) {
	var got MetricsFilterValuesRequest
	app := sampleApp("site")
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Spec.Host = "site.onbex.co"
	svc := newService(nil, nil, app, ingressFor("site", "shared-static-server", "site.onbex.co"))
	svc.MetricsFilterValuesSource = func(_ context.Context, r MetricsFilterValuesRequest) ([]string, error) {
		got = r
		return []string{"200", "301", "404"}, nil
	}

	out, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{
		App: "site", OutputFilters: []string{filterFieldStatusCode, filterFieldInstance},
	})
	if err != nil {
		t.Fatalf("metricsFilters: %v", err)
	}
	if len(got.Routers) != 2 {
		t.Fatalf("discovery request = %+v, want router-scoped with the App's router", got)
	}
	match := filterValuesMatch(got)
	if !strings.Contains(match, "traefik_router_requests_total") || strings.Contains(match, "traefik_service_") {
		t.Errorf("discovery selector %q must read the same router series the chart does", match)
	}
	var codes, instances []string
	for _, f := range out {
		switch f.Field {
		case filterFieldStatusCode:
			codes = f.Values
		case filterFieldInstance:
			instances = f.Values
		}
	}
	if len(codes) != 3 || codes[0] != "200" {
		t.Errorf("status codes = %v, want the observed codes", codes)
	}
	// Honestly empty: a static site has no pods. Not a bug to "fix".
	if len(instances) != 0 {
		t.Errorf("instances = %v, want empty for a static site", instances)
	}
}

// TestUnfilteredRequestCountsComeFromTheAccessLog pins w4/m119.
//
// w4/m108 replaced sum(rate(…)) with sum(increase(…)) so http_requests would be
// a count rather than a per-second rate. It is a count — but not an exact one:
// Prometheus's increase() scales the first-to-last counter delta by
// window/sampled-duration, so a burst occupying part of a bucket is
// extrapolated by however the scrapes happen to land. Live on 2026-09-20, 25
// curls read back 27.795666… in one query alignment and 6.666666… in another,
// while GET /v1/logs?type=request returned exactly nlogs: 25. Neither value is
// an integer; neither is within ±1 of the truth.
//
// There is no extrapolation-free counter-increase in PromQL, so the exact count
// has to come from the access log: count_over_time over the same lines the Logs
// tab shows. That primitive already existed for host/path-filtered reads; the
// unfiltered read now uses it too. This test pins the whole routing table,
// because getting one cell wrong is how the bug came back.
func TestUnfilteredRequestCountsComeFromTheAccessLog(t *testing.T) {
	const promValue, lokiValue = 27.795666666666666, 25.0

	type call struct{ prom, loki *RequestMetricsRequest }
	newRouted := func() (*call, *Service) {
		seen := &call{}
		prom := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			seen.prom = &r
			return []MetricSeries{{Points: []MetricPoint{{Value: promValue}}}}, nil
		}
		loki := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			seen.loki = &r
			return []MetricSeries{{Points: []MetricPoint{{Value: lokiValue}}}}, nil
		}
		svc := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
		svc.RequestLogMetrics = loki
		return seen, svc
	}

	for _, tc := range []struct {
		name     string
		query    MetricQuery
		wantLoki bool
	}{
		// The finding itself: an unfiltered count must be the log's count.
		{"unfiltered http_requests", MetricQuery{App: "web", Metric: MetricHTTPRequests}, true},
		// A status breakdown is the shape the 6.67 capture used; both sources
		// speak the same group-by vocabulary, so routing must not depend on it.
		{"http_requests grouped by status", MetricQuery{App: "web", Metric: MetricHTTPRequests, GroupBy: "status"}, true},
		{"http_requests filtered by status", MetricQuery{App: "web", Metric: MetricHTTPRequests, StatusCodes: []string{"2xx"}}, true},
		// Percentiles come from the access log too (w4/605): Traefik's
		// histogram never counts a router series' first request, which a Free
		// service's wake always is.
		{"unfiltered http_latency", MetricQuery{App: "web", Metric: MetricHTTPLatency}, true},
		{"http_latency grouped by status", MetricQuery{App: "web", Metric: MetricHTTPLatency, GroupBy: "status"}, true},
		// Bandwidth has no per-request line to count.
		{"bandwidth", MetricQuery{App: "web", Metric: MetricBandwidth}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen, svc := newRouted()
			series, err := svc.Metrics(context.Background(), tc.query)
			if err != nil {
				t.Fatalf("Metrics: %v", err)
			}
			if tc.wantLoki {
				if seen.loki == nil {
					t.Fatal("read did not reach the access-log source")
				}
				if seen.prom != nil {
					t.Error("an exact count must not also hit the Traefik counter")
				}
				if got := series[0].Points[0].Value; got != lokiValue {
					t.Errorf("value = %v, want the access log's %v", got, lokiValue)
				}
				return
			}
			if seen.loki != nil {
				t.Fatalf("%s must not be served from the access log: %+v", tc.query.Metric, seen.loki)
			}
			if got := series[0].Points[0].Value; got != promValue {
				t.Errorf("value = %v, want Prometheus's %v", got, promValue)
			}
		})
	}

	// A static site has no per-App Service for Traefik's per-service counters to
	// name — w4/m113 worked around that with router-scoped selectors. The access
	// log has no such problem (its lines carry the App), so the exact-count path
	// must serve static sites too rather than falling back to the workaround.
	t.Run("static site", func(t *testing.T) {
		seen := &call{}
		prom := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			seen.prom = &r
			return nil, nil
		}
		loki := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			seen.loki = &r
			return []MetricSeries{{Points: []MetricPoint{{Value: lokiValue}}}}, nil
		}
		app := sampleApp("site")
		app.Spec.Type = appv1alpha1.TypeStaticSite
		svc := newService(nil, prom, app)
		svc.RequestLogMetrics = loki
		if _, err := svc.Metrics(context.Background(), MetricQuery{App: "site", Metric: MetricHTTPRequests}); err != nil {
			t.Fatalf("static-site request count: %v", err)
		}
		if seen.loki == nil || seen.prom != nil {
			t.Errorf("static-site count routing: loki=%v prom=%v", seen.loki != nil, seen.prom != nil)
		}
	})

	// Loki wired but failing must not blank a chart that works today: the
	// counter's approximation IS the pre-w4/m119 behavior, so falling back is
	// never worse than what it replaces. Unlike a host/path read, Prometheus
	// can answer this one.
	t.Run("access-log read fails", func(t *testing.T) {
		promHit := false
		prom := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
			promHit = true
			return []MetricSeries{{Points: []MetricPoint{{Value: promValue}}}}, nil
		}
		svc := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
		svc.RequestLogMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
			return nil, errors.New("loki unreachable")
		}
		series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests})
		if err != nil {
			t.Fatalf("a failing access-log read must fall back, not error: %v", err)
		}
		if !promHit || series[0].Points[0].Value != promValue {
			t.Errorf("fallback did not reach the counter: hit=%v series=%+v", promHit, series)
		}
	})

	// Traefik's counters count what a caching service's edge cache answered,
	// so its count and latency never fall back to them (w1/m1201). Bandwidth,
	// which counts those bytes, still reads them.
	t.Run("a caching service never reads the counter", func(t *testing.T) {
		app := sampleApp("web")
		app.Spec.Type, app.Spec.Tier = appv1alpha1.TypeWebService, "starter"
		app.Spec.CacheProfile = appv1alpha1.CacheProfileAll
		if !app.RunsEdgeCache() {
			t.Fatal("the fixture does not cache")
		}
		var read []string
		prom := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			read = append(read, r.Metric)
			return []MetricSeries{{Points: []MetricPoint{{Value: promValue}}}}, nil
		}
		svc := newService(nil, prom, app, podFor("web", webInst))
		for name, loki := range map[string]RequestMetricsSource{
			"no access-log source": nil,
			"access-log read fails": func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
				return nil, errors.New("loki unreachable")
			},
		} {
			svc.RequestLogMetrics = loki
			for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
				if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: metric}); !errors.Is(err, core.ErrLogStoreUnavailable) {
					t.Errorf("%s, %s = %v, want ErrLogStoreUnavailable", name, metric, err)
				}
			}
		}
		if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricBandwidth}); err != nil {
			t.Errorf("bandwidth = %v", err)
		}
		if !slices.Equal(read, []string{MetricBandwidth}) {
			t.Errorf("the counters served %v, want bandwidth alone", read)
		}
	})

	// A failing access-log latency read falls back to the histogram the
	// same way, rather than blanking Response Times.
	t.Run("access-log latency read fails", func(t *testing.T) {
		promHit := false
		prom := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
			promHit = r.Metric == MetricHTTPLatency
			return []MetricSeries{{Points: []MetricPoint{{Value: promValue}}}}, nil
		}
		svc := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
		svc.RequestLogMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
			return nil, errors.New("loki unreachable")
		}
		series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency})
		if err != nil {
			t.Fatalf("a failing access-log latency read must fall back, not error: %v", err)
		}
		if !promHit || series[0].Points[0].Value != promValue {
			t.Errorf("fallback did not reach the histogram: hit=%v series=%+v", promHit, series)
		}
	})

	// Loki unwired at all (BEX_LOKI_URL unset) keeps the counter path.
	t.Run("no access-log source", func(t *testing.T) {
		promHit := false
		prom := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
			promHit = true
			return []MetricSeries{{Points: []MetricPoint{{Value: promValue}}}}, nil
		}
		svc := newService(nil, prom, sampleApp("web"), podFor("web", webInst))
		if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests}); err != nil {
			t.Fatalf("Metrics: %v", err)
		}
		if !promHit {
			t.Error("with no access-log source the counter must still serve the count")
		}
	})
}

// TestRateLookbackIsFlooredAboveTheScrapeInterval is w4/214: the 30-minute
// preset's 15s step became the rate() lookback, equal to the 15s scrape
// interval, so CPU and response-time charts were empty or sparse for a busy,
// mature service. Rates floor their lookback at 60s; per-bucket counts keep
// the step, or one request would be counted in several buckets.
func TestRateLookbackIsFlooredAboveTheScrapeInterval(t *testing.T) {
	for _, tc := range []struct {
		res  time.Duration
		want string
	}{{15 * time.Second, "[60s]"}, {60 * time.Second, "[60s]"}, {300 * time.Second, "[300s]"}} {
		cpu := promResourceQueryFor(ResourceMetricsRangeRequest{Namespace: "default", App: "web", Metric: "cpu", Resolution: tc.res})
		lat := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPLatency, Resolution: tc.res, Quantile: 0.9})
		for name, q := range map[string]string{"cpu": cpu, "latency": lat} {
			if !strings.Contains(q, tc.want) {
				t.Errorf("%s at %s: query %q, want rate lookback %s", name, tc.res, q, tc.want)
			}
		}
	}
	count := promQueryFor(RequestMetricsRequest{Namespace: "default", App: "web", Routers: []string{"default-web-web-onbex-co@kubernetes"}, Metric: MetricHTTPRequests, Resolution: 15 * time.Second})
	if !strings.Contains(count, "[15s]") || strings.Contains(count, "[60s]") {
		t.Errorf("request counts must keep the 15s bucket window: %q", count)
	}
}

// An image-port service's Traefik series are labelled with the port its
// Service publishes (its image network), not the container default, so
// latency and filter values find them (w4/m243 t009).
func TestImagePortRequestMetricsUseThePublishedPort(t *testing.T) {
	var got RequestMetricsRequest
	app := sampleApp("nginx")
	app.Labels = map[string]string{core.LabelAppID: "srv-nginx"}
	app.Spec.Host = "nginx.onbex.co"
	app.Spec.Type, app.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: "nginx@sha256:x", Revision: "rev-1", PrimaryPort: 8080, Ports: []int32{8080}}
	svc := newService(nil, func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{}, nil
	}, app, ingressFor("nginx", "nginx", "nginx.onbex.co"))

	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "nginx", Metric: MetricHTTPLatency}); err != nil {
		t.Fatalf("http_latency: %v", err)
	}
	// Since w4/559 the read selects the App's routers, which name no port,
	// so the published port can no longer be read wrong there.
	if query := promQueryFor(got); !strings.Contains(query, `router=~"^(default-nginx-nginx-onbex-co@kubernetes|web-default-nginx-nginx-onbex-co@kubernetes)$"`) {
		t.Errorf("image-port latency query = %q, want the App's routers", query)
	}
}
