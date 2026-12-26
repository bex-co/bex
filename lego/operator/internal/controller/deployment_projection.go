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
	"cmp"
	"context"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	"github.com/bex-co/bex/lego/types/renderenv"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/healthprobe"
)

// podReady reports the pod's PodReady condition. Readiness is what the App and
// KeyValue reconcilers count to decide a rollout has converged — a pod that
// exists but is not PodReady is not yet serving.
func podReady(pod *corev1.Pod) bool {
	c := podReadyCondition(pod)
	return c != nil && c.Status == corev1.ConditionTrue
}

// currentRevisionPodsReady closes the window where a Pod has already crashed
// but the workload controller has not yet lowered its availability counters. A
// missing pod list is treated as inconclusive so startup/fake clients still
// rely on the authoritative Deployment/StatefulSet status; once
// current-revision pods are visible, every desired replica must have
// PodReady=true. Pods carrying no matching revision label are skipped when
// revision is set; an empty revision counts every selected pod. Shared by
// deploymentPodsReady and keyValuePodsReady, which differ only in selector and
// revision-label key.
func currentRevisionPodsReady(
	ctx context.Context,
	reader client.Reader,
	namespace string,
	selector map[string]string,
	revisionKey, revision string,
	replicas int32,
) bool {
	var pods corev1.PodList
	if err := reader.List(ctx, &pods, client.InNamespace(namespace), client.MatchingLabels(selector)); err != nil {
		return true
	}
	var current, ready int32
	for i := range pods.Items {
		pod := &pods.Items[i]
		if !pod.DeletionTimestamp.IsZero() || (revision != "" && pod.Labels[revisionKey] != revision) {
			continue
		}
		current++
		if podReady(pod) {
			ready++
		}
	}
	return current == 0 || ready >= replicas
}

// Health-check timing. Every value here mirrors a number Render documents, so
// an app Render deploys without complaint also deploys here.
//
// Render pulls an instance from rotation after 15s of consecutive failed
// checks, so the readiness probe runs every 5s and fails after 3 (w8/189; it
// kept Kubernetes' 10s period, a 30s removal, until then). Startup runs every
// second and liveness every 10s: they spend the 15-minute rollout and 60-second
// restart budgets, which their derived thresholds keep exact. Existing
// Deployments adopt the 5s readiness and 1s startup periods on the pass that
// changes their template for another reason, not on operator upgrade
// (applyDeploymentSpec).
const (
	// healthCheckTimeoutSeconds is Render's budget: "Render considers a check
	// successful if the instance responds with a 2xx or 3xx status code within
	// five seconds." Kubernetes would otherwise default this to 1s, which no
	// server-side-rendered page reliably meets — it produces a permanently
	// flapping pod rather than an honest failure.
	healthCheckTimeoutSeconds int32 = 5

	// healthCheckPeriodSeconds is how often the liveness probe runs.
	healthCheckPeriodSeconds int32 = 10

	// healthCheckReadinessPeriodSeconds is how often the readiness probe runs.
	// With Kubernetes' default failureThreshold of 3 an instance leaves rotation
	// after 15s of consecutive failures, as on Render (w8/189).
	healthCheckReadinessPeriodSeconds int32 = 5
	// healthCheckReadinessFailureThreshold is Kubernetes' default, set explicitly
	// so the 15s removal cannot drift with it.
	healthCheckReadinessFailureThreshold int32 = 3

	// rolloutBudgetSeconds is how long a new pod may take to first report
	// healthy: deploybudgets.RolloutBudget in seconds. Render cancels the
	// deploy past that window and keeps routing to the existing instances.
	//
	// THREE timers bound a rollout, in two roles:
	//
	//   mechanism — the startupProbe budget below (periodSeconds ×
	//               failureThreshold) and Deployment.spec.progressDeadlineSeconds,
	//               both derived from this constant so they are one number,
	//               plus the whole release's window counted from its recorded
	//               rollout start (releaseWindowPassed, w5/m817), because the
	//               progress deadline restarts on every instance that is ready.
	//   observer  — bex-api's DeployGateTimeout (deploybudgets, 18m), which
	//               watches the rollout from the control plane, timed from
	//               the same rollout start, and is
	//               deliberately LONGER, so the mechanism's own specific
	//               verdict lands before the generic health-gate message. That
	//               follows the rule its sibling gates already use (build Jobs
	//               120m → gate 125m, pre-deploy 30m → 35m).
	//
	// The observer's canonical value lives in deploybudgets beside this one's,
	// with the test that pins their relationship; before, each side held the
	// other's number as a copied literal and either could move alone.
	//
	// Before m80 the three read ∞ / 600s (the Kubernetes default, never set) /
	// 180s, so the real budget was 3 minutes — the accidental minimum of three
	// unrelated choices, none of them Render's.
	rolloutBudgetSeconds = int32(deploybudgets.RolloutBudget / time.Second)

	// startupPeriodSeconds is how often the startup probe runs while an
	// instance starts. Every second between the server listening and the first
	// passing check delays the deploy: at 10s, production's disk deploys spent
	// 7-9s of their downtime there (w6/m547 t001), and every other web deploy
	// went live 8.5s (p50) after its app started (w22/m1175). The probe stops
	// once it passes, so the extra checks run only during a start. Readiness
	// keeps its 5s period, because the kubelet runs it as soon as startup
	// passes. Liveness keeps 10s.
	startupPeriodSeconds int32 = 1

	// healthCheckStartupFailureThreshold spends rolloutBudgetSeconds at
	// startupPeriodSeconds. Derived, never written as a literal, so the
	// budget cannot drift away from progressDeadlineSeconds.
	healthCheckStartupFailureThreshold = rolloutBudgetSeconds / startupPeriodSeconds

	// livenessRestartWindowSeconds is Render's restart stage: a check that
	// keeps failing for 60 seconds gets the instance restarted.
	livenessRestartWindowSeconds int32 = 60

	// healthCheckLivenessFailureThreshold spends livenessRestartWindowSeconds
	// at healthCheckPeriodSeconds. Derived, like the startup threshold, so the
	// window cannot silently drift if the period ever changes. Set on the
	// probe explicitly — unlike readiness, liveness cannot inherit
	// Kubernetes' default threshold of 3 (30s), half the documented window.
	healthCheckLivenessFailureThreshold = livenessRestartWindowSeconds / healthCheckPeriodSeconds
)

