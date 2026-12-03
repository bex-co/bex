import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { print } from "graphql";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { memoryStorage } from "@/test/mocks/storage";
import { FAKE } from "@/features/services/lib/__tests__/oidc-fakes";

// setup.ts stubs this hook for every other test; this one runs it against a
// client whose link records every operation it is handed.
vi.unmock("@/features/services/hooks/use-oidc-recommendation");
const { useOidcRecommendedProviders } =
  await import("../use-oidc-recommendation");

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save: vi.fn(), saving: false }),
}));

const { ServiceEnvironmentEditor } =
  await import("@/features/services/components/service-environment-editor");

type Sent = { operationName: string; query: string; variables: unknown };

/** A client that answers `managedOidcRecommendedProviders` and records every operation. */
function recordingClient(answer: () => Promise<unknown> | unknown) {
  const sent: Sent[] = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        sent.push({
          operationName: operation.operationName ?? "",
          query: print(operation.query),
          variables: operation.variables,
        });
        Promise.resolve()
          .then(answer)
          .then(
            (result) => {
              observer.next(result as never);
              observer.complete();
            },
            (error) => observer.error(error),
          );
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { sent, wrapper, client };
}

const providers = (list: string[]) => () => ({
  data: { managedOidcRecommendedProviders: list },
});

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("useOidcRecommendedProviders", () => {
  it("reads the list with no variable, keeping only Render's provider ids", async () => {
    const { sent, wrapper } = recordingClient(
      providers(["aws", "azure", "openai"]),
    );
    const { result } = renderHook(() => useOidcRecommendedProviders(false), {
      wrapper,
    });
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.providers).toEqual(["aws", "openai"]);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.operationName).toBe("ManagedOidcRecommendedProviders");
    expect(sent[0]?.variables).toEqual({});
  });

  it("reads nothing when skipped, and recommends nothing", () => {
    const { sent, wrapper } = recordingClient(providers(["aws"]));
    const { result } = renderHook(() => useOidcRecommendedProviders(true), {
      wrapper,
    });
    expect(result.current).toEqual({ providers: [], loading: false });
    expect(sent).toHaveLength(0);
  });

  it("a failed read recommends nothing and holds no card", async () => {
    const { wrapper } = recordingClient(() => {
      throw new Error("unavailable");
    });
    const { result } = renderHook(() => useOidcRecommendedProviders(false), {
      wrapper,
    });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.providers).toEqual([]);
  });
});

// The check runs on values in the browser alone (w1/m701): typing a
// credential-shaped value into the editor sends no request of any kind, and
// the one read the recommendation makes carries nothing from the cards.
describe("the Environment editor's recommendation on the wire", () => {
  it("sends one argument-free providers read, and nothing when a key is typed", async () => {
    const { sent, client } = recordingClient(providers(["openai"]));
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const root = createRootRoute();
    const route = createRoute({
      getParentRoute: () => root,
      path: "/",
      component: () => (
        <ServiceEnvironmentEditor
          serviceId="srv-web"
          service={{
            type: "web_service",
            repo: "https://github.com/acme/web",
            imagePath: null,
            buildSourceId: null,
            autoDeploy: true,
            suspended: false,
          }}
        />
      ),
    });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({ initialEntries: ["/"] }),
      context: { client: {} as never, session: null },
    });
    render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    );
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: "Add variable" }),
    );
    await user.type(screen.getByRole("textbox", { name: "Key" }), "TOKEN");
    await user.click(screen.getByRole("textbox", { name: "Value for TOKEN" }));
    await user.paste(FAKE.openai);
    expect(
      await screen.findByText(/long-lived OpenAI API keys\./),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Dismiss" }));

    expect(sent.map((op) => [op.operationName, op.variables])).toEqual([
      ["ManagedOidcRecommendedProviders", {}],
    ]);
    const wire = JSON.stringify(sent);
    expect(wire).not.toContain(FAKE.openai.slice(0, 12));
    expect(wire).not.toContain("TOKEN");
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
