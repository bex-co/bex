import AsyncStorage from "@react-native-async-storage/async-storage";
import * as SecureStore from "expo-secure-store";
import {
  CryptoDigestAlgorithm,
  digestStringAsync,
  randomUUID,
} from "expo-crypto";
import * as Notifications from "expo-notifications";
import { print } from "graphql";
import { clearRepoFrequency } from "@/features/agent-sessions/composer/repo-frequency";
import { mobileConfig } from "@/features/auth/config";
import type { SessionCleanup } from "@/features/auth/types";
import { workspaceSelectionPrefix } from "@/features/workspaces/workspace-selection";
import { MobileRevokeNotificationDeviceSessionDocument } from "@/generated-graphql";
import { dropPushToken } from "./expo-adapter";
import { clearInboxes } from "./inbox-store";
import { NotificationInstallationStore } from "./installation-store";
import { NotificationPreferences } from "./preferences";
import { SessionAlerts } from "./session-alerts";

const REVOKE_TIMEOUT_MS = 8_000;

export const installation = new NotificationInstallationStore(
  SecureStore,
  randomUUID,
);
export const preferences = new NotificationPreferences(
  AsyncStorage,
  (subject) => digestStringAsync(CryptoDigestAlgorithm.SHA256, subject),
);
export const sessionAlerts = new SessionAlerts({
  storage: AsyncStorage,
  installationId: () => installation.existing(),
  revoke: revokeDeviceSession,
  dropToken: dropPushToken,
});

/**
 * Sent with fetch, not through Apollo: ending a session aborts every Apollo
 * request, and this one has to outlive it.
 */
async function revokeDeviceSession(
  deviceId: string,
  sessionId: string,
  accessToken: string,
): Promise<void> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), REVOKE_TIMEOUT_MS);
  try {
    const response = await fetch(mobileConfig.graphqlUrl, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${accessToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        operationName: "MobileRevokeNotificationDeviceSession",
        query: print(MobileRevokeNotificationDeviceSessionDocument),
        variables: { deviceId, sessionId },
      }),
      signal: controller.signal,
    });
    const body = (await response.json()) as {
      data?: { revokeNotificationDeviceSession?: unknown } | null;
    };
    // 0 when this phone is registered under another id or session, if at all.
    const revoked = body.data?.revokeNotificationDeviceSession;
    if (typeof revoked !== "number" || revoked < 1)
      throw new Error("device session was not revoked");
  } finally {
    clearTimeout(timeout);
  }
}

/** Device preferences such as color scheme and language stay. */
async function clearWorkspaceData(): Promise<void> {
  const stored = AsyncStorage.getAllKeys();
  const repositories = clearRepoFrequency(stored);
  const keys = await stored;
  await Promise.all([
    repositories,
    clearInboxes(AsyncStorage, keys),
    ...keys
      .filter((key) => key.startsWith(workspaceSelectionPrefix))
      .map((key) => AsyncStorage.removeItem(key)),
  ]);
}

export const sessionCleanup: SessionCleanup = {
  clearLocal: async (session) => {
    // Not awaited: the next sign-in waits for this cleanup.
    void Notifications.dismissAllNotificationsAsync().catch(() => undefined);
    await Promise.all([
      preferences.settlePhoneFlag(session?.subject ?? null),
      clearWorkspaceData(),
    ]);
  },
  release: (session, accessToken) =>
    sessionAlerts.end(session.sessionId, accessToken),
};
