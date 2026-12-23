import { act, renderHook } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { toast } from "sonner";
import { useServer } from "@/features/services/hooks/use-server";
import { useTriggerDeploy } from "@/features/services/hooks/use-trigger-deploy";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

/**
 * A committed write whose follow-up read fails is still a committed write
 * (w39/m1): the deploy opens, and only the page's own read reports the outage.
 */
describe("refetchAfterWrite", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  async function deploy(serverAfter: Answers | "fail") {
    const answers: Record<string, Answers | "fail"> = {
      Server: { server: { __typename: "Service", id: "srv-1", name: "web" } },
      TriggerDeploy: {
        triggerDeploy: { __typename: "Deploy", id: "dep-1", status: "queued" },
      },
    };
    const { client, names } = fakeBexApi(answers);
    const { result } = renderHook(
      () => ({
        page: useServer("srv-1", { poll: false }),
        deploys: useTriggerDeploy(),
      }),
      {
        wrapper: ({ children }: { children: ReactNode }) => (
          <ApolloProvider client={client}>{children}</ApolloProvider>
        ),
      },
    );
    await settle();
    answers.Server = serverAfter;
    let id: string | null = null;
    await act(async () => {
      id = await result.current.deploys.trigger("srv-1");
    });
    return { id, result, reads: names().filter((name) => name === "Server") };
  }

  it("waits for the named query's fresh answer", async () => {
    const { id, result, reads } = await deploy({
      server: { __typename: "Service", id: "srv-1", name: "renamed" },
    });
    expect(id).toBe("dep-1");
    expect(reads).toHaveLength(2);
    expect(result.current.page.service?.name).toBe("renamed");
  });

  it("does not fail the write when that read fails", async () => {
    const { id, result } = await deploy("fail");
    expect(id).toBe("dep-1");
    expect(toast.error).not.toHaveBeenCalled();
    expect(result.current.page.stale).toBe(true);
    expect(result.current.page.service?.name).toBe("web");
  });
});
