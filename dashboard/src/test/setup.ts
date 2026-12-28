import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach, vi } from "vitest";

// Testing Library's default asyncUtilTimeout is 1000ms, which flakes under
// multi-agent host CPU contention (e.g. a 1035ms waitFor while Vitest's own
// testTimeout is 30000ms). 3000ms absorbs brief scheduling stalls while real
// hangs still fail quickly.
configure({ asyncUtilTimeout: 3000 });

// React Testing Library unmounts rendered trees after each test, but Radix
// FocusScope dispatches its unmount autofocus event from a zero-delay timer,
// and `input-otp@1.4.2` (mounted by Ory TOTP/code inputs) schedules uncleared
// 0ms/10ms/50ms `syncTimeouts` that call `setMirrorSelectionStart` even after
// unmount. Drain those timers while this test file's jsdom realm is still
// alive; otherwise a callback can fire after teardown and throw
// `ReferenceError: window is not defined` or be rejected by the old DOM.
// `input-otp` injects `#input-otp-style` on mount and never removes it, so
// only tests that actually mount `input-otp` wait 60ms.
//
// A button in an Ory form debounces its spinner by 100ms from the press, and
// again from the answer, and `usehooks-ts@3.1.1` cancels a second debounce on
// unmount, not the one that runs. So a test that pressed one waits 120ms:
// 100ms, and room for `lodash.debounce` to set its timer again when it fires a
// little early.
let oryButtonPressed = false;
if (typeof document !== "undefined") {
  document.addEventListener(
    "click",
    ({ target }) => {
      if (!(target instanceof Element)) return;
      if (target.closest("button")?.closest('[data-testid^="ory/"]')) {
        oryButtonPressed = true;
      }
    },
    { capture: true },
  );
}

afterEach(async () => {
  cleanup();

  // Reset sessionStorage between tests. `useReauthDraft` (w3/m80 t005) mirrors
  // an in-progress editor draft there; without this, a test that unmounts
  // mid-edit would leave a draft that the next test's editor restores on mount,
  // silently opening it into edit mode. (localStorage is left alone — some
  // suites seed it once in beforeAll, e.g. i18n/workspace persistence.)
  try {
    window.sessionStorage.clear();
  } catch {
    // no storage in this environment — nothing to reset
  }

  const otpStyle =
    typeof document !== "undefined"
      ? document.getElementById("input-otp-style")
      : null;
  const drainMs = oryButtonPressed ? 120 : otpStyle ? 60 : 0;
  otpStyle?.remove();
  oryButtonPressed = false;

  if (vi.isFakeTimers()) {
    await vi.advanceTimersByTimeAsync(drainMs);
    return;
  }

  await new Promise<void>((resolve) => setTimeout(resolve, drainMs));
});

// Replace the server-biased createIsomorphicFn runtime with a client-biased
// one before anything imports it (hoisted above the imports below) — tests
// are the client environment. See src/test/tanstack-start-fn-stubs.ts.
vi.mock("@tanstack/react-start", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@tanstack/react-start")>();
  const stubs = await import("./tanstack-start-fn-stubs");
  return { ...actual, createIsomorphicFn: stubs.createIsomorphicFn };
});

// Role-awareness (w9/m84) is read through useCapabilities, which calls Apollo's
// useQuery — so any component test that renders a gated control would otherwise
// need an ApolloProvider. Mock it here with a permissive default (every
// capability granted = the pre-m84 behavior) so unrelated tests are unaffected;
// gating tests override per file with vi.mocked(useCapabilities).mockReturnValue.
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: vi.fn(() => ({
    role: "ADMIN",
    canView: true,
    canViewLogs: true,
    canOperate: true,
    canCreate: true,
    canViewSensitive: true,
    canManageKeys: true,
    canManage: true,
    canManageBilling: true,
    canViewBilling: true,
    canViewActivity: true,
    loading: false,
    loaded: true,
    stale: false,
    unavailable: false,
    generation: 1,
    allows: () => true,
    denied: () => false,
    reasonKey: () => undefined,
    refresh: async () => undefined,
  })),
}));
// …and get that default back after every test, so a test that models a lower
// role needs no reset of its own. A file that unmocks the hook, or mocks it
// with a plain function, has no mock here to reset.
afterEach(() => {
  if (vi.isMockFunction(useCapabilities)) {
    vi.mocked(useCapabilities).mockReset();
  }
});

