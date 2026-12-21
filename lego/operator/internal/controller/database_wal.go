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

package controller

import (
	"fmt"
	"strconv"

	"github.com/bex-co/bex/lego/types/tiers"
)

// The WAL a database keeps follows its storage (w6/m735, w6/200; docs/ADR009
// § WAL follows the storage size). On a bounded filesystem PostgreSQL's 1 GB
// max_wal_size and CloudNativePG's 512 MB wal_keep_size held pg_wal at
// ~480 MB of a 1 GB database, so its writes failed at ~400 MB of data
// (w6/m729 t005). All three settings reload without a restart.
const (
	paramWALKeepSize = "wal_keep_size"
	paramMaxWALSize  = "max_wal_size"
	paramMinWALSize  = "min_wal_size"
)

const (
	// renderMaxWALSizeMB is the max_wal_size a 1 GB Render database runs, with
	// no wal_keep_size and PostgreSQL's 80 MB min_wal_size
	// (docs/render-artifacts/postgres-wal-settings.md, read 2026-12-01). It
	// is the least any bex database runs.
	renderMaxWALSizeMB = 128
	// walMBPerStorageGB sizes max_wal_size above that, below the read-replica
	// floor: a sixteenth of the storage, 320 MB on a 5 GB database. Render's
	// 5 GB value is unread (w6/200).
	walMBPerStorageGB = 64
	// From the floor up the values are the ones every database ran before:
	// CloudNativePG's wal_keep_size, PostgreSQL's max_wal_size and
	// min_wal_size. No size runs more.
	walKeepSizeMB = 512
	walMaxSizeMB  = 1024
	walMinSizeMB  = 80
)

// walSizeParameters is the WAL a database of storageGB keeps.
//
// Below tiers.PostgresReadReplicaMinStorageGB nothing streams from the
// database without a replication slot: read replicas, logical replication
// and high availability (its ≥1-CPU plans' floor) all start at 10 GB, and an
// HA standby is fed by its CloudNativePG slot anyway. So wal_keep_size is 0,
// as on Render, and a paid database's archive still holds every segment until
// the Barman Cloud plugin has shipped it. max_wal_size is Render's 128 MB, or
// a sixteenth of the storage where that is more, and min_wal_size
// PostgreSQL's 80 MB, below it as CloudNativePG's admission requires.
//
// From 10 GB a read replica streams without a slot and needs wal_keep_size
// of WAL to catch up after a pause, so the database keeps the values it ran
// before.
func walSizeParameters(storageGB int32) map[string]any {
	if storageGB >= tiers.PostgresReadReplicaMinStorageGB {
		return map[string]any{
			paramWALKeepSize: megabytes(walKeepSizeMB),
			paramMaxWALSize:  megabytes(walMaxSizeMB),
			paramMinWALSize:  megabytes(walMinSizeMB),
		}
	}
	return map[string]any{
		paramWALKeepSize: "0",
		paramMaxWALSize:  megabytes(max(renderMaxWALSizeMB, int64(storageGB)*walMBPerStorageGB)),
		paramMinWALSize:  megabytes(walMinSizeMB),
	}
}

// walParameter reports whether name, already folded to lower case, is one
// of the WAL settings the operator owns, the sizes and the compression: a
// legacy declared value of any spelling gives way to it.
func walParameter(name string) bool {
	return name == paramWALKeepSize || name == paramMaxWALSize || name == paramMinWALSize || name == paramWALCompression
}

// The WAL compresses its full-page images with lz4 on PostgreSQL 15 and
// later, as Render's does (w6/293): its 17.12 reference database reads lz4
// from the configuration file (docs/render-artifacts/postgres-wal-settings.md,
// 2026-12-21), as render.com/docs/postgresql-upgrading said on 2026-12-14.
// 13 and 14 keep PostgreSQL's off, as Render's do: their wal_compression is
// on or off, and a server given lz4 does not start. The setting reloads
// without a restart, so a running database takes it on its next reconcile.
const (
	paramWALCompression    = "wal_compression"
	walCompressionMethod   = "lz4"
	walCompressionMinMajor = 15
)

// walCompressionParameters is the WAL compression a server of major runs:
// nothing below 15, or for an unknown major, where PostgreSQL's off holds.
func walCompressionParameters(major string) map[string]any {
	if n, _ := strconv.Atoi(major); n < walCompressionMinMajor {
		return nil
	}
	return map[string]any{paramWALCompression: walCompressionMethod}
}

func megabytes(mb int64) string { return fmt.Sprintf("%dMB", mb) }
