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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The reads behind Render's Deploy a specific commit picker (w2/m861).

const (
	pickerRepo   = "https://github.com/octo/app.git"
	pickerCommit = "0123456789abcdef0123456789abcdef01234567"
)

// fakeCommitSource is the github seam: it lists commits per branch and
// resolves refs, recording what it was asked.
type fakeCommitSource struct {
	commits    []store.CommitInfo
	listErr    error
	resolved   map[string]store.CommitInfo
	resolErr   error
	empty      bool
	listed     []string
	looked     []string
	emptyAsked int
}

func (f *fakeCommitSource) RepoEmpty(context.Context, string, string) (bool, error) {
	f.emptyAsked++
	return f.empty, nil
}

func (f *fakeCommitSource) RecentCommits(_ context.Context, workspaceID, repoURL, branch string, n int) ([]store.CommitInfo, error) {
	f.listed = append(f.listed, strings.Join([]string{workspaceID, repoURL, branch, strconv.Itoa(n)}, " "))
	return f.commits, f.listErr
}

func (f *fakeCommitSource) ResolveCommit(_ context.Context, _, _, ref string) (store.CommitInfo, bool, error) {
	f.looked = append(f.looked, ref)
	if f.resolErr != nil {
		return store.CommitInfo{}, false, f.resolErr
	}
	info, ok := f.resolved[ref]
	return info, ok, nil
}

func pickerApp(mutate func(*appv1alpha1.App)) *appv1alpha1.App {
	a := instanceTestApp()
	a.Labels[core.LabelTenant] = "tea-a"
	a.Spec.Image = ""
	a.Spec.Repo = pickerRepo
	a.Spec.Branch = "main"
	if mutate != nil {
		mutate(a)
	}
	return a
}

func pickerService(a *appv1alpha1.App, src *fakeCommitSource) *Service {
	svc := instanceService(a)
	svc.Commits, svc.CommitList = src, src
	return svc
}

func TestRepoCommitsListsTheBranchAsRenderShapesIt(t *testing.T) {
	src := &fakeCommitSource{commits: []store.CommitInfo{
		{Hash: pickerCommit, Message: "Fix the header\n\nLonger body"},
		{Hash: "fedcba9876543210fedcba9876543210fedcba98", Message: "Older"},
	}}
	got, err := pickerService(pickerApp(nil), src).RepoCommits(context.Background(), testServiceID, " feature/x ", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := core.GitCommit{ID: pickerCommit, ShortID: "0123456", Message: "Fix the header\n\nLonger body", URL: "https://github.com/octo/app/commit/" + pickerCommit}
	if len(got) != 2 || got[0] != want || got[1].ShortID != "fedcba9" {
		t.Fatalf("RepoCommits = %+v, want %+v first", got, want)
	}
	if len(src.listed) != 1 || src.listed[0] != "tea-a "+pickerRepo+" feature/x 10" {
		t.Fatalf("listed %v, want the service's workspace, repository and the trimmed branch", src.listed)
	}
}

func TestRepoCommitsRefusesWhatRenderOffersNoPickerFor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*appv1alpha1.App)
		want   string
	}{
		{"cron job", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob }, "not supported for cron jobs"},
		{"image", func(a *appv1alpha1.App) { a.Spec.Repo, a.Spec.Image = "", "nginx:1" }, "deploys an image"},
		{"build source link", func(a *appv1alpha1.App) {
			a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "carrier"}
		}, "deploy a specific build instead"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &fakeCommitSource{}
			svc := pickerService(pickerApp(tc.mutate), src)
			_, err := svc.RepoCommits(context.Background(), testServiceID, "main", 10)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("RepoCommits err = %v, want a refusal naming %q", err, tc.want)
			}
			if _, err := svc.RepoCommit(context.Background(), testServiceID, pickerCommit); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("RepoCommit err = %v, want a refusal naming %q", err, tc.want)
			}
			if len(src.listed)+len(src.looked) != 0 {
				t.Fatalf("read the repository for a refused service: %v %v", src.listed, src.looked)
			}
		})
	}
}

