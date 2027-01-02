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

package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/controller"
	"github.com/bex-co/bex/lego/operator/internal/hostingdomain"
	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/operator/internal/listeners"
	"github.com/bex-co/bex/lego/operator/internal/portscan"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	bexruntime "github.com/bex-co/bex/lego/operator/internal/runtime"
	"github.com/bex-co/bex/lego/operator/internal/selfimage"
	bexwebhook "github.com/bex-co/bex/lego/operator/internal/webhook"
	"github.com/bex-co/bex/lego/types/env"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	// +kubebuilder:scaffold:imports
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

const defaultCNBBuilder = "paketobuildpacks/builder-jammy-base@" +
	"sha256:531c8becc2d21832af60577c990ccd51916e604f287b6f8fd675b54a751f2015"

// appActivityReader observes free web services' served traffic before they
// auto-sleep (w1/m151), over the same Prometheus the database disk autoscaler
// reads. nil without BEX_PROM_URL: the last-active stamp alone decides.
func appActivityReader() controller.AppActivityReader {
	if promURL := os.Getenv("BEX_PROM_URL"); promURL != "" {
		return controller.NewPrometheusAppActivityReader(promURL, nil)
	}
	return nil
}

// runtimeMode resolves the workload runtime. Kubernetes is the default because
// it is the only runtime production deploys and the only one under test: an
// unset BEX_RUNTIME used to select the opensandbox host path, which also
// early-returns out of registry-credential convergence, so a forgotten variable
// degraded the operator silently rather than loudly.
func runtimeMode() string {
	return env.Or("BEX_RUNTIME", controller.ModeKubernetes)
}

// positiveEnvInt returns a strictly positive integer from k, or def when k is
// unset, malformed, zero, or negative. Controller worker counts must never be
// zero: controller-runtime interprets an unset value as its default of one.
func positiveEnvInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def
	}
	return n
}

