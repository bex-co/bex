/**
 * The public `bld-` id of the build a deploy ran: its `dep-` id re-kinded,
 * keeping its 20 characters, as bex-api names a service's and a cron job's
 * build in its build lines, `label=build`, the `build=` filter and its build
 * events (`store.DeployBuildID`, w6/m1167), and a Build Source carrier's
 * build before them (ADR097). `TestRekindKeepsTheXidAndRoundTrips`
 * (lego/backend/internal/id) pins the re-kinding this copies. Any other id is
 * returned as it is: a `bld-` id is its own build.
 */
export function deployBuildId(deployId: string): string {
  return deployId.startsWith("dep-")
    ? `bld-${deployId.slice("dep-".length)}`
    : deployId;
}
