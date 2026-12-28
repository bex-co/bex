import type { ApolloClient } from "@apollo/client";
import {
  MobileNotificationDeviceSubscriptionsDocument,
  MobileNotificationInboxDocument,
  MobileMarkPushNotificationReadDocument,
  MobileRegisterNotificationDeviceSubscriptionDocument,
  MobileUnregisterNotificationDeviceSubscriptionDocument,
} from "@/generated-graphql";
import type { SupportedLanguage } from "@/common/preferences/preferences";
import type { DeviceSubscriptionClient } from "./registration-controller";
import type { RemoteNotificationInboxItem } from "./inbox-store";

export class ApolloNotificationSubscriptionClient implements DeviceSubscriptionClient {
  constructor(
    private readonly client: ApolloClient,
    private readonly workspaceId: string,
    /** The language the app is in, for the server to write alerts in. */
    private readonly language: () => SupportedLanguage,
  ) {}

  async list(): Promise<{ available: boolean }> {
    const result = await this.client.query({
      query: MobileNotificationDeviceSubscriptionsDocument,
      variables: { ownerId: this.workspaceId },
      fetchPolicy: "network-only",
    });
    return { available: result.data?.pushNotificationsAvailable === true };
  }

  async register(input: {
    deviceId: string;
    sessionId: string;
    provider: "expo";
    platform: "ios" | "android";
    token: string;
  }): Promise<void> {
    await this.client.mutate({
      mutation: MobileRegisterNotificationDeviceSubscriptionDocument,
      variables: {
        ...input,
        language: this.language(),
        ownerId: this.workspaceId,
      },
    });
  }

  /**
   * Names no workspace: bex-api ends the registration where it is, which can
   * be a workspace this phone was in before.
   */
  async unregister(deviceId: string): Promise<void> {
    await this.client.mutate({
      mutation: MobileUnregisterNotificationDeviceSubscriptionDocument,
      variables: { deviceId },
    });
  }

  async inbox(limit = 100): Promise<RemoteNotificationInboxItem[]> {
    const result = await this.client.query({
      query: MobileNotificationInboxDocument,
      variables: {
        limit,
        language: this.language(),
        ownerId: this.workspaceId,
      },
      fetchPolicy: "network-only",
    });
    return (result.data?.notificationInbox ?? []).map((item) => ({
      id: item.id,
      event: String(item.event).toLowerCase(),
      route: item.deepLink,
      title: item.title,
      body: item.body,
      receivedAt: Date.parse(item.occurredAt),
      read: item.readAt != null,
    }));
  }

  async markNotificationRead(id: string): Promise<void> {
    await this.client.mutate({
      mutation: MobileMarkPushNotificationReadDocument,
      variables: { id, ownerId: this.workspaceId },
    });
  }
}
