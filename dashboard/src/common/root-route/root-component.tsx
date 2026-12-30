import { TanStackRouterDevtoolsPanel } from "@tanstack/react-router-devtools";
import { RootProvider } from "@/common/providers/root-provider";
import { UnsavedChangesProvider } from "@/common/providers/unsaved-changes-provider";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { PaymentSetupGate } from "@/features/onboarding/components/payment-setup-gate";
import { PasswordSetupGate } from "@/features/onboarding/components/password-setup-gate";
import { WorkspaceLoginGate } from "@/features/workspaces/components/workspace-login-gate";
import { TwoFactorSetupDialog } from "@/features/workspaces/components/two-factor-setup-dialog";
import { InviteDialogs } from "@/features/invites/invite-dialogs";
import { BrowserPushSync } from "@/features/notifications/components/browser-push-sync";
import { AccountThemeSync } from "@/features/appearance/components/account-theme-sync";
import { TanStackDevtools } from "@tanstack/react-devtools";
import {
  Outlet,
  useLocation,
  useRouter,
  useMatches,
} from "@tanstack/react-router";
import { useLanguageHydrationSync } from "@/i18n/use-language-hydration-sync";
import { useRootContext } from "@/common/hooks/use-root-context";
import { useCallback, useEffect, useLayoutEffect } from "react";
import i18n from "@/i18n/init";
import { holdTabToAccount } from "@/common/lib/ory/tab-account";
import { primeSessionCache } from "@/common/server-fn/session";
import { currentHref } from "@/common/lib/safe-next";

export const RootComponent = () => {
  useLanguageHydrationSync();
  const { session, workspaceId, workspaceShape } = useRootContext();
  const router = useRouter();
  // The ONE persistent dashboard shell. Mounting `DashboardLayout` here — above
  // the `<Outlet/>`, once — means the sidebar + header survive every
  // navigation; only the routed content inside swaps. Gated on `staticData.chrome`
  // so auth / health / redirect-shim / 404 routes stay bare. Between two chrome
  // routes the `<DashboardLayout>` element holds its slot, so React reconciles
  // it (no remount) and the router's pending fallback paints inside the shell
  // rather than blanking the viewport. `PaymentSetupGate` sits inside the
  // shell, around the routed content only: a workspace the payment gate still
  // refuses is sent to the sign-up wall from any app route (ADR075 D7), while
  // bare routes (auth, the wall itself, consent/device, 404) are never gated.
  // An unverified session never gets here: the root route sends it to
  // /auth/verification, whatever it opens (ADR075 D8).
  // `PasswordSetupGate` wraps the shell itself: someone who entered the emailed
  // sign-up code but has not chosen a password goes to /setup/password (D8).
  // `WorkspaceLoginGate` is the outermost gate around the routed content,
  // inside the shell: a workspace whose login requirement the member does
  // not meet is replaced there by Render's dialog for it (a login method,
  // w1/219; two-factor authentication, w1/259). `TwoFactorSetupDialog` is
  // Render's reminder that another of their workspaces requires 2FA.
  // `InviteDialogs` is Render's invite dialogs: one organization invite, then
  // one workspace invite per page load (w10/078), each an emailed link's
  // invite of that kind (w10/m1115) or else, since signing in joins nothing,
  // the first pending one this browser has not dismissed (w10/m1104). They
  // are offered on the payment wall too, so an invitee who signed up joins
  // before paying for a workspace of their own.
  // `AccountThemeSync` binds the signed-in account's theme to the theme
  // provider (w3/m531), so the account's stored theme wins over the
  // browser's copy and every change is written to the account.
  // `BrowserPushSync` makes the browser's alerts the signed-in account's, on
  // bare pages too, so another account's stop wherever the sign-in lands.
  // `UnsavedChangesProvider` is Render's root unsaved-changes warning (w3/118):
  // a navigation away from an edited, unsaved settings row asks first.
  const chrome = useMatches({
    select: (matches) => matches.some((m) => m.staticData?.chrome),
  });
  const onPaymentWall = useLocation({
    select: (location) => location.pathname === "/setup/payment",
  });
  const invalidate = useCallback(() => {
    void router.invalidate();
  }, [router]);

  // Hydration trusts the server's root beforeLoad and does not rerun it, so
  // the account the server rendered this document for becomes the tab's here,
  // and its session answers the first navigation's check (w22/m1222/t005). In a
  // layout effect, so that what the browser kept for another account is gone
  // before the page's own effects read or write there.
  useLayoutEffect(() => {
    void holdTabToAccount(session, currentHref());
    primeSessionCache(session);
  }, [session]);

  // Route heads read the same i18n singleton as visible page copy. Re-running
  // the active matches on a language change updates static and dynamic titles
  // without a client-only document.title side channel.
  useEffect(() => {
    i18n.on("languageChanged", invalidate);
    return () => {
      i18n.off("languageChanged", invalidate);
    };
  }, [invalidate]);

  return (
    <RootProvider
      initialWorkspaceId={workspaceId}
      initialWorkspaceShape={workspaceShape}
      onWorkspaceChange={invalidate}
    >
      <BrowserPushSync />
      <FocusKeeper />
      <UnsavedChangesProvider>
        {chrome ? (
          <PasswordSetupGate>
            <AccountThemeSync />
            <TwoFactorSetupDialog />
            <InviteDialogs />
            <DashboardLayout>
              <WorkspaceLoginGate>
                <PaymentSetupGate>
                  <Outlet />
                </PaymentSetupGate>
              </WorkspaceLoginGate>
            </DashboardLayout>
          </PasswordSetupGate>
        ) : (
          <>
            {onPaymentWall && <InviteDialogs />}
            <Outlet />
          </>
        )}
      </UnsavedChangesProvider>
      {import.meta.env.DEV && (
        <TanStackDevtools
          config={{
            position: "bottom-right",
          }}
          plugins={[
            {
              name: "Tanstack Router",
              render: <TanStackRouterDevtoolsPanel />,
            },
          ]}
        />
      )}
    </RootProvider>
  );
};

export default RootComponent;
