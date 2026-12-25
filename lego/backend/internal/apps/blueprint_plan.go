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
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// BlueprintOmission controls what an existing resource does when a Blueprint
// does not declare a field. It is deliberately data, rather than a collection
// of zero-value checks: the compiler keeps field presence in BlueprintIR and
// the apply path can therefore distinguish absent, null, false, and empty.
type BlueprintOmission string

const (
	BlueprintPreserveOnOmission BlueprintOmission = "preserve"
	BlueprintClearOnOmission    BlueprintOmission = "clear"
)

// BlueprintServiceFieldPolicy states ownership for a Render service field.
// The policies below are intentionally limited to fields represented by
// AppSpec. Unsupported source vocabulary is rejected by the capability gate,
// before it can reach this layer.
type BlueprintServiceFieldPolicy struct {
	Name     string
	Omission BlueprintOmission
}

// BlueprintServiceFieldPolicies is the single service sync policy table. The
// exceptional buildFilter behavior follows Render's Blueprint sync semantics:
// removing the block clears filters, whereas most omitted fields retain their
// current value on an existing service.
var BlueprintServiceFieldPolicies = []BlueprintServiceFieldPolicy{
	{Name: "type", Omission: BlueprintPreserveOnOmission},
	{Name: "runtime", Omission: BlueprintPreserveOnOmission},
	{Name: "schedule", Omission: BlueprintPreserveOnOmission},
	{Name: "repo", Omission: BlueprintPreserveOnOmission},
	{Name: "image", Omission: BlueprintPreserveOnOmission},
	{Name: "branch", Omission: BlueprintPreserveOnOmission},
	{Name: "builder", Omission: BlueprintPreserveOnOmission},
	{Name: "rootDir", Omission: BlueprintPreserveOnOmission},
	{Name: "buildFilter", Omission: BlueprintClearOnOmission},
	{Name: "buildCommand", Omission: BlueprintPreserveOnOmission},
	{Name: "startCommand", Omission: BlueprintPreserveOnOmission},
	{Name: "dockerCommand", Omission: BlueprintPreserveOnOmission},
	{Name: "dockerfilePath", Omission: BlueprintPreserveOnOmission},
	{Name: "dockerContext", Omission: BlueprintPreserveOnOmission},
	{Name: "registryCredential", Omission: BlueprintPreserveOnOmission},
	{Name: "numInstances", Omission: BlueprintPreserveOnOmission},
	{Name: "scaling", Omission: BlueprintPreserveOnOmission},
	{Name: "plan", Omission: BlueprintPreserveOnOmission},
	{Name: "healthCheckPath", Omission: BlueprintPreserveOnOmission},
	// Omitting `disk` PRESERVES the volume rather than detaching it. Blueprint
	// sync never deletes a resource a file stopped naming, and for a disk the
	// deletion would be irreversible — detaching stays a manual act.
	{Name: "disk", Omission: BlueprintPreserveOnOmission},
	{Name: "maxShutdownDelaySeconds", Omission: BlueprintPreserveOnOmission},
	{Name: "envVars", Omission: BlueprintPreserveOnOmission},
	{Name: "autoDeploy", Omission: BlueprintPreserveOnOmission},
	{Name: "autoDeployTrigger", Omission: BlueprintPreserveOnOmission},
	{Name: "ipAllowList", Omission: BlueprintPreserveOnOmission},
	{Name: "domains", Omission: BlueprintPreserveOnOmission},
	{Name: "domain", Omission: BlueprintPreserveOnOmission},
	{Name: "staticPublishPath", Omission: BlueprintPreserveOnOmission},
	{Name: "routes", Omission: BlueprintPreserveOnOmission},
	{Name: "headers", Omission: BlueprintPreserveOnOmission},
	{Name: "renderSubdomainPolicy", Omission: BlueprintPreserveOnOmission},
	{Name: "maintenanceMode", Omission: BlueprintPreserveOnOmission},
	{Name: "preDeployCommand", Omission: BlueprintPreserveOnOmission},
	{Name: "initialDeployHook", Omission: BlueprintPreserveOnOmission},
}

func blueprintServiceOmission(name string) BlueprintOmission {
	for _, policy := range BlueprintServiceFieldPolicies {
		if policy.Name == name {
			return policy.Omission
		}
	}
	return BlueprintPreserveOnOmission
}

// blueprintServiceFieldAppliers maps declared Blueprint fields to the
// presence-gated spec copy each performs, in table order. Grouped names apply
// once when any member is declared (domains|domain, autoDeploy|autoDeployTrigger).
// Fields whose omission or interplay carries meaning (runtime and builder,
// buildFilter, scaling and numInstances, an inherited repo) stay inline in
// probeBlueprintServiceSpec; repo and image couple inside their appliers.
// canonicalSlice keeps a projected list's ZERO VALUE canonical: nil, never an
// empty non-nil slice.
//
// This is the single shape behind a whole family of "an exported manifest
// re-plans as update forever" bugs (w4/m124). Kubernetes drops an empty slice
// when a CR round-trips, so a live spec's empty list reads back as nil — while
// slices.Clone of a manifest's declared `[]` returns an empty NON-nil slice,
// and reflect.DeepEqual(nil, []T{}) is false. The planner then reports a change
// that does not exist, on every re-plan, for a field the manifest is required
// to declare. The `domains` applier above had spotted exactly this for Hosts
// and written the reason down; every other list applier needed the same
// treatment, and ipAllowList on a Key Value was the one QA caught.
func canonicalSlice[T any](values []T) []T {
	if len(values) == 0 {
		return nil
	}
	return slices.Clone(values)
}

// keepDeclaredReplicas is the declared replicas, each keeping the key and the
// restart stamp a replica of its name already carries, as the API's replica
// set does (postgres.ReplaceReadReplicas). A Blueprint names replicas only:
// dropping a key would move a renamed replica to new objects (w6/m1160), and
// dropping a stamp would fall back to the primary's older one, read as a
// change, and restart that replica (w5/m1055).
func keepDeclaredReplicas(current, want []appv1alpha1.DatabaseReadReplica) []appv1alpha1.DatabaseReadReplica {
	if len(want) == 0 {
		return nil
	}
	return postgres.ReplaceReadReplicas(current, want)
}

