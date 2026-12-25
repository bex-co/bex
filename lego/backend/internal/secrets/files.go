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

package secrets

import (
	"context"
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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// files.go is the per-service secret-files half of the feature (Render's
// /v1/services/{id}/secret-files): named files whose contents live in OpenBao and
// are materialized into a per-app "<name>-files" Secret the operator projects into
// a read-only /etc/secrets volume (one file per name). Same store, same
// materialize-then-roll mechanism as env vars — the file's mount path is
// /etc/secrets/<name>. Values (contents) are gated + leak-disciplined exactly like
// env-var values.

// SecretFileView is Render's secret-file wire object, returned by the single-file
// GET/PUT and the replace-all PUT. content is always present — Render's schema
// requires it, and an empty file's "" is its real content (w8/073). Lists use
// SecretFileName instead, mirroring env-vars' keys-first "Show secret" discipline.
type SecretFileView struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	// ContentSet records that a write sent a content, "" included; a JSON null
	// is not one (core.UnmarshalPresence). Responses always carry content, so
	// this only gates writes.
	ContentSet bool `json:"-"`
}

func (v *SecretFileView) UnmarshalJSON(data []byte) error {
	type wire SecretFileView
	var decoded wire
	set, err := core.UnmarshalPresence(data, &decoded, "content")
	if err != nil {
		return err
	}
	*v = SecretFileView(decoded)
	v.ContentSet = set
	return nil
}

// SecretFileName is a secret-file list item: the name only, never the contents.
type SecretFileName struct {
	Name string `json:"name"`
}

// filesPath is a service's secret-files map key in the store.
func filesPath(service string) string { return "services/" + service + "/files" }

// filesSecretName is the per-app projection Secret the operator mounts at /etc/secrets.
func filesSecretName(service string) string { return service + "-files" }

// ListSecretFiles returns a service's secret-file names, sorted (Render's GET
// .../secret-files). Names only — contents are fetched per file. Sensitive read.
func (s *Service) ListSecretFiles(ctx context.Context, service string) ([]SecretFileName, error) {
	_, ctx, service, err := s.scope(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return nil, err
	}
	files, err := s.readMap(ctx, filesPath(service))
	if err != nil {
		return nil, err
	}
	names := make([]SecretFileName, 0, len(files))
	for name := range files {
		names = append(names, SecretFileName{Name: name})
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	return names, nil
}

// AuditVerbListSecretFilesPage is the audit verb of a paged secret-file names
// list on every surface: the names read records "secrets.ListSecretFiles",
// the verb ListSecretFiles derives, so the paged list cannot drift from it.
const AuditVerbListSecretFilesPage = "secrets.ListSecretFiles"

// ListSecretFilesPage returns a stable keyset page of a service's secret-file
// names, the env-vars pattern (ListEnvVarsPage) applied to the sibling route.
// after is the prior page's item cursor (the file name), stable across
// interleaved writes because ListSecretFiles returns a name-sorted slice.
// Paging policy: see applyPageLimits.
func (s *Service) ListSecretFilesPage(ctx context.Context, service, after string, limit int) ([]SecretFileName, error) {
	sctx, _, storeName, err := s.authorizeEnvPage(ctx, AuditVerbListSecretFilesPage, service)
	if err != nil {
		return nil, err
	}
	return s.listSecretFilesPageFetched(sctx, storeName, after, limit, false)
}

// listSecretFilesPageFetched is ListSecretFilesPage for a caller the adapter
// already authorized (authorizeEnvPage): it reads the names without another
// audit row, exactly as ListSecretFiles would past its own check. bare is
// listEnvVarsPageFetched's: a GraphQL or MCP caller's cursor must name a file.
func (s *Service) listSecretFilesPageFetched(ctx context.Context, storeName, after string, limit int, bare bool) ([]SecretFileName, error) {
	files, err := s.readMap(ctx, filesPath(storeName))
	if err != nil {
		return nil, err
	}
	names := make([]SecretFileName, 0, len(files))
	for name := range files {
		names = append(names, SecretFileName{Name: name})
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	byName := func(f SecretFileName) string { return f.Name }
	if bare {
		if err := core.CheckBareCursor(after, core.NamesRow(names, byName)); err != nil {
			return nil, err
		}
	}
	return applyPageLimits(names, after, limit, byName)
}

// ListSecretFilesWithContentPage is Render's GET .../secret-files page: its
// schema requires `content` on every file (w8/182), so the REST list reveals them
// where the dashboard's names-first list (ListSecretFiles) does not. The same
// can_view_sensitive authorization the names list takes, re-asserted uncached as
// every content reveal is.
func (s *Service) ListSecretFilesWithContentPage(ctx context.Context, service, after string, limit int) ([]SecretFileView, error) {
	a, ctx, service, err := s.scope(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return nil, err
	}
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return nil, err
	}
	files, err := s.readMap(ctx, filesPath(service))
	if err != nil {
		return nil, err
	}
	views := make([]SecretFileView, 0, len(files))
	for _, name := range core.SortedKeys(files) {
		views = append(views, SecretFileView{Name: name, Content: files[name]})
	}
	return applyPageLimits(views, after, limit, func(f SecretFileView) string { return f.Name })
}

// GetSecretFile returns one file's name + content (Render's GET
// .../secret-files/{name}). Unknown service or file => core.ErrNotFound. Sensitive.
func (s *Service) GetSecretFile(ctx context.Context, service, name string) (SecretFileView, error) {
	a, ctx, service, err := s.scope(ctx, core.RelCanViewSensitive, service)
	if err != nil {
		return SecretFileView{}, err
	}
	// codex round-8 #8: secret-file content is a reveal — re-assert uncached so
	// a revocation inside PositiveTTL cannot surface one last file body.
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return SecretFileView{}, err
	}
	files, err := s.readMap(ctx, filesPath(service))
	if err != nil {
		return SecretFileView{}, err
	}
	content, ok := files[name]
	if !ok {
		return SecretFileView{}, core.NotFound("secret file")
	}
	return SecretFileView{Name: name, Content: content}, nil
}

