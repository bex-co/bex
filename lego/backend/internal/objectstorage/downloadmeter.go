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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A presigned download goes from Wasabi to the client, so bex never sees its
// bytes, how often its URL is used or what range was read. Wasabi does: with
// request logging on, it writes a line per request, the bytes sent among them,
// to a second bucket. DownloadMeter reads that log, and what it finds is billed
// as the workspace's outbound bandwidth (ADR112 D2, ADR030 §14).
//
// Sending the bytes through bex-s3 would count them as well, and slow them down:
// a 48 MiB object in oregon took 2.3 s straight from Wasabi and 6.6 to 12.7 s
// through the gateway, from California (measured 2026-12-27).
//
// The log is delivered late and without a guarantee, so a download can be counted
// hours after it was made, or not at all. It is never counted twice.

const (
	// DownloadMeterInterval is how often every replica schedules a pass.
	DownloadMeterInterval = 5 * time.Minute

	// accessLogPrefix is the name prefix Wasabi gives the log files, set by
	// scripts/object-storage-s3-credentials.sh.
	accessLogPrefix = "access/"

	// accessLogMaxAge is the age past which a log file is deleted unread: its
	// receipts may be gone, so it can no longer be told from one already counted.
	accessLogMaxAge = 5 * 24 * time.Hour
	// receiptLife is how long receipts are kept: longer than any log file is
	// read, or a batch of the transfer meters is retried.
	receiptLife = 14 * 24 * time.Hour

	// maxAccessLogLine bounds one line held in memory. A request line of Wasabi's
	// longest (a 1,024-byte key escaped, and a signature) is a few KiB.
	maxAccessLogLine = 64 << 10

	// downloadPassTimeout bounds a pass, which holds the lock, and
	// accessLogFileTimeout one file, so a stalled one does not hold up the rest.
	downloadPassTimeout  = 30 * time.Minute
	accessLogFileTimeout = 2 * time.Minute

	downloadMeterLockName = "object-storage-download-meter"
)

// DownloadRepository is the part of the store the download meter writes.
// *store.PGStore implements it.
type DownloadRepository interface {
	RecordObjectStorageDownloads(ctx context.Context, region string, downloads []store.ObjectStorageDownload, now time.Time) (int64, error)
	PruneObjectStorageReceipts(ctx context.Context, before time.Time) error
}

type accessLog struct {
	region Region
	files  Store
	signer *downloadSigner
	// on is set by the first listing that succeeds in this process, so a refusal
	// after it is told from a log that is off.
	on bool
}

// DownloadMeter counts presigned downloads from the access logs of the object
// buckets.
type DownloadMeter struct {
	repo DownloadRepository
	logs []*accessLog

	// Exclusive keeps Run's pass on one replica. Nil runs every tick.
	Exclusive Exclusive
	Metrics   *DownloadMetrics
	Now       func() time.Time
	Logf      func(format string, args ...any)
}

// NewDownloadMeter returns the meter over the access logs of the buckets in
// regions, read with the credential that signs their download URLs.
func NewDownloadMeter(repo DownloadRepository, regions map[Region]Config) (*DownloadMeter, error) {
	m := &DownloadMeter{repo: repo, Now: time.Now, Logf: log.Printf}
	for _, region := range Regions {
		cfg, ok := regions[region]
		if !ok {
			continue
		}
		signer, err := newDownloadSigner(cfg)
		if err != nil {
			return nil, fmt.Errorf("access log of %s: %w", region, err)
		}
		cfg.Bucket = region.AccessLogBucket()
		m.logs = append(m.logs, &accessLog{region: region, files: NewStore(cfg), signer: signer})
	}
	return m, nil
}

// Run schedules a pass every interval until ctx ends, the first at once, on one
// replica at a time.
func (m *DownloadMeter) Run(ctx context.Context, interval time.Duration) {
	core.Poll(ctx, "object storage download meter", interval, func(ctx context.Context) error {
		if m.Exclusive == nil {
			return m.Pass(ctx)
		}
		_, err := m.Exclusive.RunExclusive(ctx, downloadMeterLockName, m.Pass)
		return err
	})
}

// Pass counts every log file there is and deletes it. A file that fails stays for
// the next pass, and the others are still read.
func (m *DownloadMeter) Pass(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, downloadPassTimeout)
	defer cancel()
	errs := []error{m.repo.PruneObjectStorageReceipts(ctx, m.Now().Add(-receiptLife))}
	for _, l := range m.logs {
		if err := m.readLog(ctx, l); err != nil {
			errs = append(errs, fmt.Errorf("access log of %s: %w", l.region, err))
		}
	}
	return errors.Join(errs...)
}

