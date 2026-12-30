import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import type {
  LoginFlow,
  RegistrationFlow,
  RecoveryFlow,
  VerificationFlow,
  SettingsFlow,
  FrontendApi,
  UiText,
} from "@ory/client-fetch";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import { oryErrorInfo } from "@/common/lib/ory/errors";
import {
  dropFromEntry,
  FLOW_OVER,
  flowInEntry,
  keepInEntry,
} from "@/common/lib/ory/flow-in-entry";
import { purposeOf, type Flow } from "@/common/lib/ory/flow-submit";
import { KRATOS_PUBLIC_URL } from "@/common/lib/ory/config";
import { safeNext } from "@/common/lib/safe-next";
import { appSignInChallenge, EMPTY_LOGIN_SEARCH } from "@/common/lib/auth/auth";
import {
  fetchSession,
  invalidateSessionCache,
} from "@/common/server-fn/session";
import { sessionTraitEmail } from "@/features/onboarding/lib/email-verification";

type OryFlowMap = {
  login: LoginFlow;
  registration: RegistrationFlow;
  recovery: RecoveryFlow;
  verification: VerificationFlow;
  settings: SettingsFlow;
};

/** Kratos UI-node groups that represent a second factor (docs/ADR012-auth.md § MFA). */
const SECOND_FACTOR_GROUPS = new Set(["totp", "webauthn", "lookup_secret"]);

/**
 * A flow Kratos minted for aal2 that has nothing to challenge with: an identity
 * with no second factor yields a "complete the second authentication challenge"
 * flow whose only node is the CSRF token. That card would be empty, so the caller
 * navigates on rather than render it. (Only a hand-typed `?aal=aal2` reaches this
 * — the auth guard asks for a step-up solely when whoami says one is owed.)
 *
 * Keyed on the flow's own `requested_aal`, not on the `aal` we asked for: a
 * step-up with no session behind it falls back to a first-factor flow, and that
 * flow must not be judged by this rule.
 */
function isEmptyStepUp(flow: LoginFlow): boolean {
  return (
    flow.requested_aal === "aal2" &&
    !(flow.ui?.nodes ?? []).some((node) => SECOND_FACTOR_GROUPS.has(node.group))
  );
}

/**
 * Per-tab persistence of the active flow id, so a mid-form reload (or the
 * two-step recovery flow's email → code hop) resumes the same flow instead
 * of starting over. sessionStorage (not localStorage): flows are per-tab,
 * short-lived state — sharing them across tabs would cross CSRF contexts.
 */
const storageKey = (kind: keyof OryFlowMap) => `bex.ory-flow.${kind}`;

function readStoredFlowId(kind: keyof OryFlowMap): string | null {
  try {
    return window.sessionStorage.getItem(storageKey(kind));
  } catch {
    return null; // storage disabled (private mode etc.) — degrade to in-memory only
  }
}

function writeStoredFlowId(kind: keyof OryFlowMap, id: string | null) {
  try {
    if (id === null) window.sessionStorage.removeItem(storageKey(kind));
    else window.sessionStorage.setItem(storageKey(kind), id);
  } catch {
    // storage disabled — flow still lives in React state for this mount
  }
}

/** Has the flow's page resume this one when it next opens. */
export function storeOryFlow(kind: keyof OryFlowMap, id: string) {
  writeStoredFlowId(kind, id);
}

/** Call from a flow's onSuccess so the next visit doesn't retry a used-up flow id. */
export function clearStoredOryFlow(kind: keyof OryFlowMap) {
  writeStoredFlowId(kind, null);
  dropFromEntry(kind);
}

/**
 * Kratos's message on the flow it gives in place of one that is over. Ory
 * Elements has the same words for each kind: "The interaction expired. Please
 * try again."
 */
const EXPIRED: UiText = {
  id: 4040001,
  type: "error",
  text: "The interaction expired. Please try again.",
};

function sayExpired<F extends { ui: { messages?: UiText[] } }>(flow: F): F {
  return { ...flow, ui: { ...flow.ui, messages: [EXPIRED] } };
}

/**
 * Whether `flow`, known from the tab or the history entry, is for what this
 * page's address names: an app's request, or the page to go on to. An address
 * that Kratos made names neither, and the flow then knows.
 */
function isFor(
  flow: Pick<Flow, "oauth2_login_challenge" | "return_to">,
  { app, page }: { app?: string; page?: string },
): boolean {
  const { login_challenge, next = "/" } = purposeOf(flow);
  return app ? login_challenge === app : !page || next === page;
}

