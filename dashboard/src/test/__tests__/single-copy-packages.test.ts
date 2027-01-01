import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

/**
 * The editor's packages compare each other's objects by class, so a second
 * copy of one breaks it: with three of prosemirror-model, no line of the
 * Agents composer could be split (w3-routine/372). An update that raises one
 * package's range adds a copy, as Yarn keeps the versions already locked.
 */
it("locks one version of each ProseMirror package", () => {
  const lock = readFileSync(
    join(import.meta.dirname, "../../../yarn.lock"),
    "utf8",
  );
  const versions = new Map<string, string[]>();
  for (const [, name, version] of lock.matchAll(
    /^ {2}resolution: "(prosemirror-[a-z-]+)@npm:([^"]+)"$/gm,
  )) {
    versions.set(name, [...(versions.get(name) ?? []), version]);
  }

  expect([...versions.keys()]).toContain("prosemirror-model");
  expect(
    [...versions].filter(([, locked]) => locked.length > 1),
    "run `yarn dedupe 'prosemirror-*'` in dashboard/",
  ).toEqual([]);
});
