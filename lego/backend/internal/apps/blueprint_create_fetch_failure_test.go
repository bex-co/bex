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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Connecting a Blueprint whose file cannot be fetched answers the classified
// reason and sentence the preview shows, at the status it means: the caller's
// repo, branch, path or GitHub access is a 400, GitHub being rate-limited or
// unreachable a 503. It used to be a bare `500 internal error` for every one
// (w8/134).
func TestCreateBlueprintAnswersItsFetchFailureReason(t *testing.T) {
	for _, tc := range []struct {
		name     string
		path     string
		err      error
		sentinel error
		reason   BlueprintPreviewReason
		wantIn   string
	}{
		{"missing repo", "", fmt.Errorf("%w: %w", github.ErrRepoNotFoundOrNoAccess, &github.APIError{Status: 404}), core.ErrBadRequest, BlueprintFetchRepoNotFound, "GitHub app"},
		{"missing branch", "", fmt.Errorf("%w: %w", github.ErrBranchNotFound, &github.APIError{Status: 404}), core.ErrBadRequest, BlueprintFetchBranchNotFound, "The branch does not exist"},
		{"missing file", "", fmt.Errorf("github: file not found: %w", &github.APIError{Status: 404}), core.ErrBadRequest, BlueprintFetchFileNotFound, "was not found on the branch"},
		{"invalid path", "../render.yaml", nil, core.ErrBadRequest, BlueprintFetchInvalidPath, "clean repository-relative path"},
		{"access denied", "", fmt.Errorf("github: denied: %w", &github.APIError{Status: 403}), core.ErrBadRequest, BlueprintFetchAccessDenied, "not authorized"},
		{"ambiguous filename", "", ErrBlueprintFilenameAmbiguous, core.ErrBadRequest, BlueprintFetchAmbiguousFilename, LegacyBlueprintFilename},
		{"rate limited", "", fmt.Errorf("github: limited: %w", &github.APIError{Status: 429}), core.ErrUnavailable, BlueprintFetchRateLimited, "rate-limiting"},
		{"rate limited 403", "", fmt.Errorf("github: limited: %w", &github.APIError{Status: 403, RateLimited: true, RetryAfter: 90}), core.ErrUnavailable, BlueprintFetchRateLimited, "rate-limiting"},
		{"github unreachable", "", fmt.Errorf("github: boom: %w", &github.APIError{Status: 500}), core.ErrUnavailable, BlueprintFetchUnavailable, "Could not reach GitHub"},
		// w8/344: a host bex reads no Blueprint from is named, not called a path.
		{"unsupported host", "", core.NewBadRequestError(github.CodeBlueprintHostUnsupported, "bex reads a Blueprint from a public repository on github.com, gitlab.com or bitbucket.org, as Render does; codeberg.org is not one of them", nil), core.ErrBadRequest, BlueprintFetchRepoNotFound, "codeberg.org is not one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newBlueprintService(newFakeBlueprintStore(), fakeWorkspace{"user-a": "tea-a"})
			svc.GitFetcher = fakeBlueprintFetcher{contents: stackManifest, err: tc.err}
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
			_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main", Path: tc.path})
			var coded *core.CodedError
			if !errors.Is(err, tc.sentinel) || !errors.As(err, &coded) || coded.Code != string(tc.reason) || !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("CreateBlueprint = %v, want %v coded %q naming %q", err, tc.sentinel, tc.reason, tc.wantIn)
			}
			var apiErr *github.APIError
			if tc.reason == BlueprintFetchRateLimited && errors.As(tc.err, &apiErr) && apiErr.RetryAfter > 0 {
				if got := coded.Params["retryAfterSeconds"]; got != apiErr.RetryAfter {
					t.Fatalf("retryAfterSeconds = %v, want %d", got, apiErr.RetryAfter)
				}
			}
		})
	}
}

// A Blueprint file larger than the 1 MiB Git read limit is a deterministic
// refusal, not an outage: the create answers 400 (never 503), the sync
// records a failure no retry can clear, and the dashboard offers no Retry.
func TestTooLargeBlueprintFileIsNotRetryable(t *testing.T) {
	tooLarge := func() error {
		return fmt.Errorf("github: file %q at ref %q: %w", "render.yaml", "abc123", github.ErrFileTooLarge)
	}
	t.Run("create", func(t *testing.T) {
		svc := newBlueprintService(newFakeBlueprintStore(), fakeWorkspace{"user-a": "tea-a"})
		svc.GitFetcher = fakeBlueprintFetcher{err: tooLarge()}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
		_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != string(BlueprintFetchFileTooLarge) || !strings.Contains(err.Error(), "1 MiB") {
			t.Fatalf("CreateBlueprint = %v, want 400 coded file_too_large naming the 1 MiB limit", err)
		}
		if RetryableBlueprintFetch(BlueprintPreviewReason(coded.Code)) {
			t.Fatalf("file_too_large must not be retryable")
		}
	})
	t.Run("sync", func(t *testing.T) {
		fs := newFakeBlueprintStore(store.Blueprint{
			ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
			Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
			Status: "active", Name: "app",
		})
		svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
		svc.GitFetcher = fakeBlueprintFetcher{err: tooLarge()}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
		_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != string(BlueprintFetchFileTooLarge) {
			t.Fatalf("SyncBlueprint = %v, want 400 coded file_too_large", err)
		}
		if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].ErrorMessage == nil ||
			!strings.HasPrefix(*fs.insertedSyncs[0].ErrorMessage, string(BlueprintFetchFileTooLarge)+": ") {
			t.Fatalf("sync history = %+v, want one failed run recording file_too_large first", fs.insertedSyncs)
		}
	})
	t.Run("preview", func(t *testing.T) {
		svc := &Service{
			Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
			GitFetcher: fakeBlueprintFetcher{err: tooLarge()},
		}
		p, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", "", "")
		if err != nil {
			t.Fatalf("PreviewBlueprint: want a soft result, got %v", err)
		}
		if p.Reason != BlueprintFetchFileTooLarge {
			t.Fatalf("reason = %q, want file_too_large", p.Reason)
		}
		if RetryableBlueprintFetch(p.Reason) {
			t.Fatalf("file_too_large must not be offered a retry")
		}
	})
}