// deploymentParams bundles the inputs the Deployment projection needs beyond
// the App itself — the reconcile-time decisions (which image won, how many
// replicas the autoscaler settled on) and the reconciler's own configuration.
// Kept as a struct, like clusterParams in database_controller.go, so the
// projection stays a pure function the tests can drive without a cluster.
type deploymentParams struct {
	image    string
	port     int
	replicas int32
	// keyValueLinks maps a Key Value connection Secret the env names to the
	// release's own copy of it (keyValueLinkCopies, release_keyvalue_links.go).
	keyValueLinks map[string]string
	// worker is a background_worker: it runs the image with no HTTP port, so it
	// declares no container port and gets no readiness probe.
	worker bool
	// verifyImage stamps the admission webhook's opt-in label
	// (BEX_TENANT_SIGNING_KEY_SECRET).
	verifyImage bool
	pullSecrets []corev1.LocalObjectReference
	// baseDomain is the reconciler's platform domain: the probe Host's
	// fallback (healthProbeHost).
	baseDomain string
	// launch is the selected or served release's recorded launch, if any.
	launch launchMode
	// webConcurrency is the WEB_CONCURRENCY default, 0 for none
	// (web_concurrency.go).
	webConcurrency int
	// servingPortEnv gives a native Python, Ruby or Rust service its
	// runtime's port variable at the serving port (servingPortDefault).
	servingPortEnv bool
	// renderAPIURL is "<BEX_API_PUBLIC_URL>/v1" when the operator sets
	// BEX_API_PUBLIC_URL and the service does not configure RENDER_API_URL
	// itself (w6/m720; ADR018). Empty adds nothing. Adopted lazily on stored
	// templates so turning it on rolls no service by itself.
	renderAPIURL string
	// userNamespaces is BEX_RENDER_V1_USER_NAMESPACES (appHostUsers).
	userNamespaces bool
	// platform carries the Render default variables' inputs that do not come
	// from the App (platform_env.go).
	platform platformEnvInputs
	// storedCache is the edge-cache sidecar, and its leftovers, a template
	// stored before w3/m489 carries, kept as stored while nothing else about
	// the template changes (applyDeploymentSpec); nil projects none. Caching
	// runs in its own tier since then (edge_cache.go).
	storedCache *storedEdgeCache
	// healthProbeImage is the image the no-redirect health probe is installed
	// from; "" probes with the kubelet's HTTP check instead (health_probe.go).
	healthProbeImage string
	// healthProbeInstall is the installer's resources a template stored
	// before w6/170 carries, kept while nothing else about the template
	// changes (applyDeploymentSpec); nil gives it the app container's CPU
	// (healthProbeInstallResources).
	healthProbeInstall *corev1.ResourceRequirements
	// healthProbeImageVolume mounts the helper from an image volume of
	// healthProbeImage instead of installing it with an init container
	// (BEX_HEALTH_PROBE_IMAGE_VOLUME, healthProbeImageVolume). A stored
	// template keeps its own form while nothing else about it changes.
	healthProbeImageVolume bool
	// keptHealthPath is the HTTP path a template stored before w8/406 still
	// probes on a private service, kept while nothing else about the template
	// changes (applyDeploymentSpec); "" for none.
	keptHealthPath string
	// agentlessHTTPProbe keeps a stored kubelet HTTP probe that sends no
	// User-Agent (projected before w8-routine/437) while nothing else about
	// the template changes (applyDeploymentSpec); false sends Render's.
	agentlessHTTPProbe bool
	// readinessPeriod overrides the readiness probe period while a stored
	// template still carries its previous one (applyDeploymentSpec); 0 = current.
	readinessPeriod int32
	// startupPeriod overrides the startup probe period the same way
	// (startupPeriodSeconds); 0 = current.
	startupPeriod int32
	// diskNode is the node a disk-bearing App's volume is attached to, which
	// its next instance prefers (preferDiskNode); "" for none known.
	diskNode string
	// diskMove is where a disk made before w6/m558 is also mounted
	// (diskMountPaths); the zero value for none.
	diskMove diskMove
	// diskOwner is the non-root runtime UID/GID to chown a newly created
	// disk's fresh mount root to (disk_ownership.go, w6/m716); nil for root
	// images, pre-existing disks, or diskless services.
	diskOwner *diskOwnership
	// diskChownImage is the bex helper image that runs /disk-chown; "" omits
	// the init container. Stored templates keep their own helper image across
	// operator upgrades until the next roll (keepStoredTemplate).
	diskChownImage string
	// openPortCheck is a first web image release whose template must not
	// depend on the HTTP port discovery chooses (checksAnyOpenPort, w4/m350).
	openPortCheck bool
	// drainCheck runs the preStop drain through the health-probe helper, which
	// skips the wait for an instance whose own health check fails (w4/m353);
	// false keeps the plain preStop sleep (applyDeploymentSpec).
	drainCheck bool
	// livenessGrace gives a health-checked drain's liveness probe its own
	// grace period (livenessTerminationGracePeriodSeconds, w4/m353 t007);
	// false keeps the pod's for a stored template without it.
	livenessGrace bool
	// managedOIDC is the release's token mounts (managed_oidc.go); the zero
	// value for none.
	managedOIDC oidcMounts
	// spread places the instances on distinct nodes (instance_spread.go).
	// applyDeploymentSpec sets it, keeping a stored template's own while
	// nothing else about the template changes.
	spread bool
	// sshHelper is an App the SSH gateway opens sessions on, whose pods
	// carry bex's helpers for its file transfer (sshHelperEligible, w6/m996).
	sshHelper bool
}

// usesHealthProbeBinary reports whether the App's pods carry bex's
// health-probe helper: a web service with a Health Check Path (the
// no-redirect HTTP check), one checking any open port, or one whose drain
// checks its health first, on an operator that knows its own image.
func (p deploymentParams) usesHealthProbeBinary(app *appv1alpha1.App) bool {
	return !p.worker && (p.healthPath(app) != "" || p.openPortCheck || p.drainCheck) && p.healthProbeImage != ""
}

// carriesHelpers reports whether the App's pods mount bex's helper directory
// at healthProbeMountPath: for the health probe (usesHealthProbeBinary), or
// for the ssh-helper the SSH gateway execs for scp and sftp (w6/m996), on an
// operator that knows its own image.
func (p deploymentParams) carriesHelpers(app *appv1alpha1.App) bool {
	return p.usesHealthProbeBinary(app) || p.sshHelper && p.healthProbeImage != ""
}

// sshHelperEligible reports an App the SSH gateway opens sessions on: a web
// service, private service or background worker on a paid plan, the rule of
// bex-api's sshEligible. Its pods carry bex's ssh-helper, which serves the
// `sftp` subsystem that `scp -s`, `scp` and `sftp` open (w6/m996). Suspension
// is left out: a suspended App runs no pod to carry anything.
func sshHelperEligible(app *appv1alpha1.App) bool {
	return !isFreeApp(app) && appv1alpha1.TypeSupportsScaling(app.Spec.Type)
}

// healthPath is the path the App's HTTP health check GETs: a web service's
// Health Check Path, else a stored template's kept one, else "" for the TCP
// check. A private service's stored path has no effect: Render gives it the
// TCP check only (w8/406).
func (p deploymentParams) healthPath(app *appv1alpha1.App) string {
	return cmp.Or(app.Spec.HTTPHealthCheckPath(), p.keptHealthPath)
}

// usesOpenPortCheck reports the any-open-port check on an operator that can
// install its helper.
func (p deploymentParams) usesOpenPortCheck(app *appv1alpha1.App) bool {
	return p.openPortCheck && p.usesHealthProbeBinary(app)
}

// checksAnyOpenPort reports a release whose pod template must be the same
// whichever port HTTP discovery chooses (w4/m350): the first release of a web
// service whose image chooses its own HTTP port, with no Health Check Path.
// Discovery used to move its TCP probe and container ports from the declared
// port to the one found, rolling a second ReplicaSet on the first deploy, and
// the first instance could never become Ready on a port nothing listened on.
// Such a release checks Render's default, any open port, and pins no container
// port, so discovery moves only the Services and the route. The choice is kept
// for the release once its stored template carries it, so going live does not
// roll it again. A release over a serving one that discovers its port checks
// the same way (w4/m320): the hold and the Services' pin, not its probe, keep
// it out of traffic until promotion, so discovery does not roll the template a
// second time and start another instance. Later releases with a known port
// keep the TCP probe on it.
func checksAnyOpenPort(stored corev1.PodTemplateSpec, app *appv1alpha1.App, p deploymentParams) bool {
	if p.worker || p.healthProbeImage == "" || app.Spec.HTTPHealthCheckPath() != "" ||
		!discoversWebImagePort(app) {
		return false
	}
	if stored.Labels[labelRevision] == releaseRevision(app) && storedChecksOpenPort(stored.Spec) {
		return true
	}
	return app.Status.ActiveRevision == "" && app.Status.ServingNetwork == nil || webImageHTTPSelectionGuardsServing(app)
}

