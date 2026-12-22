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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Entry is one line read from Loki with its stream's labels.
type Entry struct {
	Time   time.Time
	Labels map[string]string
	Line   string
}

// Source reads a workspace's log lines in [start, end), oldest first, at most
// limit of them.
type Source interface {
	Query(ctx context.Context, workspaceID string, start, end time.Time, limit int) ([]Entry, error)
}

// streamTypes are the Loki stream types a log stream carries: application
// lines, Postgres and Key Value (ADR129 D2). A Postgres's lines are type app
// since w6/326 and were type postgres before. Request, build, platform and
// sandbox streams are never selected.
const streamTypes = "app|postgres|keyvalue"

// Selector is the LogQL stream selector of one workspace's streamed lines: the
// workspace's own namespace (a workspace's id is its namespace), so a line of
// another workspace is never selected.
func Selector(workspaceID string) string {
	return fmt.Sprintf("{namespace=%q, type=~%q}", workspaceID, streamTypes)
}

// Loki is a Source over Loki's query_range API.
type Loki struct {
	Base string
	HC   *http.Client
}

type lokiResponse struct {
	Data struct {
		Result []struct {
			Stream map[string]string `json:"stream"`
			Values [][2]string       `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// Query implements Source.
func (l *Loki) Query(ctx context.Context, ws string, start, end time.Time, limit int) ([]Entry, error) {
	q := url.Values{}
	q.Set("query", Selector(ws))
	q.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	q.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	q.Set("limit", strconv.Itoa(limit))
	q.Set("direction", "forward")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(l.Base, "/")+"/loki/api/v1/query_range?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	hc := l.HC
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("loki query_range: status %d", resp.StatusCode)
	}
	var out lokiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("loki query_range: %w", err)
	}
	var entries []Entry
	for _, s := range out.Data.Result {
		for _, v := range s.Values {
			ns, err := strconv.ParseInt(v[0], 10, 64)
			if err != nil {
				continue
			}
			entries = append(entries, Entry{Time: time.Unix(0, ns), Labels: s.Stream, Line: v[1]})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Time.Before(entries[j].Time) })
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}
