import { AuthFailure } from "../errors";
import { SessionManager } from "../session-manager";
import { openSession } from "../types";
import type {
  AccountChoice,
  AuthStorage,
  OAuthTokenSet,
  OAuthTransport,
  RevocableGrant,
  SessionCleanup,
  StoredSession,
} from "../types";
import type { MobileConfig } from "../config";

const config: MobileConfig = {
  apiOrigin: "https://api.bex.co",
  graphqlUrl: "https://api.bex.co/graphql",
  dashboardOrigin: "https://dashboard.bex.co",
  oauthIssuer: "https://oauth.bex.co",
  oauthClientId: "bex-mobile",
  oauthAudience: "https://api.bex.co/mcp",
  oauthRedirectUri: "co.bex.mobile:/oauth2redirect",
};

function tokens(accessToken: string, expiresAt: number): OAuthTokenSet {
  return {
    subject: "identity-a",
    accessToken,
    refreshToken: `refresh-${accessToken}`,
    expiresAt,
    scope: "openid offline_access",
  };
}

class MemoryStorage implements AuthStorage {
  value: StoredSession | null = null;
  clears = 0;
  saveError?: Error;
  /** Holds the next write only. */
  saveGate?: Promise<void>;
  loads = 0;
  async load() {
    this.loads += 1;
    return this.value;
  }
  async save(value: StoredSession) {
    const held = this.saveGate;
    this.saveGate = undefined;
    await held;
    if (this.saveError) throw this.saveError;
    this.value = value;
  }
  async clear() {
    this.value = null;
    this.clears += 1;
  }
}

class FakeTransport implements OAuthTransport {
  authorizeResult = tokens("access-a", 120_000);
  refreshResult = tokens("access-b", 240_000);
  refreshError?: Error;
  revokeError?: Error;
  revokeGate?: Promise<void>;
  refreshGate?: Promise<void>;
  /** What each refresh presented. */
  presented: string[] = [];
  /** Holds UserInfo's answer, after the new token has come. */
  userInfoGate?: Promise<void>;
  /** UserInfo's own failure, after the new token has come. */
  userInfoError?: Error;
  get refreshCalls() {
    return this.presented.length;
  }
  revokeCalls = 0;
  resets = 0;
  authorizeError?: Error;
  authorizeGate?: Promise<void>;
  /** The one refresh token the server refuses. */
  refused?: string;
  /** What each sign-in asked the browser for. */
  chooseAccount: (boolean | undefined)[] = [];
  async authorize(options?: { chooseAccount?: boolean }) {
    this.chooseAccount.push(options?.chooseAccount);
    await this.authorizeGate;
    if (this.authorizeError) throw this.authorizeError;
    return this.authorizeResult;
  }
  async completeAuthorization() {
    return this.authorizeResult;
  }
  async refresh(
    refreshToken: string,
    onReplaced: (refreshToken: string) => void,
  ) {
    this.presented.push(refreshToken);
    // A test-controlled pause point so a sign-out can deterministically race a
    // refresh that is parked at the token endpoint. Undefined ⇒ resolves now.
    await this.refreshGate;
    if (this.refreshError) throw this.refreshError;
    if (refreshToken === this.refused) throw new AuthFailure("invalid_grant");
    await Promise.resolve();
    const answered = this.refreshResult;
    onReplaced(answered.refreshToken);
    await this.userInfoGate;
    if (this.userInfoError) throw this.userInfoError;
    return answered;
  }
  async revoke({ accessToken, refreshToken }: RevocableGrant) {
    this.revokeCalls += 1;
    const whole = refreshToken === `refresh-${accessToken}`;
    this.revoked.push(whole ? `${accessToken}` : `only ${refreshToken}`);
    const error = this.revokeError;
    await this.revokeGate;
    if (error) throw error;
  }
  held?: RevocableGrant;
  /** The access token of a whole grant, or `only` what else was sent. */
  revoked: string[] = [];
  reset() {
    this.resets += 1;
    return this.releaseRotation();
  }
  releaseRotation() {
    const held = this.held;
    this.held = undefined;
    return held;
  }
}

function manager(
  storage: MemoryStorage,
  transport: FakeTransport,
  now: () => number,
  onBoundaryReset: () => Promise<void> = async () => {},
  cleanup?: SessionCleanup,
  accountChoice?: AccountChoice,
) {
  return new SessionManager(
    storage,
    transport,
    config,
    now,
    () => "session-123456789",
    onBoundaryReset,
    cleanup,
    accountChoice,
  );
}

function memoryAccountChoice() {
  let marked = false;
  return {
    needed: async () => marked,
    mark: async () => void (marked = true),
    clear: async () => void (marked = false),
  };
}

