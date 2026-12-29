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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The environment a create names answers before its contents — Render's
// live order, pinned by the api package's render-create test — and the
// contents answer before the per-workspace group quota: an invalid variable
// or secret file over quota gets the 400 naming its field, not the gate's
// refusal. A valid create over quota still meets ENV_GROUP_LIMIT.

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

func atQuotaService(t *testing.T) *Service {
	t.Helper()
	svc := newService(newFakeStore(), sampleApp("web"))
	svc.MaxEnvGroups = 1
	if _, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "full"}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestCreateEnvGroupInvalidContentsMeetNoQuota(t *testing.T) {
	for name, tc := range map[string]struct {
		req  CreateEnvGroupRequest
		want string
	}{
		"invalid env key": {
			req:  CreateEnvGroupRequest{Name: "bad-env", EnvVars: []CreateEnvVarInput{{Key: "BAD KEY", Value: "x", ValueSet: true}}},
			want: "ENVIRONMENT_VARIABLE_INVALID",
		},
		"invalid secret file name": {
			req:  CreateEnvGroupRequest{Name: "bad-file", SecretFiles: []SecretFileView{{Name: "../escape", Content: "x", ContentSet: true}}},
			want: "SECRET_FILE_INVALID",
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc := atQuotaService(t)
			_, err := svc.CreateEnvGroup(testCtx(), tc.req)
			if codeOf(err) != tc.want {
				t.Fatalf("over-quota invalid create = %v, want %s (its own field refusal, before the quota)", err, tc.want)
			}
		})
	}

	t.Run("valid over quota still meets the quota", func(t *testing.T) {
		svc := atQuotaService(t)
		_, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "over", EnvVars: []CreateEnvVarInput{{Key: "KEY", Value: "x", ValueSet: true}}})
		if codeOf(err) != "ENV_GROUP_LIMIT" {
			t.Fatalf("valid over-quota create = %v, want ENV_GROUP_LIMIT", err)
		}
	})
}

func TestCreateEnvGroupForeignEnvironmentAnswersBeforeInvalidContents(t *testing.T) {
	svc := newService(newFakeStore(), sampleApp("web"))
	calls := 0
	svc.EnvironmentWorkspace = func(context.Context, string) (string, error) {
		calls++
		return "another-workspace", nil
	}
	_, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
		Name:          "bad-env",
		EnvironmentID: "env-prod",
		EnvVars:       []CreateEnvVarInput{{Key: "BAD KEY", Value: "x", ValueSet: true}},
	})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("invalid create naming a foreign environment = %v, want the environment refusal (ErrForbidden) before the contents", err)
	}
	if calls != 1 {
		t.Fatalf("environment resolver consulted %d times, want 1: the environment answers first", calls)
	}
}

// The Blueprint apply's create branch is the same create: an invalid literal
// answers before the quota a new group would meet.
func TestApplyEnvGroupInvalidLiteralMeetsNoQuota(t *testing.T) {
	svc := atQuotaService(t)
	_, err := svc.ApplyEnvGroup(testCtx(), "bp-new", map[string]string{"BAD KEY": "x"}, nil, nil)
	if codeOf(err) != "ENVIRONMENT_VARIABLE_INVALID" {
		t.Fatalf("over-quota blueprint group with an invalid literal = %v, want ENVIRONMENT_VARIABLE_INVALID", err)
	}
}
