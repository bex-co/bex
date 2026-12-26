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

  const view = (subject: LogBuffer) => {
    const { lines, unseen, skipped } = subject.snapshot();
    return { ids: lines.map(({ id }) => id).join(""), unseen, skipped };
  };

  it("holds the shown lines while paused, and shows the newest after", () => {
    const subject = new LogBuffer(3);
    subject.replace([line("1"), line("2")]);
    subject.setPaused(true);
    subject.append([line("3"), line("3"), line("4"), line("5")]);
    expect(view(subject)).toEqual({ ids: "12", unseen: 3, skipped: false });
    expect(subject.lines.map(({ id }) => id)).toEqual(["3", "4", "5"]);
    // Pausing again must not swap the held lines for newer ones.
    subject.setPaused(true);
    expect(view(subject)).toEqual({ ids: "12", unseen: 3, skipped: false });
    subject.setPaused(false);
    expect(view(subject)).toEqual({ ids: "345", unseen: 0, skipped: false });
  });

  it("says so when more arrived in a pause than it can hold", () => {
    const subject = new LogBuffer(3);
    subject.replace([line("1")]);
    subject.setPaused(true);
    subject.append(["2", "3", "4", "5"].map(line));
    expect(view(subject)).toEqual({ ids: "1", unseen: 4, skipped: false });
    subject.setPaused(false);
    expect(view(subject)).toEqual({ ids: "345", unseen: 0, skipped: true });
    subject.setPaused(true);
    subject.setPaused(false);
    expect(view(subject).skipped).toBe(false);
  });

  it("keeps the held lines over a gap, and drops them for other results", () => {
    const subject = new LogBuffer(3);
    subject.replace([line("1")]);
    subject.setPaused(true);
    subject.skipTo([line("6"), line("7")]);
    expect(view(subject)).toEqual({ ids: "1", unseen: 2, skipped: false });
    subject.setPaused(false);
    expect(view(subject)).toEqual({ ids: "67", unseen: 0, skipped: true });

    subject.setPaused(true);
    subject.append([line("8")]);
    subject.replace([line("2"), line("3")]);
    expect(view(subject)).toEqual({ ids: "23", unseen: 0, skipped: false });
    expect(subject.snapshot().paused).toBe(true);
    subject.setPaused(false);
    expect(view(subject).skipped).toBe(false);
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

  it("does not take back a line it dropped when its oldest line has no time", () => {
    const untimed = (id: string): LogLine => ({ ...line(id), timestamp: "" });
    const subject = new LogBuffer(3);
    subject.replace([line("1"), line("2"), untimed("3"), line("4"), line("5")]);
    expect(view(subject).ids).toBe("345");
    expect(subject.append([line("1"), line("2")])).toBe(0);
    expect(view(subject).ids).toBe("345");
    // Newer lines still come in, and with no time to compare with, any do.
    expect(subject.append([line("6")])).toBe(1);
    expect(view(subject).ids).toBe("456");
    subject.replace(["1", "2", "3"].map(untimed));
    expect(subject.append([line("4")])).toBe(1);
    expect(view(subject).ids).toBe("234");
  });

  describe("with lines that hold more than 4 MiB", () => {
    const MIB = 1024 * 1024;
    /** Of about 1 MiB, or with the text in a label. */
    const long = (id: string): LogLine => ({
      ...line(id),
      message: "x".repeat(MIB),
    });
    const inLabel = (id: string): LogLine => ({
      ...line(id),
      labels: [{ name: "path", value: "x".repeat(MIB) }],
    });

    it("keeps the newest that fit", () => {
      const subject = new LogBuffer(500);
      expect(subject.full).toBe(false);
      subject.replace([line("0"), ...["1", "2", "3"].map(long)]);
      expect(view(subject).ids).toBe("0123");
      expect(subject.full).toBe(false);
      subject.append([inLabel("4"), long("5")]);
      expect(view(subject).ids).toBe("345");
      expect(subject.full).toBe(true);
      // Room again, for other results.
      subject.replace(["1", "2", "3"].map(long));
      expect(view(subject).ids).toBe("123");
      expect(subject.full).toBe(false);
    });

    it("keeps the newest line whatever its size", () => {
      const subject = new LogBuffer(500);
      subject.replace([line("1")]);
      subject.append([{ ...line("2"), message: "x".repeat(5 * MIB) }]);
      expect(view(subject).ids).toBe("2");
      subject.append([line("3")]);
      expect(view(subject).ids).toBe("3");
    });

    it("does not take back a line it dropped, though a short one would fit", () => {
      const subject = new LogBuffer(500);
      subject.replace([line("1"), ...["2", "3", "4", "5", "6"].map(long)]);
      expect(view(subject).ids).toBe("456");
      expect(subject.append([line("1"), long("2")])).toBe(0);
      expect(view(subject).ids).toBe("456");
    });

    it("says so when a pause lost some of them", () => {
      const subject = new LogBuffer(500);
      subject.replace([long("1"), long("2")]);
      subject.setPaused(true);
      subject.append([long("3"), long("4"), long("5")]);
      subject.setPaused(false);
      // Only lines that had been shown left.
      expect(view(subject)).toEqual({ ids: "345", unseen: 0, skipped: false });
      subject.setPaused(true);
      subject.append(["6", "7", "8", "9"].map(long));
      expect(view(subject)).toEqual({ ids: "345", unseen: 4, skipped: false });
      subject.setPaused(false);
      expect(view(subject)).toEqual({ ids: "789", unseen: 0, skipped: true });
    });
  });
});