// The REST create answers that reason on the wire, never `internal error`.
func TestCreateBlueprintRESTFetchFailureIsNotA500(t *testing.T) {
	svc := newBlueprintService(newFakeBlueprintStore(), fakeWorkspace{"user-a": "tea-a"})
	svc.GitFetcher = fakeBlueprintFetcher{err: fmt.Errorf("%w: %w", github.ErrRepoNotFoundOrNoAccess, &github.APIError{Status: 404})}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/blueprints", strings.NewReader(`{"repo":"https://github.com/a/nope","branch":"main","ownerId":"tea-a"}`))
	req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	var body struct{ Code, Message string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusBadRequest || body.Code != string(BlueprintFetchRepoNotFound) || !strings.Contains(body.Message, "GitHub app") {
		t.Fatalf("POST /v1/blueprints = %d %s, want 400 %s with its sentence", rec.Code, rec.Body.String(), BlueprintFetchRepoNotFound)
	}
}

// A manual sync whose source cannot be fetched answers the same classified
// reason a create does, at the status it means, and still records the
// "<reason>: <sentence>" failure in the sync history. The history error was
// returned to the caller as it was, so a GitHub that was unreachable or
// rate-limiting answered `500 internal error` ("unavailable: Could not reach
// GitHub to read the Blueprint file", production, 2026-11-08; w21/m421).
func TestSyncBlueprintAnswersItsFetchFailureReason(t *testing.T) {
	for _, tc := range []struct {
		name     string
		err      error
		sentinel error
		reason   BlueprintPreviewReason
		wantIn   string
	}{
		{"missing file", fmt.Errorf("github: file not found: %w", &github.APIError{Status: 404}), core.ErrBadRequest, BlueprintFetchFileNotFound, "was not found on the branch"},
		{"access denied", fmt.Errorf("github: denied: %w", &github.APIError{Status: 403}), core.ErrBadRequest, BlueprintFetchAccessDenied, "not authorized"},
		{"rate limited", fmt.Errorf("github: limited: %w", &github.APIError{Status: 429}), core.ErrUnavailable, BlueprintFetchRateLimited, "rate-limiting"},
		{"rate limited 403", fmt.Errorf("github: limited: %w", &github.APIError{Status: 403, RateLimited: true}), core.ErrUnavailable, BlueprintFetchRateLimited, "rate-limiting"},
		{"github unreachable", fmt.Errorf("github: boom: %w", &github.APIError{Status: 500}), core.ErrUnavailable, BlueprintFetchUnavailable, "Could not reach GitHub"},
		{"transport failure", errors.New("dial tcp: connection refused"), core.ErrUnavailable, BlueprintFetchUnavailable, "Could not reach GitHub"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeBlueprintStore(store.Blueprint{
				ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
				Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
				Status: "active", Name: "app",
			})
			svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
			svc.GitFetcher = fakeBlueprintFetcher{err: tc.err}
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
			_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
			var coded *core.CodedError
			if !errors.Is(err, tc.sentinel) || !errors.As(err, &coded) || coded.Code != string(tc.reason) || !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("SyncBlueprint = %v, want %v coded %q naming %q", err, tc.sentinel, tc.reason, tc.wantIn)
			}
			if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].ErrorMessage == nil ||
				!strings.HasPrefix(*fs.insertedSyncs[0].ErrorMessage, string(tc.reason)+": ") {
				t.Fatalf("sync history = %+v, want one failed run recording %q first", fs.insertedSyncs, tc.reason)
			}
		})
	}
}

// The REST sync answers that class on the wire, never `internal error`.
func TestSyncBlueprintRESTFetchFailureIsNotA500(t *testing.T) {
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
	svc.GitFetcher = fakeBlueprintFetcher{err: fmt.Errorf("github: boom: %w", &github.APIError{Status: 500})}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/blueprints/blp-1/sync", strings.NewReader(`{"ownerId":"tea-a"}`))
	req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	var body struct{ Code, Message string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusServiceUnavailable || body.Code != string(BlueprintFetchUnavailable) || !strings.Contains(body.Message, "Could not reach GitHub") {
		t.Fatalf("POST /v1/blueprints/{id}/sync = %d %s, want 503 %s with its sentence", rec.Code, rec.Body.String(), BlueprintFetchUnavailable)
	}
}
