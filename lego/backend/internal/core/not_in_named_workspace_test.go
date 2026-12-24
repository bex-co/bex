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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// w5/086: a resource in another workspace answers exactly like a missing one,
// yet a caller that skips genuinely missing rows can still tell it apart.
func TestNotInNamedWorkspaceIsANotFoundThatCanBeToldApart(t *testing.T) {
	if !errors.Is(ErrNotInNamedWorkspace, ErrNotFound) || ErrNotInNamedWorkspace.Error() != ErrNotFound.Error() {
		t.Fatalf("ErrNotInNamedWorkspace = %v, want a not-found with the same text", ErrNotInNamedWorkspace)
	}
	if errors.Is(ErrNotFound, ErrNotInNamedWorkspace) || errors.Is(NotFound("project"), ErrNotInNamedWorkspace) {
		t.Fatal("a plain not-found must not read as another workspace's resource")
	}
	var coded *CodedError
	if !errors.As(ErrNotInNamedWorkspace, &coded) || coded.Code != NotFoundCode {
		t.Fatalf("code = %+v, want %s", coded, NotFoundCode)
	}

	featureErr := NewNotInNamedWorkspaceError("AGENT_SESSION_NOT_FOUND", "agent session not found", map[string]any{"id": "ags-1"})
	if !errors.Is(featureErr, ErrNotInNamedWorkspace) || !errors.Is(featureErr, ErrNotFound) {
		t.Fatalf("featureErr = %v, want both ErrNotInNamedWorkspace and ErrNotFound", featureErr)
	}
	if !errors.As(featureErr, &coded) || coded.Code != "AGENT_SESSION_NOT_FOUND" || coded.Params["id"] != "ags-1" {
		t.Fatalf("featureErr coded = %+v, want AGENT_SESSION_NOT_FOUND with id=ags-1", coded)
	}
}

type scopedMembership struct {
	members map[string]map[string]bool
	def     map[string]string
}

func (m scopedMembership) Tenant(_ context.Context, id Identity) (string, bool) {
	ws := m.def[id.Subject]
	return ws, ws != ""
}

func (m scopedMembership) IsMember(_ context.Context, id Identity, ws string) (bool, error) {
	return m.members[id.Subject][ws], nil
}

type scopedObjectChecker struct {
	allow map[string]bool
	calls []string
}

func (c *scopedObjectChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	c.calls = append(c.calls, object)
	return c.allow[object], nil
}

