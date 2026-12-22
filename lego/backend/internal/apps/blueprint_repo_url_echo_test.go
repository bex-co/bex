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
