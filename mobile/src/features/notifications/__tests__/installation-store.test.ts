import {
  NotificationInstallationStore,
  type SecretStorage,
} from "../installation-store";

const key = "bex.notification.installation.v2";
const earlierKey = "bex.notification.installation.v1";
const earlier = "11111111-1111-4111-8111-111111111111";
const fresh = "22222222-2222-4222-8222-222222222222";

function phone(kept: Record<string, string> = {}) {
  const items = new Map(Object.entries(kept));
  const written: unknown[] = [];
  const storage: SecretStorage = {
    WHEN_UNLOCKED_THIS_DEVICE_ONLY: 6,
    getItemAsync: async (name) => items.get(name) ?? null,
    setItemAsync: async (name, value, options) => {
      written.push(options);
      items.set(name, value);
    },
    deleteItemAsync: async (name) => void items.delete(name),
  };
  const ids = [fresh];
  const installation = new NotificationInstallationStore(
    storage,
    () => ids.shift() ?? "no second id",
  );
  return { installation, storage, items, written };
}

describe("NotificationInstallationStore", () => {
  it("creates one id, kept on this phone only", async () => {
    const { installation, items, written } = phone();
    expect(await installation.existing()).toBe(null);
    expect(await installation.getOrCreate()).toBe(fresh);
    expect(await installation.getOrCreate()).toBe(fresh);
    expect(await installation.existing()).toBe(fresh);
    expect([...items]).toEqual([[key, fresh]]);
    expect(written).toEqual([{ keychainAccessible: 6 }]);
  });

  it("answers an earlier version's id until the next registration replaces it", async () => {
    const { installation, items, written } = phone({ [earlierKey]: earlier });
    expect(await installation.existing()).toBe(earlier);
    expect(await installation.getOrCreate()).toBe(fresh);
    expect(await installation.existing()).toBe(fresh);
    expect([...items]).toEqual([[key, fresh]]);
    expect(written).toEqual([{ keychainAccessible: 6 }]);
  });

  it("registers under the new id when the earlier one cannot be deleted", async () => {
    const { installation, storage } = phone({ [earlierKey]: earlier });
    storage.deleteItemAsync = async () => {
      throw new Error("keychain");
    };
    expect(await installation.getOrCreate()).toBe(fresh);
    expect(await installation.existing()).toBe(fresh);
  });

  it("replaces an id that is not one", async () => {
    const { installation } = phone({ [key]: "x", [earlierKey]: "y" });
    expect(await installation.existing()).toBe(null);
    expect(await installation.getOrCreate()).toBe(fresh);
  });
});
