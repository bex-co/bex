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

// sessionParameters are the keepalive, standby and time zone settings
// Render's configuration file runs (docs/render-artifacts/postgres-wal-settings.md,
// read 2026-12-21), on every plan and image (w6/313):
//
//   - tcp_keepalives_idle=300, tcp_keepalives_interval=60 and
//     tcp_keepalives_count=5 probe an idle client connection after 5 minutes,
//     every minute, 5 times, where PostgreSQL's 0 leaves the kernel's 2 hours,
//     75 s and 9.
//   - max_standby_archive_delay=-1 and max_standby_streaming_delay=-1 never
//     cancel a standby's query for a replay conflict: replay waits for the
//     query, where PostgreSQL cancels it after 30 s. A read replica copies
//     its primary's settings (readReplicaClusterSpec), so a long query there
//     holds its replay back, and the replica-lag metric shows it. An HA
//     standby takes no tenant query: its -ro and -r Services are off
//     (primaryServices) and every host reaches the primary.
//   - timezone=UTC and log_timezone=UTC read UTC, where initdb with
//     CloudNativePG's flags writes Etc/UTC into postgresql.conf. Render sets
//     TimeZone on the application database (ALTER DATABASE … SET); the
//     configuration file reaches every database, and SHOW reads the same.
//
// The keys are PostgreSQL's names in lower case, so a tenant's legacy
// declared value of any spelling replaces them. Every one reloads, so an
// existing database adopts them without a restart; timezone and the
// keepalives reach a session that has not set its own.
func sessionParameters() map[string]any {
	return map[string]any{
		"tcp_keepalives_idle":         "300",
		"tcp_keepalives_interval":     "60",
		"tcp_keepalives_count":        "5",
		"max_standby_archive_delay":   "-1",
		"max_standby_streaming_delay": "-1",
		"timezone":                    "UTC",
		"log_timezone":                "UTC",
	}
}
