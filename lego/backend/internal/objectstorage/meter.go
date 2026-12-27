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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// RecordIngress adds bytes a workspace sent into object storage to its
// object_storage_ingress_bytes reading (ADR112 D8); PutObject calls it with
// the exact length of a completed put. It sums in memory and never fails or
// blocks the request; it does nothing until SetUsageSink turns the meters on.
func (s *Service) RecordIngress(ctx context.Context, workspaceID string, bytes int64) {
	s.record(workspaceID, store.UsageKindObjectStorageIngressBytes, bytes)
}

// RecordEgress adds bytes a workspace read out of object storage to its
// object_storage_egress_bytes reading (ADR112 D8), which the S3 surface's
// monthly egress budget is judged by and nothing bills: OpenObjectWith calls it
// with the bytes a get read, MintGet with the size of the object a GET URL was
// minted for, and a listing with its estimated response. Like RecordIngress it
// never fails the request.
func (s *Service) RecordEgress(ctx context.Context, workspaceID string, bytes int64) {
	s.record(workspaceID, store.UsageKindObjectStorageEgressBytes, bytes)
}

// RecordDownload adds the bytes of an object bex sent to a client to its
// workspace's outbound bandwidth, which is billed above the plan's allowance
// (ADR030 §14). Like RecordIngress it never fails the request. A download that
// bypasses bex, on a presigned URL, is counted by DownloadMeter instead.
func (s *Service) RecordDownload(ctx context.Context, workspaceID string, bytes int64) {
	s.record(workspaceID, store.UsageKindEgressBytes, bytes)
}

// RecordPublicDownloads adds one report of the public bucket gateway, the bytes
// it sent in an hour by workspace, to both the egress reading and the outbound
// bandwidth. The report is written before it returns, under the gateway's
// receipt, so a report the gateway sends again after losing the answer counts
// once, in the hour it was sent in.
func (s *Service) RecordPublicDownloads(ctx context.Context, receipt string, hour time.Time, bytes map[string]int64) error {
	if s == nil || s.meter == nil {
		return nil
	}
	deltas := make([]store.ObjectStorageUsageDelta, 0, 2*len(bytes))
	for workspaceID, n := range bytes {
		for _, kind := range []string{store.UsageKindObjectStorageEgressBytes, store.UsageKindEgressBytes} {
			deltas = append(deltas, store.ObjectStorageUsageDelta{WorkspaceID: workspaceID, Kind: kind, Window: hour, Quantity: n})
		}
	}
	return s.meter.sink.AddObjectStorageUsage(ctx, receipt, deltas)
}

func (s *Service) record(workspaceID, kind string, bytes int64) {
	if s != nil && s.meter != nil {
		s.meter.add(workspaceID, kind, bytes, time.Now())
	}
}
