import { readRepoVectors } from "@/test/repo-vectors";
import { contrast, type Rgb } from "@/test/theme-tokens";
import { describe, it, expect } from "vitest";
import {
  MAX_STYLED_SPANS,
  needsAnsiParse,
  parseAnsi,
  stripAnsi,
  type AnsiSpan,
} from "../ansi";

const ESC = "\u001b";
const BEL = "\u0007";

const text = (spans: AnsiSpan[]) => spans.map((s) => s.text).join("");
const classOf = (spans: AnsiSpan[], needle: string) =>
  spans.find((s) => s.text.includes(needle))?.className ?? "";

describe("needsAnsiParse", () => {
  it("is false for a plain line, so the viewer keeps its fast path", () => {
    expect(needsAnsiParse("hello world")).toBe(false);
    expect(needsAnsiParse("")).toBe(false);
    // A literal bracket sequence with no ESC is real text, not a stray escape.
    expect(needsAnsiParse("array[2m] is fine")).toBe(false);
  });

  it("is true for an escape or a carriage return", () => {
    expect(needsAnsiParse(`${ESC}[33myellow`)).toBe(true);
    expect(needsAnsiParse("50%\r100%")).toBe(true);
  });
});

describe("parseAnsi SGR", () => {
  // The exact residue from the reported Tailwind/BuildKit build log: before
  // this, the viewer drew `[2m│   }[22m` because the browser paints ESC as
  // zero-width and only the parameter tail survived.
  it("leaves no parameter tail for the reported dim-rule line", () => {
    const spans = parseAnsi(`#11 94.34 ${ESC}[2m│   }${ESC}[22m`);
    expect(text(spans)).toBe("#11 94.34 │   }");
    expect(text(spans)).not.toContain("[2m");
    expect(text(spans)).not.toContain("[22m");
    expect(classOf(spans, "│")).toContain("opacity-70");
    // `22m` closed the dim run, so the prefix is unstyled.
    expect(classOf(spans, "#11")).toBe("");
  });

  it("nests dim inside a yellow run and closes both", () => {
    const spans = parseAnsi(
      `${ESC}[33m${ESC}[2m^--${ESC}[22m Unexpected token${ESC}[39m done`,
    );
    expect(text(spans)).toBe("^-- Unexpected token done");
    expect(classOf(spans, "^--")).toContain("opacity-70");
    expect(classOf(spans, "^--")).toContain("text-amber-700");
    // Dim ended but yellow did not.
    expect(classOf(spans, "Unexpected")).toContain("text-amber-700");
    expect(classOf(spans, "Unexpected")).not.toContain("opacity-70");
    // `39m` restored the default foreground.
    expect(classOf(spans, "done")).toBe("");
  });

  it("maps the basic and bright foreground palettes to theme-aware classes", () => {
    expect(classOf(parseAnsi(`${ESC}[31mred`), "red")).toBe(
      "text-red-700 dark:text-red-400",
    );
    expect(classOf(parseAnsi(`${ESC}[92mbright`), "bright")).toBe(
      "text-green-600 dark:text-green-300",
    );
  });

  it("treats 0m and a bare ESC[m as a full reset", () => {
    for (const reset of ["0m", "m"]) {
      const spans = parseAnsi(`${ESC}[1;4;31mloud${ESC}[${reset}quiet`);
      expect(text(spans)).toBe("loudquiet");
      expect(classOf(spans, "loud")).toContain("font-semibold");
      expect(classOf(spans, "loud")).toContain("underline");
      expect(classOf(spans, "quiet")).toBe("");
    }
  });

  it("renders the 256-color cube and truecolor inline", () => {
    // 196 is the cube's pure red.
    const cube = parseAnsi(`${ESC}[38;5;196mERR`);
    expect(cube[0].style?.color).toBe("rgb(255, 0, 0)");
    const grayscale = parseAnsi(`${ESC}[38;5;240mgray`);
    expect(grayscale[0].style?.color).toBe("rgb(88, 88, 88)");
    const truecolor = parseAnsi(`${ESC}[38;2;255;128;0morange`);
    expect(truecolor[0].style?.color).toBe("rgb(255, 128, 0)");
    // 0–15 stay on the theme-aware classes even via the extended form.
    const low = parseAnsi(`${ESC}[38;5;1mred`);
    expect(low[0].style?.color).toBeUndefined();
    expect(low[0].className).toContain("text-red-700");
  });

  it("renders backgrounds and does not honor inverse", () => {
    expect(parseAnsi(`${ESC}[41mblock`)[0].style?.backgroundColor).toBe(
      "rgb(205, 0, 0)",
    );
    expect(
      parseAnsi(`${ESC}[48;2;0;0;255mblue`)[0].style?.backgroundColor,
    ).toBe("rgb(0, 0, 255)");
    // Code 7 would need the panel's background to resolve; ignoring it degrades
    // to readable text rather than text on itself.
    const inverse = parseAnsi(`${ESC}[7mplain`);
    expect(inverse[0].className).toBe("");
    expect(inverse[0].style).toBeUndefined();
  });

  it("carries underline and strikethrough together inline", () => {
    const spans = parseAnsi(`${ESC}[4;9mboth`);
    expect(spans[0].style?.textDecorationLine).toBe("underline line-through");
  });

  it.each([
    ["1;2", "21", ["font-semibold", "opacity-70"]],
    ["1;2", "22", ["font-semibold", "opacity-70"]],
    ["3", "23", ["italic"]],
    ["4", "24", ["underline"]],
    ["9", "29", ["line-through"]],
  ])(
    "resets attributes %s with %s without clearing colors",
    (on, off, classes) => {
      const spans = parseAnsi(`${ESC}[31;44;${on}mbefore${ESC}[${off}mafter`);
      for (const name of classes) {
        expect(classOf(spans, "before")).toContain(name);
        expect(classOf(spans, "after")).not.toContain(name);
      }
      expect(spans[1].style).toEqual({
        color: "rgb(205, 0, 0)",
        backgroundColor: "rgb(0, 0, 238)",
      });
    },
  );

  it("resets foreground and background independently of other attributes", () => {
    const spans = parseAnsi(
      `${ESC}[1;93;104mboth${ESC}[39mbackground${ESC}[49mplain`,
    );
    expect(spans[0].style).toEqual({
      color: "rgb(255, 255, 0)",
      backgroundColor: "rgb(92, 92, 255)",
    });
    expect(spans[1].className).toBe("font-semibold");
    expect(spans[1].style).toEqual({
      color: "rgb(255, 255, 255)",
      backgroundColor: "rgb(92, 92, 255)",
    });
    expect(spans[2]).toEqual({ text: "plain", className: "font-semibold" });
  });

  it("preserves extended-color parameter consumption and later attributes", () => {
    const spans = parseAnsi(
      `${ESC}[31;38;5;999;3mforeground${ESC}[48;5;196;4mbackground`,
    );
    // An invalid palette value keeps the current color and consumes that
    // value; later attribute codes still apply to both extended-color forms.
    expect(spans[0].className).toBe("italic text-red-700 dark:text-red-400");
    expect(spans[1].className).toContain("underline");
    expect(spans[1].style?.backgroundColor).toBe("rgb(255, 0, 0)");
    expect(parseAnsi(`${ESC}[38;9;1mtext`)[0].className).toBe(
      "font-semibold line-through",
    );
  });

  it("coalesces a run into one span per style change", () => {
    const spans = parseAnsi(`plain ${ESC}[31mred text${ESC}[39m plain`);
    expect(spans.map((s) => s.text)).toEqual(["plain ", "red text", " plain"]);
  });
});

