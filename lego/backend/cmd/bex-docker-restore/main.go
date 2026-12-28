//go:build linux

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

// Command bex-docker-restore puts Docker's data back into a sandbox that was
// suspended or made from a snapshot (w9-routine/m1196, ADR104 D6 § Docker's
// data). /var/lib/docker is a volume of the sandbox's Pod and starts empty,
// and the saved image brings its content as one archive, /.bex/docker.tar.gz.
//
// The execd-installer init container copies it into /opt/opensandbox of every
// sandbox pod, so it is there whatever image the sandbox runs. What starts
// Docker runs it first, as root:
//
//	bex-docker-restore            the dockerd wrapper of bex's own images, or
//	                              a person who tries again
//	bex-docker-restore --start    bootstrap.sh, in an image without the wrapper
//	bex-docker-restore --command  a command in such an image: it waits for the
//	                              restore, and hears of a failure once
//	bex-docker-restore --empty    the customer gives the saved data up
//	bex-docker-restore --bridge ADDRESS [--live-restore=false]
//	bex-docker-restore --fixed-cidr RANGE [--live-restore=false]
//	                              the dockerd wrapper of any image, before Docker
//	                              starts with that `bip` or `fixed-cidr` for
//	                              docker0: it is here for images that have no ip
//	                              command. The last argument says that Docker
//	                              stops the containers that still run. An older
//	                              wrapper, saved with a sandbox, never gives it
//
// It runs in the customer's own sandbox with the rights the customer has, and
// takes the archive to be the customer's too: it never writes outside the
// volume. The marker it writes last is what lets the next save take the
// volume's content in place of the archive.
//
// It imports the standard library only, so the static binary stays small.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const usage = "usage: bex-docker-restore [--start | --command | --empty | " +
	"{--bridge ADDRESS | --fixed-cidr RANGE} [--live-restore=false]]"

// Names at the volume's root are bex's own when they start with reserved. The
// archive has none of them (deploy/opensandbox/image-committer).
const (
	reserved  = ".bex-"
	marker    = ".bex-restored"
	failure   = ".bex-restore-failed" // why, until a command has said so
	unpacking = ".bex-unpacking"      // half an archive
	unpacked  = ".bex-unpacked"       // a whole one, or what is left of it to move
)

// What the marker says. The save reads it too (dockersave.go).
const (
	saysNone  = "none"  // the sandbox's image has no archive
	saysDone  = "done"  // its content is in the volume
	saysEmpty = "empty" // it was given up
)

// places are the paths it works on. A test has its own.
type places struct {
	archive string
	volume  string
	record  string // on another volume of the Pod: this Pod's restore is over
	run     string
	proc    string
	wrapper string // bex's dockerd, in an image that has it
}

var sandbox = places{
	archive: "/.bex/docker.tar.gz",
	volume:  "/var/lib/docker",
	record:  "/opt/opensandbox/.bex-docker-restored",
	run:     "/run",
	proc:    "/proc",
	wrapper: "/usr/local/libexec/bex-dockerd",
}

func main() {
	stops := len(os.Args) == 4 && os.Args[3] == "--live-restore=false"
	if len(os.Args) == 3 || stops {
		change := map[string]func(string, bool) error{"--bridge": sandbox.bridge, "--fixed-cidr": sandbox.fixedCIDR}[os.Args[1]]
		if change != nil {
			if err := change(os.Args[2], stops); err != nil {
				fmt.Fprintf(os.Stderr, "dockerd: could not prepare %s for %s: %v\n", defaultBridge, os.Args[2], err)
				os.Exit(1)
			}
			return
		}
	}
	mode := ""
	if len(os.Args) == 2 {
		mode = os.Args[1]
	}
	if len(os.Args) > 2 || mode != "" && mode != "--start" && mode != "--command" && mode != "--empty" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	syscall.Umask(0)
	if message := sandbox.main(mode); message != "" {
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}

// main returns what to tell the customer, "" when all is well.
func (p places) main(mode string) string {
	if exists(filepath.Join(p.volume, marker)) && mode != "--empty" {
		return ""
	}
	if os.Geteuid() != 0 {
		return "bex-docker-restore: only root can put Docker's data back"
	}
	// The lock is on the volume itself, so it leaves nothing behind. It goes with
	// this process, however it ends.
	lock, err := os.Open(p.volume)
	if err == nil {
		err = retry(func() error { return syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) })
	}
	if err != nil {
		return p.failed(err)
	}
	defer func() { _ = lock.Close() }()

	memo := filepath.Join(p.volume, failure)
	switch mode {
	case "--empty":
		if err := errors.Join(p.discard(), p.mark(saysEmpty)); err != nil {
			return "bex-docker-restore: " + err.Error()
		}
		return ""
	case "--start", "--command":
		if exists(memo) {
			break
		}
		fallthrough
	default:
		err := p.restore()
		if err == nil {
			_ = os.Remove(memo)
			return ""
		}
		message := p.failed(err)
		if mode == "" {
			return message
		}
		if err := os.WriteFile(memo, []byte(message), 0o600); err != nil || mode == "--start" {
			return message
		}
	}
	if mode == "--start" {
		return ""
	}
	said, _ := os.ReadFile(memo)
	_ = os.Truncate(memo, 0)
	return string(said)
}

