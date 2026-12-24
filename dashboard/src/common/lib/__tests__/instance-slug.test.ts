import { describe, expect, it } from "vitest";
import {
  instanceIdForSlug,
  instanceSlug,
  instanceSlugId,
} from "../instance-slug";

// w4/m733 + w4/m736: a public instance id is `<service-id>-<slug>`, the slug
// 5 characters as Render's, or a few more where two instances would otherwise
// share 5. `srv-…-<slug>` is what the SSH gateway takes for that instance. A
// 20-character id, the form bex issued before, still shows its first 5.
const SERVICE = "srv-c185th5c2rvvnhbfiltg";
const LEGACY = `${SERVICE}-ohoplujmv928mnmaj7j7`;
const INSTANCE = `${SERVICE}-ohopl`;
const LENGTHENED = `${SERVICE}-ohoplu`;

describe("instanceSlug", () => {
  it("is a public instance id's suffix, as it is", () => {
    expect(instanceSlug(INSTANCE)).toBe("ohopl");
    expect(instanceSlug(LENGTHENED)).toBe("ohoplu");
    expect(instanceSlug(`${SERVICE}-ohoplujmv928mnmaj7j`)).toBe(
      "ohoplujmv928mnmaj7j",
    );
  });

  it("is a legacy 20-character id's first five suffix characters", () => {
    expect(instanceSlug(LEGACY)).toBe("ohopl");
  });

  it("keeps a suffix that is already five characters", () => {
    expect(instanceSlug("web-7d9f-bv612")).toBe("bv612");
  });

  it("shows anything else whole, since a slug of it would name nothing", () => {
    expect(instanceSlug("pod")).toBe("pod");
    expect(instanceSlug("web-a")).toBe("web-a");
    // Upper case and w-z are outside the id alphabet.
    expect(instanceSlug(`${SERVICE}-OHOPLUJMV928MNMAJ7J7`)).toBe(
      `${SERVICE}-OHOPLUJMV928MNMAJ7J7`,
    );
    expect(instanceSlug(`${SERVICE}-wxyzwxyzwxyzwxyzwxyz`)).toBe(
      `${SERVICE}-wxyzwxyzwxyzwxyzwxyz`,
    );
    expect(instanceSlug(`${SERVICE}-ohoplu-x`)).toBe(`${SERVICE}-ohoplu-x`);
    expect(instanceSlug(`${SERVICE}-ohoplujmv928mnmaj7j7a`)).toBe(
      `${SERVICE}-ohoplujmv928mnmaj7j7a`,
    );
  });
});

describe("instanceSlugId", () => {
  it("is the service id and the slug, the user `ssh` takes", () => {
    expect(instanceSlugId(LEGACY)).toBe(INSTANCE);
    expect(instanceSlugId(LEGACY)).toBe(`${SERVICE}-${instanceSlug(LEGACY)}`);
    expect(instanceSlugId(INSTANCE)).toBe(INSTANCE);
    expect(instanceSlugId(LENGTHENED)).toBe(LENGTHENED);
    expect(instanceSlugId(LENGTHENED)).toBe(
      `${SERVICE}-${instanceSlug(LENGTHENED)}`,
    );
  });

  it("leaves an id without a public suffix as it is", () => {
    expect(instanceSlugId("web-a")).toBe("web-a");
    expect(instanceSlugId("pod")).toBe("pod");
  });
});

// w6/353: Render's log reads refuse the bare slug a line shows, so a typed
// slug is sent as the id it names.
describe("instanceIdForSlug", () => {
  it("is the one known instance the slug names", () => {
    expect(
      instanceIdForSlug("ohopl", {
        resource: "srv-other",
        known: [INSTANCE, `${SERVICE}-bv612`],
      }),
    ).toBe(INSTANCE);
    expect(instanceIdForSlug("ohopl", { known: [INSTANCE] })).toBe(INSTANCE);
  });

  it("is the slug on the resource when no one known instance has it", () => {
    expect(instanceIdForSlug("ohopl", { resource: SERVICE })).toBe(INSTANCE);
    expect(
      instanceIdForSlug("ohopl", {
        resource: SERVICE,
        known: [INSTANCE, `srv-d185th5c2rvvnhbfiltg-ohopl`],
      }),
    ).toBe(INSTANCE);
  });

  it("leaves anything but a bare slug, or a slug with no resource, as typed", () => {
    for (const typed of [
      INSTANCE,
      "*-ohopl",
      "/ohopl/",
      "a-b-c",
      "",
      "oh opl",
    ]) {
      expect(
        instanceIdForSlug(typed, { resource: SERVICE, known: [INSTANCE] }),
      ).toBe(typed);
    }
    expect(instanceIdForSlug("zzzzz", { known: [INSTANCE] })).toBe("zzzzz");
  });
});
