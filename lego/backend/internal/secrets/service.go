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

// Package secrets is the tenant env-vars + secret-files feature: a service's
// environment variables and mounted secret files, both stored in OpenBao
// (docs/ADR013-secrets.md) and materialized into per-app Kubernetes Secrets the App
// consumes — env vars via envFrom ("<name>-env"), files via a projected
// /etc/secrets volume ("<name>-files"). The Service gates + guards; the OpenBao KV
// v2 store is the injected core.SecretKV seam (shared with the env-groups
// feature). Reading and writing secret material are the most sensitive verbs on
// the API, gated through the same Checker as everything else. One implementation,
// three surfaces (REST/GraphQL/MCP).
package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvVarView is the Render-shaped env-var wire object ({key, value}, Render's
// serviceEnvVar) the REST adapter uses. The GraphQL surface renders the neutral
// core.EnvVar ({id,key,value}) nested under a Service instead — REST tracks
// Render's public API, GraphQL the dashboard. Revision is an additive bex
// extension: version-aware stores attach the same opaque whole-map token to
// every sensitive REST/MCP read so those adapters can use the same optional CAS
// patch as GraphQL. Legacy stores omit it.
//
// Generate is Render's generateValue (w8/m10): when true and no value is sent,
// the write verb mints a cryptographically random value server-side
// (core.GenerateValue, base64 256-bit) and stores it like any other value; the
// minted value comes back in the write response so the caller can read what was
// generated. A write carries exactly one of a value ("" included) or Generate,
// as Render's update-env-vars-for-service says generateValue "Cannot be
// combined with value" (w33/m803).
type EnvVarView struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	// ValueSet records that a write sent a value, "" included; a JSON null
	// is not one (core.UnmarshalPresence).
	ValueSet bool   `json:"-"`
	Generate bool   `json:"generateValue,omitempty"`
	Revision string `json:"revision,omitempty"`
	// ManagedBy is core.ManagedByBlueprint for a variable the service's
	// render.yaml declares with a value, which the next Blueprint sync writes
	// back. Omitted (and empty) otherwise, so the Render wire shape is
	// unchanged for every service that has no manifest (w4/m120, w4/m741).
	ManagedBy string `json:"managedBy,omitempty"`
}

func (v *EnvVarView) UnmarshalJSON(data []byte) error {
	type wire EnvVarView
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*v = EnvVarView(decoded)
	v.ValueSet = set
	return nil
}

// EnvVarWrite is the mutually exclusive value-or-generate input accepted by a
// single-key env-var write on every adapter (Render's addUpdateEnvVarInput).
type EnvVarWrite struct {
	Value string `json:"value"`
	// ValueSet records that the write sent a value, "" included; a JSON null
	// is not one. A non-empty Value counts as sent without it.
	ValueSet      bool `json:"-"`
	GenerateValue bool `json:"generateValue"`
}

func (w *EnvVarWrite) UnmarshalJSON(data []byte) error {
	type wire EnvVarWrite
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*w = EnvVarWrite(decoded)
	w.ValueSet = set
	return nil
}

// Service reads/writes tenant env vars + secret files over the injected
// core.SecretKV store and materializes them into the App's runtime. Embeds
// *core.Base for the client, clock, and authorization gate.
type Service struct {
	*core.Base
	Store core.SecretKV
	// Rollout records the deploy-history row an env/secret-file write owes the
	// user. Materializing a changed env map rewrites the projection Secret and
	// bumps spec.restartedAt, which is release identity — the operator rebuilds
	// and redeploys, so it is a real deploy and must be visible in the Deploys
	// tab and Events feed (w6/m51). The composition root wires the control-plane
	// store; nil leaves the patch untracked (CR-only mode).
	Rollout *rollout.Tracker
	// RebuildService opens the rebuild a "rebuild" environment save asks for,
	// recorded as a configuration change (deploys.Service.Rebuild, w4/347), and
	// returns that deploy's id and Render JSON (nil when unknown). Nil makes
	// that save mode unavailable while save_only/deploy still work.
	RebuildService func(ctx context.Context, serviceID string) (deployID string, deploy json.RawMessage, err error)
	// DeployJSON returns the Render-shaped JSON for a non-queued deploy opened
	// by SaveModeDeploy (used by Render's MCP update_environment_variables on
	// non-buildable services, w36/m835 t002).
	DeployJSON func(ctx context.Context, serviceID, deployID string) (json.RawMessage, error)
	// BuildBuildSource starts one build of a build source, as its own Trigger
	// build does (deploys.Service.TriggerBuild), for its Environment's "Save
	// and rebuild" (w1/m700), and returns the build's id. Nil makes that save
	// mode unavailable on a build source while Save only still works.
	BuildBuildSource func(ctx context.Context, buildSourceID string) (string, error)
	// Protection is apps' protected-environment predicate (w8/193); nil means no
	// environments (DB-less), so no service is protected.
	Protection ProtectionReader
}

// ProtectionReader answers whether an App belongs to a protected environment.
type ProtectionReader interface {
	AppProtected(ctx context.Context, a *appv1alpha1.App) (bool, error)
}

// rollApp applies mutate to an already-fetched App and merge-patches it,
// opening a deploy row when the change rolls a new release. The App write path
// for every env/secret-file materialization but a Blueprint sync's, whose
// deploy is the sync's own (rollEnv) — the staged
// (save_only) mode changes no release-identity field and correctly records
// nothing until the caller later deploys.
//
// The patch is locked (w5/m131): a write that loses the App race to another
// re-reads the App and runs mutate again, its projection included. The
// projection reports what the Secret now holds, so the files reference ends up
// where the latest files write left it rather than where a stale read put it.
func (s *Service) rollApp(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App) error) error {
	return s.Rollout.PatchLocked(ctx, s.Client, a, store.TriggerConfigChange, mutate)
}

// envPath is a service's env-map key in the store (docs/ADR013-secrets.md §4 layout,
// minus the mount/tenant prefix the store prepends).
func envPath(service string) string { return "services/" + service + "/env" }

// storeServiceName keeps OpenBao paths on the public service name even when a
// Render client addresses the resource by its stable srv- id. Store-managed
// Apps use a tenant-prefixed Kubernetes name, so neither the request token nor
// metadata.name is the correct key for data seeded during create.
//
// Keying on the request token instead is what w1/m66 F10 fixed: a secret file
// written under it landed in a second namespace nothing else read — it
// materialized into the pod once, then was invisible to Get/List/Delete and
// outlived the service's purge.
func storeServiceName(a *appv1alpha1.App, fallback string) string {
	if name := a.Labels[core.LabelServiceName]; name != "" {
		return name
	}
	return fallback
}

// storeTenant returns the App's workspace (tenant) id for keying its OpenBao paths
// (w7/m70). Every CRD-projected and store-managed App carries core.LabelTenant; the
// baoTenant default only covers a degenerate labelless App.
func storeTenant(a *appv1alpha1.App) string {
	if t := a.Labels[core.LabelTenant]; t != "" {
		return t
	}
	return baoTenant
}

// scopeApp derives the two store-addressing values from an ALREADY-AUTHORIZED
// App: the tenant its OpenBao paths are keyed under, and the name the store
// knows the service by. Dropping either is a cross-tenant read or a write to a
// path nothing else reads — neither of which fails visibly (w7/m70,
// codex-security #1 and w1/m66 F10) — so the pairing lives in exactly one
// place.
//
// It is split out from scope because the create-time phases and the purger need
// this half WITHOUT authorizing: apps.Create already authorized before calling
// prepare/abort, and the purger deliberately runs with no caller at all.
func scopeApp(ctx context.Context, a *appv1alpha1.App, service string) (context.Context, string) {
	return withTenant(ctx, storeTenant(a)), storeServiceName(a, service)
}

// scope is the opening of every secrets verb: authorize the caller against the
// SERVICE'S OWN workspace, then scope the store to the App that authorization
// resolved. It returns the same three locals the verbs already used, so a
// caller writes `a, ctx, service, err := s.scope(...)` and everything below is
// addressed to the right tenant.
//
// The store-nil check deliberately stays AFTER authorization, so an
// unauthorized caller learns nothing about whether a secret store is even
// configured.
//
// On error the returned context is nil, deliberately: returning the caller's
// original ctx would leave a verb one forgotten `return` away from addressing
// the legacy default tenant, which is the confusion w7/m70 fixed. Callers must
// return immediately.
//
// It must remain an UNEXPORTED METHOD, and its relation parameter must keep the
// name `relation`. core.callerVerb walks past unexported-method frames to name
// the audit verb (core/audit.go's unexportedHelperMethod, budgeted by
// helperWalkLimit), so `secrets.SetEnvVar` keeps its name through this
// indirection; exporting it or making it a plain function would rename every
// recorded verb and silently empty the services' activity feeds without failing
// anything. The parameter name is load-bearing too, but loudly: the static
// guard in events/vocabulary_test.go propagates each verb's relation through
// one hop by matching that exact identifier.
// scopeForWrite is scope with the allowed-write audit deferred (w4/m122). Every
// environment write verb refuses or no-ops after authorization — a malformed
// key, the aggregate quota, an unknown key on
// delete, a revision conflict, seed-once's "already present" — and the events
// feed turns an allowed audit row into "Environment variables changed"
// regardless. The verb records its own row once the write has landed.
func (s *Service) scopeForWrite(ctx context.Context, relation, service string) (*appv1alpha1.App, context.Context, string, error) {
	return s.scope(core.WithDeferredAllowedWriteAudit(ctx), relation, service)
}

