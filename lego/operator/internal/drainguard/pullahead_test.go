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

package drainguard

import (
	"context"
	"errors"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/bex-co/bex/lego/operator/internal/placement"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// diskOnDoomed is a disk service whose one instance is Ready on the doomed node.
func diskOnDoomed() []client.Object {
	return []client.Object{node(doomed, true), node(spare, true),
		deployment("db", 1, appsv1.RecreateDeploymentStrategyType), pod("db", "db-0", doomed, true)}
}

// pullPod is the operator's pre-pull pod for "db", made at and still pulling.
func pullPod(name, onNode string, at time.Time) *corev1.Pod {
	p := withComponent(jobPod("db", name, onNode), appv1alpha1.ComponentDiskPrePull)
	p.CreationTimestamp = metav1.NewTime(at)
	p.Status = corev1.PodStatus{Phase: corev1.PodPending}
	return p
}

func (f *fixture) create(t *testing.T, obj client.Object) {
	t.Helper()
	if err := f.r.Workload.Create(context.Background(), obj); err != nil {
		t.Fatal(err)
	}
}

// A disk service goes down in the drain, so the drain waits until the images
// its next instance needs are on the node it moves to.
func TestADrainWaitsForADiskServicesImages(t *testing.T) {
	f := newFixture(t, machine(doomed, withHook, deleting), diskOnDoomed()...)
	asked := f.now
	f.reconcile(t)
	if from, at := placement.ReadMovingFrom(f.deployment(t, "db").Annotations); from != doomed || !at.Equal(asked) {
		t.Fatalf("notice = %q at %v, want %q at %v", from, at, doomed, asked)
	}
	if !f.hooked(t) {
		t.Fatal("released before the operator could answer")
	}

	f.create(t, pullPod("dskpul-db-1", spare, asked))
	f.now = asked.Add(pullStartBound + time.Minute)
	f.reconcile(t)
	if !f.hooked(t) {
		t.Fatal("released while the images were still being pulled")
	}
	if _, at := placement.ReadMovingFrom(f.deployment(t, "db").Annotations); !at.Equal(asked) {
		t.Fatalf("the notice was given again, at %v", at)
	}

	var pull corev1.Pod
	key := client.ObjectKey{Namespace: tenantNS, Name: "dskpul-db-1"}
	if err := f.r.Workload.Get(context.Background(), key, &pull); err != nil {
		t.Fatal(err)
	}
	pull.Status.Phase = corev1.PodFailed // how a pre-pull ends: its command cannot run
	if err := f.r.Workload.Status().Update(context.Background(), &pull); err != nil {
		t.Fatal(err)
	}
	f.reconcile(t)
	if f.hooked(t) {
		t.Fatal("held on after the pull had ended")
	}
}

// Whatever becomes of the pull, the drain goes on within its bound.
func TestADiskServicesPullNeverStopsTheDrain(t *testing.T) {
	backingOff := func(at time.Time) *corev1.Pod {
		p := pullPod("dskpul-db-1", spare, at)
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}}}}
		return p
	}
	for _, tc := range []struct {
		name string
		pull func(asked time.Time) *corev1.Pod // nil: none is ever made
		held time.Duration                     // the last moment still held, 0 for none
		done time.Duration
	}{
		{"none starts", nil, pullStartBound - time.Second, pullStartBound},
		{"only a deploy's earlier one is there", func(at time.Time) *corev1.Pod {
			return pullPod("dskpul-db-0", spare, at.Add(-time.Minute))
		}, pullStartBound - time.Second, pullStartBound},
		{"it fits on no node", func(at time.Time) *corev1.Pod { return pullPod("dskpul-db-1", "", at) },
			pullStartBound - time.Second, pullStartBound},
		{"it never ends", func(at time.Time) *corev1.Pod { return pullPod("dskpul-db-1", spare, at) },
			pullBound - time.Second, pullBound},
		{"it fails", backingOff, 0, time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, machine(doomed, withHook, deleting), diskOnDoomed()...)
			asked := f.now
			f.reconcile(t)
			if tc.pull != nil {
				f.create(t, tc.pull(asked))
			}
			if tc.held > 0 {
				f.now = asked.Add(tc.held)
				f.reconcile(t)
				if !f.hooked(t) {
					t.Fatalf("released %v after the notice", tc.held)
				}
			}
			f.now = asked.Add(tc.done)
			f.reconcile(t)
			if f.hooked(t) {
				t.Fatalf("still held %v after the notice", tc.done)
			}
		})
	}
}

// A cluster whose policy or operator does not know the notice yet drains as
// before.
func TestARefusedNoticeDoesNotHoldTheDrain(t *testing.T) {
	refuse := interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		if _, ok := obj.(*appsv1.Deployment); ok {
			return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, obj.GetName(), errors.New("policy"))
		}
		return c.Patch(ctx, obj, patch, opts...)
	}}
	f := newFixtureWith(t, refuse, machine(doomed, withHook, deleting), diskOnDoomed()...)
	f.reconcile(t)
	if f.hooked(t) {
		t.Fatal("held although the notice was refused")
	}
}
