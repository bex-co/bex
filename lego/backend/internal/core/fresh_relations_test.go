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

package core

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// revokedChecker is a member removed a moment ago, seen from a replica that
// still caches their positive: Check (the cached path) allows, CheckFresh (the
// source of truth) refuses. It counts which path each decision took.
type revokedChecker struct {
	mu            sync.Mutex
	cached, fresh int
}

func (c *revokedChecker) Check(context.Context, string, string, string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cached++
	return true, nil
}

func (c *revokedChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fresh++
	return false, nil
}

func (c *revokedChecker) counts() (cached, fresh int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cached, c.fresh
}

// gateEntryPoints are the gates a verb opens with, each set up so the caller's
// cached positive is all that would let it through.
func gateEntryPoints() map[string]func(b *Base, relation string) error {
	return map[string]func(b *Base, relation string) error{
		"Authorize": func(b *Base, relation string) error {
			return b.Authorize(aliceCtx(), relation)
		},
		"AuthorizeApp": func(b *Base, relation string) error {
			_, err := b.AuthorizeApp(aliceCtx(), relation, "web")
			return err
		},
		"AuthorizeWorkspace": func(b *Base, relation string) error {
			_, err := b.AuthorizeWorkspace(aliceCtx(), relation, "tea-a")
			return err
		},
		"AuthorizeOnScoped": func(b *Base, relation string) error {
			return b.AuthorizeOnScoped(WithWorkspace(aliceCtx(), "tea-a"), relation, AgentSessionObjectPrefix+"ags-1",
				func(context.Context) (string, error) { return "tea-a", nil }, nil)
		},
		// The named workspace is checked before a foreign owner is told apart.
		"AuthorizeOnScoped/foreign": func(b *Base, relation string) error {
			return b.AuthorizeOnScoped(WithWorkspace(aliceCtx(), "tea-a"), relation, AgentSessionObjectPrefix+"ags-1",
				func(context.Context) (string, error) { return "tea-b", nil }, nil)
		},
		// A resource in another of the caller's workspaces (GetApp, envgroups).
		"AuthorizeLabeled/cross-workspace": func(b *Base, relation string) error {
			return b.AuthorizeLabeled(aliceCtx(), relation, map[string]string{LabelTenant: "tea-b"})
		},
	}
}

func revokedBase(chk *revokedChecker, sink *fakeAuditSink) *Base {
	return &Base{
		Client: fakeAppClient(sampleApp("web", "tea-a")), Namespace: "default",
		Workspace: aliceResolver(), Authz: chk, Audit: sink,
	}
}

// w22/m1213: a demoted member loses secret values and billing reads at once.
// Every gate decides can_view_sensitive and can_view_billing uncached, as it
// does every write relation, so a positive another replica cached before the
// revoke lets nothing through.
func TestFreshReadRelationsRefuseACachedAllow(t *testing.T) {
	for _, relation := range []string{RelCanViewSensitive, RelCanViewBilling} {
		for name, gate := range gateEntryPoints() {
			chk := &revokedChecker{}
			sink := &fakeAuditSink{}
			if err := gate(revokedBase(chk, sink), relation); !errors.Is(err, ErrForbidden) {
				t.Errorf("%s(%s) on a revoked member = %v, want ErrForbidden", name, relation, err)
			}
			if _, fresh := chk.counts(); fresh == 0 {
				t.Errorf("%s(%s) never asked the source of truth", name, relation)
			}
		}
	}
}

// The other reads keep the positive cache: a list or a log tail stays one
// cached decision, and rides the same ≤PositiveTTL window it always did.
func TestCachedReadRelationsKeepTheCache(t *testing.T) {
	for _, relation := range []string{RelCanView, RelCanViewLogs, RelCanViewActivity} {
		for name, gate := range gateEntryPoints() {
			chk := &revokedChecker{}
			err := gate(revokedBase(chk, &fakeAuditSink{}), relation)
			if name == "AuthorizeOnScoped/foreign" && errors.Is(err, ErrNotInNamedWorkspace) {
				err = nil // past the gate: the foreign owner is told apart only now
			}
			if err != nil {
				t.Errorf("%s(%s) with a cached positive = %v, want allowed", name, relation, err)
			}
			if cached, fresh := chk.counts(); fresh != 0 || cached == 0 {
				t.Errorf("%s(%s) made %d cached and %d fresh checks, want cached only", name, relation, cached, fresh)
			}
		}
	}
}

// Deciding fresh changes no audit: an allowed sensitive or billing read still
// writes no row (only a write relation's allowed check does), and a refused
// one writes its one denial, exactly as before.
func TestFreshReadRelationsAuditAsReads(t *testing.T) {
	for _, relation := range []string{RelCanViewSensitive, RelCanViewBilling} {
		allowed := &fakeAuditSink{}
		b := &Base{Workspace: aliceResolver(), Authz: staleFreshChecker{cached: true, fresh: true}, Audit: allowed}
		if err := b.Authorize(aliceCtx(), relation); err != nil {
			t.Fatalf("Authorize(%s) allowed: %v", relation, err)
		}
		if allowed.len() != 0 {
			t.Errorf("an allowed %s read recorded %+v, want nothing", relation, allowed.events)
		}

		denied := &fakeAuditSink{}
		b = &Base{Workspace: aliceResolver(), Authz: &revokedChecker{}, Audit: denied}
		if err := b.Authorize(aliceCtx(), relation); !errors.Is(err, ErrForbidden) {
			t.Fatalf("Authorize(%s) revoked = %v, want ErrForbidden", relation, err)
		}
		if denied.len() != 1 || denied.events[0].Outcome != AuditDenied {
			t.Errorf("a refused %s read recorded %+v, want one denial", relation, denied.events)
		}
	}
}

// A probe that only draws the UI (which buttons a member sees) is no gate: it
// stays one cached decision, so a page of resources costs no uncached checks.
func TestCanDecisionOnStaysCached(t *testing.T) {
	for _, relation := range []string{RelCanViewSensitive, RelCanViewBilling, RelCanManage} {
		chk := &revokedChecker{}
		b := &Base{Workspace: aliceResolver(), Authz: chk}
		if d := b.CanDecisionOn(aliceCtx(), relation, WorkspaceObject("tea-a")); !d.Allowed() {
			t.Errorf("CanDecisionOn(%s) with a cached positive = %+v, want allowed", relation, d)
		}
		if cached, fresh := chk.counts(); cached != 1 || fresh != 0 {
			t.Errorf("CanDecisionOn(%s) made %d cached and %d fresh checks, want one cached", relation, cached, fresh)
		}
	}
}

// The set is the write relations plus exactly the two reads; the other reads
// stay cached, and none of the reads became a write (which would audit every
// allowed read).
func TestFreshRelationsAreTheWritesAndTwoReads(t *testing.T) {
	for relation := range writeRelations {
		if !freshRelations[relation] {
			t.Errorf("write relation %s is not decided fresh", relation)
		}
	}
	for relation := range readRelations {
		want := relation == RelCanViewSensitive || relation == RelCanViewBilling
		if freshRelations[relation] != want {
			t.Errorf("freshRelations[%s] = %v, want %v", relation, freshRelations[relation], want)
		}
		if writeRelations[relation] {
			t.Errorf("read relation %s is in writeRelations", relation)
		}
	}
	if len(freshRelations) != len(writeRelations)+2 {
		t.Errorf("freshRelations has %d entries, want the %d write relations and two reads", len(freshRelations), len(writeRelations))
	}
}
