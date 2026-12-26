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
	"strings"
	"testing"
	"time"
)

var providerLine = Line{
	Time: time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC), Level: "info", Slug: "my-svc", Type: "web", Instance: "abc12",
	ResourceID: "srv-1", Message: "hello",
}

// The default dialect's bytes, pinned before the per-provider dialects were
// added: Papertrail, an unrecognized host and a short SD-safe token.
func TestDefaultDialectKeepsItsBytes(t *testing.T) {
	for _, endpoint := range []string{"", "logs7.papertrailapp.com:12345", "syslog.example.com:6514"} {
		if got, want := string(FormatTo(endpoint, providerLine, "")), "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - hello"; got != want {
			t.Errorf("%q no token = %q, want %q", endpoint, got, want)
		}
		if got, want := string(FormatTo(endpoint, providerLine, "tok-1")), "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 [tok-1] hello"; got != want {
			t.Errorf("%q token = %q, want %q", endpoint, got, want)
		}
	}
	if got, want := string(FormatTo("", providerLine, strings.Repeat("a", 32))), "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 ["+strings.Repeat("a", 32)+"] hello"; got != want {
		t.Errorf("32-byte token = %q", got)
	}
}

func TestALongOrUnsafeTokenArrivesWholeInTheBody(t *testing.T) {
	for _, token := range []string{strings.Repeat("k", 40), "a=b", `a"b`} {
		want := "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - " + token + " hello"
		if got := string(FormatTo("syslog.example.com:6514", providerLine, token)); got != want {
			t.Errorf("token %q = %q, want %q", token, got, want)
		}
	}
}

// Each provider's published example (ADR129 D8e), through the sender and the
// TLS framing into a receiver that records what arrived.
func TestEachProviderReadsTheTokenWhereItsFormatPutsIt(t *testing.T) {
	// Sumo Logic's tokens are 64 characters, past the 32-byte SD-NAME limit.
	sumo := strings.Repeat("s", 58) + "@41123"
	sumoBare := strings.Repeat("S", 64)
	cases := []struct {
		name, endpoint, token, want string
	}{
		{"papertrail", "logs7.papertrailapp.com:12345", "", "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - hello"},
		{"new relic", "newrelic.syslog.nr-data.net:6514", "NRKEY", "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - nrLicenseKey=NRKEY hello"},
		{"new relic eu", "newrelic.syslog.eu.nr-data.net:6514", "NRKEY", "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - nrLicenseKey=NRKEY hello"},
		{"sumo logic", "syslog.collection.us2.sumologic.com:6514", sumo, "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - " + sumo + " hello"},
		{"sumo logic, no @", "syslog.collection.us2.sumologic.com:6514", sumoBare, "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 - " + sumoBare + "@41123 hello"},
		{"solarwinds", "syslog.collector.na-01.cloud.solarwinds.com:6514", "swtok", "<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 [swtok@41058] hello"},
		{"coralogix", "syslog.eu2.coralogix.com:6514", "cxkey", `<6>1 2026-12-13T08:00:00Z my-svc web-abc12 - srv-1 [coralogix@1 private_key="cxkey" application_name="my-svc" subsystem_name="web"] hello`},
		{"launchdarkly", "syslog.observability.app.launchdarkly.com:34302", "proj-id", "<6>1 2026-12-13T08:00:00Z my-svc proj-id - proj-id - hello"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ca := newTestCert(t)
			r := newReceiver(t, ca, false)
			spec := Spec{Workspace: "tea-a", Endpoint: c.endpoint, Token: c.token}
			s := NewSender(spec, dialerTo(ca, map[string]string{c.endpoint: r.ln.Addr().String()}),
				Options{Buffer: 5, MinBackoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond}, NewMetrics(nil))
			t.Cleanup(s.Close)
			s.Enqueue(Encode(spec, providerLine))
			if got := r.wait(t, 1); got[0] != c.want {
				t.Fatalf("received\n %s\nwant\n %s", got[0], c.want)
			}
		})
	}
}

func TestAnUnrecognizedHostIsNotAProviderDialect(t *testing.T) {
	for _, h := range []string{"syslog.collection.us2.sumologic.com.evil.test:6514", "evil.test:6514", "syslog.coralogix.com.evil.test:6514", "newrelic.syslog.nr-data.net.evil.test:6514"} {
		if dialectOf(h) != dialectDefault {
			t.Errorf("%s recognized", h)
		}
	}
}
