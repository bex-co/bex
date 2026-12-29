import { errorCodeOf } from "../../common/apollo/error-code";
import { withinTimeLimit } from "../../common/time-limit";
import type { Translate } from "../../common/vocabulary";
import {
  isValidInviteSubject,
  parsePendingInvite,
  type InviteKind,
  type PendingInvite,
  type StoredInvite,
} from "./invite-token";
import type { InviteStore } from "./invite-storage";

export type AcceptedMembership = {
  kind: InviteKind;
  id: string;
  name: string | null;
};

/** What to call it on the screen. */
export const membershipName = ({ name, id }: AcceptedMembership): string =>
  name || id;

/** What an invite gives, read without accepting it. */
export type InvitePreview = {
  membership: AcceptedMembership;
  /** The name of who sent it, or else the email address. */
  inviter: string | null;
  /** The signed-in person belongs there already: nothing is left to accept. */
  alreadyMember: boolean;
};

export type InviteTerminalFailure =
  | "invalid"
  | "expired"
  | "already-accepted"
  | "plan-limit"
  | "authorization"
  | "email-mismatch"
  | "email-unverified"
  | "guest-limit"
  | "subject-changed"
  | "failed"
  | "storage";

export type InviteRetryableFailure = "transport" | "unavailable";

/** Why an invite can be accepted by no one any more. */
type SpentInvite = Extract<
  InviteTerminalFailure,
  "invalid" | "expired" | "already-accepted"
>;

export type InviteFlowState =
  | { status: "loading" }
  | { status: "empty" }
  | {
      status: "ready";
      kind: InviteKind;
      /** Missing until it is read; null when it could not be. */
      preview?: InvitePreview | null;
    }
  | { status: "accepting"; kind: InviteKind }
  | { status: "retryable"; kind: InviteKind; failure: InviteRetryableFailure }
  | {
      status: "accepted";
      membership: AcceptedMembership;
      refreshFailed: boolean;
      /** Nothing was accepted: the person belonged there before. */
      alreadyMember: boolean;
    }
  | { status: "terminal"; failure: InviteTerminalFailure };

export type InviteClient = {
  preview(invite: PendingInvite, signal: AbortSignal): Promise<InvitePreview>;
  accept(
    invite: PendingInvite,
    signal: AbortSignal,
  ): Promise<AcceptedMembership>;
};

/** How long one acceptance waits for its answer; it is never sent again. */
export const ACCEPT_LIMIT_MS = 15_000;

/** How long an invite waits to be named before it can be accepted without. */
export const PREVIEW_LIMIT_MS = 8_000;

export class InviteFlowController {
  private state: InviteFlowState = { status: "loading" };
  private pending: StoredInvite | null = null;
  private loadPromise?: Promise<void>;
  private acceptance?: Promise<void>;
  /** What `acceptance` sends, from the request until its outcome shows. */
  private sending?: { token: string; abort: AbortController };
  /** The read of what the invite on screen gives, while it runs. */
  private reading?: AbortController;
  private generation = 0;

  constructor(
    private readonly store: InviteStore,
    private readonly client: InviteClient,
    private readonly refreshWorkspaces: () => Promise<void>,
    private readonly onState: (state: InviteFlowState) => void = () => {},
    private readonly timeoutMs = ACCEPT_LIMIT_MS,
  ) {}

  getState(): InviteFlowState {
    return this.state;
  }

  bootstrap(subject: string | null): Promise<void> {
    return this.ensureLoaded().then(() => this.bindSubject(subject));
  }

  async capture(value: unknown, subject: string | null): Promise<boolean> {
    await this.ensureLoaded();
    const parsed = parsePendingInvite(value);
    if (!parsed || !isValidInviteSubject(subject)) {
      // What is not an invite must not cost the user one that is waiting.
      if (!this.pending)
        this.setState({ status: "terminal", failure: "invalid" });
      return false;
    }
    // The link of the invite being accepted, opened again.
    if (this.sending?.token === parsed.token) return true;
    this.detachAcceptance();
    this.setState({ status: "loading" });
    return this.hold({ version: 2, ...parsed, subject });
  }

