import type * as SecureStore from "expo-secure-store";

export type SecretStorage = Pick<
  typeof SecureStore,
  | "getItemAsync"
  | "setItemAsync"
  | "deleteItemAsync"
  | "WHEN_UNLOCKED_THIS_DEVICE_ONLY"
>;

const installationKey = "bex.notification.installation.v2";
/** Kept by earlier versions, and by a phone's backup. */
const earlierKey = "bex.notification.installation.v1";
const validInstallationId = /^[0-9a-f-]{36}$/i;

/**
 * Names this phone to bex-api, which keeps one push registration per id. The
 * id stays out of backups, so another phone never has the same one.
 */
export class NotificationInstallationStore {
  constructor(
    private readonly storage: SecretStorage,
    private readonly generateId: () => string,
  ) {}

  /** Null on a phone that never registered for push. */
  async existing(): Promise<string | null> {
    return (await this.read(installationKey)) ?? this.read(earlierKey);
  }

  /**
   * The id to register under. An id of an earlier version is replaced, not
   * copied: another phone may have it too. bex-api moves the phone's push token
   * to the new one.
   */
  async getOrCreate(): Promise<string> {
    const kept = await this.read(installationKey);
    if (kept) return kept;
    const created = this.generateId();
    if (!validInstallationId.test(created)) {
      throw new Error("invalid notification installation id");
    }
    await this.storage.setItemAsync(installationKey, created, {
      keychainAccessible: this.storage.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
    });
    await this.storage.deleteItemAsync(earlierKey).catch(() => undefined);
    return created;
  }

  private async read(key: string): Promise<string | null> {
    const stored = await this.storage.getItemAsync(key);
    return stored && validInstallationId.test(stored) ? stored : null;
  }
}
