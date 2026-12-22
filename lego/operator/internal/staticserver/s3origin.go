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

package staticserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithy "github.com/aws/smithy-go"
)

// S3Origin is an Origin backed by an S3-compatible object store (Wasabi/Hetzner
// today). It signs each GET, so the bucket stays private — the same credentials
// the publish Job uses to write (AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY from the
// environment). Path-style addressing is used because S3-compatibles rarely
// support virtual-host-style bucket subdomains.
type S3Origin struct {
	client *s3.Client
	bucket string
}

// Check verifies the configured identity can list the dedicated origin bucket.
// It is called once at startup so a missing, wrong, or over-rotated read Secret
// fails the static-server Deployment immediately instead of leaving a Ready pod
// that answers every tenant request with an opaque 503.
func (o *S3Origin) Check(ctx context.Context) error {
	maxKeys := int32(1)
	objects, err := o.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(o.bucket),
		MaxKeys: &maxKeys,
	})
	if err != nil {
		return fmt.Errorf("staticserver: verify read access to bucket %q: %w", o.bucket, err)
	}
	// An empty new bucket has nothing to read yet. Once any published object is
	// present, a signed HEAD proves the identity also has GetObject rather than
	// merely enough ListBucket authority to appear healthy.
	if len(objects.Contents) > 0 && objects.Contents[0].Key != nil {
		if _, err := o.client.HeadObject(ctx, &s3.HeadObjectInput{
			Bucket: aws.String(o.bucket),
			Key:    objects.Contents[0].Key,
		}); err != nil {
			return fmt.Errorf("staticserver: verify object read access in bucket %q: %w", o.bucket, err)
		}
	}
	return nil
}

// NewS3Origin builds an S3-backed Origin. Credentials come from the standard AWS
// environment (the ServiceAccount-mounted Secret in-cluster). endpoint is the
// S3-compatible base URL (e.g. https://s3.eu-central-2.wasabisys.com); region
// defaults to us-east-1 when empty (required by the SDK even though path-style +
// a custom endpoint ignores it for routing).
func NewS3Origin(ctx context.Context, endpoint, region, bucket string) (*S3Origin, error) {
	if region == "" {
		region = "us-east-1"
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region), awsconfig.WithHTTPClient(originHTTPClient()))
	if err != nil {
		return nil, fmt.Errorf("staticserver: load aws config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = true
	})
	return &S3Origin{client: client, bucket: bucket}, nil
}

// Bounds of the store's HTTP client. The SDK's default keeps 10 idle
// connections per host, and one replica reads up to defaultMaxConcurrentFetches
// objects and defaultMaxStreams streams from the one store host at once, so a
// burst past 10 handshook TLS again for each connection it opened. Keeping one
// idle connection per request a replica can hold avoids that. A store that
// accepts a request but sends no headers is given up on after
// originResponseHeaderTimeout, which leaves the SDK's retries room within
// originFetchTimeout and holds a streamed span's slot far less than the
// server's write timeout; a dial gets originDialTimeout.
const (
	originMaxIdleConns          = defaultMaxConcurrentFetches + defaultMaxStreams
	originResponseHeaderTimeout = 10 * time.Second
	originDialTimeout           = 10 * time.Second
)

// originHTTPClient is the SDK's own client (its redirect limit, TLS settings
// and proxy from the environment) with the store bounds above. It never
// decompresses, so a stored variant is read as stored.
func originHTTPClient() *awshttp.BuildableClient {
	return awshttp.NewBuildableClient().
		WithDialerOptions(func(d *net.Dialer) {
			d.Timeout = originDialTimeout
			d.KeepAlive = 30 * time.Second
		}).
		WithTransportOptions(func(t *http.Transport) {
			t.MaxIdleConns = originMaxIdleConns
			t.MaxIdleConnsPerHost = originMaxIdleConns
			t.ResponseHeaderTimeout = originResponseHeaderTimeout
			t.DisableCompression = true
		})
}

