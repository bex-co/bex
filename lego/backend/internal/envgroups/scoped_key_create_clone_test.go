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

package envgroups

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

type failingKeyGrants struct{ err error }

func (f failingKeyGrants) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant{}, f.err
}

func missingGrantActions(t *testing.T, err error) []string {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("err = %v, want CodedError %s", err, core.KeyPermissionDeniedCode)
	}
	raw, _ := coded.Params["required"].([]string)
	out := slices.Clone(raw)
	slices.Sort(out)
	return out
}

// TestCreateAndCloneEnvGroupDirectScopedKeyGrants pins defense-in-depth inside
// envgroups.Service (w34-routine/056): direct Go calls enforce the scoped API
// key grants without emitting allowed audit rows, fail closed when KeyGrants is
// unavailable, and refuse missing actions before touching storage.
func TestCreateAndCloneEnvGroupDirectScopedKeyGrants(t *testing.T) {
	st := newFakeStore()
	svc := newService(st)
	envPubID := ids.New(ids.Environment)
	envStorageID := ids.EnvironmentStorageID(envPubID)
	svc.EnvironmentWorkspace = func(_ context.Context, envID string) (string, error) {
		if envID == envStorageID {
			return "tea-test", nil
		}
		return "", core.ErrNotFound
	}

	seedCtx := testCtx()
	src, err := svc.CreateEnvGroup(seedCtx, CreateEnvGroupRequest{
		Name:        "source",
		EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "secret", ValueSet: true}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem", ContentSet: true}},
	})
	if err != nil {
		t.Fatalf("seed source: %v", err)
	}

	grants := coretest.KeyGrants{
		"key-none":     core.KeyGrantFromEntries([]string{}),
		"key-evg-only": core.KeyGrantFromEntries([]string{"env_groups:read_write"}),
		"key-clone":    core.KeyGrantFromEntries([]string{"env_groups:read_write", "env_group_values:read_write"}),
	}
	svc.KeyGrants = grants
	sink := &viewAuditSink{}
	svc.Audit = sink

	keyCtx := func(id string) context.Context {
		return core.WithIdentity(testCtx(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}

	// Direct CreateEnvGroup without envgroups.manage refuses even an empty group.
	if _, err := svc.CreateEnvGroup(keyCtx("key-none"), CreateEnvGroupRequest{Name: "empty"}); !slices.Equal(missingGrantActions(t, err), []string{"envgroups.manage"}) {
		t.Errorf("key-none CreateEnvGroup missing = %v", err)
	}

	// Direct CreateEnvGroup with env_groups:read_write refuses composite inputs with zero allowed audit rows.
	if _, err := svc.CreateEnvGroup(keyCtx("key-evg-only"), CreateEnvGroupRequest{
		Name:          "composite",
		EnvVars:       []CreateEnvVarInput{{Key: "A", Value: "1", ValueSet: true}},
		ServiceIDs:    []string{"web"},
		EnvironmentID: envPubID,
	}); !slices.Equal(missingGrantActions(t, err), []string{"envgroups.values.set", "projects.move", "services.manage"}) {
		t.Errorf("key-evg-only composite CreateEnvGroup missing = %v", err)
	}

	// Direct CloneEnvGroup refuses env_groups:read_write-only key and names both value grants.
	if _, err := svc.CloneEnvGroup(keyCtx("key-evg-only"), src.ID, CloneEnvGroupRequest{Name: "clone-denied"}); !slices.Equal(missingGrantActions(t, err), []string{"envgroups.values.set", "envgroups.values.view"}) {
		t.Errorf("key-evg-only CloneEnvGroup missing = %v", err)
	}

	// Direct CloneEnvGroup with values grant still refuses environmentId without projects.move.
	if _, err := svc.CloneEnvGroup(keyCtx("key-clone"), src.ID, CloneEnvGroupRequest{Name: "clone-env-denied", EnvironmentID: envPubID}); !slices.Equal(missingGrantActions(t, err), []string{"projects.move"}) {
		t.Errorf("key-clone CloneEnvGroup(env) missing = %v", err)
	}

	// None of the refused calls recorded an allowed audit row.
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Errorf("refused call recorded allowed audit event: %+v", ev)
		}
	}

	// Fail closed (503 ErrAuthzUnavailable) when KeyGrants cannot be read.
	svc.KeyGrants = failingKeyGrants{err: errors.New("db down")}
	if _, err := svc.CreateEnvGroup(keyCtx("key-evg-only"), CreateEnvGroupRequest{Name: "empty-fail-closed"}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("CreateEnvGroup with failing KeyGrants = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.CloneEnvGroup(keyCtx("key-clone"), src.ID, CloneEnvGroupRequest{Name: "clone-fail-closed"}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("CloneEnvGroup with failing KeyGrants = %v, want ErrAuthzUnavailable", err)
	}
}
