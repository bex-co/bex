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

package apps

import (
	"context"
	"errors"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Hold the plan lock only for the final plan read and App admission. If the
// plan changed during preparation, the normal create rollback removes the seeds.
func (s *Service) createAppWithAutoscalingGate(ctx context.Context, a *appv1alpha1.App) error {
	create := func(ctx context.Context) error { return serviceCountCap.CreateError(s.Client.Create(ctx, a)) }
	tenantID := a.Labels[core.LabelTenant]
	if !autoscalingOn(a.Spec.Autoscaling) || tenantID == "" {
		return create(ctx)
	}
	return core.WithTenantAdvisoryLock(ctx, s.Workspace, tenantID, func(ctx context.Context) error {
		if err := s.RequirePlanFeature(ctx, tenantID, core.FeatureAutoscaling); err != nil {
			return err
		}
		return create(ctx)
	})
}

// WorkspaceAutoscalingCleanup supplies the post-plan-change effect to the
// workspace service. Only that service calls it, after authorizing the plan
// change and under the tenant lock shared by writes that enable autoscaling.
func (s *Service) WorkspaceAutoscalingCleanup() func(context.Context, string) error {
	return s.disableWorkspaceAutoscaling
}

func (s *Service) disableWorkspaceAutoscaling(ctx context.Context, workspaceID string) error {
	if s.Client == nil {
		return nil
	}
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, workspaceID); err != nil {
		return fmt.Errorf("listing services: %w", err)
	}
	var failures []error
	for _, a := range core.ServiceApps(list.Items) {
		if _, err := s.disableAutoscaling(ctx, &a, false); err != nil {
			failures = append(failures, fmt.Errorf("service %q: %w", core.DisplayedAppName(&a), err))
		}
	}
	return errors.Join(failures...)
}

var errAutoscalingAlreadyOff = errors.New("no active autoscaling to disable")

func autoscalingNeedsDisable(spec appv1alpha1.AppSpec, clearIneligible bool) bool {
	return spec.Autoscaling != nil && (spec.Autoscaling.Enabled || (clearIneligible && !appv1alpha1.TypeSupportsScaling(spec.Type)))
}

// disableAutoscaling changes only the policy and its update timestamp. An
// optimistic patch and a fresh read on conflict let concurrent deletes and
// repeated downgrades converge without duplicate disable events. It returns the
// service as it is after that.
func (s *Service) disableAutoscaling(ctx context.Context, listed *appv1alpha1.App, clearIneligible bool) (*appv1alpha1.App, error) {
	if !autoscalingNeedsDisable(listed.Spec, clearIneligible) || !listed.DeletionTimestamp.IsZero() {
		return listed, nil
	}
	a := listed.DeepCopy()
	var from *appv1alpha1.AutoscalingSpec
	err := rollout.PatchAppLocked(ctx, s.Client, a, func(current *appv1alpha1.App) error {
		if current.Labels[core.LabelTenant] != listed.Labels[core.LabelTenant] ||
			!autoscalingNeedsDisable(current.Spec, clearIneligible) || !current.DeletionTimestamp.IsZero() {
			return errAutoscalingAlreadyOff
		}
		from = current.Spec.Autoscaling
		turnOffAutoscaling(&current.Spec)
		resourcemeta.Touch(current, s.Now())
		return nil
	})
	if errors.Is(err, errAutoscalingAlreadyOff) || apierrors.IsNotFound(err) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	if autoscalingOn(from) {
		s.RecordAutoscalingChanged(ctx, a, from, nil)
	}
	return a, nil
}
