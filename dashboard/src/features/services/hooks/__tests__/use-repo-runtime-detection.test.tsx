import type { ReactNode } from "react";
import { act, renderHook } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { holdRepoRuntimes } from "@/test/repo-runtimes";

let currentWorkspaceId: string | null = "tea-1";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId }),
}));

import { useRepoRuntimeDetection } from "@/features/services/hooks/use-repo-runtime-detection";

type Question = Parameters<typeof useRepoRuntimeDetection>[0];

const NONE: Question = { repo: "", branch: "", rootDir: "", picked: false };
const MONO = "https://github.com/acme/mono";

function renderDetection(initialProps: Question) {
  const client = new ApolloClient({
    link: ApolloLink.empty(),
    cache: new InMemoryCache(),
  });
  const asked = holdRepoRuntimes(client);
  const { result, rerender } = renderHook(useRepoRuntimeDetection, {
    initialProps,
    wrapper: ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    ),
  });
  return {
    asked,
    runtime: () => result.current.runtime,
    answer: () => result.current.answer,
    to: rerender,
  };
}

const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

describe("useRepoRuntimeDetection", () => {
  beforeEach(() => {
    currentWorkspaceId = "tea-1";
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("asks at once for a picked repository, with its folder and an empty branch as none", async () => {
    const form = renderDetection(NONE);
    form.to({ ...NONE, repo: "https://github.com/acme/typed" });
    await wait(1000);
    form.asked.length = 0;
    form.to({ repo: MONO, branch: "", rootDir: "", picked: true });
    await wait(0);
    expect(form.asked).toMatchObject([
      { repo: MONO, branch: null, rootDir: null },
    ]);
    expect(form.runtime()).toBeNull();
    form.asked[0].answer("go");
    await wait(0);
    expect(form.runtime()).toBe("go");
  });

  it("asks once for what is typed, when it has settled", async () => {
    const form = renderDetection(NONE);
    const typed = { ...NONE, repo: MONO, branch: "main" };
    for (const rootDir of ["s", "sr", "src"]) {
      form.to({ ...typed, rootDir });
      await wait(300);
    }
    expect(form.asked).toHaveLength(0);
    await wait(200);
    expect(form.asked).toMatchObject([
      { repo: MONO, branch: "main", rootDir: "src" },
    ]);
  });

  it("gives an answer to its own question alone", async () => {
    const form = renderDetection(NONE);
    const mono = { ...NONE, repo: MONO, picked: true };
    const other = { ...mono, repo: "https://github.com/acme/other" };
    form.to(mono);
    await wait(0);
    form.to(other);
    form.asked[0].answer("python");
    await wait(0);
    expect(form.runtime()).toBeNull();
    form.asked[1].answer("go");
    await wait(0);
    expect(form.runtime()).toBe("go");

    // Half typed, the next one shows neither.
    form.to({ ...other, picked: false, rootDir: "s" });
    expect(form.runtime()).toBeNull();
  });

  it("is null for a runtime it does not know, none, and a failed read", async () => {
    const form = renderDetection(NONE);
    const answers = [
      () => form.asked.at(-1)?.answer("cobol" as never),
      () => form.asked.at(-1)?.answer(null),
      () => form.asked.at(-1)?.fail(),
    ];
    for (const [i, answer] of answers.entries()) {
      form.to({ ...NONE, repo: `${MONO}-${i}`, picked: true });
      await wait(0);
      expect(form.asked).toHaveLength(i + 1);
      answer();
      await wait(0);
      expect(form.runtime()).toBeNull();
    }
  });

  // A submit needs the answer the form is still waiting for (w3-routine/351).
  it("hands out the answer under way: of what is being typed at once, and of a question already sent without another", async () => {
    const form = renderDetection(NONE);
    expect(form.answer()).toBeNull();
    form.to({ ...NONE, repo: MONO, rootDir: "api" });
    const typed = form.answer()!();
    expect(form.asked).toMatchObject([{ repo: MONO, rootDir: "api" }]);
    form.asked[0].answer("go");
    expect(await typed).toBe("go");

    form.to({ ...NONE, repo: MONO, picked: true });
    await wait(0);
    expect(form.asked).toHaveLength(2);
    const sent = form.answer()!();
    expect(form.asked).toHaveLength(2);
    form.asked[1].answer("python");
    expect(await sent).toBe("python");
    await wait(0);
    expect(form.runtime()).toBe("python");
    expect(form.answer()).toBeNull();
  });

  it("answers null for a read that fails", async () => {
    const form = renderDetection(NONE);
    form.to({ ...NONE, repo: MONO, rootDir: "api" });
    const typed = form.answer()!();
    form.asked[0].fail();
    expect(await typed).toBeNull();
  });

  // A render of the form some 400 ms after a pick could come between a press
  // there and the control that takes its focus.
  it("leaves no timer behind for a picked repository", async () => {
    const form = renderDetection(NONE);
    await wait(1000);
    form.to({ ...NONE, repo: MONO, picked: true });
    await wait(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("asks nothing without a repository or a workspace", async () => {
    const form = renderDetection({ ...NONE, picked: true });
    await wait(1000);
    currentWorkspaceId = null;
    form.to({ ...NONE, repo: MONO, picked: true });
    await wait(1000);
    expect(form.asked).toHaveLength(0);
  });
});
