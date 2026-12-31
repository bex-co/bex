import { afterEach, beforeAll, expect, it } from "vitest";
import { pageHasPlace } from "@/common/lib/scroll-reset";
import { readerScrollScript } from "../reader-scroll-script";

beforeAll(() => new Function(readerScrollScript)());

afterEach(() => {
  delete window.bexReaderScrolled;
});

it.each(["wheel", "touchstart", "pointerdown", "keydown"])(
  "gives the page its place at the reader's %s",
  (type) => {
    expect(pageHasPlace()).toBe(false);
    document.body.dispatchEvent(new Event(type));
    expect(pageHasPlace()).toBe(true);
  },
);

it("gives the position back to a section whose link was followed", () => {
  document.body.dispatchEvent(new Event("pointerdown"));
  window.dispatchEvent(new Event("hashchange"));
  expect(pageHasPlace()).toBe(false);
});
