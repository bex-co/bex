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

// Package keyvalue is the managed key-value (Valkey / Redis-compatible) feature
// over the KeyValue CR, mirroring Render's /v1/key-value API. One Service the
// REST + GraphQL + MCP adapters share; the connection-info verb is the one place
// the connection strings (which embed the password) are surfaced — to an
// authenticated caller — read from the operator-generated Secret at request time.
//
// It is the datastore sibling of internal/postgres: a managed key-value store
// carries a stable, immutable red- resource id (metadata.name) and a separate
// required mutable display name (spec.name), the same identity split Postgres
// shipped in w9/m3.
package keyvalue

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/datacenters"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Service exposes managed key-value stores as Render's "key-value" shape.
type Service struct {
	*core.Base
	Protection core.EnvironmentProtectionStore
	Owners     resourcemeta.OwnerResolver
	Metadata   resourcemeta.Config
	// Environments is the shared create-time assignment resolver used by all
	// three resource kinds.
	Environments core.EnvironmentResolver
	// EnvironmentWorkspace resolves an environment id to its workspace under
	// can_view, so the list's environmentId filter without ownerId searches the
	// environment's own workspace (w4/500). nil keeps the default-workspace list.
	EnvironmentWorkspace func(ctx context.Context, environmentID string) (string, error)
	// KeyValueLogs is the production query seam for typed red- resources. The
	// compatibility adapters (REST/GraphQL/MCP) call QueryKeyValueLogs, which
	// delegates here; the logs feature wires it via api/server.go. nil with no
	// PodLogs source => ErrLogsUnavailable.
	KeyValueLogs KeyValueLogQuerySource
	// Retirements records a deleted store for usage metering, which lists only
	// live CRs (w4/m173). nil records nothing.
	Retirements store.UsageRetirementRecorder
	// PodLogs backs the direct-pod fallback when KeyValueLogs is nil (no durable
	// store). nil with no KeyValueLogs source => ErrLogsUnavailable.
	PodLogs core.PodLogSource
	// LogStreamOverrides removes a deleted Key Value's log stream override
	// (w22/081). nil removes none.
	LogStreamOverrides core.LogStreamOverrideRemover
}

// KeyValueView is the Render-shaped "key-value" object. maxmemoryPolicy /
// persistenceMode (Render's eviction + persistence settings) are now backed by
// KeyValue CR fields (w5/011); the object stays a safe superset a Render client
// can read (docs/ADR018/other-datastores-storage.md, Key Value row).
type KeyValueView struct {
	ID        string `json:"id"` // the immutable red- id (metadata.name); stable across rename
	Name      string `json:"name"`
	Plan      string `json:"plan"`
	Version   string `json:"version,omitempty"`
	Status    string `json:"status"`    // Render keyValueStatus enum
	Suspended string `json:"suspended"` // Render string enum (like services/postgres)
	// Suspenders is who suspended it (core.KeyValueSuspenders), so the
	// dashboard draws no Resume while billing holds it (w1/305). GraphQL only.
	Suspenders []string `json:"-"`
	// StatusReason says why an unavailable Key Value is unavailable (bex extra,
	// w5/m129): a fixed sentence per operator failure, never raw error text.
	// Omitted for every other status.
	StatusReason string `json:"statusReason,omitempty"`
	// StatusReasonCode is the Ready-condition reason behind StatusReason (one
	// of lego/types' Reason* constants, or one a client may not know yet), so
	// a client can show the reason in its own language. Omitted with
	// StatusReason, and when no failed Ready condition names one.
	StatusReasonCode string `json:"statusReasonCode,omitempty"`
	CreatedAt        string `json:"createdAt,omitempty"`
	UpdatedAt        string `json:"updatedAt,omitempty"`

	// MaxmemoryPolicy / PersistenceMode mirror Render's Key Value settings, read
	// from the CR spec (empty until set — the operator applies its default then).
	MaxmemoryPolicy string `json:"maxmemoryPolicy,omitempty"`
	PersistenceMode string `json:"persistenceMode,omitempty"`

	// IPAllowList is the external endpoint's effective rules, [] when external
	// access is off (core.EffectiveAllowList, w4/m315).
	// Required in Render's keyValue schema — always serialized, as [] when empty.
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList"`

	// bex-native extras (Render clients ignore unknown keys).
	ExternalHost string `json:"externalHost,omitempty"`
	// ExternalURLHost is the host the External Key Value URL names, whether
	// or not external access is on (keyValueExternalHost), so the dashboard
	// can offer a pasted External URL's internal form without a secret view
	// (w1/m699). GraphQL only.
	ExternalURLHost string `json:"-"`
	// InternalAuth is true once internal connections require the password
	// (Render's "Enable Internal Authentication", w5/m268).
	InternalAuth bool `json:"internalAuth"`
	// InternalAuthOptional is the operator's cutover bit behind it: the stable
	// Service routes through the auth-injecting proxy, so the internal URL
	// carries no credentials while InternalAuth is off
	// (KeyValue.InternalURLCredentialFree, w1/m699). GraphQL only.
	InternalAuthOptional bool `json:"-"`
	Public               bool `json:"public"`
	// ExternalCertificate is publiclyTrusted once the external TLS endpoint
	// accepts connections, pending or failed before (core.ExternalCertificate*,
	// w4/m357). A store's external endpoint opens only with its publicly
	// trusted certificate, so until then a public store is not reachable from
	// outside. Omitted for a private store. ExternalCertificateReason says why
	// it failed.
	ExternalCertificate       string `json:"externalCertificate,omitempty"`
	ExternalCertificateReason string `json:"externalCertificateReason,omitempty"`
	// ExternalAccessRestarts is true while turning external access on would
	// restart the store (externalAccessRestarts).
	ExternalAccessRestarts bool `json:"externalAccessRestarts,omitempty"`
	// InMemory is true for Render's in-memory Free Key Value (w4/m726): no
	// disk, so a restart, or an upgrade to a paid plan, deletes its data. A
	// Free store created before w4/m726 keeps its volume and reads false.
	InMemory bool `json:"inMemory,omitempty"`

	// OwnerID is Render's workspace-scoping field (w6/m4/t002), read from the
	// KeyValue CR's core.LabelTenant label — mirroring apps.AppView.OwnerID and
	// postgres.PostgresView.OwnerID. Populated for any KeyValue created via
	// CreateKeyValue with the store on; a hand-applied CR without the label
	// still reads as unowned.
	OwnerID string `json:"ownerId,omitempty"`

	// ProjectID is the owning Project's id (w1/m31 extension), read from the
	// KeyValue CR's core.LabelProject label. Empty means unassigned. Set via
	// SetProjectID; the projects feature is the only writer.
	ProjectID string `json:"projectId,omitempty"`

	// EnvironmentID is the owning Environment's id (w6/m20 extension), read
	// from the KeyValue CR's core.LabelEnvironment label. Empty means
	// unassigned. Set via SetEnvironmentID; the environments feature is the
	// only writer.
	EnvironmentID string `json:"environmentId,omitempty"`

	// BlueprintID names the Git-connected Blueprint that manages this key value,
	// or is absent when nothing does (w4/m125). Projected from the CR label,
	// the claim table's mirror — see apps.AppView.BlueprintID for why that
	// makes it affordable on lists as well as single reads.
	BlueprintID string `json:"blueprintId,omitempty"`

	// Region / DashboardURL mirror the Render fields on services; populated by
	// the Service.view wrapper (not kvView) so they flow through GraphQL/MCP.
	Region       string `json:"region,omitempty"`
	DashboardURL string `json:"dashboardUrl,omitempty"`
	// DataCenter is where the store runs, served on GraphQL only
	// (resourcemeta.ResourceDataCenter, ADR128).
	DataCenter datacenters.DataCenter `json:"-"`
}

// KeyValueConnectionInfo mirrors Render's keyValueConnectionInfo schema, in
// Render's shapes from the first read (w9/m521): the internal string
// (redis://<id>:6379, credential-free exactly while the Service routes through
// the auth-injecting proxy and internal authentication is off, and otherwise
// naming the user and password), the external TLS string, which a private
// store answers too (w9/134),
// and a ready-to-run CLI command over it. Every credentialed string names the
// store's id as its user once the operator records that Valkey knows it, and
// the default user until then.
type KeyValueConnectionInfo struct {
	InternalConnectionString string `json:"internalConnectionString"`
	ExternalConnectionString string `json:"externalConnectionString"`
	CLICommand               string `json:"cliCommand"`
	// ExternalCertificate / ExternalCertificateReason repeat the read's state
	// (bex extension, w4/m357): while it is pending or failed, a public
	// store's external string and CLI command do not connect yet.
	ExternalCertificate       string `json:"externalCertificate,omitempty"`
	ExternalCertificateReason string `json:"externalCertificateReason,omitempty"`
}

// CreateKeyValueRequest is the POST /v1/key-value body (bex subset of Render's).
type CreateKeyValueRequest struct {
	// OwnerID is the workspace to create IN — Render's `ownerId` (w6/m14). Empty
	// means the caller's default workspace; a workspace the caller is not a
	// member of is core.ErrForbidden, never a create in the wrong one. Bound to
	// the context by the verb, before its authorization check.
	OwnerID       string `json:"ownerId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Name          string `json:"name"`
	// No version field: a new instance always runs Valkey 8
	// (appv1alpha1.DefaultKeyValueVersion), as on Render, whose create input has
	// none (w4/743), so a REST body naming one is refused as an unknown field.
	Plan string `json:"plan,omitempty"`
	// Region is accepted from Render clients. A Render region is recorded with
	// the data center it maps to (resourcemeta.StampRegion) and read back, as
	// on Render; an omitted one is recorded as frankfurt (ADR128, w10/m1020);
	// any other value is refused (resourcemeta.CheckRequestedRegion, w8/152,
	// w9/105, w8/415).
	Region    string `json:"region,omitempty"`
	StorageGB int32  `json:"storageGB,omitempty"`
	Public    bool   `json:"public,omitempty"`
	// IPAllowList optionally seeds the external-endpoint allowlist at create —
	// Render's {cidrBlock, description} entries.
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList,omitempty"`
	// MaxmemoryPolicy / PersistenceMode are Render's eviction + persistence
	// settings. Empty => the CRD default (allkeys-lru / journal-snapshot).
	MaxmemoryPolicy string `json:"maxmemoryPolicy,omitempty"`
	PersistenceMode string `json:"persistenceMode,omitempty"`
	// DryRun, when true, resolves and returns the spec preview without any k8s
	// write — zero side effects (w2/m29). Validation still runs.
	DryRun bool `json:"dryRun,omitempty"`
	// invalid is a blank environmentId from GraphQL or MCP, refused once the
	// caller is authorized (core.BlankEnvironment).
	invalid error
	// regionSent: the call named a region, so a blank one is refused rather
	// than read as none (resourcemeta.CheckSentRegion).
	regionSent bool
	// maxmemoryPolicySent and persistenceModeSent: the call named the
	// setting, so a blank one is refused rather than read as the default, as
	// Render's create refuses it (w6/423).
	maxmemoryPolicySent, persistenceModeSent bool
	// planSent is GraphQL's: the call named a plan, so a blank one is
	// refused rather than read as the default, as REST and MCP refuse it
	// (w7/m1092).
	planSent bool
}

// validMaxmemoryPolicies / validPersistenceModes are the KeyValue CRD's enum
// markers (types/v1alpha1/keyvalue_types.go) in Render's spelling, the one a
// caller sends and a read answers. The CRD would reject a bad value at
// admission, but validating here first turns it into a clean 400 that names the
// offending value and lists these, never the CRD's hyphenated form, which
// Render's API does not accept (w32/051).
var validMaxmemoryPolicies = []string{
	"noeviction", "allkeys_lru", "allkeys_lfu", "volatile_lru",
	"volatile_lfu", "allkeys_random", "volatile_random", "volatile_ttl",
}

// defaultMaxmemoryPolicy mirrors KeyValueSpec.MaxmemoryPolicy's
// +kubebuilder:default=allkeys-lru (Render's cache-oriented default).
const defaultMaxmemoryPolicy = "allkeys-lru"