// authorizeSetSecretFile is SetSecretFile's head for the REST and
// GraphQL adapters, which must judge the content's presence before
// calling the verb: it runs the verb's own checks in its own order
// (unstaged-rollout grant, scopeForWrite's can_create authorization,
// build-source env-write class) in the caller's staged or unstaged
// context, so an unauthorized caller reads the authz refusal, never a
// 400 naming the missing content. scopeForWrite's deferred audit keeps
// an allowed head silent — the verb records the one row — while a
// denial is written at once under the verb's own name.
func (s *Service) authorizeSetSecretFile(ctx context.Context, service string) error {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return err
	}
	ctx = core.WithAuditVerb(ctx, core.AuditVerbSetSecretFile)
	a, ctx, _, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return err
	}
	if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
		return err
	}
	return core.CheckBuildSourceEnvWrite(a)
}

// SetSecretFile adds or updates one secret file (Render's PUT
// .../secret-files/{name}, body {content}), merging into the existing set. Returns
// the file's name (content echoed). Manage-scope verb; the pods roll to pick up
// the change.
func (s *Service) SetSecretFile(ctx context.Context, service, name, content string) (SecretFileView, error) {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return SecretFileView{}, err
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return SecretFileView{}, err
	}
	if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
		return SecretFileView{}, err
	}
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return SecretFileView{}, err
	}
	name = strings.TrimSpace(name)
	if err := core.CheckSecretFileName(name); err != nil {
		// Name only in the error — never the content.
		return SecretFileView{}, err
	}
	// codex-security round-19 #7: CAS through updateMapCAS (like SetEnvVar)
	// instead of a bare readMap+storeMap — a concurrent writer's whole-map
	// replacement between the read and this write could otherwise be silently
	// discarded (lost update).
	var quota error
	files, filesWrite, err := s.updateMapCAS(ctx, filesPath(service), func(current map[string]string) bool {
		if v, ok := current[name]; ok && v == content {
			return false // no change
		}
		current[name] = content
		// Round-11 #6: bound the aggregate map before the source-of-truth write so
		// a tenant cannot grow it without limit (and so a passing map can always
		// materialize under Kubernetes' 1 MiB Secret ceiling). Re-checked against
		// the fresh map on every CAS retry, matching SetEnvVar.
		if err := filesMapWithinQuota(current); err != nil {
			quota = err
			return false
		}
		return true
	})
	if err != nil {
		return SecretFileView{}, err
	}
	if quota != nil {
		return SecretFileView{}, quota
	}
	unchanged, err := s.nothingToProject(ctx, a, filesProjection, filesWrite, files)
	if err != nil {
		return SecretFileView{}, err
	}
	if unchanged {
		return SecretFileView{Name: name, Content: content}, nil
	}
	original := a.DeepCopy()
	if err := s.materializeFiles(ctx, a, files, committedAt(filesWrite.version)); err != nil {
		return SecretFileView{}, s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, files: filesWrite}, err)
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetSecretFile)
	return SecretFileView{Name: name, Content: content}, nil
}

