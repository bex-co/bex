import type { LogType } from "./types";

const EVERY_TYPE: readonly LogType[] = ["app", "build", "predeploy", "request"];

// A static site runs nothing, a cron job has no pre-deploy step, and only a web
// service answers requests.
const TYPES_OF: Partial<Record<string, readonly LogType[]>> = {
  static_site: ["build"],
  cron_job: ["app", "build"],
  private_service: ["app", "build", "predeploy"],
  background_worker: ["app", "build", "predeploy"],
};

/** The types of log lines a service of this type can have, the one its logs
 * open on first. A service type that is not known rules none out. */
export function logTypes(
  serviceType: string | null | undefined,
): readonly LogType[] {
  return TYPES_OF[serviceType ?? ""] ?? EVERY_TYPE;
}

/** Whether bex-api has request lines of a service: those of a web service, on
 * the plans above Hobby. What is not known yet does not rule them out. */
export function hasRequestLines(
  serviceType: string | null | undefined,
  plan: string | null,
): boolean {
  return logTypes(serviceType).includes("request") && plan !== "hobby";
}
