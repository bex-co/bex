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

// The image layer that carries Docker's data: the directory /.bex and one
// file in it, docker.tar.gz (bex, w9-routine/m1196, ADR104 D6 § Docker's data).

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"time"
)

const (
	layerDirName  = ".bex/"
	layerFileName = ".bex/docker.tar.gz"
	// layerHeaderBytes is the directory's tar header and the file's, before the
	// archive; layerEndBytes is the two zero blocks after it.
	layerHeaderBytes = 1024
	layerEndBytes    = 1024
	tarBlockBytes    = 512
)

// minFreeDiskPercent is the share of the node's disk the archive leaves free.
// Below 15% the kubelet of a sandbox node starts to evict (eviction-hard,
// infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml), and others write too.
const minFreeDiskPercent = 18

// dockerLayer is a layer's blob on the node's disk.
type dockerLayer struct {
	file         *os.File // already unlinked: it goes with this process
	size         int64
	digest       string // of the blob and of the uncompressed layer, which are one; hash sets it
	archiveBytes int64
	stats        archiveStats
}

func (l *dockerLayer) Close() { l.file.Close() }

// freeDisk reports a filesystem's free and total bytes. A variable for tests.
var freeDisk = func(file *os.File) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Fstatfs(int(file.Fd()), &st); err != nil {
		return 0, 0, err
	}
	return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize), nil
}

// buildDockerLayer archives the volume under root into a layer's blob in
// scratch. Only the compressed bytes ever reach the node's disk, and the file
// has no name there, so nothing of it outlives this process, however it ends.
func buildDockerLayer(root *os.File, scratch string, bounds archiveBounds) (_ *dockerLayer, err error) {
	file, err := os.CreateTemp(scratch, "docker-layer-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	if err := os.Remove(file.Name()); err != nil {
		return nil, err
	}
	if err := checkFreeDisk(file); err != nil {
		return nil, err
	}
	if _, err := file.Seek(layerHeaderBytes, io.SeekStart); err != nil {
		return nil, err
	}
	out := &diskGuard{file: file, every: bounds.diskEvery}
	members := newGzipMembers(out, bounds.blockBytes, runtime.GOMAXPROCS(0))
	stats, err := archiveVolume(root, members, bounds)
	if closeErr := members.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	header, err := layerHeader(out.written)
	if err != nil {
		return nil, err
	}
	if _, err := file.WriteAt(header, 0); err != nil {
		return nil, err
	}
	layer := &dockerLayer{file: file, size: layerSize(out.written), archiveBytes: out.written, stats: stats}
	if err := file.Truncate(layer.size); err != nil { // the padding and the end are zeros
		return nil, err
	}
	return layer, nil
}

// hash sets the layer's digest. The archive's size comes first in the blob, so
// this can only follow the archive, and it needs no more of the volume.
func (l *dockerLayer) hash() error {
	sum := sha256.New()
	if _, err := io.Copy(sum, io.NewSectionReader(l.file, 0, l.size)); err != nil {
		return err
	}
	l.digest = "sha256:" + hex.EncodeToString(sum.Sum(nil))
	return nil
}

func layerSize(archiveBytes int64) int64 {
	padded := (archiveBytes + tarBlockBytes - 1) / tarBlockBytes * tarBlockBytes
	return layerHeaderBytes + padded + layerEndBytes
}

// layerHeader is what a layer with an archive of size bytes starts with. Its
// names, owners, modes and times are fixed here, so nothing of the tenant's
// reaches the containerd that unpacks the layer.
func layerHeader(size int64) ([]byte, error) {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, header := range []*tar.Header{
		{Typeflag: tar.TypeDir, Name: layerDirName, Mode: 0o700},
		{Typeflag: tar.TypeReg, Name: layerFileName, Mode: 0o600, Size: size},
	} {
		header.Format, header.ModTime = tar.FormatGNU, time.Unix(0, 0)
		if err := tw.WriteHeader(header); err != nil {
			return nil, err
		}
	}
	if out.Len() != layerHeaderBytes {
		return nil, fmt.Errorf("a layer's header is %d bytes, not %d", out.Len(), layerHeaderBytes)
	}
	return out.Bytes(), nil
}