  /**
   * Reads what the invite on screen gives, once, and ends one that is spent.
   * After any other failure it can still be accepted, without its names.
   */
  async readPreview(subject: string): Promise<void> {
    if (this.state.status !== "ready" || this.reading) return;
    if (this.state.preview !== undefined) return;
    const generation = this.generation;
    const abort = new AbortController();
    this.reading = abort;
    try {
      await this.bindSubject(subject);
      const pending = this.pending;
      if (this.generation !== generation || pending?.subject !== subject)
        return;
      const answer = await withinTimeLimit(
        (signal) =>
          this.client.preview(
            { kind: pending.kind, token: pending.token },
            signal,
          ),
        { signal: abort.signal, limitMs: PREVIEW_LIMIT_MS },
      ).catch(spentInvite);
      // By now it may be on its way, or not the one on screen.
      if (this.generation !== generation || this.state.status !== "ready")
        return;
      if (typeof answer === "string")
        await this.discard({ status: "terminal", failure: answer });
      else if (answer?.alreadyMember)
        await this.settle(pending, generation, answer.membership, true);
      else
        this.setState({
          status: "ready",
          kind: pending.kind,
          preview: answer,
        });
    } catch {
      if (this.generation === generation)
        await this.discard({ status: "terminal", failure: "storage" });
    } finally {
      if (this.reading === abort) this.reading = undefined;
    }
  }

  /** Accepts the invite on screen; there is none while a new one is secured. */
  accept(subject: string): Promise<void> {
    if (this.state.status === "loading") return Promise.resolve();
    if (this.acceptance) return this.acceptance;
    const promise = this.performAccept(subject).finally(() => {
      if (this.acceptance === promise) this.acceptance = undefined;
    });
    this.acceptance = promise;
    return promise;
  }

  /**
   * An ended session takes the invite bound to it. An unbound invite arrived
   * while no one was signed in: a stale session that fails to restore, or gives
   * way to the next sign-in, must not lose it.
   */
  async endSession(): Promise<void> {
    // Until the stored invite is read, there is none to judge.
    await this.ensureLoaded();
    if (this.pending?.subject === null) return;
    await this.clear();
  }

  async clear(): Promise<void> {
    this.invalidatePending();
    this.setState({ status: "empty" });
    await this.store.clear();
  }

  private ensureLoaded(): Promise<void> {
    this.loadPromise ??= this.load().finally(() => {
      // Keep a fulfilled/rejected promise as the one bootstrap result. A
      // storage error must not cause background retry loops around a bearer.
    });
    return this.loadPromise;
  }

  private async load(): Promise<void> {
    try {
      this.pending = await this.store.load();
      this.setState(
        this.pending
          ? { status: "ready", kind: this.pending.kind }
          : { status: "empty" },
      );
    } catch {
      this.pending = null;
      this.setState({ status: "terminal", failure: "storage" });
    }
  }

  private async bindSubject(subject: string | null): Promise<void> {
    if (!this.pending || subject === null) return;
    if (!isValidInviteSubject(subject)) {
      await this.discard({ status: "terminal", failure: "subject-changed" });
      return;
    }
    if (this.pending.subject && this.pending.subject !== subject) {
      await this.discard({ status: "terminal", failure: "subject-changed" });
      return;
    }
    if (this.pending.subject === null)
      await this.hold({ ...this.pending, subject });
  }

