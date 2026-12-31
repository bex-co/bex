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
	"bytes"
	"cmp"
	"context"
	"crypto/x509"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/credpw"
	"github.com/bex-co/bex/lego/types/datacenters"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// kvPort is the Valkey listen + Service port.
	kvPort = 6379
	// kvDefaultUser is Valkey's built-in default ACL user; required by
	// valkey-cli URI authentication.
	kvDefaultUser = "default"
	// kvPlatformUser is the ACL user the control plane's own clients log in as:
	// the live persistence handoff, the metrics exporter and the backup
	// snapshot. Its password lives in a Secret no API reveals, so restricting
	// the tenant's default user can never lock those clients out (w5/m110).
	kvPlatformUser = "bex"
	// kvPasswordEnv and kvPlatformPasswordEnv carry the tenant and platform
	// passwords into the server's $(VAR)-expanded args.
	kvPasswordEnv         = "VALKEY_PASSWORD"
	kvPlatformPasswordEnv = "VALKEY_PLATFORM_PASSWORD"
	// kvPasswordKey is the data key of every Valkey credential Secret: the
	// tenant's auth and connection Secrets, and the platform Secret.
	kvPasswordKey = "password"
	// kvTLSPort is private to the public pass-through proxy. Keeping plaintext on
	// kvPort preserves existing in-cluster redis:// clients while external
	// rediss:// clients terminate end-to-end TLS inside Valkey.
	kvTLSPort = 6380
	// KeyValueAllowListRefusalPort is where a public store's stable Service
	// and its kv-internal-proxy answer the external clients the store's allow
	// list refuses (w8/m562): kv-sni-proxy forwards such a client's ClientHello
	// there, and the proxy ends TLS with the store's certificate to answer
	// each command with Render's refusal, never dialing Valkey. Valkey never
	// listens on it, so a Service that still selects Valkey, or a held proxy
	// template without the listener, refuses the dial, and the client reads
	// the dropped connection it read before. kv-sni-proxy names it too.
	KeyValueAllowListRefusalPort = 6381
	// kvAllowListRefusalPortName names it on the proxy and the Service.
	kvAllowListRefusalPortName = "ip-refusal"
	// kvTLSVolume mounts the listener's certificate. Mounted required, it is
	// how a reconcile knows an older store's template runs the static
	// listener; mounted optional, the store switches TLS at runtime (w8/m134).
	kvTLSVolume = "public-tls"
	// kvReadinessPeriodSeconds / kvReadinessTimeoutSeconds bound how long a
	// restarted store waits in config_restart after it can serve: the exec probe
	// forks valkey-cli, so 5s rather than 1s, and 2s headroom over the default
	// 1s timeout for a busy single-core pod.
	kvReadinessPeriodSeconds  = 5
	kvReadinessTimeoutSeconds = 2
	// kvDataPath is where Valkey writes its AOF data inside the container.
	kvDataPath = "/data"
	// The uid/gid baked into the official valkey image. Running directly as this
	// account avoids its root entrypoint's CAP_CHOWN requirement on fresh PVCs.
	valkeyRunAsUser  = int64(999)
	valkeyRunAsGroup = int64(1000)
	// kvDefaultImage is the Valkey image used when spec.version is empty — the
	// path almost every KeyValue takes. Digest-pinned (round-14 #5): this image
	// is both the serving datastore and the backup pipeline's snapshot stage,
	// where it receives the instance password and mounts the plaintext backup
	// volume, so a retagged `8-alpine` must not silently become that code. The
	// tag is retained ahead of the digest for human legibility; the digest is
	// what resolves. Bumping it is a deliberate code change that rolls the
	// StatefulSets (see docs/ADR069-security-review-round14.md #5).
	//
	// Like the other images of a Key Value's pod it is bex's own copy of the
	// Docker Hub image, so a new node starts a store while Docker Hub refuses
	// the platform (docs/ADR060 D7, w8-routine/613). A new name for the same
	// digest rolls nothing (holdImageNames).
	kvDefaultImage = "ghcr.io/bex-co/bex-cnb-run:valkey-valkey-8-alpine-a038175878d6@sha256:a038175878d66b9d274fbf8be73c0305e93798b83917647f167e18cef3c71eec"
	// kvExporterPort / kvExporterImage back the redis_exporter metrics sidecar
	// (w5/011): it scrapes Valkey's INFO stats and exposes them as Prometheus
	// metrics on kvExporterPort, discovered by the valkey-instances scrape job.
	kvExporterPort = 9121
	// Digest-pinned like every other image bex chooses (w1/m73): the exporter is
	// a sidecar in the tenant's own pod and receives the instance password to
	// poll INFO, so a retagged `alpine` would become code running beside the
	// datastore with its credential. Bumping it is a deliberate change that
	// rolls the StatefulSets.
	kvExporterImage = "ghcr.io/bex-co/bex-cnb-run:oliver006-redis_exporter-alpine-d4e0a0ad55fa@sha256:d4e0a0ad55fa4f968eea4519b518b16dac887debd06c790a6be2f60940538d82"
	// labelKeyValue marks the workload/Service a KeyValue creates, and is the
	// StatefulSet selector + Service selector so the two stay coupled. No
	// other pod may carry it, or it becomes an endpoint of the store's
	// Services (w6/139): the backup and purge Jobs carry labelKeyValueJob. It
	// aliases the canonical key in lego/types (v1alpha1), which bex-api also
	// reads.
	labelKeyValue    = appv1alpha1.LabelKeyValue
	kvStorageRequeue = 10 * time.Second
	// credentialRevisionAnnotation restarts the StatefulSet and the internal
	// proxy when the credential revision changes: both pod templates carry it,
	// so a rotation rolls the pods. One const for both templates, so a rename
	// cannot restart one side and leave the other stale.
	credentialRevisionAnnotation = "app.bex.co/credential-revision"
	// conditionStorageReady is the KeyValue status condition tracking PVC
	// provisioning and growth, alongside appv1alpha1.ConditionReady.
	conditionStorageReady   = "StorageReady"
	kvStorageFailureRequeue = 5 * time.Minute
	// kvInMemoryDirLimit bounds an in-memory Free store's working directory
	// (w4/m726). Valkey writes nothing there with persistence off; the bound
	// still holds a stray snapshot of the 25 MB dataset.
	kvInMemoryDirLimit = "64Mi"
)

var certManagerCertificateGVK = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}

// resolveKVPlan returns the Valkey plan (defaulting to free) and the effective
// storage size in GB (never below the plan floor — storage only grows). The
// ladder is lego/types/tiers' valkey family. Reconcile resolves the plan's
// shape again once it has read the store's volume
// (tiers.ValkeyCatalog.ForStore).
func resolveKVPlan(spec appv1alpha1.KeyValueSpec) (tiers.ValkeyTier, int32) {
	plan := tiers.Valkey.Resolve(spec.Plan)
	return plan, max(spec.StorageGB, plan.StorageGB)
}

// kvVersionImages pins every Valkey major a tenant may request. The set is
// closed and known at compile time — KeyValueSpec.Version carries
// +kubebuilder:validation:Enum="7";"8" — which is what retires round-14 #5's
// residual: the deferral rested on "bex cannot pre-resolve a digest for a major
// it has not seen", but the CRD guarantees it never sees one. Adding a major to
// that enum without adding its digest here fails
// TestValkeyImagesArePinnedForEveryPermittedVersion.
var kvVersionImages = map[string]string{
	"7":                                "ghcr.io/bex-co/bex-cnb-run:valkey-valkey-7-alpine-211d9cb02395@sha256:211d9cb02395987d3740b11fdbb7be0cb66c5f36a065640ce5753c933700d6cc",
	appv1alpha1.DefaultKeyValueVersion: kvDefaultImage,
}

// valkeyImage resolves the Valkey image for a major version; empty => the
// operator default (kvDefaultImage). Every result is digest-pinned.
//
// An unrecognized version falls back to the pinned default rather than
// composing a mutable tag: the CRD enum should make that unreachable, and if it
// ever is reached, running a known image is safer than running whatever
// `valkey:<something>-alpine` resolves to today. The guard test is what keeps
// the fallback from becoming the quiet normal path.
func valkeyImage(version string) string {
	if image, ok := kvVersionImages[version]; ok {
		return image
	}
	return kvDefaultImage
}

// kvResources maps a Valkey tier to a Guaranteed-QoS allocation via the shared
// guaranteedResources helper (requests == limits). An in-memory plan's
// container holds Valkey's own overhead above the plan's RAM (w4/m726).
func kvResources(plan tiers.ValkeyTier) corev1.ResourceRequirements {
	return guaranteedResources(plan.CPU, plan.ServerMemory())
}

func valkeySecCtx() *corev1.SecurityContext {
	security := execution.RestrictedContainerSecurityContext()
	security.RunAsNonRoot = new(true)
	security.RunAsUser = new(valkeyRunAsUser)
	security.RunAsGroup = new(valkeyRunAsGroup)
	return security
}

// kvExporterResources is the fixed footprint for the redis_exporter sidecar,
// independent of the store's plan. Guaranteed QoS (requests == limits) keeps
// the pod in the same QoS class as the Valkey container beside it.
//
// 50m, not the original 10m (w4/181): 10m is ~1 ms of CPU per 100 ms CFS
// period, and a single scrape (connect + AUTH + INFO ALL parse + encode) spent
// most of the 10 s Prometheus timeout throttled — production saw ~98% CFS
// throttling, scrape_duration 10.0 s and `up` ≈ 0 on valkey-instances. With
// the collectors trimmed (kvExporterEnv) one scrape needs well under 50 ms of
// CPU, so 50m finishes it in a fraction of a second. The cost is not billed
// (KV plans bill the server container's tier, tiers.yaml), and the Pod runs
// under the datastore PriorityClass, so the workspace compute quota does not
// charge it at all (w2/m247).
func kvExporterResources() corev1.ResourceRequirements {
	return guaranteedResources("50m", "32Mi")
}