func (s *Service) scope(ctx context.Context, relation, service string) (*appv1alpha1.App, context.Context, string, error) {
	a, err := s.AuthorizeApp(ctx, relation, service)
	if err != nil {
		return nil, nil, "", err // ErrNotFound for unknown services, exactly like Get
	}
	return s.scopeAuthorized(ctx, a, service)
}

// scopeAs is scope with the audit verb named by the caller, for a read that a
// GraphQL resolver closure reaches: a derived verb would be the closure's name
// ("secrets.graphQLQuery.func1"), not the verb every surface records
// (AuditVerbListEnvVarsPage, w21/093). Its parameter names are scope's, which the
// static guards in events/vocabulary_test.go and m66_secretfile_keying_test.go
// read.
func (s *Service) scopeAs(ctx context.Context, verb, relation, service string) (*appv1alpha1.App, context.Context, string, error) {
	a, err := s.AuthorizeAppAs(ctx, verb, relation, service)
	if err != nil {
		return nil, nil, "", err
	}
	return s.scopeAuthorized(ctx, a, service)
}

// scopeForView is scope for a verb that shows its caller the environment: it
// authorizes can_view_sensitive and asks a scoped API key for envViewKey, both
// before the store is looked at (w36/m921).
func (s *Service) scopeForView(ctx context.Context, service string) (*appv1alpha1.App, context.Context, string, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return nil, nil, "", err
	}
	return s.scopeViewed(ctx, a, service)
}

// scopeForViewAs is scopeForView with the audit verb named by the caller; see
// scopeAs.
func (s *Service) scopeForViewAs(ctx context.Context, verb, service string) (*appv1alpha1.App, context.Context, string, error) {
	a, err := s.AuthorizeAppAs(ctx, verb, core.RelCanViewSensitive, service)
	if err != nil {
		return nil, nil, "", err
	}
	return s.scopeViewed(ctx, a, service)
}

// scopeViewed is what scopeForView and scopeForViewAs do once a is authorized.
// Its last parameter is scopeAuthorized's.
func (s *Service) scopeViewed(ctx context.Context, a *appv1alpha1.App, requested string) (*appv1alpha1.App, context.Context, string, error) {
	if err := s.RequireKeyGrant(ctx, envViewKey(a)); err != nil {
		return nil, nil, "", err
	}
	return s.scopeAuthorized(ctx, a, requested)
}

// scopeAuthorized is what scope and its siblings do once a is authorized. Its
// service-named result is the store's canonical name for the service, so its
// parameter is not named service: the key-canonicalization sweep reads that name
// as the caller's raw token.
func (s *Service) scopeAuthorized(ctx context.Context, a *appv1alpha1.App, requested string) (*appv1alpha1.App, context.Context, string, error) {
	if s.Store == nil {
		return nil, nil, "", core.ErrSecretsUnavailable
	}
	// Render: in a protected environment only Admins view or modify the
	// environment variables and secret files (w8/193). A failed lookup refuses.
	// A non-Admin's refusal is coded as an environment group's is (w4/m594), so
	// the service's and the group's Environment tabs give the same reason.
	if s.Protection != nil && !core.BlueprintSync(ctx) {
		protected, err := s.Protection.AppProtected(ctx, a)
		if err != nil {
			return nil, nil, "", err
		}
		if protected {
			if err := s.AuthorizeAppFresh(ctx, core.RelCanManage, a); err != nil {
				return nil, nil, "", core.ProtectedAdminError(a.Labels[core.LabelEnvironment], core.VerbEnvironmentVariables, err)
			}
		}
	}
	ctx, canonical := scopeApp(ctx, a, requested)
	return a, ctx, canonical, nil
}

// EnvironmentKeysAccess is the access a service's env var keys and secret
// file names are read with on its Environment page: can_view_sensitive, the
// Admin role in a protected environment, and a scoped API key's
// services_env: read (w36/m921). deploys.RollbackComparison names
// those keys, so it asks this first (w1/m646). Nothing is read. A function,
// not a Service method, so the verb sweeps do not take it for a verb: its
// check belongs to the verb that asks.
func EnvironmentKeysAccess(s *Service) func(ctx context.Context, service string) error {
	return func(ctx context.Context, service string) error {
		// A closure names no verb, so the check records this function's name (w21/093).
		_, _, _, err := s.scopeForView(core.WithAuditVerb(ctx, AuditVerbEnvironmentKeysAccess), service)
		return err
	}
}

// AuditVerbEnvironmentKeysAccess is the audit verb of EnvironmentKeysAccess's check.
const AuditVerbEnvironmentKeysAccess = "secrets.EnvironmentKeysAccess"

// readMap fetches exactly the map under the request's tenant. Legacy
// default-tenant data is deliberately not migrated on a tenant request: once
// same-named services can exist in multiple workspaces, a bare
// default/services/<name> path has no trustworthy owner. Operators must map and
// migrate those paths out of band using control-plane ownership evidence.
func (s *Service) readMap(ctx context.Context, path string) (map[string]string, error) {
	cur, err := s.Store.Get(ctx, path)
	if err != nil {
		return nil, envSourceUnavailable(err)
	}
	return cur, nil
}

// manifestEnv returns the environment a render.yaml manifest owns on this
// App's spec, keyed by name.
//
// A blueprint's plain `envVars:` literals deliberately stay on spec.Env rather
// than moving into the mutable store the way an interactively-created
// service's do (the w6/m45 carve-out: the manifest is the writer, and a sync
// must be able to converge them). The operator feeds spec.Env straight to the
// container, where Kubernetes `env` beats the `envFrom` projection — so these
// are the values the process ACTUALLY has, and until w4/m120 no env read
// mentioned them: a blueprint service's Environment tab was empty while its
// process ran the manifest's values.
//
// A reference (`fromDatabase`, or `fromService` to a Key Value with a
// property) is owned the same way. A Blueprint stores it as a SecretKeyRef so a
// credential rotation never writes plaintext into the App, and the container's
// `env` resolves it, beating `envFrom` just as a literal does. Render stores
// such a variable on the service and lists it (w8/299). Its value is whatever
// the named Secret holds, so manifestEnv lists it with "" and reads that need
// values fill it in (resolveManifestRefs).
//
// Either kind is the manifest's only while it declares the variable: one the
// manifest left out, or any on a service no Blueprint manages any longer, is
// retained (retainedEnv).
func manifestEnv(a *appv1alpha1.App) map[string]string {
	if a == nil || len(a.Spec.Env) == 0 {
		return nil
	}
	declared, tracked := declaredBlueprintEnv(a)
	out := make(map[string]string, len(a.Spec.Env))
	for _, item := range a.Spec.Env {
		switch {
		case !specEnvVariable(item):
			// A sync before w8/302 could write a nameless one; no process reads it.
		case tracked && !declared[item.Name] && core.ValidEnvKey(item.Name):
			// retained: left out of the manifest, see retainedEnv
		case item.ValueFrom == nil:
			out[item.Name] = item.Value
		default:
			out[item.Name] = ""
		}
	}
	return out
}

// resolveManifestRefs sets each reference named in vars to the value its Secret
// holds now, the value a container started now would get, and reads no Secret
// for a reference none of them names. The Secret lives in the App's own
// namespace, the only one a SecretKeyRef can name. A Secret or key that is
// absent (a datastore still provisioning, or deleted) reads "", as the process
// cannot start with it either.
func (s *Service) resolveManifestRefs(ctx context.Context, a *appv1alpha1.App, vars ...map[string]string) error {
	secrets := map[string]*corev1.Secret{}
	for _, item := range a.Spec.Env {
		if item.ValueFrom == nil || item.ValueFrom.SecretKeyRef == nil {
			continue
		}
		named := slices.IndexFunc(vars, func(m map[string]string) bool {
			_, ok := m[item.Name]
			return ok
		})
		if named < 0 {
			continue
		}
		ref := item.ValueFrom.SecretKeyRef
		sec, seen := secrets[ref.Name]
		if !seen {
			sec = &corev1.Secret{}
			if err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: ref.Name}, sec); err != nil {
				if !apierrors.IsNotFound(err) {
					return envSourceUnavailable(err)
				}
				sec = nil
			}
			secrets[ref.Name] = sec
		}
		if sec != nil {
			vars[named][item.Name] = string(sec.Data[ref.Key])
		}
	}
	return nil
}

