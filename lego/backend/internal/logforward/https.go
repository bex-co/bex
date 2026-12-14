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
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

// An endpoint that is a Datadog or Loggly HTTPS intake gets JSON over HTTPS;
// every other endpoint is syslog over TLS, as Render's log-streams page says
// ("If an endpoint doesn't match a supported HTTPS provider, Render treats it
// as a syslog destination", docs/ADR129 § HTTPS providers). The provider's
// batches share the Sender's bounded queue, drop counters and dial check.

// provider is one HTTPS intake: how to recognize it, build its request and
// encode a batch, with the intake's own limits.
type provider struct {
	name string
	// maxLines and maxBytes bound one request's batch (the intake's limits,
	// with headroom).
	maxLines, maxBytes int
	// request builds the intake URL and the headers for a token.
	request func(endpoint *url.URL, token string) (string, http.Header)
	// body joins encoded lines into one request body.
	body func(msgs [][]byte) []byte
	// encode renders one line as the provider's JSON.
	encode func(l Line) []byte
}

// providerOf recognizes an https:// endpoint as a supported provider's
// intake, or returns nil (syslog).
func providerOf(endpoint string) *provider {
	if !strings.HasPrefix(endpoint, "https://") {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case isDatadogIntake(host):
		return datadog
	case isLogglyIntake(host):
		return loggly
	}
	return nil
}

// Deliverable reports whether the forwarder can send to endpoint: a syslog
// host:port, or a Datadog or Loggly intake. An https:// URL of any other
// provider would be syslog to a host that is not an address, so it is not sent.
func Deliverable(endpoint string) bool {
	if endpoint == "" {
		return false
	}
	if strings.HasPrefix(endpoint, "https://") {
		return providerOf(endpoint) != nil
	}
	return true
}

// isDatadogIntake matches the logs intake of every Datadog site Render lists
// (https://render.com/docs/datadog#stream-logs): http-intake.logs.<site>.
func isDatadogIntake(host string) bool {
	site, ok := strings.CutPrefix(host, "http-intake.logs.")
	if !ok {
		return false
	}
	for _, suffix := range []string{"datadoghq.com", "datadoghq.eu", "ddog-gov.com"} {
		if site == suffix || strings.HasSuffix(site, "."+suffix) {
			return true
		}
	}
	return false
}

// isLogglyIntake matches Loggly's log hosts (logs-01.loggly.com and its
// regional siblings).
func isLogglyIntake(host string) bool {
	return strings.HasPrefix(host, "logs-") && strings.HasSuffix(host, ".loggly.com")
}

// Encode renders l for spec's destination: Datadog's or Loggly's JSON, or an
// RFC 5424 syslog message.
func Encode(spec Spec, l Line) []byte {
	if p := providerOf(spec.Endpoint); p != nil {
		return p.encode(l)
	}
	return FormatTo(spec.Endpoint, l, spec.Token)
}

// level is the lower-cased level label, "info" when there is none.
func level(l Line) string {
	if v := strings.ToLower(strings.TrimSpace(l.Level)); v != "" {
		return v
	}
	return "info"
}

// ddtags is Render's tag list, in its order (deploy, build, level); a tag bex
// has no id for is left out, never sent empty.
func ddtags(l Line) string {
	tags := make([]string, 0, 3)
	if l.Deploy != "" {
		tags = append(tags, "deploy:"+l.Deploy)
	}
	if l.Build != "" {
		tags = append(tags, "build:"+l.Build)
	}
	return strings.Join(append(tags, "level:"+level(l)), ",")
}

// datadog sends JSON arrays as Render does
// (https://render.com/docs/datadog#stream-logs). Datadog accepts at most 1000
// entries and 5 MB uncompressed per request.
var datadog = &provider{
	name: "datadog", maxLines: 1000, maxBytes: 4 << 20,
	request: func(u *url.URL, token string) (string, http.Header) {
		target := *u
		if target.Path == "" || target.Path == "/" {
			target.Path = "/api/v2/logs"
		}
		return target.String(), http.Header{"Content-Type": {"application/json"}, "Dd-Api-Key": {token}}
	},
	body: func(msgs [][]byte) []byte {
		return append(append([]byte{'['}, bytes.Join(msgs, []byte{','})...), ']')
	},
	encode: func(l Line) []byte {
		b, _ := json.Marshal(map[string]string{
			"message":  clip(strings.TrimRight(l.Message, "\r\n")),
			"ddsource": "render",
			"service":  l.ResourceID,
			"hostname": l.Type + "-" + l.Instance,
			"ddtags":   ddtags(l),
		})
		return b
	},
}

