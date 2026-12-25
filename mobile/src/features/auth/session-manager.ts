import { AuthFailure, authFailureCode } from "./errors";
import type { MobileConfig } from "./config";
import type {
  AccountChoice,
  AuthState,
  AuthStorage,
  OAuthTokenSet,
  OAuthTransport,
  SessionCleanup,
  StoredSession,
} from "./types";

type Listener = (state: AuthState) => void;
type SessionClearHook = (session: StoredSession | null) => Promise<void> | void;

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
  /** Log outs so far. A sign-in begun before the last one is dropped. */
  private signOuts = 0;
  /** The steps that write the stored session and publish it take turns. */
  private turn: Promise<unknown> = Promise.resolve();
  /** The last removal of stored session data; a new session waits for it. */
  private clearing: Promise<void> = Promise.resolve();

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

  private isFresh(session: StoredSession): boolean {
    return session.expiresAt > this.now() + 30_000;
  }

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
        const session = await this.storage.load();
        if (superseded()) return false;
        await this.onBoundaryReset();
        if (superseded()) return false;
        this.current = session;
        if (session) return true;
        void this.clearStored(null);
        this.setState({ status: "signedOut" });
        return false;
      });
      if (adopted) await this.forceRefresh();
    } catch {
      // A refused session was ended by the refresh itself.
      if (!superseded()) this.setState({ status: "expired" });
    }
  }

  async signIn(): Promise<void> {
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
      void this.revoke(tokens.accessToken);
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
      await this.storage.save(session);
    } catch {
      void this.revoke(tokens.accessToken);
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
        previous.accessToken,
        this.transport.releaseRotation?.(),
      );
  }

  async getAccessToken(): Promise<string> {
    const session = this.current;
    if (!session || this.state.status === "signedOut") {
      throw new AuthFailure("invalid_grant");
    }
    if (this.isFresh(session)) return session.accessToken;
    return (await this.forceRefresh()).accessToken;
  }

  async forceRefresh(): Promise<StoredSession> {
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
    // Refreshed for this session's subject, and not in use yet.
    let unused: string | null = null;
    try {
      const tokens = await this.transport.refresh(previous.refreshToken);
      unused = tokens.accessToken;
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
        if (!superseded()) await this.storage.save(session);
        if (superseded()) {
          // What ended the session has a later turn and clears this write.
          void this.revoke(session.accessToken);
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
        await this.endSession(unused).cleared;
      } else {
        this.setState({ status: "expired" });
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
    const { cleared, released } = this.endSession(
      this.current?.accessToken ?? null,
    );
    await Promise.all([marked, forgotten, cleared, released]);
  }

  /**
   * Every terminal path crosses the same boundary: invalid_grant,
   * invalid_response and storage failures as well as explicit sign-out.
   * `cleared` is the phone's own part, up to the published sign-out; `released`
   * is the network's, which nobody has to wait for. `accessToken` is one the
   * server may still accept, or null.
   */
  private endSession(accessToken: string | null): {
    cleared: Promise<void>;
    released: Promise<void>;
  } {
    const ended = this.current;
    this.authGeneration += 1;
    this.current = null;
    this.refreshPromise = undefined;
    // Round-11 #10: drop the transport's memoized callback completion too, so
    // replaying the exact prior OAuth deep link after logout cannot restore the
    // old token set from the memo ahead of any pending-state validation. A
    // rotation it still holds has replaced `accessToken` on the server.
    const held = this.transport.reset?.();
    return {
      cleared: this.clearLocalSession(ended),
      released: this.releaseSession(ended, accessToken, held),
    };
  }

  private async clearLocalSession(ended: StoredSession | null): Promise<void> {
    this.setState({ status: "loading" });
    const featureCleanup = this.runSessionClearHooks(ended);
    const stored = this.clearStored(ended);
    await this.inTurn(async () => {
      // A sign-in with an earlier turn has already replaced the ended session.
      if (this.current) return;
      await this.storage.clear().catch(() => undefined);
      await this.onBoundaryReset();
      this.setState({ status: "signedOut" });
    });
    await Promise.all([featureCleanup, stored]);
  }

  private clearStored(session: StoredSession | null): Promise<void> {
    this.clearing = this.clearing
      .then(() => this.cleanup.clearLocal(session))
      .catch(() => undefined);
    return this.clearing;
  }

  /**
   * Stops alerts while a token still works, then revokes. Never rejects.
   * `held` has replaced `accessToken` on the server.
   */
  private async releaseSession(
    ended: StoredSession | null,
    accessToken: string | null,
    held?: string,
  ): Promise<void> {
    if (ended)
      await this.cleanup
        .release(ended, held ?? accessToken)
        .catch(() => undefined);
    await Promise.all(
      [held, accessToken].map((token) => token && this.revoke(token)),
    );
  }

  private async revoke(accessToken: string): Promise<void> {
    await this.transport.revoke(accessToken).catch(() => undefined);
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
