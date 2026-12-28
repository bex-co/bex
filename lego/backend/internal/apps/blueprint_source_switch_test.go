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
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// sweep294's own source switch fixtures (w8/m70).
const (
	switchRepo  = "https://github.com/expressjs/serve-static"
	switchImage = "docker.io/mendhak/http-https-echo:35"
)

func imageBornSpec() appv1alpha1.AppSpec {
	return appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Runtime: "image", Image: switchImage,
		Branch: "main", Tier: "free", Replicas: 1, Port: 3000}
}

func gitBornSpec() appv1alpha1.AppSpec {
	return appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Runtime: "node", Repo: switchRepo,
		Branch: "master", Builder: buildNative, BuildCommand: "true", StartCommand: "node server.js", Tier: "free", Replicas: 1, Port: 3000}
}

// switchSource applies manifest to a managed App holding initial through the
// real compile, update and canonical-row path, then reapplies it unchanged.
func switchSource(t *testing.T, initial appv1alpha1.AppSpec, manifest string) (appv1alpha1.AppSpec, *recordingStore) {
	t.Helper()
	return switchSourceWith(t, initial, DeployRequest{Manifest: manifest})
}

func switchSourceWith(t *testing.T, initial appv1alpha1.AppSpec, req DeployRequest) (appv1alpha1.AppSpec, *recordingStore) {
	t.Helper()
	return switchSourceWithGitHub(t, initial, req, nil)
}

// switchSourceWithGitHub is switchSourceWith with a repository metadata seam
// (nil: GitHub off); an identical reapply also reads no more metadata.
func switchSourceWithGitHub(t *testing.T, initial appv1alpha1.AppSpec, req DeployRequest, gh *fakeCloneTokens) (appv1alpha1.AppSpec, *recordingStore) {
	t.Helper()
	st, _, err := compileStack(req)
	if err != nil {
		t.Fatal(err)
	}
	decl := st.services[0]
	want, err := specFromCreate(decl.req)
	if err != nil {
		t.Fatal(err)
	}
	existing := blueprintIntentApp(true)
	existing.Spec = initial
	cl := fakeClient(existing)
	rec := &recordingStore{}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rec}
	lookups := func() int { return 0 }
	if gh != nil {
		svc.GitHub = gh
		lookups = func() int { return gh.validateCalls }
	}
	if _, err := svc.updateStackService(context.Background(), decl.req, decl.fields, want, existing); err != nil {
		t.Fatal(err)
	}
	got := getApp(t, cl, existing.Name)
	deploys, read := len(rec.deployCalls), lookups()
	if _, err := svc.updateStackService(context.Background(), decl.req, decl.fields, want, got); err != nil {
		t.Fatal(err)
	}
	if len(rec.deployCalls) != deploys || lookups() != read {
		t.Errorf("identical reapply: deploys %d -> %d, lookups %d -> %d", deploys, len(rec.deployCalls), read, lookups())
	}
	return got.Spec, rec
}

// A declared source replaces the former one, in the CR and the canonical row,
// so the deploy builds or pulls what the file declares; the same source
// changes nothing.
func TestBlueprintSourceSwitchReplacesTheFormerSource(t *testing.T) {
	native := "services:\n- {name: own-source, type: web, runtime: node, repo: " + switchRepo + ", branch: master, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"
	docker := "services:\n- {name: own-source, type: web, runtime: docker, repo: " + switchRepo + ", branch: master, plan: free}\n"
	image := "services:\n- {name: own-source, type: web, runtime: image, image: {url: '" + switchImage + "'}, plan: free}\n"
	for _, tc := range []struct {
		name, manifest               string
		initial                      appv1alpha1.AppSpec
		repo, image, branch, runtime string
		deploys                      int
	}{
		{"image to native Git", native, imageBornSpec(), switchRepo, "", "master", "node", 1},
		{"image to Dockerfile Git", docker, imageBornSpec(), switchRepo, "", "master", "docker", 1},
		{"Git to image", image, gitBornSpec(), "", switchImage, "master", "image", 1},
		{"same Git", native, gitBornSpec(), switchRepo, "", "master", "node", 0},
		{"same image", image, imageBornSpec(), "", switchImage, "main", "image", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, rec := switchSource(t, tc.initial, tc.manifest)
			if got.Repo != tc.repo || got.Image != tc.image || got.Branch != tc.branch || got.Runtime != tc.runtime {
				t.Errorf("source = repo %q image %q branch %q runtime %q, want %q %q %q %q",
					got.Repo, got.Image, got.Branch, got.Runtime, tc.repo, tc.image, tc.branch, tc.runtime)
			}
			if len(rec.deployCalls) != tc.deploys {
				t.Errorf("deploys = %d, want %d", len(rec.deployCalls), tc.deploys)
			}
			if tc.deploys > 0 {
				if len(rec.sourceWrites) != 1 || rec.sourceWrites[0].repo != tc.repo || rec.sourceWrites[0].image != tc.image {
					t.Errorf("canonical source writes = %+v, want one (%q, %q)", rec.sourceWrites, tc.repo, tc.image)
				}
			}
		})
	}
}

