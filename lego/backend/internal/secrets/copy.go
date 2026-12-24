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
	"maps"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvCopier writes a service's Blueprint copies of its siblings' generated
// values into its env store (w1/m175), and of values the apply read itself
// from what a source runs with (w4/m742).
type EnvCopier interface {
	CopiedEnvValues(ctx context.Context, copies []core.EnvVarCopy) (map[string]string, error)
	WriteEnvCopies(ctx context.Context, to string, values map[string]string, seeds core.EnvSeeds, companion ...core.EnvCopyApply) error
}

type envCopier struct{ service *Service }

// NewEnvCopier wraps Service for apps.Service wiring.
func NewEnvCopier(service *Service) EnvCopier {
	return envCopier{service: service}
}

// CopiedEnvValues reads each copy's source value, keyed by the receiver's
// key, and writes nothing. A missing optional source is left out.
func (c envCopier) CopiedEnvValues(ctx context.Context, copies []core.EnvVarCopy) (map[string]string, error) {
	values := make(map[string]string, len(copies))
	for _, want := range copies {
		source, _, err := c.service.envVarValue(ctx, want.From, want.FromKey)
		if want.Optional && errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		values[want.ToKey] = source.Value
	}
	return values, nil
}

// WriteEnvCopies merges the resolved values with the receiver's environment,
// and the seeds the same sync gives it, in one store write and one release
// patch.
func (c envCopier) WriteEnvCopies(ctx context.Context, to string, values map[string]string, seeds core.EnvSeeds, companion ...core.EnvCopyApply) error {
	if len(values)+len(seeds.Literals)+len(seeds.Generated) == 0 {
		return applyCompanionAlone(companion)
	}
	s, verb := c.service, core.AuditVerbSetEnvVars
	if len(values) == 0 {
		verb = core.AuditVerbSeedEnvVars
	}
	a, ctx, service, err := s.scopeAs(core.WithDeferredAllowedWriteAudit(ctx), verb, core.RelCanCreate, to)
	if err != nil {
		return err
	}
	// Seeds alone ask a scoped key for no more than SeedEnvVars does.
	if len(values) > 0 {
		if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
			return err
		}
	}
	return s.writeBlueprintEnv(ctx, a, service, blueprintEnvWrite{verb: verb, seeds: seeds, copies: values}, companion)
}

// applyCompanionAlone runs the sync's change of a service whose environment
// the sync leaves as it is.
func applyCompanionAlone(companion []core.EnvCopyApply) error {
	if len(companion) == 0 {
		return nil
	}
	_, err := companion[0](nil)
	return err
}

// blueprintEnvWrite is what a Blueprint sync writes into one service's env
// store: seeds, each only while the service has none of that name, and copies,
// which replace what the store holds.
type blueprintEnvWrite struct {
	verb   string // the audit verb that records it
	seeds  core.EnvSeeds
	copies map[string]string
}

// writeBlueprintEnv merges w into the service's environment in one store
// write, and releases it once, as the sync's own deploy: in the App patch of
// companion, the sync's change of the same service, or, when that changes
// nothing to deploy, in a patch of its own. A refusal of either half leaves
// both unwritten. With nothing new to store, companion runs alone.
func (s *Service) writeBlueprintEnv(ctx context.Context, a *appv1alpha1.App, service string, w blueprintEnvWrite, companion []core.EnvCopyApply) error {
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return err
	}
	keys := core.SortedKeys(w.copies)
	for _, key := range keys {
		if err := core.CheckEnvKey(key); err != nil {
			return err
		}
		if err := core.CheckEnvValue(key, w.copies[key]); err != nil {
			return err
		}
	}
	moved := specEnvNamed(a, keys...)
	if err := s.resolveManifestRefs(ctx, a, moved); err != nil {
		return err
	}
	// Match the plan's service-level names. Retained literals (including
	// empty ones) and references already supply a value. specEnv indexes
	// both without resolving a Secret or including linked groups.
	supplied := specEnv(a)
	var refused error
	env, write, err := s.updateMapCAS(ctx, envPath(service), func(current map[string]string) bool {
		var changed bool
		if changed, refused = seedEnv(current, supplied, w.seeds); refused != nil {
			return false
		}
		changed = changed || len(moved) != 0
		for key, value := range w.copies {
			old, ok := current[key]
			changed = changed || !ok || old != value
		}
		if !changed {
			return false
		}
		maps.Copy(current, w.copies)
		// The merged map must fit the aggregate quota: adding to an
		// already-large map is the amplification a per-key write is.
		refused = envMapWithinQuota(current)
		return refused == nil
	})
	if err != nil {
		return err
	}
	if refused != nil {
		return refused
	}
	// Seeds alone that are all present write nothing, the re-apply contract;
	// an unchanged copy still repairs a projection that is not the store's.
	unchanged := !write.changed && len(w.copies) == 0
	if !unchanged {
		if unchanged, err = s.nothingToProject(ctx, a, envProjection, write, env); err != nil {
			return err
		}
	}
	if unchanged {
		return applyCompanionAlone(companion)
	}
	original := a.DeepCopy()
	rollback := func(err error) error {
		return s.compensateEnvironment(ctx, envPatchTxn{service: service, originalApp: original, env: write}, err)
	}
	handled := false
	if len(companion) != 0 {
		handled, err = companion[0](func(next *appv1alpha1.App) error {
			if next.UID != original.UID {
				return core.ErrServiceReplaced
			}
			if err := s.projectEnv(ctx, next, env, committedAt(write.version)); err != nil {
				return err
			}
			dropSpecEnvNames(next, moved)
			return nil
		})
		if err != nil && !handled {
			return rollback(err)
		}
	}
	if !handled {
		if err := s.rollEnv(ctx, a, store.TriggerBlueprintSync, env, committedAt(write.version), movedEdit(moved)); err != nil {
			return rollback(err)
		}
	}
	s.RecordEnvVarWrite(ctx, a, w.verb, envChanges(write, moved, env), false)
	return err
}
