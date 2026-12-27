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

// Package pgparams names the PostgreSQL server parameters the platform owns:
// a Database's declared parameters (spec.parameters) never set one, in any
// letter case. The operator drops them before it writes CloudNativePG's
// configuration, and a recovery drops them before it carries a source's
// parameters to the copy, through this one table.
//
// PostgreSQL reads parameter names in any letter case, so the match is on
// the Canonical name, and a name the platform owns is the platform's in
// every spelling.
package pgparams

import (
	"slices"
	"strings"
)

// Canonical is the name PostgreSQL reads a setting under: trimmed and in
// lower case. Two spellings with one Canonical name are the same setting.
func Canonical(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// PlatformOwned reports whether the server parameter name, in any letter
// case, is the platform's.
func PlatformOwned(name string) bool {
	canonical := Canonical(name)
	return platformOwned[canonical] ||
		slices.ContainsFunc(platformOwnedPrefixes, func(prefix string) bool { return strings.HasPrefix(canonical, prefix) }) ||
		slices.ContainsFunc(platformOwnedSuffixes, func(suffix string) bool { return strings.HasSuffix(canonical, suffix) })
}

// platformOwned holds the exact names a family below does not already
// cover. The groups, and what each costs if a Database declares it:
//
//   - CloudNativePG's fixed and blocked parameters (FixedConfigurationParameters,
//     pkg/postgres/configuration.go, v1.30.1): its admission refuses the Cluster
//     for the canonical name, and it alone runs WAL archival, recovery, TLS,
//     replication, logging and the pod's files and sockets.
//   - Where the server looks for code to load: none is tuning.
//   - postgresql.conf's include directives, which PostgreSQL honours in any
//     letter case and which would read another file into the configuration.
//   - The settings the operator derives itself, from the plan (connections)
//     and the disk (WAL sizes), and the rest of WAL and replication control.
var platformOwned = map[string]bool{
	// CloudNativePG's fixed and blocked parameters.
	"allow_system_table_mods":    true,
	"bonjour":                    true,
	"bonjour_name":               true,
	"cluster_name":               true,
	"config_file":                true,
	"data_directory":             true,
	"data_sync_retry":            true,
	"event_source":               true,
	"external_pid_file":          true,
	"hba_file":                   true,
	"hot_standby":                true,
	"ident_file":                 true,
	"jit_provider":               true,
	"listen_addresses":           true,
	"log_destination":            true,
	"log_directory":              true,
	"log_file_mode":              true,
	"log_filename":               true,
	"log_rotation_age":           true,
	"log_rotation_size":          true,
	"log_truncate_on_rotation":   true,
	"logging_collector":          true,
	"port":                       true,
	"primary_conninfo":           true,
	"primary_slot_name":          true,
	"promote_trigger_file":       true,
	"recovery_min_apply_delay":   true,
	"restart_after_crash":        true,
	"stats_temp_directory":       true,
	"synchronized_standby_slots": true,
	"synchronous_standby_names":  true,
	"temp_tablespaces":           true,
	// Where the server looks for code to load.
	"dynamic_library_path":   true,
	"extension_control_path": true,
	// postgresql.conf's include directives.
	"include":           true,
	"include_dir":       true,
	"include_if_exists": true,
	// WAL, replication and the server's own control, beside CloudNativePG's.
	"allow_alter_system":    true,
	"max_replication_slots": true,
	"wal_level":             true,
	"wal_log_hints":         true,
	// The plan's connection limit (w6/134).
	"max_connections": true,
	// The WAL sized to the disk (w6/m735) and its compression (w6/293).
	"max_wal_size":    true,
	"min_wal_size":    true,
	"wal_compression": true,
	"wal_keep_size":   true,
}

// platformOwnedPrefixes match whole families, so a setting the exact map has
// not heard of cannot slip under it.
var platformOwnedPrefixes = []string{
	"archive_",        // WAL archival: its command, library, mode and timeout
	"restore_command", // and any suffixed variant
	"ssl",             // the server's certificates, its TLS floor and suites (Render's, w6/m723)
	"recovery_target", // a recovery's target, which CloudNativePG sets
	"unix_socket_",
	"syslog_",
	// The managed extension allowlist and the extension settings Render
	// fixes (ADR092 D3; w8/m109).
	"extwlist.",
	"timescaledb.",
	"duckdb.",
	// Any setting in pg_failover_slots' namespace makes CloudNativePG preload
	// the module (w8-routine/m781).
	"pg_failover_slots.",
}

// platformOwnedSuffixes catch a setting that runs a command or loads code by
// its shape (recovery_end_command, shared_preload_libraries, …), so one a
// later PostgreSQL adds is the platform's before this table names it.
var platformOwnedSuffixes = []string{
	"_command",
	"_libraries",
	"_library",
}
