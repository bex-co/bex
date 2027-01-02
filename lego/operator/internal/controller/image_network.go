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
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/dockerhub"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ownImageReference is image's tag or digest within the App's own built
// repository; ok is false for any other image, which can never receive
// platform registry credentials.
func (r *AppReconciler) ownImageReference(app *appv1alpha1.App, image string) (string, bool) {
	repo, reference, ok := r.platformRepoReference(image)
	if !ok || repo != appIdentity(app).Repo() {
		return "", false
	}
	return reference, true
}

// platformRepoReference splits an image in the platform registry
// ("<registry>/<repo>[:tag][@digest]") into its repository and its most
// specific reference — the digest when pinned, else the tag.
func (r *AppReconciler) platformRepoReference(image string) (repo, reference string, ok bool) {
	prefix := r.Registry + "/"
	if r.Registry == "" || !strings.HasPrefix(image, prefix) {
		return "", "", false
	}
	name, digest, pinned := strings.Cut(strings.TrimPrefix(image, prefix), "@")
	repo, tag, tagged := strings.Cut(name, ":")
	switch {
	case repo == "":
		return "", "", false
	case pinned:
		return repo, digest, true
	case tagged:
		return repo, tag, true
	}
	return "", "", false
}

// imagePortPreferred is the declared image port chosen as primary when present.
const imagePortPreferred int32 = 3000

// preferredPort is the port a service is served on when it has a set to
// choose from, its image's declared ports or the listeners a scan found: 3000
// when present (ADR089: the services that rely on it predate the Render PORT
// default), else the first, the lowest of a sorted set.
func preferredPort(ports []int32) int32 {
	if slices.Contains(ports, imagePortPreferred) {
		return imagePortPreferred
	}
	return ports[0]
}

// publishedImagePorts is the port set a network publishes from its image's
// ascending declared ports: the primary, then the lowest others, up to
// Render's 75 open ports (render.com/docs/private-network). A higher declared
// port is left out rather than failing the deploy (w6/181).
func publishedImagePorts(declared []int32, primary int32) []int32 {
	others := withoutPorts(declared, []int32{primary})
	return mergePorts([]int32{primary}, others[:min(len(others), appv1alpha1.MaxImagePorts-1)])
}

// parseExternalImageReference splits a prebuilt image reference into the
// registry API host, repository and reference for its metadata read
// (w4/m243). No platform credential is ever attached to it.
func parseExternalImageReference(image string) (host, repo, repoPath, reference string, ok bool) {
	name := image
	reference = "latest"
	if before, digest, found := strings.Cut(name, "@"); found {
		// A pinned reference may still carry its tag ("repo:tag@sha256:…",
		// the form docker pull accepts and create admits): the tag is
		// informational, the digest decides what is read, so it must not
		// leak into the repository the metadata read validates.
		if i := strings.LastIndex(before, ":"); i > strings.LastIndex(before, "/") {
			before = before[:i]
		}
		name, reference = before, digest
	} else if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name, reference = name[:i], name[i+1:]
	}
	parts := strings.Split(name, "/")
	host = "docker.io"
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		host, parts = parts[0], parts[1:]
	}
	repo = strings.Join(parts, "/")
	if host == "docker.io" {
		host = dockerHubAPIHost
		if !strings.Contains(repo, "/") {
			repo = "library/" + repo
		}
	}
	if repo == "" || reference == "" {
		return "", "", "", "", false
	}
	return host, repo, name, reference, true
}

// externalImageAuthHeader is the Basic header of the workspace registry
// credential the App's release pulls with (App.ReleasePullSecret, the same
// Secret kubelet pulls with) for the image's host, or "" for an anonymous read
// when it holds none for that host, as kubelet would pull. Docker Hub's entry
// may be keyed by any of its aliases rather than the API host.
func (r *AppReconciler) externalImageAuthHeader(ctx context.Context, app *appv1alpha1.App, host string) (string, error) {
	name := app.ReleasePullSecret()
	if name == "" {
		return "", nil
	}
	var sec corev1.Secret
	if err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &sec); err != nil {
		return "", fmt.Errorf("read registry credential Secret %s: %w", name, err)
	}
	auths, err := dockerConfigAuths(sec.Data)
	if err != nil {
		return "", fmt.Errorf("registry credential Secret %s: %w", name, err)
	}
	keys := []string{host}
	if host == dockerHubAPIHost {
		keys = dockerHubConfigKeys
	}
	for _, key := range keys {
		if _, ok := auths[key]; ok {
			header, err := dockerConfigEntryHeader(auths, key)
			if err != nil {
				return "", fmt.Errorf("registry credential Secret %s: %w", name, err)
			}
			return header, nil
		}
	}
	return "", nil
}

// dockerHubAPIHost is the registry API host parseExternalImageReference
// resolves Docker Hub images to; dockerHubConfigKeys are the docker config
// keys a Docker Hub credential may be stored under.
const dockerHubAPIHost = dockerhub.APIHost

var dockerHubConfigKeys = []string{dockerHubAPIHost, "docker.io", "index.docker.io", "https://index.docker.io/v1/"}

// externalImageCredentials reports whether image is a prebuilt image this App
// deploys, and the App whose registry credential reads and pulls it: its own
// Spec.Image, or an image of the image-backed build source it is linked to
// (ADR097), whose registry credential lives on that source (w9/m180). Such an
// image is any one mayRunExternalImage admits: the link names a tag, while a
// release runs the digest it was pinned to and a rollback an older one
// (w9/083). A git-built source's image reaches the service as a digest in its
// own repository, which ownImageReference covers.
//
// The source's credential, like its image, reaches app with app's next deploy.
// The source returned therefore carries the pull Secret app's release already
// has (releasedSourcePullSecret), if any, and not one an edit gave it since:
// an edit alone never rolls app's pods (w34-routine/616).
func (r *AppReconciler) externalImageCredentials(ctx context.Context, app *appv1alpha1.App, image string) (*appv1alpha1.App, bool, error) {
	if app.Spec.Image != "" {
		return app, true, nil
	}
	if app.Spec.BuildSource == nil || app.Spec.BuildSource.Image == "" {
		return nil, false, nil
	}
	if _, _, platform := r.platformRepoReference(image); platform {
		return nil, false, nil
	}
	carrier, err := r.linkedCarrier(ctx, app)
	if err != nil {
		return nil, false, err
	}
	if allowed, err := r.mayRunExternalImage(ctx, app, carrier, image); !allowed || err != nil {
		return nil, false, err
	}
	if app.Status.ActiveRevision == releaseRevision(app) || !sourceNamesImage(carrier, image) {
		name, found, err := r.releasedSourcePullSecret(ctx, app)
		if err != nil {
			return nil, false, err
		}
		if found {
			carrier.Spec.ExternalRegistryPullSecret = name
		}
	}
	return carrier, true, nil
}

