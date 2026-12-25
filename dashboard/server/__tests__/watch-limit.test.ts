// @vitest-environment node
import { describe, expect, it, vi } from "vitest";

import { watchLimit } from "../watch-limit";

type Watch = NonNullable<Parameters<typeof watchLimit>[0]>;

function start(watch: Watch, mode = "development") {
  const { config } = watchLimit(watch);
  if (typeof config !== "function") throw new Error("no config hook");
  return config.call({} as never, {}, { command: "serve", mode });
}

function refusing(code: string) {
  return vi.fn(() => {
    throw Object.assign(new Error(`${code}: watch`), { code });
  }) as unknown as Watch;
}

describe.runIf(process.platform === "linux")("watchLimit", () => {
  it.each([
    ["EMFILE", "fs.inotify.max_user_instances"],
    ["ENOSPC", "fs.inotify.max_user_watches"],
  ])("names the used-up limit behind %s and how to raise it", (code, limit) => {
    const attempt = () => start(refusing(code));
    expect(attempt).toThrow(`used up ${limit},`);
    expect(attempt).toThrow("sudo sysctl -w");
  });

  it("leaves another failure as it is", () => {
    expect(() => start(refusing("EACCES"))).toThrow("EACCES: watch");
  });

  it("closes the watch it opened, and takes none under vitest", () => {
    const close = vi.fn();
    const watch = vi.fn(() => ({ close })) as unknown as Watch;
    start(watch);
    expect(close).toHaveBeenCalledOnce();
    start(watch, "test");
    expect(watch).toHaveBeenCalledOnce();
  });
});
