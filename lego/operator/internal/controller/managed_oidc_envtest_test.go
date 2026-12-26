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
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	oidcTrigger  = "AWS_ROLE_ARN"
	oidcFileEnv  = "AWS_WEB_IDENTITY_TOKEN_FILE"
	oidcFilePath = "/var/lib/render/oidc/aws.jwt"
	oidcRoleARN  = "arn:aws:iam::123456789012:role/bex-qa"
	atlasTrigger = "MONGODB_ATLAS_OIDC_AUDIENCE"
	atlasFileEnv = "MONGODB_ATLAS_IDENTITY_TOKEN_FILE"
)

func TestWithManagedOIDCReplacesTheServicesOwnValueAndKeepsPortLast(t *testing.T) {
	aws, _ := appv1alpha1.ManagedOIDCProviderNamed("aws")
	env := withManagedOIDC([]corev1.EnvVar{
		{Name: "A", Value: "1"}, {Name: oidcFileEnv, Value: "/tmp/mine"}, {Name: portEnvName, Value: "10000"},
	}, []appv1alpha1.ManagedOIDCProvider{aws})
	want := []corev1.EnvVar{{Name: "A", Value: "1"}, {Name: oidcFileEnv, Value: oidcFilePath}, {Name: portEnvName, Value: "10000"}}
	if !equality.Semantic.DeepEqual(env, want) {
		t.Fatalf("env = %+v\nwant %+v", env, want)
	}
	mine := []corev1.EnvVar{{Name: oidcFileEnv, Value: "/tmp/mine"}, {Name: portEnvName, Value: "10000"}}
	if got := withManagedOIDC(mine, nil); !equality.Semantic.DeepEqual(got, mine) {
		t.Fatalf("with no mount, the service's own value must stay: %+v", got)
	}
}

// TestTemplateManagedOIDCReadsWhatTheProjectionWrote: a restored template's
// mounts and delivery are recognized from the platform's projection, the
// shared Secret's or the driver's volume, so a cancel that restores a release
// keeps its tokens signed the way its pods read them.
func TestTemplateManagedOIDCReadsWhatTheProjectionWrote(t *testing.T) {
	aws, _ := appv1alpha1.ManagedOIDCProviderNamed("aws")
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	for _, instanceTokens := range []bool{false, true} {
		var tmpl corev1.PodTemplateSpec
		tmpl.Spec.Containers = []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}
		withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws}, instanceTokens: instanceTokens})
		got := templateManagedOIDC(tmpl)
		if got == nil || !slices.Equal(got.Providers, []string{"aws"}) || !got.RenderFileNames || got.InstanceTokens != instanceTokens {
			t.Fatalf("instance tokens %v: decision read back = %+v, want [aws] with Render's names", instanceTokens, got)
		}
		if _, ok := tmpl.Annotations[managedOIDCGCPAnnotation]; ok {
			t.Fatalf("a template without GCP carries the GCP inputs annotation: %v", tmpl.Annotations)
		}
	}
	user := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: oidcFileEnv, Value: "/tmp/mine"}}}}}}
	if got := templateManagedOIDC(user); got != nil {
		t.Fatalf("a service's own %s is no mount: %+v", oidcFileEnv, got)
	}
	other := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: managedOIDCVolumeName,
		VolumeSource: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{Driver: "other.csi.example", VolumeAttributes: map[string]string{"providers": "aws"}}}}}}}
	if got := templateManagedOIDC(other); got != nil {
		t.Fatalf("another driver's volume is no mount: %+v", got)
	}
}

// TestADriverDeliveredReleaseMountsItsOwnTokens (w41/m9, ADR116 D9
// amendment): a release decided with instance tokens mounts a read-only
// volume of managed-oidc.csi.bex.co whose attributes record its providers
// and its GCP and Atlas inputs, sets the same file variables, carries no
// inputs annotation, and a cancel that restores the template records the
// same decision.
func TestADriverDeliveredReleaseMountsItsOwnTokens(t *testing.T) {
	st := &appv1alpha1.ManagedOIDCStatus{Generation: 4, Providers: []string{"aws", "gcp", "mongodb-atlas"}, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true,
		GCP:          &appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: "projects/123/locations/global/workloadIdentityPools/p/providers/x", ServiceAccountEmail: "ci@p.iam.gserviceaccount.com"},
		MongoDBAtlas: &appv1alpha1.ManagedOIDCAtlas{Audience: "atlas-prod"}}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 4}}
	app.Status.ManagedOIDC = st
	var tmpl corev1.PodTemplateSpec
	tmpl.Spec.Containers = []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}
	withManagedOIDCPod(&tmpl, app, mountsOf(st))
	if len(tmpl.Spec.Volumes) != 1 || tmpl.Spec.Volumes[0].CSI == nil || tmpl.Spec.Volumes[0].Secret != nil {
		t.Fatalf("volumes = %+v, want the driver's volume alone", tmpl.Spec.Volumes)
	}
	csi := tmpl.Spec.Volumes[0].CSI
	wantAttrs := map[string]string{
		"providers":                   "aws,gcp,mongodb-atlas",
		"gcpWorkloadIdentityProvider": st.GCP.WorkloadIdentityProvider,
		"gcpServiceAccountEmail":      st.GCP.ServiceAccountEmail,
		"mongodbAtlasAudience":        "atlas-prod",
	}
	if csi.Driver != "managed-oidc.csi.bex.co" || csi.ReadOnly == nil || !*csi.ReadOnly || !maps.Equal(csi.VolumeAttributes, wantAttrs) {
		t.Fatalf("CSI volume = %+v, want the driver, read-only, attributes %v", csi, wantAttrs)
	}
	c := tmpl.Spec.Containers[0]
	if !slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool {
		return equality.Semantic.DeepEqual(m, corev1.VolumeMount{Name: managedOIDCVolumeName, MountPath: "/var/lib/render/oidc", ReadOnly: true})
	}) {
		t.Fatalf("mounts = %+v", c.VolumeMounts)
	}
	for name, value := range map[string]string{
		oidcFileEnv:                         oidcFilePath,
		"GOOGLE_APPLICATION_CREDENTIALS":    "/var/lib/render/oidc/gcp-credentials.json",
		"MONGODB_ATLAS_IDENTITY_TOKEN_FILE": "/var/lib/render/oidc/mongodb-atlas.jwt",
	} {
		if !slices.Contains(c.Env, corev1.EnvVar{Name: name, Value: value}) {
			t.Fatalf("env lacks %s=%s: %+v", name, value, c.Env)
		}
	}
	if c.Env[len(c.Env)-1].Name != portEnvName {
		t.Fatalf("PORT is not last: %+v", c.Env)
	}
	if len(tmpl.Annotations) != 0 {
		t.Fatalf("a driver-delivered template carries inputs annotations: %v", tmpl.Annotations)
	}
	app.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 9, Providers: []string{"openai"}, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true}
	recordManagedOIDCOf(app, tmpl)
	restored := *app.Status.ManagedOIDC
	restored.Generation = st.Generation
	if !equality.Semantic.DeepEqual(&restored, st) {
		t.Fatalf("restored decision = %+v, want the template's %+v", &restored, st)
	}
}

