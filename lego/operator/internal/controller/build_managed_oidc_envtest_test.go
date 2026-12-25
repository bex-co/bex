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
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m480, docs/ADR116-managed-oidc.md D12: a native build in a Pro
// workspace whose environment sets a trigger records its own decision, and
// its Job reads the tokens bex-api minted for that build, copied next to it;
// eligible Dockerfile builds get their documented secret IDs.
var _ = Describe("Managed OIDC at build time (w2/m480)", func() {
	ctx := context.Background()
	const (
		ns      = "default"
		buildNS = "oidc-builds"
		gcpWIP  = "projects/123456789012/locations/global/workloadIdentityPools/bex-pool/providers/bex-provider"
	)
	var r *AppReconciler
	BeforeEach(func() {
		_ = k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: buildNS}})
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: buildNS}
	})
	passN := func(nn types.NamespacedName) {
		GinkgoHelper()
		for range 3 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	createWithEnv := func(name, builder string, pro bool, vars map[string]string) (types.NamespacedName, *appv1alpha1.App) {
		GinkgoHelper()
		env := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name + "-env", Namespace: ns}, StringData: vars}
		Expect(k8sClient.Create(ctx, env)).To(Succeed())
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: appv1alpha1.AppSpec{
				Repo: "https://github.com/bex-co/hello", Branch: "main", Port: 3000,
				Builder: builder, EnvFromSecret: env.Name,
			},
		}
		if builder == build.BuilderNative {
			app.Spec.Runtime, app.Spec.BuildCommand, app.Spec.StartCommand = "node", "npm ci", "node server.js"
		}
		if pro {
			app.Labels = map[string]string{appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled}
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		nn := types.NamespacedName{Name: name, Namespace: ns}
		DeferCleanup(func() {
			if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, a) == nil {
				Expect(k8sClient.Delete(ctx, a)).To(Succeed())
				r.Registry = ""
				passN(nn)
			}
			_ = k8sClient.Delete(ctx, env)
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, "gen-1"), Namespace: buildNS}})
		})
		return nn, app
	}
	create := func(name, builder string, pro bool) (types.NamespacedName, *appv1alpha1.App) {
		GinkgoHelper()
		return createWithEnv(name, builder, pro, map[string]string{
			"AWS_ROLE_ARN":                   "arn:aws:iam::123456789012:role/build",
			"GCP_WORKLOAD_IDENTITY_PROVIDER": gcpWIP,
		})
	}
	jobOf := func(name string) corev1.PodSpec {
		GinkgoHelper()
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: buildNS, Name: build.JobName(name, "gen-1")}, job)).To(Succeed())
		return job.Spec.Template.Spec
	}
	tokenVolume := func(spec corev1.PodSpec) *corev1.Volume {
		for i := range spec.Volumes {
			if spec.Volumes[i].Name == "managed-oidc" {
				return &spec.Volumes[i]
			}
		}
		return nil
	}
	copyOf := func(name string) (*corev1.Secret, error) {
		s := &corev1.Secret{}
		return s, k8sClient.Get(ctx, client.ObjectKey{Namespace: buildNS, Name: buildManagedOIDCSecretName(name)}, s)
	}

	It("records a native build's decision and hands its Job only the tokens minted for that build", func() {
		const name = "oidc-native-build"
		nn, _ := create(name, build.BuilderNative, true)
		passN(nn)
		app := envtestApp(nn)
		gen := app.Status.ReleaseGeneration
		Expect(gen).To(BeNumerically(">", 0))
		st := app.Status.BuildManagedOIDC
		Expect(st).NotTo(BeNil())
		Expect(st.Generation).To(Equal(gen))
		Expect(st.Mounted()).To(Equal([]string{"aws", "gcp"}))
		Expect(st.GCP).NotTo(BeNil())
		Expect(st.GCP.WorkloadIdentityProvider).To(Equal(gcpWIP))

		// A copy an earlier build of this App lifetime left behind.
		stale := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: buildManagedOIDCSecretName(name), Namespace: buildNS,
			Labels:      artifactLabels(app, "managed-oidc-secret"),
			Annotations: map[string]string{appv1alpha1.AnnotationManagedOIDCGeneration: strconv.FormatInt(gen-1, 10)}},
			Data: map[string][]byte{"aws.jwt": []byte("an earlier build's token")}}
		Expect(k8sClient.Create(ctx, stale)).To(Succeed())

		// The Job waits on the copy, listing every file; only the preparer
		// reads it.
		spec := jobOf(name)
		vol := tokenVolume(spec)
		Expect(vol).NotTo(BeNil())
		Expect(vol.Secret.SecretName).To(Equal(buildManagedOIDCSecretName(name)))
		Expect(vol.Secret.Items).To(Equal([]corev1.KeyToPath{
			{Key: "aws.jwt", Path: "aws.jwt"}, {Key: "gcp.jwt", Path: "gcp.jwt"},
			{Key: "gcp-credentials.json", Path: "gcp-credentials.json"}}))
		prep := findContainer(spec.InitContainers, "prepare-native-build")
		Expect(prep).NotTo(BeNil())
		Expect(prep.VolumeMounts).To(ContainElement(corev1.VolumeMount{Name: "managed-oidc", MountPath: "/managed-oidc", ReadOnly: true}))

		// Not minted yet: the earlier build's copy goes, and nothing replaces it.
		passN(nn)
		_, err := copyOf(name)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "an earlier build's copy must not stand in: %v", err)

		// bex-api mints for another build: still nothing.
		src := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ManagedOIDCBuildSecretName(name), Namespace: ns,
			Labels:          map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount},
			Annotations:     map[string]string{appv1alpha1.AnnotationManagedOIDCGeneration: strconv.FormatInt(gen+1, 10)},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "app.bex.co/v1alpha1", Kind: "App", Name: name, UID: app.UID}}},
			Data: map[string][]byte{"aws.jwt": []byte("aws-jwt"), "gcp.jwt": []byte("gcp-jwt"), "gcp-credentials.json": []byte("{}"), "extra": []byte("x")}}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		passN(nn)
		_, err = copyOf(name)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "tokens minted for another build: %v", err)

		// Minted for this build: copied, with exactly the build's files.
		src.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration] = strconv.FormatInt(gen, 10)
		Expect(k8sClient.Update(ctx, src)).To(Succeed())
		passN(nn)
		copied, err := copyOf(name)
		Expect(err).NotTo(HaveOccurred())
		Expect(copied.Data).To(Equal(map[string][]byte{"aws.jwt": []byte("aws-jwt"), "gcp.jwt": []byte("gcp-jwt"), "gcp-credentials.json": []byte("{}")}))
		Expect(copied.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration]).To(Equal(strconv.FormatInt(gen, 10)))
		Expect(copied.Labels[appv1alpha1.LabelProtectedFromTenantMount]).To(Equal(appv1alpha1.ProtectedFromTenantMount))
		Expect(copied.Labels["app.bex.co/app-uid"]).To(Equal(string(app.UID)))

		// A refresh reaches the copy on the next pass.
		src.Data["aws.jwt"] = []byte("aws-jwt-refreshed")
		Expect(k8sClient.Update(ctx, src)).To(Succeed())
		passN(nn)
		copied, err = copyOf(name)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(copied.Data["aws.jwt"])).To(Equal("aws-jwt-refreshed"))

		raw, err := json.Marshal(jobOf(name))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(raw)).NotTo(ContainSubstring("aws-jwt"), "a token must never enter the Job spec")
	})

	// w41/021, docs/ADR116-managed-oidc.md D12: a build Job's attempt that
	// read its tokens and failed is counted in the decision, the copy it read
	// goes on that pass, and the Job's next attempt gets only tokens bex-api
	// signed after it, whose jti no earlier attempt read. An attempt still
	// running, or one that failed before it read them, changes nothing, so a
	// build that never retries keeps the tokens it was first handed.
	It("hands a retried build attempt tokens no earlier attempt read (w41/021)", func() {
		const name = "oidc-retried-build"
		nn, _ := createWithEnv(name, build.BuilderNative, true, map[string]string{"AWS_ROLE_ARN": "arn:aws:iam::123456789012:role/build"})
		passN(nn)
		app := envtestApp(nn)
		gen := app.Status.BuildManagedOIDC.Generation
		Expect(app.Status.BuildManagedOIDC.Mounted()).To(Equal([]string{"aws"}))

		// mint writes the build's token as bex-api's minter does: one jti
		// per signing, stamped with the build and its spent attempts.
		src := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ManagedOIDCBuildSecretName(name), Namespace: ns,
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "app.bex.co/v1alpha1", Kind: "App", Name: name, UID: app.UID}}}}
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: src.ObjectMeta}) })
		mint := func(jti string, spent int32) {
			GinkgoHelper()
			claims, err := json.Marshal(map[string]string{"jti": jti})
			Expect(err).NotTo(HaveOccurred())
			src.Annotations = map[string]string{appv1alpha1.AnnotationManagedOIDCGeneration: strconv.FormatInt(gen, 10)}
			if stamp := appv1alpha1.ManagedOIDCSpentAttemptsStamp(spent); stamp != "" {
				src.Annotations[appv1alpha1.AnnotationManagedOIDCSpentAttempts] = stamp
			}
			src.Data = map[string][]byte{"aws.jwt": []byte("eyJhbGciOiJFUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln")}
			if src.ResourceVersion == "" {
				Expect(k8sClient.Create(ctx, src)).To(Succeed())
			} else {
				Expect(k8sClient.Update(ctx, src)).To(Succeed())
			}
		}
		// copiedJTI is the jti of the token the build's next attempt mounts.
		copiedJTI := func() string {
			GinkgoHelper()
			copied, err := copyOf(name)
			Expect(err).NotTo(HaveOccurred())
			parts := strings.Split(string(copied.Data["aws.jwt"]), ".")
			Expect(parts).To(HaveLen(3))
			payload, err := base64.RawURLEncoding.DecodeString(parts[1])
			Expect(err).NotTo(HaveOccurred())
			var claims struct {
				JTI string `json:"jti"`
			}
			Expect(json.Unmarshal(payload, &claims)).To(Succeed())
			return claims.JTI
		}
		spent := func() int32 {
			GinkgoHelper()
			return envtestApp(nn).Status.BuildManagedOIDC.SpentAttempts
		}
		// attempt runs one of the Job's Pods, as the Job controller and the
		// kubelet would: its template, placed, with the preparer that
		// snapshots the tokens in the given state.
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: buildNS, Name: build.JobName(name, "gen-1")}, job)).To(Succeed())
		attempt := func(podName string, phase corev1.PodPhase, preparer *corev1.ContainerState) {
			GinkgoHelper()
			pod := &corev1.Pod{}
			if k8sClient.Get(ctx, client.ObjectKey{Namespace: buildNS, Name: podName}, pod) != nil {
				pod = &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: buildNS, Labels: map[string]string{"job-name": job.Name}},
					Spec: *job.Spec.Template.Spec.DeepCopy()}
				pod.Spec.NodeName = "node-a"
				Expect(k8sClient.Create(ctx, pod)).To(Succeed())
				DeferCleanup(func() {
					_ = k8sClient.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: buildNS}})
				})
			}
			pod.Status = corev1.PodStatus{Phase: phase}
			if preparer != nil {
				pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "prepare-native-build", State: *preparer}}
			}
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		}
		snapshotted := &corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed"}}

		mint("first-attempt", 0)
		passN(nn)
		Expect(copiedJTI()).To(Equal("first-attempt"))

		By("an attempt that fails before it reads its tokens spends nothing")
		attempt("attempt-1", corev1.PodFailed, nil)
		passN(nn)
		Expect(spent()).To(BeZero())
		Expect(copiedJTI()).To(Equal("first-attempt"), "no attempt read them: the next may")

		By("the next attempt reads them: nothing changes while it runs")
		attempt("attempt-2", corev1.PodRunning, snapshotted)
		passN(nn)
		Expect(spent()).To(BeZero(), "a build that never retries keeps its first tokens")
		Expect(copiedJTI()).To(Equal("first-attempt"))

		By("it fails: counted, and the copy it read goes on that pass")
		attempt("attempt-2", corev1.PodFailed, snapshotted)
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(spent()).To(Equal(int32(1)))
		_, err = copyOf(name)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the copy an attempt read must not reach the next: %v", err)
		passN(nn)
		_, err = copyOf(name)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "tokens signed before the spent attempt must not stand in: %v", err)

		By("bex-api signs after it: the retry's copy carries a jti the first attempt's did not")
		mint("retry", 1)
		passN(nn)
		Expect(copiedJTI()).To(Equal("retry"))
		copied, err := copyOf(name)
		Expect(err).NotTo(HaveOccurred())
		Expect(copied.Annotations[appv1alpha1.AnnotationManagedOIDCSpentAttempts]).To(Equal("1"))
		attempt("attempt-3", corev1.PodRunning, snapshotted)
		passN(nn)
		Expect(spent()).To(Equal(int32(1)))
		Expect(copiedJTI()).To(Equal("retry"))
	})

	// w41/m6, docs/ADR116-managed-oidc.md D13: a build's decision records the
	// MongoDB Atlas audience from the environment the build sees, so bex-api
	// mints the build's token for it, and the Dockerfile build waits for
	// mongodb-atlas.jwt, the BuildKit secret ID render.com/docs/docker-secrets
	// lists. A refused audience leaves the build without it.
	It("records the build's MongoDB Atlas audience and waits for mongodb-atlas.jwt (w41/m6)", func() {
		nn, _ := createWithEnv("oidc-atlas-build", build.BuilderDockerfile, true, map[string]string{
			"MONGODB_ATLAS_OIDC_AUDIENCE": " mongodb-atlas-prod ",
		})
		passN(nn)
		st := envtestApp(nn).Status.BuildManagedOIDC
		Expect(st.Mounted()).To(Equal([]string{"mongodb-atlas"}))
		Expect(st.MongoDBAtlas).To(Equal(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}))
		vol := tokenVolume(jobOf(nn.Name))
		Expect(vol).NotTo(BeNil())
		Expect(vol.Secret.Items).To(Equal([]corev1.KeyToPath{{Key: "mongodb-atlas.jwt", Path: "mongodb-atlas.jwt"}}))
		spec := jobOf(nn.Name)
		raw, err := json.Marshal(append(spec.InitContainers, spec.Containers...))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(raw)).To(ContainSubstring(`"--secret","id=mongodb-atlas.jwt,src=`), "BuildKit gets Render's secret ID")

		refused, _ := createWithEnv("oidc-atlas-build-refused", build.BuilderDockerfile, true, map[string]string{
			"MONGODB_ATLAS_OIDC_AUDIENCE": "sts.amazonaws.com",
		})
		passN(refused)
		st = envtestApp(refused).Status.BuildManagedOIDC
		Expect(st.Mounted()).To(BeEmpty())
		Expect(st.MongoDBAtlas.Refused).To(ContainSubstring("reserved for AWS"))
		Expect(tokenVolume(jobOf(refused.Name))).To(BeNil())
	})

	It("projects the eligible Dockerfile build but skips Hobby and Build Sources", func() {
		nn, _ := create("oidc-docker-build", build.BuilderDockerfile, true)
		passN(nn)
		Expect(envtestApp(nn).Status.BuildManagedOIDC.Mounted()).To(Equal([]string{"aws", "gcp"}))
		vol := tokenVolume(jobOf(nn.Name))
		Expect(vol).NotTo(BeNil())
		Expect(vol.Secret.Items).To(Equal([]corev1.KeyToPath{
			{Key: "aws.jwt", Path: "aws.jwt"}, {Key: "gcp.jwt", Path: "gcp.jwt"},
			{Key: "gcp-credentials.json", Path: "gcp-credentials.json"},
		}))
		raw, err := json.Marshal(jobOf(nn.Name))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(raw)).NotTo(ContainSubstring("/var/lib/render/oidc"))
		Expect(string(raw)).To(ContainSubstring("id=aws.jwt,src=/bex/build-inputs/oidc/aws.jwt"))

		hobby, _ := create("oidc-hobby-build", build.BuilderNative, false)
		passN(hobby)
		st := envtestApp(hobby).Status.BuildManagedOIDC
		Expect(st).NotTo(BeNil())
		Expect(st.Refused()).To(Equal([]string{"aws", "gcp"}))
		Expect(st.Mounted()).To(BeEmpty())
		Expect(tokenVolume(jobOf(hobby.Name))).To(BeNil())

		// A Build Source carrier has a bds- id and no single srv- service
		// subject; even if labeled, its native build must not wait on OIDC.
		bsName := "oidc-bds-build"
		bsEnv := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: bsName + "-env", Namespace: ns}, StringData: map[string]string{
			"AWS_ROLE_ARN": "arn:aws:iam::123456789012:role/build",
		}}
		Expect(k8sClient.Create(ctx, bsEnv)).To(Succeed())
		bsApp := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      bsName,
				Namespace: ns,
				Labels:    map[string]string{appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled},
			},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/bex-co/hello", Branch: "main",
				Port: 3000, Builder: build.BuilderNative, Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
				EnvFromSecret: bsEnv.Name,
			},
		}
		Expect(k8sClient.Create(ctx, bsApp)).To(Succeed())
		bsNN := types.NamespacedName{Name: bsName, Namespace: ns}
		DeferCleanup(func() {
			if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, bsNN, a) == nil {
				Expect(k8sClient.Delete(ctx, a)).To(Succeed())
				r.Registry = ""
				passN(bsNN)
			}
			_ = k8sClient.Delete(ctx, bsEnv)
			_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(bsName, "gen-1"), Namespace: buildNS}})
		})
		passN(bsNN)
		Expect(envtestApp(bsNN).Status.BuildManagedOIDC).To(BeNil(), "a Build Source carrier decides no build OIDC")
		Expect(tokenVolume(jobOf(bsName))).To(BeNil())
	})
})

