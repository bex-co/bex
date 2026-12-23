import { describe, expect, it } from "vitest";
import en from "@/i18n/resources-en";

// Every line that tells the reader to contact support draws the words as a link
// to bex's support (w2/m1124), as Render's dashboard does. A message carries the
// link as `{support}`; its text is common.contactSupport, the one place the
// plain words may appear. A new "contact support" in plain text fails here.
const LINK_TEXT_KEYS = new Set([
  "common.contactSupport",
  "common.contactSupportSentence",
]);

describe("contact support lines", () => {
  it("name the link in every message that says to contact support", () => {
    const plain = Object.entries(en)
      .filter(
        ([key, message]) =>
          !LINK_TEXT_KEYS.has(key) &&
          /contact (our |bex )?support/i.test(message) &&
          !message.includes("{support}"),
      )
      .map(([key]) => key);
    expect(plain).toEqual([]);
  });

  it("find the guard's own subjects", () => {
    const linked = Object.entries(en).filter(([, message]) =>
      message.includes("{support}"),
    );
    // The custom-domain lines (w4/848) and the sixteen lines of w2/m1124.
    expect(linked.length).toBeGreaterThanOrEqual(19);
    expect(en["common.contactSupport"]).toBe("contact support");
  });
});
