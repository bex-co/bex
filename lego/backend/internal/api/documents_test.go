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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/documents"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// madeUpDocument is a document nobody offers: no test carries a text of bex's
// own before its owner approved it.
func madeUpDocument() documents.Document {
	content := []byte("%PDF-1.7 a made-up document")
	sum := sha256.Sum256(content)
	return documents.Document{
		ID: "made-up", Name: "Made-up document", Date: "2026-12-31", Description: "For a test.",
		Version: "1.0", File: "made-up-1.0.pdf", SHA256: hex.EncodeToString(sum[:]), Content: content,
	}
}

// The address documentDownloadURL answers opens in a browser that holds only
// the session cookie, and gives no file to anyone else.
func TestADocumentOpensWithTheSessionCookieAlone(t *testing.T) {
	doc := madeUpDocument()
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}, Deps{})
	srv.Documents.Documents = []documents.Document{doc}
	srv.HydraAdminURL = fakeHumanHydra(t).URL
	srv.KratosURL = fakeKratos(t).URL
	h := buildHandler(t, srv)

	for name, tc := range map[string]struct {
		header, value string
		want          int
	}{
		"the browser's session cookie": {"Cookie", liveCookie, http.StatusOK},
		"signed out":                   {"Accept", "application/pdf", http.StatusUnauthorized},
		"another session's cookie":     {"Cookie", "ory_kratos_session=ended", http.StatusUnauthorized},
		"a person's OAuth token":       {"Authorization", "Bearer " + testToken, http.StatusForbidden},
	} {
		r := httptest.NewRequest(http.MethodGet, "/documents/tea-acme/made-up", nil)
		r.Header.Set(tc.header, tc.value)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: GET = %d %s, want %d", name, w.Code, w.Body, tc.want)
		}
		if got := w.Body.String() == string(doc.Content); got != (tc.want == http.StatusOK) {
			t.Errorf("%s: the answer holds the file: %v", name, got)
		}
	}
}

// Every member of every workspace has the documents, whatever the plan and the
// role, and the workspace's audit log says who downloaded which version.
func TestDocumentsE2E(t *testing.T) {
	e := newOrgE2E(t, func(_ *core.Base, d *Deps) { d.DeployHookBaseURL = "https://api.bex.test" })
	ctx := context.Background()
	mux := http.NewServeMux()
	mux.Handle(documents.DownloadPattern, e.srv.Documents.DownloadHandler())
	download := func(id core.Identity, url string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, url, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), id)))
		return w.Code, w.Body.String()
	}

	alice, outsider := e.person("alice"), e.person("outsider")
	acme, err := e.st.CreateWorkspace(ctx, "documents-"+e.stamp, store.PlanHobby, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	list := fmt.Sprintf(`{ documents(ownerId: %q) { id name date description } }`, acme.ID)
	address := func(document string) string {
		return fmt.Sprintf(`mutation { documentDownloadURL(ownerId: %q, documentId: %q) }`, acme.ID, document)
	}

	doc := madeUpDocument()
	published := e.srv.Documents.Documents
	e.srv.Documents.Documents = []documents.Document{doc}
	downloads := 0
	for _, role := range []string{"viewer", "billing", "contributor", "developer", "admin"} {
		member := e.person(role)
		if err := e.st.AddMember(ctx, member.Subject, acme.ID, role); err != nil {
			t.Fatal(err)
		}
		if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+member.Subject, role); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(e.ok(member, list)["documents"]); got != "[map[date:2026-12-31 description:For a test. id:made-up name:Made-up document]]" {
			t.Errorf("%s: documents = %s", role, got)
		}
		url, _ := e.ok(member, address(doc.ID))["documentDownloadURL"].(string)
		if want := "https://api.bex.test/documents/" + acme.ID + "/made-up"; url != want {
			t.Fatalf("%s: documentDownloadURL = %q, want %q", role, url, want)
		}
		if code, body := download(member, url); code != http.StatusOK || body != string(doc.Content) {
			t.Errorf("%s: GET = %d %q, want the exact file", role, code, body)
		}
		downloads++

		// Nothing is offered until the owner approved a text.
		e.srv.Documents.Documents = published
		if len(published) == 0 {
			if got := e.ok(member, list)["documents"].([]any); len(got) != 0 {
				t.Errorf("%s: documents = %v with nothing published, want []", role, got)
			}
		}
		e.refused(member, address(doc.ID), core.NotFoundCode)
		e.srv.Documents.Documents = []documents.Document{doc}
	}

	e.refused(outsider, list, "FORBIDDEN")
	e.refused(outsider, address(doc.ID), "FORBIDDEN")
	if code, body := download(outsider, "/documents/"+acme.ID+"/made-up"); code != http.StatusForbidden || strings.Contains(body, "%PDF") {
		t.Errorf("a person outside the workspace: GET = %d %s, want 403 and no file", code, body)
	}

	// Read from the store: Hobby records its log and hides it (w8/m138).
	page, err := e.st.ListAuditEvents(ctx, acme.ID, store.AuditFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, ev := range page {
		if ev.Verb != core.AuditVerbDownloadDocument {
			continue
		}
		rows++
		if ev.Caller == outsider.Subject || ev.Target != "document:made-up" || ev.TargetName != "Made-up document 1.0" {
			out, _ := json.Marshal(ev)
			t.Errorf("row = %s", out)
		}
	}
	if rows != downloads {
		t.Errorf("%d DocumentDownloadEvent rows for %d downloads", rows, downloads)
	}
}
