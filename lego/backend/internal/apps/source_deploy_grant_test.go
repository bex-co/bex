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
)

type fixedKeyGrant core.KeyGrant

func (g fixedKeyGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

// TestTriggerSourceDeployRequiresDeploysRun pins the defense-in-depth grant
// check inside apps.Service.triggerSourceDeploy (w34-routine/079).
func TestTriggerSourceDeployRequiresDeploysRun(t *testing.T) {
	st := &recordingStore{}
	svc, _ := newService(st, managedRepoApp("web"))
	var called int
	svc.TriggerSourceDeploy = func(context.Context, string) (string, bool, error) {
		called++
		return "dep-1", false, nil
	}

	apiKey := core.Identity{Subject: "key-svc-only", ClientID: "key-svc-only", Method: core.MethodOAuth2}
	ctx := core.WithIdentity(context.Background(), apiKey)

	svc.KeyGrants = fixedKeyGrant(core.KeyGrantFromEntries([]string{"services:read_write"}))
	_, err := svc.triggerSourceDeploy(ctx, "web", AppView{ID: "srv-web"})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("triggerSourceDeploy without deploys.run = %v, want %s", err, core.KeyPermissionDeniedCode)
	}
	if called != 0 {
		t.Fatalf("TriggerSourceDeploy called %d times despite missing deploys.run", called)
	}

	svc.KeyGrants = fixedKeyGrant(core.KeyGrantFromEntries([]string{"services:read_write", "deploys_run:run"}))
	got, err := svc.triggerSourceDeploy(ctx, "web", AppView{ID: "srv-web"})
	if err != nil {
		t.Fatalf("triggerSourceDeploy with deploys.run failed: %v", err)
	}
	if called != 1 || got.LatestDeployID != "dep-1" {
		t.Fatalf("triggerSourceDeploy with deploys.run = (%d, %q), want (1, dep-1)", called, got.LatestDeployID)
	}
}