func (m *DownloadMeter) readLog(ctx context.Context, l *accessLog) error {
	failed := 0
	for after := ""; ; {
		page, err := l.files.List(ctx, accessLogPrefix, after, ListMaxLimit)
		if err != nil {
			if !l.on && accessLogOff(err) {
				return nil
			}
			m.Metrics.file(l.region, fileFailed)
			return err
		}
		if !l.on {
			l.on = true
			m.Metrics.logOn(l.region)
			m.Logf("object storage download meter: reading the access log of %s", l.region)
		}
		done := make([]string, 0, len(page.Objects))
		for _, file := range page.Objects {
			result := fileRead
			if m.Now().Sub(file.LastModified) > accessLogMaxAge {
				result = fileExpired
			} else if err := m.readFile(ctx, l, file.Key); err != nil {
				result = fileFailed
				failed++
				m.Logf("object storage download meter: %s in %s: %v", file.Key, l.region, err)
			}
			m.Metrics.file(l.region, result)
			if result != fileFailed {
				done = append(done, file.Key)
			}
			if ctx.Err() != nil {
				break
			}
		}
		if len(done) > 0 {
			// One left behind is read again next time, and its requests' receipts
			// keep them from counting again.
			if left, err := l.files.DeleteKeys(ctx, done); err != nil {
				m.Logf("object storage download meter: %d counted files in %s were not deleted: %v", len(left), l.region, err)
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if page.Next == "" {
			break
		}
		after = page.Next
	}
	if failed > 0 {
		return fmt.Errorf("%d files failed", failed)
	}
	return nil
}

// accessLogOff reports whether a listing failed because the log was never turned
// on: its bucket does not exist, or the credential's policy does not name it.
func accessLogOff(err error) bool {
	var answer *awshttp.ResponseError
	return errors.As(err, &answer) && (answer.HTTPStatusCode() == http.StatusForbidden || answer.HTTPStatusCode() == http.StatusNotFound)
}

// readFile counts the downloads of one log file.
func (m *DownloadMeter) readFile(ctx context.Context, l *accessLog, name string) error {
	ctx, cancel := context.WithTimeout(ctx, accessLogFileTimeout)
	defer cancel()
	file, err := l.files.GetObject(ctx, name)
	if err != nil {
		return err
	}
	defer file.Body.Close()
	var downloads []store.ObjectStorageDownload
	results := map[string]int{}
	type unbilled struct {
		requests int
		bytes    int64 // an estimate
	}
	unverified := map[string]unbilled{} // by workspace
	lines := bufio.NewReaderSize(file.Body, maxAccessLogLine)
	for {
		line, cut, err := readLine(lines)
		if line != "" {
			d, result, estimate := l.signer.download(ctx, line, cut)
			results[result]++
			switch {
			case result == recordDownload:
				downloads = append(downloads, d)
			case result == recordUnverified && d.WorkspaceID != "":
				u := unverified[d.WorkspaceID]
				unverified[d.WorkspaceID] = unbilled{u.requests + 1, u.bytes + estimate}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	var added int64
	if len(downloads) > 0 {
		if added, err = m.repo.RecordObjectStorageDownloads(ctx, string(l.region), downloads, m.Now()); err != nil {
			return err
		}
	}
	m.Metrics.records(l.region, results, added)
	// The metric names no workspace (ADR010's series budget).
	for workspaceID, u := range unverified {
		m.Logf("object storage download meter: %s in %s: %d requests on URLs signed for workspace %s are unverified, so they are not billed; the log gives about %d bytes for them, an estimate", name, l.region, u.requests, workspaceID, u.bytes)
	}
	return nil
}

// readLine reads one line without its end. Of a line longer than r's buffer it
// returns what the buffer holds, and that the line is cut.
func readLine(r *bufio.Reader) (text string, cut bool, err error) {
	line, more, err := r.ReadLine()
	text, cut = strings.TrimSpace(string(line)), more
	for more && err == nil {
		_, more, err = r.ReadLine()
	}
	return text, cut, err
}

// What became of a log file, the result label of the files counter.
const (
	fileRead    = "read"    // counted, or found counted before
	fileFailed  = "failed"  // kept for the next pass; a listing that fails counts too
	fileExpired = "expired" // deleted unread, past accessLogMaxAge
)

var fileResults = []string{fileRead, fileFailed, fileExpired}

// DownloadMetrics is what the download meter reports about itself. Only the
// replica that holds the meter's lock counts; every replica exports each series
// at zero from its start, so increase() sees the first event.
// ObjectStorageDownloadsUncounted reads files and records
// (deploy/gitops/base/rules/alerting_rules.yml).
type DownloadMetrics struct {
	bytes, files, lines *prometheus.CounterVec
	on                  *prometheus.GaugeVec
}

// NewDownloadMetrics registers the download meter's series on reg.
func NewDownloadMetrics(reg prometheus.Registerer) *DownloadMetrics {
	m := &DownloadMetrics{
		bytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_download_bytes_total",
			Help: "Bytes of presigned object downloads added to workspaces' outbound bandwidth from Wasabi's access logs, by region.",
		}, []string{"region"}),
		files: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_access_log_files_total",
			Help: "Access log files by what became of them: read, failed (kept for the next pass, or a listing that failed) or expired (deleted unread, too old to tell from one already counted).",
		}, []string{"region", "result"}),
		lines: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_access_log_records_total",
			Help: "Access log records by what they are: download (a presigned download), other (any other request), malformed (not in the log's format) or unverified (a presigned download whose signature, time, size or log line does not hold, so it is not billed).",
		}, []string{"region", "result"}),
		on: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_access_log_on",
			Help: "1 once this process has listed the region's access log bucket; 0 while the log is not turned on, when presigned downloads are not billed, and on a replica that has not held the meter's lock.",
		}, []string{"region"}),
	}
	for _, region := range Regions {
		r := string(region)
		m.bytes.WithLabelValues(r)
		m.on.WithLabelValues(r)
		for _, result := range fileResults {
			m.files.WithLabelValues(r, result)
		}
		for _, result := range recordResults {
			m.lines.WithLabelValues(r, result)
		}
	}
	reg.MustRegister(m.bytes, m.files, m.lines, m.on)
	return m
}

func (m *DownloadMetrics) logOn(region Region) {
	if m != nil {
		m.on.WithLabelValues(string(region)).Set(1)
	}
}

func (m *DownloadMetrics) file(region Region, result string) {
	if m != nil {
		m.files.WithLabelValues(string(region), result).Inc()
	}
}

func (m *DownloadMetrics) records(region Region, results map[string]int, added int64) {
	if m == nil {
		return
	}
	for result, n := range results {
		m.lines.WithLabelValues(string(region), result).Add(float64(n))
	}
	m.bytes.WithLabelValues(string(region)).Add(float64(added))
}
