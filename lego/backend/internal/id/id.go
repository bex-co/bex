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

// Package id is the one place bex mints and validates typed resource ids
// (docs/ADR020-identifiers.md — the ADR). A bex id is "<prefix>-<20-char xid>", e.g.
// "srv-c185th5c2rvvnhbfiltg": a short greppable type prefix, a hyphen, then an
// xid (k-sortable, unique, not a secret). The separator is a HYPHEN, never an
// underscore — ids must be safe to drop into DNS labels, hostnames, and
// Kubernetes object names, where "_" is illegal; the id_test guard enforces
// this, so the choice can't silently drift to Stripe's "tea_…" form.
//
// This package is a leaf: it imports only xid, so every feature and the store
// can depend on it without pulling in the control plane. Mint through New and
// validate through WellFormed/KindOf — never hand-concatenate a prefix.
package id

import (
	"crypto/sha256"
	"encoding/base32"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rs/xid"
)

// Kind is a typed id namespace: the prefix that leads every id of that kind and
// a short description of what it identifies. Its fields are UNEXPORTED on
// purpose — a caller outside this package cannot fabricate a Kind with an
// arbitrary prefix, so the set of id kinds is closed at COMPILE TIME to the
// package-registered vars below. The only Kinds that exist are the ones this
// package declares; New/KindOf hand them out, callers can't invent new ones.
// Prefixes follow Render's public API so bex ids are drop-in for Render clients.
type Kind struct {
	prefix string
	desc   string
}

// Prefix and Desc read a Kind (e.g. for logs/errors). Read-only: there is no
// setter and no exported field, which is what makes the registry closed.
func (k Kind) Prefix() string { return k.prefix }
func (k Kind) Desc() string   { return k.desc }

