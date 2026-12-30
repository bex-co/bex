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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A scoped API key holds a service shell only when its grant covers the
// shell's whole action pair (services.jobs and services.env.view, w33/m974):
// the gateway holds every connection to each named action, and native SSH
// admits a key's owner only under the same pair. The mint must refuse a key
// the connection would refuse, before anything is written: no ticket (or
// started cron instance) that can never open. The serverActions shell preview
// row requires the same pair (w38/m1051).

func shellKeyCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
}

func shellKeyGrants(entries ...string) keyGrantsFunc {
	grant := core.KeyGrantFromEntries(entries)
	return keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) { return grant, nil })
}

func TestShellMintRefusesAKeyWithoutEnvView(t *testing.T) {
	key := shellKeyCtx()
	jobsOnly := shellKeyGrants("services:read_write")
	if got := core.KeyGrantFromEntries([]string{"services:read_write"}).Allows(core.KeyServicesJobs, core.KeyServicesEnv); got {
		t.Fatal("test setup: services:read_write covers services.env.view, pick a narrower grant")
	}

	t.Run("service", func(t *testing.T) {
		svc := shellService()
		svc.KeyGrants = jobsOnly
		if _, err := svc.CreateShellSession(key, sshServiceID, "", nil); !isKeyPermissionDenied(err) {
			t.Fatalf("CreateShellSession = %v, want api_key_permission_denied", err)
		}
	})

	t.Run("cron starts nothing", func(t *testing.T) {
		started := 0
		svc := cronShellService(cronShellApp(), &started)
		svc.KeyGrants = jobsOnly
		if _, err := svc.CreateShellSession(key, sshServiceID, "", nil); !isKeyPermissionDenied(err) {
			t.Fatalf("CreateShellSession = %v, want api_key_permission_denied", err)
		}
		if started != 0 {
			t.Fatalf("started %d temporary instances for a refused key", started)
		}
	})

	t.Run("pair covered", func(t *testing.T) {
		svc := shellService()
		svc.KeyGrants = shellKeyGrants("services:read_write", "services_env:read")
		if _, err := svc.CreateShellSession(key, sshServiceID, "", nil); err != nil {
			t.Fatalf("a key covering the pair = %v, want a ticket", err)
		}
	})

	t.Run("ActionShell projection requires services.env.view", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			app  func() *appv1alpha1.App
		}{
			{"web service", sshApp},
			{"cron job", cronShellApp},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a := tc.app()
				svc, _ := newService(&recordingStore{}, a)
				shellCallers(svc.Base)
				svc.Workspace = fakeWorkspace{"key-1": a.Labels[core.LabelTenant]}
				svc.KeyGrants = jobsOnly

				acts, err := svc.ActionCapabilities(key, sshServiceID)
				if err != nil {
					t.Fatalf("ActionCapabilities (jobsOnly): %v", err)
				}
				got := actionByID(t, acts, core.ActionShell)
				if got.Outcome != core.DecisionDenied || got.Reason != core.ReasonInsufficientPermission || got.Precondition != "" {
					t.Fatalf("ActionShell without env view = %+v, want denied/insufficient_permission", got)
				}

				svc.KeyGrants = shellKeyGrants("services:read_write", "services_env:read")
				acts, err = svc.ActionCapabilities(key, sshServiceID)
				if err != nil {
					t.Fatalf("ActionCapabilities (pair): %v", err)
				}
				got = actionByID(t, acts, core.ActionShell)
				if got.Outcome != core.DecisionAllowed || got.Precondition != "" {
					t.Fatalf("ActionShell with pair = %+v, want allowed/ready", got)
				}
			})
		}
	})
}

func isKeyPermissionDenied(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode
}