function getFlow<K extends keyof OryFlowMap>(
  api: FrontendApi,
  kind: K,
  id: string,
  limit: RequestInit | undefined,
): Promise<OryFlowMap[K]> {
  const req =
    kind === "login"
      ? api.getLoginFlow({ id }, limit)
      : kind === "registration"
        ? api.getRegistrationFlow({ id }, limit)
        : kind === "recovery"
          ? api.getRecoveryFlow({ id })
          : kind === "verification"
            ? api.getVerificationFlow({ id })
            : api.getSettingsFlow({ id });
  return req as Promise<OryFlowMap[K]>;
}

/**
 * How a flow can be asked for. `loginChallenge` (login/registration) links it to
 * a Hydra OAuth2 authorization request, which Kratos's native `oauth2_provider`
 * integration then accepts itself (docs/ADR012-auth.md, w4/m9); `aal: "aal2"`
 * (login) asks for the second-factor challenge against the live session instead
 * of a password form (§ MFA, w4/m11) — the caller passes it because the session
 * fetch said a factor is owed, not on a hunch (w4/m17).
 *
 * A named bag, not positional args: the retry cascade below re-mints a flow with
 * whichever one of these Kratos objected to dropped, and `{ ...ask, aal: undefined }`
 * says which far better than counting `undefined`s into an argument list.
 */
type FlowAsk = { returnTo?: string; loginChallenge?: string; aal?: string };

/**
 * How long Kratos may take to give a flow that carries a challenge. It asks
 * Hydra first: about 3 s of tries while Hydra refuses connections, 93 s while it
 * takes them and never answers, and v26.2.0 has no setting for either.
 */
const CHALLENGE_DEADLINE_MS = 10_000;

/** Kratos stops asking Hydra as soon as the browser hangs up. */
const challengeLimit = (loginChallenge: string | undefined) =>
  loginChallenge
    ? { signal: AbortSignal.timeout(CHALLENGE_DEADLINE_MS) }
    : undefined;

const statusOf = (err: unknown) =>
  (err as { response?: Response } | null)?.response?.status;

/** Whether nobody answered: no response in time, or a 5xx, which is how Kratos
 * v26.2.0 says that it got nothing from Hydra. */
function isUnanswered(err: unknown): boolean {
  const status = statusOf(err);
  return status === undefined || status >= 500;
}

/** Why an app's request (a `login_challenge`) has no form to show. */
export type NoFlow = "unavailable" | "ended";

/** Why a reset has no form to show: Kratos resets no password in a browser that
 *  is signed in, here as this account. */
export type SignedIn = { signedInAs: string };

/**
 * Creates a fresh flow via AJAX. Kratos's `/self-service/{kind}/browser`
 * endpoints return the flow as JSON (no redirect) when called via fetch —
 * the same call opened as a link would 303 back to us with `?flow=` in the
 * URL, which is exactly what this hook exists to avoid. Anti-CSRF cookies
 * still get set: auth and dashboard share a site (bex.co / localhost), so
 * the browser sends them on Ory Elements' subsequent form-submit fetches.
 *
 * Resolves to `null` when Kratos has no flow to give (see `bootstrapViaKratos`).
 */
function createFlow<K extends keyof OryFlowMap>(
  api: FrontendApi,
  kind: K,
  { returnTo, loginChallenge, aal }: FlowAsk,
): Promise<OryFlowMap[K] | null> {
  const limit = challengeLimit(loginChallenge);
  const req =
    kind === "login"
      ? api.createBrowserLoginFlow({ returnTo, loginChallenge, aal }, limit)
      : kind === "registration"
        ? api.createBrowserRegistrationFlow({ returnTo, loginChallenge }, limit)
        : kind === "recovery"
          ? api.createBrowserRecoveryFlow({ returnTo })
          : kind === "verification"
            ? api.createBrowserVerificationFlow({ returnTo })
            : api.createBrowserSettingsFlow({ returnTo });
  return req as Promise<OryFlowMap[K] | null>;
}

