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
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// imageUserTimeout bounds the full top-down layer scan when resolving a
	// named user or primary group from an image's /etc/passwd and /etc/group.
	imageUserTimeout = 90 * time.Second
	// maxPasswdFileBytes caps /etc/passwd and /etc/group reads in memory.
	maxPasswdFileBytes = 1 << 20
	// maxImageUserLayerDecompressedBytes caps decompressed tar bytes scanned
	// per layer so a decompression bomb cannot spin operator CPU.
	maxImageUserLayerDecompressedBytes = 4 << 30
)

// maxImageUserDecompressedBytes caps the decompressed bytes one read scans
// across all of an image's layers, at four times the largest compressed image
// bex runs: image layers compress two to three times. A variable so that a test
// can lower it.
var maxImageUserDecompressedBytes = 4 * appv1alpha1.MaxImageCompressedBytes

// errImageUserDecompressed is a layer read stopped at that cap.
var errImageUserDecompressed = errors.New("the image's layers decompress to more than bex reads to find its user; set the image's USER to a numeric uid:gid, which bex resolves without reading layers")

// cappedReader reads r and takes what it reads off left, which the readers of
// one image's layers share. Once more than left was read, it fails.
type cappedReader struct {
	r    io.Reader
	left *int64
}

func (c cappedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	*c.left -= int64(n)
	if *c.left < 0 {
		return n, errImageUserDecompressed
	}
	return n, err
}

// ImageUser is the resolved numeric runtime identity of a container image.
// UID == 0 means the image runs as root and needs no disk mount-root chown.
type ImageUser struct {
	UID int64
	GID int64
}

// UnknownImageUserError reports that the image's configured User string could
// not be resolved from its /etc/passwd or /etc/group (or is out of range).
// Callers fail the deploy closed rather than guessing an owner.
type UnknownImageUserError struct {
	Spec    string
	Missing string
}

func (e *UnknownImageUserError) Error() string {
	if e.Missing != "" && e.Missing != e.Spec {
		return fmt.Sprintf("image user %q: %q not found in /etc/passwd or /etc/group", e.Spec, e.Missing)
	}
	return fmt.Sprintf("image user %q could not be resolved", e.Spec)
}

// ParseDirectImageUser resolves an OCI config User string when no image layer
// read is needed: root ("", "0", "0:*", "root", "root:*") and explicit numeric
// "uid:gid" pairs (such as "1000:0"). resolved is false when /etc/passwd or
// /etc/group from the image is needed (a named user/group or a bare numeric
// non-root UID whose primary GID may be in /etc/passwd).
func ParseDirectImageUser(spec string) (user ImageUser, resolved bool, err error) {
	if spec == "" {
		return ImageUser{}, true, nil
	}
	userPart, groupPart, _ := strings.Cut(spec, ":")
	if userPart == "" || userPart == "0" || userPart == "root" {
		return ImageUser{}, true, nil
	}
	uid, userNumeric, err := parseUserID(userPart, spec)
	if err != nil {
		return ImageUser{}, false, err
	}
	if !userNumeric {
		return ImageUser{}, false, nil
	}
	if groupPart == "" {
		return ImageUser{}, false, nil
	}
	gid, groupNumeric, err := parseUserID(groupPart, spec)
	if err != nil {
		return ImageUser{}, false, err
	}
	if !groupNumeric {
		return ImageUser{}, false, nil
	}
	return ImageUser{UID: uid, GID: gid}, true, nil
}

// ReadImageUser resolves the hosting-platform runtime UID and GID of an image.
// Root images and numeric uid:gid images read only the manifest and config.
// Named users/groups and bare numeric UIDs stream layers top-down in constant
// memory until /etc/passwd (and /etc/group when needed) are resolved. Zstd
// layers stream through decoder; without one, an image that has any is
// ErrNeedsLayerDecoder and none of its layers is read.
func ReadImageUser(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, decoder *LayerDecoder) (ImageUser, error) {
	return readImageUser(ctx, httpClient, registryHost, repo, reference, authorization, hostingPlatform, decoder)
}

