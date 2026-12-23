import type { KeyValueStorage } from "./inbox-store";

/** Set while an ended session may still reach this phone. */
const pendingKey = "bex.notifications.release.v1";
/** Longer than an end takes; a native call that never answers ends here. */
const TURN_LIMIT_MS = 20_000;

export type SessionAlertsDeps = {
  storage: KeyValueStorage;
  /** Null on a phone that never registered for push. */
  installationId: () => Promise<string | null>;
  /** Revokes the session's registrations in every workspace; bounded. */
  revoke: (
    deviceId: string,
    sessionId: string,
    accessToken: string,
  ) => Promise<void>;
  /** Makes the phone itself stop receiving. */
  dropToken: () => Promise<void>;
};

/**
 * Ends a session's alerts: on the server when it can be asked, else on the
 * phone. The phone's push token is shared by all sessions, so ends and
 * registrations take turns: a new session registers after the previous one's
 * token was dropped, and keeps what it registered.
 */
export class SessionAlerts {
  private turn: Promise<unknown> = Promise.resolve();
  private registering = false;

  constructor(private readonly deps: SessionAlertsDeps) {}

  /** `work` answers whether it registered. */
  register(work: () => Promise<boolean>): Promise<void> {
    return this.inTurn(async () => {
      this.registering = true;
      try {
        // A token has one active registration, so this one replaced whatever
        // an ended session left.
        if (await work()) await this.setPending(false);
      } finally {
        this.registering = false;
      }
    });
  }

  /**
   * Resolves when the server answered or its time was up. Dropping the token
   * goes on after that.
   */
  async end(sessionId: string, accessToken: string | null): Promise<void> {
    // The server may store a registration it is reading now after the revoke.
    const uncertain = this.registering;
    const revoked = this.revoke(sessionId, accessToken);
    void this.inTurn(async () => {
      if ((await revoked) && !uncertain) await this.setPending(false);
      else await this.drop();
    });
    await revoked;
  }

  /** Drops the token an earlier end could not, for example offline. */
  retry(): Promise<void> {
    return this.inTurn(async () => {
      if (await this.isPending()) await this.drop();
    });
  }

  /** Whether nothing of this or an earlier session can reach the phone. */
  private async revoke(
    sessionId: string,
    accessToken: string | null,
  ): Promise<boolean> {
    try {
      const deviceId = await this.deps.installationId();
      if (!deviceId) return true;
      const earlier = await this.isPending();
      // First, so an app closed before the answer finishes at its next start.
      await this.setPending(true);
      if (!accessToken) return false;
      await this.deps.revoke(deviceId, sessionId, accessToken);
      return !earlier;
    } catch {
      return false;
    }
  }

  private async drop(): Promise<void> {
    await this.setPending(true);
    try {
      await this.deps.dropToken();
    } catch {
      return; // still pending
    }
    await this.setPending(false);
  }

  private async isPending(): Promise<boolean> {
    return (
      (await this.deps.storage.getItem(pendingKey).catch(() => null)) === "1"
    );
  }

  private setPending(value: boolean): Promise<void> {
    const { storage } = this.deps;
    return (
      value ? storage.setItem(pendingKey, "1") : storage.removeItem(pendingKey)
    ).catch(() => undefined);
  }

  private inTurn(work: () => Promise<void>): Promise<void> {
    const previous = this.turn;
    const run = settledWithin(previous, TURN_LIMIT_MS).then(work);
    this.turn = run.catch(() => undefined);
    return run;
  }
}

async function settledWithin(
  promise: Promise<unknown>,
  ms: number,
): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([
    promise,
    new Promise((resolve) => {
      timer = setTimeout(resolve, ms);
    }),
  ]);
  clearTimeout(timer);
}
