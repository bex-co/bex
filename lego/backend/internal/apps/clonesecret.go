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
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CloneTokenSource resolves a private-repo clone token for a deploy
// (github.Service satisfies it). nil on the apps Service => GitHub integration is
// off and every deploy uses today's public-clone path, unchanged.
type CloneTokenSource interface {
	// CloneToken returns a fresh installation token to clone repoURL if it
	// belongs to workspaceID's GitHub connection. ok=false (nil err) => not a
	// connected repo (leave cloneSecret alone). A non-nil err is a GitHub failure
	// the caller must not swallow into a public-clone of a private repo.
	CloneToken(ctx context.Context, workspaceID, repoURL string) (token string, ok bool, err error)
	// RepoGranted answers CloneToken's `ok` alone — "does repoURL belong to
	// workspaceID's GitHub connection" — for the READ path, which reports
	// push-deliverability (pushdelivery.go, w6/m99) and has no use for a deploy
	// credential. Same call, same verdict, minus the token: nothing is written
	// and nothing is handed back for a caller to leak. Answering it still costs
	// the installation-token mint the grant check authenticates with, which is
	// why the read path memoizes it.
	RepoGranted(ctx context.Context, workspaceID, repoURL string) (granted bool, err error)
	// ValidateRepo checks source-save access without writing clone credentials.
	// Public Git remains available without a workspace installation grant. It
	// returns the default branch GitHub reported in that same read — the
	// branch an omitted-branch create builds, per Render's Create service
	// contract (w8/m76) — or "" when it has no opinion about the repository
	// (GitHub off, or not a github.com repo). The value is unvalidated.
	// repoID is GitHub's id for a repository the workspace's installation
	// grants, the id pushes match by (w10/m490); 0 otherwise.
	ValidateRepo(ctx context.Context, workspaceID, repoURL string) (defaultBranch string, repoID int64, err error)
	// GrantedRepo reads repoURL through the workspace's installation: the
	// repository's id and current name, ok=false when no connection grants
	// it. The repository-identity backfill's lookup (w10/m490).
	GrantedRepo(ctx context.Context, workspaceID, repoURL string) (repo github.Repo, ok bool, err error)
}

// deployWorkspace resolves the workspace whose GitHub connection owns this App's
// clone token. The App's own tenant label (stamped by create / the control-plane
// projector) takes precedence — so a no-identity trigger (the push webhook) still
// resolves the right connection instead of falling back to the default workspace
// — then the caller's tenant, then the single-workspace default.

// cloneSecretLabel marks the Secrets this feature writes, so the delete cascade
// (and an operator audit) can find them.
const cloneSecretManagedBy = "bex-api"

// ensureCloneSecret, for an App about to be (re)deployed, mints a fresh
// installation token when the App's repo belongs to the workspace's GitHub
// connection, writes/refreshes the <app>-clone Secret in the App's namespace,
// and returns that Secret's name to set as spec.cloneSecret. It does NOT mutate
// the App (the caller sets spec.cloneSecret inside its patch mutator, so the
// change is part of the diff).
//
// Returns "" (no error) for public/unconnected repos or when GitHub is off — the
// public-clone path, unchanged. A GitHub failure returns an error: a private
// repo must fail loudly, never fall back to an unauthenticated clone.
func (s *Service) ensureCloneSecret(ctx context.Context, a *appv1alpha1.App) (string, error) {
	return s.mintCloneSecret(ctx, a.Namespace, a.Name, s.AppWorkspace(ctx, a), a.Spec.Repo, core.GitHubRepoID(a))
}

