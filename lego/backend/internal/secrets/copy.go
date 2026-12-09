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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvCopier writes a service's Blueprint copies of its siblings' generated
// values into its env store (w1/m175), and of values the apply read itself
// from what a source runs with (w4/m742).
type EnvCopier interface {
	CopiedEnvValues(ctx context.Context, copies []core.EnvVarCopy) (map[string]string, error)
	WriteEnvCopies(ctx context.Context, to string, values map[string]string, companion ...core.EnvCopyApply) error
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

// WriteEnvCopies merges the resolved values with the receiver's environment
// in one store write and one release patch.
func (c envCopier) WriteEnvCopies(ctx context.Context, to string, values map[string]string, companion ...core.EnvCopyApply) error {
	if len(values) == 0 {
		if len(companion) != 0 {
			_, err := companion[0](nil)
			return err
		}
		return nil
	}
	s := c.service
	a, ctx, service, err := s.scopeAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbSetEnvVars, core.RelCanCreate, to)
	if err != nil {
		return err
	}
	if err := s.requireUnstagedRolloutKeyGrant(ctx, a); err != nil {
		return err
	}
	if err := core.CheckBuildSourceEnvWrite(a); err != nil {
		return err
	}
	keys := core.SortedKeys(values)
	for _, key := range keys {
		if err := core.CheckEnvKey(key); err != nil {
			return err
		}
		if err := core.CheckEnvValue(key, values[key]); err != nil {
			return err
		}
	}
	moved := specEnvNamed(a, keys...)
	if err := s.resolveManifestRefs(ctx, a, moved); err != nil {
		return err
	}
	var quota error
	env, write, err := s.updateMapCAS(ctx, envPath(service), func(current map[string]string) bool {
		changed := len(moved) != 0
		for key, value := range values {
			old, ok := current[key]
			changed = changed || !ok || old != value
		}
		if !changed {
			quota = nil
			return false
		}
		maps.Copy(current, values)
		quota = envMapWithinQuota(current)
		return quota == nil
	})
	if err != nil {
		return err
	}
	if quota != nil {
		return quota
	}
	unchanged, err := s.nothingToProject(ctx, a, envProjection, write, env)
	if err != nil {
		return err
	}
	if unchanged {
		if len(companion) != 0 {
			_, err = companion[0](nil)
		}
		return err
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
		if err := s.materializeEnvEditing(holdMoved(ctx, moved), a, env, committedAt(write.version), movedEdit(moved)); err != nil {
			return rollback(err)
		}
	}
	s.RecordEnvVarWrite(ctx, a, core.AuditVerbSetEnvVars, envChanges(write, moved, env), false)
	return err
}
