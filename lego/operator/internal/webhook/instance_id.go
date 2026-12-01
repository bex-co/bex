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
	"time"

	corev1 "k8s.io/api/core/v1"
	utilrand "k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	ctrlwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/bex-co/bex/lego/types/renderenv"
)

// InstanceIDPath is where the API server sends tenant pod creations for
// InstanceIDStamper.
const InstanceIDPath = "/mutate-v1-pod-instance-id"

// InstanceIDStamper is a mutating admission webhook that stamps a tenant pod
// with its public instance id, so RENDER_INSTANCE_ID (read from the annotation
// through the downward API) equals the id GET /v1/services/{id}/instances, logs
// and metrics report for it (w4/386). The id is derived from the pod name, which
// a ReplicaSet or Job leaves to generateName; the API server fills a missing
// name only after mutating admission and keeps one a webhook set, so the stamper
// picks the name itself when it is still empty. The service id is the pod's own
// literal RENDER_SERVICE_ID, which web, cron and pre-deploy pods all carry.
//
// A pod with no service id, such as a build Job's, gets no instance id, but the
// stamper still names it when the API server would cut its generateName
// (w32/125): the API server keeps only the first 58 characters, which drops a
// long Job name's separating dash, and bex-api ties a build pod's lines to its
// build by the whole `<Job>-<suffix>` name.
//
// The id ends in 5 characters, as Render's does (w4/m736), so two pods of one
// service can draw the same one. When the stamper picks the name, it draws
// again while a pod of the same service in the namespace already holds the
// id (drawName), which keeps RENDER_INSTANCE_ID equal to the id bex-api lists
// for the pod. A fixed name, or two pods admitted at once, can still collide:
// bex-api then lengthens both pods' ids in its answers, and the env var keeps
// the 5-character form.
type InstanceIDStamper struct {
	// Pods reads the namespace's pods for drawName. Nil skips the check.
	Pods client.Reader
}

// The API server's generated pod names (k8s.io/apiserver/pkg/storage/names):
// generateName cut to 58 characters, then 5 random ones.
const (
	generatedSuffixLength = 5
	maxGeneratedNameBase  = validation.DNS1123LabelMaxLength - generatedSuffixLength
)

// siblingListTimeout bounds drawName's read of the namespace's pods, well
// inside the webhook's 5-second timeout: a slow cache costs a redraw check,
// never the pod's admission.
const siblingListTimeout = time.Second

// maxNameDraws bounds drawName's redraws. A redraw is needed about once in
// 33 million admissions per live sibling, so the bound only guards a broken
// random source.
const maxNameDraws = 8

// Handle implements admission.Handler.
func (s InstanceIDStamper) Handle(ctx context.Context, req admission.Request) admission.Response {
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return admission.Errored(http.StatusBadRequest, fmt.Errorf("decode pod: %w", err))
	}
	serviceID := podServiceID(&pod)
	if serviceID == "" {
		if pod.Name != "" || len(pod.GenerateName) <= maxGeneratedNameBase {
			return admission.Allowed("no RENDER_SERVICE_ID")
		}
		pod.Name = generatedName(pod.GenerateName)
		return patchResponse(req, &pod)
	}
	if pod.Name == "" {
		if pod.GenerateName == "" {
			return admission.Allowed("pod has no name to derive from")
		}
		pod.Name = s.drawName(ctx, req.Namespace, serviceID, pod.GenerateName)
	}
	want := renderenv.PublicInstanceID(serviceID, pod.Name)
	// The process sees the same id as its hostname, as a Render instance's
	// hostname is named after its service (w4/629): frameworks name an
	// instance by it. A hostname the pod already sets is kept, and so is the
	// pod name's when the id is no DNS label.
	nameHost := pod.Spec.Hostname == "" && len(validation.IsDNS1123Label(want)) == 0
	if pod.Annotations[renderenv.InstanceIDAnnotation] == want && !nameHost {
		return admission.Allowed("instance id already stamped")
	}
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	pod.Annotations[renderenv.InstanceIDAnnotation] = want
	if nameHost {
		pod.Spec.Hostname = want
	}
	return patchResponse(req, &pod)
}

// generatedName is the name the API server's generator gives a pod that has
// only generateName, without its cut: the whole generateName, then the same
// random suffix.
func generatedName(generateName string) string {
	return generateName + utilrand.String(generatedSuffixLength)
}

// drawName is generatedName, drawn again while the name's instance id is one
// a pod of the same service in namespace already holds. Without a reader, or
// when the read fails, the first draw stands.
func (s InstanceIDStamper) drawName(ctx context.Context, namespace, serviceID, generateName string) string {
	name := generatedName(generateName)
	if s.Pods == nil {
		return name
	}
	ctx, cancel := context.WithTimeout(ctx, siblingListTimeout)
	defer cancel()
	var pods corev1.PodList
	// Read-only, so the cache's objects are read in place, not copied.
	if err := s.Pods.List(ctx, &pods, client.InNamespace(namespace), client.UnsafeDisableDeepCopy); err != nil {
		return name
	}
	taken := make(map[string]bool, len(pods.Items))
	for i := range pods.Items {
		if podServiceID(&pods.Items[i]) == serviceID {
			taken[renderenv.PublicInstanceID(serviceID, pods.Items[i].Name)] = true
		}
	}
	for range maxNameDraws {
		if !taken[renderenv.PublicInstanceID(serviceID, name)] {
			break
		}
		name = generatedName(generateName)
	}
	return name
}

// patchResponse admits req's pod as pod.
func patchResponse(req admission.Request, pod *corev1.Pod) admission.Response {
	stamped, err := json.Marshal(pod)
	if err != nil {
		return admission.Errored(http.StatusInternalServerError, fmt.Errorf("encode pod: %w", err))
	}
	return admission.PatchResponseFromRaw(req.Object.Raw, stamped)
}

// podServiceID is the literal RENDER_SERVICE_ID the operator sets on the pod's
// containers, or "" when none carries one.
func podServiceID(pod *corev1.Pod) string {
	for _, containers := range [][]corev1.Container{pod.Spec.InitContainers, pod.Spec.Containers} {
		for _, c := range containers {
			for _, e := range c.Env {
				if e.Name == renderenv.ServiceID && e.ValueFrom == nil && e.Value != "" {
					return e.Value
				}
			}
		}
	}
	return ""
}

// RegisterInstanceID serves InstanceIDStamper on the manager's webhook server,
// reading sibling pods from the manager's cache, which the App controller's
// pod watch already fills.
func RegisterInstanceID(mgr manager.Manager) {
	mgr.GetWebhookServer().Register(InstanceIDPath, &ctrlwebhook.Admission{Handler: InstanceIDStamper{Pods: mgr.GetClient()}})
}