/**
 * Asks Kratos for the same flow again, but as a plain browser navigation — no
 * `Accept: application/json` — so it may answer with a redirect instead of a flow
 * body. Two things arrive here:
 *
 * - **The OAuth2 short-circuit (w4/m17).** A browser that already holds a session
 *   Kratos can accept the login challenge against gets no flow at all over AJAX:
 *   Kratos v26.2.0, which production runs, answers `400 session_already_available`
 *   (handled below), and v1.3.1 answered `200` with a body of literally `null` —
 *   nothing to render, and an AJAX call cannot be redirected. Asked as a browser,
 *   the very same URL 303s straight to Hydra's continue URL and the authorization
 *   goes through with no login UI. Rendering the `null` instead is what used to
 *   strand an already-signed-in user on the login page's skeleton, forever.
 * - **The escape hatch.** Any AJAX bootstrap we couldn't make sense of. Kratos
 *   303s back here with `?flow=` appended, which the hook adopts and scrubs.
 *
 * Every param the AJAX call carried rides along: dropping the challenge here
 * would silently abandon the authorization the user is in the middle of.
 */
function bootstrapViaKratos(
  kind: keyof OryFlowMap,
  { returnTo, loginChallenge, aal }: FlowAsk,
) {
  const params = new URLSearchParams(returnTo ? { return_to: returnTo } : {});
  if (loginChallenge) params.set("login_challenge", loginChallenge);
  if (aal) params.set("aal", aal);
  window.location.href = `${KRATOS_PUBLIC_URL}/self-service/${kind}/browser?${params}`;
}

/**
 * Provides (client-side) the Ory Kratos self-service flow this page renders,
 * keeping the flow reference OUT of the address bar:
 *
 * - No known flow → mint one via AJAX (`createBrowser*Flow`), hold it in
 *   React state + sessionStorage. The URL never changes.
 * - `?flow=` present in the URL (arrivals we don't control: recovery /
 *   verification email links, OIDC round trips, Ory Elements' own
 *   expired-mid-submit restart, legacy bookmarks) → persist the id to
 *   sessionStorage, then strip the param with a replace-navigation; the
 *   effect re-runs and loads the flow from storage. One-shot, leaves a
 *   clean URL and an intact back-button.
 *   A reset's flow, and the settings flow that Kratos opens after its code, go
 *   to the history entry instead: they can lead on to an app or a page, and must
 *   not be found by a later visit of the tab.
 * - The page waits for a code → its history entry knows the flow too, and goes
 *   on with it when the browser comes back without its sessionStorage, or when
 *   an app's sign-up is loaded again (flow-in-entry.ts).
 * - Stored/inbound id turns out expired, used, or foreign → silently fall
 *   through to minting a fresh flow. A days-old bookmark just works. Only a page
 *   that waited for a code says that it expired, and one whose form was sent and
 *   is over (`FLOW_OVER` in place of the id).
 * - Kratos declines to hand back a flow at all — because the browser's existing
 *   session already answers the question being asked (an OAuth2 login challenge
 *   it can accept outright) → `bootstrapViaKratos` re-asks as a browser, and
 *   Kratos redirects the flow onward instead of describing it.
 * - Nobody answers for the `loginChallenge` → `"unavailable"`. The app's request
 *   is still open, so the page offers the same address again and signs nobody in
 *   to the dashboard instead.
 * - Hydra no longer takes the `loginChallenge`, or does not know it → `"ended"`.
 *   Only the app can ask again, and a sign-in here would end at the dashboard
 *   without a word to it.
 * - A reset in a browser that is signed in → `SignedIn`. Going on to `returnTo`
 *   would look as if the password had been reset.
 *
 * `returnTo` must NOT be this page's own URL: Kratos short-circuits flow
 * creation when a valid session exists (`session_already_available`) and
 * we navigate to `returnTo` — pointing it back at an auth page would loop.
 * Account Settings is no auth page: its flow needs the session.
 */
export interface UseOryFlowOptions {
  /** Where to land after the flow succeeds (must not be an auth page), if the
   *  page's address names it: "/" unless given. */
  returnTo?: string;
  /** Hydra OAuth2 challenge linking this flow to an authorization request (w4/m9). */
  loginChallenge?: string;
  /**
   * Assurance level to request (login only). `"aal2"` renders the second-factor
   * challenge against the live session: the caller passes it because the session
   * fetch reported `session_aal2_required` — this hook does not guess (w4/m17).
   */
  aal?: "aal2";
}

