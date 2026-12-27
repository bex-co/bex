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

package objectstorage_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/objectgw"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// downloadEnv is a workspace with one 1,000-byte object and the download meter
// over its bucket's access log. The log is off until a file is written: the fake
// makes a bucket at its first object.
type downloadEnv struct {
	*testing.T
	*pgEnv
	ctx   context.Context
	meter *objectstorage.DownloadMeter
	reg   *prometheus.Registry
	path  string // the object's path at the store
	files int
}

const downloadedObject = "report 1.pdf"

func newDownloadEnv(t *testing.T) *downloadEnv {
	t.Helper()
	e := &downloadEnv{T: t, pgEnv: newPGEnv(t, "downloads"), ctx: t.Context(), reg: prometheus.NewRegistry()}
	e.Svc.SetUsageSink(e.PG)
	var err error
	// oregonOnly's connection, which signs the URLs.
	e.meter, err = objectstorage.NewDownloadMeter(e.PG, map[objectstorage.Region]objectstorage.Config{objectstorage.Oregon: {
		Endpoint: e.Fake.URL, Region: "us-west-1", Bucket: objectstorage.Oregon.Bucket(), AccessKey: "a", SecretKey: "s", MaxAttempts: 1,
	}})
	if err != nil {
		t.Fatal(err)
	}
	e.meter.Logf = t.Logf
	e.meter.Metrics = objectstorage.NewDownloadMetrics(e.reg)
	bucket, err := e.Svc.SystemBucket(e.ctx, e.WS, objectstorage.Oregon)
	if err != nil {
		t.Fatal(err)
	}
	key, err := objectstorage.ObjectKey(e.WS, bucket.ID, downloadedObject)
	if err != nil {
		t.Fatal(err)
	}
	e.Fake.Put(objectstorage.Oregon.Bucket(), key, make([]byte, 1000))
	e.path = "/" + objectstorage.Oregon.Bucket() + "/" + key
	return e
}

// target mints a download URL as `ea objects get` does, and is its request target.
func (e *downloadEnv) target() string {
	e.Helper()
	signed, err := e.Svc.MintGet(e.ctx, e.WS, objectstorage.Oregon, downloadedObject)
	if err != nil {
		e.Fatal(err)
	}
	u, err := url.Parse(signed.URL)
	if err != nil {
		e.Fatal(err)
	}
	return u.RequestURI()
}

// logLine is one request in Wasabi's log format.
type logLine struct {
	method, target, agent string
	status                int
	sent, size            int64
	at                    time.Time
	requestID             string
}

func (l logLine) String() string {
	if l.method == "" {
		l.method = "GET"
	}
	if l.status == 0 {
		l.status = 200
	}
	if l.at.IsZero() {
		// A log's times are whole seconds; a second on, none is before the
		// migration that a fresh test database has just run.
		l.at = time.Now().Add(time.Second)
	}
	if l.requestID == "" {
		l.requestID = rand.Text() + ":A"
	}
	if l.agent == "" {
		l.agent = "Go-http-client/1.1"
	}
	sent := "-"
	if l.sent > 0 {
		sent = fmt.Sprint(l.sent)
	}
	return fmt.Sprintf(`FB7994 bex-objects-oregon [%s] 130.117.252.80 5EAF73 %s REST.%s.OBJECT some-key "%s %s HTTP/1.1" %d - %s %d 19 5 "" "%s" -`,
		l.at.UTC().Format("02/Jan/2006:15:04:05 -0700"), l.requestID, l.method, l.method, l.target, l.status, sent, l.size, l.agent)
}

// writeLog puts one log file in the log bucket and returns its name.
func (e *downloadEnv) writeLog(lines ...fmt.Stringer) string {
	e.files++
	var text strings.Builder
	for _, l := range lines {
		fmt.Fprintln(&text, l)
	}
	name := fmt.Sprintf("access/2026-12-27-%s-%d", e.WS, e.files)
	e.Fake.Put(objectstorage.Oregon.AccessLogBucket(), name, []byte(text.String()))
	return name
}