// SetSecretFiles replaces a service's whole secret-file set (Render's PUT
// .../secret-files, w8/063): files not named are removed. Every name is
// validated and the replacement map must fit the aggregate quota before
// anything is written, so a bad entry cannot partially apply. Returns the new
// set, name-sorted, contents echoed as the per-file PUT does. Manage-scope verb.
func (s *Service) SetSecretFiles(ctx context.Context, service string, in []SecretFileView) ([]SecretFileView, error) {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return nil, err
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return nil, err
	}
	if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
		return nil, err
	}
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return nil, err
	}
	named := make(map[string]bool, len(in))
	files := make([]core.SecretFile, 0, len(in))
	for _, f := range in {
		name := strings.TrimSpace(f.Name)
		if named[name] {
			return nil, fmt.Errorf("%w: secret file %q is named twice", core.ErrBadRequest, name)
		}
		named[name] = true
		// Render's schema requires content on each replace-all item: an item
		// without one is refused, never stored as an empty file, as the sparse
		// patch already does (w33/m803). A non-empty Content counts as sent
		// without wire presence, so Go-constructed inputs keep working.
		if !f.ContentSet && f.Content == "" {
			return nil, core.InvalidSecretFileContentInput(f.Name)
		}
		files = append(files, core.SecretFile{Name: f.Name, Content: f.Content})
	}
	next, err := s.createFiles(files)
	if err != nil {
		return nil, err
	}
	stored, filesWrite, err := s.updateMapCAS(ctx, filesPath(service), func(current map[string]string) bool {
		if maps.Equal(current, next) {
			return false
		}
		clear(current)
		maps.Copy(current, next)
		return true
	})
	if err != nil {
		return nil, err
	}
	out := make([]SecretFileView, 0, len(next))
	for _, name := range core.SortedKeys(next) {
		out = append(out, SecretFileView{Name: name, Content: next[name]})
	}
	unchanged, err := s.nothingToProject(ctx, a, filesProjection, filesWrite, stored)
	if err != nil {
		return nil, err
	}
	if unchanged {
		return out, nil
	}
	original := a.DeepCopy()
	if err := s.materializeFiles(ctx, a, stored, committedAt(filesWrite.version)); err != nil {
		return nil, s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, files: filesWrite}, err)
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetSecretFiles)
	return out, nil
}

