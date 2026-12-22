import type { en } from "@/i18n";

/**
 * What bex-api calls each source it meters usage from, in the order the
 * caveats list them, with the words the charge tree and the Outbound Bandwidth
 * chart use for it. The Postgres and Key Value sources meter only bandwidth;
 * their compute and storage are the sources above.
 * `metering-sources.test.ts` reads the list from the Go constants.
 */
export const METERING_SOURCE_LABEL_KEYS: Record<string, keyof typeof en> = {
  instance: "usage.chargeCompute",
  build: "usage.chargeBuild",
  storage: "common.meteringSourceStorage",
  disk: "usage.chargeDisk",
  sandbox: "usage.categorySandboxes",
  http: "metrics.trafficSourceHttp",
  websocket: "metrics.trafficSourceWebsocket",
  direct: "metrics.trafficSourceNat",
  postgres: "common.meteringSourcePostgres",
  key_value: "common.meteringSourceKeyValue",
  other: "common.meteringSourceOther",
};

/**
 * The names of the sources whose metering is degraded, each once. "other" is
 * bex-api's word for the rest of a long list, and stands for every source
 * newer than this dashboard.
 */
export function meteringSourceNames(
  sources: readonly string[],
  t: (key: keyof typeof en) => string,
): string {
  const reported = new Set(
    sources.map((source) =>
      Object.hasOwn(METERING_SOURCE_LABEL_KEYS, source) ? source : "other",
    ),
  );
  return Object.entries(METERING_SOURCE_LABEL_KEYS)
    .filter(([source]) => reported.has(source))
    .map(([, key]) => t(key))
    .join(", ");
}
