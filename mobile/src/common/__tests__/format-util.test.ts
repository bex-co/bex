import { SUPPORTED_LANGUAGES } from "../preferences/preferences";
import { humanizeToken, timeFormats } from "../format-util";

describe("humanizeToken", () => {
  it("presents backend enum tokens as readable labels", () => {
    expect(humanizeToken("web_service")).toBe("Web service");
    expect(humanizeToken("update_in_progress")).toBe("Update in progress");
    expect(humanizeToken("available")).toBe("Available");
  });

  it("leaves already-presentable values alone", () => {
    expect(humanizeToken("Running")).toBe("Running");
    expect(humanizeToken("PostgreSQL 18")).toBe("PostgreSQL 18");
  });

  it("returns the input when there is nothing to present", () => {
    expect(humanizeToken("")).toBe("");
    expect(humanizeToken("___")).toBe("___");
  });
});

describe("timeFormats", () => {
  const evening = "2026-12-31T02:06:12.345Z";
  const midnight = "2026-12-30T08:05:06.007Z";
  const inZone = (timeZone: string | null, uses24hourClock = false) =>
    timeFormats("en", { timeZone, uses24hourClock });

  it("writes the phone's zone, on a page and in a log", () => {
    const [here, there] = [inZone("America/Los_Angeles"), inZone("Asia/Tokyo")];
    expect(here.formatTime(evening)).toMatch(/^Dec 30, 2026.*6:06\sPM$/);
    expect(there.formatTime(evening)).toMatch(/^Dec 31, 2026.*11:06\sAM$/);
    expect(here.formatLogTime(evening)).toBe("18:06:12.345");
    expect(there.formatLogTime(evening)).toBe("11:06:12.345");
  });

  it("follows the phone's 24-hour setting in every language", () => {
    for (const language of SUPPORTED_LANGUAGES) {
      const time = (uses24hourClock: boolean, value: string) =>
        timeFormats(language, {
          timeZone: "America/Los_Angeles",
          uses24hourClock,
        }).formatTime(value);
      expect(time(true, evening)).toMatch(/\b18:06$/);
      expect(time(true, midnight)).toMatch(/\b0?0:05$/);
      expect(time(false, evening)).toMatch(/(^|\D)6:06/);
    }
  });

  it("leaves the clock to the language when the phone does not say", () => {
    const time = (language: string) =>
      timeFormats(language, {
        timeZone: "America/Los_Angeles",
        uses24hourClock: null,
      }).formatTime(evening);
    expect(time("en")).toMatch(/6:06\sPM$/);
    expect(time("de")).toBe("30.12.2026, 18:06");
  });

  it("writes a log time in 12 characters, whatever the clock", () => {
    for (const uses24hourClock of [true, false]) {
      const { formatLogTime } = inZone("America/Los_Angeles", uses24hourClock);
      expect(formatLogTime(midnight)).toBe("00:05:06.007");
      expect(formatLogTime("2026-12-30T17:05:06Z")).toBe("09:05:06.000");
    }
  });

  it("writes a time also in a zone that has no name", () => {
    const { formatTime, formatLogTime } = inZone("GMT+05:30");
    const { timeZone } = new Intl.DateTimeFormat().resolvedOptions();
    expect(formatTime(evening)).toBe(inZone(timeZone).formatTime(evening));
    expect(formatLogTime(evening)).toBe(
      inZone(timeZone).formatLogTime(evening),
    );
  });

  it("accepts ISO strings and epoch milliseconds alike", () => {
    const { formatTime } = inZone(null);
    expect(formatTime(Date.parse(evening))).toBe(formatTime(evening));
  });

  it("fails honestly for invalid values", () => {
    const { formatTime, formatLogTime } = inZone(null);
    expect(formatTime("not-a-date")).toBe("—");
    expect(formatLogTime("not a time")).toBe("not a time");
  });
});