func TestRepoCommitsValidatesItsArguments(t *testing.T) {
	src := &fakeCommitSource{}
	svc := pickerService(pickerApp(nil), src)
	for _, tc := range []struct {
		branch string
		num    int
	}{{"main", 0}, {"main", 101}, {"", 10}, {"--upload-pack=x", 10}, {"a b", 10}} {
		if _, err := svc.RepoCommits(context.Background(), testServiceID, tc.branch, tc.num); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("RepoCommits(%q, %d) err = %v, want a refusal", tc.branch, tc.num, err)
		}
	}
	if len(src.listed) != 0 {
		t.Fatalf("listed %v for refused arguments", src.listed)
	}
	if _, err := svc.RepoCommits(context.Background(), testServiceID, "main", 100); err != nil {
		t.Fatalf("num 100: %v", err)
	}
	svc.CommitList = nil
	if _, err := svc.RepoCommits(context.Background(), testServiceID, "main", 10); !errors.Is(err, core.ErrRepoCommitsUnlistable) {
		t.Fatalf("no lister err = %v, want ErrRepoCommitsUnlistable", err)
	}
}

func TestRepoCommitLooksUpAnyRef(t *testing.T) {
	src := &fakeCommitSource{resolved: map[string]store.CommitInfo{
		"0123456": {Hash: pickerCommit, Message: "Found"},
	}}
	svc := pickerService(pickerApp(nil), src)
	got, err := svc.RepoCommit(context.Background(), testServiceID, " 0123456 ")
	if err != nil || got == nil || got.ID != pickerCommit || got.ShortID != "0123456" || got.Message != "Found" || got.URL != "https://github.com/octo/app/commit/"+pickerCommit {
		t.Fatalf("RepoCommit(short SHA) = %+v, %v", got, err)
	}
	// The repository has no such commit, or the host cannot say: no match.
	if got, err := svc.RepoCommit(context.Background(), testServiceID, "deadbeef"); got != nil || err != nil {
		t.Fatalf("unknown ref = %+v, %v; want no match", got, err)
	}
	src.resolErr = store.ErrCommitNotFound
	if got, err := svc.RepoCommit(context.Background(), testServiceID, "deadbeef"); got != nil || err != nil {
		t.Fatalf("host's no-such-commit = %+v, %v; want no match", got, err)
	}
	// A ref Git would read as an option never reaches the host.
	before := len(src.looked)
	if got, err := svc.RepoCommit(context.Background(), testServiceID, "--upload-pack=x"); got != nil || err != nil || len(src.looked) != before {
		t.Fatalf("option-shaped ref = %+v, %v after %d lookups", got, err, len(src.looked)-before)
	}
	// A failed read is an error, which the picker offers to retry.
	src.resolErr = errors.New("github down")
	if _, err := svc.RepoCommit(context.Background(), testServiceID, "0123456"); err == nil {
		t.Fatal("a failed lookup answered no error")
	}
}

func TestRepoCommitsAuthorizeBeforeReading(t *testing.T) {
	src := &fakeCommitSource{resolved: map[string]store.CommitInfo{"main": {Hash: pickerCommit}}}
	svc := pickerService(pickerApp(nil), src)
	svc.Authz = &fakeChecker{allow: false}
	ctx := ctxAs("intruder")
	if _, err := svc.RepoCommits(ctx, testServiceID, "main", 10); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("RepoCommits err = %v, want ErrForbidden", err)
	}
	if _, err := svc.RepoCommit(ctx, testServiceID, "main"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("RepoCommit err = %v, want ErrForbidden", err)
	}
	if len(src.listed)+len(src.looked) != 0 {
		t.Fatalf("read the repository before authorizing: %v %v", src.listed, src.looked)
	}
}