// withLinkedSourcePullSecret adds the build source's registry pull secret when
// app deploys the external image of the image-backed build source it is
// linked to (ADR097, w9/083): a private image's credential lives on the
// source, and the source shares the service's namespace, so the pod names it
// directly. Every other App gets base unchanged. A source that cannot be read
// leaves base as is, so the pull fails visibly at the kubelet; port discovery
// (resolveImageNetwork) reports the same read error on its own path.
func (r *AppReconciler) withLinkedSourcePullSecret(ctx context.Context, app *appv1alpha1.App, image string, base []corev1.LocalObjectReference) []corev1.LocalObjectReference {
	if app.Spec.BuildSource == nil {
		return base
	}
	holder, external, err := r.externalImageCredentials(ctx, app, image)
	if err != nil {
		logf.FromContext(ctx).Error(err, "read the build source's pull secret", "app", app.Name)
		return base
	}
	if !external || holder == app {
		return base
	}
	name := holder.ReleasePullSecret()
	if name == "" || slices.Contains(base, corev1.LocalObjectReference{Name: name}) {
		return base
	}
	return append(slices.Clone(base), corev1.LocalObjectReference{Name: name})
}

// releasedSourcePullSecret is the pull Secret of its build source that app
// already pulls with, "" for none: the one recorded for the release a rollback
// or Restart selects while that rolls out, else the one its Deployment or
// CronJob names. found is false when app has neither yet.
func (r *AppReconciler) releasedSourcePullSecret(ctx context.Context, app *appv1alpha1.App) (name string, found bool, err error) {
	var tmpl corev1.PodTemplateSpec
	ref := app.ActiveReleaseConfig()
	switch {
	case ref != nil && ref.SourceGeneration > 0 && app.Status.ActiveRevision != releaseRevision(app):
		var rec *runtimeConfigRecord
		if rec, err = r.readRuntimeConfigRecord(ctx, app, ref.SourceGeneration); err == nil {
			tmpl = rec.template
		}
	case app.Spec.Type == appv1alpha1.TypeCronJob:
		tmpl, err = r.cronJobTemplate(ctx, app)
	default:
		var dep appsv1.Deployment
		err = r.Get(ctx, client.ObjectKeyFromObject(app), &dep)
		tmpl = dep.Spec.Template
	}
	if err != nil || len(tmpl.Spec.Containers) == 0 {
		return "", false, client.IgnoreNotFound(err)
	}
	for _, ref := range tmpl.Spec.ImagePullSecrets {
		if appv1alpha1.IsExternalRegistryPullSecretName(app.Spec.BuildSource.Name, ref.Name) {
			return ref.Name, true, nil
		}
	}
	return "", true, nil
}

// reusableImageNetwork reports whether cached, the App's last resolved
// network, answers image for its current release without a registry read.
// A prebuilt image arrives as its tag, which the cache records as Source: the
// tag is re-resolved once per release, as Render re-pulls it on each deploy,
// never once per reconcile (w4/m243 t008). A network resolved from a PORT that
// is now removed is never reused: a rollback or redeploy returns to the
// image's own port (w8/210). A web network resolved before w4/615 gave its
// process the primary as PORT: its own release keeps it, but the next one
// resolves afresh with Render's 10000 and discovers its HTTP port again under
// that PORT. A web network whose release fell back is not reused by the next
// release either: that one starts from the image's ports and looks for its
// HTTP port again (w8-routine/m818).
func reusableImageNetwork(app *appv1alpha1.App, cached *appv1alpha1.ImageNetworkStatus, image string, configuredPort int32, configured bool) bool {
	if cached == nil || cached.ConfiguredPort == nil || *cached.ConfiguredPort != configuredPort ||
		configured && cached.PrimaryPort != configuredPort {
		return false
	}
	current := cached.Revision == releaseRevision(app)
	if !current && cached.HTTPSelection == appv1alpha1.HTTPSelectionFallback {
		return false
	}
	return (cached.Image == image || cached.Source == image && current) &&
		(current || cached.ProcessPort == imageNetworkProcessPort(app, configured))
}

// imageNetworkProcessPort is the ProcessPort a network resolved now records:
// Render's 10000 for a web service whose image chooses its port (w4/615).
func imageNetworkProcessPort(app *appv1alpha1.App, configured bool) int32 {
	if app.Spec.UsesWebImagePorts() && !configured {
		return appv1alpha1.DefaultPort
	}
	return 0
}

// resolveImageNetworkWithUser is deliberately scoped to the App's own built
// repository. An arbitrary image host can never receive platform registry
// credentials; a prebuilt image (web, w4/m243; private, w6/095) is read
// anonymously, or with the workspace registry credential bound to this App for
// that image's host.
func (r *AppReconciler) resolveImageNetworkWithUser(ctx context.Context, app *appv1alpha1.App, image string) (string, int, string, bool, error) {
	if !app.Spec.HasImagePorts() {
		return image, int(releaseRuntimeSpec(app).EffectivePort()), "", false, nil
	}
	// The configured primary: an explicit port, or a web service's own PORT
	// env (EnvPort), which wins over the image's choice (w4/m243).
	configuredPrimary, configured := app.ConfiguredImagePort()
	configuredPort := int32(0)
	if configured {
		configuredPort = configuredPrimary
	}
	if cached := app.Status.ImageNetwork; reusableImageNetwork(app, cached, image, configuredPort, configured) {
		cached.Revision = releaseRevision(app)
		retainWebHTTPSelection(app, cached, configured)
		return cached.Image, int(cached.PrimaryPort), "", false, nil
	}
	source := image
	var metadata registry.ImageConfig
	var prefix string
	if reference, ok := r.ownImageReference(app, image); ok {
		prefix = r.Registry + "/" + appIdentity(app).Repo()
		authorization, ready, err := r.registryAuthHeader(ctx, app)
		if err != nil {
			return "", 0, "", false, &clusterReadError{err}
		}
		if !ready {
			return "", 0, "", false, errRegistryCredentialPending
		}
		var err2 error
		metadata, err2 = registry.ReadImageConfig(ctx, r.HTTPClient, r.Registry, appIdentity(app).Repo(), reference, authorization)
		if err2 != nil {
			return "", 0, "", false, err2
		}
	} else if credentials, external, err := r.externalImageCredentials(ctx, app, image); err != nil {
		return "", 0, "", false, &clusterReadError{err}
	} else if external {
		var pinned string
		metadata, pinned, err = r.readVerifiedExternalImage(ctx, app, credentials, image)
		if err != nil {
			return "", 0, "", false, err
		}
		prefix, _, _ = strings.Cut(pinned, "@")
	} else {
		return "", 0, "", false, fmt.Errorf("image port discovery requires this service's built image repository")
	}
	ports := metadata.TCPPorts
	if len(ports) == 0 {
		ports = []int32{releaseRuntimeSpec(app).EffectivePort()}
		if configured {
			ports = []int32{configuredPrimary}
		}
	}
	primary := preferredPort(ports)
	if configured {
		primary = configuredPrimary
		if primary < 1 || primary > 65535 || appv1alpha1.IsReservedImagePort(primary) {
			return "", 0, "", false, fmt.Errorf("configured primary port is unsupported")
		}
	}
	ports = publishedImagePorts(ports, primary)
	image = prefix + "@" + metadata.Digest
	if strings.Contains(source, "@") {
		if inherited := r.inheritedReleaseImageSource(ctx, app, image); inherited != "" {
			source = inherited
		}
	}
	network := &appv1alpha1.ImageNetworkStatus{
		Image: image, Source: source, Revision: releaseRevision(app), PrimaryPort: primary, Ports: ports,
		NoDeclaredPorts: len(metadata.TCPPorts) == 0, ConfiguredPort: new(configuredPort), ProcessPort: imageNetworkProcessPort(app, configured),
	}
	retainWebHTTPSelection(app, network, configured)
	app.Status.ImageNetwork = network
	primary = network.PrimaryPort
	// Future reconciles reuse exactly the manifest whose metadata was verified.
	app.Status.ArtifactImage = image
	return image, int(primary), metadata.User, true, nil
}