describe("parseAnsi text on a background", () => {
  const rgb = (value = "") =>
    (value.match(/\d+/g) ?? []).map((v) => Number(v) / 255) as Rgb;
  /** Both colors are inline, with no class for the theme to change, so the
   * ratio is the same in light and in dark. */
  const contrastOf = (codes: string) => {
    const [{ className, style }] = parseAnsi(`${ESC}[${codes}mtext`);
    expect(className).toBe("");
    return contrast(rgb(style?.color), rgb(style?.backgroundColor));
  };

  it.each([
    ["37;41", 4.6],
    ["97;41", 5.8],
    ["30;43", 12.3],
    ["30;42", 9.7],
    ["37;40", 16.7],
    ["37;44", 7.5],
  ])("draws %s with a terminal's contrast", (codes, terminal) => {
    expect(contrastOf(codes)).toBeCloseTo(terminal, 1);
  });

  it("draws text without a color in black or white, whichever reads", () => {
    const basic = Array.from({ length: 8 }, (_, i) => [40 + i, 100 + i]).flat();
    for (const codes of [...basic, "48;5;220", "48;5;243", "48;2;0;0;128"]) {
      expect(contrastOf(`${codes}`), `${codes}`).toBeGreaterThanOrEqual(4.5);
    }
    const colorOf = (codes: string) =>
      parseAnsi(`${ESC}[${codes}mtext`)[0].style?.color;
    expect(colorOf("44")).toBe("rgb(255, 255, 255)");
    expect(colorOf("47")).toBe("rgb(0, 0, 0)");
  });

  it("keeps a 256-color or true color text as the tool chose it", () => {
    for (const [codes, color] of [
      ["38;5;240;41", "rgb(88, 88, 88)"],
      ["48;5;21;38;2;1;2;3", "rgb(1, 2, 3)"],
    ]) {
      expect(parseAnsi(`${ESC}[${codes}mtext`)[0].style?.color).toBe(color);
    }
  });

  it("goes back to the theme's color where the background ends", () => {
    expect(parseAnsi(`${ESC}[37;41m FAIL ${ESC}[49m in 2 s`)[1]).toEqual({
      text: " in 2 s",
      className: "text-neutral-700 dark:text-neutral-300",
      style: undefined,
    });
  });
});

