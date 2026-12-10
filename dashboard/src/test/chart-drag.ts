import { fireEvent } from "@testing-library/react";
import { vi } from "vitest";

// A Metrics chart's mouse drag (w37/m925). Unmeasured, a chart draws in its
// nominal 600-wide viewBox; measureChart mocks the SVG's box to the same 600
// pixels, so a clientX is a viewBox x. The plot ends at 592 (CHART_PAD.right).

export const CHART_PLOT_RIGHT = 600 - 8;

export function measureChart<T extends Element>(svg: T): T {
  vi.spyOn(svg as Element, "getBoundingClientRect").mockReturnValue({
    x: 0,
    y: 0,
    left: 0,
    top: 0,
    right: 600,
    bottom: 180,
    width: 600,
    height: 180,
    toJSON: () => ({}),
  });
  return svg;
}

type PointerOverrides = Partial<PointerEventInit>;
const MOUSE = { pointerId: 1, pointerType: "mouse" };

export function pressChart(
  target: Element,
  clientX: number,
  over: PointerOverrides = {},
) {
  fireEvent.pointerDown(target, {
    ...MOUSE,
    button: 0,
    buttons: 1,
    clientX,
    ...over,
  });
}

export function moveOverChart(
  target: Element,
  clientX: number,
  over: PointerOverrides = {},
) {
  fireEvent.pointerMove(target, { ...MOUSE, buttons: 1, clientX, ...over });
}

export function releaseChart(
  target: Element,
  clientX: number,
  over: PointerOverrides = {},
) {
  fireEvent.pointerUp(target, {
    ...MOUSE,
    button: 0,
    buttons: 0,
    clientX,
    ...over,
  });
}

/** A press at fromX, a move to toX and a release there. */
export function dragAcrossChart(
  target: Element,
  fromX: number,
  toX: number,
  over: PointerOverrides = {},
) {
  pressChart(target, fromX, over);
  moveOverChart(target, toX, over);
  releaseChart(target, toX, over);
}
