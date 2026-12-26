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
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// countingGitHub mints a new numbered token on each call, valid for GitHub's
// hour from the test clock, and counts the calls by grant.
type countingGitHub struct {
	mu    sync.Mutex
	now   func() time.Time
	calls map[string]int
	fail  error
	empty bool
}

func (g *countingGitHub) mint(grant string) (github.InstallationToken, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.calls == nil {
		g.calls = map[string]int{}
	}
	g.calls[grant]++
	if g.fail != nil {
		return github.InstallationToken{}, g.fail
	}
	if g.empty {
		return github.InstallationToken{ExpiresAt: g.now().Add(time.Hour)}, nil
	}
	return github.InstallationToken{Token: fmt.Sprintf("ghs_%s_%d", grant, g.calls[grant]), ExpiresAt: g.now().Add(time.Hour)}, nil
}

func (g *countingGitHub) count(grant string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls[grant]
}

func (g *countingGitHub) MintSessionInstallationToken(context.Context, int64, string) (github.InstallationToken, error) {
	return g.mint(grantGitWrite)
}

func (g *countingGitHub) MintRepositoryReadToken(context.Context, int64, string) (github.InstallationToken, error) {
	return g.mint(grantGitRead)
}

func (g *countingGitHub) MintRepositoryAPIReadToken(context.Context, int64, string) (github.InstallationToken, error) {
	return g.mint(grantGitHubRead)
}

func (g *countingGitHub) MintRepositoryAPIWriteToken(context.Context, int64, string) (github.InstallationToken, error) {
	return g.mint(grantGitHubWrite)
}

// reuseClock is a test clock the Minter and the fake GitHub share.
type reuseClock struct{ at time.Time }

func (c *reuseClock) now() time.Time { return c.at }

func reuseMinter(clock *reuseClock) (*Minter, *countingGitHub, *auditRecorder) {
	gh := &countingGitHub{now: clock.now}
	audit := &auditRecorder{}
	return &Minter{
		GitHub:       gh,
		Connections:  fakeConnections{row: store.GitConnection{WorkspaceID: "tea-a", InstallationID: 42, AccountLogin: "octo"}},
		Sessions:     fakeSessions{session: activeSession()},
		Environments: noEnvironment,
		Audit:        audit,
		Metrics:      NewMintMetrics(prometheus.NewRegistry()),
		Now:          clock.now,
	}, gh, audit
}

func handedOut(m *Minter, grant, source string) float64 {
	return testutil.ToFloat64(m.Metrics.tokens.WithLabelValues(grant, source))
}

// w22/133: a session's next Git credential is the token this replica minted
// for it, while ten minutes of the token's hour are left, and a new one after
// that. Every request is still audited.
func TestMinterReusesASessionsTokenWithinItsHour(t *testing.T) {
	clock := &reuseClock{at: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	m, gh, audit := reuseMinter(clock)
	first, err := m.Mint(context.Background(), validMintRequest())
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Duration{time.Minute, 49*time.Minute + 59*time.Second} {
		clock.at = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC).Add(at)
		got, err := m.Mint(context.Background(), validMintRequest())
		if err != nil || got != first || gh.count(grantGitWrite) != 1 {
			t.Fatalf("at +%s: %+v %v after %d mints, want %+v reused", at, got, err, gh.count(grantGitWrite), first)
		}
	}
	clock.at = time.Date(2026, 12, 25, 12, 50, 0, 0, time.UTC)
	renewed, err := m.Mint(context.Background(), validMintRequest())
	if err != nil || renewed.Token == first.Token || renewed.Token != "ghs_git_write_2" || gh.count(grantGitWrite) != 2 {
		t.Fatalf("with less than ten minutes left: %+v %v after %d mints, want a new token", renewed, err, gh.count(grantGitWrite))
	}
	if got, err := m.Mint(context.Background(), validMintRequest()); err != nil || got != renewed {
		t.Fatalf("after the renewal: %+v %v, want %+v", got, err, renewed)
	}
	if len(audit.events) != 5 {
		t.Fatalf("audit events = %d, want one per request", len(audit.events))
	}
	for _, ev := range audit.events {
		if ev.Verb != AuditVerbMintCredential || ev.Outcome != core.AuditAllowed || ev.Target != "agent-session:ags-one" || ev.TargetName != "octo/repo" {
			t.Fatalf("audit event = %+v", ev)
		}
	}
	if minted, reused := handedOut(m, grantGitWrite, "minted"), handedOut(m, grantGitWrite, "reused"); minted != 2 || reused != 3 {
		t.Fatalf("tokens minted=%v reused=%v, want 2 and 3", minted, reused)
	}
}

