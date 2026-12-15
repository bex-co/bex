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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// uncachedUnstructuredKinds are the dynamically addressed kinds the manager's
// client still reads from the API server: the operator's ClusterRole may get
// them but not list and watch them cluster-wide. Read through the cache, such
// a kind starts an informer that never syncs, and the reconcile that asked
// waits on it for good, since reconciles have no deadline. Barman's
// ObjectStore is kept to get, create, update and patch (least privilege,
// w7/m7). rbac_gvk_coverage_test.go fails a kind the controllers address that
// the ClusterRole may not list and watch and that is not named here.
var uncachedUnstructuredKinds = []schema.GroupVersionKind{barmanCloudObjectStoreGVK}

// ManagerClientOptions serves the manager client's unstructured reads from the
// informer cache, as its typed reads already are (w22/m1132). By default
// controller-runtime sends every unstructured Get and List to the API server,
// and on production the Traefik Middleware reads alone were 5.1 GETs and 0.73
// LISTs a second, half of the GETs answered 404, beside the CNPG, cert-manager
// and ACME Challenge reads. The first read of a kind starts its cluster-wide
// informer; the kinds a controller already watches (the CNPG Cluster and its
// children) reuse theirs. uncachedUnstructuredKinds stay direct.
func ManagerClientOptions() client.Options {
	disable := make([]client.Object, 0, len(uncachedUnstructuredKinds))
	for _, gvk := range uncachedUnstructuredKinds {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvk)
		disable = append(disable, u)
	}
	return client.Options{Cache: &client.CacheOptions{Unstructured: true, DisableFor: disable}}
}