// mergeManifestEnv overlays the manifest's literals and references onto the
// store's map and reports which keys the Blueprint declares (declaredByBlueprint).
// withValues resolves the references' values; a keys-only read leaves them ""
// and reads no Secret.
//
// The manifest WINS a collision, because the runtime does: Kubernetes `env`
// beats `envFrom`, so the manifest value is what the process holds. A
// collision is the store's copy of a variable changed outside the Blueprint,
// after the next sync wrote the file's value back to spec.Env (w4/m741), or a
// store write that landed before w4/m120 listed manifest variables at all:
// reading the store's value would report one no process sees.
func (s *Service) mergeManifestEnv(ctx context.Context, env map[string]string, a *appv1alpha1.App, withValues bool) (map[string]string, map[string]bool, error) {
	manifest := manifestEnv(a)
	retained := retainedEnv(a)
	declared := declaredByBlueprint(a)
	if len(manifest) == 0 && len(retained) == 0 && len(declared) == 0 {
		return env, nil, nil
	}
	if withValues {
		if err := s.resolveManifestRefs(ctx, a, manifest, retained); err != nil {
			return nil, nil, err
		}
	}
	merged := make(map[string]string, len(env)+len(manifest)+len(retained))
	for k, v := range env {
		merged[k] = v
	}
	// A retained variable is what the process holds, so it shows beside the
	// store's variables, and not as the Blueprint's (not declared).
	for k, v := range retained {
		merged[k] = v
	}
	for k, v := range manifest {
		merged[k] = v
	}
	return merged, declared, nil
}

// declaredByBlueprint is the set of names the service's Blueprint declares
// with a value of their own, which its next sync writes back: those its last
// sync recorded (declaredBlueprintEnv), wherever their value lives now, or,
// on a Blueprint's App no sync has recorded a declaration for, every spec.Env
// variable. A service no Blueprint manages has none.
// A name no Blueprint (nor any env verb) accepts is debris from a create
// before w8/027, never declared: listed, but deletable.
func declaredByBlueprint(a *appv1alpha1.App) map[string]bool {
	recorded, tracked := declaredBlueprintEnv(a)
	if !tracked {
		recorded = map[string]bool{}
		for name := range manifestEnv(a) {
			recorded[name] = true
		}
	}
	for name := range recorded {
		if !core.ValidEnvKey(name) {
			delete(recorded, name)
		}
	}
	if len(recorded) == 0 {
		return nil
	}
	return recorded
}

// dropInvalidSpecEnv removes spec.Env literals whose names no env verb accepts
// — debris a create stored before w8/027 validated names — keeping only
// entries for which keep is true. It reports whether anything was removed.
func dropInvalidSpecEnv(a *appv1alpha1.App, drop func(name string) bool) bool {
	kept := a.Spec.Env[:0:0]
	for _, item := range a.Spec.Env {
		if item.ValueFrom == nil && !core.ValidEnvKey(item.Name) && drop(item.Name) {
			continue
		}
		kept = append(kept, item)
	}
	if len(kept) == len(a.Spec.Env) {
		return false
	}
	if len(kept) == 0 {
		kept = nil
	}
	a.Spec.Env = kept
	return true
}

// ListEnvVars returns a service's environment variables, sorted by key for a
// stable response (Render's GET /v1/services/{id}/env-vars). Reading secret
// values is sensitive, gated like connection strings (RelCanViewSensitive).
//
// The set is the union of the mutable store and the manifest's literals and
// references — see manifestEnv for why the latter live somewhere else and why
// omitting them was a lie about the running process.
func (s *Service) ListEnvVars(ctx context.Context, service string) ([]EnvVarView, error) {
	vars, a, err := s.listEnvVars(ctx, service, true)
	if err != nil {
		return nil, err
	}
	s.recordValuesViewed(ctx, a)
	return vars, nil
}

// listEnvVars is ListEnvVars without the view record, for reads that show no
// one a value (ListEnvVarNames, which also skips resolving references) or
// decide for themselves (listEnvVarsPage).
func (s *Service) listEnvVars(ctx context.Context, service string, withValues bool) ([]EnvVarView, *appv1alpha1.App, error) {
	env, a, revision, err := s.readAuthorizedEnv(ctx, service)
	if err != nil {
		return nil, nil, err
	}
	views, err := s.envViewsOf(ctx, env, a, revision, withValues)
	return views, a, err
}

// envViewsOf is the manifest-merged, sorted views of an environment the caller
// is already authorized to read.
func (s *Service) envViewsOf(ctx context.Context, env map[string]string, a *appv1alpha1.App, revision string, withValues bool) ([]EnvVarView, error) {
	merged, owned, err := s.mergeManifestEnv(ctx, env, a, withValues)
	if err != nil {
		return nil, err
	}
	return envVarViews(merged, revision, owned), nil
}

// recordValuesViewed records Render's ViewEnvVarValuesEvent for a read that
// returns a's values (w4/m321). Not in readAuthorizedEnv, which the keys-only
// EnvVarKeys shares: opening the Environment tab reveals nothing.
func (s *Service) recordValuesViewed(ctx context.Context, a *appv1alpha1.App) {
	s.RecordSecretsViewed(ctx, core.AuditVerbViewEnvVarValues, a.Labels[core.LabelTenant], core.ServiceTarget(core.AppPublicID(a)), core.AppPublicName(a))
}

// readAuthorizedEnv is the one sensitive-read boundary for the masked list,
// explicit single-key reveal, and the legacy REST list/get verbs. A versioned
// store returns one opaque revision of the whole environment, the store's map
// and spec.Env's variables (envToken), alongside the snapshot; legacy
// SecretKV implementations keep returning an empty revision so old callers and
// test doubles remain compatible.
//
// It returns the App alongside the store's map because the store is not the
// only source of a service's environment: a blueprint manifest writes literals
// and references on spec.Env that every read must also report (w4/m120,
// w8/299, see manifestEnv).
func (s *Service) readAuthorizedEnv(ctx context.Context, service string) (map[string]string, *appv1alpha1.App, string, error) {
	a, ctx, service, err := s.scopeForView(ctx, service)
	if err != nil {
		return nil, nil, "", err
	}
	return s.readScopedEnv(ctx, a, service)
}

// readAuthorizedEnvAs is readAuthorizedEnv with the audit verb named by the
// caller; see scopeForViewAs.
func (s *Service) readAuthorizedEnvAs(ctx context.Context, verb, service string) (map[string]string, *appv1alpha1.App, string, error) {
	a, ctx, service, err := s.scopeForViewAs(ctx, verb, service)
	if err != nil {
		return nil, nil, "", err
	}
	return s.readScopedEnv(ctx, a, service)
}

// readScopedEnv reads the environment of a, which scope or scopeAs authorized and
// scoped ctx to. Its second name parameter is the store's canonical name for the
// service, so it is not called service: see scopeAuthorized.
func (s *Service) readScopedEnv(ctx context.Context, a *appv1alpha1.App, storeName string) (map[string]string, *appv1alpha1.App, string, error) {
	// codex round-8 #8: every env value is a secret reveal, so re-assert the
	// relation uncached before reading OpenBao — a member revoked within the
	// last PositiveTTL must not reveal one last value off a stale positive.
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return nil, nil, "", err
	}
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		env, err := s.readMap(ctx, envPath(storeName))
		if err != nil {
			return nil, nil, "", err
		}
		return env, a, "", nil
	}
	// One atomic snapshot from the already tenant-scoped context: it never
	// probes the ambiguous legacy default tenant.
	snapshot, err := versioned.GetVersioned(ctx, envPath(storeName))
	if err != nil {
		return nil, nil, "", envSourceUnavailable(err)
	}
	return snapshot.Data, a, envToken{store: snapshot.Version, spec: specEnvDigest(a)}.String(), nil
}

// envSourceUnavailable answers a failed read or write against a configured
// store (w4/404), or a failed read of a Secret a Blueprint reference names
// (w8/299): the public message says the store could not be read, never that it
// is "not configured", and the cause (never secret values) is logged.
func envSourceUnavailable(cause error) error {
	return core.HideCause(core.ErrSecretsStoreFailed, cause)
}

// writesInProgress is the answer to a write that kept losing to concurrent
// ones until core.Contention ended it. The write carried no revision, so its
// caller has nothing to refresh: the same call saves once the others are done.
func writesInProgress() error {
	return fmt.Errorf("%w: this change was not saved because other changes to the service's environment were being saved at the same time; send the same request again", core.ErrConflict)
}

// AuditVerbListEnvVarsPage is the audit verb of a paged env-var list on every
// surface, named rather than derived: GraphQL's envVars field reaches the read
// from a resolver closure, whose name ("secrets.graphQLQuery.func1") a derived
// verb would record (w21/093). It is spelled as ListEnvVarsPage's own, which
// core.callerVerb derives for REST and MCP.
const AuditVerbListEnvVarsPage = "secrets.ListEnvVarsPage"

// ListEnvVarsPage returns a stable keyset page of a service's environment
// variables. after is the prior page's item cursor (the env-var key). Paging
// policy: see applyPageLimits.
func (s *Service) ListEnvVarsPage(ctx context.Context, service, after string, limit int) ([]EnvVarView, error) {
	vars, a, err := s.listEnvVarsPage(ctx, service, after, limit, true)
	if err != nil {
		return nil, err
	}
	s.recordValuesViewed(ctx, a)
	return vars, nil
}

