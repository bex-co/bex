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

package secrets

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// mixedEnvApp holds every kind of spec.Env variable a read lists: a literal
// and a Secret reference its Blueprint declares, and a literal it dropped.
func mixedEnvApp() *appv1alpha1.App {
	a := retainedApp("web")
	a.Annotations[core.AnnotationBlueprintEnv] = "KEEPME,DB_URL"
	a.Spec.Env = append(a.Spec.Env, secretRef("DB_URL", "dpg-x-app", "uri"))
	return a
}

func mixedEnvService(t *testing.T) (*Service, *versionedFakeSecretStore) {
	t.Helper()
	store := newVersionedFakeSecretStore()
	store.m[envPath("web")] = map[string]string{"TOKEN": "initial"}
	return newService(store, mixedEnvApp(), databaseSecret()), store
}

func listedKeys(t *testing.T, svc *Service) (keys []string, revision string) {
	t.Helper()
	listed, err := svc.EnvVarKeys(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range listed {
		keys, revision = append(keys, v.Key), v.Revision
	}
	return keys, revision
}

// w34-routine/340: an environment save answers every variable the next read
// lists, the ones spec.Env holds included, sparse or revision-checked,
// changing something or not.
func TestEnvironmentPatchAnswersTheVariablesSpecEnvHolds(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for _, mode := range []SaveMode{SaveModeOnly, SaveModeDeploy} {
			t.Run(surface+"/"+string(mode), func(t *testing.T) {
				svc, _ := mixedEnvService(t)
				call := environmentPatchSurfaceCall(t, svc, surface)
				save := func(name, value string, checked bool) {
					t.Helper()
					args := map[string]any{"saveMode": string(mode), "envVars": []map[string]any{{"key": "TOKEN", "value": value}}}
					if checked {
						_, args["expectedEnvRevision"] = listedKeys(t, svc)
					}
					var got []string
					for _, key := range call(args)["envVarKeys"].([]any) {
						got = append(got, key.(string))
					}
					want := []string{"DB_URL", "KEEPME", "MESSAGE", "TOKEN"}
					if listed, _ := listedKeys(t, svc); !slices.Equal(got, want) || !slices.Equal(listed, want) {
						t.Errorf("%s: envVarKeys = %v, the list reads %v, want %v", name, got, listed, want)
					}
				}
				save("sparse", "a", false)
				save("sparse, unchanged", "a", false)
				save("checked", "b", true)
				save("checked, unchanged", "b", true)
			})
		}
	}
}

// A variable a save deletes, renames or replaces away has left spec.Env, so
// its answer does not name it.
func TestEnvironmentPatchAnswerLeavesOutWhatItRemoved(t *testing.T) {
	for name, tc := range map[string]struct {
		patch EnvironmentPatch
		want  []string
	}{
		"delete":  {EnvironmentPatch{EnvVars: []EnvVarPatch{{Key: "KEEPME", Delete: true}}}, []string{"DB_URL", "MESSAGE", "TOKEN"}},
		"rename":  {EnvironmentPatch{EnvVars: []EnvVarPatch{{Key: "NEW", FromKey: "MESSAGE"}}}, []string{"DB_URL", "KEEPME", "NEW", "TOKEN"}},
		"replace": {EnvironmentPatch{Replace: true, EnvVars: []EnvVarPatch{{Key: "KEEPME", Value: "1"}}}, []string{"KEEPME"}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := mixedEnvService(t)
			tc.patch.SaveMode = SaveModeOnly
			result, err := svc.PatchEnvironment(auditCtx(), "web", tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if listed, _ := listedKeys(t, svc); !slices.Equal(result.EnvVarKeys, tc.want) || !slices.Equal(listed, tc.want) {
				t.Errorf("envVarKeys = %v, the list reads %v, want %v", result.EnvVarKeys, listed, tc.want)
			}
		})
	}
}

// w34-routine/340: the single-variable and whole-set writes answer the
// revision the next read lists, whether the write stored, moved or changed
// nothing, and a save checked against it lands.
func TestVariableWritesAnswerTheRevisionTheNextReadLists(t *testing.T) {
	set := func(key, value string) func(context.Context, *Service) (string, error) {
		return func(ctx context.Context, svc *Service) (string, error) {
			v, err := svc.SetEnvVar(ctx, "web", key, EnvVarWrite{Value: value})
			return v.Revision, err
		}
	}
	replace := func(vars ...EnvVarView) func(context.Context, *Service) (string, error) {
		return func(ctx context.Context, svc *Service) (string, error) {
			views, err := svc.SetEnvVars(ctx, "web", vars)
			if err != nil {
				return "", err
			}
			for _, v := range views {
				if v.Revision != views[0].Revision {
					t.Errorf("one answer carries two revisions: %+v", views)
				}
			}
			return views[0].Revision, nil
		}
	}
	for name, write := range map[string]func(context.Context, *Service) (string, error){
		"set a stored variable":             set("TOKEN", "next"),
		"set the stored value":              set("TOKEN", "initial"),
		"set a declared variable":           set("KEEPME", "2"),
		"set the declared value":            set("KEEPME", "1"),
		"set a declared reference":          set("DB_URL", "postgres://other"),
		"set a retained variable":           set("MESSAGE", "hello from bex"),
		"replace, dropping the others":      replace(EnvVarView{Key: "TOKEN", Value: "next"}),
		"replace, keeping a declared value": replace(EnvVarView{Key: "KEEPME", Value: "1"}, EnvVarView{Key: "TOKEN", Value: "initial"}),
	} {
		for _, staged := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				svc, _ := mixedEnvService(t)
				ctx := auditCtx()
				if staged {
					ctx = WithStagedWrite(ctx)
				}
				// Again, for the answer of a write that changes nothing.
				for range 2 {
					revision, err := write(ctx, svc)
					if err != nil {
						t.Fatal(err)
					}
					if _, listed := listedKeys(t, svc); revision == "" || revision != listed {
						t.Fatalf("staged %v: answered revision %q, the list reads %q", staged, revision, listed)
					}
					if _, err := svc.PatchEnvironment(auditCtx(), "web", EnvironmentPatch{SaveMode: SaveModeOnly,
						ExpectedEnvRevision: &revision, EnvVars: []EnvVarPatch{{Key: "KEEPME", Value: "1"}}}); err != nil && !strings.Contains(err.Error(), "was not found") {
						t.Fatalf("staged %v: a save checked against the answered revision: %v", staged, err)
					}
				}
			})
		}
	}
}