// w9/136: a native build that ends without a terminal observation of its own
// ends its Managed OIDC tokens where it ends, on that pass, as w9/124 ends its
// build reach: a user's cancel, and the build of a release a cancel settled
// below (superseded by the canceled deploy, then ended with it). The decision
// leaves status, so bex-api stops minting, and both the build-namespace copy
// and the App's <app>-oidc-build go, with no later build to wait for. A
// timeout already ended them at its terminal observation. A second App
// building in the same namespace keeps its own throughout, and the release a
// cancel leaves running keeps its tokens until it ends.
var _ = Describe("Managed OIDC tokens end with a canceled or settled native build (w9/136)", func() {
	ctx := context.Background()
	const (
		ns      = "default"
		buildNS = "w9136-builds"
		name    = "srv-w9136-site"
		peer    = "srv-w9136-peer"
	)
	nn := types.NamespacedName{Name: name, Namespace: ns}
	peerNN := types.NamespacedName{Name: peer, Namespace: ns}
	var r *AppReconciler

	reconcileN := func(key types.NamespacedName, n int) {
		GinkgoHelper()
		for range n {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	update := func(mutate func(*appv1alpha1.App)) {
		GinkgoHelper()
		a := envtestApp(nn)
		mutate(a)
		Expect(k8sClient.Update(ctx, a)).To(Succeed())
	}
	jobKey := func(app, rev string) client.ObjectKey {
		return client.ObjectKey{Namespace: buildNS, Name: build.JobName(app, rev)}
	}
	jobExists := func(app, rev string) bool {
		return k8sClient.Get(ctx, jobKey(app, rev), &batchv1.Job{}) == nil
	}
	secretKeys := func(app string) []client.ObjectKey {
		return []client.ObjectKey{
			{Namespace: buildNS, Name: buildManagedOIDCSecretName(app)},
			{Namespace: ns, Name: appv1alpha1.ManagedOIDCBuildSecretName(app)},
		}
	}
	expectTokens := func(app string, held bool) {
		GinkgoHelper()
		st := envtestApp(types.NamespacedName{Name: app, Namespace: ns}).Status.BuildManagedOIDC
		if held {
			Expect(st.Mounted()).To(Equal([]string{"aws"}), "%s must keep its build's decision", app)
		} else {
			Expect(st).To(BeNil(), "%s's decision must leave status at once, so bex-api stops minting", app)
		}
		for _, key := range secretKeys(app) {
			err := k8sClient.Get(ctx, key, &corev1.Secret{})
			if held {
				Expect(err).NotTo(HaveOccurred(), "%s must keep %s", app, key)
			} else {
				Expect(apierrors.IsNotFound(err)).To(BeTrue(), "%s must lose %s at once: %v", app, key, err)
			}
		}
	}
	// start creates a native Pro build that sets AWS_ROLE_ARN, runs it to its
	// Job, mints its tokens as bex-api would, and lets the operator copy them.
	start := func(app string) {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: app + "-env", Namespace: ns},
			StringData: map[string]string{"AWS_ROLE_ARN": "arn:aws:iam::123456789012:role/build"}})).To(Succeed())
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: app, Namespace: ns,
				Labels:      map[string]string{appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled},
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Repo: "https://github.com/acme/" + app, Branch: "main", Port: 3000,
				Builder: build.BuilderNative, Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
				EnvFromSecret: app + "-env"},
		})).To(Succeed())
		key := types.NamespacedName{Name: app, Namespace: ns}
		reconcileN(key, 3)
		a := envtestApp(key)
		Expect(a.Status.BuildManagedOIDC.Mounted()).To(Equal([]string{"aws"}), "precondition: the build mounts AWS")
		Expect(k8sClient.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ManagedOIDCBuildSecretName(app), Namespace: ns,
			Labels:          map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount},
			Annotations:     map[string]string{appv1alpha1.AnnotationManagedOIDCGeneration: strconv.FormatInt(a.Status.BuildManagedOIDC.Generation, 10)},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "app.bex.co/v1alpha1", Kind: "App", Name: app, UID: a.UID}}},
			Data: map[string][]byte{"aws.jwt": []byte("aws-jwt")}})).To(Succeed())
		reconcileN(key, 1)
		Expect(jobExists(app, "gen-1")).To(BeTrue(), "precondition: %s's build runs", app)
		expectTokens(app, true)
	}

	BeforeEach(func() {
		_ = k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: buildNS}})
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, Registry: "zot.test:5000", BuildNamespace: buildNS}
		start(name)
		start(peer)
	})
	AfterEach(func() {
		r.Registry = ""
		for _, key := range []types.NamespacedName{nn, peerNN} {
			if a := (&appv1alpha1.App{}); k8sClient.Get(ctx, key, a) == nil {
				Expect(k8sClient.Delete(ctx, a)).To(Succeed())
				for range 3 {
					_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
				}
			}
		}
		for _, app := range []string{name, peer} {
			for _, rev := range []string{"gen-1", "gen-2", "gen-3"} {
				_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(app, rev), Namespace: buildNS}},
					client.PropagationPolicy(metav1.DeletePropagationBackground))
			}
			// envtest runs no garbage collector.
			for _, key := range append(secretKeys(app), client.ObjectKey{Namespace: ns, Name: app + "-env"}) {
				_ = k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}})
			}
		}
	})

	It("ends them when the user cancels the build", func() {
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
		})
		reconcileN(nn, 1)

		Expect(envtestApp(nn).Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(jobExists(name, "gen-1")).To(BeFalse(), "the canceled build is stopped")
		expectTokens(name, false)
		expectTokens(peer, true)
		Expect(jobExists(name, "gen-2")).To(BeFalse(), "no later build ran to end them")
	})

	It("keeps them for the release a cancel leaves running, and ends them when that build is ended too", func() {
		By("a second deploy waits behind the build, and is canceled")
		update(func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = "2026-11-21T08:00:00Z"
			a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(a.Generation+1, 10)
		})
		reconcileN(nn, 1)
		Expect(envtestApp(nn).Status.PendingReleaseGeneration).To(Equal(int64(2)), "precondition: generation 2 is the pending slot")
		update(func(a *appv1alpha1.App) {
			a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = "1"
		})
		reconcileN(nn, 2)
		Expect(jobExists(name, "gen-1")).To(BeTrue(), "the release the cancel left running keeps building")
		expectTokens(name, true)

		By("bex-api ends that release too: its build is superseded by the canceled deploy and settles with it")
		update(func(a *appv1alpha1.App) { delete(a.Annotations, appv1alpha1.AnnotationSurvivingReleaseGeneration) })
		reconcileN(nn, 1)
		Expect(envtestApp(nn).Status.Phase).To(Equal(appv1alpha1.PhaseCanceled))
		Expect(jobExists(name, "gen-1")).To(BeFalse(), "the abandoned build is stopped")
		expectTokens(name, false)
		expectTokens(peer, true)
		Expect(jobExists(name, "gen-2")).To(BeFalse(), "no later build ran to end them")
	})

	It("ends them when the build times out", func() {
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, jobKey(name, "gen-1"), job)).To(Succeed())
		failEnvtestJob(job, batchv1.JobReasonDeadlineExceeded, "Job was active longer than specified deadline")
		// The pass that records a build failure returns it.
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})

		cond := meta.FindStatusCondition(envtestApp(nn).Status.Conditions, appv1alpha1.ConditionBuild)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Message).To(ContainSubstring("time limit"), "precondition: the build settled as a timeout")
		expectTokens(name, false)
		expectTokens(peer, true)
	})
})