// Get fetches key from the bucket, mapping a missing object to ErrNotFound.
// The bytes of a body it buffers are reserved from the fetch's byte budget
// (reserveFetchBytes) once the store has said how long it is, and a body
// with no room is not read: Get answers ErrOverloaded.
func (o *S3Origin) Get(ctx context.Context, key string) (Object, error) {
	out, err := o.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(o.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		if isNotFound(err) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("staticserver: get %q: %w", key, err)
	}
	ct := aws.ToString(out.ContentType)
	// An encoded body's bytes are not its text, so they say nothing of its
	// charset.
	identity := aws.ToString(out.ContentEncoding) == ""
	// An object the store reports past the bound is never read into memory
	// (codex-security #10): its metadata comes back, and each response
	// streams the bytes it sends (stream.go, w6/m737). drain still caps a
	// body whose length the store did not report.
	size := aws.ToInt64(out.ContentLength)
	if size > maxOriginObjectBytes {
		if identity && strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "text/") {
			prefix, _ := io.ReadAll(io.LimitReader(out.Body, utf8PrefixBytes))
			ct = declareUTF8Text(ct, validUTF8Prefix(prefix))
		}
		_ = out.Body.Close()
		return o.streamed(key, ct, size, aws.ToString(out.ETag), aws.ToTime(out.LastModified)), nil
	}
	// A body of unknown length may be as large as the bound.
	reserve := size
	if out.ContentLength == nil || size < 0 {
		reserve = maxOriginObjectBytes
	}
	if !reserveFetchBytes(ctx, reserve) {
		_ = out.Body.Close()
		return Object{}, ErrOverloaded
	}
	body, err := drain(out.Body, out.ContentLength)
	if err != nil {
		return Object{}, fmt.Errorf("staticserver: read %q: %w", key, err)
	}
	if identity {
		ct = declareUTF8Text(ct, body)
	}
	return Object{Body: body, ContentType: ct, LastModified: aws.ToTime(out.LastModified)}, nil
}

// streamed is the object at key past maxOriginObjectBytes, as the store
// described it: no body, and an opener for each response's bytes.
func (o *S3Origin) streamed(key, contentType string, size int64, storeTag string, lastModified time.Time) Object {
	return Object{ContentType: contentType, Size: size, StoreETag: storeTag, LastModified: lastModified, Open: o.opener(key, storeTag)}
}

// Head is Get for an object its revision's manifest lists past
// maxOriginObjectBytes (Handler.read): the store is asked for the object's
// metadata alone, so no body is started and dropped, which costs the
// connection it came on. An identity text type that names no charset still
// has its first utf8PrefixBytes read, in one ranged request, for
// declareUTF8Text to judge, as Get reads them. An object no longer past the
// bound is read by Get, so only those past it stream.
func (o *S3Origin) Head(ctx context.Context, key string) (Object, error) {
	out, err := o.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(o.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		if isNotFound(err) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("staticserver: head %q: %w", key, err)
	}
	size := aws.ToInt64(out.ContentLength)
	if size <= maxOriginObjectBytes {
		return o.Get(ctx, key)
	}
	obj := o.streamed(key, aws.ToString(out.ContentType), size, aws.ToString(out.ETag), aws.ToTime(out.LastModified))
	if aws.ToString(out.ContentEncoding) != "" || !undeclaredText(obj.ContentType) {
		return obj, nil
	}
	body, err := obj.Open(ctx, 0, utf8PrefixBytes-1)
	if err != nil {
		return Object{}, err
	}
	defer func() { _ = body.Close() }()
	prefix, err := io.ReadAll(body)
	if err != nil {
		return Object{}, fmt.Errorf("staticserver: read %q: %w", key, err)
	}
	obj.ContentType = declareUTF8Text(obj.ContentType, validUTF8Prefix(prefix))
	return obj, nil
}

// errUnboundedBody is drain's answer to a body past maxOriginObjectBytes whose
// length the store did not report, so it could not be streamed instead.
var errUnboundedBody = errors.New("staticserver: object body past its in-memory bound with no reported length")

// errBodyPastLength is drain's answer to a body longer than the length the
// store reported for it.
var errBodyPastLength = errors.New("staticserver: object body longer than its reported length")