// kvExporterEnv configures the redis_exporter sidecar (pinned v1.89.0; env
// names verified against its main.go). The only consumed series are
// redis_memory_used_bytes and redis_connected_clients (the Key Value metrics
// panel, lego/backend/internal/metrics/source.go) plus the scrape's own `up`;
// both come from INFO, and the valkey-instances job (deploy/gitops/base/
// prometheus.yaml) drops everything outside redis_.* anyway. So every collector
// that costs CPU per scrape without feeding a consumer is switched off:
//   - REDIS_ONLY_METRICS: no Go process/runtime series (dropped by the job).
//   - EXCLUDE_LATENCY_HISTOGRAM_METRICS: skips LATENCY LATEST + LATENCY
//     HISTOGRAM round-trips and their per-command histogram encoding.
//   - CONFIG_COMMAND "-": skips CONFIG GET * (redis_config_* only; the db
//     count then defaults to 16, which only pads empty-keyspace series).
//   - INCL_METRICS_FOR_EMPTY_DATABASES=false: no zero-filled db0..db15 series.
//
// It logs in as kvPlatformUser, so the tenant's ACL never decides whether the
// Key Value metrics tab has data.
func kvExporterEnv(platformPassword corev1.EnvVar) []corev1.EnvVar {
	return []corev1.EnvVar{
		{Name: "REDIS_ADDR", Value: fmt.Sprintf("redis://localhost:%d", kvPort)},
		{Name: "REDIS_USER", Value: kvPlatformUser},
		{Name: "REDIS_PASSWORD", ValueFrom: platformPassword.ValueFrom},
		{Name: "REDIS_EXPORTER_REDIS_ONLY_METRICS", Value: "true"},
		{Name: "REDIS_EXPORTER_EXCLUDE_LATENCY_HISTOGRAM_METRICS", Value: "true"},
		{Name: "REDIS_EXPORTER_CONFIG_COMMAND", Value: "-"},
		{Name: "REDIS_EXPORTER_INCL_METRICS_FOR_EMPTY_DATABASES", Value: "false"},
	}
}

// valkeyArgs builds the valkey-server flags from the KeyValue spec: the tenant's
// users (default, and the store's id when user is set, w9/m521), the password,
// the persistence mode (Render's Persistence Mode → AOF/RDB), when an eviction
// policy is set the memory budget and policy (Render's Maxmemory Policy), and
// the plan's client limit. An empty PersistenceMode/MaxmemoryPolicy preserves
// the prior default (appendonly yes, no maxmemory); a template started before
// the client limit keeps its own (applyKeyValueStatefulSet), so a KeyValue
// created before these fields does not roll.
func valkeyArgs(spec appv1alpha1.KeyValueSpec, plan tiers.ValkeyTier, user string) []string {
	args := append([]string{"--user"}, valkeyTenantUserRule(kvDefaultUser, ">$("+kvPasswordEnv+")")...)
	args = append(args, "--user")
	args = append(args, valkeyPlatformUserRule("$("+kvPlatformPasswordEnv+")")...)
	if user != "" {
		args = append(args, "--user")
		args = append(args, valkeyTenantUserRule(user, ">$("+kvPasswordEnv+")")...)
	}
	persistence := spec.PersistenceMode
	if plan.InMemory() {
		// Render's Free Key Value (w4/m726): nothing to persist to, whatever
		// the spec says.
		persistence = keyValueOffMode
	}
	switch persistence {
	case keyValueOffMode:
		// No AOF and no RDB save points — a pure in-memory cache.
		args = append(args, "--appendonly", "no", "--save", "")
	case "snapshot":
		// RDB snapshots only (the image's default save points); no AOF journal.
		args = append(args, "--appendonly", "no")
	default: // journal-snapshot and "" (the prior default): AOF + RDB.
		args = append(args, "--appendonly", "yes")
	}
	// Only bound memory when a policy is chosen; without maxmemory the policy has
	// nothing to evict against, and leaving both unset keeps legacy stores as they
	// were.
	if spec.MaxmemoryPolicy != "" {
		args = append(args, "--maxmemory", valkeyMaxmemory(plan), "--maxmemory-policy", spec.MaxmemoryPolicy)
	}
	return append(args, "--maxclients", valkeyMaxclients(plan))
}

// valkeyTenantUserRule is the ACL of a user tenants connect as, Valkey's
// default user and the store's id (w9/m521), with password the rule's
// password (">plain" or "#sha256-hex"): every
// command outside @admin, plus a few read-only @admin introspection commands.
// @admin holds every verb whose state the control plane owns — the memory
// budget and eviction policy the dashboard shows (CONFIG SET), the password it
// reveals (ACL SETUSER), persistence and replication (SAVE, BGSAVE, SYNC,
// REPLICAOF), process control (SHUTDOWN, DEBUG, MODULE) and other clients'
// connections (CLIENT KILL/PAUSE, MONITOR) — so an admin verb a future Valkey
// adds is denied by default, not by an entry someone remembered. Render denies CONFIG
// outright; CONFIG GET stays here because tenants have relied on it since
// w4/191, and it exposes nothing they don't own.
func valkeyTenantUserRule(user, password string) []string {
	return []string{
		user, "on", password, "~*", "&*", "+@all", "-@admin",
		"+config|get", "+client|list", "+slowlog|get", "+slowlog|len",
	}
}

// valkeyPlatformUserRule is the ACL of kvPlatformUser: everything, since the
// persistence handoff needs CONFIG SET, the backup SYNC and the exporter INFO.
func valkeyPlatformUserRule(password string) []string {
	return []string{kvPlatformUser, "on", ">" + password, "~*", "&*", "+@all"}
}

// kvSecretEnv projects the password of a Key Value credential Secret as env
// var name, the only way any Valkey password reaches a container.
func kvSecretEnv(name, secret string) corev1.EnvVar {
	return corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: kvPasswordKey,
	}}}
}

// valkeyMaxmemory returns the data budget (bytes) eviction triggers at: 80% of
// the plan's RAM, leaving headroom below the container memory limit so valkey's
// own eviction runs before the kernel OOM-kills the pod. An in-memory plan's
// RAM is the whole budget, Render's 25 MB on Free (w4/m726), and its container
// is larger than that (kvResources).
func valkeyMaxmemory(plan tiers.ValkeyTier) string {
	q := resource.MustParse(plan.Memory)
	if plan.InMemory() {
		return strconv.FormatInt(q.Value(), 10)
	}
	return strconv.FormatInt(q.Value()*4/5, 10)
}

// keyValueConnectionSecretData is the compatibility Secret's data, in the
// strings connection info serves (w9/m521). Every credentialed string names
// its user explicitly, which valkey-cli URI authentication requires.
func keyValueConnectionSecretData(kv *appv1alpha1.KeyValue, password, internalHost string, public bool, domain string) map[string][]byte {
	user := kv.ConnectionUsername()
	data := map[string][]byte{
		"username":    []byte(user),
		kvPasswordKey: []byte(password),
		"host":        []byte(internalHost),
		"port":        []byte(strconv.Itoa(kvPort)),
		"uri":         fmt.Appendf(nil, "redis://%s:%s@%s:%d", user, password, kv.Name, kvPort),
	}
	if kv.InternalURLCredentialFree() {
		data["uri"] = fmt.Appendf(nil, "redis://%s:%d", kv.Name, kvPort)
	}
	if public {
		external := fmt.Sprintf("%s.%s", kv.Name, domain)
		if user == kv.Name {
			// The regional host is named for the region the store reads
			// back (w22/m822), as bex-api's regionalExternalHost does.
			region := datacenters.EffectiveRegion(regionOf(kv))
			external = fmt.Sprintf("%s-keyvalue.%s", region, domain)
		}
		data["externalUri"] = fmt.Appendf(nil, "rediss://%s:%s@%s:%d", user, password, external, kvPort)
	}
	return data
}

func secretDataEqual(left, right map[string][]byte) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if !bytes.Equal(value, right[key]) {
			return false
		}
	}
	return true
}

// KeyValueReconciler projects a KeyValue into a single-instance Valkey
// StatefulSet plus a ClusterIP Service (internal DNS) plus a credentials Secret,
// and optionally a cert-manager certificate for the metered SNI front door. It
// is a thin executor — the Valkey image does the actual key-value lifecycle.
type KeyValueReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// APIReader bypasses informer lag when fencing persistence handoffs against
	// a replaced process or a superseding desired generation.
	APIReader client.Reader
	// readTLS reports whether a running store's TLS listener is open; nil is
	// valkeyTLSListeningAtPod. Tests substitute it.
	readTLS func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret) (bool, error)
	// switchTLS turns a running store's TLS listener on or off; nil is
	// switchValkeyTLSAtPod. Tests substitute it.
	switchTLS func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, on bool) error
	// servedTLS reads the certificate that a running store's TLS listener
	// presents; nil is valkeyServedCertificateAtPod. Tests substitute it.
	servedTLS func(ctx context.Context, pod *corev1.Pod) (*x509.Certificate, error)
	// setMaxmemory sets a running store's memory budget and eviction policy;
	// nil is setValkeyMaxmemoryAtPod. Tests substitute it.
	setMaxmemory func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, maxmemory, policy string) error
	// setMaxclients sets a running store's client limit; nil is
	// setValkeyMaxclientsAtPod. Tests substitute it.
	setMaxclients func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, maxclients string) error
	// setValkeyUser adds the store's id user to a running server; nil is
	// setValkeyUserAtPod. Tests substitute it.
	setValkeyUser func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, user, credentialRevision string) error
	// cutValkeyClients closes a running store's clients connected from ips;
	// nil is cutValkeyClientsAtPod. Tests substitute it.
	cutValkeyClients func(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, ips map[string]bool) error
	// Backup is the non-secret object-store contract for paid-plan RDB
	// snapshots. All fields are required; an incomplete contract is disabled.
	Backup BackupStore
	// KvDomain is the wildcard base for external endpoints, e.g. "kv.bex.co".
	// Empty => public KeyValues get no external route.
	KvDomain string
	// ClusterIssuer signs the end-to-end Valkey server certificate used only by
	// the proxy-facing TLS port. Public endpoints fail closed when it is empty
	// and WildcardTLSSecret is too.
	ClusterIssuer string
	// WildcardTLSSecret is the platform's *.<KvDomain> key pair
	// (BEX_KV_WILDCARD_TLS_SECRET), which every public store then serves a copy
	// of instead of ordering its own certificate (wildcard_tls.go). An empty
	// Name => each orders its own from ClusterIssuer.
	WildcardTLSSecret client.ObjectKey
	// PublicCertRoots are the roots the wildcard must chain to. Nil uses the
	// system pool; tests inject their own CA.
	PublicCertRoots *x509.CertPool
	// Now is a test clock. Nil uses time.Now.
	Now func() time.Time
	// StorageClass is the class a new instance's volume claims
	// (BEX_DATASTORE_STORAGE_CLASS; empty is datastoreStorageClass's default).
	StorageClass string
	// SecretClient reads and writes this KeyValue's credential Secrets. It must
	// be an UNCACHED client: the manager's Secret informer covers exactly one
	// namespace (NamespacedSecretCacheOptions), while under ADR043 D8 a KeyValue
	// lives in its workspace's own `<ws>` namespace. Widening that informer is
	// not an option — the operator's ClusterRole deliberately omits cluster-wide
	// Secrets (w7/m7), so a cluster-wide Secret list would fail and stop the
	// entire shared cache, App controller included, from ever starting.
	// Nil falls back to the cached client, which keeps tests and embedders that
	// do not wire one working exactly as before.
	SecretClient client.Client
	// BackupSourceNamespace holds the GitOps-installed S3 credential that tenant
	// namespaces are projected from (ADR043 D8.4) — the shared apps namespace.
	// Empty disables projection, correct for a single-namespace deployment.
	BackupSourceNamespace string
	// WorkspaceBackupKeys, when set, requires each workspace's own backup key
	// (BEX_TENANT_BACKUP_KEYS=workspace): the shared key is never projected,
	// and a datastore's backups wait for this minter instead.
	WorkspaceBackupKeys *TenantBackupCredentials
	// BackupHelperImage is the image the backup CronJob's encrypt stage runs
	// (its /backup-encrypt entrypoint). It is the OPERATOR'S OWN image — see
	// selfimage.Resolve — so the stage that handles the plaintext RDB runs
	// first-party code from an artifact bex builds, signs and digest-pins,
	// rather than fetching age at run time (w7/m85, ADR068 #9). Required only
	// when Backup.AgePublicKey is set; that combination fails closed.
	BackupHelperImage string
	// InternalProxyImage is the operator's own image. Manager requires it for
	// the internal-auth proxy; an empty value preserves legacy embedded controllers.
	InternalProxyImage string
	// FinalizerOverrunAfter overrides finalizerOverrunAfter — the window past
	// which a still-running KeyValue finalization is surfaced as DeletionStalled
	// (w8/012). Zero uses the package default; tests set a tiny duration.
	FinalizerOverrunAfter time.Duration
}

