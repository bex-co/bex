import {
  parsePendingInvite,
  type InviteKind,
  type PendingInvite,
} from "./invite-token";

export const VERIFIED_INVITE_ORIGIN = "https://dashboard.bex.co";
export const VERIFIED_INVITE_PATH = "/invite";

const parameterKinds = new Map<string, InviteKind>([
  ["invite", "workspace"],
  ["org-invite", "organization"],
]);

/** The invite parameters Expo Router parsed out of a query link. */
export type InviteRouteParameters = {
  invite?: string | string[];
  "org-invite"?: string | string[];
};

export function hasInviteRouteParameter(
  parameters: InviteRouteParameters,
): boolean {
  return (
    parameters.invite !== undefined || parameters["org-invite"] !== undefined
  );
}

function hasInviteParameter(url: URL): boolean {
  const names = [
    ...url.searchParams.keys(),
    ...new URLSearchParams(url.hash.slice(1)).keys(),
  ];
  return names.some((name) => parameterKinds.has(name));
}

/** Whether a verified-link candidate should be scrubbed even before parsing. */
export function hasInviteLinkingParameter(linkingURL: unknown): boolean {
  if (typeof linkingURL !== "string") return false;
  try {
    return hasInviteParameter(new URL(linkingURL));
  } catch {
    return false;
  }
}

/**
 * Accept only the one OS-verified HTTPS handoff. Query links must byte-match
 * Expo Router's independently parsed route parameter; fragment links are read
 * directly from the OS URL because the router intentionally does not expose
 * fragments as route params.
 */
export function verifiedInvite(
  linkingURL: unknown,
  parameters: InviteRouteParameters,
): PendingInvite | null {
  if (typeof linkingURL !== "string") return null;
  let url: URL;
  try {
    url = new URL(linkingURL);
  } catch {
    return null;
  }
  if (
    url.protocol !== "https:" ||
    url.origin !== VERIFIED_INVITE_ORIGIN ||
    url.pathname !== VERIFIED_INVITE_PATH ||
    url.username !== "" ||
    url.password !== ""
  ) {
    return null;
  }
  const hasHash = linkingURL.includes("#");
  const entries = [
    ...(hasHash
      ? new URLSearchParams(url.hash.slice(1))
      : url.searchParams
    ).entries(),
  ];
  if (entries.length !== 1) return null;
  const [name, token] = entries[0];
  const invite = parsePendingInvite({ kind: parameterKinds.get(name), token });
  if (!invite) return null;
  // Whatever the router parsed must be this same invite, and nothing else.
  for (const parameter of ["invite", "org-invite"] as const) {
    const routed = parameters[parameter];
    if (routed !== undefined && (parameter !== name || routed !== token)) {
      return null;
    }
  }
  return invite;
}

/**
 * Remove the bearer from navigation synchronously, before waiting on secure
 * storage. The capture promise keeps the snapshotted value alive without ever
 * publishing it through component state or rendered copy. A link that is not a
 * genuine invite is never captured: another invite may be waiting.
 */
export function bootstrapInviteLink(
  verified: PendingInvite | null,
  scrubRoute: () => void,
  capture: (invite: PendingInvite) => Promise<boolean>,
): Promise<boolean> {
  scrubRoute();
  return verified ? capture(verified) : Promise.resolve(false);
}
