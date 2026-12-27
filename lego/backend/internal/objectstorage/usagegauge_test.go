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

package objectstorage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type stubTotals struct {
	egress, stored       int64
	egressErr, storedErr error
	since                []time.Time
}

func (s *stubTotals) ObjectStorageEgressSince(_ context.Context, since time.Time) (int64, error) {
	s.since = append(s.since, since)
	return s.egress, s.egressErr
}

func (s *stubTotals) ObjectStorageLargestRegionBytes(context.Context) (int64, error) {
	return s.stored, s.storedErr
}

func TestTheEgressGaugeReadsTheCurrentUTCMonth(t *testing.T) {
	reg := prometheus.NewRegistry()
	usage := &stubTotals{egress: 123_456_789}
	m := NewUsageMonitor(reg, usage)
	// 23:30 on the last day of November in Honolulu is already December in UTC.
	honolulu := time.FixedZone("HST", -10*3600)
	m.now = func() time.Time { return time.Date(2026, 11, 30, 23, 30, 0, 0, honolulu) }
	if err := m.publish(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !usage.since[0].Equal(want) {
		t.Errorf("read since %s, want %s: the month is UTC's, as usage_hourly's windows are", usage.since[0], want)
	}
	if got := testutil.ToFloat64(m.egress); got != 123_456_789 {
		t.Errorf("gauge = %v", got)
	}
	// The series name is the one the alert and the panel read.
	if n, err := testutil.GatherAndCount(reg, "bex_usage_object_storage_egress_month_bytes"); err != nil || n != 1 {
		t.Errorf("the registry holds %d series named bex_usage_object_storage_egress_month_bytes, %v", n, err)
	}
	// A failed read keeps the last value: the alert prefers a stale total to none.
	usage.egressErr = errors.New("database is away")
	usage.egress = 1
	if err := m.publish(t.Context()); err == nil {
		t.Error("a failed read should be reported to the loop")
	}
	if got := testutil.ToFloat64(m.egress); got != 123_456_789 {
		t.Errorf("after a failed read the gauge = %v, want the last value", got)
	}
}

// The alert past 110% reads a ratio, 1 being the cap; one total that cannot be
// read does not hold the other back.
func TestTheFullestRegionIsAShareOfTheCap(t *testing.T) {
	reg := prometheus.NewRegistry()
	usage := &stubTotals{stored: MaxWorkspaceBytes * 5 / 4, egressErr: errors.New("the meters are away")}
	m := NewUsageMonitor(reg, usage)
	if err := m.publish(t.Context()); err == nil {
		t.Error("a failed read should be reported to the loop")
	}
	if got := testutil.ToFloat64(m.fullest); got != 1.25 {
		t.Errorf("a region storing 125 GB of its 100 reads %v, want 1.25", got)
	}
	if n, err := testutil.GatherAndCount(reg, "bex_usage_object_storage_largest_region_cap_ratio"); err != nil || n != 1 {
		t.Errorf("the registry holds %d series named bex_usage_object_storage_largest_region_cap_ratio, %v", n, err)
	}
	usage.stored, usage.storedErr = 0, errors.New("database is away")
	if err := m.publish(t.Context()); err == nil || testutil.ToFloat64(m.fullest) != 1.25 {
		t.Errorf("after a failed read (%v) the gauge = %v, want the last value", err, testutil.ToFloat64(m.fullest))
	}
}

func TestTheEgressGaugeHasAHelpTextThatSaysWhatItCounts(t *testing.T) {
	reg := prometheus.NewRegistry()
	NewUsageMonitor(reg, &stubTotals{})
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != "bex_usage_object_storage_egress_month_bytes" {
			continue
		}
		if help := f.GetHelp(); !strings.Contains(help, "month") || !strings.Contains(help, "Wasabi") {
			t.Errorf("help = %q", help)
		}
		return
	}
	t.Error("the egress gauge is not registered")
}
