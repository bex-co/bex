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

package github

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// --- fakes ---

// fakeStore models git_connections keyed by installation id (ADR078): a
// workspace may hold several connections, one per GitHub account. conns is a flat
// slice so len(conns) still reads as "how many connections exist in total".
type fakeStore struct {
	mu    sync.Mutex
	conns []store.GitConnection
	// txns is the subject-bound connect-transaction table (w1/m67 F3), keyed by
	// nonce. Consumption deletes, mirroring the store's single-statement claim.
	txns map[string]store.GitHubConnectTransaction
	// selections is the deferred claim-selection table (ADR078 §3a), keyed by
	// selection id. Consumption deletes, same single-use shape as txns.
	selections map[string]store.GitHubClaimSelection
	countCalls int
	countErr   error
}

func (f *fakeStore) BindGitConnection(_ context.Context, c store.GitConnection, maxConnections, maxWorkspaces int) (store.GitConnection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Same PAIR => idempotent refresh; neither quota applies (ADR078 §2, N:N).
	for i := range f.conns {
		if f.conns[i].InstallationID == c.InstallationID && f.conns[i].WorkspaceID == c.WorkspaceID {
			f.conns[i] = c
			return c, nil
		}
	}
	perWorkspace, perInstallation := 0, 0
	for _, existing := range f.conns {
		if existing.WorkspaceID == c.WorkspaceID {
			perWorkspace++
		}
		if existing.InstallationID == c.InstallationID {
			perInstallation++
		}
	}
	if maxConnections > 0 && perWorkspace >= maxConnections {
		return store.GitConnection{}, &store.GitConnectionLimitError{Count: perWorkspace, Limit: maxConnections}
	}
	if maxWorkspaces > 0 && perInstallation >= maxWorkspaces {
		return store.GitConnection{}, &store.GitInstallationWorkspaceLimitError{Count: perInstallation, Limit: maxWorkspaces}
	}
	f.conns = append(f.conns, c)
	return c, nil
}

// firstFor returns a workspace's oldest connection (insertion order), the
// singular-alias semantics; ok=false when it holds none.
func (f *fakeStore) firstFor(workspaceID string) (store.GitConnection, bool) {
	for _, c := range f.conns {
		if c.WorkspaceID == workspaceID {
			return c, true
		}
	}
	return store.GitConnection{}, false
}

// testCallerSubject is the bex identity every test flow starts from; the
// callback must present the same one (w1/m67 F3).
const testCallerSubject = "identity-1"

// testCallerCtx carries that identity, as the auth gate would.
func testCallerCtx() context.Context { return sessionCtx(testCallerSubject) }

// sessionCtx carries subject's signed-in browser session, as the auth gate
// attaches it from the Kratos cookie.
func sessionCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: core.MethodSession, Human: true})
}

// seedConnectTxn records a connect attempt as StartConnect would and returns its
// nonce, so a test can exercise the callback directly (w1/m67 F3).
func seedConnectTxn(t *testing.T, svc *Service, workspaceID, subject string) string {
	t.Helper()
	f, ok := svc.Store.(*fakeStore)
	if !ok {
		t.Fatalf("seedConnectTxn needs the fake store, got %T", svc.Store)
	}
	nonce := "nonce-" + workspaceID + "-" + subject
	f.txns[nonce] = store.GitHubConnectTransaction{
		Nonce: nonce, TenantID: workspaceID, Subject: subject,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	return nonce
}

// seedConnectTxnFor is seedConnectTxn carrying the claim flow's optional
// start-time installation selector (ADR078 §3a).
func seedConnectTxnFor(t *testing.T, svc *Service, workspaceID, subject string, installationID int64) string {
	t.Helper()
	nonce := seedConnectTxn(t, svc, workspaceID, subject)
	f := svc.Store.(*fakeStore)
	txn := f.txns[nonce]
	txn.InstallationID = installationID
	f.txns[nonce] = txn
	return nonce
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		txns: map[string]store.GitHubConnectTransaction{},
	}
}

func (f *fakeStore) CreateGitHubConnectTransaction(_ context.Context, t store.GitHubConnectTransaction) error {
	f.txns[t.Nonce] = t
	return nil
}

func (f *fakeStore) ConsumeGitHubConnectTransaction(_ context.Context, nonce string) (store.GitHubConnectTransaction, error) {
	t, ok := f.txns[nonce]
	if !ok {
		return store.GitHubConnectTransaction{}, store.ErrNotFound
	}
	delete(f.txns, nonce) // single-use by construction, like the DELETE … RETURNING
	return t, nil
}

func (f *fakeStore) UpsertGitConnection(_ context.Context, c store.GitConnection) (store.GitConnection, error) {
	for i := range f.conns { // keyed by installation id
		if f.conns[i].InstallationID == c.InstallationID {
			f.conns[i] = c
			return c, nil
		}
	}
	f.conns = append(f.conns, c)
	return c, nil
}

func (f *fakeStore) GetGitConnection(_ context.Context, workspaceID string) (store.GitConnection, error) {
	if c, ok := f.firstFor(workspaceID); ok {
		return c, nil
	}
	return store.GitConnection{}, store.ErrNotFound
}

