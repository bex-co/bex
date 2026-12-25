import { useState } from "react";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { toast } from "sonner";
import { EMPTY_LOGIN_SEARCH } from "@/common/lib/auth/auth";
import { endBrowserSession } from "@/common/lib/ory/logout";
import { useTranslations } from "@/common/hooks/use-translations";

type SignOut = {
  signOut: () => void;
  signingOut: boolean;
};

/** End the browser's session, then go on with `after`. A failed sign-out keeps
 * the person here with a toast. */
function useEndSession(after: () => Promise<void> | void): SignOut {
  const { t } = useTranslations();
  const [signingOut, setSigningOut] = useState(false);

  const signOut = () => {
    if (signingOut) return;
    setSigningOut(true);
    void (async () => {
      try {
        await endBrowserSession();
        await after();
      } catch (error) {
        console.error("Logout failed:", error);
        setSigningOut(false);
        toast.error(t("auth.logoutFailedSubtitle"));
      }
    })();
  };

  return { signOut, signingOut };
}

/**
 * Sign out now and land on the sign-in page, as the account menu's "Log out"
 * does: the click is the explicit user action (codex #12), so there is no
 * second confirmation. GET /auth/logout keeps its own, since a cross-site link
 * could reach it. `next` is where the sign-in continues: an invite's Switch
 * accounts returns to the invite (w10/m1104).
 */
export function useSignOut(next?: string): SignOut {
  const navigate = useNavigate();
  const router = useRouter();
  return useEndSession(async () => {
    await router.invalidate();
    void navigate({
      to: "/auth/login",
      search: { ...EMPTY_LOGIN_SEARCH, next },
    });
  });
}

/**
 * Sign out, then hand the browser to `url`, where another account signs in:
 * the authorization a consent page restarts at Hydra. The page is left for
 * good, so it keeps its busy state.
 */
export function useSignOutTo(url: string | undefined): SignOut {
  return useEndSession(() => {
    if (url) window.location.assign(url);
  });
}
