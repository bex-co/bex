import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

// w4/244: at 390px a valid 30-character Key Value or Postgres name pushed the
// badge past the viewport (document 390/416). The title row kept its content
// width, so the h1's `truncate` never engaged. Both datastore layouts now
// share `DatastoreHeader` (w3/133), whose ready and pending title rows are
// bounded to the header; geometry is verified in a browser.
const ROUTES = ["keyvalue.$keyValueId.tsx", "databases.$databaseId.tsx"];
const HEADER_PATH = join(
  import.meta.dirname,
  "..",
  "..",
  "common",
  "components",
  "datastore-header.tsx",
);

function titleRows(source: string): string[] {
  const ready = source.match(
    /<div className="([^"]*)">\s*<h1 className="truncate text-xl font-semibold">/,
  )?.[1];
  const pending = source.match(
    /data-skeleton-region="resource-title"[\s\S]*?className="([^"]*)"/,
  )?.[1];
  return [ready ?? "", pending ?? ""];
}

describe("datastore detail header title rows", () => {
  it.each(ROUTES)("%s renders the shared DatastoreHeader", (route) => {
    const source = readFileSync(join(import.meta.dirname, "..", route), "utf8");
    expect(source).toContain("<DatastoreHeader");
  });

  it("DatastoreHeader bounds its ready and pending title rows", () => {
    const source = readFileSync(HEADER_PATH, "utf8");
    const [ready, pending] = titleRows(source);
    for (const classes of [ready, pending]) {
      expect(classes.split(" ")).toEqual(
        expect.arrayContaining(["flex", "min-w-0", "max-w-full"]),
      );
    }
    expect(pending).toBe(ready);
  });

  // w4/m209: the pending name bar stood 24px for a 28px text-xl h1, so the
  // tabs and the whole tab panel moved 4px down when the resource arrived.
  it("DatastoreHeader reserves the h1's 28px line box", () => {
    const source = readFileSync(HEADER_PATH, "utf8");
    const bar = source.match(
      /data-skeleton-region="resource-title"[\s\S]*?<Skeleton className="([^"]*)"/,
    )?.[1];
    expect(bar?.split(" ")).toContain("h-7");
  });

  // w3/082's guard (the pending actions slot at the ready trigger's size)
  // moved with the actions themselves: since w3/m675 the header draws View
  // docs and Connect, and both datastores' pages tests compare each pending
  // action box with its ready control ("reserves the ready header's boxes").
});
