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

package sfsstore

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sys/unix"
)

var (
	workspaceUsedDesc = prometheus.NewDesc("bex_sfs_workspace_used_bytes",
		"Bytes a workspace's shared filesystems use in the store, deleted ones not yet emptied included (ADR104 § Shared filesystems; not billed).",
		[]string{"workspace"}, nil)
	workspaceUsedInodesDesc = prometheus.NewDesc("bex_sfs_workspace_used_inodes",
		"Files and directories a workspace's shared filesystems hold in the store, deleted ones not yet emptied included.",
		[]string{"workspace"}, nil)
	storeCapacityDesc = prometheus.NewDesc("bex_sfs_store_capacity_bytes",
		"Size of the shared-filesystem store's filesystem.", nil, nil)
	storeAvailableDesc = prometheus.NewDesc("bex_sfs_store_available_bytes",
		"Bytes still free in the shared-filesystem store's filesystem.", nil, nil)
	storeInodesDesc = prometheus.NewDesc("bex_sfs_store_inodes",
		"Files and directories the shared-filesystem store's filesystem can hold.", nil, nil)
	storeInodesFreeDesc = prometheus.NewDesc("bex_sfs_store_inodes_free",
		"Files and directories the shared-filesystem store's filesystem can still take.", nil, nil)
	trashEntriesDesc = prometheus.NewDesc("bex_sfs_trash_entries",
		"Deleted shared filesystems whose files are not all removed yet.", nil, nil)
	trashOldestDesc = prometheus.NewDesc("bex_sfs_trash_oldest_seconds",
		"Time since the oldest of them was deleted; 0 with none.", nil, nil)
	trashErrorsDesc = prometheus.NewDesc("bex_sfs_trash_errors_total",
		"Attempts to remove a deleted shared filesystem's files that failed; each is repeated.", nil, nil)
	rebalanceErrorsDesc = prometheus.NewDesc("bex_sfs_rebalance_errors_total",
		"Shared-filesystem limit passes that failed: the periodic pass, per workspace or over the store's root, and the pass after a filesystem's delete.", nil, nil)
)

// NewCollector exports the store's gauges, read at scrape time: the bytes and
// the files of each workspace present (a deleted workspace's series go once the
// trash is rid of it), the store filesystem's capacity and what is free of it,
// the trash, and the error counts.
func NewCollector(s *Store) prometheus.Collector {
	return collector{store: s}
}

type collector struct {
	store *Store
}

func (collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- workspaceUsedDesc
	ch <- workspaceUsedInodesDesc
	ch <- storeCapacityDesc
	ch <- storeAvailableDesc
	ch <- storeInodesDesc
	ch <- storeInodesFreeDesc
	ch <- trashEntriesDesc
	ch <- trashOldestDesc
	ch <- trashErrorsDesc
	ch <- rebalanceErrorsDesc
}

func (c collector) Collect(ch chan<- prometheus.Metric) {
	if usage, err := c.store.holders(); err != nil {
		ch <- prometheus.NewInvalidMetric(workspaceUsedDesc, err)
	} else {
		for _, u := range usage {
			ch <- prometheus.MustNewConstMetric(workspaceUsedDesc, prometheus.GaugeValue, float64(u.UsedBytes), u.WorkspaceID)
			ch <- prometheus.MustNewConstMetric(workspaceUsedInodesDesc, prometheus.GaugeValue, float64(u.UsedFiles), u.WorkspaceID)
		}
	}
	var st unix.Statfs_t
	if err := unix.Statfs(c.store.cfg.Root, &st); err != nil {
		ch <- prometheus.NewInvalidMetric(storeCapacityDesc, err)
	} else {
		// f_bsize is the block size f_blocks counts in on XFS (and on the
		// filesystems a --quota=none store sits on).
		blockSize := float64(st.Bsize)
		ch <- prometheus.MustNewConstMetric(storeCapacityDesc, prometheus.GaugeValue, float64(st.Blocks)*blockSize)
		ch <- prometheus.MustNewConstMetric(storeAvailableDesc, prometheus.GaugeValue, float64(st.Bavail)*blockSize)
		ch <- prometheus.MustNewConstMetric(storeInodesDesc, prometheus.GaugeValue, float64(st.Files))
		ch <- prometheus.MustNewConstMetric(storeInodesFreeDesc, prometheus.GaugeValue, float64(st.Ffree))
	}
	if entries, err := c.store.trashEntries(); err != nil {
		ch <- prometheus.NewInvalidMetric(trashEntriesDesc, err)
	} else {
		var oldest time.Duration
		for _, e := range entries {
			if !e.since.IsZero() {
				oldest = max(oldest, time.Since(e.since))
			}
		}
		ch <- prometheus.MustNewConstMetric(trashEntriesDesc, prometheus.GaugeValue, float64(len(entries)))
		ch <- prometheus.MustNewConstMetric(trashOldestDesc, prometheus.GaugeValue, oldest.Seconds())
	}
	ch <- prometheus.MustNewConstMetric(trashErrorsDesc, prometheus.CounterValue, float64(c.store.trashErrors.Load()))
	ch <- prometheus.MustNewConstMetric(rebalanceErrorsDesc, prometheus.CounterValue, float64(c.store.rebalanceErrors.Load()))
}
