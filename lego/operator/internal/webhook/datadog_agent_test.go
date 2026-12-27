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
	"strings"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// instancePod is a CloudNativePG instance Pod as the Database controller marks
// one with Datadog monitoring (database_datadog.go), controlled by its Cluster
// as CloudNativePG creates it.
func instancePod() *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "dpg-x-1",
			OwnerReferences: controlledBy("postgresql.cnpg.io/v1", "Cluster", "dpg-x"),
			Labels: map[string]string{
				cnpgPodRoleLabel:              cnpgPodRoleInstance,
				appv1alpha1.LabelDatadogAgent: appv1alpha1.DatadogAgentEnabled,
			},
			Annotations: map[string]string{
				appv1alpha1.AnnotationDatadogSite:         "EU1",
				appv1alpha1.AnnotationDatadogAPIKeySecret: "dpg-x-datadog-0011223344556677",
				appv1alpha1.AnnotationDatadogAgentSecret:  "dpg-x-datadog-agent",
				appv1alpha1.AnnotationDatadogDatabaseID:   "dpg-x",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "postgres"}},
			Volumes:    []corev1.Volume{{Name: cnpgDataVolume}},
		},
	}
}

func controlledBy(apiVersion, kind, name string) []metav1.OwnerReference {
	return []metav1.OwnerReference{{APIVersion: apiVersion, Kind: kind, Name: name, UID: "uid-1", Controller: new(true), BlockOwnerDeletion: new(true)}}
}

func admitDatadogPod(t *testing.T, pod *corev1.Pod) admission.Response {
	t.Helper()
	raw, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	return DatadogAgentInjector{}.Handle(context.Background(), admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Create, Object: runtime.RawExtension{Raw: raw},
	}})
}

func envValue(c corev1.Container, name string) (corev1.EnvVar, bool) {
	for _, e := range c.Env {
		if e.Name == name {
			return e, true
		}
	}
	return corev1.EnvVar{}, false
}

// TestDatadogAgentJoinsAMarkedInstancePod pins w6/m1097 t003: the agent joins
// a marked instance Pod reporting to the Pod's site, tagged with its database
// id, reading its key and checks from the database's Secrets, with the data
// volume read-only and no service account token, and sized so the Pod keeps
// the Guaranteed class.
func TestDatadogAgentJoinsAMarkedInstancePod(t *testing.T) {
	pod := instancePod()
	resp := admitDatadogPod(t, pod)
	if !resp.Allowed || len(resp.Patches) == 0 {
		t.Fatalf("marked instance Pod: allowed=%v patches=%d", resp.Allowed, len(resp.Patches))
	}
	got := patched(t, pod, resp)
	if len(got.Spec.Containers) != 2 || got.Spec.Containers[0].Name != "postgres" {
		t.Fatalf("containers = %+v", got.Spec.Containers)
	}
	agent := got.Spec.Containers[1]
	checkAgentContainer(t, agent)
	checkAgentVolumes(t, got, agent)

	// Admitted again (a reinvocation), the Pod gets no second agent.
	if resp := admitDatadogPod(t, got); len(resp.Patches) != 0 {
		t.Fatalf("second admission patched %d times", len(resp.Patches))
	}
}

