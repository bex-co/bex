import { describe, expect, it } from "vitest";
import { sideWithMostRoom, timeCardBox, type Box } from "../tooltip-side";

const box = (left: number, top: number, width: number, height: number) => ({
  left,
  top,
  right: left + width,
  bottom: top + height,
});

// A project line's `[name]` label and its `name (id)` tooltip.
const TOOLTIP = { width: 300, height: 28 };
const DESKTOP = { width: 1280, height: 800 };
const PHONE = { width: 390, height: 800 };

// Render's LogLineFieldLabel tooltip is `position: "auto"`, floating-ui's
// `autoPlacement` (w4/856).
describe("sideWithMostRoom", () => {
  it("opens beside a label at the start of a wide line, where the room is", () => {
    expect(sideWithMostRoom(box(150, 300, 80, 20), TOOLTIP, DESKTOP)).toBe(
      "right",
    );
  });

  it("takes the side above or below with more room when beside does not fit", () => {
    expect(sideWithMostRoom(box(150, 600, 100, 20), TOOLTIP, PHONE)).toBe(
      "top",
    );
    expect(sideWithMostRoom(box(150, 100, 100, 20), TOOLTIP, PHONE)).toBe(
      "bottom",
    );
  });

  it("takes the side with the most room when none fits", () => {
    const small = { width: 200, height: 100 };
    expect(sideWithMostRoom(box(50, 30, 50, 20), TOOLTIP, small)).toBe(
      "bottom",
    );
  });

  it("never takes a side that would cover the box to avoid", () => {
    const label = box(150, 600, 100, 20);
    const time = box(60, 600, 80, 20);
    const card = timeCardBox(time, { width: 300, height: 120 }, PHONE);
    expect(sideWithMostRoom(label, TOOLTIP, PHONE, card)).toBe("bottom");
  });
});

describe("timeCardBox", () => {
  const CARD = { width: 300, height: 120 };

  it("opens above its time, slid onto the screen at its edge", () => {
    expect(timeCardBox(box(60, 600, 80, 20), CARD, PHONE)).toEqual<Box>(
      box(0, 470, 300, 120),
    );
  });

  it("opens below when there is no room above, keeping the label's tooltip above", () => {
    const card = timeCardBox(box(60, 50, 80, 20), CARD, PHONE);
    expect(card).toEqual<Box>(box(0, 80, 300, 120));
    expect(sideWithMostRoom(box(150, 50, 100, 20), TOOLTIP, PHONE, card)).toBe(
      "top",
    );
  });

  it("keeps the side with less overflow when neither fits", () => {
    const short = { width: 390, height: 200 };
    expect(timeCardBox(box(60, 90, 80, 20), CARD, short).top).toBe(-40);
    expect(timeCardBox(box(60, 60, 80, 20), CARD, short).top).toBe(90);
  });
});
