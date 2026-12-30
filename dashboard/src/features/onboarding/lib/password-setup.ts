// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import type { Session } from "@ory/client-fetch";
import { entryState, writeEntryState } from "@/common/lib/history-entry";
import { peekPendingInvite } from "@/common/lib/invite-token";
import { safeNext, withNext } from "@/common/lib/safe-next";
import { paymentSetupPath } from "./payment-setup";

/** The last step of an email sign-up: the password (ADR075 D8). */
export const PASSWORD_SETUP_PATH = "/setup/password";

/** The step's URL carrying the guarded deep link, as `paymentSetupPath`. */
export function passwordSetupPath(next?: string | null): string {
  return withNext(PASSWORD_SETUP_PATH, next);
}

/**
 * Whether this session's person still has to choose a password: they entered
 * the emailed sign-up code and nothing else since. Kratos records how a session
 * was signed in, and only a sign-up is signed in by `code` (bex has no sign-in
 * by code, and a recovery is `code_recovery`). Once the password is set the
 * page signs the same session in with it, which records `password` too, so the
 * session itself says when the step is done, on a reload or a later visit.
 */
export function passwordSetupRequired(
  session: Session | null | undefined,
): boolean {
  return signedInOnlyBy(session, "code");
}

/**
 * Whether "forgot password" signed this session in and the person has not
 * signed in any other way since. They came to choose a password in Account
 * Settings.
 */
export function signedInByRecovery(
  session: Session | null | undefined,
): boolean {
  return signedInOnlyBy(session, "code_recovery");
}

/** Whether `method` is the only first factor Kratos records on the session. */
function signedInOnlyBy(
  session: Session | null | undefined,
  method: string,
): boolean {
  const firstFactors = (session?.authentication_methods ?? []).filter(
    ({ aal }) => aal !== "aal2",
  );
  return (
    firstFactors.length > 0 &&
    firstFactors.every((factor) => factor.method === method)
  );
}

/**
 * Kratos lets a session change its password for this long after it was signed
 * in (`privileged_session_max_age`, its default). Past it, the person confirms
 * the email again instead.
 */
const PASSWORD_CHANGE_WINDOW_MS = 60 * 60_000;

/** Whether the session is too old for Kratos to take a password from it. */
export function passwordSetupExpired(
  authenticatedAtMs: number | undefined,
  now: number,
): boolean {
  return (
    authenticatedAtMs !== undefined &&
    now - authenticatedAtMs >= PASSWORD_CHANGE_WINDOW_MS
  );
}

const OAUTH_KEY = "bex.auth.oauth-continue";

/** How long the URL is followed. Hydra gives a sign-in 30 minutes from its
 *  start, and the email and the code have taken some of them. */
const OAUTH_CONTINUE_MS = 10 * 60_000;

/** Where an authorization goes on. */
interface OAuthContinue {
  url: string;
  at: number;
  /** The id of the session that the sign-up opened. */
  session: string;
}

type SessionId = string | undefined;

declare module "@tanstack/history" {
  interface HistoryState {
    /** See keepOAuthContinue. */
    oauthContinue?: OAuthContinue;
  }
}

function storeInTab(kept: Partial<OAuthContinue>): void {
  try {
    sessionStorage.setItem(OAUTH_KEY, JSON.stringify(kept));
  } catch {
    // Without storage the person lands in the dashboard, signed in, and the
    // client's next attempt needs no form.
  }
}

function storedInTab(): Partial<OAuthContinue> | null {
  try {
    return JSON.parse(sessionStorage.getItem(OAUTH_KEY) ?? "null");
  } catch {
    return null;
  }
}

/** What the tab or this page's history entry keeps for `session`, if it is not
 *  too old to work. */
function keptFor(session: SessionId, now: number): OAuthContinue | undefined {
  return [storedInTab(), entryState()?.oauthContinue].find(
    (kept): kept is OAuthContinue =>
      !!kept?.session &&
      kept.session === session &&
      now - (kept.at ?? 0) < OAUTH_CONTINUE_MS &&
      /^https?:/.test(kept.url ?? ""),
  );
}

/**
 * Where an authorization that began before the sign-up (the CLI, an agent)
 * goes on: Kratos accepts Hydra's login challenge with the code and names the
 * URL. The tab keeps it while the person chooses a password.
 *
 * It is for `session` alone, the one the sign-up opened, so neither another
 * account nor a sign-in after a sign-out gets it. Hydra decides whether the
 * authorization still goes on, and only in the browser that began it.
 */
export function rememberOAuthContinue(
  url: string,
  session: SessionId,
  now = Date.now(),
): void {
  storeInTab({ url, at: now, session });
}

/**
 * Has the password page keep it in its history entry as well, which a browser
 * that a phone ended brings back without the tab's storage (history-entry.ts),
 * and gives it back to the tab then. What is not for `session` goes.
 */
export function keepOAuthContinue(session: SessionId, now = Date.now()): void {
  const kept = keptFor(session, now);
  if (!kept) return forgetOAuthContinue();
  storeInTab(kept);
  writeEntryState({ oauthContinue: kept });
}

/** Has the page's entry forget it on the way to the sign-out page, which cannot
 *  reach the entries behind it. The tab still has it for whoever comes back. */
export function leaveOAuthContinueToTab(): void {
  if (entryState()?.oauthContinue) {
    writeEntryState({ oauthContinue: undefined });
  }
}

/** Drop it: it belongs to the sign-up it began in, never to the next account
 *  this tab signs up or in. */
export function forgetOAuthContinue(): void {
  leaveOAuthContinueToTab();
  try {
    sessionStorage.removeItem(OAUTH_KEY);
  } catch {
    // Nothing stored that could be read either.
  }
}

/** Read and clear it; undefined when there is none for `session` that could
 *  still work. */
export function takeOAuthContinue(
  session: SessionId,
  now = Date.now(),
): string | undefined {
  const kept = keptFor(session, now);
  forgetOAuthContinue();
  return kept?.url;
}

/** The auth page that sent the person to this step: a sign-in a client began. */
function authPage(next: string | undefined): string | undefined {
  const target = safeNext(next);
  return target.startsWith("/auth/") ? target : undefined;
}

/**
 * The step after the password: back to that auth page, or the payment step,
 * which carries `next` on.
 */
export function signUpNextStep(next: string | undefined): string {
  return authPage(next) ?? paymentSetupPath(next);
}

/**
 * Where a finished sign-up goes: the sign-in a client is waiting for, on the
 * page that sent the person here or at the authorization the sign-up began in;
 * an emailed invite's dialog over the dashboard home (w10/m1115); or the next
 * step.
 */
export function afterPasswordSetup(
  next: string | undefined,
  session: SessionId,
): string {
  const oauth = takeOAuthContinue(session);
  const waiting = authPage(next) ?? oauth;
  if (waiting) return waiting;
  return peekPendingInvite() ? "/" : signUpNextStep(next);
}
