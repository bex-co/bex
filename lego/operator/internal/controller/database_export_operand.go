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

// bexExportImages are the operand images the logical-export Jobs run, per
// major. They are apart from bexOperandImages, the serving images, so export
// and restore helpers can be adopted without restarting a database: nothing
// here reaches a Cluster (TestExportImagesNeverReachACluster).
//
// The client must be the serving image's own PostgreSQL version
// (TestExportImagesMatchTheServingVersion). An entry is adopted like a serving
// digest, by a reviewed commit from a pg-operand-image.yml run that gated it
// on both architectures. When bexOperandImages next adopts a digest that is at
// least as new for a major, that major's entry goes, and its exports use the
// serving image again (ADR092 D4). The entries live in this file because
// scripts/cnpg-operator-qualify.sh reads one pin per major from
// database_operand.go and from database_exports.go.
//
// Adopted 2026-12-23 from run 51132838119 (8036373033), all seven majors gated
// on arm64 and natively on amd64. On each major the server, client and libpq
// packages are the serving image's; the export and restore helpers are newer.
// Rollback: this map emptied, which restarts nothing.
//
// Emptied 2027-01-01: bexOperandImages adopted the 9d755d18fd digests, whose
// export, dump-snapshot and restore helpers and client packages are the same
// bytes as these (read from 13 and 18 on arm64), so every major exports from
// its serving image again. Rollback: the 8036373033 entries, with
// bexOperandImages as of 751a1c1786.
var bexExportImages = map[string]string{}
