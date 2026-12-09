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

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	oidcTrigger  = "AWS_ROLE_ARN"
	oidcFileEnv  = "AWS_WEB_IDENTITY_TOKEN_FILE"
	oidcFilePath = "/var/lib/render/oidc/aws.jwt"
	oidcRoleARN  = "arn:aws:iam::123456789012:role/bex-qa"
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
// mounts are recognized from the platform’s Secret projection, so a cancel
// that restores a release keeps its tokens minted.
func TestTemplateManagedOIDCReadsWhatTheProjectionWrote(t *testing.T) {
	aws, _ := appv1alpha1.ManagedOIDCProviderNamed("aws")
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	var tmpl corev1.PodTemplateSpec
	tmpl.Spec.Containers = []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: portEnvName, Value: "10000"}}}}
	withManagedOIDCPod(&tmpl, app, oidcMounts{providers: []appv1alpha1.ManagedOIDCProvider{aws}})
	if got, renderFileNames := templateManagedOIDC(tmpl); len(got) != 1 || got[0] != "aws" || !renderFileNames {
		t.Fatalf("providers read back = %v, want [aws]", got)
	}
	if _, ok := tmpl.Annotations[managedOIDCGCPAnnotation]; ok {
		t.Fatalf("a template without GCP carries the GCP inputs annotation: %v", tmpl.Annotations)
	}
	user := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Env: []corev1.EnvVar{{Name: oidcFileEnv, Value: "/tmp/mine"}}}}}}
	if got, renderFileNames := templateManagedOIDC(user); len(got) != 0 || renderFileNames {
		t.Fatalf("a service's own %s is no mount: %v", oidcFileEnv, got)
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
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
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
	// expectMountedProviders checks the token directory on spec lists
	// exactly files, one per provider, and the app container names each with
	// its provider's variable.
	expectMountedProviders := func(spec corev1.PodSpec, app string, files map[string]string) {
		GinkgoHelper()
		var vol *corev1.Volume
		for i := range spec.Volumes {
			if spec.Volumes[i].Name == managedOIDCVolumeName {
				vol = &spec.Volumes[i]
			}
		}
		Expect(vol).NotTo(BeNil(), "the token volume")
		Expect(vol.Secret).NotTo(BeNil())
		Expect(vol.Secret.SecretName).To(Equal(app + "-oidc"))
		Expect(vol.Secret.Optional).To(BeNil(), "required: the container waits for its token")
		items := make([]corev1.KeyToPath, 0, len(files))
		for _, file := range files {
			items = append(items, corev1.KeyToPath{Key: file, Path: file})
		}
		Expect(vol.Secret.Items).To(ConsistOf(items))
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
	// expectMounted checks the AWS token directory and its variable on spec.
	expectMounted := func(spec corev1.PodSpec, app string) {
		GinkgoHelper()
		expectMountedProviders(spec, app, map[string]string{oidcFileEnv: "aws.jwt"})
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

	It("uses the selected legacy token path on Restart and rollback into new generations", func() {
		nn := create("oidc-legacy-restart", true, func(app *appv1alpha1.App) {
			app.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		serveEnvtestRelease(nn, func() { passN(nn) })
		app := envtestApp(nn)
		generation := releaseGeneration(app)
		legacy, err := r.readRuntimeConfigRecord(ctx, app, generation)
		Expect(err).NotTo(HaveOccurred())
		for i := range legacy.template.Spec.Volumes {
			v := &legacy.template.Spec.Volumes[i]
			if v.Name == managedOIDCVolumeName {
				v.Secret.Items = []corev1.KeyToPath{{Key: "aws-token", Path: "aws-token"}}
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
			expectMountedProviders(envtestDeployment(nn).Spec.Template.Spec, nn.Name, map[string]string{oidcFileEnv: "aws-token"})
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
		var vol *corev1.Volume
		for i := range spec.Volumes {
			if spec.Volumes[i].Name == managedOIDCVolumeName {
				vol = &spec.Volumes[i]
			}
		}
		Expect(vol).NotTo(BeNil(), "the token volume")
		Expect(vol.Secret.Items).To(Equal([]corev1.KeyToPath{
			{Key: "aws.jwt", Path: "aws.jwt"},
			{Key: "gcp.jwt", Path: "gcp.jwt"},
			{Key: "gcp-credentials-jwt.json", Path: "gcp-credentials.json"},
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
		Expect(tmpl.Annotations).To(HaveKeyWithValue(managedOIDCGCPAnnotation,
			`{"workloadIdentityProvider":"`+provider+`","serviceAccountEmail":"svc@my-project.iam.gserviceaccount.com"}`))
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
		for _, v := range tmpl.Spec.Volumes {
			if v.Name == managedOIDCVolumeName {
				Expect(v.Secret.Items).To(Equal([]corev1.KeyToPath{{Key: "aws.jwt", Path: "aws.jwt"}}))
			}
		}
		named = nil
		for _, e := range appContainerOf(tmpl.Spec).Env {
			if e.Name == "GOOGLE_APPLICATION_CREDENTIALS" {
				named = append(named, e)
			}
		}
		Expect(named).To(Equal([]corev1.EnvVar{{Name: "GOOGLE_APPLICATION_CREDENTIALS", Value: "/tmp/key.json"}}))
		Expect(tmpl.Annotations).NotTo(HaveKey(managedOIDCGCPAnnotation))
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
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		passN(nn)
		cron := &batchv1.CronJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, cron)).To(Succeed())
		expectMounted(cron.Spec.JobTemplate.Spec.Template.Spec, nn.Name)
		// The template compares equal to itself on the next pass: nothing churns.
		before := cron.Spec.JobTemplate.Spec.Template.DeepCopy()
		passN(nn)
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: nn.Namespace}, cron)).To(Succeed())
		Expect(equality.Semantic.DeepEqual(*before, cron.Spec.JobTemplate.Spec.Template)).To(BeTrue())
	})

	It("mounts the token in the pre-deploy step", func() {
		nn := create("oidc-predeploy", true, func(a *appv1alpha1.App) {
			a.Spec.PreDeployCommand = "migrate"
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: oidcTrigger, Value: oidcRoleARN}}
		})
		pass(nn) // the finalizer
		update(nn, stampRelease)
		release := envtestApp(nn).Generation
		pass(nn)
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{
			Name: predeploy.JobName(nn.Name, appv1alpha1.BuildRevision(release)), Namespace: nn.Namespace,
		}, job)).To(Succeed(), "the release's pre-deploy step started")
		expectMounted(job.Spec.Template.Spec, nn.Name)
		// The decision is on the App before the step's pod can start, so
		// bex-api's minter is woken while the pod waits for its token.
		Expect(envtestApp(nn).Status.ManagedOIDC.Mounted()).To(Equal([]string{"aws"}))
	})
})
