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

// bex-apiserver-handoff runs on every control-plane node and stops the node's
// kube-apiserver when drain-guard asks, as Cluster API removes the node: before
// KCP removes its etcd member, so no client is left on an API server without
// one (w9/m1192, internal/apiserverhandoff). It reads its own Node and writes
// nothing to the API; its one effect is moving the static pod manifest aside.
package main

import (
	"flag"
	"fmt"
	"os"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/bex-co/bex/lego/operator/internal/apiserverhandoff"
)

func main() {
	var a apiserverhandoff.Agent
	flag.StringVar(&a.NodeName, "node-name", os.Getenv("NODE_NAME"), "the node this agent runs on (default $NODE_NAME)")
	flag.StringVar(&a.ManifestDir, "manifest-dir", "/etc/kubernetes/manifests", "the kubelet's static pod directory")
	flag.DurationVar(&a.Interval, "interval", apiserverhandoff.DefaultInterval, "how often the agent reads its node")
	zapOpts := zap.Options{}
	zapOpts.BindFlags(flag.CommandLine)
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zapOpts)))

	if err := run(&a); err != nil {
		fmt.Fprintf(os.Stderr, "apiserver-handoff: %v\n", err)
		os.Exit(1)
	}
}

func run(a *apiserverhandoff.Agent) error {
	if a.NodeName == "" {
		return fmt.Errorf("--node-name (or NODE_NAME) is required")
	}
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return fmt.Errorf("kubeconfig: %w", err)
	}
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	// Uncached: one Node read every few seconds needs no watch.
	nodes, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return fmt.Errorf("client: %w", err)
	}
	a.Nodes = nodes
	ctx := ctrl.SetupSignalHandler()
	logf.FromContext(ctx).Info("watching for drain-guard's stop request", "node", a.NodeName, "manifestDir", a.ManifestDir)
	return a.Run(ctx)
}
