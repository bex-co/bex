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

package main

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// noCreatorKeys is an API key store that cannot name a key's creator, standing
// in for the production store being swapped for, or wrapped in, a type that
// does not carry KeyCreator.
type noCreatorKeys struct{}

func (noCreatorKeys) Create(context.Context, string, string, core.SignIn) (apikeys.APIKey, error) {
	return apikeys.APIKey{}, nil
}
func (noCreatorKeys) List(context.Context) ([]apikeys.APIKey, error) { return nil, nil }
func (noCreatorKeys) Get(context.Context, string) (apikeys.APIKey, error) {
	return apikeys.APIKey{}, core.ErrNotFound
}
func (noCreatorKeys) Delete(context.Context, string) error            { return nil }
func (noCreatorKeys) Touch(context.Context, string, time.Time) error  { return nil }
func (noCreatorKeys) KeyOwner(context.Context, string) (string, bool) { return "", false }

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
}

// Without KeyCreators every API-key call on an enforcing workspace would be a
// 503, so a store that lost it must be reported at startup, not discovered by
// the first customer.
func TestWireTwoFactorWarnsWhenTheAPIKeyStoreCannotNameACreator(t *testing.T) {
	logged := captureLog(t)
	deps := &api.Deps{APIKeys: noCreatorKeys{}}
	base := &core.Base{}

	wireTwoFactor(deps, base, nil, prometheus.NewRegistry())

	if !strings.Contains(logged.String(), "KeyCreator") {
		t.Fatalf("startup log = %q, want a warning that the API key store has no KeyCreator", logged.String())
	}
	if base.TwoFactor == nil || deps.TwoFactorChanged == nil {
		t.Fatal("the gate is still wired: only API-key principals lose their lookup")
	}
}

func TestWireTwoFactorIsQuietForTheProductionAPIKeyStore(t *testing.T) {
	logged := captureLog(t)
	wireTwoFactor(&api.Deps{APIKeys: apikeys.NewHydraAPIKeys("http://hydra.invalid")}, &core.Base{}, nil, prometheus.NewRegistry())
	if logged.Len() != 0 {
		t.Fatalf("startup log = %q, want nothing for the production store", logged.String())
	}
	// Nor is a deployment without API keys worth a warning.
	wireTwoFactor(&api.Deps{}, &core.Base{}, nil, prometheus.NewRegistry())
	if logged.Len() != 0 {
		t.Fatalf("startup log = %q, want nothing without an API key store", logged.String())
	}
}

// w9/m481: the request-time key ceiling reads its creators through the gate's
// cached lookup. A bex-api whose Base lost it would let every key act on its
// own tuple alone.
func TestWireTwoFactorCapsAPIKeysAtTheirCreator(t *testing.T) {
	base := &core.Base{}
	gate := wireTwoFactor(&api.Deps{APIKeys: apikeys.NewHydraAPIKeys("http://hydra.invalid")}, base, nil, prometheus.NewRegistry())
	st := store.NewPGStore(nil)
	stored := &core.Base{}
	wireTwoFactor(&api.Deps{}, stored, st, prometheus.NewRegistry())
	if stored.StreamKeyCreators != core.KeyCreatorResolver(st) {
		t.Fatalf("Base.StreamKeyCreators = %v, want the store, so a person's stream never needs Hydra", stored.StreamKeyCreators)
	}
	if base.KeyCreators == nil || base.KeyCreators != core.KeyCreatorResolver(gate) {
		t.Fatalf("Base.KeyCreators = %v, want the two-factor gate's cached lookup", base.KeyCreators)
	}
}

// The ops portals' sign-in answers by the same gate as the API: without it the
// verb refuses every member with a 503.
func TestOpsRoleHandlerAsksTheTwoFactorGate(t *testing.T) {
	base := &core.Base{}
	gate := wireTwoFactor(&api.Deps{}, base, nil, prometheus.NewRegistry())
	h := opsRoleHandler(&Config{OpsWorkspace: "tea-ops", OpsRoleToken: "s3cret"}, nil, nil, gate, nil)
	if h == nil || h.TwoFactor == nil || h.TwoFactor != base.TwoFactor {
		t.Fatalf("the ops-role handler's gate = %+v, want Base.TwoFactor", h)
	}
}

// oneQueuedRole is a role queue holding one member's role, whose look at the
// whole queue says nothing is queued, as a replica's last glance may.
type oneQueuedRole struct{ workspace, subject string }

func (q *oneQueuedRole) QueuedRole(_ context.Context, workspaceID, subject string) (string, bool, error) {
	q.workspace, q.subject = workspaceID, subject
	return "billing", true, nil
}

func (*oneQueuedRole) AnyRoleQueued(context.Context) (bool, error) { return false, nil }

// The ops portals' sign-in asks the role queue as the API does, and reads the
// member's row itself, so a role queued since a glance at the queue counts.
func TestOpsRoleHandlerAsksTheRoleQueue(t *testing.T) {
	queue := &oneQueuedRole{}
	h := opsRoleHandler(&Config{OpsWorkspace: "tea-ops", OpsRoleToken: "s3cret"}, nil, queue, nil, nil)
	if h == nil || h.QueuedRole == nil {
		t.Fatalf("the ops-role handler's role queue = %+v, want the store's", h)
	}
	role, queued, err := h.QueuedRole(context.Background(), "tea-ops", "sub-1")
	if err != nil || !queued || role != "billing" {
		t.Fatalf("QueuedRole = %q, %v, %v, want the member's row: billing, queued", role, queued, err)
	}
	if queue.workspace != "tea-ops" || queue.subject != "sub-1" {
		t.Fatalf("asked the queue about %q in %q, want sub-1 in tea-ops", queue.subject, queue.workspace)
	}
}
