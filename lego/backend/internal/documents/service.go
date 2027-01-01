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

// Package documents is Render's Compliance and Documents page (w4/m1211): the
// documents bex gives its customers to keep, listed for any member of any
// workspace whatever the role or the plan. Render's GraphQL has them and its
// REST API and MCP server do not, so neither do bex's.
//
// A published document binds bex, so a file never changes in place. Each has a
// version and the SHA-256 it was approved under, and
// TestPublishedDocumentsAreTheApprovedFiles fails when the bytes are others. A
// changed text is a new version, approved as the first one was.
package documents

import (
	"context"
	"net/url"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Document is one document bex offers, and the exact file of it.
type Document struct {
	ID          string
	Name        string
	Date        string // YYYY-MM-DD, the day this version took effect
	Description string
	Version     string
	File        string // the PDF's file name, which carries Version
	SHA256      string // of Content, in hex, as approved
	Content     []byte
}

// Published is every document bex offers. Nothing else knows which there are:
// the page, its Help menu entry and its search shortcut follow this list, and
// an empty one shows none of them.
var Published = []Document{}

// Service lists the documents and hands one out.
type Service struct {
	*core.Base
	// Documents is what the workspace is offered: Published, or a test's own.
	Documents []Document
	// PublicURL is the API's own address, which a download URL starts with.
	PublicURL string
}

// codeSessionRequired is the refusal of a caller that is no signed-in person in
// a browser. Only the dashboard has the page, so no API key and no app's token
// reaches the documents (TestTokenReach).
const codeSessionRequired = "DOCUMENT_SESSION_REQUIRED"

func (s *Service) authorize(ctx context.Context, verb, ownerID string) (string, error) {
	workspaceID, err := s.AuthorizeWorkspaceAs(ctx, verb, core.RelCanView, ownerID)
	if err != nil {
		return "", err
	}
	_, err = core.RequireBrowserSession(ctx, codeSessionRequired, "reading bex's documents requires a signed-in browser session")
	return workspaceID, err
}

func (s *Service) find(id string) (Document, error) {
	for _, d := range s.Documents {
		if d.ID == id {
			return d, nil
		}
	}
	return Document{}, core.NotFound("document")
}

// List is Render's documents(ownerId).
func (s *Service) List(ctx context.Context, ownerID string) ([]Document, error) {
	if _, err := s.authorize(ctx, "documents.List", ownerID); err != nil {
		return nil, err
	}
	return s.Documents, nil
}

// DownloadURL is Render's documentDownloadURL: the address the page opens in a
// new tab. It is no credential. Download asks for the session and the
// membership again when the address is opened, and records the download.
func (s *Service) DownloadURL(ctx context.Context, ownerID, documentID string) (string, error) {
	workspaceID, err := s.authorize(ctx, "documents.DownloadURL", ownerID)
	if err != nil {
		return "", err
	}
	d, err := s.find(documentID)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(s.PublicURL, "/") + downloadPath + url.PathEscape(workspaceID) + "/" + url.PathEscape(d.ID), nil
}

// Download hands a member the document and records it, once per request, as
// Render's DocumentDownloadEvent. A refused one is a denied documents.Download
// and no DocumentDownloadEvent.
func (s *Service) Download(ctx context.Context, ownerID, documentID string) (Document, error) {
	workspaceID, err := s.authorize(ctx, "documents.Download", ownerID)
	if err != nil {
		return Document{}, err
	}
	d, err := s.find(documentID)
	if err != nil {
		return Document{}, err
	}
	s.RecordDocumentDownloaded(ctx, workspaceID, d.ID, d.Name+" "+d.Version)
	return d, nil
}
