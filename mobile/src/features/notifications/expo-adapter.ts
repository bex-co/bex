import { Platform } from "react-native";
import * as Notifications from "expo-notifications";
import type {
  NotificationNativeAdapter,
  PermissionState,
} from "./registration-controller";
import { notificationPermissionState } from "./permission-state";

export const notificationChannelId = "bex-alerts";

/**
 * Makes the phone itself stop receiving. expo-notifications uploads a fresh
 * device token at every launch once an Expo token was read, which would undo
 * the native call, so that upload is turned off first; reading an Expo token
 * turns it on again. iOS unregisters on the spot, offline too. Android asks
 * Firebase to delete the token, which fails without a network.
 */
export async function dropPushToken(): Promise<void> {
  await Notifications.setAutoServerRegistrationEnabledAsync(false);
  await Notifications.unregisterForNotificationsAsync();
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
    return (await Notifications.getExpoPushTokenAsync({ projectId })).data;
  }
}