var validPersistenceModes = []string{"journal_snapshot", "snapshot", "off"}

// Render's wire format for these two enums is underscore-separated
// (maxmemoryPolicy: "allkeys_lru"; persistenceMode: "journal_snapshot" —
// verified against the render-oss/cli generated client's MaxmemoryPolicy/
// PersistenceMode constants), while the KeyValue CRD's markers (and the
// Valkey CLI flags the operator ultimately passes) are hyphenated. renderToCRD
// normalizes an incoming Render-shaped value before validation/storage;
// crdToRender converts a stored value back for a Render client to read. Both
// are no-ops on values that already use the other separator, so accepting a
// bare hyphenated value (bex's pre-w9 behavior) keeps working too.
func renderToCRD(s string) string { return strings.ReplaceAll(s, "_", "-") }
func crdToRender(s string) string { return strings.ReplaceAll(s, "-", "_") }

// maxmemoryPolicyKnown reports whether a maxmemoryPolicy, in either spelling,
// is a valid policy — the one check shared by CreateKeyValue and
// KeyValuePatch.validate so create and update can never accept different values.
func maxmemoryPolicyKnown(value string) bool {
	return slices.Contains(validMaxmemoryPolicies, crdToRender(value))
}

// persistenceModeKnown is maxmemoryPolicyKnown's sibling for persistenceMode
// (w6/m127, which made persistence updatable post-create): the one check shared
// by CreateKeyValue and KeyValuePatch.validate, so persistence — like eviction
// policy — can never accept different values at create and update.
func persistenceModeKnown(value string) bool {
	return slices.Contains(validPersistenceModes, crdToRender(value))
}

// UnknownMaxmemoryPolicyError / UnknownPersistenceModeError are the 400 for a
// value neither spelling names, listing Render's spellings (w32/051). Create and
// update answer them on every surface, and REST's schema gate, which refuses
// the value before the handler, answers the same. Like UnknownPlanError they
// never repeat the value, which may be a secret pasted into the wrong field
// (w22/m1214).
func UnknownMaxmemoryPolicyError() error {
	return unknownSettingError("maxmemoryPolicy", validMaxmemoryPolicies)
}

func UnknownPersistenceModeError() error {
	return unknownSettingError("persistenceMode", validPersistenceModes)
}

// UnknownPlanError is the 400 for a plan no Key Value tier names, listing the
// selectable tiers and then Render's size ids for them, which the pinned CLI's
// --plan help offers (w32/124). Create and update answer it on every surface,
// and REST's schema gate, which refuses a plan outside Render's enum before the
// handler, answers the same (w32/121).
func UnknownPlanError() error {
	plans := tiers.Valkey.SelectableIDs()
	for _, size := range renderSizePlans {
		if !tiers.Valkey.Paused(tiers.Valkey.CanonicalID(size)) {
			plans = append(plans, size)
		}
	}
	return fmt.Errorf("%w: plan must be one of %s", core.ErrBadRequest, strings.Join(plans, "|"))
}

func unknownSettingError(field string, valid []string) error {
	return fmt.Errorf("%w: %s must be one of %s", core.ErrBadRequest, field, strings.Join(valid, "|"))
}

// renderRefusal is CreateKeyValue's refusal of a field Render's REST create
// judges itself: bex's sentence, which GraphQL answers, beside Render's REST
// create's for the same value, which create_key_value relays as Render's MCP
// server does (relayedRefusal): a name left out or empty (w6/426), and a
// maxmemoryPolicy or persistenceMode neither spelling names (w6/423).
type renderRefusal struct{ bex, render error }

func (e *renderRefusal) Error() string { return e.bex.Error() }
func (e *renderRefusal) Unwrap() error { return e.bex }

// kvStatus maps bex's KeyValue phase onto a Render-shaped keyValueStatus
// string. A restart of a store that has served (CredentialRevision is written
// only when the operator declares it Ready) reads `config_restart`, never
// `creating` (w4/m137).
func kvStatus(kv *appv1alpha1.KeyValue) string {
	if restartFreePending(kv) {
		return core.DatastoreAvailable
	}
	switch kv.Status.Phase {
	case appv1alpha1.KVPhaseReady:
		return core.DatastoreReadyStatus(kv.Status.Conditions, kv.Generation)
	case appv1alpha1.KVPhaseFailed:
		return "unavailable"
	default:
		return core.DatastoreNotReadyStatus(kv.Status.CredentialRevision != "")
	}
}

// ServedStatus is the status every read of kv answers: kvStatus under what
// outranks it. A Blueprint apply answers it too, so a caller can compare its
// answer with get_key_value's (w34-routine/608).
func ServedStatus(kv *appv1alpha1.KeyValue) string {
	if !kv.DeletionTimestamp.IsZero() {
		return "deleting"
	}
	// Suspension outranks readiness so status matches Render's databaseStatus
	// enum (which Key Value reuses): the pinned CLI projects Status but drops
	// the separate Suspended field (w5/061).
	if kv.Spec.Suspended {
		return "suspended"
	}
	return kvStatus(kv)
}

// annotationRestartFreeGeneration names the generation a restart-free write
// (a rename, an eviction-policy change, or an external-access change with the
// TLS listener already running) lands at, so the status does not read
// config_restart while the operator catches up to a change that restarts
// nothing (w4/m233, w4/m330). It aliases the canonical key in core, shared
// with the postgres service.
const annotationRestartFreeGeneration = core.AnnotationRestartFreeGeneration

// restartFreePending reports a Ready store whose only unobserved generations
// are ones bex-api wrote as restart-free. The operator keeps a serving store
// Ready while it rewrites the connection Secret for an access flip, so that
// pass reads available too.
func restartFreePending(kv *appv1alpha1.KeyValue) bool {
	return kv.Status.Phase == appv1alpha1.KVPhaseReady && core.RestartFreePending(kv, kv.Status.Conditions)
}

// MarkRestartFree records, on the write itself, whether the generation it
// lands at restarts nothing: only the name, the allow-list, the environment's
// and the workspace's allow-list layers (the SNI proxy's, w4/451, w9/m388),
// the eviction policy (applied at runtime, w4/m330) or external access
// change, and turning access on does not add the listener. A write that
// leaves the spec alone bumps no generation, so it marks nothing.
func MarkRestartFree(before, after *appv1alpha1.KeyValue) {
	if apiequality.Semantic.DeepEqual(after.Spec, before.Spec) {
		return
	}
	spec, prior := after.Spec, before.Spec
	spec.Name, prior.Name = "", ""
	spec.IPAllowList, prior.IPAllowList = nil, nil
	spec.EnvironmentIPAllowList, prior.EnvironmentIPAllowList = nil, nil
	spec.WorkspaceIPAllowList, prior.WorkspaceIPAllowList = nil, nil
	spec.MaxmemoryPolicy, prior.MaxmemoryPolicy = "", ""
	spec.Public, prior.Public = false, false
	if !apiequality.Semantic.DeepEqual(spec, prior) || (after.Spec.Public && externalAccessRestarts(before)) {
		delete(after.Annotations, annotationRestartFreeGeneration)
		return
	}
	core.MarkRestartFree(after)
}

func kvView(kv *appv1alpha1.KeyValue) KeyValueView {
	created := ""
	if at := core.CreatedAt(kv); !at.IsZero() {
		created = at.UTC().Format(time.RFC3339)
	}
	status := ServedStatus(kv)
	var reason, reasonCode string
	if status == "unavailable" {
		reason, reasonCode = core.DatastoreStatusReason(kv.Status.Conditions, "Key Value", unavailableReasons)
	}
	certificate, certificateReason := externalCertificateState(kv)
	// ipAllowList is required in Render's schema, and reads as the store's
	// effective external access (core.EffectiveAllowList, w4/m315).
	return KeyValueView{
		InternalAuth:              kv.Spec.InternalAuth,
		InternalAuthOptional:      kv.Status.InternalAuthOptional,
		ID:                        kv.Name,
		Name:                      kv.Spec.Name,
		Plan:                      kv.Spec.Plan,
		Version:                   kv.Spec.EffectiveVersion(),
		Status:                    status,
		StatusReason:              reason,
		StatusReasonCode:          reasonCode,
		Suspended:                 core.SuspendedEnum(kv.Spec.Suspended),
		Suspenders:                core.KeyValueSuspenders(kv),
		CreatedAt:                 created,
		UpdatedAt:                 resourcemeta.UpdatedAt(kv),
		IPAllowList:               core.EffectiveAllowList(kv.Spec.Public, kv.Spec.IPAllowList),
		MaxmemoryPolicy:           crdToRender(kv.Spec.MaxmemoryPolicy),
		PersistenceMode:           viewPersistenceMode(kv),
		ExternalHost:              publicExternalHost(kv),
		ExternalURLHost:           keyValueExternalHost(kv),
		Public:                    kv.Spec.Public,
		ExternalCertificate:       certificate,
		ExternalCertificateReason: certificateReason,
		ExternalAccessRestarts:    externalAccessRestarts(kv),
		InMemory:                  inMemory(kv),
		OwnerID:                   kv.Labels[core.LabelTenant],
		ProjectID:                 kv.Labels[core.LabelProject],
		EnvironmentID:             id.EnvironmentPublicID(kv.Labels[core.LabelEnvironment]),
		BlueprintID:               id.BlueprintPublicID(kv.Labels[core.LabelBlueprint]),
	}
}

// viewPersistenceMode is the mode kv's server runs: off for an in-memory Free
// store, whose server persists nothing whatever a hand-written spec says
// (w4/m726), the spec's own otherwise.
func viewPersistenceMode(kv *appv1alpha1.KeyValue) string {
	if inMemory(kv) {
		return appv1alpha1.KeyValuePersistenceOff
	}
	return crdToRender(kv.Spec.PersistenceMode)
}

// view wraps kvView and stamps the store's region and dashboard URL, matching
// the apps.Service.view pattern so GraphQL and MCP return the enriched shape.
func (s *Service) view(kv *appv1alpha1.KeyValue) KeyValueView {
	v := kvView(kv)
	v.Region = resourcemeta.ResourceRegion(kv)
	v.DataCenter = resourcemeta.ResourceDataCenter(kv)
	v.DashboardURL = s.Metadata.DashboardURL(resourcemeta.KeyValueDashboardRoute, v.ID)
	return v
}

// fetchKeyValue resolves a KeyValue by name through the shared core.Base seam
// (w6/m17's core.Base.AuthorizeKeyValue: authorize + fetch in one call, against
// the KeyValue's OWN workspace — the same rule apps.AuthorizeApp applies) — kept
// as a thin wrapper so this package's many call sites don't all need to spell
// core.Base.AuthorizeKeyValue.
func (s *Service) fetchKeyValue(ctx context.Context, relation, name string) (*appv1alpha1.KeyValue, error) {
	return s.AuthorizeKeyValue(ctx, relation, name)
}

// The audit verbs of the conditional placement clears, named rather than
// derived: core.RetryPlacementClear runs the authorizing fetch from a closure,
// whose name ("keyvalue.ClearProjectID.func1") a derived verb would record.
// They are spelled as the methods' own, which core.callerVerb derives for every
// other verb (w21/093).
const (
	AuditVerbClearProjectID     = "keyvalue.ClearProjectID"
	AuditVerbClearEnvironmentID = "keyvalue.ClearEnvironmentID"
	AuditVerbUngroup            = core.AuditVerbKeyValueUngroup
)

// fetchKeyValueAs is fetchKeyValue with the audit verb named by the caller, for
// a fetch that runs inside a closure.
func (s *Service) fetchKeyValueAs(ctx context.Context, verb, relation, name string) (*appv1alpha1.KeyValue, error) {
	return s.AuthorizeKeyValueAs(ctx, verb, relation, name)
}

// fetchLiveKeyValue is the by-id gate of every tenant verb: authorize +
// fetch, then treat a DeletionTimestamp as not-found so get/connection-info/
// sibling reads agree with List and with Render's GET 404 (w8/m35 /
// core.NotFoundIfDeleting). Writes use it too, a plan or settings change
// (fetchToChange, w5/m116), suspend, resume, internal auth and a repeated
// delete (w8/366), as a service's verbs do through AuthorizeApp. Only the
// project and environment placement fan-outs keep fetchKeyValue, so a
// departing store's labels can still be cleared.
func (s *Service) fetchLiveKeyValue(ctx context.Context, relation, name string) (*appv1alpha1.KeyValue, error) {
	kv, err := s.fetchKeyValue(ctx, relation, name)
	if err != nil {
		return nil, err
	}
	if err := core.NotFoundIfDeleting(kv); err != nil {
		return nil, err
	}
	return kv, nil
}