// TestDatadogAgentSkipsUnmarkedPods: a Pod without the mark, one that is not
// an instance (an initdb or join Job's, a pooler's), one whose mark names an
// unknown site or misses a Secret, and one with no data volume are admitted
// unchanged.
func TestDatadogAgentSkipsUnmarkedPods(t *testing.T) {
	for name, mutate := range map[string]func(*corev1.Pod){
		"unmarked":        func(p *corev1.Pod) { delete(p.Labels, appv1alpha1.LabelDatadogAgent) },
		"initdb job":      func(p *corev1.Pod) { p.Labels[cnpgPodRoleLabel] = "" },
		"pooler":          func(p *corev1.Pod) { p.Labels[cnpgPodRoleLabel] = "pooler" },
		"unknown site":    func(p *corev1.Pod) { p.Annotations[appv1alpha1.AnnotationDatadogSite] = "AP1" },
		"no key Secret":   func(p *corev1.Pod) { delete(p.Annotations, appv1alpha1.AnnotationDatadogAPIKeySecret) },
		"no agent Secret": func(p *corev1.Pod) { delete(p.Annotations, appv1alpha1.AnnotationDatadogAgentSecret) },
		"no database id":  func(p *corev1.Pod) { delete(p.Annotations, appv1alpha1.AnnotationDatadogDatabaseID) },
		"no data volume":  func(p *corev1.Pod) { p.Spec.Volumes = nil },
		"agent already on": func(p *corev1.Pod) {
			p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: DatadogAgentContainer})
		},
	} {
		pod := instancePod()
		mutate(pod)
		if resp := admitDatadogPod(t, pod); !resp.Allowed || len(resp.Patches) != 0 {
			t.Errorf("%s: allowed=%v patches=%d, want unchanged", name, resp.Allowed, len(resp.Patches))
		}
	}
}

// TestDatadogAgentJoinsOnlyAClustersOwnPods: a marked Pod that no
// CloudNativePG Cluster controls, or whose Secrets are not named as one
// database's, is admitted unchanged, with the plan's marks or without them.
func TestDatadogAgentJoinsOnlyAClustersOwnPods(t *testing.T) {
	for name, mutate := range map[string]func(*corev1.Pod){
		"a ReplicaSet's":                       func(p *corev1.Pod) { p.OwnerReferences = controlledBy("apps/v1", "ReplicaSet", "dpg-x") },
		"no owner":                             func(p *corev1.Pod) { p.OwnerReferences = nil },
		"a Cluster that is not its controller": func(p *corev1.Pod) { p.OwnerReferences[0].Controller = nil },
		"another group's Cluster":              func(p *corev1.Pod) { p.OwnerReferences = controlledBy("cluster.x-k8s.io/v1beta2", "Cluster", "dpg-x") },
		"another CloudNativePG kind":           func(p *corev1.Pod) { p.OwnerReferences = controlledBy("postgresql.cnpg.io/v1", "Pooler", "dpg-x") },
		"another key Secret":                   func(p *corev1.Pod) { p.Annotations[appv1alpha1.AnnotationDatadogAPIKeySecret] = "another-secret" },
		"another agent Secret":                 func(p *corev1.Pod) { p.Annotations[appv1alpha1.AnnotationDatadogAgentSecret] = "another-secret" },
		"another database's key Secret": func(p *corev1.Pod) {
			p.Annotations[appv1alpha1.AnnotationDatadogAPIKeySecret] = "dpg-y-datadog-0011223344556677"
		},
	} {
		for _, pod := range []*corev1.Pod{instancePod(), plannedPod()} {
			mutate(pod)
			if resp := admitDatadogPod(t, pod); !resp.Allowed || len(resp.Patches) != 0 {
				t.Errorf("%s: allowed=%v patches=%d, want unchanged", name, resp.Allowed, len(resp.Patches))
			}
		}
	}
}

// TestDatadogAgentJoinsAReadReplicasPod: a read replica's Cluster has a name
// of its own and its primary's two Secrets (database_replicas.go), and its
// Pods get the agent, tagged with the replica's id.
func TestDatadogAgentJoinsAReadReplicasPod(t *testing.T) {
	pod := instancePod()
	replica := appv1alpha1.ReadReplicaID("dpg-x", "reporting")
	pod.OwnerReferences = controlledBy("postgresql.cnpg.io/v1", "Cluster", replica)
	pod.Annotations[appv1alpha1.AnnotationDatadogDatabaseID] = replica
	got := patched(t, pod, admitDatadogPod(t, pod))
	if len(got.Spec.Containers) != 2 || got.Spec.Containers[1].Name != DatadogAgentContainer {
		t.Fatalf("containers = %v, want the agent", containerNames(got))
	}
	if e, _ := envValue(got.Spec.Containers[1], "DD_TAGS"); e.Value != "database-id:"+replica {
		t.Errorf("DD_TAGS = %+v, want the replica's id", e)
	}
}