// The same repo, however spelled, keeps a rollback's image override, and an
// unchanged one opens no deploy; a new repo replaces it, as the source setter
// does.
func TestBlueprintSourceSwitchKeepsARollbackOverrideOnTheSameRepo(t *testing.T) {
	rolledBack := gitBornSpec()
	rolledBack.Image = "registry.example/own-source@sha256:rollback"
	native := func(repo string) string {
		return "services:\n- {name: own-source, type: web, runtime: node, repo: " + repo + ", branch: master, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"
	}
	if got, rec := switchSource(t, rolledBack, native(switchRepo)); got.Image != rolledBack.Image || len(rec.deployCalls) != 0 {
		t.Errorf("same repo: image %q, %d deploys; want the override kept and no deploy", got.Image, len(rec.deployCalls))
	}
	// A respelling is the same repo: the declared spelling is written, but
	// the override stays.
	if got, _ := switchSource(t, rolledBack, native(switchRepo+".git")); got.Image != rolledBack.Image {
		t.Errorf("respelled repo dropped the rollback override: image %q", got.Image)
	}
	if got, _ := switchSource(t, rolledBack, native("https://github.com/expressjs/express")); got.Image != "" {
		t.Errorf("new repo kept the rollback override %q", got.Image)
	}
}

// A repository on another host is another source whatever its path spells, in
// both directions: the former clone token and rollback override go, and a
// reviewed source on one is not the other.
func TestBlueprintRepoOnAnotherHostIsAnotherSource(t *testing.T) {
	manifest := func(repo string) string {
		return "services:\n- {name: own-source, type: web, runtime: node, repo: '" + repo + "', branch: master, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"
	}
	for _, other := range []string{
		"https://git.example/@github.com/expressjs/serve-static",
		"https://github.com:8443/expressjs/serve-static",
	} {
		for from, to := range map[string]string{switchRepo: other, other: switchRepo} {
			spec := gitBornSpec()
			spec.Repo, spec.Image, spec.CloneSecret = from, "registry.example/own-source@sha256:rollback", "own-source-clone"
			got, rec := switchSource(t, spec, manifest(to))
			if got.Repo != to || got.CloneSecret != "" || got.Image != "" || len(rec.deployCalls) != 1 {
				t.Errorf("%s -> %s: repo %q clone secret %q image %q, %d deploys; want the new repo alone and one deploy",
					from, to, got.Repo, got.CloneSecret, got.Image, len(rec.deployCalls))
			}

			err := matchReviewedBlueprintSource(store.Blueprint{Repo: from, Path: CanonicalBlueprintFilename},
				&ReviewedBlueprintSource{Repo: to, Path: CanonicalBlueprintFilename, CommitID: reviewedCommitA})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_SOURCE_CHANGED" {
				t.Errorf("reviewed %s against %s = %v, want BLUEPRINT_SOURCE_CHANGED", to, from, err)
			}
		}
	}
}

