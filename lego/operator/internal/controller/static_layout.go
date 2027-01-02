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
package controller

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Where a static site's files lie in the store (docs/ADR029-static-sites.md §
// Workspace publishing keys). Where workspaces have publishing keys of their own
// (BEX_STATIC_PUBLISH_KEYS=workspace) a site publishes under its workspace's own
// root, the only one that key reaches. What it published before lies under a
// shared root, "<workspace>/<app>/" or the bare "<app>/", until StaticMoves has
// moved it.

// annotStaticLayout records, on a static site, under which roots it may have
// files: "<state>[ <RFC 3339 time>][ <bare revision prefix>...]" (staticLayout).
// It is written before anything that makes it true.
const annotStaticLayout = "app.bex.co/static-layout"

type staticLayoutState string

const (
	// staticLayoutShared is the absent annotation: every file the site may have
	// lies under a shared root.
	staticLayoutShared staticLayoutState = ""
	// staticLayoutBoth: under either.
	staticLayoutBoth staticLayoutState = "both"
	// staticLayoutMoved: since the recorded time no release names a shared root
	// any more. What is still there goes after staticMoveWait.
	staticLayoutMoved staticLayoutState = "moved"
	// staticLayoutOwn: under the workspace's own root alone.
	staticLayoutOwn staticLayoutState = "own"
)

// staticLayout is annotStaticLayout, parsed.
type staticLayout struct {
	state staticLayoutState
	// since is when a moved site's releases stopped naming a shared root.
	since time.Time
	// bare are the revisions under the bare "<app>/" root that were moved and
	// are still to be erased. That root may hold another workspace's site of the
	// same name, so unlike the "<workspace>/<app>/" one it is never erased whole.
	bare []string
}

func staticLayoutOf(app *appv1alpha1.App) staticLayout {
	fields := strings.Fields(app.Annotations[annotStaticLayout])
	if len(fields) == 0 {
		return staticLayout{}
	}
	l := staticLayout{state: staticLayoutState(fields[0])}
	for _, field := range fields[1:] {
		if at, err := time.Parse(time.RFC3339, field); err == nil {
			l.since = at
		} else if bareStaticRevision(app, field) { // erased with a key that reaches every site
			l.bare = append(l.bare, field)
		}
	}
	// An operator from before workspace keys publishes under the shared root and
	// leaves the annotation as it is.
	served := servedStaticPrefix(app)
	switch {
	case l.state == staticLayoutOwn && (served == "" || appIdentity(app).InOwnStatic(served)):
	case l.state == staticLayoutMoved && !l.since.IsZero():
	default:
		l.state = staticLayoutBoth
	}
	return l
}

// servedStaticPrefix is where app is served from, "" before its first release.
func servedStaticPrefix(app *appv1alpha1.App) string {
	return identity.ServedStaticPrefix(app.Status.StaticPrefix, app.Name, app.Status.ActiveRevision)
}

// bareStaticRevision reports whether prefix is a revision's that app, which has a
// workspace, published before it had.
func bareStaticRevision(app *appv1alpha1.App, prefix string) bool {
	return appIdentity(app).Scoped() && prefix == identity.ForApp(app.Name, "").StaticPrefix(path.Base(prefix))
}

// withBare is l with those of shared that lie under the bare root among its bare
// revisions.
func (l staticLayout) withBare(app *appv1alpha1.App, shared []sharedPublication) staticLayout {
	l.bare = slices.Clone(l.bare)
	for _, p := range shared {
		if bareStaticRevision(app, p.from) && !slices.Contains(l.bare, p.from) {
			l.bare = append(l.bare, p.from)
		}
	}
	return l
}

func (l staticLayout) String() string {
	fields := []string{string(l.state)}
	if l.state == staticLayoutMoved {
		fields = append(fields, l.since.UTC().Format(time.RFC3339))
	}
	return strings.Join(append(fields, l.bare...), " ")
}