// envInt returns the integer from k, or def when k is unset or malformed. Any
// parsed value — including zero and negatives — is accepted as-is.
func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// imageCheckInterval is BEX_IMAGE_CHECK_INTERVAL (w4/m671): how often the
// operator asks the registry whether a running image service's image is still
// served, as a Go duration ("6h", "2m"). Unset is
// controller.DefaultImageCheckInterval, and 0 turns the check off. A
// malformed or negative value keeps the default and says so, rather than
// stopping the manager over a check.
func imageCheckInterval() time.Duration {
	raw := os.Getenv("BEX_IMAGE_CHECK_INTERVAL")
	if raw == "" {
		return controller.DefaultImageCheckInterval
	}
	interval, err := time.ParseDuration(raw)
	if err != nil || interval < 0 {
		setupLog.Info("BEX_IMAGE_CHECK_INTERVAL is not a duration of zero or more; using the default",
			"value", raw, "default", controller.DefaultImageCheckInterval.String())
		return controller.DefaultImageCheckInterval
	}
	return interval
}

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(appv1alpha1.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

// managerConfig carries the flag- and env-derived settings main needs before
// the manager is constructed.
type managerConfig struct {
	metricsAddr          string
	pprofAddr            string
	metricsCertPath      string
	metricsCertName      string
	metricsCertKey       string
	webhookCertPath      string
	webhookCertName      string
	webhookCertKey       string
	enableLeaderElection bool
	probeAddr            string
	secureMetrics        bool
	enableHTTP2          bool
	baseDomain           string
}

// parseManagerConfig registers and parses the manager flags, installs the
// logger, validates the shared tenant hosting suffix, and sets the image
// platform.
func parseManagerConfig() managerConfig {
	var cfg managerConfig
	flag.StringVar(&cfg.metricsAddr, "metrics-bind-address", "0", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.")
	flag.StringVar(&cfg.probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.StringVar(&cfg.pprofAddr, "pprof-bind-address", "0", "The address the pprof endpoint binds to; 0 disables it. "+
		"Bind it to a loopback address and reach it with kubectl port-forward: it is unauthenticated.")
	flag.BoolVar(&cfg.enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&cfg.secureMetrics, "metrics-secure", true,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	flag.StringVar(&cfg.webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	flag.StringVar(&cfg.webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	flag.StringVar(&cfg.webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	flag.StringVar(&cfg.metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	flag.StringVar(&cfg.metricsCertName, "metrics-cert-name", "tls.crt",
		"The name of the metrics server certificate file.")
	flag.StringVar(&cfg.metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	flag.BoolVar(&cfg.enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	opts := logOptions()
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))
	cfg.baseDomain = os.Getenv("BEX_BASE_DOMAIN")
	if err := hostingdomain.ValidateSharedSuffix(cfg.baseDomain); err != nil {
		// A shared host suffix is a browser security boundary; an unlisted suffix
		// lets one tenant set cookies its siblings receive. But per the standing
		// #PSL decision (.pm/DO_NOT_DO.md — the finding is ACCEPTED until open
		// signup; onbex.co cannot be listed yet, and two production outages came
		// from "remediating" this by disabling the domain), an unlisted-but-well-
		// formed suffix WARNS LOUDLY AND KEEPS SERVING. Only a malformed domain
		// refuses startup.
		if errors.Is(err, hostingdomain.ErrUnlistedSharedSuffix) {
			setupLog.Error(err,
				"shared tenant hosting suffix is not a private Public Suffix; continuing per the accepted #PSL risk "+
					"(.pm/DO_NOT_DO.md) — cross-tenant cookie isolation is NOT browser-enforced")
		} else {
			setupLog.Error(err, "unsafe shared tenant hosting suffix; refusing startup")
			os.Exit(1)
		}
	}
	// The hosting node pool's platform: which manifest an image index resolves
	// to and which config every image must declare. Unset is production's
	// linux/amd64; only the arm64 local mock sets it (w2/m293 t007).
	platform, err := registry.ParsePlatform(os.Getenv("BEX_IMAGE_PLATFORM"))
	if err != nil {
		setupLog.Error(err, "invalid BEX_IMAGE_PLATFORM; refusing startup")
		os.Exit(1)
	}
	registry.SetHostingPlatform(platform)
	return cfg
}

// buildServerOptions assembles the webhook server and the metrics-server
// options from the parsed manager config.
func buildServerOptions(cfg managerConfig) (webhook.Server, metricsserver.Options) {
	var tlsOpts []func(*tls.Config)

	// if the enable-http2 flag is false (the default), http/2 should be disabled
	// due to its vulnerabilities. More specifically, disabling http/2 will
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and
	// Rapid Reset CVEs. For more information see:
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("Disabling HTTP/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !cfg.enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts
	webhookServerOptions := webhook.Options{
		TLSOpts: webhookTLSOpts,
	}

	if len(cfg.webhookCertPath) > 0 {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", cfg.webhookCertPath, "webhook-cert-name", cfg.webhookCertName,
			"webhook-cert-key", cfg.webhookCertKey)

		webhookServerOptions.CertDir = cfg.webhookCertPath
		webhookServerOptions.CertName = cfg.webhookCertName
		webhookServerOptions.KeyName = cfg.webhookCertKey
	}

	webhookServer := webhook.NewServer(webhookServerOptions)

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	metricsServerOptions := metricsserver.Options{
		BindAddress:   cfg.metricsAddr,
		SecureServing: cfg.secureMetrics,
		TLSOpts:       tlsOpts,
	}

	if cfg.secureMetrics {
		// FilterProvider is used to protect the metrics endpoint with authn/authz.
		// These configurations ensure that only authorized users and service accounts
		// can access the metrics endpoint. The RBAC are configured in 'config/rbac/kustomization.yaml'. More info:
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.23.3/pkg/metrics/filters#WithAuthenticationAndAuthorization
		metricsServerOptions.FilterProvider = filters.WithAuthenticationAndAuthorization
	}

	// Without a certificate, controller-runtime auto-generates self-signed
	// metrics-server certificates — not recommended for production.
	if len(cfg.metricsCertPath) > 0 {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", cfg.metricsCertPath, "metrics-cert-name", cfg.metricsCertName,
			"metrics-cert-key", cfg.metricsCertKey)

		metricsServerOptions.CertDir = cfg.metricsCertPath
		metricsServerOptions.CertName = cfg.metricsCertName
		metricsServerOptions.KeyName = cfg.metricsCertKey
	}

	return webhookServer, metricsServerOptions
}

// withLeaderElection sets the manager's leader election. A stopping leader
// hands its lease back (w5/m370 t003): without that, the next pod waited out
// the 15 s lease before any controller ran, and production measured 14 to
// 21 s with no App reconciled at each of 53 rollouts in three days, so a
// spec change made then waited at least that long. Releasing is safe only
// when the binary ends as soon as the manager stops, which main does: the
// manager gives the lease back after every leader-election runnable has
// returned, and main exits right after mgr.Start returns.
func withLeaderElection(o ctrl.Options, enabled bool) ctrl.Options {
	o.LeaderElection = enabled
	o.LeaderElectionID = "36450c48.bex.co"
	o.LeaderElectionReleaseOnCancel = true
	return o
}

// logOptions are the manager's logging defaults before the --zap-* flags are
// applied: zap's production set (JSON, info level, stack traces on errors only,
// sampling). Development mode, which the kubebuilder scaffold sets, logs at
// debug, prints a stack trace at every warning, makes DPanic panic and never
// samples; --zap-devel still turns it on for a developer.
func logOptions() zap.Options {
	return zap.Options{}
}

func main() {
	cfg := parseManagerConfig()

	webhookServer, metricsServerOptions := buildServerOptions(cfg)

	appsNamespace := env.Or("BEX_APPS_NAMESPACE", "default")
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), withLeaderElection(ctrl.Options{
		Scheme:                 scheme,
		Cache:                  controller.NamespacedSecretCacheOptions(appsNamespace),
		Client:                 controller.ManagerClientOptions(),
		Metrics:                metricsServerOptions,
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: cfg.probeAddr,
		PprofBindAddress:       cfg.pprofAddr,
	}, cfg.enableLeaderElection))
	if err != nil {
		setupLog.Error(err, "Failed to start manager")
		os.Exit(1)
	}

	// Build a kubernetes clientset for the metrics-server reader (autoscaling).
	// A failure here is not fatal — the autoscaler is skipped when MetricsReader
	// is nil, so existing behavior is preserved.
	cs, csErr := kubernetes.NewForConfig(mgr.GetConfig())
	if csErr != nil {
		setupLog.Info("metrics-server reader unavailable; autoscaling disabled", "reason", csErr)
	}
	// Secrets outside BEX_APPS_NAMESPACE are deliberately absent from the
	// manager cache. Keep one direct client for build-plane resources and other
	// explicitly RBAC-scoped namespaces such as the Zot registry namespace.
	uncachedClient, err := client.New(mgr.GetConfig(), client.Options{Scheme: mgr.GetScheme()})
	if err != nil {
		setupLog.Error(err, "Failed to create uncached client")
		os.Exit(1)
	}

	datastoreKeys, diskKeys := setupTenantBackupMinter(mgr, uncachedClient, appsNamespace)
	appReconciler := setupAppReconciler(mgr, uncachedClient, cs, appsNamespace, cfg.baseDomain, diskKeys)
	controller.RegisterClusterBuilderMetrics(uncachedClient)
	// Datastore readiness (w7/036). A Database that never provisions is otherwise
	// invisible: CNPG's metrics come from instance pods, so a Cluster that never
	// got one exports nothing, and "nothing" is precisely the state worth paging
	// on. Uncached, like the ClusterBuilder collector, so a scrape never depends
	// on informer state.
	controller.RegisterDatastoreMetrics(uncachedClient)
	// Apps outside their workspace's namespace (w5/195): a hand-applied App is
	// invisible to the API, billing and quotas, so only this names it.
	controller.RegisterAppPlacementMetrics(uncachedClient)
	// What is still terminating: tenant reads answer 404 for it, so only this
	// reports a deletion that hangs.
	controller.RegisterResourceDeletionMetrics(uncachedClient)

	setupDatastoreReconcilers(mgr, uncachedClient, appsNamespace, datastoreKeys)
	// ACME challenges take turns at cert-manager's slots (docs/ADR005). In a
	// cluster without cert-manager it finds none.
	if err := mgr.Add(&controller.ChallengeTurns{Client: mgr.GetClient()}); err != nil {
		setupLog.Error(err, "Failed to add runnable", "runnable", "challenge-turns")
		os.Exit(1)
	}
	// A Free instance runs above its plan's CPU only while its node has CPU to
	// spare (w8-routine/m1009, ADR053 § What a plan's CPU is worth).
	if err := mgr.Add(&controller.CPURoom{Client: mgr.GetClient()}); err != nil {
		setupLog.Error(err, "Failed to add runnable", "runnable", "cpu-room")
		os.Exit(1)
	}
	// Argo CD reads each SNI proxy DaemonSet Healthy once every node runs a
	// Ready new pod, while the old ones still drain (w6/m518).
	if err := (&controller.SNIProxyRolloutReconciler{
		Client:    mgr.GetClient(),
		Namespace: env.Or("POD_NAMESPACE", "bex-system"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "sniproxyrollout")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder

	// RENDER_INSTANCE_ID: stamp each tenant pod's public instance id at
	// admission (w4/386). failurePolicy Ignore, so an outage leaves the
	// variable empty instead of blocking pods.
	bexwebhook.RegisterInstanceID(mgr)
	// Render's Postgres Datadog agent (w6/m1097): added to the instance Pods
	// of a Database with Datadog monitoring at admission. failurePolicy
	// Ignore, so an outage costs the agent, never the database's Pod.
	bexwebhook.RegisterDatadogAgent(mgr)

	// Admission-time tenant-image signature verification (w7/m11): active only
	// when BEX_TENANT_SIGNING_KEY_SECRET is set AND the Secret contains cosign.pub.
	if signKey := os.Getenv("BEX_TENANT_SIGNING_KEY_SECRET"); signKey != "" {
		if err := bexwebhook.SetupWithManager(mgr,
			signKey,
			env.Or("BEX_BUILD_NAMESPACE", "bex-system"),
			env.Or("BEX_REGISTRY", "127.0.0.1:5050"),
			appReconciler.RegistryPushSecretKey(appsNamespace),
		); err != nil {
			setupLog.Error(err, "Failed to set up image signature admission webhook")
			os.Exit(1)
		}
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "Failed to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "Failed to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("Starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "Failed to run manager")
		os.Exit(1)
	}
}

// workspaceKeys is the mode of BEX_TENANT_BACKUP_KEYS, BEX_DISK_SNAPSHOT_KEYS,
// BEX_BUILD_CACHE_KEYS and BEX_STATIC_PUBLISH_KEYS in which each workspace holds
// keys of its own, minted by the operator.
const workspaceKeys = "workspace"

// buildCacheStore reads BEX_BUILD_CACHE=s3's object store (w9/m492). Any other
// mode needs none. An s3 mode missing a coordinate is an error rather than an
// uncached fleet: every build would quietly lose its cache and nothing but this
// process's log would say why. So is one with no separate build namespace, the
// only place the store's keys may live: co-located builds would need them
// copied into every tenant namespace. keys is BEX_BUILD_CACHE_KEYS: unset, every
// build holds the bucket-wide key BEX_BUILD_CACHE_S3_SECRET names; "workspace",
// each holds its own workspace's key, and the bucket-wide one is neither needed
// nor used.
func buildCacheStore(mode, keys, buildNamespace string) (build.CacheStore, error) {
	if keys != "" && keys != workspaceKeys {
		return build.CacheStore{}, errors.New(`BEX_BUILD_CACHE_KEYS must be unset or "workspace"`)
	}
	if mode != "s3" {
		if keys != "" {
			return build.CacheStore{}, errors.New("BEX_BUILD_CACHE_KEYS=workspace needs BEX_BUILD_CACHE=s3")
		}
		return build.CacheStore{}, nil
	}
	store := build.CacheStore{
		Endpoint: os.Getenv("BEX_BUILD_CACHE_S3_ENDPOINT"),
		Bucket:   os.Getenv("BEX_BUILD_CACHE_S3_BUCKET"),
		Region:   os.Getenv("BEX_BUILD_CACHE_S3_REGION"),
	}
	required := map[string]string{
		"BEX_BUILD_CACHE_S3_ENDPOINT": store.Endpoint,
		"BEX_BUILD_CACHE_S3_BUCKET":   store.Bucket,
		"BEX_BUILD_NAMESPACE":         buildNamespace,
	}
	if keys == "" {
		store.Secret = os.Getenv("BEX_BUILD_CACHE_S3_SECRET")
		required["BEX_BUILD_CACHE_S3_SECRET"] = store.Secret
	}
	var missing []string
	for name, value := range required {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return build.CacheStore{}, fmt.Errorf("BEX_BUILD_CACHE=s3 needs %s", strings.Join(missing, ", "))
	}
	return store, nil
}

// diskSnapshotStore reads the nightly persistent-disk snapshots' contract
// (ADR082 D5). Every field must be present or no snapshot is taken: a disk
// snapshot is a full copy of a tenant filesystem leaving the cluster, so a
// half-configured store would either write nowhere or write it unencrypted.
func diskSnapshotStore(appsNamespace string) controller.DiskSnapshotStore {
	return controller.DiskSnapshotStore{
		Endpoint:     os.Getenv("BEX_DISK_SNAPSHOT_ENDPOINT"),
		Bucket:       os.Getenv("BEX_DISK_SNAPSHOT_BUCKET"),
		Prefix:       os.Getenv("BEX_DISK_SNAPSHOT_PREFIX"),
		Region:       os.Getenv("BEX_DISK_SNAPSHOT_REGION"),
		S3Secret:     os.Getenv("BEX_DISK_SNAPSHOT_S3_SECRET"),
		AgePublicKey: os.Getenv("BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"),
		AgeSecret:    os.Getenv("BEX_DISK_SNAPSHOT_AGE_SECRET"),
		// Only the operator's own namespace holds the private key.
		AgeNamespace: env.Or("POD_NAMESPACE", "bex-system"),
		// The canonical S3 credential lives in the apps namespace and is
		// projected into each disk-bearing App's own namespace at reconcile
		// time (w2/033) — the same source the datastores'
		// BackupSourceNamespace uses.
		SourceNamespace: appsNamespace,
	}
}

// setupAppReconciler constructs and registers the App reconciler (and, when
// per-App registry credentials are active, the sandbox-namespace registry
// reconciler).
func setupAppReconciler(
	mgr ctrl.Manager, uncachedClient client.Client, cs *kubernetes.Clientset, appsNamespace, baseDomain string,
	diskKeys *controller.TenantBackupCredentials,
) *controller.AppReconciler {
	activatorPort := envInt("BEX_ACTIVATOR_PORT", 8888)
	cacheMode := os.Getenv("BEX_BUILD_CACHE")
	cacheKeys := os.Getenv("BEX_BUILD_CACHE_KEYS")
	cacheStore, err := buildCacheStore(cacheMode, cacheKeys, os.Getenv("BEX_BUILD_NAMESPACE"))
	if err != nil {
		setupLog.Error(err, "refusing to start with an incomplete S3 build cache")
		os.Exit(1)
	}
	platformRegistry := env.Or("BEX_REGISTRY", "127.0.0.1:5050")
	extRegistryClient, err := boundedhttp.NewExternalRegistryClient(
		boundedhttp.RequestTimeout,
		os.Getenv("BEX_IMAGE_REGISTRY_PROXY_URL"),
		registry.DialAddress(platformRegistry),
	)
	if err != nil {
		setupLog.Error(err, "invalid BEX_IMAGE_REGISTRY_PROXY_URL; refusing startup")
		os.Exit(1)
	}
	appReconciler := &controller.AppReconciler{
		PortScanner: portscan.Dialer{},
		// Each pod's listeners come from the reader on its node (w6/m530,
		// config/listener-reader); the sweep above serves a node with none.
		Listeners: &controller.NodeListenerReader{
			Pods: mgr.GetClient(), Namespace: env.Or("POD_NAMESPACE", "bex-system"), HTTP: listeners.NewClient(),
		},
		Client:                mgr.GetClient(),
		APIReader:             mgr.GetAPIReader(),
		BuildClient:           uncachedClient,
		Scheme:                mgr.GetScheme(),
		AppsNamespace:         appsNamespace,
		Mode:                  runtimeMode(),
		Registry:              platformRegistry,
		KpackRegistry:         os.Getenv("BEX_KPACK_REGISTRY"),
		CNBBuilder:            env.Or("BEX_CNB_BUILDER", defaultCNBBuilder),
		BuildNamespace:        os.Getenv("BEX_BUILD_NAMESPACE"),
		KpackNamespace:        os.Getenv("BEX_KPACK_BUILD_NAMESPACE"),
		Runtime:               bexruntime.New(env.Or("BEX_OPENSANDBOX_URL", "http://127.0.0.1:8077")),
		BaseDomain:            baseDomain,
		APIPublicURL:          os.Getenv("BEX_API_PUBLIC_URL"),
		ClusterIssuer:         env.Or("BEX_CLUSTER_ISSUER", "letsencrypt-staging"),
		WildcardClusterIssuer: env.Or("BEX_WILDCARD_CLUSTER_ISSUER", ""),
		SecondClusterIssuer:   os.Getenv("BEX_SECOND_CLUSTER_ISSUER"),
		HTTPSRedirect:         os.Getenv("BEX_HTTPS_REDIRECT") != "false",
		ActivatorService:      env.Or("BEX_ACTIVATOR_SERVICE", ""),
		ActivatorNamespace:    env.Or("POD_NAMESPACE", "bex-system"),
		ActivatorPort:         activatorPort,
		ActivityReader:        appActivityReader(),
		MaintenanceService:    env.Or("BEX_ACTIVATOR_SERVICE", "bex-activator"),
		MaintenanceNamespace:  env.Or("POD_NAMESPACE", "bex-system"),
		MaintenancePort:       activatorPort,
		DiskStorageClass:      os.Getenv("BEX_DISK_STORAGE_CLASS"),
		BackupHelperImage:     backupHelperImage(uncachedClient),
		// On only where kube-apiserver and every App node's kubelet have ImageVolume.
		HealthProbeImageVolume: os.Getenv("BEX_HEALTH_PROBE_IMAGE_VOLUME") == "true",
		KubeletHealthCheck:     os.Getenv("BEX_KUBELET_HEALTH_CHECK") == "true",
		// Set with the node driver's DaemonSet (config/oidc-csi): a release
		// decided then reads Managed OIDC tokens of its own (ADR116 D9).
		ManagedOIDCInstanceTokens: os.Getenv("BEX_MANAGED_OIDC_INSTANCE_TOKENS") == "true",
		DiskSnapshots:             diskSnapshotStore(appsNamespace),
		DiskSnapshotKeys:          diskKeys,
		DatastoreBackupSecrets: []string{
			os.Getenv("BEX_DB_BACKUP_S3_SECRET"), os.Getenv("BEX_KV_BACKUP_S3_SECRET"), controller.TenantExportSecretName,
		},
		MaxConcurrentBuilds:     envInt("BEX_MAX_CONCURRENT_BUILDS", 0),
		MaxActiveBuilds:         envInt("BEX_MAX_ACTIVE_BUILDS", 0),
		MaxConcurrentReconciles: positiveEnvInt("BEX_APP_RECONCILE_WORKERS", 1),
		StaticStore: publish.Store{
			Bucket:   env.Or("BEX_STATIC_S3_BUCKET", ""),
			Endpoint: env.Or("BEX_STATIC_S3_ENDPOINT", ""),
			Region:   env.Or("BEX_STATIC_S3_REGION", ""),
			Secret:   env.Or("BEX_STATIC_PUBLISH_S3_SECRET", ""),
		},
		StaticServerService:     env.Or("BEX_STATIC_SERVER_SERVICE", ""),
		StaticServerNamespace:   env.Or("POD_NAMESPACE", "bex-system"),
		StaticServerPort:        envInt("BEX_STATIC_SERVER_PORT", 8080),
		TenantSignKeySecret:     os.Getenv("BEX_TENANT_SIGNING_KEY_SECRET"),
		TenantSignImage:         env.Or("BEX_TENANT_SIGNING_IMAGE", ""),
		RegistryPushSecret:      os.Getenv("BEX_REGISTRY_PUSH_SECRET"),
		RegistryPullSecret:      os.Getenv("BEX_REGISTRY_PULL_SECRET"),
		RegistryBuildPullSecret: os.Getenv("BEX_REGISTRY_BUILD_PULL_SECRET"),
		// Per-App layer cache (docs/ADR060 D3). The variable takes a backend
		// NAME rather than a truthy flag, so the object-store backend (w9/m492)
		// arrived as another value instead of a second variable: "registry"
		// keeps caches in Zot, "s3" in BEX_BUILD_CACHE_S3_*'s bucket. Anything
		// else (including unset) leaves the build Job byte-identical to before
		// the feature existed.
		BuildCache:      cacheMode == "registry" || cacheMode == "s3",
		BuildCacheStore: cacheStore,
		// w6/m151: run render-v1 runtime pods in a pod user namespace, per
		// workspace: comma-separated tea- ids, or "on"/"*" for every workspace.
		// Unset leaves every pod template byte-identical; the bex workspace is
		// the Hetzner hcloud-volumes idmap canary before "*".
		RenderV1UserNamespaces: controller.ParseWorkspaceSet(os.Getenv("BEX_RENDER_V1_USER_NAMESPACES")),
		// w4/m671: how often a running image service's image is checked.
		ImageCheckInterval: imageCheckInterval(),
		// w4/754: bounded registry client for internal Zot reads and finalization.
		HTTPClient: boundedhttp.Shared,
		// w4/m717 (ADR125 D12): external OCI registry metadata/availability
		// reads tunnel through BEX_IMAGE_REGISTRY_PROXY_URL when set.
		ExternalRegistryHTTPClient: extRegistryClient,
	}
	// The static-site publish Job's pull credential in an install whose Apps share
	// one (no BEX_REGISTRY_NS) and whose builds run in a separate
	// BEX_BUILD_NAMESPACE. Such an install makes the Secret itself; default to its
	// conventional name whenever the push credential is set (i.e. Zot auth is
	// enabled); unset in dev ⇒ anonymous pull, byte-identical.
	if appReconciler.RegistryBuildPullSecret == "" && appReconciler.RegistryPushSecret != "" {
		appReconciler.RegistryBuildPullSecret = "bex-registry-pull"
	}
	// Bound the cache trial (docs/ADR060 D3, .pm/w7/047). The deadline is an
	// absolute RFC3339 instant rather than a duration so a manager rollout
	// cannot restart the 72-hour clock — three restarts under a duration would
	// silently run the trial for nine days. Unset leaves only the push-latency
	// and push-failure stop rules armed, which is the correct shape after a
	// retain decision has made the cache permanent. The breaker guards Zot,
	// which an S3 cache never touches, so it arms for the registry backend only.
	if cacheMode == "s3" {
		setupLog.Info("S3 build cache enabled", "endpoint", cacheStore.Endpoint,
			"bucket", cacheStore.Bucket, "secret", cacheStore.Secret, "keys", cmp.Or(cacheKeys, "bucket-wide"))
		appReconciler.BuildCacheKeys = setupBuildCacheMinter(mgr, uncachedClient, cacheKeys)
	}
	setupStaticPublishKeys(mgr, uncachedClient, appReconciler)
	if cacheMode == "registry" {
		var deadline time.Time
		if raw := os.Getenv("BEX_BUILD_CACHE_TRIAL_DEADLINE"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				// Fatal rather than ignored: a typo here is the difference
				// between a bounded trial and an unbounded one, and silently
				// dropping the bound is the single worst outcome available.
				setupLog.Error(err, "BEX_BUILD_CACHE_TRIAL_DEADLINE is not RFC3339; "+
					"refusing to start an unbounded cache trial", "value", raw)
				os.Exit(1)
			}
			deadline = parsed
		}
		appReconciler.EnableBuildCacheTrial(deadline)
		bound := "none (push-latency and push-failure rules only)"
		if !deadline.IsZero() {
			bound = deadline.Format(time.RFC3339)
		}
		setupLog.Info("registry build cache enabled",
			"trialDeadline", bound,
			"stopRules", "push p95 > 60s over 5+ samples in 15m; 3+ push failures in 15m")
	}
	// Per-App registry pull credentials (w7/m36). Active when BEX_REGISTRY_NS is
	// set (typically "bex-registry"). Supersedes the shared bex-puller path.
	if zotNS := os.Getenv("BEX_REGISTRY_NS"); zotNS != "" {
		appReconciler.PerAppRegistry = &registry.Creds{
			// Zot Secrets live outside the manager's namespaced Secret cache.
			// A cached client fails these reads with "unknown namespace for the
			// cache" before any build can start.
			Client:         uncachedClient,
			ZotNamespace:   zotNS,
			HTPasswdName:   env.Or("BEX_ZOT_HTPASSWD_SECRET", "zot-htpasswd"),
			ConfigName:     env.Or("BEX_ZOT_CONFIG_SECRET", "zot-config"),
			Registry:       platformRegistry,
			KpackRegistry:  os.Getenv("BEX_KPACK_REGISTRY"),
			RetentionCount: positiveEnvInt("BEX_ZOT_RETENTION_COUNT", 0),
			// Each App's workspace plan sets how many builds its repository
			// keeps (app.bex.co/kept-builds, w7/m429). Apps are in the manager's
			// cache, so every config write reads the whole list from memory.
			Apps: mgr.GetClient(),
			// The storage meter's users (BEX_SANDBOX_METER_CREDS, below) are on every
			// per-workspace snapshot pattern too, which Zot matches ahead of
			// snapshots/**.
			SandboxMeterUsers: os.Getenv("BEX_SANDBOX_METER_CREDS") == "1",
		}
	}
	if cs != nil {
		appReconciler.MetricsReader = controller.NewMetricsServerReader(cs)
	}
	if err := appReconciler.SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "service")
		os.Exit(1)
	}
	// One-off jobs (w6/m998): each AppJob bex-api writes runs as one Job,
	// built from its App by the App reconciler's own pod builders.
	if err := (&controller.AppJobReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
		Apps:   appReconciler,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "appjob")
		os.Exit(1)
	}

	// Per-workspace sandbox snapshot resume-pull credentials (w3/m42 t002,
	// ADR042 D5): active alongside the per-App registry credentials whenever
	// BEX_REGISTRY_NS enables Zot credential management. Each namespace the
	// control plane labels app.bex.co/regime=sandbox gets a read-only Zot user
	// scoped to its own "snapshots/<ns>/**" repositories plus the in-namespace
	// bex-snapshot-pull Secret the OpenSandbox controller's
	// --resume-pull-secret flag references.
	if appReconciler.PerAppRegistry != nil {
		if err := (&controller.SandboxNamespaceRegistryReconciler{
			Client:   uncachedClient,
			Scheme:   mgr.GetScheme(),
			Registry: appReconciler.PerAppRegistry,
		}).SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "Failed to create controller", "controller", "sandboxnamespaceregistry")
			os.Exit(1)
		}
		// The platform-wide Zot users on the sandbox snapshot repositories
		// (w22/m321, docs/ADR023 § Sandbox snapshot storage), all on snapshots/**
		// only: bex-api's, in a Secret it reads by name, and the snapshot commit
		// Jobs' (ADR042 D5), in their push Secret. Opt-in: minting them changes
		// Zot's ACL, which Zot hot-reloads.
		if os.Getenv("BEX_SANDBOX_METER_CREDS") == "1" {
			if err := mgr.Add(&controller.SandboxMeterCredsRunnable{Registry: appReconciler.PerAppRegistry}); err != nil {
				setupLog.Error(err, "Failed to add runnable", "runnable", "sandbox-meter-creds")
				os.Exit(1)
			}
		}
		// The registry's size forecast (docs/ADR130 D4, w9/m1171 t002): hourly,
		// through the builder's push credential, which reads every repository.
		forecaster := &registry.Forecaster{
			Apps:           mgr.GetClient(),
			Client:         uncachedClient,
			Registry:       appReconciler.Registry,
			ZotNamespace:   appReconciler.PerAppRegistry.ZotNamespace,
			RetentionCount: appReconciler.PerAppRegistry.RetentionCount,
			PushSecret:     appReconciler.RegistryPushSecretKey(appsNamespace),
		}
		if err := mgr.Add(forecaster); err != nil {
			setupLog.Error(err, "Failed to add runnable", "runnable", "registry-forecast")
			os.Exit(1)
		}
	}
	// The platform's copy of the native bases (w8-routine/m985, w37/m1139,
	// ADR060 D4): the common base and a static site's carrier base, copied
	// once per pin into the registry, so the operator can link them into a
	// new App's repository before that App's first native push.
	if appReconciler.Registry != "" {
		seeder := &registry.BaseSeeder{
			Client:           uncachedClient,
			Registry:         appReconciler.Registry,
			HTTPClient:       boundedhttp.Shared,
			SourceHTTPClient: extRegistryClient,
			Images:           build.NativeImageBases(),
			PushSecret:       appReconciler.RegistryPushSecretKey(appsNamespace),
		}
		if err := mgr.Add(seeder); err != nil {
			setupLog.Error(err, "Failed to add runnable", "runnable", "native-base-seed")
			os.Exit(1)
		}
	}
	return appReconciler
}

// setupDatastoreReconcilers constructs and registers the Database and KeyValue
// reconcilers.
// backupHelperImage resolves the image the Key Value backup CronJob's encrypt
// stage runs — the operator's own, so that stage executes a first-party
// entrypoint (/backup-encrypt) from an artifact bex builds, signs and pins
// rather than fetching age at run time (w7/m85).
//
// BEX_BACKUP_HELPER_IMAGE overrides it for deployments that run the manager
// outside a Pod. Empty is not fatal here: backups without encryption are
// unaffected, and the encryption path fails closed in the reconciler with a
// message naming both remedies.
func backupHelperImage(c client.Client) string {
	if explicit := env.Or("BEX_BACKUP_HELPER_IMAGE", ""); explicit != "" {
		return explicit
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	image, err := selfimage.Resolve(ctx, c,
		env.Or("POD_NAMESPACE", ""), env.Or("POD_NAME", ""), selfimage.ManagerContainer)
	if err != nil {
		setupLog.Info("backup helper image unresolved; KeyValue backup ENCRYPTION will fail closed "+
			"(unencrypted backups are unaffected)", "reason", err.Error())
		return ""
	}
	return image
}

// staticPublishKeys reads BEX_STATIC_PUBLISH_KEYS: unset, every static site is
// published with the shared key store's Secret holds; "workspace", with its
// workspace's own. The keys live in the build namespace alone, and the shared one
// is still named: it moves and erases what was published with it.
func staticPublishKeys(mode string, store publish.Store, buildNamespace string) (workspace bool, err error) {
	switch {
	case mode == "":
		return false, nil
	case mode != workspaceKeys:
		return false, errors.New(`BEX_STATIC_PUBLISH_KEYS must be unset or "workspace"`)
	case !store.Configured() || buildNamespace == "":
		return false, errors.New("BEX_STATIC_PUBLISH_KEYS=workspace needs BEX_STATIC_S3_ENDPOINT, " +
			"BEX_STATIC_S3_BUCKET, BEX_STATIC_PUBLISH_S3_SECRET and BEX_BUILD_NAMESPACE")
	}
	return true, nil
}

// setupStaticPublishKeys registers the minter of workspace publishing keys and
// the mover of what was published before them, with their metrics, where
// BEX_STATIC_PUBLISH_KEYS asks for such keys.
func setupStaticPublishKeys(mgr ctrl.Manager, uncachedClient client.Client, r *controller.AppReconciler) {
	namespace := os.Getenv("BEX_BUILD_NAMESPACE")
	workspace, err := staticPublishKeys(os.Getenv("BEX_STATIC_PUBLISH_KEYS"), r.StaticStore, namespace)
	if err != nil {
		setupLog.Error(err, "Invalid static publishing key configuration")
		os.Exit(1)
	}
	if !workspace {
		return
	}
	r.StaticPublishKeys = &controller.StaticPublishCredentials{
		Apps: mgr.GetClient(), Client: uncachedClient, Namespace: namespace,
	}
	r.StaticMoves = &controller.StaticMoves{
		Apps: mgr.GetClient(), Client: uncachedClient, Store: r.StaticStore, Namespace: namespace,
	}
	for _, runnable := range []manager.Runnable{r.StaticPublishKeys, r.StaticMoves} {
		if err := mgr.Add(runnable); err != nil {
			setupLog.Error(err, "Failed to register the static publishing keys")
			os.Exit(1)
		}
	}
	controller.RegisterWorkspaceKeyMetrics(r.StaticPublishKeys)
	controller.RegisterStaticMovesMetrics(r.StaticMoves)
}

// setupBuildCacheMinter registers the workspace build-cache key minter wherever
// the S3 build cache is on. Without bex-system/bex-build-cache-minter it does
// nothing; with it, every workspace with a source-built App holds a key before
// any build is asked to use one. It returns the minter, and exports its
// metrics, only when BEX_BUILD_CACHE_KEYS=workspace makes builds hold those
// keys: elsewhere the bucket-wide key serves and the minter's absence is not
// an outage.
func setupBuildCacheMinter(
	mgr ctrl.Manager, uncachedClient client.Client, keys string,
) *controller.BuildCacheCredentials {
	minter := &controller.BuildCacheCredentials{
		Apps: mgr.GetClient(), Client: uncachedClient, Namespace: os.Getenv("BEX_BUILD_NAMESPACE"),
	}
	if err := mgr.Add(minter); err != nil {
		setupLog.Error(err, "Failed to register the build-cache key minter")
		os.Exit(1)
	}
	if keys != workspaceKeys {
		return nil
	}
	controller.RegisterWorkspaceKeyMetrics(minter)
	return minter
}

// datastoreBackupStores reads the tenant Postgres and Key Value backup
// contracts.
func datastoreBackupStores() (postgres, keyvalue controller.BackupStore) {
	postgres = controller.BackupStore{
		DestinationPath: os.Getenv("BEX_DB_BACKUP_DESTINATION"),
		EndpointURL:     os.Getenv("BEX_DB_BACKUP_ENDPOINT"),
		S3Secret:        os.Getenv("BEX_DB_BACKUP_S3_SECRET"),
	}
	keyvalue = controller.BackupStore{
		DestinationPath: os.Getenv("BEX_KV_BACKUP_DESTINATION"),
		EndpointURL:     os.Getenv("BEX_KV_BACKUP_ENDPOINT"),
		S3Secret:        os.Getenv("BEX_KV_BACKUP_S3_SECRET"),
		// ADR050 Tier A opt-in: recipient public key for client-side age
		// encryption of KeyValue RDB snapshots. Empty ⇒ plain upload.
		AgePublicKey: os.Getenv("BEX_BACKUP_AGE_PUBLIC_KEY"),
	}
	return postgres, keyvalue
}

// tenantBackupMinter is the workspace backup key minter of a deployment, nil
// where nothing can use one. It runs wherever both tenant backup contracts are
// configured, and wherever BEX_DISK_SNAPSHOT_KEYS=workspace: only then does it
// mint into disk snapshot Secrets, because until the workspace policy covers
// the snapshot bucket a workspace's key is refused there. A mode it cannot
// serve is an error: everything told to wait for its keys would wait forever.
func tenantBackupMinter(
	postgres, keyvalue controller.BackupStore, disks controller.DiskSnapshotStore, datastoreMode, diskMode string,
) (*controller.TenantBackupCredentials, error) {
	modes := map[string]string{"BEX_TENANT_BACKUP_KEYS": datastoreMode, "BEX_DISK_SNAPSHOT_KEYS": diskMode}
	for name, mode := range modes {
		if mode != "" && mode != workspaceKeys {
			return nil, fmt.Errorf(`%s must be unset or "workspace"`, name)
		}
	}
	datastores := postgres.Configured() && keyvalue.Configured()
	if datastoreMode == workspaceKeys && !datastores {
		return nil, errors.New("BEX_TENANT_BACKUP_KEYS=workspace needs the BEX_DB_BACKUP_* and BEX_KV_BACKUP_* contracts")
	}
	minter := &controller.TenantBackupCredentials{}
	if diskMode == workspaceKeys {
		// Not the recipient key: it comes from a Secret, and without that
		// Secret only the snapshots stop.
		if disks.Endpoint == "" || disks.Bucket == "" || disks.S3Secret == "" {
			return nil, errors.New(
				"BEX_DISK_SNAPSHOT_KEYS=workspace needs BEX_DISK_SNAPSHOT_ENDPOINT, _BUCKET and _S3_SECRET")
		}
		minter.DiskSecret = disks.S3Secret
	} else if !datastores {
		return nil, nil
	}
	if datastores {
		minter.PostgresSecret, minter.KeyValueSecret = postgres.S3Secret, keyvalue.S3Secret
	}
	return minter, nil
}

// setupTenantBackupMinter registers that minter and returns it once for the
// datastores and once for disks, each nil unless its mode is "workspace":
// then its consumers wait for the minter's keys instead of starting on the
// shared ones. Production sets BEX_TENANT_BACKUP_KEYS
// (scripts/gitops-validate.sh): elsewhere no minter may ever run, and paid
// datastores there would wait forever.
func setupTenantBackupMinter(
	mgr ctrl.Manager, uncachedClient client.Client, appsNamespace string,
) (datastores, disks *controller.TenantBackupCredentials) {
	postgres, keyvalue := datastoreBackupStores()
	datastoreMode, diskMode := os.Getenv("BEX_TENANT_BACKUP_KEYS"), os.Getenv("BEX_DISK_SNAPSHOT_KEYS")
	minter, err := tenantBackupMinter(postgres, keyvalue, diskSnapshotStore(appsNamespace), datastoreMode, diskMode)
	if err != nil {
		setupLog.Error(err, "refusing to start with workspace backup keys no minter can serve")
		os.Exit(1)
	}
	if minter == nil {
		return nil, nil
	}
	minter.Client, minter.Apps = uncachedClient, mgr.GetClient()
	if err := mgr.Add(minter); err != nil {
		setupLog.Error(err, "Failed to register the tenant backup credential manager")
		os.Exit(1)
	}
	if datastoreMode == workspaceKeys {
		datastores = minter
	}
	if diskMode == workspaceKeys {
		disks = minter
	}
	if datastores != nil || disks != nil {
		controller.RegisterTenantBackupMinterMetrics(minter)
	}
	return datastores, disks
}

// wildcardTLSSecret reads the "<namespace>/<name>" of a platform wildcard key
// pair from the environment variable k. Unset is no wildcard; anything else
// malformed is an error, since falling back would order a Let's Encrypt
// certificate for every public datastore at once (w4/m357).
func wildcardTLSSecret(k string) (client.ObjectKey, error) {
	value := os.Getenv(k)
	if value == "" {
		return client.ObjectKey{}, nil
	}
	namespace, name, ok := strings.Cut(value, "/")
	if !ok || namespace == "" || name == "" || strings.Contains(name, "/") {
		return client.ObjectKey{}, fmt.Errorf("%s must be <namespace>/<name>, got %q", k, value)
	}
	return client.ObjectKey{Namespace: namespace, Name: name}, nil
}

func setupDatastoreReconcilers(
	mgr ctrl.Manager, uncachedClient client.Client, appsNamespace string,
	workspaceBackupKeys *controller.TenantBackupCredentials,
) {
	postgresBackup, keyvalueBackup := datastoreBackupStores()
	postgresWildcard, postgresErr := wildcardTLSSecret("BEX_DB_WILDCARD_TLS_SECRET")
	keyvalueWildcard, keyvalueErr := wildcardTLSSecret("BEX_KV_WILDCARD_TLS_SECRET")
	if err := errors.Join(postgresErr, keyvalueErr); err != nil {
		setupLog.Error(err, "refusing to start with an unusable datastore wildcard certificate setting")
		os.Exit(1)
	}
	// Key Value volumes claim this class (w4/m714), and Postgres ones when
	// BEX_POSTGRES_STORAGE_CLASS is unset. Production names the whole-volume
	// LUKS class; unset keeps hcloud-volumes, which dev-N aliases onto
	// local-path.
	datastoreStorageClass := os.Getenv("BEX_DATASTORE_STORAGE_CLASS")
	// New Postgres Clusters claim this class (w6/m729). Production names the
	// bounded LUKS class, so a database's filesystem is its storage size.
	postgresStorageClass := os.Getenv("BEX_POSTGRES_STORAGE_CLASS")
	if err := (&controller.DatastoreVolumeKeyReconciler{
		Client:               mgr.GetClient(),
		SecretClient:         uncachedClient,
		StorageClass:         datastoreStorageClass,
		PostgresStorageClass: postgresStorageClass,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "datastorevolumekey")
		os.Exit(1)
	}
	databaseReconciler := &controller.DatabaseReconciler{
		Client:               mgr.GetClient(),
		Scheme:               mgr.GetScheme(),
		StorageClass:         datastoreStorageClass,
		PostgresStorageClass: postgresStorageClass,
		// Datastore Secrets live beside their CR in the workspace's own
		// namespace (ADR043 D8), which the manager's single-namespace Secret
		// informer does not cover — see the field's doc.
		SecretClient:    uncachedClient,
		ConfigMapClient: uncachedClient,
		EndpointReader:  mgr.GetAPIReader(),
		// The GitOps-installed ObjectStore + S3 credential live here; the
		// operator projects them into each tenant namespace (ADR043 D8.4).
		BackupSourceNamespace: appsNamespace,
		// DatabaseReconciler still consumes client-go's record.EventRecorder;
		// controller-runtime's replacement uses the incompatible events API.
		Recorder: mgr.GetEventRecorderFor("database-controller"), //nolint:staticcheck
		DBDomain: env.Or("BEX_DB_DOMAIN", ""),
		// Publicly trusted server certificates for public databases (w2/m245).
		// Deliberately not BEX_CLUSTER_ISSUER: that one is set on every
		// cluster, and a local/dev cluster ordering Let's Encrypt certificates
		// for production *.db.bex.co names would only fail validation and
		// spend the shared rate limit.
		PublicCertIssuer:    env.Or("BEX_DB_CLUSTER_ISSUER", ""),
		WildcardTLSSecret:   postgresWildcard,
		Backup:              postgresBackup,
		WorkspaceBackupKeys: workspaceBackupKeys,
	}
	databaseReconciler.ReadReplicaSyncReader = databaseReconciler.ProbeReadReplicaSync
	if promURL := os.Getenv("BEX_PROM_URL"); promURL != "" {
		databaseReconciler.DiskUsageReader = controller.NewPrometheusDatabaseDiskUsageReader(promURL, nil)
		databaseReconciler.WALArchiveStallReader = controller.NewPrometheusWALArchiveStallReader(promURL, nil)
		databaseReconciler.WALArchiveLastArchivedReader = controller.NewPrometheusWALArchiveLastArchivedReader(promURL, nil)
	}

	configuredKVBackupFields := 0
	for _, value := range []string{keyvalueBackup.DestinationPath, keyvalueBackup.EndpointURL, keyvalueBackup.S3Secret} {
		if value != "" {
			configuredKVBackupFields++
		}
	}
	if configuredKVBackupFields > 0 && configuredKVBackupFields < 3 {
		setupLog.Info("KeyValue backups disabled: BEX_KV_BACKUP_* contract is incomplete",
			"destinationConfigured", keyvalueBackup.DestinationPath != "",
			"endpointConfigured", keyvalueBackup.EndpointURL != "",
			"secretNameConfigured", keyvalueBackup.S3Secret != "")
	}
	if err := databaseReconciler.SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "database")
		os.Exit(1)
	}
	setupNodeFailover(mgr)
	internalProxyImage := backupHelperImage(uncachedClient)
	if internalProxyImage == "" {
		setupLog.Error(errors.New("operator image is unavailable"),
			"Key Value internal proxy requires POD_NAME/POD_NAMESPACE or BEX_BACKUP_HELPER_IMAGE")
		os.Exit(1)
	}
	if err := (&controller.KeyValueReconciler{
		APIReader:             mgr.GetAPIReader(),
		Client:                mgr.GetClient(),
		Scheme:                mgr.GetScheme(),
		SecretClient:          uncachedClient, // see DatabaseReconciler above
		StorageClass:          datastoreStorageClass,
		BackupSourceNamespace: appsNamespace,
		WorkspaceBackupKeys:   workspaceBackupKeys,
		InternalProxyImage:    internalProxyImage,
		BackupHelperImage:     internalProxyImage,
		KvDomain:              env.Or("BEX_KV_DOMAIN", ""),
		ClusterIssuer:         env.Or("BEX_CLUSTER_ISSUER", ""),
		WildcardTLSSecret:     keyvalueWildcard,
		Backup:                keyvalueBackup,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "keyvalue")
		os.Exit(1)
	}
}

// setupNodeFailover registers the check that fails an HA database over once its
// primary and the node under it both fall silent (ADR009 § Failover), where
// BEX_DB_NODE_FAILOVER is "true". Elsewhere CloudNativePG's own failover, about
// two minutes for such a fault, is the only one.
func setupNodeFailover(mgr ctrl.Manager) {
	if os.Getenv("BEX_DB_NODE_FAILOVER") != "true" {
		return
	}
	// A client of its own, without a client-side rate limit: the check reads
	// at a fixed pace, and a read held back behind others would look like an
	// API server that does not answer.
	config := rest.CopyConfig(mgr.GetConfig())
	config.QPS = -1
	live, err := client.New(config, client.Options{Scheme: mgr.GetScheme()})
	if err != nil {
		setupLog.Error(err, "Failed to create the node failover check's client")
		os.Exit(1)
	}
	if err := mgr.Add(&controller.DatabaseNodeFailover{
		Client: mgr.GetClient(),
		Live:   live,
		// record.EventRecorder, as the Database controller's.
		Recorder: mgr.GetEventRecorderFor("database-node-failover"), //nolint:staticcheck
		Answers:  controller.InstanceManagerAnswers,
	}); err != nil {
		setupLog.Error(err, "Failed to add runnable", "runnable", "database-node-failover")
		os.Exit(1)
	}
	setupLog.Info("node failover check enabled for HA databases")
}
