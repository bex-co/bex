import { AuthFailure, authFailureCode } from "./errors";
import type { MobileConfig } from "./config";
import {
  openSession,
  type AccountChoice,
  type AuthState,
  type AuthStorage,
  type OAuthTokenSet,
  type OAuthTransport,
  type RevocableGrant,
  type SessionCleanup,
  type StoredSession,
} from "./types";

type Listener = (state: AuthState) => void;
type SessionClearHook = (session: StoredSession | null) => Promise<void> | void;

const MAX_UNREVOKED = 8;
/** How long before its end a token is replaced. */
const REFRESH_AHEAD_MS = 30_000;

const noCleanup: SessionCleanup = {
  clearLocal: async () => {},
  release: async () => {},
};

const noAccountChoice: AccountChoice = {
  needed: async () => false,
  mark: async () => {},
  clear: async () => {},
};

export class SessionManager {
  private state: AuthState = { status: "loading" };
  private current: StoredSession | null = null;
  private listeners = new Set<Listener>();
  private restorePromise?: Promise<void>;
  private refreshPromise?: Promise<StoredSession>;
  private establishPromise?: Promise<void>;
  private sessionClearHooks = new Set<SessionClearHook>();
  /**
   * Monotonic auth epoch. Bumped the instant a session ends or a new one is
   * established, so a restore or token refresh that started under an earlier
   * epoch can detect that the session it belonged to is gone and refuse to
   * resurrect it (see refreshCurrent). Never decremented.
   */
  private authGeneration = 0;
  /** An access token that has to be replaced before anything else is sent. */
  private spent: string | null = null;
  /** Log outs so far. A sign-in begun before the last one is dropped. */
  private signOuts = 0;
  /** The steps that write the stored session and publish it take turns. */
  private turn: Promise<unknown> = Promise.resolve();
  /** The last removal of stored session data; a new session waits for it. */
  private clearing: Promise<void> = Promise.resolve();
  /**
   * Refresh tokens of ended sessions that the server has not confirmed as
   * revoked. In memory only: a Log out leaves no token on the phone, so what is
   * still here when the app closes can only be ended from the dashboard.
   */
  private unrevoked = new Set<string>();

