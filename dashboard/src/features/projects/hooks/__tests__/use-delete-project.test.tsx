import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { toast } from "sonner";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { DELETED_RESOURCE_QUERIES } from "@/features/environments/lib/refresh-environments";
import { SandboxGroupsDocument } from "@/graphql/definitions";
import { useDeleteProject } from "../use-delete-project";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));

/** A server that refuses every DeleteProject with this message and code. */
function renderRefused(message: string, code: string) {
  const link = new ApolloLink(
    (op) =>
      new Observable((sub) => {
        if (op.operationName === "DeleteProject") {
          sub.next({ errors: [{ message, extensions: { code } }] });
        } else {
          sub.next({ data: null });
        }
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
  return renderHook(() => useDeleteProject(), { wrapper });
}

async function refusedToast(message: string, code: string) {
  const { result } = renderRefused(message, code);
  let ok: boolean | undefined;
  await act(async () => {
    ok = await result.current.remove("prj-1", "stack");
  });
  expect(ok).toBe(false);
  expect(toast.success).not.toHaveBeenCalled();
  expect(toast.error).toHaveBeenCalledTimes(1);
  return vi.mocked(toast.error).mock.calls[0]?.[0];
}

describe("useDeleteProject refusals", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("a project holding the default sandbox group answers with Render's sentence, keyed on its code (w22/030)", async () => {
    expect(
      await refusedToast(
        "the default group lives here",
        "default_sandbox_group_not_deletable",
      ),
    ).toBe(
      "This project contains the default sandbox group. Make another group the default first.",
    );
  });

  it("any other refusal still shows the server's reason", async () => {
    expect(await refusedToast("not allowed here", "FORBIDDEN")).toBe(
      "Not allowed here",
    );
  });

  it("refreshes sandbox groups after environment and project deletes (w22/044)", () => {
    expect(DELETED_RESOURCE_QUERIES).toContain(SandboxGroupsDocument);
  });
});