func (f *fakeStore) ListGitConnections(_ context.Context, workspaceID string) ([]store.GitConnection, error) {
	out := []store.GitConnection{}
	for _, c := range f.conns {
		if c.WorkspaceID == workspaceID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeStore) GetGitConnectionByOwner(_ context.Context, workspaceID, accountLogin string) (store.GitConnection, error) {
	for _, c := range f.conns {
		if c.WorkspaceID == workspaceID && strings.EqualFold(c.AccountLogin, accountLogin) {
			return c, nil
		}
	}
	return store.GitConnection{}, store.ErrNotFound
}

func (f *fakeStore) CountGitConnections(_ context.Context, workspaceID string) (int, error) {
	f.countCalls++
	if f.countErr != nil {
		return 0, f.countErr
	}
	n := 0
	for _, c := range f.conns {
		if c.WorkspaceID == workspaceID {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) GitConnectionsByInstallation(_ context.Context, installationID int64) ([]store.GitConnection, error) {
	out := []store.GitConnection{}
	for _, c := range f.conns {
		if c.InstallationID == installationID {
			out = append(out, c)
		}
	}
	return out, nil
}

// workspacesFor is the test-side reverse lookup: which workspaces hold a binding
// for this installation (ADR078 §2 — there may be several).
func (f *fakeStore) workspacesFor(installationID int64) []string {
	out := []string{}
	for _, c := range f.conns {
		if c.InstallationID == installationID {
			out = append(out, c.WorkspaceID)
		}
	}
	return out
}

func (f *fakeStore) CreateGitHubClaimSelection(_ context.Context, sel store.GitHubClaimSelection) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.selections == nil {
		f.selections = map[string]store.GitHubClaimSelection{}
	}
	f.selections[sel.ID] = sel
	return nil
}

func (f *fakeStore) GetGitHubClaimSelection(_ context.Context, id string) (store.GitHubClaimSelection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sel, ok := f.selections[id]
	if !ok {
		return store.GitHubClaimSelection{}, store.ErrNotFound
	}
	return sel, nil
}

// ConsumeGitHubClaimSelection mirrors the store's DELETE .. RETURNING: reading it
// spends it, so a replay finds nothing.
func (f *fakeStore) ConsumeGitHubClaimSelection(_ context.Context, id string) (store.GitHubClaimSelection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sel, ok := f.selections[id]
	if !ok {
		return store.GitHubClaimSelection{}, store.ErrNotFound
	}
	delete(f.selections, id)
	return sel, nil
}

func (f *fakeStore) DeleteGitConnection(_ context.Context, workspaceID string, installationID int64) error {
	for i, c := range f.conns {
		if c.WorkspaceID == workspaceID && c.InstallationID == installationID {
			f.conns = append(f.conns[:i], f.conns[i+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}

type fakeClient struct {
	// checksDenied makes MintChecksToken report the installation has not
	// granted Checks: read; checkRuns is ListCheckRuns' answer (w1/m181).
	checksDenied  bool
	installEvents []string
	checkRuns     []CheckRun
	gotChecksFor  []string // (token, owner, repo, sha)
	installErr    error
	login         string
	repos         []Repo
	reposErr      error
	branches      []string
	branchesErr   error
	gotBranchRepo []string // (owner, repo) ListBranches was called with
	tree          []RepoTreeEntry
	treeErr       error
	gotTree       []string // (token, owner, repo, path, ref)
	token         string
	tokenErr      error
	repoOK        bool // LookupRepo result
	repoErr       error
	publicRepoOK  bool
	repoTokens    []string
	// defaultBranch is the LookupRepo metadata's default branch ("main" when
	// empty, as GitHub always names one, unless noDefaultBranch is set).
	defaultBranch   string
	noDefaultBranch bool
	// lookedUp is the id and full name LookupRepo's metadata carries: GitHub
	// answers a renamed repository's old name with its new one (w10/m490).
	lookedUp       Repo
	commit         Commit // GetCommit result (w9/001)
	commitErr      error
	getCommitCalls int // how many times GetCommit ran (cache assertions)
	// gotCommitRef records the (token, owner, repo, ref) GetCommit was called
	// with, for assertions.
	gotCommitRef []string
	// commitByRef answers GetCommit per ref ahead of commit/commitErr, so a
	// branch read can lag the advertisement while a SHA read answers
	// (w32/120). commitErrByRef fails one ref's read.
	commitByRef    map[string]Commit
	commitErrByRef map[string]error
	// advertised is the commit the Git advertisement names per ref (none by
	// default: every resolve then goes through the API), advertiseErr an
	// advertisement that gave no answer, gotAdvertised each (token, ref) read.
	advertised    map[string]string
	advertiseErr  error
	gotAdvertised [][2]string
	// Blueprint fetcher seams (w8/m36): fileContents/fileErr back GetFileContents,
	// fileByRef serves per-ref content for the moving-branch test, gotFileRef
	// records the (path, ref) of the last content read, commitSHA/commitSHAErr
	// back GetRepoCommitSHA, resolveCalls counts resolutions.
	fileContents string
	fileErr      error
	fileByRef    map[string]string
	gotFileRef   []string
	commitSHA    string
	commitSHAErr error
	resolveCalls int
	// Multi-connection (ADR078) test seams: reposByInst returns per-installation
	// repos (falls back to repos when nil); tokenByInst maps an installation to
	// the token it mints; gotMintInst records the installation MintInstallationToken
	// was last called with.
	reposByInst  map[int64][]Repo
	tokenByInst  map[int64]string
	gotMintInst  int64
	listReposErr map[int64]error // per-installation ListRepos error (ADR078 degrade test)
	// Commit list seams (w2/m861): branchCommits answers ListCommits, or
	// listCommitsErr fails it; gotListCommits records each (token, owner,
	// repo, branch, n) read.
	branchCommits  []Commit
	listCommitsErr error
	gotListCommits [][5]string
	// Branch lookup seams (w2/m863): advertisedBranches are the branches
	// AdvertisedBranchesNamed finds names among, or advertisedBranchesErr
	// fails it;
	// gotAdvertisedBranches records each token it was read with. branchNamed
	// answers GetBranch per name (the repository's spelling), a name it
	// lacks being GitHub's 404 "Branch not found" unless getBranchErr fails
	// every read; gotBranchNames records each name asked.
	advertisedBranches    []string
	advertisedBranchesErr error
	gotAdvertisedBranches []string
	branchNamed           map[string]string
	getBranchErr          error
	gotBranchNames        []string
}

func (c *fakeClient) InstallURL() string { return "https://github.com/apps/bex/installations/new" }

func (c *fakeClient) GetInstallation(_ context.Context, id int64) (Installation, error) {
	if c.installErr != nil {
		return Installation{}, c.installErr
	}
	return Installation{ID: id, AccountLogin: c.login, Events: c.installEvents}, nil
}

func (c *fakeClient) ListRepos(_ context.Context, installationID int64) ([]Repo, error) {
	if c.listReposErr != nil {
		if err := c.listReposErr[installationID]; err != nil {
			return nil, err
		}
	}
	if c.reposByInst != nil {
		return c.reposByInst[installationID], c.reposErr
	}
	return c.repos, c.reposErr
}

func (c *fakeClient) ListBranches(_ context.Context, _ int64, owner, repo string) ([]string, error) {
	c.gotBranchRepo = []string{owner, repo}
	return c.branches, c.branchesErr
}

func (c *fakeClient) ListRepoTree(_ context.Context, token, owner, repo, path, ref string) ([]RepoTreeEntry, error) {
	c.gotTree = []string{token, owner, repo, path, ref}
	return c.tree, c.treeErr
}

func (c *fakeClient) MintInstallationToken(_ context.Context, installationID int64) (InstallationToken, error) {
	c.gotMintInst = installationID
	if c.tokenErr != nil {
		return InstallationToken{}, c.tokenErr
	}
	if c.tokenByInst != nil {
		return InstallationToken{Token: c.tokenByInst[installationID]}, nil
	}
	return InstallationToken{Token: c.token}, nil
}

func (c *fakeClient) MintRepositoryReadToken(ctx context.Context, installationID int64, _ string) (InstallationToken, error) {
	return c.MintInstallationToken(ctx, installationID)
}

func (c *fakeClient) LookupRepo(_ context.Context, token, _, _ string) (Repo, bool, error) {
	c.repoTokens = append(c.repoTokens, token)
	meta := c.lookedUp
	meta.DefaultBranch = c.defaultBranch
	if meta.DefaultBranch == "" && !c.noDefaultBranch {
		meta.DefaultBranch = "main" // GitHub always names one; tests opt out explicitly
	}
	if token == "" && c.publicRepoOK {
		return meta, true, c.repoErr
	}
	if !c.repoOK {
		return Repo{}, false, c.repoErr
	}
	return meta, true, c.repoErr
}

func (c *fakeClient) GetCommit(_ context.Context, token, owner, repo, ref string) (Commit, error) {
	c.getCommitCalls++
	c.gotCommitRef = []string{token, owner, repo, ref}
	if err := c.commitErrByRef[ref]; err != nil {
		return Commit{}, err
	}
	if commit, ok := c.commitByRef[ref]; ok {
		return commit, nil
	}
	if c.commitErr != nil {
		return Commit{}, c.commitErr
	}
	return c.commit, nil
}

func (c *fakeClient) ListCommits(_ context.Context, token, owner, repo, branch string, n int) ([]Commit, error) {
	c.gotListCommits = append(c.gotListCommits, [5]string{token, owner, repo, branch, strconv.Itoa(n)})
	if c.listCommitsErr != nil {
		return nil, c.listCommitsErr
	}
	return c.branchCommits, nil
}

func (c *fakeClient) AdvertisedCommit(_ context.Context, token, _, _, ref string) (string, error) {
	c.gotAdvertised = append(c.gotAdvertised, [2]string{token, ref})
	return c.advertised[ref], c.advertiseErr
}

func (c *fakeClient) AdvertisedBranchesNamed(_ context.Context, token, _, _ string, names []string) ([]string, error) {
	c.gotAdvertisedBranches = append(c.gotAdvertisedBranches, token)
	if c.advertisedBranchesErr != nil {
		return nil, c.advertisedBranchesErr
	}
	return branchesAmong(c.advertisedBranches, names), nil
}

func (c *fakeClient) GetBranch(_ context.Context, _, _, _, branch string) (string, error) {
	c.gotBranchNames = append(c.gotBranchNames, branch)
	if c.getBranchErr != nil {
		return "", c.getBranchErr
	}
	if name, ok := c.branchNamed[branch]; ok {
		return name, nil
	}
	return "", &APIError{Status: http.StatusNotFound, Body: `{"message":"Branch not found"}`}
}

func (c *fakeClient) GetFileContents(_ context.Context, _, _, _, path, ref string) (FileContents, error) {
	c.gotFileRef = []string{path, ref}
	if c.fileErr != nil {
		return FileContents{}, c.fileErr
	}
	if c.fileByRef != nil {
		return FileContents{Contents: c.fileByRef[ref]}, nil
	}
	return FileContents{Contents: c.fileContents}, nil
}

func (c *fakeClient) GetRepoCommitSHA(_ context.Context, _, _, _, _ string) (string, error) {
	c.resolveCalls++
	if c.commitSHAErr != nil {
		return "", c.commitSHAErr
	}
	return c.commitSHA, nil
}
func (c *fakeClient) MintChecksToken(_ context.Context, _ int64) (InstallationToken, bool, error) {
	if c.tokenErr != nil {
		return InstallationToken{}, false, c.tokenErr
	}
	if c.checksDenied {
		return InstallationToken{}, false, nil
	}
	return InstallationToken{Token: "checks-" + c.token}, true, nil
}
func (c *fakeClient) ListCheckRuns(_ context.Context, token, owner, repo, sha string) ([]CheckRun, error) {
	c.gotChecksFor = []string{token, owner, repo, sha}
	return c.checkRuns, nil
}
func (c *fakeClient) Compare(context.Context, string, string, string, string, string) (Comparison, error) {
	return Comparison{}, errors.New("fakeClient: Compare not modelled")
}

// allowChecker allows exactly the relations in its set.
type allowChecker map[string]bool

func (a allowChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return a[relation], nil
}

func withIdentity(ctx context.Context) context.Context {
	return core.WithIdentity(ctx, core.Identity{Subject: "alice", Method: core.MethodSession, Human: true})
}

// --- tests ---

func TestConnectRoundTrip(t *testing.T) {
	svc := &Service{
		Base:     &core.Base{Namespace: "default"},
		GitHub:   &fakeClient{login: "octo", repos: []Repo{{ID: 1, FullName: "octo/app", Private: true}}},
		Store:    newFakeStore(),
		Verifier: &fakeVerifier{ok: true},
	}
	ctx := context.Background()

	conn, err := svc.connectFromCallback(sessionCtx(testCallerSubject), seedConnectTxn(t, svc, core.DefaultTenant, testCallerSubject), 42, "oauth-code")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if !conn.Connected || conn.AccountLogin != "octo" || conn.InstallationID != 42 {
		t.Fatalf("connect view = %+v", conn)
	}
	if conn.InstallURL == "" {
		t.Error("install url should always be set")
	}

	got, err := svc.GetConnection(ctx, "")
	if err != nil || !got.Connected || got.AccountLogin != "octo" {
		t.Fatalf("get after connect = %+v err=%v", got, err)
	}

	repos, err := svc.ListRepos(ctx, "")
	if err != nil || len(repos) != 1 || !repos[0].Private {
		t.Fatalf("list repos = %+v err=%v", repos, err)
	}

	if err := svc.Disconnect(ctx, "", 0); err != nil {
		t.Fatalf("disconnect: %v", err)
	}

	// After disconnect: not connected, repos empty (not an error).
	got, err = svc.GetConnection(ctx, "")
	if err != nil || got.Connected {
		t.Fatalf("get after disconnect = %+v err=%v", got, err)
	}
	repos, err = svc.ListRepos(ctx, "")
	if err != nil || len(repos) != 0 {
		t.Fatalf("repos after disconnect = %+v err=%v", repos, err)
	}

	// Disconnect is idempotent.
	if err := svc.Disconnect(ctx, "", 0); err != nil {
		t.Fatalf("second disconnect not idempotent: %v", err)
	}
}

func TestVerbs503WhenUnconfigured(t *testing.T) {
	ctx := context.Background()
	cases := map[string]*Service{
		"no github": {Base: &core.Base{Namespace: "default"}, Store: newFakeStore()},
		"no store":  {Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{}},
		"neither":   {Base: &core.Base{Namespace: "default"}},
	}
	for name, svc := range cases {
		t.Run(name, func(t *testing.T) {
			// Unconfigured short-circuits before any transaction lookup, so the
			// nonce here is deliberately arbitrary (some cases have no store at all).
			if _, err := svc.connectFromCallback(sessionCtx(testCallerSubject), "unused-nonce", 1, "oauth-code"); !errors.Is(err, core.ErrGitHubUnavailable) {
				t.Errorf("connect err = %v", err)
			}
			if _, err := svc.GetConnection(ctx, ""); !errors.Is(err, core.ErrGitHubUnavailable) {
				t.Errorf("get err = %v", err)
			}
			if _, err := svc.ListRepos(ctx, ""); !errors.Is(err, core.ErrGitHubUnavailable) {
				t.Errorf("list err = %v", err)
			}
			if err := svc.Disconnect(ctx, "", 0); !errors.Is(err, core.ErrGitHubUnavailable) {
				t.Errorf("disconnect err = %v", err)
			}
		})
	}
}

func TestConnectForgedInstallationRejected(t *testing.T) {
	svc := &Service{
		Base:     &core.Base{Namespace: "default"},
		GitHub:   &fakeClient{installErr: &APIError{Status: 404, Body: "Not Found"}},
		Store:    newFakeStore(),
		Verifier: &fakeVerifier{ok: true},
	}
	_, err := svc.connectFromCallback(sessionCtx(testCallerSubject), seedConnectTxn(t, svc, core.DefaultTenant, testCallerSubject), 999, "oauth-code")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("forged installation err = %v, want ErrBadRequest", err)
	}
	if len(svc.Store.(*fakeStore).conns) != 0 {
		t.Error("forged installation must not persist a connection")
	}
}

func TestConnectRejectsNonPositiveID(t *testing.T) {
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{}, Store: newFakeStore(), Verifier: &fakeVerifier{ok: true}}
	if _, err := svc.connectFromCallback(sessionCtx(testCallerSubject), seedConnectTxn(t, svc, core.DefaultTenant, testCallerSubject), 0, "oauth-code"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("id 0 err = %v, want ErrBadRequest", err)
	}
}

func TestListReposGitHubErrorSurfacesClean(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})

	// A 5xx from GitHub surfaces as an error (never a silent empty list).
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{reposErr: &APIError{Status: 503, Body: "down"}}, Store: st}
	if _, err := svc.ListRepos(context.Background(), ""); err == nil {
		t.Error("5xx GitHub error should surface")
	}
	// A 4xx maps to a clean bad-request.
	svc.GitHub = &fakeClient{reposErr: &APIError{Status: 403, Body: "forbidden"}}
	if _, err := svc.ListRepos(context.Background(), ""); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("4xx GitHub error = %v, want ErrBadRequest", err)
	}
}

