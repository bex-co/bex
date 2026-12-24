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
	"strconv"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// StampReleaseGeneration pins an App's open deploy to the release generation
// whose work it represents, so the operator adopts that identity instead of
// inferring one from whatever metadata generation it observes first (see
// AnnotationReleaseGeneration's own contract). It is the one writer for this
// annotation on the open path: the apps and deploys services share it so the
// stamp cannot drift between the two verbs that open a release.
func StampReleaseGeneration(a *appv1alpha1.App, generation int64) {
	metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration,
		strconv.FormatInt(generation, 10))
}

// HoldForNextDeploy holds the change a carries, over before (its spec just
// before that change), for a's next deploy, as Render's Update Source and
// Update Service save without deploying. Every write that holds a change sets
// both halves here, in the write that carries the change.
//
// AnnotationPendingSourceGeneration names the generation the write produces,
// so the operator keeps the release it runs until a deploy stamps that
// generation or a newer one.
//
// AnnotationRequestedRelease keeps the spec the release stamped ahead of the
// change was requested with (w22/m787), since the operator would hold that
// release with the change. It needs no deploy history and never waits. The
// record is for the release AnnotationReleaseGeneration stamps while the
// operator has not adopted it (status.releaseGeneration below the stamp). A
// record for that release already there is kept: the spec before the first
// held save is the release's own, and a later save's is not. Any other record
// is dropped, and a release the operator adopted, or a suspended service,
// which deploys nothing but the release its Resume opened
// (App.ResumeRolling), gets none. A stale status read can only record a
// release the operator has adopted already, and the operator ignores that
// record.
func HoldForNextDeploy(a *appv1alpha1.App, before appv1alpha1.AppSpec) error {
	metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration,
		strconv.FormatInt(a.Generation+1, 10))
	stamped, ok := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	if !ok || stamped <= a.Status.ReleaseGeneration || (a.Spec.Suspended && !a.ResumeRolling()) {
		delete(a.Annotations, appv1alpha1.AnnotationRequestedRelease)
		return nil
	}
	if rec, err := appv1alpha1.RequestedReleaseOf(a); err == nil && rec != nil && rec.Generation == stamped {
		return nil
	}
	return appv1alpha1.SetRequestedRelease(a, stamped, before)
}