type rawLine string

func (r rawLine) String() string { return string(r) }

func (e *downloadEnv) pass() {
	e.Helper()
	if err := e.meter.Pass(e.ctx); err != nil {
		e.Fatal(err)
	}
}

// billed is the workspace's month-to-date outbound bandwidth, by the read the
// spin-down makes.
func (e *downloadEnv) billed() int64 {
	e.Helper()
	now := time.Now().UTC().Add(time.Hour)
	u, err := e.PG.EgressBytesForWorkspace(e.ctx, e.WS, store.MonthStartUTC(time.Now()), now)
	if err != nil {
		e.Fatal(err)
	}
	return u.Quantity
}

func (e *downloadEnv) records(result string) float64 {
	e.Helper()
	return metricValue(e.T, e.reg, "bex_usage_object_storage_access_log_records_total", map[string]string{"region": "oregon", "result": result})
}

// TestADownloadURLIsBilledByTheBytesItSent: one URL used twenty times is twenty
// downloads, a ranged read is its range, one cut short is what was sent, and one
// that is never used is nothing.
func TestADownloadURLIsBilledByTheBytesItSent(t *testing.T) {
	e := newDownloadEnv(t)
	target := e.target()
	e.target() // minted and never used
	e.pass()
	if got := e.billed(); got != 0 {
		t.Fatalf("minting a URL billed %d bytes", got)
	}
	var lines []fmt.Stringer
	for range 20 {
		lines = append(lines, logLine{target: target, sent: 1000, size: 1000})
	}
	lines = append(lines,
		logLine{target: target, status: 206, sent: 10, size: 1000},
		logLine{target: target, sent: 300, size: 1000},
		// The same path, escaped another way, which the signature covers too.
		logLine{target: strings.Replace(target, "/tea-", "/%74ea-", 1), sent: 7, size: 1000})
	e.writeLog(lines...)
	e.pass()
	if got := e.billed(); got != 20*1000+10+300+7 {
		t.Errorf("billed %d bytes, want 20317", got)
	}
	if left := e.Fake.Keys(objectstorage.Oregon.AccessLogBucket(), ""); len(left) != 0 {
		t.Errorf("counted log files are left: %v", left)
	}
}

// TestADownloadLoggedAgainIsBilledOnce: a file that could not be deleted is read
// again, and a request can be in two files. A request that is new in either
// counts.
func TestADownloadLoggedAgainIsBilledOnce(t *testing.T) {
	e := newDownloadEnv(t)
	line := logLine{target: e.target(), sent: 1000, size: 1000, requestID: rand.Text()}
	name := e.writeLog(line, line)
	e.pass()
	e.Fake.Put(objectstorage.Oregon.AccessLogBucket(), name, []byte(line.String()+"\n"+logLine{target: line.target, sent: 1, size: 1000}.String()))
	e.pass()
	e.writeLog(line)
	e.pass()
	if got := e.billed(); got != 1000+1 {
		t.Errorf("billed %d bytes, want 1000 once and the new request's 1", got)
	}
}

