import { useEffect, useState } from "react";
import { Link, useLocation, useNavigate } from "@tanstack/react-router";
import {
  type PendingInvite,
  peekPendingInvite,
  stashInviteTokenFromURL,
  takePendingInvite,
} from "@/common/lib/invite-token";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { InviteRouteSkeleton } from "@/common/components/route-skeletons";
import { InvitationFrame } from "./invitation-frame";

/** The emailed link's browser handoff (`/invite#invite=<token>`, or
 * `#org-invite=` for an organization, w7/083): it stores the bearer in this
 * tab and scrubs it from the URL before anything else. Signed in, it replaces
 * itself with the dashboard home, where Render's invite dialog opens over it
 * (w10/m1115). Signed out, it offers Sign up and Sign in with `next=/invite`,
 * so the token never enters an auth URL, and the dialog opens once they are
 * done. */
export function InviteFallbackPage({
  authenticated,
}: {
  authenticated: boolean;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { href } = useLocation();
  const [capture, setCapture] = useState<{
    href: string;
    invite: PendingInvite | null;
    unavailable: boolean;
  } | null>(null);
  useEffect(() => {
    const result = stashInviteTokenFromURL({ scrubAll: true });
    const unavailable = result === "unavailable";
    if (authenticated && !unavailable) {
      void navigate({ to: "/", replace: true });
      return;
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Capture and scrub the bearer on the client before rendering any action.
    setCapture({ href, invite: peekPendingInvite(), unavailable });
  }, [href, authenticated, navigate]);

  function leave() {
    takePendingInvite();
    void navigate({ to: "/", replace: true });
  }
  if (!capture || capture.href !== href)
    return <InviteRouteSkeleton authenticated={authenticated} />;
  const invite = capture.invite;
  if (!invite || authenticated)
    return (
      <InvitationFrame>
        <h1 className="text-2xl font-semibold">{t("invites.title")}</h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {t(
            capture.unavailable
              ? "invites.storageUnavailable"
              : "invites.invalid",
          )}
        </p>
        <Button className="mt-auto" onClick={leave}>
          {t("invites.continue")}
        </Button>
      </InvitationFrame>
    );
  const organization = invite.kind === "organization";
  return (
    <InvitationFrame>
      <div className="space-y-2">
        <h1 className="text-2xl font-semibold">
          {t(organization ? "invites.orgTitle" : "invites.title")}
        </h1>
        <p className="text-sm text-muted-foreground">
          {t(organization ? "invites.orgAuthenticate" : "invites.authenticate")}
        </p>
      </div>
      <div className="mt-auto flex flex-col gap-3">
        <Button asChild>
          <Link
            to="/auth/sign-up"
            search={{
              next: "/invite",
              flow: undefined,
              login_challenge: undefined,
            }}
          >
            {t("invites.signUp")}
          </Link>
        </Button>
        <Button variant="outline" asChild>
          <Link
            to="/auth/login"
            search={{
              next: "/invite",
              flow: undefined,
              login_challenge: undefined,
              aal: undefined,
            }}
          >
            {t("invites.signIn")}
          </Link>
        </Button>
        <Button variant="ghost" onClick={leave}>
          {t("invites.notNow")}
        </Button>
      </div>
    </InvitationFrame>
  );
}
