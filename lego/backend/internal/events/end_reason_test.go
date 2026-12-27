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

package events

import (
	"encoding/json"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w8/m146 + w33/m751: deploy_ended, build_ended, and pre_deploy_ended carry
// Render's buildDeployEndReason, always present, filled only from structured
// facts.
func TestDeployAndBuildEndedCarryRendersReason(t *testing.T) {
	exit := int32(1)
	oomExit := int32(137)
	zeroExit := int32(0)
	ended := func(status, cancel string, end store.DeployEnd) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "dep-old:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-old", Status: status, CancelReason: cancel, End: end}
	}
	preDeployEnded := func(factStatus, cancel string, preEnd store.DeployEnd) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "fact:deploy:dep-old:pre_deploy_ended", Source: store.EventSourceFact,
			FactType: TypePreDeployEnded, DeployID: "dep-old", FactStatus: factStatus, CancelReason: cancel, PreDeployEnd: preEnd}
	}
	buildFailedDeploy := func(end store.DeployEnd, memoryLimit string) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "dep-old00000000000000000:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-old00000000000000000", Status: store.DeployBuildFailed, End: end, BuildMemoryLimit: memoryLimit}
	}
	deployPreDeployFailed := func(preEnd store.DeployEnd) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "dep-old:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-old", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, PreDeployEnd: preEnd}
	}
	for _, tc := range []struct {
		name string
		row  store.ServiceEventRow
		want string
	}{
		// w37/058: Render's start command that exited 1 names its status and
		// no earlyExit (read live 2026-12-26, docs/render-artifacts/service-events.md).
		{"startup crash", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &exit}),
			`{"failure":{"evicted":false,"nonZeroExit":1}}`},
		{"deadline with a crash on record", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &exit, TimedOutSeconds: 900}),
			`{"failure":{"evicted":false,"nonZeroExit":1,"timedOutSeconds":900}}`},
		// w8/383: Render's nonZeroExit is only a non-zero status, so a start
		// command that exits 0 is an early exit and nothing else.
		{"startup clean exit", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &[]int32{0}[0]}),
			`{"failure":{"earlyExit":true,"evicted":false}}`},
		{"deadline with a clean exit on record", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &[]int32{0}[0], TimedOutSeconds: 900}),
			`{"failure":{"evicted":false,"timedOutSeconds":900}}`},
		// w37/058: Render's release killed for memory reads oomKilled with
		// neither its 137 nor earlyExit (read live 2026-12-27).
		{"oom", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &[]int32{137}[0], OOMKilled: true}),
			`{"failure":{"evicted":false,"oomKilled":{"memoryLimit":""}}}`},
		{"deadline after a memory kill", ended(store.DeployUpdateFailed, "", store.DeployEnd{ExitCode: &[]int32{137}[0], OOMKilled: true, TimedOutSeconds: 900}),
			`{"failure":{"evicted":false,"oomKilled":{"memoryLimit":""},"timedOutSeconds":900}}`},
		// w10/m780: an instance evicted while the release rolled out did not
		// exit, so the reason says it was evicted and why, and no earlyExit.
		{"evicted", ended(store.DeployUpdateFailed, "", store.DeployEnd{EvictionReason: "Size of ephemeral filesystem exceeded the limit of 1GB."}),
			`{"failure":{"evicted":true,"evictionReason":"Size of ephemeral filesystem exceeded the limit of 1GB."}}`},
		{"deadline after an eviction", ended(store.DeployUpdateFailed, "", store.DeployEnd{EvictionReason: "Size of ephemeral filesystem exceeded the limit of 1GB.", TimedOutSeconds: 900}),
			`{"failure":{"evicted":true,"evictionReason":"Size of ephemeral filesystem exceeded the limit of 1GB.","timedOutSeconds":900}}`},
		{"failed with no structured cause", ended(store.DeployUpdateFailed, "", store.DeployEnd{}), `{}`},
		// A build-failed deploy reports its build's failure, and names the
		// build's exit in words, as Render's has since 2026-02-10 (w6/396).
		{"build failed", buildFailedDeploy(store.DeployEnd{ExitCode: &exit}, ""),
			`{"buildFailed":{"id":"Exited with status 1"},"failure":{"evicted":false,"nonZeroExit":1}}`},
		{"build ran out of memory", buildFailedDeploy(store.DeployEnd{ExitCode: &oomExit, OOMKilled: true}, "8G"),
			`{"buildFailed":{"id":"Exited with status 137"},"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":"8G"}}}`},
		{"build failed with no exit recorded", buildFailedDeploy(store.DeployEnd{}, ""),
			`{"buildFailed":{"id":"Cause of failure could not be determined"},"failure":{"evicted":false}}`},
		{"build failed with a zero exit fabricates none", buildFailedDeploy(store.DeployEnd{ExitCode: &zeroExit}, ""),
			`{"buildFailed":{"id":"Cause of failure could not be determined"},"failure":{"evicted":false}}`},
		{"superseded", ended(store.DeployCanceled, "Superseded by dep-new", store.DeployEnd{}), `{"newDeploy":{"id":"dep-new"}}`},
		{"restart", ended(store.DeployCanceled, "Canceled by restart dep-new, which kept the running release: what this deploy was applying was not deployed", store.DeployEnd{}),
			`{"newDeploy":{"id":"dep-new"}}`},
		{"user cancel", ended(store.DeployCanceled, "", store.DeployEnd{}), `{}`},
		{"live", ended(store.DeployLive, "", store.DeployEnd{}), `{}`},
		// Render's superseded build names the newer deploy, and its failed
		// build names itself by its bld- id beside its failure (read live
		// 2026-12-24, w6/m1167).
		{"build superseded", store.ServiceEventRow{Key: "fact:x", Source: store.EventSourceFact, FactType: TypeBuildEnded,
			DeployID: "dep-old00000000000000000", FactStatus: store.EventStatusCanceled, CancelReason: "Superseded by dep-later000000000000000"},
			`{"newDeploy":{"id":"dep-later000000000000000"}}`},
		{"build succeeded", store.ServiceEventRow{Key: "fact:y", Source: store.EventSourceFact, FactType: TypeBuildEnded,
			DeployID: "dep-old", FactStatus: store.EventStatusSucceeded}, `{}`},
		// w33/m590: Render's failure.oomKilled with the build's limit, and
		// w6/396: the build's exit as nonZeroExit.
		{"build_ended ran out of memory", store.ServiceEventRow{Key: "fact:z", Source: store.EventSourceFact, FactType: TypeBuildEnded,
			DeployID: "dep-old00000000000000000", FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonOOMKilled, BuildMemoryLimit: "8G", FactExitCode: &oomExit},
			`{"buildFailed":{"id":"bld-old00000000000000000"},"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":"8G"}}}`},
		{"build_ended exited", store.ServiceEventRow{Key: "fact:v", Source: store.EventSourceFact, FactType: TypeBuildEnded,
			DeployID: "dep-old00000000000000000", FactStatus: store.EventStatusFailed, FactExitCode: &exit},
			`{"buildFailed":{"id":"bld-old00000000000000000"},"failure":{"evicted":false,"nonZeroExit":1}}`},
		{"build_ended with no exit recorded", store.ServiceEventRow{Key: "fact:w", Source: store.EventSourceFact, FactType: TypeBuildEnded,
			DeployID: "dep-old00000000000000000", FactStatus: store.EventStatusFailed},
			`{"buildFailed":{"id":"bld-old00000000000000000"},"failure":{"evicted":false}}`},
		// w33/m751: structured pre_deploy_ended and pre_deploy_failed deploy_ended
		// reasons (never setting earlyExit on a pre-deploy command).
		{"pre-deploy non-zero exit", preDeployEnded(store.EventStatusFailed, "", store.DeployEnd{ExitCode: &exit}),
			`{"failure":{"evicted":false,"nonZeroExit":1}}`},
		{"pre-deploy oom", preDeployEnded(store.EventStatusFailed, "", store.DeployEnd{ExitCode: &oomExit, OOMKilled: true}),
			`{"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":""}}}`},
		{"pre-deploy timeout", preDeployEnded(store.EventStatusFailed, "", store.DeployEnd{TimedOutSeconds: 1800}),
			`{"failure":{"evicted":false,"timedOutSeconds":1800}}`},
		{"pre-deploy superseded cancel", preDeployEnded(store.EventStatusCanceled, "Superseded by dep-new", store.DeployEnd{}),
			`{"newDeploy":{"id":"dep-new"}}`},
		{"pre-deploy user cancel", preDeployEnded(store.EventStatusCanceled, "", store.DeployEnd{}), `{}`},
		{"pre-deploy succeeded", preDeployEnded(store.EventStatusSucceeded, "", store.DeployEnd{ExitCode: &zeroExit}), `{}`},
		{"pre-deploy failed legacy pre-0332 null row", preDeployEnded(store.EventStatusFailed, "", store.DeployEnd{}), `{}`},
		{"pre-deploy failed zero exit code fabricates nothing", preDeployEnded(store.EventStatusFailed, "", store.DeployEnd{ExitCode: &zeroExit}), `{}`},
		{"deploy pre_deploy_failed non-zero exit", deployPreDeployFailed(store.DeployEnd{ExitCode: &exit}),
			`{"failure":{"evicted":false,"nonZeroExit":1}}`},
		{"deploy pre_deploy_failed oom", deployPreDeployFailed(store.DeployEnd{ExitCode: &oomExit, OOMKilled: true}),
			`{"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":""}}}`},
		{"deploy pre_deploy_failed timeout", deployPreDeployFailed(store.DeployEnd{TimedOutSeconds: 1800}),
			`{"failure":{"evicted":false,"timedOutSeconds":1800}}`},
		{"deploy pre_deploy_failed legacy pre-0332 null row", deployPreDeployFailed(store.DeployEnd{}), `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(toRenderEvent(view(tc.row, "srv-1")).Details)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Reason json.RawMessage `json:"reason"`
			}
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatal(err)
			}
			if string(got.Reason) != tc.want {
				t.Fatalf("reason = %s, want %s (details %s)", got.Reason, tc.want, body)
			}
		})
	}
}