// The paid-only strips read the workspace's removed payment method through
// Apollo (w1/295), so default to "not removed". Tests of the dimmed strip
// override per file with vi.mocked(usePaymentMethodRemoved).mockReturnValue;
// the hook's own test unmocks it.
vi.mock("@/features/usage/hooks/use-payment-method-removed", () => ({
  usePaymentMethodRemoved: vi.fn(() => false),
}));
afterEach(() => {
  if (vi.isMockFunction(usePaymentMethodRemoved)) {
    vi.mocked(usePaymentMethodRemoved).mockReset();
  }
});

// A database's Plan page reads the workspace's billing status through Apollo
// (w37/068), so default to unknown, which asks for no card. Tests of the
// payment-method warning override per file with
// vi.mocked(useBillingStatus).mockReturnValue; the hook's own test unmocks it.
vi.mock("@/features/usage/hooks/use-billing-status", () => ({
  useBillingStatus: vi.fn(() => ({
    status: null,
    addCard: () => undefined,
    addingCard: false,
    addCardReason: undefined,
  })),
}));
afterEach(() => {
  if (vi.isMockFunction(useBillingStatus)) {
    vi.mocked(useBillingStatus).mockReset();
  }
});

// The protected-environment gates of a datastore's and an environment group's
// controls (w4/m594) read the resource's action projection through Apollo, so
// default to "nothing refused", as useCapabilities above grants everything.
// Gating tests override per file with adminOnlyAs (test/mocks/admin-only) or
// vi.mocked(...).mockReturnValue; the hooks' own test unmocks them.
vi.mock("@/features/capabilities/hooks/use-admin-only-actions", () => ({
  useAdminOnlyActions: vi.fn(() => () => undefined),
  useAdminOnlyGates: vi.fn(() => () => ({
    reason: undefined,
    refused: false,
  })),
}));

// The signed-in account, which a tab's drafts and SQL console history belong
// to, is read from the root route's context, so default to one account for
// every test that renders an editor without that route. Tests of an account
// change override per file with vi.mocked(useAccountId).mockReturnValue.
vi.mock("@/common/hooks/use-account-id", () => {
  const signIn = { account: "usr-test", session: "sess-test" };
  return {
    useAccountId: vi.fn(() => signIn.account),
    useSignIn: vi.fn(() => signIn),
  };
});

// Whether the caller may open a service's shell (w4/726) is read from the
// service's action projection through Apollo too, so default to "may": the
// Shell tab and the Connect menu render as before. Gating tests override per
// file with vi.mocked(useShellGate).mockReturnValue; the hook's own test
// unmocks it.
vi.mock("@/features/services/hooks/use-shell-gate", () => ({
  useShellGate: vi.fn(() => ({ gate: { kind: "ready" }, reason: undefined })),
}));

// Whether the workspace is offered Router (w21/042) is the router flag AND the
// companion service's answer, read through Apollo's useQuery — so every test
// that renders the sidebar or the ⌘K palette would otherwise need an
// ApolloProvider. Default to "not offered", the common case; tests of the
// gating override per file, and the hook's own test unmocks it.
vi.mock(
  "@/common/components/dashboard-layout/use-router-nav-available",
  () => ({
    useRouterNavAvailable: vi.fn(() => false),
  }),
);

// The workspace switcher lists the caller's organizations (w7/m464) through
// Apollo's useQuery, so every test that renders the sidebar would otherwise
// need an ApolloProvider. Default to "in no organization", the common case;
// the switcher's and the org pages' tests override per file.
vi.mock("@/features/organizations/hooks/use-organizations", () => ({
  useOrganizations: vi.fn(() => ({ organizations: [] })),
}));