// syncingClient runs sync once, just before the first App patch, so a
// Blueprint sync lands between a write's read of the App and its patch.
type syncingClient struct {
	client.Client
	sync func()
}

func (c *syncingClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	if _, ok := obj.(*appv1alpha1.App); ok && c.sync != nil {
		sync := c.sync
		c.sync = nil
		sync()
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

// A sync that lands during a write is in no answer of that write, so the
// revision it answers is not the one that covers the sync: a save checked
// against it is refused.
func TestAWritesRevisionDoesNotCoverASyncItNeverRead(t *testing.T) {
	for name, write := range map[string]func(*Service) (string, error){
		"SetEnvVar": func(svc *Service) (string, error) {
			v, err := svc.SetEnvVar(auditCtx(), "web", "TOKEN", EnvVarWrite{Value: "next"})
			return v.Revision, err
		},
		"SetEnvVars": func(svc *Service) (string, error) {
			views, err := svc.SetEnvVars(auditCtx(), "web", []EnvVarView{{Key: "KEEPME", Value: "1"}, {Key: "TOKEN", Value: "next"}})
			if err != nil {
				return "", err
			}
			return views[0].Revision, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := mixedEnvService(t)
			plain := svc.Client
			svc.Client = &syncingClient{Client: plain, sync: func() {
				syncSpecEnv(t, plain, "web", setSpecEnv("KEEPME", "from the sync"))
			}}
			revision, err := write(svc)
			if err != nil {
				t.Fatal(err)
			}
			if revision == "" {
				t.Fatal("no revision answered")
			}
			requireRevisionConflict(t, svc, "REST", revision, "KEEPME")
		})
	}
}

// A caller that may write the environment but not read it learns from a
// write's answer neither the variables spec.Env holds nor a revision: a scoped
// key granted only to set values, an OAuth token without the sensitive scope,
// and a role without can_view_sensitive.
func TestAWriteOnlyCallerLearnsNothingMoreFromAWrite(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	for name, tc := range map[string]struct {
		caller context.Context
		wire   func(*Service)
	}{
		"key granted writes only": {key, func(svc *Service) {
			svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrantFromEntries([]string{"services_env:write"}), nil
			})
		}},
		"OAuth token without bex.sensitive": {core.WithIdentity(context.Background(), core.Identity{
			Subject: "u-1", ClientID: "third-party", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
		}), func(*Service) {}},
		"role without can_view_sensitive": {auditCtx(), func(svc *Service) { svc.Authz = denyingChecker{core.RelCanViewSensitive} }},
	} {
		t.Run(name, func(t *testing.T) {
			svc, store := mixedEnvService(t)
			tc.wire(svc)
			if svc.environmentReadable(tc.caller, mixedEnvApp()) {
				t.Fatal("the caller can read the environment")
			}
			for _, req := range []struct{ method, path, body string }{
				{http.MethodPatch, "/v1/services/web/environment", `{"saveMode":"save_only","envVars":[{"key":"TOKEN","value":"v"}]}`},
				{http.MethodPut, "/v1/services/web/env-vars/TOKEN", `{"value":"w"}`},
				{http.MethodPut, "/v1/services/web/env-vars/KEEPME", `{"value":"1"}`},
				{http.MethodPut, "/v1/services/web/env-vars", `[{"key":"TOKEN","value":"x"}]`},
			} {
				rec := serveRESTContext(tc.caller, svc, req.method, req.path, req.body)
				if rec.Code != http.StatusOK || !json.Valid(rec.Body.Bytes()) {
					t.Fatalf("%s %s = %d %s", req.method, req.path, rec.Code, rec.Body)
				}
				for _, hidden := range []string{"DB_URL", "MESSAGE", "postgresql://", envRevisionPrefix, envSpecRevisionPrefix} {
					if strings.Contains(rec.Body.String(), hidden) {
						t.Errorf("%s %s shows %s: %s", req.method, req.path, hidden, rec.Body)
					}
				}
			}
			if store.versions[envPath("web")] == 0 {
				t.Fatal("no write landed")
			}
		})
	}
}
