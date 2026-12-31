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

package build

import (
	"archive/tar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// The archive Flutter unpacks on its first web build belongs to 397546:5000,
// an id the namespace a build runs in does not hold (w8-routine/m1001). The
// generated step runs here as root of a user namespace that holds one id, so
// every other owner is refused, as those above 65,535 are in a build pod.
func TestANativeBuildUnpacksAnArchiveOfAnOwnerItCannotHold(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "gradle-wrapper.tgz")
	must(t, os.WriteFile(archive, tarGz(t,
		[]tar.Header{{Name: "gradlew", Typeflag: tar.TypeReg, Mode: 0o755, Uid: 397546, Gid: 5000}},
		map[string]string{"gradlew": "ok"}), 0o600))

	unpack := func(command string) (string, error) {
		o := nativeOptions()
		o.BuildCommand = command
		cmd := nativeBuildShell(t, o, prepareNativeEnv(t, o, nil))
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Cloneflags:  syscall.CLONE_NEWUSER,
			UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
			GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
		}
		out, err := cmd.CombinedOutput()
		if _, ran := err.(*exec.ExitError); err != nil && !ran {
			t.Skipf("this host starts no user namespace: %v", err)
		}
		return string(out), err
	}
	command := "tar -xzf " + archive + " && cat gradlew && id -u"
	// The control: without the option the same command fails, so the case
	// below passes for the option and not for the host.
	if out, err := unpack("unset TAR_OPTIONS; " + command); err == nil || !strings.Contains(out, "Cannot change ownership to uid 397546, gid 5000") {
		t.Fatalf("tar restored an owner the namespace does not hold (%v): %q", err, out)
	}
	if out, err := unpack(command); err != nil || out != "ok0\n" {
		t.Fatalf("the archive did not unpack: %v: %q", err, out)
	}
}