// loggly posts newline-delimited JSON to its bulk intake, the token in the
// path (https://documentation.solarwinds.com/en/success_center/loggly/content/admin/http-bulk-endpoint.htm):
// at most 5 MB a request.
var loggly = &provider{
	name: "loggly", maxLines: 1000, maxBytes: 4 << 20,
	request: func(u *url.URL, token string) (string, http.Header) {
		target := url.URL{Scheme: "https", Host: u.Host, Path: "/bulk/" + token + "/tag/render"}
		return target.String(), http.Header{"Content-Type": {"text/plain"}}
	},
	body: func(msgs [][]byte) []byte { return append(bytes.Join(msgs, []byte{'\n'}), '\n') },
	encode: func(l Line) []byte {
		msg := clip(strings.TrimRight(l.Message, "\r\n"))
		obj := map[string]any{}
		if strings.HasPrefix(msg, "{") {
			// A service's JSON lines keep their own fields, as Render documents.
			_ = json.Unmarshal([]byte(msg), &obj)
		}
		if len(obj) == 0 {
			obj["log"] = msg
		}
		setDefault(obj, "render_service", l.Slug)
		setDefault(obj, "render_instance", l.ResourceID+"-"+l.Instance)
		setDefault(obj, "level", level(l))
		b, _ := json.Marshal(obj)
		return b
	},
}

func setDefault(obj map[string]any, key, value string) {
	if _, ok := obj[key]; !ok {
		obj[key] = value
	}
}

// NewHTTPClient is the production client for the HTTPS intakes: it dials only
// public addresses, checked at each dial like the syslog dialer (ADR129 D3),
// ignores proxy settings, which would bypass that check, and follows no
// redirect, which would carry the token elsewhere.
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: 3 * timeout,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         netutil.SafeDialContext(timeout),
			TLSHandshakeTimeout: timeout,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     time.Minute,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// maxRetryAfter caps how long an intake's Retry-After can hold a sender.
const maxRetryAfter = time.Minute

// post sends one batch. retry reports whether a failure is worth retrying
// (network errors, 5xx, 429, 408), after wait at least; a 4xx other than
// those is the intake refusing the batch, which a retry would not change.
func (s *Sender) post(ctx context.Context, batch []queued) (ok, retry bool, wait time.Duration, reason string) {
	msgs := make([][]byte, len(batch))
	for i, q := range batch {
		msgs[i] = q.msg
	}
	endpoint, err := url.Parse(s.spec.Endpoint)
	if err != nil {
		return false, false, 0, "http_4xx"
	}
	target, header := s.prov.request(endpoint, s.spec.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(s.prov.body(msgs)))
	if err != nil {
		return false, false, 0, "http_4xx"
	}
	req.Header = header
	resp, err := s.opt.HTTP.Do(req)
	if err != nil {
		return false, true, 0, errReason(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	code := resp.StatusCode
	if code >= 200 && code < 300 {
		return true, false, 0, ""
	}
	s.noteRefusal(code)
	switch {
	case code == http.StatusTooManyRequests:
		return false, true, retryAfter(resp), "http_429"
	case code >= 500 || code == http.StatusRequestTimeout:
		return false, true, retryAfter(resp), "http_5xx"
	}
	return false, false, 0, "http_4xx"
}

// statusClass says why an intake refused a batch: a rejected credential
// (auth), a rejected payload (payload), a limit (rate_limited) or the
// intake's own fault (server). A 4xx the intake does not explain is payload.
func statusClass(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return "auth"
	case code == http.StatusTooManyRequests:
		return "rate_limited"
	case code >= 500 || code == http.StatusRequestTimeout:
		return "server"
	}
	return "payload"
}

// noteRefusal logs and counts a non-2xx answer by its class. It records the
// status, the class, the workspace and the provider only: never the token (a
// Loggly token is in the URL's path), the URL or the response body.
func (s *Sender) noteRefusal(code int) {
	class := statusClass(code)
	s.m.httpRefusal(s.prov.name, class)
	log.Printf("log-forwarder: %s refused a batch for %s: status %d (%s)", s.prov.name, s.spec.Workspace, code, class)
}

func retryAfter(resp *http.Response) time.Duration {
	n, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || n <= 0 {
		return 0
	}
	return min(time.Duration(n)*time.Second, maxRetryAfter)
}

// runHTTPS delivers batches to the intake until Close. A retryable failure
// puts the batch back at the head of the bounded queue and waits (backing off
// as a failed dial does); a refused batch is dropped and counted.
func (s *Sender) runHTTPS() {
	backoff := s.opt.MinBackoff
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.stop
		cancel()
	}()
	for {
		select {
		case <-s.wake:
		case <-s.stop:
			return
		}
		for {
			batch := s.takeBatch()
			if len(batch) == 0 {
				break
			}
			ok, retry, wait, reason := s.post(ctx, batch)
			switch {
			case ok:
				s.failing.Store(false)
				backoff = s.opt.MinBackoff
				for range batch {
					s.m.sentLine()
				}
			case retry:
				s.m.failure(reason)
				s.failing.Store(true)
				s.putBackBatch(batch)
				if !s.sleep(max(backoff, wait)) {
					return
				}
				if backoff *= 2; backoff > s.opt.MaxBackoff {
					backoff = s.opt.MaxBackoff
				}
			default:
				s.m.failure(reason)
				s.failing.Store(true)
				for range batch {
					s.m.dropped("rejected")
				}
			}
		}
	}
}