// readVerifiedExternalImage reads an external prebuilt image's hosting-platform
// manifest and config through the gated path, using holder's registry
// credential for its host, and refuses an image over Render's 10 GB compressed
// limit (appv1alpha1.MaxImageCompressedBytes, w4/734, w4/754).
func (r *AppReconciler) readVerifiedExternalImage(ctx context.Context, app, holder *appv1alpha1.App, image string) (registry.ImageConfig, string, error) {
	host, repo, repoPath, reference, ok := parseExternalImageReference(image)
	if !ok {
		return registry.ImageConfig{}, "", fmt.Errorf("image metadata read cannot parse image %q", image)
	}
	authorization, err := r.externalImageAuthHeader(ctx, holder, host)
	if err != nil {
		return registry.ImageConfig{}, "", &clusterReadError{err}
	}
	metadata, err := r.readExternalImageConfig(ctx, app, image, host, repo, reference, authorization)
	if err != nil {
		return registry.ImageConfig{}, "", err
	}
	if metadata.CompressedBytes > appv1alpha1.MaxImageCompressedBytes {
		return registry.ImageConfig{}, "", newImageTooLargeError(image, metadata.CompressedBytes)
	}
	return metadata, repoPath + "@" + metadata.Digest, nil
}

// checksExternalImage reports whether a service that does not run image port
// discovery (a background worker, a cron job, or a configured-port web or
// private service) must read image's platform manifest before dispatch
// (w4/754). Tests that construct AppReconciler without HTTPClient stay offline;
// cmd/manager/main.go always wires boundedhttp.Shared.
func (r *AppReconciler) checksExternalImage(app *appv1alpha1.App, image string) bool {
	if r.externalRegistryHTTPClient() == nil || image == "" || app.Spec.Type == appv1alpha1.TypeStaticSite {
		return false
	}
	if _, _, platform := r.platformRepoReference(image); platform {
		return false
	}
	return app.Spec.Image != "" ||
		(app.Spec.BuildSource != nil && sameExternalImageRepo(app.Spec.BuildSource.Image, image))
}

// reusableVerifiedImage reports whether cached, the App's last verified
// prebuilt external image, answers image for its current release without a
// registry read, mirroring reusableImageNetwork (w4/754): a tag is resolved
// once per release, never on every reconcile.
func reusableVerifiedImage(app *appv1alpha1.App, cached *appv1alpha1.VerifiedImageStatus, image string) bool {
	if cached == nil || cached.Image == "" {
		return false
	}
	return cached.Image == image || cached.Source == image && cached.Revision == releaseRevision(app)
}

// resolveExternalImage verifies a prebuilt external image for a service that
// does not run image port discovery (a background worker, a cron job, or a
// configured-port web or private service, w4/754), refusing an image over
// Render's 10 GB compressed limit before any pod or CronJob template names it,
// and pinning the release to the verified digest. A release already serving
// image (from before this check existed) is left untouched.
func (r *AppReconciler) resolveExternalImage(ctx context.Context, app *appv1alpha1.App, image string) (string, string, bool, error) {
	if cached := app.Status.VerifiedImage; reusableVerifiedImage(app, cached, image) {
		cached.Revision = releaseRevision(app)
		return cached.Image, "", false, nil
	}
	if app.Status.ActiveRevision == releaseRevision(app) && app.Status.Image == image {
		return image, "", false, nil
	}
	credentials, external, err := r.externalImageCredentials(ctx, app, image)
	if err != nil {
		return "", "", false, &clusterReadError{err}
	}
	if !external {
		return image, "", false, nil
	}
	metadata, pinned, err := r.readVerifiedExternalImage(ctx, app, credentials, image)
	if err != nil {
		return "", "", false, err
	}
	source := image
	if strings.Contains(image, "@") {
		if inherited := r.inheritedReleaseImageSource(ctx, app, pinned); inherited != "" {
			source = inherited
		}
	}
	app.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{
		Image: pinned, Source: source, Revision: releaseRevision(app),
	}
	app.Status.ArtifactImage = pinned
	return pinned, metadata.User, true, nil
}

