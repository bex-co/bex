// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// Which Docker layer a save leaves in the image, and how it gets there (bex,
// w9-routine/m1196, ADR104 D6 § Docker's data).

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
)

const (
	// dockerDataEnv names the container whose Docker volume the Job mounts, and
	// where: `<container>:<directory>`. Without it a save leaves Docker alone.
	dockerDataEnv = "SNAPSHOT_DOCKER_DATA"
	// dockerMarker is the file at the volume's root that bex-docker-restore, or
	// the sandbox's start, writes once the volume holds what it should. It is
	// the tenant's to forge, and a forged one changes that tenant's data only.
	dockerMarker = ".bex-restored"
	// dockerMarkerNone is what the marker says when the sandbox started from an
	// image with no Docker layer in it.
	dockerMarkerNone = "none"
	// pendingTagPrefix precedes the tag of an image pushed without its Docker
	// layer. Nothing waits for it (bex-api reads `snap-…` tags), and its
	// deletion is this process's, or the sandbox's (lego/backend
	// internal/sandbox snapshotTag).
	pendingTagPrefix = "pending-"
)

type dockerAction int

const (
	dockerKeep    dockerAction = iota // the image's own Docker layer, if any, stays
	dockerReplace                     // the volume's data takes its place
	dockerDrop                        // it goes: the volume was emptied on purpose
)

// dockerSave is one save's Docker data. The zero value leaves Docker alone.
type dockerSave struct {
	container string
	action    dockerAction
	built     chan struct{} // closed once the volume is read: layer and err are set
	hashed    chan struct{} // closed once the layer has its digest, or hashErr is set
	layer     *dockerLayer
	err       error
	hashErr   error
	published string // the digest of the image publish tagged
}

// beginDockerSave looks at the volume the Job was given and starts to archive
// it when this save takes its data. wait returns what goes wrong here.
func beginDockerSave(frozen bool) *dockerSave {
	save := &dockerSave{}
	setting := strings.TrimSpace(os.Getenv(dockerDataEnv))
	if setting == "" {
		return save
	}
	var root *os.File
	save.container, root, save.err = openDockerVolume(setting)
	if save.err != nil {
		return save
	}
	save.action, save.err = dockerActionFor(root)
	if save.err == nil && save.action == dockerReplace && !frozen {
		save.err = errors.New("the sandbox could not be paused")
	}
	if save.err != nil || save.action != dockerReplace {
		root.Close()
		switch {
		case save.err != nil:
		case save.action == dockerDrop:
			fmt.Println("Docker's volume was emptied: the image's copy of its data goes")
		default:
			fmt.Println("Docker's volume holds nothing to save, or was never restored: the image's copy, if any, stays")
		}
		return save
	}
	save.built, save.hashed = make(chan struct{}), make(chan struct{})
	go func() {
		defer close(save.hashed)
		started := time.Now()
		save.layer, save.err = buildDockerLayer(root, os.TempDir(), defaultArchiveBounds)
		root.Close()
		if save.err == nil {
			fmt.Printf("Archived Docker's data in %s: %s; the layer is %d bytes\n", time.Since(started).Round(time.Millisecond), save.layer.stats, save.layer.size)
		}
		close(save.built)
		if save.err == nil {
			save.hashErr = save.layer.hash() // the sandbox need not stand still for it
		}
	}()
	return save
}

// openDockerVolume opens the directory a dockerDataEnv setting names.
func openDockerVolume(setting string) (container string, root *os.File, err error) {
	container, dir, ok := strings.Cut(setting, ":")
	if !ok || container == "" || dir == "" {
		return "", nil, fmt.Errorf("%s=%q is not <container>:<directory>", dockerDataEnv, setting)
	}
	root, err = os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", nil, fmt.Errorf("open the volume: %w", err)
	}
	return container, root, nil
}