// loadSecret resolves a KeyValue and its operator-generated credentials Secret
// (username/password/host/port/uri, and externalUri when public) — the path the
// connection-info verb reads. Returns core.ErrNotFound when the KeyValue or its
// Secret isn't provisioned yet.
func (s *Service) loadSecret(ctx context.Context, relation, name string) (*appv1alpha1.KeyValue, *corev1.Secret, error) {
	kv, err := s.fetchLiveKeyValue(ctx, relation, name)
	if err != nil {
		return nil, nil, err
	}
	if err := s.awaitFirstReconcile(ctx, kv); err != nil {
		return nil, nil, err
	}
	secretName := kv.Status.CredentialSecretName
	if secretName == "" {
		secretName = kv.Status.SecretName
	}
	if secretName == "" {
		secretName = kv.Name // the operator names the Secret after the KeyValue
	}
	var sec corev1.Secret
	// The credential Secret is written by the reconciler beside its KeyValue, so
	// it lives in the CR's own namespace (ADR043 D8).
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: secretName}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil, core.ErrNotFound // not provisioned yet
		}
		return nil, nil, err
	}
	return kv, &sec, nil
}

// firstReconcileWait bounds how long a connection-info read of a store the
// operator has not reconciled yet waits for that first pass, which writes the
// credential Secret and records the host within tens of milliseconds of the
// create. Render's Terraform provider reads connection info straight after the
// create (w9/108). A variable so tests can shorten it.
var firstReconcileWait = 5 * time.Second

const firstReconcilePoll = 50 * time.Millisecond

// awaitFirstReconcile re-reads kv until the operator has written its status
// (every pass records a phase) or firstReconcileWait passes. A store still
// unreconciled then is answered as it is.
func (s *Service) awaitFirstReconcile(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	if kv.Status.Phase != "" {
		return nil
	}
	err := wait.PollUntilContextTimeout(ctx, firstReconcilePoll, firstReconcileWait, false, func(ctx context.Context) (bool, error) {
		if err := s.Client.Get(ctx, client.ObjectKeyFromObject(kv), kv); err != nil {
			return false, err
		}
		return kv.Status.Phase != "", nil
	})
	switch {
	case apierrors.IsNotFound(err):
		return core.ErrNotFound
	case err != nil && (!wait.Interrupted(err) || ctx.Err() != nil):
		return err
	}
	return core.NotFoundIfDeleting(kv)
}

// ListKeyValues returns every managed key-value store in the namespace,
// optionally narrowed to a single owning workspace — Render's `ownerId`
// list-filter contract (w6/m4/t002), mirroring postgres.Service.ListPostgres.
// ownerID == "" resolves to the caller's default workspace when the
// control-plane workspace resolver is enabled. A non-empty ownerID names the workspace to
// list (core.WithWorkspace), authorized+membership-checked by the same
// resolveWorkspace mechanism every other verb uses (w6/m17 — previously an
// OpenFGA-only check with no IsMember) and then filters by core.LabelTenant;
// never silently returns unscoped data for a scoped request.
func (s *Service) ListKeyValues(ctx context.Context, ownerID string) ([]KeyValueView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	tenantID := ownerID
	if tenantID == "" && s.Workspace != nil {
		var ok bool
		tenantID, ok = s.Tenant(ctx)
		if !ok {
			return []KeyValueView{}, nil
		}
	}
	// Label-scoped and cluster-wide, mirroring postgres.ListPostgres — see
	// core.DatastoreListOptions for why the namespace can no longer carry the
	// tenant boundary here.
	opts := s.DatastoreListOptions(tenantID)
	var list appv1alpha1.KeyValueList
	if err := s.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	// The cluster-wide label list returns BOTH copies of a mid-cutover key-value
	// store (the live `<ws>` one and its stale shared-namespace twin); collapse
	// them so the id appears once, from the live copy.
	items := core.DedupKeyValueTwins(list.Items)
	out := make([]KeyValueView, 0, len(items))
	for i := range items {
		// Match apps.List / w3/m81: a deleting KeyValue is absent from the list
		// the moment its deletion is accepted. By-id reads use the same
		// NotFoundIfDeleting gate (w8/m35); quota still accounts for it under
		// workspaceLimits.terminating (w6/m129).
		if !items[i].DeletionTimestamp.IsZero() {
			continue
		}
		out = append(out, s.view(&items[i]))
	}
	// Id order is this list's contract on every surface: REST pages in it
	// (StablePage), so the unpaged GraphQL and MCP lists must answer in it
	// too. The cluster-wide label list orders by namespace then name, which
	// disagrees with id order whenever a workspace's stores span the shared
	// namespace and its own (mid-cutover) — sorting here, in the one verb
	// every surface shares, keeps all of them in agreement (w2/121).
	return core.SortedByCursor(out, func(kv KeyValueView) string { return kv.ID }), nil
}

// ensureKeyValueNameAvailable enforces Render's workspace-scoped display-name
// uniqueness without coupling identity to that name (mirrors postgres's
// ensureDatabaseNameAvailable). excludeID is the stable metadata.name of an
// object being renamed. Unlabelled dev objects form their own scope when
// the control-plane tenant resolver is disabled. A store whose deletion was
// accepted holds no name, as it is absent from every list and read (w22/079):
// Terraform's destroy-then-create under one name succeeds at once, as on
// Render, and nothing resolves a store by name past the live ones.
func (s *Service) ensureKeyValueNameAvailable(ctx context.Context, tenantID, name, excludeID string) error {
	var list appv1alpha1.KeyValueList
	if err := s.Client.List(ctx, &list, s.DatastoreListOptions(tenantID)...); err != nil {
		return fmt.Errorf("checking key-value name: %w", err)
	}
	for i := range list.Items {
		kv := &list.Items[i]
		if kv.Name == excludeID || kv.Labels[core.LabelTenant] != tenantID || !kv.DeletionTimestamp.IsZero() {
			continue
		}
		if kv.Spec.Name == name {
			return core.NewConflictError("CONFLICT",
				fmt.Sprintf("a key-value store named %q already exists in this workspace", name), nil)
		}
	}
	return nil
}

// GetKeyValue returns one managed key-value store, or core.ErrNotFound.
func (s *Service) GetKeyValue(ctx context.Context, name string) (KeyValueView, error) {
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanView, name)
	if err != nil {
		return KeyValueView{}, err
	}
	return s.view(kv), nil
}

// CountCap is the plan's cap on Key Value stores per workspace, which
// the workspace ResourceQuota enforces at admission.
var CountCap = core.CountCap{Key: store.KeyValuesQuotaCountKey, Noun: "key-value store"}

// freeKeyValueHolderFor returns the workspace's free Key Value holding the
// one-free slot (w4/m241), mid-deletion included (w6/m129). The rule lives in
// core so the Postgres copy cannot drift from this one.
func freeKeyValueHolderFor(ctx context.Context, b *core.Base, tenantID, excludeID string) (string, bool, error) {
	slots, err := freeKeyValueSlots(ctx, b, tenantID)
	if err != nil {
		return "", false, err
	}
	name, terminating := core.FreeSlotHolder(slots, excludeID)
	return name, terminating, nil
}

// freeKeyValueSlots lists the workspace's stores projected onto the
// one-free-slot rule (list order kept: the holder is the first free match).
func freeKeyValueSlots(ctx context.Context, b *core.Base, tenantID string) ([]core.FreeSlotInstance, error) {
	var list appv1alpha1.KeyValueList
	if err := b.Client.List(ctx, &list, b.DatastoreListOptions(tenantID)...); err != nil {
		return nil, fmt.Errorf("checking free Key Value limit: %w", err)
	}
	return FreeSlots(list.Items, tenantID), nil
}

// FreeSlots projects listed stores onto the one-free-slot rule, skipping
// other tenants' instances. A Blueprint judges its whole sync on this view of
// the workspace snapshot it already listed, deleting stores included.
func FreeSlots(items []appv1alpha1.KeyValue, tenantID string) []core.FreeSlotInstance {
	return core.CollectFreeSlots(items, func(kv appv1alpha1.KeyValue) (core.FreeSlotInstance, bool) {
		if kv.Labels[core.LabelTenant] != tenantID {
			return core.FreeSlotInstance{}, false
		}
		name := kv.Spec.Name
		if name == "" {
			name = kv.Name
		}
		return core.FreeSlotInstance{
			Name:        kv.Name,
			DisplayName: name,
			Plan:        kv.Spec.Plan,
			CreatedAt:   core.CreatedAt(&kv),
			Terminating: !kv.DeletionTimestamp.IsZero(),
		}, true
	})
}

// CheckFreeLimit refuses a free Key Value create/plan when the workspace's
// free slot is taken (w4/m241) — the shared admission every writer runs.
func CheckFreeLimit(ctx context.Context, b *core.Base, tenantID, excludeID, plan string) error {
	if plan != core.FreePlanID {
		return nil
	}
	slots, err := freeKeyValueSlots(ctx, b, tenantID)
	if err != nil {
		return err
	}
	return core.RefuseSecondFree(slots, excludeID, "Key Value store")
}

func (s *Service) refuseSecondFreeKeyValue(ctx context.Context, tenantID, excludeID string) error {
	slots, err := freeKeyValueSlots(ctx, s.Base, tenantID)
	if err != nil {
		return err
	}
	return core.RefuseSecondFree(slots, excludeID, "Key Value store")
}

// rollbackSecondFreeKeyValueFor is the fallback for two free creates that both
// passed the pre-check, which only a resolver without the tenant lock allows:
// after the CR lands, a store that another free one was created at or before
// deletes itself (core.ResolveFreeSlotRace).
func rollbackSecondFreeKeyValueFor(ctx context.Context, b *core.Base, tenantID string, mine *appv1alpha1.KeyValue) error {
	var list appv1alpha1.KeyValueList
	if err := b.Client.List(ctx, &list, b.DatastoreListOptions(tenantID)...); err != nil {
		return nil
	}
	slots := FreeSlots(list.Items, tenantID)
	keeper, mineKeeps := core.ResolveFreeSlotRace(slots, mine.Name)
	if mineKeeps {
		return nil
	}
	_ = b.Client.Delete(ctx, mine)
	return core.FreeInstanceLimitError("Key Value store", keeper.DisplayName, keeper.Terminating)
}

// CreateExposure resolves a Key Value create's external access consistently
// across REST, GraphQL and MCP (w9/m798 / w31/013): Render Key Value is
// private until an inbound IP rule enables external access, so an omitted
// public flag enables external access if and only if the caller supplied a
// non-empty IP allowlist. An explicit public value always wins.
func CreateExposure(public *bool, allowList []core.IPAllowListEntry) bool {
	if public != nil {
		return *public
	}
	return len(allowList) > 0
}

// CreateKeyValue provisions a managed key-value store (a KeyValue CR the operator
// projects to a single-instance Valkey StatefulSet + Service + Secret).
// authorizeCreateKeyValue is CreateKeyValue's authorize head, which REST's
// create runs before it judges a field (judgeRESTCreate).
func (s *Service) authorizeCreateKeyValue(ctx context.Context, req CreateKeyValueRequest) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	// Defer the allowed-write row to after the CR actually lands, exactly as
	// CreatePostgres does. Auditing at authorize time recorded a successful
	// "CreateKeyValue" for every create that then failed validation, the plan
	// billing gate, the namespace quota cap, or the API-server write — an audit
	// log claiming a store exists that never did (w6/031). Denials still record
	// either way.
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbKeyValueCreated)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return ctx, err
	}
	needed := []core.KeyAction{core.KeyKeyValueManage}
	if strings.TrimSpace(req.EnvironmentID) != "" {
		needed = append(needed, core.KeyProjectsMove)
	}
	return ctx, s.RequireMissingKeyGrants(ctx, needed...)
}