func readImageUser(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, platform Platform, decoder *LayerDecoder) (ImageUser, error) {
	_, _, document, session, err := readImageConfigDocumentWithSession(ctx, httpClient, registryHost, repo, reference, authorization, platform)
	if err != nil {
		return ImageUser{}, unusable(err)
	}
	if user, resolved, err := ParseDirectImageUser(document.Config.User); resolved || err != nil {
		return user, err
	}
	userPart, groupPart, _ := strings.Cut(document.Config.User, ":")
	_, userNumeric, err := parseUserID(userPart, document.Config.User)
	if err != nil {
		return ImageUser{}, err
	}
	needPasswd := !userNumeric || groupPart == ""
	needGroup := false
	if groupPart != "" {
		if _, numeric, err := parseUserID(groupPart, document.Config.User); err != nil {
			return ImageUser{}, err
		} else if !numeric {
			needGroup = true
		}
	}
	if decoder == nil && slices.ContainsFunc(document.layers, func(layer layerDescriptor) bool { return layer.MediaType == ociLayerZstdMediaType }) {
		return ImageUser{}, ErrNeedsLayerDecoder
	}
	passwd, group, err := readIdentityFiles(ctx, session, document.layers, decoder, needPasswd, needGroup)
	if err != nil {
		return ImageUser{}, unusable(err)
	}
	return resolveUserFromFiles(document.Config.User, passwd, group)
}

// readIdentityFiles scans layers from top to bottom until every requested
// identity file (etc/passwd and/or etc/group) is found or masked by an OCI
// whiteout.
func readIdentityFiles(ctx context.Context, session *repoSession, layers []layerDescriptor, decoder *LayerDecoder, needPasswd, needGroup bool) (passwd, group []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, imageUserTimeout)
	defer cancel()
	streamClient := *session.client
	streamClient.Timeout = imageUserTimeout
	streamSession := &repoSession{
		client:        &streamClient,
		tokens:        session.tokens,
		base:          session.base,
		authorization: session.authorization,
		bearer:        session.bearer,
	}

	passwdDone := !needPasswd
	groupDone := !needGroup
	var totalCompressed int64
	decompressedLeft := maxImageUserDecompressedBytes

	for i := len(layers) - 1; i >= 0 && (!passwdDone || !groupDone); i-- {
		layer := layers[i]
		if !IsDigest(layer.Digest) || layer.Size < 0 {
			return nil, nil, fmt.Errorf("invalid image layer descriptor %q", layer.Digest)
		}
		if layer.Size == 0 {
			continue
		}
		if totalCompressed > appv1alpha1.MaxImageCompressedBytes-layer.Size {
			return nil, nil, fmt.Errorf("image layer scan exceeds %d bytes", appv1alpha1.MaxImageCompressedBytes)
		}
		totalCompressed += layer.Size

		found, err := scanLayerIdentityFiles(ctx, streamSession, layer, decoder, &decompressedLeft, !passwdDone, !groupDone)
		if errors.Is(err, errLayerZstdWindow) {
			return nil, nil, fmt.Errorf("layer %s: %w; recompress it with gzip, or with zstd at level 20 or lower and without --long, or set the image's USER to a numeric uid:gid, which bex resolves without reading layers", layer.Digest, errLayerZstdWindow)
		}
		if err != nil {
			return nil, nil, err
		}
		if !passwdDone {
			if found.passwdSet {
				passwd, passwdDone = found.passwd, true
			} else if found.passwdDeleted || found.etcOpaque {
				passwdDone = true
			}
		}
		if !groupDone {
			if found.groupSet {
				group, groupDone = found.group, true
			} else if found.groupDeleted || found.etcOpaque {
				groupDone = true
			}
		}
	}
	return passwd, group, nil
}

type layerIdentityResult struct {
	passwd        []byte
	passwdSet     bool
	passwdDeleted bool
	group         []byte
	groupSet      bool
	groupDeleted  bool
	etcOpaque     bool
}

