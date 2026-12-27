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

package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	ctrlwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DatadogAgentPath is where the API server sends the creation of a Postgres
// instance Pod with Datadog monitoring for DatadogAgentInjector.
const DatadogAgentPath = "/mutate-v1-pod-datadog-agent"

// DatadogAgentImage is the Datadog Agent the sidecar runs, pinned by the
// digest of its multi-arch index (7.86.1, released 2026-12-09).
const DatadogAgentImage = "gcr.io/datadoghq/agent:7.86.1@sha256:a5f6622e5414351d36e23ee42ec9ffec40903c6425425e438bfac0d4986bd94b"

// DatadogAgentContainer is the sidecar's name.
const DatadogAgentContainer = "datadog-agent"

// CloudNativePG's names on an instance Pod, and the Cluster that controls it.
const (
	cnpgAPIVersion      = "postgresql.cnpg.io/v1"
	cnpgClusterKind     = "Cluster"
	cnpgPodRoleLabel    = "cnpg.io/podRole"
	cnpgPodRoleInstance = "instance"
	cnpgDataVolume      = "pgdata"
)

// The agent's own volumes: its checks, from the agent Secret, and the two
// directories it writes, since its root filesystem is read-only.
const (
	datadogConfVolume = "datadog-agent-conf"
	datadogRunVolume  = "datadog-agent-run"
	datadogTmpVolume  = "datadog-agent-tmp"
	datadogConfPath   = "/etc/datadog-agent/bex.d"
	datadogRunPath    = "/opt/datadog-agent/run"
)

// datadogAgentSupervisor runs the agent and starts it again ten seconds
// after it exits, so the container never stops. A stopped container makes
// the Pod not Ready, which takes the database out of its Service and, for a
// primary with a standby, starts a failover: the agent must never cost the
// database its availability. TERM, which the kubelet sends to stop the Pod,
// stops the agent and ends the loop at once; the shell would otherwise keep
// the Pod for CloudNativePG's whole 30-minute grace period.
const datadogAgentSupervisor = `trap 'kill -TERM "$pid" 2>/dev/null; exit 0' TERM INT
while :; do
  agent run & pid=$!
  wait "$pid"
  sleep 10 & wait "$!"
done`

// datadogAgentSettings turn off everything the agent does beyond the five
// checks: logs, APM, DogStatsD, process collection, remote configuration,
// inventories and host details, its own telemetry, and every container,
// Kubernetes and security feature. Its auth token and IPC certificate go to
// its writable run directory.
var datadogAgentSettings = append([]corev1.EnvVar{
	{Name: "DD_CONFD_PATH", Value: datadogConfPath},
	{Name: "DD_AUTH_TOKEN_FILE_PATH", Value: datadogRunPath + "/auth_token"},
	{Name: "DD_IPC_CERT_FILE_PATH", Value: datadogRunPath + "/ipc_cert.pem"},
	{Name: "DD_DISABLE_FILE_LOGGING", Value: "true"},
	{Name: "DD_CHECK_RUNNERS", Value: "1"},
}, datadogAgentOff(
	"DD_AUTOCONFIG_FROM_ENVIRONMENT",
	"DD_LOGS_ENABLED",
	"DD_APM_ENABLED",
	"DD_USE_DOGSTATSD",
	"DD_PROCESS_CONFIG_RUN_IN_CORE_AGENT_ENABLED",
	"DD_PROCESS_CONFIG_PROCESS_COLLECTION_ENABLED",
	"DD_PROCESS_CONFIG_CONTAINER_COLLECTION_ENABLED",
	"DD_PROCESS_CONFIG_PROCESS_DISCOVERY_ENABLED",
	"DD_REMOTE_CONFIGURATION_ENABLED",
	"DD_REMOTE_UPDATES",
	"DD_INVENTORIES_ENABLED",
	"DD_ENABLE_GOHAI",
	"DD_AGENT_TELEMETRY_ENABLED",
	"DD_TELEMETRY_ENABLED",
	"DD_ORCHESTRATOR_EXPLORER_ENABLED",
	"DD_CLUSTER_AGENT_ENABLED",
	"DD_CONTAINER_IMAGE_ENABLED",
	"DD_CONTAINER_LIFECYCLE_ENABLED",
	"DD_SBOM_ENABLED",
	"DD_RUNTIME_SECURITY_CONFIG_ENABLED",
	"DD_COMPLIANCE_CONFIG_ENABLED",
)...)

// datadogAgentOff sets each of names to false.
func datadogAgentOff(names ...string) []corev1.EnvVar {
	out := make([]corev1.EnvVar, 0, len(names))
	for _, name := range names {
		out = append(out, corev1.EnvVar{Name: name, Value: "false"})
	}
	return out
}

// datadogAgentResources are the sidecar's, equal requests and limits so the
// Pod keeps the Guaranteed class its PostgreSQL has. The agent idled at
// 107 MiB and 10m on dev-6 (w6/m1097 t001); every limit is set, as the
// workspace LimitRange's maxima require of a container it did not default.
var datadogAgentResources = corev1.ResourceRequirements{
	Requests: corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse("100m"),
		corev1.ResourceMemory:           resource.MustParse("256Mi"),
		corev1.ResourceEphemeralStorage: resource.MustParse("64Mi"),
	},
	Limits: corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse("100m"),
		corev1.ResourceMemory:           resource.MustParse("256Mi"),
		corev1.ResourceEphemeralStorage: resource.MustParse("1Gi"),
	},
}