// secretClient prefers the uncached reader for tenant-namespace Secret access,
// falling back to the cached client (see DatabaseReconciler.secretClient).
func (r *KeyValueReconciler) secretClient() client.Client {
	return cmp.Or(r.SecretClient, r.Client)
}

// +kubebuilder:rbac:groups=app.bex.co,resources=keyvalues,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=app.bex.co,resources=keyvalues/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=app.bex.co,resources=keyvalues/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;patch
// +kubebuilder:rbac:groups=storage.k8s.io,resources=storageclasses,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch;create;update;patch;delete
// Secrets access is namespace-scoped to the apps namespace via deploy/gitops/base/operator-apps-rbac.yaml.

func (r *KeyValueReconciler) keyValueStorageIntent(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	desiredGB int32,
) (*appsv1.StatefulSet, int32, ctrl.Result, bool, error) {
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
	if err := r.Get(ctx, client.ObjectKeyFromObject(sts), sts); err != nil && !apierrors.IsNotFound(err) {
		result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonStatefulSetReadFailed, err)
		return nil, 0, result, true, failErr
	}
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
		Name: keyValuePVCName(kv.Name), Namespace: kv.Namespace,
	}}
	if err := r.Get(ctx, client.ObjectKeyFromObject(pvc), pvc); err != nil && !apierrors.IsNotFound(err) {
		result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonPVCReadFailed, err)
		return nil, 0, result, true, failErr
	}
	// PVC capacity is deliberately absent — see growOnlyIntent.
	currentGB, effectiveGB, shrink := growOnlyIntent(
		kv.Status.AllocatedStorageGB, kv.Status.ObservedStorageGB, kv.Spec.StorageGB, desiredGB,
		statefulSetStorageGB(sts), pvcRequestedStorageGB(pvc))
	if shrink {
		return nil, 0, ctrl.Result{}, true, r.rejectKeyValueStorageShrink(ctx, kv, currentGB, kv.Spec.StorageGB)
	}
	return sts, effectiveGB, ctrl.Result{}, false, nil
}

// keyValueTemplateListens reports whether sts's pod template runs an older
// store's static TLS listener (a required certificate mount).
func keyValueTemplateListens(sts *appsv1.StatefulSet) bool {
	return keyValueTLSVolume(sts.Spec.Template.Spec.Volumes) != nil && !keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes)
}

// reconcileKeyValueTLS manages the TLS listener's Certificate, kept for as long
// as the listener runs (public or not, w4/m233). The Certificate and the Secret
// it writes share one name — tlsSecretName is both.
func (r *KeyValueReconciler) reconcileKeyValueTLS(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	public, listener bool,
	tlsSecretName string,
) (string, error) {
	if public && r.ClusterIssuer == "" && r.WildcardTLSSecret.Name == "" {
		kv.Status.ExternalHost = ""
		return appv1alpha1.ReasonTLSIssuerMissing, fmt.Errorf("BEX_CLUSTER_ISSUER is required for a public Key Value endpoint")
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	certificate.SetName(tlsSecretName)
	certificate.SetNamespace(kv.Namespace)
	if !listener {
		if err := r.withdrawKeyValueWildcardTLS(ctx, kv); err != nil {
			return appv1alpha1.ReasonCertificateCleanupFailed, err
		}
		if err := cmp.Or(r.APIReader, client.Reader(r.Client)).Get(ctx, client.ObjectKeyFromObject(certificate), certificate); err != nil {
			return appv1alpha1.ReasonCertificateCleanupFailed, client.IgnoreNotFound(err)
		}
		if _, err := r.rememberKeyValueTLSCertificate(ctx, kv, certificate); err != nil {
			return appv1alpha1.ReasonCertificateCleanupFailed, err
		}
		return appv1alpha1.ReasonCertificateCleanupFailed, deleteKeyValueTLSObject(ctx, r.Client, certificate)
	}
	if !public {
		// A private store's kept listener stays on the Certificate as issued
		// (cert-manager still renews it). Not reconciling it here means a TLS
		// fault cannot stall the store's other reconciles.
		return "", nil
	}
	// Do not let secretTemplate provenance relabel an unrelated or previous
	// lifetime's private key into this lifetime's cleanup authority.
	secret := &corev1.Secret{}
	if err := r.secretClient().Get(ctx, client.ObjectKeyFromObject(certificate), secret); err == nil {
		identity, identityErr := r.keyValueTLSIdentity(kv)
		if identityErr != nil {
			return appv1alpha1.ReasonCertificateFailed, identityErr
		}
		existing := certificate.DeepCopy()
		if readErr := cmp.Or(r.APIReader, client.Reader(r.Client)).Get(ctx, client.ObjectKeyFromObject(existing), existing); readErr == nil {
			if _, err := r.rememberKeyValueTLSCertificate(ctx, kv, existing); err != nil {
				return appv1alpha1.ReasonCertificateFailed, err
			}
			identity, identityErr = r.keyValueTLSIdentity(kv)
			if identityErr != nil {
				return appv1alpha1.ReasonCertificateFailed, identityErr
			}
		} else if !apierrors.IsNotFound(readErr) {
			return appv1alpha1.ReasonCertificateFailed, readErr
		}
		if err := validateKeyValueTLSSecret(kv, secret, identity); err != nil {
			return appv1alpha1.ReasonCertificateFailed, err
		}
		// Bind verified legacy issuance before changing the producer. Deletion
		// can then recognize its old output even before cert-manager has copied
		// the new secretTemplate labels or issued for the new domain/issuer.
		if secret.Labels[execution.LabelKeyValueUID] == "" {
			patch := client.MergeFromWithOptions(secret.DeepCopy(), client.MergeFromWithOptimisticLock{})
			metav1.SetMetaDataLabel(&secret.ObjectMeta, execution.LabelKeyValueUID, string(kv.UID))
			if err := r.secretClient().Patch(ctx, secret, patch); err != nil {
				return appv1alpha1.ReasonCertificateFailed, err
			}
		}
	} else if !apierrors.IsNotFound(err) {
		return appv1alpha1.ReasonCertificateFailed, err
	}
	host := fmt.Sprintf("%s.%s", kv.Name, r.KvDomain)
	if r.WildcardTLSSecret.Name != "" {
		return appv1alpha1.ReasonCertificateFailed, r.copyKeyValueWildcardTLS(ctx, kv, certificate, host)
	}
	spec := map[string]any{
		"secretName":     tlsSecretName,
		"secretTemplate": map[string]any{"labels": map[string]any{execution.LabelKeyValueUID: string(kv.UID)}},
		"dnsNames":       []any{host},
		"issuerRef":      clusterIssuerRef(r.ClusterIssuer),
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, certificate, func() error {
		if certificate.GetResourceVersion() != "" && !metav1.IsControlledBy(certificate, kv) {
			return fmt.Errorf("refusing foreign KeyValue TLS Certificate")
		}
		if err := projectUnstructuredSpec(certificate, spec); err != nil {
			return err
		}
		return controllerutil.SetControllerReference(kv, certificate, r.Scheme)
	})
	return appv1alpha1.ReasonCertificateFailed, err
}

func (r *KeyValueReconciler) reconcileKeyValueCredentials(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	intent keyValueIntent,
) (*corev1.Secret, ctrl.Result, bool, error) {
	// The auth Secret is the only password authority and is immutable. Seed it
	// from the legacy connection Secret during migration so an upgrade never
	// rotates an existing store; the one exception is keyValuePasswordUnheld's,
	// which writes a new authority under a new name (keyvalue_authority.go).
	connection := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
	if err := r.secretClient().Get(ctx, client.ObjectKeyFromObject(connection), connection); err != nil && !apierrors.IsNotFound(err) {
		result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonSecretFailed, err)
		return nil, result, true, failErr
	}
	auth, err := r.reconcileKeyValueAuthority(ctx, kv, connection.Data[kvPasswordKey], intent)
	if err != nil {
		result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonCredentialSecretFailed, err)
		return nil, result, true, failErr
	}
	// Enabled internal auth (w5/m268) puts the password back into the URL
	// from the first reconcile that sees it.
	desiredData := keyValueConnectionSecretData(kv, string(auth.Data[kvPasswordKey]), intent.internalHost,
		kv.Spec.Public && r.KvDomain != "", r.KvDomain)
	if connection.Immutable != nil && *connection.Immutable && !secretDataEqual(connection.Data, desiredData) {
		if err := r.Delete(ctx, connection); err != nil && !apierrors.IsNotFound(err) {
			result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonSecretRecreateFailed, err)
			return nil, result, true, failErr
		}
		return r.awaitKeyValueSecretsRebuild(ctx, kv)
	}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.secretClient(), connection, func() error {
		connection.Data = desiredData
		connection.Immutable = new(true)
		return controllerutil.SetControllerReference(kv, connection, r.Scheme)
	}); err != nil {
		result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonSecretFailed, err)
		return nil, result, true, failErr
	}
	return auth, ctrl.Result{}, false, nil
}

