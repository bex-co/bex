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

package logforward

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
)

// refusalBody is what a refusing intake says; the forwarder must not log it.
const refusalBody = "BODY-SECRET invalid api key"

const (
	ddEndpoint = "https://http-intake.logs.datadoghq.com/api/v2/logs"
	llEndpoint = "https://logs-01.loggly.com:443"
)

// intake is a recording HTTPS receiver posing as a provider's intake.
type intake struct {
	srv    *httptest.Server
	mu     sync.Mutex
	reqs   []recorded
	status []int // status for each request in turn; 200 once exhausted
}

type recorded struct {
	path   string
	header http.Header
	body   string
}

func newIntake(t *testing.T, ca testCA, status ...int) (*intake, *http.Client) {
	t.Helper()
	in := &intake{status: status}
	in.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		in.mu.Lock()
		in.reqs = append(in.reqs, recorded{r.URL.Path, r.Header.Clone(), string(body)})
		code := 200
		if len(in.status) > 0 {
			code, in.status = in.status[0], in.status[1:]
		}
		in.mu.Unlock()
		if code == 429 {
			w.Header().Set("Retry-After", "0")
		}
		w.WriteHeader(code)
		if code >= 400 {
			_, _ = io.WriteString(w, refusalBody)
		}
	}))
	in.srv.TLS = &tls.Config{Certificates: []tls.Certificate{ca.cert}, MinVersion: tls.VersionTLS12}
	in.srv.StartTLS()
	t.Cleanup(in.srv.Close)
	addr := in.srv.Listener.Addr().String()
	return in, &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: ca.pool, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}
}

func (in *intake) wait(t *testing.T, n int) []recorded {
	t.Helper()
	return in.waitFor(t, strconv.Itoa(n)+" requests", func(got []recorded) bool { return len(got) >= n })
}