// storedChecksOpenPort reports a stored pod spec whose app container checks any
// open port.
func storedChecksOpenPort(spec corev1.PodSpec) bool {
	for _, c := range spec.Containers {
		if c.Name == appContainerName && c.StartupProbe != nil {
			return healthProbeChecksOpenPort(c.StartupProbe.Exec)
		}
	}
	return false
}

// appPodLabels builds the pod template's label set.
//
// The Deployment *selector* stays labelApp-only and must not gain these: a
// selector is immutable, so adding a label here that also entered the selector
// would break every existing Deployment the moment the label appeared.
func appPodLabels(app *appv1alpha1.App, verifyImage bool) map[string]string {
	labels := map[string]string{
		labelApp:      app.Name,
		labelAppID:    appIDOrName(app),
		labelRevision: releaseRevision(app),
	}
	// Propagated so NetworkPolicy selectors can express "allow same-workspace".
	if ws := app.Labels[labelWorkspace]; ws != "" {
		labels[labelWorkspace] = ws
	}
	if verifyImage {
		labels[execution.LabelVerifyImage] = execution.VerifyImageEnabled
	}
	// The environment's network boundary selects pods by their environment id,
	// which an isolation toggle never changes (w4/m342). The isolation label
	// itself is not projected: it reaches running pods in place
	// (relabelAppPods), so a toggle rolls nothing.
	if env := app.Labels[labelEnvironment]; env != "" {
		labels[labelEnvironment] = env
	}
	// The App's region rides along as metadata (w4/m712; no policy selects
	// it since w10/m1020). Like the environment, it reaches running pods in
	// place (relabelAppPods), and an existing Deployment's template takes
	// either only when it rolls for another reason (holdIsolationLabel): a
	// region stamp or an environment move rolls no pod, even when the stored
	// template lags values adopted lazily (keepStoredTemplate, w10/m1180).
	return appPolicyLabels(app, withRegion(labels, app))
}

const appContainerName = appv1alpha1.ReleaseRecordAppContainer

// servingPortName names a configured-port App's listener on its pods and on
// both stable Services.
const servingPortName = "bex-http"

// launchMode is how a release's app container launches the saved StartCommand.
type launchMode string

const (
	launchUnknown launchMode = ""      // no recorded evidence: the saved source decides
	launchShell   launchMode = "shell" // the app container runs it through the shell
	launchImage   launchMode = "image" // the image's own entrypoint, which a native/buildpack build bakes it into
	// launchNativeArgs passes it as `/bin/bash -c` arguments to the image's own
	// entrypoint: a native build source's image has native-init and no CMD. A
	// cron's own command on a native image launches this way too (w8/350).
	launchNativeArgs launchMode = "native-args"
)

// nativeStartArgs is a native image's CMD for command (build.shellJSON),
// as container args with Kubernetes' $(VAR) expansion escaped.
func nativeStartArgs(command string) []string {
	args := build.NativeStartArgv(command)
	for i := range args {
		args[i] = execution.KubernetesLiteral(args[i])
	}
	return args
}

// shellRunsStartCommand reports whether the app container running image must
// launch the saved StartCommand itself (the Docker Command override) rather
// than keep the image's own entrypoint. A recorded launch decides first (a
// release whose artifact predates the saved source: selectedRuntime). Then the
// saved prebuilt image actually being run gets the override whatever build
// settings it retains from a native source (w4/m202). Otherwise the builder
// decides: bex has no control over an opaque Dockerfile image's ENTRYPOINT/CMD,
// while a native or buildpack build bakes the command into its image's CMD.
func shellRunsStartCommand(app *appv1alpha1.App, image string, recorded launchMode) bool {
	switch recorded {
	case launchShell:
		return true
	case launchImage, launchNativeArgs:
		return false
	}
	if runsPrebuiltImage(app, image) {
		return true
	}
	b := effectiveBuilder(app.Spec)
	return b != build.BuilderNative && b != build.BuilderBuildpack
}

// runsPrebuiltImage reports whether image is the App's saved prebuilt image: the
// saved reference itself, or another one in its repository, such as the digest
// a release pins its tag to (w1/301) or a deploy's image override. A native or
// buildpack artifact lives in the platform registry's own repository.
func runsPrebuiltImage(app *appv1alpha1.App, image string) bool {
	return app.Spec.Repo == "" && app.Spec.Image != "" &&
		(image == app.Spec.Image || sameExternalImageRepo(app.Spec.Image, image))
}

// servesImageProgram reports that stored is the serving release's template on
// its prebuilt image, rendered without the saved command by an operator before
// w1/301. The release keeps the program it runs, so the operator upgrade rolls
// no service; its next deploy or Restart runs the command.
func servesImageProgram(stored corev1.PodTemplateSpec, app *appv1alpha1.App, image string) bool {
	if app.Spec.StartCommand == "" || app.Status.ActiveRevision != releaseRevision(app) || !runsPrebuiltImage(app, image) {
		return false
	}
	return slices.ContainsFunc(stored.Spec.Containers, func(c corev1.Container) bool {
		return c.Name == appContainerName && c.Image == image && containerLaunch(&c) == launchUnknown
	})
}

// runsNativeEntrypoint reports whether a command run on image is passed to
// the image's entrypoint as its arguments, as a native service's start
// command is: the entrypoint is native-init (w8/m88), which first links the
// secret files mounted for the run into the service root (w8/348), so a
// cron's own command and a pre-deploy command see them too (w8/350). A
// recorded launch decides first. Otherwise image must be app's native build:
// not the saved prebuilt image, and not a release without a start command,
// which a native build refuses (a rollback across a runtime change).
func runsNativeEntrypoint(app *appv1alpha1.App, image string, recorded launchMode) bool {
	switch recorded {
	case launchNativeArgs:
		return true
	case launchShell:
		return false
	}
	return app.Spec.StartCommand != "" && !shellRunsStartCommand(app, image, launchUnknown) &&
		effectiveBuilder(app.Spec) == build.BuilderNative
}

// containerLaunch is how a projected app container launches its command: in
// place of the image's program (launchShell), as arguments to its entrypoint
// (launchNativeArgs), or as the image's own CMD, whose builder decides
// (launchUnknown).
func containerLaunch(c *corev1.Container) launchMode {
	switch {
	case len(c.Command) > 0:
		return launchShell
	case len(c.Args) > 0:
		return launchNativeArgs
	}
	return launchUnknown
}

// appContainerEnv is the app container's env: the user's literals, Render's
// platform set, the WEB_CONCURRENCY, RENDER_API_URL and serving-port defaults,
// then PORT.
func appContainerEnv(app *appv1alpha1.App, p deploymentParams) []corev1.EnvVar {
	in := p.platform
	in.baseDomain = p.baseDomain
	env := withWebConcurrency(withPlatformEnv(withKeyValueLinkCopies(appEnv(app, p.port), p.keyValueLinks), platformEnv(app, in)), p.webConcurrency)
	env = withRenderAPIURL(env, p.renderAPIURL)
	return withServingPortDefault(env, app.Spec.Runtime, p.port, p.servingPortEnv)
}

