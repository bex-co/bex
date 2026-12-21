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

package apps

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/id/idtest"
)

// w8-routine/467: an etcd restore re-creates every App with a fresh
// creationTimestamp. A service reads the creation its srv- id records, on the
// view, the time-window filters and its custom domains, as Render's createdAt
// never moves; a service created today still reads its own second.
func TestRestoredServiceReadsItsIDsCreationTime(t *testing.T) {
	minted := time.Date(2026, 11, 3, 8, 56, 37, 0, time.UTC)
	today := time.Date(2026, 12, 21, 9, 0, 5, 0, time.UTC)
	restored := appWithHosts("hello-go", "www.example.com")
	restored.Labels = map[string]string{core.LabelAppID: idtest.At(ids.Service, minted)}
	restored.CreationTimestamp = metav1.NewTime(time.Date(2026, 12, 18, 9, 13, 34, 0, time.UTC))
	fresh := sampleApp("fresh")
	fresh.Labels = map[string]string{core.LabelAppID: idtest.At(ids.Service, today)}
	fresh.CreationTimestamp = metav1.NewTime(today)
	svc, _ := newService(nil, restored, fresh)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	list := func(query string) map[string]string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services"+query, nil))
		var page []struct {
			Service struct{ Name, CreatedAt string } `json:"service"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/services%s = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
		}
		out := map[string]string{}
		for _, p := range page {
			out[p.Service.Name] = p.Service.CreatedAt
		}
		return out
	}
	if got := list(""); got["hello-go"] != "2026-11-03T08:56:37Z" || got["fresh"] != "2026-12-21T09:00:05Z" {
		t.Errorf("createdAt = %v, want hello-go at its id's 2026-11-03T08:56:37Z and fresh at its own 2026-12-21T09:00:05Z", got)
	}
	for query, want := range map[string][]string{
		"?createdBefore=2026-12-01T00:00:00Z": {"hello-go"},
		"?createdAfter=2026-12-15T00:00:00Z":  {"fresh"},
	} {
		if got := slices.Sorted(maps.Keys(list(query))); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", query, got, want)
		}
	}

	domains, err := svc.ListDomains(context.Background(), "hello-go")
	if err != nil || len(domains) != 1 || domains[0].CreatedAt != "2026-11-03T08:56:37Z" {
		t.Errorf("custom domain = %+v (%v), want createdAt 2026-11-03T08:56:37Z", domains, err)
	}
}