// TestOnlyPresignedDownloadsInTheLogAreBilled: the same log holds what the two
// gateways read, which is billed where they send it, and requests that download
// nothing.
func TestOnlyPresignedDownloadsInTheLogAreBilled(t *testing.T) {
	e := newDownloadEnv(t)
	path := strings.ReplaceAll(e.path, " ", "%20")

	// objectgw's read is presigned too, with its own credential.
	resp, err := objectgw.NewWasabiOrigin(map[objectstorage.Region]objectstorage.Config{objectstorage.Oregon: {
		Endpoint: e.Fake.URL, Region: "us-west-1", Bucket: objectstorage.Oregon.Bucket(), AccessKey: "AKREAD", SecretKey: "other", MaxAttempts: 1,
	}}).Fetch(e.ctx, objectstorage.Oregon, strings.TrimPrefix(e.path, "/"+objectstorage.Oregon.Bucket()+"/"), "GET", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	put, err := e.Svc.MintPut(e.ctx, e.WS, objectstorage.Oregon, "up", 1000)
	if err != nil {
		t.Fatal(err)
	}
	putURL, _ := url.Parse(put.URL)
	lines := []fmt.Stringer{
		logLine{target: path, sent: 1000, size: 1000}, // bex-s3 signs in headers
		logLine{target: path + "?x-id=GetObject", sent: 1000, size: 1000},
		logLine{method: "PUT", target: putURL.RequestURI(), size: 1000}, // an upload sends nothing back
		logLine{target: "/" + objectstorage.Oregon.Bucket() + "?list-type=2&prefix=x", sent: 900, size: 0},
		logLine{target: e.target(), status: 403, sent: 250, size: 1000}, // a refusal's text
		logLine{target: e.target(), status: 304, size: 1000},
	}
	for _, r := range e.Fake.Requests() {
		if strings.HasPrefix(r.Query.Get("X-Amz-Credential"), "AKREAD/") {
			lines = append(lines, logLine{target: path + "?" + r.Query.Encode(), sent: 1000, size: 1000})
		}
	}
	if len(lines) != 7 {
		t.Fatalf("the fake saw no read by objectgw: %d lines", len(lines))
	}
	e.writeLog(lines...)
	e.pass()
	if got := e.billed(); got != 0 {
		t.Errorf("billed %d bytes that no presigned download sent", got)
	}
	if got := e.records("other"); got != 7 {
		t.Errorf("%v records read as other, want 7", got)
	}
}

// TestALineThatDoesNotHoldIsNotBilled: a log repeats what clients sent, so a line
// bills a workspace only when bex signed the URL in it, for that object, and the
// line reads one way.
func TestALineThatDoesNotHoldIsNotBilled(t *testing.T) {
	e := newDownloadEnv(t)
	target := e.target()
	other := strings.Replace(target, e.WS, "tea-"+strings.Repeat("0", 20), 1)
	for name, line := range map[string]struct {
		line   fmt.Stringer
		result string
	}{
		"another workspace's object":    {logLine{target: other, sent: 1000, size: 1000}, "unverified"},
		"another object":                {logLine{target: strings.Replace(target, "report%201.pdf", "other.pdf", 1), sent: 1000, size: 1000}, "unverified"},
		"another life":                  {logLine{target: strings.Replace(target, "Expires=900", "Expires=604800", 1), sent: 1000, size: 1000}, "unverified"},
		"no signature":                  {logLine{target: strings.Split(target, "&X-Amz-Signature=")[0], sent: 1000, size: 1000}, "unverified"},
		"after the URL expired":         {logLine{target: target, at: time.Now().Add(time.Hour), sent: 1000, size: 1000}, "unverified"},
		"before the URL was signed":     {logLine{target: target, at: time.Now().Add(-time.Hour), sent: 1000, size: 1000}, "unverified"},
		"more bytes than the object":    {logLine{target: target, sent: 5000, size: 1000}, "unverified"},
		"a quote in the user agent":     {logLine{target: target, sent: 1000, size: 1000, agent: `a"b`}, "malformed"},
		"fields written by the client":  {logLine{target: target + ` HTTP/1.1" 200 - 999999 999999 1 1 "" "`, sent: 1, size: 1000}, "malformed"},
		"a line that is not the format": {rawLine("hello"), "malformed"},
		"a line without end":            {rawLine(logLine{target: target, sent: 1000, size: 1000, agent: strings.Repeat("a", 100<<10)}.String()), "malformed"},
	} {
		t.Run(name, func(t *testing.T) {
			before := e.records(line.result)
			// The next line is still read.
			e.writeLog(line.line, logLine{target: target, status: 404, size: 0})
			e.pass()
			if got := e.billed(); got != 0 {
				t.Fatalf("billed %d bytes", got)
			}
			if got := e.records(line.result); got != before+1 {
				t.Errorf("%s records went from %v to %v, want one more", line.result, before, got)
			}
		})
	}
}

// TestDownloadsBeforeBillingBeganAreNotBilled: the log may have been on before
// the release that bills it.
func TestDownloadsBeforeBillingBeganAreNotBilled(t *testing.T) {
	e := newDownloadEnv(t)
	var began time.Time
	if err := e.Pool.QueryRow(e.ctx, `SELECT started_at FROM object_storage_download_meter`).Scan(&began); err != nil {
		t.Fatal(err)
	}
	add := func(at time.Time) int64 {
		t.Helper()
		added, err := e.PG.RecordObjectStorageDownloads(e.ctx, "oregon",
			[]store.ObjectStorageDownload{{WorkspaceID: e.WS, RequestID: rand.Text(), At: at, Bytes: 7}}, began.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return added
	}
	if got := add(began.Add(-time.Second)); got != 0 {
		t.Errorf("a download a second before billing began added %d bytes", got)
	}
	if got := add(began.Add(time.Second)); got != 7 {
		t.Errorf("a download a second after billing began added %d bytes, want 7", got)
	}
}

// TestALogFileTooOldToTellIsDeletedUnread: its receipts may be gone.
func TestALogFileTooOldToTellIsDeletedUnread(t *testing.T) {
	e := newDownloadEnv(t)
	name := e.writeLog(logLine{target: e.target(), sent: 1000, size: 1000})
	e.Fake.SetLastModified(objectstorage.Oregon.AccessLogBucket(), name, time.Now().Add(-6*24*time.Hour))
	e.pass()
	if got, left := e.billed(), e.Fake.Keys(objectstorage.Oregon.AccessLogBucket(), ""); got != 0 || len(left) != 0 {
		t.Errorf("billed %d bytes and left %v, want nothing of either", got, left)
	}
}

// TestWithTheLogOffNothingIsBilledAndNothingFails is how the code ships: the log
// bucket does not exist until the log is turned on.
func TestWithTheLogOffNothingIsBilledAndNothingFails(t *testing.T) {
	e := newDownloadEnv(t)
	e.target()
	e.pass()
	if got := e.billed(); got != 0 {
		t.Errorf("billed %d bytes", got)
	}
	e.Fake.SetDown(true)
	if err := e.meter.Pass(e.ctx); err == nil {
		t.Error("an object store that does not answer read as a log that is off")
	}
	if got := metricValue(t, e.reg, "bex_usage_object_storage_access_log_files_total", map[string]string{"region": "oregon", "result": "failed"}); got != 1 {
		t.Errorf("%v listings counted as failed, want the one", got)
	}
}

// TestDownloadsNeverTightenTheS3ReadBudget: what a URL sends is billed, and the
// reading the S3 surface's monthly refusal is judged by stays what it was, one
// object size per URL made.
func TestDownloadsNeverTightenTheS3ReadBudget(t *testing.T) {
	e := newDownloadEnv(t)
	target := e.target()
	var lines []fmt.Stringer
	for range 5 {
		lines = append(lines, logLine{target: target, sent: 1000, size: 1000})
	}
	e.writeLog(lines...)
	e.pass()
	flushOnce(e.Svc)
	reading, err := e.PG.ObjectStorageWorkspaceEgressSince(e.ctx, e.WS, store.MonthStartUTC(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if billed := e.billed(); billed != 5000 || reading != 1000 {
		t.Errorf("billed %d and budgeted %d bytes, want 5000 and 1000", billed, reading)
	}
}

func TestEveryReplicaExportsTheDownloadSeriesAtZero(t *testing.T) {
	reg := prometheus.NewRegistry()
	objectstorage.NewDownloadMetrics(reg)
	regions := len(objectstorage.Regions)
	for name, want := range map[string]int{
		"bex_usage_object_storage_download_bytes_total":     regions,
		"bex_usage_object_storage_access_log_on":            regions,
		"bex_usage_object_storage_access_log_files_total":   3 * regions,
		"bex_usage_object_storage_access_log_records_total": 4 * regions,
	} {
		if got, err := testutil.GatherAndCount(reg, name); err != nil || got != want {
			t.Errorf("%s has %d series (%v), want %d", name, got, err, want)
		}
	}
}
