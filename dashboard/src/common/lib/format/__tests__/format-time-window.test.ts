import { describe, expect, it } from "vitest";
import { formatTimeWindow } from "../";

// Intl spaces a range with thin and narrow no-break spaces.
const spaced = (text: string | null) => text?.replace(/\s+/g, " ");

describe("formatTimeWindow", () => {
  it("says a custom window to the second", () => {
    expect(
      spaced(
        formatTimeWindow("2026-11-12T15:39:00Z", "2026-11-12T15:39:20Z", "en"),
      ),
    ).toBe("Nov 12, 3:39:00 PM – 3:39:20 PM");
  });

  // w37/005: Render's Recent Metrics cards name a zoom to the minute
  // (`MMM D, h:mm A - h:mm A`), and once when both ends fall in one minute.
  it("says a zoom to the minute, once when both ends share it", () => {
    expect(
      spaced(
        formatTimeWindow(
          "2026-11-12T15:39:05Z",
          "2026-11-12T17:10:40Z",
          "en",
          "minute",
        ),
      ),
    ).toBe("Nov 12, 3:39 – 5:10 PM");
    expect(
      spaced(
        formatTimeWindow(
          "2026-11-12T15:39:05Z",
          "2026-11-12T15:39:35Z",
          "en",
          "minute",
        ),
      ),
    ).toBe("Nov 12, 3:39 PM");
  });

  it("is null for an end it cannot read", () => {
    expect(formatTimeWindow("2026-11-12T15:39:05Z", "soon", "en")).toBeNull();
  });
});
