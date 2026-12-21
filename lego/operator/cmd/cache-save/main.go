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

// Command cache-save is a build's cache-save phase for the S3 build cache, an
// entrypoint of the bex image: it stores the layer cache and a native build's
// $XDG_CACHE_HOME archive once BuildKit has exported them (internal/cachesave).
// The operator sets everything it needs in its environment, and it always
// exits 0.
package main

import (
	"os"

	"github.com/bex-co/bex/lego/operator/internal/cachesave"
)

func main() {
	os.Exit(cachesave.Main())
}