// privateServiceProjection is the selector and ports of both stable serving
// Services. The selector takes the runtime pod template's labelApp and
// labelAppID: Job pods (pre-deploy, build, disk backup) carry labelApp alone,
// and must never receive service traffic (w4/m181). Unlike the Deployment's,
// a Service selector is mutable.
func privateServiceProjection(app *appv1alpha1.App, port int) (map[string]string, []corev1.ServicePort, error) {
	pod := appPodLabels(app, false)
	selector := map[string]string{labelApp: pod[labelApp], labelAppID: pod[labelAppID]}
	ports := []corev1.ServicePort{{Port: int32(port), TargetPort: intstr.FromInt(port)}}
	if app.Spec.HasImagePorts() {
		network := app.ActiveImageNetwork()
		if network == nil || len(network.Ports) == 0 || network.Revision == "" {
			return nil, nil, fmt.Errorf("image ports have not been resolved")
		}
		// A port change must not route to old replicas that lack the new
		// listener, so the Services pin the serving revision until promotion.
		// A web image change pins it too, so its candidate takes no request
		// before promotion (w4/m320). Both hold the serving pods meanwhile. A
		// release promoted early pins its own revision until the replaced pods
		// are gone. Every other rollout (an env save, a restart, a same-image
		// redeploy) holds nothing, and a pin there strands the Services on pods
		// the Deployment is draining: no ready endpoint until promotion
		// (w4/m243 t012).
		if changesImagePorts(app) || replacedImagePorts(app) || promotedEarly(app) || webImageReleaseHeld(app) {
			selector[labelRevision] = network.Revision
		}
		alias, aliased := aliasedPriorPrimary(app)
		ports = make([]corev1.ServicePort, 0, len(network.Ports)+1)
		for _, number := range network.Ports {
			target := number
			if aliased && number == alias {
				target = network.PrimaryPort
			}
			ports = append(ports, corev1.ServicePort{Name: fmt.Sprintf("tcp-%d", number), Port: number, TargetPort: intstr.FromInt32(target)})
		}
		// The public route keeps naming the replaced primary until the rollout
		// completes (ingressBackend). A Service without that port makes Traefik
		// drop the route, and the host falls through to the activator's "service
		// not ready" (w4/430), so the old number stays as an alias of the new
		// listener while the old pods drain.
		if aliased && !slices.Contains(network.Ports, alias) {
			ports = append(ports, corev1.ServicePort{Name: fmt.Sprintf("tcp-%d", alias), Port: alias, TargetPort: intstr.FromInt32(network.PrimaryPort)})
		}
	}
	applyServicePortServerDefaults(ports)
	return selector, ports, nil
}

// changesImagePorts reports a candidate image network whose ports differ from
// the serving one's: the only rollout whose new pods may lack a listener the
// old pods serve, or the reverse.
func changesImagePorts(app *appv1alpha1.App) bool {
	serving, candidate := app.Status.ServingNetwork, app.Status.ImageNetwork
	return serving != nil && candidate != nil &&
		(serving.PrimaryPort != candidate.PrimaryPort || !slices.Equal(serving.Ports, candidate.Ports))
}

// portChangeInFlight reports an image-port rollout whose candidate's ports
// differ from the serving ones.
func portChangeInFlight(app *appv1alpha1.App) bool {
	return app.Spec.HasImagePorts() && changesImagePorts(app)
}

// routesEarly reports a rollout whose routing moves to its first ready pod
// while its old pods are held: a port change (w4/428) or a held web image
// release (w4/m320).
func routesEarly(app *appv1alpha1.App) bool {
	return portChangeInFlight(app) || webImageReleaseHeld(app)
}

// replacedImagePorts reports a port change routed early (w4/428) whose old
// pods may still run: until the rollout completes they lack the new
// listener, so the Services keep pinning the now-serving revision and alias
// the old primary to it.
func replacedImagePorts(app *appv1alpha1.App) bool {
	prior, serving := app.Status.PriorServingNetwork, app.Status.ServingNetwork
	return prior != nil && serving != nil &&
		(prior.PrimaryPort != serving.PrimaryPort || !slices.Equal(prior.Ports, serving.Ports))
}

// promotedEarly reports a rollout routed early whose replaced pods may still
// run (PriorServingNetwork), while the release it promoted is still the
// current one. A newer release that left the record behind (adopted before the
// rollout completed) is not pinned by it.
func promotedEarly(app *appv1alpha1.App) bool {
	prior, serving, candidate := app.Status.PriorServingNetwork, app.Status.ServingNetwork, app.Status.ImageNetwork
	return prior != nil && serving != nil && candidate != nil && candidate.Revision == serving.Revision
}

// restoreServedNetwork puts the served release's network back when a rollout
// that routed early (promoteEarly) is canceled or fails before it served: the
// network it replaced is the served one. It reports whether it moved, so the
// caller can re-apply the Services, which still pin the new revision.
func restoreServedNetwork(app *appv1alpha1.App) bool {
	if !routedPastServed(app) {
		return false
	}
	app.Status.ServingNetwork, app.Status.PriorServingNetwork = app.Status.PriorServingNetwork.DeepCopy(), nil
	return true
}

// routedPastServed reports that the Services send to a release that routed early
// and has not served, with the served release's network on record.
func routedPastServed(app *appv1alpha1.App) bool {
	prior, serving := app.Status.PriorServingNetwork, app.Status.ServingNetwork
	return prior != nil && serving != nil && serving.Revision != app.Status.ActiveRevision && prior.Revision == app.Status.ActiveRevision
}

// restoreServedRouting is restoreServedNetwork for an ended rollout that the
// Deployment no longer rolls: the Services move with its pod template, or they
// stay pinned to the ended release's pods as those drain. While that release
// alone answers (endedReleaseAnswers) they stay with it: a later pass moves them
// (stopEndedRelease).
func (r *AppReconciler) restoreServedRouting(ctx context.Context, app *appv1alpha1.App) error {
	if !routedPastServed(app) {
		return nil
	}
	if answers, err := r.endedReleaseAnswers(ctx, app); err != nil || answers {
		return err
	}
	restoreServedNetwork(app)
	return r.applyServingServices(ctx, app, int(app.Status.ServingNetwork.PrimaryPort))
}

// endedReleaseAnswers reports that the release the Services send to, which
// routed early and then ended, is all the service has: one of its instances may
// answer (mayAnswer), and the served release has none ready. Moved back then,
// the Services had no endpoint, and the site went down with the verdict
// (w8-routine/646).
func (r *AppReconciler) endedReleaseAnswers(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	release := func(revision string) []client.ListOption {
		return []client.ListOption{client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name, labelRevision: revision}}
	}
	var served corev1.PodList
	if err := r.List(ctx, &served, release(app.Status.ActiveRevision)...); err != nil {
		return false, err
	}
	if slices.ContainsFunc(served.Items, func(pod corev1.Pod) bool { return pod.DeletionTimestamp.IsZero() && podReady(&pod) }) {
		return false, nil
	}
	var ended appsv1.ReplicaSetList
	if err := r.List(ctx, &ended, release(app.Status.ServingNetwork.Revision)...); err != nil {
		return false, err
	}
	for i := range ended.Items {
		if answers, err := r.mayAnswer(ctx, app, &ended.Items[i]); err != nil || answers {
			return answers, err
		}
	}
	return false, nil
}

// applyServingServices writes both stable serving Services, the CR-named one
// the public route uses and the slug alias, from the App's current networks.
func (r *AppReconciler) applyServingServices(ctx context.Context, app *appv1alpha1.App, port int) error {
	if err := r.applyClusterIPService(ctx, app, app.Name, port); err != nil {
		return err
	}
	return r.reconcileSlugService(ctx, app, port)
}