// applyBlueprintCommand retains an unchanged cron StartCommand fallback.
// Promoting it to Command would replace a native image's baked-in command
// with a runtime shell override, even when the command text is identical. A
// native cron's genuine edit is its start command too (w8/m69); an override
// already running the declared command is left in place.
func applyBlueprintCommand(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
	declared := blueprintDeclaredCommand(want)
	if dst.Type == appv1alpha1.TypeCronJob {
		if dst.Command == "" && dst.StartCommand == declared {
			return
		}
		// dst still has its old runtime here: the declared one decides.
		if nativeBuild(buildStrategy(want)) {
			if dst.Command != declared {
				dst.Command = ""
				if declared != "" {
					dst.StartCommand = declared
				}
			}
			return
		}
		dst.Command = declared
		if dst.Command == "" {
			dst.StartCommand = "" // Clear the legacy runtime fallback as well.
		}
		return
	}
	dst.StartCommand = declared
}

// blueprintDeclaredCommand is the command a compiled manifest declared,
// wherever specFromCreate put it.
func blueprintDeclaredCommand(want appv1alpha1.AppSpec) string {
	if want.Command != "" {
		return want.Command
	}
	return want.StartCommand
}

// applyBlueprintRepo applies a declared (or Blueprint-inherited) repo. A new
// repo is a source switch, as the source setter treats one
// (applySourceChange): its build replaces a former prebuilt image or rollback
// override, and the old origin's clone token and an image-only credential go
// with it (w8/m70). A branch names a ref of one repository, so the switch
// builds the entry's branch, as a create would: the declared one, the
// Blueprint's for its own repo, or the new repo's default (w8/m80) — never an
// image's placeholder or the old repo's. As the repo field's applier it runs
// before the branch and registryCredential appliers, so their declared values
// still win. The same repo, however spelled, keeps a rollback's image override
// and its branch.
func applyBlueprintRepo(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
	if blueprintRepoSwitch(*dst, want) {
		if prebuiltImageSource(*dst) {
			dst.RegistryCredentialID = nil
		}
		dst.Image = ""
		dst.CloneSecret = ""
		if want.Branch != "" {
			dst.Branch = want.Branch
		}
	}
	dst.Repo = want.Repo
}

// blueprintRepoSwitch reports whether next builds another repository than
// current, an image-backed service's none included.
func blueprintRepoSwitch(current, next appv1alpha1.AppSpec) bool {
	return next.Repo != "" && core.CanonicalRepo(next.Repo) != core.CanonicalRepo(current.Repo)
}

