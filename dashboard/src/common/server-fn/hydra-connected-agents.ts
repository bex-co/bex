import type { OAuth2Api, OAuth2ConsentSession } from "@ory/client-fetch";
import {
  hydraAdmin,
  listConsentSessions,
} from "@/common/server-fn/hydra-admin";
import {
  emailUnverified,
  fetchSession,
  sessionUnavailable,
} from "@/common/server-fn/session";
import { emailVerificationRequired } from "@/features/onboarding/lib/email-verification";
import { isSameOrigin } from "@/common/server-fn/same-origin";
import { config } from "@/config/config";
import { ssrForwardedHeaders } from "@/common/apollo/factory.server";
import {
  boundedJsonErrorResponse,
  readBoundedJson,
} from "@/common/server-fn/bounded-body";
import { safeHttpHref } from "@/common/lib/external-url";

// The revoke body is a tiny RevokeRequest object — bound it before buffering
// (codex-security #11): request.json() has no ceiling and Content-Length can be
// omitted on a chunked/HTTP-2 body.
const AGENTS_BODY_MAX = 1 << 14; // 16 KiB

// Settings → Security & Compliance "Connected agents" card (docs/ADR012-auth.md
// §7, w4/m18): everything that can currently act as the signed-in human via a
// Hydra-issued OAuth2 access token — the flip side of `hydra-consent.ts`'s
// accept call. Hydra tracks one consent session per (subject, client, login
// session); `listConnectedAgents` merges those into one row per client so a
// user sees "ChatGPT" once, not once per time they approved it.
//
// SERVER-ONLY, same discipline as `hydra-consent.ts`: reached exclusively via
// the `/api/connected-agents` route's server handlers (dynamic import), so
// neither the admin client nor `HYDRA_ADMIN_URL` reach the client bundle.

export type ConnectedAgentView = {
  clientId: string;
  clientName: string;
  clientUri?: string;
  scopes: string[];
  /** RFC 3339 of the most recent consent grant for this client, or null if Hydra didn't say. */
  grantedAt: string | null;
};

/** Whose agents these are, as `subject` (null when signed out), or the answer to
 * a session that could not be checked or whose email is not verified. */
async function subjectFor(
  request: Request,
): Promise<{ subject: string | null } | Response> {
  const state = await fetchSession(request.headers.get("cookie") ?? "");
  if (state === "unknown") return sessionUnavailable();
  if (emailVerificationRequired(state.session)) return emailUnverified();
  return { subject: state.session?.identity?.id ?? null };
}

/** The later of two RFC 3339 grant dates, treating null as "unknown, not later." */
function laterGrant(a: string | null, b: string | null): string | null {
  if (!a) return b;
  if (!b) return a;
  return a > b ? a : b;
}

type Accumulator = {
  clientName: string;
  clientUri?: string;
  scopes: Set<string>;
  grantedAt: string | null;
};

/** One row per client_id: union the granted scopes, keep the latest grant date. */
function mergeByClient(sessions: OAuth2ConsentSession[]): ConnectedAgentView[] {
  const byClient = new Map<string, Accumulator>();
  for (const s of sessions) {
    const client = s.consent_request?.client;
    const clientId = client?.client_id;
    if (!clientId) continue;
    const grantedAt = s.handled_at ? s.handled_at.toISOString() : null;

    const existing = byClient.get(clientId);
    if (existing) {
      for (const scope of s.grant_scope ?? []) existing.scopes.add(scope);
      existing.grantedAt = laterGrant(existing.grantedAt, grantedAt);
    } else {
      byClient.set(clientId, {
        clientName: client.client_name || clientId,
        // client_uri comes from the client's own record and is
        // rendered as a live anchor href on the connected-agents settings row.
        // Drop any non-http(s) scheme so the row renders the client name as
        // plain text rather than a hostile link (round-21 finding 5).
        clientUri: safeHttpHref(client.client_uri),
        scopes: new Set(s.grant_scope ?? []),
        grantedAt,
      });
    }
  }
  return [...byClient.entries()]
    .map(([clientId, acc]) => ({
      clientId,
      clientName: acc.clientName,
      clientUri: acc.clientUri,
      scopes: [...acc.scopes],
      grantedAt: acc.grantedAt,
    }))
    .sort((a, b) => (b.grantedAt ?? "").localeCompare(a.grantedAt ?? ""));
}