// The registered kinds — the SINGLE source of truth. A new id-bearing resource
// adds its Kind here (and nowhere else); the guard test then holds it to the
// format + uniqueness + DNS-safety contract automatically.
var (
	Workspace    = Kind{prefix: "tea", desc: "workspace (tenant/team)"}   // Render: teams are tea-
	Service      = Kind{prefix: "srv", desc: "service (app)"}             // Render: services are srv-
	CronJob      = Kind{prefix: "crn", desc: "cron job service"}          // Render: cron jobs are crn-
	Postgres     = Kind{prefix: "dpg", desc: "managed Postgres database"} // Render: Postgres databases are dpg-
	KeyValue     = Kind{prefix: "red", desc: "managed key-value store"}   // Render: Key Value (Redis-compatible) stores are red-
	Domain       = Kind{prefix: "cdm", desc: "custom domain"}             // Render: custom domains are cdm-
	EnvGroup     = Kind{prefix: "evg", desc: "environment group"}         // Render: env groups are evg-
	Deploy       = Kind{prefix: "dep", desc: "deploy"}                    // Render: deploys are dep-
	Invite       = Kind{prefix: "inv", desc: "workspace member invite"}   // w4/m12 team invites
	Export       = Kind{prefix: "exp", desc: "managed-postgres logical export"}
	Audit        = Kind{prefix: "aud", desc: "audit log event"}                            // w4/m10 audit log
	Owner        = Kind{prefix: "own", desc: "user identity (Render own-)"}                // w6/m7: opaque per-subject user id
	Event        = Kind{prefix: "evt", desc: "service event (derived)"}                    // Render: events are evt-; w3/m7 — minted by Derive, never New
	CronRun      = Kind{prefix: "crr", desc: "cron job run (derived)"}                     // projection of App.status.runs; minted by Derive, never New
	Notification = Kind{prefix: "ntf", desc: "per-member deploy notification preferences"} // w3/m9
	Project      = Kind{prefix: "prj", desc: "project (service grouping)"}                 // w1/m31
	// RegistryCredential is a bex-chosen prefix — Render's own id spelling for
	// this resource isn't confirmed against a live capture (w2/m14).
	RegistryCredential = Kind{prefix: "rgc", desc: "external image registry credential"}
	Blueprint          = Kind{prefix: "blp", desc: "blueprint (render.yaml stack source)"} // w2/m15
	// Environment uses Render's public prefix. EnvironmentStorageID preserves
	// the original env- identity in SQL, CR labels, and secret metadata.
	Environment = Kind{prefix: "evm", desc: "environment (named subset of a project's services)"}
	// Webhook / WebhookDelivery are bex-chosen prefixes (w3/m11 outbound event
	// webhooks) — Render's public docs don't expose its webhook-endpoint id
	// spelling, so these follow the RegistryCredential precedent.
	Webhook            = Kind{prefix: "whk", desc: "outbound webhook endpoint"}
	WebhookDelivery    = Kind{prefix: "whd", desc: "outbound webhook delivery"}
	WebhookReplayLease = Kind{prefix: "wrl", desc: "git webhook replay epoch lease"}
	// GitWebhookDelivery is a verified inbound git-webhook delivery waiting for
	// out-of-band processing (w3/m248). bex-native and internal: it never
	// appears in an API response.
	GitWebhookDelivery = Kind{prefix: "gwd", desc: "queued git webhook delivery"}
	// Job is a one-off job run in a service's container (Render's /services/{id}/jobs).
	// Prefix "job" matches Render's observed id prefix from the live API.
	Job = Kind{prefix: "job", desc: "one-off job"}
	// Shell is an ephemeral shell instance (w6/m1000): Render's CLI dials
	// `<id>.<serviceId>`. bex-chosen, so the gateway tells it from an
	// instance id, whose prefix is the service's.
	Shell      = Kind{prefix: "shl", desc: "ephemeral shell instance"}
	SSHKey     = Kind{prefix: "ssk", desc: "user SSH public key"}
	SSHSession = Kind{prefix: "ssn", desc: "audited SSH session"}
	// BlueprintSync is a recorded sync run (w2/m62 — Git-connected Blueprints).
	// Each manual or auto-triggered sync produces one row in blueprint_syncs.
	BlueprintSync = Kind{prefix: "bsr", desc: "blueprint sync run"}
	// BlueprintAutoSyncIntent is a durable accepted automatic sync (w8/m38):
	// one row per verified git-webhook delivery × Blueprint, claimed by the
	// bounded worker before runSync. bex-native (Render has no public intent id).
	BlueprintAutoSyncIntent = Kind{prefix: "asi", desc: "blueprint auto-sync intent"}
	// AgentSession is bex-native (Render has no coding-agent session resource).
	// "ags" keeps the public id short, typed, and DNS-safe for sandbox metadata.
	AgentSession = Kind{prefix: "ags", desc: "cloud coding-agent session"}
	// Prefix "dsk" is Render's own spelling for a persistent service disk
	// (^dsk-[0-9a-z]{20}$ in its API), so a Render client's id parsing works
	// unchanged against bex. w1/m84, docs/ADR082-persistent-disks.md.
	Disk = Kind{prefix: "dsk", desc: "persistent service disk"}
	// WorkspaceCreationAttempt is an opaque, short-lived handle for the
	// pre-tenant billing flow. It is never a workspace id and never appears in
	// tenant/resource APIs.
	WorkspaceCreationAttempt = Kind{prefix: "wca", desc: "workspace creation attempt"}
	// CLITelemetryEvent is a bex-native row (Render never exposes its own
	// telemetry ids): one ingested `POST /v1/cli-telemetry-events` delivery.
	// w5/m92 — the imported CLI already speaks this endpoint; bex-api is the
	// collection side.
	CLITelemetryEvent = Kind{prefix: "cte", desc: "ingested CLI telemetry event"}
	// SandboxExecution is Render's `exe-` executionId on a sandbox run connect
	// token (w7/m147): one minted handshake for one command in one sandbox.
	SandboxExecution = Kind{prefix: "exe", desc: "sandbox run execution (connect-token handshake)"}
	// GitClaimSelection is an opaque, short-lived handle for one ambiguous GitHub
	// claim's already-proved candidate set (ADR078 §3a). It names a pending choice,
	// never a connection, and is spent the moment one is made.
	GitClaimSelection = Kind{prefix: "gcs", desc: "github claim selection (pending account choice)"}
	// Sandbox is the tenant-facing id of a hosted agent sandbox. Render spells
	// it `sbx-` and its CLI PARSES that prefix client-side (`ea sandboxes copy`
	// rejects anything else), so the substrate's own UUID can never be the
	// public identity (w9/m94).
	Sandbox = Kind{prefix: "sbx", desc: "hosted agent sandbox"}
	// SandboxGroup is Render's `sbg-` sandbox group (w22/m311): the unit a
	// sandbox is created in and a concurrency limit applies to. Render's own id
	// pattern is ^sbg-[0-9a-v]{20}$, which is exactly xid's shape.
	SandboxGroup = Kind{prefix: "sbg", desc: "sandbox group"}
	// SandboxBuild is Render's `sbb-` sandbox build (w2/m358): one import of an
	// OCI image into a sandbox group, which a sandbox create names as buildId.
	// Render's pattern is ^sbb-[0-9a-v]{20}$, xid's shape.
	SandboxBuild = Kind{prefix: "sbb", desc: "sandbox build (imported sandbox image)"}
	// SandboxSnapshot is Render's `snp-` sandbox snapshot (w32/m285): a running
	// sandbox's filesystem saved in its group, which a sandbox create names as
	// snapshotId. Render's pattern is ^snp-[0-9a-v]{20}$, xid's shape.
	SandboxSnapshot = Kind{prefix: "snp", desc: "sandbox snapshot"}
	// SharedFilesystem is Render's `sfs-` shared filesystem (w6/m888): a
	// workspace's directory that its sandboxes mount by name. Render's example
	// id is sfs-cph1rs3idesc73a2b2mg, xid's shape.
	SharedFilesystem = Kind{prefix: "sfs", desc: "sandbox shared filesystem"}
	// StaticRoute / StaticHeader are static-site rules stored as plain lists on
	// the App spec, so their ids are derived (Derive, never New) — w8/062.
	StaticRoute  = Kind{prefix: "rte", desc: "static site redirect/rewrite rule (derived)"}
	StaticHeader = Kind{prefix: "hdr", desc: "static site custom response header rule (derived)"}
	// AgentModelRequest is bex-native: the gateway model proxy mints one per
	// metered platform-route exchange as the idempotency key of its usage
	// report (w10/m14 t003). Never shown to tenants.
	AgentModelRequest = Kind{prefix: "amr", desc: "metered platform-route model request"}

	// AgentAttachment is a file uploaded into, or shared out of, an agent
	// session (ADR095).
	AgentAttachment = Kind{prefix: "att", desc: "agent session attachment"}
	// ObjectBucket is a bucket of bex object storage (ADR112). Its id, not its
	// name, is the second segment of every object key in Wasabi.
	ObjectBucket = Kind{prefix: "obk", desc: "object storage bucket"}
	// ObjectAccessKey is an S3 access key of bex object storage (ADR112 D3): the
	// id is the access key id a client signs with. Its prefix is the one that
	// carries a digit, so a client that sees the id knows it speaks S3.
	ObjectAccessKey = Kind{prefix: "s3k", desc: "object storage S3 access key"}
	// ObjectMultipartUpload is an unfinished S3 multipart upload (ADR112 D3): the upload
	// id bex hands a client is this id, never Wasabi's own, which stays in the row.
	ObjectMultipartUpload = Kind{prefix: "mpu", desc: "object storage multipart upload"}
	// BuildSource is a Render Build Source (w2/m254, ADR097); Render's contract
	// names no prefix, and bsr is the Blueprint sync run's.
	BuildSource = Kind{prefix: "bds", desc: "build source"}
	// Build is one build of a build source: its carrier's deploy row, Rekind-ed.
	Build = Kind{prefix: "bld", desc: "build source build"}
	// DeployCommandExecution is a deploy's pre-deploy command run: Render's
	// dce- deployCommandExecutionId on pre_deploy_started (read live, w37/m890).
	// bex's run is its deploy's own, so the id is the deploy's, Rekind-ed.
	DeployCommandExecution = Kind{prefix: "dce", desc: "pre-deploy command execution (derived)"}
	// AgentSkill is a workspace skill for cloud agents (ADR099): a SKILL.md
	// document every session of the workspace can use.
	AgentSkill = Kind{prefix: "skl", desc: "workspace agent skill"}
	// AgentAutomation is a workspace agent automation (ADR101): a schedule
	// trigger plus a session template that starts agent sessions.
	AgentAutomation = Kind{prefix: "aut", desc: "workspace agent automation"}
	// AgentQueuedMessage is a message queued for an agent session while its
	// turn runs (ADR047 D12).
	AgentQueuedMessage = Kind{prefix: "aqm", desc: "queued agent-session message"}
	// AgentRepoEnvironmentBuild is a build of a repository environment's setup
	// steps into the image its sessions boot from (ADR111).
	AgentRepoEnvironmentBuild = Kind{prefix: "arb", desc: "agent repository environment build"}
	// AgentRetainedImage is the disk of a stopped agent turn, kept as an image
	// for the session's next turn to continue from (ADR047 D12, w22/m413).
	AgentRetainedImage = Kind{prefix: "ari", desc: "agent session retained image"}
	// Organization is a Render organization (w7/m464, ADR115): the group a
	// Scale or Enterprise workspace's org holds its workspaces and members in.
	// Render documents no org id prefix, so org- is bex's own.
	Organization = Kind{prefix: "org", desc: "organization (Scale/Enterprise workspaces)"}
	// SavedSearch is a project's observability view (w3/m505, ADR032): Render's
	// svs- saved search. A default view's id is Derive(SavedSearch, projectID,
	// type), so the SQL trigger that creates it mints the same id.
	SavedSearch = Kind{prefix: "svs", desc: "project saved search (observability view)"}
	// PostgresUpgradeRun is one major-version upgrade of a managed Postgres
	// (w3/m676): Render's lastUpgradeRun.runId, minted when bex-api accepts
	// the upgrade. Render documents no prefix for it, so pgu- is bex's own.
	PostgresUpgradeRun = Kind{prefix: "pgu", desc: "managed Postgres major-version upgrade run"}
	// EgressAttackWindow is a span a bex operator declared a workspace's
	// services under a DDoS attack, whose outbound bandwidth is not billed
	// (w4/m709, ADR023). Operator-only: no customer surface carries it.
	EgressAttackWindow = Kind{prefix: "eaw", desc: "DDoS attack window (bandwidth not billed)"}
)