// listEnvVarsPage is ListEnvVarsPage without the view record, for GraphQL's
// field, which records only when the query selects values and resolves
// references only then. Both surfaces authorize under AuditVerbListEnvVarsPage.
func (s *Service) listEnvVarsPage(ctx context.Context, service, after string, limit int, withValues bool) ([]EnvVarView, *appv1alpha1.App, error) {
	sctx, a, storeName, err := s.authorizeEnvPage(ctx, AuditVerbListEnvVarsPage, service)
	if err != nil {
		return nil, nil, err
	}
	return s.listEnvVarsPageFetched(sctx, a, storeName, after, limit, withValues, false)
}

// authorizeEnvPage is a paged env-var/secret-file read's head: it authorizes
// can_view_sensitive on the service (verb), and a scoped API key's envViewKey,
// before the adapter judges any paging argument, returning the scoped context,
// app and canonical store name the fetched tail reads. Adapters run it first so
// an unauthorized caller reads the authz refusal, never the argument's 400. The
// verb is explicit so every path audits as the service verb recorded.
func (s *Service) authorizeEnvPage(ctx context.Context, verb, service string) (context.Context, *appv1alpha1.App, string, error) {
	a, sctx, storeName, err := s.scopeForViewAs(ctx, verb, service)
	return sctx, a, storeName, err
}

// listEnvVarsPageFetched is listEnvVarsPage for a caller the adapter already
// authorized (authorizeEnvPage): it re-asserts the relation fresh (unaudited,
// as readScopedEnv always has) and reads, without another audit row. bare is
// a GraphQL or MCP caller's cursor, a key sent as the list handed it, which
// must name one of the service's variables (core.CheckBareCursor); REST's
// gate opened the one it issued, which pages even once its variable is gone.
func (s *Service) listEnvVarsPageFetched(ctx context.Context, a *appv1alpha1.App, storeName, after string, limit int, withValues, bare bool) ([]EnvVarView, *appv1alpha1.App, error) {
	env, a, revision, err := s.readScopedEnv(ctx, a, storeName)
	if err != nil {
		return nil, nil, err
	}
	vars, err := s.envViewsOf(ctx, env, a, revision, withValues)
	if err != nil {
		return nil, nil, err
	}
	byKey := func(v EnvVarView) string { return v.Key }
	if bare {
		if err := core.CheckBareCursor(after, core.NamesRow(vars, byKey)); err != nil {
			return nil, nil, err
		}
	}
	page, err := applyPageLimits(vars, after, limit, byKey)
	return page, a, err
}

// applyPageLimits is the paging contract both sensitive list verbs share
// (ListEnvVarsPage and ListSecretFilesPage): naming NEITHER cursor nor limit
// returns the whole list, preserving the pre-pagination clients' complete
// response; naming either opts into Render's window, where an absent limit is
// DefaultPageLimit and an oversized one clamps to MaxPageLimit, but for the
// every-row page a zero limit reads (core.ZeroEveryRow).
//
// A NEGATIVE limit is refused rather than clamped. These lists page in memory
// over an already-sorted slice, so a negative would otherwise flow into
// core.Page's `start + limit` and silently yield an empty tail — a caller who
// mistyped a limit would read "this service has no env vars", which is the
// same class of invisible wrong answer core.ErrLimitNotPositive exists for.
//
// Shared because it is four policy branches, not boilerplate: the two verbs
// carried it verbatim, so fixing one and not the other would silently give a
// service's env vars and its secret files different paging.
func applyPageLimits[T any](items []T, after string, limit int, cursorOf func(T) string) ([]T, error) {
	if err := core.CheckCursorShape(after); err != nil {
		return nil, err
	}
	if limit == 0 && after == "" {
		return items, nil
	}
	if limit < 0 {
		return nil, core.ErrLimitNotPositive
	}
	if limit == 0 {
		limit = core.DefaultPageLimit
	}
	return core.Page(items, after, core.ZeroEveryRow.PageLimit(limit), cursorOf), nil
}

// GetEnvVar returns a single variable (Render's GET .../env-vars/{key}), the bare
// {key,value}. Unknown service => the neutral not-found; unknown key on an authorized service => core.NotFound("env var") (w4/154). Sensitive read.
func (s *Service) GetEnvVar(ctx context.Context, service, key string) (EnvVarView, error) {
	env, a, revision, err := s.readAuthorizedEnv(ctx, service)
	if err != nil {
		return EnvVarView{}, err
	}
	merged, owned, err := s.mergeManifestEnv(ctx, env, a, true)
	if err != nil {
		return EnvVarView{}, err
	}
	v, ok := merged[key]
	if !ok {
		return EnvVarView{}, core.NotFound("env var")
	}
	s.recordValuesViewed(ctx, a)
	return EnvVarView{Key: key, Value: v, Revision: revision, ManagedBy: managedBy(owned, key)}, nil
}

// managedBy names the Blueprint for the views when it declares the key, so its
// next sync writes the file's value back, and nothing otherwise.
func managedBy(owned map[string]bool, key string) string {
	if owned[key] {
		return core.ManagedByBlueprint
	}
	return ""
}

// SetEnvVars replaces a service's whole env set (Render's PUT semantics) and
// returns the new set at the revision it was stored as (writtenRevision).
// Writing secrets is a manage-scope verb (RelCanCreate). The values land in
// OpenBao (source of truth), are projected into the app's Secret, and the pods
// roll so the new values take effect.
func (s *Service) SetEnvVars(ctx context.Context, service string, vars []EnvVarView) ([]EnvVarView, error) {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return nil, err
	}
	// One App read: existence check + patch base.
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return nil, err
	}
	if err := s.requireEnvWriteKeyGrant(ctx, a); err != nil {
		return nil, err
	}
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return nil, err
	}
	env := make(map[string]string, len(vars))
	for i, v := range vars {
		key := strings.TrimSpace(v.Key)
		if err := core.CheckEnvKeyAt(i, key); err != nil {
			// The entry's index, never its name or value (docs/ADR013-secrets.md, t005, w22/m1214).
			return nil, err
		}
		value, err := resolveValue(key, EnvVarWrite{Value: v.Value, ValueSet: v.ValueSet, GenerateValue: v.Generate})
		if err != nil {
			return nil, err
		}
		env[key] = value
	}
	// Round-11 #6: the whole replacement map must fit the aggregate quota
	// before anything is written.
	if err := envMapWithinQuota(env); err != nil {
		return nil, err
	}
	held := specEnv(a)
	if err := s.resolveManifestRefs(ctx, a, held); err != nil {
		return nil, err
	}
	declared := declaredByBlueprint(a)
	var moved map[string]string
	// Render's PUT replaces the whole set, last writer wins. Preserve each
	// Blueprint entry whose effective value matches the replacement.
	stored, envWrite, err := s.updateMapCAS(ctx, envPath(service), func(current map[string]string) bool {
		next := core.CloneStringMap(env)
		moved = preserveUnchangedBlueprintEnv(current, next, held, declared)
		if len(moved) == 0 && maps.Equal(current, next) {
			return false
		}
		clear(current)
		maps.Copy(current, next)
		return true
	})
	if err != nil {
		return nil, err
	}
	// A whole-set replace also clears invalid-name debris from spec.Env, or
	// `PUT []` answered [] while the list still showed it (w8/027).
	edit := func(a *appv1alpha1.App) error {
		dropSpecEnvNames(a, moved)
		dropInvalidSpecEnv(a, func(string) bool { return true })
		return nil
	}
	revision := s.writtenRevision(ctx, a, envWrite.version, edit)
	invalid := dropInvalidSpecEnv(a.DeepCopy(), func(string) bool { return true })
	if !envWrite.changed && len(held) > 0 && !invalid {
		return envVarViews(env, revision, declared), nil
	}
	unchanged, err := s.nothingToProject(ctx, a, envProjection, envWrite, stored)
	if err != nil {
		return nil, err
	}
	// Clearing invalid-name debris from spec.Env is a change of the App even when
	// the store's map is as it was.
	if unchanged && !invalid {
		return envVarViews(env, revision, declaredByBlueprint(a)), nil
	}
	original := a.DeepCopy()
	if err := s.materializeEnvEditing(holdMoved(ctx, moved), a, stored, committedAt(envWrite.version), edit); err != nil {
		return nil, s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, env: envWrite}, err)
	}
	s.RecordEnvVarWrite(ctx, a, core.AuditVerbSetEnvVars, envChanges(envWrite, moved, stored), false)
	// The requested set contains the effective values, including variables
	// that remain on spec.Env.
	return envVarViews(env, revision, declaredByBlueprint(a)), nil
}

// writtenRevision is the revision a variable write answers beside its values,
// the one a read lists next: the store at version, and a's spec.Env as the
// write read it with edit applied. A Blueprint sync that lands during the write
// so leaves the answer stale, and a save checked against it is refused rather
// than made over values the caller never saw. Empty, as on a store with no
// versions, for a caller that may not read the environment.
func (s *Service) writtenRevision(ctx context.Context, a *appv1alpha1.App, version uint64, edit func(*appv1alpha1.App) error) string {
	if _, ok := s.Store.(core.VersionedSecretKV); !ok || !s.environmentReadable(ctx, a) {
		return ""
	}
	after := a.DeepCopy()
	if err := edit(after); err != nil {
		return ""
	}
	return envToken{store: version, spec: specEnvDigest(after)}.String()
}

