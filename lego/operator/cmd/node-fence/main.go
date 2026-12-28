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

// bex-node-fence powers off the server of a node that stopped answering,
// confirms it is off, and only then marks the node out of service so its pods
// and volumes move at once (w10/m779, internal/nodefence). It also stamps the
// Machines whose nodes joined, for the split MachineHealthChecks, and labels
// the edge pool's servers for the edge load balancer. It is its own
// identity in the CAPI namespace: the kubelet mounts the provider credential,
// and an admission policy confines its writes to the taint and the label.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/cluster"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/bex-co/bex/lego/operator/internal/nodefence"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
}

type options struct {
	provider, hcloudEndpoint, hcloudTokenFile string
	namespace, machineSelector, nodeSelector  string
	edgePool                                  string
	capiKubeconfig, metricsAddr, probeAddr    string
	unreachableFor                            time.Duration
	maxUnreachable                            int
	leaderElect                               bool
}

func main() {
	var o options
	flag.StringVar(&o.provider, "provider", "",
		"infrastructure provider that powers servers off: hcloud, or docker for the local mock (required)")
	flag.StringVar(&o.hcloudEndpoint, "hcloud-endpoint", nodefence.DefaultHCloudEndpoint, "Hetzner Cloud API root")
	flag.StringVar(&o.hcloudTokenFile, "hcloud-token-file", "/var/run/secrets/hcloud/token",
		"file holding the Hetzner Cloud API token")
	flag.StringVar(&o.namespace, "machine-namespace", "bex-capi", "namespace of the CAPI Machines")
	flag.StringVar(&o.machineSelector, "machine-selector", "",
		"label selector of the Machines whose nodes the fence covers (required)")
	flag.StringVar(&o.nodeSelector, "node-selector", "", "label selector narrowing the covered nodes")
	flag.StringVar(&o.edgePool, "edge-pool", "",
		"nodepool whose servers are labelled "+nodefence.EdgeLabel+"=true for the edge load balancer; empty labels none")
	flag.StringVar(&o.capiKubeconfig, "capi-kubeconfig", "",
		"kubeconfig of the cluster that holds the Machines; empty means the cluster the fence runs in")
	flag.DurationVar(&o.unreachableFor, "unreachable-for", nodefence.DefaultUnreachableFor,
		"how long a node is unreachable before its server is powered off")
	flag.IntVar(&o.maxUnreachable, "max-unreachable", nodefence.DefaultMaxUnreachable,
		"most covered nodes unreachable at once for the fence to act")
	flag.BoolVar(&o.leaderElect, "leader-elect", false, "elect one active replica")
	flag.StringVar(&o.metricsAddr, "metrics-bind-address", ":8080", "address of the metrics endpoint")
	flag.StringVar(&o.probeAddr, "health-probe-bind-address", ":8081", "address of the health probe endpoint")
	zapOpts := zap.Options{}
	zapOpts.BindFlags(flag.CommandLine)
	if err := flagsFromEnv(flag.CommandLine); err != nil {
		fmt.Fprintf(os.Stderr, "node-fence: %v\n", err)
		os.Exit(2)
	}
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zapOpts)))

	if err := run(o); err != nil {
		fmt.Fprintf(os.Stderr, "node-fence: %v\n", err)
		os.Exit(1)
	}
}

// flagsFromEnv sets each flag from BEX_NODE_FENCE_<FLAG> (--max-unreachable
// from BEX_NODE_FENCE_MAX_UNREACHABLE) when that is set; a command-line flag
// still wins. The Deployment configures the fence this way: Argo applies a
// manifest before the image it names is pinned, and an environment variable,
// unlike an argument, never stops the binary before it (w8/331,
// scripts/manifest_flag_guard.py).
func flagsFromEnv(fs *flag.FlagSet) error {
	var err error
	fs.VisitAll(func(f *flag.Flag) {
		name := "BEX_NODE_FENCE_" + strings.ToUpper(strings.ReplaceAll(f.Name, "-", "_"))
		if v, ok := os.LookupEnv(name); ok && err == nil {
			if setErr := f.Value.Set(v); setErr != nil {
				err = fmt.Errorf("%s: %w", name, setErr)
			}
		}
	})
	return err
}

