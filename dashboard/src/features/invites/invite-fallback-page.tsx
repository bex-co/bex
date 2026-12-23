import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import {
  stashInviteTokenFromURL,
  takePendingInvite,
} from "@/common/lib/invite-token";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { InviteRouteSkeleton } from "@/common/components/route-skeletons";
import { InvitationFrame } from "./invitation-frame";

/** The emailed link's browser handoff: `/team-invite/<token>` and
 * `/org-invite/<token>` redirect to `/invite#invite=<token>` (`#org-invite=`
 * for an organization), the link itself until w10/079. It stores the bearer in
 * this tab and scrubs it from the URL before anything else. Signed in, it replaces
 * itself with the dashboard home, where Render's invite dialog opens over it
 * (w10/m1115). Signed out, it replaces itself with the sign-up page, which
 * names what the link invites to, as Render sends a signed-out invite link to
 * its sign-up page (w10/m1207); `next=/invite` brings the visitor back after
 * sign-up or sign-in, and the token never enters an auth URL. A browser that
 * cannot keep the token stays here and is told so. */
export function InviteFallbackPage({
  authenticated,
}: {
  authenticated: boolean;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { href } = useLocation();
  const [unavailableAt, setUnavailableAt] = useState<string | null>(null);
  useEffect(() => {
    if (stashInviteTokenFromURL({ scrubAll: true }) === "unavailable") {
      // eslint-disable-next-line react-hooks/set-state-in-effect -- Capture and scrub the bearer on the client before rendering any action.
      setUnavailableAt(href);
      return;
    }
    if (authenticated) {
      void navigate({ to: "/", replace: true });
      return;
    }
    void navigate({
      to: "/auth/sign-up",
      search: { next: "/invite", flow: undefined, login_challenge: undefined },
      replace: true,
    });
  }, [href, authenticated, navigate]);

  function leave() {
    takePendingInvite();
    void navigate({ to: "/", replace: true });
  }
  if (unavailableAt !== href)
    return <InviteRouteSkeleton authenticated={authenticated} />;
  return (
    <InvitationFrame>
      <h1 className="text-2xl font-semibold">{t("invites.title")}</h1>
      <p role="alert" className="text-sm text-muted-foreground">
        {t("invites.storageUnavailable")}
      </p>
      <Button className="mt-auto" onClick={leave}>
        {t("invites.continue")}
      </Button>
    </InvitationFrame>
  );
}
