import { lazy, Suspense } from "react";
import { I18nextProvider } from "react-i18next";
import { ThemeProvider } from "@/common/providers/theme-provider";
import { VisualViewportHeight } from "@/common/providers/visual-viewport-height";
import { WorkspaceProvider } from "@/features/workspaces/context";
import type { WorkspaceShape } from "@/features/workspaces/lib/selection";
import { CapabilitiesProvider } from "@/features/capabilities/context/capabilities-provider";
import { PaymentRequiredProvider } from "@/features/usage/context/payment-required";
import { ProtectedRetryProvider } from "@/common/providers/protected-retry-provider";
import { getActiveI18n } from "@/i18n/request-scope";

// Lazy so react-intl/formatjs (only OryToaster needs it) ships as its own async
// chunk instead of sitting in the always-mounted entry chunk (w9/m60 t004). The
// toaster is a portal target with nothing to paint until a flow raises a toast,
// so a `null` fallback is invisible and correct.
const OryToaster = lazy(() => import("./ory-toaster"));

// WorkspaceProvider lives here, not inside DashboardLayout: every authenticated
// route calls its data hooks (useServices, useDatabases, ...) in the PAGE
// component's own body, before returning `<DashboardLayout>{...}</DashboardLayout>`
// — those hooks' components are ancestors of DashboardLayout, not descendants,
// so a provider mounted inside DashboardLayout can never reach them. Mounting
// it here, above every route's `<Outlet/>`, makes it available regardless of
// where in a page's body a workspace-scoped hook is called.
export const RootProvider = ({
  children,
  initialWorkspaceId = null,
  initialWorkspaceShape = null,
  onWorkspaceChange,
}: {
  children: React.ReactNode;
  initialWorkspaceId?: string | null;
  initialWorkspaceShape?: WorkspaceShape | null;
  onWorkspaceChange?: () => void;
}) => {
  // Per-request instance on the server, shared singleton on the client
  // (i18n/request-scope) — so a concurrent SSR request's language change can
  // never reach this request's tree (w6/m103 Bug B).
  return (
    <I18nextProvider i18n={getActiveI18n()}>
      <ThemeProvider>
        <WorkspaceProvider
          initialWorkspaceId={initialWorkspaceId}
          initialWorkspaceShape={initialWorkspaceShape}
          onWorkspaceChange={onWorkspaceChange}
        >
          <CapabilitiesProvider>
            <PaymentRequiredProvider>
              <ProtectedRetryProvider>{children}</ProtectedRetryProvider>
            </PaymentRequiredProvider>
          </CapabilitiesProvider>
        </WorkspaceProvider>
        <VisualViewportHeight />
        <Suspense fallback={null}>
          <OryToaster />
        </Suspense>
      </ThemeProvider>
    </I18nextProvider>
  );
};
