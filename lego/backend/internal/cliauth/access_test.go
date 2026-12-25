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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// fakeAccess records the reports the dashboard's two calls make (w4/m454).
type fakeAccess struct {
	calls     []string
	recorded  bool
	grantErr  error
	revokeErr error
}

func (f *fakeAccess) RecordGrant(_ context.Context, subject, clientID, consentRequestID string) (bool, error) {
	f.calls = append(f.calls, "grant "+subject+" "+clientID+" "+consentRequestID)
	return f.recorded, f.grantErr
}

func (f *fakeAccess) RecordRevoke(_ context.Context, subject, clientID string) error {
	f.calls = append(f.calls, "revoke "+subject+" "+clientID)
	return f.revokeErr
}

func (f *fakeAccess) RecordRevokeAll(_ context.Context, subject string, clientIDs []string) error {
	f.calls = append(f.calls, fmt.Sprintf("revoke all %s %q", subject, clientIDs))
	return f.revokeErr
}

// markerLog is the revocation marker store, failing on demand.
type markerLog struct {
	bumps []string
	err   error
}

func (m *markerLog) RevokeOAuthClient(_ context.Context, subject, clientID string) error {
	m.bumps = append(m.bumps, subject+" "+clientID)
	return m.err
}

var memberSession = core.Identity{Subject: "human-1", Method: "session", Human: true}

// postAccess sends one dashboard report through the REST router.
func postAccess(t *testing.T, svc *Service, path, body string, id *core.Identity) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if id != nil {
		req = req.WithContext(core.WithIdentity(req.Context(), *id))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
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
			access, markers := &fakeAccess{recorded: true}, &markerLog{}
			svc := New("", nil, nil)
			svc.Access, svc.Revocations = access, markers
			for _, report := range [][2]string{
				{"/v1/oauth/grants", `{"clientId":"dcr-claude","consentRequestId":"consent-1"}`},
				{"/v1/oauth/revocations", `{"clientId":"dcr-claude"}`},
				{"/v1/oauth/revocations", `{"allClients":true}`},
			} {
				if rec := postAccess(t, svc, report[0], report[1], id); rec.Code != http.StatusForbidden {
					t.Errorf("%s %s => %d %s, want 403", report[0], report[1], rec.Code, rec.Body.String())
				}
			}
			if len(access.calls) != 0 || len(markers.bumps) != 0 {
				t.Fatalf("calls = %v, bumps = %v, want none", access.calls, markers.bumps)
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

func TestRevocationIsAuditedAfterItsMarkerAndNeverFailsOnTheAudit(t *testing.T) {
	access := &fakeAccess{revokeErr: errors.New("hydra down")}
	markers := &markerLog{}
	svc := New("", nil, nil)
	svc.Access, svc.Revocations = access, markers
	rec := postAccess(t, svc, "/v1/oauth/revocations", `{"clientId":"dcr-claude"}`, &memberSession)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revocation => %d %s, want 204 despite the audit failure", rec.Code, rec.Body.String())
	}
	if len(markers.bumps) != 1 || len(access.calls) != 1 || access.calls[0] != "revoke human-1 dcr-claude" {
		t.Fatalf("bumps %v, audits %v", markers.bumps, access.calls)
	}

	// A marker that did not move is a failed revocation: nothing is audited.
	markers.err, access.calls = errors.New("db down"), nil
	if rec := postAccess(t, svc, "/v1/oauth/revocations", `{"clientId":"dcr-claude"}`, &memberSession); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("marker failure => %d, want 503", rec.Code)
	}
	if len(access.calls) != 0 {
		t.Fatalf("audits = %v after a failed marker, want none", access.calls)
	}

	// Without a recorder the revocation still lands.
	markers.err = nil
	svc.Access = nil
	if rec := postAccess(t, svc, "/v1/oauth/revocations", `{"clientId":"dcr-claude"}`, &memberSession); rec.Code != http.StatusNoContent {
		t.Fatalf("no recorder => %d, want 204", rec.Code)
	}
}

// A revocation of everything moves the marker of each client Hydra listed and,
// listed or not, the mobile app's, whose alerts end with it; the audit is told
// only of the listed ones.
func TestARevocationOfEveryClientAlwaysMovesTheMobileMarker(t *testing.T) {
	for name, tc := range map[string]struct {
		body   string
		bumps  []string
		audits []string
	}{
		"listed clients": {`{"allClients":true,"clientIds":["claude","codex"]}`,
			[]string{"human-1 claude", "human-1 codex", "human-1 bex-mobile"}, []string{`revoke all human-1 ["claude" "codex"]`}},
		"the mobile app listed": {`{"allClients":true,"clientIds":["bex-mobile"]}`,
			[]string{"human-1 bex-mobile"}, []string{`revoke all human-1 ["bex-mobile"]`}},
		"none listed": {`{"allClients":true,"clientIds":[]}`,
			[]string{"human-1 bex-mobile"}, []string{`revoke all human-1 []`}},
	} {
		t.Run(name, func(t *testing.T) {
			access, markers := &fakeAccess{revokeErr: errors.New("hydra down")}, &markerLog{}
			svc := New("", nil, nil)
			svc.Access, svc.Revocations = access, markers
			if rec := postAccess(t, svc, "/v1/oauth/revocations", tc.body, &memberSession); rec.Code != http.StatusNoContent {
				t.Fatalf("=> %d %s, want 204 despite the audit failure", rec.Code, rec.Body.String())
			}
			if !reflect.DeepEqual(markers.bumps, tc.bumps) || !reflect.DeepEqual(access.calls, tc.audits) {
				t.Fatalf("bumps %q, audits %q; want %q, %q", markers.bumps, access.calls, tc.bumps, tc.audits)
			}

			markers.err, access.calls = errors.New("db down"), nil
			if rec := postAccess(t, svc, "/v1/oauth/revocations", tc.body, &memberSession); rec.Code != http.StatusServiceUnavailable || len(access.calls) != 0 {
				t.Fatalf("marker failure => %d, audits %q; want 503 and none", rec.Code, access.calls)
			}
		})
	}
}

func TestRevocationRefusesABadBody(t *testing.T) {
	access, markers := &fakeAccess{}, &markerLog{}
	svc := New("", nil, nil)
	svc.Access, svc.Revocations = access, markers
	tooMany, err := json.Marshal(map[string]any{"allClients": true, "clientIds": slices.Repeat([]string{"c"}, maxReportedClients+1)})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{}`, `{"allClients":false}`, `{"clientIds":["claude"]}`, `{"clientId":"claude","allClients":true}`,
		`{"allClients":true,"clientIds":["claude",""]}`, `{"allClients":true,"clientIds":["` + strings.Repeat("c", 256) + `"]}`, string(tooMany),
	} {
		if rec := postAccess(t, svc, "/v1/oauth/revocations", body, &memberSession); rec.Code != http.StatusBadRequest {
			t.Errorf("body %.60q => %d, want 400", body, rec.Code)
		}
	}
	if rec := postAccess(t, svc, "/v1/oauth/grants", `{"allClients":true,"consentRequestId":"consent-1"}`, &memberSession); rec.Code != http.StatusBadRequest {
		t.Errorf("a grant naming no client => %d, want 400", rec.Code)
	}
	if len(markers.bumps) != 0 || len(access.calls) != 0 {
		t.Fatalf("a refused report moved %q and audited %q", markers.bumps, access.calls)
	}
}
