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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A new background worker on Free is the one refusal of a render.yaml that lets
// the rest of the file apply (w8-routine/m1000). Render sells no Free worker, and
// a sync of a file that declares one creates the file's other resources and
// fails at the worker (ADR049 § A new background worker on Free ends the sync).
// So validation and the plan take the file and warn at the worker's plan, and the
// apply writes the rest and stops. Every other refusal still comes before the
// first write.

// freeWorkerRefusal is the refusal svc's create meets when svc is such a worker,
// in validation's words, and nil for any other service. existing is the service
// the workspace has for svc, nil when the sync creates it.
func freeWorkerRefusal(svc parsedService, existing *appv1alpha1.App) error {
	if existing != nil || effectiveType(svc.req.Type) != appv1alpha1.TypeBackgroundWorker {
		return nil
	}
	_, err := resolveTierForType(appv1alpha1.TypeBackgroundWorker, svc.req.Plan)
	var free *freePlanForTypeError
	if !errors.As(err, &free) {
		return nil
	}
	return inBlueprintPlans(err)
}

// inBlueprintPlans is err with the refusal of a Free plan reworded for a
// render.yaml (blueprintFreePlanMessage).
func inBlueprintPlans(err error) error {
	var free *freePlanForTypeError
	if !errors.As(err, &free) {
		return err
	}
	return fmt.Errorf("%w: %s", core.ErrBadRequest, blueprintFreePlanMessage(free.svcType))
}

// withoutFreeWorkerPlan is svc as the checks before the first write judge it: a
// worker that freeWorkerRefusal names has the default plan, so that anything else
// wrong with its entry still refuses the file.
func withoutFreeWorkerPlan(svc parsedService, existing *appv1alpha1.App) parsedService {
	if freeWorkerRefusal(svc, existing) != nil {
		svc.req.Plan = ""
	}
	return svc
}

// freeWorkerStop is an apply that ends at its file's new Free workers.
type freeWorkerStop struct {
	// refused are the workers' refusals, in file order.
	refused blueprintResourceErrors
	// waiting are the other services the apply leaves for the next one.
	waiting []parsedService
	// left is refused and waiting, by name.
	left map[string]bool
	// leavesExisting says that a service the workspace has is among waiting.
	leavesExisting bool
	// unkept are the sync: false variables that the caller gave a value for, of
	// services the apply does not create. No later sync has the values, and the
	// Blueprint's next plan asks for them.
	unkept []string
}

// freeWorkerStop is where the apply of st ends, nil when it does not end early.
// existing is the workspace's services by name.
//
// The apply writes each service that references no service the sync has still to
// create, as Render does, so a service that references a new one waits. Two
// services of which one copies a variable of the other (envVarKey) go together:
// written in different syncs, they would run with different values in between.
func (st parsedStack) freeWorkerStop(existing map[string]*appv1alpha1.App) *freeWorkerStop {
	stop := &freeWorkerStop{left: map[string]bool{}}
	for _, svc := range st.services {
		if err := freeWorkerRefusal(svc, existing[svc.req.Name]); err != nil {
			stop.refused = append(stop.refused, blueprintResourceError{kind: BlueprintResourceService, name: svc.req.Name, err: err})
			stop.left[svc.req.Name] = true
		}
	}
	if len(stop.refused) == 0 {
		return nil
	}
	copies := func(svc parsedService, source string) bool {
		return slices.ContainsFunc(svc.env.refVars, func(r envRef) bool {
			return r.FromService != nil && r.FromService.EnvVarKey != "" && r.FromService.Name == source
		})
	}
	var leave func(svc parsedService)
	leave = func(svc parsedService) {
		if stop.left[svc.req.Name] {
			return
		}
		stop.left[svc.req.Name] = true
		stop.waiting = append(stop.waiting, svc)
		// A service the sync would create runs with no earlier value, so its
		// source need not wait for it.
		exists := existing[svc.req.Name] != nil
		stop.leavesExisting = stop.leavesExisting || exists
		for _, other := range st.services {
			if copies(other, svc.req.Name) || exists && existing[other.req.Name] != nil && copies(svc, other.req.Name) {
				leave(other)
			}
		}
	}
	for _, svc := range st.services {
		if slices.ContainsFunc(svc.serviceDeps, func(dep string) bool { return existing[dep] == nil }) {
			leave(svc)
		}
	}
	for _, svc := range st.services {
		if !stop.left[svc.req.Name] || existing[svc.req.Name] != nil {
			continue
		}
		for _, key := range svc.promptKeys {
			if _, given := svc.seedLiterals[key]; given {
				stop.unkept = append(stop.unkept, fmt.Sprintf("%s of %q", key, svc.typedName()))
			}
		}
	}
	return stop
}

