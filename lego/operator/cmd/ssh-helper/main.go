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

// Command ssh-helper runs inside a service's app container for the SSH
// gateway (w6/m996; internal/sshhelper). "sftp" serves SFTP on stdin and
// stdout in the running user's home directory, which is how `scp -s`, `scp`
// and `sftp` reach a running service and its disk, as Render's disks page
// shows. The operator mounts it read-only at v1alpha1.SSHHelperPath beside
// the health probe, and the gateway execs it directly, with no shell, so it
// works in any image.
package main

import (
	"fmt"
	"os"

	"github.com/bex-co/bex/lego/operator/internal/sshhelper"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "sftp" {
		fmt.Fprintln(os.Stderr, "usage: ssh-helper sftp")
		os.Exit(2)
	}
	home := sshhelper.Home("/etc/passwd", os.Geteuid())
	// sshd starts a subsystem in the login directory; ServeSFTP resolves
	// relative paths there too, so this only matters to what it opens itself.
	_ = os.Chdir(home)
	if err := sshhelper.ServeSFTP(os.Stdin, os.Stdout, home); err != nil {
		fmt.Fprintln(os.Stderr, "ssh-helper sftp:", err)
		os.Exit(1)
	}
}
