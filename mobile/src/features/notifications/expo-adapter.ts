import { Platform } from "react-native";
import { requireNativeModule } from "expo";
import * as Notifications from "expo-notifications";
import type {
  NotificationNativeAdapter,
  PermissionState,
} from "./registration-controller";
import { withinTimeLimit } from "@/common/time-limit";
import { parseNotificationEnvelope } from "./deep-link";
import { notificationPermissionState } from "./permission-state";

export const notificationChannelId = "bex-alerts";

/** The last read of an Expo token: it outlives the wait for it. */
let tokenRead: Promise<unknown> = Promise.resolve();

/**
 * Makes the phone itself stop receiving. iOS unregisters on the spot, offline
 * too. Android asks Firebase to delete the token, which fails without a network.
 */
export async function dropPushToken(): Promise<void> {
  const timedOut = await withinTimeLimit(() => tokenRead).then(
    () => null,
    (error: unknown) => error,
  );
  // It also aborts an upload in flight, so it goes first.
  await turnOffAutoRegistration();
  await Notifications.unregisterForNotificationsAsync();
  // A read that ends after this may register the phone: drop once more later.
  if (timedOut) throw timedOut;
}

/**
 * Once an Expo token was read, expo-notifications registers the phone by itself
 * at every launch, signed in or not, which could undo a drop. The app registers
 * at each start with alerts on, so it leaves the package's own off.
 *
 * The package turns it off with a null, and iOS takes the setting only as text.
 * The module's name is internal to Expo: check it on an upgrade
 * (scripts/launch/push-registration-tests.js runs the installed package).
 */
function turnOffAutoRegistration(): Promise<void> {
  return Notifications.setAutoServerRegistrationEnabledAsync(false).catch(() =>
    requireNativeModule<{
      setRegistrationInfoAsync(info: string): Promise<void>;
    }>("NotificationsServerRegistrationModule").setRegistrationInfoAsync(
      JSON.stringify({ isEnabled: false }),
    ),
  );
}

/**
 * Removes the alerts of these inbox items, on Android only. bex-api sends the
 * item's id as the alert's tag, and Android keeps an alert it showed itself
 * under that. One the app showed may be kept under Firebase's message id, so it
 * is found by its data.
 */
export async function dismissAlerts(ids: readonly string[]): Promise<void> {
  if (Platform.OS !== "android") return;
  const shown = await Notifications.getPresentedNotificationsAsync();
  const byApp = shown
    .map(({ request }) => request)
    .filter(({ content }) => {
      const envelope = parseNotificationEnvelope(content.data);
      return envelope !== null && ids.includes(envelope.notificationId);
    })
    .map(({ identifier }) => identifier);
  await Promise.all(
    [...ids, ...byApp].map((identifier) =>
      Notifications.dismissNotificationAsync(identifier),
    ),
  );
}

export class ExpoNotificationAdapter implements NotificationNativeAdapter {
  async permission(): Promise<PermissionState> {
    return notificationPermissionState(
      await Notifications.getPermissionsAsync(),
      Platform.OS,
    );
  }

  async requestPermission(): Promise<PermissionState> {
    return notificationPermissionState(
      await Notifications.requestPermissionsAsync({
        ios: { allowAlert: true, allowBadge: true, allowSound: true },
      }),
      Platform.OS,
    );
  }

  async ensureAndroidChannel(): Promise<void> {
    if (Platform.OS !== "android") return;
    await Notifications.setNotificationChannelAsync(notificationChannelId, {
      name: "bex alerts",
      importance: Notifications.AndroidImportance.HIGH,
      showBadge: true,
    });
  }

  async expoToken(projectId: string): Promise<string> {
    const read = Notifications.getExpoPushTokenAsync({ projectId }).finally(
      () => turnOffAutoRegistration().catch(() => undefined),
    );
    tokenRead = read.catch(() => undefined);
    return (await withinTimeLimit(() => read)).data;
  }
}
