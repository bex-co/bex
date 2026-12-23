import type { KeyValueStorage } from "./inbox-store";
import type { RegistrationPreference } from "./registration-controller";

const prefix = "bex.notifications.enabled.v2:";
/** One flag for the whole phone, written by versions up to 0.3.1. */
const phoneKey = "bex.notifications.enabled.v1";

/** Whether each account that used this phone turned alerts on here. */
export class NotificationPreferences {
  constructor(
    private readonly storage: KeyValueStorage,
    private readonly digest: (value: string) => Promise<string>,
  ) {}

  forAccount(subject: string): RegistrationPreference {
    return {
      wasEnabled: async () => {
        await this.settlePhoneFlag(subject);
        const key = await this.key(subject);
        return (await this.storage.getItem(key).catch(() => null)) === "1";
      },
      setEnabled: async (value) => {
        const key = await this.key(subject);
        if (value) await this.storage.setItem(key, "1");
        else await this.storage.removeItem(key);
        await this.storage.removeItem(phoneKey);
      },
    };
  }

  /**
   * Gives the old phone-wide flag to the account whose session the upgrade
   * found, or to nobody, and deletes it.
   */
  async settlePhoneFlag(subject: string | null): Promise<void> {
    const flag = await this.storage.getItem(phoneKey).catch(() => null);
    if (flag === null) return;
    if (subject !== null && flag === "1")
      await this.storage.setItem(await this.key(subject), "1");
    await this.storage.removeItem(phoneKey);
  }

  private async key(subject: string): Promise<string> {
    return prefix + (await this.digest(subject));
  }
}