// resolveValue applies Render's value-or-generateValue oneOf to one env-var
// write: a value ("" included) is stored as given, generateValue mints a random
// secret (core.GenerateValue), and neither or both is ENVIRONMENT_VALUE_INPUT_INVALID,
// as on every patch and create surface. Shared by every write path so the rule
// lives once.
func resolveValue(key string, write EnvVarWrite) (string, error) {
	if write.GenerateValue == (write.ValueSet || write.Value != "") {
		return "", core.InvalidEnvVarValueInput(key)
	}
	if write.GenerateValue {
		return core.GenerateValue()
	}
	return write.Value, core.CheckEnvValue(key, write.Value)
}

// SetEnvVar adds or updates one variable (Render's PUT .../env-vars/{key}, body
// {value} or {generateValue:true}), merging it into the existing set rather than
// replacing it. Returns the bare {key,value}, with the revision the write left
// for a caller that may read it (writtenRevision). Manage-scope verb.
func (s *Service) SetEnvVar(ctx context.Context, service, key string, write EnvVarWrite) (EnvVarView, error) {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return EnvVarView{}, err
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return EnvVarView{}, err
	}
	if err := s.requireEnvWriteKeyGrant(ctx, a); err != nil {
		return EnvVarView{}, err
	}
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return EnvVarView{}, err
	}
	key = strings.TrimSpace(key)
	if err := core.CheckEnvKey(key); err != nil {
		return EnvVarView{}, err
	}
	value, err := resolveValue(key, write)
	if err != nil {
		return EnvVarView{}, err
	}
	// A spec.Env variable of this name, declared by a Blueprint or retained,
	// moves into the store with this write, and only when the write is accepted
	// (see retained.go).
	moved := specEnvNamed(a, key)
	if err := s.resolveManifestRefs(ctx, a, moved); err != nil {
		return EnvVarView{}, err
	}
	// A name the Blueprint declares keeps managedBy: blueprint wherever its
	// value lives (w4/m741), the write's own answer included.
	owned := declaredByBlueprint(a)
	if held, ok := moved[key]; ok && owned[key] && held == value {
		// Nothing to write; the store is read for the revision alone.
		_, read, err := s.updateMapCAS(ctx, envPath(service), func(map[string]string) bool { return false })
		if err != nil {
			return EnvVarView{}, err
		}
		return EnvVarView{Key: key, Value: value, Revision: s.writtenRevision(ctx, a, read.version, movedEdit(nil)), ManagedBy: core.ManagedByBlueprint}, nil
	}
	// Round-11 #6: enforce the aggregate quota inside the CAS mutate so it is
	// re-checked against the fresh map on every retry; a quota breach mutates
	// nothing (changed=false) and surfaces after the loop.
	var quota error
	env, envWrite, err := s.updateMapCAS(ctx, envPath(service), func(current map[string]string) bool {
		// A move is a change even when the store already held the value: the App
		// loses an env entry.
		if v, ok := current[key]; ok && v == value && len(moved) == 0 {
			return false // no change
		}
		current[key] = value
		if err := envMapWithinQuota(current); err != nil {
			quota = err
			return false
		}
		return true
	})
	if err != nil {
		return EnvVarView{}, err
	}
	if quota != nil {
		return EnvVarView{}, quota
	}
	view := EnvVarView{Key: key, Value: value, Revision: s.writtenRevision(ctx, a, envWrite.version, movedEdit(moved)), ManagedBy: managedBy(owned, key)}
	unchanged, err := s.nothingToProject(ctx, a, envProjection, envWrite, env)
	if err != nil {
		return EnvVarView{}, err
	}
	if unchanged {
		return view, nil
	}
	original := a.DeepCopy()
	if err := s.materializeEnvEditing(holdMoved(ctx, moved), a, env, committedAt(envWrite.version), movedEdit(moved)); err != nil {
		return EnvVarView{}, s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, env: envWrite}, err)
	}
	s.RecordEnvVarWrite(ctx, a, core.AuditVerbSetEnvVar, envChanges(envWrite, moved, env), false)
	return view, nil
}

// DeleteEnvVar removes one variable (Render's DELETE .../env-vars/{key}),
// re-projecting the reduced set. Unknown key => core.NotFound("env var") (w4/154),
// which changes nothing: no App patch, no deploy and no saved change, unless the
// derived Secret still carries the key (see deleteMapKeyAfterProjection).
func (s *Service) DeleteEnvVar(ctx context.Context, service, key string) error {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return err
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return err
	}
	if err := s.requireEnvWriteKeyGrant(ctx, a); err != nil {
		return err
	}
	// A spec.Env variable of this name, declared by a Blueprint or retained, is
	// removed with this delete, in the same App patch that projects the reduced
	// set (see retained.go).
	moved := specEnvNamed(a, key)
	// An invalid-name literal a pre-w8/027 create left on spec.Env is removed
	// from the App itself — it was never in the env store. An inadmissible key
	// that IS in the store (an over-long one stored before the 253-character
	// cap, w4/m168) falls through to the store delete below. The App is patched
	// only when there is a literal to strip.
	if !core.ValidEnvKey(key) && dropInvalidSpecEnv(a.DeepCopy(), func(name string) bool { return name == key }) {
		stripped := false
		if err := s.rollApp(ctx, a, func(a *appv1alpha1.App) error {
			stripped = dropInvalidSpecEnv(a, func(name string) bool { return name == key })
			if stripped {
				s.bumpRestart(a)
			}
			return nil
		}); err != nil {
			return err
		}
		if stripped {
			s.RecordEnvVarWrite(ctx, a, core.AuditVerbDeleteEnvVar, core.EnvVarChanges{Deleted: []string{key}}, false)
			return nil
		}
	}
	keyFound, err := s.deleteMapKeyAfterProjection(ctx, a, envProjection, envPath(service), key, len(moved) > 0, func(current map[string]string, revision sourceRevision) error {
		return s.materializeEnvEditing(holdMoved(ctx, moved), a, admissible(current, core.ValidEnvKey), revision, movedEdit(moved))
	})
	if err != nil {
		return err
	}
	if !keyFound {
		return core.NotFound("env var")
	}
	s.RecordEnvVarWrite(ctx, a, core.AuditVerbDeleteEnvVar, core.EnvVarChanges{Deleted: []string{key}}, false)
	return nil
}

// SeedEnvVars is the blueprint apply path's seam (w1/m35): it seeds a service's
// sync:false and generateValue env vars into the OpenBao env store SEED-ONCE — a
// key already present keeps its live value, so a later blueprint sync never
// overwrites a dashboard edit (Render's "dashboard value wins" for sync:false, and
// generated values persist rather than re-minting). literals seed to their given
// value; generates mint a fresh core.GenerateValue when the key is unset. Because
// these land in the mutable env store (not the App's spec.Env), the env-vars API
// naturally overrides them later. When every key is already present it writes no
// Secret and rolls no pod — the stack re-apply idempotency contract — and only
// runs companion, the sync's change of the same service, which otherwise shares
// the seeds' App patch (writeBlueprintEnv, w34-routine/571). Manage scope.
func (s *Service) SeedEnvVars(ctx context.Context, service string, literals map[string]string, generates []string, companion ...core.EnvCopyApply) error {
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return err
	}
	generated, err := core.GenerateValues(generates)
	if err != nil {
		return err
	}
	return s.writeBlueprintEnv(ctx, a, service, blueprintEnvWrite{
		verb: core.AuditVerbSeedEnvVars, seeds: core.EnvSeeds{Literals: literals, Generated: generated},
	}, companion)
}

