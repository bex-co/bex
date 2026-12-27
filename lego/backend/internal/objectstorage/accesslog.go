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
	"regexp"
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
	// target is the request's path and query as the client sent them. On a line
	// with more than one reading it is the leftmost one's.
	target string
	// oneStart and oneEnd say that the line has one place where the request can
	// start, and one where it can end. Without the second, status, sent and size
	// may be a client's words, and are not read.
	oneStart, oneEnd bool

	status int
	// sent is the bytes of the answer; size the object's, -1 when not said.
	sent, size int64
}

// A request starts at a quote and a method, and ends at a quote and the status
// of its answer. Either can also stand in what a client chose.
var (
	requestStart = regexp.MustCompile(`"[A-Z]+ `)
	requestEnd   = regexp.MustCompile(`" [0-9]{3} `)
)

// parseAccessRecord reads one line in the S3 server access log format, which is
// Wasabi's:
//
//	owner bucket [time] ip requester request-id operation key "request" status error sent size total turnaround "referrer" "user-agent" version …
//
// The key, the request, the referrer and the user agent are a client's words, and
// the format does not say that a quote or a space in them is escaped. So the line
// is read from the left, and every place where the request can start or end is
// counted: with one of each, the fields read around it are the server's. cut says
// that the line's end is missing, which can hide another.
func parseAccessRecord(line string, cut bool) (accessRecord, bool) {
	start := requestStart.FindStringIndex(line)
	if start == nil {
		return accessRecord{}, false
	}
	// The time is two fields: "[06/Feb/2026:00:00:38" and "+0000]". What is read
	// of the head stands before the key.
	head := strings.Fields(line[:start[0]])
	if len(head) < 8 {
		return accessRecord{}, false
	}
	at, err := time.Parse("["+accessLogTime+"]", head[2]+" "+head[3])
	if err != nil {
		return accessRecord{}, false
	}
	request, tail := line[start[1]:], ""
	if end := requestEnd.FindStringIndex(request); end != nil {
		request, tail = request[:end[0]], request[end[0]+1:]
	} else if !cut {
		return accessRecord{}, false
	}
	rec := accessRecord{
		requestID: head[6], at: at, target: request,
		oneStart: !requestStart.MatchString(request),
		oneEnd:   !cut && len(requestEnd.FindAllStringIndex(line, 2)) == 1,
	}
	// The protocol is the last field: a target may hold a space.
	if i := strings.LastIndexByte(request, ' '); i >= 0 && strings.HasPrefix(request[i+1:], "HTTP/") {
		rec.target = request[:i]
	}
	if !rec.oneEnd {
		return rec, true
	}
	answer := strings.Fields(tail)
	if len(answer) < 4 {
		return accessRecord{}, false
	}
	var sentOK, sizeOK bool
	rec.status, err = strconv.Atoi(answer[0])
	rec.sent, sentOK = logCount(answer[2], 0)
	rec.size, sizeOK = logCount(answer[3], -1)
	return rec, err == nil && sentOK && sizeOK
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

// signed returns the workspace whose object a GET URL downloads, if this
// credential signed the URL and it was valid at at. It signs the logged request
// again and compares, so neither a request someone made up nor a line someone
// forged is taken for a download.
func (s *downloadSigner) signed(ctx context.Context, u *url.URL, query url.Values, at time.Time) (workspaceID string, ok bool) {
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
	key, ok := strings.CutPrefix(u.Path, s.bucketPrefix)
	if !ok {
		return "", false
	}
	workspaceID, _, _, ok = ParseObjectKey(key)
	return workspaceID, ok
}

// What a line of an access log came to, the result label of the records counter.
const (
	recordDownload   = "download"   // a presigned download, counted
	recordOther      = "other"      // any other request: a write, a listing, bex's own reads
	recordMalformed  = "malformed"  // not a line of the format, which a client can cause
	recordUnverified = "unverified" // a presigned download that does not hold: its URL, its size or its line
)

var recordResults = []string{recordDownload, recordOther, recordMalformed, recordUnverified}

// download reads one line: the presigned download it records, or what else it
// is. An unverified record is not billed, and carries the workspace of the URL
// when this credential signed it. cut says that the line's end is missing.
//
// Only a URL MintGet signed is a download here. The gateways' own reads of the
// same bucket are in the same log, and what they send is counted where they send
// it: bex-s3 signs in headers, and objectgw with another credential.
func (s *downloadSigner) download(ctx context.Context, line string, cut bool) (store.ObjectStorageDownload, string) {
	rec, ok := parseAccessRecord(line, cut)
	if !ok {
		return store.ObjectStorageDownload{}, recordMalformed
	}
	// The query is read on its own, so a path that does not parse still says whose
	// signature the request claims.
	_, rawQuery, _ := strings.Cut(rec.target, "?")
	query, _ := url.ParseQuery(rawQuery)
	// A presigned PUT names the credential too, and is not a download: it is
	// answered with nothing.
	if !s.names(query) || rec.oneEnd && (rec.sent == 0 || rec.status != http.StatusOK && rec.status != http.StatusPartialContent) {
		return store.ObjectStorageDownload{}, recordOther
	}
	var workspaceID string
	var signed bool
	if u, err := url.ParseRequestURI(rec.target); err == nil {
		workspaceID, signed = s.signed(ctx, u, query, rec.at)
	}
	switch {
	case !rec.oneEnd && !signed:
		// Nothing says that the request was answered, and anyone can send one that
		// names the credential.
		return store.ObjectStorageDownload{}, recordOther
	case !signed, !rec.oneStart, !rec.oneEnd,
		rec.sent > MaxObjectBytesPresigned, rec.size >= 0 && rec.sent > rec.size:
		return store.ObjectStorageDownload{WorkspaceID: workspaceID}, recordUnverified
	}
	return store.ObjectStorageDownload{WorkspaceID: workspaceID, RequestID: rec.requestID, At: rec.at, Bytes: rec.sent}, recordDownload
}