// TestGithubOwnerRepo covers the repo-URL parser feeding ListBranches (w5/m54):
// github.com URLs split into owner/repo (https, .git, and scp forms), and
// anything else (other host, missing repo) degrades to ok=false.
func TestGithubOwnerRepo(t *testing.T) {
	for _, c := range []struct {
		url, owner, repo string
		ok               bool
	}{
		{"https://github.com/acme/app", "acme", "app", true},
		{"https://github.com/acme/app.git", "acme", "app", true},
		{"HTTPS://GitHub.com/Acme/App.GIT/", "acme", "app", true},
		{"git@github.com:acme/app.git", "acme", "app", true},
		{"https://gitlab.com/acme/app", "", "", false},
		{"https://github.com/acme", "", "", false},
		{"https://github.com/a/b/acme/app", "", "", false}, // owner/repo and nothing else
		{"", "", "", false},
		{"not-a-url", "", "", false},
		{"github.com", "", "", false},
		// Origin-spoofing forms that must NOT canonicalize to github.com:
		{"https://evil.example/@github.com/acme/app", "", "", false},     // @ in the PATH, not userinfo
		{"https://evil.example/@github.com/acme/app.git", "", "", false}, // .git form of the same
		{"https://github.com@evil.example/acme/app", "", "", false},      // real userinfo, host=evil.example
		{"https://user@github.com/acme/app", "", "", false},              // userinfo rejected outright
		{"https://github.com.evil.example/acme/app", "", "", false},      // github.com as a subdomain label
		{"https://github.com:8443/acme/app", "", "", false},              // non-default port
		{"ssh://git@github.com/acme/app", "acme", "app", true},           // fetched over HTTPS through the helper (w8/130)
		{"ssh://git@evil.example/acme/app", "", "", false},               // another host's ssh never mints
		// The owner and the repository are names GitHub can have: ASCII letters,
		// digits, '.', '_' and '-', never empty, "." or "..". An escape decodes to
		// the name it spells, an escaped '/' separates nothing, and no other
		// spelling becomes a different name.
		{"https://github.com/acme/..", "", "", false},
		{"https://github.com/acme/.", "", "", false},
		{"https://github.com/acme/%2e%2e", "", "", false},
		{"https://github.com/acme/..%2fother%2fprivate", "", "", false},
		{"https://github.com/acme%2f..%2fother/private", "", "", false},
		{"https://github.com/../rate_limit", "", "", false},
		{"https://github.com/acme/app%3fx", "", "", false},
		{"https://github.com/acme/app%23x", "", "", false},
		{"https://github.com/acme/app%252fx", "", "", false},
		{"git@github.com:acme/..", "", "", false},
		{"https://github.com/acme/%E2%84%AAit", "", "", false}, // KELVIN SIGN lowercases to an ASCII k
		{"https://github.com/acme/\u212ait", "", "", false},
		{"https://github.com/acme%2fapp", "", "", false},
		{"https://github.com/acme/a%2fb", "", "", false},
		{"https://github.com/acme/a b", "", "", false},
		{"https://github.com/acme/...git", "", "", false},
		{"https://github.com/acme/.git", "", "", false},
		{"https://github.com/Acme/My.App_1-x.git/", "acme", "my.app_1-x", true},
		{"https://github.com/acme/%61pp", "acme", "app", true},
		{"https://github.com/acme/.github", "acme", ".github", true},
		{"https://github.com/acme_corp/-", "acme_corp", "-", true},
	} {
		owner, repo, ok := githubOwnerRepo(c.url)
		if ok != c.ok || owner != c.owner || repo != c.repo {
			t.Errorf("githubOwnerRepo(%q) = %q,%q,%v; want %q,%q,%v", c.url, owner, repo, ok, c.owner, c.repo, c.ok)
		}
	}
}

