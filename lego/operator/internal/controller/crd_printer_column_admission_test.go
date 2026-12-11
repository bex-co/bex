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
	"bytes"
	"io"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// The CVE-2026-124275 stop-gap (w5/m984) runs in a real API server. Admission
// runs after a CRD's own validation, so every denial is checked to be the
// policy's: a jsonPath the API server rejects first would pass a bare
// "was refused" check without the policy doing anything.
var _ = Describe("CRD printer-column admission (CVE-2026-124275)", func() {
	It("denies a printer column whose jsonPath contains range on create and update, and admits the rest", func() {
		// The policy matches every CRD write in the cluster: give it its own
		// API server so the suite's CRDs and sibling specs never meet it.
		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(env.Stop)
		cfg, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		scheme := runtime.NewScheme()
		Expect(apiextensionsv1.AddToScheme(scheme)).To(Succeed())
		admin, err := client.New(cfg, client.Options{Scheme: scheme})
		Expect(err).NotTo(HaveOccurred())

		data, err := os.ReadFile("../../../../deploy/gitops/base/crd-printer-column-admission.yaml")
		Expect(err).NotTo(HaveOccurred())
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			object := &unstructured.Unstructured{}
			if err := decoder.Decode(object); err == io.EOF {
				break
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}

		deniedByPolicy := func(err error) bool {
			return err != nil && strings.Contains(err.Error(), "bex-crd-printer-column-range")
		}
		// Await the binding's activation without persisting anything.
		Eventually(func() bool {
			return deniedByPolicy(admin.Create(ctx, printerColumnCRD("probes", ".spec.range"), client.DryRunAll))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())

		for _, jsonPath := range []string{
			// The advisory's trigger, the range keyword. A column's jsonPath must
			// start with "." and the table printer parses it inside braces, so
			// this is the form the API server admits.
			".spec}{range .spec.items[*]}{.name}{end",
			".spec.range",           // a field merely named range: the advisory's rule denies it too
			".status.rangeStart",    // the substring anywhere
			".metadata.annotations", // admitted in the first version, denied in the second
		} {
			crd := printerColumnCRD("widgets", jsonPath)
			if jsonPath == ".metadata.annotations" {
				second := crd.Spec.Versions[0].DeepCopy()
				second.Name, second.Storage = "v1beta1", false
				second.AdditionalPrinterColumns[0].JSONPath = ".spec.range"
				crd.Spec.Versions = append(crd.Spec.Versions, *second)
			}
			err := admin.Create(ctx, crd)
			Expect(deniedByPolicy(err)).To(BeTrue(), "%s: %v", jsonPath, err)
		}

		admitted := printerColumnCRD("gadgets", ".spec.replicas")
		Expect(admin.Create(ctx, admitted)).To(Succeed())
		Expect(admin.Create(ctx, printerColumnCRD("gizmos", ""))).To(Succeed(), "a CRD with no printer columns")

		Eventually(func(g Gomega) {
			current := &apiextensionsv1.CustomResourceDefinition{}
			g.Expect(admin.Get(ctx, client.ObjectKeyFromObject(admitted), current)).To(Succeed())
			current.Spec.Versions[0].AdditionalPrinterColumns = append(current.Spec.Versions[0].AdditionalPrinterColumns,
				apiextensionsv1.CustomResourceColumnDefinition{Name: "Range", Type: "string", JSONPath: ".spec}{range .spec.items[*]}{.name}{end"})
			err := admin.Update(ctx, current)
			g.Expect(deniedByPolicy(err)).To(BeTrue(), "%v", err)
		}, 10*time.Second, 100*time.Millisecond).Should(Succeed())
		current := &apiextensionsv1.CustomResourceDefinition{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(admitted), current)).To(Succeed())
		current.Spec.Versions[0].AdditionalPrinterColumns[0].Description = "replica count"
		Expect(admin.Update(ctx, current)).To(Succeed(), "an update that adds no range column")
	})
})

// printerColumnCRD is a namespaced CRD with one printer column on jsonPath,
// or none when jsonPath is empty.
func printerColumnCRD(plural, jsonPath string) *apiextensionsv1.CustomResourceDefinition {
	preserve := true
	version := apiextensionsv1.CustomResourceDefinitionVersion{
		Name: "v1", Served: true, Storage: true,
		Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: &preserve}},
	}
	if jsonPath != "" {
		version.AdditionalPrinterColumns = []apiextensionsv1.CustomResourceColumnDefinition{{Name: "Column", Type: "string", JSONPath: jsonPath}}
	}
	kind := strings.ToUpper(plural[:1]) + strings.TrimSuffix(plural[1:], "s")
	return &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: plural + ".cve.example.com"},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group:    "cve.example.com",
			Names:    apiextensionsv1.CustomResourceDefinitionNames{Plural: plural, Singular: strings.TrimSuffix(plural, "s"), Kind: kind, ListKind: kind + "List"},
			Scope:    apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{version},
		},
	}
}