var blueprintServiceFieldAppliers = []struct {
	names []string
	apply func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec)
}{
	{names: []string{"type"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// An empty spec.type is a web service (the CRD's own rule), so a legacy
		// App that predates the field is not a changed type (w21/030).
		if effectiveType(dst.Type) != effectiveType(want.Type) {
			dst.Type = want.Type
		}
	}},
	{names: []string{"schedule"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.Schedule = want.Schedule }},
	{names: []string{"repo"}, apply: applyBlueprintRepo},
	{names: []string{"image"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// A declared image is the whole source, as the source setter treats
		// one (resolveSourcePatch): a former repo would otherwise build again
		// on the next push (w8/m70). Branch, rootDir and commands stay for a
		// switch back. (A real entry cannot declare both; the guard keeps the
		// all-fields parity probe meaningful.)
		if want.Image != "" && want.Repo == "" {
			dst.Repo = ""
		}
		// The same image in another spelling keeps the stored one, as the
		// source setter does (w34-routine/382).
		if !store.SameImageRef(dst.Image, want.Image) {
			dst.Image = want.Image
		}
		// image.creds rides the image field's presence: a resolved credential
		// rebinding applies with it, while a creds-less image change leaves an
		// existing binding untouched (preserve-on-omission, like the field).
		if want.RegistryCredentialID != nil {
			dst.RegistryCredentialID = clonePtr(want.RegistryCredentialID)
		}
	}},
	{names: []string{"branch"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.Branch = want.Branch }},
	{names: []string{"rootDir"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// A kept context moves with the root directory, as SetRootDir moves it
		// (w8/m128); a declared dockerContext, applied below, replaces it.
		dst.DockerContext = rebaseDockerContext(dst.RootDir, want.RootDir, dst.DockerContext)
		dst.RootDir = want.RootDir
	}},
	{names: []string{"buildCommand"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.BuildCommand = want.BuildCommand }},
	// A cron job's command lives in Spec.Command, not Spec.StartCommand —
	// SetCommands has always known that, and so does the exporter, which writes
	// Spec.Command out as `startCommand` (or `dockerCommand` for a docker or
	// image runtime). These two appliers did not: they wrote every declared command
	// into StartCommand, so an exported cron gained a StartCommand it never had
	// while keeping its Command, and re-planned as `update` forever. Found by
	// w4/m124's round-trip guard, not by the QA pass that opened the milestone
	// — the same exporter/planner disagreement as `domains`, one field over.
	{names: []string{"startCommand"}, apply: applyBlueprintCommand},
	{names: []string{"dockerCommand"}, apply: applyBlueprintCommand},
	{names: []string{"dockerfilePath"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.DockerfilePath = want.DockerfilePath }},
	{names: []string{"dockerContext"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// want stored the file's context against the file's rootDir, which is
		// empty when the file omits it and the service keeps its own; resolve
		// the file's value against the root directory the service ends with.
		dst.DockerContext = storedDockerContext(dst.RootDir, wireDockerContext(want.RootDir, want.DockerContext))
	}},
	{names: []string{"registryCredential"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.RegistryCredentialID = clonePtr(want.RegistryCredentialID)
	}},
	{names: []string{"plan"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.Tier = want.Tier }},
	{names: []string{"healthCheckPath"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		if !blueprintDropsHealthCheckPath(dst.Type) {
			dst.HealthCheckPath = want.HealthCheckPath
		}
	}},
	{names: []string{"disk"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		if want.Disk == nil {
			return // omission preserves; see BlueprintServiceFieldPolicies
		}
		// A shrink was already refused above, so this only ever grows or
		// remounts. Preserve any in-flight or recorded RestoreSnapshot intent
		// from the live CR, matching store/reconciler.go (w35/m824).
		next := *want.Disk
		if dst.Disk != nil {
			next.RestoreSnapshot = dst.Disk.RestoreSnapshot
		}
		dst.Disk = &next
		// A service with a disk keeps the default shutdown delay, so a custom
		// one returns to 30 s, as AddDisk does (w6/m548). The file cannot also
		// declare one (validateManifestServiceFields).
		dst.MaxShutdownDelaySeconds = nil
	}},
	{names: []string{"maxShutdownDelaySeconds"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.MaxShutdownDelaySeconds = clonePtr(want.MaxShutdownDelaySeconds)
	}},
	{names: []string{"autoDeploy", "autoDeployTrigger"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.AutoDeploy = want.AutoDeploy
		dst.AutoDeployTrigger = want.AutoDeployTrigger
	}},
	{names: []string{"ipAllowList"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.SetIPAllowListEntries(want.EffectiveIPAllowListEntries())
	}},
	{names: []string{"domains", "domain"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// A manifest declares ONE flat `domains:` list; the spec stores the same
		// set in TWO fields, Host (the primary) plus Hosts (the rest). The
		// create path has no Host field at all, so the whole declared list
		// arrives in want.Hosts — and copying the two fields across verbatim
		// therefore moved a service's primary domain out of Host and into
		// Hosts, making an identical Blueprint re-plan as `update` forever
		// (w4/m124). Exporting `domains: [blockeden.xyz]` and immediately
		// re-planning it was an `update` on every run; deleting that one line
		// was what turned it back into a `noop`.
		//
		// So compare the SETS, not the fields. When the manifest describes the
		// hosts the service already serves, leave the existing split exactly as
		// it is — the same "keep the zero value canonical" instinct the Hosts
		// branch below already had, applied one field over. Only a genuine
		// change rewrites the split, and then into the canonical shape
		// blueprintAppDomains reads back: first entry primary, remainder extra.
		declared := want.Host
		var rest []string
		if declared == "" && len(want.Hosts) > 0 {
			declared, rest = want.Hosts[0], want.Hosts[1:]
		} else {
			rest = want.Hosts
		}
		target := appv1alpha1.AppSpec{
			Host:          declared,
			Hosts:         rest,
			HostRedirects: want.HostRedirects,
		}
		if sameSpecDomains(*dst, target) {
			return
		}
		dst.Host = declared
		dst.Hosts = canonicalSlice(rest)
		dst.HostRedirects = canonicalStringMap(want.HostRedirects)
	}},
	{names: []string{"staticPublishPath"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.PublishPath = want.PublishPath }},
	{names: []string{"routes"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.Routes = mergeBlueprintRules(dst.Routes, want.Routes, blueprintRouteKey)
	}},
	{names: []string{"headers"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.Headers = mergeBlueprintRules(dst.Headers, want.Headers, blueprintHeaderKey)
	}},
	{names: []string{"renderSubdomainPolicy"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.SubdomainPolicy = want.SubdomainPolicy
	}},
	{names: []string{"maintenanceMode"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		// Explicitly disabling the default page is a no-op on an unset service.
		if effectiveMaintenanceMode(dst.MaintenanceMode) != effectiveMaintenanceMode(want.MaintenanceMode) {
			dst.MaintenanceMode = want.MaintenanceMode.DeepCopy()
		}
	}},
	{names: []string{"preDeployCommand"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) { dst.PreDeployCommand = want.PreDeployCommand }},
	// A declared hook owns the hook field only. The command slot is owned by
	// the preDeployCommand applier above and, for a never-split service, by
	// the legacy move-out below — declaring an unrelated one-time hook never
	// deletes the service's regular command.
	{names: []string{"initialDeployHook"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.InitialDeployHook = want.InitialDeployHook
	}},
	{names: []string{"envVars"}, apply: func(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
		dst.Env = mergeBlueprintEnv(dst.Env, want.Env)
	}},
}

// blueprintDeclaredHook is the hook text a manifest declares, "" when the
// field carries no string (absent, null, or a shape the compiler refused).
// The IR records each declared field's raw value beside its presence, so the
// merge can tell a legacy injected hook — the command slot holding exactly
// this text — from a real regular command without taking new parameters.
func blueprintDeclaredHook(fields map[string]BlueprintField) string {
	text, _ := fields["initialDeployHook"].Value.(string)
	return text
}

// ApplyBlueprintServiceSpec applies a normalized service only for source fields
// that the Blueprint actually declared. It is for existing resources; creation
// still uses specFromCreate, where product defaults are appropriate. The return
// value reports whether the resulting desired spec differs from the original.
//
// buildFilter is Render's documented exception: omission clears an existing
// filter. An explicit envVars block only upserts values the Blueprint owns;
// dashboard/API vars not named in the Blueprint remain intact.
func ApplyBlueprintServiceSpec(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec, fields map[string]BlueprintField) (bool, error) {
	return probeBlueprintServiceSpec(dst, want, fields, "")
}

// probeBlueprintServiceSpec is ApplyBlueprintServiceSpec, or with only set,
// the plan's probe of that one path: its applier alone, or what omitting it
// does, judged beside every other field the file declares. A probe of a
// narrowed field set read a declared repo as omitted, so every unchanged
// field re-ran the source switch and was listed as changed (w4/m229).
func probeBlueprintServiceSpec(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec, fields map[string]BlueprintField, only string) (bool, error) {
	before := *dst.DeepCopy()
	p := blueprintServiceProbe{fields: fields, only: only}
	if want.Disk != nil && dst.Disk != nil && blueprintOmitsDiskSize(fields) {
		kept := *want.Disk
		kept.SizeGB = dst.Disk.SizeGB
		want.Disk = &kept
	}
	if err := p.refuseOverBudget(dst, want); err != nil {
		return false, err
	}

	for _, field := range blueprintServiceFieldAppliers {
		if p.applies(field.names...) {
			field.apply(dst, want)
		}
	}
	p.applySource(dst, want, before)
	p.applyBuildStrategy(dst, want, before)
	p.applyBuildFilter(dst, want)
	p.applyScaling(dst, want, before)
	p.applyPreDeployCommand(dst, want, before)

	// The disk rules hold for the service the sync leaves, not only for the
	// fields one file declares together (validateCreateDisk): a disk attached,
	// or a scaling range set, outside the Blueprint meets the half the file
	// declares here. Refused before any write, the reason is a product
	// sentence at a source path; otherwise the App's admission rule answers in
	// the cluster's words (w8/279). Each rule is judged on its own, so a rule
	// the live service already breaks (a legacy disk with no plan) does not
	// excuse a new one. The path is the disk when the sync adds it, else the
	// field that no longer fits it. Only the whole apply is judged: a
	// single-field probe sees a combination the file never asks for.
	if only == "" {
		if err := p.refuseServiceShape(dst, before); err != nil {
			return false, err
		}
	}

	return !reflect.DeepEqual(before, *dst), nil
}