// TestListBranches: a connected GitHub repo returns its real branches (parsed to
// owner/repo); a non-GitHub repo or a missing connection degrades to an empty
// list without touching the client — the dashboard then uses free-text (w5/m54).
func TestListBranches(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	fc := &fakeClient{branches: []string{"main", "dev", "release/1.0"}}
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: fc, Store: st}
	ctx := context.Background()

	got, err := svc.ListBranches(ctx, "", "https://github.com/octo/app")
	if err != nil {
		t.Fatalf("list branches: %v", err)
	}
	if len(got) != 3 || got[0] != "main" {
		t.Fatalf("branches = %v", got)
	}
	if len(fc.gotBranchRepo) != 2 || fc.gotBranchRepo[0] != "octo" || fc.gotBranchRepo[1] != "app" {
		t.Errorf("ListBranches called with %v, want [octo app]", fc.gotBranchRepo)
	}

	// A non-GitHub repo degrades to empty without calling the client.
	fc.gotBranchRepo = nil
	if got, err := svc.ListBranches(ctx, "", "https://gitlab.com/octo/app"); err != nil || len(got) != 0 {
		t.Fatalf("non-github = %v err=%v; want empty", got, err)
	}
	if fc.gotBranchRepo != nil {
		t.Error("a non-GitHub repo must not call the GitHub client")
	}

	// No connection => empty, not an error.
	svc.Store = newFakeStore()
	if got, err := svc.ListBranches(ctx, "", "https://github.com/octo/app"); err != nil || len(got) != 0 {
		t.Fatalf("no connection = %v err=%v; want empty", got, err)
	}
}

// The three roles the GitHub verbs tell apart. A viewer reads which accounts
// are connected and nothing about their repositories: the repository list, a
// repository's branches, its tree and the runtime read from it reach private
// repositories no service here deploys, so they need the role that can use
// the answer (repoReadRelation). Only an admin connects or disconnects.
func TestAuthzGatesRepoReadsAtDeveloperAndWritesAtAdmin(t *testing.T) {
	const repo = "https://github.com/octo/app"
	newService := func(authz allowChecker) *Service {
		st := newFakeStore()
		st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
		return &Service{
			Base:   &core.Base{Namespace: "default", Authz: authz},
			GitHub: &fakeClient{login: "octo", repos: []Repo{{ID: 1, FullName: "octo/app"}}},
			Store:  st,
		}
	}
	ctx := withIdentity(context.Background())
	repoReads := map[string]func(*Service) error{
		"ListRepos":         func(s *Service) error { _, err := s.ListRepos(ctx, ""); return err },
		"ListBranches":      func(s *Service) error { _, err := s.ListBranches(ctx, "", repo); return err },
		"ProbeRepoTree":     func(s *Service) error { _, err := s.ProbeRepoTree(ctx, "", repo, "main", ""); return err },
		"DetectRepoRuntime": func(s *Service) error { _, err := s.DetectRepoRuntime(ctx, "", repo, "main", ""); return err },
		"BranchesNamed":     func(s *Service) error { _, _, err := s.BranchesNamed(ctx, "", repo, []string{"main"}); return err },
	}

	viewer := newService(allowChecker{core.RelCanView: true})
	if _, err := viewer.GetConnection(ctx, ""); err != nil {
		t.Errorf("viewer GetConnection = %v, want ok", err)
	}
	if _, err := viewer.ListConnections(ctx, ""); err != nil {
		t.Errorf("viewer ListConnections = %v, want ok", err)
	}
	for name, read := range repoReads {
		if err := read(viewer); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("viewer %s = %v, want Forbidden", name, err)
		}
	}
	if fc := viewer.GitHub.(*fakeClient); fc.gotBranchRepo != nil || fc.gotAdvertisedBranches != nil {
		t.Error("a refused read must not reach GitHub")
	}

	developer := newService(allowChecker{core.RelCanView: true, core.RelCanCreate: true})
	for name, read := range repoReads {
		if err := read(developer); errors.Is(err, core.ErrForbidden) {
			t.Errorf("developer %s = %v, want it authorized", name, err)
		}
	}
	if got, err := developer.ListRepos(ctx, ""); err != nil || len(got) != 1 {
		t.Errorf("developer ListRepos = %v err=%v, want the one granted repo", got, err)
	}
	for _, s := range []*Service{viewer, developer} {
		if _, err := s.StartConnect(ctx, ""); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("StartConnect without can_manage = %v, want Forbidden", err)
		}
		if err := s.Disconnect(ctx, "", 0); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("Disconnect without can_manage = %v, want Forbidden", err)
		}
	}
}

