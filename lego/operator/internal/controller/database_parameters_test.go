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

package controller

import (
	"maps"
	"reflect"
	"testing"

	"github.com/bex-co/bex/lego/types/tiers"
)

// A declared parameter reaches postgresql.conf under the name PostgreSQL
// reads, and a platform-owned one is dropped in every spelling. Tuning beside
// them survives, and the Cluster carries nothing else the platform did not
// write.
func TestDeclaredParametersKeepOnlyTuningUnderCanonicalNames(t *testing.T) {
	free := tiers.Postgres.Resolve("free")
	baseline := serverParameters(cnpgClusterSpec(clusterParams{plan: free, storageGB: 1}))
	for _, declared := range []map[string]string{
		{"ARCHIVE_CLEANUP_COMMAND": "true", "Recovery_End_Command": "true", "Work_Mem": "8MB"},
		{
			"ssl_passphrase_command": "true", "Archive_Library": "x", "Dynamic_Library_Path": "/tmp",
			"Extension_Control_Path": "/tmp", "JIT_PROVIDER": "x", "Event_Source": "x", "Include_If_Exists": "/tmp/x",
			"INCLUDE_DIR": "/tmp", "Shared_Preload_Libraries": "x", "Local_Preload_Libraries": "x",
			"Oauth_Validator_Libraries": "x", "Restore_Command": "true", "Temp_Tablespaces": "x", " work_mem ": "8MB",
		},
	} {
		params := serverParameters(cnpgClusterSpec(clusterParams{plan: free, storageGB: 1, parameters: declared}))
		want := maps.Clone(baseline)
		want["work_mem"] = "8MB"
		if !reflect.DeepEqual(params, want) {
			t.Errorf("declared %v: postgresql.parameters = %v, want the platform's and work_mem only", declared, params)
		}
	}

	// Two spellings of one setting resolve the way PostgreSQL resolved both
	// lines once written: the keys sort, and the later one wins.
	params := serverParameters(cnpgClusterSpec(clusterParams{plan: free, storageGB: 1, parameters: map[string]string{
		"Work_Mem": "8MB", "work_mem": "16MB",
	}}))
	if params["work_mem"] != "16MB" || params["Work_Mem"] != nil {
		t.Errorf("two spellings of work_mem: %v, want work_mem 16MB alone", params)
	}
}
