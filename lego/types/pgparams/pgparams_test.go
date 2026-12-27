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

package pgparams

import (
	"strings"
	"testing"
)

// cloudNativePGFixed is CloudNativePG's FixedConfigurationParameters at
// v1.30.1 (pkg/postgres/configuration.go, deploy/cnpg-operator/UPSTREAM). A
// CloudNativePG bump that adds a name adds it here and to the table.
var cloudNativePGFixed = []string{
	"allow_system_table_mods", "archive_mode", "bonjour", "bonjour_name", "cluster_name", "config_file",
	"data_directory", "data_sync_retry", "event_source", "external_pid_file", "hba_file", "hot_standby",
	"ident_file", "jit_provider", "listen_addresses", "logging_collector", "port", "primary_conninfo",
	"primary_slot_name", "recovery_target", "recovery_target_action", "recovery_target_inclusive",
	"recovery_target_lsn", "recovery_target_name", "recovery_target_time", "recovery_target_timeline",
	"recovery_target_xid", "restore_command", "shared_preload_libraries", "temp_tablespaces",
	"unix_socket_directories", "unix_socket_group", "unix_socket_permissions",
	"archive_cleanup_command", "archive_command", "log_destination", "log_directory", "log_file_mode",
	"log_filename", "log_rotation_age", "log_rotation_size", "log_truncate_on_rotation",
	"pg_failover_slots.primary_dsn", "pg_failover_slots.standby_slot_names", "promote_trigger_file",
	"recovery_end_command", "recovery_min_apply_delay", "restart_after_crash", "ssl", "ssl_ca_file",
	"ssl_cert_file", "ssl_crl_file", "ssl_dh_params_file", "ssl_key_file", "ssl_passphrase_command",
	"ssl_passphrase_command_supports_reload", "ssl_prefer_server_ciphers", "stats_temp_directory",
	"synchronous_standby_names", "synchronized_standby_slots", "syslog_facility", "syslog_ident",
	"syslog_sequence_numbers", "syslog_split_messages",
}

func TestPlatformOwnedInEveryLetterCase(t *testing.T) {
	owned := append([]string{
		// Code the server runs or loads, and where it looks for it.
		"archive_library", "dynamic_library_path", "extension_control_path", "local_preload_libraries",
		"session_preload_libraries", "oauth_validator_libraries", "output_plugin_libraries",
		// postgresql.conf's include directives.
		"include", "include_dir", "include_if_exists",
		// What the operator derives itself.
		"max_connections", "max_replication_slots", "max_wal_size", "min_wal_size", "wal_keep_size",
		"wal_compression", "ssl_min_protocol_version", "ssl_max_protocol_version", "ssl_ciphers",
		"extwlist.extensions", "timescaledb.license", "duckdb.enable_external_access",
		"pg_failover_slots.synchronize_slot_names",
		// A command or library list a later PostgreSQL adds.
		"some_future_command", "some_future_libraries",
	}, cloudNativePGFixed...)
	for _, name := range owned {
		for _, spelling := range []string{name, " " + name + " ", strings.ToUpper(name), mixed(name)} {
			if !PlatformOwned(spelling) {
				t.Errorf("PlatformOwned(%q) = false, want true", spelling)
			}
		}
	}
	// Tuning stays the tenant's, the operator's tenant-overridable defaults
	// and password_encryption among it.
	for _, name := range []string{
		"work_mem", "maintenance_work_mem", "shared_buffers", "effective_cache_size", "random_page_cost",
		"statement_timeout", "idle_in_transaction_session_timeout", "default_statistics_target",
		"autovacuum_vacuum_scale_factor", "max_parallel_workers", "max_worker_processes", "timezone",
		"log_min_duration_statement", "log_connections", "tcp_keepalives_idle", "max_standby_streaming_delay",
		"password_encryption", "search_path", "pg_stat_statements.track", "hot_standby_feedback",
	} {
		if PlatformOwned(name) || PlatformOwned(strings.ToUpper(name)) {
			t.Errorf("%q wrongly treated as platform-owned", name)
		}
	}
}

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{"work_mem": "work_mem", " Work_Mem ": "work_mem", "RECOVERY_END_COMMAND": "recovery_end_command"} {
		if got := Canonical(in); got != want {
			t.Errorf("Canonical(%q) = %q, want %q", in, got, want)
		}
	}
}

// mixed upper-cases every other letter: Recovery_End_Command's kind of spelling.
func mixed(s string) string {
	b := []byte(s)
	for i, c := range b {
		if i%2 == 0 && 'a' <= c && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