// appContainer projects the App onto its single "app" container.
// probeHost is the Host header its HTTP health probes send ("" for none).
func appContainer(app *appv1alpha1.App, p deploymentParams, probeHost string) corev1.Container {
	var ports []corev1.ContainerPort
	if !p.worker && !p.usesOpenPortCheck(app) {
		ports = []corev1.ContainerPort{{Name: servingPortName, ContainerPort: int32(p.port)}}
		if app.Spec.HasImagePorts() && app.Status.ImageNetwork != nil {
			ports = make([]corev1.ContainerPort, 0, len(app.Status.ImageNetwork.Ports))
			for _, port := range app.Status.ImageNetwork.Ports {
				ports = append(ports, corev1.ContainerPort{ContainerPort: port, Protocol: corev1.ProtocolTCP})
			}
		}
	}
	container := corev1.Container{
		Name:            appContainerName,
		Image:           p.image,
		ImagePullPolicy: tenantImagePullPolicy,
		Env:             appContainerEnv(app, p),
		EnvFrom:         envFromSources(app),
		Ports:           ports,
		Resources:       resourcesForTier(app.Spec.Tier),
		SecurityContext: appSecCtx(app.Spec),
	}
	switch {
	case app.Spec.StartCommand == "":
	case p.launch == launchNativeArgs:
		container.Args = nativeStartArgs(app.Spec.StartCommand)
	case shellRunsStartCommand(app, p.image, p.launch):
		container.Command = shellCommand(app.Spec.StartCommand)
	}
	// Health-gating: a non-worker service speaks HTTP, so gate pod readiness on
	// spec.healthCheckPath — Render's health check. A failure pulls the pod out
	// of the Service until it recovers.
	//
	// Render's ONE health check carries three consequences (gate the deploy,
	// drop from rotation, restart) where Kubernetes has three probes. Loading
	// all of it onto readiness — as this did before m80 — welds boot behavior
	// to steady-state behavior, so neither can be tuned without wrecking the
	// other. Split them:
	//
	//   startupProbe  — owns boot, with Render's full 15-minute budget. While
	//                   it runs kubelet suspends readiness (and liveness),
	//                   which is what makes that budget real.
	//   readinessProbe — owns steady state, strict, once boot has succeeded.
	//   livenessProbe  — Render's restart stage: 60s of consecutive failures
	//                    restarts the container in place.
	//
	// The liveness contract (decided in m81/t001) is unconditional parity —
	// the same rule Render applies, with the same absence of per-service
	// control. The restart-spiral hazard that deferred it from m80 (a service
	// that merely slows under load gets restarted into a cold start, making
	// the next probe slower still) is bounded two ways: kubelet suspends
	// liveness while the startupProbe runs, so a slow boot gets the full 15
	// minutes rather than a kill chain; and in TCP mode the probe is a
	// kernel-level connect that never invokes the tenant's handler, so an
	// expensive SSR route cannot fail it — in HTTP mode the hazard is
	// Render's own documented behavior, carried as parity. The rejected
	// alternative — liveness only on an explicit healthCheckPath — would deny
	// TCP-mode services the restart Render gives them to avoid a hazard that
	// mode does not have, at the price of a mode distinction Render users
	// never have to learn.
	if !p.worker {
		httpPath := p.healthPath(app)
		path := httpPath
		if path == "" && webImageHTTPSelectionGuardsServing(app) {
			// Only without the helper image (checksAnyOpenPort covers the
			// rest, w4/m320): a binary listener can pass TCP readiness and let
			// the Deployment drain the serving release before HTTP discovery
			// finishes. A first release has nothing to drain, so it keeps the
			// final TCP probe: switching it after discovery would roll a
			// second ReplicaSet for no reason (w2/078).
			path = "/"
		}
		handler := healthCheckHandler(path, p.port, probeHost)
		if p.agentlessHTTPProbe && handler.HTTPGet != nil {
			handler.HTTPGet.HTTPHeaders = slices.DeleteFunc(handler.HTTPGet.HTTPHeaders, isProbeUserAgent)
		}
		if p.usesHealthProbeBinary(app) {
			switch {
			case p.usesOpenPortCheck(app):
				handler = healthProbeOpenPortHandler()
			case httpPath != "":
				handler = healthProbeExecHandler(httpPath, p.port, probeHost)
			}
		}
		startupPeriod := cmp.Or(p.startupPeriod, startupPeriodSeconds)
		container.StartupProbe = &corev1.Probe{
			ProbeHandler:     handler,
			TimeoutSeconds:   healthCheckTimeoutSeconds,
			PeriodSeconds:    startupPeriod,
			FailureThreshold: rolloutBudgetSeconds / startupPeriod,
		}
		container.ReadinessProbe = &corev1.Probe{
			ProbeHandler:     handler,
			TimeoutSeconds:   healthCheckTimeoutSeconds,
			PeriodSeconds:    cmp.Or(p.readinessPeriod, healthCheckReadinessPeriodSeconds),
			FailureThreshold: healthCheckReadinessFailureThreshold,
		}
		container.LivenessProbe = &corev1.Probe{
			ProbeHandler:     handler,
			TimeoutSeconds:   healthCheckTimeoutSeconds,
			PeriodSeconds:    healthCheckPeriodSeconds,
			FailureThreshold: healthCheckLivenessFailureThreshold,
		}
	}
	if p.carriesHelpers(app) {
		container.VolumeMounts = append(container.VolumeMounts, healthProbeMount(p.healthProbeImageVolume))
	}
	return container
}

// healthCheckHandler builds the probe handler all three probes share, so they
// can never disagree about what "healthy" means for a given App.
//
// The two modes are Render's. An unset healthCheckPath means the platform has
// not been told what healthy looks like, so it asks only the question it can
// answer honestly — is the process listening — exactly as Render does: "By
// default, health checks are TCP socket probes to one of your service's open
// ports." Setting a path is the opt-in to the stricter HTTP check.
//
// Defaulting the empty case to GET / instead (bex's behavior before m80) is not
// a harmless guess: Kubernetes scores an HTTP probe healthy only on
// 200 <= code < 400, so a service whose root is a legitimate 404 — an API with
// no root route — could never become Ready, and could never deploy, while the
// same service deploys on Render untouched.
//
// host is the Host header an HTTP probe sends (healthProbeHost); TCP mode has no
// header to carry it. It deliberately never becomes HTTPGetAction.Host: that
// field moves the connection itself, so the probe would test the public route
// (and the release already serving it) instead of this pod.
//
// An HTTP probe also sends Render's User-Agent (healthprobe.UserAgent,
// w8-routine/437), which the kubelet sends in place of its own kube-probe.
func healthCheckHandler(path string, port int, host string) corev1.ProbeHandler {
	if path == "" {
		return corev1.ProbeHandler{
			TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt(port)},
		}
	}
	get := &corev1.HTTPGetAction{Path: path, Port: intstr.FromInt(port)}
	if host != "" {
		get.HTTPHeaders = append(get.HTTPHeaders, corev1.HTTPHeader{Name: probeHostHeader, Value: host})
	}
	get.HTTPHeaders = append(get.HTTPHeaders, corev1.HTTPHeader{Name: probeUserAgentHeader, Value: healthprobe.UserAgent})
	return corev1.ProbeHandler{HTTPGet: get}
}

