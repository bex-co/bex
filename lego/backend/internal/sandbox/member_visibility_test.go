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

package sandbox

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// startEventsLifecycleStore extends spyLifecycleStore with the oldest-first
// SandboxStartEvents query that Service.withDetails reads.
type startEventsLifecycleStore struct {
	*spyLifecycleStore
}

func (s *startEventsLifecycleStore) SandboxStartEvents(_ context.Context, workspaceID string, sandboxIDs []string) ([]store.SandboxLifecycleEvent, error) {
	var out []store.SandboxLifecycleEvent
	for _, e := range s.list() {
		if e.WorkspaceID != workspaceID || !slices.Contains(sandboxIDs, e.SandboxID) {
			continue
		}
		if (e.LifecycleType == LifecycleCreated || e.LifecycleType == LifecycleReady) && !e.Resumed {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b store.SandboxLifecycleEvent) int {
		if d := a.At.Compare(b.At); d != 0 {
			return d
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

type countingSandboxEmails struct {
	emails map[string]string
	calls  int
}

func (c *countingSandboxEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	c.calls++
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := c.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

// TestSandboxMemberVisibility verifies that Sandbox.source (via withDetails on
// GetDetailed / Query.sandbox and ListGroupSandboxes / Query.sandboxesForGroup)
// and SandboxLifecycleEvent attribution (via resolveLifecyclePeople on
// ListEvents / Query.sandboxEvents) withhold workspace member emails with zero
// LookupEmails calls for scoped keys lacking core.KeyWorkspaceMembers and on
// KeyGrantResolver failures, while keeping non-email metadata intact and
// leaving workspaces:read keys, All keys, and human sessions unchanged
// (w36/010, w34-routine/453).
func TestSandboxMemberVisibility(t *testing.T) {
	const (
		groupID   = "sbg-00000000000000000010"
		sandboxID = "os-1"
		email     = "ada@example.com"
	)

	cases := []struct {
		name       string
		ctx        context.Context
		grants     core.KeyGrantResolver
		wantEmails bool
	}{
		{
			name: "narrow scoped key without workspaces:read",
			ctx:  keyGraphQLCtx("key-1"),
			grants: staticKeyGrants{grants: map[string]core.KeyGrant{
				"key-1": core.KeyGrantFromEntries([]string{"sandboxes:read"}),
			}},
			wantEmails: false,
		},
		{
			name: "scoped key with workspaces:read",
			ctx:  keyGraphQLCtx("key-1"),
			grants: staticKeyGrants{grants: map[string]core.KeyGrant{
				"key-1": core.KeyGrantFromEntries([]string{"sandboxes:read", "workspaces:read"}),
			}},
			wantEmails: true,
		},
		{
			name: "All API key",
			ctx:  keyGraphQLCtx("key-1"),
			grants: staticKeyGrants{grants: map[string]core.KeyGrant{
				"key-1": core.AllKeyGrant(),
			}},
			wantEmails: true,
		},
		{
			name: "human session",
			ctx:  dashboardCtx("id-a", email),
			grants: staticKeyGrants{grants: map[string]core.KeyGrant{
				"key-1": core.KeyGrantFromEntries([]string{"sandboxes:read"}),
			}},
			wantEmails: true,
		},
		{
			name:       "failing KeyGrantResolver fails closed",
			ctx:        keyGraphQLCtx("key-1"),
			grants:     staticKeyGrants{err: errors.New("grant store down")},
			wantEmails: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newIdleFixture(t)
			createdAt := f.now.Add(-10 * time.Minute)
			readyAt := createdAt.Add(5 * time.Second)
			f.svc.Workspace = fakeWorkspace{"id-a": "tea-a", "key-1": "tea-a"}
			f.svc.KeyCreators = coretest.KeyCreators{"key-1": "id-a"}
			f.svc.KeyGrants = tc.grants
			f.svc.UserIDs = fakeUserIDs{"id-a": "own-00000000000000000001"}
			emails := &countingSandboxEmails{emails: map[string]string{"id-a": email}}
			f.svc.Emails = emails

			lifecycle := &startEventsLifecycleStore{spyLifecycleStore: &spyLifecycleStore{}}
			f.svc.Lifecycle = lifecycle
			group := store.SandboxGroup{ID: groupID, WorkspaceID: "tea-a", Name: "default", IsDefault: true}
			f.svc.Groups = &fakeGroupStore{
				defaultGroup: group,
				groups:       map[string]store.SandboxGroup{groupID: group},
				members:      map[string]store.SandboxGroupMember{sandboxID: {GroupID: groupID}},
			}

			f.os.add(sandboxID, "Running", createdAt, "900", map[string]string{
				metadataSandboxGroup: groupID,
			})
			if err := lifecycle.RecordSandboxLifecycleEvent(context.Background(), store.SandboxLifecycleEvent{
				ID:            "evt-created",
				WorkspaceID:   "tea-a",
				SandboxID:     sandboxID,
				LifecycleType: LifecycleCreated,
				Trigger:       TriggerManual,
				Source:        SourceDashboard,
				UserEmail:     email,
				ActorSubject:  "id-a",
				At:            createdAt,
			}); err != nil {
				t.Fatal(err)
			}
			if err := lifecycle.RecordSandboxLifecycleEvent(context.Background(), store.SandboxLifecycleEvent{
				ID:            "evt-ready",
				WorkspaceID:   "tea-a",
				SandboxID:     sandboxID,
				LifecycleType: LifecycleReady,
				Trigger:       TriggerManual,
				Source:        SourceDashboard,
				At:            readyAt,
			}); err != nil {
				t.Fatal(err)
			}
			// An API key's suspend: its source names a surface, not a person,
			// so it is never withheld with the key and its creator.
			if err := lifecycle.RecordSandboxLifecycleEvent(context.Background(), store.SandboxLifecycleEvent{
				ID:            "evt-suspending",
				WorkspaceID:   "tea-a",
				SandboxID:     sandboxID,
				LifecycleType: LifecycleSuspending,
				Trigger:       TriggerManual,
				Source:        SourceAPI,
				ActorSubject:  "id-a",
				APIKeyID:      "key-1",
				At:            readyAt.Add(time.Minute),
			}); err != nil {
				t.Fatal(err)
			}

			// 1. Service.GetDetailed
			got, err := f.svc.GetDetailed(tc.ctx, sandboxID, false)
			if err != nil {
				t.Fatalf("GetDetailed: %v", err)
			}
			if got.details.trigger != SourceDashboard || got.details.startedAt == nil || !got.details.startedAt.Equal(readyAt) {
				t.Errorf("GetDetailed non-email metadata = trigger:%q startedAt:%v, want %q / %v", got.details.trigger, got.details.startedAt, SourceDashboard, readyAt)
			}
			wantCreatedBy := ""
			if tc.wantEmails {
				wantCreatedBy = email
			}
			if got.details.createdBy != wantCreatedBy {
				t.Errorf("GetDetailed details.createdBy = %q, want %q", got.details.createdBy, wantCreatedBy)
			}

			// 2. Service.ListGroupSandboxes
			page, err := f.svc.ListGroupSandboxes(tc.ctx, GroupSandboxQuery{GroupID: groupID})
			if err != nil {
				t.Fatalf("ListGroupSandboxes: %v", err)
			}
			if len(page.Sandboxes) != 1 {
				t.Fatalf("ListGroupSandboxes len = %d, want 1", len(page.Sandboxes))
			}
			listed := page.Sandboxes[0]
			if listed.details.trigger != SourceDashboard || listed.details.startedAt == nil || !listed.details.startedAt.Equal(readyAt) {
				t.Errorf("ListGroupSandboxes non-email metadata = trigger:%q startedAt:%v, want %q / %v", listed.details.trigger, listed.details.startedAt, SourceDashboard, readyAt)
			}
			if listed.details.createdBy != wantCreatedBy {
				t.Errorf("ListGroupSandboxes details.createdBy = %q, want %q", listed.details.createdBy, wantCreatedBy)
			}

			// 3. GraphQL Query.sandbox, Query.sandboxesForGroup, and Query.sandboxEvents
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
				Types: f.svc.GraphQLTypes(),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{
				Schema:  schema,
				Context: tc.ctx,
				RequestString: `query($id: String!, $g: String!) {
					sandbox(id: $id) { id trigger startedAt source { ... on SandboxEmailSource { email } } }
					sandboxesForGroup(input: { sandboxGroupId: $g }) {
						sandboxes { id trigger startedAt source { ... on SandboxEmailSource { email } } }
					}
					sandboxEvents(sandboxId: $id) {
						events {
							... on SandboxLifecycleEvent {
								lifecycleType trigger source userEmail apiKeyId user { id email }
							}
						}
					}
				}`,
				VariableValues: map[string]any{"id": sandboxID, "g": groupID},
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			data := res.Data.(map[string]any)

			checkSource := func(label string, box map[string]any) {
				if box["trigger"] != SourceDashboard || box["startedAt"] == nil {
					t.Errorf("%s non-email fields = trigger:%v startedAt:%v, want %q and non-nil", label, box["trigger"], box["startedAt"], SourceDashboard)
				}
				if tc.wantEmails {
					src, _ := box["source"].(map[string]any)
					if src == nil || src["email"] != email {
						t.Errorf("%s source = %v, want email %q", label, box["source"], email)
					}
				} else if box["source"] != nil {
					t.Errorf("%s leaked source = %v, want nil", label, box["source"])
				}
			}
			checkSource("Query.sandbox", data["sandbox"].(map[string]any))
			groupRows := data["sandboxesForGroup"].(map[string]any)["sandboxes"].([]any)
			if len(groupRows) != 1 {
				t.Fatalf("Query.sandboxesForGroup len = %d, want 1", len(groupRows))
			}
			checkSource("Query.sandboxesForGroup", groupRows[0].(map[string]any))

			evRows := data["sandboxEvents"].(map[string]any)["events"].([]any)
			foundCreated, foundSuspend := false, false
			for _, raw := range evRows {
				ev := raw.(map[string]any)
				if ev["lifecycleType"] == LifecycleSuspending {
					foundSuspend = true
					user, _ := ev["user"].(map[string]any)
					if ev["trigger"] != TriggerManual || ev["source"] != SourceAPI {
						t.Errorf("Query.sandboxEvents SUSPENDING trigger/source = %v/%v, want %s/%s", ev["trigger"], ev["source"], TriggerManual, SourceAPI)
					}
					if tc.wantEmails && (ev["apiKeyId"] != "key-1" || user == nil || user["email"] != email) {
						t.Errorf("Query.sandboxEvents SUSPENDING = %v, want the key and its creator", ev)
					}
					if !tc.wantEmails && (ev["apiKeyId"] != nil || ev["user"] != nil) {
						t.Errorf("Query.sandboxEvents SUSPENDING leaked attribution: %v", ev)
					}
				}
				if ev["lifecycleType"] != LifecycleCreated {
					continue
				}
				foundCreated = true
				if ev["trigger"] != TriggerManual || ev["source"] != SourceDashboard {
					t.Errorf("Query.sandboxEvents CREATED trigger/source = %v/%v, want %s/%s", ev["trigger"], ev["source"], TriggerManual, SourceDashboard)
				}
				if tc.wantEmails {
					user, _ := ev["user"].(map[string]any)
					if ev["userEmail"] != email || user == nil || user["email"] != email {
						t.Errorf("Query.sandboxEvents CREATED = %v, want userEmail and user.email %q", ev, email)
					}
				} else {
					if ev["userEmail"] != nil || ev["user"] != nil || ev["apiKeyId"] != nil {
						t.Errorf("Query.sandboxEvents CREATED leaked attribution: %v", ev)
					}
				}
			}
			if !foundCreated || !foundSuspend {
				t.Fatalf("Query.sandboxEvents missing CREATED or SUSPENDING event: %v", evRows)
			}
			if tc.wantEmails {
				if emails.calls == 0 {
					t.Errorf("LookupEmails calls = 0, want > 0 when member emails are permitted")
				}
			} else if emails.calls != 0 {
				t.Errorf("LookupEmails calls = %d, want 0 when member emails are withheld", emails.calls)
			}
		})
	}
}