describe("parseAnsi non-SGR escapes", () => {
  it("swallows cursor moves, erase-display and private modes", () => {
    expect(text(parseAnsi(`${ESC}[1Aup${ESC}[2Jclear${ESC}[?25lhide`))).toBe(
      "upclearhide",
    );
  });

  it("keeps an OSC 8 hyperlink's label and drops its envelope", () => {
    const link = `${ESC}]8;;https://example.com${BEL}click me${ESC}]8;;${BEL}`;
    expect(text(parseAnsi(link))).toBe("click me");
    // The ST-terminated form too.
    const st = `${ESC}]0;window title${ESC}\\after`;
    expect(text(parseAnsi(st))).toBe("after");
  });

  it("swallows charset selection and other short escapes", () => {
    expect(text(parseAnsi(`${ESC}(Bplain${ESC}=more`))).toBe("plainmore");
  });

  it("never leaks bytes from a truncated or malformed sequence", () => {
    for (const input of [
      `done${ESC}`, // lone trailing ESC
      `done${ESC}[`, // truncated CSI
      `done${ESC}[38;5`, // truncated extended color
      `${ESC}[38;9;1mtext`, // unknown extended mode
      `${ESC}]8;;http://x`, // unterminated OSC
    ]) {
      const out = text(parseAnsi(input));
      expect(out).not.toContain(ESC);
      expect(out).not.toContain("[38");
    }
    expect(text(parseAnsi(`${ESC}[38;9;1mtext`))).toBe("text");
  });
});

describe("parseAnsi carriage returns", () => {
  it("overwrites in place instead of smearing progress lines down the viewer", () => {
    expect(text(parseAnsi("Progress:  10%\rProgress: 100%"))).toBe(
      "Progress: 100%",
    );
  });

  it("leaves the tail of a longer previous write visible, as a terminal does", () => {
    expect(text(parseAnsi("abcdef\rXY"))).toBe("XYcdef");
  });

  it("erase-in-line clears the overwritten tail", () => {
    expect(text(parseAnsi(`abcdef\rXY${ESC}[K`))).toBe("XY");
    expect(text(parseAnsi(`abcdef${ESC}[2Kfresh`))).toBe("fresh");
  });

  it("returns to the start of the current line, not of the message", () => {
    expect(text(parseAnsi("first\nsecond\rTHIRD!"))).toBe("first\nTHIRD!");
  });

  it("keeps styling aligned with the surviving characters", () => {
    const spans = parseAnsi(`${ESC}[31maaaa\r${ESC}[32mbb`);
    expect(text(spans)).toBe("bbaa");
    expect(classOf(spans, "bb")).toContain("text-green-700");
    expect(spans[1].className).toContain("text-red-700");
  });
});

