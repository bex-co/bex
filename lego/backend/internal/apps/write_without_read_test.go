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
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// scopedTo is user-a through a connected app's token that holds scopes.
func scopedTo(scopes string) context.Context {
	return core.WithStrictJSONDecoding(core.WithIdentity(context.Background(), core.Identity{
		Subject: "user-a", Method: core.MethodOAuth2, Human: true, CanonicalScopes: scopes,
	}))
}

// restAnswer is the 200 body svc answers ctx's caller.
func restAnswer(t *testing.T, svc *Service, ctx context.Context, method, path, body string) map[string]any {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s = %d %s, want 200", method, path, rec.Code, rec.Body)
	}
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// w36/037: a write that lands answers what it saved to a token without
// bex.read. A read-back through a can_view verb told such a caller 403, so it
// retried or reported a failure while its change was live. The answer shows
// nothing the token could not already read, and the read verbs still refuse it.
func TestBuildSourceUpdateAnswersATokenWithoutRead(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	src, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	st.latestDeploys[src.ID] = store.Deploy{
		ID: "dep-0123456789abcdefghij", AppID: src.ID, Status: store.DeployLive, Repo: monorepoSource.Git.RepoURL, Runtime: "node",
	}
	const update = `{"name":"Renamed","git":{"branch":"next"}}`
	path := "/v1/build-sources/" + src.ID
	writeOnly := scopedTo(core.ScopeWrite)

	got := restAnswer(t, svc, writeOnly, http.MethodPatch, path, update)
	if git, _ := got["git"].(map[string]any); got["name"] != "Renamed" || git["branch"] != "next" {
		t.Errorf("answer = %v, want the saved name and branch", got)
	}
	if carrier := getTenantApp(t, svc.Client, "tea-a", src.ID); carrier.Spec.Branch != "next" {
		t.Errorf("saved branch = %q, want next", carrier.Spec.Branch)
	}
	// The same request again changes nothing, and has always answered this token.
	if again := restAnswer(t, svc, writeOnly, http.MethodPatch, path, update); !reflect.DeepEqual(got, again) {
		t.Errorf("answer to the change = %v\nanswer to the same request again = %v", got, again)
	}
	if _, err := svc.GetBuildSource(writeOnly, src.ID); !core.IsInsufficientScope(err) {
		t.Errorf("GetBuildSource = %v, want the scope refusal", err)
	}
	// GraphQL and MCP also answer the latest build, which needs bex.read.
	for scopes, want := range map[string]bool{core.ScopeWrite: false, core.ScopeRead + " " + core.ScopeWrite: true} {
		view, err := svc.UpdateBuildSource(scopedTo(scopes), src.ID, UpdateBuildSourceRequest{Name: strPtr("For " + scopes)})
		if err != nil || (view.LatestBuild != nil) != want {
			t.Errorf("latest build in the answer to %s = %+v (%v), want one: %t", scopes, view.LatestBuild, err, want)
		}
	}
}

func TestBuildSourceCreateAnswersATokenWithoutRead(t *testing.T) {
	svc, _, _ := newBuildSourceService(t)
	got, err := svc.CreateBuildSource(scopedTo(core.ScopeWrite), monorepoSource)
	if err != nil {
		t.Fatalf("CreateBuildSource: %v", err)
	}
	if carrier := getTenantApp(t, svc.Client, "tea-a", got.ID); got.Name != "Mono" || got.Git == nil || got.Git.Branch != carrier.Spec.Branch {
		t.Errorf("answer = %+v, want the created build source", got)
	}
}

func TestAutoscalingOffAnswersATokenWithoutRead(t *testing.T) {
	web := paidWebApp("web")
	web.Namespace, web.Labels = "tea-a", map[string]string{core.LabelTenant: "tea-a", core.LabelServiceName: "web"}
	web.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: int32p(50), DisabledMemoryPercent: int32p(80)}
	svc, _, _ := newBuildSourceService(t, web)
	writeOnly := scopedTo(core.ScopeWrite)
	const off = `{"enabled":false,"min":0,"max":0,"criteria":{"cpu":{"enabled":false,"percentage":0},"memory":{"enabled":false,"percentage":0}}}`

	got := restAnswer(t, svc, writeOnly, http.MethodPut, "/v1/services/web/autoscaling", off)
	if got["enabled"] != false || got["min"] != 1.0 || got["max"] != 3.0 {
		t.Errorf("answer = %v, want the settings the disable kept, turned off", got)
	}
	// Any other write to the service answers this token the same settings:
	// GraphQL's setHealthCheckPath, for one, with its autoscaling field.
	other, err := svc.SetHealthCheckPath(writeOnly, "web", "/up")
	if err != nil || other.Autoscaling == nil {
		t.Fatalf("SetHealthCheckPath = %+v, %v, want the service with its autoscaling", other, err)
	}
	raw, err := json.Marshal(renderAutoscalingConfigFromView(*other.Autoscaling))
	if err != nil {
		t.Fatal(err)
	}
	var shown map[string]any
	if err := json.Unmarshal(raw, &shown); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, shown) {
		t.Errorf("answer = %v\nautoscaling in another write's answer = %v", got, shown)
	}
	if again := restAnswer(t, svc, writeOnly, http.MethodPut, "/v1/services/web/autoscaling", off); !reflect.DeepEqual(got, again) {
		t.Errorf("answer to the change = %v\nanswer to the same request again = %v", got, again)
	}
	if _, err := svc.GetAutoscaling(writeOnly, "web"); !core.IsInsufficientScope(err) {
		t.Errorf("GetAutoscaling = %v, want the scope refusal", err)
	}
}

// The two service writes that read the service back once another verb has
// written: a restart, and update_service's autoscaling. A token with bex.read
// keeps Get's answer, which computes more than a write's.
func TestServiceWritesAnswerATokenWithoutRead(t *testing.T) {
	for name, write := range map[string]func(*Service, context.Context) (AppView, error){
		"restart": func(svc *Service, ctx context.Context) (AppView, error) { return svc.Restart(ctx, "web") },
		"autoscaling": func(svc *Service, ctx context.Context) (AppView, error) {
			return svc.ApplyServicePatch(ctx, "web", ServicePatch{Autoscaling: &SetAutoscalingRequest{MinInstances: 1, MaxInstances: 3, TargetCPUPercent: int32p(60)}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			web := paidWebApp("web")
			web.Namespace, web.Labels = "tea-a", map[string]string{core.LabelTenant: "tea-a", core.LabelServiceName: "web"}
			svc, _, _ := newBuildSourceService(t, web)
			svc.RestartDeploy = func(context.Context, string) error { return nil }
			got, err := write(svc, scopedTo(core.ScopeWrite))
			if err != nil {
				t.Fatalf("a write that landed = %v", err)
			}
			var app appv1alpha1.App
			if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: "web"}, &app); err != nil {
				t.Fatal(err)
			}
			if saved := svc.view(&app); !reflect.DeepEqual(got, saved) {
				t.Errorf("answer = %+v\nwant the service as saved = %+v", got, saved)
			}
			if _, err := svc.Get(scopedTo(core.ScopeWrite), "web"); !core.IsInsufficientScope(err) {
				t.Errorf("Get = %v, want the scope refusal", err)
			}
			reader := scopedTo(core.ScopeRead + " " + core.ScopeWrite)
			got, err = write(svc, reader)
			if err != nil {
				t.Fatal(err)
			}
			if want, err := svc.Get(reader, "web"); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("answer to a token with bex.read = %+v\nwant Get's = %+v, %v", got, want, err)
			}
		})
	}
}