// drain fully reads and closes an origin body (used by the S3 origin), bounded by
// maxOriginObjectBytes so a tenant object can't force an unbounded allocation.
// size is the length the store reported, nil when it reported none. A known
// length is read into one slice of exactly that many bytes, with no growing
// copies and no spare capacity for the cache to charge, and a body that ends
// short of it or runs past it is an error. An unknown one is read whole up to
// the bound.
func drain(rc io.ReadCloser, size *int64) ([]byte, error) {
	defer func() { _ = rc.Close() }()
	if size == nil || *size < 0 {
		b, err := io.ReadAll(io.LimitReader(rc, maxOriginObjectBytes+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxOriginObjectBytes {
			return nil, errUnboundedBody
		}
		return b, nil
	}
	if *size > maxOriginObjectBytes {
		return nil, errUnboundedBody
	}
	b := make([]byte, *size)
	if _, err := io.ReadFull(rc, b); err != nil {
		return nil, fmt.Errorf("staticserver: object body shorter than its reported %d bytes: %w", *size, err)
	}
	var past [1]byte
	switch _, err := io.ReadFull(rc, past[:]); {
	case err == nil:
		return nil, errBodyPastLength
	case !errors.Is(err, io.EOF):
		return nil, err
	}
	return b, nil
}

// utf8PrefixBytes is how much of a streamed object's text is read to judge
// its charset: its whole body is never read at once.
const utf8PrefixBytes = 64 << 10

// validUTF8Prefix is prefix without a rune its end cut short, so a valid UTF-8
// text read in part reads as valid.
func validUTF8Prefix(prefix []byte) []byte {
	for i := len(prefix) - 1; i >= 0 && i >= len(prefix)-utf8.UTFMax; i-- {
		if utf8.RuneStart(prefix[i]) {
			if !utf8.FullRune(prefix[i:]) {
				return prefix[:i]
			}
			break
		}
	}
	return prefix
}

// opener reads bytes start through end of a streamed object. If-Match holds it
// to the bytes its metadata described, and a store that answers anything but
// that exact range is refused, so a 206 never carries other bytes.
func (o *S3Origin) opener(key, storeTag string) func(ctx context.Context, start, end int64) (io.ReadCloser, error) {
	return func(ctx context.Context, start, end int64) (io.ReadCloser, error) {
		in := &s3.GetObjectInput{
			Bucket: aws.String(o.bucket),
			Key:    aws.String(key),
			Range:  aws.String(fmt.Sprintf("bytes=%d-%d", start, end)),
		}
		if storeTag != "" {
			in.IfMatch = aws.String(storeTag)
		}
		out, err := o.client.GetObject(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("staticserver: get %q bytes %d-%d: %w", key, start, end, err)
		}
		if got := aws.ToInt64(out.ContentLength); got != end-start+1 {
			_ = out.Body.Close()
			return nil, fmt.Errorf("staticserver: get %q bytes %d-%d: the store sent %d bytes", key, start, end, got)
		}
		return out.Body, nil
	}
}

// declareUTF8Text declares UTF-8 on a text/* type that names no charset when the
// bytes are valid UTF-8, as Render's static sites declare it on the text types
// captured (text/html, text/css, text/markdown, text/plain; w8/323,
// 2026-11-14). The publisher's uploader guesses a bare type, which a browser
// may decode as windows-1252, so UTF-8 text showed as mojibake (w4/335, for
// text/plain first). Judged once per fetch, before the object is cached:
// an explicit charset, invalid UTF-8, a malformed type and every non-text
// type stay as the origin sent them.
func declareUTF8Text(contentType string, body []byte) string {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mediaType, "text/") {
		return contentType
	}
	if _, declared := params["charset"]; declared || !utf8.Valid(body) {
		return contentType
	}
	params["charset"] = "utf-8"
	if utf8Type := mime.FormatMediaType(mediaType, params); utf8Type != "" {
		return utf8Type
	}
	return contentType
}

// undeclaredText reports whether contentType is a text type that names no
// charset, which declareUTF8Text declares from the bytes.
func undeclaredText(contentType string) bool {
	mediaType, params, err := mime.ParseMediaType(contentType)
	_, declared := params["charset"]
	return err == nil && strings.HasPrefix(mediaType, "text/") && !declared
}

// isNotFound recognizes a missing-key error across the typed errors and the
// generic API-error codes different S3-compatibles return.
func isNotFound(err error) bool {
	var nsk *s3types.NoSuchKey
	var nf *s3types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return true
	}
	if apiErr, ok := errors.AsType[smithy.APIError](err); ok {
		switch apiErr.ErrorCode() {
		// KeyTooLongError is S3's answer to a key past its length cap — a key
		// that can never exist, so it maps to not-found like the rest. The
		// handler rejects such keys up front (w6/047); this covers a store
		// with a lower cap.
		case "NoSuchKey", "NotFound", "404", "KeyTooLongError":
			return true
		}
	}
	return false
}
