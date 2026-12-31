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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

func seccompProfilesDaemonSet(t *testing.T) *appsv1.DaemonSet {
	t.Helper()
	raw, err := os.ReadFile("../../../../deploy/gitops/base/seccomp-profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ds := &appsv1.DaemonSet{}
	if err := yaml.UnmarshalStrict(raw, ds); err != nil {
		t.Fatal(err)
	}
	return ds
}

// A rollout of the DaemonSet, for a new image name say, never takes a profile
// from a node that has it: the kubelet resolves localhostProfile whenever a
// render-v1 container starts, with the old pod gone and the new one still
// pulling too.
func TestANodeKeepsItsSeccompProfileWhileTheDaemonSetRolls(t *testing.T) {
	spec := seccompProfilesDaemonSet(t).Spec.Template.Spec
	var install corev1.Container
	for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
		if c.Lifecycle != nil {
			t.Errorf("container %s runs a hook as the pod stops or starts: %+v", c.Name, c.Lifecycle)
		}
		if slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == "kubelet-seccomp" }) {
			if install.Name != "" {
				t.Errorf("both %s and %s write the node's profiles", install.Name, c.Name)
			}
			install = c
		}
	}
	if len(install.Command) != 3 || install.Command[0] != "/bin/sh" {
		t.Fatalf("install step = %q", install.Command)
	}
	host, profiles := t.TempDir(), t.TempDir()
	script := strings.NewReplacer("/host/", host+"/", "/profiles/", profiles+"/").Replace(install.Command[2])
	const profile = "bex-render-v1.json"
	installed := filepath.Join(host, "profiles", profile)
	run := func() error { return exec.Command("/bin/sh", "-c", script).Run() }
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	ship := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(profiles, profile), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ship("first")
	if err := run(); err != nil || read(installed) != "first" {
		t.Fatalf("a new node: %v", err)
	}
	// A container that opened the profile before the rollout reads all of it.
	opened, err := os.Open(installed)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	ship("the second, longer profile")
	if err := run(); err != nil || read(installed) != "the second, longer profile" {
		t.Fatalf("the rollout: %v", err)
	}
	if held, err := io.ReadAll(opened); err != nil || string(held) != "first" {
		t.Errorf("the profile changed under a reader: %q %v", held, err)
	}
	// A pod that cannot read what it installs leaves what is there.
	if err := os.Remove(filepath.Join(profiles, profile)); err != nil {
		t.Fatal(err)
	}
	_ = run()
	if got := read(installed); got != "the second, longer profile" {
		t.Errorf("a failed install left %q", got)
	}
	if left, err := os.ReadDir(filepath.Dir(installed)); err != nil || len(left) != 1 {
		t.Errorf("the node's profiles are %v %v", left, err)
	}
}
