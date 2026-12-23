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

package oidccsi

import (
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	refreshFailuresDesc = prometheus.NewDesc("bex_managed_oidc_csi_refresh_failures_total",
		"Fetches of a pod's Managed OIDC tokens from bex-api that failed, on a first publish or a refresh.", nil, nil)
	oldestTokenAgeDesc = prometheus.NewDesc("bex_managed_oidc_csi_oldest_token_age_seconds",
		"Age of the oldest answer among volumes holding tokens; above the refresh cadence, refreshes are failing. "+
			"0 with no such volume.", nil, nil)
	volumesDesc = prometheus.NewDesc("bex_managed_oidc_csi_volumes",
		"Managed OIDC volumes published on this node.", nil, nil)
)

type collector struct {
	driver *Driver
}

// NewCollector reads the driver's metrics from its state dir at scrape time,
// so they survive a restart as the volumes do.
func NewCollector(d *Driver) prometheus.Collector { return collector{driver: d} }

func (collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- refreshFailuresDesc
	ch <- oldestTokenAgeDesc
	ch <- volumesDesc
}

func (c collector) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.MustNewConstMetric(refreshFailuresDesc, prometheus.CounterValue,
		float64(c.driver.refreshFailures.Load()))
	volumes, oldest, err := c.driver.scan()
	if err != nil {
		ch <- prometheus.NewInvalidMetric(volumesDesc, err)
		ch <- prometheus.NewInvalidMetric(oldestTokenAgeDesc, err)
		return
	}
	ch <- prometheus.MustNewConstMetric(volumesDesc, prometheus.GaugeValue, float64(volumes))
	ch <- prometheus.MustNewConstMetric(oldestTokenAgeDesc, prometheus.GaugeValue, oldest.Seconds())
}

// scan counts the published volumes and the age of the oldest answer that
// carried tokens; a withheld answer has no token to age.
func (d *Driver) scan() (volumes int, oldest time.Duration, err error) {
	entries, err := os.ReadDir(d.cfg.StateDir)
	if err != nil {
		return 0, 0, err
	}
	now := d.cfg.Now()
	for _, entry := range entries {
		if !entry.IsDir() || checkVolumeID(entry.Name()) != nil {
			continue
		}
		vol := d.volume(entry.Name())
		if _, err := os.Stat(vol.data()); err != nil {
			continue
		}
		volumes++
		if kind, at, err := readStamp(vol); err == nil && kind == answerTokens {
			oldest = max(oldest, now.Sub(at))
		}
	}
	return volumes, oldest, nil
}
