// @vitest-environment node
import { execFileSync } from "node:child_process";
import { EventEmitter } from "node:events";
import type { ViteDevServer } from "vite";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { graphqlCodegen } from "../graphql-codegen";

vi.mock("node:child_process", () => ({ execFileSync: vi.fn() }));
const run = vi.mocked(execFileSync);

/** The plugin on a server whose watcher the test drives. */
function watching() {
  const watcher = new EventEmitter();
  const error = vi.fn();
  const { configureServer } = graphqlCodegen();
  (configureServer as (server: ViteDevServer) => void)({
    watcher,
    config: { logger: { error } },
  } as unknown as ViteDevServer);
  return {
    error,
    save: (file: string) => watcher.emit("all", "change", file),
  };
}

describe("graphqlCodegen while a server watches", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    vi.useRealTimers();
    run.mockReset();
  });

  it("generates once for a burst of saved documents, and not for other files", () => {
    const { save } = watching();
    save("/src/features/services/hooks/use-services.ts");
    vi.runAllTimers();
    expect(run).not.toHaveBeenCalled();

    save("/src/features/services/api/services.graphql");
    save("/src/features/deploys/api/deploys.graphql");
    vi.runAllTimers();
    expect(run).toHaveBeenCalledTimes(1);

    save("/src/features/services/api/services.graphql");
    vi.runAllTimers();
    expect(run).toHaveBeenCalledTimes(2);
  });

  it("reports a refused document and keeps watching", () => {
    const { error, save } = watching();
    run.mockImplementationOnce(() => {
      throw new Error("Command failed");
    });
    save("/src/features/services/api/services.graphql");
    vi.runAllTimers();
    expect(error).toHaveBeenCalledTimes(1);

    save("/src/features/services/api/services.graphql");
    vi.runAllTimers();
    expect(run).toHaveBeenCalledTimes(2);
    expect(error).toHaveBeenCalledTimes(1);
  });
});
