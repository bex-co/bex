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

package deploys

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// valueFreeMarker stands for a secret pasted into the wrong field. An image
// reference must be lowercase, so imageUrl carries its lowercase spelling.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// assertValueFree fails when err lacks sentinel or code, or repeats the marker
// in its message or in the params REST and GraphQL carry.
func assertValueFree(t *testing.T, err, sentinel error, code string) {
	t.Helper()
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
	marker := strings.ToLower(valueFreeMarker)
	if strings.Contains(strings.ToLower(err.Error()), marker) {
		t.Errorf("err = %q repeats the value sent", err)
	}
	var coded *core.CodedError
	if code == "" {
		return
	}
	if !errors.As(err, &coded) || coded.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
	if ext := fmt.Sprint(coded.Extensions()); strings.Contains(strings.ToLower(ext), marker) {
		t.Errorf("extensions = %s repeat the value sent", ext)
	}
}

// A deploy trigger's refusal of clearCache, imageUrl, commitId or buildId
// names the field and what it accepts, never the value (ADR006, w22/m1214;
// w34-routine/424 and 465). Each keeps its status and code.
func TestTriggerRefusalsNeverEchoTheValue(t *testing.T) {
	ctx := context.Background()

	t.Run("clearCache", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
		_, err := svc.Trigger(ctx, "web", TriggerParams{ClearCache: valueFreeMarker})
		assertValueFree(t, err, core.ErrBadRequest, "")
		_, err = clearCacheArg(valueFreeMarker)
		assertValueFree(t, err, core.ErrBadRequest, "")
		assertValueFree(t, UnknownClearCacheError(), core.ErrBadRequest, "")
	})

	t.Run("build source clearCache", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), sampleBuildSource("bds-git", "https://github.com/acme/web"))
		_, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{ClearCache: valueFreeMarker})
		assertValueFree(t, err, core.ErrBadRequest, "")
	})

	t.Run("imageUrl of another repository", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
		image := "docker.io/" + strings.ToLower(valueFreeMarker) + "/app:v1"
		_, err := svc.Trigger(ctx, "web", TriggerParams{ImageURL: image})
		assertValueFree(t, err, core.ErrBadRequest, "")
		if !strings.Contains(err.Error(), "configured image docker.io/library/web") {
			t.Errorf("err = %q, want the service's own image named", err)
		}
	})

	// w22/m1215: a reference the grammar or the registry policy refuses is
	// refused by rule, in the reference, the digest or the registry host.
	t.Run("imageUrl the grammar or the registry policy refuses", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
		lower := strings.ToLower(valueFreeMarker)
		for _, image := range []string{
			"docker.io/" + valueFreeMarker + "/web:v1",
			"docker.io/library/web@sha256:" + lower,
			lower + ".lan/library/web:v1",
		} {
			_, err := svc.Trigger(ctx, "web", TriggerParams{ImageURL: image})
			assertValueFree(t, err, core.ErrBadRequest, "")
			if !strings.HasPrefix(err.Error(), "bad request: imageUrl: image ") {
				t.Errorf("err = %q, want the field and its rule", err)
			}
		}
	})

	t.Run("commitId the repository does not have", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), repoApp("web", "srv-1", "main"))
		svc.Commits = &fakeResolver{err: store.ErrCommitNotFound}
		_, err := svc.Trigger(ctx, "web", TriggerParams{CommitID: valueFreeMarker})
		assertValueFree(t, err, core.ErrNotFound, commitNotFoundCode)

		// The deploy hook's 404 names its ref parameter, not the ref.
		hook, err := svc.GetDeployHook(ctx, "web")
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		svc.DeployHookHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, hook.URL+"&ref="+url.QueryEscape(valueFreeMarker), nil))
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), valueFreeMarker) {
			t.Errorf("hook = %d %s, want a 404 that does not repeat the ref", rec.Code, rec.Body)
		}
	})

	t.Run("buildId that names no build", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), builtCarrier("bds-1", "zot/src@sha256:new"), linkedService("web", "srv-1", "bds-1", "", false))
		for _, buildID := range []string{valueFreeMarker, "bld-" + valueFreeMarker} {
			_, err := svc.Trigger(ctx, "web", TriggerParams{BuildID: buildID})
			assertValueFree(t, err, core.ErrNotFound, buildNotFoundCode)
		}
	})

	t.Run("deploy.serviceIds outside serviceIds", func(t *testing.T) {
		f := newLinkFixture(t, newFakeStore(), gitSource)
		deployIDs := []string{valueFreeMarker}
		_, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{
			ServiceIDs: []string{f.auto},
			Deploy:     &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &deployIDs},
		})
		assertValueFree(t, err, core.ErrBadRequest, "")
	})
}
