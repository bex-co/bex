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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
// Lists of Apps by srv- id and holds each one until chartReads of them have
// arrived or half a second has passed, so reads that do not share a List all
// reach the API server while the first is still in flight.
type lookupFixture struct {
	svc   *Service
	authz *countingChecker
	audit *metricsAuditRows
	lists atomic.Int32
}

func newLookupFixture(t *testing.T, app *appv1alpha1.App, allow string) *lookupFixture {
	t.Helper()
	f := &lookupFixture{authz: &countingChecker{allow: allow}, audit: &metricsAuditRows{}}
	release := make(chan struct{})
	var releaseOnce sync.Once
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(app, podFor(app.Name, webInst)).
		WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			lo := (&client.ListOptions{}).ApplyOptions(opts)
			if _, apps := list.(*appv1alpha1.AppList); apps && lo.LabelSelector != nil && strings.Contains(lo.LabelSelector.String(), core.LabelAppID) {
				if f.lists.Add(1) == chartReads {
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
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, errs[i] = f.svc.Metrics(ctx, MetricQuery{App: sharedLookupID, Metric: MetricCPU})
		})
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
