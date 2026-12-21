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

package sandboxbroker

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	defaultNodeAddrsTTL = 30 * time.Second
	nodeListTimeout     = 10 * time.Second
)

// NodeAddrs lists the cluster's node addresses as single-address prefixes.
// The broker adds them to its SSRF floor on every port: a direct sandbox
// connection to a node is refused by Cilium's host and remote-node floor, and
// the broker's own Pod, which has no such floor, must not open that path. A
// node's public address matters most for the gateway's own node, where traffic
// to it stays on the host and reaches every service listening there.
type NodeAddrs interface {
	NodePrefixes(ctx context.Context) ([]netip.Prefix, error)
}

// KubeNodeAddrs lists every Node's addresses (InternalIP and ExternalIP alike)
// from the API server, at most once per TTL. An error is returned, never a
// stale or empty list, so the broker refuses rather than dials a node.
type KubeNodeAddrs struct {
	Client kubernetes.Interface
	// TTL is how long one list is used; zero uses 30s.
	TTL time.Duration
	Now func() time.Time

	mu        sync.Mutex
	prefixes  []netip.Prefix
	fetchedAt time.Time
}

// NodePrefixes returns every node address, refreshed once the TTL has passed.
func (k *KubeNodeAddrs) NodePrefixes(ctx context.Context) ([]netip.Prefix, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if k.Now != nil {
		now = k.Now()
	}
	ttl := k.TTL
	if ttl <= 0 {
		ttl = defaultNodeAddrsTTL
	}
	if !k.fetchedAt.IsZero() && now.Sub(k.fetchedAt) < ttl {
		return k.prefixes, nil
	}
	ctx, cancel := context.WithTimeout(ctx, nodeListTimeout)
	defer cancel()
	// ResourceVersion "0" is served from the API server's watch cache.
	nodes, err := k.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{ResourceVersion: "0"})
	if err != nil {
		return nil, err
	}
	var prefixes []netip.Prefix
	for _, node := range nodes.Items {
		for _, address := range node.Status.Addresses {
			if ip, parseErr := netip.ParseAddr(address.Address); parseErr == nil {
				ip = ip.Unmap()
				prefixes = append(prefixes, netip.PrefixFrom(ip, ip.BitLen()))
			}
		}
	}
	k.prefixes, k.fetchedAt = prefixes, now
	return prefixes, nil
}

// Interceptors names the node whose Cilium proxy a connection to the
// transparent entry comes from (ADR122 D6, w4/m1208). Cilium's Envoy opens
// its upstream connection for a redirected sandbox connection from its node's
// Cilium internal address (cilium_host), not from the Pod, so the broker takes
// the Pod's address from Envoy's header only when the TCP peer is the internal
// address of the node that runs that Pod.
type Interceptors interface {
	// NodeForAddr returns the node whose Cilium internal address addr is, and
	// false when addr is no node's.
	NodeForAddr(ctx context.Context, addr netip.Addr) (string, bool, error)
}

const (
	ciliumNodesPath = "/apis/cilium.io/v2/ciliumnodes"
	// interceptorMissRefresh bounds how often an address no node has makes
	// the broker list the nodes again, so a new node's first connections are
	// accepted within seconds rather than after the TTL.
	interceptorMissRefresh = 5 * time.Second
)

// KubeCiliumInternalAddrs lists every CiliumNode's CiliumInternalIP addresses
// from the API server at most once per TTL, and again on a miss once
// interceptorMissRefresh has passed. An error is returned, never a stale or
// empty map, so the broker refuses rather than trusts a header it cannot
// place. REST is a client for the API server's root, such as
// clientset.Discovery().RESTClient(); the read needs list on
// ciliumnodes.cilium.io (bex-ssh-gateway-nodes-read).
type KubeCiliumInternalAddrs struct {
	REST rest.Interface
	// TTL is how long one list is used; zero uses 30s.
	TTL time.Duration
	Now func() time.Time

	mu        sync.Mutex
	byAddr    map[netip.Addr]string
	fetchedAt time.Time
}

// NodeForAddr implements Interceptors.
func (k *KubeCiliumInternalAddrs) NodeForAddr(ctx context.Context, addr netip.Addr) (string, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if k.Now != nil {
		now = k.Now()
	}
	ttl := k.TTL
	if ttl <= 0 {
		ttl = defaultNodeAddrsTTL
	}
	addr = addr.Unmap()
	age := now.Sub(k.fetchedAt)
	if !k.fetchedAt.IsZero() && age < ttl {
		if node, ok := k.byAddr[addr]; ok || age < interceptorMissRefresh {
			return node, ok, nil
		}
	}
	byAddr, err := k.list(ctx)
	if err != nil {
		return "", false, err
	}
	k.byAddr, k.fetchedAt = byAddr, now
	node, ok := byAddr[addr]
	return node, ok, nil
}

// ciliumNodeList is the part of a CiliumNodeList the broker reads.
type ciliumNodeList struct {
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			Addresses []struct {
				Type string `json:"type"`
				IP   string `json:"ip"`
			} `json:"addresses"`
		} `json:"spec"`
	} `json:"items"`
}

func (k *KubeCiliumInternalAddrs) list(ctx context.Context) (map[netip.Addr]string, error) {
	if k.REST == nil {
		return nil, errors.New("sandbox broker: no API client for CiliumNodes")
	}
	ctx, cancel := context.WithTimeout(ctx, nodeListTimeout)
	defer cancel()
	// ResourceVersion "0" is served from the API server's watch cache.
	raw, err := k.REST.Get().AbsPath(ciliumNodesPath).Param("resourceVersion", "0").DoRaw(ctx)
	if err != nil {
		return nil, err
	}
	var nodes ciliumNodeList
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, err
	}
	byAddr := make(map[netip.Addr]string)
	for _, node := range nodes.Items {
		for _, address := range node.Spec.Addresses {
			if address.Type != "CiliumInternalIP" {
				continue
			}
			if ip, parseErr := netip.ParseAddr(address.IP); parseErr == nil && node.Metadata.Name != "" {
				byAddr[ip.Unmap()] = node.Metadata.Name
			}
		}
	}
	return byAddr, nil
}
