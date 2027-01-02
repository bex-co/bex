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

package agentsession

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// sandboxVerbs are this package's verbs a session's sandbox may call, each run
// against a session row as the sandbox validMintRequest's Pod names.
var sandboxVerbs = []struct {
	name string
	call func(context.Context, store.AgentSession) error
}{
	{"git", mintVerbOf((*Minter).Mint)},
	{"egress", func(ctx context.Context, session store.AgentSession) error {
		_, err := (&EgressGranter{Sessions: fakeSessions{session: session}, Environments: fakeEnvironments{row: store.AgentEnvironment{NetworkTier: "full"}}}).
			Grant(ctx, validModelRequest())
		return err
	}},
	{"gh read", mintVerbOf((*Minter).MintGitHubRead)},
	{"gh write", mintVerbOf((*Minter).MintGitHubWrite)},
	{"model", func(ctx context.Context, session store.AgentSession) error {
		_, err := (&ModelMinter{Sessions: fakeSessions{session: session}, Keys: modelKeysFor("synthetic")}).Mint(ctx, validModelRequest())
		return err
	}},
	{"model failure", func(ctx context.Context, session store.AgentSession) error {
		_, err := (&ModelAuthFailer{Sessions: &failerStore{session: session}}).Fail(ctx, validModelRequest())
		return err
	}},
	{"model upstream failure", func(ctx context.Context, session store.AgentSession) error {
		_, err := (&ModelUpstreamFailureRecorder{Store: &upstreamFailureStore{session: session}}).
			Record(ctx, ModelUpstreamFailureReport{SessionID: "ags-one", Workspace: "tea-a", PodName: "sbx-1-0", PodUID: "uid-one", Status: 503})
		return err
	}},
	{"pull request", func(ctx context.Context, session store.AgentSession) error {
		_, err := newPullRequester(&fakeForge{}, &prSessions{session: session}, nil).Sync(ctx, prRequest("t", "b"))
		return err
	}},
	{"comment", func(ctx context.Context, session store.AgentSession) error {
		_, err := newPullRequester(&fakeForge{}, &prSessions{session: session}, nil).Comment(ctx, commentRequest("b"))
		return err
	}},
	{"ready", func(ctx context.Context, session store.AgentSession) error {
		_, err := newPullRequester(&fakeForge{existing: sessionPR()}, &prSessions{session: session}, nil).MarkReady(ctx, readyRequest())
		return err
	}},
	{"merge", func(ctx context.Context, session store.AgentSession) error {
		_, err := newPullRequester(&fakeForge{existing: readyPR()}, &prSessions{session: session}, nil).Merge(ctx, mergeRequest(PullRequestMergeContent{}))
		return err
	}},
	{"review", func(ctx context.Context, session store.AgentSession) error {
		reviewed := reviewSession()
		session.ReviewPR, session.ReviewCheckoutRef, session.Turns = reviewed.ReviewPR, reviewed.ReviewCheckoutRef, reviewed.Turns
		_, err := newPullRequester(reviewForge(), &prSessions{session: session}, nil).Review(ctx, reviewRequest())
		return err
	}},
}

func mintVerbOf(mint func(*Minter, context.Context, MintRequest) (MintResponse, error)) func(context.Context, store.AgentSession) error {
	return func(ctx context.Context, session store.AgentSession) error {
		_, err := mint(&Minter{
			GitHub: &fakeSessionGitHub{}, Sessions: fakeSessions{session: session}, Environments: noEnvironment,
			Connections: fakeConnections{row: store.GitConnection{WorkspaceID: "tea-a", InstallationID: 42, AccountLogin: "octo"}},
		}, ctx, validMintRequest())
		return err
	}
}

// servedVerbs lists the verbs the sandbox is served on session.
func servedVerbs(t *testing.T, session store.AgentSession) []string {
	t.Helper()
	served := []string{}
	for _, verb := range sandboxVerbs {
		err := verb.call(context.Background(), session)
		var refused *PullRequestError
		switch {
		case err == nil:
			served = append(served, verb.name)
		case errors.Is(err, ErrForbidden), errors.As(err, &refused) && refused.Code == PullRequestForbidden:
		default:
			t.Fatalf("%s: %v", verb.name, err)
		}
	}
	return served
}

// A turn's sandbox is served every verb. An editor's runs no turn (ADR054 D8):
// while it starts it gets what its driver uses, Git for the checkout and the
// egress grant for the branch's Python, and once it is up a push.
func TestAnEditorsSandboxIsServedNoVerbOfATurn(t *testing.T) {
	var every []string
	for _, verb := range sandboxVerbs {
		every = append(every, verb.name)
	}
	in := func(phase string, changes ...func(*store.AgentSession)) store.AgentSession {
		session := mergeSession()
		session.Phase, session.AgentConfig = phase, modelSession("https://api.anthropic.com/v1").AgentConfig
		for _, change := range changes {
			change(&session)
		}
		return session
	}
	editor := func(s *store.AgentSession) { s.EditorSandboxID, s.EditorOpenedBy = s.SandboxID, "alice" }
	for _, tc := range []struct {
		name    string
		session store.AgentSession
		want    []string
	}{
		{"a turn being created", in("creating"), every},
		{"a running turn", in("running"), every},
		{"a turn being redispatched", in("redispatching"), every},
		{"an editor's sandbox that is starting", in("resuming", editor), []string{"git", "egress"}},
		{"an editor's sandbox that is up", in("completed", editor), []string{"git"}},
		{"an editor's start with no sandbox yet", in("resuming", editor, func(s *store.AgentSession) { s.SandboxID = "" }), nil},
		{"an editor's start that bound another sandbox", in("resuming", editor, func(s *store.AgentSession) { s.SandboxID, s.EditorSandboxID = "sbx-2", "sbx-2" }), nil},
		{"a start whose sandbox is no editor's", in("resuming"), nil},
		{"a start of an archived session", in("resuming", editor, func(s *store.AgentSession) { s.ArchivedAt = new(time.Now()) }), nil},
		{"a start in another workspace", in("resuming", editor, func(s *store.AgentSession) { s.WorkspaceID = "tea-b" }), nil},
	} {
		if got := servedVerbs(t, tc.session); !slices.Equal(got, tc.want) {
			t.Errorf("%s is served %q, want %q", tc.name, got, tc.want)
		}
	}
}
