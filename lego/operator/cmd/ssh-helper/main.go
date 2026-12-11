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
// gateway (internal/sshhelper). The operator mounts it read-only at
// v1alpha1.SSHHelperPath beside the health probe, and the gateway execs it
// directly, with no shell, so it works in any image.
//
//   - "sftp" serves SFTP on stdin and stdout in the running user's home
//     directory, which is how `scp -s`, `scp` and `sftp` reach a running
//     service and its disk, as Render's disks page shows (w6/m996).
//   - "relay HOST PORT" connects to HOST:PORT from inside the instance and
//     copies bytes between it and stdin and stdout, which is how `ssh -L`
//     and `render ssh … -- -L` forward a local port, as Render's CLI
//     reference shows (w6/m997).
package main

import (
	"fmt"
	"os"

	"github.com/bex-co/bex/lego/operator/internal/sshhelper"
)

func main() {
	switch {
	case len(os.Args) == 2 && os.Args[1] == "sftp":
		home := sshhelper.Home("/etc/passwd", os.Geteuid())
		// sshd starts a subsystem in the login directory; ServeSFTP resolves
		// relative paths there too, so this only matters to what it opens itself.
		_ = os.Chdir(home)
		if err := sshhelper.ServeSFTP(os.Stdin, os.Stdout, home); err != nil {
			fmt.Fprintln(os.Stderr, "ssh-helper sftp:", err)
			os.Exit(1)
		}
	case len(os.Args) == 4 && os.Args[1] == "relay":
		conn, err := sshhelper.Dial(os.Args[2], os.Args[3])
		if err != nil {
			// The gateway refuses the channel with this line as its reason.
			fmt.Fprintln(os.Stderr, sshhelper.DialReason(err))
			os.Exit(1)
		}
		if err := sshhelper.Relay(conn, os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: ssh-helper sftp | ssh-helper relay HOST PORT")
		os.Exit(sshhelper.ExitUsage)
	}
}
