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

package sandbox

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/klauspost/compress/zstd"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const zstdMaxBlock = 128 << 10

// zstdFrame is one zstd frame whose header declares window, holding payload in
// raw blocks.
func zstdFrame(t *testing.T, window uint64, payload []byte) []byte {
	t.Helper()
	frame := []byte{0x28, 0xb5, 0x2f, 0xfd, 0, zstdWindowDescriptor(t, window)}
	return appendZstdBlocks(frame, payload, 0)
}

// zstdSingleSegmentFrame is one zstd frame that declares no window but its
// content size, size, which a reader takes as the window instead: payload in
// raw blocks, then zeros up to size in RLE blocks.
func zstdSingleSegmentFrame(t *testing.T, payload []byte, size uint32) []byte {
	t.Helper()
	// Single_Segment_flag, with a 4-byte Frame_Content_Size.
	frame := binary.LittleEndian.AppendUint32([]byte{0x28, 0xb5, 0x2f, 0xfd, 2<<6 | 1<<5}, size)
	return appendZstdBlocks(frame, payload, int(size)-len(payload))
}

func appendZstdBlocks(frame, raw []byte, zeros int) []byte {
	block := func(kind, size int, last bool, content ...byte) {
		header := size<<3 | kind<<1
		if last {
			header |= 1
		}
		frame = append(frame, byte(header), byte(header>>8), byte(header>>16))
		frame = append(frame, content...)
	}
	for {
		chunk := raw[:min(len(raw), zstdMaxBlock)]
		raw = raw[len(chunk):]
		if len(raw) == 0 && zeros == 0 {
			block(0, len(chunk), true, chunk...)
			return frame
		}
		block(0, len(chunk), false, chunk...)
		if len(raw) == 0 {
			break
		}
	}
	for zeros > 0 {
		n := min(zeros, zstdMaxBlock)
		zeros -= n
		block(1, n, zeros == 0, 0)
	}
	return frame
}

// zstdWindowDescriptor is the Window_Descriptor byte that declares window.
func zstdWindowDescriptor(t *testing.T, window uint64) byte {
	t.Helper()
	for exponent := range uint64(32) {
		base := uint64(1) << (10 + exponent)
		for mantissa := range uint64(8) {
			if base+base/8*mantissa == window {
				return byte(exponent<<3 | mantissa)
			}
		}
	}
	t.Fatalf("no Window_Descriptor declares %d bytes", window)
	return 0
}

// encodedZstd is payload as klauspost/compress writes it with window.
func encodedZstd(t *testing.T, window int, payload []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	zw, err := zstd.NewWriter(&out, zstd.WithWindowSize(window))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// bootToolsTar is bootToolsLayer's tar, uncompressed.
func bootToolsTar(t *testing.T) []byte {
	t.Helper()
	rc, err := bootToolsLayer(t).Uncompressed()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheCheckReadsALayerAsItIsStored(t *testing.T) {
	raw := bootToolsTar(t)
	window := uint64(appv1alpha1.MaxLayerZstdWindowBytes)
	for name, layer := range map[string]v1.Layer{
		"gzip":                                 bootToolsLayer(t),
		"a plain tar":                          static.NewLayer(raw, types.OCIUncompressedLayer),
		"zstd with an 8 MiB window":            static.NewLayer(zstdFrame(t, 8<<20, raw), types.OCILayerZStd),
		"zstd with a 32 MiB window":            static.NewLayer(zstdFrame(t, window, raw), types.OCILayerZStd),
		"zstd with 32 MiB of content":          static.NewLayer(zstdSingleSegmentFrame(t, raw, uint32(window)), types.OCILayerZStd),
		"klauspost zstd with a 32 MiB window":  static.NewLayer(encodedZstd(t, int(window), raw), types.OCILayerZStd),
		"zstd stored under a gzip media type":  static.NewLayer(zstdFrame(t, 8<<20, raw), types.DockerLayer),
		"a plain tar under a zstd media type":  static.NewLayer(raw, types.OCILayerZStd),
		"klauspost zstd split into two frames": static.NewLayer(append(encodedZstd(t, 8<<20, raw[:1024]), encodedZstd(t, 8<<20, raw[1024:])...), types.OCILayerZStd),
	} {
		t.Run(name, func(t *testing.T) {
			missing, err := missingBootTools(context.Background(), imageOf(t, layer), defaultSearchPath, defaultInspectLimits(defaultImportStorageBytes))
			if err != nil || len(missing) != 0 {
				t.Fatalf("missingBootTools = %v, %v; want every tool found", missing, err)
			}
		})
	}
}

func TestTheCheckRefusesAZstdLayerOverTheWindowCap(t *testing.T) {
	raw := bootToolsTar(t)
	window := uint64(appv1alpha1.MaxLayerZstdWindowBytes)
	for name, blob := range map[string][]byte{
		"a 36 MiB window":                         zstdFrame(t, window+window/8, raw),
		"a 512 MiB window":                        zstdFrame(t, 512<<20, raw),
		"512 MiB of content":                      zstdSingleSegmentFrame(t, raw, 512<<20),
		"a second frame over the cap":             append(zstdFrame(t, 8<<20, raw[:1024]), zstdFrame(t, 512<<20, raw[1024:])...),
		"a frame over the cap after the tar ends": append(zstdFrame(t, 8<<20, raw), zstdFrame(t, 512<<20, make([]byte, 1024))...),
	} {
		t.Run(name, func(t *testing.T) {
			layer := static.NewLayer(blob, types.OCILayerZStd)
			digest, err := layer.Digest()
			if err != nil {
				t.Fatal(err)
			}
			_, err = readFiles(context.Background(), imageOf(t, layer), defaultInspectLimits(defaultImportStorageBytes))
			var refused *buildFailure
			if !errors.As(err, &refused) || refused.code != buildFailedInvalid {
				t.Fatalf("readFiles err = %v, want %s", err, buildFailedInvalid)
			}
			for _, want := range []string{"read image tar: ", digest.String(), "zstd window is over 32 MiB", "recompress the layer"} {
				if !strings.Contains(refused.reason, want) {
					t.Errorf("reason %q does not say %q", refused.reason, want)
				}
			}
		})
	}
}

// An import whose layer's zstd window is over the cap fails its build as
// invalid_image, as a layer that is not a tar does.
func TestAnImportWithAZstdLayerOverTheWindowCapIsInvalid(t *testing.T) {
	f := newImageFixture(t)
	ref := hostOf(f.source) + "/acme/wide-window:1"
	layer := static.NewLayer(zstdFrame(t, 512<<20, bootToolsTar(t)), types.OCILayerZStd)
	pushTo(t, ref, imageOf(t, layer))

	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"wide-window","sourceImage":%q}`, ref)).ID)
	if b.Status != store.SandboxBuildFailed || deref(b.FailureCode) != buildFailedInvalid {
		t.Fatalf("build = %+v (code %v, reason %v), want failed %s", b, deref(b.FailureCode), deref(b.FailureReason), buildFailedInvalid)
	}
	if reason := deref(b.FailureReason); !strings.Contains(reason, "read image tar: ") || !strings.Contains(reason, "zstd window is over 32 MiB") {
		t.Errorf("failureReason %q does not name the window", reason)
	}
}
