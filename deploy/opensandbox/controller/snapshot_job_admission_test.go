// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// opensandbox-controller-test.yml copies this file into the pinned upstream's
// internal/controller, beside the code bex's patches change.
package controller

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	sandboxv1alpha1 "github.com/alibaba/OpenSandbox/sandbox-k8s/apis/sandbox/v1alpha1"
)

// bexFile opens a file of the bex checkout.
func bexFile(t *testing.T, path string) io.Reader {
	t.Helper()
	file, err := os.Open(filepath.Join(os.Getenv("BEX_CHECKOUT"), path))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return file
}

// Every Job this controller builds under production's flags passes production's
// admission policy. Without that, sandboxes stop being saved.
func TestSnapshotJobsPassProductionAdmission(t *testing.T) {
	ctx := context.Background()
	env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
	config, err := env.Start()
	require.NoError(t, err)
	t.Cleanup(func() { _ = env.Stop() })
	admin, err := client.New(config, client.Options{Scheme: scheme.Scheme})
	require.NoError(t, err)

	var pod *corev1.Pod
	r, pause, _ := dockerCommitJob(t, func(p *corev1.Pod) { pod = p })
	// Decoded in Argo CD's order, so a production value replaces the base's.
	var values struct {
		Controller struct {
			Snapshot struct {
				JobNamespace         string `json:"jobNamespace"`
				Registry             string `json:"registry"`
				RegistryInsecure     bool   `json:"registryInsecure"`
				FreezeFirstPause     bool   `json:"freezeFirstPause"`
				ImageCommitterImage  string `json:"imageCommitterImage"`
				SnapshotPushSecret   string `json:"snapshotPushSecret"`
				ContainerdSocketPath string `json:"containerdSocketPath"`
			} `json:"snapshot"`
		} `json:"controller"`
	}
	for _, path := range []string{
		"deploy/gitops/base/values/opensandbox-controller.values.yaml",
		"deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml",
	} {
		require.NoError(t, yaml.NewYAMLOrJSONDecoder(bexFile(t, path), 4096).Decode(&values))
	}
	flags := values.Controller.Snapshot
	r.SnapshotJobNamespace, r.FreezeFirstPause = flags.JobNamespace, flags.FreezeFirstPause
	r.SnapshotRegistry, r.SnapshotRegistryInsecure = flags.Registry, flags.RegistryInsecure
	r.ImageCommitterImage, r.SnapshotPushSecret = flags.ImageCommitterImage, flags.SnapshotPushSecret
	r.ContainerdSocketPath = flags.ContainerdSocketPath
	require.True(t, r.FreezeFirstPause)
	require.NotEmpty(t, r.SnapshotPushSecret)

	policy := yaml.NewYAMLOrJSONDecoder(bexFile(t, "deploy/gitops/overlays/prod/sandbox-snapshot-job-admission.yaml"), 4096)
	for {
		object := &unstructured.Unstructured{}
		if err := policy.Decode(object); errors.Is(err, io.EOF) {
			break
		} else {
			require.NoError(t, err)
		}
		// The stricter policy only records on production so far; here it refuses.
		if object.GetKind() == "ValidatingAdmissionPolicyBinding" {
			require.NoError(t, unstructured.SetNestedStringSlice(object.Object, []string{"Deny"}, "spec", "validationActions"))
		}
		require.NoError(t, admin.Create(ctx, object))
	}
	require.NoError(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: r.SnapshotJobNamespace}}))
	asController := rest.CopyConfig(config)
	asController.Impersonate = rest.ImpersonationConfig{
		UserName: "system:serviceaccount:opensandbox-system:opensandbox-controller-manager",
		Groups:   []string{"system:masters"}, // RBAC is not under test
	}
	controller, err := client.New(asController, client.Options{Scheme: scheme.Scheme})
	require.NoError(t, err)

	// The upstream tests' snapshots, in a workspace's sandbox namespace and with
	// the image names the controller gives them under production's registry.
	live := jobNamespaceTestSnapshot("live", "")
	for _, snapshot := range []*sandboxv1alpha1.SandboxSnapshot{pause, live} {
		snapshot.Namespace = "tea-00000000000000000000-sandbox"
		for i, container := range snapshot.Status.Containers {
			sandbox := &sandboxv1alpha1.BatchSandbox{ObjectMeta: metav1.ObjectMeta{Name: snapshot.Spec.SandboxName, Generation: 2}}
			snapshot.Status.Containers[i].ImageURI = r.snapshotImageURI(snapshot, sandbox, container.ContainerName)
		}
	}
	for _, node := range []string{"bex-sandbox-2rntg-6hhdw", "bm-bex-3121194"} {
		pause.Status.SourceNodeName, live.Status.SourceNodeName = node, node
		jobs := map[string]*batchv1.Job{}
		build := func(name string, job *batchv1.Job, err error) *batchv1.Job {
			require.NoError(t, err)
			jobs[name] = job
			return job
		}
		job, err := r.buildCommitJob(pause)
		build("pause", job, err)
		job, err = r.buildCommitJob(pause)
		addDockerData(build("pause with Docker's data", job, err), pod)
		require.Len(t, job.Spec.Template.Spec.Volumes, 4, "the Docker volume")
		job, err = r.buildCommitJob(live)
		build("live snapshot", job, err)
		for _, verb := range []settleVerb{settleThaw, settleStop} {
			job, err = r.buildSettleJob(pause, verb)
			build(string(verb), job, err)
		}

		elsewhere := jobs["pause"].DeepCopy()
		elsewhere.Spec.Template.Spec.NodeName = "bex-control-plane-4sf4g"
		require.Eventually(t, func() bool {
			err := controller.Create(ctx, elsewhere.DeepCopy(), client.DryRunAll)
			return err != nil && strings.Contains(err.Error(), "bex-sandbox-snapshot-jobs")
		}, 20*time.Second, 100*time.Millisecond, "the policy's binding must become active")
		for name, job := range jobs {
			require.NoError(t, controller.Create(ctx, job, client.DryRunAll), "%s on %s", name, node)
		}
	}
}
