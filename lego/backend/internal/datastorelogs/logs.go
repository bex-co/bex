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

// Package datastorelogs holds the direct-pod log read path shared by the
// managed datastore features. Postgres (CNPG) and Key Value (Valkey) both
// expose a Render-compatible "logs for one managed instance" verb over the same
// mechanism — read each pod's container stream, filter, merge, cap — and differ
// only in which container carries the process log and which type label the
// entries are stamped with.
//
// Collect is the adapters' own fallback: in production both features delegate
// to the generic logs core, which reads Loki or, without it, the same pods
// through ParseLine. Collect serves isolated tests and a Key Value addressed
// by a name rather than its id.
package datastorelogs

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The datastore kinds: which rule ParseLine reads a line by, shared with the
// generic logs feature so both paths read a managed instance the same way.
// TypeLabel names the `type` label each kind's lines carry.
const (
	KindPostgres = "postgres"
	KindKeyValue = "keyvalue"
)

// TypeLabel is the `type` label a kind's lines carry. A Postgres's are `app`,
// as Render labels every line of a database's Logs (w6/326,
// docs/render-artifacts/postgres-wal-settings.md); a Key Value's keep bex's
// `keyvalue`.
func TypeLabel(kind string) string {
	if kind == KindPostgres {
		return "app"
	}
	return kind
}

const (
	// DefaultLimit applies when a query does not ask for a size.
	DefaultLimit = 20
	// MaxLimit caps a caller's request: this path reads whole pod streams, so
	// the ceiling bounds both the API response and the read itself.
	MaxLimit = 100
)

// Query is the filter set for a managed datastore log read. It mirrors the
// managed subset of the generic logs query; HTTP request-log filters do not
// apply to a database process stream.
type Query struct {
	Search    string
	Since     time.Time
	End       time.Time
	Limit     int64
	Direction string
	Instance  []string // restrict to these pod names (empty = all pods)

	// Optional raw transport inputs resolved AFTER resource authorization via
	// Resolve() so unauthorized or nonexistent-ID callers receive 403/404 before
	// input validation runs (w36/m843 t005, w34-routine/224).
	StartTimeRaw *string
	EndTimeRaw   *string
	LimitRaw     *string // nil when omitted; "" (`?limit=`) is refused
	LimitPtr     *int
}

// Resolve parses any deferred raw transport inputs (StartTimeRaw, EndTimeRaw,
// LimitRaw, LimitPtr) into Since, End, and Limit. Callers run this AFTER
// authorizing the target datastore so unauthorized callers receive 403/404
// before parameter validation.
func (q *Query) Resolve() error {
	if q.LimitRaw != nil {
		n, err := core.ParseLimitRange64("limit", *q.LimitRaw, MaxLimit)
		if err == nil && *q.LimitRaw == "" {
			err = core.CheckLimitRange(0, MaxLimit)
		}
		if err != nil {
			return err
		}
		q.Limit = n
		q.LimitRaw = nil
	}
	if q.LimitPtr != nil {
		if err := core.CheckLimitRange(int64(*q.LimitPtr), MaxLimit); err != nil {
			return err
		}
		q.Limit = int64(*q.LimitPtr)
		q.LimitPtr = nil
	}
	if q.StartTimeRaw != nil || q.EndTimeRaw != nil {
		since, end, err := core.ParseTimeWindowArg(q.StartTimeRaw, q.EndTimeRaw)
		if err != nil {
			return err
		}
		q.Since, q.End = since, end
		q.StartTimeRaw, q.EndTimeRaw = nil, nil
	}
	return nil
}

// Entry is one datastore log line in Render's log shape.
type Entry struct {
	Timestamp string            `json:"timestamp,omitempty"`
	Message   string            `json:"message"`
	Labels    map[string]string `json:"labels,omitempty"`
}

// Source is the narrow cross-feature seam that lets the dedicated datastore
// compatibility adapters reuse the generic logs core without importing the logs
// package.
type Source func(context.Context, string, Query) ([]Entry, error)

// Instance identifies one managed datastore's pods and how to read them.
type Instance struct {
	Namespace string
	Name      string // the CR name, stamped as the "service" label
	Kind      string // KindPostgres or KindKeyValue; TypeLabel(Kind) is the "type" label
	Container string // the container within each pod carrying the process log
	Pods      []string
	PodLogs   core.PodLogSource
}

