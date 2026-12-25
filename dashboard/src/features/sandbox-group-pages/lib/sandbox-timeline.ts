// The drawer's Events tab folds a transition's start and end into one card,
// as Render's drawer does (its `xpe`, `wpe` and `Tpe`, bundle of 2026-12-25,
// docs/render-artifacts/sandbox-groups.md § Lifecycle events: the fold).
import type { Translate } from "@/common/hooks/use-translations";
import { compareLogTimestamps } from "@/features/logs/lib/map";
import {
  LIFECYCLE_LABEL,
  TRIGGER_LABEL,
  type MessageKey,
} from "./sandbox-view";

/** What the fold reads of an event of any kind. */
export interface TimelineEvent {
  __typename: string;
  id: string;
  timestamp: string;
  outcome: string;
  label: string;
  lifecycleType?: string;
  trigger?: string | null;
  resumed?: boolean;
}

/**
 * A card's title or a row's value: a message, with the label it puts in its
 * {label}, or an event's own English label where bex has no words for it.
 */
export type TimelineLabel =
  { key: MessageKey; label?: TimelineLabel } | { text: string };

/** A duration or failure row of a lifecycle card. */
export type TimelineRow =
  | { kind: "duration"; ms: number }
  | { kind: "ranFor"; ms: number }
  | { kind: "failedAttempts"; count: number }
  | { kind: "error"; value: TimelineLabel }
  | { kind: "trigger"; value: TimelineLabel };

/** A lifecycle event's card, with the events after it that it folds in. */
export interface LifecycleCard {
  title: TimelineLabel;
  /** The card's badge: SUCCESS, ERROR or IN_PROGRESS. */
  outcome: string;
  /** Before Source on a created card, after By and API key on any other. */
  rows: TimelineRow[];
  /** The events the card folds in, which a link to any of them focuses
   *  (Render's `foldedIds`, w8-routine/520). */
  foldedIds?: readonly string[];
}

/** One card of the timeline; `lifecycle` is set on a lifecycle event's. */
export interface TimelineCard<E extends TimelineEvent> {
  event: E;
  lifecycle?: LifecycleCard;
}

const CREATED = "CREATED";
const READY = "READY";
const SUSPENDING = "SUSPENDING";
const SUSPENDED = "SUSPENDED";
const RESUMING = "RESUMING";
const TERMINATED = "TERMINATED";
const ERRORED = "ERRORED";
const SUCCESS = "SUCCESS";
const ERROR = "ERROR";

/** The transitions whose two timestamps give a Duration, and its card. */
const STEPS = [
  { start: CREATED, end: READY, shownOn: "start" },
  { start: SUSPENDING, end: SUSPENDED, shownOn: "end" },
  { start: RESUMING, end: READY, shownOn: "end" },
] as const;

function step(start: TimelineEvent, end: TimelineEvent) {
  return STEPS.find(
    (s) => s.start === start.lifecycleType && s.end === end.lifecycleType,
  );
}

const isLifecycle = (event: TimelineEvent) =>
  event.__typename === "SandboxLifecycleEvent";

/**
 * Whether an event is of a lifecycle type (and outcome). The intersection
 * keeps a non-match typed as an event in the false branch, where
 * `event is TimelineEvent` would narrow it to undefined.
 */
function is(
  event: TimelineEvent | undefined,
  type: string,
  outcome?: string,
): event is TimelineEvent & { lifecycleType: string } {
  return (
    event?.lifecycleType === type &&
    (outcome === undefined || event.outcome === outcome)
  );
}

/** Milliseconds from one instant to a later one; undefined unless later. */
function span(from: string | null | undefined, to: string): number | undefined {
  const ms = Date.parse(to) - Date.parse(from ?? "");
  return ms > 0 ? ms : undefined;
}

function spanRow(
  kind: "duration" | "ranFor",
  ms: number | undefined,
): TimelineRow[] {
  return ms ? [{ kind, ms }] : [];
}

function duration(from: TimelineEvent, to: TimelineEvent): TimelineRow[] {
  return spanRow("duration", span(from.timestamp, to.timestamp));
}

function eventLabel(event: TimelineEvent, resumed = false): TimelineLabel {
  const key = resumed
    ? "sandboxGroupPages.eventResumed"
    : (LIFECYCLE_LABEL[event.lifecycleType ?? ""] as MessageKey | undefined);
  return key ? { key } : { text: event.label };
}

/**
 * The loaded events oldest first. bex's event ids are digests, not in time
 * order, and bex-api dates a transition that completed within its request's
 * second at the request's instant and sorts a tie by id, so its end can come
 * first: the start goes first, as Render's time-ordered ids put it.
 */
function oldestFirst<E extends TimelineEvent>(events: readonly E[]): E[] {
  const ordered = [...events].reverse();
  for (let i = 0; i + 1 < ordered.length; i++) {
    const [end, start] = [ordered[i], ordered[i + 1]];
    if (
      isLifecycle(end) &&
      isLifecycle(start) &&
      compareLogTimestamps(end.timestamp, start.timestamp) === 0 &&
      step(start, end)
    ) {
      [ordered[i], ordered[i + 1]] = [start, end];
      i++;
    }
  }
  return ordered;
}

/**
 * Render's `xpe`: each start and the lifecycle event right after it that
 * ends it, whatever their outcomes, give the span between them, kept on the
 * created event or on the end.
 */
function stepDurations(ordered: readonly TimelineEvent[]) {
  const spans = new Map<string, number>();
  let previous: TimelineEvent | undefined;
  for (const event of ordered) {
    if (!isLifecycle(event)) continue;
    const start = previous;
    previous = event;
    const pair = start && step(start, event);
    const ms = pair && span(start.timestamp, event.timestamp);
    if (ms) spans.set(pair.shownOn === "start" ? start.id : event.id, ms);
  }
  return spans;
}

