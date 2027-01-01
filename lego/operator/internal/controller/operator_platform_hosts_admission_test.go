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
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The rules of operator-platform-hosts-admission.yaml, by message.
const (
	ingressHostRule       = "an Ingress the bex operator writes names every host it serves, and none of the platform's own"
	ingressAnnotationRule = "an Ingress the bex operator writes sets no Traefik or cert-manager annotation but its middlewares, its ClusterIssuer and a wildcard's lowest router priority"
	certificateNameRule   = "a Certificate the bex operator writes names DNS names alone, and none of the platform's own but a public datastore's"
)

var _ = Describe("Operator platform host admission", func() {
	It("grants the operator no Traefik kind but Middlewares", func() {
		var granted []string
		for _, role := range parseClusterRoles(operatorRoleFile) {
			for _, rule := range role.Rules {
				if slices.Contains(rule.APIGroups, "traefik.io") {
					granted = append(granted, rule.Resources...)
				}
			}
		}
		Expect(granted).To(ConsistOf("middlewares"))
	})

	It("admits what the controllers route and certify, and none of the platform's hosts", func() {
		const (
			workspace = "tea-00000000000000000000"
			// The ops workspace's namespace, as the policy names it.
			ops = "tea-d98210cbbpdc73dcrkvg"
		)
		admin, operator := operatorAdmissionServer()
		for _, object := range yamlObjects("../../../../deploy/gitops/overlays/prod/operator-platform-hosts-admission.yaml") {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		for _, name := range []string{workspace, ops} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{
				"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
				"app.bex.co/regime": "hosting", labelWorkspace: name,
			}}})).To(Succeed())
		}

		type ingressChange func(*networkingv1.Ingress)
		type certificateSpec map[string]any
		rule := func(host string) networkingv1.IngressRule {
			return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{Path: "/", PathType: new(networkingv1.PathTypePrefix), Backend: *ingressBackend("svc")}}}}}
		}
		ingress := func(name string, changes ...ingressChange) *networkingv1.Ingress {
			ing := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: workspace, Annotations: map[string]string{}},
				Spec: networkingv1.IngressSpec{IngressClassName: new("traefik"), Rules: []networkingv1.IngressRule{rule("shop.example.com")}}}
			for _, change := range changes {
				change(ing)
			}
			return ing
		}
		serving := func(host string) ingressChange {
			return func(ing *networkingv1.Ingress) { ing.Spec.Rules = append(ing.Spec.Rules, rule(host)) }
		}
		certifying := func(host string) ingressChange {
			return func(ing *networkingv1.Ingress) {
				ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{host}, SecretName: "tls"})
			}
		}
		annotated := func(key, value string) ingressChange {
			return func(ing *networkingv1.Ingress) { ing.Annotations[key] = value }
		}
		inOps := func(ing *networkingv1.Ingress) { ing.Namespace = ops }
		fallback := func(service string) ingressChange {
			return func(ing *networkingv1.Ingress) { ing.Spec.DefaultBackend = ingressBackend(service) }
		}
		certificate := func(name string, spec certificateSpec) *unstructured.Unstructured {
			cert := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"secretName": name, "issuerRef": clusterIssuerRef("letsencrypt-prod")}}}
			cert.SetGroupVersionKind(certManagerCertificateGVK)
			cert.SetNamespace(workspace)
			cert.SetName(name)
			maps.Copy(cert.Object["spec"].(map[string]any), spec)
			return cert
		}
		named := func(names ...string) certificateSpec { return certificateSpec{"dnsNames": stringsAsAny(names)} }
		create := func(object client.Object) string {
			return operatorRefusal(operator.Create(ctx, object.DeepCopyObject().(client.Object), client.DryRunAll))
		}
		Eventually(func() string { return create(certificate("active", named("api.bex.co"))) }, 20*time.Second, 100*time.Millisecond).
			Should(Equal(certificateNameRule), "the binding must become active")

		var wrong []string
		verdict := func(name, got, want string) {
			if got != want {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}

		By("refusing the platform's hosts, whatever part of an Ingress names them")
		platform := []string{"bex.co", "forum.bex.co", "api.bex.co", "a.b.bex.co", "dpg-1.db.bex.co", "*.bex.co", "*.api.bex.co", "*.co", "onbex.co", "*.onbex.co",
			"objects.onbex.co", "www.shop.onbex.co", "pub-0123456789abcdefghij.onbex.co", "sbx-0123456789abcdefghij--3000.onbex.co",
			"onbex.run", "*.onbex.run", "sbx-0123456789abcdefghij--3000.onbex.run", "shop.onbex.run", "a.b.onbex.run"}
		for _, host := range platform {
			verdict("a rule for "+host, create(ingress("new", serving(host))), ingressHostRule)
			verdict("a TLS entry for "+host, create(ingress("new", certifying(host))), ingressHostRule)
		}
		verdict("a rule for any host", create(ingress("new", serving(""))), ingressHostRule)
		// The API server itself refuses a host in capitals or with a dot at its end
		// (422) before the policy, whose patterns are lower case and end without
		// that dot, reads it.
		for _, host := range []string{"Auth.Bex.Co", "auth.bex.co."} {
			for part, change := range map[string]ingressChange{"rule": serving(host), "TLS entry": certifying(host)} {
				if err := operator.Create(ctx, ingress("new", change), client.DryRunAll); !apierrors.IsInvalid(err) {
					wrong = append(wrong, fmt.Sprintf("a %s for %q: %v, not the API server's own 422", part, host, err))
				}
			}
		}
		verdict("a default backend", create(ingress("new", fallback("svc"))), ingressHostRule)
		verdict("a default backend alone", create(ingress("new", fallback("svc"), func(ing *networkingv1.Ingress) { ing.Spec.Rules = nil })), ingressHostRule)
		for key, value := range map[string]string{
			traefikRouterPriorityAnnotation:                      "2",
			"Traefik.ingress.kubernetes.io/router.priority":      "1",
			"traefik.ingress.kubernetes.io/router.entrypoints":   "ssh",
			"traefik.ingress.kubernetes.io/router.tls.options":   "",
			"cert-manager.io/common-name":                        "shop.example.com",
			"cert-manager.io/issuer":                             "another",
			"acme.cert-manager.io/http01-edit-in-place":          "true",
			"acme.cert-manager.io/http01-ingress-class":          "another",
			"traefik.ingress.kubernetes.io/router.middlewares.x": "x",
		} {
			verdict("the annotation "+key, create(ingress("new", annotated(key, value))), ingressAnnotationRule)
		}
		verdict("an annotation of another program", create(ingress("new", annotated("example.com/note", "x"))), "")

		By("refusing a Certificate for one, and one that names anything but DNS names")
		for _, host := range slices.DeleteFunc(slices.Clone(platform), func(host string) bool { return host == "dpg-1.db.bex.co" }) {
			verdict("a Certificate for "+host, create(certificate("new", named("shop.example.com", host))), certificateNameRule)
		}
		for _, host := range []string{"oregon-keyvalue.kv.bex.co", "*.kv.bex.co", "a.dpg-1.db.bex.co", "db.bex.co",
			"API.bex.co", "api.bex.co.", "api.bex.co\n", " shop.example.com", "localhost", "192.0.2.1/32", ""} {
			verdict(fmt.Sprintf("a Certificate for %q", host), create(certificate("new", named("shop.example.com", host))), certificateNameRule)
		}
		verdict("a Certificate for nothing", create(certificate("new", nil)), certificateNameRule)
		fields := certificateSpec{"commonName": "shop.example.com", "literalSubject": "CN=shop.example.com", "ipAddresses": []any{"192.0.2.1"},
			"uris": []any{"spiffe://example.com/shop"}, "emailAddresses": []any{"shop@example.com"}, "otherNames": []any{map[string]any{"oid": "1.2.3", "utf8Value": "shop"}}}
		for field, value := range fields {
			spec := named("shop.example.com")
			spec[field] = value
			verdict("a Certificate with "+field, create(certificate("new", spec)), certificateNameRule)
		}

		By("letting the ops workspace alone serve the operator's own sites, and none of the platform's hosts")
		own := []string{"bex.co", "forum.bex.co", "a.b.bex.co"}
		for _, host := range append(slices.Clone(own), "www.bex.co", "api-docs.bex.co", "api.docs.bex.co") {
			verdict("the ops workspace's rule for "+host, create(ingress("new", inOps, serving(host))), "")
			verdict("the ops workspace's TLS entry for "+host, create(ingress("new", inOps, certifying(host))), "")
		}
		for _, host := range append(slices.DeleteFunc(slices.Clone(platform), func(host string) bool { return slices.Contains(own, host) }),
			"auth.bex.co", "dashboard.bex.co", "oauth.bex.co", "obs.bex.co", "oidc.bex.co", "ssh.bex.co",
			"v1.api.bex.co", "db.bex.co", "kv.bex.co", "oregon-keyvalue.kv.bex.co", "*.db.bex.co") {
			verdict("the ops workspace's rule for "+host, create(ingress("new", inOps, serving(host))), ingressHostRule)
			verdict("the ops workspace's TLS entry for "+host, create(ingress("new", inOps, certifying(host))), ingressHostRule)
		}
		verdict("the ops workspace's rule for any host", create(ingress("new", inOps, serving(""))), ingressHostRule)
		opsCertificate := certificate("new", named("forum.bex.co"))
		opsCertificate.SetNamespace(ops)
		verdict("a Certificate the operator itself writes for an own site", create(opsCertificate), certificateNameRule)

		By("letting an update keep what the stored object names, and add none")
		type update struct {
			stored, change client.Object
			rule           string
		}
		updates := map[string]update{}
		stored := []ingressChange{serving("bex.co"), serving(""), certifying("www.bex.co"), fallback("svc"),
			annotated("traefik.ingress.kubernetes.io/router.entrypoints", "websecure"), annotated("cert-manager.io/common-name", "bex.co")}
		for name, u := range map[string]struct {
			change ingressChange
			rule   string
		}{
			"another customer's host":        {serving("new.example.com"), ""},
			"a rule fewer":                   {func(ing *networkingv1.Ingress) { ing.Spec.Rules = ing.Spec.Rules[1:] }, ""},
			"no default backend":             {func(ing *networkingv1.Ingress) { ing.Spec.DefaultBackend = nil }, ""},
			"an annotation fewer":            {func(ing *networkingv1.Ingress) { delete(ing.Annotations, "cert-manager.io/common-name") }, ""},
			"a rule for a second host":       {serving("api.bex.co"), ingressHostRule},
			"a rule for a host of its TLS":   {serving("www.bex.co"), ingressHostRule},
			"a TLS entry for a second host":  {certifying("api.bex.co"), ingressHostRule},
			"a TLS entry for a rule's host":  {certifying("bex.co"), ingressHostRule},
			"another default backend":        {fallback("other"), ingressHostRule},
			"a second annotation":            {annotated("traefik.ingress.kubernetes.io/router.tls", "true"), ingressAnnotationRule},
			"an empty second annotation":     {annotated("traefik.ingress.kubernetes.io/router.tls", ""), ingressAnnotationRule},
			"another value of an annotation": {annotated("cert-manager.io/common-name", "api.bex.co"), ingressAnnotationRule},
		} {
			updates["an Ingress updated with "+name] = update{ingress("stored", stored...), ingress("stored", append(slices.Clone(stored), u.change)...), u.rule}
		}
		old := named("bex.co", "www.bex.co")
		maps.Copy(old, fields)
		with := func(field string, value any) certificateSpec {
			spec := maps.Clone(old)
			spec[field] = value
			return spec
		}
		bare := certificateSpec{"ipAddresses": []any{"192.0.2.1"}}
		reissued := maps.Clone(bare)
		reissued["issuerRef"] = clusterIssuerRef("google")
		for name, u := range map[string]struct {
			old, spec certificateSpec
			rule      string
		}{
			"another issuer":              {old, with("issuerRef", clusterIssuerRef("google")), ""},
			"a name fewer":                {old, with("dnsNames", []any{"bex.co"}), ""},
			"a customer's name":           {old, with("dnsNames", []any{"bex.co", "shop.example.com"}), ""},
			"a platform name more":        {old, with("dnsNames", []any{"bex.co", "api.bex.co"}), certificateNameRule},
			"no names":                    {old, with("dnsNames", []any{}), certificateNameRule},
			"another common name":         {old, with("commonName", "bex.co"), certificateNameRule},
			"another address":             {old, with("ipAddresses", []any{"192.0.2.1", "192.0.2.2"}), certificateNameRule},
			"another issuer and no names": {bare, reissued, ""},
			"its first other name":        {named("shop.example.com"), certificateSpec{"dnsNames": []any{"shop.example.com"}, "commonName": "api.bex.co"}, certificateNameRule},
		} {
			updates["a Certificate updated with "+name] = update{certificate("stored", u.old), certificate("stored", u.spec), u.rule}
		}
		for name, u := range updates {
			Expect(admin.Create(ctx, u.stored)).To(Succeed(), "another writer is not held: "+name)
			u.change.SetResourceVersion(u.stored.GetResourceVersion())
			verdict(name, operatorRefusal(operator.Update(ctx, u.change, client.DryRunAll)), u.rule)
			Expect(operator.Delete(ctx, u.stored)).To(Succeed(), name)
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each write must be refused by its rule, and the others admitted")

		By("routing each kind of host as the App controller does")
		apps := &AppReconciler{Client: operator, Scheme: admin.Scheme(), BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			SecondClusterIssuer: "google", WildcardClusterIssuer: "letsencrypt-dns01-delegated", HTTPSRedirect: true}
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "srv-shop", Namespace: workspace, Labels: map[string]string{labelWorkspace: workspace}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "example.test/app:1", Port: 3000}}
		Expect(admin.Create(ctx, app)).To(Succeed())
		many := make([]string, 0, 101)
		for i := range cap(many) {
			many = append(many, fmt.Sprintf("h%03d.%s.%s.%s.example.com", i, strings.Repeat("a", 63), strings.Repeat("b", 63), strings.Repeat("c", 63)))
		}
		for _, hosts := range [][]string{
			{"shop.onbex.co"},
			{"shop.onbex.co", "example.com", "www.example.com", "*.wild.example.com"},
			{"shop-pr-12.onbex.co", "pub-site.onbex.co", "sbx-shop.onbex.co", "notbex.co", "bex.co.example.com", "bex.co.uk", "objects.example.com", "*.co.uk"},
			{"onbex.run.example.com", "notonbex.run"},
			many,
		} {
			app.Spec.HostRedirects = nil
			if slices.Contains(hosts, "www.example.com") {
				app.Spec.HostRedirects = map[string]string{"www.example.com": "example.com"}
			}
			Expect(apps.reconcileIngress(ctx, app, hosts, "svc", 80, nil)).To(Succeed(), hosts[0])
			var list networkingv1.IngressList
			Expect(admin.List(ctx, &list, client.InNamespace(workspace))).To(Succeed())
			var routed []string
			for _, ing := range list.Items {
				for _, r := range ing.Spec.Rules {
					routed = append(routed, r.Host)
				}
			}
			Expect(routed).To(ConsistOf(hosts))
		}

		site := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "srv-site", Namespace: ops, Labels: map[string]string{labelWorkspace: ops}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "example.test/app:1", Port: 3000}}
		Expect(admin.Create(ctx, site)).To(Succeed())
		for _, hosts := range [][]string{{"site.onbex.co", "example.org"}, {"site.onbex.co", "example.org", "bex.co", "forum.bex.co"}} {
			Expect(apps.reconcileIngress(ctx, site, hosts, "svc", 80, nil)).To(Succeed(), "the ops workspace's %v", hosts)
		}

		By("moving a customer's certificate to the other CA")
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(app), app)).To(Succeed())
		written := &networkingv1.Ingress{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(app), written)).To(Succeed())
		entry := written.Spec.TLS[0]
		shim := certificate(entry.SecretName, named(entry.Hosts...))
		shim.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(written, networkingv1.SchemeGroupVersion.WithKind("Ingress"))})
		Expect(admin.Create(ctx, shim)).To(Succeed())
		shim.Object["status"] = map[string]any{"failedIssuanceAttempts": int64(3), "lastFailureTime": time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339),
			"conditions": []any{map[string]any{"type": "Issuing", "status": "False", "reason": "Failed", "message": "refused", "lastTransitionTime": metav1.Now().UTC().Format(time.RFC3339)}}}
		Expect(admin.Status().Update(ctx, shim)).To(Succeed())
		Expect(apps.settleCertificateIssuers(ctx, written)).To(Succeed())
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(shim), shim)).To(Succeed())
		issuer, _, _ := unstructured.NestedString(shim.Object, "spec", "issuerRef", "name")
		Expect(issuer).To(Equal("google"))

		By("certifying public datastores under their own names")
		databases := &DatabaseReconciler{Client: operator, Scheme: admin.Scheme(), PublicCertIssuer: "letsencrypt-prod", DBDomain: "db.bex.co"}
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-0123456789abcdefghij", Namespace: workspace, UID: "db-uid", Labels: map[string]string{labelWorkspace: workspace}},
			Spec: appv1alpha1.DatabaseSpec{Public: true, Pooler: true, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east-1"}}}}
		names := databaseServerAltDNSNames(db, databases.DBDomain)
		Expect(names).To(HaveLen(4))
		for _, names := range [][]string{names[:1], names} {
			_, err := databases.requestPublicCertificate(ctx, db, names)
			Expect(err).NotTo(HaveOccurred(), "%v", names)
		}
		keyValues := &KeyValueReconciler{Client: operator, Scheme: admin.Scheme(), ClusterIssuer: "letsencrypt-prod", KvDomain: "kv.bex.co"}
		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-0123456789abcdefghij", Namespace: workspace, UID: "kv-uid", Labels: map[string]string{labelWorkspace: workspace}}}
		_, err := keyValues.reconcileKeyValueTLS(ctx, kv, true, true, keyValueTLSName(kv))
		Expect(err).NotTo(HaveOccurred())
	})
})

func ingressBackend(service string) *networkingv1.IngressBackend {
	return &networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: service, Port: networkingv1.ServiceBackendPort{Number: 80}}}
}
