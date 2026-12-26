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
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// environmentVerbs is every verb that reads or writes one App's environment for
// its caller, by whether it writes.
func environmentVerbs(svc *Service) map[string]struct {
	writes bool
	call   func(ctx context.Context, target string) error
} {
	type verb = struct {
		writes bool
		call   func(ctx context.Context, target string) error
	}
	read := func(call func(ctx context.Context, target string) error) verb { return verb{call: call} }
	write := func(call func(ctx context.Context, target string) error) verb { return verb{writes: true, call: call} }
	return map[string]verb{
		"ListEnvVars":     read(func(ctx context.Context, id string) error { _, err := svc.ListEnvVars(ctx, id); return err }),
		"ListEnvVarsPage": read(func(ctx context.Context, id string) error { _, err := svc.ListEnvVarsPage(ctx, id, "", 0); return err }),
		"GetEnvVar":       read(func(ctx context.Context, id string) error { _, err := svc.GetEnvVar(ctx, id, "HELD"); return err }),
		"EnvVarKeys":      read(func(ctx context.Context, id string) error { _, err := svc.EnvVarKeys(ctx, id); return err }),
		"EnvVarValue":     read(func(ctx context.Context, id string) error { _, err := svc.EnvVarValue(ctx, id, "HELD"); return err }),
		"ListEnvVarNames": read(func(ctx context.Context, id string) error { _, err := svc.ListEnvVarNames(ctx, id); return err }),
		"ListSecretFiles": read(func(ctx context.Context, id string) error { _, err := svc.ListSecretFiles(ctx, id); return err }),
		"ListSecretFilesPage": read(func(ctx context.Context, id string) error {
			_, err := svc.ListSecretFilesPage(ctx, id, "", 0)
			return err
		}),
		"ListSecretFilesWithContentPage": read(func(ctx context.Context, id string) error {
			_, err := svc.ListSecretFilesWithContentPage(ctx, id, "", 0)
			return err
		}),
		"GetSecretFile": read(func(ctx context.Context, id string) error {
			_, err := svc.GetSecretFile(ctx, id, "held.pem")
			return err
		}),
		"SecretFileNames": read(func(ctx context.Context, id string) error { _, err := svc.SecretFileNames(ctx, id); return err }),
		"SecretFileContent": read(func(ctx context.Context, id string) error {
			_, err := svc.SecretFileContent(ctx, id, "held.pem")
			return err
		}),
		"EnvironmentKeysAccess": read(EnvironmentKeysAccess(svc)),
		"BlueprintEnvHeld": read(func(ctx context.Context, id string) error {
			_, _, err := BlueprintEnvHeld(svc)(ctx, id, map[string]string{"HELD": "v"})
			return err
		}),
		"BlueprintSeedsFit": read(func(ctx context.Context, id string) error {
			return BlueprintSeedsFit(svc)(ctx, id, map[string]string{"HELD": "v"}, nil)
		}),
		// A copy whose source may lack the variable is refused like any other.
		"CopiedEnvValues": read(func(ctx context.Context, id string) error {
			_, err := NewEnvCopier(svc).CopiedEnvValues(ctx, []core.EnvVarCopy{{From: id, FromKey: "HELD", ToKey: "COPY", Optional: true}})
			return err
		}),
		"SetEnvVars": write(func(ctx context.Context, id string) error {
			_, err := svc.SetEnvVars(ctx, id, []EnvVarView{{Key: "NEW", Value: "v"}})
			return err
		}),
		"SetEnvVar": write(func(ctx context.Context, id string) error {
			_, err := svc.SetEnvVar(ctx, id, "NEW", EnvVarWrite{Value: "v"})
			return err
		}),
		"DeleteEnvVar":           write(func(ctx context.Context, id string) error { return svc.DeleteEnvVar(ctx, id, "HELD") }),
		"authorizeSetSecretFile": write(svc.authorizeSetSecretFile),
		"SetSecretFile": write(func(ctx context.Context, id string) error {
			_, err := svc.SetSecretFile(ctx, id, "new.pem", "c")
			return err
		}),
		"SetSecretFiles": write(func(ctx context.Context, id string) error {
			_, err := svc.SetSecretFiles(ctx, id, []SecretFileView{{Name: "new.pem", Content: "c"}})
			return err
		}),
		"DeleteSecretFile": write(func(ctx context.Context, id string) error { return svc.DeleteSecretFile(ctx, id, "held.pem") }),
		"PatchEnvironment": write(func(ctx context.Context, id string) error {
			_, err := svc.PatchEnvironment(ctx, id, EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: "NEW", Value: "v"}}})
			return err
		}),
	}
}

