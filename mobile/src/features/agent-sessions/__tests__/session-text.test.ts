import { SUPPORTED_LANGUAGES } from "../../../common/preferences/preferences";
import { translator } from "../../../translations/__tests__/translator";
import { sessionFailure } from "../session-text";

const recorded = "the server's English sentence";
const lostAccess = {
  failureReason: recorded,
  failureReasonCode: "AGENT_SESSION_STARTER_LOST_ACCESS",
};

describe("why a session's turn failed", () => {
  it("words a turn stopped because its starter lost access in every language", () => {
    const words = SUPPORTED_LANGUAGES.map((language) =>
      sessionFailure(translator(language), lostAccess),
    );
    expect(new Set(words).size).toBe(SUPPORTED_LANGUAGES.length);
    for (const text of words) {
      expect(text).not.toContain(lostAccess.failureReasonCode);
      expect(text).not.toBe(recorded);
    }
    expect(sessionFailure(translator("en"), lostAccess)).toContain(
      "can no longer start agent turns in this workspace",
    );
  });

  it("keeps the recorded sentence for a code without words here, and for none", () => {
    for (const failureReasonCode of ["SOMETHING_NEW", "toString", null]) {
      expect(
        sessionFailure(translator("de"), {
          failureReason: recorded,
          failureReasonCode,
        }),
      ).toBe(recorded);
    }
  });
});
