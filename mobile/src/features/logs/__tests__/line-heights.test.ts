import { LineHeights } from "../line-heights";
import type { LogLine } from "../types";

const linesOf = (ids: string): LogLine[] =>
  [...ids].map((id) => ({
    id,
    message: id,
    timestamp: "2026-08-02T00:00:00.000Z",
    labels: [],
  }));

const idsOf = (lines: readonly LogLine[]) => lines.map(({ id }) => id).join("");

/** Where each row starts. */
const topsOf = (subject: LineHeights, lines: LogLine[]) =>
  lines.map((_, index) => subject.layout(lines, index).offset);

describe("LineHeights", () => {
  it("keeps a line's height when older lines leave the log", () => {
    const subject = new LineHeights();
    subject.drawn("a", 20);
    subject.drawn("b", 50);
    subject.drawn("c", 30);
    expect(topsOf(subject, linesOf("abc"))).toEqual([0, 20, 70]);
    expect(topsOf(subject, linesOf("bcd"))).toEqual([0, 50, 80]);
    expect(subject.layout(linesOf("bcd"), 1)).toEqual({
      index: 1,
      offset: 50,
      length: 30,
    });
  });

  it("holds its guess for the other rows while the lines are the same", () => {
    const subject = new LineHeights();
    const lines = linesOf("abcd");
    subject.drawn("d", 20);
    expect(topsOf(subject, lines)).toEqual([0, 20, 40, 60]);
    subject.drawn("c", 100);
    expect(topsOf(subject, lines)).toEqual([0, 20, 40, 140]);
    // The next lines correct it.
    expect(topsOf(subject, linesOf("abcd"))).toEqual([0, 60, 120, 220]);
  });

  it("counts the rows drawn out of sight once it has them all", () => {
    const subject = new LineHeights();
    const lines = linesOf("abcd");
    subject.drawn("d", 20);
    expect(idsOf(subject.toMeasure(lines, 2))).toBe("bc");
    subject.measured("b", 40);
    subject.measured("c", 60);
    expect(idsOf(subject.toMeasure(lines, 2))).toBe("a");
    expect(topsOf(subject, lines)).toEqual([0, 20, 40, 60]);
    subject.measured("a", 80);
    expect(idsOf(subject.toMeasure(lines, 2))).toBe("");
    expect(topsOf(subject, lines)).toEqual([0, 80, 120, 180]);
  });

  it("measures all lines again when one has another height than before", () => {
    const subject = new LineHeights();
    const lines = linesOf("abc");
    for (const id of "abc") subject.drawn(id, 20);
    // Rounded to the screen's pixels.
    expect(subject.drawn("c", 20.4)).toBe(false);
    expect(idsOf(subject.toMeasure(lines, 9))).toBe("");
    expect(subject.drawn("c", 40)).toBe(true);
    expect(subject.drawn("b", 40)).toBe(false);
    expect(topsOf(subject, lines)).toEqual([0, 20, 60]);
    expect(idsOf(subject.toMeasure(lines, 9))).toBe("a");
  });

  // A phone turned, back, and again before every line was measured.
  it("starts over when a row that kept its height gets another one", () => {
    const subject = new LineHeights();
    const lines = linesOf("abcd");
    for (const id of "abcd") subject.drawn(id, 20);
    expect(subject.drawn("a", 40)).toBe(true);
    subject.drawn("d", 20);
    subject.measured("c", 20);
    expect(subject.drawn("d", 40)).toBe(true);
    expect(idsOf(subject.toMeasure(lines, 9))).toBe("abc");
  });
});
