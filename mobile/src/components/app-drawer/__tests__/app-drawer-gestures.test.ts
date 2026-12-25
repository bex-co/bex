import {
  animationDuration,
  clamp,
  CLOSE_DURATION_MS,
  dragToCapture,
  drawerWidthFor,
  EDGE_HIT_WIDTH,
  isSwipe,
  MAX_DRAWER_WIDTH,
  PAGE_SWIPE_DISTANCE,
  resolveRelease,
} from "../app-drawer-gestures";

const gesture = (over: Partial<Parameters<typeof dragToCapture>[1]>) => ({
  dx: 0,
  dy: 0,
  moveX: 0,
  vx: 0,
  ...over,
});
/** A drag on the page that began at `startX`. */
const from = (startX: number, dx: number, dy: number) =>
  gesture({ moveX: startX + dx, dx, dy });

describe("drawer gesture capture", () => {
  it("opens only from a horizontal drag that begins in the left edge strip", () => {
    expect(dragToCapture(false, from(EDGE_HIT_WIDTH, 9, 2), false)).toBe(
      "drawer",
    );
    expect(dragToCapture(false, from(EDGE_HIT_WIDTH + 1, 100, 2), false)).toBe(
      "nothing",
    );
  });

  it("takes a swipe on the page either way, and leaves a tap that slipped", () => {
    for (const way of [1, -1]) {
      expect(
        dragToCapture(false, from(200, way * PAGE_SWIPE_DISTANCE, 2), false),
      ).toBe(null);
      expect(
        dragToCapture(
          false,
          from(200, way * (PAGE_SWIPE_DISTANCE + 1), 2),
          false,
        ),
      ).toBe("nothing");
    }
  });

  it("defers to an active horizontal-swipe owner even at the edge", () => {
    expect(dragToCapture(false, from(2, 30, 1), true)).toBe(null);
    expect(dragToCapture(false, from(200, -100, 1), true)).toBe(null);
  });

  it("ignores vertical scrolls and taps in both states", () => {
    expect(dragToCapture(false, from(2, 10, 40), false)).toBe(null);
    expect(dragToCapture(false, from(200, 40, 40), false)).toBe(null);
    expect(dragToCapture(true, from(200, -4, 40), false)).toBe(null);
  });

  it("takes a decisive sideways drag either way when open", () => {
    expect(dragToCapture(true, from(200, -20, 2), false)).toBe("drawer");
    expect(dragToCapture(true, from(200, 20, 2), false)).toBe("drawer");
    expect(dragToCapture(true, from(200, -6, 0), false)).toBe(null);
  });
});

describe("a swipe in a modal", () => {
  it("is sideways and longer than a tap that slipped, from the edge too", () => {
    for (const way of [1, -1]) {
      const swipe = (dx: number, dy: number) => isSwipe(from(4, way * dx, dy));
      expect(swipe(PAGE_SWIPE_DISTANCE + 1, 2)).toBe(true);
      expect(swipe(PAGE_SWIPE_DISTANCE, 2)).toBe(false);
      expect(swipe(60, 40)).toBe(false);
    }
  });
});

describe("drawer release resolution", () => {
  const width = 300;
  it("commits open past the third-width threshold or a flick", () => {
    expect(resolveRelease(false, gesture({ dx: width / 2 }), width)).toBe(
      "open",
    );
    expect(resolveRelease(false, gesture({ dx: 10, vx: 0.5 }), width)).toBe(
      "open",
    );
  });
  it("snaps closed on a weak open drag", () => {
    expect(resolveRelease(false, gesture({ dx: 20, vx: 0.1 }), width)).toBe(
      "snap-closed",
    );
  });
  it("commits close past the threshold or a leftward flick", () => {
    expect(resolveRelease(true, gesture({ dx: -width / 2 }), width)).toBe(
      "close",
    );
    expect(resolveRelease(true, gesture({ dx: -10, vx: -0.5 }), width)).toBe(
      "close",
    );
  });
  it("snaps back open on a weak close drag, and on one to the right", () => {
    expect(resolveRelease(true, gesture({ dx: -20, vx: -0.1 }), width)).toBe(
      "snap-open",
    );
    expect(resolveRelease(true, gesture({ dx: width, vx: 2 }), width)).toBe(
      "snap-open",
    );
  });
});

describe("drawer width and motion", () => {
  it("caps the width on wide/rotated screens and scales on narrow ones", () => {
    expect(drawerWidthFor(1200, 0)).toBe(MAX_DRAWER_WIDTH);
    expect(drawerWidthFor(300, 0)).toBeCloseTo(255);
  });
  it("adds the notch of a turned phone, and always leaves some page", () => {
    expect(drawerWidthFor(844, 47)).toBe(MAX_DRAWER_WIDTH + 47);
    expect(drawerWidthFor(300, 47)).toBeCloseTo(262.05);
  });
  it("collapses animation to instant under reduced motion", () => {
    expect(animationDuration(CLOSE_DURATION_MS, true)).toBe(0);
    expect(animationDuration(CLOSE_DURATION_MS, false)).toBe(CLOSE_DURATION_MS);
  });
  it("clamps drag progress into the unit interval", () => {
    expect(clamp(1.4, 0, 1)).toBe(1);
    expect(clamp(-0.2, 0, 1)).toBe(0);
    expect(clamp(0.5, 0, 1)).toBe(0.5);
  });
});
