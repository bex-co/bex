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
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const nodeExternalIP = "95.217.0.10"

func testNode(name string, addrs ...corev1.NodeAddress) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Addresses: addrs}}
}

// nodeAddrsHarness is a KubeNodeAddrs over a fake clientset of two nodes, on
// a clock the test moves.
type nodeAddrsHarness struct {
	t       *testing.T
	client  *fake.Clientset
	addrs   *KubeNodeAddrs
	now     time.Time
	failing bool
}

const twoNodes = "10.0.1.5/32,2a01:4f8:c0c:1::1/128," + nodeExternalIP + "/32"

func newNodeAddrsHarness(t *testing.T) *nodeAddrsHarness {
	h := &nodeAddrsHarness{
		t: t,
		client: fake.NewSimpleClientset(
			testNode("n1",
				corev1.NodeAddress{Type: corev1.NodeInternalIP, Address: "10.0.1.5"},
				corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: nodeExternalIP},
				corev1.NodeAddress{Type: corev1.NodeHostName, Address: "n1"},
			),
			testNode("n2", corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "2a01:4f8:c0c:1::1"}),
		),
		now: time.Unix(1_800_000_000, 0),
	}
	h.addrs = &KubeNodeAddrs{Client: h.client, Now: func() time.Time { return h.now }}
	h.client.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		if h.failing {
			return true, nil, errors.New("the server is currently unable to handle the request")
		}
		return false, nil, nil
	})
	return h
}

// lists counts the Node lists sent to the API server.
func (h *nodeAddrsHarness) lists() int {
	n := 0
	for _, a := range h.client.Actions() {
		if a.GetVerb() == "list" && a.GetResource().Resource == "nodes" {
			n++
		}
	}
	return n
}

// prefixes is NodePrefixes as a sorted, comma-joined string, or the error.
func (h *nodeAddrsHarness) prefixes() (string, error) {
	got, err := h.addrs.NodePrefixes(context.Background())
	if err != nil {
		return "", err
	}
	s := make([]string, len(got))
	for i, p := range got {
		s[i] = p.String()
	}
	slices.Sort(s)
	return strings.Join(s, ","), nil
}

func (h *nodeAddrsHarness) want(when, want string, lists int) {
	h.t.Helper()
	got, err := h.prefixes()
	if err != nil || got != want || h.lists() != lists {
		h.t.Fatalf("%s: NodePrefixes = (%s, %v) after %d lists, want %s after %d", when, got, err, h.lists(), want, lists)
	}
}

// KubeNodeAddrs lists every node's IP addresses, internal and external, and
// reuses one list for its TTL.
func TestKubeNodeAddrs(t *testing.T) {
	h := newNodeAddrsHarness(t)
	h.want("first read", twoNodes, 1)

	// A node that joins within the TTL is listed at the next refresh.
	if _, err := h.client.CoreV1().Nodes().Create(context.Background(), testNode("n3", corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "95.217.0.11"}), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(29 * time.Second)
	h.want("within the TTL", twoNodes, 1)
	h.now = h.now.Add(2 * time.Second)
	h.want("past the TTL", twoNodes+",95.217.0.11/32", 2)
}

// While refreshes fail, the last list read is served until it is MaxStale
// old, with a retry at most every few seconds; then the failure is returned,
// never the old list. A list never read is an error at once.
func TestKubeNodeAddrsServesStaleOnError(t *testing.T) {
	never := newNodeAddrsHarness(t)
	never.failing = true
	if got, err := never.prefixes(); err == nil {
		t.Fatalf("no list ever read = %s, want an error", got)
	}

	h := newNodeAddrsHarness(t)
	h.want("first read", twoNodes, 1)
	read := h.now
	h.failing = true

	h.now = read.Add(31 * time.Second)
	h.want("a failed refresh past the TTL", twoNodes, 2)
	h.now = h.now.Add(nodeAddrsRetryGap - time.Second)
	h.want("within the retry gap", twoNodes, 2)
	h.now = h.now.Add(time.Second)
	h.want("past the retry gap", twoNodes, 3)

	h.now = read.Add(defaultNodeAddrsMaxStale - time.Second)
	h.want("just within MaxStale", twoNodes, 4)
	h.now = read.Add(defaultNodeAddrsMaxStale)
	if got, err := h.prefixes(); err == nil {
		t.Fatalf("a list MaxStale old = %s, want an error", got)
	}

	// The API server answers again: the list is fresh, and so is its bound.
	h.failing = false
	h.now = h.now.Add(time.Second)
	h.want("after the API server is back", twoNodes, 6)
}
