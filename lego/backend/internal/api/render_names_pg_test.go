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
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestPGRenderNamesAreKeptAsTyped is Render's live read of the names it takes
// (2026-12-28, w6/465) through the composed server and its store, for a static
// site, a Postgres and a Key Value: a create under any name but an empty one
// answers 201, the name is kept and compared as typed, and a rename moves
// neither the slug nor the database name. An empty rename is refused on all
// three, bex's own rule.
func TestPGRenderNamesAreKeptAsTyped(t *testing.T) {
	srv, own, _ := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.Apps.GitHub = nil // no test repository is read over the network
	h := buildHandler(t, srv)
	long := strings.Repeat("a", 101)

	type resource struct {
		ID, Name, Slug, DatabaseName string
		ServiceDetails               struct{ URL string }
		Service                      *resource // a service create's envelope
		Postgres, KeyValue           *resource // a list item's
	}
	send := func(method, path string, body any) (int, resource, string) {
		t.Helper()
		sent := ""
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			sent = string(b)
		}
		w := do(t, h, method, path, testToken, sent)
		var got resource
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if got.Service != nil {
			got = *got.Service
		}
		return w.Code, got, w.Body.String()
	}

	for _, kind := range []struct {
		path string
		more map[string]any
		// derived is what the create makes of the name beside it: the slug or
		// the database name, one pattern for each of " ", " parity-probe " and
		// 101 `a`s. A Key Value makes nothing of it.
		derived func(resource) string
		want    [3]string
	}{
		{
			path:    "/v1/services",
			more:    map[string]any{"type": "static_site", "repo": "https://github.com/acme/app"},
			derived: func(r resource) string { return r.Slug },
			// A slug is at most 30 characters, where Render cuts at 40 and adds
			// five (ADR020).
			want: [3]string{`^[a-z][a-z0-9]{9}$`, `^parity-probe$`, `^a{23}-[0-9a-f]{6}$`},
		},
		{
			path:    "/v1/postgres",
			more:    map[string]any{"plan": "basic_256mb", "version": "17"},
			derived: func(r resource) string { return r.DatabaseName },
			want:    [3]string{`^db_[a-z0-9]{4}$`, `^parity_probe$`, `^a{40}$`},
		},
		{path: "/v1/key-value", more: map[string]any{"plan": "starter"}},
	} {
		t.Run(kind.path, func(t *testing.T) {
			create := func(name string) resource {
				t.Helper()
				body := map[string]any{"name": name, "ownerId": own.ID}
				for k, v := range kind.more {
					body[k] = v
				}
				code, made, raw := send(http.MethodPost, kind.path, body)
				if code != http.StatusCreated || made.Name != name {
					t.Fatalf("create %q = %d %s, want 201 under the name as typed", name, code, raw)
				}
				return made
			}
			read := func(id string) resource {
				t.Helper()
				code, got, raw := send(http.MethodGet, kind.path+"/"+id, nil)
				if code != http.StatusOK {
					t.Fatalf("read %s = %d %s", id, code, raw)
				}
				return got
			}
			// listed is the ids ?name= answers.
			listed := func(name string) []string {
				t.Helper()
				w := do(t, h, http.MethodGet, kind.path+"?name="+url.QueryEscape(name), testToken, "")
				var items []resource
				if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil || w.Code != http.StatusOK {
					t.Fatalf("list %q = %d %s", name, w.Code, w.Body.String())
				}
				ids := []string{}
				for _, item := range items {
					for _, r := range []*resource{item.Service, item.Postgres, item.KeyValue} {
						if r != nil {
							ids = append(ids, r.ID)
						}
					}
				}
				return ids
			}
			rename := func(id, name string) (int, resource, string) {
				t.Helper()
				return send(http.MethodPatch, kind.path+"/"+id, map[string]any{"name": name})
			}

			ids := map[string]string{}
			for i, name := range []string{" ", " parity-probe ", long} {
				made := create(name)
				ids[name] = made.ID
				if got := read(made.ID); got.Name != name {
					t.Errorf("GET answers the name %q, want %q", got.Name, name)
				}
				if kind.derived != nil && !regexp.MustCompile(kind.want[i]).MatchString(kind.derived(made)) {
					t.Errorf("%q made %q, want %s", name, kind.derived(made), kind.want[i])
				}
			}
			for _, name := range []string{"a\tb\nc", "\x1b[31mred\x1b[0m", `<img src=x onerror="x()">`, strings.Repeat("界", 300)} {
				ids[name] = create(name).ID
			}
			for name, id := range ids {
				if got := listed(name); len(got) != 1 || got[0] != id {
					t.Errorf("?name=%q lists %v, want %s alone", name, got, id)
				}
			}
			// Compared as typed: the unpadded name lists nothing and is free.
			if got := listed("parity-probe"); len(got) != 0 {
				t.Errorf("?name=parity-probe lists %v beside a padded one, want none", got)
			}
			plain := create("parity-probe")
			padded := ids[" parity-probe "]
			before := read(padded)
			inUse := func(name string) string { return "name: (" + name + ") already in use" }
			if code, _, raw := rename(padded, "parity-probe"); code != http.StatusConflict || !strings.Contains(raw, inUse("parity-probe")) {
				t.Errorf("rename to a name in use = %d %s, want 409 %q", code, raw, inUse("parity-probe"))
			}
			// A Postgres's or a Key Value's create under the name answers the
			// rename's 409, a service's a 400 (w7/116).
			want := http.StatusConflict
			if kind.path == "/v1/services" {
				want = http.StatusBadRequest
			}
			again := map[string]any{"name": " parity-probe ", "ownerId": own.ID}
			for k, v := range kind.more {
				again[k] = v
			}
			if code, _, raw := send(http.MethodPost, kind.path, again); code != want || !strings.Contains(raw, inUse(" parity-probe ")) {
				t.Errorf("a second create = %d %s, want %d %q", code, raw, want, inUse(" parity-probe "))
			}

			// Renames keep the name as typed and the slug, URL and database name
			// as they were. An empty one changes nothing.
			for _, name := range []string{"  ", " renamed ", strings.Repeat("b", 101), "tab\there"} {
				code, got, raw := rename(padded, name)
				if code != http.StatusOK || got.Name != name {
					t.Errorf("rename to %q = %d %s, want 200 under the name as typed", name, code, raw)
				}
				after := read(padded)
				if after.Name != name || after.Slug != before.Slug || after.ServiceDetails != before.ServiceDetails || after.DatabaseName != before.DatabaseName {
					t.Errorf("after the rename to %q: %+v, want only the name changed from %+v", name, after, before)
				}
			}
			if code, _, raw := rename(padded, ""); code != http.StatusBadRequest || !strings.Contains(raw, "name must not be empty") {
				t.Errorf("an empty rename = %d %s, want 400", code, raw)
			}
			if got := read(padded).Name; got != "tab\there" {
				t.Errorf("an empty rename left the name %q", got)
			}
			if got := listed("tab\there"); fmt.Sprint(got) != fmt.Sprint([]string{padded}) {
				t.Errorf("?name= after the renames lists %v, want %s alone", got, padded)
			}
			if got := listed("parity-probe"); fmt.Sprint(got) != fmt.Sprint([]string{plain.ID}) {
				t.Errorf("?name=parity-probe lists %v, want %s alone", got, plain.ID)
			}
		})
	}
}
