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

// Package idtest mints ids for tests that need one made at a given time,
// such as a resource whose CR was re-created long after its id (an etcd
// restore). Production code mints through id.New only.
package idtest

import (
	"time"

	"github.com/rs/xid"

	"github.com/bex-co/bex/lego/backend/internal/id"
)

// At is an id of kind k as id.New would have minted it at t, to the second.
func At(k id.Kind, t time.Time) string {
	return k.Prefix() + "-" + xid.NewWithTime(t).String()
}
