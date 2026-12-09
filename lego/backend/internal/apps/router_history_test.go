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

package apps

import (
	"context"
	"slices"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m869: a change that takes a host off a service records the router names
// its Ingress carries first, so the traffic the host served stays in the
// service's metrics after the operator rewrites the Ingress. The hourly usage
// meter records them too, but never sees a host added and removed between
// two passes.

// serveHosts writes the App's Ingress the way the operator does: one Prefix
// "/" route per host.
func serveHosts(t *testing.T, cl client.Client, app string, hosts ...string) {
	t.Helper()
	class, pathType := "traefik", networkingv1.PathTypePrefix
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: app, Namespace: "default"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &class},
	}
	for _, host := range hosts {
		ingress.Spec.Rules = append(ingress.Spec.Rules, networkingv1.IngressRule{
			Host: host,
			IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{Paths: []networkingv1.HTTPIngressPath{{
				Path: "/", PathType: &pathType,
				Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: app}},
			}}}},
		})
	}
	if err := cl.Create(context.Background(), ingress); err != nil {
		t.Fatal(err)
	}
}

const (
	subdomainRouter = "web-default-web-web-onbex-co@kubernetes"
	customRouter    = "web-default-web-shop-qa-example-com@kubernetes"
)

// policyAtRecord is an egressRecordingStore that notes the App's subdomain
// policy each time it records, to tell a record before the change from one
// after it.
type policyAtRecord struct {
	egressRecordingStore
	cl       client.Client
	policies []string
}

func (s *policyAtRecord) RecordAppEgressIdentity(ctx context.Context, appID string, identity store.EgressIdentity) error {
	var app appv1alpha1.App
	if err := s.cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
		return err
	}
	s.policies = append(s.policies, app.Spec.SubdomainPolicy)
	return s.egressRecordingStore.RecordAppEgressIdentity(ctx, appID, identity)
}

func TestDisablingTheSubdomainRecordsItsRouterFirst(t *testing.T) {
	app := managedApp("web", "srv-1")
	app.Spec.Hosts = []string{"shop.qa-example.com"}
	rec := &policyAtRecord{}
	svc, cl := newService(rec, app)
	rec.cl = cl
	serveHosts(t, cl, "web", "web.onbex.co", "shop.qa-example.com")

	if _, err := svc.SetSubdomainPolicy(context.Background(), "web", appv1alpha1.SubdomainPolicyDisabled); err != nil {
		t.Fatalf("SetSubdomainPolicy: %v", err)
	}
	got := rec.identities["srv-1"].Routers
	if !slices.Contains(got, subdomainRouter) || !slices.Contains(got, customRouter) {
		t.Fatalf("recorded routers %v, want the subdomain's %s beside %s", got, subdomainRouter, customRouter)
	}
	if len(rec.policies) != 1 || rec.policies[0] == appv1alpha1.SubdomainPolicyDisabled {
		t.Fatalf("recorded with the App's policy at %v, want once, before it was disabled", rec.policies)
	}

	// Enabling it again takes no host away and records nothing.
	rec.identities, rec.policies = nil, nil
	if _, err := svc.SetSubdomainPolicy(context.Background(), "web", appv1alpha1.SubdomainPolicyEnabled); err != nil {
		t.Fatalf("SetSubdomainPolicy enabled: %v", err)
	}
	if rec.identities != nil {
		t.Fatalf("enabling the subdomain recorded %v", rec.identities)
	}
}

func TestRemovingADomainRecordsItsRouterFirst(t *testing.T) {
	app := managedApp("web", "srv-1")
	app.Spec.Hosts = []string{"shop.qa-example.com"}
	rec := &egressRecordingStore{}
	svc, cl := newService(rec, app)
	serveHosts(t, cl, "web", "web.onbex.co", "shop.qa-example.com")

	// Every managed claim change reaches the App through this projection; no
	// claim left verified takes the custom domain off it.
	if err := svc.projectDomainClaims(context.Background(), app, nil); err != nil {
		t.Fatalf("projectDomainClaims: %v", err)
	}
	if got := rec.identities["srv-1"].Routers; !slices.Contains(got, customRouter) {
		t.Fatalf("recorded routers %v, want the removed domain's %s", got, customRouter)
	}

	// A projection that changes nothing records nothing.
	rec.identities = nil
	if err := svc.projectDomainClaims(context.Background(), app, nil); err != nil {
		t.Fatalf("projectDomainClaims again: %v", err)
	}
	if rec.identities != nil {
		t.Fatalf("an unchanged projection recorded %v", rec.identities)
	}
}