describe("SessionManager", () => {
  it("stores sign-in and serializes concurrent refresh", async () => {
    let now = 0;
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => now);
    await subject.signIn();
    expect(subject.getState().status).toBe("signedIn");
    now = 100_000;
    const [first, second] = await Promise.all([
      subject.getAccessToken(),
      subject.getAccessToken(),
    ]);
    expect(first).toBe("access-b");
    expect(second).toBe("access-b");
    expect(transport.refreshCalls).toBe(1);
    expect(storage.value?.accessToken).toBe("access-b");
  });

  it("asks for an account after a Log out until a sign-in completes", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(
      storage,
      transport,
      () => 0,
      undefined,
      undefined,
      memoryAccountChoice(),
    );
    await subject.signIn();
    await subject.signOut();
    transport.authorizeError = new AuthFailure("cancelled");
    await subject.signIn().catch(() => undefined);
    transport.authorizeError = undefined;
    await subject.signIn();
    // Signed in again, and the session is then refused: nobody logged out.
    transport.refreshError = new AuthFailure("invalid_grant");
    await subject.forceRefresh().catch(() => undefined);
    expect(subject.getState().status).toBe("signedOut");
    await subject.signIn();
    // A sign-in the app's callback completes ends the choice too.
    await subject.signOut();
    await subject.completeSignIn(
      "co.bex.mobile:/oauth2redirect?code=one-time&state=bound",
    );
    await subject.forceRefresh().catch(() => undefined);
    await subject.signIn();

    // First sign-in, abandoned one, completed one, one after a refusal, one
    // after the callback's and a refusal.
    expect(transport.chooseAccount).toEqual([false, true, true, false, false]);
  });

  it("establishes a session from a native OAuth callback", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.restore();

    await subject.completeSignIn(
      "co.bex.mobile:/oauth2redirect?code=one-time&state=bound",
    );

    expect(subject.getState().status).toBe("signedIn");
    expect(storage.value?.accessToken).toBe("access-a");
  });

  it("clears a replayed or revoked refresh chain", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    let clearedSession = "";
    subject.registerSessionClearHook((session) => {
      clearedSession = session?.sessionId ?? "";
    });
    transport.refreshError = new AuthFailure("invalid_grant");
    let failed = false;
    try {
      await subject.forceRefresh();
    } catch {
      failed = true;
    }
    expect(failed).toBe(true);
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
    expect(clearedSession).not.toBe("");
  });

  it("revokes the issued token when secure storage denies sign-in", async () => {
    const storage = new MemoryStorage();
    storage.saveError = new Error("device policy denied storage");
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.restore();

    let code = "";
    try {
      await subject.signIn();
    } catch (error) {
      code = error instanceof AuthFailure ? error.code : "unexpected";
    }

    expect(code).toBe("storage");
    expect(transport.revokeCalls).toBe(1);
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("clears the session if refresh resolves to another identity", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    transport.refreshResult = {
      ...transport.refreshResult,
      subject: "identity-b",
    };

    await subject.forceRefresh().catch(() => undefined);

    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("fails closed but retains a refresh token during a network outage", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    transport.refreshError = new AuthFailure("offline");
    await subject.forceRefresh().catch(() => undefined);
    expect(subject.getState().status).toBe("expired");
    expect(storage.value?.refreshToken).toBe("refresh-access-a");
  });

  it("goes on with the old token while it works, and asks again at the next request", async () => {
    let now = 0;
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => now);
    await subject.signIn();
    const statuses: string[] = [];
    subject.subscribe(({ status }) => statuses.push(status));
    for (const code of ["offline", "unavailable"] as const) {
      transport.refreshError = new AuthFailure(code);
      now = 100_000; // 20 s before it ends
      expect(await subject.getAccessToken()).toBe("access-a");
      now = 119_999;
      expect(await subject.getAccessToken()).toBe("access-a");
    }
    expect(transport.refreshCalls).toBe(4);
    transport.refreshError = undefined;
    expect(await subject.getAccessToken()).toBe("access-b");
    expect(new Set(statuses)).toEqual(new Set(["signedIn"]));

    // Once it has ended, it is not given out again.
    transport.refreshError = new AuthFailure("offline");
    now = 240_000;
    const failed = await subject.getAccessToken().catch(({ code }) => code);
    expect(failed).toBe("offline");
    expect(subject.getState().status).toBe("expired");
  });

  it("ends a session refused ahead of time, while its token still works", async () => {
    let now = 0;
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => now);
    await subject.signIn();
    now = 100_000;
    transport.refreshError = new AuthFailure("invalid_grant");
    const failed = await subject.getAccessToken().catch(({ code }) => code);
    expect(failed).toBe("invalid_grant");
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("closes over a token that the server refused, however long it had", async () => {
    let now = 0;
    const transport = new FakeTransport();
    const subject = manager(new MemoryStorage(), transport, () => now);
    await subject.signIn();
    // A request asks ahead of time, and another one is refused meanwhile.
    now = 100_000;
    const answer = gate();
    transport.refreshGate = answer.passed;
    transport.refreshError = new AuthFailure("offline");
    const asked = [subject.getAccessToken(), subject.forceRefresh()].map(
      (request) => request.catch(({ code }) => code),
    );
    answer.open();
    expect(await Promise.all(asked)).toEqual(["offline", "offline"]);
    expect(transport.refreshCalls).toBe(1);
    expect(subject.getState().status).toBe("expired");
    // The clock says it works. It is not sent again all the same.
    now = 0;
    const failed = await subject.getAccessToken().catch(({ code }) => code);
    expect(failed).toBe("offline");
  });

  it("opens the closed session again without clearing what its pages hold", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    let resets = 0;
    const subject = manager(
      storage,
      transport,
      () => 0,
      async () => void (resets += 1),
    );
    await subject.signIn();
    resets = 0;
    const open = () => openSession(subject.getState())?.sessionId;
    transport.refreshError = new AuthFailure("offline");
    await subject.forceRefresh().catch(() => undefined);
    for (let tries = 0; tries < 2; tries += 1) {
      await subject.restore();
      expect(subject.getState().status).toBe("expired");
      expect(open()).toBe("session-123456789");
    }
    transport.refreshError = undefined;
    await subject.restore();
    expect(subject.getState().status).toBe("signedIn");
    expect(open()).toBe("session-123456789");
    expect(resets).toBe(0);

    // Refused, it ends like an open one.
    transport.refreshError = new AuthFailure("offline");
    await subject.forceRefresh().catch(() => undefined);
    transport.refreshError = new AuthFailure("invalid_grant");
    await subject.restore();
    expect(subject.getState().status).toBe("signedOut");
    expect(open()).toBe(undefined);
    expect(storage.value).toBe(null);
    expect(resets).toBe(1);
  });

  it("names no open session for one that a start could not refresh", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    await manager(storage, transport, () => 0).signIn();
    const subject = manager(storage, transport, () => 0);
    transport.refreshError = new AuthFailure("offline");
    for (let tries = 0; tries < 2; tries += 1) {
      await subject.restore();
      expect(subject.getState()).toEqual({ status: "expired", open: null });
    }
    transport.refreshError = undefined;
    await subject.restore();
    expect(subject.getState().status).toBe("signedIn");
  });

  it("does not expose an expired restored session before refresh succeeds", async () => {
    const storage = new MemoryStorage();
    storage.value = {
      version: 1,
      sessionId: "session-123456789",
      subject: "identity-a",
      issuer: config.oauthIssuer,
      clientId: config.oauthClientId,
      accessToken: "expired-access",
      refreshToken: "refresh-expired-access",
      expiresAt: 1,
      scope: "openid offline_access",
    };
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 60_000);
    const observed: string[] = [];
    subject.subscribe((state) => observed.push(state.status));

    await subject.restore();

    expect(observed).toEqual(["loading", "signedIn"]);
    expect(subject.getState().status).toBe("signedIn");
    expect(storage.value?.accessToken).toBe("access-b");
  });

  it("clears the prior identity boundary and rotates before restoring", async () => {
    const storage = new MemoryStorage();
    storage.value = {
      version: 1,
      sessionId: "session-123456789",
      subject: "identity-a",
      issuer: config.oauthIssuer,
      clientId: config.oauthClientId,
      accessToken: "access-a",
      refreshToken: "refresh-access-a",
      expiresAt: 120_000,
      scope: "openid offline_access",
    };
    const transport = new FakeTransport();
    const calls: string[] = [];
    const subject = manager(
      storage,
      transport,
      () => 0,
      async () => {
        calls.push("boundary-cleared");
      },
    );

    await subject.restore();

    expect(calls).toEqual(["boundary-cleared"]);
    expect(subject.getState().status).toBe("signedIn");
    expect(transport.refreshCalls).toBe(1);
    expect(storage.value?.accessToken).toBe("access-b");
  });

  it("clears local state even when remote logout is offline", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    transport.revokeError = new AuthFailure("offline");
    await subject.signOut();
    expect(transport.revokeCalls).toBe(1);
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("hides protected state before a slow remote revocation finishes", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    let release = () => {};
    transport.revokeGate = new Promise<void>((resolve) => {
      release = resolve;
    });

    const pending = subject.signOut();
    await settle();

    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
    release();
    await pending;
  });

  it("does not resurrect the session when a successful refresh lands after sign-out", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();

    // Park the refresh at the token endpoint, then start it.
    let releaseRefresh = () => {};
    transport.refreshGate = new Promise<void>((resolve) => {
      releaseRefresh = resolve;
    });
    const pending = subject.forceRefresh().catch(() => undefined);
    await Promise.resolve();
    expect(transport.refreshCalls).toBe(1);

    // Sign out while the refresh is in flight.
    await subject.signOut();
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);

    // The token endpoint now succeeds — but the session it belonged to is gone,
    // so it must NOT save tokens, restore state, or publish signedIn.
    releaseRefresh();
    await pending;

    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("does not republish signed-in/expired state when a stale refresh fails after sign-out", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();

    let releaseRefresh = () => {};
    transport.refreshGate = new Promise<void>((resolve) => {
      releaseRefresh = resolve;
    });
    // An "offline" failure would normally publish `expired` — after sign-out it
    // must not overwrite the signed-out state.
    transport.refreshError = new AuthFailure("offline");
    const pending = subject.forceRefresh().catch(() => undefined);
    await Promise.resolve();
    expect(transport.refreshCalls).toBe(1);

    await subject.signOut();
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);

    releaseRefresh();
    await pending;

    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("starts feature cleanup with the current token without delaying local logout", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    let release = () => {};
    const cleanupGate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let cleanupToken: string | null = null;
    subject.registerSessionClearHook(async (session) => {
      cleanupToken = session?.accessToken ?? null;
      await cleanupGate;
    });

    const pending = subject.signOut();
    await settle();
    expect(String(cleanupToken)).toBe("access-a");
    expect(subject.getState().status).toBe("signedOut");
    expect(storage.value).toBe(null);
    release();
    await pending;
  });
});

