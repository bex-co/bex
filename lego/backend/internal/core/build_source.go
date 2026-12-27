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
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Render Build Source is a build_source App CR (w2/m254, ADR097): built by
// the operator, never run, and never a service. Every App enumeration that
// means "the services" filters carriers out with ServiceApps; the guard in
// build_source_guard_test.go makes each enumeration declare which it means.

// IsBuildSource reports whether app is a build source carrier.
func IsBuildSource(app *appv1alpha1.App) bool {
	return app.Spec.Type == appv1alpha1.TypeBuildSource
}

// IsImageBuildSource reports whether a is an image-backed build source carrier
// (no git repo to build, so it has no build-time environment).
func IsImageBuildSource(a *appv1alpha1.App) bool {
	return a != nil && IsBuildSource(a) && a.Spec.Repo == ""
}

// CheckBuildSourceEnvWrite refuses build-time environment writes and env-group
// links on an image-backed build source: Render only supports build-time env
// vars, secret files, and env groups on git build sources (w36/m835 t002).
func CheckBuildSourceEnvWrite(a *appv1alpha1.App) error {
	if IsImageBuildSource(a) {
		return fmt.Errorf("%w: image-backed build sources do not support build-time environment", ErrBadRequest)
	}
	return nil
}

// IsRegionlessApp reports whether a is a global resource with no Render region:
// a static site (served from the global CDN) or an image-backed Build Source
// (region-independent per ADR097 §7). Git-backed Build Sources and all regional
// service types return false.
func IsRegionlessApp(a *appv1alpha1.App) bool {
	if a == nil {
		return false
	}
	return a.Spec.Type == appv1alpha1.TypeStaticSite || IsImageBuildSource(a)
}

// ServiceApps drops build source carriers from items, in place.
func ServiceApps(items []appv1alpha1.App) []appv1alpha1.App {
	out := items[:0]
	for i := range items {
		if !IsBuildSource(&items[i]) {
			out = append(out, items[i])
		}
	}
	return out
}

type buildSourcesKey struct{}

// WithBuildSources lets the core App resolvers return build source carriers.
// Only the build-source surface sets it, after checking that the id it
// resolves names a carrier, so it can reuse the service write paths (a source
// patch, a build setting) on the carrier; every other caller keeps resolving
// services only.
func WithBuildSources(ctx context.Context) context.Context {
	return context.WithValue(ctx, buildSourcesKey{}, true)
}

// BuildSourcesAllowed reports whether ctx was scoped by WithBuildSources.
func BuildSourcesAllowed(ctx context.Context) bool {
	allowed, _ := ctx.Value(buildSourcesKey{}).(bool)
	return allowed
}

func buildSourcesAllowed(ctx context.Context) bool {
	return BuildSourcesAllowed(ctx)
}

// serviceAppsFor is ServiceApps unless ctx is the build-source surface's.
func serviceAppsFor(ctx context.Context, items []appv1alpha1.App) []appv1alpha1.App {
	if buildSourcesAllowed(ctx) {
		return items
	}
	return ServiceApps(items)
}

// notServiceAppFor turns a successful read of a build source carrier into the
// not-found a service lookup answers, so a service verb never acts on one —
// unless ctx is the build-source surface's.
func notServiceAppFor(ctx context.Context, err error, app *appv1alpha1.App) error {
	if err == nil && IsBuildSource(app) && !buildSourcesAllowed(ctx) {
		return apierrors.NewNotFound(schema.GroupResource{Group: appv1alpha1.SchemeGroupVersion.Group, Resource: "apps"}, app.Name)
	}
	return err
}

// missingBuildSource is what a lookup of a build source answers when it finds
// none.
var missingBuildSource = missingKind("build source")

// missingApp is what a lookup of the App id names answers when it finds none:
// a missing build source for a build source's id (bds-…) under
// WithBuildSources, and a missing service for any other.
func missingApp(ctx context.Context, id string) missing {
	if ids.IsBuildSourceID(id) && buildSourcesAllowed(ctx) {
		return missingBuildSource
	}
	return missingService
}