// A scoped API key needs git.view for the commit reads and for whether the
// repository is empty (isGithubRepoEmpty), the other repository read those
// verbs make; a Viewer and an unscoped key read them with can_view alone.
func TestRepoCommitsRequireGitViewOfAScopedKey(t *testing.T) {
	src := &fakeCommitSource{
		commits:  []store.CommitInfo{{Hash: pickerCommit}},
		resolved: map[string]store.CommitInfo{"main": {Hash: pickerCommit}},
		empty:    true,
	}
	svc := pickerService(pickerApp(nil), src)
	svc.KeyGrants = coretest.KeyGrants{
		"key-services": core.KeyGrantFromEntries([]string{"services:read"}),
		"key-git":      core.KeyGrantFromEntries([]string{"services:read", "git:read"}),
	}
	key := func(id string) core.Identity {
		return core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2}
	}
	read := func(id core.Identity) (listErr, lookErr, emptyErr error) {
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), id), "tea-a")
		_, listErr = svc.RepoCommits(ctx, testServiceID, "main", 10)
		_, lookErr = svc.RepoCommit(ctx, testServiceID, "main")
		_, emptyErr = svc.RepoEmpty(ctx, testServiceID)
		return listErr, lookErr, emptyErr
	}

	listErr, lookErr, emptyErr := read(key("key-services"))
	assertValidationKeyDenied(t, "RepoCommits without git:read", listErr, core.KeyGitView)
	assertValidationKeyDenied(t, "RepoCommit without git:read", lookErr, core.KeyGitView)
	assertValidationKeyDenied(t, "RepoEmpty without git:read", emptyErr, core.KeyGitView)
	if len(src.listed)+len(src.looked) != 0 || src.emptyAsked != 0 {
		t.Fatalf("read the repository for a refused key: %v %v, empty asked %d times", src.listed, src.looked, src.emptyAsked)
	}
	for _, id := range []core.Identity{key("key-git"), key("key-all")} {
		if listErr, lookErr, emptyErr := read(id); listErr != nil || lookErr != nil || emptyErr != nil {
			t.Errorf("%s: RepoCommits err = %v, RepoCommit err = %v, RepoEmpty err = %v", id.Subject, listErr, lookErr, emptyErr)
		}
	}
	svc.Base.Workspace = fakeWorkspace{"viewer": "tea-a"}
	svc.Authz = buildSourceRoleAuthz{allowed: map[string]map[string]bool{"user:viewer": {core.RelCanView: true}}}
	if listErr, lookErr, emptyErr := read(core.Identity{Subject: "viewer", Method: core.MethodSession}); listErr != nil || lookErr != nil || emptyErr != nil {
		t.Errorf("Viewer: RepoCommits err = %v, RepoCommit err = %v, RepoEmpty err = %v", listErr, lookErr, emptyErr)
	}
}

func TestGraphQLServiceRepoCommits(t *testing.T) {
	src := &fakeCommitSource{
		commits:  []store.CommitInfo{{Hash: pickerCommit, Message: "Newest"}},
		resolved: map[string]store.CommitInfo{"v1.2.0": {Hash: pickerCommit, Message: "Tagged"}},
	}
	svc := pickerService(pickerApp(nil), src)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithRepoCommits(context.Background(), svc)
	query := `query queryServerRepoCommits($id: String!, $branch: String!) {
		server(id: $id) { id repoCommits(branch: $branch) { id shortId message url } found: repoCommit(ref: "v1.2.0") { id message } missing: repoCommit(ref: "nope") { id } }
	}`
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query, VariableValues: map[string]any{"id": testServiceID, "branch": "main"}})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	server := res.Data.(map[string]any)["server"].(map[string]any)
	list := server["repoCommits"].([]any)
	first := list[0].(map[string]any)
	if len(list) != 1 || first["id"] != pickerCommit || first["shortId"] != "0123456" || first["message"] != "Newest" || first["url"] != "https://github.com/octo/app/commit/"+pickerCommit {
		t.Fatalf("repoCommits = %#v", list)
	}
	if len(src.listed) != 1 || !strings.HasSuffix(src.listed[0], " main 10") {
		t.Fatalf("listed %v, want Render's 10 when num is omitted", src.listed)
	}
	if found := server["found"].(map[string]any); found["id"] != pickerCommit || found["message"] != "Tagged" {
		t.Fatalf("repoCommit(v1.2.0) = %#v", found)
	}
	if server["missing"] != nil {
		t.Fatalf("repoCommit(nope) = %#v, want null", server["missing"])
	}

	// Unwired (no reader injected) fails closed.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query, VariableValues: map[string]any{"id": testServiceID, "branch": "main"}})
	if len(res.Errors) == 0 {
		t.Fatalf("unwired repoCommits = %#v, want an error", res.Data)
	}
}

