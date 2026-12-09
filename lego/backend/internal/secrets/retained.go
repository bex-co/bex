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
	"maps"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Blueprint sync keeps a variable its manifest used to declare and no longer
// does, on the service with its value: Render "preserves existing environment
// variables, even if you omit them from the Blueprint file"
// (https://render.com/docs/blueprint-spec). The literal stays on spec.Env, but
// it is no longer the manifest's: the Blueprint's sync records what it
// declares (core.AnnotationBlueprintEnv), and a literal outside that record is
// retained and listed as an ordinary variable (w21/m421). A reference
// (fromDatabase, or fromService to a Key Value) is retained the same way, with
// the value its Secret holds (resolveManifestRefs), and so is every variable
// of a service no Blueprint manages any longer: a disconnect leaves the
// resources as ordinary ones, and nothing will sync them again (w8/381,
// declaredBlueprintEnv).
//
// Every spec.Env variable, a declared one included, can be changed or deleted
// outside the Blueprint, as on Render: "You can still make changes to a
// Blueprint-managed resource via other mechanisms (the Render Dashboard, the
// Render CLI, and so on). However, if any such changes conflict with
// Blueprint-defined configuration, the next Blueprint sync overwrites them"
// (https://render.com/docs/infrastructure-as-code, w4/m741). A write that
// names one moves it into the mutable store, because the container's `env`
// beats its `envFrom` and a stored value beside the literal would change
// nothing the process sees. The next sync writes a declared variable's value
// to spec.Env again (apps.mergeBlueprintEnv), where it wins over the store's
// copy at runtime and in every read (mergeManifestEnv).
//
// Every write that names one makes that move inside its own write: the store
// takes the literal with the write's edit, and the same locked App patch removes
// the literal from spec.Env (dropSpecEnvNames). The environment patch
// (PatchEnvironment) does it in its compare-and-set revision, so a caller that
// checked the revision it listed lands its first save (w21/103); the
// single-variable verbs and the bulk replace do it in their own store write and
// App patch (w21/108). Nothing is moved before the write is accepted: a write
// the API refuses (a value that is both given and generated, an aggregate-quota
// breach, a name that is not there to delete) leaves the literal where it was and
// no saved change waiting for a deploy, and each verb makes one store write and
// one App patch.

// declaredBlueprintEnv is the set of names the App's Blueprint declared at its
// last sync, and whether a sync has recorded one at all.
//
// A recorded App no Blueprint manages any longer (no core.LabelBlueprint: a
// disconnect, or a sync that stopped declaring the service) declares nothing:
// no sync will converge its variables again, so all of them are retained
// (w8/381). A release records that itself (apps.releaseBlueprintMarkers);
// reading the missing label the same way also frees the services disconnected
// before it did.
func declaredBlueprintEnv(a *appv1alpha1.App) (map[string]bool, bool) {
	raw, ok := a.GetAnnotations()[core.AnnotationBlueprintEnv]
	if !ok {
		return nil, false
	}
	declared := map[string]bool{}
	if a.GetLabels()[core.LabelBlueprint] == "" {
		return declared, true
	}
	for name := range strings.SplitSeq(raw, ",") {
		if name != "" {
			declared[name] = true
		}
	}
	return declared, true
}

// retainedEnv returns the spec.Env variables the App's Blueprint no longer
// declares, by name: the ordinary variables a sync left in place. A literal
// carries its value; a reference (a fromDatabase or Key Value SecretKeyRef)
// carries "", and the reads and writes that need its value fill it in
// (resolveManifestRefs). An App no sync has recorded a declaration for has none
// (every variable is declared). Names no env verb accepts are the older debris
// manifestEnv already lists as deletable, not retained variables.
func retainedEnv(a *appv1alpha1.App) map[string]string {
	declared, tracked := declaredBlueprintEnv(a)
	if !tracked {
		return nil
	}
	var retained map[string]string
	for _, item := range a.Spec.Env {
		if !specEnvVariable(item) || declared[item.Name] || !core.ValidEnvKey(item.Name) {
			continue
		}
		if retained == nil {
			retained = map[string]string{}
		}
		retained[item.Name] = item.Value
	}
	return retained
}

