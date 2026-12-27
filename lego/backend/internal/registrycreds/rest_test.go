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

package registrycreds

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func testMux() (*Service, *http.ServeMux) {
	s, _, _ := newTestService()
	mux := http.NewServeMux()
	s.RegisterREST(mux)
	return s, mux
}

func TestRESTCreateReturnsNoSecretAndReadsBack(t *testing.T) {
	_, mux := testMux()

	body := `{"host":"ghcr.io","username":"alice","authToken":"hunter2","name":"GHCR prod"}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create => 200, got %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "hunter2") {
		t.Fatalf("create response leaked the secret: %s", rec.Body)
	}
	var created credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Host != "ghcr.io" || created.Username != "alice" || created.Name != "GHCR prod" || created.Status != "active" {
		t.Errorf("created = %+v", created)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials/"+created.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get => 200, got %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "hunter2") {
		t.Fatalf("get response leaked the secret: %s", rec.Body)
	}
}

func TestRESTCanonicalRenderRouteGetsCredential(t *testing.T) {
	_, mux := testMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(`{"host":"ghcr.io","username":"alice","authToken":"hunter2"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create => %d: %s", rec.Code, rec.Body)
	}
	var created credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials/"+created.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("canonical get => %d: %s", rec.Code, rec.Body)
	}
	var got credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Name != created.Name {
		t.Fatalf("canonical get = %+v, want %+v", got, created)
	}
}

func TestRESTCreateMissingFieldsIsBadRequest(t *testing.T) {
	_, mux := testMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(`{"host":"ghcr.io"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with no username/secret => 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestRESTListNeverIncludesSecrets(t *testing.T) {
	_, mux := testMux()
	for _, body := range []string{
		`{"host":"ghcr.io","username":"alice","authToken":"hunter2"}`,
		`{"host":"docker.io","username":"bob","authToken":"hunter3"}`,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("create: %d %s", rec.Code, rec.Body)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list => 200, got %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if strings.Contains(body, "hunter2") || strings.Contains(body, "hunter3") {
		t.Fatalf("list response leaked a secret: %s", body)
	}
	var list []credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("list = %+v (err %v)", list, err)
	}
}

func TestRESTPatchUpdatesFieldsAndRotatesSecret(t *testing.T) {
	s, mux := testMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(`{"host":"ghcr.io","username":"alice","authToken":"hunter2"}`)))
	var created credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/registrycredentials/"+created.ID, strings.NewReader(`{"username":"alice2","authToken":"hunter3"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch => 200, got %d: %s", rec.Code, rec.Body)
	}
	var updated credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Username != "alice2" {
		t.Errorf("username not updated: %+v", updated)
	}
	ctx := context.Background()
	secret, _ := s.Secret.Get(ctx, secretPath(s.WorkspaceOrDefault(ctx), created.ID))
	if secret["password"] != "hunter3" {
		t.Errorf("secret not rotated: %+v", secret)
	}
}

func TestRESTPatchExpiresAtThreeState(t *testing.T) {
	_, mux := testMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(`{"host":"ghcr.io","username":"alice","authToken":"hunter2","expiresAt":"2027-01-01T00:00:00Z"}`)))
	var created credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ExpiresAt == "" {
		t.Fatal("create did not set expiresAt")
	}

	// Absent expiresAt in the PATCH body leaves it unchanged.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/registrycredentials/"+created.ID, strings.NewReader(`{"username":"alice2"}`)))
	var untouched credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &untouched)
	if untouched.ExpiresAt != created.ExpiresAt {
		t.Errorf("no-op patch changed expiresAt: %+v", untouched)
	}

	// Explicit "" clears it.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/registrycredentials/"+created.ID, strings.NewReader(`{"expiresAt":""}`)))
	var cleared credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &cleared)
	if cleared.ExpiresAt != "" || cleared.Status != "active" {
		t.Errorf("explicit empty expiresAt should clear it: %+v", cleared)
	}
}

