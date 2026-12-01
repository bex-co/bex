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

	jsonpatch "github.com/evanphx/json-patch/v5"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/bex-co/bex/lego/types/renderenv"
)

func admitPod(t *testing.T, pod *corev1.Pod) admission.Response {
	t.Helper()
	raw, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	return InstanceIDStamper{}.Handle(context.Background(), admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Create, Object: runtime.RawExtension{Raw: raw},
	}})
}

func patched(t *testing.T, pod *corev1.Pod, resp admission.Response) *corev1.Pod {
	t.Helper()
	raw, _ := json.Marshal(pod)
	ops, _ := json.Marshal(resp.Patches)
	decoded, err := jsonpatch.DecodePatch(ops)
	if err != nil {
		t.Fatal(err)
	}
	p, err := decoded.Apply(raw)
	if err != nil {
		t.Fatal(err)
	}
	var out corev1.Pod
	if err := json.Unmarshal(p, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func tenantPod(name, generateName, serviceID string) *corev1.Pod {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, GenerateName: generateName, Labels: map[string]string{"app.bex.co/app": "tea-x-web"}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
	}
	if serviceID != "" {
		pod.Spec.Containers[0].Env = []corev1.EnvVar{{Name: "PORT", Value: "10000"}, {Name: renderenv.ServiceID, Value: serviceID}}
	}
	return pod
}

// w4/386: a ReplicaSet pod arrives with only generateName; the stamper picks
// the name and stamps the id derived from it, so RENDER_INSTANCE_ID equals the
// instance id every API surface reports for that pod.
func TestInstanceIDStamperNamesAndStampsAGeneratedPod(t *testing.T) {
	pod := tenantPod("", "tea-x-web-5ff6c9466c-", "srv-dbcad3603oos73cqipm0")
	resp := admitPod(t, pod)
	if !resp.Allowed || len(resp.Patches) == 0 {
		t.Fatalf("want an allowed patch, got %+v", resp)
	}
	out := patched(t, pod, resp)
	if !strings.HasPrefix(out.Name, "tea-x-web-5ff6c9466c-") || len(out.Name) != len("tea-x-web-5ff6c9466c-")+5 {
		t.Fatalf("name = %q, want generateName plus 5 characters", out.Name)
	}
	if got, want := out.Annotations[renderenv.InstanceIDAnnotation], renderenv.PublicInstanceID("srv-dbcad3603oos73cqipm0", out.Name); got != want {
		t.Fatalf("instance id annotation = %q, want %q", got, want)
	}
}

func TestInstanceIDStamperUsesAnExplicitName(t *testing.T) {
	pod := tenantPod("predeploy-tea-x-web-093ac3bvvcs9", "", "srv-abc")
	out := patched(t, pod, admitPod(t, pod))
	if out.Name != pod.Name {
		t.Fatalf("explicit name changed to %q", out.Name)
	}
	if out.Annotations[renderenv.InstanceIDAnnotation] != renderenv.PublicInstanceID("srv-abc", pod.Name) {
		t.Fatalf("annotation = %q", out.Annotations[renderenv.InstanceIDAnnotation])
	}
}

func TestInstanceIDStamperLeavesOtherPodsAlone(t *testing.T) {
	for name, pod := range map[string]*corev1.Pod{
		"no service id":  tenantPod("", "x-", ""),
		"no name at all": tenantPod("", "", "srv-abc"),
	} {
		resp := admitPod(t, pod)
		if !resp.Allowed || len(resp.Patches) != 0 {
			t.Errorf("%s: want allowed with no patch, got %+v", name, resp)
		}
	}
	// Already stamped with the right id and hostname: nothing to change.
	pod := tenantPod("web-1", "", "srv-abc")
	pod.Annotations = map[string]string{renderenv.InstanceIDAnnotation: renderenv.PublicInstanceID("srv-abc", "web-1")}
	pod.Spec.Hostname = renderenv.PublicInstanceID("srv-abc", "web-1")
	if resp := admitPod(t, pod); !resp.Allowed || len(resp.Patches) != 0 {
		t.Errorf("stamped pod: want no patch, got %+v", resp)
	}
}

// w4/629: the instance's hostname is its public id, the same string as
// RENDER_INSTANCE_ID, the instances API and the logs' instance label; a
// hostname the pod sets itself is kept.
func TestInstanceIDStamperNamesTheHostAfterTheInstance(t *testing.T) {
	pod := tenantPod("", "tea-x-web-5ff6c9466c-", "srv-dbcad3603oos73cqipm0")
	out := patched(t, pod, admitPod(t, pod))
	id := out.Annotations[renderenv.InstanceIDAnnotation]
	if out.Spec.Hostname != id || !strings.HasPrefix(id, "srv-dbcad3603oos73cqipm0-") {
		t.Fatalf("hostname = %q, want the instance id %q", out.Spec.Hostname, id)
	}

	own := tenantPod("web-1", "", "srv-dbcad3603oos73cqipm0")
	own.Spec.Hostname = "custom"
	if out := patched(t, own, admitPod(t, own)); out.Spec.Hostname != "custom" {
		t.Fatalf("an explicit hostname became %q", out.Spec.Hostname)
	}

	// A pod stamped before this change still gets its hostname.
	old := tenantPod("web-2", "", "srv-dbcad3603oos73cqipm0")
	old.Annotations = map[string]string{renderenv.InstanceIDAnnotation: renderenv.PublicInstanceID("srv-dbcad3603oos73cqipm0", "web-2")}
	if out := patched(t, old, admitPod(t, old)); out.Spec.Hostname != old.Annotations[renderenv.InstanceIDAnnotation] {
		t.Fatalf("hostname = %q on a pod stamped before", out.Spec.Hostname)
	}
}

// buildPod is a build Job's pod as the Job controller creates it: only a
// generateName, the App's and build labels, and no RENDER_SERVICE_ID.
func buildPod(job string) *corev1.Pod {
	pod := tenantPod("", job+"-", "")
	pod.Labels["app.bex.co/build"] = "tea-x-web"
	return pod
}

// w32/125: the API server cuts a generateName to 58 characters, which took the
// dash off a long build Job's pod name, so bex-api tied none of its lines to the
// build. The stamper names such a pod itself, whole, and stamps nothing else.
func TestInstanceIDStamperNamesABuildPodTheAPIServerWouldCut(t *testing.T) {
	job := "bld-tea-daif693dqjvc73e7as3g-qa-20261201-w32123-0ca1-gen-1" // 58 characters
	pod := buildPod(job)
	resp := admitPod(t, pod)
	if !resp.Allowed || len(resp.Patches) == 0 {
		t.Fatalf("want an allowed patch, got %+v", resp)
	}
	out := patched(t, pod, resp)
	suffix, ok := strings.CutPrefix(out.Name, job+"-")
	if !ok || len(suffix) != 5 || strings.Contains(suffix, "-") {
		t.Fatalf("name = %q, want %s- plus 5 characters", out.Name, job)
	}
	if len(out.Annotations) != 0 || out.Spec.Hostname != "" {
		t.Fatalf("a build pod got annotations %v and hostname %q, want neither", out.Annotations, out.Spec.Hostname)
	}
}

// A generateName the API server keeps whole is left to it, and so is a pod
// that already has its name.
func TestInstanceIDStamperLeavesAnUncutBuildPodToTheAPIServer(t *testing.T) {
	uncut := "bld-tea-daif693dqjvc73e7as3g-qa-20261201-w32123-0ca-gen-1" // generateName of 58
	named := buildPod("bld-tea-daif693dqjvc73e7as3g-qa-20261201-w32123-0ca1-gen-1")
	named.Name = "bld-tea-daif693dqjvc73e7as3g-qa-20261201-w32123-0ca1-gen-1-x2fz9"
	for name, pod := range map[string]*corev1.Pod{"58-character generateName": buildPod(uncut), "named": named} {
		if resp := admitPod(t, pod); !resp.Allowed || len(resp.Patches) != 0 {
			t.Errorf("%s: want allowed with no patch, got %+v", name, resp)
		}
	}
}