// SeedSecretFiles persists the official CLI's create-time secretFiles payload
// in one write and materializes the service's files Secret. All names are
// validated before any mutation, so one bad entry cannot partially seed the
// request. Existing values are merged for idempotent/retry-safe behavior.
func (s *Service) SeedSecretFiles(ctx context.Context, service string, initial []core.SecretFile) error {
	a, ctx, service, err := s.scope(ctx, core.RelCanCreate, service)
	if err != nil {
		return err
	}
	if len(initial) == 0 {
		return nil
	}
	for i := range initial {
		initial[i].Name = strings.TrimSpace(initial[i].Name)
		if err := core.CheckSecretFileNameAt(i, initial[i].Name); err != nil {
			return err
		}
	}
	// codex-security round-19 #7: CAS through updateMapCAS instead of a bare
	// readMap+storeMap, so a concurrent Set/DeleteSecretFile between the read
	// and this write can't be clobbered.
	var quota error
	files, filesWrite, err := s.updateMapCAS(ctx, filesPath(service), func(current map[string]string) bool {
		for _, f := range initial {
			current[f.Name] = f.Content
		}
		if err := filesMapWithinQuota(current); err != nil {
			quota = err
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	if quota != nil {
		return quota
	}
	original := a.DeepCopy()
	if err := s.materializeFiles(ctx, a, files, committedAt(filesWrite.version)); err != nil {
		return s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, files: filesWrite}, err)
	}
	return nil
}

// prepareSecretFiles persists and materializes create-time files before the App
// CR exists, then points the App spec at that projection. That ordering is what
// guarantees the operator's first Deployment already mounts /etc/secrets; a
// post-create patch could lose the race with the first reconciliation. The
// ownerless-then-adopt mechanics live in prepareProjection.
func (s *Service) prepareSecretFiles(ctx context.Context, service string, a *appv1alpha1.App, initial []core.SecretFile) error {
	if len(initial) == 0 {
		return nil
	}
	files, err := s.createFiles(initial)
	if err != nil {
		return err
	}
	ctx, service = scopeApp(ctx, a, service)
	if err := s.prepareProjection(ctx, a, filesProjection, filesPath(service), files); err != nil {
		return err
	}
	a.Spec.FilesFromSecrets = core.AddString(a.Spec.FilesFromSecrets, filesSecretName(a.Name))
	return nil
}

// prepareProjection is the write tail both create-time prepare phases share:
// the projection Secret, then the map into the store (source of truth). A
// failure after the Secret is claimed removes both, so a failed prepare leaves
// nothing behind.
//
// The Secret comes first because creating it is the claim on the name. A
// create refused because another holds the name never touches the store map
// at path, which is the holder's; it used to overwrite and then delete it
// (w5/134).
//
// The Secret is deliberately OWNERLESS for this prepare window because
// Kubernetes has not assigned the App UID yet; adoptPreparedSecret restores
// normal owner-reference garbage collection once the App create succeeds. The
// caller points the App spec at the Secret afterward — that reference is what
// tells the commit phase which legs actually ran.
func (s *Service) prepareProjection(ctx context.Context, a *appv1alpha1.App, kind projectionKind, path string, values map[string]string) error {
	sec := &corev1.Secret{
		// The pod consumes this Secret (envFrom for env vars, a projected volume
		// for files) and later owns it, so it MUST share the App's namespace — the
		// per-tenant `<ws>` namespace under ADR043. A cross-namespace owner ref
		// would also be garbage-collected.
		ObjectMeta: metav1.ObjectMeta{Name: kind.secretName(a.Name), Namespace: a.Namespace},
		Type:       corev1.SecretTypeOpaque,
		Data:       envBytes(values),
	}
	setPreparedAt(sec, s.Now())
	if err := s.createPreparedSecret(ctx, a, kind, sec); err != nil {
		return err
	}
	// The map replaces whatever a purge left at path, and the version this
	// write commits is the revision its Secret carries (w5/m127).
	_, write, err := s.updateMapCAS(ctx, path, func(current map[string]string) bool {
		clear(current)
		maps.Copy(current, values)
		return true
	})
	if _, versioned := s.Store.(core.VersionedSecretKV); versioned && err == nil {
		err = s.stampPreparedRevision(ctx, sec, kind, committedAt(write.version))
	}
	if err != nil {
		rollbackCtx, cancel := compensationContext(ctx)
		defer cancel()
		if undoErr := s.abortProjection(rollbackCtx, a, sec.Name, path); undoErr != nil {
			return core.HideCause(err, fmt.Errorf("roll back the prepared %s: %w", sec.Name, undoErr))
		}
		return err
	}
	return nil
}

// stampPreparedRevision records on the claimed Secret the store revision its
// data now projects. The patch carries only that annotation, under the claim's
// resourceVersion: a Secret changed since the claim is no longer this create's
// to stamp.
func (s *Service) stampPreparedRevision(ctx context.Context, claimed *corev1.Secret, kind projectionKind, revision sourceRevision) error {
	stamp := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: claimed.Name, Namespace: claimed.Namespace, ResourceVersion: claimed.ResourceVersion}}
	unstamped := stamp.DeepCopy()
	setProjectedRevision(stamp, kind, revision)
	return s.Client.Patch(ctx, stamp, client.MergeFromWithOptions(unstamped, client.MergeFromWithOptimisticLock{}))
}

// compensationContext bounds the writes that undo part of a failed create or
// environment save, and a store write whose outcome that undo needs (PutCAS).
// It outlives the request's cancellation and deadline, so a client gone midway,
// or a request out of time, cannot strand what was already written.
func compensationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

