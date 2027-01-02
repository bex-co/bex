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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

// The header is read with the store's own credentials and only from the start
// of the object, however long that is, and comes with the time the store wrote
// the object.
func TestHeaderReadsTheStartOfTheSnapshot(t *testing.T) {
	written := time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC)
	recipient, identity := newKeypair(t)
	var archive bytes.Buffer
	if err := Backup(tree(t), &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	for name, ranged := range map[string]bool{"a store that serves ranges": true, "a store that ignores them": false} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("AWS_ACCESS_KEY_ID", "")
			t.Setenv("AWS_SECRET_ACCESS_KEY", "")
			t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/bucket/disks/"+testKey {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Range"); got != "bytes=0-65535" {
					t.Errorf("Range = %q", got)
				}
				if auth := r.Header.Get("Authorization"); !strings.Contains(auth, "Credential=store-key/") {
					t.Errorf("Authorization = %q, want the store's credentials", auth)
				}
				w.Header().Set("Last-Modified", written.Format(http.TimeFormat))
				body := archive.Bytes()
				if ranged {
					body = body[:maxHeaderSize]
					w.WriteHeader(http.StatusPartialContent)
				}
				_, _ = w.Write(body)
			}))
			defer server.Close()
			store := Store{Endpoint: server.URL, Bucket: "bucket", Prefix: "disks",
				Credentials: credentials.NewStaticCredentialsProvider("store-key", "store-secret", "")}
			header, at, err := store.Header(t.Context(), testKey)
			if err != nil {
				t.Fatal(err)
			}
			if !at.Equal(written) {
				t.Errorf("written at %s, want %s", at, written)
			}
			opened, err := OpenHeader(header, identity, testKey)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(opened.FileKey, fileKeyOf(t, archive.Bytes(), identity)) {
				t.Fatal("the stored header gave another file key")
			}
		})
	}
}

// A key that may list one prefix alone reads "access denied" for an object that
// is not there, and for one it may not read. The listing tells them apart.
func TestHeaderLooksForASnapshotItIsRefused(t *testing.T) {
	const key = testKey
	for name, tc := range map[string]struct {
		listed []string // nil: the listing is refused too
		gone   bool
	}{
		"gone":                         {listed: []string{}, gone: true},
		"gone, beside a longer name":   {listed: []string{key + SnapshotSuffix}, gone: true},
		"there, but not to be read":    {listed: []string{key}},
		"by a store that says nothing": {},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !r.URL.Query().Has("list-type") || tc.listed == nil {
					http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
					return
				}
				if prefix := r.URL.Query().Get("prefix"); prefix != "disks/"+key {
					t.Errorf("listed %q", prefix)
				}
				_, _ = fmt.Fprint(w, "<ListBucketResult>")
				for _, object := range tc.listed {
					_, _ = fmt.Fprintf(w, "<Contents><Key>disks/%s</Key></Contents>", object)
				}
				_, _ = fmt.Fprint(w, "</ListBucketResult>")
			}))
			defer server.Close()
			store := Store{Endpoint: server.URL, Bucket: "bucket", Prefix: "disks",
				Credentials: credentials.NewStaticCredentialsProvider("store-key", "store-secret", "")}
			_, _, err := store.Header(t.Context(), key)
			if err == nil || errors.Is(err, ErrNoSnapshot) != tc.gone {
				t.Fatalf("Header = %v, want no snapshot: %v", err, tc.gone)
			}
		})
	}
}