// blueprintOmitsDiskSize reports a `disk` block that names no sizeGB. Render's
// default of 10 GB is then the size of a disk the sync creates; a disk the
// service already has keeps its own. It can only grow, so a size the file does
// not name could be undone only by deleting the disk and its data
// (w34-routine/623).
func blueprintOmitsDiskSize(fields map[string]BlueprintField) bool {
	disk, declared := fields["disk"].Value.(map[string]any)
	return declared && disk["sizeGB"] == nil
}

// blueprintServiceProbe is the fields one Blueprint entry declares and, for
// a plan probe, the one path it judges (only; empty for the whole apply).
type blueprintServiceProbe struct {
	fields map[string]BlueprintField
	only   string
}

// present reports whether the entry declares name.
func (p blueprintServiceProbe) present(name string) bool {
	_, ok := p.fields[name]
	return ok
}

func (p blueprintServiceProbe) inScope(name string) bool { return p.only == "" || p.only == name }

// applies reports whether any of names is declared and judged.
func (p blueprintServiceProbe) applies(names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return p.inScope(name) && p.present(name) })
}

// omits reports whether name is judged and left undeclared.
func (p blueprintServiceProbe) omits(name string) bool { return p.inScope(name) && !p.present(name) }

// refuseOverBudget refuses a disk shrink, and routes or headers over their
// limits, before anything is written.
func (p blueprintServiceProbe) refuseOverBudget(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) error {
	// Refuse a shrink before anything is written, the same way the database
	// twin below refuses one. A disk cannot be shrunk at any layer — CRD, API,
	// or store — so a Blueprint that asks for it has to fail with a source
	// location rather than be silently clamped to the current size. The
	// sentence is Render's, quoted from failed syncs (w34-routine/624).
	if p.applies("disk") && want.Disk != nil && dst.Disk != nil && want.Disk.SizeGB < dst.Disk.SizeGB {
		return &BlueprintFieldConflictError{
			Path:    "disk.sizeGB",
			Message: fmt.Sprintf("cannot decrease disk size from %d to %d", dst.Disk.SizeGB, want.Disk.SizeGB),
		}
	}
	if p.applies("routes") {
		if err := blueprintRuleBudget("routes", dst.Routes, want.Routes, blueprintRouteKey, maxStaticRoutes); err != nil {
			return err
		}
	}
	if p.applies("headers") {
		if err := blueprintRuleBudget("headers", dst.Headers, want.Headers, blueprintHeaderKey, maxStaticHeaders); err != nil {
			return err
		}
	}
	return nil
}

// applySource takes the repo or build source the entry declares, or the one
// an omission implies.
func (p blueprintServiceProbe) applySource(dst *appv1alpha1.AppSpec, want, before appv1alpha1.AppSpec) {
	// A Git entry may take its repo from the Blueprint rather than declare
	// one; on an image-backed service that is a source switch too (w8/m70).
	if p.omits("repo") && !p.present("image") && want.Repo != "" && prebuiltImageSource(*dst) {
		applyBlueprintRepo(dst, want)
	}
	// buildSource links the service to a build source, which then provides
	// all its source and build configuration; an entry that builds its own
	// source again unlinks it (ADR097 § Blueprints).
	if p.applies("buildSource") && want.BuildSource != nil && (dst.BuildSource == nil || dst.BuildSource.Name != want.BuildSource.Name) {
		linkBuildSourceSpec(dst, *want.BuildSource)
	}
	if p.omits("buildSource") && dst.BuildSource != nil && (dst.Repo != "" || dst.Image != "" || want.Repo != "" || want.Image != "") {
		if dst.Repo == "" && dst.Image == "" {
			dst.Repo, dst.Image, dst.Branch = want.Repo, want.Image, want.Branch
		}
		dst.BuildSource = nil
	}
	// A native or buildpack start command was baked into the image it built;
	// left on a prebuilt image it would run as that image's /bin/sh command
	// override, so a switch that declares no command drops it (w8/m70).
	if prebuiltImageSource(*dst) && !prebuiltImageSource(before) && !p.present("startCommand") && !p.present("dockerCommand") &&
		!readsDockerCommand(buildStrategy(before)) {
		dst.StartCommand = ""
	}
}

