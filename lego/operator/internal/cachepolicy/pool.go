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

package cachepolicy

import (
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
)

// Rendezvous is the address among addrs that owns key, "" with none: the one
// whose fnv-1a hash of key, a NUL and its address is highest. The web
// services' cache replicas (edgecache/peers.go) and the static server's
// (staticserver/peers.go) route by it.
func Rendezvous(key string, addrs []string) string {
	best, bestScore := "", uint64(0)
	for _, addr := range addrs {
		hash := fnv.New64a()
		_, _ = io.WriteString(hash, key)
		_, _ = hash.Write([]byte{0})
		_, _ = io.WriteString(hash, addr)
		if score := hash.Sum64(); best == "" || score > bestScore {
			best, bestScore = addr, score
		}
	}
	return best
}

// EmptyDir creates dir and removes everything in it: a cache that does not
// persist starts empty, as the static server's does and the web services'
// does without edgecache.Config.Persist.
func EmptyDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(dir, name.Name())); err != nil {
			return err
		}
	}
	return nil
}
