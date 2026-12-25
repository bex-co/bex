package apikeys

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The list takes no flag that widens it. A client that still sends the retired
// allMembers gets what any query parameter this bex route does not declare
// gets: it is ignored, so an Admin reads their own keys, and a caller outside
// the workspace is still refused.
func TestARetiredAllMembersFlagWidensNothing(t *testing.T) {
	svc, _, _ := scopedService(roleChecker{"boss": "admin", "dev": "developer"})
	own, err := svc.CreateAPIKey(asPerson("boss"), "", "mine", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAPIKey(asPerson("dev"), "", "theirs", nil); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(subject, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/api-keys?ownerId=tea-a"+query, nil).WithContext(asPerson(subject)))
		return rec
	}
	for _, query := range []string{"", "&allMembers=true", "&allMembers=maybe", "&bogus=1"} {
		var listed []APIKey
		if rec := serve("boss", query); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &listed) != nil ||
			len(listed) != 1 || listed[0].ID != own.ID {
			t.Errorf("an Admin's list with %q = %d %s, want only their own key", query, rec.Code, rec.Body)
		}
		if rec := serve("stranger", query); rec.Code != http.StatusForbidden {
			t.Errorf("an outsider's list with %q = %d, want 403", query, rec.Code)
		}
	}
}
