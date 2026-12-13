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

package workspaces

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func postOperatorDelete(h http.Handler, bearer, body string) int {
	req := httptest.NewRequest(http.MethodPost, OperatorDeletePath, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// w22/089: the isolation matrix's client_credentials bootstrap may not call
// deleteWorkspace since w33/m975, so its disposable workspaces go through the
// operators' verb. With the control-plane bearer and the confirmation phrase
// it runs Delete's whole teardown, with no caller identity at all; anything
// less deletes nothing, and the public verb still refuses the machine.
func TestOperatorDelete_TearsDownBehindTheControlPlaneBearer(t *testing.T) {
	st := newFakeStore()
	rev := &fakeRevoker{}
	purge := &fakePurger{}
	var kicks int
	svc := allowSvc(st, &fakeGranter{}, rev, func() { kicks++ }, purge)
	w, _ := svc.Create(ctxAs("m35-bootstrap-1"), "m35-a-1213120000-1", "pro")
	h := OperatorDeleteHandler(svc, "cp-token")
	confirmed := `{"workspace":"` + w.ID + `","confirmation":"sudo delete workspace m35-a-1213120000-1"}`

	for name, tc := range map[string]struct {
		bearer, body string
		want         int
	}{
		"no bearer":          {"", confirmed, http.StatusUnauthorized},
		"another bearer":     {"bootstrap-token", confirmed, http.StatusUnauthorized},
		"bare name":          {"cp-token", `{"workspace":"` + w.ID + `","confirmation":"m35-a-1213120000-1"}`, http.StatusBadRequest},
		"no workspace":       {"cp-token", `{"confirmation":"sudo delete workspace m35-a-1213120000-1"}`, http.StatusBadRequest},
		"unknown field":      {"cp-token", `{"workspace":"` + w.ID + `","confirm":"x"}`, http.StatusBadRequest},
		"a workspace absent": {"cp-token", `{"workspace":"tea-missing","confirmation":"sudo delete workspace m35-a-1213120000-1"}`, http.StatusNotFound},
	} {
		if got := postOperatorDelete(h, tc.bearer, tc.body); got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil || len(rev.revoked) != 0 || len(purge.purged) != 0 || kicks != 0 {
		t.Fatalf("a refused call tore down: %v, revoked %v, purged %v, kicks %d", err, rev.revoked, purge.purged, kicks)
	}

	if err := svc.Delete(ctxAsMachine("m35-bootstrap-1"), w.ID, "sudo delete workspace m35-a-1213120000-1"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("the machine bootstrap's deleteWorkspace = %v, want w33/m975's ErrForbidden", err)
	}

	if got := postOperatorDelete(h, "cp-token", confirmed); got != http.StatusNoContent {
		t.Fatalf("confirmed delete: status %d, want 204", got)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("row not deleted: %v", err)
	}
	if len(rev.revoked) != 1 || rev.revoked[0] != w.ID+"/user:m35-bootstrap-1/admin" || len(purge.purged) != 1 || kicks != 1 {
		t.Fatalf("teardown: revoked %v, purged %v, kicks %d; want Delete's", rev.revoked, purge.purged, kicks)
	}
	if got := postOperatorDelete(h, "cp-token", confirmed); got != http.StatusNotFound {
		t.Fatalf("a retry after the delete finished: status %d, want 404", got)
	}
}

// The verb deletes what Delete would, and no more: the pinned ops workspace is
// refused with Delete's 409, an unconfigured token never opens it, and no
// workspaces store answers 503.
func TestOperatorDelete_KeepsDeletesGuards(t *testing.T) {
	st := newFakeStore()
	purge := &fakePurger{}
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil, purge)
	w, _ := svc.Create(ctxAs("user-a"), "ops", "hobby")
	svc.OpsWorkspaceID = w.ID
	body := `{"workspace":"` + w.ID + `","confirmation":"sudo delete workspace ops"}`

	if got := postOperatorDelete(OperatorDeleteHandler(svc, "cp-token"), "cp-token", body); got != http.StatusConflict {
		t.Errorf("the ops workspace: status %d, want 409", got)
	}
	if got := postOperatorDelete(OperatorDeleteHandler(svc, ""), "", body); got != http.StatusUnauthorized {
		t.Errorf("an empty token: status %d, want 401", got)
	}
	if got := postOperatorDelete(OperatorDeleteHandler(nil, "cp-token"), "cp-token", body); got != http.StatusServiceUnavailable {
		t.Errorf("no service: status %d, want 503", got)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil || len(purge.purged) != 0 {
		t.Fatalf("a refused call tore down: %v, purged %v", err, purge.purged)
	}
}