// An image's registry credential and the old origin's clone token do not
// follow a switch to Git; a credential the file declares does, a Git-to-Git
// move keeps a Dockerfile build's credential, and an image-born service with
// no branch gets the declared default rather than an empty ref.
func TestBlueprintImageToGitDropsImageOnlySettings(t *testing.T) {
	gitFields := map[string]BlueprintField{"repo": {}, "runtime": {}}
	want := appv1alpha1.AppSpec{Repo: switchRepo, Runtime: "docker", Branch: appv1alpha1.DefaultBranch}

	imageBorn := imageBornSpec()
	imageBorn.Branch = ""
	imageBorn.RegistryCredentialID = new("rc-image")
	imageBorn.CloneSecret = "old-clone"
	got := imageBorn
	if _, err := ApplyBlueprintServiceSpec(&got, want, gitFields); err != nil {
		t.Fatal(err)
	}
	if got.RegistryCredentialID != nil || got.CloneSecret != "" || got.Branch != appv1alpha1.DefaultBranch {
		t.Errorf("after image->Git: credential %v clone secret %q branch %q, want none, none, %q",
			got.RegistryCredentialID, got.CloneSecret, got.Branch, appv1alpha1.DefaultBranch)
	}

	declared := imageBorn
	withCreds := want
	withCreds.RegistryCredentialID = new("rc-declared")
	if _, err := ApplyBlueprintServiceSpec(&declared, withCreds, map[string]BlueprintField{"repo": {}, "runtime": {}, "registryCredential": {}}); err != nil {
		t.Fatal(err)
	}
	if declared.RegistryCredentialID == nil || *declared.RegistryCredentialID != "rc-declared" {
		t.Errorf("declared credential = %v, want rc-declared", declared.RegistryCredentialID)
	}

	dockerfile := gitBornSpec()
	dockerfile.Runtime, dockerfile.Builder = "docker", ""
	dockerfile.RegistryCredentialID = new("rc-from")
	moved := want
	moved.Repo = "https://github.com/expressjs/express"
	if _, err := ApplyBlueprintServiceSpec(&dockerfile, moved, gitFields); err != nil {
		t.Fatal(err)
	}
	if dockerfile.RegistryCredentialID == nil || *dockerfile.RegistryCredentialID != "rc-from" {
		t.Errorf("Git->Git dropped the Dockerfile build's credential: %v", dockerfile.RegistryCredentialID)
	}
}

// A Git entry that inherits its repo from the Blueprint switches an
// image-backed service as a declared repo would, onto the Blueprint's branch
// rather than the image's placeholder, with no repository lookup (w8/m80).
func TestBlueprintInheritedRepoSwitchesAnImageService(t *testing.T) {
	gh := &fakeCloneTokens{defaultBranch: "trunk"}
	got, rec := switchSourceWithGitHub(t, imageBornSpec(), DeployRequest{Repo: switchRepo, Branch: "master", ContainingSource: true,
		Manifest: "services:\n- {name: own-source, type: web, runtime: node, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"}, gh)
	if got.Repo != switchRepo || got.Branch != "master" || got.Image != "" || got.Runtime != "node" || len(rec.deployCalls) != 1 || gh.validateCalls != 0 {
		t.Errorf("inherited repo: repo %q branch %q image %q runtime %q, %d deploys, %d lookups; want the Git source on master, node, one deploy, no lookup",
			got.Repo, got.Branch, got.Image, got.Runtime, len(rec.deployCalls), gh.validateCalls)
	}
}

// A native start command was baked into the image it built, so a switch to
// a prebuilt image that declares no command drops it rather than running it
// as the image's /bin/sh override; a Dockerfile build's command already is
// that override and stays, as the source setter keeps it (w4/m202).
func TestBlueprintGitToImageDropsABakedStartCommand(t *testing.T) {
	image := "services:\n- {name: own-source, type: web, runtime: image, image: {url: '" + switchImage + "'}, plan: free}\n"
	if got, _ := switchSource(t, gitBornSpec(), image); got.StartCommand != "" {
		t.Errorf("native->image kept start command %q", got.StartCommand)
	}
	dockerfile := gitBornSpec()
	dockerfile.Runtime, dockerfile.Builder, dockerfile.BuildCommand = "docker", "", ""
	if got, _ := switchSource(t, dockerfile, image); got.StartCommand != "node server.js" {
		t.Errorf("Dockerfile->image start command = %q, want the docker command kept", got.StartCommand)
	}
	cron := gitBornSpec()
	cron.Type, cron.Schedule = appv1alpha1.TypeCronJob, "0 0 1 1 *"
	got, _ := switchSource(t, cron, "services:\n- {name: own-source, type: cron, runtime: image, image: {url: '"+switchImage+"'}, schedule: '0 0 1 1 *', plan: starter}\n")
	if got.Repo != "" || got.Image != switchImage || got.StartCommand != "" {
		t.Errorf("native cron->image: repo %q image %q start %q, want the image alone", got.Repo, got.Image, got.StartCommand)
	}
}

