import {
  sessionDetailPollIntervalMs,
  SESSION_DETAIL_POLL_MS,
} from "../session-detail-refresh";

describe("sessionDetailPollIntervalMs", () => {
  it("polls active sessions", () => {
    expect(sessionDetailPollIntervalMs("running")).toBe(SESSION_DETAIL_POLL_MS);
    expect(sessionDetailPollIntervalMs("creating")).toBe(
      SESSION_DETAIL_POLL_MS,
    );
    // Unknown phase (direct deep link before first response) stays live.
    expect(sessionDetailPollIntervalMs(undefined)).toBe(SESSION_DETAIL_POLL_MS);
  });

  it("stops polling terminal sessions", () => {
    expect(sessionDetailPollIntervalMs("completed")).toBe(0);
    expect(sessionDetailPollIntervalMs("failed")).toBe(0);
    expect(sessionDetailPollIntervalMs("canceled")).toBe(0);
  });
});
