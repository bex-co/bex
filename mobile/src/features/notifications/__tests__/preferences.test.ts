import type { KeyValueStorage } from "../inbox-store";
import { NotificationPreferences } from "../preferences";

const phoneKey = "bex.notifications.enabled.v1";

function setup(flag?: string) {
  const values = new Map<string, string>();
  if (flag) values.set(phoneKey, flag);
  const storage: KeyValueStorage = {
    getItem: async (key) => values.get(key) ?? null,
    setItem: async (key, value) => void values.set(key, value),
    removeItem: async (key) => void values.delete(key),
  };
  const preferences = new NotificationPreferences(
    storage,
    async (value) => `digest-of-${value.length}-${value.at(-1)}`,
  );
  return { values, preferences };
}

describe("NotificationPreferences", () => {
  it("keeps one choice per account and never stores the subject", async () => {
    const { values, preferences } = setup();
    await preferences.forAccount("person-a").setEnabled(true);
    expect(await preferences.forAccount("person-a").wasEnabled()).toBe(true);
    expect(await preferences.forAccount("person-b").wasEnabled()).toBe(false);
    expect([...values.keys()].join()).not.toContain("person-a");
    await preferences.forAccount("person-a").setEnabled(false);
    expect(await preferences.forAccount("person-a").wasEnabled()).toBe(false);
  });

  it("gives the phone-wide flag to the account signed in at the upgrade", async () => {
    const { values, preferences } = setup("1");
    expect(await preferences.forAccount("person-a").wasEnabled()).toBe(true);
    expect(values.has(phoneKey)).toBe(false);
    expect(await preferences.forAccount("person-b").wasEnabled()).toBe(false);
  });

  it("gives the phone-wide flag to nobody when nobody was signed in", async () => {
    const { values, preferences } = setup("1");
    await preferences.settlePhoneFlag(null);
    expect(values.size).toBe(0);
    expect(await preferences.forAccount("person-b").wasEnabled()).toBe(false);
  });
});
