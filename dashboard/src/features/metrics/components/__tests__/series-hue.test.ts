import { describe, expect, it } from "vitest";
import { blockAfter, css } from "@/test/theme-tokens";
import {
  LEAD_HUE,
  READ_HUE,
  WRITE_HUE,
  paletteHue,
  percentileHue,
  seriesHue,
  statusCodeHue,
} from "../chart-layout";

// w2/089: a metrics series takes its hue from its key, as Render's charts do,
// so one resource keeps its hue on every chart. w2/096: where Render's pages
// pass a chart fixed hues (a percentile, a status class, a database's read and
// write), bex passes the same.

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
// Each theme's status-class shades (`$t` and `en` in the same chunk).
const RENDER_LIGHT_SHADES = {
  GRAY: ["#e2e2e2", "#c7c7c7", "#b3b3b3", "#8f8f8f", "#6b6b6b", "#4d4d4d"],
  YELLOW: ["#f8eb77", "#ecd60e", "#e0bf00", "#c29800"],
  RED: ["#fbd7d9", "#f4b3b7", "#f0989e", "#e96770", "#e23642", "#af1d27"],
  GREEN: ["#acffd1", "#5cffb8", "#1fff9e", "#00db7c", "#009e7a", "#006d4c"],
  BLUE: ["#8ad6ff", "#70c5ff", "#33acff", "#0088e5", "#005e9e"],
};
const RENDER_DARK_SHADES = {
  GRAY: ["#737373", "#8f8f8f", "#a3a3a3", "#d4d4d4", "#e5e5e5", "#f5f5f5"],
  YELLOW: ["#fef9c3", "#fde047", "#facc15", "#eab308"],
  RED: ["#fecdd3", "#fda4af", "#fb7185", "#f43f5e", "#e11d48", "#be123c"],
  GREEN: ["#bbf7d0", "#86efac", "#4ade80", "#22c55e", "#16a34a", "#15803d"],
  BLUE: ["#bae6fd", "#7dd3fc", "#38bdf8", "#0ea5e9", "#0284c7"],
};
function cn(key: string, colors: string[]): string {
  let n = 0;
  for (let t = 0; t < key.length; t++) {
    n += Math.imul(key.charCodeAt(t), 31) ** +(key.length - t + 1);
    n |= 0;
  }
  return colors[Math.abs(n) % (colors.length - 1)];
}

/** `--series-…` → its value in a theme's block of style.css. */
function hues(block: string): Map<string, string> {
  return new Map(
    [...block.matchAll(/--(series-[\w-]+):\s*(#[0-9a-f]{6});/g)].map((m) => [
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
    const keyed = (m: Map<string, string>) =>
      [...m.keys()].filter((k) => /^var\(--series-\d+\)$/.test(k));
    expect(keyed(LIGHT)).toHaveLength(21);
    expect([...DARK.keys()]).toEqual([...LIGHT.keys()]);
  });

  it("spreads a project's resources over the palette", () => {
    const picked = new Set(
      Array.from({ length: 400 }, (_, i) => seriesHue(`srv-${i}abc`)),
    );
    expect(picked.size).toBe(21);
  });
});

// w4/m886: a project log view's resource dot is Render's hash of the
// resource's id over its whole palette (`Logs-*.js` passes `cn` the theme's
// `BASE`), for each of the 100 resources a view reads. Render's hash reads
// only an id's last few characters, where bex's ids carry their counter.
describe("paletteHue", () => {
  const ids = Array.from({ length: 100 }, (_, i) => {
    const prefix = i === 7 ? "dpg-" : i === 9 ? "red-" : "srv-";
    return `${prefix}d4c3d4e5f6g7${(i * 7919).toString(36).padStart(6, "0")}`;
  });

  it("gives each of 100 resources Render's hue in both themes", () => {
    for (const id of ids) {
      const hue = paletteHue(id);
      expect(LIGHT.get(hue), id).toBe(cn(id, RENDER_LIGHT).toLowerCase());
      expect(DARK.get(hue), id).toBe(cn(id, RENDER_DARK).toLowerCase());
    }
  });

  it("spreads them over Render's hues, never its last", () => {
    const picked = new Set(ids.map((id) => LIGHT.get(paletteHue(id))));
    expect(picked.size).toBeGreaterThan(15);
    expect(picked).not.toContain(RENDER_LIGHT[25].toLowerCase());
  });
});

describe("Render's fixed hues", () => {
  const both = (hue: string | undefined) => [
    LIGHT.get(hue ?? ""),
    DARK.get(hue ?? ""),
  ];

  it("gives p99, p90, p75 and p50 the palette's first four hues", () => {
    for (const [quantile, i] of [
      [0.99, 0],
      [0.9, 1],
      [0.75, 2],
      [0.5, 3],
    ]) {
      expect(both(percentileHue(quantile))).toEqual([
        RENDER_LIGHT[i].toLowerCase(),
        RENDER_DARK[i].toLowerCase(),
      ]);
    }
    expect(percentileHue(0.95)).toBeUndefined();
  });

  it.each([
    ["100", "GRAY"],
    ["101", "GRAY"],
    ["200", "GREEN"],
    ["201", "GREEN"],
    ["204", "GREEN"],
    ["301", "BLUE"],
    ["304", "BLUE"],
    ["400", "YELLOW"],
    ["404", "YELLOW"],
    ["429", "YELLOW"],
    ["500", "RED"],
    ["502", "RED"],
    ["503", "RED"],
  ] as const)(
    "colors status %s by its class, %s, in the shade Render's hash picks",
    (code, shades) => {
      expect(both(statusCodeHue(code))).toEqual([
        cn(code, RENDER_LIGHT_SHADES[shades]),
        cn(code, RENDER_DARK_SHADES[shades]),
      ]);
    },
  );

  it("has no status hue without a code of a class", () => {
    expect(statusCodeHue(undefined)).toBeUndefined();
    expect(statusCodeHue("")).toBeUndefined();
    expect(statusCodeHue("GET")).toBeUndefined();
  });

  it("gives a database's read BLUE[3], its write YELLOW[3], and its single series BASE[0]", () => {
    expect(both(READ_HUE)).toEqual([
      RENDER_LIGHT_SHADES.BLUE[3],
      RENDER_DARK_SHADES.BLUE[3],
    ]);
    expect(both(WRITE_HUE)).toEqual([
      RENDER_LIGHT_SHADES.YELLOW[3],
      RENDER_DARK_SHADES.YELLOW[3],
    ]);
    expect(both(LEAD_HUE)).toEqual([
      RENDER_LIGHT[0].toLowerCase(),
      RENDER_DARK[0].toLowerCase(),
    ]);
  });
});