// A kept token is handed out only to a request that passes every check a new
// one needs: the session's lifecycle and sandbox, the branch, the repository's
// account and its connection, and the gh setting.
func TestMinterReusesATokenOnlyAfterEveryCheck(t *testing.T) {
	clock := &reuseClock{at: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	m, gh, audit := reuseMinter(clock)
	for _, mint := range []func(*Minter, context.Context, MintRequest) (MintResponse, error){(*Minter).Mint, (*Minter).MintGitHubRead, (*Minter).MintGitHubWrite} {
		if _, err := mint(m, context.Background(), validMintRequest()); err != nil {
			t.Fatal(err)
		}
	}
	running := m.Sessions
	for name, refuse := range map[string]func(*Minter, *MintRequest){
		"completed session": func(m *Minter, _ *MintRequest) { m.Sessions = fakeSessions{session: inPhase("completed")} },
		"redispatched sandbox": func(m *Minter, _ *MintRequest) {
			m.Sessions = fakeSessions{session: sessionWith(func(s *store.AgentSession) { s.SandboxID = "sbx-2" })}
		},
		"deleted session":    func(m *Minter, _ *MintRequest) { m.Sessions = fakeSessions{err: store.ErrNotFound} },
		"another pod":        func(_ *Minter, r *MintRequest) { r.PodName = "sbx-9-0" },
		"another workspace":  func(_ *Minter, r *MintRequest) { r.Workspace = "tea-b" },
		"another branch":     func(_ *Minter, r *MintRequest) { r.Branch = "main" },
		"another account":    func(_ *Minter, r *MintRequest) { r.Repository = "other/repo" },
		"removed connection": func(m *Minter, _ *MintRequest) { m.Connections = fakeConnections{} },
		"another installation": func(m *Minter, _ *MintRequest) {
			m.Connections = fakeConnections{row: store.GitConnection{WorkspaceID: "tea-a", InstallationID: 43, AccountLogin: "octo"}}
		},
	} {
		for _, kind := range []struct {
			grant string
			mint  func(*Minter, context.Context, MintRequest) (MintResponse, error)
		}{{grantGitWrite, (*Minter).Mint}, {grantGitHubRead, (*Minter).MintGitHubRead}, {grantGitHubWrite, (*Minter).MintGitHubWrite}} {
			connections, before := m.Connections, gh.count(kind.grant)
			req := validMintRequest()
			refuse(m, &req)
			got, err := kind.mint(m, context.Background(), req)
			if name == "another installation" {
				// The repository's account moved to another installation: its
				// connection is resolved on every request, and the token of the
				// old installation is not reused.
				if err != nil || gh.count(kind.grant) != before+1 {
					t.Fatalf("%s, %s: %+v %v after %d mints, want a new token", name, kind.grant, got, err, gh.count(kind.grant))
				}
			} else if err == nil || got.Token != "" || gh.count(kind.grant) != before {
				t.Fatalf("%s, %s: %+v %v, want a refusal and no mint", name, kind.grant, got, err)
			}
			m.Sessions, m.Connections = running, connections
		}
	}
	m.Environments = fakeEnvironments{row: store.AgentEnvironment{WorkspaceID: "tea-a", GitHubCLIDisabled: true}}
	for _, mint := range []func(*Minter, context.Context, MintRequest) (MintResponse, error){(*Minter).MintGitHubRead, (*Minter).MintGitHubWrite} {
		if got, err := mint(m, context.Background(), validMintRequest()); !errors.Is(err, ErrGitHubCLIOff) || got.Token != "" {
			t.Fatalf("gh off: %+v %v, want ErrGitHubCLIOff", got, err)
		}
	}
	denied := 0
	for _, ev := range audit.events {
		if ev.Outcome == core.AuditDenied {
			denied++
		}
	}
	if denied != 8*3+2 {
		t.Fatalf("denied audit events = %d, want every refusal audited", denied)
	}
}

// A token is reused only for what it was minted for: the same principal and
// the same permission set. Another session, or another verb of the same
// session, gets its own.
func TestMinterKeepsTokensApartByPrincipalAndGrant(t *testing.T) {
	clock := &reuseClock{at: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	m, gh, _ := reuseMinter(clock)
	tokens := map[string]bool{}
	for range 2 {
		for _, mint := range []func(*Minter, context.Context, MintRequest) (MintResponse, error){(*Minter).Mint, (*Minter).MintGitHubRead, (*Minter).MintGitHubWrite} {
			got, err := mint(m, context.Background(), validMintRequest())
			if err != nil {
				t.Fatal(err)
			}
			tokens[got.Token] = true
		}
	}
	if len(tokens) != 3 || gh.count(grantGitWrite) != 1 || gh.count(grantGitHubRead) != 1 || gh.count(grantGitHubWrite) != 1 {
		t.Fatalf("tokens = %v, mints = %v, want one of each verb, each reused once", tokens, gh.calls)
	}

	// Another session on the same repository, and a session that reviews a
	// pull request, whose Git credential can only read.
	other := sessionWith(func(s *store.AgentSession) { s.ID, s.SandboxID = "ags-two", "sbx-2" })
	review := sessionWith(func(s *store.AgentSession) { s.ID, s.SandboxID, s.ReviewPR = "ags-three", "sbx-3", 7 })
	for _, session := range []store.AgentSession{other, review} {
		m.Sessions = fakeSessions{session: session}
		req := validMintRequest()
		req.SessionID, req.PodName = session.ID, session.SandboxID+"-0"
		got, err := m.Mint(context.Background(), req)
		if err != nil || tokens[got.Token] {
			t.Fatalf("%s: %+v %v, want a token of its own", session.ID, got, err)
		}
		tokens[got.Token] = true
	}
	if gh.count(grantGitWrite) != 2 || gh.count(grantGitRead) != 1 {
		t.Fatalf("mints = %v, want the other session's write token and the review session's read token", gh.calls)
	}
}

// A failed mint and a token GitHub returned incomplete are never kept: the
// next request asks GitHub again.
func TestMinterKeepsNoFailedOrIncompleteToken(t *testing.T) {
	clock := &reuseClock{at: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	m, gh, _ := reuseMinter(clock)
	gh.fail = errors.New("github: unexpected status 502")
	if _, err := m.Mint(context.Background(), validMintRequest()); err == nil {
		t.Fatal("a failed mint answered")
	}
	gh.fail, gh.empty = nil, true
	if _, err := m.Mint(context.Background(), validMintRequest()); err == nil {
		t.Fatal("an incomplete token answered")
	}
	gh.empty = false
	got, err := m.Mint(context.Background(), validMintRequest())
	if err != nil || got.Token != "ghs_git_write_3" || gh.count(grantGitWrite) != 3 {
		t.Fatalf("after two failures: %+v %v after %d mints", got, err, gh.count(grantGitWrite))
	}
	if minted, reused := handedOut(m, grantGitWrite, "minted"), handedOut(m, grantGitWrite, "reused"); minted != 1 || reused != 0 {
		t.Fatalf("tokens minted=%v reused=%v, want only the token handed out", minted, reused)
	}
}

// Requests of one session at the same time share the kept token without a
// race, and at most each of them mints.
func TestMinterReusesTokensConcurrently(t *testing.T) {
	clock := &reuseClock{at: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	m, gh, _ := reuseMinter(clock)
	m.Audit = nil
	if _, err := m.Mint(context.Background(), validMintRequest()); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if got, err := m.Mint(context.Background(), validMintRequest()); err != nil || got.Token != "ghs_git_write_1" {
				t.Errorf("concurrent mint = %+v %v", got, err)
			}
		})
	}
	wg.Wait()
	if gh.count(grantGitWrite) != 1 {
		t.Fatalf("mints = %d, want the first only", gh.count(grantGitWrite))
	}
}