// applyBuildStrategy takes the runtime and builder the entry declares.
func (p blueprintServiceProbe) applyBuildStrategy(dst *appv1alpha1.AppSpec, want, before appv1alpha1.AppSpec) {
	// runtime and x-bex.builder are one build strategy with several
	// spellings, and an export writes a service's effective one (w4/193): a
	// Dockerfile build with no spec.runtime as runtime docker, a prebuilt
	// image as runtime image. Judged after every other field, against the
	// source and build inputs the sync leaves, declaring the strategy the
	// service builds with keeps its spelling, so bex's own export re-plans as
	// noop (w5/m117). An omitted builder is preserved, as before.
	if p.applies("runtime", "builder") {
		next := *dst
		// A probe of either half judges the pair the file declares, not the
		// half alone: a Dockerfile build switching to the buildpack spelling
		// (runtime docker beside x-bex.builder buildpack) moves the strategy
		// only jointly, so an isolated probe would read a Dockerfile build
		// either way and the plan would name nothing. Presence, not scope,
		// decides each half: an undeclared half keeps the live value, as the
		// whole apply does.
		if p.present("runtime") {
			next.Runtime = want.Runtime
		}
		if p.present("builder") {
			next.Builder = want.Builder
		}
		// A source-kind switch takes the declared strategy even where the
		// left-behind spelling resolves to the same build (a stale runtime
		// image on a new repo reads as a Dockerfile build, w8/m70). The
		// declared kind decides, so a runtime-only plan probe agrees.
		if prebuiltImageSource(want) != prebuiltImageSource(before) || buildStrategy(next) != buildStrategy(*dst) {
			dst.Runtime, dst.Builder = next.Runtime, next.Builder
			// The Dockerfile-build settings an omission would keep do nothing
			// on another build, which create and update refuse (w5/090). One
			// the file declares there is refused before any apply.
			if buildStrategy(*dst) != buildDockerfile {
				if !p.present("dockerfilePath") {
					dst.DockerfilePath = ""
				}
				if !p.present("dockerContext") {
					dst.DockerContext = ""
				}
			}
		}
	}
}

// applyBuildFilter takes the declared build filter; an omitted one clears it.
func (p blueprintServiceProbe) applyBuildFilter(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
	if p.applies("buildFilter") {
		if want.BuildFilter == nil {
			dst.BuildFilter = nil
		} else {
			dst.BuildFilter = want.BuildFilter.DeepCopy()
		}
	} else if p.omits("buildFilter") && blueprintServiceOmission("buildFilter") == BlueprintClearOnOmission {
		dst.BuildFilter = nil
	}
}

// applyScaling takes the declared autoscaling, or the instance count beside
// none.
func (p blueprintServiceProbe) applyScaling(dst *appv1alpha1.AppSpec, want, before appv1alpha1.AppSpec) {
	// A declared scaling block owns autoscaling, and no count is applied beside
	// it. numInstances alone stores the manual count and leaves autoscaling as
	// it is: Render's numInstances "has no effect for services with autoscaling
	// enabled", and a service "retains any existing autoscaling settings unless
	// you add the scaling field" (render.com/docs/blueprint-spec, w4/m694).
	if p.applies("scaling") {
		if want.Autoscaling == nil {
			turnOffAutoscaling(dst)
		} else {
			next := want.Autoscaling.DeepCopy()
			// A file cannot name a turned-off criterion's percentage, so the
			// one kept for it stays (w9/111).
			if kept := before.Autoscaling; kept != nil {
				next.DisabledCPUPercent = keptPercent(next.DisabledCPUPercent, next.TargetCPUPercent, kept.DisabledCPUPercent)
				next.DisabledMemoryPercent = keptPercent(next.DisabledMemoryPercent, next.TargetMemoryPercent, kept.DisabledMemoryPercent)
			}
			dst.Autoscaling = next
		}
	} else if p.applies("numInstances") && !p.present("scaling") {
		dst.Replicas = want.Replicas
	}
}

// applyPreDeployCommand drops a stored pre-deploy command the entry moves to
// its hook, or that its Free plan cannot run.
func (p blueprintServiceProbe) applyPreDeployCommand(dst *appv1alpha1.AppSpec, want, before appv1alpha1.AppSpec) {
	// A service created when the hook was injected as its pre-deploy command
	// (w8/m63) carries the hook text in the command slot with no hook field
	// of its own: declaring the hook moves it out, so a spent hook is
	// dropped and a pending one runs once instead of on every deploy. A
	// real regular command — anything but the declared hook text on a
	// service that never split — is preserved, as an omitted
	// preDeployCommand always is (BlueprintPreserveOnOmission). Only the
	// whole apply and the command's own probe judge it, so an unrelated
	// field's probe never reports a change the file never asks for.
	if (p.only == "" || p.only == "preDeployCommand") &&
		!p.present("preDeployCommand") && p.present("initialDeployHook") &&
		before.InitialDeployHook == "" &&
		strings.TrimSpace(dst.PreDeployCommand) != "" &&
		dst.PreDeployCommand == blueprintDeclaredHook(p.fields) {
		dst.PreDeployCommand = ""
	}

	// A sync that moves a paid service to Free clears a stored pre-deploy
	// command the manifest omits, as SetPlan does on the same move (w4/762):
	// a free service carrying a paid-plan command is an end state every
	// other writer refuses (checkPreDeployPlan), and the deploy would keep
	// running the step. A declared command — even empty — stays owned by
	// its own applier, and a legacy free service's command is preserved, as
	// on the interactive move. Only the whole apply and the command's own
	// probe judge it, so an unrelated field's probe never reports a change
	// the file never asks for.
	if (p.only == "" || p.only == "preDeployCommand") &&
		!p.present("preDeployCommand") &&
		p.present("plan") && want.Tier == "free" && core.PaidPlan(before.Tier) &&
		strings.TrimSpace(dst.PreDeployCommand) != "" {
		dst.PreDeployCommand = ""
	}
}

// refuseServiceShape refuses the disk, shutdown-delay and Free-plan rules the
// whole apply breaks, restoring dst to before.
func (p blueprintServiceProbe) refuseServiceShape(dst *appv1alpha1.AppSpec, before appv1alpha1.AppSpec) error {
	broken := diskShapeRefusals(before)
	for _, refusal := range diskShapeRefusals(*dst) {
		if slices.ContainsFunc(broken, func(b diskShapeRefusal) bool { return b.field == refusal.field }) {
			continue
		}
		field, message := refusal.field, refusal.message
		// The autoscaling is the live service's, and no field of the file
		// turns it off (numInstances leaves it on, w4/m694), so the way
		// out is on the service, as validateDisk words it.
		if field == "scaling" && !p.present("scaling") {
			message += "; turn autoscaling off on the service first"
		}
		if before.Disk == nil {
			field = "disk"
		}
		*dst = before
		return &BlueprintFieldConflictError{Path: field, Message: message}
	}
	// A disk attached outside the Blueprint meets a delay the file
	// declares: refused as Render refuses the two in one file.
	if dst.Disk != nil && p.present("maxShutdownDelaySeconds") {
		*dst = before
		return &BlueprintFieldConflictError{Path: "maxShutdownDelaySeconds", Message: diskShutdownDelayRefusal}
	}
	// A plan downgrade to Free must obey the same active-autoscaling,
	// instance-cap and Maintenance Mode guards as SetPlan (w6/m795,
	// w5/m931), judged on the merged spec so a Blueprint that scales down
	// or clears maintenanceMode in the same sync still succeeds.
	if p.present("plan") && dst.Tier != before.Tier {
		err := planDowngradeError(&appv1alpha1.App{Spec: *dst}, dst.Tier, planLabel(dst.Tier))
		if err == nil {
			err = freePlanMaintenanceError(dst.Tier, dst.MaintenanceMode)
		}
		if err != nil {
			msg := strings.TrimPrefix(err.Error(), core.ErrBadRequest.Error()+": ")
			*dst = before
			return &BlueprintFieldConflictError{Path: "plan", Message: msg}
		}
	}
	return nil
}

