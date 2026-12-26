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
	"slices"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// MemberRules is what a member carries of its environment's access settings:
// its network isolation, and its IP rules as members carry them
// (core.EnvironmentLayerCIDRs; nil for none). The zero value is what a resource
// in no environment carries.
type MemberRules struct {
	Isolated bool
	IPLayer  []string
}

// MemberRules is what e's members carry.
func (e Environment) MemberRules() MemberRules {
	return MemberRules{Isolated: e.NetworkIsolationEnabled, IPLayer: core.EnvironmentLayerCIDRs(e.IPAllowList)}
}

// Equal reports whether r and other are the same rules.
func (r MemberRules) Equal(other MemberRules) bool {
	return r.Isolated == other.Isolated && slices.Equal(r.IPLayer, other.IPLayer)
}

// Stamp gives member, a service, Postgres or Key Value of environment
// environmentID, the rules, and reports whether that changed it. The write
// restarts nothing, and says so on a datastore whose IP rules it changes.
func (r MemberRules) Stamp(member client.Object, environmentID string) bool {
	changed := core.SetLabel(member, core.LabelNetworkIsolation, core.WithNetworkIsolation(environmentID, r.Isolated))
	if layer := environmentLayer(member); !slices.Equal(*layer, r.IPLayer) {
		*layer = slices.Clone(r.IPLayer)
		core.MarkRestartFree(member)
		return true
	}
	return changed
}

// enforcedBy reports whether member, in environment environmentID, admits what
// the rules admit. A member may carry no layer where the rules admit every
// source: the placement repair (w1/m764) leaves it so.
func (r MemberRules) enforcedBy(member client.Object, environmentID string) bool {
	return member.GetLabels()[core.LabelNetworkIsolation] == core.WithNetworkIsolation(environmentID, r.Isolated) &&
		core.SameIPLayer(*environmentLayer(member), r.IPLayer)
}

// environmentLayer is member's environment inbound-IP layer. Only these kinds
// have one.
func environmentLayer(member client.Object) *[]string {
	switch m := member.(type) {
	case *appv1alpha1.App:
		return &m.Spec.EnvironmentIPAllowList
	case *appv1alpha1.Database:
		return &m.Spec.EnvironmentIPAllowList
	case *appv1alpha1.KeyValue:
		return &m.Spec.EnvironmentIPAllowList
	}
	return nil
}

// The rules repair (w34-routine/636): every projector pass compares what each
// service, Postgres and Key Value enforces with what its environment has saved.
// The calls that place a member or change the settings leave the two equal,
// also when they overlap. This is for a member they did not: one whose call
// ended halfway, or one placed before those calls watched each other.

// environmentRulesStore is what the repair needs of the store; *PGStore has it.
type environmentRulesStore interface {
	GetEnvironment(ctx context.Context, id string) (Environment, error)
	WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error
}

// Without it no pass would repair a member.
var _ environmentRulesStore = (*PGStore)(nil)

// strayMembers are the members a pass found enforcing something else than their
// environment had saved when the pass read it, by environment ("" for none).
// The pass may have read a change halfway, so repairRules looks again.
type strayMembers map[string][]client.Object

func (s strayMembers) add(environmentID string, member client.Object) {
	s[environmentID] = append(s[environmentID], member)
}

// repairRulesBudget bounds the repair's share of a pass. What does not fit is
// found again by the next one.
const repairRulesBudget = 5 * time.Second

// repairRules gives the stray members their environment's rules, each
// environment's in its turn, as a change of its settings does. An environment
// whose turn another call has is left to it, and to the next pass: a pass
// waits for nobody. It logs counts only.
func (r *Reconciler) repairRules(ctx context.Context, strays strayMembers) error {
	st, ok := r.Store.(environmentRulesStore)
	if !ok || len(strays) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, repairRulesBudget)
	defer cancel()
	repaired := 0
	var errs []error
	repair := func(ctx context.Context, environmentID string, rules MemberRules) {
		for _, member := range strays[environmentID] {
			changed, err := r.repairMember(ctx, member, environmentID, rules)
			if err != nil {
				errs = append(errs, fmt.Errorf("repair the environment rules of %s/%s: %w", member.GetNamespace(), member.GetName(), err))
			}
			if changed {
				repaired++
			}
		}
	}
	for environmentID := range strays {
		if environmentID == "" {
			repair(ctx, "", MemberRules{})
			continue
		}
		err := st.WithEnvironmentLock(ctx, environmentID, func(ctx context.Context) error {
			e, err := st.GetEnvironment(ctx, environmentID)
			if err != nil {
				return err
			}
			repair(ctx, environmentID, e.MemberRules())
			return nil
		})
		// One deleted since has no members: the next pass finds them in none.
		if err != nil && !errors.Is(err, ErrEnvironmentLocked) && !errors.Is(err, ErrNotFound) {
			errs = append(errs, fmt.Errorf("repair the rules of environment %s's members: %w", environmentID, err))
		}
	}
	if repaired > 0 {
		log.Printf("controlplane: %d members enforced other rules than their environment's, and enforce its rules now", repaired)
	}
	return errors.Join(errs...)
}

// repairMember gives member the rules of environment environmentID if it is in
// it now and enforces others, and reports whether it did.
func (r *Reconciler) repairMember(ctx context.Context, member client.Object, environmentID string, rules MemberRules) (changed bool, err error) {
	in := environmentID // a member being deleted is not looked at
	var lookErr error
	err = core.PatchEach(ctx, r.Client, []client.Object{member}, func(now client.Object) bool {
		in, lookErr = r.environmentOf(ctx, now)
		changed = lookErr == nil && in == environmentID && !rules.enforcedBy(now, environmentID) && rules.Stamp(now, environmentID)
		return changed
	})
	if err != nil {
		return false, err
	}
	if changed {
		in, lookErr = r.environmentOf(ctx, member)
	}
	if lookErr == nil && in != environmentID {
		// Another call moved it since the pass read where it is, and may have
		// found the member as the pass left it. The next pass sees both.
		r.Kick()
	}
	if errors.Is(lookErr, ErrNotFound) {
		return changed, nil // its row is gone, and it goes next
	}
	return changed, lookErr
}

// environmentOf is the environment member is in now, "" for none: its row's for
// a service, whose label follows the row, except while a sync moves it
// (core.ServiceMoveOpen), and a datastore's label, which is its membership.
func (r *Reconciler) environmentOf(ctx context.Context, member client.Object) (string, error) {
	app, ok := member.(*appv1alpha1.App)
	if !ok {
		return member.GetLabels()[core.LabelEnvironment], nil
	}
	row, err := r.Store.GetApp(ctx, app.Labels[LabelAppID])
	if err == nil && core.ServiceMoveOpen(app, row.EnvironmentID) {
		return app.Labels[core.LabelEnvironment], nil
	}
	return row.EnvironmentID, err
}
