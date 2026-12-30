import * as SecureStore from "expo-secure-store";
import type { DiscoveryDocument } from "expo-auth-session";
import { AuthFailure } from "./errors";
import { mobileConfig } from "./config";
import {
  parsePendingOAuthAuthorization,
  parseStoredSession,
} from "./session-validation";
import type {
  AccountChoice,
  AuthStorage,
  DiscoveryStorage,
  PendingOAuthAuthorization,
  PendingOAuthStorage,
  StoredSession,
} from "./types";

const STORAGE_KEY = "bex.mobile.oauth.v1";
const PENDING_STORAGE_KEY = "bex.mobile.oauth.pending.v1";
const DISCOVERY_STORAGE_KEY = "bex.mobile.oauth.discovery.v1";
const ACCOUNT_CHOICE_KEY = "bex.mobile.oauth.choose-account.v1";
const OPTIONS: SecureStore.SecureStoreOptions = {
  keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
  keychainService: "co.bex.mobile.oauth",
};

/** A store that refuses is asked this often in all, so for some 3 seconds. */
const TRIES = 12;
const PAUSE_MS = 250;

/**
 * Android's keystore can refuse for a moment, for one when it dropped the
 * operation for another app's (`ERROR_KEY_OPERATION_EXPIRED`), and take the same
 * request right after. The last refusal is the answer, or the one after which
 * the request is no longer `wanted`.
 */
async function patiently<T>(
  ask: () => Promise<T>,
  wanted: () => boolean = () => true,
): Promise<T> {
  for (let tries = 1; ; tries++) {
    try {
      return await ask();
    } catch (error) {
      if (tries === TRIES || !wanted()) throw error;
      await new Promise((resolve) => setTimeout(resolve, PAUSE_MS));
      if (!wanted()) throw error;
    }
  }
}

export class SecureAuthStorage implements AuthStorage {
  async load(): Promise<StoredSession | null> {
    try {
      if (!(await SecureStore.isAvailableAsync())) {
        throw new AuthFailure("storage");
      }
      const encoded = await patiently(() =>
        SecureStore.getItemAsync(STORAGE_KEY, OPTIONS),
      );
      if (!encoded) return null;
      const session = parseStoredSession(JSON.parse(encoded), {
        issuer: mobileConfig.oauthIssuer,
        clientId: mobileConfig.oauthClientId,
      });
      if (!session) await this.clear();
      return session;
    } catch (error) {
      if (error instanceof AuthFailure) throw error;
      await this.remove().catch(() => undefined);
      throw new AuthFailure("storage");
    }
  }

  async save(session: StoredSession, wanted?: () => boolean): Promise<void> {
    try {
      if (!(await SecureStore.isAvailableAsync())) {
        throw new AuthFailure("storage");
      }
      const encoded = JSON.stringify(session);
      await patiently(
        () => SecureStore.setItemAsync(STORAGE_KEY, encoded, OPTIONS),
        wanted,
      );
    } catch {
      await this.remove().catch(() => undefined);
      throw new AuthFailure("storage");
    }
  }

  async clear(): Promise<void> {
    await patiently(this.remove);
  }

  /** Once: after a refusal of 3 seconds nobody waits for another one. */
  private remove = () => SecureStore.deleteItemAsync(STORAGE_KEY, OPTIONS);
}

export class SecurePendingOAuthStorage implements PendingOAuthStorage {
  async load(): Promise<PendingOAuthAuthorization | null> {
    try {
      if (!(await SecureStore.isAvailableAsync())) {
        throw new AuthFailure("storage");
      }
      const encoded = await patiently(() =>
        SecureStore.getItemAsync(PENDING_STORAGE_KEY, OPTIONS),
      );
      if (!encoded) return null;
      const pending = parsePendingOAuthAuthorization(JSON.parse(encoded), {
        issuer: mobileConfig.oauthIssuer,
        clientId: mobileConfig.oauthClientId,
        redirectUri: mobileConfig.oauthRedirectUri,
      });
      if (!pending) await this.clear();
      return pending;
    } catch (error) {
      if (error instanceof AuthFailure) throw error;
      await this.remove().catch(() => undefined);
      throw new AuthFailure("storage");
    }
  }

  async save(value: PendingOAuthAuthorization): Promise<void> {
    try {
      if (!(await SecureStore.isAvailableAsync())) {
        throw new AuthFailure("storage");
      }
      const encoded = JSON.stringify(value);
      await patiently(() =>
        SecureStore.setItemAsync(PENDING_STORAGE_KEY, encoded, OPTIONS),
      );
    } catch {
      await this.remove().catch(() => undefined);
      throw new AuthFailure("storage");
    }
  }

  async clear(): Promise<void> {
    await patiently(this.remove);
  }

  private remove = () =>
    SecureStore.deleteItemAsync(PENDING_STORAGE_KEY, OPTIONS);
}

/** Kept until a sign-in completes, so an abandoned one asks again. */
export const secureAccountChoice: AccountChoice = {
  needed: async () => {
    try {
      return (
        (await SecureStore.getItemAsync(ACCOUNT_CHOICE_KEY, OPTIONS)) === "1"
      );
    } catch {
      return false;
    }
  },
  mark: async () => {
    await SecureStore.setItemAsync(ACCOUNT_CHOICE_KEY, "1", OPTIONS).catch(
      () => undefined,
    );
  },
  clear: async () => {
    await SecureStore.deleteItemAsync(ACCOUNT_CHOICE_KEY, OPTIONS).catch(
      () => undefined,
    );
  },
};

/**
 * The endpoints a refresh needs, so a launch does not wait for discovery.
 * Nothing here is secret; one store for all of auth keeps the rule simple. A
 * failure costs only the shortcut, so it never reaches the session.
 */
export class SecureDiscoveryStorage implements DiscoveryStorage {
  async load(): Promise<DiscoveryDocument | null> {
    const encoded = await SecureStore.getItemAsync(
      DISCOVERY_STORAGE_KEY,
      OPTIONS,
    );
    return encoded ? (JSON.parse(encoded) as DiscoveryDocument) : null;
  }

  async save(value: DiscoveryDocument): Promise<void> {
    const metadata = value.discoveryDocument;
    // The whole document is over SecureStore's 2 KB guidance.
    const stored = {
      discoveryDocument: {
        issuer: metadata?.issuer,
        code_challenge_methods_supported:
          metadata?.code_challenge_methods_supported,
      },
      authorizationEndpoint: value.authorizationEndpoint,
      tokenEndpoint: value.tokenEndpoint,
      userInfoEndpoint: value.userInfoEndpoint,
      revocationEndpoint: value.revocationEndpoint,
    };
    await SecureStore.setItemAsync(
      DISCOVERY_STORAGE_KEY,
      JSON.stringify(stored),
      OPTIONS,
    );
  }
}