func (s *Service) CreateKeyValue(ctx context.Context, req CreateKeyValueRequest) (KeyValueView, error) {
	ctx, err := s.authorizeCreateKeyValue(ctx, req)
	if err != nil {
		return KeyValueView{}, err
	}
	if req.invalid != nil {
		return KeyValueView{}, req.invalid
	}
	// Render's create judges the name, the plan, the allow list,
	// maxmemoryPolicy, persistenceMode and then the region (read live
	// 2026-12-25 and 2026-12-26, w6/400, w6/m1169 and, through its MCP
	// create_key_value, w6/426).
	if req.Name == "" {
		return KeyValueView{}, &renderRefusal{core.NameRequiredError(), resourcemeta.DatastoreNameRequired()}
	}
	req.Plan = tiers.Valkey.CanonicalID(req.Plan)
	if req.Plan == "" && !req.planSent {
		// An omitted plan is the catalog default (free): spell it out before
		// every gate below, so the one-free pre-check, the tenant lock, the
		// in-create holder check and the stored spec all see the free plan
		// the operator, billing and the CRD default already resolve it to.
		// Without this a plan-less create slipped past the one-free rule
		// while running (and reading back) as free.
		req.Plan = tiers.Valkey.Default().ID
	}
	if _, ok := tiers.Valkey.ByID(req.Plan); !ok {
		return KeyValueView{}, UnknownPlanError()
	}
	if err := ErrPausedPlan(req.Plan, ""); err != nil {
		return KeyValueView{}, err
	}
	if err := core.ValidateAllowList(req.IPAllowList); err != nil {
		return KeyValueView{}, err
	}
	maxmemoryPolicy := renderToCRD(req.MaxmemoryPolicy)
	if (req.MaxmemoryPolicy != "" || req.maxmemoryPolicySent) && !maxmemoryPolicyKnown(req.MaxmemoryPolicy) {
		return KeyValueView{}, &renderRefusal{UnknownMaxmemoryPolicyError(), resourcemeta.KeyValueMaxmemoryPolicyError(req.MaxmemoryPolicy)}
	}
	if maxmemoryPolicy == "" {
		// Mirror KeyValueSpec.MaxmemoryPolicy's +kubebuilder:default=allkeys-lru
		// so dryRun previews (which discard the API-server-defaulted probe) and
		// stored specs match real cluster creates without synthesizing defaults
		// in kvView for legacy pre-default CRs (w34-routine/037).
		maxmemoryPolicy = defaultMaxmemoryPolicy
	}
	persistenceMode := renderToCRD(req.PersistenceMode)
	if (req.PersistenceMode != "" || req.persistenceModeSent) && !persistenceModeKnown(req.PersistenceMode) {
		return KeyValueView{}, &renderRefusal{UnknownPersistenceModeError(), resourcemeta.KeyValuePersistenceModeError(req.PersistenceMode)}
	}
	if err := resourcemeta.CheckSentRegion(req.Region, req.regionSent); err != nil {
		return KeyValueView{}, err
	}
	if err := CheckStorage(req.Plan, req.StorageGB); err != nil {
		return KeyValueView{}, err
	}
	tenantID, tenantOK := s.Tenant(ctx)
	if err := s.ensureKeyValueNameAvailable(ctx, tenantID, req.Name, ""); err != nil {
		return KeyValueView{}, err
	}
	environment, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, req.EnvironmentID, tenantID)
	if err != nil {
		return KeyValueView{}, err
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: id.New(id.KeyValue), Namespace: s.TenantNamespace(tenantID)},
		Spec: appv1alpha1.KeyValueSpec{
			Name:            req.Name,
			Plan:            req.Plan,
			StorageGB:       req.StorageGB,
			Public:          req.Public,
			IPAllowList:     core.AllowListToSpec(req.IPAllowList),
			MaxmemoryPolicy: maxmemoryPolicy,
			PersistenceMode: persistenceMode,
		},
	}
	// A new Free store is Render's in-memory one: persistence off (w4/m726).
	if err := SettleFreeSpec(nil, &kv.Spec, false); err != nil {
		return KeyValueView{}, err
	}
	// Mirror KeyValueSpec.PersistenceMode's +kubebuilder:default=journal-snapshot
	// for paid creates that omit persistenceMode, after SettleFreeSpec has already
	// settled Free stores to "off" (and refused durable modes on Free). This keeps
	// dryRun previews and stored specs aligned with real cluster creates while
	// leaving kvView untouched for legacy pre-default CRs (w34-routine/037).
	if kv.Spec.PersistenceMode == "" {
		kv.Spec.PersistenceMode = persistenceDurableDefault
	}
	// Stamp both the tenant label (ownerId scoping — kvView/ListKeyValues read
	// this) and the workspace label (same-workspace NetworkPolicy selectors,
	// docs/ADR022-tenant-isolation.md — this is also what lets a tenant's own App
	// reach its own KeyValue instance), mirroring postgres.CreatePostgres.
	// Skip when the store is off (no resolver).
	if tenantOK {
		kv.Labels = core.TenantLabels(tenantID)
	}
	// Newborn members inherit the environment's inbound-IP layer (w4/m28).
	kv.Spec.EnvironmentIPAllowList = core.ApplyGrouping(kv, environment)
	// Last of the arguments: Render's create passes a name of spaces, a padded
	// one, one over 100 characters and one with a control character, up to the
	// environment at least (read live 2026-12-26 and 2026-12-27, w6/439).
	if err := core.CheckDatastoreName(req.Name); err != nil {
		return KeyValueView{}, err
	}
	// The billing gate is read-only, so it runs before the dry-run return: a
	// preview refuses (402) exactly what the real create would (w8/045).
	if err := s.RequirePlanBilling(ctx, tenantID, req.Plan); err != nil {
		return KeyValueView{}, err
	}
	if req.Plan == core.FreePlanID {
		if err := s.refuseSecondFreeKeyValue(ctx, tenantID, ""); err != nil {
			return KeyValueView{}, err
		}
	}
	// Every newborn inherits its workspace's inbound-IP layer (w9/m388).
	if kv.Spec.WorkspaceIPAllowList, err = s.WorkspaceIPLayer(ctx, tenantID); err != nil {
		return KeyValueView{}, err
	}
	resourcemeta.StampRegion(kv, req.Region)
	resourcemeta.Touch(kv, s.Now())
	// Dry-run: the exact object the real create writes, through admission
	// without persisting it (w5/m116), so the plan's count cap and the CRD's
	// rules refuse a preview exactly as they refuse the real create.
	if req.DryRun {
		if err := s.DryRunCreate(ctx, kv); err != nil {
			return KeyValueView{}, CountCap.CreateError(err)
		}
		return s.view(kv), nil
	}
	create := func(ctx context.Context) error {
		if req.Plan == core.FreePlanID {
			if err := s.refuseSecondFreeKeyValue(ctx, tenantID, ""); err != nil {
				return err
			}
		}
		return CreateResource(ctx, s.Base, tenantID, kv)
	}
	if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, req.Plan == core.FreePlanID, create); err != nil {
		return KeyValueView{}, err
	}
	if err := s.SettleNewMember(ctx, s.Environments, kv, kv.Spec.EnvironmentIPAllowList); err != nil {
		return KeyValueView{}, err
	}
	s.RecordKeyValueEffect(ctx, kv, core.KeyValueCreated)
	return s.view(kv), nil
}

// CreateResource writes kv, the create every Key Value takes — interactive or
// from a Blueprint (w5/m126) — ensuring its workspace namespace first, like
// postgres.CreateResource. A free create's caller holds the tenant lock around
// it (core.WithFreeSlotLock); it takes none itself, since the lock is not
// re-entrant.
func CreateResource(ctx context.Context, b *core.Base, tenantID string, kv *appv1alpha1.KeyValue) error {
	if err := b.EnsureWorkspaceNamespace(ctx, tenantID); err != nil {
		return err
	}
	if kv.Spec.Plan == "" {
		kv.Spec.Plan = tiers.Valkey.Default().ID
	}
	if kv.Spec.Plan == core.FreePlanID {
		if name, terminating, err := freeKeyValueHolderFor(ctx, b, tenantID, kv.Name); err != nil {
			return err
		} else if name != "" {
			return core.FreeInstanceLimitError("Key Value store", name, terminating)
		}
	}
	if err := b.Client.Create(ctx, kv); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("%w: generated key-value id collision; retry the request", core.ErrConflict)
		}
		// Plan cap and CRD rules, at admission — see the identical mapping in
		// postgres.CreateResource.
		return CountCap.CreateError(err)
	}
	if kv.Spec.Plan == core.FreePlanID {
		return rollbackSecondFreeKeyValueFor(ctx, b, tenantID, kv)
	}
	return nil
}

// DeleteKeyValue removes a managed key-value store (cascades the StatefulSet,
// PVC, Secret and any external route via owner refs).
func (s *Service) DeleteKeyValue(ctx context.Context, name string) error {
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	if err := s.requireUnprotected(ctx, kv, "delete"); err != nil {
		return err
	}
	// codex round-9 #7: deletion is irreversible — reassert can_create uncached
	// immediately before the CR delete, so a revocation inside PositiveTTL
	// cannot ride a cached positive to destroy the store and its data.
	if err := s.AuthorizeKeyValueFresh(ctx, core.RelCanCreate, kv); err != nil {
		return err
	}
	// Recorded first, and required: once the CR is gone the meters cannot
	// find the hours it still ran (w4/m173). A record for a delete that then
	// fails only re-meters hours the live pass also writes, idempotently.
	if r, ok := store.RetiredDatastoreFor(kv); ok && s.Retirements != nil {
		if err := s.Retirements.RecordRetiredUsageResource(ctx, r); err != nil {
			return core.HideCause(fmt.Errorf("%w: could not retain %s's usage before deleting it; retry", core.ErrUnavailable, kv.Name), err)
		}
	}
	if err := s.Client.Delete(ctx, kv); err != nil {
		return err
	}
	// Its log stream override goes with it, as on Render. A failure is
	// logged, not returned: the delete has happened, and the override list
	// names no resource that is gone.
	if s.LogStreamOverrides != nil {
		if err := s.LogStreamOverrides.RemoveOverrides(ctx, kv.Labels[core.LabelTenant], kv.Name); err != nil {
			log.Printf("keyvalue %s: remove log stream override: %v", kv.Name, err)
		}
	}
	return nil
}

// EnableInternalAuth requires the password on internal (private-network)
// connections too — Render's "Enable Internal Authentication". Like Render's
// it is enable-only: the operator rolls the store's internal proxy to forward
// each client's own AUTH instead of supplying it (w6/m463), so open
// unauthenticated connections drop and the internal URL carries the password
// again, while the plan's connection limit still holds. Linked services read
// the new URL on their next deploy.
func (s *Service) EnableInternalAuth(ctx context.Context, name string) (KeyValueView, error) {
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return KeyValueView{}, err
	}
	if kv.Spec.InternalAuth {
		return s.view(kv), nil
	}
	// Whether internal clients need the password is the store's access
	// control, which a protected environment keeps to Admins as it keeps the
	// IP rules (w4/m594), and enabling it rolls the store's proxy, which dunning
	// enforcement holds (w36/m982). Enabling it again changes nothing, so it
	// stays open above.
	if err := s.requireUnprotected(ctx, kv, core.VerbChangeAccessControl); err != nil {
		return KeyValueView{}, err
	}
	if err := s.RequireBillingMutation(ctx, kv.Labels[core.LabelTenant]); err != nil {
		return KeyValueView{}, err
	}
	// A merge patch of the one field, like setSuspended's: it cannot lose to
	// the operator's status writes or to another setting change (w36/m981).
	return s.patchKeyValueObj(ctx, kv, func(kv *appv1alpha1.KeyValue) { kv.Spec.InternalAuth = true }, false)
}

// Suspend scales a store to zero — Render's KV suspend. What is kept follows the
// persistence mode: a store with it off, every in-memory Free store included,
// loses all its data. Resume brings it back with the same password and endpoint.
func (s *Service) Suspend(ctx context.Context, name string) (KeyValueView, error) {
	return s.setSuspended(ctx, name, true)
}