// kinds lists every registered Kind; Kinds returns a copy. KindOf, New's
// membership guard, and the guard test enumerate it, so it must include every
// Kind declared above.
var kinds = []Kind{Workspace, Service, CronJob, Postgres, KeyValue, Domain, EnvGroup, Deploy, Invite, Export, Audit, Owner, Event, CronRun, Notification, Project, RegistryCredential, Blueprint, Environment, Webhook, WebhookDelivery, WebhookReplayLease, GitWebhookDelivery, Job, Shell, SSHKey, SSHSession, BlueprintSync, BlueprintAutoSyncIntent, AgentSession, Disk, WorkspaceCreationAttempt, CLITelemetryEvent, SandboxExecution, GitClaimSelection, Sandbox, StaticRoute, StaticHeader, AgentModelRequest, AgentAttachment, ObjectBucket, ObjectAccessKey, ObjectMultipartUpload, BuildSource, Build, DeployCommandExecution, AgentSkill, AgentAutomation, SandboxGroup, SandboxBuild, SandboxSnapshot, SharedFilesystem, AgentQueuedMessage, AgentRepoEnvironmentBuild, AgentRetainedImage, Organization, SavedSearch, PostgresUpgradeRun, EgressAttackWindow}

// Kinds returns the registered id kinds (a copy — callers must not mutate it).
func Kinds() []Kind { return append([]Kind(nil), kinds...) }