describe("SessionManager transport reset (round-11 #10)", () => {
  it("clears the transport's memoized callback completion on every terminal boundary", async () => {
    let now = 0;
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => now);

    await subject.signIn();
    expect(transport.resets).toBe(0);

    // Sign-out is a terminal boundary: the replayed-deep-link memo must go.
    await subject.signOut();
    expect(transport.resets).toBe(1);
    expect(subject.getState().status).toBe("signedOut");

    // A forced clear (invalid refresh) crosses the same boundary.
    await subject.signIn();
    now = 500_000; // session expired
    transport.refreshError = new AuthFailure("invalid_grant");
    let failed = false;
    try {
      await subject.getAccessToken();
    } catch {
      failed = true;
    }
    expect(failed).toBe(true);
    expect(subject.getState().status).toBe("signedOut");
    expect(transport.resets).toBe(2);
  });
});

function gate() {
  let open = () => {};
  const passed = new Promise<void>((resolve) => {
    open = resolve;
  });
  return { open, passed };
}
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

/** Records what ends with a session, in order, in the transport's log. */
function cleanupInto(log: string[], release = async () => {}): SessionCleanup {
  return {
    clearLocal: async (session) =>
      void log.push(`clear:${session?.subject ?? "nobody"}`),
    release: async (session, accessToken) => {
      log.push(`release:${session?.sessionId ?? "nobody"}:${accessToken}`);
      await release();
      log.push("released");
    },
  };
}