// fail ends the apply's service writes: each refused worker's create fails, and
// the services that wait keep the state of an action nothing reached.
func (stop *freeWorkerStop) fail(ctx context.Context) {
	if stop == nil {
		return
	}
	tracker := blueprintSyncActionTrackerFrom(ctx)
	for _, r := range stop.refused {
		tracker.fail(ctx, r.kind, r.name, core.NewBadRequestError(BlueprintStoppedCode, r.sentence(), nil))
	}
}

// newFreeWorkers are the refusals of st's new Free workers (freeWorkerStop), read
// against the workspace only when the file has a worker on Free.
func (s *Service) newFreeWorkers(ctx context.Context, st parsedStack, snap *workspaceSnapshot) (blueprintResourceErrors, error) {
	if !slices.ContainsFunc(st.services, func(svc parsedService) bool { return freeWorkerRefusal(svc, nil) != nil }) {
		return nil, nil
	}
	existing, err := snap.services(ctx)
	if err != nil {
		return nil, err
	}
	if stop := st.freeWorkerStop(existing); stop != nil {
		return stop.refused, nil
	}
	return nil, nil
}

// written is st with the services the apply writes.
func (stop *freeWorkerStop) written(st parsedStack) parsedStack {
	if stop != nil {
		st.services = slices.DeleteFunc(slices.Clone(st.services), func(svc parsedService) bool { return stop.left[svc.req.Name] })
	}
	return st
}

// refuseHalfMoves refuses the file whole, for its new Free workers, when an
// existing service that would wait (freeWorkerStop) moves to another environment,
// is about to be isolated in its own, or gives up a domain. The env groups it links
// and the settings of its old environment follow the move, it could no longer reach
// what its old settings name, and the workspace's domain limit and the maintenance
// pages count on the domain being free: an apply of the rest could fail halfway or
// leave the workspace between two versions of the file.
func (r *blueprintActionResolver) refuseHalfMoves(ctx context.Context, actions []BlueprintPlanAction) error {
	stop := r.parsed.freeWorkerStop(r.services)
	if stop == nil {
		return nil
	}
	for _, action := range actions {
		current, final := r.services[action.Name], r.finals[action.Name]
		if action.Kind != BlueprintResourceService || !stop.left[action.Name] || current == nil {
			continue
		}
		if slices.ContainsFunc(action.ChangedFields, func(f BlueprintFieldChange) bool {
			return f.Path == "environment" || f.Path == "networkIsolation" && f.To == isolationLabel(true)
		}) {
			return stop.refused
		}
		if final == nil {
			continue
		}
		served, err := r.service.configuredDomainSpec(ctx, current)
		if err != nil {
			return err
		}
		for _, host := range append(slices.Clone(served.Hosts), served.Host) {
			if host != "" && host != final.Spec.Host && !slices.Contains(final.Spec.Hosts, host) {
				return stop.refused
			}
		}
	}
	return nil
}

// stoppedApplyError is the error of an apply that ended at stop, with what the
// caller needs to go on. It reads as the workers' refusals, in validation's
// sentences: what a sync's history records. answerStoppedApply adds the rest.
type stoppedApplyError struct {
	stop *freeWorkerStop
	// created are the resources the apply created, as the answer names them.
	created []string
	// unset are the sync: false variables a direct deploy, or a sync nobody
	// answered, created a service without.
	unset []ManualEnvVar
	// blueprintID and syncID are the sync that ended here, "" for a direct deploy,
	// which records none.
	blueprintID, syncID string
}

func (e *stoppedApplyError) Unwrap() error { return e.stop.refused }

func (e *stoppedApplyError) Error() string {
	sentences := make([]string, len(e.stop.refused))
	for i, r := range e.stop.refused {
		sentences[i] = r.sentence()
	}
	return strings.Join(sentences, "; ")
}

// BlueprintStoppedCode is the code of an apply that created part of its file and
// then met a new background worker on Free.
const BlueprintStoppedCode = "BLUEPRINT_PARTIALLY_APPLIED"

