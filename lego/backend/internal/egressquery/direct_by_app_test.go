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

package egressquery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w5/m777: DirectByApp sums an app's direct counters across the nodes that
// hold them, and leaves out an app whose counter went down in the window: a
// lost counter would otherwise read as its whole total sent again, and
// suspend a Free web service for traffic it never sent.
func TestDirectByAppOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	series := map[string]string{
		// 1 and 2 bytes a second on two nodes: 600 + 1200 in the 600 s window.
		`{app_id="srv-a",instance="node-1"}`: "0+15x100",
		`{app_id="srv-a",instance="node-2"}`: "0+30x100",
		// Restored lower than it was mid-window: left out, never counted.
		`{app_id="srv-lost",instance="node-1"}`: "0+15x70 100+15x30",
		// Nothing sent: present at zero.
		`{app_id="srv-idle",instance="node-1"}`: "500x100",
	}
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n")
	for labels, values := range series {
		fmt.Fprintf(&b, "      - series: 'bex_app_direct_egress_bytes_total%s'\n        values: '%s'\n", labels, values)
	}
	fmt.Fprintf(&b, "    promql_expr_test:\n      - expr: '%s'\n        eval_time: 1200s\n        exp_samples:\n", DirectByApp(600))
	b.WriteString("          - labels: '{app_id=\"srv-a\"}'\n            value: 1800\n")
	b.WriteString("          - labels: '{app_id=\"srv-idle\"}'\n            value: 0\n")
	path := filepath.Join(t.TempDir(), "direct_by_app.yml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(promtool, "test", "rules", path).CombinedOutput(); err != nil {
		t.Fatalf("promtool: %v\n%s", err, out)
	}
}

// DirectEgressByApp asks DirectByApp over its window and keys each app's bytes
// by its app id, rounded down: increase() extrapolates to fractions, and a
// byte the meter did not see must not tip a service over the threshold.
func TestDirectEgressByAppKeysWholeBytesByApp(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, r *http.Request) {
		query = r.FormValue("query")
		_, _ = writer.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[` +
			`{"metric":{"app_id":"srv-a"},"value":[1,"2.9"]},{"metric":{"app_id":"srv-b"},"value":[1,"0"]}]}}`))
	}))
	defer server.Close()
	got, err := DirectEgressByApp(context.Background(), server.Client(), server.URL, 24*time.Hour, time.Unix(1, 0))
	if err != nil || len(got) != 2 || got["srv-a"] != 2 || got["srv-b"] != 0 {
		t.Fatalf("DirectEgressByApp = (%v, %v), want srv-a 2 and srv-b 0", got, err)
	}
	if query != DirectByApp(86400) {
		t.Errorf("query = %q, want DirectByApp over a day", query)
	}
}

func TestInstantByRejectsAmbiguousSamples(t *testing.T) {
	for name, result := range map[string]string{
		"no label": `[{"metric":{},"value":[1,"1"]}]`,
		"repeated": `[{"metric":{"app_id":"srv-a"},"value":[1,"1"]},{"metric":{"app_id":"srv-a"},"value":[1,"2"]}]`,
		"negative": `[{"metric":{"app_id":"srv-a"},"value":[1,"-1"]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":` + result + `}}`))
			}))
			defer server.Close()
			if _, err := instantBy(context.Background(), server.Client(), server.URL, "q", "app_id", time.Now()); err == nil {
				t.Fatal("instantBy accepted an ambiguous sample")
			}
		})
	}
}