// seedEnv writes seeds into current, seed-once: a key current holds keeps its
// live value, and a generated key the service's spec already supplies (spec,
// specEnv's index) is left alone. Keys go in sorted order, so which bad name is
// refused is deterministic across runs. It reports whether it added a key.
func seedEnv(current, spec map[string]string, seeds core.EnvSeeds) (bool, error) {
	changed := false
	seed := func(declared string, generated bool) error {
		key, value := strings.TrimSpace(declared), seeds.Literals[declared]
		if err := core.CheckEnvKey(key); err != nil {
			return err
		}
		if _, ok := current[key]; ok {
			return nil
		}
		if generated {
			if _, ok := spec[key]; ok {
				return nil
			}
			value = seeds.Generated[declared]
		} else if err := core.CheckEnvValue(key, value); err != nil {
			return err
		}
		current[key] = value
		changed = true
		return nil
	}
	for _, key := range core.SortedKeys(seeds.Literals) {
		if err := seed(key, false); err != nil {
			return changed, err
		}
	}
	for _, key := range core.SortedKeys(seeds.Generated) {
		if err := seed(key, true); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// BlueprintEnvHeld is the Blueprint plan's and sync's seam onto a service's env
// store (w8-routine/439): of the declared literals given, the names the store
// already holds with that same value. It also reports the effective names
// from this read, so a plan distinguishes new and updated keys without a
// second store snapshot. A variable set through the dashboard,
// CLI, API or MCP lives here, never on spec.Env, so a file that describes the
// service exactly has nothing to write for it. It answers names only, never a
// value, and records no view. It needs the access a value read needs
// (can_view_sensitive, the Admin role in a protected environment, a scoped
// key's services_env grant): a caller refused gets core.ErrForbidden, so a plan
// cannot test guesses of a value its caller may not read. A function, not a
// Service method, so the verb sweeps do not take it for a verb.
func BlueprintEnvHeld(s *Service) func(ctx context.Context, service string, literals map[string]string) (matches, names map[string]bool, err error) {
	return func(ctx context.Context, service string, literals map[string]string) (matches, names map[string]bool, err error) {
		env, app, _, err := s.readAuthorizedEnvAs(ctx, AuditVerbBlueprintEnvHeld, service)
		if err != nil {
			return nil, nil, err
		}
		names = make(map[string]bool, len(env)+len(app.Spec.Env))
		for name := range env {
			names[name] = true
		}
		for _, v := range app.Spec.Env {
			if specEnvVariable(v) {
				names[v.Name] = true
			}
		}
		matches = map[string]bool{}
		for key, value := range literals {
			if stored, ok := env[key]; ok && stored == value {
				matches[key] = true
			}
		}
		return matches, names, nil
	}
}

// AuditVerbBlueprintEnvHeld is the audit verb of BlueprintEnvHeld's check.
const AuditVerbBlueprintEnvHeld = "secrets.BlueprintEnvHeld"

// BlueprintSeedsFit is s's answer to the Blueprint plan's question for an
// existing service's sync:false and generateValue variables: would
// SeedEnvVars(ctx, service, literals, generates) fit the service's variable
// limits once merged with the variables it holds? It seeds as SeedEnvVars
// does, a key the service already has keeping its value, and returns
// SeedEnvVars' refusal, which names counts, never a value, so the plan refuses
// before the sync's first write what the seed would refuse after the stack's
// earlier resources (w22/m1210). It is asked with the access BlueprintEnvHeld
// is, and nothing is written. A function, not a Service method, so the verb
// sweeps do not take it for a verb.
func BlueprintSeedsFit(s *Service) func(ctx context.Context, service string, literals map[string]string, generates []string) error {
	return func(ctx context.Context, service string, literals map[string]string, generates []string) error {
		env, app, _, err := s.readAuthorizedEnvAs(ctx, AuditVerbBlueprintSeedsFit, service)
		if err != nil {
			return err
		}
		generated, err := core.GenerateValues(generates)
		if err != nil {
			return err
		}
		next := core.CloneStringMap(env)
		if changed, err := seedEnv(next, specEnv(app), core.EnvSeeds{Literals: literals, Generated: generated}); err != nil || !changed {
			return err // a seed SeedEnvVars refuses, or one that writes nothing
		}
		return envMapWithinQuota(next)
	}
}

// AuditVerbBlueprintSeedsFit is the audit verb of BlueprintSeedsFit's check.
const AuditVerbBlueprintSeedsFit = "secrets.BlueprintSeedsFit"

// --- core.EnvVarReader: the seam apps' GraphQL uses to nest env vars ------------

// EnvVarKeys lists a service's env-var keys only (value empty), the Render
// dashboard shape (`service{ envVarKeys{ id key } }`). id == key. The names
// are Render's "View environment variables and secret files" as much as the
// values are, so a scoped API key needs the same grant as EnvVarValue, checked
// before any store read (w36/m921).
func (s *Service) EnvVarKeys(ctx context.Context, service string) ([]core.EnvVar, error) {
	env, a, revision, err := s.readAuthorizedEnv(ctx, service)
	if err != nil {
		return nil, err
	}
	merged, owned, err := s.mergeManifestEnv(ctx, env, a, false)
	if err != nil {
		return nil, err
	}
	keys := core.SortedKeys(merged)
	out := make([]core.EnvVar, 0, len(keys))
	for _, key := range keys {
		// keys only; value fetched on demand. ManagedBy rides the KEY list on
		// purpose: the dashboard has to know a row is read-only before anyone
		// reveals its value, or it renders an editable field for a variable no
		// write can change.
		out = append(out, core.EnvVar{ID: key, Key: key, Revision: revision, ManagedBy: managedBy(owned, key)})
	}
	return out, nil
}

// EnvVarValue reads one variable's value (the dashboard's "Show secret"). A
// scoped API key needs its grant to cover the values read here as well as at
// the GraphQL gate, as an env group's values do (envgroups.retrieved).
func (s *Service) EnvVarValue(ctx context.Context, service, key string) (core.EnvVar, error) {
	env, a, revision, err := s.readAuthorizedEnv(ctx, service)
	if err != nil {
		return core.EnvVar{}, err
	}
	v, err := s.envVarNamed(ctx, env, a, revision, key)
	if err != nil {
		return core.EnvVar{}, err
	}
	s.recordValuesViewed(ctx, a)
	return v, nil
}

// envVarValue is EnvVarValue without the view record, for a copy between
// services (envCopier) that shows no one the value.
func (s *Service) envVarValue(ctx context.Context, service, key string) (core.EnvVar, error) {
	a, ctx, service, err := s.scope(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return core.EnvVar{}, err
	}
	env, a, revision, err := s.readScopedEnv(ctx, a, service)
	if err != nil {
		return core.EnvVar{}, err
	}
	return s.envVarNamed(ctx, env, a, revision, key)
}

// envVarNamed is key's entry in a's environment, env being the store's map read
// at revision.
func (s *Service) envVarNamed(ctx context.Context, env map[string]string, a *appv1alpha1.App, revision, key string) (core.EnvVar, error) {
	merged, owned, err := s.mergeManifestEnv(ctx, env, a, true)
	if err != nil {
		return core.EnvVar{}, err
	}
	value, ok := merged[key]
	if !ok {
		return core.EnvVar{}, core.NotFound("env var")
	}
	return core.EnvVar{ID: key, Key: key, Value: value, Revision: revision, ManagedBy: managedBy(owned, key)}, nil
}

// storeMap writes the whole map to the source of truth at path, an empty set
// included: never a KV metadata delete, which reported success in production
// while leaving a failed write's name listed (w4/m168). A data write is the
// same request PutCAS makes, and that one demonstrably clears the map.
func (s *Service) storeMap(ctx context.Context, path string, data map[string]string) error {
	return s.Store.Put(ctx, path, data)
}

// refusedProjection turns Kubernetes refusing one of app's projected Secrets
// as invalid — the caller's input, already rolled back — into the coded 400 for
// the key and rule its cause names. Any other cause, an App's own refusal
// included, is returned unchanged.
func refusedProjection(cause error, app string) error {
	details, ok := core.InvalidDetails(cause)
	if !ok || details.Kind != "Secret" {
		return cause
	}
	var refused func(key, rule string) error
	switch details.Name {
	case envSecretName(app):
		refused = core.EnvKeyProjectionRefused
	case filesSecretName(app):
		refused = core.SecretFileProjectionRefused
	default:
		return cause
	}
	var key, rule string
	for _, c := range details.Causes {
		if k, ok := strings.CutPrefix(c.Field, "data["); ok && strings.HasSuffix(k, "]") {
			key = strings.TrimSuffix(k, "]")
			// The cause repeats the key ahead of the rule.
			rule = strings.TrimPrefix(c.Message, fmt.Sprintf("Invalid value: %q: ", key))
			break
		}
		if rule == "" {
			rule = c.Message
		}
	}
	return refused(key, rule)
}

// admissible returns the keys of m the projection can carry: a name stored
// before a validation rule existed (an over-long key, w4/m168) can never be
// mounted, so projecting it would fail every later delete of ANOTHER key too.
func admissible(m map[string]string, valid func(string) bool) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if valid(k) {
			out[k] = v
		}
	}
	return out
}

// Aggregate per-service secret-map quotas (round-11 #6): per-key writes merged
// into one whole-map object made each write cost O(total map) in OpenBao AND in
// the Kubernetes Secret projection, with no bound on count or bytes — repeated
// SetEnvVar/SetSecretFile calls grew the map without limit. Each map projects
// into its own Secret (<name>-env, <name>-files) that holds nothing else, so a
// map that passes its quota can always materialize; before round 11, a >1 MiB
// map wrote to OpenBao first and then FAILED at the k8s projection
// (source/projection divergence).
//
// The two maps have different bounds (w4/m363):
//   - Secret files take Render's "combined size of all secret files … cannot
//     exceed 1 MB", counted on contents only. Kubernetes measures a Secret the
//     same way: the raw bytes of its Data values, keys excluded, refused only
//     past corev1.MaxSecretSize (1 MiB). The operator envtest "secret files
//     bound (w4/m363)" (secret_files_bound_envtest_test.go) pins a real
//     apiserver and etcd at exactly that bound with 500 maximal names, so a
//     full map fits its one Secret.
//   - Environment variables keep 512 KiB counted on keys plus values: a
//     process's environment has an exec-time ceiling of its own, which the
//     operator's merged-env check enforces across linked groups.
const (
	maxEnvKeys          = 500
	maxSecretFiles      = 500
	maxSecretMapBytes   = 512 << 10            // env vars: 512 KiB aggregate (keys + values)
	maxSecretFilesBytes = corev1.MaxSecretSize // secret files: 1 MiB of contents
)

