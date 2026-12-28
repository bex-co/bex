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

package registry

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const zstdLayerMediaType = "application/vnd.oci.image.layer.v1.tar+zstd"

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

func zstdLayer(blob []byte) testImageLayer {
	return testImageLayer{mediaType: zstdLayerMediaType, blob: blob, digest: fmt.Sprintf("sha256:%x", sha256.Sum256(blob))}
}

func passwdTar(t *testing.T) []byte {
	t.Helper()
	_, blob, _ := buildTarLayer(t, "tar", map[string]string{"etc/passwd": "app:x:1000:1001::/app:/bin/sh\n"})
	return blob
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

func TestAZstdLayerIsReadUpToTheWindowCap(t *testing.T) {
	payload := passwdTar(t)
	for name, blob := range map[string][]byte{
		"an 8 MiB window":                 zstdFrame(t, 8<<20, payload),
		"a 16 MiB window":                 zstdFrame(t, 16<<20, payload),
		"a 32 MiB window":                 zstdFrame(t, appv1alpha1.MaxLayerZstdWindowBytes, payload),
		"32 MiB of content in one window": zstdSingleSegmentFrame(t, payload, appv1alpha1.MaxLayerZstdWindowBytes),
		"klauspost with a 32 MiB window":  encodedZstd(t, appv1alpha1.MaxLayerZstdWindowBytes, payload),
	} {
		t.Run(name, func(t *testing.T) {
			reg := newFakeUserRegistry(t, "acme/zstd", "zstd", "app", []testImageLayer{zstdLayer(blob)})
			got, err := readImageUser(t.Context(), reg.server.Client(), reg.host, "acme/zstd", "zstd", "", DefaultPlatform)
			if err != nil {
				t.Fatalf("readImageUser: %v", err)
			}
			if want := (ImageUser{UID: 1000, GID: 1001}); got != want {
				t.Fatalf("readImageUser = %+v, want %+v", got, want)
			}
		})
	}
}

func TestAZstdLayerOverTheWindowCapIsRefused(t *testing.T) {
	payload := passwdTar(t)
	for name, blob := range map[string][]byte{
		"a 36 MiB window":                  zstdFrame(t, appv1alpha1.MaxLayerZstdWindowBytes+appv1alpha1.MaxLayerZstdWindowBytes/8, payload),
		"a 512 MiB window":                 zstdFrame(t, 512<<20, payload),
		"512 MiB of content in one window": zstdSingleSegmentFrame(t, payload, 512<<20),
		"a second frame over the cap":      append(zstdFrame(t, 8<<20, payload[:512]), zstdFrame(t, 512<<20, payload[512:])...),
	} {
		t.Run(name, func(t *testing.T) {
			layer := zstdLayer(blob)
			reg := newFakeUserRegistry(t, "acme/zstd", "zstd", "app", []testImageLayer{layer})
			_, err := readImageUser(t.Context(), reg.server.Client(), reg.host, "acme/zstd", "zstd", "", DefaultPlatform)
			if unusable, ok := errors.AsType[*UnusableImageError](err); !ok || unusable.Platform != "" {
				t.Fatalf("err = %#v (%v), want an unusable image", err, err)
			}
			if !errors.Is(err, errLayerZstdWindow) {
				t.Fatalf("err = %v, want the window refusal", err)
			}
			for _, want := range []string{layer.digest, "over 32 MiB", "numeric uid:gid"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err %q does not say %q", err, want)
				}
			}
		})
	}
}

// The base image rebase reads its layers under the same cap.
func TestARebaseReadsZstdLayersUnderTheWindowCap(t *testing.T) {
	payload := passwdTar(t)
	read := func(blob []byte) error {
		r, closeDec, err := openLayerTarReader(bytes.NewReader(blob), ociLayerZstdMediaType)
		if err != nil {
			return err
		}
		defer closeDec()
		tr := tar.NewReader(r)
		for {
			if _, err := tr.Next(); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
	if err := read(zstdFrame(t, appv1alpha1.MaxLayerZstdWindowBytes, payload)); err != nil {
		t.Errorf("a 32 MiB window: %v", err)
	}
	if err := read(zstdFrame(t, 512<<20, payload)); !errors.Is(err, errLayerZstdWindow) {
		t.Errorf("a 512 MiB window: err = %v, want the window refusal", err)
	}
}