const (
	probeHostHeader      = "Host"
	probeUserAgentHeader = "User-Agent"
)

func isProbeUserAgent(h corev1.HTTPHeader) bool { return h.Name == probeUserAgentHeader }

// storedAgentlessHTTPProbe reports a stored app container whose kubelet HTTP
// probe sends no User-Agent: one projected before w8-routine/437.
func storedAgentlessHTTPProbe(spec corev1.PodSpec) bool {
	for _, c := range spec.Containers {
		if c.Name == appContainerName {
			return c.StartupProbe != nil && c.StartupProbe.HTTPGet != nil &&
				!slices.ContainsFunc(c.StartupProbe.HTTPGet.HTTPHeaders, isProbeUserAgent)
		}
	}
	return false
}

// healthProbeHost is Render's probe Host: a verified custom domain, else the
// platform hostname. Without one kubelet sends the pod IP, which an app that
// allowlists its own hostnames rejects, so it could never deploy.
//
// Custom-first, unlike EffectiveHosts' public-URL order. bex-api admits only
// verified claims into spec.host/hosts, so a pending domain is never chosen; a
// redirect source is skipped because the edge never forwards it to the app,
// and so is a wildcard, which names no host a request could carry (w4/m326).
// Types with no public route (private service, worker) keep the pod-IP Host.
func healthProbeHost(app *appv1alpha1.App, baseDomain string) string {
	hosts := app.Spec.EffectiveHosts(app.Name, baseDomain)
	if len(hosts) == 0 {
		return "" // not publicly routable, so a stray spec.host is not served
	}
	redirects := effectiveHostRedirects(app, hosts)
	custom := func(h string) bool {
		_, redirect := redirects[h]
		return h != "" && !redirect && !appv1alpha1.IsWildcardHost(h)
	}
	if custom(app.Spec.Host) {
		return app.Spec.Host
	}
	for _, h := range app.Spec.Hosts {
		if custom(h) {
			return h
		}
	}
	// Only the platform host can remain unclaimed by the custom fields.
	for _, h := range hosts {
		if h != app.Spec.Host && !slices.Contains(app.Spec.Hosts, h) {
			return h
		}
	}
	return ""
}

// retainedProbeHost is the probe Host the stored template already sends for this
// same release. Domains are operational (AppSpecIdentityClasses): editing one
// opens no deploy, so it must not roll pods either; the freeze also keeps an
// operator upgrade from adding the header to running releases. ok is false for
// a new release or Deployment, which select from current domains.
func retainedProbeHost(stored corev1.PodTemplateSpec, app *appv1alpha1.App) (host string, ok bool) {
	if stored.Labels[labelRevision] != releaseRevision(app) {
		return "", false
	}
	for _, c := range stored.Spec.Containers {
		if c.Name != appContainerName {
			continue
		}
		if c.StartupProbe != nil && c.StartupProbe.HTTPGet != nil {
			for _, h := range c.StartupProbe.HTTPGet.HTTPHeaders {
				if h.Name == probeHostHeader {
					return h.Value, true
				}
			}
		}
		if c.StartupProbe != nil {
			if _, host, _, ok := healthProbeExecArgs(c.StartupProbe.Exec); ok {
				return host, true
			}
		}
		return "", true
	}
	return "", false
}

// drainSeconds is how long a tenant pod keeps running after it is marked for
// deletion, before it gets SIGTERM (w1/m154). Deleting a pod sends SIGTERM at
// once while its endpoint leaves Traefik (and kube-proxy) a moment later, so
// an app that exits on SIGTERM would fail the requests still routed to it. The
// length is Render's: the original instance keeps serving its in-flight
// requests for 60 s after the switch (w8/180; it was 10 s, w1/m154);
// docs/ADR004-app-deployment.md § Rollout headroom, ADR018.
//
// Kubernetes also runs preStop before a liveness restart, when readiness has
// already taken the instance out of rotation, so a plain sleep pushed Render's
// 60-second health restart to about two minutes (w4/m353). The drain
// therefore runs the instance's own health check first and skips the wait
// when it fails (healthProbeDrainHandler).
const drainSeconds int64 = 60

// drainSecondsFor is the preStop drain this App's pods should carry, or 0.
// Render runs the same sequence for a background worker, which takes no
// traffic: its original instance gets SIGTERM 60 s after the new one starts
// (w6/178). A disk-attached service rolls with Recreate, whose documented
// downtime a drain would only lengthen.
func drainSecondsFor(app *appv1alpha1.App) int64 {
	if app.Spec.Disk != nil {
		return 0
	}
	return drainSeconds
}

// storedDrain is the preStop drain a stored pod spec carries, 0 for none, and
// whether it checks the instance's health first (healthProbeDrainHandler).
func storedDrain(spec corev1.PodSpec) (seconds int64, checked bool) {
	if len(spec.Containers) == 0 {
		return 0, false
	}
	lifecycle := spec.Containers[0].Lifecycle
	if lifecycle == nil || lifecycle.PreStop == nil {
		return 0, false
	}
	if sleep := lifecycle.PreStop.Sleep; sleep != nil {
		return sleep.Seconds, false
	}
	seconds = healthProbeDrainSeconds(lifecycle.PreStop.Exec)
	return seconds, seconds > 0
}

// storedLivenessGrace reports whether a stored pod spec's liveness probe
// carries its own grace period (livenessTerminationGracePeriodSeconds).
func storedLivenessGrace(spec corev1.PodSpec) bool {
	return len(spec.Containers) > 0 && spec.Containers[0].LivenessProbe != nil &&
		spec.Containers[0].LivenessProbe.TerminationGracePeriodSeconds != nil
}

// storedReadinessPeriod is the readiness probe period a stored pod spec
// carries, 0 for none or an unset one (which the server defaults to 10s).
func storedReadinessPeriod(spec corev1.PodSpec) int32 {
	if len(spec.Containers) == 0 || spec.Containers[0].ReadinessProbe == nil {
		return 0
	}
	return spec.Containers[0].ReadinessProbe.PeriodSeconds
}

// storedStartupPeriod is the startup probe period a stored pod spec carries,
// 0 for none.
func storedStartupPeriod(spec corev1.PodSpec) int32 {
	if len(spec.Containers) == 0 || spec.Containers[0].StartupProbe == nil {
		return 0
	}
	return spec.Containers[0].StartupProbe.PeriodSeconds
}

// applyDrain sets the container's preStop drain and the pod's grace period
// together, so they cannot drift apart. With checked, the drain is an exec of
// the health-probe helper running the container's own liveness check
// (healthProbeDrainHandler); otherwise a native preStop.sleep. Neither needs a
// shell or sleep binary in the tenant's image (scratch and distroless images
// have neither). With livenessGrace, a checked drain's liveness probe also
// carries its own grace (livenessTerminationGracePeriodSeconds).
func applyDrain(spec *corev1.PodSpec, container *corev1.Container, shutdownDelay *int32, drain int64, checked, livenessGrace bool) {
	container.Lifecycle = nil
	if drain > 0 {
		preStop := &corev1.LifecycleHandler{Sleep: &corev1.SleepAction{Seconds: drain}}
		if checked && container.LivenessProbe != nil {
			if handler := healthProbeDrainHandler(container.LivenessProbe.ProbeHandler, drain); handler != nil {
				preStop = handler
				if livenessGrace {
					container.LivenessProbe.TerminationGracePeriodSeconds = livenessTerminationGracePeriodSeconds(shutdownDelay)
				}
			}
		}
		container.Lifecycle = &corev1.Lifecycle{PreStop: preStop}
	}
	spec.TerminationGracePeriodSeconds = terminationGracePeriodSeconds(shutdownDelay, drain)
}

