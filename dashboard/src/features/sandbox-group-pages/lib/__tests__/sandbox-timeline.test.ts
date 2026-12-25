import { describe, expect, it } from "vitest";
import {
  cardHolds,
  foldTimeline,
} from "@/features/sandbox-group-pages/lib/sandbox-timeline";

// The rows of Render's fold (docs/render-artifacts/sandbox-groups.md
// § Lifecycle events: the fold) that bex's events do not reach today, so no
// drawer test draws them: a resume that did not end, one whose end failed,
// and a start still in progress.
const event = (
  id: string,
  type: string,
  second: number,
  outcome = "SUCCESS",
) => ({
  __typename: "SandboxLifecycleEvent",
  id,
  timestamp: new Date(Date.UTC(2026, 11, 25, 10, 0, second)).toISOString(),
  outcome,
  label: type,
  lifecycleType: type,
});
const fold = (events: ReturnType<typeof event>[]) =>
  foldTimeline(events, "2026-12-25T10:00:00Z").map(({ event, lifecycle }) => ({
    id: event.id,
    title: lifecycle?.title,
    outcome: lifecycle?.outcome,
    rows: lifecycle?.rows,
  }));

describe("foldTimeline (w8-routine/m994)", () => {
  it("answers the cards oldest first, as Render's drawer draws them (w8-routine/m996)", () => {
    expect(
      fold([
        event("x", "TERMINATED", 9),
        event("s", "SUSPENDING", 5),
        event("ready", "READY", 2),
        event("c", "CREATED", 0),
      ]).map((card) => card.id),
    ).toEqual(["c", "s", "x"]);
  });

  // w8-routine/520: a link to an event focuses the card it folds into.
  it("has each card hold its own event and the events it folds in", () => {
    const cards = foldTimeline(
      [
        event("x", "TERMINATED", 9),
        event("s", "SUSPENDED", 6),
        event("g", "SUSPENDING", 5),
        event("ready", "READY", 2),
        event("c", "CREATED", 0),
      ],
      "2026-12-25T10:00:00Z",
    );
    const holding = (id: string) =>
      cards.findIndex((card) => cardHolds(card, id));
    expect(["c", "ready", "g", "s", "x", "gone"].map(holding)).toEqual([
      0, 0, 1, 1, 2, -1,
    ]);
  });

  it("reads a resume that is the newest event as Resuming", () => {
    expect(
      fold([event("r", "RESUMING", 5), event("s", "SUSPENDED", 1)]),
    ).toEqual([
      expect.objectContaining({ id: "s" }),
      {
        id: "r",
        title: { key: "sandboxGroupPages.eventResuming" },
        outcome: "SUCCESS",
        rows: [],
      },
    ]);
  });

  it("leaves a resume whose end failed unfolded, its end Resumed with the Duration between them", () => {
    expect(
      fold([event("ready", "READY", 9, "ERROR"), event("r", "RESUMING", 5)]),
    ).toEqual([
      {
        id: "r",
        title: { key: "sandboxGroupPages.eventResuming" },
        outcome: "SUCCESS",
        rows: [],
      },
      {
        id: "ready",
        title: { key: "sandboxGroupPages.eventResumed" },
        outcome: "ERROR",
        rows: [{ kind: "duration", ms: 4000 }],
      },
    ]);
  });

  it("folds a start still in progress with its successful end, and shows it in progress alone", () => {
    const start = event("s", "SUSPENDING", 1, "IN_PROGRESS");
    expect(fold([event("e", "SUSPENDED", 3), start])).toEqual([
      {
        id: "s",
        title: { key: "sandboxGroupPages.eventSuspended" },
        outcome: "SUCCESS",
        rows: [{ kind: "duration", ms: 2000 }],
      },
    ]);
    expect(fold([start])).toEqual([
      {
        id: "s",
        title: { key: "sandboxGroupPages.eventSuspending" },
        outcome: "IN_PROGRESS",
        rows: [],
      },
    ]);
  });
});