// DatadogAgentInjector is a mutating admission webhook that adds the Datadog
// agent to an instance Pod of a Postgres with Datadog monitoring, as Render's
// agent runs "alongside your Render Postgres instance" (render.com/docs/datadog,
// w6/m1097). The Database controller marks the Pods through the Cluster's
// inheritedMetadata (LabelDatadogAgent and the Datadog annotations). The
// agent joins only a Pod a CloudNativePG Cluster controls, and reads only the
// two Secrets named as one database's; a Pod without the mark, one already
// carrying the agent, or one whose mark is incomplete is admitted as it is.
// A Pod marked with the plan's RAM and CPU also gets the reader the agent's
// CPU and memory checks read the plan from, in a process namespace the Pod
// shares (datadog_proc.go, w6/m1157).
// CloudNativePG compares a Pod with the spec it generated (its
// cnpg.io/podSpec annotation), not with the live Pod, so the added
// containers never make it roll the Pod.
type DatadogAgentInjector struct{}

// Handle implements admission.Handler.
func (DatadogAgentInjector) Handle(_ context.Context, req admission.Request) admission.Response {
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return admission.Errored(http.StatusBadRequest, fmt.Errorf("decode pod: %w", err))
	}
	if !AddDatadogAgent(&pod) {
		return admission.Allowed("no Datadog agent to add")
	}
	return patchResponse(req, &pod)
}

// AddDatadogAgent adds the agent to pod when its marks call for one, and
// reports whether it did.
func AddDatadogAgent(pod *corev1.Pod) bool {
	if pod.Labels[appv1alpha1.LabelDatadogAgent] != appv1alpha1.DatadogAgentEnabled || pod.Labels[cnpgPodRoleLabel] != cnpgPodRoleInstance {
		return false
	}
	if owner := metav1.GetControllerOf(pod); owner == nil || owner.APIVersion != cnpgAPIVersion || owner.Kind != cnpgClusterKind {
		return false
	}
	if slices.ContainsFunc(pod.Spec.Containers, func(c corev1.Container) bool { return c.Name == DatadogAgentContainer }) {
		return false
	}
	if !slices.ContainsFunc(pod.Spec.Volumes, func(v corev1.Volume) bool { return v.Name == cnpgDataVolume }) {
		return false
	}
	ann := pod.Annotations
	site, ok := appv1alpha1.DatadogSites[ann[appv1alpha1.AnnotationDatadogSite]]
	keySecret, agentSecret, databaseID := ann[appv1alpha1.AnnotationDatadogAPIKeySecret], ann[appv1alpha1.AnnotationDatadogAgentSecret], ann[appv1alpha1.AnnotationDatadogDatabaseID]
	if !ok || databaseID == "" || !appv1alpha1.AreDatadogSecretNames(agentSecret, keySecret) {
		return false
	}
	env := make([]corev1.EnvVar, 0, 3+len(datadogAgentSettings))
	env = append(env,
		corev1.EnvVar{Name: "DD_SITE", Value: site},
		corev1.EnvVar{Name: "DD_TAGS", Value: "database-id:" + databaseID},
		// The Pod's name, one host per instance: in its own UTS namespace the
		// agent trusts no hostname it detects.
		corev1.EnvVar{Name: "DD_HOSTNAME", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}}},
	)
	items := make([]corev1.KeyToPath, 0, len(appv1alpha1.DatadogAgentCheckFiles))
	for _, check := range appv1alpha1.DatadogAgentCheckFiles {
		items = append(items, corev1.KeyToPath{Key: check, Path: check})
	}
	agent := corev1.Container{
		Name:    DatadogAgentContainer,
		Image:   DatadogAgentImage,
		Command: []string{"/bin/sh", "-c", datadogAgentSupervisor},
		// The key's Secret holds DD_API_KEY alone. Both Secrets are optional:
		// one that is missing costs the agent its key or its checks, never
		// PostgreSQL its start.
		EnvFrom:   []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: keySecret}, Optional: new(true)}}},
		Env:       append(env, datadogAgentSettings...),
		Resources: *datadogAgentResources.DeepCopy(),
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: new(false),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			Privileged:               new(false),
			ReadOnlyRootFilesystem:   new(true),
			RunAsNonRoot:             new(true),
			SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: cnpgDataVolume, MountPath: appv1alpha1.DatadogAgentDataPath, ReadOnly: true},
			{Name: datadogConfVolume, MountPath: datadogConfPath, ReadOnly: true},
			{Name: datadogRunVolume, MountPath: datadogRunPath},
			{Name: datadogTmpVolume, MountPath: "/tmp"},
		},
	}
	// With the plan's figures, the reader beside the agent writes the /proc
	// it reads (datadog_proc.go); without them, the agent reads the node's.
	addDatadogProc(pod, &agent)
	pod.Spec.Containers = append(pod.Spec.Containers, agent)
	pod.Spec.Volumes = append(pod.Spec.Volumes,
		corev1.Volume{Name: datadogConfVolume, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: agentSecret, Items: items, Optional: new(true)}}},
		corev1.Volume{Name: datadogRunVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		corev1.Volume{Name: datadogTmpVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
	)
	return true
}

// RegisterDatadogAgent serves DatadogAgentInjector on the manager's webhook
// server.
func RegisterDatadogAgent(mgr manager.Manager) {
	mgr.GetWebhookServer().Register(DatadogAgentPath, &ctrlwebhook.Admission{Handler: DatadogAgentInjector{}})
}
