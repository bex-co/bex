//go:build oidcproof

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

package oidccsi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/operator/internal/build/dockertest"
)

func TestMain(m *testing.M) {
	dockertest.Isolate()
	os.Exit(m.Run())
}

// TestKindProof shows on kind that each instance reads Managed OIDC tokens of
// its own, each with a jti a replay-checking provider accepts once
// (docs/ADR116-managed-oidc.md D9 amendment, w41/m9/t008). From lego/operator:
//
//	go test -tags oidcproof ./internal/oidccsi/ -run TestKindProof -v -timeout 30m
//
// It builds the node driver (cmd/oidc-csi) and bex-api's own pod-token answer
// behind a throwaway in-memory issuer (lego/backend/cmd/oidc-dev-issuer) into
// one image, creates a one-node kind cluster on production's Kubernetes minor
// and applies the driver as bex ships it (deploy/gitops/base/managed-oidc-csi.yaml,
// config/oidc-csi), with its API URL pointed at the throwaway issuer and its
// cadence shortened. In a tenant namespace under Pod Security baseline it
// creates a Pro service's App and its workloads, each pod template carrying
// the token volume the operator writes (withManagedOIDCPod; the operator's
// envtests pin that every container kind carries it): two instances of a
// Deployment, a pre-deploy step's Job and a cron run's Job. Each container
// starts only once its token files exist. A pre-deploy step runs in a pod
// user namespace in production; kind's node image cannot start a container
// in one (its createContainer hook, /kind/bin/mount-product-files.sh, fails
// with EACCES), so here it runs in the host's unless
// OIDC_PROOF_PREDEPLOY_HOST_USERS=false. Then:
//
//  1. every pod reads aws.jwt and anthropic.jwt at /var/lib/render/oidc, named by
//     their variables, read-only, with Render's sub and a UUID v4 jti no other
//     token carries; a rolling redeploy's new instance reads new ones;
//  2. oidc-verify --seen, a relying party that refuses a jti it has accepted
//     (Anthropic's check_jti), verifies each through the issuer and accepts its
//     first exchange, and refuses a second exchange of one;
//  3. once the cadence passes, an instance's file at the same path carries a
//     new jti;
//  4. a pod whose label names no App never gets its volume: bex-api refuses it.
//
// It logs jti prefixes only, never a token. OIDC_PROOF_CLUSTER names the
// cluster (default bex-oidc-proof), OIDC_PROOF_KEEP=1 keeps it, and
// OIDC_PROOF_NODE_IMAGE picks kind's node image (default kindest/node:v1.35.0).
func TestKindProof(t *testing.T) {
	p := newProof(t)
	p.setup()
	p.waitRunning("proof-role=instance", 2)
	p.waitRunning("proof-role=predeploy", 1)
	p.waitRunning("proof-role=cron", 1)

	// 1–2. The two instances, the pre-deploy step and the cron run.
	instances := p.running("proof-role=instance")
	if len(instances) != 2 {
		t.Fatalf("want 2 running instances, got %v", instances)
	}
	seen := map[string]string{}
	var reads []tokenRead
	reads = append(reads, p.read("instance", instances...)...)
	reads = append(reads, p.read("pre-deploy", p.running("proof-role=predeploy")...)...)
	reads = append(reads, p.read("cron run", p.running("proof-role=cron")...)...)
	p.check(reads, seen)

	// A replay of one token is refused, as Anthropic's check_jti refuses it.
	replay := slices.IndexFunc(reads, func(r tokenRead) bool { return r.provider == "anthropic" })
	if err := p.exchange(reads[replay].raw, proofAudience["anthropic"]); err == nil || !strings.Contains(err.Error(), "jti_reused") {
		t.Errorf("a second exchange of %s's Anthropic token: %v, want jti_reused", reads[replay].pod, err)
	} else {
		t.Log("PASS: a second exchange of one token is refused jti_reused")
	}

	// A redeploy's new instance reads tokens of its own.
	p.kubectl("-n", proofNamespace, "patch", "deploy", "web", "-p", `{"spec":{"template":{"metadata":{"annotations":{"proof/redeploy":"1"}}}}}`)
	p.kubectl("-n", proofNamespace, "rollout", "status", "deploy/web", "--timeout=180s")
	time.Sleep(5 * time.Second)
	redeployed := p.running("proof-role=instance")
	for _, pod := range redeployed {
		if slices.Contains(instances, pod) {
			t.Errorf("the redeploy kept instance %s", pod)
		}
	}
	p.check(p.read("redeploy's instance", redeployed[0]), seen)
	if !t.Failed() {
		t.Logf("PASS: %d tokens across %d pods each carry a jti of their own, each exchanged once", len(seen), len(instances)+3)
	}

	// 3. The cadence: the same path, a new jti.
	pod := redeployed[0]
	first := jtiOf(p.cat(pod, "aws"))
	refreshed := ""
	for deadline := time.Now().Add(5 * time.Minute); refreshed == "" && time.Now().Before(deadline); {
		time.Sleep(5 * time.Second)
		if now := jtiOf(p.cat(pod, "aws")); now != "" && now != first {
			refreshed = now
		}
	}
	if refreshed == "" {
		t.Errorf("%s's aws.jwt still carries jti %.8s… after 5 minutes", pod, first)
	} else {
		t.Logf("PASS: %s's aws.jwt at the same path was refreshed: jti %.8s… then %.8s…", pod, first, refreshed)
	}

	// 4. A pod of no App never gets its volume.
	events := p.kubectl("-n", proofNamespace, "get", "events", "--field-selector", "involvedObject.name=ghost", "-o", "json")
	if phase := p.kubectl("-n", proofNamespace, "get", "pod", "ghost", "-o", "jsonpath={.status.phase}"); phase == "Running" ||
		!strings.Contains(events, "FailedMount") || !strings.Contains(events, "403") {
		t.Errorf("a pod of no App is %s, or its refusal is not bex-api's 403", phase)
	} else {
		t.Log("PASS: a pod whose label names no App waits on its volume: bex-api answers 403")
	}
}

