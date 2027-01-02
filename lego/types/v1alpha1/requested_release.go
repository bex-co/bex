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
)

// AnnotationRequestedRelease records the spec a stamped release was requested
// with, for a save held for the next deploy (AnnotationPendingSourceGeneration)
// that lands before the operator adopts that release (w22/m787). Render's
// Update Service answers at once behind a queued deploy, and the queued deploy
// still runs the settings it was requested with. bex-api writes the record
// with the first held save behind the release AnnotationReleaseGeneration
// stamps while status.releaseGeneration is below that stamp: the App's spec
// just before the save. The operator would otherwise hold that release with
// the save, since it releases nothing stamped below a pending save; with the
// record it adopts the release on the recorded spec and leaves the save
// waiting for the next deploy. A record naming any other release is stale and
// read as none.
const AnnotationRequestedRelease = "app.bex.co/requested-release"

// RequestedRelease is AnnotationRequestedRelease's value: the release
// generation AnnotationReleaseGeneration stamped, and the spec it was
// requested with.
type RequestedRelease struct {
	Generation int64   `json:"generation"`
	Spec       AppSpec `json:"spec"`
}

// RequestedReleaseOf reads a's AnnotationRequestedRelease: nil with no error
// when a has none, and an error when it does not parse or names no release.
func RequestedReleaseOf(a *App) (*RequestedRelease, error) {
	raw, ok := a.Annotations[AnnotationRequestedRelease]
	if !ok {
		return nil, nil
	}
	rec := &RequestedRelease{}
	if err := json.Unmarshal([]byte(raw), rec); err != nil {
		return nil, fmt.Errorf("annotation %s: %w", AnnotationRequestedRelease, err)
	}
	if rec.Generation <= 0 {
		return nil, fmt.Errorf("annotation %s names no release generation", AnnotationRequestedRelease)
	}
	return rec, nil
}

// SetRequestedRelease records spec as the one release generation was
// requested with.
func SetRequestedRelease(a *App, generation int64, spec AppSpec) error {
	raw, err := json.Marshal(RequestedRelease{Generation: generation, Spec: spec})
	if err != nil {
		return fmt.Errorf("annotation %s: %w", AnnotationRequestedRelease, err)
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[AnnotationRequestedRelease] = string(raw)
	return nil
}

// UnservedRelease is the release that a change held for the next deploy missed
// on a service that has never served one (w34-routine/660): the one being built
// or rolled out, which runs what the operator adopted it with, or the last one
// requested once that failed or was canceled. The operator and bex-api compare
// the saved settings with its record, as with the serving release's on a
// service that has one.
//
// It is 0 when a release has served, and while the first one still takes the
// change up: the operator has adopted none, or Render's Override policy
// replaces the one that builds.
func (a *App) UnservedRelease() int64 {
	if a.Status.ActiveRevision != "" {
		return 0
	}
	adopted := a.Status.ReleaseGeneration
	requested, _ := GenerationAnnotation(a, AnnotationReleaseGeneration)
	canceled, _ := GenerationAnnotation(a, AnnotationCanceledReleaseGeneration)
	if canceled == requested && (adopted == 0 || a.ReleaseCanceled(adopted)) {
		return canceled
	}
	// Otherwise a canceled release is out of it: the operator goes on with the
	// one before it, or with the one after.
	if a.ReleaseCanceled(adopted) {
		adopted = 0
	}
	if requested == canceled {
		requested = 0
	}
	override := a.Labels[LabelOverlappingDeployPolicy] == OverlappingDeployPolicyOverride
	switch phase := a.Status.Phase; {
	case phase == PhaseFailed, adopted == 0 && (phase == PhaseDeploying || a.Status.Image != ""):
		// A release already ran, so the next one keeps what it was requested with.
		return max(adopted, requested)
	case phase == PhaseDeploying, phase == PhaseBuilding && !override:
		return adopted
	}
	return 0
}