// checkAgentContainer checks the agent's image, settings, resources, security
// and command.
func checkAgentContainer(t *testing.T, agent corev1.Container) {
	t.Helper()
	if agent.Name != DatadogAgentContainer || agent.Image != DatadogAgentImage || !strings.Contains(DatadogAgentImage, "@sha256:") {
		t.Fatalf("agent container = %s %s", agent.Name, agent.Image)
	}
	for name, want := range map[string]string{"DD_SITE": "datadoghq.eu", "DD_TAGS": "database-id:dpg-x", "DD_CONFD_PATH": datadogConfPath, "DD_LOGS_ENABLED": "false", "DD_APM_ENABLED": "false"} {
		if e, ok := envValue(agent, name); !ok || e.Value != want {
			t.Errorf("%s = %+v, want %q", name, e, want)
		}
	}
	if e, _ := envValue(agent, "DD_HOSTNAME"); e.ValueFrom == nil || e.ValueFrom.FieldRef.FieldPath != "metadata.name" {
		t.Errorf("DD_HOSTNAME = %+v, want the Pod's name", e)
	}
	if len(agent.EnvFrom) != 1 || agent.EnvFrom[0].SecretRef.Name != "dpg-x-datadog-0011223344556677" || !*agent.EnvFrom[0].SecretRef.Optional {
		t.Errorf("envFrom = %+v, want the optional key Secret", agent.EnvFrom)
	}
	req, lim := agent.Resources.Requests, agent.Resources.Limits
	if req.Cpu().IsZero() || req.Memory().IsZero() || req.Cpu().Cmp(*lim.Cpu()) != 0 || req.Memory().Cmp(*lim.Memory()) != 0 {
		t.Errorf("resources = %+v, want equal CPU and memory requests and limits", agent.Resources)
	}
	if agent.Resources.Limits.StorageEphemeral().IsZero() {
		t.Error("no ephemeral-storage limit: the workspace LimitRange's maximum refuses the Pod")
	}
	sc := agent.SecurityContext
	if sc == nil || !*sc.ReadOnlyRootFilesystem || !*sc.RunAsNonRoot || *sc.AllowPrivilegeEscalation || len(sc.Capabilities.Drop) != 1 {
		t.Errorf("securityContext = %+v", sc)
	}
	if !strings.Contains(agent.Command[2], "trap") || !strings.Contains(agent.Command[2], "agent run") {
		t.Errorf("command = %q, want the supervisor loop", agent.Command)
	}
}

// checkAgentVolumes checks the agent's mounts and the volumes behind them.
func checkAgentVolumes(t *testing.T, got *corev1.Pod, agent corev1.Container) {
	t.Helper()
	mounts := map[string]corev1.VolumeMount{}
	for _, m := range agent.VolumeMounts {
		mounts[m.Name] = m
	}
	if m := mounts[cnpgDataVolume]; m.MountPath != appv1alpha1.DatadogAgentDataPath || !m.ReadOnly {
		t.Errorf("data mount = %+v, want read-only at %s", m, appv1alpha1.DatadogAgentDataPath)
	}
	if len(mounts) != 4 {
		t.Errorf("mounts = %+v, want data, checks, run and tmp only (no service account token)", agent.VolumeMounts)
	}
	var conf *corev1.Volume
	for i := range got.Spec.Volumes {
		if got.Spec.Volumes[i].Name == datadogConfVolume {
			conf = &got.Spec.Volumes[i]
		}
	}
	if conf == nil || conf.Secret.SecretName != "dpg-x-datadog-agent" || !*conf.Secret.Optional || len(conf.Secret.Items) != 5 {
		t.Fatalf("checks volume = %+v, want the optional agent Secret's five check files", conf)
	}
	for _, item := range conf.Secret.Items {
		if item.Key == "password" || item.Key == "username" {
			t.Errorf("the agent mounts %s", item.Key)
		}
	}
}