// The shell, the create forms and their frames read whether the workspace's
// next resource is its first (w1/m686) through Apollo's useQuery, so every test
// that renders one would otherwise need an ApolloProvider. Default to "not the
// first", an existing workspace's answer; tests of a first resource override
// per file with vi.mocked(useFirstResource).mockReturnValue, which the reset
// below undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/projects/hooks/use-first-resource", () => ({
  useFirstResource: vi.fn(() => false),
}));
afterEach(() => {
  if (vi.isMockFunction(useFirstResource)) {
    vi.mocked(useFirstResource).mockReset();
  }
});

// The Postgres and Key Value create frames read their loader's plan catalog
// from the cache (w1/182) through Apollo's useQuery, so every test that renders
// one would otherwise need an ApolloProvider. Default to "not read yet", the
// frame's state while the catalog read is in flight; tests of the frames
// override per file with vi.mocked(…).mockReturnValue, which the reset below
// undoes after each test, and the hooks' own test unmocks them.
vi.mock("@/common/hooks/use-cached-datastore-plans", () => ({
  useCachedDatabasePlans: vi.fn(() => []),
  useCachedKeyValuePlans: vi.fn(() => []),
}));
afterEach(() => {
  for (const hook of [useCachedDatabasePlans, useCachedKeyValuePlans]) {
    if (vi.isMockFunction(hook)) vi.mocked(hook).mockReset();
  }
});

// The service and Blueprint create frames read their loader's Git connection
// from the cache (w1/189) through Apollo's useQuery, so every test that renders
// one would otherwise need an ApolloProvider. Default to "not read yet", the
// frame's state while that read is in flight; tests of the frames override per
// file with vi.mocked(useCachedGitConnected).mockReturnValue, which the reset
// below undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/git/hooks/use-cached-git-connected", () => ({
  useCachedGitConnected: vi.fn(() => undefined),
}));
afterEach(() => {
  if (vi.isMockFunction(useCachedGitConnected)) {
    vi.mocked(useCachedGitConnected).mockReset();
  }
});

// The service and build source Environment frames count each list from the
// cache (w1/211) through Apollo's useQuery and the route's params, so every
// test that renders one would otherwise need an ApolloProvider and a router.
// Default to "not read yet", which draws the representative counts and a
// service's default Secret Files card; tests of the frames override per file
// with vi.mocked(useCachedEnvironmentFrame).mockReturnValue, which the reset
// below undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/services/hooks/use-cached-environment-frame", () => ({
  useCachedEnvironmentFrame: vi.fn(() => ({})),
}));
afterEach(() => {
  if (vi.isMockFunction(useCachedEnvironmentFrame)) {
    vi.mocked(useCachedEnvironmentFrame).mockReset();
  }
});

// New Build Source's frame draws its Link Services rows from the cached
// services list (w1/247) through Apollo's useQuery, so every test that renders
// it would otherwise need an ApolloProvider. Default to "not read yet", which
// draws the card's empty sentence as the form does until its read lands; tests
// of the frame override per file with
// vi.mocked(useCachedLinkableServices).mockReturnValue, which the reset below
// undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/build-sources/hooks/use-cached-linkable-services", () => ({
  useCachedLinkableServices: vi.fn(() => undefined),
}));
afterEach(() => {
  if (vi.isMockFunction(useCachedLinkableServices)) {
    vi.mocked(useCachedLinkableServices).mockReset();
  }
});

// An environment group's page counts its linked services from the cached
// Environment Groups list (w1/214) through Apollo's useQuery, so every test
// that renders the page would otherwise need an ApolloProvider. Default to
// "not read yet", which draws one representative row; tests of the frame
// override per file with vi.mocked(useCachedEnvGroup).mockReturnValue,
// which the reset below undoes after each test, and the hook's own test
// unmocks it.
vi.mock("@/features/env-groups/hooks/use-cached-env-group", () => ({
  useCachedEnvGroup: vi.fn(() => null),
}));
afterEach(() => {
  if (vi.isMockFunction(useCachedEnvGroup)) {
    vi.mocked(useCachedEnvGroup).mockReset();
  }
});

// The signed-in shell binds the account's theme (w3/m531) through Apollo's
// useQuery, so every test that renders the root shell would otherwise need an
// ApolloProvider. Default to "no account bound"; the hook's own test unmocks
// it.
vi.mock("@/features/appearance/hooks/use-account-theme-sync", () => ({
  useAccountThemeSync: vi.fn(),
}));

