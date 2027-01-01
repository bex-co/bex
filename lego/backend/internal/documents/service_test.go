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

package documents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// verify reports what keeps d from being published: a field left out, a file
// name that does not say its version, or bytes that are not the approved ones.
func (d Document) verify() error {
	for name, value := range map[string]string{
		"id": d.ID, "name": d.Name, "description": d.Description, "version": d.Version, "SHA-256": d.SHA256,
	} {
		if value == "" {
			return fmt.Errorf("document %q has no %s", d.ID, name)
		}
	}
	if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
		return fmt.Errorf("document %q: date: %w", d.ID, err)
	}
	if !strings.HasSuffix(d.File, "-"+d.Version+".pdf") {
		return fmt.Errorf("document %q: file %q does not end in its version, -%s.pdf", d.ID, d.File, d.Version)
	}
	if sum := sha256.Sum256(d.Content); hex.EncodeToString(sum[:]) != d.SHA256 {
		return fmt.Errorf("document %q: the file's SHA-256 is %x, not the approved %s", d.ID, sum, d.SHA256)
	}
	if !strings.HasPrefix(string(d.Content), "%PDF-") {
		return fmt.Errorf("document %q: the file is not a PDF", d.ID)
	}
	return nil
}

// madeUp is a document no one offers.
func madeUp(id, version string) Document {
	content := []byte("%PDF-1.7 a made-up document, " + id + " " + version)
	sum := sha256.Sum256(content)
	return Document{
		ID: id, Name: "Made-up document", Date: "2026-12-31", Description: "For a test.", Version: version,
		File: id + "-" + version + ".pdf", SHA256: hex.EncodeToString(sum[:]), Content: content,
	}
}

// A published text binds bex, so the bytes customers get are the ones that were
// approved, and the same id never names two documents.
func TestPublishedDocumentsAreTheApprovedFiles(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range Published {
		if err := d.verify(); err != nil {
			t.Error(err)
		}
		if seen[d.ID] {
			t.Errorf("two published documents have the id %q", d.ID)
		}
		seen[d.ID] = true
	}
}

