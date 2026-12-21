import { isPrivateService } from "@/features/services/lib/service-type";
import {
  isPaidComputePlan,
  runningPlanOf,
} from "@/features/services/lib/instance-type";
import type { ServiceView } from "@/features/services/types";

/**
 * How a service's open ports read beside its Service Address (w6/m148):
 *
 * - `none` — nothing to add: not a private service, the ports were not read, or
 *   the one open port IS the primary (a configured-port service keeps its
 *   familiar `<slug>:<port>` look, and so does an image-port service whose
 *   image is unread, which bex-api reports on Render's default 10000, w9/104);
 * - `list` — the TCP ports the hostname serves in bex-api's order (the
 *   image's declared ports plus the listeners found on its instances, w3/m273),
 *   the primary (`port`, the `<slug>:<port>` suffix) flagged.
 */
/** The service facts the open-ports helpers read. */
export type PortFacts = Pick<ServiceView, "type" | "port" | "openPorts">;

export type OpenPortsDisplay =
  | { kind: "none" }
  | { kind: "list"; ports: { port: number; primary: boolean }[] };

export function openPortsDisplay(s: PortFacts): OpenPortsDisplay {
  if (!isPrivateService(s) || !s.openPorts?.length) return { kind: "none" };
  const ports = s.openPorts.map(({ port }) => ({
    port,
    primary: port === s.port,
  }));
  if (ports.length === 1 && ports[0].primary) return { kind: "none" };
  return { kind: "list", ports };
}

/** One `<host>:<port>` of Render's Internal Address line (w4/835). */
export interface InternalAddressPort {
  address: string;
  port: number;
  /** The port the service's HTTP traffic reaches: Render's `HTTP` badge. */
  http: boolean;
  protocol: string;
}

/**
 * The addresses Render's header lists as its Internal Address under a public
 * service's URLs (`page-templates-*.js`, read 2026-12-11; w4/835): each open
 * port as `<host>:<port>` on its internal address's host, by port number, the
 * port bex routes the service's HTTP traffic to marked `http`. None on Free,
 * which Render leaves out, or without an internal address or an open port.
 * Free is the plan the instances run (`runningPlanOf`, w5/m928), as the
 * platform drops private traffic to a Free-running pod whatever plan waits
 * for the next deploy.
 */
export function internalAddressPorts(
  s: Pick<ServiceView, "internalAddress" | "port" | "openPorts" | "plan"> &
    Partial<Pick<ServiceView, "runningPlan">>,
): InternalAddressPort[] {
  if (!s.internalAddress || !s.openPorts?.length) return [];
  // "" is bex-api's wire spelling of an untiered App's omitted plan, the
  // same runs-as-Free state null names here.
  if (!isPaidComputePlan(runningPlanOf(s))) return [];
  const host = s.internalAddress.replace(/:\d+$/, "");
  return [...s.openPorts]
    .sort((a, b) => a.port - b.port)
    .map(({ port, protocol }) => ({
      address: `${host}:${port}`,
      port,
      http: port === s.port,
      protocol,
    }));
}
