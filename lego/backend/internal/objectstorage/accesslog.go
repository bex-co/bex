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

package objectstorage

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/smithy-go/encoding/httpbinding"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// accessLogTime is how an access log writes a request's time.
const accessLogTime = "02/Jan/2006:15:04:05 -0700"

// signedURLClockSkew is how far the log's clock may be from the one that signed
// a URL before the request falls outside the URL's life.
const signedURLClockSkew = 5 * time.Minute

// accessRecord is what one line of an access log says that a download is
// counted by.
type accessRecord struct {
	requestID string
	at        time.Time
	// target is the request's path and query as the client sent them.
	target string
	status int
	// sent is the bytes of the answer; size the object's, -1 when not said.
	sent, size int64
}

// parseAccessRecord reads one line in the S3 server access log format, which is
// Wasabi's:
//
//	owner bucket [time] ip requester request-id operation key "request" status error sent size total turnaround "referrer" "user-agent" version …
//
// The line repeats what a client sent, and a client chooses its request line,
// referrer and user agent. A quote among them would let it write the fields that
// follow, so a line is read only when it has exactly the six quotes of the
// format.
func parseAccessRecord(line string) (accessRecord, bool) {
	parts := strings.Split(line, `"`)
	if len(parts) != 7 {
		return accessRecord{}, false
	}
	// The time is two fields: "[06/Feb/2026:00:00:38" and "+0000]".
	head, request, tail := strings.Fields(parts[0]), strings.Fields(parts[1]), strings.Fields(parts[2])
	if len(head) < 8 || len(request) < 2 || len(request) > 3 || len(tail) < 4 {
		return accessRecord{}, false
	}
	at, err := time.Parse("["+accessLogTime+"]", head[2]+" "+head[3])
	if err != nil {
		return accessRecord{}, false
	}
	status, err := strconv.Atoi(tail[0])
	if err != nil {
		return accessRecord{}, false
	}
	sent, sentOK := logCount(tail[2], 0)
	size, sizeOK := logCount(tail[3], -1)
	if !sentOK || !sizeOK {
		return accessRecord{}, false
	}
	return accessRecord{requestID: head[6], at: at, target: request[1], status: status, sent: sent, size: size}, true
}

// logCount reads a count, or none for the dash that stands for no value.
func logCount(field string, none int64) (int64, bool) {
	if field == "-" {
		return none, true
	}
	n, err := strconv.ParseInt(field, 10, 64)
	return n, err == nil && n >= 0
}

// downloadSigner recognizes the GET URLs one credential signed for one bucket.
type downloadSigner struct {
	creds        aws.Credentials
	region       string
	endpoint     *url.URL
	bucketPrefix string // "/<bucket>/"
}

func newDownloadSigner(cfg Config) (*downloadSigner, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	return &downloadSigner{
		creds:  aws.Credentials{AccessKeyID: cfg.AccessKey, SecretAccessKey: cfg.SecretKey},
		region: cfg.Region, endpoint: endpoint, bucketPrefix: "/" + cfg.Bucket + "/",
	}, nil
}

// The query parameters SigV4 adds when it signs, so signing again adds them.
var signatureParams = []string{"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-SignedHeaders", "X-Amz-Signature"}

// names reports whether a request's query claims to be signed by this
// credential, which anyone can write.
func (s *downloadSigner) names(query url.Values) bool {
	return strings.HasPrefix(query.Get("X-Amz-Credential"), s.creds.AccessKeyID+"/")
}

// signed returns the object key of a GET URL this credential signed, if the URL
// was valid at at. It signs the logged request again and compares, so neither a
// request someone made up nor a line someone forged is taken for a download.
func (s *downloadSigner) signed(ctx context.Context, u *url.URL, query url.Values, at time.Time) (key string, ok bool) {
	signedAt, err := time.Parse("20060102T150405Z", query.Get("X-Amz-Date"))
	if err != nil {
		return "", false
	}
	seconds, err := strconv.Atoi(query.Get("X-Amz-Expires"))
	if err != nil {
		return "", false
	}
	if at.Before(signedAt.Add(-signedURLClockSkew)) || at.After(signedAt.Add(time.Duration(seconds)*time.Second+signedURLClockSkew)) {
		return "", false
	}
	signature := query.Get("X-Amz-Signature")
	unsigned := url.Values{}
	for name, values := range query {
		unsigned[name] = values
	}
	for _, name := range signatureParams {
		unsigned.Del(name)
	}
	// The path is escaped again as S3 escapes it: a client may send the same path
	// escaped another way, which signs the same.
	target := *s.endpoint
	target.Path, target.RawPath, target.RawQuery = u.Path, httpbinding.EscapePath(u.Path, false), unsigned.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "", false
	}
	// S3 signs the escaped path, not one escaped a second time.
	again, _, err := v4.NewSigner().PresignHTTP(ctx, s.creds, req, "UNSIGNED-PAYLOAD", "s3", s.region, signedAt,
		func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
	if err != nil {
		return "", false
	}
	resigned, err := url.Parse(again)
	if err != nil {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(resigned.Query().Get("X-Amz-Signature")), []byte(signature)) != 1 {
		return "", false
	}
	return strings.CutPrefix(u.Path, s.bucketPrefix)
}

// What a line of an access log came to, the result label of the records counter.
const (
	recordDownload   = "download"   // a presigned download, counted
	recordOther      = "other"      // any other request: a write, a listing, bex's own reads
	recordMalformed  = "malformed"  // not a line of the format, which a client can cause
	recordUnverified = "unverified" // answered as a presigned download, but its URL or its size does not hold
)

var recordResults = []string{recordDownload, recordOther, recordMalformed, recordUnverified}

// download reads one line: the presigned download it records, or what else it is.
//
// Only a URL MintGet signed is a download here. The gateways' own reads of the
// same bucket are in the same log, and what they send is counted where they send
// it: bex-s3 signs in headers, and objectgw with another credential.
func (s *downloadSigner) download(ctx context.Context, line string) (store.ObjectStorageDownload, string) {
	rec, ok := parseAccessRecord(line)
	if !ok {
		return store.ObjectStorageDownload{}, recordMalformed
	}
	if rec.status != http.StatusOK && rec.status != http.StatusPartialContent {
		return store.ObjectStorageDownload{}, recordOther
	}
	u, err := url.ParseRequestURI(rec.target)
	if err != nil {
		return store.ObjectStorageDownload{}, recordOther
	}
	query := u.Query()
	// A presigned PUT names the credential too, and is not a download.
	if !s.names(query) || rec.sent == 0 {
		return store.ObjectStorageDownload{}, recordOther
	}
	key, ok := s.signed(ctx, u, query, rec.at)
	if !ok {
		return store.ObjectStorageDownload{}, recordUnverified
	}
	workspaceID, _, _, ok := ParseObjectKey(key)
	if !ok || rec.sent > MaxObjectBytesPresigned || (rec.size >= 0 && rec.sent > rec.size) {
		return store.ObjectStorageDownload{}, recordUnverified
	}
	return store.ObjectStorageDownload{WorkspaceID: workspaceID, RequestID: rec.requestID, At: rec.at, Bytes: rec.sent}, recordDownload
}