// Whether the workspace's pipeline minutes are spent (w3/108) is read through
// Apollo's useQuery from Manual Build, Manual Deploy and a build source's
// Trigger Build, so every test that renders them would otherwise need an
// ApolloProvider. Default to "minutes remain"; the gating tests override per
// file with vi.mocked(usePipelineMinutesExceeded).mockReturnValue, which the
// reset below undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/usage/hooks/use-pipeline-minutes-exceeded", () => ({
  usePipelineMinutesExceeded: vi.fn(() => false),
}));
afterEach(() => {
  if (vi.isMockFunction(usePipelineMinutesExceeded)) {
    vi.mocked(usePipelineMinutesExceeded).mockReset();
  }
});

// The workspace's and the environment's inbound IP rules every Networking
// panel shows above its own (w4/m710) are read through Apollo's useQuery, so
// every test that renders a service, Postgres, Key Value or environment
// Networking panel would otherwise need an ApolloProvider. Default to "still
// reading", which draws only the levels' skeleton; tests of the levels
// override per file with vi.mocked(useInboundIPLevels).mockReturnValue, which
// the reset below undoes after each test, and the hook's own test unmocks it.
vi.mock("@/common/hooks/use-inbound-ip-levels", () => ({
  useInboundIPLevels: vi.fn(() => ({ state: "loading" })),
}));
afterEach(() => {
  if (vi.isMockFunction(useInboundIPLevels)) {
    vi.mocked(useInboundIPLevels).mockReset();
  }
});

// `IPAllowListEditor`'s "Use my IP address" lookup (w4/759) reads the root
// session and fetches `https://api.ipify.org` on mount; default to "unknown"
// so unrelated panel tests need neither a router nor a network stub, and let
// the editor/consumer tests override per test while the hook's own test
// unmocks it.
vi.mock("@/common/hooks/use-viewer-ip-rule", () => ({
  useViewerIPRule: vi.fn(() => null),
}));
afterEach(() => {
  if (vi.isMockFunction(useViewerIPRule)) {
    vi.mocked(useViewerIPRule).mockReset();
  }
});

// The Managed OIDC providers bex may recommend (w1/m701) are read through
// Apollo's useQuery from every Environment editor and a service's linked
// groups card (w1/212), so every test that renders one would otherwise need
// an ApolloProvider. Default to "none enabled", which
// draws no recommendation; the recommendation's tests override per file with
// vi.mocked(useOidcRecommendedProviders).mockReturnValue, which the reset below
// undoes after each test, and the hook's own test unmocks it.
// The mock is hoisted rather than imported below: importing the module here
// would load the actual one, and Apollo with it, before every test file.
const { useOidcRecommendedProviders } = vi.hoisted(() => ({
  useOidcRecommendedProviders: vi.fn(() => ({
    providers: [],
    loading: false,
  })),
}));
vi.mock(
  "@/features/services/hooks/use-oidc-recommendation",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-oidc-recommendation")
    >()),
    useOidcRecommendedProviders,
  }),
);
afterEach(() => {
  useOidcRecommendedProviders.mockReset();
});

// An empty log explorer reads its newest line and the plan's window (w4/m884)
// through Apollo's useQuery, so every test that renders an explorer would
// otherwise need an ApolloProvider. Default to "not asked", which keeps each
// explorer's own empty copy; the empty state's tests override per file with
// vi.mocked(useMostRecentLog).mockReturnValue, which the reset below undoes
// after each test, and the hook's own test unmocks it.
vi.mock("@/features/logs/hooks/use-most-recent-log", () => ({
  useMostRecentLog: vi.fn(() => ({ status: "idle" })),
}));
afterEach(() => {
  if (vi.isMockFunction(useMostRecentLog)) {
    vi.mocked(useMostRecentLog).mockReset();
  }
});