// aliasedPriorPrimary is the replaced primary port of a port change routed
// early: until the rollout completes, the Services point it at the new
// listener and the public route keeps naming it (w4/430). It is aliased even
// when the new image still declares it, because a declared port is not a
// listener: an image that EXPOSEs 8080 and is told PORT=9090 listens on 9090
// alone, and a route left on 8080 reached the new pod's closed port (502).
func aliasedPriorPrimary(app *appv1alpha1.App) (int32, bool) {
	if !replacedImagePorts(app) {
		return 0, false
	}
	old := app.Status.PriorServingNetwork.PrimaryPort
	return old, old != app.Status.ServingNetwork.PrimaryPort
}

// portChangeHoldSeconds keeps a port-changing rollout's old pods serving after
// a new pod is Ready (the Deployment's minReadySeconds), long enough for the
// operator to move the Services and Ingress to the new pod before the
// Deployment drains the old one (w4/428). Every other rollout keeps 0.
const portChangeHoldSeconds int32 = 15

// promoteImageNetwork runs only after readiness of the candidate revision.
// Both stable hostnames must converge before status publishes the new address.
// moved reports that the serving network changed, so a public route that named
// the old primary must follow it.
func (r *AppReconciler) promoteImageNetwork(ctx context.Context, app *appv1alpha1.App, image string, port int) (moved bool, err error) {
	if !app.Spec.HasImagePorts() {
		return false, nil
	}
	candidate := app.Status.ImageNetwork
	if candidate == nil || candidate.Image != image || candidate.Revision != releaseRevision(app) {
		return false, fmt.Errorf("ready release has no matching image network metadata")
	}
	// Already serving: this reconcile's earlier passes projected both Services
	// from ServingNetwork, so re-applying them would be a no-op round trip.
	if equality.Semantic.DeepEqual(app.Status.ServingNetwork, candidate) {
		return false, nil
	}
	// Project against a copy: a failed Service write must not let fail() persist
	// candidate metadata as the active network. Service writes are sequential,
	// so a partial failure is retried until both hostnames have converged.
	projected := app.DeepCopy()
	projected.Status.ServingNetwork = candidate.DeepCopy()
	if err := r.applyServingServices(ctx, projected, port); err != nil {
		return false, err
	}
	moved = app.Status.ServingNetwork == nil || app.Status.ServingNetwork.PrimaryPort != candidate.PrimaryPort
	app.Status.ServingNetwork = candidate.DeepCopy()
	return moved, nil
}

// promoteEarly moves a port-changing rollout's routing to its first ready
// candidate pod, while portChangeHoldSeconds keeps the old pods serving, so
// the stable Services always have a ready endpoint on the port they publish
// (w4/428). A held web image release (webImageReleaseHeld, w4/m320) is
// promoted the same way, from the pods of its final template, once all of
// its replicas are Ready (w4/571): its old pods are held until then, so
// traffic moves to a full set. It promotes with fewer when the workspace
// quota refuses part of that surge, or once its first Ready pod nears the end
// of the hold (heldReleaseFullSetWait), after which the Deployment would start
// draining the serving pods while the Services still select them. It records
// the replaced network for the new pods' pin and for a canceled or failed
// rollout's restore (restoreServedNetwork). moved is promoteImageNetwork's.
// The caller checks routesEarly first.
func (r *AppReconciler) promoteEarly(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, tmpl *corev1.PodTemplateSpec, image string, port int, replicas int32) (moved bool, err error) {
	ready, firstReady := r.templatePodsReady(ctx, dep, tmpl)
	want := int32(1)
	held := webImageReleaseHeld(app)
	if held {
		want = replicas
	}
	if ready == 0 || ready < want && time.Since(firstReady) < heldReleaseFullSetWait && !r.rolloutQuotaBlocked(ctx, dep) {
		return false, nil
	}
	// Record the replaced network before projecting: the very first Service
	// write must already pin the new revision and alias the old primary, or
	// it selects old pods on a port they lack (w4/430). Over an ended release
	// that kept the routing (endedReleaseAnswers) the record already names the
	// served one, which is the one to go back to.
	recorded := app.Status.PriorServingNetwork
	if !routedPastServed(app) {
		app.Status.PriorServingNetwork = app.Status.ServingNetwork.DeepCopy()
	}
	if moved, err = r.promoteImageNetwork(ctx, app, image, port); err != nil {
		app.Status.PriorServingNetwork = recorded
		return false, err
	}
	if held {
		r.releasePromotedHold(ctx, app, dep)
	}
	return moved, nil
}

// releasePromotedHold lifts a held web image release's hold on the Deployment
// in the pass that promotes it, before its deploy can read live (w4/672). The
// Deployment controller copies minReadySeconds onto the current ReplicaSet
// only, so the promoted pods must become available while theirs is still the
// current one. Left to the next pass, a release written in that pass made them
// an old ReplicaSet with Ready but unavailable pods, and the controller's
// cleanupUnhealthyReplicas scaled them to 0 first: the Services, pinned to
// them, had no endpoint for a minute, or an unpinned restart served the
// release before them. The patch bumps the Deployment's generation, so this
// pass reports progress and the next one marks it Running. A failed write is
// logged: the next pass projects the same values.
func (r *AppReconciler) releasePromotedHold(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) {
	if dep.CreationTimestamp.IsZero() {
		return
	}
	if _, err := r.patchWithoutRolloutHold(ctx, app, dep, dep.DeepCopy()); err != nil {
		logf.FromContext(ctx).Error(err, "lifting a promoted release's hold", "app", app.Name)
	}
}

// pinServedThroughCancel keeps the Services pinned to the served release while
// a canceled, held web image release is rolled back (w4/m320): that release
// never took a request and its serving pods were held, so no candidate pod may
// join an endpoint while the Deployment removes it. The pin (the served network
// recorded as replaced) clears when the restored rollout completes. Only the
// recorded template restores those pods' own revision; a projected one would
// roll new pods the pin would exclude, so without it nothing is pinned.
func (r *AppReconciler) pinServedThroughCancel(ctx context.Context, app *appv1alpha1.App, served *appv1alpha1.ImageNetworkStatus) error {
	if app.Status.PriorServingNetwork != nil {
		return nil
	}
	tmpl, err := r.servedPodTemplate(ctx, app)
	if err != nil {
		return err
	}
	if tmpl != nil && tmpl.Labels[labelRevision] == served.Revision {
		app.Status.PriorServingNetwork = served.DeepCopy()
	}
	return nil
}

// heldReleaseFullSetWait bounds how long a held release waits for all of its
// replicas: its first Ready pod becomes available at the hold's
// minReadySeconds, and from then the Deployment drains a serving pod for each
// available new one (w4/571).
const heldReleaseFullSetWait = time.Duration(webImageHTTPSelectionHoldSeconds)*time.Second - 30*time.Second