describe("stripAnsi", () => {
  it("returns a plain line untouched", () => {
    const plain = "hello world";
    expect(stripAnsi(plain)).toBe(plain);
  });

  it("yields exactly what the reader sees, so search cannot miss a match", () => {
    // The needle straddles a color boundary — a raw substring search fails here.
    const line = `${ESC}[2m│${ESC}[22m     min-height: var(--feed-reserve-${ESC}[33m*${ESC}[39m);`;
    expect(stripAnsi(line)).toBe("│     min-height: var(--feed-reserve-*);");
    expect(stripAnsi(line).includes("reserve-*")).toBe(true);
    expect(line.includes("reserve-*")).toBe(false);
  });

  it("applies carriage-return overwrites", () => {
    expect(stripAnsi("stale\rfresh")).toBe("fresh");
  });
});

// The one table of display projections, shared with the server's
// textMode=display search (lego/backend/internal/logs/display_test.go): what a
// row shows and what display search matches cannot drift apart. w4/327 found
// them a cell apart: "𝒜Z\rAB" rendered "ABZ" here and matched "AB" there.
describe("shared display vectors (w4/327)", () => {
  const vectors = readRepoVectors<{ name: string; in: string; want: string }>(
    "lego/backend/internal/logs/testdata/display-text-vectors.json",
  );

  it.each(vectors.map((v) => [v.name, v] as const))("%s", (_, v) => {
    expect(stripAnsi(v.in)).toBe(v.want);
    expect(
      parseAnsi(v.in)
        .map((span) => span.text)
        .join(""),
    ).toBe(v.want);
  });

  it("keeps the style of an overwriting astral character", () => {
    const spans = parseAnsi("ab\r\u001b[31m\u{1D49C}\u001b[0m");
    expect(spans.map((span) => span.text).join("")).toBe("\u{1D49C}b");
    expect(spans[0]).toMatchObject({ text: "\u{1D49C}" });
    expect(spans[0]).not.toEqual(spans[1]);
  });
});

