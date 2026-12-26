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

package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestRenderListsSplitACommaJoinedFilterValueAsRendersDo is Render's live
// read of its lists' array filters (2026-12-25, w6/414) through the composed
// server. Every list splits a filter's values at each comma once decoded, an
// encoded `%2C` included, and ORs the pieces with a repeated key's. It takes
// each piece as sent, so a padded one names nothing. A blank piece is a value
// no row holds on GET /services (name, ownerId, environmentId) and GET
// /projects (name), and is dropped as though it were absent on the others,
// a filter of blank pieces alone included.
func TestRenderListsSplitACommaJoinedFilterValueAsRendersDo(t *testing.T) {
	const evm = censusStagedEnvironment
	staged := tenantWebApp("tea-a", "srv-cccccccccccccccccccc", "staged")
	staged.Labels[core.LabelEnvironment] = ids.EnvironmentStorageID(evm)
	kv, db := censusDatastore("tea-a", "staged", time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC))
	kv.Labels[core.LabelEnvironment], db.Labels[core.LabelEnvironment] = ids.EnvironmentStorageID(evm), ids.EnvironmentStorageID(evm)
	env := newCensusEnv(t, staged, kv, db)
	env.t = t
	// listed is the ids a query lists, sorted, and whether it was answered 200.
	listed := func(path, query string) ([]string, bool) {
		t.Helper()
		got := env.restRaw(path, query)
		if got.status != http.StatusOK {
			return nil, false
		}
		var doc any
		if err := json.Unmarshal([]byte(got.body), &doc); err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(slices.Values(rowIDs(t, doc))), true
	}
	prj, evm1 := env.fixture["prj-1"], env.fixture["evm-1"]
	for _, read := range []struct {
		path, filter, a, b string // b is "" where the fixture holds one value
		blankNamesNothing  bool
		fixed              string // a query every read of the list carries
	}{
		{"services", "name", "api", "worker", true, ""},
		{"services", "environmentId", evm, "", true, ""},
		{"services", "ownerId", "tea-a", "", true, ""},
		{"postgres", "name", "cache", "queue", false, ""},
		{"postgres", "environmentId", evm, "", false, ""},
		{"postgres", "ownerId", "tea-a", "", false, ""},
		{"key-value", "name", "cache", "queue", false, ""},
		{"key-value", "environmentId", evm, "", false, ""},
		{"key-value", "ownerId", "tea-a", "", false, ""},
		{"redis", "name", "cache", "queue", false, ""},
		{"redis", "environmentId", evm, "", false, ""},
		{"redis", "ownerId", "tea-a", "", false, ""},
		{"projects", "name", "alpha", "", true, ""},
		{"environments", "name", "prod", "", false, "projectId=" + prj},
		{"environments", "environmentId", evm1, "", false, "projectId=" + prj},
		{"environments", "ownerId", "tea-a", "", false, "projectId=" + prj},
		{"env-groups", "name", "shared", "plain", false, ""},
		{"env-groups", "environmentId", evm1, "", false, ""},
		{"env-groups", "ownerId", "tea-a", "", false, ""},
		{"disks", "name", "data", "cache", false, ""},
		{"disks", "ownerId", "tea-a", "", false, ""},
		{"registrycredentials", "name", "hub", "gh", false, ""},
		{"registrycredentials", "username", "alice", "bob", false, ""},
		{"registrycredentials", "ownerId", "tea-a", "", false, ""},
		{"build-sources", "name", "alpha", "beta", false, ""},
		{"build-sources", "ownerId", "tea-a", "", false, ""},
		{"webhooks", "ownerId", "tea-a", "", false, ""},
	} {
		query := func(values ...string) string {
			parts := []string{}
			if read.fixed != "" {
				parts = append(parts, read.fixed)
			}
			for _, v := range values {
				parts = append(parts, read.filter+"="+v)
			}
			return strings.Join(parts, "&")
		}
		rows := func(values ...string) []string {
			t.Helper()
			got, ok := listed(read.path, query(values...))
			if !ok {
				t.Fatalf("GET /v1/%s?%s refused, want it listed", read.path, query(values...))
			}
			return got
		}
		is := func(want []string, values ...string) {
			t.Helper()
			if got := rows(values...); !slices.Equal(got, want) {
				t.Errorf("GET /v1/%s?%s = %v, want %v", read.path, query(values...), got, want)
			}
		}
		every, a := rows(), rows(read.a)
		if len(a) == 0 {
			t.Fatalf("GET /v1/%s?%s lists no row: the fixture holds none to read", read.path, query(read.a))
		}
		// A blank piece beside a value, and an encoded comma beside nothing.
		for _, values := range [][]string{{read.a + ","}, {"," + read.a}, {read.a, ""}, {read.a + "%2C"}, {",," + read.a + ","}} {
			is(a, values...)
		}
		// Blank pieces alone.
		blank := every
		if read.blankNamesNothing {
			blank = nil
		}
		for _, values := range [][]string{{""}, {","}, {"", ""}, {"%2C"}} {
			is(blank, values...)
		}
		// A padded piece names nothing: an owner looked up padded is not the
		// caller's, which bex refuses where Render answers its own way (w6/421).
		for _, padded := range []string{"%20" + read.a, read.a + "%20", "+" + read.a} {
			if got, _ := listed(read.path, query(padded)); len(got) != 0 {
				t.Errorf("GET /v1/%s?%s = %v, want no row", read.path, query(padded), got)
			}
		}
		if read.b == "" {
			continue
		}
		b := rows(read.b)
		union := slices.Sorted(slices.Values(append(slices.Clone(a), b...)))
		if len(b) == 0 || len(slices.Compact(slices.Clone(union))) != len(a)+len(b) {
			t.Fatalf("GET /v1/%s: %s=%s lists %v and %s lists %v, want two rows of their own", read.path, read.filter, read.a, a, read.b, b)
		}
		for _, values := range [][]string{
			{read.a + "," + read.b}, {read.b + "," + read.a}, {read.a, read.b}, {read.a + "%2C" + read.b},
			{read.a + "," + read.b + ","}, {read.a + ",," + read.b}, {read.a + "," + read.a, read.b},
		} {
			is(union, values...)
		}
		is(a, read.a+",%20"+read.b)
		is(a, read.a+","+read.b+"%20")
	}

	// GET /environments reads its projectId's pieces the same way.
	envs, _ := listed("environments", "projectId="+prj)
	for _, query := range []string{"projectId=" + prj + ",", "projectId=," + prj, "projectId=" + prj + "&projectId=", "projectId=" + prj + "%2C"} {
		if got, ok := listed("environments", query); !ok || !slices.Equal(got, envs) {
			t.Errorf("GET /v1/environments?%s = %v, want %v", query, got, envs)
		}
	}

	// GET /disks takes two disk ids comma-joined, the repeated-key filter
	// whose pattern refused the comma.
	data, _ := listed("disks", "name=data")
	cache, _ := listed("disks", "name=cache")
	both := slices.Sorted(slices.Values(append(slices.Clone(data), cache...)))
	for _, query := range []string{"diskId=" + data[0] + "," + cache[0], "diskId=" + data[0] + "%2C" + cache[0], "diskId=" + data[0] + "&diskId=" + cache[0]} {
		if got, ok := listed("disks", query); !ok || !slices.Equal(got, both) {
			t.Errorf("GET /v1/disks?%s = %v, want %v", query, got, both)
		}
	}
}

