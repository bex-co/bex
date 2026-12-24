import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { useState } from "react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { LogFilterBar } from "../log-filter-bar";
import { EMPTY_LOG_FILTERS, type LogFilters } from "../../types";
import type { LogLineFilters } from "../../hooks/use-log-label-values";

// w22/m1131: a service's Logs tab reads its label values through the real
// discovery hook here. `host` is sampled from request lines, about a second a
// read, so the bar reads it only while a `host:` chip is typed (Render's Common
// filter values), as the datastore and project views read theirs. The other
// labels still poll, so a value first seen after load is offered on the next
// visible poll (w4/178).

// The bar's other reads, stubbed at their hooks.
vi.mock("../../hooks/use-verified-domains", () => ({
  useVerifiedDomains: () => undefined,
}));
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
}));

type Answer = string[] | "fail";

interface LabelRead {
  label: string;
  variables: Record<string, unknown>;
}

/**
 * A client whose label reads answer from `answers`: a label's nth read gets
 * its nth answer (the last one once they run out), and no answer is [].
 */
function transport(answers: Record<string, Answer[]>) {
  const reads: LabelRead[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          const label = String(operation.variables.label);
          const seen = reads.filter((read) => read.label === label).length;
          reads.push({ label, variables: operation.variables });
          const list = answers[label] ?? [[]];
          const answer = list[Math.min(seen, list.length - 1)];
          if (answer === "fail") {
            observer.error(new Error("log store unavailable"));
            return;
          }
          observer.next({ data: { logLabelValues: answer } });
          observer.complete();
        }),
    ),
  });
  const count = (label: string) =>
    reads.filter((read) => read.label === label).length;
  return { client, reads, count };
}

function Bar({
  initial,
  lineFilters,
}: {
  initial?: Partial<LogFilters>;
  lineFilters?: LogLineFilters;
}) {
  const [filters, setFilters] = useState<LogFilters>({
    ...EMPTY_LOG_FILTERS,
    ...initial,
  });
  return (
    <LogFilterBar
      resource="web"
      filters={filters}
      lineFilters={lineFilters}
      onChange={(patch) =>
        setFilters((previous) => ({ ...previous, ...patch }))
      }
    />
  );
}

function mount(client: ApolloClient, props: Parameters<typeof Bar>[0] = {}) {
  render(
    <ApolloProvider client={client}>
      <Bar {...props} />
    </ApolloProvider>,
  );
}

async function tick(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

let user: UserEvent;

/** Starts typing a `field:` chip in the search box. */
async function typeChip(field: string) {
  await user.click(screen.getByLabelText("Search logs"));
  await user.keyboard(`${field}:`);
  await tick(0);
}

/** What "Common filter values" lists under the chip being typed. */
function commonValues() {
  return within(screen.getByRole("listbox", { name: "Common filter values" }))
    .getAllByRole("option")
    .map((option) => option.textContent);
}

const POLLED = ["level", "method", "statusCode", "instance"];

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("LogFilterBar label reads (w22/m1131)", () => {
  it("reads no host while no host: chip is typed, as the other labels poll", async () => {
    const { client, count } = transport({});
    mount(client);
    await tick(0);
    for (const label of POLLED) expect(count(label), label).toBe(1);

    await tick(RESOURCE_POLL_INTERVAL_MS * 2);
    for (const label of POLLED) expect(count(label), label).toBe(3);
    expect(count("host")).toBe(0);
  });

  it("reads the hosts once while a host: chip is typed, and lists them", async () => {
    const { client, count } = transport({
      host: [["api.example.com", "web.onbex.co"]],
    });
    mount(client);
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(count("host")).toBe(0);

    await typeChip("host");
    expect(count("host")).toBe(1);
    expect(commonValues()).toEqual(["api.example.com", "web.onbex.co"]);

    // Never polled while the chip stays open.
    await tick(RESOURCE_POLL_INTERVAL_MS * 2);
    expect(count("host")).toBe(1);
    expect(count("method")).toBe(4);
  });

  it("asks again the next time a host: chip is typed", async () => {
    const { client, count } = transport({
      host: [["web.onbex.co"], ["new.example.com", "web.onbex.co"]],
    });
    mount(client);
    await typeChip("host");
    expect(commonValues()).toEqual(["web.onbex.co"]);
    await user.keyboard("{Escape}");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(count("host")).toBe(1);

    await user.keyboard("host:");
    await tick(0);
    expect(count("host")).toBe(2);
    expect(commonValues()).toEqual(["new.example.com", "web.onbex.co"]);
  });

  it("reads the hosts of the lines the search and path match, whatever host the chip holds", async () => {
    const { client, reads } = transport({ host: [["a.example.com"]] });
    mount(client, {
      initial: { host: "a.example.com" },
      lineFilters: { text: "boom", path: "/api/*", host: "a.example.com" },
    });
    await tick(0);
    await user.click(
      screen.getByRole("button", { name: "host: a.example.com" }),
    );
    await tick(0);
    const hostReads = reads.filter((read) => read.label === "host");
    expect(hostReads).toHaveLength(1);
    expect(hostReads[0].variables).toMatchObject({
      text: "boom",
      textMode: "display",
      path: ["/api/*"],
    });
    expect(hostReads[0].variables).not.toHaveProperty("host");
  });

  // w6/m131: no hosts and no answer are different facts; under a chip both
  // leave Render's example in place of values, and a later answer lists them.
  it("shows the example when the hosts are none, and when the read fails", async () => {
    const { client } = transport({
      host: [[], "fail", ["web.onbex.co"]],
    });
    mount(client);
    await typeChip("host");
    const example = () =>
      screen.getByText("Common filter values").parentElement?.textContent;
    expect(example()).toContain("[domain name]");

    await user.keyboard("{Escape}");
    await user.keyboard("host:");
    await tick(0);
    expect(example()).toContain("[domain name]");

    await user.keyboard("{Escape}");
    await user.keyboard("host:");
    await tick(0);
    expect(commonValues()).toEqual(["web.onbex.co"]);
  });

  // w6/m1162: Render's pickers list logValues as the answer gives them, and
  // its answer lists instances by the day each first logged, oldest first.
  it("lists the instances in the answer's order, not sorted", async () => {
    const instances = ["web-zq3x1", "web-a07kd", "web-m5bbe"];
    const { client } = transport({ instance: [instances] });
    mount(client);
    await tick(0);
    await typeChip("instance");
    // Each listed by its slug, as the chip shows it.
    expect(commonValues()).toEqual(["zq3x1", "a07kd", "m5bbe"]);
  });

  it("lists the status classes first, then the codes as the answer sorts them", async () => {
    const { client } = transport({ statusCode: [["200", "304", "503"]] });
    mount(client);
    await tick(0);
    await typeChip("status_code");
    expect(commonValues()).toEqual([
      "2xx",
      "3xx",
      "4xx",
      "5xx",
      "200",
      "304",
      "503",
    ]);
  });

  // A status code, as a method did before discovery answered Render's fixed
  // method list (w6/344).
  it("offers a status code first seen after load on the next poll (w4/178)", async () => {
    const { client } = transport({
      statusCode: [["200"], ["200", "503"]],
    });
    mount(client);
    await tick(0);
    await typeChip("status_code");
    expect(commonValues()).not.toContain("503");
    await user.keyboard("{Escape}");

    await tick(RESOURCE_POLL_INTERVAL_MS);
    await user.keyboard("status_code:");
    await tick(0);
    expect(commonValues()).toContain("503");
  });
});
