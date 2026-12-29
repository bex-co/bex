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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

// The platform-host fallback route is a platform manifest (the operator may
// not write Ingresses in bex-system): every platform host at the lowest
// priority, to the activator. An App's own route never pins a priority, so
// Traefik's rule-length default always ranks it above (w4/m235 t008). A
// wildcard custom domain's route is pinned as low (w4/m326), but it can never
// cover a platform host: those are reserved.
func TestPlatformHostFallbackRouteIsTheLowestPriorityCatchAll(t *testing.T) {
	var ing networkingv1.Ingress
	readYAML(t, filepath.Join("..", "..", "config", "activator", "platform-host-fallback-ingress.yaml"), &ing)
	rule := ing.Spec.Rules[0]
	backend := rule.HTTP.Paths[0].Backend.Service
	if ing.Annotations[traefikRouterPriorityAnnotation] != "1" || rule.Host != "*.onbex.co" ||
		backend.Name != "activator" || backend.Port.Number != 8888 ||
		len(ing.Spec.TLS) != 1 || ing.Spec.TLS[0].SecretName != "" || *ing.Spec.IngressClassName != ingressClassTraefik {
		t.Fatalf("fallback route = %+v", ing)
	}

	// Plain HTTP redirects to HTTPS first, as on Render and every App route
	// (w8/320). The annotation names the Middleware after config/default's
	// namespace and namePrefix, which kustomize does not apply inside
	// annotation values, so derive the expected reference from both files.
	var kust struct {
		Namespace  string `json:"namespace"`
		NamePrefix string `json:"namePrefix"`
	}
	readYAML(t, filepath.Join("..", "..", "config", "default", "kustomization.yaml"), &kust)
	var mw struct {
		Metadata struct {
			Name        string            `json:"name"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
		Spec map[string]any `json:"spec"`
	}
	readYAML(t, filepath.Join("..", "..", "config", "activator", "platform-host-fallback-https.yaml"), &mw)
	wantRef := traefikMiddlewareRef(kust.Namespace, kust.NamePrefix+mw.Metadata.Name)
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantRef {
		t.Fatalf("fallback middlewares = %q, want %q", got, wantRef)
	}
	if !reflect.DeepEqual(mw.Spec, platformFallbackRedirectSpec) || mw.Metadata.Annotations["argocd.argoproj.io/sync-wave"] != "-1" {
		t.Fatalf("fallback redirect = %+v, want platformFallbackRedirectSpec synced ahead of the Ingress", mw)
	}

	app := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	(&AppReconciler{}).applyIngressRouting(app, nil)
	if _, ok := app.Annotations[traefikRouterPriorityAnnotation]; ok {
		t.Fatal("an App route pins a priority; it must keep Traefik's default above the fallback")
	}
}

// platformFallbackRedirectSpec is the unknown-host fallback's redirect
// (platform-host-fallback-https.yaml): httpsRedirectSpec's, whose
// passed-through 404 also reads cf-cache-status DYNAMIC with no rndr-id, as
// Render's no-such-service answer does (w4/m703). The bodies it holds take a
// share of their own.
var platformFallbackRedirectSpec = map[string]any{traefikPluginKey: map[string]any{
	"bexClientIPHeaders": map[string]any{"httpsRedirect": true, "platformFallback": true, "workspace": "platform-host-fallback"},
}}

// The two shared routes that lead to no workspace, the unknown-host fallback
// and the sandbox ports, hold request bodies in the edge pod's room each under
// a name of its own, so uploads on one leave the other its share.
func TestSharedRoutesHoldBodiesUnderNamesOfTheirOwn(t *testing.T) {
	names := map[string]string{}
	for _, file := range []string{
		filepath.Join("activator", "platform-host-fallback-https.yaml"),
		filepath.Join("sandbox-ports", "ingressroute.yaml"),
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "config", file))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for doc := range strings.SplitSeq(string(raw), "\n---\n") {
			var mw struct {
				Kind string `json:"kind"`
				Spec struct {
					Plugin map[string]struct {
						HTTPSRedirect bool   `json:"httpsRedirect"`
						Workspace     string `json:"workspace"`
					} `json:"plugin"`
				} `json:"spec"`
			}
			if err := yaml.Unmarshal([]byte(doc), &mw); err != nil {
				t.Fatal(err)
			}
			config := mw.Spec.Plugin[clientIPHeadersPluginKey]
			if mw.Kind != "Middleware" || !config.HTTPSRedirect {
				continue
			}
			found++
			if other, taken := names[config.Workspace]; config.Workspace == "" || taken {
				t.Errorf("%s holds bodies under %q, as %q does; want a name of its own", file, config.Workspace, other)
			}
			names[config.Workspace] = file
		}
		if found != 1 {
			t.Errorf("%s has %d redirect Middlewares, want 1", file, found)
		}
	}
}

func readYAML(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}
