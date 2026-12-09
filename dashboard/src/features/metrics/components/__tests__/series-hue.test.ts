import { describe, expect, it } from "vitest";
import { blockAfter, css } from "@/test/theme-tokens";
import { seriesHue } from "../chart-layout";

// w2/089: a metrics series takes its hue from its key, as Render's charts do,
// so one resource keeps its hue on every chart.

// Render's palettes and hash (names aside), from its chart chunk (`$t.BASE`,
// `en.BASE` and `cn` in `src-vtWWHPG5.js`, read 2026-12-09). A chart of five
// series or fewer hashes over the palette from its fifth hue on.
const RENDER_LIGHT =
  "#4F46E5.#F59E0B.#10B981.#8B5CF6.#FB923C.#06B6D4.#EC4899.#84CC16.#6366F1.#C1A905.#0EA5E9.#C084FC.#2DD4BF.#F97316.#8B5CF6.#15803D.#D946EF.#0891B2.#EAB308.#0D9488.#E879F9.#2563EB.#86198F.#65A30D.#7C3AED.#EA580C".split(
    ".",
  );
const RENDER_DARK =
  "#818CF8.#FCD34D.#34D399.#A78BFA.#FDBA74.#22D3EE.#F472B6.#A3E635.#93C5FD.#FDE047.#38BDF8.#D8B4FE.#5EEAD4.#FD9F44.#C4B5FD.#4ADE80.#F0ABFC.#67E8F9.#FACC15.#2DD4BF.#F9A8D4.#60A5FA.#E879F9.#86EFAC.#A78BFA.#FB923C".split(
    ".",
  );
function cn(key: string, colors: string[]): string {
  let n = 0;
  for (let t = 0; t < key.length; t++) {
    n += Math.imul(key.charCodeAt(t), 31) ** +(key.length - t + 1);
    n |= 0;
  }
  return colors[Math.abs(n) % (colors.length - 1)];
}

/** `--series-N` → its value in a theme's block of style.css. */
function hues(block: string): Map<string, string> {
  return new Map(
    [...block.matchAll(/--(series-\d+):\s*(#[0-9a-f]{6});/g)].map((m) => [
      `var(--${m[1]})`,
      m[2],
    ]),
  );
}
const LIGHT = hues(blockAfter(css, /\n:root,\n\.light \{/));
const DARK = hues(blockAfter(css, /\n\.dark \{/));

const KEYS = [
  "srv-d4a1b2c3d4e5f6g7h8i9",
  "srv-d4a1b2c3d4e5f6g7h8i9-k2m4p",
  "dpg-d0zz9y8x7w6v5u4t3s2r",
  "red-cq0abcdefghijklmnopq",
  "200",
  "503",
  "series-3",
  "a",
  "",
];

describe("seriesHue", () => {
  it.each(KEYS)("picks Render's hue for %j in both themes", (key) => {
    const hue = seriesHue(key);
    expect(LIGHT.get(hue)).toBe(cn(key, RENDER_LIGHT.slice(4)).toLowerCase());
    expect(DARK.get(hue)).toBe(cn(key, RENDER_DARK.slice(4)).toLowerCase());
  });

  it("defines every hue it can pick in both themes", () => {
    expect(LIGHT.size).toBe(21);
    expect([...DARK.keys()]).toEqual([...LIGHT.keys()]);
  });

  it("spreads a project's resources over the palette", () => {
    const picked = new Set(
      Array.from({ length: 400 }, (_, i) => seriesHue(`srv-${i}abc`)),
    );
    expect(picked.size).toBe(21);
  });
});
