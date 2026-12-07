import { describe, it, expect, vi } from "vitest";
import { act } from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";

import {
  LocalDateTime,
  LocalDate,
  ReservedLocalDateTime,
} from "@/common/components/local-time";
import {
  formatDateTime,
  formatDateLong,
  formatDateTimeShapes,
} from "@/common/lib/format";

// A mid-day UTC instant: 20:28 UTC is a different clock reading (and, for the
// date-only case below, a different calendar day) in every timezone west of the
// prime meridian — the exact shape of the w6/m107 live repro.
const INSTANT = "2026-08-26T20:28:01.124Z";

/**
 * SSR-render `node`, then hydrate that exact markup and report both the server
 * HTML and the DOM text once hydration + its post-commit re-render have settled.
 * `recovered` collects React #418s (a server/client divergence) — the assertion
 * that the deferral is genuinely mismatch-free, not just suppressed.
 */
function ssrThenHydrate(node: React.ReactElement) {
  const html = renderToString(node);

  const container = document.createElement("div");
  container.innerHTML = html;
  document.body.appendChild(container);
  const recovered: unknown[] = [];
  const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});
  let root: ReturnType<typeof hydrateRoot> | undefined;
  act(() => {
    root = hydrateRoot(container, node, {
      onRecoverableError: (e) => recovered.push(e),
    });
  });
  const afterHydrate = container.textContent ?? "";
  act(() => root?.unmount());
  container.remove();
  errSpy.mockRestore();

  return { html, afterHydrate, recovered };
}

describe("LocalDateTime", () => {
  it("never bakes a clock reading into the SSR markup", () => {
    // formatDateTime always renders an AM/PM clock; its absence proves the SSR
    // pass emitted the reserved-width placeholder, not the container's UTC time.
    const { html } = ssrThenHydrate(<LocalDateTime value={INSTANT} />);
    expect(html).not.toMatch(/\b[AP]M\b/);
    expect(html).toContain('data-slot="skeleton"');
    // The machine-readable instant is still present and exact.
    expect(html.toLowerCase()).toContain(`datetime="${INSTANT.toLowerCase()}"`);
  });

  it("shows the viewer-local time after hydration, with no #418", () => {
    const { afterHydrate, recovered } = ssrThenHydrate(
      <LocalDateTime value={INSTANT} />,
    );
    // Whatever timezone the test runner is in, the settled text is the local
    // formatter's output — the client-local value wins, deterministically.
    expect(afterHydrate).toBe(formatDateTime(INSTANT));
    expect(afterHydrate).toMatch(/\b[AP]M\b/);
    expect(recovered).toHaveLength(0);
  });

  it("renders the fallback (no placeholder) for a missing instant", () => {
    const { html, afterHydrate } = ssrThenHydrate(
      <LocalDateTime value={null} fallback="—" />,
    );
    expect(html).not.toContain('data-slot="skeleton"');
    expect(afterHydrate).toBe("—");
  });

  // w3/m555: a cron job's header says "Last successful run <date>" in a <p>.
  // The placeholder was a <div>, which the HTML parser moves out of a <p>, so
  // every production load of a cron job with a successful run threw React
  // #418. The placeholder must be phrasing content.
  it("hydrates inside a paragraph with no #418", () => {
    const { html, afterHydrate, recovered } = ssrThenHydrate(
      <p>
        Last successful run <LocalDateTime value={INSTANT} as="span" />
      </p>,
    );
    expect(recovered).toHaveLength(0);
    expect(afterHydrate).toBe(`Last successful run ${formatDateTime(INSTANT)}`);
    expect(html).not.toMatch(/<div/);
  });

  it("renders a span (not a nested time) when as='span'", () => {
    const html = renderToString(
      <time dateTime={INSTANT}>
        <LocalDateTime value={INSTANT} as="span" />
      </time>,
    );
    expect(html).not.toMatch(/<time[^>]*>\s*<time/);
  });
});

describe("LocalDate", () => {
  it("defers the date and settles on the viewer-local day, with no #418", () => {
    const { html, afterHydrate, recovered } = ssrThenHydrate(
      <LocalDate value={INSTANT} />,
    );
    expect(html).toContain('data-slot="skeleton"');
    expect(afterHydrate).toBe(formatDateLong(INSTANT));
    expect(recovered).toHaveLength(0);
  });
});

// w1/237: the deploy page drew its Deployed fact only after hydration, so the
// facts under it moved down when it landed. The reserved form holds the
// reading's room from the server render on.
describe("ReservedLocalDateTime", () => {
  const textOf = (html: string) => html.replace(/<[^>]*>/g, "");

  it("holds the room of every shape on the server render, with no clock reading", () => {
    const { html } = ssrThenHydrate(
      <ReservedLocalDateTime
        value={INSTANT}
        lead={<b>deadbee · </b>}
        leadRoom={<i>deadbee · </i>}
      />,
    );
    const shapes = formatDateTimeShapes(INSTANT);
    expect(shapes.length).toBeGreaterThan(1);
    const container = document.createElement("div");
    container.innerHTML = html;
    // One invisible copy per shape in the box's one cell, hidden from
    // assistive technology, then the bar on each line the time will take.
    const room = container.querySelectorAll('[aria-hidden="true"].invisible');
    expect([...room].map((node) => node.textContent)).toEqual(
      shapes.map((shape) => `deadbee · ${shape}`),
    );
    expect(container.querySelector('[data-slot="skeleton"]')).not.toBeNull();
    expect(textOf(html)).not.toMatch(/\d/);
    expect(html.toLowerCase()).toContain(`datetime="${INSTANT.toLowerCase()}"`);
    // The lead is drawn once, on the visible layer, and its room in each
    // invisible copy.
    expect(container.querySelectorAll("b")).toHaveLength(1);
    expect(container.querySelectorAll("i")).toHaveLength(shapes.length);
  });

  it("draws the viewer's reading after hydration, keeping the room, with no #418", () => {
    const { afterHydrate, recovered } = ssrThenHydrate(
      <ReservedLocalDateTime value={INSTANT} />,
    );
    expect(afterHydrate).toBe(
      formatDateTimeShapes(INSTANT).join("") + formatDateTime(INSTANT),
    );
    expect(recovered).toHaveLength(0);
  });
});
