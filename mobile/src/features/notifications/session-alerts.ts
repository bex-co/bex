import { withinTimeLimit } from "../../common/time-limit";
import type { KeyValueStorage } from "./inbox-store";

/** Set while an ended session may still reach this phone. */
const pendingFlag = "bex.notifications.release.v1";
/**
 * Set from when the phone's token was dropped until a registration replaces
 * what the server may still have for it.
 */
const unclaimedFlag = "bex.notifications.unclaimed.v1";
/**
 * Longer than a registration and its undoing take: a drop must not meet what
 * the next turn registers. A native call that never answers ends here.
 */
const TURN_LIMIT_MS = 60_000;

/**
 * To call before the phone's token is read. `optIn`: alerts were off until now.
 */
export type BeforeToken = (optIn: boolean) => Promise<void>;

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
  /** Registrations under way: one can outlast its turn. */
  private registering = 0;
  private ends = 0;

  constructor(private readonly deps: SessionAlertsDeps) {}

  /**
   * `work` answers whether it registered. When it read the token and did not,
   * the phone goes back to receiving nothing, unless it was registered before:
   * then it keeps what it has. The caller gets the answer before that drop.
   */
  register(
    work: (beforeToken: BeforeToken) => Promise<boolean>,
  ): Promise<boolean> {
    return new Promise((answer) => {
      void this.inTurn(async () => {
        this.registering += 1;
        const { ends } = this;
        let undo = false;
        const registration = work(async (optIn) => {
          undo = optIn || (await this.lastDrop()) !== "none";
          // First, so an app closed before the answer drops at its next start.
          if (undo) await this.set(pendingFlag, true);
        }).then(async (registered) => {
          if (registered) {
            // A token has one active registration, so this one replaced
            // whatever an ended session left.
            undo = false;
            await this.set(unclaimedFlag, false);
            // An end that began meanwhile stays pending until its own turn.
            if (this.ends === ends) await this.set(pendingFlag, false);
          }
          return registered;
        });
        answer(registration);
        await registration.catch(() => undefined);
        if (undo) await this.drop();
        this.registering -= 1;
      });
    });
  }

  /** Runs `work` after a registration under way, and before the next one. */
  unregister(work: () => Promise<void>): Promise<void> {
    return this.inTurn(work);
  }

  /**
   * `sessionId` is null when the phone holds no session, whatever became of it.
   * Resolves when the server answered or its time was up. Dropping the token
   * goes on after that.
   */
  async end(
    sessionId: string | null,
    accessToken: string | null,
  ): Promise<void> {
    this.ends += 1;
    // The server may store a registration it is reading now after the revoke.
    const uncertain = this.registering > 0;
    const revoked = this.revoke(sessionId, accessToken);
    void this.inTurn(async () => {
      if ((await revoked) && !uncertain) await this.set(pendingFlag, false);
      // An earlier turn may have dropped it meanwhile.
      else if (uncertain || (await this.lastDrop()) !== "done")
        await this.drop();
    });
    await revoked;
  }

  /** Drops the token an earlier end could not, for example offline. */
  retry(): Promise<void> {
    return this.inTurn(async () => {
      if ((await this.lastDrop()) === "pending") await this.drop();
    });
  }

  /** Whether nothing of this or an earlier session can reach the phone. */
  private async revoke(
    sessionId: string | null,
    accessToken: string | null,
  ): Promise<boolean> {
    try {
      const deviceId = await this.deps.installationId();
      if (!deviceId) return true;
      const canAsk = sessionId !== null && accessToken !== null;
      const earlier = await this.lastDrop();
      if (!canAsk && earlier === "done") return true;
      // First, so an app closed before the answer finishes at its next start.
      // Already set, it may be cleared by a drop under way, which counts for
      // this session too.
      if (earlier !== "pending") await this.set(pendingFlag, true);
      if (!canAsk) return false;
      await this.deps.revoke(deviceId, sessionId, accessToken);
      return earlier !== "pending";
    } catch {
      return false;
    }
  }

  /** The phone's last drop, or none since its last registration. */
  private async lastDrop(): Promise<"pending" | "done" | "none"> {
    if (await this.isSet(pendingFlag)) return "pending";
    return (await this.isSet(unclaimedFlag)) ? "done" : "none";
  }

  private async drop(): Promise<void> {
    await this.set(pendingFlag, true);
    await this.set(unclaimedFlag, true);
    try {
      await this.deps.dropToken();
    } catch {
      return; // still pending
    }
    await this.set(pendingFlag, false);
  }

  private async isSet(key: string): Promise<boolean> {
    return (await this.deps.storage.getItem(key).catch(() => null)) === "1";
  }

  private set(key: string, value: boolean): Promise<void> {
    const { storage } = this.deps;
    return (value ? storage.setItem(key, "1") : storage.removeItem(key)).catch(
      () => undefined,
    );
  }

  private inTurn(work: () => Promise<void>): Promise<void> {
    const previous = this.turn;
    const run = withinTimeLimit(() => previous, { limitMs: TURN_LIMIT_MS })
      .catch(() => undefined)
      .then(work);
    this.turn = run.catch(() => undefined);
    return run;
  }
}
