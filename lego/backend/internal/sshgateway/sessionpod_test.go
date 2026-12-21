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

package sshgateway

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
)

const sessionNamespace = "tea-aaaaaaaaaaaaaaaaaaaa-sandbox"

// sessionPod is a running agent-session sandbox Pod at ip whose sandbox
// container runs; change is applied to it before it is returned.
func sessionPod(name, ip string, change func(*corev1.Pod)) *corev1.Pod {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: sessionNamespace, UID: types.UID("uid-" + name),
			Labels: map[string]string{agentsession.LabelSession: "ags-" + name},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			PodIP: ip,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  sandboxexec.SandboxContainer,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			}},
		},
	}
	if change != nil {
		change(pod)
	}
	return pod
}

// podClient is a fake clientset whose Pod lists honour a status.podIP field
// selector, as the API server's do, so a resolver sees only the Pods at the IP
// it asks for.
func podClient(pods ...runtime.Object) *fake.Clientset {
	client := fake.NewSimpleClientset(pods...)
	client.PrependReactor("list", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		obj, err := client.Tracker().List(corev1.SchemeGroupVersion.WithResource("pods"), corev1.SchemeGroupVersion.WithKind("Pod"), action.GetNamespace())
		if err != nil {
			return true, nil, err
		}
		list := obj.(*corev1.PodList)
		selector := action.(k8stesting.ListAction).GetListRestrictions().Fields
		kept := list.Items[:0]
		for _, pod := range list.Items {
			if selector == nil || selector.Matches(fields.Set{"status.podIP": pod.Status.PodIP}) {
				kept = append(kept, pod)
			}
		}
		list.Items = kept
		return true, list, nil
	})
	return client
}

func phase(p corev1.PodPhase) func(*corev1.Pod) {
	return func(pod *corev1.Pod) { pod.Status.Phase = p }
}

// The session resolver binds a source IP only to the one live Pod holding it,
// skipping Pods that still record the IP but no longer run, and refusing when
// none or more than one live Pod holds it.
func TestKubeSessionPodResolverBindsOnlyTheLivePodAtTheIP(t *testing.T) {
	now := metav1.Now()
	client := podClient(
		sessionPod("running", "10.244.1.1", nil),
		sessionPod("failed", "10.244.1.2", phase(corev1.PodFailed)),
		sessionPod("succeeded", "10.244.1.3", phase(corev1.PodSucceeded)),
		sessionPod("pending", "10.244.1.4", phase(corev1.PodPending)),
		sessionPod("unknown", "10.244.1.5", phase(corev1.PodUnknown)),
		sessionPod("host-network", "10.244.1.6", func(p *corev1.Pod) { p.Spec.HostNetwork = true }),
		sessionPod("sandbox-exited", "10.244.1.7", func(p *corev1.Pod) {
			p.Status.ContainerStatuses[0].State = corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}
		}),
		sessionPod("deleting", "10.244.1.8", func(p *corev1.Pod) {
			p.DeletionTimestamp = &now
			p.Finalizers = []string{"bex.co/test"}
		}),
		// One live Pod beside an exited one that still records the same IP.
		sessionPod("exited-before", "10.244.1.9", phase(corev1.PodFailed)),
		sessionPod("current", "10.244.1.9", nil),
		// Two live Pods claiming one IP: ambiguous.
		sessionPod("twin-a", "10.244.1.10", nil),
		sessionPod("twin-b", "10.244.1.10", nil),
	)
	resolver := KubeSessionPodResolver{Client: client}
	ctx := context.Background()

	for ip, want := range map[string]string{"10.244.1.1": "running", "10.244.1.9": "current"} {
		got, err := resolver.ResolveSessionPod(ctx, sessionNamespace, ip)
		if err != nil || got.Name != want || got.UID != "uid-"+want || got.Labels[agentsession.LabelSession] != "ags-"+want {
			t.Errorf("ResolveSessionPod(%s) = (%+v, %v), want Pod %s", ip, got, err, want)
		}
	}
	for ip, why := range map[string]string{
		"10.244.1.2":  "a Failed Pod",
		"10.244.1.3":  "a Succeeded Pod",
		"10.244.1.4":  "a Pending Pod",
		"10.244.1.5":  "a Pod in phase Unknown",
		"10.244.1.6":  "a host-network Pod",
		"10.244.1.7":  "a Pod whose sandbox container exited",
		"10.244.1.8":  "a Pod being deleted",
		"10.244.1.10": "two running Pods",
		"10.244.1.99": "no Pod",
	} {
		if got, err := resolver.ResolveSessionPod(ctx, sessionNamespace, ip); !errors.Is(err, agentsession.ErrForbidden) {
			t.Errorf("ResolveSessionPod(%s), %s = (%+v, %v), want ErrForbidden", ip, why, got, err)
		}
	}
	// The live Pod is found only in the namespace the caller claims.
	if got, err := resolver.ResolveSessionPod(ctx, "tea-bbbbbbbbbbbbbbbbbbbb-sandbox", "10.244.1.1"); !errors.Is(err, agentsession.ErrForbidden) {
		t.Errorf("ResolveSessionPod in another namespace = (%+v, %v), want ErrForbidden", got, err)
	}
}