func TestCloneToken(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	ctx := context.Background()

	// Repo in the grant (LookupRepo ok) => a fresh token, across URL forms.
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}
	for _, url := range []string{"https://github.com/octo/app", "https://github.com/octo/app.git", "git@github.com:octo/app.git"} {
		tok, ok, err := svc.cloneToken(ctx, "default", url)
		if err != nil || !ok || tok != "ghs_fresh" {
			t.Errorf("cloneToken(%q) = %q,%v,%v", url, tok, ok, err)
		}
	}

	// Repo NOT in the grant (LookupRepo false) => no token, no error.
	notGranted := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoOK: false}, Store: st}
	if tok, ok, err := notGranted.cloneToken(ctx, "default", "https://github.com/octo/app"); ok || tok != "" || err != nil {
		t.Errorf("unconnected repo = %q,%v,%v", tok, ok, err)
	}

	// A URL with no owner/repo => no token, no error (public-clone path).
	if _, ok, err := svc.cloneToken(ctx, "default", "not-a-url"); ok || err != nil {
		t.Errorf("unparseable repo = ok=%v err=%v", ok, err)
	}

	// GitHub off => no token, no error.
	off := &Service{Base: &core.Base{Namespace: "default"}}
	if _, ok, err := off.cloneToken(ctx, "default", "https://github.com/octo/app"); ok || err != nil {
		t.Errorf("github off should be (false,nil), got ok=%v err=%v", ok, err)
	}

	// No connection => no token, no error.
	noConn := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoOK: true}, Store: newFakeStore()}
	if _, ok, err := noConn.cloneToken(ctx, "default", "https://github.com/octo/app"); ok || err != nil {
		t.Errorf("no connection should be (false,nil), got ok=%v err=%v", ok, err)
	}

	// Mint failure on a connected repo => error (never a silent public clone).
	failMint := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{tokenErr: &APIError{Status: 500}, repoOK: true}, Store: st}
	if _, _, err := failMint.cloneToken(ctx, "default", "https://github.com/octo/app"); err == nil {
		t.Error("mint failure on a connected repo must surface an error")
	}

	// Grant-check failure (5xx) => error, not a silent public clone.
	failCheck := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoErr: &APIError{Status: 500}}, Store: st}
	if _, _, err := failCheck.cloneToken(ctx, "default", "https://github.com/octo/app"); err == nil {
		t.Error("repo-access-check failure must surface an error")
	}
}

// TestCloneTokenRequiresGitHubOrigin pins w1/m65 F1: a repo URL on a NON-github
// host whose path suffix matches a granted owner/repo must never mint a token
// (which the operator's build credential helper would then send to that
// attacker host). The token is bound to a verified github.com origin.
func TestCloneTokenRequiresGitHubOrigin(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	// repoOK:true => if the host were honored as github.com, octo/app IS in the
	// grant, so a token WOULD be minted. The host binding is the only thing
	// stopping it.
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_leak", repoOK: true}, Store: st}
	ctx := context.Background()

	for _, url := range []string{
		"https://evil.example/octo/app",             // attacker host, granted path suffix
		"https://evil.example/octo/app.git",         // .git form
		"https://evil.example/@github.com/octo/app", // @github.com in the PATH — the F1-bypass this test now pins
		"https://evil.example/@github.com/octo/app.git",
		"https://github.com.evil.example/octo/app", // github.com as a subdomain prefix
		"https://github.com@evil.example/octo/app", // userinfo trick
		"git@evil.example:octo/app.git",            // scp form, attacker host
		"https://github.com:8443/octo/app",         // non-default port
		"ssh://git@evil.example/octo/app.git",      // ssh form, attacker host
		"ssh://git@github.com.evil.example/octo/app",
		"ssh://git@github.com:22/octo/app", // a port the HTTPS rewrite does not cover
		"ssh://git@github.com/octo/app?x",  // a query the HTTPS form refuses too
		"git@github.com:octo/app#frag",
	} {
		tok, ok, err := svc.cloneToken(ctx, "default", url)
		if ok || tok != "" || err != nil {
			t.Errorf("cloneToken(%q) = %q,%v,%v; want no token minted for a non-github.com origin", url, tok, ok, err)
		}
	}

	// Control: the legitimate github.com URL still mints (the fix doesn't break
	// the real path).
	if tok, ok, err := svc.cloneToken(ctx, "default", "https://github.com/octo/app"); !ok || tok != "ghs_leak" || err != nil {
		t.Errorf("github.com clone token = %q,%v,%v; want the minted token", tok, ok, err)
	}
	// GitHub's SSH spellings are fetched over HTTPS through the same host-bound
	// helper (w8/130), so they mint like the HTTPS URL.
	for _, url := range []string{"git@github.com:octo/app.git", "ssh://git@github.com/octo/app.git", "ssh://github.com/octo/app"} {
		if tok, ok, err := svc.cloneToken(ctx, "default", url); !ok || tok != "ghs_leak" || err != nil {
			t.Errorf("cloneToken(%q) = %q,%v,%v; want the minted token", url, tok, ok, err)
		}
	}
}

// TestConnectBindsASecondWorkspaceOnItsOwnProof pins the ADR078 §2 reversal
// (w2/m162) and what survives of w1/m65 F2.
//
// F2 guarded the UNPROVED attach: the App JWT can look up every installation of
// itself, so GetInstallation success is existence proof, never authority. That
// guard is intact — connectWithWorkspace is deliberately unexported and reachable
// only after the callback's full proof sequence (signed nonce-only state,
// single-use transaction, initiator match, fresh can_manage, and an OAuth proof
// that the human administers this exact installation), which the claim/connect
// tests cover and TestAuthzGuardsEveryVerb keeps unexported.
//
// What changed is the CONCLUSION drawn once those proofs pass: a second workspace
// whose admin proved the same things binds the same installation instead of being
// refused. GitHub allows one installation of an App per account, so the old
// refusal made a personal account unable to back two workspaces at all.
func TestConnectBindsASecondWorkspaceOnItsOwnProof(t *testing.T) {
	svc := &Service{
		Base:   &core.Base{Namespace: "default"},
		GitHub: &fakeClient{login: "octo"},
		Store:  newFakeStore(),
	}
	ctx := context.Background()

	// Workspace A connects installation 42.
	if _, err := svc.connectWithWorkspace(ctx, "tea-a", 42); err != nil {
		t.Fatalf("first connect: %v", err)
	}
	// Workspace B, having proved the same things, binds the same installation.
	if _, err := svc.connectWithWorkspace(ctx, "tea-b", 42); err != nil {
		t.Fatalf("second workspace binding installation 42 = %v, want success", err)
	}
	fs := svc.Store.(*fakeStore)
	if b, ok := fs.firstFor("tea-b"); !ok || b.InstallationID != 42 {
		t.Errorf("workspace B connection = %+v (ok=%v), want installation 42", b, ok)
	}
	// A's binding is shared, never transferred.
	if a, _ := fs.firstFor("tea-a"); a.InstallationID != 42 {
		t.Errorf("workspace A connection disturbed: %+v", a)
	}
	if got := fs.workspacesFor(42); len(got) != 2 {
		t.Errorf("bindings for 42 = %v, want both workspaces", got)
	}
	// Re-connecting the SAME workspace to the SAME installation stays idempotent.
	if _, err := svc.connectWithWorkspace(ctx, "tea-a", 42); err != nil {
		t.Fatalf("idempotent re-connect: %v", err)
	}
	if got := fs.workspacesFor(42); len(got) != 2 {
		t.Errorf("after idempotent re-connect, bindings = %v, want still 2", got)
	}
}