describe("SessionManager ends what the session started (w5/m1156)", () => {
  it("shows sign-in at once and revokes the token only after the release", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const answer = gate();
    const subject = manager(
      storage,
      transport,
      () => 0,
      undefined,
      cleanupInto(transport.revoked, () => answer.passed),
    );
    await subject.signIn();
    const pending = subject.signOut();
    await settle();
    expect(subject.getState().status).toBe("signedOut");
    expect(transport.revoked).toEqual([
      "release:session-123456789:access-a",
      "clear:identity-a",
    ]);
    answer.open();
    await pending;
    expect(transport.revoked.slice(2)).toEqual(["released", "access-a"]);
  });

  it("releases a session refused at start-up without a token or a wait", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const first = manager(storage, transport, () => 0);
    await first.signIn();
    const log: string[] = [];
    const never = gate();
    transport.refreshError = new AuthFailure("invalid_grant");
    const subject = manager(
      storage,
      transport,
      () => 0,
      undefined,
      cleanupInto(log, () => never.passed),
    );
    await subject.restore();
    expect(subject.getState().status).toBe("signedOut");
    expect(log.sort()).toEqual([
      "clear:identity-a",
      "release:session-123456789:null",
    ]);
  });

  it("clears leftovers at a start without a session", async () => {
    const log: string[] = [];
    const transport = new FakeTransport();
    const subject = manager(
      new MemoryStorage(),
      transport,
      () => 0,
      undefined,
      cleanupInto(log),
    );
    await subject.restore();
    await settle();
    expect(log.sort()).toEqual([
      "clear:nobody",
      "release:nobody:null",
      "released",
    ]);
  });

  it("releases what is left when it signs out before it read the session", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    await manager(storage, transport, () => 0).signIn();
    const log: string[] = [];
    const subject = manager(
      storage,
      transport,
      () => 0,
      undefined,
      cleanupInto(log),
    );
    const restoring = subject.restore();
    await subject.signOut();
    await restoring;
    expect([subject.getState().status, storage.value]).toEqual([
      "signedOut",
      null,
    ]);
    expect(log.filter((line) => line.startsWith("release:"))).toEqual([
      "release:nobody:null",
    ]);
  });

  it("revokes a token whose refresh finished after sign-out", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    const answer = gate();
    transport.refreshGate = answer.passed;
    const pending = subject.forceRefresh().catch(() => undefined);
    await subject.signOut();
    answer.open();
    await pending;
    expect(transport.revoked).toEqual(["access-a", "access-b"]);
    expect(storage.value).toBe(null);
  });

  it("releases and revokes with the newer token the transport still held", async () => {
    const transport = new FakeTransport();
    const subject = manager(
      new MemoryStorage(),
      transport,
      () => 0,
      undefined,
      cleanupInto(transport.revoked),
    );
    await subject.signIn();
    transport.held = tokens("access-held", 120_000);
    await subject.signOut();
    expect(transport.revoked).toEqual([
      "release:session-123456789:access-held",
      "clear:identity-a",
      "released",
      "access-held",
      "access-a",
    ]);
  });

  it("revokes a refreshed token of another subject and does not release with it", async () => {
    const transport = new FakeTransport();
    const subject = manager(
      new MemoryStorage(),
      transport,
      () => 0,
      undefined,
      cleanupInto(transport.revoked),
    );
    await subject.signIn();
    transport.refreshResult = {
      ...transport.refreshResult,
      subject: "identity-b",
    };
    await subject.forceRefresh().catch(() => undefined);
    await settle();
    expect(transport.revoked.includes("access-b")).toBe(true);
    expect(transport.revoked.includes("release:session-123456789:null")).toBe(
      true,
    );
  });

  it("revokes a refreshed token it could not store", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    storage.saveError = new AuthFailure("storage");
    await subject.forceRefresh().catch(() => undefined);
    await settle();
    expect(subject.getState().status).toBe("signedOut");
    expect(transport.revoked).toEqual(["access-b"]);
  });

  it("keeps the rotated session when two restores run at once", async () => {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    await manager(storage, transport, () => 0).signIn();
    const subject = manager(storage, transport, () => 0);
    await Promise.all([subject.restore(), subject.restore()]);
    expect(subject.getState().status).toBe("signedIn");
    // A second read could bring back the refresh token the first one spent.
    expect(storage.loads).toBe(1);
    expect(transport.refreshCalls).toBe(1);
    expect(transport.revoked).toEqual([]);
    expect(storage.value?.accessToken).toBe("access-b");
  });
});