// A deploy's and a build's log panel offer Download logs (w4/m885), whose
// hook reads the plan's window and the logs through Apollo, so every test
// that renders a panel would otherwise need an ApolloProvider. Default to
// "no item", the panel's menu without it; the item's tests override per file
// with vi.mocked(useDownloadLogs).mockReturnValue, which the reset below
// undoes after each test, and the hook's own test unmocks it.
vi.mock("@/features/logs/hooks/use-download-logs", () => ({
  useDownloadLogs: vi.fn(() => undefined),
}));
afterEach(() => {
  if (vi.isMockFunction(useDownloadLogs)) {
    vi.mocked(useDownloadLogs).mockReset();
  }
});

import i18n from "@/i18n/init";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";
import { useBillingStatus } from "@/features/usage/hooks/use-billing-status";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import {
  useCachedDatabasePlans,
  useCachedKeyValuePlans,
} from "@/common/hooks/use-cached-datastore-plans";
import { useCachedGitConnected } from "@/features/git/hooks/use-cached-git-connected";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";
import { useCachedEnvGroup } from "@/features/env-groups/hooks/use-cached-env-group";
import { useCachedLinkableServices } from "@/features/build-sources/hooks/use-cached-linkable-services";
import { useInboundIPLevels } from "@/common/hooks/use-inbound-ip-levels";
import { useViewerIPRule } from "@/common/hooks/use-viewer-ip-rule";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import { useMostRecentLog } from "@/features/logs/hooks/use-most-recent-log";
import { useDownloadLogs } from "@/features/logs/hooks/use-download-logs";
import enResources from "@/i18n/resources-en";
import zhResources from "@/i18n/resources-zh";

// Every catalog is lazy-loaded in the app (an `import()` gated behind
// `ensureLanguage`), so `i18n.changeLanguage("zh")` alone has no catalog, and
// neither has a render before `hydrate()`. Tests render in English and switch
// language synchronously, so register both catalogs once here.
i18n.addResourceBundle("en", "translation", enResources, true, true);
i18n.addResourceBundle("zh", "translation", zhResources, true, true);

// Mock DOM-specific globals only in DOM environments
if (typeof window !== "undefined") {
  // Mock localStorage with proper typing
  const localStorageMock: Storage = {
    getItem: vi.fn(),
    setItem: vi.fn(),
    removeItem: vi.fn(),
    clear: vi.fn(),
    key: vi.fn(),
    length: 0,
  };

  // Defined rather than assigned: assigning goes through Vitest's global
  // setter to jsdom's window, whose `localStorage` is getter-only from jsdom
  // 30 on. This is the descriptor `vi.stubGlobal` installs, so a test's own
  // stub restores to this mock.
  Object.defineProperty(globalThis, "localStorage", {
    value: localStorageMock,
    writable: true,
    configurable: true,
    enumerable: true,
  });

  // Mock ResizeObserver
  global.ResizeObserver = class ResizeObserver {
    constructor(_callback: ResizeObserverCallback) {}
    observe() {}
    unobserve() {}
    disconnect() {}
  };

  // Mock scrollIntoView + the Pointer Capture API. jsdom implements neither;
  // Radix primitives (e.g. the Select trigger) call hasPointerCapture during a
  // userEvent click and throw without these, so any test that drives a shadcn
  // Select needs them.
  if (typeof Element !== "undefined") {
    Element.prototype.scrollIntoView = vi.fn();
    Element.prototype.hasPointerCapture = vi.fn(() => false);
    Element.prototype.setPointerCapture = vi.fn();
    Element.prototype.releasePointerCapture = vi.fn();
  }

  // ProseMirror positions selections with Range geometry. jsdom exposes
  // Range, but not these layout methods, so rich-editor interactions otherwise
  // fail while dispatching an otherwise-valid document transaction.
  if (typeof Range !== "undefined") {
    Range.prototype.getBoundingClientRect = vi.fn(() => new DOMRect());
    Range.prototype.getClientRects = vi.fn(
      () =>
        ({
          length: 0,
          item: () => null,
          [Symbol.iterator]: function* () {},
        }) as DOMRectList,
    );
  }
  if (typeof Document !== "undefined") {
    Document.prototype.elementFromPoint = vi.fn(
      () => document.activeElement ?? document.body,
    );
  }

  // Mock matchMedia (jsdom doesn't implement it) — used by useIsMobile and
  // the theme provider's system-theme detection.
  window.matchMedia =
    window.matchMedia ||
    vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));
}