// w2/m479: a cancel that restores a served release's template verbatim
// records that template's GCP inputs, not the canceled release's, so bex-api
// writes back the credential configuration the restored pods were decided
// with. A template whose GCP is gone loses the annotation with it.
func TestRecordManagedOIDCOfRestoresTheTemplatesGCPInputs(t *testing.T) {
	aws, _ := appv1alpha1.ManagedOIDCProviderNamed("aws")
	gcp, _ := appv1alpha1.ManagedOIDCProviderNamed("gcp")
	served := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: "projects/123/locations/global/workloadIdentityPools/p/providers/served", ServiceAccountEmail: "svc@p.iam.gserviceaccount.com"}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	var tmpl corev1.PodTemplateSpec
	tmpl.Spec.Containers = []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}
	withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws, gcp}, gcp: &served})

	// The canceled release had moved to another provider.
	app.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 3, Providers: []string{"gcp"}, PlanAllowed: true,
		GCP: &appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: "projects/123/locations/global/workloadIdentityPools/p/providers/canceled"}}
	recordManagedOIDCOf(app, tmpl)
	st := app.Status.ManagedOIDC
	if got := st.Mounted(); !slices.Equal(got, []string{"aws", "gcp"}) {
		t.Fatalf("restored mounts = %v, want [aws gcp]", got)
	}
	if st.GCP == nil || *st.GCP != served {
		t.Fatalf("restored GCP inputs = %+v, want the served template's %+v", st.GCP, served)
	}

	// The next release mounts AWS alone: the template sheds the GCP inputs.
	tmpl.Spec.Containers[0].Env = []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}
	tmpl.Spec.Containers[0].VolumeMounts, tmpl.Spec.Volumes = nil, nil
	withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws}})
	if _, ok := tmpl.Annotations[managedOIDCGCPAnnotation]; ok {
		t.Fatalf("a template that no longer mounts GCP keeps its inputs annotation: %v", tmpl.Annotations)
	}
}

// w41/m6: a cancel that restores a served release's template verbatim
// records the MongoDB Atlas audience that template was decided with, not the
// canceled release's, so bex-api keeps minting the token the restored pods
// read for the audience Atlas expects. A template that no longer mounts Atlas
// loses the annotation with it, and one that mounts neither GCP nor Atlas
// carries no inputs at all.
func TestRecordManagedOIDCOfRestoresTheTemplatesAtlasAudience(t *testing.T) {
	aws, _ := appv1alpha1.ManagedOIDCProviderNamed("aws")
	atlas, _ := appv1alpha1.ManagedOIDCProviderNamed(appv1alpha1.ManagedOIDCMongoDBAtlasName)
	served := appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	var tmpl corev1.PodTemplateSpec
	tmpl.Spec.Containers = []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}
	withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws, atlas}, atlas: &served})
	if got := tmpl.Annotations[managedOIDCAtlasAnnotation]; got != `{"audience":"mongodb-atlas-prod"}` {
		t.Fatalf("Atlas inputs annotation = %q", got)
	}
	if _, ok := tmpl.Annotations[managedOIDCGCPAnnotation]; ok {
		t.Fatalf("a template without GCP carries the GCP inputs annotation: %v", tmpl.Annotations)
	}

	// The canceled release had moved to another audience.
	app.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 3, Providers: []string{"mongodb-atlas"}, PlanAllowed: true,
		MongoDBAtlas: &appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-canceled"}}
	recordManagedOIDCOf(app, tmpl)
	st := app.Status.ManagedOIDC
	if got := st.Mounted(); !slices.Equal(got, []string{"aws", "mongodb-atlas"}) {
		t.Fatalf("restored mounts = %v, want [aws mongodb-atlas]", got)
	}
	if st.MongoDBAtlas == nil || *st.MongoDBAtlas != served {
		t.Fatalf("restored Atlas input = %+v, want the served template's %+v", st.MongoDBAtlas, served)
	}
	if got := st.AudienceOf(atlas); got != "mongodb-atlas-prod" {
		t.Fatalf("restored Atlas audience = %q", got)
	}

	// The next release mounts AWS alone: the template sheds the Atlas input.
	tmpl.Spec.Containers[0].Env = []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}
	tmpl.Spec.Containers[0].VolumeMounts, tmpl.Spec.Volumes = nil, nil
	withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws}})
	if len(tmpl.Annotations) != 0 {
		t.Fatalf("a template that mounts neither GCP nor Atlas keeps inputs annotations: %v", tmpl.Annotations)
	}
	recordManagedOIDCOf(app, tmpl)
	if app.Status.ManagedOIDC.MongoDBAtlas != nil {
		t.Fatalf("a restored template without Atlas recorded an Atlas input: %+v", app.Status.ManagedOIDC.MongoDBAtlas)
	}
}

