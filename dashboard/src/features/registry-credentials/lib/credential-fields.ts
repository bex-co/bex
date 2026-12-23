import type { en } from "@/i18n";

/**
 * The rules bex-api applies to a registry credential's username and token
 * (lego/backend/internal/registrycreds: service.go `validateCredentialFields`),
 * checked in the Add and Edit dialogs so a refused value is marked in its field
 * in the person's language instead of an English toast after the click
 * (w21/053), and the form it compares hosts in. The server stays
 * authoritative; its Go test pins the same username and token vectors as
 * `__tests__/credential-fields.test.ts`.
 */
type Reason = keyof typeof en;

const utf8 = new TextEncoder();
const MAX_FIELD_BYTES = 253;
const MAX_SECRET_BYTES = 64 * 1024;

// The other spellings of Docker Hub the server folds to docker.io.
const DOCKER_HUB_ALIASES = new Set([
  "index.docker.io",
  "registry-1.docker.io",
  "registry.hub.docker.com",
]);

/**
 * The form bex-api compares registry hosts in (host.go
 * `canonicalRegistryHost`): a leading `https://` or `http://` dropped (in any
 * case), trailing slashes dropped, lowercased, Docker Hub's aliases folded.
 */
export function canonicalRegistryHost(raw: string): string {
  let host = raw.trim();
  const lower = host.toLowerCase();
  for (const scheme of ["https://", "http://"]) {
    if (lower.startsWith(scheme)) {
      host = host.slice(scheme.length);
      break;
    }
  }
  host = host.replace(/\/+$/, "").toLowerCase();
  return DOCKER_HUB_ALIASES.has(host) ? "docker.io" : host;
}

/** The username: no control characters (Unicode Cc), at most 253 bytes. */
export function usernameError(raw: string): Reason | null {
  const username = raw.trim();
  if (/\p{Cc}/u.test(username)) return "registryCredentials.usernameControl";
  return utf8.encode(username).length > MAX_FIELD_BYTES
    ? "registryCredentials.usernameTooLong"
    : null;
}

/** The password or token: at most 64 KiB. */
export function authTokenError(raw: string): Reason | null {
  return utf8.encode(raw.trim()).length > MAX_SECRET_BYTES
    ? "registryCredentials.authTokenTooLong"
    : null;
}
