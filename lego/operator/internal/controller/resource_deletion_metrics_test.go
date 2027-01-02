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

package controller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// terminatingAndLive is one terminating and one live object of each kind.
func terminatingAndLive(t *testing.T, deleted time.Time) client.Client {
	t.Helper()
	terminating := metav1.ObjectMeta{Name: "going", Namespace: "tea-ws1", Finalizers: []string{finalizer},
		DeletionTimestamp: &metav1.Time{Time: deleted}}
	live := metav1.ObjectMeta{Name: "staying", Namespace: "tea-ws1"}
	return fake.NewClientBuilder().WithScheme(newTestScheme(t)).WithObjects(
		&appv1alpha1.App{ObjectMeta: terminating}, &appv1alpha1.App{ObjectMeta: live},
		&appv1alpha1.Database{ObjectMeta: terminating}, &appv1alpha1.Database{ObjectMeta: live},
		&appv1alpha1.KeyValue{ObjectMeta: terminating}, &appv1alpha1.KeyValue{ObjectMeta: live},
	).Build()
}

func TestResourceDeletionMetricsNameWhatIsTerminating(t *testing.T) {
	cl := terminatingAndLive(t, time.Unix(1_800_000_000, 0))
	const want = `
# HELP bex_resource_deletion_started_seconds Unix time at which the deletion of an App, Database or KeyValue that is still terminating was requested. Absent for every other object.
# TYPE bex_resource_deletion_started_seconds gauge
bex_resource_deletion_started_seconds{kind="App",name="going",namespace="tea-ws1"} 1.8e+09
bex_resource_deletion_started_seconds{kind="Database",name="going",namespace="tea-ws1"} 1.8e+09
bex_resource_deletion_started_seconds{kind="KeyValue",name="going",namespace="tea-ws1"} 1.8e+09
`
	if err := testutil.CollectAndCompare(NewResourceDeletionCollector(cl), strings.NewReader(want), "bex_resource_deletion_started_seconds"); err != nil {
		t.Error(err)
	}
}

// noDatabases fails to list Databases and lists everything else.
type noDatabases struct{ datastoreLister }

func (l noDatabases) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if list.GetObjectKind().GroupVersionKind().Kind == "DatabaseList" {
		return errors.New("apiserver unavailable")
	}
	return l.datastoreLister.List(ctx, list, opts...)
}

// A kind that cannot be listed is counted and hides none of the others.
func TestResourceDeletionMetricsCountEachFailedListing(t *testing.T) {
	c := NewResourceDeletionCollector(noDatabases{terminatingAndLive(t, time.Unix(1_800_000_000, 0))})
	if got := renderMetric(t, c, "bex_resource_deletion_observe_errors_total"); !strings.Contains(got, "bex_resource_deletion_observe_errors_total 1") {
		t.Errorf("the failed listing was not counted once, got:\n%s", got)
	}
	if got := testutil.CollectAndCount(c, "bex_resource_deletion_started_seconds"); got != 2 {
		t.Errorf("series beside the failed listing = %d, want the App's and the KeyValue's", got)
	}
}
