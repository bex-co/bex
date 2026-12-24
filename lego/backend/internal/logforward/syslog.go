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

// Package logforward is the log stream forwarder (w6/m1002, docs/ADR129): it
// reads each streaming workspace's application, Postgres and Key Value log
// lines from Loki, formats them as Render's RFC 5424 syslog lines and writes
// them over TLS to the endpoint the workspace chose, honoring the workspace
// default and the per-resource overrides in internal/logstreams.
package logforward

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Line is one log line on its way to a destination.
type Line struct {
	Time time.Time
	// Level is the line's Loki `level` label (Render's eight levels).
	Level string
	// Slug is the service's name, the syslog HOSTNAME.
	Slug string
	// Type is the resource's type word (web, pserv, worker, cron, postgres,
	// keyvalue) and Instance the pod's suffix: together the APP-NAME.
	Type     string
	Instance string
	// ResourceID is the MSGID.
	ResourceID string
	Message    string
	// Deploy and Build are the ids of the deploy the line's instance runs and
	// of that deploy's build, "" where bex has none (Datadog's `deploy:` and
	// `build:` tags).
	Deploy, Build string
}

// maxMessageBytes bounds one line's message; a longer one is cut at a rune
// boundary, and NUL and invalid bytes are dropped at any length (clip).
const maxMessageBytes = 32 << 10

// severity maps Render's log levels to RFC 5424 severities; a line with no
// recognized level is informational.
var severity = map[string]int{
	"emergency": 0, "emerg": 0, "alert": 1, "critical": 2, "crit": 2, "fatal": 2,
	"error": 3, "err": 3, "warning": 4, "warn": 4, "notice": 5, "info": 6, "debug": 7, "trace": 7,
}

// Severity is the RFC 5424 severity of a Loki level label.
func Severity(level string) int {
	if s, ok := severity[strings.ToLower(strings.TrimSpace(level))]; ok {
		return s
	}
	return 6
}

// clip makes a message text every destination can carry: NUL and invalid
// bytes dropped at any length, then cut to maxMessageBytes at a rune
// boundary (core.BoundText). Gating the cleanup on length sent a short
// binary log line out raw in the RFC 5424 message, malformed for receivers.
func clip(msg string) string {
	return core.BoundText(msg, maxMessageBytes)
}

// header cleans a syslog header field: printable US-ASCII without spaces, at
// most max bytes, "-" when nothing is left.
func header(v string, max int) string {
	var b strings.Builder
	for _, r := range v {
		if r > 32 && r < 127 {
			b.WriteRune(r)
		}
		if b.Len() >= max {
			break
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}

// sdSafe reports whether token fits an SD-NAME whole: 1 to 32 printable
// US-ASCII bytes other than space, '=', ']' and '"'.
func sdSafe(token string) bool {
	if token == "" || len(token) > 32 {
		return false
	}
	for _, r := range token {
		if r <= 32 || r >= 127 || r == '=' || r == ']' || r == '"' {
			return false
		}
	}
	return true
}

// sdParam escapes an SD-PARAM value as RFC 5424 section 6.3.3 asks.
func sdParam(v string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, `]`, `\]`).Replace(v)
}

// dialect is where a syslog provider reads the log stream token, chosen by the
// endpoint's host (ADR129 D8e). dialectDefault is Papertrail and every host
// bex does not recognize.
type dialect int

const (
	dialectDefault dialect = iota
	dialectNewRelic
	dialectSumoLogic
	dialectSolarWinds
	dialectCoralogix
	dialectLaunchDarkly
)

// dialectOf recognizes the documented syslog hosts of the five providers that
// publish a token format. endpoint is host:port.
func dialectOf(endpoint string) dialect {
	host := strings.ToLower(strings.TrimSpace(endpoint))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(host, ".")
	switch {
	case host == "newrelic.syslog.nr-data.net", host == "newrelic.syslog.eu.nr-data.net", host == "newrelic.syslog.jp.nr-data.net":
		return dialectNewRelic
	case strings.HasPrefix(host, "syslog.collection.") && strings.HasSuffix(host, ".sumologic.com"):
		return dialectSumoLogic
	case strings.HasPrefix(host, "syslog.collector.") && strings.HasSuffix(host, ".cloud.solarwinds.com"):
		return dialectSolarWinds
	case strings.HasPrefix(host, "syslog.") && (strings.HasSuffix(host, ".coralogix.com") || strings.HasSuffix(host, ".coralogix.us") || strings.HasSuffix(host, ".coralogix.in")):
		return dialectCoralogix
	case host == "syslog.observability.app.launchdarkly.com", host == "syslog.observability.app.eu.launchdarkly.com":
		return dialectLaunchDarkly
	}
	return dialectDefault
}

// FormatTo renders l as one RFC 5424 message,
//
//	<PRI>1 TIMESTAMP HOSTNAME APP-NAME PROCID MSGID STRUCTURED-DATA MSG
//
// as Render's example shows (`<6>1 2021-03-31T16:00:00-08:00 test-service
// cron-12345 74440 cron-12345 - hello this is a test`): facility 0, so PRI is
// the severity; the service slug is the hostname; the type and instance are
// the app name; the resource id is the message id. A token of 32 or fewer
// SD-safe bytes goes in the structured data as an element named by the token
// (ADR129 D4); any other goes whole in front of the message, as Sumo Logic's
// documented fallback does, never cut. The endpoint's host can move the token,
// as the provider's published syslog format reads it (ADR129 D8e); an empty
// endpoint is the default placement.
func FormatTo(endpoint string, l Line, token string) []byte {
	token = strings.TrimSpace(token)
	app := header(l.Type+"-"+l.Instance, 48)
	msgID := header(l.ResourceID, 32)
	sd := "-"
	msg := clip(strings.TrimRight(l.Message, "\r\n"))
	switch d := dialectOf(endpoint); {
	case token == "":
	case d == dialectNewRelic:
		msg = "nrLicenseKey=" + token + " " + msg
	case d == dialectSumoLogic:
		if !strings.Contains(token, "@") {
			token += "@41123"
		}
		msg = token + " " + msg
	case d == dialectSolarWinds:
		if !strings.Contains(token, "@") {
			token += "@41058"
		}
		sd = "[" + token + "]"
	case d == dialectCoralogix:
		sd = fmt.Sprintf(`[coralogix@1 private_key="%s" application_name="%s" subsystem_name="%s"]`,
			sdParam(token), sdParam(header(l.Slug, 255)), sdParam(header(l.Type, 32)))
	case d == dialectLaunchDarkly:
		app, msgID = header(token, 255), header(token, 255)
	case sdSafe(token):
		sd = "[" + token + "]"
	default:
		msg = token + " " + msg
	}
	return fmt.Appendf(nil, "<%d>1 %s %s %s - %s %s %s",
		Severity(l.Level), l.Time.UTC().Format(time.RFC3339Nano), header(l.Slug, 255), app, msgID, sd, msg)
}

// Frame is RFC 5425's octet-counting frame for one message: its length in
// bytes, a space, then the message, so a message with a newline in it stays
// one message.
func Frame(msg []byte) []byte {
	return append(fmt.Appendf(nil, "%d ", len(msg)), msg...)
}