// waitFor polls the requests recorded so far until done holds, failing with
// want once five seconds pass.
func (in *intake) waitFor(t *testing.T, want string, done func([]recorded) bool) []recorded {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		in.mu.Lock()
		got := append([]recorded(nil), in.reqs...)
		in.mu.Unlock()
		if done(got) {
			return got
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("intake got %d requests, want %s", len(got), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// datadogEntries is every entry of the Datadog requests, by message, however
// many requests the sender split them across.
func datadogEntries(t *testing.T, reqs []recorded) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	for _, r := range reqs {
		var body []map[string]string
		if err := json.Unmarshal([]byte(r.body), &body); err != nil {
			t.Fatalf("a Datadog body is not a JSON array of entries: %v\n%s", err, r.body)
		}
		for _, e := range body {
			out[e["message"]] = e
		}
	}
	return out
}

func (in *intake) count() int {
	in.mu.Lock()
	defer in.mu.Unlock()
	return len(in.reqs)
}

var httpsLine = Line{Time: t0, Level: "ERROR", Slug: "my-api", Type: "web", Instance: "x7k2p", ResourceID: "srv-abc123", Message: "hello world\n"}

func TestEndpointRecognition(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://http-intake.logs.datadoghq.com/api/v2/logs":     "datadog",
		"https://http-intake.logs.us3.datadoghq.com/api/v2/logs": "datadog",
		"https://http-intake.logs.us5.datadoghq.com/api/v2/logs": "datadog",
		"https://http-intake.logs.datadoghq.eu/api/v2/logs":      "datadog",
		"https://http-intake.logs.ap1.datadoghq.com/api/v2/logs": "datadog",
		"https://http-intake.logs.ddog-gov.com/api/v2/logs":      "datadog",
		"https://HTTP-INTAKE.logs.datadoghq.com/api/v2/logs":     "datadog",
		"https://logs-01.loggly.com:443":                         "loggly",
		"https://logs-01.loggly.com":                             "loggly",
		// Not a supported provider: not recognized, so never sent as JSON.
		"https://http-intake.logs.datadoghq.com.evil.example/api/v2/logs": "",
		"https://evil.example/http-intake.logs.datadoghq.com":             "",
		"https://logs.example.com/ingest":                                 "",
		"https://loggly.com":                                              "",
		"logs.papertrailapp.com:34302":                                    "",
		"intake.logs.datadoghq.com:10516":                                 "",
	} {
		got := ""
		if p := providerOf(endpoint); p != nil {
			got = p.name
		}
		if got != want {
			t.Errorf("providerOf(%q) = %q, want %q", endpoint, got, want)
		}
	}
	for endpoint, want := range map[string]bool{
		"logs.papertrailapp.com:34302": true, ddEndpoint: true, llEndpoint: true,
		"https://logs.example.com/ingest": false, "": false,
	} {
		if got := Deliverable(endpoint); got != want {
			t.Errorf("Deliverable(%q) = %v, want %v", endpoint, got, want)
		}
	}
}

func TestEncodeDatadogIsRendersDocumentedObject(t *testing.T) {
	got := string(Encode(Spec{Endpoint: ddEndpoint, Token: "key"}, httpsLine))
	want := `{"ddsource":"render","ddtags":"level:error","hostname":"web-x7k2p","message":"hello world","service":"srv-abc123"}`
	if got != want {
		t.Fatalf("Datadog line =\n %s\nwant\n %s", got, want)
	}
	if strings.Contains(got, "key") {
		t.Error("the API key travels in a header, never in the payload")
	}
	if !strings.HasPrefix(string(Encode(Spec{Endpoint: "a.example.com:6514"}, httpsLine)), "<3>1 ") {
		t.Error("a non-HTTPS endpoint must still get syslog")
	}
}

func TestDatadogTagsAreRendersInRendersOrderLeavingOutWhatBexHasNoIdFor(t *testing.T) {
	for _, c := range []struct {
		name, deploy, build, level, want string
	}{
		{"all three", "dep-1", "bld-1", "info", "deploy:dep-1,build:bld-1,level:info"},
		{"no build", "dep-1", "", "error", "deploy:dep-1,level:error"},
		{"no deploy", "", "", "warning", "level:warning"},
		{"no level", "dep-1", "bld-1", "", "deploy:dep-1,build:bld-1,level:info"},
	} {
		l := httpsLine
		l.Deploy, l.Build, l.Level = c.deploy, c.build, c.level
		var got map[string]string
		if err := json.Unmarshal(Encode(Spec{Endpoint: ddEndpoint}, l), &got); err != nil {
			t.Fatal(err)
		}
		if got["ddtags"] != c.want {
			t.Errorf("%s: ddtags = %q, want %q", c.name, got["ddtags"], c.want)
		}
	}
	l := httpsLine
	l.Deploy = "dep-1"
	if strings.Contains(string(Encode(Spec{Endpoint: llEndpoint}, l)), "dep-1") {
		t.Error("Loggly's fields carry no deploy: Render's Loggly example names none")
	}
}

func TestEncodeLogglyKeepsAServicesJSONFields(t *testing.T) {
	plain := string(Encode(Spec{Endpoint: llEndpoint}, httpsLine))
	if want := `{"level":"error","log":"hello world","render_instance":"srv-abc123-x7k2p","render_service":"my-api"}`; plain != want {
		t.Errorf("plain line =\n %s\nwant\n %s", plain, want)
	}
	l := httpsLine
	l.Message = `{"level":"warn","request_id":"r1","message":"boom"}`
	var got map[string]any
	if err := json.Unmarshal(Encode(Spec{Endpoint: llEndpoint}, l), &got); err != nil {
		t.Fatal(err)
	}
	if got["request_id"] != "r1" || got["message"] != "boom" || got["level"] != "warn" || got["render_service"] != "my-api" || got["log"] != nil {
		t.Errorf("JSON line = %v, want the service's own fields kept, its level winning, and render_service added", got)
	}
	l.Message = `{not json`
	if got := string(Encode(Spec{Endpoint: llEndpoint}, l)); !strings.Contains(got, `"log":"{not json"`) {
		t.Errorf("a line that only starts like JSON must be sent as text: %s", got)
	}
}

func httpsSender(t *testing.T, endpoint, token string, client *http.Client, buffer int, m *Metrics) *Sender {
	t.Helper()
	s := NewSender(Spec{Workspace: "tea-a", Endpoint: endpoint, Token: token}, nil,
		Options{Buffer: buffer, HTTP: client, MinBackoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond}, m)
	t.Cleanup(s.Close)
	return s
}

func TestDatadogRequestCarriesTheKeyAndAJSONArray(t *testing.T) {
	ca := newTestCert(t)
	in, client := newIntake(t, ca)
	s := httpsSender(t, ddEndpoint, "dd-key", client, 100, NewMetrics(nil))
	s.Enqueue(Encode(s.spec, httpsLine))
	got := in.wait(t, 1)[0]
	if got.path != "/api/v2/logs" || got.header.Get("DD-API-KEY") != "dd-key" || got.header.Get("Content-Type") != "application/json" {
		t.Errorf("request = %+v", got)
	}
	var body []map[string]string
	if err := json.Unmarshal([]byte(got.body), &body); err != nil || len(body) != 1 || body[0]["service"] != "srv-abc123" || body[0]["ddsource"] != "render" {
		t.Errorf("body = %s (%v), want a JSON array of one entry", got.body, err)
	}
}

func TestLogglyRequestPutsTheTokenInTheBulkPath(t *testing.T) {
	ca := newTestCert(t)
	in, client := newIntake(t, ca)
	s := httpsSender(t, llEndpoint, "cust-token", client, 100, NewMetrics(nil))
	s.Enqueue(Encode(s.spec, httpsLine))
	s.Enqueue(Encode(s.spec, httpsLine))
	var lines int
	var got recorded
	for deadline := time.Now().Add(5 * time.Second); lines < 2 && time.Now().Before(deadline); {
		lines = 0
		for _, r := range in.wait(t, 1) {
			got = r
			lines += strings.Count(r.body, "\n")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got.path != "/bulk/cust-token/tag/render" {
		t.Errorf("path = %q, want Loggly's bulk endpoint with the token", got.path)
	}
	if lines != 2 {
		t.Errorf("bulk bodies hold %d newline-delimited events, want 2", lines)
	}
	if got.header.Get("DD-API-KEY") != "" {
		t.Error("Loggly gets no Datadog header")
	}
}

func TestBatchesStayWithinTheIntakesLimits(t *testing.T) {
	ca := newTestCert(t)
	in, client := newIntake(t, ca)
	s := httpsSender(t, ddEndpoint, "k", client, 5000, NewMetrics(nil))
	// Queued without a wake, so the sender sees all of them at once.
	s.mu.Lock()
	for range 2500 {
		s.queue = append(s.queue, queued{msg: Encode(s.spec, httpsLine), at: t0})
	}
	s.mu.Unlock()
	s.Enqueue(Encode(s.spec, httpsLine))
	reqs := in.wait(t, 3)
	total := 0
	for _, r := range reqs {
		var body []json.RawMessage
		if err := json.Unmarshal([]byte(r.body), &body); err != nil {
			t.Fatal(err)
		}
		if len(body) > 1000 {
			t.Errorf("a Datadog request carries %d entries, the intake accepts 1000", len(body))
		}
		total += len(body)
	}
	if total != 2501 {
		t.Errorf("delivered %d entries, want 2501", total)
	}

	big := Line{Time: t0, Slug: "s", Type: "web", Instance: "1", ResourceID: "srv-1", Message: strings.Repeat("x", maxMessageBytes)}
	s2 := httpsSender(t, ddEndpoint, "k", client, 5000, NewMetrics(nil))
	s2.mu.Lock()
	for range 300 {
		s2.queue = append(s2.queue, queued{msg: Encode(s2.spec, big), at: t0})
	}
	s2.mu.Unlock()
	before := in.count()
	s2.Enqueue(Encode(s2.spec, big))
	for _, r := range in.wait(t, before+2)[before:] {
		if len(r.body) > 5<<20 {
			t.Errorf("a Datadog request is %d bytes, the intake accepts 5 MB", len(r.body))
		}
	}
}

func TestRetriesServerErrorsAndRateLimitsButNotRefusals(t *testing.T) {
	ca := newTestCert(t)
	for _, tc := range []struct {
		name     string
		status   []int
		requests int
		sent     float64
		dropped  float64
	}{
		{"5xx then success", []int{503, 502}, 3, 1, 0},
		{"429 then success", []int{429}, 2, 1, 0},
		{"4xx is not retried", []int{400}, 1, 0, 1},
		{"401 is not retried", []int{401}, 1, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, client := newIntake(t, ca, tc.status...)
			reg := prometheus.NewRegistry()
			s := httpsSender(t, ddEndpoint, "k", client, 100, NewMetrics(reg))
			s.Enqueue(Encode(s.spec, httpsLine))
			in.wait(t, tc.requests)
			deadline := time.Now().Add(3 * time.Second)
			for counter(t, reg, "bex_log_forwarder_lines_sent_total")+counter(t, reg, "bex_log_forwarder_lines_dropped_total") == 0 && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(30 * time.Millisecond)
			if n := in.count(); n != tc.requests {
				t.Errorf("intake saw %d requests, want %d", n, tc.requests)
			}
			if got := counter(t, reg, "bex_log_forwarder_lines_sent_total"); got != tc.sent {
				t.Errorf("sent = %v, want %v", got, tc.sent)
			}
			if got := counter(t, reg, "bex_log_forwarder_lines_dropped_total"); got != tc.dropped {
				t.Errorf("dropped = %v, want %v", got, tc.dropped)
			}
			if tc.dropped == 1 && !s.Failing() {
				t.Error("a refused batch must report the destination as failing")
			}
		})
	}
}

func TestARefusedBatchIsLoggedAndCountedByClassWithoutTheTokenOrBody(t *testing.T) {
	ca := newTestCert(t)
	var buf syncBuffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, tc := range []struct {
		endpoint string
		status   int
		class    string
	}{
		{ddEndpoint, 401, "auth"},
		{llEndpoint, 403, "auth"},
		{ddEndpoint, 413, "payload"},
		{llEndpoint, 429, "rate_limited"},
		{ddEndpoint, 503, "server"},
	} {
		t.Run(strconv.Itoa(tc.status), func(t *testing.T) {
			in, client := newIntake(t, ca, tc.status)
			reg := prometheus.NewRegistry()
			s := httpsSender(t, tc.endpoint, "TOKEN-SECRET", client, 100, NewMetrics(reg))
			s.Enqueue(Encode(s.spec, httpsLine))
			in.wait(t, 1)
			// The sender counts the refusal and then logs it.
			want := "status " + strconv.Itoa(tc.status) + " (" + tc.class + ")"
			deadline := time.Now().Add(3 * time.Second)
			for !strings.Contains(buf.String(), want) && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			mfs, _ := reg.Gather()
			var got string
			for _, mf := range mfs {
				if mf.GetName() != "bex_log_forwarder_https_refusals_total" {
					continue
				}
				for _, m := range mf.GetMetric() {
					for _, l := range m.GetLabel() {
						if l.GetName() == "status_class" {
							got = l.GetValue()
						}
					}
				}
			}
			if got != tc.class {
				t.Errorf("status_class = %q, want %q", got, tc.class)
			}
			if out := buf.String(); !strings.Contains(out, want) || !strings.Contains(out, "tea-a") {
				t.Errorf("log lacks %q and the workspace:\n%s", want, out)
			}
		})
	}
	if out := buf.String(); strings.Contains(out, "TOKEN-SECRET") || strings.Contains(out, "BODY-SECRET") {
		t.Errorf("the log carries the token or the response body:\n%s", out)
	}
}

// syncBuffer is a log sink the sender goroutines and the test share.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestADownIntakeSharesTheBoundedBufferAndDropCounter(t *testing.T) {
	ca := newTestCert(t)
	statuses := make([]int, 200)
	for i := range statuses {
		statuses[i] = 500
	}
	_, client := newIntake(t, ca, statuses...)
	reg := prometheus.NewRegistry()
	s := httpsSender(t, ddEndpoint, "k", client, 3, NewMetrics(reg))
	for range 6 {
		s.Enqueue(Encode(s.spec, httpsLine))
	}
	deadline := time.Now().Add(3 * time.Second)
	for counter(t, reg, "bex_log_forwarder_send_failures_total") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := counter(t, reg, "bex_log_forwarder_lines_dropped_total"); got < 3 {
		t.Errorf("dropped = %v, want at least the 3 lines past a buffer of 3", got)
	}
	if got := counter(t, reg, "bex_log_forwarder_lines_sent_total"); got != 0 {
		t.Errorf("sent = %v, want 0", got)
	}
	s.mu.Lock()
	n := len(s.queue)
	s.mu.Unlock()
	if n > 3 {
		t.Errorf("queue holds %d, bound is 3", n)
	}
}

func TestForwarderSendsAWorkspaceToDatadogAndSkipsAnUnknownHTTPSURL(t *testing.T) {
	ca := newTestCert(t)
	in, client := newIntake(t, ca)
	settings := &fakeSettings{}
	settings.set(
		store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: ddEndpoint, HasToken: true},
		store.LogStreamSetting{WorkspaceID: "tea-b", Setting: "send", Endpoint: "https://logs.example.com/ingest"},
	)
	dir := Directory{
		"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}},
		"tea-b": {"app/api": {ID: "srv-api", Slug: "api", Type: "pserv"}},
	}
	src := fakeSource{"tea-a": {appLine(t0, "web", "info", "a-web")}, "tea-b": {appLine(t0, "api", "info", "b-api")}}
	f := newForwarder(ca, settings, fakeTokens{logstreams.SecretPath("tea-a", ""): "dd-key"}, dir, src, nil, prometheus.NewRegistry())
	f.HTTP = client
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	for _, ws := range []string{"tea-a", "tea-b"} {
		f.tick(ctx, ws, f.readFrom(t0.Add(-time.Second)))
	}
	got := in.wait(t, 1)
	if len(got) != 1 || got[0].header.Get("DD-API-KEY") != "dd-key" || !strings.Contains(got[0].body, `"message":"a-web"`) || !strings.Contains(got[0].body, `"service":"srv-web"`) {
		t.Errorf("Datadog got %+v", got)
	}
	if strings.Contains(got[0].body, "b-api") {
		t.Error("tea-b's lines reached tea-a's intake")
	}
	if d, _, _ := f.Health(); d != 1 {
		t.Errorf("destinations = %d, want 1: an https URL of no supported provider has no sender", d)
	}
}

func TestProductionHTTPClientRefusesNonPublicAddressesAndRedirects(t *testing.T) {
	c := NewHTTPClient(time.Second)
	if _, err := c.Post("https://127.0.0.1:9/", "text/plain", strings.NewReader("x")); !errors.Is(err, netutil.ErrBlockedAddress) {
		t.Errorf("a loopback dial = %v, want the blocked-address refusal", err)
	}
	if c.CheckRedirect == nil || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Error("the client must not follow redirects: they would carry the token elsewhere")
	}
}