// BuildSourceOrNotFound settles the build-source surface's lookup of a carrier
// (AuthorizeApp or GetApp under WithBuildSources, whose results it takes): an
// id that names nothing, or an App that is not a carrier, is a missing build
// source. A denial stays a denial, audited under the caller's own verb.
func BuildSourceOrNotFound(a *appv1alpha1.App, err error) (*appv1alpha1.App, error) {
	if err != nil {
		return nil, missingBuildSource.name(err)
	}
	// A deleting carrier reads as gone the moment its delete is accepted, as a
	// service does, instead of lingering until its finalizer ends (w4/473).
	if !IsBuildSource(a) || NotFoundIfDeleting(a) != nil {
		return nil, missingBuildSource.absent
	}
	return a, nil
}

// BuildSourceScope is the context the build-source surface acts in on id: it
// resolves id under WithBuildSources and refuses anything that is not a build
// source carrier, so a /v1/build-sources route can delegate to a service
// write path (which then authorizes and audits as usual) without ever
// reaching a service.
func (b *Base) BuildSourceScope(ctx context.Context, id string) (context.Context, error) {
	// Resolve the acting workspace onto the returned context, so the verb's
	// own authorization reuses it instead of resolving it again.
	ctx, _, err := b.resolveWorkspaceMemo(WithBuildSources(ctx))
	if err != nil {
		return ctx, err
	}
	_, err = BuildSourceOrNotFound(b.GetApp(ctx, RelCanView, id))
	return ctx, err
}

// ScopeBuildSourceID is BuildSourceScope for an id that names a build source
// (bds-…) and ctx unchanged for any other id. GraphQL and MCP reach a build
// source's build-time environment through the service verbs' serviceId
// argument; REST keeps its own /v1/build-sources routes (ADR097).
func (b *Base) ScopeBuildSourceID(ctx context.Context, id string) (context.Context, error) {
	if ids.IsBuildSourceID(id) {
		return b.BuildSourceScope(ctx, id)
	}
	return ctx, nil
}

// CurrentBuild is a carrier's built image once it has built, else "". An
// image-backed source has nothing to build, so its image is current from the
// moment an edit saves it, before the operator has recorded it
// (w34-routine/616).
func CurrentBuild(carrier *appv1alpha1.App) string {
	switch {
	case carrier.Status.ActiveRevision == "":
		return ""
	case carrier.Spec.Image != "":
		return carrier.Spec.Image
	}
	return carrier.Status.Image
}

// BuildSourceCarrier is the carrier linked service a deploys from.
func (b *Base) BuildSourceCarrier(ctx context.Context, a *appv1alpha1.App) (*appv1alpha1.App, error) {
	var carrier appv1alpha1.App
	err := b.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: a.Spec.BuildSource.Name}, &carrier)
	if apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("%w: the build source of service %s no longer exists", ErrConflict, a.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("read build source of %s: %w", a.Name, err)
	}
	return &carrier, nil
}

// BuildSourcePrecondition is what a deploy of a that chooses no build is
// refused for: a linked source that has not built, or that cannot be read.
func (b *Base) BuildSourcePrecondition(ctx context.Context, a *appv1alpha1.App) string {
	if a.Spec.BuildSource == nil {
		return ""
	}
	carrier, err := b.BuildSourceCarrier(ctx, a)
	switch {
	case err != nil:
		return PrecondUnavailable
	case CurrentBuild(carrier) == "":
		return PrecondBuildSourceNotBuilt
	}
	return ""
}

// BuildSourceLinkTo is the link a service deploying from carrier carries: the
// carrier and its current build.
func BuildSourceLinkTo(carrier *appv1alpha1.App) *appv1alpha1.BuildSourceLink {
	return &appv1alpha1.BuildSourceLink{Name: carrier.Name, Image: CurrentBuild(carrier)}
}

// DeploysBuilds reports whether a's deploys run builds: its own repository's,
// or those of the build source it is linked to.
func DeploysBuilds(a *appv1alpha1.App) bool {
	return a != nil && (a.Spec.Repo != "" || a.Spec.BuildSource != nil)
}

// BuildSourceIDOf is the public id of the build source a linked App deploys
// from: its carrier is named CRName(tenant, id) (ADR097).
func BuildSourceIDOf(a *appv1alpha1.App) string {
	return BuildSourceIDOfLink(a.Labels[LabelTenant], a.Spec.BuildSource)
}

// BuildSourceIDOfLink is the public id of the build source link names, in
// workspace tenantID; "" for no link.
func BuildSourceIDOfLink(tenantID string, link *appv1alpha1.BuildSourceLink) string {
	if link == nil {
		return ""
	}
	return strings.TrimPrefix(link.Name, tenantID+"-")
}