// mergeBlueprintRules is how a declared `routes` or `headers` list syncs onto a
// static site. Render's Blueprint spec says the same of both: "You can modify
// existing routing rules and add new ones. Render preserves any existing
// routing rules that are not included in the Blueprint file." So a declared
// rule replaces the live rule with its key where that rule stands, or is
// appended after the live rules, and every live rule the file does not name
// keeps its place: `routes: []` changes nothing (w4/m697). The n-th declared
// rule with a key takes the n-th live rule with it, so a file that repeats a
// key re-syncs as no change.
func mergeBlueprintRules[T any, K comparable](live, declared []T, key func(T) K) []T {
	slots := make(map[K][]int, len(live))
	for i, rule := range live {
		k := key(rule)
		slots[k] = append(slots[k], i)
	}
	merged := slices.Clone(live)
	for _, rule := range declared {
		k := key(rule)
		if at := slots[k]; len(at) > 0 {
			merged[at[0]] = rule
			slots[k] = at[1:]
			continue
		}
		merged = append(merged, rule)
	}
	return canonicalSlice(merged)
}

// blueprintRouteKey matches a declared route to a live one by its source alone.
// The static server answers with the first rule whose source matches, so a
// later rule with the same source never runs: a file that turns a redirect
// into a rewrite edits that rule rather than appending one it shadows.
func blueprintRouteKey(route appv1alpha1.StaticRoute) string { return route.Source }

// blueprintHeaderKey matches a declared header rule to a live one by its path
// and its header name in any case, the name the static server sets
// (http.Header.Set canonicalizes it), so the later of two such rules wins.
func blueprintHeaderKey(header appv1alpha1.StaticHeader) [2]string {
	return [2]string{header.Path, http.CanonicalHeaderKey(header.Name)}
}

// blueprintRuleBudget refuses a declared routes or headers list whose merge
// would leave a static site more rules than its edge budget allows, at the
// field, before anything is written: the live rules the file does not name
// count too.
func blueprintRuleBudget[T any, K comparable](field string, live, declared []T, key func(T) K, limit int) error {
	if merged := len(mergeBlueprintRules(live, declared, key)); merged > limit {
		return &BlueprintFieldConflictError{
			Path: field,
			Message: fmt.Sprintf("the sync would leave %d %s, more than the %d a static site can have: it keeps the service's %d and adds %d new ones from this file",
				merged, field, limit, len(live), merged-len(live)),
		}
	}
	return nil
}

// mergeBlueprintEnv replaces variables owned by the declared Blueprint while
// retaining undeclared mutable values. It has stable ordering: surviving
// values retain their order and newly declared names append in manifest order.
func mergeBlueprintEnv(current, declared []appv1alpha1.EnvVar) []appv1alpha1.EnvVar {
	// Match canonicalSlice's zero-value convention without cloning the
	// nonempty merge a second time. JSON omits empty env lists on storage.
	if len(current)+len(declared) == 0 {
		return nil
	}
	byName := make(map[string]appv1alpha1.EnvVar, len(declared))
	for _, variable := range declared {
		byName[variable.Name] = variable
	}
	merged := make([]appv1alpha1.EnvVar, 0, len(current)+len(declared))
	for _, variable := range current {
		if variable.Name == "" {
			continue // a sync before w8/302 could write one: this sync drops it
		}
		if replacement, ok := byName[variable.Name]; ok {
			merged = append(merged, replacement)
			delete(byName, variable.Name)
			continue
		}
		merged = append(merged, variable)
	}
	for _, variable := range declared {
		if replacement, ok := byName[variable.Name]; ok {
			merged = append(merged, replacement)
			delete(byName, variable.Name)
		}
	}
	// A merge that drops every variable (today: only legacy nameless ones)
	// is nil, like no variables at all: an empty non-nil list disagrees with
	// the stored form across a CR round-trip and re-plans as a change.
	if len(merged) == 0 {
		return nil
	}
	return merged
}

// BlueprintFieldConflictError identifies a semantically valid Blueprint field
// that cannot be applied to the resource's current state (for example a
// shrink-only disk request). Adapters turn it into their native structured
// validation response without losing the source field path.
type BlueprintFieldConflictError struct {
	Path    string
	Message string
}