const (
	proofNamespace = "tea-d4ahtvtpdjhs73eclslg" // a well-formed workspace id of no workspace
	proofImage     = "bex-oidc-instance-tokens:proof"
	proofPort      = "18091"
)

type proof struct {
	t                    *testing.T
	repo, tmp, kubecfg   string
	issuer, verifier     string
	cluster, predeployNS string
}

func newProof(t *testing.T) *proof {
	t.Helper()
	repo, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	p := &proof{t: t, repo: repo, tmp: t.TempDir(), cluster: envOr("OIDC_PROOF_CLUSTER", "bex-oidc-proof"),
		issuer: "http://127.0.0.1:" + proofPort + "/" + proofNamespace}
	p.kubecfg = filepath.Join(p.tmp, "kubeconfig")
	return p
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// run runs name in dir with stdin and returns its stdout, failing the test
// on an error. Output that may hold a token is never logged.
func (p *proof) run(dir, stdin, name string, args ...string) string {
	p.t.Helper()
	out, err := p.try(dir, stdin, name, args...)
	if err != nil {
		p.t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	return out
}

func (p *proof) try(dir, stdin, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "KUBECONFIG="+p.kubecfg)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func (p *proof) kubectl(args ...string) string {
	p.t.Helper()
	return p.run(p.repo, "", "kubectl", args...)
}

func (p *proof) apply(manifest string) {
	p.t.Helper()
	p.run(p.repo, manifest, "kubectl", "apply", "-f", "-")
}

func (p *proof) setup() {
	t := p.t
	image := filepath.Join(p.tmp, "image")
	if err := os.MkdirAll(image, 0o755); err != nil {
		t.Fatal(err)
	}
	arch := runtime.GOARCH
	if out, err := p.try(p.repo, "", "docker", "info", "-f", "{{.Architecture}}"); err == nil {
		arch = map[string]string{"aarch64": "arm64", "x86_64": "amd64"}[strings.TrimSpace(out)]
	}
	for _, b := range []struct{ module, cmd, out string }{
		{"lego/operator", "./cmd/oidc-csi", filepath.Join(image, "oidc-csi")},
		{"lego/backend", "./cmd/oidc-dev-issuer", filepath.Join(image, "oidc-dev-issuer")},
	} {
		cmd := exec.Command("go", "build", "-o", b.out, b.cmd)
		cmd.Dir = filepath.Join(p.repo, b.module)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v: %s", b.cmd, err, out)
		}
	}
	p.verifier = filepath.Join(p.tmp, "oidc-verify")
	p.run(filepath.Join(p.repo, "lego/backend"), "", "go", "build", "-o", p.verifier, "./cmd/oidc-verify")
	if err := os.WriteFile(filepath.Join(image, "Dockerfile"), []byte("FROM scratch\nCOPY oidc-csi oidc-dev-issuer /\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.run(image, "", "docker", "build", "-q", "-t", proofImage, ".")

	p.run(p.repo, "", "kind", "create", "cluster", "--name", p.cluster, "--image", envOr("OIDC_PROOF_NODE_IMAGE", "kindest/node:v1.35.0"),
		"--kubeconfig", p.kubecfg, "--wait", "180s")
	t.Cleanup(func() {
		if os.Getenv("OIDC_PROOF_KEEP") != "1" {
			_, _ = p.try(p.repo, "", "kind", "delete", "cluster", "--name", p.cluster)
		}
	})
	p.run(p.repo, "", "kind", "load", "docker-image", proofImage, "--name", p.cluster)
	_, _ = p.try(p.repo, "", "kind", "load", "docker-image", "busybox:1.36", "--name", p.cluster)

	p.kubectl("create", "namespace", "bex-system")
	p.kubectl("apply", "-f", "lego/operator/config/crd/bases/app.bex.co_apps.yaml")
	p.kubectl("apply", "-f", "deploy/gitops/base/managed-oidc-csi.yaml")
	p.apply(p.driverManifest())
	p.apply(devIssuerManifest)
	p.kubectl("-n", "bex-system", "rollout", "status", "deploy/oidc-dev-issuer", "--timeout=180s")
	p.kubectl("-n", "bex-system", "rollout", "status", "ds/bex-oidc-csi", "--timeout=300s")
	p.waitFor("every node lists managed-oidc.csi.bex.co in its CSINode", func() bool {
		var nodes struct {
			Items []struct {
				Spec struct {
					Drivers []struct{ Name string } `json:"drivers"`
				} `json:"spec"`
			} `json:"items"`
		}
		_ = json.Unmarshal([]byte(p.kubectl("get", "csinode", "-o", "json")), &nodes)
		return len(nodes.Items) > 0 && !slices.ContainsFunc(nodes.Items, func(n struct {
			Spec struct {
				Drivers []struct{ Name string } `json:"drivers"`
			} `json:"spec"`
		}) bool {
			return !slices.ContainsFunc(n.Spec.Drivers, func(d struct{ Name string }) bool { return d.Name == "managed-oidc.csi.bex.co" })
		})
	})

	p.kubectl("create", "namespace", proofNamespace)
	p.kubectl("label", "namespace", proofNamespace, "pod-security.kubernetes.io/enforce=baseline")
	p.apply(proofApp)
	uid := p.kubectl("-n", proofNamespace, "get", "app", "web", "-o", "jsonpath={.metadata.uid}")
	p.apply(workloads(uid, os.Getenv("OIDC_PROOF_PREDEPLOY_HOST_USERS") == "false"))
	p.kubectl("-n", proofNamespace, "create", "job", "--from=cronjob/web-cron", "web-cron-run")

	ctx, cancel := context.WithCancel(context.Background())
	forward := exec.CommandContext(ctx, "kubectl", "-n", "bex-system", "port-forward", "svc/oidc-dev-issuer", proofPort+":8091")
	forward.Env = append(os.Environ(), "KUBECONFIG="+p.kubecfg)
	if err := forward.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = forward.Wait() })
	p.waitFor("the issuer answers discovery", func() bool {
		resp, err := http.Get(p.issuer + "/.well-known/openid-configuration")
		if err == nil {
			_ = resp.Body.Close()
		}
		return err == nil && resp.StatusCode == http.StatusOK
	})
}

// driverManifest is config/oidc-csi as config/default renders it, but for
// the throwaway issuer and a 60-second cadence.
func (p *proof) driverManifest() string {
	var out []string
	for _, doc := range strings.Split(p.kubectl("kustomize", "lego/operator/config/oidc-csi"), "\n---\n") {
		if !strings.Contains(doc, "kind: DaemonSet") {
			out = append(out, strings.Replace(strings.Replace(doc, "namespace: system", "namespace: bex-system", 1), "name: oidc-csi", "name: bex-oidc-csi", 1))
			continue
		}
		var ds appsv1.DaemonSet
		if err := yaml.Unmarshal([]byte(doc), &ds); err != nil {
			p.t.Fatal(err)
		}
		ds.Namespace, ds.Name, ds.Spec.Template.Spec.ServiceAccountName = "bex-system", "bex-oidc-csi", "bex-oidc-csi"
		for i := range ds.Spec.Template.Spec.Containers {
			c := &ds.Spec.Template.Spec.Containers[i]
			if c.Name != "oidc-csi" {
				continue
			}
			c.Image = proofImage
			for j := range c.Env {
				switch c.Env[j].Name {
				case "BEX_OIDC_CSI_API_URL":
					c.Env[j].Value = "http://oidc-dev-issuer.bex-system.svc:8091"
				case "BEX_OIDC_CSI_REFRESH_AFTER":
					c.Env[j].Value = "60s"
				}
			}
		}
		raw, err := yaml.Marshal(ds)
		if err != nil {
			p.t.Fatal(err)
		}
		out = append(out, string(raw))
	}
	return strings.Join(out, "\n---\n")
}

const devIssuerManifest = `apiVersion: v1
kind: ServiceAccount
metadata: { name: oidc-dev-issuer, namespace: bex-system }
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: { name: oidc-dev-issuer }
rules:
  - { apiGroups: [authentication.k8s.io], resources: [tokenreviews], verbs: [create] }
  - { apiGroups: [""], resources: [pods], verbs: [get] }
  - { apiGroups: [app.bex.co], resources: [apps], verbs: [get] }
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: { name: oidc-dev-issuer }
roleRef: { apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: oidc-dev-issuer }
subjects: [{ kind: ServiceAccount, name: oidc-dev-issuer, namespace: bex-system }]
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: oidc-dev-issuer, namespace: bex-system }
spec:
  selector: { matchLabels: { app: oidc-dev-issuer } }
  template:
    metadata: { labels: { app: oidc-dev-issuer } }
    spec:
      serviceAccountName: oidc-dev-issuer
      containers:
        - name: issuer
          image: ` + proofImage + `
          imagePullPolicy: Never
          command: [/oidc-dev-issuer, --issuer-url=http://127.0.0.1:` + proofPort + `]
          ports: [{ containerPort: 8091 }]
---
apiVersion: v1
kind: Service
metadata: { name: oidc-dev-issuer, namespace: bex-system }
spec:
  selector: { app: oidc-dev-issuer }
  ports: [{ port: 8091, targetPort: 8091 }]
`

const proofApp = `apiVersion: app.bex.co/v1alpha1
kind: App
metadata:
  name: web
  namespace: ` + proofNamespace + `
  labels:
    app.bex.co/managed-oidc: enabled
    bex.co/tenant: ` + proofNamespace + `
    app.bex.co/environment-id: evm-d4ahtvtpdjhs73eclsm0
    bex.co/app-id: srv-d4ahtvtpdjhs73eclsmg
spec: { image: busybox:1.36 }
`

// workloads is the service's workloads. Each pod template carries the token
// volume as the operator writes it: the driver's read-only volume, whose
// attributes name the release's providers, mounted at Render's path, and each
// provider's file variable. Each container starts only once its files exist.
// The ghost pod's label names no App.
func workloads(uid string, predeployUserNamespace bool) string {
	template := func(app, role, uid, extra string) string {
		labels := fmt.Sprintf(`{ app.bex.co/app: %s, proof-role: %s }`, app, role)
		if uid != "" {
			labels = fmt.Sprintf(`{ app.bex.co/app: %s, app.bex.co/app-uid: %q, proof-role: %s }`, app, uid, role)
		}
		return `
    metadata: { labels: ` + labels + ` }
    spec:` + extra + `
      automountServiceAccountToken: false
      containers:
        - name: app
          image: busybox:1.36
          imagePullPolicy: IfNotPresent
          command: [sh, -c, 'test -s "$AWS_WEB_IDENTITY_TOKEN_FILE" && test -s "$ANTHROPIC_IDENTITY_TOKEN_FILE" && exec sleep 3600']
          env:
            - { name: AWS_ROLE_ARN, value: "arn:aws:iam::123456789012:role/proof" }
            - { name: ANTHROPIC_FEDERATION_RULE_ID, value: fdrl_proof }
            - { name: AWS_WEB_IDENTITY_TOKEN_FILE, value: /var/lib/render/oidc/aws.jwt }
            - { name: ANTHROPIC_IDENTITY_TOKEN_FILE, value: /var/lib/render/oidc/anthropic.jwt }
          volumeMounts: [{ name: bex-oidc, mountPath: /var/lib/render/oidc, readOnly: true }]
      volumes:
        - name: bex-oidc
          csi: { driver: managed-oidc.csi.bex.co, readOnly: true, volumeAttributes: { providers: "aws,anthropic" } }`
	}
	predeploy := "\n      restartPolicy: Never"
	if predeployUserNamespace {
		predeploy += "\n      hostUsers: false"
	}
	indent := func(s string) string { return strings.ReplaceAll(s, "\n", "\n    ") }
	return `apiVersion: apps/v1
kind: Deployment
metadata: { name: web, namespace: ` + proofNamespace + ` }
spec:
  replicas: 2
  selector: { matchLabels: { proof-role: instance } }
  template:` + template("web", "instance", uid, "") + `
---
apiVersion: batch/v1
kind: Job
metadata: { name: web-predeploy, namespace: ` + proofNamespace + ` }
spec:
  backoffLimit: 0
  template:` + template("web", "predeploy", uid, predeploy) + `
---
apiVersion: batch/v1
kind: CronJob
metadata: { name: web-cron, namespace: ` + proofNamespace + ` }
spec:
  schedule: "0 0 1 1 *"
  jobTemplate:
    spec:
      backoffLimit: 0
      template:` + indent(template("web", "cron", uid, "\n      restartPolicy: Never")) + `
---
apiVersion: v1
kind: Pod
metadata: { name: ghost, namespace: ` + proofNamespace + `, labels: { app.bex.co/app: ghost, proof-role: ghost } }
spec:` + strings.SplitN(template("ghost", "ghost", "", ""), "    spec:", 2)[1] + "\n"
}

func (p *proof) waitFor(what string, ok func() bool) {
	p.t.Helper()
	for deadline := time.Now().Add(3 * time.Minute); time.Now().Before(deadline); time.Sleep(3 * time.Second) {
		if ok() {
			p.t.Log("PASS: " + what)
			return
		}
	}
	p.t.Fatalf("timed out waiting until %s", what)
}

// running is the Ready, not terminating, pods selector selects, by name.
func (p *proof) running(selector string) []string {
	var pods struct {
		Items []struct {
			Metadata struct {
				Name              string  `json:"name"`
				DeletionTimestamp *string `json:"deletionTimestamp"`
			} `json:"metadata"`
			Status struct {
				Phase      string                          `json:"phase"`
				Conditions []struct{ Type, Status string } `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	_ = json.Unmarshal([]byte(p.kubectl("-n", proofNamespace, "get", "pods", "-l", selector, "-o", "json")), &pods)
	var names []string
	for _, pod := range pods.Items {
		ready := slices.ContainsFunc(pod.Status.Conditions, func(c struct{ Type, Status string }) bool { return c.Type == "Ready" && c.Status == "True" })
		if pod.Metadata.DeletionTimestamp == nil && pod.Status.Phase == "Running" && ready {
			names = append(names, pod.Metadata.Name)
		}
	}
	slices.Sort(names)
	return names
}

func (p *proof) waitRunning(selector string, count int) {
	p.t.Helper()
	p.waitFor(fmt.Sprintf("%d pod(s) of %s run, which they do only once their token files exist", count, selector), func() bool {
		return len(p.running(selector)) >= count
	})
}

// cat is the pod's token file for provider.
func (p *proof) cat(pod, provider string) string {
	p.t.Helper()
	return p.kubectl("-n", proofNamespace, "exec", pod, "-c", "app", "--", "cat", "/var/lib/render/oidc/"+provider+".jwt")
}

// read is each pod's reading of each provider's file.
func (p *proof) read(what string, pods ...string) []tokenRead {
	var reads []tokenRead
	for _, pod := range pods {
		for provider, variable := range map[string]string{"aws": "AWS_WEB_IDENTITY_TOKEN_FILE", "anthropic": "ANTHROPIC_IDENTITY_TOKEN_FILE"} {
			_, err := p.try(p.repo, "", "kubectl", "-n", proofNamespace, "exec", pod, "-c", "app", "--", "sh", "-c", ": >>/var/lib/render/oidc/"+provider+".jwt")
			reads = append(reads, tokenRead{
				what: what, pod: pod, provider: provider,
				fileEnv:  p.kubectl("-n", proofNamespace, "exec", pod, "-c", "app", "--", "printenv", variable),
				writable: err == nil,
				raw:      p.cat(pod, provider),
			})
		}
	}
	slices.SortFunc(reads, func(a, b tokenRead) int { return strings.Compare(a.pod+a.provider, b.pod+b.provider) })
	for i := range reads {
		reads[i].fileEnv = strings.TrimSpace(reads[i].fileEnv)
	}
	return reads
}

func (p *proof) check(reads []tokenRead, seen map[string]string) {
	lines, failures := checkReads(reads, proofSub, seen, p.exchange)
	for _, line := range lines {
		p.t.Log("  " + line)
	}
	for _, failure := range failures {
		p.t.Error(failure)
	}
}

// exchange is one exchange at the relying party that refuses a replay.
func (p *proof) exchange(raw, audience string) error {
	_, err := p.try(p.repo, raw+"\n", p.verifier, "--issuer", p.issuer, "--audience", audience, "--seen", filepath.Join(p.tmp, "seen"))
	return err
}
