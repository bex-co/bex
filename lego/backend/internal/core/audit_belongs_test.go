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
	"testing"
)

// A log names the caller of a refused row only when they belong to the
// workspace or organization it is the log of. The row itself, with its verb,
// target and time, is there either way, and so is how the caller signed in.
func TestARefusedRowNamesOnlyWhoBelongsToItsLog(t *testing.T) {
	members := fakeWorkspace{"member": "tea-a", "key-a": "tea-a", "visitor": "tea-b", "key-b": "tea-b"}
	keys := orgKeyStore{
		keyOrg:     map[string]string{"org-key": "org-a", "org-key-b": "org-b"},
		live:       map[string]bool{"org-key": true, "org-key-b": true},
		workspaces: map[string]string{"tea-a": "org-a"},
	}
	person := func(subject string) Identity { return Identity{Subject: subject, Method: MethodSession, Human: true} }
	key := func(clientID string) Identity {
		return Identity{Subject: clientID, ClientID: clientID, Method: MethodOAuth2}
	}
	oauth := func(subject string) Identity {
		return Identity{Subject: subject, ClientID: "app", Method: MethodOAuth2, Human: true,
			CanonicalScopes: ScopeRead + " " + ScopeWrite, AcceptedAudience: "https://api.example"}
	}
	for _, tc := range []struct {
		name     string
		id       Identity
		resource string
		resolver WorkspaceResolver
		target   string
		caller   string // "" when the row names nobody
		wantTo   string // the row's target
	}{
		{"a member", person("member"), WorkspaceObject("tea-a"), members, "service:web", "member", "service:web"},
		{"the workspace's API key", key("key-a"), WorkspaceObject("tea-a"), members, "service:web", "key-a", "service:web"},
		{"a member's OAuth token", oauth("member"), WorkspaceObject("tea-a"), members, "service:web", "member", "service:web"},
		{"a member acting on themselves", person("member"), WorkspaceObject("tea-a"), members, MemberTarget("member"), "member", MemberTarget("member")},
		{"the workspace's S3 key, whose creator left", Identity{Subject: "visitor", Method: MethodS3Key, AuditSubject: "s3k-1"},
			WorkspaceObject("tea-a"), members, "bucket:b", "s3k-1", "bucket:b"},
		{"someone else", person("visitor"), WorkspaceObject("tea-a"), members, "service:web", "", "service:web"},
		{"another workspace's API key", key("key-b"), WorkspaceObject("tea-a"), members, "service:web", "", "service:web"},
		{"someone else's OAuth token", oauth("visitor"), WorkspaceObject("tea-a"), members, "service:web", "", "service:web"},
		{"someone else acting on themselves", person("visitor"), WorkspaceObject("tea-a"), members, MemberTarget("visitor"), "", ""},
		{"someone else acting on a member", person("visitor"), WorkspaceObject("tea-a"), members, MemberTarget("member"), "", MemberTarget("member")},
		{"a membership that cannot be read", person("member"), WorkspaceObject("tea-a"), brokenWorkspace{}, "service:web", "", "service:web"},
		{"no workspaces at all", person("visitor"), WorkspaceObject("tea-a"), nil, "service:web", "visitor", "service:web"},
		{"the platform's own workspace", person("visitor"), WorkspaceObject(DefaultTenant), members, "service:web", "visitor", "service:web"},
		{"an organization's Guest", person("guest"), OrganizationObject("org-a"), members, "", "guest", ""},
		{"an organization's own key", key("org-key"), OrganizationObject("org-a"), members, "", "org-key", ""},
		{"an organization's key in its workspace", key("org-key"), WorkspaceObject("tea-a"), members, "", "org-key", ""},
		{"someone outside the organization", person("visitor"), OrganizationObject("org-a"), members, "", "", ""},
		{"another organization's key", key("org-key-b"), OrganizationObject("org-a"), members, "", "", ""},
		{"another organization's key in a workspace", key("org-key-b"), WorkspaceObject("tea-a"), members, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink := &fakeAuditSink{}
			b := &Base{Authz: orgRoleChecker{"guest": OrgRoleGuest}, Audit: sink, Workspace: tc.resolver, KeyGrants: keys, OrganizationKeys: keys}
			ctx := WithIdentity(WithRequestOrigin(context.Background(), RequestOrigin{
				Transport: TransportREST, SourceIP: "198.51.100.23", UserAgent: "Mozilla/5.0",
			}), tc.id)
			if err := b.AuthorizeOnTargetAs(ctx, "apps.Suspend", RelCanManage, tc.resource, tc.target); !errors.Is(err, ErrForbidden) {
				t.Fatalf("the call answered %v, want ErrForbidden", err)
			}
			if len(sink.events) != 1 {
				t.Fatalf("%d rows, want the one refusal", len(sink.events))
			}
			ev := sink.events[0]
			if ev.Outcome != AuditDenied || ev.Verb != "apps.Suspend" || ev.Resource != tc.resource || ev.At.IsZero() || ev.CallerMethod != tc.id.Method {
				t.Errorf("row = %+v, want what was refused, when, and to what kind of caller", ev)
			}
			if ev.Caller != tc.caller || ev.Target != tc.wantTo {
				t.Errorf("caller %q and target %q, want %q and %q", ev.Caller, ev.Target, tc.caller, tc.wantTo)
			}
			named := tc.caller != ""
			if (ev.SourceIP != "") != named || (ev.UserAgent != "") != named {
				t.Errorf("address %q and agent %q on a row naming %q", ev.SourceIP, ev.UserAgent, ev.Caller)
			}
			if wantOAuth := named && tc.id.Human && tc.id.Method == MethodOAuth2; (ev.OAuthClientID != "") != wantOAuth ||
				(ev.OAuthAudience != "") != wantOAuth || (len(ev.OAuthScopes) > 0) != wantOAuth {
				t.Errorf("OAuth client %q, audience %q, scopes %v on a row naming %q", ev.OAuthClientID, ev.OAuthAudience, ev.OAuthScopes, ev.Caller)
			}
		})
	}
}
