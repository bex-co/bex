import { mock } from "node:test";

import type { KeyValueStorage } from "../inbox-store";
import { type BeforeToken, SessionAlerts } from "../session-alerts";

const pendingFlag = "bex.notifications.release.v1";
const unclaimedFlag = "bex.notifications.unclaimed.v1";

class MemoryStorage implements KeyValueStorage {
  values = new Map<string, string>();
  async getItem(key: string) {
    return this.values.get(key) ?? null;
  }
  async setItem(key: string, value: string) {
    this.values.set(key, value);
  }
  async removeItem(key: string) {
    this.values.delete(key);
  }
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

class Phone {
  calls: string[] = [];
  deviceId: string | null = "phone";
  revoke: () => Promise<void> = async () => {};
  drop: () => Promise<void> = async () => {};
  alerts: SessionAlerts;
  /** A start of the app: only `storage` is older than it. */
  constructor(readonly storage = new MemoryStorage()) {
    this.alerts = new SessionAlerts({
      storage,
      installationId: async () => this.deviceId,
      revoke: (deviceId, sessionId, accessToken) => {
        this.calls.push(`revoke:${deviceId}:${sessionId}:${accessToken}`);
        return this.revoke();
      },
      dropToken: () => {
        this.calls.push("drop");
        return this.drop();
      },
    });
  }
}
const offline = async () => {
  throw new Error("offline");
};
const refused = async (beforeToken: BeforeToken) => {
  await beforeToken(false);
  throw new Error("refused");
};
const accepted = async (beforeToken: BeforeToken) => {
  await beforeToken(false);
  return true;
};

describe("SessionAlerts", () => {
  afterEach(() => mock.timers.reset());

  it("keeps the phone's token when the server ended the session's alerts", async () => {
    const phone = new Phone();
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.calls).toEqual(["revoke:phone:one:bearer"]);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("drops the phone's token when the server could not be asked or refused", async () => {
    for (const bearer of [null, "bearer"]) {
      const phone = new Phone();
      phone.revoke = offline;
      await phone.alerts.end("one", bearer);
      await settle();
      expect(phone.calls.at(-1)).toBe("drop");
      expect(phone.storage.values.has(pendingFlag)).toBe(false);
    }
  });

  it("does nothing on a phone that never registered", async () => {
    const phone = new Phone();
    phone.deviceId = null;
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.calls).toEqual([]);
  });

  it("stops a phone without a session once, unless it never registered", async () => {
    const phone = new Phone();
    await phone.alerts.end(null, null);
    await settle();
    expect(phone.calls).toEqual(["drop"]);
    // The next start, and one whose session is refused.
    for (const session of [null, "two"]) {
      const next = new Phone(phone.storage);
      await next.alerts.end(session, null);
      await settle();
      expect(next.calls).toEqual([]);
    }

    await phone.alerts.register(accepted);
    phone.deviceId = null;
    await phone.alerts.end(null, null);
    await settle();
    expect(phone.calls).toEqual(["drop"]);
  });

  it("drops once when an end meets the retry of an earlier one", async () => {
    const phone = new Phone();
    phone.storage.values.set(pendingFlag, "1");
    let dropped = () => {};
    phone.drop = () => new Promise((resolve) => (dropped = resolve));
    const retrying = phone.alerts.retry();
    await settle();
    // What the end writes now is stored after the drop has cleared its mark.
    const { storage } = phone;
    const store = storage.setItem.bind(storage);
    storage.setItem = async (key, value) => {
      await retrying;
      await store(key, value);
    };
    void phone.alerts.end(null, null);
    await settle();
    dropped();
    await settle();
    expect(phone.calls).toEqual(["drop"]);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("drops the token later when it could not be dropped at sign-out", async () => {
    const phone = new Phone();
    phone.revoke = offline;
    phone.drop = offline;
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.storage.values.get(pendingFlag)).toBe("1");
    phone.drop = async () => {};
    await phone.alerts.retry();
    await phone.alerts.retry();
    expect(phone.calls.filter((call) => call === "drop").length).toBe(2);
  });

  it("does not forget an earlier session when a later one ends well", async () => {
    const phone = new Phone();
    phone.revoke = offline;
    phone.drop = offline;
    await phone.alerts.end("one", "bearer");
    await settle();
    phone.revoke = async () => {};
    phone.drop = async () => {};
    await phone.alerts.end("two", "bearer");
    await settle();
    expect(phone.calls.slice(-2)).toEqual(["revoke:phone:two:bearer", "drop"]);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("registers a new session only after the previous one's end", async () => {
    const phone = new Phone();
    let answer = () => {};
    phone.revoke = () =>
      new Promise((_, reject) => {
        answer = () => reject(new Error("timed out"));
      });
    void phone.alerts.end("one", "bearer");
    const registered = phone.alerts.register(async () => {
      phone.calls.push("register");
      return true;
    });
    await settle();
    expect(phone.calls.includes("register")).toBe(false);
    answer();
    await registered;
    await phone.alerts.retry();
    expect(phone.calls.slice(1)).toEqual(["drop", "register"]);
  });

  it("drops the token when a registration was still on its way to the server", async () => {
    const phone = new Phone();
    let finish = () => {};
    const registering = phone.alerts.register(
      () =>
        new Promise((resolve) => {
          finish = () => resolve(true);
        }),
    );
    await settle();
    await phone.alerts.end("one", "bearer");
    expect(phone.calls.includes("drop")).toBe(false);
    finish();
    await registering;
    await settle();
    expect(phone.calls).toEqual(["revoke:phone:one:bearer", "drop"]);
  });

  it("an end stays pending until its own drop, whatever a registration under way becomes", async () => {
    for (const optIn of [false, true]) {
      const phone = new Phone();
      phone.revoke = () => new Promise(() => {});
      let accept = () => {};
      const registering = phone.alerts.register(async (beforeToken) => {
        await beforeToken(optIn);
        await new Promise<void>((resolve) => (accept = resolve));
        return true;
      });
      await settle();
      void phone.alerts.end("one", "bearer");
      await settle();
      accept();
      expect(await registering).toBe(true);
      await settle();
      expect(phone.calls).toEqual(["revoke:phone:one:bearer"]);
      const next = new Phone(phone.storage);
      await next.alerts.retry();
      await next.alerts.retry();
      expect(next.calls).toEqual(["drop"]);
    }
  });

  it("an end sees a registration under way also when an earlier one outlasted its turn", async () => {
    mock.timers.enable({ apis: ["setTimeout"] });
    const phone = new Phone();
    const finish: (() => void)[] = [];
    for (let i = 0; i < 2; i += 1) {
      void phone.alerts.register(
        () => new Promise((resolve) => finish.push(() => resolve(true))),
      );
    }
    await settle();
    expect(finish.length).toBe(1);
    mock.timers.tick(60_000);
    await settle();
    expect(finish.length).toBe(2);
    finish[0]();
    await settle();
    await phone.alerts.end("one", "bearer");
    finish[1]();
    await settle();
    expect(phone.calls).toEqual(["revoke:phone:one:bearer", "drop"]);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("a registration that did not happen leaves an earlier end pending", async () => {
    const phone = new Phone();
    phone.storage.values.set(pendingFlag, "1");
    await phone.alerts.register(async () => false);
    expect(phone.storage.values.get(pendingFlag)).toBe("1");
    await phone.alerts.register(async () => true);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("a registration that failed over an earlier end finishes that end", async () => {
    const phone = new Phone();
    phone.storage.values.set(pendingFlag, "1");
    await phone.alerts.register(refused).catch(() => undefined);
    await settle();
    expect(phone.calls).toEqual(["drop"]);
    expect(phone.storage.values.has(pendingFlag)).toBe(false);
  });

  it("keeps the phone quiet after an end the server missed, until one is registered", async () => {
    const phone = new Phone();
    phone.revoke = offline;
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.storage.values.get(unclaimedFlag)).toBe("1");
    phone.calls = [];
    // Without a read of the token there is nothing to undo.
    await phone.alerts.register(async () => false);
    await phone.alerts.retry();
    expect(phone.calls).toEqual([]);

    for (const work of [
      refused,
      async (beforeToken: BeforeToken) => {
        await beforeToken(false);
        return false;
      },
    ]) {
      await phone.alerts.register(work).catch(() => undefined);
      await settle();
      expect(phone.calls.splice(0)).toEqual(["drop"]);
      expect(phone.storage.values.get(unclaimedFlag)).toBe("1");
      expect(phone.storage.values.has(pendingFlag)).toBe(false);
    }

    await phone.alerts.register(accepted);
    expect(phone.storage.values.size).toBe(0);
    let error: unknown;
    await phone.alerts.register(refused).catch((caught) => (error = caught));
    await settle();
    expect((error as Error).message).toBe("refused");
    expect(phone.calls).toEqual([]);
  });

  it("drops the token of a first registration that failed", async () => {
    const phone = new Phone();
    await phone.alerts
      .register(async (beforeToken) => {
        await beforeToken(true);
        throw new Error("refused");
      })
      .catch(() => undefined);
    await settle();
    expect(phone.calls).toEqual(["drop"]);
  });

  it("drops at the next start when the app closed during a registration", async () => {
    const phone = new Phone();
    void phone.alerts.register(async (beforeToken) => {
      await beforeToken(true);
      return new Promise(() => {});
    });
    await settle();
    expect(phone.calls).toEqual([]);
    const next = new Phone(phone.storage);
    await next.alerts.retry();
    expect(next.calls).toEqual(["drop"]);
  });

  it("tells of a failure before the drop, and registers again only after it", async () => {
    const phone = new Phone();
    let dropped = () => {};
    phone.drop = () =>
      new Promise((resolve) => {
        dropped = resolve;
      });
    let failed = false;
    await phone.alerts
      .register(async (beforeToken) => {
        await beforeToken(true);
        throw new Error("refused");
      })
      .catch(() => {
        failed = true;
      });
    expect(failed).toBe(true);
    const again = phone.alerts.register(async () => {
      phone.calls.push("register");
      return true;
    });
    await settle();
    expect(phone.calls).toEqual(["drop"]);
    dropped();
    await again;
    expect(phone.calls).toEqual(["drop", "register"]);
    expect(phone.storage.values.size).toBe(0);
  });
});
