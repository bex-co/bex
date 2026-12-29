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
	"bytes"
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// SnapshotJobNamespace is where the OpenSandbox controller runs the commit
	// Jobs that push a sandbox's disk (--snapshot-job-namespace). Its chart
	// makes the namespace and binds the operator's Secret access in it.
	SnapshotJobNamespace = "opensandbox-snapshot"
	// SnapshotPushSecretName is the docker config those Jobs mount
	// (--snapshot-push-secret).
	SnapshotPushSecretName = "bex-snapshot-push"
)

// ensureSnapshotPushSecret keeps SandboxCommitterUser's credential, and no
// other, in the snapshot commit Jobs' push Secret (docs/ADR042 § D5). An
// existing Secret of another user is replaced in place, and only once the
// running Zot accepts the committer: a Job logs in once, so a Secret written
// ahead of the grant would fail the save that mounts it. Until then this is an
// error, which the caller retries.
//
// An install without the Jobs' namespace has no sandbox snapshots, and nothing
// to do here. The namespace itself is read to know that: the operator's Secret
// access comes with it, so a Secret read would answer Forbidden, not NotFound.
func (c *Creds) ensureSnapshotPushSecret(ctx context.Context, password string) error {
	if err := c.Client.Get(ctx, client.ObjectKey{Name: SnapshotJobNamespace}, &corev1.Namespace{}); err != nil {
		return client.IgnoreNotFound(err)
	}

	want := c.dockerConfig(SandboxCommitterUser, password)
	sec := corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: SnapshotJobNamespace, Name: SnapshotPushSecretName}}
	err := c.Client.Get(ctx, client.ObjectKeyFromObject(&sec), &sec)
	missing := apierrors.IsNotFound(err)
	if err != nil && !missing {
		return err
	}
	// kubectl apply keeps a copy of the data it wrote in this annotation.
	_, applied := sec.Annotations[corev1.LastAppliedConfigAnnotation]
	if !missing && !applied && len(sec.Data) == 1 && bytes.Equal(sec.Data[corev1.DockerConfigJsonKey], want) {
		return nil
	}

	if err := c.probeCommitter(ctx, password); err != nil {
		return err
	}
	sec.Data = map[string][]byte{corev1.DockerConfigJsonKey: want}
	if missing {
		sec.Type = corev1.SecretTypeDockerConfigJson
		sec.Labels = map[string]string{appv1alpha1.LabelComponent: "snapshot-push"}
		err = c.Client.Create(ctx, &sec)
	} else {
		delete(sec.Annotations, corev1.LastAppliedConfigAnnotation)
		err = c.Client.Update(ctx, &sec)
	}
	if err != nil {
		return err
	}
	logf.FromContext(ctx).Info("wrote the snapshot push secret", "namespace", sec.Namespace, "secret", sec.Name, "user", SandboxCommitterUser)
	return nil
}

// probeCommitter fails unless the running Zot accepts the committer both where
// only "snapshots/**" matches and under a workspace's own pattern, which Zot
// matches instead of it. One such pattern stands for all: every one is granted
// in the same config write, and Zot loads the file whole.
func (c *Creds) probeCommitter(ctx context.Context, password string) error {
	var config corev1.Secret
	if err := c.Client.Get(ctx, client.ObjectKey{Namespace: c.ZotNamespace, Name: c.ConfigName}, &config); err != nil {
		return err
	}
	data, err := decodeZotConfig(config.Data[zotConfigKey])
	if err != nil {
		return err
	}
	globs := []string{snapshotsRepoGlob}
	if namespaced := snapshotNamespaceGlobs(data); len(namespaced) > 0 {
		globs = append(globs, namespaced[0])
	}
	for _, glob := range globs {
		accepted, err := c.probeRepo(ctx, strings.TrimSuffix(glob, "**")+"probe", SandboxCommitterUser, password)
		if err != nil {
			return fmt.Errorf("probe %s on %s: %w", SandboxCommitterUser, glob, err)
		}
		if !accepted {
			return fmt.Errorf("zot does not accept %s on %s yet", SandboxCommitterUser, glob)
		}
	}
	return nil
}