// errSecretNameHeld refuses a create whose projection Secret is still held:
// by a live App, a create in progress, or a deleted one's Secret still going.
var errSecretNameHeld = fmt.Errorf("%w: a service of this name is still being created or deleted; retry shortly", core.ErrConflict)

// claimRetries bounds createPreparedSecret's re-reads of a Secret that keeps
// changing under its claim.
const claimRetries = 3

// createPreparedSecret creates sec, ownerless, for a's create. A vacated
// Secret — a deleted namesake's that garbage collection has not reached, or a
// preparation its create abandoned — is taken over and left ownerless as a
// fresh one would be, until adoptPreparedSecret makes the new App its
// controller: the create-time half of w5/118's takeover (w5/128, w5/135). Any
// other holder refuses the create with errSecretNameHeld.
func (s *Service) createPreparedSecret(ctx context.Context, a *appv1alpha1.App, kind projectionKind, sec *corev1.Secret) error {
	for attempt := 0; attempt <= claimRetries; attempt++ {
		err := s.Client.Create(ctx, sec)
		if !apierrors.IsAlreadyExists(err) {
			return err
		}
		held := &corev1.Secret{}
		if err := s.Client.Get(ctx, client.ObjectKeyFromObject(sec), held); apierrors.IsNotFound(err) {
			continue // collected since the create
		} else if err != nil {
			return err
		}
		if held.DeletionTimestamp != nil {
			return errSecretNameHeld // it would vanish under the takeover
		}
		vacated, err := s.vacated(ctx, a, kind, held)
		if err != nil {
			return err
		}
		if !vacated {
			return errSecretNameHeld
		}
		held.OwnerReferences = nil
		held.Labels = sec.Labels
		held.Annotations = sec.Annotations // the claim's date; the store write stamps its revision
		held.Data = sec.Data
		err = s.Client.Update(ctx, held)
		if apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
			continue
		}
		if err == nil {
			held.DeepCopyInto(sec) // the claim is now the taken-over Secret
		}
		return err
	}
	return errSecretNameHeld
}

// adoptPreparedSecret restores owner-reference garbage collection on one
// prepared Secret once Kubernetes has assigned the App its UID.
func (s *Service) adoptPreparedSecret(ctx context.Context, a *appv1alpha1.App, name string) error {
	sec := &corev1.Secret{}
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: name}, sec); err != nil {
		return err
	}
	if err := controllerutil.SetControllerReference(a, sec, s.Client.Scheme()); err != nil {
		return err
	}
	delete(sec.Annotations, preparedAtAnnotation)
	return s.Client.Update(ctx, sec)
}

// abortProjection removes both halves of one prepared leg. Each operation is
// idempotent, so callers can use it after any failed phase.
func (s *Service) abortProjection(ctx context.Context, a *appv1alpha1.App, name, path string) error {
	// Both halves are always attempted (w4/404): a failing retireMap must not
	// strand the claim Secret, which would hold the service's name for the
	// whole preparation window after a create that already failed. A map
	// left behind is replaced wholesale by the next create's updateMapCAS.
	return errors.Join(s.retireMap(ctx, path), s.deleteSecret(ctx, a.Namespace, name))
}

func (s *Service) commitSecretFiles(ctx context.Context, _ string, a *appv1alpha1.App) error {
	if s.Store == nil {
		return core.ErrSecretsUnavailable
	}
	return s.adoptPreparedSecret(ctx, a, filesSecretName(a.Name))
}

func (s *Service) abortSecretFiles(ctx context.Context, service string, a *appv1alpha1.App) error {
	if s.Store == nil {
		return core.ErrSecretsUnavailable
	}
	ctx, service = scopeApp(ctx, a, service)
	return s.abortProjection(ctx, a, filesSecretName(a.Name), filesPath(service))
}

