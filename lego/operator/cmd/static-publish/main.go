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

// Command static-publish is the static-site publish Job's object-store step,
// an entrypoint of the bex image: it stores a staged site, or copies a
// retained publication in the store (internal/staticpublish, w37/m1138). It
// is the image pass Job's two store steps too (w8-routine/m1003).
package main

import (
	"os"

	"github.com/bex-co/bex/lego/operator/internal/staticpublish"
)

func main() {
	os.Exit(staticpublish.Main())
}
