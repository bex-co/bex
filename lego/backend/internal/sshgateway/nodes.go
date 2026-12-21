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
	"net/netip"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	defaultNodeAddrsTTL      = 30 * time.Second
	defaultNodeAddrsMaxStale = 10 * time.Minute
	// nodeAddrsRetryGap is how long a failed refresh is not retried while the
	// last list is still served, so an unreachable API server holds up one
	// request per gap rather than every request.
	nodeAddrsRetryGap = 5 * time.Second
	nodeListTimeout   = 10 * time.Second
)

// NodeAddrs lists the cluster's node addresses as single-address prefixes.
// The gateway's outbound proxies (the sandbox credential broker and the agent
// egress proxy) add them to their SSRF floor on every port: a direct sandbox
// connection to a node is refused by Cilium's host and remote-node floor, and
// the gateway's own Pod, which has no such floor, must not open that path. A
// node's public address matters most for the gateway's own node, where
// traffic to it stays on the host and reaches every service listening there.
type NodeAddrs interface {
	NodePrefixes(ctx context.Context) ([]netip.Prefix, error)
}

// KubeNodeAddrs lists every Node's addresses (InternalIP and ExternalIP alike)
// from the API server, at most once per TTL. When a refresh fails it serves
// the last list it read until that list is MaxStale old, retrying every few
// seconds meanwhile; it returns an error, never an empty list, when it has
// read none or only one older than that, so a proxy refuses rather than dials
// a node. The read needs cluster-wide list on Nodes
// (bex-ssh-gateway-nodes-read).
type KubeNodeAddrs struct {
	Client kubernetes.Interface
	// TTL is how long one list is used before it is refreshed; zero uses 30s.
	TTL time.Duration
	// MaxStale is how long after it was read a list is still served while
	// refreshes fail; zero uses 10m.
	MaxStale time.Duration
	Now      func() time.Time

	mu        sync.Mutex
	prefixes  []netip.Prefix
	fetchedAt time.Time
	retryAt   time.Time
}

// NodePrefixes returns every node address, refreshed once the TTL has passed.
func (k *KubeNodeAddrs) NodePrefixes(ctx context.Context) ([]netip.Prefix, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if k.Now != nil {
		now = k.Now()
	}
	read := !k.fetchedAt.IsZero()
	age := now.Sub(k.fetchedAt)
	if read && age < durationOr(k.TTL, defaultNodeAddrsTTL) {
		return k.prefixes, nil
	}
	servable := read && age < durationOr(k.MaxStale, defaultNodeAddrsMaxStale)
	if servable && now.Before(k.retryAt) {
		return k.prefixes, nil
	}
	prefixes, err := k.list(ctx)
	if err != nil {
		if servable {
			k.retryAt = now.Add(nodeAddrsRetryGap)
			return k.prefixes, nil
		}
		return nil, err
	}
	k.prefixes, k.fetchedAt, k.retryAt = prefixes, now, time.Time{}
	return prefixes, nil
}

func (k *KubeNodeAddrs) list(ctx context.Context) ([]netip.Prefix, error) {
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
	return prefixes, nil
}

func durationOr(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}
