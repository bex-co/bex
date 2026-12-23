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
	"bufio"
	"io"
	"path/filepath"
	"strings"
)

// Mounter puts a volume's token directory at a pod's target path.
type Mounter interface {
	// Mount bind-mounts source at target read-only, nosuid, nodev, noexec.
	Mount(source, target string) error
	// Unmount removes target's mount; one already gone is not an error.
	Unmount(target string) error
	IsMounted(target string) (bool, error)
}

// NewMounter is the host's mounter; only Linux has one.
func NewMounter() Mounter { return systemMounter{} }

// mountedAt reports whether a /proc/<pid>/mountinfo listing has a mount at
// target. The fifth field is the mount point, with space, tab, newline and
// backslash escaped as octal (\040).
// The listing holds every pod's mounts on the node (the pod directory is
// shared Bidirectional), so a line that does not hold the escaped target is
// skipped before it is split.
func mountedAt(mountinfo io.Reader, target string) (bool, error) {
	target = filepath.Clean(target)
	escaped := mountinfoEscaper.Replace(target)
	scanner := bufio.NewScanner(mountinfo)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, escaped) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 5 && unescapeOctal(fields[4]) == target {
			return true, nil
		}
	}
	return false, scanner.Err()
}

// mountinfoEscaper spells a path as mountinfo does.
var mountinfoEscaper = strings.NewReplacer(`\`, `\134`, " ", `\040`, "\t", `\011`, "\n", `\012`)

func unescapeOctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOctal(s[i+1]) && isOctal(s[i+2]) && isOctal(s[i+3]) {
			if v := int(s[i+1]-'0')<<6 | int(s[i+2]-'0')<<3 | int(s[i+3]-'0'); v <= 0xff {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isOctal(c byte) bool { return c >= '0' && c <= '7' }