// MaxEnvironmentBodyBytes is the request body a full environment write may
// need (4 MiB): both maps at their bounds with every byte JSON-escaped to two
// (a `"` or `\` in a file), plus 1 MiB for names, keys and the envelope. The
// API raises its body cap to it on the routes that write secret files
// (w4/m363), so a set Render accepts is never cut off by the transport.
const MaxEnvironmentBodyBytes = 2*(maxSecretFilesBytes+maxSecretMapBytes) + 1<<20

// mapQuota is one map's aggregate bound: a key count and a byte total measured
// by size, with the refusals that name each limit and the stable code both
// carry (w4/656), as the maps' name refusals carry theirs.
type mapQuota struct {
	maxKeys, maxBytes int
	size              func(map[string]string) int
	code              string
	tooMany, tooLarge string
}

// The quota refusals' codes. Render's own were never observed, so these are
// bex's, recorded in ADR006 and ADR018.
const (
	EnvVarLimitCode     = "ENVIRONMENT_VARIABLE_LIMIT"
	SecretFileLimitCode = "SECRET_FILE_LIMIT"
)

var (
	envQuota = mapQuota{
		maxKeys: maxEnvKeys, maxBytes: maxSecretMapBytes, size: mapBytes, code: EnvVarLimitCode,
		tooMany:  fmt.Sprintf("environment variable limit of %d exceeded", maxEnvKeys),
		tooLarge: fmt.Sprintf("total environment variable size limit of %d bytes exceeded", maxSecretMapBytes),
	}
	filesQuota = mapQuota{
		maxKeys: maxSecretFiles, maxBytes: maxSecretFilesBytes, size: contentBytes, code: SecretFileLimitCode,
		tooMany:  fmt.Sprintf("secret file limit of %d exceeded", maxSecretFiles),
		tooLarge: fmt.Sprintf("the combined size of all secret files cannot exceed 1 MB (%d bytes)", maxSecretFilesBytes),
	}
)

// check reports a coded 400 when m exceeds the quota.
func (q mapQuota) check(m map[string]string) error {
	params := map[string]any{"maxCount": q.maxKeys, "maxBytes": q.maxBytes}
	if len(m) > q.maxKeys {
		return core.NewBadRequestError(q.code, q.tooMany, params)
	}
	if q.size(m) > q.maxBytes {
		return core.NewBadRequestError(q.code, q.tooLarge, params)
	}
	return nil
}

func envMapWithinQuota(env map[string]string) error { return envQuota.check(env) }

func filesMapWithinQuota(files map[string]string) error { return filesQuota.check(files) }

// ValidateEnvMapQuota and ValidateFilesMapQuota are shared by env-group and
// service creation paths. Keeping the limit in this package prevents a
// blueprint/clone path from silently bypassing the per-service mutation gates.
func ValidateEnvMapQuota(env map[string]string) error { return envMapWithinQuota(env) }

func ValidateFilesMapQuota(files map[string]string) error { return filesMapWithinQuota(files) }

// ValidatePatchEnvMapQuota and ValidatePatchFilesMapQuota are patchWithinQuota
// for callers outside this package (the env-group batch patch, w2/m94/t004).
// A map that is already over quota can still shrink — a group filled before the
// round-11 cap existed would otherwise be permanently unfixable, since the only
// way down is a write and every write was refused.
func ValidatePatchEnvMapQuota(before, after map[string]string) error {
	return patchWithinQuota(before, after, envQuota)
}

func ValidatePatchFilesMapQuota(before, after map[string]string) error {
	return patchWithinQuota(before, after, filesQuota)
}

// mapBytes measures an env map's aggregate size: every key and value length
// summed.
func mapBytes(m map[string]string) int {
	total := 0
	for k, v := range m {
		total += len(k) + len(v)
	}
	return total
}

// contentBytes measures a secret-files map as Render's 1 MB and Kubernetes'
// Secret limit both do: the files' contents, names excluded.
func contentBytes(m map[string]string) int {
	total := 0
	for _, v := range m {
		total += len(v)
	}
	return total
}

// retiringStore is the optional store capability that empties a path without
// restarting its versions; the OpenBao store implements it (Retire).
type retiringStore interface {
	Retire(ctx context.Context, path string) error
}

// retireMap removes the map at path for a service whose name another service
// may take next. A versioned store retires it, so versions keep counting and
// a write that read the old map can never compare-and-set over the next
// service's (w5/156). Any other store deletes it.
func (s *Service) retireMap(ctx context.Context, path string) error {
	if r, ok := s.Store.(retiringStore); ok {
		return r.Retire(ctx, path)
	}
	return s.Store.Delete(ctx, path)
}

// updateMapCAS performs a conflict-safe read-modify-write of one OpenBao KV path:
// it reads the current map with its version, applies mutate, and writes back with
// check-and-set. On a CAS conflict it re-reads and retries, as core.Contention
// paces it. Stores that do not implement VersionedSecretKV (test doubles) fall
// back to the unconditional storeMap path. It returns the final map and the write
// it made, which a failed projection undoes (restoreMap); mutate reporting no
// change writes nothing.
//
// codex-security round-19 #5: an empty result is written back through the same
// PutCAS as every other mutation rather than an unconditional metadata Delete.
// The old unconditional Delete ignored snapshot.Version entirely, so a
// concurrent writer that committed a newer version after this read still lost
// its write — the stale delete removed the path (and every retained version)
// out from under it. PutCAS with an empty map conflicts exactly like any other
// racing write and retries instead of destroying data.
func (s *Service) updateMapCAS(ctx context.Context, path string, mutate func(current map[string]string) (changed bool)) (map[string]string, mapWrite, error) {
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		// Non-versioned store (test double): unconditional read-modify-write.
		current, err := s.readMap(ctx, path)
		if err != nil {
			return nil, mapWrite{}, err
		}
		prior := core.CloneStringMap(current)
		if !mutate(current) {
			return current, mapWrite{}, nil
		}
		if err := s.storeMap(ctx, path, current); err != nil {
			return nil, mapWrite{}, err
		}
		return current, mapWrite{prior: prior, changed: true}, nil
	}
	var tries core.Contention
	for {
		snapshot, err := versioned.GetVersioned(ctx, path)
		if err != nil {
			return nil, mapWrite{}, envSourceUnavailable(err)
		}
		current := core.CloneStringMap(snapshot.Data)
		if !mutate(current) {
			return current, mapWrite{version: snapshot.Version}, nil
		}
		version, err := versioned.PutCAS(ctx, path, current, snapshot.Version)
		if errors.Is(err, core.ErrConflict) {
			if err := tries.Wait(ctx, writesInProgress()); err != nil {
				return nil, mapWrite{}, err
			}
			continue // re-read and retry
		}
		if err != nil {
			return nil, mapWrite{}, err
		}
		return current, mapWrite{prior: snapshot.Data, version: version, changed: true}, nil
	}
}

// envChanges is what w did to a service's variables, which it left as next:
// nothing when it wrote nothing (w9/m449). The retained literals it moved into
// the store were the service's before it, so a move alone creates nothing.
func envChanges(w mapWrite, moved, next map[string]string) core.EnvVarChanges {
	if !w.changed {
		return core.EnvVarChanges{}
	}
	prior := w.prior
	if len(moved) > 0 {
		prior = map[string]string{}
		maps.Copy(prior, w.prior)
		maps.Copy(prior, moved)
	}
	return core.DiffEnvVars(prior, next)
}

// mapWrite is what a write did to one source map, for compensation to undo:
// the map it replaced, whether it changed the map at all, and the store
// revision the map is now at: the one it wrote, or, when it wrote nothing, the
// one it read (0 for a store without versions). That revision is what its
// projection carries (w5/m127).
type mapWrite struct {
	prior   map[string]string
	version uint64
	changed bool
}

// restoreMap puts back the map a failed write replaced, only while that write
// is still the store's latest: PutCAS against the version it wrote. A write
// another caller committed since is never erased (w5/m119): restoreMap leaves
// the map to it and reports it superseded. restored is the version the restore
// committed, which its projection carries (w5/m127); it is 0 when superseded,
// and for a store without versions (a test double), which is written back
// unconditionally.
func (s *Service) restoreMap(ctx context.Context, path string, w mapWrite) (restored uint64, superseded bool, err error) {
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		return 0, false, s.storeMap(ctx, path, w.prior)
	}
	restored, err = versioned.PutCAS(ctx, path, w.prior, w.version)
	if err != nil {
		if errors.Is(err, core.ErrConflict) {
			return 0, true, nil
		}
		return 0, false, err
	}
	return restored, false, nil
}

