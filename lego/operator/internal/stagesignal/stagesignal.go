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

// Package stagesignal is how the steps of a static site's publish pod learn
// that the staging step beside them has staged the site (w37/m1147,
// docs/ADR029-static-sites.md § The store step).
//
// The staging step runs beside them, not before them: the kubelet starts a
// pod's next step only once it has noticed the one before it end, about a
// second later. It runs the tenant's image, whose shell may be any POSIX
// sh, so it can neither take a lock nor run a bex binary. Each step that
// waits makes a FIFO of its own (Await). The staging step's script opens
// every one for writing before anything else, writes Started, stages the
// site, and writes Staged once the copy succeeded (Open, Done). The kernel
// closes the FIFOs however the staging step ends, killed included, so a
// step that reads the FIFO's end without Staged knows the site was not
// staged, and stores and encodes nothing.
package stagesignal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// Started is what the staging step writes once it holds the FIFO open.
	// It outlives the step in the FIFO, so a step that ends between two
	// reads still reads as one that started.
	Started = 's'
	// Staged is what it writes once the site is staged in full.
	Staged = 'k'
	// NotStagedExit is the exit status of a step that waited for the site
	// and did not get it. publish.failedContainerDetail looks past it to
	// the staging step's own failure. No tool the steps run exits with it.
	NotStagedExit = 4
	// StartWait bounds the wait for the staging step to open the FIFO. The
	// kubelet starts the staging step before the steps that wait for it, so
	// it is running by then unless its image could not be pulled.
	StartWait = time.Minute
)

var (
	// ErrNotStaged is a staging step that ended without staging the site.
	ErrNotStaged = errors.New("the staging step ended without staging the site")
	// ErrNotStarted is a staging step that did not open the FIFO in time.
	ErrNotStarted = errors.New("the staging step did not start")
)

// poll is how often Await reads a FIFO with nothing new in it.
const poll = 10 * time.Millisecond

// Await makes a FIFO at path and returns nil once the staging step has
// written Staged to it. It returns ErrNotStaged once the step has closed
// the FIFO without it, and ErrNotStarted if no step opened it within start.
// The FIFO's directory is a volume of the pod's alone, writable by every
// step of it.
func Await(ctx context.Context, path string, start time.Duration) error {
	fd, err := makeFIFO(path)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	return wait(ctx, fd, start)
}

// makeFIFO makes the FIFO under a name of its own, opens it for reading
// without waiting for a writer, and only then names it path: the staging
// step waits for path to be a FIFO, and the descriptor stays the FIFO this
// made whatever takes its name later. The staging step runs as the user
// its image names, so any user may open it for writing.
func makeFIFO(path string) (int, error) {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := syscall.Mkfifo(tmp, 0o600); err != nil {
		return -1, fmt.Errorf("make %s: %w", path, err)
	}
	fd, err := syscall.Open(tmp, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err == nil {
		// Mkfifo's mode passes through the umask; this one does not.
		err = syscall.Fchmod(fd, 0o622)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		_ = os.Remove(tmp)
		return -1, fmt.Errorf("make %s: %w", path, err)
	}
	return fd, nil
}

// wait reads fd, a FIFO opened for reading without blocking, until it holds
// Staged or its writer has gone. A read finds nothing and no error while no
// writer holds the FIFO, before the staging step opened it as after it
// closed it; any byte, or a writer holding it with nothing to read, tells
// the two apart.
func wait(ctx context.Context, fd int, start time.Duration) error {
	notStarted := time.Now().Add(start)
	opened := false
	var buf [64]byte
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		n, err := syscall.Read(fd, buf[:])
		switch {
		case n > 0:
			if bytes.IndexByte(buf[:n], Staged) >= 0 {
				return nil
			}
			opened = true
			continue
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EAGAIN):
			opened = true
		case err != nil:
			return fmt.Errorf("read the staging step's signal: %w", err)
		case opened:
			return ErrNotStaged
		case time.Now().After(notStarted):
			return fmt.Errorf("%w within %s", ErrNotStarted, start)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// firstFD is the descriptor Open gives the first FIFO, past the standard
// three; a POSIX shell redirects descriptors up to 9.
const firstFD = 3

// Open is the staging script's opening lines: wait for each FIFO, which
// the steps beside it make as they start, open it on a descriptor of its
// own and write Started to it. The paths are the operator's own constants,
// never the tenant's, and hold no character the shell would read.
//
// A shell whose sleep takes no fraction sleeps a second instead.
func Open(fifos []string) string {
	if len(fifos) > 9-firstFD+1 {
		panic("stagesignal: too many FIFOs for a POSIX shell's descriptors")
	}
	var b strings.Builder
	b.WriteString("for bex_fifo in " + strings.Join(fifos, " ") + "; do\n")
	b.WriteString("  while [ ! -p \"$bex_fifo\" ]; do sleep 0.01 2>/dev/null || sleep 1; done\n")
	b.WriteString("done\n")
	b.WriteString("exec")
	for i, fifo := range fifos {
		b.WriteString(" " + strconv.Itoa(firstFD+i) + ">" + fifo)
	}
	b.WriteString("\n")
	b.WriteString(write(len(fifos), Started))
	return b.String()
}

// Done is the staging script's closing line, once the site is staged:
// write Staged to each of n FIFOs Open opened.
func Done(n int) string {
	return write(n, Staged)
}

func write(n int, signal byte) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString("printf " + string(signal) + " >&" + strconv.Itoa(firstFD+i))
	}
	b.WriteString("\n")
	return b.String()
}