// prepareCreateEnvVars is the env-var twin of prepareSecretFiles (w6/m45): a
// create request's literal env vars land in the mutable env store, and their
// projection Secret is written and referenced from the spec, BEFORE the App CR
// exists — so the operator's first Deployment already carries them and the
// Environment tab / envVars API see them the moment create returns. Seeding
// them post-create instead would both race the first reconcile and roll the
// pods a second time.
func (s *Service) prepareCreateEnvVars(ctx context.Context, service string, a *appv1alpha1.App, env map[string]string) error {
	if len(env) == 0 {
		return nil
	}
	if err := s.checkCreateEnv(env); err != nil {
		return err
	}
	ctx, service = scopeApp(ctx, a, service)
	if err := s.prepareProjection(ctx, a, envProjection, envPath(service), env); err != nil {
		return err
	}
	a.Spec.EnvFromSecret = envSecretName(a.Name)
	return nil
}

// createFiles is every refusal prepareSecretFiles makes before it writes,
// returning the files keyed by name.
func (s *Service) createFiles(initial []core.SecretFile) (map[string]string, error) {
	if s.Store == nil {
		return nil, core.ErrSecretsUnavailable
	}
	files := make(map[string]string, len(initial))
	for i, f := range initial {
		name := strings.TrimSpace(f.Name)
		if err := core.CheckSecretFileNameAt(i, name); err != nil {
			return nil, err
		}
		files[name] = f.Content
	}
	return files, filesMapWithinQuota(files)
}

// checkCreateEnv is every refusal prepareCreateEnvVars makes before it writes.
func (s *Service) checkCreateEnv(env map[string]string) error {
	if s.Store == nil {
		return core.ErrSecretsUnavailable
	}
	for _, key := range core.SortedKeys(env) {
		if err := core.CheckEnvKey(key); err != nil {
			// Names only in the error — never the value (docs/ADR013-secrets.md).
			return err
		}
	}
	return envMapWithinQuota(env)
}

func (s *Service) abortCreateEnvVars(ctx context.Context, service string, a *appv1alpha1.App) error {
	if s.Store == nil {
		return core.ErrSecretsUnavailable
	}
	ctx, service = scopeApp(ctx, a, service)
	return s.abortProjection(ctx, a, envSecretName(a.Name), envPath(service))
}

// CreateSecretsSeeder is the apps feature's create-time transaction seam: the
// secret files AND literal env vars a new service is born with, written before
// the App CR so its very first pod already carries them. The implementation is
// intentionally a small adapter rather than exported methods on Service: these
// phases run only after apps.Create has performed the resource authorization
// and are not independent API verbs.
type CreateSecretsSeeder interface {
	CheckCreateSecrets([]core.SecretFile, map[string]string) error
	PrepareCreateSecrets(context.Context, string, *appv1alpha1.App, []core.SecretFile, map[string]string) error
	CommitCreateSecrets(context.Context, string, *appv1alpha1.App) error
	AbortCreateSecrets(context.Context, string, *appv1alpha1.App) error
}

type createSecretsSeeder struct{ service *Service }

// CheckCreateSecrets is PrepareCreateSecrets' refusals without its writes —
// what a create's plan meets before its first write (w5/m116).
func (s createSecretsSeeder) CheckCreateSecrets(files []core.SecretFile, env map[string]string) error {
	if len(files) > 0 {
		if _, err := s.service.createFiles(files); err != nil {
			return err
		}
	}
	if len(env) > 0 {
		return s.service.checkCreateEnv(env)
	}
	return nil
}

// PrepareCreateSecrets runs both legs. A leg the create does not seed writes
// nothing, but first releases any leftover at its name (releaseUnseededLegs), a
// create seeding neither leg included. A failed prepare leaves nothing behind:
// an env leg that fails removes the files leg before it.
func (s createSecretsSeeder) PrepareCreateSecrets(ctx context.Context, service string, a *appv1alpha1.App, files []core.SecretFile, env map[string]string) error {
	if err := s.service.releaseUnseededLegs(ctx, service, a, len(files) == 0, len(env) == 0); err != nil {
		return err
	}
	if err := s.service.prepareSecretFiles(ctx, service, a, files); err != nil {
		return err
	}
	if err := s.service.prepareCreateEnvVars(ctx, service, a, env); err != nil {
		abortCtx, cancel := compensationContext(ctx)
		defer cancel()
		if abortErr := s.AbortCreateSecrets(abortCtx, service, a); abortErr != nil {
			return core.HideCause(err, fmt.Errorf("abort create secrets: %w", abortErr))
		}
		return err
	}
	return nil
}

