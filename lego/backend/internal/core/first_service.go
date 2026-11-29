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

package core

import (
	"context"
	"log"
	"time"
)

// RecordServiceCreated records that workspaceID has created a service, a
// Postgres or a Key Value (Render's firstServiceCreationCompleted, w1/m686).
// Every create calls it once its resource exists, whichever surface asked, and
// the record outlives the resource. Two do not: a Postgres recovery, whose
// source database already made the record, and the internal API's POST
// /v1/apps, whose service the next read finds. It is bounded and never fails the create,
// which the caller would repeat: a write that did not land is made by the next
// read that finds the resource
// (workspaces.Service.FirstServiceCreationCompleted).
func (b *Base) RecordServiceCreated(ctx context.Context, workspaceID string) {
	if b.MarkFirstServiceCreated == nil || workspaceID == "" {
		return
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := b.MarkFirstServiceCreated(bounded, workspaceID); err != nil {
		log.Printf("record the first service of %s: %v", workspaceID, err)
	}
}