// writeCloneSecret upserts the Opaque <app>-clone Secret holding the git token
// under key "token", and under appv1alpha1.CloneSecretAccessKey the access
// verdict when there is one (w6/m771). Labeled managed-by bex-api + the owning
// app for cleanup.
func (s *Service) writeCloneSecret(ctx context.Context, namespace, name, app, token, access string) error {
	// CreateOrUpdate is the module's Secret-upsert idiom (see secrets/envgroups):
	// one idempotent round-trip that both creates the Secret and refreshes the
	// token on every deploy trigger. No ownerRef — the clone Secret is deleted
	// explicitly by deleteCloneSecret (a service outlives any single deploy).
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, s.Client, sec, func() error {
		if sec.Labels == nil {
			sec.Labels = map[string]string{}
		}
		sec.Labels["app.kubernetes.io/managed-by"] = cloneSecretManagedBy
		sec.Labels[appv1alpha1.LabelApp] = app
		// Round-11 #1: the GitHub installation token is operational — any App
		// in the namespace naming this Secret in envFrom/secretKeyRef would
		// exfiltrate it. The operator's App reconcile refuses references to
		// Secrets carrying this label; the build job's own git-clone mount is
		// wired by the operator and never through the validated spec fields.
		sec.Labels[appv1alpha1.LabelProtectedFromTenantMount] = appv1alpha1.ProtectedFromTenantMount
		sec.Type = corev1.SecretTypeOpaque
		// A grant that came back drops the earlier verdict with the token.
		delete(sec.Data, appv1alpha1.CloneSecretAccessKey)
		sec.StringData = map[string]string{"token": token}
		if access != "" {
			sec.StringData[appv1alpha1.CloneSecretAccessKey] = access
		}
		return nil
	})
	return err
}

// deleteCloneSecret removes an App's clone Secret on service delete. Best-effort:
// an absent Secret (public app, or already gone) is not an error.
func (s *Service) deleteCloneSecret(ctx context.Context, namespace, app string) error {
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CloneSecretName(app), Namespace: namespace}}
	return client.IgnoreNotFound(s.Client.Delete(ctx, sec))
}

// mintCloneSecret mints a token for workspaceID/repo, writes the <appName>-clone
// Secret in namespace, and returns the Secret name. Used both by ensureCloneSecret
// (App-object path) and by the reconciler bridge (param path).
//
// repoID is the GitHub id the service recorded for repo when it was connected
// through the workspace's installation (apps.github_repo_id, w10/m490), 0 for
// none. When that installation no longer grants the repository, the Secret
// carries an empty token and the lost-access verdict instead of the token the
// grant last gave (w6/m771): the build's clone then writes Render's `==> It
// looks like we don't have access to your repo, but we'll try to clone it
// anyway.` and clones anonymously, so a public repository still deploys and a
// private one fails on its fetch. A service never connected through the
// installation had no grant to lose and keeps the public-clone path.
func (s *Service) mintCloneSecret(ctx context.Context, namespace, appName, workspaceID, repo string, repoID int64) (string, error) {
	if s.GitHub == nil || repo == "" {
		return "", nil
	}
	token, ok, err := s.GitHub.CloneToken(ctx, workspaceID, repo)
	if err != nil {
		return "", fmt.Errorf("minting github clone token for %s: %w", repo, err)
	}
	access := ""
	if !ok {
		if repoID <= 0 {
			return "", nil
		}
		token, access = "", appv1alpha1.CloneAccessLost
	}
	name := appv1alpha1.CloneSecretName(appName)
	if err := s.writeCloneSecret(ctx, namespace, name, appName, token, access); err != nil {
		return "", fmt.Errorf("writing clone secret %s/%s: %w", namespace, name, err)
	}
	return name, nil
}

// reconcilerBridge is the unexported store.CloneSecreter adapter backed by a
// Service. It is returned by ReconcilerCloneSecreter so the reconciler can
// mint clone Secrets without EnsureCloneSecret appearing as a public API verb
// (which the TestAuthzGuardsEveryVerb sweep would then require to start with
// s.Authorize — incorrect for an internal call).
type reconcilerBridge struct{ svc *Service }

func (b reconcilerBridge) EnsureCloneSecret(ctx context.Context, namespace, appName, workspaceID, repo string, repoID int64) (string, error) {
	return b.svc.mintCloneSecret(ctx, namespace, appName, workspaceID, repo, repoID)
}

// EnsureAppCloneSecret is the rollout.CloneCredential side: the mint a write
// that rolls a release runs before its generation bump (w32/047).
func (b reconcilerBridge) EnsureAppCloneSecret(ctx context.Context, a *appv1alpha1.App) (string, error) {
	return b.svc.ensureCloneSecret(ctx, a)
}

// ReconcilerCloneSecreter returns a store.CloneSecreter backed by this Service
// for injection into the control-plane reconciler (w2/m11), the deploy
// triggers and every rollout.Tracker. It has no ctx and no error return, so
// the TestAuthzGuardsEveryVerb sweep skips it.
func (s *Service) ReconcilerCloneSecreter() reconcilerBridge {
	return reconcilerBridge{s}
}