// A sync that moves a native entry to a prebuilt image writes no port mode,
// as the source writer does not (w8/m504, ADR089 § Port slice decisions item
// 7): the service keeps its configured-port mode and stored port, and its
// first deploy finds the port its image binds by bound-port detection, a web
// service's HTTP listener or a private service's any listener.
func TestBlueprintGitToImageKeepsTheConfiguredPortMode(t *testing.T) {
	for _, tc := range []struct{ svcType, entryType, plan string }{
		{appv1alpha1.TypeWebService, "web", "free"},
		{appv1alpha1.TypePrivateService, "pserv", "starter"},
	} {
		native := gitBornSpec()
		native.Type, native.Tier, native.Port = tc.svcType, tc.plan, appv1alpha1.DefaultPort
		got, _ := switchSource(t, native, "services:\n- {name: own-source, type: "+tc.entryType+", runtime: image, image: {url: '"+switchImage+"'}, plan: "+tc.plan+"}\n")
		if got.Image != switchImage || got.Repo != "" || got.PortMode != "" || got.Port != appv1alpha1.DefaultPort {
			t.Errorf("%s native->image: image %q repo %q portMode %q port %d, want the image with the configured-port mode and 10000 kept",
				tc.svcType, got.Image, got.Repo, got.PortMode, got.Port)
		}
	}
}

