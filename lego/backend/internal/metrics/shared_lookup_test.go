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
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	gqlerrors "github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	sharedLookupID     = "srv-d0000000000000000001"
	sharedLookupTenant = "tea-d0000000000000000001"
	// chartReads is how many chart reads a service's Metrics page sends at
	// once (w22/118).
	chartReads = 12
)

// countingChecker allows every relation on one workspace object and counts
// the checks it is asked.
type countingChecker struct {
	allow  string
	checks atomic.Int32
}

func (c *countingChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	c.checks.Add(1)
	return object == c.allow, nil
}

// lookupFixture is a metrics service whose client counts the cluster-wide
// Lists of Apps by srv- id and holds each one until burst of them have
// arrived or half a second has passed, so reads that do not share a List all
// reach the API server while the first is still in flight.
type lookupFixture struct {
	svc   *Service
	authz *countingChecker
	audit *metricsAuditRows
	lists atomic.Int32
}

func newLookupFixture(t *testing.T, app *appv1alpha1.App, allow string) *lookupFixture {
	return newBurstLookupFixture(t, app, allow, chartReads)
}

func newBurstLookupFixture(t *testing.T, app *appv1alpha1.App, allow string, burst int32) *lookupFixture {
	t.Helper()
	f := &lookupFixture{authz: &countingChecker{allow: allow}, audit: &metricsAuditRows{}}
	release := make(chan struct{})
	var releaseOnce sync.Once
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(app, podFor(app.Name, webInst)).
		WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			lo := (&client.ListOptions{}).ApplyOptions(opts)
			if _, apps := list.(*appv1alpha1.AppList); apps && lo.LabelSelector != nil && strings.Contains(lo.LabelSelector.String(), core.LabelAppID) {
				if f.lists.Add(1) == burst {
					releaseOnce.Do(func() { close(release) })
				}
				select {
				case <-release:
				case <-time.After(500 * time.Millisecond):
				}
			}
			return c.List(ctx, list, opts...)
		}}).Build()
	f.svc = &Service{
		Base: &core.Base{Client: cl, Namespace: "default", Clock: fixedClock, Authz: f.authz, Audit: f.audit},
		// A fresh answer per read, as Prometheus gives: reads label their own.
		ResourceMetricsRange: func(context.Context, ResourceMetricsRangeRequest) ([]MetricSeries, error) {
			return []MetricSeries{twoPoints(webInst, 0.1, 0.2)}, nil
		},
	}
	return f
}

func lookupApp() *appv1alpha1.App {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: sharedLookupID, core.LabelTenant: sharedLookupTenant}
	return app
}

// readAtOnce sends n CPU reads of the service together and returns their
// errors.
func (f *lookupFixture) readAtOnce(n int) []error {
	return atOnce(n, func(ctx context.Context, _ int) error {
		_, err := f.svc.Metrics(ctx, MetricQuery{App: sharedLookupID, Metric: MetricCPU})
		return err
	})
}

// gqlReadAtOnce sends n chart reads of the service together through the
// GraphQL metrics field, as the dashboard's Metrics page sends them, CPU and
// memory in turn, and returns their errors.
func (f *lookupFixture) gqlReadAtOnce(t *testing.T, n int) []error {
	t.Helper()
	schema, err := gqlSchema(f.svc)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"CPU", "MEMORY"}
	return atOnce(n, func(ctx context.Context, i int) error {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: dashboardMetricsQuery,
			VariableValues: map[string]any{"query": map[string]any{
				"filters": []any{map[string]any{"field": "RESOURCE", "values": []any{sharedLookupID}}}, "name": names[i%len(names)], "resolution": 30,
			}}})
		if len(res.Errors) == 0 {
			return nil
		}
		if wrapped, ok := res.Errors[0].OriginalError().(*gqlerrors.Error); ok && wrapped.OriginalError != nil {
			return wrapped.OriginalError
		}
		return res.Errors[0]
	})
}

// atOnce runs n reads together as one signed-in caller and returns their
// errors.
func atOnce(n int, read func(ctx context.Context, i int) error) []error {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = read(ctx, i) })
	}
	wg.Wait()
	return errs
}

// w22/m1222/t004: a Metrics page's chart reads of one service, in flight
// together, find it with one List of Apps, where each sent its own (11 to
// 14 ms alone on production and up to 163 ms in that burst). Each read still
// runs its own authorization check and leaves its own audit row.
func TestChartReadsOfOneServiceShareOneLookup(t *testing.T) {
	single := newLookupFixture(t, lookupApp(), core.DefaultWorkspace)
	if errs := single.readAtOnce(1); errs[0] != nil {
		t.Fatalf("one read: %v", errs[0])
	}
	checksPerRead, rowsPerRead := single.authz.checks.Load(), single.audit.count()
	if checksPerRead == 0 {
		t.Fatal("a read ran no authorization check")
	}

	f := newLookupFixture(t, lookupApp(), core.DefaultWorkspace)
	for i, err := range f.readAtOnce(chartReads) {
		if err != nil {
			t.Errorf("read %d: %v", i, err)
		}
	}
	if got := f.lists.Load(); got != 1 {
		t.Errorf("%d reads at once sent %d Lists of Apps, want 1", chartReads, got)
	}
	if got, want := f.authz.checks.Load(), chartReads*checksPerRead; got != want {
		t.Errorf("%d reads at once ran %d authorization checks, want %d", chartReads, got, want)
	}
	if got, want := f.audit.count(), chartReads*rowsPerRead; got != want {
		t.Errorf("%d reads at once left %d audit rows, want %d", chartReads, got, want)
	}
}