// Resume restores a suspended store.
func (s *Service) Resume(ctx context.Context, name string) (KeyValueView, error) {
	return s.setSuspended(ctx, name, false)
}

// setSuspended flips spec.suspended and lets the operator converge (scale to /
// from zero). The spec is the single writer of intent — the same discipline the
// App lifecycle verbs follow.
func (s *Service) setSuspended(ctx context.Context, name string, suspended bool) (KeyValueView, error) {
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanOperate, name)
	if err != nil {
		return KeyValueView{}, err
	}
	if suspended {
		if err := s.requireUnprotected(ctx, kv, "suspend"); err != nil {
			return KeyValueView{}, err
		}
	} else if err := s.requireUnprotected(ctx, kv, "resume"); err != nil {
		return KeyValueView{}, err
	}
	// Already in the target state: answer the current view before the
	// billing gate — a no-op changes nothing, and the capability
	// projection (core.LifecyclePreconditions) reads the same
	// state-first order, as EnableInternalAuth's no-op above and the
	// App resume verb (w37/m977) already do.
	if kv.Spec.Suspended == suspended {
		return s.view(kv), nil
	}
	if !suspended {
		if err := s.RequireResumeBilling(ctx, kv.Labels[core.LabelTenant], core.PaidPlan(kv.Spec.Plan)); err != nil {
			return KeyValueView{}, err
		}
	}
	// A merge patch of spec.suspended alone, as postgres' setSuspended sends: a
	// full Update lost to every operator status write in between and answered
	// 500 (w36/m981).
	return s.patchKeyValueObj(ctx, kv, func(kv *appv1alpha1.KeyValue) { kv.Spec.Suspended = suspended }, false)
}

// SetProjectID assigns the project and atomically drops the former
// environment and its inherited rules when the project changes.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the resource has since moved to is refused.
func (s *Service) SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error {
	kv, err := s.fetchKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryPlacement(ctx, kv, func(cur *appv1alpha1.KeyValue) (bool, error) {
		if err := core.PlacementChanged(cur.Labels[core.LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		return applyProjectID(cur, projectID), nil
	})
}

// RepairProjectID stamps core.LabelProject on a KeyValue already in
// expectedEnvironmentID (one of projectID's own environments) without stripping
// LabelEnvironment, LabelNetworkIsolation, or Spec.EnvironmentIPAllowList
// (w31/481). A concurrent move out of expectedEnvironmentID is refused with
// RESOURCE_PLACEMENT_CHANGED.
func (s *Service) RepairProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error {
	kv, err := s.fetchKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	if expectedEnvironmentID == "" || projectID == "" {
		return fmt.Errorf("%w: project and environment are required", core.ErrBadRequest)
	}
	return s.retryPlacement(ctx, kv, func(cur *appv1alpha1.KeyValue) (bool, error) {
		if err := core.PlacementChanged(cur.Labels[core.LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		if cur.Labels[core.LabelProject] == projectID {
			return false, nil
		}
		if cur.Labels == nil {
			cur.Labels = map[string]string{}
		}
		cur.Labels[core.LabelProject] = projectID
		return true, nil
	})
}

// ClearProjectID removes only the placement observed by the caller. A
// reassignment since the caller listed the resource is left intact.
func (s *Service) ClearProjectID(ctx context.Context, name, expectedProjectID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.KeyValue, error) {
			return s.fetchKeyValueAs(ctx, AuditVerbClearProjectID, core.RelCanCreate, name)
		},
		func(kv *appv1alpha1.KeyValue) error {
			if kv.Labels[core.LabelProject] != expectedProjectID {
				return nil
			}
			return s.setProjectID(ctx, kv, "")
		})
}

// applyProjectID moves kv to projectID, dropping its environment and the
// environment's inherited rules, and reports whether anything changed.
func applyProjectID(kv *appv1alpha1.KeyValue, projectID string) bool {
	if kv.Labels[core.LabelProject] == projectID && (projectID != "" || (kv.Labels[core.LabelEnvironment] == "" && len(kv.Spec.EnvironmentIPAllowList) == 0 && !core.HasNetworkIsolation(kv.Labels))) {
		return false
	}
	delete(kv.Labels, core.LabelEnvironment)
	delete(kv.Labels, core.LabelNetworkIsolation)
	kv.Spec.EnvironmentIPAllowList = nil
	if projectID == "" {
		delete(kv.Labels, core.LabelProject)
	} else {
		if kv.Labels == nil {
			kv.Labels = map[string]string{}
		}
		kv.Labels[core.LabelProject] = projectID
	}
	return true
}

// setProjectID is one attempt of a conditional clear (core.RetryPlacementClear
// owns the retry): a concurrent assignment must conflict, never lose its
// environment or rules.
func (s *Service) setProjectID(ctx context.Context, kv *appv1alpha1.KeyValue, projectID string) error {
	before := kv.DeepCopy()
	if !applyProjectID(kv, projectID) {
		return nil
	}
	MarkRestartFree(before, kv)
	resourcemeta.Touch(kv, s.Now())
	return s.Client.Patch(ctx, kv, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

// retryPlacement is patchKeyValueRetrying for the project and environment
// placement writes, which a dry run never reaches.
func (s *Service) retryPlacement(ctx context.Context, kv *appv1alpha1.KeyValue, mutate func(cur *appv1alpha1.KeyValue) (bool, error)) error {
	_, err := s.patchKeyValueRetrying(ctx, kv, false, mutate)
	return err
}

// SetEnvironmentIPAllowList projects (or, with nil, clears) the environment
// inbound-IP layer onto this KeyValue (w4/m28) — the internal/environments
// fan-out's write path, mirroring postgres.Service.SetEnvironmentIPAllowList.
// The store's OWN IPAllowList is never touched.
// A departed member must not inherit rules from a delayed fan-out.
func (s *Service) SetEnvironmentIPAllowList(ctx context.Context, name, expectedEnvironmentID string, cidrs []string) error {
	kv, err := s.fetchKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryPlacement(ctx, kv, func(cur *appv1alpha1.KeyValue) (bool, error) {
		if cur.Labels[core.LabelEnvironment] != expectedEnvironmentID || slices.Equal(cur.Spec.EnvironmentIPAllowList, cidrs) {
			return false, nil
		}
		cur.Spec.EnvironmentIPAllowList = slices.Clone(cidrs)
		return true, nil
	})
}

// SetWorkspaceIPAllowList projects (or, with nil, clears) the workspace
// inbound-IP layer onto every KeyValue in workspaceID (w9/m388), mirroring
// postgres.Service.SetWorkspaceIPAllowList: authorized once for the
// workspace, the store's own IPAllowList and environment layer untouched, a
// store already carrying cidrs not written, and nothing restarted.
func (s *Service) SetWorkspaceIPAllowList(ctx context.Context, workspaceID string, cidrs []string) error {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, workspaceID)
	if err != nil {
		return err
	}
	var list appv1alpha1.KeyValueList
	if err := s.ListByTenant(ctx, &list, workspaceID); err != nil {
		return fmt.Errorf("listing Key Value for the workspace inbound IP rules: %w", err)
	}
	err = core.PatchEach(ctx, s.Client, core.Pointers(list.Items), func(kv *appv1alpha1.KeyValue) bool {
		if !core.StampWorkspaceIPLayer(kv, cidrs) {
			return false
		}
		resourcemeta.Touch(kv, s.Now())
		return true
	})
	if err != nil {
		return fmt.Errorf("applying the workspace inbound IP rules to its Key Value: %w", err)
	}
	return nil
}

// SetEnvironmentIsolation stamps (or, with isolated=false, clears)
// core.LabelNetworkIsolation on this KeyValue (w8/m136): the operator keeps an
// isolated environment's KeyValue store out of the same-namespace allow and admits
// only that environment's members. Like SetEnvironmentIPAllowList, a departed
// member never inherits state from a delayed fan-out.
func (s *Service) SetEnvironmentIsolation(ctx context.Context, name, expectedEnvironmentID string, isolated bool) error {
	kv, err := s.fetchKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	want := core.WithNetworkIsolation(expectedEnvironmentID, isolated)
	return s.retryPlacement(ctx, kv, func(cur *appv1alpha1.KeyValue) (bool, error) {
		if cur.Labels[core.LabelEnvironment] != expectedEnvironmentID || cur.Labels[core.LabelNetworkIsolation] == want {
			return false, nil
		}
		if want == "" {
			delete(cur.Labels, core.LabelNetworkIsolation)
		} else {
			if cur.Labels == nil {
				cur.Labels = map[string]string{}
			}
			cur.Labels[core.LabelNetworkIsolation] = want
		}
		return true, nil
	})
}

// SetEnvironmentID changes the environment without retaining rules inherited
// from its predecessor. The parent project and resource-owned rules stay intact.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the resource has since moved to is refused. No
// environment also passes: the caller's own SetProjectID just dropped it.
func (s *Service) SetEnvironmentID(ctx context.Context, name, expectedEnvironmentID, environmentID string) error {
	kv, err := s.fetchKeyValue(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryPlacement(ctx, kv, func(cur *appv1alpha1.KeyValue) (bool, error) {
		if current := cur.Labels[core.LabelEnvironment]; current != "" {
			if err := core.PlacementChanged(current, expectedEnvironmentID); err != nil {
				return false, err
			}
		}
		return applyEnvironmentID(cur, environmentID), nil
	})
}

// ClearEnvironmentID removes only the environment observed by the caller.
func (s *Service) ClearEnvironmentID(ctx context.Context, name, expectedEnvironmentID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.KeyValue, error) {
			return s.fetchKeyValueAs(ctx, AuditVerbClearEnvironmentID, core.RelCanCreate, name)
		},
		func(kv *appv1alpha1.KeyValue) error {
			if kv.Labels[core.LabelEnvironment] != expectedEnvironmentID {
				return nil
			}
			return s.setEnvironmentID(ctx, kv, "")
		})
}

// Ungroup takes the resource out of the environment the caller observed and
// out of that environment's project, with the environment's inherited rules,
// in one write: Render's remove-from-environment, after which the resource is
// ungrouped, since a Render resource belongs to a project only through one of
// its environments (w4/714). A resource that has moved since is left where it
// is.
func (s *Service) Ungroup(ctx context.Context, name, expectedEnvironmentID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.KeyValue, error) {
			return s.fetchKeyValueAs(ctx, AuditVerbUngroup, core.RelCanCreate, name)
		},
		func(kv *appv1alpha1.KeyValue) error {
			if kv.Labels[core.LabelEnvironment] != expectedEnvironmentID {
				return nil
			}
			return s.setProjectID(ctx, kv, "")
		})
}

// applyEnvironmentID moves kv to environmentID without the rules its former
// environment gave it, and reports whether anything changed.
func applyEnvironmentID(kv *appv1alpha1.KeyValue, environmentID string) bool {
	if kv.Labels[core.LabelEnvironment] == environmentID && (environmentID != "" || (len(kv.Spec.EnvironmentIPAllowList) == 0 && !core.HasNetworkIsolation(kv.Labels))) {
		return false
	}
	if environmentID == "" {
		delete(kv.Labels, core.LabelEnvironment)
	} else {
		if kv.Labels == nil {
			kv.Labels = map[string]string{}
		}
		kv.Labels[core.LabelEnvironment] = environmentID
	}
	delete(kv.Labels, core.LabelNetworkIsolation)
	kv.Spec.EnvironmentIPAllowList = nil
	return true
}