// afterPublish is the layout of a site whose next publish goes under its
// workspace's own root, or under the shared one. published is whether it may
// have published before.
func (l staticLayout) afterPublish(own, published bool) staticLayout {
	switch shared := l.state == staticLayoutShared; {
	case own && shared && !published:
		l.state = staticLayoutOwn
	case own && shared, !own && !shared:
		l.state = staticLayoutBoth
	}
	return l
}

// sharedRoots are the prefixes under which app may have files that its
// workspace's own key does not reach.
func (l staticLayout) sharedRoots(app *appv1alpha1.App) []string {
	if l.state == staticLayoutOwn {
		return nil
	}
	roots := []string{appIdentity(app).StaticAppPrefix() + "/"}
	for _, revision := range l.bare {
		roots = append(roots, revision, identity.StaticVariantPrefix(revision))
	}
	return roots
}

// ownRoots is the prefix of the files its workspace's own key reaches, if app
// may have any.
func (l staticLayout) ownRoots(app *appv1alpha1.App) []string {
	if l.state == staticLayoutShared {
		return nil
	}
	return []string{appIdentity(app).OwnStatic().StaticAppPrefix() + "/"}
}

// setStaticLayout records l on app, unless it says so already.
func setStaticLayout(ctx context.Context, cl client.Client, app *appv1alpha1.App, l staticLayout) error {
	if app.Annotations[annotStaticLayout] == l.String() {
		return nil
	}
	return patchAppMeta(ctx, cl, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotStaticLayout, l.String())
	})
}

// staticStoreOf is the store with the key app's Jobs hold: the shared one, or,
// where workspaces have their own, its workspace's.
func (r *AppReconciler) staticStoreOf(app *appv1alpha1.App) publish.Store {
	if r.StaticPublishKeys == nil {
		return r.StaticStore
	}
	return r.StaticStore.OfWorkspace(app.Labels[labelWorkspace])
}

// errStaticKeyPending is a workspace's publishing key that has not been minted
// yet.
var errStaticKeyPending = errors.New("the workspace's static publishing key is not there yet")

// staticPublishKey returns nil once app's Jobs can hold the key they need. A
// workspace's own that is missing is asked for at once, and is
// errStaticKeyPending until it arrives.
func (r *AppReconciler) staticPublishKey(ctx context.Context, app *appv1alpha1.App, cl client.Client, namespace string) error {
	store := r.staticStoreOf(app)
	err := validateAWSCredentialSecret(ctx, cl, namespace, store.Secret)
	if err == nil || !store.WorkspaceKey || ctx.Err() != nil {
		return err
	}
	r.StaticPublishKeys.Kick(app.Labels[labelWorkspace])
	return fmt.Errorf("%w: %w", errStaticKeyPending, err)
}

// askForStaticPublishKey asks for the publishing key of a site whose first
// release has just been decided, so that it is made while the site builds.
func (r *AppReconciler) askForStaticPublishKey(ctx context.Context, app *appv1alpha1.App) {
	if r.StaticPublishKeys == nil || app.Spec.Type != appv1alpha1.TypeStaticSite || staticPublishRecorded(app) ||
		!canonicalWorkspace.MatchString(app.Labels[labelWorkspace]) {
		return
	}
	_ = r.staticPublishKey(ctx, app, r.buildPlaneClient(), r.buildNamespace(app.Namespace))
}

// keepMovedStaticPrefix gives local, a status about to be written over fresh, the
// prefix StaticMoves has given the revision both serve.
func keepMovedStaticPrefix(fresh, local *appv1alpha1.AppStatus) {
	if fresh.ActiveRevision == local.ActiveRevision && path.Base(fresh.StaticPrefix) == path.Base(local.StaticPrefix) {
		local.StaticPrefix = fresh.StaticPrefix
	}
}

// samePublication reports whether two prefixes of app name one publication. Its
// revision does: it keeps that under whichever of app's roots it lies.
func samePublication(app *appv1alpha1.App, a, b string) bool {
	id := appIdentity(app)
	return a == b || path.Base(a) == path.Base(b) && id.OwnsStatic(a) && id.OwnsStatic(b)
}