func (p places) failed(err error) string {
	again, empty := "start Docker again", "dockerd --bex-empty"
	if !exists(p.wrapper) {
		again = "run /opt/opensandbox/bex-docker-restore"
		empty = "/opt/opensandbox/bex-docker-restore --empty"
	}
	return fmt.Sprintf("bex: Docker's images, containers and volumes were not put back: %v. "+
		"They are still in this sandbox's saved copy. To try again, %s. To give them up and start with an empty Docker, run %s.",
		err, again, empty)
}

// restore leaves the volume with the archive's content and a marker, or as it
// was. The caller holds the lock.
func (p places) restore() error {
	if exists(filepath.Join(p.volume, marker)) {
		return nil // another caller's
	}
	archive, err := os.OpenFile(p.archive, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return p.mark(saysNone)
	}
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	if exists(p.record) {
		// This Pod had its restore, and the customer has emptied the volume since,
		// marker and all. The old data must not come back.
		return p.mark(saysEmpty)
	}

	staged := filepath.Join(p.volume, unpacked)
	if !exists(staged) {
		if err := p.mustBeEmpty(); err != nil {
			return err
		}
		if err := p.unpack(archive, staged); err != nil {
			return errors.Join(err, p.discard())
		}
	}
	if err := p.move(staged); err != nil {
		return err
	}
	// The save kept /run, which describes a daemon and containers that are gone:
	// no container starts over it, nor a daemon while some other process has the
	// number in docker.pid.
	for name, daemon := range map[string]string{"docker": "dockerd", "docker.pid": "dockerd", "containerd": "containerd"} {
		if !p.runs(daemon) {
			if err := os.RemoveAll(filepath.Join(p.run, name)); err != nil {
				return err
			}
		}
	}
	return p.mark(saysDone)
}

// mustBeEmpty refuses a volume that holds anything but bex's own names.
func (p places) mustBeEmpty() error {
	entries, err := os.ReadDir(p.volume)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), reserved) {
			return fmt.Errorf("%s already holds other data, which was left as it is", p.volume)
		}
	}
	return nil
}

// unpack leaves the whole archive at staged, or nothing there.
func (p places) unpack(archive io.Reader, staged string) error {
	half := filepath.Join(p.volume, unpacking)
	if err := os.RemoveAll(half); err != nil {
		return err
	}
	if err := os.Mkdir(half, 0o700); err != nil {
		return err
	}
	dir, err := os.Open(half)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	if err := unpackArchive(archive, dir); err != nil {
		return err
	}
	// Nothing here waits for the disk: a sandbox's Pod, and its volume with it,
	// does not outlive a crash of its node.
	return os.Rename(half, staged)
}

// move puts the entries of staged at the volume's root, and gives that the
// owner and mode staged has.
func (p places) move(staged string) error {
	entries, err := os.ReadDir(staged)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.Rename(filepath.Join(staged, entry.Name()), filepath.Join(p.volume, entry.Name())); err != nil {
			return fmt.Errorf("%s changed meanwhile: %w", p.volume, err)
		}
	}
	info, err := os.Stat(staged)
	if err != nil {
		return err
	}
	st := info.Sys().(*syscall.Stat_t)
	return errors.Join(os.Chown(p.volume, int(st.Uid), int(st.Gid)), syscall.Chmod(p.volume, st.Mode&0o7777), os.Remove(staged))
}

// discard removes what a restore left unfinished.
func (p places) discard() error {
	return errors.Join(os.RemoveAll(filepath.Join(p.volume, unpacking)), os.RemoveAll(filepath.Join(p.volume, unpacked)))
}

// mark ends the restore: the marker, whole or not at all, and this Pod's record.
func (p places) mark(says string) error {
	path := filepath.Join(p.volume, marker)
	file, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(says + "\n")
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if says != saysNone {
		if err := os.WriteFile(p.record, nil, 0o644); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(path+".new", path)
}

// runs reports whether a process of the program name runs. The wrapper that
// called us is a shell, whatever its own name is.
func (p places) runs(name string) bool {
	programs, _ := filepath.Glob(filepath.Join(p.proc, "[0-9]*", "exe"))
	for _, program := range programs {
		if target, err := os.Readlink(program); err == nil && strings.HasPrefix(filepath.Base(target), name) {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// retry calls fn until it is not interrupted.
func retry(fn func() error) error {
	for {
		if err := fn(); err != syscall.EINTR {
			return err
		}
	}
}