// templatePodsReady counts the Ready, non-terminating pods of tmpl, the pod
// template this pass wrote, rather than merely of its release, and when the
// first of them became Ready. A release can
// roll its template more than once (choosing the HTTP port swaps discovery's
// probe on / for the final TCP probe), and the Deployment controller drains
// the replaced template's pod as soon as the new ReplicaSet exists, leaving
// the release with no endpoint until the new pod is Ready (w8/m142 t006). The
// pods are found through the ReplicaSet created for tmpl; until it exists,
// none is Ready.
func (r *AppReconciler) templatePodsReady(ctx context.Context, dep *appsv1.Deployment, tmpl *corev1.PodTemplateSpec) (ready int32, firstReady time.Time) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return 0, firstReady
	}
	var rss appsv1.ReplicaSetList
	if err := r.List(ctx, &rss, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return 0, firstReady
	}
	hash := ""
	for i := range rss.Items {
		rs := &rss.Items[i]
		h := rs.Spec.Template.Labels[appsv1.DefaultDeploymentUniqueLabelKey]
		if h == "" || rs.Spec.Template.Labels[labelRevision] != tmpl.Labels[labelRevision] || !metav1.IsControlledBy(rs, dep) {
			continue
		}
		// The Deployment controller's own match: the template it copied, plus
		// the pod-template-hash label it adds.
		candidate := rs.Spec.Template.DeepCopy()
		delete(candidate.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
		if equality.Semantic.DeepEqual(*candidate, *tmpl) {
			hash = h
			break
		}
	}
	if hash == "" {
		return 0, firstReady
	}
	selector := maps.Clone(dep.Spec.Selector.MatchLabels)
	selector[appsv1.DefaultDeploymentUniqueLabelKey] = hash
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(selector)); err != nil {
		return 0, firstReady
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if !pod.DeletionTimestamp.IsZero() || !podReady(pod) {
			continue
		}
		ready++
		for _, c := range pod.Status.Conditions {
			if c.Type == corev1.PodReady && (firstReady.IsZero() || c.LastTransitionTime.Time.Before(firstReady)) {
				firstReady = c.LastTransitionTime.Time
			}
		}
	}
	return ready, firstReady
}

// rolloutQuotaBlocked reports a rollout whose new pods the workspace quota
// refuses (rolloutQuotaBlockMessage).
func (r *AppReconciler) rolloutQuotaBlocked(ctx context.Context, dep *appsv1.Deployment) bool {
	_, msg := r.rolloutQuotaBlockMessage(ctx, dep)
	return msg != ""
}

// clusterReadError is a failed read of what an image's metadata read needs from
// the cluster first: the Secret of the registry credential, or the build source
// that holds it. No registry was asked, so it says nothing about the image, and
// a short API server fault must not end a deploy: the deploy waits on it
// (imageRegistryWait), and fails as the platform's own once the wait expires
// (w9-routine/178).
type clusterReadError struct{ err error }

func (e *clusterReadError) Error() string { return e.err.Error() }
func (e *clusterReadError) Unwrap() error { return e.err }

// imageRegistryWait keeps a deploy open while the image registry throttles or
// fails a metadata read: a 429, 5xx or network error is transient, and Render
// retries the pull rather than failing the deploy (w4/m243 t008). A read that
// the cluster stopped waits the same way (clusterReadError). The wait's first
// pass records its start (startRegistryWait), and no requeue sleeps past the
// rollout budget it is bounded by (registryWaitExpired).
func (r *AppReconciler) imageRegistryWait(ctx context.Context, app *appv1alpha1.App, err error) (ctrl.Result, bool) {
	now := r.registryReads().now()
	// A read the gate turned away, or that runs off the worker, is neither a
	// failure nor a reason to wait long: the registry is being read, or backing
	// off (registry_read_gate.go).
	if busy, ok := errors.AsType[*registryBusyError](err); ok {
		logf.FromContext(ctx).Info("image registry read deferred", "app", app.Name, "registry", busy.host)
		reason, msg := registryWaitStall(app, err)
		r.setPhaseWith(ctx, app, appv1alpha1.PhaseDeploying, reason, msg, startRegistryWait(app, now))
		return ctrl.Result{RequeueAfter: min(busy.busyRequeue(), registryWaitLeft(app, now))}, true
	}
	_, unread := errors.AsType[*clusterReadError](err)
	transient, failed := errors.AsType[*registry.TransientError](err)
	if !unread && !failed {
		// The read answered (or failed for good).
		r.endRegistryWait(app)
		return ctrl.Result{}, false
	}
	logf.FromContext(ctx).Info("image registry read failed; retrying", "app", app.Name, "error", err.Error())
	reason, msg := registryWaitStall(app, err)
	r.setPhaseWith(ctx, app, appv1alpha1.PhaseDeploying, reason, msg, startRegistryWait(app, now))
	// A credential that could not be read, or that the registry has not loaded
	// yet, is no failure of the registry's: it is re-probed as often as the
	// pull-credential gate does (awaitRegistryCredActive), as its activation
	// takes seconds.
	if unread || errors.Is(err, errRegistryCredentialPending) {
		return ctrl.Result{RequeueAfter: min(registryCredsPendingRequeue, registryWaitLeft(app, now))}, true
	}
	// Consecutive failures of one App back off, whatever the registry's own
	// Retry-After asks for up to 5 minutes: from 30 s after a read that got no
	// answer, from a second or two after a 429 (throttleDelay).
	gate, key := r.registryReads(), app.Namespace+"/"+app.Name
	var backoff time.Duration
	if transient.Status == http.StatusTooManyRequests {
		backoff = spread(throttleDelay(gate.appThrottled(key)))
	} else {
		backoff = registry.RetryDelay(gate.appFailed(key))
	}
	return ctrl.Result{RequeueAfter: min(max(transient.RetryAfter, backoff), imageRegistryRetryMax, registryWaitLeft(app, now))}, true
}

// endRegistryWait ends the App's registry wait: its failures start over, and a
// later wait counts from its own start. A read still kept is another release's.
func (r *AppReconciler) endRegistryWait(app *appv1alpha1.App) {
	dropImageRead[registry.ImageConfig](&r.imageConfigReads, client.ObjectKeyFromObject(app))
	r.registryReads().appSucceeded(app.Namespace + "/" + app.Name)
	app.Status.RegistryWait = nil
}