// awaitKeyValueSecretsRebuild ends a pass that deleted an immutable
// credential Secret, for the next pass to write it again. Deleting a Secret
// touches no pod, so a serving store stays Ready: an access flip with the
// listener kept restarts nothing, and bex-api reads that write as
// restart-free only while Ready holds (w4/m233). A new password's restart
// reads as converging from the pass that rolls the pods.
func (r *KeyValueReconciler) awaitKeyValueSecretsRebuild(ctx context.Context, kv *appv1alpha1.KeyValue) (*corev1.Secret, ctrl.Result, bool, error) {
	if kv.Status.Phase != appv1alpha1.KVPhaseReady || !meta.IsStatusConditionTrue(kv.Status.Conditions, appv1alpha1.ConditionReady) {
		kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
		meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
			Reason: appv1alpha1.ReasonConnectionSecretRebuilding, Message: "rebuilding immutable connection information", ObservedGeneration: kv.Generation})
		if err := updateStatusIfChanged(ctx, r.Client, kv); err != nil {
			return nil, ctrl.Result{}, true, err
		}
	}
	return nil, ctrl.Result{RequeueAfter: time.Second}, true, nil
}

// keyValuePasswordUnheld reports whether no client can hold the store's
// password, so the operator may replace one of another shape than Render's
// without any client meeting the change (w22/m1092, ADR021 § 6). Render
// documents no Key Value password change, and its TypeScript SDK cannot parse
// a connection string whose password holds a `-`, as about two in five of the
// stores minted before w22/078 do. Each condition closes one way to hold it:
//
//   - a private store has no external route: kv-sni-proxy routes only a
//     spec.public store (cmd/kv-sni-proxy);
//   - with internal authentication off and the stable Service cut over to the
//     auth proxy, every internal client goes through kv-internal-proxy in
//     InjectAuth mode, which accepts any password a client sends
//     (internal/kvinternalauth);
//   - the store keeps its data across the one restart a credential change
//     costs: it persists, or no process runs (suspended). A running store
//     with persistence off, an in-memory Free store among them, would come
//     back empty.
func keyValuePasswordUnheld(kv *appv1alpha1.KeyValue, plan tiers.ValkeyTier) bool {
	if kv.Spec.Public || !kv.InternalURLCredentialFree() {
		return false
	}
	return kv.Spec.Suspended || (!plan.InMemory() && kv.Spec.PersistenceMode != keyValueOffMode)
}

// reconcileKeyValuePlatformCredential returns the immutable Secret holding the
// kvPlatformUser password, generating it once. Nothing names it in status or
// copies it into the connection Secret, so no API reveals it; it is separate
// from the auth Secret because that one is immutable and predates the user.
// It shares the tenant's namespace, so it is labeled protected: an App that
// names it in its env or files is refused, or a tenant could mount a password
// that outranks its own ACL.
func (r *KeyValueReconciler) reconcileKeyValuePlatformCredential(ctx context.Context, kv *appv1alpha1.KeyValue) (*corev1.Secret, error) {
	platform := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: kv.Name + "-platform", Namespace: kv.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.secretClient(), platform, func() error {
		if len(platform.Data[kvPasswordKey]) == 0 {
			password, err := credpw.Generate()
			if err != nil {
				return err
			}
			platform.Data = map[string][]byte{kvPasswordKey: []byte(password)}
		}
		platform.Immutable = new(true)
		metav1.SetMetaDataLabel(&platform.ObjectMeta, execution.LabelProtectedFromTenantMount, execution.ProtectedFromTenantMount)
		return controllerutil.SetControllerReference(kv, platform, r.Scheme)
	})
	return platform, err
}

// reconcileKeyValueBackupNetworkPolicy supplies the egress the backup and purge
// Jobs need on top of the platform-wide Cilium node/metadata egress deny
// (deploy/gitops/base/tenant-node-egress.yaml). That CiliumNetworkPolicy selects
// every app.bex.co/workspace-labelled pod into egress default-deny and relies on
// each tenant workload's own operator-managed allow to restore DNS, in-namespace,
// and internet egress — Apps get theirs from their hosting namespace's
// namespace-wide policies. A KeyValue's Jobs carry the workspace label yet run in
// the shared apps namespace with no such allow, so the snapshot step cannot
// resolve the Valkey Service (DNS "Try again") and no backup ever uploads
// (w5/039). This k8s NetworkPolicy is additive — the Cilium deny still wins for
// the node/metadata ranges — and is a harmless no-op where a namespace-wide allow
// already covers these pods. It is scoped to the Job pods (keyValueJobPeer); the
// Valkey server pods, which never dial out, keep their default-deny egress
// untouched.
func (r *KeyValueReconciler) reconcileKeyValueBackupNetworkPolicy(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	udp, tcp := corev1.ProtocolUDP, corev1.ProtocolTCP
	dnsPort := intstr.FromInt(53)
	valkeyPort := intstr.FromInt(kvPort)
	valkeyTLSPort := intstr.FromInt(kvTLSPort)
	np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: kv.Name + "-backup-egress", Namespace: kv.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, np, func() error {
		np.Spec = networkingv1.NetworkPolicySpec{
			PodSelector: *keyValueJobPeer(kv),
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{
					// DNS to kube-system CoreDNS — resolve the Valkey Service + S3 host.
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &udp, Port: &dnsPort},
						{Protocol: &tcp, Port: &dnsPort},
					},
					To: []networkingv1.NetworkPolicyPeer{{
						NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
							"kubernetes.io/metadata.name": "kube-system",
						}},
					}},
				},
				{
					// The snapshot step dials the Valkey Service (6379, or 6380 when
					// public TLS is on) — a private pod IP the internet rule excludes,
					// so it needs its own in-namespace allow to the KeyValue's pods.
					Ports: []networkingv1.NetworkPolicyPort{
						{Protocol: &tcp, Port: &valkeyPort},
						{Protocol: &tcp, Port: &valkeyTLSPort},
					},
					To: []networkingv1.NetworkPolicyPeer{{
						PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{labelKeyValue: kv.Name}},
					}},
				},
				{
					// Public internet minus in-cluster/private + metadata ranges: the
					// upload/purge step reaches the object store. Mirrors the hosting-
					// namespace internet-egress shape (ADR022/ADR043).
					To: []networkingv1.NetworkPolicyPeer{{
						IPBlock: &networkingv1.IPBlock{
							CIDR: "0.0.0.0/0",
							Except: []string{
								"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
								"100.64.0.0/10", "169.254.0.0/16",
							},
						},
					}},
				},
			},
		}
		return controllerutil.SetControllerReference(kv, np, r.Scheme)
	})
	return err
}

// keyValueIntent is the derived shape one reconcile pass authors: everything
// computed from the KeyValue spec + plan that the Service and the StatefulSet
// both need, resolved once instead of threaded as loose locals. Mirrors
// clusterParams/databaseBackupIntent in database_controller.go.
type keyValueIntent struct {
	plan      tiers.ValkeyTier
	storageGB int32
	// storageClass is KeyValueReconciler.StorageClass, the class a new
	// StatefulSet's claim template names (datastoreStorageClass).
	storageClass string
	internalHost string
	public       bool
	// tlsRuntime selects the runtime TLS switch (w8/m134, keyvalue_tls_runtime.go):
	// the certificate is mounted optional, the server starts the listener
	// only when it is present, and the operator opens and closes it with
	// CONFIG SET. The pod template is then the same public or private.
	tlsRuntime bool
	// tlsListener keeps the Certificate. With tlsRuntime it follows public.
	// Otherwise it is an older store's static listener, kept (with its
	// certificate) once the pod runs it, public or not: adding or dropping it
	// changes the pod template and restarts the store, so such a store gains
	// it only at its first enable (w4/m233). It is dropped while suspended,
	// when no process runs to restart. External access stays gated by public,
	// at the Service's TLS port and the kv-sni-proxy's route.
	tlsListener   bool
	tlsSecretName string
	// replicas is 0 while suspended — the PVC, Secret, Service and route are
	// kept, so resume restores the same data, password and endpoint (Render's
	// KV suspend).
	replicas  int32
	labels    map[string]string
	podLabels map[string]string
	// authSecretName, platformSecretName and credentialRevision are filled in
	// after the credential Secrets reconcile, which is the only step that must
	// precede the workload.
	authSecretName       string
	platformSecretName   string
	credentialRevision   string
	persistenceToken     string
	persistenceSource    string
	persistenceLegacyPod *corev1.Pod
	skipPersistenceInit  bool
	internalProxy        bool
	// heldMaxclients, when set, is the --maxclients ("" for none) an existing
	// template keeps because CONFIG SET can bring its server to the plan's
	// (applyKeyValueStatefulSet).
	heldMaxclients *string
	// withoutUsername renders the server without the store's id user, as an
	// existing template started before it holds (applyKeyValueStatefulSet);
	// ACL SETUSER adds the user to its server (reconcileKeyValueUsername).
	withoutUsername bool
	// heldImageNames keeps the names an existing template gives its images
	// (holdImageNames).
	heldImageNames bool
}

func keyValueIntentFor(kv *appv1alpha1.KeyValue, plan tiers.ValkeyTier, storageGB int32, kvDomain string, listening, tlsRuntime bool) keyValueIntent {
	replicas := plan.Instances
	if kv.Spec.Suspended {
		replicas = 0
	}
	// Pod-template labels are the selector labels plus the workspace label, so
	// same-workspace NetworkPolicy selectors can reach the Valkey instance.
	podLabels := map[string]string{labelKeyValue: kv.Name}
	if ws := kv.Labels[labelWorkspace]; ws != "" {
		podLabels[labelWorkspace] = ws
	}
	if env := kv.Labels[labelEnvironment]; env != "" {
		podLabels[labelEnvironment] = env
	}
	podLabels = withRegion(podLabels, kv)
	public := kv.Spec.Public && kvDomain != ""
	tlsListener := public || (listening && kvDomain != "" && !kv.Spec.Suspended)
	if tlsRuntime {
		tlsListener = public
	}
	return keyValueIntent{
		plan:          plan,
		storageGB:     storageGB,
		internalHost:  fmt.Sprintf("%s.%s.svc", kv.Name, kv.Namespace),
		public:        public,
		tlsRuntime:    tlsRuntime,
		tlsListener:   tlsListener,
		tlsSecretName: keyValueTLSName(kv),
		replicas:      replicas,
		labels:        map[string]string{labelKeyValue: kv.Name},
		podLabels:     podLabels,
	}
}