describe("SessionManager when the app ends before UserInfo answers (w42-routine/097)", () => {
  /** A start whose new token has come, and which waits for UserInfo. */
  async function unconfirmed() {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    await manager(storage, transport, () => 0).signIn();
    const userInfo = gate();
    transport.userInfoGate = userInfo.passed;
    const start = () => {
      const subject = manager(storage, transport, () => 0);
      const shown: string[] = [];
      subject.subscribe(({ status }) => shown.push(status));
      return { subject, shown, restoring: subject.restore() };
    };
    return { storage, transport, userInfo, start };
  }

  it("the next start goes on with the new refresh token", async () => {
    const { storage, transport, start } = await unconfirmed();
    const { shown } = start();
    await settle();
    // Of what came, only this: the access token is of nobody yet.
    expect(storage.value?.refreshToken).toBe("refresh-access-b");
    expect(storage.value?.accessToken).toBe("access-a");
    expect(shown).toEqual(["loading"]);

    // The app has ended, and the server refuses the token it replaced.
    transport.refused = "refresh-access-a";
    transport.userInfoGate = undefined;
    transport.refreshResult = tokens("access-c", 240_000);
    const next = start();
    await next.restoring;
    expect(transport.presented).toEqual([
      "refresh-access-a",
      "refresh-access-b",
    ]);
    expect(next.shown).toEqual(["loading", "signedIn"]);
    expect(storage.value?.accessToken).toBe("access-c");
    expect(storage.value?.refreshToken).toBe("refresh-access-c");
  });

  it("a token nobody confirmed never opens the app, at any start", async () => {
    const { storage, transport, start } = await unconfirmed();
    start();
    await settle();
    transport.userInfoGate = undefined;
    transport.userInfoError = new AuthFailure("offline");
    for (const came of ["b", "c", "d"]) {
      transport.refreshResult = tokens(`access-${came}`, 240_000);
      const { subject, shown, restoring } = start();
      await restoring;
      expect(shown.includes("signedIn")).toBe(false);
      expect(subject.getState()).toEqual({ status: "expired", open: null });
      expect(await subject.getAccessToken().catch(({ code }) => code)).toBe(
        "offline",
      );
      expect(storage.value?.refreshToken).toBe(`refresh-access-${came}`);
    }
    // Another person's ends the session that is stored.
    transport.userInfoError = undefined;
    transport.refreshResult = {
      ...tokens("access-e", 240_000),
      subject: "identity-b",
    };
    const { shown, restoring } = start();
    await restoring;
    expect(shown.includes("signedIn")).toBe(false);
    expect(shown.at(-1)).toBe("signedOut");
    expect(storage.value).toBe(null);
  });

  it("a Log out during the wait leaves no refresh token on the phone", async () => {
    for (const [point, stored] of [
      ["before the new token came", undefined],
      ["while it is written", "refresh-access-a"],
      ["once it is stored", "refresh-access-b"],
    ] as const) {
      const { storage, transport, userInfo, start } = await unconfirmed();
      const answer = gate();
      transport.refreshGate = answer.passed;
      const { subject, restoring } = start();
      await settle();
      const write = gate();
      if (point === "while it is written") storage.saveGate = write.passed;
      const early = stored ? undefined : subject.signOut();
      answer.open();
      await settle();
      expect([point, storage.value?.refreshToken]).toEqual([point, stored]);
      const signingOut = early ?? subject.signOut();
      write.open();
      await signingOut;
      expect([point, storage.value]).toEqual([point, null]);
      userInfo.open();
      await restoring;
      await settle();
      expect([point, storage.value]).toEqual([point, null]);
      expect(subject.getState().status).toBe("signedOut");
      // The server hears of it too.
      expect(transport.revoked.includes("access-b")).toBe(true);
    }
  });

  it("a sign-in during the wait keeps its own session in the store", async () => {
    const { storage, transport, userInfo, start } = await unconfirmed();
    const answer = gate();
    transport.refreshGate = answer.passed;
    const { subject, restoring } = start();
    await settle();
    transport.authorizeResult = tokens("access-new", 120_000);
    const write = gate();
    storage.saveGate = write.passed;
    const signingIn = subject.signIn();
    await settle();
    // The old session's token comes while the new session is being written.
    answer.open();
    await settle();
    write.open();
    await signingIn;
    await settle();
    expect(storage.value?.refreshToken).toBe("refresh-access-new");
    userInfo.open();
    await restoring;
    expect(storage.value?.refreshToken).toBe("refresh-access-new");
  });

  it("a store that refuses the early write leaves it to the last one", async () => {
    for (const refusesBoth of [false, true]) {
      const { storage, userInfo, start } = await unconfirmed();
      const { subject, restoring } = start();
      storage.saveError = new AuthFailure("storage");
      await settle();
      expect(subject.getState().status).toBe("loading");
      if (!refusesBoth) storage.saveError = undefined;
      userInfo.open();
      await restoring;
      expect(subject.getState().status).toBe(
        refusesBoth ? "signedOut" : "signedIn",
      );
      expect(storage.value?.accessToken).toBe(
        refusesBoth ? undefined : "access-b",
      );
    }
  });
});

