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

package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// heldListBase is a Base whose Lists of Apps wait for release and then
// answer err, or the Apps when err is nil.
func heldListBase(release <-chan struct{}, err error, lists *atomic.Int32) *Base {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: "web", Namespace: "default", Labels: map[string]string{LabelAppID: "srv-d0000000000000000001"},
	}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			lists.Add(1)
			<-release
			if err != nil {
				return err
			}
			return c.List(ctx, list, opts...)
		}}).Build()
	return &Base{Client: cl, Namespace: "default"}
}

// A reader that leaves while the shared List is in flight gets its own
// context's error, and the others still get the Apps, each its own copy.
func TestSharedAppLookupOutlivesAReaderThatLeaves(t *testing.T) {
	release := make(chan struct{})
	var lists atomic.Int32
	b := heldListBase(release, nil, &lists)
	shared := &AppLookups{}

	leaving, leave := context.WithCancel(WithAppLookups(context.Background(), shared))
	leftWith := make(chan error, 1)
	go func() {
		var got appv1alpha1.AppList
		leftWith <- b.listAppsByID(leaving, "srv-d0000000000000000001", &got)
	}()
	for lists.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	staying := WithAppLookups(context.Background(), shared)
	answers := make([]appv1alpha1.AppList, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() { errs[i] = b.listAppsByID(staying, "srv-d0000000000000000001", &answers[i]) })
	}
	leave()
	if err := <-leftWith; !errors.Is(err, context.Canceled) {
		t.Errorf("the reader that left got %v, want context.Canceled", err)
	}
	// Give the staying readers time to join the List still held.
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	for i, err := range errs {
		if err != nil || len(answers[i].Items) != 1 {
			t.Fatalf("staying reader %d = %d Apps, %v; want the App", i, len(answers[i].Items), err)
		}
	}
	answers[0].Items[0].Labels["changed"] = "by reader 0"
	if _, shared := answers[1].Items[0].Labels["changed"]; shared {
		t.Error("two readers were handed the same App, not a copy each")
	}
	if got := lists.Load(); got != 1 {
		t.Errorf("three readers sent %d Lists, want 1", got)
	}
}

// A failed shared List fails every reader that joined it, and a context
// without lookups lists alone, as before.
func TestSharedAppLookupErrorReachesEveryReader(t *testing.T) {
	release := make(chan struct{})
	close(release)
	boom := errors.New("apiserver unavailable")
	var lists atomic.Int32
	b := heldListBase(release, boom, &lists)
	ctx := WithAppLookups(context.Background(), &AppLookups{})
	var got appv1alpha1.AppList
	if err := b.listAppsByID(ctx, "srv-d0000000000000000001", &got); !errors.Is(err, boom) {
		t.Errorf("shared List error = %v, want %v", err, boom)
	}
	if err := b.listAppsByID(context.Background(), "srv-d0000000000000000001", &got); !errors.Is(err, boom) {
		t.Errorf("unshared List error = %v, want %v", err, boom)
	}
	if n := lists.Load(); n != 2 {
		t.Errorf("Lists = %d, want 2", n)
	}
}

// w22/m1223/t001: a read that looks its service up twice, once to authorize
// the resource it names and once to read its series, lists it once, and each
// lookup still gets its own copy. Marking the read's context again keeps it
// one read; another read lists for itself.
func TestOneReadListsItsServiceOnce(t *testing.T) {
	release := make(chan struct{})
	close(release)
	var lists atomic.Int32
	b := heldListBase(release, nil, &lists)
	shared := &AppLookups{}
	read := WithAppLookups(context.Background(), shared)
	var first, second appv1alpha1.AppList
	if err := b.listAppsByID(read, "srv-d0000000000000000001", &first); err != nil || len(first.Items) != 1 {
		t.Fatalf("first lookup = %d Apps, %v; want the App", len(first.Items), err)
	}
	if err := b.listAppsByID(WithAppLookups(read, shared), "srv-d0000000000000000001", &second); err != nil || len(second.Items) != 1 {
		t.Fatalf("second lookup = %d Apps, %v; want the App", len(second.Items), err)
	}
	if got := lists.Load(); got != 1 {
		t.Errorf("one read's two lookups sent %d Lists, want 1", got)
	}
	first.Items[0].Labels["changed"] = "by the first lookup"
	if _, shared := second.Items[0].Labels["changed"]; shared {
		t.Error("two lookups were handed the same App, not a copy each")
	}
	var other appv1alpha1.AppList
	if err := b.listAppsByID(WithAppLookups(context.Background(), shared), "srv-d0000000000000000001", &other); err != nil {
		t.Fatal(err)
	}
	if got := lists.Load(); got != 2 {
		t.Errorf("a second read sent %d Lists in all, want 2", got)
	}
}

// A read whose List failed lists again on its next lookup: only an answer is
// kept for the read.
func TestOneReadDoesNotKeepAFailedList(t *testing.T) {
	release := make(chan struct{})
	close(release)
	boom := errors.New("apiserver unavailable")
	var lists atomic.Int32
	b := heldListBase(release, boom, &lists)
	read := WithAppLookups(context.Background(), &AppLookups{})
	for range 2 {
		var got appv1alpha1.AppList
		if err := b.listAppsByID(read, "srv-d0000000000000000001", &got); !errors.Is(err, boom) {
			t.Errorf("lookup = %v, want %v", err, boom)
		}
	}
	if got := lists.Load(); got != 2 {
		t.Errorf("two lookups after a failed List sent %d Lists, want 2", got)
	}
}