// isDockerLayer reports whether a blob of size bytes that starts with head is
// a layer buildDockerLayer made: these two entries, nothing else. A customer's
// own image can hold such a layer too. Dropping it then drops that one file,
// which is all it can hold.
func isDockerLayer(head []byte, size int64) bool {
	if len(head) != layerHeaderBytes {
		return false
	}
	tr := tar.NewReader(bytes.NewReader(head))
	if _, err := tr.Next(); err != nil {
		return false
	}
	file, err := tr.Next()
	if err != nil || file.Size < 0 || layerSize(file.Size) != size {
		return false
	}
	want, err := layerHeader(file.Size)
	return err == nil && bytes.Equal(head, want)
}

// diskGuard writes to file and stops when the node's disk runs low.
type diskGuard struct {
	file    *os.File
	every   int64
	written int64
	next    int64
}

func (g *diskGuard) Write(p []byte) (int, error) {
	if g.written >= g.next {
		if err := checkFreeDisk(g.file); err != nil {
			return 0, err
		}
		g.next = g.written + g.every
	}
	n, err := g.file.Write(p)
	g.written += int64(n)
	return n, err
}

var errNodeDisk = errors.New("the node has too little free disk to save Docker's data")

func checkFreeDisk(file *os.File) error {
	free, total, err := freeDisk(file)
	if err != nil {
		return err
	}
	if free < total/100*minFreeDiskPercent {
		return fmt.Errorf("%w: %d of %d bytes are free, and %d%% stays free", errNodeDisk, free, total, minFreeDiskPercent)
	}
	return nil
}

// gzipMembers compresses a stream as gzip members of blockBytes each, on
// several CPUs. Any gzip reader reads them as one stream, and where one ends
// depends on the input alone, so the same input gives the same bytes.
type gzipMembers struct {
	block *gzipBlock
	size  int
	work  chan *gzipBlock // to the compressors
	order chan *gzipBlock // the same blocks, to the writer
	free  chan *gzipBlock
	done  chan error // the writer's end
	fail  chan struct{}
	err   error
}

type gzipBlock struct {
	in    []byte
	out   bytes.Buffer
	err   error
	ready chan struct{}
}

func newGzipMembers(w io.Writer, blockBytes, workers int) *gzipMembers {
	blocks := 2*workers + 1
	z := &gzipMembers{
		size: blockBytes,
		work: make(chan *gzipBlock, blocks), order: make(chan *gzipBlock, blocks), free: make(chan *gzipBlock, blocks),
		done: make(chan error, 1), fail: make(chan struct{}),
	}
	for range blocks {
		z.free <- &gzipBlock{in: make([]byte, 0, blockBytes), ready: make(chan struct{}, 1)}
	}
	z.block = <-z.free
	for range workers {
		go func() {
			gz, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed) // the level is valid
			for block := range z.work {
				block.out.Reset()
				gz.Reset(&block.out)
				_, block.err = gz.Write(block.in)
				if err := gz.Close(); block.err == nil {
					block.err = err
				}
				block.ready <- struct{}{}
			}
		}()
	}
	go func() {
		var err error
		for block := range z.order {
			<-block.ready
			if err == nil {
				if err = block.err; err == nil {
					_, err = w.Write(block.out.Bytes())
				}
				if err != nil {
					z.err = err
					close(z.fail)
				}
			}
			block.in = block.in[:0]
			z.free <- block
		}
		z.done <- err
	}()
	return z
}

func (z *gzipMembers) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n := min(len(p), z.size-len(z.block.in))
		z.block.in = append(z.block.in, p[:n]...)
		p, written = p[n:], written+n
		if len(z.block.in) == z.size {
			if err := z.flush(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

func (z *gzipMembers) flush() error {
	select {
	case <-z.fail:
		return z.err
	default:
	}
	z.order <- z.block
	z.work <- z.block
	z.block = <-z.free
	return nil
}

func (z *gzipMembers) Close() error {
	err := z.flush()
	close(z.work)
	close(z.order)
	if writeErr := <-z.done; writeErr != nil {
		return writeErr
	}
	return err
}
