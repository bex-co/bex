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
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3/m748: PostgreSQL 19 is a version a new Database may name, and 18 is
// still what a Database that names none runs, as on Render ("Major versions
// 13 through 19 are available for all new instances", "defaults to 18").
var _ = Describe("Database on PostgreSQL 19", func() {
	project := func(ctx SpecContext, name, version string) (image string, preload []string, parameters map[string]string) {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: name, Version: version}}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		key := client.ObjectKeyFromObject(db)
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cluster)
			if err := k8sClient.Get(ctx, key, db); err == nil {
				db.Finalizers = nil
				Expect(k8sClient.Update(ctx, db)).To(Succeed())
				Expect(k8sClient.Delete(ctx, db)).To(Succeed())
			}
		})
		r := &DatabaseReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, key, cluster)).To(Succeed())
		image, _, _ = unstructured.NestedString(cluster.Object, "spec", "imageName")
		preload, _, _ = unstructured.NestedStringSlice(cluster.Object, "spec", "postgresql", "shared_preload_libraries")
		parameters, _, _ = unstructured.NestedStringMap(cluster.Object, "spec", "postgresql", "parameters")
		return image, preload, parameters
	}

	It("runs version 19 on the 19 image, with what that image carries", func(ctx SpecContext) {
		image, preload, parameters := project(ctx, "dpg-version-19", "19")
		want, bexOperand := cnpgOperandImage("19")
		Expect(image).To(Equal(want))
		// CloudNativePG reads the major from the tag's leading version.
		Expect(image).To(ContainSubstring(":19."))
		Expect(image).To(ContainSubstring("@sha256:"))
		// The 19 image has no TimescaleDB, and the adopted 19 digest was
		// built before 19's recipe carried pg_duckdb (operandsWithoutPgDuckdb):
		// a preload the server cannot find would keep it from starting.
		Expect(preload).NotTo(ContainElement("timescaledb"))
		Expect(preload).NotTo(ContainElement("pg_duckdb"))
		Expect(parameters).NotTo(HaveKey("timescaledb.license"))
		Expect(parameters).NotTo(HaveKey("duckdb.postgres_role"))
		if bexOperand {
			Expect(preload).To(Equal([]string{"pg_stat_statements", "pg_ivm", "pgaudit"}))
			admitted := slices.DeleteFunc(slices.Clone(pgExtensionAllowlist["19"]), func(name string) bool { return name == "pg_duckdb" })
			Expect(parameters["extwlist.extensions"]).To(Equal(strings.Join(admitted, ",")))
			Expect(parameters["output_plugin_libraries"]).To(Equal("pgoutput,test_decoding,wal2json"))
		}
	})

	It("still runs 18 when no version is named", func(ctx SpecContext) {
		image, _, _ := project(ctx, "dpg-version-default", "")
		Expect(appv1alpha1.DefaultPostgresVersion).To(Equal("18"))
		Expect(image).To(Equal(bexOperandImages["18"]))
		Expect(image).To(ContainSubstring(":18."))
	})

	It("refuses a version outside 13 through 19 at admission", func(ctx SpecContext) {
		for _, version := range []string{"12", "20"} {
			db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-version-" + version, Namespace: "default"},
				Spec: appv1alpha1.DatabaseSpec{Name: "version-" + version, Version: version}}
			err := k8sClient.Create(ctx, db)
			Expect(err).To(HaveOccurred(), "version %s was admitted", version)
			Expect(err.Error()).To(ContainSubstring("spec.version"))
		}
	})
})