// releaseUnseededLegs claims, then at once releases, each leg a create does
// not seed whose Secret exists: the claim prepareProjection makes, so it takes
// over a crashed create's abandoned preparation or a deleted namesake's Secret
// and refuses one anybody still holds, as a seeded leg does. The release
// removes the store map, then the Secret, so the new service inherits neither
// the leftover's keys nor its revision (w5/148).
func (s *Service) releaseUnseededLegs(ctx context.Context, service string, a *appv1alpha1.App, files, env bool) error {
	if s.Store == nil {
		return nil
	}
	ctx, service = scopeApp(ctx, a, service)
	for _, leg := range []struct {
		unseeded bool
		kind     projectionKind
		path     string
	}{{files, filesProjection, filesPath(service)}, {env, envProjection, envPath(service)}} {
		if !leg.unseeded {
			continue
		}
		name := leg.kind.secretName(a.Name)
		if err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: name}, &corev1.Secret{}); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		claim := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: a.Namespace}}
		setPreparedAt(claim, s.Now())
		if err := s.createPreparedSecret(ctx, a, leg.kind, claim); err != nil {
			return err
		}
		// Detached like a failed prepare's rollback: a client gone after the
		// claim must not leave the name held for the whole preparation window.
		releaseCtx, cancel := compensationContext(ctx)
		err := s.abortProjection(releaseCtx, a, name, leg.path)
		cancel()
		if err != nil {
			return err
		}
	}
	return nil
}

// CommitCreateSecrets adopts exactly the projections prepare actually wrote —
// identified by the spec references it set, so a create with only one of the
// two legs never looks for a Secret that was never prepared.
func (s createSecretsSeeder) CommitCreateSecrets(ctx context.Context, service string, a *appv1alpha1.App) error {
	files, env := preparedLegs(a)
	var errs []error
	if files {
		errs = append(errs, s.service.commitSecretFiles(ctx, service, a))
	}
	if env {
		errs = append(errs, s.service.adoptPreparedSecret(ctx, a, envSecretName(a.Name)))
	}
	return errors.Join(errs...)
}

// preparedLegs reports which legs PrepareCreateSecrets wrote: each sets its
// spec reference only once both its store map and its Secret are written.
func preparedLegs(a *appv1alpha1.App) (files, env bool) {
	return slices.Contains(a.Spec.FilesFromSecrets, filesSecretName(a.Name)), a.Spec.EnvFromSecret == envSecretName(a.Name)
}

// AbortCreateSecrets removes the legs PrepareCreateSecrets wrote (preparedLegs).
// A leg it never wrote is left alone: its Secret name may be a namesake's
// (w5/128). Each removal is idempotent, so it is safe after any failed phase.
func (s createSecretsSeeder) AbortCreateSecrets(ctx context.Context, service string, a *appv1alpha1.App) error {
	files, env := preparedLegs(a)
	var errs []error
	if files {
		errs = append(errs, s.service.abortSecretFiles(ctx, service, a))
	}
	if env {
		errs = append(errs, s.service.abortCreateEnvVars(ctx, service, a))
	}
	return errors.Join(errs...)
}

// NewCreateSecretsSeeder wraps Service for apps.Service wiring.
func NewCreateSecretsSeeder(service *Service) CreateSecretsSeeder {
	return createSecretsSeeder{service: service}
}

// DeleteSecretFile removes one file (Render's DELETE .../secret-files/{name}),
// re-projecting the reduced set. Unknown file => core.NotFound("secret file"), after the service authorized (w4/154),
// and, as for a variable, it changes nothing unless the derived Secret still carries the file (w21/109).
func (s *Service) DeleteSecretFile(ctx context.Context, service, name string) error {
	if err := s.requireUnstagedRolloutKeyGrant(ctx, nil); err != nil {
		return err
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return err
	}
	if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
		return err
	}
	nameFound, err := s.deleteMapKeyAfterProjection(ctx, a, filesProjection, filesPath(service), name, false, func(current map[string]string, revision sourceRevision) error {
		return s.materializeFiles(ctx, a, admissible(current, core.ValidSecretFileName), revision)
	})
	if err != nil {
		return err
	}
	if !nameFound {
		return core.NotFound("secret file")
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbDeleteSecretFile)
	return nil
}