// A list the API server fails or cuts short is no answer: the resolver refuses
// rather than bind from part of the Pods at the IP.
func TestKubeSessionPodResolverRefusesAFailedOrTruncatedList(t *testing.T) {
	ctx := context.Background()
	for name, reaction := range map[string]k8stesting.ReactionFunc{
		"list error": func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("etcdserver: request timed out")
		},
		"truncated list": func(action k8stesting.Action) (bool, runtime.Object, error) {
			if fields := action.(k8stesting.ListAction).GetListRestrictions().Fields; fields == nil || fields.Empty() {
				t.Errorf("the list is not narrowed to the source IP")
			}
			list := &corev1.PodList{Items: []corev1.Pod{*sessionPod("running", "10.244.1.1", nil)}}
			list.Continue = "more"
			return true, list, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := podClient(sessionPod("running", "10.244.1.1", nil))
			resolver := KubeSessionPodResolver{Client: client}
			if got, err := resolver.ResolveSessionPod(ctx, sessionNamespace, "10.244.1.1"); err != nil {
				t.Fatalf("before the fault: (%+v, %v), want the running Pod", got, err)
			}
			client.PrependReactor("list", "pods", reaction)
			if got, err := resolver.ResolveSessionPod(ctx, sessionNamespace, "10.244.1.1"); !errors.Is(err, agentsession.ErrForbidden) {
				t.Fatalf("ResolveSessionPod = (%+v, %v), want ErrForbidden", got, err)
			}
		})
	}
}

// Unusable input is refused before any list.
func TestKubeSessionPodResolverRefusesBadInput(t *testing.T) {
	client := podClient(sessionPod("running", "10.244.1.1", nil))
	ctx := context.Background()
	for _, tc := range []struct {
		resolver  KubeSessionPodResolver
		namespace string
		ip        string
	}{
		{KubeSessionPodResolver{}, sessionNamespace, "10.244.1.1"},
		{KubeSessionPodResolver{Client: client}, "", "10.244.1.1"},
		{KubeSessionPodResolver{Client: client}, sessionNamespace, "not-an-ip"},
	} {
		if got, err := tc.resolver.ResolveSessionPod(ctx, tc.namespace, tc.ip); !errors.Is(err, agentsession.ErrForbidden) {
			t.Errorf("ResolveSessionPod(%q, %q) = (%+v, %v), want ErrForbidden", tc.namespace, tc.ip, got, err)
		}
	}
	if n := len(client.Actions()); n != 0 {
		t.Fatalf("bad input reached the API server (%d actions)", n)
	}
}
