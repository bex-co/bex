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
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The source archive (w33/m984, docs/ADR060 D3).
//
// `COPY . .` costs a native build two copies of its checkout: buildctl sends
// it to buildkitd file by file, then BuildKit copies those files into the
// layer. For the bex repository, 345 MB in 39,000 files, that was 18 of the 20
// seconds production's buildkit phase took to reach the build command, 12 of
// them with both of its CPUs busy on the sending. Render's build runs in the
// clone itself. So the resolve phase packs the checkout into one tar, and the
// Dockerfile adds that instead: one file to send, unpacked straight into the
// layer. The tree is the one `COPY . .` makes.
//
// It only saves time. A checkout that cannot be packed, or is larger than
// nativeSourceMaxBytes, leaves the Dockerfile and its `COPY . .` as they were.
const (
	// NativeSourceEnv names the checkout directory to pack: the build's
	// context (nativeContextDir).
	NativeSourceEnv = "BEX_NATIVE_SOURCE_CONTEXT"
	// NativeSourceArchive is where the resolve phase leaves the archive, alone
	// in its directory, which is then the build's context.
	NativeSourceArchive = nativeSourceArchiveDir + "/" + nativeSourceArchiveName

	nativeSourceArchiveDir  = "/native/source"
	nativeSourceArchiveName = "source.tar"
	// nativeSourceAddLine takes nativeSourceCopyLine's place in the Dockerfile.
	// Its being there is what says that the archive is whole.
	nativeSourceAddLine = "ADD " + nativeSourceArchiveName + " ."
	// nativeSourceMaxBytes bounds the archive, which the pod's disk holds
	// beside the checkout.
	nativeSourceMaxBytes = 4 << 30
)

// nativeSourceContext makes the archive's directory the build's context when
// the Dockerfile adds the archive. buildctl takes the last of two --local
// flags of one name.
const nativeSourceContext = `if grep -sqxF '` + nativeSourceAddLine + `' /native/Dockerfile; then
  set -- "$@" --local context=` + nativeSourceArchiveDir + `
fi
`

// PackNativeSource writes the checkout at dir to archive as `COPY . .` would
// copy it under nativeDockerignore: every file, directory and link with its
// mode and time, owned by root, and no .git but the checkout's own.
func PackNativeSource(dir, archive string) (err error) {
	return packNativeSource(dir, archive, nativeSourceMaxBytes)
}

func packNativeSource(dir, archive string, maxBytes int64) (err error) {
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		return err
	}
	out, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, out.Close()); err != nil {
			_ = os.Remove(archive)
		}
	}()
	buffered := bufio.NewWriterSize(out, 1<<20)
	w := tar.NewWriter(buffered)
	entries, left := 0, maxBytes
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil || name == "." {
			return err
		}
		if d.Name() == ".git" && name != ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if left -= info.Size(); left < 0 {
			return fmt.Errorf("the source is over %d bytes", maxBytes)
		}
		entries++
		return packNativeSourceEntry(w, path, name, info)
	}); err != nil {
		return err
	}
	if entries == 0 {
		// BuildKit takes an archive of nothing for a file to copy.
		return errors.New("the source is empty")
	}
	return errors.Join(w.Close(), buffered.Flush())
}

func packNativeSourceEntry(w *tar.Writer, path, name string, info fs.FileInfo) error {
	var link string
	switch info.Mode().Type() {
	case 0:
	case fs.ModeDir:
		name += "/"
	case fs.ModeSymlink:
		var err error
		if link, err = os.Readlink(path); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%s is no file, directory or link", name)
	}
	h, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	h.Name = name
	h.Uid, h.Gid, h.Uname, h.Gname = 0, 0, "", ""
	h.Format = tar.FormatPAX // whole seconds otherwise
	if err := w.WriteHeader(h); err != nil || !info.Mode().IsRegular() {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	return err
}

// cutAtSource splits a generated Dockerfile at its source copy. What precedes
// it is the platform's own; what follows holds the service's command.
func cutAtSource(dockerfile string) (toolchain, rest string, found bool) {
	return strings.Cut(dockerfile, "\n"+nativeSourceCopyLine+"\n")
}

// AddNativeSource makes the Dockerfile add the archive PackNativeSource wrote
// in place of its `COPY . .`, the first one: a later one would be a line of the
// service's own command. A Dockerfile it cannot rewrite is left whole.
func AddNativeSource(dockerfile string) error {
	b, err := os.ReadFile(dockerfile)
	if err != nil {
		return err
	}
	toolchain, rest, found := cutAtSource(string(b))
	if !found {
		return fmt.Errorf("the Dockerfile has no %q line", nativeSourceCopyLine)
	}
	rewritten := dockerfile + ".source"
	if err := os.WriteFile(rewritten, []byte(toolchain+"\n"+nativeSourceAddLine+"\n"+rest), 0o600); err != nil {
		return err
	}
	return os.Rename(rewritten, dockerfile)
}