// xidLen is the fixed length of an xid's base32-hex string (chars 0-9a-v).
const xidLen = 20

// wellFormed matches the canonical shape: a 2-4 char lowercase prefix, a hyphen,
// then the 20-char xid. Kept in one regex so WellFormed and the guard test agree.
var wellFormed = regexp.MustCompile(`^[a-z][a-z0-9]{1,3}-[0-9a-v]{20}$`)

// New mints a fresh id for a kind: "<prefix>-<xid>". The only mint path — do not
// concatenate a prefix by hand (that bypasses the format the guard test pins).
// It panics on an unregistered Kind (the only one a caller can produce is the
// zero Kind{}, since the fields are unexported) — a programmer error surfaced
// fail-fast rather than as a silently malformed id.
func New(k Kind) string {
	if !slices.Contains(kinds, k) {
		panic("id.New: unregistered kind " + k.prefix + " — use a package-declared Kind (id.Workspace, …)")
	}
	return k.prefix + "-" + xid.New().String()
}

// Derive returns the id of a DERIVED resource: same "<prefix>-<20 chars>" shape
// as New, but a deterministic function of parts rather than a fresh xid. It is
// the mint path for a resource that is a PROJECTION of rows the store already
// holds — service events (internal/events), whose public identity is also
// materialized in an owner-scoped lookup index while their typed data remains
// in deploys, audit_events, and service_event_facts.
//
// Determinism is the whole point: an event's id must be identical on every read
// (a client pages with it, re-fetches it, dedupes on it), so New's fresh xid
// would be exactly wrong. Same parts in, same id out, forever.
//
// parts must uniquely identify the projected event (e.g. the source row id + the
// transition within it) — they are joined with a separator that cannot occur in
// an id, so ("dep-x", "started") and ("dep-xstarted") can never collide. The
// output is 100 bits of SHA-256 in base32hex, which keeps it inside the
// [0-9a-v]{20} alphabet WellFormed pins, so a derived id is indistinguishable in
// shape from a minted one and satisfies Render's ^evt-[0-9a-z]{20}$ pattern.
func Derive(k Kind, parts ...string) string {
	if !slices.Contains(kinds, k) {
		panic("id.Derive: unregistered kind " + k.prefix + " — use a package-declared Kind (id.Event, …)")
	}
	return k.prefix + "-" + deriveComponent(parts...)
}

