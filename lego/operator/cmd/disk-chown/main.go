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

// Command disk-chown gives a newly created persistent disk's mount root to its
// service's non-root runtime user before the app container starts
// (docs/ADR082-persistent-disks.md § D3, w6/m716). It prints nothing on
// success, matching Render's deploy logs.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bex-co/bex/lego/operator/internal/diskchown"
)

func main() {
	uid := flag.Int64("uid", -1, "target numeric user id (> 0)")
	gid := flag.Int64("gid", -1, "target numeric group id (>= 0)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintf(os.Stderr, "usage: disk-chown --uid <uid> --gid <gid> <mount-path>\n")
		os.Exit(2)
	}
	if _, err := diskchown.EnsureFreshRootOwner(flag.Arg(0), *uid, *gid); err != nil {
		fmt.Fprintf(os.Stderr, "disk-chown: %v\n", err)
		os.Exit(1)
	}
}
