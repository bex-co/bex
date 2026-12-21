import { AppToaster } from "@/common/providers/app-toaster";
import { ThemeProvider } from "@/common/providers/theme-provider";
import { VisualViewportHeight } from "@/common/providers/visual-viewport-height";
import { WorkspaceProvider } from "@/features/workspaces/context";
import type { WorkspaceShape } from "@/features/workspaces/lib/selection";
import { CapabilitiesProvider } from "@/features/capabilities/context/capabilities-provider";
import { PaymentRequiredProvider } from "@/features/usage/context/payment-required";
import { ProtectedRetryProvider } from "@/common/providers/protected-retry-provider";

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
  // The document shell above provides this tree's i18next instance
  // (shell-component.tsx): the request's own on the server, the singleton on
  // the client (w6/m103 Bug B).
  return (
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
      <AppToaster />
    </ThemeProvider>
  );
};
