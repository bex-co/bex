/**
 * How far past a canceled build's close its own log can run (w32/123). A
 * build canceled while it runs can print until the kubelet's signal stops it,
 * and bex-api holds the close's `==> Deploy canceled` (`==> Build canceled` for
 * a Build Source build) a millisecond after the build's last line, which it
 * looks for up to a minute after the cancel (`buildStopWindow` and
 * `closeAfterBuildStep` in lego/backend/internal/logs/progress.go). One more
 * millisecond covers the microseconds `Date.parse` drops from `finishedAt`.
 */
const CANCELED_BUILD_LINES_MS = 60_002;

/**
 * Where a canceled build's own lines end: past the latest moment bex-api can
 * hold its verdict to. Only a read of that one build's lines takes it (a
 * deploy page's build leg, a Build Source build's page), so it brings in no
 * other build's lines. A `finishedAt` it cannot read is returned as it is.
 */
export function canceledBuildLogEnd(finishedAt: string): string {
  const at = Date.parse(finishedAt);
  return Number.isFinite(at)
    ? new Date(at + CANCELED_BUILD_LINES_MS).toISOString()
    : finishedAt;
}
