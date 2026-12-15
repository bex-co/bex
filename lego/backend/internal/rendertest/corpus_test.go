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

package rendertest

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// readCorpus returns every record under dir, failing t on a file other than
// this process's own.
func readCorpus(t *testing.T, dir string) []corpusRecord {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []corpusRecord
	for _, entry := range entries {
		if want := fmt.Sprintf("corpus-%d.jsonl", os.Getpid()); entry.Name() != want {
			t.Fatalf("corpus file %q, want only %q", entry.Name(), want)
		}
		f, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			var record corpusRecord
			if err := json.Unmarshal(lines.Bytes(), &record); err != nil {
				t.Fatalf("corpus line %q: %v", lines.Text(), err)
			}
			out = append(out, record)
		}
		_ = f.Close()
	}
	return out
}

// TestMain keeps this package's own Wrap tests, which serve deliberately
// broken answers, out of a suite run's corpus; TestWrapWritesTheCorpus sets
// its own.
func TestMain(m *testing.M) {
	_ = os.Unsetenv(CorpusEnv)
	os.Exit(m.Run())
}

func TestWrapWritesTheCorpus(t *testing.T) {
	c := Load(t)
	serve := func(status int, header http.Header, body []byte) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for key, values := range header {
				w.Header()[key] = values
			}
			w.WriteHeader(status)
			_, _ = w.Write(body)
		})
	}
	get := func(t *testing.T, next http.Handler, path string, unconfigured ...Source) *recordingTB {
		rec := &recordingTB{TB: t}
		Wrap(rec, next, c.Route, unconfigured...).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	list := customDomains("id", `"cdm-1"`)
	bexEvents := []byte(`[{"event":{"id":"evt-00000000000000000001","serviceId":"srv-x","timestamp":"2026-01-02T00:00:00Z","type":"env_vars_changed","details":{}},"cursor":"c"}]`)
	// Render's envGroupMeta requires ownerId, which a server without the
	// workspace store cannot fill.
	// An item is {envGroup, cursor} since Render's 2026-12-14 document
	// (round 14, w2/m1156).
	noOwner := []byte(`[{"cursor":"evg-1","envGroup":{"id":"evg-1","name":"shared","createdAt":"2026-01-02T00:00:00Z","updatedAt":"2026-01-02T00:00:00Z","serviceLinks":[],"n":1.50}}]`)
	ownerFilled := `[{"cursor":"evg-1","envGroup":{"createdAt":"2026-01-02T00:00:00Z","id":"evg-1","n":1.50,"name":"shared","ownerId":"tea-corpus","serviceLinks":[],"updatedAt":"2026-01-02T00:00:00Z"}}]`

	t.Run("set, each distinct production answer is one record; unset, none", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "corpus")
		t.Setenv(CorpusEnv, dir)
		// Not written: an answer to the includeBexEvents extension, a route
		// outside the contract, and a stream.
		if rec := get(t, serve(200, jsonHeader, bexEvents), "/v1/services/srv-x/events?includeBexEvents=true"); len(rec.errors) != 0 {
			t.Fatalf("errors = %q, want the extension excused", rec.errors)
		}
		get(t, serve(200, jsonHeader, []byte(`{}`)), "/graphql")
		get(t, serve(200, http.Header{"Content-Type": {"text/event-stream"}}, []byte("data: {}\n\n")), "/v1/services/srv-x/custom-domains")
		if got := readCorpus(t, dir); len(got) != 0 {
			t.Fatalf("corpus = %+v, want nothing yet", got)
		}

		get(t, serve(200, jsonHeader, list), "/v1/services/srv-x/custom-domains")
		get(t, serve(200, jsonHeader, list), "/v1/services/srv-x/custom-domains") // the same answer again
		// A response the schema check fails is written too.
		if rec := get(t, serve(200, jsonHeader, customDomains("createdAt", `12`)), "/v1/services/srv-x/custom-domains"); len(rec.errors) != 1 {
			t.Fatalf("errors = %q, want the wrong createdAt", rec.errors)
		}
		var zipped bytes.Buffer
		zw := gzip.NewWriter(&zipped)
		_, _ = zw.Write(list)
		_ = zw.Close()
		get(t, serve(200, http.Header{"Content-Type": {"application/json"}, "Content-Encoding": {"gzip"}}, zipped.Bytes()),
			"/v1/services/srv-y/custom-domains") // the same body as the first, sent compressed
		// Without the extension the same event answer fails, and is written.
		get(t, serve(200, jsonHeader, bexEvents), "/v1/services/srv-x/events")
		// The ownerId a server without the workspace store cannot fill is
		// written as production sends it; a server that has the store left
		// it out, and that is written as sent.
		if rec := get(t, serve(200, jsonHeader, noOwner), "/v1/env-groups", SourceWorkspaces); len(rec.errors) != 0 {
			t.Fatalf("errors = %q, want the fixture gap excused", rec.errors)
		}
		get(t, serve(200, jsonHeader, noOwner), "/v1/env-groups")

		got := readCorpus(t, dir)
		want := []corpusRecord{
			{OperationID: "list-custom-domains", Status: 200, Body: string(list), Test: t.Name()},
			{OperationID: "list-custom-domains", Status: 200, Body: string(customDomains("createdAt", `12`)), Test: t.Name()},
			{OperationID: "list-events", Status: 200, Body: string(bexEvents), Test: t.Name()},
			{OperationID: "list-env-groups", Status: 200, Body: ownerFilled, Test: t.Name()},
			{OperationID: "list-env-groups", Status: 200, Body: string(noOwner), Test: t.Name()},
		}
		if len(got) != len(want) {
			t.Fatalf("corpus = %+v, want %+v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("record %d = %+v, want %+v", i, got[i], want[i])
			}
		}

		// Unset again, an open corpus takes nothing more.
		t.Setenv(CorpusEnv, "")
		get(t, serve(200, jsonHeader, customDomains("id", `"cdm-2"`)), "/v1/services/srv-x/custom-domains")
		if after := readCorpus(t, dir); len(after) != len(want) {
			t.Fatalf("with %s unset the corpus grew to %d records", CorpusEnv, len(after))
		}
	})

	t.Run("a corpus that cannot be written fails the test", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(CorpusEnv, filepath.Join(file, "corpus"))
		if rec := get(t, serve(200, jsonHeader, list), "/v1/services/srv-x/custom-domains"); len(rec.errors) != 1 {
			t.Fatalf("errors = %q, want the unwritable corpus", rec.errors)
		}
	})
}

