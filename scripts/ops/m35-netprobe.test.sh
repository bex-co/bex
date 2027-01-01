#!/usr/bin/env bash
# The tests of scripts/ops/m35-netprobe.go, which stands outside every Go module:
# what each kind of answer, refusal and failure makes it say. Loopback only.
set -euo pipefail
cd "$(dirname "$0")"
# The caller's module settings have no part in two files of the standard library.
GOFLAGS='' GOWORK=off go test -count=1 m35-netprobe.go m35-netprobe_test.go
