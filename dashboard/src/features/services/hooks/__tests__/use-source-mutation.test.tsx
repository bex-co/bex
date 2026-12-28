import type { ReactNode } from "react";
import { act, renderHook } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { describe, expect, it, vi } from "vitest";
import { useLinkBuildSource } from "@/features/services/hooks/use-link-build-source";
import { useSetImage } from "@/features/services/hooks/use-set-image";
import { useSetRepo } from "@/features/services/hooks/use-set-repo";
import { fakeBexApi } from "@/test/fake-bex-api";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

/** Each Update Source save, by its mutation's root field. */
function useSaves() {
  const { setRepo } = useSetRepo();
  const { setImage } = useSetImage();
  const { linkBuildSource } = useLinkBuildSource();
  return {
    setRepo: () => setRepo("srv-1", { repo: "https://github.com/acme/web" }),
    setImage: () => setImage("srv-1", "nginx:1.27"),
    linkBuildSource: () => linkBuildSource("srv-1", "bds-1"),
  };
}
const FIELDS = ["setRepo", "setImage", "linkBuildSource"] as const;

async function save(field: (typeof FIELDS)[number], waits: boolean) {
  const { client } = fakeBexApi({
    [field[0].toUpperCase() + field.slice(1)]: {
      [field]: {
        __typename: "Service",
        id: "srv-1",
        latestDeployId: "dep-9",
        latestDeployWaits: waits,
      },
    },
  });
  const { result } = renderHook(useSaves, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    ),
  });
  return act(() => result.current[field]());
}

describe("the deploy a source save answers to open (w7/121)", () => {
  it.each(FIELDS)("%s names the deploy it started", async (field) => {
    expect(await save(field, false)).toEqual({ ok: true, deployId: "dep-9" });
  });

  it.each(FIELDS)(
    "%s names none when its deploy waits for the one in progress",
    async (field) => {
      expect(await save(field, true)).toEqual({ ok: true, deployId: null });
    },
  );
});