// livenessTerminationGracePeriodSeconds is the grace of a liveness restart of
// an instance whose drain checks its health first: Render's
// maxShutdownDelaySeconds between SIGTERM and SIGKILL, plus the drain's one
// check (healthCheckTimeoutSeconds), not the pod's drain + delay (w4/m353
// t007). The kubelet uses a liveness probe's own grace for the kill it
// decides, preStop included. Without it, an instance that ignores SIGTERM
// (sh as PID 1) waited out the 60 s the drain had skipped as well, and was
// restarted about 150 s after its checks began to fail instead of Render's
// 60 + 30.
//
// The trade-off: an instance that recovers in the instant between its sixth
// failed liveness check and the drain's own check drains only until this
// grace runs out, then gets the kubelet's 2-second minimum before SIGKILL.
// It had just failed its check for 60 s and is restarted either way. A pod
// whose drain is the plain sleep keeps the pod's grace, which a shorter one
// would cut (ADR004 § Rollout headroom).
func livenessTerminationGracePeriodSeconds(shutdownDelay *int32) *int64 {
	value := shutdownDelaySeconds(shutdownDelay) + int64(healthCheckTimeoutSeconds)
	return &value
}

// shutdownDelaySeconds is Render's maxShutdownDelaySeconds, 30 when unset.
func shutdownDelaySeconds(seconds *int32) int64 {
	if seconds == nil {
		return defaultTerminationGracePeriodSeconds
	}
	return int64(*seconds)
}

// terminationGracePeriodSeconds maps Render's maxShutdownDelaySeconds — the time
// after SIGTERM before SIGKILL — onto the pod grace period. Kubernetes counts
// preStop inside that period, so a drained pod's is the drain plus the delay
// (default 30). nil for an undrained pod with no delay set, so
// applyPodSpecServerDefaults writes Kubernetes' own 30-second default — the
// value its stored template already carries.
func terminationGracePeriodSeconds(seconds *int32, drain int64) *int64 {
	if seconds == nil && drain == 0 {
		return nil
	}
	value := drain + shutdownDelaySeconds(seconds)
	return &value
}

// applyDeploymentSpec projects the App onto dep's spec. It is the body of the
// reconciler's CreateOrUpdate mutation, kept separate and free of client calls
// so the whole pod shape is unit-testable.
//
// Every field it sets is rebuilt from the App on each pass, so removing a
// source (a secret file, a start command) drops cleanly out of the pod template
// rather than lingering from a previous revision.
//
// The preStop drain (w1/m154) is adopted lazily. A Deployment whose stored
// template carries a different drain (none, or the 10 s of before w8/180) gets
// the current one on the pass that changes its template for any other reason —
// a deploy, a config change, a restart — and not before. Changing it eagerly
// would change every service's template on the same operator upgrade and roll
// them all at once, where the surge pods outrun the tenant headroom and mint
// nodes (ADR004 § Rollout headroom). A new Deployment, or one already on the
// current drain, always gets it. The health-checked drain (w4/m353) is adopted
// the same way: a stored template keeps its plain sleep, and a TCP-checked
// service its helper-free pod, until the next roll. So is a worker's drain
// (w6/178): a worker stored without one keeps its template until then.
func applyDeploymentSpec(dep *appsv1.Deployment, app *appv1alpha1.App, p deploymentParams) {
	probeHost, retained := retainedProbeHost(dep.Spec.Template, app)
	if !retained {
		probeHost = healthProbeHost(app, p.baseDomain)
	}
	drain := drainSecondsFor(app)
	// A worker has no health check to run first, so its drain is the plain
	// sleep and its pod carries no helper.
	p.drainCheck = drain > 0 && !p.worker && p.healthProbeImage != ""
	p.livenessGrace = p.drainCheck
	p.openPortCheck = checksAnyOpenPort(dep.Spec.Template, app, p)
	p.spread = spreadsAcrossNodes(app)
	p.sshHelper = sshHelperEligible(app)
	if p.launch == launchUnknown && servesImageProgram(dep.Spec.Template, app, p.image) {
		p.launch = launchImage
	}
	if len(dep.Spec.Template.Spec.Containers) > 0 {
		drain, p = keepStoredTemplate(dep, app, p, drain, probeHost)
	}
	projectDeployment(dep, app, p, drain, probeHost)
}