// The mirror quota (ADR078 §2) refuses a THIRD workspace with its own coded
// conflict, so the push webhook's fan-out stays bounded (§4a).
func TestConnectRefusesOverTheInstallationWorkspaceQuota(t *testing.T) {
	svc := &Service{
		Base:                         &core.Base{Namespace: "default"},
		GitHub:                       &fakeClient{login: "octo"},
		Store:                        newFakeStore(),
		MaxWorkspacesPerInstallation: 2,
	}
	ctx := context.Background()
	for _, ws := range []string{"tea-a", "tea-b"} {
		if _, err := svc.connectWithWorkspace(ctx, ws, 42); err != nil {
			t.Fatalf("binding %s: %v", ws, err)
		}
	}
	_, err := svc.connectWithWorkspace(ctx, "tea-c", 42)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("third workspace = %v, want a conflict", err)
	}
	if !strings.Contains(err.Error(), "3") && !strings.Contains(err.Error(), "limit 2") {
		t.Logf("quota message: %v", err)
	}
	if got := svc.Store.(*fakeStore).workspacesFor(42); len(got) != 2 {
		t.Fatalf("bindings = %v, want the cap to hold at 2", got)
	}
	// A workspace that already holds it still refreshes at the cap.
	if _, err := svc.connectWithWorkspace(ctx, "tea-a", 42); err != nil {
		t.Fatalf("same-pair refresh at the cap: %v", err)
	}
}

func TestConcurrentConnectsCannotExceedWorkspaceQuota(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "tea-a", InstallationID: 1, AccountLogin: "first"})
	svc := &Service{
		Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{login: "next"},
		Store: st, MaxConnections: 2,
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, installationID := range []int64{2, 3} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.connectWithWorkspace(context.Background(), "tea-a", installationID)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes, limits := 0, 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == "GIT_CONNECTION_LIMIT" {
			limits++
			continue
		}
		t.Fatalf("unexpected connect result: %v", err)
	}
	if successes != 1 || limits != 1 {
		t.Fatalf("concurrent results: successes=%d limits=%d", successes, limits)
	}
	if count, _ := st.CountGitConnections(context.Background(), "tea-a"); count != 2 {
		t.Fatalf("workspace connection count = %d, want hard limit 2", count)
	}
}

func TestConcurrentReconnectRemainsQuotaExempt(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "tea-a", InstallationID: 1, AccountLogin: "first"})
	svc := &Service{
		Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{login: "refreshed"},
		Store: st, MaxConnections: 1,
	}
	start := make(chan struct{})
	results := make(chan struct {
		id  int64
		err error
	}, 2)
	for _, installationID := range []int64{1, 2} {
		go func() {
			<-start
			_, err := svc.connectWithWorkspace(context.Background(), "tea-a", installationID)
			results <- struct {
				id  int64
				err error
			}{installationID, err}
		}()
	}
	close(start)
	for range 2 {
		result := <-results
		if result.id == 1 && result.err != nil {
			t.Fatalf("same-workspace reconnect was not quota-exempt: %v", result.err)
		}
		if result.id == 2 {
			var coded *core.CodedError
			if !errors.As(result.err, &coded) || coded.Code != "GIT_CONNECTION_LIMIT" {
				t.Fatalf("new binding result = %v, want GIT_CONNECTION_LIMIT", result.err)
			}
		}
	}
}

// fakeVerifier drives the installation-admin proof in tests.
type fakeVerifier struct {
	ok      bool
	err     error
	gotCode string
	gotID   int64
	// Claim seams (ADR078 §3a): the admin-filtered installations the fake
	// resolves from a code, and the code ClaimableInstallations saw.
	claimable    []Installation
	claimErr     error
	gotClaimCode string
}

func (f *fakeVerifier) VerifyInstallationAdmin(_ context.Context, code string, id int64) (bool, error) {
	f.gotCode, f.gotID = code, id
	return f.ok, f.err
}

func (f *fakeVerifier) AuthorizeURL() string {
	return "https://github.example/login/oauth/authorize?client_id=test-client"
}

func (f *fakeVerifier) ClaimableInstallations(_ context.Context, code string) ([]Installation, error) {
	f.gotClaimCode = code
	return f.claimable, f.claimErr
}

// TestConnectFromCallbackEnforcesInstallationAdmin pins w1/m65 F2's principal
// proof: when the OAuth verifier is wired, the browser callback records a
// connection only if the user proves they administer the installation. A failed
// proof is refused (ErrForbidden) and persists nothing.
func TestConnectFromCallbackEnforcesInstallationAdmin(t *testing.T) {
	ctx := testCallerCtx()

	// Verifier rejects (the user does NOT administer installation 42).
	reject := &Service{
		Base:     &core.Base{Namespace: "default"},
		GitHub:   &fakeClient{login: "octo"},
		Store:    newFakeStore(),
		Verifier: &fakeVerifier{ok: false},
	}
	if _, err := reject.connectFromCallback(ctx, seedConnectTxn(t, reject, "tea-a", testCallerSubject), 42, "usercode"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("unproven installation err = %v, want ErrForbidden", err)
	}
	if len(reject.Store.(*fakeStore).conns) != 0 {
		t.Error("a failed installation-admin proof must not persist a connection")
	}

	// Verifier accepts (the user administers installation 42) — records it and
	// forwards the exact code + installation id to the verifier.
	fv := &fakeVerifier{ok: true}
	accept := &Service{
		Base:     &core.Base{Namespace: "default"},
		GitHub:   &fakeClient{login: "octo"},
		Store:    newFakeStore(),
		Verifier: fv,
	}
	if _, err := accept.connectFromCallback(ctx, seedConnectTxn(t, accept, "tea-a", testCallerSubject), 42, "usercode"); err != nil {
		t.Fatalf("proven installation connect: %v", err)
	}
	if a, _ := accept.Store.(*fakeStore).firstFor("tea-a"); a.InstallationID != 42 {
		t.Error("proven installation must persist the connection")
	}
	if fv.gotCode != "usercode" || fv.gotID != 42 {
		t.Errorf("verifier saw code=%q id=%d, want usercode/42", fv.gotCode, fv.gotID)
	}
	if _, err := accept.connectFromCallback(ctx, seedConnectTxn(t, accept, "tea-a", testCallerSubject), 42, ""); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("missing OAuth code err = %v, want ErrBadRequest", err)
	}

	// No verifier wired => binding fails closed even if GitHub can look up the
	// installation. App-level visibility is not proof of the user's authority.
	noVerify := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{login: "octo"}, Store: newFakeStore()}
	if _, err := noVerify.connectFromCallback(ctx, seedConnectTxn(t, noVerify, "tea-a", testCallerSubject), 42, "usercode"); !errors.Is(err, core.ErrGitHubUnavailable) {
		t.Fatalf("verifier-unwired callback err = %v, want ErrGitHubUnavailable", err)
	}
	if len(noVerify.Store.(*fakeStore).conns) != 0 {
		t.Error("verifier-unwired callback must not persist a connection")
	}
}

