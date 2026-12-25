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

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Setting a Datadog key takes the export class (ADR012 §7) on create, update,
// its dry run and recovery, and only that branch does: a connected app still
// creates, edits and recovers databases, a recovery still copies its source's
// key, and the app may remove one.
func TestSettingADatadogKeyTakesTheExportClass(t *testing.T) {
	svc, cl := newServicePostgresResources()
	svc.KeyCreators = coretest.KeyCreators{"key-a": "admin", "key-old": ""}
	svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	seedDatabaseSpec(t, cl, "src-db", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "16"}, true)
	seedBarmanRecoveryWindow(t, cl, "src-db", "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z")

	oauth := func(client string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "admin", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
		})
	}
	name := 0
	verbs := map[string]func(context.Context, *string) error{
		"create": func(ctx context.Context, key *string) error {
			name++
			_, err := svc.CreatePostgres(ctx, CreatePostgresRequest{Name: "db-" + string(rune('a'+name)), Plan: "basic-256mb", DatadogAPIKey: key})
			return err
		},
		"update": func(ctx context.Context, key *string) error {
			autoscale := true
			_, err := svc.UpdatePostgres(ctx, "src-db", PostgresPatch{EnableDiskAutoscaling: &autoscale, DatadogAPIKey: key})
			return err
		},
		"update dry run": func(ctx context.Context, key *string) error {
			_, err := svc.UpdatePostgresDryRun(ctx, "src-db", PostgresPatch{DatadogAPIKey: key})
			return err
		},
		"recover": func(ctx context.Context, key *string) error {
			name++
			_, err := svc.Recover(ctx, "src-db", RecoverRequest{Name: "copy-" + string(rune('a'+name)), TargetTime: new("2026-07-09T10:00:00Z"), DatadogAPIKey: key})
			return err
		},
	}
	key, empty := datadogKey, ""
	for verb, call := range verbs {
		for who, ctx := range map[string]context.Context{"connected app": oauth("claude"), "key with no creator": keyCallerCtx("key-old")} {
			if err := call(ctx, &key); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("%s with a key as a %s = %v, want ErrForbidden", verb, who, err)
			}
			if err := call(ctx, nil); err != nil {
				t.Errorf("%s without a key as a %s = %v", verb, who, err)
			}
		}
		for who, ctx := range map[string]context.Context{"session": ctxAs("admin"), "bex CLI": oauth("bex-cli"), "attributed key": keyCallerCtx("key-a")} {
			if err := call(ctx, &key); err != nil {
				t.Errorf("%s with a key as a %s = %v", verb, who, err)
			}
		}
	}

	// The source is monitored now: a recovery that sends no key copies it.
	v, err := svc.Recover(oauth("claude"), "src-db", RecoverRequest{Name: "copied", TargetTime: new("2026-07-09T10:00:00Z")})
	if err != nil {
		t.Fatalf("a connected app's recovery = %v", err)
	}
	if secrets := datadogKeySecrets(t, cl, v.ID); len(secrets) != 1 {
		t.Fatalf("the copy's key Secrets = %d, want the source's key", len(secrets))
	}
	if _, err := svc.UpdatePostgres(oauth("claude"), "src-db", PostgresPatch{DatadogAPIKey: &empty}); err != nil {
		t.Fatalf("a connected app removing the key = %v", err)
	}
	if d := getDatabase(t, cl, "src-db"); d.Spec.Datadog != nil {
		t.Fatalf("monitoring after removal = %+v", d.Spec.Datadog)
	}
}
