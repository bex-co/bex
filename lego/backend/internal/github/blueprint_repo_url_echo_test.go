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

package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const repoURLMarker = "SECRET-MARKER-7f3a"

// requireNoRepoURLMarker fails when err, or a coded error's extensions, carry
// the marker in any case (core.CanonicalRepo lowercases what it reads).
func requireNoRepoURLMarker(t *testing.T, what string, err error) {
	t.Helper()
	text := err.Error()
	var coded *core.CodedError
	if errors.As(err, &coded) {
		text += fmt.Sprint(coded.Extensions())
	}
	if strings.Contains(strings.ToLower(text), strings.ToLower(repoURLMarker)) {
		t.Errorf("%s repeats the repository URL: %q", what, text)
	}
}

// w34-routine/484: a Blueprint repository URL that names no owner/repo was
// refused as `repo URL "<url>" is not an owner/repo URL`, credentials in its
// userinfo included. The refusal now states the rule, is still a 400, and is
// ErrNotOwnerRepoURL so apps does not read it as a bad path.
func TestBlueprintRepoURLRefusalNeverRepeatsTheURL(t *testing.T) {
	ctx := context.Background()
	for _, repo := range []string{
		"https://user:" + repoURLMarker + "@github.com/onlyone",
		"https://" + repoURLMarker + "@github.com/onlyone",
		"https://github.com/" + repoURLMarker,
		"https://gitlab.com/" + repoURLMarker,
		"https://bitbucket.org/" + repoURLMarker,
		"https://bitbucket.org/a/b/" + repoURLMarker,
		"https://user:" + repoURLMarker + "@gitlab.com/onlyone",
	} {
		t.Run(repo, func(t *testing.T) {
			f := newBlueprintSourceService(&fakeClient{commitSHA: testCommitB}).BlueprintFileFetcher()
			_, resolveErr := f.ResolveBlueprintCommit(ctx, "ws-1", repo, "main")
			_, fetchErr := f.FetchBlueprintFileAtCommit(ctx, "ws-1", repo, testCommitA, "render.yaml")
			for what, err := range map[string]error{"resolve": resolveErr, "fetch": fetchErr} {
				if !errors.Is(err, core.ErrBadRequest) {
					t.Fatalf("%s = %v, want a bad request", what, err)
				}
				requireNoRepoURLMarker(t, what, err)
			}
		})
	}
	// The URLs with no owner/repo path are the sentinel apps classifies.
	f := newBlueprintSourceService(&fakeClient{commitSHA: testCommitB}).BlueprintFileFetcher()
	for _, repo := range []string{"https://user:" + repoURLMarker + "@github.com/onlyone", "https://gitlab.com/" + repoURLMarker} {
		if _, err := f.ResolveBlueprintCommit(ctx, "ws-1", repo, "main"); !errors.Is(err, ErrNotOwnerRepoURL) {
			t.Errorf("%s = %v, want ErrNotOwnerRepoURL", repo, err)
		}
	}
}

// With no GitHub client at all, the refusal no longer names the repository.
func TestBlueprintFetchWithoutGitHubNeverRepeatsTheURL(t *testing.T) {
	svc := &Service{Base: &core.Base{Namespace: "default"}}
	_, err := svc.BlueprintFileFetcher().ResolveBlueprintCommit(context.Background(), "ws-1", "https://github.com/"+repoURLMarker+"/app", "main")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("resolve = %v, want a bad request", err)
	}
	requireNoRepoURLMarker(t, "resolve", err)
}
