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
	"net/netip"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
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