// plannedPod is instancePod as the Database controller marks it since
// w6/m1157, with its plan's RAM and CPU, and CloudNativePG's PostgreSQL
// image.
func plannedPod() *corev1.Pod {
	pod := instancePod()
	pod.Annotations[appv1alpha1.AnnotationDatadogPlanMemory] = "256Mi"
	pod.Annotations[appv1alpha1.AnnotationDatadogPlanCPU] = "100m"
	pod.Spec.Containers[0].Image = "ghcr.io/cloudnative-pg/postgresql:18.6-system-trixie"
	return pod
}

// TestDatadogAgentReadsThePlanFromAReader pins w6/m1157 t002: a Pod marked
// with the plan shares its process namespace with a reader at PostgreSQL's
// uid, which runs the Pod's PostgreSQL image and writes the plan's figures
// into a directory the agent reads as its HOST_PROC, under a uid of its own.
func TestDatadogAgentReadsThePlanFromAReader(t *testing.T) {
	pod := plannedPod()
	got := patched(t, pod, admitDatadogPod(t, pod))
	if got.Spec.ShareProcessNamespace == nil || !*got.Spec.ShareProcessNamespace {
		t.Fatal("the Pod does not share its process namespace")
	}
	if len(got.Spec.Containers) != 3 || got.Spec.Containers[1].Name != DatadogProcContainer || got.Spec.Containers[2].Name != DatadogAgentContainer {
		t.Fatalf("containers = %v, want postgres, the reader, then the agent", containerNames(got))
	}
	reader, agent := got.Spec.Containers[1], got.Spec.Containers[2]
	checkAgentContainer(t, agent)
	checkReaderContainer(t, reader, pod.Spec.Containers[0].Image)
	checkAgentReadsTheReader(t, agent)
	if m := procMount(t, reader); m.MountPath != datadogProcMount || m.ReadOnly {
		t.Errorf("reader mount = %+v, want %s writable", m, datadogProcMount)
	}
	if len(reader.VolumeMounts) != 1 || len(agent.VolumeMounts) != 5 {
		t.Errorf("mounts: reader %+v, agent %+v; want nothing else, and no service account token", reader.VolumeMounts, agent.VolumeMounts)
	}
	for _, v := range got.Spec.Volumes {
		if v.Name == datadogProcVolume && (v.EmptyDir == nil || v.EmptyDir.Medium != corev1.StorageMediumMemory) {
			t.Errorf("%s volume = %+v, want an emptyDir in memory", datadogProcVolume, v)
		}
	}

	// Admitted again (a reinvocation), the Pod gets no second reader.
	if resp := admitDatadogPod(t, got); len(resp.Patches) != 0 {
		t.Fatalf("second admission patched %d times", len(resp.Patches))
	}
}

// checkReaderContainer checks the reader's image, command, plan, security
// and resources.
func checkReaderContainer(t *testing.T, reader corev1.Container, postgresImage string) {
	t.Helper()
	if reader.Image != postgresImage || reader.Command[2] != datadogProcReader {
		t.Errorf("reader = %s %q, want the PostgreSQL image running the reader", reader.Image, reader.Command)
	}
	for name, want := range map[string]string{"DATADOG_PLAN_MEMORY": "268435456", "DATADOG_PLAN_CPU": "100", "DATADOG_PROC_DIR": datadogProcPath} {
		if e, ok := envValue(reader, name); !ok || e.Value != want {
			t.Errorf("reader %s = %+v, want %q", name, e, want)
		}
	}
	sc := reader.SecurityContext
	if sc == nil || *sc.RunAsUser != 26 || *sc.RunAsGroup != 26 || !*sc.ReadOnlyRootFilesystem || !*sc.RunAsNonRoot || *sc.AllowPrivilegeEscalation ||
		len(sc.Capabilities.Drop) != 1 || sc.Capabilities.Drop[0] != "ALL" || len(sc.Capabilities.Add) != 0 {
		t.Errorf("reader securityContext = %+v, want PostgreSQL's uid and gid and nothing more", sc)
	}
	req, lim := reader.Resources.Requests, reader.Resources.Limits
	if req.Cpu().IsZero() || req.Memory().IsZero() || req.Cpu().Cmp(*lim.Cpu()) != 0 || req.Memory().Cmp(*lim.Memory()) != 0 || lim.StorageEphemeral().IsZero() {
		t.Errorf("reader resources = %+v, want equal CPU and memory requests and limits and an ephemeral-storage limit", reader.Resources)
	}
}