func TestVerifyRefusesAnythingButTheApprovedFile(t *testing.T) {
	if err := madeUp("made-up", "1.0").verify(); err != nil {
		t.Fatalf("an approved file is refused: %v", err)
	}
	for name, change := range map[string]func(*Document){
		"one byte of the file changed":    func(d *Document) { d.Content = append(slices.Clone(d.Content), '\n') },
		"the version without the file":    func(d *Document) { d.Version = "1.1" },
		"the file name without a version": func(d *Document) { d.File = "made-up.pdf" },
		"no approved SHA-256":             func(d *Document) { d.SHA256 = "" },
		"no date":                         func(d *Document) { d.Date = "" },
		"a date that is not a day":        func(d *Document) { d.Date = "December 2026" },
		"no name":                         func(d *Document) { d.Name = "" },
		"no description":                  func(d *Document) { d.Description = "" },
		"approved bytes that are not a PDF": func(d *Document) {
			d.Content = []byte("<html>")
			sum := sha256.Sum256(d.Content)
			d.SHA256 = hex.EncodeToString(sum[:])
		},
	} {
		d := madeUp("made-up", "1.0")
		if change(&d); d.verify() == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}

type auditSink struct{ events []core.AuditEvent }

func (s *auditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

type checker struct{ allow bool }

func (c checker) Check(context.Context, string, string, string) (bool, error) { return c.allow, nil }

type resolver struct{}

func (resolver) Tenant(context.Context, core.Identity) (string, bool) { return "tea-acme", true }
func (resolver) IsMember(context.Context, core.Identity, string) (bool, error) {
	return true, nil
}

var (
	member = core.Identity{Subject: "identity-a", Method: core.MethodSession, Human: true}
	apiKey = core.Identity{Subject: "key-client", Method: core.MethodOAuth2}
	// A person's own token, of the CLI or of an app they connected.
	token = core.Identity{Subject: "identity-a", Method: core.MethodOAuth2, Human: true, CanonicalScopes: strings.Join(core.AdvertisedScopes(), " ")}
)

func newService(allow bool, docs ...Document) (*Service, *auditSink) {
	sink := &auditSink{}
	return &Service{
		Base:      &core.Base{Authz: checker{allow}, Workspace: resolver{}, Audit: sink},
		Documents: docs,
		PublicURL: "https://api.bex.test/",
	}, sink
}

// open is a GET of url as id, or as no one.
func open(t *testing.T, s *Service, id *core.Identity, method, url string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(DownloadPattern, s.DownloadHandler())
	r := httptest.NewRequest(method, url, nil)
	if id != nil {
		r = r.WithContext(core.WithIdentity(r.Context(), *id))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestADownloadServesTheExactFileAndRecordsItOnce(t *testing.T) {
	doc := madeUp("made-up", "2.1")
	s, sink := newService(true, madeUp("another", "1.0"), doc)
	ctx := core.WithIdentity(context.Background(), member)

	if got, err := s.List(ctx, "tea-acme"); err != nil || len(got) != 2 || got[1].ID != doc.ID {
		t.Fatalf("List = %v, %v", got, err)
	}
	url, err := s.DownloadURL(ctx, "tea-acme", doc.ID)
	if err != nil || url != "https://api.bex.test/documents/tea-acme/made-up" {
		t.Fatalf("DownloadURL = %q, %v", url, err)
	}
	if len(sink.events) != 0 {
		t.Fatalf("reading the list and the address recorded %+v; only a download is one", sink.events)
	}

	w := open(t, s, &member, http.MethodGet, url)
	if w.Code != http.StatusOK || w.Body.String() != string(doc.Content) {
		t.Fatalf("GET = %d, %d bytes; want the file's %d", w.Code, w.Body.Len(), len(doc.Content))
	}
	for name, want := range map[string]string{
		"Content-Type": "application/pdf", "Content-Disposition": "inline; filename=made-up-2.1.pdf",
		"Content-Security-Policy": "frame-ancestors 'none'",
	} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if len(sink.events) != 1 {
		t.Fatalf("one download recorded %d rows: %+v", len(sink.events), sink.events)
	}
	ev := sink.events[0]
	if ev.Verb != core.AuditVerbDownloadDocument || ev.Outcome != core.AuditAllowed || ev.Caller != member.Subject ||
		ev.Resource != core.WorkspaceObject("tea-acme") || ev.Target != "document:made-up" || ev.TargetName != "Made-up document 2.1" {
		t.Errorf("recorded %+v", ev)
	}

	if w := open(t, s, &member, http.MethodHead, url); w.Code != http.StatusMethodNotAllowed || len(sink.events) != 1 {
		t.Errorf("HEAD = %d with %d rows; want 405 and no second row", w.Code, len(sink.events))
	}
}

func TestAnUnknownDocumentIsNotFound(t *testing.T) {
	for name, s := range map[string]*Service{
		"none offered": func() *Service { s, _ := newService(true); return s }(),
		"another one":  func() *Service { s, _ := newService(true, madeUp("made-up", "1.0")); return s }(),
	} {
		ctx := core.WithIdentity(context.Background(), member)
		if _, err := s.DownloadURL(ctx, "tea-acme", "gone"); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s: DownloadURL = %v, want not found", name, err)
		}
		if w := open(t, s, &member, http.MethodGet, "/documents/tea-acme/gone"); w.Code != http.StatusNotFound {
			t.Errorf("%s: GET = %d, want 404", name, w.Code)
		}
		if n := len(s.Audit.(*auditSink).events); n != 0 {
			t.Errorf("%s: %d rows for a download that did not happen", name, n)
		}
	}
}

// No key, no token and no stranger gets a document, and none of them leaves a
// DocumentDownloadEvent.
func TestOnlyAMembersBrowserSessionDownloads(t *testing.T) {
	doc := madeUp("made-up", "1.0")
	for name, tc := range map[string]struct {
		id    *core.Identity
		allow bool
	}{
		"signed out":                     {nil, true},
		"an API key":                     {&apiKey, true},
		"a person's OAuth token":         {&token, true},
		"a person outside the workspace": {&member, false},
	} {
		s, sink := newService(tc.allow, doc)
		ctx := context.Background()
		if tc.id != nil {
			ctx = core.WithIdentity(ctx, *tc.id)
		}
		if _, err := s.List(ctx, "tea-acme"); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s: List = %v, want forbidden", name, err)
		}
		if _, err := s.DownloadURL(ctx, "tea-acme", doc.ID); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s: DownloadURL = %v, want forbidden", name, err)
		}
		w := open(t, s, tc.id, http.MethodGet, "/documents/tea-acme/made-up")
		if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "%PDF") {
			t.Errorf("%s: GET = %d %s, want 403 and no file", name, w.Code, w.Body)
		}
		for _, ev := range sink.events {
			if ev.Verb == core.AuditVerbDownloadDocument {
				t.Errorf("%s: recorded a download: %+v", name, ev)
			}
		}
	}
}