describe("SessionManager when a sign-in overlaps the end of a session", () => {
  /** A session is stored but closed, and "access-new" is about to replace it. */
  async function expired(cleanup?: SessionCleanup) {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const choice = memoryAccountChoice();
    const reset: { gate?: Promise<void> } = {};
    const subject = manager(
      storage,
      transport,
      () => 0,
      async () => reset.gate,
      cleanup,
      choice,
    );
    await subject.signIn();
    transport.refreshError = new AuthFailure("offline");
    await subject.forceRefresh().catch(() => undefined);
    transport.refreshError = undefined;
    expect(subject.getState().status).toBe("expired");
    transport.authorizeResult = tokens("access-new", 120_000);
    const shown = () => {
      const state = subject.getState();
      return state.status === "signedIn"
        ? state.session.accessToken
        : state.status;
    };
    const signIn = () =>
      subject.signIn().then(
        () => "signed in",
        (error: AuthFailure) => error.code,
      );
    return { storage, transport, choice, reset, subject, shown, signIn };
  }

  it("stays signed out after a Log out, wherever the sign-in was", async () => {
    for (const point of ["exchange", "write", "reset"]) {
      const { storage, transport, choice, reset, subject, shown, signIn } =
        await expired();
      const step = gate();
      if (point === "exchange") transport.authorizeGate = step.passed;
      const signingIn = signIn();
      if (point === "exchange") {
        await settle();
        await subject.restore();
        expect(shown()).toBe("access-b");
      } else {
        if (point === "write") storage.saveGate = step.passed;
        else reset.gate = step.passed;
        await settle();
      }
      const signingOut = subject.signOut();
      step.open();
      expect(await signingIn).toBe("cancelled");
      await signingOut;
      await settle();
      expect([point, shown(), storage.value]).toEqual([
        point,
        "signedOut",
        null,
      ]);
      expect(transport.revoked.includes("access-new")).toBe(true);
      expect(await choice.needed()).toBe(true);
    }
  });

  it("keeps the new session in the store when a refresh was being written", async () => {
    const { storage, subject, shown, signIn } = await expired();
    const write = gate();
    storage.saveGate = write.passed;
    const refreshing = subject.forceRefresh();
    await settle();
    const signingIn = signIn();
    await settle();
    write.open();
    expect(await signingIn).toBe("signed in");
    await refreshing;
    expect(shown()).toBe("access-new");
    expect(storage.value?.accessToken).toBe("access-new");
  });

  it("stays signed in when a restore starts during the sign-in", async () => {
    const step = gate();
    const { storage, transport, subject, shown, signIn } = await expired({
      clearLocal: () => step.passed,
      release: async () => {},
    });
    transport.refused = "refresh-access-a";
    const signingIn = signIn();
    await settle();
    const restoring = subject.restore();
    await settle();
    step.open();
    expect(await signingIn).toBe("signed in");
    await restoring;
    // The restore found the new session, and rotated that one.
    expect(shown()).toBe("access-b");
    expect(storage.value?.accessToken).toBe("access-b");
    expect(transport.revoked).toEqual(["access-a"]);
  });

  it("a refused old session does not cancel the sign-in that replaces it", async () => {
    for (const order of ["refused first", "sign-in first"]) {
      for (const saveError of [undefined, new Error("denied")]) {
        const { storage, transport, subject, shown, signIn } = await expired();
        transport.refused = "refresh-access-a";
        const answer = gate();
        transport.refreshGate = answer.passed;
        const refreshing = subject.forceRefresh().catch(() => undefined);
        const step = gate();
        if (order === "refused first") transport.authorizeGate = step.passed;
        // The sign-in is already writing its session.
        else storage.saveGate = step.passed;
        const signingIn = signIn();
        await settle();
        answer.open();
        await settle();
        storage.saveError = saveError;
        step.open();
        expect(await signingIn).toBe(saveError ? "storage" : "signed in");
        await refreshing;
        await settle();
        const end = saveError ? "signedOut" : "access-new";
        expect([order, shown()]).toEqual([order, end]);
        expect(storage.value?.accessToken).toBe(
          saveError ? undefined : "access-new",
        );
      }
    }
  });

  it("revokes a held rotation with the session a sign-in replaced", async () => {
    const log: string[] = [];
    const { transport, signIn } = await expired(cleanupInto(log));
    transport.held = tokens("access-held", 120_000);
    expect(await signIn()).toBe("signed in");
    await settle();
    expect(log.includes("release:session-123456789:access-held")).toBe(true);
    expect(transport.revoked).toEqual(["access-held", "access-a"]);
    // The completed callback still answers its second observer.
    expect(transport.resets).toBe(0);
  });

  it("reports a refused write without waiting for the revoke", async () => {
    const { storage, transport, signIn } = await expired();
    storage.saveError = new Error("denied");
    transport.revokeGate = gate().passed;
    let ended = "";
    void signIn().then((result) => (ended = result));
    await settle();
    expect(ended).toBe("storage");
    expect(transport.revoked).toEqual(["access-new", "access-a"]);
  });

  it("ends the replaced session, once, when the store refuses the new one", async () => {
    for (const loggedOut of [false, true]) {
      const log: string[] = [];
      const { storage, transport, subject, shown, signIn } = await expired(
        cleanupInto(log),
      );
      transport.held = tokens("access-held", 120_000);
      storage.saveError = new Error("denied");
      const write = gate();
      storage.saveGate = write.passed;
      const signingIn = signIn();
      await settle();
      const signingOut = loggedOut ? subject.signOut() : undefined;
      write.open();
      expect(await signingIn).toBe(loggedOut ? "cancelled" : "storage");
      await signingOut;
      await settle();
      expect([loggedOut, shown(), storage.value]).toEqual([
        loggedOut,
        "signedOut",
        null,
      ]);
      expect(log.filter((line) => line.startsWith("release:"))).toEqual([
        "release:session-123456789:access-held",
      ]);
      expect(transport.revoked.sort()).toEqual([
        "access-a",
        "access-held",
        "access-new",
      ]);
      // The turn is free again.
      storage.saveError = undefined;
      expect(await signIn()).toBe("signed in");
      expect(shown()).toBe("access-new");
    }
  });
});