// TestEnvironmentVerbsAskTheResolvedAppsKeyPermission: a scoped API key needs
// the permission of the App a verb reaches, a service's or a build source's,
// whatever the App is called and however the caller names it. A refusal names
// that permission and changes nothing.
func TestEnvironmentVerbsAskTheResolvedAppsKeyPermission(t *testing.T) {
	grants := coretest.KeyGrants{
		"services":      core.KeyGrantFromEntries([]string{"services_env:read_write", "deploys_run:run"}),
		"build-sources": core.KeyGrantFromEntries([]string{"build_source_env:read_write", "deploys_run:run"}),
	}
	keyCtx := func(id string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}
	idShaped, bds := ids.New(ids.BuildSource), ids.New(ids.BuildSource)
	service := func(name, displayName string) *appv1alpha1.App {
		a := managedApp(name)
		a.Spec.DisplayName = displayName
		return a
	}
	members := coretest.Members{"services": {"tea-a"}, "build-sources": {"tea-a"}}
	for name, tc := range map[string]struct {
		app             *appv1alpha1.App
		target          string
		allowed, denied string
		view, set       core.KeyAction
	}{
		"service by name":           {service("bds-api", ""), "bds-api", "services", "build-sources", core.KeyServicesEnv, core.KeyServicesEnvSet},
		"service by displayed name": {service("payments", "bds-x"), "bds-x", "services", "build-sources", core.KeyServicesEnv, core.KeyServicesEnvSet},
		"service by id-shaped name": {service("ledger", idShaped), idShaped, "services", "build-sources", core.KeyServicesEnv, core.KeyServicesEnvSet},
		"build source by id":        {gitBuildSource(bds), bds, "build-sources", "services", core.KeyBuildSourcesEnv, core.KeyBuildSourcesEnvSet},
	} {
		tc.app.Labels[core.LabelTenant] = "tea-a"
		for verb := range environmentVerbs(nil) {
			t.Run(name+"/"+verb, func(t *testing.T) {
				held := newFakeSecretStore()
				held.m[envPath(tc.app.Name)] = map[string]string{"HELD": "h"}
				held.m[filesPath(tc.app.Name)] = map[string]string{"held.pem": "h"}
				svc := newService(held, tc.app.DeepCopy())
				svc.KeyGrants, svc.Workspace = grants, members
				v := environmentVerbs(svc)[verb]
				scoped := func(key string) context.Context {
					if !core.IsBuildSource(tc.app) {
						return keyCtx(key)
					}
					ctx, err := svc.envScope(keyCtx(key), tc.target)
					if err != nil {
						t.Fatal(err)
					}
					return ctx
				}

				before := getApp(t, svc.Client, tc.app.Name)
				want := tc.view
				if v.writes {
					want = tc.set
				}
				err := v.call(scoped(tc.denied), tc.target)
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
					t.Fatalf("%s key: err = %v, want %s", tc.denied, err, core.KeyPermissionDeniedCode)
				}
				if got, _ := coded.Params["required"].([]string); !slices.Equal(got, []string{string(want)}) {
					t.Errorf("%s key: required = %v, want [%s]", tc.denied, got, want)
				}
				if env, files := held.m[envPath(tc.app.Name)], held.m[filesPath(tc.app.Name)]; held.puts != 0 ||
					!maps.Equal(env, map[string]string{"HELD": "h"}) || !maps.Equal(files, map[string]string{"held.pem": "h"}) {
					t.Errorf("a refused call left env %v and files %v after %d writes", env, files, held.puts)
				}
				if after := getApp(t, svc.Client, tc.app.Name); after.ResourceVersion != before.ResourceVersion {
					t.Errorf("a refused call changed the App: %s to %s", before.ResourceVersion, after.ResourceVersion)
				}

				if err := v.call(scoped(tc.allowed), tc.target); err != nil {
					t.Errorf("%s key: %v", tc.allowed, err)
				}
			})
		}
	}
}