func TestFillUnconfiguredSetsWhatProductionSends(t *testing.T) {
	for _, tc := range []struct {
		name, body   string
		violations   []string
		unconfigured []Source
		want         string
	}{
		{
			name:         "only the fields an unconfigured source fills",
			body:         `{"id":"srv-1","serviceDetails":{"disk":{"name":"d"}}}`,
			violations:   []string{`/dashboardUrl: property "dashboardUrl" is missing`, `/serviceDetails/disk/id: property "id" is missing`},
			unconfigured: []Source{SourceDashboardURL},
			want:         `{"dashboardUrl":"https://dashboard.invalid/","id":"srv-1","serviceDetails":{"disk":{"name":"d"}}}`,
		},
		{
			name:         "a list item's owner and a disk's id",
			body:         `[{"keyValue":{"id":"red-1"},"cursor":"c"},{"service":{"serviceDetails":{"disk":{}}},"cursor":"d"}]`,
			violations:   []string{`/0/keyValue/owner: property "owner" is missing`, `/1/service/serviceDetails/disk/id: property "id" is missing`},
			unconfigured: []Source{SourceWorkspaces},
			want:         `[{"cursor":"c","keyValue":{"id":"red-1","owner":{"email":"corpus@example.invalid","id":"tea-corpus","name":"corpus","type":"team"}}},{"cursor":"d","service":{"serviceDetails":{"disk":{"id":"dsk-corpus"}}}}]`,
		},
		{
			name:         "a present owner's email",
			body:         `{"owner":{"id":"tea-1","name":"n","type":"team"}}`,
			violations:   []string{`/owner/email: property "email" is missing`},
			unconfigured: AllSources,
			want:         `{"owner":{"email":"corpus@example.invalid","id":"tea-1","name":"n","type":"team"}}`,
		},
		{
			name:       "a production-configured server's answer is written as sent",
			body:       `{"id":"srv-1"}`,
			violations: []string{`/dashboardUrl: property "dashboardUrl" is missing`},
			want:       `{"id":"srv-1"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fillUnconfigured([]byte(tc.body), tc.violations, tc.unconfigured)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("filled = %s, want %s", got, tc.want)
			}
		})
	}
	if _, err := fillUnconfigured([]byte(`[]`), []string{`/3/service/ownerId: property "ownerId" is missing`}, AllSources); err == nil {
		t.Error("a pointer to no item filled nothing without an error")
	}
}