func (e *BlueprintFieldConflictError) Error() string {
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

const serviceTypeChangeRefusal = "a service's type cannot be changed after it is created; delete the service and create it again to change its type"

// refuseServiceTypeChange refuses a file that declares another type for the
// existing service name. Render's Blueprint spec: "You can't modify this value
// after creation." Said in product words, not the App rule's (w8/279).
// Validation and the plan ask first, since their other checks judge the service
// as the type declared (w34-routine/627); the service's own write asks again,
// for one made since the plan.
func refuseServiceTypeChange(name, current, declared string) error {
	if effectiveType(current) == effectiveType(declared) {
		return nil
	}
	return fmt.Errorf("%w: service %q %w", core.ErrBadRequest, name, &BlueprintFieldConflictError{Path: "type", Message: serviceTypeChangeRefusal})
}

// ApplyBlueprintDatabaseSpec applies only declared database fields. Its
// immutability and grow-only checks happen before the caller mutates a CR, so a
// plan cannot report a change that the operator would later ignore.
func ApplyBlueprintDatabaseSpec(db *appv1alpha1.Database, want appv1alpha1.DatabaseSpec, fields map[string]BlueprintField, now time.Time) (bool, error) {
	before := *db.Spec.DeepCopy()
	dst := before.DeepCopy()
	present := func(name string) bool { _, ok := fields[name]; return ok }
	// databaseName and user name the database and role the cluster already
	// runs: the stored value, or, when a create named none, the default the
	// operator derived from the resource id. A declaration of either is a
	// no-op; anything else is refused, as applyDatabase refuses it, so the
	// plan never offers an update the apply would refuse.
	if present("databaseName") && want.DatabaseName != dst.DatabaseName && want.DatabaseName != dst.EffectiveDatabaseName(db.Name) {
		return false, &BlueprintFieldConflictError{Path: "databaseName", Message: "is immutable after creation"}
	}
	if present("user") && want.DatabaseUser != dst.DatabaseUser && want.DatabaseUser != dst.EffectiveDatabaseUser(db.Name) {
		return false, &BlueprintFieldConflictError{Path: "user", Message: "is immutable after creation"}
	}
	if present("plan") {
		dst.Plan = want.Plan
	}
	// postgresMajorVersion names the major the database already has, and a
	// declaration of it is a no-op; any other is refused, as databaseName and
	// user are. Render's Blueprint spec: "You can't modify this value after
	// creation", and its in-place upgrade is the dashboard's guided page.
	// Until w8/422 a sync upgraded the database, skipping the upgrade verb's
	// backup, extension and logical-slot checks, so a database with
	// pg_similarity went down for an upgrade pg_upgrade then refused.
	if present("postgresMajorVersion") {
		if inEffect := blueprintDatabaseVersion(db); want.Version != inEffect {
			return false, &BlueprintFieldConflictError{Path: "postgresMajorVersion", Message: blueprintVersionImmutableMessage(inEffect)}
		}
	}
	if present("diskSizeGB") && dst.StorageGB > 0 && want.StorageGB < dst.StorageGB {
		return false, &BlueprintFieldConflictError{Path: "diskSizeGB", Message: "cannot shrink existing storage"}
	}
	if present("storageAutoscalingEnabled") {
		dst.DiskAutoscaling = want.DiskAutoscaling
	}
	if present("connectionPool") {
		dst.Pooler = want.Pooler
	}
	if present("ipAllowList") {
		dst.IPAllowList = canonicalSlice(want.IPAllowList)
		dst.Public = len(want.IPAllowList) > 0
	}
	if present("readReplicas") {
		dst.ReadReplicas = keepDeclaredReplicas(dst.ReadReplicas, want.ReadReplicas)
	}
	if present("highAvailability") {
		dst.HighAvailability = want.HighAvailability
	}
	// High availability is judged on the plan the sync leaves the database on:
	// a plan change must not strand it on a plan that cannot run it (w8/m43),
	// and enabling it must not switch it on where it cannot run — the same
	// presence-aware gate the API patch runs (checkHighAvailabilityPatch), so
	// the plan refuses exactly what the apply refuses and the API refuses.
	// Re-declaring running HA, and unrelated edits to grandfathered HA, stay
	// allowed. Only a plan change under running HA names the remedy of
	// disabling it in the same sync: an enable is refused as the API refuses it.
	enabling := present("highAvailability") && !before.HighAvailability
	if dst.HighAvailability && (dst.Plan != before.Plan || enabling) {
		if err := postgres.CheckHighAvailabilityPlan(dst.Plan); err != nil {
			message := err.Error()
			if !enabling {
				message += "; disable high availability first"
			}
			return false, &BlueprintFieldConflictError{Path: "plan", Message: message}
		}
	}
	// A declared size is judged against the plan floor the sync leaves the
	// database on — dst.Plan already carries the declared plan above — so a
	// sync moving to a roomier plan judges only what it asks beyond that
	// floor, exactly as the API's combined plan-and-disk update does.
	baseline := postgres.DatabaseStorageBaseline(db, dst.Plan)
	if present("diskSizeGB") {
		if want.StorageGB < baseline {
			return false, &BlueprintFieldConflictError{Path: "diskSizeGB", Message: "cannot shrink allocated storage"}
		}
		if want.StorageGB > baseline {
			dst.StorageGB = want.StorageGB
		}
	}
	if err := postgres.CheckDatabaseAdmission(db, *dst); err != nil {
		return false, blueprintDatabaseAdmissionConflict(err, fields)
	}
	// A sync that grows storage is a manual increase, held to the same 6-hour
	// wait as the API (w2/m317).
	increased := present("diskSizeGB") && dst.StorageGB > baseline
	if increased {
		if err := postgres.CheckStorageIncreaseWait(db, dst.Plan, dst.StorageGB, now); err != nil {
			return false, blueprintDatabaseAdmissionConflict(err, fields)
		}
	}
	db.Spec = *dst
	if increased {
		postgres.StampStorageIncrease(db, now)
	}
	return !reflect.DeepEqual(before, *dst), nil
}

// blueprintDatabaseVersion is the major an existing database has: its stored
// version, or, for one stored without a version (created by a Blueprint that
// named none, or before w4/m378), the major the operator observed, or the
// default the operator gave it.
func blueprintDatabaseVersion(db *appv1alpha1.Database) string {
	return cmp.Or(db.Spec.Version, db.Status.CurrentVersion, appv1alpha1.DefaultPostgresVersion)
}

// blueprintVersionImmutableMessage refuses another postgresMajorVersion for
// an existing database in Render's Blueprint-spec sentence, naming the value
// the file can declare and where an upgrade runs instead.
func blueprintVersionImmutableMessage(inEffect string) string {
	return fmt.Sprintf("You can't modify this value after creation. This database is on PostgreSQL %s, so declare %q or leave postgresMajorVersion out, and upgrade it from its Upgrade version page or the API.", inEffect, inEffect)
}

func blueprintDatabaseAdmissionConflict(err error, fields map[string]BlueprintField) *BlueprintFieldConflictError {
	field := "plan"
	var coded *core.CodedError
	if errors.As(err, &coded) {
		if name, ok := coded.Params["field"].(string); ok {
			field = name
		}
	}
	if field == "enableDiskAutoscaling" {
		field = "storageAutoscalingEnabled"
	}
	if _, present := fields[field]; !present {
		if _, changesPlan := fields["plan"]; changesPlan {
			field = "plan"
		}
	}
	return &BlueprintFieldConflictError{Path: field, Message: err.Error()}
}

// blueprintServiceResourceError is a service's field conflict as a refusal
// of the file: a bad request naming the service, which keeps the conflict's
// field path reachable. Unclassified, it would answer 500 (w8/279).
func blueprintServiceResourceError(resource BlueprintResourceIR, err error) blueprintResourceErrors {
	return blueprintResourceErrors{{kind: resource.Kind, name: resource.Name,
		err: fmt.Errorf("%w: service %q %w", core.ErrBadRequest, resource.Name, err)}}
}

func blueprintDatabaseResourceError(name string, err error) blueprintResourceErrors {
	return blueprintResourceErrors{{kind: BlueprintResourcePostgres, name: name,
		err: fmt.Errorf("%w: database %q %s", core.ErrBadRequest, name, err)}}
}

// The stateless plan fallback still validates creation capacity. Stateful plans
// check after merging so omitted plan/storage fields retain their live values.
func checkBlueprintDatabaseCreates(st parsedStack) error {
	for _, db := range st.databases {
		if err := postgres.CheckNewDatabase(db.spec); err != nil {
			return blueprintDatabaseResourceError(db.name, blueprintDatabaseAdmissionConflict(err, db.fields))
		}
	}
	return nil
}

// generatedEnvValueSize is the quota size of a generateValue entry: the
// apply mints it with core.GenerateValue, a base64-encoded 256-bit value
// that is always 44 chars (see its doc comment).
const generatedEnvValueSize = 44

// checkNewEnvGroupQuota is the create-time admission the plan mirrors from
// the apply (ApplyEnvGroup → persistCreate → secrets.ValidateEnvMapQuota): a
// group whose declared entries already breach the aggregate env quota can
// never be created, so the plan refuses it instead of previewing a create
// the apply rejects. Generated values mint at apply time, so the check sizes
// them at their fixed minted length — a literal sharing a generated key
// loses to the mint, as prepareCreateEnv applies the generates last.
func checkNewEnvGroupQuota(group parsedEnvGroup) error {
	env := make(map[string]string, len(group.literals)+len(group.generates))
	for k, v := range group.literals {
		env[k] = v
	}
	for _, k := range group.generates {
		env[k] = strings.Repeat("x", generatedEnvValueSize)
	}
	return secrets.ValidateEnvMapQuota(env)
}

// checkBlueprintEnvGroupCreates refuses the env-group creates the apply
// would refuse, for the plan fallback that runs without current state (as
// checkBlueprintDatabaseCreates does for databases).
func checkBlueprintEnvGroupCreates(st parsedStack) error {
	for _, group := range st.envGroups {
		if err := checkNewEnvGroupQuota(group); err != nil {
			return blueprintResourceErrors{{kind: BlueprintResourceEnvVarGroup, name: group.name, err: err}}
		}
	}
	return nil
}

// checkNewKeyValue runs the create-time Key Value admission checks that depend
// only on the declared spec: paused tiers and Free in-memory persistence
// (settleBlueprintKeyValue). Shared between PlanBlueprintResource and the
// clientless plan fallback so neither approves a create the apply refuses.
func checkNewKeyValue(kv parsedKeyValue) error {
	if err := keyvalue.ErrPausedPlan(blueprintKeyValueGatePlan(kv, ""), ""); err != nil {
		return err
	}
	probe := kv.spec
	return settleBlueprintKeyValue(nil, &probe, kv.fields)
}

// checkBlueprintKeyValueCreates refuses the Key Value creates the apply would
// refuse, for the plan fallback that runs without current state (as
// checkBlueprintDatabaseCreates does for databases).
func checkBlueprintKeyValueCreates(st parsedStack) error {
	var refused blueprintResourceErrors
	for _, kv := range st.keyValues {
		if err := checkNewKeyValue(kv); err != nil {
			refused = append(refused, blueprintResourceError{kind: BlueprintResourceKeyValue, name: kv.name, err: err})
		}
	}
	if len(refused) > 0 {
		return refused
	}
	return nil
}

// ApplyBlueprintKeyValueSpec is the equivalent presence-aware updater for a
// Key Value resource. The schema owns no disk/version fields for this service;
// all current Blueprint-owned knobs are listed explicitly here.
func ApplyBlueprintKeyValueSpec(dst *appv1alpha1.KeyValueSpec, want appv1alpha1.KeyValueSpec, fields map[string]BlueprintField) bool {
	before := *dst.DeepCopy()
	present := func(name string) bool { _, ok := fields[name]; return ok }
	if present("plan") {
		dst.Plan = want.Plan
	}
	if present("ipAllowList") {
		dst.IPAllowList = canonicalSlice(want.IPAllowList)
		dst.Public = len(want.IPAllowList) > 0
	}
	if present("maxmemoryPolicy") {
		dst.MaxmemoryPolicy = want.MaxmemoryPolicy
	}
	if present("persistenceMode") {
		dst.PersistenceMode = want.PersistenceMode
	}
	return !reflect.DeepEqual(before, *dst)
}

// blueprintKeyValueGatePlan is the plan a sync's paused-tier gate judges: the
// declared plan, or the store's own when the file omits plan (the sync keeps
// it, w33/m436) — never the create default an omission carries. A create has
// no store to keep (current is ""), so the default is the new selection there,
// judged as declared. The plan judges the same value as probe.Plan; the apply
// must judge it too, or pausing the default tier refuses every plan-less sync,
// changed or not, that the plan reports as update or noop.
func blueprintKeyValueGatePlan(kv parsedKeyValue, current string) string {
	if _, declared := kv.fields["plan"]; declared {
		return kv.spec.Plan
	}
	if current == "" {
		return kv.spec.Plan
	}
	return current
}
