import { expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useSignIn } from "@/common/hooks/use-account-id";
import { useRootContext } from "@/common/hooks/use-root-context";

vi.unmock("@/common/hooks/use-account-id");
vi.mock("@/common/hooks/use-root-context", () => ({ useRootContext: vi.fn() }));

function whoami(session: { id: string; identity?: { id: string } } | null) {
  vi.mocked(useRootContext).mockReturnValue({ session } as ReturnType<
    typeof useRootContext
  >);
}

it("is one object per session, however often whoami is read", () => {
  whoami({ id: "sess-1", identity: { id: "usr-a" } });
  const { result, rerender } = renderHook(() => useSignIn());
  const first = result.current;
  expect(first).toEqual({ account: "usr-a", session: "sess-1" });

  whoami({ id: "sess-1", identity: { id: "usr-a" } });
  rerender();
  expect(result.current).toBe(first);

  whoami({ id: "sess-2", identity: { id: "usr-a" } });
  rerender();
  expect(result.current).toEqual({ account: "usr-a", session: "sess-2" });

  whoami(null);
  rerender();
  expect(result.current).toBeNull();
});