// setEnvironmentID is one attempt of ClearEnvironmentID's conditional clear
// (core.RetryPlacementClear owns the retry).
func (s *Service) setEnvironmentID(ctx context.Context, kv *appv1alpha1.KeyValue, environmentID string) error {
	before := kv.DeepCopy()
	if !applyEnvironmentID(kv, environmentID) {
		return nil
	}
	MarkRestartFree(before, kv)
	resourcemeta.Touch(kv, s.Now())
	return s.Client.Patch(ctx, kv, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

// GetIPAllowList returns the external endpoint's effective rules: [] when
// external access is off, the unrestricted pair for a public store with no
// saved rules (core.EffectiveAllowList, w4/m315). The internal path is never
// gated.
func (s *Service) GetIPAllowList(ctx context.Context, name string) ([]core.IPAllowListEntry, error) {
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	return core.EffectiveAllowList(kv.Spec.Public, kv.Spec.IPAllowList), nil
}

// SetIPAllowList replaces the external-endpoint allowlist — full replace, so
// entries written without descriptions clear any stored ones. Every entry's
// CIDR must be valid (a bad one is a 400 before any write). A nonempty list
// enables external access for its sources; an empty list disables external
// access. Only an older store's first enable restarts it (requireRestartConfirmation).
func (s *Service) SetIPAllowList(ctx context.Context, name string, entries []core.IPAllowListEntry) (KeyValueView, error) {
	// Routed through the shared patch so this dedicated route cannot drift from
	// PATCH /v1/key-value/{id}: before w4/m116 it wrote Spec.IPAllowList itself
	// and so was the one allowlist entry point that never published the store.
	// The unexported helper, not UpdateKeyValue, so a refusal's audit row names
	// this verb (core.callerVerb stops at the first exported method).
	return s.updateKeyValue(ctx, name, KeyValuePatch{IPAllowList: &entries}, false)
}

// refuseIPAllowList answers refusal, a setKeyValueIpAllowList that names
// neither entries nor cidrs, once the caller is authorized to set the list
// and the store is found, as SetIPAllowList authorizes it: a caller with no
// access reads that refusal and its denied audit row (w22/m1212).
func (s *Service) refuseIPAllowList(ctx context.Context, name string, refusal error) error {
	if _, _, err := s.fetchToChange(core.WithAuditVerb(ctx, "keyvalue.SetIPAllowList"), name, false); err != nil {
		return err
	}
	return refusal
}

// SetPlan changes the managed key-value store's instance type (spec.plan).
// Unknown plans are rejected before any write (the caller maps core.ErrBadRequest
// to 400/a GraphQL error, listing the valid plans). A plan change resizes the
// Valkey StatefulSet's pod resources on the next operator reconcile.
func (s *Service) SetPlan(ctx context.Context, name, plan string) (KeyValueView, error) {
	return s.setPlan(ctx, name, plan, false)
}

// SetPlanDryRun is SetPlan stopped before its first write (w5/m116): the same
// checks, ending in a server-side dry-run of the patch, and the view that patch
// would produce. It needs only can_view (fetchToChange).
func (s *Service) SetPlanDryRun(ctx context.Context, name, plan string) (KeyValueView, error) {
	return s.setPlan(ctx, name, plan, true)
}

func (s *Service) setPlan(ctx context.Context, name, plan string, dryRun bool) (KeyValueView, error) {
	ctx, kv, err := s.fetchToChange(ctx, name, dryRun)
	if err != nil {
		return KeyValueView{}, err
	}
	plan = tiers.Valkey.CanonicalID(plan)
	if _, ok := tiers.Valkey.ByID(plan); !ok {
		return KeyValueView{}, UnknownPlanError()
	}
	// Before the paused-plan refusal, whose advice is to choose a smaller plan.
	if err := ErrPlanDowngrade(plan, kv.Spec.Plan); err != nil {
		return KeyValueView{}, err
	}
	if err := ErrPausedPlan(plan, kv.Spec.Plan); err != nil {
		return KeyValueView{}, err
	}
	// An in-memory Free store's upgrade takes the paid default persistence.
	patch, err := KeyValuePatch{Plan: &plan}.settleFree(kv)
	if err != nil {
		return KeyValueView{}, err
	}
	if err := s.RequirePlanBilling(ctx, kv.Labels[core.LabelTenant], plan); err != nil {
		return KeyValueView{}, err
	}
	if plan == core.FreePlanID {
		if err := s.refuseSecondFreeKeyValue(ctx, kv.Labels[core.LabelTenant], kv.Name); err != nil {
			return KeyValueView{}, err
		}
	}
	// A move onto the free plan runs the one-free check again under the tenant
	// lock (core.WithFreeSlotLock), which every free-slot writer holds across
	// its check and write: two plan changes, or a plan change and a free
	// create, cannot both pass the pre-check above and then both write. A dry
	// run writes nothing, so that pre-check is its whole answer.
	claimsFree := !dryRun && plan == core.FreePlanID && kv.Spec.Plan != core.FreePlanID
	from := kv.Spec.Plan
	var view KeyValueView
	err = core.WithFreeSlotLock(ctx, s.Workspace, kv.Labels[core.LabelTenant], claimsFree, func(ctx context.Context) error {
		if claimsFree {
			if err := s.refuseSecondFreeKeyValue(ctx, kv.Labels[core.LabelTenant], kv.Name); err != nil {
				return err
			}
		}
		var err error
		view, err = s.patchKeyValueObj(ctx, kv, patch.apply, dryRun)
		return err
	})
	if err != nil || dryRun {
		return view, err
	}
	// Recorded even when from == plan, matching apps' SetPlan precedent: the
	// verb names the call the caller made and the equal pair shows nothing
	// changed — never the Update* verb of a call they didn't make (w10/m5).
	s.RecordKeyValuePlanChanged(ctx, kv, from, plan)
	return view, nil
}

// fetchToChange fetches name for a verb that changes its settings. The real
// call authorizes can_create, as every datastore setting needs (w9/m619),
// deferring its allowed audit row to the write. Its dry-run authorizes
// can_view, so a viewer can still preview, and shows billing refusals only to
// a caller who holds can_create (core.PreviewOf). A store being deleted is not
// found either way.
func (s *Service) fetchToChange(ctx context.Context, name string, dryRun bool) (context.Context, *appv1alpha1.KeyValue, error) {
	if !dryRun {
		ctx = core.WithDeferredAllowedWriteAudit(ctx)
		kv, err := s.fetchLiveKeyValue(ctx, core.RelCanCreate, name)
		return ctx, kv, err
	}
	kv, err := s.fetchLiveKeyValue(ctx, core.RelCanView, name)
	if err != nil {
		return ctx, nil, err
	}
	return s.PreviewOf(ctx, kv.Labels, core.RelCanCreate), kv, nil
}

// patchKeyValueObj applies mutate to an already-fetched KeyValue and merge-
// patches it — for callers that must validate input BEFORE the write but AFTER
// authorizing and fetching, reusing the object fetchToChange returned rather
// than fetching (and authorizing, and auditing) again. A dry-run sends the
// same patch for admission alone (core.Base.PatchObject) and keeps updatedAt.
func (s *Service) patchKeyValueObj(ctx context.Context, kv *appv1alpha1.KeyValue, mutate func(kv *appv1alpha1.KeyValue), dryRun bool) (KeyValueView, error) {
	patch := client.MergeFrom(kv.DeepCopy())
	mutate(kv)
	if !dryRun {
		resourcemeta.Touch(kv, s.Now())
	}
	if err := s.PatchObject(ctx, kv, patch, dryRun); err != nil {
		return KeyValueView{}, err
	}
	return s.view(kv), nil
}

// KeyValuePatch is the mutable-field set for PATCH /v1/key-value/{id} — Render's
// "only the fields you pass are changed" semantics (nil = leave unchanged,
// mirroring the pointer fields on the CLI's generated KeyValuePATCHInput). name
// is the rename field this milestone (w9/m6) adds; plan keeps the pre-existing
// plan-change path (the GraphQL updateKeyValuePlan mutation; the MCP half
// folded into update_key_value at w1/m74
// verbs still call SetPlan directly). Extend this set as more KeyValue fields
// become updatable, exactly as PostgresPatch grew.
type KeyValuePatch struct {
	Name *string
	Plan *string
	// MaxmemoryPolicy is Render's eviction policy (w7/m45): nil = unchanged.
	// Render-shaped (underscore) or hyphenated values both accepted, like create.
	MaxmemoryPolicy *string
	// PersistenceMode is Render's durability setting — journal_snapshot | snapshot
	// | off (w6/m127): nil = unchanged. Render's KeyValuePATCHInput carries it, so
	// this closes the create-only gap rather than opening a divergence, and it is
	// what lets a store the dashboard once forced onto `off` reach durable
	// persistence without being recreated. Underscore/hyphen forms both accepted,
	// like create; the operator's valkeyArgs re-derives the AOF/RDB flags and rolls
	// the pod on the next sync, exactly as a maxmemoryPolicy change already does.
	PersistenceMode *string
	// IPAllowList controls external access: nil preserves intent, a nonempty
	// list publishes for those sources, and an empty list withdraws the public
	// endpoint (Render's --clear-ip-allow-list). Internal access is unaffected.
	IPAllowList *[]core.IPAllowListEntry
	// IPAllowListCidrs is the plain-CIDR-string form of IPAllowList carried by
	// MCP update_key_value; resolved against IPAllowList inside updateKeyValue
	// after authorization so unauthorized or nonexistent targets get 403/404
	// before conflict validation (matching PostgresPatch).
	IPAllowListCidrs *[]string
	// Public is a Bex override and wins over IPAllowList when both are present.
	// Explicit true with an empty list preserves unrestricted external access;
	// false withdraws the endpoint while retaining any rules. Nil alone leaves
	// existing intent untouched, including legacy public/empty resources.
	Public *bool
}

// validate checks every field present in the patch before any write, for an
// update and its dry-run alike (mirrors PostgresPatch.validate).
func (patch KeyValuePatch) validate() error {
	if patch.Name != nil {
		if err := core.CheckDatastoreName(*patch.Name); err != nil {
			return err
		}
	}
	if patch.Plan != nil {
		if _, ok := tiers.Valkey.ByID(tiers.Valkey.CanonicalID(*patch.Plan)); !ok {
			return UnknownPlanError()
		}
	}
	if patch.MaxmemoryPolicy != nil && !maxmemoryPolicyKnown(*patch.MaxmemoryPolicy) {
		return UnknownMaxmemoryPolicyError()
	}
	if patch.PersistenceMode != nil && !persistenceModeKnown(*patch.PersistenceMode) {
		return UnknownPersistenceModeError()
	}
	if patch.IPAllowList != nil {
		if err := core.ValidateAllowList(*patch.IPAllowList); err != nil {
			return err
		}
	}
	return nil
}

// settleFree fits patch to Render's Free Key Value for kv (SettleFreeSpec,
// w4/m726): a durable mode is refused while kv stays in memory, and kv's move
// to a paid plan carries the persistence it takes there.
func (patch KeyValuePatch) settleFree(kv *appv1alpha1.KeyValue) (KeyValuePatch, error) {
	next := &appv1alpha1.KeyValue{Spec: *kv.Spec.DeepCopy()}
	patch.apply(next)
	if err := SettleFreeSpec(kv, &next.Spec, patch.PersistenceMode != nil); err != nil {
		return patch, err
	}
	if patch.PersistenceMode == nil && next.Spec.PersistenceMode != kv.Spec.PersistenceMode {
		mode := crdToRender(next.Spec.PersistenceMode)
		patch.PersistenceMode = &mode
	}
	return patch, nil
}

func (patch KeyValuePatch) apply(kv *appv1alpha1.KeyValue) {
	if patch.Name != nil {
		kv.Spec.Name = *patch.Name
	}
	if patch.Plan != nil {
		kv.Spec.Plan = tiers.Valkey.CanonicalID(*patch.Plan)
	}
	if patch.MaxmemoryPolicy != nil {
		kv.Spec.MaxmemoryPolicy = renderToCRD(*patch.MaxmemoryPolicy)
	}
	if patch.PersistenceMode != nil {
		kv.Spec.PersistenceMode = renderToCRD(*patch.PersistenceMode)
	}
	if patch.IPAllowList != nil {
		kv.Spec.IPAllowList = core.AllowListToSpec(*patch.IPAllowList)
		kv.Spec.Public = len(*patch.IPAllowList) > 0
	}
	// An explicit public wins over the implicit rule above, in either direction,
	// so a caller can publish without an allowlist or unpublish while keeping one.
	if patch.Public != nil {
		kv.Spec.Public = *patch.Public
	}
}

// DunningHolds reports whether moving a store from spec to next changes a
// setting dunning enforcement holds (w36/m982): the eviction policy, the
// persistence mode unless it turns persistence off, or the rules in effect on
// a store left reachable from outside. Withdrawing external access, turning
// persistence off and a rename shed what the store runs, so they stay open,
// like postgres' pooler turned off. A PATCH meets it, and so does each store
// a Blueprint sync changes (w5/230).
func DunningHolds(spec, next appv1alpha1.KeyValueSpec) bool {
	return next.MaxmemoryPolicy != spec.MaxmemoryPolicy ||
		(next.PersistenceMode != spec.PersistenceMode && next.PersistenceMode != appv1alpha1.KeyValuePersistenceOff) ||
		(next.Public && core.AllowListChanged(spec.Public, spec.IPAllowList, next.Public, next.IPAllowList))
}

// externalAccessRestarts reports whether turning external access on would
// restart the running store: an older store whose pod template has never run
// the TLS listener external access is served on. A store that switches its
// listener at runtime never restarts for it (w8/m134); an older store that has
// run it keeps it, so toggling access restarts nothing; a suspended store has
// no process to restart (w4/m233). Where BEX_KV_DOMAIN is unset no listener is
// ever added, so this over-reports on such clusters.
func externalAccessRestarts(kv *appv1alpha1.KeyValue) bool {
	return !kv.Spec.Public && !kv.Status.TLSListener && !kv.Status.TLSRuntimeSwitch && !kv.Spec.Suspended
}

// requireRestartConfirmation refuses the first enable of external access on a
// running Persistence Off store, whose restart empties it, unless the caller
// sends the phrase the dashboard's persistence change uses for the same loss.
func requireRestartConfirmation(ctx context.Context, kv *appv1alpha1.KeyValue, patch KeyValuePatch) error {
	if kv.Spec.PersistenceMode != appv1alpha1.KeyValuePersistenceOff || !externalAccessRestarts(kv) {
		return nil
	}
	next := kv.DeepCopy()
	patch.apply(next)
	if !next.Spec.Public {
		return nil
	}
	confirm := ProtectedConfirmation("clear", kv.Spec.Name)
	return core.RequireConfirmation(ctx, confirm, "KEY_VALUE_RESTART_CONFIRMATION_REQUIRED",
		fmt.Sprintf("turning on external access for %q restarts it, and with persistence off that deletes every key; retry with confirm=%q", kv.Spec.Name, confirm),
		map[string]any{"name": kv.Spec.Name})
}

// RefuseBlueprintExternalAccessRestart is requireRestartConfirmation for a
// caller with no confirm channel (a Blueprint plan or sync, including the
// unattended auto-sync worker, w4/358): it refuses the first enable of external
// access on a running Persistence Off store, whose restart deletes every key,
// and points at the surfaces that take the confirmation.
func RefuseBlueprintExternalAccessRestart(kv *appv1alpha1.KeyValue, wantPublic bool) error {
	if !wantPublic || kv.Spec.PersistenceMode != appv1alpha1.KeyValuePersistenceOff || !externalAccessRestarts(kv) {
		return nil
	}
	return fmt.Errorf("%w: key value %q: ipAllowList would turn on external access, which restarts this running Persistence Off store and deletes every key; turn it on from the service's Networking settings (or PATCH /v1/key-value/{id} with confirm=%q), then sync again",
		core.ErrBadRequest, kv.Spec.Name, ProtectedConfirmation("clear", kv.Spec.Name))
}

// UpdateKeyValue applies a partial update (Render's PATCH /key-value/{id}
// semantics — only fields set in patch change). SetPlan above stays the
// plan-only entry point GraphQL/MCP use; this is the general handler REST's
// PATCH route needs so `keyvalues update --name` (which sends no plan) stops
// 400ing, and the rename lands on the immutable red- id.
func (s *Service) UpdateKeyValue(ctx context.Context, name string, patch KeyValuePatch) (KeyValueView, error) {
	return s.updateKeyValue(ctx, name, patch, false)
}

// UpdateKeyValueDryRun is UpdateKeyValue stopped before its first write
// (w5/m116): every check, protection included, ending in a server-side dry-run
// of the patch. It needs only can_view (fetchToChange).
func (s *Service) UpdateKeyValueDryRun(ctx context.Context, name string, patch KeyValuePatch) (KeyValueView, error) {
	return s.updateKeyValue(ctx, name, patch, true)
}

func (s *Service) updateKeyValue(ctx context.Context, name string, patch KeyValuePatch, dryRun bool) (KeyValueView, error) {
	ctx, kv, err := s.fetchToChange(ctx, name, dryRun)
	if err != nil {
		return KeyValueView{}, err
	}
	if patch.IPAllowListCidrs != nil {
		allowList, err := core.ResolveAllowListPatch(patch.IPAllowList, patch.IPAllowListCidrs)
		if err != nil {
			return KeyValueView{}, err
		}
		patch.IPAllowList = allowList
		patch.IPAllowListCidrs = nil
	}
	if err := patch.validate(); err != nil {
		return KeyValueView{}, err
	}
	if patch.Plan != nil {
		if err := ErrPlanDowngrade(*patch.Plan, kv.Spec.Plan); err != nil {
			return KeyValueView{}, err
		}
		if err := ErrPausedPlan(tiers.Valkey.CanonicalID(*patch.Plan), kv.Spec.Plan); err != nil {
			return KeyValueView{}, err
		}
	}
	// Protection reaches durability, eviction and identity (w4/m127).
	if verb := protectedKeyValuePatchVerb(patch); verb != "" {
		if err := s.requireUnprotected(ctx, kv, verb); err != nil {
			return KeyValueView{}, err
		}
	}
	// And the inbound IP rules, asked on their own so a patch that also
	// renames cannot carry them past it (w4/m594).
	if core.AllowListPatchChanges(kv.Spec.Public, kv.Spec.IPAllowList, patch.IPAllowList, patch.Public) {
		if err := s.requireUnprotected(ctx, kv, core.VerbChangeAccessControl); err != nil {
			return KeyValueView{}, err
		}
	}
	if err := requireRestartConfirmation(ctx, kv, patch); err != nil {
		return KeyValueView{}, err
	}
	// After the protection check: the mode an upgrade adds raises durability,
	// which a protected environment does not reserve.
	if patch, err = patch.settleFree(kv); err != nil {
		return KeyValueView{}, err
	}
	candidate := kv.DeepCopy()
	patch.apply(candidate)
	// A plan change is paid intent (ADR046) and takes setPlan's gate; the
	// settings dunning enforcement holds meet that gate alone, as postgres'
	// checkUpdateFields holds its billed dimensions (w36/m982). The plan
	// gate fires on the change, judged on the candidate: a PATCH naming
	// the plan already in effect changes nothing and answers the current
	// view under enforcement, like the candidate-diff settings check.
	switch {
	case patch.Plan != nil && candidate.Spec.Plan != kv.Spec.Plan:
		if err := s.RequirePlanBilling(ctx, kv.Labels[core.LabelTenant], tiers.Valkey.CanonicalID(*patch.Plan)); err != nil {
			return KeyValueView{}, err
		}
	case DunningHolds(kv.Spec, candidate.Spec):
		if err := s.RequireBillingMutation(ctx, kv.Labels[core.LabelTenant]); err != nil {
			return KeyValueView{}, err
		}
	}
	if patch.Plan != nil && candidate.Spec.Plan == core.FreePlanID && candidate.Spec.Plan != kv.Spec.Plan {
		if err := s.refuseSecondFreeKeyValue(ctx, kv.Labels[core.LabelTenant], kv.Name); err != nil {
			return KeyValueView{}, err
		}
	}
	if patch.Name != nil {
		if err := s.ensureKeyValueNameAvailable(ctx, kv.Labels[core.LabelTenant], *patch.Name, kv.Name); err != nil {
			return KeyValueView{}, err
		}
	}
	if apiequality.Semantic.DeepEqual(kv.Spec, candidate.Spec) {
		return s.view(kv), nil
	}
	// A move onto the free plan runs the one-free check again under the tenant
	// lock with the write, as setPlan does: the pre-check above stays the dry
	// run's whole answer, and the recheck below closes the race for the write.
	plan := candidate.Spec.Plan
	claimsFree := !dryRun && plan == core.FreePlanID && kv.Spec.Plan != core.FreePlanID
	var before appv1alpha1.KeyValueSpec
	var view KeyValueView
	var changed bool
	err = core.WithFreeSlotLock(ctx, s.Workspace, kv.Labels[core.LabelTenant], claimsFree, func(ctx context.Context) error {
		if claimsFree {
			if err := s.refuseSecondFreeKeyValue(ctx, kv.Labels[core.LabelTenant], kv.Name); err != nil {
				return err
			}
		}
		var err error
		view, changed, err = s.patchKeyValueLocked(ctx, kv, func(kv *appv1alpha1.KeyValue) {
			before = *kv.Spec.DeepCopy()
			patch.apply(kv)
		}, dryRun)
		return err
	})
	if err != nil || dryRun || !changed {
		return view, err
	}
	s.recordUpdateEffects(ctx, kv, before)
	return view, nil
}

// patchKeyValueLocked is patchKeyValueObj against the resourceVersion kv was
// read at (patchKeyValueRetrying). The restart-free mark names the generation
// after that read, so a write that raced in between must not take it: on a
// conflict kv is re-read and mutate runs again. If the re-read already matches
// the desired spec, it returns (view, false, nil) without issuing a no-op patch
// or bumping updatedAt.
func (s *Service) patchKeyValueLocked(ctx context.Context, kv *appv1alpha1.KeyValue, mutate func(kv *appv1alpha1.KeyValue), dryRun bool) (KeyValueView, bool, error) {
	changed, err := s.patchKeyValueRetrying(ctx, kv, dryRun, func(cur *appv1alpha1.KeyValue) (bool, error) {
		before := cur.Spec.DeepCopy()
		mutate(cur)
		return !apiequality.Semantic.DeepEqual(*before, cur.Spec), nil
	})
	if err != nil {
		return KeyValueView{}, false, err
	}
	return s.view(kv), changed, nil
}

// patchKeyValueRetrying applies mutate to kv and merge-patches the result
// under the resourceVersion kv was read at. mutate reports whether kv needs a
// write — false writes nothing and leaves kv as it was read — or refuses with
// an error, and must be safe to run again: a write that loses to a concurrent
// one (another caller's change, the operator's status) re-reads the store and
// runs mutate on the fresh copy, so its rechecks see the write that won. After
// lockedPatchAttempts losses, or when the store was replaced under the same
// name meanwhile, it answers a named 409 conflict, never the raw Kubernetes
// 409 that core.IsPublicError redacts to 500 "internal error" (w36/m981, the
// postgres.retryDatabaseOptimisticPatch mirror).
func (s *Service) patchKeyValueRetrying(ctx context.Context, kv *appv1alpha1.KeyValue, dryRun bool, mutate func(cur *appv1alpha1.KeyValue) (bool, error)) (bool, error) {
	key, uid := client.ObjectKeyFromObject(kv), kv.UID
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		before := kv.DeepCopy()
		changed, err := mutate(kv)
		if err != nil || !changed {
			*kv = *before
			return false, err
		}
		if !dryRun {
			MarkRestartFree(before, kv)
			resourcemeta.Touch(kv, s.Now())
		}
		err = s.PatchObject(ctx, kv, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}), dryRun)
		if err == nil {
			return true, nil
		}
		if !apierrors.IsConflict(err) {
			return false, err
		}
		if attempt == lockedPatchAttempts {
			return false, fmt.Errorf("%w: too many concurrent updates to key value %q; retry", core.ErrConflict, kv.Name)
		}
		// A fresh object, not kv: a field the server no longer has must not
		// survive from this attempt's mutation.
		fresh := &appv1alpha1.KeyValue{}
		if err := s.Client.Get(ctx, key, fresh); err != nil {
			if apierrors.IsNotFound(err) {
				return false, core.ErrNotFound
			}
			return false, err
		}
		if uid != "" && fresh.UID != uid {
			return false, fmt.Errorf("%w: key value %q was replaced during the update; retry", core.ErrConflict, kv.Name)
		}
		*kv = *fresh
	}
}

