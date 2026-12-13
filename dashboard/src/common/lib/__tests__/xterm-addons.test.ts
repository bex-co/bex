import { Terminal } from "@xterm/xterm";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { describe, expect, it, vi } from "vitest";
import { enableUnicode11, enableWebglRenderer } from "../xterm-addons";

function cursorAfter(term: Terminal, text: string): Promise<number> {
  return new Promise((resolve) =>
    term.write(text, () => resolve(term.buffer.active.cursorX)),
  );
}

describe("enableUnicode11", () => {
  it("makes a CJK character and an emoji two cells wide", async () => {
    const term = new Terminal({ allowProposedApi: true });
    enableUnicode11(term, Unicode11Addon);
    expect(term.unicode.activeVersion).toBe("11");
    expect(await cursorAfter(term, "中")).toBe(2);
    term.reset();
    expect(await cursorAfter(term, "🚀")).toBe(2);
    term.dispose();
  });

  it("is the addon that decides: Unicode 6 counts the emoji as one cell", async () => {
    const term = new Terminal({ allowProposedApi: true });
    expect(term.unicode.activeVersion).toBe("6");
    expect(await cursorAfter(term, "🚀")).toBe(1);
    term.dispose();
  });
});

describe("enableWebglRenderer", () => {
  it("drops the addon on context loss, leaving the DOM renderer", () => {
    let lost: () => void = () => {};
    const dispose = vi.fn();
    class Fake {
      onContextLoss(cb: () => void) {
        lost = cb;
      }
      dispose = dispose;
    }
    const term = { loadAddon: vi.fn() };
    enableWebglRenderer(term as never, Fake as never);
    expect(term.loadAddon).toHaveBeenCalledOnce();
    lost();
    expect(dispose).toHaveBeenCalledOnce();
  });

  it("keeps the DOM renderer when the browser has no WebGL", () => {
    class Throws {
      constructor() {
        throw new Error("no webgl");
      }
    }
    const term = { loadAddon: vi.fn() };
    expect(() =>
      enableWebglRenderer(term as never, Throws as never),
    ).not.toThrow();
    expect(term.loadAddon).not.toHaveBeenCalled();
  });
});
