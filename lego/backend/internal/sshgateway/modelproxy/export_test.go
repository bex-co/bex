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

package modelproxy

import (
	"net/http"
	"time"
)

// StoppedTimings shortens how long a stopped exchange is read on and how long
// its cost lookup first waits.
func StoppedTimings(drain, lookup time.Duration) func(*Broker) {
	return func(b *Broker) { b.drainStopped, b.lookupDelay = drain, lookup }
}

// UpstreamTransport is a copy of the transport a broker with no HTTP seam
// builds for its vendor hop, timeouts included, for a test to dial in memory.
func UpstreamTransport() *http.Transport {
	return (&Broker{}).httpClient().Transport.(*http.Transport).Clone()
}
