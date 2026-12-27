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
	"log"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The transfer meters (ADR112 D8): the object_storage_ingress_bytes and
// object_storage_egress_bytes readings, and the downloads billed as the
// workspace's egress_bytes. They are recorded on the request path, so they must
// cost one map write and never fail the request: bytes are summed in memory per
// workspace, meter and UTC hour (Tally), and a loop flushes the sums to
// usage_hourly, where they are added to the hour's row (every replica adds its
// own). A process that dies loses at most one flush interval, which is never
// billed; one that stops cleanly has to end RunMeter after its last stream.

// TransferFlushInterval is how often the in-memory sums reach usage_hourly.
const TransferFlushInterval = time.Minute

// maxPendingTransfers bounds the sums held while the database is unreachable:
// one entry per workspace, meter and hour. Past it new keys are dropped, which
// is the meter undercounting, never the request failing.
const maxPendingTransfers = 100_000

// UsageSink is where the transfer meters flush to. It adds a receipt's deltas
// once, however often they are sent. *store.PGStore implements it.
type UsageSink interface {
	AddObjectStorageUsage(ctx context.Context, receipt string, deltas []store.ObjectStorageUsageDelta) error
}

type transferKey struct {
	workspaceID, kind string
	window            time.Time
}

type transferMeter struct {
	sink UsageSink
	sums *Tally[transferKey]
}

func newTransferMeter(sink UsageSink) *transferMeter {
	return &transferMeter{sink: sink, sums: NewTally(maxPendingTransfers, func(ctx context.Context, receipt string, sums map[transferKey]int64) error {
		deltas := make([]store.ObjectStorageUsageDelta, 0, len(sums))
		for k, n := range sums {
			deltas = append(deltas, store.ObjectStorageUsageDelta{WorkspaceID: k.workspaceID, Kind: k.kind, Window: k.window, Quantity: n})
		}
		return sink.AddObjectStorageUsage(ctx, receipt, deltas)
	})}
}

// add counts n bytes of one meter for a workspace at time at.
func (m *transferMeter) add(workspaceID, kind string, n int64, at time.Time) {
	if workspaceID != "" {
		m.sums.Add(transferKey{workspaceID: workspaceID, kind: kind, window: at.UTC().Truncate(time.Hour)}, n)
	}
}

// SetUsageSink turns the transfer meters on: RecordIngress, RecordEgress and
// RecordDownload sum into memory, and RunMeter flushes the sums to sink. Without it they are no-ops,
// which is how tests and a deployment with no control-plane store run. Call it
// before the service takes requests.
func (s *Service) SetUsageSink(sink UsageSink) {
	if sink == nil {
		s.meter = nil
		return
	}
	s.meter = newTransferMeter(sink)
}

// RunMeter flushes the transfer meters every interval until ctx ends, then once
// more. What is recorded after that is lost, so a server ends ctx once its
// requests are done. It returns at once when no sink is set.
func (s *Service) RunMeter(ctx context.Context, interval time.Duration) {
	if s == nil || s.meter == nil {
		return
	}
	core.Poll(ctx, "object storage transfer meter", interval, s.meter.sums.Flush)
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.meter.sums.Flush(final); err != nil {
		log.Printf("object storage transfer meter: final flush: %v", err)
	}
}
