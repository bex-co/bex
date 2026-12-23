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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
)

// w22/m1215: a Blueprint fetch's refusal says what is wrong by its reason and
// never repeats the branch or the file path the caller sent, either of which
// may be a secret pasted into the wrong field (ADR006 § A refusal names the
// field). The preview's soft result and a create's refusal are the same
// sentence.
func TestBlueprintFetchRefusalsDoNotRepeatTheBranchOrPath(t *testing.T) {
	const marker = echoMarker
	for _, tc := range []struct {
		reason BlueprintPreviewReason
		path   string
		err    error
	}{
		{BlueprintFetchBranchNotFound, "", fmt.Errorf("%w: %w", github.ErrBranchNotFound, &github.APIError{Status: 404})},
		{BlueprintFetchFileNotFound, "infra/" + marker + ".yaml", fmt.Errorf("github: file not found: %w", &github.APIError{Status: 404})},
		{BlueprintFetchFileNotFound, "", fmt.Errorf("github: file not found: %w", &github.APIError{Status: 404})},
		{BlueprintFetchFileTooLarge, "infra/" + marker + ".yaml", github.ErrFileTooLarge},
		{BlueprintFetchAmbiguousFilename, "", ErrBlueprintFilenameAmbiguous},
	} {
		t.Run(string(tc.reason)+" "+tc.path, func(t *testing.T) {
			preview := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, GitFetcher: fakeBlueprintFetcher{err: tc.err}}
			p, err := preview.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", marker, tc.path, "")
			if err != nil || p.Found || p.Reason != tc.reason || p.Error == "" {
				t.Fatalf("preview = %+v err=%v, want reason %s", p, err, tc.reason)
			}
			requireNoEchoMarker(t, "preview", nil, p.Error)

			svc := newBlueprintService(newFakeBlueprintStore(), fakeWorkspace{"user-a": "tea-a"})
			svc.GitFetcher = fakeBlueprintFetcher{contents: stackManifest, err: tc.err}
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
			_, err = svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: marker, Path: tc.path})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != string(tc.reason) {
				t.Fatalf("CreateBlueprint = %v, want %s", err, tc.reason)
			}
			requireNoEchoMarker(t, "CreateBlueprint", err)
			if err.Error() != p.Error {
				t.Errorf("create answers %q, the preview %q: want one sentence", err.Error(), p.Error)
			}
		})
	}
}