// --- core.SecretFileReader: the seam apps' GraphQL uses to nest secret files ----

// SecretFileNames lists a service's secret-file names only (content empty), the
// dashboard shape (`service{ secretFileNames{ id name } }`). id == name. Under
// the same key grant as SecretFileContent, checked before any store read
// (w36/m921).
func (s *Service) SecretFileNames(ctx context.Context, service string) ([]core.SecretFile, error) {
	if err := s.RequireKeyGrant(ctx, envValueKeyGrant(service)); err != nil {
		return nil, err
	}
	files, err := s.ListSecretFiles(ctx, service)
	if err != nil {
		return nil, err
	}
	out := make([]core.SecretFile, 0, len(files))
	for _, f := range files {
		out = append(out, core.SecretFile{ID: f.Name, Name: f.Name})
	}
	return out, nil
}

// SecretFileContent reads one file's content (the dashboard's "Show contents"),
// under the same key grant as EnvVarValue.
func (s *Service) SecretFileContent(ctx context.Context, service, name string) (core.SecretFile, error) {
	if err := s.RequireKeyGrant(ctx, envValueKeyGrant(service)); err != nil {
		return core.SecretFile{}, err
	}
	f, err := s.GetSecretFile(ctx, service, name)
	if err != nil {
		return core.SecretFile{}, err
	}
	return core.SecretFile{ID: f.Name, Name: f.Name, Content: f.Content}, nil
}

// materializeFiles projects a service's secret files into its <service>-files
// Secret and ensures the App mounts it, rolling the pods. When the set empties the
// reference is removed, so no empty /etc/secrets mount lingers, while the emptied
// Secret stays as the record of its revision (w5/106). The operator merges this
// Secret with any linked env-group file Secrets into the single /etc/secrets
// projected volume (docs/ADR013-secrets.md).
func (s *Service) materializeFiles(ctx context.Context, a *appv1alpha1.App, files map[string]string, revision sourceRevision) error {
	if stagedWrite(ctx) {
		return s.stageFilesWrite(ctx, a, files, revision)
	}
	return s.rollApp(ctx, a, func(a *appv1alpha1.App) error {
		if err := s.projectFiles(ctx, a, files, revision); err != nil {
			return err
		}
		s.bumpRestart(a)
		return nil
	})
}

// projectFiles updates the derived Kubernetes Secret and App reference without
// changing restartedAt or persisting the App. It is the no-roll primitive used
// by PatchEnvironment; materializeFiles layers the legacy immediate rollout on
// top for existing clients.
func (s *Service) projectFiles(ctx context.Context, a *appv1alpha1.App, files map[string]string, revision sourceRevision) error {
	name := filesSecretName(a.Name)
	projection, err := s.projectSource(ctx, a, filesProjection, files, revision)
	if err != nil {
		return err
	}
	// The mount follows the Secret. A projection a later write superseded
	// mounts it only if that write left files there, and leaves a removal to
	// that write, so a late write never remounts a map a delete emptied since
	// (w5/106).
	switch {
	case projection.HoldsData:
		a.Spec.FilesFromSecrets = core.AddString(a.Spec.FilesFromSecrets, name)
	case !projection.Superseded:
		a.Spec.FilesFromSecrets = removeString(a.Spec.FilesFromSecrets, name)
		// Nor may a save-only write's staged mount bring it back next release.
		if a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] == name {
			delete(a.Annotations, appv1alpha1.PendingFilesSecretAnnotation)
		}
	}
	return nil
}

// deleteSecret removes a prepared projection Secret by name in namespace
// (idempotent — absence is fine), for a create that aborted before its App
// existed. namespace is the App's namespace, the per-tenant `<ws>` namespace
// under ADR043; callers pass a.Namespace.
func (s *Service) deleteSecret(ctx context.Context, namespace, name string) error {
	sec := &corev1.Secret{}
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, sec); err != nil {
		if client.IgnoreNotFound(err) == nil {
			return nil
		}
		return err
	}
	if err := s.Client.Delete(ctx, sec); err != nil {
		return client.IgnoreNotFound(err)
	}
	return nil
}

// removeString returns list without any occurrence of s.
func removeString(list []string, s string) []string {
	out := list[:0:0]
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}
