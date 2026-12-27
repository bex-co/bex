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
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	driverDaemonSet = "../../config/oidc-csi/daemonset.yaml"
	driverAccount   = "../../config/oidc-csi/serviceaccount.yaml"
	driverObject    = "../../../../deploy/gitops/base/managed-oidc-csi.yaml"
	meterDaemonSet  = "../../config/egress-meter/daemonset.yaml"
	defaultConfig   = "../../config/default/kustomization.yaml"
	managerConfig   = "../../config/manager/manager.yaml"
)

func readYAML(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// TestTheDriverKeepsItsPinnedPrivileges pins the node driver's whole privilege
// set (docs/ADR116-managed-oidc.md D9 amendment, w41/m9). Mounting each pod's
// token directory under the kubelet's pod directory takes a privileged root
// container with Bidirectional propagation, the one way it falls below the
// platform baseline (scripts/lib/platform-pod-hardening-guard.yq exempts it):
// no host network, PID or IPC, no ServiceAccount token, the kubelet's plugin,
// registration and pod directories and its tmpfs state directory as its only
// volumes, the registrar unprivileged, and settings as env vars, which an
// older image ignores (scripts/manifest_flag_guard.py).
func TestTheDriverKeepsItsPinnedPrivileges(t *testing.T) {
	var ds appsv1.DaemonSet
	readYAML(t, driverDaemonSet, &ds)
	pod := ds.Spec.Template.Spec
	if pod.HostNetwork || pod.HostPID || pod.HostIPC || pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken ||
		pod.SecurityContext == nil || pod.SecurityContext.SeccompProfile == nil || pod.SecurityContext.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault ||
		len(pod.InitContainers) != 0 || pod.NodeSelector != nil || pod.Affinity != nil {
		t.Fatalf("pod spec %+v: want no host namespaces, no token, RuntimeDefault, no init container, no node narrowing", pod)
	}
	if want := []string{
		"socket-dir=/var/lib/kubelet/plugins/managed-oidc.csi.bex.co:DirectoryOrCreate",
		"pods-mount-dir=/var/lib/kubelet/pods:Directory",
		"registration-dir=/var/lib/kubelet/plugins_registry:Directory",
		"state=/run/bex-oidc-csi:DirectoryOrCreate",
	}; !slices.Equal(hostPathsOf(t, pod.Volumes), want) {
		t.Fatalf("volumes = %v, want exactly %v", hostPathsOf(t, pod.Volumes), want)
	}
	got := map[string]containerShape{}
	for _, c := range pod.Containers {
		got[c.Name] = shapeOf(t, c)
		if c.Name == "oidc-csi" && (c.Image != "controller:latest" || !slices.Equal(c.Command, []string{"/oidc-csi"}) || len(c.Args) != 0) {
			t.Fatalf("the driver runs %s %v %v: want the operator image's /oidc-csi with its settings as env vars", c.Image, c.Command, c.Args)
		}
	}
	want := map[string]containerShape{
		"node-driver-registrar": {escalation: false, readOnlyRoot: true, dropped: []corev1.Capability{"ALL"}, user: "unset", mounts: []string{"/csi:None", "/registration:None"}},
		"oidc-csi":              {privileged: true, escalation: true, readOnlyRoot: true, user: "0", mounts: []string{"/csi:None", "/var/lib/kubelet/pods:Bidirectional", "/run/bex-oidc-csi:None"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("containers = %+v\nwant %+v", got, want)
	}

	var account corev1.ServiceAccount
	readYAML(t, driverAccount, &account)
	if account.AutomountServiceAccountToken == nil || *account.AutomountServiceAccountToken {
		t.Fatal("the driver's ServiceAccount must hold no token: bex-api reviews the pod's own")
	}
	rbac, _ := filepath.Glob("../../../../deploy/gitops/base/*rbac*.yaml")
	roles, _ := filepath.Glob("../../config/rbac/*.yaml")
	// Roles and bindings only: the operator session policy beside them names
	// the driver's Pods to refuse them a session.
	rbacKinds := []string{"Role", "ClusterRole", "RoleBinding", "ClusterRoleBinding"}
	for _, path := range append(rbac, roles...) {
		raw, _ := os.ReadFile(path)
		for doc := range strings.SplitSeq(string(raw), "\n---") {
			var object struct{ Kind string }
			if err := yaml.Unmarshal([]byte(doc), &object); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			if slices.Contains(rbacKinds, object.Kind) && strings.Contains(doc, "oidc-csi") {
				t.Fatalf("%s names oidc-csi in a %s: the driver calls no Kubernetes API", path, object.Kind)
			}
		}
	}
}

// hostPathsOf names each volume "<name>=<host path>:<type>".
func hostPathsOf(t *testing.T, volumes []corev1.Volume) []string {
	t.Helper()
	out := make([]string, 0, len(volumes))
	for _, v := range volumes {
		if v.HostPath == nil || v.HostPath.Type == nil {
			t.Fatalf("volume %s is not a typed hostPath", v.Name)
		}
		out = append(out, v.Name+"="+v.HostPath.Path+":"+string(*v.HostPath.Type))
	}
	return out
}

// containerShape is a container's privileges and mounts.
type containerShape struct {
	privileged, escalation, readOnlyRoot bool
	added                                int
	dropped                              []corev1.Capability
	user                                 string
	mounts                               []string
}

func shapeOf(t *testing.T, c corev1.Container) containerShape {
	t.Helper()
	sc := c.SecurityContext
	if sc == nil {
		t.Fatalf("container %s has no securityContext", c.Name)
	}
	s := containerShape{
		privileged:   sc.Privileged != nil && *sc.Privileged,
		escalation:   sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation,
		readOnlyRoot: sc.ReadOnlyRootFilesystem != nil && *sc.ReadOnlyRootFilesystem,
		user:         "unset",
	}
	if sc.Capabilities != nil {
		s.added, s.dropped = len(sc.Capabilities.Add), sc.Capabilities.Drop
	}
	if sc.RunAsUser != nil {
		s.user = "0"
		if *sc.RunAsUser != 0 {
			s.user = "non-root"
		}
	}
	for _, m := range c.VolumeMounts {
		propagation := "None"
		if m.MountPropagation != nil {
			propagation = string(*m.MountPropagation)
		}
		s.mounts = append(s.mounts, m.MountPath+":"+propagation)
	}
	return s
}

// TestTheDriverRunsWhereTenantsRun: egress-meter's nodes, every one that runs
// tenant App pods, less the sandbox pool, which gets no Managed OIDC. A tenant
// pod on a node without the driver would wait on its volume.
func TestTheDriverRunsWhereTenantsRun(t *testing.T) {
	var driver, meter appsv1.DaemonSet
	readYAML(t, driverDaemonSet, &driver)
	readYAML(t, meterDaemonSet, &meter)
	want := slices.DeleteFunc(slices.Clone(meter.Spec.Template.Spec.Tolerations), func(t corev1.Toleration) bool { return t.Key == "bex.co/sandbox" })
	if got := driver.Spec.Template.Spec.Tolerations; !reflect.DeepEqual(got, want) {
		t.Fatalf("tolerations = %+v, want egress-meter's less the sandbox pool %+v", got, want)
	}
}

// TestTheCSIDriverObjectIsWhatTheDriverAndBexAPIRelyOn: ephemeral inline
// volumes only, the pod's token for the audience bex-api reviews, passed in
// the request's secrets, and republish for the refresh.
func TestTheCSIDriverObjectIsWhatTheDriverAndBexAPIRelyOn(t *testing.T) {
	var object storagev1.CSIDriver
	readYAML(t, driverObject, &object)
	no, yes := false, true
	hour := int64(3600)
	none := storagev1.NoneFSGroupPolicy
	want := storagev1.CSIDriverSpec{
		AttachRequired:               &no,
		PodInfoOnMount:               &yes,
		VolumeLifecycleModes:         []storagev1.VolumeLifecycleMode{storagev1.VolumeLifecycleEphemeral},
		TokenRequests:                []storagev1.TokenRequest{{Audience: v1alpha1.ManagedOIDCCSIDriver, ExpirationSeconds: &hour}},
		ServiceAccountTokenInSecrets: &yes,
		RequiresRepublish:            &yes,
		FSGroupPolicy:                &none,
	}
	if object.Name != v1alpha1.ManagedOIDCCSIDriver || !reflect.DeepEqual(object.Spec, want) {
		t.Fatalf("CSIDriver %s %+v, want %s %+v", object.Name, object.Spec, v1alpha1.ManagedOIDCCSIDriver, want)
	}
}

// TestInstanceTokensAreOnOnlyWhereTheDriverRuns: config/default runs the
// DaemonSet and the manager decides releases onto it
// (BEX_MANAGED_OIDC_INSTANCE_TOKENS). A pod whose volume no driver serves
// never starts, and a release decided without the switch reads the shared
// Secret, whose token carries no jti (ADR116 D9 amendment, Rollout).
func TestInstanceTokensAreOnOnlyWhereTheDriverRuns(t *testing.T) {
	raw, err := os.ReadFile(managerConfig)
	if err != nil {
		t.Fatal(err)
	}
	var manager appsv1.Deployment
	for doc := range strings.SplitSeq(string(raw), "\n---") {
		var d appsv1.Deployment
		if yaml.Unmarshal([]byte(doc), &d) == nil && d.Kind == "Deployment" {
			manager = d
		}
	}
	if len(manager.Spec.Template.Spec.Containers) == 0 {
		t.Fatalf("%s holds no Deployment", managerConfig)
	}
	on := false
	for _, c := range manager.Spec.Template.Spec.Containers {
		for _, e := range c.Env {
			on = on || (e.Name == "BEX_MANAGED_OIDC_INSTANCE_TOKENS" && e.Value == "true")
		}
	}
	var kustomization struct {
		Resources []string `json:"resources"`
	}
	readYAML(t, defaultConfig, &kustomization)
	if !slices.Contains(kustomization.Resources, "../oidc-csi") {
		t.Error("config/default does not run the driver (../oidc-csi): a pod of a release decided onto it would never start")
	}
	if !on {
		t.Error("the manager does not set BEX_MANAGED_OIDC_INSTANCE_TOKENS=true: every release would read the shared Secret, whose token carries no jti")
	}
}