// Collect reads the instance's pod logs and returns them oldest-first, capped
// at the query's limit. A pod whose stream cannot be read is skipped rather
// than failing the whole read: a pod that has restarted or been reaped just
// goes missing.
func Collect(ctx context.Context, in Instance, q Query) ([]Entry, error) {
	if q.Limit <= 0 {
		q.Limit = DefaultLimit
	}
	if q.Limit > MaxLimit {
		q.Limit = MaxLimit
	}

	searchLower := strings.ToLower(q.Search)
	// Empty-but-non-nil: a datastore with no matching log lines answers a
	// declared array, so it must be [] on every surface that nests this result
	// rather than `null` (w4/m116/t006).
	out := []Entry{}
	for _, pod := range in.Pods {
		if len(q.Instance) > 0 && !slices.Contains(q.Instance, pod) {
			continue
		}
		entries, err := in.readPod(ctx, pod, q.Limit)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if searchLower != "" && !strings.Contains(strings.ToLower(e.Message), searchLower) {
				continue
			}
			if !q.within(e.Timestamp) {
				continue
			}
			out = append(out, e)
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	if lim := q.Limit; int64(len(out)) > lim {
		if q.Direction == core.DirectionForward {
			out = out[:lim]
		} else {
			out = out[int64(len(out))-lim:]
		}
	}
	return out, nil
}

// within reports whether an entry's timestamp, which parseLine parsed, falls
// inside the query window.
func (q Query) within(timestamp string) bool {
	if q.Since.IsZero() && q.End.IsZero() {
		return true
	}
	t, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return false
	}
	if !q.Since.IsZero() && t.Before(q.Since) {
		return false
	}
	return q.End.IsZero() || !t.After(q.End)
}

func (in Instance) readPod(ctx context.Context, pod string, tail int64) ([]Entry, error) {
	rc, err := in.PodLogs(ctx, in.Namespace, pod, in.Container, tail)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	var entries []Entry
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if e, keep := in.parseLine(pod, sc.Text()); keep {
			entries = append(entries, e)
		}
	}
	return entries, sc.Err()
}

// ParseLine reads one raw line of a datastore pod's log, the rule both direct
// reads apply, this package's and the logs service's (w5/m122): its stamp and
// message, unwrapped by CNPGLine for Postgres with its level. keep is false for
// a line without the kubelet's stamp, which is the kubelet's own answer, and
// for CNPG's operational chatter.
func ParseLine(kind, line string) (ts, msg, level string, keep bool) {
	ts, msg, ok := core.SplitPodLogLine(line)
	if !ok {
		return "", "", "", false
	}
	switch kind {
	case KindPostgres:
		if msg, level, keep = CNPGLine(msg); !keep {
			return "", "", "", false
		}
	case KindKeyValue:
		level = ValkeyLevel(msg)
	}
	return ts, msg, level, true
}

// valkeyLine is the prefix Valkey writes on each of its own log lines,
// "<pid>:<role> <date> <time> <marker> ", whose marker is the line's severity.
var valkeyLine = regexp.MustCompile(`^\d+:[XCSM] \d{2} [A-Z][a-z]{2} \d{4} \d{2}:\d{2}:\d{2}\.\d{3} ([.*#-]) `)

// ValkeyLevel maps a Valkey line's severity marker onto the shipper's level
// vocabulary (w5/m139): # warning, * notice → info, - verbose and . debug →
// debug. A line without Valkey's prefix (its start-up banner) has no level,
// as a Postgres line that is not a record has none. The log shipper's
// type=keyvalue pipeline applies the same rule; both are tested against one
// fixture file.
func ValkeyLevel(line string) string {
	m := valkeyLine.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	switch m[1] {
	case "#":
		return "warning"
	case "*":
		return "info"
	default:
		return "debug"
	}
}

func (in Instance) parseLine(pod, line string) (Entry, bool) {
	ts, msg, level, keep := ParseLine(in.Kind, line)
	if !keep {
		return Entry{}, false
	}
	labels := map[string]string{
		"service":  in.Name,
		"instance": pod,
		"type":     TypeLabel(in.Kind),
	}
	if level != "" {
		labels["level"] = level
	}
	return Entry{Timestamp: ts, Message: msg, Labels: labels}, true
}

