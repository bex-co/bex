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

package cliauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// fakeAccess records what the dashboard's two calls ask for (w4/m454), and
// answers a revocation with ended.
type fakeAccess struct {
	calls     []string
	recorded  bool
	grantErr  error
	ended     []string
	revokeErr error
}

func (f *fakeAccess) RecordGrant(_ context.Context, subject, clientID, consentRequestID string) (bool, error) {
	f.calls = append(f.calls, "grant "+subject+" "+clientID+" "+consentRequestID)
	return f.recorded, f.grantErr
}

func (f *fakeAccess) Revoke(_ context.Context, subject, clientID string) ([]string, error) {
	f.calls = append(f.calls, "revoke "+subject+" "+clientID)
	return f.ended, f.revokeErr
}

func (f *fakeAccess) RevokeAll(_ context.Context, subject string) ([]string, error) {
	f.calls = append(f.calls, "revoke all "+subject)
	return f.ended, f.revokeErr
}

var memberSession = core.Identity{Subject: "human-1", Method: "session", Human: true}

// postAccess sends one of the dashboard's calls through the REST router, whose
// bodies bex-api decodes strictly: an unknown field is a 400.
func postAccess(t *testing.T, svc *Service, path, body string, id *core.Identity) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := core.WithStrictJSONDecoding(req.Context())
	if id != nil {
		ctx = core.WithIdentity(ctx, *id)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func TestGrantReportRecordsWhatHydraVouchesFor(t *testing.T) {
	access := &fakeAccess{recorded: true}
	svc := New("", nil, nil)
	svc.Access = access
	rec := postAccess(t, svc, "/v1/oauth/grants", `{"clientId":" dcr-claude ","consentRequestId":"consent-1"}`, &memberSession)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("grant report => %d %s", rec.Code, rec.Body.String())
	}
	if len(access.calls) != 1 || access.calls[0] != "grant human-1 dcr-claude consent-1" {
		t.Fatalf("calls = %v, want one grant for the session's subject", access.calls)
	}

	// Hydra holds no fresh grant for the pair (a forged or late report).
	access.recorded = false
	if rec := postAccess(t, svc, "/v1/oauth/grants", `{"clientId":"dcr-claude","consentRequestId":"consent-1"}`, &memberSession); rec.Code != http.StatusNotFound {
		t.Fatalf("unvouched report => %d %s, want 404", rec.Code, rec.Body.String())
	}

	access.grantErr = errors.New("hydra down")
	if rec := postAccess(t, svc, "/v1/oauth/grants", `{"clientId":"dcr-claude","consentRequestId":"consent-1"}`, &memberSession); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("Hydra down => %d %s, want 503", rec.Code, rec.Body.String())
	}
}

func TestReportsAdmitOnlyAMembersSession(t *testing.T) {
	cases := map[string]*core.Identity{
		"no identity":       nil,
		"API key":           {Subject: "key-1", Method: "oauth2", ClientID: "key-1"},
		"a human's OAuth":   {Subject: "human-1", Method: "oauth2", ClientID: "dcr-claude", Human: true},
		"a machine session": {Subject: "human-1", Method: "session"},
	}
	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			access := &fakeAccess{recorded: true}
			svc := New("", nil, nil)
			svc.Access = access
			for _, report := range [][2]string{
				{"/v1/oauth/grants", `{"clientId":"dcr-claude","consentRequestId":"consent-1"}`},
				{"/v1/oauth/revocations", `{"clientId":"dcr-claude"}`},
				{"/v1/oauth/revocations", `{"allClients":true}`},
			} {
				if rec := postAccess(t, svc, report[0], report[1], id); rec.Code != http.StatusForbidden {
					t.Errorf("%s %s => %d %s, want 403", report[0], report[1], rec.Code, rec.Body.String())
				}
			}
			if len(access.calls) != 0 {
				t.Fatalf("calls = %v, want none", access.calls)
			}
		})
	}
}