// keepStoredTemplate returns the drain and params that project dep's stored
// template unchanged when it differs from the current projection only in
// values adopted lazily (applyDeploymentSpec) and in the in-place labels, and
// drain and p otherwise. The labels are left to holdIsolationLabel. p comes
// back with the stored disk node when this pass learned none.
func keepStoredTemplate(dep *appsv1.Deployment, app *appv1alpha1.App, p deploymentParams, drain int64, probeHost string) (int64, deploymentParams) {
	stored := dep.Spec.Template
	keptDrain, keptDrainCheck := storedDrain(stored.Spec)
	keptPeriod := storedReadinessPeriod(stored.Spec)
	keptProbeImage := storedHealthProbeImage(stored.Spec)
	keptLivenessGrace := storedLivenessGrace(stored.Spec)
	drainStale := drain > 0 && (keptDrain != drain || keptDrainCheck != p.drainCheck || keptLivenessGrace != p.livenessGrace)
	periodStale := !p.worker && keptPeriod != healthCheckReadinessPeriodSeconds
	// The no-redirect probe (w8/m133) is adopted the same lazy way: a
	// running release keeps its HTTP probe, or the helper image it was
	// installed from, until its template changes for another reason, so
	// an operator upgrade never rolls the fleet. So does the ssh-helper
	// (w6/m996): a paid service stored without bex's helpers gains them,
	// and with them scp and sftp, on its next deploy, restart or settings
	// change, and a running instance is never restarted for them.
	wantsHelpers := !p.worker && (app.Spec.HTTPHealthCheckPath() != "" || p.openPortCheck || p.drainCheck) || p.sshHelper
	probeStale := wantsHelpers && keptProbeImage != p.healthProbeImage
	// So is the installer's CPU (w6/170): one installed at 20m keeps it
	// until the next roll, so the upgrade that gives it the app
	// container's CPU rolls no service and Recreates no disk service.
	var keptInstall *corev1.ResourceRequirements
	if installer := storedHealthProbeInstaller(stored.Spec); installer != nil {
		keptInstall = installer.Resources.DeepCopy()
	}
	installStale := keptInstall != nil &&
		!apiequality.Semantic.DeepEqual(*keptInstall, healthProbeInstallResources(resourcesForTier(app.Spec.Tier)))
	// So is how the helper reaches the app (w6/m624): a template that
	// installs it keeps its installer, and one that mounts it from an
	// image volume keeps the volume, until the next roll. Turning
	// BEX_HEALTH_PROBE_IMAGE_VOLUME on or off rolls no service.
	keptImageVolume := p.healthProbeImageVolume
	if keptProbeImage != "" {
		keptImageVolume = storedHealthProbeImageVolume(stored.Spec) != nil
	}
	imageVolumeStale := keptImageVolume != p.healthProbeImageVolume
	// So is a private service's TCP check (w8/406): a release that
	// still probes its stored path keeps that probe until the next roll.
	keptPath := storedIneffectiveHealthPath(stored.Spec, app)
	pathStale := keptPath != ""
	// So is the User-Agent of a kubelet HTTP probe (w8-routine/437): a
	// release still on one that sends none keeps it until the next roll.
	keptAgentless := storedAgentlessHTTPProbe(stored.Spec)
	// So is the edge-cache sidecar a template from before the cache
	// tier carries (keptEdgeCache, w3/m489): it leaves with the next
	// change for another reason.
	keptCache := keptEdgeCache(stored)
	cacheStale := keptCache != nil
	// The 1s startup period (w6/m547 for a disk-bearing App, w22/m1175
	// for every other) is adopted the same way, so the operator upgrade
	// that ships it rolls no service and costs no disk service a
	// Recreate. So is a disk's node preference, which follows the
	// volume only on a pass that rolls anyway: a hint that changed the
	// template by itself would roll the instance it describes. With no
	// instance on a node to read, the stored preference stands.
	keptStartup := storedStartupPeriod(stored.Spec)
	startupStale := !p.worker && keptStartup != startupPeriodSeconds
	keptNode := storedDiskNode(stored.Spec)
	if p.diskNode == "" {
		p.diskNode = keptNode
	}
	nodeStale := app.Spec.Disk != nil && keptNode != p.diskNode
	// So is the second mount of a disk made before w6/m558: it moves
	// into the service's tree with the next deploy, which builds the
	// image that works there, and the upgrade that ships it rolls no
	// disk service.
	keptMove := p.diskMove
	if app.Spec.Disk != nil && slices.Equal(storedDiskMountPaths(stored.Spec), []string{app.Spec.Disk.MountPath}) {
		keptMove = diskMove{}
	}
	moveStale := keptMove != p.diskMove
	// So is the instance spread (w21/m617): the upgrade that ships it
	// rolls no service, and a template without it gains it on its next
	// deploy, restart or config change, not on a scale.
	keptSpread := storedSpread(stored.Spec)
	spreadStale := keptSpread != p.spread
	// So is the bex-disk-chown helper image (w6/m716): a running non-root
	// disk service keeps the helper image its pod was started with across
	// operator upgrades until its next deploy, restart or settings change.
	keptDiskChownImage, diskChownImageStale := staleDiskChownImage(stored.Spec, app, p)
	// So is RENDER_API_URL (w6/m720): a stored template from before the
	// operator injected it keeps its absence until the next deploy, restart or
	// settings change, so turning BEX_API_PUBLIC_URL on rolls no service.
	keptRenderAPIURL := p.renderAPIURL
	renderAPIURLStale := p.renderAPIURL != "" && !storedHasEnv(stored.Spec, renderenv.APIURL)
	if renderAPIURLStale {
		keptRenderAPIURL = ""
	}
	stale := slices.Contains([]bool{
		drainStale, periodStale, probeStale, installStale, imageVolumeStale,
		pathStale, keptAgentless, cacheStale, startupStale, nodeStale, moveStale,
		spreadStale, diskChownImageStale, renderAPIURLStale,
	}, true)
	if stale {
		// Keep whatever the stored template carries when nothing else
		// about it changes; any other change adopts the current values.
		// An in-place label is no such change: a region stamp or an
		// environment move reaches the running pods in place, and
		// holdIsolationLabel keeps the stored labels once this has kept
		// the rest. Comparing them too released every deferred value with
		// a label and rolled the service (w10/m1180).
		unchanged := dep.DeepCopy()
		kept := p
		kept.readinessPeriod = keptPeriod
		kept.startupPeriod = keptStartup
		kept.diskNode = keptNode
		kept.diskMove = keptMove
		kept.healthProbeImage = keptProbeImage
		kept.healthProbeInstall = keptInstall
		kept.healthProbeImageVolume = keptImageVolume
		kept.keptHealthPath = keptPath
		kept.agentlessHTTPProbe = keptAgentless
		kept.drainCheck = keptDrainCheck
		kept.livenessGrace = keptLivenessGrace
		kept.storedCache = keptCache
		kept.spread = keptSpread
		kept.diskChownImage = keptDiskChownImage
		kept.renderAPIURL = keptRenderAPIURL
		keptDrainFor := drain
		if drainStale {
			keptDrainFor = keptDrain
		}
		projectDeployment(unchanged, app, kept, keptDrainFor, probeHost)
		if templateEqualIgnoringIsolation(&unchanged.Spec.Template, &stored) {
			return keptDrainFor, kept
		}
	}
	return drain, p
}

// storedHasEnv reports whether the stored app container declares an env entry
// with the given name.
func storedHasEnv(stored corev1.PodSpec, name string) bool {
	for _, c := range stored.Containers {
		if c.Name == appContainerName {
			return hasEnvName(c.Env, name)
		}
	}
	return false
}

// staleDiskChownImage returns the stored bex-disk-chown helper image and
// whether keeping it differs from p.diskChownImage.
func staleDiskChownImage(stored corev1.PodSpec, app *appv1alpha1.App, p deploymentParams) (string, bool) {
	kept := storedDiskChownImage(stored)
	if app.Spec.Disk != nil && p.diskOwner != nil && p.diskOwner.uid > 0 && kept != "" && kept != p.diskChownImage {
		return kept, true
	}
	return p.diskChownImage, false
}

// storedIneffectiveHealthPath is the stored path a stored template still
// probes over HTTP for an App whose type has no HTTP check (a private service
// projected before w8/406), else "".
func storedIneffectiveHealthPath(stored corev1.PodSpec, app *appv1alpha1.App) string {
	if app.Spec.HealthCheckPath == "" || app.Spec.HTTPHealthCheckPath() != "" {
		return ""
	}
	for _, c := range stored.Containers {
		if c.Name != appContainerName {
			continue
		}
		if path := probedHealthCheckPath(c); path != nil && *path == app.Spec.HealthCheckPath {
			return *path
		}
	}
	return ""
}

// keepEveryInstanceStrategy starts surge of the instances at once and removes
// no old one before a new one is available.
func keepEveryInstanceStrategy(surge string) appsv1.DeploymentStrategy {
	maxSurge, unavailable := intstr.FromString(surge), intstr.FromInt32(0)
	return appsv1.DeploymentStrategy{Type: appsv1.RollingUpdateDeploymentStrategyType,
		RollingUpdate: &appsv1.RollingUpdateDeployment{MaxSurge: &maxSurge, MaxUnavailable: &unavailable}}
}

// heldReleaseStrategy surges a held release's whole instance count and keeps
// every serving pod until promotion (w4/571).
func heldReleaseStrategy() appsv1.DeploymentStrategy { return keepEveryInstanceStrategy("100%") }

// defaultRollingUpdateStrategy is every other rolling App Deployment's: a
// quarter of the instances (at least one) start at once, as Render keeps
// every original instance serving until its replacement is healthy (w6/m633,
// ADR004 § A rollout keeps every old instance). The API server's default, 25%
// unavailable, removed 1 of 4 instances the moment a rollout started.
func defaultRollingUpdateStrategy() appsv1.DeploymentStrategy {
	return keepEveryInstanceStrategy("25%")
}

