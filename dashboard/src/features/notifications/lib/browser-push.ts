/** How long a sign-out waits for the browser to drop its push subscription. */
export const DROP_BROWSER_PUSH_TIMEOUT_MS = 2000;

export function browserSupportsPush(): boolean {
  return (
    typeof window !== "undefined" &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}

/** This browser's own push subscription, whichever account turned it on. */
export async function browserPushSubscription(): Promise<PushSubscription | null> {
  const registration =
    await navigator.serviceWorker.getRegistration("/push-sw.js");
  return (await registration?.pushManager.getSubscription()) ?? null;
}

/**
 * Drop this browser's push subscription at a sign-out, so it shows no more of
 * the account's alerts. It needs no session, so it works however the session
 * ended: the push service then refuses the endpoint, and bex-api prunes its
 * row at the next delivery (docs/runbooks/web-push.md §4).
 *
 * Best effort: it never throws and never holds a sign-out past
 * `DROP_BROWSER_PUSH_TIMEOUT_MS`.
 */
export async function dropBrowserPush(): Promise<void> {
  if (!browserSupportsPush()) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    await Promise.race([
      browserPushSubscription().then((sub) => sub?.unsubscribe()),
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, DROP_BROWSER_PUSH_TIMEOUT_MS);
      }),
    ]);
  } catch {
    // The sign-out goes ahead.
  } finally {
    clearTimeout(timer);
  }
}