const lockedPatchAttempts = 3

// recordUpdateEffects records what a successful PATCH actually changed — the
// postgres.recordUpdateEffects mirror. A plan change is Render's plan_changed;
// a persistence-setting change is key_value_config_restart, because the
// operator rebuilds the Valkey server args from it and the StatefulSet rolls
// its single pod to pick it up. A change to the inbound rules in effect is
// Render's UpdateIPAllowListEvent (w8-routine/433). An eviction-policy change
// restarts nothing (the operator applies it with CONFIG SET, w4/m330), so like
// a rename it keeps the generic KeyValueUpdated row. No-op PATCHes
// short-circuit in updateKeyValue before patching or calling this helper.
func (s *Service) recordUpdateEffects(ctx context.Context, kv *appv1alpha1.KeyValue, before appv1alpha1.KeyValueSpec) {
	recorded := false
	if before.Plan != kv.Spec.Plan {
		s.RecordKeyValueEffect(ctx, kv, core.KeyValuePlanChanged)
		recorded = true
	}
	if before.PersistenceMode != kv.Spec.PersistenceMode {
		// Render-shaped (underscore) spellings, matching what every read surface
		// reports for these fields.
		s.RecordKeyValueConfigChanged(ctx, kv, crdToRender(kv.Spec.MaxmemoryPolicy), crdToRender(kv.Spec.PersistenceMode))
		recorded = true
	}
	if core.AllowListChanged(before.Public, before.IPAllowList, kv.Spec.Public, kv.Spec.IPAllowList) {
		s.RecordKeyValueEffect(ctx, kv, core.KeyValueIPAllowListChanged)
		recorded = true
	}
	if !recorded {
		s.RecordKeyValueEffect(ctx, kv, core.KeyValueUpdated)
	}
}

