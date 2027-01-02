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
	"time"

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

// bindingStanza is the type of the header stanza that names the object a
// snapshot was written as, and with it the workspace and the disk it is of: its
// one argument is the object's key. The header is authenticated with the file
// key, so the name stays as it was written, and an age reader skips a stanza of
// a type it does not know.
const bindingStanza = "bex.co/disk-snapshot"

// boundRecipient wraps a file key for its recipient and names key beside it.
type boundRecipient struct {
	age.Recipient
	key string
}

func (r boundRecipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	stanzas, err := r.Recipient.Wrap(fileKey)
	if err != nil {
		return nil, err
	}
	return append(stanzas, &age.Stanza{Type: bindingStanza, Args: []string{r.key}}), nil
}

// headerReader opens a header with the first of identities that can, and keeps
// what age does not return: which one that was, and the header's stanzas.
type headerReader struct {
	identities []age.Identity
	opener     int
	stanzas    []*age.Stanza
}

func (r *headerReader) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	r.stanzas = stanzas
	for i, identity := range r.identities {
		fileKey, err := identity.Unwrap(stanzas)
		if errors.Is(err, age.ErrIncorrectIdentity) {
			continue
		}
		r.opener = i
		return fileKey, err
	}
	return nil, age.ErrIncorrectIdentity
}

// Header reads the age header at the start of the snapshot at key, and when the
// store says the object was last written: the zero time if it does not.
func (s Store) Header(ctx context.Context, key string) ([]byte, time.Time, error) {
	client, err := s.client(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(s.join(key)),
		Range:  aws.String(fmt.Sprintf("bytes=0-%d", maxHeaderSize-1)),
	})
	if _, missing := errors.AsType[*types.NoSuchKey](err); missing || s.hidesAbsent(ctx, key, err) {
		return nil, time.Time{}, fmt.Errorf("%w at %s", ErrNoSnapshot, key)
	}
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("get the header of %s: %w", key, err)
	}
	defer func() { _ = out.Body.Close() }()
	// A server that ignores the range sends the whole object.
	start, err := io.ReadAll(io.LimitReader(out.Body, maxHeaderSize))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read the header of %s: %w", key, err)
	}
	header, err := age.ExtractHeader(bytes.NewReader(start))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w at %s: %w", ErrNoSnapshot, key, err)
	}
	return header, aws.ToTime(out.LastModified), nil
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

// OpenedHeader is what a snapshot's header says once a private key opened it.
type OpenedHeader struct {
	// FileKey decrypts that snapshot and no other.
	FileKey []byte
	// Bound reports that the header names the object it was opened as. One that
	// names none is from before snapshots did.
	Bound bool
	// NewestKey reports that the first of the private keys opened it.
	NewestKey bool
}

// OpenHeader opens the header of the snapshot at key with whichever of
// identities (an age identity file: one private key a line, newest first) the
// snapshot was encrypted to. More than one is how snapshots from before a key
// rotation still open. A header that names another object is refused: a snapshot
// restores to the disk it was made from alone. An error never quotes an
// identity.
func OpenHeader(header []byte, identities, key string) (OpenedHeader, error) {
	keys, err := age.ParseIdentities(strings.NewReader(strings.TrimSpace(identities)))
	if err != nil {
		return OpenedHeader{}, fmt.Errorf("the age private key is malformed")
	}
	reader := &headerReader{identities: keys}
	fileKey, err := age.DecryptHeader(header, reader)
	if err != nil {
		return OpenedHeader{}, fmt.Errorf("open the snapshot's header: %w", err)
	}
	// Read only now that the header is authenticated.
	opened := OpenedHeader{FileKey: fileKey, NewestKey: reader.opener == 0}
	for _, stanza := range reader.stanzas {
		if stanza.Type != bindingStanza {
			continue
		}
		if opened.Bound || !slices.Equal(stanza.Args, []string{key}) {
			return OpenedHeader{}, fmt.Errorf("the snapshot at %s was not written there", key)
		}
		opened.Bound = true
	}
	return opened, nil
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