func scanLayerIdentityFiles(ctx context.Context, session *repoSession, layer layerDescriptor, decoder *LayerDecoder, decompressedLeft *int64, wantPasswd, wantGroup bool) (layerIdentityResult, error) {
	resp, err := session.doStream(ctx, http.MethodGet, "blobs/"+layer.Digest)
	if err != nil {
		return layerIdentityResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(answerBody{resp.Body}, layer.Size+1)
	stream, closeDecompressor, err := openLayerTarReader(limited, layer.MediaType, decoder)
	if err != nil {
		return layerIdentityResult{}, fmt.Errorf("open image layer %s: %w", layer.Digest, err)
	}
	defer closeDecompressor()
	tarReader := tar.NewReader(cappedReader{io.LimitReader(stream, maxImageUserLayerDecompressedBytes), decompressedLeft})

	var res layerIdentityResult
	for {
		hdr, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return res, nil
		}
		if err != nil {
			return layerIdentityResult{}, fmt.Errorf("read image layer %s: %w", layer.Digest, err)
		}
		clean := cleanTarPath(hdr.Name)
		switch clean {
		case ".wh.etc", "etc/.wh..wh..opq":
			res.etcOpaque = true
		case "etc/.wh.passwd":
			res.passwdDeleted = true
		case "etc/.wh.group":
			res.groupDeleted = true
		case "etc/passwd":
			if !wantPasswd || hdr.Typeflag != tar.TypeReg {
				continue
			}
			data, err := readBoundedTarFile(tarReader, "etc/passwd")
			if err != nil {
				return layerIdentityResult{}, err
			}
			res.passwd, res.passwdSet = data, true
		case "etc/group":
			if !wantGroup || hdr.Typeflag != tar.TypeReg {
				continue
			}
			data, err := readBoundedTarFile(tarReader, "etc/group")
			if err != nil {
				return layerIdentityResult{}, err
			}
			res.group, res.groupSet = data, true
		}
	}
}

// errLayerZstdWindow is a zstd layer read stopped at a frame whose window is
// over appv1alpha1.MaxLayerZstdWindowBytes.
var errLayerZstdWindow = fmt.Errorf("its zstd window is over %d MiB, the most bex reads", appv1alpha1.MaxLayerZstdWindowBytes>>20)

// ErrNeedsLayerDecoder is what ReadImageUser returns for an image with zstd
// layers when it is given no LayerDecoder.
var ErrNeedsLayerDecoder = errors.New("the image has zstd layers, which only a LayerDecoder reads")

// LayerDecoder reads zstd layers one at a time, all through one window buffer
// of appv1alpha1.MaxLayerZstdWindowBytes. The first layer allocates it, and it
// is kept for the next ones, so neither the number of layers nor the windows
// their frames declare change what reading them holds or allocates. The zero
// value is ready to use, by one read at a time.
type LayerDecoder struct{ dec *zstd.Decoder }

// open reads the zstd stream r one block at a time on the calling goroutine,
// until the returned func ends the read. A frame that declares a window over
// appv1alpha1.MaxLayerZstdWindowBytes, or a single-segment frame whose content
// is larger, fails the read with errLayerZstdWindow.
func (d *LayerDecoder) open(r io.Reader) (io.Reader, func(), error) {
	if d.dec == nil {
		dec, err := newLayerZstdDecoder()
		if err != nil {
			return nil, nil, err
		}
		d.dec = dec
	}
	// As a plain Reader, because Reset decodes a small *bytes.Buffer whole, into
	// memory.
	if err := d.dec.Reset(struct{ io.Reader }{r}); err != nil {
		return nil, nil, err
	}
	return layerZstdReader{d.dec}, func() { _ = d.dec.Reset(nil) }, nil
}

// newLayerZstdDecoder returns a decoder that already holds its largest window:
// it keeps its buffer for every window that fits in it, and it has read an
// empty frame that declares the largest one.
func newLayerZstdDecoder() (*zstd.Decoder, error) {
	exponent := bits.TrailingZeros(appv1alpha1.MaxLayerZstdWindowBytes >> 10) // it counts from 1 KiB
	widest := []byte{
		0x28, 0xb5, 0x2f, 0xfd, // Magic_Number
		0, byte(exponent << 3), // Frame_Header_Descriptor, Window_Descriptor
		1, 0, 0, // the last block, raw and empty
	}
	dec, err := zstd.NewReader(bytes.NewReader(widest),
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderLowmem(true),
		zstd.WithDecoderMaxWindow(appv1alpha1.MaxLayerZstdWindowBytes),
	)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(io.Discard, dec); err != nil {
		return nil, fmt.Errorf("allocate the zstd window: %w", err)
	}
	return dec, nil
}

type layerZstdReader struct{ dec *zstd.Decoder }

func (z layerZstdReader) Read(p []byte) (int, error) {
	n, err := z.dec.Read(p)
	// With one decoder goroutine, both errors come only from a frame's window
	// check: a stream read has no total size limit.
	if errors.Is(err, zstd.ErrWindowSizeExceeded) || errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		err = errLayerZstdWindow
	}
	return n, err
}