func run(o options) error {
	var provider nodefence.Provider
	switch o.provider {
	case "hcloud":
		if !strings.HasPrefix(o.hcloudEndpoint, "https://") {
			// The token travels with every call.
			return fmt.Errorf("--hcloud-endpoint must be https, got %q", o.hcloudEndpoint)
		}
		if _, err := os.Stat(o.hcloudTokenFile); err != nil {
			return fmt.Errorf("--hcloud-token-file: %w", err)
		}
		provider = &nodefence.HCloud{Endpoint: o.hcloudEndpoint, TokenFile: o.hcloudTokenFile}
	case "docker":
		provider = &nodefence.Docker{}
	default:
		return fmt.Errorf("--provider must be hcloud or docker, got %q", o.provider)
	}
	if o.machineSelector == "" {
		// Covering a pool, like powering its servers off, is always an
		// explicit choice.
		return fmt.Errorf("--machine-selector is required")
	}
	machineSel, err := labels.Parse(o.machineSelector)
	if err != nil {
		return fmt.Errorf("--machine-selector: %w", err)
	}
	nodeSel, err := labels.Parse(o.nodeSelector)
	if err != nil {
		return fmt.Errorf("--node-selector: %w", err)
	}
	workloadCfg, err := ctrl.GetConfig()
	if err != nil {
		return fmt.Errorf("kubeconfig: %w", err)
	}
	capiCfg := workloadCfg
	if o.capiKubeconfig != "" {
		if capiCfg, err = clientcmd.BuildConfigFromFlags("", o.capiKubeconfig); err != nil {
			return fmt.Errorf("--capi-kubeconfig: %w", err)
		}
	}
	mgr, err := ctrl.NewManager(capiCfg, ctrl.Options{
		Scheme:                  scheme,
		Metrics:                 metricsserver.Options{BindAddress: o.metricsAddr},
		HealthProbeBindAddress:  o.probeAddr,
		LeaderElection:          o.leaderElect,
		LeaderElectionID:        "bex-node-fence",
		LeaderElectionNamespace: o.namespace,
		// The Role grants Machines in this namespace only.
		Cache: cache.Options{DefaultNamespaces: map[string]cache.Config{o.namespace: {}}},
		// Machines are unstructured; serve them from the watch's cache.
		Client: client.Options{Cache: &client.CacheOptions{Unstructured: true}},
	})
	if err != nil {
		return fmt.Errorf("manager: %w", err)
	}
	if err := mgr.AddHealthzCheck("ping", healthz.Ping); err != nil {
		return err
	}
	workload, err := cluster.New(workloadCfg, func(co *cluster.Options) { co.Scheme = scheme })
	if err != nil {
		return fmt.Errorf("workload cluster: %w", err)
	}
	if err := mgr.Add(workload); err != nil {
		return err
	}
	r := &nodefence.Reconciler{
		Machines: mgr.GetClient(), MachineNamespace: o.namespace, MachineSelector: machineSel,
		Nodes: workload.GetClient(), Live: workload.GetAPIReader(), NodeSelector: nodeSel,
		Provider: provider, UnreachableFor: o.unreachableFor, MaxUnreachable: o.maxUnreachable, EdgePool: o.edgePool,
	}
	if err := r.SetupWithManager(mgr, workload.GetCache()); err != nil {
		return err
	}
	ctrl.Log.WithName("node-fence").Info("fencing nodes", "provider", o.provider, "namespace", o.namespace,
		"machineSelector", o.machineSelector, "nodeSelector", o.nodeSelector, "edgePool", o.edgePool,
		"unreachableFor", o.unreachableFor.String(), "maxUnreachable", o.maxUnreachable)
	return mgr.Start(ctrl.SetupSignalHandler())
}