// CNPGLine unwraps one line of a CNPG postgres container (w8/030), by the
// allow-list the log shipper's database_logs pipeline applies (w5/m122; one
// fixture file tests both). That container's PID 1 is CNPG's instance
// manager: it logs its own JSON, re-emits PostgreSQL's csvlog as
// logger=postgres msg=record with the line under record, and logs post-upgrade
// extension updates under logger=extension-upgrade (w3/m724). A record becomes
// the stderr line Render's PostgreSQL writes, recordPrefix then the severity
// and message, with its severity as the level; an extension-upgrade entry
// with a non-empty string msg is formatted as "extension-upgrade: <msg>" with
// CNPG's level; a line that is not a JSON object passes unchanged; any other
// JSON is the manager's and is dropped (keep=false), as is a record of a
// session over the Pod's own socket (localSession) and a reload's line about
// one of CNPG's own parameters (cnpgParameter). It reads the line as the
// shipper's JSON stage does: exact keys, any value types.
func CNPGLine(line string) (message, level string, keep bool) {
	var entry map[string]any
	if json.Unmarshal([]byte(line), &entry) != nil {
		return line, "", true
	}
	if entry["logger"] == "extension-upgrade" {
		msg, ok := entry["msg"].(string)
		if !ok || msg == "" {
			return "", "", false
		}
		return "extension-upgrade: " + msg, cnpgManagerLevel(field(entry["level"])), true
	}
	record, isRecord := entry["record"].(map[string]any)
	if entry["logger"] != "postgres" || entry["msg"] != "record" || !isRecord {
		return "", "", false
	}
	if field(record["connection_from"]) == localSession || strings.HasPrefix(field(record["message"]), cnpgParameter) {
		return "", "", false
	}
	severity := field(record["error_severity"])
	message = recordPrefix(record) + severity + ":  " + field(record["message"])
	if detail := field(record["detail"]); detail != "" {
		message += " DETAIL:  " + detail
	}
	if hint := field(record["hint"]); hint != "" {
		message += " HINT:  " + hint
	}
	return message, postgresLevel(severity), true
}

// recordPrefix writes a record's session the way Render's log_line_prefix,
// `[%c-%l] user=%u,db=%d,app=%a,client=%h,`, starts each of its lines
// (docs/render-artifacts/postgres-wal-settings.md, w6/312): the session id and
// the line's number in it, then the role, database, application and client
// host. A session not yet authenticated, or with no application name, reads
// [unknown] there, and a process without a client connection (the
// checkpointer, an autovacuum worker, the postmaster) leaves all four empty,
// as PostgreSQL's prefix does. csvlog names the client as host:port, and the
// prefix names only the host.
func recordPrefix(record map[string]any) string {
	var user, db, app, client string
	if from := field(record["connection_from"]); from != "" {
		user = cmp.Or(field(record["user_name"]), unknown)
		db = cmp.Or(field(record["database_name"]), unknown)
		app = cmp.Or(field(record["application_name"]), unknown)
		client = clientPort.ReplaceAllString(from, "")
	}
	return fmt.Sprintf("[%s-%s] user=%s,db=%s,app=%s,client=%s,",
		field(record["session_id"]), field(record["session_line_num"]), user, db, app, client)
}

// clientPort is the ":port" csvlog appends to a TCP client's host.
var clientPort = regexp.MustCompile(`:[0-9]+$`)

// unknown is what PostgreSQL's prefix writes for a session's empty role,
// database or application name.
const unknown = "[unknown]"

// localSession is the client csvlog names for a session over PostgreSQL's
// Unix socket. Inside a CNPG Pod only bex's own processes reach it, and a
// tenant connects over TCP. The instance manager opens one every 10 s, about
// 1,500 lines an hour with connections logged (w6/312); pg_isready's start
// the Pod, and the metrics exporter's first scrapes on a new database logged
// a burst of FATAL "role cnpg_metrics_exporter does not exist" (w10/067).
const localSession = "[local]"

// cnpgParameter starts the line PostgreSQL writes at a configuration reload
// for a parameter of CNPG's own, such as cnpg.config_sha256, the hash of the
// configuration it generates: `parameter "cnpg.config_sha256" changed to
// "<hash>"`. It is the operator's bookkeeping, which no Render database
// carries, so it is dropped while the reload's other `parameter "…" changed`
// lines stay (w8-routine/485).
const cnpgParameter = `parameter "cnpg.`

// cnpgManagerLevel maps a CNPG instance-manager JSON level onto the shipper's
// level vocabulary, matching the database_logs pipeline's template.
func cnpgManagerLevel(level string) string {
	switch level {
	case "error":
		return "error"
	case "warning", "warn":
		return "warning"
	case "debug":
		return "debug"
	default:
		return "info"
	}
}

// field renders one record value as the shipper's template does: absent or
// null as nothing, a string as itself, a number in plain decimal, and any
// other value as its JSON.
func field(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// postgresLevel maps a PostgreSQL error_severity onto the shipper's level
// vocabulary.
func postgresLevel(severity string) string {
	switch severity {
	case "ERROR", "FATAL", "PANIC":
		return "error"
	case "WARNING":
		return "warning"
	case "LOG", "INFO", "NOTICE":
		return "info"
	default:
		return "debug"
	}
}
