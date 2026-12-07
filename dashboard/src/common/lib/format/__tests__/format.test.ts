import { afterEach, describe, it, expect, vi } from "vitest";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import {
  formatDateISO,
  formatDateTime,
  formatDateTimeShapes,
  formatDateLong,
  formatNumber,
} from "../";

describe("Format Utility", () => {
  describe("formatDateISO", () => {
    it("should format date as YYYY-MM-DD", () => {
      expect(formatDateISO("2024-01-15")).toBe("2024-01-15");
      expect(formatDateISO("2024-12-31")).toBe("2024-12-31");
    });

    it("should zero-pad single digit months and days", () => {
      expect(formatDateISO("2024-03-05")).toBe("2024-03-05");
      expect(formatDateISO("2024-09-08")).toBe("2024-09-08");
    });

    it("should handle ISO 8601 format with timezone", () => {
      expect(formatDateISO("2024-06-15T00:00:00Z")).toBe("2024-06-15");
      expect(formatDateISO("2024-06-15T12:30:45Z")).toBe("2024-06-15");
    });

    it("should handle leap year dates", () => {
      expect(formatDateISO("2024-02-29")).toBe("2024-02-29");
    });

    it("should handle different years", () => {
      expect(formatDateISO("2020-05-15")).toBe("2020-05-15");
      expect(formatDateISO("2021-05-15")).toBe("2021-05-15");
      expect(formatDateISO("2024-05-15")).toBe("2024-05-15");
    });

    it("should return null for null input", () => {
      expect(formatDateISO(null)).toBeNull();
    });

    it("should return null for undefined input", () => {
      expect(formatDateISO(undefined)).toBeNull();
    });

    it("should return null for empty string", () => {
      expect(formatDateISO("")).toBeNull();
    });

    it("should return null for invalid date string", () => {
      expect(formatDateISO("invalid-date")).toBeNull();
    });

    it("should handle edge of year dates", () => {
      expect(formatDateISO("2024-01-01")).toBe("2024-01-01");
      expect(formatDateISO("2024-12-31")).toBe("2024-12-31");
    });
  });

  // Zone-less inputs parse as local time, so the expected strings hold in any
  // test-runner timezone.
  describe("formatDateTime", () => {
    it("formats the dashboard's standard date + time", () => {
      expect(formatDateTime("2026-07-16T00:57:00")).toBe(
        "July 16, 2026 at 12:57 AM",
      );
      expect(formatDateTime("2026-07-16T15:05:00")).toBe(
        "July 16, 2026 at 3:05 PM",
      );
      expect(formatDateTime("2026-12-01T12:00:00")).toBe(
        "December 1, 2026 at 12:00 PM",
      );
    });

    it("returns null for missing or invalid input", () => {
      expect(formatDateTime(null)).toBeNull();
      expect(formatDateTime(undefined)).toBeNull();
      expect(formatDateTime("")).toBeNull();
      expect(formatDateTime("invalid-date")).toBeNull();
    });
  });

  // w1/237: the deploy page's server render holds the room of a time only
  // the browser can read. Every reading, in any zone, must fit one of the
  // shapes: the same text around the numbers, and no number longer than the
  // figure spaces standing for it.
  describe("formatDateTimeShapes", () => {
    const TZ = process.env.TZ;
    afterEach(() => {
      if (TZ === undefined) delete process.env.TZ;
      else process.env.TZ = TZ;
    });

    // The ends of the zones' range, the half- and quarter-hour offsets
    // between them, and the server's UTC.
    const ZONES = [
      "Etc/GMT+12",
      "Pacific/Pago_Pago",
      "America/St_Johns",
      "UTC",
      "Asia/Kathmandu",
      "Asia/Shanghai",
      "Pacific/Kiritimati",
    ];
    // A day both sides of a month's and a year's end, and both sides of the
    // 9th, where the day gains a digit.
    const INSTANTS = [
      "2026-12-04T16:12:10Z",
      "2026-02-28T23:30:00Z",
      "2026-12-31T11:00:00Z",
      "2026-07-09T13:00:00Z",
      "2026-09-30T20:45:00Z",
    ];
    // The text split into runs of numbers and runs of everything else.
    const runs = (text: string, number: string) =>
      text.match(new RegExp(`[${number}]+|[^${number}]+`, "gu")) ?? [];
    const fits = (reading: string, shape: string) => {
      const read = runs(reading, "0-9");
      const room = runs(shape, "\u2007");
      return (
        read.length === room.length &&
        read.every((run, i) =>
          /^[0-9]+$/.test(run)
            ? /^\u2007+$/.test(room[i]) && run.length <= room[i].length
            : run === room[i],
        )
      );
    };

    // A fresh module per zone, as each browser has: an Intl formatter keeps
    // the zone it was made in.
    const inZone = async (zone: string) => {
      process.env.TZ = zone;
      vi.resetModules();
      return import("../format-date-time");
    };

    it.each(SUPPORTED_LANGUAGES)(
      "holds every zone's reading in %s, without a digit",
      async (language) => {
        const server = await inZone("UTC");
        for (const iso of INSTANTS) {
          const shapes = server.formatDateTimeShapes(iso, language);
          expect(shapes.length).toBeGreaterThan(0);
          for (const shape of shapes) expect(shape).not.toMatch(/\d/);
        }
        for (const zone of ZONES) {
          const browser = await inZone(zone);
          for (const iso of INSTANTS) {
            const shapes = server.formatDateTimeShapes(iso, language);
            // The same shapes wherever the page renders.
            expect(browser.formatDateTimeShapes(iso, language)).toEqual(shapes);
            const reading = browser.formatDateTime(iso, language)!;
            expect(
              shapes.some((shape) => fits(reading, shape)),
              `${language} ${iso} in ${zone}: "${reading}"`,
            ).toBe(true);
          }
        }
      },
    );

    it("has no shapes for a missing or invalid instant", () => {
      expect(formatDateTimeShapes(null)).toEqual([]);
      expect(formatDateTimeShapes("")).toEqual([]);
      expect(formatDateTimeShapes("not-a-date")).toEqual([]);
    });
  });

  describe("formatDateLong", () => {
    it("formats the date-only counterpart", () => {
      expect(formatDateLong("2026-07-16T00:57:00")).toBe("July 16, 2026");
      expect(formatDateLong("2026-02-03")).toBe("February 3, 2026");
    });

    it("returns null for missing or invalid input", () => {
      expect(formatDateLong(null)).toBeNull();
      expect(formatDateLong(undefined)).toBeNull();
      expect(formatDateLong("")).toBeNull();
      expect(formatDateLong("not-a-date")).toBeNull();
    });
  });

  describe("formatNumber", () => {
    it("adds thousands separators when renderCommas is true", () => {
      expect(formatNumber(1234567.89, true)).toBe("1,234,567.89");
    });

    it("omits thousands separators when renderCommas is false", () => {
      expect(formatNumber(1234567.89, false)).toBe("1234567.89");
    });

    it("keeps integers as-is without renderCommas", () => {
      expect(formatNumber(1234, false)).toBe("1234");
    });

    it("strips trailing zeros without renderCommas", () => {
      expect(formatNumber(1234.5, false)).toBe("1234.5");
    });
  });
});