// TestResolveCommit covers w9/001 + w4/m108 t004: the deploy path's commit
// resolution — connected repo => the ref's resolved SHA+message; public
// github.com with no installation => unauthenticated lookup; every "nothing
// to resolve" shape (GitHub off, private/unknown, unparseable URL)
// => (false, nil), never an error a caller might mistake for a deploy-
// blocking failure on the public path.
func TestResolveCommit(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	ctx := context.Background()

	cl := &fakeClient{token: "ghs_fresh", commit: Commit{SHA: "abc1234def", Message: "fix: header"}}
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: st}
	c, ok, err := svc.DeployCommitSource().ResolveCommit(ctx, "default", "https://github.com/octo/app", "main")
	if err != nil || !ok || c.Hash != "abc1234def" || c.Message != "fix: header" {
		t.Fatalf("resolveCommit = %+v,%v,%v, want the resolved commit", c, ok, err)
	}
	// The lookup authenticates with the freshly minted installation token.
	if len(cl.gotCommitRef) != 4 || cl.gotCommitRef[0] != "ghs_fresh" || cl.gotCommitRef[3] != "main" {
		t.Errorf("GetCommit called with %v, want the minted token + the ref", cl.gotCommitRef)
	}

	// A repo out of the grant (GitHub 404) => (false, nil): nothing to resolve.
	bad := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", commitErr: &APIError{Status: 404}}, Store: st}
	if _, ok, err := bad.resolveCommit(ctx, "default", "https://github.com/octo/app", "gone"); ok || err != nil {
		t.Errorf("status 404: want (false, nil), got ok=%v err=%v", ok, err)
	}
	// No such ref in a repository GitHub shows => store.ErrCommitNotFound,
	// which refuses a deploy of that commit (w8/280). GitHub's other 422s say
	// nothing about the commit and stay failures.
	unknown := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", commitErr: noCommitFound}, Store: st}
	if _, ok, err := unknown.resolveCommit(ctx, "default", "https://github.com/octo/app", "0123456"); ok || !errors.Is(err, store.ErrCommitNotFound) {
		t.Errorf("no commit found: want store.ErrCommitNotFound, got ok=%v err=%v", ok, err)
	}
	slow := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", commitErr: diffTooLong}, Store: st}
	if _, ok, err := slow.resolveCommit(ctx, "default", "https://github.com/octo/app", "0123456"); ok || err == nil || errors.Is(err, store.ErrCommitNotFound) {
		t.Errorf("a 422 about the diff: want a plain failure, got ok=%v err=%v", ok, err)
	}

	// A real GitHub failure on the installation path surfaces as an error (the
	// caller decides it's best-effort, not this seam).
	down := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", commitErr: &APIError{Status: 500}}, Store: st}
	if _, _, err := down.resolveCommit(ctx, "default", "https://github.com/octo/app", "main"); err == nil {
		t.Error("a 500 from GitHub must surface an error")
	}

	// Nothing to resolve: github off, unparseable URL, empty ref.
	off := &Service{Base: &core.Base{Namespace: "default"}}
	if _, ok, err := off.resolveCommit(ctx, "default", "https://github.com/octo/app", "main"); ok || err != nil {
		t.Errorf("github off = ok=%v err=%v, want (false, nil)", ok, err)
	}
	if _, ok, err := svc.resolveCommit(ctx, "default", "not-a-url", "main"); ok || err != nil {
		t.Errorf("unparseable repo = ok=%v err=%v, want (false, nil)", ok, err)
	}
	// Another host resolves anonymously, never through the matching GitHub account.
	svc.publicGitHTTPClient = missingPublicGitClient()
	githubCalls := cl.getCommitCalls
	if _, ok, err := svc.resolveCommit(ctx, "default", "https://gitlab.com/octo/app", "main"); ok || err != nil {
		t.Errorf("gitlab repo = ok=%v err=%v, want (false, nil)", ok, err)
	}
	if cl.getCommitCalls != githubCalls {
		t.Error("non-GitHub repository used GitHub GetCommit")
	}
	if _, ok, err := svc.resolveCommit(ctx, "default", "https://github.com/octo/app", ""); ok || err != nil {
		t.Errorf("empty ref = ok=%v err=%v, want (false, nil)", ok, err)
	}
}

// TestResolveCommitPublicFallback covers w4/m108 t004: no App installation for
// the owner falls back to unauthenticated github.com commit resolve. Public
// success stamps hash+message; private/unknown/provider-failure
// each stay ok=false with no fabricated commit; results are cached per
// (repo, ref).
// GitHub's two 422s for GET /repos/{o}/{r}/commits/{ref}: the ref has no
// commit, and a real commit whose diff it gave up on.
var (
	noCommitFound = &APIError{Status: 422, Body: `{"message":"No commit found for SHA: 0123456","status":"422"}`}
	diffTooLong   = &APIError{Status: 422, Body: `{"message":"Sorry, this diff is taking too long to generate.","status":"422"}`}
)

func TestResolveCommitPublicFallback(t *testing.T) {
	ctx := context.Background()
	pub := Commit{SHA: "pubsha012345", Message: "chore: public tip"}

	t.Run("public success", func(t *testing.T) {
		cl := &fakeClient{commit: pub}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
		c, ok, err := svc.DeployCommitSource().ResolveCommit(ctx, "default", "https://github.com/render-examples/express-hello-world", "main")
		if err != nil || !ok || c.Hash != pub.SHA || c.Message != pub.Message {
			t.Fatalf("public resolve = %+v,%v,%v, want %+v", c, ok, err, pub)
		}
		if len(cl.gotCommitRef) != 4 || cl.gotCommitRef[0] != "" {
			t.Errorf("GetCommit auth = %v, want empty token (unauthenticated)", cl.gotCommitRef)
		}
	})

	// w5/152: the tip the lookup returns pins the build, and it was memoized
	// for five minutes, so a create or deploy right after a push built the
	// commit from before it. A hit now lasts only a burst of lookups, while a
	// refused lookup, which leaves the build on the branch, is not re-asked
	// inside its longer window.
	t.Run("a pushed tip pins the next build within seconds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cl := &fakeClient{commit: Commit{SHA: "before-push"}}
			svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
			url := "https://github.com/render-examples/express-hello-world"
			if c, _, _ := svc.resolveCommit(ctx, "default", url, "main"); c.Hash != "before-push" {
				t.Fatalf("first resolve = %q, want the tip before the push", c.Hash)
			}
			cl.commit = Commit{SHA: "after-push"}
			time.Sleep(15 * time.Second)
			if c, _, _ := svc.resolveCommit(ctx, "default", url, "main"); c.Hash != "after-push" {
				t.Fatalf("15s after a push the build pins %q, want the pushed tip", c.Hash)
			}
		})
	})

	t.Run("a refused lookup is not re-asked inside its window", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cl := &fakeClient{commitErr: &APIError{Status: 429}}
			svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
			for range 2 {
				if c, ok, err := svc.resolveCommit(ctx, "default", "https://github.com/render-examples/express-hello-world", "main"); ok || err != nil || c.Hash != "" {
					t.Fatalf("refused lookup = %+v,%v,%v, want the build left unpinned", c, ok, err)
				}
				time.Sleep(15 * time.Second)
			}
			if cl.getCommitCalls != 1 {
				t.Fatalf("GetCommit calls = %d, want 1 inside the refusal's window", cl.getCommitCalls)
			}
		})
	})

	// w8/280: GitHub answers 422 "No commit found" for a commit a public
	// repository does not have; a private or missing repository is 404 and
	// stays a plain miss, as does a 422 about something else. The answer is
	// cached briefly, so a retried mistyped SHA does not spend the quota.
	t.Run("a public repository without the commit", func(t *testing.T) {
		cl := &fakeClient{commitErr: noCommitFound}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
		url := "https://github.com/render-examples/express-hello-world"
		for range 2 {
			if _, ok, err := svc.resolveCommit(ctx, "default", url, "0123456"); ok || !errors.Is(err, store.ErrCommitNotFound) {
				t.Fatalf("no commit found = ok=%v err=%v, want store.ErrCommitNotFound", ok, err)
			}
		}
		if cl.getCommitCalls != 1 {
			t.Errorf("GetCommit ran %d times for a repeated unknown SHA, want 1 (cached)", cl.getCommitCalls)
		}
		for _, apiErr := range []*APIError{{Status: 404}, diffTooLong} {
			miss := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{commitErr: apiErr}, Store: newFakeStore()}
			if _, ok, err := miss.resolveCommit(ctx, "default", url, "0123456"); ok || err != nil {
				t.Errorf("%+v = ok=%v err=%v, want a plain miss", apiErr, ok, err)
			}
		}
	})

	t.Run("caches per repo ref", func(t *testing.T) {
		cl := &fakeClient{commit: pub}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
		url := "https://github.com/render-examples/express-hello-world"
		for i := 0; i < 3; i++ {
			if _, ok, err := svc.resolveCommit(ctx, "default", url, "main"); !ok || err != nil {
				t.Fatalf("call %d: ok=%v err=%v", i, ok, err)
			}
		}
		if cl.getCommitCalls != 1 {
			t.Errorf("GetCommit calls = %d, want 1 (cached)", cl.getCommitCalls)
		}
	})

	t.Run("private or missing is not an oracle", func(t *testing.T) {
		for _, status := range []int{404, 403} {
			cl := &fakeClient{commitErr: &APIError{Status: status}}
			svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
			c, ok, err := svc.resolveCommit(ctx, "default", "https://github.com/someone/private-app", "main")
			if ok || err != nil || c.Hash != "" {
				t.Errorf("status %d: want (zero,false,nil), got %+v,%v,%v", status, c, ok, err)
			}
		}
	})

	// GitHub's 422 for a public repository is its answer that the ref does
	// not exist there (w8/280), not a failure to look.
	t.Run("unknown ref", func(t *testing.T) {
		cl := &fakeClient{commitErr: noCommitFound}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
		c, ok, err := svc.resolveCommit(ctx, "default", "https://github.com/render-examples/express-hello-world", "no-such-branch")
		if ok || !errors.Is(err, store.ErrCommitNotFound) || c.Hash != "" {
			t.Fatalf("unknown ref = %+v,%v,%v, want (zero,false,store.ErrCommitNotFound)", c, ok, err)
		}
	})

	t.Run("non-github url", func(t *testing.T) {
		cl := &fakeClient{commit: pub}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore(), publicGitHTTPClient: missingPublicGitClient()}
		c, ok, err := svc.resolveCommit(ctx, "default", "https://gitlab.com/acme/app", "main")
		if ok || err != nil || c.Hash != "" {
			t.Fatalf("non-github = %+v,%v,%v, want (zero,false,nil)", c, ok, err)
		}
		if cl.getCommitCalls != 0 {
			t.Errorf("GetCommit calls = %d, want 0 for non-github.com", cl.getCommitCalls)
		}
	})

	t.Run("provider failure stays ok false", func(t *testing.T) {
		cl := &fakeClient{commitErr: &APIError{Status: 500}}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: newFakeStore()}
		c, ok, err := svc.resolveCommit(ctx, "default", "https://github.com/render-examples/express-hello-world", "main")
		if ok || err != nil || c.Hash != "" {
			t.Fatalf("provider failure = %+v,%v,%v, want (zero,false,nil)", c, ok, err)
		}
	})
}

