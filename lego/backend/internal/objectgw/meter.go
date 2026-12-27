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

package objectgw

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// ReportInterval is how often the gateway tells bex-api what it sent. A gateway
// that dies loses at most this much, which is never billed (ADR112 D8).
const ReportInterval = time.Minute

// Reporter delivers the bytes a gateway sent in one hour to bex-api, which adds a
// receipt's counts once.
type Reporter interface {
	Report(ctx context.Context, receipt string, hour time.Time, bytes map[string]int64) error
}

// HTTPReporter posts the counts to bex-api's internal listener (verbs.go).
type HTTPReporter struct{ APIClient }

func (r *HTTPReporter) Report(ctx context.Context, receipt string, hour time.Time, counts map[string]int64) error {
	body, err := json.Marshal(EgressReport{Bytes: counts})
	if err != nil {
		return err
	}
	resp, err := r.do(ctx, http.MethodPost, EgressPath, body, http.Header{
		ReceiptHeader: {receipt}, HourHeader: {hour.UTC().Format(time.RFC3339)},
	})
	if err != nil {
		return err
	}
	defer drainClose(resp)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bex-api answered the report with status %d", resp.StatusCode)
	}
	return nil
}

// sentKey is one workspace's bytes of one UTC hour.
type sentKey struct {
	workspaceID string
	hour        time.Time
}

// Meter counts the bytes the gateway sends, per workspace and hour, and reports
// them. Counting costs one map write on the request path and never fails or
// blocks a request. What a failed report held is sent again, unchanged and under
// its receipt, before anything newer.
type Meter struct {
	sent *objectstorage.Tally[sentKey]
	now  func() time.Time
}

// NewMeter returns a meter that reports through r. It holds up to
// MaxReportWorkspaces workspaces and hours (bex-api unreachable for a long time);
// past that a new one is dropped: the meter undercounts, a request never fails.
func NewMeter(r Reporter) *Meter {
	report := func(ctx context.Context, receipt string, sums map[sentKey]int64) error {
		byHour := map[time.Time]map[string]int64{}
		for k, n := range sums {
			if byHour[k.hour] == nil {
				byHour[k.hour] = map[string]int64{}
			}
			byHour[k.hour][k.workspaceID] = n
		}
		for hour, counts := range byHour {
			// An hour bex-api has already added is skipped there when the batch
			// is sent again for another.
			if err := r.Report(ctx, fmt.Sprintf("%s.%d", receipt, hour.Unix()), hour, counts); err != nil {
				return err
			}
		}
		return nil
	}
	return &Meter{sent: objectstorage.NewTally(MaxReportWorkspaces, report), now: time.Now}
}

// Add counts n bytes sent for a workspace.
func (m *Meter) Add(workspaceID string, n int64) {
	if m != nil && workspaceID != "" {
		m.sent.Add(sentKey{workspaceID, m.now().UTC().Truncate(time.Hour)}, n)
	}
}

// Flush reports what has been counted since the last successful flush.
func (m *Meter) Flush(ctx context.Context) error { return m.sent.Flush(ctx) }

// Run flushes every interval until ctx ends. It does not flush on the way out:
// the process does that once its server has drained (cmd/objectgw), when the
// last responses have been counted.
func (m *Meter) Run(ctx context.Context, interval time.Duration) {
	core.Poll(ctx, "object gateway egress report", interval, m.Flush)
}