// registryWaitStall is the Ready reason and message of a registry wait whose
// last read ended in err. A read the gate turned away learns nothing about the
// registry, so the wait keeps saying what its own last read met, unless bex's
// egress proxy is what stops the host's reads (registryBusyError.atProxy).
func registryWaitStall(app *appv1alpha1.App, err error) (reason, msg string) {
	if _, ok := errors.AsType[*clusterReadError](err); ok {
		return reasonImageRegistryUnavailable, imageInternalWaitMessage
	}
	if transient, ok := errors.AsType[*registry.TransientError](err); ok {
		switch {
		case transient.Status == http.StatusTooManyRequests:
			return reasonImageRegistryRateLimited, imageRegistryRateLimitedMessage
		case netutil.ProxyFailed(transient):
			return reasonImageRegistryUnavailable, imageInternalWaitMessage
		}
		return reasonImageRegistryUnavailable, imageRegistryWaitMessage
	}
	if busy, ok := errors.AsType[*registryBusyError](err); ok && busy.atProxy {
		return reasonImageRegistryUnavailable, imageInternalWaitMessage
	}
	if ready := registryWaitReady(app); ready != nil {
		return ready.Reason, ready.Message
	}
	return reasonImageRegistryUnavailable, imageRegistryWaitMessage
}

// registryWaitReady is the Ready condition a registry wait wrote
// (imageRegistryWait), or nil when the App is in none.
func registryWaitReady(app *appv1alpha1.App) *metav1.Condition {
	ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if app.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil ||
		(ready.Reason != reasonImageRegistryUnavailable && ready.Reason != reasonImageRegistryRateLimited) {
		return nil
	}
	return ready
}

// registryWaitBound is how long a release waits on a registry that fails or
// turns away its image metadata read: the deploy's rollout budget.
const registryWaitBound = time.Duration(rolloutBudgetSeconds) * time.Second

// errRegistryCredentialPending is a read of the App's own repository that
// cannot start yet: the per-App credential is minted but the registry has not
// loaded it (registryAuthHeader's ready=false). A service linked to a build
// source reads its image in the pass that mints that credential, so its first
// deploy meets this; it waits like any transient read (imageRegistryWait),
// failing only once registryWaitBound passes (w1/215).
var errRegistryCredentialPending = registry.NewTransientError(errors.New("image registry credential is not active yet"), 0)

// startRegistryWait records when the current release's registry wait began,
// and reports whether status changed. It is the wait's own start, not the
// release's: a git-built image's release starts before its build, which may
// itself take most of the budget. Kept in status, a manager restart does not
// restart it; a newer release starts its own.
func startRegistryWait(app *appv1alpha1.App, now time.Time) bool {
	gen := releaseGeneration(app)
	if wait := app.Status.RegistryWait; wait != nil && wait.Generation == gen {
		return false
	}
	app.Status.RegistryWait = &appv1alpha1.RegistryWaitStatus{Generation: gen, Since: metav1.NewTime(now)}
	return true
}

// registryWaitLeft is what remains of the current release's registry wait
// (at least a second, so a requeue is never immediate), the whole bound before
// it has begun.
func registryWaitLeft(app *appv1alpha1.App, now time.Time) time.Duration {
	wait := app.Status.RegistryWait
	if wait == nil || wait.Generation != releaseGeneration(app) {
		return registryWaitBound
	}
	return max(registryWaitBound-now.Sub(wait.Since.Time), time.Second)
}

// registryWaitExpired reports a registry wait (imageRegistryWait) that has
// outlasted its deploy's rollout budget, counted from the wait's own start
// (startRegistryWait): the registry failed or turned away every read for as
// long as a new instance may take to become healthy. Render fails a deploy
// whose image is "no longer available or reachable" (render.com/docs/rollbacks),
// so such a wait ends as the deploy's failure, not an open deploy that lasts as
// long as the outage (w4/692). A wait not yet begun has not expired.
func registryWaitExpired(app *appv1alpha1.App, err error, now time.Time) bool {
	_, busy := errors.AsType[*registryBusyError](err)
	_, transient := errors.AsType[*registry.TransientError](err)
	_, unread := errors.AsType[*clusterReadError](err)
	wait := app.Status.RegistryWait
	if (!busy && !transient && !unread) || wait == nil || wait.Generation != releaseGeneration(app) {
		return false
	}
	return now.Sub(wait.Since.Time) >= registryWaitBound
}

// registryUnreachableError is the failure of a deploy whose registry wait
// expired (registryWaitExpired), naming the image and its registry. The image
// could not be pulled, so it fails under ReasonImagePullFailed
// (imageMetadataFailureReason), as a refused read does. A wait whose last read
// the registry rate-limited fails as Render's "Rate limited (429 error)", with
// its remedies, rather than as a registry that did not answer (w4/m669), and
// one whose last read never got past bex's proxy (w27/014) or its own cluster
// (clusterReadError) as the platform's failure, as a node's pull does.
func registryUnreachableError(app *appv1alpha1.App, image string, err error) error {
	reason, wait := registryWaitStall(app, err)
	if reason == reasonImageRegistryRateLimited {
		return &unreachableRegistryError{msg: predeploy.RegistryRefusal(image, http.StatusTooManyRequests, predeploy.PullCredential{})}
	}
	if wait == imageInternalWaitMessage {
		return &unreachableRegistryError{msg: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed,
			imageParam(image))}
	}
	return &unreachableRegistryError{msg: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryUnreachable,
		appv1alpha1.DeployReasonParam{Name: "host", Value: predeploy.RegistryHost(image)},
		imageParam(image),
		appv1alpha1.DeployReasonParam{Name: "minutes", Value: strconv.Itoa(int(registryWaitBound / time.Minute))},
	)}
}

type unreachableRegistryError struct{ msg string }

func (e *unreachableRegistryError) Error() string { return e.msg }

// imageRegistryRetry and imageRegistryRetryMax bound a throttled read's
// requeue, whatever Retry-After the registry names.
const (
	imageRegistryRetry    = registry.RetryFirst
	imageRegistryRetryMax = registry.RetryMost

	imageRegistryWaitMessage        = "Waiting for the image registry to answer the image metadata read; bex retries it automatically"
	imageInternalWaitMessage        = "Waiting to read the image metadata: an internal system error stopped the read, not a problem with your code or settings; bex retries it automatically"
	imageRegistryRateLimitedMessage = "Waiting for the image registry: it rate-limited the image metadata read (HTTP 429); bex retries it automatically"
)

// imageTooLargeError refuses a prebuilt image whose compressed layers total
// more than Render's 10 GB (appv1alpha1.MaxImageCompressedBytes, w4/734)
// before any node pulls it. One oversized image could otherwise fill a shared
// node's disk. A bex build's own image is not refused: the limit is Render's
// rule for deploying an image.
type imageTooLargeError struct{ msg string }

func (e *imageTooLargeError) Error() string { return e.msg }

// newImageTooLargeError names image and its compressed size in GB, rounded up
// to the hundredth so a size just over the limit never reads as 10.00 GB.
func newImageTooLargeError(image string, size int64) error {
	const hundredthGB = 10_000_000
	hundredths := (size + hundredthGB - 1) / hundredthGB
	return &imageTooLargeError{msg: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageTooLarge,
		imageParam(image),
		appv1alpha1.DeployReasonParam{Name: "size", Value: fmt.Sprintf("%d.%02d", hundredths/100, hundredths%100)},
	)}
}

