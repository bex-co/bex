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

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A finalizer that outruns its bound keeps the object and stamps
// DeletionStalled on it (ADR029 § Deletion and finalizer bound). Tenant reads
// already answer 404 by then, so this collector is what reports the object.
var resourceDeletionStartedDesc = prometheus.NewDesc(
	"bex_resource_deletion_started_seconds",
	"Unix time at which the deletion of an App, Database or KeyValue that is still terminating was requested. Absent for every other object.",
	[]string{metricLabelKind, metricLabelNamespace, "name"}, nil,
)

type resourceDeletionCollector struct {
	list   datastoreLister
	errors prometheus.Counter
}

// NewResourceDeletionCollector reports every App, Database and KeyValue that is
// terminating. It lists metadata only, at scrape time, so it never blocks a
// reconcile and never reads a spec or a status.
func NewResourceDeletionCollector(list datastoreLister) prometheus.Collector {
	return &resourceDeletionCollector{
		list: list,
		errors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bex_resource_deletion_observe_errors_total",
			Help: "Listings of Apps, Databases or KeyValues that failed during a scrape. Non-zero means bex_resource_deletion_started_seconds is incomplete and its absence must not be read as clean.",
		}),
	}
}

func (c *resourceDeletionCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- resourceDeletionStartedDesc
	c.errors.Describe(ch)
}

func (c *resourceDeletionCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), datastoreObserveFor)
	defer cancel()

	for _, kind := range []string{appKind, "Database", "KeyValue"} {
		objects := &metav1.PartialObjectMetadataList{}
		objects.SetGroupVersionKind(appv1alpha1.SchemeGroupVersion.WithKind(kind + "List"))
		if err := c.list.List(ctx, objects); err != nil {
			c.errors.Inc()
			continue
		}
		for i := range objects.Items {
			if deleted := objects.Items[i].DeletionTimestamp; !deleted.IsZero() {
				ch <- prometheus.MustNewConstMetric(resourceDeletionStartedDesc, prometheus.GaugeValue,
					float64(deleted.Unix()), kind, objects.Items[i].Namespace, objects.Items[i].Name)
			}
		}
	}
	ch <- c.errors
}

// RegisterResourceDeletionMetrics wires the resource deletion collector into
// the controller metrics registry.
func RegisterResourceDeletionMetrics(list datastoreLister) {
	ctrlmetrics.Registry.MustRegister(NewResourceDeletionCollector(list))
}