describe("SessionManager when the server misses the end of a session", () => {
  async function signedIn() {
    const storage = new MemoryStorage();
    const transport = new FakeTransport();
    const subject = manager(storage, transport, () => 0);
    await subject.signIn();
    const unrevoked = () => {
      const state = subject.getState();
      return state.status === "signedOut"
        ? Boolean(state.unrevoked)
        : state.status;
    };
    /** What a phone that comes online sends. */
    const reconnect = async () => {
      transport.revoked.length = 0;
      await subject.retryPendingRevocations();
      return [...transport.revoked];
    };
    return { storage, transport, subject, unrevoked, reconnect };
  }

  it("asks again with the refresh token until the server answers", async () => {
    for (const code of ["offline", "unavailable"] as const) {
      const { storage, transport, subject, unrevoked, reconnect } =
        await signedIn();
      transport.revokeError = new AuthFailure(code);
      await subject.signOut();
      expect(storage.value).toBe(null);
      expect(unrevoked()).toBe(true);
      expect(await reconnect()).toEqual(["only refresh-access-a"]);
      expect(unrevoked()).toBe(true);
      transport.revokeError = undefined;
      expect(await reconnect()).toEqual(["only refresh-access-a"]);
      expect(unrevoked()).toBe(false);
      expect(await reconnect()).toEqual([]);
    }
  });

  it("says nothing when the server answered", async () => {
    const { subject, unrevoked, reconnect } = await signedIn();
    await subject.signOut();
    expect(unrevoked()).toBe(false);
    expect(await reconnect()).toEqual([]);
  });

  it("does not repeat a request the server refused, and does not call it done", async () => {
    const { transport, subject, unrevoked, reconnect } = await signedIn();
    transport.revokeError = new AuthFailure("invalid_grant");
    await subject.signOut();
    expect(unrevoked()).toBe(true);
    expect(await reconnect()).toEqual([]);
    expect(unrevoked()).toBe(true);
  });

  it("asks again when the phone comes online while the first request waits", async () => {
    const { transport, subject, unrevoked, reconnect } = await signedIn();
    const first = gate();
    transport.revokeGate = first.passed;
    transport.revokeError = new AuthFailure("offline");
    const signingOut = subject.signOut();
    await settle();
    transport.revokeGate = undefined;
    transport.revokeError = undefined;
    expect(await reconnect()).toEqual(["only refresh-access-a"]);
    first.open();
    await signingOut;
    expect(unrevoked()).toBe(false);
    expect(await reconnect()).toEqual([]);
  });

  it("drops the notice at the next sign-in, and still asks again", async () => {
    const { transport, subject, unrevoked, reconnect } = await signedIn();
    transport.revokeError = new AuthFailure("offline");
    await subject.signOut();
    transport.authorizeError = new AuthFailure("cancelled");
    await subject.signIn().catch(() => undefined);
    expect(unrevoked()).toBe(false);
    transport.authorizeError = undefined;
    transport.authorizeResult = tokens("access-new", 120_000);
    await subject.signIn();
    transport.revokeError = undefined;
    expect(await reconnect()).toEqual(["only refresh-access-a"]);
    expect(unrevoked()).toBe("signedIn");
  });

  it("asks again for a session nobody signed out of, without a notice", async () => {
    const { transport, subject, unrevoked, reconnect } = await signedIn();
    transport.revokeError = new AuthFailure("offline");
    transport.refreshResult = {
      ...transport.refreshResult,
      subject: "identity-b",
    };
    await subject.forceRefresh().catch(() => undefined);
    await settle();
    expect(unrevoked()).toBe(false);
    expect(await reconnect()).toEqual(["only refresh-access-b"]);
  });

  it("remembers the last eight", async () => {
    const { transport, subject, reconnect } = await signedIn();
    transport.revokeError = new AuthFailure("offline");
    for (let each = 1; each <= 9; each += 1) {
      transport.authorizeResult = tokens(`access-${each}`, 120_000);
      await subject.signIn();
      await subject.signOut();
    }
    expect(await reconnect()).toEqual(
      [2, 3, 4, 5, 6, 7, 8, 9].map((each) => `only refresh-access-${each}`),
    );
  });
});