// w2/m862: a git build source answers the same two reads under its BuildSource
// type, Render's artifactSourceRepoCommits (Build a specific commit's 10, a
// build's Commits tab's 25, each with its time) and artifactSourceRepoCommit.
func TestGraphQLBuildSourceRepoCommits(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	authored := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	src := &fakeCommitSource{
		commits:  []store.CommitInfo{{Hash: pickerCommit, Message: "Newest", AuthorAt: &authored}},
		resolved: map[string]store.CommitInfo{"0123456": {Hash: pickerCommit, Message: "Found"}},
	}
	svc.Commits, svc.CommitList = src, src
	git, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1.27"}})
	if err != nil {
		t.Fatal(err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: core.WithRepoCommits(ctx, svc), RequestString: `query artifactSourceRepoCommits($id: String!) {
			buildSource(id: $id) { id repoCommits(branch: "main", num: 25) { id shortId message url createdAt } found: repoCommit(ref: "0123456") { id message } }
		}`, VariableValues: map[string]any{"id": id}})
	}

	res := read(git.ID)
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	bs := res.Data.(map[string]any)["buildSource"].(map[string]any)
	list := bs["repoCommits"].([]any)
	first := list[0].(map[string]any)
	if len(list) != 1 || first["id"] != pickerCommit || first["shortId"] != "0123456" || first["url"] != "https://github.com/acme/mono/commit/"+pickerCommit || first["createdAt"] != "2026-12-07T09:30:00Z" {
		t.Fatalf("repoCommits = %#v", list)
	}
	if len(src.listed) != 1 || src.listed[0] != "tea-a https://github.com/acme/mono main 25" {
		t.Fatalf("listed %v, want the source's workspace, repository, branch and 25", src.listed)
	}
	if found := bs["found"].(map[string]any); found["id"] != pickerCommit || found["message"] != "Found" {
		t.Fatalf("repoCommit = %#v", found)
	}

	// An image-backed source has no repository: refused by name, unread.
	before := len(src.listed) + len(src.looked)
	res = read(image.ID)
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "builds from an image") {
		t.Fatalf("image source = %v, want its refusal", res.Errors)
	}
	if len(src.listed)+len(src.looked) != before {
		t.Fatal("read a repository for an image-backed build source")
	}

	// A service read never reaches a build source, and the source's reads
	// authorize as reading it does.
	if _, err := svc.RepoCommits(ctx, git.ID, "main", 10); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("RepoCommits(bds) without the build source scope = %v, want not found", err)
	}
	svc.Base.Workspace = fakeWorkspace{"user-a": "tea-a", "viewer": "tea-a", "intruder": "tea-a"}
	svc.Authz = buildSourceRoleAuthz{allowed: map[string]map[string]bool{"user:viewer": {core.RelCanView: true}}}
	as := func(user string) context.Context {
		return core.WithBuildSources(core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: user, Method: core.MethodSession}), "tea-a"))
	}
	if got, err := svc.RepoCommits(as("viewer"), git.ID, "main", 10); err != nil || len(got) != 1 {
		t.Fatalf("Viewer RepoCommits = %v, %v", got, err)
	}
	if got, err := svc.RepoCommit(as("viewer"), git.ID, "0123456"); err != nil || got == nil {
		t.Fatalf("Viewer RepoCommit = %v, %v", got, err)
	}
	before = len(src.listed) + len(src.looked)
	if _, err := svc.RepoCommits(as("intruder"), git.ID, "main", 10); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("RepoCommits without can_view = %v, want ErrForbidden", err)
	}
	if _, err := svc.RepoCommit(as("intruder"), git.ID, "0123456"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("RepoCommit without can_view = %v, want ErrForbidden", err)
	}
	if len(src.listed)+len(src.looked) != before {
		t.Fatal("read the repository before authorizing")
	}
}