func TestExistingManagedOIDCReleaseRetainsItsCredentialPaths(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "legacy", Generation: 1}}
	app.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{
		Generation: releaseGeneration(app), Providers: []string{"aws", "gcp"}, PlanAllowed: true,
		GCP: &appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: "projects/123/locations/global/workloadIdentityPools/p/providers/legacy"},
	}
	r := &AppReconciler{}
	mounts, err := r.managedOIDC(context.Background(), app, app)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}}}
	withManagedOIDCPod(&tmpl, app, mounts)
	if len(tmpl.Spec.Volumes) != 1 || tmpl.Spec.Volumes[0].Secret == nil {
		t.Fatal("the existing release lost its credential volume")
	}
	want := []corev1.KeyToPath{
		{Key: "aws-token", Path: "aws-token"}, {Key: "gcp-token", Path: "gcp-token"},
		{Key: "gcp-credentials.json", Path: "gcp-credentials.json"},
	}
	if got := tmpl.Spec.Volumes[0].Secret.Items; !slices.Equal(got, want) {
		t.Fatalf("existing release mounts %v, want %v", got, want)
	}
	if !slices.Contains(tmpl.Spec.Containers[0].Env, corev1.EnvVar{Name: oidcFileEnv, Value: "/var/lib/render/oidc/aws-token"}) {
		t.Fatal("the existing release lost its AWS SDK path")
	}
	recordManagedOIDCOf(app, tmpl)
	if app.Status.ManagedOIDC.RenderFileNames || !slices.Equal(app.Status.ManagedOIDC.Mounted(), []string{"aws", "gcp"}) {
		t.Fatalf("restored template did not retain its credential decision: %+v", app.Status.ManagedOIDC)
	}
}

