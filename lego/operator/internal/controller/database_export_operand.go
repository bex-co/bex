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
var bexExportImages = map[string]string{
	"13": "ghcr.io/bex-co/bex-operator:13.22-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:f5f96f989665d1f23cca393d7954e18a2d32df1626e74d5bc406d9515e30541b",
	"14": "ghcr.io/bex-co/bex-operator:14.25-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:d274c06198d1df4b0fb51830ae4a2e1e85dadc0dadb18542904a8a60922e9389",
	"15": "ghcr.io/bex-co/bex-operator:15.20-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:ac46db250f90a2806fb1556fedcc9cb54e1b1e86b33d7912fe3889273c67a629",
	"16": "ghcr.io/bex-co/bex-operator:16.16-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:2c2486c352be7fefb5e00db8df69ff9d7f0d3ae4411a93779206bb5e23e60b9e",
	"17": "ghcr.io/bex-co/bex-operator:17.12-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:d26ffbc5a7ccb7dae1c9b5ff0156ac3bfa1a30556090a7ea206b10c29290911f",
	"18": "ghcr.io/bex-co/bex-operator:18.7-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:862dce00b24fb58c3c31724be1cb799f958cd0139330aa611805457a23123e7e",
	"19": "ghcr.io/bex-co/bex-operator:19.0-postgres-8036373033300b1d7a4417f9262dd9d6bfc5911d@sha256:005a57299f9e80117ee6cf961c495ff92f29cb00279169a99dd8c3a9318b2450",
}
