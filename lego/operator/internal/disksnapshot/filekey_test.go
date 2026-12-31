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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/credentials"
)

// The header is read with the store's own credentials and only from the start
// of the object, however long that is.
func TestHeaderReadsTheStartOfTheSnapshot(t *testing.T) {
	recipient, identity := newKeypair(t)
	var archive bytes.Buffer
	if err := Backup(tree(t), &archive, recipient); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	for name, ranged := range map[string]bool{"a store that serves ranges": true, "a store that ignores them": false} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("AWS_ACCESS_KEY_ID", "")
			t.Setenv("AWS_SECRET_ACCESS_KEY", "")
			t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/bucket/disks/tea-1/app/a.tar.gz.age" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Range"); got != "bytes=0-65535" {
					t.Errorf("Range = %q", got)
				}
				if auth := r.Header.Get("Authorization"); !strings.Contains(auth, "Credential=store-key/") {
					t.Errorf("Authorization = %q, want the store's credentials", auth)
				}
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
			header, err := store.Header(t.Context(), "tea-1/app/a.tar.gz.age")
			if err != nil {
				t.Fatal(err)
			}
			fileKey, err := OpenHeader(header, identity)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fileKey, fileKeyOf(t, archive.Bytes(), identity)) {
				t.Fatal("the stored header gave another file key")
			}
		})
	}
}

// A key that may list one prefix alone reads "access denied" for an object that
// is not there, and for one it may not read. The listing tells them apart.
func TestHeaderLooksForASnapshotItIsRefused(t *testing.T) {
	const key = "tea-1/app/a.tar.gz.age"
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
			_, err := store.Header(t.Context(), key)
			if err == nil || errors.Is(err, ErrNoSnapshot) != tc.gone {
				t.Fatalf("Header = %v, want no snapshot: %v", err, tc.gone)
			}
		})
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
		if err := Backup(tree(t), &archive, recipient); err != nil {
			t.Fatalf("Backup: %v", err)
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
	if err := Backup(t.TempDir(), &archive, recipient); err != nil {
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
		_, err := OpenHeader(header, identities)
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