// answerStoppedApply is err as the caller of the apply reads it: a stoppedApplyError
// says what was created, what waits and which sync shows it. Any other error is
// answered as it is.
func answerStoppedApply(err error) error {
	var stopped *stoppedApplyError
	if !errors.As(err, &stopped) {
		return err
	}
	message := []string{stopped.Error()}
	add := func(lead string, names []string) {
		if len(names) > 0 {
			message = append(message, lead+strings.Join(names, ", "))
		}
	}
	add("Created before the apply stopped there: ", stopped.created)
	var waiting []string
	for _, svc := range stopped.stop.waiting {
		waiting = append(waiting, fmt.Sprintf("%s %q", blueprintKindNoun(BlueprintResourceService), svc.typedName()))
	}
	add("Not applied, because it needs a service that is not created yet: ", waiting)
	if note := unsetManualEnvVarsNote(stopped.unset); note != "" {
		message = append(message, note)
	}
	var params map[string]any
	if stopped.syncID != "" {
		if note := stopped.stop.unkeptNote(); note != "" {
			message = append(message, note)
		}
		params = map[string]any{"blueprintId": ids.BlueprintPublicID(stopped.blueprintID), "syncId": ids.BlueprintSyncPublicID(stopped.syncID)}
		message = append(message, fmt.Sprintf("Sync %s of Blueprint %s lists each resource", params["syncId"], params["blueprintId"]))
	}
	return core.NewBadRequestError(BlueprintStoppedCode, strings.Join(message, ". "), params)
}

// stopped is the error of req's apply, which ended at stop. applied and envGroups
// are what it wrote.
func (stop *freeWorkerStop) stopped(req DeployRequest, applied map[store.BlueprintResourceKey]string, envGroups []StackEnvGroupView) *stoppedApplyError {
	type resource struct {
		kind BlueprintResourceKind
		name string
	}
	written := make(map[resource]string, len(applied)+len(envGroups))
	for key, id := range applied {
		written[resource{blueprintClaimResourceKind(key.Kind), key.Name}] = id
	}
	for _, g := range envGroups {
		written[resource{BlueprintResourceEnvVarGroup, g.Name}] = g.ID
	}
	e := &stoppedApplyError{stop: stop, blueprintID: req.BlueprintID, syncID: req.BlueprintRunID}
	actions := req.currentActions
	if actions == nil {
		actions = req.plannedActions
	}
	for _, action := range actions {
		if action.Operation != BlueprintPlanCreate || (action.Kind == BlueprintResourceService && stop.left[action.Name]) {
			continue
		}
		created := fmt.Sprintf("%s %q", blueprintKindNoun(action.Kind), cmp.Or(action.DisplayName, action.Name))
		if id := written[resource{action.Kind, action.Name}]; id != "" {
			created += " (" + id + ")"
		}
		e.created = append(e.created, created)
	}
	return e
}

// blueprintSyncNoticeRecorder is the store seam a sync that applied part of its
// file records its located errors through; *store.PGStore satisfies it.
type blueprintSyncNoticeRecorder interface {
	RecordBlueprintSyncErrorNotices(ctx context.Context, runID string, notices json.RawMessage) error
}

// unkeptNote says which given values are gone, "" for none.
func (stop *freeWorkerStop) unkeptNote() string {
	if len(stop.unkept) == 0 {
		return ""
	}
	return "A value given for a service that was not created is not kept. Give it again when you approve the next plan, or set it once a push has created the service: " + strings.Join(stop.unkept, ", ")
}

// recordStoppedSync stores the refusals of the sync run e ended, each where the
// file has it, and its note, for the sync's page. A failure to record is logged,
// not returned: the sync's own error has the same sentences.
func (s *Service) recordStoppedSync(ctx context.Context, st parsedStack, e *stoppedApplyError) {
	recorder, ok := s.Blueprints.(blueprintSyncNoticeRecorder)
	if !ok || e.syncID == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	located := st.located(e.stop.refused)
	notices := make([]BlueprintNotice, len(located))
	for i, entry := range located {
		notices[i] = blueprintNotice("error", entry.Error, entry)
	}
	raw, err := json.Marshal(notices)
	if err == nil {
		err = recorder.RecordBlueprintSyncErrorNotices(ctx, e.syncID, raw)
	}
	if note := e.stop.unkeptNote(); note != "" && err == nil {
		err = s.Blueprints.SetBlueprintSyncNote(ctx, e.syncID, note)
	}
	if err != nil {
		log.Printf("blueprint sync %s: recording its errors failed: %v", e.syncID, err)
	}
}