// reconcileKeyValueService authors the ClusterIP Service behind the internal
// DNS name "<name>.<ns>.svc", which is also the StatefulSet's serviceName.
//
// It is a ClusterIP Service, not a headless one (w1/m166). Measured on
// production 2026-10-02: through a restart, a headless Service's A record goes
// pod IP → NXDOMAIN (no ready endpoint) → new pod IP, and CoreDNS (`cache 30`,
// two replicas) kept serving the old IP and the NXDOMAIN for ~28s after the new
// pod was Ready — every resolver (kv-sni-proxy, tenant Apps) flapped between the
// stale and the fresh answer while the API already said available. A ClusterIP's
// A record never changes for the Service's life; the dataplane re-points the VIP
// at the new endpoint within about a second of it turning Ready.
func (r *KeyValueReconciler) reconcileKeyValueService(ctx context.Context, kv *appv1alpha1.KeyValue, intent keyValueIntent) error {
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
	mutate := func() error {
		usingProxy := svc.Spec.Selector[labelKeyValueInternalProxy] == kv.Name
		svc.Spec.Type = corev1.ServiceTypeClusterIP
		svc.Spec.Selector = intent.labels
		if intent.internalProxy || usingProxy {
			svc.Spec.Selector = map[string]string{labelKeyValueInternalProxy: kv.Name}
		}
		svc.Spec.Ports = []corev1.ServicePort{{Port: kvPort, TargetPort: intstr.FromInt(kvPort), Name: keyValueContainerName}}
		if intent.public {
			svc.Spec.Ports = append(svc.Spec.Ports,
				corev1.ServicePort{Port: kvTLSPort, TargetPort: intstr.FromInt(kvTLSPort), Name: "valkey-tls"},
				// A Service port rolls nothing, so every public store has it at
				// once; a proxy that does not listen on it yet refuses the dial.
				corev1.ServicePort{
					Port: KeyValueAllowListRefusalPort, TargetPort: intstr.FromInt(KeyValueAllowListRefusalPort),
					Name: kvAllowListRefusalPortName,
				})
		}
		applyServicePortServerDefaults(svc.Spec.Ports)
		return controllerutil.SetControllerReference(kv, svc, r.Scheme)
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, mutate)
	return err
}

// ensureKeyValueVolumeKey mints the passphrase of the claim a new StatefulSet
// is about to make, so the Secret exists before its pod first mounts the
// volume (w4/m714). The claim's name is fixed (keyValuePVCName), so its Secret
// is known up front. It is owned by the KeyValue until the claim exists;
// DatastoreVolumeKeyReconciler then adds the claim, so the Secret outlives
// both. An existing StatefulSet's claim template is immutable and keeps its
// class, so there is nothing to mint for it here, nor for an in-memory Free
// store, which has no claim (w4/m726).
func (r *KeyValueReconciler) ensureKeyValueVolumeKey(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, plan tiers.ValkeyTier) error {
	if !sts.CreationTimestamp.IsZero() || plan.InMemory() {
		return nil
	}
	key := client.ObjectKey{Namespace: kv.Namespace, Name: volumeLUKSSecretName(keyValuePVCName(kv.Name))}
	_, err := ensureLUKSPassphrase(ctx, r.secretClient(), key, nil,
		func(secret *corev1.Secret) error { return controllerutil.SetControllerReference(kv, secret, r.Scheme) })
	return err
}

// reconcileKeyValueWorkload authors the single-instance Valkey StatefulSet,
// sized to the tier.
func (r *KeyValueReconciler) reconcileKeyValueWorkload(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, intent keyValueIntent) error {
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sts, func() error {
		applyKeyValueStatefulSet(sts, kv, intent)
		return controllerutil.SetControllerReference(kv, sts, r.Scheme)
	})
	return err
}

// writeKeyValueStatefulSet writes the desired StatefulSet shape, the policy
// included; applyKeyValueStatefulSet decides which policy.
func writeKeyValueStatefulSet(sts *appsv1.StatefulSet, kv *appv1alpha1.KeyValue, intent keyValueIntent) {
	before := sts.Spec.Template.DeepCopy()
	// Capture legacy authority before replacing the old flags; never change this
	// fallback on subsequent edits (including edits while suspended). The PVC
	// marker takes over after the first initializer runs.
	sourceMode := cmp.Or(intent.persistenceSource, keyValuePersistenceSource(sts, kv.Spec.PersistenceMode))
	if intent.persistenceToken == "" {
		intent.persistenceToken = sts.Spec.Template.Annotations[keyValuePersistenceTokenAnnotation]
	}
	// selector / serviceName / volumeClaimTemplates are immutable on a
	// StatefulSet — set them once, at create. The pod template (resources,
	// image, env) is reapplied every reconcile so a plan/version bump rolls.
	if sts.CreationTimestamp.IsZero() {
		sts.Spec.Selector = &metav1.LabelSelector{MatchLabels: intent.labels}
		sts.Spec.ServiceName = kv.Name
		// An in-memory Free store has no claim (w4/m726); its move to a plan
		// with a volume replaces the StatefulSet (replaceInMemoryKeyValue).
		if !intent.plan.InMemory() {
			sts.Spec.VolumeClaimTemplates = []corev1.PersistentVolumeClaim{{
				ObjectMeta: metav1.ObjectMeta{Name: "data", Labels: intent.labels},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse(fmt.Sprintf("%dGi", intent.storageGB)),
						},
					},
					StorageClassName: new(datastoreStorageClass(intent.storageClass)),
				},
			}}
		}
	}
	// PVC retention policy: delete PVCs when the StatefulSet is deleted (GA in
	// k8s 1.30, StatefulSetAutoDeletePVC feature gate) so Valkey data doesn't
	// orphan on KeyValue deletion. WhenScaled=Retain keeps PVCs on scale-down
	// (they'd re-attach on scale-up). This is mutable on an existing StatefulSet.
	sts.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}
	sts.Spec.Replicas = &intent.replicas
	sts.Spec.Template.Labels = intent.podLabels
	// A managed key-value store is a single-replica stateful service: an
	// eviction is downtime, so the cluster-autoscaler must never bin-pack
	// its node away. Manual/CAPI drains (node upgrades) still evict it —
	// the StatefulSet reschedules it elsewhere.
	sts.Spec.Template.Annotations = map[string]string{
		"cluster-autoscaler.kubernetes.io/safe-to-evict": "false",
		credentialRevisionAnnotation:                     intent.credentialRevision,
	}
	if !intent.skipPersistenceInit {
		sts.Spec.Template.Annotations[keyValuePersistenceSourceAnnotation] = sourceMode
		if intent.persistenceToken != "" {
			sts.Spec.Template.Annotations[keyValuePersistenceTokenAnnotation] = intent.persistenceToken
		}
		sts.Spec.Template.Spec.InitContainers = []corev1.Container{keyValuePersistenceInit(kv, intent, sourceMode)}
	}
	applyValkeyPodSpec(&sts.Spec.Template.Spec, kv, intent)
	if intent.heldImageNames {
		holdImageNames(sts.Spec.Template.Spec.InitContainers, before.Spec.InitContainers)
		holdImageNames(sts.Spec.Template.Spec.Containers, before.Spec.Containers)
	}
	holdDatastorePriority(&sts.Spec.Template, !sts.CreationTimestamp.IsZero(), before)
	holdIsolationLabel(&sts.Spec.Template, !sts.CreationTimestamp.IsZero(), before, inPlaceLabelsOf(kv))
}

// applyValkeyPodSpec writes the Valkey server + metrics-exporter template onto
// spec. It assigns only the fields this controller owns — never the whole
// PodSpec — so anything it does not own (nodeSelector, serviceAccountName, …)
// survives an update instead of being blanked and re-defaulted into a spurious
// rollout every reconcile. Tolerations and affinity are owned: the tier's
// serving pool sets them, and a standard tier clears them.
func applyValkeyPodSpec(spec *corev1.PodSpec, kv *appv1alpha1.KeyValue, intent keyValueIntent) {
	// Both passwords expand into the server's ACL args: the tenant's (default
	// user, also the readiness probe's) and the platform user's (the metrics
	// exporter's authenticated INFO scrape).
	passwordEnv := kvSecretEnv(kvPasswordEnv, intent.authSecretName)
	platformPasswordEnv := kvSecretEnv(kvPlatformPasswordEnv, intent.platformSecretName)
	user := kv.Name
	if intent.withoutUsername {
		user = ""
	}
	serverArgs := valkeyArgs(kv.Spec, intent.plan, user)
	if intent.heldMaxclients != nil {
		serverArgs = withValkeyArg(serverArgs, "--maxclients", *intent.heldMaxclients)
	}
	// Install the ephemeral Off directory with the handoff, never by rolling an
	// unchanged legacy cache merely because the operator was upgraded.
	if kv.Spec.PersistenceMode == "off" && !intent.skipPersistenceInit {
		serverArgs = append(serverArgs, "--dir", "/tmp")
	}
	serverPorts := []corev1.ContainerPort{{ContainerPort: kvPort, Name: keyValueContainerName}}
	var serverMounts []corev1.VolumeMount
	var volumes []corev1.Volume
	if intent.tlsRuntime || intent.tlsListener {
		serverPorts = append(serverPorts, corev1.ContainerPort{ContainerPort: kvTLSPort, Name: "valkey-tls"})
		serverMounts = append(serverMounts, corev1.VolumeMount{Name: kvTLSVolume, MountPath: kvTLSMountPath, ReadOnly: true})
		secret := &corev1.SecretVolumeSource{SecretName: intent.tlsSecretName}
		if intent.tlsRuntime {
			// The Secret exists only while the store is (or was) public; the
			// wrapper opens the listener at start only if it is there.
			secret.Optional = new(true)
			serverArgs = append([]string{"sh", "-c", kvTLSWrapperScript, "valkey-server"}, serverArgs...)
		} else {
			serverArgs = append(serverArgs, valkeyTLSArgs()...)
		}
		volumes = []corev1.Volume{{Name: kvTLSVolume, VolumeSource: corev1.VolumeSource{Secret: secret}}}
	}
	if intent.plan.InMemory() {
		// No claim: the working directory is the pod's own, and nothing
		// persists to it (valkeyArgs).
		volumes = append(volumes, corev1.Volume{Name: "data", VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: new(resource.MustParse(kvInMemoryDirLimit))},
		}})
	}
	spec.Volumes = volumes
	execution.PlaceOnServingPool(spec, intent.plan.ServingPool)
	// Harden the managed Valkey pod the same way tenant Deployments are (w1/m53):
	// drop ALL caps, no privilege escalation, RuntimeDefault seccomp, and no
	// ServiceAccount token mounted (Valkey never talks to the apiserver).
	spec.AutomountServiceAccountToken = new(false)
	spec.SecurityContext = &corev1.PodSecurityContext{
		FSGroup:             new(valkeyRunAsGroup),
		FSGroupChangePolicy: ptr.To(corev1.FSGroupChangeOnRootMismatch),
	}
	spec.Containers = []corev1.Container{{
		Name:  keyValueContainerName,
		Image: valkeyImage(kv.Spec.Version),
		// VALKEY_PASSWORD (env, below) expands in args — k8s substitutes
		// $(VAR) from the container env list. appendonly persists to the PVC.
		Args:            serverArgs,
		Ports:           serverPorts,
		Env:             []corev1.EnvVar{passwordEnv, platformPasswordEnv},
		Resources:       kvResources(intent.plan),
		SecurityContext: valkeySecCtx(),
		VolumeMounts:    append([]corev1.VolumeMount{{Name: "data", MountPath: kvDataPath}}, serverMounts...),
		ReadinessProbe:  valkeyReadinessProbe(),
	}, {
		// redis_exporter sidecar: exposes Valkey's INFO stats as Prometheus
		// metrics (redis_memory_used_bytes, redis_connected_clients, …) on
		// :9121, scraped by the valkey-instances job (deploy/gitops/base/
		// prometheus.yaml) and surfaced as the Key Value metrics tab (w5/011).
		Name:            "metrics",
		Image:           kvExporterImage,
		Env:             kvExporterEnv(platformPasswordEnv),
		Ports:           []corev1.ContainerPort{{ContainerPort: kvExporterPort, Name: "metrics"}},
		Resources:       kvExporterResources(),
		SecurityContext: execution.RestrictedContainerSecurityContext(),
	}}
	// Last, always — both containers are rebuilt whole above. Fill-if-empty, so
	// the pod-level fields this function leaves to the fetched object stay put.
	// See server_defaults.go.
	applyPodSpecServerDefaults(spec)
}