// w2/m477, docs/ADR116-managed-oidc.md D9: a release whose environment sets
// AWS_ROLE_ARN, in a Pro-or-higher workspace, reads its token from a
// read-only file named by AWS_WEB_IDENTITY_TOKEN_FILE in every container bex
// runs for it. Below Pro nothing is mounted and the release records why; a
// release without the variable has the pod template it always had.
var _ = Describe("Managed OIDC token mounts (w2/m477)", func() {
	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, ManagedOIDCInstanceTokens: true}
	})
	pass := func(nn types.NamespacedName) {
		GinkgoHelper()
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}
	passN := func(nn types.NamespacedName) {
		GinkgoHelper()
		for range 3 {
			pass(nn)
		}
	}
	stampRelease := func(app *appv1alpha1.App) {
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation, 10))
	}
	update := func(nn types.NamespacedName, mutate func(*appv1alpha1.App)) {
		GinkgoHelper()
		app := envtestApp(nn)
		mutate(app)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	}
	create := func(name string, pro bool, mutate func(*appv1alpha1.App)) types.NamespacedName {
		GinkgoHelper()
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Replicas: 1},
		}
		if pro {
			app.Labels = map[string]string{appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled}
		}
		if mutate != nil {
			mutate(app)
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		DeferCleanup(func() {
			if got := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, got) == nil {
				Expect(k8sClient.Delete(ctx, got)).To(Succeed())
				passN(nn)
			}
		})
		return nn
	}
	envSecret := func(name string, data map[string]string) {
		GinkgoHelper()
		s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}, StringData: data}
		Expect(k8sClient.Create(ctx, s)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, s) })
	}
	// appContainerOf is the container running the release's image: "app",
	// or a step Job's single container.
	appContainerOf := func(spec corev1.PodSpec) corev1.Container {
		GinkgoHelper()
		for _, c := range spec.Containers {
			if c.Name == appContainerName || len(spec.Containers) == 1 {
				return c
			}
		}
		Fail("no app container")
		return corev1.Container{}
	}
	// tokenVolume is spec's token directory.
	tokenVolume := func(spec corev1.PodSpec) *corev1.Volume {
		GinkgoHelper()
		for i := range spec.Volumes {
			if spec.Volumes[i].Name == managedOIDCVolumeName {
				return &spec.Volumes[i]
			}
		}
		Fail("no token volume")
		return nil
	}
	// expectFileVariables checks the token directory is mounted read-only
	// at Render's path, the app container names each of files with its
	// provider's variable, and no other provider's.
	expectFileVariables := func(spec corev1.PodSpec, files map[string]string) {
		GinkgoHelper()
		c := appContainerOf(spec)
		Expect(c.VolumeMounts).To(ContainElement(corev1.VolumeMount{Name: managedOIDCVolumeName, MountPath: "/var/lib/render/oidc", ReadOnly: true}))
		for fileEnv, file := range files {
			var named []corev1.EnvVar
			for _, e := range c.Env {
				if e.Name == fileEnv {
					named = append(named, e)
				}
			}
			Expect(named).To(Equal([]corev1.EnvVar{{Name: fileEnv, Value: "/var/lib/render/oidc/" + file}}),
				"exactly the platform's entry: a value the service set gives way")
		}
		for _, p := range appv1alpha1.ManagedOIDCProviders {
			if _, mounted := files[p.FileEnv]; !mounted {
				for _, e := range c.Env {
					Expect(e.Name).NotTo(Equal(p.FileEnv), "a provider the release does not mount")
				}
			}
		}
		Expect(c.Env[len(c.Env)-1].Name).To(Equal(portEnvName), "PORT stays last")
	}
	// expectMountedProviders checks a release decided since w41/m9: the
	// driver's read-only volume, whose attributes name exactly the providers
	// of files, and the app container names each file with its provider's
	// variable. It returns the volume's attributes.
	expectMountedProviders := func(spec corev1.PodSpec, app string, files map[string]string) map[string]string {
		GinkgoHelper()
		vol := tokenVolume(spec)
		Expect(vol.Secret).To(BeNil(), "a release decided now does not read the shared %s-oidc", app)
		Expect(vol.CSI).NotTo(BeNil(), "the driver's volume")
		Expect(vol.CSI.Driver).To(Equal("managed-oidc.csi.bex.co"))
		Expect(vol.CSI.ReadOnly).To(Equal(new(true)))
		var providers []string
		for _, p := range appv1alpha1.ManagedOIDCProviders {
			if _, mounted := files[p.FileEnv]; mounted {
				providers = append(providers, p.Name)
			}
		}
		Expect(vol.CSI.VolumeAttributes).To(HaveKeyWithValue("providers", strings.Join(providers, ",")))
		expectFileVariables(spec, files)
		return vol.CSI.VolumeAttributes
	}
	// expectSharedSecret checks a release decided before w41/m9: the shared
	// Secret, listing exactly files, one per provider.
	expectSharedSecret := func(spec corev1.PodSpec, app string, files map[string]string) {
		GinkgoHelper()
		vol := tokenVolume(spec)
		Expect(vol.Secret).NotTo(BeNil())
		Expect(vol.Secret.SecretName).To(Equal(app + "-oidc"))
		Expect(vol.Secret.Optional).To(BeNil(), "required: the container waits for its token")
		items := make([]corev1.KeyToPath, 0, len(files))
		for _, file := range files {
			items = append(items, corev1.KeyToPath{Key: file, Path: file})
		}
		Expect(vol.Secret.Items).To(ConsistOf(items))
		expectFileVariables(spec, files)
	}
	// expectMounted checks the AWS token directory and its variable on spec.
	expectMounted := func(spec corev1.PodSpec, app string) {
		GinkgoHelper()
		Expect(expectMountedProviders(spec, app, map[string]string{oidcFileEnv: "aws.jwt"})).To(HaveLen(1), "AWS needs no inputs")
	}
	expectNotMounted := func(spec corev1.PodSpec) {
		GinkgoHelper()
		for _, v := range spec.Volumes {
			Expect(v.Name).NotTo(Equal(managedOIDCVolumeName))
		}
		for _, e := range appContainerOf(spec).Env {
			Expect(e.Name).NotTo(Equal(oidcFileEnv))
		}
	}

	It("uses the selected release's token path and delivery on Restart and rollback into new generations", func() {
		nn := create("oidc-legacy-restart", true, func(app *appv1alpha1.App) {
			app.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		serveEnvtestRelease(nn, func() { passN(nn) })
		app := envtestApp(nn)
		generation := releaseGeneration(app)
		// A Restart of a release decided since w41/m9 keeps the driver.
		update(nn, func(app *appv1alpha1.App) {
			next := app.Generation + 1
			app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{
				Generation: next, SourceGeneration: generation, Image: app.Status.Image, PreserveGroupValues: true,
			}
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(next, 10))
		})
		passN(nn)
		Expect(envtestApp(nn).Status.ManagedOIDC.InstanceTokens).To(BeTrue())
		expectMounted(envtestDeployment(nn).Spec.Template.Spec, nn.Name)
		serveEnvtestRelease(nn, func() { passN(nn) })

		// The selected release was decided before w7/m881 and w41/m9: the
		// shared Secret under the legacy name.
		legacy, err := r.readRuntimeConfigRecord(ctx, app, generation)
		Expect(err).NotTo(HaveOccurred())
		for i := range legacy.template.Spec.Volumes {
			v := &legacy.template.Spec.Volumes[i]
			if v.Name == managedOIDCVolumeName {
				v.VolumeSource = corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
					SecretName: appv1alpha1.ManagedOIDCSecretName(nn.Name), DefaultMode: new(corev1.SecretVolumeSourceDefaultMode),
					Items: []corev1.KeyToPath{{Key: "aws-token", Path: "aws-token"}},
				}}
			}
		}
		for i := range legacy.template.Spec.Containers {
			for j := range legacy.template.Spec.Containers[i].Env {
				e := &legacy.template.Spec.Containers[i].Env[j]
				if e.Name == oidcFileEnv {
					e.Value = "/var/lib/render/oidc/aws-token"
				}
			}
		}
		Expect(r.persistRuntimeConfigRecord(ctx, app, generation, legacy)).To(Succeed())
		image := app.Status.Image
		for _, restart := range []bool{true, false} {
			update(nn, func(app *appv1alpha1.App) {
				next := app.Generation + 1
				app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
				app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{
					Generation: next, SourceGeneration: generation, Image: image, PreserveGroupValues: restart,
				}
				metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(next, 10))
			})
			passN(nn)
			st := envtestApp(nn).Status.ManagedOIDC
			Expect(st.Generation).To(BeNumerically(">", generation))
			Expect(st.RenderFileNames).To(BeFalse())
			Expect(st.InstanceTokens).To(BeFalse(), "a restart or rollback keeps the selected release's delivery")
			expectSharedSecret(envtestDeployment(nn).Spec.Template.Spec, nn.Name, map[string]string{oidcFileEnv: "aws-token"})
			serveEnvtestRelease(nn, func() { passN(nn) })
		}
	})

	It("mounts the token in a Pro web service that sets AWS_ROLE_ARN in its own env, a linked group or a literal", func() {
		envSecret("oidc-own-env", map[string]string{oidcTrigger: oidcRoleARN})
		envSecret("evg-oidc-group-env", map[string]string{oidcTrigger: oidcRoleARN})
		for name, mutate := range map[string]func(*appv1alpha1.App){
			"oidc-own":   func(a *appv1alpha1.App) { a.Spec.EnvFromSecret = "oidc-own-env" },
			"oidc-group": func(a *appv1alpha1.App) { a.Spec.EnvFromSecrets = []string{"evg-oidc-group-env"} },
			"oidc-literal": func(a *appv1alpha1.App) {
				// The service's own token-file value gives way, as on Render.
				a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}, {Name: oidcFileEnv, Value: "/tmp/mine"}}
			},
		} {
			nn := create(name, true, mutate)
			passN(nn)
			expectMounted(envtestDeployment(nn).Spec.Template.Spec, name)
			st := envtestApp(nn).Status.ManagedOIDC
			Expect(st).NotTo(BeNil(), name)
			Expect(st.Providers).To(Equal([]string{"aws"}), name)
			Expect(st.PlanAllowed).To(BeTrue(), name)
			Expect(st.Generation).To(Equal(envtestApp(nn).Status.ReleaseGeneration), name)
		}
	})

	It("mounts one token file per provider when a release sets several triggers, and a later release drops only the one it no longer sets (w2/m478)", func() {
		envSecret("oidc-multi-env", map[string]string{
			oidcTrigger:                    oidcRoleARN,
			"ANTHROPIC_FEDERATION_RULE_ID": "fdrl_01",
			"ANTHROPIC_ORGANIZATION_ID":    "org-1",
			"OPENAI_IDENTITY_PROVIDER_ID":  "idp_1",
		})
		nn := create("oidc-multi", true, func(a *appv1alpha1.App) {
			a.Spec.EnvFromSecret = "oidc-multi-env"
			// Render: "Do not manually set" the file variables; the platform's win.
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "OPENAI_IDENTITY_TOKEN_FILE", Value: "/tmp/mine"}}
		})
		passN(nn)
		all := map[string]string{
			oidcFileEnv:                     "aws.jwt",
			"ANTHROPIC_IDENTITY_TOKEN_FILE": "anthropic.jwt",
			"OPENAI_IDENTITY_TOKEN_FILE":    "openai.jwt",
		}
		expectMountedProviders(envtestDeployment(nn).Spec.Template.Spec, nn.Name, all)
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(Equal([]string{"aws", "anthropic", "openai"}))
		serveEnvtestRelease(nn, func() { passN(nn) })

		// The next deploy no longer sets the Anthropic trigger: only its file goes.
		s := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "oidc-multi-env", Namespace: nn.Namespace}, s)).To(Succeed())
		delete(s.Data, "ANTHROPIC_FEDERATION_RULE_ID")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		passN(nn)
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(Equal([]string{"aws", "openai"}))
		delete(all, "ANTHROPIC_IDENTITY_TOKEN_FILE")
		expectMountedProviders(envtestDeployment(nn).Spec.Template.Spec, nn.Name, all)
	})

	// w2/m479, docs/ADR116-managed-oidc.md D11: GCP_WORKLOAD_IDENTITY_PROVIDER
	// mounts the token beside a credential configuration, and
	// GOOGLE_APPLICATION_CREDENTIALS names the configuration. Render's two
	// spellings record the same resource name; a project id where the number
	// belongs mounts nothing and is recorded by name for the deploy log.
	It("mounts the GCP token and credential configuration, named by GOOGLE_APPLICATION_CREDENTIALS (w2/m479)", func() {
		const provider = "projects/123456789012/locations/global/workloadIdentityPools/bex-pool/providers/bex-provider"
		envSecret("oidc-gcp-env", map[string]string{
			oidcTrigger:                      oidcRoleARN,
			"GCP_WORKLOAD_IDENTITY_PROVIDER": "https://iam.googleapis.com/" + provider,
			"GCP_SERVICE_ACCOUNT_EMAIL":      "svc@my-project.iam.gserviceaccount.com",
		})
		nn := create("oidc-gcp", true, func(a *appv1alpha1.App) {
			a.Spec.EnvFromSecret = "oidc-gcp-env"
			// Render: "Do not manually set the GOOGLE_APPLICATION_CREDENTIALS
			// environment variable"; the platform's wins.
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "GOOGLE_APPLICATION_CREDENTIALS", Value: "/tmp/key.json"}}
		})
		passN(nn)
		tmpl := envtestDeployment(nn).Spec.Template
		spec := tmpl.Spec
		// The pod's own volume records what bex-api signs and writes for it:
		// gcp.jwt, and gcp-credentials.json naming it.
		Expect(tokenVolume(spec).CSI.VolumeAttributes).To(Equal(map[string]string{
			"providers":                   "aws,gcp",
			"gcpWorkloadIdentityProvider": provider,
			"gcpServiceAccountEmail":      "svc@my-project.iam.gserviceaccount.com",
		}))
		c := appContainerOf(spec)
		var named []corev1.EnvVar
		for _, e := range c.Env {
			if e.Name == "GOOGLE_APPLICATION_CREDENTIALS" || e.Name == oidcFileEnv {
				named = append(named, e)
			}
		}
		Expect(named).To(Equal([]corev1.EnvVar{
			{Name: oidcFileEnv, Value: oidcFilePath},
			{Name: "GOOGLE_APPLICATION_CREDENTIALS", Value: "/var/lib/render/oidc/gcp-credentials.json"},
		}))
		want := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: provider, ServiceAccountEmail: "svc@my-project.iam.gserviceaccount.com"}
		st := envtestApp(nn).Status.ManagedOIDC
		Expect(st.Mounted()).To(Equal([]string{"aws", "gcp"}))
		Expect(st.GCP).To(Equal(&want))
		Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCGCPAnnotation), "the volume's attributes carry the inputs")
		serveEnvtestRelease(nn, func() { passN(nn) })

		// The next deploy names the project by its id: AWS stays, GCP goes,
		// and the release records why. The service's own value is its own.
		s := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "oidc-gcp-env", Namespace: nn.Namespace}, s)).To(Succeed())
		s.Data["GCP_WORKLOAD_IDENTITY_PROVIDER"] = []byte("projects/my-project/locations/global/workloadIdentityPools/bex-pool/providers/bex-provider")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		passN(nn)
		st = envtestApp(nn).Status.ManagedOIDC
		Expect(st.Mounted()).To(Equal([]string{"aws"}))
		Expect(st.GCP).NotTo(BeNil())
		Expect(st.GCP.Refused).To(ContainSubstring(`names project "my-project" by its ID`))
		Expect(st.GCP.WorkloadIdentityProvider).To(BeEmpty(), "nothing to mint for")
		tmpl = envtestDeployment(nn).Spec.Template
		Expect(tokenVolume(tmpl.Spec).CSI.VolumeAttributes).To(Equal(map[string]string{"providers": "aws"}))
		named = nil
		for _, e := range appContainerOf(tmpl.Spec).Env {
			if e.Name == "GOOGLE_APPLICATION_CREDENTIALS" {
				named = append(named, e)
			}
		}
		Expect(named).To(Equal([]corev1.EnvVar{{Name: "GOOGLE_APPLICATION_CREDENTIALS", Value: "/tmp/key.json"}}))
		Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCGCPAnnotation))
	})

	// w41/m6, docs/ADR116-managed-oidc.md D13: MONGODB_ATLAS_OIDC_AUDIENCE
	// mounts mongodb-atlas.jwt, named by MONGODB_ATLAS_IDENTITY_TOKEN_FILE,
	// and records the trimmed value as the audience bex-api mints for; the
	// template carries it so a cancel restores it. A redeploy with another
	// audience records the new one.
	It("mounts the MongoDB Atlas token for the audience the service chose, named by MONGODB_ATLAS_IDENTITY_TOKEN_FILE (w41/m6)", func() {
		envSecret("oidc-atlas-env", map[string]string{atlasTrigger: "  mongodb-atlas-prod  "})
		nn := create("oidc-atlas", true, func(a *appv1alpha1.App) {
			a.Spec.EnvFromSecret = "oidc-atlas-env"
			// Render: "Do not manually set" it; the platform's wins.
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: atlasFileEnv, Value: "/tmp/should-give-way"}}
		})
		passN(nn)
		tmpl := envtestDeployment(nn).Spec.Template
		Expect(expectMountedProviders(tmpl.Spec, nn.Name, map[string]string{atlasFileEnv: "mongodb-atlas.jwt"})).
			To(HaveKeyWithValue("mongodbAtlasAudience", "mongodb-atlas-prod"))
		st := envtestApp(nn).Status.ManagedOIDC
		Expect(st.Mounted()).To(Equal([]string{"mongodb-atlas"}))
		Expect(st.MongoDBAtlas).To(Equal(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}))
		Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCAtlasAnnotation))
		Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCGCPAnnotation))
		serveEnvtestRelease(nn, func() { passN(nn) })

		// The next deploy names another audience: the decision and the
		// template follow it, so bex-api re-mints for it.
		s := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "oidc-atlas-env", Namespace: nn.Namespace}, s)).To(Succeed())
		s.Data[atlasTrigger] = []byte("mongodb-atlas-staging")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		passN(nn)
		st = envtestApp(nn).Status.ManagedOIDC
		Expect(st.MongoDBAtlas).To(Equal(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-staging"}))
		Expect(tokenVolume(envtestDeployment(nn).Spec.Template.Spec).CSI.VolumeAttributes).To(HaveKeyWithValue("mongodbAtlasAudience", "mongodb-atlas-staging"))
		serveEnvtestRelease(nn, func() { passN(nn) })

		// A deploy with a third audience is canceled before it reaches the
		// Deployment: the served release's audience is what bex-api keeps
		// minting for.
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "oidc-atlas-env", Namespace: nn.Namespace}, s)).To(Succeed())
		s.Data[atlasTrigger] = []byte("mongodb-atlas-canceled")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())
		served := envtestDeployment(nn).Spec.Template.DeepCopy()
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		update(nn, func(a *appv1alpha1.App) {
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, strconv.FormatInt(a.Generation, 10))
		})
		passN(nn)
		Expect(envtestDeployment(nn).Spec.Template.Annotations).To(Equal(served.Annotations))
		Expect(tokenVolume(envtestDeployment(nn).Spec.Template.Spec).CSI.VolumeAttributes).To(Equal(tokenVolume(served.Spec).CSI.VolumeAttributes))
		st = envtestApp(nn).Status.ManagedOIDC
		Expect(st.Mounted()).To(Equal([]string{"mongodb-atlas"}))
		Expect(st.MongoDBAtlas).To(Equal(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-staging"}),
			"a cancel restores the served release's audience")
	})

	// w41/m6/t008: REST, GraphQL, MCP, the CLI, a Blueprint's envVars and
	// the dashboard all write a service's variables or a linked group's, and
	// bex-api reserves no name, so the variable reaches the decision from a
	// linked environment group as from the service's own variables.
	It("reads MONGODB_ATLAS_OIDC_AUDIENCE from a linked environment group (w41/m6)", func() {
		envSecret("evg-oidc-atlas-group-env", map[string]string{atlasTrigger: "mongodb-atlas-group"})
		nn := create("oidc-atlas-group", true, func(a *appv1alpha1.App) { a.Spec.EnvFromSecrets = []string{"evg-oidc-atlas-group-env"} })
		passN(nn)
		expectMountedProviders(envtestDeployment(nn).Spec.Template.Spec, nn.Name, map[string]string{atlasFileEnv: "mongodb-atlas.jwt"})
		Expect(envtestApp(nn).Status.ManagedOIDC.MongoDBAtlas).To(Equal(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-group"}))
	})

	// Render's troubleshooting: the trimmed value must be "nonempty and at
	// most 255 bytes" and not "any audience that Render reserves for a
	// different provider". Each mounts nothing, sets no file variable, and is
	// recorded by name for the deploy log; a blank value included, which for
	// the other providers is no trigger at all.
	It("mounts no MongoDB Atlas token for an empty, over-255-byte or reserved audience, and records why (w41/m6)", func() {
		for name, tc := range map[string]struct{ value, refused string }{
			"oidc-atlas-blank":    {"   ", "MONGODB_ATLAS_OIDC_AUDIENCE is empty"},
			"oidc-atlas-long":     {strings.Repeat("a", 256), "MONGODB_ATLAS_OIDC_AUDIENCE is 256 bytes long"},
			"oidc-atlas-reserved": {"HTTPS://API.OpenAI.com/", "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for OpenAI (api.openai.com)"},
		} {
			envSecret(name+"-env", map[string]string{atlasTrigger: tc.value})
			nn := create(name, true, func(a *appv1alpha1.App) { a.Spec.EnvFromSecret = name + "-env" })
			passN(nn)
			tmpl := envtestDeployment(nn).Spec.Template
			for _, v := range tmpl.Spec.Volumes {
				Expect(v.Name).NotTo(Equal(managedOIDCVolumeName), name)
			}
			for _, e := range appContainerOf(tmpl.Spec).Env {
				Expect(e.Name).NotTo(Equal(atlasFileEnv), name)
			}
			Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCAtlasAnnotation), name)
			st := envtestApp(nn).Status.ManagedOIDC
			Expect(st.Providers).To(BeEmpty(), name)
			Expect(st.MongoDBAtlas).NotTo(BeNil(), name)
			Expect(st.MongoDBAtlas.Audience).To(BeEmpty(), name)
			Expect(st.MongoDBAtlas.Refused).To(HavePrefix(tc.refused), name)
			Expect(st.MongoDBAtlas.Refused).To(HaveSuffix(", so no MongoDB Atlas identity token is mounted"), name)
		}
	})

	It("mounts no MongoDB Atlas token below Pro, and names the variable among the refused (w41/m6)", func() {
		nn := create("oidc-atlas-hobby", false, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}, {Name: atlasTrigger, Value: "mongodb-atlas-prod"}}
		})
		passN(nn)
		expectNotMounted(envtestDeployment(nn).Spec.Template.Spec)
		st := envtestApp(nn).Status.ManagedOIDC
		Expect(st.Refused()).To(Equal([]string{"aws", "mongodb-atlas"}))
		Expect(st.Mounted()).To(BeEmpty())
	})

	It("keeps AWS_ROLE_ARN but mounts nothing below Pro, and records the refusal for the deploy log", func() {
		nn := create("oidc-hobby", false, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		spec := envtestDeployment(nn).Spec.Template.Spec
		expectNotMounted(spec)
		Expect(appContainerOf(spec).Env).To(ContainElement(corev1.EnvVar{Name: oidcTrigger, Value: oidcRoleARN}))
		st := envtestApp(nn).Status.ManagedOIDC
		Expect(st).NotTo(BeNil())
		Expect(st.Refused()).To(Equal([]string{"aws"}))
		Expect(st.Mounted()).To(BeEmpty())
	})

	It("leaves a service without the variable with the pod template it had without Managed OIDC", func() {
		// A blank value is no trigger either.
		withLabel := create("oidc-none-pro", true, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "GREETING", Value: "hi"}, {Name: oidcTrigger, Value: " "}}
		})
		without := create("oidc-none", false, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "GREETING", Value: "hi"}, {Name: oidcTrigger, Value: " "}}
		})
		passN(withLabel)
		passN(without)
		st := envtestApp(withLabel).Status.ManagedOIDC
		Expect(st).NotTo(BeNil(), "every release records its decision")
		Expect(st.Providers).To(BeEmpty())
		a, b := envtestDeployment(withLabel).Spec.Template.Spec, envtestDeployment(without).Spec.Template.Spec
		expectNotMounted(a)
		// Only the App's own name differs between the two templates.
		rename := func(spec corev1.PodSpec, from, to string) corev1.PodSpec {
			out := spec.DeepCopy()
			for i, e := range out.Containers[0].Env {
				out.Containers[0].Env[i].Value = strings.ReplaceAll(e.Value, from, to)
			}
			for _, spread := range out.TopologySpreadConstraints {
				spread.LabelSelector.MatchLabels[labelApp] = strings.ReplaceAll(spread.LabelSelector.MatchLabels[labelApp], from, to)
			}
			return *out
		}
		Expect(equality.Semantic.DeepEqual(rename(a, "oidc-none-pro", "oidc-none"), b)).To(BeTrue(),
			"the labeled App's pod spec differs from the unlabeled one:\n%+v\n%+v", a, b)
	})

	It("keeps a release's plan decision until the next deploy", func() {
		nn := create("oidc-frozen", true, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		serveEnvtestRelease(nn, func() { passN(nn) })
		first := envtestApp(nn).Status.ReleaseGeneration
		// A downgrade reaches the label; the running release keeps its mount.
		update(nn, func(a *appv1alpha1.App) { delete(a.Labels, appv1alpha1.LabelManagedOIDC) })
		passN(nn)
		expectMounted(envtestDeployment(nn).Spec.Template.Spec, nn.Name)
		Expect(envtestApp(nn).Status.ManagedOIDC.PlanAllowed).To(BeTrue())
		// The next deploy decides afresh, and drops the mount.
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		passN(nn)
		app := envtestApp(nn)
		Expect(app.Status.ReleaseGeneration).To(BeNumerically(">", first))
		Expect(app.Status.ManagedOIDC.Refused()).To(Equal([]string{"aws"}))
		expectNotMounted(envtestDeployment(nn).Spec.Template.Spec)
	})

	It("leaves a release that served before Managed OIDC alone until the next deploy", func() {
		nn := create("oidc-upgrade", false, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		serveEnvtestRelease(nn, func() { passN(nn) })
		// An operator without Managed OIDC rolled this release out: no
		// decision is recorded. The workspace is (or becomes) Pro.
		app := envtestApp(nn)
		app.Status.ManagedOIDC = nil
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		update(nn, func(a *appv1alpha1.App) {
			a.Labels = map[string]string{appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled}
		})
		before := envtestDeployment(nn).Spec.Template.DeepCopy()
		passN(nn)
		Expect(equality.Semantic.DeepEqual(*before, envtestDeployment(nn).Spec.Template)).To(BeTrue(), "the serving release must not roll")
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(BeEmpty())
		// Its next deploy mounts the token.
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		passN(nn)
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(Equal([]string{"aws"}))
		expectMounted(envtestDeployment(nn).Spec.Template.Spec, nn.Name)
	})

	It("mounts the token in every cron run", func() {
		nn := create("oidc-cron", true, func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.Schedule, a.Spec.Command = appv1alpha1.TypeCronJob, "* * * * *", "aws sts get-caller-identity"
			a.Spec.Port = 0
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}, {Name: atlasTrigger, Value: "mongodb-atlas-prod"}}
		})
		passN(nn)
		cron := &batchv1.CronJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, cron)).To(Succeed())
		Expect(expectMountedProviders(cron.Spec.JobTemplate.Spec.Template.Spec, nn.Name, map[string]string{oidcFileEnv: "aws.jwt", atlasFileEnv: "mongodb-atlas.jwt"})).
			To(HaveKeyWithValue("mongodbAtlasAudience", "mongodb-atlas-prod"))
		Expect(cron.Spec.JobTemplate.Spec.Template.Labels).To(HaveKeyWithValue(labelAppID, nn.Name), "bex-api answers a run whose labels name its App")
		// The template compares equal to itself on the next pass: nothing churns.
		before := cron.Spec.JobTemplate.Spec.Template.DeepCopy()
		passN(nn)
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, cron)).To(Succeed())
		Expect(equality.Semantic.DeepEqual(*before, cron.Spec.JobTemplate.Spec.Template)).To(BeTrue())
	})

	// w41/m9, the D9 amendment: a release decided before the driver keeps
	// the shared Secret until its next deploy, a cancel back to it restores
	// the Secret and records that delivery (so bex-api keeps minting it), and
	// the next deploy that goes through reads tokens of its own.
	It("keeps the shared Secret for a release decided before per-instance tokens until its next deploy (w41/m9)", func() {
		nn := create("oidc-transition", true, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		app := envtestApp(nn)
		generation := releaseGeneration(app)
		app.Status.ManagedOIDC.InstanceTokens = false
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		passN(nn)
		shared := map[string]string{oidcFileEnv: "aws.jwt"}
		expectSharedSecret(envtestDeployment(nn).Spec.Template.Spec, nn.Name, shared)
		serveEnvtestRelease(nn, func() { passN(nn) })
		// Its recorded template is the shared Secret's, as a release decided
		// before the driver recorded it.
		record, err := r.readRuntimeConfigRecord(ctx, envtestApp(nn), generation)
		Expect(err).NotTo(HaveOccurred())
		Expect(templateManagedOIDC(record.template).InstanceTokens).To(BeFalse())
		before := envtestDeployment(nn).Spec.Template.DeepCopy()
		passN(nn)
		Expect(equality.Semantic.DeepEqual(*before, envtestDeployment(nn).Spec.Template)).To(BeTrue(), "a decision never rolls a running release")

		// A deploy canceled before it reaches the Deployment: the served
		// template, Secret and all, and its delivery come back.
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			stampRelease(a)
		})
		update(nn, func(a *appv1alpha1.App) {
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, strconv.FormatInt(a.Generation, 10))
		})
		passN(nn)
		expectSharedSecret(envtestDeployment(nn).Spec.Template.Spec, nn.Name, shared)
		st := envtestApp(nn).Status.ManagedOIDC
		Expect(st.InstanceTokens).To(BeFalse(), "bex-api keeps writing the Secret the restored pods read")
		Expect(st.Mounted()).To(Equal([]string{"aws"}))

		// The next deploy reads tokens of its own.
		update(nn, func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(a.Generation+1, 10))
		})
		passN(nn)
		Expect(envtestApp(nn).Status.ManagedOIDC.InstanceTokens).To(BeTrue())
		expectMounted(envtestDeployment(nn).Spec.Template.Spec, nn.Name)
	})

	// Until the node driver runs on every tenant node, the operator decides
	// as before: a new release reads the shared Secret (w41/m9 rollout).
	It("keeps the shared Secret for a new release while the driver is not on (w41/m9)", func() {
		r.ManagedOIDCInstanceTokens = false
		nn := create("oidc-driver-off", true, func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		Expect(envtestApp(nn).Status.ManagedOIDC.InstanceTokens).To(BeFalse())
		expectSharedSecret(envtestDeployment(nn).Spec.Template.Spec, nn.Name, map[string]string{oidcFileEnv: "aws.jwt"})
	})

	It("mounts the token in the pre-deploy step", func() {
		nn := create("oidc-predeploy", true, func(a *appv1alpha1.App) {
			a.Spec.PreDeployCommand = "migrate"
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}, {Name: atlasTrigger, Value: "mongodb-atlas-prod"}}
		})
		pass(nn) // the finalizer
		update(nn, stampRelease)
		release := envtestApp(nn).Generation
		pass(nn)
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{
			Name: predeploy.JobName(nn.Name, appv1alpha1.BuildRevision(release)), Namespace: nn.Namespace,
		}, job)).To(Succeed(), "the release's pre-deploy step started")
		expectMountedProviders(job.Spec.Template.Spec, nn.Name, map[string]string{oidcFileEnv: "aws.jwt", atlasFileEnv: "mongodb-atlas.jwt"})
		Expect(job.Spec.Template.Labels).To(HaveKeyWithValue(execution.LabelAppUID, string(envtestApp(nn).UID)), "bex-api answers a step whose labels name its App")
		// The decision is on the App before the step's pod can start, so
		// bex-api's minter is woken while the pod waits for its token.
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(Equal([]string{"aws", "mongodb-atlas"}))
	})
})
