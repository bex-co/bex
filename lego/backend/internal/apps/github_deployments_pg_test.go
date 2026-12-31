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
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deploymentsGitHub is GitHub as the pass sees it: what it holds, and what it
// answers instead when a test says so.
type deploymentsGitHub struct {
	mu   sync.Mutex
	now  func() time.Time
	next int64
	// held are the deployments, oldest first.
	held []*heldDeployment
	// head is the branch head AdvertisedCommit names.
	head  string
	mints int
	// fail, by call ("mint", "create", "status"), is answered instead.
	fail map[string]error
	// lost makes the next create succeed at GitHub and its answer not arrive.
	lost bool
	// hang keeps every call until its context ends.
	hang bool
}

type heldDeployment struct {
	github.Deployment
	repo, environment string
	statuses          []github.DeploymentStatus
}

func (d *heldDeployment) states() string {
	var out []string
	for _, s := range d.statuses {
		out = append(out, s.State)
	}
	return strings.Join(out, " ")
}

func (f *deploymentsGitHub) answer(ctx context.Context, call string) error {
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fail[call]
}

func (f *deploymentsGitHub) MintDeploymentsToken(ctx context.Context, _ int64, repository string) (string, error) {
	f.mu.Lock()
	f.mints++
	f.mu.Unlock()
	return "write-" + repository, f.answer(ctx, "mint")
}

func (f *deploymentsGitHub) MintRepositoryReadToken(ctx context.Context, _ int64, repository string) (github.InstallationToken, error) {
	return github.InstallationToken{Token: "read-" + repository}, f.answer(ctx, "read")
}

func (f *deploymentsGitHub) AdvertisedCommit(ctx context.Context, token, _, repo, _ string) (string, error) {
	if token != "read-"+repo {
		return "", errors.New("the head is read with the read token")
	}
	return f.head, f.answer(ctx, "head")
}

