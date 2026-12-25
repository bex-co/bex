import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import {
  PushNotificationEvent,
  PushNotificationSettingsDocument,
  PushNotificationUrgency,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import { PRIMED_WORKSPACE_READ } from "@/common/lib/fetch-policy";
import { publishedPushEvents } from "@/features/notifications/lib/push-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export const defaultPushNotificationSettings: PushNotificationSettingsInput = {
  enabled: true,
  events: [
    PushNotificationEvent.DeployFailed,
    PushNotificationEvent.ServerFailed,
    PushNotificationEvent.CronFailed,
  ],
  minimumUrgency: PushNotificationUrgency.Important,
  timeZone: "UTC",
  workingHours: [],
  quietHours: [],
  maxDeferralSeconds: 8 * 60 * 60,
  serviceOverrides: [],
};

export function clonePushSettings(
  settings: PushNotificationSettingsInput,
): PushNotificationSettingsInput {
  return {
    ...settings,
    events: [...settings.events],
    workingHours: settings.workingHours.map((range) => ({
      ...range,
      weekdays: [...range.weekdays],
    })),
    quietHours: settings.quietHours.map((range) => ({
      ...range,
      weekdays: [...range.weekdays],
    })),
    serviceOverrides: settings.serviceOverrides.map((override) => ({
      ...override,
      events: override.events ? [...override.events] : undefined,
    })),
  };
}

/**
 * Whether two push settings save the same thing: event and weekday lists are
 * sets, so toggling a filter off and back on is not a change (w4/435).
 */
export function samePushSettings(
  a: PushNotificationSettingsInput,
  b: PushNotificationSettingsInput,
): boolean {
  return canonicalPushSettings(a) === canonicalPushSettings(b);
}

function canonicalPushSettings(
  settings: PushNotificationSettingsInput,
): string {
  const sorted = <T>(list: readonly T[]) => [...list].sort();
  const copy = clonePushSettings(settings);
  return JSON.stringify({
    ...copy,
    events: sorted(copy.events),
    workingHours: copy.workingHours.map((range) => ({
      ...range,
      weekdays: sorted(range.weekdays),
    })),
    quietHours: copy.quietHours.map((range) => ({
      ...range,
      weekdays: sorted(range.weekdays),
    })),
    serviceOverrides: copy.serviceOverrides.map((override) => ({
      ...override,
      events: override.events ? sorted(override.events) : undefined,
    })),
  });
}

/**
 * The caller's push policy in the selected workspace, which also filters that
 * workspace's browser alerts. Loading until a workspace is selected, so the
 * form never shows, or saves, another one's policy.
 */
export function usePushNotificationSettings() {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, refetch } = useQuery(
    PushNotificationSettingsDocument,
    {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved,
      ...PRIMED_WORKSPACE_READ,
      // As useNotificationSettings: a refused read caches no null for the next
      // mount to draw as a savable form of defaults.
      errorPolicy: "none",
    },
  );

  const settings = useMemo<PushNotificationSettingsInput>(() => {
    const raw = data?.pushNotificationSettings;
    if (!raw) return clonePushSettings(defaultPushNotificationSettings);
    return {
      enabled: raw.enabled,
      events: [...raw.events],
      minimumUrgency: raw.minimumUrgency,
      timeZone: raw.timeZone,
      workingHours: raw.workingHours.map((range) => ({
        weekdays: [...range.weekdays],
        start: range.start,
        end: range.end,
      })),
      quietHours: raw.quietHours.map((range) => ({
        weekdays: [...range.weekdays],
        start: range.start,
        end: range.end,
      })),
      maxDeferralSeconds: raw.maxDeferralSeconds,
      serviceOverrides: raw.serviceOverrides.map((override) => ({
        serviceId: override.serviceId,
        enabled: override.enabled,
        events: override.events ? [...override.events] : undefined,
        minimumUrgency: override.minimumUrgency,
      })),
    };
  }, [data?.pushNotificationSettings]);

  const eventUrgencies = useMemo(
    () => publishedPushEvents(data?.pushEventUrgencies ?? []),
    [data?.pushEventUrgencies],
  );

  return {
    settings,
    eventUrgencies,
    available: data?.pushNotificationsAvailable ?? false,
    webPushAvailable: data?.webPushAvailable ?? false,
    vapidPublicKey: data?.webPushVapidPublicKey ?? "",
    loading: !resolved || (loading && !data?.pushNotificationSettings),
    error,
    refetch,
  };
}
