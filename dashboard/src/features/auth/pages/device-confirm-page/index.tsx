import { useEffect, useRef, useState } from "react";
import { getRouteApi } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { devicePath, stashDeviceCode } from "@/features/auth/lib/device-code";
import type { DeviceErrorCode } from "@/common/server-fn/hydra-device";

const route = getRouteApi("/auth/device/");

/** Title/subtitle for a recoverable device-verification failure (w10/m8
 * t001). `missing_code`/`invalid_code` share the existing "expired" copy —
 * both remedy the same way: run `bex login` again. */
function deviceErrorCopy(
  code: DeviceErrorCode | null,
  t: ReturnType<typeof useTranslations>["t"],
): { title: string; subtitle: string } {
  switch (code) {
    case "unconfigured":
    case "session_unavailable":
    case "provider_unavailable":
      return {
        title: t("auth.deviceUnavailableTitle"),
        subtitle: t("auth.deviceUnavailableSubtitle"),
      };
    case "unexpected_client":
      return {
        title: t("auth.deviceRefusedTitle"),
        subtitle: t("auth.deviceRefusedSubtitle"),
      };
    case "denied":
      return {
        title: t("auth.deviceDeniedTitle"),
        subtitle: t("auth.deviceDeniedSubtitle"),
      };
    default:
      return {
        title: t("auth.deviceExpiredTitle"),
        subtitle: t("auth.deviceExpiredSubtitle"),
      };
  }
}

/**
 * The browser's first stop in `bex login` (docs/ADR012-auth.md §8a). The
 * route's GET handler hands a signed-in session's user_code/device_challenge
 * down as loader data, and the page posts them back to this same URL at once,
 * which pairs the code. Nobody decides here: the consent page that follows
 * names the account and shows the code this page leaves in the tab.
 */
export default function DeviceConfirmPage() {
  // The answer this document was served with. The browser runs the loaders again
  // on its own (when its first workspace resolves, or the language changes), and
  // only a document request has a `device`: following them would reload the page
  // over its own post.
  const loaderData = route.useLoaderData();
  const [{ device, deviceErrorCode }] = useState(loaderData);
  const { user_code: userCode, device_challenge: challenge } =
    route.useSearch();
  const { t } = useTranslations();
  const form = useRef<HTMLFormElement>(null);

  const pairingCode = device?.userCode;
  useEffect(() => {
    if (!pairingCode) return;
    stashDeviceCode(pairingCode);
    form.current?.submit();
  }, [pairingCode]);

  // Only a document request runs the server handler that produces `device`.
  // Landing here by client-side navigation — which is how the login-first
  // bounce returns (login-page navigates to `next`) — leaves the page with a
  // code/challenge and no view: reload it as a document so the handler can
  // answer. Terminates after one hop: the document response either renders
  // the view or redirects. A recovered error code means the handler already
  // answered — never re-trigger the reload loop for it.
  const needsDocumentLoad =
    !device && !deviceErrorCode && !!userCode && !!challenge;
  useEffect(() => {
    if (needsDocumentLoad) window.location.replace(window.location.href);
  }, [needsDocumentLoad]);

  if (!device) {
    const { title, subtitle } = deviceErrorCopy(deviceErrorCode, t);
    const canRetry =
      deviceErrorCode === "session_unavailable" ||
      deviceErrorCode === "provider_unavailable";
    return (
      <AuthPageShell title={title} subtitle={subtitle}>
        {!needsDocumentLoad && (
          <div className="flex flex-wrap justify-center gap-3">
            <Button asChild variant="outline">
              <a href="/">{t("common.goHome")}</a>
            </Button>
            {/* The code may still be good. A failed post put its reason in this
                page's address, so trying again is the address without it. */}
            {canRetry && userCode && challenge && (
              <Button asChild>
                <a href={devicePath({ userCode, challenge })}>
                  {t("common.tryAgain")}
                </a>
              </Button>
            )}
          </div>
        )}
      </AuthPageShell>
    );
  }

  return (
    <AuthPageShell
      title={t("auth.deviceTitle")}
      subtitle={t("auth.devicePairing")}
    >
      <form
        ref={form}
        method="POST"
        // The code is in the address too: without a session the server answers
        // before it reads the body, and leads back to this page.
        action={devicePath(device)}
        className="flex flex-col items-center gap-6"
      >
        <input type="hidden" name="user_code" value={device.userCode} />
        <input type="hidden" name="device_challenge" value={device.challenge} />
        <Loader2
          aria-hidden="true"
          className="size-6 animate-spin text-muted-foreground"
        />
        {/* For a page whose script does not post: none ran, or the browser's
            Back button restored it. */}
        <Button
          type="submit"
          variant="outline"
          className="animate-in fade-in fill-mode-backwards delay-3000 duration-300 motion-reduce:animate-none"
        >
          {t("auth.deviceContinue")}
        </Button>
      </form>
    </AuthPageShell>
  );
}
