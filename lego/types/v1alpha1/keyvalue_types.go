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

package v1alpha1

import (
	"crypto/sha256"
	"encoding/hex"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AnnotationPreserveKeyValueBackups makes a KeyValue deletion retain its S3
// backup prefix. Namespace cutovers reuse the globally unique resource id, so
// the retiring and replacement CRs share that prefix. Normal tenant deletes
// must omit this annotation and continue to purge retained backups.
const AnnotationPreserveKeyValueBackups = "app.bex.co/preserve-backups-on-delete"

// KeyValueSpec is the desired state of a managed Valkey (Redis-compatible)
// key-value store — the Render-style "add a Key Value" unit. The operator
// projects it to a single-instance Valkey StatefulSet in the same namespace; the
// plan sets resources/storage. See docs/ADR021-keyvalue-management.md.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.internalAuth) || !oldSelf.internalAuth || (has(self.internalAuth) && self.internalAuth)",message="internalAuth cannot be turned off once enabled"
type KeyValueSpec struct {
	// Name is the required mutable, user-facing key-value name. metadata.name is
	// the immutable red-... resource id and the data-plane identity used for
	// every StatefulSet/PVC/Secret/route name.
	// +required
	// Free-form text kept as typed, as on Render (w5/m153, w6/465): blank,
	// padded, of any length and with control characters, so nothing may build
	// an object name, a label or a line of a protocol from it unescaped.
	// metadata.name is the identity.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Plan selects the resource allocation (compute + storage). Plans are
	// single-instance. Names follow Render's Key Value product (free / starter
	// / standard / pro / pro_plus / … — the web-service vocabulary, not
	// Postgres), plus Render's size-only 3g and 50g (w5/m266).
	// +optional
	// +kubebuilder:validation:Enum=free;starter;standard;"3g";pro;pro_plus;pro_max;pro_ultra;"50g"
	// +kubebuilder:default=free
	Plan string `json:"plan,omitempty"`

	// Version is the major Valkey version (e.g. "8"). Empty => operator default.
	// +optional
	// +kubebuilder:validation:Enum="7";"8"
	Version string `json:"version,omitempty"`

	// StorageGB overrides the plan's default volume size (GB). Storage can only
	// grow, never shrink. 0 => plan default. Bounded at tiers.Valkey.MaxStorageGB(plan).
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	StorageGB int32 `json:"storageGB,omitempty"`

	// MaxmemoryPolicy is Valkey's key-eviction policy once the store reaches its
	// memory budget — Render's "Maxmemory Policy". The operator sets `maxmemory`
	// to a fraction of the plan's RAM and applies this policy; empty preserves the
	// prior behavior (no maxmemory limit set). Default: allkeys-lru (Render's
	// cache-oriented default). See docs/ADR021-keyvalue-management.md.
	// +optional
	// +kubebuilder:validation:Enum=noeviction;allkeys-lru;allkeys-lfu;volatile-lru;volatile-lfu;allkeys-random;volatile-random;volatile-ttl
	// +kubebuilder:default=allkeys-lru
	MaxmemoryPolicy string `json:"maxmemoryPolicy,omitempty"`

	// PersistenceMode selects how Valkey persists to the PVC — Render's
	// "Persistence Mode": journal-snapshot (AOF + RDB snapshots, the prior
	// default), snapshot (RDB snapshots only), or off (no persistence). Empty
	// preserves the prior behavior (appendonly yes). Default: journal-snapshot.
	// An in-memory Free store (no volume, w4/m726) runs without persistence
	// whatever this says, and bex-api writes off for it.
	// See docs/ADR021-keyvalue-management.md.
	// +optional
	// +kubebuilder:validation:Enum=journal-snapshot;snapshot;off
	// +kubebuilder:default=journal-snapshot
	PersistenceMode string `json:"persistenceMode,omitempty"`

	// Public, when true and the controller's BEX_KV_DOMAIN is set, exposes the
	// store at "<name>.<BEX_KV_DOMAIN>" through the shared metered SNI proxy (TLS
	// passthrough — Valkey terminates its own TLS for direct-TLS clients). Default:
	// in-cluster only. See docs/ADR021-keyvalue-management.md.
	// +optional
	Public bool `json:"public,omitempty"`

	// Suspended scales the Valkey StatefulSet to zero replicas while preserving
	// its PVC (data survives) — Render's Key Value suspend/resume. The credentials
	// Secret and any external route are kept, so resume restores the same
	// password and endpoint. Default: running.
	// +optional
	Suspended bool `json:"suspended,omitempty"`

	// InternalAuth requires authentication on internal (private-network)
	// connections too — Render's "Enable Internal Authentication" (w5/m268).
	// Off, internal clients connect without a password through the
	// auth-injecting proxy (w8/204); on, the same proxy forwards each client's
	// own AUTH to Valkey, which always requires it, and the internal URL
	// carries the password (w6/m463). Either way the proxy holds the plan's
	// connection limit. Like Render's, it is enable-only.
	// +optional
	InternalAuth bool `json:"internalAuth,omitempty"`

	// IPAllowList restricts the EXTERNAL (public) endpoint to these CIDRs in the
	// shared SNI proxy. Empty => the external endpoint is open to all source IPs.
	// The internal path is never affected.
	// Render's ipAllowList; only meaningful when Public. Each entry carries the
	// CIDR enforcement reads plus an optional description that rides along
	// untouched (see IPAllowEntry; the schema is structural — a malformed
	// entry is rejected at admission).
	// +optional
	IPAllowList []IPAllowEntry `json:"ipAllowList,omitempty"`

	// EnvironmentIPAllowList is the environment-layer inbound-IP rule set
	// (w4/m28) — written only by the environment fan-out, rendered as a
	// SECOND MiddlewareTCP chained with IPAllowList's on the external SNI
	// route, so a source must pass both layers (Render's intersection
	// semantics; pre-m28 the fan-out full-replaced IPAllowList itself,
	// clobbering the resource's own rules). CIDRs only — descriptions live on
	// the environment row. Empty means no environment layer; an explicitly
	// empty environment rule list projects the deny-all placeholder instead.
	// +optional
	EnvironmentIPAllowList []string `json:"environmentIPAllowList,omitempty"`

	// WorkspaceIPAllowList is the workspace-layer inbound-IP rule set
	// (w9/m388) — written only by the workspace fan-out and stamped at create,
	// enforced as a THIRD layer on the external SNI route beside IPAllowList
	// and EnvironmentIPAllowList, so a source must pass every layer. CIDRs
	// only — descriptions live on the workspace's row. Empty means no
	// workspace layer; an explicitly empty workspace rule list projects the
	// deny-all placeholder instead.
	// +optional
	WorkspaceIPAllowList []string `json:"workspaceIPAllowList,omitempty"`
}

// DefaultKeyValueVersion is the major Valkey version used when a KeyValue does
// not pin a version. Keep this alongside the CRD contract so API projections
// and the operator agree on what the running default represents.
const DefaultKeyValueVersion = "8"

// EffectiveVersion returns the requested Valkey major version, or the
// operator's default when the request left it unspecified.
func (s KeyValueSpec) EffectiveVersion() string {
	if s.Version != "" {
		return s.Version
	}
	return DefaultKeyValueVersion
}

// KeyValuePhase mirrors the provisioning lifecycle.
// +kubebuilder:validation:Enum=Pending;Provisioning;Ready;Failed
type KeyValuePhase string

const (
	KVPhasePending      KeyValuePhase = "Pending"
	KVPhaseProvisioning KeyValuePhase = "Provisioning"
	KVPhaseReady        KeyValuePhase = "Ready"
	KVPhaseFailed       KeyValuePhase = "Failed"
)

// ReasonConnectionSecretRebuilding is a Key Value's Ready reason while its
// immutable connection Secret is rebuilt: a refusal of intent, not an outage.
const ReasonConnectionSecretRebuilding = "ConnectionSecretRebuilding"

// Ready-condition reasons the operator sets on a Key Value. A failed one is
// what bex-api publishes as an unavailable Key Value's statusReasonCode, which
// clients translate (w5/m129), so renaming one is an API change. A Key Value
// also uses Database's Provisioned, NetworkPolicyFailed and
// StorageShrinkRejected.
const (
	// The Key Value is converging (phase Provisioning).
	ReasonProvisioning            = "Provisioning"
	ReasonPodUnready              = "PodUnready"
	ReasonPersistenceTransition   = "PersistenceTransition"
	ReasonWaitingForPVC           = "WaitingForPVC"
	ReasonWaitingForPVCBinding    = "WaitingForPVCBinding"
	ReasonPVCResizePending        = "PVCResizePending"
	ReasonFileSystemResizePending = "FileSystemResizePending"

	// The storage gate's ready reason, on the StorageReady condition only.
	ReasonStorageProvisioned = "StorageProvisioned"

	// The Key Value failed (phase Failed); bex-api reports it unavailable.
	ReasonStatefulSetReadFailed       = "StatefulSetReadFailed"
	ReasonStatefulSetFailed           = "StatefulSetFailed"
	ReasonPVCReadFailed               = "PVCReadFailed"
	ReasonPVCResizeFailed             = "PVCResizeFailed"
	ReasonSecretFailed                = "SecretFailed"
	ReasonCredentialSecretFailed      = "CredentialSecretFailed"
	ReasonSecretRecreateFailed        = "SecretRecreateFailed"
	ReasonServiceFailed               = "ServiceFailed"
	ReasonBackupNetworkPolicyFailed   = "BackupNetworkPolicyFailed"
	ReasonBackupCronJobFailed         = "BackupCronJobFailed"
	ReasonTLSIssuerMissing            = "TLSIssuerMissing"
	ReasonCertificateFailed           = "CertificateFailed"
	ReasonCertificateCleanupFailed    = "CertificateCleanupFailed"
	ReasonStorageClassMissing         = "StorageClassMissing"
	ReasonStorageClassNotFound        = "StorageClassNotFound"
	ReasonStorageClassNotExpandable   = "StorageClassNotExpandable"
	ReasonStorageBlockedByQuota       = "StorageBlockedByQuota"
	ReasonPersistenceTransitionFailed = "PersistenceTransitionFailed"
	ReasonPersistenceSourceUnknown    = "PersistenceSourceUnknown"
)

// KeyValueFailedReasons is every reason the operator fails a Key Value with
// (phase Failed). bex-api explains each one, and the operator's tests keep the
// controller from failing with a reason missing here.
var KeyValueFailedReasons = []string{
	ReasonStatefulSetReadFailed, ReasonStatefulSetFailed,
	ReasonPVCReadFailed, ReasonPVCResizeFailed,
	ReasonSecretFailed, ReasonCredentialSecretFailed, ReasonSecretRecreateFailed,
	ReasonServiceFailed, ReasonNetworkPolicyFailed,
	ReasonBackupNetworkPolicyFailed, ReasonBackupCronJobFailed,
	ReasonTLSIssuerMissing, ReasonCertificateFailed, ReasonCertificateCleanupFailed,
	ReasonStorageClassMissing, ReasonStorageClassNotFound, ReasonStorageClassNotExpandable,
	ReasonStorageBlockedByQuota, ReasonStorageShrinkRejected,
	ReasonPersistenceTransitionFailed, ReasonPersistenceSourceUnknown,
}

// KeyValuePersistenceOff is spec.persistenceMode's no-persistence value: the
// store lives in memory only, so any restart empties it.
const KeyValuePersistenceOff = "off"

// ReasonStorageInMemory is the StorageReady reason of a store with no volume,
// Render's in-memory Free Key Value (w4/m726). Such a store's
// status.allocatedStorageGB stays 0, which is how bex-api tells it from a
// Free store created before w4/m726, which keeps its volume.
const ReasonStorageInMemory = "StorageInMemory"

// KeyValueStatus is the observed state of a KeyValue.
type KeyValueStatus struct {
	// InternalAuthOptional records that the stable Service routes through the
	// store's auth-injecting internal proxy, so the internal URL carries no
	// credentials. A new store's Service selects the proxy from the pass that
	// creates it, and this is set in that pass (w9/m521). A store whose
	// Service selected Valkey keeps its credentialed URL until the proxy is
	// ready and the Service has switched (w8/204). Valkey and external TLS
	// always require AUTH.
	// +optional
	InternalAuthOptional bool `json:"internalAuthOptional,omitempty"`

	// Username is the Valkey ACL user the store's credentialed connection
	// strings name: the store's own id once every server it runs knows that
	// user, with the tenant's permissions and password (w9/m521). Empty means
	// Valkey's default user, which keeps working either way.
	// +optional
	Username string `json:"username,omitempty"`

	// Phase is the high-level lifecycle state.
	// +optional
	Phase KeyValuePhase `json:"phase,omitempty"`

	// AllocatedStorageGB is the grow-only PVC request accepted by the operator.
	// It remains status-only and is not a separate public API surface.
	// +optional
	AllocatedStorageGB int32 `json:"allocatedStorageGB,omitempty"`

	// ObservedStorageGB is the spec.storageGB value last accepted by the
	// grow-only reconciler, distinguishing a new shrink from an unchanged legacy
	// value that was already raised to its plan floor.
	// +optional
	ObservedStorageGB int32 `json:"observedStorageGB,omitempty"`

	// StorageCapacityGB is the capacity most recently observed on the Valkey
	// PVC. While it trails AllocatedStorageGB, Ready remains false and the
	// StorageReady condition explains the in-progress filesystem resize.
	// +optional
	StorageCapacityGB int32 `json:"storageCapacityGB,omitempty"`

	// Host is the in-cluster hostname (the "<name>" ClusterIP Service).
	// +optional
	Host string `json:"host,omitempty"`

	// Port the Valkey instance listens on.
	// +optional
	Port int32 `json:"port,omitempty"`

	// SecretName is the operator-generated Secret holding the connection
	// credentials and the ready-made connection URI (keys: username, password,
	// host, port, uri, and externalUri when public). The operator never copies the
	// password into status.
	// +optional
	SecretName string `json:"secretName,omitempty"`

	// CredentialSecretName is the controller-owned immutable Secret whose
	// password is authoritative for both Valkey and connection-info. SecretName
	// remains the immutable compatibility projection with ready-made URIs.
	// +optional
	CredentialSecretName string `json:"credentialSecretName,omitempty"`

	// CredentialRevision is the one-way revision of the password running in the
	// Ready StatefulSet. It never contains credential material.
	// +optional
	CredentialRevision string `json:"credentialRevision,omitempty"`

	// ExternalHost is the public SNI hostname when Public is set (empty otherwise).
	// The external URL is rediss://<user>:<password>@<ExternalHost>:6379
	// (credentials from CredentialSecretName). DNS for the host must point at
	// the edge.
	// +optional
	ExternalHost string `json:"externalHost,omitempty"`

	// ReservedExternalHost is the SNI hostname kept for this store's external
	// endpoint whether or not it is public, wherever the platform has a Key
	// Value domain (w9/134). Render answers the external connection string
	// for every store, including one whose IP allow list admits nothing, so a
	// private store's connection info names this host. Nothing routes it:
	// the edge routes only a Public store whose ExternalHost equals it, and a
	// private store has no Certificate and no TLS port.
	// +optional
	ReservedExternalHost string `json:"reservedExternalHost,omitempty"`

	// TLSListener is true while the Valkey process runs the TLS listener
	// external access is served on. On a store with TLSRuntimeSwitch it
	// follows external access, switched at runtime. On an older store it is
	// part of the pod template and stays on after external access is turned
	// off, so only that store's first enable restarts it (w4/m233).
	// +optional
	TLSListener bool `json:"tlsListener,omitempty"`

	// TLSRuntimeSwitch is true once the Valkey pod can turn its TLS listener on
	// and off without a restart (w8/m134): the certificate Secret is mounted
	// optional, the server starts the listener only when the certificate is
	// present, and the operator switches tls-port with CONFIG SET. Turning
	// external access on or off then never restarts the store.
	// +optional
	TLSRuntimeSwitch bool `json:"tlsRuntimeSwitch,omitempty"`

	// MaxmemoryPolicy is the eviction policy the running Valkey process was
	// last confirmed to run ("" for the server default, no memory budget). It
	// trails spec.maxmemoryPolicy until the operator applies a change, which
	// it does with CONFIG SET, restarting nothing (w4/m330).
	// +optional
	MaxmemoryPolicy string `json:"maxmemoryPolicy,omitempty"`

	// ObservedGeneration is the .metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions represent the current state (Ready).
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// ConnectionUsername is the ACL user kv's credentialed connection strings
// name: its id once status.username says every server it runs knows that
// user (w9/m521), as Render's strings name red-…; Valkey's default user
// before then. The operator's compatibility Secret and bex-api's connection
// info share it.
func (kv *KeyValue) ConnectionUsername() string {
	if kv.Status.Username == kv.Name {
		return kv.Name
	}
	return "default"
}

// InternalURLCredentialFree reports whether kv's internal URL carries no
// credentials: its stable Service routes through the auth-injecting proxy
// (status.internalAuthOptional) and internal authentication is off.
func (kv *KeyValue) InternalURLCredentialFree() bool {
	return kv.Status.InternalAuthOptional && !kv.Spec.InternalAuth
}

// KeyValueCredentialRevision returns the stable, non-secret revision shared by
// the operator rollout gate and the backend connection-info gate.
func KeyValueCredentialRevision(password []byte) string {
	sum := sha256.Sum256(password)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Plan",type=string,JSONPath=`.spec.plan`
// +kubebuilder:printcolumn:name="Host",type=string,JSONPath=`.status.host`,priority=1

// KeyValue is a managed Valkey (Redis-compatible) key-value store.
type KeyValue struct {
	metav1.TypeMeta `json:",inline"`
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec KeyValueSpec `json:"spec"`
	// +optional
	Status KeyValueStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// KeyValueList contains a list of KeyValue.
type KeyValueList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []KeyValue `json:"items"`
}

func init() {
	SchemeBuilder.Register(&KeyValue{}, &KeyValueList{})
}