// KeyValueConnectionInfo assembles the internal + external connection strings
// from the operator-generated Secret (the only place the connection strings, and
// so the password, are surfaced — to an authenticated caller).
func (s *Service) KeyValueConnectionInfo(ctx context.Context, name string) (KeyValueConnectionInfo, error) {
	kv, sec, err := s.loadSecret(ctx, core.RelCanViewSensitive, name)
	if err != nil {
		return KeyValueConnectionInfo{}, err
	}
	// codex round-8 #8: the connection URIs embed the password — re-assert
	// can_view_sensitive uncached before assembling them, so a revocation inside
	// PositiveTTL cannot surface one last credential.
	if err := s.AuthorizeKeyValueFresh(ctx, core.RelCanViewSensitive, kv); err != nil {
		return KeyValueConnectionInfo{}, err
	}
	// In a protected environment only an Admin views the password and the
	// connection URLs (render.com/docs/projects; w4/m594).
	if err := s.requireUnprotected(ctx, kv, core.VerbViewCredentials); err != nil {
		return KeyValueConnectionInfo{}, err
	}
	if kv.Spec.Public && publicExternalHost(kv) == "" {
		return KeyValueConnectionInfo{}, fmt.Errorf(
			"%w: Key Value %q has public access enabled, but this installation has no external endpoint for Key Value",
			core.ErrUnavailable, kv.Name)
	}
	port := kv.Status.Port
	if port == 0 {
		port = 6379
	}
	user, internalHost := kv.ConnectionUsername(), kv.Name
	password := string(sec.Data["password"])
	internal := string(sec.Data["uri"])         // legacy connection Secret
	external := string(sec.Data["externalUri"]) // legacy connection Secret (public only)
	if kv.Status.CredentialSecretName == "" {
		// A legacy connection Secret's own URL names its user, password and host.
		if legacy, err := url.Parse(internal); err == nil && legacy.User != nil {
			user, internalHost = legacy.User.Username(), legacy.Hostname()
			password, _ = legacy.User.Password()
		}
	} else {
		// The password is chosen once (w2/m61), so it is served from the
		// first reconcile, as Render answers a store that is still creating
		// (w9/108). Only a revision the pods recorded that differs from it is
		// a split, and that one is refused: the one replacement the operator
		// makes, of an older shape no client can hold (w22/m1092), reads 409
		// until the pods serve it. A restart keeps the recorded revision
		// (w8/305).
		if kv.Status.CredentialRevision != "" &&
			kv.Status.CredentialRevision != appv1alpha1.KeyValueCredentialRevision([]byte(password)) {
			return KeyValueConnectionInfo{}, fmt.Errorf("%w: key value credentials are still converging", core.ErrConflict)
		}
		if errs := validation.IsDNS1123Subdomain(kv.Status.Host); len(errs) != 0 {
			return KeyValueConnectionInfo{}, errors.New("key value internal host is missing or invalid")
		}
		// Render's internal host is the store's id (redis://red-…:6379),
		// which resolves for every service the store admits.
		internal = keyValueURI("redis", user, password, kv.Name, port)
		// The external URL is answered as soon as the operator records its
		// host, while the store is still creating, as Render's is (w9/m521,
		// which replaced w8/237's withholding). externalCertificate says
		// whether its TLS listener accepts connections yet.
		if host := keyValueExternalHost(kv); host != "" {
			external = keyValueURI("rediss", user, password, host, port)
		}
	}
	credentialFree := kv.InternalURLCredentialFree()
	if credentialFree {
		// Status is set only while the stable Service routes through the
		// auth-injecting proxy: from birth for a new store (w9/m521), after
		// the cutover for an older one (w8/204). Publishing this sooner would
		// hand clients an unauthenticated URL to a backend that requires AUTH.
		internal = (&url.URL{Scheme: "redis", Host: net.JoinHostPort(kv.Name, strconv.Itoa(int(port)))}).String()
		internalHost = kv.Name
	}

	// Render's cliCommand connects over the external (TLS) endpoint, which
	// every store has. Only a store with no external host (no BEX_KV_DOMAIN)
	// gets the internal form. Regional endpoints route by username after TLS
	// termination and omit --sni; legacy default-user stores keep per-store SNI.
	cli := keyValueCLI{user: user, password: password, host: internalHost, port: port, credentialFree: credentialFree}
	if external != "" {
		externalHost, isRegional := regionalExternalHost(kv, perStoreExternalHost(kv))
		if errs := validation.IsDNS1123Subdomain(externalHost); len(errs) != 0 {
			// Keep the credential-bearing URI out of this error. A public Secret
			// without matching operator status is an internal contract failure.
			return KeyValueConnectionInfo{}, errors.New("key value external host is missing or invalid")
		}
		cli = keyValueCLI{user: user, password: password, host: externalHost, port: port, tls: true, sni: !isRegional}
	}
	s.RecordSecretsViewed(ctx, core.AuditVerbViewConnectionInfo, kv.Labels[core.LabelTenant], core.KeyValueTarget(kv.Name), kv.Spec.Name)
	certificate, certificateReason := externalCertificateState(kv)
	return KeyValueConnectionInfo{
		InternalConnectionString:  internal,
		ExternalConnectionString:  external,
		CLICommand:                cli.command(),
		ExternalCertificate:       certificate,
		ExternalCertificateReason: certificateReason,
	}, nil
}

// keyValueExternalHost is the host kv's external URL names: Render's regional
// <region>-keyvalue.<domain> host once the store knows its id username
// (w22/m822, ADR021 § 3), or its per-store SNI host for a legacy default-user
// store. Render answers the external string for every store, public or private;
// the edge refuses private stores at AUTH until an allowlist rule opens them.
func keyValueExternalHost(kv *appv1alpha1.KeyValue) string {
	host, _ := regionalExternalHost(kv, perStoreExternalHost(kv))
	return host
}

// publicExternalHost is the host a public kv advertises on its read view:
// Render's regional <region>-keyvalue.<domain> host (or per-store SNI host for
// a legacy default-user store), empty for a private store or when the platform
// has no Key Value domain / certificate issuer (w32/126).
func publicExternalHost(kv *appv1alpha1.KeyValue) string {
	host, _ := regionalExternalHost(kv, publicPerStoreExternalHost(kv))
	return host
}

// perStoreExternalHost is the raw per-store <id>.<domain> host recorded on kv's
// status (routed when public, reserved when private).
func perStoreExternalHost(kv *appv1alpha1.KeyValue) string {
	if kv.Spec.Public {
		return publicPerStoreExternalHost(kv)
	}
	return kv.Status.ReservedExternalHost
}

// publicPerStoreExternalHost is the per-store <id>.<domain> host a public kv
// uses for its own TLS certificate and SNI passthrough route (falling back to
// ReservedExternalHost until the operator's next pass copies it, w32/126).
func publicPerStoreExternalHost(kv *appv1alpha1.KeyValue) string {
	switch {
	case !kv.Spec.Public:
		return ""
	case kv.Status.ExternalHost != "":
		return kv.Status.ExternalHost
	}
	if ready := meta.FindStatusCondition(kv.Status.Conditions, appv1alpha1.ConditionReady); ready != nil &&
		ready.Reason == appv1alpha1.ReasonTLSIssuerMissing {
		return ""
	}
	return kv.Status.ReservedExternalHost
}

// regionalExternalHost projects a store's per-store <id>.<domain> host to
// Render's shared regional <region>-keyvalue.<domain> host whenever the store
// authenticates with its own id username. Legacy default-user stores cannot
// route by username on the shared edge and keep their per-store SNI host.
func regionalExternalHost(kv *appv1alpha1.KeyValue, perStoreHost string) (string, bool) {
	if perStoreHost == "" {
		return "", false
	}
	if kv.ConnectionUsername() != kv.Name {
		return perStoreHost, false
	}
	prefix := strings.ToLower(kv.Name) + "."
	lower := strings.ToLower(strings.TrimSuffix(perStoreHost, "."))
	domain, ok := strings.CutPrefix(lower, prefix)
	if !ok || domain == "" {
		return perStoreHost, false
	}
	return resourcemeta.ResourceRegion(kv) + "-keyvalue." + domain, true
}

// externalCertificateState is kv's externalCertificate and its reason, absent
// for a private store or one with no external host. The open TLS listener is
// the proof of trust: it opens only on the issued certificate.
func externalCertificateState(kv *appv1alpha1.KeyValue) (state, reason string) {
	if publicPerStoreExternalHost(kv) == "" {
		return "", ""
	}
	return core.PublicCertificateState(kv.Status.Conditions, kv.Status.TLSListener)
}

func keyValueURI(scheme, user, password, host string, port int32) string {
	return (&url.URL{
		Scheme: scheme,
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, strconv.Itoa(int(port))),
	}).String()
}

// keyValueCLI is the parts of Render's cliCommand, built from the user, host,
// port and password, never by splicing a URL (w9/m521).
type keyValueCLI struct {
	user, password, host string
	port                 int32
	// tls is the external endpoint. sni adds --sni <host> for legacy
	// per-store SNI passthrough hosts (default-user stores); regional endpoints
	// omit --sni as on Render (w22/m822). credentialFree is an internal URL
	// with no credentials, which needs no AUTH either.
	tls, sni, credentialFree bool
}

// command is Render's shape, " REDISCLI_AUTH=<password> valkey-cli --user
// <user> -h <host> -p <port> --tls":
//
//   - the leading space keeps it out of shell history under
//     HISTCONTROL=ignorespace;
//   - the password travels in the environment, where ps does not show it;
//   - the Render CLI's kv-cli runs it as written: the words before valkey-cli
//     are the process's whole environment, the words after it its arguments.
//
// Regional endpoints (<region>-keyvalue.<domain>) route by AUTH username after
// TLS termination, so no --sni flag is emitted (matching Render). Legacy
// default-user stores set sni=true to keep routing via per-store SNI.
// A store with no external host (no BEX_KV_DOMAIN) gets the internal form,
// which connects as its internal URL does, with no AUTH while that URL is
// credential-free.
func (c keyValueCLI) command() string {
	words := []string{""}
	if !c.credentialFree {
		words = append(words, "REDISCLI_AUTH="+c.password)
	}
	words = append(words, "valkey-cli")
	if !c.credentialFree {
		words = append(words, "--user", c.user)
	}
	words = append(words, "-h", c.host)
	if c.tls && c.sni {
		words = append(words, "--sni", c.host)
	}
	words = append(words, "-p", strconv.Itoa(int(c.port)))
	if c.tls {
		words = append(words, "--tls")
	}
	return strings.Join(words, " ")
}