  /**
   * Secures an invite, then offers it. It is held in memory before the save, so
   * that a session that ends, or a newer invite, meanwhile decides what stays.
   */
  private async hold(invite: StoredInvite): Promise<boolean> {
    this.pending = invite;
    try {
      await this.store.save(invite);
    } catch {
      if (this.pending === invite)
        await this.discard({ status: "terminal", failure: "storage" });
      return false;
    }
    if (this.pending !== invite) {
      // The clear that dropped it may have run before this save did.
      if (!this.pending) await this.store.clear();
      return false;
    }
    if (this.state.status === "loading")
      this.setState({ status: "ready", kind: invite.kind });
    return true;
  }

  private async performAccept(subject: string): Promise<void> {
    const generation = this.generation;
    const isCurrent = () => this.generation === generation;
    await this.bindSubject(subject);
    const pending = this.pending;
    if (!isCurrent() || !pending || pending.subject !== subject) return;

    const abort = new AbortController();
    this.sending = { token: pending.token, abort };
    const timer = setTimeout(() => abort.abort(), Math.max(1, this.timeoutMs));
    this.setState({ status: "accepting", kind: pending.kind });
    try {
      const membership = await abortable(
        this.client.accept(
          { kind: pending.kind, token: pending.token },
          abort.signal,
        ),
        abort.signal,
      );
      await this.settle(pending, generation, membership, false);
    } catch (error) {
      if (!isCurrent()) return;
      const failure = classifyInviteAcceptanceError(error);
      if (failure === "transport" || failure === "unavailable") {
        this.setState({ status: "retryable", kind: pending.kind, failure });
      } else {
        await this.discard({ status: "terminal", failure });
      }
    } finally {
      clearTimeout(timer);
      if (isCurrent()) this.sending = undefined;
    }
  }

  /** The person belongs where the invite leads, so it has nothing left to give. */
  private async settle(
    pending: StoredInvite,
    generation: number,
    membership: AcceptedMembership,
    alreadyMember: boolean,
  ): Promise<void> {
    // A newer invite, even one still being saved, is not this one's to clear.
    if (this.pending === pending) {
      this.pending = null;
      await this.store.clear();
    }
    // Joined, whatever shows by now.
    let refreshFailed = false;
    try {
      await this.refreshWorkspaces();
    } catch {
      refreshFailed = true;
    }
    // A session that ended, or a newer invite, decides what shows now.
    if (this.generation === generation)
      this.setState({
        status: "accepted",
        membership,
        refreshFailed,
        alreadyMember,
      });
  }

  private async discard(state: InviteFlowState): Promise<void> {
    this.invalidatePending();
    const generation = this.generation;
    try {
      await this.store.clear();
    } catch {
      state = { status: "terminal", failure: "storage" };
    }
    // A session that ended, or a newer invite, decides what shows now.
    if (this.generation === generation) this.setState(state);
  }

  private invalidatePending(): void {
    this.sending?.abort.abort();
    this.detachAcceptance();
    this.pending = null;
  }

  /** An acceptance still running ends by itself, and shows nothing more. */
  private detachAcceptance(): void {
    this.generation += 1;
    this.reading?.abort();
    this.reading = undefined;
    this.acceptance = undefined;
    this.sending = undefined;
  }

  private setState(state: InviteFlowState): void {
    this.state = state;
    this.onState(state);
  }
}

/** Who invites to what, in one sentence. */
export function invitationText(
  t: Translate,
  { inviter, name }: { inviter: string | null; name: string },
): string {
  return inviter
    ? t("invite.received.from", { inviter, name })
    : t("invite.received.to", { name });
}

const retryableFailures: readonly string[] = ["transport", "unavailable"];

/** The copy that explains one classified failure. */
export function inviteFailureKey(
  failure: InviteTerminalFailure | InviteRetryableFailure,
): string {
  return retryableFailures.includes(failure)
    ? `invite.retryable.${failure}`
    : `invite.failures.${failure}`;
}

