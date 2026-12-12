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
	"strings"
	"time"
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
}

// maxMessageBytes bounds one line's message; a longer one is cut at a rune
// boundary.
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

// clip cuts a message to maxMessageBytes at a rune boundary.
func clip(msg string) string {
	if len(msg) > maxMessageBytes {
		return strings.ToValidUTF8(msg[:maxMessageBytes], "")
	}
	return msg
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

// sdName is an RFC 5424 SD-NAME: printable US-ASCII except space, '=', ']' and
// '"', at most 32 bytes.
func sdName(v string) string {
	var b strings.Builder
	for _, r := range v {
		if r > 32 && r < 127 && r != '=' && r != ']' && r != '"' {
			b.WriteRune(r)
		}
		if b.Len() >= 32 {
			break
		}
	}
	return b.String()
}

// Format renders l as one RFC 5424 message,
//
//	<PRI>1 TIMESTAMP HOSTNAME APP-NAME PROCID MSGID STRUCTURED-DATA MSG
//
// as Render's example shows (`<6>1 2021-03-31T16:00:00-08:00 test-service
// cron-12345 74440 cron-12345 - hello this is a test`): facility 0, so PRI is
// the severity; the service slug is the hostname; the type and instance are
// the app name; the resource id is the message id. A token goes in the
// structured data as an element named by the token (ADR129 D4).
func Format(l Line, token string) []byte {
	app := header(l.Type+"-"+l.Instance, 48)
	sd := "-"
	if name := sdName(token); name != "" {
		sd = "[" + name + "]"
	}
	msg := clip(strings.TrimRight(l.Message, "\r\n"))
	return fmt.Appendf(nil, "<%d>1 %s %s %s - %s %s %s",
		Severity(l.Level), l.Time.UTC().Format(time.RFC3339Nano), header(l.Slug, 255), app, header(l.ResourceID, 32), sd, msg)
}

// Frame is RFC 5425's octet-counting frame for one message: its length in
// bytes, a space, then the message, so a message with a newline in it stays
// one message.
func Frame(msg []byte) []byte {
	return append(fmt.Appendf(nil, "%d ", len(msg)), msg...)
}
