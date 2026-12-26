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
	"net"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/kubernetes"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
)

// sessionPodListLimit bounds one source-IP lookup. Pods that no longer hold
// the IP (exited ones keep their Status.PodIP until they are deleted) count
// toward it, so it leaves room for them; a list the API server cuts short at
// it is refused rather than read as complete.
const sessionPodListLimit = 16

var errPodListCut = errors.New("pod list cut short at its limit")

// SessionPod is the sandbox Pod a gateway source IP resolves to. It lives in
// the kernel (not agentcred) so every transport that gates on the direct
// source Pod — the agentcred Git proxy, the model proxy, the egress proxy —
// shares one resolution instead of each importing a sibling transport.
type SessionPod struct {
	Name   string
	UID    string
	Labels map[string]string
}

type SessionPodResolver interface {
	ResolveSessionPod(context.Context, string, string) (SessionPod, error)
}

// LivePodAtIP reports whether p is a live sandbox Pod that holds ip now:
// running, not being deleted, not on the host network, and its sandbox
// container not terminated. A Pod that has exited keeps its Status.PodIP, with
// no DeletionTimestamp, after the IP has gone to another Pod, so only a
// running Pod's IP names it (ADR123 F2). Every resolver that binds a gateway
// caller to a Pod by its source IP applies this one check.
func LivePodAtIP(p *corev1.Pod, ip string) bool {
	return p != nil &&
		p.Status.PodIP == ip &&
		p.Status.Phase == corev1.PodRunning &&
		!p.Spec.HostNetwork &&
		!TargetTerminated(p, sandboxexec.SandboxContainer)
}

// LivePodsAtIP lists the Pods in namespace that hold ip now (LivePodAtIP),
// skipping those at the IP that are no longer live. A list cut short at its
// limit is an error, since another live Pod may be past it. Every resolver
// that looks a gateway caller up by its source IP lists through it.
func LivePodsAtIP(ctx context.Context, client kubernetes.Interface, namespace, ip string) ([]*corev1.Pod, error) {
	pods, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fields.OneTermEqualSelector("status.podIP", ip).String(),
		Limit:         sessionPodListLimit,
	})
	if err != nil {
		return nil, err
	}
	if pods.Continue != "" {
		return nil, errPodListCut
	}
	var live []*corev1.Pod
	for i := range pods.Items {
		if LivePodAtIP(&pods.Items[i], ip) {
			live = append(live, &pods.Items[i])
		}
	}
	return live, nil
}

type KubeSessionPodResolver struct{ Client kubernetes.Interface }

// ResolveSessionPod binds sourceIP to the one live Pod in namespace that holds
// it. None, more than one or a failed lookup (LivePodsAtIP) is refused.
func (r KubeSessionPodResolver) ResolveSessionPod(ctx context.Context, namespace, sourceIP string) (SessionPod, error) {
	if r.Client == nil || namespace == "" || net.ParseIP(sourceIP) == nil {
		return SessionPod{}, agentsession.ErrForbidden
	}
	live, err := LivePodsAtIP(ctx, r.Client, namespace, sourceIP)
	if err != nil || len(live) != 1 {
		return SessionPod{}, agentsession.ErrForbidden
	}
	return SessionPod{Name: live[0].Name, UID: string(live[0].UID), Labels: live[0].Labels}, nil
}

// RemoteIP extracts the validated source IP from a request RemoteAddr. The
// gateway transports (ADR062) resolve the same source Pod from it, so the
// helper lives in the kernel with the resolver.
func RemoteIP(remoteAddr string) (string, error) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return "", agentsession.ErrForbidden
	}
	return ip.String(), nil
}