// A sync that moves a service off its GitHub repository leaves that
// repository's clone credential and GitHub id behind, on the App and its row,
// as Update Source does (w34-routine/489): a new repository the workspace's
// installation grants brings its own of both, and one it does not is never
// read as a grant the service lost. The same repository respelled keeps both.
func TestBlueprintSourceSwitchLeavesTheFormerRepositoryBehind(t *testing.T) {
	const (
		formerID, nextID = int64(12345), int64(99999)
		nextRepo         = "https://github.com/octocat/Hello-World"
		formerToken      = "former-token"
	)
	git := func(repo string) string {
		return "services:\n- {name: own-source, type: web, runtime: node, repo: " + repo + ", branch: master, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"
	}
	image := "services:\n- {name: own-source, type: web, runtime: image, image: {url: '" + switchImage + "'}, plan: free}\n"
	granted := &fakeCloneTokens{token: "next-token", ok: true, granted: github.Repo{ID: nextID}}
	// secret is what <app>-clone holds after the sync, nil when it is gone.
	type secret struct{ token, access string }
	for _, tc := range []struct {
		name, manifest string
		gh             *fakeCloneTokens
		suspended      bool
		repo           string
		id             int64
		secret         *secret
	}{
		{name: "a repository no connection covers", manifest: git(nextRepo), gh: &fakeCloneTokens{}, repo: nextRepo},
		{name: "a repository on another Git host", manifest: git("https://gitlab.com/octocat/hello"), gh: &fakeCloneTokens{}, repo: "https://gitlab.com/octocat/hello"},
		// Render's notice for a workspace with a GitHub connection (w6/224).
		{name: "a repository the connection does not grant", manifest: git(nextRepo), gh: &fakeCloneTokens{noAccess: true}, repo: nextRepo, secret: &secret{access: appv1alpha1.CloneAccessLost}},
		{name: "a granted repository", manifest: git(nextRepo), gh: granted, repo: nextRepo, id: nextID, secret: &secret{token: "next-token"}},
		{name: "a granted repository while suspended", manifest: git(nextRepo), gh: granted, suspended: true, repo: nextRepo, id: nextID},
		{name: "a failed lookup while suspended", manifest: git(nextRepo), gh: &fakeCloneTokens{err: errors.New("github down")}, suspended: true, repo: nextRepo},
		{name: "a prebuilt image", manifest: image, gh: granted},
		{name: "a prebuilt image while suspended", manifest: image, gh: granted, suspended: true},
		{name: "the same repository respelled", manifest: git(switchRepo + ".git"), gh: &fakeCloneTokens{}, suspended: true, repo: switchRepo + ".git", id: formerID, secret: &secret{token: formerToken}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st, _, err := compileStack(DeployRequest{Manifest: tc.manifest})
			if err != nil {
				t.Fatal(err)
			}
			decl := st.services[0]
			want, err := specFromCreate(decl.req)
			if err != nil {
				t.Fatal(err)
			}
			existing := blueprintIntentApp(true)
			appID := existing.Labels[core.LabelAppID]
			existing.Spec = gitBornSpec()
			existing.Spec.Suspended = tc.suspended
			existing.Spec.CloneSecret = appv1alpha1.CloneSecretName(existing.Name)
			core.SetGitHubRepoID(existing, formerID)
			cl := fakeClient(existing, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: existing.Namespace, Name: existing.Spec.CloneSecret},
				Data:       map[string][]byte{"token": []byte(formerToken)},
			})
			rows := newRepoIDStore(map[string]repoIDRow{appID: {repo: switchRepo, id: formerID}})
			svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rows, GitHub: tc.gh}

			if _, err := svc.updateStackService(ctx, decl.req, decl.fields, want, existing); err != nil {
				t.Fatal(err)
			}
			if got := rows.rows[appID]; got != (repoIDRow{repo: tc.repo, id: tc.id}) {
				t.Errorf("row = %+v, want repo %q with id %d", got, tc.repo, tc.id)
			}
			check := func(when string, wantSecret *secret) {
				t.Helper()
				app := getApp(t, cl, existing.Name)
				if got := core.GitHubRepoID(app); got != tc.id || app.Spec.Repo != tc.repo {
					t.Errorf("%s: App builds %q with id %d, want %q with %d", when, app.Spec.Repo, got, tc.repo, tc.id)
				}
				name := appv1alpha1.CloneSecretName(existing.Name)
				token, exists := cloneSecretValue(t, cl, name)
				if exists != (wantSecret != nil) || (app.Spec.CloneSecret == name) != exists {
					t.Fatalf("%s: clone Secret exists %v, spec names %q; want %v and the two to agree", when, exists, app.Spec.CloneSecret, wantSecret != nil)
				}
				if !exists {
					return
				}
				if access, _ := cloneSecretKey(t, cl, name, appv1alpha1.CloneSecretAccessKey); token != wantSecret.token || access != wantSecret.access {
					t.Errorf("%s: clone Secret = token %q access %q, want %+v", when, token, access, *wantSecret)
				}
			}
			check("after the sync", tc.secret)
			if tc.repo == "" || tc.suspended {
				return
			}
			// A push deploys only a service with auto-deploy on.
			pushed := getApp(t, cl, existing.Name)
			pushed.Spec.AutoDeploy = true
			if err := cl.Update(ctx, pushed); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.redeployFetched(ctx, pushed, store.CommitInfo{}); err != nil {
				t.Fatal(err)
			}
			check("after the next deploy", tc.secret)
		})
	}
}

// The plan attributes the switch to exactly the fields the apply changes, so
// preview and apply agree: the equal plan and the match key stay off the list
// (w4/m229).
func TestBlueprintPlanAttributesASourceSwitchToRepo(t *testing.T) {
	svc, _ := newService(nil)
	ctx := context.Background()
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: "services:\n- {name: own-source, type: web, runtime: image, image: {url: '" + switchImage + "'}, plan: free}\n"}); err != nil {
		t.Fatal(err)
	}
	manifest := "services:\n- {name: own-source, type: web, runtime: node, repo: " + switchRepo + ", branch: master, plan: free, buildCommand: 'true', startCommand: 'node server.js'}\n"
	actions := planActionsForTest(ctx, t, svc, manifest)
	if len(actions) != 1 || actions[0].Operation != BlueprintPlanUpdate {
		t.Fatalf("plan = %+v, want one update", actions)
	}
	want := []string{"branch", "buildCommand", "repo", "runtime", "startCommand"}
	if got := fieldPaths(actions[0].ChangedFields); !slices.Equal(got, want) {
		t.Errorf("changed fields = %v, want exactly %v", got, want)
	}
}
