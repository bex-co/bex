/**
 * Which instance a service's Shell is on (w1/m691), by Render's rules:
 * docs/render-artifacts/shell-page.md § Instances.
 */

/** An instance in a Shell URL: what Render's URLs name it by, its id's last
 *  segment. */
export function instanceSuffix(instanceId: string): string {
  return instanceId.split("-").at(-1) ?? instanceId;
}

/**
 * The instance id a Shell URL names, from its suffix or its whole id. Null
 * for none, and for text no id is made of, which a link could put on the page
 * as an instance's name. It is always one of this service's ids, so another
 * service's whole id names an instance this service does not have.
 */
export function requestedInstance(
  serviceId: string,
  param: string | undefined,
): string | null {
  if (!param || !/^[0-9a-z]+(?:-[0-9a-z]+)*$/.test(param)) return null;
  return param.startsWith(`${serviceId}-`) ? param : `${serviceId}-${param}`;
}

/**
 * The listed instance a requested id names, by the SSH gateway's rule (ADR035
 * step 5): the one whose id the requested id is, or begins in its last
 * segment, as a 20-character id from before w4/m736 in an old link or a
 * stored event does. One answer's ids never begin one another
 * (ids.ServiceInstanceIDs), so at most one matches, and a shorter form names
 * none. Otherwise the requested id itself, which is then not available.
 */
export function listedInstance(
  requested: string | null,
  instances: readonly string[],
): string | null {
  if (requested === null) return null;
  return (
    instances.find(
      (id) =>
        requested.startsWith(id) && !requested.slice(id.length).includes("-"),
    ) ?? requested
  );
}

/** A service's Shell page, on one instance or on the one it picks. */
export function shellPath(serviceId: string, instanceId: string | null) {
  const page = `/services/${serviceId}/shell`;
  return instanceId ? `${page}/${instanceSuffix(instanceId)}` : page;
}

/** The `ssh` command for a service's `srv-…@host` address, to one instance
 *  (the gateway takes its whole id as the user) or to any running one. */
export function sshCommand(
  sshAddress: string,
  instanceId: string | null,
): string {
  return instanceId
    ? `ssh ${instanceId}${sshAddress.slice(sshAddress.indexOf("@"))}`
    : `ssh ${sshAddress}`;
}

export interface ShellInstanceNotice {
  /** The instance asked for, or the one that stopped. */
  unavailable: string;
  /** The instance the Shell went to in its place. */
  connected: string;
}

export interface ShellInstanceState {
  /** The instance the Shell is on; null while none runs. */
  selected: string | null;
  /** The instance the URL named when it was last acted on. */
  requested: string | null;
  /** The last switch the user did not ask for: a new object each time. */
  notice: ShellInstanceNotice | null;
}

export const NO_SHELL_INSTANCE: ShellInstanceState = {
  selected: null,
  requested: null,
  notice: null,
};

/**
 * The Shell's instance over a list of the running ones and the URL. An
 * instance the URL newly names is chosen when it runs. Otherwise the current
 * one is kept while it runs, however the list changes around it, and the
 * first in the list replaces it once it does not. Answers `state` itself when
 * nothing changes.
 */
export function settleShellInstance(
  state: ShellInstanceState,
  instances: readonly string[],
  requested: string | null,
): ShellInstanceState {
  const asked = requested === state.requested ? null : requested;
  const runs = (id: string | null) => id !== null && instances.includes(id);
  const kept = runs(state.selected) ? state.selected : null;
  const selected = runs(asked) ? asked : (kept ?? instances[0] ?? null);
  if (selected === state.selected && requested === state.requested) {
    return state;
  }
  // The one asked for now, else the one the Shell was on.
  const wanted = asked ?? state.selected;
  return {
    selected,
    requested,
    notice:
      wanted !== null && selected !== null && !runs(wanted)
        ? { unavailable: wanted, connected: selected }
        : state.notice,
  };
}
