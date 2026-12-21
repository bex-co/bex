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

// Package apiserverhandoff stops a leaving control-plane node's kube-apiserver
// before Cluster API removes the node's etcd member (w9/m1192).
//
// On 2026-12-11 a control-plane roll removed an etcd member while its node's
// API server kept running and accepting connections. That API server answered
// nothing without its etcd, but every worker kubelet held its one long-lived
// connection there, so their node leases stopped for over a minute, the node
// lifecycle controller marked them Unknown, and every endpoint on them was
// dropped. An API server that is stopped gracefully first removes itself from
// the kubernetes Service and closes its connections, so its clients reconnect
// to the others while the etcd member still serves.
//
// drain-guard holds a CAPI pre-terminate hook on control-plane Machines, which
// KCP lets run before its own etcd-member removal. When a Machine reaches it,
// drain-guard annotates the node; this agent, a DaemonSet on the control-plane
// nodes, then moves the kube-apiserver static pod manifest aside, so the kubelet
// stops the API server. It never writes to the API: drain-guard watches the
// kubernetes Service's endpoints to see the API server go and releases the hook.
package apiserverhandoff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	// StopAnnotation is drain-guard's request, on a leaving control-plane
	// node, to stop its kube-apiserver. Its value is when drain-guard asked
	// (RFC 3339), which bounds how long drain-guard waits for it.
	StopAnnotation = "drain-guard.bex.co/stop-apiserver"

	// Manifest is the kube-apiserver static pod manifest kubeadm writes.
	Manifest = "kube-apiserver.yaml"
	// StoppedManifest is where the agent moves it: the kubelet ignores files
	// whose names start with a dot, so the static pod stops, and the bytes
	// stay on the node for anyone who has to put them back.
	StoppedManifest = ".kube-apiserver.yaml.stopped-by-bex"

	// DefaultInterval paces the agent's reads of its node.
	DefaultInterval = 2 * time.Second
)

// Agent stops the kube-apiserver of the node it runs on when drain-guard asks.
type Agent struct {
	// Nodes reads the agent's own Node.
	Nodes client.Reader
	// NodeName is the node the agent runs on.
	NodeName string
	// ManifestDir is the kubelet's static pod directory.
	ManifestDir string
	// Interval paces Run; zero means DefaultInterval.
	Interval time.Duration
}

// Check reads the node once and, when drain-guard asked and the node is
// cordoned, moves the kube-apiserver manifest aside. It reports whether this
// call moved it. A request on a node that is still schedulable is ignored: a
// Machine's deletion drains, and so cordons, its node before drain-guard asks.
func (a *Agent) Check(ctx context.Context) (bool, error) {
	var node corev1.Node
	if err := a.Nodes.Get(ctx, client.ObjectKey{Name: a.NodeName}, &node); err != nil {
		return false, fmt.Errorf("read node %s: %w", a.NodeName, err)
	}
	if node.Annotations[StopAnnotation] == "" || !node.Spec.Unschedulable {
		return false, nil
	}
	err := os.Rename(filepath.Join(a.ManifestDir, Manifest), filepath.Join(a.ManifestDir, StoppedManifest))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Already moved, or this node never ran an API server.
		return false, nil
	case err != nil:
		return false, fmt.Errorf("move %s aside: %w", Manifest, err)
	}
	return true, nil
}

// Run calls Check every Interval until ctx ends. Errors are logged and
// retried: the API server the agent reads through may be the one it stops.
func (a *Agent) Run(ctx context.Context) error {
	log := logf.FromContext(ctx).WithValues("node", a.NodeName)
	interval := a.Interval
	if interval == 0 {
		interval = DefaultInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		moved, err := a.Check(ctx)
		switch {
		case err != nil:
			log.Error(err, "check failed")
		case moved:
			log.Info("stopped the kube-apiserver: its manifest is moved aside for the node's removal", "to", StoppedManifest)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
