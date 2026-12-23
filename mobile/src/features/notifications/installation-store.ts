export interface SecretStorage {
  getItemAsync(key: string): Promise<string | null>;
  setItemAsync(key: string, value: string): Promise<void>;
}

const installationKey = "bex.notification.installation.v1";
const validInstallationId = /^[0-9a-f-]{36}$/i;

export class NotificationInstallationStore {
  constructor(
    private readonly storage: SecretStorage,
    private readonly generateId: () => string,
  ) {}

  /** Null on a phone that never registered for push. */
  async existing(): Promise<string | null> {
    const stored = await this.storage.getItemAsync(installationKey);
    return stored && validInstallationId.test(stored) ? stored : null;
  }

  async getOrCreate(): Promise<string> {
    const existing = await this.existing();
    if (existing) return existing;
    const created = this.generateId();
    if (!validInstallationId.test(created)) {
      throw new Error("invalid notification installation id");
    }
    await this.storage.setItemAsync(installationKey, created);
    return created;
  }
}
