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

package metricsstream

import (
	"context"
	"fmt"
	"slices"

	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// K8sWorkloads lists a workspace's streamable services from the cluster's App
// and Ingress objects. A workspace's id is its namespace.
type K8sWorkloads struct{ Client client.Client }

// Workloads implements Workloads.
func (k K8sWorkloads) Workloads(ctx context.Context, workspaceID string) ([]Workload, error) {
	var apps appv1alpha1.AppList
	if err := k.Client.List(ctx, &apps, client.InNamespace(workspaceID)); err != nil {
		return nil, err
	}
	var ingresses networkingv1.IngressList
	if err := k.Client.List(ctx, &ingresses, client.InNamespace(workspaceID)); err != nil {
		return nil, fmt.Errorf("list ingresses: %w", err)
	}
	base := &core.Base{Client: k.Client, Namespace: workspaceID}
	var out []Workload
	for _, a := range core.ServiceApps(apps.Items) {
		switch a.Spec.Type {
		case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker, "":
		default:
			continue // static sites, cron jobs
		}
		if a.Labels[core.LabelTenant] != workspaceID {
			continue
		}
		svc := Workload{ID: core.AppPublicID(&a), Name: core.AppPublicName(&a), App: a.DeepCopy()}
		if a.Spec.Type == appv1alpha1.TypeWebService || a.Spec.Type == "" {
			// A failed router lookup leaves the HTTP metrics out and keeps the rest.
			if routers, err := base.TraefikRouterNames(ctx, &a); err == nil {
				svc.Routers = routers
				svc.RouterHost = routerHosts(ingresses.Items, routers)
			}
		}
		out = append(out, svc)
	}
	return out, nil
}

// routerHosts maps each router to the host its Ingress rule serves, by
// resolving every rule's router on its own.
func routerHosts(ingresses []networkingv1.Ingress, routers []string) map[string]string {
	hosts := map[string]string{}
	for i := range ingresses {
		for _, rule := range ingresses[i].Spec.Rules {
			single := ingresses[i].DeepCopy()
			single.Spec.Rules = []networkingv1.IngressRule{rule}
			names, err := core.TraefikRouterNamesForIngress(single)
			if err != nil {
				continue
			}
			for _, n := range names {
				if slices.Contains(routers, n) {
					hosts[n] = rule.Host
				}
			}
		}
	}
	return hosts
}
