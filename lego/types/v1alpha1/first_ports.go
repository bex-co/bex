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

package v1alpha1

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/types"
)

// A Blueprint sync seeds a fromService hostport or port that reads a new
// image-port service with Render's default 10000, because that service has not
// served a port yet (w6/188). bex-api records each such literal on the reader,
// and once the service is promoted it rewrites the literals still holding the
// seed to the port it serves. The operator reads the same record so a reader
// waiting for that service (AnnotationWaitForServices) does not start before
// the rewrite (w22/m1225).
const (
	// AnnotationPendingFirstPorts is the JSON list of PendingFirstPort.
	AnnotationPendingFirstPorts = "app.bex.co/pending-first-ports"
	// LabelAwaitingFirstPorts marks an App carrying the annotation, so bex-api
	// lists only those.
	LabelAwaitingFirstPorts = "app.bex.co/awaiting-first-ports"
)

// PendingFirstPort is one seeded literal: the env key, the service it reads
// (its App name and uid, so a service created again under the name is not
// it), and the fromService property, hostport or port.
//
// +kubebuilder:object:generate=false
type PendingFirstPort struct {
	Key      string    `json:"key"`
	Target   string    `json:"target"`
	UID      types.UID `json:"uid"`
	Property string    `json:"property"`
}

// Reads reports that target is the service ref was seeded for, alive and
// still serving image ports: its record is consumed once target has a serving
// network, and dropped when target is anything else.
func (ref PendingFirstPort) Reads(target *App) bool {
	return target != nil && target.Name == ref.Target && target.UID == ref.UID &&
		target.DeletionTimestamp == nil && target.Spec.HasImagePorts()
}

// WaitForServices returns the unique, non-empty App names on a's
// AnnotationWaitForServices, without a itself: the services its release waits
// for to go live before it starts (w6/189).
func (a *App) WaitForServices() []string {
	var out []string
	for part := range strings.SplitSeq(a.Annotations[AnnotationWaitForServices], ",") {
		if name := strings.TrimSpace(part); name != "" && name != a.Name && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// PendingFirstPortsOf reads a's AnnotationPendingFirstPorts: none when a has
// no annotation, or no LabelAwaitingFirstPorts to bring it to bex-api, and an
// error when it does not parse.
func PendingFirstPortsOf(a *App) ([]PendingFirstPort, error) {
	raw := a.Annotations[AnnotationPendingFirstPorts]
	if raw == "" || a.Labels[LabelAwaitingFirstPorts] == "" {
		return nil, nil
	}
	var refs []PendingFirstPort
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil, fmt.Errorf("annotation %s: %w", AnnotationPendingFirstPorts, err)
	}
	return refs, nil
}

// ReleaseHeldBeforeDispatch reports that a's current release waits at a gate
// before anything of it has run, as the operator records it:
//
//   - a source build held before its Job (status.buildHold for the release:
//     a linked datastore or service still being created, or the build
//     admission cap); the hold ends on the pass that sees the Job;
//   - a release that builds nothing (a prebuilt or build-source image) held
//     before its pre-deploy step and rollout for a linked datastore or
//     service: its start is withdrawn while it waits (w22/073).
//
// A source build held at the rollout gate after it built is not: its build
// already read its environment.
//
// The release in flight is the one deploy whose row is open, so a change to
// its environment written now can still be part of it, as a Blueprint's
// first-port rewrite is (w22/m1225). Only when nothing newer was requested,
// no save waits for the next deploy, and it is not being canceled: a write
// then belongs to the release a deploy recorded.
func (a *App) ReleaseHeldBeforeDispatch() bool {
	gen := a.Status.ReleaseGeneration
	if gen <= 0 || a.DeletionTimestamp != nil || a.Spec.Suspended {
		return false
	}
	stamped, ok := GenerationAnnotation(a, AnnotationReleaseGeneration)
	if !ok || stamped != gen {
		return false
	}
	if pending, held := GenerationAnnotation(a, AnnotationPendingSourceGeneration); held && pending > stamped {
		return false
	}
	if canceled, ok := GenerationAnnotation(a, AnnotationCanceledReleaseGeneration); ok && canceled == gen {
		return false
	}
	switch a.Status.Phase {
	case PhaseBuilding:
		hold := a.Status.BuildHold
		return hold != nil && hold.Generation == gen
	case PhaseDeploying:
		start := a.Status.ReleaseStart
		builds := a.Spec.Repo != "" && a.Spec.Image == "" && a.Spec.BuildSource == nil
		return !builds && start != nil && start.Generation == gen && start.StartedAt == ""
	}
	return false
}
