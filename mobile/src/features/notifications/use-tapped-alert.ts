import { useCallback, useRef } from "react";
import { useLastNotificationResponse } from "expo-notifications";
import { useFocusEffect, useNavigation } from "expo-router";
import { useAuth } from "@/features/auth/auth-provider";
import { backToStatus } from "@/features/navigation/open-page";
import { parseNotificationEnvelope } from "./deep-link";

/**
 * For a page beside the signed-in ones, which alone open alerts. When a link
 * started the app there are none, and a tapped alert would wait until the person
 * leaves this page. So the page gives way to Status, which opens the alert.
 *
 * `unanswered`: the page shows something that has no answer yet. An alert tapped
 * then waits until the person leaves, also when the answer comes meanwhile.
 */
export function useTappedAlert(unanswered = false): void {
  const tapped = useLastNotificationResponse();
  const { state: auth } = useAuth();
  const navigation = useNavigation();
  const waiting = useRef<typeof tapped>(null);
  const session = auth.status === "signedIn" ? auth.session : null;
  useFocusEffect(
    useCallback(() => {
      if (!tapped || !session) return;
      if (unanswered) waiting.current = tapped;
      if (waiting.current === tapped) return;
      // One of an earlier session opens nothing, so it closes nothing either.
      const alert = parseNotificationEnvelope(
        tapped.notification.request.content.data,
      );
      if (alert?.sessionId !== session.sessionId) return;
      const pages = navigation.getState()?.routes ?? [];
      if (!pages.some(({ name }) => name === "(app)")) backToStatus();
    }, [navigation, session, tapped, unanswered]),
  );
}
