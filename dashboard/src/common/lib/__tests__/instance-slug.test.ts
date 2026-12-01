import { describe, expect, it } from "vitest";
import { instanceSlug, instanceSlugId } from "../instance-slug";

// w4/m733: the slug is the first 5 characters of a public instance id's
// 20-character suffix, as Render's instance slug is 5 characters, and
// `srv-…-<slug>` is what the SSH gateway takes for that instance.
const SERVICE = "srv-c185th5c2rvvnhbfiltg";
const INSTANCE = `${SERVICE}-ohoplujmv928mnmaj7j7`;

describe("instanceSlug", () => {
  it("is a public instance id's first five suffix characters", () => {
    expect(instanceSlug(INSTANCE)).toBe("ohopl");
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
  });
});

describe("instanceSlugId", () => {
  it("is the service id and the slug, the user `ssh` takes", () => {
    expect(instanceSlugId(INSTANCE)).toBe(`${SERVICE}-ohopl`);
    expect(instanceSlugId(INSTANCE)).toBe(
      `${SERVICE}-${instanceSlug(INSTANCE)}`,
    );
  });

  it("leaves an id without a public suffix as it is", () => {
    expect(instanceSlugId("web-a")).toBe("web-a");
    expect(instanceSlugId("pod")).toBe("pod");
    expect(instanceSlugId(`${SERVICE}-ohopl`)).toBe(`${SERVICE}-ohopl`);
  });
});