func (f *deploymentsGitHub) CreateDeployment(ctx context.Context, token, owner, repo, ref, environment string) (github.Deployment, error) {
	if err := f.answer(ctx, "create"); err != nil {
		return github.Deployment{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if token != "write-"+repo {
		return github.Deployment{}, errors.New("the wrong token")
	}
	f.next++
	d := &heldDeployment{repo: owner + "/" + repo, environment: environment,
		Deployment: github.Deployment{ID: f.next, Ref: ref, CreatedAt: f.now()}}
	f.held = append(f.held, d)
	if f.lost {
		f.lost = false
		return github.Deployment{}, errors.New("connection reset by peer")
	}
	return d.Deployment, nil
}

func (f *deploymentsGitHub) CreateDeploymentStatus(ctx context.Context, _, _, _ string, id int64, status github.DeploymentStatus) error {
	if err := f.answer(ctx, "status"); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.held {
		if d.ID == id {
			d.statuses = append(d.statuses, status)
			return nil
		}
	}
	return &github.APIError{Status: http.StatusNotFound}
}

func (f *deploymentsGitHub) AppDeployments(ctx context.Context, _, owner, repo, environment string) ([]github.Deployment, error) {
	if err := f.answer(ctx, "list"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []github.Deployment
	for _, d := range slices.Backward(f.held) {
		if d.repo == owner+"/"+repo && d.environment == environment {
			out = append(out, d.Deployment)
		}
	}
	return out, nil
}

// deploymentsFixture is a workspace whose Blueprint, in a repository of its
// GitHub connection, runs a web service, over real PostgreSQL.
type deploymentsFixture struct {
	t       *testing.T
	ctx     context.Context
	st      *store.PGStore
	pool    *pgxpool.Pool
	svc     *Service
	gh      *deploymentsGitHub
	pass    *GitHubDeployments
	ws, bp  string
	repo    string // owner/name of the Blueprint's repository
	service store.App
	ahead   time.Duration // how far the pass's clock runs ahead
	gen     int64
}

const deploymentsManifest = `services:
  - name: web
    type: web
    runtime: node
    buildCommand: npm ci
    startCommand: npm start
    plan: free
`

func newDeploymentsFixture(t *testing.T, manifest string) *deploymentsFixture {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f := &deploymentsFixture{t: t, st: store.NewPGStore(pool), pool: pool, gen: 100}
	owner := "acme-" + id.New(id.Owner)
	ws, err := f.st.CreateWorkspace(ctx, owner, store.PlanHobby, owner)
	if err != nil {
		t.Fatal(err)
	}
	f.ws, f.repo = ws.ID, owner+"/shop"
	t.Cleanup(func() { _ = f.st.DeleteTenant(ctx, ws.ID) })
	if _, err := f.st.BindGitConnection(ctx, store.GitConnection{WorkspaceID: ws.ID, InstallationID: time.Now().UnixNano(), AccountLogin: owner}, 0, 0); err != nil {
		t.Fatal(err)
	}
	bp, err := f.st.UpsertBlueprint(ctx, store.Blueprint{TenantID: ws.ID, Name: "shop", Repo: "https://github.com/" + f.repo, Branch: "main",
		Path: CanonicalBlueprintFilename, Status: store.BlueprintStatusInSync, Manifest: "services: []\n"})
	if err != nil {
		t.Fatal(err)
	}
	f.bp = bp.ID
	f.svc = &Service{
		Base:  &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"owner": ws.ID}},
		Store: f.st, Blueprints: f.st, DomainTraffic: allowDomainTraffic{}, BaseDomain: "onbex.co",
		Metadata: resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"},
	}
	f.ctx = core.WithIdentity(ctx, core.Identity{Subject: "owner", Method: "session"})
	if manifest != "" {
		if _, err := f.svc.SyncBlueprint(f.ctx, bp.ID, ws.ID, manifest, "", nil); err != nil {
			t.Fatalf("sync: %v", err)
		}
		f.follow("web")
	}
	now := func() time.Time { return time.Now().Add(f.ahead) }
	f.gh = &deploymentsGitHub{now: now, head: sha('a'), fail: map[string]error{}}
	f.pass = &GitHubDeployments{GitHub: f.gh, Store: f.st, Apps: f.svc, Now: now}
	return f
}

// follow makes name the service the fixture deploys. The deploy its create
// opened ended before the pass begins to look.
func (f *deploymentsFixture) follow(name string) {
	f.t.Helper()
	all, err := f.st.ListApps(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, a := range all {
		if a.TenantID == f.ws && a.Name == name {
			f.service = a
		}
	}
	if f.service.ID == "" {
		f.t.Fatalf("no service %s", name)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE deploys SET status = 'canceled', finished_at = now() - interval '2 hours' WHERE app_id = $1`, f.service.ID); err != nil {
		f.t.Fatal(err)
	}
}

// deploy opens a deploy of commit and starts it.
func (f *deploymentsFixture) deploy(commit string) string {
	f.t.Helper()
	f.gen++
	d, err := f.st.CreateDeploy(f.ctx, f.service.ID, store.TriggerNewCommit, "", f.gen, store.CommitInfo{Hash: commit}, "")
	if err != nil {
		f.t.Fatal(err)
	}
	f.to(d.ID, store.DeployBuildInProgress)
	return d.ID
}

func (f *deploymentsFixture) to(deployID, status string) {
	f.t.Helper()
	if ok, err := f.st.TransitionDeploy(f.ctx, deployID, status, store.RanImage{}, "", "", "", nil); err != nil || !ok {
		f.t.Fatalf("%s to %s = %v, %v", deployID, status, ok, err)
	}
}

func (f *deploymentsFixture) rename(shown string) {
	f.t.Helper()
	if err := f.st.SetAppDisplayName(f.ctx, f.service.ID, shown); err != nil {
		f.t.Fatal(err)
	}
}

func (f *deploymentsFixture) run() {
	f.t.Helper()
	if err := f.pass.pass(f.ctx); err != nil {
		f.t.Fatal(err)
	}
}

// wants checks what GitHub holds: each deployment's states, oldest first.
func (f *deploymentsFixture) wants(when string, states ...string) {
	f.t.Helper()
	var got []string
	for _, d := range f.gh.held {
		got = append(got, d.states())
	}
	if !slices.Equal(got, states) {
		f.t.Fatalf("%s: GitHub holds %q, want %q", when, got, states)
	}
}

// gaveUp is why deployID's record was given up, "" for one that was not.
func (f *deploymentsFixture) gaveUp(deployID string) string {
	f.t.Helper()
	var reason string
	if err := f.pool.QueryRow(f.ctx, `SELECT gave_up FROM github_deployments WHERE deploy_id = $1 AND (closed_at IS NOT NULL OR gave_up = '')`, deployID).Scan(&reason); err != nil {
		f.t.Fatalf("record of %s: %v", deployID, err)
	}
	return reason
}

func TestPGGitHubDeploymentFollowsItsDeploy(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.run()
	f.wants("before any deploy")

	first := f.deploy(sha('a'))
	f.run()
	f.run() // nothing new, nothing written
	f.wants("a running deploy", "in_progress")
	record := f.gh.held[0]
	page := "https://dashboard.bex.co/web/" + f.service.ID + "/deploys/" + first
	address := "https://" + f.service.Slug + ".onbex.co"
	if record.repo != f.repo || record.environment != "main - web" || record.Ref != "main" ||
		record.statuses[0] != (github.DeploymentStatus{State: "in_progress", LogURL: page, EnvironmentURL: address}) {
		t.Fatalf("record = %+v", record)
	}
	f.to(first, store.DeployLive)
	f.run()
	f.wants("live", "in_progress success")
	if record.statuses[1] != (github.DeploymentStatus{State: "success", LogURL: page, EnvironmentURL: address}) {
		t.Fatalf("success = %+v", record.statuses[1])
	}

	failed := f.deploy(sha('b'))
	f.gh.head = sha('b')
	f.run()
	f.to(failed, store.DeployBuildFailed)
	f.run()
	f.wants("a failed build", "in_progress success", "in_progress failure")

	// Superseded while it builds: canceled as the newer deploy opens.
	superseded := f.deploy(sha('b'))
	f.run()
	f.to(superseded, store.DeployCanceled)
	newest := f.deploy(sha('b'))
	f.run()
	f.wants("superseded while it builds", "in_progress success", "in_progress failure", "in_progress inactive", "in_progress")
	if got := f.gh.held[2].statuses[1]; got.LogURL == "" || got.EnvironmentURL == "" {
		t.Fatalf("a canceled deploy still links its page and address: %+v", got)
	}
	f.to(newest, store.DeployLive)
	f.run()
	f.run()
	f.wants("the next good one", "in_progress success", "in_progress failure", "in_progress inactive", "in_progress success")
	if f.gh.held[3].ID == record.ID {
		t.Fatal("each deploy has a record of its own, one of the same commit too")
	}
}

// The record names the branch, as Render's does, while the deploy's commit is
// its head, and the commit otherwise: a rollback must not read as a deploy of
// the head.
func TestPGGitHubDeploymentNamesTheDeployedCommit(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	refs := func() (out []string) {
		for _, d := range f.gh.held {
			out = append(out, d.Ref)
		}
		return out
	}
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.run()
	f.to(f.deploy(sha('0')), store.DeployLive)
	f.run()
	f.gh.fail["head"] = errors.New("GitHub does not say")
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.run()
	if got, want := refs(), []string{"main", sha('0'), sha('a')}; !slices.Equal(got, want) {
		t.Fatalf("refs = %q, want %q", got, want)
	}
}

// stopsOnce drops the first save that when picks, as a bex-api that stops
// between GitHub's answer and the write.
type stopsOnce struct {
	GitHubDeploymentStore
	when    func(row *store.GitHubDeployment, closed bool) bool
	stopped bool
}

func (s *stopsOnce) SaveGitHubDeployment(ctx context.Context, row *store.GitHubDeployment, next time.Time, closed bool) (bool, error) {
	if !s.stopped && s.when(row, closed) {
		s.stopped = true
		return false, nil
	}
	return s.GitHubDeploymentStore.SaveGitHubDeployment(ctx, row, next, closed)
}

func (f *deploymentsFixture) stopAt(when func(row *store.GitHubDeployment, closed bool) bool) {
	f.pass.Store = &stopsOnce{GitHubDeploymentStore: f.st, when: when}
}

func TestPGGitHubDeploymentIsCreatedOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		lose func(*deploymentsFixture)
		wait time.Duration
	}{
		{"bex-api stops before it stores the id", func(f *deploymentsFixture) {
			f.stopAt(func(row *store.GitHubDeployment, _ bool) bool { return row.GitHubID != 0 })
		}, gitHubDeploymentLease},
		{"GitHub's answer is lost", func(f *deploymentsFixture) { f.gh.lost = true }, gitHubDeploymentRetry},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeploymentsFixture(t, deploymentsManifest)
			// An older record of the same environment, whose id is known.
			f.to(f.deploy(sha('a')), store.DeployLive)
			f.run()
			deploy := f.deploy(sha('a'))
			tc.lose(f)
			f.run()
			f.wants("the id is lost", "in_progress success", "")
			f.run()
			f.wants("before the retry is due", "in_progress success", "")
			f.rename("Shop Front") // what GitHub was first asked still finds it
			f.ahead += tc.wait + time.Second
			f.run()
			f.wants("taken up again", "in_progress success", "in_progress")
			f.to(deploy, store.DeployLive)
			f.run()
			f.wants("live", "in_progress success", "in_progress success")
		})
	}
}

// A bex-api that stops after GitHub took the end does not tell it again.
func TestPGGitHubDeploymentIsToldItsEndOnce(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.stopAt(func(_ *store.GitHubDeployment, closed bool) bool { return closed })
	f.run()
	f.ahead += gitHubDeploymentLease + time.Second
	f.run()
	f.wants("taken up again", "in_progress success")
}

// Every bex-api replica passes at once.
func TestPGGitHubDeploymentIsOneReplicasAtATime(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.to(f.deploy(sha('a')), store.DeployLive)
	var replicas sync.WaitGroup
	for range 4 {
		replicas.Go(func() {
			if err := (&GitHubDeployments{GitHub: f.gh, Store: f.st, Apps: f.svc}).pass(f.ctx); err != nil {
				t.Error(err)
			}
		})
	}
	replicas.Wait()
	f.wants("four replicas", "in_progress success")
}

// GitHub that never answers holds the record up, never the deploy.
func TestPGGitHubDeploymentNeverHoldsADeployUp(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.gh.hang = true
	deploy := f.deploy(sha('a'))
	passCtx, stop := context.WithCancel(f.ctx)
	var pass sync.WaitGroup
	pass.Go(func() { _ = f.pass.pass(passCtx) })
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		f.gh.mu.Lock()
		waiting := f.gh.mints > 0
		f.gh.mu.Unlock()
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the pass never asked GitHub")
		}
	}
	started := time.Now()
	for _, status := range []string{store.DeployUpdateInProgress, store.DeployLive} {
		f.to(deploy, status)
	}
	next := f.deploy(sha('b'))
	f.to(next, store.DeployLive)
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("two deploys took %s while GitHub hung", took)
	}
	stop()
	pass.Wait()
	// Once GitHub answers, both records are written, in the deploys' order.
	// The first deploy is not the live one by then.
	f.gh.hang = false
	f.ahead += gitHubDeploymentLease + time.Second
	f.run()
	f.wants("GitHub is back", "in_progress inactive", "in_progress success")
}

// An installation without the permission is asked once in ten minutes, and its
// deploys are left alone.
func TestPGGitHubDeploymentWithoutThePermission(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.gh.fail["mint"] = github.ErrDeploymentsNotGranted
	first := f.deploy(sha('a'))
	f.run()
	f.to(first, store.DeployLive)
	second := f.deploy(sha('a'))
	f.run()
	f.run()
	f.wants("not granted")
	if f.gh.mints != 1 {
		t.Fatalf("GitHub was asked %d times, want once", f.gh.mints)
	}
	for _, d := range []string{first, second} {
		if got := f.gaveUp(d); got != string(noRecordNotGranted) {
			t.Errorf("%s gave up as %q", d, got)
		}
	}
	// The owner approves: the next deploys get records, the past ones none.
	delete(f.gh.fail, "mint")
	f.to(second, store.DeployLive)
	f.ahead += gitHubRefusalTTL
	f.deploy(sha('a'))
	f.run()
	f.wants("granted", "in_progress")
}

func TestPGGitHubDeploymentGivesUpQuietly(t *testing.T) {
	gone := &github.APIError{Status: http.StatusNotFound}
	for _, tc := range []struct {
		name   string
		break_ func(*deploymentsFixture)
		reason gaveUp
	}{
		{"the repository is gone", func(f *deploymentsFixture) { f.gh.fail["create"] = gone }, noRecordRefused},
		{"the installation is gone", func(f *deploymentsFixture) { f.gh.fail["mint"] = gone }, noRecordRefused},
		{"the workspace disconnected the account", func(f *deploymentsFixture) {
			if _, err := f.pool.Exec(f.ctx, `DELETE FROM git_connections WHERE workspace_id = $1`, f.ws); err != nil {
				f.t.Fatal(err)
			}
		}, noRecordNoConnection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeploymentsFixture(t, deploymentsManifest)
			tc.break_(f)
			deploy := f.deploy(sha('a'))
			f.run()
			if got := f.gaveUp(deploy); got != string(tc.reason) {
				t.Fatalf("gave up as %q, want %q", got, tc.reason)
			}
			f.gh.fail = map[string]error{}
			f.ahead += 24 * time.Hour
			f.to(deploy, store.DeployLive)
			f.run()
			f.wants("given up for good")
		})
	}
}

// A rate limit is waited out, a failure retried less and less often, and both
// only so many times.
func TestPGGitHubDeploymentRetries(t *testing.T) {
	t.Run("rate limit", func(t *testing.T) {
		f := newDeploymentsFixture(t, deploymentsManifest)
		f.gh.fail["create"] = &github.APIError{Status: http.StatusForbidden, RateLimited: true, RetryAfter: 600}
		f.deploy(sha('a'))
		f.run()
		f.gh.fail = map[string]error{}
		f.ahead += 9 * time.Minute
		f.run()
		f.wants("before GitHub's Retry-After")
		f.ahead += 2 * time.Minute
		f.run()
		f.wants("after it", "in_progress")
	})
	t.Run("outage", func(t *testing.T) {
		f := newDeploymentsFixture(t, deploymentsManifest)
		f.gh.fail["mint"] = &github.APIError{Status: http.StatusBadGateway}
		deploy := f.deploy(sha('a'))
		started := f.ahead
		for range 1000 {
			f.run()
			if f.gaveUp(deploy) != "" {
				break
			}
			f.ahead += time.Minute
		}
		if got := f.gaveUp(deploy); got != string(noRecordUnreachable) || f.gh.mints != maxGitHubDeploymentFailures {
			t.Fatalf("gave up as %q after %d attempts, want %q after %d", got, f.gh.mints, noRecordUnreachable, maxGitHubDeploymentFailures)
		}
		if took := f.ahead - started; took < 2*time.Hour || took > 4*time.Hour {
			t.Fatalf("gave up after %s, want about three hours", took)
		}
	})
}

// Only what a Blueprint manages has records.
func TestPGGitHubDeploymentIsABlueprintServices(t *testing.T) {
	f := newDeploymentsFixture(t, "")
	created, err := f.svc.Create(f.ctx, CreateRequest{Name: "web", Repo: "https://github.com/" + f.repo, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	f.follow(created.Name)
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.run()
	f.wants("a service of its own")
	var rows int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM github_deployments WHERE tenant_id = $1`, f.ws).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d, %v", rows, err)
	}

	// A claim alone reserves the name; the service is still nobody's.
	if err := f.st.ClaimBlueprintResource(f.ctx, f.ws, store.BlueprintClaimService, "web", f.bp, ""); err != nil {
		t.Fatal(err)
	}
	claimed := f.deploy(sha('a'))
	f.run()
	if got := f.gaveUp(claimed); got != string(noRecordNotInBlueprint) {
		t.Fatalf("a claimed name gave up as %q", got)
	}
	f.wants("a claimed name")
}

func TestPGGitHubDeploymentOfAServiceThatLeavesItsBlueprint(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	running := f.deploy(sha('a'))
	f.run()
	if err := f.svc.DisconnectBlueprint(f.ctx, f.bp, f.ws); err != nil {
		t.Fatal(err)
	}
	f.to(running, store.DeployLive)
	f.run()
	f.wants("the record it had gets its end", "in_progress success")
	f.to(f.deploy(sha('b')), store.DeployLive)
	f.run()
	f.wants("later deploys have none", "in_progress success")
}

// A deleted service's live record turns inactive, with no link to the page and
// the address that are gone; its older ones stay as they are.
func TestPGGitHubDeploymentOfADeletedService(t *testing.T) {
	f := newDeploymentsFixture(t, deploymentsManifest)
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.run()
	f.to(f.deploy(sha('a')), store.DeployLive)
	f.run()
	f.deploy(sha('a'))
	f.run()
	if err := f.pass.Store.PruneGitHubDeployments(f.ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := f.st.DeleteApp(f.ctx, f.service.ID); err != nil {
		t.Fatal(err)
	}
	f.run()
	f.run()
	f.wants("deleted", "in_progress success", "in_progress success inactive", "in_progress inactive")
	for _, d := range f.gh.held[1:] {
		if last := d.statuses[len(d.statuses)-1]; last.LogURL != "" || last.EnvironmentURL != "" {
			t.Errorf("a deleted service's record links %+v", last)
		}
	}
}

// Where the record goes, and what it calls the service.
func TestPGGitHubDeploymentIsInTheBlueprintsRepository(t *testing.T) {
	t.Run("a service that builds another repository", func(t *testing.T) {
		f := newDeploymentsFixture(t, deploymentsManifest+"    repo: https://github.com/elsewhere/web\n    branch: stable\n")
		f.to(f.deploy(sha('c')), store.DeployLive)
		f.run()
		f.wants("another repository", "in_progress success")
		if d := f.gh.held[0]; d.repo != f.repo || d.environment != "main - web" || d.Ref != "main" {
			t.Fatalf("record = %+v", d)
		}
	})
	t.Run("another branch, and a renamed service", func(t *testing.T) {
		f := newDeploymentsFixture(t, deploymentsManifest+"    branch: stable\n")
		f.rename("Shop Front")
		f.to(f.deploy(sha('a')), store.DeployLive)
		f.run()
		if d := f.gh.held[0]; d.environment != "stable - Shop Front" || d.Ref != "stable" {
			t.Fatalf("record = %+v", d)
		}
	})
}

func TestDeploymentEnd(t *testing.T) {
	want := map[string]string{
		"": "inactive", store.DeployCanceled: "inactive", store.DeployDeactivated: "inactive", store.DeployLive: "success",
		store.DeployBuildFailed: "failure", store.DeployPreDeployFailed: "failure", store.DeployUpdateFailed: "failure",
		store.DeployCreated: "", store.DeployQueued: "", store.DeployBuildInProgress: "",
		store.DeployPreDeployInProgress: "", store.DeployUpdateInProgress: "",
	}
	for status, state := range want {
		if got := deploymentEnd(status); got != state {
			t.Errorf("a %q deploy = %q, want %q", status, got, state)
		}
	}
}

func TestGitHubDeploymentBackoff(t *testing.T) {
	failure := errors.New("no answer")
	limited := func(after int) error {
		return fmt.Errorf("create: %w", &github.APIError{Status: 429, RateLimited: true, RetryAfter: after})
	}
	for _, tc := range []struct {
		failures int
		err      error
		want     time.Duration
	}{
		{1, failure, 15 * time.Second}, {2, failure, 30 * time.Second}, {8, failure, 32 * time.Minute}, {9, failure, time.Hour},
		{1, limited(300), 5 * time.Minute}, {9, limited(300), time.Hour}, {9, limited(7200), 2 * time.Hour},
	} {
		if got := gitHubDeploymentBackoff(tc.failures, tc.err); got != tc.want {
			t.Errorf("wait after %d (%v) = %s, want %s", tc.failures, tc.err, got, tc.want)
		}
	}
}

const databaseManifest = `databases:
  - name: orders
    plan: free
`

// sync applies manifest to the fixture's Blueprint.
func (f *deploymentsFixture) sync(manifest string) {
	f.t.Helper()
	if _, err := f.svc.SyncBlueprint(f.ctx, f.bp, f.ws, manifest, "", nil); err != nil {
		f.t.Fatalf("sync: %v", err)
	}
}

// database is the workspace's one database.
func (f *deploymentsFixture) database() *appv1alpha1.Database {
	f.t.Helper()
	var all appv1alpha1.DatabaseList
	if err := f.svc.Client.List(f.ctx, &all); err != nil || len(all.Items) != 1 {
		f.t.Fatalf("databases = %d, %v, want one", len(all.Items), err)
	}
	return &all.Items[0]
}

// observe records d as the control plane's reconciler sees it.
func (f *deploymentsFixture) observe(d *appv1alpha1.Database, availability string) {
	f.t.Helper()
	obs := store.ObservedDatastoreState{DatastoreID: d.Name, WorkspaceID: f.ws, Kind: store.DatastoreKindPostgres, At: time.Now(),
		Availability: availability, AvailabilityObserved: availability != ""}
	if obs.AvailabilityObserved {
		obs.ReadyTransitionAt = obs.At
	}
	if _, err := f.st.RecordObservedDatastoreState(f.ctx, obs); err != nil {
		f.t.Fatal(err)
	}
}

func (f *deploymentsFixture) deleteDatabase(d *appv1alpha1.Database) {
	f.t.Helper()
	if err := (&postgres.Service{Base: f.svc.Base, Retirements: f.st}).DeletePostgres(f.ctx, d.Name); err != nil {
		f.t.Fatal(err)
	}
}

// restart is a bex-api that starts anew.
func (f *deploymentsFixture) restart() {
	f.pass = &GitHubDeployments{GitHub: f.gh, Store: f.st, Apps: f.svc, Now: f.pass.Now}
}

// wantsNoDatabaseRecord checks that the workspace's database opened none.
func (f *deploymentsFixture) wantsNoDatabaseRecord() {
	f.t.Helper()
	var rows int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM github_deployments WHERE app_id = $1`, f.database().Name).Scan(&rows); err != nil || rows != 0 {
		f.t.Fatalf("rows = %d, %v, want none", rows, err)
	}
}

// A database a sync creates has one record for its whole life
// (w8-routine/602).
func TestPGGitHubDeploymentFollowsADatabase(t *testing.T) {
	f := newDeploymentsFixture(t, "")
	f.sync(databaseManifest)
	d := f.database()
	f.run()
	f.observe(d, "") // provisioning
	f.run()
	f.wants("created", "in_progress")
	record := f.gh.held[0]
	page := "https://dashboard.bex.co/d/" + d.Name
	if record.repo != f.repo || record.environment != "main - orders" || record.Ref != "main" ||
		record.statuses[0] != (github.DeploymentStatus{State: "in_progress", LogURL: page}) {
		t.Fatalf("record = %+v", record)
	}

	// A restart and another sync of the file, with a change to the database in
	// it, repeat nothing.
	f.restart()
	f.sync(strings.Replace(databaseManifest, "plan: free", "plan: basic-256mb", 1))
	if got := f.database().Spec.Plan; got != "basic-256mb" {
		t.Fatalf("plan = %q", got)
	}
	f.run()
	f.wants("restarted", "in_progress")

	f.observe(d, "healthy")
	f.run()
	f.wants("available", "in_progress success")
	if record.statuses[1] != (github.DeploymentStatus{State: "success", LogURL: page}) {
		t.Fatalf("success = %+v", record.statuses[1])
	}
	f.restart()
	f.observe(d, "unhealthy")
	f.observe(d, "healthy")
	f.sync(databaseManifest)
	f.run()
	f.wants("an outage is no deploy", "in_progress success")

	// Its object stays until the operator has torn the database down.
	finalize := func(finalizers ...string) {
		t.Helper()
		going := f.database()
		going.Finalizers = finalizers
		if err := f.svc.Client.Update(f.ctx, going); err != nil {
			t.Fatal(err)
		}
	}
	finalize("bex.co/test")
	f.deleteDatabase(d)
	f.run()
	f.wants("deleted", "in_progress success inactive")
	finalize()
	if record.statuses[2] != (github.DeploymentStatus{State: "inactive"}) {
		t.Fatalf("a deleted database links nothing: %+v", record.statuses[2])
	}
	f.restart()
	f.ahead += 24 * time.Hour
	f.run()
	f.wants("a day later", "in_progress success inactive")

	// The next sync creates it anew, under an id and a record of its own.
	f.sync(databaseManifest)
	f.run()
	f.wants("created again", "in_progress success inactive", "in_progress")
}

func TestPGGitHubDeploymentOfADatabaseIsCreatedOnce(t *testing.T) {
	f := newDeploymentsFixture(t, "")
	f.sync(databaseManifest)
	f.gh.lost = true
	f.run()
	f.restart()
	f.observe(f.database(), "healthy")
	f.ahead += gitHubDeploymentRetry + time.Second
	f.run()
	f.wants("GitHub's answer was lost", "in_progress success")
}

func TestPGGitHubDeploymentOfADatabaseDeletedEarly(t *testing.T) {
	f := newDeploymentsFixture(t, "")
	f.sync(databaseManifest)
	f.run()
	f.deleteDatabase(f.database())
	f.run()
	f.wants("before it was available", "in_progress inactive")

	f.sync(databaseManifest)
	d := f.database()
	f.deleteDatabase(d)
	f.run()
	f.wants("before its record", "in_progress inactive")
	if got := f.gaveUp(d.Name); got != string(noRecordServiceDeleted) {
		t.Fatalf("gave up as %q", got)
	}
}

// A delete is recorded before it runs, so one that failed leaves the record as
// it was, and the one that follows is still told.
func TestPGGitHubDeploymentOfADatabaseWhoseDeleteFailed(t *testing.T) {
	for _, tc := range []struct {
		name string
		then func(*deploymentsFixture)
	}{
		{"the next delete is soon", func(*deploymentsFixture) {}},
		{"the next delete is days later", func(f *deploymentsFixture) {
			if _, err := f.pool.Exec(f.ctx, `DELETE FROM usage_retired_resources WHERE workspace_id = $1`, f.ws); err != nil {
				f.t.Fatal(err)
			}
			f.ahead += gitHubDeletionRecheck
			f.run()
			f.wants("the failed delete is forgotten", "in_progress success")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeploymentsFixture(t, "")
			f.sync(databaseManifest)
			d := f.database()
			f.observe(d, "healthy")
			f.run()
			retired, _ := store.RetiredDatastoreFor(d)
			if err := f.st.RecordRetiredUsageResource(f.ctx, retired); err != nil {
				t.Fatal(err)
			}
			for range maxGitHubDeploymentFailures + 1 {
				f.run()
				f.ahead += gitHubDeletionRecheck
			}
			f.wants("the delete failed", "in_progress success")
			tc.then(f)
			f.deleteDatabase(d)
			f.ahead += gitHubDeletionRecheck
			f.run()
			f.wants("deleted", "in_progress success inactive")
		})
	}
}

// Only a database that a sync created, in a workspace GitHub is connected to,
// has a record.
func TestPGGitHubDeploymentIsOfADatabaseASyncCreated(t *testing.T) {
	t.Run("a database the Blueprint finds", func(t *testing.T) {
		f := newDeploymentsFixture(t, "")
		if _, err := (&postgres.Service{Base: f.svc.Base}).CreatePostgres(f.ctx, postgres.CreatePostgresRequest{Name: "orders", Plan: core.FreePlanID}); err != nil {
			t.Fatal(err)
		}
		f.sync(databaseManifest)
		if got := f.database().Labels[core.LabelBlueprint]; got != f.bp {
			t.Fatalf("the database is managed by %q, want %s", got, f.bp)
		}
		f.wantsNoDatabaseRecord()
	})
	t.Run("a file deployed with no Blueprint", func(t *testing.T) {
		f := newDeploymentsFixture(t, "")
		if _, err := f.svc.DeployStack(f.ctx, DeployRequest{Manifest: databaseManifest}); err != nil {
			t.Fatal(err)
		}
		f.wantsNoDatabaseRecord()
	})
	t.Run("no GitHub connection", func(t *testing.T) {
		f := newDeploymentsFixture(t, "")
		if _, err := f.pool.Exec(f.ctx, `DELETE FROM git_connections WHERE workspace_id = $1`, f.ws); err != nil {
			t.Fatal(err)
		}
		f.sync(databaseManifest)
		f.wantsNoDatabaseRecord()
	})
}

// A record that cannot be opened does not hold the sync up.
func TestPGGitHubDeploymentNeverFailsTheSyncOfADatabase(t *testing.T) {
	f := newDeploymentsFixture(t, "")
	f.svc.Blueprints = refusesRecords{f.svc.Blueprints}
	f.sync(databaseManifest)
	f.database()
}

type refusesRecords struct{ BlueprintStore }

func (refusesRecords) OpenDatabaseGitHubDeployment(context.Context, store.GitHubDeployment, time.Time) error {
	return errors.New("connection reset by peer")
}