// valkeyReadinessProbe passes only when an authenticated PING answers PONG
// (w1/m166). A bare TCP accept on 6379 is not serving: Valkey accepts while it
// is still loading the dataset (`-LOADING`) and before AUTH works. The password
// reaches valkey-cli through REDISCLI_AUTH (the backup snapshot step's
// mechanism), never argv. Both listeners (6379 and the TLS 6380) are bound
// together before the dataset loads, so the TLS port cannot lag independently.
func valkeyReadinessProbe() *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{
			"sh", "-c", `[ "$(REDISCLI_AUTH="$VALKEY_PASSWORD" valkey-cli -p ` + strconv.Itoa(kvPort) + ` PING)" = PONG ]`,
		}}},
		PeriodSeconds:  kvReadinessPeriodSeconds,
		TimeoutSeconds: kvReadinessTimeoutSeconds,
	}
}

// forgetDeletedKeyValue drops the series of the store key that err says is
// gone, and returns any other failure to read it.
func forgetDeletedKeyValue(key client.ObjectKey, err error) error {
	if apierrors.IsNotFound(err) {
		forgetServedCertificateFailures(key)
	}
	return client.IgnoreNotFound(err)
}

func (r *KeyValueReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var kv appv1alpha1.KeyValue
	if err := r.Get(ctx, req.NamespacedName, &kv); err != nil {
		return ctrl.Result{}, forgetDeletedKeyValue(req.NamespacedName, err)
	}
	if !kv.DeletionTimestamp.IsZero() {
		return r.handleKeyValueDeletion(ctx, &kv)
	}
	// codex #11: refuse a KeyValue outside its canonical tenant namespace before
	// adding a finalizer or creating dependent resources. Same confused-deputy
	// threat as the Database guard above.
	if !canonicalNamespace(&kv.ObjectMeta) {
		logf.FromContext(ctx).Info("refusing KeyValue outside a canonical tenant namespace (codex #11)",
			"namespace", kv.Namespace, "name", kv.Name)
		return ctrl.Result{}, nil
	}

	if err := r.ensureKeyValueTLSFinalizer(ctx, &kv); err != nil {
		return ctrl.Result{}, err
	}

	plan, requestedStorageGB := resolveKVPlan(kv.Spec)
	backupEnabled := keyValueBackupsEnabled(plan, r.Backup)
	// Only a KeyValue that can write backups needs the purge finalizer. This
	// keeps the fully-disabled path byte-identical while retaining cleanup after
	// a paid store is later downgraded to Free.
	if backupEnabled {
		if res, done, err := stampFinalizer(ctx, r.Client, &kv, kvFinalizer); done {
			return res, err
		}
	}
	sts, storageGB, result, done, err := r.keyValueStorageIntent(ctx, &kv, requestedStorageGB)
	if done || err != nil {
		return result, err
	}
	// A Free store with a volume, one created before w4/m726, keeps the
	// memory it was created with; one without runs in memory.
	plan = tiers.Valkey.ForStore(kv.Spec.Plan, storageGB)
	if result, done, err := r.replaceInMemoryKeyValue(ctx, &kv, sts, plan); done || err != nil {
		return result, err
	}
	// The status counts too: a cached StatefulSet read can lag a first enable,
	// and dropping a running listener would restart the store unconfirmed.
	// A new store switches TLS at runtime: its pod mounts the certificate
	// optional, so a private store (whose Certificate is requested only once
	// public) still starts, and its first enable restarts nothing (w8/m134).
	listening := keyValueTemplateListens(sts) || (kv.Status.TLSListener && !kv.Status.TLSRuntimeSwitch)
	intent := keyValueIntentFor(&kv, plan, storageGB, r.KvDomain, listening,
		keyValueTLSRuntime(&kv, sts, r.KvDomain, listening))
	intent.storageClass = r.StorageClass
	// Validate public TLS before updating the workload. A missing issuer must
	// fail closed without publishing a public host.
	if reason, err := r.reconcileKeyValueTLS(ctx, &kv, intent.public, intent.tlsListener, intent.tlsSecretName); err != nil {
		return r.kvFail(ctx, &kv, reason, err)
	}

	if err := r.reconcileKeyValueBirth(ctx, &kv, sts, &intent); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonServiceFailed, err)
	}
	// --- credentials Secrets (created first so the StatefulSet's env ref resolves) ---
	auth, result, done, err := r.reconcileKeyValueCredentials(ctx, &kv, intent)
	if done || err != nil {
		return result, err
	}
	intent.authSecretName = auth.Name
	intent.credentialRevision = appv1alpha1.KeyValueCredentialRevision(auth.Data[kvPasswordKey])
	platform, err := r.reconcileKeyValuePlatformCredential(ctx, &kv)
	if err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonCredentialSecretFailed, err)
	}
	intent.platformSecretName = platform.Name

	if err := r.reconcileKeyValueInternalRoute(ctx, &kv, &intent); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonServiceFailed, err)
	}
	proxyCutPending := r.cutStaleKeyValueProxyClients(ctx, &kv, platform)
	if result, done, err := r.prepareKeyValuePersistence(ctx, &kv, sts, platform, &intent); done || err != nil {
		return result, err
	}
	if err := r.ensureKeyValueVolumeKey(ctx, &kv, sts, intent.plan); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonStatefulSetFailed, err)
	}
	if err := r.reconcileKeyValueWorkload(ctx, &kv, sts, intent); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonStatefulSetFailed, err)
	}
	r.retireKeyValueAuthorities(ctx, &kv, sts, intent.authSecretName)
	if err := reconcileEnvironmentPeerPolicy(ctx, r.Client, r.Scheme, &kv, kv.Labels[labelNetworkIsolation], "-environment-ingress", map[string]string{labelKeyValue: kv.Name}, keyValueJobPeer(&kv)); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonNetworkPolicyFailed, err)
	}
	if err := r.syncKeyValuePodIsolation(ctx, &kv); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonNetworkPolicyFailed, err)
	}

	// The backup/purge Jobs need egress the platform-wide Cilium node/metadata
	// deny withholds by default — install their allow before the CronJob fires.
	if err := r.reconcileKeyValueBackupNetworkPolicy(ctx, &kv); err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonBackupNetworkPolicyFailed, err)
	}

	backupKeyPending, err := r.reconcileKeyValueBackup(ctx, &kv, plan, intent.platformSecretName)
	if err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonBackupCronJobFailed, err)
	}

	runtimePending := r.reconcileKeyValueRuntime(ctx, &kv, sts, platform, intent)

	// Surface the connection coordinates (the password stays in the Secret).
	kv.Status.Host = intent.internalHost
	kv.Status.Port = kvPort
	kv.Status.SecretName = kv.Name
	kv.Status.CredentialSecretName = intent.authSecretName
	kv.Status.ObservedGeneration = kv.Generation

	storageState, err := r.reconcileKeyValueStorage(ctx, &kv, sts, intent.plan, storageGB)
	if err != nil {
		return r.kvFail(ctx, &kv, appv1alpha1.ReasonPVCResizeFailed, err)
	}
	if result, done, err := r.applyKeyValueStorageState(ctx, &kv, storageState); done || err != nil {
		return keyValueRuntimeRequeue(result, runtimePending, proxyCutPending, backupKeyPending), err
	}

	result, err = r.updateKeyValueReadiness(ctx, &kv, sts, intent.replicas, intent.credentialRevision)
	return keyValueRuntimeRequeue(result, runtimePending, proxyCutPending, backupKeyPending), err
}

// reconcileKeyValueBirth runs before the credentials, so a new store's
// connection Secret is written in Render's shapes from its first pass
// (w9/m521): credential-free while its Service routes through the proxy from
// birth, and naming the store's id, which every server started from a new
// template knows.
func (r *KeyValueReconciler) reconcileKeyValueBirth(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, intent *keyValueIntent) error {
	if sts.CreationTimestamp.IsZero() {
		kv.Status.Username = kv.Name
	}
	return r.routeKeyValueFromBirth(ctx, kv, intent)
}

// reconcileKeyValueRuntime records the external endpoint and brings the
// running server to the store's TLS listener, maxmemory policy, client limit
// and id user, each switched at runtime. It reports whether any switch is
// still pending.
//
// The optional external SNI endpoint is the metered Key Value front door: the
// shared kv-sni-proxy watches this KeyValue directly and owns SNI,
// resource/environment IP allowlisting, TLS pass-through, and backend→client
// accounting.
func (r *KeyValueReconciler) reconcileKeyValueRuntime(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, platform *corev1.Secret, intent keyValueIntent) (pending bool) {
	// Every store keeps its host, as every Render store answers an external
	// string (w9/134); only a public one is routed, issued a Certificate and
	// given a TLS port.
	kv.Status.ReservedExternalHost, kv.Status.ExternalHost = "", ""
	if r.KvDomain != "" {
		kv.Status.ReservedExternalHost = fmt.Sprintf("%s.%s", kv.Name, r.KvDomain)
	}
	if intent.public {
		kv.Status.ExternalHost = kv.Status.ReservedExternalHost
	}
	var tlsPending, policyPending bool
	var served *x509.Certificate
	kv.Status.TLSListener, served, tlsPending = r.reconcileKeyValueTLSListener(ctx, kv, sts, platform, intent)
	r.setKeyValuePublicCertificate(ctx, kv, intent.public, kv.Status.TLSListener, served)
	kv.Status.TLSRuntimeSwitch = intent.tlsRuntime
	kv.Status.MaxmemoryPolicy, policyPending = r.reconcileKeyValueMaxmemory(ctx, kv, sts, platform, intent)
	clientsPending := r.reconcileKeyValueMaxclients(ctx, kv, sts, platform, intent)
	usernamePending := r.reconcileKeyValueUsername(ctx, kv, sts, platform, intent)
	return tlsPending || policyPending || clientsPending || usernamePending
}

