import type { KeyValueStorage } from "../inbox-store";
import { SessionAlerts } from "../session-alerts";

const pendingKey = "bex.notifications.release.v1";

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

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

class Phone {
  calls: string[] = [];
  storage = new MemoryStorage();
  deviceId: string | null = "phone";
  revoke: () => Promise<void> = async () => {};
  drop: () => Promise<void> = async () => {};
  alerts = new SessionAlerts({
    storage: this.storage,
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
const offline = async () => {
  throw new Error("offline");
};

describe("SessionAlerts", () => {
  it("keeps the phone's token when the server ended the session's alerts", async () => {
    const phone = new Phone();
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.calls).toEqual(["revoke:phone:one:bearer"]);
    expect(phone.storage.values.has(pendingKey)).toBe(false);
  });

  it("drops the phone's token when the server could not be asked or refused", async () => {
    for (const bearer of [null, "bearer"]) {
      const phone = new Phone();
      phone.revoke = offline;
      await phone.alerts.end("one", bearer);
      await settle();
      expect(phone.calls.at(-1)).toBe("drop");
      expect(phone.storage.values.has(pendingKey)).toBe(false);
    }
  });

  it("does nothing on a phone that never registered", async () => {
    const phone = new Phone();
    phone.deviceId = null;
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.calls).toEqual([]);
  });

  it("drops the token later when it could not be dropped at sign-out", async () => {
    const phone = new Phone();
    phone.revoke = offline;
    phone.drop = offline;
    await phone.alerts.end("one", "bearer");
    await settle();
    expect(phone.storage.values.get(pendingKey)).toBe("1");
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
    expect(phone.storage.values.has(pendingKey)).toBe(false);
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

  it("a registration that did not happen leaves an earlier end pending", async () => {
    const phone = new Phone();
    phone.storage.values.set(pendingKey, "1");
    await phone.alerts.register(async () => false);
    expect(phone.storage.values.get(pendingKey)).toBe("1");
    await phone.alerts.register(async () => true);
    expect(phone.storage.values.has(pendingKey)).toBe(false);
  });
});
