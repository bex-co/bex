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

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Public sandbox ports (w22/m937, docs/ADR104-sandbox-render-parity.md § Ports
// and public URLs). The sandbox-ports edge serves https://<sbx>--<port>.<domain>
// and asks bex-api, on a listener only the edge's identity reaches, where one
// such host goes. bex-api answers from three reads: the exposed set (the
// store), the sandbox's state (OpenSandbox, the same state every read of the
// sandbox reports) and its pod's address (the pod read bex-tenant-sandbox-api
// grants). None of them touches the sandbox's activity record, and none
// resumes it: Render's "Incoming requests to a sandbox URL do not reset the
// sandbox's idle timeout or resume a suspended sandbox."

// ExposedPortStore is each sandbox's exposed set: the edge reads it, and the
// ports verbs (exposed_ports.go, w22/m939) write it. *store.PGStore
// implements it.
type ExposedPortStore interface {
	// ExposedSandboxPort is the workspace of the sandbox whose port is
	// exposed and whether an operator holds its public URLs (w22/m938);
	// store.ErrNotFound when the port is not exposed.
	ExposedSandboxPort(ctx context.Context, sandboxID string, port int) (store.ExposedSandboxPort, error)
	SandboxExposedPorts(ctx context.Context, workspaceID, sandboxID string) ([]int, error)
	ExposeSandboxPort(ctx context.Context, workspaceID, sandboxID string, port, limit int) (usage int, exceeded bool, err error)
	HideSandboxPort(ctx context.Context, workspaceID, sandboxID string, port int) (removed bool, err error)
	DropSandboxExposedPorts(ctx context.Context, workspaceID, sandboxID string) error
}

// errPortNotExposed is a host that serves nothing: a port the sandbox has not
// exposed or a sandbox that does not exist. The edge answers 404.
var errPortNotExposed = errors.New("sandbox port not exposed")

// portReadTimeout bounds one resolve: the edge holds a request while it waits.
const portReadTimeout = 5 * time.Second

// resolvePort is where a request for the sandbox's port goes. It refuses an
// agent session's sandbox, which has no public ports, and never gives the
// address of a pod that may still run execd for execd's port (w22/m957). A
// held port answers Held before any other read: the hold takes the URL offline
// whatever the sandbox's state (w22/m938).
func (s *Service) resolvePort(ctx context.Context, sandboxID string, port int) (sandboxhost.Target, error) {
	if _, ok := sandboxhost.Label(sandboxID, port); !ok {
		return sandboxhost.Target{}, errPortNotExposed
	}
	if s.ExposedPorts == nil || s.Keys == nil || !s.enabled() {
		return sandboxhost.Target{}, errPortNotExposed
	}
	ctx, cancel := context.WithTimeout(ctx, portReadTimeout)
	defer cancel()
	exposed, err := s.ExposedPorts.ExposedSandboxPort(ctx, sandboxID, port)
	if errors.Is(err, store.ErrNotFound) {
		return sandboxhost.Target{}, errPortNotExposed
	}
	if err != nil {
		return sandboxhost.Target{}, err
	}
	ws := exposed.Workspace
	if exposed.Held {
		return sandboxhost.Target{Workspace: ws, Namespace: store.SandboxNamespace(ws), Held: true}, nil
	}
	key, found, err := s.Keys.SandboxKeyLookup(ctx, ws)
	if err != nil {
		return sandboxhost.Target{}, err
	}
	if !found {
		return sandboxhost.Target{}, errPortNotExposed
	}
	raw, err := s.resolveSandbox(ctx, key, sandboxID)
	if errors.Is(err, errOpenSandboxNotFound) {
		return sandboxhost.Target{}, errPortNotExposed
	}
	if err != nil {
		return sandboxhost.Target{}, err
	}
	if !validOwnedSandbox(raw, ws) || !idleTracked(raw) {
		return sandboxhost.Target{}, errPortNotExposed
	}
	status := mapOpenSandboxStatus(raw.Status.State)
	target := sandboxhost.Target{Workspace: ws, Namespace: store.SandboxNamespace(ws), Status: string(status)}
	if status != StatusRunning {
		return target, nil
	}
	pod, err := s.servingSandboxPod(ctx, ws, sandboxID)
	switch {
	case err != nil || pod == nil:
		return target, err
	case port == sandboxhost.ExecdPort && sandboxhost.RunsExecd(pod.Labels):
		// A pod created before w22/m957 keeps execd on this port for the
		// sandbox's whole life: the URL answers as a port nothing listens on.
		target.NoListener = true
	default:
		target.PodIP = pod.Status.PodIP
	}
	return target, nil
}

// servingSandboxPod is the sandbox's ready pod, nil when it has none: a pod
// that is starting, ending or on a node that stopped answering gets no
// request.
func (s *Service) servingSandboxPod(ctx context.Context, workspace, sandboxID string) (*corev1.Pod, error) {
	if s.Pods == nil {
		return nil, errors.New("sandbox ports: no pod reader")
	}
	// The edge re-asks about every held port every 2 s, so the list is served
	// from the API server's watch cache (resourceVersion 0), not etcd.
	var pods corev1.PodList
	if err := s.Pods.List(ctx, &pods, client.InNamespace(store.SandboxNamespace(workspace)), client.MatchingLabels{
		metadataPublicID: sandboxID,
		metadataRegime:   metadataSandboxRegime,
	}, &client.ListOptions{Raw: &metav1.ListOptions{ResourceVersion: "0"}}); err != nil {
		return nil, fmt.Errorf("sandbox ports: read the pod: %w", err)
	}
	for i := range pods.Items {
		if pod := &pods.Items[i]; servingPod(pod) {
			return pod, nil
		}
	}
	return nil, nil
}

// servingPod reports a running, ready, non-terminating sandbox pod with an
// address and no agent-session label.
func servingPod(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning || pod.Status.PodIP == "" ||
		pod.Labels[metadataAgentSession] != "" {
		return false
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// PortResolveHandler serves the resolve verb on bex-api's sandbox-ports
// listener: 200 and a sandboxhost.Target, 404 for a port that serves nothing, 503
// when a read failed. It is never mounted on the public API.
func (s *Service) PortResolveHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(sandboxhost.ResolvePattern, func(w http.ResponseWriter, r *http.Request) {
		port, err := strconv.Atoi(r.PathValue("port"))
		if err != nil {
			core.WriteErrStatus(w, http.StatusNotFound, "not exposed")
			return
		}
		target, err := s.resolvePort(r.Context(), r.PathValue("sandboxId"), port)
		switch {
		case errors.Is(err, errPortNotExposed):
			core.WriteErrStatus(w, http.StatusNotFound, "not exposed")
		case err != nil:
			log.Printf("sandbox ports: resolve %s:%d: %v", r.PathValue("sandboxId"), port, err)
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "resolve failed")
		default:
			core.WriteJSON(w, http.StatusOK, target)
		}
	})
	return mux
}