// checkAgentReadsTheReader checks that the agent runs under a uid of its
// own and reads the reader's directory, read-only, as its HOST_PROC.
func checkAgentReadsTheReader(t *testing.T, agent corev1.Container) {
	t.Helper()
	if agent.SecurityContext.RunAsUser == nil || *agent.SecurityContext.RunAsUser == 26 {
		t.Errorf("agent runAsUser = %v, want a uid other than PostgreSQL's", agent.SecurityContext.RunAsUser)
	}
	for name, want := range map[string]string{"HOST_PROC": datadogProcPath, "HOST_PROC_MOUNTINFO": "/proc/self/mountinfo"} {
		if e, ok := envValue(agent, name); !ok || e.Value != want {
			t.Errorf("agent %s = %+v, want %q", name, e, want)
		}
	}
	if m := procMount(t, agent); m.MountPath != datadogProcMount || !m.ReadOnly {
		t.Errorf("agent mount = %+v, want %s read-only", m, datadogProcMount)
	}
}

func procMount(t *testing.T, c corev1.Container) corev1.VolumeMount {
	t.Helper()
	for _, m := range c.VolumeMounts {
		if m.Name == datadogProcVolume {
			return m
		}
	}
	t.Fatalf("%s does not mount %s", c.Name, datadogProcVolume)
	return corev1.VolumeMount{}
}

// TestDatadogAgentWithoutThePlanReadsTheNode: a Pod marked before the
// controller added the plan, or with a plan it cannot read, or with no
// PostgreSQL container to take the image of, gets the agent as before: no
// reader, no shared process namespace, and the Pod's own uid.
func TestDatadogAgentWithoutThePlanReadsTheNode(t *testing.T) {
	for name, mutate := range map[string]func(*corev1.Pod){
		"no plan": func(p *corev1.Pod) {
			delete(p.Annotations, appv1alpha1.AnnotationDatadogPlanMemory)
			delete(p.Annotations, appv1alpha1.AnnotationDatadogPlanCPU)
		},
		"no plan CPU":    func(p *corev1.Pod) { delete(p.Annotations, appv1alpha1.AnnotationDatadogPlanCPU) },
		"no plan memory": func(p *corev1.Pod) { delete(p.Annotations, appv1alpha1.AnnotationDatadogPlanMemory) },
		"zero CPU":       func(p *corev1.Pod) { p.Annotations[appv1alpha1.AnnotationDatadogPlanCPU] = "0" },
		"bad memory":     func(p *corev1.Pod) { p.Annotations[appv1alpha1.AnnotationDatadogPlanMemory] = "a lot" },
		"no postgres":    func(p *corev1.Pod) { p.Spec.Containers[0].Name = "server" },
	} {
		pod := plannedPod()
		mutate(pod)
		got := patched(t, pod, admitDatadogPod(t, pod))
		if got.Spec.ShareProcessNamespace != nil || len(got.Spec.Containers) != 2 || got.Spec.Containers[1].Name != DatadogAgentContainer {
			t.Errorf("%s: shareProcessNamespace=%v containers=%v, want the agent alone", name, got.Spec.ShareProcessNamespace, containerNames(got))
			continue
		}
		agent := got.Spec.Containers[1]
		if _, ok := envValue(agent, "HOST_PROC"); ok || agent.SecurityContext.RunAsUser != nil {
			t.Errorf("%s: agent HOST_PROC or runAsUser set without a reader", name)
		}
		checkAgentVolumes(t, got, agent)
	}
}

func containerNames(pod *corev1.Pod) []string {
	names := make([]string, 0, len(pod.Spec.Containers))
	for _, c := range pod.Spec.Containers {
		names = append(names, c.Name)
	}
	return names
}
