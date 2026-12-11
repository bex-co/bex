import { isPrivateService } from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

/**
 * The container port bex routes to and injects as `$PORT` (w4/m121).
 *
 * `DEFAULT_SERVICE_PORT` mirrors `appv1alpha1.DefaultPort`, which is what
 * `normalizeCreateDefaults` picks when a create carries no port — so the wizard
 * pre-filling it changes nothing about what gets created, it only makes the
 * value visible and editable before submit.
 *
 * The range is the backend's 1-65535. Ports below 1024 are bindable, as on
 * Render: every pod lets an unprivileged process bind them (w6/m149).
 */
export const DEFAULT_SERVICE_PORT = 10000;
export const MIN_SERVICE_PORT = 1;
export const MAX_SERVICE_PORT = 65535;

/**
 * Parse a port draft, returning null for anything that is not a whole number in
 * range. The caller turns null into its own inline message; the server stays
 * the authority (it refuses out-of-range with "port must be 1-65535").
 */
export function parsePort(draft: string): number | null {
  const trimmed = draft.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const value = Number(trimmed);
  if (value < MIN_SERVICE_PORT || value > MAX_SERVICE_PORT) return null;
  return value;
}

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
 */
export function internalAddressPorts(
  s: Pick<ServiceView, "internalAddress" | "port" | "openPorts" | "plan">,
): InternalAddressPort[] {
  if (!s.internalAddress || !s.openPorts?.length) return [];
  if (s.plan == null || s.plan === "free") return [];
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

/**
 * The port the Settings row shows: the saved one. bex-api's `port` moves to a
 * configured image port only once the deploy promotes it, so reading `port`
 * snapped the field back to the old value after Save (w4/433).
 */
export function settingsPort(s: {
  port?: number | null;
  configuredPort?: number | null;
}): number | null | undefined {
  return s.configuredPort ?? s.port;
}
