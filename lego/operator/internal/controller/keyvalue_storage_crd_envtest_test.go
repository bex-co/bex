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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var _ = Describe("KeyValue CRD storageGB validation", func() {
	It("enforces minimum 0 and maximum tiers.Valkey.MaxStorageGB of a paid plan at Kubernetes CRD admission", func() {
		maxGB := tiers.Valkey.MaxStorageGB("starter")
		Expect(maxGB).To(BeNumerically(">", 0))

		dryRunCreate := func(name, plan string, storageGB int32) error {
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec: appv1alpha1.KeyValueSpec{
					Name:      name,
					Plan:      plan,
					StorageGB: storageGB,
				},
			}
			return k8sClient.Create(ctx, kv, client.DryRunAll)
		}

		Expect(apierrors.IsInvalid(dryRunCreate("kv-crd-neg", "free", -1))).To(BeTrue(), "negative storageGB must be rejected by CRD")
		Expect(apierrors.IsInvalid(dryRunCreate("kv-crd-over", "starter", maxGB+1))).To(BeTrue(), "storageGB above catalog cap must be rejected by CRD")
		Expect(apierrors.IsInvalid(dryRunCreate("kv-crd-huge", "free", 999999))).To(BeTrue(), "huge storageGB must be rejected by CRD")

		Expect(dryRunCreate("kv-crd-zero", "free", 0)).To(Succeed())
		Expect(dryRunCreate("kv-crd-at-cap", "starter", maxGB)).To(Succeed())
	})
})
