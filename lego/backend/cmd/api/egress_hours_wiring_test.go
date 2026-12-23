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

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w27/008: the hours one bex-api has read are in bex-db for the next one. Without
// it every rollout's first bandwidth read of a service is of the whole month.
func TestMonthToDateBandwidthOutlivesTheProcess(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool := openControlPlaneDB(ctx, uri)
	defer pool.Close()
	st := store.NewPGStore(pool)
	if _, err := pool.Exec(ctx, `TRUNCATE egress_hours`); err != nil {
		t.Fatal(err)
	}
	endedHours := 0 // range queries, which only ended hours take
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/query_range") {
			endedHours++
			_, _ = io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[[`+r.URL.Query().Get("end")+`,"7"]]}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	}))
	defer prom.Close()
	at := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	for _, process := range []struct {
		name string
		want bool // whether it asks Prometheus for ended hours
	}{{"the first process", true}, {"the next one", false}} {
		endedHours = 0
		deps := &api.Deps{}
		wireObservability(deps, &Config{PromURL: prom.URL}).Store = st
		sent, _, err := deps.MonthToDateBandwidth(ctx, egressquery.App("srv-one", []string{"r@kubernetes"}, false), at.Add(-30*time.Hour), at)
		if err != nil || sent.HTTP != 7 {
			t.Errorf("%s = %+v, %v, want 7 bytes", process.name, sent, err)
		}
		if (endedHours > 0) != process.want {
			t.Errorf("%s asked Prometheus for ended hours %d times", process.name, endedHours)
		}
	}
	if wireObservability(&api.Deps{}, &Config{}) != nil {
		t.Error("a reader without Prometheus")
	}
}
