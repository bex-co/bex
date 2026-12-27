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
	"bytes"
	"encoding/json"
	"maps"
	"slices"
)

// A static site's variables, secret files and environment group values reach it
// only through its build. The operator keeps a copy of each source as the build
// read it (AppReleaseSnapshotName) and a record of which sources those were
// (ReleaseRecordName). Both the operator and bex-api read them here, each with
// its own client.

// SecretReader reads the data of a Secret in an App's namespace. It is nil, with
// no error, only for a Secret that does not exist.
// +kubebuilder:object:generate=false
type SecretReader func(name string) (map[string][]byte, error)

// StaticBuildGeneration is the release whose build static site a's release at
// generation serves: generation itself, unless that release is a Rollback, a
// Restart or a deploy_only deploy. Those copied an earlier release's retained
// publication (w4/m197, w32/049), and so serve files that release's build
// produced, with the values that build read. Their own record names the sources
// saved when they were requested, which their files never used. The copy is the
// StaticPrefix of the selection in the record's adopted spec, followed through
// earlier copies, each older than the last, while their records are kept. It is
// 0 when a copy names no release.
func (a *App) StaticBuildGeneration(generation int64, secret SecretReader) (int64, error) {
	build, _, err := a.staticBuild(generation, secret)
	return build, err
}

// staticBuild is StaticBuildGeneration with the record of the release it
// answers, nil when that is gone.
func (a *App) staticBuild(generation int64, secret SecretReader) (build int64, rec map[string][]byte, err error) {
	for generation > 0 {
		rec, err := secret(ReleaseRecordName(a.Name, generation))
		if rec == nil || err != nil {
			return generation, nil, err
		}
		var adopted AppSpec
		if raw := rec[ReleaseRecordAdoptedSpecKey]; len(raw) == 0 || json.Unmarshal(raw, &adopted) != nil {
			return generation, rec, nil
		}
		ref := adopted.ReleaseConfig
		if ref == nil || ref.Generation != generation || ref.StaticPrefix == "" {
			return generation, rec, nil
		}
		copied, ok := StaticPrefixGeneration(ref.StaticPrefix)
		if !ok || copied >= generation {
			return 0, nil, nil
		}
		generation = copied
	}
	return 0, nil, nil
}

// StaticValuesWait reports whether a variable, a secret file or an environment
// group's value that static site a has saved waits for a deploy: whether it
// differs from what the build behind the site read (w34-routine/662). ended says
// that the release requested last ended without publishing; of one that serves,
// either answer compares the same.
//
// That build is the newest release's, in progress or serving, as it is for the
// site's settings: while a deploy that carries the save builds, nothing waits.
// After a release that ended, it is the build of the publication that still
// serves. Where that build left no record, or no copy of a source, nothing is
// claimed.
func (a *App) StaticValuesWait(ended bool, secret SecretReader) (bool, error) {
	release := a.Status.ReleaseGeneration
	served, serves := RevisionGeneration(a.Status.ActiveRevision)
	requested, _ := GenerationAnnotation(a, AnnotationReleaseGeneration)
	canceled, _ := GenerationAnnotation(a, AnnotationCanceledReleaseGeneration)
	switch {
	case ended && serves:
		release = served
	case requested > release && requested != canceled:
		// The operator has yet to adopt it. A build reads what is saved when it
		// does; a copy never will.
		release = 0
		if ref := a.Spec.ReleaseConfig; ref != nil && ref.Generation == requested {
			release, _ = StaticPrefixGeneration(ref.StaticPrefix)
		}
	case release == 0:
		release = a.UnservedRelease() // the status forgets a first release that was canceled
	}
	build, rec, err := a.staticBuild(release, secret)
	if err != nil {
		return false, err
	}
	read, err := DecodeReleaseRecord(rec, build)
	if err != nil || read.Version < 1 {
		return false, err // no record, or one that names no sources
	}
	saved := ReleaseConfigSources(a)
	recorded := slices.Concat(read.EnvFromSecrets, read.FilesFromSecrets)
	if read.EnvFromSecret != "" {
		recorded = append(recorded, read.EnvFromSecret)
	}
	// A source that only one side has differs when it holds anything: a first
	// variable that no build read yet, or one a queued deploy took up from its
	// pending reference and that was removed since.
	for _, source := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(saved, recorded)))) {
		var now, then map[string][]byte
		if slices.Contains(recorded, source) {
			if then, err = secret(AppReleaseSnapshotName(a.Name, source, build)); err != nil {
				return false, err
			}
			if then == nil {
				continue // the copy was let go (release_snapshot_retention.go)
			}
		}
		if slices.Contains(saved, source) {
			if now, err = secret(source); err != nil {
				return false, err
			}
		}
		if !maps.EqualFunc(now, then, bytes.Equal) {
			return true, nil
		}
	}
	return false, nil
}