  constructor(
    private readonly storage: AuthStorage,
    private readonly transport: OAuthTransport,
    private readonly config: MobileConfig,
    private readonly now: () => number,
    private readonly newSessionId: () => string,
    private readonly onBoundaryReset: () => Promise<void> = async () => {},
    private readonly cleanup: SessionCleanup = noCleanup,
    private readonly accountChoice: AccountChoice = noAccountChoice,
  ) {}

  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    listener(this.state);
    return () => this.listeners.delete(listener);
  }

  registerSessionClearHook(hook: SessionClearHook): () => void {
    this.sessionClearHooks.add(hook);
    return () => this.sessionClearHooks.delete(hook);
  }

  getState(): AuthState {
    return this.state;
  }

  private setState(state: AuthState): void {
    this.state = state;
    for (const listener of this.listeners) listener(state);
  }

  private toStored(tokens: OAuthTokenSet, sessionId: string): StoredSession {
    return {
      version: 1,
      sessionId,
      subject: tokens.subject,
      issuer: this.config.oauthIssuer,
      clientId: this.config.oauthClientId,
      accessToken: tokens.accessToken,
      refreshToken: tokens.refreshToken,
      expiresAt: tokens.expiresAt,
      scope: tokens.scope,
    };
  }

  /** Nothing in a step may wait for the network or for another turn. */
  private inTurn<T>(step: () => Promise<T>): Promise<T> {
    const result = this.turn.then(step);
    this.turn = result.catch(() => undefined);
    return result;
  }

  private works(session: StoredSession, forMs = 0): boolean {
    return (
      session.accessToken !== this.spent &&
      session.expiresAt > this.now() + forMs
    );
  }

  /** Opens the stored session, or again the one that was closed. */
  async restore(): Promise<void> {
    this.restorePromise ??= this.restoreStored().finally(() => {
      this.restorePromise = undefined;
    });
    await this.restorePromise;
  }

  private async restoreStored(): Promise<void> {
    const generation = this.authGeneration;
    const superseded = () => this.authGeneration !== generation;
    try {
      const adopted = await this.inTurn(async () => {
        if (superseded()) return false;
        // Its pages may be open under a cover, and a reset would drop them.
        if (this.current && this.state.status === "expired") return true;
        const session = await this.storage.load();
        if (superseded()) return false;
        await this.onBoundaryReset();
        if (superseded()) return false;
        this.current = session;
        if (session) return true;
        void this.clearStored(null);
        void this.releaseSession(null, null);
        this.setState({ status: "signedOut" });
        return false;
      });
      if (adopted) await this.forceRefresh();
    } catch (error) {
      // A refused session was ended by the refresh itself.
      if (superseded()) return;
      if (authFailureCode(error) === "storage")
        await this.endSession(null, { unsaved: true }).cleared;
      else this.close();
    }
  }

  /** Keeps the session and its pages, which show and ask nothing meanwhile. */
  private close(): void {
    this.setState({ status: "expired", open: openSession(this.state) });
  }

  async signIn(): Promise<void> {
    if (this.state.status === "signedOut" && this.state.unsaved)
      this.setState({ status: "signedOut" });
    this.showUnrevoked(false);
    await this.establishSession(async () => {
      const chooseAccount = await this.accountChoice.needed();
      return this.transport.authorize({ chooseAccount });
    });
  }

  async completeSignIn(redirectUrl: string): Promise<void> {
    await this.establishSession(() =>
      this.transport.completeAuthorization(redirectUrl),
    );
  }

  private async establishSession(
    authorize: () => Promise<OAuthTokenSet>,
  ): Promise<void> {
    const signOuts = this.signOuts;
    const tokens = await authorize();
    // The active AuthSession and Expo Router can both observe the same native
    // callback. They intentionally converge here; persist and publish it once.
    this.establishPromise ??= this.inTurn(() =>
      this.persistNewSession(tokens, signOuts),
    ).finally(() => {
      this.establishPromise = undefined;
    });
    await this.establishPromise;
  }

  private async persistNewSession(
    tokens: OAuthTokenSet,
    signOuts: number,
  ): Promise<void> {
    const dropAfterSignOut = () => {
      if (this.signOuts === signOuts) return;
      void this.revoke(tokens);
      throw new AuthFailure("cancelled");
    };
    dropAfterSignOut();
    if (
      this.current?.accessToken === tokens.accessToken &&
      this.state.status === "signedIn"
    ) {
      return;
    }
    const previous = this.current;
    this.authGeneration += 1;
    if (previous) {
      await this.runSessionClearHooks(previous);
      void this.clearStored(previous);
    }
    await this.clearing;
    const session = this.toStored(tokens, this.newSessionId());
    try {
      await this.storage.save(session, () => this.signOuts === signOuts);
    } catch {
      dropAfterSignOut();
      void this.revoke(tokens);
      // No later observer of the callback may get the grant that ends here.
      const held = this.transport.reset?.();
      // The store has lost the session this one was to replace, so that ends
      // too. Not with endSession, whose last step waits for the turn this is.
      if (previous && this.current === previous) {
        this.authGeneration += 1;
        this.current = null;
        this.refreshPromise = undefined;
        void this.releaseSession(previous, previous, held);
        await this.showSignedOut({ unsaved: true });
      }
      throw new AuthFailure("storage");
    }
    await this.onBoundaryReset();
    // The Log out has a later turn, which clears what was just stored.
    dropAfterSignOut();
    this.current = session;
    // Before the sign-in shows, so a Log out after it marks the next one again.
    void this.accountChoice.clear();
    this.setState({ status: "signedIn", session });
    if (previous)
      void this.releaseSession(
        previous,
        previous,
        this.transport.releaseRotation?.(),
      );
  }

  async getAccessToken(): Promise<string> {
    const session = this.current;
    if (!session || this.state.status === "signedOut") {
      throw new AuthFailure("invalid_grant");
    }
    if (this.works(session, REFRESH_AHEAD_MS)) return session.accessToken;
    try {
      return (await this.refresh()).accessToken;
    } catch (error) {
      // Asked ahead of time, so the next request can ask again.
      if (this.current === session && this.works(session))
        return session.accessToken;
      throw error;
    }
  }

  /** Replaces a token that the server refused, or that a start found. */
  async forceRefresh(): Promise<StoredSession> {
    this.spent = this.current?.accessToken ?? null;
    return this.refresh();
  }

  private async refresh(): Promise<StoredSession> {
    if (this.refreshPromise) return this.refreshPromise;
    const refresh = this.refreshCurrent().finally(() => {
      if (this.refreshPromise === refresh) this.refreshPromise = undefined;
    });
    this.refreshPromise = refresh;
    return refresh;
  }

  private async refreshCurrent(): Promise<StoredSession> {
    // Snapshot the epoch + identity this refresh belongs to. If sign-out (or a
    // fresh sign-in) lands during any await below, `superseded()` turns true and
    // the result is discarded — otherwise a token endpoint resolving after
    // logout would save tokens, restore `this.current`, and re-publish
    // `signedIn`, re-authenticating a user who signed out.
    const generation = this.authGeneration;
    const previous = this.current;
    if (!previous) throw new AuthFailure("invalid_grant");
    const superseded = () =>
      this.authGeneration !== generation ||
      this.current?.sessionId !== previous.sessionId;
    const wanted = () => !superseded();
    // Refreshed for this session's subject, and not in use yet.
    let unused: OAuthTokenSet | null = null;
    try {
      const tokens = await this.transport.refresh(
        previous.refreshToken,
        // For an app that ends before the person is confirmed. It opens nothing
        // by itself: a start refreshes and confirms whatever is stored.
        (refreshToken) => {
          void this.inTurn(async () => {
            if (!superseded())
              await this.storage.save({ ...previous, refreshToken }, wanted);
          }).catch(() => undefined); // The write below decides.
        },
      );
      unused = tokens;
      if (superseded()) {
        void this.revoke(unused);
        return previous; // stale success — touch nothing
      }
      if (tokens.subject !== previous.subject) {
        void this.revoke(unused);
        unused = null;
        throw new AuthFailure("invalid_response");
      }
      const session = this.toStored(tokens, previous.sessionId);
      return await this.inTurn(async () => {
        if (!superseded()) await this.storage.save(session, wanted);
        if (superseded()) {
          // What ended the session has a later turn and clears this write.
          void this.revoke(session);
          return previous;
        }
        this.current = session;
        this.setState({ status: "signedIn", session });
        return session;
      });
    } catch (error) {
      // A stale FAILURE must not clobber newer state either: after logout (or a
      // re-login) the world moved on, so leave storage and published state as
      // the newer path left them.
      if (superseded()) {
        if (unused) void this.revoke(unused);
        throw error;
      }
      const code = authFailureCode(error);
      if (
        code === "invalid_grant" ||
        code === "invalid_response" ||
        code === "storage"
      ) {
        await this.endSession(unused, { unsaved: code === "storage" }).cleared;
      } else if (!this.works(previous)) {
        this.close();
      }
      throw error;
    }
  }

  async signOut(): Promise<void> {
    this.signOuts += 1;
    // The person's own Log out only: after a refused session, the next sign-in
    // is most likely the same person's.
    const marked = this.accountChoice.mark();
    const forgotten = this.transport.forgetAuthorization?.();
    const { cleared, released } = this.endSession(this.current);
    await Promise.all([marked, forgotten, cleared]);
    if (!(await released)) this.showUnrevoked(true);
  }

  /** Asks again for what no answer confirmed, now that the phone is online. */
  async retryPendingRevocations(): Promise<void> {
    await Promise.all(
      [...this.unrevoked].map((refreshToken) => this.revoke({ refreshToken })),
    );
  }

  private showUnrevoked(unrevoked: boolean): void {
    if (
      this.state.status === "signedOut" &&
      Boolean(this.state.unrevoked) !== unrevoked
    )
      this.setState({ status: "signedOut", unrevoked });
  }

  /**
   * Every terminal path crosses the same boundary: invalid_grant,
   * invalid_response and storage failures as well as explicit sign-out.
   * `cleared` is the phone's own part, up to the published sign-out; `released`
   * is the network's, which nobody has to wait for: whether the server ended
   * the grants. `grant` is one the server may still accept, or null.
   */
  private endSession(
    grant: RevocableGrant | null,
    { unsaved = false } = {},
  ): {
    cleared: Promise<void>;
    released: Promise<boolean>;
  } {
    const ended = this.current;
    this.authGeneration += 1;
    this.current = null;
    this.refreshPromise = undefined;
    // Round-11 #10: drop the transport's memoized callback completion too, so
    // replaying the exact prior OAuth deep link after logout cannot restore the
    // old token set from the memo ahead of any pending-state validation. A
    // rotation it still holds has replaced `grant` on the server.
    const held = this.transport.reset?.();
    return {
      cleared: this.clearLocalSession(ended, unsaved),
      released: this.releaseSession(ended, grant, held),
    };
  }

  private async clearLocalSession(
    ended: StoredSession | null,
    unsaved: boolean,
  ): Promise<void> {
    this.setState({ status: "loading" });
    const featureCleanup = this.runSessionClearHooks(ended);
    const stored = this.clearStored(ended);
    await this.inTurn(async () => {
      // A sign-in with an earlier turn has already replaced the ended session.
      if (this.current) return;
      await this.showSignedOut({ unsaved });
    });
    await Promise.all([featureCleanup, stored]);
  }

  /** The last step of a session's end on the phone. Only within a turn. */
  private async showSignedOut({ unsaved = false } = {}): Promise<void> {
    await this.storage.clear().catch(() => undefined);
    await this.onBoundaryReset();
    this.setState({ status: "signedOut", ...(unsaved && { unsaved }) });
  }

  private clearStored(session: StoredSession | null): Promise<void> {
    this.clearing = this.clearing
      .then(() => this.cleanup.clearLocal(session))
      .catch(() => undefined);
    return this.clearing;
  }

  /**
   * Stops alerts while a token still works, then revokes, and answers whether
   * the server ended every grant. Never rejects. `held` has replaced `grant` on
   * the server.
   */
  private async releaseSession(
    ended: StoredSession | null,
    grant: RevocableGrant | null,
    held?: RevocableGrant,
  ): Promise<boolean> {
    await this.cleanup
      .release(ended, (held ?? grant)?.accessToken ?? null)
      .catch(() => undefined);
    const revoked = await Promise.all(
      [held, grant].map((each) => !each || this.revoke(each)),
    );
    return revoked.every(Boolean);
  }

  /**
   * Whether the server ended the grant. Never rejects. The refresh token is
   * remembered before it is sent, so a phone that comes online while this
   * request still waits asks again.
   */
  private async revoke(grant: RevocableGrant): Promise<boolean> {
    const { refreshToken } = grant;
    if (refreshToken) this.unrevoked.add(refreshToken);
    const [oldest] = this.unrevoked;
    if (this.unrevoked.size > MAX_UNREVOKED) this.unrevoked.delete(oldest);
    try {
      await this.transport.revoke(grant);
    } catch (error) {
      if (!refreshToken) return false;
      // Another request for it was answered while this one waited.
      if (!this.unrevoked.has(refreshToken)) return true;
      const code = authFailureCode(error);
      if (code !== "offline" && code !== "unavailable")
        this.unrevoked.delete(refreshToken);
      return false;
    }
    if (refreshToken) this.unrevoked.delete(refreshToken);
    if (this.unrevoked.size === 0) this.showUnrevoked(false);
    return true;
  }

  private async runSessionClearHooks(
    session: StoredSession | null,
  ): Promise<void> {
    await Promise.all(
      [...this.sessionClearHooks].map((hook) =>
        Promise.resolve(hook(session)).catch(() => undefined),
      ),
    );
  }
}
