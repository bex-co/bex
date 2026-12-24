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

// Command sandbox-broker-matrix runs the sandbox credential broker's two entries, the
// proxy (:8086) and the transparent entry (:8087), in a kind cluster for the
// transparent broker matrix (w4/m1208). It wires the same Broker, Pod
// resolver, node lists and lookup client bex-ssh-gateway does; ssh-gateway
// itself also needs the control-plane database, which the matrix replaces with
// a lookup stand-in (scripts/fixtures/sandbox-broker-matrix lookup) and a
// fixed list of sandbox namespaces.
//
// `sandbox-broker-matrix allow-list-policy <namespace> <sandbox-id> <group-id>
// <domain>...` prints the allow-list CiliumNetworkPolicy bex-api writes for
// that sandbox (sessionegress.RenderSandboxPolicy) as JSON, so the matrix
// applies bex-api's own shape through its admission policy.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/sandboxbroker"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "allow-list-policy" {
		if len(os.Args) < 6 {
			log.Fatal("usage: sandbox-broker-matrix allow-list-policy <namespace> <sandbox-id> <group-id> <domain>...")
		}
		policy, err := sessionegress.RenderSandboxPolicy(os.Args[2], os.Args[3], os.Args[4], os.Args[5:])
		if err != nil {
			log.Fatalf("sandbox-broker-matrix: %v", err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(policy.Object); err != nil {
			log.Fatal(err)
		}
		return
	}
	proxyAddr := flag.String("proxy-addr", ":8086", "the proxy entry")
	transparentAddr := flag.String("transparent-addr", ":8087", "the transparent entry")
	metricsAddr := flag.String("metrics-addr", ":9090", "Prometheus metrics")
	caCert := flag.String("ca-cert", "", "Sandbox Broker CA certificate (PEM)")
	caKey := flag.String("ca-key", "", "Sandbox Broker CA key (PEM)")
	lookupURL := flag.String("lookup-url", "", "the broker lookup route")
	namespaces := flag.String("namespaces", "", "comma-separated sandbox namespaces")
	idleTimeout := flag.Duration("idle-timeout", 0, "how long a relayed connection may stay quiet both ways (0: the broker's default, as BEX_SANDBOX_BROKER_IDLE_TIMEOUT)")
	flag.Parse()

	config, err := rest.InClusterConfig()
	if err != nil {
		log.Fatalf("sandbox-broker-matrix: in-cluster config: %v", err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		log.Fatalf("sandbox-broker-matrix: Kubernetes client: %v", err)
	}
	ca, err := sandboxbroker.LoadCA(*caCert, *caKey, sandboxbroker.CAOptions{})
	if err != nil {
		log.Fatalf("sandbox-broker-matrix: %v", err)
	}
	sandboxNamespaces := strings.Split(*namespaces, ",")
	registry := prometheus.NewRegistry()
	metrics := sshgateway.NewMetrics(registry)
	broker := &sandboxbroker.Broker{
		Pods: &sandboxbroker.KubeSandboxPodResolver{
			Client:     clientset,
			Namespaces: func(context.Context) ([]string, error) { return sandboxNamespaces, nil },
		},
		API: &sandbox.BrokerLookupClient{
			URL:    *lookupURL,
			Secret: []byte(os.Getenv("MATRIX_LOOKUP_SECRET")),
			HTTP:   &http.Client{Timeout: 5 * time.Second},
		},
		CA:           ca,
		Nodes:        &sshgateway.KubeNodeAddrs{Client: clientset},
		Interceptors: &sandboxbroker.KubeCiliumInternalAddrs{REST: clientset.Discovery().RESTClient()},
		Metrics:      metrics,
		IdleTimeout:  *idleTimeout,
	}
	serve := func(addr string, handler http.Handler) {
		server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		log.Fatal(server.ListenAndServe())
	}
	go serve(*proxyAddr, broker.Handler())
	go serve(*metricsAddr, promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	log.Printf("sandbox-broker-matrix: proxy %s, transparent %s", *proxyAddr, *transparentAddr)
	serve(*transparentAddr, broker.TransparentHandler())
}
