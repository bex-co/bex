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
	"sync"
	"testing"
	"time"
)

// meetingPoint is two reads that each wait for the other to have been sent:
// they both answer only when they are in flight together.
type meetingPoint struct {
	usage, limit chan struct{}
	once         [2]sync.Once
}

func newMeetingPoint() *meetingPoint {
	return &meetingPoint{usage: make(chan struct{}), limit: make(chan struct{})}
}

// arrive marks one side sent and waits for the other, failing after a
// second, which is how a read sent only after the other answered ends.
func (m *meetingPoint) arrive(ctx context.Context, mine, theirs chan struct{}, i int) error {
	m.once[i].Do(func() { close(mine) })
	select {
	case <-theirs:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return errors.New("the other query was not in flight")
	}
}

// w22/m1222/t003: a percentage read sends its usage and limit queries to
// Prometheus together, so it pays one round trip instead of two. Each fake
// source answers only once the other has been called.
func TestPercentageReadSendsUsageAndLimitTogether(t *testing.T) {
	// 0.4 of 0.5 CPU and 0.5 of 1; 384Mi of 512Mi and 512Mi of 1Gi.
	for metric, want := range map[string][2]float64{MetricCPU: {80, 50}, MetricMemory: {75, 50}} {
		meet := newMeetingPoint()
		svc := mixedLimitService()
		usage := svc.ResourceMetricsRange
		svc.ResourceMetricsRange = func(ctx context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
			if err := meet.arrive(ctx, meet.usage, meet.limit, 0); err != nil {
				return nil, err
			}
			return usage(ctx, req)
		}
		svc.ResourceLimitRange = func(ctx context.Context, req ResourceLimitRangeRequest) ([]MetricSeries, error) {
			if err := meet.arrive(ctx, meet.limit, meet.usage, 1); err != nil {
				return nil, err
			}
			return []MetricSeries{
				limitSeries(mixedPodA, MetricPoint{Timestamp: mixedTS, Value: map[string]float64{MetricCPU: 0.5, MetricMemory: 512 << 20}[metric]}),
				limitSeries(mixedPodB, MetricPoint{Timestamp: mixedTS, Value: map[string]float64{MetricCPU: 1, MetricMemory: 1 << 30}[metric]}),
			}, nil
		}
		series := mustMetrics(t, svc, MetricQuery{App: "web", Metric: metric, Percentage: true})
		got := map[float64]bool{}
		for _, s := range series {
			got[s.Points[0].Value] = true
		}
		if len(series) != 2 || !got[want[0]] || !got[want[1]] {
			t.Errorf("%s percentage = %+v, want %v%%", metric, series, want)
		}
	}
}

// Sent together, either query's error still fails the read, and a usage read
// with nothing to divide answers empty whatever the limit read did.
func TestPercentageReadInFlightErrors(t *testing.T) {
	boom := errors.New("prometheus unavailable")
	limitsFail := func(svc *Service) {
		svc.ResourceLimitRange = func(context.Context, ResourceLimitRangeRequest) ([]MetricSeries, error) { return nil, boom }
	}
	svc := mixedLimitService()
	limitsFail(svc)
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Percentage: true}); !errors.Is(err, boom) {
		t.Errorf("limit error = %v, want it to fail the read", err)
	}

	svc = mixedLimitService()
	svc.ResourceMetricsRange = func(context.Context, ResourceMetricsRangeRequest) ([]MetricSeries, error) { return nil, boom }
	limitCancelled := make(chan error, 1)
	svc.ResourceLimitRange = func(ctx context.Context, _ ResourceLimitRangeRequest) ([]MetricSeries, error) {
		err := errors.New("never cancelled")
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(time.Second):
		}
		limitCancelled <- err
		return nil, err
	}
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Percentage: true}); !errors.Is(err, boom) {
		t.Errorf("usage error = %v, want it to fail the read", err)
	}
	select {
	case err := <-limitCancelled:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("abandoned limit read ended with %v, want it cancelled", err)
		}
	default:
		t.Error("the read returned while its limit query was still running")
	}

	svc = mixedLimitService()
	svc.ResourceMetricsRange = func(context.Context, ResourceMetricsRangeRequest) ([]MetricSeries, error) { return nil, nil }
	limitsFail(svc)
	if series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Percentage: true}); err != nil || len(series) != 0 {
		t.Errorf("no usage = %+v, %v, want an empty answer", series, err)
	}
}

// A datastore's percentage read sends its limit query with its usage query
// too.
func TestDatastorePercentageReadSendsUsageAndLimitTogether(t *testing.T) {
	const pgID = "dpg-c185th5c2rvvnhbfiltg"
	const ts = "2026-10-17T00:00:00Z"
	meet := newMeetingPoint()
	svc := newService(nil, nil, sampleDatabase(pgID, true))
	svc.DatastoreResource = func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		value := 0.25
		if req.Metric == MetricCPULimit {
			if err := meet.arrive(ctx, meet.limit, meet.usage, 1); err != nil {
				return nil, err
			}
			value = 0.5
		} else if err := meet.arrive(ctx, meet.usage, meet.limit, 0); err != nil {
			return nil, err
		}
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Points: []MetricPoint{{Timestamp: ts, Value: value}}}}, nil
	}
	series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: pgID, Metric: MetricCPU, Percentage: true})
	if err != nil || len(series) != 1 || !closeTo(series[0].Points[0].Value, 50) {
		t.Fatalf("Postgres CPU percentage = %+v, %v, want 50%%", series, err)
	}
}
