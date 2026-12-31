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

package disksnapshot

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// Every snapshot is encrypted with a file key of its own, which age wraps for
// the recipient in the header at the start of the stream. Opening that header
// is all the private key is needed for: whoever holds the private key opens it
// (Store.Header, OpenHeader) and gives a restore the file key alone, which
// decrypts that one snapshot and no other.

// The environment a restore Job reads its snapshot's key and file key from.
const (
	SnapshotKeyEnv = "BEX_DISK_SNAPSHOT_KEY"
	FileKeyEnv     = "AGE_FILE_KEY"
)

// ErrNoSnapshot is Header's answer for an object that is not there or is no
// snapshot. Asking again changes nothing, unlike after any other error.
var ErrNoSnapshot = errors.New("no snapshot")

const (
	// fileKeySize is the size of an age file key.
	fileKeySize = 16
	// maxHeaderSize bounds what Header reads. The header of a snapshot, which
	// has one recipient, is a few hundred bytes.
	maxHeaderSize = 64 << 10
)

// Header reads the age header at the start of the snapshot at key.
func (s Store) Header(ctx context.Context, key string) ([]byte, error) {
	client, err := s.client(ctx)
	if err != nil {
		return nil, err
	}
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(s.join(key)),
		Range:  aws.String(fmt.Sprintf("bytes=0-%d", maxHeaderSize-1)),
	})
	if _, missing := errors.AsType[*types.NoSuchKey](err); missing || s.hidesAbsent(ctx, key, err) {
		return nil, fmt.Errorf("%w at %s", ErrNoSnapshot, key)
	}
	if err != nil {
		return nil, fmt.Errorf("get the header of %s: %w", key, err)
	}
	defer func() { _ = out.Body.Close() }()
	// A server that ignores the range sends the whole object.
	start, err := io.ReadAll(io.LimitReader(out.Body, maxHeaderSize))
	if err != nil {
		return nil, fmt.Errorf("read the header of %s: %w", key, err)
	}
	header, err := age.ExtractHeader(bytes.NewReader(start))
	if err != nil {
		return nil, fmt.Errorf("%w at %s: %w", ErrNoSnapshot, key, err)
	}
	return header, nil
}

// hidesAbsent reports whether err, the refusal of a read of key, stands for an
// object that is not there. S3 says so only to a key that may list the whole
// bucket, and a workspace's own key may list its own prefix alone, so the
// object is looked for there. A store that refuses the listing too, as it does
// a key it does not know yet, has not said anything about the object.
func (s Store) hidesAbsent(ctx context.Context, key string, err error) bool {
	if refusal, ok := errors.AsType[smithy.APIError](err); !ok || refusal.ErrorCode() != "AccessDenied" {
		return false
	}
	found, err := s.List(ctx, key)
	return err == nil && !slices.ContainsFunc(found, func(o Object) bool { return o.Key == key })
}

// OpenHeader returns the file key a snapshot's header holds, opened with
// whichever of identities (an age identity file: one private key a line) the
// snapshot was encrypted to. More than one is how snapshots from before a key
// rotation still open. An error never quotes an identity.
func OpenHeader(header []byte, identities string) ([]byte, error) {
	keys, err := age.ParseIdentities(strings.NewReader(strings.TrimSpace(identities)))
	if err != nil {
		return nil, fmt.Errorf("the age private key is malformed")
	}
	fileKey, err := age.DecryptHeader(header, keys...)
	if err != nil {
		return nil, fmt.Errorf("open the snapshot's header: %w", err)
	}
	return fileKey, nil
}

// EncodeFileKey is how a file key travels in a Secret and an environment.
func EncodeFileKey(fileKey []byte) string { return base64.StdEncoding.EncodeToString(fileKey) }

// DecodeFileKey reads what EncodeFileKey wrote. An error never quotes it.
func DecodeFileKey(encoded string) ([]byte, error) {
	fileKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(fileKey) != fileKeySize {
		return nil, fmt.Errorf("the snapshot's file key is malformed")
	}
	return fileKey, nil
}

// CheckKey confines a restore to an object under the disk's own prefix. An
// object store takes a key literally, so a ".." segment cannot climb out of
// the prefix there; it is refused anyway, with the empty and "." segments, so
// the check does not depend on that and a key is never something other than it
// looks.
func CheckKey(key, prefix string) error {
	if !strings.HasPrefix(key, prefix) {
		return fmt.Errorf("snapshot %q does not belong to this disk", key)
	}
	rest := strings.TrimPrefix(key, prefix)
	if rest == "" {
		return fmt.Errorf("snapshot key %q names no snapshot under this disk", key)
	}
	for segment := range strings.SplitSeq(rest, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("snapshot key %q has an empty, \".\" or \"..\" path segment", key)
		}
	}
	return nil
}
