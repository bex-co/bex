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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type metricsAuditRows struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (a *metricsAuditRows) Record(_ context.Context, ev core.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

func (a *metricsAuditRows) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.events)
}

// TestMetricsVerbsAuthorizeBeforeJudgingTheirArguments pins w34-routine/188
// on the service verbs a caller other than the REST, GraphQL and MCP
// adapters reaches: an inverted window or a repeated output filter is judged
// after the resource is authorized, so a caller who may not read it reads
// the refusal, and one who may reads the 400. The adapters' order lives in
// openMetricRead, and testdata/refusals.golden pins it.
func TestMetricsVerbsAuthorizeBeforeJudgingTheirArguments(t *testing.T) {
	const (
		ownSrv = "srv-c185th5c2rvvnhbfilt0" // projectIDs["web"]
		ownPG  = "dpg-c185th5c2rvvnhbfiltg"
	)
	makeSvc := func(deny bool) *Service {
		svc, _ := projectFixture(t)
		db := sampleDatabase(ownPG, false)
		db.Labels = map[string]string{core.LabelTenant: "tea-a"}
		if err := svc.Client.Create(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		if deny {
			svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
		}
		return svc
	}
	caller := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	now := fixedClock()
	start, end := now, now.Add(-time.Hour)
	reads := map[string]func(*Service) error{
		"Metrics(inverted)": func(s *Service) error {
			_, err := s.Metrics(caller, MetricQuery{App: ownSrv, Metric: MetricCPU, Start: start, End: end})
			return err
		},
		"DatastoreMetrics(inverted)": func(s *Service) error {
			_, err := s.DatastoreMetrics(caller, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: ownPG, Metric: MetricDisk, Start: start, End: end})
			return err
		},
		"MetricsFilters(inverted+dup)": func(s *Service) error {
			_, err := s.MetricsFilters(caller, MetricsFiltersQuery{Resources: []string{ownSrv}, Start: start, End: end, OutputFilters: []string{"INSTANCE", "INSTANCE"}})
			return err
		},
		"PathFilterSuggestions(inverted)": func(s *Service) error {
			_, err := s.PathFilterSuggestions(caller, PathFilterSuggestionsQuery{Apps: []string{ownSrv}, Start: start, End: end})
			return err
		},
	}
	denied, open := makeSvc(true), makeSvc(false)
	for name, read := range reads {
		if err := read(denied); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("denied %s = %v, want ErrForbidden", name, err)
		}
		if err := read(open); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("authorized %s = %v, want the argument's 400", name, err)
		}
	}
}
