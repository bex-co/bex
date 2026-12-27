import { beforeEach, describe, expect, it, vi } from "vitest";
import { render } from "@testing-library/react";
import { useEffect, type ReactNode } from "react";

const primeSessionCache = vi.fn();
const holdTabToAccount = vi.fn(() => Promise.resolve());
const rootContext = vi.fn();

vi.mock("@/common/server-fn/session", () => ({ primeSessionCache }));
vi.mock("@/common/lib/ory/tab-account", () => ({ holdTabToAccount }));
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => rootContext(),
}));
vi.mock("@/i18n/use-language-hydration-sync", () => ({
  useLanguageHydrationSync: () => {},
}));
vi.mock("@tanstack/react-router", () => ({
  Outlet: () => null,
  useRouter: () => ({ invalidate: () => Promise.resolve() }),
  useMatches: () => false,
  useLocation: () => false,
}));
vi.mock("@tanstack/react-router-devtools", () => ({
  TanStackRouterDevtoolsPanel: () => null,
}));
vi.mock("@tanstack/react-devtools", () => ({ TanStackDevtools: () => null }));
const passThrough = ({ children }: { children?: ReactNode }) => <>{children}</>;
const pageEffect = vi.fn();
vi.mock("@/common/providers/root-provider", () => ({
  RootProvider: ({ children }: { children?: ReactNode }) => {
    useEffect(() => pageEffect(), []);
    return <>{children}</>;
  },
}));
vi.mock("@/common/providers/unsaved-changes-provider", () => ({
  UnsavedChangesProvider: passThrough,
}));
vi.mock("@/features/invites/invite-dialogs", () => ({
  InviteDialogs: () => null,
}));

vi.mock("@/features/notifications/components/browser-push-sync", () => ({
  BrowserPushSync: () => null,
}));

const { RootComponent } = await import("../root-component");

// w22/m1222/t005: hydration does not rerun the root beforeLoad, so the session
// the server rendered the document for must answer the first in-app
// navigation's check. Without it, that navigation waited for its own whoami
// (0.23 to 0.58 s from a host far from bex), long enough for the Metrics
// route's skeleton to draw and be held before any chart read left.
describe("RootComponent", () => {
  beforeEach(() => vi.clearAllMocks());

  it("seeds the browser's session memo with the server's session", () => {
    const session = { id: "session-1", identity: { id: "user-1" } };
    rootContext.mockReturnValue({
      session,
      workspaceId: null,
      workspaceShape: null,
    });

    render(<RootComponent />);

    expect(primeSessionCache).toHaveBeenCalledWith(session);
    expect(holdTabToAccount).toHaveBeenCalledWith(session, expect.any(String));
  });

  it("names the document's account before the page's own effects run", () => {
    rootContext.mockReturnValue({
      session: { id: "session-1", identity: { id: "user-1" } },
      workspaceId: null,
      workspaceShape: null,
    });

    render(<RootComponent />);

    expect(pageEffect).toHaveBeenCalledOnce();
    expect(holdTabToAccount).toHaveBeenCalledBefore(pageEffect);
  });
});
