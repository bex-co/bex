import {
  parsePendingInvite,
  type InviteKind,
  type PendingInvite,
} from "./invite-token";

export const VERIFIED_INVITE_ORIGIN = "https://dashboard.bex.co";
export const VERIFIED_INVITE_PATH = "/invite";
/** What an invite email links to: the token is the rest of the path. */
export const VERIFIED_INVITE_PATH_PREFIXES: readonly (readonly [
  prefix: string,
  kind: InviteKind,
])[] = [
  ["/team-invite/", "workspace"],
  ["/org-invite/", "organization"],
];

// Any scheme or host: verifiedInvite refuses the wrong ones, and none of them
// may leave a token in the route. The group is the path that carries its token
// in a parameter.
const inviteAddress =
  /^(?:https?:\/\/[^/]*\/+|(?:[a-z][a-z\d+.-]*:)?\/*)(?:(invite)\/*$|(?:team|org)-invite(?:\/|$))/i;

/**
 * The address the router opens for one the OS delivered. Every invite link opens
 * the invite screen without its token, which InviteProvider reads from the OS.
 */
export function inviteRouteAddress(address: string): string {
  return inviteAddress.test(address.split(/[?#]/, 1)[0])
    ? VERIFIED_INVITE_PATH
    : address;
}

const parameterKinds = new Map<string, InviteKind>([
  ["invite", "workspace"],
  ["org-invite", "organization"],
]);

/**
 * Whether the address names an invite, genuine or not. Any other address that
 * has such a parameter, a sign-in callback included, is not InviteProvider's.
 */
export function isInviteLink(linkingURL: string | null): linkingURL is string {
  if (linkingURL === null) return false;
  const [path, ...parameters] = linkingURL.split(/[?#]/);
  const address = inviteAddress.exec(path);
  if (!address?.[1]) return address !== null;
  return parameters.some((part) =>
    [...new URLSearchParams(part).keys()].some((name) =>
      parameterKinds.has(name),
    ),
  );
}

/**
 * Accept only the OS-verified HTTPS links. An emailed link is exactly its path
 * and token. On `/invite`, the token is the one parameter, in the query or in
 * the fragment, and a link that has both is refused.
 */
export function verifiedInvite(linkingURL: string): PendingInvite | null {
  for (const [prefix, kind] of VERIFIED_INVITE_PATH_PREFIXES) {
    const base = `${VERIFIED_INVITE_ORIGIN}${prefix}`;
    if (linkingURL.startsWith(base)) {
      return parsePendingInvite({ kind, token: linkingURL.slice(base.length) });
    }
  }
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
  const [, parameters, ...more] = linkingURL.split(/[?#]/);
  const entries = [...new URLSearchParams(parameters)];
  if (more.length > 0 || entries.length !== 1) return null;
  const [name, token] = entries[0];
  return parsePendingInvite({ kind: parameterKinds.get(name), token });
}