func TestAuthorizeOnScoped(t *testing.T) {
	ws := scopedMembership{
		members: map[string]map[string]bool{
			"dual":     {"tea-a": true, "tea-b": true},
			"viewer-a": {"tea-a": true, "tea-b": true},
			"only-b":   {"tea-b": true},
		},
		def: map[string]string{"dual": "tea-a", "viewer-a": "tea-a", "only-b": "tea-b"},
	}
	sessionObj := AgentSessionObjectPrefix + "ags-in-b"
	notFoundInNamed := NewNotInNamedWorkspaceError("AGENT_SESSION_NOT_FOUND", "agent session not found", map[string]any{"id": "ags-in-b"})

	t.Run("dual member naming tea-a for tea-b object gets not-in-named-workspace audited as denial", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{WorkspaceObject("tea-a"): true, sessionObj: true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithWorkspace(WithIdentity(context.Background(), Identity{Subject: "dual", Method: MethodSession}), "tea-a")

		err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Delete", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { return "tea-b", nil }, notFoundInNamed)
		if !errors.Is(err, ErrNotInNamedWorkspace) || !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotInNamedWorkspace", err)
		}
		if len(sink.events) != 1 || sink.events[0].Outcome != AuditDenied || sink.events[0].Resource != WorkspaceObject("tea-a") {
			t.Fatalf("audit events = %+v, want 1 denied event on workspace:tea-a", sink.events)
		}
	})

	t.Run("non-member naming tea-a gets forbidden without calling owner", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{sessionObj: true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithWorkspace(WithIdentity(context.Background(), Identity{Subject: "only-b", Method: MethodSession}), "tea-a")
		ownerCalled := false

		err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Get", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { ownerCalled = true; return "tea-b", nil }, notFoundInNamed)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
		if ownerCalled {
			t.Fatal("owner lookup ran for a non-member of the named workspace")
		}
		if len(sink.events) != 1 || sink.events[0].Outcome != AuditDenied || sink.events[0].Resource != WorkspaceObject("tea-a") {
			t.Fatalf("audit events = %+v, want 1 denied event on workspace:tea-a", sink.events)
		}
	})

	t.Run("member lacking relation in named workspace gets forbidden for both foreign and missing ids", func(t *testing.T) {
		for _, actual := range []string{"tea-b", ""} {
			sink := &fakeAuditSink{}
			chk := &scopedObjectChecker{allow: map[string]bool{sessionObj: true}} // denied on workspace:tea-a
			b := &Base{Authz: chk, Workspace: ws, Audit: sink}
			ctx := WithWorkspace(WithIdentity(context.Background(), Identity{Subject: "viewer-a", Method: MethodSession}), "tea-a")

			err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Get", RelCanOperate, sessionObj,
				func(context.Context) (string, error) { return actual, nil }, notFoundInNamed)
			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("actual=%q: err = %v, want ErrForbidden", actual, err)
			}
		}
	})

	t.Run("matching named workspace runs one object check and emits one allowed row", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{sessionObj: true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithWorkspace(WithIdentity(context.Background(), Identity{Subject: "dual", Method: MethodSession}), "tea-b")

		if err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Delete", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { return "tea-b", nil }, notFoundInNamed); err != nil {
			t.Fatalf("matching named workspace err = %v", err)
		}
		if len(chk.calls) != 1 || chk.calls[0] != sessionObj {
			t.Fatalf("FGA calls = %v, want [%s]", chk.calls, sessionObj)
		}
		if len(sink.events) != 1 || sink.events[0].Outcome != AuditAllowed || sink.events[0].Resource != sessionObj {
			t.Fatalf("audit events = %+v, want 1 allowed event on %s", sink.events, sessionObj)
		}
	})

	t.Run("missing id in named workspace emits no allowed write row", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{WorkspaceObject("tea-a"): true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithWorkspace(WithIdentity(context.Background(), Identity{Subject: "dual", Method: MethodSession}), "tea-a")

		if err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Delete", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { return "", nil }, notFoundInNamed); err != nil {
			t.Fatalf("missing id err = %v, want nil (verb returns its own 404)", err)
		}
		if len(sink.events) != 0 {
			t.Fatalf("audit events = %+v, want 0 allowed rows for missing id", sink.events)
		}
	})

	t.Run("unnamed context skips owner lookup and authorizes object directly", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{sessionObj: true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithIdentity(context.Background(), Identity{Subject: "dual", Method: MethodSession})
		ownerCalled := false

		if err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Get", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { ownerCalled = true; return "tea-b", nil }, notFoundInNamed); err != nil {
			t.Fatalf("unnamed err = %v", err)
		}
		if ownerCalled {
			t.Fatal("owner lookup ran when no workspace was named")
		}
	})

	t.Run("narrow OAuth scope refuses before membership or owner lookup", func(t *testing.T) {
		sink := &fakeAuditSink{}
		chk := &scopedObjectChecker{allow: map[string]bool{WorkspaceObject("tea-a"): true, sessionObj: true}}
		b := &Base{Authz: chk, Workspace: ws, Audit: sink}
		ctx := WithWorkspace(WithIdentity(context.Background(), Identity{
			Subject:         "only-b",
			Method:          MethodOAuth2,
			Human:           true,
			CanonicalScopes: ScopeRead,
		}), "tea-a")
		ownerCalled := false

		err := b.AuthorizeOnScopedAs(ctx, "agentsessions.Delete", RelCanOperate, sessionObj,
			func(context.Context) (string, error) { ownerCalled = true; return "tea-b", nil }, notFoundInNamed)
		if !IsInsufficientScope(err) {
			t.Fatalf("err = %v, want insufficient scope", err)
		}
		if ownerCalled {
			t.Fatal("owner lookup ran for insufficient scope")
		}
	})
}

// Each kind's not-found reads the same for an id that never existed and one
// another workspace holds, on every surface, and REST names no missing service
// (w34-routine/586).
func TestMissingResourceReadsAlikeElsewhere(t *testing.T) {
	rest := func(err error) string {
		rec := httptest.NewRecorder()
		WriteErr(rec, err)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%v on REST = %d, want 404", err, rec.Code)
		}
		return rec.Body.String()
	}
	for _, tc := range []struct {
		missing    missing
		text, rest string
	}{
		{missingService, "service not found", "not found"},
		{missingBuildSource, "build source not found", "build source not found"},
		{missingPostgres, "Postgres not found", "Postgres not found"},
		{missingKeyValue, "Key Value not found", "Key Value not found"},
	} {
		absent, elsewhere := tc.missing.name(ErrNotFound), tc.missing.name(ErrNotInNamedWorkspace)
		if !errors.Is(elsewhere, ErrNotInNamedWorkspace) || errors.Is(absent, ErrNotInNamedWorkspace) || !errors.Is(absent, ErrNotFound) {
			t.Errorf("%s: absent %#v, elsewhere %#v lost their sentinels", tc.text, absent, elsewhere)
		}
		if MCPError(absent).Error() != "NOT_FOUND: "+tc.text || MCPError(elsewhere).Error() != "NOT_FOUND: "+tc.text {
			t.Errorf("MCP answers %q and %q, want NOT_FOUND: %s", MCPError(absent), MCPError(elsewhere), tc.text)
		}
		if got := rest(absent); got != rest(elsewhere) || !strings.Contains(got, `"message":"`+tc.rest+`"`) {
			t.Errorf("REST answers %s and %s, want %q for both", got, rest(elsewhere), tc.rest)
		}
		if err := tc.missing.name(ErrForbidden); err != ErrForbidden {
			t.Errorf("a denial became %v", err)
		}
	}
}
