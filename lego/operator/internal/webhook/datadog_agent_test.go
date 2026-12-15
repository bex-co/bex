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
// one with Datadog monitoring (database_datadog.go).
func instancePod() *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "dpg-x-1",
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
