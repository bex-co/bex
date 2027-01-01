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

package registry

import (
	"context"

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/types/dockerhub"
)

// readDockerHubMirror reads a public Docker Hub image's metadata without a
// pull that Docker Hub counts, under the rules of dockerhub.ReadMirror, which
// the New Service form's image check in bex-api follows too. An error is
// Docker Hub's own answer. served is false when the mirror has no such copy;
// the caller then reads Docker Hub. hub must carry no credential.
func readDockerHubMirror(ctx context.Context, hub *repoSession, repo, reference string, platform Platform) (digest, platformDigest string, document imageConfigDocument, served bool, err error) {
	log := logf.FromContext(ctx).WithValues("repository", repo, "reference", reference)
	served, err = dockerhub.ReadMirror(ctx, log, reference,
		func(ctx context.Context) (string, error) { return hub.headDigest(ctx, reference) },
		func(ctx context.Context, named string) error {
			base, err := imageRepoBase(dockerhub.MirrorHost, repo, named, "")
			if err != nil {
				return err
			}
			digest, platformDigest, document, err = newRepoSession(hub.client, base, "").readDocument(ctx, named, platform)
			return err
		})
	return digest, platformDigest, document, served, err
}
