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

package sandboxbroker

// The tests in this file pin w8-routine/444: the passthrough tunnel, which
// carries every HTTPS connection to a host with no credential, ends only when
// a side closes it or nothing has moved either way for the idle timeout, as
// direct egress would let the connection run. It has no lifetime of its own
// (TestBrokerDownloadRunsPastAnHour).

import (
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// A one-way download that runs past the idle timeout arrives whole, though
// each wait for a chunk uses up most of it. With an idle timeout per
// direction, the client's silence ended the tunnel at the first timeout, with
// only the first chunks through. The bubble's clock waits for the relay, so a
// busy machine cannot stretch a wait past the timeout (w36/025).
func TestBrokerPassthroughDownloadOutlastsTheIdleTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if _, took := slowDownload(t, nil, 8, defaultIdleTimeout*4/5); took <= defaultIdleTimeout {
			t.Fatalf("download took %s, want past the %s idle timeout", took, defaultIdleTimeout)
		}
	})
}

// A tunnel on which nothing moves either way still closes after the idle
// timeout.
func TestBrokerPassthroughClosesWhenNothingMovesEitherWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := pipeTunnel(t, nil, func(upstream net.Conn) { gatewaytest.SlowDownload(upstream, 1, 0) })
		defer conn.NetConn().Close()
		start := time.Now()
		_, err := conn.Read(make([]byte, 1))
		if waited := time.Since(start); err == nil || waited != defaultIdleTimeout {
			t.Fatalf("a silent tunnel stayed open %s (err=%v), want the %s idle timeout", waited, err, defaultIdleTimeout)
		}
	})
}