// Rekind re-labels a well-formed id as kind k, keeping its xid: for a
// resource that is a public view of exactly one row of another kind (a build
// is its carrier's deploy row), so the view's id maps back to the row without
// a lookup table. ok is false when src is not a registered-kind id.
func Rekind(k Kind, src string) (string, bool) {
	if !slices.Contains(kinds, k) {
		panic("id.Rekind: unregistered kind " + k.prefix)
	}
	if _, ok := KindOf(src); !ok {
		return "", false
	}
	return k.prefix + src[len(src)-xidLen-1:], true
}

// DeriveServiceInstance returns "<service-id>-<20-character hash of parts>". A
// service instance is a projection of a Kubernetes Pod rather than an
// independently stored resource, so it extends the parent Service id instead
// of adding another top-level Kind. The opaque suffix keeps Kubernetes names
// and UIDs out of the public wire contract while remaining stable across reads.
//
// It is the long form only: the public id is ServiceInstanceID, the first 5
// characters of the pod name's hash, as Render's instance ids end in a
// 5-character slug (w4/m736). The 20-character name hash (LegacyNameInstanceID)
// and the pre-m87 Pod-UID hash (LegacyServiceInstanceID) stay resolvable through
// MatchServiceInstance. Prefer those helpers over calling this directly.
//
// Legacy hand-applied Apps can still have a name-shaped service id. Preserve
// that parent verbatim for backwards compatibility; store-managed services use
// the canonical srv-<xid> parent and therefore match Render's
// ^srv-[a-z0-9]{20}-[a-z0-9]+$ instance-id shape.
func DeriveServiceInstance(serviceID string, parts ...string) string {
	return serviceID + "-" + deriveComponent(parts...)
}