// projectRolloutHold writes the Deployment's minReadySeconds and strategy, the
// two fields that hold a rollout's old pods. A port change holds its old pods
// after a new one is Ready, so routing moves before the drain (w4/428). A web
// image release that may not take traffic yet keeps the serving pods until
// promotion moves routing to it, through discovery and the roll that follows
// it (w4/m320). It starts every new instance at once and removes no serving
// one, so promotion moves traffic to a full set, as Render's zero-downtime
// deploy does (w4/571). The pass that promotes a release (releasePromotedHold,
// w4/672) and the one that puts the served release back after a failure
// (restoreServedTemplate, w34-routine/652) lift the hold. Every other diskless
// Deployment rolls with defaultRollingUpdateStrategy, written on each pass so
// a Deployment the API server defaulted adopts it at once; the strategy is not
// part of the pod template, so writing it rolls nothing.
func projectRolloutHold(dep *appsv1.Deployment, app *appv1alpha1.App) {
	projectNoRolloutHold(dep, app)
	if portChangeInFlight(app) {
		dep.Spec.MinReadySeconds = portChangeHoldSeconds
	}
	if webImageReleaseHeld(app) {
		dep.Spec.MinReadySeconds = webImageHTTPSelectionHoldSeconds
		if app.Spec.Disk == nil {
			dep.Spec.Strategy = heldReleaseStrategy()
		}
	}
}

// projectNoRolloutHold writes the two fields of projectRolloutHold for a
// Deployment that holds nothing. A disk's Recreate is applyDiskProjection's
// alone, so the two never write the same Deployment.
func projectNoRolloutHold(dep *appsv1.Deployment, app *appv1alpha1.App) {
	dep.Spec.MinReadySeconds = 0
	if app.Spec.Disk == nil {
		dep.Spec.Strategy = defaultRollingUpdateStrategy()
	}
}

// projectDeployment is applyDeploymentSpec with the drain and probe Host decided.
func projectDeployment(dep *appsv1.Deployment, app *appv1alpha1.App, p deploymentParams, drain int64, probeHost string) {
	replicas := clampReplicas(app, p.replicas)
	dep.Spec.Replicas = &replicas
	dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: app.Name}}
	dep.Spec.Template.Labels = appPodLabels(app, p.verifyImage)
	// Timer (2) of the three named on rolloutBudgetSeconds. Unset, Kubernetes
	// defaults this to 600s, which would cut Render's 15-minute window to 10
	// for reasons nobody chose.
	dep.Spec.ProgressDeadlineSeconds = new(rolloutBudgetSeconds)
	projectRolloutHold(dep, app)

	// restart = roll the template (same mechanism as kubectl rollout restart,
	// recorded in the contract). Never removed once set — removal would itself
	// roll the pods again.
	if app.Spec.RestartedAt != "" {
		if dep.Spec.Template.Annotations == nil {
			dep.Spec.Template.Annotations = map[string]string{}
		}
		dep.Spec.Template.Annotations["app.bex.co/restarted-at"] = app.Spec.RestartedAt
	}

	container := appContainer(app, p, probeHost)
	// Secret files: one projected /etc/secrets volume (the service's own
	// "<name>-files" + each linked env group's files).
	dep.Spec.Template.Spec.Volumes = nil
	if vol, mount := secretFileMounts(app); vol != nil {
		container.VolumeMounts = append(container.VolumeMounts, *mount)
		dep.Spec.Template.Spec.Volumes = append(dep.Spec.Template.Spec.Volumes, *vol)
	}
	// The persistent disk, when one is attached: its volume and mount, plus the
	// Recreate strategy and eviction guard a shared volume forces (see disk.go).
	applyDiskProjection(dep, &container, app, p.diskMove)
	// A disk App's grace is the 30-second default whatever its spec or a
	// rolled-back release holds: Render does not let a disk service change its
	// shutdown delay, and under Recreate every second of it is downtime.
	applyDrain(&dep.Spec.Template.Spec, &container, app.Spec.ShutdownDelaySeconds(), drain, p.drainCheck && p.usesHealthProbeBinary(app), p.livenessGrace)
	dep.Spec.Template.Spec.Containers = []corev1.Container{container}
	withManagedOIDCPod(&dep.Spec.Template, app, p.managedOIDC)
	dep.Spec.Template.Spec.InitContainers = nil
	if p.carriesHelpers(app) {
		if p.healthProbeImageVolume {
			dep.Spec.Template.Spec.Volumes = append(dep.Spec.Template.Spec.Volumes, healthProbeImageVolume(p.healthProbeImage))
		} else {
			install := healthProbeInstallResources(container.Resources)
			if p.healthProbeInstall != nil {
				install = *p.healthProbeInstall
			}
			dep.Spec.Template.Spec.Volumes = append(dep.Spec.Template.Spec.Volumes, healthProbeVolume())
			dep.Spec.Template.Spec.InitContainers = []corev1.Container{healthProbeInstallContainer(p.healthProbeImage, install)}
		}
	}
	if app.Spec.Disk != nil && p.diskOwner != nil && p.diskOwner.uid > 0 && p.diskChownImage != "" {
		dep.Spec.Template.Spec.InitContainers = append(dep.Spec.Template.Spec.InitContainers,
			diskChownInitContainer(p.diskChownImage, *p.diskOwner, container.Resources))
	}
	projectKeptEdgeCache(&dep.Spec.Template, p.storedCache)
	dep.Spec.Template.Spec.ImagePullSecrets = p.pullSecrets
	dep.Spec.Template.Spec.AutomountServiceAccountToken = new(false)
	dep.Spec.Template.Spec.HostUsers = appHostUsers(app.Spec.ContainerPolicy, p.userNamespaces)
	withElixirNodeHostname(&dep.Spec.Template.Spec, app)
	// No legacy Docker-link variables (w4/m123). With Kubernetes' default
	// (true), the kubelet injects a <NAME>_SERVICE_HOST / <NAME>_SERVICE_PORT /
	// <NAME>_PORT_<n>_TCP_* set for EVERY Service in the pod's namespace — live,
	// a tenant web service with four configured variables received 185, of which
	// 174 were these. They named every sibling resource in the workspace,
	// including managed Postgres primaries by id and cert-manager's own ACME
	// solver Service, and — the actual footgun — a <NAME>_PORT variable shadows
	// the same name an application expects to configure itself with, handing it
	// `tcp://10.x.x.x:6379` where it expected its own value. Nothing in bex
	// reads a service link; the supported way to reach a sibling is its private
	// address, `<slug>:<port>` (ADR041 D4).
	//
	// This is a bex CHOICE, so it belongs here and not in
	// applyPodSpecServerDefaults, which exists to mirror what Kubernetes would
	// have chosen. Writing it moves the stored pod template, so every tenant
	// pod rolls once when this ships — see the milestone's t002.
	dep.Spec.Template.Spec.EnableServiceLinks = new(false)
	// A tier no standard serving node can hold runs on its dedicated pool
	// (w2/m250); every other tier keeps no toleration/affinity at all.
	execution.PlaceOnServingPool(&dep.Spec.Template.Spec, tiers.Compute.ServingPool(app.Spec.Tier))
	// A disk-bearing App's next instance prefers its volume's node (disk.go).
	preferDiskNode(&dep.Spec.Template.Spec, app, p.diskNode)
	// A service that can scale runs each instance on a node of its own
	// (instance_spread.go).
	applyInstanceSpread(&dep.Spec.Template.Spec, app.Name, p.spread)
	// Last, always: above is what bex chooses, this is what Kubernetes would have
	// chosen for the rest. See server_defaults.go.
	applyPodSpecServerDefaults(&dep.Spec.Template.Spec)
}