/** Every OAuth2 client the signed-in human has granted consent to, newest first. */
export async function listConnectedAgents(request: Request): Promise<Response> {
  const caller = await subjectFor(request);
  if (caller instanceof Response) return caller;
  const { subject } = caller;
  if (!subject) return Response.json([]);

  const hydra = hydraAdmin();
  if (!hydra) {
    return new Response("consent provider not configured", { status: 503 });
  }

  try {
    const sessions = await listConsentSessions(hydra, subject);
    return Response.json(mergeByClient(sessions));
  } catch {
    return new Response("failed to list connected agents", { status: 502 });
  }
}

/** What a revoke asks for: one client's access, or every client's. */
export type RevokeRequest = { clientId: string } | { allClients: true };

/** The request a body makes, or null when it names neither or both. */
function revokeRequest(body: {
  clientId?: string;
  allClients?: boolean;
}): RevokeRequest | null {
  const allClients = body.allClients === true;
  if (allClients === Boolean(body.clientId)) return null;
  return body.clientId ? { clientId: body.clientId } : { allClients: true };
}

/** How long Disconnect all waits for the names of what it is about to end. */
const LISTING_TIMEOUT_MS = 3000;

/**
 * Ends every client's access at once: Hydra deletes all of the subject's
 * consent sessions, the ones it does not list included. Answers the clients it
 * did list, for bex-api to record by name. A listing that fails or stalls only
 * leaves them unnamed: it must not keep the access alive.
 */
async function revokeAllClients(
  hydra: OAuth2Api,
  subject: string,
): Promise<string[]> {
  const listed = await listConsentSessions(hydra, subject, {
    signal: AbortSignal.timeout(LISTING_TIMEOUT_MS),
  }).catch(() => []);
  await hydra.revokeOAuth2ConsentSessions({ subject, all: true });
  return mergeByClient(listed).map((agent) => agent.clientId);
}

/**
 * Revokes every consent session the subject granted a given client —
 * invalidating all of that client's outstanding access tokens (Hydra's own
 * semantics for `revokeOAuth2ConsentSessions` with `subject` + `client`) — or,
 * for `{ allClients: true }`, every client's.
 */
export async function revokeConnectedAgent(
  request: Request,
): Promise<Response> {
  const url = new URL(request.url);
  if (!isSameOrigin(request, url)) {
    return new Response("revoke refused: cross-site request", { status: 403 });
  }

  const caller = await subjectFor(request);
  if (caller instanceof Response) return caller;
  const { subject } = caller;
  if (!subject) return new Response("no session", { status: 401 });

  let asked: RevokeRequest | null;
  try {
    asked = revokeRequest(await readBoundedJson(request, AGENTS_BODY_MAX));
  } catch (err) {
    return boundedJsonErrorResponse(err);
  }
  if (!asked) {
    return new Response("name one clientId, or allClients", { status: 400 });
  }

  const hydra = hydraAdmin();
  if (!hydra) {
    return new Response("consent provider not configured", { status: 503 });
  }

  try {
    let report: RevokeRequest & { clientIds?: string[] } = asked;
    if ("allClients" in asked) {
      const clientIds = await revokeAllClients(hydra, subject);
      report = { ...asked, clientIds };
    } else {
      const client = asked.clientId;
      await hydra.revokeOAuth2ConsentSessions({ subject, client });
    }
    // Advances every replica's revocation marker and records Render's
    // RevokeOAuthAccessEvent in each of the member's workspaces (w4/m454),
    // with the member's cookie and where they are, as an SSR query sends.
    const marker = await fetch(`${config.ssrApiBaseUrl}/v1/oauth/revocations`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        ...ssrForwardedHeaders(
          (name) => request.headers.get(name) ?? undefined,
        ),
      },
      body: JSON.stringify(report),
    });
    if (!marker.ok) {
      return new Response("revoke propagation failed", { status: 502 });
    }
    return new Response(null, { status: 204 });
  } catch {
    return new Response("revoke failed", { status: 502 });
  }
}
