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

package metrics

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"slices"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"
)

// remotewrite.go writes samples to Prometheus over its remote-write receiver
// (protocol 1.0: a snappy-compressed prometheus.WriteRequest), which
// deploy/gitops/base/prometheus.yaml turns on for the request-log recorder
// (w22/m1206).

// writeSample is one sample of one series: its labels, __name__ included.
type writeSample struct {
	Labels map[string]string
	Value  float64
	// TimestampMs is milliseconds since the epoch, as remote write carries it.
	TimestampMs int64
}

// errWriteRejected is a 4xx from the receiver: it refused the samples and a
// retry would be refused the same way. Prometheus answers 400 when a sample is
// out of order or a duplicate with another value, which is what it answers a
// replica that writes a minute another replica already wrote; it then keeps
// none of the request's samples.
var errWriteRejected = errors.New("remote write rejected")

// encodeWriteRequest encodes samples as a prometheus.WriteRequest: one
// TimeSeries per sample, labels sorted by name as the protocol requires.
func encodeWriteRequest(samples []writeSample) []byte {
	var req []byte
	for _, s := range samples {
		var ts []byte
		for _, name := range slices.Sorted(maps.Keys(s.Labels)) {
			var l []byte
			l = protowire.AppendTag(l, 1, protowire.BytesType)
			l = protowire.AppendString(l, name)
			l = protowire.AppendTag(l, 2, protowire.BytesType)
			l = protowire.AppendString(l, s.Labels[name])
			ts = protowire.AppendTag(ts, 1, protowire.BytesType)
			ts = protowire.AppendBytes(ts, l)
		}
		var sample []byte
		sample = protowire.AppendTag(sample, 1, protowire.Fixed64Type)
		sample = protowire.AppendFixed64(sample, math.Float64bits(s.Value))
		sample = protowire.AppendTag(sample, 2, protowire.VarintType)
		sample = protowire.AppendVarint(sample, uint64(s.TimestampMs))
		ts = protowire.AppendTag(ts, 2, protowire.BytesType)
		ts = protowire.AppendBytes(ts, sample)
		req = protowire.AppendTag(req, 1, protowire.BytesType)
		req = protowire.AppendBytes(req, ts)
	}
	return req
}

// remoteWrite sends samples to a remote-write receiver (url is its
// /api/v1/write) in one request, so Prometheus keeps all of them or none.
// A 2xx is success, a 4xx errWriteRejected, anything else a plain error a
// retry may clear.
func remoteWrite(ctx context.Context, hc *http.Client, url string, samples []writeSample) error {
	body := snappy.Encode(nil, encodeWriteRequest(samples))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Content-Encoding", "snappy")
	req.Header.Set("X-Prometheus-Remote-Write-Version", "0.1.0")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 == 2 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode/100 == 4 {
		return fmt.Errorf("%w: status %d: %s", errWriteRejected, resp.StatusCode, bytes.TrimSpace(msg))
	}
	return fmt.Errorf("remote write: status %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
}
