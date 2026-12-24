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

package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// On the pinned Loki (BEX_TEST_LOKI_URL), a project view of 100 web services
// (w4/m886, Render's cap) reads its newest page, a text search and its
// instance values across all of them through GraphQL logs and logLabelValues,
// as the dashboard reads them, each well inside the 18 s scan budget a single
// resource's read has (lokiScanBudget). Each service
// logged 30 app lines and 10 request lines in the last hour. Its level
// values are Render's list, read from no store (w6/344).
func TestProjectViewOfAHundredResourcesOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ns := fmt.Sprintf("w4-m886-%d", time.Now().UnixNano())
	now := time.Now().UTC()
	since := now.Add(-time.Hour)

	var objs []client.Object
	var resources []savedsearch.Resource
	var streams []map[string]any
	for i := range maxLogResources {
		id := fmt.Sprintf("srv-scale%03d", i)
		app := sampleApp(id)
		app.Namespace = ns
		app.Spec.Type = appv1alpha1.TypeWebService
		app.CreationTimestamp = metav1.NewTime(now.Add(-2 * time.Hour))
		objs = append(objs, app)
		resources = append(resources, savedsearch.Resource{ID: id, Name: id, Type: appv1alpha1.TypeWebService})
		for _, level := range []string{"info", "error"} {
			var values [][2]string
			for n := range 15 {
				at := since.Add(time.Duration(n*4)*time.Minute + time.Duration(i)*time.Second)
				msg := fmt.Sprintf("%s line %d of %s", level, n, id)
				if i%10 == 0 && n == 7 {
					msg += " needle"
				}
				values = append(values, [2]string{strconv.FormatInt(at.UnixNano(), 10), msg})
			}
			streams = append(streams, map[string]any{
				"stream": map[string]string{"namespace": ns, "app": id, "container": "app", "pod": id + "-1", "type": LogTypeApp, "level": level},
				"values": values,
			})
		}
		var requests [][2]string
		for n := range 10 {
			at := since.Add(time.Duration(n*5)*time.Minute + time.Duration(i)*time.Second + time.Millisecond)
			record, _ := json.Marshal(map[string]any{"RequestHost": id + ".onbex.co", "RequestPath": "/"})
			requests = append(requests, [2]string{strconv.FormatInt(at.UnixNano(), 10), string(record)})
		}
		streams = append(streams, map[string]any{
			"stream": map[string]string{"namespace": ns, "app": id, "type": LogTypeRequest, "method": "GET", "status": "200", "level": "info"},
			"values": requests,
		})
	}
	body, _ := json.Marshal(map[string]any{"streams": streams})
	resp, err := http.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	svc := newService(nil, objs...)
	svc.Namespace = ns
	requests := &countingTransport{next: http.DefaultTransport}
	hc := &http.Client{Transport: requests, Timeout: 30 * time.Second}
	svc.History = NewLokiSource(base, hc)
	svc.LabelValues = NewLokiLabelValuesSource(base, hc)
	svc.Projects = &fakeProject{workspace: "tea-home", resources: resources}
	ctx := context.Background()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	view := fmt.Sprintf(`project:"prj-observed", startTime:%q, endTime:%q`, since.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	// readField decodes one GraphQL field's answer over the view into out.
	readField := func(field, args, selection string, out any) {
		t.Helper()
		raw, _ := json.Marshal(runQuery(t, schema, "{ "+field+"("+view+args+") "+selection+" }")[field])
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s: %v", field, err)
		}
	}
	type logList struct {
		HasMore   bool
		Logs      []struct{ Resource string }
		Resources []struct{ ID string }
	}
	readPage := func(args string) (page logList) {
		readField("logs", args, "{ hasMore logs { resource } resources { id } }", &page)
		return page
	}
	readValues := func(label string) (values []string) {
		readField("logLabelValues", fmt.Sprintf(`, label:%q`, label), "", &values)
		return values
	}

	// The store indexes a push within a moment; ask until it answers.
	for range 50 {
		if entries, _ := svc.History(ctx, ns, LogQuery{App: resources[len(resources)-1].ID, Since: since, End: now, Limit: 1}); len(entries) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	timed := func(what string, read func() error) {
		t.Helper()
		started, sent := time.Now(), requests.n.Load()
		if err := read(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		took := time.Since(started)
		t.Logf("%s over %d resources: %v, %d Loki requests", what, len(resources), took.Round(time.Millisecond), requests.n.Load()-sent)
		if took > lokiScanBudget {
			t.Fatalf("%s took %v, over the %v a single resource's read may scan", what, took, lokiScanBudget)
		}
	}
	timed("newest page", func() error {
		page := readPage("")
		if len(page.Resources) != maxLogResources || len(page.Logs) != projectLogPageSize || !page.HasMore {
			return fmt.Errorf("read %d resources, %d lines, hasMore %v; want %d, %d, true", len(page.Resources), len(page.Logs), page.HasMore, maxLogResources, projectLogPageSize)
		}
		// The newest lines are the last services' (each service's lines are
		// a second later than the one before it).
		if got := page.Logs[0].Resource; got != resources[len(resources)-1].ID {
			return fmt.Errorf("newest line is %s's, want %s's", got, resources[len(resources)-1].ID)
		}
		return nil
	})
	timed("text search", func() error {
		page := readPage(`, text:"needle"`)
		// Every tenth service logged the needle once at info and once at error.
		if want := 2 * maxLogResources / 10; len(page.Logs) != want || page.HasMore {
			return fmt.Errorf("search found %d lines, hasMore %v; want %d, false", len(page.Logs), page.HasMore, want)
		}
		return nil
	})
	timed("instance values", func() error {
		values := readValues(LabelInstance)
		if len(values) != maxLogResources {
			return fmt.Errorf("%d instances, want %d", len(values), maxLogResources)
		}
		return nil
	})
	// Level answers Render's list without reading the store (w6/344).
	timed("level values", func() error {
		sent := requests.n.Load()
		values := readValues(LabelLevel)
		if !slices.Equal(values, renderLevels) || requests.n.Load() != sent {
			return fmt.Errorf("levels %v after %d Loki requests, want Render's %v after none", values, requests.n.Load()-sent, renderLevels)
		}
		return nil
	})
}

// countingTransport counts the requests sent through it.
type countingTransport struct {
	next http.RoundTripper
	n    atomic.Int64
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.next.RoundTrip(r)
}