func deriveComponent(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	// Encode only the 13 bytes the 20 output chars need (13×8 = 104 bits ≥ 20×5 =
	// 100), over a lowercase base32-hex alphabet — so this is one allocation, not
	// three (a 52-char encode of the full digest, a ToLower copy, then the concat).
	return derivedEncoding.EncodeToString(sum[:13])[:xidLen]
}

// derivedEncoding is base32-hex with the lowercase alphabet WellFormed pins
// ([0-9a-v]) — the standard HexEncoding is uppercase, which would need a second
// pass to fix.
var derivedEncoding = base32.NewEncoding("0123456789abcdefghijklmnopqrstuv").WithPadding(base32.NoPadding)

// WellFormed reports whether s has the canonical id shape (prefix-xid). It does
// NOT check that the prefix is a registered kind — use KindOf for that. Cheap
// input validation for API boundaries (a malformed id is a 400, not a lookup).
func WellFormed(s string) bool { return wellFormed.MatchString(s) }

// IsServiceKind reports whether k is one of the two service id kinds:
// Service (srv-, used for web/private/worker/static services and pre-m936 cron
// jobs) or CronJob (crn-, minted for new cron jobs to match Render).
func IsServiceKind(k Kind) bool {
	return k == Service || k == CronJob
}

// IsServiceID reports whether s is a well-formed service id (srv- or crn-).
func IsServiceID(s string) bool {
	kind, ok := KindOf(s)
	return ok && IsServiceKind(kind)
}

// IsBuildSourceID reports whether s is a well-formed build source id (bds-),
// exactly as sent: s is not trimmed, so the permission an operation asks for and
// the lookup it makes read the same id alike.
func IsBuildSourceID(s string) bool {
	kind, ok := KindOf(s)
	return ok && kind == BuildSource
}

// KindOf returns the registered Kind an id belongs to (ok=false if the shape is
// wrong or the prefix isn't a registered kind). Lets an adapter route or reject
// an id by type without string-slicing prefixes itself.
func KindOf(s string) (Kind, bool) {
	if !WellFormed(s) {
		return Kind{}, false
	}
	prefix := s[:len(s)-xidLen-1] // strip "-<xid>"
	return kindForPrefix(prefix)
}

// Is reports whether s is an id of kind k whose xid decodes. That is stricter
// than KindOf: the last of an xid's 20 characters carries a single bit, so
// "tea-d0000000000000000001" has the shape but is no xid. Render's OIDC issuer
// answers exactly the workspace ids this accepts (docs/ADR116-managed-oidc.md
// D1).
func Is(k Kind, s string) bool {
	if k.prefix == "" || len(s) != len(k.prefix)+1+xidLen || s[len(k.prefix)] != '-' || !strings.HasPrefix(s, k.prefix) {
		return false
	}
	if got, ok := KindOf(s); !ok || got != k {
		return false
	}
	_, err := xid.FromString(s[len(s)-xidLen:])
	return err == nil
}

func kindForPrefix(prefix string) (Kind, bool) {
	for _, k := range kinds {
		if k.prefix == prefix {
			return k, true
		}
	}
	return Kind{}, false
}

// MintedAt is when New minted id: the second its xid carries. ok is false for
// a string that is not "<prefix>-<xid>". A Derive'd id parses too, with a
// meaningless time, so a caller must only ever use MintedAt to relax a bound
// it already holds, never to tighten one.
func MintedAt(id string) (t time.Time, ok bool) {
	i := strings.LastIndex(id, "-")
	if i < 0 {
		return time.Time{}, false
	}
	x, err := xid.FromString(id[i+1:])
	if err != nil {
		return time.Time{}, false
	}
	return x.Time(), true
}