// keyValueRuntimeRequeue polls sooner while a runtime TLS, maxmemory or client
// limit switch is pending: no watch fires when cert-manager writes the Secret,
// the kubelet has had its time to project it, or a refused CONFIG SET can be
// retried. A stale
// proxy pod whose clients are being cut is polled sooner still.
func keyValueRuntimeRequeue(result ctrl.Result, pending, proxyCutPending, backupKeyPending bool) ctrl.Result {
	within := func(after time.Duration) {
		if result.RequeueAfter == 0 || result.RequeueAfter > after {
			result.RequeueAfter = after
		}
	}
	if pending {
		within(kvRuntimePendingRequeue)
	}
	if proxyCutPending {
		within(kvProxyCutRequeue)
	}
	if backupKeyPending {
		within(backupKeyRequeue)
	}
	return result
}

type keyValueStorageState struct {
	ready   bool
	failed  bool
	reason  string
	message string
	requeue time.Duration
}

func (r *KeyValueReconciler) applyKeyValueStorageState(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	state keyValueStorageState,
) (ctrl.Result, bool, error) {
	if state.ready || kv.Spec.Suspended {
		return ctrl.Result{}, false, nil
	}
	kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
	if state.failed {
		kv.Status.Phase = appv1alpha1.KVPhaseFailed
	}
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: state.reason,
		Message: state.message, ObservedGeneration: kv.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, kv); err != nil {
		return ctrl.Result{}, true, err
	}
	return ctrl.Result{RequeueAfter: state.requeue}, true, nil
}

// updateKeyValueReadiness keeps storage convergence and workload rollout as
// separate gates. A suspended store desires zero replicas and is healthy by
// that contract; a running store must converge on the current StatefulSet
// revision and current-revision Pod readiness.
func (r *KeyValueReconciler) updateKeyValueReadiness(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	sts *appsv1.StatefulSet,
	replicas int32,
	credentialRevision string,
) (ctrl.Result, error) {
	writtenGeneration := sts.Generation
	if err := r.Get(ctx, client.ObjectKeyFromObject(sts), sts); err != nil {
		return ctrl.Result{}, err
	}
	// Never acknowledge a cached Ready revision older than the template just written.
	rolloutReady := sts.Generation == writtenGeneration && statefulSetRolloutReady(sts, replicas)
	podsReady := r.keyValuePodsReady(ctx, kv, sts, replicas)
	proxyReady := r.keyValueInternalProxyReady(ctx, kv)
	listenerWait := keyValueFirstListenerWait(kv, time.Now())
	if kv.Spec.Suspended || (rolloutReady && podsReady && proxyReady && listenerWait == 0) {
		kv.Status.CredentialRevision = credentialRevision
		reason, message := appv1alpha1.ReasonProvisioned, "valkey ready"
		if kv.Spec.Suspended {
			reason, message = reasonSuspended, "valkey suspended (scaled to zero); persistence settings apply on resume"
		}
		kv.Status.Phase = appv1alpha1.KVPhaseReady
		meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: reason,
			Message: message, ObservedGeneration: kv.Generation,
		})
		// The health pass comes back every childHealthRequeue whether or not
		// anything changed, so only a pass that wrote a changed status logs,
		// as markRunning does for an App (w37/076).
		if !statusUnchanged(ctx, r.Client, kv) {
			if err := r.Status().Update(ctx, kv); err != nil {
				return ctrl.Result{}, err
			}
			logf.FromContext(ctx).Info("keyvalue reconciled", "name", kv.Name, "host", kv.Status.Host, "suspended", kv.Spec.Suspended)
		}
		return ctrl.Result{RequeueAfter: childHealthRequeue}, nil
	}

	kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
	reason, message := appv1alpha1.ReasonProvisioning, "waiting for the current Valkey StatefulSet revision"
	if !proxyReady {
		message = "waiting for the internal Key Value proxy"
	}
	if rolloutReady && !podsReady {
		reason, message = appv1alpha1.ReasonPodUnready, "a current Valkey pod is not Ready"
	}
	requeue := kvStorageRequeue
	if rolloutReady && podsReady && proxyReady {
		message = "waiting for the external TLS listener"
		requeue = min(requeue, listenerWait)
	}
	if persistenceReason, persistenceMessage := r.keyValuePersistenceProgress(ctx, kv, sts); persistenceReason != "" {
		reason, message = persistenceReason, persistenceMessage
		if reason == appv1alpha1.ReasonPersistenceTransitionFailed {
			kv.Status.Phase = appv1alpha1.KVPhaseFailed
		}
	}
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: kv.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, kv); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

// kvFirstListenerWait bounds how long a store created public reads creating
// while its external TLS listener has not opened. The listener opens within a
// minute of the create, once the certificate is issued; a certificate
// still not issued after this reads available with externalCertificate
// pending, so a stalled issuance never holds the store's internal clients.
const kvFirstListenerWait = 5 * time.Minute

// keyValueFirstListenerWait is how much longer a store created public stays
// creating for its external TLS listener (w9/m521): connection info hands out
// the external URL from the create, as Render's does, and Render's available
// means every string it handed out connects. Zero once the listener runs, for
// a store that has been available before (a later first enable reads
// available with externalCertificate pending, and a restart reads
// config_restart), when the certificate failed (externalCertificate failed),
// or after kvFirstListenerWait.
func keyValueFirstListenerWait(kv *appv1alpha1.KeyValue, now time.Time) time.Duration {
	if kv.Status.ExternalHost == "" || kv.Status.TLSListener || kv.Status.CredentialRevision != "" {
		return 0
	}
	if c := meta.FindStatusCondition(kv.Status.Conditions, appv1alpha1.ConditionPublicCertificateReady); c != nil &&
		slices.Contains(appv1alpha1.PublicCertificateFailedReasons, c.Reason) {
		return 0
	}
	return max(kvFirstListenerWait-now.Sub(kv.CreationTimestamp.Time), 0)
}

func keyValuePVCName(name string) string {
	return "data-" + name + "-0"
}

func statefulSetStorageGB(sts *appsv1.StatefulSet) int32 {
	if sts == nil || len(sts.Spec.VolumeClaimTemplates) == 0 {
		return 0
	}
	return quantityGiCeil(sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage])
}

func pvcRequestedStorageGB(pvc *corev1.PersistentVolumeClaim) int32 {
	if pvc == nil {
		return 0
	}
	return quantityGiCeil(pvc.Spec.Resources.Requests[corev1.ResourceStorage])
}

func pvcCapacityStorageGB(pvc *corev1.PersistentVolumeClaim) int32 {
	if pvc == nil {
		return 0
	}
	return quantityGiCeil(pvc.Status.Capacity[corev1.ResourceStorage])
}

func statefulSetRolloutReady(sts *appsv1.StatefulSet, replicas int32) bool {
	return sts.Status.ObservedGeneration >= sts.Generation &&
		sts.Status.CurrentRevision != "" &&
		sts.Status.CurrentRevision == sts.Status.UpdateRevision &&
		sts.Status.CurrentReplicas == replicas &&
		sts.Status.UpdatedReplicas == replicas &&
		sts.Status.ReadyReplicas >= replicas &&
		sts.Status.AvailableReplicas >= replicas
}

// keyValuePodsReady is currentRevisionPodsReady over the KeyValue label and
// the StatefulSet controller's own revision label (see that helper for the
// inconclusive-true semantics it shares with deploymentPodsReady).
func (r *KeyValueReconciler) keyValuePodsReady(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, replicas int32) bool {
	if replicas == 0 {
		return true
	}
	return currentRevisionPodsReady(ctx, r.Client, kv.Namespace, map[string]string{labelKeyValue: kv.Name},
		appsv1.StatefulSetRevisionLabel, sts.Status.UpdateRevision, replicas)
}

func (r *KeyValueReconciler) rejectKeyValueStorageShrink(ctx context.Context, kv *appv1alpha1.KeyValue, current, requested int32) error {
	kv.Status.Phase = appv1alpha1.KVPhaseFailed
	kv.Status.AllocatedStorageGB = current
	message := fmt.Sprintf("Valkey storage is grow-only: requested %d GB is below the allocated %d GB", requested, current)
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: conditionStorageReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonStorageShrinkRejected,
		Message: message, ObservedGeneration: kv.Generation,
	})
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonStorageShrinkRejected,
		Message: message, ObservedGeneration: kv.Generation,
	})
	return updateStatusIfChanged(ctx, r.Client, kv)
}

// reconcileKeyValueStorage converges the Valkey PVC toward desiredGB in three
// phases: await the PVC's creation, grow it if the request is behind, then
// report the observed capacity. status.allocatedStorageGB is the logical
// allocation (plan floor, explicit intent, accepted growth); the physical PVC
// capacity is recorded separately in status.storageCapacityGB (w4/m193).
// An in-memory Free store has none to converge (w4/m726).
func (r *KeyValueReconciler) reconcileKeyValueStorage(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, plan tiers.ValkeyTier, desiredGB int32) (keyValueStorageState, error) {
	if plan.InMemory() {
		return inMemoryKeyValueStorage(kv), nil
	}
	pvc := &corev1.PersistentVolumeClaim{}
	key := client.ObjectKey{Namespace: kv.Namespace, Name: keyValuePVCName(kv.Name)}
	if err := r.Get(ctx, key, pvc); err != nil {
		if !apierrors.IsNotFound(err) {
			return keyValueStorageState{}, err
		}
		return awaitKeyValuePVC(kv, sts, desiredGB), nil
	}

	requestedGB := pvcRequestedStorageGB(pvc)
	capacityGB := pvcCapacityStorageGB(pvc)
	// Capacity is physical: it only gates readiness in finalizeKeyValueStorage
	// and never raises the logical allocation (see growOnlyIntent).
	desiredGB = max(desiredGB, requestedGB)
	if desiredGB > requestedGB {
		blocked, err := r.expandKeyValuePVC(ctx, kv, pvc, desiredGB)
		if err != nil {
			return keyValueStorageState{}, err
		}
		if blocked != nil {
			return *blocked, nil
		}
		requestedGB = desiredGB
	}
	return finalizeKeyValueStorage(kv, pvc, desiredGB, requestedGB, capacityGB), nil
}

