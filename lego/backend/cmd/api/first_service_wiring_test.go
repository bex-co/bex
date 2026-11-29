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
package main

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m686: without it nothing records the workspace's first resource. The query
// would still answer true while the workspace holds a resource. Once it holds
// none, and no project, its next resource would count as its first again.
func TestControlPlaneRecordsTheFirstService(t *testing.T) {
	base := &core.Base{}
	wireControlPlaneFeatures(&Config{}, &api.Deps{}, base, store.NewPGStore(nil), &store.Reconciler{}, nil)
	if base.MarkFirstServiceCreated == nil {
		t.Fatal("Base.MarkFirstServiceCreated is not wired")
	}
}