// deleteMapKeyAfterProjection makes deletion converge in the opposite order
// from ordinary writes: first remove the value from the Kubernetes projection
// and roll the workload, then commit the reduced OpenBao map. OpenBao therefore
// remains the durable retry anchor if either the derived Secret update or App
// patch fails.
//
// A key the map does not hold is a DELETE of something that is not there: Render
// answers 404 and changes nothing ("Delete a particular environment variable
// from a particular service", 404 documented,
// api-docs.render.com/reference/delete-env-var), so it opens no deploy and
// leaves no saved change (w21/109). The one exception is a key the derived
// Secret still carries, which an older release's delete left behind when it
// committed its source CAS before the projection: that retry re-projects the
// reduced set and rolls the workload, so the revoked value stops reaching the
// pods, and still answers not-found. A Secret that does not carry the key, or
// that does not exist, has nothing to repair.
//
// Versioned stores retain the existing lost-update guarantee. A racing writer
// makes PutCAS conflict; the loop re-reads its map, removes only this key, and
// projects the fresh desired set before trying again. A writer that commits
// the key between this read of the map and this read of the Secret leaves the
// key in the Secret at a later revision than the one read here, so the repair
// below is refused as superseded and the writer's key survives; the delete
// answers not-found, as it would had it run first.
//
// The projection carries the revision the commit below will create, the path's
// next version, marked provisional (w5/m127). Nothing older replaces it, so a
// revoked key stays revoked when this delete fails. A write that commits that
// version first replaces it, and the commit below then conflicts. A projection
// of that version or a later one already in the Secret refuses this one before
// the workload rolls, since the commit could only conflict. Either way the
// loop re-reads. An absent key's repair projects the revision it read.
//
// alsoHeld says the key is held outside the map too (a retained literal on the
// App, which project removes in its own patch): deleting it is a change, and so
// a commit, even when the map does not hold it.
func (s *Service) deleteMapKeyAfterProjection(ctx context.Context, a *appv1alpha1.App, kind projectionKind, path, key string, alsoHeld bool, project func(current map[string]string, revision sourceRevision) error) (bool, error) {
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		current, err := s.readMap(ctx, path)
		if err != nil {
			return false, err
		}
		_, found := current[key]
		found = found || alsoHeld
		delete(current, key)
		if !found {
			if stale, err := s.projectionHolds(ctx, a, kind, key); err != nil || !stale {
				return false, err
			}
		}
		if err := project(current, sourceRevision{}); err != nil {
			return found, err
		}
		if !found {
			return false, nil
		}
		return true, s.storeMap(ctx, path, current)
	}

	var tries core.Contention
	for {
		snapshot, err := versioned.GetVersioned(ctx, path)
		if err != nil {
			return false, envSourceUnavailable(err)
		}
		current := core.CloneStringMap(snapshot.Data)
		if current == nil {
			current = map[string]string{}
		}
		_, found := current[key]
		found = found || alsoHeld
		delete(current, key)
		if !found {
			if stale, err := s.projectionHolds(ctx, a, kind, key); err != nil || !stale {
				return false, err
			}
		}
		revision := committedAt(snapshot.Version)
		if found {
			revision = provisionalAt(snapshot.Version + 1)
		}
		err = project(current, revision)
		lost := errors.Is(err, errProjectionConflict)
		if err == nil && found {
			_, err = versioned.PutCAS(ctx, path, current, snapshot.Version)
			lost = errors.Is(err, core.ErrConflict)
		}
		if !lost {
			return found, err
		}
		if err := tries.Wait(ctx, writesInProgress()); err != nil {
			return found, err
		}
	}
}

// projectionHolds reports whether a's derived Secret of kind carries key: the
// one thing that can still be repaired when the store no longer holds it. A
// Secret that does not exist carries nothing. Any other read failure is
// returned, since the delete cannot tell whether a revoked value is still
// reaching the pods.
func (s *Service) projectionHolds(ctx context.Context, a *appv1alpha1.App, kind projectionKind, key string) (bool, error) {
	sec, err := s.derivedSecret(ctx, a, kind)
	if sec == nil || err != nil {
		return false, err
	}
	_, held := sec.Data[key]
	return held, nil
}

// derivedSecret reads a's derived Secret of kind: nil when it does not exist.
func (s *Service) derivedSecret(ctx context.Context, a *appv1alpha1.App, kind projectionKind) (*corev1.Secret, error) {
	sec := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: kind.secretName(a.Name)}, sec)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	return sec, err
}

// envVarViews renders an env map as a key-sorted slice.
func envVarViews(env map[string]string, revision string, owned map[string]bool) []EnvVarView {
	out := make([]EnvVarView, 0, len(env))
	for k, v := range env {
		out = append(out, EnvVarView{Key: k, Value: v, Revision: revision, ManagedBy: managedBy(owned, k)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// --- materialization: OpenBao values -> per-app k8s Secret -> rolling restart --

// envSecretName is the per-app projection Secret an App consumes via envFrom.
func envSecretName(service string) string { return service + "-env" }

// materializeEnvEditing projects a service's env map into its <service>-env
// Secret and rolls the pods so the values take effect, given the App already
// fetched by the caller (so the write path reads the App once). OpenBao stays the source of
// truth; this Secret is a derived copy that lives in etcd (the accepted trade-off
// in docs/ADR013-secrets.md — OpenBao buys durability/versioning/audit/policy, not
// etcd-avoidance). Pointing spec.envFromSecret at the Secret wires envFrom into
// the Deployment; bumping spec.restartedAt rolls the pods, since envFrom is read
// only at pod creation — the same no-downtime mechanism as the restart verb.
// edit, when set, changes the App inside the same locked patch, for a write
// that also changes spec.Env.
func (s *Service) materializeEnvEditing(ctx context.Context, a *appv1alpha1.App, env map[string]string, revision sourceRevision, edit func(*appv1alpha1.App) error) error {
	if stagedWrite(ctx) {
		return s.stageEnvWrite(ctx, a, env, revision, edit)
	}
	return s.rollEnv(ctx, a, store.TriggerConfigChange, env, revision, edit)
}

// rollEnv is materializeEnvEditing's deploying write, whose deploy records
// trigger.
func (s *Service) rollEnv(ctx context.Context, a *appv1alpha1.App, trigger string, env map[string]string, revision sourceRevision, edit func(*appv1alpha1.App) error) error {
	return s.Rollout.PatchLocked(ctx, s.Client, a, trigger, func(a *appv1alpha1.App) error {
		if err := s.projectEnv(ctx, a, env, revision); err != nil {
			return err
		}
		if edit != nil {
			if err := edit(a); err != nil {
				return err
			}
		}
		s.bumpRestart(a)
		return nil
	})
}

// projectEnv updates the derived Kubernetes Secret and App reference without
// changing restartedAt or persisting the App. Batch environment writes call it
// together with projectFiles, then patch the App once to notify a Save-only
// comparison or request a rollout. The older single-item verbs keep calling
// materializeEnvEditing and retain their immediate-roll behavior.
func (s *Service) projectEnv(ctx context.Context, a *appv1alpha1.App, env map[string]string, revision sourceRevision) error {
	if _, err := s.projectSource(ctx, a, envProjection, env, revision); err != nil {
		return err
	}
	a.Spec.EnvFromSecret = envSecretName(a.Name)
	return nil
}

// bumpRestart stamps spec.restartedAt so the pods roll on the next reconcile.
// RFC3339Nano (not the verb's RFC3339) so back-to-back writes still differ and
// roll — sub-second secret edits must not collapse to the same annotation.
func (s *Service) bumpRestart(a *appv1alpha1.App) {
	a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339Nano)
}

// upsertSecret creates or replaces the named Secret with exactly the given data,
// owned by the App so deleting the App garbage-collects it. Data is rebuilt from
// the whole desired set on every write, so a removed key can't linger from a
// prior version.
func (s *Service) upsertSecret(ctx context.Context, a *appv1alpha1.App, name string, data map[string]string) error {
	// The pod injects this Secret via envFrom (spec.envFromSecret) and owns it
	// (controller ref below), so it MUST live in the App's namespace — the
	// per-tenant `<ws>` namespace under ADR043; a cross-namespace owner ref would
	// be garbage-collected and envFrom would resolve nothing.
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: a.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, s.Client, sec, func() error {
		sec.Type = corev1.SecretTypeOpaque
		sec.Data = envBytes(data)
		return controllerutil.SetControllerReference(a, sec, s.Client.Scheme())
	})
	return err
}

// compile-time guards: the Service satisfies the kernel's reader seams apps'
// GraphQL nests env vars + secret files through.
var (
	_ core.EnvVarReader     = (*Service)(nil)
	_ core.SecretFileReader = (*Service)(nil)
)

// ListEnvVarNames returns only the NAMES of a service's env vars, the store's
// and the manifest's, sorted — the Blueprint generator's seam (w8/m22):
// generated manifests emit sync:false name-only entries, so values must never
// leave this package for that path, and no referenced Secret is read for it.
// MCP list_environment_variables answers these names too (w5/205). A scoped
// API key needs EnvVarKeys' grant for them (w36/m921).
func (s *Service) ListEnvVarNames(ctx context.Context, service string) ([]string, error) {
	vars, _, err := s.listEnvVars(ctx, service, false)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(vars))
	for _, v := range vars {
		names = append(names, v.Key)
	}
	return names, nil
}