// specEnvVariable reports whether item is a variable an env read lists: a named
// literal or a Secret reference.
func specEnvVariable(item appv1alpha1.EnvVar) bool {
	return item.Name != "" && (item.ValueFrom == nil || item.ValueFrom.SecretKeyRef != nil)
}

// dropSpecEnvNames removes the named variables from spec.Env, inside a locked
// patch that has just stored them. The patch can run again on a re-read App: a
// variable a Blueprint sync wrote back since the write read the App is removed
// too, so the write, the later of the two, is what the service runs until the
// next sync.
func dropSpecEnvNames(a *appv1alpha1.App, names map[string]string) {
	a.Spec.Env = slices.DeleteFunc(a.Spec.Env, func(item appv1alpha1.EnvVar) bool {
		_, drop := names[item.Name]
		return drop
	})
	if len(a.Spec.Env) == 0 {
		a.Spec.Env = nil
	}
}

// specEnv returns every spec.Env variable a write can move into the store, by
// name, declared or retained: a literal carries its value, a reference ""
// until resolveManifestRefs fills it in. Names no env verb accepts are the
// older debris dropInvalidSpecEnv removes, not variables a write moves.
func specEnv(a *appv1alpha1.App) map[string]string {
	var vars map[string]string
	for _, item := range a.Spec.Env {
		if !specEnvVariable(item) || !core.ValidEnvKey(item.Name) {
			continue
		}
		if vars == nil {
			vars = map[string]string{}
		}
		vars[item.Name] = item.Value
	}
	return vars
}

// specEnvNamed is specEnv narrowed to the named variables.
func specEnvNamed(a *appv1alpha1.App, names ...string) map[string]string {
	vars := specEnv(a)
	for name := range vars {
		if !slices.Contains(names, name) {
			delete(vars, name)
		}
	}
	return vars
}

// movedForPatch is the spec.Env variables an environment patch moves into the
// store with its own write: the ones it names (a rename's source included), or
// every one when it replaces the whole set, as Render's whole-set PUT does.
func movedForPatch(a *appv1alpha1.App, patch EnvironmentPatch) map[string]string {
	if patch.Replace {
		return specEnv(a)
	}
	keys := patchEnvKeys(patch)
	for i, key := range keys {
		keys[i] = strings.TrimSpace(key)
	}
	return specEnvNamed(a, keys...)
}

// preserveUnchangedBlueprintEnv leaves a matching Blueprint entry in spec.Env
// and restores its previous store entry, if any, beneath it.
func preserveUnchangedBlueprintEnv(previous, desired, held map[string]string, declared map[string]bool) map[string]string {
	moved := maps.Clone(held)
	for key, value := range held {
		if next, ok := desired[key]; !declared[key] || !ok || next != value {
			continue
		}
		delete(moved, key)
		if stored, ok := previous[key]; ok {
			desired[key] = stored
		} else {
			delete(desired, key)
		}
	}
	return moved
}

// movedEdit is the App edit a verb's write makes inside its own locked patch:
// removing the variables it moved into the store from spec.Env.
func movedEdit(moved map[string]string) func(*appv1alpha1.App) error {
	return func(a *appv1alpha1.App) error {
		dropSpecEnvNames(a, moved)
		return nil
	}
}

// holdMoved is the context a verb's App patch runs in. Removing a variable
// from spec.Env changes the pod template, which rolls a release. A staged
// write (REST: Render's env-var writes "will not be deployed automatically")
// asks for no rollout, so the removal is held for the next deploy
// (rollout.WithSaveOnly), which takes it with the stored value; a deploying write
// (GraphQL, MCP) rolls once, in the patch that carries the removal.
func holdMoved(ctx context.Context, moved map[string]string) context.Context {
	if len(moved) > 0 && stagedWrite(ctx) {
		return rollout.WithSaveOnly(ctx)
	}
	return ctx
}