export function useOryFlow<K extends "login" | "registration">(
  kind: K,
  flowIdFromUrl: string | undefined,
  options?: UseOryFlowOptions,
): OryFlowMap[K] | NoFlow | null;
export function useOryFlow(
  kind: "recovery",
  flowIdFromUrl: string | undefined,
  options?: Pick<UseOryFlowOptions, "returnTo">,
): RecoveryFlow | SignedIn | null;
export function useOryFlow<K extends keyof OryFlowMap>(
  kind: K,
  flowIdFromUrl: string | undefined,
  options?: Pick<UseOryFlowOptions, "returnTo">,
): OryFlowMap[K] | null;
export function useOryFlow<K extends keyof OryFlowMap>(
  kind: K,
  flowIdFromUrl: string | undefined,
  { returnTo, loginChallenge, aal }: UseOryFlowOptions = {},
): OryFlowMap[K] | NoFlow | SignedIn | null {
  const [flow, setFlow] = useState<OryFlowMap[K] | NoFlow | SignedIn | null>(
    null,
  );
  const navigate = useNavigate();

  useEffect(() => {
    let cancelled = false;

    // `returnTo` reaches here straight from the URL (`?next=`), so normalize it
    // to a same-origin relative path before it becomes either the Kratos
    // return_to or a navigate href — an external value is an open redirect
    // (safe-next.ts). The absolute form handed to Kratos is thus always
    // same-origin too.
    const safeReturnTo = safeNext(returnTo, window.location.origin);
    // The app's request that this visit is for. A reset names it in the address
    // that it goes on to.
    const resetFor = appSignInChallenge(safeReturnTo);
    const app = loginChallenge ?? resetFor;
    // The page that a sign-in's or a reset's address names. A sign-up goes on
    // with the tab's flow whatever page that is for, since a new one needs
    // another code, and in Account Settings a reset's flow has a page of its own.
    const page =
      returnTo !== undefined && (kind === "login" || kind === "recovery")
        ? safeReturnTo
        : undefined;

    // Inbound ?flow= — adopt it, then scrub the URL. The search-param change
    // re-runs this effect, which then loads the id from sessionStorage or from
    // the history entry.
    if (flowIdFromUrl) {
      const forEntry =
        flowIdFromUrl === FLOW_OVER ||
        kind === "recovery" ||
        kind === "settings";
      // An app's flow is not for the tab (see `bound`).
      writeStoredFlowId(kind, forEntry || app ? null : flowIdFromUrl);
      void navigate({
        to: ".",
        search: (prev: Record<string, unknown>) => ({
          ...prev,
          flow: undefined,
        }),
        ...(forEntry && { state: { oryFlow: { kind, id: flowIdFromUrl } } }),
        replace: true,
      });
      return;
    }

    const api = createFrontendApi();
    const ask: FlowAsk = {
      returnTo: new URL(safeReturnTo, window.location.origin).toString(),
      loginChallenge,
      aal,
    };

    // Already signed in with nothing more to prove — go where the user was
    // headed. It goes in `href`, not `to`: returnTo is an arbitrary href and may
    // carry a query string (`/auth/consent?consent_challenge=…`), which `to`
    // would swallow into the pathname. The server answers an app's request for
    // someone signed in (hydra-login.ts), so that address is loaded.
    const goToReturnTo = () =>
      resetFor
        ? window.location.replace(safeReturnTo)
        : void navigate({ to: "/", href: safeReturnTo, replace: true });
    const handBackToKratos = () => bootstrapViaKratos(kind, ask);
    // Kratos gives no flow to a browser that is signed in. A reset says so, if
    // the account can be named: one that owes its second factor cannot, and is
    // asked for that on the way.
    const goOnSignedIn = async () => {
      if (kind === "recovery") {
        invalidateSessionCache();
        const now = await fetchSession();
        if (cancelled) return;
        const email =
          now === "unknown" ? undefined : sessionTraitEmail(now.session);
        if (email) {
          // The page says why there is no form, so the next form need not.
          dropFromEntry(kind);
          setFlow({ signedInAs: email });
          return;
        }
      }
      goToReturnTo();
    };

    async function load() {
      // An app's request (an OAuth2 authorization in progress,
      // docs/ADR012-auth.md, w4/m9), an `aal` step-up and a reset for a page bind
      // the flow to *this* visit — to Hydra's request, to the live session, or to
      // what the reset goes on to. None may resume a flow stored for the tab, and
      // none is stored there: a later ordinary visit must start its own flow. The
      // history entry is the visit, so what an app's sign-up left there goes on.
      const bound = Boolean(
        app || aal || (kind === "recovery" && safeReturnTo !== "/"),
      );
      const stored = bound ? null : readStoredFlowId(kind);
      let expired = flowInEntry(kind) === FLOW_OVER;
      const inEntry = aal || expired ? null : flowInEntry(kind);
      const knownId = stored ?? inEntry;
      if (knownId) {
        try {
          const existing = await getFlow(
            api,
            kind,
            knownId,
            challengeLimit(loginChallenge),
          );
          if (
            isFor(existing, { app, page }) &&
            (stored || existing.state !== "passed_challenge")
          ) {
            keepInEntry(kind, existing);
            if (!cancelled) setFlow(existing);
            return;
          }
        } catch (err) {
          if (loginChallenge && isUnanswered(err)) {
            if (!cancelled) setFlow("unavailable");
            return;
          }
        }
        clearStoredOryFlow(kind); // expired/used/foreign — mint fresh
        // The person was in the middle of it, so the new form says why. Account
        // Settings waits for nothing.
        expired = knownId === inEntry && kind !== "settings";
      }

      try {
        let fresh: OryFlowMap[K] | null;
        try {
          fresh = await createFlow(api, kind, ask);
        } catch (err) {
          const { id, redirectBrowserTo } = await oryErrorInfo(err);
          if (cancelled) return;
          if (id === "browser_location_change_required" && redirectBrowserTo) {
            // Kratos wants the browser elsewhere. Ory Elements' own submits are
            // what usually provoke this; flow *creation* no longer does (v26.2.0
            // answers the OAuth2 short-circuit with `session_already_available`
            // and v1.3.1 with `200 null` instead — see bootstrapViaKratos).
            // Honored anyway: if Kratos names a destination, going there is
            // always right, and older versions do name one here.
            window.location.href = redirectBrowserTo;
            return;
          }
          if (id === "session_already_available") {
            // A live session refuses a login flow. With an authorization riding
            // on this visit, hand the challenge back to Kratos — it accepts it
            // against that very session when asked as a browser (navigating to
            // returnTo would abandon the authorization). Otherwise the user is
            // simply signed in with nothing left to prove: any second factor owed
            // would already have been asked for by `aal`, because the session
            // fetch knows — this hook no longer probes for it (w4/m17).
            if (loginChallenge) handBackToKratos();
            else await goOnSignedIn();
            return;
          }
          if (id === "session_aal1_required") {
            // An `aal=aal2` step-up with no session behind it — a stale link, or
            // a session that expired between the guard's whoami and this call.
            // Nothing to step up: start an ordinary login.
            fresh = await createFlow(api, kind, { ...ask, aal: undefined });
          } else if (id === "self_service_flow_return_to_forbidden") {
            // Kratos rejects return_to values missing from its
            // allowed_return_urls (e.g. localhost dev against an environment
            // that doesn't allowlist it) — the flow itself still works
            // without one, so retry rather than fail the page.
            fresh = await createFlow(api, kind, {
              ...ask,
              returnTo: undefined,
            });
          } else {
            throw err;
          }
        }
        if (cancelled) return;
        if (!fresh) {
          handBackToKratos(); // `200 null` — see bootstrapViaKratos (w4/m17)
          return;
        }
        if (isEmptyStepUp(fresh as LoginFlow)) {
          goToReturnTo();
          return;
        }
        if (!bound) writeStoredFlowId(kind, fresh.id);
        if (expired) dropFromEntry(kind);
        setFlow(expired ? sayExpired(fresh) : fresh);
      } catch (err) {
        // What is not handled inline: a *retry* failed, nobody answered, or
        // Hydra refused the challenge.
        const { id } = await oryErrorInfo(err);
        if (cancelled) return;
        if (loginChallenge && isUnanswered(err)) {
          setFlow("unavailable");
          return;
        }
        if (loginChallenge && !id && statusOf(err) === 400) {
          setFlow("ended"); // Kratos v26.2.0 names no id for Hydra's refusal
          return;
        }
        if (id === "session_already_available") {
          // The retry without the return address met the live session this
          // browser holds: signed in, nothing to prove.
          await goOnSignedIn();
          return;
        }
        if (id === "session_inactive") {
          // Settings without a session — sign in first.
          void navigate({
            to: "/auth/login",
            search: EMPTY_LOGIN_SEARCH,
            replace: true,
          });
          return;
        }
        // Unknown failure — fall back to Kratos's redirect-based bootstrap
        // (readds ?flow= for this one attempt, but keeps the page usable).
        handBackToKratos();
      }
    }

    void load();
    return () => {
      cancelled = true;
    };
  }, [kind, flowIdFromUrl, returnTo, navigate, loginChallenge, aal]);

  return flow;
}
