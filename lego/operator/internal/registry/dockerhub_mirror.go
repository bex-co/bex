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
	"time"

	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// DockerHubHost is Docker Hub's registry API host, which every reference to an
// image on Docker Hub resolves to (ParseImageRef).
const DockerHubHost = "registry-1.docker.io"

// dockerHubMirrorHost serves copies of Docker Hub's public images to anyone.
// It is Google's and promises nothing, so a read never depends on it.
const dockerHubMirrorHost = "mirror.gcr.io"

// dockerHubMirrorTimeout bounds what the mirror may add to a read that then
// goes to Docker Hub.
const dockerHubMirrorTimeout = 3 * time.Second

// readDockerHubMirror reads a public Docker Hub image's metadata without a
// pull that Docker Hub counts (w4/429). Every GET of a manifest counts against
// the anonymous limit that all tenants share through bex's egress addresses;
// a HEAD does not (CheckImageManifest).
//
// So Docker Hub, asked through hub with a HEAD, says which digest reference
// names, and the mirror is read by that digest. Each manifest and the config
// are checked against the digest that names them, so the mirror's copy is
// Docker Hub's, or it is not used. An error is Docker Hub's own answer: an
// image it does not serve anonymously is never asked of the mirror.
//
// served is false when the mirror has no such copy, for whatever reason; the
// caller then reads Docker Hub. hub must carry no credential: the mirror is
// for images anyone may read.
func readDockerHubMirror(ctx context.Context, hub *repoSession, repo, reference string, platform Platform) (digest, platformDigest string, document imageConfigDocument, served bool, err error) {
	digest, err = hub.headDigest(ctx, reference)
	if err != nil {
		return "", "", imageConfigDocument{}, false, err
	}
	log := logf.FromContext(ctx).WithValues("repository", repo, "digest", digest)
	if !IsDigest(digest) || IsDigest(reference) && digest != reference {
		log.Info("Docker Hub named no digest for the image; reading it from Docker Hub", "reference", reference)
		return "", "", imageConfigDocument{}, false, nil
	}
	base, err := imageRepoBase(dockerHubMirrorHost, repo, digest, "")
	if err != nil {
		return "", "", imageConfigDocument{}, false, err
	}
	mirrorCtx, cancel := context.WithTimeout(ctx, dockerHubMirrorTimeout)
	defer cancel()
	digest, platformDigest, document, err = newRepoSession(hub.client, base, "").readDocument(mirrorCtx, digest, platform)
	if err != nil {
		log.Info("the Docker Hub mirror did not serve the image; reading it from Docker Hub", "reason", err.Error())
		return "", "", imageConfigDocument{}, false, nil
	}
	log.Info("read the image's metadata from the Docker Hub mirror")
	return digest, platformDigest, document, true, nil
}