func cleanTarPath(name string) string {
	trimmed := strings.TrimLeft(name, "/")
	cleaned := path.Clean(trimmed)
	if cleaned == "." {
		return ""
	}
	return cleaned
}

func readBoundedTarFile(r io.Reader, name string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxPasswdFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s from image layer: %w", name, err)
	}
	if len(data) > maxPasswdFileBytes {
		return nil, fmt.Errorf("%s in image layer exceeds %d bytes", name, maxPasswdFileBytes)
	}
	return data, nil
}

// resolveUserFromFiles resolves spec against /etc/passwd and /etc/group bytes
// following OCI/runc rules.
func resolveUserFromFiles(spec string, passwd, group []byte) (ImageUser, error) {
	if user, resolved, err := ParseDirectImageUser(spec); resolved || err != nil {
		return user, err
	}
	userPart, groupPart, _ := strings.Cut(spec, ":")

	uid, userNumeric, err := parseUserID(userPart, spec)
	if err != nil {
		return ImageUser{}, err
	}
	var primaryGID int64
	if userNumeric {
		if gid, found := lookupPasswdByUID(passwd, uid); found {
			primaryGID = gid
		}
	} else {
		foundUID, foundGID, found := lookupPasswdByName(passwd, userPart)
		if !found {
			return ImageUser{}, &UnknownImageUserError{Spec: spec, Missing: userPart}
		}
		uid, primaryGID = foundUID, foundGID
	}

	if uid == 0 {
		return ImageUser{}, nil
	}

	gid := primaryGID
	if groupPart != "" {
		parsedGID, groupNumeric, err := parseUserID(groupPart, spec)
		if err != nil {
			return ImageUser{}, err
		}
		if groupNumeric {
			gid = parsedGID
		} else {
			foundGID, found := lookupGroupByName(group, groupPart)
			if !found {
				return ImageUser{}, &UnknownImageUserError{Spec: spec, Missing: groupPart}
			}
			gid = foundGID
		}
	}
	return ImageUser{UID: uid, GID: gid}, nil
}

// parseUserID reports whether token is a numeric id (all ASCII digits). A
// negative number or an out-of-range integer returns UnknownImageUserError so
// callers fail closed immediately without scanning layers.
func parseUserID(token, spec string) (id int64, numeric bool, err error) {
	if strings.HasPrefix(token, "-") || strings.HasPrefix(token, "+") {
		return 0, false, &UnknownImageUserError{Spec: spec, Missing: token}
	}
	if !isAllDigits(token) {
		return 0, false, nil
	}
	v, perr := parseValidIDField(token)
	if perr != nil {
		return 0, false, &UnknownImageUserError{Spec: spec, Missing: token}
	}
	return v, true, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func scanColonFile(data []byte, minFields int, match func([]string) bool) {
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < minFields {
			continue
		}
		if match(fields) {
			return
		}
	}
}

func lookupPasswdByName(data []byte, name string) (uid, gid int64, found bool) {
	scanColonFile(data, 4, func(fields []string) bool {
		if fields[0] != name {
			return false
		}
		u, err1 := parseValidIDField(fields[2])
		g, err2 := parseValidIDField(fields[3])
		if err1 != nil || err2 != nil {
			return false
		}
		uid, gid, found = u, g, true
		return true
	})
	return uid, gid, found
}

func lookupPasswdByUID(data []byte, uid int64) (gid int64, found bool) {
	scanColonFile(data, 4, func(fields []string) bool {
		u, err1 := parseValidIDField(fields[2])
		g, err2 := parseValidIDField(fields[3])
		if err1 != nil || err2 != nil || u != uid {
			return false
		}
		gid, found = g, true
		return true
	})
	return gid, found
}

func lookupGroupByName(data []byte, name string) (gid int64, found bool) {
	scanColonFile(data, 3, func(fields []string) bool {
		if fields[0] != name {
			return false
		}
		g, err := parseValidIDField(fields[2])
		if err != nil {
			return false
		}
		gid, found = g, true
		return true
	})
	return gid, found
}

func parseValidIDField(field string) (int64, error) {
	if !isAllDigits(field) {
		return 0, errors.New("non-numeric id")
	}
	v, err := strconv.ParseInt(field, 10, 64)
	if err != nil || v < 0 || v > math.MaxInt32 {
		return 0, errors.New("id out of range")
	}
	return v, nil
}