// dockerActionFor decides from the volume alone. Without the marker the volume
// does not hold what the image's Docker layer holds: nothing restored it, or
// this sandbox's image cannot restore one, and a save from it would lose data.
func dockerActionFor(root *os.File) (dockerAction, error) {
	marker, err := readDockerMarker(root)
	if err != nil || marker == "" {
		return dockerKeep, err
	}
	for {
		names, err := root.Readdirnames(64)
		for _, name := range names {
			if !strings.HasPrefix(name, reservedPrefix) {
				_, err := root.Seek(0, io.SeekStart) // the archiver lists it again
				return dockerReplace, err
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return dockerKeep, err
		}
	}
	if marker == dockerMarkerNone {
		return dockerKeep, nil
	}
	return dockerDrop, nil
}

// readDockerMarker is the marker's first bytes, "" when there is no marker.
func readDockerMarker(root *os.File) (string, error) {
	handle, err := openAt(root, dockerMarker, oPath)
	if errors.Is(err, syscall.ENOENT) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer handle.Close()
	st, err := fstat(int(handle.Fd()))
	if err != nil {
		return "", err
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return "", nil
	}
	file, err := reopen(root, dockerMarker, inode{uint64(st.Dev), st.Ino}, syscall.O_NONBLOCK)
	if err != nil {
		return "", err
	}
	defer file.Close()
	text := make([]byte, 16)
	n, err := io.ReadFull(file, text)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	if word := strings.TrimSpace(string(text[:n])); word != "" {
		return word, nil
	}
	return "done", nil // an empty marker is a marker
}

// touches reports whether this save changes the Docker layer of container's
// image, which is then pushed without a tag a reader waits for and tagged by
// publish.
func (d *dockerSave) touches(container string) bool {
	return d.action != dockerKeep && container == d.container
}

// commitTarget is the image reference container is committed and pushed to.
func (d *dockerSave) commitTarget(container, uri string) string {
	if !d.touches(container) {
		return uri
	}
	i := strings.LastIndex(uri, ":")
	return uri[:i+1] + pendingTagPrefix + uri[i+1:]
}

// wait returns once the volume has been read, so that its container may run
// again, and says whether its data was archived.
func (d *dockerSave) wait() error {
	if d.built != nil {
		<-d.built
	}
	if d.err != nil {
		return fmt.Errorf("Docker's data was not archived: %w", d.err)
	}
	return nil
}

// publish puts uri's tag on the pending image with this save's Docker layer in
// it, and without an earlier one. The tag appears once, after every blob.
func (d *dockerSave) publish(uri string) error {
	registry, tag, err := registryFor(uri)
	if err != nil {
		return err
	}
	if d.layer != nil {
		if <-d.hashed; d.hashErr != nil {
			return fmt.Errorf("failed to read the archive of Docker's data back: %w", d.hashErr)
		}
	}
	pending := pendingTagPrefix + tag
	// By digest: the pending tag may name another image by the time it is read.
	committed, err := getImageDigest(d.commitTarget(d.container, uri))
	if err != nil {
		return err
	}
	started := time.Now()
	err = retryPush(func() (err error) {
		if d.layer != nil {
			if err := registry.pushBlob(d.layer.file, d.layer.size, d.layer.digest); err != nil {
				return fmt.Errorf("failed to push Docker's data: %w", err)
			}
		}
		if d.published, err = registry.replaceDockerLayer(committed, tag, d.layer); err != nil {
			return fmt.Errorf("failed to push the manifest of %s: %w", uri, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("Published %s in %s: %s\n", uri, time.Since(started).Round(time.Millisecond), d.published)
	if err := registry.deleteTag(pending); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: Could not delete the tag %s: %v\n", pending, err)
	}
	return nil
}

// layerBytes is the size of the Docker layer this save wrote for container.
func (d *dockerSave) layerBytes(container string) int64 {
	if d.layer == nil || !d.touches(container) {
		return 0
	}
	return d.layer.size
}