// TestRenderDeployListSplitsACommaJoinedStatus is Render's read of GET
// /services/{id}/deploys' status (2026-12-25, w6/414) through the composed
// server: a repeated-key filter Render splits at commas too, an encoded `%2C`
// included, where the document's decoder kept `live,canceled` as one status
// and refused it. A blank or padded piece is refused, as Render refuses it,
// in its sentence (w6/422).
func TestRenderDeployListSplitsACommaJoinedStatus(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web"}
	ds := newConformMutableDeployStore()
	byStatus := map[string]string{}
	for i, status := range []string{store.DeployLive, store.DeployBuildFailed, store.DeployCanceled} {
		created := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
		d := store.Deploy{ID: ids.New(ids.Deploy), AppID: "srv-web", Trigger: store.TriggerAPI, Image: "web:v1", Status: status, CreatedAt: created, UpdatedAt: created}
		ds.byApp["srv-web"] = append(ds.byApp["srv-web"], d)
		byStatus[status] = d.ID
	}
	h, _ := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{DeployStore: ds})
	get := func(query string) (int, []string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/services/srv-web/deploys?"+query, testToken, "")
		if rec.Code != http.StatusOK {
			var refusal struct{ Message string }
			_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
			return rec.Code, nil, refusal.Message
		}
		var doc any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return rec.Code, slices.Sorted(slices.Values(rowIDs(t, doc))), ""
	}
	two := slices.Sorted(slices.Values([]string{byStatus[store.DeployLive], byStatus[store.DeployCanceled]}))
	for query, want := range map[string][]string{
		"status=live":                  {byStatus[store.DeployLive]},
		"status=live,canceled":         two,
		"status=canceled,live":         two,
		"status=live&status=canceled":  two,
		"status=live%2Ccanceled":       two,
		"status=live,canceled,live":    two,
		"status=live,canceled&limit=5": two,
	} {
		if code, got, refusal := get(query); code != http.StatusOK || !slices.Equal(got, want) {
			t.Errorf("GET deploys?%s = %d %v %s, want %v", query, code, got, refusal, want)
		}
	}
	const valid = ". valid statuses are [created build_in_progress update_in_progress live deactivated build_failed update_failed canceled pre_deploy_in_progress pre_deploy_failed queued]"
	for query, refusal := range map[string]string{
		"status=live,": "invalid deploy status: " + valid, "status=,": "invalid deploy status: " + valid,
		"status=,live": "invalid deploy status: " + valid, "status=live&status=": "invalid deploy status: " + valid,
		"status=%20live": "invalid deploy status" + valid, "status=live,%20canceled": "invalid deploy status" + valid,
		"status=live,bogus": "invalid deploy status: bogus" + valid, "status=live%2Cbogus": "invalid deploy status: bogus" + valid,
		"status=LIVE": "invalid deploy status" + valid,
	} {
		if code, _, message := get(query); code != http.StatusBadRequest || message != refusal {
			t.Errorf("GET deploys?%s = %d %q, want 400 %q", query, code, message, refusal)
		}
	}
}