export function classifyInviteAcceptanceError(
  error: unknown,
): InviteTerminalFailure | InviteRetryableFailure {
  const facts = errorFacts(error);
  if (facts.codes.has("INVITE_INVALID")) {
    return "invalid";
  }
  if (facts.codes.has("INVITE_EXPIRED")) return "expired";
  if (facts.codes.has("INVITE_ALREADY_ACCEPTED")) return "already-accepted";
  if (facts.codes.has("INVITE_PLAN_LIMIT")) return "plan-limit";
  // Only the invited, verified email may join; each names what to do next, so
  // both are read before the plain 403.
  if (facts.codes.has("INVITE_EMAIL_MISMATCH")) return "email-mismatch";
  if (facts.codes.has("EMAIL_VERIFICATION_REQUIRED")) return "email-unverified";
  if (facts.codes.has("ORGANIZATION_GUEST_SINGLE_WORKSPACE")) {
    return "guest-limit";
  }
  if (
    facts.statuses.has(401) ||
    facts.statuses.has(403) ||
    facts.codes.has("UNAUTHENTICATED") ||
    facts.codes.has("FORBIDDEN")
  ) {
    return "authorization";
  }
  // Without an answer nobody refused, and the person may even have joined. That
  // is asked of the server's answer, not of the many ways to get none.
  if (
    !facts.answered ||
    facts.statuses.has(408) ||
    facts.codes.has("TIMEOUT")
  ) {
    return "transport";
  }
  if (
    facts.statuses.has(404) ||
    facts.statuses.has(429) ||
    [...facts.statuses].some((status) => status >= 500) ||
    facts.codes.has("NETWORK_ERROR") ||
    facts.codes.has("SERVICE_UNAVAILABLE")
  ) {
    return "unavailable";
  }
  return "failed";
}

/** The failure of a read that says the invite is spent; null for any other. */
function spentInvite(error: unknown): SpentInvite | null {
  const failure = classifyInviteAcceptanceError(error);
  switch (failure) {
    case "invalid":
    case "expired":
    case "already-accepted":
      return failure;
    default:
      return null;
  }
}

function abortable<T>(promise: Promise<T>, signal: AbortSignal): Promise<T> {
  if (signal.aborted) return Promise.reject(timeoutError());
  return new Promise<T>((resolve, reject) => {
    const abort = () => {
      signal.removeEventListener("abort", abort);
      reject(timeoutError());
    };
    signal.addEventListener("abort", abort, { once: true });
    promise.then(
      (value) => {
        signal.removeEventListener("abort", abort);
        resolve(value);
      },
      (error) => {
        signal.removeEventListener("abort", abort);
        reject(error);
      },
    );
  });
}

function timeoutError(): Error {
  return Object.assign(new Error("invite acceptance outcome is unknown"), {
    name: "TimeoutError",
  });
}

function errorFacts(error: unknown): {
  codes: Set<string>;
  statuses: Set<number>;
  /** The server answered with an error; a 2xx that says nothing is none. */
  answered: boolean;
} {
  const facts = {
    codes: new Set<string>(),
    statuses: new Set<number>(),
    answered: false,
  };
  const seen = new Set<unknown>();
  const visit = (value: unknown) => {
    if (!value || typeof value !== "object" || seen.has(value)) return;
    seen.add(value);
    const record = value as Record<string, unknown>;
    const code = errorCodeOf(record);
    if (code !== null) facts.codes.add(code.toUpperCase());
    for (const key of ["status", "statusCode"] as const) {
      const raw = record[key];
      if (typeof raw === "number") facts.statuses.add(raw);
      if (typeof raw === "string" && /^\d{3}$/.test(raw)) {
        facts.statuses.add(Number(raw));
      }
    }
    for (const key of ["extensions", "cause", "networkError"] as const) {
      visit(record[key]);
    }
    for (const key of ["errors", "graphQLErrors"] as const) {
      const nested = record[key];
      if (!Array.isArray(nested) || nested.length === 0) continue;
      facts.answered = true;
      nested.forEach(visit);
    }
  };
  visit(error);
  if ([...facts.statuses].some((status) => status >= 400))
    facts.answered = true;
  return facts;
}
