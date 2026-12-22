import { LogBuffer } from "../log-buffer";
import type { LogLine } from "../types";

const line = (id: string): LogLine => ({
  id,
  message: id,
  timestamp: `2026-08-02T00:00:0${id}.000Z`,
  labels: [],
});

describe("LogBuffer", () => {
  it("deduplicates the history/live overlap and caps the oldest lines", () => {
    const subject = new LogBuffer(3);
    subject.replace([line("1"), line("2")]);
    expect(subject.append([line("2"), line("3"), line("4")])).toBe(2);
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual([
      "2",
      "3",
      "4",
    ]);
  });

  it("keeps collecting while paused and reports unseen lines", () => {
    const subject = new LogBuffer(3);
    subject.replace([line("1")]);
    subject.setPaused(true);
    subject.append([line("2"), line("2"), line("3")]);
    expect(subject.snapshot().unseen).toBe(2);
    subject.setPaused(false);
    expect(subject.snapshot().unseen).toBe(0);
  });

  it("puts a late line in its place, to the nanosecond", () => {
    const at = (id: string, fraction: string): LogLine => ({
      ...line("1"),
      id,
      timestamp: `2026-08-02T00:00:01${fraction}Z`,
    });
    const subject = new LogBuffer(5);
    subject.replace([at("a", ""), at("c", ".000000300"), at("d", ".5")]);
    subject.append([at("b", ".0000002"), at("c2", ".0000003")]);
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual([
      "a",
      "b",
      "c",
      "c2",
      "d",
    ]);
  });

  it("does not take back a line a full buffer dropped", () => {
    const subject = new LogBuffer(2);
    subject.replace([line("1"), line("2"), line("3")]);
    subject.setPaused(true);
    expect(subject.append([line("1"), line("2"), line("3")])).toBe(0);
    expect(subject.snapshot().unseen).toBe(0);
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual(["2", "3"]);
  });
});
