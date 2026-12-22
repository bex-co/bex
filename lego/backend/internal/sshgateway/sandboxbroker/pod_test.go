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
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// A sandbox that opens thousands of connections at once (w8-routine/m987)
// costs the API server a few Pod reads, not one each, and no connection is
// answered from a read that began before it arrived: those that come while a
// read is in flight share the next one, which sees the Pod as it is then.
func TestKubeSandboxPodResolverSharesNoReadOlderThanTheConnection(t *testing.T) {
	ctx := context.Background()
	const ip = "10.244.3.10"
	pod := validSandboxPodObj("tea-1-sandbox", "tea-1", "sbx-1-0", "uid-1", ip, "sbx-1", "sbg-1")
	client := fake.NewSimpleClientset(pod)
	resolver := &KubeSandboxPodResolver{
		Client:     client,
		Namespaces: func(context.Context) ([]string, error) { return []string{"tea-1-sandbox"}, nil },
	}
	// Warm the hint, so each later resolution reads the Pod once.
	if _, err := resolver.ResolveSandboxPod(ctx, ip); err != nil {
		t.Fatalf("warm resolve: %v", err)
	}

	// The first read takes the Pod as it is and then holds until released.
	var gets atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	client.PrependReactor("get", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if gets.Add(1) != 1 {
			return false, nil, nil
		}
		get := action.(k8stesting.GetAction)
		obj, err := client.Tracker().Get(corev1.SchemeGroupVersion.WithResource("pods"), get.GetNamespace(), get.GetName())
		close(entered)
		<-release
		return true, obj, err
	})

	first := make(chan error, 1)
	go func() {
		_, err := resolver.ResolveSandboxPod(ctx, ip)
		first <- err
	}()
	<-entered
	const later = 50
	var wg sync.WaitGroup
	errs := make(chan error, later)
	for range later {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := resolver.ResolveSandboxPod(ctx, ip)
			errs <- err
		}()
	}
	// The later connections have arrived; then the Pod starts terminating,
	// and its address may be another Pod's next. The held read holds the
	// fake client too, so the change goes to its store directly.
	time.Sleep(50 * time.Millisecond)
	now := metav1.Now()
	pod.DeletionTimestamp = &now
	if err := client.Tracker().Update(corev1.SchemeGroupVersion.WithResource("pods"), pod, "tea-1-sandbox"); err != nil {
		t.Fatal(err)
	}
	close(release)

	if err := <-first; err != nil {
		t.Fatalf("the connection whose read began first = %v, want the Pod it read", err)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if !errors.Is(err, ErrPodForbidden) {
			t.Fatalf("a connection that arrived during the first read = %v, want ErrPodForbidden from a read after it", err)
		}
	}
	if n := gets.Load(); n > 3 {
		t.Fatalf("%d connections read the Pod %d times, want them to share reads", later+1, n)
	}
}