// --- w8/m36 t002/t007: resolve-then-read at one immutable commit ---

const (
	testCommitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testCommitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func newBlueprintSourceService(fc *fakeClient) *Service {
	// The public-repo fallback (w8/m150) never reaches the network in a test.
	offline := &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("test: no network")
	})}
	return &Service{Base: &core.Base{Namespace: "default"}, GitHub: fc, Store: newFakeStore(), publicGitHTTPClient: offline}
}

// A branch advancing between resolution and fetch cannot change the manifest
// read at the reported commit: the content ref is the resolved SHA, and the
// bytes served are exactly that revision's.
func TestBlueprintFetchPinsImmutableCommit(t *testing.T) {
	fc := &fakeClient{
		commitSHA: testCommitA,
		fileByRef: map[string]string{
			testCommitA: "content-at-A",
			"main":      "content-at-moving-tip",
		},
	}
	svc := newBlueprintSourceService(fc)
	ctx := context.Background()
	f := svc.BlueprintFileFetcher()

	sha, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/a/app", "main")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if sha != testCommitA {
		t.Fatalf("resolved commit = %q, want %q", sha, testCommitA)
	}
	// The branch advances before the content read.
	fc.commitSHA = testCommitB
	contents, err := f.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/a/app", sha, "render.yaml")
	if err != nil {
		t.Fatalf("fetch at commit: %v", err)
	}
	if contents != "content-at-A" {
		t.Fatalf("contents = %q, want the resolved revision's bytes", contents)
	}
	if got := fc.gotFileRef; len(got) != 2 || got[0] != "render.yaml" || got[1] != testCommitA {
		t.Fatalf("content read ref = %v, want [render.yaml %s]", got, testCommitA)
	}
}

// Commit lookup failure, an empty commit ID, and a malformed commit ID are
// actionable errors — and a branch name can never stand in for a commit.
func TestBlueprintResolveFailureIsActionable(t *testing.T) {
	ctx := context.Background()
	fc := &fakeClient{commitSHAErr: errors.New("github: get branch: connection reset")}
	svc := newBlueprintSourceService(fc)
	f := svc.BlueprintFileFetcher()
	if _, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/a/app", "main"); err == nil {
		t.Fatal("commit lookup failure: want error, got success")
	}

	for _, tc := range []struct {
		name   string
		commit string
	}{
		{"empty", ""},
		{"branch name", "main"},
		{"blob-shaped garbage", "not-a-sha"},
	} {
		t.Run("resolve/"+tc.name, func(t *testing.T) {
			fc := &fakeClient{commitSHA: tc.commit}
			f := newBlueprintSourceService(fc).BlueprintFileFetcher()
			if _, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/a/app", "main"); err == nil {
				t.Fatalf("resolve(%q): want error, got fabricated provenance", tc.commit)
			}
		})
		t.Run("fetch/"+tc.name, func(t *testing.T) {
			f := newBlueprintSourceService(&fakeClient{}).BlueprintFileFetcher()
			if _, err := f.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/a/app", tc.commit, "render.yaml"); err == nil {
				t.Fatalf("fetch(%q): want refusal, got success", tc.commit)
			}
		})
	}
}

// No blob-SHA-as-commit fallback remains: when HEAD resolution fails the whole
// fetch fails, even though content is available.
func TestBlueprintFetchHasNoBlobSHAFallback(t *testing.T) {
	fc := &fakeClient{commitSHAErr: errors.New("boom"), fileContents: "usable-bytes"}
	svc := newBlueprintSourceService(fc)
	ctx := context.Background()
	f := svc.BlueprintFileFetcher()
	if _, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/a/app", "main"); err == nil {
		t.Fatal("failed resolution: want error, got a fallback commit")
	}
	if fc.resolveCalls != 1 {
		t.Fatalf("resolve calls = %d, want exactly 1 pinned resolution", fc.resolveCalls)
	}
}

func TestAuthzDenyAllForbidsEveryVerb(t *testing.T) {
	deny := allowChecker{}
	svc := &Service{Base: &core.Base{Namespace: "default", Authz: deny}, GitHub: &fakeClient{}, Store: newFakeStore()}
	ctx := withIdentity(context.Background())
	if _, err := svc.StartConnect(ctx, ""); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("start connect = %v", err)
	}
	if _, err := svc.GetConnection(ctx, ""); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("get = %v", err)
	}
	if _, err := svc.ListRepos(ctx, ""); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("list = %v", err)
	}
	if err := svc.Disconnect(ctx, "", 0); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("disconnect = %v", err)
	}
}
