import type { Translate } from "@/common/hooks/use-translations";
import { quotedName } from "@/common/lib/utils/shown-name";
import type { BlueprintManualEnvVar } from "@/features/blueprints/types";

/**
 * The plan's kind of the resource a `sync: false` value is for. A file can give
 * a build source and a service one name, so the name alone does not tell whose
 * the value is (w8-routine/607).
 */
export function manualEnvVarKind(v: BlueprintManualEnvVar): string {
  return v.serviceType === "buildSource" ? "build_source" : "service";
}

/** Names one `sync: false` value among those a form holds. */
export function manualEnvVarKey(v: BlueprintManualEnvVar): string {
  return `${manualEnvVarKind(v)}\0${v.serviceName}\0${v.key}`;
}

/** The resource as a label names it, a build source in the plan's words. */
export function manualEnvVarResource(
  t: Translate,
  v: BlueprintManualEnvVar,
): string {
  const name = quotedName(v.serviceName);
  return manualEnvVarKind(v) === "build_source"
    ? `${t("blueprints.syncTypeBuildSource")} ${name}`
    : name;
}
