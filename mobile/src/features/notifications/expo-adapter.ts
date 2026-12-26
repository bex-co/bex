import { Platform } from "react-native";
import { requireNativeModule } from "expo";
import * as Notifications from "expo-notifications";
import type {
  NotificationNativeAdapter,
  PermissionState,
} from "./registration-controller";
import { withinTimeLimit } from "@/common/time-limit";
import { notificationPermissionState } from "./permission-state";

export const notificationChannelId = "bex-alerts";

/** The last read of an Expo token: it outlives the wait for it. */
let tokenRead: Promise<unknown> = Promise.resolve();

/**
 * Makes the phone itself stop receiving. expo-notifications registers the
 * phone and uploads its device token at every launch once an Expo token was
 * read, which would undo the native call, so that is turned off first; reading
 * an Expo token turns it on again. iOS unregisters on the spot, offline too.
 * Android asks Firebase to delete the token, which fails without a network.
 */
export async function dropPushToken(): Promise<void> {
  const timedOut = await withinTimeLimit(() => tokenRead).then(
    () => null,
    (error: unknown) => error,
  );
  // The package's call also aborts an upload in flight, so it goes first.
  await Notifications.setAutoServerRegistrationEnabledAsync(false).catch(
    turnOffAutoRegistration,
  );
  await Notifications.unregisterForNotificationsAsync();
  // A read that ends after this turns the phone on again: drop once more later.
  if (timedOut) throw timedOut;
}

/**
 * The package turns its launch registration off with a null, and iOS takes the
 * setting only as text. The module's name is internal to Expo: check it on an
 * upgrade (scripts/startup-requests-tests.js runs the installed package).
 */
function turnOffAutoRegistration(): Promise<void> {
  return requireNativeModule<{
    setRegistrationInfoAsync(info: string): Promise<void>;
  }>("NotificationsServerRegistrationModule").setRegistrationInfoAsync(
    JSON.stringify({ isEnabled: false }),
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
    const read = Notifications.getExpoPushTokenAsync({ projectId });
    tokenRead = read.catch(() => undefined);
    return (await withinTimeLimit(() => read)).data;
  }
}
