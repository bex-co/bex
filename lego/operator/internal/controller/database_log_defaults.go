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

// logParameters are the logging settings Render's configuration file runs
// (docs/render-artifacts/postgres-wal-settings.md, read 2026-12-21), on every
// plan and image:
//
//   - log_lock_waits logs a wait that outlasts deadlock_timeout (1s) and, once
//     the lock is granted, a second "acquired … after N ms" line: the event the
//     Lock-Delayed Queries graph counts from the log store (w7/m430).
//   - log_min_duration_statement=2000 logs each statement that runs 2 s or
//     longer as "duration: N ms  statement: …", Render's slow-query line
//     (w4/721).
//   - log_connections and log_disconnections log each session's connection,
//     authentication and authorization, and its end with its length, and
//     log_checkpoints each checkpoint's start and end, which PostgreSQL 13
//     and 14 leave off. log_autovacuum_min_duration=0 logs every autovacuum
//     and autoanalyze run, where PostgreSQL logs only those of 10 minutes or
//     more from 15 and none on 13 and 14 (w6/312).
//
// Every one reloads, so an existing database adopts them without a restart;
// log_connections and log_disconnections apply to the sessions that start
// after it. PostgreSQL 18 reads log_connections=on as its receipt,
// authentication and authorization stages, the three lines earlier majors
// write.
func logParameters() map[string]any {
	return map[string]any{
		"log_lock_waits":              "on",
		"log_min_duration_statement":  "2000",
		"log_connections":             "on",
		"log_disconnections":          "on",
		"log_checkpoints":             "on",
		"log_autovacuum_min_duration": "0",
	}
}
