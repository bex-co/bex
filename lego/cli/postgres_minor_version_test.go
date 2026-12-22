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

package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Render CLI v2.45.0 prints a Postgres database's minor version in its
// details, `MinorVersion: <v>`, or `MinorVersion: null` when the answer has
// none (w6/m1159). Render's minorVersion is the full PostgreSQL version,
// `17.12`, and bex-api answers it the same way (`19.0` for a Postgres 19.0,
// w6/323) once the database reports it, omitting the field before then and
// for a suspended database (PostgresView, `omitempty`). `bex pg get` prints
// both lines as API data, which the branding leaves alone, and JSON carries
// the field only when bex-api sent it.
func TestPostgresDetailPrintsBexMinorVersion(t *testing.T) {
	const ready, creating = "dpg-d0k8jv3e4t2s73a1b2c0", "dpg-d0k8jv3e4t2s73a1b2d0"
	database := func(id, extra string) string {
		return `{"id":"` + id + `","name":"pg19","plan":"free","version":"19",` + extra + `"status":"available","region":"oregon","databaseName":"d","databaseUser":"u","ipAllowList":[],"readReplicas":[],"suspended":"not_suspended","owner":{"id":"tea-bex","name":"bex-canary","type":"team"},"createdAt":"2026-12-22T00:00:00Z","updatedAt":"2026-12-22T00:00:00Z","diskSizeGB":1,"highAvailabilityEnabled":false,"role":"primary","dashboardUrl":"https://dashboard.bex.co/d/` + id + `"}`
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/postgres/" + ready:
			_, _ = w.Write([]byte(database(ready, `"minorVersion":"19.0",`)))
		case "/v1/postgres/" + creating:
			_, _ = w.Write([]byte(database(creating, "")))
		case "/v1/postgres/" + ready + "/connection-info", "/v1/postgres/" + creating + "/connection-info":
			_, _ = w.Write([]byte(`{"password":"p","internalConnectionString":"postgresql://u:p@h/d","externalConnectionString":"postgresql://u:p@h.bex.co/d","psqlCommand":"PGPASSWORD=p psql -h h.bex.co -U u d"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)

	for _, tc := range []struct {
		id, line, json string
	}{
		{ready, "MinorVersion: 19.0", `"19.0"`},
		{creating, "MinorVersion: null", ""},
	} {
		stdout, stderr := runAgainst(t, api.URL, "pg", "get", tc.id, "-o", "text")
		if !strings.Contains(stdout, "Version: 19\n") || !strings.Contains(stdout, "\n"+tc.line+"\n") {
			t.Errorf("bex pg get %s printed %q, want Version: 19 and %q\nstderr: %s", tc.id, stdout, tc.line, stderr)
		}
		stdout, stderr = runAgainst(t, api.URL, "pg", "get", tc.id, "-o", "json")
		var out struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal([]byte(stdout), &out); err != nil || out.Data["id"] == nil {
			t.Fatalf("bex pg get %s -o json printed %q (%v)\nstderr: %s", tc.id, stdout, err, stderr)
		}
		if got := string(out.Data["minorVersion"]); got != tc.json {
			t.Errorf("bex pg get %s -o json minorVersion = %s, want %s\n%s", tc.id, got, tc.json, stdout)
		}
	}
}
