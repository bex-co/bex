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

package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// ObjectStorageDownload is one presigned download an access log records.
type ObjectStorageDownload struct {
	WorkspaceID string
	// RequestID is the object store's own id of the request, unique in a region.
	RequestID string
	At        time.Time
	Bytes     int64
}

// RecordObjectStorageDownloads adds the downloads an access log records to their
// workspaces' outbound bandwidth, in one transaction, and returns the bytes it
// added. A request already counted adds nothing, so a log file can be read again
// and a request can be in two files. Neither does a download made before
// downloads began to bill, or whose month has closed (downloadWindow).
func (s *PGStore) RecordObjectStorageDownloads(ctx context.Context, region string, downloads []ObjectStorageDownload, now time.Time) (added int64, err error) {
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		added = 0
		began, err := downloadsBeganTx(ctx, tx)
		if err != nil {
			return err
		}
		byReceipt := make(map[string]ObjectStorageUsageDelta, len(downloads))
		for _, d := range downloads {
			window, ok := downloadWindow(d.At, now)
			if !ok || d.At.Before(began) || d.RequestID == "" || d.Bytes <= 0 {
				continue
			}
			byReceipt[requestReceipt(region, d.RequestID)] = ObjectStorageUsageDelta{
				WorkspaceID: d.WorkspaceID, Kind: UsageKindEgressBytes, Window: window, Quantity: d.Bytes,
			}
		}
		fresh, err := takeObjectStorageReceipts(ctx, tx, slices.Sorted(maps.Keys(byReceipt)))
		if err != nil {
			return err
		}
		type hour struct {
			workspaceID string
			window      time.Time
		}
		sums := map[hour]int64{}
		for _, r := range fresh {
			d := byReceipt[r]
			sums[hour{d.WorkspaceID, d.Window}] += d.Quantity
			added += d.Quantity
		}
		deltas := make([]ObjectStorageUsageDelta, 0, len(sums))
		for h, n := range sums {
			deltas = append(deltas, ObjectStorageUsageDelta{WorkspaceID: h.workspaceID, Kind: UsageKindEgressBytes, Window: h.window, Quantity: n})
		}
		return addObjectStorageDeltasTx(ctx, tx, deltas)
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// downloadsBeganTx is when object storage downloads began to bill (0465).
func downloadsBeganTx(ctx context.Context, tx pgx.Tx) (began time.Time, err error) {
	if err := tx.QueryRow(ctx, `SELECT started_at FROM object_storage_download_meter`).Scan(&began); err != nil {
		return time.Time{}, fmt.Errorf("when downloads began to bill: %w", err)
	}
	return began.UTC(), nil
}

// A receipt is a meter's batch or a request an access log names; the prefixes
// keep the two apart in one table.
func batchReceipt(receipt string) string             { return "batch:" + receipt }
func requestReceipt(region, requestID string) string { return "request:" + region + ":" + requestID }

// downloadWindow is the usage hour a download made at at counts in: its own,
// while that hour cannot have been exported yet, and the open one after that.
// A download whose month has closed by then counts nowhere (ok false): the next
// month's allowance is not its to use, nor the next month's bill.
func downloadWindow(at, now time.Time) (window time.Time, ok bool) {
	window, open := at.UTC().Truncate(time.Hour), now.UTC().Truncate(time.Hour)
	if window.After(open) {
		window = open // the object store's clock runs ahead
	}
	if !window.Before(UsageSettledBefore(now)) {
		return window, true
	}
	return open, MonthStartUTC(window).Equal(MonthStartUTC(open))
}

// takeObjectStorageReceipts records ids as added and returns the ones that were
// not before. Another transaction holding one of them is waited for, so of two
// that add the same thing one finds it taken.
func takeObjectStorageReceipts(ctx context.Context, tx pgx.Tx, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		INSERT INTO object_storage_usage_receipts (id) SELECT unnest($1::text[])
		ON CONFLICT (id) DO NOTHING RETURNING id`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// PruneObjectStorageReceipts forgets what was added before the given time. The
// caller keeps receipts longer than anything can still be sent or read again
// (objectstorage.receiptLife).
func (s *PGStore) PruneObjectStorageReceipts(ctx context.Context, before time.Time) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM object_storage_usage_receipts WHERE added_at < $1`, before.UTC())
	return err
}

// downloadReadingHidden is the SQL predicate that holds for the object storage
// egress reading from the hour (or, for a compacted month, the month) downloads
// began to bill as egress_bytes: the same download would otherwise show twice.
// unit is "hour" or "month", and at the start of the row's.
func downloadReadingHidden(kind, at, unit string) string {
	return `(` + kind + ` = '` + UsageKindObjectStorageEgressBytes + `' AND ` + at + ` >= (
				SELECT date_trunc('` + unit + `', odm.started_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' FROM object_storage_download_meter odm))`
}