func TestRESTDeleteRemovesCredential(t *testing.T) {
	_, mux := testMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(`{"host":"ghcr.io","username":"alice","authToken":"hunter2"}`)))
	var created credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/registrycredentials/"+created.ID, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete => 204, got %d: %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials/"+created.ID, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete => 404, got %d: %s", rec.Code, rec.Body)
	}
}

// TestRESTReportsExpiredStatus pins w2/m14/t007's acceptance bar directly at
// the REST surface: a credential with a past expiresAt reports "expired" —
// not silently hidden — on both create and a subsequent GET. GraphQL/MCP
// share the identical CredentialView.Status computation (rest.go/graphql.go/
// mcp.go all just pass it through via toWire, no adapter-specific logic), so
// this one surface's coverage extends structurally to the other two.
func TestRESTReportsExpiredStatus(t *testing.T) {
	_, mux := testMux()

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials",
		strings.NewReader(`{"host":"registry.gitlab.com","username":"bob","authToken":"s3cr3t","expiresAt":"2020-01-01T00:00:00Z"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create => 200, got %d: %s", rec.Code, rec.Body)
	}
	var created credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Status != "expired" {
		t.Fatalf("create with a past expiresAt = %+v, want status=expired", created)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials/"+created.ID, nil))
	var got credentialWire
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Status != "expired" {
		t.Fatalf("get = %+v, want status=expired — a stale credential must never be silently hidden", got)
	}
}

// TestRESTNonDefaultWorkspaceCredentialIsFullyReachable is the REST half of
// w4/128: POST and the list route bound `?ownerId`, the three by-id routes did
// not. The note left REST unchecked and GraphQL verified; the asymmetry was the
// same on both surfaces, so both bind it now.
func TestRESTNonDefaultWorkspaceCredentialIsFullyReachable(t *testing.T) {
	s, _, _ := newTestService()
	s.Workspace = fakeWorkspaceResolver{"tea-default"}
	mux := http.NewServeMux()
	s.RegisterREST(mux)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u1", Method: "session"})

	req := httptest.NewRequest("POST", "/v1/registrycredentials",
		strings.NewReader(`{"ownerId":"tea-other","host":"ghcr.io","username":"alice","authToken":"hunter2"}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create => %d: %s", rec.Code, rec.Body)
	}
	var created credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.OwnerID != "tea-other" {
		t.Fatalf("created ownerId = %q, want tea-other", created.OwnerID)
	}

	// No ?ownerId resolves the credential's own workspace (w4/m172).
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials/"+created.ID, nil).WithContext(ctx))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ownerId":"tea-other"`) {
		t.Errorf("get without ownerId => %d %s, want the tea-other credential", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		name, method, body string
		want               int
	}{
		{"get", "GET", "", http.StatusOK},
		{"patch", "PATCH", `{"username":"alice2"}`, http.StatusOK},
		{"delete", "DELETE", "", http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			r := httptest.NewRequest(tc.method, "/v1/registrycredentials/"+created.ID+"?ownerId=tea-other", body).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code != tc.want {
				t.Fatalf("%s with ?ownerId => %d, want %d: %s", tc.method, rec.Code, tc.want, rec.Body)
			}
		})
	}
}

// TestRESTListHonorsRenderFilters is w5/163: every filter Render declares on
// GET /registrycredentials narrows the list or is refused by name — none is
// accepted and ignored.
func TestRESTListHonorsRenderFilters(t *testing.T) {
	_, mux := testMux()
	for _, body := range []string{
		`{"host":"ghcr.io","username":"alice","authToken":"t1","name":"ghcr"}`,
		`{"host":"docker.io","username":"bob","authToken":"t2","name":"hub"}`,
		`{"host":"quay.io","username":"alice","authToken":"t3","name":"quay"}`,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/registrycredentials", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("create: %d %s", rec.Code, rec.Body)
		}
		var c credentialWire
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || c.ID == "" {
			t.Fatalf("create = %s (err %v), want a credential with an id", rec.Body, err)
		}
	}
	list := func(query string) (int, []string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials?"+query, nil))
		var got []credentialWire
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		var names []string
		for _, c := range got {
			names = append(names, c.Name)
		}
		return rec.Code, names
	}
	for query, want := range map[string]string{
		"name=nomatch":                       "",
		"name=hub":                           "hub",
		"name=ghcr,quay":                     "ghcr,quay",
		"username=alice":                     "ghcr,quay",
		"username=bob&name=ghcr":             "",
		"createdAfter=2999-01-01T00:00:00Z":  "",
		"createdBefore=2999-01-01T00:00:00Z": "ghcr,hub,quay",
		"updatedAfter=2000-01-01T00:00:00Z":  "ghcr,hub,quay",
		"updatedBefore=2000-01-01T00:00:00Z": "",
	} {
		code, got := list(query)
		if code != http.StatusOK || strings.Join(sortedCopy(got), ",") != want {
			t.Errorf("?%s = %d %v, want %q", query, code, got, want)
		}
	}
	// limit pages the list, and the cursor continues it: every credential
	// exactly once across the two pages.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials?limit=2", nil))
	var page1 []credentialWire
	if err := json.Unmarshal(rec.Body.Bytes(), &page1); err != nil || len(page1) != 2 {
		t.Fatalf("limit=2 = %s (err %v)", rec.Body, err)
	}
	code, rest := list("limit=2&cursor=" + page1[1].ID)
	if code != http.StatusOK || len(rest) != 1 || slices.Contains([]string{page1[0].Name, page1[1].Name}, rest[0]) {
		t.Fatalf("second page = %d %v after %v", code, rest, page1)
	}
	if code, _ := list("createdAfter=not-a-time"); code != http.StatusBadRequest {
		t.Errorf("a malformed window = %d, want 400", code)
	}
	// type is Render's registry enum, derived from each host (w4/420); a
	// self-hosted quay.io has none. Render's list takes any value, and one
	// outside the enum is a type no credential has (w6/m1173).
	for query, want := range map[string]string{"type=GITHUB": "ghcr", "type=DOCKER,GITHUB": "ghcr,hub", "type=GITLAB": "",
		"type=QUAY": "", "type=QUAY,GITHUB": "ghcr", "type=%20GITHUB": "", "type=github": ""} {
		if code, got := list(query); code != http.StatusOK || strings.Join(sortedCopy(got), ",") != want {
			t.Errorf("?%s = %d %v, want %q", query, code, got, want)
		}
	}
}

// Render's exact create and PATCH bodies work for its five registries: three
// have one fixed host, and a Google Artifact Registry or ECR credential names
// none (w27/m1136). Every read carries the registry back, a host only when the
// credential has one, and a host sent alongside must agree (w4/420).
func TestRESTAcceptsRendersRegistryEnum(t *testing.T) {
	_, mux := testMux()
	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	for _, tc := range []struct{ body, registry, host string }{
		{`{"name":"a","registry":"DOCKER","username":"u","authToken":"t"}`, "DOCKER", "docker.io"},
		{`{"name":"b","registry":"GITHUB","username":"u","authToken":"t"}`, "GITHUB", "ghcr.io"},
		{`{"name":"c","registry":"GITLAB","username":"u","authToken":"t"}`, "GITLAB", "registry.gitlab.com"},
		{`{"name":"d","registry":"GOOGLE_ARTIFACT","username":"u","authToken":"t","ownerId":""}`, "GOOGLE_ARTIFACT", ""},
		{`{"name":"e","registry":"AWS_ECR","username":"u","authToken":"t","ownerId":""}`, "AWS_ECR", ""},
		{`{"name":"d","registry":"GOOGLE_ARTIFACT","host":"us-docker.pkg.dev","username":"u","authToken":"t"}`, "GOOGLE_ARTIFACT", "us-docker.pkg.dev"},
		{`{"name":"e","registry":"AWS_ECR","host":"123456789012.dkr.ecr.us-east-1.amazonaws.com","username":"u","authToken":"t"}`, "AWS_ECR", "123456789012.dkr.ecr.us-east-1.amazonaws.com"},
		{`{"name":"e","registry":"AWS_ECR","host":"123456789012.dkr.ecr-fips.us-east-1.amazonaws.com","username":"u","authToken":"t"}`, "AWS_ECR", "123456789012.dkr.ecr-fips.us-east-1.amazonaws.com"},
		{`{"name":"e","registry":"AWS_ECR","host":"123456789012.dkr-ecr.us-east-1.on.aws","username":"u","authToken":"t"}`, "AWS_ECR", "123456789012.dkr-ecr.us-east-1.on.aws"},
		{`{"name":"f","host":"ghcr.io","username":"u","authToken":"t"}`, "GITHUB", "ghcr.io"},
		{`{"name":"g","host":"registry.example.com:5000","username":"u","authToken":"t"}`, "", "registry.example.com:5000"},
	} {
		code, created := do("POST", "/v1/registrycredentials", tc.body)
		if code != http.StatusOK {
			t.Fatalf("create %s = %d %v", tc.body, code, created)
		}
		code, got := do("GET", "/v1/registrycredentials/"+created["id"].(string), "")
		registry, _ := got["registry"].(string)
		host, hasHost := got["host"].(string)
		if code != http.StatusOK || registry != tc.registry || host != tc.host || hasHost != (tc.host != "") {
			t.Errorf("read of %s = %d registry=%q host=%v, want %q %q", tc.body, code, registry, got["host"], tc.registry, tc.host)
		}
		if tc.registry != "" {
			patch := `{"registry":"` + tc.registry + `","name":"renamed-` + created["name"].(string) + `","username":"u","authToken":"t2"}`
			if code, out := do("PATCH", "/v1/registrycredentials/"+created["id"].(string), patch); code != http.StatusOK {
				t.Errorf("Render PATCH %s = %d %v", patch, code, out)
			}
		}
	}
	for body, field := range map[string]string{
		`{"name":"x","username":"u","authToken":"t"}`:                                        "registry or host, username, and authToken are required",
		`{"name":"x","registry":"GITHUB","host":"docker.io","username":"u","authToken":"t"}`: "does not match host",
		`{"name":"x","registry":"QUAY","username":"u","authToken":"t"}`:                      "registry must be one of",
	} {
		if code, out := do("POST", "/v1/registrycredentials", body); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out), field) {
			t.Errorf("create %s = %d %v, want a 400 saying %q", body, code, out, field)
		}
	}
	for registry, name := range map[string]string{"GITHUB": "ghcr.io", "AWS_ECR": "AWS ECR"} {
		_, created := do("POST", "/v1/registrycredentials", `{"registry":"`+registry+`","username":"u","authToken":"t"}`)
		if created["name"] != name {
			t.Errorf("an unnamed %s credential is called %v, want %q", registry, created["name"], name)
		}
		if code, out := do("PATCH", "/v1/registrycredentials/"+created["id"].(string), `{"registry":"DOCKER"}`); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out), "does not match this credential, which is for "+name) {
			t.Errorf("PATCH of a %s credential to another registry = %d %v, want a 400 naming %q", registry, code, out, name)
		}
	}
	// The type filter reads the credential's registry, with a host or without.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/registrycredentials?type=AWS_ECR", nil))
	var listed []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	hosted := 0
	for _, row := range listed {
		if row["registry"] != "AWS_ECR" {
			t.Errorf("?type=AWS_ECR lists %v", row)
		}
		if row["host"] != nil {
			hosted++
		}
	}
	if len(listed) != 5 || hosted != 3 {
		t.Errorf("?type=AWS_ECR lists %d credentials, %d of them with a host; want 5 and 3", len(listed), hosted)
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	slices.Sort(out)
	return out
}
