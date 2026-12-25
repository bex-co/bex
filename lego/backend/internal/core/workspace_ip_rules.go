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

package core

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The workspace inbound-IP layer (w9/m388, docs/ADR032-environments.md §
// Workspace layer). Render's Scale and Enterprise workspaces set rules for an
// entire workspace on top of environment and service rules, and "an inbound IP
// must be allowed by each level's rules". bex stores a workspace's rules in
// its own row (workspace_ip_allow_lists) and projects them, CIDRs only, onto
// spec.workspaceIPAllowList of every eligible App, Database and KeyValue in the
// workspace, where the operator chains a third middleware (HTTP) or a third
// SNI check (Postgres, Key Value).
//
// A workspace with no row never set rules: no layer is projected, so nothing
// about an existing workspace changes, and reads show Render's seeded
// allow-all (DefaultEnvironmentAllowList). A saved empty list is deny-all, as
// on Render and for environments: it projects the DenyAllCIDR placeholder.

// WorkspaceIPRulesReader reads a workspace's stored inbound-IP rules. set is
// false when the workspace never saved any (no row). The composition root
// wires it from the control-plane store; nil (store off) means no workspace
// ever has a layer.
type WorkspaceIPRulesReader interface {
	WorkspaceIPAllowList(ctx context.Context, workspaceID string) (entries []IPAllowListEntry, set bool, err error)
}

// ReadWorkspaceIPLayer reads workspaceID's rules through rules and projects
// them onto the flat layer member CRs carry: nil when the workspace never set
// rules (no layer), else EnvironmentLayerCIDRs (an explicitly empty list
// projects the deny-all placeholder). A nil reader or an unscoped workspace
// has no layer. The control-plane projector calls it directly; feature
// services go through Base.WorkspaceIPLayer.
func ReadWorkspaceIPLayer(ctx context.Context, rules WorkspaceIPRulesReader, workspaceID string) ([]string, error) {
	if rules == nil || workspaceID == "" || workspaceID == DefaultTenant {
		return nil, nil
	}
	entries, set, err := rules.WorkspaceIPAllowList(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("reading workspace inbound IP rules: %w", err)
	}
	if !set {
		return nil, nil
	}
	return EnvironmentLayerCIDRs(entries), nil
}

// WorkspaceIPLayer is the workspace layer a resource created in workspaceID is
// born with. Every create path — services and static sites, Blueprint
// applies, Postgres create and recovery, Key Value create — stamps it where it
// stamps the environment layer, so a new resource never starts outside its
// workspace's rules. A context carrying WithWorkspaceIPLayer for the same
// workspace answers from it.
func (b *Base) WorkspaceIPLayer(ctx context.Context, workspaceID string) ([]string, error) {
	if memo, ok := ctx.Value(workspaceIPLayerKey{}).(workspaceIPLayerMemo); ok && memo.workspaceID == workspaceID {
		return memo.layer, nil
	}
	if b == nil {
		return nil, nil
	}
	return ReadWorkspaceIPLayer(ctx, b.WorkspaceIPRules, workspaceID)
}

type workspaceIPLayerKey struct{}

type workspaceIPLayerMemo struct {
	workspaceID string
	layer       []string
}

// WithWorkspaceIPLayer reads workspaceID's layer once and carries it on ctx,
// for a run of creates in one workspace (a Blueprint apply or preview) that
// would otherwise each read it.
func (b *Base) WithWorkspaceIPLayer(ctx context.Context, workspaceID string) (context.Context, error) {
	layer, err := b.WorkspaceIPLayer(ctx, workspaceID)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, workspaceIPLayerKey{}, workspaceIPLayerMemo{workspaceID: workspaceID, layer: layer}), nil
}

// workspaceIPLayer is resource's workspace inbound-IP layer, or nil for one
// that has none: only web services, static sites, Postgres and Key Value do.
func workspaceIPLayer(resource client.Object) *[]string {
	switch r := resource.(type) {
	case *appv1alpha1.App:
		if r.Spec.PubliclyRoutable() {
			return &r.Spec.WorkspaceIPAllowList
		}
	case *appv1alpha1.Database:
		return &r.Spec.WorkspaceIPAllowList
	case *appv1alpha1.KeyValue:
		return &r.Spec.WorkspaceIPAllowList
	}
	return nil
}

// EnforcesWorkspaceIPLayer reports whether resource admits what its workspace's
// layer admits. One that has no layer enforces every workspace's.
func EnforcesWorkspaceIPLayer(resource client.Object, layer []string) bool {
	carried := workspaceIPLayer(resource)
	return carried == nil || SameIPLayer(*carried, layer)
}

// StampWorkspaceIPLayer gives resource its workspace's layer, and reports
// whether that changed it. The write restarts nothing, and says so on a
// datastore, whose status would read config_restart until its operator has seen
// it.
func StampWorkspaceIPLayer(resource client.Object, layer []string) bool {
	carried := workspaceIPLayer(resource)
	if carried == nil || slices.Equal(*carried, layer) {
		return false
	}
	*carried = slices.Clone(layer)
	if _, ok := resource.(*appv1alpha1.App); !ok {
		annotations := resource.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[AnnotationRestartFreeGeneration] = strconv.FormatInt(resource.GetGeneration()+1, 10)
		resource.SetAnnotations(annotations)
	}
	return true
}

// SettleWorkspaceIPLayer makes resource enforce the inbound IP rules its
// workspace has saved by now, and reports whether it enforced others. Whoever
// stamps a resource with rules read before calls it after that write: a change
// saved in between reaches only the resources it finds (w34-routine/637), and
// one saved later finds this one.
//
// The change itself looks at the saved rules again too, once it has stamped
// what it found (workspaces.Service.SetIPAllowList). So a write of rules that
// are no longer the saved ones is always followed by another, and no caller
// waits for one that is stamping the same resource.
func SettleWorkspaceIPLayer(ctx context.Context, cl client.Client, rules WorkspaceIPRulesReader, resource client.Object) (changed bool, err error) {
	carried := workspaceIPLayer(resource)
	if carried == nil {
		return false, nil
	}
	for given := *carried; ; {
		saved, err := ReadWorkspaceIPLayer(ctx, rules, resource.GetLabels()[LabelTenant])
		if err != nil || SameIPLayer(given, saved) {
			return changed, err
		}
		// On a copy: one that is gone by now comes back empty.
		wrote := false
		err = PatchEach(ctx, cl, []client.Object{resource.DeepCopyObject().(client.Object)}, func(now client.Object) bool {
			wrote = StampWorkspaceIPLayer(now, saved)
			return wrote
		})
		if err != nil {
			return changed, fmt.Errorf("applying the workspace inbound IP rules: %w", err)
		}
		changed, given = changed || wrote, saved
	}
}