// Sharing the lookup changes no answer: a caller with no access is refused
// on every read, each with its own denied row, and a service whose delete
// was accepted answers as not found on every read.
func TestSharedLookupStillRefusesAndHidesDeletion(t *testing.T) {
	denied := newLookupFixture(t, lookupApp(), core.WorkspaceObject("tea-someone-else"))
	for i, err := range denied.readAtOnce(chartReads) {
		if !errors.Is(err, core.ErrForbidden) {
			t.Errorf("denied read %d = %v, want ErrForbidden", i, err)
		}
	}
	if got := denied.audit.count(); got < chartReads {
		t.Errorf("%d denied reads left %d audit rows, want one each", chartReads, got)
	}

	gone := newLookupFixture(t, deleting(lookupApp()), core.DefaultWorkspace)
	for i, err := range gone.readAtOnce(chartReads) {
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("read %d of a deleting service = %v, want ErrNotFound", i, err)
		}
	}
	if got := gone.lists.Load(); got != 1 {
		t.Errorf("%d reads of a deleting service sent %d Lists, want 1", chartReads, got)
	}
}

// w22/m1223/t001: the dashboard's chart reads of one service, sent together
// through the GraphQL metrics field, find it with one List of Apps between
// them. Each read authorized the service it names on a List of its own and
// then read its series on a second, which only the second was shared, so a
// page's burst sent 13. Each read still runs the authorization checks and
// leaves the audit rows a read alone does.
func TestGraphQLChartReadsOfOneServiceShareOneLookup(t *testing.T) {
	single := newBurstLookupFixture(t, lookupApp(), core.DefaultWorkspace, 1)
	if errs := single.gqlReadAtOnce(t, 1); errs[0] != nil {
		t.Fatalf("one read: %v", errs[0])
	}
	if got := single.lists.Load(); got != 1 {
		t.Errorf("one GraphQL read sent %d Lists of Apps, want 1", got)
	}
	checksPerRead, rowsPerRead := single.authz.checks.Load(), single.audit.count()
	if checksPerRead == 0 {
		t.Fatal("a read ran no authorization check")
	}

	f := newLookupFixture(t, lookupApp(), core.DefaultWorkspace)
	for i, err := range f.gqlReadAtOnce(t, chartReads) {
		if err != nil {
			t.Errorf("read %d: %v", i, err)
		}
	}
	if got := f.lists.Load(); got != 1 {
		t.Errorf("%d GraphQL reads at once sent %d Lists of Apps, want 1", chartReads, got)
	}
	if got, want := f.authz.checks.Load(), chartReads*checksPerRead; got != want {
		t.Errorf("%d GraphQL reads at once ran %d authorization checks, want %d", chartReads, got, want)
	}
	if got, want := f.audit.count(), chartReads*rowsPerRead; got != want {
		t.Errorf("%d GraphQL reads at once left %d audit rows, want %d", chartReads, got, want)
	}
}

// Listing once per read changes no GraphQL answer: a caller with no access is
// refused on every read, each with its own denied row, and a service whose
// delete was accepted answers as not found on every read.
func TestGraphQLSharedLookupStillRefusesAndHidesDeletion(t *testing.T) {
	denied := newLookupFixture(t, lookupApp(), core.WorkspaceObject("tea-someone-else"))
	for i, err := range denied.gqlReadAtOnce(t, chartReads) {
		if !errors.Is(err, core.ErrForbidden) {
			t.Errorf("denied read %d = %v, want ErrForbidden", i, err)
		}
	}
	if got := denied.audit.count(); got < chartReads {
		t.Errorf("%d denied reads left %d audit rows, want one each", chartReads, got)
	}

	gone := newLookupFixture(t, deleting(lookupApp()), core.DefaultWorkspace)
	for i, err := range gone.gqlReadAtOnce(t, chartReads) {
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("read %d of a deleting service = %v, want ErrNotFound", i, err)
		}
	}
	if got := gone.lists.Load(); got != 1 {
		t.Errorf("%d reads of a deleting service sent %d Lists, want 1", chartReads, got)
	}
}

// One REST read and one MCP read of a service, of two metrics, each find it
// with one List of Apps.
func TestRESTAndMCPReadsOfAServiceListItOnce(t *testing.T) {
	rest := newBurstLookupFixture(t, lookupApp(), core.DefaultWorkspace, 1)
	mux := http.NewServeMux()
	rest.svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/metrics/cpu?resource="+sharedLookupID, nil)
	mux.ServeHTTP(rec, req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "u", Method: core.MethodSession})))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/metrics/cpu = %d %s", rec.Code, rec.Body)
	}
	if got := rest.lists.Load(); got != 1 {
		t.Errorf("one REST read sent %d Lists of Apps, want 1", got)
	}

	mcpRead := newBurstLookupFixture(t, lookupApp(), core.DefaultWorkspace, 1)
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	mcpRead.svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession}), serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": sharedLookupID, "metricTypes": []string{MetricCPU, MetricMemory},
	}})
	if err != nil || result.IsError {
		t.Fatalf("get_metrics = %v, %s", err, rendertest.MCPText(t, result))
	}
	if got := mcpRead.lists.Load(); got != 1 {
		t.Errorf("one MCP read of two metrics sent %d Lists of Apps, want 1", got)
	}
}
