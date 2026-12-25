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

package store

import (
	"context"
	"errors"
	"fmt"
	"log"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The workspace rules repair (w34-routine/637): every projector pass compares
// what each web service, static site, Postgres and Key Value enforces with what
// its workspace has saved, as repairRules does for its environment. The calls
// that create a resource or change the rules leave the two equal, also when
// they overlap. This is for a resource they did not: one whose call ended
// halfway, or one created before those calls watched each other.

// workspaceRulesStore is what the repair needs of the store; *PGStore has it.
type workspaceRulesStore interface {
	core.WorkspaceIPRulesReader
	AllWorkspaceIPAllowLists(ctx context.Context) (map[string][]core.IPAllowListEntry, error)
}

// Without it no pass would repair a resource, and one created again would be
// open to everyone.
var _ workspaceRulesStore = (*PGStore)(nil)

// workspaceRules is every workspace's inbound-IP layer as a pass read it, and
// the resources it found enforcing another.
type workspaceRules struct {
	layers map[string][]string // by workspace; one that never saved rules has none
	err    error               // of reading them
	strays []client.Object
}

func (r *Reconciler) readWorkspaceRules(ctx context.Context) *workspaceRules {
	rules := &workspaceRules{layers: map[string][]string{}}
	st, ok := r.Store.(workspaceRulesStore)
	if !ok {
		return rules
	}
	lists, err := st.AllWorkspaceIPAllowLists(ctx)
	if err != nil {
		rules.err = fmt.Errorf("read the workspaces' inbound IP rules: %w", err)
	}
	for id, entries := range lists {
		rules.layers[id] = core.EnvironmentLayerCIDRs(entries)
	}
	return rules
}

// enforcedBy reports whether resource admits what its workspace's rules admit.
// Rules that could not be read are no reason to touch it.
func (w *workspaceRules) enforcedBy(resource client.Object) bool {
	return w.err != nil || core.EnforcesWorkspaceIPLayer(resource, w.layers[resource.GetLabels()[LabelTenant]])
}

// repairWorkspaceRules gives the stray resources what their workspace has saved
// by now, which the pass may have read halfway through a change. It logs counts
// only.
func (r *Reconciler) repairWorkspaceRules(ctx context.Context, strays []client.Object) error {
	st, ok := r.Store.(workspaceRulesStore)
	if !ok || len(strays) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, repairRulesBudget)
	defer cancel()
	repaired := 0
	var errs []error
	for _, resource := range strays {
		changed, err := core.SettleWorkspaceIPLayer(ctx, r.Client, st, resource)
		if err != nil {
			errs = append(errs, fmt.Errorf("repair the workspace rules of %s/%s: %w", resource.GetNamespace(), resource.GetName(), err))
		}
		if changed {
			repaired++
		}
	}
	if repaired > 0 {
		log.Printf("controlplane: %d resources enforced other inbound IP rules than their workspace's, and enforce its rules now", repaired)
	}
	return errors.Join(errs...)
}
