import { describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { useDeploys } from "../use-deploys";
import { useRecentDeployIds } from "../use-recent-deploy-ids";

vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));

// w1/165: a deploy page's breadcrumb lists the service's recent deploys from
// the Deploys list's own first page, read only once the menu is wanted. These
// run a real Apollo cache against a fake server that records each request, so
// "no request" means none reached the wire.

function deploy(n: number) {
  return {
    __typename: "Deploy" as const,
    id: `dep-${n}`,
    status: n === 3 ? "live" : "deactivated",
    trigger: "api",
    image: "docker.io/library/busybox:1.37",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: true,
    runtimeChanged: false,
    settingsAvailable: true,
    commitId: "",
    commitMessage: "",
    commitCreatedAt: null,
    createdAt: `2026-10-10T09:0${n}:00Z`,
    updatedAt: null,
    startedAt: null,
    finishedAt: null,
    preDeployStatus: "",
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    canceledBy: null,
    canceledWithApiKey: false,
    triggerDetails: {
      __typename: "DeployTriggerDetails" as const,
      type: "api",
      userAgent: null,
      user: null,
    },
  };
}

function deploysServer({ fail = false }: { fail?: boolean } = {}) {
  const asked: Array<Record<string, unknown>> = [];
  const link = new ApolloLink(
    (op) =>
      new Observable((sub) => {
        if (op.operationName !== "Deploys") {
          sub.error(new Error(`unexpected ${op.operationName}`));
          return;
        }
        asked.push(op.variables);
        if (fail) {
          sub.error(new Error("deploys unavailable"));
          return;
        }
        sub.next({ data: { deploys: [deploy(3), deploy(2), deploy(1)] } });
        sub.complete();
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { asked, wrapper };
}

describe("useRecentDeployIds (w1/165)", () => {
  it("makes no request while skipped", async () => {
    const { asked, wrapper } = deploysServer();
    const { result } = renderHook(
      () => useRecentDeployIds("srv-1", { skip: true }),
      { wrapper },
    );

    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(asked).toEqual([]);
    expect(result.current.deployIds).toEqual([]);
    expect(result.current.loading).toBe(false);
  });

  it("reads the Deploys list's first page once wanted, newest first", async () => {
    const { asked, wrapper } = deploysServer();
    const { result } = renderHook(
      () => useRecentDeployIds("srv-1", { skip: false }),
      { wrapper },
    );

    expect(result.current.loading).toBe(true);
    await waitFor(() =>
      expect(result.current.deployIds).toEqual(["dep-3", "dep-2", "dep-1"]),
    );
    expect(result.current.loading).toBe(false);
    expect(asked).toEqual([{ serviceId: "srv-1", limit: 20 }]);
  });

  it("answers from the Deploys list's cached page with no request of its own", async () => {
    const { asked, wrapper } = deploysServer();
    const list = renderHook(() => useDeploys("srv-1", []), { wrapper });
    await waitFor(() => expect(list.result.current.deploys).toHaveLength(3));
    expect(asked).toHaveLength(1);

    const { result } = renderHook(
      () => useRecentDeployIds("srv-1", { skip: false }),
      { wrapper },
    );

    expect(result.current.loading).toBe(false);
    expect(result.current.deployIds).toEqual(["dep-3", "dep-2", "dep-1"]);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(asked).toHaveLength(1);
    list.unmount();
  });

  it("reports a failed read, and reads again on retry", async () => {
    const { asked, wrapper } = deploysServer({ fail: true });
    const { result } = renderHook(
      () => useRecentDeployIds("srv-1", { skip: false }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.error).toBeDefined());
    expect(result.current.loading).toBe(false);
    expect(result.current.deployIds).toEqual([]);

    result.current.retry();
    await waitFor(() => expect(asked).toHaveLength(2));
  });
});