// headerFor is the header of a snapshot encrypted to recipient.
func headerFor(t *testing.T, recipient age.Recipient) []byte {
	t.Helper()
	var archive bytes.Buffer
	encrypted, err := age.Encrypt(&archive, recipient)
	if err != nil {
		t.Fatal(err)
	}
	if err := encrypted.Close(); err != nil {
		t.Fatal(err)
	}
	header, err := headerOf(archive.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return header
}

// A snapshot names the object it was written as, and opens as that one alone:
// not as another workspace's, another disk's or another night's.
func TestASnapshotOpensOnlyAsTheObjectItWasWrittenAs(t *testing.T) {
	recipient, identity := newKeypair(t)
	var archive bytes.Buffer
	if err := Backup(t.TempDir(), &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	header, err := headerOf(archive.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := OpenHeader(header, identity, testKey); err != nil || !opened.Bound {
		t.Fatalf("at its own key: bound = %v, %v", opened.Bound, err)
	}
	for _, key := range []string{"tea-2/app/a.tar.gz.age", "tea-1/api/a.tar.gz.age", "tea-1/app/b.tar.gz.age", ""} {
		if opened, err := OpenHeader(header, identity, key); err == nil || opened.FileKey != nil {
			t.Errorf("opened as %q: %v", key, err)
		}
	}
}

// What a header names is what the backup wrote: a header that was changed since
// does not open at all, whatever it says now.
func TestAChangedHeaderDoesNotOpen(t *testing.T) {
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	const other = "tea-1/api/a.tar.gz.age"
	header := string(headerFor(t, boundRecipient{Recipient: key.Recipient(), key: testKey}))
	line := "-> " + bindingStanza + " " + testKey + "\n\n"
	if strings.Count(header, line) != 1 {
		t.Fatalf("the header does not hold %q once:\n%s", line, header)
	}
	otherLine := strings.Replace(line, testKey, other, 1)
	for name, changed := range map[string]string{
		"another name": strings.Replace(header, line, otherLine, 1),
		"no name":      strings.Replace(header, line, "", 1),
		"a second one": strings.Replace(header, line, line+otherLine, 1),
	} {
		for _, at := range []string{testKey, other} {
			if _, err := OpenHeader([]byte(changed), key.String(), at); err == nil || !strings.Contains(err.Error(), "bad header MAC") {
				t.Errorf("%s, opened as %s: %v, want a header that is not authentic", name, at, err)
			}
		}
	}
}

// One name is a name: an authentic header that holds two, or an unreadable one,
// does not open, and one that holds none says so.
func TestOpenHeaderReadsExactlyOneName(t *testing.T) {
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	once := boundRecipient{Recipient: key.Recipient(), key: testKey}
	for name, recipient := range map[string]age.Recipient{
		"the same twice": boundRecipient{Recipient: once, key: testKey},
		"another first":  boundRecipient{Recipient: boundRecipient{Recipient: key.Recipient(), key: "tea-1/api/a.tar.gz.age"}, key: testKey},
		"another second": boundRecipient{Recipient: once, key: "tea-1/api/a.tar.gz.age"},
		"no argument":    stanzaRecipient{key.Recipient(), age.Stanza{Type: bindingStanza}},
		"two arguments":  stanzaRecipient{key.Recipient(), age.Stanza{Type: bindingStanza, Args: []string{testKey, testKey}}},
	} {
		if opened, err := OpenHeader(headerFor(t, recipient), key.String(), testKey); err == nil || opened.FileKey != nil {
			t.Errorf("%s: opened", name)
		}
	}
	for name, recipient := range map[string]age.Recipient{
		"no name":                  key.Recipient(),
		"another program's stanza": stanzaRecipient{key.Recipient(), age.Stanza{Type: "example.com/other", Args: []string{testKey}}},
	} {
		if opened, err := OpenHeader(headerFor(t, recipient), key.String(), testKey); err != nil || opened.Bound || len(opened.FileKey) != fileKeySize {
			t.Errorf("%s: bound = %v with a %d-byte key, %v", name, opened.Bound, len(opened.FileKey), err)
		}
	}
}

// stanzaRecipient adds stanza beside its recipient's own.
type stanzaRecipient struct {
	age.Recipient
	stanza age.Stanza
}

func (r stanzaRecipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	stanzas, err := r.Recipient.Wrap(fileKey)
	return append(stanzas, &r.stanza), err
}

// The name costs no compatibility: an age reader that does not know it, the
// stock CLI or an operator from before it, opens the snapshot with the private
// key alone.
func TestAnyAgeReaderOpensASnapshotThatNamesItsObject(t *testing.T) {
	recipient, identity := newKeypair(t)
	var archive bytes.Buffer
	if err := Backup(tree(t), &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	private, err := age.ParseX25519Identity(identity)
	if err != nil {
		t.Fatal(err)
	}
	header, err := headerOf(archive.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if fileKey, err := age.DecryptHeader(header, private); err != nil || !bytes.Equal(fileKey, fileKeyOf(t, archive.Bytes(), identity)) {
		t.Errorf("age.DecryptHeader: %v, or another file key", err)
	}
	plain, err := age.Decrypt(bytes.NewReader(archive.Bytes()), private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, plain); err != nil {
		t.Errorf("age.Decrypt: %v", err)
	}
}

// After a rotation the private key is kept beside its successor until the last
// snapshot made for it is gone, so either has to open what was made for it.
func TestOpenHeaderTriesEveryPrivateKeyItIsGiven(t *testing.T) {
	oldRecipient, oldIdentity := newKeypair(t)
	newRecipient, newIdentity := newKeypair(t)
	both := "# current\n" + newIdentity + "\n# before the rotation\n" + oldIdentity + "\n"
	for name, recipient := range map[string]string{"old": oldRecipient, "new": newRecipient} {
		var archive bytes.Buffer
		if err := Backup(tree(t), &archive, recipient, testKey); err != nil {
			t.Fatalf("Backup: %v", err)
		}
		header, err := headerOf(archive.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if opened, err := OpenHeader(header, both, testKey); err != nil || opened.NewestKey != (name == "new") {
			t.Errorf("a snapshot made for the %s key: newest = %v, %v", name, opened.NewestKey, err)
		}
		volume := t.TempDir()
		if err := Restore(volume, bytes.NewReader(archive.Bytes()), fileKeyOf(t, archive.Bytes(), both)); err != nil {
			t.Errorf("a snapshot made for the %s key: %v", name, err)
		}
	}
}

func TestOpenHeaderErrorsNeverQuoteThePrivateKey(t *testing.T) {
	recipient, identity := newKeypair(t)
	var archive bytes.Buffer
	if err := Backup(t.TempDir(), &archive, recipient, testKey); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	header, err := headerOf(archive.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	_, other := newKeypair(t)
	for name, identities := range map[string]string{
		"another key": other, "damaged": identity[:len(identity)-1], "two on a line": identity + " " + other, "none": "",
	} {
		_, err := OpenHeader(header, identities, testKey)
		if err == nil {
			t.Errorf("%s: opened", name)
			continue
		}
		for _, secret := range []string{identity[20:40], other[20:40]} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error quotes a private key", name)
			}
		}
	}
}

func TestFileKeySurvivesItsEncoding(t *testing.T) {
	fileKey := []byte("0123456789abcdef")
	got, err := DecodeFileKey(EncodeFileKey(fileKey) + "\n")
	if err != nil || !bytes.Equal(got, fileKey) {
		t.Fatalf("DecodeFileKey = %q, %v", got, err)
	}
	for _, bad := range []string{"", "%%%", EncodeFileKey(fileKey[:15]), EncodeFileKey(append(fileKey, 'x'))} {
		if _, err := DecodeFileKey(bad); err == nil {
			t.Errorf("DecodeFileKey(%q) accepted", bad)
		}
	}
}

// A restore's key arrives with an API request. It must name an object
// under this disk's own prefix and nothing that climbs out of it: an object
// store takes a key literally, so "..", an empty or a "." segment is never
// meant, and is refused rather than passed on.
func TestCheckKeyConfinesARestoreToTheDisksPrefix(t *testing.T) {
	const prefix = "tea-1/disk-a/"
	for _, test := range []struct {
		key  string
		want string // substring of the error; empty means accepted
	}{
		{prefix + "2026-11-14T10:00:00Z.tar.gz.age", ""},
		{prefix + "nested/2026-11-14T10:00:00Z.tar.gz.age", ""},
		{"tea-1/disk-b/2026-11-14T10:00:00Z.tar.gz.age", "does not belong"},
		{"tea-1/disk-a", "does not belong"},
		{prefix, "names no snapshot"},
		{prefix + "../disk-b/x.tar.gz.age", "path segment"},
		{prefix + "a/../../disk-b/x.tar.gz.age", "path segment"},
		{prefix + "./x.tar.gz.age", "path segment"},
		{prefix + "a//x.tar.gz.age", "path segment"},
		{prefix + "..", "path segment"},
	} {
		err := CheckKey(test.key, prefix)
		switch {
		case test.want == "" && err != nil:
			t.Errorf("%q refused: %v", test.key, err)
		case test.want != "" && err == nil:
			t.Errorf("%q accepted, want an error mentioning %q", test.key, test.want)
		case test.want != "" && !strings.Contains(err.Error(), test.want):
			t.Errorf("%q: error %q does not mention %q", test.key, err, test.want)
		}
	}
}