func TestGrantReportRefusesABadBodyAndAnUnwiredRecorder(t *testing.T) {
	access := &fakeAccess{recorded: true}
	svc := New("", nil, nil)
	svc.Access = access
	for _, body := range []string{
		`{}`, `{"clientId":"  "}`, `{"clientId":"` + strings.Repeat("c", 256) + `"}`, `not json`,
		`{"clientId":"dcr-claude"}`, `{"clientId":"dcr-claude","consentRequestId":"` + strings.Repeat("c", 256) + `"}`,
	} {
		if rec := postAccess(t, svc, "/v1/oauth/grants", body, &memberSession); rec.Code != http.StatusBadRequest {
			t.Errorf("body %.40q => %d, want 400", body, rec.Code)
		}
	}
	if len(access.calls) != 0 {
		t.Fatalf("calls = %v, want none", access.calls)
	}
	if rec := postAccess(t, New("", nil, nil), "/v1/oauth/grants", `{"clientId":"dcr-claude","consentRequestId":"consent-1"}`, &memberSession); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no recorder => %d, want 503", rec.Code)
	}
}

// The body only says one client or every client; the clients that had access
// come back from the revocation, whatever else the body names.
func TestARevocationEndsWhatTheMemberAsksAndAnswersWhatItEnded(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		ended []string
		call  string
		want  string
	}{
		"one client":              {`{"clientId":" claude "}`, []string{"claude"}, "revoke human-1 claude", `{"clientIds":["claude"]}`},
		"one that had no access":  {`{"clientId":"claude"}`, []string{}, "revoke human-1 claude", `{"clientIds":[]}`},
		"every client":            {`{"allClients":true}`, []string{"claude", "codex"}, "revoke all human-1", `{"clientIds":["claude","codex"]}`},
		"every client, some told": {`{"allClients":true,"clientIds":["cursor","cursor",""]}`, []string{"claude"}, "revoke all human-1", `{"clientIds":["claude"]}`},
	} {
		t.Run(name, func(t *testing.T) {
			access := &fakeAccess{ended: tc.ended}
			svc := New("", nil, nil)
			svc.Access = access
			rec := postAccess(t, svc, "/v1/oauth/revocations", tc.body, &memberSession)
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != tc.want {
				t.Fatalf("=> %d %s, want 200 %s", rec.Code, rec.Body.String(), tc.want)
			}
			if !slices.Equal(access.calls, []string{tc.call}) {
				t.Fatalf("calls = %q, want %q", access.calls, tc.call)
			}
		})
	}
}

func TestARevocationThatDidNotHappenIsUnavailable(t *testing.T) {
	for _, body := range []string{`{"clientId":"claude"}`, `{"allClients":true}`} {
		svc := New("", nil, nil)
		if rec := postAccess(t, svc, "/v1/oauth/revocations", body, &memberSession); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s with no Hydra => %d, want 503", body, rec.Code)
		}
		svc.Access = &fakeAccess{revokeErr: errors.New("hydra said 500 about human-1")}
		rec := postAccess(t, svc, "/v1/oauth/revocations", body, &memberSession)
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "human-1") {
			t.Errorf("%s with Hydra refusing => %d %s, want 503 without its error", body, rec.Code, rec.Body.String())
		}
	}
}

func TestRevocationRefusesABadBody(t *testing.T) {
	access := &fakeAccess{}
	svc := New("", nil, nil)
	svc.Access = access
	for _, body := range []string{
		`{}`, `{"allClients":false}`, `{"clientIds":["claude"]}`, `{"clientId":"claude","allClients":true}`,
		`{"clientId":"  "}`, `{"clientId":"` + strings.Repeat("c", 256) + `"}`, `not json`,
	} {
		if rec := postAccess(t, svc, "/v1/oauth/revocations", body, &memberSession); rec.Code != http.StatusBadRequest {
			t.Errorf("body %.60q => %d, want 400", body, rec.Code)
		}
	}
	if rec := postAccess(t, svc, "/v1/oauth/grants", `{"allClients":true,"consentRequestId":"consent-1"}`, &memberSession); rec.Code != http.StatusBadRequest {
		t.Errorf("a grant naming no client => %d, want 400", rec.Code)
	}
	if len(access.calls) != 0 {
		t.Fatalf("a refused call reached %q", access.calls)
	}
}
