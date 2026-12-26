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

package build

import (
	"context"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
)

// staticCarrierAnnotation is, on a build Job whose image is a static site's
// carrier (nativeStaticCarrier), that image's reference.
const staticCarrierAnnotation = "app.bex.co/static-carrier"

// staticCarrierAnnotations are the annotations of o's build Job: its image,
// when that is a carrier.
func staticCarrierAnnotations(o Options) map[string]string {
	if o.Builder != BuilderNative {
		return nil
	}
	if _, carried := nativeStaticCarrier(o); !carried {
		return nil
	}
	return map[string]string{staticCarrierAnnotation: o.ImageRef()}
}

// BuiltStaticCarrier reports whether image is the static carrier o's build Job
// built, whose shell and cp are bex's own. It reads the Job, not the App's
// settings, which may have changed since: an image reused from an earlier
// release or named by the user is not that Job's. A Job that is gone or cannot
// be read vouches for no image.
func BuiltStaticCarrier(ctx context.Context, cl client.Reader, o Options, image string) bool {
	ref := o.ImageRef()
	if image != ref && !strings.HasPrefix(image, ref+"@") {
		return false
	}
	var job batchv1.Job
	if err := cl.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: JobName(o.Name, o.Revision)}, &job); err != nil {
		return false
	}
	owner := execution.ArtifactIdentity{Name: o.Name, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	return owner.Owns(&job) && job.Annotations[staticCarrierAnnotation] == ref
}
