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
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// echoMarker stands for a secret pasted into the wrong field (w22/m1214).
const echoMarker = "SECRET-MARKER-7f3a"

// requireNoEchoMarker fails when text, or err's message and a coded error's
// extensions, carry the marker in any case.
func requireNoEchoMarker(t *testing.T, what string, err error, text ...string) {
	t.Helper()
	all := strings.Join(text, " ")
	if err != nil {
		all += " " + err.Error()
		var coded *core.CodedError
		if errors.As(err, &coded) {
			all += fmt.Sprint(coded.Extensions())
		}
	}
	if strings.Contains(strings.ToLower(all), strings.ToLower(echoMarker)) {
		t.Errorf("%s repeats the caller's value: %s", what, all)
	}
}

// w34-routine/484: a Blueprint repository URL that names no owner/repo was
// answered with the URL quoted back and reason invalid_path, which is about
// the path argument. Read through the real github fetcher, the preview and
// the create now answer repo_not_found_or_no_access, as a host bex reads
// nothing from does, and repeat no part of the URL; a URL with credentials in
// it is refused before any read, by the rule.
func TestMalformedBlueprintRepoURLIsNotAPathAndIsNotRepeated(t *testing.T) {
	fetcher := (&github.Service{}).BlueprintFileFetcher()
	for _, repo := range []string{
		"https://github.com/" + echoMarker,
		"https://gitlab.com/" + echoMarker,
		"https://bitbucket.org/" + echoMarker,
		"https://user:" + echoMarker + "@github.com/onlyone",
	} {
		t.Run(repo, func(t *testing.T) {
			preview := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, GitFetcher: fetcher}
			p, err := preview.PreviewBlueprint(context.Background(), "", repo, "main", "", "")
			switch {
			case err != nil && !errors.Is(err, core.ErrBadRequest):
				t.Fatalf("PreviewBlueprint = %v, want a soft result or a 400", err)
			case err == nil && (p.Reason != BlueprintFetchRepoNotFound || p.Found):
				t.Fatalf("preview = %+v, want reason %q", p, BlueprintFetchRepoNotFound)
			}
			requireNoEchoMarker(t, "preview", err, p.Error)

			svc := newBlueprintService(newFakeBlueprintStore(), fakeWorkspace{"user-a": "tea-a"})
			svc.GitFetcher = fetcher
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
			_, err = svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: repo, Branch: "main"})
			var coded *core.CodedError
			if !errors.Is(err, core.ErrBadRequest) || errors.As(err, &coded) && coded.Code == string(BlueprintFetchInvalidPath) {
				t.Fatalf("CreateBlueprint = %v, want a 400 that is not %s", err, BlueprintFetchInvalidPath)
			}
			requireNoEchoMarker(t, "create", err)
		})
	}
}

// unsupportedBlueprintHostRule is the refusal of a Blueprint repository on a
// host bex reads no Blueprint from (w22/121).
const unsupportedBlueprintHostRule = "repo must be a public repository on github.com, gitlab.com or bitbucket.org, as on Render"

// w22/121: a Blueprint repository on a host bex reads nothing from was
// refused with that host in the message and in params.host, and the host is
// the caller's value: a secret pasted as the repository came back. The
// refusal now states the rule. Read through the real github fetcher, with a
// branch and without, none of RefuseBlueprintHost, the preview, either create
// or a sync and its history repeats the host.
func TestUnsupportedBlueprintHostIsNotRepeated(t *testing.T) {
	fetcher := (&github.Service{}).BlueprintFileFetcher()
	for _, repo := range []string{
		"https://" + echoMarker + "/owner/repo",
		"https://" + echoMarker + ".example/owner/repo",
		"https://" + echoMarker + ".gitlab.com/owner/repo",
		"https://gitlab.com." + echoMarker + "/owner/repo",
		"https://" + echoMarker + ".example/@github.com/owner/repo",
	} {
		t.Run(repo, func(t *testing.T) {
			err := github.RefuseBlueprintHost(repo)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != github.CodeBlueprintHostUnsupported || err.Error() != unsupportedBlueprintHostRule {
				t.Errorf("RefuseBlueprintHost = %v, want %s %q", err, github.CodeBlueprintHostUnsupported, unsupportedBlueprintHostRule)
			}
			requireNoEchoMarker(t, "RefuseBlueprintHost", err)

			for _, branch := range []string{"main", ""} {
				preview := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, GitFetcher: fetcher}
				p, err := preview.PreviewBlueprint(context.Background(), "", repo, branch, "", "")
				if err != nil || p.Found || p.Reason != BlueprintFetchRepoNotFound || p.Error != unsupportedBlueprintHostRule {
					t.Errorf("branch %q: preview = %q %q, %v; want %s %q", branch, p.Reason, p.Error, err, BlueprintFetchRepoNotFound, unsupportedBlueprintHostRule)
				}
				requireNoEchoMarker(t, "preview", nil, p.Error)

				svc, st, ctx := newOnboardingService(t, onboardingManifest)
				svc.GitFetcher = fetcher
				gh := &fakeCloneTokens{defaultBranch: "main"}
				svc.GitHub = gh
				var sourceBranch *string
				if branch != "" {
					sourceBranch = &branch
				}
				for name, create := range map[string]func() error{
					"CreateBlueprint": func() error {
						_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: repo, Branch: branch, Name: "bp"})
						return err
					},
					"CreatePlannedBlueprint": func() error {
						_, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "bp", OwnerID: "tea-a",
							Source: RenderBlueprintSource{Repo: repo, Branch: sourceBranch}})
						return err
					},
				} {
					err := create()
					var c *core.CodedError
					if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &c) || c.Code != string(BlueprintFetchRepoNotFound) || err.Error() != unsupportedBlueprintHostRule {
						t.Errorf("branch %q: %s = %v, want 400 %s %q", branch, name, err, BlueprintFetchRepoNotFound, unsupportedBlueprintHostRule)
					}
					requireNoEchoMarker(t, name, err)
				}
				if gh.validateCalls != 0 || len(st.blueprints) != 0 {
					t.Errorf("branch %q: looked up a default branch %d times and saved %d Blueprints, want none", branch, gh.validateCalls, len(st.blueprints))
				}
			}

			// A Blueprint stored before the refusal: its sync is refused the
			// same way, and the history every viewer reads repeats nothing.
			fs := newFakeBlueprintStore(store.Blueprint{
				ID: "blp-1", TenantID: "tea-a", Repo: repo,
				Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
				Status: "active", Name: "app",
			})
			svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
			svc.GitFetcher = fetcher
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
			_, err = svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
			if !errors.Is(err, core.ErrBadRequest) || err.Error() != unsupportedBlueprintHostRule {
				t.Errorf("SyncBlueprint = %v, want 400 %q", err, unsupportedBlueprintHostRule)
			}
			requireNoEchoMarker(t, "SyncBlueprint", err)
			if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].ErrorMessage == nil {
				t.Fatalf("sync history = %+v, want one failed run", fs.insertedSyncs)
			}
			if got, want := *fs.insertedSyncs[0].ErrorMessage, string(BlueprintFetchRepoNotFound)+": "+unsupportedBlueprintHostRule; got != want {
				t.Errorf("sync history records %q, want %q", got, want)
			}
		})
	}
}