// inMemoryKeyValueStorage records an in-memory Free store's storage: none,
// and nothing to wait for (w4/m726). A zero allocation is what tells bex-api
// the store is in memory (keyvalue.inMemory).
func inMemoryKeyValueStorage(kv *appv1alpha1.KeyValue) keyValueStorageState {
	kv.Status.AllocatedStorageGB = 0
	kv.Status.ObservedStorageGB = kv.Spec.StorageGB
	kv.Status.StorageCapacityGB = 0
	state := keyValueStorageState{ready: true, reason: appv1alpha1.ReasonStorageInMemory, message: "an in-memory Free instance has no volume"}
	setKeyValueStorageCondition(kv, state)
	return state
}

// replaceInMemoryKeyValue replaces an in-memory Free store's StatefulSet once
// the store needs a volume, which a move to a paid plan gives it (w4/m726). A
// claim template cannot be added to a StatefulSet in place, and the store has
// nothing on disk to keep: as on Render, the upgrade deletes its data.
// Foreground deletion removes the pod before the StatefulSet, so the pass
// after it is gone creates the new one, with its claim, as for a new store.
func (r *KeyValueReconciler) replaceInMemoryKeyValue(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, plan tiers.ValkeyTier) (ctrl.Result, bool, error) {
	if plan.InMemory() || sts.UID == "" || len(sts.Spec.VolumeClaimTemplates) > 0 || !metav1.IsControlledBy(sts, kv) {
		return ctrl.Result{}, false, nil
	}
	if sts.DeletionTimestamp.IsZero() {
		err := r.Delete(ctx, sts, client.Preconditions{UID: &sts.UID}, client.PropagationPolicy(metav1.DeletePropagationForeground))
		if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsConflict(err) {
			result, failErr := r.kvFail(ctx, kv, appv1alpha1.ReasonStatefulSetFailed, err)
			return result, true, failErr
		}
	}
	kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonProvisioning,
		Message: "moving the in-memory Free instance onto a volume for its new plan; its data is deleted", ObservedGeneration: kv.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, kv); err != nil {
		return ctrl.Result{}, true, err
	}
	// The StatefulSet and pod watches drive the deletion's progress; the
	// requeue is only a backstop.
	return ctrl.Result{RequeueAfter: kvStorageRequeue}, true, nil
}

// awaitKeyValuePVC records the pre-creation state: the StatefulSet's own
// template size is the best allocation estimate until the PVC exists.
func awaitKeyValuePVC(kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, desiredGB int32) keyValueStorageState {
	kv.Status.AllocatedStorageGB = max(desiredGB, statefulSetStorageGB(sts))
	kv.Status.ObservedStorageGB = kv.Spec.StorageGB
	kv.Status.StorageCapacityGB = 0
	state := keyValueStorageState{reason: appv1alpha1.ReasonWaitingForPVC, message: "waiting for the Valkey PVC to be created", requeue: kvStorageRequeue}
	setKeyValueStorageCondition(kv, state)
	return state
}

// expandKeyValuePVC raises the PVC's storage request to desiredGB. A non-nil
// returned state means an eligibility gate blocked the grow (already recorded on
// the CR) and the caller should return it; nil means the patch landed.
func (r *KeyValueReconciler) expandKeyValuePVC(ctx context.Context, kv *appv1alpha1.KeyValue, pvc *corev1.PersistentVolumeClaim, desiredGB int32) (*keyValueStorageState, error) {
	block := func(state keyValueStorageState) (*keyValueStorageState, error) {
		setKeyValueStorageCondition(kv, state)
		return &state, nil
	}
	className := ""
	if pvc.Spec.StorageClassName != nil {
		className = *pvc.Spec.StorageClassName
	}
	outcome, err := expandPVCTo(ctx, r.Client, pvc, desiredGB)
	if err != nil {
		return nil, err
	}
	switch outcome {
	case pvcExpanded:
		return nil, nil
	case pvcExpandWaitingForBinding:
		return block(keyValueStorageState{reason: appv1alpha1.ReasonWaitingForPVCBinding, message: "waiting for the Valkey PVC to bind before requesting expansion", requeue: kvStorageRequeue})
	case pvcExpandStorageClassMissing:
		return block(keyValueStorageState{failed: true, reason: appv1alpha1.ReasonStorageClassMissing, message: "Valkey PVC has no StorageClass; online expansion is unavailable", requeue: kvStorageFailureRequeue})
	case pvcExpandStorageClassNotFound:
		return block(keyValueStorageState{failed: true, reason: appv1alpha1.ReasonStorageClassNotFound, message: fmt.Sprintf("StorageClass %q was not found; cannot expand Valkey PVC", className), requeue: kvStorageFailureRequeue})
	case pvcExpandNotExpandable:
		return block(keyValueStorageState{failed: true, reason: appv1alpha1.ReasonStorageClassNotExpandable, message: fmt.Sprintf("StorageClass %q does not allow volume expansion", className), requeue: kvStorageFailureRequeue})
	case pvcExpandQuotaBlocked:
		return block(keyValueStorageState{
			failed:  true,
			reason:  appv1alpha1.ReasonStorageBlockedByQuota,
			message: fmt.Sprintf("Valkey PVC expansion to %d GB is blocked by the namespace storage quota; growth resumes when quota headroom is available", desiredGB),
			requeue: kvStorageFailureRequeue,
		})
	}
	return nil, nil
}

// finalizeKeyValueStorage records the observed allocation and reports whether
// the volume (and its filesystem) has caught up with the request.
func finalizeKeyValueStorage(kv *appv1alpha1.KeyValue, pvc *corev1.PersistentVolumeClaim, desiredGB, requestedGB, capacityGB int32) keyValueStorageState {
	kv.Status.AllocatedStorageGB = max(desiredGB, requestedGB)
	kv.Status.ObservedStorageGB = kv.Spec.StorageGB
	kv.Status.StorageCapacityGB = capacityGB
	state := keyValueStorageState{ready: true, reason: appv1alpha1.ReasonStorageProvisioned, message: fmt.Sprintf("Valkey PVC capacity is %d GB", capacityGB)}
	if capacityGB < desiredGB {
		reason, subject := appv1alpha1.ReasonPVCResizePending, "Valkey PVC expansion"
		if pvcFileSystemResizePending(pvc) {
			reason, subject = appv1alpha1.ReasonFileSystemResizePending, "Valkey filesystem resize"
		}
		state = keyValueStorageState{
			reason:  reason,
			message: fmt.Sprintf("%s is pending: requested %d GB, observed capacity %d GB", subject, desiredGB, capacityGB),
			requeue: kvStorageRequeue,
		}
	}
	setKeyValueStorageCondition(kv, state)
	return state
}

// pvcFileSystemResizePending reports whether the volume itself has grown and
// only the filesystem expansion is outstanding.
func pvcFileSystemResizePending(pvc *corev1.PersistentVolumeClaim) bool {
	for _, condition := range pvc.Status.Conditions {
		if condition.Type == corev1.PersistentVolumeClaimFileSystemResizePending && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// isQuotaExceeded reports whether err is an API-server ResourceQuota rejection —
// a Forbidden carrying "exceeded quota". Used by the KeyValue storage grow path
// (which patches its own PVC) to surface a quota block as a backed-off status
// instead of a hot-looping reconcile error (ADR045 Finding 4, w7/m59).
func isQuotaExceeded(err error) bool {
	return err != nil && apierrors.IsForbidden(err) && strings.Contains(err.Error(), "exceeded quota")
}

func setKeyValueStorageCondition(kv *appv1alpha1.KeyValue, state keyValueStorageState) {
	status := metav1.ConditionFalse
	if state.ready {
		status = metav1.ConditionTrue
	}
	meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: conditionStorageReady, Status: status, Reason: state.reason,
		Message: state.message, ObservedGeneration: kv.Generation,
	})
}

// kvFail records err as the store's failure and returns it. A transient API
// error is only returned, as dbFail does (w3-routine/233): the pass requeues and
// the store keeps the phase it had.
func (r *KeyValueReconciler) kvFail(ctx context.Context, kv *appv1alpha1.KeyValue, reason string, err error) (ctrl.Result, error) {
	if transientAPIError(err) {
		return ctrl.Result{}, err
	}
	kv.Status.Phase = appv1alpha1.KVPhaseFailed
	logDatastoreRefusal(ctx, refusedByKeyValue, kv, kv.Status.Conditions, reason, err)
	setNotReadyCondition(ctx, r.Client, kv, &kv.Status.Conditions, reason, err)
	return ctrl.Result{}, err
}

// SetupWithManager wires the controller. It owns the StatefulSet, Service, and
// Secret; the unstructured Certificate also has an owner reference but needs no
// watch because cert-manager owns its issuance lifecycle.
func (r *KeyValueReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&appv1alpha1.KeyValue{}, builder.WithPredicates(generationDeletionOrFinalizerPredicate{})).
		Owns(&appsv1.StatefulSet{}, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Owns(&appsv1.Deployment{}, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Owns(&batchv1.CronJob{}, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.PersistentVolumeClaim{}, handler.EnqueueRequestsFromMapFunc(keyValuePVCRequests),
			builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(keyValuePodRequests),
			builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Owns(&corev1.Service{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&networkingv1.NetworkPolicy{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		// No Owns(&corev1.Secret{}) watch: it is cache-backed, and the manager's
		// Secret informer covers only BEX_APPS_NAMESPACE, so it could never fire
		// for a KeyValue in a tenant namespace (ADR043 D8). Keeping it would make
		// drift healing work in one namespace and silently not in the others,
		// which is worse than not having it. Nothing is lost that matters: the
		// auth Secret is immutable (the API server rejects data edits outright),
		// the connection Secret is derived and re-converged on every pass, and a
		// Ready KeyValue re-reconciles every childHealthRequeue — so drift heals
		// within ~30s uniformly instead of instantly in one namespace only.
		Named("keyvalue").
		Complete(requeueConflicts(r))
}

func keyValuePVCRequests(_ context.Context, object client.Object) []reconcile.Request {
	name := object.GetLabels()[labelKeyValue]
	if name == "" {
		pvcName := object.GetName()
		if strings.HasPrefix(pvcName, "data-") && strings.HasSuffix(pvcName, "-0") {
			name = strings.TrimSuffix(strings.TrimPrefix(pvcName, "data-"), "-0")
		}
	}
	if name == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: object.GetNamespace(), Name: name}}}
}

func keyValuePodRequests(_ context.Context, object client.Object) []reconcile.Request {
	// A proxy pod's events matter too: the pass that sees a stale one
	// terminating closes its connections (cutStaleKeyValueProxyClients).
	name := cmp.Or(object.GetLabels()[labelKeyValue], object.GetLabels()[labelKeyValueInternalProxy])
	if name == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: object.GetNamespace(), Name: name}}}
}