// Render's log API returns every `==>` line its platform, build and native
// instance write in one of seven forms (w32/m576), copied byte for byte from
// public captures (ivanseibel/tretta, kush252/Sentry-AI). bex writes the same
// bytes, and Render's viewer draws them coloured: the marker in its colour and
// bold, the text bold, and nothing after the line styled.
describe("Render's `==>` forms (w32/m576)", () => {
  const blue = "text-blue-700 dark:text-blue-400";
  const green = "text-green-700 dark:text-green-400";
  const red = "text-red-700 dark:text-red-400";
  const forms = [
    {
      name: "platform step",
      line: `${ESC}[0;34m${ESC}[1m==> ${ESC}[0m${ESC}[1mDeploying...${ESC}[0m`,
      shown: "==> Deploying...",
      marker: blue,
      text: "Deploying...",
      textColor: "",
    },
    {
      name: "platform success",
      line: `${ESC}[0;32m${ESC}[1m==> ${ESC}[0m${ESC}[1mYour service is live 🎉${ESC}[0m`,
      shown: "==> Your service is live 🎉",
      marker: green,
      text: "Your service is live",
      textColor: "",
    },
    {
      name: "platform failure",
      line: `${ESC}[0;31m${ESC}[1m==> Exited with status 1${ESC}[0m`,
      shown: "==> Exited with status 1",
      marker: red,
      text: "Exited with status 1",
      textColor: red,
    },
    {
      name: "build shell",
      line: `${ESC}[34m${ESC}[1m==>${ESC}(B${ESC}[m ${ESC}[1mDownloading cache...${ESC}(B${ESC}[m`,
      shown: "==> Downloading cache...",
      marker: blue,
      text: "Downloading cache...",
      textColor: "",
    },
    {
      name: "build runtime",
      line: `${ESC}[34;1m==>${ESC}[0;22m ${ESC}[1mUploading build...${ESC}[22m`,
      shown: "==> Uploading build...",
      marker: blue,
      text: "Uploading build...",
      textColor: "",
    },
    {
      name: "build runtime success",
      line: `${ESC}[32;1m==>${ESC}[0;22m ${ESC}[1mBuild successful 🎉${ESC}[22m`,
      shown: "==> Build successful 🎉",
      marker: green,
      text: "Build successful",
      textColor: "",
    },
    {
      name: "instance",
      line: `${ESC}[32m${ESC}[1m==>${ESC}(B${ESC}[m ${ESC}[1mRunning 'node main.js'${ESC}(B${ESC}[m`,
      shown: "==> Running 'node main.js'",
      marker: green,
      text: "Running 'node main.js'",
      textColor: "",
    },
  ];

  it.each(forms.map((f) => [f.name, f] as const))("%s", (_, f) => {
    const spans = parseAnsi(`${f.line}after`);
    expect(text(spans)).toBe(`${f.shown}after`);
    expect(stripAnsi(f.line)).toBe(f.shown);
    expect(text(spans)).not.toContain(ESC);
    expect(text(spans)).not.toContain("(B");
    expect(text(spans)).not.toMatch(/\[[0-9;]*m/);
    const marker = classOf(spans, "==>");
    expect(marker).toContain(f.marker);
    expect(marker).toContain("font-semibold");
    const words = classOf(spans, f.text);
    expect(words).toContain("font-semibold");
    if (f.textColor) expect(words).toContain(f.textColor);
    else expect(words).not.toMatch(/text-(blue|green|red)-/);
    // The line closes every style it opened: what follows is unstyled.
    expect(classOf(spans, "after")).toBe("");
  });

  it("draws the blank line of Render's URL block as its marker alone", () => {
    const spans = parseAnsi(
      `${ESC}[0;32m${ESC}[1m==> ${ESC}[0m${ESC}[1m${ESC}[0m`,
    );
    expect(text(spans)).toBe("==> ");
    expect(classOf(spans, "==>")).toContain(green);
  });
});

describe("parseAnsi stays linear in the message's length", () => {
  it("blanks the line from its start through the cursor", () => {
    expect(text(parseAnsi(`abc${ESC}[1Kd`))).toBe("   d");
  });

  it("parses a message of many erase-to-start sequences quickly", () => {
    const message = `x${ESC}[1K`.repeat(60_000);
    const started = performance.now();
    const spans = parseAnsi(message);
    expect(performance.now() - started).toBeLessThan(1_000);
    expect(text(spans)).toHaveLength(60_000);
  });
});

describe("parseAnsi bounds the spans of a line", () => {
  const colored = (runs: number) =>
    Array.from({ length: runs }, (_, i) => `${ESC}[${31 + (i % 2)}m${i} `).join(
      "",
    );
  const words = (runs: number) =>
    Array.from({ length: runs }, (_, i) => `${i} `).join("");

  it("styles every span up to the limit", () => {
    const spans = parseAnsi(colored(MAX_STYLED_SPANS));
    expect(spans).toHaveLength(MAX_STYLED_SPANS);
    expect(spans.every((span) => span.className)).toBe(true);
  });

  it("draws the rest of the text without a style, as one span", () => {
    const line = colored(10_000);
    const spans = parseAnsi(line);
    expect(spans).toHaveLength(MAX_STYLED_SPANS + 1);
    expect(text(spans)).toBe(words(10_000));
    expect(stripAnsi(line)).toBe(words(10_000));
    expect(spans[MAX_STYLED_SPANS - 1].className).toContain("text-green-700");
    expect(spans[MAX_STYLED_SPANS]).toEqual({
      text: text(spans).slice(words(MAX_STYLED_SPANS).length),
      className: "",
    });
  });
});