// imageMetadataFailureReason is the reason a failed image metadata read fails
// its deploy under. A registry refusal (missing image or tag, refused
// credential) is what Render reports as Image Pull Failed, so it fails under
// ReasonImagePullFailed and bex-api emits image_pull_failed for it (w2/072),
// as does an image without the hosting platform or one bex cannot read
// (registry.UnusableImageError, w9-routine/178), a registry that never answered
// within the deploy's rollout budget (registryUnreachableError, w4/692) and an
// image over the size limit (imageTooLargeError, w4/734); any other failure
// stays ImageMetadataUnavailable.
func imageMetadataFailureReason(err error) string {
	_, refused := errors.AsType[*registry.RefusedError](err)
	_, unusable := errors.AsType[*registry.UnusableImageError](err)
	_, unreachable := errors.AsType[*unreachableRegistryError](err)
	_, tooLarge := errors.AsType[*imageTooLargeError](err)
	if refused || unusable || unreachable || tooLarge {
		return appv1alpha1.ReasonImagePullFailed
	}
	return reasonImageMetadataUnavailable
}

// reasonImageMetadataUnavailable is a release whose image metadata is not
// available: a read that failed for neither the registry's nor the image's sake
// (imageMetadataFailureReason), or a served release with no recorded network.
const reasonImageMetadataUnavailable = "ImageMetadataUnavailable"

// imageReadFailed opens the Ready message of a release whose image metadata
// read failed before dispatch while the prior release serves
// (failBeforeDispatch).
const imageReadFailed = "the latest image could not be read"

// imageReadFailureRecorded reports that the current release's image metadata
// read failed before any of its pods were dispatched, over a release that
// served, and failBeforeDispatch recorded it as the release's Rollout verdict
// under a reason imageMetadataFailureReason returns. That verdict makes the
// release final, as a failed deploy is on Render: a dispatch would only hold
// it off the pod template (actHoldVerdict). So a later pass neither reads the
// registry again nor stops at the failure: it holds the serving release
// (w32/m419). The next deploy is a new release and reads its image afresh.
func imageReadFailureRecorded(app *appv1alpha1.App) bool {
	if !failedRolloutOverServed(app) {
		return false
	}
	return imageReadVerdict(app) != nil
}

// firstImageReadFailure is the verdict of a first release whose image metadata
// read failed before dispatch (failBeforeDispatch), nil for any other release.
// It is final, as imageReadFailureRecorded's is: only a newer release reads its
// image again.
func firstImageReadFailure(app *appv1alpha1.App) *metav1.Condition {
	if !failedFirstRelease(app) {
		return nil
	}
	return imageReadVerdict(app)
}

// imageReadVerdict is the Rollout condition when a failed image metadata read
// wrote it (imageMetadataFailureReason), nil otherwise.
func imageReadVerdict(app *appv1alpha1.App) *metav1.Condition {
	verdict := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
	if verdict == nil || verdict.Reason != appv1alpha1.ReasonImagePullFailed && verdict.Reason != reasonImageMetadataUnavailable {
		return nil
	}
	return verdict
}

// imageParam is the {image} value of a deploy reason.
func imageParam(image string) appv1alpha1.DeployReasonParam {
	return appv1alpha1.DeployReasonParam{Name: "image", Value: image}
}

// imageRefusalError says in plain words why the registry refused an image's
// metadata read, or why bex cannot run what it served, naming the image and what
// to check, in the style of the startup diagnosis (w4/534); the raw "image
// metadata request returned status 404" named neither. Registry bodies and
// tokens never reach it. Any other error is returned unchanged. cred is what the
// read carried (readCredential).
func imageRefusalError(image string, err error, cred predeploy.PullCredential) error {
	if errors.Is(err, netutil.ErrDisallowedPort) {
		// The proxy (not the registry) refused the read: no registry status
		// exists, so the status-templated refusal would read "HTTP 0". Name
		// the port policy instead, which is the user's fix.
		return fmt.Errorf("the image %s names a registry port the egress proxy does not allow: external registries must serve HTTPS on TCP 443", image)
	}
	if refused, ok := errors.AsType[*registry.RefusedError](err); ok {
		return errors.New(predeploy.RegistryRefusal(image, refused.Status, cred))
	}
	if unusable, ok := errors.AsType[*registry.UnusableImageError](err); ok {
		if unusable.Platform != "" {
			return errors.New(appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePlatform,
				imageParam(image), appv1alpha1.DeployReasonParam{Name: "platform", Value: unusable.Platform}))
		}
		return errors.New(appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageUnreadable,
			imageParam(image), appv1alpha1.DeployReasonParam{Name: "cause", Value: unusable.Error()}))
	}
	return err
}

// readCredential is the registry credential app's read of image carried: its
// own, or its build source's when the image is the source's
// (externalImageCredentials).
func (r *AppReconciler) readCredential(ctx context.Context, app *appv1alpha1.App, image string) predeploy.PullCredential {
	holder, external, err := r.externalImageCredentials(ctx, app, image)
	if err != nil || !external {
		holder = app
	}
	return predeploy.PullCredential{Held: holder.ReleasePullSecret() != "", OnSource: predeploy.ImageOnSource(app)}
}

// platformPullFailure is the stall text for a pull failure of an image in the
// platform's own registry: a build. own is false for any other image, whose
// failure names the image and its registry's answer (predeploy.UserPullFailure),
// since those are the user's to fix.
//
// A build's failure used to print the kubelet's line verbatim, cluster-internal
// registry host and containerd error included, and for a missing manifest it
// never said the one thing that matters: retention removed the build, so no
// retry will find it (w8/m156). The registry keeps a bounded history; a
// release whose build fell out of it has to be built again. The cause is
// shared with the pre-deploy plane.
func (r *AppReconciler) platformPullFailure(image, kubelet string) (msg string, own bool) {
	build, own := r.platformBuild(image)
	if !own {
		return "", false
	}
	cause, advice := predeploy.BuildPullCause(build, kubelet)
	if advice != "" {
		cause += ". " + advice
	}
	return cause, true
}

// platformBuild is image's short form when it is a build in the platform's
// own registry: the repository and tag, without the registry host or digest.
// ok is false for any other image. It is the pre-deploy plane's
// predeploy.BuildImage.
func (r *AppReconciler) platformBuild(image string) (string, bool) {
	if _, _, ok := r.platformRepoReference(image); !ok {
		return "", false
	}
	build, _, _ := strings.Cut(strings.TrimPrefix(image, r.Registry+"/"), "@")
	return build, true
}