/**
 * Render's `wpe` over the lifecycle events, oldest first: each run that folds
 * into the card of its first event, by that event's id, and the events the
 * runs hide. A start that nothing ends (a lone Suspending or Resuming) is not
 * a fold: it reads as its own card.
 */
function foldRuns(lifecycle: readonly TimelineEvent[]) {
  const folds = new Map<string, LifecycleCard>();
  const hidden = new Set<string>();
  const fold = (
    head: TimelineEvent,
    folded: TimelineEvent[],
    card: LifecycleCard,
  ) => {
    for (const event of folded) hidden.add(event.id);
    folds.set(head.id, {
      ...card,
      foldedIds: folded.map((event) => event.id),
    });
  };
  const suspend = (at: number) => {
    const head = lifecycle[at];
    const failed: TimelineEvent[] = [];
    while (is(lifecycle[at + failed.length + 1], SUSPENDING, ERROR))
      failed.push(lifecycle[at + failed.length + 1]);
    if (head.outcome === ERROR || failed.length > 0) {
      const attempts = failed.length + (head.outcome === ERROR ? 1 : 0);
      fold(head, failed, {
        title: eventLabel(head),
        outcome: ERROR,
        rows: attempts > 1 ? [{ kind: "failedAttempts", count: attempts }] : [],
      });
      return;
    }
    const end = lifecycle[at + 1];
    if (is(end, SUSPENDED, SUCCESS))
      fold(head, [end], {
        title: { key: "sandboxGroupPages.eventSuspended" },
        outcome: SUCCESS,
        rows: duration(head, end),
      });
  };
  const resume = (at: number) => {
    const head = lifecycle[at];
    const next = lifecycle[at + 1];
    if (head.outcome === ERROR)
      fold(head, is(next, SUSPENDED) ? [next] : [], {
        title: { key: "sandboxGroupPages.eventResumeFailed" },
        outcome: ERROR,
        rows: [],
      });
    else if (is(next, READY, SUCCESS))
      fold(head, [next], {
        title: { key: "sandboxGroupPages.eventResumed" },
        outcome: SUCCESS,
        rows: duration(head, next),
      });
  };

  lifecycle.forEach((head, at) => {
    if (hidden.has(head.id)) return;
    const next = lifecycle[at + 1];
    switch (head.lifecycleType) {
      case CREATED:
        if (is(next, READY, SUCCESS)) {
          fold(head, [next], {
            title: eventLabel(head),
            outcome: SUCCESS,
            rows: duration(head, next),
          });
        } else if (is(next, ERRORED)) {
          const after = lifecycle[at + 2];
          const trigger = next.trigger
            ? (TRIGGER_LABEL[next.trigger] as MessageKey | undefined)
            : undefined;
          fold(head, is(after, TERMINATED) ? [next, after] : [next], {
            title: { key: "sandboxGroupPages.eventFailedToStart" },
            outcome: ERROR,
            rows: [
              { kind: "error", value: eventLabel(next) },
              ...(trigger
                ? [{ kind: "trigger" as const, value: { key: trigger } }]
                : []),
            ],
          });
        }
        return;
      case ERRORED:
        if (is(next, TERMINATED))
          fold(head, [next], {
            title: {
              key: "sandboxGroupPages.eventLabelTerminated",
              label: eventLabel(head),
            },
            outcome: ERROR,
            rows: [],
          });
        return;
      case SUSPENDING:
        return suspend(at);
      case RESUMING:
        return resume(at);
    }
  });
  return { folds, hidden };
}

/**
 * The cards the drawer draws for the loaded events, newest first as they
 * load, oldest first as Render's drawer draws them (its `Tpe`, w8-routine/m996).
 * A run of lifecycle events folds into the card of its first event, which
 * keeps that event's id while the rest of the run loads; a terminated card
 * has "Ran for", from the sandbox's creation.
 */
export function foldTimeline<E extends TimelineEvent>(
  events: readonly E[],
  sandboxCreatedAt: string | null | undefined,
): TimelineCard<E>[] {
  const ordered = oldestFirst(events);
  const spans = stepDurations(ordered);
  const { folds, hidden } = foldRuns(ordered.filter(isLifecycle));
  const cards: TimelineCard<E>[] = [];
  let previousType: string | undefined;
  for (const event of ordered) {
    if (!isLifecycle(event)) {
      cards.push({ event });
      continue;
    }
    const previous = previousType;
    previousType = event.lifecycleType;
    if (hidden.has(event.id)) continue;
    cards.push({
      event,
      lifecycle: folds.get(event.id) ?? {
        title: eventLabel(
          event,
          event.resumed ||
            (event.lifecycleType === READY && previous === RESUMING),
        ),
        outcome: event.outcome,
        rows:
          event.lifecycleType === TERMINATED
            ? spanRow("ranFor", span(sandboxCreatedAt, event.timestamp))
            : spanRow("duration", spans.get(event.id)),
      },
    });
  }
  return cards;
}

/** Whether a link to the event `id` focuses the card: the card's own event
 *  or one it folds in, as Render's list finds it (`eV`, w8-routine/520). */
export function cardHolds(card: TimelineCard<TimelineEvent>, id: string) {
  return card.event.id === id || !!card.lifecycle?.foldedIds?.includes(id);
}

/** A title or a row's value in the reader's language. */
export function timelineLabelText(label: TimelineLabel, t: Translate): string {
  if ("text" in label) return label.text;
  return label.label
    ? t(label.key, { label: timelineLabelText(label.label, t) })
    : t(label.key);
}
